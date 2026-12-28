// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"authelia.com/client/oauth2"
	"authelia.com/provider/jose"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestOpenIDConnectProviderAuthorizationRequest(t *testing.T) {
	testCases := []struct {
		name     string
		config   func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2)
		language string
		expected map[string]string
		absent   []string
	}{
		{
			name:     "ShouldRequestTheConfiguredScopes",
			expected: map[string]string{"scope": "openid email"},
			absent:   []string{"response_mode", "ui_locales", "prompt"},
		},
		{
			name:     "ShouldRequestTheChosenLanguage",
			language: "fr-CA",
			expected: map[string]string{"ui_locales": "fr-CA"},
		},
		{
			name: "ShouldRequestTheFormPostResponseMode",
			config: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
				config.ResponseMode = ResponseModeFormPost
			},
			expected: map[string]string{"response_mode": "form_post"},
		},
		{
			name: "ShouldOmitTheQueryResponseMode",
			config: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
				config.ResponseMode = ResponseModeQuery
			},
			absent: []string{"response_mode"},
		},
		{
			name: "ShouldIncludeEachParameterWithAValue",
			config: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
				config.AuthorizationParameters = map[string]string{"prompt": "login select_account", "max_age": "0", "domain_hint": "example.com", "hd": ""}
			},
			expected: map[string]string{"prompt": "login select_account", "max_age": "0", "domain_hint": "example.com"},
			absent:   []string{"hd"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)
			config := server.config()

			if tc.config != nil {
				tc.config(&config)
			}

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			request, err := provider.AuthorizationRequest(t.Context(), AuthorizationRequestOptions{RedirectURI: testRedirectURI, Language: tc.language})
			require.NoError(t, err)

			uri, err := url.Parse(request.URL)
			require.NoError(t, err)

			query, state := uri.Query(), testRequestState(t, request)

			assert.Equal(t, "/authorize", uri.Path)
			assert.Len(t, state.State, 43)
			assert.Len(t, state.Nonce, 43)

			challenge := sha256.Sum256([]byte(state.CodeVerifier))

			for name, value := range map[string]string{
				"response_type": "code", "client_id": "client", "redirect_uri": testRedirectURI, "state": state.State, "nonce": state.Nonce,
				"code_challenge_method": "S256", "code_challenge": base64.RawURLEncoding.EncodeToString(challenge[:]),
			} {
				assert.Equal(t, value, query.Get(name), name)
			}

			for name, value := range tc.expected {
				assert.Equal(t, value, query.Get(name), name)
			}

			for _, name := range tc.absent {
				assert.False(t, query.Has(name), name)
			}
		})
	}
}

func TestOpenIDConnectProviderAuthorizationRequestClaims(t *testing.T) {
	const authTime = `{"id_token":{"auth_time":null}}`

	testCases := []struct {
		name           string
		supported      any
		parameters     map[string]string
		reauthenticate bool
		expected       string
	}{
		{name: "ShouldRequestTheTimeWhenSupported", supported: true, expected: authTime},
		{name: "ShouldRequestTheTimeWithAPrompt", supported: true, parameters: map[string]string{"prompt": "login"}, expected: authTime},
		{name: "ShouldRequestTheTimeWhenReauthenticating", supported: true, reauthenticate: true, expected: authTime},
		{name: "ShouldNotRequestTheTimeWhenNotAdvertised"},
		{name: "ShouldNotRequestTheTimeWhenNotSupported", supported: false},
		{name: "ShouldUseTheConfiguredClaims", supported: true, parameters: map[string]string{"claims": `{"userinfo":{"email":null}}`}, expected: `{"userinfo":{"email":null}}`},
		{name: "ShouldNotRequestTheTimeWhenConfiguredEmpty", supported: true, parameters: map[string]string{"claims": ""}},
		{name: "ShouldRequestTheTimeWithTheAuthenticationContext", supported: true, parameters: map[string]string{"acr_values": "gold"}, expected: authTime},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			if tc.supported != nil {
				server.metadata = map[string]any{"claims_parameter_supported": tc.supported}
			}

			config := server.config()

			config.AuthorizationParameters = tc.parameters

			request, err := newTestOpenIDConnectProvider(t, server.Server, config).AuthorizationRequest(t.Context(), AuthorizationRequestOptions{RedirectURI: testRedirectURI, Reauthenticate: tc.reauthenticate})
			require.NoError(t, err)

			uri, err := url.Parse(request.URL)
			require.NoError(t, err)

			if tc.expected == "" {
				assert.False(t, uri.Query().Has("claims"))
			} else {
				assert.JSONEq(t, tc.expected, uri.Query().Get("claims"))
			}

			assert.Equal(t, tc.parameters["acr_values"], uri.Query().Get("acr_values"))
			assert.Equal(t, 1, server.count("/.well-known/openid-configuration"))
		})
	}
}

func TestOpenIDConnectProviderCompleteShouldNotRequireTheRequestedTime(t *testing.T) {
	old := time.Now().Add(-time.Hour).Unix()

	testCases := []struct {
		name         string
		prompt       string
		ignoresLogin bool
		have         any
		expected     time.Time
		err          error
	}{
		{name: "ShouldAcceptWithoutTheTime", prompt: "login"},
		{name: "ShouldUseTheTime", have: old, expected: time.Unix(old, 0)},
		{name: "ShouldRejectAProviderWhichShowsItIgnoredThePrompt", prompt: "login", have: old, err: oauth2.ErrAuthenticationTooOld},
		{name: "ShouldAcceptAProviderWhichMayIgnoreThePrompt", prompt: "login", ignoresLogin: true, have: old, expected: time.Unix(old, 0)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			server.metadata = map[string]any{"claims_parameter_supported": true}
			server.claims = map[string]any{"auth_time": tc.have}

			config := server.config()

			config.AuthorizationParameters = map[string]string{"prompt": tc.prompt}
			config.AllowIgnoredLoginPrompt = tc.ignoresLogin

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			_, completion := server.authorize(t, provider)

			claims, err := provider.Complete(t.Context(), completion)

			if tc.err != nil {
				assert.Nil(t, claims)
				require.ErrorIs(t, err, tc.err)

				return
			}

			require.NoError(t, err)
			assert.True(t, tc.expected.Equal(claims.AuthenticatedAt))
		})
	}
}

func TestOpenIDConnectProviderAuthorizationRequestPushed(t *testing.T) {
	testCases := []struct {
		name        string
		configured  bool
		metadata    map[string]any
		endpoint    bool
		expected    bool
		expectedErr error
	}{
		{name: "ShouldNotPushWhenItIsOnlySupported", metadata: map[string]any{"pushed_authorization_request_endpoint": "/par"}},
		{name: "ShouldPushWhenConfigured", configured: true, metadata: map[string]any{"pushed_authorization_request_endpoint": "/par"}, expected: true},
		{name: "ShouldPushWhenTheProviderRequiresIt", metadata: map[string]any{"pushed_authorization_request_endpoint": "/par", "require_pushed_authorization_requests": true}, expected: true},
		{name: "ShouldPreferTheConfiguredEndpoint", configured: true, endpoint: true, metadata: map[string]any{"pushed_authorization_request_endpoint": "/other"}, expected: true},
		{name: "ShouldRaiseErrorWithoutAnEndpoint", configured: true, expectedErr: oauth2.ErrEndpointMissing},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			server.metadata = tc.metadata

			if path, ok := tc.metadata["pushed_authorization_request_endpoint"].(string); ok {
				server.metadata["pushed_authorization_request_endpoint"] = server.URL + path
			}

			config := server.config()

			config.RequirePushedAuthorizationRequests = tc.configured

			if tc.endpoint {
				config.Endpoints.PushedAuthorizationRequest = server.URL + "/par"
			}

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			request, err := provider.AuthorizationRequest(t.Context(), AuthorizationRequestOptions{RedirectURI: testRedirectURI})

			if tc.expectedErr != nil {
				assert.Nil(t, request)
				require.ErrorIs(t, err, tc.expectedErr)

				return
			}

			require.NoError(t, err)

			uri, err := url.Parse(request.URL)
			require.NoError(t, err)

			if !tc.expected {
				assert.Zero(t, server.count("/par"))
				assert.False(t, uri.Query().Has("request_uri"))

				return
			}

			assert.Equal(t, url.Values{"client_id": {"client"}, "request_uri": {"urn:ietf:params:oauth:request_uri:abc"}}, uri.Query())
			assert.Equal(t, 1, server.count("/par"))
			assert.Equal(t, testRequestState(t, request).State, server.form("/par").Get("state"))
			assert.NotEmpty(t, server.header("/par").Get(headerAuthorization))
		})
	}
}

func TestOpenIDConnectProviderAuthorizationRequestPushedShouldRaiseErrors(t *testing.T) {
	testCases := []struct {
		name     string
		status   int
		body     string
		expected []string
	}{
		{"ShouldDescribeAnErrorResponse", http.StatusBadRequest, `{"error":"invalid_request","error_description":"missing\na parameter"}`, []string{"400", "invalid_request", "missinga parameter"}},
		{"ShouldDescribeAnotherResponse", http.StatusForbidden, `<html>forbidden</html>`, []string{"403"}},
		{"ShouldRejectAnAbsentRequestURI", http.StatusCreated, `{"expires_in":60}`, []string{"request_uri"}},
		{"ShouldRejectADuplicateRequestURI", http.StatusCreated, `{"request_uri":"urn:a","request_uri":"urn:b"}`, []string{"response is invalid"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			server.metadata = map[string]any{"pushed_authorization_request_endpoint": server.URL + "/par", "require_pushed_authorization_requests": true}
			server.par = respond(tc.status, mimeApplicationJSON, tc.body)

			request, err := newTestOpenIDConnectProvider(t, server.Server, server.config()).AuthorizationRequest(t.Context(), AuthorizationRequestOptions{RedirectURI: testRedirectURI})

			assert.Nil(t, request)
			require.ErrorContains(t, err, "error constructing the authorization request for provider 'example': ")

			for _, expected := range tc.expected {
				assert.ErrorContains(t, err, expected)
			}

			assert.NotContains(t, err.Error(), "html")
			assert.Equal(t, 1, server.count("/par"))
		})
	}
}

func TestOpenIDConnectProviderDiscovery(t *testing.T) {
	testCases := []struct {
		name     string
		metadata map[string]any
		config   func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2)
		expected error
	}{
		{name: "ShouldAcceptOmittedCapabilities"},
		{name: "ShouldRejectUndeclaredChallengeMethods", metadata: map[string]any{"code_challenge_methods_supported": nil}, expected: oauth2.ErrMetadataUnsupported},
		{
			name:     "ShouldAcceptUndeclaredChallengeMethodsWhenAllowed",
			metadata: map[string]any{"code_challenge_methods_supported": nil},
			config: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
				config.AllowUndeclaredPKCE = true
			},
		},
		{
			name:     "ShouldRejectAnUnadvertisedChallengeMethodWhenUndeclaredAllowed",
			metadata: map[string]any{"code_challenge_methods_supported": []string{"plain"}},
			config: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
				config.AllowUndeclaredPKCE = true
			},
			expected: oauth2.ErrMetadataUnsupported,
		},
		{
			name: "ShouldAcceptAdvertisedCapabilities",
			metadata: map[string]any{
				"id_token_signing_alg_values_supported": []string{"RS256", "ES256"}, "code_challenge_methods_supported": []string{"plain", "S256"},
				"token_endpoint_auth_methods_supported": []string{"client_secret_basic"}, "response_modes_supported": []string{"query", "form_post"},
				"userinfo_signing_alg_values_supported": []string{"ES256"},
			},
			config: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
				config.IDTokenSignedResponseAlg, config.UserInfoSignedResponseAlg, config.ResponseMode = "ES256", "ES256", ResponseModeFormPost
			},
		},
		{name: "ShouldRejectAnotherIssuer", metadata: map[string]any{"issuer": "https://elsewhere.example.com"}, expected: oauth2.ErrIssuerMismatch},
		{name: "ShouldRejectAnAbsentAuthorizationEndpoint", metadata: map[string]any{"authorization_endpoint": nil}, expected: oauth2.ErrEndpointMissing},
		{name: "ShouldRejectAnAbsentTokenEndpoint", metadata: map[string]any{"token_endpoint": nil}, expected: oauth2.ErrEndpointMissing},
		{name: "ShouldRejectAnInsecureAuthorizationEndpoint", metadata: map[string]any{"authorization_endpoint": "http://op.example.com/authorize"}, expected: oauth2.ErrURLInsecure},
		{name: "ShouldRejectAnInsecureTokenEndpoint", metadata: map[string]any{"token_endpoint": "http://op.example.com/token"}, expected: oauth2.ErrURLInsecure}, //nolint:gosec // This is a URL, not a credential.
		{name: "ShouldRejectAnInsecureUserInfoEndpoint", metadata: map[string]any{"userinfo_endpoint": "http://op.example.com/userinfo"}, expected: oauth2.ErrURLInsecure},
		{name: "ShouldRejectAnInsecureJWKSURI", metadata: map[string]any{"jwks_uri": "http://op.example.com/jwks.json"}, expected: oauth2.ErrURLInsecure},
		{name: "ShouldRejectAnUnadvertisedChallengeMethod", metadata: map[string]any{"code_challenge_methods_supported": []string{"plain"}}, expected: oauth2.ErrMetadataUnsupported},
		{name: "ShouldRejectAnUnadvertisedAuthMethod", metadata: map[string]any{"token_endpoint_auth_methods_supported": []string{"private_key_jwt"}}, expected: oauth2.ErrMetadataUnsupported},
		{name: "ShouldRejectUnsupportedAlgs", metadata: map[string]any{"id_token_signing_alg_values_supported": []string{"HS256", "EdDSA"}}, expected: oauth2.ErrMetadataUnsupported},
		{
			name:     "ShouldRejectAnUnadvertisedAlg",
			metadata: map[string]any{"id_token_signing_alg_values_supported": []string{"RS256"}},
			config: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
				config.IDTokenSignedResponseAlg = "ES256"
			},
			expected: oauth2.ErrMetadataUnsupported,
		},
		{
			name:     "ShouldRejectAnUnadvertisedUserInfoAlg",
			metadata: map[string]any{"userinfo_signing_alg_values_supported": []string{"RS256"}},
			config: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
				config.UserInfoSignedResponseAlg = "ES256"
			},
			expected: oauth2.ErrMetadataUnsupported,
		},
		{
			name:     "ShouldRejectAnUnadvertisedResponseMode",
			metadata: map[string]any{"response_modes_supported": []string{"query"}},
			config: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
				config.ResponseMode = ResponseModeFormPost
			},
			expected: oauth2.ErrMetadataUnsupported,
		},
		{
			name:     "ShouldRejectAnUnadvertisedPrompt",
			metadata: map[string]any{"prompt_values_supported": []string{"none"}},
			config: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
				config.AuthorizationParameters = map[string]string{"prompt": "login"}
			},
			expected: oauth2.ErrMetadataUnsupported,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			server.metadata = tc.metadata

			config := server.config()

			if tc.config != nil {
				tc.config(&config)
			}

			_, err := newTestOpenIDConnectProvider(t, server.Server, config).AuthorizationRequest(t.Context(), AuthorizationRequestOptions{RedirectURI: testRedirectURI})

			if tc.expected != nil {
				require.ErrorIs(t, err, tc.expected)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestOpenIDConnectProviderShouldDiscoverOnFirstUseOnly(t *testing.T) {
	server := newTestOpenIDConnectServer(t)

	const path = "/.well-known/openid-configuration"

	provider := newTestOpenIDConnectProvider(t, server.Server, server.config())

	assert.Zero(t, server.count(path), "a provider which is unavailable must not prevent Authelia from starting")

	server.metadata = map[string]any{"issuer": "https://elsewhere.example.com"}

	_, err := provider.AuthorizationRequest(t.Context(), AuthorizationRequestOptions{RedirectURI: testRedirectURI})
	require.ErrorIs(t, err, oauth2.ErrDiscoveryFailed)

	server.metadata = nil

	for range 3 {
		_, completion := server.authorize(t, provider)

		_, err = provider.Complete(t.Context(), completion)
		require.NoError(t, err)
	}

	assert.Equal(t, 2, server.count(path))
	assert.Equal(t, 1, server.count("/jwks.json"))
}

func TestOpenIDConnectProviderShouldUseTheTrustedCertificatePool(t *testing.T) {
	server := newTestOpenIDConnectServer(t)
	config := server.config()

	provider, err := newOpenIDConnectProvider("example", &config, providerOptions{})
	require.NoError(t, err)

	_, err = provider.AuthorizationRequest(t.Context(), AuthorizationRequestOptions{RedirectURI: testRedirectURI})

	require.ErrorContains(t, err, "certificate")
}

func TestOpenIDConnectProviderShouldNotDiscoverWhenDisabled(t *testing.T) {
	server := newTestOpenIDConnectServer(t)
	config := server.config()

	config.Discovery.Disable = true
	config.AllowUndeclaredPKCE = true
	config.Endpoints.Authorization = server.URL + "/authorize"
	config.Endpoints.Token = server.URL + "/token"
	config.JSONWebKeys = []schema.JWK{{KeyID: "kid1", Use: "sig", Algorithm: "RS256", Key: server.key.Public()}}

	provider := newTestOpenIDConnectProvider(t, server.Server, config)

	_, completion := server.authorize(t, provider)

	claims, err := provider.Complete(t.Context(), completion)
	require.NoError(t, err)

	assert.Equal(t, "abc123", claims.Subject)
	assert.Zero(t, server.count("/.well-known/openid-configuration"))
	assert.Zero(t, server.count("/jwks.json"), "the configured keys must be used")
}

func TestOpenIDConnectProviderCompleteShouldRequireTheIssuer(t *testing.T) {
	testCases := []struct {
		name       string
		allowed    bool
		configured bool
		shared     bool
		advertised any
		required   bool
	}{
		{name: "ShouldRequireItByDefault", required: true},
		{name: "ShouldNotRequireItWhenAllowed", allowed: true},
		{name: "ShouldNotRequireItWhenAllowedAndNotAdvertised", allowed: true, advertised: false},
		{name: "ShouldRequireItWhenAllowedButConfigured", allowed: true, configured: true, required: true},
		{name: "ShouldRequireItWhenAllowedButAdvertised", allowed: true, advertised: true, required: true},
		{name: "ShouldRequireItForTheSharedRedirectURI", shared: true, required: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			server.metadata = map[string]any{"authorization_response_iss_parameter_supported": tc.advertised}

			config := server.config()

			config.AllowMissingIssuerParameter, config.AuthorizationResponseIssParameterSupported, config.SharedRedirectURI = tc.allowed, tc.configured, tc.shared

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			_, completion := server.authorize(t, provider)

			completion.Parameters.Del("iss")

			_, err := provider.Complete(t.Context(), completion)

			if tc.required {
				require.ErrorIs(t, err, oauth2.ErrIssuerMissing)
				assert.Zero(t, server.count("/token"))
			} else {
				require.NoError(t, err)
			}

			_, completion = server.authorize(t, provider)

			completion.Parameters.Set("iss", server.URL)

			_, err = provider.Complete(t.Context(), completion)
			require.NoError(t, err)
		})
	}
}

func TestOpenIDConnectProviderCompleteShouldAuthenticateTheClient(t *testing.T) {
	for _, method := range []string{"client_secret_basic", "client_secret_post", "none"} {
		t.Run(method, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)
			config := server.config()

			config.TokenEndpointAuthMethod = method

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			request, completion := server.authorize(t, provider)

			_, err := provider.Complete(t.Context(), completion)
			require.NoError(t, err)

			form := server.form("/token")

			username, password, basic := (&http.Request{Header: server.header("/token")}).BasicAuth()

			assert.Equal(t, method == "client_secret_basic", basic)

			if basic {
				assert.Equal(t, []string{"client", "secret"}, []string{username, password})
			} else {
				assert.Equal(t, "client", form.Get("client_id"))
			}

			assert.Equal(t, method == "client_secret_post", form.Get("client_secret") == "secret")
			assert.Equal(t, "authorization_code", form.Get("grant_type"))
			assert.Equal(t, "the-code", form.Get("code"))
			assert.Equal(t, testRedirectURI, form.Get("redirect_uri"))
			assert.Equal(t, testRequestState(t, request).CodeVerifier, form.Get("code_verifier"))
		})
	}
}

func TestOpenIDConnectProviderCompleteShouldAuthenticateTheClientWithAPrivateKey(t *testing.T) {
	keyRSA, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	keyECDSA, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	testCases := []struct {
		name string
		have schema.AuthenticationBackendIdentityProvidersClientOAuth2SigningKey
	}{
		{"ShouldUseAnRSAKey", schema.AuthenticationBackendIdentityProvidersClientOAuth2SigningKey{KeyID: "abc", Algorithm: "PS256", Key: keyRSA}},
		{"ShouldUseAnECDSAKey", schema.AuthenticationBackendIdentityProvidersClientOAuth2SigningKey{KeyID: "def", Algorithm: "ES256", Key: keyECDSA}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)
			config := server.config()

			config.ClientSecret = ""
			config.TokenEndpointAuthMethod = "private_key_jwt"
			config.TokenEndpointAuthSigningKey = tc.have

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			_, completion := server.authorize(t, provider)

			_, err := provider.Complete(t.Context(), completion)
			require.NoError(t, err)

			form := server.form("/token")

			assert.Empty(t, server.header("/token").Get("Authorization"))
			assert.Empty(t, form.Get("client_secret"))
			assert.Equal(t, "urn:ietf:params:oauth:client-assertion-type:jwt-bearer", form.Get("client_assertion_type"))

			claims := jwt.MapClaims{}

			token, err := jwt.ParseWithClaims(form.Get("client_assertion"), claims, func(_ *jwt.Token) (any, error) {
				return tc.have.Key.Public(), nil
			}, jwt.WithValidMethods([]string{tc.have.Algorithm}), jwt.WithIssuer("client"), jwt.WithSubject("client"), jwt.WithAudience(server.URL), jwt.WithExpirationRequired())
			require.NoError(t, err)

			assert.Equal(t, tc.have.KeyID, token.Header["kid"])
			assert.NotEmpty(t, claims["jti"])
		})
	}
}

func TestOpenIDConnectProviderShouldRejectAPrivateKeyWhichCanNotBeUsed(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)

	config := newTestOpenIDConnectServer(t).config()

	config.TokenEndpointAuthMethod = "private_key_jwt"
	config.TokenEndpointAuthSigningKey = schema.AuthenticationBackendIdentityProvidersClientOAuth2SigningKey{Algorithm: "ES256", Key: key}

	provider, err := newOpenIDConnectProvider("example", &config, providerOptions{})
	require.ErrorIs(t, err, oauth2.ErrConfigInvalid)
	assert.ErrorContains(t, err, "error configuring provider 'example'")
	assert.Nil(t, provider)
}

func TestOpenIDConnectProviderCompleteShouldRequireTheAuthenticationContext(t *testing.T) {
	testCases := []struct {
		name string
		have string
		acr  any
		err  error
	}{
		{"ShouldNotRequireAnyByDefault", "", nil, nil},
		{"ShouldNotRequireAnyWhenNoneAreRequested", "", "urn:example:bronze", nil},
		{"ShouldAcceptTheRequestedValue", "urn:example:gold", "urn:example:gold", nil},
		{"ShouldAcceptAnyOfTheRequestedValues", "urn:example:gold urn:example:silver", "urn:example:silver", nil},
		{"ShouldRejectAnotherValue", "urn:example:gold", "urn:example:bronze", oauth2.ErrACRUnmet},
		{"ShouldRejectAnAbsentValue", "urn:example:gold", nil, oauth2.ErrACRUnmet},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			server.claims = map[string]any{"acr": tc.acr}

			config := server.config()

			config.AuthorizationParameters = map[string]string{"acr_values": tc.have}

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			request, completion := server.authorize(t, provider)

			uri, err := url.Parse(request.URL)
			require.NoError(t, err)

			assert.Equal(t, tc.have, uri.Query().Get("acr_values"))

			claims, err := provider.Complete(t.Context(), completion)

			if tc.err != nil {
				assert.Nil(t, claims)
				require.ErrorIs(t, err, tc.err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, "abc123", claims.Subject)
		})
	}
}

func TestOpenIDConnectProviderCompleteIDToken(t *testing.T) {
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	hash := sha256.Sum256([]byte("at"))

	now := time.Now()

	testCases := []struct {
		name   string
		claims map[string]any
		sign   func(t *testing.T, server *testOpenIDConnectServer) func(claims jwt.MapClaims) string
		err    error
	}{
		{name: "ShouldAcceptAValidToken"},
		{name: "ShouldAcceptATokenWithinTheLeeway", claims: map[string]any{"exp": now.Add(-time.Second * 30).Unix(), "iat": now.Add(time.Second * 30).Unix()}},
		{name: "ShouldAcceptAMatchingAccessTokenHash", claims: map[string]any{"at_hash": base64.RawURLEncoding.EncodeToString(hash[:16])}},
		{name: "ShouldRejectAnotherAccessTokenHash", claims: map[string]any{"at_hash": "other"}, err: oauth2.ErrClaimInvalid},
		{name: "ShouldRejectAnotherIssuer", claims: map[string]any{"iss": "https://evil.example.org"}, err: oauth2.ErrClaimInvalid},
		{name: "ShouldRejectAnAbsentIssuer", claims: map[string]any{"iss": nil}, err: oauth2.ErrClaimInvalid},
		{name: "ShouldRejectAnotherAudience", claims: map[string]any{"aud": "other"}, err: oauth2.ErrClaimInvalid},
		{name: "ShouldRejectAnAbsentAudience", claims: map[string]any{"aud": nil}, err: oauth2.ErrClaimInvalid},
		{name: "ShouldRejectAnUntrustedAudience", claims: map[string]any{"aud": []string{"client", "other"}, "azp": "client"}, err: oauth2.ErrClaimInvalid},
		{name: "ShouldRejectAnotherNonce", claims: map[string]any{"nonce": "other"}, err: oauth2.ErrClaimInvalid},
		{name: "ShouldRejectAnAbsentNonce", claims: map[string]any{"nonce": nil}, err: oauth2.ErrClaimInvalid},
		{name: "ShouldRejectAnExpiredToken", claims: map[string]any{"exp": now.Add(-time.Minute * 5).Unix()}, err: oauth2.ErrClaimInvalid},
		{name: "ShouldRejectAnAbsentExpiration", claims: map[string]any{"exp": nil}, err: oauth2.ErrClaimInvalid},
		{name: "ShouldRejectAFutureIssuedAt", claims: map[string]any{"iat": now.Add(time.Minute * 5).Unix()}, err: oauth2.ErrClaimInvalid},
		{name: "ShouldRejectAnAbsentSubject", claims: map[string]any{"sub": nil}, err: oauth2.ErrClaimInvalid},
		{
			name: "ShouldRejectASignatureByAnotherKey",
			sign: func(t *testing.T, _ *testOpenIDConnectServer) func(claims jwt.MapClaims) string {
				return func(claims jwt.MapClaims) string {
					return signTestToken(t, jwt.SigningMethodRS256, other, "kid1", claims)
				}
			},
			err: oauth2.ErrSignatureInvalid,
		},
		{
			name: "ShouldRejectAnUnknownKey",
			sign: func(t *testing.T, server *testOpenIDConnectServer) func(claims jwt.MapClaims) string {
				return func(claims jwt.MapClaims) string {
					return signTestToken(t, jwt.SigningMethodRS256, server.key, "kid-absent", claims)
				}
			},
			err: oauth2.ErrKeyNotFound,
		},
		{
			name: "ShouldAcceptATokenWithoutAKeyID",
			sign: func(t *testing.T, server *testOpenIDConnectServer) func(claims jwt.MapClaims) string {
				return func(claims jwt.MapClaims) string {
					return signTestToken(t, jwt.SigningMethodRS256, server.key, "", claims)
				}
			},
		},
		{
			name: "ShouldRejectAnUnsecuredToken",
			sign: func(t *testing.T, _ *testOpenIDConnectServer) func(claims jwt.MapClaims) string {
				return func(claims jwt.MapClaims) string {
					return signTestToken(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, "kid1", claims)
				}
			},
			err: oauth2.ErrSignatureInvalid,
		},
		{
			name: "ShouldRejectATokenSignedWithTheClientSecret",
			sign: func(t *testing.T, _ *testOpenIDConnectServer) func(claims jwt.MapClaims) string {
				return func(claims jwt.MapClaims) string {
					return signTestToken(t, jwt.SigningMethodHS256, []byte("secret"), "kid1", claims)
				}
			},
			err: oauth2.ErrSignatureInvalid,
		},
		{
			name: "ShouldRejectAnAbsentToken",
			sign: func(_ *testing.T, _ *testOpenIDConnectServer) func(claims jwt.MapClaims) string {
				return func(_ jwt.MapClaims) string { return "" }
			},
			err: oauth2.ErrIDTokenMissing,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			server.claims = tc.claims

			if tc.sign != nil {
				server.sign = tc.sign(t, server)
			}

			provider := newTestOpenIDConnectProvider(t, server.Server, server.config())

			_, completion := server.authorize(t, provider)

			claims, err := provider.Complete(t.Context(), completion)

			if tc.err != nil {
				assert.Nil(t, claims)
				require.ErrorIs(t, err, tc.err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, server.URL, claims.Issuer)
			assert.Equal(t, "abc123", claims.Subject)
		})
	}
}

func TestOpenIDConnectProviderCompleteShouldFollowKeyRotation(t *testing.T) {
	server := newTestOpenIDConnectServer(t)
	provider := newTestOpenIDConnectProvider(t, server.Server, server.config())

	for _, kid := range []string{"a", "b", "c"} {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)

		server.jwk = jose.JSONWebKey{KeyID: kid, Key: key.Public(), Algorithm: "RS256", Use: "sig"}
		server.sign = func(claims jwt.MapClaims) string {
			return signTestToken(t, jwt.SigningMethodRS256, key, kid, claims)
		}

		_, completion := server.authorize(t, provider)

		_, err = provider.Complete(t.Context(), completion)
		require.NoError(t, err)
	}
}

func TestOpenIDConnectProviderCompleteAuthenticationMethodsReference(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		expected []string
	}{
		{"ShouldReturnTheValues", []string{"pwd", "otp"}, []string{"pwd", "otp"}},
		{"ShouldAcceptAString", "pwd", []string{"pwd"}},
		{"ShouldReturnNothingWhenAbsent", nil, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			server.claims = map[string]any{"amr": tc.have}

			provider := newTestOpenIDConnectProvider(t, server.Server, server.config())

			_, completion := server.authorize(t, provider)

			claims, err := provider.Complete(t.Context(), completion)
			require.NoError(t, err)

			assert.Equal(t, tc.expected, claims.AuthenticationMethodsReference)
		})
	}
}

func TestOpenIDConnectProviderCompleteUserInfo(t *testing.T) {
	idToken := map[string]any{"preferred_username": "john", "name": "John Smith", "email": "john@example.com", "custom": "id_token"}

	testCases := []struct {
		name        string
		status      int
		contentType string
		body        string
		expected    []string
		err         error
	}{
		{name: "ShouldPreferTheUserInfo", status: http.StatusOK, contentType: "application/json; charset=utf-8", body: `{"sub":"abc123","preferred_username":"other","name":"Other","email":"other@example.com","custom":"userinfo"}`, expected: []string{"other", "Other", "other@example.com"}},
		{name: "ShouldKeepTheIDTokenClaimsItOmitsOrLeavesEmpty", status: http.StatusOK, contentType: mimeApplicationJSON, body: `{"sub":"abc123","name":"Other","email":"","custom":"userinfo"}`, expected: []string{"john", "Other", "john@example.com"}},
		{name: "ShouldIgnoreClaimsWhichAreNotStrings", status: http.StatusOK, contentType: mimeApplicationJSON, body: `{"sub":"abc123","name":12345,"custom":"userinfo"}`, expected: []string{"john", "John Smith", "john@example.com"}},
		{name: "ShouldRejectAnotherSubject", status: http.StatusOK, contentType: mimeApplicationJSON, body: `{"sub":"other","name":"Mallory"}`, err: oauth2.ErrUserInfoSubjectMismatch},
		{name: "ShouldRejectAnAbsentSubject", status: http.StatusOK, contentType: mimeApplicationJSON, body: `{"name":"Mallory"}`, err: oauth2.ErrResponseInvalid},
		{name: "ShouldRejectADuplicateSubject", status: http.StatusOK, contentType: mimeApplicationJSON, body: `{"sub":"other","sub":"abc123"}`, err: oauth2.ErrResponseInvalid},
		{name: "ShouldRejectAJWT", status: http.StatusOK, contentType: "application/jwt", body: `eyJhbGciOiJub25lIn0.eyJzdWIiOiJhYmMxMjMifQ.`, err: oauth2.ErrResponseInvalid},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			server.claims = idToken
			server.metadata = map[string]any{"userinfo_endpoint": server.URL + "/userinfo"}
			server.userinfo = respond(tc.status, tc.contentType, tc.body)

			provider := newTestOpenIDConnectProvider(t, server.Server, server.config())

			_, completion := server.authorize(t, provider)

			claims, err := provider.Complete(t.Context(), completion)

			assert.Equal(t, "Bearer at", server.header("/userinfo").Get(headerAuthorization))

			if tc.err != nil {
				assert.Nil(t, claims)
				require.ErrorIs(t, err, tc.err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.expected, []string{claims.PreferredUsername, claims.Name, claims.Email})
			assert.Equal(t, "id_token", claims.RawIDToken["custom"])
			assert.Equal(t, "userinfo", claims.RawUserInfo["custom"])
		})
	}
}

func TestOpenIDConnectProviderCompleteShouldNotRequireAUserInfoEndpoint(t *testing.T) {
	server := newTestOpenIDConnectServer(t)

	server.claims = map[string]any{"name": "John Smith"}

	provider := newTestOpenIDConnectProvider(t, server.Server, server.config())

	_, completion := server.authorize(t, provider)

	claims, err := provider.Complete(t.Context(), completion)
	require.NoError(t, err)

	assert.Equal(t, "John Smith", claims.Name)
	assert.Empty(t, claims.RawUserInfo)
}

func TestOpenIDConnectProviderCompleteSignedUserInfo(t *testing.T) {
	testCases := []struct {
		name     string
		have     jwt.MapClaims
		allow    bool
		expected error
	}{
		{"ShouldAcceptTheIssuerAndAudience", jwt.MapClaims{"iss": "", "aud": "client", "sub": "abc123"}, false, nil},
		{"ShouldRejectAnAbsentIssuerAndAudience", jwt.MapClaims{"sub": "abc123"}, false, oauth2.ErrResponseInvalid},
		{"ShouldRejectAnAbsentAudience", jwt.MapClaims{"iss": "", "sub": "abc123"}, false, oauth2.ErrResponseInvalid},
		{"ShouldAcceptAnAbsentIssuerAndAudienceWhenAllowed", jwt.MapClaims{"sub": "abc123"}, true, nil},
		{"ShouldRejectAnotherIssuer", jwt.MapClaims{"iss": "https://evil.example.org", "sub": "abc123"}, true, oauth2.ErrResponseInvalid},
		{"ShouldRejectAnotherAudience", jwt.MapClaims{"aud": "other", "sub": "abc123"}, true, oauth2.ErrResponseInvalid},
		{"ShouldRejectAnotherSubject", jwt.MapClaims{"iss": "", "aud": "client", "sub": "other"}, false, oauth2.ErrUserInfoSubjectMismatch},
		{"ShouldRejectAnExpiredResponse", jwt.MapClaims{"iss": "", "aud": "client", "sub": "abc123", "exp": 1}, false, oauth2.ErrResponseInvalid},
		{"ShouldRejectAnUnsignedResponse", nil, false, oauth2.ErrResponseInvalid},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			if value, ok := tc.have["iss"]; ok && value == "" {
				tc.have["iss"] = server.URL
			}

			server.metadata = map[string]any{"userinfo_endpoint": server.URL + "/userinfo"}

			if tc.have == nil {
				server.userinfo = respond(http.StatusOK, mimeApplicationJSON, `{"sub":"abc123"}`)
			} else {
				server.userinfo = respond(http.StatusOK, "application/jwt", signTestToken(t, jwt.SigningMethodRS256, server.key, "kid1", tc.have))
			}

			config := server.config()

			config.UserInfoSignedResponseAlg, config.AllowIncompleteUserInfo = "RS256", tc.allow

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			_, completion := server.authorize(t, provider)

			_, err := provider.Complete(t.Context(), completion)

			if tc.expected != nil {
				require.ErrorIs(t, err, tc.expected)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestOpenIDConnectProviderShouldUseTheClock(t *testing.T) {
	server := newTestOpenIDConnectServer(t)
	config := server.config()
	now := time.Now()

	at := func(now time.Time) Provider {
		provider, err := newOpenIDConnectProvider("example", &config, providerOptions{caCertPool: newTestCertPool(server.Server), clock: clock.NewFixed(now)})
		require.NoError(t, err)

		return provider
	}

	_, completion := server.authorize(t, at(now))

	_, err := at(now.Add(time.Hour)).Complete(t.Context(), completion)
	require.ErrorIs(t, err, oauth2.ErrStateExpired)

	_, err = at(now).Complete(t.Context(), completion)
	require.NoError(t, err)
}

func TestOpenIDConnectProviderHandleShouldSurviveStorage(t *testing.T) {
	server := newTestOpenIDConnectServer(t)

	_, completion := server.authorize(t, newTestOpenIDConnectProvider(t, server.Server, server.config()))

	stored, err := (&session.ExternalIdentityFlow{Handle: completion.Handle}).MarshalMsg(nil)
	require.NoError(t, err)

	flow := session.ExternalIdentityFlow{}

	_, err = flow.UnmarshalMsg(stored)
	require.NoError(t, err)

	completion.Handle = flow.Handle

	_, err = newTestOpenIDConnectProvider(t, server.Server, server.config()).Complete(t.Context(), completion)
	require.NoError(t, err)
}

func TestOpenIDConnectProviderShouldPreloadTheKeys(t *testing.T) {
	server := newTestOpenIDConnectServer(t)
	provider := newTestOpenIDConnectProvider(t, server.Server, server.config())

	ctx, cancel := context.WithCancel(t.Context())

	_, err := provider.AuthorizationRequest(ctx, AuthorizationRequestOptions{RedirectURI: testRedirectURI})
	require.NoError(t, err)

	cancel()

	require.Eventually(t, func() bool { return server.count("/jwks.json") == 1 }, time.Second*5, time.Millisecond*5)

	_, completion := server.authorize(t, provider)

	_, err = provider.Complete(t.Context(), completion)
	require.NoError(t, err)

	assert.Equal(t, 1, server.count("/jwks.json"))
}

func TestOpenIDConnectProviderAuthorizationRequestInteractive(t *testing.T) {
	testCases := []struct {
		name        string
		prompt      string
		interactive bool
		expected    string
	}{
		{"ShouldUseTheConfiguredPrompt", "none", false, "none"},
		{"ShouldNotAddAPrompt", "", false, ""},
		{"ShouldAddAPrompt", "", true, "login"},
		{"ShouldReplaceAPromptWithoutInteraction", "none", true, "login"},
		{"ShouldReplaceAnUnknownPrompt", "other", true, "login"},
		{"ShouldReplaceAPartlyUnknownPrompt", "login other", true, "login"},
		{"ShouldRetainLogin", "login", true, "login"},
		{"ShouldRetainAnotherInteraction", "select_account", true, "select_account"},
		{"ShouldRetainEachInteraction", "consent select_account", true, "consent select_account"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)
			config := server.config()

			config.AuthorizationParameters = map[string]string{"prompt": tc.prompt}

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			request, err := provider.AuthorizationRequest(t.Context(), AuthorizationRequestOptions{RedirectURI: testRedirectURI, Interactive: tc.interactive})
			require.NoError(t, err)

			uri, err := url.Parse(request.URL)
			require.NoError(t, err)

			assert.Equal(t, tc.expected, uri.Query().Get("prompt"))
		})
	}
}

func TestOpenIDConnectProviderAuthorizationRequestReauthenticate(t *testing.T) {
	testCases := []struct {
		name           string
		prompt         string
		maxAge         string
		ignoresLogin   bool
		reauthenticate bool
		expected       string
		expectedMaxAge string
	}{
		{"ShouldNotAddAPrompt", "", "", false, false, "", ""},
		{"ShouldUseTheConfiguredPrompt", "select_account", "", false, false, "select_account", ""},
		{"ShouldUseTheConfiguredMaximumAge", "", "300", false, false, "", "300"},
		{"ShouldAddLogin", "", "", false, true, "login", "0"},
		{"ShouldReplaceAPromptWhichDoesNotAuthenticate", "select_account", "", false, true, "login", "0"},
		{"ShouldReplaceNone", "none", "", false, true, "login", "0"},
		{"ShouldRetainAPromptWhichDoes", "login consent", "", false, true, "login consent", "0"},
		{"ShouldReplaceTheConfiguredMaximumAge", "login", "300", false, true, "login", "0"},
		{"ShouldNotLimitTheAgeWhenThePromptMayBeIgnored", "login", "", true, true, "login", ""},
		{"ShouldRetainTheConfiguredMaximumAgeWhenThePromptMayBeIgnored", "login", "300", true, true, "login", "300"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)
			config := server.config()

			config.AuthorizationParameters = map[string]string{"prompt": tc.prompt, "max_age": tc.maxAge}
			config.AllowIgnoredLoginPrompt = tc.ignoresLogin

			request, err := newTestOpenIDConnectProvider(t, server.Server, config).AuthorizationRequest(t.Context(), AuthorizationRequestOptions{RedirectURI: testRedirectURI, Reauthenticate: tc.reauthenticate})
			require.NoError(t, err)

			uri, err := url.Parse(request.URL)
			require.NoError(t, err)

			assert.Equal(t, tc.expected, uri.Query().Get("prompt"))
			assert.Equal(t, tc.expectedMaxAge, uri.Query().Get("max_age"))
		})
	}
}

func TestOpenIDConnectProviderCompleteShouldProveTheReauthentication(t *testing.T) {
	now := time.Now().Unix()

	testCases := []struct {
		name         string
		ignoresLogin bool
		have         any
		expected     bool
		err          error
	}{
		{"ShouldAcceptANewAuthentication", false, now + 5, true, nil},
		{"ShouldRejectAnEarlierAuthentication", false, now - 3600, false, oauth2.ErrAuthenticationTooOld},
		{"ShouldRejectWithoutTheTime", false, nil, false, oauth2.ErrClaimInvalid},
		{"ShouldAcceptAnEarlierAuthenticationWhenThePromptMayBeIgnored", true, now - 3600, true, nil},
		{"ShouldAcceptWithoutTheTimeWhenThePromptMayBeIgnored", true, nil, false, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			server.claims = map[string]any{"auth_time": tc.have}

			config := server.config()

			config.AllowIgnoredLoginPrompt = tc.ignoresLogin

			_, completion := server.authorize(t, newTestOpenIDConnectProvider(t, server.Server, config), func(options *AuthorizationRequestOptions) { options.Reauthenticate = true })

			claims, err := newTestOpenIDConnectProvider(t, server.Server, config).Complete(t.Context(), completion)

			if tc.err != nil {
				assert.Nil(t, claims)
				require.ErrorIs(t, err, tc.err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.expected, !claims.AuthenticatedAt.IsZero())
		})
	}
}

func TestAuthenticatedAt(t *testing.T) {
	requested := time.Unix(1_000_000, 500_000_000)

	at := func(offset time.Duration) *int64 { return new(requested.Add(offset).Unix()) }

	testCases := []struct {
		name     string
		login    bool
		claim    *int64
		expected time.Time
	}{
		{name: "ShouldBeUnknownWithoutTheClaim"},
		{name: "ShouldBeUnknownWithoutTheClaimWhenAsked", login: true},
		{name: "ShouldUseAnEarlierTime", claim: at(-time.Hour), expected: time.Unix(996_400, 0)},
		{name: "ShouldUseALaterTime", login: true, claim: at(time.Second * 10), expected: time.Unix(1_000_010, 0)},
		{name: "ShouldUseTheSameSecond", login: true, claim: at(0), expected: time.Unix(1_000_000, 0)},
		{name: "ShouldUseTheTimeOfAnIgnoredRequest", login: true, claim: at(-time.Hour), expected: time.Unix(996_400, 0)},
		{name: "ShouldUseTheRequestWhenTheClockOfTheProviderIsBehind", login: true, claim: at(-time.Second * 30), expected: time.Unix(1_000_000, 0)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := authenticatedAt(oauth2.State{CreatedAt: requested, LoginRequested: tc.login}, tc.claim)

			assert.True(t, tc.expected.Equal(actual), "expected %s but got %s", tc.expected, actual)
		})
	}
}

func TestOpenIDConnectProviderShouldRequireTheIssuerForASharedRedirectURI(t *testing.T) {
	config := newTestOpenIDConnectServer(t).config()

	config.SharedRedirectURI = true
	config.AllowMissingIssuerParameter = true

	_, err := newOpenIDConnectProvider("example", &config, providerOptions{})
	require.ErrorIs(t, err, oauth2.ErrConfigInvalid)
}

func TestOpenIDConnectProviderCompleteAuthenticatedAt(t *testing.T) {
	old := time.Now().Add(-time.Hour).Unix()

	testCases := []struct {
		name     string
		prompt   string
		config   func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2)
		claims   map[string]any
		expected time.Time
		err      error
	}{
		{name: "ShouldBeUnknownWithoutTheClaim", prompt: "login"},
		{name: "ShouldReturnTheTimeOfTheProvider", claims: map[string]any{"auth_time": old}, expected: time.Unix(old, 0)},
		{name: "ShouldReturnTheTimeOfTheProviderWithAnotherPrompt", prompt: "select_account", claims: map[string]any{"auth_time": old}, expected: time.Unix(old, 0)},
		{
			name:   "ShouldReturnTheTimeOfTheProviderWhenItMayIgnoreThePrompt",
			prompt: "login",
			config: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
				config.AllowIgnoredLoginPrompt = true
			},
			claims:   map[string]any{"auth_time": old},
			expected: time.Unix(old, 0),
		},
		{
			name: "ShouldReturnATimeInTheFutureWhenAllowed",
			config: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
				config.AllowInvalidAuthTime = true
			},
			claims:   map[string]any{"auth_time": old + 7200},
			expected: time.Unix(old+7200, 0),
		},
		{
			name: "ShouldBeUnknownWhenTheTimeIsNotANumberWhenAllowed",
			config: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
				config.AllowInvalidAuthTime = true
			},
			claims: map[string]any{"auth_time": "yesterday"},
		},
		{name: "ShouldRejectATimeInTheFuture", claims: map[string]any{"auth_time": old + 7200}, err: oauth2.ErrClaimInvalid},
		{name: "ShouldRejectATimeWhichIsNotANumber", claims: map[string]any{"auth_time": "yesterday"}, err: oauth2.ErrClaimInvalid},
		{name: "ShouldRejectAnOldTimeWhenAskedForANewOne", prompt: "login", claims: map[string]any{"auth_time": old}, err: oauth2.ErrAuthenticationTooOld},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			server.claims = tc.claims

			config := server.config()

			config.AuthorizationParameters = map[string]string{"prompt": tc.prompt}

			if tc.config != nil {
				tc.config(&config)
			}

			provider := newClaimsMappedProvider(newTestOpenIDConnectProvider(t, server.Server, config), map[string]string{"name": `"mapped"`})

			_, completion := server.authorize(t, provider)

			claims, err := provider.Complete(t.Context(), completion)

			if tc.err != nil {
				assert.Nil(t, claims)
				require.ErrorIs(t, err, tc.err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, "mapped", claims.Name)
			assert.True(t, tc.expected.Equal(claims.AuthenticatedAt))
		})
	}
}

func TestOpenIDConnectProviderShouldDisableTheNonce(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		expected error
	}{
		{"ShouldAcceptATokenWithoutANonce", nil, nil},
		{"ShouldRejectATokenWithANonce", "other", oauth2.ErrClaimInvalid},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			server.claims = map[string]any{"nonce": tc.have}

			config := server.config()

			config.DisableNonce = true

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			request, completion := server.authorize(t, provider)

			uri, err := url.Parse(request.URL)
			require.NoError(t, err)

			assert.False(t, uri.Query().Has("nonce"))
			assert.NotEmpty(t, uri.Query().Get("code_challenge"))

			_, err = provider.Complete(t.Context(), completion)
			require.ErrorIs(t, err, tc.expected)
		})
	}
}

func respond(status int, contentType, body string) http.HandlerFunc {
	return func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set(headerContentType, contentType)
		rw.WriteHeader(status)

		_, _ = rw.Write([]byte(body))
	}
}
