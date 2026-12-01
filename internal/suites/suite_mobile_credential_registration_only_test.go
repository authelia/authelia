// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

type MobileCredentialRegistrationOnlySuite struct {
	*BaseSuite
}

func NewMobileCredentialRegistrationOnlySuite() *MobileCredentialRegistrationOnlySuite {
	return &MobileCredentialRegistrationOnlySuite{
		BaseSuite: &BaseSuite{
			Name: mobileCredentialRegistrationOnlySuiteName,
		},
	}
}

func (s *MobileCredentialRegistrationOnlySuite) TestMobileCredentialScenario() {
	suite.Run(s.T(), NewMobileCredentialRegistrationOnlyScenario(2))
}

func TestMobileCredentialRegistrationOnlySuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewMobileCredentialRegistrationOnlySuite())
}
