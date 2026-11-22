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

const (
	activeDirectoryGroupObjectClassFilter = "(objectClass=group)"
	activeDirectoryUserObjectClassFilter  = "(&(objectCategory=person)(objectClass=user))"

	ldapAttributeUserAccountControl = "userAccountControl"

	activeDirectoryUserAccountControlNormalAccount         = "512"
	activeDirectoryUserAccountControlNormalAccountDisabled = "514"
)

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
			userObjectClassFilter:                  activeDirectoryUserObjectClassFilter,
			removeUserFromGroupErrorIncludesUserDN: false,
			removeUserFromGroupLogsSuccess:         false,
			removeMembershipsOnDelete:              false,
			deriveDisplayName:                      false,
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

	userData = a.deriveUserNames(userData)

	var client LDAPExtendedClient
	if client, err = a.provider.factory.GetClient(WithPermitUnauthenticatedBind(a.provider.config.PermitUnauthenticatedBind)); err != nil {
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

	addRequest.Attribute(ldapAttributeUserAccountControl, []string{activeDirectoryUserAccountControlNormalAccountDisabled})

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

	if err = a.addExtraAttributes(addRequest, userData.Username, userData.Extra); err != nil {
		return err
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

	if err = a.checkUserUnique(client, "", userData.Username, userData.Emails[0]); err != nil {
		return fmt.Errorf("unable to add user '%s': %w", userData.Username, err)
	}

	if err = a.provider.add(client, addRequest); err != nil {
		return fmt.Errorf("unable to add user '%s': %w", userData.Username, err)
	}

	if err = a.provider.setPassword(client, &ldapUserProfile{DN: userDN}, userData.Username, "", userData.Password); err != nil {
		return a.rollbackAddUser(client, userDN, userData.Username, "password", fmt.Errorf("failed to set password for user '%s': %w", userData.Username, err))
	}

	if len(userData.Groups) > 0 {
		if err = a.updateUserGroups(client, &ldapUserProfile{DN: userDN, Username: userData.Username}, userData.Username, userData.Groups); err != nil {
			return a.rollbackAddUser(client, userDN, userData.Username, "group assignment", fmt.Errorf("failed to assign groups for user '%s': %w", userData.Username, err))
		}
	}

	enableRequest := ldap.NewModifyRequest(userDN, nil)

	enableRequest.Replace(ldapAttributeUserAccountControl, []string{activeDirectoryUserAccountControlNormalAccount})

	if err = a.provider.modify(client, enableRequest); err != nil {
		return a.rollbackAddUser(client, userDN, userData.Username, "enable", fmt.Errorf("failed to enable user '%s': %w", userData.Username, err))
	}

	return nil
}

func (a *ActiveDirectoryUserManagement) rollbackAddUser(client LDAPExtendedClient, userDN, username, stage string, cause error) error {
	if err := a.provider.del(client, ldap.NewDelRequest(userDN, nil)); err != nil {
		return errors.Join(cause, fmt.Errorf("failed to remove user '%s' after %s failure, the disabled entry '%s' was left behind: %w", username, stage, userDN, err))
	}

	return cause
}

// AddGroup creates a new group in Active Directory.
func (a *ActiveDirectoryUserManagement) AddGroup(groupName string) error {
	var (
		client LDAPExtendedClient
		err    error
	)
	if client, err = a.provider.factory.GetClient(WithPermitUnauthenticatedBind(a.provider.config.PermitUnauthenticatedBind)); err != nil {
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

	addRequest.Attribute(ldapAttributeSAMAccountName, []string{groupName})

	if err := a.provider.add(client, addRequest); err != nil {
		if getLDAPResultCode(err) == ldap.LDAPResultEntryAlreadyExists {
			return fmt.Errorf("error creating group '%s': %w", groupName, ErrGroupExists)
		}

		return fmt.Errorf("failed to create group '%s': %w", groupName, err)
	}

	a.provider.log.Debugf("Successfully created group '%s'", groupName)

	return nil
}

// isUserMemberOfGroup checks if a user is a member of a group.
func (a *ActiveDirectoryUserManagement) isUserMemberOfGroup(client LDAPExtendedClient, userDN, groupDN string) (bool, error) {
	return a.searchGroupMembership(client, userDN, groupDN)
}
