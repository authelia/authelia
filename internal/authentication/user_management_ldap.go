// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"errors"
	"fmt"
	"strings"

	"github.com/go-ldap/ldap/v3"

	"github.com/authelia/authelia/v4/internal/utils"
)

type ldapUserManagement struct {
	provider *LDAPUserProvider
	hooks    ldapUserManagementHooks

	implementation         string
	groupObjectClassFilter string

	numericAttributeValues                 bool
	deleteUserFollowsReferrals             bool
	removeUserFromGroupErrorIncludesUserDN bool
	removeUserFromGroupLogsSuccess         bool
}

type ldapUserManagementHooks interface {
	normalizeExtraAttributes(value any) any
	isUserMemberOfGroup(client LDAPExtendedClient, userDN, groupDN string) (bool, error)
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

	if userData.CommonName == "" {
		if userData.GetGivenName() != "" {
			userData.CommonName = fmt.Sprintf("%s %s", userData.GetGivenName(), userData.GetFamilyName())
		} else {
			userData.CommonName = userData.GetFamilyName()
		}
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

	return nil
}

// buildAttributeValueMap creates a map of attribute names to their values from UserDetailsExtended.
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
	if client, err = b.provider.factory.GetClient(); err != nil {
		return fmt.Errorf("unable to update user '%s': %w", username, err)
	}

	defer func() {
		if err := b.provider.factory.ReleaseClient(client); err != nil {
			b.provider.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	profile, err := b.provider.getUserProfile(client, username)
	if err != nil {
		return fmt.Errorf("unable to retrieve user profile for update of user '%s': %w", username, err)
	}

	modifyRequest := ldap.NewModifyRequest(profile.DN, nil)

	for _, field := range updateMask {
		switch {
		case field == AttributeGivenName:
			b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.GivenName, userData.GivenName)
		case field == AttributeFamilyName:
			b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.FamilyName, userData.FamilyName)
		case field == AttributeMiddleName:
			b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.MiddleName, userData.MiddleName)
		case field == AttributeNickname:
			b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Nickname, userData.Nickname)
		case field == AttributeGender:
			b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Gender, userData.Gender)
		case field == AttributeBirthdate:
			b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Birthdate, userData.Birthdate)
		case field == AttributeZoneInfo:
			b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.ZoneInfo, userData.ZoneInfo)
		case field == AttributePhoneNumber:
			b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.PhoneNumber, userData.PhoneNumber)
		case field == AttributePhoneExtension:
			b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.PhoneExtension, userData.PhoneExtension)
		case field == AttributeLocale:
			b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Locale, userData.GetLocale())
		case field == AttributeProfile:
			b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Profile, userData.GetProfile())
		case field == AttributePicture:
			b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Picture, userData.GetPicture())
		case field == AttributeWebsite:
			b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Website, userData.GetWebsite())
		case field == AttributeDisplayName:
			if userData.GetDisplayName() != "" {
				b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.DisplayName, userData.GetDisplayName())
			}
		case field == AttributeMail:
			//TODO: handle multiple emails, this will require authelia-internal "primary" email tracking. See https://github.com/authelia/authelia/discussions/6093
			if len(userData.Emails) > 0 {
				b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Mail, userData.Emails[0])
			}
		case field == AttributeGroups:
			if userData.GetGroups() != nil {
				if err := b.UpdateUserGroups(username, userData.GetGroups()); err != nil {
					return err
				}
			}
		case strings.HasPrefix(field, PrefixAttributeExtra):
			extraField := strings.TrimPrefix(field, PrefixAttributeExtra)

			if userData.Extra != nil {
				if value, exists := userData.Extra[extraField]; exists && value != nil {
					ldapAttr := b.getLDAPAttributeForExtraField(extraField)
					if ldapAttr == "" {
						b.provider.log.Warnf("No LDAP attribute mapping found for extra field '%s', skipping", extraField)
						continue
					}

					b.replaceAttributeIfPresent(modifyRequest, ldapAttr, b.hooks.normalizeExtraAttributes(value))
				}
			}
		case field == AttributeAddress:
			if userData.Address != nil {
				b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.StreetAddress, userData.Address.StreetAddress)
				b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Locality, userData.Address.Locality)
				b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Region, userData.Address.Region)
				b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.PostalCode, userData.Address.PostalCode)
				b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Country, userData.Address.Country)
			}
		case strings.HasPrefix(field, PrefixAttributeAddress):
			if userData.Address != nil {
				subField := strings.TrimPrefix(field, PrefixAttributeAddress)
				switch subField {
				case AttributeAddressStreetAddress:
					b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.StreetAddress, userData.Address.StreetAddress)
				case AttributeAddressLocality:
					b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Locality, userData.Address.Locality)
				case AttributeAddressRegion:
					b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Region, userData.Address.Region)
				case AttributeAddressPostalCode:
					b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.PostalCode, userData.Address.PostalCode)
				case AttributeAddressCountry:
					b.replaceAttributeIfPresent(modifyRequest, b.provider.config.Attributes.Country, userData.Address.Country)
				}
			}
		}
	}

	if len(modifyRequest.Changes) == 0 {
		b.provider.log.Debugf("No changes detected for user '%s', skipping update", username)
		return nil
	}

	if err = b.provider.modify(client, modifyRequest); err != nil {
		if errorCode := getLDAPResultCode(err); errorCode != -1 {
			switch errorCode {
			case ldap.LDAPResultNoSuchAttribute:
				return nil
			case ldap.LDAPResultNoSuchObject:
				return fmt.Errorf("unable to update user '%s': %w", username, ErrUserNotFound)
			case ldap.LDAPResultInvalidAttributeSyntax:
				return fmt.Errorf("invalid attribute syntax: %v", err)
			}
		}

		return fmt.Errorf("unable to update user '%s': %w", username, err)
	}

	return nil
}

// DeleteUser deletes a user.
func (b *ldapUserManagement) DeleteUser(username string) (err error) {
	var client LDAPExtendedClient
	if client, err = b.provider.factory.GetClient(); err != nil {
		return fmt.Errorf("unable to delete user '%s': %w", username, err)
	}

	defer func() {
		if err := b.provider.factory.ReleaseClient(client); err != nil {
			b.provider.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	profile, err := b.provider.getUserProfile(client, username)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			b.provider.log.Debugf("User '%s' not found for deletion.", username)
		}

		return fmt.Errorf("unable to retrieve user profile for deletion of user '%s': %w", username, err)
	}

	deleteRequest := ldap.NewDelRequest(profile.DN, nil)
	if err = client.Del(deleteRequest); err != nil {
		if b.deleteUserFollowsReferrals {
			if referral, ok := b.provider.getReferral(err); ok {
				return b.handleReferralDelete(referral, deleteRequest)
			}
		}

		return fmt.Errorf("unable to delete user '%s': %w", username, err)
	}

	b.provider.log.Debugf("User '%s' was successfully deleted.", username)

	return nil
}

func (b *ldapUserManagement) handleReferralDelete(referral string, deleteRequest *ldap.DelRequest) error {
	b.provider.log.Debugf("Attempting Delete on referred URL %s", referral)

	clientRef, err := b.provider.factory.GetClient(WithAddress(referral))
	if err != nil {
		return fmt.Errorf("error occurred connecting to referred LDAP server '%s': %w", referral, err)
	}

	defer func() {
		if err := b.provider.factory.ReleaseClient(clientRef); err != nil {
			b.provider.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	if err = clientRef.Del(deleteRequest); err != nil {
		return fmt.Errorf("error occurred performing delete on referred LDAP server '%s': %w", referral, err)
	}

	return nil
}

func (b *ldapUserManagement) replaceAttributeIfPresent(req *ldap.ModifyRequest, ldapAttr string, value interface{}) {
	if ldapAttr == "" {
		return
	}

	if value == nil {
		req.Delete(ldapAttr, []string{})
		return
	}

	switch v := value.(type) {
	case string:
		if v == "" {
			req.Delete(ldapAttr, []string{})
		} else {
			req.Replace(ldapAttr, []string{v})
		}
	case []string:
		if len(v) == 0 {
			req.Delete(ldapAttr, []string{})
		} else {
			req.Replace(ldapAttr, v)
		}
	case int, int32, int64, float32, float64:
		if b.numericAttributeValues {
			req.Replace(ldapAttr, []string{fmt.Sprintf("%v", v)})
		}
	}
}

func (b *ldapUserManagement) addAttributeIfPresent(req *ldap.AddRequest, ldapAttr string, value interface{}) {
	if ldapAttr == "" {
		return
	}

	if value == nil {
		return
	}

	switch v := value.(type) {
	case string:
		if v == "" {
			return
		}

		req.Attribute(ldapAttr, []string{v})
	case []string:
		if len(v) == 0 {
			return
		}

		req.Attribute(ldapAttr, v)
	case int, int32, int64, float32, float64:
		if b.numericAttributeValues {
			req.Attribute(ldapAttr, []string{fmt.Sprintf("%v", v)})
		}
	}
}

// getLDAPAttributeForExtraField returns the LDAP attribute name for an extra field.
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
//
//nolint:gocyclo
func (b *ldapUserManagement) UpdateUserGroups(username string, groups []string) error {
	if username == "" {
		return fmt.Errorf("username cannot be empty")
	}

	var (
		client LDAPExtendedClient
		err    error
	)
	if client, err = b.provider.factory.GetClient(); err != nil {
		return fmt.Errorf("unable to get LDAP client for group update: %w", err)
	}

	defer func() {
		if err := b.provider.factory.ReleaseClient(client); err != nil {
			b.provider.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	profile, err := b.provider.getUserProfile(client, username)
	if err != nil {
		return fmt.Errorf("unable to retrieve user profile for group update of user '%s': %w", username, err)
	}

	userDN := profile.DN

	currentUserGroups, err := b.getCurrentUserGroups(client, userDN)
	if err != nil {
		return fmt.Errorf("unable to retrieve current groups for user '%s': %w", username, err)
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

	var groupsToAdd, groupsToRemove []string

	for group := range targetGroupsMap {
		if !currentGroupsMap[group] {
			groupsToAdd = append(groupsToAdd, group)
		}
	}

	for group := range currentGroupsMap {
		if !targetGroupsMap[group] {
			groupsToRemove = append(groupsToRemove, group)
		}
	}

	for _, groupName := range groupsToAdd {
		exists, err := b.groupExists(client, groupName)
		if err != nil {
			return fmt.Errorf("failed to check group existence for group '%s'", groupName)
		}

		if !exists {
			return fmt.Errorf("group '%s' does not exist: %w", groupName, ErrGroupNotFound)
		}
	}

	b.provider.log.Debugf("Group update for user '%s': adding %d groups, removing %d groups",
		username, len(groupsToAdd), len(groupsToRemove))

	var errs []error

	for _, groupName := range groupsToRemove {
		if err := b.removeUserFromGroup(client, userDN, groupName); err != nil {
			b.provider.log.WithError(err).Errorf("Failed to remove user '%s' from group '%s'", username, groupName)
			errs = append(errs, err)
		}
	}

	for _, groupName := range groupsToAdd {
		if err := b.addUserToGroup(client, groupName, userDN); err != nil {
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
	if client, err = b.provider.factory.GetClient(); err != nil {
		return nil, fmt.Errorf("unable to get LDAP client for listing groups: %w", err)
	}

	defer func() {
		if err := b.provider.factory.ReleaseClient(client); err != nil {
			b.provider.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	searchRequest := ldap.NewSearchRequest(
		b.provider.groupsBaseDN,
		ldap.ScopeSingleLevel,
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

// DeleteGroup deletes a group in LDAP.
func (b *ldapUserManagement) DeleteGroup(groupName string) error {
	var (
		client LDAPExtendedClient
		err    error
	)

	if client, err = b.provider.factory.GetClient(); err != nil {
		return fmt.Errorf("unable to get LDAP client for group deletion: %w", err)
	}

	defer func() {
		if err := b.provider.factory.ReleaseClient(client); err != nil {
			b.provider.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	groupDN, err := b.provider.getGroupDN(client, groupName, b.groupObjectClassFilter)
	if err != nil {
		if errors.Is(err, ErrGroupNotFound) {
			b.provider.log.Debugf("Group '%s' doesn't exist, nothing to delete", groupName)
			return ErrGroupNotFound
		}

		return fmt.Errorf("failed to check if group '%s' exists: %w", groupName, err)
	}

	deleteRequest := ldap.NewDelRequest(groupDN, nil)

	if err := client.Del(deleteRequest); err != nil {
		return fmt.Errorf("failed to delete group '%s': %w", groupName, err)
	}

	b.provider.log.Debugf("Successfully deleted group '%s'", groupName)

	return nil
}

// groupExists checks if a group exists in LDAP.
func (b *ldapUserManagement) groupExists(client LDAPExtendedClient, groupName string) (bool, error) {
	if _, err := b.provider.getGroupDN(client, groupName, b.groupObjectClassFilter); err != nil {
		if errors.Is(err, ErrGroupNotFound) {
			return false, nil
		}

		return false, err
	}

	return true, nil
}

// addUserToGroup adds a user to a group.
func (b *ldapUserManagement) addUserToGroup(client LDAPExtendedClient, groupName, userDN string) error {
	groupDN, err := b.provider.getGroupDN(client, groupName, b.groupObjectClassFilter)
	if err != nil {
		return fmt.Errorf("failed to find group '%s': %w", groupName, err)
	}

	modifyRequest := ldap.NewModifyRequest(groupDN, nil)
	modifyRequest.Add(b.provider.config.Attributes.GroupMember, []string{userDN})

	if err := client.Modify(modifyRequest); err != nil {
		return fmt.Errorf("failed to add user '%s' to group '%s': %w", userDN, groupName, err)
	}

	return nil
}

// removeUserFromGroup removes a user from a group.
func (b *ldapUserManagement) removeUserFromGroup(client LDAPExtendedClient, userDN, groupName string) error {
	groupDN, err := b.provider.getGroupDN(client, groupName, b.groupObjectClassFilter)
	if err != nil {
		if errors.Is(err, ErrGroupNotFound) {
			b.provider.log.Debugf("Group '%s' doesn't exist, nothing to remove", groupName)
			return nil
		}

		return fmt.Errorf("failed to check if group '%s' exists: %w", groupName, err)
	}

	isMember, err := b.hooks.isUserMemberOfGroup(client, userDN, groupDN)
	if err != nil {
		return fmt.Errorf("failed to check group membership for group '%s' on user '%s': %w", groupDN, userDN, err)
	}

	if !isMember {
		b.provider.log.Debugf("User is not a member of group '%s', nothing to remove", groupName)
		return nil
	}

	modifyRequest := ldap.NewModifyRequest(groupDN, nil)

	modifyRequest.Delete(b.provider.config.Attributes.GroupMember, []string{userDN})

	if err := client.Modify(modifyRequest); err != nil {
		if b.removeUserFromGroupErrorIncludesUserDN {
			return fmt.Errorf("failed to remove user '%s' from group '%s': %w", userDN, groupName, err)
		}

		return fmt.Errorf("failed to remove user from group '%s': %w", groupName, err)
	}

	if b.removeUserFromGroupLogsSuccess {
		b.provider.log.Debugf("Removed user from group '%s'", groupName)
	}

	return nil
}

// getCurrentUserGroups retrieves all groups that the user currently belongs to.
func (b *ldapUserManagement) getCurrentUserGroups(client LDAPExtendedClient, userDN string) ([]string, error) {
	searchRequest := ldap.NewSearchRequest(
		b.provider.groupsBaseDN,
		ldap.ScopeWholeSubtree,
		ldap.NeverDerefAliases,
		0, 0, false,
		fmt.Sprintf("(%s=%s)", b.provider.config.Attributes.GroupMember, ldap.EscapeFilter(userDN)),
		[]string{b.provider.config.Attributes.GroupName},
		nil,
	)

	searchResult, err := client.Search(searchRequest)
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

func (p *LDAPUserProvider) getReferral(err error) (referral string, ok bool) {
	if !p.config.PermitReferrals {
		return "", false
	}

	return ldapGetReferral(err)
}
