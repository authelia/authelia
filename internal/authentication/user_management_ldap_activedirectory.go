// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"errors"
	"fmt"
	"strings"

	"github.com/go-ldap/ldap/v3"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

const activeDirectoryGroupObjectClassFilter = "(objectClass=group)"

// ActiveDirectoryUserManagement is the UserManagementProvider implementation for the Active Directory LDAP implementation.
type ActiveDirectoryUserManagement struct {
	ldapUserManagement
}

func newActiveDirectoryUserManagement(provider *LDAPUserProvider) *ActiveDirectoryUserManagement {
	a := &ActiveDirectoryUserManagement{
		ldapUserManagement: ldapUserManagement{
			provider:                               provider,
			implementation:                         schema.LDAPImplementationActiveDirectory,
			groupObjectClassFilter:                 activeDirectoryGroupObjectClassFilter,
			numericAttributeValues:                 true,
			deleteUserFollowsReferrals:             false,
			removeUserFromGroupErrorIncludesUserDN: false,
			removeUserFromGroupLogsSuccess:         false,
		},
	}

	a.hooks = a

	return a
}

// AddUser creates a new user.
//
//nolint:gocyclo
func (a *ActiveDirectoryUserManagement) AddUser(userData *UserDetailsExtended) (err error) {
	if userData == nil || userData.UserDetails == nil {
		return fmt.Errorf("userData and userData.UserDetails cannot be nil")
	}

	if err = a.ValidateUserData(userData); err != nil {
		return fmt.Errorf("validation failed for user '%s': %w", userData.Username, err)
	}

	if userData.Password == "" {
		return fmt.Errorf("password is required to create user '%s'", userData.Username)
	}

	var client LDAPExtendedClient
	if client, err = a.provider.factory.GetClient(); err != nil {
		return fmt.Errorf("unable to create user '%s': %w", userData.Username, err)
	}

	defer func() {
		if err := a.provider.factory.ReleaseClient(client); err != nil {
			a.provider.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	var userDN string

	if userDN, err = a.provider.BuildUserDN(userData); err != nil {
		return fmt.Errorf("unable to build DN for user '%s': %w", userData.Username, err)
	}

	var dn *ldap.DN

	if dn, err = ldap.ParseDN(userDN); err != nil {
		return fmt.Errorf("unable to parse DN for user '%s': %w", userData.Username, err)
	}

	if len(dn.RDNs) > 0 && len(dn.RDNs[0].Attributes) > 0 {
		if rdn := dn.RDNs[0].Attributes[0]; strings.EqualFold(rdn.Type, ldapAttrCommonName) {
			userData.CommonName = rdn.Value
		}
	}

	addRequest := ldap.NewAddRequest(userDN, nil)

	addRequest.Attribute(ldapAttrObjectClass, a.GetDefaultUserObjectClasses())

	a.addAttributeIfPresent(addRequest, ldapAttrCommonName, userData.CommonName)
	a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.Username, userData.Username)
	a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.FamilyName, userData.FamilyName)

	var pwdEncoded string
	if pwdEncoded, err = encodingUTF16LittleEndian.NewEncoder().String(fmt.Sprintf("\"%s\"", userData.Password)); err != nil {
		return fmt.Errorf("error occurred encoding password for user '%s': %w", userData.Username, err)
	}

	addRequest.Attribute(ldapAttributeUnicodePwd, []string{pwdEncoded})

	// Set userAccountControl to 512 (normal enabled account).
	// 512 = ADS_UF_NORMAL_ACCOUNT.
	addRequest.Attribute("userAccountControl", []string{"512"})

	if userData.GivenName != "" {
		addRequest.Attribute(a.provider.config.Attributes.GivenName, []string{userData.GivenName})
	}

	if userData.GetDisplayName() != "" {
		addRequest.Attribute(a.provider.config.Attributes.DisplayName, []string{userData.GetDisplayName()})
	}

	if len(userData.Emails) > 0 {
		addRequest.Attribute(a.provider.config.Attributes.Mail, []string{userData.Emails[0]})
	}

	a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.Nickname, userData.Nickname)
	a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.MiddleName, userData.MiddleName)
	a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.Gender, userData.Gender)
	a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.Birthdate, userData.Birthdate)
	a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.ZoneInfo, userData.ZoneInfo)
	a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.PhoneNumber, userData.PhoneNumber)
	a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.PhoneExtension, userData.PhoneExtension)

	a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.Locale, userData.GetLocale())
	a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.Profile, userData.GetProfile())
	a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.Picture, userData.GetPicture())
	a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.Website, userData.GetWebsite())

	if userData.Address != nil {
		a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.StreetAddress, userData.Address.StreetAddress)
		a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.Locality, userData.Address.Locality)
		a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.Region, userData.Address.Region)
		a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.PostalCode, userData.Address.PostalCode)
		a.addAttributeIfPresent(addRequest, a.provider.config.Attributes.Country, userData.Address.Country)
	}

	if userData.Extra != nil {
		for jsonKey, value := range userData.Extra {
			if value == nil {
				continue
			}

			ldapAttr := a.getLDAPAttributeForExtraField(jsonKey)
			if ldapAttr == "" {
				a.provider.log.Warnf("No LDAP attribute mapping found for extra field '%s', skipping", jsonKey)
				continue
			}

			a.addAttributeIfPresent(addRequest, ldapAttr, a.normalizeExtraAttributes(value))
		}
	}

	var controls []ldap.Control

	switch {
	case client.Discovery().Controls.MsftPwdPolHints:
		controls = append(controls, &controlMsftServerPolicyHints{ldapOIDControlMsftServerPolicyHints})
	case client.Discovery().Controls.MsftPwdPolHintsDeprecated:
		controls = append(controls, &controlMsftServerPolicyHints{ldapOIDControlMsftServerPolicyHintsDeprecated})
	}

	if len(controls) > 0 {
		addRequest.Controls = controls
	}

	if err = client.Add(addRequest); err != nil {
		return fmt.Errorf("unable to add user '%s': %w", userData.Username, err)
	}

	if len(userData.Groups) > 0 {
		if err = a.UpdateUserGroups(userData.Username, userData.Groups); err != nil {
			return fmt.Errorf("failed to assign groups for user '%s': %w", userData.Username, err)
		}
	}

	return nil
}

// AddGroup creates a new group in Active Directory.
func (a *ActiveDirectoryUserManagement) AddGroup(groupName string) error {
	var (
		client LDAPExtendedClient
		err    error
	)
	if client, err = a.provider.factory.GetClient(); err != nil {
		return fmt.Errorf("unable to get LDAP client for group creation: %w", err)
	}

	defer func() {
		if err := a.provider.factory.ReleaseClient(client); err != nil {
			a.provider.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	groupDN := a.provider.BuildGroupDN(groupName)

	exists, err := a.groupExists(client, groupName)
	if err != nil {
		return fmt.Errorf("failed to check if group '%s' exists: %w", groupName, err)
	}

	if exists {
		return fmt.Errorf("error creating group '%s': %w", groupName, ErrGroupExists)
	}

	addRequest := ldap.NewAddRequest(groupDN, nil)

	addRequest.Attribute(ldapAttrObjectClass, a.GetDefaultGroupObjectClasses())
	addRequest.Attribute(a.provider.config.Attributes.GroupName, []string{groupName})

	addRequest.Attribute(a.provider.config.Attributes.Username, []string{groupName})

	if err := client.Add(addRequest); err != nil {
		if getLDAPResultCode(err) == ldap.LDAPResultEntryAlreadyExists {
			return fmt.Errorf("error creating group '%s': %w", groupName, ErrGroupExists)
		}

		return fmt.Errorf("failed to create group '%s': %w", groupName, err)
	}

	a.provider.log.Debugf("Successfully created group '%s'", groupName)

	return nil
}

// normalizeExtraAttributes normalizes extra attribute values for LDAP storage.
func (a *ActiveDirectoryUserManagement) normalizeExtraAttributes(value interface{}) interface{} {
	switch v := value.(type) {
	case []interface{}:
		strSlice := make([]string, 0, len(v))
		for _, item := range v {
			if str, ok := item.(string); ok {
				strSlice = append(strSlice, str)
			} else {
				strSlice = append(strSlice, fmt.Sprintf("%v", item))
			}
		}

		return strSlice
	case bool:
		if v {
			return BooleanValueTrue
		}

		return BooleanValueFalse
	case int, int32, int64, float32, float64:
		// Return numeric types as-is for proper LDAP integer/numeric attribute handling.
		return value
	default:
		return value
	}
}

// isUserMemberOfGroup checks if a user is a member of a group.
func (a *ActiveDirectoryUserManagement) isUserMemberOfGroup(client LDAPExtendedClient, userDN, groupDN string) (bool, error) {
	searchRequest := ldap.NewSearchRequest(
		groupDN,
		ldap.ScopeBaseObject,
		ldap.NeverDerefAliases,
		0, 0, false,
		fmt.Sprintf("(%s=%s)", a.provider.config.Attributes.GroupMember, ldap.EscapeFilter(userDN)),
		[]string{"dn"},
		nil,
	)

	searchResult, err := client.Search(searchRequest)
	if err != nil {
		var ldapErr *ldap.Error
		if errors.As(err, &ldapErr) && ldapErr.ResultCode == ldap.LDAPResultNoSuchObject {
			return false, nil
		}

		return false, err
	}

	return len(searchResult.Entries) > 0, nil
}
