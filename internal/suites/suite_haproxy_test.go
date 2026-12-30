// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

type HAProxySuite struct {
	*RodSuite
}

func NewHAProxySuite() *HAProxySuite {
	return &HAProxySuite{
		RodSuite: NewRodSuite(haproxySuiteName),
	}
}

func (s *HAProxySuite) Test1FAScenario() {
	suite.Run(s.T(), New1FAScenario())
}

func (s *HAProxySuite) TestAccessDeniedScenario() {
	suite.Run(s.T(), NewAccessDeniedScenario())
}

func (s *HAProxySuite) Test2FATOTPScenario() {
	suite.Run(s.T(), New2FATOTPScenario())
}

func (s *HAProxySuite) TestCustomHeaders() {
	suite.Run(s.T(), NewCustomHeadersScenario())
}

func (s *HAProxySuite) TestMutualTLSHeadersScenario() {
	suite.Run(s.T(), NewMutualTLSHeadersScenario(schema.MTLSImplementationHAProxy, false))
}

func (s *HAProxySuite) TestShouldRemoveForgedRemoteHeaders() {
	verifyForgedRemoteHeadersRemoved(s.T())
}

func TestHAProxySuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewHAProxySuite())
}
