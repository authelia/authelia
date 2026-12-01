// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

type MobileCredentialApproveOnlySuite struct {
	*BaseSuite
}

func NewMobileCredentialApproveOnlySuite() *MobileCredentialApproveOnlySuite {
	return &MobileCredentialApproveOnlySuite{
		BaseSuite: &BaseSuite{
			Name: mobileCredentialApproveOnlySuiteName,
		},
	}
}

func (s *MobileCredentialApproveOnlySuite) TestMobileCredentialScenario() {
	suite.Run(s.T(), NewMobileCredentialScenario(2, false, true))
}

func TestMobileCredentialApproveOnlySuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewMobileCredentialApproveOnlySuite())
}
