// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/federation"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/utils"
)

var errFederationInvalidRedirect = errors.New("federation redirect target is invalid")

// FederationPortalRootGET handles the portal root for federated session cookie domains. When an unauthenticated
// browser reaches the portal root of a domain with federation and auto_redirect enabled it starts the federation flow
// by redirecting to the configured upstream Authelia URL. Otherwise it delegates to next so the normal portal is
// served (displaying the federation sign-in button when federation is enabled without auto_redirect).
func FederationPortalRootGET(next middlewares.RequestHandler) middlewares.RequestHandler {
	return func(ctx *middlewares.AutheliaCtx) {
		if initiateFederation(ctx) {
			return
		}

		if next != nil {
			next(ctx)
		}
	}
}

// FederationStartGET starts the federation flow on a secondary domain when initiated explicitly (for example, by
// clicking the federation sign-in button on the login screen). If the caller already has a session on the secondary
// domain it redirects them to the validated redirection target instead of starting a new federation exchange.
func FederationStartGET(ctx *middlewares.AutheliaCtx) {
	provider, err := ctx.GetSessionProvider()
	if err != nil {
		federationRespondError(ctx, fasthttp.StatusBadRequest)

		return
	}

	config := provider.GetConfig()
	if config.Federation == nil || !config.Federation.Enabled {
		federationRespondError(ctx, fasthttp.StatusBadRequest)

		return
	}

	userSession, err := ctx.GetSession()
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Unable to retrieve session for federation initiation")

		federationRespondError(ctx, fasthttp.StatusInternalServerError)

		return
	}

	rd := string(ctx.QueryArgs().Peek(queryArgRD))

	redirect, err := parseFederationRedirect(config, rd, true)
	if err != nil {
		federationRespondError(ctx, fasthttp.StatusBadRequest)

		return
	}

	if !userSession.IsAnonymous() {
		ctx.SpecialRedirect(resolveFederationPostRedirect(config, redirect), fasthttp.StatusFound)
		setFederationResponseHeaders(ctx)

		return
	}

	startFederation(ctx, config, rd)
}

// FederationAuthorizeGET handles the upstream side of the federation flow. It validates the target federated cookie
// domain, requires the upstream user to be authenticated, and issues a short-lived single-use code which redirects
// back to the secondary domain's federation callback.
func FederationAuthorizeGET(ctx *middlewares.AutheliaCtx) {
	domain := string(ctx.QueryArgs().Peek("domain"))
	state := string(ctx.QueryArgs().Peek("state"))

	if !validFederationParam(domain, 255) || !validFederationParam(state, 512) {
		federationRespondError(ctx, fasthttp.StatusBadRequest)

		return
	}

	target, ok := findFederationTarget(&ctx.Configuration, domain)
	if !ok {
		federationRespondError(ctx, fasthttp.StatusBadRequest)

		return
	}

	issuerURL, err := ctx.IssuerURL()
	if err != nil {
		ctx.GetLogger().WithError(err).Debug("Unable to resolve issuer for federation authorization")

		federationRespondError(ctx, fasthttp.StatusBadRequest)

		return
	}

	if !federationIssuerMatches(issuerURL, target.Federation.UpstreamAutheliaURL) {
		federationRespondError(ctx, fasthttp.StatusBadRequest)

		return
	}

	userSession, err := ctx.GetSession()
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Unable to retrieve session for federation authorization")

		federationRespondError(ctx, fasthttp.StatusInternalServerError)

		return
	}

	if userSession.IsAnonymous() {
		authorizeURL := federationAuthorizeURL(issuerURL, target.Domain, state)
		loginURL := *target.Federation.UpstreamAutheliaURL
		loginURL.RawQuery = url.Values{queryArgRD: []string{authorizeURL.String()}}.Encode()
		loginURL.Fragment = ""
		loginURL.RawFragment = ""

		ctx.SpecialRedirect(loginURL.String(), fasthttp.StatusFound)
		setFederationResponseHeaders(ctx)

		return
	}

	level := userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA)
	if level < authentication.OneFactor {
		federationRespondError(ctx, fasthttp.StatusUnauthorized)

		return
	}

	if ctx.Providers.Federation == nil {
		ctx.GetLogger().Error("Unable to issue federation code: the federation store is not configured")

		federationRespondError(ctx, fasthttp.StatusInternalServerError)

		return
	}

	code, err := generateFederationToken(ctx.GetRandom())
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Unable to generate federation code")

		federationRespondError(ctx, fasthttp.StatusInternalServerError)

		return
	}

	ttl := target.Federation.CodeTTL
	if ttl <= 0 {
		ttl = schema.DefaultSessionCookieFederationCodeTTL
	}

	now := ctx.GetClock().Now()

	entry := federation.Code{
		Subject:                              userSession.Username,
		AuthLevel:                            level,
		FirstFactorAuthnTimestamp:            userSession.FirstFactorAuthnTimestamp,
		FirstFactorAuthnUnverified:           userSession.FirstFactorAuthnUnverified,
		SecondFactorAuthnTimestamp:           userSession.SecondFactorAuthnTimestamp,
		SecondFactorPossessionAuthnTimestamp: userSession.SecondFactorPossessionAuthnTimestamp,
		AuthenticationMethodRefs:             userSession.AuthenticationMethodRefs,
		TargetDomain:                         target.Domain,
		StateHash:                            federation.HashState(state),
		ExpiresAt:                            now.Add(ttl),
		KeepMeLoggedIn:                       userSession.KeepMeLoggedIn,
	}

	if err = ctx.Providers.Federation.Save(ctx, code, entry); err != nil {
		ctx.GetLogger().WithError(err).Error("Unable to save federation code")

		federationRespondError(ctx, fasthttp.StatusInternalServerError)

		return
	}

	callbackURL := federationCallbackURL(target, url.Values{
		queryArgCode:  []string{code},
		queryArgState: []string{state},
	})

	ctx.SpecialRedirect(callbackURL.String(), fasthttp.StatusFound)
	setFederationResponseHeaders(ctx)
}

// FederationCallbackGET handles the secondary side of the federation flow. It verifies the state cookie, atomically
// consumes the single-use code, creates a session bound to the secondary cookie domain, and redirects the user to the
// validated post-authentication target.
func FederationCallbackGET(ctx *middlewares.AutheliaCtx) {
	provider, err := ctx.GetSessionProvider()
	if err != nil {
		federationRespondError(ctx, fasthttp.StatusBadRequest)

		return
	}

	config := provider.GetConfig()
	if config.Federation == nil || !config.Federation.Enabled {
		federationRespondError(ctx, fasthttp.StatusBadRequest)

		return
	}

	stateCookiePath := federationCallbackBrowserPath(config)
	fail := func(status int) {
		federationRespondError(ctx, status)
		clearFederationStateCookie(ctx, stateCookiePath)
	}

	code := string(ctx.QueryArgs().Peek(queryArgCode))
	state := string(ctx.QueryArgs().Peek(queryArgState))

	if !validFederationParam(code, 512) || !validFederationParam(state, 512) {
		fail(fasthttp.StatusBadRequest)

		return
	}

	rawStateCookie := ctx.GetCookie(federation.StateCookieName)
	if rawStateCookie == "" {
		fail(fasthttp.StatusBadRequest)

		return
	}

	now := ctx.GetClock().Now()

	stateCookie, err := federation.NewStateCodec(ctx.Configuration.Session.Secret).Open(rawStateCookie, now)
	if err != nil {
		fail(fasthttp.StatusBadRequest)

		return
	}

	if !strings.EqualFold(stateCookie.TargetDomain, config.Domain) || subtle.ConstantTimeCompare([]byte(stateCookie.Value), []byte(state)) != 1 {
		fail(fasthttp.StatusBadRequest)

		return
	}

	redirect, err := parseFederationRedirect(config, stateCookie.Redirect, true)
	if err != nil {
		fail(fasthttp.StatusBadRequest)

		return
	}

	if ctx.Providers.Federation == nil {
		ctx.GetLogger().Error("Unable to consume federation code: the federation store is not configured")

		fail(fasthttp.StatusInternalServerError)

		return
	}

	entry, err := ctx.Providers.Federation.Consume(ctx, code, now)
	if err != nil {
		ctx.GetLogger().WithError(err).Debug("Federation code could not be consumed")

		fail(fasthttp.StatusBadRequest)

		return
	}

	if !strings.EqualFold(entry.TargetDomain, config.Domain) ||
		subtle.ConstantTimeCompare([]byte(entry.StateHash), []byte(federation.HashState(state))) != 1 ||
		entry.Subject == "" ||
		entry.AuthLevel < authentication.OneFactor ||
		!entry.ExpiresAt.After(now) {
		fail(fasthttp.StatusBadRequest)

		return
	}

	userSession := provider.New(entry.Subject)

	userSession.KeepMeLoggedIn = entry.KeepMeLoggedIn && !config.DisableRememberMe
	userSession.LastActivity = now.Unix()
	userSession.FirstFactorAuthnTimestamp = entry.FirstFactorAuthnTimestamp
	userSession.FirstFactorAuthnUnverified = entry.FirstFactorAuthnUnverified
	userSession.SecondFactorAuthnTimestamp = entry.SecondFactorAuthnTimestamp
	userSession.SecondFactorPossessionAuthnTimestamp = entry.SecondFactorPossessionAuthnTimestamp
	userSession.AuthenticationMethodRefs = entry.AuthenticationMethodRefs
	userSession.AuthenticationMethodRefs.Extra = slices.Clone(entry.AuthenticationMethodRefs.Extra)

	if userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA) != entry.AuthLevel {
		fail(fasthttp.StatusBadRequest)

		return
	}

	if ctx.Configuration.AuthenticationBackend.RefreshInterval.Update() {
		userSession.RefreshTTL = now.Add(ctx.Configuration.AuthenticationBackend.RefreshInterval.Value())
	}

	if err = provider.Destroy(ctx); err != nil {
		ctx.GetLogger().WithError(err).Trace("Failed to destroy session before federation authentication")
	}

	if err = provider.Regenerate(ctx); err != nil {
		ctx.GetLogger().WithError(err).Error("Failed to regenerate session before federation authentication")

		fail(fasthttp.StatusInternalServerError)

		return
	}

	if err = provider.Save(ctx, &userSession); err != nil {
		ctx.GetLogger().WithError(err).Error("Unable to save federated session")

		fail(fasthttp.StatusInternalServerError)

		return
	}

	target := resolveFederationPostRedirect(config, redirect)

	ctx.SpecialRedirect(target, fasthttp.StatusFound)
	clearFederationStateCookie(ctx, stateCookiePath)
	setFederationResponseHeaders(ctx)
}

func resolveFederationPostRedirect(config schema.SessionCookie, redirect *url.URL) string {
	switch {
	case redirect != nil:
		return redirect.String()
	case config.DefaultRedirectionURL != nil:
		if u, err := parseFederationRedirect(config, config.DefaultRedirectionURL.String(), false); err == nil && u != nil {
			return u.String()
		}
	}

	if config.AutheliaURL != nil {
		return config.AutheliaURL.String()
	}

	return "/"
}

func initiateFederation(ctx *middlewares.AutheliaCtx) bool {
	provider, err := ctx.GetSessionProvider()
	if err != nil {
		return false
	}

	config := provider.GetConfig()
	if config.Federation == nil || !config.Federation.Enabled || !config.Federation.AutoRedirect {
		return false
	}

	userSession, err := ctx.GetSession()
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Unable to retrieve session for federation initiation")

		federationRespondError(ctx, fasthttp.StatusInternalServerError)

		return true
	}

	if !userSession.IsAnonymous() {
		return false
	}

	rd := string(ctx.QueryArgs().Peek(queryArgRD))
	if _, err = parseFederationRedirect(config, rd, true); err != nil {
		federationRespondError(ctx, fasthttp.StatusBadRequest)

		return true
	}

	startFederation(ctx, config, rd)

	return true
}

func startFederation(ctx *middlewares.AutheliaCtx, config schema.SessionCookie, rd string) {
	state, err := generateFederationToken(ctx.GetRandom())
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Unable to generate federation state")

		federationRespondError(ctx, fasthttp.StatusInternalServerError)

		return
	}

	now := ctx.GetClock().Now()
	expires := now.Add(federation.StateTTL)

	sealed, err := federation.NewStateCodec(ctx.Configuration.Session.Secret).Seal(federation.State{
		Value:        state,
		TargetDomain: config.Domain,
		Redirect:     rd,
		ExpiresAt:    expires.Unix(),
	})
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Unable to seal federation state")

		federationRespondError(ctx, fasthttp.StatusInternalServerError)

		return
	}

	setFederationStateCookie(ctx, sealed, federationCallbackBrowserPath(config), expires)

	authorizeURL := federationAuthorizeURL(config.Federation.UpstreamAutheliaURL, config.Domain, state)
	ctx.SpecialRedirect(authorizeURL.String(), fasthttp.StatusFound)
	setFederationResponseHeaders(ctx)
}

func generateFederationToken(provider random.Provider) (string, error) {
	value, err := provider.BytesCustomErr(32, nil)
	if err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(value), nil
}

func findFederationTarget(config *schema.Configuration, domain string) (target schema.SessionCookie, ok bool) {
	for _, cookie := range config.Session.Cookies {
		if strings.EqualFold(cookie.Domain, domain) && cookie.Federation != nil && cookie.Federation.Enabled {
			return cookie, true
		}
	}

	return target, false
}

func federationIssuerMatches(issuer, upstream *url.URL) bool {
	if issuer == nil || upstream == nil {
		return false
	}

	if !strings.EqualFold(issuer.Scheme, upstream.Scheme) || !strings.EqualFold(issuer.Host, upstream.Host) {
		return false
	}

	return strings.TrimRight(issuer.Path, "/") == strings.TrimRight(upstream.Path, "/")
}

func federationCallbackBrowserPath(config schema.SessionCookie) string {
	callbackPath := schema.DefaultSessionCookieFederationCallbackPath
	if config.Federation != nil && config.Federation.CallbackPath != "" {
		callbackPath = config.Federation.CallbackPath
	}

	if config.AutheliaURL == nil {
		return callbackPath
	}

	return config.AutheliaURL.JoinPath(callbackPath).Path
}

func federationCallbackURL(config schema.SessionCookie, query url.Values) *url.URL {
	callback := *config.AutheliaURL
	callback.Path = federationCallbackBrowserPath(config)
	callback.RawPath = ""
	callback.RawQuery = query.Encode()
	callback.Fragment = ""
	callback.RawFragment = ""

	return &callback
}

func federationAuthorizeURL(upstream *url.URL, domain, state string) *url.URL {
	authorize := *upstream
	authorize = *upstream.JoinPath("/api/authz/federation/authorize")
	authorize.RawPath = ""
	authorize.RawQuery = url.Values{
		queryArgDomain: []string{domain},
		queryArgState:  []string{state},
	}.Encode()
	authorize.Fragment = ""
	authorize.RawFragment = ""

	return &authorize
}

func parseFederationRedirect(config schema.SessionCookie, raw string, applyAllowed bool) (*url.URL, error) {
	if raw == "" {
		return nil, nil
	}

	target, err := url.ParseRequestURI(raw)
	if err != nil || target == nil || !strings.EqualFold(target.Scheme, "https") || target.Host == "" || target.User != nil || target.Opaque != "" {
		return nil, errFederationInvalidRedirect
	}

	hostname := target.Hostname()
	if !utils.IsHostnameValid(hostname) || !utils.HasDomainSuffix(hostname, config.Domain) {
		return nil, errFederationInvalidRedirect
	}

	if applyAllowed && config.Federation != nil && len(config.Federation.AllowedRedirectDomains) != 0 {
		allowed := false

		for _, domain := range config.Federation.AllowedRedirectDomains {
			if utils.HasDomainSuffix(hostname, domain) {
				allowed = true

				break
			}
		}

		if !allowed {
			return nil, errFederationInvalidRedirect
		}
	}

	return target, nil
}

func validFederationParam(value string, maximum int) bool {
	if len(value) == 0 || len(value) > maximum {
		return false
	}

	for i := range len(value) {
		if value[i] <= 0x20 || value[i] == 0x7f {
			return false
		}
	}

	return true
}

func setFederationStateCookie(ctx *middlewares.AutheliaCtx, value, path string, expires time.Time) {
	ctx.SetCookie(&http.Cookie{
		Name:     federation.StateCookieName,
		Value:    value,
		Path:     path,
		Expires:  expires,
		MaxAge:   int(federation.StateTTL / time.Second),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearFederationStateCookie(ctx *middlewares.AutheliaCtx, path string) {
	ctx.SetCookie(&http.Cookie{
		Name:     federation.StateCookieName,
		Path:     path,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func federationRespondError(ctx *middlewares.AutheliaCtx, status int) {
	ctx.ReplyStatusCode(status)
	setFederationResponseHeaders(ctx)
}

func setFederationResponseHeaders(ctx *middlewares.AutheliaCtx) {
	ctx.Response.Header.Set(fasthttp.HeaderReferrerPolicy, "no-referrer")
	ctx.Response.Header.Set(fasthttp.HeaderCacheControl, "no-store")
}
