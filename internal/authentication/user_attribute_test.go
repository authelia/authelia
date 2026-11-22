// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/language"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestUserAttributes(t *testing.T) {
	testCases := []struct {
		Name     string
		Address  bool
		Maskable bool
		File     bool
		LDAP     bool
		Mapping  string
		Value    string
		Metadata *UserManagementAttributeMetadata
	}{
		{Name: AttributeUsername, File: true, LDAP: true, Mapping: "uid", Value: "john", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "Username"}},
		{Name: AttributePassword, File: true, LDAP: true, Metadata: &UserManagementAttributeMetadata{Type: Password, Label: "Password"}},
		{Name: AttributeGroups, Maskable: true, Metadata: &UserManagementAttributeMetadata{Type: Groups, Multiple: true, Label: "Groups"}},
		{Name: AttributeDisplayName, Maskable: true, File: true, LDAP: true, Mapping: "displayName", Value: "John Doe", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "Display Name"}},
		{Name: AttributeGivenName, Maskable: true, File: true, LDAP: true, Mapping: "givenName", Value: "John", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "First Name"}},
		{Name: AttributeFamilyName, Maskable: true, File: true, LDAP: true, Mapping: "sn", Value: "Doe", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "Last Name"}},
		{Name: AttributeMiddleName, Maskable: true, File: true, LDAP: true, Mapping: "middleName", Value: "Q", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "Middle Name"}},
		{Name: AttributeNickname, Maskable: true, File: true, LDAP: true, Mapping: "nickname", Value: "Johnny", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "Nickname"}},
		{Name: AttributeCommonName, Maskable: true, LDAP: true, Value: "John Q Doe"},
		{Name: AttributeGender, Maskable: true, File: true, LDAP: true, Mapping: "gender", Value: "male", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "Gender"}},
		{Name: AttributeBirthdate, Maskable: true, File: true, LDAP: true, Mapping: "birthDate", Value: "1990-01-01", Metadata: &UserManagementAttributeMetadata{Type: Date, Label: "Birthdate"}},
		{Name: AttributeWebsite, Maskable: true, File: true, LDAP: true, Mapping: "website", Value: "https://example.com/website", Metadata: &UserManagementAttributeMetadata{Type: URL, Label: "Website"}},
		{Name: AttributeProfile, Maskable: true, File: true, LDAP: true, Mapping: "profile", Value: "https://example.com/profile", Metadata: &UserManagementAttributeMetadata{Type: URL, Label: "Profile"}},
		{Name: AttributePicture, Maskable: true, File: true, LDAP: true, Mapping: "picture", Value: "https://example.com/picture", Metadata: &UserManagementAttributeMetadata{Type: URL, Label: "Picture"}},
		{Name: AttributeZoneInfo, Maskable: true, File: true, LDAP: true, Mapping: "zoneinfo", Value: "Europe/Paris", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "Timezone"}},
		{Name: AttributeLocale, Maskable: true, File: true, LDAP: true, Mapping: "preferredLanguage", Value: "fr-FR", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "Locale"}},
		{Name: AttributePhoneNumber, Maskable: true, File: true, LDAP: true, Mapping: "telephoneNumber", Value: "+1-555-0100", Metadata: &UserManagementAttributeMetadata{Type: Telephone, Label: "Phone"}},
		{Name: AttributePhoneExtension, Maskable: true, File: true, LDAP: true, Mapping: "phoneExtension", Value: "123", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "Phone Ext."}},
		{Name: AttributeMail, Maskable: true, File: true, LDAP: true, Mapping: "mail", Value: "john@example.com", Metadata: &UserManagementAttributeMetadata{Type: Email, Label: "Email"}},
		{Name: AttributeAddressStreetAddress, Address: true, Maskable: true, File: true, LDAP: true, Mapping: "street", Value: "1 Main St", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "Street"}},
		{Name: AttributeAddressLocality, Address: true, Maskable: true, File: true, LDAP: true, Mapping: "l", Value: "Springfield", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "City"}},
		{Name: AttributeAddressRegion, Address: true, Maskable: true, File: true, LDAP: true, Mapping: "st", Value: "IL", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "State"}},
		{Name: AttributeAddressPostalCode, Address: true, Maskable: true, File: true, LDAP: true, Mapping: "postalCode", Value: "62701", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "Zip"}},
		{Name: AttributeAddressCountry, Address: true, Maskable: true, File: true, LDAP: true, Mapping: "c", Value: "US", Metadata: &UserManagementAttributeMetadata{Type: Text, Label: "Country"}},
	}

	require.Len(t, UserAttributes, len(testCases))

	config := newUMTestConfig(schema.LDAPImplementationRFC2307bis)
	user := newUserAttributeTestUser(t)

	ldapValues := (&ldapUserManagement{provider: &LDAPUserProvider{config: config}}).buildAttributeValueMap(user)
	fileValues := (&FileUserManagement{}).buildAttributeValueMap(user)

	for i, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			attribute := UserAttributes[i]

			assert.Equal(t, tc.Name, attribute.Name)
			assert.Equal(t, tc.Address, attribute.Address)
			assert.Equal(t, tc.Maskable, attribute.Maskable)
			assert.Equal(t, tc.File, attribute.RequiredFile)
			assert.Equal(t, tc.LDAP, attribute.RequiredLDAP)
			assert.Equal(t, tc.Metadata, attribute.Metadata)

			if tc.Mapping == "" {
				assert.Nil(t, attribute.MappingLDAP)
			} else {
				require.NotNil(t, attribute.MappingLDAP)
				assert.Equal(t, tc.Mapping, attribute.MappingLDAP(&config.Attributes))
			}

			if tc.Value == "" {
				assert.Nil(t, attribute.Value)
			} else {
				require.NotNil(t, attribute.Value)
				assert.Equal(t, tc.Value, attribute.Value(user))
				assert.Equal(t, "", attribute.Value(&UserDetailsExtended{}))
			}

			if tc.LDAP {
				assert.Contains(t, ldapValues, tc.Name)
				assert.NotEmpty(t, ldapValues[tc.Name])
			}

			if tc.File {
				assert.Contains(t, fileValues, tc.Name)
				assert.NotEmpty(t, fileValues[tc.Name])
			}
		})
	}
}

func TestUserAttributeIsMappedLDAP(t *testing.T) {
	testCases := []struct {
		Name       string
		Attribute  string
		Attributes schema.AuthenticationBackendLDAPAttributes
		Expected   bool
	}{
		{Name: "ShouldBeMappedWhenConfigured", Attribute: AttributeMail, Attributes: schema.AuthenticationBackendLDAPAttributes{Mail: "mail"}, Expected: true},
		{Name: "ShouldNotBeMappedWhenNotConfigured", Attribute: AttributeMail, Expected: false},
		{Name: "ShouldBeMappedWithoutMapping", Attribute: AttributeCommonName, Expected: true},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			attribute, ok := LookupUserAttribute(tc.Attribute)
			require.True(t, ok)

			assert.Equal(t, tc.Expected, attribute.IsMappedLDAP(&tc.Attributes))
		})
	}
}

func TestLookupUserAttribute(t *testing.T) {
	testCases := []struct {
		Name     string
		Have     string
		Expected bool
	}{
		{Name: "ShouldFindAttribute", Have: AttributeAddressCountry, Expected: true},
		{Name: "ShouldNotFindPrefixedAddressAttribute", Have: PrefixAttributeAddress + AttributeAddressCountry, Expected: false},
		{Name: "ShouldNotFindAddressAttribute", Have: AttributeAddress, Expected: false},
		{Name: "ShouldNotFindFullName", Have: "full_name", Expected: false},
		{Name: "ShouldNotFindEmails", Have: "emails", Expected: false},
		{Name: "ShouldNotFindExtra", Have: PrefixAttributeExtra + "employee_number", Expected: false},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			attribute, ok := LookupUserAttribute(tc.Have)

			assert.Equal(t, tc.Expected, ok)

			if tc.Expected {
				assert.Equal(t, tc.Have, attribute.Name)
			} else {
				assert.Equal(t, UserAttribute{}, attribute)
			}
		})
	}
}

func TestAttributeMetadataMap(t *testing.T) {
	expected := map[string]UserManagementAttributeMetadata{
		AttributeUsername:             {Type: Text, Multiple: false, Label: "Username"},
		AttributeGroups:               {Type: Groups, Multiple: true, Label: "Groups"},
		AttributePassword:             {Type: Password, Multiple: false, Label: "Password"},
		AttributeDisplayName:          {Type: Text, Multiple: false, Label: "Display Name"},
		AttributeFamilyName:           {Type: Text, Multiple: false, Label: "Last Name"},
		AttributeGivenName:            {Type: Text, Multiple: false, Label: "First Name"},
		AttributeMiddleName:           {Type: Text, Multiple: false, Label: "Middle Name"},
		AttributeNickname:             {Type: Text, Multiple: false, Label: "Nickname"},
		AttributeGender:               {Type: Text, Multiple: false, Label: "Gender"},
		AttributeBirthdate:            {Type: Date, Multiple: false, Label: "Birthdate"},
		AttributeWebsite:              {Type: URL, Multiple: false, Label: "Website"},
		AttributeProfile:              {Type: URL, Multiple: false, Label: "Profile"},
		AttributePicture:              {Type: URL, Multiple: false, Label: "Picture"},
		AttributeZoneInfo:             {Type: Text, Multiple: false, Label: "Timezone"},
		AttributeLocale:               {Type: Text, Multiple: false, Label: "Locale"},
		AttributePhoneNumber:          {Type: Telephone, Multiple: false, Label: "Phone"},
		AttributePhoneExtension:       {Type: Text, Multiple: false, Label: "Phone Ext."},
		AttributeAddressStreetAddress: {Type: Text, Multiple: false, Label: "Street"},
		AttributeAddressLocality:      {Type: Text, Multiple: false, Label: "City"},
		AttributeAddressRegion:        {Type: Text, Multiple: false, Label: "State"},
		AttributeAddressPostalCode:    {Type: Text, Multiple: false, Label: "Zip"},
		AttributeAddressCountry:       {Type: Text, Multiple: false, Label: "Country"},
		AttributeMail:                 {Type: Email, Multiple: false, Label: "Email"},
	}

	assert.Equal(t, expected, AttributeMetadataMap)
}

func TestNewRDNTemplate(t *testing.T) {
	testCases := []struct {
		Name     string
		Format   string
		Data     map[string]any
		Expected string
		Err      string
	}{
		{Name: "ShouldUseSquareBracketDelimiters", Format: "{{ x }}-[[ .username ]]", Data: map[string]any{"username": "john"}, Expected: "{{ x }}-john"},
		{Name: "ShouldFailOnMissingKey", Format: "[[ .mail ]]", Data: map[string]any{}, Err: "template: rdn:1:3: executing \"rdn\" at <.mail>: map has no entry for key \"mail\""},
		{Name: "ShouldFailOnUndefinedFunction", Format: "[[ .username | lower ]]", Err: "template: rdn:1: function \"lower\" not defined"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			tmpl, err := NewRDNTemplate(tc.Format)

			if tc.Data == nil {
				assert.EqualError(t, err, tc.Err)

				return
			}

			require.NoError(t, err)

			buf := &strings.Builder{}

			err = tmpl.Execute(buf, tc.Data)

			if tc.Err != "" {
				assert.EqualError(t, err, tc.Err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.Expected, buf.String())
			}
		})
	}
}

func newUserAttributeTestUser(t *testing.T) *UserDetailsExtended {
	locale, err := language.Parse("fr-FR")
	require.NoError(t, err)

	return &UserDetailsExtended{
		UserDetails: &UserDetails{
			Username:    "john",
			DisplayName: "John Doe",
			Emails:      []string{"john@example.com", "jd@example.com"},
			Groups:      []string{"admins"},
		},
		Password:       "password",
		GivenName:      "John",
		FamilyName:     "Doe",
		MiddleName:     "Q",
		Nickname:       "Johnny",
		CommonName:     "John Q Doe",
		Gender:         "male",
		Birthdate:      "1990-01-01",
		Website:        &url.URL{Scheme: "https", Host: "example.com", Path: "/website"},
		Profile:        &url.URL{Scheme: "https", Host: "example.com", Path: "/profile"},
		Picture:        &url.URL{Scheme: "https", Host: "example.com", Path: "/picture"},
		ZoneInfo:       "Europe/Paris",
		Locale:         &locale,
		PhoneNumber:    "+1-555-0100",
		PhoneExtension: "123",
		Address: &UserDetailsAddress{
			StreetAddress: "1 Main St",
			Locality:      "Springfield",
			Region:        "IL",
			PostalCode:    "62701",
			Country:       "US",
		},
	}
}
