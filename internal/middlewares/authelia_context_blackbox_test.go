// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares_test

import (
	"fmt"
	"math"
	"net"
	"net/url"
	"strings"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/handlers"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/metrics"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestNewRequestLogger(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}

	ctx.Request.SetRequestURI("/api/callback?code=secret")
	ctx.SetUserValue(middlewares.UserValueKeyRawURI, "/auth/api/callback?code=secret")

	entry := middlewares.NewRequestLogger(ctx)

	assert.Equal(t, "/api/callback", entry.Data[logging.FieldPath])
	assert.Equal(t, "/auth/api/callback", entry.Data[logging.FieldPathRaw])
}

func TestAutheliaCtx_RemoteIP(t *testing.T) {
	testCases := []struct {
		name     string
		have     []byte
		expected net.IP
	}{
		{"ShouldDefaultToRemoteAddr", nil, net.ParseIP("127.0.0.127")},
		{"ShouldParseProperlyFormattedXFFWithIPv4", []byte("192.168.1.1, 127.0.0.1"), net.ParseIP("192.168.1.1")},
		{"ShouldParseProperlyFormattedXFFWithIPv6", []byte("2001:db8:85a3:8d3:1319:8a2e:370:7348, 127.0.0.1"), net.ParseIP("2001:db8:85a3:8d3:1319:8a2e:370:7348")},
		{"ShouldFallbackToRemoteAddrOnImproperlyFormattedXFFWithIPv6", []byte("[2001:db8:85a3:8d3:1319:8a2e:370:7348], 127.0.0.1"), net.ParseIP("127.0.0.127")},
		{"ShouldFallbackToRemoteAddrOnBlankXFFHeader", []byte(""), net.ParseIP("127.0.0.127")},
		{"ShouldFallbackToRemoteAddrOnBlankXFFEntry", []byte(", 127.0.0.1"), net.ParseIP("127.0.0.127")},
		{"ShouldFallbackToRemoteAddrOnBadXFFEntry", []byte("abc, 127.0.0.1"), net.ParseIP("127.0.0.127")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.SetRemoteAddr(&net.TCPAddr{Port: 80, IP: net.ParseIP("127.0.0.127")})

			if tc.have != nil {
				mock.Ctx.Request.Header.SetBytesV(fasthttp.HeaderXForwardedFor, tc.have)
			}

			assert.Equal(t, tc.expected, mock.Ctx.RemoteIP())
		})
	}
}

func TestContentTypes(t *testing.T) {
	testCases := []struct {
		name     string
		setup    func(ctx *middlewares.AutheliaCtx) (err error)
		expected string
	}{
		{
			name: "ApplicationJSON",
			setup: func(ctx *middlewares.AutheliaCtx) (err error) {
				ctx.SetContentTypeApplicationJSON()

				return nil
			},
			expected: "application/json; charset=utf-8",
		},
		{
			name: "ApplicationYAML",
			setup: func(ctx *middlewares.AutheliaCtx) (err error) {
				ctx.SetContentTypeApplicationYAML()

				return nil
			},
			expected: "application/yaml; charset=utf-8",
		},
		{
			name: "TextPlain",
			setup: func(ctx *middlewares.AutheliaCtx) (err error) {
				ctx.SetContentTypeTextPlain()

				return nil
			},
			expected: "text/plain; charset=utf-8",
		},
		{
			name: "TextHTML",
			setup: func(ctx *middlewares.AutheliaCtx) (err error) {
				ctx.SetContentTypeTextHTML()

				return nil
			},
			expected: "text/html; charset=utf-8",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			assert.NoError(t, tc.setup(mock.Ctx))

			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Header.ContentType()))
		})
	}
}

func TestAutheliaCtx_AuthzPath(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		query    string
		expected []byte
	}{
		{
			"ShouldReturnValue",
			"exy",
			"",
			[]byte("exy"),
		},
		{
			"ShouldReturnValueWithQuery",
			"/exy",
			"abc=123&xyz=%20",
			[]byte("/exy?abc=123&xyz=%20"),
		},
		{
			"ShouldReturnNil",
			nil,
			"",
			[]byte(nil),
		},
		{
			"ShouldReturnNilWithQuery",
			nil,
			"abc=123",
			[]byte(nil),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Request.URI().SetQueryString(tc.query)
			mock.Ctx.SetUserValue(middlewares.UserValueRouterKeyExtAuthzPath, tc.have)

			assert.Equal(t, tc.expected, mock.Ctx.AuthzPath())
		})
	}
}

func TestAutheliaCtx_IsTemplateRootURLValid(t *testing.T) {
	testCases := []struct {
		name        string
		proto, host string
		expected    bool
	}{
		{"ShouldAllowHTTPS", "https", "auth.example.com", true},
		{"ShouldAllowHTTP", "http", "auth.example.com", true},
		{"ShouldAllowUpperCaseScheme", "HTTPS", "auth.example.com", true},
		{"ShouldAllowPort", "https", "auth.example.com:9091", true},
		{"ShouldAllowIPv6", "https", "[::1]:9091", true},
		{"ShouldAllowUnderscore", "https", "auth_svc.example.com", true},
		{"ShouldAllowNoHost", "https", "", true},
		{"ShouldNotAllowUnknownScheme", "javascript", "auth.example.com", false},
		{"ShouldNotAllowSchemeMarkup", `https"><x`, "auth.example.com", false},
		{"ShouldNotAllowHostMarkup", "https", `auth.example.com"><b>`, false},
		{"ShouldNotAllowHostSingleQuote", "https", "auth.example.com'x", false},
		{"ShouldNotAllowHostSpace", "https", "auth example.com", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, tc.proto)
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, tc.host)

			assert.Equal(t, tc.expected, mock.Ctx.IsTemplateRootURLValid())
		})
	}
}

func TestAutheliaCtx_IsTemplateRootURLValidShouldFallBackToHost(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
	mock.Ctx.Request.Header.Del(fasthttp.HeaderXForwardedHost)
	mock.Ctx.Request.SetHost(`auth.example.com"><b>`)

	assert.False(t, mock.Ctx.IsTemplateRootURLValid())
	assert.Equal(t, "/", mock.Ctx.TemplateRootURL().String())
}

func TestAutheliaCtx_TemplateRootURL(t *testing.T) {
	testCases := []struct {
		name              string
		proto, host, base string
		expected          string
		expectedPath      string
	}{
		{
			name:  "Standard",
			proto: "https", host: "auth.example.com", base: "",
			expected:     "https://auth.example.com/",
			expectedPath: "/",
		},
		{
			name:  "StandardWithSlash",
			proto: "https", host: "auth.example.com", base: "/",
			expected:     "https://auth.example.com/",
			expectedPath: "/",
		},
		{
			name:  "Base",
			proto: "https", host: "example.com", base: "auth",
			expected:     "https://example.com/auth/",
			expectedPath: "auth/",
		},
		{
			name:  "NoHost",
			proto: "https", host: "", base: "",
			expected:     "https:///",
			expectedPath: "/",
		},
		{
			name:  "ShouldBeRelativeWithInvalidHost",
			proto: "https", host: `auth.example.com"><b>`, base: "",
			expected:     "/",
			expectedPath: "/",
		},
		{
			name:  "ShouldBeRelativeWithInvalidHostAndBase",
			proto: "https", host: "auth.example.com'x", base: "auth",
			expected:     "auth/",
			expectedPath: "auth/",
		},
		{
			name:  "ShouldBeRelativeWithInvalidScheme",
			proto: `https"><meta http-equiv="refresh" content="0;url=https://other.example.net">`, host: "auth.example.com", base: "",
			expected:     "/",
			expectedPath: "/",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, tc.proto)
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, tc.host)

			if tc.base != "" {
				mock.Ctx.SetUserValue(middlewares.UserValueKeyBaseURL, tc.base)
			}

			actual := mock.Ctx.TemplateRootURL()

			require.NotNil(t, actual)

			assert.Equal(t, tc.expected, actual.String())
			assert.Equal(t, tc.expectedPath, actual.Path)

			if mock.Ctx.IsTemplateRootURLValid() {
				assert.Equal(t, tc.proto, actual.Scheme)
				assert.Equal(t, tc.host, actual.Host)
			} else {
				assert.Empty(t, actual.Scheme)
				assert.Empty(t, actual.Host)
			}
		})
	}
}

func TestAutheliaCtx_GetCookieDomain(t *testing.T) {
	testCases := []struct {
		name     string
		headers  map[string]string
		config   schema.Session
		expected string
		err      string
	}{
		{
			"ShouldHandleXForwarded",
			map[string]string{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "auth.example.com",
			},
			schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			},
			"example.com",
			"",
		},
		{
			"ShouldHandleXForwardedError",
			map[string]string{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "a!@#*(&!@#(*uth.example.com",
			},
			schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			},
			"example.com",
			`unable to retrieve cookie domain: invalid X-Forwarded-Host header value "a!@#*(&!@#(*uth.example.com"`,
		},
		{
			"ShouldHandleXOriginal",
			map[string]string{
				"X-Original-URL": "https://auth.example.com",
			},
			schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			},
			"example.com",
			"",
		},
		{
			"ShouldHandleXOriginalErr",
			map[string]string{
				"X-Original-URL": "https://aut@#$*(&@#*($&@h.example.com",
			},
			schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			},
			"",
			`unable to retrieve cookie domain: failed to parse X-Original-URL header: parse "https://aut@#$*(&@#*($&@h.example.com": net/url: invalid userinfo`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			config := schema.Configuration{
				Session: tc.config,
			}

			for k, v := range tc.headers {
				ctx.Request.Header.Set(k, v)
			}

			middleware := middlewares.NewAutheliaCtx(ctx, config, middlewares.NewProvidersBasic())

			actual, err := middleware.GetCookieDomain()

			if len(tc.err) == 0 {
				assert.NoError(t, err)
				assert.Equal(t, tc.expected, actual)
			} else {
				assert.EqualError(t, err, tc.err)
			}
		})
	}
}

func TestAutheliaCtx_GetXOriginalURLOrXForwardedURL(t *testing.T) {
	testCases := []struct {
		name     string
		headers  map[string]string
		expected string
		err      string
	}{
		{
			"ShouldHandleXForwarded",
			map[string]string{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "auth.example.com",
			},
			"https://auth.example.com/",
			"",
		},
		{
			"ShouldHandleXForwardedWithPath",
			map[string]string{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "auth.example.com",
				"X-Forwarded-URI":              "/abc",
			},
			"https://auth.example.com/abc",
			"",
		},
		{
			"ShouldHandleXForwardedError",
			map[string]string{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "a!@#*(&!@#(*uth.example.com",
			},
			"",
			`invalid X-Forwarded-Host header value "a!@#*(&!@#(*uth.example.com"`,
		},
		{
			"ShouldHandleXOriginal",
			map[string]string{
				"X-Original-URL": "https://auth.example.com/",
			},
			"https://auth.example.com/",
			"",
		},
		{
			"ShouldHandleXOriginalErr",
			map[string]string{
				"X-Original-URL": "https://aut@#$*(&@#*($&@h.example.com",
			},
			"",
			`failed to parse X-Original-URL header: parse "https://aut@#$*(&@#*($&@h.example.com": net/url: invalid userinfo`,
		},
		{
			"ShouldHandleXOriginalWithPort",
			map[string]string{
				"X-Original-URL": `https://auth.example.com:8443/abc`,
			},
			"https://auth.example.com:8443/abc",
			``,
		},
		{
			"ShouldHandleXOriginalUpperCaseScheme",
			map[string]string{
				"X-Original-URL": `HTTPS://auth.example.com/`,
			},
			"https://auth.example.com/",
			``,
		},
		{
			"ShouldHandleXOriginalWebSocket",
			map[string]string{
				"X-Original-URL": `wss://app.example.com/socket`,
			},
			"wss://app.example.com/socket",
			``,
		},
		{
			"ShouldHandleXOriginalIPv6",
			map[string]string{
				"X-Original-URL": `https://[::1]:9091/`,
			},
			"https://[::1]:9091/",
			``,
		},
		{
			"ShouldNotHandleXOriginalUserinfo",
			map[string]string{
				"X-Original-URL": `https://other.example.net@auth.example.com/`,
			},
			"",
			`invalid X-Original-URL header value "https://other.example.net@auth.example.com/"`,
		},
		{
			"ShouldNotHandleXOriginalUserinfoWithPassword",
			map[string]string{ //nolint:gosec // The userinfo is the malformed input under test, not a credential.
				"X-Original-URL": `https://other.example.net:x@auth.example.com/`,
			},
			"",
			`invalid X-Original-URL header value "https://other.example.net:x@auth.example.com/"`,
		},
		{
			"ShouldNotHandleXOriginalHostMarkup",
			map[string]string{
				"X-Original-URL": `https://auth.example.com"><b>/`,
			},
			"",
			`invalid X-Original-URL header value "https://auth.example.com\"><b>/"`,
		},
		{
			"ShouldNotHandleXOriginalHostSingleQuote",
			map[string]string{
				"X-Original-URL": `https://auth.example.com'x/`,
			},
			"",
			`invalid X-Original-URL header value "https://auth.example.com'x/"`,
		},
		{
			"ShouldNotHandleXOriginalUnknownScheme",
			map[string]string{
				"X-Original-URL": `ftp://auth.example.com/`,
			},
			"",
			`invalid X-Original-URL header value "ftp://auth.example.com/"`,
		},
		{
			"ShouldNotHandleXOriginalOpaqueScheme",
			map[string]string{
				"X-Original-URL": `javascript:alert(1)`,
			},
			"",
			`invalid X-Original-URL header value "javascript:alert(1)"`,
		},
		{
			"ShouldNotHandleXOriginalRelative",
			map[string]string{
				"X-Original-URL": `/abc`,
			},
			"",
			`invalid X-Original-URL header value "/abc"`,
		},
		{
			"ShouldNotFallBackToXForwardedForAnInvalidXOriginal",
			map[string]string{
				"X-Original-URL":               `https://other.example.net@auth.example.com/`,
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "auth.example.com",
			},
			"",
			`invalid X-Original-URL header value "https://other.example.net@auth.example.com/"`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			config := schema.Configuration{}
			providers := middlewares.NewProvidersBasic()

			for k, v := range tc.headers {
				ctx.Request.Header.Set(k, v)
			}

			middleware := middlewares.NewAutheliaCtx(ctx, config, providers)

			actual, err := middleware.GetXOriginalURLOrXForwardedURL()

			if len(tc.err) == 0 {
				assert.NoError(t, err)

				expected, err := url.Parse(tc.expected)
				require.NoError(t, err)

				assert.Equal(t, expected, actual)
			} else {
				assert.EqualError(t, err, tc.err)
			}
		})
	}
}

func TestAutheliaCtx_GetOrigin(t *testing.T) {
	testCases := []struct {
		name     string
		headers  map[string]string
		expected string
		err      string
	}{
		{
			"ShouldHandleXForwarded",
			map[string]string{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "auth.example.com",
			},
			"https://auth.example.com",
			"",
		},
		{
			"ShouldHandleXForwardedWithPath",
			map[string]string{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "auth.example.com",
				"X-Forwarded-URI":              "/abc",
			},
			"https://auth.example.com",
			"",
		},
		{
			"ShouldHandleXForwardedError",
			map[string]string{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "a!@#*(&!@#(*uth.example.com",
			},
			"",
			`invalid X-Forwarded-Host header value "a!@#*(&!@#(*uth.example.com"`,
		},
		{
			"ShouldNotHandleXOriginal",
			map[string]string{
				"X-Original-URL": "https://auth.example.com/",
			},
			"https://auth.example.com",
			"missing required X-Forwarded-Host header",
		},
		{
			"ShouldHandlePort",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderXForwardedHost: "auth.example.com:8443"},
			"https://auth.example.com:8443",
			"",
		},
		{
			"ShouldNotHandleSchemeMarkup",
			map[string]string{fasthttp.HeaderXForwardedProto: `https"><meta http-equiv="refresh" content="0;url=https://other.example.net">`, fasthttp.HeaderXForwardedHost: "auth.example.com"},
			"",
			`invalid X-Forwarded-Proto header value "https\"><meta http-equiv=\"refresh\" content=\"0;url=https://other.example.net\">"`,
		},
		{
			"ShouldNotHandleHostMarkup",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderXForwardedHost: `auth.example.com"><b>`},
			"",
			`invalid X-Forwarded-Host header value "auth.example.com\"><b>"`,
		},
		{
			"ShouldNotHandleHostUserinfo",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderXForwardedHost: "other.example.net@auth.example.com"},
			"",
			`invalid X-Forwarded-Host header value "other.example.net@auth.example.com"`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			config := schema.Configuration{}
			providers := middlewares.NewProvidersBasic()

			for k, v := range tc.headers {
				ctx.Request.Header.Set(k, v)
			}

			middleware := middlewares.NewAutheliaCtx(ctx, config, providers)

			actual, err := middleware.GetOrigin()

			if len(tc.err) == 0 {
				assert.NoError(t, err)

				expected, err := url.Parse(tc.expected)
				require.NoError(t, err)

				assert.Equal(t, expected, actual)
			} else {
				assert.EqualError(t, err, tc.err)
			}
		})
	}
}

func TestAutheliaCtx_IssuerURL(t *testing.T) {
	testCases := []struct {
		name     string
		config   *schema.Session
		headers  map[string]any
		expected string
		err      string
	}{
		{
			"ShouldHandleXForwarded",
			nil,
			map[string]any{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "login.example.com:8080",
			},
			"https://login.example.com:8080",
			"",
		},
		{
			"ShouldHandleWrongHost",
			nil,
			map[string]any{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "auth.notexample.com",
			},
			"",
			"error occurred discovering the issuer: no session cookie configuration matches url 'https://auth.notexample.com'",
		},
		{
			"ShouldNotHandleHostMarkupWithinTheCookieDomain",
			nil,
			map[string]any{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  `x"><b>.example.com`,
			},
			"",
			`invalid X-Forwarded-Host header value "x\"><b>.example.com"`,
		},
		{
			"ShouldNotHandleHostSingleQuoteWithinTheCookieDomain",
			nil,
			map[string]any{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "x'.example.com",
			},
			"",
			`invalid X-Forwarded-Host header value "x'.example.com"`,
		},
		{
			"ShouldNotHandleHostUserinfo",
			nil,
			map[string]any{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "other.example.net@login.example.com:8080",
			},
			"",
			`invalid X-Forwarded-Host header value "other.example.net@login.example.com:8080"`,
		},
		{
			"ShouldHandleXForwardedWithPath",
			nil,
			map[string]any{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "login.example.com:8080",
				"X-Forwarded-URI":              "/abc",
			},
			"https://login.example.com:8080",
			"",
		},
		{
			"ShouldHandleXForwardedWithNoScheme",
			nil,
			map[string]any{
				fasthttp.HeaderXForwardedProto: nil,
				fasthttp.HeaderXForwardedHost:  "login.example.com:8080",
				"X-Forwarded-URI":              "/abc",
			},
			"",
			"invalid X-Forwarded-Proto header value 'http'",
		},
		{
			"ShouldHandleXForwardedWithNoHost",
			nil,
			map[string]any{
				"X-Forwarded-Host": nil,
				"X-Forwarded-URI":  "/abc",
			},
			"",
			"missing required X-Forwarded-Host header",
		},
		{
			"ShouldHandleLegacySessionCookieSuccess",
			&schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			},
			map[string]any{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "login.example.com:8080",
			},
			"https://login.example.com:8080",
			"",
		},
		{
			"ShouldHandleLegacySessionCookieSuccessTLD",
			&schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "login.example.com",
					},
				},
			},
			map[string]any{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "login.example.com:8080",
			},
			"https://login.example.com:8080",
			"",
		},
		{
			"ShouldHandleLegacySessionCookieFailureNotSuffix",
			&schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "login.example.com",
					},
				},
			},
			map[string]any{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "login.xexample.com:8080",
			},
			"https://login.example.com:8080",
			"error occurred discovering the issuer: the hostname 'login.xexample.com' does not match the configured domain 'login.example.com'",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			if tc.config != nil {
				mock.Ctx.Configuration.Session.Cookies = tc.config.Cookies
				mock.ResetSessionProvider()
			}

			for k, v := range tc.headers {
				switch value := v.(type) {
				case string:
					mock.Ctx.Request.Header.Set(k, value)
				case nil:
					mock.Ctx.Request.Header.Del(k)
				}
			}

			actual, err := mock.Ctx.IssuerURL()

			if len(tc.err) == 0 {
				assert.NoError(t, err)

				expected, err := url.Parse(tc.expected)
				assert.NoError(t, err)

				assert.Equal(t, expected, actual)
			} else {
				assert.EqualError(t, err, tc.err)
			}
		})
	}
}

func TestAutheliaCtx_IssuerURLMTLSEndpointAliasesNormalized(t *testing.T) {
	testCases := []struct {
		name   string
		issuer *url.URL
	}{
		{"ShouldMatchCanonicalIssuerWithTrailingSlash", &url.URL{Scheme: "https", Host: "login.example.com:8080", Path: "/"}},
		{"ShouldMatchCanonicalIssuerWithUppercaseHost", &url.URL{Scheme: "https", Host: "LOGIN.example.com:8080"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{
				MTLS: schema.IdentityProvidersOpenIDConnectMTLS{
					Enabled: true,
					EndpointAliases: []schema.IdentityProvidersOpenIDConnectMTLSEndpointAlias{
						{Issuer: tc.issuer, URL: &url.URL{Scheme: "https", Host: "mtls.example.com:9443"}},
					},
				},
			}

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "login.example.com:8080")

			canonical, err := mock.Ctx.IssuerURL()
			require.NoError(t, err)

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "mtls.example.com:9443")

			actual, err := mock.Ctx.IssuerURL()
			require.NoError(t, err)

			assert.Equal(t, canonical.String(), actual.String())
		})
	}
}

func TestAutheliaCtx_IssuerURLMTLSEndpointAliases(t *testing.T) {
	aliases := []schema.IdentityProvidersOpenIDConnectMTLSEndpointAlias{
		{
			Issuer: &url.URL{Scheme: "https", Host: "login.example.com:8080"},
			URL:    &url.URL{Scheme: "https", Host: "mtls.example.com:9443"},
		},
	}

	testCases := []struct {
		name     string
		enabled  bool
		aliases  []schema.IdentityProvidersOpenIDConnectMTLSEndpointAlias
		oidc     bool
		host     string
		expected string
		err      string
	}{
		{"ShouldMapAliasHostToCanonicalIssuer", true, aliases, true, "mtls.example.com:9443", "https://login.example.com:8080", ""},
		{"ShouldMapAliasHostCaseInsensitive", true, aliases, true, "MTLS.Example.com:9443", "https://login.example.com:8080", ""},
		{"ShouldNotMapAliasHostWithDifferentPort", true, aliases, true, "mtls.example.com", "", "error occurred discovering the issuer: no session cookie configuration matches url 'https://mtls.example.com'"},
		{"ShouldNotMapCanonicalHost", true, aliases, true, "login.example.com:8080", "https://login.example.com:8080", ""},
		{"ShouldNotMapWhenDisabled", false, aliases, true, "mtls.example.com:9443", "", "error occurred discovering the issuer: no session cookie configuration matches url 'https://mtls.example.com:9443'"},
		{"ShouldNotMapWithoutAliases", true, nil, true, "mtls.example.com:9443", "", "error occurred discovering the issuer: no session cookie configuration matches url 'https://mtls.example.com:9443'"},
		{"ShouldNotMapWithoutOIDC", false, nil, false, "mtls.example.com:9443", "", "error occurred discovering the issuer: no session cookie configuration matches url 'https://mtls.example.com:9443'"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			if tc.oidc {
				mock.Ctx.Configuration.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{
					MTLS: schema.IdentityProvidersOpenIDConnectMTLS{Enabled: tc.enabled, EndpointAliases: tc.aliases},
				}
			}

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, tc.host)

			actual, err := mock.Ctx.IssuerURL()

			if len(tc.err) != 0 {
				assert.EqualError(t, err, tc.err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.expected, actual.String())
		})
	}
}

func TestAutheliaCtx_AcceptsMIME(t *testing.T) {
	testCases := []struct {
		name     string
		headers  map[string]string
		mime     string
		expected bool
	}{
		{
			"ShouldHandleEmpty",
			map[string]string{},
			"text/plain",
			false,
		},
		{
			"ShouldHandleAccept",
			map[string]string{
				"Accept": "text/plain",
			},
			"text/plain",
			true,
		},
		{
			"ShouldHandleAcceptMany",
			map[string]string{
				"Accept": "application/xml;q=0.9, text/plain",
			},
			"text/plain",
			true,
		},
		{
			"ShouldHandleAcceptManyWeighted",
			map[string]string{
				"Accept": "application/xml;q=0.9, text/plain",
			},
			"application/xml",
			true,
		},
		{
			"ShouldHandleAcceptAny",
			map[string]string{
				"Accept": "*/*",
			},
			"123/456",
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			config := schema.Configuration{}
			providers := middlewares.NewProvidersBasic()

			for k, v := range tc.headers {
				ctx.Request.Header.Set(k, v)
			}

			middleware := middlewares.NewAutheliaCtx(ctx, config, providers)

			assert.Equal(t, tc.expected, middleware.AcceptsMIME(tc.mime))
		})
	}
}

func TestAutheliaCtx_GetXForwardedURL(t *testing.T) {
	testCases := []struct {
		name     string
		headers  map[string]string
		expected *url.URL
		err      string
	}{
		{
			"ShouldHandleNoHeaders",
			map[string]string{},
			nil,
			"missing required X-Forwarded-Host header",
		},
		{
			"ShouldHandlePresent",
			map[string]string{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "auth.example.com",
			},
			&url.URL{Scheme: "https", Host: "auth.example.com", Path: "/"},
			"",
		},
		{
			"ShouldHandlePresentWithPath",
			map[string]string{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "auth.example.com",
				"X-Forwarded-URI":              "/ac",
			},
			&url.URL{Scheme: "https", Host: "auth.example.com", Path: "/ac"},
			"",
		},
		{
			"ShouldHandleHTTP",
			map[string]string{fasthttp.HeaderXForwardedProto: "http", fasthttp.HeaderXForwardedHost: "auth.example.com"},
			&url.URL{Scheme: "http", Host: "auth.example.com", Path: "/"},
			"",
		},
		{
			"ShouldHandleWebSocket",
			map[string]string{fasthttp.HeaderXForwardedProto: "ws", fasthttp.HeaderXForwardedHost: "app.example.com"},
			&url.URL{Scheme: "ws", Host: "app.example.com", Path: "/"},
			"",
		},
		{
			"ShouldHandleWebSocketSecure",
			map[string]string{fasthttp.HeaderXForwardedProto: "wss", fasthttp.HeaderXForwardedHost: "app.example.com"},
			&url.URL{Scheme: "wss", Host: "app.example.com", Path: "/"},
			"",
		},
		{
			"ShouldHandleUpperCaseScheme",
			map[string]string{fasthttp.HeaderXForwardedProto: "HTTPS", fasthttp.HeaderXForwardedHost: "auth.example.com"},
			&url.URL{Scheme: "https", Host: "auth.example.com", Path: "/"},
			"",
		},
		{
			"ShouldHandlePortAndUnderscore",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderXForwardedHost: "auth_svc.example.com:8443"},
			&url.URL{Scheme: "https", Host: "auth_svc.example.com:8443", Path: "/"},
			"",
		},
		{
			"ShouldHandleIPv6",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderXForwardedHost: "[::1]:9091"},
			&url.URL{Scheme: "https", Host: "[::1]:9091", Path: "/"},
			"",
		},
		{
			"ShouldFallBackToTheHostHeader",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderHost: "auth.example.com"},
			&url.URL{Scheme: "https", Host: "auth.example.com", Path: "/"},
			"",
		},
		{
			"ShouldNotHandleUnknownScheme",
			map[string]string{fasthttp.HeaderXForwardedProto: "javascript", fasthttp.HeaderXForwardedHost: "auth.example.com"},
			nil,
			`invalid X-Forwarded-Proto header value "javascript"`,
		},
		{
			"ShouldNotHandleSchemeMarkup",
			map[string]string{fasthttp.HeaderXForwardedProto: `https"><x`, fasthttp.HeaderXForwardedHost: "auth.example.com"},
			nil,
			`invalid X-Forwarded-Proto header value "https\"><x"`,
		},
		{
			"ShouldNotHandleHostMarkup",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderXForwardedHost: `auth.example.com"><b>`},
			nil,
			`invalid X-Forwarded-Host header value "auth.example.com\"><b>"`,
		},
		{
			"ShouldNotHandleHostSingleQuote",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderXForwardedHost: "auth.example.com'x"},
			nil,
			`invalid X-Forwarded-Host header value "auth.example.com'x"`,
		},
		{
			"ShouldNotHandleHostUserinfo",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderXForwardedHost: "other.example.net@auth.example.com"},
			nil,
			`invalid X-Forwarded-Host header value "other.example.net@auth.example.com"`,
		},
		{
			"ShouldNotHandleHostPath",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderXForwardedHost: "other.example.net/auth.example.com"},
			nil,
			`invalid X-Forwarded-Host header value "other.example.net/auth.example.com"`,
		},
		{
			"ShouldNotHandleHostQuery",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderXForwardedHost: "other.example.net?auth.example.com"},
			nil,
			`invalid X-Forwarded-Host header value "other.example.net?auth.example.com"`,
		},
		{
			"ShouldNotHandleHostFragment",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderXForwardedHost: "other.example.net#auth.example.com"},
			nil,
			`invalid X-Forwarded-Host header value "other.example.net#auth.example.com"`,
		},
		{
			"ShouldNotHandleHostSpace",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderXForwardedHost: "auth example.com"},
			nil,
			`invalid X-Forwarded-Host header value "auth example.com"`,
		},
		{
			"ShouldNotHandleInvalidHostHeaderFallback",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderHost: `auth.example.com"><b>`},
			nil,
			`invalid X-Forwarded-Host header value "auth.example.com\"><b>"`,
		},
		{
			"ShouldNotHandleInvalidURI",
			map[string]string{fasthttp.HeaderXForwardedProto: "https", fasthttp.HeaderXForwardedHost: "auth.example.com", "X-Forwarded-URI": "/%zz"},
			nil,
			`failed to parse X-Forwarded Headers: parse "https://auth.example.com/%zz": invalid URL escape "%zz"`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			config := schema.Configuration{}
			providers := middlewares.NewProvidersBasic()

			for k, v := range tc.headers {
				ctx.Request.Header.Set(k, v)
			}

			middleware := middlewares.NewAutheliaCtx(ctx, config, providers)

			actual, err := middleware.GetXForwardedURL()
			assert.Equal(t, tc.expected, actual)

			if tc.err != "" {
				assert.EqualError(t, err, tc.err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestAutheliaCtx_SetSpecialRedirect(t *testing.T) {
	testCases := []struct {
		name           string
		have           string
		status         int
		expected       string
		body           string
		expectedStatus int
	}{
		{
			"ShouldHandleTooLow",
			"https://example.com",
			123,
			"https://example.com/",
			`<a href="https://example.com/">302 Found</a>`,
			302,
		},
		{
			"ShouldHandleNormal",
			"https://example.com",
			301,
			"https://example.com/",
			`<a href="https://example.com/">301 Moved Permanently</a>`,
			301,
		},
		{
			"ShouldHandleUnauthorized",
			"https://example.com",
			401,
			"https://example.com/",
			`<a href="https://example.com/">401 Unauthorized</a>`,
			401,
		},
		{
			"ShouldHandleForbidden",
			"https://example.com",
			403,
			"https://example.com/",
			`<a href="https://example.com/">403 Forbidden</a>`,
			403,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			config := schema.Configuration{}
			providers := middlewares.NewProvidersBasic()

			middleware := middlewares.NewAutheliaCtx(ctx, config, providers)

			middleware.SpecialRedirectNoBody(tc.have, tc.status)

			assert.Equal(t, tc.expected, string(ctx.Response.Header.Peek("Location")))
			assert.Equal(t, "", string(ctx.Response.Body()))
			assert.Equal(t, tc.expectedStatus, ctx.Response.StatusCode())

			middleware.SpecialRedirect(tc.have, tc.status)

			assert.Equal(t, tc.expected, string(ctx.Response.Header.Peek("Location")))
			assert.Equal(t, tc.body, string(ctx.Response.Body()))
			assert.Equal(t, tc.expectedStatus, ctx.Response.StatusCode())
		})
	}
}

func TestAutheliaCtx_GetRandom(t *testing.T) {
	testCases := []struct {
		name string
		have random.Provider
	}{
		{
			"ShouldHandleNil",
			nil,
		},
		{
			"ShouldHandleMathematical",
			random.NewMathematical(),
		},
		{
			"ShouldHandleCryptographical",
			random.New(),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			config := schema.Configuration{}
			providers := middlewares.NewProvidersBasic()

			providers.Random = tc.have

			middleware := middlewares.NewAutheliaCtx(ctx, config, providers)

			if tc.have == nil {
				assert.Equal(t, random.New(), middleware.GetRandom())
			} else {
				assert.Equal(t, tc.have, middleware.GetRandom())
			}
		})
	}
}

func TestAutheliaCtx_ParseBody(t *testing.T) {
	type Example struct {
		A int `json:"123" valid:"required"`
	}

	type ExampleValidated struct {
		A int    `json:"123" valid:"required"`
		B string `json:"abc" valid:"required"`
	}

	testCases := []struct {
		name        string
		have        []byte
		expected    any
		destination any
		err         string
	}{
		{
			"ShouldHandleNil",
			nil,
			nil,
			&Example{},
			"unable to parse body: jsontext: unexpected EOF",
		},
		{
			"ShouldHandleBadBody",
			[]byte("{123}"),
			nil,
			&Example{},
			"unable to parse body: jsontext: object member name must be a string after offset 1",
		},
		{
			"ShouldHandleBadObject",
			[]byte(`{"123": 123}`),
			nil,
			&map[string]any{},
			"unable to validate body: function only accepts structs; got map",
		},
		{
			"ShouldRejectDuplicateNames",
			[]byte(`{"123": 123, "123": 456}`),
			nil,
			&Example{},
			`unable to parse body: jsontext: duplicate object member name "123"`,
		},
		{
			"ShouldRejectInvalidUTF8",
			[]byte("{\"123\": 123, \"abc\": \"\xff\"}"),
			nil,
			&ExampleValidated{},
			`unable to parse body: jsontext: invalid UTF-8 within "/abc" after offset 21`,
		},
		{
			"ShouldNotMatchNamesWithDifferentCase",
			[]byte(`{"123": 123, "ABC": "value"}`),
			nil,
			&ExampleValidated{},
			"unable to validate body: abc: non zero value required",
		},
		{
			"ShouldValidateNull",
			[]byte(`null`),
			nil,
			&Example{},
			"unable to validate body: 123: non zero value required",
		},
		{
			"ShouldHandleSuccess",
			[]byte(`{"123": 123}`),
			&Example{A: 123},
			&Example{},
			"",
		},
		{
			"ShouldHandleFailValidator",
			[]byte(`{}`),
			&ExampleValidated{},
			&ExampleValidated{},
			"unable to validate body: 123: non zero value required;abc: non zero value required",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			config := schema.Configuration{}
			providers := middlewares.NewProvidersBasic()

			middleware := middlewares.NewAutheliaCtx(ctx, config, providers)

			middleware.Request.SetBody(tc.have)

			err := middleware.ParseBody(tc.destination)

			if tc.err == "" {
				assert.NoError(t, err)
				assert.Equal(t, tc.expected, tc.destination)
			} else {
				assert.EqualError(t, err, tc.err)
			}
		})
	}
}

func TestAutheliaCtx_GetSessionProvider_Errors(t *testing.T) {
	testCases := []struct {
		name     string
		headers  map[string]string
		config   schema.Session
		expected string
		err      string
	}{
		{
			"ShouldHandleXForwardedError",
			map[string]string{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "a!@#*(&!@#(*uth.example.com",
			},
			schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			},
			"example.com",
			`unable to retrieve session cookie domain: invalid X-Forwarded-Host header value "a!@#*(&!@#(*uth.example.com"`,
		},
		{
			"ShouldHandleXOriginalErr",
			map[string]string{
				"X-Original-URL": "https://aut@#$*(&@#*($&@h.example.com",
			},
			schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			},
			"",
			`unable to retrieve session cookie domain: failed to parse X-Original-URL header: parse "https://aut@#$*(&@#*($&@h.example.com": net/url: invalid userinfo`,
		},
		{
			"ShouldHandleXOriginalUserinfo",
			map[string]string{
				"X-Original-URL": "https://other.example.net@auth.example.com/",
			},
			schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			},
			"",
			`unable to retrieve session cookie domain: invalid X-Original-URL header value "https://other.example.net@auth.example.com/"`,
		},
		{
			"ShouldHandleXForwardedUserinfo",
			map[string]string{
				fasthttp.HeaderXForwardedProto: "https",
				fasthttp.HeaderXForwardedHost:  "other.example.net@auth.example.com",
			},
			schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			},
			"",
			`unable to retrieve session cookie domain: invalid X-Forwarded-Host header value "other.example.net@auth.example.com"`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			config := schema.Configuration{
				Session: tc.config,
			}

			for k, v := range tc.headers {
				ctx.Request.Header.Set(k, v)
			}

			middleware := middlewares.NewAutheliaCtx(ctx, config, middlewares.NewProvidersBasic())

			actual, err := middleware.GetSessionProvider()

			if len(tc.err) == 0 {
				assert.NoError(t, err)
				assert.Equal(t, tc.expected, actual)
			} else {
				assert.EqualError(t, err, tc.err)
			}
		})
	}
}

func TestAutheliaCtx_GetCookieDomainSessionProvider(t *testing.T) {
	testCases := []struct {
		name   string
		domain string
		config *schema.Session
		err    string
	}{
		{
			"ShouldHandleEmptyString",
			"",
			nil,
			"unable to retrieve session cookie domain provider: no configured session cookie domain matches the domain ''",
		},
		{
			"ShouldHandleUnconfiguredProvider",
			"example.com",
			nil,
			"unable to retrieve session cookie domain provider: no session provider is configured",
		},
		{
			"ShouldHandleConfiguredProvider",
			"example.com",
			&schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			},
			"",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			config := schema.Configuration{}
			providers := middlewares.NewProvidersBasic()

			if tc.config != nil {
				var err error

				providers.Session, err = mocks.NewSessionProvider(&schema.Configuration{Session: *tc.config}, providers.Clock, providers.Random)
				require.NoError(t, err)
			}

			middleware := middlewares.NewAutheliaCtx(ctx, config, providers)

			actual, err := middleware.GetCookieDomainSessionProvider(tc.domain)

			if len(tc.err) == 0 {
				assert.NoError(t, err)
				assert.NotNil(t, actual)
			} else {
				assert.EqualError(t, err, tc.err)
			}
		})
	}
}

func TestAutheliaCtx_GetSessionProviderByTargetURI(t *testing.T) {
	testCases := []struct {
		name   string
		target string
		config *schema.Session
		err    string
	}{
		{
			"ShouldHandleUnmatchedDomain",
			"https://app.notexample.com",
			&schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			},
			"unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://app.notexample.com'",
		},
		{
			"ShouldRedactPasswordForUnmatchedDomain",
			"https://user:secret@app.notexample.com",
			&schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			},
			"unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://user:xxxxx@app.notexample.com'",
		},
		{
			"ShouldHandleUnconfiguredProvider",
			"https://app.example.com",
			nil,
			"unable to retrieve session cookie domain provider: no session provider is configured",
		},
		{
			"ShouldHandleConfiguredProvider",
			"https://app.example.com",
			&schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			},
			"",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			config := schema.Configuration{}
			providers := middlewares.NewProvidersBasic()

			if tc.config != nil {
				var err error

				providers.Session, err = mocks.NewSessionProvider(&schema.Configuration{Session: *tc.config}, providers.Clock, providers.Random)
				require.NoError(t, err)

				config.Session = *tc.config
			} else {
				config.Session = schema.Session{
					Cookies: []schema.SessionCookie{
						{
							Domain: "example.com",
						},
					},
				}
			}

			middleware := middlewares.NewAutheliaCtx(ctx, config, providers)

			target, err := url.ParseRequestURI(tc.target)
			require.NoError(t, err)

			actual, err := middleware.GetSessionProviderByTargetURI(target)

			if len(tc.err) == 0 {
				assert.NoError(t, err)
				assert.NotNil(t, actual)
			} else {
				assert.EqualError(t, err, tc.err)
				assert.Nil(t, actual)
			}
		})
	}
}

func TestShouldCallNextWithAutheliaCtx(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	ctx := &fasthttp.RequestCtx{}
	configuration := schema.Configuration{}
	providers := middlewares.NewProvidersBasic()

	providers.UserProvider = mocks.NewMockUserProvider(ctrl)
	sessionProvider, err := mocks.NewSessionProvider(&configuration, providers.Clock, providers.Random)
	require.NoError(t, err)

	providers.Session = sessionProvider

	nextCalled := false

	middleware := middlewares.NewBridgeBuilder(configuration, providers).Build()

	middleware(func(actx *middlewares.AutheliaCtx) {
		assert.Equal(t, ctx, actx.RequestCtx)

		nextCalled = true
	})(ctx)

	assert.True(t, nextCalled)
}

func TestShouldFallbackToNonXForwardedHeaders(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	mock.Ctx.Request.Header.Del(fasthttp.HeaderXForwardedProto)
	mock.Ctx.Request.Header.Del(fasthttp.HeaderXForwardedHost)

	defer mock.Close()

	mock.Ctx.Request.SetRequestURI("/2fa/one-time-password")
	mock.Ctx.Request.SetHost("auth.example.com:1234")

	assert.Equal(t, []byte("http"), mock.Ctx.XForwardedProto())
	assert.Equal(t, []byte("auth.example.com:1234"), mock.Ctx.GetXForwardedHost())
	assert.Equal(t, []byte("/2fa/one-time-password"), mock.Ctx.GetXForwardedURI())
}

func TestShouldOnlyFallbackToNonXForwardedHeadersWhenNil(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Request.Header.Del(fasthttp.HeaderXForwardedHost)

	mock.Ctx.Request.SetRequestURI("/2fa/one-time-password")
	mock.Ctx.Request.SetHost("localhost")
	mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "auth.example.com:1234")
	mock.Ctx.Request.Header.Set("X-Forwarded-URI", "/base/2fa/one-time-password")
	mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
	mock.Ctx.Request.Header.Set("X-Forwarded-Method", fasthttp.MethodGet)

	assert.Equal(t, []byte("https"), mock.Ctx.XForwardedProto())
	assert.Equal(t, []byte("auth.example.com:1234"), mock.Ctx.GetXForwardedHost())
	assert.Equal(t, []byte("/base/2fa/one-time-password"), mock.Ctx.GetXForwardedURI())
	assert.Equal(t, []byte(fasthttp.MethodGet), mock.Ctx.XForwardedMethod())
}

func TestShouldDetectXHR(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Request.Header.Set(fasthttp.HeaderXRequestedWith, "XMLHttpRequest")

	assert.True(t, mock.Ctx.IsXHR())
}

func TestShouldDetectNonXHR(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	assert.False(t, mock.Ctx.IsXHR())
}

func TestAutheliaCtx_IsNavigation(t *testing.T) {
	testCases := []struct {
		name     string
		headers  map[string]string
		expected bool
	}{
		{"ShouldDetectNavigateDocument", map[string]string{"Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document"}, true},
		{"ShouldDetectNavigateWithoutDest", map[string]string{"Sec-Fetch-Mode": "navigate"}, true},
		{"ShouldDetectNavigateOverXHRAndAccept", map[string]string{"Sec-Fetch-Mode": "navigate", "Accept": "application/json", "X-Requested-With": "XMLHttpRequest"}, true},
		{"ShouldNotDetectNavigateIFrame", map[string]string{"Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "iframe"}, false},
		{"ShouldNotDetectNavigateFrame", map[string]string{"Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "frame"}, false},
		{"ShouldNotDetectCORS", map[string]string{"Sec-Fetch-Mode": "cors", "Accept": "*/*"}, false},
		{"ShouldNotDetectNoCORS", map[string]string{"Sec-Fetch-Mode": "no-cors", "Accept": "text/html"}, false},
		{"ShouldNotDetectWebSocket", map[string]string{"Sec-Fetch-Mode": "websocket"}, false},
		{"ShouldFallbackToAcceptHTML", map[string]string{"Accept": "text/html"}, true},
		{"ShouldFallbackToAcceptWildcard", map[string]string{"Accept": "*/*"}, true},
		{"ShouldFallbackToXHR", map[string]string{"Accept": "text/html", "X-Requested-With": "XMLHttpRequest"}, false},
		{"ShouldFallbackToAcceptJSON", map[string]string{"Accept": "application/json"}, false},
		{"ShouldFallbackToNoHeaders", nil, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			for k, v := range tc.headers {
				mock.Ctx.Request.Header.Set(k, v)
			}

			assert.Equal(t, tc.expected, mock.Ctx.IsNavigation())
		})
	}
}

func TestAutheliaCtxMisc(t *testing.T) {
	ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, schema.Configuration{}, middlewares.NewProvidersBasic())

	assert.NotNil(t, ctx.GetConfiguration())
	assert.NotNil(t, ctx.GetProviders())
	assert.NotNil(t, ctx.GetLogger())
}

func TestShouldReturnCorrectSecondFactorMethods(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Configuration.DuoAPI.Disable = true

	assert.Equal(t, []string{model.SecondFactorMethodTOTP, model.SecondFactorMethodWebAuthn}, mock.Ctx.AvailableSecondFactorMethods())

	mock.Ctx.Configuration.DuoAPI.Disable = false

	assert.Equal(t, []string{model.SecondFactorMethodTOTP, model.SecondFactorMethodWebAuthn, model.SecondFactorMethodDuo}, mock.Ctx.AvailableSecondFactorMethods())

	mock.Ctx.Configuration.TOTP.Disable = true

	assert.Equal(t, []string{model.SecondFactorMethodWebAuthn, model.SecondFactorMethodDuo}, mock.Ctx.AvailableSecondFactorMethods())

	mock.Ctx.Configuration.WebAuthn.Disable = true

	assert.Equal(t, []string{model.SecondFactorMethodDuo}, mock.Ctx.AvailableSecondFactorMethods())

	mock.Ctx.Configuration.DuoAPI.Disable = true

	assert.Equal(t, []string{}, mock.Ctx.AvailableSecondFactorMethods())
}

func TestAutheliaCtx_SecondFactorMethodsWithRelyingParties(t *testing.T) {
	all := []string{model.SecondFactorMethodTOTP, model.SecondFactorMethodWebAuthn, model.SecondFactorMethodDuo}
	withoutWebAuthn := []string{model.SecondFactorMethodTOTP, model.SecondFactorMethodDuo}

	testCases := []struct {
		name       string
		host       string
		disable    bool
		configured []string
		available  []string
	}{
		{"ShouldIncludeWebAuthnOnRelyingPartyOrigin", "login.example.com:8080", false, all, all},
		{"ShouldIncludeWebAuthnOnlyInConfiguredOnUnlistedOrigin", "auth.example2.com", false, all, withoutWebAuthn},
		{"ShouldExcludeWebAuthnWhenDisabled", "login.example.com:8080", true, withoutWebAuthn, withoutWebAuthn},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Configuration.WebAuthn.Disable = tc.disable
			mock.Ctx.Configuration.WebAuthn.RelyingParties = map[string]schema.WebAuthnRelyingParty{
				"login.example.com": {Origins: []*url.URL{{Scheme: "https", Host: "login.example.com:8080"}}},
			}

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, tc.host)

			assert.Equal(t, tc.configured, mock.Ctx.ConfiguredSecondFactorMethods())
			assert.Equal(t, tc.available, mock.Ctx.AvailableSecondFactorMethods())
		})
	}
}

func TestAutheliaCtx_AvailableSecondFactorMethodsShouldExcludeWebAuthnWhenOriginInvalid(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "!@NJK#N!@#IKJ!@NJK")

	assert.Equal(t, []string{model.SecondFactorMethodTOTP, model.SecondFactorMethodDuo}, mock.Ctx.AvailableSecondFactorMethods())
	assert.Equal(t, []string{model.SecondFactorMethodTOTP, model.SecondFactorMethodWebAuthn, model.SecondFactorMethodDuo}, mock.Ctx.ConfiguredSecondFactorMethods())
}

func TestAutheliaCtx_QueryFuncs(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Request.SetHost("example.com")
	mock.Ctx.Request.SetRequestURI("/?rd=example&authelia_url=example2")

	assert.Equal(t, []byte("example"), mock.Ctx.QueryArgRedirect())
	assert.Equal(t, []byte("example2"), mock.Ctx.QueryArgAutheliaURL())
}

func TestAutheliaCtx_HeaderFuncs(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Request.Header.Set("X-Authelia-URL", "abc")
	mock.Ctx.Request.Header.Set("X-Original-Method", "cheese")

	assert.Equal(t, []byte("abc"), mock.Ctx.XAutheliaURL())
	assert.Equal(t, []byte("cheese"), mock.Ctx.XOriginalMethod())
}

func TestAutheliaCtx_SetStatusCodes(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	assert.Equal(t, 200, mock.Ctx.Response.StatusCode())

	mock.Ctx.ReplyBadRequest()

	assert.Equal(t, 400, mock.Ctx.Response.StatusCode())

	mock.Ctx.ReplyUnauthorized()

	assert.Equal(t, 401, mock.Ctx.Response.StatusCode())

	mock.Ctx.ReplyForbidden()

	assert.Equal(t, 403, mock.Ctx.Response.StatusCode())
}

func TestAutheliaCtx_GetTargetURICookieDomain(t *testing.T) {
	testCases := []struct {
		name     string
		have     *url.URL
		config   []schema.SessionCookie
		expected string
		secure   bool
	}{
		{
			"ShouldReturnEmptyNil",
			nil,
			[]schema.SessionCookie{},
			"",
			false,
		},
		{
			"ShouldReturnEmptyNoMatch",
			&url.URL{Scheme: "https", Host: "example.com"},
			[]schema.SessionCookie{},
			"",
			false,
		},
		{
			"ShouldReturnDomain",
			&url.URL{Scheme: "https", Host: "example.com"},
			[]schema.SessionCookie{
				{
					Domain:              "example.com",
					SessionCookieCommon: schema.SessionCookieCommon{},
				},
			},
			"example.com",
			true,
		},
		{
			"ShouldReturnDomain",
			&url.URL{Scheme: "http", Host: "example.com"},
			[]schema.SessionCookie{
				{
					Domain:              "example.com",
					SessionCookieCommon: schema.SessionCookieCommon{},
				},
			},
			"example.com",
			false,
		},
		{
			"ShouldReturnDomainSubdomainDifferentCase",
			&url.URL{Scheme: "https", Host: "Auth.Example.COM"},
			[]schema.SessionCookie{
				{
					Domain: "example.com",
				},
			},
			"example.com",
			true,
		},
		{
			"ShouldReturnDomainSubdomainWithPort",
			&url.URL{Scheme: "https", Host: "auth.example.com:8443"},
			[]schema.SessionCookie{
				{
					Domain: "example.com",
				},
			},
			"example.com",
			true,
		},
		{
			"ShouldReturnDomainIPv4",
			&url.URL{Scheme: "https", Host: "192.168.1.1:9091"},
			[]schema.SessionCookie{
				{
					Domain: "192.168.1.1",
				},
			},
			"192.168.1.1",
			true,
		},
		{
			"ShouldReturnDomainIPv6",
			&url.URL{Scheme: "https", Host: "[2001:db8::1]:8443"},
			[]schema.SessionCookie{
				{
					Domain: "2001:db8::1",
				},
			},
			"2001:db8::1",
			true,
		},
		{
			"ShouldReturnEmptyInvalidHostnameUnderscore",
			&url.URL{Scheme: "https", Host: "foo_bar.example.com"},
			[]schema.SessionCookie{
				{
					Domain: "example.com",
				},
			},
			"",
			false,
		},
		{
			"ShouldReturnEmptyInvalidHostnameEmptyLabel",
			&url.URL{Scheme: "https", Host: "auth..example.com"},
			[]schema.SessionCookie{
				{
					Domain: "example.com",
				},
			},
			"",
			false,
		},
		{
			"ShouldReturnEmptyInvalidHostnameLeadingPeriod",
			&url.URL{Scheme: "https", Host: ".example.com"},
			[]schema.SessionCookie{
				{
					Domain: "example.com",
				},
			},
			"",
			false,
		},
		{
			"ShouldReturnEmptyInvalidHostnameFullwidthSolidus",
			&url.URL{Scheme: "https", Host: "evil.com／.example.com"},
			[]schema.SessionCookie{
				{
					Domain: "example.com",
				},
			},
			"",
			false,
		},
		{
			"ShouldReturnEmptyInvalidHostnameAccountOfSymbol",
			&url.URL{Scheme: "https", Host: "evil.com℀.example.com"},
			[]schema.SessionCookie{
				{
					Domain: "example.com",
				},
			},
			"",
			false,
		},
		{
			"ShouldReturnEmptyInvalidHostnameLeadingHyphen",
			&url.URL{Scheme: "https", Host: "-auth.example.com"},
			[]schema.SessionCookie{
				{
					Domain: "example.com",
				},
			},
			"",
			false,
		},
		{
			"ShouldReturnEmptyInvalidHostnameLabelTooLong",
			&url.URL{Scheme: "https", Host: strings.Repeat("a", 64) + ".example.com"},
			[]schema.SessionCookie{
				{
					Domain: "example.com",
				},
			},
			"",
			false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Configuration.Session.Cookies = tc.config

			assert.Equal(t, tc.expected, mock.Ctx.GetCookieDomainFromTargetURI(tc.have))
			assert.Equal(t, tc.secure, mock.Ctx.IsSafeRedirectionTargetURI(tc.have))
		})
	}
}

func TestAutheliaCtx_GetDefaultRedirectionURL(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.example4.com/consent")

	assert.Nil(t, mock.Ctx.GetDefaultRedirectionURL())

	mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.example.com/consent")

	assert.Equal(t, &url.URL{Scheme: "https", Host: "www.example.com"}, mock.Ctx.GetDefaultRedirectionURL())

	mock2 := mocks.NewMockAutheliaCtx(t)
	defer mock2.Close()

	mock2.Ctx.Request.Header.Set("X-Original-URL", "https://auth.example2.com/consent")

	assert.Equal(t, &url.URL{Scheme: "https", Host: "www.example2.com"}, mock2.Ctx.GetDefaultRedirectionURL())
}

func TestAutheliaCtx_ReplyJSON(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	err := mock.Ctx.ReplyJSON(math.Inf(1), 0)
	assert.ErrorContains(t, err, "unable to marshal JSON body: json: ")
	assert.ErrorContains(t, err, "unsupported value: +Inf")

	assert.NoError(t, mock.Ctx.ReplyJSON(middlewares.OKResponse{Status: "OK", Data: map[string]any{"b": map[string]any(nil), "a": []string(nil)}}, 0))
	assert.Equal(t, `{"status":"OK","data":{"a":[],"b":null}}`, string(mock.Ctx.Response.Body()))

	assert.NoError(t, mock.Ctx.ReplyJSON(middlewares.OKResponse{Status: "OK", Data: map[string]any{}}, 0))
	assert.Equal(t, `{"status":"OK","data":{}}`, string(mock.Ctx.Response.Body()))

	assert.NoError(t, mock.Ctx.ReplyJSON(middlewares.OKResponse{Status: "OK"}, 0))
	assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
}

func TestAutheliaCtx_SetJSONBody(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	err := mock.Ctx.SetJSONBody(&handlers.StateResponse{
		Username:              "",
		AuthenticationLevel:   0,
		FactorKnowledge:       false,
		DefaultRedirectionURL: "",
	})

	assert.NoError(t, err)
	assert.Equal(t, []byte(middlewares.ContentTypeApplicationJSON), mock.Ctx.Response.Header.ContentType())
	assert.Equal(t, []byte(`{"status":"OK","data":{"username":"","authentication_level":0,"factor_knowledge":false,"password_change_required":false}}`), mock.Ctx.Response.Body())
}

func TestAutheliaCtx_Session(t *testing.T) {
	ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, schema.Configuration{}, middlewares.NewProvidersBasic())

	assert.EqualError(t, ctx.RegenerateSession(), "unable to regenerate user session: unable to retrieve session cookie domain: missing required X-Forwarded-Host header")
	assert.EqualError(t, ctx.DestroySession(), "unable to destroy user session: unable to retrieve session cookie domain: missing required X-Forwarded-Host header")
	assert.EqualError(t, ctx.SaveSession(&session.UserSession{}), "unable to save user session: unable to retrieve session cookie domain: missing required X-Forwarded-Host header")

	s, err := ctx.GetSession()
	assert.Equal(t, session.UserSession{}, s)
	assert.EqualError(t, err, "unable to retrieve session cookie domain: missing required X-Forwarded-Host header")
}

func TestAutheliaCtx_GetClockGetRandomGetUserAttributeResolver(t *testing.T) {
	ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, schema.Configuration{}, middlewares.Providers{})

	assert.Nil(t, ctx.Providers.Clock)
	assert.Nil(t, ctx.Providers.Random)
	assert.Nil(t, ctx.Providers.UserAttributeResolver)

	assert.NotNil(t, ctx.GetClock())
	assert.NotNil(t, ctx.GetRandom())

	assert.NotNil(t, ctx.Providers.Clock)
	assert.NotNil(t, ctx.Providers.Random)

	assert.Nil(t, ctx.GetProviderUserAttributeResolver())

	ctx.Providers.UserAttributeResolver = expression.NewUserAttributes(&schema.Configuration{})

	assert.NotNil(t, ctx.GetProviderUserAttributeResolver())
	assert.NotNil(t, ctx.Providers.UserAttributeResolver)
}

func TestAutheliaCtx_Value(t *testing.T) {
	ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, schema.Configuration{}, middlewares.Providers{})

	assert.Equal(t, ctx, ctx.Value(model.CtxKeyAutheliaCtx))
	assert.Nil(t, ctx.Value("test"))
}

func TestAutheliaCtx_GetWebAuthnProvider(t *testing.T) {
	ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, schema.Configuration{WebAuthn: schema.WebAuthn{Disable: true}}, middlewares.Providers{})

	provider, err := ctx.GetWebAuthnProvider()
	assert.Nil(t, provider)
	assert.EqualError(t, err, "webauthn is disabled")

	ctx = middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, schema.Configuration{}, middlewares.Providers{})

	provider, err = ctx.GetWebAuthnProvider()
	assert.Nil(t, provider)
	assert.EqualError(t, err, "error occurred determining the origin for the request: missing required X-Forwarded-Host header")

	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	provider, err = mock.Ctx.GetWebAuthnProvider()
	assert.NotNil(t, provider)
	assert.NoError(t, err)

	mock.Ctx.Configuration.WebAuthn.SelectionCriteria.Attachment = new(protocol.CrossPlatform)
	mock.Ctx.Configuration.WebAuthn.SelectionCriteria.Discoverability = protocol.ResidentKeyRequirementRequired

	provider, err = mock.Ctx.GetWebAuthnProvider()
	assert.NotNil(t, provider)
	assert.NoError(t, err)

	mock.Ctx.Configuration.WebAuthn.SelectionCriteria.Discoverability = protocol.ResidentKeyRequirementPreferred

	provider, err = mock.Ctx.GetWebAuthnProvider()
	assert.NotNil(t, provider)
	assert.NoError(t, err)

	mock.Ctx.Configuration.WebAuthn.Disable = true

	provider, err = mock.Ctx.GetWebAuthnProvider()
	assert.Nil(t, provider)
	assert.EqualError(t, err, "webauthn is disabled")

	mock.Ctx.Configuration.WebAuthn.Disable = false
}

func TestAutheliaCtx_GetWebAuthnProviderWithRelatedOrigins(t *testing.T) {
	testCases := []struct {
		name           string
		relatedOrigins map[string]schema.WebAuthnRelyingParty
		expectedErr    string
	}{
		{
			"ShouldSucceedWithMatchingRelatedOrigin",
			map[string]schema.WebAuthnRelyingParty{
				"login.example.com": {
					Origins: []*url.URL{
						{Scheme: "https", Host: "login.example.com:8080"},
						{Scheme: "http", Host: "auth.example.com"},
					},
				},
			},
			"",
		},
		{
			"ShouldFailWithNoMatchingRelatedOrigin",
			map[string]schema.WebAuthnRelyingParty{
				"other.com": {
					Origins: []*url.URL{
						{Scheme: "http", Host: "other.com"},
					},
				},
			},
			"error occurred finding the relying party: no related origin found for origin 'https://login.example.com:8080'",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Configuration.WebAuthn.RelyingParties = tc.relatedOrigins

			provider, err := mock.Ctx.GetWebAuthnProvider()

			if tc.expectedErr != "" {
				assert.Nil(t, provider)
				assert.EqualError(t, err, tc.expectedErr)
			} else {
				assert.NotNil(t, provider)
				assert.NoError(t, err)
			}
		})
	}
}

func TestAutheliaCtx_RecordAuthn(t *testing.T) {
	ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, schema.Configuration{}, middlewares.Providers{})

	assert.NotPanics(t, func() {
		ctx.RecordAuthn(true, true, "password")
	})

	var err error

	ctx.Providers.Metrics, err = metrics.NewPrometheus()

	require.NoError(t, err)

	assert.NotPanics(t, func() {
		ctx.RecordAuthn(true, true, "password")
	})
}

func TestPathParam(t *testing.T) {
	testCases := []struct {
		Name     string
		Value    any
		Expected string
		Err      string
	}{
		{Name: "ShouldReturnPlainValue", Value: "john", Expected: "john"},
		{Name: "ShouldDecodeEmail", Value: "john%40example.com", Expected: "john@example.com"},
		{Name: "ShouldDecodeSpace", Value: "my%20group", Expected: "my group"},
		{Name: "ShouldReturnEmptyWhenMissing", Value: nil, Expected: ""},
		{Name: "ShouldReturnEmptyWhenNotString", Value: 1, Expected: ""},
		{Name: "ShouldErrorOnBadEscape", Value: "jo%zzhn", Err: `invalid URL escape "%zz"`},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			if tc.Value != nil {
				mock.Ctx.SetUserValue("name", tc.Value)
			}

			actual, err := middlewares.PathParam(mock.Ctx, "name")

			if tc.Err != "" {
				assert.EqualError(t, err, tc.Err)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.Expected, actual)
		})
	}
}

func TestAutheliaCtx_EmitEvent(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	event := events.NewEvent(&events.DataBan{
		Type:       events.TypeSecurityBanApplied,
		Target:     "127.0.0.1",
		TargetType: events.TargetTypeIP,
	})

	mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Eq(event)).
		Times(1)

	mock.Ctx.EmitEvent(event)

	ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, schema.Configuration{}, middlewares.NewProvidersBasic())

	assert.NotPanics(t, func() {
		ctx.EmitEvent(event)
	})
}

func TestAutheliaCtx_NewNotification(t *testing.T) {
	recipients := []events.Recipient{{Email: "john@example.com", Username: "john"}}

	ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, schema.Configuration{}, middlewares.NewProvidersBasic())

	notification := ctx.NewNotification(fmt.Errorf("connection refused"), "Title", recipients, nil)

	assert.False(t, notification.Suppressed)
	assert.False(t, notification.Sent)
	assert.Equal(t, "connection refused", notification.Error)
	assert.Equal(t, recipients, notification.Recipients)

	ctx = middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, schema.Configuration{Notifier: schema.Notifier{Disable: true}}, middlewares.NewProvidersBasic())

	notification = ctx.NewNotification(nil, "Title", recipients, nil)

	assert.True(t, notification.Suppressed, "a disabled notifier must be recorded as suppressed")
	assert.False(t, notification.Sent)
	assert.Equal(t, recipients, notification.Recipients)
}
