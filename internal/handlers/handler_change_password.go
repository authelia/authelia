// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"time"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/regulation"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/templates"
)

// ChangePasswordPOST handles the change password request. The old password check is regulated and every
// unsuccessful request is delayed using the provided delayer.
func ChangePasswordPOST(delayer middlewares.Delayer) middlewares.RequestHandler {
	return func(ctx *middlewares.AutheliaCtx) {
		var successful bool

		requestTime := time.Now()

		if delayer != nil {
			defer delayer.Delay(ctx, requestTime, &successful)
		}

		handleChangePasswordPOST(ctx, &successful)
	}
}

func handleChangePasswordPOST(ctx *middlewares.AutheliaCtx, successful *bool) {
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

	if !handleChangePasswordAttempt(ctx, username, requestBody) {
		return
	}

	*successful = true

	ctx.GetLogger().
		WithFields(map[string]any{"username": username}).
		Debug("User has changed their password")

	recordUserPasswordChanged(ctx, username)

	if err = middlewares.RevokeAdminElevation(ctx, &userSession); err != nil {
		ctx.GetLogger().WithError(err).WithFields(map[string]any{"username": username}).Error("Error occurred revoking the administrator session elevation after the password change")
	}

	// The password has changed whether or not the session is saved, so the user is still notified of it. The failure
	// is reported once the notification has been attempted.
	failed := !handleChangePasswordSession(ctx, provider, &userSession, username)

	complete := true

	if !failed {
		complete = logoutOtherSessions(ctx, username, userSession.PublicID, logoutTriggerPasswordChange, oidc.NewLogoutScope(oidc.LogoutEventPasswordChange, oidc.LogoutFacts{Everywhere: requestBody.LogoutEverywhere}))
	}

	handleChangePasswordNotify(ctx, username, failed)

	if !complete {
		ctx.SetStatusCode(http.StatusMultiStatus)
		ctx.SetJSONWarning(messageIncompletePasswordChangeLogout)
	}
}

func handleChangePasswordNotify(ctx *middlewares.AutheliaCtx, username string, failed bool) {
	userInfo, err := ctx.Providers.UserProvider.GetDetails(username)
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred retrieving user details")

		subject := events.Subject{Username: username}

		ctx.EmitEvent(events.NewEvent(&events.DataUserPassword{
			Type:         events.TypeUserPasswordChanged,
			Subject:      subject,
			Actor:        events.NewActorUser(subject, ctx.RemoteIP().String()),
			Notification: ctx.NewNotification(err, "Password changed successfully", nil, nil),
		}))

		replyPasswordModified(ctx, failed)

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

	var addresses []mail.Address

	notified := len(userInfo.Emails) != 0

	if !notified {
		err = fmt.Errorf("user has no email address configured")

		ctx.GetLogger().WithFields(map[string]any{"username": username}).
			Debug("user has no email address configured")
	} else {
		addresses = userInfo.Addresses()

		ctx.GetLogger().WithFields(map[string]any{
			"username": username,
			"email":    addresses[0].String(),
		}).
			Debug("Sending an email to inform user that their password has changed.")

		err = ctx.Providers.Notifier.Send(ctx, addresses[0], "Password changed successfully", ctx.Providers.Templates.GetEventEmailTemplate(), data)
	}

	subject := subjectFromDetails(username, userInfo)

	ctx.EmitEvent(events.NewEvent(&events.DataUserPassword{
		Type:    events.TypeUserPasswordChanged,
		Subject: subject,
		Actor:   events.NewActorUser(subject, ctx.RemoteIP().String()),
		Notification: ctx.NewNotification(err, data.Title, recipientsFromDetails(username, userInfo), &events.NotificationValues{
			BodyPrefix: data.BodyPrefix,
			BodyEvent:  data.BodyEvent,
			BodySuffix: data.BodySuffix,
			Details:    data.Details,
		}),
	}))

	if !notified {
		replyPasswordModified(ctx, failed)

		return
	}

	if err != nil {
		ctx.GetLogger().WithError(err).
			WithFields(map[string]any{
				"username": username,
				"email":    addresses[0].String(),
			}).
			Debug("Unable to notify user of password change")
		replyPasswordModified(ctx, failed)

		return
	}

	if failed {
		replyPasswordModified(ctx, failed)
	}
}

func handleChangePasswordSession(ctx *middlewares.AutheliaCtx, provider session.Strategy, userSession *session.UserSession, username string) (ok bool) {
	var err error

	if userSession.IsPasswordChangeRequired() {
		if err = completePasswordChangeRequired(ctx, provider, username); err != nil {
			ctx.GetLogger().WithError(err).
				WithFields(map[string]any{"username": username}).
				Error("Unable to complete the required password change for user")

			return false
		}

		return true
	}

	handleClearPasswordChangeRequired(ctx, username)

	if err = provider.Save(ctx, userSession); err != nil {
		ctx.GetLogger().WithError(err).
			WithFields(map[string]any{"username": username}).
			Error("Unable to update password change state")

		return false
	}

	return true
}

func handleChangePasswordAttempt(ctx *middlewares.AutheliaCtx, username string, requestBody changePasswordRequestBody) (ok bool) {
	var (
		ban     regulation.BanType
		expires *time.Time
		err     error
	)

	if ban, _, expires, err = ctx.Providers.Regulator.BanCheck(ctx, username); err != nil {
		if errors.Is(err, regulation.ErrUserIsBanned) {
			doMarkAuthenticationAttempt(ctx, false, regulation.NewBan(ban, username, expires), regulation.AuthType1FA, nil)

			ctx.SetJSONError(messageIncorrectPassword)
			ctx.SetStatusCode(http.StatusUnauthorized)

			return false
		}

		ctx.GetLogger().WithError(err).Errorf(logFmtErrRegulationFail, regulation.AuthType1FA, username)
		ctx.SetJSONError(messageIncorrectPassword)
		ctx.SetStatusCode(http.StatusUnauthorized)

		return false
	}

	if err = validatePasswordLength(requestBody.OldPassword); err != nil {
		err = fmt.Errorf("%w: %w", authentication.ErrIncorrectPassword, err)
	} else {
		err = ctx.Providers.UserProvider.ChangePassword(username, requestBody.OldPassword, requestBody.NewPassword)
	}

	if err != nil {
		if errors.Is(err, authentication.ErrIncorrectPassword) || errors.Is(err, authentication.ErrAuthenticationFailed) {
			doMarkAuthenticationAttempt(ctx, false, regulation.NewBan(regulation.BanTypeNone, username, nil), regulation.AuthType1FA, err)
		}

		handleChangePasswordError(ctx, username, err)

		return false
	}

	doMarkAuthenticationAttempt(ctx, true, regulation.NewBan(regulation.BanTypeNone, username, nil), regulation.AuthType1FA, nil)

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
