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

// UserInfoResponseBody is the response of the self-service user information endpoints.
type UserInfoResponseBody struct {
	DisplayName                 string   `json:"display_name"`
	Emails                      []string `json:"emails"`
	Method                      string   `json:"method"`
	HasTOTP                     bool     `json:"has_totp"`
	HasWebAuthn                 bool     `json:"has_webauthn"`
	HasDuo                      bool     `json:"has_duo"`
	HasRecoveryCodes            bool     `json:"has_recovery_codes"`
	LowRecoveryCodes            bool     `json:"low_recovery_codes"`
	SettingsRequireSecondFactor bool     `json:"settings_require_second_factor"`
}

// UserInfoGETResponseBody is the response of GET /api/user/info, which adds the optional administration object.
type UserInfoGETResponseBody struct {
	UserInfoResponseBody

	Administration *UserInfoAdministration `json:"administration,omitempty"`
}

// UserInfoAdministration describes the administration features available to an administrator. It is a display hint
// and authorizes nothing. New keys may be added.
type UserInfoAdministration struct {
	UserManagement  bool `json:"user_management"`
	GroupManagement bool `json:"group_management"`
}

func newUserInfoResponseBody(info model.UserInfo, emails []string) UserInfoResponseBody {
	return UserInfoResponseBody{
		DisplayName:                 info.DisplayName,
		Emails:                      emails,
		Method:                      info.Method,
		HasTOTP:                     info.HasTOTP,
		HasWebAuthn:                 info.HasWebAuthn,
		HasDuo:                      info.HasDuo,
		HasRecoveryCodes:            info.HasRecoveryCodes,
		LowRecoveryCodes:            info.LowRecoveryCodes,
		SettingsRequireSecondFactor: info.SettingsRequireSecondFactor,
	}
}

func newUserInfoAdministration(ctx *middlewares.AutheliaCtx, groups []string) *UserInfoAdministration {
	if !ctx.Configuration.Administration.Enabled || !utils.IsStringInSlice(ctx.Configuration.Administration.AdminGroup, groups) {
		return nil
	}

	return &UserInfoAdministration{
		UserManagement:  ctx.Configuration.Administration.EnableUserManagement,
		GroupManagement: ctx.Configuration.Administration.EnableUserManagement && authentication.SupportsGroupManagement(ctx.Providers.UserProvider),
	}
}

// UserInfoPOST handles setting up info for users if necessary when they log in.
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

	err = ctx.SetJSONBody(newUserInfoResponseBody(userInfo, nil))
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

	var emails []string

	for _, email := range details.Emails {
		emails = append(emails, redactEmail(email))
	}

	body := UserInfoGETResponseBody{
		UserInfoResponseBody: newUserInfoResponseBody(userInfo, emails),
		Administration:       newUserInfoAdministration(ctx, details.Groups),
	}

	setUserInfoJSONBody(ctx, body)
}

// GetUserGET gets the info related to a specific user.
func GetUserGET(ctx *middlewares.AutheliaCtx) {
	username, ok := getPathUsername(ctx)
	if !ok {
		return
	}

	var (
		err         error
		userInfo    model.UserInfo
		userDetails *authentication.UserDetailsExtended
	)
	if userDetails, err = ctx.Providers.UserProvider.GetUser(username); err != nil {
		ctx.Logger.WithError(err).Errorf("Error occurred retrieving user '%s'", username)

		if errors.Is(err, authentication.ErrUserNotFound) {
			ctx.SetStatusCode(fasthttp.StatusNotFound)
			ctx.SetJSONError(messageUserNotFound)

			return
		}

		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	userInfo, err = ctx.Providers.StorageProvider.LoadUserInfoAndMetadataByUsername(ctx, userDetails.Username)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			ctx.Logger.WithError(err).Errorf("Unable to load user metadata for user '%s'", userDetails.Username)

			ctx.SetStatusCode(fasthttp.StatusInternalServerError)
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		userInfo = model.UserInfo{Username: userDetails.Username}
	}

	userDetails = authentication.MergeUserDetailsWithInfo(userDetails, userInfo)

	setUserInfoJSONBody(ctx, userDetails)
}

// AllUsersInfoGET gets the info related to all users.
func AllUsersInfoGET(ctx *middlewares.AutheliaCtx) {
	var (
		err          error
		userInfo     []model.UserInfo
		usersDetails []authentication.UserDetailsExtended
	)
	if usersDetails, err = ctx.Providers.UserProvider.ListUsers(); err != nil {
		ctx.Logger.WithError(err).Error("Error occurred retrieving users")
		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if userInfo, err = ctx.Providers.StorageProvider.LoadAllUserInfoAndMetadata(ctx); err != nil {
		ctx.Logger.WithError(err).Errorf("unable to load user attributes")
		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	usersDetails = authentication.MergeUserDetailsWithInfoMany(usersDetails, userInfo)

	setUserInfoJSONBody(ctx, usersDetails)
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

func getPathUsername(ctx *middlewares.AutheliaCtx) (username string, ok bool) {
	var err error

	if username, err = middlewares.PathParam(ctx, "username"); err != nil {
		ctx.Logger.WithError(err).Debug("Unable to read the username from the path as it is not correctly encoded")
		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageUsernameInvalid)

		return "", false
	}

	if username == "" {
		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageUsernameRequired)

		return "", false
	}

	return username, true
}

func setUserInfoJSONBody(ctx *middlewares.AutheliaCtx, value any) {
	if err := ctx.SetJSONBody(value); err != nil {
		ctx.Logger.Errorf("Unable to set user info response in body: %+v", err)

		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageOperationFailed)
	}
}
