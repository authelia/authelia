// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/authelia/authelia/v4/internal/headers"
)

func TestCrossSiteRequestForgery(t *testing.T) {
	testCases := []struct {
		name     string
		method   string
		headers  map[string]string
		expected int
	}{
		{
			"ShouldAllowSafeMethodCrossSite",
			http.MethodGet,
			map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example.org"},
			http.StatusOK,
		},
		{
			"ShouldAllowHeadMethodCrossSite",
			http.MethodHead,
			map[string]string{"Sec-Fetch-Site": "cross-site"},
			http.StatusOK,
		},
		{
			"ShouldAllowOptionsMethodCrossSite",
			http.MethodOptions,
			map[string]string{"Sec-Fetch-Site": "cross-site"},
			http.StatusOK,
		},
		{
			"ShouldAllowUnsafeMethodSameOrigin",
			http.MethodPost,
			map[string]string{"Sec-Fetch-Site": "same-origin"},
			http.StatusOK,
		},
		{
			"ShouldAllowUnsafeMethodUserInitiated",
			http.MethodPost,
			map[string]string{"Sec-Fetch-Site": "none"},
			http.StatusOK,
		},
		{
			"ShouldRejectUnsafeMethodSameSite",
			http.MethodPost,
			map[string]string{"Sec-Fetch-Site": "same-site"},
			http.StatusForbidden,
		},
		{
			"ShouldRejectUnsafeMethodCrossSite",
			http.MethodPost,
			map[string]string{"Sec-Fetch-Site": "cross-site"},
			http.StatusForbidden,
		},
		{
			"ShouldRejectPutMethodCrossSite",
			http.MethodPut,
			map[string]string{"Sec-Fetch-Site": "cross-site"},
			http.StatusForbidden,
		},
		{
			"ShouldRejectDeleteMethodCrossSite",
			http.MethodDelete,
			map[string]string{"Sec-Fetch-Site": "cross-site"},
			http.StatusForbidden,
		},
		{
			"ShouldRejectPatchMethodSameSite",
			http.MethodPatch,
			map[string]string{"Sec-Fetch-Site": "same-site"},
			http.StatusForbidden,
		},
		{
			"ShouldPreferSecFetchSiteOverMatchingOrigin",
			http.MethodPost,
			map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "http://auth.example.com"},
			http.StatusForbidden,
		},
		{
			"ShouldAllowUnsafeMethodWithoutBrowserHeaders",
			http.MethodPost,
			nil,
			http.StatusOK,
		},
		{
			"ShouldAllowUnsafeMethodMatchingOrigin",
			http.MethodPost,
			map[string]string{"Origin": "http://auth.example.com"},
			http.StatusOK,
		},
		{
			"ShouldAllowUnsafeMethodMatchingOriginCaseInsensitive",
			http.MethodPost,
			map[string]string{"Origin": "HTTP://Auth.Example.com"},
			http.StatusOK,
		},
		{
			"ShouldAllowUnsafeMethodMatchingForwardedOrigin",
			http.MethodPost,
			map[string]string{"Origin": "https://login.example.com", "X-Forwarded-Proto": "https", "X-Forwarded-Host": "login.example.com"},
			http.StatusOK,
		},
		{
			"ShouldRejectUnsafeMethodMultipleForwardedOrigins",
			http.MethodPost,
			map[string]string{"Origin": "https://login.example.com", "X-Forwarded-Proto": "https, http", "X-Forwarded-Host": "login.example.com ,auth.internal"},
			http.StatusForbidden,
		},
		{
			"ShouldAllowUnsafeMethodMatchingForwardedOriginWithDefaultPort",
			http.MethodPost,
			map[string]string{"Origin": "https://login.example.com", "X-Forwarded-Proto": "https", "X-Forwarded-Host": "login.example.com:443"},
			http.StatusOK,
		},
		{
			"ShouldAllowUnsafeMethodMatchingOriginWithDefaultPort",
			http.MethodPost,
			map[string]string{"Origin": "http://auth.example.com:80"},
			http.StatusOK,
		},
		{
			"ShouldAllowUnsafeMethodMatchingForwardedOriginWithNonDefaultPort",
			http.MethodPost,
			map[string]string{"Origin": "https://login.example.com:8443", "X-Forwarded-Proto": "https", "X-Forwarded-Host": "login.example.com:8443"},
			http.StatusOK,
		},
		{
			"ShouldAllowUnsafeMethodMatchingIPv6OriginWithDefaultPort",
			http.MethodPost,
			map[string]string{"Origin": "https://[::1]", "X-Forwarded-Proto": "https", "X-Forwarded-Host": "[::1]:443"},
			http.StatusOK,
		},
		{
			"ShouldRejectUnsafeMethodOriginDefaultPortOfOtherScheme",
			http.MethodPost,
			map[string]string{"Origin": "https://login.example.com", "X-Forwarded-Proto": "https", "X-Forwarded-Host": "login.example.com:80"},
			http.StatusForbidden,
		},
		{
			"ShouldRejectUnsafeMethodOriginWithPath",
			http.MethodPost,
			map[string]string{"Origin": "http://auth.example.com/path"},
			http.StatusForbidden,
		},
		{
			"ShouldRejectUnsafeMethodOriginMatchingLaterForwardedOrigin",
			http.MethodPost,
			map[string]string{"Origin": "http://auth.internal", "X-Forwarded-Proto": "https, http", "X-Forwarded-Host": "login.example.com, auth.internal"},
			http.StatusForbidden,
		},
		{
			"ShouldRejectUnsafeMethodOriginSiblingSubdomain",
			http.MethodPost,
			map[string]string{"Origin": "http://app.example.com"},
			http.StatusForbidden,
		},
		{
			"ShouldRejectUnsafeMethodOriginSchemeMismatch",
			http.MethodPost,
			map[string]string{"Origin": "http://login.example.com", "X-Forwarded-Proto": "https", "X-Forwarded-Host": "login.example.com"},
			http.StatusForbidden,
		},
		{
			"ShouldRejectUnsafeMethodOriginPortMismatch",
			http.MethodPost,
			map[string]string{"Origin": "http://auth.example.com:8080"},
			http.StatusForbidden,
		},
		{
			"ShouldRejectUnsafeMethodNullOrigin",
			http.MethodPost,
			map[string]string{"Origin": "null"},
			http.StatusForbidden,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newTestRequestCtx()

			ctx.Request.Method = tc.method
			ctx.Request.Host = "auth.example.com"
			ctx.Request.URL.Path = "/api/firstfactor"
			ctx.Request.RequestURI = "/api/firstfactor"

			for key, value := range tc.headers {
				ctx.Request.Header.Set(key, value)
			}

			called := false

			ctx.serve(CrossSiteRequestForgery(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true

				w.WriteHeader(http.StatusOK)
			})))

			assert.Equal(t, tc.expected, ctx.Response.StatusCode())
			assert.Equal(t, tc.expected == http.StatusOK, called)

			if tc.expected == http.StatusForbidden {
				assert.Equal(t, "403 Forbidden", string(ctx.Response.Body()))
				assert.Equal(t, "text/plain; charset=utf-8", ctx.Response.Header().Get(headers.ContentType))
			}
		})
	}
}
