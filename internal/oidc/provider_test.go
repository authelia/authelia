// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc_test

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc"
)

func TestOpenIDConnectProvider_NewOpenIDConnectProvider_NotConfigured(t *testing.T) {
	provider, err := oidc.NewOpenIDConnectProvider(nil, nil, nil)

	assert.NoError(t, err)
	assert.Nil(t, provider)
}

func TestOpenIDConnectProvider_NewOpenIDConnectProvider_GoodConfiguration(t *testing.T) {
	provider, err := oidc.NewOpenIDConnectProvider(&schema.Configuration{
		IdentityProviders: schema.IdentityProviders{
			OIDC: &schema.IdentityProvidersOpenIDConnect{
				IssuerCertificateChain: schema.X509CertificateChain{},
				IssuerPrivateKey:       x509PrivateKeyRSA2048,
				HMACSecret:             badhmac,
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID:                  "a-client",
						Secret:              tOpenIDConnectPlainTextClientSecret,
						AuthorizationPolicy: onefactor,
						RedirectURIs: []string{
							"https://google.com",
						},
					},
					{
						ID:                  "b-client",
						Name:                "Normal Description",
						Secret:              tOpenIDConnectPlainTextClientSecret,
						AuthorizationPolicy: twofactor,
						RedirectURIs: []string{
							"https://google.com",
						},
						Scopes: []string{
							oidc.ScopeGroups,
						},
						GrantTypes: []string{
							oidc.GrantTypeRefreshToken,
						},
						ResponseTypes: []string{
							"token",
							"code",
						},
					},
				},
			},
		},
	}, nil, nil)

	assert.NoError(t, err)
	assert.NotNil(t, provider)
}

func TestNewOpenIDConnectProvider_SecurityProfiles(t *testing.T) {
	const prefix = "error occurred validating the security profiles: "

	testCases := []struct {
		Name  string
		Setup func(config *schema.Configuration)
		Err   string
	}{
		{
			Name:  "ShouldStartWithoutProfiles",
			Setup: nil,
		},
		{
			Name: "ShouldStartWithoutProfilesAndWithoutAutheliaURL",
			Setup: func(config *schema.Configuration) {
				config.Session.Cookies = nil
			},
		},
		{
			Name: "ShouldFailPublicFAPI1AdvancedClient",
			Setup: func(config *schema.Configuration) {
				config.IdentityProviders.OIDC.Clients[0].Public = true
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi1_advanced"
			},
			Err: prefix + "FAPI 1.0 Advanced Section 5.2.2: the client 'a-client' must be confidential, but it is public\nFAPI 1.0 Advanced Section 5.2.2: the client 'a-client' must use one of the token endpoint authentication methods 'tls_client_auth', 'self_signed_tls_client_auth', 'private_key_jwt', but it uses 'none'\nFAPI 1.0 Advanced Section 8.6: the client 'a-client' option 'id_token_signed_response_alg' must be one of 'PS256', 'ES256', but it is 'RS256'\nFAPI 1.0 Advanced Section 5.2.2: RFC 8705 must be supported for sender-constrained access tokens, but mTLS is not enabled",
		},
		{
			Name: "ShouldFailWithoutAutheliaURL",
			Setup: func(config *schema.Configuration) {
				config.Session.Cookies = nil
				config.IdentityProviders.OIDC.DPoP.Enabled = true
				config.IdentityProviders.OIDC.Clients[0].IDTokenSignedResponseAlg = oidc.SigningAlgRSAPSSUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].TokenEndpointAuthMethod = oidc.ClientAuthMethodPrivateKeyJWT
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi2"
			},
			Err: prefix + "the security profiles require the option 'session.cookies[].authelia_url' to be configured to determine the issuer",
		},
		{
			Name: "ShouldFailFAPI2ClientWithWrongAuthMethod",
			Setup: func(config *schema.Configuration) {
				config.IdentityProviders.OIDC.DPoP.Enabled = true
				config.IdentityProviders.OIDC.Clients[0].IDTokenSignedResponseAlg = oidc.SigningAlgRSAPSSUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi2"
			},
			Err: prefix + "FAPI 2.0 Security Profile Section 5.3.2.1: the client 'a-client' must use one of the token endpoint authentication methods 'private_key_jwt', 'tls_client_auth', 'self_signed_tls_client_auth', but it uses 'client_secret_basic'",
		},
		{
			Name: "ShouldFailFAPI2ClientWithRS256IDToken",
			Setup: func(config *schema.Configuration) {
				config.IdentityProviders.OIDC.DPoP.Enabled = true
				config.IdentityProviders.OIDC.Clients[0].TokenEndpointAuthMethod = oidc.ClientAuthMethodPrivateKeyJWT
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi2"
			},
			Err: prefix + "FAPI 2.0 Security Profile Section 5.4.1: the client 'a-client' option 'id_token_signed_response_alg' must be one of 'PS256', 'ES256', 'EdDSA', 'Ed25519', but it is 'RS256'",
		},
		{
			Name: "ShouldFailFAPI2ClientWithEachProhibitedAlgorithm",
			Setup: func(config *schema.Configuration) {
				config.IdentityProviders.OIDC.DPoP.Enabled = true
				config.IdentityProviders.OIDC.Clients[0].TokenEndpointAuthMethod = oidc.ClientAuthMethodPrivateKeyJWT
				config.IdentityProviders.OIDC.Clients[0].IDTokenSignedResponseAlg = oidc.SigningAlgRSAPSSUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].RequestObjectSigningAlg = oidc.SigningAlgRSAUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].ResponseModes = []string{"jwt"}
				config.IdentityProviders.OIDC.Clients[0].AuthorizationSignedResponseAlg = oidc.SigningAlgRSAUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].IntrospectionSignedResponseAlg = oidc.SigningAlgRSAUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].TokenEndpointAuthSigningAlg = oidc.SigningAlgRSAUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].UserinfoSignedResponseAlg = oidc.SigningAlgRSAUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].AccessTokenSignedResponseAlg = oidc.SigningAlgRSAUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].RevocationEndpointAuthSigningAlg = oidc.SigningAlgRSAUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].IntrospectionEndpointAuthSigningAlg = oidc.SigningAlgRSAUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi2"
			},
			Err: prefix + "FAPI 2.0 Security Profile Section 5.4.1: the client 'a-client' option 'request_object_signing_alg' must be one of 'PS256', 'ES256', 'EdDSA', 'Ed25519', but it is 'RS256'\nFAPI 2.0 Security Profile Section 5.4.1: the client 'a-client' option 'authorization_signed_response_alg' must be one of 'PS256', 'ES256', 'EdDSA', 'Ed25519', but it is 'RS256'\nFAPI 2.0 Security Profile Section 5.4.1: the client 'a-client' option 'introspection_signed_response_alg' must be one of 'PS256', 'ES256', 'EdDSA', 'Ed25519', but it is 'RS256'\nFAPI 2.0 Security Profile Section 5.4.1: the client 'a-client' option 'userinfo_signed_response_alg' must be one of 'PS256', 'ES256', 'EdDSA', 'Ed25519', but it is 'RS256'\nFAPI 2.0 Security Profile Section 5.4.1: the client 'a-client' option 'access_token_signed_response_alg' must be one of 'PS256', 'ES256', 'EdDSA', 'Ed25519', but it is 'RS256'\nFAPI 2.0 Security Profile Section 5.4.1: the client 'a-client' option 'token_endpoint_auth_signing_alg' must be one of 'PS256', 'ES256', 'EdDSA', 'Ed25519', but it is 'RS256'\nFAPI 2.0 Security Profile Section 5.4.1: the client 'a-client' option 'revocation_endpoint_auth_signing_alg' must be one of 'PS256', 'ES256', 'EdDSA', 'Ed25519', but it is 'RS256'\nFAPI 2.0 Security Profile Section 5.4.1: the client 'a-client' option 'introspection_endpoint_auth_signing_alg' must be one of 'PS256', 'ES256', 'EdDSA', 'Ed25519', but it is 'RS256'",
		},
		{
			Name: "ShouldFailFAPI2ClientWithWrongRevocationAndIntrospectionAuthMethods",
			Setup: func(config *schema.Configuration) {
				config.IdentityProviders.OIDC.DPoP.Enabled = true
				config.IdentityProviders.OIDC.Clients[0].TokenEndpointAuthMethod = oidc.ClientAuthMethodPrivateKeyJWT
				config.IdentityProviders.OIDC.Clients[0].IDTokenSignedResponseAlg = oidc.SigningAlgRSAPSSUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].RevocationEndpointAuthMethod = oidc.ClientAuthMethodClientSecretBasic
				config.IdentityProviders.OIDC.Clients[0].IntrospectionEndpointAuthMethod = oidc.ClientAuthMethodClientSecretBasic
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi2"
			},
			Err: prefix + "FAPI 2.0 Security Profile Section 5.3.2.1: the client 'a-client' must use one of the revocation endpoint authentication methods 'private_key_jwt', 'tls_client_auth', 'self_signed_tls_client_auth', but it uses 'client_secret_basic'\nFAPI 2.0 Security Profile Section 5.3.2.1: the client 'a-client' must use one of the introspection endpoint authentication methods 'private_key_jwt', 'tls_client_auth', 'self_signed_tls_client_auth', but it uses 'client_secret_basic'",
		},
		{
			Name: "ShouldStartFAPI2ClientWithUnsignedResponses",
			Setup: func(config *schema.Configuration) {
				config.IdentityProviders.OIDC.DPoP.Enabled = true
				config.IdentityProviders.OIDC.Clients[0].TokenEndpointAuthMethod = oidc.ClientAuthMethodPrivateKeyJWT
				config.IdentityProviders.OIDC.Clients[0].IDTokenSignedResponseAlg = oidc.SigningAlgRSAPSSUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].IntrospectionSignedResponseAlg = oidc.SigningAlgNone
				config.IdentityProviders.OIDC.Clients[0].UserinfoSignedResponseAlg = oidc.SigningAlgNone
				config.IdentityProviders.OIDC.Clients[0].AccessTokenSignedResponseAlg = oidc.SigningAlgNone
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi2"
			},
		},
		{
			Name: "ShouldFailFAPI2WithoutSenderConstraint",
			Setup: func(config *schema.Configuration) {
				config.IdentityProviders.OIDC.Clients[0].IDTokenSignedResponseAlg = oidc.SigningAlgRSAPSSUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].TokenEndpointAuthMethod = oidc.ClientAuthMethodPrivateKeyJWT
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi2"
			},
			Err: prefix + "FAPI 2.0 Security Profile Section 5.3.2.1: access tokens must be sender-constrained by DPoP or mTLS, but neither is enabled",
		},
		{
			Name: "ShouldFailFAPI2WithoutSenderConstraintOnceForEachIssuer",
			Setup: func(config *schema.Configuration) {
				config.Session.Cookies = append(config.Session.Cookies, schema.SessionCookie{AutheliaURL: &url.URL{Scheme: "https", Host: "auth.example.org"}})
				config.IdentityProviders.OIDC.Clients[0].IDTokenSignedResponseAlg = oidc.SigningAlgRSAPSSUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].TokenEndpointAuthMethod = oidc.ClientAuthMethodPrivateKeyJWT
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi2"
			},
			Err: prefix + "FAPI 2.0 Security Profile Section 5.3.2.1: access tokens must be sender-constrained by DPoP or mTLS, but neither is enabled",
		},
		{
			Name: "ShouldStartFAPI1BaselineClient",
			Setup: func(config *schema.Configuration) {
				config.IdentityProviders.OIDC.Clients[0].TokenEndpointAuthMethod = oidc.ClientAuthMethodPrivateKeyJWT
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi1_baseline"
			},
		},
		{
			Name: "ShouldFailFAPI1BaselineClientWithWrongAuthMethod",
			Setup: func(config *schema.Configuration) {
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi1_baseline"
			},
			Err: prefix + "FAPI 1.0 Baseline Section 5.2.2: the client 'a-client' must use one of the token endpoint authentication methods 'tls_client_auth', 'self_signed_tls_client_auth', 'client_secret_jwt', 'private_key_jwt', but it uses 'client_secret_basic'",
		},
		{
			Name: "ShouldStartFAPI2Client",
			Setup: func(config *schema.Configuration) {
				config.IdentityProviders.OIDC.DPoP.Enabled = true
				config.IdentityProviders.OIDC.Clients[0].IDTokenSignedResponseAlg = oidc.SigningAlgRSAPSSUsingSHA256
				config.IdentityProviders.OIDC.Clients[0].TokenEndpointAuthMethod = oidc.ClientAuthMethodPrivateKeyJWT
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi2"
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			config := &schema.Configuration{
				Session: schema.Session{
					Cookies: []schema.SessionCookie{
						{AutheliaURL: &url.URL{Scheme: "https", Host: "auth.example.com"}},
					},
				},
				IdentityProviders: schema.IdentityProviders{
					OIDC: &schema.IdentityProvidersOpenIDConnect{
						IssuerPrivateKey: x509PrivateKeyRSA2048,
						HMACSecret:       badhmac,
						Clients: []schema.IdentityProvidersOpenIDConnectClient{
							{
								ID:                  "a-client",
								Secret:              tOpenIDConnectPlainTextClientSecret,
								AuthorizationPolicy: onefactor,
								RedirectURIs:        []string{"https://example.com/callback"},
								ResponseTypes:       []string{"code"},
							},
						},
					},
				},
			}

			if tc.Setup != nil {
				tc.Setup(config)
			}

			provider, err := oidc.NewOpenIDConnectProvider(config, nil, nil)

			if tc.Err == "" {
				assert.NoError(t, err)
				assert.NotNil(t, provider)

				return
			}

			assert.EqualError(t, err, tc.Err)
			assert.Nil(t, provider)
		})
	}
}
