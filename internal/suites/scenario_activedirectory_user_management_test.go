// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/authelia/authelia/v4/internal/authentication"
)

func TestUserManagementActiveDirectoryScenario(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewUserManagementActiveDirectoryScenario())
}

type UserManagementActiveDirectoryScenario struct {
	UserManagementAPIScenario
}

func NewUserManagementActiveDirectoryScenario() *UserManagementActiveDirectoryScenario {
	return &UserManagementActiveDirectoryScenario{}
}

func (s *UserManagementActiveDirectoryScenario) SetupSuite() {
	s.UserManagementAPIScenario.SetupSuite()
}

func (s *UserManagementActiveDirectoryScenario) SetupTest() {
	s.UserManagementAPIScenario.SetupTest()
}

func (s *UserManagementActiveDirectoryScenario) TestShouldCreateActiveDirectoryUser() {
	testCases := []struct {
		name     string
		user     map[string]any
		status   int
		expected func(user authentication.UserDetailsExtended)
	}{
		{
			name:   "ShouldCreateNewUser",
			user:   newTestUser([]string{"dev"}),
			status: http.StatusCreated,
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
			status: http.StatusBadRequest,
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
			status: http.StatusBadRequest,
		},
		{
			name: "ShouldCreateUserWithDisplayNameAsCN",
			user: map[string]any{
				"username":     testUserUsername,
				"given_name":   "test",
				"family_name":  "user",
				"display_name": "Test User Display",
				"mail":         []string{testUserEmail},
				"groups":       []string{"dev"},
				"password":     testPassword,
			},
			status: http.StatusCreated,
		},
		{
			name: "ShouldCreateUserWithADExtraAttributes",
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
			status: http.StatusCreated,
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

			res, body := s.apiRequest(http.MethodPost, "/api/admin/users", tc.user)
			s.Require().Equal(tc.status, res.StatusCode, string(body))

			if tc.expected != nil {
				tc.expected(s.doGetUser(testUserUsername))
			}
		})
	}
}

func (s *UserManagementActiveDirectoryScenario) TestShouldChangeActiveDirectoryUser() {
	s.loginAdmin()
	s.doCreateUser(newTestUser([]string{"dev"}))

	updateData := map[string]any{
		"username":     testUserUsername,
		"given_name":   "Bob",
		"family_name":  "Dylan",
		"display_name": "Updated Bob Dylan",
		"mail":         []string{"updated@example.com"},
	}

	res, body := s.apiRequest(http.MethodPatch, fmt.Sprintf("/api/admin/users/%s?update_mask=given_name,family_name,display_name,mail", testUserUsername), updateData)
	s.Assert().Equal(http.StatusOK, res.StatusCode, "Failed to update user: %s", string(body))
}
