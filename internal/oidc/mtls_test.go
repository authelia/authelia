// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc_test

import (
	"context"
	"crypto/x509"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/handler/rfc8705"
	"authelia.com/provider/oauth2/handler/rfc9449"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc"
)

func TestNewConfigMTLS(t *testing.T) {
	testCases := []struct {
		name           string
		implementation string
		header         string
		chain          string
	}{
		{"ShouldNotReadHeadersWithoutImplementation", "", "", ""},
		{"ShouldReadRFC9440Headers", schema.MTLSImplementationRFC9440, "Client-Cert", "Client-Cert-Chain"},
		{"ShouldReadNGINXHeader", schema.MTLSImplementationNGINX, "SSL-Client-Cert", ""},
		{"ShouldReadEnvoyHeader", schema.MTLSImplementationEnvoy, "X-Forwarded-Client-Cert", ""},
		{"ShouldReadCaddyHeader", schema.MTLSImplementationCaddy, "Client-Cert", ""},
		{"ShouldReadTraefikHeader", schema.MTLSImplementationTraefik, "X-Forwarded-Tls-Client-Cert", ""},
		{"ShouldReadHAProxyHeaders", schema.MTLSImplementationHAProxy, "Client-Cert", "X-Client-Cert-Chain"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()

			config := oidc.NewConfig(&schema.IdentityProvidersOpenIDConnect{
				MTLS: schema.IdentityProvidersOpenIDConnectMTLS{
					Enabled:                   true,
					Enforced:                  true,
					StrictRefreshTokenBinding: true,
					Implementation:            tc.implementation,
				},
			}, nil, nil)

			assert.True(t, config.GetMTLSEnabled(ctx))
			assert.True(t, config.GetMTLSEnforce(ctx))
			assert.True(t, config.GetMTLSStrictRefreshTokenBinding(ctx))
			assert.Equal(t, tc.header, config.GetMTLSClientCertificateHeader(ctx))
			assert.Equal(t, tc.chain, config.GetMTLSClientCertificateChainHeader(ctx))
			assert.Nil(t, config.GetMTLSClientCertificateRoots(ctx))
			assert.Nil(t, config.GetMTLSClientCertificateIntermediates(ctx))
		})
	}
}

func TestNewConfigMTLSDisabled(t *testing.T) {
	ctx := context.Background()

	config := oidc.NewConfig(&schema.IdentityProvidersOpenIDConnect{}, nil, nil)

	assert.False(t, config.GetMTLSEnabled(ctx))
	assert.False(t, config.GetMTLSEnforce(ctx))
	assert.False(t, config.GetMTLSStrictRefreshTokenBinding(ctx))
	assert.Equal(t, "", config.GetMTLSClientCertificateHeader(ctx))
	assert.Equal(t, "", config.GetMTLSClientCertificateChainHeader(ctx))
	assert.Nil(t, config.GetMTLSClientCertificateRoots(ctx))
	assert.Nil(t, config.GetMTLSClientCertificateIntermediates(ctx))
}

func TestNewConfigMTLSCertificatePools(t *testing.T) {
	anchor := x509CertificateChainRSA2048.Certificates()[1]
	intermediate := x509CertificateChainECDSAP256.Certificates()[1]

	testCases := []struct {
		name          string
		anchors       []*x509.Certificate
		intermediates []*x509.Certificate
	}{
		{"ShouldLeavePoolsNilWhenUnset", nil, nil},
		{"ShouldBuildRootsPool", []*x509.Certificate{anchor}, nil},
		{"ShouldBuildIntermediatesPool", nil, []*x509.Certificate{intermediate}},
		{"ShouldBuildBothPools", []*x509.Certificate{anchor, intermediate}, []*x509.Certificate{intermediate}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()

			config := oidc.NewConfig(&schema.IdentityProvidersOpenIDConnect{
				MTLS: schema.IdentityProvidersOpenIDConnectMTLS{
					Enabled:       true,
					TrustAnchors:  schema.NewX509CertificateChainFromCerts(tc.anchors),
					Intermediates: schema.NewX509CertificateChainFromCerts(tc.intermediates),
				},
			}, nil, nil)

			assertCertPool(t, tc.anchors, config.GetMTLSClientCertificateRoots(ctx))
			assertCertPool(t, tc.intermediates, config.GetMTLSClientCertificateIntermediates(ctx))
		})
	}
}

func TestMTLSDisabledTokenBindingHandler(t *testing.T) {
	testCases := []struct {
		name  string
		bound string
		err   string
	}{
		{
			"ShouldAllowUnboundGrant",
			"",
			"",
		},
		{
			"ShouldRejectBoundGrant",
			"bwcK0esc3ACC3DB2Y5_lESsXE8o9ltc05O89jdN-dg2",
			"The provided authorization grant (e.g., authorization code, resource owner credentials) or refresh token is invalid, expired, revoked, does not match the redirection URI used in the authorization request, or was issued to another client. The grant is bound to a mutual-TLS client certificate which can't be verified as mutual-TLS is disabled. The grant records a mutual-TLS client certificate binding but mutual-TLS is disabled, so possession of the bound certificate can't be proven and the grant must not be redeemed.",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()

			config := &oidc.Config{}

			config.LoadHandlers(&oidc.Store{})

			handlers := config.GetTokenEndpointBindingHandlers(ctx)
			require.Len(t, handlers, 2)

			session := oidc.NewSession()
			session.SetClientCertificateSHA256Thumbprint(tc.bound)

			request := oauthelia2.NewAccessRequest(session)

			err := handlers[1].BindAccessRequest(ctx, request)

			if tc.err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, oauthelia2.ErrorToDebugRFC6749Error(err), tc.err)
			}

			assert.NoError(t, handlers[1].PopulateBoundTokenEndpointResponse(ctx, request, oauthelia2.NewAccessResponse()))
		})
	}
}

func TestLoadHandlersMTLS(t *testing.T) {
	testCases := []struct {
		name   string
		dpop   bool
		length int
	}{
		{"ShouldRegisterHandler", false, 2},
		{"ShouldRegisterHandlerAfterDPoPAndBeforeKeyBinding", true, 3},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()

			config := oidc.NewConfig(&schema.IdentityProvidersOpenIDConnect{
				DPoP: schema.IdentityProvidersOpenIDConnectDPoP{Enabled: tc.dpop},
				MTLS: schema.IdentityProvidersOpenIDConnectMTLS{Enabled: true},
			}, nil, nil)

			config.LoadHandlers(&oidc.Store{})

			handlers := config.GetTokenEndpointBindingHandlers(ctx)
			require.Len(t, handlers, tc.length)

			if tc.dpop {
				assert.IsType(t, &rfc9449.Handler{}, handlers[0])
			}

			handler, ok := handlers[1].(*rfc8705.Handler)
			require.True(t, ok)
			assert.Equal(t, config, handler.Config)
		})
	}
}

func assertCertPool(t *testing.T, certs []*x509.Certificate, pool *x509.CertPool) {
	t.Helper()

	if len(certs) == 0 {
		assert.Nil(t, pool)

		return
	}

	expected := x509.NewCertPool()

	for _, cert := range certs {
		expected.AddCert(cert)
	}

	require.NotNil(t, pool)
	assert.True(t, expected.Equal(pool))
}
