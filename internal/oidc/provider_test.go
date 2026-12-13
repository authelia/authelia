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
			Name: "ShouldFailPublicFAPI1AdvancedClient",
			Setup: func(config *schema.Configuration) {
				config.IdentityProviders.OIDC.Clients[0].Public = true
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi1_advanced"
			},
			Err: "error occurred validating the security profiles: FAPI 1.0 Advanced Section 5.2.2: the client 'a-client' must be confidential, but it is public\nFAPI 1.0 Advanced: FAPI 1.0 Advanced Section 5.2.2: RFC 8705 must be supported for sender-constrained access tokens, but mTLS is not enabled",
		},
		{
			Name: "ShouldFailFAPI2WithoutSenderConstraint",
			Setup: func(config *schema.Configuration) {
				config.IdentityProviders.OIDC.Clients[0].TokenEndpointAuthMethod = oidc.ClientAuthMethodPrivateKeyJWT
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi2"
			},
			Err: "error occurred validating the security profiles: FAPI 2.0 Security Profile Section 5.3.2.1: access tokens must be sender-constrained by DPoP or mTLS, but neither is enabled",
		},
		{
			Name: "ShouldFailFAPI2WithoutSenderConstraintForEachIssuer",
			Setup: func(config *schema.Configuration) {
				config.Session.Cookies = append(config.Session.Cookies, schema.SessionCookie{AutheliaURL: &url.URL{Scheme: "https", Host: "auth.example.org"}})
				config.IdentityProviders.OIDC.Clients[0].TokenEndpointAuthMethod = oidc.ClientAuthMethodPrivateKeyJWT
				config.IdentityProviders.OIDC.Clients[0].SecurityProfile = "fapi2"
			},
			Err: "error occurred validating the security profiles: issuer 'https://auth.example.com': FAPI 2.0 Security Profile Section 5.3.2.1: access tokens must be sender-constrained by DPoP or mTLS, but neither is enabled\nissuer 'https://auth.example.org': FAPI 2.0 Security Profile Section 5.3.2.1: access tokens must be sender-constrained by DPoP or mTLS, but neither is enabled",
		},
		{
			Name: "ShouldStartFAPI2Client",
			Setup: func(config *schema.Configuration) {
				config.IdentityProviders.OIDC.DPoP.Enabled = true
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
