// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/headers"
)

func TestNewCORSMiddleware(t *testing.T) {
	cors := NewCORSPolicyBuilder()

	assert.Equal(t, 100, cors.maxAge)
	assert.Equal(t, false, cors.credentials)

	assert.Nil(t, cors.methods)
	assert.Nil(t, cors.origins)
	assert.Nil(t, cors.headers)
	assert.Nil(t, cors.vary)
	assert.False(t, cors.varyOnly)
	assert.False(t, cors.varySet)
}

func TestCORSPolicyBuilder_WithEnabled(t *testing.T) {
	cors := NewCORSPolicyBuilder()

	assert.True(t, cors.enabled)

	cors.WithEnabled(false)
	assert.False(t, cors.enabled)
}

func TestCORSPolicyBuilder_WithVary(t *testing.T) {
	cors := NewCORSPolicyBuilder()

	assert.Nil(t, cors.vary)
	assert.False(t, cors.varyOnly)
	assert.False(t, cors.varySet)

	cors.WithVary()
	assert.Nil(t, cors.vary)
	assert.False(t, cors.varyOnly)
	assert.True(t, cors.varySet)

	cors.WithVary("Origin", "Example", "Test")

	assert.Equal(t, []string{"Origin", "Example", "Test"}, cors.vary)
	assert.False(t, cors.varyOnly)
	assert.True(t, cors.varySet)
}

func TestCORSPolicyBuilder_WithAllowedMethods(t *testing.T) {
	cors := NewCORSPolicyBuilder()

	assert.Nil(t, cors.methods)

	cors.WithAllowedMethods(http.MethodGet)

	assert.Equal(t, []string{http.MethodGet}, cors.methods)

	cors.WithAllowedMethods(http.MethodPost, http.MethodPatch)

	assert.Equal(t, []string{http.MethodPost, http.MethodPatch}, cors.methods)

	cors.WithAllowedMethods()

	assert.Nil(t, cors.methods)
}

func TestCORSPolicyBuilder_WithAllowedOrigins(t *testing.T) {
	cors := NewCORSPolicyBuilder()

	assert.Nil(t, cors.origins)

	cors.WithAllowedOrigins("https://google.com", "http://localhost")

	assert.Equal(t, []string{"https://google.com", "http://localhost"}, cors.origins)

	cors.WithAllowedOrigins()

	assert.Nil(t, cors.origins)
}

func TestCORSPolicyBuilder_WithAllowedHeaders(t *testing.T) {
	cors := NewCORSPolicyBuilder()

	assert.Nil(t, cors.headers)

	cors.WithAllowedHeaders("Example", "Another")

	assert.Equal(t, []string{"Example", "Another"}, cors.headers)

	cors.WithAllowedHeaders()

	assert.Nil(t, cors.headers)
}

func TestCORSPolicyBuilder_WithAllowCredentials(t *testing.T) {
	cors := NewCORSPolicyBuilder()

	assert.Equal(t, false, cors.credentials)

	cors.WithAllowCredentials(false)

	assert.Equal(t, false, cors.credentials)

	cors.WithAllowCredentials(true)

	assert.Equal(t, true, cors.credentials)
}

func TestCORSPolicyBuilder_WithVaryOnly(t *testing.T) {
	cors := NewCORSPolicyBuilder()

	assert.False(t, cors.varyOnly)

	cors.WithVaryOnly(false)

	assert.False(t, cors.varyOnly)

	cors.WithVaryOnly(true)

	cors.WithVaryOnly(true)
}

func TestCORSPolicyBuilder_WithMaxAge(t *testing.T) {
	cors := NewCORSPolicyBuilder()

	assert.Equal(t, 100, cors.maxAge)

	cors.WithMaxAge(20)

	assert.Equal(t, 20, cors.maxAge)

	cors.WithMaxAge(0)

	assert.Equal(t, 0, cors.maxAge)
}

func TestCORSPolicyBuilder_HandleOPTIONS(t *testing.T) {
	testCases := []struct {
		name                        string
		enabled                     bool
		methods                     []string
		headers                     []string
		origins                     []string
		vary                        []string
		varyOnly                    bool
		maxage                      int
		requestMethod               string
		requestHeaderOrigin         string
		requestHeaderACRM           string
		requestHeaderACRH           string
		expectedStatus              int
		expectedHeaderContentLength any
		expectedHeaderVary          any
		expectedHeaderACAO          any
		expectedHeaderACAM          any
		expectedHeaderACAH          any
		expectedHeaderACAC          any
		expectedHeaderACMA          any
	}{
		{
			name:                        "ShouldHandleWildcardPreflight",
			enabled:                     true,
			methods:                     []string{http.MethodGet, http.MethodOptions},
			headers:                     nil,
			origins:                     []string{"*"},
			vary:                        nil,
			varyOnly:                    false,
			maxage:                      0,
			requestMethod:               http.MethodOptions,
			requestHeaderOrigin:         "https://myapp.example.com",
			requestHeaderACRM:           http.MethodGet,
			requestHeaderACRH:           "X-Example-Header",
			expectedStatus:              http.StatusOK,
			expectedHeaderContentLength: "0",
			expectedHeaderVary:          "",
			expectedHeaderACAO:          "*",
			expectedHeaderACAM:          "GET, OPTIONS",
			expectedHeaderACAH:          "X-Example-Header",
			expectedHeaderACAC:          "false",
			expectedHeaderACMA:          "100",
		},
		{
			name:                        "ShouldHandleWildcard",
			enabled:                     true,
			methods:                     []string{http.MethodGet, http.MethodOptions},
			headers:                     nil,
			origins:                     []string{"*"},
			vary:                        nil,
			varyOnly:                    false,
			maxage:                      0,
			requestMethod:               http.MethodGet,
			requestHeaderOrigin:         "https://myapp.example.com",
			requestHeaderACRM:           "",
			requestHeaderACRH:           "",
			expectedStatus:              http.StatusOK,
			expectedHeaderContentLength: "0",
			expectedHeaderVary:          "",
			expectedHeaderACAO:          "*",
			expectedHeaderACAM:          "GET, OPTIONS",
			expectedHeaderACAH:          "",
			expectedHeaderACAC:          "false",
			expectedHeaderACMA:          "100",
		},
		{
			name:                        "ShouldHandleNonPreflight",
			enabled:                     true,
			methods:                     []string{http.MethodGet, http.MethodOptions},
			headers:                     nil,
			origins:                     []string{"*"},
			vary:                        nil,
			varyOnly:                    false,
			maxage:                      0,
			requestMethod:               http.MethodOptions,
			requestHeaderOrigin:         "",
			requestHeaderACRM:           "",
			requestHeaderACRH:           "X-Example-Header",
			expectedStatus:              http.StatusOK,
			expectedHeaderContentLength: "0",
			expectedHeaderVary:          "",
			expectedHeaderACAO:          "",
			expectedHeaderACAM:          "",
			expectedHeaderACAH:          "",
			expectedHeaderACAC:          "",
			expectedHeaderACMA:          "",
		},
		{
			name:                        "ShouldHandleCORSRequest",
			enabled:                     true,
			methods:                     []string{http.MethodGet, http.MethodOptions},
			headers:                     nil,
			origins:                     []string{"*"},
			vary:                        nil,
			varyOnly:                    false,
			maxage:                      0,
			requestMethod:               http.MethodGet,
			requestHeaderOrigin:         "https://app.example.com",
			requestHeaderACRM:           "",
			requestHeaderACRH:           "X-Example-Header",
			expectedStatus:              http.StatusOK,
			expectedHeaderContentLength: "0",
			expectedHeaderVary:          "",
			expectedHeaderACAO:          "*",
			expectedHeaderACAM:          "GET, OPTIONS",
			expectedHeaderACAH:          "X-Example-Header",
			expectedHeaderACAC:          "false",
			expectedHeaderACMA:          "100",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newTestRequestCtx()

			if len(tc.requestMethod) != 0 {
				ctx.Request.Method = tc.requestMethod
			}

			if len(tc.requestHeaderOrigin) != 0 {
				ctx.Request.Header.Set(headers.Origin, tc.requestHeaderOrigin)
			}

			if len(tc.requestHeaderACRM) != 0 {
				ctx.Request.Header.Set(headers.AccessControlRequestMethod, tc.requestHeaderACRM)
			}

			if len(tc.requestHeaderACRH) != 0 {
				ctx.Request.Header.Set(headers.AccessControlRequestHeaders, tc.requestHeaderACRH)
			}

			NewCORSPolicyBuilder().
				WithEnabled(tc.enabled).
				WithAllowedMethods(tc.methods...).
				WithAllowedHeaders(tc.headers...).
				WithAllowedOrigins(tc.origins...).
				WithVary(tc.vary...).
				WithVaryOnly(tc.varyOnly).
				WithMaxAge(tc.maxage).
				Build().
				HandleOPTIONS(ctx.Response, ctx.Request)

			assert.Equal(t, tc.expectedStatus, ctx.Response.StatusCode())
			assert.Equal(t, tc.expectedHeaderContentLength, ctx.Response.Header().Get(headers.ContentLength))
			assert.Equal(t, tc.expectedHeaderVary, ctx.Response.Header().Get(headers.Vary))
			assert.Equal(t, tc.expectedHeaderACAO, ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
			assert.Equal(t, tc.expectedHeaderACAC, ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
			assert.Equal(t, tc.expectedHeaderACAH, ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
			assert.Equal(t, tc.expectedHeaderACAM, ctx.Response.Header().Get(headers.AccessControlAllowMethods))
			assert.Equal(t, tc.expectedHeaderACMA, ctx.Response.Header().Get(headers.AccessControlMaxAge))
		})
	}
}

func TestCORSPolicyBuilder_HandleOPTIONS_TODO_Legacy_Replace(t *testing.T) {
	ctx := newTestRequestCtx()

	origin := "https://myapp.example.com"

	ctx.Request.Header.Set(headers.Origin, origin)
	ctx.Request.Header.Set(headers.AccessControlRequestMethod, http.MethodGet)
	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")

	cors := NewCORSPolicyBuilder()
	policy := cors.Build()

	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, http.MethodGet, ctx.Response.Header().Get(headers.AccessControlAllowMethods))
	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, origin, ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, headerValueFalse, ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, headerValueMaxAge, ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "X-Example-Header", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, http.MethodGet, ctx.Response.Header().Get(headers.AccessControlAllowMethods))

	ctx = newTestRequestCtx()

	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.AccessControlRequestMethod, http.MethodGet)
	ctx.Request.Header.Set(headers.Origin, origin)

	cors.WithAllowedMethods(http.MethodGet, http.MethodOptions)

	policy = cors.Build()
	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "GET, OPTIONS", ctx.Response.Header().Get(headers.AccessControlAllowMethods))
	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, origin, ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, headerValueFalse, ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, headerValueMaxAge, ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "X-Example-Header", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, "GET, OPTIONS", ctx.Response.Header().Get(headers.AccessControlAllowMethods))

	ctx = newTestRequestCtx()

	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.Origin, origin)

	policy = cors.Build()
	policy.HandleOnlyOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, "GET, OPTIONS", ctx.Response.Header().Get(headers.AccessControlAllowMethods))

	ctx = newTestRequestCtx()

	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.Origin, origin)

	cors.WithEnabled(false)

	policy = cors.Build()
	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, "GET, OPTIONS", ctx.Response.Header().Get(headers.AccessControlAllowMethods))
}

func TestCORSPolicyBuilder_HandleOPTIONS_WithoutOrigin(t *testing.T) {
	ctx := newTestRequestCtx()

	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")

	cors := NewCORSPolicyBuilder()

	policy := cors.Build()
	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowMethods))
	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowMethods))

	ctx = newTestRequestCtx()

	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")

	cors.WithAllowedMethods(http.MethodGet, http.MethodOptions)

	policy = cors.Build()
	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowMethods))
}

func TestCORSPolicyBuilder_HandleOPTIONSWithAllowedOrigins(t *testing.T) {
	ctx := newTestRequestCtx()

	origin := "https://myapp.example.com"

	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.AccessControlRequestMethod, http.MethodGet)
	ctx.Request.Header.Set(headers.Origin, origin)

	cors := NewCORSPolicyBuilder()
	cors.WithAllowedOrigins("https://myapp.example.com")

	policy := cors.Build()
	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, origin, ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, headerValueFalse, ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, headerValueMaxAge, ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "X-Example-Header", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, http.MethodGet, ctx.Response.Header().Get(headers.AccessControlAllowMethods))

	ctx = newTestRequestCtx()
	ctx.Request.Method = http.MethodOptions
	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.Origin, origin)

	cors.WithAllowedOrigins("https://anotherapp.example.com")

	policy = cors.Build()
	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowMethods))
	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowMethods))

	ctx = newTestRequestCtx()

	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.AccessControlRequestMethod, http.MethodGet)
	ctx.Request.Header.Set(headers.Origin, origin)

	cors.WithAllowedOrigins("*")
	cors.WithAllowedMethods(http.MethodGet, http.MethodOptions)

	policy = cors.Build()
	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "GET, OPTIONS", ctx.Response.Header().Get(headers.AccessControlAllowMethods))
	assert.Equal(t, "Accept-Encoding", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, headerValueOriginWildcard, ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, headerValueFalse, ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, headerValueMaxAge, ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "X-Example-Header", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, "GET, OPTIONS", ctx.Response.Header().Get(headers.AccessControlAllowMethods))
}

func TestCORSPolicyBuilder_WithAllowedOrigins_DoesntOverrideVary(t *testing.T) {
	ctx := newTestRequestCtx()

	origin := "https://myapp.example.com"

	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.AccessControlRequestMethod, http.MethodGet)
	ctx.Request.Header.Set(headers.Origin, origin)

	cors := NewCORSPolicyBuilder()
	cors.WithVary("Accept-Encoding", "Origin", "Test")
	cors.WithAllowedOrigins("*")

	policy := cors.Build()
	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "Accept-Encoding, Origin, Test", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, headerValueOriginWildcard, ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, headerValueFalse, ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, headerValueMaxAge, ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "X-Example-Header", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, http.MethodGet, ctx.Response.Header().Get(headers.AccessControlAllowMethods))
}

func TestCORSPolicyBuilder_HandleOPTIONSWithVaryOnly(t *testing.T) {
	ctx := newTestRequestCtx()

	origin := "https://myapp.example.com"

	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.Origin, origin)

	cors := NewCORSPolicyBuilder()

	cors.WithVaryOnly(true)

	policy := cors.Build()
	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowMethods))
	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowMethods))

	ctx = newTestRequestCtx()

	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.Origin, origin)

	cors.WithAllowedMethods(http.MethodGet, http.MethodOptions)

	policy = cors.Build()
	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, "GET, OPTIONS", ctx.Response.Header().Get(headers.AccessControlAllowMethods))
}

func TestCORSPolicyBuilder_HandleOPTIONSWithAllowedHeaders(t *testing.T) {
	ctx := newTestRequestCtx()

	origin := "https://myapp.example.com"

	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.AccessControlRequestMethod, http.MethodGet)
	ctx.Request.Header.Set(headers.Origin, origin)

	cors := NewCORSPolicyBuilder()

	cors.WithAllowedHeaders("Example", "Test")

	policy := cors.Build()
	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, origin, ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, headerValueFalse, ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, headerValueMaxAge, ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "Example, Test", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, http.MethodGet, ctx.Response.Header().Get(headers.AccessControlAllowMethods))

	ctx = newTestRequestCtx()

	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.AccessControlRequestMethod, http.MethodGet)
	ctx.Request.Header.Set(headers.Origin, origin)

	cors.WithAllowedMethods(http.MethodGet, http.MethodOptions)

	policy = cors.Build()
	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "GET, OPTIONS", ctx.Response.Header().Get(headers.AccessControlAllowMethods))
	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, origin, ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, headerValueFalse, ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, headerValueMaxAge, ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "Example, Test", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, "GET, OPTIONS", ctx.Response.Header().Get(headers.AccessControlAllowMethods))

	ctx = newTestRequestCtx()

	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.AccessControlRequestMethod, http.MethodGet)
	ctx.Request.Header.Set(headers.Origin, origin)

	cors.WithAllowCredentials(true)

	policy = cors.Build()
	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "GET, OPTIONS", ctx.Response.Header().Get(headers.AccessControlAllowMethods))
	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, origin, ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, headerValueTrue, ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, headerValueMaxAge, ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "Example, Test, Cookie, Authorization, Proxy-Authorization", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, "GET, OPTIONS", ctx.Response.Header().Get(headers.AccessControlAllowMethods))
}

func TestCORSPolicyBuilder_HandleOPTIONS_ShouldNotAllowWildcardInRequestedHeaders(t *testing.T) {
	ctx := newTestRequestCtx()

	origin := "https://myapp.example.com"

	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "*")
	ctx.Request.Header.Set(headers.AccessControlRequestMethod, http.MethodGet)
	ctx.Request.Header.Set(headers.Origin, origin)

	cors := NewCORSPolicyBuilder()

	policy := cors.Build()
	policy.HandleOPTIONS(ctx.Response, ctx.Request)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, headerValueZero, ctx.Response.Header().Get(headers.ContentLength))
	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, origin, ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, headerValueFalse, ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, headerValueMaxAge, ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, http.MethodGet, ctx.Response.Header().Get(headers.AccessControlAllowMethods))
}

func Test_CORSApplyAutomaticAllowAllPolicy_WithoutRequestMethod(t *testing.T) {
	ctx := newTestRequestCtx()

	origin := "https://myapp.example.com"
	ctx.Request.Header.Set(headers.Origin, origin)
	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.AccessControlRequestMethod, http.MethodGet)

	cors := NewCORSPolicyBuilder()

	policy := cors.Build()
	policy.handle(ctx.Response, ctx.Request)

	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, origin, ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, headerValueFalse, ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, headerValueMaxAge, ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "X-Example-Header", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, http.MethodGet, ctx.Response.Header().Get(headers.AccessControlAllowMethods))
}

func Test_CORSApplyAutomaticAllowAllPolicy_WithRequestMethod(t *testing.T) {
	ctx := newTestRequestCtx()

	origin := "https://myapp.example.com"

	ctx.Request.Header.Set(headers.Origin, origin)
	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.AccessControlRequestMethod, http.MethodGet)

	cors := NewCORSPolicyBuilder()

	policy := cors.Build()
	policy.handle(ctx.Response, ctx.Request)

	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, origin, ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, headerValueFalse, ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, headerValueMaxAge, ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "X-Example-Header", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, http.MethodGet, ctx.Response.Header().Get(headers.AccessControlAllowMethods))
}

func Test_CORSApplyAutomaticAllowAllPolicy_ShouldNotModifyFotNonHTTPSRequests(t *testing.T) {
	ctx := newTestRequestCtx()

	origin := "http://myapp.example.com"

	ctx.Request.Header.Set(headers.Origin, origin)
	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.AccessControlRequestMethod, http.MethodGet)

	cors := NewCORSPolicyBuilder().WithVary()

	policy := cors.Build()
	policy.handle(ctx.Response, ctx.Request)

	assert.Equal(t, "", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, "", ctx.Response.Header().Get(headers.AccessControlAllowMethods))
}

func Test_CORSMiddleware_AsMiddleware(t *testing.T) {
	ctx := newTestRequestCtx()

	origin := "https://myapp.example.com"

	ctx.Request.Header.Set(headers.Origin, origin)
	ctx.Request.Header.Set(headers.AccessControlRequestHeaders, "X-Example-Header")
	ctx.Request.Header.Set(headers.AccessControlRequestMethod, http.MethodGet)

	middleware := NewBridgeBuilder(schema.Configuration{}, Providers{}).Build()

	cors := NewCORSPolicyBuilder().WithAllowedMethods(http.MethodGet, http.MethodOptions)

	policy := cors.Build()

	route := policy.Middleware(middleware(testNilHandler))

	ctx.serve(route)

	assert.Equal(t, http.StatusOK, ctx.Response.StatusCode())
	assert.Equal(t, "Accept-Encoding, Origin", ctx.Response.Header().Get(headers.Vary))
	assert.Equal(t, origin, ctx.Response.Header().Get(headers.AccessControlAllowOrigin))
	assert.Equal(t, headerValueFalse, ctx.Response.Header().Get(headers.AccessControlAllowCredentials))
	assert.Equal(t, headerValueMaxAge, ctx.Response.Header().Get(headers.AccessControlMaxAge))
	assert.Equal(t, "X-Example-Header", ctx.Response.Header().Get(headers.AccessControlAllowHeaders))
	assert.Equal(t, "GET, OPTIONS", ctx.Response.Header().Get(headers.AccessControlAllowMethods))
}

func testNilHandler(_ *AutheliaCtx) {}
