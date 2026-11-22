// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"errors"
	"fmt"

	"github.com/go-ldap/ldap/v3"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

const rfc2307bisGroupObjectClassFilter = "(|(objectClass=groupOfNames)(objectClass=groupOfUniqueNames)(objectClass=posixGroup))"

// RFC2307bisUserManagement is the UserManagementProvider implementation for the RFC2307bis, FreeIPA, LLDAP, and GLAuth LDAP implementations.
type RFC2307bisUserManagement struct {
	ldapUserManagement
}

func newRFC2307bisUserManagement(provider *LDAPUserProvider) *RFC2307bisUserManagement {
	r := &RFC2307bisUserManagement{
		ldapUserManagement: ldapUserManagement{
			provider:                               provider,
			implementation:                         schema.LDAPImplementationRFC2307bis,
			groupObjectClassFilter:                 rfc2307bisGroupObjectClassFilter,
			numericAttributeValues:                 false,
			deleteUserFollowsReferrals:             true,
			removeUserFromGroupErrorIncludesUserDN: true,
			removeUserFromGroupLogsSuccess:         true,
		},
	}

	r.hooks = r

	return r
}

// AddUser creates a new user.
//
//nolint:gocyclo
func (r *RFC2307bisUserManagement) AddUser(userData *UserDetailsExtended) (err error) {
	if userData == nil || userData.UserDetails == nil {
		return fmt.Errorf("userData and userData.UserDetails cannot be nil")
	}

	if err = r.ValidateUserData(userData); err != nil {
		return fmt.Errorf("validation failed for user '%s': %w", userData.Username, err)
	}

	if userData.Password == "" {
		return fmt.Errorf("password is required to create user '%s'", userData.Username)
	}

	var client LDAPExtendedClient
	if client, err = r.provider.factory.GetClient(); err != nil {
		return fmt.Errorf("unable to create user '%s': %w", userData.Username, err)
	}

	defer func() {
		if err := r.provider.factory.ReleaseClient(client); err != nil {
			r.provider.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	userDN, err := r.provider.BuildUserDN(userData)
	if err != nil {
		return fmt.Errorf("unable to build DN for user '%s': %w", userData.Username, err)
	}

	addRequest := ldap.NewAddRequest(userDN, nil)

	addRequest.Attribute(ldapAttrObjectClass, r.GetDefaultUserObjectClasses())

	if r.provider.config.UserManagement.CreatedUsersRDNFormat != "" &&
		r.provider.config.UserManagement.CreatedUsersRDNAttribute != r.provider.config.Attributes.Username {
		r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.Username, userData.GetUsername())
	}

	r.addAttributeIfPresent(addRequest, ldapAttrCommonName, userData.CommonName)
	r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.FamilyName, userData.FamilyName)
	r.addAttributeIfPresent(addRequest, ldapAttributeUserPassword, userData.Password)

	r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.Nickname, userData.Nickname)
	r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.MiddleName, userData.MiddleName)
	r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.Gender, userData.Gender)
	r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.Birthdate, userData.Birthdate)
	r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.ZoneInfo, userData.ZoneInfo)
	r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.PhoneNumber, userData.PhoneNumber)
	r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.PhoneExtension, userData.PhoneExtension)

	r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.Locale, userData.GetLocale())
	r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.Profile, userData.GetProfile())
	r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.Picture, userData.GetPicture())
	r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.Website, userData.GetWebsite())

	if userData.Address != nil {
		r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.StreetAddress, userData.Address.StreetAddress)
		r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.Locality, userData.Address.Locality)
		r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.Region, userData.Address.Region)
		r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.PostalCode, userData.Address.PostalCode)
		r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.Country, userData.Address.Country)
	}

	if len(userData.Emails) > 0 {
		addRequest.Attribute(r.provider.config.Attributes.Mail, []string{userData.Emails[0]})
	}

	if userData.GivenName != "" {
		addRequest.Attribute(r.provider.config.Attributes.GivenName, []string{userData.GivenName})
	}

	if userData.Extra != nil {
		for jsonKey, value := range userData.Extra {
			if value == nil {
				continue
			}

			ldapAttr := r.getLDAPAttributeForExtraField(jsonKey)
			if ldapAttr == "" {
				r.provider.log.Warnf("No LDAP attribute mapping found for extra field '%s', skipping", jsonKey)
				continue
			}

			r.addAttributeIfPresent(addRequest, ldapAttr, r.normalizeExtraAttributes(value))
		}
	}

	// Attempt to build displayName from other attributes.
	if userData.GetDisplayName() == "" {
		//nolint:gocritic
		if userData.GetGivenName() != "" && userData.GetFamilyName() != "" {
			userData.DisplayName = fmt.Sprintf("%s %s", userData.GetGivenName(), userData.GetFamilyName())
		} else if userData.GetGivenName() != "" {
			userData.DisplayName = userData.GetGivenName()
		} else if userData.GetFamilyName() != "" {
			userData.DisplayName = userData.GetFamilyName()
		}
	}

	if userData.GetDisplayName() != "" {
		r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.DisplayName, userData.GetDisplayName())
	}

	if err = client.Add(addRequest); err != nil {
		return fmt.Errorf("failed to add user '%s': %w", userData.Username, err)
	}

	if len(userData.Groups) > 0 {
		if err = r.UpdateUserGroups(userData.Username, userData.Groups); err != nil {
			return fmt.Errorf("failed to assign groups for user '%s': %w", userData.Username, err)
		}
	}

	return nil
}

// AddGroup creates a new group in LDAP.
func (r *RFC2307bisUserManagement) AddGroup(groupName string) error {
	var (
		client LDAPExtendedClient
		err    error
	)
	if client, err = r.provider.factory.GetClient(); err != nil {
		return fmt.Errorf("unable to get LDAP client for group creation: %w", err)
	}

	defer func() {
		if err := r.provider.factory.ReleaseClient(client); err != nil {
			r.provider.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	groupDN := r.provider.BuildGroupDN(groupName)

	// Check if group already exists.
	exists, err := r.groupExists(client, groupName)
	if err != nil {
		return fmt.Errorf("failed to check if group '%s' exists: %w", groupName, err)
	}

	if exists {
		return fmt.Errorf("error creating group '%s': %w", groupName, ErrGroupExists)
	}

	if err := r.createGroupInternal(client, groupName, groupDN); err != nil {
		return err
	}

	r.provider.log.Debugf("Successfully created group '%s'", groupName)

	return nil
}

// createGroupInternal creates a group in LDAP using an existing client connection.
func (r *RFC2307bisUserManagement) createGroupInternal(client LDAPExtendedClient, groupName, groupDN string) error {
	addRequest := ldap.NewAddRequest(groupDN, nil)

	addRequest.Attribute("objectClass", r.GetDefaultGroupObjectClasses())
	addRequest.Attribute(r.provider.config.Attributes.GroupName, []string{groupName})

	// groupOfNames requires at least one member, so we add a placeholder.
	placeholderDN := fmt.Sprintf("cn=placeholder,%s", r.provider.config.BaseDN)
	addRequest.Attribute(r.provider.config.Attributes.GroupMember, []string{placeholderDN})

	if err := client.Add(addRequest); err != nil {
		if getLDAPResultCode(err) == ldap.LDAPResultEntryAlreadyExists {
			return fmt.Errorf("error creating group '%s': %w", groupName, ErrGroupExists)
		}

		return fmt.Errorf("failed to create group '%s': %w", groupName, err)
	}

	return nil
}

func (r *RFC2307bisUserManagement) getGroupObject(client LDAPExtendedClient, groupDN string) (*ldap.Entry, error) {
	searchRequest := ldap.NewSearchRequest(
		groupDN,
		ldap.ScopeBaseObject, ldap.NeverDerefAliases,
		1, 0, false,
		rfc2307bisGroupObjectClassFilter,
		[]string{"cn", "member", "uniqueMember", "gidNumber"},
		nil,
	)

	searchResult, err := r.provider.search(client, searchRequest)
	if err != nil {
		if ldapErr, ok := errors.AsType[*ldap.Error](err); ok && ldapErr.ResultCode == ldap.LDAPResultNoSuchObject {
			return nil, nil
		}

		return nil, fmt.Errorf("error occurred searching for group '%s': %w", groupDN, err)
	}

	if len(searchResult.Entries) == 0 {
		return nil, nil
	}

	//TODO: make sure the first element is the proper group; **somehow**.
	return searchResult.Entries[0], nil
}

// isUserMemberOfGroup checks if a user is already a member of a group.
func (r *RFC2307bisUserManagement) isUserMemberOfGroup(client LDAPExtendedClient, userDN, groupDN string) (bool, error) {
	group, err := r.getGroupObject(client, groupDN)
	if err != nil {
		return false, err
	}

	if group == nil {
		return false, nil
	}

	members := group.GetAttributeValues(r.provider.config.Attributes.GroupMember)
	for _, member := range members {
		if member == userDN {
			return true, nil
		}
	}

	return false, nil
}

func (r *RFC2307bisUserManagement) normalizeExtraAttributes(value any) interface{} {
	switch v := value.(type) {
	case bool:
		if v {
			return BooleanValueTrue
		}

		return BooleanValueFalse
	case []interface{}:
		result := make([]string, 0, len(v))
		for _, item := range v {
			result = append(result, r.normalizeExtraAttributeValue(item))
		}

		return result
	case []string:
		return v
	default:
		return fmt.Sprintf("%v", value)
	}
}

func (r *RFC2307bisUserManagement) normalizeExtraAttributeValue(value any) string {
	var ldapValue string

	switch v := value.(type) {
	case bool:
		if v {
			ldapValue = BooleanValueTrue
		} else {
			ldapValue = BooleanValueFalse
		}
	default:
		ldapValue = fmt.Sprintf("%v", value)
	}

	return ldapValue
}
