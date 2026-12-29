// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/utils"
)

// OAuth2JSONWebKeySetGET returns the JSON Web Key Set. Used in OAuth 2.0 and OpenID Connect 1.0.
func OAuth2JSONWebKeySetGET(ctx *middlewares.AutheliaCtx) {
	var err error
	if _, err = ctx.IssuerURL(); err != nil {
		rfc := oidc.ErrEffectiveIssuer.WithWrap(err)

		ctx.GetLogger().WithError(err).Errorf("JSON Web Key Set Request could not be processed: %s", oauthelia2.ErrorToDebugRFC6749Error(rfc))

		ctx.ReplyStatusCode(rfc.StatusCode())

		return
	}

	ctx.SetContentTypeApplicationJSON()

	if err = utils.WriteJSON(ctx, ctx.Providers.OpenIDConnect.Issuer.GetPublicJSONWebKeys(ctx)); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred encoding JSON web key set")
	}
}
