// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"net/url"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/valyala/fasthttp"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/regulation"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/storage"
)

// FirstFactorExternalIdentityCallbackGET is the redirect URI endpoint for external identity logins which use the
// query response mode, or the fragment response mode when the request has no query. The authorization response is relayed
// from the portal origin to FirstFactorExternalIdentityCallbackPOST, as the session cookie always has a SameSite value of
// Strict and the browser doesn't send it when the external provider returns the user.
func FirstFactorExternalIdentityCallbackGET(ctx *middlewares.AutheliaCtx) {
	handleExternalIdentityCallbackGET(ctx, false)
}

// FirstFactorExternalIdentityCallbackPOST is the redirect URI endpoint for external identity logins which use
// the form post response mode, and is what receives the authorization response of every response mode once it's relayed.
// The authorization response the external provider posts is first relayed from the portal origin the same way. A relayed
// response is always answered with a redirect, never rendering content controlled by the external provider.
func FirstFactorExternalIdentityCallbackPOST(ctx *middlewares.AutheliaCtx) {
	handleExternalIdentityCallbackPOST(ctx, false)
}

// FirstFactorExternalIdentitySharedCallbackGET is the redirect URI endpoint shared by the external identity providers
// configured to use it, for logins which use the query response mode. The URI does not identify the provider, so the
// provider is the one the flow in progress was started with, and the authorization response must carry the 'iss'
// parameter described by RFC9207 which is validated against it.
func FirstFactorExternalIdentitySharedCallbackGET(ctx *middlewares.AutheliaCtx) {
	handleExternalIdentityCallbackGET(ctx, true)
}

// FirstFactorExternalIdentitySharedCallbackPOST is the shared redirect URI endpoint for external identity logins which
// use the form post response mode.
func FirstFactorExternalIdentitySharedCallbackPOST(ctx *middlewares.AutheliaCtx) {
	handleExternalIdentityCallbackPOST(ctx, true)
}

func handleExternalIdentityCallbackGET(ctx *middlewares.AutheliaCtx, shared bool) {
	args := ctx.QueryArgs()

	if args.Len() == 0 {
		if externalIdentityCallbackFragmentRelay(ctx, shared) {
			return
		}
	} else if externalIdentityCallbackRelay(ctx, args, identity.ResponseModeQuery, shared) {
		return
	}

	handleExternalIdentityCallback(ctx, externalIdentityCallbackParameters(args), identity.ResponseModeQuery, shared)
}

func handleExternalIdentityCallbackPOST(ctx *middlewares.AutheliaCtx, shared bool) {
	args := ctx.PostArgs()

	relay := string(args.Peek(formArgExternalIdentityRelay))

	// Only the pages which relay a response mark it as relayed, and they have the origin of the portal. This is before the
	// flow is taken from the session so that another origin can't end the flow in progress with a response it marked.
	if relay != "" && !ctx.IsSameOriginRequest() {
		ctx.Logger.Errorf("%s: the relayed response is from another origin", logFmtErrExternalIdentityCallback)

		externalIdentityRedirect(ctx, pathExternalIdentityError)

		return
	}

	switch relay {
	case "":
		if externalIdentityCallbackRelay(ctx, args, identity.ResponseModeFormPost, shared) {
			return
		}
	case identity.ResponseModeFragment:
		// A fragment which can't be parsed has no parameters, so it's rejected the same way as any other invalid response.
		parameters, err := identity.ParseAuthorizationResponseFragment(string(args.Peek(formArgExternalIdentityFragment)))
		if err != nil {
			ctx.Logger.WithError(err).Error(logFmtErrExternalIdentityCallback)
		}

		handleExternalIdentityCallback(ctx, parameters, identity.ResponseModeFragment, shared)

		return
	case identity.ResponseModeQuery:
		handleExternalIdentityCallback(ctx, externalIdentityCallbackParameters(args), identity.ResponseModeQuery, shared)

		return
	}

	handleExternalIdentityCallback(ctx, externalIdentityCallbackParameters(args), identity.ResponseModeFormPost, shared)
}

// externalIdentityCallbackFragmentRelay responds with a page which posts the fragment of the redirect URI to the redirect
// URI. The browser never sends the fragment, so a request for the redirect URI of a provider which uses the fragment
// response mode never has the authorization response.
func externalIdentityCallbackFragmentRelay(ctx *middlewares.AutheliaCtx, shared bool) (relayed bool) {
	provider, ok := externalIdentityCallbackFragmentRelayProvider(ctx, shared)
	if !ok {
		return false
	}

	redirectURI, err := externalIdentityRedirectURI(ctx, provider)
	if err != nil {
		ctx.Logger.WithError(err).WithField("provider", provider.ID()).Error(logFmtErrExternalIdentityCallback)

		externalIdentityRedirect(ctx, pathExternalIdentityError)

		return true
	}

	ctx.SetUserValue(middlewares.UserValueKeyExternalIdentityResponseModeFragment, true)
	ctx.SetContentType("text/html; charset=utf-8")
	ctx.SetStatusCode(fasthttp.StatusOK)

	if err = ctx.Providers.Templates.GetExternalIdentityAuthorizeResponseFragmentTemplate().Execute(ctx, struct{ RedirURL string }{redirectURI}); err != nil {
		ctx.Logger.WithError(err).WithField("provider", provider.ID()).Error(logFmtErrExternalIdentityCallback)
	}

	return true
}

func externalIdentityCallbackFragmentRelayProvider(ctx *middlewares.AutheliaCtx, shared bool) (provider identity.Provider, ok bool) {
	if !shared {
		id, _ := ctx.UserValue("provider").(string)

		provider, ok = ctx.Providers.ExternalIdentity.Get(id)

		return provider, ok && !provider.SharedRedirectURI() && provider.ResponseMode() == identity.ResponseModeFragment
	}

	// The page is the same for every provider which uses the shared redirect URI. The provider of the response is only
	// known, and only matters, once the page has posted it.
	for _, provider = range ctx.Providers.ExternalIdentity.All() {
		if provider.SharedRedirectURI() && provider.ResponseMode() == identity.ResponseModeFragment {
			return provider, true
		}
	}

	return nil, false
}

// externalIdentityCallbackRelay responds with a page from the origin of the portal which posts the authorization response
// to the redirect URI again, which the browser sends the session cookie with. Nothing about the response is validated
// until then. The relayed response is marked with the response mode it was delivered with, so that it's still rejected when
// it isn't the one the provider is configured to use.
func externalIdentityCallbackRelay(ctx *middlewares.AutheliaCtx, args *fasthttp.Args, mode string, shared bool) (relayed bool) {
	provider, ok := externalIdentityCallbackRelayProvider(ctx, args, shared)
	if !ok || provider.ResponseMode() != mode || provider.SharedRedirectURI() != shared {
		return false
	}

	redirectURI, err := externalIdentityRedirectURI(ctx, provider)
	if err != nil {
		ctx.Logger.WithError(err).WithField("provider", provider.ID()).Error(logFmtErrExternalIdentityCallback)

		externalIdentityRedirect(ctx, pathExternalIdentityError)

		return true
	}

	parameters := url.Values{formArgExternalIdentityRelay: []string{mode}}

	for _, name := range externalIdentityCallbackRelayParameters {
		for _, value := range args.PeekMulti(name) {
			parameters.Add(name, string(value))
		}
	}

	ctx.SetUserValue(middlewares.UserValueKeyOpenIDConnectResponseModeFormPost, true)
	ctx.SetContentType("text/html; charset=utf-8")
	ctx.SetStatusCode(fasthttp.StatusOK)

	oauthelia2.DefaultFormPostResponseWriter(ctx, ctx.Providers.Templates.GetOpenIDConnectAuthorizeResponseFormPostTemplate(), redirectURI, parameters)

	return true
}

func externalIdentityCallbackRelayProvider(ctx *middlewares.AutheliaCtx, args *fasthttp.Args, shared bool) (provider identity.Provider, ok bool) {
	if !shared {
		id, _ := ctx.UserValue("provider").(string)

		return ctx.Providers.ExternalIdentity.Get(id)
	}

	issuer := identity.AuthorizationResponseIssuer(externalIdentityCallbackParameters(args))

	if issuer == "" {
		return nil, false
	}

	for _, provider = range ctx.Providers.ExternalIdentity.All() {
		if provider.SharedRedirectURI() && provider.Issuer() == issuer {
			return provider, true
		}
	}

	return nil, false
}

// externalIdentityCallbackParameters returns every value of every parameter, as a response which repeats a parameter must
// be rejected. The marker of a relayed response is not part of the response.
func externalIdentityCallbackParameters(args *fasthttp.Args) (parameters url.Values) {
	parameters = url.Values{}

	for name, value := range args.All() {
		parameters.Add(string(name), string(value))
	}

	parameters.Del(formArgExternalIdentityRelay)

	return parameters
}

func externalIdentityRedirectURIName(shared bool) string {
	if shared {
		return "the shared redirect uri"
	}

	return "the redirect uri of the provider"
}

//nolint:gocyclo // The function is a linear sequence of validations which is clearer than the sum of its parts.
func handleExternalIdentityCallback(ctx *middlewares.AutheliaCtx, parameters url.Values, mode string, shared bool) {
	userSession, err := ctx.GetSession()
	if err != nil {
		ctx.Logger.WithError(err).Errorf("%s: %s", logFmtErrExternalIdentityCallback, errStrUserSessionData)

		externalIdentityRedirect(ctx, pathExternalIdentityError)

		return
	}

	flow := userSession.ExternalIdentity

	// The shared redirect URI does not identify the provider, so the provider is the one the flow in progress was started
	// with. The 'iss' parameter which must accompany a response delivered to it is validated against that provider.
	id, _ := ctx.UserValue("provider").(string)

	if shared && flow != nil {
		id = flow.Provider
	}

	log := ctx.Logger.WithField("provider", id)

	provider, ok := ctx.Providers.ExternalIdentity.Get(id)

	// ASVS v5.0.0-10.2.1: another site can deliver a response to the browser of the user, but it doesn't know the state. The
	// flow is left in progress so that the response of the external provider can still complete it.
	matches := flow != nil && flow.Provider == id && ok && provider.IsResponseTo(flow.Handle, parameters)

	failure := externalIdentityCallbackErrorLocation(&userSession, flow, id, matches)

	// The flow state is single use. It is taken from the session and persisted as absent before anything else about the
	// response is validated so a replayed callback cannot reuse it.
	if matches {
		userSession.ExternalIdentity = nil

		if err = ctx.SaveSession(&userSession); err != nil {
			log.WithError(err).Errorf("%s: %s", logFmtErrExternalIdentityCallback, errStrUserSessionDataSave)

			externalIdentityRedirect(ctx, failure)

			return
		}
	}

	switch {
	case flow == nil:
		log.Errorf("%s: there is no flow in progress", logFmtErrExternalIdentityCallback)

		externalIdentityRedirect(ctx, failure)

		return
	case !ok:
		log.Errorf("%s: %s", logFmtErrExternalIdentityCallback, errStrExternalIdentityProviderUnknown)

		externalIdentityRedirect(ctx, failure)

		return
	case provider.SharedRedirectURI() != shared:
		// The response must arrive at the redirect URI it was requested with. A response which arrives at any other
		// redirect URI was never meant for this flow.
		log.Errorf("%s: the authorization response was delivered to %s but the provider is configured to use %s", logFmtErrExternalIdentityCallback, externalIdentityRedirectURIName(shared), externalIdentityRedirectURIName(provider.SharedRedirectURI()))

		externalIdentityRedirect(ctx, failure)

		return
	case flow.Provider != id:
		log.Errorf("%s: the flow in progress is for the provider '%s'", logFmtErrExternalIdentityCallback, flow.Provider)

		externalIdentityRedirect(ctx, failure)

		return
	case !matches:
		log.Errorf("%s: the state of the authorization response is not the state of the flow in progress, which has been retained", logFmtErrExternalIdentityCallback)

		externalIdentityRedirect(ctx, failure)

		return
	case provider.ResponseMode() != mode:
		// The response must arrive the way it was requested. Accepting it any other way would let an authorization
		// response which was never meant for this flow be replayed through the response mode the provider does not use.
		log.Errorf("%s: the authorization response was delivered with the '%s' response mode but the provider is configured to use the '%s' response mode", logFmtErrExternalIdentityCallback, mode, provider.ResponseMode())

		externalIdentityRedirect(ctx, failure)

		return
	case ctx.GetClock().Now().After(flow.Expires):
		log.Errorf("%s: the flow has expired", logFmtErrExternalIdentityCallback)

		externalIdentityRedirect(ctx, failure)

		return
	}

	var redirectURI string

	if redirectURI, err = externalIdentityRedirectURI(ctx, provider); err != nil {
		log.WithError(err).Error(logFmtErrExternalIdentityCallback)

		externalIdentityRedirect(ctx, failure)

		return
	}

	var claims *identity.IdentityClaims

	// The provider validates every parameter of the response against the handle, including the 'state', 'iss', and 'error'
	// parameters. The values an error includes are sanitized by the provider, and none of them is ever rendered.
	if claims, err = provider.Complete(ctx, identity.CompletionRequest{
		Parameters:   parameters,
		ResponseMode: mode,
		Handle:       flow.Handle,
		RedirectURI:  redirectURI,
		Language:     flow.Language,
	}); err != nil {
		log.WithError(err).Error(logFmtErrExternalIdentityCallback)

		externalIdentityRedirect(ctx, failure)

		return
	}

	// The account link is looked up by the provider type, issuer, and subject alone. The 'email' claim is not verified by Authelia
	// and must never be used to find, match, or link an account.
	link, err := ctx.Providers.StorageProvider.LoadExternalIdentityLinkBySubject(ctx, provider.Protocol(), provider.Type(), claims.Issuer, claims.Subject)

	switch {
	case (err == nil || errors.Is(err, storage.ErrNoExternalIdentityLink)) && isExternalIdentityReauthentication(&userSession, flow):
		handleExternalIdentityCallbackReauthenticate(ctx, provider, &userSession, flow, claims, link, failure)
	case err == nil && !userSession.IsAnonymous():
		handleExternalIdentityCallbackLinkedAuthenticated(ctx, provider, userSession.Username, link.Username)
	case err == nil:
		handleExternalIdentityCallbackLinked(ctx, provider, flow, claims, link.ID, link.Username)
	case errors.Is(err, storage.ErrNoExternalIdentityLink):
		handleExternalIdentityCallbackUnlinked(ctx, provider, claims)
	default:
		log.WithError(err).Error(logFmtErrExternalIdentityCallback)

		externalIdentityRedirect(ctx, failure)
	}
}

func handleExternalIdentityCallbackLinkedAuthenticated(ctx *middlewares.AutheliaCtx, provider identity.Provider, current, linked string) {
	log := ctx.Logger.WithFields(map[string]any{"provider": provider.ID(), "username": current})

	if current != linked {
		log.WithField("linked_username", linked).Errorf("%s: the external identity is already linked to another user", logFmtErrExternalIdentityCallback)

		externalIdentityRedirect(ctx, externalIdentityLinkingErrorLocation(provider.ID()))

		return
	}

	log.Info("The external identity is already linked to the authenticated user: the session has not been changed")

	externalIdentityRedirect(ctx, pathExternalIdentityLinkedAccounts)
}

func handleExternalIdentityCallbackLinked(ctx *middlewares.AutheliaCtx, provider identity.Provider, flow *session.ExternalIdentityFlow, claims *identity.IdentityClaims, id int, username string) {
	log := ctx.Logger.WithFields(map[string]any{"provider": provider.ID(), "username": username})

	var (
		ban     regulation.BanType
		value   string
		expires *time.Time
		err     error
	)

	if ban, value, expires, err = ctx.Providers.Regulator.BanCheck(ctx, username); err != nil {
		if errors.Is(err, regulation.ErrUserIsBanned) {
			doMarkAuthenticationAttemptWithRequest(ctx, false, regulation.NewBan(ban, value, expires), regulation.AuthType1FA, flow.TargetURL, flow.RequestMethod, nil)
		} else {
			log.WithError(err).Errorf(logFmtErrRegulationFail, regulation.AuthType1FA, username)
		}

		externalIdentityRedirect(ctx, pathExternalIdentityError)

		return
	}

	var (
		details  *authentication.UserDetails
		extended *authentication.UserDetailsExtended
	)

	if details, extended, err = getFirstFactorUserDetails(ctx, username); err != nil || details == nil {
		doMarkAuthenticationAttemptWithRequest(ctx, false, regulation.NewBan(regulation.BanTypeNone, username, nil), regulation.AuthType1FA, flow.TargetURL, flow.RequestMethod, err)

		externalIdentityRedirect(ctx, pathExternalIdentityError)

		return
	}

	var sessionProvider session.Strategy

	if sessionProvider, err = externalIdentityResetSession(ctx, log, username); err != nil {
		externalIdentityRedirect(ctx, pathExternalIdentityError)

		return
	}

	var required bool

	if required, err = isPasswordChangeRequiredDetails(ctx, extended); err != nil {
		log.WithError(err).Errorf("%s: error occurred determining if a password change is required", logFmtErrExternalIdentityCallback)

		externalIdentityRedirect(ctx, pathExternalIdentityError)

		return
	}

	if required {
		handleExternalIdentityCallbackPasswordChangeRequired(ctx, log, sessionProvider, flow, details.Username, username)

		return
	}

	userSession := sessionProvider.New(details.Username)

	// The remember me policy is applied here rather than when the flow was started as the configuration in force when
	// the session is actually created is the one which must be honored. The value stored in the flow state is only
	// the users request; it is not authoritative.
	keepMeLoggedIn := !sessionProvider.GetConfig().DisableRememberMe && flow.KeepMeLoggedIn

	ctx.GetLogger().Tracef(logFmtTraceProfileDetails, details.Username, details.Groups, details.Emails)

	userSession.SetOneFactorExternalIdentity(ctx.GetClock().Now(), claims.AuthenticatedAt, keepMeLoggedIn)

	// Authelia does not observe the authentication performed at the external provider. The provider decides which
	// Authentication Method Reference values are adopted, from what it asserted and what the administrator configured.
	if amr := provider.AuthenticationMethodsReference(claims.AuthenticationMethodsReference); len(amr) != 0 {
		userSession.AuthenticationMethodRefs = userSession.AuthenticationMethodRefs.Merge(authorization.NewAuthenticationMethodsReferencesFromClaim(amr))
	}

	if ctx.Configuration.AuthenticationBackend.RefreshInterval.Update() {
		userSession.RefreshTTL = ctx.GetClock().Now().Add(ctx.Configuration.AuthenticationBackend.RefreshInterval.Value())
	}

	if err = ctx.SaveSession(&userSession); err != nil {
		log.WithError(err).Errorf("%s: %s", logFmtErrExternalIdentityCallback, errStrUserSessionDataSave)

		externalIdentityRedirect(ctx, pathExternalIdentityError)

		return
	}

	if !retainExternalIdentitySession(ctx, log, sessionProvider, provider, claims, userSession.PublicID, flow) {
		externalIdentityRedirect(ctx, pathExternalIdentityError)

		return
	}

	recordUserSignIn(ctx, userSession.Username)

	if err = ctx.Providers.StorageProvider.UpdateExternalIdentityLinkSignIn(ctx, id, ctx.GetClock().Now()); err != nil {
		log.WithError(err).Warnf("%s: the sign in could not be recorded against the link", logFmtErrExternalIdentityCallback)
	}

	doMarkAuthenticationAttemptWithRequest(ctx, true, regulation.NewBan(regulation.BanTypeNone, username, nil), regulation.AuthType1FA, flow.TargetURL, flow.RequestMethod, nil)

	if flow.Flow != "" {
		handleExternalIdentityFlowRedirect(ctx, &userSession, details, flow.FlowID, flow.Flow, flow.SubFlow, flow.UserCode)

		return
	}

	Handle1FARedirect(ctx, flow.TargetURL, flow.RequestMethod, userSession.Username, details.Groups)
}

func handleExternalIdentityCallbackPasswordChangeRequired(ctx *middlewares.AutheliaCtx, log *logrus.Entry, strategy session.Strategy, flow *session.ExternalIdentityFlow, username, linked string) {
	userSession := setPasswordChangeRequiredSession(ctx, strategy, username)

	if err := ctx.SaveSession(&userSession); err != nil {
		log.WithError(err).Errorf("%s: %s", logFmtErrExternalIdentityCallback, errStrUserSessionDataSave)

		externalIdentityRedirect(ctx, pathExternalIdentityError)

		return
	}

	doMarkAuthenticationAttemptWithRequest(ctx, true, regulation.NewBan(regulation.BanTypeNone, linked, nil), regulation.AuthType1FA, flow.TargetURL, flow.RequestMethod, nil)

	externalIdentityRedirect(ctx, pathRoot)
}

func retainExternalIdentitySession(ctx *middlewares.AutheliaCtx, log *logrus.Entry, strategy session.Strategy, provider identity.Provider, claims *identity.IdentityClaims, publicID string, flow *session.ExternalIdentityFlow) (retained bool) {
	err := recordExternalIdentitySession(ctx, strategy, provider, claims, publicID, flow.Expires.Add(-timeoutExternalIdentityFlow))
	if err == nil {
		return true
	}

	log.WithError(err).Errorf("%s: the session can't be retained as a logout at the external provider or removing the link couldn't end it", logFmtErrExternalIdentityCallback)

	if err = strategy.Destroy(ctx); err != nil {
		log.WithError(err).Errorf("%s: error occurred destroying the session", logFmtErrExternalIdentityCallback)
	}

	return false
}

func handleExternalIdentityFlowRedirect(ctx *middlewares.AutheliaCtx, userSession *session.UserSession, details *authentication.UserDetails, id, flow, subflow, userCode string) {
	response := resolveFlowResponse(ctx, userSession, details, id, flow, subflow, userCode)

	switch response.kind {
	case flowResponseKindRedirect:
		ctx.SpecialRedirect(response.redirect, fasthttp.StatusFound)
	case flowResponseKindSecondFactor:
		query := url.Values{}

		query.Set(queryArgFlow, flow)

		if id != "" {
			query.Set(queryArgFlowID, id)
		}

		if subflow != "" {
			query.Set(queryArgSubflow, subflow)
		}

		if userCode != "" {
			query.Set(queryArgUserCode, userCode)
		}

		ctx.SpecialRedirect(ctx.TemplateRootURL().ResolveReference(&url.URL{RawQuery: query.Encode()}).String(), fasthttp.StatusFound)
	default:
		externalIdentityRedirect(ctx, pathExternalIdentityError)
	}
}

func externalIdentityResetSession(ctx *middlewares.AutheliaCtx, log *logrus.Entry, username string) (provider session.Strategy, err error) {
	if provider, err = ctx.GetSessionProvider(); err != nil {
		log.WithError(err).Errorf("%s: %s", logFmtErrExternalIdentityCallback, errStrSessionProvider)

		return nil, err
	}

	if err = provider.Destroy(ctx); err != nil {
		log.WithError(err).Trace("Failed to destroy session during the external identity callback")
	}

	if err = provider.Regenerate(ctx); err != nil {
		log.WithError(err).Errorf(logFmtErrSessionRegenerate, regulation.AuthType1FA, username)

		return nil, err
	}

	return provider, nil
}

func handleExternalIdentityCallbackUnlinked(ctx *middlewares.AutheliaCtx, provider identity.Provider, claims *identity.IdentityClaims) {
	userSession, err := ctx.GetSession()
	if err != nil {
		ctx.Logger.WithError(err).Errorf("%s: %s", logFmtErrExternalIdentityCallback, errStrUserSessionData)

		externalIdentityRedirect(ctx, pathExternalIdentityError)

		return
	}

	// No identity bearing value is carried across the authentication boundary. When the session is anonymous the
	// validated identity is discarded entirely and only the provider identifier is handed back to the portal so the
	// flow can be performed again by the user once they have authenticated. An attacker who can plant a session cookie
	// on the Authelia domain therefore cannot plant a proposal for their own external identity: the only value they
	// can influence is the provider identifier, which merely offers the victim a link to the victims own account.
	if userSession.IsAnonymous() {
		ctx.Logger.WithField("provider", provider.ID()).Info("The external identity is not linked to a local account and the session is not authenticated: the identity has been discarded and the user must authenticate before the link can be proposed")

		userSession.ExternalIdentityPending = nil

		if err = ctx.SaveSession(&userSession); err != nil {
			ctx.Logger.WithError(err).Errorf("%s: %s", logFmtErrExternalIdentityCallback, errStrUserSessionDataSave)

			externalIdentityRedirect(ctx, pathExternalIdentityError)

			return
		}

		externalIdentityRedirect(ctx, pathExternalIdentityLink+"?"+queryArgLinkProvider+"="+url.QueryEscape(provider.ID()))

		return
	}

	// The 'email' claim is stored for display purposes only. Authelia must never use this value to find, match, or link
	// an account.
	userSession.ExternalIdentityPending = &session.ExternalIdentityPending{
		Provider:       provider.ID(),
		Protocol:       provider.Protocol(),
		Type:           provider.Type(),
		Issuer:         claims.Issuer,
		Subject:        claims.Subject,
		RemoteUsername: claims.PreferredUsername,
		DisplayName:    claims.Name,
		Email:          claims.Email,
		Expires:        ctx.GetClock().Now().Add(timeoutExternalIdentityPending),
	}

	if err = ctx.SaveSession(&userSession); err != nil {
		ctx.Logger.WithError(err).Errorf("%s: %s", logFmtErrExternalIdentityCallback, errStrUserSessionDataSave)

		externalIdentityRedirect(ctx, externalIdentityLinkingErrorLocation(provider.ID()))

		return
	}

	externalIdentityRedirect(ctx, pathExternalIdentityLinkedAccounts)
}
