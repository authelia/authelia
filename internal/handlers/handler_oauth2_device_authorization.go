// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
)

// OAuth2DeviceAuthorizationPOST handles the Device Code Flow of the the Device Authorization Flow.
func OAuth2DeviceAuthorizationPOST(ctx *middlewares.AutheliaCtx, rw http.ResponseWriter, r *http.Request) {
	var (
		requester oauthelia2.DeviceAuthorizeRequester
		response  oauthelia2.DeviceAuthorizeResponder

		err error
	)

	if _, err = ctx.IssuerURL(); err != nil {
		rfc := oidc.ErrEffectiveIssuer.WithWrap(err)

		ctx.GetLogger().WithError(err).Errorf("Device Authorization Request could not be processed: %s", oauthelia2.ErrorToDebugRFC6749Error(rfc))

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, nil, rfc)

		return
	}

	r.Body = http.MaxBytesReader(rw, r.Body, oauth2RequestBodyMaxBytes)

	if requester, err = ctx.Providers.OpenIDConnect.NewRFC862DeviceAuthorizeRequest(ctx, r); err != nil {
		ctx.GetLogger().
			WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
			Error("Device Authorization Request failed with error during the Device Authorization Flow")

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, nil, err)

		return
	}

	log := ctx.GetLogger().WithFields(map[string]any{logging.FieldRequestID: requester.GetID(), logging.FieldClientID: requester.GetClient().GetID(), logging.FieldScope: strings.Join(requester.GetRequestedScopes(), " ")})

	log.Debug("Device Authorization Request is processing the Device Authorization Flow")

	if len(requester.GetRequestForm().Encode()) > oauth2RequestFormMaxBytes {
		log.WithError(oauthelia2.ErrorToDebugRFC6749Error(oidc.ErrRequestFormTooLarge)).Error("Device Authorization Request could not be processed during the Device Authorization Flow")

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, nil, oidc.ErrRequestFormTooLarge)

		return
	}

	if response, err = ctx.Providers.OpenIDConnect.NewRFC862DeviceAuthorizeResponse(ctx, requester, oidc.NewSessionWithClientAndRequestedAt(requester.GetClient(), ctx.GetClock().Now())); err != nil {
		log.WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).Error("Device Authorization Request had an error while trying to create a response during the Device Authorization Flow")

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, nil, err)

		return
	}

	log.Debug("Device Authorization Request has successfully processed the Device Authorization Flow")

	ctx.Providers.OpenIDConnect.WriteRFC862DeviceAuthorizeResponse(ctx, rw, requester, response)
}

// OAuth2DeviceAuthorizationPUT handles the User Code Flow of the the Device Authorization Flow.
//
//nolint:gocyclo
func OAuth2DeviceAuthorizationPUT(ctx *middlewares.AutheliaCtx, rw http.ResponseWriter, r *http.Request) {
	var (
		issuer    *url.URL
		requester oauthelia2.DeviceAuthorizeRequester
		responder oauthelia2.DeviceUserAuthorizeResponder
		flowID    uuid.UUID
		client    oidc.Client
		consent   *model.OAuth2ConsentSession

		err error
	)

	if issuer, err = ctx.IssuerURL(); err != nil {
		rfc := oidc.ErrEffectiveIssuer.WithWrap(err)

		ctx.GetLogger().WithError(err).Errorf("Device Authorization Request during the User Authorization Flow could not be processed: %s", oauthelia2.ErrorToDebugRFC6749Error(rfc))

		ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, rfc)

		return
	}

	if requester, err = ctx.Providers.OpenIDConnect.NewRFC8628UserAuthorizeRequest(ctx, r, oidc.NewSession()); err != nil {
		ctx.GetLogger().
			WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
			Error("Device Authorization Request failed with error during the User Authorization Flow")

		ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, err)

		return
	}

	log := ctx.GetLogger().WithFields(map[string]any{logging.FieldRequestID: requester.GetID(), logging.FieldClientID: requester.GetClient().GetID()})

	log.Debug("Device Authorization Request is processing the User Authorization Flow")

	if flowID, err = uuid.Parse(r.Form.Get(oidc.FormParameterFlowID)); err != nil {
		log.
			WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
			Error("Device Authorization Request failed with error to parse the flow ID during the User Authorization Flow")

		ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, oauthelia2.ErrInvalidRequest)

		return
	}

	log = log.WithField(logging.FieldFlowID, flowID)

	if consent, err = handleOAuth2ConsentSessionLoadBound(ctx, flowID); err != nil {
		log.
			WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
			Error("Device Authorization Request failed with error to load the consent session during the User Authorization Flow")

		switch {
		case errors.Is(err, errOAuth2ConsentSessionNotBound), errors.Is(err, sql.ErrNoRows):
			ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, oauthelia2.ErrInvalidGrant.WithHint("The consent session doesn't exist or isn't bound to this user agent."))
		default:
			ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, oauthelia2.ErrServerError)
		}

		return
	}

	if client, err = ctx.Providers.OpenIDConnect.GetRegisteredClient(ctx, requester.GetClient().GetID()); err != nil {
		if errors.Is(err, oauthelia2.ErrNotFound) {
			log.
				WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
				Error("Device Authorization Request failed to find client during the User Authorization Flow")
		} else {
			log.
				WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
				Error("Device Authorization Request failed to find client due to an unknown error during the User Authorization Flow")
		}

		ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, err)

		return
	}

	var (
		userSession session.UserSession
		handled     bool
	)

	if userSession, err = ctx.GetSession(); err != nil {
		log.
			WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
			Error("Device Authorization Request failed to obtain the user session during the User Authorization Flow")

		ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, oauthelia2.ErrServerError.WithHint("Could not obtain the user session."))

		return
	}

	log = log.WithField(logging.FieldUsername, userSession.Username)

	level := userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA)

	var details authentication.UserDetailsExtended
	if details, err = authentication.MustGetUserDetailsExtendedSafe(userSession.Username, ctx.GetUserProvider()); err != nil {
		log.
			WithError(err).
			WithFields(map[string]any{logging.FieldUsername: userSession.Username, logging.FieldClientID: client.GetID()}).
			Error("Device Authorization Request failed as an error occurred fetching the user details")

		ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, oauthelia2.ErrServerError.WithHint("Could not obtain the users details."))

		return
	}

	if !client.IsAuthenticationLevelSufficient(level, authorization.Subject{Username: userSession.Username, Groups: details.Groups, IP: ctx.RemoteIP()}) {
		log.
			WithFields(map[string]any{logging.FieldAuthenticationLevel: level.String(), logging.FieldGroups: details.Groups, logging.FieldAuthorizationPolicy: client.GetAuthorizationPolicy().Name}).
			Error("Device Authorization Request failed as the user did not satisfy the client authorization policy during the User Authorization Flow")

		ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, oauthelia2.ErrServerError.WithHint("Could not authorize the user."))

		return
	}

	var (
		subject uuid.UUID
	)

	if subject, err = ctx.Providers.OpenIDConnect.GetSubject(ctx, client.GetSectorIdentifierURI(), userSession.Username); err != nil {
		log.
			WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
			Error("Device Authorization Request failed to obtain the user subject value for the user during the User Authorization Flow")

		ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, oauthelia2.ErrServerError.WithHint("Could not determine the subject value for the user."))

		return
	}

	if subject != consent.Subject.UUID {
		log.Error("Device Authorization Request failed to match the session to the subject during the User Authorization Flow")

		ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, oauthelia2.ErrAccessDenied.WithHint("The consent session doesn't belong to the user."))

		return
	}

	if err = validateOAuth2DeviceAuthorizationConsent(ctx, requester, consent); err != nil {
		log.
			WithError(err).
			Error("Device Authorization Request failed to match the consent session to the device code session during the User Authorization Flow")

		ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, oauthelia2.ErrInvalidGrant.WithHint("Cannot process the request, the user_code is either invalid or expired."))

		return
	}

	var requests *oidc.ClaimsRequests

	extra := map[string]any{}

	if requests, handled = handleOAuth2AuthorizationClaims(ctx, rw, r, "Device Authorization", userSession, &details, client, requester, issuer, consent, extra); handled {
		return
	}

	var sid string

	if sid, err = oidcSessionID(ctx, client, requester, &userSession); err != nil {
		oidcSessionIDDeviceError(ctx, rw, requester, log, err, "obtain the session identifier", "Could not obtain the session identifier.")

		return
	}

	session := oidc.NewSessionWithRequester(ctx, issuer, ctx.Providers.OpenIDConnect.Issuer.GetKeyID(ctx, client.GetIDTokenSignedResponseKeyID(), client.GetIDTokenSignedResponseAlg()), details.Username, sid, userSession.AuthenticationMethodRefs.MarshalRFC8176(), extra, userSession.LastVerifiedAuthenticatedTime(), consent, requester, requests)

	session.AuthenticationLevel = userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA)
	session.AuthorizationIP = ctx.RemoteIP()
	session.SetClaimAuthorizedActor(client.GetTokenExchangeMayAct())

	if client.GetClaimsStrategy().MergeAccessTokenAudienceWithIDTokenAudience() {
		session.Claims.Audience = append([]string{client.GetID()}, oauthelia2.JoinGrantedAudienceAndResource(requester.GetGrantedAudience(), requester.GetGrantedResource())...)
	}

	if err = oidcSessionIDConfirm(ctx, sid, &userSession); err != nil {
		oidcSessionIDDeviceError(ctx, rw, requester, log, err, "confirm the user session", "Could not confirm the user session.")

		return
	}

	requester.SetStatus(oauthelia2.DeviceAuthorizeStatusApproved)

	if responder, handled = handleOAuth2DeviceAuthorizationGrant(ctx, rw, log, requester, session, consent); handled {
		return
	}

	if err = oidcSessionIDConfirm(ctx, sid, &userSession); err != nil {
		if errDeactivate := ctx.Providers.StorageProvider.DeactivateOAuth2DeviceCodeSession(ctx, requester.GetDeviceCodeSignature()); errDeactivate != nil {
			log.
				WithError(errDeactivate).
				Error("Device Authorization Request had an error while deactivating the device code during the User Authorization Flow")
		}

		oidcSessionIDDeviceError(ctx, rw, requester, log, err, "confirm the user session", "Could not confirm the user session.")

		return
	}

	log.Debug("Device Authorization Request was successfully processed during the User Authorization Flow")

	ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeResponse(ctx, rw, requester, responder)
}

func handleOAuth2DeviceAuthorizationGrant(ctx *middlewares.AutheliaCtx, rw http.ResponseWriter, log *logrus.Entry, requester oauthelia2.DeviceAuthorizeRequester, session *oidc.Session, consent *model.OAuth2ConsentSession) (responder oauthelia2.DeviceUserAuthorizeResponder, handled bool) {
	var (
		tx  context.Context
		err error
	)

	if tx, err = ctx.Providers.StorageProvider.BeginTX(ctx); err != nil {
		log.
			WithError(err).
			Error("Device Authorization Request had an error while starting the database transaction during the User Authorization Flow")

		ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, oidc.ErrConsentCouldNotSave)

		return nil, true
	}

	if err = ctx.Providers.StorageProvider.SaveOAuth2ConsentSessionGranted(tx, consent.ID); err != nil {
		log.
			WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
			Error("Device Authorization Request had an error while saving the session during the User Authorization Flow")

		handleOAuth2DeviceAuthorizationGrantRollback(ctx, tx, log)

		ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, oidc.ErrConsentCouldNotSave)

		return nil, true
	}

	if responder, err = ctx.Providers.OpenIDConnect.NewRFC8628UserAuthorizeResponse(tx, requester, session); err != nil {
		log.
			WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
			Error("Device Authorization Request had an error while attempting to generate the responder during the User Authorization Flow")

		handleOAuth2DeviceAuthorizationGrantRollback(ctx, tx, log)

		ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, err)

		return nil, true
	}

	if err = ctx.Providers.StorageProvider.Commit(tx); err != nil {
		log.
			WithError(err).
			Error("Device Authorization Request had an error while committing the database transaction during the User Authorization Flow")

		ctx.Providers.OpenIDConnect.WriteRFC8628UserAuthorizeError(ctx, rw, requester, oidc.ErrConsentCouldNotSave)

		return nil, true
	}

	return responder, false
}

func handleOAuth2DeviceAuthorizationGrantRollback(ctx *middlewares.AutheliaCtx, tx context.Context, log *logrus.Entry) {
	if err := ctx.Providers.StorageProvider.Rollback(tx); err != nil {
		log.
			WithError(err).
			Error("Device Authorization Request had an error while rolling back the database transaction during the User Authorization Flow")
	}
}
