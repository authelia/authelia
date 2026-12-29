// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"encoding/base64"
	"encoding/json/v2"
	"net/url"
	"strings"
)

type signedAuthorizationResponse struct {
	Issuer string `json:"iss"`
	State  string `json:"state"`
}

// AuthorizationResponseIssuer returns the issuer an authorization response says it's from, which is empty when it doesn't
// say. It must only be used to choose which provider validates the response, as nothing about it has been verified.
func AuthorizationResponseIssuer(parameters url.Values) (issuer string) {
	if parameters.Has(parameterResponse) {
		return readSignedAuthorizationResponse(parameters).Issuer
	}

	return parameters.Get(parameterIssuer)
}

// readSignedAuthorizationResponse reads the claims of the JSON Web Token which a signed authorization response consists of,
// which are empty when it can't be read. The signature isn't verified, which the library does once the response is known to
// be for the sign in in progress.
func readSignedAuthorizationResponse(parameters url.Values) (response signedAuthorizationResponse) {
	if len(parameters[parameterResponse]) != 1 {
		return signedAuthorizationResponse{}
	}

	parts := strings.Split(parameters.Get(parameterResponse), ".")

	if len(parts) != 3 {
		return signedAuthorizationResponse{}
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(payload, &response) != nil {
		return signedAuthorizationResponse{}
	}

	return response
}

func isResponseModeSigned(mode string) bool {
	return mode == responseModeJWT || mode == responseModeQueryJWT || mode == responseModeFormPostJWT
}

// deliveryResponseMode returns the response mode which delivers a response the same way without a signature. The 'jwt' mode
// uses the query, as it's only permitted for the response types which have no token.
func deliveryResponseMode(mode string) string {
	switch mode {
	case responseModeJWT, responseModeQueryJWT:
		return ResponseModeQuery
	case responseModeFormPostJWT:
		return ResponseModeFormPost
	default:
		return mode
	}
}
