// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"fmt"
	"net/http"

	"github.com/valyala/fasthttp"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/session"
)

// OpenIDConnectCheckSessionGET serves the OpenID Connect Session Management 1.0 OP iframe, which a relying party loads
// in order to detect that the login state of the End-User changed. It's the only page which may be framed by any site.
//
// https://openid.net/specs/openid-connect-session-1_0.html#OPiframe
func OpenIDConnectCheckSessionGET(ctx *middlewares.AutheliaCtx, rw http.ResponseWriter, _ *http.Request) {
	provider, err := ctx.GetSessionProvider()
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Check Session IFrame Request could not be processed: error occurred obtaining the session provider")

		rw.WriteHeader(http.StatusNotFound)

		return
	}

	nonce := ctx.Providers.Random.StringCustom(32, random.CharSetAlphaNumeric)

	ctx.Response.Header.Del(fasthttp.HeaderXFrameOptions)

	rw.Header().Set(fasthttp.HeaderContentSecurityPolicy, fmt.Sprintf(fmtCSPCheckSessionIFrame, nonce))
	rw.Header().Set(fasthttp.HeaderCrossOriginResourcePolicy, valueCrossOriginResourcePolicy)
	rw.Header().Set(headerCrossOriginEmbedderPolicy, valueCrossOriginEmbedderPolicy)

	ctx.Providers.OpenIDConnect.WriteCheckSessionIFrame(ctx, rw, oauthelia2.CheckSessionIFrameData{
		UserAgentStateCookieName: session.UserAgentStateCookieName(provider.GetConfig().Name),
		OriginValidationURL:      ctx.BasePath() + oidc.EndpointPathCheckSessionOrigin,
		ScriptNonce:              nonce,
	})
}

// OpenIDConnectCheckSessionOriginGET reports to the OpenID Connect Session Management 1.0 OP iframe whether an origin is
// an origin of the client. An unknown client is deliberately indistinguishable from an origin which isn't registered.
//
// https://openid.net/specs/openid-connect-session-1_0.html#OPiframe
func OpenIDConnectCheckSessionOriginGET(ctx *middlewares.AutheliaCtx, rw http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	clientID, origin := query.Get(oidc.FormParameterClientID), query.Get(queryArgOrigin)

	if clientID == "" || origin == "" {
		rw.WriteHeader(http.StatusBadRequest)

		return
	}

	if err := ctx.Providers.OpenIDConnect.ValidateCheckSessionOrigin(ctx, clientID, origin); err != nil {
		ctx.GetLogger().Debugf("Check Session Origin Request for client with id '%s' and origin '%s' was rejected: %s", clientID, origin, oauthelia2.ErrorToDebugRFC6749Error(err))

		rw.WriteHeader(http.StatusForbidden)

		return
	}

	rw.WriteHeader(http.StatusNoContent)
}
