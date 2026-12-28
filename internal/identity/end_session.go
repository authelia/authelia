// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"time"

	"authelia.com/client/oauth2"

	"github.com/authelia/authelia/v4/internal/model"
)

// EndSessionRequest is an OpenID Connect RP-Initiated Logout 1.0 request.
type EndSessionRequest struct {
	// URL is where the browser of the user must be sent. It has the ID Token of the user, so it must never be logged.
	URL string

	// State is the value the provider returns the user with.
	State string

	ExpiresAt time.Time
}

type endSessionProvider interface {
	backChannelLogoutProvider

	EndSessionEnabled() bool

	EndSession(ctx context.Context, idToken, redirectURI string) (request *EndSessionRequest, err error)
}

// EndSessionEnabled returns true when any provider must sign the user out when they sign out of Authelia.
func (p *Providers) EndSessionEnabled() bool {
	for _, provider := range p.All() {
		if IsEndSessionEnabled(provider) {
			return true
		}
	}

	return false
}

// EndSessionProviderName returns the name of the provider the user is signed out of along with the session. It's empty when
// EndSession returns no request.
func (p *Providers) EndSessionProviderName(session *model.ExternalIdentitySession) (name string) {
	if provider, ok := p.endSessionProvider(session); ok {
		return provider.Name()
	}

	return ""
}

// EndSession returns the request which signs the user out of the provider their session was established with. It's nil
// when that provider isn't configured to, or is no longer the one the ID Token was issued by.
func (p *Providers) EndSession(ctx context.Context, session *model.ExternalIdentitySession, redirectURI string) (request *EndSessionRequest, err error) {
	provider, ok := p.endSessionProvider(session)
	if !ok {
		return nil, nil
	}

	return provider.EndSession(ctx, string(session.IDToken), redirectURI)
}

func (p *Providers) endSessionProvider(session *model.ExternalIdentitySession) (provider endSessionProvider, ok bool) {
	candidate, ok := p.Get(session.Provider)
	if !ok {
		return nil, false
	}

	if provider, ok = asEndSessionProvider(candidate); !ok || provider.Issuer() != session.Issuer || provider.ClientIdentifier() != session.ClientID {
		return nil, false
	}

	return provider, true
}

// IsEndSessionEnabled returns true when the provider must sign the user out when they sign out of Authelia.
func IsEndSessionEnabled(provider Provider) bool {
	_, ok := asEndSessionProvider(provider)

	return ok
}

func asEndSessionProvider(provider Provider) (result endSessionProvider, ok bool) {
	if mapped, wrapped := provider.(*claimsMappedProvider); wrapped {
		provider = mapped.Provider
	}

	if result, ok = provider.(endSessionProvider); !ok {
		return nil, false
	}

	return result, result.EndSessionEnabled()
}

// EndSessionEnabled implements endSessionProvider. The endpoint in the discovery document doesn't enable it.
func (p *OpenIDConnectProvider) EndSessionEnabled() bool {
	return p.endSession
}

// EndSession implements endSessionProvider. The ID Token is empty when the session was established before the provider was
// configured to sign the user out, in which case the provider asks the user which session to end.
func (p *OpenIDConnectProvider) EndSession(ctx context.Context, idToken, redirectURI string) (request *EndSessionRequest, err error) {
	// This may have to discover the metadata of the provider, and the user is waiting for the response to their logout.
	ctx, cancel := context.WithTimeout(ctx, timeoutEndSession)

	defer cancel()

	opts := []oauth2.EndSessionOption{oauth2.WithPostLogoutRedirect(redirectURI)}

	if idToken != "" {
		opts = append(opts, oauth2.WithIDTokenHint(idToken))
	}

	logout, err := p.rp.client.EndSession(providerContext{ctx}, opts...)
	if err != nil {
		return nil, err
	}

	return &EndSessionRequest{URL: logout.URL, State: logout.State.State, ExpiresAt: logout.State.ExpiresAt}, nil
}
