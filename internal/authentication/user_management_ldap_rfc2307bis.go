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
			removeUserFromGroupErrorIncludesUserDN: true,
			removeUserFromGroupLogsSuccess:         true,
			removeMembershipsOnDelete:              true,
			deriveDisplayName:                      true,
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

	userData = r.deriveUserNames(userData)

	var client LDAPExtendedClient
	if client, err = r.provider.factory.GetClient(WithPermitUnauthenticatedBind(r.provider.config.PermitUnauthenticatedBind)); err != nil {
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

	if err = r.addExtraAttributes(addRequest, userData.Username, userData.Extra); err != nil {
		return err
	}

	if userData.GetDisplayName() != "" {
		r.addAttributeIfPresent(addRequest, r.provider.config.Attributes.DisplayName, userData.GetDisplayName())
	}

	if err = r.checkUserUnique(client, "", userData.Username, userData.Emails[0]); err != nil {
		return fmt.Errorf("failed to add user '%s': %w", userData.Username, err)
	}

	if err = r.provider.add(client, addRequest); err != nil {
		return fmt.Errorf("failed to add user '%s': %w", userData.Username, err)
	}

	if err = r.provider.setPassword(client, &ldapUserProfile{DN: userDN}, userData.Username, "", userData.Password); err != nil {
		if errDel := r.provider.del(client, ldap.NewDelRequest(userDN, nil)); errDel != nil {
			return errors.Join(fmt.Errorf("failed to set password for user '%s': %w", userData.Username, err), fmt.Errorf("failed to remove user '%s' after password failure: %w", userData.Username, errDel))
		}

		return fmt.Errorf("failed to set password for user '%s': %w", userData.Username, err)
	}

	if len(userData.Groups) > 0 {
		if err = r.updateUserGroups(client, &ldapUserProfile{DN: userDN, Username: userData.Username}, userData.Username, userData.Groups); err != nil {
			return r.rollbackAddUser(client, userDN, userData.Username, fmt.Errorf("failed to assign groups for user '%s': %w", userData.Username, err))
		}
	}

	return nil
}

func (r *RFC2307bisUserManagement) rollbackAddUser(client LDAPExtendedClient, userDN, username string, cause error) error {
	errs := []error{cause}

	if err := r.removeAllMemberships(client, userDN); err != nil {
		errs = append(errs, fmt.Errorf("failed to remove group memberships of user '%s' after group assignment failure: %w", username, err))
	}

	if err := r.provider.del(client, ldap.NewDelRequest(userDN, nil)); err != nil {
		errs = append(errs, fmt.Errorf("failed to remove user '%s' after group assignment failure: %w", username, err))
	}

	return errors.Join(errs...)
}

// AddGroup creates a new group in LDAP.
func (r *RFC2307bisUserManagement) AddGroup(groupName string) error {
	var (
		client LDAPExtendedClient
		err    error
	)
	if client, err = r.provider.factory.GetClient(WithPermitUnauthenticatedBind(r.provider.config.PermitUnauthenticatedBind)); err != nil {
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

	for _, attribute := range r.requiredGroupMemberAttributes() {
		addRequest.Attribute(attribute, []string{groupDN})
	}

	if err := r.provider.add(client, addRequest); err != nil {
		if getLDAPResultCode(err) == ldap.LDAPResultEntryAlreadyExists {
			return fmt.Errorf("error creating group '%s': %w", groupName, ErrGroupExists)
		}

		return fmt.Errorf("failed to create group '%s': %w", groupName, err)
	}

	return nil
}

// isUserMemberOfGroup checks if a user is already a member of a group.
func (r *RFC2307bisUserManagement) isUserMemberOfGroup(client LDAPExtendedClient, userDN, groupDN string) (bool, error) {
	isMember, err := r.searchGroupMembership(client, userDN, groupDN)
	if err != nil {
		return false, fmt.Errorf("error occurred searching for group '%s': %w", groupDN, err)
	}

	return isMember, nil
}
