// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
)

func TestOIDCRelyingPartyRedirect(t *testing.T) {
	testCases := []struct {
		Name     string
		BasePath string
		Location string
		Expected string
	}{
		{"ShouldResolveTheRootAgainstTheForwardedOrigin", "", "/", "https://login.example.com:8080/"},
		{"ShouldResolveTheQueryAgainstTheForwardedOrigin", "", "/external-identity/link?link_provider=example", "https://login.example.com:8080/external-identity/link?link_provider=example"},
		{"ShouldResolveThePathAgainstTheForwardedOrigin", "", "/settings/external-identity", "https://login.example.com:8080/settings/external-identity"},
		{"ShouldIncludeTheBasePathForTheRoot", "/auth", "/", "https://login.example.com:8080/auth/"},
		{"ShouldIncludeTheBasePathForTheQuery", "/auth", "/external-identity/link?link_provider=example", "https://login.example.com:8080/auth/external-identity/link?link_provider=example"},
		{"ShouldIncludeTheBasePathForThePath", "/auth", "/settings/external-identity", "https://login.example.com:8080/auth/settings/external-identity"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Request.SetHost("authelia-backend:9091")

			if tc.BasePath != "" {
				mock.Ctx.SetUserValue(middlewares.UserValueKeyBaseURL, tc.BasePath)
			}

			externalIdentityRedirect(mock.Ctx, tc.Location)

			assert.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Expected, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
		})
	}
}

func TestOIDCRelyingPartyRedirectURI(t *testing.T) {
	testCases := []struct {
		Name     string
		BasePath string
		Shared   bool
		Expected string
	}{
		{"ShouldUseTheForwardedOrigin", "", false, "https://login.example.com:8080/api/identity/example/callback"},
		{"ShouldIncludeTheBasePath", "/auth", false, "https://login.example.com:8080/auth/api/identity/example/callback"},
		{"ShouldIncludeTheBasePathWithoutDoublingTheSlash", "/auth/", false, "https://login.example.com:8080/auth/api/identity/example/callback"},
		{"ShouldUseTheSharedRedirectURI", "", true, "https://login.example.com:8080/api/identity/callback"},
		{"ShouldIncludeTheBasePathInTheSharedRedirectURI", "/auth/", true, "https://login.example.com:8080/auth/api/identity/callback"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Request.SetHost("authelia-backend:9091")

			if tc.BasePath != "" {
				mock.Ctx.SetUserValue(middlewares.UserValueKeyBaseURL, tc.BasePath)
			}

			uri, err := externalIdentityRedirectURI(mock.Ctx, &stubExternalIdentityProvider{id: "example", shared: tc.Shared})

			require.NoError(t, err)
			assert.Equal(t, tc.Expected, uri)
		})
	}
}

func TestOIDCRelyingPartyRedirectURIShouldRejectInvalidForwardedHeaders(t *testing.T) {
	testCases := []struct {
		Name  string
		Proto string
		Host  string
		Err   string
	}{
		{"ShouldRejectHostUserinfo", "https", "other.example.net@login.example.com", `error determining the redirect uri: invalid X-Forwarded-Host header value "other.example.net@login.example.com"`},
		{"ShouldRejectHostPath", "https", "other.example.net/login.example.com", `error determining the redirect uri: invalid X-Forwarded-Host header value "other.example.net/login.example.com"`},
		{"ShouldRejectHostMarkup", "https", `login.example.com"><b>`, `error determining the redirect uri: invalid X-Forwarded-Host header value "login.example.com\"><b>"`},
		{"ShouldRejectSchemeMarkup", `https"><b>`, "login.example.com", `error determining the redirect uri: invalid X-Forwarded-Proto header value "https\"><b>"`},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, tc.Proto)
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, tc.Host)

			uri, err := externalIdentityRedirectURI(mock.Ctx, &stubExternalIdentityProvider{id: "example"})

			assert.EqualError(t, err, tc.Err)
			assert.Empty(t, uri)
		})
	}
}

func TestOIDCRelyingPartyRedirectShouldNotUseInvalidForwardedRootURL(t *testing.T) {
	testCases := []struct {
		Name     string
		Proto    string
		Host     string
		Location string
	}{
		{"ShouldIgnoreHostMarkup", "https", `other.example.net"><b>`, "/external-identity/error"},
		{"ShouldIgnoreHostSingleQuote", "https", "other.example.net'x", "/external-identity/error"},
		{"ShouldIgnoreSchemeMarkup", `https"><b>`, "login.example.com:8080", "/external-identity/error"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Request.SetHost("authelia-backend:9091")
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, tc.Proto)
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, tc.Host)

			externalIdentityRedirect(mock.Ctx, tc.Location)

			location := string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation))

			assert.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
			assert.Equal(t, "http://authelia-backend:9091"+tc.Location, location)
			assert.NotContains(t, location, "other.example.net")
			assert.NotContains(t, string(mock.Ctx.Response.Body()), "<b>")
		})
	}
}

func TestHandle1FARedirectPortalURI(t *testing.T) {
	testCases := []struct {
		Name     string
		Proto    string
		Host     string
		Target   string
		Expected string
	}{
		{"ShouldUseTheForwardedRootURL", "https", "login.example.com:8080", "", "https://login.example.com:8080/"},
		{"ShouldUseTheForwardedRootURLForAnUnsafeTarget", "https", "login.example.com:8080", "https://other.example.net/", "https://login.example.com:8080/"},
		{"ShouldBeRelativeWithAnInvalidHost", "https", `other.example.net"><b>`, "", "/"},
		{"ShouldBeRelativeWithAnInvalidScheme", `https"><b>`, "login.example.com:8080", "", "/"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, tc.Proto)
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, tc.Host)

			assert.Equal(t, tc.Expected, handle1FARedirectPortalURI(mock.Ctx, tc.Target, fasthttp.MethodGet))
		})
	}
}
