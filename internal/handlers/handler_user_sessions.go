// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
)

// UserSessionsLogoutPOST ends every session of the user other than the current session.
func UserSessionsLogoutPOST(ctx *middlewares.AutheliaCtx) {
	var (
		userSession session.UserSession
		err         error
	)

	if userSession, err = ctx.GetSession(); err != nil {
		ctx.GetLogger().WithError(err).Errorf("Error occurred ending the other sessions of the user: %s", errStrUserSessionData)

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if userSession.IsAnonymous() {
		ctx.GetLogger().WithError(errUserAnonymous).Error("Error occurred ending the other sessions of the user")

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	bodyJSON := bodyPOSTUserSessionsLogout{}

	if err = ctx.ParseBody(&bodyJSON); err != nil {
		ctx.GetLogger().WithError(err).Errorf("Error occurred ending the other sessions of user '%s': %s", userSession.Username, errStrReqBodyParse)

		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if !logoutOtherSessions(ctx, userSession.Username, userSession.PublicID, logoutTriggerUser, oidc.NewLogoutScope(oidc.LogoutEventUser, oidc.LogoutFacts{Everywhere: bodyJSON.LogoutEverywhere})) {
		ctx.SetStatusCode(fasthttp.StatusMultiStatus)
		ctx.SetJSONWarning(messageIncompleteUserSessionsLogout)

		return
	}

	ctx.ReplyOK()
}

// logoutOtherSessions ends what's in the scope for the user, except the session with the given public identifier. The
// trigger is what caused the sessions to end, which is recorded in the log.
func logoutOtherSessions(ctx *middlewares.AutheliaCtx, username, publicID, trigger string, scope oidc.LogoutScope) (complete bool) {
	result := newUserLogout(ctx).End(ctx, username, scope, publicID)

	if result.Sessions != nil {
		ctx.GetLogger().WithError(result.Sessions).
			WithFields(map[string]any{"username": username}).
			Error("Some of the other sessions of the user could not be destroyed")
	}

	logoutLogOpenIDConnectErrors(ctx, username, result.OpenIDConnect)
	logoutLogTokensError(ctx, username, result.Tokens)

	if !result.Complete() {
		return false
	}

	ctx.GetLogger().
		WithFields(map[string]any{logging.FieldUsername: username, "trigger": trigger, "everywhere": scope.Tokens}).
		Info("The other sessions of the user have been ended")

	return true
}

func newUserLogout(ctx *middlewares.AutheliaCtx) (logout *oidc.UserLogout) {
	return &oidc.UserLogout{
		Storage:       ctx.Providers.StorageProvider,
		Sessions:      ctx.Providers.Session,
		OpenIDConnect: ctx.Configuration.IdentityProviders.OIDC != nil,
		Attempts:      oidcLogoutEndAttempts,
		Schedule: func() model.OAuth2SessionLogoutTaskSchedule {
			return oidcLogoutSchedule(ctx)
		},
		Deliver: func(ended []model.OAuth2SessionEnded) {
			sids := make([]string, 0, len(ended))

			for _, s := range ended {
				sids = append(sids, s.SessionID)
			}

			oidcBackChannelLogoutDeliver(ctx, sids)
		},
	}
}

func logoutLogOpenIDConnectErrors(ctx *middlewares.AutheliaCtx, username string, errs []error) {
	for _, err := range errs {
		var e *oidc.EndSessionError

		if !errors.As(err, &e) {
			continue
		}

		switch e.Step {
		case oidc.EndSessionStepLoad:
			ctx.GetLogger().WithError(err).Errorf("Error occurred loading the OpenID Connect sessions of user '%s' to end them: they'll be ended once it's determined the sessions no longer exist", username)
		case oidc.EndSessionStepEnd:
			ctx.GetLogger().WithError(err).Error("Error occurred ending the OpenID Connect sessions during logout: they'll be ended once it's determined the session no longer exists")
		case oidc.EndSessionStepRevoke:
			ctx.GetLogger().WithError(err).Error("Error occurred revoking the refresh tokens of an ended OpenID Connect session during logout: they'll be revoked shortly")
		}
	}
}

func logoutLogTokensError(ctx *middlewares.AutheliaCtx, username string, err error) {
	if err == nil {
		return
	}

	ctx.GetLogger().WithError(err).Errorf("Error occurred revoking the refresh tokens, access tokens, and remembered consent of user '%s': their access tokens and offline refresh tokens remain usable until they expire", username)
}
