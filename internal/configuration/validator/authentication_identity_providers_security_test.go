// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestValidateAuthenticationBackendIdentityProvidersSecurity(t *testing.T) {
	const prefix = "authentication_backend: identity_providers: clients: client 'example': oauth2: "

	keyRSA, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	keySmall, err := rsa.GenerateKey(rand.Reader, 1024) //nolint:gosec
	require.NoError(t, err)

	keyP256, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	keyP384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}

	raw, err := x509.CreateCertificate(rand.Reader, template, template, keyP256.Public(), keyP256)
	require.NoError(t, err)

	certificate, err := x509.ParseCertificate(raw)
	require.NoError(t, err)

	type config = schema.AuthenticationBackendIdentityProvidersClientOAuth2

	type signingKey = schema.AuthenticationBackendIdentityProvidersClientOAuth2SigningKey

	type dpopKey = schema.AuthenticationBackendIdentityProvidersClientOAuth2DPoPKey

	chain := schema.NewX509CertificateChainFromCerts([]*x509.Certificate{certificate})
	tls := schema.AuthenticationBackendIdentityProvidersClientOAuth2TLS{CertificateChain: chain, PrivateKey: keyP256}

	assertion := func(c *config) {
		c.ClientSecret, c.TokenEndpointAuthMethod, c.TokenEndpointAuthSigningKey = "", "private_key_jwt", signingKey{Key: keyRSA}
	}

	testCases := []struct {
		name     string
		have     func(c *config)
		expected func(t *testing.T, c *config)
		errors   []string
	}{
		{name: "ShouldNotRequireAny", have: func(c *config) { c.SecurityProfile = "none" }},
		{
			name: "ShouldDefaultTheSecretAlgorithm",
			have: func(c *config) {
				c.TokenEndpointAuthMethod, c.ClientSecret = "client_secret_jwt", strings.Repeat("a", 32)
			},
			expected: func(t *testing.T, c *config) { assert.Equal(t, "HS256", c.TokenEndpointAuthSigningAlg) },
		},
		{
			name: "ShouldRejectAShortSecret",
			have: func(c *config) {
				c.TokenEndpointAuthMethod, c.TokenEndpointAuthSigningAlg, c.ClientSecret = "client_secret_jwt", "HS512", strings.Repeat("a", 63)
			},
			errors: []string{"option 'client_secret' must have at least 64 bytes when the 'token_endpoint_auth_signing_alg' is 'HS512' but it has 63"},
		},
		{
			name:   "ShouldRequireTheSecret",
			have:   func(c *config) { c.TokenEndpointAuthMethod, c.ClientSecret = "client_secret_jwt", "" },
			errors: []string{"option 'client_secret' is required when the 'token_endpoint_auth_method' is 'client_secret_jwt' but it's not configured"},
		},
		{
			name: "ShouldRejectAnotherSecretAlgorithm",
			have: func(c *config) {
				c.TokenEndpointAuthMethod, c.TokenEndpointAuthSigningAlg = "client_secret_jwt", "RS256"
			},
			errors: []string{"option 'token_endpoint_auth_signing_alg' must be one of 'HS256', 'HS384', or 'HS512' but it's configured as 'RS256'"},
		},
		{
			name:   "ShouldRejectTheSecretAlgorithmOfAnotherMethod",
			have:   func(c *config) { c.TokenEndpointAuthSigningAlg = "HS256" },
			errors: []string{"option 'token_endpoint_auth_signing_alg' can only be configured when the 'token_endpoint_auth_method' is 'client_secret_jwt' but it's configured as 'client_secret_basic'"},
		},
		{
			name: "ShouldAllowACertificate",
			have: func(c *config) { c.ClientSecret, c.TokenEndpointAuthMethod, c.TLS = "", "tls_client_auth", tls },
		},
		{name: "ShouldAllowACertificateWithAnotherMethod", have: func(c *config) { c.TLS = tls }},
		{
			name:   "ShouldRequireTheCertificate",
			have:   func(c *config) { c.TokenEndpointAuthMethod = "self_signed_tls_client_auth" },
			errors: []string{"option 'tls' is required when the 'token_endpoint_auth_method' is 'self_signed_tls_client_auth' but it's not configured"},
		},
		{
			name:   "ShouldRequireTheCertificateChain",
			have:   func(c *config) { c.TLS.PrivateKey = keyP256 },
			errors: []string{"tls: option 'certificate_chain' is required when option 'private_key' is configured but it's not configured"},
		},
		{
			name:   "ShouldRequireTheCertificateKey",
			have:   func(c *config) { c.TLS.CertificateChain = chain },
			errors: []string{"tls: option 'private_key' is required when option 'certificate_chain' is configured but it's not configured"},
		},
		{
			name:   "ShouldRejectTheKeyOfAnotherCertificate",
			have:   func(c *config) { c.TLS.CertificateChain, c.TLS.PrivateKey = chain, keyRSA },
			errors: []string{"tls: option 'certificate_chain' does not contain the public key of the option 'private_key'"},
		},
		{
			name: "ShouldDefaultTheKeyAlgorithms",
			have: func(c *config) { c.RequestObjectSigningKey.Key, c.DPoPSigningKey.Key = keyRSA, keyP384 },
			expected: func(t *testing.T, c *config) {
				assert.Equal(t, "RS256", c.RequestObjectSigningKey.Algorithm)
				assert.NotEmpty(t, c.RequestObjectSigningKey.KeyID)
				assert.Equal(t, "ES384", c.DPoPSigningKey.Algorithm)
			},
		},
		{
			name: "ShouldRejectKeysWhichCanNotBeUsed",
			have: func(c *config) {
				c.RequestObjectSigningKey, c.DPoPSigningKey = signingKey{Key: keySmall}, dpopKey{Algorithm: "ES256", Key: keyRSA}
			},
			errors: []string{
				"request_object_signing_key: option 'key' must be an RSA key with at least 2048 bits but it has 1024",
				"dpop_signing_key: option 'key' is invalid: the 'ES256' algorithm requires an ECDSA P-256 key but the key is a RSA key",
			},
		},
		{
			name:     "ShouldSelectTheResponseAlgorithmFromDiscovery",
			have:     func(c *config) { c.ResponseMode = "form_post.jwt" },
			expected: func(t *testing.T, c *config) { assert.Empty(t, c.AuthorizationSignedResponseAlg) },
		},
		{
			name: "ShouldDefaultTheResponseAlgorithmWithoutDiscovery",
			have: func(c *config) {
				c.ResponseMode, c.Discovery.Disable, c.AllowUndeclaredPKCE = "jwt", true, true
				c.Endpoints.Authorization, c.Endpoints.Token, c.Endpoints.JSONWebKeys = "https://op.example.com/a", "https://op.example.com/t", "https://op.example.com/j"
			},
			expected: func(t *testing.T, c *config) { assert.Equal(t, "RS256", c.AuthorizationSignedResponseAlg) },
		},
		{
			name:   "ShouldRejectAnotherResponseAlgorithm",
			have:   func(c *config) { c.ResponseMode, c.AuthorizationSignedResponseAlg = "query.jwt", "none" },
			errors: []string{"option 'authorization_signed_response_alg' must be one of 'ES256', 'ES384', 'ES512', 'PS256', 'PS384', 'PS512', 'RS256', 'RS384', or 'RS512' but it's configured as 'none'"},
		},
		{
			name:   "ShouldRejectTheResponseAlgorithmOfAnUnsignedMode",
			have:   func(c *config) { c.AuthorizationSignedResponseAlg = "RS256" },
			errors: []string{"option 'authorization_signed_response_alg' can only be configured when the 'response_mode' is one of 'jwt', 'query.jwt', or 'form_post.jwt' but it's configured as 'query'"},
		},
		{
			name:   "ShouldRejectAnotherProfile",
			have:   func(c *config) { c.SecurityProfile = "fapi3" },
			errors: []string{"option 'security_profile' must be one of 'none', 'fapi1_baseline', 'fapi1_advanced', or 'fapi2' but it's configured as 'fapi3'"},
		},
		{
			name: "ShouldAllowFAPI1Baseline",
			have: func(c *config) { assertion(c); c.SecurityProfile = "fapi1_baseline" },
			expected: func(t *testing.T, c *config) {
				assert.Equal(t, "query", c.ResponseMode)
				assert.Equal(t, "RS256", c.TokenEndpointAuthSigningKey.Algorithm)
			},
		},
		{
			name: "ShouldRejectWhatFAPI1BaselineDoesNotPermit",
			have: func(c *config) {
				c.SecurityProfile, c.ResponseType, c.SharedRedirectURI, c.Endpoints.UserInfo = "fapi1_baseline", "code token", true, "https://op.example.com/u"
			},
			errors: []string{
				"option 'response_type' must be one of 'code' or 'code id_token' when the 'security_profile' is 'fapi1_baseline' but it's configured as 'code token'",
				"option 'shared_redirect_uri' must not be configured when the 'security_profile' is 'fapi1_baseline'",
				"option 'token_endpoint_auth_method' must be one of 'client_secret_jwt', 'private_key_jwt', 'tls_client_auth', 'self_signed_tls_client_auth', or 'none' when the 'security_profile' is 'fapi1_baseline' but it's configured as 'client_secret_basic'",
				"option 'endpoints' must not be configured when the 'security_profile' is 'fapi1_baseline'",
			},
		},
		{
			name: "ShouldAllowFAPI1Advanced",
			have: func(c *config) {
				assertion(c)
				c.SecurityProfile, c.TLS, c.RequestObjectSigningKey.Key = "fapi1_advanced", tls, keyRSA
			},
			expected: func(t *testing.T, c *config) {
				assert.Equal(t, "jwt", c.ResponseMode)
				assert.False(t, c.RequirePushedAuthorizationRequests)
				assert.Equal(t, "PS256", c.TokenEndpointAuthSigningKey.Algorithm)
				assert.Equal(t, "PS256", c.RequestObjectSigningKey.Algorithm)
			},
		},
		{
			name: "ShouldAllowFAPI1AdvancedWithTheHybridFlow",
			have: func(c *config) {
				assertion(c)
				c.SecurityProfile, c.ResponseType, c.TLS, c.RequestObjectSigningKey.Key = "fapi1_advanced", "code id_token", tls, keyP256
			},
			expected: func(t *testing.T, c *config) { assert.Equal(t, "form_post", c.ResponseMode) },
		},
		{
			name: "ShouldRejectWhatFAPI1AdvancedDoesNotPermit",
			have: func(c *config) {
				c.SecurityProfile, c.ResponseMode, c.DisableNonce, c.IDTokenSignedResponseAlg = "fapi1_advanced", "query", true, "RS256"
			},
			errors: []string{
				"option 'disable_nonce' must not be configured when the 'security_profile' is 'fapi1_advanced'",
				"option 'response_mode' must be 'jwt' when the 'security_profile' is 'fapi1_advanced' but it's configured as 'query'",
				"option 'request_object_signing_key' is required when the 'security_profile' is 'fapi1_advanced' but it's not configured",
				"option 'tls' is required when the 'security_profile' is 'fapi1_advanced' but it's not configured",
				"option 'id_token_signed_response_alg' must be one of 'ES256' or 'PS256' when the 'security_profile' is 'fapi1_advanced' but it's configured as 'RS256'",
				"option 'token_endpoint_auth_method' must be one of 'private_key_jwt', 'tls_client_auth', or 'self_signed_tls_client_auth' when the 'security_profile' is 'fapi1_advanced' but it's configured as 'client_secret_basic'",
			},
		},
		{
			name: "ShouldAllowFAPI2",
			have: func(c *config) {
				assertion(c)
				c.SecurityProfile, c.DPoPSigningKey.Key = "fapi2", keyRSA
			},
			expected: func(t *testing.T, c *config) {
				assert.Equal(t, "query", c.ResponseMode)
				assert.True(t, c.RequirePushedAuthorizationRequests)
				assert.Equal(t, "PS256", c.DPoPSigningKey.Algorithm)
			},
		},
		{
			name: "ShouldAllowFAPI2WithACertificateAndASignedResponse",
			have: func(c *config) {
				c.SecurityProfile, c.ClientSecret, c.TokenEndpointAuthMethod, c.TLS, c.ResponseMode, c.AllowMissingIssuerParameter = "fapi2", "", "tls_client_auth", tls, "jwt", true
			},
		},
		{
			name: "ShouldRejectWhatFAPI2DoesNotPermit",
			have: func(c *config) {
				c.SecurityProfile, c.ResponseType, c.AllowMissingIssuerParameter, c.JSONWebKeys = "fapi2", "code id_token", true, []schema.JWK{{}}
			},
			errors: []string{
				"option 'response_type' must be 'code' when the 'security_profile' is 'fapi2' but it's configured as 'code id_token'",
				"option 'dpop_signing_key' or 'tls' is required when the 'security_profile' is 'fapi2' but neither is configured",
				"option 'allow_missing_issuer_parameter' must not be enabled when the 'security_profile' is 'fapi2' unless the 'response_mode' is one of 'jwt', 'query.jwt', or 'form_post.jwt'",
				"option 'token_endpoint_auth_method' must be one of 'private_key_jwt', 'tls_client_auth', or 'self_signed_tls_client_auth' when the 'security_profile' is 'fapi2' but it's configured as 'client_secret_basic'",
				"option 'jwks' must not be configured when the 'security_profile' is 'fapi2'",
			},
		},
		{
			name: "ShouldOnlySupportOpenIDConnect",
			have: func(c *config) {
				c.Type, c.Issuer, c.SecurityProfile, c.TLS = "github", "", "fapi2", tls
				c.RequestObjectSigningKey.Key, c.DPoPSigningKey.Key, c.TokenEndpointAuthSigningAlg, c.AuthorizationSignedResponseAlg = keyRSA, keyRSA, "HS256", "RS256"
			},
			errors: []string{
				"option 'token_endpoint_auth_signing_alg' is not supported by the 'github' provider type but it's configured",
				"option 'request_object_signing_key' is not supported by the 'github' provider type but it's configured",
				"option 'dpop_signing_key' is not supported by the 'github' provider type but it's configured",
				"option 'tls' is not supported by the 'github' provider type but it's configured",
				"option 'security_profile' is not supported by the 'github' provider type but it's configured",
				"option 'authorization_signed_response_alg' is not supported by the 'github' provider type but it's configured",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := &config{Name: "Example", Issuer: "https://op.example.com", ClientID: "abc", ClientSecret: "secret"}

			tc.have(client)

			val := schema.NewStructValidator()

			ValidateAuthenticationBackendIdentityProviders(&schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{"example": {OAuth2: client}}}, val)

			expected := make([]string, len(tc.errors))

			for i, message := range tc.errors {
				expected[i] = prefix + message
			}

			assertTestIdentityProvidersErrors(t, expected, val)

			if tc.expected != nil {
				tc.expected(t, client)
			}
		})
	}
}
