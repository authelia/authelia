// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/go-rod/rod"
	"github.com/valyala/fasthttp"
)

const userSettingsUsername = "bob"

// UserSettingsScenario tests access to the user settings by a user with a second factor method. The requireSecondFactor
// field is the state of the user_settings.require_second_factor option in the suite running the scenario.
type UserSettingsScenario struct {
	*RodSuite

	requireSecondFactor bool
}

func NewUserSettingsScenario(requireSecondFactor bool) *UserSettingsScenario {
	return &UserSettingsScenario{
		RodSuite:            NewRodSuite(""),
		requireSecondFactor: requireSecondFactor,
	}
}

func (s *UserSettingsScenario) SetupSuite() {
	browser, err := NewRodSession(RodSessionWithCredentials(s))
	if err != nil {
		log.Fatal(err)
	}

	s.RodSession = browser
}

func (s *UserSettingsScenario) TearDownSuite() {
	err := s.Stop()
	if err != nil {
		log.Fatal(err)
	}
}

func (s *UserSettingsScenario) TearDownTest() {
	s.collectCoverage(s.Page)
	s.MustClose()
}

func (s *UserSettingsScenario) settingsURL() string {
	return fmt.Sprintf("%s/settings", GetLoginBaseURL(BaseDomain))
}

func (s *UserSettingsScenario) credentialsStatus(page *rod.Page) int {
	result, err := page.Eval(`() => fetch('/api/secondfactor/webauthn/credentials').then((response) => response.status)`)
	s.Require().NoError(err)

	return result.Value.Int()
}

func (s *UserSettingsScenario) managementRequiresSecondFactor(page *rod.Page) bool {
	result, err := page.Eval(`() => fetch('/api/secondfactor/totp', { method: 'DELETE' }).then((response) => response.json())`)
	s.Require().NoError(err)

	return result.Value.Get("data.second_factor").Bool()
}

func (s *UserSettingsScenario) TestOneFactorSession() {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	s.Page = s.doCreateTab(s.T(), LoginBaseURL)

	s.doLoginAndRegisterTOTPThenLogout(s.T(), s.Context(ctx), userSettingsUsername, testPassword)
	s.doLoginOneFactor(s.T(), s.Context(ctx), userSettingsUsername, testPassword, false, BaseDomain, "")
	s.verifyIsSecondFactorPage(s.T(), s.Context(ctx))

	s.ClickElementLocatedByID(s.T(), s.Context(ctx), "account-menu")
	s.WaitElementLocatedByID(s.T(), s.Context(ctx), "account-menu-logout")
	s.Equal(!s.requireSecondFactor, s.CheckElementExistsLocatedByID(s.T(), s.Context(ctx), "account-menu-settings"))

	s.doVisit(s.T(), s.Context(ctx), s.settingsURL())
	s.Equal(s.requireSecondFactor, s.managementRequiresSecondFactor(s.Context(ctx)))

	if s.requireSecondFactor {
		s.verifyIsSecondFactorPage(s.T(), s.Context(ctx))
		s.Equal(fasthttp.StatusForbidden, s.credentialsStatus(s.Context(ctx)))

		s.doValidateTOTP(s.T(), s.Context(ctx), userSettingsUsername)
		s.verifyIsAuthenticatedPage(s.T(), s.Context(ctx))

		s.doOpenSettings(s.T(), s.Context(ctx))
	}

	s.WaitElementLocatedByID(s.T(), s.Context(ctx), "settings-menu")
	s.Equal(fasthttp.StatusOK, s.credentialsStatus(s.Context(ctx)))

	s.doLogout(s.T(), s.Context(ctx))
}

func (s *UserSettingsScenario) TestTwoFactorSession() {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	s.Page = s.doCreateTab(s.T(), LoginBaseURL)

	s.doRegisterTOTPAndLogin2FA(s.T(), s.Context(ctx), userSettingsUsername, testPassword, false, "")
	s.verifyIsAuthenticatedPage(s.T(), s.Context(ctx))

	s.doVisit(s.T(), s.Context(ctx), s.settingsURL())
	s.WaitElementLocatedByID(s.T(), s.Context(ctx), "settings-menu")
	s.Equal(fasthttp.StatusOK, s.credentialsStatus(s.Context(ctx)))

	s.doLogout(s.T(), s.Context(ctx))
}
