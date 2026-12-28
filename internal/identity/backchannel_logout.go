// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"time"

	"authelia.com/client/oauth2"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/storage"
)

// BackChannelLogout is a logout an external identity provider reported with a validated Logout Token.
type BackChannelLogout struct {
	Issuer string

	// Subject is the 'sub' claim. It may be empty when there is a SessionID.
	Subject string

	// SessionID is the 'sid' claim. It may be empty when there is a Subject.
	SessionID string
}

// EndBackChannelLogoutFunc ends the sessions a BackChannelLogout is about. It must succeed when there are none, and must
// be safe to run more than once for the same logout.
type EndBackChannelLogoutFunc func(ctx context.Context, provider Provider, logout BackChannelLogout) (err error)

type backChannelLogoutProvider interface {
	Provider

	ClientIdentifier() string

	BackChannelLogout(ctx context.Context, token string, end EndBackChannelLogoutFunc) (err error)
}

// BackChannelLogout handles the parameters of an OpenID Connect Back-Channel Logout 1.0 request. Every provider shares one
// endpoint, so the 'iss' and 'aud' claims decide which provider validates the Logout Token. They are read before the token
// is verified and aren't used for anything else, as the provider then requires both to be its own.
//
// The error is ErrLogoutTokenInvalid when the token is refused, and any other error means the same request may succeed
// later.
func (p *Providers) BackChannelLogout(ctx context.Context, parameters url.Values, end EndBackChannelLogoutFunc) (err error) {
	token, err := oauth2.LogoutTokenFromValues(parameters)
	if err != nil {
		return err
	}

	provider, err := p.backChannelLogoutProvider(token)
	if err != nil {
		return err
	}

	return provider.BackChannelLogout(ctx, token, end)
}

func (p *Providers) backChannelLogoutProvider(token string) (provider backChannelLogoutProvider, err error) {
	issuer, audience, err := oauth2.UnverifiedLogoutTokenTarget(token)
	if err != nil {
		return nil, err
	}

	for _, candidate := range p.All() {
		if provider, ok := asBackChannelLogoutProvider(candidate); ok && provider.Issuer() == issuer && slices.Contains(audience, provider.ClientIdentifier()) {
			return provider, nil
		}
	}

	// The claims aren't included as anybody can send a token.
	return nil, fmt.Errorf("%w: no provider has the issuer and the client of the token", ErrLogoutTokenInvalid)
}

func asBackChannelLogoutProvider(provider Provider) (result backChannelLogoutProvider, ok bool) {
	if mapped, wrapped := provider.(*claimsMappedProvider); wrapped {
		provider = mapped.Provider
	}

	result, ok = provider.(backChannelLogoutProvider)

	return result, ok
}

// ClientIdentifier implements backChannelLogoutProvider.
func (p *OpenIDConnectProvider) ClientIdentifier() string {
	return p.clientID
}

// BackChannelLogout implements backChannelLogoutProvider.
func (p *OpenIDConnectProvider) BackChannelLogout(ctx context.Context, token string, end EndBackChannelLogoutFunc) (err error) {
	return p.rp.client.BackChannelLogout(providerContext{ctx}, token, func(_ context.Context, token oauth2.LogoutToken) error {
		return end(ctx, p, BackChannelLogout{Issuer: token.Issuer, Subject: token.Subject, SessionID: token.SessionID})
	})
}

// LogoutReplayStorage is the storage needed to remember which Logout Tokens were used.
type LogoutReplayStorage interface {
	SaveOAuth2BlacklistedIssuerJTI(ctx context.Context, blacklistedJTI model.OAuth2BlacklistedIssuerJTI) (err error)
	LoadOAuth2BlacklistedIssuerJTI(ctx context.Context, issuer, signature string) (blacklistedJTI *model.OAuth2BlacklistedIssuerJTI, err error)
}

// NewLogoutReplay returns an oauth2.LogoutReplay which is shared by every process which uses the storage.
func NewLogoutReplay(storage LogoutReplayStorage, clock clock.Provider) oauth2.LogoutReplay {
	return &logoutReplay{storage: storage, clock: clock}
}

type logoutReplay struct {
	storage LogoutReplayStorage
	clock   clock.Provider
}

// Used implements oauth2.LogoutReplay.
func (r *logoutReplay) Used(ctx context.Context, key string) (used bool, err error) {
	record, err := r.storage.LoadOAuth2BlacklistedIssuerJTI(ctx, logoutReplayIssuer, key)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, err
	default:
		return record.ExpiresAt.After(r.clock.Now()), nil
	}
}

// Record implements oauth2.LogoutReplay. The expiry is rounded up as a storage provider may only keep whole seconds.
func (r *logoutReplay) Record(ctx context.Context, key string, expires time.Time) (err error) {
	err = r.storage.SaveOAuth2BlacklistedIssuerJTI(ctx, model.OAuth2BlacklistedIssuerJTI{Issuer: logoutReplayIssuer, Signature: key, ExpiresAt: expires.Truncate(time.Second).Add(time.Second)})

	// No row is affected when the token is already recorded, or when it has since expired.
	if errors.Is(err, storage.ErrNoRowsAffected) {
		return nil
	}

	return err
}

var (
	_ backChannelLogoutProvider = (*OpenIDConnectProvider)(nil)
	_ oauth2.LogoutReplay       = (*logoutReplay)(nil)
)
