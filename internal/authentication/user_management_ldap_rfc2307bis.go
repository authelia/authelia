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

const (
	rfc2307bisGroupObjectClassFilter = "(|(objectClass=groupOfNames)(objectClass=groupOfUniqueNames)(objectClass=posixGroup))"
	rfc2307bisUserObjectClassFilter  = "(|(objectClass=person)(objectClass=posixAccount))"
)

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
			userObjectClassFilter:                  rfc2307bisUserObjectClassFilter,
			addUserErrorPrefix:                     "failed to add",
			removeUserFromGroupErrorIncludesUserDN: true,
			removeUserFromGroupLogsSuccess:         true,
			removeMembershipsOnDelete:              true,
			deriveDisplayName:                      true,
		},
	}

	r.hooks = r

	return r
}

func (r *RFC2307bisUserManagement) newAddUserRequest(_ LDAPExtendedClient, userDN string, userData *UserDetailsExtended) (*ldap.AddRequest, error) {
	addRequest := ldap.NewAddRequest(userDN, nil)

	addRequest.Attribute(ldapAttrObjectClass, r.GetDefaultUserObjectClasses())

	if r.provider.config.UserManagement.CreatedUsersRDNFormat != "" &&
		r.provider.config.UserManagement.CreatedUsersRDNAttribute != r.provider.config.Attributes.Username {
		ldapAddAttributeIfPresent(addRequest, r.provider.config.Attributes.Username, userData.GetUsername())
	}

	ldapAddAttributeIfPresent(addRequest, ldapAttrCommonName, userData.CommonName)
	ldapAddAttributeIfPresent(addRequest, r.provider.config.Attributes.FamilyName, userData.FamilyName)

	r.addProfileAttributes(addRequest, userData)

	if len(userData.Emails) > 0 {
		addRequest.Attribute(r.provider.config.Attributes.Mail, []string{userData.Emails[0]})
	}

	if userData.GivenName != "" {
		addRequest.Attribute(r.provider.config.Attributes.GivenName, []string{userData.GivenName})
	}

	if err := r.addExtraAttributes(addRequest, userData.Username, userData.Extra); err != nil {
		return nil, err
	}

	if userData.GetDisplayName() != "" {
		ldapAddAttributeIfPresent(addRequest, r.provider.config.Attributes.DisplayName, userData.GetDisplayName())
	}

	return addRequest, nil
}

func (r *RFC2307bisUserManagement) rollbackAddUser(client LDAPExtendedClient, userDN, username, stage string, cause error) error {
	if stage == ldapAddUserStagePassword {
		if err := r.provider.del(client, ldap.NewDelRequest(userDN, nil)); err != nil {
			return errors.Join(cause, fmt.Errorf("failed to remove user '%s' after password failure: %w", username, err))
		}

		return cause
	}

	errs := []error{cause}

	if err := r.removeAllMemberships(client, userDN); err != nil {
		errs = append(errs, fmt.Errorf("failed to remove group memberships of user '%s' after group assignment failure: %w", username, err))
	}

	if err := r.provider.del(client, ldap.NewDelRequest(userDN, nil)); err != nil {
		errs = append(errs, fmt.Errorf("failed to remove user '%s' after group assignment failure: %w", username, err))
	}

	return errors.Join(errs...)
}

func (r *RFC2307bisUserManagement) enableUser(_ LDAPExtendedClient, _, _ string) error {
	return nil
}

func (r *RFC2307bisUserManagement) addGroupAttributes(addRequest *ldap.AddRequest, _, groupDN string) {
	for _, attribute := range r.requiredGroupMemberAttributes() {
		addRequest.Attribute(attribute, []string{groupDN})
	}
}

// isUserMemberOfGroup checks if a user is already a member of a group.
func (r *RFC2307bisUserManagement) isUserMemberOfGroup(client LDAPExtendedClient, userDN, groupDN string) (bool, error) {
	isMember, err := r.searchGroupMembership(client, userDN, groupDN)
	if err != nil {
		return false, fmt.Errorf("error occurred searching for group '%s': %w", groupDN, err)
	}

	return isMember, nil
}
