// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/valyala/fasthttp"

	"authelia.com/client/oauth2"
	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/session"
)

// ExternalIdentityInitiateLoginGET is the OpenID Connect Core 1.0 Section 4 endpoint a third party, such as the external
// provider itself, sends the browser of a user to so that Authelia starts a login with the provider.
//
// Anyone can send a user here. Nothing in the request is trusted: the issuer only has to be the one of the provider, the
// target is only used when it's one Authelia protects, and the session of a user who is signed in is never changed.
//
// The session cookie always has a SameSite value of Strict, so the browser doesn't send it with a request from another
// site whatever the method is. A login started without it would replace the session of a user who is signed in, so every
// request is first relayed from the origin of the portal.
func ExternalIdentityInitiateLoginGET(ctx *middlewares.AutheliaCtx) {
	provider, ok := externalIdentityInitiateLoginProvider(ctx)
	if !ok {
		return
	}

	parameters, err := url.ParseQuery(string(ctx.URI().QueryString()))
	if err != nil {
		handleExternalIdentityInitiateLoginInvalid(ctx, provider, errors.New("the query can't be parsed"))

		return
	}

	externalIdentityInitiateLoginRelay(ctx, provider, parameters)
}

// ExternalIdentityInitiateLoginPOST is ExternalIdentityInitiateLoginGET for a third party which sends a form, and is what
// receives the requests which are relayed.
func ExternalIdentityInitiateLoginPOST(ctx *middlewares.AutheliaCtx) {
	provider, ok := externalIdentityInitiateLoginProvider(ctx)
	if !ok {
		return
	}

	contentType, _, _ := bytes.Cut(ctx.Request.Header.ContentType(), []byte(";"))

	if !bytes.EqualFold(bytes.TrimSpace(contentType), []byte("application/x-www-form-urlencoded")) {
		handleExternalIdentityInitiateLoginInvalid(ctx, provider, errors.New("the content type of the request isn't 'application/x-www-form-urlencoded'"))

		return
	}

	parameters, err := url.ParseQuery(string(ctx.PostBody()))
	if err != nil {
		handleExternalIdentityInitiateLoginInvalid(ctx, provider, errors.New("the form can't be parsed"))

		return
	}

	switch {
	case !parameters.Has(formArgExternalIdentityRelay):
		externalIdentityInitiateLoginRelay(ctx, provider, parameters)
	case !ctx.IsSameOriginRequest():
		handleExternalIdentityInitiateLoginInvalid(ctx, provider, errors.New("the relayed request is from another origin"))
	default:
		handleExternalIdentityInitiateLogin(ctx, provider, parameters)
	}
}

func externalIdentityInitiateLoginProvider(ctx *middlewares.AutheliaCtx) (provider identity.Provider, ok bool) {
	id, _ := ctx.UserValue("id").(string)

	if provider, ok = ctx.Providers.ExternalIdentity.GetByInitiateLoginID(id); !ok {
		ctx.GetLogger().Errorf("%s: no provider which permits it has the identifier in the request", logFmtErrExternalIdentityInitiateLogin)

		ctx.ReplyStatusCode(fasthttp.StatusNotFound)

		return nil, false
	}

	// A redirect can't carry the headers which forbid framing. Browsers which don't send the header are permitted.
	if destination := string(ctx.Request.Header.Peek("Sec-Fetch-Dest")); destination != "" && destination != "document" {
		ctx.GetLogger().WithField("provider", provider.ID()).Errorf("%s: the browser would not show the login as a page of its own", logFmtErrExternalIdentityInitiateLogin)

		ctx.ReplyForbidden()

		return nil, false
	}

	return provider, true
}

func handleExternalIdentityInitiateLoginInvalid(ctx *middlewares.AutheliaCtx, provider identity.Provider, err error) {
	ctx.GetLogger().WithError(err).WithField("provider", provider.ID()).Error(logFmtErrExternalIdentityInitiateLogin)

	ctx.ReplyBadRequest()
}

func externalIdentityInitiateLoginParameters(provider identity.Provider, parameters url.Values) (initiation oauth2.LoginInitiation, err error) {
	if initiation, err = oauth2.LoginInitiationFromValues(parameters); err != nil {
		return initiation, err
	}

	switch {
	case initiation.Issuer != provider.Issuer():
		return initiation, errors.New("the issuer in the request is not the issuer of the provider")
	case len(initiation.LoginHint) > 1024:
		return initiation, errors.New("the login hint is too long")
	case len(initiation.TargetLinkURI) > 4096:
		return initiation, errors.New("the target link uri is too long")
	}

	return initiation, nil
}

func externalIdentityInitiateLoginRelay(ctx *middlewares.AutheliaCtx, provider identity.Provider, parameters url.Values) {
	initiation, err := externalIdentityInitiateLoginParameters(provider, parameters)
	if err != nil {
		handleExternalIdentityInitiateLoginInvalid(ctx, provider, err)

		return
	}

	origin, err := ctx.GetOrigin()
	if err != nil {
		handleExternalIdentityInitiateLoginInvalid(ctx, provider, fmt.Errorf("error determining the origin: %w", err))

		return
	}

	id, _ := ctx.UserValue("id").(string)

	action := fmt.Sprintf("%s://%s%s"+pathFmtExternalIdentityInitiateLogin, origin.Scheme, origin.Host, strings.TrimSuffix(ctx.BasePath(), "/"), url.PathEscape(id))

	relayed := url.Values{formArgExternalIdentityRelay: {"true"}, queryArgISS: {initiation.Issuer}}

	if initiation.LoginHint != "" {
		relayed.Set("login_hint", initiation.LoginHint)
	}

	if initiation.TargetLinkURI != "" {
		relayed.Set("target_link_uri", initiation.TargetLinkURI)
	}

	ctx.SetUserValue(middlewares.UserValueKeyOpenIDConnectResponseModeFormPost, true)
	ctx.SetContentType("text/html; charset=utf-8")
	ctx.SetStatusCode(fasthttp.StatusOK)

	oauthelia2.DefaultFormPostResponseWriter(ctx, ctx.Providers.Templates.GetOpenIDConnectAuthorizeResponseFormPostTemplate(), action, relayed)
}

func handleExternalIdentityInitiateLogin(ctx *middlewares.AutheliaCtx, provider identity.Provider, parameters url.Values) {
	initiation, err := externalIdentityInitiateLoginParameters(provider, parameters)
	if err != nil {
		handleExternalIdentityInitiateLoginInvalid(ctx, provider, err)

		return
	}

	log := ctx.GetLogger().WithField("provider", provider.ID())

	var target string

	if initiation.TargetLinkURI != "" {
		if uri, err := url.ParseRequestURI(initiation.TargetLinkURI); err == nil && ctx.IsSafeRedirectionTargetURI(uri) {
			target = uri.String()
		} else {
			log.Warn("The target of a login which was initiated by a third party is not a secure URL of a configured session cookie domain and has been ignored")
		}
	}

	userSession, err := ctx.GetSession()
	if err != nil {
		log.WithError(err).Errorf("%s: %s", logFmtErrExternalIdentityInitiateLogin, errStrUserSessionData)

		externalIdentityRedirect(ctx, pathExternalIdentityError)

		return
	}

	// A user who is signed in didn't necessarily ask for this. Another login could only propose to link an account, so the
	// session is left as it is.
	if !userSession.IsAnonymous() {
		log.WithField("username", userSession.Username).Debug("A login which was initiated by a third party was not started as the user is already signed in")

		if target == "" {
			target = ctx.TemplateRootURL().String()
		}

		ctx.SpecialRedirect(target, fasthttp.StatusSeeOther)

		return
	}

	flow := &session.ExternalIdentityFlow{TargetURL: target}

	if target != "" {
		flow.RequestMethod = fasthttp.MethodGet
	}

	uri, ok := startExternalIdentityFlow(ctx, provider, flow, identity.AuthorizationRequestOptions{LoginHint: initiation.LoginHint, Interactive: true})
	if !ok {
		externalIdentityRedirect(ctx, pathExternalIdentityError)

		return
	}

	ctx.SpecialRedirect(uri, fasthttp.StatusSeeOther)
}
