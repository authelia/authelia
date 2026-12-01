// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
)

type bodyMobileCredentialPUT struct {
	Name      *string `json:"name"`
	NonceMode *string `json:"nonce_mode"`
}

// MobileCredentialsGET returns the Authelia app devices of the session user.
func MobileCredentialsGET(ctx *middlewares.AutheliaCtx) {
	userSession, ok := appPortalSession(ctx, "retrieving the mobile credentials", fasthttp.StatusForbidden, messageOperationFailed)
	if !ok {
		return
	}

	devices, err := ctx.Providers.StorageProvider.LoadMobileCredentialsByUsername(ctx, userSession.Username)
	if err != nil {
		appPortalError(ctx, err, "Error occurred loading the mobile credentials", fasthttp.StatusInternalServerError, messageOperationFailed)

		return
	}

	data := make([]model.MobileCredentialData, len(devices))

	for i, device := range devices {
		data[i] = device.ToData()
		data[i].NonceMode = appEffectiveNonceMode(ctx, device.NonceMode)
	}

	appPortalJSON(ctx, data, messageOperationFailed)
}

// MobileCredentialPUT renames an Authelia app device of the session user, or changes its sign in nonce mode.
func MobileCredentialPUT(ctx *middlewares.AutheliaCtx) {
	userSession, device, ok := appPortalDevice(ctx, "renaming the mobile credential")
	if !ok {
		return
	}

	body := bodyMobileCredentialPUT{}

	if err := json.Unmarshal(ctx.PostBody(), &body); err != nil {
		appPortalError(ctx, err, "Error occurred renaming the mobile credential: "+errStrReqBodyParse, fasthttp.StatusBadRequest, messageOperationFailed)

		return
	}

	if body.Name == nil && body.NonceMode == nil {
		ctx.Logger.WithField(logging.FieldUsername, userSession.Username).Error("Error occurred updating the mobile credential: neither the name nor the nonce mode was provided")

		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if body.NonceMode != nil && !appSignInEnabled(ctx) {
		ctx.Logger.WithField(logging.FieldUsername, userSession.Username).Error("Error occurred updating the mobile credential: the nonce mode cannot be changed as sign in with the app is disabled")

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if body.NonceMode != nil && !slices.Contains(appNonceModes(ctx), *body.NonceMode) {
		ctx.Logger.WithField(logging.FieldUsername, userSession.Username).Errorf("Error occurred updating the mobile credential: the nonce mode '%s' is not offered", *body.NonceMode)

		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if body.Name != nil {
		name := strings.TrimSpace(*body.Name)

		if n := utf8.RuneCountInString(name); n == 0 || n > appDeviceInfoMaxLength {
			ctx.Logger.WithField(logging.FieldUsername, userSession.Username).Errorf("Error occurred renaming the mobile credential: the name must be between 1 and %d characters", appDeviceInfoMaxLength)

			ctx.SetStatusCode(fasthttp.StatusBadRequest)
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		if err := ctx.Providers.StorageProvider.UpdateMobileCredentialName(ctx, userSession.Username, device.ID, name); err != nil {
			appPortalError(ctx, err, "Error occurred renaming the mobile credential", fasthttp.StatusInternalServerError, messageOperationFailed)

			return
		}
	}

	if body.NonceMode != nil {
		if err := ctx.Providers.StorageProvider.UpdateMobileCredentialNonceMode(ctx, userSession.Username, device.ID, *body.NonceMode); err != nil {
			appPortalError(ctx, err, "Error occurred changing the mobile credential nonce mode", fasthttp.StatusInternalServerError, messageOperationFailed)

			return
		}
	}

	ctx.ReplyOK()
}

// MobileCredentialRemoveDELETE removes an Authelia app device of the session user.
func MobileCredentialRemoveDELETE(ctx *middlewares.AutheliaCtx) {
	userSession, device, ok := appPortalDevice(ctx, "removing the mobile credential")
	if !ok {
		return
	}

	if err := ctx.Providers.StorageProvider.DeleteMobileCredential(ctx, device.DeviceID); err != nil {
		appPortalError(ctx, err, "Error occurred removing the mobile credential", fasthttp.StatusInternalServerError, messageOperationFailed)

		return
	}

	ctx.Logger.WithFields(map[string]any{logging.FieldUsername: userSession.Username, appFieldDeviceID: device.DeviceID}).Info("Mobile credential removed by the user")

	ctxLogMobileCredentialEvent(ctx, device, false)

	ctx.ReplyOK()
}

func appPortalDevice(ctx *middlewares.AutheliaCtx, action string) (userSession session.UserSession, device *model.MobileCredential, ok bool) {
	if userSession, ok = appPortalSession(ctx, action, fasthttp.StatusForbidden, messageOperationFailed); !ok {
		return userSession, nil, false
	}

	id, err := strconv.Atoi(appUserValue(ctx, appUserValueID))
	if err != nil || id <= 0 {
		ctx.Logger.WithField(logging.FieldUsername, userSession.Username).Errorf("Error occurred %s: the device id is not valid", action)

		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageOperationFailed)

		return userSession, nil, false
	}

	device, err = ctx.Providers.StorageProvider.LoadMobileCredentialByID(ctx, id)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		ctx.Logger.WithField(logging.FieldUsername, userSession.Username).Errorf("Error occurred %s: the device does not exist", action)
	case err != nil:
		appPortalError(ctx, err, "Error occurred "+action, fasthttp.StatusInternalServerError, messageOperationFailed)

		return userSession, nil, false
	case device.Username != userSession.Username:
		ctx.Logger.WithField(logging.FieldUsername, userSession.Username).Errorf("Error occurred %s: the device belongs to another user", action)
	default:
		return userSession, device, true
	}

	appPortalNotFound(ctx)

	return userSession, nil, false
}
