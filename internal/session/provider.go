// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/random"
)

// NewProvider returns a new Provider with a Strategy for every configured session cookie domain, each sharing the
// Codec derived from the session secret and HMAC keys.
func NewProvider(config *schema.Configuration, keys HMACKeys, clock clock.Provider, random random.Provider, repository Repository) (provider Provider, err error) {
	var (
		codec Codec
	)

	if codec, err = NewCodec(config.Session.Secret, keys, random); err != nil {
		return nil, err
	}

	strategies := make(map[string]Strategy, len(config.Session.Cookies))

	userAgentState := config.IdentityProviders.OIDC != nil && config.IdentityProviders.OIDC.SessionManagement.Enabled

	for _, cookie := range config.Session.Cookies {
		strategies[cookie.Domain] = NewStrategy(cookie, clock, codec, repository, WithUserAgentState(userAgentState))
	}

	return &DefaultProvider{strategies: strategies, repository: repository}, nil
}

// DefaultProvider is the default Provider which resolves a Strategy from the cookie domain of a request.
type DefaultProvider struct {
	strategies map[string]Strategy
	repository Repository
}

// StartupCheck implements the Provider interface.
func (d DefaultProvider) StartupCheck() (err error) {
	return nil
}

// GetStrategy returns the Strategy configured for the given cookie domain, returning an error when the domain has no
// configured session cookie.
func (d DefaultProvider) GetStrategy(domain string) (strategy Strategy, err error) {
	var ok bool

	if strategy, ok = d.strategies[domain]; ok {
		return strategy, nil
	}

	return nil, errors.New("not found")
}

// DestroyByUsername implements the Provider interface. The domains are visited in a sorted order so the joined
// failures are reported deterministically.
func (d DefaultProvider) DestroyByUsername(ctx context.Context, username string, exclude ...string) (err error) {
	domains := make([]string, 0, len(d.strategies))

	for domain := range d.strategies {
		domains = append(domains, domain)
	}

	sort.Strings(domains)

	var errs []error

	for _, domain := range domains {
		if err = d.strategies[domain].DestroyByUsername(ctx, username, exclude...); err != nil {
			errs = append(errs, fmt.Errorf("error destroying the sessions on the cookie domain '%s': %w", domain, err))
		}
	}

	return errors.Join(errs...)
}

// DestroyByPublicID implements the Provider interface.
func (d DefaultProvider) DestroyByPublicID(ctx context.Context, issuer, pid string) (username string, err error) {
	for _, strategy := range d.strategies {
		if strategy.GetIssuer() == issuer {
			return strategy.DestroyByPublicID(ctx, pid)
		}
	}

	return "", d.destroyRemovedByPublicID(ctx, issuer, pid)
}

// destroyRemovedByPublicID removes the persisted session of an issuer which no session cookie domain has, which is the
// case when the domain was removed from the configuration. Nothing can use or move the session, but it would be usable
// again if the domain was added back before it expires. It can't be opened, so the username isn't known.
func (d DefaultProvider) destroyRemovedByPublicID(ctx context.Context, issuer, pid string) (err error) {
	if pid == "" {
		return errors.New("error occurred deleting session from backend: the public identifier is empty")
	}

	record, err := d.repository.GetByPublicID(ctx, issuer, pid)
	if err != nil {
		return fmt.Errorf("error occurred retrieving the session from backend: %w", err)
	}

	if record == nil {
		return nil
	}

	if err = d.repository.Delete(ctx, issuer, record.GetSessionSignature(), pid, ""); err != nil {
		return fmt.Errorf("error occurred deleting session from backend: %w", err)
	}

	return nil
}

var (
	_ Provider = (*DefaultProvider)(nil)
)
