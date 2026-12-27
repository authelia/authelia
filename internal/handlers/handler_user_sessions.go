// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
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

	if !logoutOtherSessions(ctx, userSession.Username, userSession.PublicID, logoutTriggerUser, bodyJSON.LogoutEverywhere) {
		ctx.SetStatusCode(fasthttp.StatusMultiStatus)
		ctx.SetJSONWarning(messageIncompleteUserSessionsLogout)

		return
	}

	ctx.ReplyOK()
}

// logoutOtherSessions ends every session of the user, including their OpenID Connect sessions, except the session with
// the given public identifier. The access tokens and the refresh tokens granted offline access are only revoked when
// everywhere is true. The trigger is what caused the sessions to end, which is recorded in the log.
func logoutOtherSessions(ctx *middlewares.AutheliaCtx, username, publicID, trigger string, everywhere bool) (complete bool) {
	complete = true

	if err := ctx.Providers.Session.DestroyByUsername(ctx, username, publicID); err != nil {
		ctx.GetLogger().WithError(err).
			WithFields(map[string]any{"username": username}).
			Error("Some of the other sessions of the user could not be destroyed")

		complete = false
	}

	complete = oidcLogoutOtherSessions(ctx, username, publicID) && complete

	if everywhere {
		complete = oidcLogoutRevokeUser(ctx, username) && complete
	}

	if complete {
		ctx.GetLogger().
			WithFields(map[string]any{logging.FieldUsername: username, "trigger": trigger, "everywhere": everywhere}).
			Info("The other sessions of the user have been ended")
	}

	return complete
}
