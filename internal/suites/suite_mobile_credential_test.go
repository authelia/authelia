// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

type MobileCredentialSuite struct {
	*BaseSuite
}

func NewMobileCredentialSuite() *MobileCredentialSuite {
	return &MobileCredentialSuite{
		BaseSuite: &BaseSuite{
			Name: mobileCredentialSuiteName,
		},
	}
}

func (s *MobileCredentialSuite) TestMobileCredentialScenario() {
	suite.Run(s.T(), NewMobileCredentialScenario(2, true, false))
}

func (s *MobileCredentialSuite) TestAvailableMethodsScenario() {
	suite.Run(s.T(), NewAvailableMethodsScenario([]string{
		"TIME-BASED ONE-TIME PASSWORD",
		"SECURITY KEY - WEBAUTHN",
		"AUTHELIA APP",
	}))
}

func TestMobileCredentialSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewMobileCredentialSuite())
}
