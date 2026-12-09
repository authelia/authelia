// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/suite"
)

func TestUserManagementOpenLDAPScenario(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewUserManagementOpenLDAPScenario())
}

type UserManagementOpenLDAPScenario struct {
	UserManagementAPIScenario
}

func NewUserManagementOpenLDAPScenario() *UserManagementOpenLDAPScenario {
	return &UserManagementOpenLDAPScenario{}
}

func (s *UserManagementOpenLDAPScenario) SetupSuite() {
	s.UserManagementAPIScenario.SetupSuite()
}

func (s *UserManagementOpenLDAPScenario) SetupTest() {
	s.UserManagementAPIScenario.SetupTest()
}

func (s *UserManagementOpenLDAPScenario) TestShouldCreateOpenLDAPUser() {
	testCases := []struct {
		name   string
		user   map[string]any
		status int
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
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			s.loginAdmin()

			res, body := s.apiRequest(http.MethodPost, "/api/admin/users", tc.user)
			s.Assert().Equal(tc.status, res.StatusCode, string(body))
		})
	}
}

func (s *UserManagementOpenLDAPScenario) TestShouldChangeOpenLDAPUser() {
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
