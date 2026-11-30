// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/headers"
)

func TestHeaders(t *testing.T) {
	testCases := []struct {
		name       string
		middleware Middleware
		setup      func(w http.ResponseWriter, r *http.Request)
		expect     func(t *testing.T, ctx *testRequestCtx)
	}{
		{
			"ShouldHandleSecurityHeaders",
			SecurityHeaders,
			nil,
			func(t *testing.T, ctx *testRequestCtx) {
				assert.Equal(t, "nosniff", ctx.Response.Header().Get(headers.XContentTypeOptions))
				assert.Equal(t, "strict-origin-when-cross-origin", ctx.Response.Header().Get(headers.ReferrerPolicy))
				assert.Equal(t, "accelerometer=(), autoplay=(), camera=(), display-capture=(), geolocation=(), gyroscope=(), keyboard-map=(), magnetometer=(), microphone=(), midi=(), payment=(), picture-in-picture=(), screen-wake-lock=(), sync-xhr=(), xr-spatial-tracking=(), interest-cohort=()", ctx.Response.Header().Get("Permissions-Policy"))
				assert.Equal(t, "DENY", ctx.Response.Header().Get(headers.XFrameOptions))
				assert.Equal(t, "off", ctx.Response.Header().Get("X-DNS-Prefetch-Control"))

				assert.Equal(t, "same-origin", ctx.Response.Header().Get("Cross-Origin-Opener-Policy"))
				assert.Equal(t, "require-corp", ctx.Response.Header().Get("Cross-Origin-Embedder-Policy"))
				assert.Equal(t, "same-site", ctx.Response.Header().Get("Cross-Origin-Resource-Policy"))
			},
		},
		{
			"ShouldHandleSecurityHeadersRelaxed",
			SecurityHeadersRelaxed,
			nil,
			func(t *testing.T, ctx *testRequestCtx) {
				assert.Equal(t, "nosniff", ctx.Response.Header().Get(headers.XContentTypeOptions))
				assert.Equal(t, "strict-origin-when-cross-origin", ctx.Response.Header().Get(headers.ReferrerPolicy))
				assert.Equal(t, "accelerometer=(), autoplay=(), camera=(), display-capture=(), geolocation=(), gyroscope=(), keyboard-map=(), magnetometer=(), microphone=(), midi=(), payment=(), picture-in-picture=(), screen-wake-lock=(), sync-xhr=(), xr-spatial-tracking=(), interest-cohort=()", ctx.Response.Header().Get("Permissions-Policy"))
				assert.Equal(t, "DENY", ctx.Response.Header().Get(headers.XFrameOptions))
				assert.Equal(t, "off", ctx.Response.Header().Get("X-DNS-Prefetch-Control"))

				assert.Equal(t, "same-origin", ctx.Response.Header().Get("Cross-Origin-Opener-Policy"))
				assert.Equal(t, "unsafe-none", ctx.Response.Header().Get("Cross-Origin-Embedder-Policy"))
				assert.Equal(t, "cross-origin", ctx.Response.Header().Get("Cross-Origin-Resource-Policy"))
			},
		},
		{
			"ShouldHandleSecurityHeadersBase",
			SecurityHeadersBase,
			nil,
			func(t *testing.T, ctx *testRequestCtx) {
				assert.Equal(t, "nosniff", ctx.Response.Header().Get(headers.XContentTypeOptions))
				assert.Equal(t, "strict-origin-when-cross-origin", ctx.Response.Header().Get(headers.ReferrerPolicy))
				assert.Equal(t, "accelerometer=(), autoplay=(), camera=(), display-capture=(), geolocation=(), gyroscope=(), keyboard-map=(), magnetometer=(), microphone=(), midi=(), payment=(), picture-in-picture=(), screen-wake-lock=(), sync-xhr=(), xr-spatial-tracking=(), interest-cohort=()", ctx.Response.Header().Get("Permissions-Policy"))
				assert.Equal(t, "DENY", ctx.Response.Header().Get(headers.XFrameOptions))
				assert.Equal(t, "off", ctx.Response.Header().Get("X-DNS-Prefetch-Control"))
			},
		},
		{
			"ShouldHandleSecurityHeadersCSPNone",
			SecurityHeadersCSPNone,
			nil,
			func(t *testing.T, ctx *testRequestCtx) {
				assert.Equal(t, "default-src 'none'", ctx.Response.Header().Get(headers.ContentSecurityPolicy))
			},
		},
		{
			"ShouldHandleSecurityHeadersCSPNoneOpenIDConnect",
			SecurityHeadersCSPNoneOpenIDConnect,
			nil,
			func(t *testing.T, ctx *testRequestCtx) {
				assert.Equal(t, "default-src 'none'", ctx.Response.Header().Get(headers.ContentSecurityPolicy))
			},
		},
		{
			"ShouldHandleSecurityHeadersCSPNoneOpenIDConnectFormPost",
			SecurityHeadersCSPNoneOpenIDConnect,
			func(w http.ResponseWriter, r *http.Request) {
				SetUserValue(r, UserValueKeyOpenIDConnectResponseModeFormPost, true)
			},
			func(t *testing.T, ctx *testRequestCtx) {
				assert.Equal(t, "default-src 'none'; script-src 'sha256-skflBqA90WuHvoczvimLdj49ExKdizFjX2Itd6xKZdU='", ctx.Response.Header().Get(headers.ContentSecurityPolicy))
			},
		},
		{
			"ShouldHandleSecurityHeadersCSPSelf",
			SecurityHeadersCSPSelf,
			nil,
			func(t *testing.T, ctx *testRequestCtx) {
				assert.Equal(t, "default-src 'self'", ctx.Response.Header().Get(headers.ContentSecurityPolicy))
			},
		},
		{
			"ShouldHandleSecurityHeadersNoStore",
			SecurityHeadersNoStore,
			nil,
			func(t *testing.T, ctx *testRequestCtx) {
				assert.Equal(t, "no-cache", ctx.Response.Header().Get(headers.Pragma))
				assert.Equal(t, "no-store", ctx.Response.Header().Get(headers.CacheControl))
			},
		},
		{
			"ShouldHandleSecurityHeadersNoStoreAfter",
			SecurityHeadersNoStoreAfter,
			nil,
			func(t *testing.T, ctx *testRequestCtx) {
				assert.Equal(t, "no-cache", ctx.Response.Header().Get(headers.Pragma))
				assert.Equal(t, "no-store", ctx.Response.Header().Get(headers.CacheControl))
			},
		},
		{
			"ShouldHandleSecurityHeadersNoStoreAfterResponseReset",
			SecurityHeadersNoStoreAfter,
			func(w http.ResponseWriter, r *http.Request) {
				resp, ok := ResponseFromWriter(w)
				require.True(t, ok)

				resp.Header().Set(headers.CacheControl, headerValueNoCache)
				resp.Reset()
				resp.SetStatusCode(http.StatusUnauthorized)
			},
			func(t *testing.T, ctx *testRequestCtx) {
				assert.Equal(t, http.StatusUnauthorized, ctx.Response.StatusCode())
				assert.Equal(t, "no-cache", ctx.Response.Header().Get(headers.Pragma))
				assert.Equal(t, "no-store", ctx.Response.Header().Get(headers.CacheControl))
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.setup != nil {
					tc.setup(w, r)
				}
			})

			handler := tc.middleware(next)

			ctx := newTestRequestCtx()

			ctx.serve(handler)

			tc.expect(t, ctx)
		})
	}
}
