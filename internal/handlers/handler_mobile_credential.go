// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mobile"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/regulation"
	"github.com/authelia/authelia/v4/internal/storage"
)

const (
	appUserValueRandom = "random"
	appUserValueID     = "id"
	appUserValuePullID = "pull_id"

	appRegistrationPath        = "/api/register/app/"
	appRegistrationConfirmPath = "/api/register/app/confirm/"
)

type appRegistrationBeginResponse struct {
	mobile.BeginClaims

	CodeChallenge        string           `json:"code_challenge"`
	KeyPreference        []string         `json:"key_preference"`
	KeyAlgorithm         string           `json:"key_algorithm"`
	ServerKey            mobile.ServerKey `json:"server_key"`
	Challenge            string           `json:"challenge"`
	ConfirmationURL      string           `json:"confirmation_url"`
	ExpiresAt            int64            `json:"expires_at"`
	Attestation          string           `json:"attestation"`
	NonceModes           []string         `json:"nonce_modes"`
	SignInEnabled        bool             `json:"sign_in_enabled"`
	ApprovalCheckMinimum string           `json:"approval_check_minimum"`
}

type appRegistrationConfirmResponse struct {
	mobile.ResponseClaims

	RegistrationChallenge string   `json:"registration_challenge"`
	BaseURL               string   `json:"base_url"`
	DeviceID              string   `json:"device_id"`
	PullID                string   `json:"pull_id"`
	Username              string   `json:"username"`
	DisplayName           string   `json:"display_name"`
	NonceMode             string   `json:"nonce_mode"`
	NonceModes            []string `json:"nonce_modes"`
	SignInEnabled         bool     `json:"sign_in_enabled"`
	ApprovalCheckMinimum  string   `json:"approval_check_minimum"`
}

type appCheckChallenge struct {
	Challenge      string         `json:"challenge"`
	ConfirmationID string         `json:"confirmation_id"`
	ExpiresAt      int64          `json:"expires_at"`
	NonceMode      string         `json:"nonce_mode"`
	Pictures       []int          `json:"pictures,omitempty"`
	NonceLength    *int           `json:"nonce_length,omitempty"`
	Details        map[string]any `json:"details"`
}

type appCheckResponse struct {
	mobile.ResponseClaims

	PullID               string             `json:"pull_id"`
	NonceMode            string             `json:"nonce_mode"`
	NonceModes           []string           `json:"nonce_modes"`
	SignInEnabled        bool               `json:"sign_in_enabled"`
	ApprovalCheckMinimum string             `json:"approval_check_minimum"`
	Challenge            *appCheckChallenge `json:"challenge"`
}

type appConfirmResponse struct {
	mobile.ResponseClaims

	ConfirmationID string `json:"confirmation_id"`
	Result         string `json:"result"`
}

type appNonceModeResponse struct {
	mobile.ResponseClaims

	Result     string   `json:"result"`
	NonceMode  string   `json:"nonce_mode"`
	NonceModes []string `json:"nonce_modes"`
}

type appDeletionResponse struct {
	mobile.ResponseClaims

	Result string `json:"result"`
}

// MobileCredentialRegistrationBeginPOST handles the device request which begins a registration from a QR code. It
// checks the code, then the request, then chooses the key algorithm, none of which consumes the code. It then makes
// the server key of the credential in that algorithm, signs the response with the registration key of the code, and
// consumes the code, which deletes the registration key.
//
//nolint:gocyclo
func MobileCredentialRegistrationBeginPOST(ctx *middlewares.AutheliaCtx) {
	random := appUserValue(ctx, appUserValueRandom)

	if !appDevicePrecheck(ctx, random) {
		return
	}

	registration, err := ctx.Providers.StorageProvider.LoadMobileCredentialRegistrationByCode(ctx, mobile.HashID(random))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			appWriteError(ctx, fasthttp.StatusNotFound, appErrorUnknown)
		} else {
			appWriteInternal(ctx, err, "Error occurred loading the mobile credential registration code")
		}

		return
	}

	now := ctx.GetClock().Now()

	if !appRegistrationCodeUsable(ctx, registration, now) {
		return
	}

	body, ok := appParseObject(ctx)
	if !ok {
		return
	}

	codeChallenge, ok := appCodeChallenge(body)
	if !ok {
		appWriteError(ctx, fasthttp.StatusBadRequest, appErrorInvalidRequest)

		return
	}

	device, ok := body.object("device")
	if !ok {
		appWriteError(ctx, fasthttp.StatusBadRequest, appErrorInvalidRequest)

		return
	}

	preference, ok := appStringList(body, "key_preference")
	if !ok || !mobile.IsValidKeyPreference(preference) {
		appWriteError(ctx, fasthttp.StatusBadRequest, appErrorInvalidRequest)

		return
	}

	algorithm, ok := mobile.PreferredKeyAlgorithm(preference)
	if !ok {
		ctx.Logger.WithFields(map[string]any{logging.FieldUsername: registration.Username, "key_preference": preference}).
			Info("Mobile credential registration refused: no key algorithm of the preference is supported")

		appWriteError(ctx, fasthttp.StatusBadRequest, appErrorUnsupportedKeyAlgorithm)

		return
	}

	registrationKey, err := appRegistrationPrivateKey(registration)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred beginning the mobile credential registration")

		return
	}

	serverKey, err := mobile.GenerateServerPrivateKey(algorithm)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred generating the mobile credential server private key")

		return
	}

	serverPrivateKey, err := serverKey.Bytes()
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred encoding the mobile credential server private key")

		return
	}

	sessionID, err := mobile.NewID()
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred generating the mobile credential registration session id")

		return
	}

	challenge, err := mobile.NewID()
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred generating the mobile credential registration challenge")

		return
	}

	platform, _ := device.string("platform")
	deviceModel, _ := device.string("model")
	name, _ := device.string("name")

	begun := *registration
	begun.State = model.MobileCredentialRegistrationStateBegun
	begun.BegunAt = sql.NullTime{Time: now, Valid: true}
	begun.SessionExpiresAt = sql.NullTime{Time: now.Add(appRegistrationLifespan(ctx)), Valid: true}
	begun.ConfirmationID = mobile.HashID(sessionID)
	begun.Challenge = sql.NullString{String: challenge, Valid: true}
	begun.CodeChallenge = sql.NullString{String: codeChallenge, Valid: true}
	begun.DevicePlatform = sql.NullString{String: appTruncate(platform, appDevicePlatformMaxLength), Valid: true}
	begun.DeviceModel = sql.NullString{String: appTruncate(deviceModel, appDeviceInfoMaxLength), Valid: true}
	begun.DeviceName = sql.NullString{String: appTruncate(name, appDeviceInfoMaxLength), Valid: true}
	begun.KeyAlgorithm = sql.NullString{String: algorithm, Valid: true}
	begun.ServerPrivateKey = serverPrivateKey
	begun.ServerKeyID = sql.NullString{String: serverKey.KeyID, Valid: true}
	begun.RegistrationPrivateKey = nil
	begun.RegistrationKeyID = sql.NullString{}

	claims, err := appBeginClaims(ctx, registration.BaseURL, registration.BaseURL+appRegistrationPath+random, now)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred building the mobile credential registration begin response")

		return
	}

	token, err := registrationKey.SignBegin(appRegistrationBeginResponse{
		BeginClaims:          claims,
		CodeChallenge:        codeChallenge,
		KeyPreference:        preference,
		KeyAlgorithm:         algorithm,
		ServerKey:            serverKey.ServerKey(),
		Challenge:            challenge,
		ConfirmationURL:      registration.BaseURL + appRegistrationConfirmPath + sessionID,
		ExpiresAt:            begun.SessionExpiresAt.Time.Unix(),
		Attestation:          appAttestationMode(ctx),
		NonceModes:           appNonceModes(ctx),
		SignInEnabled:        appSignInEnabled(ctx),
		ApprovalCheckMinimum: appApprovalCheckMinimum(ctx),
	})
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred signing the mobile credential registration begin response")

		return
	}

	updated, err := ctx.Providers.StorageProvider.UpdateMobileCredentialRegistration(ctx, begun, model.MobileCredentialRegistrationStateIssued)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred beginning the mobile credential registration")

		return
	}

	if !updated {
		if registration, err = ctx.Providers.StorageProvider.LoadMobileCredentialRegistrationByCode(ctx, mobile.HashID(random)); err != nil {
			appWriteInternal(ctx, err, "Error occurred reloading the mobile credential registration code")

			return
		}

		if appRegistrationCodeUsable(ctx, registration, now) {
			appWriteError(ctx, fasthttp.StatusConflict, appErrorAlreadyUsed)
		}

		return
	}

	ctx.Logger.WithFields(map[string]any{
		logging.FieldUsername: begun.Username,
		"platform":            begun.DevicePlatform.String,
		"model":               begun.DeviceModel.String,
		"name":                begun.DeviceName.String,
		"key_algorithm":       algorithm,
	}).Info("Mobile credential registration begun")

	appWriteSigned(ctx, mobile.ResponseTypeBegin, token, appResultBegun)
}

// MobileCredentialRegistrationConfirmPOST handles the device request which completes a registration.
//
//nolint:gocyclo
func MobileCredentialRegistrationConfirmPOST(ctx *middlewares.AutheliaCtx) {
	id := appUserValue(ctx, appUserValueID)

	if !appDevicePrecheck(ctx, id) {
		return
	}

	body, ok := appParseObject(ctx)
	if !ok {
		return
	}

	registration, err := ctx.Providers.StorageProvider.LoadMobileCredentialRegistrationByConfirmationID(ctx, mobile.HashID(id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			appWriteError(ctx, fasthttp.StatusNotFound, appErrorUnknown)
		} else {
			appWriteInternal(ctx, err, "Error occurred loading the mobile credential registration session")
		}

		return
	}

	now := ctx.GetClock().Now()

	if registration.State != model.MobileCredentialRegistrationStateBegun {
		appWriteError(ctx, fasthttp.StatusConflict, appErrorAlreadyUsed)

		return
	}

	if !registration.SessionExpiresAt.Valid || now.After(registration.SessionExpiresAt.Time) {
		if appRegistrationSettle(ctx, registration, model.MobileCredentialRegistrationStateExpired) {
			ctx.Logger.WithField(logging.FieldUsername, registration.Username).Info("Mobile credential registration failed: the registration session expired")

			appWriteError(ctx, fasthttp.StatusGone, appErrorExpired)
		}

		return
	}

	verifier, ok := body.string("verifier")
	if !ok || !mobile.IsValidVerifier(verifier) {
		appWriteError(ctx, fasthttp.StatusBadRequest, appErrorInvalidRequest)

		return
	}

	deviceTransportKeySPKI, ok1 := body.base64("device_transport_key")
	deviceTransportSignature, ok2 := body.string("device_transport_signature")
	attestation, ok3 := body.object("attestation")

	var format string

	if ok3 {
		format, ok3 = attestation.string("format")
	}

	if !ok1 || !ok2 || !ok3 || !mobile.IsBase64URL(deviceTransportSignature) {
		appWriteError(ctx, fasthttp.StatusBadRequest, appErrorInvalidRequest)

		return
	}

	approvalKeys, ok := appParseApprovalKeys(body, appApprovalCheckMinimum(ctx))
	if !ok {
		appWriteError(ctx, fasthttp.StatusBadRequest, appErrorInvalidRequest)

		return
	}

	preference, ok := appNoncePreference(body)
	if !ok {
		appWriteError(ctx, fasthttp.StatusBadRequest, appErrorInvalidRequest)

		return
	}

	nonceMode := mobile.PreferredNonceMode(preference, appNonceModes(ctx))

	key, err := appRegistrationServerPrivateKey(registration)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred confirming the mobile credential registration")

		return
	}

	fail := func(reason string) {
		if appRegistrationSettle(ctx, registration, model.MobileCredentialRegistrationStateVoided) {
			ctx.Logger.WithField(logging.FieldUsername, registration.Username).Infof("Mobile credential registration failed: %s", reason)

			appWriteError(ctx, fasthttp.StatusUnauthorized, appErrorBadSignature)
		}
	}

	if subtle.ConstantTimeCompare([]byte(mobile.CodeChallengeS256(verifier)), []byte(registration.CodeChallenge.String)) != 1 {
		fail("the verifier does not match the code challenge")

		return
	}

	registrationString := mobile.RegistrationString(registration.BaseURL, registration.Challenge.String, verifier,
		approvalKeys.thumbprint(mobile.ApprovalCheckBiometrics), mobile.Thumbprint(deviceTransportKeySPKI),
		approvalKeys.thumbprint(mobile.ApprovalCheckReauthentication), approvalKeys.thumbprint(mobile.ApprovalCheckNone), key.Thumbprint())

	keyID, _ := attestation.string("key_id")
	attestationObject, _ := attestation.string("attestation_object")

	if ctx.Providers.MobileCredential == nil {
		appWriteInternal(ctx, errors.New("the attestation verifier is not configured"), "Error occurred verifying the mobile credential attestation")

		return
	}

	result, err := ctx.Providers.MobileCredential.Verify(ctx, mobile.AttestationInput{
		Format:                      format,
		KeyID:                       keyID,
		AttestationObject:           attestationObject,
		DeviceChain:                 attestation.strings("device_certificate_chain"),
		DeviceReauthenticationChain: attestation.strings("device_reauthentication_certificate_chain"),
		DevicePresenceChain:         attestation.strings("device_presence_certificate_chain"),
		DeviceTransportChain:        attestation.strings("device_transport_certificate_chain"),
		DeviceKey:                   approvalKeys.spki(mobile.ApprovalCheckBiometrics),
		DeviceReauthenticationKey:   approvalKeys.spki(mobile.ApprovalCheckReauthentication),
		DevicePresenceKey:           approvalKeys.spki(mobile.ApprovalCheckNone),
		DeviceTransportKey:          deviceTransportKeySPKI,
		Challenge:                   registration.Challenge.String,
		RegistrationString:          registrationString,
	})
	if err != nil {
		fail("the attestation was not acceptable: " + err.Error())

		return
	}

	deviceTransportKey, err := mobile.ParseKey(key.Algorithm, deviceTransportKeySPKI)
	if err != nil {
		fail("the device transport key is not usable: " + err.Error())

		return
	}

	if reason := approvalKeys.verify(key.Algorithm, deviceTransportKeySPKI, registrationString); reason != "" {
		fail(reason)

		return
	}

	if !mobile.VerifySignature(deviceTransportKey, registrationString, deviceTransportSignature) {
		fail("the device transport signature is invalid")

		return
	}

	appRegistrationComplete(ctx, key, registration, id, nonceMode, result, approvalKeys, deviceTransportKeySPKI, now)
}

func appRegistrationComplete(ctx *middlewares.AutheliaCtx, key *mobile.ServerPrivateKey, registration *model.MobileCredentialRegistration, id, nonceMode string, result mobile.AttestationResult, approvalKeys appApprovalKeys, deviceTransportKeySPKI []byte, now time.Time) {
	deviceID, err := mobile.NewID()
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred generating the mobile credential id")

		return
	}

	pullID, err := mobile.NewID()
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred generating the mobile credential pull id")

		return
	}

	device := model.MobileCredential{
		CreatedAt:                 now,
		DeviceID:                  deviceID,
		Username:                  registration.Username,
		BaseURL:                   registration.BaseURL,
		Name:                      registration.DeviceName.String,
		Model:                     registration.DeviceModel.String,
		Platform:                  registration.DevicePlatform.String,
		DeviceKey:                 approvalKeys.spki(mobile.ApprovalCheckBiometrics),
		DeviceReauthenticationKey: approvalKeys.spki(mobile.ApprovalCheckReauthentication),
		DevicePresenceKey:         approvalKeys.spki(mobile.ApprovalCheckNone),
		DeviceTransportKey:        deviceTransportKeySPKI,
		ServerPrivateKey:          registration.ServerPrivateKey,
		ServerKeyID:               key.KeyID,
		KeyAlgorithm:              key.Algorithm,
		AttestationFormat:         result.Format,
		AttestationIdentity:       appNullString(appTruncate(result.Identity, appAttestationIdentityMaxLength)),
		AttestationDetail:         appNullString(appTruncate(result.Detail, appAttestationDetailMaxLength)),
		AttestationKeyID:          result.KeyID,
		PullIDCurrent:             mobile.HashID(pullID),
		NonceMode:                 nonceMode,
	}

	completed := *registration
	completed.State = model.MobileCredentialRegistrationStateCompleted
	completed.DeviceID = sql.NullString{String: deviceID, Valid: true}

	displayName := ctx.Configuration.MobileCredential.DisplayName
	if displayName == "" {
		displayName = schema.DefaultMobileCredentialConfiguration.DisplayName
	}

	claims, err := appResponseClaims(ctx, device.BaseURL, device.Username, deviceID, registration.BaseURL+appRegistrationConfirmPath+id, "", now)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred building the mobile credential registration response")

		return
	}

	token, err := key.Sign(mobile.ResponseTypeRegistration, appRegistrationConfirmResponse{
		ResponseClaims:        claims,
		RegistrationChallenge: registration.Challenge.String,
		BaseURL:               device.BaseURL,
		DeviceID:              deviceID,
		PullID:                pullID,
		Username:              device.Username,
		DisplayName:           displayName,
		NonceMode:             appEffectiveNonceMode(ctx, device.NonceMode),
		NonceModes:            appNonceModes(ctx),
		SignInEnabled:         appSignInEnabled(ctx),
		ApprovalCheckMinimum:  appApprovalCheckMinimum(ctx),
	})
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred signing the mobile credential registration response")

		return
	}

	provider := ctx.Providers.StorageProvider

	tx, err := provider.BeginTX(ctx)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred beginning the mobile credential registration transaction")

		return
	}

	updated, err := provider.UpdateMobileCredentialRegistration(tx, completed, model.MobileCredentialRegistrationStateBegun)
	if err == nil && updated {
		err = provider.SaveMobileCredential(tx, device)
	}

	if err != nil || !updated {
		_ = provider.Rollback(tx)

		if err != nil {
			appWriteInternal(ctx, err, "Error occurred completing the mobile credential registration")
		} else {
			appWriteError(ctx, fasthttp.StatusConflict, appErrorAlreadyUsed)
		}

		return
	}

	if err = provider.Commit(tx); err != nil {
		appWriteInternal(ctx, err, "Error occurred committing the mobile credential registration")

		return
	}

	ctx.Logger.WithFields(map[string]any{
		logging.FieldUsername: device.Username,
		appFieldDeviceID:      device.DeviceID,
		"attestation_format":  device.AttestationFormat,
		"attestation_id":      device.AttestationIdentity.String,
	}).Info("Mobile credential registration completed")

	ctxLogMobileCredentialEvent(ctx, &device, true)

	ctx.Logger = ctx.Logger.WithField(appFieldDeviceID, device.DeviceID)

	appWriteSigned(ctx, mobile.ResponseTypeRegistration, token, appResultRegistered)
}

// MobileCredentialChallengeCheckPOST handles the device request which checks for a pending challenge.
func MobileCredentialChallengeCheckPOST(ctx *middlewares.AutheliaCtx) {
	pullID := appUserValue(ctx, appUserValuePullID)

	if !appDevicePrecheck(ctx, pullID) {
		return
	}

	device, nonce, ok := appAuthenticate(ctx)
	if !ok {
		return
	}

	body, ok := appParseObject(ctx)
	if !ok {
		return
	}

	codeChallenge, ok := appCodeChallenge(body)
	if !ok {
		appWriteError(ctx, fasthttp.StatusBadRequest, appErrorInvalidRequest)

		return
	}

	key, err := appDeviceServerPrivateKey(device)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred checking for a mobile credential challenge")

		return
	}

	now := ctx.GetClock().Now()

	for attempt := 0; attempt < appPullIDAttempts; attempt++ {
		if attempt != 0 {
			if device, err = ctx.Providers.StorageProvider.LoadMobileCredentialByDeviceID(ctx, device.DeviceID); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					appAuthFailure(ctx, appErrorBadSignature, device.DeviceID, "the device was removed concurrently")
				} else {
					appWriteInternal(ctx, err, "Error occurred reloading the mobile credential")
				}

				return
			}
		}

		if appCheckAttempt(ctx, key, device, nonce, pullID, codeChallenge, now) {
			return
		}
	}

	ctx.Logger.Warn("Mobile credential check lost the pull id rotation race on every attempt")

	appWriteError(ctx, fasthttp.StatusNotFound, appErrorUnknown)
}

func appCheckAttempt(ctx *middlewares.AutheliaCtx, key *mobile.ServerPrivateKey, device *model.MobileCredential, nonce, pullID, codeChallenge string, now time.Time) (done bool) {
	provider := ctx.Providers.StorageProvider

	claims, err := appDeviceResponseClaims(ctx, device, nonce, now)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred building the mobile credential check response")

		return true
	}

	tx, err := provider.BeginTX(ctx)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred beginning the mobile credential check transaction")

		return true
	}

	next, outcome, err := appRotatePullID(tx, provider, device, pullID)

	switch {
	case err != nil:
		_ = provider.Rollback(tx)

		appWriteInternal(ctx, err, "Error occurred rotating the mobile credential pull id")

		return true
	case outcome == appRotationUnknown:
		_ = provider.Rollback(tx)

		appWriteError(ctx, fasthttp.StatusNotFound, appErrorUnknown)

		return true
	case outcome == appRotationLost:
		_ = provider.Rollback(tx)

		return false
	}

	var challenge *model.MobileCredentialChallenge

	minimum := appApprovalCheckMinimum(ctx)

	if appSignInEnabled(ctx) {
		if challenge, err = appBindPendingChallenge(tx, provider, device, codeChallenge, claims.JTI, minimum, now); err != nil {
			_ = provider.Rollback(tx)

			appWriteInternal(ctx, err, "Error occurred binding the pending mobile credential challenge")

			return true
		}
	}

	response := appCheckResponse{
		ResponseClaims:       claims,
		PullID:               next,
		NonceMode:            appEffectiveNonceMode(ctx, device.NonceMode),
		NonceModes:           appNonceModes(ctx),
		SignInEnabled:        appSignInEnabled(ctx),
		ApprovalCheckMinimum: minimum,
	}

	if challenge != nil {
		if response.Challenge, err = appNewCheckChallenge(challenge); err != nil {
			_ = provider.Rollback(tx)

			appWriteInternal(ctx, err, "Error occurred building the mobile credential check response")

			return true
		}
	}

	token, err := key.Sign(mobile.ResponseTypeChallenge, response)
	if err != nil {
		_ = provider.Rollback(tx)

		appWriteInternal(ctx, err, "Error occurred signing the mobile credential check response")

		return true
	}

	if err = provider.Commit(tx); err != nil {
		appWriteInternal(ctx, err, "Error occurred committing the mobile credential check")

		return true
	}

	result := appResultNoChallenge

	if challenge != nil {
		result = appResultChallenge
	}

	appWriteSigned(ctx, mobile.ResponseTypeChallenge, token, result)

	return true
}

// MobileCredentialChallengeConfirmPOST handles the device request which approves or denies a challenge.
func MobileCredentialChallengeConfirmPOST(ctx *middlewares.AutheliaCtx) {
	id := appUserValue(ctx, appUserValueID)

	if !appDevicePrecheck(ctx, id) {
		return
	}

	device, nonce, ok := appAuthenticate(ctx)
	if !ok {
		return
	}

	body, ok := appParseObject(ctx)
	if !ok {
		return
	}

	challenge, err := ctx.Providers.StorageProvider.LoadMobileCredentialChallengeByConfirmationID(ctx, id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		appWriteInternal(ctx, err, "Error occurred loading the mobile credential challenge")

		return
	}

	if err != nil || challenge.Username != device.Username {
		appWriteError(ctx, fasthttp.StatusNotFound, appErrorUnknown)

		return
	}

	decision, _ := body.string("decision")
	if decision != appDecisionApprove && decision != appDecisionDeny {
		appWriteError(ctx, fasthttp.StatusBadRequest, appErrorInvalidRequest)

		return
	}

	now := ctx.GetClock().Now()

	switch {
	case challenge.State == model.MobileCredentialChallengeStatePending && now.After(challenge.ExpiresAt):
		expired := *challenge
		expired.State = model.MobileCredentialChallengeStateExpired

		if _, err = ctx.Providers.StorageProvider.UpdateMobileCredentialChallenge(ctx, expired, model.MobileCredentialChallengeStatePending); err != nil {
			appWriteInternal(ctx, err, "Error occurred expiring the mobile credential challenge")

			return
		}

		ctx.Logger.Info("Mobile credential challenge rejected: the challenge expired")

		appWriteConfirmResult(ctx, device, nonce, id, appResultRejected, now)
	case challenge.State != model.MobileCredentialChallengeStatePending:
		ctx.Logger.Infof("Mobile credential challenge rejected: the challenge is already %s", challenge.State)

		appWriteConfirmResult(ctx, device, nonce, id, appResultRejected, now)
	default:
		appChallengeDecide(ctx, device, nonce, challenge, body, decision, now)
	}
}

func appWriteConfirmResult(ctx *middlewares.AutheliaCtx, device *model.MobileCredential, nonce, confirmationID, result string, now time.Time) {
	key, err := appDeviceServerPrivateKey(device)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred building the mobile credential confirmation response")

		return
	}

	claims, err := appDeviceResponseClaims(ctx, device, nonce, now)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred building the mobile credential confirmation response")

		return
	}

	token, err := key.Sign(mobile.ResponseTypeConfirmation, appConfirmResponse{ResponseClaims: claims, ConfirmationID: confirmationID, Result: result})
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred signing the mobile credential confirmation response")

		return
	}

	appWriteSigned(ctx, mobile.ResponseTypeConfirmation, token, result)
}

func appChallengeDecide(ctx *middlewares.AutheliaCtx, device *model.MobileCredential, nonce string, challenge *model.MobileCredentialChallenge, body appJSONObject, decision string, now time.Time) {
	state, reason := appChallengeEvaluate(device, challenge, body, decision)

	var level string

	if state == model.MobileCredentialChallengeStateApproved {
		level, _ = body.string("approval_check")
	}

	state, reason, settled, err := appChallengeSettle(ctx, device, challenge, state, reason, level, now)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred settling the mobile credential challenge")

		return
	}

	if !settled {
		ctx.Logger.Info("Mobile credential challenge rejected: the challenge was settled concurrently")

		appWriteConfirmResult(ctx, device, nonce, challenge.ConfirmationID, appResultRejected, now)

		return
	}

	var result string

	switch state {
	case model.MobileCredentialChallengeStateApproved:
		result = appResultApproved

		ctx.Logger.Info("Mobile credential challenge approved")
	case model.MobileCredentialChallengeStateDenied:
		result = appResultDenied

		ctx.Logger.Info("Mobile credential challenge denied")
	default:
		result = appResultRejected

		ctx.Logger.WithField(appFieldReason, reason).Info("Mobile credential challenge rejected")
	}

	doMarkAuthenticationAttemptWithRequest(ctx, state == model.MobileCredentialChallengeStateApproved,
		regulation.NewBan(regulation.BanTypeNone, challenge.Username, nil), regulation.AuthTypeApp, challenge.RequestedURL.String, "", nil)

	appWriteConfirmResult(ctx, device, nonce, challenge.ConfirmationID, result, now)
}

func appChallengeSettle(ctx *middlewares.AutheliaCtx, device *model.MobileCredential, challenge *model.MobileCredentialChallenge, state, reason, level string, now time.Time) (string, string, bool, error) {
	provider := ctx.Providers.StorageProvider

	decided := *challenge
	decided.State = state
	decided.DecidedAt = sql.NullTime{Time: now, Valid: true}
	decided.DecidedDeviceID = sql.NullString{String: device.DeviceID, Valid: true}
	decided.DecidedApprovalCheck = appNullString(level)

	updated, err := provider.UpdateMobileCredentialChallengeDecision(ctx, decided)
	if err != nil || updated {
		return state, reason, updated, err
	}

	current, err := provider.LoadMobileCredentialChallengeByConfirmationID(ctx, challenge.ConfirmationID)
	if err != nil {
		return state, reason, false, err
	}

	if current.State != model.MobileCredentialChallengeStatePending {
		return state, reason, false, nil
	}

	voided := *current
	voided.State = model.MobileCredentialChallengeStateVoided
	voided.DecidedAt = decided.DecidedAt
	voided.DecidedDeviceID = decided.DecidedDeviceID

	if updated, err = provider.UpdateMobileCredentialChallengeDecision(ctx, voided); err != nil {
		return state, reason, false, err
	}

	return model.MobileCredentialChallengeStateVoided, "the binding changed concurrently", updated, nil
}

func appChallengeEvaluate(device *model.MobileCredential, challenge *model.MobileCredentialChallenge, body appJSONObject, decision string) (state, reason string) {
	verifier, ok := body.string("verifier")

	switch {
	case !ok || !mobile.IsValidVerifier(verifier):
		return model.MobileCredentialChallengeStateVoided, "verifier is malformed"
	case !challenge.BoundDeviceID.Valid || !challenge.BoundJTI.Valid:
		return model.MobileCredentialChallengeStateVoided, "no binding"
	case challenge.BoundDeviceID.String != device.DeviceID:
		return model.MobileCredentialChallengeStateVoided, "bound to another device"
	case subtle.ConstantTimeCompare([]byte(mobile.CodeChallengeS256(verifier)), []byte(challenge.BoundCodeChallenge.String)) != 1:
		return model.MobileCredentialChallengeStateVoided, "verifier mismatch"
	case decision == appDecisionDeny:
		return model.MobileCredentialChallengeStateDenied, ""
	}

	level, reason := appApprovalCheck(device, challenge, body)
	if reason != "" {
		return model.MobileCredentialChallengeStateVoided, reason
	}

	signature, ok := body.string("signature")
	if !ok || !mobile.IsBase64URL(signature) {
		return model.MobileCredentialChallengeStateVoided, "signature is malformed"
	}

	approvalKey, err := mobile.ParseKey(device.KeyAlgorithm, device.ApprovalKey(level))
	if err != nil {
		return model.MobileCredentialChallengeStateVoided, "stored approval key is not usable"
	}

	message := mobile.ApprovalString(device.BaseURL, device.DeviceID, challenge.Challenge, challenge.Number, verifier, challenge.BoundJTI.String)

	if !mobile.VerifySignature(approvalKey, message, signature) {
		return model.MobileCredentialChallengeStateVoided, "bad signature"
	}

	return model.MobileCredentialChallengeStateApproved, ""
}

func appApprovalCheck(device *model.MobileCredential, challenge *model.MobileCredentialChallenge, body appJSONObject) (level, reason string) {
	level, ok := body.string("approval_check")

	switch {
	case !ok || !mobile.IsApprovalCheck(level):
		return "", "approval check is missing or unknown"
	case !challenge.BoundApprovalCheckMinimum.Valid || !mobile.MeetsApprovalCheck(level, challenge.BoundApprovalCheckMinimum.String):
		return "", "approval check is below the minimum recorded at binding"
	case len(device.ApprovalKey(level)) == 0:
		return "", "no approval key for the approval check"
	default:
		return level, ""
	}
}

// MobileCredentialDELETE handles the device request which removes the device.
func MobileCredentialDELETE(ctx *middlewares.AutheliaCtx) {
	if !appDevicePrecheck(ctx) {
		return
	}

	device, nonce, ok := appAuthenticate(ctx)
	if !ok {
		return
	}

	key, err := appDeviceServerPrivateKey(device)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred removing the mobile credential")

		return
	}

	claims, err := appDeviceResponseClaims(ctx, device, nonce, ctx.GetClock().Now())
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred building the mobile credential deletion response")

		return
	}

	token, err := key.Sign(mobile.ResponseTypeDeletion, appDeletionResponse{ResponseClaims: claims, Result: appResultDeleted})
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred signing the mobile credential deletion response")

		return
	}

	if err = ctx.Providers.StorageProvider.DeleteMobileCredential(ctx, device.DeviceID); err != nil {
		appWriteInternal(ctx, err, "Error occurred removing the mobile credential")

		return
	}

	ctx.Logger.Info("Mobile credential removed by the device")

	ctxLogMobileCredentialEvent(ctx, device, false)

	appWriteSigned(ctx, mobile.ResponseTypeDeletion, token, appResultDeleted)
}

func appAttestationMode(ctx *middlewares.AutheliaCtx) string {
	switch mode := ctx.Configuration.MobileCredential.Attestation.Mode; mode {
	case schema.MobileCredentialAttestationModeNone, schema.MobileCredentialAttestationModePreferred:
		return mode
	default:
		return schema.MobileCredentialAttestationModeRequired
	}
}

func appRegistrationCodeUsable(ctx *middlewares.AutheliaCtx, registration *model.MobileCredentialRegistration, now time.Time) bool {
	if registration.BegunAt.Valid {
		appWriteError(ctx, fasthttp.StatusConflict, appErrorAlreadyUsed)

		return false
	}

	switch registration.State {
	case model.MobileCredentialRegistrationStateIssued:
		if now.After(registration.ExpiresAt) {
			expired := *registration
			expired.State = model.MobileCredentialRegistrationStateExpired

			if _, err := ctx.Providers.StorageProvider.UpdateMobileCredentialRegistration(ctx, expired, model.MobileCredentialRegistrationStateIssued); err != nil {
				appWriteInternal(ctx, err, "Error occurred expiring the mobile credential registration code")

				return false
			}

			appWriteError(ctx, fasthttp.StatusGone, appErrorExpired)

			return false
		}

		return true
	case model.MobileCredentialRegistrationStateCancelled:
		appWriteError(ctx, fasthttp.StatusNotFound, appErrorUnknown)
	case model.MobileCredentialRegistrationStateExpired:
		appWriteError(ctx, fasthttp.StatusGone, appErrorExpired)
	default:
		appWriteError(ctx, fasthttp.StatusConflict, appErrorAlreadyUsed)
	}

	return false
}

func appRegistrationSettle(ctx *middlewares.AutheliaCtx, registration *model.MobileCredentialRegistration, state string) bool {
	settled := *registration
	settled.State = state

	updated, err := ctx.Providers.StorageProvider.UpdateMobileCredentialRegistration(ctx, settled, model.MobileCredentialRegistrationStateBegun)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred updating the mobile credential registration session")

		return false
	}

	if !updated {
		appWriteError(ctx, fasthttp.StatusConflict, appErrorAlreadyUsed)

		return false
	}

	return true
}

const (
	appRotationRotated = iota
	appRotationUnknown
	appRotationLost
)

func appRotatePullID(tx context.Context, provider storage.Provider, device *model.MobileCredential, pullID string) (next string, outcome int, err error) {
	hash := mobile.HashID(pullID)

	var previous []byte

	switch {
	case subtle.ConstantTimeCompare(hash, device.PullIDCurrent) == 1:
		previous = device.PullIDCurrent
	case len(device.PullIDPrevious) != 0 && subtle.ConstantTimeCompare(hash, device.PullIDPrevious) == 1:
		previous = device.PullIDPrevious
	default:
		return "", appRotationUnknown, nil
	}

	if next, err = mobile.NewID(); err != nil {
		return "", appRotationLost, err
	}

	updated, err := provider.UpdateMobileCredentialPullIDs(tx, device.ID, device.PullIDCurrent, mobile.HashID(next), previous)

	switch {
	case err != nil:
		return "", appRotationLost, err
	case updated:
		return next, appRotationRotated, nil
	default:
		return "", appRotationLost, nil
	}
}

func appBindPendingChallenge(tx context.Context, provider storage.Provider, device *model.MobileCredential, codeChallenge, jti, minimum string, now time.Time) (*model.MobileCredentialChallenge, error) {
	challenge, err := provider.LoadMobileCredentialChallengePending(tx, device.Username, now)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, err
	}

	challenge.BoundDeviceID = sql.NullString{String: device.DeviceID, Valid: true}
	challenge.BoundCodeChallenge = sql.NullString{String: codeChallenge, Valid: true}
	challenge.BoundJTI = sql.NullString{String: jti, Valid: true}
	challenge.BoundApprovalCheckMinimum = sql.NullString{String: minimum, Valid: true}

	updated, err := provider.UpdateMobileCredentialChallenge(tx, *challenge, model.MobileCredentialChallengeStatePending)
	if err != nil {
		return nil, err
	}

	if updated {
		return challenge, nil
	}

	current, err := provider.LoadMobileCredentialChallengeByConfirmationID(tx, challenge.ConfirmationID)
	if err != nil {
		return nil, err
	}

	if current.State == model.MobileCredentialChallengeStatePending && current.BoundDeviceID == challenge.BoundDeviceID && current.BoundCodeChallenge == challenge.BoundCodeChallenge && current.BoundJTI == challenge.BoundJTI && current.BoundApprovalCheckMinimum == challenge.BoundApprovalCheckMinimum {
		return current, nil
	}

	return nil, nil
}

func appChallengeDetails(challenge *model.MobileCredentialChallenge) map[string]any {
	details := map[string]any{"requested_at": challenge.CreatedAt.Unix()}

	for key, value := range map[string]sql.NullString{
		"portal_url":    challenge.PortalURL,
		"requested_url": challenge.RequestedURL,
		"remote_ip":     challenge.RemoteIP,
		"user_agent":    challenge.UserAgent,
	} {
		if value.Valid {
			details[key] = value.String
		}
	}

	return details
}

// MobileCredentialNonceModePOST handles the device request which changes the sign in nonce mode of the device.
func MobileCredentialNonceModePOST(ctx *middlewares.AutheliaCtx) {
	if !appDevicePrecheck(ctx) {
		return
	}

	device, nonce, ok := appAuthenticate(ctx)
	if !ok {
		return
	}

	if !appSignInEnabled(ctx) {
		ctx.Logger.Info("Mobile credential nonce mode change refused as sign in with the app is disabled")

		appWriteError(ctx, fasthttp.StatusForbidden, appErrorSignInDisabled)

		return
	}

	body, ok := appParseObject(ctx)
	if !ok {
		return
	}

	mode, ok := body.string("nonce_mode")
	if !ok || !mobile.IsNonceMode(mode) {
		appWriteError(ctx, fasthttp.StatusBadRequest, appErrorInvalidRequest)

		return
	}

	key, err := appDeviceServerPrivateKey(device)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred changing the mobile credential nonce mode")

		return
	}

	modes := appNonceModes(ctx)
	result := appResultUnsupported

	if slices.Contains(modes, mode) {
		if err = ctx.Providers.StorageProvider.UpdateMobileCredentialNonceMode(ctx, device.Username, device.ID, mode); err != nil {
			appWriteInternal(ctx, err, "Error occurred changing the mobile credential nonce mode")

			return
		}

		device.NonceMode = mode
		result = appResultUpdated
	}

	claims, err := appDeviceResponseClaims(ctx, device, nonce, ctx.GetClock().Now())
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred building the mobile credential nonce mode response")

		return
	}

	token, err := key.Sign(mobile.ResponseTypeNonceMode, appNonceModeResponse{
		ResponseClaims: claims,
		Result:         result,
		NonceMode:      mobile.EffectiveNonceMode(device.NonceMode, modes),
		NonceModes:     modes,
	})
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred signing the mobile credential nonce mode response")

		return
	}

	ctx.Logger.WithField("nonce_mode", mode).Infof("Mobile credential nonce mode change %s", result)

	appWriteSigned(ctx, mobile.ResponseTypeNonceMode, token, result)
}

func appNewCheckChallenge(challenge *model.MobileCredentialChallenge) (*appCheckChallenge, error) {
	check := &appCheckChallenge{
		Challenge:      challenge.Challenge,
		ConfirmationID: challenge.ConfirmationID,
		ExpiresAt:      challenge.ExpiresAt.Unix(),
		NonceMode:      appChallengeNonceMode(challenge),
		Details:        appChallengeDetails(challenge),
	}

	switch check.NonceMode {
	case mobile.NonceModeNone:
		return check, nil
	case mobile.NonceModePictures:
		pictures, err := mobile.ParsePictures(challenge.Pictures.String)
		if err != nil {
			return nil, err
		}

		check.Pictures = pictures

		return check, nil
	}

	length := challenge.NonceLength

	check.NonceLength = &length

	return check, nil
}
