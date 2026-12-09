// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/authelia/authelia/v4/internal/authentication"
)

func TestUserManagementScenario(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewUserManagementAPIScenario())
}

const adminUsername = "john"

const adminPassword = "password"

const nonAdminUsername = "bob"

const nonAdminPassword = "password"

const nonExistentUsername = "nonexistentuser"

const nonExistentGroupName = "nonexistentgroup"

const testUserUsername = "testuser"

const testUserUsername2 = "testuser2"

const testUserEmail = "testuser@example.com"

const testGroupName = "testgroup"

const testGroupName2 = "testgroup2"

const adminGroupName = "authelia-admin"

type UserManagementAPIScenario struct {
	AdminAPIScenario

	arbitraryGroups     bool
	emailSearchDisabled bool
	familyNameOptional  bool
}

func NewUserManagementAPIScenario() *UserManagementAPIScenario {
	return &UserManagementAPIScenario{}
}

func (s *UserManagementAPIScenario) SetupTest() {
	s.logout()
	s.cleanupTestFixtures()
}

func (s *UserManagementAPIScenario) TearDownTest() {
	s.logout()
	s.cleanupTestFixtures()
}

func (s *UserManagementAPIScenario) SetupSubTest() {
	s.logout()
	s.cleanupTestFixtures()
}

func (s *UserManagementAPIScenario) TearDownSubTest() {
	s.logout()
	s.cleanupTestFixtures()
}

func (s *UserManagementAPIScenario) cleanupTestFixtures() {
	s.loginAdmin()

	for _, username := range []string{testUserUsername, testUserUsername2} {
		res, body := s.apiRequest(http.MethodDelete, fmt.Sprintf("/api/admin/users/%s", username), nil)
		s.Assert().Contains([]int{http.StatusOK, http.StatusNotFound}, res.StatusCode, "Failed to clean up user '%s': %s", username, string(body))
	}

	s.logout()
}

func (s *UserManagementAPIScenario) skipIfArbitraryGroups() {
	if s.arbitraryGroups {
		s.T().Skip("File provider allows arbitrary group names")
	}
}

func (s *UserManagementAPIScenario) TestShouldRefuseUnauthorizedRequests() {
	testCases := []struct {
		name     string
		username string
		method   string
		path     string
		body     any
	}{
		{
			name:   "ListUsersAsAnonymous",
			method: http.MethodGet,
			path:   "/api/admin/users",
		},
		{
			name:     "ListUsersAsNonAdmin",
			username: nonAdminUsername,
			method:   http.MethodGet,
			path:     "/api/admin/users",
		},
		{
			name:     "GetUserAsNonAdmin",
			username: nonAdminUsername,
			method:   http.MethodGet,
			path:     fmt.Sprintf("/api/admin/users/%s", nonAdminUsername),
		},
		{
			name:     "ChangeUserAsNonAdmin",
			username: nonAdminUsername,
			method:   http.MethodPatch,
			path:     fmt.Sprintf("/api/admin/users/%s?update_mask=given_name,family_name,display_name,emails", nonAdminUsername),
			body: map[string]any{
				"username":     nonAdminUsername,
				"given_name":   "Bob",
				"family_name":  "Dylan",
				"display_name": "Updated Bob Dylan",
				"mail":         []string{"updated@example.com"},
			},
		},
		{
			name:     "DeleteUserAsNonAdmin",
			username: nonAdminUsername,
			method:   http.MethodDelete,
			path:     fmt.Sprintf("/api/admin/users/%s", nonAdminUsername),
		},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			if tc.username != "" {
				s.login(tc.username, nonAdminPassword)
			}

			res, body := s.apiRequest(tc.method, tc.path, tc.body)
			s.Assert().Equal(http.StatusForbidden, res.StatusCode, string(body))
		})
	}
}

func (s *UserManagementAPIScenario) TestShouldListUsers() {
	s.loginAdmin()

	res, body := s.apiRequest(http.MethodGet, "/api/admin/users", nil)
	s.Require().Equal(http.StatusOK, res.StatusCode, string(body))

	var response adminAPIResponse[[]authentication.UserDetailsExtended]

	s.Require().NoError(json.Unmarshal(body, &response), "Response should match UserDetailsExtended structure")
	s.Assert().NotEmpty(response.Data, "Users list should not be empty")
}

func (s *UserManagementAPIScenario) TestShouldGetUser() {
	testCases := []struct {
		name     string
		username string
		status   int
		expected func(user authentication.UserDetailsExtended)
	}{
		{
			name:     "ShouldReturnUser",
			username: nonAdminUsername,
			status:   http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Assert().Equal(nonAdminUsername, user.Username)
			},
		},
		{
			name:     "ShouldReturnUserGroups",
			username: nonAdminUsername,
			status:   http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Assert().Equal([]string{"dev"}, user.Groups)
			},
		},
		{
			name:     "ShouldReturnNotFoundForNonexistentUser",
			username: nonExistentUsername,
			status:   http.StatusNotFound,
		},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			s.loginAdmin()

			res, body := s.apiRequest(http.MethodGet, fmt.Sprintf("/api/admin/users/%s", tc.username), nil)
			s.Require().Equal(tc.status, res.StatusCode, string(body))

			if tc.expected != nil {
				var response adminAPIResponse[authentication.UserDetailsExtended]

				s.Require().NoError(json.Unmarshal(body, &response))
				s.Assert().Equal("OK", response.Status)

				tc.expected(response.Data)
			}
		})
	}
}

func (s *UserManagementAPIScenario) TestShouldCreateUser() {
	testCases := []struct {
		name     string
		user     map[string]any
		expected func(user authentication.UserDetailsExtended)
	}{
		{
			name: "ShouldCreateUserWithNoGroups",
			user: newTestUser([]string{}),
		},
		{
			name: "ShouldCreateUserWithSingleGroup",
			user: newTestUser([]string{"dev"}),
		},
		{
			name: "ShouldCreateUserWithMultipleGroups",
			user: newTestUser([]string{"dev", "admins"}),
		},
		{
			name: "ShouldCreateUserWithDisplayName",
			user: map[string]any{
				"username":     testUserUsername,
				"given_name":   "test",
				"family_name":  "user",
				"display_name": "Test User Display",
				"mail":         []string{testUserEmail},
				"groups":       []string{"dev"},
				"password":     testPassword,
			},
		},
		{
			name: "ShouldCreateUserWithExtraAttributes",
			user: map[string]any{
				"username":    testUserUsername,
				"given_name":  "test",
				"family_name": "user",
				"mail":        []string{testUserEmail},
				"groups":      []string{"dev"},
				"password":    testPassword,
				"extra": map[string]any{
					"employee_number": 42,
					"employee_type":   "IT",
					"test_flag":       "TRUE",
					"tags":            []string{"tag1", "tag2"},
				},
			},
			expected: func(user authentication.UserDetailsExtended) {
				s.Require().NotNil(user.Extra)
				s.Assert().Equal(float64(42), user.Extra["employee_number"])
				s.Assert().Equal("IT", user.Extra["employee_type"])
				s.Assert().Equal(true, user.Extra["test_flag"])
				s.Assert().Equal("tag1", user.Extra["tags"].([]any)[0])
			},
		},
		{
			name: "ShouldCreateUserWithTypedExtraAttributes",
			user: map[string]any{
				"username":    testUserUsername,
				"given_name":  "test",
				"family_name": "user",
				"mail":        []string{testUserEmail},
				"groups":      []string{"dev"},
				"password":    testPassword,
				"extra": map[string]any{
					"employee_number": 1001,
					"employee_type":   "Full-Time",
					"test_flag":       true,
					"tags":            []string{"engineering", "onsite"},
				},
			},
			expected: func(user authentication.UserDetailsExtended) {
				s.Require().NotNil(user.Extra)
				s.Assert().Equal(float64(1001), user.Extra["employee_number"])
				s.Assert().Equal("Full-Time", user.Extra["employee_type"])
				s.Assert().Equal(true, user.Extra["test_flag"])
				s.Assert().ElementsMatch([]any{"engineering", "onsite"}, user.Extra["tags"])
			},
		},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			s.loginAdmin()
			s.doCreateUser(tc.user)

			if tc.expected != nil {
				tc.expected(s.doGetUser(testUserUsername))
			}
		})
	}
}

func (s *UserManagementAPIScenario) TestShouldNotCreateUser() {
	testCases := []struct {
		name               string
		user               map[string]any
		groupValidation    bool
		familyNameRequired bool
	}{
		{
			name:            "ShouldFailWithNonexistentGroups",
			user:            newTestUser([]string{"dev", nonExistentGroupName}),
			groupValidation: true,
		},
		{
			name: "ShouldFailWithInvalidEmail",
			user: map[string]any{
				"username":    testUserUsername,
				"given_name":  "test",
				"family_name": "user",
				"mail":        []string{"invalid.example.com"},
				"groups":      []string{"dev"},
				"password":    testPassword,
			},
		},
		{
			name: "ShouldFailWithMissingUsername",
			user: map[string]any{
				"username":    "",
				"given_name":  "test",
				"family_name": "user",
				"mail":        []string{testUserEmail},
				"groups":      []string{"dev"},
				"password":    testPassword,
			},
		},
		{
			name: "ShouldFailWithMissingSurname",
			user: map[string]any{
				"username":    testUserUsername,
				"given_name":  "test",
				"family_name": "",
				"mail":        []string{testUserEmail},
				"groups":      []string{"dev"},
				"password":    testPassword,
			},
			familyNameRequired: true,
		},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			if tc.groupValidation {
				s.skipIfArbitraryGroups()
			}

			if tc.familyNameRequired && s.familyNameOptional {
				s.T().Skip("File provider requires a display name instead of a family name")
			}

			s.loginAdmin()

			res, body := s.apiRequest(http.MethodPost, "/api/admin/users", tc.user)
			s.Assert().Equal(http.StatusBadRequest, res.StatusCode, string(body))
		})
	}
}

func (s *UserManagementAPIScenario) TestShouldChangeUser() {
	address := map[string]any{
		"address": map[string]any{
			"street_address": "123 Main St",
			"locality":       "Springfield",
			"region":         "IL",
			"postal_code":    "62701",
			"country":        "USA",
		},
	}

	const addressMask = "street_address,locality,region,postal_code,country"

	testCases := []struct {
		name            string
		username        string
		create          map[string]any
		groups          []string
		setup           map[string]any
		setupMask       string
		body            map[string]any
		mask            string
		status          int
		groupValidation bool
		initial         func(user authentication.UserDetailsExtended)
		expected        func(user authentication.UserDetailsExtended)
	}{
		{
			name:     "ShouldUpdateDisplayName",
			username: nonAdminUsername,
			body:     map[string]any{"display_name": "Robert Dylan"},
			mask:     "display_name",
			status:   http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Assert().Equal("Robert Dylan", user.DisplayName)
			},
		},
		{
			name:     "ShouldUpdateGivenNameAndFamilyName",
			username: nonAdminUsername,
			body:     map[string]any{"given_name": "Robert", "family_name": "Smith"},
			mask:     "given_name,family_name",
			status:   http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Assert().Equal("Robert", user.GivenName)
				s.Assert().Equal("Smith", user.FamilyName)
			},
		},
		{
			name:     "ShouldUpdatePhoneNumber",
			username: nonAdminUsername,
			body:     map[string]any{"phone_number": "+1234567890"},
			mask:     "phone_number,phone_extension",
			status:   http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Assert().Equal("+1234567890", user.PhoneNumber)
			},
		},
		{
			name:     "ShouldUpdateAddressFields",
			username: nonAdminUsername,
			body:     address,
			mask:     addressMask,
			status:   http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Require().NotNil(user.Address)
				s.Assert().Equal("123 Main St", user.Address.StreetAddress)
				s.Assert().Equal("Springfield", user.Address.Locality)
				s.Assert().Equal("IL", user.Address.Region)
				s.Assert().Equal("62701", user.Address.PostalCode)
				s.Assert().Equal("USA", user.Address.Country)
			},
		},
		{
			name:      "ShouldUpdateSingleAddressField",
			username:  nonAdminUsername,
			setup:     address,
			setupMask: addressMask,
			body:      map[string]any{"address": map[string]any{"region": "CA"}},
			mask:      "region",
			status:    http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Require().NotNil(user.Address)
				s.Assert().Equal("CA", user.Address.Region)
				s.Assert().Equal("123 Main St", user.Address.StreetAddress)
				s.Assert().Equal("Springfield", user.Address.Locality)
				s.Assert().Equal("62701", user.Address.PostalCode)
				s.Assert().Equal("USA", user.Address.Country)
			},
		},
		{
			name:      "ShouldUpdateMultipleAddressFields",
			username:  nonAdminUsername,
			setup:     address,
			setupMask: addressMask,
			body:      map[string]any{"address": map[string]any{"region": "NY", "postal_code": "10001"}},
			mask:      "region,postal_code",
			status:    http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Require().NotNil(user.Address)
				s.Assert().Equal("NY", user.Address.Region)
				s.Assert().Equal("10001", user.Address.PostalCode)
				s.Assert().Equal("123 Main St", user.Address.StreetAddress)
				s.Assert().Equal("Springfield", user.Address.Locality)
				s.Assert().Equal("USA", user.Address.Country)
			},
		},
		{
			name:     "ShouldUpdateProfileURLs",
			username: nonAdminUsername,
			body: map[string]any{
				"profile": "https://example.com/bob",
				"picture": "https://example.com/bob.jpg",
				"website": "https://bobdylan.com",
			},
			mask:   "profile,picture,website",
			status: http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Require().NotNil(user.Profile)
				s.Assert().Equal("https://example.com/bob", user.Profile.String())
				s.Require().NotNil(user.Picture)
				s.Assert().Equal("https://example.com/bob.jpg", user.Picture.String())
				s.Require().NotNil(user.Website)
				s.Assert().Equal("https://bobdylan.com", user.Website.String())
			},
		},
		{
			name:     "ShouldUpdateLocaleAndZoneInfo",
			username: nonAdminUsername,
			body:     map[string]any{"locale": "en-US", "zoneinfo": "America/New_York"},
			mask:     "locale,zoneinfo",
			status:   http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Require().NotNil(user.Locale)
				s.Assert().Equal("en-US", user.Locale.String())
				s.Assert().Equal("America/New_York", user.ZoneInfo)
			},
		},
		{
			name:     "ShouldClearOptionalFields",
			username: nonAdminUsername,
			setup: map[string]any{
				"middle_name":     "James",
				"nickname":        "Bobby",
				"gender":          "male",
				"birthdate":       "1990-01-01",
				"phone_extension": "456",
			},
			setupMask: "middle_name,nickname,gender,birthdate,phone_extension",
			body:      map[string]any{},
			mask:      "middle_name,nickname,gender,birthdate,phone_extension",
			status:    http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Assert().Equal("", user.MiddleName)
				s.Assert().Equal("", user.Nickname)
				s.Assert().Equal("", user.Gender)
				s.Assert().Equal("", user.Birthdate)
				s.Assert().Equal("", user.PhoneExtension)
			},
		},
		{
			name:     "ShouldOnlyUpdateMaskedFields",
			username: nonAdminUsername,
			setup: map[string]any{
				"display_name": "Bob Dylan",
				"given_name":   "Bob",
				"family_name":  "Dylan",
				"phone_number": "+1234567890",
			},
			setupMask: "display_name,given_name,family_name,phone_number",
			body: map[string]any{
				"display_name": "Robert Dylan",
				"given_name":   "Robert",
				"family_name":  "Smith",
				"phone_number": "+9999999999",
			},
			mask:   "display_name",
			status: http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Assert().Equal("Robert Dylan", user.DisplayName)
				s.Assert().Equal("Bob", user.GivenName)
				s.Assert().Equal("Dylan", user.FamilyName)
				s.Assert().Equal("+1234567890", user.PhoneNumber)
			},
		},
		{
			name:     "ShouldUpdateMultipleFields",
			username: testUserUsername,
			create:   newTestUser([]string{"dev"}),
			body: map[string]any{
				"username":     testUserUsername,
				"given_name":   "Bob",
				"family_name":  "Dylan",
				"display_name": "Updated Bob Dylan",
				"mail":         []string{"updated@example.com"},
			},
			mask:   "given_name,family_name,display_name,mail",
			status: http.StatusOK,
		},
		{
			name:     "ShouldAddUserToExistingGroups",
			username: testUserUsername,
			create:   newTestUser([]string{"dev"}),
			body:     map[string]any{"groups": []string{"dev", "admins"}},
			mask:     "groups",
			status:   http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Assert().ElementsMatch([]string{"dev", "admins"}, user.Groups)
			},
		},
		{
			name:     "ShouldRemoveUserFromGroups",
			username: testUserUsername,
			create:   newTestUser([]string{"dev", "admins"}),
			body:     map[string]any{"groups": []string{"dev"}},
			mask:     "groups",
			status:   http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Assert().Equal([]string{"dev"}, user.Groups)
			},
		},
		{
			name:     "ShouldReplaceAllUserGroups",
			username: testUserUsername,
			create:   newTestUser([]string{"dev", "admins"}),
			groups:   []string{testGroupName},
			body:     map[string]any{"groups": []string{testGroupName}},
			mask:     "groups",
			status:   http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Assert().Equal([]string{testGroupName}, user.Groups)
			},
		},
		{
			name:            "ShouldErrorWhenAddingNonexistentGroups",
			username:        testUserUsername,
			create:          newTestUser([]string{"dev", "admins"}),
			body:            map[string]any{"groups": []string{"dev", "admins", nonExistentGroupName}},
			mask:            "groups",
			status:          http.StatusBadRequest,
			groupValidation: true,
			expected: func(user authentication.UserDetailsExtended) {
				s.Assert().ElementsMatch([]string{"dev", "admins"}, user.Groups)
			},
		},
		{
			name:     "ShouldUpdateExtraFields",
			username: testUserUsername,
			create:   newTestUser(nil),
			initial: func(user authentication.UserDetailsExtended) {
				s.Assert().Empty(user.Extra["employee_number"])
				s.Assert().Empty(user.Extra["employee_type"])
				s.Assert().Empty(user.Extra["test_flag"])
			},
			body: map[string]any{
				"extra": map[string]any{
					"employee_number": 42,
					"employee_type":   "IT",
					"test_flag":       "TRUE",
					"tags":            []string{"tag1", "tag2"},
				},
			},
			mask:   "extra.employee_number,extra.employee_type,extra.test_flag,extra.tags",
			status: http.StatusOK,
			expected: func(user authentication.UserDetailsExtended) {
				s.Require().NotNil(user.Extra)
				s.Assert().Equal(float64(42), user.Extra["employee_number"])
				s.Assert().Equal("IT", user.Extra["employee_type"])
				s.Assert().Equal(true, user.Extra["test_flag"])
				s.Assert().Equal("tag1", user.Extra["tags"].([]any)[0])
			},
		},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			if tc.groupValidation {
				s.skipIfArbitraryGroups()
			}

			s.loginAdmin()

			if tc.create != nil {
				s.doCreateUser(tc.create)
			}

			if !s.arbitraryGroups {
				for _, group := range tc.groups {
					s.apiRequest(http.MethodDelete, fmt.Sprintf("/api/admin/groups/%s", group), nil)
					s.doCreateGroup(group)
				}
			}

			if tc.setup != nil {
				res, body := s.apiRequest(http.MethodPatch, fmt.Sprintf("/api/admin/users/%s?update_mask=%s", tc.username, tc.setupMask), tc.setup)
				s.Require().Equal(http.StatusOK, res.StatusCode, string(body))
			}

			if tc.initial != nil {
				tc.initial(s.doGetUser(tc.username))
			}

			res, body := s.apiRequest(http.MethodPatch, fmt.Sprintf("/api/admin/users/%s?update_mask=%s", tc.username, tc.mask), tc.body)
			s.Assert().Equal(tc.status, res.StatusCode, "Failed to update user: %s", string(body))

			if tc.expected != nil {
				tc.expected(s.doGetUser(tc.username))
			}
		})
	}
}

func (s *UserManagementAPIScenario) TestShouldNotChangeUser() {
	const errMaskInvalid = `{"status":"KO","code":"user_update_mask_invalid","message":"The update mask is missing or contains an unsupported field."}`

	testCases := []struct {
		name     string
		body     map[string]any
		mask     string
		expected string
	}{
		{
			name: "ShouldFailWhenPasswordProvided",
			body: map[string]any{
				"password":     testPassword,
				"username":     nonAdminUsername,
				"given_name":   "Bob",
				"family_name":  "Dylan",
				"display_name": "Updated Bob Dylan",
				"mail":         []string{"updated@example.com"},
			},
			mask: "given_name,family_name,display_name,mail,password",
		},
		{
			name: "ShouldFailWithInvalidEmail",
			body: map[string]any{
				"username":     nonAdminUsername,
				"given_name":   "Bob",
				"family_name":  "Dylan",
				"display_name": "Updated Bob Dylan",
				"mail":         []string{"invalid.example.com"},
			},
			mask: "given_name,family_name,display_name,mail",
		},
		{
			name:     "ShouldRequireUpdateMask",
			body:     map[string]any{"display_name": "Robert Dylan"},
			expected: errMaskInvalid,
		},
		{
			name:     "ShouldRejectInvalidFieldInMask",
			body:     map[string]any{"display_name": "Robert Dylan"},
			mask:     "invalid_field",
			expected: errMaskInvalid,
		},
		{
			name:     "ShouldRejectPasswordInMask",
			body:     map[string]any{"password": "newpassword"},
			mask:     "password",
			expected: `{"status":"KO","code":"user_password_modify_unsupported","message":"Password modification is not supported. Use the password change endpoint."}`,
		},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			s.loginAdmin()

			path := fmt.Sprintf("/api/admin/users/%s", nonAdminUsername)

			if tc.mask != "" {
				path = fmt.Sprintf("%s?update_mask=%s", path, tc.mask)
			}

			res, body := s.apiRequest(http.MethodPatch, path, tc.body)
			s.Assert().Equal(http.StatusBadRequest, res.StatusCode, string(body))

			if tc.expected != "" {
				s.Assert().JSONEq(tc.expected, string(body))
			}
		})
	}
}

func (s *UserManagementAPIScenario) TestShouldDeleteUser() {
	testCases := []struct {
		name       string
		create     bool
		identifier string
		status     int
		expected   string
		byEmail    bool
	}{
		{
			name:       "ShouldDeleteUser",
			create:     true,
			identifier: testUserUsername,
			status:     http.StatusOK,
		},
		{
			name:       "ShouldDeleteCanonicalUserByEmail",
			create:     true,
			identifier: url.PathEscape(testUserEmail),
			status:     http.StatusOK,
			byEmail:    true,
		},
		{
			name:       "ShouldReturnNotFoundForNonexistentUser",
			identifier: nonExistentUsername,
			status:     http.StatusNotFound,
			expected:   `{"status":"KO","code":"user_not_found","message":"User not found."}`,
		},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			if tc.byEmail && s.emailSearchDisabled {
				s.T().Skip("File provider resolves users by email only when search by email is enabled")
			}

			s.loginAdmin()

			if tc.create {
				s.doCreateUser(newTestUser([]string{"dev"}))
			}

			res, body := s.apiRequest(http.MethodDelete, fmt.Sprintf("/api/admin/users/%s", tc.identifier), nil)
			s.Assert().Equal(tc.status, res.StatusCode, string(body))

			if tc.expected != "" {
				s.Assert().JSONEq(tc.expected, string(body))
			}

			if tc.create {
				res, body = s.apiRequest(http.MethodDelete, fmt.Sprintf("/api/admin/users/%s", tc.identifier), nil)
				s.Assert().Equal(http.StatusNotFound, res.StatusCode, "Deleting an already deleted user should return not found: %s", string(body))

				res, body = s.apiRequest(http.MethodGet, fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)
				s.Assert().Equal(http.StatusNotFound, res.StatusCode, string(body))
			}
		})
	}
}

func (s *UserManagementAPIScenario) TestShouldRequireAdminElevation() {
	testCases := []struct {
		name     string
		setup    func()
		expected adminAPIElevatedForbidden
	}{
		{
			name: "ShouldRefuseAdminRouteAtOneFactor",
			setup: func() {
				s.login(adminUsername, adminPassword)
			},
			expected: adminAPIElevatedForbidden{Reauthentication: true},
		},
		{
			name: "ShouldRefuseAdminRouteWithUserElevationOnly",
			setup: func() {
				s.login(adminUsername, adminPassword)
				s.doSecondFactor(adminUsername)
				s.doUserElevation(s.doGetUserEmail(adminUsername))

				res, body := s.apiRequest(http.MethodGet, "/api/admin/session/elevation", nil)
				s.Require().Equal(http.StatusOK, res.StatusCode, string(body))

				var state adminAPIResponse[adminAPIElevationState]

				s.Require().NoError(json.Unmarshal(body, &state))
				s.Assert().False(state.Data.Elevated)
			},
			expected: adminAPIElevatedForbidden{AdminElevation: true},
		},
		{
			name: "ShouldRefuseRequestWithNoCode",
			setup: func() {
				s.login(adminUsername, adminPassword)
				s.doSecondFactor(adminUsername)

				res, body := s.apiRequest(http.MethodPut, "/api/admin/session/elevation", map[string]any{})
				s.Assert().Equal(http.StatusBadRequest, res.StatusCode, string(body))

				res, body = s.apiRequest(http.MethodPut, "/api/admin/session/elevation", map[string]any{"otc": ""})
				s.Assert().Equal(http.StatusBadRequest, res.StatusCode, string(body))
			},
			expected: adminAPIElevatedForbidden{AdminElevation: true},
		},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			// Registers the administrator's TOTP credential the setup's second factor relies on.
			s.loginAdmin()

			tc.setup()

			res, body := s.apiRequest(http.MethodGet, "/api/admin/users", nil)
			s.Require().Equal(http.StatusForbidden, res.StatusCode, string(body))

			var response adminAPIResponse[adminAPIElevatedForbidden]

			s.Require().NoError(json.Unmarshal(body, &response))
			s.Assert().Equal(adminAPIResponse[adminAPIElevatedForbidden]{Status: "KO", Data: tc.expected}, response)
		})
	}
}

func (s *UserManagementAPIScenario) TestShouldRefuseDemotedAdminOnNextRequest() {
	s.loginAdmin()

	groups := s.doGetUser(nonAdminUsername).Groups
	s.Require().NotContains(groups, adminGroupName)

	defer s.doSetUserGroups(nonAdminUsername, groups)

	s.doSetUserGroups(nonAdminUsername, append(append([]string{}, groups...), adminGroupName))

	s.login(nonAdminUsername, nonAdminPassword)
	s.doAdminElevation(nonAdminUsername)

	res, body := s.apiRequest(http.MethodGet, "/api/admin/users", nil)
	s.Require().Equal(http.StatusOK, res.StatusCode, string(body))

	demoted := cloneCookies(s.cookies)

	s.doSetUserGroups(nonAdminUsername, groups)

	s.logout()
	s.cookies = demoted

	res, body = s.apiRequest(http.MethodGet, "/api/admin/users", nil)
	s.Assert().Equal(http.StatusForbidden, res.StatusCode, string(body))

	res, body = s.apiRequest(http.MethodGet, "/api/admin/session/elevation", nil)
	s.Assert().Equal(http.StatusForbidden, res.StatusCode, string(body))
}

func (s *UserManagementAPIScenario) doSetUserGroups(username string, groups []string) {
	s.loginAdmin()

	res, body := s.apiRequest(http.MethodPatch, fmt.Sprintf("/api/admin/users/%s?update_mask=groups", username), map[string]any{"groups": groups})
	s.Require().Equal(http.StatusOK, res.StatusCode, string(body))
}

func newTestUser(groups []string) map[string]any {
	user := map[string]any{
		"username":    testUserUsername,
		"given_name":  "test",
		"family_name": "user",
		"mail":        []string{testUserEmail},
		"password":    testPassword,
	}

	if groups != nil {
		user["groups"] = groups
	}

	return user
}
