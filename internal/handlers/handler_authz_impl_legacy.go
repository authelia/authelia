// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"net/http"
	"net/url"

	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/utils"
)

func handleAuthzGetObjectLegacy(ctx AuthzContext, parser *utils.URIParser) (object authorization.Object, err error) {
	var (
		method          string
		requestedObject *authorization.Object
	)

	if method = ctx.XForwardedMethod(); len(method) == 0 {
		method = ctx.Method()
	}

	if requestedObject, err = authorization.NewObjectMethodURLOrSchemeHostPath(parser, []byte(method), []byte(ctx.XOriginalURL()), []byte(ctx.XForwardedProto()), []byte(ctx.GetXForwardedHost()), []byte(ctx.GetXForwardedURI())); err != nil {
		return object, err
	}

	return *requestedObject, nil
}

func handleAuthzUnauthorizedLegacy(ctx AuthzContext, authn *Authn, redirectionURL *url.URL) {
	if authn.Type == AuthnTypeAuthorization {
		handleAuthzUnauthorizedAuthorizationBasic(ctx, authn)

		return
	}

	if redirectionURL == nil {
		ctx.GetLogger().Infof("Access to %s (method %s) is not authorized to user %s, responding with status code %d", authn.Object.String(), authn.Method, authn.Username, http.StatusUnauthorized)
		ctx.ReplyUnauthorized()

		return
	}

	doAuthzRedirect(ctx, authn, redirectionURL, getAuthzRedirectStatusCode(ctx, authn.Object.Method))
}
