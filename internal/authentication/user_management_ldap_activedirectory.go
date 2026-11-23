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
			addUserErrorPrefix:                     "unable to add",
			removeUserFromGroupErrorIncludesUserDN: false,
			removeUserFromGroupLogsSuccess:         false,
			removeMembershipsOnDelete:              false,
			deriveDisplayName:                      false,
		},
	}

	a.hooks = a

	return a
}

func (a *ActiveDirectoryUserManagement) newAddUserRequest(client LDAPExtendedClient, userDN string, userData *UserDetailsExtended) (*ldap.AddRequest, error) {
	dn, err := ldap.ParseDN(userDN)
	if err != nil {
		return nil, fmt.Errorf("unable to parse DN for user '%s': %w", userData.Username, err)
	}

	if len(dn.RDNs) > 0 && len(dn.RDNs[0].Attributes) > 0 {
		if rdn := dn.RDNs[0].Attributes[0]; strings.EqualFold(rdn.Type, ldapAttrCommonName) {
			userData.CommonName = rdn.Value
		}
	}

	addRequest := ldap.NewAddRequest(userDN, nil)

	addRequest.Attribute(ldapAttrObjectClass, a.GetDefaultUserObjectClasses())

	ldapAddAttributeIfPresent(addRequest, ldapAttrCommonName, userData.CommonName)
	ldapAddAttributeIfPresent(addRequest, a.provider.config.Attributes.Username, userData.Username)
	ldapAddAttributeIfPresent(addRequest, a.provider.config.Attributes.FamilyName, userData.FamilyName)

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

	a.addProfileAttributes(addRequest, userData)

	if err = a.addExtraAttributes(addRequest, userData.Username, userData.Extra); err != nil {
		return nil, err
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

	return addRequest, nil
}

func (a *ActiveDirectoryUserManagement) enableUser(client LDAPExtendedClient, userDN, username string) error {
	enableRequest := ldap.NewModifyRequest(userDN, nil)

	enableRequest.Replace(ldapAttributeUserAccountControl, []string{activeDirectoryUserAccountControlNormalAccount})

	if err := a.provider.modify(client, enableRequest); err != nil {
		return a.rollbackAddUser(client, userDN, username, "enable", fmt.Errorf("failed to enable user '%s': %w", username, err))
	}

	return nil
}

func (a *ActiveDirectoryUserManagement) rollbackAddUser(client LDAPExtendedClient, userDN, username, stage string, cause error) error {
	if err := a.provider.del(client, ldap.NewDelRequest(userDN, nil)); err != nil {
		return errors.Join(cause, fmt.Errorf("failed to remove user '%s' after %s failure, the disabled entry '%s' was left behind: %w", username, stage, userDN, err))
	}

	return cause
}

func (a *ActiveDirectoryUserManagement) addGroupAttributes(addRequest *ldap.AddRequest, groupName, _ string) {
	addRequest.Attribute(ldapAttributeSAMAccountName, []string{groupName})
}

// isUserMemberOfGroup checks if a user is a member of a group.
func (a *ActiveDirectoryUserManagement) isUserMemberOfGroup(client LDAPExtendedClient, userDN, groupDN string) (bool, error) {
	return a.searchGroupMembership(client, userDN, groupDN)
}
