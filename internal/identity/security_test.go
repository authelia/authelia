// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"authelia.com/client/oauth2"
	"authelia.com/provider/jose"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestOpenIDConnectProviderCompleteShouldAuthenticateTheClientWithASecretAssertion(t *testing.T) {
	for alg, length := range map[string]int{"HS256": 32, "HS384": 48, "HS512": 64} {
		t.Run(alg, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)
			config := server.config()

			config.ClientSecret = strings.Repeat("a", length)
			config.TokenEndpointAuthMethod = "client_secret_jwt"
			config.TokenEndpointAuthSigningAlg = alg

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			_, completion := server.authorize(t, provider)

			_, err := provider.Complete(t.Context(), completion)
			require.NoError(t, err)

			form := server.form("/token")

			assert.Empty(t, server.header("/token").Get("Authorization"))
			assert.Empty(t, form.Get("client_secret"))

			_, err = jwt.Parse(form.Get("client_assertion"), func(_ *jwt.Token) (any, error) {
				return []byte(config.ClientSecret), nil
			}, jwt.WithValidMethods([]string{alg}), jwt.WithIssuer("client"), jwt.WithSubject("client"), jwt.WithAudience(server.URL), jwt.WithExpirationRequired())
			assert.NoError(t, err)
		})
	}
}

func TestOpenIDConnectProviderShouldPresentTheCertificate(t *testing.T) {
	testCases := []struct {
		name    string
		method  string
		aliases bool
	}{
		{"ShouldAuthenticateWithACertificate", "tls_client_auth", false},
		{"ShouldAuthenticateWithASelfSignedCertificate", "self_signed_tls_client_auth", false},
		{"ShouldUseTheMutualTLSEndpoints", "tls_client_auth", true},
		{"ShouldBindTokensWithAnotherMethod", "client_secret_basic", true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			path := "/token"
			server.metadata = map[string]any{"token_endpoint_auth_methods_supported": []string{tc.method}}

			if tc.aliases {
				path = "/mtls/token"
				server.metadata["mtls_endpoint_aliases"] = map[string]any{"token_endpoint": server.URL + path}
			}

			config := server.config()

			config.TokenEndpointAuthMethod = tc.method
			config.TLS = newTestClientCertificate(t)

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			_, completion := server.authorize(t, provider)

			_, err := provider.Complete(t.Context(), completion)

			if tc.aliases {
				require.Error(t, err)
				assert.Zero(t, server.count("/token"))
			} else {
				require.NoError(t, err)
				assert.Equal(t, "client", server.form(path).Get("client_id"))
				assert.Empty(t, server.form(path).Get("client_secret"))
			}

			require.Len(t, server.peer(path), 1)
			assert.True(t, config.TLS.CertificateChain.Leaf().Equal(server.peer(path)[0]))
			assert.Empty(t, server.peer("/.well-known/openid-configuration"), "only the requests with credentials have the certificate")
			assert.Empty(t, server.peer("/jwks.json"))
		})
	}
}

func TestOpenIDConnectProviderShouldBindTheAccessTokenToTheKey(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	thumbprint, err := (&jose.JSONWebKey{Key: key.Public()}).Thumbprint(crypto.SHA256)
	require.NoError(t, err)

	server := newTestOpenIDConnectServer(t)

	server.tokenType = "DPoP"
	server.metadata = map[string]any{"userinfo_endpoint": server.URL + "/userinfo"}
	server.userinfo = respond(http.StatusOK, mimeApplicationJSON, `{"sub":"abc123","name":"John"}`)

	config := server.config()

	config.DPoPSigningKey = schema.AuthenticationBackendIdentityProvidersClientOAuth2DPoPKey{Algorithm: "ES256", Key: key}

	provider := newTestOpenIDConnectProvider(t, server.Server, config)

	request, completion := server.authorize(t, provider)

	uri, err := url.Parse(request.URL)
	require.NoError(t, err)

	assert.Equal(t, base64.RawURLEncoding.EncodeToString(thumbprint), uri.Query().Get("dpop_jkt"))

	claims, err := provider.Complete(t.Context(), completion)
	require.NoError(t, err)

	assert.Equal(t, "John", claims.Name)

	hash := sha256.Sum256([]byte("at"))

	for path, expected := range map[string]jwt.MapClaims{
		"/token":    {"htm": "POST", "htu": server.URL + "/token"},
		"/userinfo": {"htm": "GET", "htu": server.URL + "/userinfo", "ath": base64.RawURLEncoding.EncodeToString(hash[:])},
	} {
		proof := jwt.MapClaims{}

		token, err := jwt.ParseWithClaims(server.header(path).Get("DPoP"), proof, func(_ *jwt.Token) (any, error) {
			return key.Public(), nil
		}, jwt.WithValidMethods([]string{"ES256"}))
		require.NoError(t, err)

		assert.Equal(t, "dpop+jwt", token.Header["typ"])

		for name, value := range expected {
			assert.Equal(t, value, proof[name], "%s of %s", name, path)
		}
	}

	assert.Equal(t, "DPoP at", server.header("/userinfo").Get("Authorization"))

	server.tokenType = "Bearer"

	_, completion = server.authorize(t, provider)

	_, err = provider.Complete(t.Context(), completion)
	assert.ErrorIs(t, err, oauth2.ErrResponseInvalid, "a token which isn't bound to the key is refused")
}

func TestOpenIDConnectProviderShouldSignTheAuthorizationRequest(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	for _, pushed := range []bool{false, true} {
		server := newTestOpenIDConnectServer(t)

		server.metadata = map[string]any{"pushed_authorization_request_endpoint": server.URL + "/par", "claims_parameter_supported": true}

		config := server.config()

		config.RequirePushedAuthorizationRequests = pushed
		config.RequestObjectSigningKey = schema.AuthenticationBackendIdentityProvidersClientOAuth2SigningKey{KeyID: "abc", Algorithm: "PS256", Key: key}

		provider := newTestOpenIDConnectProvider(t, server.Server, config)

		request, _ := server.authorize(t, provider)

		uri, err := url.Parse(request.URL)
		require.NoError(t, err)

		parameters := uri.Query()

		if pushed {
			parameters = server.form("/par")
		}

		assert.False(t, parameters.Has("state"))

		claims := jwt.MapClaims{}

		token, err := jwt.ParseWithClaims(parameters.Get("request"), claims, func(_ *jwt.Token) (any, error) {
			return key.Public(), nil
		}, jwt.WithValidMethods([]string{"PS256"}), jwt.WithIssuer("client"), jwt.WithAudience(server.URL), jwt.WithExpirationRequired())
		require.NoError(t, err)

		assert.Equal(t, "abc", token.Header["kid"])
		assert.Equal(t, testRequestState(t, request).State, claims["state"])
		assert.Equal(t, testRedirectURI, claims["redirect_uri"])
		assert.IsType(t, map[string]any{}, claims["claims"])
	}
}

func TestOpenIDConnectProviderSignedAuthorizationResponse(t *testing.T) {
	another, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	testCases := []struct {
		name     string
		mode     string
		delivery string
		alg      string
		key      *rsa.PrivateKey
		claims   map[string]any
		plain    bool
		expected error
	}{
		{name: "ShouldAcceptJWT", mode: "jwt", delivery: ResponseModeQuery},
		{name: "ShouldAcceptQueryJWT", mode: "query.jwt", delivery: ResponseModeQuery},
		{name: "ShouldAcceptFormPostJWT", mode: "form_post.jwt", delivery: ResponseModeFormPost},
		{name: "ShouldRefuseAnotherKey", mode: "jwt", delivery: ResponseModeQuery, key: another, expected: oauth2.ErrSignatureInvalid},
		{name: "ShouldRefuseAnotherAlgorithm", mode: "jwt", delivery: ResponseModeQuery, alg: "ES256", expected: oauth2.ErrSignatureInvalid},
		{name: "ShouldRefuseAnotherIssuer", mode: "jwt", delivery: ResponseModeQuery, claims: map[string]any{"iss": "https://another.example.com"}, expected: oauth2.ErrIssuerMismatch},
		{name: "ShouldRefuseAnotherAudience", mode: "jwt", delivery: ResponseModeQuery, claims: map[string]any{"aud": "another"}, expected: oauth2.ErrClaimInvalid},
		{name: "ShouldRefuseExpired", mode: "jwt", delivery: ResponseModeQuery, claims: map[string]any{"exp": 1}, expected: oauth2.ErrClaimInvalid},
		{name: "ShouldRefuseAnotherState", mode: "jwt", delivery: ResponseModeQuery, claims: map[string]any{"state": "another"}, expected: oauth2.ErrStateMismatch},
		{name: "ShouldRefuseUnsigned", mode: "jwt", delivery: ResponseModeQuery, plain: true, expected: oauth2.ErrResponseInvalid},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)
			config := server.config()

			config.ResponseMode = tc.mode
			config.AuthorizationSignedResponseAlg = tc.alg

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			assert.Equal(t, tc.delivery, provider.ResponseMode())

			request, completion := server.authorize(t, provider)

			uri, err := url.Parse(request.URL)
			require.NoError(t, err)

			assert.Equal(t, tc.mode, uri.Query().Get("response_mode"))

			if !tc.plain {
				key := tc.key

				if key == nil {
					key = server.key
				}

				completion.Parameters = newTestSignedResponse(t, jwt.SigningMethodRS256, key, server.URL, completion.Parameters, tc.claims)
			}

			assert.Equal(t, !tc.plain && tc.claims["state"] == nil, provider.IsResponseTo(completion.Handle, completion.Parameters))

			claims, err := provider.Complete(t.Context(), completion)

			if tc.expected != nil {
				assert.Nil(t, claims)
				assert.ErrorIs(t, err, tc.expected)
				assert.Zero(t, server.count("/token"), "the code must not be sent")

				return
			}

			require.NoError(t, err)
			assert.Equal(t, "abc123", claims.Subject)
		})
	}
}

func TestAuthorizationResponseIssuer(t *testing.T) {
	encode := func(payload string) string {
		return "e30." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".c2ln"
	}

	testCases := []struct {
		name     string
		have     url.Values
		expected string
	}{
		{"ShouldHandleNone", url.Values{}, ""},
		{"ShouldReturnTheParameter", url.Values{"iss": {"https://a.example.com"}}, "https://a.example.com"},
		{"ShouldReturnTheClaim", url.Values{"response": {encode(`{"iss":"https://b.example.com","state":"a","code":"b"}`)}}, "https://b.example.com"},
		{"ShouldPreferTheClaim", url.Values{"iss": {"https://a.example.com"}, "response": {encode(`{"iss":"https://b.example.com"}`)}}, "https://b.example.com"},
		{"ShouldRefuseSeveral", url.Values{"response": {encode(`{"iss":"https://b.example.com"}`), "another"}}, ""},
		{"ShouldRefuseDuplicateClaims", url.Values{"response": {encode(`{"iss":"https://b.example.com","iss":"https://c.example.com"}`)}}, ""},
		{"ShouldRefuseAnotherType", url.Values{"response": {encode(`{"iss":1}`)}}, ""},
		{"ShouldRefuseParts", url.Values{"response": {"a.b"}}, ""},
		{"ShouldRefuseEncoding", url.Values{"response": {"a.!.c"}}, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, AuthorizationResponseIssuer(tc.have))
		})
	}
}

func TestOpenIDConnectProviderSecurityProfile(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	signing := schema.AuthenticationBackendIdentityProvidersClientOAuth2SigningKey{KeyID: "abc", Algorithm: "ES256", Key: key}

	testCases := []struct {
		name  string
		setup func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2)
		rs256 bool
	}{
		{name: "ShouldCompleteFAPI1Baseline", setup: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
			config.SecurityProfile = "fapi1_baseline"
		}, rs256: true},
		{name: "ShouldCompleteFAPI1Advanced", setup: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
			config.SecurityProfile = "fapi1_advanced"
			config.ResponseMode = "jwt"
			config.RequestObjectSigningKey = signing
			config.TLS = newTestClientCertificate(t)
		}},
		{name: "ShouldCompleteFAPI2", setup: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
			config.SecurityProfile = "fapi2"
			config.RequirePushedAuthorizationRequests = true
			config.DPoPSigningKey = schema.AuthenticationBackendIdentityProvidersClientOAuth2DPoPKey{Algorithm: "ES256", Key: key}
		}},
		{name: "ShouldCompleteFAPI2MessageSigning", setup: func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
			config.SecurityProfile = "fapi2"
			config.ResponseMode = "jwt"
			config.RequirePushedAuthorizationRequests = true
			config.RequestObjectSigningKey = signing
			config.TLS = newTestClientCertificate(t)
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			server.metadata = map[string]any{
				"pushed_authorization_request_endpoint": server.URL + "/par",
				"id_token_signing_alg_values_supported": []string{"RS256", "PS256"},

				"authorization_signing_alg_values_supported": []string{"RS256", "PS256"},
			}

			config := server.config()

			config.ClientSecret = ""
			config.TokenEndpointAuthMethod = "private_key_jwt"
			config.TokenEndpointAuthSigningKey = signing

			tc.setup(&config)

			if config.DPoPSigningKey.Key != nil {
				server.tokenType = "DPoP"
			}

			complete := func(method *jwt.SigningMethodRSAPSS, alg string) error {
				server.jwk.Algorithm = alg
				server.sign = func(claims jwt.MapClaims) string {
					if method == nil {
						return signTestToken(t, jwt.SigningMethodRS256, server.key, "kid1", claims)
					}

					return signTestToken(t, method, server.key, "kid1", claims)
				}

				provider := newTestOpenIDConnectProvider(t, server.Server, config)

				_, completion := server.authorize(t, provider)

				if config.ResponseMode == "jwt" {
					completion.Parameters = newTestSignedResponse(t, jwt.SigningMethodPS256, server.key, server.URL, completion.Parameters, nil)
				}

				_, err := provider.Complete(t.Context(), completion)

				return err
			}

			accepted, refused := complete(jwt.SigningMethodPS256, "PS256"), complete(nil, "RS256")

			if tc.rs256 {
				accepted, refused = refused, accepted
			}

			assert.NoError(t, accepted)
			assert.Error(t, refused)

			broken := config
			broken.TokenEndpointAuthMethod, broken.ClientSecret = "client_secret_basic", "secret"

			_, err := newOpenIDConnectProvider("example", &broken, providerOptions{caCertPool: newTestCertPool(server.Server)})
			assert.ErrorIs(t, err, oauth2.ErrConfigInvalid)
		})
	}
}

func TestOpenIDConnectProviderSecurityProfileShouldRestrictTheCipherSuites(t *testing.T) {
	for suite, expected := range map[uint16]bool{
		tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256:       true,
		tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256: false,
	} {
		t.Run(tls.CipherSuiteName(suite), func(t *testing.T) {
			server := newTestOpenIDConnectServer(t)

			server.TLS.MaxVersion = tls.VersionTLS12 //nolint:gosec
			server.TLS.CipherSuites = []uint16{suite}
			server.metadata = map[string]any{"pushed_authorization_request_endpoint": server.URL + "/par", "id_token_signing_alg_values_supported": []string{"PS256"}}

			config := server.config()

			config.SecurityProfile = "fapi2"
			config.RequirePushedAuthorizationRequests = true
			config.TokenEndpointAuthMethod = "self_signed_tls_client_auth"
			config.TLS = newTestClientCertificate(t)

			provider := newTestOpenIDConnectProvider(t, server.Server, config)

			_, err := provider.AuthorizationRequest(t.Context(), AuthorizationRequestOptions{RedirectURI: testRedirectURI})

			assert.Equal(t, expected, err == nil, "%v", err)
		})
	}
}

func TestOpenIDConnectProviderShouldRejectSecurityWhichCanNotBeUsed(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)

	for name, setup := range map[string]func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2){
		"client_secret_jwt": func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
			config.TokenEndpointAuthMethod, config.TokenEndpointAuthSigningAlg = "client_secret_jwt", "HS256"
		},
		"request_object_signing_key": func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
			config.RequestObjectSigningKey = schema.AuthenticationBackendIdentityProvidersClientOAuth2SigningKey{Algorithm: "ES256", Key: key}
		},
		"dpop_signing_key": func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
			config.DPoPSigningKey = schema.AuthenticationBackendIdentityProvidersClientOAuth2DPoPKey{Algorithm: "ES256", Key: key}
		},
		"tls": func(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) {
			config.TLS = newTestClientCertificate(t)
			config.TLS.PrivateKey = nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			config := newTestOpenIDConnectServer(t).config()

			setup(&config)

			provider, err := newOpenIDConnectProvider("example", &config, providerOptions{})

			require.ErrorIs(t, err, oauth2.ErrConfigInvalid)
			assert.ErrorContains(t, err, "error configuring provider 'example'")
			assert.Nil(t, provider)
		})
	}
}

func newTestSignedResponse(t *testing.T, method jwt.SigningMethod, key any, issuer string, parameters url.Values, changes map[string]any) url.Values {
	t.Helper()

	claims := map[string]any{"iss": issuer, "aud": "client", "exp": time.Now().Add(time.Minute).Unix()}

	for name := range parameters {
		claims[name] = parameters.Get(name)
	}

	return url.Values{"response": {signTestToken(t, method, key, "kid1", jwt.MapClaims(merge(claims, changes)))}}
}

func newTestClientCertificate(t *testing.T) schema.AuthenticationBackendIdentityProvidersClientOAuth2TLS {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}

	raw, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	require.NoError(t, err)

	certificate, err := x509.ParseCertificate(raw)
	require.NoError(t, err)

	return schema.AuthenticationBackendIdentityProvidersClientOAuth2TLS{
		CertificateChain: schema.NewX509CertificateChainFromCerts([]*x509.Certificate{certificate}), PrivateKey: key,
	}
}
