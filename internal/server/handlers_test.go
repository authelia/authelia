// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/templates"
)

func TestHandleError(t *testing.T) {
	handler := handleError("server", schema.ServerHeadersTrustedProxies{})

	testCases := []struct {
		name               string
		err                error
		xff                string
		isTLS              bool
		expectedStatusCode int
	}{
		{
			"ShouldHandleSmallBufferError",
			&fasthttp.ErrSmallBuffer{},
			"",
			false,
			fasthttp.StatusRequestHeaderFieldsTooLarge,
		},
		{
			"ShouldHandleNetOpErrorTimeout",
			&net.OpError{Op: "read", Err: &timeoutError{}},
			"",
			false,
			fasthttp.StatusRequestTimeout,
		},
		{
			"ShouldHandleNetOpErrorNonTimeout",
			&net.OpError{Op: "read", Err: fmt.Errorf("connection reset")},
			"",
			false,
			fasthttp.StatusBadRequest,
		},
		{
			"ShouldHandleGenericError",
			fmt.Errorf("some unknown error"),
			"",
			false,
			fasthttp.StatusBadRequest,
		},
		{
			"ShouldHandleTLSHandshakeOnPlainText",
			fmt.Errorf(`error when reading request headers: contents: \x16\x03\x03`),
			"",
			false,
			fasthttp.StatusBadRequest,
		},
		{
			"ShouldHandleGenericErrorWithXFF",
			fmt.Errorf("some error"),
			"10.0.0.1, 192.168.1.1",
			false,
			fasthttp.StatusBadRequest,
		},
		{
			"ShouldHandleGenericErrorOnTLS",
			fmt.Errorf("some error"),
			"",
			true,
			fasthttp.StatusBadRequest,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				ctx fasthttp.RequestCtx
				req fasthttp.Request
			)

			if tc.xff != "" {
				req.Header.Set(fasthttp.HeaderXForwardedFor, tc.xff)
			}

			ctx.Init(&req, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}, nil)

			if tc.isTLS {
				ctx.Request.SetRequestURI("https://example.com/")
			}

			handler(&ctx, tc.err)

			assert.Equal(t, tc.expectedStatusCode, ctx.Response.StatusCode())
		})
	}
}

func TestHandleErrorShouldRedactMobileCredentialPaths(t *testing.T) {
	logger := logging.Logger()

	hooks := logrus.LevelHooks{}

	for level, h := range logger.Hooks {
		hooks[level] = append(hooks[level], h...)
	}

	hook := logtest.NewLocal(logger)

	t.Cleanup(func() { logger.ReplaceHooks(hooks) })

	handler := handleError("server", schema.ServerHeadersTrustedProxies{})

	testCases := []struct {
		name     string
		path     string
		expected string
	}{
		{"ShouldRedactChallenge", "/api/secondfactor/app/challenge/secretpullid", "/api/secondfactor/app/challenge/{redacted}"},
		{"ShouldRedactUnderBasePath", "/auth/api/register/app/secretcode", "/auth/api/register/app/{redacted}"},
		{"ShouldNotRedactOtherPaths", "/api/health", "/api/health"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			hook.Reset()

			var (
				ctx fasthttp.RequestCtx
				req fasthttp.Request
			)

			req.SetRequestURI(tc.path)

			ctx.Init(&req, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}, nil)

			handler(&ctx, fmt.Errorf("some error"))

			entry := hook.LastEntry()
			require.NotNil(t, entry)
			assert.Equal(t, tc.expected, entry.Data[logging.FieldPath])
		})
	}
}

func TestHandleNotFound(t *testing.T) {
	next := func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(fasthttp.StatusOK)
		ctx.SetBodyString("next called")
	}

	handler := handleNotFound(next)

	testCases := []struct {
		name               string
		path               string
		expectedStatusCode int
		expectNext         bool
	}{
		{"ShouldReturn404ForAPIPath", "/api", fasthttp.StatusNotFound, false},
		{"ShouldReturn404ForAPISubpath", "/api/something", fasthttp.StatusNotFound, false},
		{"ShouldReturn404ForWellKnown", "/.well-known", fasthttp.StatusNotFound, false},
		{"ShouldReturn404ForWellKnownSubpath", "/.well-known/openid-configuration", fasthttp.StatusNotFound, false},
		{"ShouldReturn404ForStatic", "/static", fasthttp.StatusNotFound, false},
		{"ShouldReturn404ForStaticSubpath", "/static/js/app.js", fasthttp.StatusNotFound, false},
		{"ShouldReturn404ForLocales", "/locales", fasthttp.StatusNotFound, false},
		{"ShouldReturn404ForLocalesSubpath", "/locales/en/translation.json", fasthttp.StatusNotFound, false},
		{"ShouldCallNextForRootPath", "/", fasthttp.StatusOK, true},
		{"ShouldCallNextForUnknownPath", "/other", fasthttp.StatusOK, true},
		{"ShouldReturn404ForUppercaseAPI", "/API", fasthttp.StatusNotFound, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				ctx fasthttp.RequestCtx
				req fasthttp.Request
			)

			req.SetRequestURI(tc.path)
			ctx.Init(&req, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}, nil)

			handler(&ctx)

			assert.Equal(t, tc.expectedStatusCode, ctx.Response.StatusCode())

			if tc.expectNext {
				assert.Equal(t, "next called", string(ctx.Response.Body()))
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
			var (
				ctx fasthttp.RequestCtx
				req fasthttp.Request
			)

			ctx.Init(&req, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}, nil)

			handleMethodNotAllowed(&ctx)

			assert.Equal(t, fasthttp.StatusMethodNotAllowed, ctx.Response.StatusCode())
			assert.Contains(t, string(ctx.Response.Body()), "405")
			assert.Contains(t, string(ctx.Response.Body()), "Method Not Allowed")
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
		assert  func(t *testing.T, config *schema.Configuration, providers middlewares.Providers)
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
			nil,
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
			nil,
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
			nil,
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
			nil,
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
			nil,
		},
		{
			"ShouldRequireTheAdministratorElevationOnEveryAdministrationRoute",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(nil)
			},
			false,
			assertTestAdminRoutesElevated,
		},
		{
			"ShouldNotRegisterGroupRoutesOnTheFileBackend",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{Path: "users.yml"}
				})
			},
			false,
			func(t *testing.T, config *schema.Configuration, providers middlewares.Providers) {
				assert.ElementsMatch(t, append(testAdminRoutesElevation(), testAdminRoutesUsers()...), listTestAdminRoutes(t, config, providers))
			},
		},
		{
			"ShouldRegisterAdminPasswordChangeWhenUserPasswordChangeDisabled",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.AuthenticationBackend.PasswordChange.Disable = true
				})
			},
			false,
			func(t *testing.T, config *schema.Configuration, providers middlewares.Providers) {
				routes := listTestAdminRoutes(t, config, providers)

				assert.Contains(t, routes, "POST /api/admin/users/{username}/password/change")
				assert.ElementsMatch(t, append(append(testAdminRoutesElevation(), testAdminRoutesUsers()...), testAdminRoutesGroups()...), routes)
			},
		},
		{
			"ShouldRegisterOnlyTheElevationRoutesWithoutUserManagement",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.Administration.EnableUserManagement = false
				})
			},
			false,
			func(t *testing.T, config *schema.Configuration, providers middlewares.Providers) {
				assert.ElementsMatch(t, testAdminRoutesElevation(), listTestAdminRoutes(t, config, providers))
			},
		},
		{
			"ShouldNotRegisterAdministrationRoutesWhenDisabled",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.Administration.Enabled = false
				})
			},
			false,
			func(t *testing.T, config *schema.Configuration, providers middlewares.Providers) {
				assert.Empty(t, listTestAdminRoutes(t, config, providers))
			},
		},
		{
			"ShouldNotShareTheElevationRateLimitersBetweenUserAndAdministrator",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					limit := schema.ServerEndpointRateLimit{Enable: true, Buckets: []schema.ServerEndpointRateLimitBucket{{Period: time.Minute, Requests: 1}}}

					config.Server.Endpoints.RateLimits.SessionElevationStart = limit
					config.Server.Endpoints.RateLimits.SessionElevationFinish = limit
				})
			},
			false,
			assertTestAdminRoutesRateLimiters,
		},
		{
			"ShouldRateLimitTheEndSessionEndpoint",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{}
					config.Server.Endpoints.RateLimits.OpenIDConnectEndSession = schema.ServerEndpointRateLimit{Enable: true, Buckets: []schema.ServerEndpointRateLimitBucket{{Period: time.Minute, Requests: 1}}}
				})
			},
			true,
			assertTestEndSessionRateLimiter,
		},
		{
			"ShouldRateLimitTheCheckSessionOriginEndpoint",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{SessionManagement: schema.IdentityProvidersOpenIDConnectSessionManagement{Enabled: true}}
					config.Server.Endpoints.RateLimits.OpenIDConnectCheckSession = schema.ServerEndpointRateLimit{Enable: true, Buckets: []schema.ServerEndpointRateLimitBucket{{Period: time.Minute, Requests: 1}}}
				})
			},
			true,
			assertTestCheckSessionOriginRateLimiter,
		},
		{
			"ShouldRegisterAdminResetWhenPasswordResetDisabled",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.AuthenticationBackend.PasswordReset.Disable = true
				})
			},
			false,
			func(t *testing.T, config *schema.Configuration, providers middlewares.Providers) {
				assert.Contains(t, listTestAdminRoutes(t, config, providers), testResetRouteAdmin)
			},
		},
		{
			"ShouldRegisterAdminResetWhenCustomURLConfigured",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.AuthenticationBackend.PasswordReset.CustomURL = url.URL{Scheme: "https", Host: "reset.example.com"}
				})
			},
			false,
			func(t *testing.T, config *schema.Configuration, providers middlewares.Providers) {
				assert.Contains(t, listTestAdminRoutes(t, config, providers), testResetRouteAdmin)
			},
		},
		{
			"ShouldNotRegisterAdminResetWithoutUserManagement",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.Administration.EnableUserManagement = false
				})
			},
			false,
			func(t *testing.T, config *schema.Configuration, providers middlewares.Providers) {
				assert.NotContains(t, listTestAdminRoutes(t, config, providers), testResetRouteAdmin)
			},
		},
		{
			"ShouldNotShareTheResetStartRateLimiterBetweenUserAndAdministrator",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.Server.Endpoints.RateLimits.ResetPasswordStart = schema.ServerEndpointRateLimit{Enable: true, Buckets: []schema.ServerEndpointRateLimitBucket{{Period: time.Minute, Requests: 1}}}
				})
			},
			false,
			assertTestAdminResetRateLimiters,
		},
		{
			"ShouldRegisterResetRoutesWhenResetEnabledWithoutAdministration",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.Administration.Enabled = false
				})
			},
			false,
			newTestResetRoutesAssertion(testResetRouteStart, testResetRouteFinish, testResetRoutePOST, testResetRouteDELETE),
		},
		{
			"ShouldRegisterResetRoutesWhenResetEnabledWithUserManagement",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(nil)
			},
			false,
			newTestResetRoutesAssertion(testResetRouteStart, testResetRouteFinish, testResetRoutePOST, testResetRouteDELETE, testResetRouteAdmin),
		},
		{
			"ShouldNotRegisterResetRoutesWhenResetDisabledWithoutAdministration",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.AuthenticationBackend.PasswordReset.Disable = true
					config.Administration.Enabled = false
				})
			},
			false,
			newTestResetRoutesAssertion(),
		},
		{
			"ShouldNotRegisterResetRoutesWhenResetDisabledWithAdministrationWithoutUserManagement",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.AuthenticationBackend.PasswordReset.Disable = true
					config.Administration.EnableUserManagement = false
				})
			},
			false,
			newTestResetRoutesAssertion(),
		},
		{
			"ShouldRegisterResetFinishButNotStartWhenResetDisabledWithUserManagement",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.AuthenticationBackend.PasswordReset.Disable = true
				})
			},
			false,
			newTestResetRoutesAssertion(testResetRouteFinish, testResetRoutePOST, testResetRouteDELETE, testResetRouteAdmin),
		},
		{
			"ShouldNotRegisterResetRoutesWhenCustomURLWithoutAdministration",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.AuthenticationBackend.PasswordReset.CustomURL = url.URL{Scheme: "https", Host: "reset.example.com"}
					config.Administration.Enabled = false
				})
			},
			false,
			newTestResetRoutesAssertion(),
		},
		{
			"ShouldRegisterResetFinishButNotStartWhenCustomURLWithUserManagement",
			func() *schema.Configuration {
				return newTestAdminRoutesConfig(func(config *schema.Configuration) {
					config.AuthenticationBackend.PasswordReset.CustomURL = url.URL{Scheme: "https", Host: "reset.example.com"}
				})
			},
			false,
			newTestResetRoutesAssertion(testResetRouteFinish, testResetRoutePOST, testResetRouteDELETE, testResetRouteAdmin),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := tc.config()

			providers := middlewares.NewProvidersBasic()
			providers.Random = random.NewMathematical()
			providers.Templates = provider

			if tc.setOIDC {
				providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(config, nil, provider)
			}

			handler, err := handlerMain(config, providers)

			require.NoError(t, err)
			assert.NotNil(t, handler)

			if tc.assert != nil {
				tc.assert(t, config, providers)
			}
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
			IdentityProviders: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"example": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Example", Issuer: "https://op.example.com"}},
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
			fasthttp.MethodDelete,
			"/api/user/identity/link/pending",
			fasthttp.StatusForbidden,
			"text/plain; charset=utf-8",
			"403 Forbidden",
		},
		{
			"ShouldRouteIDDeleteToTheElevatedMiddleware",
			fasthttp.MethodDelete,
			"/api/user/identity/link/123",
			fasthttp.StatusForbidden,
			"application/json; charset=utf-8",
			`"first_factor":true`,
		},
		{
			"ShouldRouteAcceptToTheElevatedMiddleware",
			fasthttp.MethodPut,
			"/api/user/identity/link",
			fasthttp.StatusForbidden,
			"application/json; charset=utf-8",
			`"first_factor":true`,
		},
		{
			"ShouldRouteLinksListToThePlainFirstFactorMiddleware",
			fasthttp.MethodGet,
			"/api/user/identity/links",
			fasthttp.StatusForbidden,
			"text/plain; charset=utf-8",
			"403 Forbidden",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx := newAssetRequestCtx(tc.Method, tc.Path, "")
			ctx.Request.Header.SetHost("login.example.com")

			handler(ctx)

			assert.Equal(t, tc.ExpectedStatusCode, ctx.Response.StatusCode())
			assert.Equal(t, tc.ExpectedContentType, string(ctx.Response.Header.ContentType()))
			assert.Contains(t, string(ctx.Response.Body()), tc.ExpectedBodyContains)
		})
	}
}

func TestHandlerMainShouldOnlyKeepClientCertificateHeadersFromTrustedProxies(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	testCases := []struct {
		name     string
		enabled  bool
		peer     net.IP
		expected map[string]string
	}{
		{
			"ShouldKeepImplementationHeadersFromTrustedProxy",
			true,
			net.ParseIP("10.0.0.1"),
			map[string]string{"Client-Cert": ":leaf:", "X-Client-Cert-Chain": ":chain:", "SSL-Client-Cert": "", "X-Forwarded-Client-Cert": ""},
		},
		{
			"ShouldRemoveImplementationHeadersFromUntrustedPeer",
			true,
			net.ParseIP("192.168.1.1"),
			map[string]string{"Client-Cert": "", "X-Client-Cert-Chain": "", "SSL-Client-Cert": "", "X-Forwarded-Client-Cert": ""},
		},
		{
			"ShouldRemoveImplementationHeadersFromTrustedProxyWhenDisabled",
			false,
			net.ParseIP("10.0.0.1"),
			map[string]string{"Client-Cert": "", "X-Client-Cert-Chain": "", "SSL-Client-Cert": "", "X-Forwarded-Client-Cert": ""},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.Configuration{
				Server: schema.Server{
					Address:   schema.DefaultServerConfiguration.Address,
					Endpoints: schema.DefaultServerConfiguration.Endpoints,
					Headers: schema.ServerHeaders{
						TrustedProxies: schema.ServerHeadersTrustedProxies{
							Enable:   true,
							Networks: []*net.IPNet{{IP: net.ParseIP("10.0.0.0"), Mask: net.CIDRMask(8, 32)}},
						},
					},
				},
				IdentityProviders: schema.IdentityProviders{
					OIDC: &schema.IdentityProvidersOpenIDConnect{
						MTLS: schema.IdentityProvidersOpenIDConnectMTLS{
							Enabled:        tc.enabled,
							Implementation: schema.MTLSImplementationHAProxy,
						},
					},
				},
			}

			providers := middlewares.NewProvidersBasic()
			providers.Random = random.NewMathematical()
			providers.Templates = provider
			providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(config, nil, provider)

			handler, err := handlerMain(config, providers)
			require.NoError(t, err)

			ctx := &fasthttp.RequestCtx{}

			ctx.SetRemoteAddr(&net.TCPAddr{IP: tc.peer, Port: 443})
			ctx.Request.Header.SetMethod(fasthttp.MethodOptions)
			ctx.Request.SetRequestURI(oidc.EndpointPathToken)
			ctx.Request.Header.Set("Client-Cert", ":leaf:")
			ctx.Request.Header.Set("X-Client-Cert-Chain", ":chain:")
			ctx.Request.Header.Set("SSL-Client-Cert", ":nginx:")
			ctx.Request.Header.Set("X-Forwarded-Client-Cert", "Cert=envoy")

			handler(ctx)

			actual := map[string]string{}

			for name := range tc.expected {
				actual[name] = string(ctx.Request.Header.Peek(name))
			}

			assert.Equal(t, tc.expected, actual)
		})
	}
}

func assertTestAdminRoutesElevated(t *testing.T, config *schema.Configuration, providers middlewares.Providers) {
	const (
		bodyAdminElevation   = `{"status":"KO","data":{"admin_elevation":true,"first_factor":false,"second_factor":false,"reauthentication":false}}`
		bodyReauthentication = `{"status":"KO","data":{"admin_elevation":false,"first_factor":false,"second_factor":false,"reauthentication":true}}`
		bodyOperationFailed  = `{"status":"KO","code":"operation_failed","message":"Operation failed."}`
		bodyOK               = `{"status":"OK"}`
		bodyForbidden        = "403 Forbidden"
	)

	stale := func(now time.Time) int64 {
		return now.Add(-time.Minute * 31).Unix()
	}

	testCases := []struct {
		Name                string
		RequireSecondFactor bool
		Session             func(now time.Time, us *session.UserSession)
		Header              map[string]string
		Methods             []string
		Expected            map[string]testAdminRouteResponse
		ExpectedDefault     testAdminRouteResponse
	}{
		{
			Name:                "ShouldRequireAdminElevationForTwoFactorAdmin",
			RequireSecondFactor: true,
			Session: func(now time.Time, us *session.UserSession) {
				us.SetOneFactorPassword(now, false)
				us.SetTwoFactorTOTP(now)
			},
			Expected: map[string]testAdminRouteResponse{
				"GET /api/admin/session/elevation":    {fasthttp.StatusOK, `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":false,"require_reauthentication":false,"reauthentication_methods":[]}}`},
				"POST /api/admin/session/elevation":   {fasthttp.StatusForbidden, bodyOperationFailed},
				"PUT /api/admin/session/elevation":    {fasthttp.StatusBadRequest, bodyOperationFailed},
				"DELETE /api/admin/session/elevation": {fasthttp.StatusOK, bodyOK},
			},
			ExpectedDefault: testAdminRouteResponse{fasthttp.StatusForbidden, bodyAdminElevation},
		},
		{
			Name:                "ShouldRequireAdminElevationForOneFactorAdminWhenSecondFactorNotRequired",
			RequireSecondFactor: false,
			Session: func(now time.Time, us *session.UserSession) {
				us.SetOneFactorPassword(now, false)
			},
			Expected: map[string]testAdminRouteResponse{
				"GET /api/admin/session/elevation":    {fasthttp.StatusOK, `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":false,"require_reauthentication":false,"reauthentication_methods":[]}}`},
				"POST /api/admin/session/elevation":   {fasthttp.StatusForbidden, bodyOperationFailed},
				"PUT /api/admin/session/elevation":    {fasthttp.StatusBadRequest, bodyOperationFailed},
				"DELETE /api/admin/session/elevation": {fasthttp.StatusOK, bodyOK},
			},
			ExpectedDefault: testAdminRouteResponse{fasthttp.StatusForbidden, bodyAdminElevation},
		},
		{
			Name:                "ShouldRequireReauthenticationForElevatedAdminWithStaleAuthentication",
			RequireSecondFactor: true,
			Session: func(now time.Time, us *session.UserSession) {
				us.SetOneFactorPassword(now, false)
				us.SetTwoFactorTOTP(now)
				us.FirstFactorAuthnTimestamp = stale(now)
				us.Elevations.Admin = &session.Elevation{ID: 1, RemoteIP: net.ParseIP("127.0.0.1"), Expires: now.Add(time.Minute * 10)}
			},
			Expected: map[string]testAdminRouteResponse{
				"GET /api/admin/session/elevation":    {fasthttp.StatusOK, `{"status":"OK","data":{"elevated":true,"expires":600,"second_factor":false,"has_second_factor":false,"require_reauthentication":true,"reauthentication_methods":["password"]}}`},
				"POST /api/admin/session/elevation":   {fasthttp.StatusForbidden, bodyReauthentication},
				"PUT /api/admin/session/elevation":    {fasthttp.StatusForbidden, bodyReauthentication},
				"DELETE /api/admin/session/elevation": {fasthttp.StatusOK, bodyOK},
			},
			ExpectedDefault: testAdminRouteResponse{fasthttp.StatusForbidden, bodyReauthentication},
		},
		{
			Name:                "ShouldRefuseCrossSiteRequestsForElevatedAdmin",
			RequireSecondFactor: true,
			Session: func(now time.Time, us *session.UserSession) {
				us.SetOneFactorPassword(now, false)
				us.SetTwoFactorTOTP(now)
				us.Elevations.Admin = &session.Elevation{ID: 1, RemoteIP: net.ParseIP("127.0.0.1"), Expires: now.Add(time.Minute * 10)}
			},
			Header:          map[string]string{"Sec-Fetch-Site": "cross-site"},
			Methods:         []string{fasthttp.MethodPost, fasthttp.MethodPut, fasthttp.MethodPatch, fasthttp.MethodDelete},
			ExpectedDefault: testAdminRouteResponse{fasthttp.StatusForbidden, bodyForbidden},
		},
	}

	routes := listTestAdminRoutes(t, config, providers)

	require.ElementsMatch(t, append(append(testAdminRoutesElevation(), testAdminRoutesUsers()...), testAdminRoutesGroups()...), routes)

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			config.Administration.ElevatedSession.RequireSecondFactor = tc.RequireSecondFactor

			ctrl := gomock.NewController(t)

			fixed := &clock.Fixed{}
			fixed.Set(time.Unix(1700000000, 0))

			userProvider := mocks.NewMockUserProvider(ctrl)
			storageProvider := mocks.NewMockStorage(ctrl)

			userProvider.EXPECT().GetDetails("john").Return(&authentication.UserDetails{Username: "john", Groups: []string{"admins"}}, nil).AnyTimes()
			storageProvider.EXPECT().LoadUserInfo(gomock.Any(), "john").Return(model.UserInfo{}, nil).AnyTimes()
			storageProvider.EXPECT().SaveOneTimeCode(gomock.Any(), gomock.Any()).Return("", errors.New("storage unavailable")).AnyTimes()
			storageProvider.EXPECT().LoadOneTimeCodeByID(gomock.Any(), 1).Return(&model.OneTimeCode{ID: 1, Username: "john", Intent: model.OTCIntentAdminSessionElevation, ConsumedAt: sql.NullTime{Valid: true, Time: fixed.Now()}}, nil).AnyTimes()
			storageProvider.EXPECT().RevokeOneTimeCodeByID(gomock.Any(), 1, model.NewIP(net.ParseIP("127.0.0.1"))).Return(nil).AnyTimes()

			providers.Clock = fixed
			providers.UserProvider = userProvider
			providers.StorageProvider = storageProvider

			var err error

			providers.Session, err = mocks.NewSessionProvider(config, providers.Clock, providers.Random)
			require.NoError(t, err)

			r, err := newRouterMain(config, providers)
			require.NoError(t, err)

			for _, route := range routes {
				method, path, _ := strings.Cut(route, " ")

				if tc.Methods != nil && !slices.Contains(tc.Methods, method) {
					continue
				}

				t.Run(route, func(t *testing.T) {
					cookie, token := newTestAdminRouteSession(t, config, providers, func(us *session.UserSession) {
						tc.Session(fixed.Now(), us)
					})

					ctx := newAssetRequestCtx(method, strings.NewReplacer("{username}", "john", "{group}", "developers").Replace(path), "")
					ctx.Request.Header.SetHost("login.example.com")
					ctx.Request.Header.SetCookie(session.SessionCookieName("authelia_session"), cookie)
					ctx.Request.Header.Set("X-CSRF-Token", token)

					if method == fasthttp.MethodPut {
						ctx.Request.SetBodyString(`{"otc":""}`)
					}

					for key, value := range tc.Header {
						ctx.Request.Header.Set(key, value)
					}

					started := time.Now()

					r.Handler(ctx)

					expected, ok := tc.Expected[route]
					if !ok {
						expected = tc.ExpectedDefault
					}

					assert.Equal(t, expected.Status, ctx.Response.StatusCode())
					assert.Equal(t, expected.Body, string(ctx.Response.Body()))

					if route == "PUT /api/admin/session/elevation" && tc.Header == nil {
						assert.GreaterOrEqual(t, time.Since(started), time.Second)
					}
				})
			}
		})
	}
}

func assertTestAdminRoutesRateLimiters(t *testing.T, config *schema.Configuration, providers middlewares.Providers) {
	var err error

	providers.Session, err = mocks.NewSessionProvider(config, providers.Clock, providers.Random)
	require.NoError(t, err)

	r, err := newRouterMain(config, providers)
	require.NoError(t, err)

	testCases := []struct {
		Name     string
		Method   string
		Path     string
		Expected int
	}{
		{"ShouldPassFirstUserElevationStart", fasthttp.MethodPost, "/api/user/session/elevation", fasthttp.StatusForbidden},
		{"ShouldLimitSecondUserElevationStart", fasthttp.MethodPost, "/api/user/session/elevation", fasthttp.StatusTooManyRequests},
		{"ShouldNotLimitFirstAdminElevationStart", fasthttp.MethodPost, "/api/admin/session/elevation", fasthttp.StatusForbidden},
		{"ShouldLimitSecondAdminElevationStart", fasthttp.MethodPost, "/api/admin/session/elevation", fasthttp.StatusTooManyRequests},
		{"ShouldPassFirstUserElevationFinish", fasthttp.MethodPut, "/api/user/session/elevation", fasthttp.StatusForbidden},
		{"ShouldLimitSecondUserElevationFinish", fasthttp.MethodPut, "/api/user/session/elevation", fasthttp.StatusTooManyRequests},
		{"ShouldNotLimitFirstAdminElevationFinish", fasthttp.MethodPut, "/api/admin/session/elevation", fasthttp.StatusForbidden},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx := newAssetRequestCtx(tc.Method, tc.Path, "")
			ctx.Request.Header.SetHost("login.example.com")

			r.Handler(ctx)

			assert.Equal(t, tc.Expected, ctx.Response.StatusCode())
		})
	}
}

func assertTestEndSessionRateLimiter(t *testing.T, config *schema.Configuration, providers middlewares.Providers) {
	r, err := newRouterMain(config, providers)
	require.NoError(t, err)

	testCases := []struct {
		Name    string
		Method  string
		Limited bool
	}{
		{"ShouldPassFirstRequest", fasthttp.MethodGet, false},
		{"ShouldLimitSecondRequest", fasthttp.MethodGet, true},
		{"ShouldShareTheLimitWithPOST", fasthttp.MethodPost, true},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx := newAssetRequestCtx(tc.Method, oidc.EndpointPathEndSession, "")
			ctx.Request.Header.SetHost("login.example.com")

			r.Handler(ctx)

			if tc.Limited {
				assert.Equal(t, fasthttp.StatusTooManyRequests, ctx.Response.StatusCode())
			} else {
				assert.NotEqual(t, fasthttp.StatusTooManyRequests, ctx.Response.StatusCode())
			}
		})
	}
}

func assertTestCheckSessionOriginRateLimiter(t *testing.T, config *schema.Configuration, providers middlewares.Providers) {
	r, err := newRouterMain(config, providers)
	require.NoError(t, err)

	testCases := []struct {
		Name    string
		Path    string
		Limited bool
	}{
		{"ShouldCountRequestWhereOriginIsNotValidated", oidc.EndpointPathCheckSessionOrigin, false},
		{"ShouldLimitSecondRequest", oidc.EndpointPathCheckSessionOrigin, true},
		{"ShouldNotLimitTheIFrame", oidc.EndpointPathCheckSession, false},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx := newAssetRequestCtx(fasthttp.MethodGet, tc.Path, "")
			ctx.Request.Header.SetHost("login.example.com")

			r.Handler(ctx)

			if tc.Limited {
				assert.Equal(t, fasthttp.StatusTooManyRequests, ctx.Response.StatusCode())
			} else {
				assert.NotEqual(t, fasthttp.StatusTooManyRequests, ctx.Response.StatusCode())
			}
		})
	}
}

func assertTestAdminResetRateLimiters(t *testing.T, config *schema.Configuration, providers middlewares.Providers) {
	var err error

	providers.Session, err = mocks.NewSessionProvider(config, providers.Clock, providers.Random)
	require.NoError(t, err)

	r, err := newRouterMain(config, providers)
	require.NoError(t, err)

	testCases := []struct {
		Name     string
		Path     string
		Expected int
	}{
		{"ShouldPassFirstUserResetStart", "/api/reset-password/identity/start", fasthttp.StatusOK},
		{"ShouldLimitSecondUserResetStart", "/api/reset-password/identity/start", fasthttp.StatusTooManyRequests},
		{"ShouldNotLimitFirstAdminReset", "/api/admin/users/john/password/reset", fasthttp.StatusForbidden},
		{"ShouldLimitSecondAdminReset", "/api/admin/users/john/password/reset", fasthttp.StatusTooManyRequests},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx := newAssetRequestCtx(fasthttp.MethodPost, tc.Path, "")
			ctx.Request.Header.SetHost("login.example.com")

			r.Handler(ctx)

			assert.Equal(t, tc.Expected, ctx.Response.StatusCode())
		})
	}
}

const (
	testResetRouteStart  = "POST /api/reset-password/identity/start"
	testResetRouteFinish = "POST /api/reset-password/identity/finish"
	testResetRoutePOST   = "POST /api/reset-password"
	testResetRouteDELETE = "DELETE /api/reset-password"
	testResetRouteAdmin  = "POST /api/admin/users/{username}/password/reset"
)

func newTestResetRoutesAssertion(expected ...string) func(t *testing.T, config *schema.Configuration, providers middlewares.Providers) {
	return func(t *testing.T, config *schema.Configuration, providers middlewares.Providers) {
		r, err := newRouterMain(config, providers)
		require.NoError(t, err)

		registered := r.List()

		for _, route := range []string{testResetRouteStart, testResetRouteFinish, testResetRoutePOST, testResetRouteDELETE, testResetRouteAdmin} {
			t.Run(route, func(t *testing.T) {
				method, path, _ := strings.Cut(route, " ")

				assert.Equal(t, slices.Contains(expected, route), slices.Contains(registered[method], path))

				if slices.Contains(expected, route) {
					return
				}

				ctx := newAssetRequestCtx(method, strings.ReplaceAll(path, "{username}", "john"), "")
				ctx.Request.Header.SetHost("login.example.com")

				r.Handler(ctx)

				assert.Equal(t, fasthttp.StatusNotFound, ctx.Response.StatusCode())
			})
		}
	}
}

type testAdminRouteResponse struct {
	Status int
	Body   string
}

func newTestAdminRoutesConfig(update func(config *schema.Configuration)) *schema.Configuration {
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
		Administration: schema.Administration{
			Enabled:              true,
			EnableUserManagement: true,
			AdminGroup:           "admins",
			ElevatedSession: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				Characters:               8,
				RequireSecondFactor:      true,
				RequireReauthentication:  schema.ElevatedSessionReauthenticationPassword,
				ReauthenticationLifespan: time.Minute * 30,
			},
		},
	}

	if update != nil {
		update(config)
	}

	return config
}

func newTestAdminRouteSession(t *testing.T, config *schema.Configuration, providers middlewares.Providers, update func(us *session.UserSession)) (cookie, token string) {
	t.Helper()

	requestCtx := newAssetRequestCtx(fasthttp.MethodGet, "/", "")
	requestCtx.Request.Header.SetHost("login.example.com")

	ctx := middlewares.NewAutheliaCtx(requestCtx, *config, providers)

	us, err := ctx.GetSession()
	require.NoError(t, err)

	us.Username = "john"

	update(&us)

	require.NoError(t, ctx.SaveSession(&us))

	value := &fasthttp.Cookie{}
	value.SetKey(session.SessionCookieName("authelia_session"))

	require.True(t, requestCtx.Response.Header.Cookie(value))

	csrf := &fasthttp.Cookie{}
	csrf.SetKey(session.CSRFCookieName("authelia_session"))

	require.True(t, requestCtx.Response.Header.Cookie(csrf))

	return string(value.Value()), string(csrf.Value())
}

func listTestAdminRoutes(t *testing.T, config *schema.Configuration, providers middlewares.Providers) (routes []string) {
	t.Helper()

	r, err := newRouterMain(config, providers)
	require.NoError(t, err)

	for method, paths := range r.List() {
		for _, path := range paths {
			if strings.HasPrefix(path, "/api/admin/") {
				routes = append(routes, method+" "+path)
			}
		}
	}

	return routes
}

func testAdminRoutesElevation() []string {
	return []string{
		"GET /api/admin/session/elevation",
		"POST /api/admin/session/elevation",
		"PUT /api/admin/session/elevation",
		"DELETE /api/admin/session/elevation",
	}
}

func testAdminRoutesUsers() []string {
	return []string{
		"GET /api/admin/user-fields",
		"GET /api/admin/users",
		"POST /api/admin/users",
		"GET /api/admin/users/{username}",
		"PATCH /api/admin/users/{username}",
		"DELETE /api/admin/users/{username}",
		"POST /api/admin/users/{username}/password/change",
		"POST /api/admin/users/{username}/sessions/logout",
		"POST /api/admin/users/{username}/password/reset",
	}
}

func testAdminRoutesGroups() []string {
	return []string{
		"GET /api/admin/groups",
		"POST /api/admin/groups",
		"DELETE /api/admin/groups/{group}",
	}
}

type timeoutError struct{}

func (e *timeoutError) Error() string { return "i/o timeout" }

func (e *timeoutError) Timeout() bool { return true }

func (e *timeoutError) Temporary() bool { return true }

func TestHandlerMainShouldExposeDPoPNonceHeaderWhenDPoPIsEnabled(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	testCases := []struct {
		name     string
		enabled  bool
		path     string
		method   string
		expected string
	}{
		{"ShouldExposeOnTokenEndpointWhenEnabled", true, oidc.EndpointPathToken, fasthttp.MethodPost, "Dpop-Nonce"},
		{"ShouldExposeOnUserinfoEndpointWhenEnabled", true, oidc.EndpointPathUserinfo, fasthttp.MethodGet, "Dpop-Nonce, Www-Authenticate"},
		{"ShouldNotExposeOnTokenEndpointWhenDisabled", false, oidc.EndpointPathToken, fasthttp.MethodPost, ""},
		{"ShouldNotExposeOnUserinfoEndpointWhenDisabled", false, oidc.EndpointPathUserinfo, fasthttp.MethodGet, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.Configuration{
				Server: schema.Server{
					Address:   schema.DefaultServerConfiguration.Address,
					Endpoints: schema.DefaultServerConfiguration.Endpoints,
				},
				IdentityProviders: schema.IdentityProviders{
					OIDC: &schema.IdentityProvidersOpenIDConnect{
						DPoP: schema.IdentityProvidersOpenIDConnectDPoP{Enabled: tc.enabled},
						CORS: schema.IdentityProvidersOpenIDConnectCORS{
							Endpoints: []string{oidc.EndpointToken, oidc.EndpointUserinfo, oidc.EndpointPushedAuthorizationRequest},
						},
					},
				},
			}

			providers := middlewares.NewProvidersBasic()
			providers.Random = random.NewMathematical()
			providers.Templates = provider
			providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(config, nil, provider)

			handler, err := handlerMain(config, providers)
			require.NoError(t, err)

			ctx := &fasthttp.RequestCtx{}

			ctx.Request.Header.SetMethod(fasthttp.MethodOptions)
			ctx.Request.SetRequestURI(tc.path)
			ctx.Request.Header.Set(fasthttp.HeaderOrigin, "https://client.example.com")
			ctx.Request.Header.Set(fasthttp.HeaderAccessControlRequestMethod, tc.method)

			handler(ctx)

			assert.Equal(t, tc.expected, string(ctx.Response.Header.Peek(fasthttp.HeaderAccessControlExposeHeaders)))
		})
	}
}

func TestHandlerMainShouldExposeDPoPNonceHeaderOnPushedAuthorizationRequestWhenDPoPIsEnabled(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	testCases := []struct {
		name     string
		enabled  bool
		expected string
	}{
		{"ShouldExposeWhenEnabled", true, "Dpop-Nonce"},
		{"ShouldNotExposeWhenDisabled", false, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.Configuration{
				Server: schema.Server{
					Address:   schema.DefaultServerConfiguration.Address,
					Endpoints: schema.DefaultServerConfiguration.Endpoints,
				},
				IdentityProviders: schema.IdentityProviders{
					OIDC: &schema.IdentityProvidersOpenIDConnect{
						DPoP: schema.IdentityProvidersOpenIDConnectDPoP{Enabled: tc.enabled},
						CORS: schema.IdentityProvidersOpenIDConnectCORS{
							Endpoints: []string{oidc.EndpointPushedAuthorizationRequest},
						},
					},
				},
			}

			providers := middlewares.NewProvidersBasic()
			providers.Random = random.NewMathematical()
			providers.Templates = provider
			providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(config, nil, provider)

			handler, err := handlerMain(config, providers)
			require.NoError(t, err)

			ctx := &fasthttp.RequestCtx{}

			ctx.Request.Header.SetMethod(fasthttp.MethodPost)
			ctx.Request.SetRequestURI(oidc.EndpointPathPushedAuthorizationRequest)
			ctx.Request.Header.Set(fasthttp.HeaderOrigin, "https://client.example.com")

			handler(ctx)

			assert.Equal(t, tc.expected, string(ctx.Response.Header.Peek(fasthttp.HeaderAccessControlExposeHeaders)))
		})
	}
}

func TestHandlerMainShouldHandleCORSPreflightOnClientEndpoints(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	testCases := []struct {
		name     string
		endpoint string
		path     string
		enabled  bool
	}{
		{"ShouldHandlePushedAuthorizationRequestWhenEnabled", oidc.EndpointPushedAuthorizationRequest, oidc.EndpointPathPushedAuthorizationRequest, true},
		{"ShouldHandleDeviceAuthorizationWhenEnabled", oidc.EndpointDeviceAuthorization, oidc.EndpointPathDeviceAuthorization, true},
		{"ShouldNotHandlePushedAuthorizationRequestWhenDisabled", oidc.EndpointPushedAuthorizationRequest, oidc.EndpointPathPushedAuthorizationRequest, false},
		{"ShouldNotHandleDeviceAuthorizationWhenDisabled", oidc.EndpointDeviceAuthorization, oidc.EndpointPathDeviceAuthorization, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var endpoints []string

			if tc.enabled {
				endpoints = []string{tc.endpoint}
			}

			config := &schema.Configuration{
				Server: schema.Server{
					Address:   schema.DefaultServerConfiguration.Address,
					Endpoints: schema.DefaultServerConfiguration.Endpoints,
				},
				IdentityProviders: schema.IdentityProviders{
					OIDC: &schema.IdentityProvidersOpenIDConnect{
						DPoP: schema.IdentityProvidersOpenIDConnectDPoP{Enabled: true},
						CORS: schema.IdentityProvidersOpenIDConnectCORS{
							Endpoints: endpoints,
						},
					},
				},
			}

			providers := middlewares.NewProvidersBasic()
			providers.Random = random.NewMathematical()
			providers.Templates = provider
			providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(config, nil, provider)

			handler, err := handlerMain(config, providers)
			require.NoError(t, err)

			ctx := &fasthttp.RequestCtx{}

			ctx.Request.Header.SetMethod(fasthttp.MethodOptions)
			ctx.Request.SetRequestURI(tc.path)
			ctx.Request.Header.Set(fasthttp.HeaderOrigin, "https://client.example.com")
			ctx.Request.Header.Set(fasthttp.HeaderAccessControlRequestMethod, fasthttp.MethodPost)
			ctx.Request.Header.Set(fasthttp.HeaderAccessControlRequestHeaders, "Authorization, DPoP")

			handler(ctx)

			assert.Equal(t, fasthttp.StatusOK, ctx.Response.StatusCode())

			if !tc.enabled {
				assert.Empty(t, ctx.Response.Header.Peek(fasthttp.HeaderAccessControlAllowOrigin))
				assert.Empty(t, ctx.Response.Header.Peek(fasthttp.HeaderAccessControlAllowHeaders))

				return
			}

			assert.Equal(t, "https://client.example.com", string(ctx.Response.Header.Peek(fasthttp.HeaderAccessControlAllowOrigin)))
			assert.Equal(t, "true", string(ctx.Response.Header.Peek(fasthttp.HeaderAccessControlAllowCredentials)))
			assert.Equal(t, "OPTIONS, POST", string(ctx.Response.Header.Peek(fasthttp.HeaderAccessControlAllowMethods)))
			assert.Equal(t, "Authorization, DPoP", string(ctx.Response.Header.Peek(fasthttp.HeaderAccessControlAllowHeaders)))
		})
	}
}

func TestHandlerMainCheckSessionRoutes(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	testCases := []struct {
		name    string
		enabled bool
	}{
		{"ShouldServeWhenEnabled", true},
		{"ShouldNotServeWhenDisabled", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.Configuration{
				Server: schema.Server{
					Address:   schema.DefaultServerConfiguration.Address,
					Endpoints: schema.DefaultServerConfiguration.Endpoints,
				},
				Session: schema.Session{
					Cookies: []schema.SessionCookie{
						{
							SessionCookieCommon: schema.SessionCookieCommon{Name: "authelia_session"},
							Domain:              "example.com",
							AutheliaURL:         &url.URL{Scheme: "https", Host: "login.example.com"},
						},
					},
				},
				IdentityProviders: schema.IdentityProviders{
					OIDC: &schema.IdentityProvidersOpenIDConnect{
						HMACSecret:        "abcdefghijklmnopqrstuvwxyz1234567890",
						SessionManagement: schema.IdentityProvidersOpenIDConnectSessionManagement{Enabled: tc.enabled},
						Clients: []schema.IdentityProvidersOpenIDConnectClient{
							{ID: "app", RedirectURIs: []string{"https://app.example.org/callback"}},
						},
					},
				},
			}

			providers := middlewares.NewProvidersBasic()
			providers.Random = random.NewMathematical()
			providers.Templates = provider
			providers.Clock = clock.New()
			providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(config, nil, provider)

			providers.Session, err = mocks.NewSessionProvider(config, providers.Clock, providers.Random)
			require.NoError(t, err)

			handler, err := handlerMain(config, providers)
			require.NoError(t, err)

			iframe := newAssetRequestCtx(fasthttp.MethodGet, oidc.EndpointPathCheckSession, "")
			iframe.Request.Header.SetHost("login.example.com")
			handler(iframe)

			origin := newAssetRequestCtx(fasthttp.MethodGet, oidc.EndpointPathCheckSessionOrigin+"?client_id=app&origin=https%3A%2F%2Fapp.example.org", "")
			origin.Request.Header.SetHost("login.example.com")
			handler(origin)

			if !tc.enabled {
				assert.Equal(t, fasthttp.StatusNotFound, iframe.Response.StatusCode())
				assert.Equal(t, fasthttp.StatusNotFound, origin.Response.StatusCode())

				return
			}

			assert.Equal(t, fasthttp.StatusOK, iframe.Response.StatusCode())
			assert.Contains(t, string(iframe.Response.Header.Peek(fasthttp.HeaderContentSecurityPolicy)), "frame-ancestors *")
			assert.Empty(t, iframe.Response.Header.Peek(fasthttp.HeaderXFrameOptions))
			assert.Equal(t, "cross-origin", string(iframe.Response.Header.Peek(fasthttp.HeaderCrossOriginResourcePolicy)))
			assert.Equal(t, "require-corp", string(iframe.Response.Header.Peek("Cross-Origin-Embedder-Policy")))
			assert.Empty(t, origin.Response.Header.Peek("Cross-Origin-Embedder-Policy"))
			assert.Equal(t, "no-store", string(iframe.Response.Header.Peek(fasthttp.HeaderCacheControl)))
			assert.Contains(t, string(iframe.Response.Body()), "__Host-authelia_session_ua_state")

			assert.Equal(t, fasthttp.StatusNoContent, origin.Response.StatusCode())
			assert.Equal(t, "DENY", string(origin.Response.Header.Peek(fasthttp.HeaderXFrameOptions)))
		})
	}
}

func newTestHandlerMainSessionManagement(t *testing.T) (config *schema.Configuration, providers middlewares.Providers) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	config = &schema.Configuration{
		Server: schema.Server{
			Address:   schema.DefaultServerConfiguration.Address,
			Endpoints: schema.DefaultServerConfiguration.Endpoints,
		},
		Session: schema.Session{
			Cookies: []schema.SessionCookie{
				{
					SessionCookieCommon: schema.SessionCookieCommon{Name: "authelia_session"},
					Domain:              "example.com",
					AutheliaURL:         &url.URL{Scheme: "https", Host: "login.example.com"},
				},
			},
		},
		IdentityProviders: schema.IdentityProviders{
			OIDC: &schema.IdentityProvidersOpenIDConnect{
				HMACSecret:        "abcdefghijklmnopqrstuvwxyz1234567890",
				SessionManagement: schema.IdentityProvidersOpenIDConnectSessionManagement{Enabled: true},
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{ID: "app", RedirectURIs: []string{"https://app.example.org/callback"}},
				},
			},
		},
	}

	providers = middlewares.NewProvidersBasic()
	providers.Random = random.NewMathematical()
	providers.Templates = provider
	providers.Clock = clock.New()
	providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(config, nil, provider)

	providers.Session, err = mocks.NewSessionProvider(config, providers.Clock, providers.Random)
	require.NoError(t, err)

	return config, providers
}

func TestHandlerMainShouldOnlyAllowFramingTheCheckSessionIFrame(t *testing.T) {
	config, providers := newTestHandlerMainSessionManagement(t)

	r, err := newRouterMain(config, providers)
	require.NoError(t, err)

	param := regexp.MustCompile(`\{[^}]*}`)

	var documents []string

	for _, path := range r.List()[fasthttp.MethodGet] {
		ctx := newAssetRequestCtx(fasthttp.MethodGet, param.ReplaceAllString(path, "x"), "")
		ctx.Request.Header.SetHost("login.example.com")

		r.Handler(ctx)

		if !strings.HasPrefix(string(ctx.Response.Header.ContentType()), "text/html") {
			continue
		}

		documents = append(documents, path)

		if path == oidc.EndpointPathCheckSession {
			assert.Empty(t, ctx.Response.Header.Peek(fasthttp.HeaderXFrameOptions), path)

			continue
		}

		assert.Equal(t, "DENY", string(ctx.Response.Header.Peek(fasthttp.HeaderXFrameOptions)), path)
	}

	assert.Contains(t, documents, "/")
	assert.Contains(t, documents, oidc.EndpointPathCheckSession)
}

func TestHandlerMainShouldOnlyReplaceUserAgentStateOnFirstPartyRequests(t *testing.T) {
	config, providers := newTestHandlerMainSessionManagement(t)

	handler, err := handlerMain(config, providers)
	require.NoError(t, err)

	name := session.UserAgentStateCookieName("authelia_session")

	origin := oidc.EndpointPathCheckSessionOrigin + "?client_id=app&origin=https%3A%2F%2Fapp.example.org"

	testCases := []struct {
		name     string
		path     string
		site     string
		dest     string
		expected bool
	}{
		{"ShouldIssueOnStateEndpoint", "/api/state", "same-origin", "empty", true},
		{"ShouldIssueOnStateEndpointUserInitiated", "/api/state", "none", "document", true},
		{"ShouldNotIssueOnStateEndpointSameSite", "/api/state", "same-site", "empty", false},
		{"ShouldNotIssueOnStateEndpointSameSiteDocument", "/api/state", "same-site", "document", false},
		{"ShouldNotIssueOnStateEndpointCrossSite", "/api/state", "cross-site", "empty", false},
		{"ShouldNotIssueOnStateEndpointSameOriginIFrame", "/api/state", "same-origin", "iframe", false},
		{"ShouldNotIssueOnStateEndpointWithoutFetchMetadata", "/api/state", "", "", false},
		{"ShouldNotIssueOnCheckSessionIFrame", oidc.EndpointPathCheckSession, "same-origin", "empty", false},
		{"ShouldNotIssueOnCheckSessionOrigin", origin, "same-origin", "empty", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newAssetRequestCtx(fasthttp.MethodGet, tc.path, "")
			ctx.Request.Header.SetHost("login.example.com")

			if tc.site != "" {
				ctx.Request.Header.Set("Sec-Fetch-Site", tc.site)
			}

			if tc.dest != "" {
				ctx.Request.Header.Set("Sec-Fetch-Dest", tc.dest)
			}

			ctx.Request.Header.SetCookie(name, "stale")

			handler(ctx)

			assert.Less(t, ctx.Response.StatusCode(), fasthttp.StatusBadRequest)

			cookie := fasthttp.AcquireCookie()
			defer fasthttp.ReleaseCookie(cookie)

			cookie.SetKey(name)

			assert.Equal(t, tc.expected, ctx.Response.Header.Cookie(cookie))
		})
	}
}

func TestIsMobileCredentialPathShouldMatchDevicePaths(t *testing.T) {
	testCases := []struct {
		path     string
		expected bool
	}{
		{"/api/register/app", true},
		{"/api/register/app/abc", true},
		{"/api/register/app/confirm/abc/extra", true},
		{"/api/secondfactor/app/challenge/abc", true},
		{"/api/secondfactor/app/confirmation/abc", true},
		{"/api/secondfactor/app/device", true},
		{"/api/secondfactor/app/device/extra", true},
		{"/api/secondfactor/app", false},
		{"/api/secondfactor/app/status", false},
		{"/api/secondfactor/app/registration", false},
		{"/api/register/application", false},
		{"/api/secondfactor/totp", false},
	}

	for _, tc := range testCases {
		t.Run(tc.path, func(t *testing.T) {
			assert.Equal(t, tc.expected, middlewares.IsMobileCredentialPath(tc.path))
		})
	}
}

func TestHandlerMainShouldRouteMobileCredentialPaths(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	testCases := []struct {
		name         string
		disable      bool
		method       string
		path         string
		expectedCode int
		expectedBody string
	}{
		{"ShouldAnswerUnknownRoute", false, fasthttp.MethodPost, "/api/register/app/confirm/a/b", fasthttp.StatusNotFound, `"error":"unknown"`},
		{"ShouldAnswerUnknownMethod", false, fasthttp.MethodGet, "/api/secondfactor/app/device", fasthttp.StatusNotFound, `"error":"unknown"`},
		{"ShouldAnswerUnknownNonceModeMethod", false, fasthttp.MethodGet, "/api/secondfactor/app/device/nonce-mode", fasthttp.StatusNotFound, `"error":"unknown"`},
		{"ShouldAnswerDefaultWhenDisabled", true, fasthttp.MethodPost, "/api/register/app/abc", fasthttp.StatusNotFound, "404 Not Found"},
		{"ShouldAnswerDefaultForOtherRoutes", false, fasthttp.MethodPost, "/api/secondfactor/unknown", fasthttp.StatusNotFound, "404 Not Found"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.Configuration{
				Server: schema.Server{
					Address:   schema.DefaultServerConfiguration.Address,
					Endpoints: schema.DefaultServerConfiguration.Endpoints,
				},
				MobileCredential: schema.MobileCredential{Disable: tc.disable},
				DuoAPI:           schema.DuoAPI{Disable: true},
			}

			providers := middlewares.NewProvidersBasic()
			providers.Random = random.NewMathematical()
			providers.Templates = provider

			handler, err := handlerMain(config, providers)
			require.NoError(t, err)

			var (
				ctx fasthttp.RequestCtx
				req fasthttp.Request
			)

			req.Header.SetMethod(tc.method)
			req.SetRequestURI(tc.path)
			req.Header.SetHost("auth.example.com")
			ctx.Init(&req, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}, nil)

			handler(&ctx)

			assert.Equal(t, tc.expectedCode, ctx.Response.StatusCode())
			assert.Contains(t, string(ctx.Response.Body()), tc.expectedBody)
		})
	}
}

func TestHandlerMainShouldRouteMobileCredentialPortalPaths(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(assets))

	routes := []struct {
		method string
		path   string
	}{
		{fasthttp.MethodPut, "/api/secondfactor/app/registration"},
		{fasthttp.MethodGet, "/api/secondfactor/app/registration"},
		{fasthttp.MethodDelete, "/api/secondfactor/app/registration"},
		{fasthttp.MethodPost, "/api/secondfactor/app"},
		{fasthttp.MethodPost, "/api/secondfactor/app/status"},
		{fasthttp.MethodGet, "/api/secondfactor/app/devices"},
		{fasthttp.MethodPut, "/api/secondfactor/app/devices/1"},
		{fasthttp.MethodDelete, "/api/secondfactor/app/devices/1"},
	}

	for _, disable := range []bool{false, true} {
		config := &schema.Configuration{
			Server: schema.Server{
				Address:   schema.DefaultServerConfiguration.Address,
				Endpoints: schema.DefaultServerConfiguration.Endpoints,
			},
			MobileCredential: schema.MobileCredential{Disable: disable},
			DuoAPI:           schema.DuoAPI{Disable: true},
		}

		providers := middlewares.NewProvidersBasic()
		providers.Random = random.NewMathematical()
		providers.Templates = provider

		handler, err := handlerMain(config, providers)
		require.NoError(t, err)

		for _, route := range routes {
			t.Run(fmt.Sprintf("Disable%t/%s%s", disable, route.method, route.path), func(t *testing.T) {
				var (
					ctx fasthttp.RequestCtx
					req fasthttp.Request
				)

				req.Header.SetMethod(route.method)
				req.SetRequestURI(route.path)
				req.Header.SetHost("auth.example.com")
				ctx.Init(&req, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}, nil)

				handler(&ctx)

				if disable {
					assert.Equal(t, fasthttp.StatusNotFound, ctx.Response.StatusCode())
				} else {
					assert.Equal(t, fasthttp.StatusForbidden, ctx.Response.StatusCode())
				}
			})
		}
	}
}
