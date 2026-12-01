// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mobile"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/regulation"
	"github.com/authelia/authelia/v4/internal/session"
)

const (
	appPortalStatePending  = "pending"
	appPortalStateDenied   = "denied"
	appPortalStateRejected = "rejected"

	appConsumeGrace = time.Minute
)

type appChallengePOSTResponse struct {
	NonceMode   string `json:"nonce_mode"`
	Number      string `json:"number"`
	NonceLength int    `json:"nonce_length"`
	Pictures    []int  `json:"pictures,omitempty"`
	ExpiresAt   int64  `json:"expires_at"`
}

type appStatusResponse struct {
	State string `json:"state"`
}

// MobileCredentialPOST creates an Authelia app second factor challenge for the session.
func MobileCredentialPOST(ctx *middlewares.AutheliaCtx) {
	bodyJSON, ok := appParseSignBody(ctx)
	if !ok {
		return
	}

	userSession, ok := appPortalSession(ctx, "creating the mobile credential challenge", fasthttp.StatusUnauthorized, messageMFAValidationFailed)
	if !ok {
		return
	}

	if !appSignInEnabled(ctx) {
		ctx.Logger.WithField(logging.FieldUsername, userSession.Username).Error("Error occurred creating the mobile credential challenge: sign in with the app is disabled")

		respondUnauthorized(ctx, messageMFAValidationFailed)

		return
	}

	if !appCheckRegulation(ctx, userSession.Username) {
		return
	}

	devices, err := ctx.Providers.StorageProvider.LoadMobileCredentialsByUsername(ctx, userSession.Username)
	if err != nil {
		appPortalError(ctx, err, "Error occurred loading the mobile credentials", fasthttp.StatusUnauthorized, messageMFAValidationFailed)

		return
	}

	if len(devices) == 0 {
		ctx.Logger.WithField(logging.FieldUsername, userSession.Username).Error("Error occurred creating the mobile credential challenge: the user has no registered mobile credentials")

		respondUnauthorized(ctx, messageMFAValidationFailed)

		return
	}

	binding, ok := appPortalBindingEnsure(ctx, &userSession, "creating the mobile credential challenge", fasthttp.StatusUnauthorized, messageMFAValidationFailed)
	if !ok {
		return
	}

	challenge, err := appNewChallenge(ctx, userSession.Username, devices, binding, bodyJSON.TargetURL)
	if err != nil {
		appPortalError(ctx, err, "Error occurred generating the mobile credential challenge", fasthttp.StatusUnauthorized, messageMFAValidationFailed)

		return
	}

	if err = appReplaceChallenge(ctx, binding, challenge); err != nil {
		appPortalError(ctx, err, "Error occurred saving the mobile credential challenge", fasthttp.StatusUnauthorized, messageMFAValidationFailed)

		return
	}

	ctx.Logger.WithFields(map[string]any{
		logging.FieldUsername: userSession.Username,
		"portal_url":          challenge.PortalURL.String,
		"requested_url":       challenge.RequestedURL.String,
	}).Info("Mobile credential challenge created")

	response, err := appNewChallengePOSTResponse(challenge)
	if err != nil {
		appPortalError(ctx, err, "Error occurred building the mobile credential challenge response", fasthttp.StatusUnauthorized, messageMFAValidationFailed)

		return
	}

	appPortalJSON(ctx, response, messageMFAValidationFailed)
}

func appReplaceChallenge(ctx *middlewares.AutheliaCtx, binding []byte, challenge model.MobileCredentialChallenge) (err error) {
	provider := ctx.Providers.StorageProvider

	tx, err := provider.BeginTX(ctx)
	if err != nil {
		return fmt.Errorf("error beginning the transaction: %w", err)
	}

	if err = provider.VoidMobileCredentialChallengesByPortalBinding(tx, binding); err != nil {
		_ = provider.Rollback(tx)

		return fmt.Errorf("error voiding the previous challenges: %w", err)
	}

	if err = provider.SaveMobileCredentialChallenge(tx, challenge); err != nil {
		_ = provider.Rollback(tx)

		return fmt.Errorf("error saving the challenge: %w", err)
	}

	if err = provider.Commit(tx); err != nil {
		return fmt.Errorf("error committing the transaction: %w", err)
	}

	return nil
}

// MobileCredentialStatusPOST returns the state of the Authelia app challenge of the session, and upgrades the session
// to two factor on the first poll after the challenge was approved.
func MobileCredentialStatusPOST(ctx *middlewares.AutheliaCtx) {
	bodyJSON, ok := appParseSignBody(ctx)
	if !ok {
		return
	}

	userSession, ok := appPortalSession(ctx, "retrieving the mobile credential challenge", fasthttp.StatusUnauthorized, messageMFAValidationFailed)
	if !ok {
		return
	}

	log := ctx.Logger.WithField(logging.FieldUsername, userSession.Username)

	if !appSignInEnabled(ctx) {
		log.Error("Error occurred retrieving the mobile credential challenge: sign in with the app is disabled")

		respondUnauthorized(ctx, messageMFAValidationFailed)

		return
	}

	binding := appPortalBinding(&userSession)
	if binding == nil {
		log.Error("Error occurred retrieving the mobile credential challenge: the session has no portal binding")

		respondUnauthorized(ctx, messageMFAValidationFailed)

		return
	}

	challenge, err := ctx.Providers.StorageProvider.LoadMobileCredentialChallengeByPortalBinding(ctx, binding)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		log.Error("Error occurred retrieving the mobile credential challenge: the session has no challenge")

		respondUnauthorized(ctx, messageMFAValidationFailed)

		return
	case err != nil:
		appPortalError(ctx, err, "Error occurred loading the mobile credential challenge", fasthttp.StatusUnauthorized, messageMFAValidationFailed)

		return
	case challenge.Username != userSession.Username:
		log.Error("Error occurred retrieving the mobile credential challenge: the challenge belongs to another user")

		respondUnauthorized(ctx, messageMFAValidationFailed)

		return
	}

	now := ctx.GetClock().Now()

	var state string

	switch challenge.State {
	case model.MobileCredentialChallengeStatePending:
		if now.After(challenge.ExpiresAt) {
			state = appPortalStateExpired
		} else {
			state = appPortalStatePending
		}
	case model.MobileCredentialChallengeStateApproved:
		if !challenge.ConsumedAt.Valid && now.After(challenge.ExpiresAt.Add(appConsumeGrace)) {
			state = appPortalStateExpired

			break
		}

		appApprove(ctx, &userSession, challenge, bodyJSON)

		return
	case model.MobileCredentialChallengeStateDenied:
		state = appPortalStateDenied
	case model.MobileCredentialChallengeStateExpired:
		state = appPortalStateExpired
	default:
		state = appPortalStateRejected
	}

	appPortalJSON(ctx, appStatusResponse{State: state}, messageMFAValidationFailed)
}

func appApprove(ctx *middlewares.AutheliaCtx, userSession *session.UserSession, challenge *model.MobileCredentialChallenge, bodyJSON *bodySignDuoRequest) {
	log := ctx.Logger.WithField(logging.FieldUsername, userSession.Username)

	if challenge.ConsumedAt.Valid {
		log.Error("Error occurred upgrading the session with the mobile credential challenge: the challenge was already consumed")

		respondUnauthorized(ctx, messageMFAValidationFailed)

		return
	}

	if !challenge.DecidedDeviceID.Valid {
		log.Error("Error occurred upgrading the session with the mobile credential challenge: the challenge has no deciding device")

		respondUnauthorized(ctx, messageMFAValidationFailed)

		return
	}

	device, err := ctx.Providers.StorageProvider.LoadMobileCredentialByDeviceID(ctx, challenge.DecidedDeviceID.String)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			log.WithField(appFieldDeviceID, challenge.DecidedDeviceID.String).Error("Error occurred upgrading the session with the mobile credential challenge: the approving device was removed")
		} else {
			log.WithError(err).Error("Error occurred upgrading the session with the mobile credential challenge: error loading the approving device")
		}

		respondUnauthorized(ctx, messageMFAValidationFailed)

		return
	}

	attested := device.AttestationFormat != "" && device.AttestationFormat != mobile.AttestationFormatNone

	var details *authentication.UserDetails

	if details, err = ctx.GetUserProvider().GetDetails(userSession.Username); err != nil {
		ctx.Logger.WithError(err).Errorf(logFmtErrObtainProfileDetails, regulation.AuthTypeApp, userSession.Username)

		respondUnauthorized(ctx, messageMFAValidationFailed)

		return
	}

	now := ctx.GetClock().Now()

	consumed, err := ctx.Providers.StorageProvider.ConsumeMobileCredentialChallenge(ctx, challenge.ID, now, now.Add(-appConsumeGrace))
	if err != nil {
		appPortalError(ctx, err, "Error occurred consuming the mobile credential challenge", fasthttp.StatusUnauthorized, messageMFAValidationFailed)

		return
	}

	if !consumed {
		log.Error("Error occurred consuming the mobile credential challenge: the challenge was already consumed or expired")

		respondUnauthorized(ctx, messageMFAValidationFailed)

		return
	}

	if err = ctx.RegenerateSession(); err != nil {
		ctx.Logger.WithError(err).Errorf(logFmtErrSessionRegenerate, regulation.AuthTypeApp, userSession.Username)

		respondUnauthorized(ctx, messageMFAValidationFailed)

		return
	}

	verified := challenge.DecidedApprovalCheck.String == mobile.ApprovalCheckReauthentication || challenge.DecidedApprovalCheck.String == mobile.ApprovalCheckBiometrics

	userSession.SetTwoFactorApp(now, attested, attested && verified)

	if err = ctx.SaveSession(userSession); err != nil {
		ctx.Logger.WithError(err).Errorf(logFmtErrSessionSave, "authentication time", regulation.AuthTypeApp, logFmtActionAuthentication, userSession.Username)

		respondUnauthorized(ctx, messageMFAValidationFailed)

		return
	}

	log.Info("Mobile credential challenge consumed and the session was upgraded to two factor")

	if len(bodyJSON.Flow) > 0 {
		handleFlowResponse(ctx, userSession, details, bodyJSON.FlowID, bodyJSON.Flow, bodyJSON.SubFlow, bodyJSON.UserCode)
	} else {
		Handle2FAResponse(ctx, bodyJSON.TargetURL)
	}
}

func appParseSignBody(ctx *middlewares.AutheliaCtx) (*bodySignDuoRequest, bool) {
	bodyJSON := &bodySignDuoRequest{}

	if len(ctx.PostBody()) == 0 {
		return bodyJSON, true
	}

	if err := json.Unmarshal(ctx.PostBody(), bodyJSON); err != nil {
		ctx.Logger.WithError(err).Errorf(logFmtErrParseRequestBody, regulation.AuthTypeApp)

		respondUnauthorized(ctx, messageMFAValidationFailed)

		return nil, false
	}

	return bodyJSON, true
}

func appCheckRegulation(ctx *middlewares.AutheliaCtx, username string) bool {
	ban, value, expires, err := ctx.Providers.Regulator.BanCheck(ctx, username)
	if err == nil {
		return true
	}

	if errors.Is(err, regulation.ErrUserIsBanned) {
		doMarkAuthenticationAttempt(ctx, false, regulation.NewBan(ban, value, expires), regulation.AuthTypeApp, nil)
	} else {
		ctx.Logger.WithError(err).Errorf(logFmtErrRegulationFail, regulation.AuthTypeApp, username)
	}

	respondUnauthorized(ctx, messageMFAValidationFailed)

	return false
}

func appNewChallenge(ctx *middlewares.AutheliaCtx, username string, devices []model.MobileCredential, binding []byte, targetURL string) (challenge model.MobileCredentialChallenge, err error) {
	if challenge.ConfirmationID, err = mobile.NewID(); err != nil {
		return challenge, err
	}

	if challenge.Challenge, err = mobile.NewID(); err != nil {
		return challenge, err
	}

	if err = appNewChallengeNonce(ctx, &challenge, appSignInNonceMode(ctx, devices)); err != nil {
		return challenge, err
	}

	now := ctx.GetClock().Now()

	challenge.CreatedAt = now
	challenge.ExpiresAt = now.Add(appChallengeLifespan(ctx))
	challenge.Username = username
	challenge.PortalBinding = binding
	challenge.State = model.MobileCredentialChallengeStatePending
	challenge.UserAgent = appNullString(appUserAgentSummary(string(ctx.UserAgent())))

	if ip := ctx.RemoteIP(); ip != nil {
		challenge.RemoteIP = appNullString(ip.String())
	}

	if portalURL, err := appPortalURL(ctx); err == nil {
		challenge.PortalURL = appNullString(portalURL.String())
	} else {
		ctx.Logger.WithError(err).Debug("Unable to determine the portal url for the mobile credential challenge details")
	}

	if targetURL != "" {
		if target, err := url.ParseRequestURI(targetURL); err == nil && ctx.IsSafeRedirectionTargetURI(target) {
			challenge.RequestedURL = appNullString(target.String())
		}
	}

	return challenge, nil
}

var (
	appUserAgentBrowsers = []struct{ token, name string }{
		{"Edg", "Edge"},
		{"OPR/", "Opera"},
		{"Opera", "Opera"},
		{"FxiOS/", "Firefox"},
		{"Firefox/", "Firefox"},
		{"CriOS/", "Chrome"},
		{"Chrome/", "Chrome"},
		{"Safari/", "Safari"},
	}

	appUserAgentSystems = []struct{ token, name string }{
		{"iPhone", "iOS"},
		{"iPod", "iOS"},
		{"iPad", "iPadOS"},
		{"Android", "Android"},
		{"CrOS", "ChromeOS"},
		{"Windows", "Windows"},
		{"Mac OS X", "macOS"},
		{"Macintosh", "macOS"},
		{"Linux", "Linux"},
	}
)

func appUserAgentSummary(userAgent string) string {
	if userAgent == "" {
		return ""
	}

	browser := "Unknown browser"

	for _, b := range appUserAgentBrowsers {
		if strings.Contains(userAgent, b.token) {
			browser = b.name

			break
		}
	}

	for _, s := range appUserAgentSystems {
		if strings.Contains(userAgent, s.token) {
			return browser + " on " + s.name
		}
	}

	return browser
}

func appNewChallengeNonce(ctx *middlewares.AutheliaCtx, challenge *model.MobileCredentialChallenge, mode string) (err error) {
	challenge.NonceMode = mode

	switch mode {
	case mobile.NonceModeNone:
		challenge.Number, challenge.NonceLength = "", 0

		return nil
	case mobile.NonceModePictures:
		var offered, answer []int

		if offered, answer, err = mobile.NewPictures(); err != nil {
			return err
		}

		challenge.Pictures = sql.NullString{String: mobile.FormatPictures(offered), Valid: true}
		challenge.Number = mobile.PictureNonce(answer)
		challenge.NonceLength = mobile.PictureNonceLength

		return nil
	}

	challenge.NonceMode = mobile.NonceModeNumber
	challenge.NonceLength = ctx.Configuration.MobileCredential.SignInNonceLength

	if challenge.Number, err = mobile.NewNonce(challenge.NonceLength); err != nil {
		return err
	}

	return nil
}

func appNewChallengePOSTResponse(challenge model.MobileCredentialChallenge) (response appChallengePOSTResponse, err error) {
	response = appChallengePOSTResponse{
		NonceMode: appChallengeNonceMode(&challenge),
		ExpiresAt: challenge.ExpiresAt.Unix(),
	}

	switch response.NonceMode {
	case mobile.NonceModeNone:
		return response, nil
	case mobile.NonceModePictures:
	default:
		response.Number = challenge.Number
		response.NonceLength = challenge.NonceLength

		return response, nil
	}

	var ok bool

	if response.Pictures, ok = mobile.ParsePictureNonce(challenge.Number); !ok {
		return response, errors.New("the challenge has an invalid picture nonce")
	}

	return response, nil
}

// MobileCredentialApproveOnly returns true if a challenge created now for the user of the session would be approve
// only. It is used to rate limit the creation of such challenges more strictly.
func MobileCredentialApproveOnly(ctx *middlewares.AutheliaCtx) bool {
	userSession, err := ctx.GetSession()
	if err != nil || userSession.Username == "" {
		return false
	}

	devices, err := ctx.Providers.StorageProvider.LoadMobileCredentialsByUsername(ctx, userSession.Username)
	if err != nil {
		ctx.Logger.WithError(err).WithField(logging.FieldUsername, userSession.Username).Error("Error occurred loading the mobile credentials to determine the rate limit")

		return false
	}

	return appSignInNonceMode(ctx, devices) == mobile.NonceModeNone
}
