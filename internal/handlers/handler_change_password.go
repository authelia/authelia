// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/templates"
)

// ChangePasswordPOST handles the change password request.
func ChangePasswordPOST(ctx *middlewares.AutheliaCtx) {
	var (
		userSession session.UserSession
		provider    session.Strategy
		err         error
	)
	if provider, err = ctx.GetSessionProvider(); err != nil {
		ctx.GetLogger().WithError(err).
			Error("Unable to change password for user: error occurred retrieving session provider")
		ctx.SetJSONError(messageUnableToChangePassword)
		ctx.SetStatusCode(http.StatusInternalServerError)

		return
	}

	var current *session.UserSession

	if current, err = provider.Get(ctx); err != nil {
		ctx.GetLogger().WithError(err).
			Error("Unable to change password for user: error occurred retrieving session for user")
		ctx.SetJSONError(messageUnableToChangePassword)
		ctx.SetStatusCode(http.StatusInternalServerError)

		return
	}

	if err = ctx.RegenerateSession(); err != nil {
		ctx.GetLogger().WithError(err).
			Error("Unable to change password for user: failed to regenerate session")
		ctx.SetJSONError(messageUnableToChangePassword)
		ctx.SetStatusCode(http.StatusInternalServerError)

		return
	}

	userSession = *current

	username := userSession.Username

	if userSession.IsPasswordChangeRequired() {
		username = *userSession.PasswordChangeRequiredUsername
	}

	var requestBody changePasswordRequestBody

	if err = ctx.ParseBody(&requestBody); err != nil {
		ctx.GetLogger().WithError(err).
			WithFields(map[string]any{"username": username}).
			Error("Unable to change password for user: unable to parse request body")
		ctx.SetJSONError(messageUnableToChangePassword)
		ctx.SetStatusCode(http.StatusBadRequest)

		return
	}

	if err = validatePasswordLength(requestBody.NewPassword); err == nil {
		err = ctx.Providers.PasswordPolicy.Check(requestBody.NewPassword)
	}

	if err != nil {
		ctx.GetLogger().WithError(err).
			WithFields(map[string]any{"username": username}).
			Debug("Unable to change password for user as their new password was weak or empty")
		ctx.SetJSONError(messagePasswordWeak)
		ctx.SetStatusCode(http.StatusBadRequest)

		return
	}

	if err = validatePasswordLength(requestBody.OldPassword); err != nil {
		handleChangePasswordError(ctx, username, fmt.Errorf("%w: %w", authentication.ErrIncorrectPassword, err))

		return
	}

	if err = ctx.Providers.UserProvider.ChangePassword(username, requestBody.OldPassword, requestBody.NewPassword); err != nil {
		handleChangePasswordError(ctx, username, err)

		return
	}

	ctx.GetLogger().
		WithFields(map[string]any{"username": username}).
		Debug("User has changed their password")

	recordUserPasswordChanged(ctx, username)

	if err = middlewares.RevokeAdminElevation(ctx, &userSession); err != nil {
		ctx.GetLogger().WithError(err).WithFields(map[string]any{"username": username}).Error("Error occurred revoking the administrator session elevation after the password change")
	}

	if !handleChangePasswordSession(ctx, provider, &userSession, username) {
		return
	}

	destroyOtherSessions(ctx, username, userSession.PublicID)

	userInfo, err := ctx.Providers.UserProvider.GetDetails(username)
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred retrieving user details")
		ctx.ReplyOK()

		return
	}

	if len(userInfo.Emails) == 0 {
		ctx.GetLogger().WithFields(map[string]any{"username": username}).
			Debug("user has no email address configured")
		ctx.ReplyOK()

		return
	}

	data := templates.EmailEventValues{
		Title:       "Password changed successfully",
		DisplayName: userInfo.DisplayName,
		RemoteIP:    ctx.RemoteIP().String(),
		Details: map[string]any{
			"Action": "Password Change",
		},
		BodyPrefix: eventEmailActionPasswordModifyPrefix,
		BodyEvent:  eventEmailActionPasswordChange,
		BodySuffix: eventEmailActionPasswordModifySuffix,
	}

	addresses := userInfo.Addresses()

	ctx.GetLogger().WithFields(map[string]any{
		"username": username,
		"email":    addresses[0].String(),
	}).
		Debug("Sending an email to inform user that their password has changed.")

	if err = ctx.Providers.Notifier.Send(ctx, addresses[0], "Password changed successfully", ctx.Providers.Templates.GetEventEmailTemplate(), data); err != nil {
		ctx.GetLogger().WithError(err).
			WithFields(map[string]any{
				"username": username,
				"email":    addresses[0].String(),
			}).
			Debug("Unable to notify user of password change")
		ctx.ReplyOK()

		return
	}
}

func destroyOtherSessions(ctx *middlewares.AutheliaCtx, username, pid string) {
	if err := ctx.Providers.Session.DestroyByUsername(ctx, username, pid); err != nil {
		ctx.GetLogger().WithError(err).
			WithFields(map[string]any{"username": username}).
			Error("User has changed their password but some of their other sessions could not be destroyed")
	}
}

func handleChangePasswordSession(ctx *middlewares.AutheliaCtx, provider session.Strategy, userSession *session.UserSession, username string) (ok bool) {
	var err error

	if userSession.IsPasswordChangeRequired() {
		if err = completePasswordChangeRequired(ctx, provider, username); err != nil {
			ctx.GetLogger().WithError(err).
				WithFields(map[string]any{"username": username}).
				Error("Unable to complete the required password change for user")
			ctx.SetJSONError(messageOperationFailed)

			return false
		}

		return true
	}

	handleClearPasswordChangeRequired(ctx, username)

	if err = provider.Save(ctx, userSession); err != nil {
		ctx.GetLogger().WithError(err).
			WithFields(map[string]any{"username": username}).
			Error("Unable to update password change state")
		ctx.SetJSONError(messageOperationFailed)

		return false
	}

	return true
}

func handleChangePasswordError(ctx *middlewares.AutheliaCtx, username string, err error) {
	switch {
	case errors.Is(err, authentication.ErrIncorrectPassword):
		ctx.GetLogger().WithError(err).
			WithFields(map[string]any{"username": username}).
			Debug("Unable to change password for user as their old password was incorrect")
		ctx.SetJSONError(messageIncorrectPassword)
		ctx.SetStatusCode(http.StatusUnauthorized)
	case errors.Is(err, authentication.ErrPasswordWeak):
		ctx.GetLogger().WithError(err).
			WithFields(map[string]any{"username": username}).
			Debug("Unable to change password for user as their new password was weak or empty")
		ctx.SetJSONError(messagePasswordWeak)
		ctx.SetStatusCode(http.StatusBadRequest)
	case errors.Is(err, authentication.ErrAuthenticationFailed):
		ctx.GetLogger().WithError(err).
			WithFields(map[string]any{"username": username}).
			Error("Unable to change password for user as authentication failed for the user")
		ctx.SetJSONError(messageOperationFailed)
		ctx.SetStatusCode(http.StatusUnauthorized)
	default:
		ctx.GetLogger().WithError(err).
			WithFields(map[string]any{"username": username}).
			Error("Unable to change password for user for an unknown reason")
		ctx.SetJSONError(messageOperationFailed)
		ctx.SetStatusCode(http.StatusInternalServerError)
	}
}
