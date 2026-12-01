// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

type MobileCredentialNoPicturesSuite struct {
	*BaseSuite
}

func NewMobileCredentialNoPicturesSuite() *MobileCredentialNoPicturesSuite {
	return &MobileCredentialNoPicturesSuite{
		BaseSuite: &BaseSuite{
			Name: mobileCredentialNoPicturesSuiteName,
		},
	}
}

func (s *MobileCredentialNoPicturesSuite) TestMobileCredentialScenario() {
	suite.Run(s.T(), NewMobileCredentialScenario(2, false))
}

func TestMobileCredentialNoPicturesSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewMobileCredentialNoPicturesSuite())
}
