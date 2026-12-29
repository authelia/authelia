// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"context"
	"time"
)

// GarbageCollectionFrequency returns the frequency the expired rows of the OAuth 2.0 replay protection and session tables
// should be collected at, or zero when the provider is not configured. Collection continues while DPoP is disabled so
// rows written before it was disabled are still removed. This implements the middlewares.GarbageCollectorProvider
// interface.
func (p *OpenIDConnectProvider) GarbageCollectionFrequency(ctx context.Context) (frequency time.Duration) {
	if p == nil || p.Config == nil {
		return 0
	}

	return frequencyGarbageCollectionOAuth2
}

// GarbageCollection removes the expired rows of the OAuth 2.0 DPoP, blacklisted JTI, blacklisted issuer JTI, and request
// replay tables, the consent sessions which expired without a response, and the device code and pushed authorization
// request sessions which expired without being consumed. Each table gains a row per request which is only meaningful
// until it expires, so without this the tables grow for the lifetime of the deployment. This implements the
// middlewares.GarbageCollectorProvider interface.
func (p *OpenIDConnectProvider) GarbageCollection(ctx context.Context) (err error) {
	if p == nil || p.Store == nil || p.Config == nil {
		return nil
	}

	now := time.Now()

	if err = p.provider.DeleteExpiredOAuth2DPoPProofs(ctx, now); err != nil {
		return err
	}

	if err = p.provider.DeleteExpiredOAuth2DPoPNonces(ctx, now); err != nil {
		return err
	}

	if err = p.provider.DeleteExpiredOAuth2BlacklistedJTIs(ctx, now); err != nil {
		return err
	}

	if err = p.provider.DeleteExpiredOAuth2BlacklistedIssuerJTIs(ctx, now); err != nil {
		return err
	}

	if err = p.provider.DeleteExpiredOAuth2RequestReplays(ctx, now); err != nil {
		return err
	}

	if err = p.provider.DeleteExpiredOAuth2ConsentSessions(ctx, now); err != nil {
		return err
	}

	// The lifespans of these sessions can't be customized per client, so the global lifespans determine their expiry.
	expired := now.Add(-graceGarbageCollectionOAuth2)

	if err = p.provider.DeleteExpiredOAuth2DeviceCodeSessions(ctx, expired.Add(-p.GetRFC8628CodeLifespan(ctx))); err != nil {
		return err
	}

	return p.provider.DeleteExpiredOAuth2PushedAuthorizationSessions(ctx, expired.Add(-p.GetPushedAuthorizeContextLifespan(ctx)))
}
