// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc_test

import (
	"context"
	"net/url"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc"
)

func TestConfigGetEndpointURLsMutualTLSAliases(t *testing.T) {
	aliases := []schema.IdentityProvidersOpenIDConnectMTLSEndpointAlias{
		{
			Issuer: &url.URL{Scheme: "https", Host: "login.example.com"},
			URL:    &url.URL{Scheme: "https", Host: "mtls.example.com"},
		},
		{
			Issuer: &url.URL{Scheme: "https", Host: "auth.example2.com", Path: "/auth"},
			URL:    &url.URL{Scheme: "https", Host: "MTLS.example2.com"},
		},
		{
			Issuer: &url.URL{Scheme: "https", Host: "Upper.example.com", Path: "/"},
			URL:    &url.URL{Scheme: "https", Host: "mtls.upper.example.com"},
		},
		{
			Issuer: &url.URL{Scheme: "https", Host: "path.example.com", Path: "/Auth"},
			URL:    &url.URL{Scheme: "https", Host: "mtls.path.example.com"},
		},
	}

	testCases := []struct {
		name     string
		enabled  bool
		issuer   string
		expected oauthelia2.RFC8705MutualTLSEndpointAliases
	}{
		{
			"ShouldSetAliasesForAliasedIssuer",
			true,
			"https://login.example.com",
			oauthelia2.RFC8705MutualTLSEndpointAliases{ //nolint:gosec
				Token:                      "https://mtls.example.com/api/oidc/token",
				Revocation:                 "https://mtls.example.com/api/oidc/revocation",
				Introspection:              "https://mtls.example.com/api/oidc/introspection",
				DeviceAuthorization:        "https://mtls.example.com/api/oidc/device-authorization",
				PushedAuthorizationRequest: "https://mtls.example.com/api/oidc/pushed-authorization-request",
				UserInfo:                   "https://mtls.example.com/api/oidc/userinfo",
			},
		},
		{
			"ShouldSetAliasesForAliasedIssuerWithPath",
			true,
			"https://auth.example2.com/auth",
			oauthelia2.RFC8705MutualTLSEndpointAliases{ //nolint:gosec
				Token:                      "https://mtls.example2.com/auth/api/oidc/token",
				Revocation:                 "https://mtls.example2.com/auth/api/oidc/revocation",
				Introspection:              "https://mtls.example2.com/auth/api/oidc/introspection",
				DeviceAuthorization:        "https://mtls.example2.com/auth/api/oidc/device-authorization",
				PushedAuthorizationRequest: "https://mtls.example2.com/auth/api/oidc/pushed-authorization-request",
				UserInfo:                   "https://mtls.example2.com/auth/api/oidc/userinfo",
			},
		},
		{
			"ShouldSetAliasesForIssuerConfiguredWithUppercaseHostAndTrailingSlash",
			true,
			"https://upper.example.com",
			oauthelia2.RFC8705MutualTLSEndpointAliases{ //nolint:gosec
				Token:                      "https://mtls.upper.example.com/api/oidc/token",
				Revocation:                 "https://mtls.upper.example.com/api/oidc/revocation",
				Introspection:              "https://mtls.upper.example.com/api/oidc/introspection",
				DeviceAuthorization:        "https://mtls.upper.example.com/api/oidc/device-authorization",
				PushedAuthorizationRequest: "https://mtls.upper.example.com/api/oidc/pushed-authorization-request",
				UserInfo:                   "https://mtls.upper.example.com/api/oidc/userinfo",
			},
		},
		{
			"ShouldSetAliasesForIssuerWithUppercasePath",
			true,
			"https://path.example.com/Auth",
			oauthelia2.RFC8705MutualTLSEndpointAliases{ //nolint:gosec
				Token:                      "https://mtls.path.example.com/Auth/api/oidc/token",
				Revocation:                 "https://mtls.path.example.com/Auth/api/oidc/revocation",
				Introspection:              "https://mtls.path.example.com/Auth/api/oidc/introspection",
				DeviceAuthorization:        "https://mtls.path.example.com/Auth/api/oidc/device-authorization",
				PushedAuthorizationRequest: "https://mtls.path.example.com/Auth/api/oidc/pushed-authorization-request",
				UserInfo:                   "https://mtls.path.example.com/Auth/api/oidc/userinfo",
			},
		},
		{"ShouldNotSetAliasesForIssuerWithOtherPathCase", true, "https://path.example.com/auth", oauthelia2.RFC8705MutualTLSEndpointAliases{}},
		{"ShouldNotSetAliasesForOtherIssuer", true, "https://other.example.com", oauthelia2.RFC8705MutualTLSEndpointAliases{}},
		{"ShouldNotSetAliasesWhenDisabled", false, "https://login.example.com", oauthelia2.RFC8705MutualTLSEndpointAliases{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := oidc.NewConfig(&schema.IdentityProvidersOpenIDConnect{
				MTLS: schema.IdentityProvidersOpenIDConnectMTLS{Enabled: tc.enabled, EndpointAliases: aliases},
			}, nil, nil)

			config.Issuer = tc.issuer

			urls := config.GetEndpointURLs(context.Background())

			assert.Equal(t, tc.expected, urls.MutualTLSAliases)
			assert.Equal(t, tc.issuer+oidc.EndpointPathToken, urls.Token)
		})
	}
}

func TestOpenIDConnectProviderMutualTLSAuthMethods(t *testing.T) {
	served := schema.ServerTLS{Certificate: "/pki/public.crt", Key: "/pki/private.pem"}

	verifyIfGiven := served
	verifyIfGiven.ClientAuthentication = schema.ServerTLSClientAuthenticationVerifyIfGiven
	verifyIfGiven.ClientCertificates = []string{"/pki/ca.crt"}

	request := verifyIfGiven
	request.ClientAuthentication = schema.ServerTLSClientAuthenticationRequest

	unserved := verifyIfGiven
	unserved.Certificate, unserved.Key = "", ""

	withoutCAs := verifyIfGiven
	withoutCAs.ClientCertificates = nil

	anchors := schema.NewX509CertificateChainFromCerts(x509CertificateChainRSA2048.Certificates()[1:])

	both := []string{oidc.ClientAuthMethodTLSClientAuth, oidc.ClientAuthMethodSelfSignedTLSClientAuth}
	selfSigned := []string{oidc.ClientAuthMethodSelfSignedTLSClientAuth}

	testCases := []struct {
		name           string
		enabled        bool
		implementation string
		anchors        schema.X509CertificateChain
		tls            schema.ServerTLS
		expected       []string
	}{
		{"ShouldOmitAllWhenDisabled", false, "", anchors, verifyIfGiven, nil},
		{"ShouldIncludeBothWithTrustAnchors", true, "", anchors, served, both},
		{"ShouldIncludeBothWithImplementationAndTrustAnchors", true, schema.MTLSImplementationRFC9440, anchors, served, both},
		{"ShouldIncludeBothInConnectionModeWithVerifyIfGiven", true, "", schema.X509CertificateChain{}, verifyIfGiven, both},
		{"ShouldOmitTLSClientAuthInConnectionModeWithRequest", true, "", schema.X509CertificateChain{}, request, selfSigned},
		{"ShouldOmitTLSClientAuthInConnectionModeWithoutTLS", true, "", schema.X509CertificateChain{}, unserved, selfSigned},
		{"ShouldOmitTLSClientAuthInConnectionModeWithoutClientCertificates", true, "", schema.X509CertificateChain{}, withoutCAs, selfSigned},
		{"ShouldOmitTLSClientAuthWithImplementationWithoutTrustAnchors", true, schema.MTLSImplementationRFC9440, schema.X509CertificateChain{}, verifyIfGiven, selfSigned},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider, err := oidc.NewOpenIDConnectProvider(&schema.Configuration{
				Server: schema.Server{TLS: tc.tls},
				IdentityProviders: schema.IdentityProviders{
					OIDC: &schema.IdentityProvidersOpenIDConnect{
						HMACSecret: badhmac,
						JSONWebKeys: []schema.JWK{
							{KeyID: "rs256", Use: oidc.KeyUseSignature, Algorithm: oidc.SigningAlgRSAUsingSHA256, Key: x509PrivateKeyRSA2048},
						},
						MTLS: schema.IdentityProvidersOpenIDConnectMTLS{
							Enabled:        tc.enabled,
							Implementation: tc.implementation,
							TrustAnchors:   tc.anchors,
						},
					},
				},
			}, nil, nil)
			require.NoError(t, err)

			base := []string{oidc.ClientAuthMethodClientSecretBasic, oidc.ClientAuthMethodClientSecretPost, oidc.ClientAuthMethodClientSecretJWT, oidc.ClientAuthMethodPrivateKeyJWT, oidc.ClientAuthMethodNone}

			assert.Equal(t, append(slices.Clone(base), tc.expected...), provider.GetTokenEndpointAuthMethods(context.Background()))
			assert.Equal(t, append(slices.Clone(base), tc.expected...), provider.GetRevocationEndpointAuthMethods(context.Background()))
		})
	}
}
