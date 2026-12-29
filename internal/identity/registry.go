// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"crypto/x509"
	"fmt"
	"maps"
	"slices"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/random"
)

// Providers is the registry of configured external identity providers.
type Providers struct {
	ordered []Provider
	byID    map[string]Provider
}

// NewProviders returns a new *Providers built from the configuration, ordered by the id of each provider. No request is
// made to any of the configured providers here; anything a provider has to resolve is resolved the first time it is used.
// A nil clock or random uses the system clock or the system source of randomness.
func NewProviders(config *schema.AuthenticationBackendIdentityProviders, caCertPool *x509.CertPool, clock clock.Provider, random random.Provider) (providers *Providers, err error) {
	if config == nil || len(config.Clients) == 0 {
		return nil, nil
	}

	options := providerOptions{caCertPool: caCertPool, clock: clock, random: random}

	all := make([]Provider, 0, len(config.Clients))

	for _, id := range slices.Sorted(maps.Keys(config.Clients)) {
		var provider Provider

		if provider, err = newProvider(id, config.Clients[id], options); err != nil {
			return nil, err
		}

		all = append(all, provider)
	}

	return NewProvidersWith(all...), nil
}

func newProvider(id string, config schema.AuthenticationBackendIdentityProvidersClient, options providerOptions) (provider Provider, err error) {
	switch {
	case config.Plex != nil:
		return newClaimsMappedProvider(newPlexProvider(id, config.Plex, options), config.Plex.ClaimsMapping), nil
	case config.OAuth2 == nil:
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

// All returns every configured provider in order.
func (p *Providers) All() (providers []Provider) {
	if p == nil {
		return nil
	}

	return p.ordered
}
