// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"context"
	"crypto/x509"
	"net/http"
	"net/url"
	"strings"

	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/x/errorsx"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

// MTLSConfig holds specific oauthelia2.Configurator information for RFC8705 Mutual-TLS Client Authentication and
// Certificate-Bound Access Tokens.
type MTLSConfig struct {
	Enabled                   bool
	Enforced                  bool
	StrictRefreshTokenBinding bool

	ClientCertificateHeader      string
	ClientCertificateChainHeader string

	Roots         *x509.CertPool
	Intermediates *x509.CertPool

	ConnectionVerified bool

	EndpointAliases []MTLSEndpointAlias
}

// MTLSEndpointAlias is a Mutual-TLS endpoint alias which applies to the Issuer.
type MTLSEndpointAlias struct {
	Issuer string
	URL    string
}

func newMTLSConfig(config schema.IdentityProvidersOpenIDConnectMTLS) (c MTLSConfig) {
	c = MTLSConfig{
		Enabled:                   config.Enabled,
		Enforced:                  config.Enforced,
		StrictRefreshTokenBinding: config.StrictRefreshTokenBinding,
		Roots:                     newMTLSCertPool(config.TrustAnchors),
		Intermediates:             newMTLSCertPool(config.Intermediates),
	}

	if implementation, ok := schema.MTLSImplementations[config.Implementation]; ok {
		c.ClientCertificateHeader = implementation.Leaf
		c.ClientCertificateChainHeader = implementation.Chain
	}

	for _, alias := range config.EndpointAliases {
		if alias.Issuer == nil || alias.URL == nil {
			continue
		}

		c.EndpointAliases = append(c.EndpointAliases, MTLSEndpointAlias{
			Issuer: normalizeMTLSIssuer(alias.Issuer),
			URL:    strings.ToLower(alias.URL.Scheme) + "://" + strings.ToLower(alias.URL.Host) + strings.TrimRight(alias.Issuer.Path, "/"),
		})
	}

	return c
}

func normalizeMTLSIssuer(issuer *url.URL) string {
	return strings.ToLower(issuer.Scheme) + "://" + strings.ToLower(issuer.Host) + strings.TrimRight(issuer.Path, "/")
}

func newMTLSConnectionVerified(config *schema.Configuration) bool {
	return config.IdentityProviders.OIDC.MTLS.Implementation == "" &&
		config.Server.TLS.Certificate != "" && config.Server.TLS.Key != "" &&
		config.Server.TLS.ClientAuthentication == schema.ServerTLSClientAuthenticationVerifyIfGiven &&
		len(config.Server.TLS.ClientCertificates) != 0
}

func newMTLSCertPool(chain schema.X509CertificateChain) (pool *x509.CertPool) {
	certs := chain.Certificates()

	if len(certs) == 0 {
		return nil
	}

	pool = x509.NewCertPool()

	for _, cert := range certs {
		pool.AddCert(cert)
	}

	return pool
}

type mtlsDisabledTokenBindingHandler struct{}

func (h *mtlsDisabledTokenBindingHandler) BindAccessRequest(ctx context.Context, request oauthelia2.AccessRequester) (err error) {
	session, ok := request.GetSession().(oauthelia2.MTLSBoundSession)
	if !ok || session.GetClientCertificateSHA256Thumbprint() == "" {
		return nil
	}

	return errorsx.WithStack(oauthelia2.ErrInvalidGrant.
		WithHint("The grant is bound to a mutual-TLS client certificate which can't be verified as mutual-TLS is disabled.").
		WithDebug("The grant records a mutual-TLS client certificate binding but mutual-TLS is disabled, so possession of the bound certificate can't be proven and the grant must not be redeemed."))
}

func (h *mtlsDisabledTokenBindingHandler) PopulateBoundTokenEndpointResponse(ctx context.Context, request oauthelia2.AccessRequester, response oauthelia2.AccessResponder) (err error) {
	return nil
}

// NewMTLSResourceRequest returns a request carrying only the given certificate header lines and no TLS state, for
// validating a certificate bound access token presented to a resource.
func NewMTLSResourceRequest(header string, values [][]byte) (r *http.Request) {
	r = &http.Request{Header: http.Header{}}

	for _, value := range values {
		r.Header.Add(header, string(value))
	}

	return r
}
