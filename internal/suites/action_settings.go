// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"testing"

	"github.com/go-rod/rod"
)

func (rs *RodSession) doOpenSettings(t *testing.T, page *rod.Page) {
	rs.ClickElementLocatedByID(t, page, "account-menu")
	rs.ClickElementLocatedByID(t, page, "account-menu-settings")
}

func (rs *RodSession) doOpenSettingsMenu(t *testing.T, page *rod.Page) {
	rs.ClickElementLocatedByID(t, page, "settings-menu")
}

func (rs *RodSession) doOpenSettingsMenuClickSecurity(t *testing.T, page *rod.Page) {
	rs.doOpenSettingsMenu(t, page)

	rs.ClickElementLocatedByID(t, page, "settings-menu-security")
}

func (rs *RodSession) doOpenSettingsMenuClickTwoFactor(t *testing.T, page *rod.Page) {
	rs.doOpenSettingsMenu(t, page)

	rs.ClickElementLocatedByID(t, page, "settings-menu-twofactor")
}

func (rs *RodSession) doOpenSettingsMenuClickClose(t *testing.T, page *rod.Page) {
	rs.doOpenSettingsMenu(t, page)

	rs.ClickElementLocatedByID(t, page, "settings-menu-close")
}

// doDismissSignOutSuggestion dismisses the offer to sign out the other sessions, which is made each time the second
// factor methods of the user change and covers the settings until it's answered.
func (rs *RodSession) doDismissSignOutSuggestion(t *testing.T, page *rod.Page) {
	rs.ClickElementLocatedByID(t, page, "sign-out-suggestion-dismiss")
}
