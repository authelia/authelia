// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/authelia/authelia/v4/internal/authentication"
)

type UserManagementFileScenario struct {
	UserManagementAPIScenario
}

func NewUserManagementFileScenario() *UserManagementFileScenario {
	return &UserManagementFileScenario{}
}

func (s *UserManagementFileScenario) SetupSuite() {
	s.UserManagementAPIScenario.SetupSuite()
}

func (s *UserManagementFileScenario) SetupTest() {
	s.UserManagementAPIScenario.SetupTest()
}

func TestUserManagementFileScenario(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewUserManagementFileScenario())
}

func (s *UserManagementFileScenario) Test_NewUserPOST_ShouldErrorWhenCreatingUserWithNonexistentGroups() {
	s.T().Skip("File provider allows arbitrary group names")
}

func (s *UserManagementFileScenario) Test_ChangeUserPATCH_ShouldReplaceAllUserGroups() {
	s.loginAdmin()

	res, _ := s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)
	s.Assert().Equal(http.StatusOK, res.StatusCode)

	newUser := map[string]interface{}{
		"username":    testUserUsername,
		"given_name":  "test",
		"family_name": "user",
		"mail":        []string{"test-user@example.com"},
		"groups":      []string{"dev", "admins"},
		"password":    testPassword,
	}

	res, body := s.apiRequest("POST", "/api/admin/users", newUser)
	s.Assert().Equal(http.StatusCreated, res.StatusCode,
		fmt.Sprintf("Failed to create user: %s", string(body)))

	username := testUserUsername
	updateData := map[string]interface{}{
		"groups": []string{testGroupName},
	}

	res, body = s.apiRequest("PATCH", fmt.Sprintf("/api/admin/users/%s?update_mask=groups", username), updateData)

	s.Assert().Equal(http.StatusOK, res.StatusCode,
		fmt.Sprintf("Failed to update user: %s", string(body)))

	res, body = s.apiRequest("GET", fmt.Sprintf("/api/admin/users/%s", username), nil)
	s.Assert().Equal(http.StatusOK, res.StatusCode)

	var response struct {
		Status string                             `json:"status"`
		Data   authentication.UserDetailsExtended `json:"data"`
	}

	err := json.Unmarshal(body, &response)
	s.Assert().NoError(err)
	s.Assert().Equal([]string{testGroupName}, response.Data.Groups)

	res, _ = s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)
	s.Assert().Equal(http.StatusOK, res.StatusCode)
}

func (s *UserManagementFileScenario) Test_ChangeUserPATCH_ShouldErrorWhenAddingNonexistentGroups() {
	s.T().Skip("File provider allows arbitrary group names")
}

func (s *UserManagementFileScenario) Test_NewUserPOST_File_ShouldCreateUserWithArbitraryGroups() {
	s.loginAdmin()

	s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)

	newUser := map[string]interface{}{
		"username":    testUserUsername,
		"given_name":  "test",
		"family_name": "user",
		"mail":        []string{"test-user@example.com"},
		"groups":      []string{"newgroup1", "newgroup2", "arbitrary-group"},
		"password":    "password",
	}

	res, body := s.apiRequest("POST", "/api/admin/users", newUser)
	s.Assert().Equal(http.StatusCreated, res.StatusCode,
		fmt.Sprintf("Failed to create user with arbitrary groups: %s", string(body)))

	res, body = s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)
	s.Assert().Equal(http.StatusOK, res.StatusCode,
		fmt.Sprintf("Failed to delete user: %s", string(body)))
}

func (s *UserManagementFileScenario) Test_ChangeUserPATCH_File_ShouldUpdateToArbitraryGroups() {
	s.loginAdmin()

	res, _ := s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)
	s.Assert().Equal(http.StatusOK, res.StatusCode)

	newUser := map[string]interface{}{
		"username":    testUserUsername,
		"given_name":  "test",
		"family_name": "user",
		"mail":        []string{"test-user@example.com"},
		"groups":      []string{"group1"},
		"password":    testPassword,
	}

	res, body := s.apiRequest("POST", "/api/admin/users", newUser)
	s.Assert().Equal(http.StatusCreated, res.StatusCode,
		fmt.Sprintf("Failed to create user: %s", string(body)))

	username := testUserUsername
	updateData := map[string]interface{}{
		"groups": []string{"arbitrary-group-1", "arbitrary-group-2", "new-group"},
	}

	res, body = s.apiRequest("PATCH", fmt.Sprintf("/api/admin/users/%s?update_mask=groups", username), updateData)

	s.Assert().Equal(http.StatusOK, res.StatusCode,
		fmt.Sprintf("Failed to update user with arbitrary groups: %s", string(body)))

	res, _ = s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)
	s.Assert().Equal(http.StatusOK, res.StatusCode)
}

func (s *UserManagementFileScenario) Test_DeleteUserDELETE_ShouldDeleteCanonicalUserByEmail() {
	s.T().Skip("File provider resolves users by email only when search by email is enabled")
}
