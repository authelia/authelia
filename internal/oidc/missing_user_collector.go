// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/model"
)

const (
	missingUserCollectionFrequency = 5 * time.Minute

	// missingUserRevokeChecks is how many checks in a row a user must be missing before their refresh tokens granted
	// offline access and access tokens are revoked, as unlike their sessions the user can't restore the refresh tokens
	// by signing in again.
	missingUserRevokeChecks = 3

	// missingUserErrorLimit is how many lookups in a row may fail before a pass is abandoned.
	missingUserErrorLimit = 3

	// missingUserAllMinimum is how many users must be missing, with none being found, for it to be treated as a problem
	// with the backend rather than the users being removed, in which case only their sessions are ended.
	missingUserAllMinimum = 3
)

// MissingUserStorage is the storage this collector needs to enumerate users and end what was issued to them.
type MissingUserStorage interface {
	LoadOAuth2Usernames(ctx context.Context) (usernames []string, err error)
	LoadOAuth2SessionIDsByUsername(ctx context.Context, username string) (records []model.OAuth2SessionID, err error)
	EndOAuth2Session(ctx context.Context, issuer, publicID string, schedule model.OAuth2SessionLogoutTaskSchedule) (ended []model.OAuth2SessionEnded, err error)
	RevokeOAuth2RefreshTokenSessionsBySessionID(ctx context.Context, sid string) (err error)
	RevokeOAuth2TokenSessionsByUsername(ctx context.Context, username string) (err error)
}

// MissingUserLookup retrieves a user from the authentication backend. The authentication.ErrUserNotFound error is the
// only one which means the user is missing, which includes a user which is disabled.
type MissingUserLookup interface {
	GetDetails(username string) (details *authentication.UserDetails, err error)
}

// MissingUserSessions destroys the sessions of a user.
type MissingUserSessions interface {
	DestroyByUsername(ctx context.Context, username string, exclude ...string) (err error)
}

// NewMissingUserCollector returns a new *MissingUserCollector.
func NewMissingUserCollector(config *schema.IdentityProvidersOpenIDConnect, storage MissingUserStorage, users MissingUserLookup, sessions MissingUserSessions, clock clock.Provider) *MissingUserCollector {
	return &MissingUserCollector{config: config, storage: storage, users: users, sessions: sessions, clock: clock, missing: map[string]int{}}
}

// MissingUserCollector ends what was issued to users who were disabled in or removed from the authentication backend,
// which otherwise only happens to a session the next time it's used. A refresh token granted offline access is refused
// while the user is missing, but unless it's revoked it can be used again once they're enabled.
//
// The sessions of a user are ended the first time they're missing. The refresh tokens granted offline access and the
// access tokens are only revoked once the user has been missing for several checks in a row. A backend which can't answer is never read as a
// user being missing, so it neither counts as a check nor resets the count.
type MissingUserCollector struct {
	config   *schema.IdentityProvidersOpenIDConnect
	storage  MissingUserStorage
	users    MissingUserLookup
	sessions MissingUserSessions
	clock    clock.Provider

	// missing is how many checks in a row each user has been missing. It isn't persisted, so the count starts again when
	// Authelia restarts.
	missing map[string]int
}

// GarbageCollection implements the service.GarbageCollectorProvider interface.
func (c *MissingUserCollector) GarbageCollection(ctx context.Context) (err error) {
	return c.Collect(ctx)
}

// GarbageCollectionFrequency implements the service.GarbageCollectorProvider interface.
func (c *MissingUserCollector) GarbageCollectionFrequency(_ context.Context) (frequency time.Duration) {
	return missingUserCollectionFrequency
}

// Collect performs a single check of every user who has an OpenID Connect session or a usable refresh token, and of
// every user who was missing in the previous check.
func (c *MissingUserCollector) Collect(ctx context.Context) (err error) {
	usernames, err := c.storage.LoadOAuth2Usernames(ctx)
	if err != nil {
		return err
	}

	usernames = c.track(usernames)

	missing, found, err := c.check(ctx, usernames)

	errs := []error{err}

	// Without a user being found the backend may be answering but be misconfigured, such as with an incorrect filter.
	suspect := found == 0 && len(missing) >= missingUserAllMinimum

	if suspect {
		logging.Logger().WithField("users", len(missing)).
			Warn("None of the users with OpenID Connect sessions were found in the authentication backend: their access tokens and offline refresh tokens are retained as this may be a problem with the authentication backend")
	}

	for _, username := range missing {
		if err = c.end(ctx, username); err != nil {
			errs = append(errs, err)
		}

		if suspect || c.missing[username] < missingUserRevokeChecks {
			continue
		}

		if err = c.storage.RevokeOAuth2TokenSessionsByUsername(ctx, username); err != nil {
			errs = append(errs, fmt.Errorf("error revoking the tokens of missing user '%s': %w", username, err))

			continue
		}

		delete(c.missing, username)

		logging.Logger().WithField(logging.FieldUsername, username).
			Info("The refresh tokens and access tokens of a user who is disabled in or missing from the authentication backend have been revoked")
	}

	return errors.Join(errs...)
}

// track returns the users to check, which includes the users being counted as missing. Ending the sessions of a user can
// leave them with only access tokens, in which case the storage no longer returns them but their access tokens haven't
// been revoked yet. A user who reached the count without being revoked is only checked while the storage returns them.
func (c *MissingUserCollector) track(usernames []string) []string {
	current := make(map[string]struct{}, len(usernames))

	for _, username := range usernames {
		current[username] = struct{}{}
	}

	for _, username := range slices.Sorted(maps.Keys(c.missing)) {
		if _, ok := current[username]; ok {
			continue
		}

		if c.missing[username] >= missingUserRevokeChecks {
			delete(c.missing, username)

			continue
		}

		usernames = append(usernames, username)
	}

	return usernames
}

func (c *MissingUserCollector) check(ctx context.Context, usernames []string) (missing []string, found int, err error) {
	var failed int

	for _, username := range usernames {
		if err = ctx.Err(); err != nil {
			return missing, found, err
		}

		switch _, err = c.users.GetDetails(username); {
		case err == nil:
			failed = 0
			found++

			delete(c.missing, username)
		case errors.Is(err, authentication.ErrUserNotFound):
			failed = 0
			c.missing[username]++

			missing = append(missing, username)
		default:
			if failed++; failed >= missingUserErrorLimit {
				return missing, found, fmt.Errorf("error checking if users are missing from the authentication backend: %w", err)
			}
		}
	}

	return missing, found, nil
}

func (c *MissingUserCollector) end(ctx context.Context, username string) (err error) {
	var errs []error

	if err = c.sessions.DestroyByUsername(ctx, username); err != nil {
		errs = append(errs, fmt.Errorf("error destroying the sessions of missing user '%s': %w", username, err))
	}

	records, err := c.storage.LoadOAuth2SessionIDsByUsername(ctx, username)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}

	var ended int

	for _, record := range uniqueOAuth2SessionIDs(records) {
		now := c.clock.Now()

		schedule := NewLogoutRevokeSchedule(c.config, now)
		schedule.BackChannel = NewLogoutBackChannelSchedule(now)
		schedule.BackChannel.NextAttemptAt = now

		sessions, err := c.storage.EndOAuth2Session(ctx, record.Issuer, record.PublicID, schedule)
		if err != nil {
			errs = append(errs, err)

			continue
		}

		for _, session := range sessions {
			if err = c.storage.RevokeOAuth2RefreshTokenSessionsBySessionID(ctx, session.SessionID); err != nil {
				errs = append(errs, err)
			}
		}

		ended += len(sessions)
	}

	if c.missing[username] == 1 || ended > 0 {
		logging.Logger().WithFields(map[string]any{logging.FieldUsername: username, "openid_connect_sessions": ended}).
			Info("The sessions of a user who is disabled in or missing from the authentication backend have been ended")
	}

	return errors.Join(errs...)
}
