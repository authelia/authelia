// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import "errors"

var (
	errExternalIdentityLoggedOut                = errors.New("the external provider reported a logout while the sign in was in progress")
	errExternalIdentityReauthenticationProvider = errors.New("the session was not established by a sign in with the external provider")
)
