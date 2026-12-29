// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
)

func handleOAuth2AuthorizationConsent(ctx *middlewares.AutheliaCtx, issuer *url.URL, client oidc.Client, policy oidc.ClientAuthorizationPolicy,
	provider session.Strategy, userSession session.UserSession, details *authentication.UserDetailsExtended,
	rw http.ResponseWriter, r *http.Request, requester oauthelia2.Requester) (consent *model.OAuth2ConsentSession, handled bool) {
	var (
		subject uuid.UUID
		err     error
	)

	var handler handlerAuthorizationConsent

	if handled = handleOAuth2AuthorizationConsentSessionUpdates(ctx, provider, &userSession, client, policy, rw, requester); handled {
		return nil, handled
	}

	level := policy.GetRequiredLevel(authorization.Subject{Username: userSession.Username, Groups: details.Groups, IP: ctx.RemoteIP()})

	none := oidc.ParseSpaceDelimitedFromParameter(requester.GetRequestForm(), oidc.FormParameterPrompt).Has(oidc.PromptNone)

	switch {
	case userSession.IsAnonymous():
		if none {
			return nil, handleOAuth2AuthorizationConsentPromptNone(ctx, client, policy, rw, requester, oauthelia2.ErrLoginRequired, "the user is not logged in")
		}

		handler = handleOAuth2AuthorizationConsentNotAuthenticated
	case authorization.IsAuthLevelSufficient(userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA), level):
		if none && oidc.RequesterRequiresLogin(requester, requester.GetRequestedAt(), userSession.LastVerifiedAuthenticatedTime(), ctx.GetClock().Now()) {
			return nil, handleOAuth2AuthorizationConsentPromptNone(ctx, client, policy, rw, requester, oauthelia2.ErrLoginRequired, "the user is required to authenticate again")
		}

		if subject, err = ctx.Providers.OpenIDConnect.GetSubject(ctx, client.GetSectorIdentifierURI(), userSession.Username); err != nil {
			ctx.GetLogger().Errorf(logFmtErrConsentCantGetSubject, requester.GetID(), client.GetID(), client.GetConsentPolicy(), userSession.Username, client.GetSectorIdentifierURI(), err)

			ctx.Providers.OpenIDConnect.WriteDynamicAuthorizeError(ctx, rw, requester, oidc.ErrSubjectCouldNotLookup)

			return nil, true
		}

		if handleOAuth2AuthorizationConsentRequiresExplicit(ctx, client, policy, requester) {
			if none {
				return nil, handleOAuth2AuthorizationConsentPromptNone(ctx, client, policy, rw, requester, oauthelia2.ErrConsentRequired, "the user is required to provide consent")
			}

			handler = handleOAuth2AuthorizationConsentModeExplicit

			break
		}

		switch client.GetConsentPolicy().Mode {
		case oidc.ClientConsentModeImplicit:
			handler = handleOAuth2AuthorizationConsentModeImplicit
		case oidc.ClientConsentModePreConfigured:
			handler = handleOAuth2AuthorizationConsentModePreConfigured
		default:
			ctx.GetLogger().Errorf(logFmtErrConsentCantDetermineConsentMode, requester.GetID(), client.GetID())

			ctx.Providers.OpenIDConnect.WriteDynamicAuthorizeError(ctx, rw, requester, oauthelia2.ErrServerError.WithHint("Could not determine the client consent mode."))

			return nil, true
		}
	case level == authorization.Denied:
		ctx.GetLogger().Errorf("Authorization Request with id '%s' on client with id '%s' using policy '%s' could not be processed: the user '%s' is not authorized to use this client", requester.GetID(), client.GetID(), policy.Name, userSession.Username)

		ctx.Providers.OpenIDConnect.WriteDynamicAuthorizeError(ctx, rw, requester, oidc.ErrClientAuthorizationUserAccessDenied)

		return nil, true
	default:
		if none {
			return nil, handleOAuth2AuthorizationConsentPromptNone(ctx, client, policy, rw, requester, oauthelia2.ErrInteractionRequired, "the user is required to perform additional authentication")
		}

		return handleOAuth2AuthorizationConsentGenerate(ctx, issuer, client, userSession, details, uuid.Nil, rw, r, requester)
	}

	return handler(ctx, issuer, client, userSession, details, subject, rw, r, requester)
}

func handleOAuth2AuthorizationConsentRequiresExplicit(ctx *middlewares.AutheliaCtx, client oidc.Client, policy oidc.ClientAuthorizationPolicy, requester oauthelia2.Requester) (required bool) {
	switch {
	case client.GetConsentPolicy().Mode == oidc.ClientConsentModeExplicit:
		return true
	case oidc.RequesterRequiresExplicitConsent(requester):
		ctx.GetLogger().Debugf("Authorization Request with id '%s' on client with id '%s' using policy '%s' was determined to require explicit consent due to requirements requested by the client", requester.GetID(), client.GetID(), policy.Name)

		return true
	case !oidc.RequesterIsClientIdentityAssured(ctx, client, requester):
		ctx.GetLogger().Debugf("Authorization Request with id '%s' on client with id '%s' using policy '%s' was determined to require explicit consent as the identity of the public client is not assured by the redirect uri", requester.GetID(), client.GetID(), policy.Name)

		return true
	default:
		return false
	}
}

func handleOAuth2AuthorizationConsentPromptNone(ctx *middlewares.AutheliaCtx, client oidc.Client, policy oidc.ClientAuthorizationPolicy, rw http.ResponseWriter, requester oauthelia2.Requester, rfc *oauthelia2.RFC6749Error, reason string) (handled bool) {
	ctx.GetLogger().Errorf("Authorization Request with id '%s' on client with id '%s' using policy '%s' could not be processed: the 'prompt' type of 'none' was requested but %s", requester.GetID(), client.GetID(), policy.Name, reason)

	ctx.Providers.OpenIDConnect.WriteDynamicAuthorizeError(ctx, rw, requester, rfc)

	return true
}

func handleOAuth2AuthorizationConsentSessionUpdates(ctx *middlewares.AutheliaCtx, provider session.Strategy, userSession *session.UserSession, client oidc.Client, policy oidc.ClientAuthorizationPolicy, rw http.ResponseWriter, requester oauthelia2.Requester) (handled bool) {
	var err error

	if !handleAuthnCookieValidate(ctx, userSession) {
		return false
	}

	if err = ctx.DestroySession(); err != nil {
		ctx.GetLogger().WithError(err).Errorf("Authorization Request with id '%s' on client with id '%s' using policy '%s' for user '%s' had an error while destroying session", requester.GetID(), client.GetID(), policy.Name, userSession.Username)
	}

	*userSession = provider.NewDefault()

	if err = provider.Save(ctx, userSession); err != nil {
		ctx.GetLogger().WithError(err).Errorf("Authorization Request with id '%s' on client with id '%s' using policy '%s' for user '%s' had an error while saving updated session", requester.GetID(), client.GetID(), policy.Name, userSession.Username)

		ctx.Providers.OpenIDConnect.WriteDynamicAuthorizeError(ctx, rw, requester, oidc.ErrClientAuthorizationUserAccessDenied)

		return true
	}

	return false
}

func handleOAuth2AuthorizationConsentNotAuthenticated(ctx *middlewares.AutheliaCtx, issuer *url.URL, client oidc.Client,
	_ session.UserSession, _ *authentication.UserDetailsExtended, _ uuid.UUID,
	rw http.ResponseWriter, r *http.Request, requester oauthelia2.Requester) (consent *model.OAuth2ConsentSession, handled bool) {
	var err error

	// An anonymous user restarts the flow with a new consent session when the referenced one can't be used, rather
	// than being refused, as a stale tab or an expired binding cookie is the usual cause. Restarting only uses the
	// parameters of this request, so a referenced consent session which belongs to another user agent is never used.
	if consent, handled = handleOAuth2AuthorizationConsentPending(ctx, client, rw, requester, true); handled {
		return nil, true
	}

	if consent == nil {
		if handleOAuth2AuthorizationRateLimit(ctx, client, rw, requester) {
			return nil, true
		}

		if consent, err = handleOAuth2NewConsentSession(ctx, uuid.UUID{}, requester, ctx.Providers.OpenIDConnect.GetPushedAuthorizeRequestURIPrefix(ctx)); err != nil {
			ctx.GetLogger().Errorf(logFmtErrConsentGenerateError, requester.GetID(), client.GetID(), client.GetConsentPolicy(), "generating", err)

			ctx.Providers.OpenIDConnect.WriteDynamicAuthorizeError(ctx, rw, requester, handleOAuth2ConsentGenerateError(err))

			return nil, true
		}

		if err = ctx.Providers.StorageProvider.SaveOAuth2ConsentSession(ctx, consent); err != nil {
			ctx.GetLogger().Errorf(logFmtErrConsentGenerateError, requester.GetID(), client.GetID(), client.GetConsentPolicy(), "saving", err)

			ctx.Providers.OpenIDConnect.WriteDynamicAuthorizeError(ctx, rw, requester, oidc.ErrConsentCouldNotSave)

			return nil, true
		}
	}

	redirectionURL := handleOIDCAuthorizationConsentGetRedirectionURL(ctx, issuer, consent)

	handleOAuth2PushedAuthorizeConsent(ctx, requester, r.Form)

	http.Redirect(rw, r, redirectionURL.String(), http.StatusSeeOther)

	return nil, true
}

// handleOAuth2AuthorizationRateLimit enforces the rate limit of the consent sessions an unauthenticated user agent can
// store. It's enforced immediately before one is stored, rather than before the request is processed, so neither an
// authenticated user nor a user returning to a flow which is already stored is refused due to the limit.
func handleOAuth2AuthorizationRateLimit(ctx *middlewares.AutheliaCtx, client oidc.Client, rw http.ResponseWriter, requester oauthelia2.Requester) (limited bool) {
	retryAfter := ctx.RateLimitReserve()

	if retryAfter <= 0 {
		return false
	}

	ctx.GetLogger().Errorf("Authorization Request with id '%s' on client with id '%s' could not be processed: the rate limit for unauthenticated requests was exceeded", requester.GetID(), client.GetID())

	middlewares.WriteRateLimitOpenIDConnect(rw, retryAfter)

	return true
}

func handleOAuth2AuthorizationConsentGenerate(ctx *middlewares.AutheliaCtx, issuer *url.URL, client oidc.Client,
	userSession session.UserSession, details *authentication.UserDetailsExtended, subject uuid.UUID,
	rw http.ResponseWriter, r *http.Request, requester oauthelia2.Requester) (consent *model.OAuth2ConsentSession, handled bool) {
	var (
		err error
	)

	ctx.GetLogger().Debugf(logFmtDbgConsentGenerate, requester.GetID(), client.GetID(), client.GetConsentPolicy())

	// An authenticated user is refused when the referenced consent session is no longer pending, rather than having the
	// flow restarted, as a consent session which was already responded to or claimed by a subject can't be reused.
	if consent, handled = handleOAuth2AuthorizationConsentPending(ctx, client, rw, requester, false); handled {
		return nil, true
	}

	if consent == nil {
		if consent, err = handleOAuth2NewConsentSession(ctx, subject, requester, ctx.Providers.OpenIDConnect.GetPushedAuthorizeRequestURIPrefix(ctx)); err != nil {
			ctx.GetLogger().Errorf(logFmtErrConsentGenerateError, requester.GetID(), client.GetID(), client.GetConsentPolicy(), "generating", err)

			ctx.Providers.OpenIDConnect.WriteDynamicAuthorizeError(ctx, rw, requester, handleOAuth2ConsentGenerateError(err))

			return nil, true
		}

		if err = ctx.Providers.StorageProvider.SaveOAuth2ConsentSession(ctx, consent); err != nil {
			ctx.GetLogger().Errorf(logFmtErrConsentGenerateError, requester.GetID(), client.GetID(), client.GetConsentPolicy(), "saving", err)

			ctx.Providers.OpenIDConnect.WriteDynamicAuthorizeError(ctx, rw, requester, oidc.ErrConsentCouldNotSave)

			return nil, true
		}
	}

	if oidc.RequesterRequiresLogin(requester, consent.RequestedAt, userSession.LastVerifiedAuthenticatedTime(), ctx.GetClock().Now()) {
		handleOAuth2AuthorizationConsentPromptLoginRedirect(ctx, issuer, client, userSession, rw, r, requester, consent)

		return nil, true
	} else {
		ctx.GetLogger().WithFields(map[string]any{"requested_at": consent.RequestedAt, "authenticated_at": userSession.LastVerifiedAuthenticatedTime(), "prompt": requester.GetRequestForm().Get("prompt")}).Debugf("Authorization Request with id '%s' on client with id '%s' is not being redirected for reauthentication", requester.GetID(), client.GetID())
	}

	handleOAuth2AuthorizationConsentRedirect(ctx, issuer, consent, client, userSession, details, rw, r, requester)

	return consent, true
}

func handleOAuth2AuthorizationConsentPending(ctx *middlewares.AutheliaCtx, client oidc.Client, rw http.ResponseWriter, requester oauthelia2.Requester, restart bool) (consent *model.OAuth2ConsentSession, handled bool) {
	var (
		consentID uuid.UUID
		err       error
	)

	bytesConsentID := ctx.QueryArgs().PeekBytes(qryArgConsentID)

	if len(bytesConsentID) == 0 {
		return nil, false
	}

	if consentID, err = uuid.ParseBytes(bytesConsentID); err != nil {
		if restart {
			handleOAuth2AuthorizationConsentPendingRestart(ctx, client, requester, bytesConsentID, err)

			return nil, false
		}

		ctx.GetLogger().Errorf(logFmtErrConsentParseChallengeID, requester.GetID(), client.GetID(), client.GetConsentPolicy(), bytesConsentID, err)

		ctx.Providers.OpenIDConnect.WriteDynamicAuthorizeError(ctx, rw, requester, oidc.ErrConsentMalformedChallengeID)

		return nil, true
	}

	if consent, err = handleOAuth2ConsentSessionLoadBound(ctx, consentID); err != nil {
		if restart && (errors.Is(err, errOAuth2ConsentSessionNotBound) || errors.Is(err, sql.ErrNoRows)) {
			handleOAuth2AuthorizationConsentPendingRestart(ctx, client, requester, bytesConsentID, err)

			return nil, false
		}

		ctx.GetLogger().Errorf(logFmtErrConsentLookupLoadingSession, requester.GetID(), client.GetID(), client.GetConsentPolicy(), consentID, err)

		ctx.Providers.OpenIDConnect.WriteDynamicAuthorizeError(ctx, rw, requester, oidc.ErrConsentCouldNotLookup)

		return nil, true
	}

	if consent.Responded() || consent.Subject.Valid || !consent.CanGrant(ctx.GetClock().Now()) {
		if restart {
			ctx.GetLogger().Debugf("Authorization Request with id '%s' on client with id '%s' is being restarted as the referenced consent session with id '%s' is no longer pending a response", requester.GetID(), client.GetID(), consentID)

			return nil, false
		}

		ctx.GetLogger().Errorf(logFmtErrConsentGenerateError, requester.GetID(), client.GetID(), client.GetConsentPolicy(), "generating", errors.New("the consent session is not pending a response"))

		ctx.Providers.OpenIDConnect.WriteDynamicAuthorizeError(ctx, rw, requester, oidc.ErrConsentCouldNotPerform)

		return nil, true
	}

	if err = consent.MatchesRequester(requester, ctx.Providers.OpenIDConnect.GetPushedAuthorizeRequestURIPrefix(ctx)); err != nil {
		if restart {
			handleOAuth2AuthorizationConsentPendingRestart(ctx, client, requester, bytesConsentID, oauthelia2.ErrorToDebugRFC6749Error(err))

			return nil, false
		}

		ctx.GetLogger().WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).Errorf(logFmtErrConsentMatchError, requester.GetID(), client.GetID(), client.GetConsentPolicy())

		ctx.Providers.OpenIDConnect.WriteDynamicAuthorizeError(ctx, rw, requester, err)

		return nil, true
	}

	return consent, false
}

func handleOAuth2AuthorizationConsentPendingRestart(ctx *middlewares.AutheliaCtx, client oidc.Client, requester oauthelia2.Requester, consentID []byte, err error) {
	ctx.GetLogger().
		WithError(err).
		Warnf("Authorization Request with id '%s' on client with id '%s' is being restarted as the referenced consent session with id '%s' can't be used by this user agent", requester.GetID(), client.GetID(), consentID)
}

func handleOAuth2AuthorizationConsentRedirect(ctx *middlewares.AutheliaCtx, issuer *url.URL, consent *model.OAuth2ConsentSession, client oidc.Client,
	userSession session.UserSession, details *authentication.UserDetailsExtended, rw http.ResponseWriter, r *http.Request, requester oauthelia2.Requester) {
	var location *url.URL

	if oidc.ParseSpaceDelimitedFromParameter(requester.GetRequestForm(), oidc.FormParameterPrompt).Has(oidc.PromptNone) {
		if client.IsAuthenticationLevelSufficient(userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA), authorization.Subject{Username: userSession.Username, Groups: details.Groups, IP: ctx.RemoteIP()}) {
			handleOAuth2AuthorizationConsentPromptNone(ctx, client, client.GetAuthorizationPolicy(), rw, requester, oauthelia2.ErrConsentRequired, "the user is required to provide consent")
		} else {
			handleOAuth2AuthorizationConsentPromptNone(ctx, client, client.GetAuthorizationPolicy(), rw, requester, oauthelia2.ErrInteractionRequired, "the user is required to perform additional authentication")
		}

		return
	}

	if client.IsAuthenticationLevelSufficient(userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA), authorization.Subject{Username: userSession.Username, Groups: details.Groups, IP: ctx.RemoteIP()}) {
		location = &url.URL{
			Scheme: issuer.Scheme,
			Host:   issuer.Host,
			Path:   issuer.Path,
		}

		query := location.Query()
		query.Set(queryArgFlow, flowNameOpenIDConnect)
		query.Set(queryArgFlowID, consent.ChallengeID.String())

		location.RawQuery = query.Encode()
		location = location.JoinPath(oidc.FrontendEndpointPathConsentDecision)

		ctx.GetLogger().Debugf(logFmtDbgConsentAuthenticationSufficiency, requester.GetID(), client.GetID(), client.GetConsentPolicy(), userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA).String(), "sufficient", client.GetAuthorizationPolicyRequiredLevel(authorization.Subject{Username: userSession.Username, Groups: details.Groups, IP: ctx.RemoteIP()}))
	} else {
		location = handleOIDCAuthorizationConsentGetRedirectionURL(ctx, issuer, consent)

		ctx.GetLogger().Debugf(logFmtDbgConsentAuthenticationSufficiency, requester.GetID(), client.GetID(), client.GetConsentPolicy(), userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA).String(), "insufficient", client.GetAuthorizationPolicyRequiredLevel(authorization.Subject{Username: userSession.Username, Groups: details.Groups, IP: ctx.RemoteIP()}))
	}

	handleOAuth2PushedAuthorizeConsent(ctx, requester, r.Form)

	ctx.GetLogger().Debugf(logFmtDbgConsentRedirect, requester.GetID(), client.GetID(), client.GetConsentPolicy(), location)

	http.Redirect(rw, r, location.String(), http.StatusSeeOther)
}

func handleOAuth2PushedAuthorizeConsent(ctx *middlewares.AutheliaCtx, requester oauthelia2.Requester, form url.Values) {
	if !oidc.IsPushedAuthorizedRequest(requester, ctx.Providers.OpenIDConnect.GetPushedAuthorizeRequestURIPrefix(ctx)) {
		return
	}

	par, err := ctx.Providers.StorageProvider.LoadOAuth2PushedAuthorizationSession(ctx, form.Get(oidc.FormParameterRequestURI))
	if err != nil {
		ctx.GetLogger().WithError(err).Warnf("Authorization Request with id '%s' on client with id '%s' encountered a storage error while trying to make the Pushed Authorize Request session available for consent", requester.GetID(), requester.GetClient().GetID())

		return
	}

	par.Revoked = false

	if err = ctx.Providers.StorageProvider.UpdateOAuth2PushedAuthorizationSession(ctx, *par); err != nil {
		ctx.GetLogger().WithError(err).Warnf("Authorization Request with id '%s' on client with id '%s' encountered a storage error while trying to make the Pushed Authorize Request session available for consent", requester.GetID(), requester.GetClient().GetID())

		return
	}
}

func handleOAuth2AuthorizationConsentPromptLoginRedirect(ctx *middlewares.AutheliaCtx, issuer *url.URL, client oidc.Client, userSession session.UserSession, rw http.ResponseWriter, r *http.Request, requester oauthelia2.Requester, consent *model.OAuth2ConsentSession) {
	ctx.GetLogger().WithFields(map[string]any{"requested_at": consent.RequestedAt, "authenticated_at": userSession.LastVerifiedAuthenticatedTime()}).Debugf("Authorization Request with id '%s' on client with id '%s' is being redirected for reauthentication: prompt type login was requested", requester.GetID(), client.GetID())

	handleOAuth2PushedAuthorizeConsent(ctx, requester, r.Form)

	redirectionURL := issuer.JoinPath(oidc.FrontendEndpointPathConsentDecision)

	query := redirectionURL.Query()
	query.Set(queryArgFlow, flowNameOpenIDConnect)
	query.Set(queryArgFlowID, consent.ChallengeID.String())

	redirectionURL.RawQuery = query.Encode()

	http.Redirect(rw, r, redirectionURL.String(), http.StatusSeeOther)
}

func handleOIDCAuthorizationConsentGetRedirectionURL(_ *middlewares.AutheliaCtx, issuer *url.URL, consent *model.OAuth2ConsentSession) (redirectURL *url.URL) {
	iss := issuer.String()

	if !strings.HasSuffix(iss, "/") {
		iss += "/"
	}

	redirectURL, _ = url.ParseRequestURI(iss)

	query := redirectURL.Query()
	query.Set(queryArgFlow, flowNameOpenIDConnect)
	query.Set(queryArgFlowID, consent.ChallengeID.String())

	redirectURL.RawQuery = query.Encode()

	return redirectURL
}

func handleOAuth2NewConsentSession(ctx *middlewares.AutheliaCtx, subject uuid.UUID, requester oauthelia2.Requester, prefixPAR string) (consent *model.OAuth2ConsentSession, err error) {
	if consent, err = handleOAuth2NewUnboundConsentSession(ctx, subject, requester, prefixPAR); err != nil {
		return nil, err
	}

	var binding string

	if binding, err = handleOAuth2ConsentSessionBind(ctx, consent); err != nil {
		return nil, err
	}

	if err = handleOAuth2ConsentSessionIssueBinding(ctx, binding); err != nil {
		return nil, err
	}

	return consent, nil
}

func handleOAuth2NewUnboundConsentSession(ctx *middlewares.AutheliaCtx, subject uuid.UUID, requester oauthelia2.Requester, prefixPAR string) (consent *model.OAuth2ConsentSession, err error) {
	if oidc.IsPushedAuthorizedRequest(requester, prefixPAR) {
		form := url.Values{}

		form.Set(oidc.FormParameterRequestURI, requester.GetRequestForm().Get(oidc.FormParameterRequestURI))

		if requester.GetRequestForm().Has(oidc.FormParameterClientID) {
			form.Set(oidc.FormParameterClientID, requester.GetRequestForm().Get(oidc.FormParameterClientID))
		}

		consent, err = model.NewOAuth2ConsentSessionWithForm(ctx.GetClock().Now().UTC().Add(time.Minute*10), subject, requester, form)
	} else {
		consent, err = model.NewOAuth2ConsentSession(ctx.GetClock().Now().UTC().Add(time.Minute*10), subject, requester)
	}

	if err != nil {
		return nil, err
	}

	if len(consent.Form) > oauth2RequestFormMaxBytes {
		return nil, oidc.ErrRequestFormTooLarge
	}

	return consent, nil
}

func handleOAuth2ConsentGenerateError(err error) (rfc error) {
	if errors.Is(err, oidc.ErrRequestFormTooLarge) {
		return oidc.ErrRequestFormTooLarge
	}

	return oidc.ErrConsentCouldNotGenerate
}
