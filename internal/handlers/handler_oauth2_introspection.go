// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"net/url"

	"github.com/google/uuid"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/oidc"
)

// OAuth2IntrospectionPOST handles POST requests to the OAuth 2.0 Introspection endpoint.
//
// https://datatracker.ietf.org/doc/html/rfc7662
func OAuth2IntrospectionPOST(ctx *middlewares.AutheliaCtx) {
	var (
		issuer    *url.URL
		requestID uuid.UUID
		responder oauthelia2.IntrospectionResponder
		err       error
	)

	if requestID, err = uuid.NewRandom(); err != nil {
		ctx.Providers.OpenIDConnect.WriteIntrospectionError(ctx, ctx.Response, ctx.Request, oauthelia2.ErrServerError)

		return
	}

	ctx.GetLogger().Debugf("Introspection Request with id '%s' is being processed", requestID)

	if issuer, err = ctx.IssuerURL(); err != nil {
		rfc := oidc.ErrEffectiveIssuer.WithWrap(err)

		ctx.GetLogger().WithError(err).Errorf("Introspection Request with id '%s' could not be processed: %s", requestID, oauthelia2.ErrorToDebugRFC6749Error(rfc))

		ctx.Providers.OpenIDConnect.WriteIntrospectionError(ctx, ctx.Response, ctx.Request, rfc)

		return
	}

	if responder, err = ctx.Providers.OpenIDConnect.NewIntrospectionRequest(ctx, ctx.Request, oidc.NewSessionWithRequestedAt(ctx.GetClock().Now())); err != nil {
		ctx.GetLogger().WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).Errorf("Introspection Request with id '%s' failed with error", requestID)

		ctx.Providers.OpenIDConnect.WriteIntrospectionError(ctx, ctx.Response, ctx.Request, err)

		return
	}

	if requester := responder.GetAccessRequester(); requester != nil {
		if session, ok := requester.GetSession().(*oidc.Session); ok && !session.ValidIssuer(issuer) {
			ctx.GetLogger().Debugf("Introspection Request with id '%s' yielded an inactive token as the original request and the introspection request occurred at endpoints where the origin or effective issuer did not match", requestID)

			responder = handleOAuth2IntrospectionInactive(responder)
		}
	}

	if requester := responder.GetAccessRequester(); requester != nil {
		ctx.GetLogger().Tracef("Introspection Request with id '%s' yielded a %s (active: %t) requested at %s created with request id '%s' on client with id '%s'", requestID, responder.GetTokenUse(), responder.IsActive(), requester.GetRequestedAt().String(), requester.GetID(), requester.GetClient().GetID())
	} else {
		ctx.GetLogger().Tracef("Introspection Request with id '%s' yielded a %s (active: %t)", requestID, responder.GetTokenUse(), responder.IsActive())
	}

	if responder.IsActive() {
		ctx.SetUserValue(middlewares.UserValueRateLimitExempt, true)
	}

	ctx.Providers.OpenIDConnect.WriteIntrospectionResponse(ctx, ctx.Response, responder)
}

func handleOAuth2IntrospectionInactive(responder oauthelia2.IntrospectionResponder) (inactive *oauthelia2.IntrospectionResponse) {
	inactive = &oauthelia2.IntrospectionResponse{Active: false}

	if r, ok := responder.(oauthelia2.IntrospectionResponderClient); ok {
		inactive.Client = r.GetClient()
	}

	if r, ok := responder.(interface{ IsJWTRequested() bool }); ok {
		inactive.JWTRequested = r.IsJWTRequested()
	}

	return inactive
}
