// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/authelia/authelia/v4/internal/suites/appdevice"
)

type MobileCredentialEnforceReauthenticationSuite struct {
	*BaseSuite
}

func NewMobileCredentialEnforceReauthenticationSuite() *MobileCredentialEnforceReauthenticationSuite {
	return &MobileCredentialEnforceReauthenticationSuite{
		BaseSuite: &BaseSuite{
			Name: mobileCredentialEnforceReauthenticationSuiteName,
		},
	}
}

func (s *MobileCredentialEnforceReauthenticationSuite) TestMobileCredentialScenario() {
	suite.Run(s.T(), NewMobileCredentialApprovalCheckScenario(2, appdevice.ApprovalCheckReauthentication))
}

func TestMobileCredentialEnforceReauthenticationSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewMobileCredentialEnforceReauthenticationSuite())
}
