// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"math"
	"net/url"
	"slices"
	"strings"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
)

const (
	logFmtAdminElevationState    = "Error occurred retrieving administrator session elevation state"
	logFmtAdminElevationCreate   = "Error occurred creating administrator session elevation One-Time Code challenge"
	logFmtAdminElevationValidate = "Error occurred validating administrator session elevation One-Time Code challenge"
	logFmtAdminElevationDelete   = "Error occurred deleting administrator session elevation"
)

// AdminSessionElevationGET returns the administrator session elevation status.
func AdminSessionElevationGET(ctx *middlewares.AutheliaCtx) {
	var (
		userSession session.UserSession
		ok          bool
		err         error
	)

	if userSession, ok = getAdminSessionElevationSession(ctx, logFmtAdminElevationState); !ok {
		return
	}

	config := ctx.Configuration.Administration.ElevatedSession

	response := &bodyGETAdminSessionElevation{
		SecondFactor: config.RequireSecondFactor && userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA) < authentication.TwoFactor,
	}

	var info model.UserInfo

	if info, err = ctx.Providers.StorageProvider.LoadUserInfo(ctx, userSession.Username); err != nil {
		ctx.GetLogger().WithError(err).Errorf("%s for user '%s': error occurred loading the user information", logFmtAdminElevationState, userSession.Username)
	}

	methods := ctx.ConfiguredSecondFactorMethods()

	response.HasSecondFactor = (info.HasTOTP && slices.Contains(methods, model.SecondFactorMethodTOTP)) ||
		(info.HasWebAuthn && slices.Contains(methods, model.SecondFactorMethodWebAuthn)) ||
		(info.HasDuo && slices.Contains(methods, model.SecondFactorMethodDuo)) ||
		(info.HasMobileApp && slices.Contains(methods, model.SecondFactorMethodMobileApp))

	state := middlewares.GetAdminReauthenticationState(ctx, &userSession)

	response.RequireReauthentication, response.ReauthenticationMethods = state.Required, state.Methods

	if userSession.Elevations.Admin != nil {
		if !handleAdminSessionElevationState(ctx, &userSession, response) {
			return
		}
	}

	_ = ctx.SetJSONBody(response)
}

// AdminSessionElevationPOST creates a new administrator session elevation One-Time Code challenge to be validated.
func AdminSessionElevationPOST(ctx *middlewares.AutheliaCtx) {
	var (
		userSession session.UserSession
		linkURL     *url.URL
		deleteID    string
		ok          bool
		err         error
	)

	if userSession, ok = getAdminSessionElevationSession(ctx, logFmtAdminElevationCreate); !ok {
		return
	}

	if !handleAdminSessionElevationRequirements(ctx, &userSession, logFmtAdminElevationCreate) {
		return
	}

	if linkURL, err = ctx.IssuerURL(); err != nil {
		ctx.GetLogger().WithError(err).Errorf("%s for user '%s': error occurred determining the issuer", logFmtAdminElevationCreate, userSession.Username)

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if err = ctx.RegenerateSession(); err != nil {
		ctx.GetLogger().WithError(err).Errorf("%s for user '%s': error occurred regenerating the session", logFmtAdminElevationCreate, userSession.Username)

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	config := ctx.Configuration.Administration.ElevatedSession

	if deleteID, ok = sendOneTimeCode(ctx, userSession.Username, model.OTCIntentAdminSessionElevation, descriptionAdminSessionElevation, titleAdminSessionElevation, linkURL, config.Characters, config.CodeLifespan); !ok {
		return
	}

	_ = ctx.SetJSONBody(&bodyPOSTAdminSessionElevation{DeleteID: deleteID})
}

// AdminSessionElevationPUT validates an administrator session elevation One-Time Code challenge and puts the
// administrator session elevation into effect.
func AdminSessionElevationPUT(ctx *middlewares.AutheliaCtx) {
	var (
		userSession session.UserSession
		code        *model.OneTimeCode
		ok          bool
		err         error
	)

	if userSession, ok = getAdminSessionElevationSession(ctx, logFmtAdminElevationValidate); !ok {
		return
	}

	if !handleAdminSessionElevationRequirements(ctx, &userSession, logFmtAdminElevationValidate) {
		return
	}

	bodyJSON := bodyPUTAdminSessionElevation{}

	if err = ctx.ParseBody(&bodyJSON); err != nil {
		ctx.GetLogger().WithError(err).Errorf("%s for user '%s': %s", logFmtAdminElevationValidate, userSession.Username, errStrReqBodyParse)

		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	value := strings.TrimSpace(strings.ToUpper(bodyJSON.OneTimeCode))

	switch n := len(value); {
	case n == 0:
		ctx.GetLogger().Errorf("%s for user '%s': the user did not provide a code", logFmtAdminElevationValidate, userSession.Username)

		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageOperationFailed)

		return
	case n > 20:
		ctx.GetLogger().Errorf("%s for user '%s': expected maximum code length is %d but the user provided code was %d characters in length", logFmtAdminElevationValidate, userSession.Username, 20, n)

		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if code, ok = validateOneTimeCode(ctx, userSession.Username, model.OTCIntentAdminSessionElevation, descriptionAdminSessionElevation, value); !ok {
		return
	}

	if err = ctx.RegenerateSession(); err != nil {
		ctx.GetLogger().WithError(err).Errorf("%s for user '%s': error occurred regenerating the session", logFmtAdminElevationValidate, userSession.Username)

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	code.Consume(ctx)

	if err = ctx.Providers.StorageProvider.ConsumeOneTimeCode(ctx, code); err != nil {
		ctx.GetLogger().WithError(err).Errorf("%s for user '%s': error occurred saving the consumption of the code to storage", logFmtAdminElevationValidate, userSession.Username)

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	userSession.Elevations.Admin = &session.Elevation{
		ID:       code.ID,
		RemoteIP: ctx.RemoteIP(),
		Expires:  ctx.GetClock().Now().Add(ctx.Configuration.Administration.ElevatedSession.ElevationLifespan),
	}

	if err = ctx.SaveSession(&userSession); err != nil {
		ctx.GetLogger().WithError(err).Errorf("%s for user '%s': %s", logFmtAdminElevationValidate, userSession.Username, errStrUserSessionDataSave)

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	ctx.GetLogger().WithFields(map[string]any{"username": userSession.Username, "expires": userSession.Elevations.Admin.Expires.Unix()}).
		Info("The administrator session elevation has been created")

	ctx.ReplyOK()
}

// AdminSessionElevationDELETE ends the administrator session elevation.
func AdminSessionElevationDELETE(ctx *middlewares.AutheliaCtx) {
	var (
		userSession session.UserSession
		ok          bool
		err         error
	)

	if userSession, ok = getAdminSessionElevationSession(ctx, logFmtAdminElevationDelete); !ok {
		return
	}

	errRevoke := middlewares.RevokeAdminElevation(ctx, &userSession)
	if errRevoke != nil {
		ctx.GetLogger().WithError(errRevoke).Errorf("%s for user '%s': error occurred revoking the administrator session elevation", logFmtAdminElevationDelete, userSession.Username)
	}

	if err = ctx.SaveSession(&userSession); err != nil {
		ctx.GetLogger().WithError(err).Errorf("%s for user '%s': %s", logFmtAdminElevationDelete, userSession.Username, errStrUserSessionDataSave)
	}

	if errRevoke != nil || err != nil {
		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	ctx.ReplyOK()
}

func handleAdminSessionElevationState(ctx *middlewares.AutheliaCtx, userSession *session.UserSession, response *bodyGETAdminSessionElevation) (ok bool) {
	var (
		destroy, valid bool
		err            error
	)

	now := ctx.GetClock().Now()

	response.Elevated = true
	response.Expires = int(math.Ceil(userSession.Elevations.Admin.Expires.Sub(now).Seconds()))

	if userSession.Elevations.Admin.Expires.Before(now) {
		ctx.GetLogger().WithFields(map[string]any{"username": userSession.Username, "expired": userSession.Elevations.Admin.Expires.Unix()}).
			Info("The administrator session elevation has already expired so it has been destroyed")

		response.Elevated, destroy = false, true
	}

	if !userSession.Elevations.Admin.RemoteIP.Equal(ctx.RemoteIP()) {
		ctx.GetLogger().WithFields(map[string]any{"username": userSession.Username, "elevation_ip": userSession.Elevations.Admin.RemoteIP.String()}).
			Warn("The administrator session elevation was created from a different remote IP so it has been destroyed")

		response.Expires, response.Elevated, destroy = 0, false, true
	}

	if destroy {
		if err = middlewares.RevokeAdminElevation(ctx, userSession); err != nil {
			ctx.GetLogger().WithError(err).Errorf("%s for user '%s': error occurred revoking the administrator session elevation", logFmtAdminElevationState, userSession.Username)
		}

		return saveAdminSessionElevationState(ctx, userSession)
	}

	if valid, err = middlewares.IsAdminElevationRecordValid(ctx, userSession); err != nil {
		ctx.GetLogger().WithError(err).Errorf("%s for user '%s': error occurred loading the administrator session elevation record", logFmtAdminElevationState, userSession.Username)

		response.Expires, response.Elevated = 0, false

		return true
	}

	if !valid {
		ctx.GetLogger().WithFields(map[string]any{"username": userSession.Username}).
			Warn("The administrator session elevation was revoked or is otherwise no longer valid so it has been destroyed")

		response.Expires, response.Elevated = 0, false
		userSession.Elevations.Admin = nil

		return saveAdminSessionElevationState(ctx, userSession)
	}

	return true
}

func saveAdminSessionElevationState(ctx *middlewares.AutheliaCtx, userSession *session.UserSession) (ok bool) {
	if err := ctx.SaveSession(userSession); err != nil {
		ctx.GetLogger().WithError(err).Errorf("%s for user '%s': %s", logFmtAdminElevationState, userSession.Username, errStrUserSessionDataSave)

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageOperationFailed)

		return false
	}

	return true
}

func getAdminSessionElevationSession(ctx *middlewares.AutheliaCtx, prefix string) (userSession session.UserSession, ok bool) {
	var err error

	if userSession, err = ctx.GetSession(); err != nil {
		ctx.GetLogger().WithError(err).Errorf("%s: %s", prefix, errStrUserSessionData)

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageOperationFailed)

		return userSession, false
	}

	if userSession.IsAnonymous() {
		ctx.GetLogger().WithError(errUserAnonymous).Error(prefix)

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageOperationFailed)

		return userSession, false
	}

	return userSession, true
}

func handleAdminSessionElevationRequirements(ctx *middlewares.AutheliaCtx, userSession *session.UserSession, prefix string) (ok bool) {
	if state := middlewares.GetAdminReauthenticationState(ctx, userSession); state.Required {
		ctx.GetLogger().WithFields(map[string]any{"methods": state.Methods}).
			Errorf("%s for user '%s': the user must reauthenticate", prefix, userSession.Username)

		replyAdminElevatedForbidden(ctx, middlewares.AdminElevatedForbiddenResponse{Reauthentication: true})

		return false
	}

	if ctx.Configuration.Administration.ElevatedSession.RequireSecondFactor && userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA) < authentication.TwoFactor {
		ctx.GetLogger().Errorf("%s for user '%s': the user must perform second factor authentication", prefix, userSession.Username)

		replyAdminElevatedForbidden(ctx, middlewares.AdminElevatedForbiddenResponse{SecondFactor: true})

		return false
	}

	return true
}

func replyAdminElevatedForbidden(ctx *middlewares.AutheliaCtx, response middlewares.AdminElevatedForbiddenResponse) {
	_ = ctx.ReplyJSON(middlewares.OKResponse{Status: "KO", Data: response}, fasthttp.StatusForbidden)
}
