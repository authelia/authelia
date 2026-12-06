// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/go-ldap/ldap/v3"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/utils"
)

const (
	ldapAddUserStagePassword = "password"
	ldapAddUserStageGroups   = "group assignment"
	ldapAddUserStageEnable   = "enable"
)

var errGroupOwnDNAsMember = fmt.Errorf("%w: the distinguished name is the group's own distinguished name", ErrUserInvalid)

type ldapUserManagement struct {
	provider *LDAPUserProvider
	hooks    ldapUserManagementHooks

	implementation         string
	groupObjectClassFilter string
	userObjectClassFilter  string
	addUserErrorPrefix     string

	removeUserFromGroupErrorIncludesUserDN bool
	removeUserFromGroupLogsSuccess         bool
	removeMembershipsOnDelete              bool
	deriveDisplayName                      bool
}

type ldapUserManagementHooks interface {
	isUserMemberOfGroup(client LDAPExtendedClient, member, groupDN string) (bool, error)
	newAddUserRequest(client LDAPExtendedClient, userDN string, userData *UserDetailsExtended) (*ldap.AddRequest, error)
	rollbackAddUser(client LDAPExtendedClient, userDN, username, stage string, cause error) error
	enableUser(client LDAPExtendedClient, userDN, username string) error
	addGroupAttributes(addRequest *ldap.AddRequest, groupName, groupDN string)
}

type ldapAttributeValue struct {
	field     string
	attribute string
	value     string
}

// GetRequiredAttributes returns the attributes required to create a user.
func (b *ldapUserManagement) GetRequiredAttributes() []string {
	requiredFieldNames := GetBaseRequiredAttributesForImplementation(b.implementation)

	return append(requiredFieldNames, b.provider.config.UserManagement.RequiredAttributes...)
}

// GetSupportedAttributes returns the attributes supported for user creation and update.
func (b *ldapUserManagement) GetSupportedAttributes() map[string]UserManagementAttributeMetadata {
	blocklist := map[string]bool{
		"group_member":       true,
		"group_name":         true,
		"member_of":          true,
		"distinguished_name": true,
	}

	fieldNames := getFieldNames(b.provider.config.Attributes)

	metadata := make(map[string]UserManagementAttributeMetadata, len(fieldNames))

	for _, fieldName := range fieldNames {
		if blocklist[fieldName] {
			continue
		}

		if meta, exists := AttributeMetadataMap[fieldName]; exists {
			metadata[fieldName] = meta
		}
	}

	if meta, exists := AttributeMetadataMap["password"]; exists {
		metadata["password"] = meta
	}

	if meta, exists := AttributeMetadataMap["groups"]; exists {
		metadata["groups"] = meta
	}

	for key, extraAttr := range b.provider.config.Attributes.Extra {
		attrName := extraAttr.Name
		if attrName == "" {
			attrName = key
		}

		var inputType AttributeType

		switch extraAttr.ValueType {
		case ValueTypeBoolean:
			inputType = Checkbox
		case ValueTypeInteger:
			inputType = Number
		case ValueTypeString, "":
			inputType = Text
		default:
			inputType = Text
		}

		metadata[PrefixAttributeExtra+attrName] = UserManagementAttributeMetadata{
			Type:     inputType,
			Multiple: extraAttr.MultiValued,
		}
	}

	return metadata
}

// GetDefaultUserObjectClasses returns the default object classes for users.
func (b *ldapUserManagement) GetDefaultUserObjectClasses() []string {
	return b.provider.config.UserManagement.UserObjectClasses
}

// GetDefaultGroupObjectClasses returns the default object classes for groups.
func (b *ldapUserManagement) GetDefaultGroupObjectClasses() []string {
	return b.provider.config.UserManagement.GroupObjectClasses
}

// ValidateUserData validates the userDetails struct contains all the required fields for new users.
func (b *ldapUserManagement) ValidateUserData(userData *UserDetailsExtended) error {
	//TODO: implement more verbose errors to enable frontend to show helpful errors.
	if userData == nil {
		return fmt.Errorf("user data cannot be nil")
	}

	requiredAttributes := b.GetRequiredAttributes()

	attributeValues := b.buildAttributeValueMap(userData)

	var missingAttributes []string

	for _, attr := range requiredAttributes {
		value, exists := attributeValues[attr]
		if !exists || utils.IsEmptyValue(value) {
			missingAttributes = append(missingAttributes, attr)
		}
	}

	if len(missingAttributes) > 0 {
		return fmt.Errorf("missing required attributes: %s", strings.Join(missingAttributes, ", "))
	}

	if userData.UserDetails != nil && len(userData.GetEmails()) > 0 {
		if len(userData.GetEmails()) > 1 {
			return fmt.Errorf("multiple emails not supported, only one email address is allowed")
		}

		for _, email := range userData.GetEmails() {
			if !utils.ValidateEmailString(email) {
				return fmt.Errorf("invalid email address: %s", email)
			}
		}
	}

	return validateUserDataURIs(userData)
}

func (b *ldapUserManagement) deriveUserNames(userData *UserDetailsExtended) *UserDetailsExtended {
	derived := *userData
	details := *userData.UserDetails
	derived.UserDetails = &details

	if derived.CommonName == "" {
		if derived.GetGivenName() != "" {
			derived.CommonName = fmt.Sprintf("%s %s", derived.GetGivenName(), derived.GetFamilyName())
		} else {
			derived.CommonName = derived.GetFamilyName()
		}
	}

	if b.deriveDisplayName && derived.GetDisplayName() == "" {
		//nolint:gocritic
		if derived.GetGivenName() != "" && derived.GetFamilyName() != "" {
			derived.DisplayName = fmt.Sprintf("%s %s", derived.GetGivenName(), derived.GetFamilyName())
		} else if derived.GetGivenName() != "" {
			derived.DisplayName = derived.GetGivenName()
		} else if derived.GetFamilyName() != "" {
			derived.DisplayName = derived.GetFamilyName()
		}
	}

	return &derived
}

// AddUser creates a new user.
func (b *ldapUserManagement) AddUser(userData *UserDetailsExtended) (err error) {
	if userData == nil || userData.UserDetails == nil {
		return fmt.Errorf("userData and userData.UserDetails cannot be nil")
	}

	if err = b.ValidateUserData(userData); err != nil {
		return fmt.Errorf("validation failed for user '%s': %w", userData.Username, err)
	}

	if userData.Password == "" {
		return fmt.Errorf("password is required to create user '%s'", userData.Username)
	}

	userData = b.deriveUserNames(userData)

	var client LDAPExtendedClient
	if client, err = b.getClient(); err != nil {
		return fmt.Errorf("unable to create user '%s': %w", userData.Username, err)
	}

	defer b.releaseClient(client)

	var userDN string

	if userDN, err = b.provider.BuildUserDN(userData); err != nil {
		return fmt.Errorf("unable to build DN for user '%s': %w", userData.Username, err)
	}

	var addRequest *ldap.AddRequest

	if addRequest, err = b.hooks.newAddUserRequest(client, userDN, userData); err != nil {
		return err
	}

	if err = b.checkUserUnique(client, "", userData.Username, userData.Emails[0]); err != nil {
		return fmt.Errorf("%s user '%s': %w", b.addUserErrorPrefix, userData.Username, err)
	}

	if err = b.provider.add(client, addRequest); err != nil {
		return fmt.Errorf("%s user '%s': %w", b.addUserErrorPrefix, userData.Username, err)
	}

	if err = b.provider.setPassword(client, &ldapUserProfile{DN: userDN}, userData.Username, "", userData.Password); err != nil {
		return b.hooks.rollbackAddUser(client, userDN, userData.Username, ldapAddUserStagePassword, &SetPasswordError{Err: fmt.Errorf("failed to set password for user '%s': %w", userData.Username, err)})
	}

	if len(userData.Groups) > 0 {
		if err = b.updateUserGroups(client, &ldapUserProfile{DN: userDN, Username: userData.Username}, userData.Username, userData.Groups); err != nil {
			return b.hooks.rollbackAddUser(client, userDN, userData.Username, ldapAddUserStageGroups, fmt.Errorf("failed to assign groups for user '%s': %w", userData.Username, err))
		}
	}

	return b.hooks.enableUser(client, userDN, userData.Username)
}

func (b *ldapUserManagement) buildAttributeValueMap(userData *UserDetailsExtended) map[string]interface{} {
	values := make(map[string]interface{})

	values[AttributeUsername] = userData.GetUsername()
	values[AttributePassword] = userData.Password
	values[AttributeDisplayName] = userData.GetDisplayName()
	values[AttributeGivenName] = userData.GetGivenName()
	values[AttributeFamilyName] = userData.GetFamilyName()
	values[AttributeMiddleName] = userData.MiddleName
	values[AttributeNickname] = userData.Nickname
	values[AttributeCommonName] = userData.CommonName

	values[AttributeProfile] = userData.GetProfile()
	values[AttributePicture] = userData.GetPicture()
	values[AttributeWebsite] = userData.GetWebsite()
	values[AttributeGender] = userData.Gender
	values[AttributeBirthdate] = userData.Birthdate
	values[AttributeLocale] = userData.GetLocale()
	values[AttributeZoneInfo] = userData.ZoneInfo

	values[AttributePhoneNumber] = userData.PhoneNumber
	values[AttributePhoneExtension] = userData.PhoneExtension

	if len(userData.GetEmails()) > 0 {
		values[AttributeMail] = userData.GetEmails()[0]
		values["emails"] = userData.GetEmails()
	}

	if userData.Address != nil {
		values[AttributeAddressStreetAddress] = userData.Address.StreetAddress
		values[AttributeAddressLocality] = userData.Address.Locality
		values[AttributeAddressRegion] = userData.Address.Region
		values[AttributeAddressPostalCode] = userData.Address.PostalCode
		values[AttributeAddressCountry] = userData.Address.Country
	}

	// Add extra attributes.
	if userData.Extra != nil {
		for ldapAttr, attrConfig := range b.provider.config.Attributes.Extra {
			attrName := attrConfig.Name
			if attrName == "" {
				attrName = ldapAttr
			}

			if value, exists := userData.Extra[attrName]; exists {
				values[attrName] = value
			}
		}
	}

	return values
}

// ValidatePartialUpdate validates data for partial updates (PATCH with field mask).
func (b *ldapUserManagement) ValidatePartialUpdate(userData *UserDetailsExtended, updateMask []string) error {
	if userData == nil {
		return fmt.Errorf("user data cannot be nil")
	}

	maskSet := make(map[string]bool)
	for _, field := range updateMask {
		maskSet[field] = true
	}

	if maskSet[AttributeMail] && userData.UserDetails != nil && len(userData.GetEmails()) > 0 {
		if len(userData.GetEmails()) > 1 {
			return fmt.Errorf("multiple emails not supported, only one email address is allowed")
		}

		for _, email := range userData.GetEmails() {
			if !utils.ValidateEmailString(email) {
				return fmt.Errorf("invalid email address: %s", email)
			}
		}
	}

	return nil
}

// UpdateUserWithMask updates the fields of a user identified by updateMask.
//
//nolint:gocyclo
func (b *ldapUserManagement) UpdateUserWithMask(username string, userData *UserDetailsExtended, updateMask []string) error {
	if userData == nil || userData.UserDetails == nil {
		return fmt.Errorf("userData and userData.UserDetails cannot be nil")
	}

	var (
		client LDAPExtendedClient
		err    error
	)

	for _, field := range updateMask {
		if err = validateUserDataURI(userData, field); err != nil {
			return fmt.Errorf("%w for user '%s': %w", ErrUserInvalid, username, err)
		}

		if field == AttributeMail && len(userData.Emails) > 1 {
			return fmt.Errorf("%w for user '%s': multiple emails not supported, only one email address is allowed", ErrUserInvalid, username)
		}
	}

	if client, err = b.getClient(); err != nil {
		return fmt.Errorf("unable to update user '%s': %w", username, err)
	}

	defer b.releaseClient(client)

	profile, err := b.provider.getUserProfile(client, username)
	if err != nil {
		return fmt.Errorf("unable to retrieve user profile for update of user '%s': %w", username, err)
	}

	modifyRequest := ldap.NewModifyRequest(profile.DN, nil)

	updateGroups := false

	var mail string

	values := append([]ldapAttributeValue{
		{AttributeGivenName, b.provider.config.Attributes.GivenName, userData.GivenName},
		{AttributeFamilyName, b.provider.config.Attributes.FamilyName, userData.FamilyName},
	}, b.profileAttributeValues(userData)...)

	for _, field := range updateMask {
		if mapped, ok := ldapAttributeValueForField(values, field); ok {
			ldapReplaceAttributeIfPresent(modifyRequest, mapped.attribute, mapped.value)

			continue
		}

		switch {
		case field == AttributeDisplayName:
			if userData.GetDisplayName() != "" {
				ldapReplaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.DisplayName, userData.GetDisplayName())
			}
		case field == AttributeMail:
			//TODO: handle multiple emails, this will require authelia-internal "primary" email tracking. See https://github.com/authelia/authelia/discussions/6093
			if len(userData.Emails) > 0 {
				ldapReplaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Mail, userData.Emails[0])

				mail = userData.Emails[0]
			}
		case field == AttributeGroups:
			updateGroups = userData.GetGroups() != nil
		case strings.HasPrefix(field, PrefixAttributeExtra):
			extraField := strings.TrimPrefix(field, PrefixAttributeExtra)

			if userData.Extra != nil {
				if value, exists := userData.Extra[extraField]; exists && value != nil {
					ldapAttr, values, err := b.encodeExtraAttribute(extraField, value)
					if err != nil {
						return fmt.Errorf("%w for user '%s': %w", ErrUserInvalid, username, err)
					}

					ldapReplaceAttributeIfPresent(modifyRequest, ldapAttr, values)
				}
			}
		case field == AttributeAddress:
			if userData.Address != nil {
				for _, mapped := range b.addressAttributeValues(userData.Address) {
					ldapReplaceAttributeIfPresent(modifyRequest, mapped.attribute, mapped.value)
				}
			}
		case strings.HasPrefix(field, PrefixAttributeAddress):
			if userData.Address != nil {
				if mapped, ok := ldapAttributeValueForField(b.addressAttributeValues(userData.Address), strings.TrimPrefix(field, PrefixAttributeAddress)); ok {
					ldapReplaceAttributeIfPresent(modifyRequest, mapped.attribute, mapped.value)
				}
			}
		}
	}

	if len(modifyRequest.Changes) == 0 && !updateGroups {
		b.provider.log.Debugf("No changes detected for user '%s', skipping update", username)
		return nil
	}

	if mail != "" && b.provider.config.Attributes.Mail != "" {
		if err = b.checkUserUnique(client, profile.DN, "", mail); err != nil {
			return fmt.Errorf("unable to update user '%s': %w", username, err)
		}
	}

	var add, remove []string

	if updateGroups {
		if add, remove, err = b.planUserGroups(client, profile, username, userData.GetGroups()); err != nil {
			return fmt.Errorf("unable to update groups for user '%s': %w", username, err)
		}
	}

	if len(modifyRequest.Changes) != 0 {
		if err = b.provider.modify(client, modifyRequest); err != nil {
			if errorCode := getLDAPResultCode(err); errorCode != -1 {
				switch errorCode {
				case ldap.LDAPResultNoSuchObject:
					return fmt.Errorf("unable to update user '%s': %w", username, ErrUserNotFound)
				case ldap.LDAPResultInvalidAttributeSyntax:
					return fmt.Errorf("invalid attribute syntax: %w", err)
				}
			}

			return fmt.Errorf("unable to update user '%s': %w", username, err)
		}
	}

	if updateGroups {
		if err = b.applyUserGroups(client, b.groupMemberValue(profile.DN, profile.Username), username, add, remove); err != nil {
			if len(modifyRequest.Changes) != 0 {
				return fmt.Errorf("unable to update groups for user '%s' after the profile attributes were updated: %w", username, err)
			}

			return fmt.Errorf("unable to update groups for user '%s': %w", username, err)
		}
	}

	return nil
}

// DeleteUser deletes a user.
func (b *ldapUserManagement) DeleteUser(username string) (err error) {
	var client LDAPExtendedClient
	if client, err = b.getClient(); err != nil {
		return fmt.Errorf("unable to delete user '%s': %w", username, err)
	}

	defer b.releaseClient(client)

	profile, err := b.provider.getUserProfile(client, username)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			b.provider.log.Debugf("User '%s' not found for deletion.", username)
		}

		return fmt.Errorf("unable to retrieve user profile for deletion of user '%s': %w", username, err)
	}

	if b.removeMembershipsOnDelete {
		if err = b.removeAllMemberships(client, b.groupMemberValue(profile.DN, profile.Username)); err != nil {
			return fmt.Errorf("unable to remove group memberships before deletion of user '%s': %w", username, err)
		}
	}

	deleteRequest := ldap.NewDelRequest(profile.DN, nil)
	if err = b.provider.del(client, deleteRequest); err != nil {
		return fmt.Errorf("unable to delete user '%s': %w", username, err)
	}

	b.provider.log.Debugf("User '%s' was successfully deleted.", username)

	return nil
}

func (b *ldapUserManagement) removeAllMemberships(client LDAPExtendedClient, member string) (err error) {
	var groups []string

	if groups, err = b.getCurrentUserGroups(client, member); err != nil {
		return fmt.Errorf("unable to retrieve current groups: %w", err)
	}

	for _, group := range groups {
		if err = b.removeUserFromGroup(client, member, group); err != nil {
			return err
		}
	}

	return nil
}

func (b *ldapUserManagement) profileAttributeValues(userData *UserDetailsExtended) []ldapAttributeValue {
	attributes := b.provider.config.Attributes

	return []ldapAttributeValue{
		{AttributeNickname, attributes.Nickname, userData.Nickname},
		{AttributeMiddleName, attributes.MiddleName, userData.MiddleName},
		{AttributeGender, attributes.Gender, userData.Gender},
		{AttributeBirthdate, attributes.Birthdate, userData.Birthdate},
		{AttributeZoneInfo, attributes.ZoneInfo, userData.ZoneInfo},
		{AttributePhoneNumber, attributes.PhoneNumber, userData.PhoneNumber},
		{AttributePhoneExtension, attributes.PhoneExtension, userData.PhoneExtension},
		{AttributeLocale, attributes.Locale, userData.GetLocale()},
		{AttributeProfile, attributes.Profile, userData.GetProfile()},
		{AttributePicture, attributes.Picture, userData.GetPicture()},
		{AttributeWebsite, attributes.Website, userData.GetWebsite()},
	}
}

func (b *ldapUserManagement) addressAttributeValues(address *UserDetailsAddress) []ldapAttributeValue {
	attributes := b.provider.config.Attributes

	return []ldapAttributeValue{
		{AttributeAddressStreetAddress, attributes.StreetAddress, address.StreetAddress},
		{AttributeAddressLocality, attributes.Locality, address.Locality},
		{AttributeAddressRegion, attributes.Region, address.Region},
		{AttributeAddressPostalCode, attributes.PostalCode, address.PostalCode},
		{AttributeAddressCountry, attributes.Country, address.Country},
	}
}

func (b *ldapUserManagement) addProfileAttributes(addRequest *ldap.AddRequest, userData *UserDetailsExtended) {
	for _, mapped := range b.profileAttributeValues(userData) {
		ldapAddAttributeIfPresent(addRequest, mapped.attribute, mapped.value)
	}

	if userData.Address != nil {
		for _, mapped := range b.addressAttributeValues(userData.Address) {
			ldapAddAttributeIfPresent(addRequest, mapped.attribute, mapped.value)
		}
	}
}

func ldapAttributeValueForField(values []ldapAttributeValue, field string) (ldapAttributeValue, bool) {
	if i := slices.IndexFunc(values, func(value ldapAttributeValue) bool { return value.field == field }); i != -1 {
		return values[i], true
	}

	return ldapAttributeValue{}, false
}

func ldapNormalizeAttributeValue[T string | []string](value T) (values []string, empty bool) {
	if str, ok := any(value).(string); ok {
		if str == "" {
			return []string{}, true
		}

		return []string{str}, false
	}

	if values = any(value).([]string); len(values) == 0 {
		return []string{}, true
	}

	return values, false
}

func ldapReplaceAttributeIfPresent[T string | []string](req *ldap.ModifyRequest, ldapAttr string, value T) {
	if ldapAttr == "" {
		return
	}

	values, _ := ldapNormalizeAttributeValue(value)

	req.Replace(ldapAttr, values)
}

func ldapAddAttributeIfPresent[T string | []string](req *ldap.AddRequest, ldapAttr string, value T) {
	if ldapAttr == "" {
		return
	}

	values, empty := ldapNormalizeAttributeValue(value)
	if empty {
		return
	}

	req.Attribute(ldapAttr, values)
}

func (b *ldapUserManagement) addExtraAttributes(req *ldap.AddRequest, username string, extra map[string]any) error {
	for _, name := range slices.Sorted(maps.Keys(extra)) {
		value := extra[name]
		if value == nil {
			continue
		}

		ldapAttr, values, err := b.encodeExtraAttribute(name, value)
		if err != nil {
			return fmt.Errorf("%w for user '%s': %w", ErrUserInvalid, username, err)
		}

		ldapAddAttributeIfPresent(req, ldapAttr, values)
	}

	return nil
}

func (b *ldapUserManagement) encodeExtraAttribute(name string, value any) (ldapAttr string, values []string, err error) {
	if ldapAttr = b.getLDAPAttributeForExtraField(name); ldapAttr == "" {
		return "", nil, fmt.Errorf("extra attribute '%s' is not configured", name)
	}

	if values, err = encodeLDAPExtraAttributeValues(b.provider.config.Attributes.Extra[ldapAttr].AuthenticationBackendExtraAttribute, value); err != nil {
		return "", nil, fmt.Errorf("invalid value for extra attribute '%s': %w", name, err)
	}

	return ldapAttr, values, nil
}

func encodeLDAPExtraAttributeValues(attribute schema.AuthenticationBackendExtraAttribute, value any) ([]string, error) {
	if str, ok := value.(string); ok && str == "" {
		return []string{}, nil
	}

	rv := reflect.ValueOf(value)

	list := rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array

	switch {
	case list && rv.Len() == 0:
		return []string{}, nil
	case list && !attribute.MultiValued:
		return nil, errors.New("the attribute is single-valued but a list was given")
	case !list && attribute.MultiValued:
		return nil, errors.New("the attribute is multi-valued but a single value was given")
	case !list:
		encoded, err := encodeLDAPExtraAttributeValue(attribute.ValueType, value)
		if err != nil {
			return nil, err
		}

		return []string{encoded}, nil
	}

	values := make([]string, rv.Len())

	for i := range rv.Len() {
		encoded, err := encodeLDAPExtraAttributeValue(attribute.ValueType, rv.Index(i).Interface())
		if err != nil {
			return nil, fmt.Errorf("invalid item at index %d: %w", i, err)
		}

		values[i] = encoded
	}

	return values, nil
}

func encodeLDAPExtraAttributeValue(valueType string, value any) (string, error) {
	switch valueType {
	case ValueTypeString, "":
		if str, ok := value.(string); ok {
			return str, nil
		}

		return "", fmt.Errorf("value '%v' of type '%T' is not a string", value, value)
	case ValueTypeInteger:
		return encodeLDAPExtraAttributeInteger(value)
	case ValueTypeBoolean:
		return encodeLDAPExtraAttributeBoolean(value)
	default:
		return "", fmt.Errorf("value type '%s' is not supported", valueType)
	}
}

func encodeLDAPExtraAttributeInteger(value any) (string, error) {
	if str, ok := value.(string); ok {
		integer, err := strconv.ParseInt(str, 10, 64)
		if err != nil {
			return "", fmt.Errorf("value '%s' is not an integer", str)
		}

		return strconv.FormatInt(integer, 10), nil
	}

	rv := reflect.ValueOf(value)

	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(rv.Int(), 10), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(rv.Uint(), 10), nil
	case reflect.Float32, reflect.Float64:
		f := rv.Float()

		if f != math.Trunc(f) || f < math.MinInt64 || f >= math.MaxInt64 {
			return "", fmt.Errorf("value '%v' is not an integer", value)
		}

		if math.Abs(f) >= utils.MaxExactFloatInteger {
			return "", fmt.Errorf("value '%v' can't be represented exactly as an integer: provide it as a string", value)
		}

		return strconv.FormatInt(int64(f), 10), nil
	default:
		return "", fmt.Errorf("value '%v' of type '%T' is not an integer", value, value)
	}
}

func encodeLDAPExtraAttributeBoolean(value any) (string, error) {
	switch v := value.(type) {
	case bool:
		if v {
			return BooleanValueTrue, nil
		}

		return BooleanValueFalse, nil
	case string:
		converted, err := utils.ConvertAttributeValue(v, utils.AttributeValueTypeBoolean, false)
		if err != nil {
			return "", err
		}

		return encodeLDAPExtraAttributeBoolean(converted)
	default:
		return "", fmt.Errorf("value '%v' of type '%T' is not a boolean", value, value)
	}
}

func (b *ldapUserManagement) getLDAPAttributeForExtraField(jsonKey string) string {
	for ldapAttr, extraAttr := range b.provider.config.Attributes.Extra {
		attrName := extraAttr.Name
		if attrName == "" {
			attrName = ldapAttr
		}

		if attrName == jsonKey {
			return ldapAttr
		}
	}

	return ""
}

// UpdateUserGroups updates the group memberships for a user.
func (b *ldapUserManagement) UpdateUserGroups(username string, groups []string) error {
	if username == "" {
		return fmt.Errorf("username cannot be empty")
	}

	var (
		client LDAPExtendedClient
		err    error
	)
	if client, err = b.getClient(); err != nil {
		return fmt.Errorf("unable to get LDAP client for group update: %w", err)
	}

	defer b.releaseClient(client)

	profile, err := b.provider.getUserProfile(client, username)
	if err != nil {
		return fmt.Errorf("unable to retrieve user profile for group update of user '%s': %w", username, err)
	}

	return b.updateUserGroups(client, profile, username, groups)
}

func (b *ldapUserManagement) updateUserGroups(client LDAPExtendedClient, profile *ldapUserProfile, username string, groups []string) error {
	add, remove, err := b.planUserGroups(client, profile, username, groups)
	if err != nil {
		return err
	}

	return b.applyUserGroups(client, b.groupMemberValue(profile.DN, profile.Username), username, add, remove)
}

func (b *ldapUserManagement) planUserGroups(client LDAPExtendedClient, profile *ldapUserProfile, username string, groups []string) (add, remove []string, err error) {
	currentUserGroups, err := b.getUserGroupsForUpdate(client, username, profile)
	if err != nil {
		return nil, nil, fmt.Errorf("unable to retrieve current groups for user '%s': %w", username, err)
	}

	currentGroupsMap := make(map[string]bool)
	for _, group := range currentUserGroups {
		currentGroupsMap[group] = true
	}

	targetGroupsMap := make(map[string]bool)

	for _, group := range groups {
		if group != "" {
			targetGroupsMap[group] = true
		}
	}

	for group := range targetGroupsMap {
		if !currentGroupsMap[group] {
			add = append(add, group)
		}
	}

	for group := range currentGroupsMap {
		if !targetGroupsMap[group] {
			remove = append(remove, group)
		}
	}

	slices.Sort(add)
	slices.Sort(remove)

	for _, groupName := range add {
		exists, err := b.groupExists(client, groupName)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to check group existence for group '%s': %w", groupName, err)
		}

		if !exists {
			return nil, nil, fmt.Errorf("group '%s' does not exist: %w", groupName, ErrGroupNotFound)
		}
	}

	return add, remove, nil
}

func (b *ldapUserManagement) applyUserGroups(client LDAPExtendedClient, member, username string, add, remove []string) error {
	b.provider.log.Debugf("Group update for user '%s': adding %d groups, removing %d groups",
		username, len(add), len(remove))

	var errs []error

	for _, groupName := range remove {
		if err := b.removeUserFromGroup(client, member, groupName); err != nil {
			b.provider.log.WithError(err).Errorf("Failed to remove user '%s' from group '%s'", username, groupName)
			errs = append(errs, err)
		}
	}

	for _, groupName := range add {
		if err := b.addUserToGroup(client, groupName, member); err != nil {
			b.provider.log.WithError(err).Errorf("Failed to add user '%s' in group '%s'", username, groupName)
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// ListGroups returns a list of all group names.
func (b *ldapUserManagement) ListGroups() ([]string, error) {
	var (
		client LDAPExtendedClient
		err    error
	)
	if client, err = b.getClient(); err != nil {
		return nil, fmt.Errorf("unable to get LDAP client for listing groups: %w", err)
	}

	defer b.releaseClient(client)

	searchRequest := ldap.NewSearchRequest(
		b.provider.groupsBaseDN,
		ldap.ScopeWholeSubtree,
		ldap.NeverDerefAliases,
		0,
		0,
		false,
		b.groupObjectClassFilter,
		[]string{b.provider.config.Attributes.GroupName},
		nil,
	)

	searchResult, err := b.provider.search(client, searchRequest)
	if err != nil {
		var ldapErr *ldap.Error
		if errors.As(err, &ldapErr) && ldapErr.ResultCode == ldap.LDAPResultNoSuchObject {
			return []string{}, nil
		}

		return nil, fmt.Errorf("error occurred searching for all groups: %w", err)
	}

	groups := make([]string, 0, len(searchResult.Entries))
	for _, entry := range searchResult.Entries {
		groupName := entry.GetAttributeValue(b.provider.config.Attributes.GroupName)
		if groupName != "" {
			groups = append(groups, groupName)
		}
	}

	return groups, nil
}

// AddGroup creates a new group in LDAP.
func (b *ldapUserManagement) AddGroup(groupName string) error {
	var (
		client LDAPExtendedClient
		err    error
	)

	if b.implementation != schema.LDAPImplementationActiveDirectory && slices.ContainsFunc(b.GetDefaultGroupObjectClasses(), isLDAPObjectClassPosixGroup) {
		return fmt.Errorf("error creating group '%s': the group object classes include '%s' which requires a gidNumber that can't be provided", groupName, ldapObjectClassPosixGroup)
	}

	if client, err = b.getClient(); err != nil {
		return fmt.Errorf("unable to get LDAP client for group creation: %w", err)
	}

	defer b.releaseClient(client)

	groupDN := b.provider.BuildGroupDN(groupName)

	exists, err := b.groupExists(client, groupName)
	if err != nil {
		return fmt.Errorf("failed to check if group '%s' exists: %w", groupName, err)
	}

	if exists {
		return fmt.Errorf("error creating group '%s': %w", groupName, ErrGroupExists)
	}

	addRequest := ldap.NewAddRequest(groupDN, nil)

	addRequest.Attribute(ldapAttrObjectClass, b.GetDefaultGroupObjectClasses())
	addRequest.Attribute(b.provider.config.Attributes.GroupName, []string{groupName})

	b.hooks.addGroupAttributes(addRequest, groupName, groupDN)

	if err := b.provider.add(client, addRequest); err != nil {
		if getLDAPResultCode(err) == ldap.LDAPResultEntryAlreadyExists {
			return fmt.Errorf("error creating group '%s': %w", groupName, ErrGroupExists)
		}

		return fmt.Errorf("failed to create group '%s': %w", groupName, err)
	}

	b.provider.log.Debugf("Successfully created group '%s'", groupName)

	return nil
}

// DeleteGroup deletes a group in LDAP.
func (b *ldapUserManagement) DeleteGroup(groupName string) error {
	var (
		client LDAPExtendedClient
		err    error
	)

	if client, err = b.getClient(); err != nil {
		return fmt.Errorf("unable to get LDAP client for group deletion: %w", err)
	}

	defer b.releaseClient(client)

	groupDN, name, err := b.getGroup(client, groupName)
	if err != nil {
		if errors.Is(err, ErrGroupNotFound) {
			b.provider.log.Debugf("Group '%s' doesn't exist, nothing to delete", groupName)
			return ErrGroupNotFound
		}

		return fmt.Errorf("failed to check if group '%s' exists: %w", groupName, err)
	}

	if name != groupName {
		b.provider.log.Debugf("Group '%s' doesn't exactly match the group name '%s' of the entry '%s', nothing to delete", groupName, name, groupDN)
		return ErrGroupNotFound
	}

	deleteRequest := ldap.NewDelRequest(groupDN, nil)

	if err := b.provider.del(client, deleteRequest); err != nil {
		return fmt.Errorf("failed to delete group '%s': %w", groupName, err)
	}

	b.provider.log.Debugf("Successfully deleted group '%s'", groupName)

	return nil
}

func (b *ldapUserManagement) getGroup(client LDAPExtendedClient, groupName string) (dn, name string, err error) {
	searchRequest := ldap.NewSearchRequest(
		b.provider.groupsBaseDN,
		ldap.ScopeWholeSubtree, ldap.NeverDerefAliases,
		1, 0, false,
		fmt.Sprintf("(&%s(%s=%s))", b.groupObjectClassFilter, b.provider.config.Attributes.GroupName, ldap.EscapeFilter(groupName)),
		[]string{b.provider.config.Attributes.GroupName},
		nil,
	)

	result, err := b.provider.search(client, searchRequest)
	if err != nil {
		return "", "", fmt.Errorf("error searching for group '%s': %w", groupName, err)
	}

	if len(result.Entries) == 0 {
		return "", "", fmt.Errorf("group '%s' not found: %w", groupName, ErrGroupNotFound)
	}

	return result.Entries[0].DN, b.provider.getUserGroupFromEntry(result.Entries[0]), nil
}

func (b *ldapUserManagement) groupMemberValue(userDN, username string) string {
	if strings.EqualFold(b.provider.config.Attributes.GroupMember, ldapAttributeMemberUID) {
		return username
	}

	return userDN
}

func (b *ldapUserManagement) groupExists(client LDAPExtendedClient, groupName string) (bool, error) {
	if _, err := b.provider.getGroupDN(client, groupName, b.groupObjectClassFilter); err != nil {
		if errors.Is(err, ErrGroupNotFound) {
			return false, nil
		}

		return false, err
	}

	return true, nil
}

func (b *ldapUserManagement) addUserToGroup(client LDAPExtendedClient, groupName, member string) error {
	groupDN, err := b.provider.getGroupDN(client, groupName, b.groupObjectClassFilter)
	if err != nil {
		return fmt.Errorf("failed to find group '%s': %w", groupName, err)
	}

	if ldapDNEqualFold(member, groupDN) {
		return fmt.Errorf("failed to add user '%s' to group '%s': %w", member, groupName, errGroupOwnDNAsMember)
	}

	if !b.isGroupMemberRequired() {
		return b.addUserToGroupModify(client, groupName, member, groupDN, "")
	}

	for attempt := 0; ; attempt++ {
		own, members, err := b.readGroupMembers(client, groupDN)
		if err != nil {
			return fmt.Errorf("failed to add user '%s' to group '%s': %w", member, groupName, err)
		}

		if ldapDNInSliceFold(member, members) {
			b.provider.log.Debugf("User is already a member of group '%s', nothing to add", groupName)

			return nil
		}

		if err = b.addUserToGroupModify(client, groupName, member, groupDN, own); err != nil && own != "" && attempt == 0 && isLDAPGroupMemberSwapConflict(err) {
			continue
		}

		return err
	}
}

func (b *ldapUserManagement) addUserToGroupModify(client LDAPExtendedClient, groupName, member, groupDN, own string) error {
	modifyRequest := ldap.NewModifyRequest(groupDN, nil)
	modifyRequest.Add(b.provider.config.Attributes.GroupMember, []string{member})

	if own != "" {
		modifyRequest.Delete(b.provider.config.Attributes.GroupMember, []string{own})
	}

	if err := b.provider.modify(client, modifyRequest); err != nil {
		if code := getLDAPResultCode(err); own == "" && (code == ldap.LDAPResultAttributeOrValueExists || code == ldap.LDAPResultEntryAlreadyExists) {
			b.provider.log.Debugf("User is already a member of group '%s', nothing to add", groupName)

			return nil
		}

		return fmt.Errorf("failed to add user '%s' to group '%s': %w", member, groupName, err)
	}

	return nil
}

func (b *ldapUserManagement) removeUserFromGroup(client LDAPExtendedClient, member, groupName string) error {
	groupDN, err := b.provider.getGroupDN(client, groupName, b.groupObjectClassFilter)
	if err != nil {
		if errors.Is(err, ErrGroupNotFound) {
			b.provider.log.Debugf("Group '%s' doesn't exist, nothing to remove", groupName)
			return nil
		}

		return fmt.Errorf("failed to check if group '%s' exists: %w", groupName, err)
	}

	if ldapDNEqualFold(member, groupDN) {
		return b.removeUserFromGroupError(member, groupName, errGroupOwnDNAsMember)
	}

	if !b.isGroupMemberRequired() {
		return b.removeUserFromGroupWithoutPlaceholder(client, member, groupName, groupDN)
	}

	for attempt := 0; ; attempt++ {
		own, members, err := b.readGroupMembers(client, groupDN)
		if err != nil {
			if getLDAPResultCode(err) == ldap.LDAPResultNoSuchObject {
				b.provider.log.Debugf("Group '%s' doesn't exist, nothing to remove", groupName)
				return nil
			}

			return fmt.Errorf("failed to check group membership for group '%s' on user '%s': %w", groupDN, member, err)
		}

		if !ldapDNInSliceFold(member, members) {
			b.provider.log.Debugf("User is not a member of group '%s', nothing to remove", groupName)
			return nil
		}

		swap := own == "" && ldapDNCountOtherFold(member, members) == 0

		if err = b.removeUserFromGroupModify(client, member, groupName, groupDN, swap); err != nil && swap && attempt == 0 && isLDAPGroupMemberSwapConflict(err) {
			continue
		}

		return err
	}
}

func (b *ldapUserManagement) removeUserFromGroupWithoutPlaceholder(client LDAPExtendedClient, member, groupName, groupDN string) error {
	isMember, err := b.hooks.isUserMemberOfGroup(client, member, groupDN)
	if err != nil {
		return fmt.Errorf("failed to check group membership for group '%s' on user '%s': %w", groupDN, member, err)
	}

	if !isMember {
		b.provider.log.Debugf("User is not a member of group '%s', nothing to remove", groupName)
		return nil
	}

	return b.removeUserFromGroupModify(client, member, groupName, groupDN, false)
}

func (b *ldapUserManagement) removeUserFromGroupModify(client LDAPExtendedClient, member, groupName, groupDN string, swap bool) error {
	modifyRequest := ldap.NewModifyRequest(groupDN, nil)

	if swap {
		modifyRequest.Add(b.provider.config.Attributes.GroupMember, []string{groupDN})
	}

	modifyRequest.Delete(b.provider.config.Attributes.GroupMember, []string{member})

	if err := b.provider.modify(client, modifyRequest); err != nil {
		return b.removeUserFromGroupError(member, groupName, err)
	}

	if b.removeUserFromGroupLogsSuccess {
		b.provider.log.Debugf("Removed user from group '%s'", groupName)
	}

	return nil
}

func (b *ldapUserManagement) removeUserFromGroupError(member, groupName string, err error) error {
	if b.removeUserFromGroupErrorIncludesUserDN {
		return fmt.Errorf("failed to remove user '%s' from group '%s': %w", member, groupName, err)
	}

	return fmt.Errorf("failed to remove user from group '%s': %w", groupName, err)
}

func (b *ldapUserManagement) isGroupMemberRequired() bool {
	return utils.IsStringInSliceFold(b.provider.config.Attributes.GroupMember, b.requiredGroupMemberAttributes())
}

func isLDAPObjectClassPosixGroup(class string) bool {
	return strings.EqualFold(class, ldapObjectClassPosixGroup)
}

func (b *ldapUserManagement) requiredGroupMemberAttributes() []string {
	return requiredGroupMemberAttributes(b.implementation, b.provider.config.UserManagement.GroupObjectClasses, b.provider.config.Attributes.GroupMember)
}

func requiredGroupMemberAttributes(implementation string, groupObjectClasses []string, groupMemberAttribute string) (attributes []string) {
	if implementation == schema.LDAPImplementationActiveDirectory {
		return nil
	}

	known := false

	for _, class := range groupObjectClasses {
		var attribute string

		switch {
		case strings.EqualFold(class, ldapObjectClassGroupOfNames):
			attribute = ldapAttributeMember
		case strings.EqualFold(class, ldapObjectClassGroupOfUniqueNames):
			attribute = ldapAttributeUniqueMember
		default:
			continue
		}

		known = true

		if !slices.Contains(attributes, attribute) {
			attributes = append(attributes, attribute)
		}
	}

	if known {
		return attributes
	}

	if strings.EqualFold(groupMemberAttribute, ldapAttributeMember) || strings.EqualFold(groupMemberAttribute, ldapAttributeUniqueMember) {
		return []string{groupMemberAttribute}
	}

	return nil
}

func (b *ldapUserManagement) readGroupMembers(client LDAPExtendedClient, groupDN string) (own string, members []string, err error) {
	searchRequest := ldap.NewSearchRequest(
		groupDN,
		ldap.ScopeBaseObject,
		ldap.NeverDerefAliases,
		0, 0, false,
		ldapBaseObjectFilter,
		[]string{b.provider.config.Attributes.GroupMember},
		nil,
	)

	searchResult, err := b.provider.search(client, searchRequest)
	if err != nil {
		return "", nil, fmt.Errorf("error occurred searching for group '%s': %w", groupDN, err)
	}

	if searchResult == nil || len(searchResult.Entries) == 0 {
		return "", nil, fmt.Errorf("error occurred searching for group '%s': the group entry was not returned", groupDN)
	}

	for _, value := range searchResult.Entries[0].GetEqualFoldAttributeValues(b.provider.config.Attributes.GroupMember) {
		if ldapDNEqualFold(value, groupDN) {
			own = value

			continue
		}

		members = append(members, value)
	}

	return own, members, nil
}

func isLDAPGroupMemberSwapConflict(err error) bool {
	code := getLDAPResultCode(err)

	return code == ldap.LDAPResultNoSuchAttribute || code == ldap.LDAPResultAttributeOrValueExists
}

func ldapDNEqualFold(a, b string) bool {
	dnA, errA := ldap.ParseDN(a)
	dnB, errB := ldap.ParseDN(b)

	if errA != nil || errB != nil {
		return strings.EqualFold(a, b)
	}

	return dnA.EqualFold(dnB)
}

func ldapDNInSliceFold(dn string, values []string) bool {
	return slices.ContainsFunc(values, func(value string) bool {
		return ldapDNEqualFold(dn, value)
	})
}

func ldapDNCountOtherFold(dn string, values []string) (count int) {
	for _, value := range values {
		if !ldapDNEqualFold(dn, value) {
			count++
		}
	}

	return count
}

func (b *ldapUserManagement) searchGroupMembership(client LDAPExtendedClient, member, groupDN string) (bool, error) {
	searchRequest := ldap.NewSearchRequest(
		groupDN,
		ldap.ScopeBaseObject,
		ldap.NeverDerefAliases,
		0, 0, false,
		fmt.Sprintf("(%s=%s)", b.provider.config.Attributes.GroupMember, ldap.EscapeFilter(member)),
		[]string{"dn"},
		nil,
	)

	searchResult, err := b.provider.search(client, searchRequest)
	if err != nil {
		var ldapErr *ldap.Error
		if errors.As(err, &ldapErr) && ldapErr.ResultCode == ldap.LDAPResultNoSuchObject {
			return false, nil
		}

		return false, err
	}

	return len(searchResult.Entries) > 0, nil
}

func (b *ldapUserManagement) checkUserUnique(client LDAPExtendedClient, selfDN, username, mail string) error {
	var terms, subject string

	attributes := b.provider.config.Attributes

	if username != "" {
		terms += fmt.Sprintf("(%s=%s)", attributes.Username, ldap.EscapeFilter(username))
		subject = "username or email"
	}

	if mail != "" && attributes.Mail != "" {
		terms += fmt.Sprintf("(%s=%s)", attributes.Mail, ldap.EscapeFilter(mail))

		if subject == "" {
			subject = "email"
		}
	}

	if username != "" && attributes.Mail != "" {
		terms += fmt.Sprintf("(%s=%s)", attributes.Mail, ldap.EscapeFilter(username))
	}

	if mail != "" && attributes.Mail != "" {
		terms += fmt.Sprintf("(%s=%s)", attributes.Username, ldap.EscapeFilter(mail))
	}

	searchRequest := ldap.NewSearchRequest(
		b.provider.usersBaseDN,
		ldap.ScopeWholeSubtree,
		ldap.NeverDerefAliases,
		0, 0, false,
		fmt.Sprintf("(&%s(|%s))", b.userObjectClassFilter, terms),
		[]string{"dn"},
		nil,
	)

	searchResult, err := b.provider.search(client, searchRequest)
	if err != nil {
		return fmt.Errorf("failed to check whether the %s is in use: %w", subject, err)
	}

	if searchResult == nil {
		return fmt.Errorf("failed to check whether the %s is in use: the search returned no result", subject)
	}

	for _, entry := range searchResult.Entries {
		if selfDN != "" && strings.EqualFold(entry.DN, selfDN) {
			continue
		}

		return fmt.Errorf("%w: the entry '%s' has the same %s", ErrUserExists, entry.DN, subject)
	}

	return nil
}

func (b *ldapUserManagement) getUserGroupsForUpdate(client LDAPExtendedClient, username string, profile *ldapUserProfile) ([]string, error) {
	memberOfMode := b.provider.config.GroupSearchMode == schema.LDAPGroupSearchModeMemberOf

	if memberOfMode && len(profile.MemberOf) == 0 {
		return nil, nil
	}

	searchRequest := ldap.NewSearchRequest(
		b.provider.groupsBaseDN,
		ldap.ScopeWholeSubtree,
		ldap.NeverDerefAliases,
		0, 0, false,
		b.provider.resolveGroupsFilter(username, profile),
		b.provider.groupsAttributes,
		nil,
	)

	searchResult, err := b.provider.search(client, searchRequest)
	if err != nil {
		return nil, fmt.Errorf("failed to search for user's current groups: %w", err)
	}

	var groups []string

	for _, entry := range searchResult.Entries {
		if memberOfMode && !utils.IsStringInSliceFold(entry.DN, profile.MemberOf) {
			continue
		}

		if group := b.provider.getUserGroupFromEntry(entry); group != "" {
			groups = append(groups, group)
		}
	}

	return groups, nil
}

func (b *ldapUserManagement) getCurrentUserGroups(client LDAPExtendedClient, member string) ([]string, error) {
	searchRequest := ldap.NewSearchRequest(
		b.provider.groupsBaseDN,
		ldap.ScopeWholeSubtree,
		ldap.NeverDerefAliases,
		0, 0, false,
		fmt.Sprintf("(%s=%s)", b.provider.config.Attributes.GroupMember, ldap.EscapeFilter(member)),
		[]string{b.provider.config.Attributes.GroupName},
		nil,
	)

	searchResult, err := b.provider.search(client, searchRequest)
	if err != nil {
		return nil, fmt.Errorf("failed to search for user's current groups: %w", err)
	}

	var groups []string

	for _, entry := range searchResult.Entries {
		groupName := entry.GetAttributeValue(b.provider.config.Attributes.GroupName)
		if groupName != "" {
			groups = append(groups, groupName)
		}
	}

	return groups, nil
}

func (b *ldapUserManagement) getClient() (LDAPExtendedClient, error) {
	return b.provider.factory.GetClient(WithPermitUnauthenticatedBind(b.provider.config.PermitUnauthenticatedBind))
}

func (b *ldapUserManagement) releaseClient(client LDAPExtendedClient) {
	if err := b.provider.factory.ReleaseClient(client); err != nil {
		b.provider.log.WithError(err).Warn("Error occurred releasing the LDAP client")
	}
}

func ldapDeleteEmptyStringExtra(extra map[string]any) {
	for key, value := range extra {
		if str, ok := value.(string); ok && str == "" {
			delete(extra, key)
		}
	}
}
