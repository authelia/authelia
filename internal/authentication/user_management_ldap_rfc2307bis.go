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
	rfc2307bisGroupObjectClassTerms  = "(objectClass=groupOfNames)(objectClass=groupOfUniqueNames)(objectClass=posixGroup)"
	rfc2307bisGroupObjectClassFilter = "(|" + rfc2307bisGroupObjectClassTerms + ")"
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
			groupObjectClassFilter:                 rfc2307bisGroupFilter(provider.config.UserManagement.GroupObjectClasses),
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

func rfc2307bisGroupFilter(groupObjectClasses []string) string {
	var classes []string

	for _, class := range groupObjectClasses {
		switch {
		case strings.EqualFold(class, ldapObjectClassTop):
			continue
		case strings.EqualFold(class, ldapObjectClassGroupOfNames), strings.EqualFold(class, ldapObjectClassGroupOfUniqueNames), strings.EqualFold(class, ldapObjectClassPosixGroup):
			return rfc2307bisGroupObjectClassFilter
		}

		classes = append(classes, fmt.Sprintf("(%s=%s)", ldapAttrObjectClass, ldap.EscapeFilter(class)))
	}

	switch len(classes) {
	case 0:
		return rfc2307bisGroupObjectClassFilter
	case 1:
		return fmt.Sprintf("(|%s%s)", rfc2307bisGroupObjectClassTerms, classes[0])
	default:
		return fmt.Sprintf("(|%s(&%s))", rfc2307bisGroupObjectClassTerms, strings.Join(classes, ""))
	}
}

func (r *RFC2307bisUserManagement) newAddUserRequest(_ LDAPExtendedClient, userDN string, userData *UserDetailsExtended) (*ldap.AddRequest, error) {
	if err := r.validateUsernameRDN(userDN, userData.GetUsername()); err != nil {
		return nil, err
	}

	addRequest := ldap.NewAddRequest(userDN, nil)

	addRequest.Attribute(ldapAttrObjectClass, r.GetDefaultUserObjectClasses())

	rdnAttribute := r.provider.config.UserManagement.CreatedUsersRDNAttribute

	if rdnAttribute != r.provider.config.Attributes.Username &&
		(rdnAttribute != "" || r.provider.config.UserManagement.CreatedUsersRDNFormat != "") {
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

func (r *RFC2307bisUserManagement) validateUsernameRDN(userDN, username string) error {
	dn, err := ldap.ParseDN(userDN)
	if err != nil || len(dn.RDNs) == 0 {
		return nil
	}

	for _, attribute := range dn.RDNs[0].Attributes {
		if strings.EqualFold(attribute.Type, r.provider.config.Attributes.Username) && attribute.Value != username {
			return fmt.Errorf("%w: the relative distinguished name value '%s' for the username attribute '%s' differs from the username '%s'", ErrUserInvalid, attribute.Value, r.provider.config.Attributes.Username, username)
		}
	}

	return nil
}

func (r *RFC2307bisUserManagement) rollbackAddUser(client LDAPExtendedClient, userDN, username, stage string, cause error) error {
	if stage == ldapAddUserStagePassword {
		if err := r.provider.del(client, ldap.NewDelRequest(userDN, nil)); err != nil {
			return errors.Join(cause, fmt.Errorf("failed to remove user '%s' after password failure: %w", username, err))
		}

		return cause
	}

	if err := r.removeAllMemberships(client, r.groupMemberValue(userDN, username)); err != nil {
		return errors.Join(cause, fmt.Errorf("failed to remove group memberships of user '%s' after group assignment failure, the entry '%s' was left behind: %w", username, userDN, err))
	}

	if err := r.provider.del(client, ldap.NewDelRequest(userDN, nil)); err != nil {
		return errors.Join(cause, fmt.Errorf("failed to remove user '%s' after group assignment failure: %w", username, err))
	}

	return cause
}

func (r *RFC2307bisUserManagement) enableUser(_ LDAPExtendedClient, _, _ string) error {
	return nil
}

func (r *RFC2307bisUserManagement) addGroupAttributes(addRequest *ldap.AddRequest, _, groupDN string) {
	for _, attribute := range r.requiredGroupMemberAttributes() {
		addRequest.Attribute(attribute, []string{groupDN})
	}
}

func (r *RFC2307bisUserManagement) isUserMemberOfGroup(client LDAPExtendedClient, member, groupDN string) (bool, error) {
	isMember, err := r.searchGroupMembership(client, member, groupDN)
	if err != nil {
		return false, fmt.Errorf("error occurred searching for group '%s': %w", groupDN, err)
	}

	return isMember, nil
}
