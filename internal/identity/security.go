// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"crypto/tls"

	"authelia.com/client/oauth2"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc"
)

// configureSecurity configures the optional protections of an OpenID Connect 1.0 Provider: request objects, access tokens
// bound to a key or a certificate, and the security profile which decides which of them are required.
func configureSecurity(c *oauth2.Config, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, options providerOptions) (opts []oauth2.ClientOption, err error) {
	cipherSuites := cipherSuitesFAPI

	switch config.SecurityProfile {
	case oidc.SecurityProfileFAPI1Baseline:
		opts = append(opts, oauth2.WithRequireFAPI1Baseline())
	case oidc.SecurityProfileFAPI1Advanced:
		opts, cipherSuites = append(opts, oauth2.WithRequireFAPI1Advanced()), cipherSuitesFAPI1Advanced
		c.PermittedSigningAlgs = supportedFAPISigningAlgs
	case oidc.SecurityProfileFAPI2:
		opts = append(opts, oauth2.WithRequireFAPI2())
		c.PermittedSigningAlgs = supportedFAPISigningAlgs
	}

	if len(opts) != 0 {
		c.HTTPClient = newRequestClient(options.caCertPool, cipherSuites...)
		c.FetchClient = newFetchClient(options.caCertPool, cipherSuites...)
	}

	c.AuthorizationSigningAlg = oauth2.SigningAlg(config.AuthorizationSignedResponseAlg)

	if key := config.RequestObjectSigningKey; key.Key != nil {
		if c.RequestObjects, err = oauth2.NewRequestObjects(key.Key, oauth2.SigningAlg(key.Algorithm), key.KeyID); err != nil {
			return nil, err
		}
	}

	if key := config.DPoPSigningKey; key.Key != nil {
		var proof *oauth2.DPoPKey

		if proof, err = oauth2.NewDPoPKey(key.Key, oauth2.SigningAlg(key.Algorithm)); err != nil {
			return nil, err
		}

		c.DPoP = oauth2.StaticDPoPKey(proof)
	}

	// The certificate also binds the access tokens to it when the client authenticates another way. Only the requests with
	// credentials have it.
	if chain := config.TLS.CertificateChain; chain.HasCertificates() {
		certificate := tls.Certificate{Certificate: chain.CertificatesRaw(), Leaf: chain.Leaf(), PrivateKey: config.TLS.PrivateKey}

		if c.HTTPClient, err = oauth2.HTTPClientWithCertificate(c.HTTPClient, certificate); err != nil {
			return nil, err
		}

		c.MutualTLS = true
	}

	return opts, nil
}
