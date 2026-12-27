// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
)

func oidcLogout(ctx *middlewares.AutheliaCtx, userSession *session.UserSession, pending *model.OAuth2SessionLogout) (ended []model.OAuth2SessionEnded) {
	if ctx.Configuration.IdentityProviders.OIDC == nil {
		return nil
	}

	if !oidcLogoutAuthenticated(userSession) {
		return nil
	}

	provider, err := ctx.GetSessionProvider()
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred obtaining the session provider during logout")

		return nil
	}

	issuer := provider.GetIssuer()

	sid := oidcLogoutEndedSessionID(ctx, issuer, userSession, pending)

	ended, _ = oidcLogoutSession(ctx, issuer, userSession.PublicID)

	if sid != "" {
		if hinted := oidcLogoutEndedSession(ctx, userSession.Username, pending); hinted != nil {
			ended = append(ended, *hinted)
		}
	}

	return ended
}

func oidcLogoutAuthenticated(userSession *session.UserSession) bool {
	return userSession != nil && userSession.Username != "" && userSession.PublicID != ""
}

func oidcLogoutEndedSessionID(ctx *middlewares.AutheliaCtx, issuer string, userSession *session.UserSession, pending *model.OAuth2SessionLogout) (sid string) {
	if pending == nil || pending.SessionID == "" {
		return ""
	}

	record, err := ctx.Providers.StorageProvider.LoadOAuth2SessionIDBySessionID(ctx, issuer, pending.SessionID)

	switch {
	case err != nil:
		ctx.GetLogger().WithError(err).Error("Error occurred loading the session identified by the 'id_token_hint' during logout")

		return ""
	case record == nil:
		return pending.SessionID
	case record.PublicID != userSession.PublicID:
		ctx.GetLogger().Debugf("The session identified by the 'id_token_hint' is not the session of user '%s' which is being logged out instead", userSession.Username)
	}

	return ""
}

func oidcLogoutUsername(ctx *middlewares.AutheliaCtx, subject string) (username string, err error) {
	id, err := uuid.Parse(subject)
	if err != nil {
		return "", nil
	}

	var identifier *model.UserOpaqueIdentifier

	if identifier, err = ctx.Providers.StorageProvider.LoadUserOpaqueIdentifier(ctx, id); err != nil {
		return "", err
	}

	if identifier == nil {
		ctx.GetLogger().Debug("The user of the subject of the 'id_token_hint' could not be determined during logout")

		return "", nil
	}

	return identifier.Username, nil
}

func oidcLogoutSession(ctx *middlewares.AutheliaCtx, issuer, publicID string) (ended []model.OAuth2SessionEnded, ok bool) {
	schedule := oidcLogoutSchedule(ctx)

	var err error

	for range oidcLogoutEndAttempts {
		if ended, err = ctx.Providers.StorageProvider.EndOAuth2Session(ctx, issuer, publicID, schedule); err == nil {
			break
		}
	}

	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred ending the OpenID Connect sessions during logout: they'll be ended once it's determined the session no longer exists")

		return nil, false
	}

	sids := make([]string, 0, len(ended))

	for _, session := range ended {
		sids = append(sids, session.SessionID)

		oidcLogoutRevoke(ctx, session.SessionID, true)
	}

	oidcBackChannelLogoutDeliver(ctx, sids)

	return ended, true
}

func oidcLogoutOtherSessions(ctx *middlewares.AutheliaCtx, username, publicID string) (ok bool) {
	if ctx.Configuration.IdentityProviders.OIDC == nil {
		return true
	}

	records, err := ctx.Providers.StorageProvider.LoadOAuth2SessionIDsByUsername(ctx, username)
	if err != nil {
		ctx.GetLogger().WithError(err).Errorf("Error occurred loading the OpenID Connect sessions of user '%s' to end them: they'll be ended once it's determined the sessions no longer exist", username)

		return false
	}

	type identity struct{ issuer, publicID string }

	seen := map[identity]struct{}{}

	ok = true

	for _, record := range records {
		id := identity{issuer: record.Issuer, publicID: record.PublicID}

		if _, done := seen[id]; done || record.PublicID == publicID {
			continue
		}

		seen[id] = struct{}{}

		if _, ended := oidcLogoutSession(ctx, record.Issuer, record.PublicID); !ended {
			ok = false
		}
	}

	return ok
}

func oidcLogoutRevokeUser(ctx *middlewares.AutheliaCtx, username string) (ok bool) {
	if ctx.Configuration.IdentityProviders.OIDC == nil {
		return true
	}

	var err error

	for range oidcLogoutEndAttempts {
		if err = ctx.Providers.StorageProvider.RevokeOAuth2TokenSessionsByUsername(ctx, username); err == nil {
			return true
		}
	}

	ctx.GetLogger().WithError(err).Errorf("Error occurred revoking the refresh tokens and access tokens of user '%s': their access tokens and offline refresh tokens remain usable until they expire", username)

	return false
}

func oidcLogoutEndedSession(ctx *middlewares.AutheliaCtx, username string, pending *model.OAuth2SessionLogout) (ended *model.OAuth2SessionEnded) {
	actual, err := oidcLogoutUsername(ctx, pending.Subject)
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred determining the user of the ended session identified by the 'id_token_hint' during logout: it's skipped")

		return nil
	}

	if !strings.EqualFold(actual, username) {
		ctx.GetLogger().Debugf("The ended session identified by the 'id_token_hint' was skipped during logout: it doesn't belong to user '%s'", username)

		return nil
	}

	if pending.ClientID != "" {
		ended = &model.OAuth2SessionEnded{SessionID: pending.SessionID, ClientIDs: []string{pending.ClientID}}
	}

	schedule := oidcLogoutSchedule(ctx)

	for range oidcLogoutEndAttempts {
		if err = ctx.Providers.StorageProvider.SaveOAuth2SessionLogoutTask(ctx, schedule.RevokeTask(pending.SessionID)); err == nil {
			break
		}
	}

	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred ending the OpenID Connect session identified by the 'id_token_hint' during logout")
	}

	oidcLogoutRevoke(ctx, pending.SessionID, err == nil)

	if schedule.BackChannel != nil && pending.ClientID != "" {
		var issuer *url.URL

		if issuer, err = ctx.IssuerURL(); err != nil {
			ctx.GetLogger().WithError(err).Errorf("Error occurred scheduling the Back-Channel Logout request for user '%s' on client with id '%s': could not determine the issuer", username, pending.ClientID)

			return ended
		}

		if err = ctx.Providers.StorageProvider.SaveOAuth2SessionLogoutTask(ctx, schedule.BackChannelTask(pending.SessionID, pending.ClientID, pending.Subject, issuer.String())); err != nil {
			ctx.GetLogger().WithError(err).Errorf("Error occurred scheduling the Back-Channel Logout request for user '%s' on client with id '%s'", username, pending.ClientID)

			return ended
		}

		oidcBackChannelLogoutDeliver(ctx, []string{pending.SessionID})
	}

	return ended
}

func oidcLogoutRevoke(ctx *middlewares.AutheliaCtx, sid string, recorded bool) {
	err := ctx.Providers.StorageProvider.RevokeOAuth2RefreshTokenSessionsBySessionID(ctx, sid)

	switch {
	case err == nil:
		return
	case recorded:
		ctx.GetLogger().WithError(err).Error("Error occurred revoking the refresh tokens of an ended OpenID Connect session during logout: they'll be revoked shortly")
	default:
		ctx.GetLogger().WithError(err).Errorf("Error occurred revoking the refresh tokens of an ended OpenID Connect session during logout: they won't be revoked as the end of the session with id '%s' could not be recorded, and its online refresh tokens remain usable until they expire", sid)
	}
}

const oidcLogoutEndAttempts = 3

var (
	errLogoutHintAnotherSession = errors.New("the 'id_token_hint' identifies a session other than the one which is logged in")
	errLogoutHintAnotherUser    = errors.New("the 'id_token_hint' was not issued to the currently authenticated End-User")
)

func oidcLogoutValidate(ctx *middlewares.AutheliaCtx, userSession *session.UserSession, pending *model.OAuth2SessionLogout) (err error) {
	if !oidcLogoutAuthenticated(userSession) {
		return nil
	}

	if pending.SessionID != "" {
		var provider session.Strategy

		if provider, err = ctx.GetSessionProvider(); err != nil {
			return fmt.Errorf("error obtaining the session provider: %w", err)
		}

		var record *model.OAuth2SessionID

		if record, err = ctx.Providers.StorageProvider.LoadOAuth2SessionIDBySessionID(ctx, provider.GetIssuer(), pending.SessionID); err != nil {
			return fmt.Errorf("error loading the session identified by the 'id_token_hint': %w", err)
		}

		if record != nil {
			if record.PublicID == userSession.PublicID {
				return nil
			}

			var exists bool

			if exists, err = provider.Exists(ctx, record.PublicID); err != nil {
				return fmt.Errorf("error checking the session identified by the 'id_token_hint' exists: %w", err)
			}

			if exists {
				return errLogoutHintAnotherSession
			}
		}
	}

	if pending.Subject == "" {
		return nil
	}

	var username string

	if username, err = oidcLogoutUsername(ctx, pending.Subject); err != nil {
		return fmt.Errorf("error determining the user of the subject of the 'id_token_hint': %w", err)
	}

	if !strings.EqualFold(username, userSession.Username) {
		return errLogoutHintAnotherUser
	}

	return nil
}
