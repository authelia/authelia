// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/model"
)

const (
	sessionIDCollectionFrequency = 5 * time.Minute
	sessionIDCollectionBatch     = 500
	sessionIDCollectionLimit     = 50000

	// sessionIDCollectionErrorLimit is how many lookups in a row may fail before a pass is abandoned.
	sessionIDCollectionErrorLimit = 3

	// SessionIDCollectionConfirm is how long the collector waits before looking up a session which appeared to be
	// absent a second time, which avoids ending a session whose record is momentarily absent while its identifier is
	// being regenerated.
	SessionIDCollectionConfirm = 2 * time.Second
)

// SessionIDStorage is the storage this collector needs to enumerate and end OpenID Connect sessions.
type SessionIDStorage interface {
	EndSessionStorage

	LoadOAuth2SessionIDsOldest(ctx context.Context, after, limit int) (records []model.OAuth2SessionID, err error)
	LoadOAuth2SessionIDLatest(ctx context.Context) (id int, err error)
}

// SessionIDLookup reports whether a session still exists. A false result with a nil error means the session is
// definitively gone; a non-nil error means the backend could not answer and the session may not be ended.
type SessionIDLookup interface {
	GetByPublicID(ctx context.Context, issuer, pid string) (found bool, err error)
}

// NewSessionIDCollector returns a new *SessionIDCollector using the given configuration, storage, lookup, and clock,
// which waits for the confirm duration before looking up a session which appeared to be absent a second time.
func NewSessionIDCollector(config *schema.IdentityProvidersOpenIDConnect, storage SessionIDStorage, lookup SessionIDLookup, clock clock.Provider, confirm time.Duration) *SessionIDCollector {
	return &SessionIDCollector{config: config, storage: storage, lookup: lookup, clock: clock, confirm: confirm}
}

// SessionIDCollector ends the OpenID Connect sessions whose session no longer exists, such as one which expired or
// was ended through inactivity, as if the End-User logged out, which revokes their online refresh tokens and schedules
// the delivery of a Logout Token to each participating client by the LogoutTaskCollector. The session store is
// authoritative, so a session is ended only when the store reports it definitively absent on two lookups separated by
// the confirm duration.
//
// A session whose lookup fails is never ended, since an unreachable backend must never be read as every session having
// ended. It's skipped until the next sweep so it can't prevent the sessions after it from ending. A pass is abandoned
// when several lookups in a row fail as the backend is likely unreachable, and the next pass resumes after the last one
// which failed. A failure to end a session doesn't abort the pass either, as the mapping remains and the session is ended
// by a later pass.
type SessionIDCollector struct {
	config  *schema.IdentityProvidersOpenIDConnect
	storage SessionIDStorage
	lookup  SessionIDLookup
	clock   clock.Provider
	confirm time.Duration

	// cursor is the exclusive lower bound the next Collect call resumes from. It is reset to zero once a pass reaches
	// the end of the sweep, which is what turns repeated calls into a sweep rather than a single one-shot pass.
	cursor int
	upper  int
}

// Collect walks the mappings oldest first in pages of pageSize, ending the OpenID Connect sessions of every one whose
// session is definitively absent, until it has examined at least maxRows rows or reached the end of the sweep, which is
// the highest id when the sweep started. It returns the number of OpenID Connect sessions ended along with any errors.
func (c *SessionIDCollector) Collect(ctx context.Context, pageSize, maxRows int) (ended int, err error) {
	after := c.cursor

	if after == 0 {
		if c.upper, err = c.storage.LoadOAuth2SessionIDLatest(ctx); err != nil || c.upper == 0 {
			return 0, err
		}
	}

	var (
		processed int
		errs      []error
	)

	for {
		var records []model.OAuth2SessionID

		if records, err = c.storage.LoadOAuth2SessionIDsOldest(ctx, after, pageSize); err != nil {
			c.cursor = after

			return ended, errors.Join(append(errs, err)...)
		}

		var n, abandoned int

		if n, abandoned, err = c.collectPage(ctx, records, &errs); err != nil {
			c.cursor = after

			return ended + n, errors.Join(append(errs, err)...)
		}

		ended += n
		processed += len(records)

		if abandoned != 0 {
			if c.cursor = abandoned; abandoned >= c.upper {
				c.cursor = 0
			}

			return ended, errors.Join(errs...)
		}

		if len(records) < pageSize || records[len(records)-1].ID >= c.upper {
			c.cursor = 0

			return ended, errors.Join(errs...)
		}

		last := records[len(records)-1].ID

		if last <= after {
			c.cursor = after

			return ended, errors.Join(append(errs, fmt.Errorf("session id collector cursor did not advance past %d", after))...)
		}

		after = last

		if processed >= maxRows {
			c.cursor = after

			return ended, errors.Join(errs...)
		}
	}
}

// collectPage ends the sessions of the records which are absent. The abandoned value is the id of the record the pass was
// abandoned at, or zero when it wasn't.
func (c *SessionIDCollector) collectPage(ctx context.Context, records []model.OAuth2SessionID, errs *[]error) (ended, abandoned int, err error) {
	var candidates []model.OAuth2SessionID

	if candidates, abandoned, err = c.absent(ctx, uniqueOAuth2SessionIDs(records), errs); err != nil || len(candidates) == 0 {
		return 0, abandoned, err
	}

	if c.confirm > 0 {
		timer := time.NewTimer(c.confirm)

		select {
		case <-ctx.Done():
			timer.Stop()

			return 0, 0, ctx.Err()
		case <-timer.C:
		}
	}

	var unconfirmed int

	if candidates, unconfirmed, err = c.absent(ctx, candidates, errs); err != nil {
		return 0, 0, err
	}

	// The candidates which weren't confirmed all precede the record the first lookups were abandoned at.
	if unconfirmed != 0 {
		abandoned = unconfirmed
	}

	for _, record := range candidates {
		endedSessions, failures := EndSession(ctx, c.storage, record.Issuer, record.PublicID, NewLogoutCollectorSchedule(c.config, c.clock.Now()), 1)

		*errs = append(*errs, failures...)

		for _, session := range endedSessions {
			logging.Logger().
				WithFields(map[string]any{logging.FieldSessionID: session.SessionID, "clients": len(session.ClientIDs)}).
				Info("OpenID Connect session has ended as the session of the user expired or was removed")
		}

		ended += len(endedSessions)
	}

	return ended, abandoned, nil
}

func uniqueOAuth2SessionIDs(records []model.OAuth2SessionID) (unique []model.OAuth2SessionID) {
	seen := make(map[[2]string]struct{}, len(records))

	for _, record := range records {
		key := [2]string{record.Issuer, record.PublicID}

		if _, ok := seen[key]; ok {
			continue
		}

		seen[key] = struct{}{}

		unique = append(unique, record)
	}

	return unique
}

// absent returns the records whose session is definitively absent, skipping those whose lookup failed. The abandoned
// value is the id of the record the lookups were abandoned at, or zero when they weren't. An error is only returned when
// the context is done.
func (c *SessionIDCollector) absent(ctx context.Context, records []model.OAuth2SessionID, errs *[]error) (absent []model.OAuth2SessionID, abandoned int, err error) {
	var (
		failed, consecutive int
		failure             error
	)

	for _, record := range records {
		var found bool

		if found, err = c.lookup.GetByPublicID(ctx, record.Issuer, record.PublicID); err != nil {
			if ctx.Err() != nil {
				return nil, 0, err
			}

			failure = err
			failed++

			if consecutive++; consecutive == sessionIDCollectionErrorLimit {
				abandoned = record.ID

				break
			}

			continue
		}

		consecutive = 0

		if !found {
			absent = append(absent, record)
		}
	}

	if failed != 0 {
		*errs = append(*errs, fmt.Errorf("error checking if %d sessions still exist: %w", failed, failure))
	}

	return absent, abandoned, nil
}

// GarbageCollection implements the service.GarbageCollectorProvider interface.
func (c *SessionIDCollector) GarbageCollection(ctx context.Context) (err error) {
	_, err = c.Collect(ctx, sessionIDCollectionBatch, sessionIDCollectionLimit)

	return err
}

// GarbageCollectionFrequency implements the service.GarbageCollectorProvider interface. It bounds how long the online
// refresh tokens of a session which ended without the End-User logging out remain usable.
func (c *SessionIDCollector) GarbageCollectionFrequency(_ context.Context) (frequency time.Duration) {
	return sessionIDCollectionFrequency
}
