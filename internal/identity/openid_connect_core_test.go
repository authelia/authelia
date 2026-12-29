// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"authelia.com/provider/jose"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestOpenIDConnectCoreAuthorizationExamples(t *testing.T) {
	testCases := []struct {
		name         string
		responseType string
		have         url.Values
		claims       string
		signature    string
		expected     string
	}{
		// OpenID Connect Core 1.0, Section A.2.
		{"ShouldAcceptIDToken", ResponseTypeIDToken, url.Values{}, testCoreIDTokenClaims, testCoreIDTokenSignature, "Jane Doe"},
		// OpenID Connect Core 1.0, Section A.3.
		{"ShouldAcceptIDTokenToken", ResponseTypeIDTokenToken, url.Values{"access_token": {testCoreAccessToken}, "token_type": {"Bearer"}}, testCoreIDTokenTokenClaims, testCoreIDTokenTokenSignature, ""},
		// OpenID Connect Core 1.0, Section A.4.
		{"ShouldAcceptCodeIDToken", ResponseTypeCodeIDToken, url.Values{"code": {testCoreCode}}, testCoreCodeIDTokenClaims, testCoreCodeIDTokenSignature, ""},
		// OpenID Connect Core 1.0, Section A.6.
		{"ShouldAcceptCodeIDTokenToken", ResponseTypeCodeIDTokenToken, url.Values{"code": {testCoreCode}, "access_token": {testCoreAccessToken}, "token_type": {"Bearer"}}, testCoreCodeIDTokenTokenClaims, testCoreCodeIDTokenTokenSignature, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			token := base64.RawURLEncoding.EncodeToString([]byte(`{"kid":"1e9gdk7","alg":"RS256"}`)) + "." + base64.RawURLEncoding.EncodeToString([]byte(tc.claims)) + "." + tc.signature

			tc.have.Set("id_token", token)
			tc.have.Set("state", "af0ifjsldkj")

			parameters, err := ParseAuthorizationResponseFragment("#" + tc.have.Encode())
			require.NoError(t, err)

			server := httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				assert.Equal(t, parameters.Get("code"), r.FormValue("code"))

				rw.Header().Set(headerContentType, mimeApplicationJSON)

				assert.NoError(t, json.MarshalWrite(rw, map[string]any{"access_token": testCoreAccessToken, "token_type": "Bearer", "id_token": token}))
			}))

			t.Cleanup(server.Close)

			var key jose.JSONWebKey

			require.NoError(t, key.UnmarshalJSON([]byte(testCoreJSONWebKey)))

			config := &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
				Issuer:                      "https://server.example.com",
				ClientID:                    "s6BhdRkqt3",
				Scopes:                      []string{"openid", "profile", "email"},
				ResponseType:                tc.responseType,
				ResponseMode:                ResponseModeFragment,
				TokenEndpointAuthMethod:     "none",
				IDTokenSignedResponseAlg:    "RS256",
				AllowMissingIssuerParameter: true,
				AllowUndeclaredPKCE:         true,
				Discovery:                   schema.AuthenticationBackendIdentityProvidersClientOAuth2Discovery{Disable: true},
				Endpoints:                   schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{Authorization: "https://server.example.com/authorize", Token: server.URL},
				JSONWebKeys:                 []schema.JWK{{KeyID: key.KeyID, Use: "sig", Algorithm: "RS256", Key: key.Key}},
			}

			options := providerOptions{caCertPool: newTestCertPool(server), clock: clock.NewFixed(time.Unix(1311280970, 0))}

			provider, err := newOpenIDConnectProvider("example", config, options)
			require.NoError(t, err)

			request, err := provider.AuthorizationRequest(t.Context(), AuthorizationRequestOptions{RedirectURI: "https://client.example.org/cb"})
			require.NoError(t, err)

			state := testRequestState(t, request)
			state.State, state.Nonce = "af0ifjsldkj", "n-0S6_WzA2Mj"

			handle, err := state.MarshalMsg(nil)
			require.NoError(t, err)

			claims, err := provider.Complete(t.Context(), CompletionRequest{
				Parameters: parameters, ResponseMode: ResponseModeFragment, Handle: handle, RedirectURI: "https://client.example.org/cb",
			})
			require.NoError(t, err)

			assert.Equal(t, "248289761001", claims.Subject)
			assert.Equal(t, tc.expected, claims.Name)
		})
	}
}
