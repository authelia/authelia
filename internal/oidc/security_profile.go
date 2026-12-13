// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"

	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/compose"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/storage"
)

// NewSecurityProfile returns the security profile a client is held to given the value configured for the client and the
// value configured for the provider. A client value overrides the provider value, and an empty value is none.
func NewSecurityProfile(client, provider string) (profile string) {
	switch {
	case client != "":
		return client
	case provider != "":
		return provider
	default:
		return SecurityProfileNone
	}
}

// ValidateSecurityProfiles checks the registrations of the clients held to a security profile, and that the provider
// can hold them to it. Each support check runs once for each of the issuers, or once with the ctx as is when there are
// none.
func (p *OpenIDConnectProvider) ValidateSecurityProfiles(ctx context.Context, issuers ...*url.URL) (err error) {
	var store *MemoryClientStore

	if p.Store != nil {
		store, _ = p.ClientStore.(*MemoryClientStore)
	}

	if store == nil {
		return errors.New("the clients could not be iterated")
	}

	ids := make([]string, 0, len(store.clients))

	for id := range store.clients {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	var (
		errs  []error
		fapi1 = map[oauthelia2.FAPI1SecurityProfile]bool{}
		fapi2 bool
	)

	for _, id := range ids {
		client, ok := store.clients[id].(*RegisteredClient)
		if !ok {
			continue
		}

		if profile := client.GetFAPI1SecurityProfile(); profile != oauthelia2.FAPI1SecurityProfileNone {
			fapi1[profile] = true

			if err = compose.ValidateFAPI1SecurityProfileClient(client, profile); err != nil {
				errs = append(errs, err)
			}
		}

		if client.GetFAPI2SecurityProfile() {
			fapi2 = true

			if err = compose.ValidateFAPI2SecurityProfileClient(client); err != nil {
				errs = append(errs, err)
			}
		}
	}

	errs = append(errs, p.validateSecurityProfileSupport(ctx, issuers, fapi1, fapi2)...)

	return errors.Join(uniqueErrors(errs)...)
}

func (p *OpenIDConnectProvider) validateSecurityProfileSupport(ctx context.Context, issuers []*url.URL, fapi1 map[oauthelia2.FAPI1SecurityProfile]bool, fapi2 bool) (errs []error) {
	strategy := []any{p.Strategy.Core, p.Strategy.OpenID}

	targets := []context.Context{ctx}
	prefixes := []string{""}

	if len(issuers) != 0 {
		targets, prefixes = make([]context.Context, 0, len(issuers)), make([]string, 0, len(issuers))

		for _, issuer := range issuers {
			targets = append(targets, &issuerContext{Context: ctx, issuer: issuer})

			if len(issuers) > 1 {
				prefixes = append(prefixes, fmt.Sprintf("issuer '%s': ", issuer.String()))
			} else {
				prefixes = append(prefixes, "")
			}
		}
	}

	for i, target := range targets {
		for _, profile := range []oauthelia2.FAPI1SecurityProfile{oauthelia2.FAPI1SecurityProfileBaseline, oauthelia2.FAPI1SecurityProfileAdvanced} {
			if !fapi1[profile] {
				continue
			}

			if err := compose.ValidateFAPI1SecurityProfileClientSupport(target, p.Config, profile, strategy...); err != nil {
				errs = append(errs, fmt.Errorf("%s%s: %w", prefixes[i], profile, err))
			}
		}

		if fapi2 {
			if err := compose.ValidateFAPI2SecurityProfileClientSupport(target, p.Config, strategy...); err != nil {
				errs = append(errs, fmt.Errorf("%s%w", prefixes[i], err))
			}
		}
	}

	return errs
}

func uniqueErrors(errs []error) (unique []error) {
	seen := map[string]bool{}

	for _, err := range errs {
		if seen[err.Error()] {
			continue
		}

		seen[err.Error()] = true

		unique = append(unique, err)
	}

	return unique
}

type issuerContext struct {
	context.Context

	issuer *url.URL
}

func (c *issuerContext) IssuerURL() (issuerURL *url.URL, err error) {
	return c.issuer, nil
}

func (c *issuerContext) GetClock() (clock clock.Provider) {
	return nil
}

func (c *issuerContext) GetRandom() (random random.Provider) {
	return nil
}

func (c *issuerContext) GetConfiguration() (config *schema.Configuration) {
	return nil
}

func (c *issuerContext) GetProviderStorage() storage.Provider {
	return nil
}

func (c *issuerContext) GetUserProvider() authentication.UserProvider {
	return nil
}

func (c *issuerContext) GetProviderUserAttributeResolver() expression.UserAttributeResolver {
	return nil
}
