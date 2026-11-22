// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/url"
	"strings"
)

// RequireSameOrigin forbids requests which are not safe methods and which either have a Sec-Fetch-Site header with a
// value other than same-origin, or have an Origin header which does not match the origin of the request.
func RequireSameOrigin(next RequestHandler) RequestHandler {
	return func(ctx *AutheliaCtx) {
		if ctx.IsGet() || ctx.IsHead() {
			next(ctx)

			return
		}

		if site := ctx.Request.Header.PeekBytes(headerSecFetchSite); len(site) != 0 && !strings.EqualFold(string(site), headerValueSecFetchSiteSameOrigin) {
			ctx.Logger.WithFields(map[string]any{"sec_fetch_site": string(site)}).Warn("A cross-site request was made to an endpoint which only allows same origin requests.")

			ctx.ReplyForbidden()

			return
		}

		if origin := ctx.Request.Header.PeekBytes(headerOrigin); len(origin) != 0 && !isSameOrigin(ctx, string(origin)) {
			ctx.Logger.WithFields(map[string]any{"origin": string(origin)}).Warn("A request with a mismatched origin was made to an endpoint which only allows same origin requests.")

			ctx.ReplyForbidden()

			return
		}

		next(ctx)
	}
}

func isSameOrigin(ctx *AutheliaCtx, value string) bool {
	expected, err := ctx.GetOrigin()
	if err != nil {
		return false
	}

	origin, err := url.Parse(value)
	if err != nil {
		return false
	}

	return strings.EqualFold(origin.Scheme, expected.Scheme) && strings.EqualFold(origin.Host, expected.Host)
}
