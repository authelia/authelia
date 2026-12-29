// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import "errors"

var (
	// ErrHandleInvalid is returned when the handle of an authorization request is not one the provider created.
	ErrHandleInvalid = errors.New("the handle of the authorization request is invalid")

	// ErrRedirectURIMismatch is returned when the authorization response was not delivered to the redirect URI of the
	// authorization request.
	ErrRedirectURIMismatch = errors.New("the redirect uri is not the redirect uri of the authorization request")

	// ErrPlexStateMismatch is returned when the state the browser returned is not the state the flow created.
	ErrPlexStateMismatch = errors.New("the state does not match")

	// ErrPlexIssuerMismatch is returned when the response includes an issuer which is not Plex.
	ErrPlexIssuerMismatch = errors.New("the issuer does not match")
)
