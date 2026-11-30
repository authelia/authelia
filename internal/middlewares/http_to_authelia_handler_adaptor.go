// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
)

// AutheliaHandlerFunc is used with the NewHTTPToAutheliaHandlerAdaptor to encapsulate a func.
type AutheliaHandlerFunc func(ctx *AutheliaCtx, rw http.ResponseWriter, r *http.Request)

// NewHTTPToAutheliaHandlerAdaptor creates a new adaptor given the AutheliaHandlerFunc. The request body is read and
// cached before the handler is called so the handler can read it and errors reading it are observed by the Bridge.
func NewHTTPToAutheliaHandlerAdaptor(handler AutheliaHandlerFunc) RequestHandler {
	return func(ctx *AutheliaCtx) {
		if _, err := ctx.PostBody(); err != nil {
			ctx.Logger.WithError(err).Error("Error occurred reading the request body")

			ctx.ReplyBadRequest()

			return
		}

		handler(ctx, ctx.Response, ctx.Request.WithContext(ctx))
	}
}
