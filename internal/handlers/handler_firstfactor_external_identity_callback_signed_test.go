// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"crypto/rand"
	"crypto/rsa"
	"net/url"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
)

func TestFirstFactorExternalIdentityCallbackSignedResponse(t *testing.T) {
	key, server, requests := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	another, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	const (
		location = "https://login.example.com:8080/"
		failed   = location + "?external_identity_error=true"
	)

	testCases := []struct {
		name     string
		shared   bool
		key      *rsa.PrivateKey
		state    string
		expected bool
		retained bool
	}{
		{name: "ShouldComplete", key: key, state: "the-state", expected: true},
		{name: "ShouldCompleteShared", shared: true, key: key, state: "the-state", expected: true},
		{name: "ShouldRefuseAnotherSignature", key: another, state: "the-state"},
		{name: "ShouldRetainTheFlowOfAnotherState", key: key, state: "another", retained: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)

			defer mock.Close()

			config := newTestRelyingPartyProviderConfig(server.URL+"/token", "", key, false)

			config.ResponseMode, config.AuthorizationSignedResponseAlg, config.SharedRedirectURI = "jwt", "RS256", tc.shared

			mock.Ctx.Providers.ExternalIdentity = newTestExternalIdentityProviders(t, server, "example", config)

			token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
				"iss": "https://op.example.com", "aud": "client", "exp": time.Now().Add(time.Minute).Unix(), "code": "the-code", "state": tc.state,
			})

			token.Header["kid"] = "kid1"

			response, err := token.SignedString(tc.key)
			require.NoError(t, err)

			path := "/api/identity/callback?"

			if !tc.shared {
				path = "/api/identity/example/callback?"

				mock.Ctx.SetUserValue("provider", "example")
			}

			mock.Ctx.Request.SetRequestURI(path + url.Values{"response": {response}}.Encode())
			mock.Ctx.Request.SetHost("login.example.com:8080")

			setTestExternalIdentityFlow(t, mock, "jwt", tc.shared)

			if tc.expected {
				setupTestOpenIDConnectCallbackLinked(mock)
			}

			observed := requests.Load()

			if tc.shared {
				FirstFactorExternalIdentitySharedCallbackGET(mock.Ctx)
			} else {
				FirstFactorExternalIdentityCallbackGET(mock.Ctx)
			}

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			assert.Contains(t, string(mock.Ctx.Response.Body()), `name="response" value="`+response+`"`)
			assert.Equal(t, observed, requests.Load())

			testExternalIdentityCallbackGET(mock, tc.shared)

			assert.Equal(t, !tc.expected, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)) == failed)
			assert.Equal(t, tc.expected, requests.Load() != observed, "the code must only be sent when the response is valid")

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			assert.Equal(t, tc.retained, userSession.ExternalIdentity != nil)
			assert.Equal(t, tc.expected, !userSession.IsAnonymous())
		})
	}
}
