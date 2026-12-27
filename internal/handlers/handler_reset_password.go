// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/templates"
	"github.com/authelia/authelia/v4/internal/utils"
)

// ResetPasswordDELETE handler for deleting password reset JWT's.
func ResetPasswordDELETE(ctx *middlewares.AutheliaCtx) {
	var (
		issuerURL    *url.URL
		token        *jwt.Token
		verification *model.IdentityVerification
		claims       *model.IdentityVerificationClaim
		ok           bool
		err          error
	)

	body := &bodyRequestPasswordResetDELETE{}

	if err = ctx.ParseBody(body); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred parsing reset password delete body")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if issuerURL, err = ctx.IssuerURL(); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred determining the issuer")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if err = ctx.RegenerateSession(); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred regenerating user session")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	token, err = jwt.ParseWithClaims(body.Token, &model.IdentityVerificationClaim{},
		func(token *jwt.Token) (any, error) {
			return []byte(ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret), nil
		},
		jwt.WithIssuedAt(),
		jwt.WithStrictDecoding(),
		jwt.WithIssuer(issuerURL.String()),
		jwt.WithValidMethods([]string{ctx.Configuration.IdentityValidation.ResetPassword.JWTAlgorithm}),
		ctx.GetClock().GetJWTWithTimeFuncOption(),
	)

	switch {
	case err == nil:
		break
	case errors.Is(err, jwt.ErrTokenMalformed):
		ctx.GetLogger().WithError(err).Error("Error occurred validating the identity verification token as it appears to be malformed, this potentially can occur if you've not copied the full link")
		ctx.SetJSONError(messageOperationFailed)

		return
	case errors.Is(err, jwt.ErrTokenExpired):
		ctx.GetLogger().WithError(err).Error("Error occurred validating the identity verification token validity period as it appears to be expired")
		ctx.SetJSONError(messageOperationFailed)

		return
	case errors.Is(err, jwt.ErrTokenNotValidYet):
		ctx.GetLogger().WithError(err).Error("Error occurred validating the identity verification token validity period as it appears to only be valid in the future")
		ctx.SetJSONError(messageOperationFailed)

		return
	case errors.Is(err, jwt.ErrTokenSignatureInvalid):
		ctx.GetLogger().WithError(err).Error("Error occurred validating the identity verification token signature")
		ctx.SetJSONError(messageOperationFailed)

		return
	default:
		ctx.GetLogger().WithError(err).Error("Error occurred validating the identity verification token")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if claims, ok = token.Claims.(*model.IdentityVerificationClaim); !ok {
		ctx.GetLogger().WithError(fmt.Errorf("failed to map the %T claims to a *model.IdentityVerificationClaim", claims)).Error("Error occurred validating the identity verification token claims")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if verification, err = claims.ToIdentityVerification(); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred validating the identity verification token claims as they appear to be malformed")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if !isPasswordResetAction(verification.Action) {
		ctx.GetLogger().Errorf("Error occurred revoking the identity verification token, the token action '%s' does not match the endpoint action '%s' which is not allowed", claims.Action, ActionResetPassword)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	var full *model.IdentityVerification

	if full, err = ctx.Providers.StorageProvider.LoadIdentityVerification(ctx, verification.JTI.String()); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred looking up identity verification during the revocation phase")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if full.RevokedAt.Valid {
		ctx.GetLogger().Error("Error occurred revoking identity verification token as it's already revoked")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if err = ctx.Providers.StorageProvider.RevokeIdentityVerification(ctx, verification.JTI.String(), model.NewNullIP(ctx.RemoteIP())); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred revoking identity verification when attempting to save the revocation status to the database")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	ctx.ReplyOK()
}

// ResetPasswordPOST handler for resetting passwords.
func ResetPasswordPOST(ctx *middlewares.AutheliaCtx) {
	var (
		userSession session.UserSession
		err         error
	)
	if userSession, err = ctx.GetSession(); err != nil {
		ctx.GetLogger().WithError(err).Error(errStrUserSessionData)
		ctx.SetJSONError(messageUnableToResetPassword)

		return
	}

	if err = ctx.RegenerateSession(); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred regenerating user session")
		ctx.SetJSONError(messageUnableToResetPassword)

		return
	}

	// Those checks unsure that the identity verification process has been initiated and completed successfully
	// otherwise PasswordReset would not be set to true. We can improve the security of this check by making the
	// request expire at some point because here it only expires when the cookie expires.
	if userSession.PasswordResetUsername == nil {
		ctx.GetLogger().Error("Error occurred resetting the password as no identity verification process has been initiated")
		ctx.SetJSONError(messageUnableToResetPassword)

		return
	}

	username := *userSession.PasswordResetUsername

	if isPasswordResetGrantRefused(ctx, &userSession) {
		ctx.SetJSONError(messageUnableToResetPassword)

		return
	}

	var requestBody resetPasswordStep2RequestBody

	if err = ctx.ParseBody(&requestBody); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred parsing the reset password request body")
		ctx.SetJSONError(messageUnableToResetPassword)

		return
	}

	if err = validatePasswordLength(requestBody.Password); err == nil {
		err = ctx.Providers.PasswordPolicy.Check(requestBody.Password)
	}

	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred checking the new password against the password policy")
		ctx.SetJSONError(messagePasswordWeak)

		ctxLogEventPasswordResetFailure(ctx, username, eventEmailReasonPasswordPolicy)

		return
	}

	if err = ctx.Providers.UserProvider.UpdatePassword(username, requestBody.Password); err != nil {
		switch {
		case utils.IsStringInSliceContains(err.Error(), ldapPasswordComplexityCodes),
			utils.IsStringInSliceContains(err.Error(), ldapPasswordComplexityErrors):
			ctx.GetLogger().WithError(err).Error("Error occurred updating the user password as it does not meet the complexity requirements of the backend")
			ctx.SetJSONError(messagePasswordBackendComplexity)
		default:
			ctx.GetLogger().WithError(err).Error("Error occurred updating the user password")
			ctx.SetJSONError(messageUnableToResetPassword)
		}

		ctxLogEventPasswordResetFailure(ctx, username, passwordResetFailureReason(err))

		return
	}

	ctx.GetLogger().Debugf("Password of user %s has been reset", username)

	recordResetPasswordChanged(ctx, username)
	handleClearPasswordChangeRequired(ctx, username)

	userSession.PasswordResetUsername = nil
	userSession.PasswordResetAction = ""

	if err = middlewares.RevokeAdminElevation(ctx, &userSession); err != nil {
		ctx.GetLogger().WithError(err).WithFields(map[string]any{"username": username}).Error("Error occurred revoking the administrator session elevation after the password reset")
	}

	if err = ctx.SaveSession(&userSession); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred saving the session while updating the password reset state")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	complete, revoked := handleResetPasswordLogout(ctx, username, userSession.PublicID)

	handleResetPasswordNotify(ctx, username)

	switch {
	case !complete:
		ctx.SetStatusCode(fasthttp.StatusMultiStatus)
		ctx.SetJSONWarning(messageIncompletePasswordResetLogout)

		return
	case !revoked:
		ctx.SetStatusCode(fasthttp.StatusMultiStatus)
		ctx.SetJSONWarning(messagePasswordResetOfflineRetained)

		return
	}

	ctx.ReplyOK()
}

// handleResetPasswordLogout ends the other sessions of the user, unless the user would have to perform second factor
// authentication to end them from the settings. A reset only proves access to the mailbox of the user, so ending them
// regardless would let somebody with nothing else sign the user out in spite of that requirement.
//
// The access tokens and the refresh tokens granted offline access are only revoked when the user has no second factor
// method, otherwise the user must ask for it after they sign in. The value of revoked is false when they were retained.
func handleResetPasswordLogout(ctx *middlewares.AutheliaCtx, username, publicID string) (complete, revoked bool) {
	has, err := handleResetPasswordHasSecondFactor(ctx, username)

	scope := oidc.NewLogoutScope(oidc.LogoutEventPasswordReset, oidc.LogoutFacts{
		SecondFactor:         has,
		SecondFactorRequired: ctx.Configuration.IdentityValidation.ElevatedSession.RequireSecondFactor,
	})

	switch {
	case !scope.Sessions && err != nil:
		ctx.GetLogger().WithError(err).WithFields(map[string]any{"username": username}).Error("Error occurred determining if second factor authentication is required to end the other sessions of the user after the password reset, they were not ended")

		return false, false
	case !scope.Sessions:
		ctx.GetLogger().WithFields(map[string]any{"username": username}).Info("The other sessions of the user were not ended after the password reset as the user must perform second factor authentication to end them")

		return false, false
	case err != nil:
		ctx.GetLogger().WithError(err).WithFields(map[string]any{"username": username}).Error("Error occurred determining if the user has a second factor method after the password reset, the access tokens and the refresh tokens granted offline access were not revoked")
	}

	return logoutOtherSessions(ctx, username, publicID, logoutTriggerPasswordReset, scope), scope.Tokens
}

// handleResetPasswordHasSecondFactor returns true when the user has a second factor method, or when it can't be
// determined. It's only looked up when it decides what a password reset ends.
func handleResetPasswordHasSecondFactor(ctx *middlewares.AutheliaCtx, username string) (has bool, err error) {
	// The same check decides if the user must perform second factor authentication to end them from the settings.
	if ctx.Configuration.IdentityValidation.ElevatedSession.RequireSecondFactor {
		return middlewares.IsElevationSecondFactorRequired(ctx, username)
	}

	// There are no tokens to retain without OpenID Connect 1.0.
	if ctx.Configuration.IdentityProviders.OIDC == nil {
		return false, nil
	}

	info, err := ctx.Providers.StorageProvider.LoadUserInfo(ctx, username)
	if err != nil {
		return true, err
	}

	return info.HasTOTP || info.HasWebAuthn || info.HasDuo, nil
}

func handleResetPasswordNotify(ctx *middlewares.AutheliaCtx, username string) {
	userInfo, err := ctx.Providers.UserProvider.GetDetails(username)
	if err != nil {
		ctx.GetLogger().WithError(err).WithFields(map[string]any{"username": username}).Error("Error occurred retrieving user details")

		return
	}

	if len(userInfo.Emails) == 0 {
		ctx.GetLogger().WithFields(map[string]any{"username": username}).Error("Error occurred retrieving user details: user has no email address configured")

		return
	}

	data := templates.EmailEventValues{
		Title:       "Password changed successfully",
		DisplayName: userInfo.DisplayName,
		RemoteIP:    ctx.RemoteIP().String(),
		Details: map[string]any{
			"Action": "Password Reset",
		},
		BodyPrefix: eventEmailActionPasswordModifyPrefix,
		BodyEvent:  eventEmailActionPasswordReset,
		BodySuffix: eventEmailActionPasswordModifySuffix,
	}

	addresses := userInfo.Addresses()

	ctx.GetLogger().Debugf("Sending an email to user %s (%s) to inform that the password has changed.",
		username, addresses[0].String())

	if err = ctx.Providers.Notifier.Send(ctx, addresses[0], "Password changed successfully", ctx.Providers.Templates.GetEventEmailTemplate(), data); err != nil {
		ctx.GetLogger().Error(err)
	}
}

func isPasswordResetGrantRefused(ctx *middlewares.AutheliaCtx, userSession *session.UserSession) (refused bool) {
	action := userSession.PasswordResetAction

	if action == "" {
		action = ActionResetPassword
	}

	reason := passwordResetActionRefusal(&ctx.Configuration, action)

	if reason == "" {
		return false
	}

	ctx.GetLogger().Errorf("Error occurred resetting the password as the identity verification token action '%s' is not allowed as %s", action, reason)

	userSession.PasswordResetUsername = nil
	userSession.PasswordResetAction = ""

	if err := ctx.SaveSession(userSession); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred saving the session while clearing the password reset state")
	}

	return true
}

func isPasswordResetAction(action string) bool {
	return action == ActionResetPassword || action == ActionAdminResetPassword
}

func identityRetrieverFromStorage(ctx *middlewares.AutheliaCtx) (*session.Identity, error) {
	var requestBody resetPasswordStep1RequestBody

	err := json.Unmarshal(ctx.PostBody(), &requestBody)
	if err != nil {
		return nil, err
	}

	details, err := ctx.Providers.UserProvider.GetDetails(requestBody.Username)
	if err != nil {
		return nil, err
	}

	if len(details.Emails) == 0 {
		return nil, fmt.Errorf("user %s has no email address configured", requestBody.Username)
	}

	return &session.Identity{
		Username:    details.Username,
		DisplayName: details.DisplayName,
		Email:       details.Emails[0],
	}, nil
}

// ResetPasswordIdentityStart is the handler for initiating the identity validation for resetting a password.
// We need to ensure the attacker cannot perform user enumeration by always replying with 200 whatever what happens in backend.
var ResetPasswordIdentityStart = middlewares.IdentityVerificationStart(middlewares.IdentityVerificationStartArgs{
	MailTitle:               "Reset your password",
	MailButtonContent:       "Reset",
	MailButtonRevokeContent: "Revoke",
	TargetEndpoint:          "/reset-password/step2",
	RevokeEndpoint:          "/revoke/reset-password",
	ActionClaim:             ActionResetPassword,
	IdentityRetrieverFunc:   identityRetrieverFromStorage,
}, middlewares.NewTimingAttackDelay(10, time.Millisecond*500))

func resetPasswordIdentityVerificationFinish(ctx *middlewares.AutheliaCtx, username, action string) {
	var (
		userSession session.UserSession
		err         error
	)

	ctx.ReplyOK()

	if userSession, err = ctx.GetSession(); err != nil {
		ctx.GetLogger().WithError(err).Errorf("Unable to get session to enable password reset in session for user '%s'", userSession.Username)

		return
	}

	userSession.PasswordResetUsername = &username
	userSession.PasswordResetAction = action

	if err = ctx.SaveSession(&userSession); err != nil {
		ctx.GetLogger().WithError(err).Errorf("Unable to enable password reset in session for user '%s'", userSession.Username)
	}
}

// ResetPasswordIdentityFinish the handler for finishing the identity validation. It accepts a self-service token while
// the self-service password reset is enabled and an administrator token while user management is enabled.
var ResetPasswordIdentityFinish = middlewares.IdentityVerificationFinish(
	middlewares.IdentityVerificationFinishArgs{IsActionValidFunc: isPasswordResetActionValid}, resetPasswordIdentityVerificationFinish)

func isPasswordResetActionValid(ctx *middlewares.AutheliaCtx, action string) bool {
	if reason := passwordResetActionRefusal(&ctx.Configuration, action); reason != "" {
		ctx.GetLogger().Errorf("Error occurred handling the password reset identity verification token, the token action '%s' is not allowed as %s", action, reason)

		return false
	}

	return true
}

func passwordResetActionRefusal(config *schema.Configuration, action string) (reason string) {
	switch action {
	case ActionResetPassword:
		if !middlewares.IsPasswordResetSelfServiceEnabled(config) {
			return "the self-service password reset is disabled"
		}
	case ActionAdminResetPassword:
		if !middlewares.IsPasswordResetAdminEnabled(config) {
			return "user management is disabled"
		}
	default:
		return "it is not a password reset action"
	}

	return ""
}

func recordResetPasswordChanged(ctx *middlewares.AutheliaCtx, username string) {
	if !ctx.Configuration.Administration.Enabled {
		return
	}

	details, err := ctx.Providers.UserProvider.GetDetails(username)
	if err != nil || details == nil {
		ctx.GetLogger().WithError(err).Errorf("failed to resolve the canonical username of user '%s' to update their password changed date", username)

		return
	}

	recordUserPasswordChanged(ctx, details.Username)
}
