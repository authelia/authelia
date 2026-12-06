// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-rod/rod"
	"github.com/stretchr/testify/require"
)

const (
	userManagementTableID      = "user-management-table"
	groupManagementTableID     = "group-management-table"
	rowWaitTimeout             = 10 * time.Second
	adminElevationEmailSubject = "[Authelia] Confirm your identity for administration"
	adminElevationEmailTimeout = 15 * time.Second
	adminElevationCodeID       = "admin-elevation-one-time-code"
	userManagementAdmin        = "john"
	userManagementAdminEmail   = "john.doe@authelia.com"
)

const rowAbsent = `(selector) => document.querySelector(selector) === null`

var userManagementTOTPSteps = struct {
	sync.Mutex

	used map[string]map[int64]struct{}
}{used: map[string]map[int64]struct{}{}}

func (rs *RodSession) doOpenSettingsMenuClickUsers(t *testing.T, page *rod.Page) {
	rs.doOpenSettingsMenu(t, page)

	rs.ClickElementLocatedByID(t, page, "settings-menu-users")

	require.NoError(t, page.WaitStable(time.Millisecond*100))
}

func (rs *RodSession) doOpenSettingsMenuClickGroups(t *testing.T, page *rod.Page) {
	rs.doOpenSettingsMenu(t, page)

	rs.ClickElementLocatedByID(t, page, "settings-menu-groups")

	require.NoError(t, page.WaitStable(time.Millisecond*100))
}

func (rs *RodSession) verifySettingsMenuItemsVisible(t *testing.T, page *rod.Page, present []string, absent []string) {
	rs.doOpenSettingsMenu(t, page)

	require.NoError(t, page.WaitStable(time.Millisecond*100))

	for _, keyname := range present {
		require.True(t, rs.CheckElementExistsLocatedByID(t, page, "settings-menu-"+keyname), "expected settings menu item %q to be present", keyname)
	}

	for _, keyname := range absent {
		require.False(t, rs.CheckElementExistsLocatedByID(t, page, "settings-menu-"+keyname), "expected settings menu item %q to be absent", keyname)
	}
}

func (rs *RodSession) doFillTextInputByID(t *testing.T, page *rod.Page, id, value string) {
	element := rs.WaitElementLocatedByID(t, page, id)

	require.NoError(t, element.MustSelectAllText().Input(value))
}

func (rs *RodSession) doFillTextInputByIDIfPresent(t *testing.T, page *rod.Page, id, value string) {
	if !rs.CheckElementExistsLocatedByID(t, page, id) {
		return
	}

	rs.doFillTextInputByID(t, page, id, value)
}

func (rs *RodSession) doClickIfPresent(t *testing.T, page *rod.Page, id string) {
	if !rs.CheckElementExistsLocatedByID(t, page, id) {
		return
	}

	rs.ClickElementLocatedByID(t, page, id)
	require.NoError(t, page.WaitStable(time.Millisecond*100))
}

func (rs *RodSession) doShowAdditionalFields(t *testing.T, page *rod.Page, toggleID, fieldID string) {
	var (
		text string
		last error
	)

	deadline := time.Now().Add(elementActionBudget)

	for !rs.CheckElementExistsLocatedByID(t, page, fieldID) {
		require.False(t, time.Now().After(deadline), "field '%s' was not shown by '%s' reading '%s': %v", fieldID, toggleID, text, last)

		if toggle, err := page.Sleeper(rod.NotFoundSleeper).Element("#" + toggleID); err != nil {
			last = err
		} else if text, last = toggle.Text(); last == nil && strings.HasPrefix(strings.ToLower(text), "show") {
			last = toggle.Timeout(elementLocateBudget).Click("left", 1)
		}

		time.Sleep(200 * time.Millisecond)
	}
}

func (rs *RodSession) doScrollTableRight(t *testing.T, page *rod.Page, tableID string) {
	_, err := page.Eval(`(id) => {
		const root = document.getElementById(id);
		if (!root) return;
		const scroller = root.querySelector('[data-slot="table-container"]') || root;
		scroller.scrollLeft = scroller.scrollWidth;
	}`, tableID)

	require.NoError(t, err)
	require.NoError(t, page.WaitStable(time.Millisecond*100))
}

func (rs *RodSession) doUserManagementElevate(t *testing.T, page *rod.Page) {
	seen, err := doGetEmailMessageIDsForRecipient(adminElevationEmailSubject, userManagementAdminEmail)
	require.NoError(t, err)

	rs.ClickElementLocatedByID(t, page, "admin-elevation-start")

	element, err := page.Timeout(elementLocateBudget).Race().
		Element("#dialog-reauthenticate").
		Element("#dialog-verify-second-factor").
		Element("#" + adminElevationCodeID).
		Do()
	require.NoError(t, err)

	id, err := element.Attribute("id")
	require.NoError(t, err)
	require.NotNil(t, id)

	if *id != adminElevationCodeID {
		rs.doUserManagementElevateSecondFactor(t, page, *id)
	}

	code, err := doAwaitNewOneTimeCodeForRecipient(adminElevationEmailSubject, userManagementAdminEmail, seen, adminElevationEmailTimeout)
	require.NoError(t, err)

	rs.TypeElementLocatedByID(t, page, adminElevationCodeID, code)
	rs.ClickElementLocatedByID(t, page, "admin-elevation-verify")

	rs.WaitElementLocatedByID(t, page, "admin-elevation-end")
}

func (rs *RodSession) doUserManagementElevateSecondFactor(t *testing.T, page *rod.Page, dialogID string) {
	deadline := time.Now().Add(elementActionBudget)

	for {
		button, err := page.Timeout(elementLocateBudget).ElementR(fmt.Sprintf("#%s button", dialogID), "^One-Time Password$")
		if err == nil {
			if err = button.Click("left", 1); err == nil {
				break
			}
		}

		if time.Now().After(deadline) {
			require.NoError(t, err)
		}

		time.Sleep(100 * time.Millisecond)
	}

	rs.doUserManagementEnterAdminTOTP(t, page)

	rs.WaitElementLocatedByID(t, page, adminElevationCodeID)
}

func (rs *RodSession) doUserManagementEnterAdminTOTP(t *testing.T, page *rod.Page) {
	credential := rs.GetOneTimePassword(userManagementAdmin)

	require.True(t, credential.Valid())

	period, err := time.ParseDuration(fmt.Sprintf("%ds", credential.ValidationOptions.Period))
	require.NoError(t, err)

	seconds := int64(period / time.Second)

	for {
		step := time.Now().Unix() / seconds

		if claimUserManagementTOTPStep(credential.Secret, step) {
			passcode, err := credential.Generate(time.Unix(step*seconds, 0))
			require.NoError(t, err)

			rs.doEnterOTP(t, page, passcode)

			return
		}

		select {
		case <-page.GetContext().Done():
			require.FailNow(t, "No unused One-Time Password step became available", page.GetContext().Err().Error())
		case <-time.After(time.Until(time.Unix((step+1)*seconds, 0))):
		}
	}
}

func (rs *RodSession) doUserManagementMarkAdminTOTPUsed(t *testing.T) {
	credential := rs.GetOneTimePassword(userManagementAdmin)

	require.True(t, credential.Valid())

	period, err := time.ParseDuration(fmt.Sprintf("%ds", credential.ValidationOptions.Period))
	require.NoError(t, err)

	seconds := int64(period / time.Second)
	step := time.Now().Unix() / seconds

	claimUserManagementTOTPStep(credential.Secret, step-1)
	claimUserManagementTOTPStep(credential.Secret, step)
}

func claimUserManagementTOTPStep(secret string, step int64) bool {
	userManagementTOTPSteps.Lock()

	defer userManagementTOTPSteps.Unlock()

	steps, ok := userManagementTOTPSteps.used[secret]
	if !ok {
		steps = map[int64]struct{}{}
		userManagementTOTPSteps.used[secret] = steps
	}

	if _, used := steps[step]; used {
		return false
	}

	steps[step] = struct{}{}

	return true
}

func rowSelector(tableID, rowClass string) string {
	return fmt.Sprintf("#%s .%s", tableID, rowClass)
}

func (rs *RodSession) waitRowAbsent(t *testing.T, page *rod.Page, selector string) {
	err := page.Timeout(rowWaitTimeout).Wait(rod.Eval(rowAbsent, selector))

	require.NoError(t, err, "element matching %q is still present after %s", selector, rowWaitTimeout)
}

func (rs *RodSession) verifyUserRowExists(t *testing.T, page *rod.Page, username string) {
	rs.WaitElementLocatedBySelector(t, page, rowSelector(userManagementTableID, "user-row-"+username))
}

func (rs *RodSession) verifyUserRowAbsent(t *testing.T, page *rod.Page, username string) {
	rs.waitRowAbsent(t, page, rowSelector(userManagementTableID, "user-row-"+username))
}

func (rs *RodSession) verifyGroupRowExists(t *testing.T, page *rod.Page, name string) {
	rs.WaitElementLocatedBySelector(t, page, rowSelector(groupManagementTableID, "group-row-"+name))
}

func (rs *RodSession) verifyGroupRowAbsent(t *testing.T, page *rod.Page, name string) {
	rs.waitRowAbsent(t, page, rowSelector(groupManagementTableID, "group-row-"+name))
}

func (rs *RodSession) doUserManagementAddUser(t *testing.T, page *rod.Page, username, password, email, displayName, givenName, familyName string) {
	rs.ClickElementLocatedByID(t, page, "user-management-add")

	rs.WaitElementLocatedByID(t, page, "new-user-dialog")
	rs.WaitElementLocatedByID(t, page, "new-user-username")

	rs.doFillTextInputByID(t, page, "new-user-username", username)
	rs.doFillTextInputByID(t, page, "new-user-password", password)
	rs.doFillTextInputByIDIfPresent(t, page, "new-user-mail", email)

	rs.doClickIfPresent(t, page, "new-user-toggle-additional")

	rs.doFillTextInputByIDIfPresent(t, page, "new-user-given_name", givenName)
	rs.doFillTextInputByIDIfPresent(t, page, "new-user-family_name", familyName)
	rs.doFillTextInputByIDIfPresent(t, page, "new-user-display_name", displayName)

	rs.ClickElementLocatedByID(t, page, "new-user-submit")

	rs.verifyNotificationDisplayed(t, page, "User created successfully")
}

func (rs *RodSession) doUserManagementEditDisplayName(t *testing.T, page *rod.Page, username, displayName string) {
	rs.doScrollTableRight(t, page, userManagementTableID)

	rs.ClickElementLocatedByID(t, page, fmt.Sprintf("user-row-%s-edit", username))

	rs.WaitElementLocatedByID(t, page, "edit-user-dialog")
	rs.WaitElementLocatedByID(t, page, "edit-user-username")

	rs.doShowAdditionalFields(t, page, "edit-user-toggle-additional", "edit-user-display_name")

	rs.doFillTextInputByID(t, page, "edit-user-display_name", displayName)

	rs.ClickElementLocatedByID(t, page, "edit-user-submit")

	rs.verifyNotificationDisplayed(t, page, "User modified successfully")
}

func (rs *RodSession) doUserManagementSetPassword(t *testing.T, page *rod.Page, username, password string) {
	rs.doScrollTableRight(t, page, userManagementTableID)

	rs.ClickElementLocatedByID(t, page, fmt.Sprintf("user-row-%s-more", username))
	rs.ClickElementLocatedByID(t, page, "user-menu-change-password")

	rs.WaitElementLocatedByID(t, page, "set-password-dialog")

	rs.doFillTextInputByID(t, page, "set-password-password", password)
	rs.doFillTextInputByID(t, page, "set-password-confirm", password)

	rs.ClickElementLocatedByID(t, page, "set-password-submit")

	rs.verifyNotificationDisplayed(t, page, "Password updated successfully")
}

func (rs *RodSession) doUserManagementSendPasswordResetEmail(t *testing.T, page *rod.Page, username string) {
	rs.doScrollTableRight(t, page, userManagementTableID)

	rs.ClickElementLocatedByID(t, page, fmt.Sprintf("user-row-%s-more", username))
	rs.ClickElementLocatedByID(t, page, "user-menu-reset-email")

	rs.WaitElementLocatedByID(t, page, "verify-action-dialog")

	rs.ClickElementLocatedByID(t, page, "verify-action-confirm")

	rs.verifyNotificationDisplayed(t, page, "Password reset email sent successfully")
}

func (rs *RodSession) doUserManagementDeleteUser(t *testing.T, page *rod.Page, username string) {
	rs.doScrollTableRight(t, page, userManagementTableID)

	rs.ClickElementLocatedByID(t, page, fmt.Sprintf("user-row-%s-delete", username))

	rs.WaitElementLocatedByID(t, page, "verify-delete-user-dialog")

	confirm := rs.WaitElementLocatedByID(t, page, "verify-delete-user-confirm")

	require.True(t, confirm.MustProperty("disabled").Bool(), "delete must be disabled before the username is typed")

	rs.doFillTextInputByID(t, page, "verify-delete-user-input", username)

	rs.ClickElementLocatedByID(t, page, "verify-delete-user-confirm")

	rs.verifyNotificationDisplayed(t, page, "User deleted successfully")
}

func (rs *RodSession) doGroupManagementAddGroup(t *testing.T, page *rod.Page, name string) {
	rs.ClickElementLocatedByID(t, page, "group-management-add")

	rs.WaitElementLocatedByID(t, page, "new-group-dialog")

	rs.doFillTextInputByID(t, page, "new-group-name", name)

	rs.ClickElementLocatedByID(t, page, "new-group-submit")

	rs.verifyNotificationDisplayed(t, page, "Group created successfully")
}

func (rs *RodSession) doGroupManagementDeleteGroup(t *testing.T, page *rod.Page, name string) {
	rs.doScrollTableRight(t, page, groupManagementTableID)

	rs.ClickElementLocatedByID(t, page, fmt.Sprintf("group-row-%s-delete", name))

	rs.WaitElementLocatedByID(t, page, "verify-delete-group-dialog")

	rs.doFillTextInputByID(t, page, "verify-delete-group-input", name)

	rs.ClickElementLocatedByID(t, page, "verify-delete-group-confirm")

	rs.verifyNotificationDisplayed(t, page, "Group deleted successfully")
}
