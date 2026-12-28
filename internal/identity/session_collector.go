// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/model"
)

// SessionCollectorStorage is the storage needed to remove the records which are no longer needed.
type SessionCollectorStorage interface {
	LoadExternalIdentitySessions(ctx context.Context, after, limit int) (sessions []model.ExternalIdentitySession, err error)
	DeleteExternalIdentitySession(ctx context.Context, id int) (err error)
	DeleteExpiredExternalIdentityLogouts(ctx context.Context, now time.Time) (err error)
	DeleteExpiredExternalIdentityEndSessions(ctx context.Context, now time.Time) (err error)
	DeleteExpiredOAuth2BlacklistedIssuerJTIs(ctx context.Context, now time.Time) (err error)
}

// SessionLookup reports whether a session exists. A false result without an error means it definitively doesn't.
type SessionLookup interface {
	GetByPublicID(ctx context.Context, issuer, pid string) (found bool, err error)
}

// NewSessionCollector returns a new *SessionCollector.
func NewSessionCollector(storage SessionCollectorStorage, lookup SessionLookup, clock clock.Provider, confirm time.Duration) *SessionCollector {
	return &SessionCollector{storage: storage, lookup: lookup, clock: clock, confirm: confirm}
}

// SessionCollector removes the records of the sessions which no longer exist, and the logouts and used Logout Tokens which
// have expired. A record whose session can't be looked up is retained, as without it a logout can't end the session.
type SessionCollector struct {
	storage SessionCollectorStorage
	lookup  SessionLookup
	clock   clock.Provider
	confirm time.Duration
}

// GarbageCollection implements the service.GarbageCollectorProvider interface.
func (c *SessionCollector) GarbageCollection(ctx context.Context) (err error) {
	now := c.clock.Now()

	return errors.Join(
		c.storage.DeleteExpiredExternalIdentityLogouts(ctx, now),
		c.storage.DeleteExpiredExternalIdentityEndSessions(ctx, now),
		c.storage.DeleteExpiredOAuth2BlacklistedIssuerJTIs(ctx, now),
		c.collectSessions(ctx),
	)
}

// GarbageCollectionFrequency implements the service.GarbageCollectorProvider interface.
func (c *SessionCollector) GarbageCollectionFrequency(_ context.Context) (frequency time.Duration) {
	return sessionCollectionFrequency
}

func (c *SessionCollector) collectSessions(ctx context.Context) (err error) {
	for after := 0; ; {
		var sessions []model.ExternalIdentitySession

		if sessions, err = c.storage.LoadExternalIdentitySessions(ctx, after, sessionCollectionPage); err != nil {
			return err
		}

		if len(sessions) == 0 {
			return nil
		}

		if err = c.collectPage(ctx, sessions); err != nil {
			return err
		}

		if len(sessions) < sessionCollectionPage {
			return nil
		}

		after = sessions[len(sessions)-1].ID
	}
}

func (c *SessionCollector) collectPage(ctx context.Context, sessions []model.ExternalIdentitySession) (err error) {
	if sessions, err = c.absent(ctx, sessions); err != nil || len(sessions) == 0 {
		return err
	}

	timer := time.NewTimer(c.confirm)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}

	if sessions, err = c.absent(ctx, sessions); err != nil {
		return err
	}

	for _, session := range sessions {
		if err = c.storage.DeleteExternalIdentitySession(ctx, session.ID); err != nil {
			return err
		}
	}

	return nil
}

func (c *SessionCollector) absent(ctx context.Context, sessions []model.ExternalIdentitySession) (absent []model.ExternalIdentitySession, err error) {
	for _, session := range sessions {
		var found bool

		if found, err = c.lookup.GetByPublicID(ctx, session.SessionIssuer, session.PublicID); err != nil {
			return nil, fmt.Errorf("error checking if the session of an external identity still exists: %w", err)
		}

		if !found {
			absent = append(absent, session)
		}
	}

	return absent, nil
}
