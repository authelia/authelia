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

func (s *UserManagementOpenLDAPScenario) Test_NewUserPOST_OpenLDAP_ShouldCreateNewUser() {
	s.loginAdmin()

	username := "testuser-create"

	_, _ = s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", username), nil)

	newUser := map[string]interface{}{
		"username":    username,
		"given_name":  "test",
		"family_name": "user",
		"mail":        []string{"testuser@example.com"},
		"groups":      []string{"dev"},
		"password":    "password",
	}

	res, body := s.apiRequest("POST", "/api/admin/users", newUser)
	s.Assert().Equal(http.StatusCreated, res.StatusCode,
		fmt.Sprintf("Failed to create user: %s", string(body)))

	s.apiRequest("DELETE", "/api/admin/users/testuser-create", nil)
}

func (s *UserManagementOpenLDAPScenario) Test_ChangeUserPATCH_OpenLDAP_ShouldUpdateUser() {
	s.loginAdmin()

	username := nonAdminUsername
	updateData := map[string]interface{}{
		"username":     username,
		"given_name":   "Bob",
		"family_name":  "Dylan",
		"display_name": "Updated Bob Dylan",
		"mail":         []string{"updated@example.com"},
	}

	res, body := s.apiRequest("PATCH", fmt.Sprintf("/api/admin/users/%s?update_mask=given_name,family_name,display_name,mail", username), updateData)

	s.Assert().Equal(http.StatusOK, res.StatusCode,
		fmt.Sprintf("Failed to update user: %s", string(body)))
}

func (s *UserManagementOpenLDAPScenario) Test_DeleteUserDELETE_OpenLDAP_ShouldDeleteUser() {
	s.loginAdmin()

	username := testUserUsername

	s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", username), nil)

	newUser := map[string]interface{}{
		"username":    username,
		"given_name":  "test",
		"family_name": "user",
		"mail":        []string{"testuser@example.com"},
		"groups":      []string{"dev"},
		"password":    "password",
	}

	res, body := s.apiRequest("POST", "/api/admin/users", newUser)
	s.Assert().Equal(http.StatusCreated, res.StatusCode,
		fmt.Sprintf("Failed to create user: %s", string(body)))

	res, body = s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", username), nil)

	s.Assert().Equal(http.StatusOK, res.StatusCode,
		fmt.Sprintf("Failed to delete user: %s", string(body)))

	res, _ = s.apiRequest("GET", fmt.Sprintf("/api/admin/users/%s", username), nil)
	s.Assert().Equal(http.StatusNotFound, res.StatusCode)
}

func (s *UserManagementOpenLDAPScenario) Test_NewUserPOST_OpenLDAP_ShouldFailWithMissingUsername() {
	s.loginAdmin()

	newUser := map[string]interface{}{
		"username":    "",
		"given_name":  "test",
		"family_name": "user",
		"mail":        []string{"testuser@example.com"},
		"groups":      []string{"dev"},
		"password":    "password",
	}

	res, _ := s.apiRequest("POST", "/api/admin/users", newUser)
	s.Assert().Equal(http.StatusBadRequest, res.StatusCode)
}

func (s *UserManagementOpenLDAPScenario) Test_NewUserPOST_OpenLDAP_ShouldFailWithMissingSurname() {
	s.loginAdmin()

	newUser := map[string]interface{}{
		"username":    testUserUsername,
		"given_name":  "test",
		"family_name": "",
		"mail":        []string{"testuser@example.com"},
		"groups":      []string{"dev"},
		"password":    "password",
	}

	res, _ := s.apiRequest("POST", "/api/admin/users", newUser)
	s.Assert().Equal(http.StatusBadRequest, res.StatusCode)
}
