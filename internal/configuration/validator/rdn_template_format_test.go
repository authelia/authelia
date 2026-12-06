// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestRDNTemplateFormats(t *testing.T) {
	testCases := []struct {
		Name      string
		Attribute string
		Format    string
		Required  []string
		Expected  string
		Err       string
	}{
		{
			Name:      "ShouldRenderGivenAndFamilyName",
			Attribute: "cn",
			Format:    "[[ .given_name ]] [[ .family_name ]]",
			Required:  []string{"given_name"},
			Expected:  "cn=John Doe",
		},
		{
			Name:      "ShouldRenderUsername",
			Attribute: "uid",
			Format:    "[[ .username ]]",
			Expected:  "uid=JDoe",
		},
		{
			Name:      "ShouldRenderMail",
			Attribute: "cn",
			Format:    "[[ .mail ]]",
			Expected:  "cn=john.doe@example.com",
		},
		{
			Name:      "ShouldRenderMiddleName",
			Attribute: "cn",
			Format:    "[[ .given_name ]] [[ .middle_name ]] [[ .family_name ]]",
			Required:  []string{"given_name", "middle_name"},
			Expected:  "cn=John Q Doe",
		},
		{
			Name:      "ShouldRenderDottedFormat",
			Attribute: "uid",
			Format:    "[[ .given_name ]].[[ .family_name ]]",
			Required:  []string{"given_name"},
			Expected:  "uid=John.Doe",
		},
		{
			Name:      "ShouldRenderDisplayName",
			Attribute: "cn",
			Format:    "[[ .display_name ]]",
			Required:  []string{"display_name"},
			Expected:  "cn=John Doe",
		},
		{
			Name:      "ShouldRenderCommonName",
			Attribute: "cn",
			Format:    "[[ .common_name ]]",
			Required:  []string{"common_name"},
			Expected:  "cn=John Q Doe",
		},
		{
			Name:      "ShouldRenderCondition",
			Attribute: "cn",
			Format:    "[[ if .nickname ]][[ .nickname ]][[ else ]][[ .given_name ]][[ end ]]",
			Required:  []string{"nickname", "given_name"},
			Expected:  "cn=Johnny",
		},
		{
			Name:      "ShouldRenderAddressField",
			Attribute: "l",
			Format:    "[[ .locality ]]",
			Required:  []string{"locality"},
			Expected:  "l=San Francisco",
		},
		{
			Name:      "ShouldRejectLowerFunction",
			Attribute: "uid",
			Format:    "[[ .username | lower ]]",
			Err:       "authentication_backend: ldap: user_management: option 'created_users_rdn_format' is invalid: template: rdn:1: function \"lower\" not defined",
		},
		{
			Name:      "ShouldRejectFullName",
			Attribute: "cn",
			Format:    "[[ .full_name ]]",
			Required:  []string{"full_name"},
			Err:       "authentication_backend: ldap: user_management: option 'created_users_rdn_format' references field 'full_name' which is not a supported attribute: ensure the attribute is mapped in the LDAP configuration",
		},
		{
			Name:      "ShouldRejectEmails",
			Attribute: "cn",
			Format:    "[[ index .emails 0 ]]",
			Err:       "authentication_backend: ldap: user_management: option 'created_users_rdn_format' references field 'emails' which is not a supported attribute: ensure the attribute is mapped in the LDAP configuration",
		},
		{
			Name:      "ShouldRejectPrefixedAddressField",
			Attribute: "l",
			Format:    "[[ .address.locality ]]",
			Err:       "authentication_backend: ldap: user_management: option 'created_users_rdn_format' references field 'address.locality' which is not a supported attribute: ensure the attribute is mapped in the LDAP configuration",
		},
		{
			Name:      "ShouldRejectFieldNotRequired",
			Attribute: "cn",
			Format:    "[[ .nickname ]]",
			Err:       "authentication_backend: ldap: user_management: option 'created_users_rdn_format' references field 'nickname' which is not a required attribute: add it to the option 'required_attributes'",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			config := &schema.Configuration{
				AuthenticationBackend: schema.AuthenticationBackend{
					LDAP: &schema.AuthenticationBackendLDAP{
						Implementation: schema.LDAPImplementationRFC2307bis,
						Attributes:     newRDNTemplateTestAttributes(),
						UserManagement: schema.AuthenticationBackendLDAPUserManagement{
							CreatedUsersRDNFormat:    tc.Format,
							CreatedUsersRDNAttribute: tc.Attribute,
							RequiredAttributes:       tc.Required,
						},
					},
				},
			}

			validator := schema.NewStructValidator()

			validateLDAPAuthenticationBackendUserManagementRDNTemplate(config, validator)

			if tc.Err != "" {
				require.Len(t, validator.Errors(), 1)
				assert.EqualError(t, validator.Errors()[0], tc.Err)
				assert.Len(t, validator.Warnings(), 0)

				return
			}

			assert.Len(t, validator.Errors(), 0)
			assert.Len(t, validator.Warnings(), 0)

			provider := authentication.NewLDAPUserProviderWithFactory(config.AuthenticationBackend.LDAP, false, nil)

			actual, err := provider.BuildRDNFromTemplate(newRDNTemplateTestUser())

			require.NoError(t, err)
			assert.Equal(t, tc.Expected, actual)
			assert.NotContains(t, actual, "no value")
		})
	}
}

func newRDNTemplateTestUser() *authentication.UserDetailsExtended {
	return &authentication.UserDetailsExtended{
		UserDetails: &authentication.UserDetails{
			Username:    "JDoe",
			DisplayName: "John Doe",
			Emails:      []string{"john.doe@example.com"},
		},
		Password:    "password",
		GivenName:   "John",
		MiddleName:  "Q",
		FamilyName:  "Doe",
		CommonName:  "John Q Doe",
		Nickname:    "Johnny",
		PhoneNumber: "+1-555-0123",
		Address: &authentication.UserDetailsAddress{
			StreetAddress: "123 Main St",
			Locality:      "San Francisco",
			Region:        "CA",
		},
	}
}
