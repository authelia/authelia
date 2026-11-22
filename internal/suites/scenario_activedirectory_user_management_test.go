// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/authelia/authelia/v4/internal/authentication"
)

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

func TestUserManagementActiveDirectoryScenario(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewUserManagementActiveDirectoryScenario())
}

func (s *UserManagementActiveDirectoryScenario) Test_NewUserPOST_ActiveDirectory_ShouldCreateNewUser() {
	s.loginAdmin()

	_, _ = s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)

	newUser := map[string]interface{}{
		"username":    testUserUsername,
		"given_name":  "test",
		"family_name": "user",
		"mail":        []string{"testuser@example.com"},
		"groups":      []string{"dev"},
		"password":    "password",
	}

	res, body := s.apiRequest("POST", "/api/admin/users", newUser)
	s.Assert().Equal(http.StatusCreated, res.StatusCode,
		fmt.Sprintf("Failed to create user: %s", string(body)))

	s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)
}

func (s *UserManagementActiveDirectoryScenario) Test_ChangeUserPATCH_ActiveDirectory_ShouldUpdateUser() {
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

func (s *UserManagementActiveDirectoryScenario) Test_DeleteUserDELETE_ActiveDirectory_ShouldDeleteUser() {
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

func (s *UserManagementActiveDirectoryScenario) Test_NewUserPOST_ActiveDirectory_ShouldFailWithMissingUsername() {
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

func (s *UserManagementActiveDirectoryScenario) Test_NewUserPOST_ActiveDirectory_ShouldFailWithMissingSurname() {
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

func (s *UserManagementActiveDirectoryScenario) Test_NewUserPOST_ActiveDirectory_ShouldCreateUserWithDisplayNameAsCN() {
	s.loginAdmin()

	_, _ = s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)

	newUser := map[string]interface{}{
		"username":     testUserUsername,
		"given_name":   "test",
		"family_name":  "user",
		"display_name": "Test User Display",
		"mail":         []string{"testuser@example.com"},
		"groups":       []string{"dev"},
		"password":     "password",
	}

	res, body := s.apiRequest("POST", "/api/admin/users", newUser)
	s.Assert().Equal(http.StatusCreated, res.StatusCode,
		fmt.Sprintf("Failed to create user: %s", string(body)))

	s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)
}

func (s *UserManagementActiveDirectoryScenario) Test_NewUserPOST_ActiveDirectory_ShouldCreateUserWithADExtraAttributes() {
	s.loginAdmin()

	_, _ = s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)

	newUser := map[string]interface{}{
		"username":    testUserUsername,
		"given_name":  "test",
		"family_name": "user",
		"mail":        []string{"testuser@example.com"},
		"groups":      []string{"dev"},
		"password":    "password",
		"extra": map[string]interface{}{
			"employee_number": 1001,
			"employee_type":   "Full-Time",
			"test_flag":       true,
			"tags":            []string{"engineering", "onsite"},
		},
	}

	res, body := s.apiRequest("POST", "/api/admin/users", newUser)
	s.Require().Equal(http.StatusCreated, res.StatusCode,
		fmt.Sprintf("Failed to create user with AD extra attributes: %s", string(body)))

	res, body = s.apiRequest("GET", fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)
	s.Require().Equal(http.StatusOK, res.StatusCode)

	var response struct {
		Status string                             `json:"status"`
		Data   authentication.UserDetailsExtended `json:"data"`
	}

	s.Require().NoError(json.Unmarshal(body, &response))
	s.Require().NotNil(response.Data.Extra)
	s.Assert().Equal(float64(1001), response.Data.Extra["employee_number"])
	s.Assert().Equal("Full-Time", response.Data.Extra["employee_type"])
	s.Assert().Equal(true, response.Data.Extra["test_flag"])
	s.Assert().ElementsMatch([]any{"engineering", "onsite"}, response.Data.Extra["tags"])

	s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)
}
