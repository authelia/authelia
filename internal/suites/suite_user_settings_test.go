// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

type UserSettingsSuite struct {
	*BaseSuite
}

func NewUserSettingsSuite() *UserSettingsSuite {
	return &UserSettingsSuite{
		BaseSuite: &BaseSuite{
			Name: userSettingsSuiteName,
		},
	}
}

func (s *UserSettingsSuite) TestUserSettingsScenario() {
	suite.Run(s.T(), NewUserSettingsScenario(true))
}

func TestUserSettingsSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewUserSettingsSuite())
}
