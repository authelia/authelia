// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"slices"
	"strings"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
)

// ExternalIdentityFrontChannelLogoutGET is the OpenID Connect Front-Channel Logout 1.0 endpoint of the external identity
// providers, which a provider has the browser of the user load in an iframe when they sign out there.
//
// The browser usually doesn't send the session cookie with this request as it's from an iframe on another site, so the
// 'iss' and 'sid' parameters are what identify the session. They're optional in the specification, but without them
// nothing in the request says which session it's about, and any site could end the session of a user. The identifier of the
// session is only known to the provider, Authelia, and the user. Unlike a Back-Channel Logout nothing about the request is
// stored, as nothing authenticates it.
func ExternalIdentityFrontChannelLogoutGET(ctx *middlewares.AutheliaCtx) {
	// This is a request which changes state with a safe method, so any use of it other than the one in the specification is
	// refused. Browsers which don't send the header are permitted.
	if destination := string(ctx.Request.Header.Peek("Sec-Fetch-Dest")); destination != "" && destination != "iframe" {
		ctx.GetLogger().Errorf("%s: the request is not from an iframe", logFmtErrExternalIdentityFrontChannelLogout)

		ctx.ReplyForbidden()

		return
	}

	provider, sid, err := externalIdentityFrontChannelLogoutParameters(ctx)
	if err != nil {
		ctx.GetLogger().WithError(err).Error(logFmtErrExternalIdentityFrontChannelLogout)

		ctx.ReplyBadRequest()

		return
	}

	uris, err := handleExternalIdentityFrontChannelLogout(ctx, provider, sid)

	// The clients of the sessions which did end are still notified, as they're not known to a later request.
	ctx.SetContentType("text/html; charset=utf-8")
	ctx.Response.Header.Set(fasthttp.HeaderContentSecurityPolicy, externalIdentityFrontChannelLogoutPolicy(uris))
	ctx.SetBodyString(externalIdentityFrontChannelLogoutPage(uris))

	if err != nil {
		ctx.GetLogger().WithError(err).WithField("provider", provider.ID()).Error(logFmtErrExternalIdentityFrontChannelLogout)

		ctx.SetStatusCode(fasthttp.StatusServiceUnavailable)

		return
	}

	ctx.SetStatusCode(fasthttp.StatusOK)
}

func externalIdentityFrontChannelLogoutParameters(ctx *middlewares.AutheliaCtx) (provider identity.Provider, sid string, err error) {
	parameters, err := url.ParseQuery(string(ctx.URI().QueryString()))
	if err != nil {
		return nil, "", errors.New("the query can't be parsed")
	}

	for _, name := range []string{queryArgISS, "sid"} {
		if values := parameters[name]; len(values) != 1 || values[0] == "" || len(values[0]) > 2048 {
			return nil, "", fmt.Errorf("the '%s' parameter must be present once and have a value of at most 2048 characters", name)
		}
	}

	provider, ok := ctx.Providers.ExternalIdentity.GetByIssuer(parameters.Get(queryArgISS))
	if !ok {
		return nil, "", errors.New("the issuer in the request is not the issuer of a provider")
	}

	return provider, parameters.Get("sid"), nil
}

func handleExternalIdentityFrontChannelLogout(ctx *middlewares.AutheliaCtx, provider identity.Provider, sid string) (uris []string, err error) {
	sessions, err := ctx.Providers.StorageProvider.LoadExternalIdentitySessionsByLogout(ctx, model.NewExternalIdentityLogout(provider.Protocol(), provider.Issuer(), "", sid, ctx.GetClock().Now(), 0))
	if err != nil {
		return nil, err
	}

	var (
		errs  []error
		ended []model.OAuth2SessionEnded
		count int
	)

	for _, s := range sessions {
		clients, err := endExternalIdentitySession(ctx, s, logoutTriggerExternalIdentity)

		ended = append(ended, clients...)

		if err != nil {
			errs = append(errs, err)

			continue
		}

		count++
	}

	if count != 0 {
		ctx.GetLogger().WithFields(map[string]any{"provider": provider.ID(), "sessions": count}).Info("The external identity provider reported a logout and the sessions it's about have been ended")
	}

	return oidcFrontChannelLogoutURIs(ctx, ended), errors.Join(errs...)
}

func externalIdentityFrontChannelLogoutPage(uris []string) string {
	var page strings.Builder

	page.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>Logout</title></head><body>`)

	for _, uri := range uris {
		page.WriteString(`<iframe src="` + html.EscapeString(uri) + `"></iframe>`)
	}

	page.WriteString(`</body></html>`)

	return page.String()
}

func externalIdentityFrontChannelLogoutPolicy(uris []string) string {
	origins := make([]string, 0, len(uris))

	for _, uri := range uris {
		if parsed, err := url.Parse(uri); err == nil && parsed.Host != "" {
			origins = append(origins, parsed.Scheme+"://"+parsed.Host)
		}
	}

	if len(origins) == 0 {
		return middlewares.CSPNoneFramed
	}

	slices.Sort(origins)

	return middlewares.CSPNoneFramed + "; frame-src " + strings.Join(slices.Compact(origins), " ")
}
