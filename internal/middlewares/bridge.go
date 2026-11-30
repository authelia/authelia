// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

// NewBridgeBuilder creates a new BridgeBuilder.
func NewBridgeBuilder(config schema.Configuration, providers Providers) *BridgeBuilder {
	return &BridgeBuilder{
		config:    config,
		providers: providers,
	}
}

// WithConfig sets the schema.Configuration used with this BridgeBuilder.
func (b *BridgeBuilder) WithConfig(config schema.Configuration) *BridgeBuilder {
	b.config = config

	return b
}

// WithProviders sets the Providers used with this BridgeBuilder.
func (b *BridgeBuilder) WithProviders(providers Providers) *BridgeBuilder {
	b.providers = providers

	return b
}

// WithPreMiddlewares sets the Middleware's used with this BridgeBuilder which are applied before the actual Bridge.
func (b *BridgeBuilder) WithPreMiddlewares(middlewares ...Middleware) *BridgeBuilder {
	for _, middleware := range middlewares {
		if middleware == nil {
			continue
		}

		b.preMiddlewares = append(b.preMiddlewares, middleware)
	}

	return b
}

// WithPostMiddlewares sets the AutheliaMiddleware's used with this BridgeBuilder which are applied after the actual
// Bridge.
func (b *BridgeBuilder) WithPostMiddlewares(middlewares ...AutheliaMiddleware) *BridgeBuilder {
	for _, middleware := range middlewares {
		if middleware == nil {
			continue
		}

		b.postMiddlewares = append(b.postMiddlewares, middleware)
	}

	return b
}

// Build and return the Bridge configured by this BridgeBuilder.
func (b *BridgeBuilder) Build() Bridge {
	return func(next RequestHandler) http.Handler {
		for i := len(b.postMiddlewares) - 1; i >= 0; i-- {
			next = b.postMiddlewares[i](next)
		}

		var bridge http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := NewAutheliaCtx(w, r, b.config, b.providers)

			next(ctx)

			if ctx.isBodyTooLarge() {
				ctx.replyRequestEntityTooLarge()
			}

			if !ctx.buffered {
				_ = ctx.Response.Flush(w, ctx.IsHead())
			}
		})

		for i := len(b.preMiddlewares) - 1; i >= 0; i-- {
			bridge = b.preMiddlewares[i](bridge)
		}

		return bridge
	}
}

func (ctx *AutheliaCtx) replyRequestEntityTooLarge() {
	ctx.Response.Reset()

	if !ctx.AcceptsMIME("application/json") {
		ctx.ReplyStatusCode(http.StatusRequestEntityTooLarge)

		return
	}

	if err := ctx.ReplyJSON(ErrorResponse{Status: "KO", Message: http.StatusText(http.StatusRequestEntityTooLarge)}, http.StatusRequestEntityTooLarge); err != nil {
		ctx.Logger.Error(err)
	}
}
