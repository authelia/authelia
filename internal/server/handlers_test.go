// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/headers"
	"github.com/authelia/authelia/v4/internal/metrics"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/templates"
)

func TestHandleNotFound(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)

		_, _ = io.WriteString(w, "next called")
	})

	handler := handleNotFound(next)

	testCases := []struct {
		name               string
		path               string
		expectedStatusCode int
		expectNext         bool
	}{
		{"ShouldReturn404ForAPIPath", "/api", http.StatusNotFound, false},
		{"ShouldReturn404ForAPISubpath", "/api/something", http.StatusNotFound, false},
		{"ShouldReturn404ForWellKnown", "/.well-known", http.StatusNotFound, false},
		{"ShouldReturn404ForWellKnownSubpath", "/.well-known/openid-configuration", http.StatusNotFound, false},
		{"ShouldReturn404ForStatic", "/static", http.StatusNotFound, false},
		{"ShouldReturn404ForStaticSubpath", "/static/js/app.js", http.StatusNotFound, false},
		{"ShouldReturn404ForLocales", "/locales", http.StatusNotFound, false},
		{"ShouldReturn404ForLocalesSubpath", "/locales/en/translation.json", http.StatusNotFound, false},
		{"ShouldCallNextForRootPath", "/", http.StatusOK, true},
		{"ShouldCallNextForUnknownPath", "/other", http.StatusOK, true},
		{"ShouldReturn404ForUppercaseAPI", "/API", http.StatusNotFound, false},
		{"ShouldReturn404ForUncleanAPIPath", "//api//something", http.StatusNotFound, false},
		{"ShouldReturn404ForDotSegmentAPIPath", "/x/../api/something", http.StatusNotFound, false},
		{"ShouldReturn404ForDotSegmentAPIName", "/api/.", http.StatusNotFound, false},
		{"ShouldCallNextForDotSegmentOutOfAPI", "/api/..", http.StatusOK, true},
		{"ShouldCallNextForUncleanUnknownPath", "//other/./path", http.StatusOK, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w, r := newAssetRequest(http.MethodGet, "/", "")

			r.URL.Path = tc.path

			handler.ServeHTTP(w, r)

			assert.Equal(t, tc.expectedStatusCode, w.StatusCode())

			if tc.expectNext {
				assert.Equal(t, "next called", string(w.Body()))
			}
		})
	}
}

func TestHandleMethodNotAllowed(t *testing.T) {
	testCases := []struct {
		name string
	}{
		{"ShouldReturn405"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w, r := newAssetRequest(http.MethodDelete, "/", "")

			handleMethodNotAllowed(w, r)

			assert.Equal(t, http.StatusMethodNotAllowed, w.StatusCode())
			assert.Equal(t, "405 Method Not Allowed", string(w.Body()))
			assert.Equal(t, "text/plain; charset=utf-8", w.Header().Get(headers.ContentType))
		})
	}
}

func TestHandlerMainWithAuthzEndpoints(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	testCases := []struct {
		name  string
		authz map[string]schema.ServerEndpointsAuthz
	}{
		{
			"ShouldSucceedWithDefaultEndpoints",
			schema.DefaultServerConfiguration.Endpoints.Authz,
		},
		{
			"ShouldSucceedWithLegacyEndpoint",
			map[string]schema.ServerEndpointsAuthz{
				"legacy": {Implementation: schema.AuthzImplementationLegacy},
			},
		},
		{
			"ShouldSucceedWithExtAuthzEndpoint",
			map[string]schema.ServerEndpointsAuthz{
				"ext-authz": {Implementation: schema.AuthzImplementationExtAuthz},
			},
		},
		{
			"ShouldSucceedWithForwardAuthEndpoint",
			map[string]schema.ServerEndpointsAuthz{
				"forward-auth": {Implementation: schema.AuthzImplementationForwardAuth},
			},
		},
		{
			"ShouldSucceedWithAuthRequestEndpoint",
			map[string]schema.ServerEndpointsAuthz{
				"auth-request": {Implementation: schema.AuthzImplementationAuthRequest},
			},
		},
		{
			"ShouldSucceedWithNoAuthzEndpoints",
			nil,
		},
		{
			"ShouldSucceedWithMultipleEndpoints",
			map[string]schema.ServerEndpointsAuthz{
				"legacy":       {Implementation: schema.AuthzImplementationLegacy},
				"forward-auth": {Implementation: schema.AuthzImplementationForwardAuth},
				"ext-authz":    {Implementation: schema.AuthzImplementationExtAuthz},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.Configuration{
				Server: schema.Server{
					Address: schema.DefaultServerConfiguration.Address,
					Endpoints: schema.ServerEndpoints{
						Authz: tc.authz,
					},
				},
			}

			providers := middlewares.NewProvidersBasic()
			providers.Random = random.NewMathematical()
			providers.Templates = provider

			handler, err := handlerMain(config, providers)

			require.NoError(t, err)
			assert.NotNil(t, handler)
		})
	}
}

func TestHandlerMainWithOptionalFeatures(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	testCases := []struct {
		name    string
		config  func() *schema.Configuration
		setOIDC bool
	}{
		{
			"ShouldSucceedWithPasskeyLogin",
			func() *schema.Configuration {
				return &schema.Configuration{
					Server: schema.Server{
						Address:   schema.DefaultServerConfiguration.Address,
						Endpoints: schema.DefaultServerConfiguration.Endpoints,
					},
					WebAuthn: schema.WebAuthn{
						EnablePasskeyLogin: true,
					},
				}
			},
			false,
		},
		{
			"ShouldSucceedWithPprof",
			func() *schema.Configuration {
				return &schema.Configuration{
					Server: schema.Server{
						Address: schema.DefaultServerConfiguration.Address,
						Endpoints: schema.ServerEndpoints{
							EnablePprof: true,
							Authz:       schema.DefaultServerConfiguration.Endpoints.Authz,
						},
					},
				}
			},
			false,
		},
		{
			"ShouldSucceedWithExpvars",
			func() *schema.Configuration {
				return &schema.Configuration{
					Server: schema.Server{
						Address: schema.DefaultServerConfiguration.Address,
						Endpoints: schema.ServerEndpoints{
							EnableExpvars: true,
							Authz:         schema.DefaultServerConfiguration.Endpoints.Authz,
						},
					},
				}
			},
			false,
		},
		{
			"ShouldSucceedWithOpenIDConnect",
			func() *schema.Configuration {
				return &schema.Configuration{
					Server: schema.Server{
						Address:   schema.DefaultServerConfiguration.Address,
						Endpoints: schema.DefaultServerConfiguration.Endpoints,
					},
					IdentityProviders: schema.IdentityProviders{
						OIDC: &schema.IdentityProvidersOpenIDConnect{},
					},
				}
			},
			true,
		},
		{
			"ShouldSucceedWithAllFeatures",
			func() *schema.Configuration {
				return &schema.Configuration{
					Server: schema.Server{
						Address: schema.DefaultServerConfiguration.Address,
						Endpoints: schema.ServerEndpoints{
							EnablePprof:   true,
							EnableExpvars: true,
							Authz:         schema.DefaultServerConfiguration.Endpoints.Authz,
						},
					},
					WebAuthn: schema.WebAuthn{
						EnablePasskeyLogin: true,
					},
					IdentityProviders: schema.IdentityProviders{
						OIDC: &schema.IdentityProvidersOpenIDConnect{},
					},
				}
			},
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := tc.config()

			providers := middlewares.NewProvidersBasic()
			providers.Random = random.NewMathematical()
			providers.Templates = provider

			if tc.setOIDC {
				providers.OpenIDConnect = oidc.NewOpenIDConnectProvider(config, nil, provider)
			}

			handler, err := handlerMain(config, providers)

			require.NoError(t, err)
			assert.NotNil(t, handler)
		})
	}
}

func TestHandlerMainExternalIdentityLinkRoutes(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	config := &schema.Configuration{
		Server: schema.Server{
			Address:   schema.DefaultServerConfiguration.Address,
			Endpoints: schema.DefaultServerConfiguration.Endpoints,
		},
		Session: schema.Session{
			Cookies: []schema.SessionCookie{
				{
					SessionCookieCommon: schema.SessionCookieCommon{
						Name:       "authelia_session",
						RememberMe: schema.DefaultSessionConfiguration.RememberMe,
						Expiration: schema.DefaultSessionConfiguration.Expiration,
					},
					Domain:                "example.com",
					DefaultRedirectionURL: &url.URL{Scheme: "https", Host: "www.example.com"},
					AutheliaURL:           &url.URL{Scheme: "https", Host: "login.example.com"},
				},
			},
		},
		AuthenticationBackend: schema.AuthenticationBackend{
			ExternalIdentity: &schema.AuthenticationBackendExternalIdentity{
				Providers: []schema.AuthenticationBackendExternalIdentityProvider{
					{ID: "example", Name: "Example", Issuer: "https://op.example.com"},
				},
			},
		},
	}

	providers := middlewares.NewProvidersBasic()
	providers.Random = random.NewMathematical()
	providers.Templates = provider
	providers.Clock = clock.New()

	providers.Session, err = mocks.NewSessionProvider(config, providers.Clock, providers.Random)
	require.NoError(t, err)

	handler, err := handlerMain(config, providers)

	require.NoError(t, err)
	require.NotNil(t, handler)

	testCases := []struct {
		Name                 string
		Method               string
		Path                 string
		ExpectedStatusCode   int
		ExpectedContentType  string
		ExpectedBodyContains string
	}{
		{
			"ShouldRoutePendingDeclineToThePlainFirstFactorMiddleware",
			http.MethodDelete,
			"/api/user/identity/link/pending",
			http.StatusForbidden,
			"text/plain; charset=utf-8",
			"403 Forbidden",
		},
		{
			"ShouldRouteIDDeleteToTheElevatedMiddleware",
			http.MethodDelete,
			"/api/user/identity/link/123",
			http.StatusForbidden,
			"application/json; charset=utf-8",
			`"first_factor":true`,
		},
		{
			"ShouldRouteAcceptToTheElevatedMiddleware",
			http.MethodPut,
			"/api/user/identity/link",
			http.StatusForbidden,
			"application/json; charset=utf-8",
			`"first_factor":true`,
		},
		{
			"ShouldRouteLinksListToThePlainFirstFactorMiddleware",
			http.MethodGet,
			"/api/user/identity/links",
			http.StatusForbidden,
			"text/plain; charset=utf-8",
			"403 Forbidden",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			w, r := newAssetRequest(tc.Method, tc.Path, "")
			r.Host = "login.example.com"

			handler.ServeHTTP(w, r)

			assert.Equal(t, tc.ExpectedStatusCode, w.StatusCode())
			assert.Equal(t, tc.ExpectedContentType, w.Header().Get(headers.ContentType))
			assert.Contains(t, string(w.Body()), tc.ExpectedBodyContains)
		})
	}
}

func TestRouterLocalePatterns(t *testing.T) {
	r := chi.NewRouter()

	r.Get("/locales/{language:[a-z]{1,3}}-{variant:[a-zA-Z0-9-]+}/{namespace:[a-z]+}.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test-Route", chi.URLParam(r, "language")+"|"+chi.URLParam(r, "variant")+"|"+chi.URLParam(r, "namespace"))
	})

	r.Get("/locales/{language:[a-z]{1,3}}/{namespace:[a-z]+}.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test-Route", chi.URLParam(r, "language")+"||"+chi.URLParam(r, "namespace"))
	})

	testCases := []struct {
		name     string
		path     string
		expected int
		body     string
	}{
		{"ShouldMatchLanguage", "/locales/en/portal.json", http.StatusOK, "en||portal"},
		{"ShouldMatchLanguageAndVariant", "/locales/en-US/portal.json", http.StatusOK, "en|US|portal"},
		{"ShouldMatchLanguageAndMultipartVariant", "/locales/zh-Hant-TW/portal.json", http.StatusOK, "zh|Hant-TW|portal"},
		{"ShouldNotMatchUppercaseLanguage", "/locales/EN/portal.json", http.StatusNotFound, ""},
		{"ShouldNotMatchLongLanguage", "/locales/abcd/portal.json", http.StatusNotFound, ""},
		{"ShouldNotMatchUppercaseNamespace", "/locales/en/Portal.json", http.StatusNotFound, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()

			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))

			assert.Equal(t, tc.expected, w.Code)

			assert.Equal(t, tc.body, w.Header().Get("X-Test-Route"))
		})
	}
}

func TestRouter(t *testing.T) {
	r := newRouter()

	handler := func(name string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Test-Route", name+"|"+r.Method+"|"+chi.URLParam(r, "*"))
		})
	}

	r.Method(http.MethodGet, "/a", handler("a"))
	r.Method(http.MethodHead, "/a", handler("a"))
	r.Method(http.MethodPost, "/b", handler("b"))
	r.Method(http.MethodOptions, "/c", handler("c"))
	r.Method(http.MethodGet, "/c", handler("c"))
	r.Method(http.MethodGet, "/static/*", handler("static"))
	r.Method(http.MethodGet, "/", handler("root"))
	r.Method(http.MethodGet, "/d/", handler("d"))
	r.Any("/any", handler("any"))
	r.Any("/any/*", handler("any"))
	r.Method(http.MethodGet, "/n/{id}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test-Route", "n|"+r.Method+"|"+chi.URLParam(r, "id"))
	}))

	notFound := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)

		_, _ = io.WriteString(w, "not found")
	})

	r.NotFound(notFound)
	r.MethodNotAllowed(r.handleMethodNotAllowed(notFound, http.HandlerFunc(handleMethodNotAllowed)))

	handler2 := middlewares.Buffer(redirectTrailingSlash(r)(r))

	testCases := []struct {
		name     string
		method   string
		target   string
		status   int
		body     string
		allow    string
		location string
	}{
		{"ShouldRouteGET", http.MethodGet, "/a", http.StatusOK, "a|GET|", "", ""},
		{"ShouldRouteHEAD", http.MethodHead, "/a", http.StatusOK, "", "", ""},
		{"ShouldReply405", http.MethodDelete, "/a", http.StatusMethodNotAllowed, "405 Method Not Allowed", "GET, HEAD, OPTIONS", ""},
		{"ShouldReply405ForUnknownMethod", "PROPFIND", "/a", http.StatusMethodNotAllowed, "405 Method Not Allowed", "GET, HEAD, OPTIONS", ""},
		{"ShouldReplyOPTIONS", http.MethodOptions, "/a", http.StatusOK, "", "GET, HEAD, OPTIONS", ""},
		{"ShouldReplyOPTIONSForPOSTRoute", http.MethodOptions, "/b", http.StatusOK, "", "OPTIONS, POST", ""},
		{"ShouldRouteExplicitOPTIONS", http.MethodOptions, "/c", http.StatusOK, "c|OPTIONS|", "", ""},
		{"ShouldReplyNotFound", http.MethodGet, "/x", http.StatusNotFound, "not found", "", ""},
		{"ShouldRedirectMissingSlash", http.MethodGet, "/d", http.StatusMovedPermanently, "", "", "http://example.com/d/"},
		{"ShouldReplyNotFoundForOPTIONS", http.MethodOptions, "/x", http.StatusNotFound, "not found", "", ""},
		{"ShouldReplyNotFoundForUnknownMethod", "PROPFIND", "/x", http.StatusNotFound, "not found", "", ""},
		{"ShouldRouteAny", http.MethodDelete, "/any", http.StatusOK, "any|DELETE|", "", ""},
		{"ShouldRouteAnyWithUnknownMethod", "PROPFIND", "/any", http.StatusOK, "any|PROPFIND|", "", ""},
		{"ShouldRouteAnyCatchAllWithUnknownMethod", "PROPFIND", "/any/x/y", http.StatusOK, "any|PROPFIND|x/y", "", ""},
		{"ShouldRouteCatchAll", http.MethodGet, "/static/x/y", http.StatusOK, "static|GET|x/y", "", ""},
		{"ShouldRouteEmptyCatchAll", http.MethodGet, "/static/", http.StatusOK, "static|GET|", "", ""},
		{"ShouldRedirectTrailingSlashGET", http.MethodGet, "/a/?x=1", http.StatusMovedPermanently, "", "", "http://example.com/a?x=1"},
		{"ShouldRedirectTrailingSlashHEAD", http.MethodHead, "/a/", http.StatusPermanentRedirect, "", "", "http://example.com/a"},
		{"ShouldRedirectTrailingSlashPOST", http.MethodPost, "/b/", http.StatusPermanentRedirect, "", "", "http://example.com/b"},
		{"ShouldRedirectMissingSlashToCatchAll", http.MethodGet, "/static", http.StatusMovedPermanently, "", "", "http://example.com/static/"},
		{"ShouldRedirectEmptyCatchAllToAny", http.MethodGet, "/any/", http.StatusMovedPermanently, "", "", "http://example.com/any"},
		{"ShouldRedirectEmptyCatchAllToAnyWithUnknownMethod", "PROPFIND", "/any/", http.StatusPermanentRedirect, "", "", "http://example.com/any"},
		{"ShouldNotRedirectWhenMethodDoesNotMatch", http.MethodPost, "/a/", http.StatusNotFound, "not found", "", ""},
		{"ShouldNotRedirectUnknownMethodToNonAnyRoute", "PROPFIND", "/a/", http.StatusNotFound, "not found", "", ""},
		{"ShouldNotRedirectOPTIONSWithoutRoute", http.MethodOptions, "/a/", http.StatusNotFound, "not found", "", ""},
		{"ShouldNotRedirectDuplicateSlashes", http.MethodGet, "//a/", http.StatusNotFound, "not found", "", ""},
		{"ShouldNotRedirectDuplicateTrailingSlashes", http.MethodGet, "/static//", http.StatusOK, "static|GET|/", "", ""},
		{"ShouldNotRedirectRootDuplicateSlashes", http.MethodGet, "//", http.StatusNotFound, "not found", "", ""},
		{"ShouldNotRedirectDuplicateTrailingSlashesToRoute", http.MethodGet, "/d//", http.StatusNotFound, "not found", "", ""},
		{"ShouldNotRouteDuplicateSlashes", http.MethodGet, "/static//x", http.StatusOK, "static|GET|/x", "", ""},
		{"ShouldNotDecodeCatchAll", http.MethodGet, "/static/x%20y/z", http.StatusOK, "static|GET|x%20y/z", "", ""},
		{"ShouldNotDecodeCatchAllQuestionMark", http.MethodGet, "/static//public%3F/../../admin", http.StatusOK, "static|GET|/public%3F/../../admin", "", ""},
		{"ShouldNotDecodeCatchAllHash", http.MethodGet, "/static//public%23/../../admin", http.StatusOK, "static|GET|/public%23/../../admin", "", ""},
		{"ShouldNotDecodeCatchAllPercent", http.MethodGet, "/static/p%2520q", http.StatusOK, "static|GET|p%2520q", "", ""},
		{"ShouldNotDecodeAnyCatchAllWithUnknownMethod", "PROPFIND", "/any/x%3Fy", http.StatusOK, "any|PROPFIND|x%3Fy", "", ""},
		{"ShouldNotDecodeNamedParam", http.MethodGet, "/n/a%20b", http.StatusOK, "n|GET|a%20b", "", ""},
		{"ShouldNotDecodeNamedParamQuestionMark", http.MethodGet, "/n/a%3Fb", http.StatusOK, "n|GET|a%3Fb", "", ""},
		{"ShouldNotDecodeNamedParamSlash", http.MethodGet, "/n/a%2Fb", http.StatusOK, "n|GET|a%2Fb", "", ""},
		{"ShouldRedirectTrailingSlashEscaped", http.MethodGet, "/n/a%20b/", http.StatusMovedPermanently, "", "", "http://example.com/n/a%20b"},
		{"ShouldReply405Escaped", http.MethodPost, "/n/a%20b", http.StatusMethodNotAllowed, "405 Method Not Allowed", "GET, OPTIONS", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()

			handler2.ServeHTTP(w, httptest.NewRequest(tc.method, tc.target, nil))

			assert.Equal(t, tc.status, w.Code)

			if strings.Contains(tc.body, "|") {
				assert.Equal(t, tc.body, w.Header().Get("X-Test-Route"))
				assert.Empty(t, w.Body.String())
			} else {
				assert.Equal(t, tc.body, w.Body.String())
			}

			assert.Equal(t, tc.allow, w.Header().Get(headers.Allow))
			assert.Equal(t, tc.location, w.Header().Get(headers.Location))
		})
	}
}

func TestRedirectTrailingSlashShouldIncludeBasePath(t *testing.T) {
	r := newRouter()

	r.Method(http.MethodGet, "/api/health", http.NotFoundHandler())

	handler := middlewares.Buffer(middlewares.StripPath("/authelia")(redirectTrailingSlash(r)(r)))

	testCases := []struct {
		name     string
		target   string
		tls      bool
		location string
	}{
		{"ShouldIncludeBasePath", "/authelia/api/health/", false, "http://example.com/authelia/api/health"},
		{"ShouldIncludeBasePathAndQuery", "/authelia/api/health/?a=b&c", false, "http://example.com/authelia/api/health?a=b&c"},
		{"ShouldUseHTTPSForTLS", "/authelia/api/health/", true, "https://example.com/authelia/api/health"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)

			if !tc.tls {
				req.TLS = nil
			} else {
				req = httptest.NewRequest(http.MethodGet, "https://example.com"+tc.target, nil)
			}

			w := httptest.NewRecorder()

			handler.ServeHTTP(w, req)

			assert.Equal(t, http.StatusMovedPermanently, w.Code)
			assert.Equal(t, tc.location, w.Header().Get(headers.Location))
		})
	}
}

func TestNormalizePath(t *testing.T) {
	testCases := []struct {
		have, expected string
	}{
		{"", "/"},
		{"/", "/"},
		{"//", "/"},
		{"/api//health", "/api/health"},
		{"/api//health/", "/api/health/"},
		{"/api/./health", "/api/health"},
		{"/x/../api/health", "/api/health"},
		{"/../api/health", "/api/health"},
		{"/api/health/.", "/api/health"},
		{"/api/health/..", "/api"},
	}

	for _, tc := range testCases {
		t.Run(tc.have, func(t *testing.T) {
			assert.Equal(t, tc.expected, normalizePath(tc.have))
		})
	}
}

func TestHandlerMetrics(t *testing.T) {
	provider, err := metrics.NewPrometheus()
	require.NoError(t, err)

	handler := handlerMetrics(provider, "/metrics")

	testCases := []struct {
		name     string
		method   string
		target   string
		status   int
		body     string
		allow    string
		location string
	}{
		{"ShouldReplyMetrics", http.MethodGet, "/metrics", http.StatusOK, "", "", ""},
		{"ShouldReply405ForHEAD", http.MethodHead, "/metrics", http.StatusMethodNotAllowed, "", "", ""},
		{"ShouldReply405ForPOST", http.MethodPost, "/metrics", http.StatusMethodNotAllowed, "405 Method Not Allowed", "", ""},
		{"ShouldReply405ForUnknownMethod", "PROPFIND", "/metrics", http.StatusMethodNotAllowed, "405 Method Not Allowed", "", ""},
		{"ShouldReplyOPTIONS", http.MethodOptions, "/metrics", http.StatusOK, "", "GET, OPTIONS", ""},
		{"ShouldReply404", http.MethodGet, "/x", http.StatusNotFound, "404 Not Found", "", ""},
		{"ShouldRedirectTrailingSlash", http.MethodGet, "/metrics/?a=b", http.StatusMovedPermanently, "", "", "http://example.com/metrics?a=b"},
		{"ShouldRedirectCase", http.MethodGet, "/Metrics", http.StatusMovedPermanently, "", "", "http://example.com/metrics"},
		{"ShouldRedirectCaseAndTrailingSlash", http.MethodGet, "/METRICS/", http.StatusMovedPermanently, "", "", "http://example.com/metrics"},
		{"ShouldRedirectDuplicateSlashes", http.MethodGet, "//metrics", http.StatusMovedPermanently, "", "", "http://example.com/metrics"},
		{"ShouldRedirectDuplicateTrailingSlashes", http.MethodGet, "/metrics//", http.StatusMovedPermanently, "", "", "http://example.com/metrics"},
		{"ShouldRedirectDotSegment", http.MethodGet, "/metrics/.", http.StatusMovedPermanently, "", "", "http://example.com/metrics"},
		{"ShouldNotRedirectCaseForPOST", http.MethodPost, "/Metrics", http.StatusNotFound, "404 Not Found", "", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()

			handler.ServeHTTP(w, httptest.NewRequest(tc.method, tc.target, nil))

			assert.Equal(t, tc.status, w.Code)

			if tc.body != "" {
				assert.Equal(t, tc.body, w.Body.String())
			}

			assert.Equal(t, tc.allow, w.Header().Get(headers.Allow))
			assert.Equal(t, tc.location, w.Header().Get(headers.Location))
		})
	}
}

func TestHandlerMainShouldLogRequestsAfterTrustedProxiesAndStripPath(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	_, network, err := net.ParseCIDR("10.0.0.0/8")
	require.NoError(t, err)

	config := &schema.Configuration{
		Server: schema.Server{
			Address:   &schema.AddressTCP{Address: schema.NewAddressFromNetworkPathValues(schema.AddressSchemeTCP, "127.0.0.1", 9091, "/authelia")},
			Endpoints: schema.DefaultServerConfiguration.Endpoints,
			Headers: schema.ServerHeaders{
				TrustedProxies: schema.ServerHeadersTrustedProxies{Enable: true, Networks: []*net.IPNet{network}},
			},
		},
	}

	providers := middlewares.NewProvidersBasic()
	providers.Random = random.NewMathematical()
	providers.Templates = provider

	handler, err := handlerMain(config, providers)
	require.NoError(t, err)

	level := logrus.StandardLogger().GetLevel()
	hooks := logrus.StandardLogger().ReplaceHooks(make(logrus.LevelHooks))

	t.Cleanup(func() {
		logrus.StandardLogger().SetLevel(level)
		logrus.StandardLogger().ReplaceHooks(hooks)
	})

	logrus.StandardLogger().SetLevel(logrus.TraceLevel)

	hook := test.NewGlobal()

	r := httptest.NewRequest(http.MethodGet, "/authelia/api/health", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set(headers.XForwardedFor, "192.0.2.10")

	w := httptest.NewRecorder()

	handler.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)

	var entries []*logrus.Entry

	for _, entry := range hook.AllEntries() {
		if entry.Message == "Request hit" || strings.HasPrefix(entry.Message, "Replied (status=") {
			entries = append(entries, entry)
		}
	}

	require.Len(t, entries, 2)

	for _, entry := range entries {
		assert.Equal(t, "/api/health", entry.Data["path"])
		assert.Equal(t, "/authelia/api/health", entry.Data["path_raw"])
		assert.Equal(t, "127.0.0.1", entry.Data["remote_ip"])
	}
}

type recordRequestFake struct {
	metrics.Provider

	statusCodes []string
}

func (r *recordRequestFake) RecordRequest(statusCode, _ string, _ time.Duration) {
	r.statusCodes = append(r.statusCodes, statusCode)
}

func TestHandlerMainShouldLogAndRecordRequestEntityTooLarge(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	config := &schema.Configuration{
		Server: schema.Server{
			Address:   &schema.AddressTCP{Address: schema.NewAddressFromNetworkPathValues(schema.AddressSchemeTCP, "127.0.0.1", 9091, "/authelia")},
			Endpoints: schema.DefaultServerConfiguration.Endpoints,
			Limits:    schema.ServerLimits{RequestBody: 10},
		},
	}

	recorder := &recordRequestFake{}

	providers := middlewares.NewProvidersBasic()
	providers.Random = random.NewMathematical()
	providers.Templates = provider
	providers.Metrics = recorder

	handler, err := handlerMain(config, providers)
	require.NoError(t, err)

	level := logrus.StandardLogger().GetLevel()
	hooks := logrus.StandardLogger().ReplaceHooks(make(logrus.LevelHooks))

	t.Cleanup(func() {
		logrus.StandardLogger().SetLevel(level)
		logrus.StandardLogger().ReplaceHooks(hooks)
	})

	logrus.StandardLogger().SetLevel(logrus.TraceLevel)

	hook := test.NewGlobal()

	r := httptest.NewRequest(http.MethodPost, "/authelia/api/firstfactor", strings.NewReader(strings.Repeat("a", 11)))
	r.RemoteAddr = "127.0.0.1:1234"

	w := httptest.NewRecorder()

	handler.ServeHTTP(w, r)

	assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)

	var messages []string

	for _, entry := range hook.AllEntries() {
		if entry.Message == "Request hit" || strings.HasPrefix(entry.Message, "Replied (status=") {
			messages = append(messages, entry.Message)

			assert.Equal(t, "/api/firstfactor", entry.Data["path"])
		}
	}

	assert.Equal(t, []string{"Request hit", "Replied (status=413)"}, messages)
	assert.Equal(t, []string{"413"}, recorder.statusCodes)
}

func TestRegisterOpenIDConnectRoutesShouldLimitConsentRequestBody(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	config := &schema.Configuration{
		Server: schema.Server{
			Address:   schema.DefaultServerConfiguration.Address,
			Endpoints: schema.DefaultServerConfiguration.Endpoints,
		},
		IdentityProviders: schema.IdentityProviders{
			OIDC: &schema.IdentityProvidersOpenIDConnect{},
		},
	}

	providers := middlewares.NewProvidersBasic()
	providers.Random = random.NewMathematical()
	providers.Templates = provider
	providers.OpenIDConnect = oidc.NewOpenIDConnectProvider(config, nil, provider)

	r := chi.NewRouter()

	RegisterOpenIDConnectRoutes(r, config, providers)

	for _, target := range []string{oidc.EndpointPathConsent, oidc.EndpointPathConsentUserCode} {
		t.Run(target, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(strings.Repeat("a", 70000)))
			req.Header.Set(headers.ContentType, "application/json")
			req.Header.Set(headers.Accept, "application/json")

			w := httptest.NewRecorder()

			middlewares.Buffer(r).ServeHTTP(w, req)

			assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
		})
	}
}

func TestHandlerMainShouldReplyRequestEntityTooLargeOnChunkedOpenIDConnectTokenOverrun(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	config := &schema.Configuration{
		Server: schema.Server{
			Address:   schema.DefaultServerConfiguration.Address,
			Endpoints: schema.DefaultServerConfiguration.Endpoints,
			Limits:    schema.DefaultServerConfiguration.Limits,
		},
		Session: schema.Session{
			Cookies: []schema.SessionCookie{{Domain: "example.com"}},
		},
		IdentityProviders: schema.IdentityProviders{
			OIDC: &schema.IdentityProvidersOpenIDConnect{},
		},
	}

	providers := middlewares.NewProvidersBasic()
	providers.Random = random.NewMathematical()
	providers.Templates = provider
	providers.OpenIDConnect = oidc.NewOpenIDConnectProvider(config, nil, provider)

	handler, err := handlerMain(config, providers)
	require.NoError(t, err)

	server := httptest.NewServer(handler)

	defer server.Close()

	req, err := http.NewRequest(http.MethodPost, server.URL+oidc.EndpointPathToken, io.NopCloser(strings.NewReader("grant_type="+strings.Repeat("a", 4194304))))
	require.NoError(t, err)

	req.ContentLength = -1
	req.Header.Set(headers.ContentType, "application/x-www-form-urlencoded")
	req.Header.Set(headers.Accept, "application/json")
	req.Header.Set(headers.XForwardedProto, "https")
	req.Header.Set(headers.XForwardedHost, "login.example.com")

	res, err := server.Client().Do(req)
	require.NoError(t, err)

	defer res.Body.Close()

	assert.Equal(t, http.StatusRequestEntityTooLarge, res.StatusCode)
}
