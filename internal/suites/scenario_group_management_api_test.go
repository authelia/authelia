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

type GroupManagementAPIScenario struct {
	AdminAPIScenario
}

func NewGroupManagementAPIScenario() *GroupManagementAPIScenario {
	return &GroupManagementAPIScenario{}
}

func (s *GroupManagementAPIScenario) SetupTest() {
	s.logout()
	s.cleanupTestFixtures()
}

func (s *GroupManagementAPIScenario) TearDownTest() {
	s.logout()
	s.cleanupTestFixtures()
}

func (s *GroupManagementAPIScenario) SetupSubTest() {
	s.logout()
	s.cleanupTestFixtures()
}

func (s *GroupManagementAPIScenario) TearDownSubTest() {
	s.logout()
	s.cleanupTestFixtures()
}

func (s *GroupManagementAPIScenario) cleanupTestFixtures() {
	s.loginAdmin()
	s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", testUserUsername), nil)
	s.apiRequest("DELETE", fmt.Sprintf("/api/admin/users/%s", testUserUsername2), nil)
	s.apiRequest("DELETE", fmt.Sprintf("/api/admin/groups/%s", testGroupName), nil)
	s.apiRequest("DELETE", fmt.Sprintf("/api/admin/groups/%s", testGroupName2), nil)
	s.logout()
}

func (s *GroupManagementAPIScenario) TestShouldRefuseUnauthorizedRequests() {
	testCases := []struct {
		name     string
		username string
		method   string
		path     string
		body     any
	}{
		{
			name:     "ListGroupsAsNonAdmin",
			username: nonAdminUsername,
			method:   http.MethodGet,
			path:     "/api/admin/groups",
		},
		{
			name:     "CreateGroupAsNonAdmin",
			username: nonAdminUsername,
			method:   http.MethodPost,
			path:     "/api/admin/groups",
			body:     map[string]any{"name": testGroupName},
		},
		{
			name:     "DeleteGroupAsNonAdmin",
			username: nonAdminUsername,
			method:   http.MethodDelete,
			path:     "/api/admin/groups/dev",
		},
		{
			name:   "ListGroupsAsAnonymous",
			method: http.MethodGet,
			path:   "/api/admin/groups",
		},
		{
			name:   "CreateGroupAsAnonymous",
			method: http.MethodPost,
			path:   "/api/admin/groups",
			body:   map[string]any{"name": testGroupName},
		},
		{
			name:   "DeleteGroupAsAnonymous",
			method: http.MethodDelete,
			path:   "/api/admin/groups/dev",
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

func (s *GroupManagementAPIScenario) TestShouldListGroups() {
	s.loginAdmin()

	s.Assert().NotEmpty(s.doGetGroups(), "Groups list should not be empty")
}

func (s *GroupManagementAPIScenario) TestShouldCountGroupMembers() {
	s.loginAdmin()

	s.doCreateGroup(testGroupName)

	for _, username := range []string{testUserUsername, testUserUsername2} {
		s.doCreateUser(map[string]any{
			"username":    username,
			"given_name":  "Test",
			"family_name": "User",
			"mail":        []string{fmt.Sprintf("%s@example.com", username)},
			"password":    testPassword,
		})

		res, body := s.apiRequest(http.MethodPatch, fmt.Sprintf("/api/admin/users/%s?update_mask=groups", username), map[string]any{"groups": []string{testGroupName}})
		s.Require().Equal(http.StatusOK, res.StatusCode, "Failed to update user groups: %s", string(body))
	}

	res, body := s.apiRequest(http.MethodGet, "/api/admin/users", nil)
	s.Require().Equal(http.StatusOK, res.StatusCode, string(body))

	var response adminAPIResponse[[]authentication.UserDetailsExtended]

	s.Require().NoError(json.Unmarshal(body, &response))

	members := 0

	for _, user := range response.Data {
		for _, group := range user.Groups {
			if group == testGroupName {
				members++

				break
			}
		}
	}

	s.Assert().Equal(2, members, "Group should have 2 members")
}

func (s *GroupManagementAPIScenario) TestShouldCreateGroup() {
	testCases := []struct {
		name  string
		group string
	}{
		{"ShouldCreateGroup", testGroupName},
		{"ShouldCreateGroupWithDashes", "test-group-with-dashes"},
		{"ShouldCreateGroupWithUnderscores", "test_group_with_underscores"},
		{"ShouldCreateGroupWithDots", "test.group.with.dots"},
		{"ShouldCreateGroupWithoutLDAPSpecialCharacters", "test-group-safe"},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			s.loginAdmin()

			s.apiRequest(http.MethodDelete, fmt.Sprintf("/api/admin/groups/%s", tc.group), nil)

			defer s.apiRequest(http.MethodDelete, fmt.Sprintf("/api/admin/groups/%s", tc.group), nil)

			s.doCreateGroup(tc.group)
			s.Assert().Contains(s.doGetGroups(), tc.group)
		})
	}
}

func (s *GroupManagementAPIScenario) TestShouldNotCreateGroup() {
	testCases := []struct {
		name     string
		group    string
		existing bool
		status   int
	}{
		{"ShouldFailWithMissingRequiredFields", "", false, http.StatusBadRequest},
		{"ShouldFailWithDuplicateGroupName", testGroupName, true, http.StatusConflict},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			s.loginAdmin()

			if tc.existing {
				s.doCreateGroup(tc.group)
			}

			res, body := s.apiRequest(http.MethodPost, "/api/admin/groups", map[string]any{"name": tc.group})
			s.Assert().Equal(tc.status, res.StatusCode, string(body))
		})
	}
}

func (s *GroupManagementAPIScenario) TestShouldDeleteGroup() {
	testCases := []struct {
		name   string
		group  string
		create bool
		member bool
		status int
	}{
		{"ShouldRemoveGroup", testGroupName, true, false, http.StatusOK},
		{"ShouldRemoveGroupFromAssignedUsers", testGroupName, true, true, http.StatusOK},
		{"ShouldReturnNotFoundForNonexistentGroup", nonExistentGroupName, false, false, http.StatusNotFound},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			s.loginAdmin()

			if tc.create {
				s.doCreateGroup(tc.group)
				s.Require().Contains(s.doGetGroups(), tc.group, "Group should exist before deletion")
			}

			if tc.member {
				s.doCreateUser(newTestUser(nil))

				res, body := s.apiRequest(http.MethodPatch, fmt.Sprintf("/api/admin/users/%s?update_mask=groups", testUserUsername), map[string]any{"groups": []string{tc.group}})
				s.Require().Equal(http.StatusOK, res.StatusCode, "Failed to update user groups: %s", string(body))
				s.Require().Contains(s.doGetUser(testUserUsername).Groups, tc.group, "User should be in the group")
			}

			res, body := s.apiRequest(http.MethodDelete, fmt.Sprintf("/api/admin/groups/%s", tc.group), nil)
			s.Assert().Equal(tc.status, res.StatusCode, string(body))

			if tc.status != http.StatusOK {
				return
			}

			s.Assert().NotContains(s.doGetGroups(), tc.group, "Group should not exist after deletion")

			res, body = s.apiRequest(http.MethodDelete, fmt.Sprintf("/api/admin/groups/%s", tc.group), nil)
			s.Assert().Equal(http.StatusNotFound, res.StatusCode, "Deleting a non-existent group should return not found: %s", string(body))

			if tc.member {
				s.Assert().NotContains(s.doGetUser(testUserUsername).Groups, tc.group, "User should not have the deleted group")
			}
		})
	}
}
