// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"

	"github.com/authelia/authelia/v4/internal/headers"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
)

func handleOAuth2AuthorizationBounce(ctx *middlewares.AutheliaCtx) (handled bool) {
	path := ctx.BasePath() + oidc.EndpointPathAuthorization

	if _, err := ctx.Request.Cookie(cookieNameOAuth2AuthorizationBounce); err == nil && isOAuth2AuthorizationBounceFollowUp(ctx.Request) {
		http.SetCookie(ctx.Response, newOAuth2AuthorizationBounceCookie(path, -1))

		return false
	}

	if ctx.Request.Method != http.MethodGet {
		return false
	}

	if !isOAuth2AuthorizationBounceRequired(ctx) {
		return false
	}

	query, err := url.ParseQuery(ctx.Request.URL.RawQuery)
	if err != nil {
		return false
	}

	data := oauth2AuthorizationBounceData{
		Target: (&url.URL{Path: path, RawQuery: query.Encode()}).String(),
	}

	page := &bytes.Buffer{}

	if err = tmplOAuth2AuthorizationBounce.Execute(page, data); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred rendering the authorization request bounce page")

		return false
	}

	http.SetCookie(ctx.Response, newOAuth2AuthorizationBounceCookie(path, cookieMaxAgeOAuth2AuthorizationBounce))

	ctx.Response.Header().Set(headers.ContentType, valueContentTypeTextHTML)
	ctx.Response.Header().Set(headers.CacheControl, middlewares.HeaderCacheControlNotStore)
	ctx.Response.Header().Set(headers.ReferrerPolicy, valueReferrerPolicyNoReferrer)

	ctx.Response.WriteHeader(http.StatusOK)

	if _, err = ctx.Response.Write(page.Bytes()); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred writing the authorization request bounce page")
	}

	return true
}

func isOAuth2AuthorizationBounceRequired(ctx *middlewares.AutheliaCtx) bool {
	switch site := ctx.Request.Header.Get(headerSecFetchSite); {
	case site == "":
		if ctx.Request.Referer() == "" {
			return false
		}
	case !strings.EqualFold(site, valueSecFetchSiteCrossSite),
		!strings.EqualFold(ctx.Request.Header.Get(headerSecFetchMode), valueSecFetchModeNavigate),
		!strings.EqualFold(ctx.Request.Header.Get(headerSecFetchDest), valueSecFetchDestDocument):
		return false
	}

	provider, err := ctx.GetSessionProvider()
	if err != nil {
		return false
	}

	_, err = ctx.Request.Cookie(session.SessionCookieName(provider.GetConfig().Name))

	return err != nil
}

func isOAuth2AuthorizationBounceFollowUp(r *http.Request) bool {
	return !strings.EqualFold(r.Header.Get(headerSecFetchSite), valueSecFetchSiteCrossSite)
}

func newOAuth2AuthorizationBounceCookie(path string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     cookieNameOAuth2AuthorizationBounce,
		Value:    cookieValueOAuth2AuthorizationBounce,
		Path:     path,
		MaxAge:   maxAge,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}
