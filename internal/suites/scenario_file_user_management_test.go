// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"fmt"
	"net/http"
)

type UserManagementFileScenario struct {
	UserManagementAPIScenario
}

func NewUserManagementFileScenario() *UserManagementFileScenario {
	return &UserManagementFileScenario{
		UserManagementAPIScenario: UserManagementAPIScenario{
			arbitraryGroups:     true,
			emailSearchDisabled: true,
			familyNameOptional:  true,
		},
	}
}

func (s *UserManagementFileScenario) SetupSuite() {
	s.UserManagementAPIScenario.SetupSuite()
}

func (s *UserManagementFileScenario) SetupTest() {
	s.UserManagementAPIScenario.SetupTest()
}

func (s *UserManagementFileScenario) TestShouldAcceptArbitraryGroups() {
	testCases := []struct {
		name   string
		groups []string
		update []string
	}{
		{
			name:   "ShouldCreateUserWithArbitraryGroups",
			groups: []string{"newgroup1", "newgroup2", "arbitrary-group"},
		},
		{
			name:   "ShouldUpdateToArbitraryGroups",
			groups: []string{"group1"},
			update: []string{"arbitrary-group-1", "arbitrary-group-2", "new-group"},
		},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			s.loginAdmin()
			s.doCreateUser(newTestUser(tc.groups))

			if tc.update == nil {
				return
			}

			res, body := s.apiRequest(http.MethodPatch, fmt.Sprintf("/api/admin/users/%s?update_mask=groups", testUserUsername), map[string]any{"groups": tc.update})
			s.Assert().Equal(http.StatusOK, res.StatusCode, "Failed to update user with arbitrary groups: %s", string(body))
		})
	}
}
