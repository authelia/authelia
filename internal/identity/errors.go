// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"errors"

	"authelia.com/client/oauth2"
)

var (
	// ErrLogoutTokenInvalid is returned when a Logout Token or the request which has it is refused.
	ErrLogoutTokenInvalid = oauth2.ErrLogoutTokenInvalid

	// ErrHandleInvalid is returned when the handle of an authorization request is not one the provider created.
	ErrHandleInvalid = errors.New("the handle of the authorization request is invalid")

	// ErrRedirectURIMismatch is returned when the authorization response was not delivered to the redirect URI of the
	// authorization request.
	ErrRedirectURIMismatch = errors.New("the redirect uri is not the redirect uri of the authorization request")
)
