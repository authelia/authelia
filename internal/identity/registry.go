// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"cmp"
	"crypto/x509"
	"fmt"
	"maps"
	"slices"

	"authelia.com/client/oauth2"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/random"
)

// Providers is the registry of configured external identity providers.
type Providers struct {
	ordered []Provider
	byID    map[string]Provider

	byInitiateLoginID map[string]Provider
}

// NewProviders returns a new *Providers built from the configuration, ordered by the id of each provider. No request is
// made to any of the configured providers here; anything a provider has to resolve is resolved the first time it is used.
// A nil clock or random uses the system clock or the system source of randomness, and a nil replay only remembers the used
// Logout Tokens in memory.
func NewProviders(config *schema.AuthenticationBackendIdentityProviders, caCertPool *x509.CertPool, clock clock.Provider, random random.Provider, replay oauth2.LogoutReplay) (providers *Providers, err error) {
	if config == nil || len(config.Clients) == 0 {
		return nil, nil
	}

	options := providerOptions{caCertPool: caCertPool, clock: clock, random: random, replay: replay}

	all := make([]Provider, 0, len(config.Clients))

	for _, id := range slices.Sorted(maps.Keys(config.Clients)) {
		var provider Provider

		if provider, err = newProvider(id, config.Clients[id], options); err != nil {
			return nil, err
		}

		all = append(all, provider)
	}

	providers = NewProvidersWith(all...)

	if !config.OpenIDConnect.InitiateLogin.Enable {
		return providers, nil
	}

	for id, client := range config.Clients {
		if client.OAuth2 != nil && client.OAuth2.InitiateLogin.Enable {
			providers.byInitiateLoginID[cmp.Or(client.OAuth2.InitiateLogin.ID, id)] = providers.byID[id]
		}
	}

	return providers, nil
}

func newProvider(id string, config schema.AuthenticationBackendIdentityProvidersClient, options providerOptions) (provider Provider, err error) {
	if config.OAuth2 == nil {
		return nil, fmt.Errorf("error configuring provider '%s': no provider options are configured", id)
	}

	switch config.OAuth2.Type {
	case ProviderTypeDiscord:
		provider, err = newDiscordProvider(id, config.OAuth2, options)
	case ProviderTypeGitHub:
		provider, err = newGitHubProvider(id, config.OAuth2, options)
	default:
		provider, err = newOpenIDConnectProvider(id, config.OAuth2, options)
	}

	if err != nil {
		return nil, err
	}

	return newClaimsMappedProvider(provider, config.OAuth2.ClaimsMapping), nil
}

// NewProvidersWith returns a new *Providers holding the given providers in the given order.
func NewProvidersWith(all ...Provider) (providers *Providers) {
	providers = &Providers{
		ordered: make([]Provider, 0, len(all)),
		byID:    make(map[string]Provider, len(all)),

		byInitiateLoginID: map[string]Provider{},
	}

	for _, provider := range all {
		providers.ordered = append(providers.ordered, provider)
		providers.byID[provider.ID()] = provider
	}

	return providers
}

// Get returns the provider with the given id.
func (p *Providers) Get(id string) (provider Provider, ok bool) {
	if p == nil {
		return nil, false
	}

	provider, ok = p.byID[id]

	return provider, ok
}

// GetByInitiateLoginID returns the provider which permits a third party to initiate a login with the given identifier.
func (p *Providers) GetByInitiateLoginID(id string) (provider Provider, ok bool) {
	if p == nil {
		return nil, false
	}

	provider, ok = p.byInitiateLoginID[id]

	return provider, ok
}

// GetByIssuer returns the OpenID Connect 1.0 provider with the given issuer, which must match exactly.
func (p *Providers) GetByIssuer(issuer string) (provider Provider, ok bool) {
	for _, provider = range p.All() {
		if provider.Type() == ProviderTypeOpenIDConnect && provider.Issuer() == issuer {
			return provider, true
		}
	}

	return nil, false
}

// All returns every configured provider in order.
func (p *Providers) All() (providers []Provider) {
	if p == nil {
		return nil
	}

	return p.ordered
}
