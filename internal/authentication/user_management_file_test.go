// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"golang.org/x/text/language"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestFileUserManagementUpdateUserWithMaskExtraAttributes(t *testing.T) {
	testCases := []struct {
		name          string
		updateMask    []string
		extra         map[string]any
		expectedExtra map[string]any
	}{
		{
			name:          "ShouldSetNewExtraAttribute",
			updateMask:    []string{"extra.example"},
			extra:         map[string]any{"example": "456"},
			expectedExtra: map[string]any{"example": "456"},
		},
		{
			name:          "ShouldNotModifyExtraWhenFieldMissingFromUpdateData",
			updateMask:    []string{"extra.example"},
			extra:         nil,
			expectedExtra: map[string]any{"example": "123"},
		},
		{
			name:          "ShouldNotModifyExtraWhenKeyAbsentFromExtraMap",
			updateMask:    []string{"extra.example"},
			extra:         map[string]any{"other": "789"},
			expectedExtra: map[string]any{"example": "123"},
		},
		{
			name:          "ShouldRemoveExtraAttributeWhenValueIsEmptyString",
			updateMask:    []string{"extra.example"},
			extra:         map[string]any{"example": ""},
			expectedExtra: map[string]any{},
		},
		{
			name:          "ShouldIgnoreExtraWhenNotInUpdateMask",
			updateMask:    []string{"given_name"},
			extra:         map[string]any{"example": "999"},
			expectedExtra: map[string]any{"example": "123"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestFileUserManagementProvider(t, UserDatabaseContentExtra, map[string]schema.AuthenticationBackendExtraAttribute{
				"example": {ValueType: ValueTypeString},
			})

			userData := &UserDetailsExtended{
				UserDetails: &UserDetails{Username: "john"},
				Extra:       tc.extra,
			}

			require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, tc.updateMask))

			details, err := provider.database.GetUserDetails("john")
			require.NoError(t, err)

			assert.Equal(t, tc.expectedExtra, details.Extra)
		})
	}
}

func TestFileUserManagementUpdateUserWithMaskExtraAttributeConversion(t *testing.T) {
	provider := newTestFileUserManagementProvider(t, UserDatabaseContent, map[string]schema.AuthenticationBackendExtraAttribute{
		"example": {ValueType: ValueTypeInteger},
	})

	userData := &UserDetailsExtended{
		UserDetails: &UserDetails{Username: "john"},
		Extra:       map[string]any{"example": "456"},
	}

	require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{"extra.example"}))

	details, err := provider.database.GetUserDetails("john")
	require.NoError(t, err)

	assert.Equal(t, int64(456), details.Extra["example"])
}

func TestFileUserManagementUpdateUserWithMaskExtraAttributeConversionError(t *testing.T) {
	provider := newTestFileUserManagementProvider(t, UserDatabaseContent, map[string]schema.AuthenticationBackendExtraAttribute{
		"example": {ValueType: ValueTypeInteger},
	})

	userData := &UserDetailsExtended{
		UserDetails: &UserDetails{Username: "john"},
		Extra:       map[string]any{"example": "not-an-integer"},
	}

	err := provider.Management.UpdateUserWithMask("john", userData, []string{"extra.example"})
	assert.EqualError(t, err, "user details are invalid for user 'john': failed to convert extra attribute 'example': strconv.ParseInt: parsing \"not-an-integer\": invalid syntax")
	assert.ErrorIs(t, err, ErrUserInvalid)
}

func TestFileUserManagementUpdateUserWithMaskNilUserData(t *testing.T) {
	provider := newTestFileUserManagementProvider(t, UserDatabaseContentExtra, map[string]schema.AuthenticationBackendExtraAttribute{
		"example": {ValueType: ValueTypeString},
	})

	assert.EqualError(t, provider.Management.UpdateUserWithMask("john", nil, []string{"extra.example"}), "userData and userData.UserDetails cannot be nil")
}

func TestFileUserManagementUpdateUserWithMaskUnknownUser(t *testing.T) {
	provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

	userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "nonexistent"}}

	err := provider.Management.UpdateUserWithMask("nonexistent", userData, []string{AttributeGivenName})
	assert.ErrorContains(t, err, "unable to retrieve user for update of user 'nonexistent'")
}

func TestFileUserManagementUpdateUserWithMaskDisabledUser(t *testing.T) {
	provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

	userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "dis"}, GivenName: "Updated"}

	err := provider.Management.UpdateUserWithMask("dis", userData, []string{AttributeGivenName})
	assert.EqualError(t, err, "cannot update disabled user 'dis'")
}

func TestFileUserManagementUpdateUserWithMaskSimpleTextFields(t *testing.T) {
	testCases := []struct {
		field string
		value string
		set   func(userData *UserDetailsExtended, value string)
		get   func(details FileUserDatabaseUserDetails) string
	}{
		{AttributeGivenName, "Jane", func(u *UserDetailsExtended, v string) { u.GivenName = v }, func(d FileUserDatabaseUserDetails) string { return d.GivenName }},
		{AttributeFamilyName, "Smith", func(u *UserDetailsExtended, v string) { u.FamilyName = v }, func(d FileUserDatabaseUserDetails) string { return d.FamilyName }},
		{AttributeMiddleName, "Marie", func(u *UserDetailsExtended, v string) { u.MiddleName = v }, func(d FileUserDatabaseUserDetails) string { return d.MiddleName }},
		{AttributeNickname, "Janie", func(u *UserDetailsExtended, v string) { u.Nickname = v }, func(d FileUserDatabaseUserDetails) string { return d.Nickname }},
		{AttributeGender, "female", func(u *UserDetailsExtended, v string) { u.Gender = v }, func(d FileUserDatabaseUserDetails) string { return d.Gender }},
		{AttributeBirthdate, "1990-01-01", func(u *UserDetailsExtended, v string) { u.Birthdate = v }, func(d FileUserDatabaseUserDetails) string { return d.Birthdate }},
		{AttributeZoneInfo, "America/New_York", func(u *UserDetailsExtended, v string) { u.ZoneInfo = v }, func(d FileUserDatabaseUserDetails) string { return d.ZoneInfo }},
		{AttributePhoneNumber, "+15551234567", func(u *UserDetailsExtended, v string) { u.PhoneNumber = v }, func(d FileUserDatabaseUserDetails) string { return d.PhoneNumber }},
		{AttributePhoneExtension, "42", func(u *UserDetailsExtended, v string) { u.PhoneExtension = v }, func(d FileUserDatabaseUserDetails) string { return d.PhoneExtension }},
	}

	for _, tc := range testCases {
		t.Run(tc.field, func(t *testing.T) {
			provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

			userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}
			tc.set(userData, tc.value)

			require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{tc.field}))

			details, err := provider.database.GetUserDetails("john")
			require.NoError(t, err)

			assert.Equal(t, tc.value, tc.get(details))
		})
	}
}

func TestFileUserManagementUpdateUserWithMaskLocale(t *testing.T) {
	provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

	locale := language.MustParse("en-US")

	userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Locale: &locale}

	require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{AttributeLocale}))

	details, err := provider.database.GetUserDetails("john")
	require.NoError(t, err)
	require.NotNil(t, details.Locale)
	assert.Equal(t, "en-US", details.Locale.String())
}

func TestFileUserManagementUpdateUserWithMaskURLFields(t *testing.T) {
	testCases := []struct {
		field string
		set   func(userData *UserDetailsExtended, value *url.URL)
		get   func(details FileUserDatabaseUserDetails) *url.URL
	}{
		{AttributeProfile, func(u *UserDetailsExtended, v *url.URL) { u.Profile = v }, func(d FileUserDatabaseUserDetails) *url.URL { return d.Profile }},
		{AttributePicture, func(u *UserDetailsExtended, v *url.URL) { u.Picture = v }, func(d FileUserDatabaseUserDetails) *url.URL { return d.Picture }},
		{AttributeWebsite, func(u *UserDetailsExtended, v *url.URL) { u.Website = v }, func(d FileUserDatabaseUserDetails) *url.URL { return d.Website }},
	}

	for _, tc := range testCases {
		t.Run(tc.field, func(t *testing.T) {
			provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

			value, err := url.Parse("https://example.com/" + tc.field)
			require.NoError(t, err)

			userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}
			tc.set(userData, value)

			require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{tc.field}))

			details, err := provider.database.GetUserDetails("john")
			require.NoError(t, err)
			require.NotNil(t, tc.get(details))
			assert.Equal(t, value.String(), tc.get(details).String())
		})
	}
}

func TestFileUserManagementUpdateUserWithMaskDisplayName(t *testing.T) {
	t.Run("ShouldUpdateWhenNotEmpty", func(t *testing.T) {
		provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

		userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", DisplayName: "Johnny Doe"}}

		require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{AttributeDisplayName}))

		details, err := provider.database.GetUserDetails("john")
		require.NoError(t, err)
		assert.Equal(t, "Johnny Doe", details.DisplayName)
	})

	t.Run("ShouldNotUpdateWhenEmpty", func(t *testing.T) {
		provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

		userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", DisplayName: ""}}

		require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{AttributeDisplayName}))

		details, err := provider.database.GetUserDetails("john")
		require.NoError(t, err)
		assert.Equal(t, "John Doe", details.DisplayName)
	})
}

func TestFileUserManagementUpdateUserWithMaskMail(t *testing.T) {
	t.Run("ShouldUpdateWhenEmailsPresent", func(t *testing.T) {
		provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

		userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"new@example.com"}}}

		require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{AttributeMail}))

		details, err := provider.database.GetUserDetails("john")
		require.NoError(t, err)
		assert.Equal(t, "new@example.com", details.Email)
	})

	t.Run("ShouldNotUpdateWhenEmailsEmpty", func(t *testing.T) {
		provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

		userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: nil}}

		require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{AttributeMail}))

		details, err := provider.database.GetUserDetails("john")
		require.NoError(t, err)
		assert.Equal(t, "john.doe@authelia.com", details.Email)
	})
}

func TestFileUserManagementUpdateUserWithMaskGroups(t *testing.T) {
	t.Run("ShouldUpdateWhenGroupsNotNil", func(t *testing.T) {
		provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

		userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"newgroup"}}}

		require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{AttributeGroups}))

		details, err := provider.database.GetUserDetails("john")
		require.NoError(t, err)
		assert.Equal(t, []string{"newgroup"}, details.Groups)
	})

	t.Run("ShouldUpdateToEmptyWhenGroupsIsEmptySlice", func(t *testing.T) {
		provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

		userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{}}}

		require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{AttributeGroups}))

		details, err := provider.database.GetUserDetails("john")
		require.NoError(t, err)
		assert.Equal(t, []string{}, details.Groups)
	})

	t.Run("ShouldNotUpdateWhenGroupsNil", func(t *testing.T) {
		provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

		userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: nil}}

		require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{AttributeGroups}))

		details, err := provider.database.GetUserDetails("john")
		require.NoError(t, err)
		assert.Equal(t, []string{"admins", "dev"}, details.Groups)
	})
}

func TestFileUserManagementUpdateUserWithMaskAddress(t *testing.T) {
	address := &UserDetailsAddress{
		StreetAddress: "123 Main St",
		Locality:      "Springfield",
		Region:        "IL",
		PostalCode:    "62701",
		Country:       "US",
	}

	t.Run("ShouldSetAllAddressFieldsWhenAddressPresent", func(t *testing.T) {
		provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

		userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Address: address}

		require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{AttributeAddress}))

		details, err := provider.database.GetUserDetails("john")
		require.NoError(t, err)
		require.NotNil(t, details.Address)
		assert.Equal(t, address.StreetAddress, details.Address.StreetAddress)
		assert.Equal(t, address.Locality, details.Address.Locality)
		assert.Equal(t, address.Region, details.Address.Region)
		assert.Equal(t, address.PostalCode, details.Address.PostalCode)
		assert.Equal(t, address.Country, details.Address.Country)
	})

	t.Run("ShouldNotCreateAddressWhenNil", func(t *testing.T) {
		provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

		userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Address: nil}

		require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{AttributeAddress}))

		details, err := provider.database.GetUserDetails("john")
		require.NoError(t, err)
		assert.Nil(t, details.Address)
	})
}

func TestFileUserManagementUpdateUserWithMaskAddressSubFields(t *testing.T) {
	address := &UserDetailsAddress{
		StreetAddress: "123 Main St",
		Locality:      "Springfield",
		Region:        "IL",
		PostalCode:    "62701",
		Country:       "US",
	}

	testCases := []struct {
		field string
		get   func(a *FileUserDatabaseUserDetailsAddressModel) string
	}{
		{AttributeAddressStreetAddress, func(a *FileUserDatabaseUserDetailsAddressModel) string { return a.StreetAddress }},
		{AttributeAddressLocality, func(a *FileUserDatabaseUserDetailsAddressModel) string { return a.Locality }},
		{AttributeAddressRegion, func(a *FileUserDatabaseUserDetailsAddressModel) string { return a.Region }},
		{AttributeAddressPostalCode, func(a *FileUserDatabaseUserDetailsAddressModel) string { return a.PostalCode }},
		{AttributeAddressCountry, func(a *FileUserDatabaseUserDetailsAddressModel) string { return a.Country }},
	}

	for _, tc := range testCases {
		t.Run(tc.field, func(t *testing.T) {
			provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

			userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Address: address}

			require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{PrefixAttributeAddress + tc.field}))

			details, err := provider.database.GetUserDetails("john")
			require.NoError(t, err)
			require.NotNil(t, details.Address)

			expected := &FileUserDatabaseUserDetailsAddressModel{
				StreetAddress: address.StreetAddress,
				Locality:      address.Locality,
				Region:        address.Region,
				PostalCode:    address.PostalCode,
				Country:       address.Country,
			}

			assert.Equal(t, tc.get(expected), tc.get(details.Address))
		})
	}

	t.Run("ShouldNotCreateAddressWhenNil", func(t *testing.T) {
		provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

		userData := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Address: nil}

		require.NoError(t, provider.Management.UpdateUserWithMask("john", userData, []string{PrefixAttributeAddress + AttributeAddressStreetAddress}))

		details, err := provider.database.GetUserDetails("john")
		require.NoError(t, err)
		assert.Nil(t, details.Address)
	})
}

func TestFileUserManagementAddUser(t *testing.T) {
	testCases := []struct {
		Name    string
		user    string
		search  schema.AuthenticationBackendFileSearch
		extra   map[string]schema.AuthenticationBackendExtraAttribute
		modify  func(t *testing.T, user *UserDetailsExtended)
		setup   func(t *testing.T, provider *FileUserProvider, path string)
		hook    func(t *testing.T, provider *FileUserProvider, path string)
		err     string
		errs    []string
		invalid bool
		expect  func(t *testing.T, provider *FileUserProvider, path string)
	}{
		{
			Name: "ShouldAddUser",
			user: "new",
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserProviderPassword(t, newTestFileUserProviderFromPath(t, path), "new", "apple123")
			},
		},
		{
			Name: "ShouldRejectNilUserDetails",
			user: "new",
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.UserDetails = nil
			},
			err: "userData and userData.UserDetails cannot be nil",
		},
		{
			Name: "ShouldRejectMissingPassword",
			user: "new",
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.Password = ""
			},
			err:    "password is required to create user 'new'",
			expect: assertTestFileUserManagementUserAbsent("new"),
		},
		{
			Name: "ShouldRejectMissingRequiredAttribute",
			user: "new",
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.DisplayName = ""
			},
			err:     "user details are invalid for user 'new': missing required attributes: display_name",
			invalid: true,
			expect:  assertTestFileUserManagementUserAbsent("new"),
		},
		{
			Name: "ShouldReturnHashError",
			user: "new",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				mock := NewMockHash(gomock.NewController(t))

				mock.EXPECT().Hash("apple123").Return(nil, errors.New("failed to mock hash"))

				provider.hash = mock
			},
			err:    "failed to hash password for user 'new': failed to mock hash",
			expect: assertTestFileUserManagementUserAbsent("new"),
		},
		{
			Name: "ShouldStoreGroupsAndAddress",
			user: "new",
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.Groups = []string{"admins", "dev"}
				user.Address = &UserDetailsAddress{StreetAddress: "1 Example St", Locality: "Melbourne", Region: "VIC", PostalCode: "3000", Country: "AU"}
			},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				details, err := newTestFileUserProviderFromPath(t, path).database.GetUserDetails("new")
				require.NoError(t, err)

				assert.Equal(t, []string{"admins", "dev"}, details.Groups)
				assert.Equal(t, &FileUserDatabaseUserDetailsAddressModel{StreetAddress: "1 Example St", Locality: "Melbourne", Region: "VIC", PostalCode: "3000", Country: "AU"}, details.Address)
			},
		},
		{
			Name: "ShouldDeriveDisplayNameFromGivenAndFamilyName",
			user: "new",
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.DisplayName = ""
				user.GivenName = "John"
				user.FamilyName = "Smith"
			},
			expect: assertTestFileUserManagementDisplayName("new", "John Smith"),
		},
		{
			Name: "ShouldDeriveDisplayNameFromGivenName",
			user: "new",
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.DisplayName = ""
				user.GivenName = "John"
			},
			expect: assertTestFileUserManagementDisplayName("new", "John"),
		},
		{
			Name: "ShouldDeriveDisplayNameFromFamilyName",
			user: "new",
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.DisplayName = ""
				user.FamilyName = "Smith"
			},
			expect: assertTestFileUserManagementDisplayName("new", "Smith"),
		},
		{
			Name:  "ShouldSkipEmptyExtraValues",
			user:  "new",
			extra: map[string]schema.AuthenticationBackendExtraAttribute{"example": {ValueType: ValueTypeString}, "other": {ValueType: ValueTypeString}},
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.Extra = map[string]any{"example": "", "other": nil}
			},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				details, err := provider.database.GetUserDetails("new")
				require.NoError(t, err)

				assert.Nil(t, details.Extra)
			},
		},
		{
			Name: "ShouldRejectExistingUser",
			user: "john",
			err:  "user already exists",
		},
		{
			Name: "ShouldRejectExistingDisabledUser",
			user: "dis",
			err:  "user already exists",
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				details, err := newTestFileUserProviderFromPath(t, path).database.GetUserDetails("dis")
				require.NoError(t, err)

				assert.True(t, details.Disabled)
				assert.Equal(t, "disabled@authelia.com", details.Email)
			},
		},
		{
			Name: "ShouldReturnProviderError",
			user: "new",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				provider.database = &lookupErrorDatabase{FileUserProviderDatabase: provider.database}
			},
			err: "lookup failed",
		},
		{
			Name: "ShouldSerializeConcurrentCalls",
			user: "new",
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, provider.AddUser(newTestFileUserManagementUser("new", "Concurrent")))
			},
			err: "user already exists",
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				details, err := newTestFileUserProviderFromPath(t, path).GetDetails("new")
				require.NoError(t, err)

				assert.Equal(t, "Concurrent", details.DisplayName)
			},
		},
		{
			Name: "ShouldReloadWhenFileChangedOnDisk",
			user: "new",
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, os.WriteFile(path, UserDatabaseContentExternallyModified, 0600))
			},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				reloaded := newTestFileUserProviderFromPath(t, path)

				details, err := reloaded.GetDetails("harry")
				require.NoError(t, err)
				assert.Equal(t, "Harry External", details.DisplayName)

				assertTestFileUserProviderPassword(t, reloaded, "new", "apple123")
			},
		},
		{
			Name: "ShouldReturnReloadError",
			user: "new",
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, os.WriteFile(path, UserDatabaseContentMalformed, 0600))
			},
			err: "failed to reload the changed authentication database: error reading the authentication database: could not parse the YAML database: yaml: line 2: did not find expected node content",
		},
		{
			Name: "ShouldRejectUnknownExtra",
			user: "new",
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.Extra = map[string]any{"unknown": "value"}
			},
			err:     "user details are invalid for user 'new': failed to convert extra attribute 'unknown': the attribute is not configured",
			invalid: true,
			expect:  assertTestFileUserManagementUserAbsent("new"),
		},
		{
			Name:  "ShouldRejectWrongTypedExtra",
			user:  "new",
			extra: map[string]schema.AuthenticationBackendExtraAttribute{"flag": {ValueType: ValueTypeBoolean}},
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.Extra = map[string]any{"flag": float64(1)}
			},
			err:     "user details are invalid for user 'new': failed to convert extra attribute 'flag': invalid boolean value of type 'float64': 1",
			invalid: true,
			expect:  assertTestFileUserManagementUserAbsent("new"),
		},
		{
			Name:  "ShouldRejectFractionalInteger",
			user:  "new",
			extra: map[string]schema.AuthenticationBackendExtraAttribute{"count": {ValueType: ValueTypeInteger}},
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.Extra = map[string]any{"count": float64(1.5)}
			},
			err:     "user details are invalid for user 'new': failed to convert extra attribute 'count': invalid integer value: 1.5",
			invalid: true,
			expect:  assertTestFileUserManagementUserAbsent("new"),
		},
		{
			Name: "ShouldAcceptCoercedExtra",
			user: "new",
			extra: map[string]schema.AuthenticationBackendExtraAttribute{
				"count": {ValueType: ValueTypeInteger},
				"flag":  {ValueType: ValueTypeBoolean},
				"ids":   {ValueType: ValueTypeInteger, MultiValued: true},
			},
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.Extra = map[string]any{"count": float64(2), "flag": "yes", "ids": []any{"1", float64(2)}}
			},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				details, err := provider.database.GetUserDetails("new")
				require.NoError(t, err)

				assert.Equal(t, map[string]any{"count": int64(2), "flag": true, "ids": []any{int64(1), int64(2)}}, details.Extra)
			},
		},
		{
			Name:   "ShouldRejectDuplicateEmailWhenSearchEmail",
			user:   "new",
			search: schema.AuthenticationBackendFileSearch{Email: true},
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.Emails = []string{"JOHN.DOE@authelia.com"}
			},
			errs: []string{
				"user details are invalid for user 'new': error loading authentication database: email 'john.doe@authelia.com' is configured for more than one user (users are 'john', 'new') which isn't allowed when email search is enabled",
				"user details are invalid for user 'new': error loading authentication database: email 'john.doe@authelia.com' is configured for more than one user (users are 'new', 'john') which isn't allowed when email search is enabled",
			},
			invalid: true,
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserManagementUserAbsent("new")(t, provider, path)

				details, err := provider.GetDetails("john.doe@authelia.com")
				require.NoError(t, err)
				assert.Equal(t, "john", details.Username)
			},
		},
		{
			Name:   "ShouldRejectUsernameEqualToAnotherEmail",
			user:   "john.doe@authelia.com",
			search: schema.AuthenticationBackendFileSearch{CaseInsensitive: true},
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.Emails = []string{"other@example.com"}
			},
			err:     "user details are invalid for user 'john.doe@authelia.com': error loading authentication database: username 'john.doe@authelia.com' is configured as an email for user with username 'john' which isn't allowed when case-insensitive search is enabled",
			invalid: true,
			expect:  assertTestFileUserManagementUserAbsent("john.doe@authelia.com"),
		},
		{
			Name:   "ShouldLowercaseUsernameWhenCaseInsensitive",
			user:   "NewUser",
			search: schema.AuthenticationBackendFileSearch{CaseInsensitive: true},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				users := provider.database.GetAllUsers()

				assert.Contains(t, users, "newuser")
				assert.NotContains(t, users, "NewUser")

				reloaded := newTestFileUserProviderFromPath(t, path)

				assertTestFileUserProviderPassword(t, reloaded, "newuser", "apple123")

				_, err := reloaded.GetDetails("NewUser")
				assert.EqualError(t, err, "user not found")
			},
		},
		{
			Name: "ShouldRejectNonHTTPProfileURL",
			user: "new",
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.Profile = mustParseURL(t, "ftp://example.com/profile")
			},
			err:     "user details are invalid for user 'new': error occurred parsing user details for 'new': failed to parse the 'profile' attribute with value 'ftp://example.com/profile': invalid URL scheme 'ftp' for the attribute",
			invalid: true,
			expect:  assertTestFileUserManagementUserAbsent("new"),
		},
		{
			Name: "ShouldRejectHostlessProfileURL",
			user: "new",
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.Profile = mustParseURL(t, "https:///profile")
			},
			err:     "user details are invalid for user 'new': error occurred parsing user details for 'new': failed to parse the 'profile' attribute with value 'https:///profile': the URL must have a host",
			invalid: true,
			expect:  assertTestFileUserManagementUserAbsent("new"),
		},
		{
			Name:   "ShouldRestoreMemoryWhenCandidateFailsToLoad",
			user:   "harry.potter@authelia.com",
			search: schema.AuthenticationBackendFileSearch{CaseInsensitive: true},
			modify: func(t *testing.T, user *UserDetailsExtended) {
				user.Emails = []string{"other@example.com"}
				user.Profile = mustParseURL(t, "ftp://example.com/profile")
			},
			err:     "user details are invalid for user 'harry.potter@authelia.com': error occurred parsing user details for 'harry.potter@authelia.com': failed to parse the 'profile' attribute with value 'ftp://example.com/profile': invalid URL scheme 'ftp' for the attribute",
			invalid: true,
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserManagementRemaining(t, provider, []string{"bob", "dis", "enumeration", "harry", "james", "john"}, 6)

				_, err := provider.GetDetails("harry.potter@authelia.com")
				assert.EqualError(t, err, "user not found")

				details, err := provider.GetDetails("HARRY")
				require.NoError(t, err)
				assert.Equal(t, "harry", details.Username)
			},
		},
		{
			Name:   "ShouldRestoreMemoryWhenSaveFails",
			user:   "new",
			search: schema.AuthenticationBackendFileSearch{Email: true, CaseInsensitive: true},
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				provider.database = &saveErrorDatabase{FileUserProviderDatabase: provider.database}
			},
			err: "failed to save user 'new': save failed",
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserManagementRemaining(t, provider, []string{"bob", "dis", "enumeration", "harry", "james", "john"}, 6)

				_, err := provider.GetDetails("new@example.com")
				assert.EqualError(t, err, "user not found")

				_, err = provider.GetDetails("NEW")
				assert.EqualError(t, err, "user not found")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			WithDatabase(t, UserDatabaseContent, func(path string) {
				provider := newTestFileUserManagementConfiguredProvider(t, path, tc.search, tc.extra, tc.hook)

				if tc.setup != nil {
					tc.setup(t, provider, path)
				}

				user := newTestFileUserManagementUser(tc.user, "New")

				if tc.modify != nil {
					tc.modify(t, user)
				}

				err := provider.AddUser(user)

				assertTestFileUserManagementResult(t, provider, err, tc.err, tc.errs, tc.invalid)

				if tc.expect != nil {
					tc.expect(t, provider, path)
				}
			})
		})
	}
}

func TestFileUserManagementDeleteUser(t *testing.T) {
	testCases := []struct {
		Name   string
		user   string
		search bool
		setup  func(t *testing.T, provider *FileUserProvider, path string)
		hook   func(t *testing.T, provider *FileUserProvider, path string)
		err    string
		expect func(t *testing.T, provider *FileUserProvider, path string)
	}{
		{
			Name: "ShouldSerializeWithConcurrentAdd",
			user: "bob",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, provider.AddUser(newTestFileUserManagementUser("new", "New")))
			},
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, provider.DeleteUser("bob"))
			},
			err: "unable to retrieve user for deletion of user 'bob': user not found",
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				reloaded := newTestFileUserProviderFromPath(t, path)

				assertTestFileUserProviderPassword(t, reloaded, "new", "apple123")

				_, err := reloaded.GetDetails("bob")
				assert.EqualError(t, err, "user not found")
			},
		},
		{
			Name: "ShouldReturnErrorForUnknownUser",
			user: "nobody",
			err:  "unable to retrieve user for deletion of user 'nobody': user not found",
		},
		{
			Name: "ShouldDeleteUserAddedOnDisk",
			user: "external",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, os.WriteFile(path, UserDatabaseContentExternalUser, 0600))
			},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				reloaded := newTestFileUserProviderFromPath(t, path)

				_, err := reloaded.GetDetails("external")
				assert.EqualError(t, err, "user not found")

				_, err = reloaded.GetDetails("john")
				assert.NoError(t, err)
			},
		},
		{
			Name:   "ShouldDeleteByEmail",
			user:   "bob.dylan@authelia.com",
			search: true,
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserManagementRemaining(t, provider, []string{"dis", "enumeration", "harry", "james", "john"}, 5)
			},
		},
		{
			Name:   "ShouldDeleteByDifferentCase",
			user:   "BOB",
			search: true,
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserManagementRemaining(t, provider, []string{"dis", "enumeration", "harry", "james", "john"}, 5)
			},
		},
		{
			Name:   "ShouldKeepAliasesOfOtherUsers",
			user:   "Bob",
			search: true,
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserManagementRemaining(t, provider, []string{"dis", "enumeration", "harry", "james", "john"}, 5)

				details, err := provider.GetDetails("JOHN")
				require.NoError(t, err)
				assert.Equal(t, "john", details.Username)

				details, err = provider.GetDetails("harry.potter@authelia.com")
				require.NoError(t, err)
				assert.Equal(t, "harry", details.Username)
			},
		},
		{
			Name:   "ShouldReturnNotFound",
			user:   "nobody@authelia.com",
			search: true,
			err:    "unable to retrieve user for deletion of user 'nobody@authelia.com': user not found",
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserManagementRemaining(t, provider, []string{"bob", "dis", "enumeration", "harry", "james", "john"}, 6)
			},
		},
		{
			Name: "ShouldReturnReloadError",
			user: "bob",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, os.WriteFile(path, UserDatabaseContentMalformed, 0600))
			},
			err: "failed to reload the changed authentication database: error reading the authentication database: could not parse the YAML database: yaml: line 2: did not find expected node content",
		},
		{
			Name: "ShouldReturnSaveError",
			user: "bob",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				provider.database = &saveErrorDatabase{FileUserProviderDatabase: provider.database}
			},
			err: "unable to delete user 'bob': save failed",
		},
		{
			Name:   "ShouldRestoreMemoryWhenSaveFails",
			user:   "BOB",
			search: true,
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				provider.database = &saveErrorDatabase{FileUserProviderDatabase: provider.database}
			},
			err: "unable to delete user 'BOB': save failed",
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserManagementRemaining(t, provider, []string{"bob", "dis", "enumeration", "harry", "james", "john"}, 6)

				details, err := provider.GetDetails("bob.dylan@authelia.com")
				require.NoError(t, err)
				assert.Equal(t, "bob", details.Username)

				details, err = provider.GetDetails("Bob")
				require.NoError(t, err)
				assert.Equal(t, "bob", details.Username)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			WithDatabase(t, UserDatabaseContent, func(path string) {
				var provider *FileUserProvider

				if tc.search {
					provider = newTestFileUserManagementSearchProvider(t, path)
				} else {
					provider = newTestFileUserProviderWithHashHook(t, path, tc.hook)
				}

				if tc.setup != nil {
					tc.setup(t, provider, path)
				}

				err := provider.DeleteUser(tc.user)

				if tc.err == "" {
					require.NoError(t, err)
				} else {
					require.EqualError(t, err, tc.err)
				}

				if tc.expect != nil {
					tc.expect(t, provider, path)
				}
			})
		})
	}
}

func TestFileUserManagementUpdateUserWithMask(t *testing.T) {
	testCases := []struct {
		Name    string
		user    string
		search  schema.AuthenticationBackendFileSearch
		extra   map[string]schema.AuthenticationBackendExtraAttribute
		data    *UserDetailsExtended
		mask    []string
		setup   func(t *testing.T, provider *FileUserProvider, path string)
		err     string
		errs    []string
		invalid bool
		expect  func(t *testing.T, provider *FileUserProvider, path string)
	}{
		{
			Name:   "ShouldUpdateCanonicalEntryWhenAddressedByEmail",
			user:   "john.doe@authelia.com",
			search: schema.AuthenticationBackendFileSearch{Email: true, CaseInsensitive: true},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserManagementRemaining(t, provider, []string{"bob", "dis", "enumeration", "harry", "james", "john"}, 6)

				details, err := provider.GetDetailsExtended("john")
				require.NoError(t, err)
				assert.Equal(t, "Johnny", details.GivenName)
				assert.Equal(t, "john", details.Username)
			},
		},
		{
			Name:   "ShouldUpdateCanonicalEntryWhenAddressedByDifferentCase",
			user:   "JOHN",
			search: schema.AuthenticationBackendFileSearch{Email: true, CaseInsensitive: true},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserManagementRemaining(t, provider, []string{"bob", "dis", "enumeration", "harry", "james", "john"}, 6)

				details, err := provider.GetDetailsExtended("john")
				require.NoError(t, err)
				assert.Equal(t, "Johnny", details.GivenName)
				assert.Equal(t, "john", details.Username)
			},
		},
		{
			Name: "ShouldReloadWhenFileChangedOnDisk",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, os.WriteFile(path, UserDatabaseContentExternallyModified, 0600))
			},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				reloaded := newTestFileUserProviderFromPath(t, path)

				harry, err := reloaded.GetDetails("harry")
				require.NoError(t, err)
				assert.Equal(t, "Harry External", harry.DisplayName)

				john, err := reloaded.GetDetailsExtended("john")
				require.NoError(t, err)
				assert.Equal(t, "Johnny", john.GivenName)
			},
		},
		{
			Name: "ShouldReturnReloadError",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, os.WriteFile(path, UserDatabaseContentMalformed, 0600))
			},
			err: "failed to reload the changed authentication database: error reading the authentication database: could not parse the YAML database: yaml: line 2: did not find expected node content",
		},
		{
			Name:    "ShouldRejectUnknownExtra",
			data:    &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Extra: map[string]any{"unknown": "value"}},
			mask:    []string{"extra.unknown"},
			err:     "user details are invalid for user 'john': failed to convert extra attribute 'unknown': the attribute is not configured",
			invalid: true,
			expect:  assertTestFileUserManagementJohnUnchanged,
		},
		{
			Name:    "ShouldRejectWrongTypedExtra",
			extra:   map[string]schema.AuthenticationBackendExtraAttribute{"flag": {ValueType: ValueTypeBoolean}},
			data:    &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Extra: map[string]any{"flag": float64(1)}},
			mask:    []string{"extra.flag"},
			err:     "user details are invalid for user 'john': failed to convert extra attribute 'flag': invalid boolean value of type 'float64': 1",
			invalid: true,
			expect:  assertTestFileUserManagementJohnUnchanged,
		},
		{
			Name:    "ShouldRejectFractionalInteger",
			extra:   map[string]schema.AuthenticationBackendExtraAttribute{"count": {ValueType: ValueTypeInteger}},
			data:    &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Extra: map[string]any{"count": float64(2.5)}},
			mask:    []string{"extra.count"},
			err:     "user details are invalid for user 'john': failed to convert extra attribute 'count': invalid integer value: 2.5",
			invalid: true,
			expect:  assertTestFileUserManagementJohnUnchanged,
		},
		{
			Name:  "ShouldAcceptCoercedExtra",
			extra: map[string]schema.AuthenticationBackendExtraAttribute{"ids": {ValueType: ValueTypeInteger, MultiValued: true}},
			data:  &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Extra: map[string]any{"ids": []any{"1", float64(2)}}},
			mask:  []string{"extra.ids"},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				details, err := provider.database.GetUserDetails("john")
				require.NoError(t, err)

				assert.Equal(t, map[string]any{"ids": []any{int64(1), int64(2)}}, details.Extra)
			},
		},
		{
			Name:   "ShouldRejectDuplicateEmailWhenSearchEmail",
			search: schema.AuthenticationBackendFileSearch{Email: true},
			data:   &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"HARRY.POTTER@authelia.com"}}},
			mask:   []string{AttributeMail},
			errs: []string{
				"user details are invalid for user 'john': error loading authentication database: email 'harry.potter@authelia.com' is configured for more than one user (users are 'john', 'harry') which isn't allowed when email search is enabled",
				"user details are invalid for user 'john': error loading authentication database: email 'harry.potter@authelia.com' is configured for more than one user (users are 'harry', 'john') which isn't allowed when email search is enabled",
			},
			invalid: true,
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserManagementJohnUnchanged(t, provider, path)

				details, err := provider.GetDetails("harry.potter@authelia.com")
				require.NoError(t, err)
				assert.Equal(t, "harry", details.Username)
			},
		},
		{
			Name:    "ShouldRejectUsernameEqualToAnotherEmail",
			user:    "harry",
			search:  schema.AuthenticationBackendFileSearch{CaseInsensitive: true},
			data:    &UserDetailsExtended{UserDetails: &UserDetails{Username: "harry", Emails: []string{"JOHN"}}},
			mask:    []string{AttributeMail},
			err:     "user details are invalid for user 'harry': error loading authentication database: username 'john' is configured as an email for user with username 'harry' which isn't allowed when case-insensitive search is enabled",
			invalid: true,
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				details, err := provider.database.GetUserDetails("harry")
				require.NoError(t, err)
				assert.Equal(t, "harry.potter@authelia.com", details.Email)
			},
		},
		{
			Name:   "ShouldLowercaseUsernameWhenCaseInsensitive",
			user:   "JOHN",
			search: schema.AuthenticationBackendFileSearch{CaseInsensitive: true},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				users := newTestFileUserProviderFromPath(t, path).database.GetAllUsers()

				assert.Contains(t, users, "john")
				assert.NotContains(t, users, "JOHN")
				assert.Equal(t, "Johnny", users["john"].GivenName)
			},
		},
		{
			Name:    "ShouldRejectNonHTTPProfileURL",
			data:    &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Profile: mustParseURL(t, "ftp://example.com/profile")},
			mask:    []string{AttributeProfile},
			err:     "user details are invalid for user 'john': error occurred parsing user details for 'john': failed to parse the 'profile' attribute with value 'ftp://example.com/profile': invalid URL scheme 'ftp' for the attribute",
			invalid: true,
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				details, err := provider.database.GetUserDetails("john")
				require.NoError(t, err)
				assert.Nil(t, details.Profile)

				assertTestFileUserManagementReloads(t, provider)
			},
		},
		{
			Name:    "ShouldRestoreMemoryWhenCandidateFailsToLoad",
			search:  schema.AuthenticationBackendFileSearch{Email: true},
			data:    &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, GivenName: "Changed", Profile: mustParseURL(t, "ftp://example.com/profile")},
			mask:    []string{AttributeGivenName, AttributeProfile},
			err:     "user details are invalid for user 'john': error occurred parsing user details for 'john': failed to parse the 'profile' attribute with value 'ftp://example.com/profile': invalid URL scheme 'ftp' for the attribute",
			invalid: true,
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserManagementJohnUnchanged(t, provider, path)

				details, err := provider.GetDetails("bob.dylan@authelia.com")
				require.NoError(t, err)
				assert.Equal(t, "bob", details.Username)

				details, err = provider.GetDetails("john.doe@authelia.com")
				require.NoError(t, err)
				assert.Equal(t, "john", details.Username)
			},
		},
		{
			Name: "ShouldKeepExistingAddressWhenUpdatingOtherFields",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				details, err := provider.database.GetUserDetails("john")
				require.NoError(t, err)

				details.Address = &FileUserDatabaseUserDetailsAddressModel{StreetAddress: "1 Example St", Locality: "Melbourne"}

				provider.database.SetUserDetails("john", &details)
			},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				details, err := provider.database.GetUserDetails("john")
				require.NoError(t, err)

				assert.Equal(t, "Johnny", details.GivenName)
				assert.Equal(t, &FileUserDatabaseUserDetailsAddressModel{StreetAddress: "1 Example St", Locality: "Melbourne"}, details.Address)
			},
		},
		{
			Name:   "ShouldRestoreMemoryWhenSaveFails",
			search: schema.AuthenticationBackendFileSearch{Email: true},
			data:   &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"johnny@authelia.com"}}, GivenName: "Changed"},
			mask:   []string{AttributeGivenName, AttributeMail},
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				provider.database = &saveErrorDatabase{FileUserProviderDatabase: provider.database}
			},
			err: "unable to save user 'john': save failed",
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserManagementJohnUnchanged(t, provider, path)

				details, err := provider.GetDetails("john.doe@authelia.com")
				require.NoError(t, err)
				assert.Equal(t, "john", details.Username)

				_, err = provider.GetDetails("johnny@authelia.com")
				assert.EqualError(t, err, "user not found")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			WithDatabase(t, UserDatabaseContent, func(path string) {
				provider := newTestFileUserManagementConfiguredProvider(t, path, tc.search, tc.extra, nil)

				if tc.setup != nil {
					tc.setup(t, provider, path)
				}

				user := tc.user

				if user == "" {
					user = "john"
				}

				data, mask := tc.data, tc.mask

				if data == nil {
					data, mask = &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, GivenName: "Johnny"}, []string{AttributeGivenName}
				}

				err := provider.UpdateUserWithMask(user, data, mask)

				assertTestFileUserManagementResult(t, provider, err, tc.err, tc.errs, tc.invalid)

				if tc.expect != nil {
					tc.expect(t, provider, path)
				}
			})
		})
	}
}

func TestFileUserManagementAddGroup(t *testing.T) {
	testCases := []struct {
		Name string
		err  string
	}{
		{
			Name: "ShouldReturnUnsupportedError",
			err:  "standalone group creation is not supported for file-based authentication - groups are managed as user attributes",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

			assert.EqualError(t, provider.Management.AddGroup("group"), tc.err)
		})
	}
}

func TestFileUserManagementDeleteGroup(t *testing.T) {
	testCases := []struct {
		Name string
		err  string
	}{
		{
			Name: "ShouldReturnUnsupportedError",
			err:  "standalone group deletion is not supported for file-based authentication - groups are managed as user attributes",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			provider := newTestFileUserManagementProvider(t, UserDatabaseContent, nil)

			assert.EqualError(t, provider.Management.DeleteGroup("group"), tc.err)
		})
	}
}

func TestFileUserManagementGetRequiredAttributes(t *testing.T) {
	testCases := []struct {
		Name     string
		required []string
		expected []string
	}{
		{
			Name:     "ShouldReturnBaseAttributes",
			expected: []string{"username", "password", "display_name", "mail"},
		},
		{
			Name:     "ShouldAppendConfiguredAttributes",
			required: []string{"given_name", "family_name"},
			expected: []string{"username", "password", "display_name", "mail", "given_name", "family_name"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			provider := NewFileUserProvider(&schema.AuthenticationBackendFile{
				UserManagement: schema.AuthenticationBackendFileUserManagement{RequiredAttributes: tc.required},
			})

			assert.Equal(t, tc.expected, provider.GetRequiredAttributes())
		})
	}
}

func TestFileUserManagementGetSupportedAttributes(t *testing.T) {
	testCases := []struct {
		Name     string
		extra    map[string]schema.AuthenticationBackendExtraAttribute
		expected map[string]UserManagementAttributeMetadata
	}{
		{
			Name: "ShouldReturnStandardAttributesWithoutExtras",
		},
		{
			Name: "ShouldIncludeConfiguredExtras",
			extra: map[string]schema.AuthenticationBackendExtraAttribute{
				"flag":    {ValueType: ValueTypeBoolean},
				"count":   {ValueType: ValueTypeInteger, MultiValued: true},
				"text":    {ValueType: ValueTypeString},
				"default": {},
				"unknown": {ValueType: "unknown"},
			},
			expected: map[string]UserManagementAttributeMetadata{
				"extra.flag":    {Type: Checkbox},
				"extra.count":   {Type: Number, Multiple: true},
				"extra.text":    {Type: Text},
				"extra.default": {Type: Text},
				"extra.unknown": {Type: Text},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			provider := NewFileUserProvider(&schema.AuthenticationBackendFile{ExtraAttributes: tc.extra})

			actual := provider.GetSupportedAttributes()

			for _, blocked := range []string{"group_member", "group_name", "member_of", "distinguished_name"} {
				assert.NotContains(t, actual, blocked)
			}

			assert.Equal(t, UserManagementAttributeMetadata{Type: Text, Multiple: true}, actual[AttributeGroups])
			assert.Contains(t, actual, AttributeUsername)

			for name, meta := range tc.expected {
				assert.Equal(t, meta, actual[name])
			}

			if tc.expected == nil {
				for name := range actual {
					assert.NotContains(t, name, PrefixAttributeExtra)
				}
			}
		})
	}
}

func TestFileUserManagementValidateUserData(t *testing.T) {
	testCases := []struct {
		Name     string
		required []string
		data     *UserDetailsExtended
		err      string
	}{
		{
			Name: "ShouldRejectNilUserData",
			err:  "user data cannot be nil",
		},
		{
			Name: "ShouldRejectNilUserDetails",
			data: &UserDetailsExtended{},
			err:  "user details cannot be nil",
		},
		{
			Name: "ShouldRejectMissingRequiredAttributes",
			data: &UserDetailsExtended{UserDetails: &UserDetails{}},
			err:  "missing required attributes: username, password, display_name, mail",
		},
		{
			Name:     "ShouldRejectMissingConfiguredRequiredAttributes",
			required: []string{"given_name", "extra.example"},
			data:     newTestFileUserManagementUser("new", "New"),
			err:      "missing required attributes: given_name, extra.example",
		},
		{
			Name:     "ShouldRejectEmptyArrayForRequiredExtraAttribute",
			required: []string{"extra.example"},
			data: &UserDetailsExtended{
				UserDetails: &UserDetails{Username: "new", DisplayName: "New", Emails: []string{"new@example.com"}},
				Password:    "apple123",
				Extra:       map[string]any{"example": []any{}},
			},
			err: "missing required attributes: extra.example",
		},
		{
			Name: "ShouldAcceptMissingDisplayNameWithGivenName",
			data: &UserDetailsExtended{UserDetails: &UserDetails{Username: "new", Emails: []string{"new@example.com"}}, Password: "apple123", GivenName: "John"},
		},
		{
			Name: "ShouldAcceptMissingDisplayNameWithFamilyName",
			data: &UserDetailsExtended{UserDetails: &UserDetails{Username: "new", Emails: []string{"new@example.com"}}, Password: "apple123", FamilyName: "Smith"},
		},
		{
			Name: "ShouldRejectMultipleEmails",
			data: &UserDetailsExtended{UserDetails: &UserDetails{Username: "new", DisplayName: "New", Emails: []string{"a@example.com", "b@example.com"}}, Password: "apple123"},
			err:  "multiple emails not supported, only one email address is allowed",
		},
		{
			Name: "ShouldRejectInvalidEmail",
			data: &UserDetailsExtended{UserDetails: &UserDetails{Username: "new", DisplayName: "New", Emails: []string{"not-an-email"}}, Password: "apple123"},
			err:  "invalid email address: not-an-email",
		},
		{
			Name: "ShouldRejectNonHTTPURL",
			data: &UserDetailsExtended{UserDetails: &UserDetails{Username: "new", DisplayName: "New", Emails: []string{"new@example.com"}}, Password: "apple123", Website: mustParseURL(t, "ftp://example.com")},
			err:  "error occurred parsing user details for 'new': failed to parse the 'website' attribute with value 'ftp://example.com': invalid URL scheme 'ftp' for the attribute",
		},
		{
			Name:     "ShouldAcceptCompleteUserWithAddressAndExtra",
			required: []string{"given_name", AttributeAddressLocality, "extra.example"},
			data: &UserDetailsExtended{
				UserDetails: &UserDetails{Username: "new", DisplayName: "New", Emails: []string{"new@example.com"}},
				Password:    "apple123",
				GivenName:   "John",
				Address:     &UserDetailsAddress{Locality: "Melbourne"},
				Extra:       map[string]any{"example": "value", "nil": nil},
				Profile:     mustParseURL(t, "https://example.com/profile"),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			provider := NewFileUserProvider(&schema.AuthenticationBackendFile{
				UserManagement: schema.AuthenticationBackendFileUserManagement{RequiredAttributes: tc.required},
			})

			err := provider.ValidateUserData(tc.data)

			if tc.err != "" {
				assert.EqualError(t, err, tc.err)

				return
			}

			assert.NoError(t, err)
		})
	}
}

func TestFileUserManagementValidatePartialUpdate(t *testing.T) {
	testCases := []struct {
		Name string
		data *UserDetailsExtended
		mask []string
		err  string
	}{
		{
			Name: "ShouldRejectNilUserData",
			err:  "user data cannot be nil",
		},
		{
			Name: "ShouldRejectInvalidEmailInMask",
			data: &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"not-an-email"}}},
			mask: []string{AttributeMail},
			err:  "invalid email address: not-an-email",
		},
		{
			Name: "ShouldRejectMultipleEmails",
			data: &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"a@example.com", "b@example.com"}}},
			mask: []string{AttributeMail},
			err:  "multiple emails not supported, only one email address is allowed",
		},
		{
			Name: "ShouldIgnoreInvalidEmailOutsideMask",
			data: &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"not-an-email"}}},
			mask: []string{AttributeGivenName},
		},
		{
			Name: "ShouldAcceptValidEmailInMask",
			data: &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"new@example.com"}}},
			mask: []string{AttributeMail},
		},
		{
			Name: "ShouldRejectHostlessWebsiteInMask",
			data: &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Website: &url.URL{Scheme: "https", Opaque: "example.com"}},
			mask: []string{AttributeGivenName, AttributeWebsite},
			err:  "error occurred parsing user details for 'john': failed to parse the 'website' attribute with value 'https:example.com': the URL must have a host",
		},
		{
			Name: "ShouldIgnoreHostlessWebsiteOutsideMask",
			data: &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Website: &url.URL{Scheme: "https", Opaque: "example.com"}},
			mask: []string{AttributeGivenName},
		},
		{
			Name: "ShouldAcceptNilUserDetailsInMask",
			data: &UserDetailsExtended{},
			mask: []string{AttributeMail},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			provider := NewFileUserProvider(&schema.AuthenticationBackendFile{})

			err := provider.ValidatePartialUpdate(tc.data, tc.mask)

			if tc.err != "" {
				assert.EqualError(t, err, tc.err)

				return
			}

			assert.NoError(t, err)
		})
	}
}

func TestFileUserManagementListGroups(t *testing.T) {
	testCases := []struct {
		Name     string
		Content  []byte
		Expected []string
	}{
		{
			Name: "ShouldReturnSortedGroups",
			Content: []byte(`
users:
  john:
    displayname: "John Doe"
    password: "{CRYPT}$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: john.doe@authelia.com
    groups:
      - zeta
      - admins
      - mu
  harry:
    displayname: "Harry Potter"
    password: "{CRYPT}$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: harry.potter@authelia.com
    groups:
      - gamma
      - dev
      - admins
  bob:
    displayname: "Bob Dylan"
    password: "{CRYPT}$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: bob.dylan@authelia.com
    groups:
      - beta
      - omega
      - dev
`),
			Expected: []string{"admins", "beta", "dev", "gamma", "mu", "omega", "zeta"},
		},
		{
			Name: "ShouldReturnEmptyWhenNoGroups",
			Content: []byte(`
users:
  harry:
    displayname: "Harry Potter"
    password: "{CRYPT}$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: harry.potter@authelia.com
    groups: []
`),
			Expected: []string{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			provider := newTestFileUserManagementProvider(t, tc.Content, nil)

			for range 10 {
				groups, err := provider.Management.ListGroups()

				require.NoError(t, err)
				assert.Equal(t, tc.Expected, groups)
			}
		})
	}
}

func newTestFileUserManagementProvider(t *testing.T, content []byte, extraAttributes map[string]schema.AuthenticationBackendExtraAttribute) *FileUserProvider {
	t.Helper()

	dir := t.TempDir()

	f := filepath.Join(dir, "users_database.yml")

	require.NoError(t, os.WriteFile(f, content, 0600))

	provider := NewFileUserProvider(&schema.AuthenticationBackendFile{
		Path:            f,
		Password:        schema.DefaultPasswordConfig,
		ExtraAttributes: extraAttributes,
	})

	require.NotNil(t, provider)
	require.NoError(t, provider.StartupCheck())

	return provider
}

func newTestFileUserManagementConfiguredProvider(t *testing.T, path string, search schema.AuthenticationBackendFileSearch, extra map[string]schema.AuthenticationBackendExtraAttribute, hook func(t *testing.T, provider *FileUserProvider, path string)) *FileUserProvider {
	t.Helper()

	config := DefaultFileAuthenticationBackendConfiguration
	config.Path = path
	config.Search = search
	config.ExtraAttributes = extra

	return newTestFileUserProviderWithConfigAndHashHook(t, &config, hook)
}

func assertTestFileUserManagementResult(t *testing.T, provider *FileUserProvider, err error, expected string, expectedAny []string, invalid bool) {
	t.Helper()

	switch {
	case len(expectedAny) != 0:
		require.Error(t, err)
		assert.Contains(t, expectedAny, err.Error())
	case expected != "":
		require.EqualError(t, err, expected)
	default:
		require.NoError(t, err)

		assertTestFileUserManagementReloads(t, provider)
	}

	if invalid {
		assert.ErrorIs(t, err, ErrUserInvalid)
	} else {
		assert.NotErrorIs(t, err, ErrUserInvalid)
	}
}

func assertTestFileUserManagementReloads(t *testing.T, provider *FileUserProvider) {
	t.Helper()

	config := *provider.config

	reloaded := NewFileUserProvider(&config)

	require.NoError(t, reloaded.StartupCheck())
}

func assertTestFileUserManagementUserAbsent(username string) func(t *testing.T, provider *FileUserProvider, path string) {
	return func(t *testing.T, provider *FileUserProvider, path string) {
		t.Helper()

		assert.NotContains(t, provider.database.GetAllUsers(), username)
		assert.NotContains(t, newTestFileUserProviderFromPath(t, path).database.GetAllUsers(), username)

		assertTestFileUserManagementReloads(t, provider)
	}
}

func assertTestFileUserManagementJohnUnchanged(t *testing.T, provider *FileUserProvider, path string) {
	t.Helper()

	details, err := provider.database.GetUserDetails("john")
	require.NoError(t, err)

	assert.Equal(t, "", details.GivenName)
	assert.Equal(t, "john.doe@authelia.com", details.Email)
	assert.Nil(t, details.Extra)

	assertTestFileUserManagementReloads(t, provider)
}

func assertTestFileUserManagementDisplayName(username, expected string) func(t *testing.T, provider *FileUserProvider, path string) {
	return func(t *testing.T, provider *FileUserProvider, path string) {
		t.Helper()

		details, err := provider.database.GetUserDetails(username)
		require.NoError(t, err)

		assert.Equal(t, expected, details.DisplayName)
	}
}

func newTestFileUserManagementSearchProvider(t *testing.T, path string) *FileUserProvider {
	t.Helper()

	config := DefaultFileAuthenticationBackendConfiguration
	config.Path = path
	config.Search = schema.AuthenticationBackendFileSearch{Email: true, CaseInsensitive: true}

	provider := NewFileUserProvider(&config)

	require.NoError(t, provider.StartupCheck())

	return provider
}

func assertTestFileUserManagementRemaining(t *testing.T, provider *FileUserProvider, usernames []string, count int) {
	t.Helper()

	users := provider.database.GetAllUsers()

	assert.Len(t, users, count)

	for _, username := range usernames {
		assert.Contains(t, users, username)
	}
}

func newTestFileUserManagementUser(username, displayName string) *UserDetailsExtended {
	return &UserDetailsExtended{
		UserDetails: &UserDetails{
			Username:    username,
			DisplayName: displayName,
			Emails:      []string{username + "@example.com"},
		},
		Password: "apple123",
	}
}

type saveErrorDatabase struct {
	FileUserProviderDatabase
}

func (d *saveErrorDatabase) Save() (err error) {
	return errors.New("save failed")
}

type lookupErrorDatabase struct {
	FileUserProviderDatabase
}

func (d *lookupErrorDatabase) GetUserDetails(username string) (details FileUserDatabaseUserDetails, err error) {
	return details, errors.New("lookup failed")
}

var UserDatabaseContentExternalUser = append(append([]byte{}, UserDatabaseContent...), []byte(`
  external:
    displayname: "External"
    password: "{CRYPT}$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
`)...)
