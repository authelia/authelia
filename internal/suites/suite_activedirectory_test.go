// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

type ActiveDirectorySuite struct {
	*RodSuite
}

func NewActiveDirectorySuite() *ActiveDirectorySuite {
	return &ActiveDirectorySuite{
		RodSuite: NewRodSuite(activedirectorySuiteName),
	}
}

func (s *ActiveDirectorySuite) Test1FAScenario() {
	suite.Run(s.T(), New1FAScenario())
}

func (s *ActiveDirectorySuite) Test2FATOTPScenario() {
	suite.Run(s.T(), New2FATOTPScenario())
}

func (s *ActiveDirectorySuite) TestResetPassword() {
	suite.Run(s.T(), NewResetPasswordScenario())
}

func (s *ActiveDirectorySuite) TestChangePasswordScenario() {
	suite.Run(s.T(), NewChangePasswordScenario(NewPasswordChangeRequiredActiveDirectoryBackend()))
}

func (s *ActiveDirectorySuite) TestPasswordComplexity() {
	suite.Run(s.T(), NewPasswordComplexityScenario())
}

func (s *ActiveDirectorySuite) TestSigninEmailScenario() {
	suite.Run(s.T(), NewSigninEmailScenario())
}

func (s *ActiveDirectorySuite) TestUserManagement() {
	suite.Run(s.T(), NewUserManagementActiveDirectoryScenario())
}

func TestActiveDirectorySuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewActiveDirectorySuite())
}
