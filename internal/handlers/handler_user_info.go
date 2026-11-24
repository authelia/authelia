// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/utils"
)

// UserInfoPOST handles setting up info for users if necessary when they login.
func UserInfoPOST(ctx *middlewares.AutheliaCtx) {
	var (
		userSession session.UserSession
		userInfo    model.UserInfo
		err         error
	)
	if userSession, err = ctx.GetSession(); err != nil {
		ctx.Logger.WithError(err).Error("Error occurred retrieving user session")

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if _, err = ctx.Providers.StorageProvider.LoadPreferred2FAMethod(ctx, userSession.Username); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			if err = ctx.Providers.StorageProvider.SavePreferred2FAMethod(ctx, userSession.Username, ""); err != nil {
				ctx.GetLogger().WithError(err).Error("Error occurred saving the user preferred second factor method while loading the user information")
				ctx.SetJSONError(messageOperationFailed)
			}
		} else {
			ctx.GetLogger().WithError(err).Error("Error occurred looking up the user preferred second factor method while loading the user information")
			ctx.SetJSONError(messageOperationFailed)
		}
	}

	if userInfo, err = ctx.Providers.StorageProvider.LoadUserInfo(ctx, userSession.Username); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred loading the user information")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	var details *authentication.UserDetails
	if details, err = ctx.GetUserProvider().GetDetailsCached(userSession.Username); err != nil {
		ctx.GetLogger().WithError(err).Errorf("Error occurred returning user information for user '%s': error occurred loading user details", userSession.Username)

		ctx.SetJSONError(messageOperationFailed)

		return
	}

	var (
		changed bool
	)

	if changed = userInfo.SetDefaultPreferred2FAMethod(ctx.ConfiguredSecondFactorMethods(), ctx.Configuration.Default2FAMethod); changed {
		if err = ctx.Providers.StorageProvider.SavePreferred2FAMethod(ctx, userSession.Username, userInfo.Method); err != nil {
			ctx.GetLogger().WithError(err).Error("Error occurred saving the user preferred second factor method")
			ctx.SetJSONError(messageOperationFailed)

			return
		}
	}

	// Evaluated before disabled methods are cleared to match the decision made by the middleware.
	userInfo.SettingsRequireSecondFactor = settingsRequireSecondFactor(ctx, &userSession, &userInfo)

	if ctx.Configuration.TOTP.Disable {
		userInfo.HasTOTP = false
	}

	if ctx.Configuration.WebAuthn.Disable {
		userInfo.HasWebAuthn = false
	}

	if ctx.Configuration.DuoAPI.Disable {
		userInfo.HasDuo = false
	}

	populateRecoveryCodesUserInfo(ctx, userSession.Username, &userInfo)

	userInfo.DisplayName = details.DisplayName

	err = ctx.SetJSONBody(userInfo)
	if err != nil {
		ctx.Logger.WithError(err).Errorf("Error occurred trying to set user info response in body")
	}
}

func populateRecoveryCodesUserInfo(ctx *middlewares.AutheliaCtx, username string, info *model.UserInfo) {
	if ctx.Configuration.RecoveryCodes.Disable {
		return
	}

	count, err := ctx.Providers.StorageProvider.CountUnusedRecoveryCodesByUsername(ctx, username)
	if err != nil {
		// The flags are purely informational so a count failure leaves them false rather than failing the request.
		ctx.Logger.WithError(err).Errorf("Error counting unused recovery codes for user '%s'", username)

		return
	}

	info.HasRecoveryCodes = count > 0
	info.LowRecoveryCodes = count > 0 && count <= 2
}

func settingsRequireSecondFactor(ctx *middlewares.AutheliaCtx, userSession *session.UserSession, userInfo *model.UserInfo) bool {
	return ctx.Configuration.UserSettings.RequireSecondFactor &&
		userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA) < authentication.TwoFactor &&
		(userInfo.HasTOTP || userInfo.HasWebAuthn || userInfo.HasDuo)
}

// UserInfoGET get the info related to the user identified by the session.
func UserInfoGET(ctx *middlewares.AutheliaCtx) {
	var (
		userSession session.UserSession
		err         error
	)
	if userSession, err = ctx.GetSession(); err != nil {
		ctx.Logger.WithError(err).Error("Error occurred retrieving user session")

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	userInfo, err := ctx.Providers.StorageProvider.LoadUserInfo(ctx, userSession.Username)
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred loading the user information")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	var details *authentication.UserDetails
	if details, err = ctx.GetUserProvider().GetDetailsCached(userSession.Username); err != nil {
		ctx.Logger.WithError(err).Errorf("Error occurred returning user information for user '%s': error occurred loading user details", userSession.Username)

		ctx.SetJSONError(messageOperationFailed)

		return
	}

	populateRecoveryCodesUserInfo(ctx, userSession.Username, &userInfo)

	userInfo.DisplayName = details.DisplayName
	userInfo.SettingsRequireSecondFactor = settingsRequireSecondFactor(ctx, &userSession, &userInfo)

	for _, email := range details.Emails {
		userInfo.Emails = append(userInfo.Emails, redactEmail(email))
	}

	err = ctx.SetJSONBody(userInfo)
	if err != nil {
		ctx.Logger.Errorf("Unable to set user info response in body: %+v", err)
	}
}

// MethodPreferencePOST update the user preferences regarding 2FA method.
func MethodPreferencePOST(ctx *middlewares.AutheliaCtx) {
	var (
		bodyJSON bodyPreferred2FAMethod

		userSession session.UserSession
		err         error
	)
	if userSession, err = ctx.GetSession(); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred retrieving user session")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if err = ctx.ParseBody(&bodyJSON); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred parsing the second factor method preference request body")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if methods := ctx.ConfiguredSecondFactorMethods(); !utils.IsStringInSlice(bodyJSON.Method, methods) {
		ctx.GetLogger().Errorf("Error occurred setting the second factor method preference as the method '%s' is unknown or unavailable, it should be one of %s", bodyJSON.Method, strings.Join(methods, ", "))
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	ctx.Logger.Debugf("Save new preferred 2FA method of user %s to %s", userSession.Username, bodyJSON.Method)

	if err = ctx.Providers.StorageProvider.SavePreferred2FAMethod(ctx, userSession.Username, bodyJSON.Method); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred saving the new preferred second factor method")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	ctx.ReplyOK()
}
