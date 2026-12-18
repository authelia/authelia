// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

type EnvoySuite struct {
	*RodSuite
}

func NewEnvoySuite() *EnvoySuite {
	return &EnvoySuite{
		RodSuite: NewRodSuite(envoySuiteName),
	}
}

func (s *EnvoySuite) Test1FAScenario() {
	suite.Run(s.T(), New1FAScenario())
}

func (s *EnvoySuite) TestAccessDeniedScenario() {
	suite.Run(s.T(), NewAccessDeniedScenario())
}

func (s *EnvoySuite) Test2FATOTPScenario() {
	suite.Run(s.T(), New2FATOTPScenario())
}

func (s *EnvoySuite) TestCustomHeaders() {
	suite.Run(s.T(), NewCustomHeadersScenario())
}

func (s *EnvoySuite) TestMutualTLSHeadersScenario() {
	suite.Run(s.T(), NewMutualTLSHeadersScenario(schema.MTLSImplementationEnvoy, false))
}

func (s *EnvoySuite) TestResetPasswordScenario() {
	suite.Run(s.T(), NewResetPasswordScenario())
}

func TestEnvoySuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewEnvoySuite())
}
