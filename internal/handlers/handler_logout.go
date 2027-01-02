// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
)

// LogoutGET is the handler reporting whether an RP-Initiated Logout identified by the flow id is awaiting confirmation,
// so the front-end knows whether to ask the user to confirm the logout rather than perform it straight away.
func LogoutGET(ctx *middlewares.AutheliaCtx) {
	var responseBody bodyLogoutPendingResponse

	logout, err := logoutPending(ctx, string(ctx.QueryArgs().Peek(queryArgFlowID)))
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred loading the pending logout")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	responseBody.ProviderName = externalIdentityEndSessionProviderName(ctx)

	if logout != nil {
		userSession, err := ctx.GetSession()
		if err != nil {
			ctx.GetLogger().WithError(err).Error("Error occurred obtaining the user session to determine if a logout is pending")
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		if err = oidcLogoutValidate(ctx, &userSession, logout); err != nil {
			logoutValidateLog(ctx, err, "Error occurred validating the pending logout")

			if !isLogoutHintMismatch(err) {
				ctx.SetJSONError(messageOperationFailed)

				return
			}

			// The user is told why the request isn't honored, but not who made it or who it's for.
			if err = ctx.SetJSONBody(bodyLogoutPendingResponse{Mismatch: true, ProviderName: responseBody.ProviderName}); err != nil {
				ctx.GetLogger().WithError(err).Error("Error occurred setting the logout response body")
				ctx.SetJSONError(messageOperationFailed)
			}

			return
		}

		responseBody.Pending = true

		// The host is shown whether or not the client is, as the redirect URI was registered for the client and so is
		// where the End-User is sent no matter who made the request.
		if redirect, errRedirect := url.Parse(logout.RedirectURI); logout.RedirectURI != "" && errRedirect == nil {
			responseBody.RedirectHost = redirect.Host
		}

		// The request is only attributed to the client when a trusted 'id_token_hint' was provided, as anyone can make a
		// request with the 'client_id' parameter.
		if logout.ClientID != "" && logout.Subject != "" && ctx.Providers.OpenIDConnect != nil {
			responseBody.ClientID = logout.ClientID
			responseBody.ReturnURL = logoutReturnURL(logout)

			if client, errClient := ctx.Providers.OpenIDConnect.GetRegisteredClient(ctx, logout.ClientID); errClient == nil {
				responseBody.ClientName = client.GetName()
			}
		}
	}

	if err = ctx.SetJSONBody(responseBody); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred setting the logout response body")
		ctx.SetJSONError(messageOperationFailed)
	}
}

// LogoutDELETE is the handler cancelling an RP-Initiated Logout awaiting confirmation. The user remains logged in.
func LogoutDELETE(ctx *middlewares.AutheliaCtx) {
	if flowID, err := uuid.Parse(string(ctx.QueryArgs().Peek(queryArgFlowID))); err == nil {
		if _, err = ctx.Providers.StorageProvider.DeleteOAuth2SessionLogout(ctx, flowID); err != nil {
			ctx.GetLogger().WithError(err).Error("Error occurred cancelling the pending logout")
			ctx.SetJSONError(messageOperationFailed)

			return
		}
	}

	ctx.ReplyOK()
}

// LogoutPOST is the handler logging out the user attached to the given cookie.
func LogoutPOST(ctx *middlewares.AutheliaCtx) {
	body := bodyLogout{}
	responseBody := bodyLogoutResponse{SafeTargetURL: false}

	var err error

	if err = ctx.ParseBody(&body); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred parsing the logout request body")

		body = bodyLogout{}
	}

	var pending *model.OAuth2SessionLogout

	// A pending logout is only honored when the user confirmed it, otherwise this is an ordinary logout.
	if body.Confirmed {
		pending = logoutLoad(ctx, body.FlowID)
	}

	logout := pending

	// The flow id identifies either a pending logout or a consent flow the user is switching away from.
	if pending == nil && body.FlowID != "" {
		handleLogoutClearConsentSubject(ctx, body.FlowID)
	}

	userSession, errSession := ctx.GetSession()

	if errSession == nil && logout != nil {
		if err = oidcLogoutValidate(ctx, &userSession, logout); err != nil {
			logoutValidateLog(ctx, err, "Error occurred validating the pending logout: the user is logged out without it")

			logout = nil
		}

		if logout != nil {
			responseBody.RedirectURL = logoutRedirectURL(logout)
		}
	}

	var external *model.ExternalIdentitySession

	if errSession == nil {
		external = externalIdentityEndSessionLoad(ctx, &userSession, &body)
	}

	if err = ctx.DestroySession(); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred destroying the user session during logout")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	logoutClearSiteData(ctx, &body)

	// Removed only once the session is destroyed, so the logout can be retried when it fails. A pending logout which
	// another request consumed first, or which couldn't be removed, is not honored, so it's honored at most once.
	if !logoutRemove(ctx, pending) {
		responseBody.RedirectURL = ""
		logout = nil
	}

	// Ended only once the session is destroyed, so a session which survives keeps its OpenID Connect sessions, and a
	// client can't join the session while its participants are being notified.
	if errSession == nil {
		ended := oidcLogout(ctx, &userSession, logout)

		logoutLog(ctx, &userSession, logout, ended)

		responseBody.FrontChannelLogoutURIs = oidcFrontChannelLogoutURIs(ctx, ended)
		responseBody.OtherDomains = logoutOtherDomains(ctx, &userSession)
	}

	responseBody.SafeTargetURL = logoutIsSafeTargetURL(ctx, body.TargetURL)

	if uri := externalIdentityEndSession(ctx, external, userSession.Username, externalIdentityEndSessionTarget(ctx, &body, &responseBody)); uri != "" {
		responseBody.RedirectURL = uri
		responseBody.ProviderName = ctx.Providers.ExternalIdentity.EndSessionProviderName(external)
	}

	if err = ctx.SetJSONBody(responseBody); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred setting the logout response body")
		ctx.SetJSONError(messageOperationFailed)
	}
}

func logoutIsSafeTargetURL(ctx *middlewares.AutheliaCtx, target string) (safe bool) {
	if uri, err := url.ParseRequestURI(target); err != nil {
		ctx.GetLogger().WithError(err).Debug("Error occurred parsing the redirection URL")
	} else {
		safe = ctx.IsSafeRedirectionTargetURI(uri)
	}

	if target != "" {
		ctx.Logger.Debugf("Logout target url is %s, safe %t", target, safe)
	}

	return safe
}

// logoutClearSiteData asks the browser to clear the types of data configured for the session cookie domain. The cookies
// are kept when the user is switching to another during a consent flow, as the flow is bound to one of them.
func logoutClearSiteData(ctx *middlewares.AutheliaCtx, body *bodyLogout) {
	var values []string

	switching := body.FlowID != "" && !body.Confirmed

	for _, value := range ctx.GetSessionConfig().ClearSiteData {
		if value == schema.ClearSiteDataCookies && switching {
			continue
		}

		values = append(values, `"`+value+`"`)
	}

	if len(values) != 0 {
		ctx.Response.Header.Set(headerClearSiteData, strings.Join(values, ", "))
	}
}

func logoutOtherDomains(ctx *middlewares.AutheliaCtx, userSession *session.UserSession) bool {
	return oidcLogoutAuthenticated(userSession) && len(ctx.Configuration.Session.Cookies) > 1
}

func logoutLog(ctx *middlewares.AutheliaCtx, userSession *session.UserSession, logout *model.OAuth2SessionLogout, ended []model.OAuth2SessionEnded) {
	if !oidcLogoutAuthenticated(userSession) {
		return
	}

	clients := map[string]struct{}{}

	for _, s := range ended {
		for _, id := range s.ClientIDs {
			clients[id] = struct{}{}
		}
	}

	fields := map[string]any{logging.FieldUsername: userSession.Username, "trigger": logoutTriggerUser, "clients": len(clients)}

	if logout != nil {
		fields["trigger"] = logoutTriggerClient

		// The client is only known when a trusted 'id_token_hint' was provided.
		if logout.ClientID != "" && logout.Subject != "" {
			fields[logging.FieldClientID] = logout.ClientID
		}
	}

	ctx.GetLogger().WithFields(fields).Info("User has logged out")
}

func isLogoutHintMismatch(err error) bool {
	return errors.Is(err, errLogoutHintAnotherUser) || errors.Is(err, errLogoutHintAnotherSession)
}

func logoutValidateLog(ctx *middlewares.AutheliaCtx, err error, message string) {
	if isLogoutHintMismatch(err) {
		ctx.GetLogger().WithError(err).Debug(message)

		return
	}

	ctx.GetLogger().WithError(err).Error(message)
}

func logoutPending(ctx *middlewares.AutheliaCtx, flowID string) (logout *model.OAuth2SessionLogout, err error) {
	id, err := uuid.Parse(flowID)
	if err != nil {
		return nil, nil
	}

	if logout, err = ctx.Providers.StorageProvider.LoadOAuth2SessionLogout(ctx, id); err != nil {
		return nil, err
	}

	if logout == nil || !ctx.GetClock().Now().Before(logout.ExpiresAt) {
		return nil, nil
	}

	return logout, nil
}

func logoutLoad(ctx *middlewares.AutheliaCtx, flowID string) (logout *model.OAuth2SessionLogout) {
	logout, err := logoutPending(ctx, flowID)
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred loading the pending logout: the user is logged out without it")

		return nil
	}

	return logout
}

func logoutRemove(ctx *middlewares.AutheliaCtx, logout *model.OAuth2SessionLogout) (removed bool) {
	if logout == nil {
		return true
	}

	removed, err := ctx.Providers.StorageProvider.DeleteOAuth2SessionLogout(ctx, logout.FlowID)

	switch {
	case err != nil:
		ctx.GetLogger().WithError(err).Error("Error occurred removing the pending logout: the user is logged out without it")
	case !removed:
		ctx.GetLogger().Debug("The pending logout was consumed by another request: the user is logged out without it")
	}

	return removed
}

func logoutRedirectURL(logout *model.OAuth2SessionLogout) string {
	if logout.RedirectURI == "" || logout.State == "" {
		return logout.RedirectURI
	}

	separator := "?"

	if strings.Contains(logout.RedirectURI, "?") {
		separator = "&"
	}

	return logout.RedirectURI + separator + url.Values{oidc.FormParameterState: []string{logout.State}}.Encode()
}

// logoutReturnURL returns the root of the site the client redirects to after a logout. The redirect URI itself isn't
// used as visiting it may indicate to the client that the user was logged out.
func logoutReturnURL(logout *model.OAuth2SessionLogout) string {
	redirect, err := url.Parse(logout.RedirectURI)
	if err != nil || redirect.Host == "" || (redirect.Scheme != "https" && redirect.Scheme != "http") {
		return ""
	}

	return (&url.URL{Scheme: redirect.Scheme, Host: redirect.Host, Path: "/"}).String()
}

func handleLogoutClearConsentSubject(ctx *middlewares.AutheliaCtx, raw string) {
	flowID, err := uuid.Parse(raw)
	if err != nil {
		ctx.GetLogger().WithError(err).WithFields(map[string]any{logging.FieldFlowID: raw}).Debug("Skipped clearing the consent session subject during logout as the flow id is not valid")

		return
	}

	userSession, err := ctx.GetSession()
	if err != nil || userSession.IsAnonymous() {
		return
	}

	consent, err := ctx.Providers.StorageProvider.LoadOAuth2ConsentSessionByChallengeID(ctx, flowID)
	if err != nil {
		ctx.GetLogger().WithError(err).WithFields(map[string]any{logging.FieldFlowID: raw, logging.FieldUsername: userSession.Username}).Debug("Skipped clearing the consent session subject during logout as the consent session could not be loaded")

		return
	}

	if !consent.Subject.Valid {
		return
	}

	client, err := ctx.Providers.OpenIDConnect.GetRegisteredClient(ctx, consent.ClientID)
	if err != nil {
		ctx.GetLogger().WithError(err).WithFields(map[string]any{logging.FieldFlowID: raw, logging.FieldUsername: userSession.Username, logging.FieldClientID: consent.ClientID}).Error("Error occurred clearing the consent session subject during logout as the client could not be loaded")

		return
	}

	subject, err := ctx.Providers.OpenIDConnect.GetSubject(ctx, client.GetSectorIdentifierURI(), userSession.Username)
	if err != nil {
		ctx.GetLogger().WithError(err).WithFields(map[string]any{logging.FieldFlowID: raw, logging.FieldUsername: userSession.Username, logging.FieldClientID: consent.ClientID}).Error("Error occurred clearing the consent session subject during logout as the subject could not be determined")

		return
	}

	cleared, err := ctx.Providers.StorageProvider.ClearOAuth2ConsentSessionSubject(ctx, flowID, subject)
	if err != nil {
		ctx.GetLogger().WithError(err).WithFields(map[string]any{logging.FieldFlowID: raw, logging.FieldUsername: userSession.Username, logging.FieldClientID: consent.ClientID}).Error("Error occurred clearing the consent session subject during logout")

		return
	}

	if cleared {
		ctx.GetLogger().WithFields(map[string]any{logging.FieldFlowID: raw, logging.FieldUsername: userSession.Username, logging.FieldClientID: consent.ClientID}).Debug("Cleared the consent session subject during logout")
	}
}
