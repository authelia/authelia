// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"testing"

	"github.com/go-ldap/ldap/v3"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	"golang.org/x/text/language"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestLDAPUserManagementAddUser(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Have           *UserDetailsExtended
		Expect         func(m *umMocks)
		Assert         func(t *testing.T, have *UserDetailsExtended)
		Err            string
	}{
		{
			Name:           "ShouldReturnErrorWhenUserDataNilRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Err:            "userData and userData.UserDetails cannot be nil",
		},
		{
			Name:           "ShouldReturnErrorWhenUserDataNilActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Err:            "userData and userData.UserDetails cannot be nil",
		},
		{
			Name:           "ShouldReturnErrorWhenUserDetailsNilRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{FamilyName: "Doe", Password: "password"},
			Err:            "userData and userData.UserDetails cannot be nil",
		},
		{
			Name:           "ShouldReturnErrorWhenUserDetailsNilActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{FamilyName: "Doe", Password: "password"},
			Err:            "userData and userData.UserDetails cannot be nil",
		},
		{
			Name:           "ShouldReturnErrorWhenRequiredAttributesMissingRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			Err:            "validation failed for user 'john': missing required attributes: password, family_name, mail",
		},
		{
			Name:           "ShouldReturnErrorWhenRequiredAttributesMissingActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			Err:            "validation failed for user 'john': missing required attributes: password, family_name, mail",
		},
		{
			Name:           "ShouldReturnErrorWhenMultipleEmailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com", "jd@example.com"}}, FamilyName: "Doe", Password: "password"},
			Err:            "validation failed for user 'john': multiple emails not supported, only one email address is allowed",
		},
		{
			Name:           "ShouldReturnErrorWhenMultipleEmailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com", "jd@example.com"}}, FamilyName: "Doe", Password: "password"},
			Err:            "validation failed for user 'john': multiple emails not supported, only one email address is allowed",
		},
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to create user 'john': pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to create user 'john': pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenRDNTemplateInvalidRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.CreatedUsersRDNFormat = "[[.username"
				config.UserManagement.CreatedUsersRDNAttribute = "cn"
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to build DN for user 'john': failed to build RDN from template for user 'john': failed to parse RDN template: template: rdn:1: unclosed action",
		},
		{
			Name:           "ShouldReturnErrorWhenRDNTemplateInvalidActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.CreatedUsersRDNFormat = "[[.username"
				config.UserManagement.CreatedUsersRDNAttribute = "cn"
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to build DN for user 'john': failed to build RDN from template for user 'john': failed to parse RDN template: template: rdn:1: unclosed action",
		},
		{
			Name:           "ShouldSendUnparsableDNRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.CreatedUsersDN = "invalid"
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				request := umAddUserRequest(m.implementation)
				request.DN = "uid=john,invalid,ou=users,dc=example,dc=com"

				umExpectAddUser(request)(m)
			},
		},
		{
			Name:           "ShouldReturnErrorWhenDNUnparsableActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.CreatedUsersDN = "invalid"
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to parse DN for user 'john': incomplete type, value pair",
		},
		{
			Name:           "ShouldSendCleartextUserPasswordInAddRequestUntilB30RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis)),
		},
		{
			Name:           "ShouldSendUnicodePwdAndEnabledAccountWithUsernameRDNUntilB37AndB48ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory)),
		},
		{
			Name:           "ShouldDeriveNamesOnCallerInputUntilB52RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", Password: "password"},
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "uid=john,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "inetOrgPerson"}},
				{Type: "cn", Vals: []string{"John Doe"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "userPassword", Vals: []string{"password"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
				{Type: "givenName", Vals: []string{"John"}},
				{Type: "displayName", Vals: []string{"John Doe"}},
			}}),
			Assert: func(t *testing.T, have *UserDetailsExtended) {
				assert.Equal(t, "John Doe", have.CommonName)
				assert.Equal(t, "John Doe", have.DisplayName)
			},
		},
		{
			Name:           "ShouldDeriveCommonNameOnCallerInputUntilB52ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", Password: "password"},
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "sAMAccountName=john,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "person", "organizationalPerson", "user"}},
				{Type: "cn", Vals: []string{"John Doe"}},
				{Type: "sAMAccountName", Vals: []string{"john"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "unicodePwd", Vals: []string{umUnicodeValue}},
				{Type: "userAccountControl", Vals: []string{"512"}},
				{Type: "givenName", Vals: []string{"John"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
			}}),
			Assert: func(t *testing.T, have *UserDetailsExtended) {
				assert.Equal(t, "John Doe", have.CommonName)
				assert.Equal(t, "", have.DisplayName)
			},
		},
		{
			Name:           "ShouldKeepCommonNameAndDeriveDisplayNameUntilB52RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", CommonName: "JD", Password: "password"},
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "uid=john,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "inetOrgPerson"}},
				{Type: "cn", Vals: []string{"JD"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "userPassword", Vals: []string{"password"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
				{Type: "givenName", Vals: []string{"John"}},
				{Type: "displayName", Vals: []string{"John Doe"}},
			}}),
			Assert: func(t *testing.T, have *UserDetailsExtended) {
				assert.Equal(t, "JD", have.CommonName)
				assert.Equal(t, "John Doe", have.DisplayName)
			},
		},
		{
			Name:           "ShouldAddAllAttributesInFixedOrderRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "uid=john,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "inetOrgPerson"}},
				{Type: "cn", Vals: []string{"John Doe"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "userPassword", Vals: []string{"password"}},
				{Type: "nickname", Vals: []string{"JD"}},
				{Type: "middleName", Vals: []string{"Q"}},
				{Type: "gender", Vals: []string{"male"}},
				{Type: "birthDate", Vals: []string{"1970-01-01"}},
				{Type: "zoneinfo", Vals: []string{"Europe/London"}},
				{Type: "telephoneNumber", Vals: []string{"+1 555 0100"}},
				{Type: "phoneExtension", Vals: []string{"123"}},
				{Type: "preferredLanguage", Vals: []string{"en-GB"}},
				{Type: "profile", Vals: []string{"https://example.com/profile"}},
				{Type: "picture", Vals: []string{"https://example.com/picture.png"}},
				{Type: "website", Vals: []string{"https://example.com"}},
				{Type: "street", Vals: []string{"1 Main St"}},
				{Type: "l", Vals: []string{"Springfield"}},
				{Type: "st", Vals: []string{"IL"}},
				{Type: "postalCode", Vals: []string{"12345"}},
				{Type: "c", Vals: []string{"US"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
				{Type: "givenName", Vals: []string{"John"}},
				{Type: "employeeNumber", Vals: []string{"42"}},
				{Type: "displayName", Vals: []string{"Johnny D"}},
			}}),
		},
		{
			Name:           "ShouldAddAllAttributesInFixedOrderActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "sAMAccountName=john,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "person", "organizationalPerson", "user"}},
				{Type: "cn", Vals: []string{"John Doe"}},
				{Type: "sAMAccountName", Vals: []string{"john"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "unicodePwd", Vals: []string{umUnicodeValue}},
				{Type: "userAccountControl", Vals: []string{"512"}},
				{Type: "givenName", Vals: []string{"John"}},
				{Type: "displayName", Vals: []string{"Johnny D"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
				{Type: "nickname", Vals: []string{"JD"}},
				{Type: "middleName", Vals: []string{"Q"}},
				{Type: "gender", Vals: []string{"male"}},
				{Type: "birthDate", Vals: []string{"1970-01-01"}},
				{Type: "zoneinfo", Vals: []string{"Europe/London"}},
				{Type: "telephoneNumber", Vals: []string{"+1 555 0100"}},
				{Type: "phoneExtension", Vals: []string{"123"}},
				{Type: "preferredLanguage", Vals: []string{"en-GB"}},
				{Type: "profile", Vals: []string{"https://example.com/profile"}},
				{Type: "picture", Vals: []string{"https://example.com/picture.png"}},
				{Type: "website", Vals: []string{"https://example.com"}},
				{Type: "street", Vals: []string{"1 Main St"}},
				{Type: "l", Vals: []string{"Springfield"}},
				{Type: "st", Vals: []string{"IL"}},
				{Type: "postalCode", Vals: []string{"12345"}},
				{Type: "c", Vals: []string{"US"}},
				{Type: "employeeNumber", Vals: []string{"42"}},
			}}),
		},
		{
			Name:           "ShouldSkipUnconfiguredAttributesRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.Nickname = ""
				config.Attributes.Locality = ""
			},
			Have: umNewFullUser(),
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "uid=john,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "inetOrgPerson"}},
				{Type: "cn", Vals: []string{"John Doe"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "userPassword", Vals: []string{"password"}},
				{Type: "middleName", Vals: []string{"Q"}},
				{Type: "gender", Vals: []string{"male"}},
				{Type: "birthDate", Vals: []string{"1970-01-01"}},
				{Type: "zoneinfo", Vals: []string{"Europe/London"}},
				{Type: "telephoneNumber", Vals: []string{"+1 555 0100"}},
				{Type: "phoneExtension", Vals: []string{"123"}},
				{Type: "preferredLanguage", Vals: []string{"en-GB"}},
				{Type: "profile", Vals: []string{"https://example.com/profile"}},
				{Type: "picture", Vals: []string{"https://example.com/picture.png"}},
				{Type: "website", Vals: []string{"https://example.com"}},
				{Type: "street", Vals: []string{"1 Main St"}},
				{Type: "st", Vals: []string{"IL"}},
				{Type: "postalCode", Vals: []string{"12345"}},
				{Type: "c", Vals: []string{"US"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
				{Type: "givenName", Vals: []string{"John"}},
				{Type: "employeeNumber", Vals: []string{"42"}},
				{Type: "displayName", Vals: []string{"Johnny D"}},
			}}),
		},
		{
			Name:           "ShouldSkipUnconfiguredAttributesActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.Nickname = ""
				config.Attributes.Locality = ""
			},
			Have: umNewFullUser(),
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "sAMAccountName=john,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "person", "organizationalPerson", "user"}},
				{Type: "cn", Vals: []string{"John Doe"}},
				{Type: "sAMAccountName", Vals: []string{"john"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "unicodePwd", Vals: []string{umUnicodeValue}},
				{Type: "userAccountControl", Vals: []string{"512"}},
				{Type: "givenName", Vals: []string{"John"}},
				{Type: "displayName", Vals: []string{"Johnny D"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
				{Type: "middleName", Vals: []string{"Q"}},
				{Type: "gender", Vals: []string{"male"}},
				{Type: "birthDate", Vals: []string{"1970-01-01"}},
				{Type: "zoneinfo", Vals: []string{"Europe/London"}},
				{Type: "telephoneNumber", Vals: []string{"+1 555 0100"}},
				{Type: "phoneExtension", Vals: []string{"123"}},
				{Type: "preferredLanguage", Vals: []string{"en-GB"}},
				{Type: "profile", Vals: []string{"https://example.com/profile"}},
				{Type: "picture", Vals: []string{"https://example.com/picture.png"}},
				{Type: "website", Vals: []string{"https://example.com"}},
				{Type: "street", Vals: []string{"1 Main St"}},
				{Type: "st", Vals: []string{"IL"}},
				{Type: "postalCode", Vals: []string{"12345"}},
				{Type: "c", Vals: []string{"US"}},
				{Type: "employeeNumber", Vals: []string{"42"}},
			}}),
		},
		{
			Name:           "ShouldBuildDNFromRDNTemplateRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.CreatedUsersDN = "ou=people"
				config.UserManagement.CreatedUsersRDNFormat = "[[.given_name]] [[.family_name]]"
				config.UserManagement.CreatedUsersRDNAttribute = "cn"
			},
			Have: &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", CommonName: "Johnny", Password: "password"},
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "cn=John Doe,ou=people,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "inetOrgPerson"}},
				{Type: "uid", Vals: []string{"john"}},
				{Type: "cn", Vals: []string{"Johnny"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "userPassword", Vals: []string{"password"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
				{Type: "givenName", Vals: []string{"John"}},
				{Type: "displayName", Vals: []string{"John Doe"}},
			}}),
		},
		{
			Name:           "ShouldBuildDNFromRDNTemplateAndOverrideCommonNameActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.CreatedUsersDN = "ou=people"
				config.UserManagement.CreatedUsersRDNFormat = "[[.given_name]] [[.family_name]]"
				config.UserManagement.CreatedUsersRDNAttribute = "cn"
			},
			Have: &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", CommonName: "Johnny", Password: "password"},
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "cn=John Doe,ou=people,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "person", "organizationalPerson", "user"}},
				{Type: "cn", Vals: []string{"John Doe"}},
				{Type: "sAMAccountName", Vals: []string{"john"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "unicodePwd", Vals: []string{umUnicodeValue}},
				{Type: "userAccountControl", Vals: []string{"512"}},
				{Type: "givenName", Vals: []string{"John"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
			}}),
			Assert: func(t *testing.T, have *UserDetailsExtended) {
				assert.Equal(t, "John Doe", have.CommonName)
			},
		},
		{
			Name:           "ShouldNotRepeatUsernameWhenItIsTheRDNAttributeRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.CreatedUsersRDNFormat = "[[.username]]"
				config.UserManagement.CreatedUsersRDNAttribute = "uid"
			},
			Have:   umNewUser(),
			Expect: umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis)),
		},
		{
			Name:           "ShouldAlwaysSendUsernameWhenItIsTheRDNAttributeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.CreatedUsersRDNFormat = "[[.username]]"
				config.UserManagement.CreatedUsersRDNAttribute = "sAMAccountName"
			},
			Have:   umNewUser(),
			Expect: umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory)),
		},
		{
			Name:           "ShouldEscapeUsernameInDefaultRDNRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "j,doe", Emails: []string{"john@example.com"}}, FamilyName: "Doe", Password: "password"},
			Expect: func(m *umMocks) {
				request := umAddUserRequest(m.implementation)
				request.DN = "uid=j\\,doe,ou=users,dc=example,dc=com"

				umExpectAddUser(request)(m)
			},
		},
		{
			Name:           "ShouldEscapeUsernameInDefaultRDNActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "j,doe", Emails: []string{"john@example.com"}}, FamilyName: "Doe", Password: "password"},
			Expect: func(m *umMocks) {
				request := umAddUserRequest(m.implementation)
				request.DN = "sAMAccountName=j\\,doe,ou=users,dc=example,dc=com"
				request.Attributes[2].Vals = []string{"j,doe"}

				umExpectAddUser(request)(m)
			},
		},
		{
			Name:           "ShouldAddPolicyHintsControlActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				request := umAddUserRequest(m.implementation)
				request.Controls = []ldap.Control{&controlMsftServerPolicyHints{umOIDPolicyHints}}

				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Controls: LDAPDiscoveryControls{MsftPwdPolHints: true, MsftPwdPolHintsDeprecated: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, request, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAddDeprecatedPolicyHintsControlActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				request := umAddUserRequest(m.implementation)
				request.Controls = []ldap.Control{&controlMsftServerPolicyHints{umOIDPolicyHintsV1}}

				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Controls: LDAPDiscoveryControls{MsftPwdPolHintsDeprecated: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, request, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotReadDiscoveryOrAddControlsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldReturnErrorWhenAddFailsUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), ldap.NewError(ldap.LDAPResultEntryAlreadyExists, errors.New("exists"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'john': LDAP Result Code 68 \"Entry Already Exists\": exists",
		},
		{
			Name:           "ShouldReturnErrorWhenAddFailsUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), ldap.NewError(ldap.LDAPResultEntryAlreadyExists, errors.New("exists"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to add user 'john': LDAP Result Code 68 \"Entry Already Exists\": exists",
		},
		{
			Name:           "ShouldNotFollowReferralOnAddUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'john': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldNotFollowReferralOnAddUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to add user 'john': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldAssignGroupsWithSecondClientUntilB33RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					m.GetClient(m.groups),
					m.UserSearch(m.groups),
					m.CurrentGroupsSearch(m.groups, umGroupNames(), nil),
					m.GroupDNSearch(m.groups, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.groups, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModify(m.groups, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umUserDN}}}}}, nil),
					m.ReleaseClient(m.groups),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAssignGroupsWithSecondClientUntilB33ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					m.GetClient(m.groups),
					m.UserSearch(m.groups),
					m.CurrentGroupsSearch(m.groups, umGroupNames(), nil),
					m.GroupDNSearch(m.groups, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.groups, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModify(m.groups, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umUserDN}}}}}, nil),
					m.ReleaseClient(m.groups),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotRollBackWhenGroupAssignmentFailsUntilB33RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					m.GetClient(m.groups),
					m.UserSearch(m.groups),
					m.CurrentGroupsSearch(m.groups, umGroupNames(), nil),
					m.GroupDNSearch(m.groups, "admins", umEntries(), nil),
					m.ReleaseClient(m.groups),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to assign groups for user 'john': group 'admins' does not exist: group not found",
		},
		{
			Name:           "ShouldNotRollBackWhenGroupAssignmentFailsUntilB48ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					m.GetClient(m.groups),
					m.UserSearch(m.groups),
					m.CurrentGroupsSearch(m.groups, umGroupNames(), nil),
					m.GroupDNSearch(m.groups, "admins", umEntries(), nil),
					m.ReleaseClient(m.groups),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to assign groups for user 'john': group 'admins' does not exist: group not found",
		},
		{
			Name:           "ShouldReturnErrorWhenSecondClientUnavailableUntilB33RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					m.GetClientError(errors.New("pool exhausted")),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to assign groups for user 'john': unable to get LDAP client for group update: pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenSecondClientUnavailableUntilB48ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					m.GetClientError(errors.New("pool exhausted")),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to assign groups for user 'john': unable to get LDAP client for group update: pool exhausted",
		},
		{
			Name:           "ShouldEncodeIntegerExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", 42),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "employeeNumber", Vals: []string{"42"}})),
		},
		{
			Name:           "ShouldEncodeIntegerExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", 42),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory, ldap.Attribute{Type: "employeeNumber", Vals: []string{"42"}})),
		},
		{
			Name:           "ShouldEncodeInt64ExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", int64(9000000000)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "employeeNumber", Vals: []string{"9000000000"}})),
		},
		{
			Name:           "ShouldEncodeInt64ExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", int64(9000000000)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory, ldap.Attribute{Type: "employeeNumber", Vals: []string{"9000000000"}})),
		},
		{
			Name:           "ShouldEncodeLargeFloatExtraWithExponentUntilB34RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", float64(1000000)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "employeeNumber", Vals: []string{"1e+06"}})),
		},
		{
			Name:           "ShouldEncodeLargeFloatExtraWithExponentUntilB34ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", float64(1000000)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory, ldap.Attribute{Type: "employeeNumber", Vals: []string{"1e+06"}})),
		},
		{
			Name:           "ShouldEncodeFractionalFloatExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", 1.5),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "employeeNumber", Vals: []string{"1.5"}})),
		},
		{
			Name:           "ShouldEncodeFractionalFloatExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", 1.5),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory, ldap.Attribute{Type: "employeeNumber", Vals: []string{"1.5"}})),
		},
		{
			Name:           "ShouldEncodeBooleanExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("isActive", true),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "isActive", Vals: []string{"TRUE"}})),
		},
		{
			Name:           "ShouldEncodeBooleanExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("isActive", true),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory, ldap.Attribute{Type: "isActive", Vals: []string{"TRUE"}})),
		},
		{
			Name:           "ShouldEncodeFalseBooleanExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("isActive", false),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "isActive", Vals: []string{"FALSE"}})),
		},
		{
			Name:           "ShouldEncodeFalseBooleanExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("isActive", false),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory, ldap.Attribute{Type: "isActive", Vals: []string{"FALSE"}})),
		},
		{
			Name:           "ShouldEncodeStringSliceExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", []string{"a", "b"}),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "memberRoles", Vals: []string{"a", "b"}})),
		},
		{
			Name:           "ShouldEncodeStringSliceExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", []string{"a", "b"}),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory, ldap.Attribute{Type: "memberRoles", Vals: []string{"a", "b"}})),
		},
		{
			Name:           "ShouldEncodeMixedSliceExtraWithUppercaseBooleansUntilB34RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", []any{"a", 2, true}),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "memberRoles", Vals: []string{"a", "2", "TRUE"}})),
		},
		{
			Name:           "ShouldEncodeMixedSliceExtraWithLowercaseBooleansUntilB34ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", []any{"a", 2, true}),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory, ldap.Attribute{Type: "memberRoles", Vals: []string{"a", "2", "true"}})),
		},
		{
			Name:           "ShouldEncodeMapExtraWithFormatUntilB34RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", map[string]any{"k": "v"}),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "memberRoles", Vals: []string{"map[k:v]"}})),
		},
		{
			Name:           "ShouldDropMapExtraSilentlyUntilB34ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", map[string]any{"k": "v"}),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory)),
		},
		{
			Name:           "ShouldEncodeUnsignedExtraWithFormatUntilB34RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", uint(7)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "employeeNumber", Vals: []string{"7"}})),
		},
		{
			Name:           "ShouldDropUnsignedExtraSilentlyUntilB34ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", uint(7)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory)),
		},
		{
			Name:           "ShouldSkipEmptyStringExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", ""),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis)),
		},
		{
			Name:           "ShouldSkipEmptyStringExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", ""),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory)),
		},
		{
			Name:           "ShouldSkipNilExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", nil),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis)),
		},
		{
			Name:           "ShouldSkipNilExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", nil),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory)),
		},
		{
			Name:           "ShouldSkipUnknownExtraUntilB34RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("unknown", "value"),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis)),
		},
		{
			Name:           "ShouldSkipUnknownExtraUntilB34ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("unknown", "value"),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory)),
		},
		{
			Name:           "ShouldNotMapNamedExtraByLDAPAttributeRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employeeNumber", 42),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis)),
		},
		{
			Name:           "ShouldNotMapNamedExtraByLDAPAttributeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employeeNumber", 42),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory)),
		},
		{
			Name:           "ShouldIgnoreReleaseErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					m.ReleaseClientError(m.client),
				)
			},
		},
		{
			Name:           "ShouldSkipEmptyStringSliceExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", []string{}),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis)),
		},
		{
			Name:           "ShouldIgnoreReleaseErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					m.ReleaseClientError(m.client),
				)
			},
		},
		{
			Name:           "ShouldSkipEmptyStringSliceExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", []string{}),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory)),
		},
		{
			Name:           "ShouldEncodeFalseInSliceExtraUppercaseUntilB34RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", []any{false}),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "memberRoles", Vals: []string{"FALSE"}})),
		},
		{
			Name:           "ShouldEncodeFalseInSliceExtraLowercaseUntilB34ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", []any{false}),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory, ldap.Attribute{Type: "memberRoles", Vals: []string{"false"}})),
		},
		{
			Name:           "ShouldEncodeInt32ExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", int32(42)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "employeeNumber", Vals: []string{"42"}})),
		},
		{
			Name:           "ShouldEncodeFloat32ExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", float32(2.5)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "employeeNumber", Vals: []string{"2.5"}})),
		},
		{
			Name:           "ShouldEncodeInt32ExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", int32(42)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory, ldap.Attribute{Type: "employeeNumber", Vals: []string{"42"}})),
		},
		{
			Name:           "ShouldEncodeFloat32ExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", float32(2.5)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory, ldap.Attribute{Type: "employeeNumber", Vals: []string{"2.5"}})),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			config := newUMTestConfig(tc.Implementation)

			if tc.Setup != nil {
				tc.Setup(config)
			}

			provider := NewLDAPUserProviderWithFactory(config, false, mocks.factory)

			if tc.Expect != nil {
				tc.Expect(mocks)
			}

			err := provider.Management.AddUser(tc.Have)

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}

			if tc.Assert != nil {
				tc.Assert(t, tc.Have)
			}
		})
	}
}

func TestLDAPUserManagementUpdateUserWithMask(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Have           *UserDetailsExtended
		Mask           []string
		Expect         func(m *umMocks)
		Err            string
	}{
		{
			Name:           "ShouldReturnErrorWhenUserDataNilRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Mask:           []string{AttributeGivenName},
			Err:            "userData and userData.UserDetails cannot be nil",
		},
		{
			Name:           "ShouldReturnErrorWhenUserDataNilActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Mask:           []string{AttributeGivenName},
			Err:            "userData and userData.UserDetails cannot be nil",
		},
		{
			Name:           "ShouldReturnErrorWhenUserDetailsNilRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{GivenName: "John"},
			Mask:           []string{AttributeGivenName},
			Err:            "userData and userData.UserDetails cannot be nil",
		},
		{
			Name:           "ShouldReturnErrorWhenUserDetailsNilActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{GivenName: "John"},
			Mask:           []string{AttributeGivenName},
			Err:            "userData and userData.UserDetails cannot be nil",
		},
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to update user 'john': pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to update user 'john': pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenUserNotFoundRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umUserSearch(m.implementation), &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to retrieve user profile for update of user 'john': user not found",
		},
		{
			Name:           "ShouldReturnErrorWhenUserNotFoundActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umUserSearch(m.implementation), &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to retrieve user profile for update of user 'john': user not found",
		},
		{
			Name:           "ShouldReturnErrorWhenUserSearchFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umUserSearch(m.implementation), nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to retrieve user profile for update of user 'john': cannot find user DN of user 'john'. Cause: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnErrorWhenUserSearchFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umUserSearch(m.implementation), nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to retrieve user profile for update of user 'john': cannot find user DN of user 'john'. Cause: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldSkipModifyWhenMaskEmptyRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldSkipModifyWhenMaskEmptyActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldIgnoreUnknownMaskFieldRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{"unknown"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldIgnoreUnknownMaskFieldActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{"unknown"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldReplaceGivenNameRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, nil),
		},
		{
			Name:           "ShouldReplaceGivenNameActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, nil),
		},
		{
			Name:           "ShouldReplaceFamilyNameRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeFamilyName},
			Expect:         umExpectModify([]ldap.Change{umReplace("sn", "Doe")}, nil),
		},
		{
			Name:           "ShouldReplaceFamilyNameActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeFamilyName},
			Expect:         umExpectModify([]ldap.Change{umReplace("sn", "Doe")}, nil),
		},
		{
			Name:           "ShouldReplaceMiddleNameRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeMiddleName},
			Expect:         umExpectModify([]ldap.Change{umReplace("middleName", "Q")}, nil),
		},
		{
			Name:           "ShouldReplaceMiddleNameActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeMiddleName},
			Expect:         umExpectModify([]ldap.Change{umReplace("middleName", "Q")}, nil),
		},
		{
			Name:           "ShouldReplaceNicknameRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeNickname},
			Expect:         umExpectModify([]ldap.Change{umReplace("nickname", "JD")}, nil),
		},
		{
			Name:           "ShouldReplaceNicknameActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeNickname},
			Expect:         umExpectModify([]ldap.Change{umReplace("nickname", "JD")}, nil),
		},
		{
			Name:           "ShouldReplaceGenderRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGender},
			Expect:         umExpectModify([]ldap.Change{umReplace("gender", "male")}, nil),
		},
		{
			Name:           "ShouldReplaceGenderActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGender},
			Expect:         umExpectModify([]ldap.Change{umReplace("gender", "male")}, nil),
		},
		{
			Name:           "ShouldReplaceBirthdateRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeBirthdate},
			Expect:         umExpectModify([]ldap.Change{umReplace("birthDate", "1970-01-01")}, nil),
		},
		{
			Name:           "ShouldReplaceBirthdateActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeBirthdate},
			Expect:         umExpectModify([]ldap.Change{umReplace("birthDate", "1970-01-01")}, nil),
		},
		{
			Name:           "ShouldReplaceZoneInfoRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeZoneInfo},
			Expect:         umExpectModify([]ldap.Change{umReplace("zoneinfo", "Europe/London")}, nil),
		},
		{
			Name:           "ShouldReplaceZoneInfoActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeZoneInfo},
			Expect:         umExpectModify([]ldap.Change{umReplace("zoneinfo", "Europe/London")}, nil),
		},
		{
			Name:           "ShouldReplacePhoneNumberRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributePhoneNumber},
			Expect:         umExpectModify([]ldap.Change{umReplace("telephoneNumber", "+1 555 0100")}, nil),
		},
		{
			Name:           "ShouldReplacePhoneNumberActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributePhoneNumber},
			Expect:         umExpectModify([]ldap.Change{umReplace("telephoneNumber", "+1 555 0100")}, nil),
		},
		{
			Name:           "ShouldReplacePhoneExtensionRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributePhoneExtension},
			Expect:         umExpectModify([]ldap.Change{umReplace("phoneExtension", "123")}, nil),
		},
		{
			Name:           "ShouldReplacePhoneExtensionActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributePhoneExtension},
			Expect:         umExpectModify([]ldap.Change{umReplace("phoneExtension", "123")}, nil),
		},
		{
			Name:           "ShouldReplaceLocaleRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeLocale},
			Expect:         umExpectModify([]ldap.Change{umReplace("preferredLanguage", "en-GB")}, nil),
		},
		{
			Name:           "ShouldReplaceLocaleActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeLocale},
			Expect:         umExpectModify([]ldap.Change{umReplace("preferredLanguage", "en-GB")}, nil),
		},
		{
			Name:           "ShouldReplaceProfileRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeProfile},
			Expect:         umExpectModify([]ldap.Change{umReplace("profile", "https://example.com/profile")}, nil),
		},
		{
			Name:           "ShouldReplaceProfileActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeProfile},
			Expect:         umExpectModify([]ldap.Change{umReplace("profile", "https://example.com/profile")}, nil),
		},
		{
			Name:           "ShouldReplacePictureRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributePicture},
			Expect:         umExpectModify([]ldap.Change{umReplace("picture", "https://example.com/picture.png")}, nil),
		},
		{
			Name:           "ShouldReplacePictureActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributePicture},
			Expect:         umExpectModify([]ldap.Change{umReplace("picture", "https://example.com/picture.png")}, nil),
		},
		{
			Name:           "ShouldReplaceWebsiteRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeWebsite},
			Expect:         umExpectModify([]ldap.Change{umReplace("website", "https://example.com")}, nil),
		},
		{
			Name:           "ShouldReplaceWebsiteActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeWebsite},
			Expect:         umExpectModify([]ldap.Change{umReplace("website", "https://example.com")}, nil),
		},
		{
			Name:           "ShouldReplaceDisplayNameRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeDisplayName},
			Expect:         umExpectModify([]ldap.Change{umReplace("displayName", "Johnny D")}, nil),
		},
		{
			Name:           "ShouldReplaceDisplayNameActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeDisplayName},
			Expect:         umExpectModify([]ldap.Change{umReplace("displayName", "Johnny D")}, nil),
		},
		{
			Name:           "ShouldSkipEmptyDisplayNameRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			Mask:           []string{AttributeDisplayName},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldSkipEmptyDisplayNameActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			Mask:           []string{AttributeDisplayName},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldReplaceMailRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeMail},
			Expect:         umExpectModify([]ldap.Change{umReplace("mail", "john@example.com")}, nil),
		},
		{
			Name:           "ShouldReplaceMailActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeMail},
			Expect:         umExpectModify([]ldap.Change{umReplace("mail", "john@example.com")}, nil),
		},
		{
			Name:           "ShouldReplaceOnlyFirstMailRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"jd@example.com", "john@example.com"}}},
			Mask:           []string{AttributeMail},
			Expect:         umExpectModify([]ldap.Change{umReplace("mail", "jd@example.com")}, nil),
		},
		{
			Name:           "ShouldReplaceOnlyFirstMailActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"jd@example.com", "john@example.com"}}},
			Mask:           []string{AttributeMail},
			Expect:         umExpectModify([]ldap.Change{umReplace("mail", "jd@example.com")}, nil),
		},
		{
			Name:           "ShouldSkipEmptyMailRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			Mask:           []string{AttributeMail},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldSkipEmptyMailActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			Mask:           []string{AttributeMail},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldDeleteWithEmptyValuesWhenClearingUntilB32RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			Mask:           []string{AttributeGivenName, AttributeFamilyName, AttributeMiddleName, AttributeNickname, AttributeGender, AttributeBirthdate, AttributeZoneInfo, AttributePhoneNumber, AttributePhoneExtension, AttributeLocale, AttributeProfile, AttributePicture, AttributeWebsite},
			Expect: umExpectModify([]ldap.Change{
				umDeleteEmpty("givenName"),
				umDeleteEmpty("sn"),
				umDeleteEmpty("middleName"),
				umDeleteEmpty("nickname"),
				umDeleteEmpty("gender"),
				umDeleteEmpty("birthDate"),
				umDeleteEmpty("zoneinfo"),
				umDeleteEmpty("telephoneNumber"),
				umDeleteEmpty("phoneExtension"),
				umDeleteEmpty("preferredLanguage"),
				umDeleteEmpty("profile"),
				umDeleteEmpty("picture"),
				umDeleteEmpty("website"),
			}, nil),
		},
		{
			Name:           "ShouldDeleteWithEmptyValuesWhenClearingUntilB32ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			Mask:           []string{AttributeGivenName, AttributeFamilyName, AttributeMiddleName, AttributeNickname, AttributeGender, AttributeBirthdate, AttributeZoneInfo, AttributePhoneNumber, AttributePhoneExtension, AttributeLocale, AttributeProfile, AttributePicture, AttributeWebsite},
			Expect: umExpectModify([]ldap.Change{
				umDeleteEmpty("givenName"),
				umDeleteEmpty("sn"),
				umDeleteEmpty("middleName"),
				umDeleteEmpty("nickname"),
				umDeleteEmpty("gender"),
				umDeleteEmpty("birthDate"),
				umDeleteEmpty("zoneinfo"),
				umDeleteEmpty("telephoneNumber"),
				umDeleteEmpty("phoneExtension"),
				umDeleteEmpty("preferredLanguage"),
				umDeleteEmpty("profile"),
				umDeleteEmpty("picture"),
				umDeleteEmpty("website"),
			}, nil),
		},
		{
			Name:           "ShouldReplaceAllAddressFieldsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeAddress},
			Expect: umExpectModify([]ldap.Change{
				umReplace("street", "1 Main St"),
				umReplace("l", "Springfield"),
				umReplace("st", "IL"),
				umReplace("postalCode", "12345"),
				umReplace("c", "US"),
			}, nil),
		},
		{
			Name:           "ShouldReplaceAllAddressFieldsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeAddress},
			Expect: umExpectModify([]ldap.Change{
				umReplace("street", "1 Main St"),
				umReplace("l", "Springfield"),
				umReplace("st", "IL"),
				umReplace("postalCode", "12345"),
				umReplace("c", "US"),
			}, nil),
		},
		{
			Name:           "ShouldDeleteEmptyAddressFieldsUntilB32RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Address: &UserDetailsAddress{Locality: "Springfield"}},
			Mask:           []string{AttributeAddress},
			Expect: umExpectModify([]ldap.Change{
				umDeleteEmpty("street"),
				umReplace("l", "Springfield"),
				umDeleteEmpty("st"),
				umDeleteEmpty("postalCode"),
				umDeleteEmpty("c"),
			}, nil),
		},
		{
			Name:           "ShouldDeleteEmptyAddressFieldsUntilB32ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Address: &UserDetailsAddress{Locality: "Springfield"}},
			Mask:           []string{AttributeAddress},
			Expect: umExpectModify([]ldap.Change{
				umDeleteEmpty("street"),
				umReplace("l", "Springfield"),
				umDeleteEmpty("st"),
				umDeleteEmpty("postalCode"),
				umDeleteEmpty("c"),
			}, nil),
		},
		{
			Name:           "ShouldSkipAddressWhenNilRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			Mask:           []string{AttributeAddress, PrefixAttributeAddress + AttributeAddressLocality},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldSkipAddressWhenNilActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			Mask:           []string{AttributeAddress, PrefixAttributeAddress + AttributeAddressLocality},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldReplaceAddressStreetAddressRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{PrefixAttributeAddress + AttributeAddressStreetAddress},
			Expect:         umExpectModify([]ldap.Change{umReplace("street", "1 Main St")}, nil),
		},
		{
			Name:           "ShouldReplaceAddressStreetAddressActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{PrefixAttributeAddress + AttributeAddressStreetAddress},
			Expect:         umExpectModify([]ldap.Change{umReplace("street", "1 Main St")}, nil),
		},
		{
			Name:           "ShouldReplaceAddressLocalityRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{PrefixAttributeAddress + AttributeAddressLocality},
			Expect:         umExpectModify([]ldap.Change{umReplace("l", "Springfield")}, nil),
		},
		{
			Name:           "ShouldReplaceAddressLocalityActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{PrefixAttributeAddress + AttributeAddressLocality},
			Expect:         umExpectModify([]ldap.Change{umReplace("l", "Springfield")}, nil),
		},
		{
			Name:           "ShouldReplaceAddressRegionRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{PrefixAttributeAddress + AttributeAddressRegion},
			Expect:         umExpectModify([]ldap.Change{umReplace("st", "IL")}, nil),
		},
		{
			Name:           "ShouldReplaceAddressRegionActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{PrefixAttributeAddress + AttributeAddressRegion},
			Expect:         umExpectModify([]ldap.Change{umReplace("st", "IL")}, nil),
		},
		{
			Name:           "ShouldReplaceAddressPostalCodeRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{PrefixAttributeAddress + AttributeAddressPostalCode},
			Expect:         umExpectModify([]ldap.Change{umReplace("postalCode", "12345")}, nil),
		},
		{
			Name:           "ShouldReplaceAddressPostalCodeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{PrefixAttributeAddress + AttributeAddressPostalCode},
			Expect:         umExpectModify([]ldap.Change{umReplace("postalCode", "12345")}, nil),
		},
		{
			Name:           "ShouldReplaceAddressCountryRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{PrefixAttributeAddress + AttributeAddressCountry},
			Expect:         umExpectModify([]ldap.Change{umReplace("c", "US")}, nil),
		},
		{
			Name:           "ShouldReplaceAddressCountryActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{PrefixAttributeAddress + AttributeAddressCountry},
			Expect:         umExpectModify([]ldap.Change{umReplace("c", "US")}, nil),
		},
		{
			Name:           "ShouldIgnoreUnknownAddressSubFieldRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{PrefixAttributeAddress + "unknown"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldIgnoreUnknownAddressSubFieldActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{PrefixAttributeAddress + "unknown"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldFollowMaskOrderRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeMail, AttributeGivenName, PrefixAttributeAddress + AttributeAddressLocality, AttributeNickname},
			Expect: umExpectModify([]ldap.Change{
				umReplace("mail", "john@example.com"),
				umReplace("givenName", "John"),
				umReplace("l", "Springfield"),
				umReplace("nickname", "JD"),
			}, nil),
		},
		{
			Name:           "ShouldFollowMaskOrderActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeMail, AttributeGivenName, PrefixAttributeAddress + AttributeAddressLocality, AttributeNickname},
			Expect: umExpectModify([]ldap.Change{
				umReplace("mail", "john@example.com"),
				umReplace("givenName", "John"),
				umReplace("l", "Springfield"),
				umReplace("nickname", "JD"),
			}, nil),
		},
		{
			Name:           "ShouldRepeatChangeForDuplicateMaskFieldRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName, AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John"), umReplace("givenName", "John")}, nil),
		},
		{
			Name:           "ShouldRepeatChangeForDuplicateMaskFieldActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName, AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John"), umReplace("givenName", "John")}, nil),
		},
		{
			Name:           "ShouldSkipUnconfiguredAttributeRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.Nickname = ""
			},
			Have:   umNewFullUser(),
			Mask:   []string{AttributeNickname},
			Expect: umExpectNoModify,
		},
		{
			Name:           "ShouldSkipUnconfiguredAttributeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.Nickname = ""
			},
			Have:   umNewFullUser(),
			Mask:   []string{AttributeNickname},
			Expect: umExpectNoModify,
		},
		{
			Name:           "ShouldReplaceIntegerExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", 42),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "42")}, nil),
		},
		{
			Name:           "ShouldReplaceIntegerExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", 42),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "42")}, nil),
		},
		{
			Name:           "ShouldReplaceLargeFloatExtraWithExponentUntilB34RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", float64(1000000)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "1e+06")}, nil),
		},
		{
			Name:           "ShouldReplaceLargeFloatExtraWithExponentUntilB34ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", float64(1000000)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "1e+06")}, nil),
		},
		{
			Name:           "ShouldReplaceBooleanExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("isActive", true),
			Mask:           []string{PrefixAttributeExtra + "isActive"},
			Expect:         umExpectModify([]ldap.Change{umReplace("isActive", "TRUE")}, nil),
		},
		{
			Name:           "ShouldReplaceBooleanExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("isActive", true),
			Mask:           []string{PrefixAttributeExtra + "isActive"},
			Expect:         umExpectModify([]ldap.Change{umReplace("isActive", "TRUE")}, nil),
		},
		{
			Name:           "ShouldReplaceStringExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", "admin"),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umReplace("memberRoles", "admin")}, nil),
		},
		{
			Name:           "ShouldReplaceStringExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", "admin"),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umReplace("memberRoles", "admin")}, nil),
		},
		{
			Name:           "ShouldReplaceStringSliceExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", []string{"a", "b"}),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umReplace("memberRoles", "a", "b")}, nil),
		},
		{
			Name:           "ShouldReplaceStringSliceExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", []string{"a", "b"}),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umReplace("memberRoles", "a", "b")}, nil),
		},
		{
			Name:           "ShouldDeleteEmptyStringExtraUntilB32RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", ""),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umDeleteEmpty("memberRoles")}, nil),
		},
		{
			Name:           "ShouldDeleteEmptyStringExtraUntilB32ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", ""),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umDeleteEmpty("memberRoles")}, nil),
		},
		{
			Name:           "ShouldDeleteEmptyStringSliceExtraUntilB32RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", []string{}),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umDeleteEmpty("memberRoles")}, nil),
		},
		{
			Name:           "ShouldDeleteEmptyStringSliceExtraUntilB32ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", []string{}),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umDeleteEmpty("memberRoles")}, nil),
		},
		{
			Name:           "ShouldSkipNilExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", nil),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldSkipNilExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", nil),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldSkipExtraMissingFromInputRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("isActive", true),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldSkipExtraMissingFromInputActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("isActive", true),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldSkipExtraWhenInputHasNoExtrasRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldSkipExtraWhenInputHasNoExtrasActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldSkipUnknownExtraUntilB34RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("unknown", "value"),
			Mask:           []string{PrefixAttributeExtra + "unknown"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldSkipUnknownExtraUntilB34ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("unknown", "value"),
			Mask:           []string{PrefixAttributeExtra + "unknown"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldNotMapNamedExtraByLDAPAttributeRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employeeNumber", 42),
			Mask:           []string{PrefixAttributeExtra + "employeeNumber"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldNotMapNamedExtraByLDAPAttributeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employeeNumber", 42),
			Mask:           []string{PrefixAttributeExtra + "employeeNumber"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldSkipGroupsWhenNilRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGroups},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldSkipGroupsWhenNilActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGroups},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldUpdateGroupsWithSecondClientBeforeAttributeModifyUntilB33RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}, GivenName: "John"},
			Mask:           []string{AttributeGivenName, AttributeGroups},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.GetClient(m.groups),
					m.UserSearch(m.groups),
					m.CurrentGroupsSearch(m.groups, umGroupNames(), nil),
					m.GroupDNSearch(m.groups, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.groups, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModify(m.groups, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umUserDN}}}}}, nil),
					m.ReleaseClient(m.groups),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("givenName", "John")}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldUpdateGroupsWithSecondClientBeforeAttributeModifyUntilB33ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}, GivenName: "John"},
			Mask:           []string{AttributeGivenName, AttributeGroups},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.GetClient(m.groups),
					m.UserSearch(m.groups),
					m.CurrentGroupsSearch(m.groups, umGroupNames(), nil),
					m.GroupDNSearch(m.groups, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.groups, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModify(m.groups, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umUserDN}}}}}, nil),
					m.ReleaseClient(m.groups),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("givenName", "John")}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldReturnGroupErrorWithoutModifyUntilB33RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}, GivenName: "John"},
			Mask:           []string{AttributeGivenName, AttributeGroups},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.GetClient(m.groups),
					m.UserSearch(m.groups),
					m.CurrentGroupsSearch(m.groups, umGroupNames(), nil),
					m.GroupDNSearch(m.groups, "admins", umEntries(), nil),
					m.ReleaseClient(m.groups),
					m.ReleaseClient(m.client),
				)
			},
			Err: "group 'admins' does not exist: group not found",
		},
		{
			Name:           "ShouldReturnGroupErrorWithoutModifyUntilB33ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}, GivenName: "John"},
			Mask:           []string{AttributeGivenName, AttributeGroups},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.GetClient(m.groups),
					m.UserSearch(m.groups),
					m.CurrentGroupsSearch(m.groups, umGroupNames(), nil),
					m.GroupDNSearch(m.groups, "admins", umEntries(), nil),
					m.ReleaseClient(m.groups),
					m.ReleaseClient(m.client),
				)
			},
			Err: "group 'admins' does not exist: group not found",
		},
		{
			Name:           "ShouldReturnNilOnNoSuchAttributeUntilB32RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, ldap.NewError(ldap.LDAPResultNoSuchAttribute, errors.New("no such attribute"))),
		},
		{
			Name:           "ShouldReturnNilOnNoSuchAttributeUntilB32ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, ldap.NewError(ldap.LDAPResultNoSuchAttribute, errors.New("no such attribute"))),
		},
		{
			Name:           "ShouldReturnUserNotFoundOnNoSuchObjectRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, ldap.NewError(ldap.LDAPResultNoSuchObject, errors.New("no such object"))),
			Err:            "unable to update user 'john': user not found",
		},
		{
			Name:           "ShouldReturnUserNotFoundOnNoSuchObjectActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, ldap.NewError(ldap.LDAPResultNoSuchObject, errors.New("no such object"))),
			Err:            "unable to update user 'john': user not found",
		},
		{
			Name:           "ShouldFormatInvalidAttributeSyntaxWithoutWrappingUntilB32RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, ldap.NewError(ldap.LDAPResultInvalidAttributeSyntax, errors.New("bad syntax"))),
			Err:            "invalid attribute syntax: LDAP Result Code 21 \"Invalid Attribute Syntax\": bad syntax",
		},
		{
			Name:           "ShouldFormatInvalidAttributeSyntaxWithoutWrappingUntilB32ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, ldap.NewError(ldap.LDAPResultInvalidAttributeSyntax, errors.New("bad syntax"))),
			Err:            "invalid attribute syntax: LDAP Result Code 21 \"Invalid Attribute Syntax\": bad syntax",
		},
		{
			Name:           "ShouldWrapOtherResultCodeRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
			Err:            "unable to update user 'john': LDAP Result Code 53 \"Unwilling To Perform\": no",
		},
		{
			Name:           "ShouldWrapOtherResultCodeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
			Err:            "unable to update user 'john': LDAP Result Code 53 \"Unwilling To Perform\": no",
		},
		{
			Name:           "ShouldWrapNonLDAPErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, errors.New("connection reset")),
			Err:            "unable to update user 'john': connection reset",
		},
		{
			Name:           "ShouldWrapNonLDAPErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, errors.New("connection reset")),
			Err:            "unable to update user 'john': connection reset",
		},
		{
			Name:           "ShouldFollowModifyReferralThroughWrapperRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewFullUser(),
			Mask: []string{AttributeGivenName},
			Expect: func(m *umMocks) {
				request := &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("givenName", "John")}}

				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.client.EXPECT().ModifyWithResult(umEqual(request)).Return(&ldap.ModifyResult{Referral: umReferralAddress}, nil),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umModify(m.referral, request, nil),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldFollowModifyReferralThroughWrapperActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewFullUser(),
			Mask: []string{AttributeGivenName},
			Expect: func(m *umMocks) {
				request := &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("givenName", "John")}}

				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.client.EXPECT().ModifyWithResult(umEqual(request)).Return(&ldap.ModifyResult{Referral: umReferralAddress}, nil),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umModify(m.referral, request, nil),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldReplaceMixedSliceExtraWithUppercaseBooleansUntilB34RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", []any{"a", 2, true}),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umReplace("memberRoles", "a", "2", "TRUE")}, nil),
		},
		{
			Name:           "ShouldReplaceMixedSliceExtraWithLowercaseBooleansUntilB34ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", []any{"a", 2, true}),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umReplace("memberRoles", "a", "2", "true")}, nil),
		},
		{
			Name:           "ShouldReplaceMapExtraWithFormatUntilB34RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", map[string]any{"k": "v"}),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umReplace("memberRoles", "map[k:v]")}, nil),
		},
		{
			Name:           "ShouldDropMapExtraSilentlyUntilB34ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", map[string]any{"k": "v"}),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldReplaceUnsignedExtraWithFormatUntilB34RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", uint(7)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "7")}, nil),
		},
		{
			Name:           "ShouldDropUnsignedExtraSilentlyUntilB34ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", uint(7)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectNoModify,
		},
		{
			Name:           "ShouldIgnoreReleaseErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("givenName", "John")}}, nil),
					m.ReleaseClientError(m.client),
				)
			},
		},
		{
			Name:           "ShouldIgnoreReleaseErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("givenName", "John")}}, nil),
					m.ReleaseClientError(m.client),
				)
			},
		},
		{
			Name:           "ShouldReplaceInt32ExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", int32(42)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "42")}, nil),
		},
		{
			Name:           "ShouldReplaceFloat32ExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", float32(2.5)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "2.5")}, nil),
		},
		{
			Name:           "ShouldReplaceInt32ExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", int32(42)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "42")}, nil),
		},
		{
			Name:           "ShouldReplaceFloat32ExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", float32(2.5)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "2.5")}, nil),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			config := newUMTestConfig(tc.Implementation)

			if tc.Setup != nil {
				tc.Setup(config)
			}

			provider := NewLDAPUserProviderWithFactory(config, false, mocks.factory)

			if tc.Expect != nil {
				tc.Expect(mocks)
			}

			err := provider.Management.UpdateUserWithMask("john", tc.Have, tc.Mask)

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}
		})
	}
}

func TestLDAPUserManagementDeleteUser(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Expect         func(m *umMocks)
		Err            string
	}{
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to delete user 'john': pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to delete user 'john': pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenUserNotFoundRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umUserSearch(m.implementation), &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to retrieve user profile for deletion of user 'john': user not found",
		},
		{
			Name:           "ShouldReturnErrorWhenUserNotFoundActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umUserSearch(m.implementation), &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to retrieve user profile for deletion of user 'john': user not found",
		},
		{
			Name:           "ShouldReturnErrorWhenUserSearchFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umUserSearch(m.implementation), nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to retrieve user profile for deletion of user 'john': cannot find user DN of user 'john'. Cause: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnErrorWhenUserSearchFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umUserSearch(m.implementation), nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to retrieve user profile for deletion of user 'john': cannot find user DN of user 'john'. Cause: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnErrorWhenDeleteFailsUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to delete user 'john': LDAP Result Code 53 \"Unwilling To Perform\": no",
		},
		{
			Name:           "ShouldReturnErrorWhenDeleteFailsUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to delete user 'john': LDAP Result Code 53 \"Unwilling To Perform\": no",
		},
		{
			Name:           "ShouldNotFollowReferralWhenReferralsNotPermittedRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to delete user 'john': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldNotFollowReferralWhenReferralsNotPermittedActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to delete user 'john': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldDeleteWithoutRemovingMembershipsUntilB31AndB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldDeleteDirectlyUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldFollowReferralWithAddressOnlyUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress)),
					umDel(m.referral, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotFollowReferralUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to delete user 'john': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldReturnErrorWhenReferralClientFailsUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClientError(errors.New("dial failed"), WithAddress(umReferralAddress)),
					m.ReleaseClient(m.client),
				)
			},
			Err: "error occurred connecting to referred LDAP server 'ldap://192.168.0.1': dial failed",
		},
		{
			Name:           "ShouldReturnErrorWhenReferralDeleteFailsUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress)),
					umDel(m.referral, &ldap.DelRequest{DN: umUserDN}, ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
			Err: "error occurred performing delete on referred LDAP server 'ldap://192.168.0.1': LDAP Result Code 53 \"Unwilling To Perform\": no",
		},
		{
			Name:           "ShouldNotFollowReferralWithoutReferralPacketRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, ldap.NewError(ldap.LDAPResultReferral, errors.New("referral"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to delete user 'john': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldIgnoreReleaseErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClientError(m.client),
				)
			},
		},
		{
			Name:           "ShouldIgnoreReleaseErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClientError(m.client),
				)
			},
		},
		{
			Name:           "ShouldIgnoreReferralReleaseErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress)),
					umDel(m.referral, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClientError(m.referral),
					m.ReleaseClient(m.client),
				)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			config := newUMTestConfig(tc.Implementation)

			if tc.Setup != nil {
				tc.Setup(config)
			}

			provider := NewLDAPUserProviderWithFactory(config, false, mocks.factory)

			if tc.Expect != nil {
				tc.Expect(mocks)
			}

			err := provider.Management.DeleteUser("john")

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}
		})
	}
}

func TestLDAPUserManagementUpdateUserGroups(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Username       string
		Have           []string
		Expect         func(m *umMocks)
		Err            string
	}{
		{
			Name:           "ShouldReturnErrorWhenUsernameEmptyRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           []string{"admins"},
			Err:            "username cannot be empty",
		},
		{
			Name:           "ShouldReturnErrorWhenUsernameEmptyActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           []string{"admins"},
			Err:            "username cannot be empty",
		},
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{"admins"},
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to get LDAP client for group update: pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{"admins"},
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to get LDAP client for group update: pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenUserNotFoundRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{"admins"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umUserSearch(m.implementation), &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to retrieve user profile for group update of user 'john': user not found",
		},
		{
			Name:           "ShouldReturnErrorWhenUserNotFoundActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{"admins"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umUserSearch(m.implementation), &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to retrieve user profile for group update of user 'john': user not found",
		},
		{
			Name:           "ShouldReturnErrorWhenCurrentGroupsSearchFailsUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{"admins"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to retrieve current groups for user 'john': failed to search for user's current groups: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnErrorWhenCurrentGroupsSearchFailsUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{"admins"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to retrieve current groups for user 'john': failed to search for user's current groups: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldSearchCurrentGroupsByMemberOnlyUntilB39AndB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{"admins"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldSearchCurrentGroupsByMemberOnlyUntilB39AndB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{"admins"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldIgnoreEmptyAndDuplicateTargetGroupsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{"admins", "", "admins"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldIgnoreEmptyAndDuplicateTargetGroupsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{"admins", "", "admins"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldIgnoreCurrentGroupEntriesWithoutNameRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umEntries("cn=unnamed,ou=groups,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldIgnoreCurrentGroupEntriesWithoutNameActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umEntries("cn=unnamed,ou=groups,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAddUserToGroupDirectlyUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAddUserToGroupDirectlyUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldEscapeGroupNameInGroupSearchRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{"dev(s)*"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "dev\\28s\\29\\2a", umEntries("cn=dev(s)*,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "dev\\28s\\29\\2a", umEntries("cn=dev(s)*,ou=groups,dc=example,dc=com"), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=dev(s)*,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldEscapeGroupNameInGroupSearchActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{"dev(s)*"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "dev\\28s\\29\\2a", umEntries("cn=dev(s)*,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "dev\\28s\\29\\2a", umEntries("cn=dev(s)*,ou=groups,dc=example,dc=com"), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=dev(s)*,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldReturnErrorWhenTargetGroupMissingRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "group 'devs' does not exist: group not found",
		},
		{
			Name:           "ShouldReturnErrorWhenTargetGroupMissingActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "group 'devs' does not exist: group not found",
		},
		{
			Name:           "ShouldDropGroupExistenceErrorUntilB32RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "devs", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to check group existence for group 'devs'",
		},
		{
			Name:           "ShouldDropGroupExistenceErrorUntilB32ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "devs", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to check group existence for group 'devs'",
		},
		{
			Name:           "ShouldReturnErrorWhenGroupDisappearsBeforeAddRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to find group 'devs': group 'devs' not found: group not found",
		},
		{
			Name:           "ShouldReturnErrorWhenGroupDisappearsBeforeAddActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to find group 'devs': group 'devs' not found: group not found",
		},
		{
			Name:           "ShouldReturnErrorWhenAddModifyFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, ldap.NewError(ldap.LDAPResultAttributeOrValueExists, errors.New("exists"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': LDAP Result Code 20 \"Attribute Or Value Exists\": exists",
		},
		{
			Name:           "ShouldReturnErrorWhenAddModifyFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, ldap.NewError(ldap.LDAPResultAttributeOrValueExists, errors.New("exists"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': LDAP Result Code 20 \"Attribute Or Value Exists\": exists",
		},
		{
			Name:           "ShouldRemoveUserFromGroupDirectlyUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com", umUserDN), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRemoveUserFromGroupDirectlyUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com", umUserDN), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRemoveWhenTargetIsNilRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com", umUserDN), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRemoveWhenTargetIsNilActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com", umUserDN), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRemoveBeforeAddRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com", umUserDN), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRemoveBeforeAddActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com", umUserDN), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldSkipRemovalWhenGroupNotFoundRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries(), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldSkipRemovalWhenGroupNotFoundActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries(), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldReturnErrorWhenRemovalGroupSearchFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to check if group 'admins' exists: error searching for group 'admins': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnErrorWhenRemovalGroupSearchFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to check if group 'admins' exists: error searching for group 'admins': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldSkipRemovalWhenNotMemberRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.NonMembershipResult("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldSkipRemovalWhenNotMemberActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.NonMembershipResult("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldSkipRemovalWhenGroupObjectMissingRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", nil, ldap.NewError(ldap.LDAPResultNoSuchObject, errors.New("no such object"))),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldSkipRemovalWhenGroupObjectMissingActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", nil, ldap.NewError(ldap.LDAPResultNoSuchObject, errors.New("no such object"))),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldWrapMembershipSearchErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to check group membership for group 'cn=admins,ou=groups,dc=example,dc=com' on user 'cn=John Doe (IT),ou=users,dc=example,dc=com': error occurred searching for group 'cn=admins,ou=groups,dc=example,dc=com': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldWrapMembershipSearchErrorUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to check group membership for group 'cn=admins,ou=groups,dc=example,dc=com' on user 'cn=John Doe (IT),ou=users,dc=example,dc=com': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnRemovalErrorWithUserDNRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com", umUserDN), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, ldap.NewError(ldap.LDAPResultObjectClassViolation, errors.New("must have member"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to remove user 'cn=John Doe (IT),ou=users,dc=example,dc=com' from group 'admins': LDAP Result Code 65 \"Object Class Violation\": must have member",
		},
		{
			Name:           "ShouldReturnRemovalErrorWithoutUserDNActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com", umUserDN), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, ldap.NewError(ldap.LDAPResultObjectClassViolation, errors.New("must have member"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to remove user from group 'admins': LDAP Result Code 65 \"Object Class Violation\": must have member",
		},
		{
			Name:           "ShouldAttemptAllChangesAndJoinErrorsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com", umUserDN), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to remove user 'cn=John Doe (IT),ou=users,dc=example,dc=com' from group 'admins': LDAP Result Code 50 \"Insufficient Access Rights\": denied\nfailed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': LDAP Result Code 50 \"Insufficient Access Rights\": denied",
		},
		{
			Name:           "ShouldAttemptAllChangesAndJoinErrorsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com", umUserDN), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to remove user from group 'admins': LDAP Result Code 50 \"Insufficient Access Rights\": denied\nfailed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': LDAP Result Code 50 \"Insufficient Access Rights\": denied",
		},
		{
			Name:           "ShouldSkipRemovalWhenMemberDNDiffersInCaseUntilB39RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com", "CN=John Doe (IT),OU=users,DC=example,DC=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldSkipRemovalWhenGroupObjectEmptyRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRequestFixedMemberAttributesAndSkipRemovalUntilB39RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.GroupMember = "memberUid"
			},
			Username: "john",
			Have:     []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umSearch(m.client, &ldap.SearchRequest{
						BaseDN:       umGroupsBaseDN,
						Scope:        ldap.ScopeWholeSubtree,
						DerefAliases: ldap.NeverDerefAliases,
						Filter:       "(memberUid=" + umUserDNFilter + ")",
						Attributes:   []string{"cn"},
					}, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com", umUserDN), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldSearchMembershipWithConfiguredMemberAttributeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.GroupMember = "uniqueMember"
			},
			Username: "john",
			Have:     []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umSearch(m.client, &ldap.SearchRequest{
						BaseDN:       umGroupsBaseDN,
						Scope:        ldap.ScopeWholeSubtree,
						DerefAliases: ldap.NeverDerefAliases,
						Filter:       "(uniqueMember=" + umUserDNFilter + ")",
						Attributes:   []string{"cn"},
					}, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umSearch(m.client, &ldap.SearchRequest{
						BaseDN:       "cn=admins,ou=groups,dc=example,dc=com",
						Scope:        ldap.ScopeBaseObject,
						DerefAliases: ldap.NeverDerefAliases,
						Filter:       "(uniqueMember=" + umUserDNFilter + ")",
						Attributes:   []string{"dn"},
					}, umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.DeleteAttribute, Modification: ldap.PartialAttribute{Type: "uniqueMember", Vals: []string{umUserDN}}}}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldIgnoreReleaseErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{"admins"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.ReleaseClientError(m.client),
				)
			},
		},
		{
			Name:           "ShouldIgnoreReleaseErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{"admins"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.ReleaseClientError(m.client),
				)
			},
		},
		{
			Name:           "ShouldIgnoreCurrentGroupsSearchReferralsUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Username: "john",
			Have:     []string{"admins"},
			Expect: func(m *umMocks) {
				result := umGroupNames("admins")
				result.Referrals = []string{umReferralAddress}

				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, result, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotFollowReferralOnMembershipModifyUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Username: "john",
			Have:     []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldIgnoreCurrentGroupsSearchReferralsUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Username: "john",
			Have:     []string{"admins"},
			Expect: func(m *umMocks) {
				result := umGroupNames("admins")
				result.Referrals = []string{umReferralAddress}

				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, result, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotFollowReferralOnMembershipModifyUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Username: "john",
			Have:     []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldIgnoreMembershipSearchReferralsUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Username: "john",
			Have:     []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", &ldap.SearchResult{Referrals: []string{umReferralAddress}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldFollowMembershipSearchReferralsThroughWrapperRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Username: "john",
			Have:     []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", umWithReferrals(&ldap.SearchResult{}), nil),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.MembershipSearch(m.referral, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com", umUserDN), nil),
					m.ReleaseClient(m.referral),
					umModify(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			config := newUMTestConfig(tc.Implementation)

			if tc.Setup != nil {
				tc.Setup(config)
			}

			provider := NewLDAPUserProviderWithFactory(config, false, mocks.factory)

			if tc.Expect != nil {
				tc.Expect(mocks)
			}

			management, ok := provider.Management.(interface {
				UpdateUserGroups(username string, groups []string) error
			})

			if !assert.True(t, ok) {
				return
			}

			err := management.UpdateUserGroups(tc.Username, tc.Have)

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}
		})
	}
}

func TestLDAPUserManagementListGroups(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Expect         func(m *umMocks)
		Expected       []string
		Err            string
	}{
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to get LDAP client for listing groups: pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to get LDAP client for listing groups: pool exhausted",
		},
		{
			Name:           "ShouldListGroupsSingleLevelUntilB35RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				result := umGroupNames("admins", "devs")
				result.Entries = append(result.Entries, ldap.NewEntry("cn=unnamed,ou=groups,dc=example,dc=com", nil))

				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(result, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []string{"admins", "devs"},
		},
		{
			Name:           "ShouldListGroupsSingleLevelUntilB35ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				result := umGroupNames("admins", "devs")
				result.Entries = append(result.Entries, ldap.NewEntry("cn=unnamed,ou=groups,dc=example,dc=com", nil))

				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(result, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []string{"admins", "devs"},
		},
		{
			Name:           "ShouldReturnEmptyWhenNoEntriesRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(&ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []string{},
		},
		{
			Name:           "ShouldReturnEmptyWhenNoEntriesActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(&ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []string{},
		},
		{
			Name:           "ShouldReturnEmptyOnNoSuchObjectRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(nil, ldap.NewError(ldap.LDAPResultNoSuchObject, errors.New("no such object"))),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []string{},
		},
		{
			Name:           "ShouldReturnEmptyOnNoSuchObjectActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(nil, ldap.NewError(ldap.LDAPResultNoSuchObject, errors.New("no such object"))),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []string{},
		},
		{
			Name:           "ShouldReturnErrorWhenSearchFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "error occurred searching for all groups: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnErrorWhenSearchFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "error occurred searching for all groups: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldUseRFC2307bisManagementForCustom",
			Implementation: schema.LDAPImplementationCustom,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(umGroupNames("admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []string{"admins"},
		},
		{
			Name:           "ShouldUseRFC2307bisManagementForFreeIPA",
			Implementation: schema.LDAPImplementationFreeIPA,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(umGroupNames("admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []string{"admins"},
		},
		{
			Name:           "ShouldUseRFC2307bisManagementForLLDAP",
			Implementation: schema.LDAPImplementationLLDAP,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(umGroupNames("admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []string{"admins"},
		},
		{
			Name:           "ShouldUseRFC2307bisManagementForGLAuth",
			Implementation: schema.LDAPImplementationGLAuth,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(umGroupNames("admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []string{"admins"},
		},
		{
			Name:           "ShouldIgnoreReleaseErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(umGroupNames("admins"), nil),
					m.ReleaseClientError(m.client),
				)
			},
			Expected: []string{"admins"},
		},
		{
			Name:           "ShouldIgnoreReleaseErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(umGroupNames("admins"), nil),
					m.ReleaseClientError(m.client),
				)
			},
			Expected: []string{"admins"},
		},
		{
			Name:           "ShouldFollowSearchReferralsThroughWrapperRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(umWithReferrals(umGroupNames("admins")), nil),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umSearch(m.referral, m.ListGroupsRequest(), umGroupNames("admins", "devs"), nil),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []string{"admins", "devs"},
		},
		{
			Name:           "ShouldFollowSearchReferralsThroughWrapperActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(umWithReferrals(umGroupNames("admins")), nil),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umSearch(m.referral, m.ListGroupsRequest(), umGroupNames("admins", "devs"), nil),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []string{"admins", "devs"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			config := newUMTestConfig(tc.Implementation)

			if tc.Setup != nil {
				tc.Setup(config)
			}

			provider := NewLDAPUserProviderWithFactory(config, false, mocks.factory)

			if tc.Expect != nil {
				tc.Expect(mocks)
			}

			groups, err := provider.Management.ListGroups()

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}

			assert.Equal(t, tc.Expected, groups)
		})
	}
}

func TestLDAPUserManagementAddGroup(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Have           string
		Expect         func(m *umMocks)
		Err            string
	}{
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to get LDAP client for group creation: pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "devs",
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to get LDAP client for group creation: pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenExistenceSearchFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to check if group 'devs' exists: error searching for group 'devs': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnErrorWhenExistenceSearchFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to check if group 'devs' exists: error searching for group 'devs': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnErrorWhenGroupExistsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=other,ou=groups,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "error creating group 'devs': group already exists",
		},
		{
			Name:           "ShouldReturnErrorWhenGroupExistsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=other,ou=groups,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "error creating group 'devs': group already exists",
		},
		{
			Name:           "ShouldMapEntryAlreadyExistsUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, m.AddGroupRequest("cn=devs,ou=groups,dc=example,dc=com", "devs"), ldap.NewError(ldap.LDAPResultEntryAlreadyExists, errors.New("exists"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "error creating group 'devs': group already exists",
		},
		{
			Name:           "ShouldMapEntryAlreadyExistsUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, m.AddGroupRequest("cn=devs,ou=groups,dc=example,dc=com", "devs"), ldap.NewError(ldap.LDAPResultEntryAlreadyExists, errors.New("exists"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "error creating group 'devs': group already exists",
		},
		{
			Name:           "ShouldWrapAddErrorUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, m.AddGroupRequest("cn=devs,ou=groups,dc=example,dc=com", "devs"), ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to create group 'devs': LDAP Result Code 50 \"Insufficient Access Rights\": denied",
		},
		{
			Name:           "ShouldWrapAddErrorUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, m.AddGroupRequest("cn=devs,ou=groups,dc=example,dc=com", "devs"), ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to create group 'devs': LDAP Result Code 50 \"Insufficient Access Rights\": denied",
		},
		{
			Name:           "ShouldAddGroupUnderCreatedGroupsDNRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.CreatedGroupsDN = "ou=created"
			},
			Have: "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, m.AddGroupRequest("cn=devs,ou=created,ou=groups,dc=example,dc=com", "devs"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAddGroupUnderCreatedGroupsDNActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.CreatedGroupsDN = "ou=created"
			},
			Have: "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, m.AddGroupRequest("cn=devs,ou=created,ou=groups,dc=example,dc=com", "devs"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldEscapeGroupNameInDNAndFilterRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "dev,s(1)",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "dev,s\\281\\29", umEntries(), nil),
					umAdd(m.client, m.AddGroupRequest("cn=dev\\,s(1),ou=groups,dc=example,dc=com", "dev,s(1)"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldEscapeGroupNameInDNAndFilterActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "dev,s(1)",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "dev,s\\281\\29", umEntries(), nil),
					umAdd(m.client, m.AddGroupRequest("cn=dev\\,s(1),ou=groups,dc=example,dc=com", "dev,s(1)"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAddPlaceholderMemberUntilB35AndB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, &ldap.AddRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Attributes: []ldap.Attribute{
						{Type: "objectClass", Vals: []string{"groupOfNames"}},
						{Type: "cn", Vals: []string{"devs"}},
						{Type: "member", Vals: []string{"cn=placeholder,dc=example,dc=com"}},
					}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAddPlaceholderToConfiguredMemberAttributeUntilB35RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"posixGroup"}
				config.Attributes.GroupMember = "memberUid"
			},
			Have: "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, &ldap.AddRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Attributes: []ldap.Attribute{
						{Type: "objectClass", Vals: []string{"posixGroup"}},
						{Type: "cn", Vals: []string{"devs"}},
						{Type: "memberUid", Vals: []string{"cn=placeholder,dc=example,dc=com"}},
					}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldWriteUsernameAttributeWithoutMemberUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, &ldap.AddRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Attributes: []ldap.Attribute{
						{Type: "objectClass", Vals: []string{"top", "group"}},
						{Type: "cn", Vals: []string{"devs"}},
						{Type: "sAMAccountName", Vals: []string{"devs"}},
					}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldWriteConfiguredUsernameAttributeForGroupUntilB35ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.Username = "userPrincipalName"
			},
			Have: "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, &ldap.AddRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Attributes: []ldap.Attribute{
						{Type: "objectClass", Vals: []string{"top", "group"}},
						{Type: "cn", Vals: []string{"devs"}},
						{Type: "userPrincipalName", Vals: []string{"devs"}},
					}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldIgnoreReleaseErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, m.AddGroupRequest("cn=devs,ou=groups,dc=example,dc=com", "devs"), nil),
					m.ReleaseClientError(m.client),
				)
			},
		},
		{
			Name:           "ShouldIgnoreReleaseErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, m.AddGroupRequest("cn=devs,ou=groups,dc=example,dc=com", "devs"), nil),
					m.ReleaseClientError(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotFollowReferralOnAddUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, m.AddGroupRequest("cn=devs,ou=groups,dc=example,dc=com", "devs"), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to create group 'devs': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldNotFollowReferralOnAddUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, m.AddGroupRequest("cn=devs,ou=groups,dc=example,dc=com", "devs"), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to create group 'devs': LDAP Result Code 10 \"Referral\": referral",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			config := newUMTestConfig(tc.Implementation)

			if tc.Setup != nil {
				tc.Setup(config)
			}

			provider := NewLDAPUserProviderWithFactory(config, false, mocks.factory)

			if tc.Expect != nil {
				tc.Expect(mocks)
			}

			err := provider.Management.AddGroup(tc.Have)

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}
		})
	}
}

func TestLDAPUserManagementDeleteGroup(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Expect         func(m *umMocks)
		Err            string
	}{
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to get LDAP client for group deletion: pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to get LDAP client for group deletion: pool exhausted",
		},
		{
			Name:           "ShouldReturnGroupNotFoundUnwrappedRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "group not found",
		},
		{
			Name:           "ShouldReturnGroupNotFoundUnwrappedActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "group not found",
		},
		{
			Name:           "ShouldReturnErrorWhenSearchFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to check if group 'devs' exists: error searching for group 'devs': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnErrorWhenSearchFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to check if group 'devs' exists: error searching for group 'devs': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldDeleteFoundDNDirectlyUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=created,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=created,ou=groups,dc=example,dc=com"}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldDeleteFoundDNDirectlyUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=created,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=created,ou=groups,dc=example,dc=com"}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldWrapDeleteErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, ldap.NewError(ldap.LDAPResultNotAllowedOnNonLeaf, errors.New("non leaf"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to delete group 'devs': LDAP Result Code 66 \"Not Allowed On Non Leaf\": non leaf",
		},
		{
			Name:           "ShouldWrapDeleteErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, ldap.NewError(ldap.LDAPResultNotAllowedOnNonLeaf, errors.New("non leaf"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to delete group 'devs': LDAP Result Code 66 \"Not Allowed On Non Leaf\": non leaf",
		},
		{
			Name:           "ShouldNotFollowReferralUntilB55RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to delete group 'devs': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldNotFollowReferralUntilB55ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to delete group 'devs': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldIgnoreReleaseErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, nil),
					m.ReleaseClientError(m.client),
				)
			},
		},
		{
			Name:           "ShouldIgnoreReleaseErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, nil),
					m.ReleaseClientError(m.client),
				)
			},
		},
		{
			Name:           "ShouldFollowGroupDNSearchReferralsThroughWrapperRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umWithReferrals(umEntries()), nil),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.GroupDNSearch(m.referral, "devs", umEntries("cn=devs,ou=referred,dc=example,dc=com"), nil),
					m.ReleaseClient(m.referral),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=referred,dc=example,dc=com"}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldFollowGroupDNSearchReferralsThroughWrapperActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umWithReferrals(umEntries()), nil),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.GroupDNSearch(m.referral, "devs", umEntries("cn=devs,ou=referred,dc=example,dc=com"), nil),
					m.ReleaseClient(m.referral),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=referred,dc=example,dc=com"}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			config := newUMTestConfig(tc.Implementation)

			if tc.Setup != nil {
				tc.Setup(config)
			}

			provider := NewLDAPUserProviderWithFactory(config, false, mocks.factory)

			if tc.Expect != nil {
				tc.Expect(mocks)
			}

			err := provider.Management.DeleteGroup("devs")

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}
		})
	}
}

func TestLDAPUserManagementValidateUserData(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Have           *UserDetailsExtended
		Expected       *UserDetailsExtended
		Err            string
	}{
		{
			Name:           "ShouldReturnErrorWhenNilRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Err:            "user data cannot be nil",
		},
		{
			Name:           "ShouldReturnErrorWhenNilActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Err:            "user data cannot be nil",
		},
		{
			Name:           "ShouldReportAllMissingWhenUserDetailsNilRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{},
			Err:            "missing required attributes: username, password, family_name, mail",
		},
		{
			Name:           "ShouldReportAllMissingWhenUserDetailsNilActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{},
			Err:            "missing required attributes: username, password, family_name, mail",
		},
		{
			Name:           "ShouldReportMissingInRequiredOrderRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, FamilyName: "Doe"},
			Err:            "missing required attributes: password, mail",
		},
		{
			Name:           "ShouldReportMissingInRequiredOrderActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, FamilyName: "Doe"},
			Err:            "missing required attributes: password, mail",
		},
		{
			Name:           "ShouldDeriveCommonNameFromFamilyNameOnInputUntilB52RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expected:       &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, FamilyName: "Doe", CommonName: "Doe", Password: "password"},
		},
		{
			Name:           "ShouldDeriveCommonNameFromFamilyNameOnInputUntilB52ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expected:       &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, FamilyName: "Doe", CommonName: "Doe", Password: "password"},
		},
		{
			Name:           "ShouldDeriveCommonNameFromGivenAndFamilyNameOnInputUntilB52RFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", Password: "password"},
			Expected:       &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", CommonName: "John Doe", Password: "password"},
		},
		{
			Name:           "ShouldDeriveCommonNameFromGivenAndFamilyNameOnInputUntilB52ActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", Password: "password"},
			Expected:       &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", CommonName: "John Doe", Password: "password"},
		},
		{
			Name:           "ShouldKeepCommonNameRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", CommonName: "JD", Password: "password"},
			Expected:       &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", CommonName: "JD", Password: "password"},
		},
		{
			Name:           "ShouldKeepCommonNameActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", CommonName: "JD", Password: "password"},
			Expected:       &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", CommonName: "JD", Password: "password"},
		},
		{
			Name:           "ShouldDeriveCommonNameBeforeRejectingEmailRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"not-an-email"}}, FamilyName: "Doe", Password: "password"},
			Expected:       &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"not-an-email"}}, FamilyName: "Doe", CommonName: "Doe", Password: "password"},
			Err:            "invalid email address: not-an-email",
		},
		{
			Name:           "ShouldDeriveCommonNameBeforeRejectingEmailActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"not-an-email"}}, FamilyName: "Doe", Password: "password"},
			Expected:       &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"not-an-email"}}, FamilyName: "Doe", CommonName: "Doe", Password: "password"},
			Err:            "invalid email address: not-an-email",
		},
		{
			Name:           "ShouldRejectMultipleEmailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com", "jd@example.com"}}, FamilyName: "Doe", Password: "password"},
			Err:            "multiple emails not supported, only one email address is allowed",
		},
		{
			Name:           "ShouldRejectMultipleEmailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com", "jd@example.com"}}, FamilyName: "Doe", Password: "password"},
			Err:            "multiple emails not supported, only one email address is allowed",
		},
		{
			Name:           "ShouldAppendConfiguredRequiredAttributesRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.RequiredAttributes = []string{"given_name", "employee_number"}
			},
			Have: umNewUser(),
			Err:  "missing required attributes: given_name, employee_number",
		},
		{
			Name:           "ShouldAppendConfiguredRequiredAttributesActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.RequiredAttributes = []string{"given_name", "employee_number"}
			},
			Have: umNewUser(),
			Err:  "missing required attributes: given_name, employee_number",
		},
		{
			Name:           "ShouldSatisfyRequiredExtraByNameRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.RequiredAttributes = []string{"employee_number", "isActive", "street_address"}
			},
			Have: func() *UserDetailsExtended {
				user := umNewUserWithExtra("employee_number", 0)
				user.Extra["isActive"] = false
				user.Address = &UserDetailsAddress{StreetAddress: "1 Main St"}

				return user
			}(),
		},
		{
			Name:           "ShouldSatisfyRequiredExtraByNameActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.RequiredAttributes = []string{"employee_number", "isActive", "street_address"}
			},
			Have: func() *UserDetailsExtended {
				user := umNewUserWithExtra("employee_number", 0)
				user.Extra["isActive"] = false
				user.Address = &UserDetailsAddress{StreetAddress: "1 Main St"}

				return user
			}(),
		},
		{
			Name:           "ShouldTreatNilRequiredExtraAsMissingRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.RequiredAttributes = []string{"employee_number"}
			},
			Have: umNewUserWithExtra("employee_number", nil),
			Err:  "missing required attributes: employee_number",
		},
		{
			Name:           "ShouldTreatNilRequiredExtraAsMissingActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.RequiredAttributes = []string{"employee_number"}
			},
			Have: umNewUserWithExtra("employee_number", nil),
			Err:  "missing required attributes: employee_number",
		},
		{
			Name:           "ShouldNeverSatisfyValidatorVocabularyForRequiredAttributesRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.RequiredAttributes = []string{"address", "address.street_address", "groups", "full_name", "employeeNumber"}
			},
			Have: func() *UserDetailsExtended {
				user := umNewUserWithGroups("admins")
				user.DisplayName = "John Doe"
				user.Extra = map[string]any{"employee_number": 42}
				user.Address = &UserDetailsAddress{StreetAddress: "1 Main St"}

				return user
			}(),
			Err: "missing required attributes: address, address.street_address, groups, full_name, employeeNumber",
		},
		{
			Name:           "ShouldNeverSatisfyValidatorVocabularyForRequiredAttributesActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.RequiredAttributes = []string{"address", "address.street_address", "groups", "full_name", "employeeNumber"}
			},
			Have: func() *UserDetailsExtended {
				user := umNewUserWithGroups("admins")
				user.DisplayName = "John Doe"
				user.Extra = map[string]any{"employee_number": 42}
				user.Address = &UserDetailsAddress{StreetAddress: "1 Main St"}

				return user
			}(),
			Err: "missing required attributes: address, address.street_address, groups, full_name, employeeNumber",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			config := newUMTestConfig(tc.Implementation)

			if tc.Setup != nil {
				tc.Setup(config)
			}

			provider := NewLDAPUserProviderWithFactory(config, false, mocks.factory)

			err := provider.Management.ValidateUserData(tc.Have)

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}

			if tc.Expected != nil {
				assert.Equal(t, tc.Expected, tc.Have)
			}
		})
	}
}

func TestLDAPUserManagementValidatePartialUpdate(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Have           *UserDetailsExtended
		Mask           []string
		Err            string
	}{
		{
			Name:           "ShouldReturnErrorWhenNilRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Mask:           []string{AttributeMail},
			Err:            "user data cannot be nil",
		},
		{
			Name:           "ShouldReturnErrorWhenNilActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Mask:           []string{AttributeMail},
			Err:            "user data cannot be nil",
		},
		{
			Name:           "ShouldIgnoreEmailWhenMaskOmitsMailRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"bad"}}},
			Mask:           []string{AttributeGivenName},
		},
		{
			Name:           "ShouldIgnoreEmailWhenMaskOmitsMailActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"bad"}}},
			Mask:           []string{AttributeGivenName},
		},
		{
			Name:           "ShouldRejectInvalidEmailRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"john@example.com", "bad"}}},
			Mask:           []string{AttributeMail},
			Err:            "invalid email address: bad",
		},
		{
			Name:           "ShouldRejectInvalidEmailActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"john@example.com", "bad"}}},
			Mask:           []string{AttributeMail},
			Err:            "invalid email address: bad",
		},
		{
			Name:           "ShouldAllowMultipleValidEmailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"john@example.com", "jd@example.com"}}},
			Mask:           []string{AttributeMail},
		},
		{
			Name:           "ShouldAllowMultipleValidEmailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"john@example.com", "jd@example.com"}}},
			Mask:           []string{AttributeMail},
		},
		{
			Name:           "ShouldAllowNilUserDetailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{},
			Mask:           []string{AttributeMail},
		},
		{
			Name:           "ShouldAllowNilUserDetailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{},
			Mask:           []string{AttributeMail},
		},
		{
			Name:           "ShouldAllowEmptyEmailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{}},
			Mask:           []string{AttributeMail},
		},
		{
			Name:           "ShouldAllowEmptyEmailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{}},
			Mask:           []string{AttributeMail},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			config := newUMTestConfig(tc.Implementation)

			if tc.Setup != nil {
				tc.Setup(config)
			}

			provider := NewLDAPUserProviderWithFactory(config, false, mocks.factory)

			err := provider.Management.ValidatePartialUpdate(tc.Have, tc.Mask)

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}
		})
	}
}

func TestLDAPUserManagementGetSupportedAttributes(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Expected       map[string]UserManagementAttributeMetadata
	}{
		{
			Name:           "ShouldReturnConfiguredAttributesRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expected: map[string]UserManagementAttributeMetadata{
				"username":              {Type: Text, Label: "Username"},
				"display_name":          {Type: Text, Label: "Display Name"},
				"family_name":           {Type: Text, Label: "Last Name"},
				"given_name":            {Type: Text, Label: "First Name"},
				"middle_name":           {Type: Text, Label: "Middle Name"},
				"nickname":              {Type: Text, Label: "Nickname"},
				"gender":                {Type: Text, Label: "Gender"},
				"birthdate":             {Type: Date, Label: "Birthdate"},
				"website":               {Type: Url, Label: "Website"},
				"profile":               {Type: Url, Label: "Profile"},
				"picture":               {Type: Url, Label: "Picture"},
				"zoneinfo":              {Type: Text, Label: "Timezone"},
				"locale":                {Type: Text, Label: "Locale"},
				"phone_number":          {Type: Telephone, Label: "Phone"},
				"phone_extension":       {Type: Text, Label: "Phone Ext."},
				"street_address":        {Type: Text, Label: "Street"},
				"locality":              {Type: Text, Label: "City"},
				"region":                {Type: Text, Label: "State"},
				"postal_code":           {Type: Text, Label: "Zip"},
				"country":               {Type: Text, Label: "Country"},
				"mail":                  {Type: Email, Label: "Email"},
				"password":              {Type: Password, Label: "Password"},
				"groups":                {Type: Groups, Multiple: true, Label: "Groups"},
				"extra.employee_number": {Type: Number},
				"extra.isActive":        {Type: Checkbox},
				"extra.roles":           {Type: Text, Multiple: true},
			},
		},
		{
			Name:           "ShouldReturnConfiguredAttributesActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expected: map[string]UserManagementAttributeMetadata{
				"username":              {Type: Text, Label: "Username"},
				"display_name":          {Type: Text, Label: "Display Name"},
				"family_name":           {Type: Text, Label: "Last Name"},
				"given_name":            {Type: Text, Label: "First Name"},
				"middle_name":           {Type: Text, Label: "Middle Name"},
				"nickname":              {Type: Text, Label: "Nickname"},
				"gender":                {Type: Text, Label: "Gender"},
				"birthdate":             {Type: Date, Label: "Birthdate"},
				"website":               {Type: Url, Label: "Website"},
				"profile":               {Type: Url, Label: "Profile"},
				"picture":               {Type: Url, Label: "Picture"},
				"zoneinfo":              {Type: Text, Label: "Timezone"},
				"locale":                {Type: Text, Label: "Locale"},
				"phone_number":          {Type: Telephone, Label: "Phone"},
				"phone_extension":       {Type: Text, Label: "Phone Ext."},
				"street_address":        {Type: Text, Label: "Street"},
				"locality":              {Type: Text, Label: "City"},
				"region":                {Type: Text, Label: "State"},
				"postal_code":           {Type: Text, Label: "Zip"},
				"country":               {Type: Text, Label: "Country"},
				"mail":                  {Type: Email, Label: "Email"},
				"password":              {Type: Password, Label: "Password"},
				"groups":                {Type: Groups, Multiple: true, Label: "Groups"},
				"extra.employee_number": {Type: Number},
				"extra.isActive":        {Type: Checkbox},
				"extra.roles":           {Type: Text, Multiple: true},
			},
		},
		{
			Name:           "ShouldOmitUnconfiguredAndBlockedAttributesRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes = schema.AuthenticationBackendLDAPAttributes{
					DistinguishedName: "distinguishedName",
					Username:          "uid",
					Mail:              "mail",
					MemberOf:          "memberOf",
					GroupName:         "cn",
					GroupMember:       "member",
					Extra: map[string]schema.AuthenticationBackendLDAPAttributesAttribute{
						"plain":   {},
						"decimal": {AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: "float"}},
					},
				}
			},
			Expected: map[string]UserManagementAttributeMetadata{
				"username":      {Type: Text, Label: "Username"},
				"mail":          {Type: Email, Label: "Email"},
				"password":      {Type: Password, Label: "Password"},
				"groups":        {Type: Groups, Multiple: true, Label: "Groups"},
				"extra.plain":   {Type: Text},
				"extra.decimal": {Type: Text},
			},
		},
		{
			Name:           "ShouldOmitUnconfiguredAndBlockedAttributesActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes = schema.AuthenticationBackendLDAPAttributes{
					DistinguishedName: "distinguishedName",
					Username:          "uid",
					Mail:              "mail",
					MemberOf:          "memberOf",
					GroupName:         "cn",
					GroupMember:       "member",
					Extra: map[string]schema.AuthenticationBackendLDAPAttributesAttribute{
						"plain":   {},
						"decimal": {AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: "float"}},
					},
				}
			},
			Expected: map[string]UserManagementAttributeMetadata{
				"username":      {Type: Text, Label: "Username"},
				"mail":          {Type: Email, Label: "Email"},
				"password":      {Type: Password, Label: "Password"},
				"groups":        {Type: Groups, Multiple: true, Label: "Groups"},
				"extra.plain":   {Type: Text},
				"extra.decimal": {Type: Text},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			config := newUMTestConfig(tc.Implementation)

			if tc.Setup != nil {
				tc.Setup(config)
			}

			provider := NewLDAPUserProviderWithFactory(config, false, mocks.factory)

			assert.Equal(t, tc.Expected, provider.Management.GetSupportedAttributes())
		})
	}
}

func TestLDAPUserManagementGetRequiredAttributes(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Expected       []string
	}{
		{
			Name:           "ShouldReturnBaseAttributesRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expected:       []string{"username", "password", "family_name", "mail"},
		},
		{
			Name:           "ShouldReturnBaseAttributesActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expected:       []string{"username", "password", "family_name", "mail"},
		},
		{
			Name:           "ShouldAppendConfiguredAttributesRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.RequiredAttributes = []string{"given_name", "mail"}
			},
			Expected: []string{"username", "password", "family_name", "mail", "given_name", "mail"},
		},
		{
			Name:           "ShouldAppendConfiguredAttributesActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.RequiredAttributes = []string{"given_name", "mail"}
			},
			Expected: []string{"username", "password", "family_name", "mail", "given_name", "mail"},
		},
		{
			Name:           "ShouldReturnBaseAttributesCustom",
			Implementation: schema.LDAPImplementationCustom,
			Expected:       []string{"username", "password", "family_name", "mail"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			config := newUMTestConfig(tc.Implementation)

			if tc.Setup != nil {
				tc.Setup(config)
			}

			provider := NewLDAPUserProviderWithFactory(config, false, mocks.factory)

			assert.Equal(t, tc.Expected, provider.Management.GetRequiredAttributes())
		})
	}
}

func umNewFullUser() *UserDetailsExtended {
	locale := language.MustParse("en-GB")

	return &UserDetailsExtended{
		UserDetails:    &UserDetails{Username: "john", DisplayName: "Johnny D", Emails: []string{"john@example.com"}},
		GivenName:      "John",
		FamilyName:     "Doe",
		MiddleName:     "Q",
		Nickname:       "JD",
		Profile:        umURL("https://example.com/profile"),
		Picture:        umURL("https://example.com/picture.png"),
		Website:        umURL("https://example.com"),
		Gender:         "male",
		Birthdate:      "1970-01-01",
		ZoneInfo:       "Europe/London",
		Locale:         &locale,
		PhoneNumber:    "+1 555 0100",
		PhoneExtension: "123",
		Address: &UserDetailsAddress{
			StreetAddress: "1 Main St",
			Locality:      "Springfield",
			Region:        "IL",
			PostalCode:    "12345",
			Country:       "US",
		},
		Extra:    map[string]any{"employee_number": 42},
		Password: "password",
	}
}

func umNewUserWithGroups(groups ...string) *UserDetailsExtended {
	user := umNewUser()
	user.Groups = groups

	return user
}

const (
	umUserDN           = "cn=John Doe (IT),ou=users,dc=example,dc=com"
	umUserDNFilter     = "cn=John Doe \\28IT\\29,ou=users,dc=example,dc=com"
	umGroupsBaseDN     = "ou=groups,dc=example,dc=com"
	umUsersBaseDN      = "ou=users,dc=example,dc=com"
	umReferralAddress  = "ldap://192.168.0.1"
	umUnicodeValue     = "\"\x00p\x00a\x00s\x00s\x00w\x00o\x00r\x00d\x00\"\x00"
	umRFCGroupFilter   = "(|(objectClass=groupOfNames)(objectClass=groupOfUniqueNames)(objectClass=posixGroup))"
	umADGroupFilter    = "(objectClass=group)"
	umOIDPolicyHints   = "1.2.840.113556.1.4.2239"
	umOIDPolicyHintsV1 = "1.2.840.113556.1.4.2066"
)

type umMocks struct {
	implementation string
	factory        *MockLDAPClientFactory
	client         *MockLDAPClient
	groups         *MockLDAPClient
	referral       *MockLDAPClient
}

func newUMMocks(ctrl *gomock.Controller, implementation string) *umMocks {
	return &umMocks{
		implementation: implementation,
		factory:        NewMockLDAPClientFactory(ctrl),
		client:         NewMockLDAPClient(ctrl),
		groups:         NewMockLDAPClient(ctrl),
		referral:       NewMockLDAPClient(ctrl),
	}
}

func (m *umMocks) GetClient(client *MockLDAPClient, opts ...LDAPClientFactoryOption) *gomock.Call {
	return m.factory.EXPECT().GetClient(umClientOptions(opts...)).Return(client, nil)
}

func (m *umMocks) GetClientError(err error, opts ...LDAPClientFactoryOption) *gomock.Call {
	return m.factory.EXPECT().GetClient(umClientOptions(opts...)).Return(nil, err)
}

func (m *umMocks) ReleaseClient(client *MockLDAPClient) *gomock.Call {
	return m.factory.EXPECT().ReleaseClient(umSame(client)).Return(nil)
}

func (m *umMocks) ReleaseClientError(client *MockLDAPClient) *gomock.Call {
	return m.factory.EXPECT().ReleaseClient(umSame(client)).Return(errors.New("release failed"))
}

func (m *umMocks) UserSearch(client *MockLDAPClient) *gomock.Call {
	return umSearch(client, umUserSearch(m.implementation), umUserResult(m.implementation), nil)
}

func (m *umMocks) GroupDNSearch(client *MockLDAPClient, filterName string, result *ldap.SearchResult, err error) *gomock.Call {
	return umSearch(client, umGroupDNSearch(m.implementation, filterName), result, err)
}

func (m *umMocks) CurrentGroupsSearch(client *MockLDAPClient, result *ldap.SearchResult, err error) *gomock.Call {
	return umSearch(client, &ldap.SearchRequest{
		BaseDN:       umGroupsBaseDN,
		Scope:        ldap.ScopeWholeSubtree,
		DerefAliases: ldap.NeverDerefAliases,
		Filter:       "(member=" + umUserDNFilter + ")",
		Attributes:   []string{"cn"},
	}, result, err)
}

func (m *umMocks) MembershipSearch(client *MockLDAPClient, groupDN string, result *ldap.SearchResult, err error) *gomock.Call {
	switch m.implementation {
	case schema.LDAPImplementationActiveDirectory:
		return umSearch(client, &ldap.SearchRequest{
			BaseDN:       groupDN,
			Scope:        ldap.ScopeBaseObject,
			DerefAliases: ldap.NeverDerefAliases,
			Filter:       "(member=" + umUserDNFilter + ")",
			Attributes:   []string{"dn"},
		}, result, err)
	default:
		return umSearch(client, &ldap.SearchRequest{
			BaseDN:       groupDN,
			Scope:        ldap.ScopeBaseObject,
			DerefAliases: ldap.NeverDerefAliases,
			SizeLimit:    1,
			Filter:       umRFCGroupFilter,
			Attributes:   []string{"cn", "member", "uniqueMember", "gidNumber"},
		}, result, err)
	}
}

func (m *umMocks) MembershipResult(groupDN string, members ...string) *ldap.SearchResult {
	switch m.implementation {
	case schema.LDAPImplementationActiveDirectory:
		return &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(groupDN, nil)}}
	default:
		return &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(groupDN, map[string][]string{"member": members})}}
	}
}

func (m *umMocks) NonMembershipResult(groupDN string) *ldap.SearchResult {
	switch m.implementation {
	case schema.LDAPImplementationActiveDirectory:
		return &ldap.SearchResult{}
	default:
		return &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(groupDN, map[string][]string{"member": {"cn=Jane Doe,ou=users,dc=example,dc=com"}})}}
	}
}

func (m *umMocks) ListGroupsSearch(result *ldap.SearchResult, err error) *gomock.Call {
	return umSearch(m.client, m.ListGroupsRequest(), result, err)
}

func (m *umMocks) ListGroupsRequest() *ldap.SearchRequest {
	filter := umRFCGroupFilter

	if m.implementation == schema.LDAPImplementationActiveDirectory {
		filter = umADGroupFilter
	}

	return &ldap.SearchRequest{
		BaseDN:       umGroupsBaseDN,
		Scope:        ldap.ScopeSingleLevel,
		DerefAliases: ldap.NeverDerefAliases,
		Filter:       filter,
		Attributes:   []string{"cn"},
	}
}

func umWithReferrals(result *ldap.SearchResult) *ldap.SearchResult {
	result.Referrals = []string{umReferralAddress}

	return result
}

func (m *umMocks) AddGroupRequest(dn, name string) *ldap.AddRequest {
	switch m.implementation {
	case schema.LDAPImplementationActiveDirectory:
		return &ldap.AddRequest{DN: dn, Attributes: []ldap.Attribute{
			{Type: "objectClass", Vals: []string{"top", "group"}},
			{Type: "cn", Vals: []string{name}},
			{Type: "sAMAccountName", Vals: []string{name}},
		}}
	default:
		return &ldap.AddRequest{DN: dn, Attributes: []ldap.Attribute{
			{Type: "objectClass", Vals: []string{"groupOfNames"}},
			{Type: "cn", Vals: []string{name}},
			{Type: "member", Vals: []string{"cn=placeholder,dc=example,dc=com"}},
		}}
	}
}

func umMemberChange(operation uint) []ldap.Change {
	return []ldap.Change{{Operation: operation, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umUserDN}}}}
}

func umExpectModify(changes []ldap.Change, err error) func(m *umMocks) {
	return func(m *umMocks) {
		gomock.InOrder(
			m.GetClient(m.client),
			m.UserSearch(m.client),
			umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: changes}, err),
			m.ReleaseClient(m.client),
		)
	}
}

func umExpectNoModify(m *umMocks) {
	gomock.InOrder(
		m.GetClient(m.client),
		m.UserSearch(m.client),
		m.ReleaseClient(m.client),
	)
}

func umReplace(attr string, vals ...string) ldap.Change {
	return ldap.Change{Operation: ldap.ReplaceAttribute, Modification: ldap.PartialAttribute{Type: attr, Vals: vals}}
}

func umDeleteEmpty(attr string) ldap.Change {
	return ldap.Change{Operation: ldap.DeleteAttribute, Modification: ldap.PartialAttribute{Type: attr, Vals: []string{}}}
}

func umSearch(client *MockLDAPClient, request *ldap.SearchRequest, result *ldap.SearchResult, err error) *gomock.Call {
	return client.EXPECT().Search(umEqual(request)).Return(result, err)
}

func umModify(client *MockLDAPClient, request *ldap.ModifyRequest, err error) *gomock.Call {
	return client.EXPECT().Modify(umEqual(request)).Return(err)
}

func umModifyWithResult(client *MockLDAPClient, request *ldap.ModifyRequest, err error) *gomock.Call {
	return client.EXPECT().ModifyWithResult(umEqual(request)).Return(nil, err)
}

func umAdd(client *MockLDAPClient, request *ldap.AddRequest, err error) *gomock.Call {
	return client.EXPECT().Add(umEqual(request)).Return(err)
}

func umDel(client *MockLDAPClient, request *ldap.DelRequest, err error) *gomock.Call {
	return client.EXPECT().Del(umEqual(request)).Return(err)
}

func umUserSearch(implementation string) *ldap.SearchRequest {
	switch implementation {
	case schema.LDAPImplementationActiveDirectory:
		return &ldap.SearchRequest{
			BaseDN:       umUsersBaseDN,
			Scope:        ldap.ScopeWholeSubtree,
			DerefAliases: ldap.NeverDerefAliases,
			SizeLimit:    1,
			Filter:       "(&(sAMAccountName=john)(objectCategory=person)(objectClass=user))",
			Attributes:   []string{"sAMAccountName", "mail", "displayName", "memberOf"},
		}
	default:
		return &ldap.SearchRequest{
			BaseDN:       umUsersBaseDN,
			Scope:        ldap.ScopeWholeSubtree,
			DerefAliases: ldap.NeverDerefAliases,
			SizeLimit:    1,
			Filter:       "(&(uid=john)(objectClass=inetOrgPerson))",
			Attributes:   []string{"uid", "mail", "displayName", "memberOf"},
		}
	}
}

func umUserResult(implementation string) *ldap.SearchResult {
	attribute := "uid"

	if implementation == schema.LDAPImplementationActiveDirectory {
		attribute = "sAMAccountName"
	}

	return &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(umUserDN, map[string][]string{attribute: {"john"}})}}
}

func umGroupDNSearch(implementation, filterName string) *ldap.SearchRequest {
	filter := umRFCGroupFilter

	if implementation == schema.LDAPImplementationActiveDirectory {
		filter = umADGroupFilter
	}

	return &ldap.SearchRequest{
		BaseDN:       umGroupsBaseDN,
		Scope:        ldap.ScopeWholeSubtree,
		DerefAliases: ldap.NeverDerefAliases,
		SizeLimit:    1,
		Filter:       "(&" + filter + "(cn=" + filterName + "))",
		Attributes:   []string{"dn"},
	}
}

func umEntries(dns ...string) *ldap.SearchResult {
	result := &ldap.SearchResult{}

	for _, dn := range dns {
		result.Entries = append(result.Entries, ldap.NewEntry(dn, nil))
	}

	return result
}

func umGroupNames(names ...string) *ldap.SearchResult {
	result := &ldap.SearchResult{}

	for _, name := range names {
		result.Entries = append(result.Entries, ldap.NewEntry("cn="+name+","+umGroupsBaseDN, map[string][]string{"cn": {name}}))
	}

	return result
}

func umAddUserRequest(implementation string, extra ...ldap.Attribute) *ldap.AddRequest {
	switch implementation {
	case schema.LDAPImplementationActiveDirectory:
		return &ldap.AddRequest{DN: "sAMAccountName=john,ou=users,dc=example,dc=com", Attributes: append([]ldap.Attribute{
			{Type: "objectClass", Vals: []string{"top", "person", "organizationalPerson", "user"}},
			{Type: "cn", Vals: []string{"Doe"}},
			{Type: "sAMAccountName", Vals: []string{"john"}},
			{Type: "sn", Vals: []string{"Doe"}},
			{Type: "unicodePwd", Vals: []string{umUnicodeValue}},
			{Type: "userAccountControl", Vals: []string{"512"}},
			{Type: "mail", Vals: []string{"john@example.com"}},
		}, extra...)}
	default:
		attributes := []ldap.Attribute{
			{Type: "objectClass", Vals: []string{"top", "inetOrgPerson"}},
			{Type: "cn", Vals: []string{"Doe"}},
			{Type: "sn", Vals: []string{"Doe"}},
			{Type: "userPassword", Vals: []string{"password"}},
			{Type: "mail", Vals: []string{"john@example.com"}},
		}

		attributes = append(attributes, extra...)

		return &ldap.AddRequest{DN: "uid=john,ou=users,dc=example,dc=com", Attributes: append(attributes, ldap.Attribute{Type: "displayName", Vals: []string{"Doe"}})}
	}
}

func umExpectAddUser(request *ldap.AddRequest) func(m *umMocks) {
	return func(m *umMocks) {
		if m.implementation == schema.LDAPImplementationActiveDirectory {
			m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()
		}

		gomock.InOrder(
			m.GetClient(m.client),
			umAdd(m.client, request, nil),
			m.ReleaseClient(m.client),
		)
	}
}

func umNewUser() *UserDetailsExtended {
	return &UserDetailsExtended{
		UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}},
		FamilyName:  "Doe",
		Password:    "password",
	}
}

func umNewUserWithExtra(key string, value any) *UserDetailsExtended {
	user := umNewUser()
	user.Extra = map[string]any{key: value}

	return user
}

func umURL(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}

	return u
}

func newUMTestConfig(implementation string) *schema.AuthenticationBackendLDAP {
	config := &schema.AuthenticationBackendLDAP{
		Implementation:            implementation,
		Address:                   testLDAPAddress,
		User:                      "cn=admin,dc=example,dc=com",
		Password:                  "password",
		BaseDN:                    "dc=example,dc=com",
		AdditionalUsersDN:         "ou=users",
		AdditionalGroupsDN:        "ou=groups",
		UsersFilter:               "(&({username_attribute}={input})(objectClass=inetOrgPerson))",
		GroupsFilter:              "(member={dn})",
		PermitUnauthenticatedBind: true,
		Attributes: schema.AuthenticationBackendLDAPAttributes{
			Username:       "uid",
			DisplayName:    "displayName",
			FamilyName:     "sn",
			GivenName:      "givenName",
			MiddleName:     "middleName",
			Nickname:       "nickname",
			Gender:         "gender",
			Birthdate:      "birthDate",
			Website:        "website",
			Profile:        "profile",
			Picture:        "picture",
			ZoneInfo:       "zoneinfo",
			Locale:         "preferredLanguage",
			PhoneNumber:    "telephoneNumber",
			PhoneExtension: "phoneExtension",
			StreetAddress:  "street",
			Locality:       "l",
			Region:         "st",
			PostalCode:     "postalCode",
			Country:        "c",
			Mail:           "mail",
			MemberOf:       "memberOf",
			GroupName:      "cn",
			GroupMember:    "member",
			Extra: map[string]schema.AuthenticationBackendLDAPAttributesAttribute{
				"employeeNumber": {Name: "employee_number", AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeInteger}},
				"isActive":       {AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeBoolean}},
				"memberRoles":    {Name: "roles", AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeString, MultiValued: true}},
			},
		},
		UserManagement: schema.AuthenticationBackendLDAPUserManagement{
			UserObjectClasses:  []string{"top", "inetOrgPerson"},
			GroupObjectClasses: []string{"groupOfNames"},
		},
	}

	if implementation == schema.LDAPImplementationActiveDirectory {
		config.UsersFilter = "(&({username_attribute}={input})(objectCategory=person)(objectClass=user))"
		config.Attributes.Username = "sAMAccountName"
		config.UserManagement.UserObjectClasses = []string{"top", "person", "organizationalPerson", "user"}
		config.UserManagement.GroupObjectClasses = []string{"top", "group"}
	}

	return config
}

type umEqualMatcher struct {
	expected any
}

func umEqual(expected any) gomock.Matcher {
	return &umEqualMatcher{expected: expected}
}

func (m *umEqualMatcher) Matches(x any) bool {
	return reflect.DeepEqual(m.expected, x)
}

func (m *umEqualMatcher) String() string {
	return umFormat(m.expected)
}

func (m *umEqualMatcher) Got(got any) string {
	return umFormat(got)
}

func umFormat(value any) string {
	v := reflect.ValueOf(value)

	if v.Kind() == reflect.Pointer && !v.IsNil() {
		return fmt.Sprintf("%+v", v.Elem().Interface())
	}

	return fmt.Sprintf("%+v", value)
}

type umClientOptionsMatcher struct {
	count    int
	expected LDAPClientFactoryOptions
}

func umClientOptions(opts ...LDAPClientFactoryOption) gomock.Matcher {
	return &umClientOptionsMatcher{count: len(opts), expected: umApplyOptions(opts)}
}

func umApplyOptions(opts []LDAPClientFactoryOption) LDAPClientFactoryOptions {
	options := LDAPClientFactoryOptions{}

	for _, opt := range opts {
		opt(&options)
	}

	return options
}

func (m *umClientOptionsMatcher) Matches(x any) bool {
	opts, ok := x.([]LDAPClientFactoryOption)
	if !ok || len(opts) != m.count {
		return false
	}

	return umApplyOptions(opts) == m.expected
}

func (m *umClientOptionsMatcher) String() string {
	return fmt.Sprintf("%d options resulting in %+v", m.count, m.expected)
}

func (m *umClientOptionsMatcher) Got(got any) string {
	opts, ok := got.([]LDAPClientFactoryOption)
	if !ok {
		return fmt.Sprintf("%T", got)
	}

	return fmt.Sprintf("%d options resulting in %+v", len(opts), umApplyOptions(opts))
}

type umSameMatcher struct {
	expected any
}

func umSame(expected any) gomock.Matcher {
	return &umSameMatcher{expected: expected}
}

func (m *umSameMatcher) Matches(x any) bool {
	return x == m.expected
}

func (m *umSameMatcher) String() string {
	return fmt.Sprintf("is the client %p", m.expected)
}
