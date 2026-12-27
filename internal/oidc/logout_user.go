// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"context"
	"slices"

	"github.com/authelia/authelia/v4/internal/model"
)

// EndSessionStorage is the storage needed to end an OpenID Connect session.
type EndSessionStorage interface {
	EndOAuth2Session(ctx context.Context, issuer, publicID string, schedule model.OAuth2SessionLogoutTaskSchedule) (ended []model.OAuth2SessionEnded, err error)
	RevokeOAuth2RefreshTokenSessionsBySessionID(ctx context.Context, sid string) (err error)
}

// UserLogoutAttempts is how many times each change is attempted when nothing else attempts it again soon.
const UserLogoutAttempts = 3

// UserLogoutStorage is the storage needed to end every OpenID Connect session of a user.
type UserLogoutStorage interface {
	EndSessionStorage

	LoadOAuth2SessionIDsByUsername(ctx context.Context, username string) (records []model.OAuth2SessionID, err error)
	RevokeOAuth2SessionsByUsername(ctx context.Context, username string) (err error)
}

// UserLogoutSessions destroys the sessions of a user.
type UserLogoutSessions interface {
	DestroyByUsername(ctx context.Context, username string, exclude ...string) (err error)
}

// EndSessionStep is a step of ending the OpenID Connect sessions of a user.
type EndSessionStep int

const (
	// EndSessionStepLoad is loading the OpenID Connect sessions of the user.
	EndSessionStepLoad EndSessionStep = iota

	// EndSessionStepEnd is recording that the OpenID Connect sessions of a session have ended.
	EndSessionStepEnd

	// EndSessionStepRevoke is revoking the online refresh tokens of an ended OpenID Connect session. This is performed
	// again by the LogoutTaskCollector, so the session has still ended when it fails.
	EndSessionStepRevoke
)

// EndSessionError is a failure of an EndSessionStep.
type EndSessionError struct {
	Step EndSessionStep
	Err  error
}

// Error implements the builtin error interface.
func (e *EndSessionError) Error() string {
	return e.Err.Error()
}

// Unwrap returns the underlying error.
func (e *EndSessionError) Unwrap() error {
	return e.Err
}

// EndSession ends the OpenID Connect sessions of the session with the public identifier, and revokes the online refresh
// tokens which were issued to them. Ending them is attempted up to the number of attempts. The refresh tokens granted
// offline access are retained. Every failure is an *EndSessionError.
func EndSession(ctx context.Context, storage EndSessionStorage, issuer, publicID string, schedule model.OAuth2SessionLogoutTaskSchedule, attempts int) (ended []model.OAuth2SessionEnded, errs []error) {
	var err error

	for range attempts {
		if ended, err = storage.EndOAuth2Session(ctx, issuer, publicID, schedule); err == nil {
			break
		}
	}

	if err != nil {
		return nil, []error{&EndSessionError{Step: EndSessionStepEnd, Err: err}}
	}

	for _, session := range ended {
		if err = storage.RevokeOAuth2RefreshTokenSessionsBySessionID(ctx, session.SessionID); err != nil {
			errs = append(errs, &EndSessionError{Step: EndSessionStepRevoke, Err: err})
		}
	}

	return ended, errs
}

// UserLogout ends the sessions of a user.
type UserLogout struct {
	Storage  UserLogoutStorage
	Sessions UserLogoutSessions

	// OpenIDConnect is false when there are no OpenID Connect sessions or tokens to end.
	OpenIDConnect bool

	// Attempts is how many times ending an OpenID Connect session and revoking the tokens of the user are attempted.
	Attempts int

	// Schedule returns the schedule of the tasks created for an OpenID Connect session which ends now.
	Schedule func() model.OAuth2SessionLogoutTaskSchedule

	// Deliver is an optional function which delivers the Logout Tokens of the ended OpenID Connect sessions rather than
	// leaving them to the LogoutTaskCollector.
	Deliver func(ended []model.OAuth2SessionEnded)
}

// UserLogoutResult is the outcome of a UserLogout. Every step is attempted regardless of the outcome of the others.
type UserLogoutResult struct {
	// Sessions is the failure to destroy the sessions.
	Sessions error

	// OpenIDConnect is each *EndSessionError which occurred ending the OpenID Connect sessions.
	OpenIDConnect []error

	// Tokens is the failure to revoke the access tokens, refresh tokens, and remembered consent.
	Tokens error

	// Ended is the OpenID Connect sessions which ended.
	Ended []model.OAuth2SessionEnded
}

// Complete returns true when everything which was meant to end has ended.
func (r UserLogoutResult) Complete() bool {
	return r.Sessions == nil && r.Tokens == nil && r.CompleteOpenIDConnect()
}

// CompleteOpenIDConnect returns true when every OpenID Connect session which was meant to end has ended.
func (r UserLogoutResult) CompleteOpenIDConnect() bool {
	return !HasEndSessionError(r.OpenIDConnect, EndSessionStepLoad, EndSessionStepEnd)
}

// HasEndSessionError returns true when one of the errors is an *EndSessionError of one of the steps.
func HasEndSessionError(errs []error, steps ...EndSessionStep) bool {
	return slices.ContainsFunc(errs, func(err error) bool {
		e, ok := err.(*EndSessionError) //nolint:errorlint // These are never wrapped.

		return ok && slices.Contains(steps, e.Step)
	})
}

// End ends what's in the scope for the user, except the sessions with one of the excluded public identifiers. The
// sessions are destroyed first so a client can't join one while its participants are being notified, and the tokens are
// revoked last so those issued until the sessions ended are included.
func (l *UserLogout) End(ctx context.Context, username string, scope LogoutScope, exclude ...string) (result UserLogoutResult) {
	if scope.Sessions {
		result.Sessions = l.Sessions.DestroyByUsername(ctx, username, exclude...)
		result.Ended, result.OpenIDConnect = l.EndSessions(ctx, username, exclude...)
	}

	if scope.Tokens && l.OpenIDConnect {
		for range l.Attempts {
			if result.Tokens = l.Storage.RevokeOAuth2SessionsByUsername(ctx, username); result.Tokens == nil {
				break
			}
		}
	}

	return result
}

// EndSessions ends the OpenID Connect sessions of the user, except those of the sessions with one of the excluded
// public identifiers.
func (l *UserLogout) EndSessions(ctx context.Context, username string, exclude ...string) (ended []model.OAuth2SessionEnded, errs []error) {
	if !l.OpenIDConnect {
		return nil, nil
	}

	records, err := l.Storage.LoadOAuth2SessionIDsByUsername(ctx, username)
	if err != nil {
		return nil, []error{&EndSessionError{Step: EndSessionStepLoad, Err: err}}
	}

	for _, record := range uniqueOAuth2SessionIDs(records) {
		if slices.Contains(exclude, record.PublicID) {
			continue
		}

		e, failures := l.EndSession(ctx, record.Issuer, record.PublicID)

		ended, errs = append(ended, e...), append(errs, failures...)
	}

	return ended, errs
}

// EndSession ends the OpenID Connect sessions of the session with the public identifier.
func (l *UserLogout) EndSession(ctx context.Context, issuer, publicID string) (ended []model.OAuth2SessionEnded, errs []error) {
	ended, errs = EndSession(ctx, l.Storage, issuer, publicID, l.Schedule(), l.Attempts)

	if l.Deliver != nil {
		l.Deliver(ended)
	}

	return ended, errs
}
