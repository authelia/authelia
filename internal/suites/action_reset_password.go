// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"testing"

	"github.com/go-rod/rod"
)

func (rs *RodSession) doInitiatePasswordReset(t *testing.T, page *rod.Page, username string) {
	rs.ClickElementLocatedByID(t, page, "reset-password-button")

	rs.WaitElementLocatedByID(t, page, "reset-password-step1-stage")

	rs.TypeElementLocatedByID(t, page, "username-textfield", username)

	rs.ClickElementLocatedByID(t, page, "reset-button")
}

func (rs *RodSession) doCompletePasswordReset(t *testing.T, page *rod.Page, newPassword1, newPassword2 string) {
	link := doGetResetPasswordJWTLinkFromLastEmail(t)
	rs.doVisit(t, page, link)

	rs.TypeElementLocatedByID(t, page, "password1-textfield", newPassword1)
	rs.TypeElementLocatedByID(t, page, "password2-textfield", newPassword2)

	rs.ClickElementLocatedByID(t, page, "reset-button")
}

func (rs *RodSession) doSuccessfullyCompletePasswordReset(t *testing.T, page *rod.Page, newPassword1, newPassword2 string) {
	rs.doCompletePasswordReset(t, page, newPassword1, newPassword2)
	rs.doMaybeDismissPasswordResetRetained(t, page)
	rs.verifyIsFirstFactorPage(t, page)
}

// doMaybeDismissPasswordResetRetained continues to the sign in page when a password reset stops to explain what it
// didn't end, which it only does for a user with a second factor method.
func (rs *RodSession) doMaybeDismissPasswordResetRetained(t *testing.T, page *rod.Page) {
	rs.WaitElementLocatedBySelector(t, page, "#reset-password-sessions-stage, #first-factor-stage")

	if !rs.CheckElementExistsLocatedByID(t, page, "reset-password-sessions-stage") {
		return
	}

	rs.ClickElementLocatedBySelector(t, page, "#reset-password-sessions-stage #sign-in-button")
}

func (rs *RodSession) doUnsuccessfulPasswordReset(t *testing.T, page *rod.Page, newPassword1, newPassword2 string) {
	rs.doCompletePasswordReset(t, page, newPassword1, newPassword2)
	rs.verifyNotificationDisplayed(t, page, "Your supplied password does not meet the password policy requirements")
}

func (rs *RodSession) doResetPassword(t *testing.T, page *rod.Page, username, newPassword1, newPassword2 string, unsuccessful bool) {
	rs.doInitiatePasswordReset(t, page, username)
	rs.verifyMailNotificationDisplayed(t, page)

	if unsuccessful {
		rs.doUnsuccessfulPasswordReset(t, page, newPassword1, newPassword2)
	} else {
		rs.doSuccessfullyCompletePasswordReset(t, page, newPassword1, newPassword2)
	}
}
