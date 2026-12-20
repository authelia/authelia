// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mobile"
	"github.com/authelia/authelia/v4/internal/model"
)

const (
	appErrorInvalidRequest = "invalid_request"
	appErrorBadSignature   = "bad_signature"
	appErrorStaleTimestamp = "stale_timestamp"
	appErrorReplay         = "replay"
	appErrorUnknown        = "unknown"
	appErrorAlreadyUsed    = "already_used"
	appErrorExpired        = "expired"
	appErrorRateLimited    = "rate_limited"
	appErrorInternal       = "internal"
	appErrorSignInDisabled = "sign_in_disabled"

	appErrorUnsupportedKeyAlgorithm = "unsupported_key_algorithm"

	appResultApproved    = "approved"
	appResultDenied      = "denied"
	appResultRejected    = "rejected"
	appResultDeleted     = "deleted"
	appResultUpdated     = "updated"
	appResultUnsupported = "unsupported"

	appResultBegun       = "begun"
	appResultRegistered  = "registered"
	appResultChallenge   = "challenge"
	appResultNoChallenge = "none"

	appDecisionApprove = "approve"
	appDecisionDeny    = "deny"

	appCodeChallengeMethodS256 = "S256"

	appFieldDeviceID = "device_id"
	appFieldReason   = "reason"
	appFieldJTI      = "jti"
	appFieldResult   = "result"
	appFieldType     = "type"

	appDeviceInfoMaxLength          = 64
	appDevicePlatformMaxLength      = 16
	appAttestationIdentityMaxLength = 255
	appAttestationDetailMaxLength   = 32
	appLastUsedInterval             = time.Minute
	appPullIDAttempts               = 3
)

var appContentTypeJSON = []byte("application/json")

type appErrorResponse struct {
	Error      string `json:"error"`
	ServerTime int64  `json:"server_time"`
}

type appJSONObject map[string]json.RawMessage

// MobileCredentialUnknown answers a request to a device endpoint path which matches no route.
func MobileCredentialUnknown(ctx *middlewares.AutheliaCtx) {
	if appDevicePrecheck(ctx) {
		appWriteError(ctx, fasthttp.StatusNotFound, appErrorUnknown)
	}
}

// MobileCredentialRateLimited answers a rate limited request to a device endpoint.
func MobileCredentialRateLimited(ctx *middlewares.AutheliaCtx, retryAfter time.Duration) {
	ctx.Response.Header.Set(fasthttp.HeaderRetryAfter, strconv.Itoa(int((retryAfter+time.Second-1)/time.Second)))

	appWriteError(ctx, fasthttp.StatusTooManyRequests, appErrorRateLimited)
}

func appServerTime(ctx *middlewares.AutheliaCtx) int64 {
	return ctx.GetClock().Now().Unix()
}

func appWriteJSON(ctx *middlewares.AutheliaCtx, status int, body any) {
	data, err := json.Marshal(body)
	if err != nil {
		ctx.Logger.WithError(err).Error("Error occurred encoding the mobile credential response")

		status = fasthttp.StatusInternalServerError
		data, _ = json.Marshal(appErrorResponse{Error: appErrorInternal, ServerTime: appServerTime(ctx)})
	}

	ctx.SetStatusCode(status)
	ctx.SetContentTypeBytes(appContentTypeJSON)
	ctx.SetBody(data)
}

func appRegistrationPrivateKey(registration *model.MobileCredentialRegistration) (*mobile.ServerPrivateKey, error) {
	if len(registration.RegistrationPrivateKey) == 0 || !registration.RegistrationKeyID.Valid {
		return nil, errors.New("the mobile credential registration has no registration private key")
	}

	return mobile.ParseServerPrivateKey(mobile.KeyAlgorithmES256, registration.RegistrationKeyID.String, registration.RegistrationPrivateKey)
}

func appRegistrationServerPrivateKey(registration *model.MobileCredentialRegistration) (*mobile.ServerPrivateKey, error) {
	if len(registration.ServerPrivateKey) == 0 || !registration.ServerKeyID.Valid || !registration.KeyAlgorithm.Valid {
		return nil, errors.New("the mobile credential registration has no server private key")
	}

	return mobile.ParseServerPrivateKey(registration.KeyAlgorithm.String, registration.ServerKeyID.String, registration.ServerPrivateKey)
}

func appDeviceServerPrivateKey(device *model.MobileCredential) (*mobile.ServerPrivateKey, error) {
	if len(device.ServerPrivateKey) == 0 || device.ServerKeyID == "" {
		return nil, errors.New("the mobile credential has no server private key")
	}

	return mobile.ParseServerPrivateKey(device.KeyAlgorithm, device.ServerKeyID, device.ServerPrivateKey)
}

func appBeginClaims(ctx *middlewares.AutheliaCtx, baseURL, registrationURL string, now time.Time) (claims mobile.BeginClaims, err error) {
	if claims.Issuer, err = mobile.Origin(baseURL); err != nil {
		return claims, err
	}

	if claims.JTI, err = mobile.NewID(); err != nil {
		return claims, err
	}

	ctx.Logger = ctx.Logger.WithField(appFieldJTI, claims.JTI)

	claims.IssuedAt = now.Unix()
	claims.ExpiresAt = now.Add(mobile.ResponseLifespan).Unix()
	claims.Method = fasthttp.MethodPost
	claims.URL = registrationURL

	return claims, nil
}

func appDeviceResponseClaims(ctx *middlewares.AutheliaCtx, device *model.MobileCredential, nonce string, now time.Time) (claims mobile.ResponseClaims, err error) {
	requestURL, err := appSignedURL(ctx)
	if err != nil {
		return claims, err
	}

	return appResponseClaims(ctx, device.BaseURL, device.Username, device.DeviceID, requestURL, nonce, now)
}

func appResponseClaims(ctx *middlewares.AutheliaCtx, baseURL, username, deviceID, requestURL, nonce string, now time.Time) (claims mobile.ResponseClaims, err error) {
	if claims.Issuer, err = mobile.Origin(baseURL); err != nil {
		return claims, err
	}

	if claims.JTI, err = mobile.NewID(); err != nil {
		return claims, err
	}

	ctx.Logger = ctx.Logger.WithField(appFieldJTI, claims.JTI)

	claims.IssuedAt = now.Unix()
	claims.ExpiresAt = now.Add(mobile.ResponseLifespan).Unix()
	claims.Subject = username
	claims.Audience = deviceID
	claims.Method = string(ctx.Method())
	claims.URL = requestURL
	claims.RequestNonce = nonce

	return claims, nil
}

func appWriteSigned(ctx *middlewares.AutheliaCtx, typ, token, result string) {
	ctx.Logger.WithFields(map[string]any{appFieldResult: result, appFieldType: typ}).Info("Mobile credential request completed")

	ctx.SetStatusCode(fasthttp.StatusOK)
	ctx.SetContentType("application/" + typ)
	ctx.SetBodyString(token)
}

func appWriteError(ctx *middlewares.AutheliaCtx, status int, code string) {
	appWriteJSON(ctx, status, appErrorResponse{Error: code, ServerTime: appServerTime(ctx)})
}

func appWriteInternal(ctx *middlewares.AutheliaCtx, err error, message string) {
	ctx.Logger.WithError(err).Error(message)

	appWriteError(ctx, fasthttp.StatusInternalServerError, appErrorInternal)
}

func appRawTarget(ctx *middlewares.AutheliaCtx) string {
	if uri, ok := ctx.UserValue(middlewares.UserValueKeyRawURI).(string); ok {
		return uri
	}

	return string(ctx.RequestURI())
}

func appRouterPath(ctx *middlewares.AutheliaCtx) string {
	if ctx.Configuration.Server.Address == nil {
		return ""
	}

	if p := ctx.Configuration.Server.Address.RouterPath(); p != "/" {
		return p
	}

	return ""
}

func appDevicePrecheck(ctx *middlewares.AutheliaCtx, params ...string) bool {
	raw := appRawTarget(ctx)

	if (appRouterPath(ctx) != "" && ctx.BasePath() == "") || strings.ContainsAny(raw, "?#") {
		appWriteError(ctx, fasthttp.StatusNotFound, appErrorUnknown)

		return false
	}

	if len(ctx.PostBody()) > mobile.MaxBodySize {
		ctx.SetConnectionClose()

		appWriteError(ctx, fasthttp.StatusBadRequest, appErrorInvalidRequest)

		return false
	}

	if raw != ctx.BasePath()+string(ctx.Path()) {
		appWriteError(ctx, fasthttp.StatusNotFound, appErrorUnknown)

		return false
	}

	for _, param := range params {
		if !mobile.IsValidID(param) {
			appWriteError(ctx, fasthttp.StatusNotFound, appErrorUnknown)

			return false
		}
	}

	return true
}

func appUserValue(ctx *middlewares.AutheliaCtx, key string) string {
	value, _ := ctx.UserValue(key).(string)

	return value
}

func appParseObject(ctx *middlewares.AutheliaCtx) (appJSONObject, bool) {
	var object appJSONObject

	if err := json.Unmarshal(ctx.PostBody(), &object); err != nil || object == nil {
		appWriteError(ctx, fasthttp.StatusBadRequest, appErrorInvalidRequest)

		return nil, false
	}

	return object, true
}

func (o appJSONObject) string(key string) (string, bool) {
	raw, ok := o[key]
	if !ok {
		return "", false
	}

	var value string

	if err := json.Unmarshal(raw, &value); err != nil {
		return "", false
	}

	return value, true
}

func (o appJSONObject) object(key string) (appJSONObject, bool) {
	raw, ok := o[key]
	if !ok {
		return nil, false
	}

	var value appJSONObject

	if err := json.Unmarshal(raw, &value); err != nil || value == nil {
		return nil, false
	}

	return value, true
}

func (o appJSONObject) strings(key string) []string {
	raw, ok := o[key]
	if !ok {
		return nil
	}

	var value []string

	if err := json.Unmarshal(raw, &value); err != nil {
		return nil
	}

	return value
}

func (o appJSONObject) base64(key string) ([]byte, bool) {
	value, ok := o.string(key)
	if !ok || !mobile.IsBase64URL(value) {
		return nil, false
	}

	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, false
	}

	return decoded, true
}

func appCodeChallenge(o appJSONObject) (string, bool) {
	codeChallenge, ok := o.string("code_challenge")
	if !ok || !mobile.IsValidCodeChallenge(codeChallenge) {
		return "", false
	}

	if method, ok := o.string("code_challenge_method"); !ok || method != appCodeChallengeMethodS256 {
		return "", false
	}

	return codeChallenge, true
}

func appTruncate(value string, length int) string {
	if utf8.RuneCountInString(value) <= length {
		return value
	}

	return string([]rune(value)[:length])
}

func appNullString(value string) sql.NullString {
	return sql.NullString{String: value, Valid: value != ""}
}

func appSignedURL(ctx *middlewares.AutheliaCtx) (string, error) {
	host := ctx.GetXForwardedHost()
	if len(host) == 0 {
		return "", middlewares.ErrMissingXForwardedHost
	}

	return strings.ToLower(string(ctx.XForwardedProto())) + "://" + strings.ToLower(string(host)) + appRawTarget(ctx), nil
}

func appAuthFailure(ctx *middlewares.AutheliaCtx, code, deviceID, reason string) {
	ctx.Logger.WithFields(map[string]any{appFieldDeviceID: deviceID, appFieldReason: reason}).Infof("Mobile credential request authentication failed with '%s'", code)

	appWriteError(ctx, fasthttp.StatusUnauthorized, code)
}

func appAuthenticate(ctx *middlewares.AutheliaCtx) (device *model.MobileCredential, nonce string, ok bool) {
	auth, err := mobile.ParseAuthorization(ctx.Request.Header.Peek(fasthttp.HeaderAuthorization))
	if err != nil {
		appAuthFailure(ctx, appErrorBadSignature, "", err.Error())

		return nil, "", false
	}

	now := ctx.GetClock().Now()

	if skew := now.Unix() - auth.Time.Unix(); skew > int64(mobile.TimestampSkew/time.Second) || -skew > int64(mobile.TimestampSkew/time.Second) {
		appAuthFailure(ctx, appErrorStaleTimestamp, auth.DeviceID, "timestamp is outside the permitted skew")

		return nil, "", false
	}

	if device, err = ctx.Providers.StorageProvider.LoadMobileCredentialByDeviceID(ctx, auth.DeviceID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			appAuthFailure(ctx, appErrorBadSignature, auth.DeviceID, "unknown device")
		} else {
			appWriteInternal(ctx, err, "Error occurred loading the mobile credential")
		}

		return nil, "", false
	}

	if _, err = base64.RawURLEncoding.DecodeString(auth.Signature); err != nil {
		appAuthFailure(ctx, appErrorBadSignature, auth.DeviceID, "signature is not valid base64url")

		return nil, "", false
	}

	requestURL, err := appSignedURL(ctx)
	if err != nil {
		appAuthFailure(ctx, appErrorBadSignature, auth.DeviceID, "the request url could not be determined: "+err.Error())

		return nil, "", false
	}

	transport, err := mobile.ParseKey(device.KeyAlgorithm, device.DeviceTransportKey)
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred parsing the stored mobile credential transport public key")

		return nil, "", false
	}

	message := mobile.RequestString(device.BaseURL, auth.DeviceID, string(ctx.Method()), requestURL, auth.Timestamp, auth.Nonce, mobile.BodyHash(ctx.PostBody()))

	if !mobile.VerifySignature(transport, message, auth.Signature) {
		appAuthFailure(ctx, appErrorBadSignature, auth.DeviceID, "bad request signature")

		return nil, "", false
	}

	inserted, err := ctx.Providers.StorageProvider.SaveMobileCredentialRequestNonce(ctx, auth.DeviceID, auth.Nonce, now.Add(mobile.ReplayRetention))
	if err != nil {
		appWriteInternal(ctx, err, "Error occurred saving the mobile credential request nonce")

		return nil, "", false
	}

	if !inserted {
		appAuthFailure(ctx, appErrorReplay, auth.DeviceID, "request nonce was already used")

		return nil, "", false
	}

	if !device.LastUsedAt.Valid || now.Sub(device.LastUsedAt.Time) >= appLastUsedInterval {
		if err = ctx.Providers.StorageProvider.UpdateMobileCredentialLastUsed(ctx, device.ID, now); err != nil {
			ctx.Logger.WithError(err).WithField(appFieldDeviceID, device.DeviceID).Error("Error occurred updating the mobile credential last used time")
		}
	}

	ctx.Logger = ctx.Logger.WithFields(map[string]any{logging.FieldUsername: device.Username, appFieldDeviceID: device.DeviceID})

	return device, auth.Nonce, true
}

func ctxLogMobileCredentialEvent(ctx *middlewares.AutheliaCtx, device *model.MobileCredential, added bool) {
	description, suffix := eventLogAction2FARemoved, eventEmailAction2FARemovedSuffix

	if added {
		description, suffix = eventLogAction2FAAdded, eventEmailAction2FAAddedSuffix
	}

	body := emailEventBody{
		Prefix: eventEmailAction2FAPrefix,
		Body:   eventEmailAction2FABody,
		Suffix: suffix,
	}

	ctxLogEvent(ctx, device.Username, description, body, map[string]any{eventLogKeyAction: description, eventLogKeyCategory: eventLogCategoryMobileCredential, eventLogKeyDescription: device.Name})
}

func appNonceModes(ctx *middlewares.AutheliaCtx) []string {
	config := ctx.Configuration.MobileCredential

	return mobile.NonceModes(config.DisablePictures, config.EnableApproveOnly, config.SignInNonceLength)
}

func appApprovalCheckMinimum(ctx *middlewares.AutheliaCtx) string {
	return mobile.MinimumApprovalCheck(ctx.Configuration.MobileCredential.EnforceReauthentication, ctx.Configuration.MobileCredential.EnforceBiometrics)
}

type appApprovalKey struct {
	level     string
	spki      []byte
	signature string
}

type appApprovalKeys []appApprovalKey

var appApprovalKeyFields = []struct{ level, prefix string }{
	{mobile.ApprovalCheckNone, "device_presence"},
	{mobile.ApprovalCheckReauthentication, "device_reauthentication"},
	{mobile.ApprovalCheckBiometrics, "device"},
}

func appParseApprovalKeys(body appJSONObject, minimum string) (keys appApprovalKeys, ok bool) {
	var meets bool

	for _, field := range appApprovalKeyFields {
		_, hasKey := body[field.prefix+"_key"]
		_, hasSignature := body[field.prefix+"_signature"]

		if hasKey != hasSignature {
			return nil, false
		}

		if !hasKey {
			continue
		}

		spki, ok1 := body.base64(field.prefix + "_key")
		signature, ok2 := body.string(field.prefix + "_signature")

		if !ok1 || !ok2 || !mobile.IsBase64URL(signature) {
			return nil, false
		}

		keys = append(keys, appApprovalKey{level: field.level, spki: spki, signature: signature})

		meets = meets || mobile.MeetsApprovalCheck(field.level, minimum)
	}

	return keys, meets
}

func (k appApprovalKeys) spki(level string) []byte {
	for _, key := range k {
		if key.level == level {
			return key.spki
		}
	}

	return nil
}

func (k appApprovalKeys) thumbprint(level string) string {
	if spki := k.spki(level); spki != nil {
		return mobile.Thumbprint(spki)
	}

	return ""
}

func (k appApprovalKeys) verify(algorithm string, transport []byte, message string) (reason string) {
	seen := [][]byte{transport}

	for _, key := range k {
		parsed, err := mobile.ParseKey(algorithm, key.spki)
		if err != nil {
			return fmt.Sprintf("the %s approval key is not usable: %s", key.level, err)
		}

		for _, other := range seen {
			if bytes.Equal(other, key.spki) {
				return fmt.Sprintf("the %s approval key is identical to another key", key.level)
			}
		}

		seen = append(seen, key.spki)

		if !mobile.VerifySignature(parsed, message, key.signature) {
			return fmt.Sprintf("the %s approval key signature is invalid", key.level)
		}
	}

	return ""
}

func appSignInEnabled(ctx *middlewares.AutheliaCtx) bool {
	return !ctx.Configuration.MobileCredential.DisableSignIn
}

func appEffectiveNonceMode(ctx *middlewares.AutheliaCtx, mode string) string {
	return mobile.EffectiveNonceMode(mode, appNonceModes(ctx))
}

func appChallengeNonceMode(challenge *model.MobileCredentialChallenge) string {
	switch challenge.NonceMode {
	case mobile.NonceModePictures, mobile.NonceModeNone:
		return challenge.NonceMode
	default:
		return mobile.NonceModeNumber
	}
}

func appSignInNonceMode(ctx *middlewares.AutheliaCtx, devices []model.MobileCredential) string {
	offered := appNonceModes(ctx)
	modes := make([]string, len(devices))

	for i, device := range devices {
		modes[i] = mobile.EffectiveNonceMode(device.NonceMode, offered)
	}

	return mobile.SharedNonceMode(modes)
}

func appNoncePreference(body appJSONObject) ([]string, bool) {
	preference, ok := appStringList(body, "nonce_preference")
	if !ok {
		return nil, false
	}

	return preference, mobile.IsValidNoncePreference(preference)
}

// appStringList returns the array of strings at the key, and false when the key is missing or its value is not an
// array of which every member is a string.
func appStringList(body appJSONObject, key string) ([]string, bool) {
	raw, ok := body[key]
	if !ok {
		return nil, false
	}

	var values []json.RawMessage

	if err := json.Unmarshal(raw, &values); err != nil || values == nil {
		return nil, false
	}

	list := make([]string, len(values))

	for i, value := range values {
		if err := json.Unmarshal(value, &list[i]); err != nil || !bytes.HasPrefix(bytes.TrimSpace(value), []byte(`"`)) {
			return nil, false
		}
	}

	return list, true
}
