// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"log"
	"testing"
	"time"

	"github.com/go-rod/rod"
)

type UserManagementUIScenario struct {
	*RodSuite
}

func NewUserManagementUIScenario() *UserManagementUIScenario {
	return &UserManagementUIScenario{RodSuite: NewRodSuite("")}
}

func (s *UserManagementUIScenario) SetupSuite() {
	browser, err := NewRodSession(RodSessionWithCredentials(s))
	if err != nil {
		log.Fatal(err)
	}

	s.RodSession = browser

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)

		s.collectCoverage(s.Page)
		s.MustClose()
	}()

	s.Page = s.doCreateTab(s.T(), HomeBaseURL)
	s.doLoginAndRegisterTOTP(s.T(), s.Context(ctx), adminUsername, adminPassword, false)

	s.doUserManagementMarkAdminTOTPUsed(s.T())
}

func (s *UserManagementUIScenario) TearDownSuite() {
	err := s.Stop()
	if err != nil {
		log.Fatal(err)
	}
}

func (s *UserManagementUIScenario) SetupTest() {
	s.Page = s.doCreateTab(s.T(), HomeBaseURL)
	s.verifyIsHome(s.T(), s.Page)
}

func (s *UserManagementUIScenario) TearDownTest() {
	s.collectCoverage(s.Page)
	s.MustClose()
}

const (
	uiTestUserUsername     = "uitestuser"
	uiTestUserPassword     = "UiTestPassw0rd!"
	uiTestUserNewPassword  = "UiTestNewPassw0rd!"
	uiTestUserEmail        = "uitestuser@example.com"
	uiTestUserDisplayName  = "UI Test User"
	uiTestUserGivenName    = "Ui"
	uiTestUserFamilyName   = "Tester"
	uiTestUserDisplayName2 = "UI Test User Renamed"
	uiTestGroupName        = "uitestgroup"

	uiTestResetUserUsername    = "uitestresetuser"
	uiTestResetUserPassword    = "UiTestResetPassw0rd!"
	uiTestResetUserNewPassword = "UiTestResetNewPassw0rd!"
	uiTestResetUserEmail       = "uitestresetuser@example.com"
	uiTestResetUserDisplayName = "UI Test Reset User"
	uiTestResetUserGivenName   = "Ui"
	uiTestResetUserFamilyName  = "Resetter"
)

func (s *UserManagementUIScenario) TestShouldHideManagementItemsFromNonAdmin() {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	s.doLoginOneFactor(s.T(), s.Context(ctx), nonAdminUsername, nonAdminPassword, false, BaseDomain, "")
	s.doOpenSettings(s.T(), s.Context(ctx))
	s.verifySettingsMenuItemsVisible(s.T(), s.Context(ctx), []string{"security"}, []string{"users", "groups"})
	s.doLogout(s.T(), s.Context(ctx))
}

func (s *UserManagementUIScenario) TestShouldShowManagementItemsToAdmin() {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	s.doLoginOneFactor(s.T(), s.Context(ctx), adminUsername, adminPassword, false, BaseDomain, "")
	s.doOpenSettings(s.T(), s.Context(ctx))
	s.verifySettingsMenuItemsVisible(s.T(), s.Context(ctx), []string{"security", "users", "groups"}, nil)
	s.doLogout(s.T(), s.Context(ctx))
}

func (s *UserManagementUIScenario) TestShouldManageUserLifecycle() {
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	s.doLoginAdminAndOpenUsers(s.T(), s.Context(ctx))
	s.verifyUserRowExists(s.T(), s.Context(ctx), adminUsername)
	s.registerUserCleanup(uiTestUserUsername)
	s.doUserManagementAddUser(s.T(), s.Context(ctx), uiTestUserUsername, uiTestUserPassword, uiTestUserEmail, uiTestUserDisplayName, uiTestUserGivenName, uiTestUserFamilyName)
	s.verifyUserRowExists(s.T(), s.Context(ctx), uiTestUserUsername)

	s.doUserManagementEditDisplayName(s.T(), s.Context(ctx), uiTestUserUsername, uiTestUserDisplayName2)
	s.verifyUserRowExists(s.T(), s.Context(ctx), uiTestUserUsername)
	s.MustElementR(rowSelector(userManagementTableID, "user-row-"+uiTestUserUsername), uiTestUserDisplayName2)

	s.doUserManagementSetPassword(s.T(), s.Context(ctx), uiTestUserUsername, uiTestUserNewPassword)
	s.doLogout(s.T(), s.Context(ctx))

	s.doLoginOneFactor(s.T(), s.Context(ctx), uiTestUserUsername, uiTestUserNewPassword, false, BaseDomain, "")
	s.WaitElementLocatedByID(s.T(), s.Context(ctx), "account-menu")
	s.doLogout(s.T(), s.Context(ctx))

	s.doLoginAdminAndOpenUsers(s.T(), s.Context(ctx))
	s.verifyUserRowExists(s.T(), s.Context(ctx), uiTestUserUsername)
	s.doUserManagementDeleteUser(s.T(), s.Context(ctx), uiTestUserUsername)
	s.verifyUserRowAbsent(s.T(), s.Context(ctx), uiTestUserUsername)
	s.doLogout(s.T(), s.Context(ctx))
}

func (s *UserManagementUIScenario) TestShouldSendAndCompletePasswordResetEmail() {
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	s.doLoginAdminAndOpenUsers(s.T(), s.Context(ctx))
	s.registerUserCleanup(uiTestResetUserUsername)
	s.doUserManagementAddUser(s.T(), s.Context(ctx), uiTestResetUserUsername, uiTestResetUserPassword, uiTestResetUserEmail, uiTestResetUserDisplayName, uiTestResetUserGivenName, uiTestResetUserFamilyName)
	s.verifyUserRowExists(s.T(), s.Context(ctx), uiTestResetUserUsername)

	s.doUserManagementSendPasswordResetEmail(s.T(), s.Context(ctx), uiTestResetUserUsername)

	message := doGetLastEmailMessageWithSubject(s.T(), "[Authelia] Reset your password")

	recipients := make([]string, 0, len(message.To))

	for _, to := range message.To {
		recipients = append(recipients, to.Address)
	}

	s.Assert().Contains(recipients, uiTestResetUserEmail)

	s.doLogout(s.T(), s.Context(ctx))

	s.doSuccessfullyCompletePasswordReset(s.T(), s.Context(ctx), uiTestResetUserNewPassword, uiTestResetUserNewPassword)
	s.doLoginOneFactor(s.T(), s.Context(ctx), uiTestResetUserUsername, uiTestResetUserNewPassword, false, BaseDomain, "")
	s.WaitElementLocatedByID(s.T(), s.Context(ctx), "account-menu")
	s.doLogout(s.T(), s.Context(ctx))

	s.doLoginAdminAndOpenUsers(s.T(), s.Context(ctx))
	s.verifyUserRowExists(s.T(), s.Context(ctx), uiTestResetUserUsername)
	s.doUserManagementDeleteUser(s.T(), s.Context(ctx), uiTestResetUserUsername)
	s.verifyUserRowAbsent(s.T(), s.Context(ctx), uiTestResetUserUsername)
	s.doLogout(s.T(), s.Context(ctx))
}

func (s *UserManagementUIScenario) TestShouldManageGroupLifecycle() {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	s.doLoginAdmin(s.T(), s.Context(ctx))
	s.doOpenSettings(s.T(), s.Context(ctx))
	s.doOpenSettingsMenuClickGroups(s.T(), s.Context(ctx))
	s.doUserManagementElevate(s.T(), s.Context(ctx))
	s.verifyGroupRowExists(s.T(), s.Context(ctx), "dev")
	s.registerGroupCleanup(uiTestGroupName)
	s.doGroupManagementAddGroup(s.T(), s.Context(ctx), uiTestGroupName)
	s.verifyGroupRowExists(s.T(), s.Context(ctx), uiTestGroupName)
	s.doGroupManagementDeleteGroup(s.T(), s.Context(ctx), uiTestGroupName)
	s.verifyGroupRowAbsent(s.T(), s.Context(ctx), uiTestGroupName)
	s.doLogout(s.T(), s.Context(ctx))
}

func (s *UserManagementUIScenario) doLoginAdmin(t *testing.T, page *rod.Page) {
	s.doLoginOneFactor(t, page, adminUsername, adminPassword, false, BaseDomain, "")
	s.verifyIsSecondFactorPage(t, page)
	s.doUserManagementEnterAdminTOTP(t, page)
	s.verifyIsHome(t, page)
	s.doVisit(t, page, GetLoginBaseURL(BaseDomain))

	page.WaitRequestIdle(time.Second, nil, nil, nil)()
}

func (s *UserManagementUIScenario) doLoginAdminAndOpenUsers(t *testing.T, page *rod.Page) {
	s.doLoginAdmin(t, page)
	s.doOpenSettings(t, page)
	s.doOpenSettingsMenuClickUsers(t, page)
	s.doUserManagementElevate(t, page)
}

func (s *UserManagementUIScenario) registerUserCleanup(username string) {
	t := s.T()

	t.Cleanup(func() {
		if !t.Failed() {
			return
		}

		s.doWithAdminTab(t, func(page *rod.Page) {
			s.doOpenSettingsMenuClickUsers(t, page)
			s.doUserManagementElevate(t, page)
			s.verifyUserRowExists(t, page, adminUsername)

			if s.CheckElementExistsLocatedBySelector(t, page, rowSelector(userManagementTableID, "user-row-"+username)) {
				s.doUserManagementDeleteUser(t, page, username)
			}
		})
	})
}

func (s *UserManagementUIScenario) registerGroupCleanup(name string) {
	t := s.T()

	t.Cleanup(func() {
		if !t.Failed() {
			return
		}

		s.doWithAdminTab(t, func(page *rod.Page) {
			s.doOpenSettingsMenuClickGroups(t, page)
			s.doUserManagementElevate(t, page)
			s.verifyGroupRowExists(t, page, "dev")

			if s.CheckElementExistsLocatedBySelector(t, page, rowSelector(groupManagementTableID, "group-row-"+name)) {
				s.doGroupManagementDeleteGroup(t, page, name)
			}
		})
	})
}

func (s *UserManagementUIScenario) doWithAdminTab(t *testing.T, action func(page *rod.Page)) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	page := s.doCreateTab(t, HomeBaseURL)

	defer func() {
		cancel()
		page.MustClose()
	}()

	tab := page.Context(ctx)

	s.doLoginAdmin(t, tab)
	s.doOpenSettings(t, tab)

	action(tab)

	s.doLogout(t, tab)
}
