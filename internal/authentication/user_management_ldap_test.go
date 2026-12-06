// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/go-ldap/ldap/v3"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"golang.org/x/text/language"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestBuildUserDN(t *testing.T) {
	testCases := []struct {
		name      string
		format    string
		attribute string
		username  string
		expected  string
	}{
		{name: "ShouldUseUsernameAttributeWhenUnsetRFC2307bis", username: "john", expected: "uid=john,ou=users,dc=example,dc=com"},
		{name: "ShouldUseConfiguredAttributeWhenFormatUnsetActiveDirectory", attribute: "cn", username: "john", expected: "cn=john,ou=users,dc=example,dc=com"},
		{name: "ShouldEscapeUsernameWithConfiguredAttribute", attribute: "cn", username: "j,doe", expected: "cn=j\\,doe,ou=users,dc=example,dc=com"},
		{name: "ShouldUseFormatWhenSet", format: "[[.username]]", attribute: "cn", username: "john", expected: "cn=john,ou=users,dc=example,dc=com"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := newUMTestConfig(schema.LDAPImplementationRFC2307bis)
			config.UserManagement.CreatedUsersRDNFormat = tc.format
			config.UserManagement.CreatedUsersRDNAttribute = tc.attribute

			provider := &LDAPUserProvider{config: config, usersBaseDN: "ou=users,dc=example,dc=com"}

			actual, err := provider.BuildUserDN(&UserDetailsExtended{UserDetails: &UserDetails{Username: tc.username}})

			assert.NoError(t, err)
			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestBuildRDNFromTemplate(t *testing.T) {
	testCases := []struct {
		Name     string
		Format   string
		Have     func(user *UserDetailsExtended)
		Expected string
		Err      string
	}{
		{Name: "ShouldRenderUsername", Format: "[[ .username ]]", Expected: "cn=john"},
		{Name: "ShouldRenderDisplayName", Format: "[[ .display_name ]]", Expected: "cn=John Doe"},
		{Name: "ShouldRenderGivenName", Format: "[[ .given_name ]]", Expected: "cn=John"},
		{Name: "ShouldRenderFamilyName", Format: "[[ .family_name ]]", Expected: "cn=Doe"},
		{Name: "ShouldRenderMiddleName", Format: "[[ .middle_name ]]", Expected: "cn=Q"},
		{Name: "ShouldRenderNickname", Format: "[[ .nickname ]]", Expected: "cn=Johnny"},
		{Name: "ShouldRenderCommonName", Format: "[[ .common_name ]]", Expected: "cn=John Q Doe"},
		{Name: "ShouldRenderGender", Format: "[[ .gender ]]", Expected: "cn=male"},
		{Name: "ShouldRenderBirthdate", Format: "[[ .birthdate ]]", Expected: "cn=1990-01-01"},
		{Name: "ShouldRenderWebsite", Format: "[[ .website ]]", Expected: "cn=https://example.com/website"},
		{Name: "ShouldRenderProfile", Format: "[[ .profile ]]", Expected: "cn=https://example.com/profile"},
		{Name: "ShouldRenderPicture", Format: "[[ .picture ]]", Expected: "cn=https://example.com/picture"},
		{Name: "ShouldRenderZoneInfo", Format: "[[ .zoneinfo ]]", Expected: "cn=Europe/Paris"},
		{Name: "ShouldRenderLocale", Format: "[[ .locale ]]", Expected: "cn=fr-FR"},
		{Name: "ShouldRenderPhoneNumber", Format: "[[ .phone_number ]]", Expected: "cn=\\+1-555-0100"},
		{Name: "ShouldRenderPhoneExtension", Format: "[[ .phone_extension ]]", Expected: "cn=123"},
		{Name: "ShouldRenderFirstMail", Format: "[[ .mail ]]", Expected: "cn=john@example.com"},
		{Name: "ShouldRenderStreetAddress", Format: "[[ .street_address ]]", Expected: "cn=1 Main St"},
		{Name: "ShouldRenderLocality", Format: "[[ .locality ]]", Expected: "cn=Springfield"},
		{Name: "ShouldRenderRegion", Format: "[[ .region ]]", Expected: "cn=IL"},
		{Name: "ShouldRenderPostalCode", Format: "[[ .postal_code ]]", Expected: "cn=62701"},
		{Name: "ShouldRenderCountry", Format: "[[ .country ]]", Expected: "cn=US"},
		{Name: "ShouldRenderSeveralFields", Format: "[[ .given_name ]].[[ .family_name ]]", Expected: "cn=John.Doe"},
		{Name: "ShouldRenderPresentFieldInCondition", Format: "[[ if .nickname ]][[ .nickname ]][[ else ]][[ .username ]][[ end ]]", Expected: "cn=Johnny"},
		{Name: "ShouldRenderBuiltinFunction", Format: "[[ printf \"%s-%s\" .username .country ]]", Expected: "cn=john-US"},
		{
			Name:   "ShouldEscapeSpecialCharacters",
			Format: "[[ .given_name ]]",
			Have: func(user *UserDetailsExtended) {
				user.GivenName = `a,b+c"d\e<f>g;h=i`
			},
			Expected: `cn=a\,b\+c\"d\\e\<f\>g\;h=i`,
		},
		{
			Name:   "ShouldEscapeLeadingHash",
			Format: "[[ .given_name ]]",
			Have: func(user *UserDetailsExtended) {
				user.GivenName = "#john"
			},
			Expected: "cn=\\#john",
		},
		{
			Name:   "ShouldTrimLeadingAndTrailingSpaces",
			Format: " [[ .given_name ]] ",
			Have: func(user *UserDetailsExtended) {
				user.GivenName = "  john  "
			},
			Expected: "cn=john",
		},
		{
			Name:   "ShouldEscapeInnerSpaceAfterHash",
			Format: "[[ .given_name ]]",
			Have: func(user *UserDetailsExtended) {
				user.GivenName = "# john"
			},
			Expected: "cn=\\# john",
		},
		{
			Name:   "ShouldErrorOnEmptyField",
			Format: "[[ .nickname ]]",
			Have: func(user *UserDetailsExtended) {
				user.Nickname = ""
			},
			Err: "failed to execute RDN template: template: rdn:1:3: executing \"rdn\" at <.nickname>: map has no entry for key \"nickname\"",
		},
		{
			Name:   "ShouldErrorOnEmptyFieldInCondition",
			Format: "[[ if .nickname ]][[ .nickname ]][[ end ]]",
			Have: func(user *UserDetailsExtended) {
				user.Nickname = ""
			},
			Err: "failed to execute RDN template: template: rdn:1:6: executing \"rdn\" at <.nickname>: map has no entry for key \"nickname\"",
		},
		{Name: "ShouldErrorOnFullName", Format: "[[ .full_name ]]", Err: "failed to execute RDN template: template: rdn:1:3: executing \"rdn\" at <.full_name>: map has no entry for key \"full_name\""},
		{Name: "ShouldErrorOnEmails", Format: "[[ .emails ]]", Err: "failed to execute RDN template: template: rdn:1:3: executing \"rdn\" at <.emails>: map has no entry for key \"emails\""},
		{Name: "ShouldErrorOnPassword", Format: "[[ .password ]]", Err: "failed to execute RDN template: template: rdn:1:3: executing \"rdn\" at <.password>: map has no entry for key \"password\""},
		{Name: "ShouldErrorOnGroups", Format: "[[ .groups ]]", Err: "failed to execute RDN template: template: rdn:1:3: executing \"rdn\" at <.groups>: map has no entry for key \"groups\""},
		{Name: "ShouldErrorOnExtra", Format: "[[ .employee_number ]]", Err: "failed to execute RDN template: template: rdn:1:3: executing \"rdn\" at <.employee_number>: map has no entry for key \"employee_number\""},
		{Name: "ShouldErrorOnEmptyResult", Format: "   ", Err: "RDN template produced empty result"},
		{Name: "ShouldErrorOnUndefinedFunction", Format: "[[ .username | lower ]]", Err: "failed to parse RDN template: template: rdn:1: function \"lower\" not defined"},
		{Name: "ShouldErrorWithoutFormat", Format: "", Err: "no RDN format template configured"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			config := newUMTestConfig(schema.LDAPImplementationRFC2307bis)
			config.UserManagement.CreatedUsersRDNFormat = tc.Format
			config.UserManagement.CreatedUsersRDNAttribute = "cn"

			provider := &LDAPUserProvider{config: config}

			user := newUserAttributeTestUser(t)
			user.Extra = map[string]any{"employee_number": 42}

			if tc.Have != nil {
				tc.Have(user)
			}

			actual, err := provider.BuildRDNFromTemplate(user)

			if tc.Err != "" {
				assert.EqualError(t, err, tc.Err)
				assert.Equal(t, "", actual)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.Expected, actual)
			assert.NotContains(t, actual, "no value")
		})
	}
}

func TestLDAPUserManagementAddUser(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Have           *UserDetailsExtended
		Expect         func(m *umMocks)
		Assert         func(t *testing.T, have *UserDetailsExtended)
		AssertErr      func(t *testing.T, err error)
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
			Name:           "ShouldReturnErrorWhenPasswordEmptyAndExtraNamedPasswordRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.Extra = map[string]schema.AuthenticationBackendLDAPAttributesAttribute{
					"description": {Name: "password", AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeString}},
				}
			},
			Have: &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, FamilyName: "Doe", Extra: map[string]any{"password": "x"}},
			Err:  "password is required to create user 'john'",
		},
		{
			Name:           "ShouldReturnErrorWhenPasswordEmptyAndExtraNamedPasswordActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.Extra = map[string]schema.AuthenticationBackendLDAPAttributesAttribute{
					"description": {Name: "password", AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeString}},
				}
			},
			Have: &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, FamilyName: "Doe", Extra: map[string]any{"password": "x"}},
			Err:  "password is required to create user 'john'",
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
			Name:           "ShouldNotSendPasswordInAddRequestRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis)),
		},
		{
			Name:           "ShouldNotAddDisplayNameWhenAttributeNameIsEmptyRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.DisplayName = ""
			},
			Have: umNewUser(),
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "uid=john,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "inetOrgPerson"}},
				{Type: "cn", Vals: []string{"Doe"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
			}}),
		},
		{
			Name:           "ShouldSetPasswordWithModifyWhenPasswordModifyUnsupportedRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "uid=john,ou=users,dc=example,dc=com", Changes: []ldap.Change{umReplace("userPassword", "password")}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldDeleteEntryWhenPasswordFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umPasswordModify(m.client, "uid=john,ou=users,dc=example,dc=com", ldap.NewError(ldap.LDAPResultConstraintViolation, errors.New("too weak"))),
					umDel(m.client, ldap.NewDelRequest("uid=john,ou=users,dc=example,dc=com", nil), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to set password for user 'john': LDAP Result Code 19 \"Constraint Violation\": too weak",
		},
		{
			Name:           "ShouldMarkPasswordFailureAsSetPasswordErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umPasswordModify(m.client, "uid=john,ou=users,dc=example,dc=com", ldap.NewError(ldap.LDAPResultConstraintViolation, errors.New("too weak"))),
					umDel(m.client, ldap.NewDelRequest("uid=john,ou=users,dc=example,dc=com", nil), nil),
					m.ReleaseClient(m.client),
				)
			},
			AssertErr: func(t *testing.T, err error) {
				var passwordErr *SetPasswordError

				require.ErrorAs(t, err, &passwordErr)
				assert.EqualError(t, passwordErr, "failed to set password for user 'john': LDAP Result Code 19 \"Constraint Violation\": too weak")
				assert.True(t, ldap.IsErrorWithCode(passwordErr, ldap.LDAPResultConstraintViolation))
			},
			Err: "failed to set password for user 'john': LDAP Result Code 19 \"Constraint Violation\": too weak",
		},
		{
			Name:           "ShouldNotMarkAddFailureAsSetPasswordErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), ldap.NewError(ldap.LDAPResultConstraintViolation, errors.New("attribute value too long"))),
					m.ReleaseClient(m.client),
				)
			},
			AssertErr: func(t *testing.T, err error) {
				var passwordErr *SetPasswordError

				assert.False(t, errors.As(err, &passwordErr))
				assert.True(t, ldap.IsErrorWithCode(err, ldap.LDAPResultConstraintViolation))
			},
			Err: "failed to add user 'john': LDAP Result Code 19 \"Constraint Violation\": attribute value too long",
		},
		{
			Name:           "ShouldMarkPasswordFailureAsSetPasswordErrorWhenRollbackFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, ldap.NewError(ldap.LDAPResultConstraintViolation, errors.New("0000052D: password does not meet the policy"))),
					umDel(m.client, ldap.NewDelRequest(umADNewUserDN, nil), ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.client),
				)
			},
			AssertErr: func(t *testing.T, err error) {
				var passwordErr *SetPasswordError

				require.ErrorAs(t, err, &passwordErr)
				assert.EqualError(t, passwordErr, "failed to set password for user 'john': LDAP Result Code 19 \"Constraint Violation\": 0000052D: password does not meet the policy")
			},
			Err: "failed to set password for user 'john': LDAP Result Code 19 \"Constraint Violation\": 0000052D: password does not meet the policy\nfailed to remove user 'john' after password failure, the disabled entry 'cn=john,ou=users,dc=example,dc=com' was left behind: LDAP Result Code 53 \"Unwilling To Perform\": no",
		},
		{
			Name:           "ShouldReturnBothErrorsWhenRollbackFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umPasswordModify(m.client, "uid=john,ou=users,dc=example,dc=com", errors.New("too weak")),
					umDel(m.client, ldap.NewDelRequest("uid=john,ou=users,dc=example,dc=com", nil), errors.New("connection reset")),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to set password for user 'john': too weak\nfailed to remove user 'john' after password failure: connection reset",
		},
		{
			Name:           "ShouldAddDisabledWithoutPasswordActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "cn=john,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "person", "organizationalPerson", "user"}},
				{Type: "cn", Vals: []string{"john"}},
				{Type: "sAMAccountName", Vals: []string{"john"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "userAccountControl", Vals: []string{"514"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
			}}),
		},
		{
			Name:           "ShouldNotMutateInputRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", Password: "password"},
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "uid=john,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "inetOrgPerson"}},
				{Type: "cn", Vals: []string{"John Doe"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
				{Type: "givenName", Vals: []string{"John"}},
				{Type: "displayName", Vals: []string{"John Doe"}},
			}}),
			Assert: func(t *testing.T, have *UserDetailsExtended) {
				assert.Equal(t, "", have.CommonName)
				assert.Equal(t, "", have.DisplayName)
			},
		},
		{
			Name:           "ShouldNotMutateInputActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", Password: "password"},
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "cn=john,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "person", "organizationalPerson", "user"}},
				{Type: "cn", Vals: []string{"john"}},
				{Type: "sAMAccountName", Vals: []string{"john"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "userAccountControl", Vals: []string{"514"}},
				{Type: "givenName", Vals: []string{"John"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
			}}),
			Assert: func(t *testing.T, have *UserDetailsExtended) {
				assert.Equal(t, "", have.CommonName)
				assert.Equal(t, "", have.DisplayName)
			},
		},
		{
			Name:           "ShouldKeepCommonNameAndDeriveDisplayNameWithoutMutatingInputRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", CommonName: "JD", Password: "password"},
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "uid=john,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "inetOrgPerson"}},
				{Type: "cn", Vals: []string{"JD"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
				{Type: "givenName", Vals: []string{"John"}},
				{Type: "displayName", Vals: []string{"John Doe"}},
			}}),
			Assert: func(t *testing.T, have *UserDetailsExtended) {
				assert.Equal(t, "JD", have.CommonName)
				assert.Equal(t, "", have.DisplayName)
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
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "cn=john,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "person", "organizationalPerson", "user"}},
				{Type: "cn", Vals: []string{"john"}},
				{Type: "sAMAccountName", Vals: []string{"john"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "userAccountControl", Vals: []string{"514"}},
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
			Expect: umExpectAddUser(&ldap.AddRequest{DN: "cn=john,ou=users,dc=example,dc=com", Attributes: []ldap.Attribute{
				{Type: "objectClass", Vals: []string{"top", "person", "organizationalPerson", "user"}},
				{Type: "cn", Vals: []string{"john"}},
				{Type: "sAMAccountName", Vals: []string{"john"}},
				{Type: "sn", Vals: []string{"Doe"}},
				{Type: "userAccountControl", Vals: []string{"514"}},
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
				{Type: "mail", Vals: []string{"john@example.com"}},
				{Type: "givenName", Vals: []string{"John"}},
				{Type: "displayName", Vals: []string{"John Doe"}},
			}}),
		},
		{
			Name:           "ShouldBuildDNFromRDNTemplateAndOverrideCommonNameWithoutMutatingInputActiveDirectory",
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
				{Type: "userAccountControl", Vals: []string{"514"}},
				{Type: "givenName", Vals: []string{"John"}},
				{Type: "mail", Vals: []string{"john@example.com"}},
			}}),
			Assert: func(t *testing.T, have *UserDetailsExtended) {
				assert.Equal(t, "Johnny", have.CommonName)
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
			Name:           "ShouldRejectWhenRDNTemplateChangesUsername",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.CreatedUsersRDNFormat = "[[.username]]-staff"
				config.UserManagement.CreatedUsersRDNAttribute = "uid"
			},
			Have:   umNewUser(),
			Expect: umExpectAddUserRejected,
			Err:    "user details are invalid: the relative distinguished name value 'john-staff' for the username attribute 'uid' differs from the username 'john'",
		},
		{
			Name:           "ShouldRejectWhenRDNTemplateChangesUsernameCaseInsensitiveAttribute",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.CreatedUsersRDNFormat = "[[.family_name]]"
				config.UserManagement.CreatedUsersRDNAttribute = "UID"
			},
			Have:   umNewUser(),
			Expect: umExpectAddUserRejected,
			Err:    "user details are invalid: the relative distinguished name value 'Doe' for the username attribute 'uid' differs from the username 'john'",
		},
		{
			Name:           "ShouldAlwaysSendUsernameWhenItIsTheRDNAttributeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.CreatedUsersRDNFormat = "[[.username]]"
				config.UserManagement.CreatedUsersRDNAttribute = "sAMAccountName"
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				request := umAddUserRequest(m.implementation)
				request.DN = "sAMAccountName=john,ou=users,dc=example,dc=com"
				request.Attributes[1].Vals = []string{"Doe"}

				umExpectAddUser(request)(m)
			},
		},
		{
			Name:           "ShouldUseConfiguredRDNAttributeWithoutFormatRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.CreatedUsersRDNAttribute = "cn"
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				request := umAddUserRequest(m.implementation)
				request.DN = "cn=john,ou=users,dc=example,dc=com"
				request.Attributes = append([]ldap.Attribute{request.Attributes[0], {Type: "uid", Vals: []string{"john"}}}, request.Attributes[1:]...)

				umExpectAddUser(request)(m)
			},
		},
		{
			Name:           "ShouldEscapeUsernameInDefaultRDNRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "j,doe", Emails: []string{"john@example.com"}}, FamilyName: "Doe", Password: "password"},
			Expect: func(m *umMocks) {
				request := umAddUserRequest(m.implementation)
				request.DN = "uid=j\\,doe,ou=users,dc=example,dc=com"

				umExpectAddUserFor(request, "j,doe")(m)
			},
		},
		{
			Name:           "ShouldEscapeUsernameInDefaultRDNActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "j,doe", Emails: []string{"john@example.com"}}, FamilyName: "Doe", Password: "password"},
			Expect: func(m *umMocks) {
				request := umAddUserRequest(m.implementation)
				request.DN = "cn=j\\,doe,ou=users,dc=example,dc=com"
				request.Attributes[1].Vals = []string{"j,doe"}
				request.Attributes[2].Vals = []string{"j,doe"}

				umExpectAddUserFor(request, "j,doe")(m)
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
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, request, nil),
					umSetUnicodePwd(m.client, umADNewUserDN, []ldap.Control{&controlMsftServerPolicyHints{umOIDPolicyHints}}, nil),
					umEnableAccount(m.client, umADNewUserDN, nil),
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
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, request, nil),
					umSetUnicodePwd(m.client, umADNewUserDN, []ldap.Control{&controlMsftServerPolicyHints{umOIDPolicyHintsV1}}, nil),
					umEnableAccount(m.client, umADNewUserDN, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldSetPasswordWithPasswordModifyAfterAddRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umPasswordModify(m.client, "uid=john,ou=users,dc=example,dc=com", nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRejectDuplicateUsernameInOtherOURFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.UniquenessSearch(m.client, m.AddUserUniquenessTerms("john", "john@example.com"), umEntries("uid=john,ou=contractors,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'john': user already exists: the entry 'uid=john,ou=contractors,dc=example,dc=com' has the same username or email",
		},
		{
			Name:           "ShouldRejectDuplicateMailRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.UniquenessSearch(m.client, m.AddUserUniquenessTerms("john", "john@example.com"), umEntries("uid=jane,ou=users,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'john': user already exists: the entry 'uid=jane,ou=users,dc=example,dc=com' has the same username or email",
		},
		{
			Name:           "ShouldReturnErrorWhenUniquenessSearchFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.UniquenessSearch(m.client, m.AddUserUniquenessTerms("john", "john@example.com"), nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'john': failed to check whether the username or email is in use: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldFailClosedWhenUniquenessSearchReferralHasNoResultRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.UniquenessSearch(m.client, m.AddUserUniquenessTerms("john", "john@example.com"), nil, ldap.NewError(ldap.LDAPResultReferral, errors.New("referral"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'john': failed to check whether the username or email is in use: the search returned no result",
		},
		{
			Name:           "ShouldRejectDuplicateUsernameInOtherOUActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.UniquenessSearch(m.client, m.AddUserUniquenessTerms("john", "john@example.com"), umEntries("uid=john,ou=contractors,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to add user 'john': user already exists: the entry 'uid=john,ou=contractors,dc=example,dc=com' has the same username or email",
		},
		{
			Name:           "ShouldRejectDuplicateMailActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.UniquenessSearch(m.client, m.AddUserUniquenessTerms("john", "john@example.com"), umEntries("uid=jane,ou=users,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to add user 'john': user already exists: the entry 'uid=jane,ou=users,dc=example,dc=com' has the same username or email",
		},
		{
			Name:           "ShouldReturnErrorWhenUniquenessSearchFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.UniquenessSearch(m.client, m.AddUserUniquenessTerms("john", "john@example.com"), nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to add user 'john': failed to check whether the username or email is in use: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldFailClosedWhenUniquenessSearchReferralHasNoResultActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.UniquenessSearch(m.client, m.AddUserUniquenessTerms("john", "john@example.com"), nil, ldap.NewError(ldap.LDAPResultReferral, errors.New("referral"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to add user 'john': failed to check whether the username or email is in use: the search returned no result",
		},
		{
			Name:           "ShouldRejectUsernameHeldAsMailRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.UniquenessSearch(m.client, "(uid=john)(mail=john@example.com)(mail=john)(uid=john@example.com)", umEntries("uid=jane,ou=users,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'john': user already exists: the entry 'uid=jane,ou=users,dc=example,dc=com' has the same username or email",
		},
		{
			Name:           "ShouldRejectUsernameHeldAsMailActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.UniquenessSearch(m.client, "(sAMAccountName=john)(mail=john@example.com)(mail=john)(sAMAccountName=john@example.com)", umEntries("uid=jane,ou=users,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to add user 'john': user already exists: the entry 'uid=jane,ou=users,dc=example,dc=com' has the same username or email",
		},
		{
			Name:           "ShouldReturnErrorWhenAddFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), ldap.NewError(ldap.LDAPResultEntryAlreadyExists, errors.New("exists"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'john': LDAP Result Code 68 \"Entry Already Exists\": exists",
		},
		{
			Name:           "ShouldReturnErrorWhenAddFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), ldap.NewError(ldap.LDAPResultEntryAlreadyExists, errors.New("exists"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to add user 'john': LDAP Result Code 68 \"Entry Already Exists\": exists",
		},
		{
			Name:           "ShouldFollowReferralOnAddRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umAdd(m.referral, umAddUserRequest(m.implementation), nil),
					m.ReleaseClient(m.referral),
					umPasswordModify(m.client, "uid=john,ou=users,dc=example,dc=com", nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldReturnErrorWhenReferralClientFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClientError(errors.New("dial failed"), WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'john': error occurred connecting to referred LDAP server 'ldap://192.168.0.1': dial failed. Original Error: LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldReturnErrorWhenReferralAddFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umAdd(m.referral, umAddUserRequest(m.implementation), ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'john': error occurred performing add on referred LDAP server 'ldap://192.168.0.1': LDAP Result Code 53 \"Unwilling To Perform\": no. Original Error: LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldIgnoreReferralReleaseErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umAdd(m.referral, umAddUserRequest(m.implementation), nil),
					m.ReleaseClientError(m.referral),
					umPasswordModify(m.client, "uid=john,ou=users,dc=example,dc=com", nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotFollowReferralWithoutReferralPacketRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), ldap.NewError(ldap.LDAPResultReferral, errors.New("referral"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'john': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldNotFollowReferralWhenReferralsNotPermittedRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'john': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldReturnNonLDAPAddErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), errors.New("connection reset")),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'john': connection reset",
		},
		{
			Name:           "ShouldFollowReferralOnAddActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umAdd(m.referral, umAddUserRequest(m.implementation), nil),
					m.ReleaseClient(m.referral),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, nil),
					umEnableAccount(m.client, umADNewUserDN, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldReturnErrorWhenReferralClientFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClientError(errors.New("dial failed"), WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to add user 'john': error occurred connecting to referred LDAP server 'ldap://192.168.0.1': dial failed. Original Error: LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldReturnErrorWhenReferralAddFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umAdd(m.referral, umAddUserRequest(m.implementation), ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to add user 'john': error occurred performing add on referred LDAP server 'ldap://192.168.0.1': LDAP Result Code 53 \"Unwilling To Perform\": no. Original Error: LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldIgnoreReferralReleaseErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umAdd(m.referral, umAddUserRequest(m.implementation), nil),
					m.ReleaseClientError(m.referral),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, nil),
					umEnableAccount(m.client, umADNewUserDN, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotFollowReferralWithoutReferralPacketActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Have: umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), ldap.NewError(ldap.LDAPResultReferral, errors.New("referral"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to add user 'john': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldNotFollowReferralWhenReferralsNotPermittedActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to add user 'john': LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldReturnNonLDAPAddErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), errors.New("connection reset")),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to add user 'john': connection reset",
		},
		{
			Name:           "ShouldAssignGroupsInMemberOfModeWithoutCurrentGroupsSearchRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupSearchMode = schema.LDAPGroupSearchModeMemberOf
				config.GroupsFilter = "(&(|{memberof:rdn})(objectClass=groupOfNames))"
			},
			Have: umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umPasswordModify(m.client, umRFCNewUserDN, nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umRFCNewUserDN}}}}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAssignGroupsInMemberOfModeWithoutCurrentGroupsSearchActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupSearchMode = schema.LDAPGroupSearchModeMemberOf
				config.GroupsFilter = "(&(|{memberof:rdn})(objectClass=group))"
			},
			Have: umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umADNewUserDN}}}}}, nil),
					umEnableAccount(m.client, umADNewUserDN, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAssignGroupsWithCallerClientRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umPasswordModify(m.client, umRFCNewUserDN, nil),
					m.CurrentGroupsSearchForDN(m.client, umRFCNewUserDN, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umRFCNewUserDN}}}}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAssignGroupsByUsernameForMemberUIDRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup:          umMemberUIDSetup,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umPasswordModify(m.client, umRFCNewUserDN, nil),
					m.MemberUIDGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "memberUid", Vals: []string{"john"}}}}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAssignGroupsWithCallerClientActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, nil),
					m.CurrentGroupsSearchForDN(m.client, umADNewUserDN, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umADNewUserDN}}}}}, nil),
					umEnableAccount(m.client, umADNewUserDN, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldUseSingleClientRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithGroups("devs", "admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client).Times(1),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umPasswordModify(m.client, umRFCNewUserDN, nil),
					m.CurrentGroupsSearchForDN(m.client, umRFCNewUserDN, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umRFCNewUserDN}}}}}, nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umRFCNewUserDN}}}}}, nil),
					m.ReleaseClient(m.client).Times(1),
				)
			},
		},
		{
			Name:           "ShouldUseSingleClientActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithGroups("devs", "admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client).Times(1),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, nil),
					m.CurrentGroupsSearchForDN(m.client, umADNewUserDN, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umADNewUserDN}}}}}, nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umADNewUserDN}}}}}, nil),
					umEnableAccount(m.client, umADNewUserDN, nil),
					m.ReleaseClient(m.client).Times(1),
				)
			},
		},
		{
			Name:           "ShouldRollBackWhenGroupAssignmentFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithGroups("admins", "devs"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umPasswordModify(m.client, umRFCNewUserDN, nil),
					m.CurrentGroupsSearchForDN(m.client, umRFCNewUserDN, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umRFCNewUserDN}}}}}, nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umRFCNewUserDN}}}}}, ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
					m.CurrentGroupsSearchForDN(m.client, umRFCNewUserDN, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umRFCNewUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.DeleteAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umRFCNewUserDN}}}}}, nil),
					umDel(m.client, ldap.NewDelRequest(umRFCNewUserDN, nil), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to assign groups for user 'john': failed to add user 'uid=john,ou=users,dc=example,dc=com' to group 'devs': LDAP Result Code 50 \"Insufficient Access Rights\": denied",
		},
		{
			Name:           "ShouldRollBackWhenGroupDoesNotExistRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umPasswordModify(m.client, umRFCNewUserDN, nil),
					m.CurrentGroupsSearchForDN(m.client, umRFCNewUserDN, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries(), nil),
					m.CurrentGroupsSearchForDN(m.client, umRFCNewUserDN, umGroupNames(), nil),
					umDel(m.client, ldap.NewDelRequest(umRFCNewUserDN, nil), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to assign groups for user 'john': group 'admins' does not exist: group not found",
		},
		{
			Name:           "ShouldReturnBothErrorsWhenRollbackDeleteFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umPasswordModify(m.client, umRFCNewUserDN, nil),
					m.CurrentGroupsSearchForDN(m.client, umRFCNewUserDN, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries(), nil),
					m.CurrentGroupsSearchForDN(m.client, umRFCNewUserDN, umGroupNames(), nil),
					umDel(m.client, ldap.NewDelRequest(umRFCNewUserDN, nil), ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to assign groups for user 'john': group 'admins' does not exist: group not found\nfailed to remove user 'john' after group assignment failure: LDAP Result Code 53 \"Unwilling To Perform\": no",
		},
		{
			Name:           "ShouldRollbackMembershipsByUsernameForMemberUIDRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup:          umMemberUIDSetup,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umPasswordModify(m.client, umRFCNewUserDN, nil),
					m.MemberUIDGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries(), nil),
					m.MemberUIDGroupsSearch(m.client, umGroupNames(), nil),
					umDel(m.client, ldap.NewDelRequest(umRFCNewUserDN, nil), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to assign groups for user 'john': group 'admins' does not exist: group not found",
		},
		{
			Name:           "ShouldNotDeleteWhenRollbackMembershipRemovalFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umPasswordModify(m.client, umRFCNewUserDN, nil),
					m.CurrentGroupsSearchForDN(m.client, umRFCNewUserDN, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries(), nil),
					m.CurrentGroupsSearchForDN(m.client, umRFCNewUserDN, nil, errors.New("timeout")),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to assign groups for user 'john': group 'admins' does not exist: group not found\nfailed to remove group memberships of user 'john' after group assignment failure, the entry 'uid=john,ou=users,dc=example,dc=com' was left behind: unable to retrieve current groups: failed to search for user's current groups: timeout",
		},
		{
			Name:           "ShouldDeleteEntryWhenGroupDoesNotExistActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, nil),
					m.CurrentGroupsSearchForDN(m.client, umADNewUserDN, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries(), nil),
					umDel(m.client, ldap.NewDelRequest(umADNewUserDN, nil), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to assign groups for user 'john': group 'admins' does not exist: group not found",
		},
		{
			Name:           "ShouldDeleteEntryWhenCurrentGroupsSearchFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, nil),
					m.CurrentGroupsSearchForDN(m.client, umADNewUserDN, nil, errors.New("timeout")),
					umDel(m.client, ldap.NewDelRequest(umADNewUserDN, nil), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to assign groups for user 'john': unable to retrieve current groups for user 'john': failed to search for user's current groups: timeout",
		},
		{
			Name:           "ShouldSetPasswordThenGroupsThenEnableActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, nil),
					m.CurrentGroupsSearchForDN(m.client, umADNewUserDN, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umADNewUserDN}}}}}, nil),
					umEnableAccount(m.client, umADNewUserDN, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldEnableAfterPasswordWhenNoGroupsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, nil),
					umEnableAccount(m.client, umADNewUserDN, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldReturnAddErrorWithoutRollbackActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("unwilling"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to add user 'john': LDAP Result Code 53 \"Unwilling To Perform\": unwilling",
		},
		{
			Name:           "ShouldDeleteEntryWhenPasswordFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, errors.New("too weak")),
					umDel(m.client, ldap.NewDelRequest(umADNewUserDN, nil), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to set password for user 'john': too weak",
		},
		{
			Name:           "ShouldDeleteEntryWhenGroupAssignmentFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithGroups("admins", "devs"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, nil),
					m.CurrentGroupsSearchForDN(m.client, umADNewUserDN, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umADNewUserDN}}}}}, nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umADNewUserDN}}}}}, ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
					umDel(m.client, ldap.NewDelRequest(umADNewUserDN, nil), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to assign groups for user 'john': failed to add user 'cn=john,ou=users,dc=example,dc=com' to group 'devs': LDAP Result Code 50 \"Insufficient Access Rights\": denied",
		},
		{
			Name:           "ShouldDeleteEntryWhenEnableFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithGroups("admins"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, nil),
					m.CurrentGroupsSearchForDN(m.client, umADNewUserDN, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umADNewUserDN}}}}}, nil),
					umEnableAccount(m.client, umADNewUserDN, ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("unwilling"))),
					umDel(m.client, ldap.NewDelRequest(umADNewUserDN, nil), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to enable user 'john': LDAP Result Code 53 \"Unwilling To Perform\": unwilling",
		},
		{
			Name:           "ShouldReturnBothErrorsWhenRollbackFailsAfterPasswordActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, errors.New("too weak")),
					umDel(m.client, ldap.NewDelRequest(umADNewUserDN, nil), ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to set password for user 'john': too weak\nfailed to remove user 'john' after password failure, the disabled entry 'cn=john,ou=users,dc=example,dc=com' was left behind: LDAP Result Code 53 \"Unwilling To Perform\": no",
		},
		{
			Name:           "ShouldReturnBothErrorsWhenRollbackFailsAfterGroupsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithGroups("admins", "devs"),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, nil),
					m.CurrentGroupsSearchForDN(m.client, umADNewUserDN, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umADNewUserDN}}}}}, nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umADNewUserDN}}}}}, ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
					umDel(m.client, ldap.NewDelRequest(umADNewUserDN, nil), ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to assign groups for user 'john': failed to add user 'cn=john,ou=users,dc=example,dc=com' to group 'devs': LDAP Result Code 50 \"Insufficient Access Rights\": denied\nfailed to remove user 'john' after group assignment failure, the disabled entry 'cn=john,ou=users,dc=example,dc=com' was left behind: LDAP Result Code 53 \"Unwilling To Perform\": no",
		},
		{
			Name:           "ShouldReturnBothErrorsWhenRollbackFailsAfterEnableActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, nil),
					umEnableAccount(m.client, umADNewUserDN, ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("unwilling"))),
					umDel(m.client, ldap.NewDelRequest(umADNewUserDN, nil), ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to enable user 'john': LDAP Result Code 53 \"Unwilling To Perform\": unwilling\nfailed to remove user 'john' after enable failure, the disabled entry 'cn=john,ou=users,dc=example,dc=com' was left behind: LDAP Result Code 53 \"Unwilling To Perform\": no",
		},
		{
			Name:           "ShouldReturnPolicyErrorWhenPasswordRejectedActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, ldap.NewError(ldap.LDAPResultConstraintViolation, errors.New("0000052D: password does not meet the policy"))),
					umDel(m.client, ldap.NewDelRequest(umADNewUserDN, nil), ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.client),
				)
			},
			AssertErr: func(t *testing.T, err error) {
				assert.True(t, ldap.IsErrorWithCode(err, ldap.LDAPResultConstraintViolation))
				assert.Equal(t, int(ldap.LDAPResultConstraintViolation), getLDAPResultCode(err))
			},
			Err: "failed to set password for user 'john': LDAP Result Code 19 \"Constraint Violation\": 0000052D: password does not meet the policy\nfailed to remove user 'john' after password failure, the disabled entry 'cn=john,ou=users,dc=example,dc=com' was left behind: LDAP Result Code 53 \"Unwilling To Perform\": no",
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
			Name:           "ShouldEncodeLargeFloatExtraAsIntegerRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", float64(1000000)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "employeeNumber", Vals: []string{"1000000"}})),
		},
		{
			Name:           "ShouldEncodeLargeFloatExtraAsIntegerActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", float64(1000000)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory, ldap.Attribute{Type: "employeeNumber", Vals: []string{"1000000"}})),
		},
		{
			Name:           "ShouldRejectFractionalFloatExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", 1.5),
			Expect:         umExpectAddUserRejected,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'employee_number': value '1.5' is not an integer",
		},
		{
			Name:           "ShouldRejectFractionalFloatExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", 1.5),
			Expect:         umExpectAddUserRejected,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'employee_number': value '1.5' is not an integer",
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
			Name:           "ShouldRejectMixedSliceExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", []any{"a", 2, true}),
			Expect:         umExpectAddUserRejected,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'roles': invalid item at index 1: value '2' of type 'int' is not a string",
		},
		{
			Name:           "ShouldRejectMixedSliceExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", []any{"a", 2, true}),
			Expect:         umExpectAddUserRejected,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'roles': invalid item at index 1: value '2' of type 'int' is not a string",
		},
		{
			Name:           "ShouldRejectMapExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", map[string]any{"k": "v"}),
			Expect:         umExpectAddUserRejected,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'roles': the attribute is multi-valued but a single value was given",
		},
		{
			Name:           "ShouldRejectMapExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", map[string]any{"k": "v"}),
			Expect:         umExpectAddUserRejected,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'roles': the attribute is multi-valued but a single value was given",
		},
		{
			Name:           "ShouldEncodeUnsignedExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", uint(7)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "employeeNumber", Vals: []string{"7"}})),
		},
		{
			Name:           "ShouldEncodeUnsignedExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", uint(7)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory, ldap.Attribute{Type: "employeeNumber", Vals: []string{"7"}})),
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
			Name:           "ShouldRejectUnknownExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("unknown", "value"),
			Expect:         umExpectAddUserRejected,
			Err:            "user details are invalid for user 'john': extra attribute 'unknown' is not configured",
		},
		{
			Name:           "ShouldRejectUnknownExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("unknown", "value"),
			Expect:         umExpectAddUserRejected,
			Err:            "user details are invalid for user 'john': extra attribute 'unknown' is not configured",
		},
		{
			Name:           "ShouldNotMapNamedExtraByLDAPAttributeRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employeeNumber", 42),
			Expect:         umExpectAddUserRejected,
			Err:            "user details are invalid for user 'john': extra attribute 'employeeNumber' is not configured",
		},
		{
			Name:           "ShouldNotMapNamedExtraByLDAPAttributeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employeeNumber", 42),
			Expect:         umExpectAddUserRejected,
			Err:            "user details are invalid for user 'john': extra attribute 'employeeNumber' is not configured",
		},
		{
			Name:           "ShouldIgnoreReleaseErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expect: func(m *umMocks) {
				m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

				gomock.InOrder(
					m.GetClient(m.client),
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umPasswordModify(m.client, "uid=john,ou=users,dc=example,dc=com", nil),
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
					m.AddUserUniquenessSearch(m.client),
					umAdd(m.client, umAddUserRequest(m.implementation), nil),
					umSetUnicodePwd(m.client, umADNewUserDN, nil, nil),
					umEnableAccount(m.client, umADNewUserDN, nil),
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
			Name:           "ShouldSkipEmptySliceForSingleValuedExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", []any{}),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis)),
		},
		{
			Name:           "ShouldSkipEmptySliceForSingleValuedExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", []any{}),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory)),
		},
		{
			Name:           "ShouldRejectBooleanInStringSliceExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", []any{false}),
			Expect:         umExpectAddUserRejected,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'roles': invalid item at index 0: value 'false' of type 'bool' is not a string",
		},
		{
			Name:           "ShouldRejectBooleanInStringSliceExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", []any{false}),
			Expect:         umExpectAddUserRejected,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'roles': invalid item at index 0: value 'false' of type 'bool' is not a string",
		},
		{
			Name:           "ShouldEncodeInt32ExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", int32(42)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationRFC2307bis, ldap.Attribute{Type: "employeeNumber", Vals: []string{"42"}})),
		},
		{
			Name:           "ShouldRejectFractionalFloat32ExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", float32(2.5)),
			Expect:         umExpectAddUserRejected,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'employee_number': value '2.5' is not an integer",
		},
		{
			Name:           "ShouldEncodeInt32ExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", int32(42)),
			Expect:         umExpectAddUser(umAddUserRequest(schema.LDAPImplementationActiveDirectory, ldap.Attribute{Type: "employeeNumber", Vals: []string{"42"}})),
		},
		{
			Name:           "ShouldRejectFractionalFloat32ExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", float32(2.5)),
			Expect:         umExpectAddUserRejected,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'employee_number': value '2.5' is not an integer",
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

			if tc.AssertErr != nil {
				tc.AssertErr(t, err)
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
			Name:           "ShouldRejectRelativeProfileURLRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have: func() *UserDetailsExtended {
				user := umNewFullUser()
				user.Profile = &url.URL{Path: "profile"}

				return user
			}(),
			Mask: []string{AttributeGivenName, AttributeProfile},
			Err:  "user details are invalid for user 'john': error occurred parsing user details for 'john': failed to parse the 'profile' attribute with value 'profile': parse \"profile\": invalid URI for request",
		},
		{
			Name:           "ShouldRejectNonHTTPWebsiteURLRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have: func() *UserDetailsExtended {
				user := umNewFullUser()
				user.Website = &url.URL{Scheme: "ftp", Host: "example.com"}

				return user
			}(),
			Mask: []string{AttributeWebsite},
			Err:  "user details are invalid for user 'john': error occurred parsing user details for 'john': failed to parse the 'website' attribute with value 'ftp://example.com': invalid URL scheme 'ftp' for the attribute",
		},
		{
			Name:           "ShouldRejectHostlessWebsiteURLRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have: func() *UserDetailsExtended {
				user := umNewFullUser()
				user.Website = &url.URL{Scheme: "https", Opaque: "example.com"}

				return user
			}(),
			Mask: []string{AttributeWebsite},
			Err:  "user details are invalid for user 'john': error occurred parsing user details for 'john': failed to parse the 'website' attribute with value 'https:example.com': the URL must have a host",
		},
		{
			Name:           "ShouldRejectRelativeProfileURLActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have: func() *UserDetailsExtended {
				user := umNewFullUser()
				user.Profile = &url.URL{Path: "profile"}

				return user
			}(),
			Mask: []string{AttributeGivenName, AttributeProfile},
			Err:  "user details are invalid for user 'john': error occurred parsing user details for 'john': failed to parse the 'profile' attribute with value 'profile': parse \"profile\": invalid URI for request",
		},
		{
			Name:           "ShouldRejectNonHTTPWebsiteURLActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have: func() *UserDetailsExtended {
				user := umNewFullUser()
				user.Website = &url.URL{Scheme: "ftp", Host: "example.com"}

				return user
			}(),
			Mask: []string{AttributeWebsite},
			Err:  "user details are invalid for user 'john': error occurred parsing user details for 'john': failed to parse the 'website' attribute with value 'ftp://example.com': invalid URL scheme 'ftp' for the attribute",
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
			Name:           "ShouldRejectMailInUseRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeMail},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.UniquenessSearch(m.client, m.MailUniquenessTerms("john@example.com"), umEntries("uid=jane,ou=users,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to update user 'john': user already exists: the entry 'uid=jane,ou=users,dc=example,dc=com' has the same email",
		},
		{
			Name:           "ShouldAllowMailAlreadyHeldByUserRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeMail},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.UniquenessSearch(m.client, m.MailUniquenessTerms("john@example.com"), umEntries("CN=John Doe (IT),OU=users,DC=example,DC=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("mail", "john@example.com")}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRejectMailInUseActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeMail},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.UniquenessSearch(m.client, m.MailUniquenessTerms("john@example.com"), umEntries("uid=jane,ou=users,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to update user 'john': user already exists: the entry 'uid=jane,ou=users,dc=example,dc=com' has the same email",
		},
		{
			Name:           "ShouldAllowMailAlreadyHeldByUserActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeMail},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.UniquenessSearch(m.client, m.MailUniquenessTerms("john@example.com"), umEntries("CN=John Doe (IT),OU=users,DC=example,DC=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("mail", "john@example.com")}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldEscapeMailInUniquenessSearchRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"j*hn@example.com"}}},
			Mask:           []string{AttributeMail},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.UniquenessSearch(m.client, m.MailUniquenessTerms("j\\2ahn@example.com"), &ldap.SearchResult{}, nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("mail", "j*hn@example.com")}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldEscapeMailInUniquenessSearchActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"j*hn@example.com"}}},
			Mask:           []string{AttributeMail},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.UniquenessSearch(m.client, m.MailUniquenessTerms("j\\2ahn@example.com"), &ldap.SearchResult{}, nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("mail", "j*hn@example.com")}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRejectMailHeldAsUsernameRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeMail},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.UniquenessSearch(m.client, "(mail=john@example.com)(uid=john@example.com)", umEntries("uid=john@example.com,ou=users,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to update user 'john': user already exists: the entry 'uid=john@example.com,ou=users,dc=example,dc=com' has the same email",
		},
		{
			Name:           "ShouldRejectMailHeldAsUsernameActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeMail},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.UniquenessSearch(m.client, "(mail=john@example.com)(sAMAccountName=john@example.com)", umEntries("CN=jane,OU=users,DC=example,DC=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to update user 'john': user already exists: the entry 'CN=jane,OU=users,DC=example,DC=com' has the same email",
		},
		{
			Name:           "ShouldRejectMultipleEmailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"jd@example.com", "john@example.com"}}},
			Mask:           []string{AttributeMail},
			Err:            "user details are invalid for user 'john': multiple emails not supported, only one email address is allowed",
		},
		{
			Name:           "ShouldRejectMultipleEmailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"jd@example.com", "john@example.com"}}},
			Mask:           []string{AttributeMail},
			Err:            "user details are invalid for user 'john': multiple emails not supported, only one email address is allowed",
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
			Name:           "ShouldReplaceWithEmptyValuesWhenClearingRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			Mask:           []string{AttributeGivenName, AttributeFamilyName, AttributeMiddleName, AttributeNickname, AttributeGender, AttributeBirthdate, AttributeZoneInfo, AttributePhoneNumber, AttributePhoneExtension, AttributeLocale, AttributeProfile, AttributePicture, AttributeWebsite},
			Expect: umExpectModify([]ldap.Change{
				umReplaceEmpty("givenName"),
				umReplaceEmpty("sn"),
				umReplaceEmpty("middleName"),
				umReplaceEmpty("nickname"),
				umReplaceEmpty("gender"),
				umReplaceEmpty("birthDate"),
				umReplaceEmpty("zoneinfo"),
				umReplaceEmpty("telephoneNumber"),
				umReplaceEmpty("phoneExtension"),
				umReplaceEmpty("preferredLanguage"),
				umReplaceEmpty("profile"),
				umReplaceEmpty("picture"),
				umReplaceEmpty("website"),
			}, nil),
		},
		{
			Name:           "ShouldReplaceWithEmptyValuesWhenClearingActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			Mask:           []string{AttributeGivenName, AttributeFamilyName, AttributeMiddleName, AttributeNickname, AttributeGender, AttributeBirthdate, AttributeZoneInfo, AttributePhoneNumber, AttributePhoneExtension, AttributeLocale, AttributeProfile, AttributePicture, AttributeWebsite},
			Expect: umExpectModify([]ldap.Change{
				umReplaceEmpty("givenName"),
				umReplaceEmpty("sn"),
				umReplaceEmpty("middleName"),
				umReplaceEmpty("nickname"),
				umReplaceEmpty("gender"),
				umReplaceEmpty("birthDate"),
				umReplaceEmpty("zoneinfo"),
				umReplaceEmpty("telephoneNumber"),
				umReplaceEmpty("phoneExtension"),
				umReplaceEmpty("preferredLanguage"),
				umReplaceEmpty("profile"),
				umReplaceEmpty("picture"),
				umReplaceEmpty("website"),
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
			Name:           "ShouldReplaceEmptyAddressFieldsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Address: &UserDetailsAddress{Locality: "Springfield"}},
			Mask:           []string{AttributeAddress},
			Expect: umExpectModify([]ldap.Change{
				umReplaceEmpty("street"),
				umReplace("l", "Springfield"),
				umReplaceEmpty("st"),
				umReplaceEmpty("postalCode"),
				umReplaceEmpty("c"),
			}, nil),
		},
		{
			Name:           "ShouldReplaceEmptyAddressFieldsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Address: &UserDetailsAddress{Locality: "Springfield"}},
			Mask:           []string{AttributeAddress},
			Expect: umExpectModify([]ldap.Change{
				umReplaceEmpty("street"),
				umReplace("l", "Springfield"),
				umReplaceEmpty("st"),
				umReplaceEmpty("postalCode"),
				umReplaceEmpty("c"),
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
			Name:           "ShouldReplaceLargeFloatExtraAsIntegerRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", float64(1000000)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "1000000")}, nil),
		},
		{
			Name:           "ShouldReplaceLargeFloatExtraAsIntegerActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", float64(1000000)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "1000000")}, nil),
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
			Name:           "ShouldRejectSingleStringForMultiValuedExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", "admin"),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectNoModify,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'roles': the attribute is multi-valued but a single value was given",
		},
		{
			Name:           "ShouldRejectSingleStringForMultiValuedExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", "admin"),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectNoModify,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'roles': the attribute is multi-valued but a single value was given",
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
			Name:           "ShouldReplaceEmptyStringExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", ""),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umReplaceEmpty("memberRoles")}, nil),
		},
		{
			Name:           "ShouldReplaceEmptyStringExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", ""),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umReplaceEmpty("memberRoles")}, nil),
		},
		{
			Name:           "ShouldReplaceEmptyStringSliceExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", []string{}),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umReplaceEmpty("memberRoles")}, nil),
		},
		{
			Name:           "ShouldReplaceEmptyStringSliceExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", []string{}),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectModify([]ldap.Change{umReplaceEmpty("memberRoles")}, nil),
		},
		{
			Name:           "ShouldClearEmptySliceForSingleValuedExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", []string{}),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplaceEmpty("employeeNumber")}, nil),
		},
		{
			Name:           "ShouldClearEmptySliceForSingleValuedExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", []string{}),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplaceEmpty("employeeNumber")}, nil),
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
			Name:           "ShouldRejectUnknownExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("unknown", "value"),
			Mask:           []string{PrefixAttributeExtra + "unknown"},
			Expect:         umExpectNoModify,
			Err:            "user details are invalid for user 'john': extra attribute 'unknown' is not configured",
		},
		{
			Name:           "ShouldRejectUnknownExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("unknown", "value"),
			Mask:           []string{PrefixAttributeExtra + "unknown"},
			Expect:         umExpectNoModify,
			Err:            "user details are invalid for user 'john': extra attribute 'unknown' is not configured",
		},
		{
			Name:           "ShouldNotMapNamedExtraByLDAPAttributeRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employeeNumber", 42),
			Mask:           []string{PrefixAttributeExtra + "employeeNumber"},
			Expect:         umExpectNoModify,
			Err:            "user details are invalid for user 'john': extra attribute 'employeeNumber' is not configured",
		},
		{
			Name:           "ShouldNotMapNamedExtraByLDAPAttributeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employeeNumber", 42),
			Mask:           []string{PrefixAttributeExtra + "employeeNumber"},
			Expect:         umExpectNoModify,
			Err:            "user details are invalid for user 'john': extra attribute 'employeeNumber' is not configured",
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
			Name:           "ShouldVerifyGroupsBeforeModifyingAttributesRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}, GivenName: "John"},
			Mask:           []string{AttributeGroups, AttributeGivenName},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client).Times(1),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("givenName", "John")}}, nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.client).Times(1),
				)
			},
		},
		{
			Name:           "ShouldApplyGroupChangesInSortedOrderWithoutAttributeModifyRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"devs", "admins"}}},
			Mask:           []string{AttributeGroups},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client).Times(1),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("ops", "dba"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "dba", umEntries("cn=dba,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=dba,ou=groups,dc=example,dc=com", umMembers("cn=dba,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=dba,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.GroupDNSearch(m.client, "ops", umEntries("cn=ops,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=ops,ou=groups,dc=example,dc=com", umMembers("cn=ops,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=ops,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldVerifyGroupsBeforeModifyingAttributesActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}, GivenName: "John"},
			Mask:           []string{AttributeGroups, AttributeGivenName},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client).Times(1),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("givenName", "John")}}, nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.client).Times(1),
				)
			},
		},
		{
			Name:           "ShouldApplyGroupChangesInSortedOrderWithoutAttributeModifyActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"devs", "admins"}}},
			Mask:           []string{AttributeGroups},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client).Times(1),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("ops", "dba"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "dba", umEntries("cn=dba,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=dba,ou=groups,dc=example,dc=com", m.MembershipResult("cn=dba,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=dba,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.GroupDNSearch(m.client, "ops", umEntries("cn=ops,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=ops,ou=groups,dc=example,dc=com", m.MembershipResult("cn=ops,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=ops,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotModifyProfileWhenGroupDoesNotExistRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}, GivenName: "John"},
			Mask:           []string{AttributeGivenName, AttributeGroups},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries(), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to update groups for user 'john': group 'admins' does not exist: group not found",
		},
		{
			Name:           "ShouldNotUpdateGroupsWhenAttributeModifyFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}, GivenName: "John"},
			Mask:           []string{AttributeGroups, AttributeGivenName},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("givenName", "John")}}, errors.New("connection reset")),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to update user 'john': connection reset",
		},
		{
			Name:           "ShouldReportProfileUpdatedWhenGroupModifyFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}, GivenName: "John"},
			Mask:           []string{AttributeGroups, AttributeGivenName},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("givenName", "John")}}, nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to update groups for user 'john' after the profile attributes were updated: failed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'admins': LDAP Result Code 50 \"Insufficient Access Rights\": denied",
		},
		{
			Name:           "ShouldNotModifyProfileWhenGroupDoesNotExistActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}, GivenName: "John"},
			Mask:           []string{AttributeGivenName, AttributeGroups},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries(), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to update groups for user 'john': group 'admins' does not exist: group not found",
		},
		{
			Name:           "ShouldNotUpdateGroupsWhenAttributeModifyFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}, GivenName: "John"},
			Mask:           []string{AttributeGroups, AttributeGivenName},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("givenName", "John")}}, errors.New("connection reset")),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to update user 'john': connection reset",
		},
		{
			Name:           "ShouldReportProfileUpdatedWhenGroupModifyFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}, GivenName: "John"},
			Mask:           []string{AttributeGroups, AttributeGivenName},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: []ldap.Change{umReplace("givenName", "John")}}, nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to update groups for user 'john' after the profile attributes were updated: failed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'admins': LDAP Result Code 50 \"Insufficient Access Rights\": denied",
		},
		{
			Name:           "ShouldReturnNoSuchAttributeErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, ldap.NewError(ldap.LDAPResultNoSuchAttribute, errors.New("no such attribute"))),
			Err:            "unable to update user 'john': LDAP Result Code 16 \"No Such Attribute\": no such attribute",
		},
		{
			Name:           "ShouldReturnNoSuchAttributeErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, ldap.NewError(ldap.LDAPResultNoSuchAttribute, errors.New("no such attribute"))),
			Err:            "unable to update user 'john': LDAP Result Code 16 \"No Such Attribute\": no such attribute",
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
			Name:           "ShouldWrapInvalidAttributeSyntaxRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewFullUser(),
			Mask:           []string{AttributeGivenName},
			Expect:         umExpectModify([]ldap.Change{umReplace("givenName", "John")}, ldap.NewError(ldap.LDAPResultInvalidAttributeSyntax, errors.New("bad syntax"))),
			Err:            "invalid attribute syntax: LDAP Result Code 21 \"Invalid Attribute Syntax\": bad syntax",
		},
		{
			Name:           "ShouldWrapInvalidAttributeSyntaxActiveDirectory",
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
			Name:           "ShouldRejectMixedSliceExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", []any{"a", 2, true}),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectNoModify,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'roles': invalid item at index 1: value '2' of type 'int' is not a string",
		},
		{
			Name:           "ShouldRejectMixedSliceExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", []any{"a", 2, true}),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectNoModify,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'roles': invalid item at index 1: value '2' of type 'int' is not a string",
		},
		{
			Name:           "ShouldRejectMapExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("roles", map[string]any{"k": "v"}),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectNoModify,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'roles': the attribute is multi-valued but a single value was given",
		},
		{
			Name:           "ShouldRejectMapExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("roles", map[string]any{"k": "v"}),
			Mask:           []string{PrefixAttributeExtra + "roles"},
			Expect:         umExpectNoModify,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'roles': the attribute is multi-valued but a single value was given",
		},
		{
			Name:           "ShouldReplaceUnsignedExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", uint(7)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "7")}, nil),
		},
		{
			Name:           "ShouldReplaceUnsignedExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", uint(7)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "7")}, nil),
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
			Name:           "ShouldRejectFractionalFloat32ExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", float32(2.5)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectNoModify,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'employee_number': value '2.5' is not an integer",
		},
		{
			Name:           "ShouldReplaceInt64ExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", int64(9000000000)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "9000000000")}, nil),
		},
		{
			Name:           "ShouldRejectFractionalFloatExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUserWithExtra("employee_number", 1.5),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectNoModify,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'employee_number': value '1.5' is not an integer",
		},
		{
			Name:           "ShouldReplaceInt32ExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", int32(42)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "42")}, nil),
		},
		{
			Name:           "ShouldRejectFractionalFloat32ExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", float32(2.5)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectNoModify,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'employee_number': value '2.5' is not an integer",
		},
		{
			Name:           "ShouldReplaceInt64ExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", int64(9000000000)),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectModify([]ldap.Change{umReplace("employeeNumber", "9000000000")}, nil),
		},
		{
			Name:           "ShouldRejectFractionalFloatExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUserWithExtra("employee_number", 1.5),
			Mask:           []string{PrefixAttributeExtra + "employee_number"},
			Expect:         umExpectNoModify,
			Err:            "user details are invalid for user 'john': invalid value for extra attribute 'employee_number': value '1.5' is not an integer",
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
			Name:           "ShouldReturnErrorWhenDeleteFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to delete user 'john': LDAP Result Code 53 \"Unwilling To Perform\": no",
		},
		{
			Name:           "ShouldReturnErrorWhenDeleteFailsActiveDirectory",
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
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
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
			Name:           "ShouldDeleteWhenUserHasNoGroupsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRemoveMembershipsBeforeDeleteRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins", "devs"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRemoveMembershipsByUsernameForMemberUIDRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup:          umMemberUIDSetup,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.MemberUIDGroupsSearch(m.client, umGroupNames("devs"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.MemberUIDMembershipSearch(m.client, "cn=devs,ou=groups,dc=example,dc=com", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, umMemberChangeValue("memberUid", "john", ldap.DeleteAttribute), nil),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldSwapInOwnDNWhenDeletedUserWasLastMemberRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umUserDN), nil),
					umModifyWithResult(m.client, umMemberSwap("cn=admins,ou=groups,dc=example,dc=com", "cn=admins,ou=groups,dc=example,dc=com", umUserDN), nil),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldSearchMembershipsAcrossGroupsBaseIgnoringGroupsFilterRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(&(member={dn})(objectClass=groupOfNames))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("legacy"), nil),
					m.GroupDNSearch(m.client, "legacy", umEntries("cn=legacy,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=legacy,ou=groups,dc=example,dc=com", umMembers("cn=legacy,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=legacy,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAbortWhenMembershipRemovalFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins", "devs"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to remove group memberships before deletion of user 'john': failed to remove user 'cn=John Doe (IT),ou=users,dc=example,dc=com' from group 'admins': LDAP Result Code 53 \"Unwilling To Perform\": no",
		},
		{
			Name:           "ShouldAbortWhenLaterMembershipRemovalFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins", "devs"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to remove group memberships before deletion of user 'john': failed to remove user 'cn=John Doe (IT),ou=users,dc=example,dc=com' from group 'devs': LDAP Result Code 53 \"Unwilling To Perform\": no",
		},
		{
			Name:           "ShouldRemoveRemainingMembershipsOnRetryAfterPartialRemovalRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("devs"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAbortWhenCurrentGroupsSearchFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to remove group memberships before deletion of user 'john': unable to retrieve current groups: failed to search for user's current groups: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldDeleteThroughWrapperActiveDirectory",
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
			Name:           "ShouldFollowReferralOnDeleteRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umDel(m.referral, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldFollowReferralOnDeleteActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umDel(m.referral, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldReturnErrorWhenReferralClientFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClientError(errors.New("dial failed"), WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to delete user 'john': error occurred connecting to referred LDAP server 'ldap://192.168.0.1': dial failed. Original Error: LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldReturnErrorWhenReferralDeleteFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umDel(m.referral, &ldap.DelRequest{DN: umUserDN}, ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to delete user 'john': error occurred performing delete on referred LDAP server 'ldap://192.168.0.1': LDAP Result Code 53 \"Unwilling To Perform\": no. Original Error: LDAP Result Code 10 \"Referral\": referral",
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
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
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
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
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
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umDel(m.referral, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClientError(m.referral),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldReturnErrorWhenReferralClientFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClientError(errors.New("dial failed"), WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to delete user 'john': error occurred connecting to referred LDAP server 'ldap://192.168.0.1': dial failed. Original Error: LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldReturnErrorWhenReferralDeleteFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umDel(m.referral, &ldap.DelRequest{DN: umUserDN}, ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to delete user 'john': error occurred performing delete on referred LDAP server 'ldap://192.168.0.1': LDAP Result Code 53 \"Unwilling To Perform\": no. Original Error: LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldIgnoreReferralReleaseErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umDel(m.referral, &ldap.DelRequest{DN: umUserDN}, nil),
					m.ReleaseClientError(m.referral),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotFollowReferralWithoutReferralPacketActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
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
			Name:           "ShouldReturnNonLDAPDeleteErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, errors.New("connection reset")),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to delete user 'john': connection reset",
		},
		{
			Name:           "ShouldReturnNonLDAPDeleteErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umDel(m.client, &ldap.DelRequest{DN: umUserDN}, errors.New("connection reset")),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to delete user 'john': connection reset",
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
		Prepare        func(t *testing.T, management umGroupsUpdater)
		Err            string
	}{
		{
			Name:           "ShouldSwapPlaceholderOutAndBackIn",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, m.AddGroupRequest("cn=devs,ou=groups,dc=example,dc=com", "devs"), nil),
					m.ReleaseClient(m.client),
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames(), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", "cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, umMemberSwap("cn=devs,ou=groups,dc=example,dc=com", umUserDN, "cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("devs"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", umUserDN), nil),
					umModifyWithResult(m.client, umMemberSwap("cn=devs,ou=groups,dc=example,dc=com", "cn=devs,ou=groups,dc=example,dc=com", umUserDN), nil),
					m.ReleaseClient(m.client),
				)
			},
			Prepare: func(t *testing.T, management umGroupsUpdater) {
				require.NoError(t, management.AddGroup("devs"))
				require.NoError(t, management.UpdateUserGroups("john", []string{"devs"}))
			},
		},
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
			Name:           "ShouldReturnErrorWhenCurrentGroupsSearchFailsRFC2307bis",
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
			Name:           "ShouldReturnErrorWhenCurrentGroupsSearchFailsActiveDirectory",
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
			Name:           "ShouldSearchCurrentGroupsWithGroupsFilterRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(&(member={dn})(objectClass=groupOfNames))"
			},
			Username: "john",
			Have:     []string{"admins"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umSearch(m.client, &ldap.SearchRequest{
						BaseDN:       umGroupsBaseDN,
						Scope:        ldap.ScopeWholeSubtree,
						DerefAliases: ldap.NeverDerefAliases,
						Filter:       "(&(member=" + umUserDNFilter + ")(objectClass=groupOfNames))",
						Attributes:   []string{"cn"},
					}, umGroupNames("admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldChangeGroupsByUsernameForMemberUIDRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup:          umMemberUIDSetup,
			Username:       "john",
			Have:           []string{"admins"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.MemberUIDGroupsSearch(m.client, umGroupNames("devs"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.MemberUIDMembershipSearch(m.client, "cn=devs,ou=groups,dc=example,dc=com", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, umMemberChangeValue("memberUid", "john", ldap.DeleteAttribute), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: "memberUid", Vals: []string{"john"}}}}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldChangeGroupsByResolvedUsernameForMemberUIDWhenGivenEmailRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup:          umMemberUIDSetup,
			Username:       "john@example.com",
			Have:           []string{},
			Expect: func(m *umMocks) {
				request := umUserSearch(m.implementation)
				request.Filter = "(&(uid=john@example.com)(objectClass=inetOrgPerson))"

				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, request, umUserResult(m.implementation), nil),
					m.MemberUIDGroupsSearch(m.client, umGroupNames("devs"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.MemberUIDMembershipSearch(m.client, "cn=devs,ou=groups,dc=example,dc=com", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, umMemberChangeValue("memberUid", "john", ldap.DeleteAttribute), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotRemoveGroupsOutsideGroupsFilterRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(&(member={dn})(objectClass=groupOfNames))"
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
						Filter:       "(&(member=" + umUserDNFilter + ")(objectClass=groupOfNames))",
						Attributes:   []string{"cn"},
					}, umGroupNames(), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldOnlyConsiderMemberOfGroupsInMemberOfModeRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupSearchMode = schema.LDAPGroupSearchModeMemberOf
				config.GroupsFilter = "(&(|{memberof:rdn})(objectClass=groupOfNames))"
			},
			Username: "john",
			Have:     []string{"admins"},
			Expect: func(m *umMocks) {
				user := umUserResult(m.implementation)
				user.Entries[0].Attributes = append(user.Entries[0].Attributes, &ldap.EntryAttribute{Name: "memberOf", Values: []string{"CN=admins,OU=groups,DC=example,DC=com"}})

				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umUserSearch(m.implementation), user, nil),
					umSearch(m.client, &ldap.SearchRequest{
						BaseDN:       umGroupsBaseDN,
						Scope:        ldap.ScopeWholeSubtree,
						DerefAliases: ldap.NeverDerefAliases,
						Filter:       "(&(|(CN=admins))(objectClass=groupOfNames))",
						Attributes:   []string{"cn"},
					}, umGroupNames("admins", "devs"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldSearchCurrentGroupsWithGroupsFilterActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(&(member={dn})(objectClass=group))"
			},
			Username: "john",
			Have:     []string{"admins"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					umSearch(m.client, &ldap.SearchRequest{
						BaseDN:       umGroupsBaseDN,
						Scope:        ldap.ScopeWholeSubtree,
						DerefAliases: ldap.NeverDerefAliases,
						Filter:       "(&(member=" + umUserDNFilter + ")(objectClass=group))",
						Attributes:   []string{"cn"},
					}, umGroupNames("admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotRemoveGroupsOutsideGroupsFilterActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(&(member={dn})(objectClass=group))"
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
						Filter:       "(&(member=" + umUserDNFilter + ")(objectClass=group))",
						Attributes:   []string{"cn"},
					}, umGroupNames(), nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldOnlyConsiderMemberOfGroupsInMemberOfModeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupSearchMode = schema.LDAPGroupSearchModeMemberOf
				config.GroupsFilter = "(&(|{memberof:rdn})(objectClass=group))"
			},
			Username: "john",
			Have:     []string{"admins"},
			Expect: func(m *umMocks) {
				user := umUserResult(m.implementation)
				user.Entries[0].Attributes = append(user.Entries[0].Attributes, &ldap.EntryAttribute{Name: "memberOf", Values: []string{"CN=admins,OU=groups,DC=example,DC=com"}})

				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umUserSearch(m.implementation), user, nil),
					umSearch(m.client, &ldap.SearchRequest{
						BaseDN:       umGroupsBaseDN,
						Scope:        ldap.ScopeWholeSubtree,
						DerefAliases: ldap.NeverDerefAliases,
						Filter:       "(&(|(CN=admins))(objectClass=group))",
						Attributes:   []string{"cn"},
					}, umGroupNames("admins", "devs"), nil),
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
			Name:           "ShouldNotSearchCurrentGroupsWithoutMemberOfInMemberOfModeRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupSearchMode = schema.LDAPGroupSearchModeMemberOf
				config.GroupsFilter = "(&(|{memberof:rdn})(objectClass=groupOfNames))"
			},
			Username: "john",
			Have:     []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotSearchCurrentGroupsWithoutMemberOfInMemberOfModeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupSearchMode = schema.LDAPGroupSearchModeMemberOf
				config.GroupsFilter = "(&(|{memberof:rdn})(objectClass=group))"
			},
			Username: "john",
			Have:     []string{"devs"},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAddUserToGroupThroughWrapperRFC2307bis",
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
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAddUserToGroupThroughWrapperActiveDirectory",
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
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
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
					m.MemberRead(m.client, "cn=dev(s)*,ou=groups,dc=example,dc=com", umMembers("cn=dev(s)*,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=dev(s)*,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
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
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=dev(s)*,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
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
			Name:           "ShouldWrapGroupExistenceErrorRFC2307bis",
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
			Err: "failed to check group existence for group 'devs': error searching for group 'devs': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldWrapGroupExistenceErrorActiveDirectory",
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
			Err: "failed to check group existence for group 'devs': error searching for group 'devs': LDAP Result Code 1 \"Operations Error\": boom",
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
			Name:           "ShouldTreatExistingMembershipAsAddedRFC2307bis",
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
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, ldap.NewError(ldap.LDAPResultAttributeOrValueExists, errors.New("exists"))),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldTreatExistingMembershipAsAddedActiveDirectory",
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
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, ldap.NewError(ldap.LDAPResultEntryAlreadyExists, errors.New("exists"))),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRemoveUserFromGroupThroughWrapperRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRemoveUserFromGroupThroughWrapperActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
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
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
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
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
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
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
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
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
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
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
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
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.NonMembershipResult(), nil),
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
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", nil, ldap.NewError(ldap.LDAPResultNoSuchObject, errors.New("no such object"))),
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
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to check group membership for group 'cn=admins,ou=groups,dc=example,dc=com' on user 'cn=John Doe (IT),ou=users,dc=example,dc=com': error occurred searching for group 'cn=admins,ou=groups,dc=example,dc=com': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldWrapMembershipSearchErrorActiveDirectory",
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
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, ldap.NewError(ldap.LDAPResultObjectClassViolation, errors.New("must have member"))),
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
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, ldap.NewError(ldap.LDAPResultObjectClassViolation, errors.New("must have member"))),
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
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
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
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=groups,dc=example,dc=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to remove user from group 'admins': LDAP Result Code 50 \"Insufficient Access Rights\": denied\nfailed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': LDAP Result Code 50 \"Insufficient Access Rights\": denied",
		},
		{
			Name:           "ShouldRemoveMembershipWithDifferentDNCaseRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", "CN=John Doe (IT),OU=users,DC=example,DC=com", umOtherMemberDN), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRemoveMembershipWithDifferentDNCaseActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MembershipSearch(m.client, "cn=admins,ou=groups,dc=example,dc=com", umEntries("CN=admins,OU=groups,DC=example,DC=com"), nil),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldReturnErrorWhenGroupObjectEmptyRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Username:       "john",
			Have:           []string{},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.UserSearch(m.client),
					m.CurrentGroupsSearch(m.client, umGroupNames("admins"), nil),
					m.GroupDNSearch(m.client, "admins", umEntries("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to check group membership for group 'cn=admins,ou=groups,dc=example,dc=com' on user 'cn=John Doe (IT),ou=users,dc=example,dc=com': error occurred searching for group 'cn=admins,ou=groups,dc=example,dc=com': the group entry was not returned",
		},
		{
			Name:           "ShouldSearchMembershipWithConfiguredMemberAttributeRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.GroupMember = "uniqueMember"
				config.GroupsFilter = "(uniqueMember={dn})"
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
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.DeleteAttribute, Modification: ldap.PartialAttribute{Type: "uniqueMember", Vals: []string{umUserDN}}}}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldSearchMembershipWithConfiguredMemberAttributeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.GroupMember = "uniqueMember"
				config.GroupsFilter = "(uniqueMember={dn})"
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
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: ldap.DeleteAttribute, Modification: ldap.PartialAttribute{Type: "uniqueMember", Vals: []string{umUserDN}}}}}, nil),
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
			Name:           "ShouldFollowReferralOnSearchRFC2307bis",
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
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.CurrentGroupsSearch(m.referral, umGroupNames("admins"), nil),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldFollowReferralOnModifyRFC2307bis",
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
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					m.client.EXPECT().ModifyWithResult(umEqual(&ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)})).Return(&ldap.ModifyResult{Referral: umReferralAddress}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umModify(m.referral, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldReturnErrorWhenReferralModifyFailsRFC2307bis",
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
					m.MemberRead(m.client, "cn=devs,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=groups,dc=example,dc=com", umOtherMemberDN), nil),
					m.client.EXPECT().ModifyWithResult(umEqual(&ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)})).Return(&ldap.ModifyResult{Referral: umReferralAddress}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umModify(m.referral, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': error occurred performing modify on referred LDAP server 'ldap://192.168.0.1': LDAP Result Code 53 \"Unwilling To Perform\": no. Original Error: LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldFollowReferralOnSearchActiveDirectory",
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
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.CurrentGroupsSearch(m.referral, umGroupNames("admins"), nil),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldFollowReferralOnModifyActiveDirectory",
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
					m.client.EXPECT().ModifyWithResult(umEqual(&ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)})).Return(&ldap.ModifyResult{Referral: umReferralAddress}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umModify(m.referral, &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.AddAttribute)}, nil),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldFollowMembershipSearchReferralsThroughWrapperActiveDirectory",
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
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.MembershipSearch(m.referral, "cn=admins,ou=groups,dc=example,dc=com", m.MembershipResult("cn=admins,ou=groups,dc=example,dc=com"), nil),
					m.ReleaseClient(m.referral),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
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
					m.MemberRead(m.client, "cn=admins,ou=groups,dc=example,dc=com", umWithReferrals(&ldap.SearchResult{}), nil),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.MemberRead(m.referral, "cn=admins,ou=groups,dc=example,dc=com", umMembers("cn=admins,ou=groups,dc=example,dc=com", umUserDN, umOtherMemberDN), nil),
					m.ReleaseClient(m.referral),
					umModifyWithResult(m.client, &ldap.ModifyRequest{DN: "cn=admins,ou=groups,dc=example,dc=com", Changes: umMemberChange(ldap.DeleteAttribute)}, nil),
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

			management, ok := provider.Management.(umGroupsUpdater)

			if !assert.True(t, ok) {
				return
			}

			if tc.Prepare != nil {
				tc.Prepare(t, management)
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
			Name:           "ShouldSearchWholeSubtreeRFC2307bis",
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
			Name:           "ShouldSearchConfiguredGroupObjectClassesRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"top", "customGroup"}
			},
			Expect: func(m *umMocks) {
				request := m.ListGroupsRequest()
				request.Filter = umCustomGroupFilter

				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, request, umGroupNames("admins", "custom"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []string{"admins", "custom"},
		},
		{
			Name:           "ShouldSearchWholeSubtreeActiveDirectory",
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
			Name:           "ShouldMapEntryAlreadyExistsRFC2307bis",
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
			Name:           "ShouldMapEntryAlreadyExistsActiveDirectory",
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
			Name:           "ShouldWrapAddErrorRFC2307bis",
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
			Name:           "ShouldWrapAddErrorActiveDirectory",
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
			Name:           "ShouldAddOwnDNAsMemberForGroupOfNames",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, &ldap.AddRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Attributes: []ldap.Attribute{
						{Type: "objectClass", Vals: []string{"groupOfNames"}},
						{Type: "cn", Vals: []string{"devs"}},
						{Type: "member", Vals: []string{"cn=devs,ou=groups,dc=example,dc=com"}},
					}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAddOwnDNAsUniqueMemberForGroupOfUniqueNames",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"top", "groupOfUniqueNames"}
				config.Attributes.GroupMember = "uniqueMember"
			},
			Have: "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, &ldap.AddRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Attributes: []ldap.Attribute{
						{Type: "objectClass", Vals: []string{"top", "groupOfUniqueNames"}},
						{Type: "cn", Vals: []string{"devs"}},
						{Type: "uniqueMember", Vals: []string{"cn=devs,ou=groups,dc=example,dc=com"}},
					}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAddOwnDNForCustomClassWithMemberAttribute",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"top", "customGroup"}
			},
			Have: "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umGroupDNSearchFor(umCustomGroupFilter, "devs"), umEntries(), nil),
					umAdd(m.client, &ldap.AddRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Attributes: []ldap.Attribute{
						{Type: "objectClass", Vals: []string{"top", "customGroup"}},
						{Type: "cn", Vals: []string{"devs"}},
						{Type: "member", Vals: []string{"cn=devs,ou=groups,dc=example,dc=com"}},
					}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAddOwnDNToBothAttributesWhenBothClassesConfigured",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"groupOfNames", "groupOfUniqueNames"}
			},
			Have: "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, &ldap.AddRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Attributes: []ldap.Attribute{
						{Type: "objectClass", Vals: []string{"groupOfNames", "groupOfUniqueNames"}},
						{Type: "cn", Vals: []string{"devs"}},
						{Type: "member", Vals: []string{"cn=devs,ou=groups,dc=example,dc=com"}},
						{Type: "uniqueMember", Vals: []string{"cn=devs,ou=groups,dc=example,dc=com"}},
					}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldAddOwnDNToMemberWhenMemberAttributeIsMemberUid",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"top", "groupOfNames"}
				config.Attributes.GroupMember = "memberUid"
			},
			Have: "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, &ldap.AddRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Attributes: []ldap.Attribute{
						{Type: "objectClass", Vals: []string{"top", "groupOfNames"}},
						{Type: "cn", Vals: []string{"devs"}},
						{Type: "member", Vals: []string{"cn=devs,ou=groups,dc=example,dc=com"}},
					}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotAddPlaceholderForCustomClassWithMemberUid",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"top", "customGroup"}
				config.Attributes.GroupMember = "memberUid"
			},
			Have: "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umGroupDNSearchFor(umCustomGroupFilter, "devs"), umEntries(), nil),
					umAdd(m.client, &ldap.AddRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Attributes: []ldap.Attribute{
						{Type: "objectClass", Vals: []string{"top", "customGroup"}},
						{Type: "cn", Vals: []string{"devs"}},
					}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldRefuseCreationForPosixGroup",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"groupOfNames", "posixGroup"}
				config.Attributes.GroupMember = "memberUid"
			},
			Have: "devs",
			Err:  "error creating group 'devs': the group object classes include 'posixGroup' which requires a gidNumber that can't be provided",
		},
		{
			Name:           "ShouldRefuseCreationForPosixGroupCaseInsensitive",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"POSIXGROUP"}
			},
			Have: "devs",
			Err:  "error creating group 'devs': the group object classes include 'posixGroup' which requires a gidNumber that can't be provided",
		},
		{
			Name:           "ShouldNotRefuseCreationForPosixGroupActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"top", "group", "posixGroup"}
			},
			Have: "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, &ldap.AddRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Attributes: []ldap.Attribute{
						{Type: "objectClass", Vals: []string{"top", "group", "posixGroup"}},
						{Type: "cn", Vals: []string{"devs"}},
						{Type: "sAMAccountName", Vals: []string{"devs"}},
					}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldNotAddPlaceholderActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"top", "group", "groupOfNames"}
			},
			Have: "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupDNSearch(m.client, "devs", umEntries(), nil),
					umAdd(m.client, &ldap.AddRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Attributes: []ldap.Attribute{
						{Type: "objectClass", Vals: []string{"top", "group", "groupOfNames"}},
						{Type: "cn", Vals: []string{"devs"}},
						{Type: "sAMAccountName", Vals: []string{"devs"}},
					}}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldWriteUsernameAttributeWithoutMemberActiveDirectory",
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
			Name:           "ShouldWriteSAMAccountNameForGroupActiveDirectory",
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
						{Type: "sAMAccountName", Vals: []string{"devs"}},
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
			Name:           "ShouldFollowReferralOnAddRFC2307bis",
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
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umAdd(m.referral, m.AddGroupRequest("cn=devs,ou=groups,dc=example,dc=com", "devs"), nil),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldFollowReferralOnAddActiveDirectory",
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
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umAdd(m.referral, m.AddGroupRequest("cn=devs,ou=groups,dc=example,dc=com", "devs"), nil),
					m.ReleaseClient(m.referral),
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
			Err: "unable to get LDAP client for group deletion: pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenGetClientFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "devs",
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "unable to get LDAP client for group deletion: pool exhausted",
		},
		{
			Name:           "ShouldReturnGroupNotFoundUnwrappedRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", umGroupEntries("devs"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "group not found",
		},
		{
			Name:           "ShouldReturnGroupNotFoundUnwrappedActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", umGroupEntries("devs"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "group not found",
		},
		{
			Name:           "ShouldReturnErrorWhenSearchFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to check if group 'devs' exists: error searching for group 'devs': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnErrorWhenSearchFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to check if group 'devs' exists: error searching for group 'devs': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnNotFoundWhenStoredNameDiffersByWhitespace",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "Authelia  Admins",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "Authelia  Admins", umGroupEntries("Authelia Admins", "cn=Authelia Admins,ou=groups,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "group not found",
		},
		{
			Name:           "ShouldReturnNotFoundWhenStoredNameDiffersByCase",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "authelia admins",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "authelia admins", umGroupEntries("Authelia Admins", "cn=Authelia Admins,ou=groups,dc=example,dc=com"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "group not found",
		},
		{
			Name:           "ShouldReturnNotFoundWhenGroupNameIsMultiValued",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry("cn=devs,ou=groups,dc=example,dc=com", map[string][]string{"cn": {"devs", "developers"}})}}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "group not found",
		},
		{
			Name:           "ShouldDeleteFoundDNThroughWrapperRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", umGroupEntries("devs", "cn=devs,ou=created,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=created,ou=groups,dc=example,dc=com"}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldDeleteGroupWithConfiguredGroupObjectClassesRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"top", "customGroup"}
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					umSearch(m.client, umGroupSearchFor(umCustomGroupFilter, "devs"), umGroupEntries("devs", "cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldDeleteFoundDNThroughWrapperActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", umGroupEntries("devs", "cn=devs,ou=created,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=created,ou=groups,dc=example,dc=com"}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldWrapDeleteErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", umGroupEntries("devs", "cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, ldap.NewError(ldap.LDAPResultNotAllowedOnNonLeaf, errors.New("non leaf"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to delete group 'devs': LDAP Result Code 66 \"Not Allowed On Non Leaf\": non leaf",
		},
		{
			Name:           "ShouldWrapDeleteErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "devs",
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", umGroupEntries("devs", "cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, ldap.NewError(ldap.LDAPResultNotAllowedOnNonLeaf, errors.New("non leaf"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to delete group 'devs': LDAP Result Code 66 \"Not Allowed On Non Leaf\": non leaf",
		},
		{
			Name:           "ShouldFollowReferralOnDeleteRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", umGroupEntries("devs", "cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umDel(m.referral, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, nil),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldFollowReferralOnDeleteActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "devs",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", umGroupEntries("devs", "cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					umDel(m.referral, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, nil),
					m.ReleaseClient(m.referral),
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
					m.GroupSearch(m.client, "devs", umGroupEntries("devs", "cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, nil),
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
					m.GroupSearch(m.client, "devs", umGroupEntries("devs", "cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, nil),
					m.ReleaseClientError(m.client),
				)
			},
		},
		{
			Name:           "ShouldFollowGroupDNSearchReferralsThroughWrapperRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           "devs",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", umWithReferrals(umGroupEntries("devs")), nil),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.GroupSearch(m.referral, "devs", umGroupEntries("devs", "cn=devs,ou=referred,dc=example,dc=com"), nil),
					m.ReleaseClient(m.referral),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=referred,dc=example,dc=com"}, nil),
					m.ReleaseClient(m.client),
				)
			},
		},
		{
			Name:           "ShouldFollowGroupDNSearchReferralsThroughWrapperActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           "devs",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", umWithReferrals(umGroupEntries("devs")), nil),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.GroupSearch(m.referral, "devs", umGroupEntries("devs", "cn=devs,ou=referred,dc=example,dc=com"), nil),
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

			err := provider.Management.DeleteGroup(tc.Have)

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
			Name:           "ShouldRejectNonHTTPProfileURLRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have: func() *UserDetailsExtended {
				user := umNewUser()
				user.Profile = &url.URL{Scheme: "ftp", Host: "example.com", Path: "/profile"}

				return user
			}(),
			Err: "error occurred parsing user details for 'john': failed to parse the 'profile' attribute with value 'ftp://example.com/profile': invalid URL scheme 'ftp' for the attribute",
		},
		{
			Name:           "ShouldRejectRelativePictureURLRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have: func() *UserDetailsExtended {
				user := umNewUser()
				user.Picture = &url.URL{Path: "/picture.png"}

				return user
			}(),
			Err: "error occurred parsing user details for 'john': failed to parse the 'picture' attribute with value '/picture.png': invalid URL scheme '' for the attribute",
		},
		{
			Name:           "ShouldAcceptHTTPSWebsiteURLRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have: func() *UserDetailsExtended {
				user := umNewUser()
				user.Website = &url.URL{Scheme: "https", Host: "example.com"}

				return user
			}(),
		},
		{
			Name:           "ShouldRejectNonHTTPProfileURLActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have: func() *UserDetailsExtended {
				user := umNewUser()
				user.Profile = &url.URL{Scheme: "ftp", Host: "example.com", Path: "/profile"}

				return user
			}(),
			Err: "error occurred parsing user details for 'john': failed to parse the 'profile' attribute with value 'ftp://example.com/profile': invalid URL scheme 'ftp' for the attribute",
		},
		{
			Name:           "ShouldRejectRelativePictureURLActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have: func() *UserDetailsExtended {
				user := umNewUser()
				user.Picture = &url.URL{Path: "/picture.png"}

				return user
			}(),
			Err: "error occurred parsing user details for 'john': failed to parse the 'picture' attribute with value '/picture.png': invalid URL scheme '' for the attribute",
		},
		{
			Name:           "ShouldAcceptHTTPSWebsiteURLActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have: func() *UserDetailsExtended {
				user := umNewUser()
				user.Website = &url.URL{Scheme: "https", Host: "example.com"}

				return user
			}(),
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
			Name:           "ShouldNotMutateInputRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           umNewUser(),
			Expected:       &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, FamilyName: "Doe", Password: "password"},
		},
		{
			Name:           "ShouldNotMutateInputActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           umNewUser(),
			Expected:       &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, FamilyName: "Doe", Password: "password"},
		},
		{
			Name:           "ShouldNotMutateInputWithGivenNameRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", Password: "password"},
			Expected:       &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", Password: "password"},
		},
		{
			Name:           "ShouldNotMutateInputWithGivenNameActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", Password: "password"},
			Expected:       &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}, GivenName: "John", FamilyName: "Doe", Password: "password"},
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
			Name:           "ShouldNotMutateInputWhenRejectingEmailRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"not-an-email"}}, FamilyName: "Doe", Password: "password"},
			Expected:       &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"not-an-email"}}, FamilyName: "Doe", Password: "password"},
			Err:            "invalid email address: not-an-email",
		},
		{
			Name:           "ShouldNotMutateInputWhenRejectingEmailActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"not-an-email"}}, FamilyName: "Doe", Password: "password"},
			Expected:       &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"not-an-email"}}, FamilyName: "Doe", Password: "password"},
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

func TestLDAPUserManagementDeriveUserNames(t *testing.T) {
	testCases := []struct {
		Name                string
		Implementation      string
		Have                *UserDetailsExtended
		ExpectedCommonName  string
		ExpectedDisplayName string
	}{
		{
			Name:                "ShouldDeriveFromGivenAndFamilyNameRFC2307bis",
			Implementation:      schema.LDAPImplementationRFC2307bis,
			Have:                &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, GivenName: "John", FamilyName: "Doe"},
			ExpectedCommonName:  "John Doe",
			ExpectedDisplayName: "John Doe",
		},
		{
			Name:               "ShouldDeriveOnlyCommonNameFromGivenAndFamilyNameActiveDirectory",
			Implementation:     schema.LDAPImplementationActiveDirectory,
			Have:               &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, GivenName: "John", FamilyName: "Doe"},
			ExpectedCommonName: "John Doe",
		},
		{
			Name:                "ShouldDeriveFromFamilyNameRFC2307bis",
			Implementation:      schema.LDAPImplementationRFC2307bis,
			Have:                &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, FamilyName: "Doe"},
			ExpectedCommonName:  "Doe",
			ExpectedDisplayName: "Doe",
		},
		{
			Name:               "ShouldDeriveOnlyCommonNameFromFamilyNameActiveDirectory",
			Implementation:     schema.LDAPImplementationActiveDirectory,
			Have:               &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, FamilyName: "Doe"},
			ExpectedCommonName: "Doe",
		},
		{
			Name:                "ShouldDeriveFromGivenNameRFC2307bis",
			Implementation:      schema.LDAPImplementationRFC2307bis,
			Have:                &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, GivenName: "John"},
			ExpectedCommonName:  "John ",
			ExpectedDisplayName: "John",
		},
		{
			Name:           "ShouldDeriveNothingWithoutNamesRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
		},
		{
			Name:                "ShouldKeepGivenNamesRFC2307bis",
			Implementation:      schema.LDAPImplementationRFC2307bis,
			Have:                &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", DisplayName: "Johnny D"}, GivenName: "John", FamilyName: "Doe", CommonName: "JD"},
			ExpectedCommonName:  "JD",
			ExpectedDisplayName: "Johnny D",
		},
		{
			Name:                "ShouldKeepGivenNamesActiveDirectory",
			Implementation:      schema.LDAPImplementationActiveDirectory,
			Have:                &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", DisplayName: "Johnny D"}, GivenName: "John", FamilyName: "Doe", CommonName: "JD"},
			ExpectedCommonName:  "JD",
			ExpectedDisplayName: "Johnny D",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			provider := NewLDAPUserProviderWithFactory(newUMTestConfig(tc.Implementation), false, newUMMocks(ctrl, tc.Implementation).factory)

			management, ok := provider.Management.(interface {
				deriveUserNames(userData *UserDetailsExtended) *UserDetailsExtended
			})
			require.True(t, ok)

			original := *tc.Have
			originalDetails := *tc.Have.UserDetails

			derived := management.deriveUserNames(tc.Have)

			assert.Equal(t, tc.ExpectedCommonName, derived.CommonName)
			assert.Equal(t, tc.ExpectedDisplayName, derived.DisplayName)
			assert.Equal(t, tc.Have.Username, derived.Username)
			assert.Equal(t, tc.Have.GivenName, derived.GivenName)
			assert.Equal(t, tc.Have.FamilyName, derived.FamilyName)

			assert.NotSame(t, tc.Have, derived)
			assert.NotSame(t, tc.Have.UserDetails, derived.UserDetails)
			assert.Equal(t, original.CommonName, tc.Have.CommonName)
			assert.Equal(t, originalDetails, *tc.Have.UserDetails)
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
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"bad"}}},
			Mask:           []string{AttributeMail},
			Err:            "invalid email address: bad",
		},
		{
			Name:           "ShouldRejectInvalidEmailActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"bad"}}},
			Mask:           []string{AttributeMail},
			Err:            "invalid email address: bad",
		},
		{
			Name:           "ShouldRejectMultipleEmailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"john@example.com", "jd@example.com"}}},
			Mask:           []string{AttributeMail},
			Err:            "multiple emails not supported, only one email address is allowed",
		},
		{
			Name:           "ShouldRejectMultipleEmailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have:           &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"john@example.com", "jd@example.com"}}},
			Mask:           []string{AttributeMail},
			Err:            "multiple emails not supported, only one email address is allowed",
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
				"website":               {Type: URL, Label: "Website"},
				"profile":               {Type: URL, Label: "Profile"},
				"picture":               {Type: URL, Label: "Picture"},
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
				"website":               {Type: URL, Label: "Website"},
				"profile":               {Type: URL, Label: "Profile"},
				"picture":               {Type: URL, Label: "Picture"},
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

func TestLDAPUserProviderListUsers(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Expect         func(m *umMocks)
		Expected       []UserDetailsExtended
		Err            string
	}{
		{
			Name:           "ShouldReturnErrorWhenClientFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "failed to connect to LDAP server: pool exhausted",
		},
		{
			Name:           "ShouldReturnErrorWhenSearchFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.client.EXPECT().SearchWithPaging(gomock.Any(), uint32(500)).Return(nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to search for users: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldApplyUsersFilterRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UsersFilter = "(&(|({username_attribute}={input})({mail_attribute}={input}))(objectClass=person)(krbPasswordExpiration>={date-time:generalized})(shadowExpire>={date-time:unix})(accountExpires>={date-time:microsoft-nt}))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(|(uid=*)(mail=*))(objectClass=person)(krbPasswordExpiration>=20221205142839.0Z)(shadowExpire>=1670250519)(accountExpires>=133147241190000000))", &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []UserDetailsExtended{},
		},
		{
			Name:           "ShouldApplyUsersFilterActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UsersFilter = "(&(|({username_attribute}={input})({mail_attribute}={input}))(sAMAccountType=805306368)(!(userAccountControl:1.2.840.113556.1.4.803:=2))(!(pwdLastSet=0))(|(!(accountExpires=*))(accountExpires=0)(accountExpires>={date-time:microsoft-nt})))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(|(sAMAccountName=*)(mail=*))(sAMAccountType=805306368)(!(userAccountControl:1.2.840.113556.1.4.803:=2))(!(pwdLastSet=0))(|(!(accountExpires=*))(accountExpires=0)(accountExpires>=133147241190000000)))", &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []UserDetailsExtended{},
		},
		{
			Name:           "ShouldPageRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected(nil, nil),
		},
		{
			Name:           "ShouldPageActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(sAMAccountName=*)(objectCategory=person)(objectClass=user))", m.ListUsersResult(), nil),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected(nil, nil),
		},
		{
			Name:           "ShouldIgnoreReleaseErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", &ldap.SearchResult{}, nil),
					m.ReleaseClientError(m.client),
				)
			},
			Expected: []UserDetailsExtended{},
		},
		{
			Name:           "ShouldMapGroupsFromSingleSearchRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, umListGroupsResult(map[string]map[string][]string{
						"admins": {"member": {"CN=JOHN DOE (IT),OU=USERS,DC=EXAMPLE,DC=COM", umListUserJaneDN}},
						"dev":    {"member": {umUserDN}},
						"":       {"member": {umUserDN, umListUserJaneDN}},
						"empty":  nil,
					}, "admins", "dev", "", "empty"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"admins", "dev"}, []string{"admins"}),
		},
		{
			Name:           "ShouldNotListOwnDNAsMemberRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, umListGroupsResult(map[string]map[string][]string{
						"admins": {"member": {"cn=admins," + umGroupsBaseDN, umUserDN}},
						"dev":    {"member": {"CN=DEV,OU=GROUPS,DC=EXAMPLE,DC=COM"}},
					}, "admins", "dev"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"admins"}, nil),
		},
		{
			Name:           "ShouldMapGroupsFromSingleSearchActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(sAMAccountName=*)(objectCategory=person)(objectClass=user))", m.ListUsersResult(), nil),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, umListGroupsResult(map[string]map[string][]string{
						"admins": {"member": {umListUserJaneDN}},
						"dev":    {"member": {umUserDN, umListUserJaneDN}},
					}, "admins", "dev"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"dev"}, []string{"admins", "dev"}),
		},
		{
			Name:           "ShouldMapGroupsByUsernameRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(&(memberUid={username})(objectClass=posixGroup))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umListGroupsSearch(m.client, "(&(memberUid=*)(objectClass=posixGroup))", []string{"cn", "memberUid"}, umListGroupsResult(map[string]map[string][]string{
						"ops": {"memberUid": {"JOHN"}},
						"qa":  {"memberUid": {"jane", "nobody"}},
					}, "ops", "qa"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"ops"}, []string{"qa"}),
		},
		{
			Name:           "ShouldMapGroupsByInputAndDistinguishedNameOnceRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(|(member={dn})(uniqueMember={dn})(memberUid={input})(member={dn}))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umListGroupsSearch(m.client, "(|(member=*)(uniqueMember=*)(memberUid=*)(member=*))", []string{"cn", "member", "uniqueMember", "memberUid"}, umListGroupsResult(map[string]map[string][]string{
						"admins": {"member": {umUserDN}, "uniqueMember": {umUserDN}, "memberUid": {"john"}},
						"dev":    {"uniqueMember": {umListUserJaneDN}},
						"ops":    {"memberUid": {"jane"}},
					}, "admins", "dev", "ops"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"admins"}, []string{"dev", "ops"}),
		},
		{
			Name:           "ShouldSearchGroupsPerUserForExtensibleMatchActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(&(member:1.2.840.113556.1.4.1941:={dn})(objectClass=group))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(sAMAccountName=*)(objectCategory=person)(objectClass=user))", m.ListUsersResult(), nil),
					umPerUserGroupsSearch(m.client, "(&(member:1.2.840.113556.1.4.1941:="+umUserDNFilter+")(objectClass=group))", umGroupNames("admins", "dev"), nil),
					umPerUserGroupsSearch(m.client, "(&(member:1.2.840.113556.1.4.1941:="+umListUserJaneDN+")(objectClass=group))", umGroupNames("dev"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"admins", "dev"}, []string{"dev"}),
		},
		{
			Name:           "ShouldSearchGroupsPerUserForNegatedPlaceholderRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(&(objectClass=groupOfNames)(!(member={dn})))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umPerUserGroupsSearch(m.client, "(&(objectClass=groupOfNames)(!(member="+umUserDNFilter+")))", umGroupNames("ops"), nil),
					umPerUserGroupsSearch(m.client, "(&(objectClass=groupOfNames)(!(member="+umListUserJaneDN+")))", umGroupNames("ops", "qa"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"ops"}, []string{"ops", "qa"}),
		},
		{
			Name:           "ShouldSearchGroupsPerUserForConjunctionOfPlaceholdersRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(&(member={dn})(memberUid={username}))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umPerUserGroupsSearch(m.client, "(&(member="+umUserDNFilter+")(memberUid=john))", umGroupNames("admins"), nil),
					umPerUserGroupsSearch(m.client, "(&(member="+umListUserJaneDN+")(memberUid=jane))", &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"admins"}, nil),
		},
		{
			Name:           "ShouldSearchGroupsPerUserForPlaceholderInsideValueRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(|(member={dn})(description=owner {username}))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umPerUserGroupsSearch(m.client, "(|(member="+umUserDNFilter+")(description=owner john))", umGroupNames("admins"), nil),
					umPerUserGroupsSearch(m.client, "(|(member="+umListUserJaneDN+")(description=owner jane))", umGroupNames("dev"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"admins"}, []string{"dev"}),
		},
		{
			Name:           "ShouldSearchGroupsPerUserForMemberOfRelativeDistinguishedNameActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(&(|{memberof:rdn})(objectClass=group))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(sAMAccountName=*)(objectCategory=person)(objectClass=user))", m.ListUsersResult(), nil),
					umPerUserGroupsSearch(m.client, "(&(|())(objectClass=group))", &ldap.SearchResult{}, nil),
					umPerUserGroupsSearch(m.client, "(&(|(CN=DEV))(objectClass=group))", umGroupNames("dev"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected(nil, []string{"dev"}),
		},
		{
			Name:           "ShouldSearchGroupsPerUserForMemberOfModeWithDistinguishedNamePlaceholderActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupSearchMode = "memberof"
				config.GroupsFilter = "(&(|{memberof:rdn})(member={dn}))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(sAMAccountName=*)(objectCategory=person)(objectClass=user))", m.ListUsersResult(), nil),
					umPerUserGroupsSearch(m.client, "(&(|())(member="+umUserDNFilter+"))", &ldap.SearchResult{}, nil),
					umPerUserGroupsSearch(m.client, "(&(|(CN=DEV))(member="+umListUserJaneDN+"))", umGroupNames("dev"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected(nil, []string{"dev"}),
		},
		{
			Name:           "ShouldSearchGroupsPerUserForInvalidGroupsFilterRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(member={dn}"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umPerUserGroupsSearch(m.client, "(member="+umUserDNFilter, umGroupNames("admins"), nil),
					umPerUserGroupsSearch(m.client, "(member="+umListUserJaneDN, &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"admins"}, nil),
		},
		{
			Name:           "ShouldSearchGroupsPerUserForDisjunctionWithPlaceholderFreeTermRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(|(member={dn})(cn=everyone))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umPerUserGroupsSearch(m.client, "(|(member="+umUserDNFilter+")(cn=everyone))", umGroupNames("admins", "everyone"), nil),
					umPerUserGroupsSearch(m.client, "(|(member="+umListUserJaneDN+")(cn=everyone))", umGroupNames("everyone"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"admins", "everyone"}, []string{"everyone"}),
		},
		{
			Name:           "ShouldSearchGroupsPerUserForDisjunctionWithNegationRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(|(member={dn})(!(cn=x)))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umPerUserGroupsSearch(m.client, "(|(member="+umUserDNFilter+")(!(cn=x)))", umGroupNames("admins", "dev"), nil),
					umPerUserGroupsSearch(m.client, "(|(member="+umListUserJaneDN+")(!(cn=x)))", umGroupNames("dev"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"admins", "dev"}, []string{"dev"}),
		},
		{
			Name:           "ShouldSearchGroupsPerUserForDisjunctionOfConjunctionsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(|(&(member={dn})(objectClass=groupOfNames))(&(memberUid={username})(objectClass=posixGroup)))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umPerUserGroupsSearch(m.client, "(|(&(member="+umUserDNFilter+")(objectClass=groupOfNames))(&(memberUid=john)(objectClass=posixGroup)))", umGroupNames("admins"), nil),
					umPerUserGroupsSearch(m.client, "(|(&(member="+umListUserJaneDN+")(objectClass=groupOfNames))(&(memberUid=jane)(objectClass=posixGroup)))", umGroupNames("ops"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"admins"}, []string{"ops"}),
		},
		{
			Name:           "ShouldSearchGroupsPerUserForMemberOfDistinguishedNameInConjunctionActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.DistinguishedName = "distinguishedName"
				config.GroupsFilter = "(&{memberof:dn}(objectClass=group))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(sAMAccountName=*)(objectCategory=person)(objectClass=user))", m.ListUsersResult(), nil),
					umPerUserGroupsSearch(m.client, "(&(distinguishedName=)(objectClass=group))", &ldap.SearchResult{}, nil),
					umPerUserGroupsSearch(m.client, "(&(distinguishedName=CN=DEV,OU=GROUPS,DC=EXAMPLE,DC=COM)(objectClass=group))", umGroupNames("dev"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected(nil, []string{"dev"}),
		},
		{
			Name:           "ShouldSearchGroupsPerUserForRangedMemberAttributeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(sAMAccountName=*)(objectCategory=person)(objectClass=user))", m.ListUsersResult(), nil),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, umListGroupsResult(map[string]map[string][]string{
						"admins": {"member;range=0-1499": {umUserDN}},
					}, "admins"), nil),
					umPerUserGroupsSearch(m.client, "(member="+umUserDNFilter+")", umGroupNames("admins"), nil),
					umPerUserGroupsSearch(m.client, "(member="+umListUserJaneDN+")", umGroupNames("admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"admins"}, []string{"admins"}),
		},
		{
			Name:           "ShouldReturnPerUserGroupSearchErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(&(member:1.2.840.113556.1.4.1941:={dn})(objectClass=group))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(sAMAccountName=*)(objectCategory=person)(objectClass=user))", m.ListUsersResult(), nil),
					umPerUserGroupsSearch(m.client, "(&(member:1.2.840.113556.1.4.1941:="+umUserDNFilter+")(objectClass=group))", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to get groups for users: unable to retrieve groups of user 'john'. Cause: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldMapGroupsByAttributeCaseInsensitivelyRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(Member={dn})"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umListGroupsSearch(m.client, "(Member=*)", []string{"cn", "Member"}, umListGroupsResult(map[string]map[string][]string{
						"admins": {"member": {umUserDN}},
					}, "admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"admins"}, nil),
		},
		{
			Name:           "ShouldMapGroupsByMemberOfDistinguishedNameActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.DistinguishedName = "distinguishedName"
				config.GroupsFilter = "(&(|{memberof:dn})(objectClass=group))"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(sAMAccountName=*)(objectCategory=person)(objectClass=user))", m.ListUsersResult(), nil),
					umListGroupsSearch(m.client, "(&(|(distinguishedName=*))(objectClass=group))", []string{"cn"}, umListGroupsResult(map[string]map[string][]string{
						"admins": nil,
						"dev":    nil,
					}, "admins", "dev"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected(nil, []string{"dev"}),
		},
		{
			Name:           "ShouldMapGroupsMemberOfModeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupSearchMode = "memberof"
				config.GroupsFilter = "(&{memberof:rdn}(objectClass=group))"
			},
			Expect: func(m *umMocks) {
				result := umListGroupsResult(map[string]map[string][]string{
					"dev": nil,
					"ops": nil,
				}, "dev", "ops")

				result.Entries = append([]*ldap.Entry{ldap.NewEntry("cn=dev,"+umGroupsBaseDN, nil)}, result.Entries...)

				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(sAMAccountName=*)(objectCategory=person)(objectClass=user))", m.ListUsersResult(), nil),
					umListGroupsSearch(m.client, "(&(objectClass=*)(objectClass=group))", []string{"cn"}, result, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected(nil, []string{"dev"}),
		},
		{
			Name:           "ShouldMapAllGroupsWithoutUserPlaceholderRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupsFilter = "(objectClass=groupOfNames)"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umListGroupsSearch(m.client, "(objectClass=groupOfNames)", []string{"cn"}, umListGroupsResult(map[string]map[string][]string{
						"admins": nil,
						"dev":    nil,
					}, "admins", "dev"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected([]string{"admins", "dev"}, []string{"admins", "dev"}),
		},
		{
			Name:           "ShouldMapEveryAttributeRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", &ldap.SearchResult{Entries: []*ldap.Entry{umEveryAttributeEntry(m.implementation)}}, nil),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, umListGroupsResult(map[string]map[string][]string{
						"admins": {"member": {umUserDN}},
					}, "admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []UserDetailsExtended{*umEveryAttributeDetails([]string{"admins"})},
		},
		{
			Name:           "ShouldMapEveryAttributeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(sAMAccountName=*)(objectCategory=person)(objectClass=user))", &ldap.SearchResult{Entries: []*ldap.Entry{umEveryAttributeEntry(m.implementation)}}, nil),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []UserDetailsExtended{*umEveryAttributeDetails(nil)},
		},
		{
			Name:           "ShouldSkipInvalidURLsAndLocaleRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(umUserDN, map[string][]string{
						"uid":               {"john"},
						"profile":           {"ftp://example.com/john"},
						"picture":           {"not a url"},
						"website":           {"ldap://example.com"},
						"preferredLanguage": {"!!"},
					})}}, nil),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: []UserDetailsExtended{{UserDetails: &UserDetails{Username: "john", Emails: []string{}}, Extra: map[string]any{"roles": []any{}}}},
		},
		{
			Name:           "ShouldReturnEntryErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(umUserDN, map[string][]string{"mail": {"john@example.com"}})}}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to process user entry 'cn=John Doe (IT),ou=users,dc=example,dc=com': user '' must have value for attribute 'uid'",
		},
		{
			Name:           "ShouldReturnEntryErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(sAMAccountName=*)(objectCategory=person)(objectClass=user))", &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(umUserDN, map[string][]string{"sAMAccountName": {"john"}, "employeeNumber": {"seven"}})}}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to process user entry 'cn=John Doe (IT),ou=users,dc=example,dc=com': cannot parse 'employeeNumber' with value 'seven' as integer: strconv.ParseFloat: parsing \"seven\": invalid syntax",
		},
		{
			Name:           "ShouldReturnGroupLookupErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to get groups for users: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnGroupLookupErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(sAMAccountName=*)(objectCategory=person)(objectClass=user))", m.ListUsersResult(), nil),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, nil, errors.New("connection reset")),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to get groups for users: connection reset",
		},
		{
			Name:           "ShouldReturnUnknownGroupSearchModeErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.GroupSearchMode = "bogus"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", m.ListUsersResult(), nil),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to get groups for users: could not perform group search with mode 'bogus' as it's unknown",
		},
		{
			Name:           "ShouldFollowReferralsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				result := m.ListUsersResult()

				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", umWithReferrals(&ldap.SearchResult{Entries: result.Entries[:1]}), nil),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.ListUsersSearch(m.referral, "(&(uid=*)(objectClass=inetOrgPerson))", result, nil),
					m.ReleaseClient(m.referral),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected(nil, nil),
		},
		{
			Name:           "ShouldFollowReferralOnReferralErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				result := m.ListUsersResult()

				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", umWithReferrals(&ldap.SearchResult{Entries: result.Entries[:1]}), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.ListUsersSearch(m.referral, "(&(uid=*)(objectClass=inetOrgPerson))", &ldap.SearchResult{Entries: result.Entries[1:]}, nil),
					m.ReleaseClientError(m.referral),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected(nil, nil),
		},
		{
			Name:           "ShouldNotSendPagingControlToReferralRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				result := m.ListUsersResult()

				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", nil, nil).DoAndReturn(func(request *ldap.SearchRequest, pagingSize uint32) (*ldap.SearchResult, error) {
						control := ldap.NewControlPaging(pagingSize)
						control.SetCookie([]byte("cookie"))

						request.Controls = append(request.Controls, control)

						return umWithReferrals(&ldap.SearchResult{Entries: result.Entries}), nil
					}),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.ListUsersSearch(m.referral, "(&(uid=*)(objectClass=inetOrgPerson))", &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.referral),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected(nil, nil),
		},
		{
			Name:           "ShouldNotFollowReferralsWhenNotPermittedRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", umWithReferrals(m.ListUsersResult()), nil),
					umListGroupsSearch(m.client, "(member=*)", []string{"cn", "member"}, &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umListUsersExpected(nil, nil),
		},
		{
			Name:           "ShouldReturnReferralErrorWhenReferralsNotPermittedRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", umWithReferrals(&ldap.SearchResult{}), &ldap.Error{ResultCode: ldap.LDAPResultReferral, Err: errors.New("referral"), Packet: &testBERPacketReferral}),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to search for users: LDAP Result Code 10 \"Referral\": referral",
		},
		{
			Name:           "ShouldReturnNonLDAPSearchErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", nil, errors.New("connection reset")),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to search for users: connection reset",
		},
		{
			Name:           "ShouldReturnErrorWhenReferralClientFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", umWithReferrals(&ldap.SearchResult{}), nil),
					m.GetClientError(errors.New("dial failed"), WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to search for users: error occurred connecting to referred LDAP server 'ldap://192.168.0.1': dial failed",
		},
		{
			Name:           "ShouldReturnErrorWhenReferralSearchFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.PermitReferrals = true
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListUsersSearch(m.client, "(&(uid=*)(objectClass=inetOrgPerson))", umWithReferrals(&ldap.SearchResult{}), nil),
					m.GetClient(m.referral, WithAddress(umReferralAddress), WithPermitUnauthenticatedBind(true)),
					m.ListUsersSearch(m.referral, "(&(uid=*)(objectClass=inetOrgPerson))", nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.referral),
					m.ReleaseClient(m.client),
				)
			},
			Err: "failed to search for users: error occurred performing search on referred LDAP server 'ldap://192.168.0.1': LDAP Result Code 1 \"Operations Error\": boom",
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

			provider.clock = clock.NewFixed(time.Unix(1670250519, 0))

			if tc.Expect != nil {
				tc.Expect(mocks)
			}

			users, err := provider.ListUsers()

			if tc.Err == "" {
				assert.NoError(t, err)
				assert.Equal(t, tc.Expected, users)
			} else {
				assert.Nil(t, users)
				assert.EqualError(t, err, tc.Err)
			}
		})
	}
}

func TestLDAPUserProviderGroupsBatchPlan(t *testing.T) {
	testCases := []struct {
		Name     string
		Mode     string
		Filter   string
		Expected *ldapGroupsBatchPlan
	}{
		{
			Name:     "ShouldBatchDefaultRFC2307bisFilter",
			Filter:   "(&(|(member={dn})(uniqueMember={dn}))(|(objectClass=groupOfNames)(objectClass=groupOfUniqueNames)(objectClass=groupOfMembers))(!(pwdReset=TRUE)))",
			Expected: &ldapGroupsBatchPlan{batchable: true, attributes: []string{"cn", "member", "uniqueMember"}, attributesDN: []string{"member", "uniqueMember"}},
		},
		{
			Name:     "ShouldBatchDefaultActiveDirectoryFilter",
			Mode:     "filter",
			Filter:   "(&(member={dn})(|(sAMAccountType=268435456)(sAMAccountType=536870912)))",
			Expected: &ldapGroupsBatchPlan{batchable: true, attributes: []string{"cn", "member"}, attributesDN: []string{"member"}},
		},
		{
			Name:     "ShouldBatchUsernameAndInputPlaceholders",
			Filter:   "(|(memberUid={username})(MemberUid={input}))",
			Expected: &ldapGroupsBatchPlan{batchable: true, attributes: []string{"cn", "memberUid"}, attributesUsername: []string{"memberUid"}},
		},
		{
			Name:     "ShouldBatchDeduplicatingAttributesCaseInsensitively",
			Filter:   "(|(member={dn})(Member={dn})(CN={username}))",
			Expected: &ldapGroupsBatchPlan{batchable: true, attributes: []string{"cn", "member"}, attributesDN: []string{"member"}, attributesUsername: []string{"CN"}},
		},
		{
			Name:     "ShouldBatchMemberOfDistinguishedName",
			Filter:   "(&(|{memberof:dn})(objectClass=group))",
			Expected: &ldapGroupsBatchPlan{batchable: true, memberOf: true, attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldBatchAllWithoutUserPlaceholder",
			Filter:   "(objectClass=groupOfNames)",
			Expected: &ldapGroupsBatchPlan{batchable: true, all: true, attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldBatchMemberOfMode",
			Mode:     "memberof",
			Filter:   "(&{memberof:rdn}(objectClass=group))",
			Expected: &ldapGroupsBatchPlan{batchable: true, memberof: true, memberOf: true, attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchMemberOfModeWithUsernamePlaceholder",
			Mode:     "memberof",
			Filter:   "(&(|{memberof:rdn})(memberUid={username}))",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchMemberOfModeWithInputPlaceholder",
			Mode:     "memberof",
			Filter:   "(&(|{memberof:rdn})(memberUid={input}))",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchMemberOfModeWithDistinguishedNamePlaceholder",
			Mode:     "memberof",
			Filter:   "(&(|{memberof:rdn})(member={dn}))",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchMemberOfRelativeDistinguishedNameFilterMode",
			Filter:   "(&(|{memberof:rdn})(objectClass=group))",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchUnknownMode",
			Mode:     "bogus",
			Filter:   "(member={dn})",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchInvalidFilter",
			Filter:   "(member={dn}",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchNegatedPlaceholder",
			Filter:   "(&(objectClass=groupOfNames)(!(member={dn})))",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchConjunctionOfPlaceholders",
			Filter:   "(&(member={dn})(memberUid={username}))",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchPlaceholderInsideValue",
			Filter:   "(description=owner {username})",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchSubstringPlaceholder",
			Filter:   "(member={dn}*)",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldBatchConjunctionWithPlaceholderEquality",
			Filter:   "(&(uniqueMember={dn})(objectClass=posixGroup))",
			Expected: &ldapGroupsBatchPlan{batchable: true, attributes: []string{"cn", "uniqueMember"}, attributesDN: []string{"uniqueMember"}},
		},
		{
			Name:     "ShouldNotBatchDisjunctionWithPlaceholderFreeTerm",
			Filter:   "(|(member={dn})(cn=everyone))",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchDisjunctionWithNegation",
			Filter:   "(|(member={dn})(!(cn=x)))",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchDisjunctionOfConjunctions",
			Filter:   "(|(&(member={dn})(objectClass=groupOfNames))(&(memberUid={username})(objectClass=posixGroup)))",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchMemberOfDistinguishedNameInConjunction",
			Filter:   "(&{memberof:dn}(objectClass=group))",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchConjunctionWithDisjunctionOfConjunctions",
			Filter:   "(&(|(member={dn})(&(uniqueMember={dn})(cn=x)))(objectClass=group))",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
		{
			Name:     "ShouldNotBatchExtensibleMatch",
			Filter:   "(&(member:1.2.840.113556.1.4.1941:={dn})(objectClass=group))",
			Expected: &ldapGroupsBatchPlan{attributes: []string{"cn"}},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			config := newUMTestConfig(schema.LDAPImplementationRFC2307bis)

			config.GroupSearchMode = tc.Mode
			config.GroupsFilter = tc.Filter
			config.Attributes.DistinguishedName = "distinguishedName"

			provider := NewLDAPUserProviderWithFactory(config, false, NewMockLDAPClientFactory(ctrl))

			plan := provider.groupsBatchPlan()

			assert.Equal(t, tc.Expected, plan)
			assert.Same(t, plan, provider.groupsBatchPlan())
		})
	}
}

func TestLDAPUserProviderGetUser(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Expect         func(m *umMocks)
		Expected       *UserDetailsExtended
		Err            string
	}{
		{
			Name:           "ShouldDeleteEmptyStringExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.client.EXPECT().Search(gomock.Any()).Return(umEmptyExtraUserResult(m.implementation), nil),
					m.client.EXPECT().Search(gomock.Any()).Return(&ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", DisplayName: "John Doe", Emails: []string{"john@example.com"}}, Extra: map[string]any{"employee_number": float64(7), "roles": []any{}}},
		},
		{
			Name:           "ShouldDeleteEmptyStringExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.client.EXPECT().Search(gomock.Any()).Return(umEmptyExtraUserResult(m.implementation), nil),
					m.client.EXPECT().Search(gomock.Any()).Return(&ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", DisplayName: "John Doe", Emails: []string{"john@example.com"}}, Extra: map[string]any{"employee_number": float64(7), "roles": []any{}}},
		},
		{
			Name:           "ShouldMapEveryAttributeRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.client.EXPECT().Search(umEqualUnorderedTail(m.GetUserRequest("(&(uid=john)(objectClass=inetOrgPerson))"), 4)).Return(&ldap.SearchResult{Entries: []*ldap.Entry{umEveryAttributeEntry(m.implementation)}}, nil),
					umSearch(m.client, &ldap.SearchRequest{BaseDN: umGroupsBaseDN, Scope: ldap.ScopeWholeSubtree, DerefAliases: ldap.NeverDerefAliases, Filter: "(member=" + umUserDNFilter + ")", Attributes: []string{"cn"}}, umGroupNames("admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umEveryAttributeDetails([]string{"admins"}),
		},
		{
			Name:           "ShouldMapEveryAttributeActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.client.EXPECT().Search(umEqualUnorderedTail(m.GetUserRequest("(&(sAMAccountName=john)(objectCategory=person)(objectClass=user))"), 4)).Return(&ldap.SearchResult{Entries: []*ldap.Entry{umEveryAttributeEntry(m.implementation)}}, nil),
					umSearch(m.client, &ldap.SearchRequest{BaseDN: umGroupsBaseDN, Scope: ldap.ScopeWholeSubtree, DerefAliases: ldap.NeverDerefAliases, Filter: "(member=" + umUserDNFilter + ")", Attributes: []string{"cn"}}, &ldap.SearchResult{}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Expected: umEveryAttributeDetails(nil),
		},
		{
			Name:           "ShouldReturnErrorWhenGroupsSearchFailsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.client.EXPECT().Search(umEqualUnorderedTail(m.GetUserRequest("(&(uid=john)(objectClass=inetOrgPerson))"), 4)).Return(&ldap.SearchResult{Entries: []*ldap.Entry{umEveryAttributeEntry(m.implementation)}}, nil),
					umSearch(m.client, &ldap.SearchRequest{BaseDN: umGroupsBaseDN, Scope: ldap.ScopeWholeSubtree, DerefAliases: ldap.NeverDerefAliases, Filter: "(member=" + umUserDNFilter + ")", Attributes: []string{"cn"}}, nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to retrieve groups of user 'john'. Cause: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnErrorWhenGroupsSearchFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.client.EXPECT().Search(umEqualUnorderedTail(m.GetUserRequest("(&(sAMAccountName=john)(objectCategory=person)(objectClass=user))"), 4)).Return(&ldap.SearchResult{Entries: []*ldap.Entry{umEveryAttributeEntry(m.implementation)}}, nil),
					umSearch(m.client, &ldap.SearchRequest{BaseDN: umGroupsBaseDN, Scope: ldap.ScopeWholeSubtree, DerefAliases: ldap.NeverDerefAliases, Filter: "(member=" + umUserDNFilter + ")", Attributes: []string{"cn"}}, nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
					m.ReleaseClient(m.client),
				)
			},
			Err: "unable to retrieve groups of user 'john'. Cause: LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnErrorWhenClientFails",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Err: "pool exhausted",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			provider := NewLDAPUserProviderWithFactory(umEmptyExtraConfig(tc.Implementation), false, mocks.factory)

			if tc.Expect != nil {
				tc.Expect(mocks)
			}

			details, err := provider.GetUser("john")

			if tc.Err == "" {
				assert.NoError(t, err)
				assert.Equal(t, tc.Expected, details)
			} else {
				assert.Nil(t, details)
				assert.EqualError(t, err, tc.Err)
			}
		})
	}
}

func TestLDAPUserProviderGetDetailsExtendedEmptyStringExtra(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
	}{
		{
			Name:           "ShouldKeepEmptyStringExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
		},
		{
			Name:           "ShouldKeepEmptyStringExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			provider := NewLDAPUserProviderWithFactory(umEmptyExtraConfig(tc.Implementation), false, mocks.factory)

			gomock.InOrder(
				mocks.GetClient(mocks.client),
				mocks.client.EXPECT().Search(gomock.Any()).Return(umEmptyExtraUserResult(tc.Implementation), nil),
				mocks.client.EXPECT().Search(gomock.Any()).Return(&ldap.SearchResult{}, nil),
				mocks.ReleaseClient(mocks.client),
			)

			details, err := provider.GetDetailsExtended("john")

			assert.NoError(t, err)
			assert.Equal(t, map[string]any{"employee_number": float64(7), "roles": []any{}, "title": ""}, details.Extra)
		})
	}
}

func TestLDAPUserProviderListUsersEmptyStringExtra(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
	}{
		{
			Name:           "ShouldDeleteEmptyStringExtraRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
		},
		{
			Name:           "ShouldDeleteEmptyStringExtraActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			provider := NewLDAPUserProviderWithFactory(umEmptyExtraConfig(tc.Implementation), false, mocks.factory)

			gomock.InOrder(
				mocks.GetClient(mocks.client),
				mocks.client.EXPECT().SearchWithPaging(gomock.Any(), uint32(500)).Return(umEmptyExtraUserResult(tc.Implementation), nil),
				mocks.client.EXPECT().SearchWithPaging(gomock.Any(), uint32(500)).Return(&ldap.SearchResult{}, nil),
				mocks.ReleaseClient(mocks.client),
			)

			users, err := provider.ListUsers()

			assert.NoError(t, err)
			assert.Len(t, users, 1)
			assert.Equal(t, map[string]any{"employee_number": float64(7), "roles": []any{}}, users[0].Extra)
		})
	}
}

func TestResolveUsersFilter(t *testing.T) {
	testCases := []struct {
		Name     string
		Input    string
		Expected string
	}{
		{
			Name:     "ShouldNotChangePlainInput",
			Input:    "john",
			Expected: "(&(uid=john)(objectClass=inetOrgPerson))",
		},
		{
			Name:     "ShouldEscapeAsterisk",
			Input:    "*",
			Expected: "(&(uid=\\2a)(objectClass=inetOrgPerson))",
		},
		{
			Name:     "ShouldEscapeParentheses",
			Input:    "j(o)hn",
			Expected: "(&(uid=j\\28o\\29hn)(objectClass=inetOrgPerson))",
		},
		{
			Name:     "ShouldEscapeBackslash",
			Input:    "jo\\hn",
			Expected: "(&(uid=jo\\5chn)(objectClass=inetOrgPerson))",
		},
		{
			Name:     "ShouldEscapeNUL",
			Input:    "jo\x00hn",
			Expected: "(&(uid=jo\\00hn)(objectClass=inetOrgPerson))",
		},
		{
			Name:     "ShouldEscapeInjection",
			Input:    "*)(uid=*",
			Expected: "(&(uid=\\2a\\29\\28uid=\\2a)(objectClass=inetOrgPerson))",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			provider := NewLDAPUserProviderWithFactory(newUMTestConfig(schema.LDAPImplementationRFC2307bis), false, NewMockLDAPClientFactory(ctrl))

			assert.Equal(t, tc.Expected, provider.resolveUsersFilter(tc.Input))
		})
	}
}

func TestGetExtraValueFromEntry(t *testing.T) {
	testCases := []struct {
		Name       string
		Entry      *ldap.Entry
		Properties schema.AuthenticationBackendLDAPAttributesAttribute
		Expected   any
	}{
		{
			Name:       "ShouldReturnEmptyString",
			Entry:      ldap.NewEntry(umUserDN, map[string][]string{"title": {""}}),
			Properties: schema.AuthenticationBackendLDAPAttributesAttribute{AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeString}},
			Expected:   "",
		},
		{
			Name:       "ShouldReturnEmptyStringWhenAbsent",
			Entry:      ldap.NewEntry(umUserDN, nil),
			Properties: schema.AuthenticationBackendLDAPAttributesAttribute{AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeString}},
			Expected:   "",
		},
		{
			Name:       "ShouldReturnString",
			Entry:      ldap.NewEntry(umUserDN, map[string][]string{"title": {"Engineer"}}),
			Properties: schema.AuthenticationBackendLDAPAttributesAttribute{AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeString}},
			Expected:   "Engineer",
		},
		{
			Name:       "ShouldReturnNilForEmptyInteger",
			Entry:      ldap.NewEntry(umUserDN, map[string][]string{"title": {""}}),
			Properties: schema.AuthenticationBackendLDAPAttributesAttribute{AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeInteger}},
			Expected:   nil,
		},
		{
			Name:       "ShouldReturnNilForEmptyBoolean",
			Entry:      ldap.NewEntry(umUserDN, map[string][]string{"title": {""}}),
			Properties: schema.AuthenticationBackendLDAPAttributesAttribute{AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeBoolean}},
			Expected:   nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			value, err := getExtraValueFromEntry(tc.Entry, "title", tc.Properties)

			assert.NoError(t, err)
			assert.Equal(t, tc.Expected, value)
		})
	}
}

func TestLDAPDeleteEmptyStringExtra(t *testing.T) {
	testCases := []struct {
		Name     string
		Have     map[string]any
		Expected map[string]any
	}{
		{
			Name:     "ShouldDeleteOnlyEmptyStrings",
			Have:     map[string]any{"title": "", "name": "John", "number": float64(0), "active": false, "roles": []any{}, "unset": nil},
			Expected: map[string]any{"name": "John", "number": float64(0), "active": false, "roles": []any{}, "unset": nil},
		},
		{
			Name:     "ShouldHandleNil",
			Have:     nil,
			Expected: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ldapDeleteEmptyStringExtra(tc.Have)

			assert.Equal(t, tc.Expected, tc.Have)
		})
	}
}

func TestEncodeExtraAttribute(t *testing.T) {
	testCases := []struct {
		Name      string
		Setup     func(config *schema.AuthenticationBackendLDAP)
		Attribute string
		Value     any
		Expected  string
		Values    []string
		Err       string
	}{
		{
			Name:      "ShouldEncodeInteger",
			Attribute: "employee_number",
			Value:     42,
			Expected:  "employeeNumber",
			Values:    []string{"42"},
		},
		{
			Name:      "ShouldEncodeLargeInteger",
			Attribute: "employee_number",
			Value:     int64(math.MaxInt64),
			Expected:  "employeeNumber",
			Values:    []string{"9223372036854775807"},
		},
		{
			Name:      "ShouldEncodeNegativeInteger",
			Attribute: "employee_number",
			Value:     int8(-5),
			Expected:  "employeeNumber",
			Values:    []string{"-5"},
		},
		{
			Name:      "ShouldEncodeLargeUnsignedInteger",
			Attribute: "employee_number",
			Value:     uint64(math.MaxUint64),
			Expected:  "employeeNumber",
			Values:    []string{"18446744073709551615"},
		},
		{
			Name:      "ShouldEncodeLargeWholeFloatWithoutExponent",
			Attribute: "employee_number",
			Value:     float64(1000000),
			Expected:  "employeeNumber",
			Values:    []string{"1000000"},
		},
		{
			Name:      "ShouldEncodeWholeFloat32",
			Attribute: "employee_number",
			Value:     float32(3),
			Expected:  "employeeNumber",
			Values:    []string{"3"},
		},
		{
			Name:      "ShouldEncodeIntegerString",
			Attribute: "employee_number",
			Value:     "+42",
			Expected:  "employeeNumber",
			Values:    []string{"42"},
		},
		{
			Name:      "ShouldRejectFloatWithFraction",
			Attribute: "employee_number",
			Value:     1.5,
			Err:       "invalid value for extra attribute 'employee_number': value '1.5' is not an integer",
		},
		{
			Name:      "ShouldRejectFloatOutOfRange",
			Attribute: "employee_number",
			Value:     1e19,
			Err:       "invalid value for extra attribute 'employee_number': value '1e+19' is not an integer",
		},
		{
			Name:      "ShouldRejectUnsafeFloat",
			Attribute: "employee_number",
			Value:     float64(9007199254740993),
			Err:       "invalid value for extra attribute 'employee_number': value '9.007199254740992e+15' can't be represented exactly as an integer: provide it as a string",
		},
		{
			Name:      "ShouldAcceptLargestSafeFloat",
			Attribute: "employee_number",
			Value:     float64(9007199254740991),
			Expected:  "employeeNumber",
			Values:    []string{"9007199254740991"},
		},
		{
			Name:      "ShouldAcceptLargeIntegerString",
			Attribute: "employee_number",
			Value:     "9007199254740993",
			Expected:  "employeeNumber",
			Values:    []string{"9007199254740993"},
		},
		{
			Name:      "ShouldRejectNaN",
			Attribute: "employee_number",
			Value:     math.NaN(),
			Err:       "invalid value for extra attribute 'employee_number': value 'NaN' is not an integer",
		},
		{
			Name:      "ShouldRejectInvalidIntegerString",
			Attribute: "employee_number",
			Value:     "abc",
			Err:       "invalid value for extra attribute 'employee_number': value 'abc' is not an integer",
		},
		{
			Name:      "ShouldRejectBooleanForInteger",
			Attribute: "employee_number",
			Value:     true,
			Err:       "invalid value for extra attribute 'employee_number': value 'true' of type 'bool' is not an integer",
		},
		{
			Name:      "ShouldEncodeBooleanTrue",
			Attribute: "isActive",
			Value:     true,
			Expected:  "isActive",
			Values:    []string{"TRUE"},
		},
		{
			Name:      "ShouldEncodeBooleanFalse",
			Attribute: "isActive",
			Value:     false,
			Expected:  "isActive",
			Values:    []string{"FALSE"},
		},
		{
			Name:      "ShouldEncodeBooleanStringTrue",
			Attribute: "isActive",
			Value:     "yes",
			Expected:  "isActive",
			Values:    []string{"TRUE"},
		},
		{
			Name:      "ShouldEncodeBooleanStringFalse",
			Attribute: "isActive",
			Value:     "false",
			Expected:  "isActive",
			Values:    []string{"FALSE"},
		},
		{
			Name:      "ShouldRejectInvalidBooleanString",
			Attribute: "isActive",
			Value:     "maybe",
			Err:       "invalid value for extra attribute 'isActive': invalid boolean value: maybe",
		},
		{
			Name:      "ShouldRejectIntegerForBoolean",
			Attribute: "isActive",
			Value:     1,
			Err:       "invalid value for extra attribute 'isActive': value '1' of type 'int' is not a boolean",
		},
		{
			Name:      "ShouldEncodeStringSlice",
			Attribute: "roles",
			Value:     []string{"a", "b"},
			Expected:  "memberRoles",
			Values:    []string{"a", "b"},
		},
		{
			Name:      "ShouldEncodeAnySlice",
			Attribute: "roles",
			Value:     []any{"a", "b"},
			Expected:  "memberRoles",
			Values:    []string{"a", "b"},
		},
		{
			Name:      "ShouldEncodeArray",
			Attribute: "roles",
			Value:     [2]string{"a", "b"},
			Expected:  "memberRoles",
			Values:    []string{"a", "b"},
		},
		{
			Name:      "ShouldEncodeEmptySlice",
			Attribute: "roles",
			Value:     []any{},
			Expected:  "memberRoles",
			Values:    []string{},
		},
		{
			Name:      "ShouldEncodeEmptyStringAsNoValues",
			Attribute: "employee_number",
			Value:     "",
			Expected:  "employeeNumber",
			Values:    []string{},
		},
		{
			Name:      "ShouldRejectNonStringItemForString",
			Attribute: "roles",
			Value:     []any{"a", 2},
			Err:       "invalid value for extra attribute 'roles': invalid item at index 1: value '2' of type 'int' is not a string",
		},
		{
			Name:      "ShouldRejectSliceForSingleValued",
			Attribute: "employee_number",
			Value:     []any{1, 2},
			Err:       "invalid value for extra attribute 'employee_number': the attribute is single-valued but a list was given",
		},
		{
			Name:      "ShouldRejectSingleItemSliceForSingleValued",
			Attribute: "employee_number",
			Value:     []any{1},
			Err:       "invalid value for extra attribute 'employee_number': the attribute is single-valued but a list was given",
		},
		{
			Name:      "ShouldEncodeEmptyAnySliceForSingleValuedAsNoValues",
			Attribute: "employee_number",
			Value:     []any{},
			Expected:  "employeeNumber",
			Values:    []string{},
		},
		{
			Name:      "ShouldEncodeEmptyStringSliceForSingleValuedAsNoValues",
			Attribute: "isActive",
			Value:     []string{},
			Expected:  "isActive",
			Values:    []string{},
		},
		{
			Name:      "ShouldRejectScalarForMultiValued",
			Attribute: "roles",
			Value:     "a",
			Err:       "invalid value for extra attribute 'roles': the attribute is multi-valued but a single value was given",
		},
		{
			Name: "ShouldEncodeMultiValuedIntegers",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.Extra["badgeNumbers"] = schema.AuthenticationBackendLDAPAttributesAttribute{Name: "badges", AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeInteger, MultiValued: true}}
			},
			Attribute: "badges",
			Value:     []any{float64(1000000), 2},
			Expected:  "badgeNumbers",
			Values:    []string{"1000000", "2"},
		},
		{
			Name: "ShouldEncodeMultiValuedBooleans",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.Extra["flags"] = schema.AuthenticationBackendLDAPAttributesAttribute{AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeBoolean, MultiValued: true}}
			},
			Attribute: "flags",
			Value:     []any{true, false},
			Expected:  "flags",
			Values:    []string{"TRUE", "FALSE"},
		},
		{
			Name: "ShouldRejectInvalidItemForMultiValuedInteger",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.Extra["badgeNumbers"] = schema.AuthenticationBackendLDAPAttributesAttribute{Name: "badges", AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeInteger, MultiValued: true}}
			},
			Attribute: "badges",
			Value:     []any{1, 2.5},
			Err:       "invalid value for extra attribute 'badges': invalid item at index 1: value '2.5' is not an integer",
		},
		{
			Name: "ShouldEncodeDefaultValueTypeAsString",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.Extra["department"] = schema.AuthenticationBackendLDAPAttributesAttribute{}
			},
			Attribute: "department",
			Value:     "engineering",
			Expected:  "department",
			Values:    []string{"engineering"},
		},
		{
			Name: "ShouldRejectUnknownValueType",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.Attributes.Extra["hired"] = schema.AuthenticationBackendLDAPAttributesAttribute{AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: "date"}}
			},
			Attribute: "hired",
			Value:     "2026-01-01",
			Err:       "invalid value for extra attribute 'hired': value type 'date' is not supported",
		},
		{
			Name:      "ShouldRejectUnknownAttribute",
			Attribute: "unknown",
			Value:     "value",
			Err:       "extra attribute 'unknown' is not configured",
		},
		{
			Name:      "ShouldRejectLDAPAttributeNameOfNamedExtra",
			Attribute: "employeeNumber",
			Value:     42,
			Err:       "extra attribute 'employeeNumber' is not configured",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			config := newUMTestConfig(schema.LDAPImplementationRFC2307bis)

			if tc.Setup != nil {
				tc.Setup(config)
			}

			management := newRFC2307bisUserManagement(&LDAPUserProvider{config: config})

			attribute, values, err := management.encodeExtraAttribute(tc.Attribute, tc.Value)

			if tc.Err == "" {
				assert.NoError(t, err)
				assert.Equal(t, tc.Expected, attribute)
				assert.Equal(t, tc.Values, values)
			} else {
				assert.EqualError(t, err, tc.Err)
				assert.Equal(t, "", attribute)
				assert.Nil(t, values)
			}
		})
	}
}

func TestAddExtraAttributes(t *testing.T) {
	testCases := []struct {
		Name     string
		Have     map[string]any
		Expected []ldap.Attribute
		Err      string
	}{
		{
			Name:     "ShouldAddNothingForNoExtras",
			Have:     nil,
			Expected: nil,
		},
		{
			Name: "ShouldAddExtrasSortedByName",
			Have: map[string]any{"roles": []any{"a"}, "employee_number": 42, "isActive": true},
			Expected: []ldap.Attribute{
				{Type: "employeeNumber", Vals: []string{"42"}},
				{Type: "isActive", Vals: []string{"TRUE"}},
				{Type: "memberRoles", Vals: []string{"a"}},
			},
		},
		{
			Name:     "ShouldSkipNilAndEmptyExtras",
			Have:     map[string]any{"roles": []string{}, "employee_number": "", "isActive": nil},
			Expected: nil,
		},
		{
			Name: "ShouldWrapErrorInUserInvalid",
			Have: map[string]any{"employee_number": 1.5},
			Err:  "user details are invalid for user 'john': invalid value for extra attribute 'employee_number': value '1.5' is not an integer",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			management := newActiveDirectoryUserManagement(&LDAPUserProvider{config: newUMTestConfig(schema.LDAPImplementationActiveDirectory)})

			request := ldap.NewAddRequest("cn=john,ou=users,dc=example,dc=com", nil)

			err := management.addExtraAttributes(request, "john", tc.Have)

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
				assert.ErrorIs(t, err, ErrUserInvalid)
			}

			assert.Equal(t, tc.Expected, request.Attributes)
		})
	}
}

func TestRequiredGroupMemberAttributes(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		Classes        []string
		Attribute      string
		Expected       []string
	}{
		{
			Name:           "ShouldRequireMemberForGroupOfNames",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Classes:        []string{"top", "groupOfNames"},
			Attribute:      "member",
			Expected:       []string{"member"},
		},
		{
			Name:           "ShouldRequireUniqueMemberForGroupOfUniqueNames",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Classes:        []string{"groupOfUniqueNames"},
			Attribute:      "uniqueMember",
			Expected:       []string{"uniqueMember"},
		},
		{
			Name:           "ShouldCompareClassesCaseInsensitively",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Classes:        []string{"GROUPOFNAMES"},
			Attribute:      "member",
			Expected:       []string{"member"},
		},
		{
			Name:           "ShouldRequireBothAttributesForBothClasses",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Classes:        []string{"groupOfNames", "groupOfUniqueNames"},
			Attribute:      "member",
			Expected:       []string{"member", "uniqueMember"},
		},
		{
			Name:           "ShouldReturnAttributeOnceForRepeatedClass",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Classes:        []string{"groupOfNames", "GroupOfNames"},
			Attribute:      "member",
			Expected:       []string{"member"},
		},
		{
			Name:           "ShouldRequireMemberForGroupOfNamesWithMemberUid",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Classes:        []string{"groupOfNames", "posixGroup"},
			Attribute:      "memberUid",
			Expected:       []string{"member"},
		},
		{
			Name:           "ShouldRequireNothingForPosixGroupWithMemberUid",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Classes:        []string{"posixGroup"},
			Attribute:      "memberUid",
		},
		{
			Name:           "ShouldRequireMemberForCustomClassWithMember",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Classes:        []string{"top", "customGroup"},
			Attribute:      "member",
			Expected:       []string{"member"},
		},
		{
			Name:           "ShouldRequireUniqueMemberForCustomClassWithUniqueMember",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Classes:        []string{"customGroup"},
			Attribute:      "uniquemember",
			Expected:       []string{"uniquemember"},
		},
		{
			Name:           "ShouldRequireNothingForCustomClassWithMemberUid",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Classes:        []string{"customGroup"},
			Attribute:      "memberUid",
		},
		{
			Name:           "ShouldRequireNothingForActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Classes:        []string{"top", "group"},
			Attribute:      "member",
		},
		{
			Name:           "ShouldRequireConfiguredMemberWithoutClasses",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Attribute:      "member",
			Expected:       []string{"member"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, requiredGroupMemberAttributes(tc.Implementation, tc.Classes, tc.Attribute))
		})
	}
}

func TestLDAPUserManagementAddUserToGroup(t *testing.T) {
	const groupDN = "cn=devs,ou=groups,dc=example,dc=com"

	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Member         string
		Expect         func(m *umMocks)
		Err            string
	}{
		{
			Name:           "ShouldSwapOutOwnDNWhenAddingFirstMemberOfGroupOfNames",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, groupDN), nil),
					umModifyWithResult(m.client, umMemberSwap(groupDN, umUserDN, groupDN), nil),
				)
			},
		},
		{
			Name:           "ShouldSwapOutOwnDNWhenAddingFirstMemberOfGroupOfUniqueNames",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"groupOfUniqueNames"}
				config.Attributes.GroupMember = "uniqueMember"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberReadFor(m.client, groupDN, "uniqueMember", umMembersFor(groupDN, "uniqueMember", groupDN), nil),
					umModifyWithResult(m.client, umMemberSwapFor(groupDN, "uniqueMember", umUserDN, groupDN), nil),
				)
			},
		},
		{
			Name:           "ShouldSwapOutOwnDNInDifferentCase",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, "CN=Devs,OU=Groups,DC=Example,DC=Com"), nil),
					umModifyWithResult(m.client, umMemberSwap(groupDN, umUserDN, "CN=Devs,OU=Groups,DC=Example,DC=Com"), nil),
				)
			},
		},
		{
			Name:           "ShouldAddOnlyWhenOwnDNAbsent",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.AddAttribute), nil),
				)
			},
		},
		{
			Name:           "ShouldCompareUnparsableMemberValuesAsText",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, "not a dn"), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.AddAttribute), nil),
				)
			},
		},
		{
			Name:           "ShouldSwapOutOwnDNEvenWhenRealMembersArePresent",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, umOtherMemberDN, groupDN), nil),
					umModifyWithResult(m.client, umMemberSwap(groupDN, umUserDN, groupDN), nil),
				)
			},
		},
		{
			Name:           "ShouldNotModifyWhenUserIsAlreadyMember",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, "CN=JOHN DOE (IT),OU=USERS,DC=EXAMPLE,DC=COM"), nil),
				)
			},
		},
		{
			Name:           "ShouldAddWithoutReadForPosixGroup",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Member:         "john",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"posixGroup"}
				config.Attributes.GroupMember = "memberUid"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					umModifyWithResult(m.client, umMemberChangeValue("memberUid", "john", ldap.AddAttribute), nil),
				)
			},
		},
		{
			Name:           "ShouldAddWithoutReadActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.AddAttribute), nil),
				)
			},
		},
		{
			Name:           "ShouldNotTouchOwnDNInMemberWhenMemberAttributeIsMemberUid",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Member:         "john",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"groupOfNames", "posixGroup"}
				config.Attributes.GroupMember = "memberUid"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					umModifyWithResult(m.client, umMemberChangeValue("memberUid", "john", ldap.AddAttribute), nil),
				)
			},
		},
		{
			Name:           "ShouldRetryAsPlainAddWhenOwnDNWasRemovedConcurrently",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, groupDN), nil),
					umModifyWithResult(m.client, umMemberSwap(groupDN, umUserDN, groupDN), ldap.NewError(ldap.LDAPResultNoSuchAttribute, errors.New("no such value"))),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.AddAttribute), nil),
				)
			},
		},
		{
			Name:           "ShouldReturnWhenUserWasAddedConcurrently",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, groupDN), nil),
					umModifyWithResult(m.client, umMemberSwap(groupDN, umUserDN, groupDN), ldap.NewError(ldap.LDAPResultAttributeOrValueExists, errors.New("exists"))),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, umUserDN), nil),
				)
			},
		},
		{
			Name:           "ShouldReturnErrorWhenRetryFailsOnAdd",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, groupDN), nil),
					umModifyWithResult(m.client, umMemberSwap(groupDN, umUserDN, groupDN), ldap.NewError(ldap.LDAPResultNoSuchAttribute, errors.New("no such value"))),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, groupDN), nil),
					umModifyWithResult(m.client, umMemberSwap(groupDN, umUserDN, groupDN), ldap.NewError(ldap.LDAPResultNoSuchAttribute, errors.New("no such value"))),
				)
			},
			Err: "failed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': LDAP Result Code 16 \"No Such Attribute\": no such value",
		},
		{
			Name:           "ShouldNotRetryOtherSwapErrorsOnAdd",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, groupDN), nil),
					umModifyWithResult(m.client, umMemberSwap(groupDN, umUserDN, groupDN), ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
				)
			},
			Err: "failed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': LDAP Result Code 50 \"Insufficient Access Rights\": denied",
		},
		{
			Name:           "ShouldReturnErrorWhenMemberReadFailsOnAdd",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
				)
			},
			Err: "failed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': error occurred searching for group 'cn=devs,ou=groups,dc=example,dc=com': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnErrorWhenGroupObjectMissingOnAdd",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, nil, ldap.NewError(ldap.LDAPResultNoSuchObject, errors.New("no such object"))),
				)
			},
			Err: "failed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': error occurred searching for group 'cn=devs,ou=groups,dc=example,dc=com': LDAP Result Code 32 \"No Such Object\": no such object",
		},
		{
			Name:           "ShouldReturnErrorWhenMemberReadReturnsNoResultOnAdd",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, nil, nil),
				)
			},
			Err: "failed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': error occurred searching for group 'cn=devs,ou=groups,dc=example,dc=com': the group entry was not returned",
		},
		{
			Name:           "ShouldTreatAttributeOrValueExistsAsMemberActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.AddAttribute), ldap.NewError(ldap.LDAPResultAttributeOrValueExists, errors.New("exists"))),
				)
			},
		},
		{
			Name:           "ShouldTreatEntryAlreadyExistsAsMemberActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.AddAttribute), ldap.NewError(ldap.LDAPResultEntryAlreadyExists, errors.New("exists"))),
				)
			},
		},
		{
			Name:           "ShouldReturnOtherModifyErrorWithoutPlaceholderActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.AddAttribute), ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
				)
			},
			Err: "failed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': LDAP Result Code 50 \"Insufficient Access Rights\": denied",
		},
		{
			Name:           "ShouldReturnOtherModifyErrorWithoutPlaceholderRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Member:         "john",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"posixGroup"}
				config.Attributes.GroupMember = "memberUid"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					umModifyWithResult(m.client, umMemberChangeValue("memberUid", "john", ldap.AddAttribute), ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("no"))),
				)
			},
			Err: "failed to add user 'john' to group 'devs': LDAP Result Code 53 \"Unwilling To Perform\": no",
		},
		{
			Name:           "ShouldTreatEntryAlreadyExistsAsMemberWhenOwnDNAbsentRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.AddAttribute), ldap.NewError(ldap.LDAPResultEntryAlreadyExists, errors.New("exists"))),
				)
			},
		},
		{
			Name:           "ShouldReturnOtherModifyErrorWhenOwnDNAbsentRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.AddAttribute), ldap.NewError(ldap.LDAPResultInsufficientAccessRights, errors.New("denied"))),
				)
			},
			Err: "failed to add user 'cn=John Doe (IT),ou=users,dc=example,dc=com' to group 'devs': LDAP Result Code 50 \"Insufficient Access Rights\": denied",
		},
		{
			Name:           "ShouldRejectOwnDNAsUser",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Member:         "CN=devs,ou=groups,dc=example,dc=com",
			Expect: func(m *umMocks) {
				m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil)
			},
			Err: "failed to add user 'CN=devs,ou=groups,dc=example,dc=com' to group 'devs': user details are invalid: the distinguished name is the group's own distinguished name",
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

			management, ok := provider.Management.(umGroupMemberChanger)

			if !assert.True(t, ok) {
				return
			}

			member := tc.Member

			if member == "" {
				member = umUserDN
			}

			err := management.addUserToGroup(mocks.client, "devs", member)

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}
		})
	}
}

func TestLDAPUserManagementRemoveUserFromGroup(t *testing.T) {
	const groupDN = "cn=devs,ou=groups,dc=example,dc=com"

	testCases := []struct {
		Name           string
		Implementation string
		Setup          func(config *schema.AuthenticationBackendLDAP)
		Member         string
		Expect         func(m *umMocks)
		Err            string
		Logs           []string
	}{
		{
			Name:           "ShouldSwapInOwnDNWhenRemovingLastMemberOfGroupOfNames",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, umUserDN), nil),
					umModifyWithResult(m.client, umMemberSwap(groupDN, groupDN, umUserDN), nil),
				)
			},
		},
		{
			Name:           "ShouldSwapInOwnDNWhenRemovingLastMemberOfGroupOfUniqueNames",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"groupOfUniqueNames"}
				config.Attributes.GroupMember = "uniqueMember"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberReadFor(m.client, groupDN, "uniqueMember", umMembersFor(groupDN, "uniqueMember", umUserDN), nil),
					umModifyWithResult(m.client, umMemberSwapFor(groupDN, "uniqueMember", groupDN, umUserDN), nil),
				)
			},
		},
		{
			Name:           "ShouldDeleteOnlyWhenOwnDNAlreadyPresent",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, groupDN, umUserDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.DeleteAttribute), nil),
				)
			},
		},
		{
			Name:           "ShouldDeleteOnlyWhenOtherRealMembersRemain",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.DeleteAttribute), nil),
				)
			},
		},
		{
			Name:           "ShouldTreatOwnDNInDifferentCaseAsPlaceholder",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, "CN=DEVS,OU=GROUPS,DC=EXAMPLE,DC=COM", umUserDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.DeleteAttribute), nil),
				)
			},
		},
		{
			Name:           "ShouldNotModifyWhenUserIsNotMember",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, groupDN), nil),
				)
			},
		},
		{
			Name:           "ShouldRemoveLastMemberWithoutPlaceholderForPosixGroup",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Member:         "john",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"posixGroup"}
				config.Attributes.GroupMember = "memberUid"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					umSearch(m.client, &ldap.SearchRequest{
						BaseDN:       groupDN,
						Scope:        ldap.ScopeBaseObject,
						DerefAliases: ldap.NeverDerefAliases,
						Filter:       "(memberUid=john)",
						Attributes:   []string{"dn"},
					}, umEntries(groupDN), nil),
					umModifyWithResult(m.client, umMemberChangeValue("memberUid", "john", ldap.DeleteAttribute), nil),
				)
			},
		},
		{
			Name:           "ShouldRemoveLastMemberWithoutPlaceholderActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MembershipSearch(m.client, groupDN, m.MembershipResult(groupDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.DeleteAttribute), nil),
				)
			},
		},
		{
			Name:           "ShouldSwapInOwnDNWhenRemovingLastMemberOfGroupCreatedOutsideAuthelia",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries("cn=devs,ou=legacy,ou=groups,dc=example,dc=com"), nil),
					m.MemberRead(m.client, "cn=devs,ou=legacy,ou=groups,dc=example,dc=com", umMembers("cn=devs,ou=legacy,ou=groups,dc=example,dc=com", umUserDN), nil),
					umModifyWithResult(m.client, umMemberSwap("cn=devs,ou=legacy,ou=groups,dc=example,dc=com", "cn=devs,ou=legacy,ou=groups,dc=example,dc=com", umUserDN), nil),
				)
			},
		},
		{
			Name:           "ShouldRetryOnceWhenOwnDNWasAddedConcurrently",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, umUserDN), nil),
					umModifyWithResult(m.client, umMemberSwap(groupDN, groupDN, umUserDN), ldap.NewError(ldap.LDAPResultAttributeOrValueExists, errors.New("exists"))),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, groupDN, umUserDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.DeleteAttribute), nil),
				)
			},
		},
		{
			Name:           "ShouldReturnWhenUserWasRemovedConcurrently",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, umUserDN), nil),
					umModifyWithResult(m.client, umMemberSwap(groupDN, groupDN, umUserDN), ldap.NewError(ldap.LDAPResultNoSuchAttribute, errors.New("no such value"))),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, groupDN), nil),
				)
			},
		},
		{
			Name:           "ShouldReturnErrorWhenRetryFails",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, umUserDN), nil),
					umModifyWithResult(m.client, umMemberSwap(groupDN, groupDN, umUserDN), ldap.NewError(ldap.LDAPResultAttributeOrValueExists, errors.New("exists"))),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, umUserDN), nil),
					umModifyWithResult(m.client, umMemberSwap(groupDN, groupDN, umUserDN), ldap.NewError(ldap.LDAPResultAttributeOrValueExists, errors.New("exists"))),
				)
			},
			Err: "failed to remove user 'cn=John Doe (IT),ou=users,dc=example,dc=com' from group 'devs': LDAP Result Code 20 \"Attribute Or Value Exists\": exists",
		},
		{
			Name:           "ShouldNotRetryOtherSwapErrors",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, umUserDN), nil),
					umModifyWithResult(m.client, umMemberSwap(groupDN, groupDN, umUserDN), ldap.NewError(ldap.LDAPResultObjectClassViolation, errors.New("must have member"))),
				)
			},
			Err: "failed to remove user 'cn=John Doe (IT),ou=users,dc=example,dc=com' from group 'devs': LDAP Result Code 65 \"Object Class Violation\": must have member",
		},
		{
			Name:           "ShouldReturnErrorWhenMemberReadFails",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
				)
			},
			Err: "failed to check group membership for group 'cn=devs,ou=groups,dc=example,dc=com' on user 'cn=John Doe (IT),ou=users,dc=example,dc=com': error occurred searching for group 'cn=devs,ou=groups,dc=example,dc=com': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldSkipRemovalWhenGroupObjectMissing",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, nil, ldap.NewError(ldap.LDAPResultNoSuchObject, errors.New("no such object"))),
				)
			},
		},
		{
			Name:           "ShouldReturnErrorWhenMemberReadReturnsNoEntry",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, &ldap.SearchResult{}, nil),
				)
			},
			Err: "failed to check group membership for group 'cn=devs,ou=groups,dc=example,dc=com' on user 'cn=John Doe (IT),ou=users,dc=example,dc=com': error occurred searching for group 'cn=devs,ou=groups,dc=example,dc=com': the group entry was not returned",
		},
		{
			Name:           "ShouldReturnServerErrorWhenRemovalIsRefused",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Member:         "john",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"posixGroup"}
				config.Attributes.GroupMember = "memberUid"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					umSearch(m.client, &ldap.SearchRequest{
						BaseDN:       groupDN,
						Scope:        ldap.ScopeBaseObject,
						DerefAliases: ldap.NeverDerefAliases,
						Filter:       "(memberUid=john)",
						Attributes:   []string{"dn"},
					}, umEntries(groupDN), nil),
					umModifyWithResult(m.client, umMemberChangeValue("memberUid", "john", ldap.DeleteAttribute), ldap.NewError(ldap.LDAPResultObjectClassViolation, errors.New("must have member"))),
				)
			},
			Err: "failed to remove user 'john' from group 'devs': LDAP Result Code 65 \"Object Class Violation\": must have member",
		},
		{
			Name:           "ShouldReturnErrorWhenMembershipSearchFailsForPosixGroup",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Member:         "john",
			Setup: func(config *schema.AuthenticationBackendLDAP) {
				config.UserManagement.GroupObjectClasses = []string{"posixGroup"}
				config.Attributes.GroupMember = "memberUid"
			},
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					umSearch(m.client, &ldap.SearchRequest{
						BaseDN:       groupDN,
						Scope:        ldap.ScopeBaseObject,
						DerefAliases: ldap.NeverDerefAliases,
						Filter:       "(memberUid=john)",
						Attributes:   []string{"dn"},
					}, nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
				)
			},
			Err: "failed to check group membership for group 'cn=devs,ou=groups,dc=example,dc=com' on user 'john': error occurred searching for group 'cn=devs,ou=groups,dc=example,dc=com': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldReturnErrorWhenMembershipSearchFailsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MembershipSearch(m.client, groupDN, nil, ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom"))),
				)
			},
			Err: "failed to check group membership for group 'cn=devs,ou=groups,dc=example,dc=com' on user 'cn=John Doe (IT),ou=users,dc=example,dc=com': LDAP Result Code 1 \"Operations Error\": boom",
		},
		{
			Name:           "ShouldLogRemovalRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MemberRead(m.client, groupDN, umMembers(groupDN, umUserDN, umOtherMemberDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.DeleteAttribute), nil),
				)
			},
			Logs: []string{"Removed user from group 'devs'"},
		},
		{
			Name:           "ShouldNotLogRemovalActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil),
					m.MembershipSearch(m.client, groupDN, m.MembershipResult(groupDN), nil),
					umModifyWithResult(m.client, umMemberChangeFor(ldap.DeleteAttribute), nil),
				)
			},
			Logs: []string{},
		},
		{
			Name:           "ShouldRejectOwnDNAsUser",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Member:         groupDN,
			Expect: func(m *umMocks) {
				m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil)
			},
			Err: "failed to remove user 'cn=devs,ou=groups,dc=example,dc=com' from group 'devs': user details are invalid: the distinguished name is the group's own distinguished name",
		},
		{
			Name:           "ShouldRejectOwnDNAsUserActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Member:         groupDN,
			Expect: func(m *umMocks) {
				m.GroupDNSearch(m.client, "devs", umEntries(groupDN), nil)
			},
			Err: "failed to remove user from group 'devs': user details are invalid: the distinguished name is the group's own distinguished name",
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

			logger, hook := test.NewNullLogger()
			logger.SetLevel(logrus.DebugLevel)

			provider.log = logger

			if tc.Expect != nil {
				tc.Expect(mocks)
			}

			management, ok := provider.Management.(umGroupMemberChanger)

			if !assert.True(t, ok) {
				return
			}

			member := tc.Member

			if member == "" {
				member = umUserDN
			}

			err := management.removeUserFromGroup(mocks.client, member, "devs")

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}

			if tc.Logs != nil {
				messages := []string{}

				for _, entry := range hook.AllEntries() {
					if entry.Level <= logrus.DebugLevel {
						messages = append(messages, entry.Message)
					}
				}

				assert.Equal(t, tc.Logs, messages)
			}
		})
	}
}

func TestLDAPUserProviderManagementDelegation(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		NilManagement  bool
		Expect         func(m *umMocks)
		Have           func(provider *LDAPUserProvider) (any, error)
		Expected       any
		Err            string
	}{
		{
			Name:           "ShouldDelegateUpdateUserWithMaskRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.UpdateUserWithMask("john", nil, []string{AttributeMail})
			},
			Err: "userData and userData.UserDetails cannot be nil",
		},
		{
			Name:           "ShouldDelegateUpdateUserWithMaskActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.UpdateUserWithMask("john", nil, []string{AttributeMail})
			},
			Err: "userData and userData.UserDetails cannot be nil",
		},
		{
			Name:           "ShouldDelegateAddUserRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.AddUser(nil)
			},
			Err: "userData and userData.UserDetails cannot be nil",
		},
		{
			Name:           "ShouldDelegateAddUserActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.AddUser(nil)
			},
			Err: "userData and userData.UserDetails cannot be nil",
		},
		{
			Name:           "ShouldDelegateDeleteUserRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.DeleteUser("john")
			},
			Err: "unable to delete user 'john': pool exhausted",
		},
		{
			Name:           "ShouldDelegateDeleteUserActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.DeleteUser("john")
			},
			Err: "unable to delete user 'john': pool exhausted",
		},
		{
			Name:           "ShouldDelegateGetSupportedAttributesRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return reflect.DeepEqual(provider.GetSupportedAttributes(), provider.Management.GetSupportedAttributes()), nil
			},
			Expected: true,
		},
		{
			Name:           "ShouldDelegateGetSupportedAttributesActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return reflect.DeepEqual(provider.GetSupportedAttributes(), provider.Management.GetSupportedAttributes()), nil
			},
			Expected: true,
		},
		{
			Name:           "ShouldDelegateGetRequiredAttributesRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return provider.GetRequiredAttributes(), nil
			},
			Expected: []string{"username", "password", "family_name", "mail"},
		},
		{
			Name:           "ShouldDelegateGetRequiredAttributesActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return provider.GetRequiredAttributes(), nil
			},
			Expected: []string{"username", "password", "family_name", "mail"},
		},
		{
			Name:           "ShouldDelegateValidateUserDataRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.ValidateUserData(nil)
			},
			Err: "user data cannot be nil",
		},
		{
			Name:           "ShouldDelegateValidateUserDataActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.ValidateUserData(nil)
			},
			Err: "user data cannot be nil",
		},
		{
			Name:           "ShouldDelegateValidatePartialUpdateRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.ValidatePartialUpdate(nil, []string{AttributeMail})
			},
			Err: "user data cannot be nil",
		},
		{
			Name:           "ShouldDelegateValidatePartialUpdateActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.ValidatePartialUpdate(nil, []string{AttributeMail})
			},
			Err: "user data cannot be nil",
		},
		{
			Name:           "ShouldDelegateListGroupsRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(umGroupNames("admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Have: func(provider *LDAPUserProvider) (any, error) {
				return provider.ListGroups()
			},
			Expected: []string{"admins"},
		},
		{
			Name:           "ShouldDelegateListGroupsActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.ListGroupsSearch(umGroupNames("admins"), nil),
					m.ReleaseClient(m.client),
				)
			},
			Have: func(provider *LDAPUserProvider) (any, error) {
				return provider.ListGroups()
			},
			Expected: []string{"admins"},
		},
		{
			Name:           "ShouldReturnListGroupsErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Have: func(provider *LDAPUserProvider) (any, error) {
				return provider.ListGroups()
			},
			Expected: []string(nil),
			Err:      "unable to get LDAP client for listing groups: pool exhausted",
		},
		{
			Name:           "ShouldDelegateAddGroupRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.AddGroup("devs")
			},
			Err: "unable to get LDAP client for group creation: pool exhausted",
		},
		{
			Name:           "ShouldDelegateAddGroupActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.AddGroup("devs")
			},
			Err: "unable to get LDAP client for group creation: pool exhausted",
		},
		{
			Name:           "ShouldDelegateDeleteGroupRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", umGroupEntries("devs", "cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.DeleteGroup("devs")
			},
		},
		{
			Name:           "ShouldDelegateDeleteGroupActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				gomock.InOrder(
					m.GetClient(m.client),
					m.GroupSearch(m.client, "devs", umGroupEntries("devs", "cn=devs,ou=groups,dc=example,dc=com"), nil),
					umDel(m.client, &ldap.DelRequest{DN: "cn=devs,ou=groups,dc=example,dc=com"}, nil),
					m.ReleaseClient(m.client),
				)
			},
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.DeleteGroup("devs")
			},
		},
		{
			Name:           "ShouldWrapDeleteGroupErrorRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.DeleteGroup("devs")
			},
			Err: "unable to delete group 'devs': unable to get LDAP client for group deletion: pool exhausted",
		},
		{
			Name:           "ShouldWrapDeleteGroupErrorActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			Expect: func(m *umMocks) {
				m.GetClientError(errors.New("pool exhausted"))
			},
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.DeleteGroup("devs")
			},
			Err: "unable to delete group 'devs': unable to get LDAP client for group deletion: pool exhausted",
		},
		{
			Name:           "ShouldReturnUnsupportedErrorFromListGroupsWithoutManagement",
			Implementation: schema.LDAPImplementationRFC2307bis,
			NilManagement:  true,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return provider.ListGroups()
			},
			Expected: []string(nil),
			Err:      "user management is not configured for this provider",
		},
		{
			Name:           "ShouldReturnUnsupportedErrorFromAddGroupWithoutManagement",
			Implementation: schema.LDAPImplementationRFC2307bis,
			NilManagement:  true,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.AddGroup("devs")
			},
			Err: "user management is not configured for this provider",
		},
		{
			Name:           "ShouldReturnUnsupportedErrorFromDeleteGroupWithoutManagement",
			Implementation: schema.LDAPImplementationRFC2307bis,
			NilManagement:  true,
			Have: func(provider *LDAPUserProvider) (any, error) {
				return nil, provider.DeleteGroup("devs")
			},
			Err: "user management is not configured for this provider",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			provider := NewLDAPUserProviderWithFactory(newUMTestConfig(tc.Implementation), false, mocks.factory)

			if tc.NilManagement {
				provider.Management = nil
			}

			if tc.Expect != nil {
				tc.Expect(mocks)
			}

			actual, err := tc.Have(provider)

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}

			assert.Equal(t, tc.Expected, actual)
		})
	}
}

func TestLDAPUserProviderIsExtraAttribute(t *testing.T) {
	testCases := []struct {
		Name      string
		FieldName string
		Expected  bool
	}{
		{Name: "ShouldMatchConfiguredName", FieldName: "employee_number", Expected: true},
		{Name: "ShouldMatchKeyWhenNameUnset", FieldName: "isActive", Expected: true},
		{Name: "ShouldNotMatchKeyWhenNameSet", FieldName: "employeeNumber", Expected: false},
		{Name: "ShouldNotMatchUnknownField", FieldName: "unknown", Expected: false},
		{Name: "ShouldNotMatchStandardAttribute", FieldName: "mail", Expected: false},
		{Name: "ShouldNotMatchEmptyField", FieldName: "", Expected: false},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			provider := &LDAPUserProvider{config: newUMTestConfig(schema.LDAPImplementationRFC2307bis)}

			assert.Equal(t, tc.Expected, provider.IsExtraAttribute(tc.FieldName))
		})
	}
}

func TestBuildGroupDN(t *testing.T) {
	testCases := []struct {
		Name      string
		CreatedDN string
		GroupName string
		Expected  string
	}{
		{Name: "ShouldUseGroupsBaseDN", GroupName: "devs", Expected: "cn=devs,ou=groups,dc=example,dc=com"},
		{Name: "ShouldPrependCreatedGroupsDN", CreatedDN: "ou=created", GroupName: "devs", Expected: "cn=devs,ou=created,ou=groups,dc=example,dc=com"},
		{Name: "ShouldKeepInteriorSpace", GroupName: "my group", Expected: "cn=my group,ou=groups,dc=example,dc=com"},
		{Name: "ShouldEscapeSpecialCharacters", GroupName: `a,b+c"d\e<f>g;h=i`, Expected: `cn=a\,b\+c\"d\\e\<f\>g\;h=i,ou=groups,dc=example,dc=com`},
		{Name: "ShouldEscapeLeadingHash", GroupName: "#devs", Expected: "cn=\\#devs,ou=groups,dc=example,dc=com"},
		{Name: "ShouldEscapeLeadingAndTrailingSpace", GroupName: " devs ", Expected: "cn=\\ devs\\ ,ou=groups,dc=example,dc=com"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			config := newUMTestConfig(schema.LDAPImplementationRFC2307bis)
			config.UserManagement.CreatedGroupsDN = tc.CreatedDN

			provider := &LDAPUserProvider{config: config, groupsBaseDN: umGroupsBaseDN}

			assert.Equal(t, tc.Expected, provider.BuildGroupDN(tc.GroupName))
		})
	}
}

func TestGetGroupDN(t *testing.T) {
	testCases := []struct {
		Name           string
		Implementation string
		GroupName      string
		FilterName     string
		Result         *ldap.SearchResult
		SearchErr      error
		Expected       string
		Err            string
		ErrIs          error
	}{
		{
			Name:           "ShouldReturnFoundDNRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			GroupName:      "devs",
			FilterName:     "devs",
			Result:         umEntries("cn=devs,ou=groups,dc=example,dc=com"),
			Expected:       "cn=devs,ou=groups,dc=example,dc=com",
		},
		{
			Name:           "ShouldReturnFoundDNActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			GroupName:      "devs",
			FilterName:     "devs",
			Result:         umEntries("CN=devs,OU=groups,DC=example,DC=com"),
			Expected:       "CN=devs,OU=groups,DC=example,DC=com",
		},
		{
			Name:           "ShouldSearchGroupNameWithInteriorSpaceRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			GroupName:      "my group",
			FilterName:     "my group",
			Result:         umEntries("cn=my group,ou=groups,dc=example,dc=com"),
			Expected:       "cn=my group,ou=groups,dc=example,dc=com",
		},
		{
			Name:           "ShouldSearchGroupNameWithInteriorSpaceActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			GroupName:      "my group",
			FilterName:     "my group",
			Result:         umEntries("CN=my group,OU=groups,DC=example,DC=com"),
			Expected:       "CN=my group,OU=groups,DC=example,DC=com",
		},
		{
			Name:           "ShouldEscapeGroupNameInFilter",
			Implementation: schema.LDAPImplementationRFC2307bis,
			GroupName:      "dev(s)*\\",
			FilterName:     "dev\\28s\\29\\2a\\5c",
			Result:         umEntries("cn=dev(s)*\\5c,ou=groups,dc=example,dc=com"),
			Expected:       "cn=dev(s)*\\5c,ou=groups,dc=example,dc=com",
		},
		{
			Name:           "ShouldReturnFirstDNWhenMultipleFound",
			Implementation: schema.LDAPImplementationRFC2307bis,
			GroupName:      "devs",
			FilterName:     "devs",
			Result:         umEntries("cn=devs,ou=a,ou=groups,dc=example,dc=com", "cn=devs,ou=b,ou=groups,dc=example,dc=com"),
			Expected:       "cn=devs,ou=a,ou=groups,dc=example,dc=com",
		},
		{
			Name:           "ShouldReturnNotFoundRFC2307bis",
			Implementation: schema.LDAPImplementationRFC2307bis,
			GroupName:      "devs",
			FilterName:     "devs",
			Result:         umEntries(),
			Err:            "group 'devs' not found: group not found",
			ErrIs:          ErrGroupNotFound,
		},
		{
			Name:           "ShouldReturnNotFoundActiveDirectory",
			Implementation: schema.LDAPImplementationActiveDirectory,
			GroupName:      "devs",
			FilterName:     "devs",
			Result:         umEntries(),
			Err:            "group 'devs' not found: group not found",
			ErrIs:          ErrGroupNotFound,
		},
		{
			Name:           "ShouldWrapSearchError",
			Implementation: schema.LDAPImplementationRFC2307bis,
			GroupName:      "devs",
			FilterName:     "devs",
			SearchErr:      ldap.NewError(ldap.LDAPResultOperationsError, errors.New("boom")),
			Err:            "error searching for group 'devs': LDAP Result Code 1 \"Operations Error\": boom",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mocks := newUMMocks(ctrl, tc.Implementation)

			provider := NewLDAPUserProviderWithFactory(newUMTestConfig(tc.Implementation), false, mocks.factory)

			filter := umRFCGroupFilter

			if tc.Implementation == schema.LDAPImplementationActiveDirectory {
				filter = umADGroupFilter
			}

			mocks.GroupDNSearch(mocks.client, tc.FilterName, tc.Result, tc.SearchErr)

			actual, err := provider.getGroupDN(mocks.client, tc.GroupName, filter)

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}

			if tc.ErrIs != nil {
				assert.ErrorIs(t, err, tc.ErrIs)
			}

			assert.Equal(t, tc.Expected, actual)
		})
	}
}

func TestRFC2307bisGroupFilter(t *testing.T) {
	testCases := []struct {
		Name     string
		Have     []string
		Expected string
	}{
		{
			Name:     "ShouldReturnDefaultFilterForDefaults",
			Have:     []string{"groupOfNames"},
			Expected: umRFCGroupFilter,
		},
		{
			Name:     "ShouldReturnDefaultFilterForNil",
			Have:     nil,
			Expected: umRFCGroupFilter,
		},
		{
			Name:     "ShouldReturnDefaultFilterForEmpty",
			Have:     []string{},
			Expected: umRFCGroupFilter,
		},
		{
			Name:     "ShouldReturnDefaultFilterForOnlyTop",
			Have:     []string{"TOP"},
			Expected: umRFCGroupFilter,
		},
		{
			Name:     "ShouldReturnDefaultFilterForKnownClassWithAuxiliary",
			Have:     []string{"top", "auxThing", "GroupOfUniqueNames"},
			Expected: umRFCGroupFilter,
		},
		{
			Name:     "ShouldReturnDefaultFilterForPosixGroup",
			Have:     []string{"posixgroup", "auxThing"},
			Expected: umRFCGroupFilter,
		},
		{
			Name:     "ShouldIncludeSingleCustomClass",
			Have:     []string{"top", "customGroup"},
			Expected: umCustomGroupFilter,
		},
		{
			Name:     "ShouldRequireAllCustomClasses",
			Have:     []string{"customGroup", "auxThing"},
			Expected: "(|(objectClass=groupOfNames)(objectClass=groupOfUniqueNames)(objectClass=posixGroup)(&(objectClass=customGroup)(objectClass=auxThing)))",
		},
		{
			Name:     "ShouldEscapeCustomClass",
			Have:     []string{"custom(*)Group"},
			Expected: "(|(objectClass=groupOfNames)(objectClass=groupOfUniqueNames)(objectClass=posixGroup)(objectClass=custom\\28\\2a\\29Group))",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, rfc2307bisGroupFilter(tc.Have))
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
	umUserDN            = "cn=John Doe (IT),ou=users,dc=example,dc=com"
	umUserDNFilter      = "cn=John Doe \\28IT\\29,ou=users,dc=example,dc=com"
	umRFCNewUserDN      = "uid=john,ou=users,dc=example,dc=com"
	umADNewUserDN       = "cn=john,ou=users,dc=example,dc=com"
	umGroupsBaseDN      = "ou=groups,dc=example,dc=com"
	umUsersBaseDN       = "ou=users,dc=example,dc=com"
	umOtherMemberDN     = "uid=jane,ou=users,dc=example,dc=com"
	umReferralAddress   = "ldap://192.168.0.1"
	umUnicodeValue      = "\"\x00p\x00a\x00s\x00s\x00w\x00o\x00r\x00d\x00\"\x00"
	umRFCGroupFilter    = "(|(objectClass=groupOfNames)(objectClass=groupOfUniqueNames)(objectClass=posixGroup))"
	umADGroupFilter     = "(objectClass=group)"
	umCustomGroupFilter = "(|(objectClass=groupOfNames)(objectClass=groupOfUniqueNames)(objectClass=posixGroup)(objectClass=customGroup))"
	umOIDPolicyHints    = "1.2.840.113556.1.4.2239"
	umOIDPolicyHintsV1  = "1.2.840.113556.1.4.2066"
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
	return m.factory.EXPECT().GetClient(umClientOptions(umDefaultClientOptions(opts)...)).Return(client, nil)
}

func (m *umMocks) GetClientError(err error, opts ...LDAPClientFactoryOption) *gomock.Call {
	return m.factory.EXPECT().GetClient(umClientOptions(umDefaultClientOptions(opts)...)).Return(nil, err)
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

func (m *umMocks) GroupSearch(client *MockLDAPClient, filterName string, result *ldap.SearchResult, err error) *gomock.Call {
	request := umGroupDNSearch(m.implementation, filterName)
	request.Attributes = []string{"cn"}

	return umSearch(client, request, result, err)
}

func (m *umMocks) MemberUIDGroupsSearch(client *MockLDAPClient, result *ldap.SearchResult, err error) *gomock.Call {
	return umSearch(client, &ldap.SearchRequest{
		BaseDN:       umGroupsBaseDN,
		Scope:        ldap.ScopeWholeSubtree,
		DerefAliases: ldap.NeverDerefAliases,
		Filter:       "(memberUid=john)",
		Attributes:   []string{"cn"},
	}, result, err)
}

func (m *umMocks) MemberUIDMembershipSearch(client *MockLDAPClient, groupDN string, result *ldap.SearchResult, err error) *gomock.Call {
	return umSearch(client, &ldap.SearchRequest{
		BaseDN:       groupDN,
		Scope:        ldap.ScopeBaseObject,
		DerefAliases: ldap.NeverDerefAliases,
		Filter:       "(memberUid=john)",
		Attributes:   []string{"dn"},
	}, result, err)
}

func (m *umMocks) CurrentGroupsSearch(client *MockLDAPClient, result *ldap.SearchResult, err error) *gomock.Call {
	return m.CurrentGroupsSearchForDN(client, umUserDNFilter, result, err)
}

func (m *umMocks) CurrentGroupsSearchForDN(client *MockLDAPClient, filterDN string, result *ldap.SearchResult, err error) *gomock.Call {
	return umSearch(client, &ldap.SearchRequest{
		BaseDN:       umGroupsBaseDN,
		Scope:        ldap.ScopeWholeSubtree,
		DerefAliases: ldap.NeverDerefAliases,
		Filter:       "(member=" + filterDN + ")",
		Attributes:   []string{"cn"},
	}, result, err)
}

func (m *umMocks) MembershipSearch(client *MockLDAPClient, groupDN string, result *ldap.SearchResult, err error) *gomock.Call {
	return m.MembershipSearchForDN(client, groupDN, umUserDNFilter, result, err)
}

func (m *umMocks) MembershipSearchForDN(client *MockLDAPClient, groupDN, filterDN string, result *ldap.SearchResult, err error) *gomock.Call {
	return umSearch(client, &ldap.SearchRequest{
		BaseDN:       groupDN,
		Scope:        ldap.ScopeBaseObject,
		DerefAliases: ldap.NeverDerefAliases,
		Filter:       "(member=" + filterDN + ")",
		Attributes:   []string{"dn"},
	}, result, err)
}

func (m *umMocks) UniquenessSearch(client *MockLDAPClient, terms string, result *ldap.SearchResult, err error) *gomock.Call {
	return umSearch(client, m.UniquenessRequest(terms), result, err)
}

func (m *umMocks) UniquenessRequest(terms string) *ldap.SearchRequest {
	filter := "(|(objectClass=person)(objectClass=posixAccount))"

	if m.implementation == schema.LDAPImplementationActiveDirectory {
		filter = "(&(objectCategory=person)(objectClass=user))"
	}

	return &ldap.SearchRequest{
		BaseDN:       umUsersBaseDN,
		Scope:        ldap.ScopeWholeSubtree,
		DerefAliases: ldap.NeverDerefAliases,
		Filter:       "(&" + filter + "(|" + terms + "))",
		Attributes:   []string{"dn"},
	}
}

func (m *umMocks) AddUserUniquenessSearch(client *MockLDAPClient) *gomock.Call {
	return m.AddUserUniquenessSearchFor(client, "john")
}

func (m *umMocks) AddUserUniquenessSearchFor(client *MockLDAPClient, username string) *gomock.Call {
	return m.UniquenessSearch(client, m.AddUserUniquenessTerms(username, "john@example.com"), &ldap.SearchResult{}, nil)
}

func (m *umMocks) AddUserUniquenessTerms(username, mail string) string {
	attribute := m.UsernameAttribute()

	return "(" + attribute + "=" + username + ")(mail=" + mail + ")(mail=" + username + ")(" + attribute + "=" + mail + ")"
}

func (m *umMocks) MailUniquenessTerms(mail string) string {
	return "(mail=" + mail + ")(" + m.UsernameAttribute() + "=" + mail + ")"
}

func (m *umMocks) UsernameAttribute() string {
	if m.implementation == schema.LDAPImplementationActiveDirectory {
		return "sAMAccountName"
	}

	return "uid"
}

func (m *umMocks) MemberRead(client *MockLDAPClient, groupDN string, result *ldap.SearchResult, err error) *gomock.Call {
	return m.MemberReadFor(client, groupDN, "member", result, err)
}

func (m *umMocks) MemberReadFor(client *MockLDAPClient, groupDN, attribute string, result *ldap.SearchResult, err error) *gomock.Call {
	return umSearch(client, &ldap.SearchRequest{
		BaseDN:       groupDN,
		Scope:        ldap.ScopeBaseObject,
		DerefAliases: ldap.NeverDerefAliases,
		Filter:       "(objectClass=*)",
		Attributes:   []string{attribute},
	}, result, err)
}

func umMembers(groupDN string, members ...string) *ldap.SearchResult {
	return umMembersFor(groupDN, "member", members...)
}

func umMembersFor(groupDN, attribute string, members ...string) *ldap.SearchResult {
	return &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(groupDN, map[string][]string{attribute: members})}}
}

func umMemberSwap(groupDN, add, del string) *ldap.ModifyRequest {
	return umMemberSwapFor(groupDN, "member", add, del)
}

func umMemberSwapFor(groupDN, attribute, add, del string) *ldap.ModifyRequest {
	return &ldap.ModifyRequest{DN: groupDN, Changes: []ldap.Change{
		{Operation: ldap.AddAttribute, Modification: ldap.PartialAttribute{Type: attribute, Vals: []string{add}}},
		{Operation: ldap.DeleteAttribute, Modification: ldap.PartialAttribute{Type: attribute, Vals: []string{del}}},
	}}
}

func umMemberChangeFor(operation uint) *ldap.ModifyRequest {
	return umMemberChangeValue("member", umUserDN, operation)
}

func umMemberChangeValue(attribute, value string, operation uint) *ldap.ModifyRequest {
	return &ldap.ModifyRequest{DN: "cn=devs,ou=groups,dc=example,dc=com", Changes: []ldap.Change{{Operation: operation, Modification: ldap.PartialAttribute{Type: attribute, Vals: []string{value}}}}}
}

type umGroupsUpdater interface {
	AddGroup(groupName string) error
	UpdateUserGroups(username string, groups []string) error
}

type umGroupMemberChanger interface {
	addUserToGroup(client LDAPExtendedClient, groupName, member string) error
	removeUserFromGroup(client LDAPExtendedClient, member, groupName string) error
}

func (m *umMocks) MembershipResult(groupDN string) *ldap.SearchResult {
	return &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(groupDN, nil)}}
}

func (m *umMocks) NonMembershipResult() *ldap.SearchResult {
	return &ldap.SearchResult{}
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
		Scope:        ldap.ScopeWholeSubtree,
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
			{Type: "member", Vals: []string{dn}},
		}}
	}
}

func umMemberChange(operation uint) []ldap.Change {
	return []ldap.Change{{Operation: operation, Modification: ldap.PartialAttribute{Type: "member", Vals: []string{umUserDN}}}}
}

func umExpectModify(changes []ldap.Change, err error) func(m *umMocks) {
	return func(m *umMocks) {
		calls := []any{m.GetClient(m.client), m.UserSearch(m.client)}

		for _, change := range changes {
			if change.Modification.Type == "mail" && len(change.Modification.Vals) != 0 {
				calls = append(calls, m.UniquenessSearch(m.client, m.MailUniquenessTerms(change.Modification.Vals[0]), &ldap.SearchResult{}, nil))

				break
			}
		}

		calls = append(calls, umModifyWithResult(m.client, &ldap.ModifyRequest{DN: umUserDN, Changes: changes}, err), m.ReleaseClient(m.client))

		gomock.InOrder(calls...)
	}
}

func umExpectAddUserRejected(m *umMocks) {
	gomock.InOrder(
		m.GetClient(m.client),
		m.ReleaseClient(m.client),
	)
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

func umReplaceEmpty(attr string) ldap.Change {
	return ldap.Change{Operation: ldap.ReplaceAttribute, Modification: ldap.PartialAttribute{Type: attr, Vals: []string{}}}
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

func umEmptyExtraConfig(implementation string) *schema.AuthenticationBackendLDAP {
	config := newUMTestConfig(implementation)

	config.Attributes.Extra["title"] = schema.AuthenticationBackendLDAPAttributesAttribute{AuthenticationBackendExtraAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeString}}

	return config
}

func umEmptyExtraUserResult(implementation string) *ldap.SearchResult {
	attribute := "uid"

	if implementation == schema.LDAPImplementationActiveDirectory {
		attribute = "sAMAccountName"
	}

	return &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(umUserDN, map[string][]string{attribute: {"john"}, "mail": {"john@example.com"}, "displayName": {"John Doe"}, "employeeNumber": {"7"}, "title": {""}})}}
}

func umGroupDNSearch(implementation, filterName string) *ldap.SearchRequest {
	filter := umRFCGroupFilter

	if implementation == schema.LDAPImplementationActiveDirectory {
		filter = umADGroupFilter
	}

	return umGroupDNSearchFor(filter, filterName)
}

func umGroupDNSearchFor(filter, filterName string) *ldap.SearchRequest {
	return &ldap.SearchRequest{
		BaseDN:       umGroupsBaseDN,
		Scope:        ldap.ScopeWholeSubtree,
		DerefAliases: ldap.NeverDerefAliases,
		SizeLimit:    1,
		Filter:       "(&" + filter + "(cn=" + filterName + "))",
		Attributes:   []string{"dn"},
	}
}

func umGroupSearchFor(filter, filterName string) *ldap.SearchRequest {
	request := umGroupDNSearchFor(filter, filterName)
	request.Attributes = []string{"cn"}

	return request
}

func umGroupEntries(name string, dns ...string) *ldap.SearchResult {
	result := &ldap.SearchResult{}

	for _, dn := range dns {
		result.Entries = append(result.Entries, ldap.NewEntry(dn, map[string][]string{"cn": {name}}))
	}

	return result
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
		return &ldap.AddRequest{DN: "cn=john,ou=users,dc=example,dc=com", Attributes: append([]ldap.Attribute{
			{Type: "objectClass", Vals: []string{"top", "person", "organizationalPerson", "user"}},
			{Type: "cn", Vals: []string{"john"}},
			{Type: "sAMAccountName", Vals: []string{"john"}},
			{Type: "sn", Vals: []string{"Doe"}},
			{Type: "userAccountControl", Vals: []string{"514"}},
			{Type: "mail", Vals: []string{"john@example.com"}},
		}, extra...)}
	default:
		attributes := []ldap.Attribute{
			{Type: "objectClass", Vals: []string{"top", "inetOrgPerson"}},
			{Type: "cn", Vals: []string{"Doe"}},
			{Type: "sn", Vals: []string{"Doe"}},
			{Type: "mail", Vals: []string{"john@example.com"}},
		}

		attributes = append(attributes, extra...)

		return &ldap.AddRequest{DN: "uid=john,ou=users,dc=example,dc=com", Attributes: append(attributes, ldap.Attribute{Type: "displayName", Vals: []string{"Doe"}})}
	}
}

func umExpectAddUser(request *ldap.AddRequest) func(m *umMocks) {
	return umExpectAddUserFor(request, "john")
}

func umExpectAddUserFor(request *ldap.AddRequest, username string) func(m *umMocks) {
	return func(m *umMocks) {
		if m.implementation == schema.LDAPImplementationActiveDirectory {
			m.client.EXPECT().Discovery().Return(LDAPDiscovery{}).AnyTimes()

			gomock.InOrder(
				m.GetClient(m.client),
				m.AddUserUniquenessSearchFor(m.client, username),
				umAdd(m.client, request, nil),
				umSetUnicodePwd(m.client, request.DN, nil, nil),
				umEnableAccount(m.client, request.DN, nil),
				m.ReleaseClient(m.client),
			)

			return
		}

		m.client.EXPECT().Discovery().Return(LDAPDiscovery{Extensions: LDAPDiscoveryExtensions{PwdModify: true}}).AnyTimes()

		gomock.InOrder(
			m.GetClient(m.client),
			m.AddUserUniquenessSearchFor(m.client, username),
			umAdd(m.client, request, nil),
			umPasswordModify(m.client, request.DN, nil),
			m.ReleaseClient(m.client),
		)
	}
}

func umSetUnicodePwd(client *MockLDAPClient, dn string, controls []ldap.Control, err error) *gomock.Call {
	return umModifyWithResult(client, &ldap.ModifyRequest{DN: dn, Changes: []ldap.Change{umReplace("unicodePwd", umUnicodeValue)}, Controls: controls}, err)
}

func umEnableAccount(client *MockLDAPClient, dn string, err error) *gomock.Call {
	return umModifyWithResult(client, &ldap.ModifyRequest{DN: dn, Changes: []ldap.Change{umReplace("userAccountControl", "512")}}, err)
}

func umPasswordModify(client *MockLDAPClient, dn string, err error) *gomock.Call {
	return client.EXPECT().PasswordModify(umEqual(ldap.NewPasswordModifyRequest(dn, "", "password"))).Return(&ldap.PasswordModifyResult{}, err)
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
		config.UserManagement.CreatedUsersRDNAttribute = "cn"
		config.UserManagement.UserObjectClasses = []string{"top", "person", "organizationalPerson", "user"}
		config.UserManagement.GroupObjectClasses = []string{"top", "group"}
	}

	return config
}

func umMemberUIDSetup(config *schema.AuthenticationBackendLDAP) {
	config.GroupsFilter = "(memberUid={username})"
	config.Attributes.GroupMember = "memberUid"
	config.UserManagement.GroupObjectClasses = []string{"posixGroup"}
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

func umDefaultClientOptions(opts []LDAPClientFactoryOption) []LDAPClientFactoryOption {
	if len(opts) == 0 {
		return []LDAPClientFactoryOption{WithPermitUnauthenticatedBind(true)}
	}

	return opts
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

const umListUserJaneDN = "cn=Jane Doe,ou=users,dc=example,dc=com"

func (m *umMocks) ListUsersSearch(client *MockLDAPClient, filter string, result *ldap.SearchResult, err error) *gomock.Call {
	return client.EXPECT().SearchWithPaging(umEqualUnorderedTail(m.ListUsersRequest(filter), 3), uint32(500)).Return(result, err)
}

func (m *umMocks) ListUsersRequest(filter string, extra ...string) *ldap.SearchRequest {
	username := "uid"

	if m.implementation == schema.LDAPImplementationActiveDirectory {
		username = "sAMAccountName"
	}

	return &ldap.SearchRequest{
		BaseDN:       umUsersBaseDN,
		Scope:        ldap.ScopeWholeSubtree,
		DerefAliases: ldap.NeverDerefAliases,
		Filter:       filter,
		Attributes: append([]string{
			username, "mail", "displayName", "memberOf", "givenName", "middleName", "sn", "nickname", "gender", "birthDate", "website", "profile", "picture",
			"zoneinfo", "preferredLanguage", "telephoneNumber", "phoneExtension", "street", "l", "st", "postalCode", "c",
		}, append(extra, "employeeNumber", "isActive", "memberRoles")...),
	}
}

func (m *umMocks) GetUserRequest(filter string) *ldap.SearchRequest {
	request := m.ListUsersRequest(filter, "title")

	request.SizeLimit = 1

	return request
}

func (m *umMocks) ListUsersResult() *ldap.SearchResult {
	username := "uid"

	if m.implementation == schema.LDAPImplementationActiveDirectory {
		username = "sAMAccountName"
	}

	return &ldap.SearchResult{Entries: []*ldap.Entry{
		ldap.NewEntry(umUserDN, map[string][]string{username: {"john"}, "mail": {"john@example.com"}, "displayName": {"John Doe"}}),
		ldap.NewEntry(umListUserJaneDN, map[string][]string{username: {"jane"}, "mail": {"jane@example.com"}, "displayName": {"Jane Doe"}, "memberOf": {"CN=DEV,OU=GROUPS,DC=EXAMPLE,DC=COM"}}),
	}}
}

func umListUsersExpected(john, jane []string) []UserDetailsExtended {
	return []UserDetailsExtended{
		{UserDetails: &UserDetails{Username: "john", DisplayName: "John Doe", Emails: []string{"john@example.com"}, Groups: john}, Extra: map[string]any{"roles": []any{}}},
		{UserDetails: &UserDetails{Username: "jane", DisplayName: "Jane Doe", Emails: []string{"jane@example.com"}, Groups: jane}, Extra: map[string]any{"roles": []any{}}},
	}
}

func umListGroupsSearch(client *MockLDAPClient, filter string, attributes []string, result *ldap.SearchResult, err error) *gomock.Call {
	return client.EXPECT().SearchWithPaging(umEqual(&ldap.SearchRequest{
		BaseDN:       umGroupsBaseDN,
		Scope:        ldap.ScopeWholeSubtree,
		DerefAliases: ldap.NeverDerefAliases,
		Filter:       filter,
		Attributes:   attributes,
	}), uint32(500)).Return(result, err)
}

func umListGroupsResult(groups map[string]map[string][]string, order ...string) *ldap.SearchResult {
	result := &ldap.SearchResult{}

	for _, name := range order {
		attributes := map[string][]string{"cn": {name}}

		for attribute, values := range groups[name] {
			attributes[attribute] = values
		}

		dn := "cn=" + name + "," + umGroupsBaseDN

		if name == "" {
			dn = "cn=unnamed," + umGroupsBaseDN
		}

		result.Entries = append(result.Entries, ldap.NewEntry(dn, attributes))
	}

	return result
}

func umEveryAttributeEntry(implementation string) *ldap.Entry {
	username := "uid"

	if implementation == schema.LDAPImplementationActiveDirectory {
		username = "sAMAccountName"
	}

	return ldap.NewEntry(umUserDN, map[string][]string{
		username:            {"john"},
		"mail":              {"john@example.com", "john.doe@example.com"},
		"displayName":       {"John Doe"},
		"memberOf":          {"CN=Admins," + umGroupsBaseDN},
		"givenName":         {"John"},
		"middleName":        {"Jacob"},
		"sn":                {"Doe"},
		"nickname":          {"Johnny"},
		"gender":            {"male"},
		"birthDate":         {"1970-01-01"},
		"website":           {"https://www.example.com"},
		"profile":           {"https://profile.example.com/john"},
		"picture":           {"https://picture.example.com/john.png"},
		"zoneinfo":          {"Australia/Melbourne"},
		"preferredLanguage": {"en-AU"},
		"telephoneNumber":   {"+61 400 000 000"},
		"phoneExtension":    {"123"},
		"street":            {"1 Example Street"},
		"l":                 {"Melbourne"},
		"st":                {"Victoria"},
		"postalCode":        {"3000"},
		"c":                 {"AU"},
		"employeeNumber":    {"7"},
		"isActive":          {"TRUE"},
		"memberRoles":       {"reader", "writer"},
	})
}

func umEveryAttributeDetails(groups []string) *UserDetailsExtended {
	locale := language.MustParse("en-AU")

	return &UserDetailsExtended{
		GivenName:      "John",
		FamilyName:     "Doe",
		MiddleName:     "Jacob",
		Nickname:       "Johnny",
		Profile:        umURL("https://profile.example.com/john"),
		Picture:        umURL("https://picture.example.com/john.png"),
		Website:        umURL("https://www.example.com"),
		Gender:         "male",
		Birthdate:      "1970-01-01",
		ZoneInfo:       "Australia/Melbourne",
		Locale:         &locale,
		PhoneNumber:    "+61 400 000 000",
		PhoneExtension: "123",
		Address: &UserDetailsAddress{
			StreetAddress: "1 Example Street",
			Locality:      "Melbourne",
			Region:        "Victoria",
			PostalCode:    "3000",
			Country:       "AU",
		},
		UserDetails: &UserDetails{
			Username:    "john",
			DisplayName: "John Doe",
			Emails:      []string{"john@example.com", "john.doe@example.com"},
			Groups:      groups,
		},
		Extra: map[string]any{"employee_number": float64(7), "isActive": true, "roles": []any{"reader", "writer"}},
	}
}

type umEqualUnorderedTailMatcher struct {
	expected *ldap.SearchRequest
	tail     int
}

func umEqualUnorderedTail(expected *ldap.SearchRequest, tail int) gomock.Matcher {
	return &umEqualUnorderedTailMatcher{expected: expected, tail: tail}
}

func (m *umEqualUnorderedTailMatcher) Matches(x any) bool {
	request, ok := x.(*ldap.SearchRequest)
	if !ok {
		return false
	}

	return reflect.DeepEqual(umSortAttributesTail(m.expected, m.tail), umSortAttributesTail(request, m.tail))
}

func (m *umEqualUnorderedTailMatcher) String() string {
	return umFormat(m.expected)
}

func (m *umEqualUnorderedTailMatcher) Got(got any) string {
	return umFormat(got)
}

func umSortAttributesTail(request *ldap.SearchRequest, tail int) *ldap.SearchRequest {
	c := *request

	c.Attributes = append([]string(nil), request.Attributes...)

	if len(c.Attributes) >= tail {
		sort.Strings(c.Attributes[len(c.Attributes)-tail:])
	}

	return &c
}

func umPerUserGroupsSearch(client *MockLDAPClient, filter string, result *ldap.SearchResult, err error) *gomock.Call {
	return umSearch(client, &ldap.SearchRequest{
		BaseDN:       umGroupsBaseDN,
		Scope:        ldap.ScopeWholeSubtree,
		DerefAliases: ldap.NeverDerefAliases,
		Filter:       filter,
		Attributes:   []string{"cn"},
	}, result, err)
}
