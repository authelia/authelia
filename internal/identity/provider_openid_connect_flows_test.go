// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"authelia.com/client/oauth2"
)

func TestOpenIDConnectProviderResponseTypes(t *testing.T) {
	testCases := []struct {
		name         string
		responseType string
		responseMode string
		expectedMode string
		code         bool
		idToken      bool
		token        bool
	}{
		{"ShouldHandleImplicitIDToken", ResponseTypeIDToken, "", ResponseModeFormPost, false, true, false},
		{"ShouldHandleImplicitIDTokenFragment", ResponseTypeIDToken, ResponseModeFragment, ResponseModeFragment, false, true, false},
		{"ShouldHandleImplicitIDTokenToken", ResponseTypeIDTokenToken, ResponseModeFormPost, ResponseModeFormPost, false, true, true},
		{"ShouldHandleHybridCodeIDToken", ResponseTypeCodeIDToken, ResponseModeFormPost, ResponseModeFormPost, true, true, false},
		{"ShouldHandleHybridCodeToken", ResponseTypeCodeToken, ResponseModeFragment, ResponseModeFragment, true, false, true},
		{"ShouldHandleHybridCodeIDTokenToken", ResponseTypeCodeIDTokenToken, ResponseModeFormPost, ResponseModeFormPost, true, true, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)
			server.metadata = map[string]any{
				"userinfo_endpoint":                     server.URL + "/userinfo",
				"token_endpoint_auth_methods_supported": []string{"client_secret_basic"},
			}
			server.userinfo = func(rw http.ResponseWriter, r *http.Request) {
				expected := "Bearer at"

				if !tc.code {
					expected = "Bearer front"
				}

				assert.Equal(t, expected, r.Header.Get("Authorization"), "the access token of the token endpoint is used when there is one")

				rw.Header().Set(headerContentType, mimeApplicationJSON)

				_ = json.NewEncoder(rw).Encode(map[string]any{"sub": "abc123", "name": "UserInfo Name"})
			}

			config := server.config()
			config.ResponseType, config.ResponseMode = tc.responseType, tc.responseMode

			if !tc.code {
				config.ClientSecret, config.TokenEndpointAuthMethod = "", "none"
			}

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			require.Equal(t, tc.expectedMode, provider.ResponseMode())

			build := func(t *testing.T, changes map[string]any) CompletionRequest {
				request, completion := server.authorize(t, provider)

				uri, err := url.Parse(request.URL)
				require.NoError(t, err)

				query := uri.Query()

				assert.Equal(t, tc.responseType, query.Get("response_type"))
				assert.Equal(t, tc.code, query.Has("code_challenge"))
				assert.NotEmpty(t, query.Get("nonce"))

				if tc.expectedMode == ResponseModeFormPost {
					assert.Equal(t, ResponseModeFormPost, query.Get("response_mode"))
				}

				state := testRequestState(t, request)
				now := time.Now()

				claims := map[string]any{
					"iss": server.URL, "sub": "abc123", "aud": "client", "nonce": state.Nonce, "name": "Token Name",
					"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
				}

				completion.Parameters = url.Values{"state": {state.State}, "iss": {server.URL}}

				if tc.code {
					completion.Parameters.Set("code", "the-code")

					claims["c_hash"] = testTokenHash("the-code")
				}

				if tc.token {
					completion.Parameters.Set("access_token", "front")
					completion.Parameters.Set("token_type", "Bearer")

					claims["at_hash"] = testTokenHash("front")
				}

				if tc.idToken {
					completion.Parameters.Set("id_token", server.sign(jwt.MapClaims(merge(claims, changes))))
				}

				return completion
			}

			claims, err := provider.Complete(t.Context(), build(t, nil))
			require.NoError(t, err)

			assert.Equal(t, "abc123", claims.Subject)
			assert.Equal(t, server.URL, claims.Issuer)

			if tc.responseType == ResponseTypeIDToken {
				assert.Equal(t, "Token Name", claims.Name, "the claims are those of the ID Token when there is no access token")
				assert.Zero(t, server.count("/userinfo"))
			} else {
				assert.Equal(t, "UserInfo Name", claims.Name)
			}

			exchanges := 0

			if tc.code {
				exchanges = 1
			}

			assert.Equal(t, exchanges, server.count("/token"), "the token endpoint is only used to exchange a code")

			if !tc.idToken {
				return
			}

			invalid := map[string]map[string]any{"nonce": {"nonce": "another"}, "aud": {"aud": "another"}, "sub": {"sub": nil}}

			if tc.code {
				invalid["c_hash"], invalid["missing c_hash"] = map[string]any{"c_hash": "another"}, map[string]any{"c_hash": nil}
			}

			if tc.token {
				invalid["at_hash"], invalid["missing at_hash"] = map[string]any{"at_hash": "another"}, map[string]any{"at_hash": nil}
			}

			for name, changes := range invalid {
				claims, err = provider.Complete(t.Context(), build(t, changes))

				assert.Error(t, err, name)
				assert.Nil(t, claims, name)
			}

			assert.Equal(t, exchanges, server.count("/token"), "the code must not be sent when the ID Token beside it is invalid")

			completion := build(t, nil)
			completion.Parameters.Del("id_token")

			_, err = provider.Complete(t.Context(), completion)
			assert.ErrorIs(t, err, oauth2.ErrIDTokenMissing)
		})
	}
}

func TestParseAuthorizationResponseFragment(t *testing.T) {
	parameters, err := ParseAuthorizationResponseFragment("#id_token=a.b.c&state=x%2By&state=z")
	require.NoError(t, err)
	assert.Equal(t, url.Values{"id_token": {"a.b.c"}, "state": {"x+y", "z"}}, parameters)

	parameters, err = ParseAuthorizationResponseFragment("https://example.com/#a#b")
	assert.ErrorContains(t, err, "error parsing the fragment of the authorization response: ")
	assert.Nil(t, parameters)
}

func testTokenHash(value string) string {
	sum := sha256.Sum256([]byte(value))

	return base64.RawURLEncoding.EncodeToString(sum[:len(sum)/2])
}
