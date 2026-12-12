// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

type OIDCSuite struct {
	*RodSuite
}

func NewOIDCSuite() *OIDCSuite {
	return &OIDCSuite{
		RodSuite: NewRodSuite(oidcSuiteName),
	}
}

func (s *OIDCSuite) TestOIDCScenario() {
	suite.Run(s.T(), NewOIDCScenario())
}

func (s *OIDCSuite) TestForwardedHeadersScenario() {
	suite.Run(s.T(), NewForwardedHeadersScenario())
}

func (s *OIDCSuite) TestOIDCClientCredentialsScenario() {
	suite.Run(s.T(), NewOIDCClientCredentialsScenario())
}

func (s *OIDCSuite) TestOIDCIdentityAssertionScenario() {
	suite.Run(s.T(), NewOIDCIdentityAssertionScenario())
}

func (s *OIDCSuite) TestOIDCRefreshTokenGracePeriodScenario() {
	suite.Run(s.T(), NewOIDCRefreshTokenGracePeriodScenario())
}

func TestOIDCSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewOIDCSuite())
}
