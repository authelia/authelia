// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/utils"
)

func handleAuthzGetObjectAuthRequest(ctx AuthzContext, parser *utils.URIParser) (object authorization.Object, err error) {
	var (
		method          string
		originalURL     string
		requestedObject *authorization.Object
	)

	if method = ctx.XOriginalMethod(); len(method) == 0 {
		return object, fmt.Errorf("header 'X-Original-Method' is empty")
	}

	if originalURL = ctx.XOriginalURL(); len(originalURL) == 0 {
		return object, fmt.Errorf("header 'X-Original-URL' is empty")
	}

	if requestedObject, err = authorization.NewObjectMethodURL(parser, []byte(method), []byte(originalURL)); err != nil {
		return object, err
	}

	return *requestedObject, nil
}

func handleAuthzUnauthorizedAuthRequest(ctx AuthzContext, authn *Authn, redirectionURL *url.URL) {
	doAuthzRedirect(ctx, authn, redirectionURL, http.StatusUnauthorized)
}

func handleAuthzForbiddenAuthRequest(ctx AuthzContext, authn *Authn, redirectionURL *url.URL) {
	if redirectionURL == nil || authn.Type != AuthnTypeCookie {
		ctx.ReplyForbidden()

		return
	}

	doAuthzForbiddenRedirect(ctx, authn, redirectionURL, http.StatusForbidden)
}
