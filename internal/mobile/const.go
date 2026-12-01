// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package mobile

import "time"

const (
	// PurposeRegister is the label prefixing the registration signed string.
	PurposeRegister = "authelia-app-v1:register"

	// PurposeApprove is the label prefixing the approval signed string.
	PurposeApprove = "authelia-app-v1:approve"

	// PurposeRequest is the label prefixing the request signed string.
	PurposeRequest = "authelia-app-v1:request"

	// TimestampSkew is the maximum accepted difference between server and request time.
	TimestampSkew = 60 * time.Second

	// ReplayRetention is how long request nonces are retained.
	ReplayRetention = 120 * time.Second

	// MaxBodySize is the maximum accepted request body size in bytes.
	MaxBodySize = 64 * 1024

	// AuthorizationScheme is the Authorization header scheme.
	AuthorizationScheme = "AutheliaApp"

	// EmptyBodyHash is the base64url SHA-256 of zero bytes.
	EmptyBodyHash = "47DEQpj8HBSa-_TImW-5JCeuQeRkm5NMpJWZG3hSuFU"

	// ResponseAlgorithm is the JWS algorithm of signed responses.
	ResponseAlgorithm = "ES256"

	// ResponseTypeRegistration is the JWT typ of the signed registration confirm response.
	ResponseTypeRegistration = "authelia-app-registration-v1+jwt"

	// ResponseTypeChallenge is the JWT typ of the signed check response.
	ResponseTypeChallenge = "authelia-app-challenge-v1+jwt"

	// ResponseTypeConfirmation is the JWT typ of the signed confirmation response.
	ResponseTypeConfirmation = "authelia-app-confirmation-v1+jwt"

	// ResponseTypeNonceMode is the JWT typ of the signed nonce mode response.
	ResponseTypeNonceMode = "authelia-app-nonce-mode-v1+jwt"

	// ResponseTypeDeletion is the JWT typ of the signed deletion response.
	ResponseTypeDeletion = "authelia-app-deletion-v1+jwt"

	// ResponseLifespan is the lifespan of a signed response.
	ResponseLifespan = 60 * time.Second
)

const (
	separator = "::"

	qrScheme = "authelia-app://"
	qrPath   = "/api/register/app/"

	qrQueryThumbprint = "?k="
)
