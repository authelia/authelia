// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"io/fs"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.yaml.in/yaml/v4"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/templates"
)

func TestShouldTemplateOpenAPI(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	fs := &ReadFileOpenAPI{}

	require.NoError(t, provider.LoadTemplatedAssets(fs))

	mock := mocks.NewMockAutheliaCtx(t)

	mock.Ctx.Configuration.Server = schema.DefaultServerConfiguration
	mock.Ctx.Configuration.Session = schema.Session{
		Cookies: []schema.SessionCookie{
			{
				Domain: "example.com",
			},
		},
	}

	mock.ResetSessionProvider()

	opts := NewTemplatedFileOptions(&mock.Ctx.Configuration)

	handler := ServeTemplatedOpenAPI(provider.GetAssetOpenAPISpecTemplate(), opts)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
	mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "auth.example.com")
	mock.Ctx.Request.Header.Set("X-Forwarded-URI", "/api/openapi.yml")

	handler(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	body := string(mock.Ctx.Response.Body())

	assert.NotEqual(t, "", body)
	assert.Contains(t, body, "example: 'https://auth.example.com/?rd=https%3A%2F%2Fexample.com%2F&rm=GET'")
	assert.Contains(t, body, "name: '__Host-Http-authelia_session'")
	assert.Contains(t, body, "name: '__Secure-authelia_session_authz'")
	assert.NotContains(t, body, "/api/health/verbose:")
}

func TestShouldTemplateOpenAPIDPoP(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(&ReadFileOpenAPI{}))

	strategies := []schema.ServerEndpointsAuthzAuthnStrategy{
		{Name: "HeaderAuthorization", Schemes: []string{"basic", "bearer", "dpop"}},
		{Name: "CookieSession"},
	}

	authz := map[string]schema.ServerEndpointsAuthz{
		"forward-auth": {Implementation: "ForwardAuth", AuthnStrategies: strategies},
		"auth-request": {Implementation: "AuthRequest", AuthnStrategies: strategies},
		"ext-authz":    {Implementation: "ExtAuthz", AuthnStrategies: strategies},
		"legacy":       {Implementation: "Legacy", AuthnStrategies: strategies},
	}

	paths := []string{"/api/authz/forward-auth", "/api/authz/auth-request", "/api/authz/ext-authz", "/api/verify"}

	testCases := []struct {
		name     string
		enabled  bool
		expected bool
	}{
		{"ShouldDocumentDPoPWhenEnabled", true, true},
		{"ShouldNotDocumentDPoPWhenDisabled", false, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			mock.Ctx.Configuration.Server = schema.DefaultServerConfiguration
			mock.Ctx.Configuration.Server.Endpoints.Authz = authz
			mock.Ctx.Configuration.Session = schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			}
			mock.Ctx.Configuration.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{
				DPoP: schema.IdentityProvidersOpenIDConnectDPoP{Enabled: tc.enabled},
			}

			mock.ResetSessionProvider()

			handler := ServeTemplatedOpenAPI(provider.GetAssetOpenAPISpecTemplate(), NewTemplatedFileOptions(&mock.Ctx.Configuration))

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "auth.example.com")
			mock.Ctx.Request.Header.Set("X-Forwarded-URI", "/api/openapi.yml")

			handler(mock.Ctx)

			require.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

			spec := map[string]any{}

			require.NoError(t, yaml.Unmarshal(mock.Ctx.Response.Body(), &spec))

			assert.Equal(t, tc.expected, openAPIHas(spec, "components", "securitySchemes", "oauth2_dpop"))
			assert.Equal(t, tc.expected, openAPIHas(spec, "components", "securitySchemes", "authorization_dpop"))
			assert.Equal(t, tc.expected, openAPIHas(spec, "components", "headers", "dpopNonceHeader"))
			assert.Equal(t, tc.expected, openAPIHas(spec, "components", "parameters", "dpopProofParam"))
			assert.True(t, openAPIHas(spec, "components", "schemas", "openid.spec.AuthorizeRequest", "properties", "dpop_jkt"))
			assert.True(t, openAPIHas(spec, "components", "schemas", "openid.spec.IntrospectionResponse", "properties", "cnf"))

			for _, path := range []string{"/api/oidc/token", "/api/oidc/pushed-authorization-request"} {
				assert.Equal(t, tc.expected, openAPIHasDPoPProofParam(spec, path, "post"), path)
			}

			for _, method := range []string{"get", "post"} {
				assert.Equal(t, tc.expected, openAPIHasDPoPProofParam(spec, "/api/oidc/userinfo", method), method)
				assert.Equal(t, tc.expected, openAPIHasSecurity(spec, "/api/oidc/userinfo", method, "oauth2_dpop"), method)
				assert.Equal(t, tc.expected, openAPIHas(spec, "paths", "/api/oidc/userinfo", method, "responses", "401", "headers", "DPoP-Nonce"), method)
			}

			for _, path := range paths {
				assert.Equal(t, tc.expected, openAPIHasDPoPProofParam(spec, path, "get"), path)
				assert.Equal(t, tc.expected, openAPIHasSecurity(spec, path, "get", "authorization_dpop"), path)
				assert.Equal(t, tc.expected, openAPIHas(spec, "paths", path, "get", "responses", "401", "headers", "DPoP-Nonce"), path)
				assert.True(t, openAPIHasSecurity(spec, path, "get", "authorization_bearer"), path)
				assert.True(t, openAPIHasSecurity(spec, path, "get", "authorization_basic"), path)
			}

			refs := openAPICollectRefs(spec, nil)

			for _, ref := range refs {
				parts := strings.Split(strings.TrimPrefix(ref, "#/"), "/")

				assert.True(t, openAPIHas(spec, parts...), "dangling reference %s", ref)
			}
		})
	}
}

func TestServeTemplatedFileShouldRequireLogoutConfirmationFromAnotherSite(t *testing.T) {
	tmpl, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, tmpl.LoadTemplatedAssets(&ReadFilePortalIndex{}))

	testCases := []struct {
		name     string
		path     string
		site     string
		expected string
	}{
		{"ShouldConfirmFromAnotherSite", "/logout", "cross-site", "true"},
		{"ShouldConfirmFromAnotherSiteWithTrailingSlash", "/logout/", "cross-site", "true"},
		{"ShouldNotConfirmFromAnApplicationOnTheSameSite", "/logout", "same-site", "false"},
		{"ShouldNotConfirmFromThePortal", "/logout", "same-origin", "false"},
		{"ShouldNotConfirmWhenTheUserOpensIt", "/logout", "none", "false"},
		{"ShouldNotConfirmWithoutTheHeader", "/logout", "", "false"},
		{"ShouldNotConfirmOtherPages", "/", "cross-site", "false"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Request.SetRequestURI(tc.path)

			if tc.site != "" {
				mock.Ctx.Request.Header.Set("Sec-Fetch-Site", tc.site)
			}

			ServeTemplatedFile(tmpl.GetAssetIndexTemplate(), NewTemplatedFileOptions(&mock.Ctx.Configuration))(mock.Ctx)

			assert.Contains(t, string(mock.Ctx.Response.Body()), `data-logoutconfirm="`+tc.expected+`"`)
		})
	}
}

func openAPIHas(node any, keys ...string) bool {
	for _, key := range keys {
		m, ok := node.(map[string]any)
		if !ok {
			return false
		}

		if node, ok = m[key]; !ok {
			return false
		}
	}

	return true
}

func openAPIOperation(spec map[string]any, path, method string) map[string]any {
	paths, _ := spec["paths"].(map[string]any)
	item, _ := paths[path].(map[string]any)
	operation, _ := item[method].(map[string]any)

	return operation
}

func openAPIHasDPoPProofParam(spec map[string]any, path, method string) bool {
	parameters, _ := openAPIOperation(spec, path, method)["parameters"].([]any)

	for _, parameter := range parameters {
		if p, ok := parameter.(map[string]any); ok && p["$ref"] == "#/components/parameters/dpopProofParam" {
			return true
		}
	}

	return false
}

func openAPIHasSecurity(spec map[string]any, path, method, name string) bool {
	security, _ := openAPIOperation(spec, path, method)["security"].([]any)

	for _, requirement := range security {
		if r, ok := requirement.(map[string]any); ok {
			if _, ok = r[name]; ok {
				return true
			}
		}
	}

	return false
}

func openAPICollectRefs(node any, refs []string) []string {
	switch value := node.(type) {
	case map[string]any:
		for key, child := range value {
			if ref, ok := child.(string); ok && key == "$ref" {
				refs = append(refs, ref)

				continue
			}

			refs = openAPICollectRefs(child, refs)
		}
	case []any:
		for _, child := range value {
			refs = openAPICollectRefs(child, refs)
		}
	}

	return refs
}

func TestServeTemplatedFile(t *testing.T) {
	tmpl, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, tmpl.LoadTemplatedAssets(assets))

	testCases := []struct {
		name               string
		method             string
		language           string
		cspTemplate        string
		expectedStatusCode int
		expectBody         bool
		expectCSP          bool
	}{
		{
			"ShouldServeIndexWithDefaultLanguage",
			fasthttp.MethodGet,
			"",
			"",
			fasthttp.StatusOK,
			true,
			true,
		},
		{
			"ShouldServeIndexWithCustomLanguage",
			fasthttp.MethodGet,
			"fr",
			"",
			fasthttp.StatusOK,
			true,
			true,
		},
		{
			"ShouldServeIndexWithInvalidLanguageFallback",
			fasthttp.MethodGet,
			"<script>alert(1)</script>",
			"",
			fasthttp.StatusOK,
			true,
			true,
		},
		{
			"ShouldHandleHEADRequest",
			fasthttp.MethodHead,
			"",
			"",
			fasthttp.StatusOK,
			false,
			true,
		},
		{
			"ShouldUseCustomCSPTemplate",
			fasthttp.MethodGet,
			"",
			"default-src 'self'; script-src 'nonce-${NONCE}'",
			fasthttp.StatusOK,
			true,
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Configuration.Server = schema.DefaultServerConfiguration
			mock.Ctx.Configuration.Server.Headers.CSPTemplate = schema.CSPTemplate(tc.cspTemplate)
			mock.Ctx.Configuration.Session = schema.Session{
				Cookies: []schema.SessionCookie{
					{Domain: "example.com"},
				},
			}

			mock.ResetSessionProvider()

			opts := NewTemplatedFileOptions(&mock.Ctx.Configuration)

			handler := ServeTemplatedFile(tmpl.GetAssetIndexTemplate(), opts)

			mock.Ctx.Request.Header.SetMethod(tc.method)
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "auth.example.com")

			if tc.language != "" {
				mock.Ctx.Request.Header.SetCookie("language", tc.language)
			}

			handler(mock.Ctx)

			assert.Equal(t, tc.expectedStatusCode, mock.Ctx.Response.StatusCode())

			if !tc.expectBody {
				assert.True(t, mock.Ctx.Response.SkipBody)
			}

			if tc.expectCSP {
				csp := string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderContentSecurityPolicy))
				assert.NotEmpty(t, csp)

				if tc.cspTemplate == "" {
					assert.Contains(t, csp, "img-src 'self' data:;")
					assert.NotContains(t, csp, "${OIDC_CLIENT_LOGO_URIS}")
				} else {
					assert.NotContains(t, csp, "${OIDC_CLIENT_LOGO_URIS}")
					assert.NotContains(t, csp, "${NONCE}")
				}
			}
		})
	}
}

func TestServeTemplatedFileShouldServeIdentityWithPerRequestNonce(t *testing.T) {
	tmpl, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, tmpl.LoadTemplatedAssets(&ReadFilePortalIndex{}))

	config := &schema.Configuration{Server: schema.DefaultServerConfiguration, Theme: "grey"}

	handler := ServeTemplatedFile(tmpl.GetAssetIndexTemplate(), NewTemplatedFileOptions(config))

	nonces := make([]string, 0, 2)

	for range 2 {
		mock := mocks.NewMockAutheliaCtx(t)

		mock.Ctx.Configuration.Server = schema.DefaultServerConfiguration

		mock.Ctx.Request.Header.Set(fasthttp.HeaderAcceptEncoding, "br, gzip, deflate")
		mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
		mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "auth.example.com")

		handler(mock.Ctx)

		require.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

		assert.Empty(t, mock.Ctx.Response.Header.Peek(fasthttp.HeaderContentEncoding))
		assert.Contains(t, string(mock.Ctx.Response.Header.ContentType()), "text/html")

		body := string(mock.Ctx.Response.Body())

		assert.Contains(t, body, `data-theme="grey"`)

		matches := reTestCSPNonce.FindStringSubmatch(string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderContentSecurityPolicy)))
		require.Len(t, matches, 2)

		assert.Contains(t, body, `<meta property="csp-nonce" content="`+matches[1]+`" />`)

		nonces = append(nonces, matches[1])

		mock.Close()
	}

	assert.NotEqual(t, nonces[0], nonces[1])
}

func TestHandlerMainShouldServeTemplatedIndexUncompressed(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(&ReadFilePortalIndex{}))

	providers := middlewares.NewProvidersBasic()
	providers.Templates = provider

	config := &schema.Configuration{
		Server: schema.Server{
			Address:   schema.DefaultServerConfiguration.Address,
			Endpoints: schema.DefaultServerConfiguration.Endpoints,
		},
		Theme: "grey",
	}

	handler, err := handlerMain(config, providers)

	require.NoError(t, err)

	testCases := []struct {
		name           string
		method         string
		acceptEncoding string
	}{
		{"ShouldServeIdentityToBrotliGET", fasthttp.MethodGet, "br"},
		{"ShouldServeIdentityToGzipGET", fasthttp.MethodGet, "gzip"},
		{"ShouldServeIdentityToBrotliHEAD", fasthttp.MethodHead, "br"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			nonces := make([]string, 0, 2)

			for range 2 {
				ctx := newAssetRequestCtx(tc.method, "/", tc.acceptEncoding)

				ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
				ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "auth.example.com")

				handler(ctx)

				require.Equal(t, fasthttp.StatusOK, ctx.Response.StatusCode())

				assert.Empty(t, ctx.Response.Header.Peek(fasthttp.HeaderContentEncoding))
				assert.Contains(t, string(ctx.Response.Header.ContentType()), "text/html")

				matches := reTestCSPNonce.FindStringSubmatch(string(ctx.Response.Header.Peek(fasthttp.HeaderContentSecurityPolicy)))
				require.Len(t, matches, 2)

				if tc.method == fasthttp.MethodGet {
					body := string(ctx.Response.Body())

					assert.Contains(t, body, `data-theme="grey"`)
					assert.Contains(t, body, `<meta property="csp-nonce" content="`+matches[1]+`" />`)
				} else {
					assert.True(t, ctx.Response.SkipBody)
					assert.Empty(t, ctx.Response.Body())

					contentLength, err := strconv.Atoi(string(ctx.Response.Header.Peek(fasthttp.HeaderContentLength)))

					require.NoError(t, err)
					assert.Positive(t, contentLength)
				}

				nonces = append(nonces, matches[1])
			}

			assert.NotEqual(t, nonces[0], nonces[1])
		})
	}
}

func TestETagRootURL(t *testing.T) {
	tmpl, err := templates.New(templates.Config{})
	require.NoError(t, err)

	lfs := &ReadFileOpenAPI{}

	require.NoError(t, tmpl.LoadTemplatedAssets(lfs))

	testCases := []struct {
		name               string
		sendETag           bool
		expectedStatusCode int
	}{
		{
			"ShouldReturn200OnFirstRequest",
			false,
			fasthttp.StatusOK,
		},
		{
			"ShouldReturn304WithMatchingETag",
			true,
			fasthttp.StatusNotModified,
		},
	}

	opts := NewTemplatedFileOptions(&schema.Configuration{
		Server: schema.DefaultServerConfiguration,
	})

	innerHandler := ServeTemplatedOpenAPI(tmpl.GetAssetOpenAPISpecTemplate(), opts)
	handler := ETagRootURL(innerHandler)

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Configuration.Server = schema.DefaultServerConfiguration
			mock.Ctx.Configuration.Session = schema.Session{
				Cookies: []schema.SessionCookie{
					{Domain: "example.com"},
				},
			}

			mock.ResetSessionProvider()

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "auth.example.com")
			mock.Ctx.Request.Header.Set("X-Forwarded-URI", "/api/openapi.yml")

			if tc.sendETag {
				firstMock := mocks.NewMockAutheliaCtx(t)
				defer firstMock.Close()

				firstMock.Ctx.Configuration.Server = schema.DefaultServerConfiguration
				firstMock.Ctx.Configuration.Session = mock.Ctx.Configuration.Session
				firstMock.ResetSessionProvider()
				firstMock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
				firstMock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "auth.example.com")
				firstMock.Ctx.Request.Header.Set("X-Forwarded-URI", "/api/openapi.yml")

				handler(firstMock.Ctx)

				etag := firstMock.Ctx.Response.Header.Peek("ETag")

				require.NotEmpty(t, etag)

				mock.Ctx.Request.Header.SetBytesKV([]byte("If-None-Match"), etag)
			}

			handler(mock.Ctx)

			assert.Equal(t, tc.expectedStatusCode, mock.Ctx.Response.StatusCode())

			etag := mock.Ctx.Response.Header.Peek("ETag")
			assert.NotEmpty(t, etag)
			assert.Regexp(t, `^"[0-9a-f]{40}"$`, string(etag), "etag should be a quoted opaque string")
		})
	}
}

func TestNewTemplatedFileOptions(t *testing.T) {
	testCases := []struct {
		name                          string
		config                        *schema.Configuration
		expectedResetPassword         string
		expectedPasswordChange        string
		expectedTheme                 string
		expectedPasskeyLogin          string
		expectedExternalIdentityLogin string
	}{
		{
			"ShouldReturnDefaultOptions",
			&schema.Configuration{},
			"true",
			"true",
			"",
			"false",
			"false",
		},
		{
			"ShouldDisableResetPassword",
			&schema.Configuration{
				AuthenticationBackend: schema.AuthenticationBackend{
					PasswordReset: schema.AuthenticationBackendPasswordReset{
						Disable: true,
					},
				},
			},
			"false",
			"true",
			"",
			"false",
			"false",
		},
		{
			"ShouldEnablePasskeyLogin",
			&schema.Configuration{
				WebAuthn: schema.WebAuthn{
					EnablePasskeyLogin: true,
				},
			},
			"true",
			"true",
			"",
			"true",
			"false",
		},
		{
			"ShouldSetTheme",
			&schema.Configuration{
				Theme: "dark",
			},
			"true",
			"true",
			"dark",
			"false",
			"false",
		},
		{
			"ShouldDisablePasswordChange",
			&schema.Configuration{
				AuthenticationBackend: schema.AuthenticationBackend{
					PasswordChange: schema.AuthenticationBackendPasswordChange{
						Disable: true,
					},
				},
			},
			"true",
			"false",
			"",
			"false",
			"false",
		},
		{
			"ShouldEnableExternalIdentityLogin",
			&schema.Configuration{
				AuthenticationBackend: schema.AuthenticationBackend{
					IdentityProviders: &schema.AuthenticationBackendIdentityProviders{
						Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
							"example": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Example", Issuer: "https://example.com"}},
						},
					},
				},
			},
			"true",
			"true",
			"",
			"false",
			"true",
		},
		{
			"ShouldNotEnableExternalIdentityLoginWithoutProviders",
			&schema.Configuration{
				AuthenticationBackend: schema.AuthenticationBackend{
					IdentityProviders: &schema.AuthenticationBackendIdentityProviders{},
				},
			},
			"true",
			"true",
			"",
			"false",
			"false",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := NewTemplatedFileOptions(tc.config)

			assert.NotNil(t, opts)
			assert.Equal(t, tc.expectedResetPassword, opts.ResetPassword)
			assert.Equal(t, tc.expectedPasswordChange, opts.PasswordChange)
			assert.Equal(t, tc.expectedTheme, opts.Theme)
			assert.Equal(t, tc.expectedPasskeyLogin, opts.PasskeyLogin)
			assert.Equal(t, tc.expectedExternalIdentityLogin, opts.ExternalIdentityLogin)
		})
	}
}

func TestNewTemplatedFileOptionsPasswordReset(t *testing.T) {
	customURL := url.URL{Scheme: "https", Host: "reset.example.com"}

	testCases := []struct {
		Name                   string
		Disable                bool
		CustomURL              url.URL
		Administration         schema.Administration
		ExpectedStart          bool
		ExpectedFinish         bool
		ExpectedResetPassword  string
		ExpectedResetCustomURL string
	}{
		{
			Name:                  "ShouldEnableBothWhenResetEnabledWithoutAdministration",
			ExpectedStart:         true,
			ExpectedFinish:        true,
			ExpectedResetPassword: "true",
		},
		{
			Name:                  "ShouldEnableBothWhenResetEnabledWithUserManagement",
			Administration:        schema.Administration{Enabled: true, EnableUserManagement: true},
			ExpectedStart:         true,
			ExpectedFinish:        true,
			ExpectedResetPassword: "true",
		},
		{
			Name:                  "ShouldDisableBothWhenResetDisabledWithoutAdministration",
			Disable:               true,
			ExpectedResetPassword: "false",
		},
		{
			Name:                  "ShouldDisableBothWhenResetDisabledWithAdministrationWithoutUserManagement",
			Disable:               true,
			Administration:        schema.Administration{Enabled: true},
			ExpectedResetPassword: "false",
		},
		{
			Name:                  "ShouldEnableFinishOnlyWhenResetDisabledWithUserManagement",
			Disable:               true,
			Administration:        schema.Administration{Enabled: true, EnableUserManagement: true},
			ExpectedFinish:        true,
			ExpectedResetPassword: "false",
		},
		{
			Name:                   "ShouldDisableBothWhenCustomURLWithoutAdministration",
			CustomURL:              customURL,
			ExpectedResetPassword:  "true",
			ExpectedResetCustomURL: "https://reset.example.com",
		},
		{
			Name:                   "ShouldEnableFinishOnlyWhenCustomURLWithUserManagement",
			CustomURL:              customURL,
			Administration:         schema.Administration{Enabled: true, EnableUserManagement: true},
			ExpectedFinish:         true,
			ExpectedResetPassword:  "true",
			ExpectedResetCustomURL: "https://reset.example.com",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			opts := NewTemplatedFileOptions(&schema.Configuration{
				AuthenticationBackend: schema.AuthenticationBackend{
					PasswordReset: schema.AuthenticationBackendPasswordReset{
						Disable:   tc.Disable,
						CustomURL: tc.CustomURL,
					},
				},
				Administration: tc.Administration,
			})

			assert.Equal(t, tc.ExpectedStart, opts.EndpointsPasswordResetStart)
			assert.Equal(t, tc.ExpectedFinish, opts.EndpointsPasswordResetFinish)
			assert.Equal(t, tc.ExpectedResetPassword, opts.ResetPassword)
			assert.Equal(t, tc.ExpectedResetCustomURL, opts.ResetPasswordCustomURL)

			data := opts.OpenAPIData("/", "/api", "example.com", "", "nonce")

			assert.Equal(t, tc.ExpectedStart, data.PasswordResetStart)
			assert.Equal(t, tc.ExpectedFinish, data.PasswordResetFinish)
		})
	}
}

func TestServeTemplatedOpenAPI(t *testing.T) {
	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(&ReadFileOpenAPI{}))

	start := []string{
		"\n  /api/reset-password/identity/start:\n",
		"\n    handlers.PasswordResetStep1RequestBody:\n",
	}

	finish := []string{
		"\n  - name: Password Reset\n",
		"\n  /api/reset-password/identity/finish:\n",
		"\n  /api/reset-password:\n    post:\n",
		"\n    delete:\n      operationId: deleteResetPassword\n",
		"\n    handlers.PasswordResetStep2RequestBody:\n",
		"\n    handlers.PasswordResetBodyDELETE:\n",
		"\n    middlewares.IdentityVerificationFinishBody:\n",
	}

	testCases := []struct {
		Name   string
		Start  bool
		Finish bool
	}{
		{Name: "ShouldRenderStartAndFinish", Start: true, Finish: true},
		{Name: "ShouldRenderStartOnly", Start: true},
		{Name: "ShouldRenderFinishOnly", Finish: true},
		{Name: "ShouldRenderNeither"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			mock.Ctx.Configuration.Server = schema.DefaultServerConfiguration
			mock.Ctx.Configuration.Session = schema.Session{
				Cookies: []schema.SessionCookie{
					{
						Domain: "example.com",
					},
				},
			}

			mock.ResetSessionProvider()

			opts := NewTemplatedFileOptions(&mock.Ctx.Configuration)
			opts.EndpointsPasswordResetStart = tc.Start
			opts.EndpointsPasswordResetFinish = tc.Finish

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "auth.example.com")
			mock.Ctx.Request.Header.Set("X-Forwarded-URI", "/api/openapi.yml")

			ServeTemplatedOpenAPI(provider.GetAssetOpenAPISpecTemplate(), opts)(mock.Ctx)

			require.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

			body := string(mock.Ctx.Response.Body())

			var spec map[string]any

			require.NoError(t, yaml.Unmarshal([]byte(body), &spec))

			for _, expected := range start {
				assert.Equal(t, tc.Start, strings.Contains(body, expected), expected)
			}

			for _, expected := range finish {
				assert.Equal(t, tc.Finish, strings.Contains(body, expected), expected)
			}
		})
	}
}

func TestNewTemplatedFileOptionsTOTPApps(t *testing.T) {
	apple := url.URL{Scheme: "https", Host: "apps.apple.com", Path: "/us/app/example/id1"}
	google := url.URL{Scheme: "https", Host: "play.google.com", Path: "/store/apps/details", RawQuery: "id=org.example.otp"}

	testCases := []struct {
		name               string
		apps               schema.TOTPApps
		expectedAppleStore string
		expectedGooglePlay string
	}{
		{
			"ShouldReturnBothLinks",
			schema.TOTPApps{
				AppleStore: schema.TOTPAppsStore{URL: apple},
				GooglePlay: schema.TOTPAppsStore{URL: google},
			},
			"https://apps.apple.com/us/app/example/id1",
			"https://play.google.com/store/apps/details?id=org.example.otp",
		},
		{
			"ShouldOmitTheDisabledStore",
			schema.TOTPApps{
				AppleStore: schema.TOTPAppsStore{Disable: true, URL: apple},
				GooglePlay: schema.TOTPAppsStore{URL: google},
			},
			"",
			"https://play.google.com/store/apps/details?id=org.example.otp",
		},
		{
			"ShouldOmitBothWhenBothStoresDisabled",
			schema.TOTPApps{
				AppleStore: schema.TOTPAppsStore{Disable: true, URL: apple},
				GooglePlay: schema.TOTPAppsStore{Disable: true, URL: google},
			},
			"",
			"",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := NewTemplatedFileOptions(&schema.Configuration{TOTP: schema.TOTP{Apps: tc.apps}})

			assert.Equal(t, tc.expectedAppleStore, opts.TOTPAppAppleStore)
			assert.Equal(t, tc.expectedGooglePlay, opts.TOTPAppGooglePlay)
		})
	}
}

func TestTemplatedFileOptionsCommonData(t *testing.T) {
	testCases := []struct {
		name                   string
		rememberMe             string
		passkeyLogin           string
		csrfCookieName         string
		federationLogin        string
		federationUpstreamHost string
		expectedRM             string
		expectedPL             string
		expectedCSRF           string
		expectedFedLogin       string
		expectedFedHost        string
	}{
		{
			"ShouldReturnDefaults",
			"",
			"",
			"",
			"",
			"",
			"true",
			"false",
			"__Host-authelia_session_csrf",
			"false",
			"",
		},
		{
			"ShouldOverrideRememberMe",
			"false",
			"",
			"",
			"",
			"",
			"false",
			"false",
			"__Host-authelia_session_csrf",
			"false",
			"",
		},
		{
			"ShouldOverridePasskeyLogin",
			"",
			"true",
			"",
			"",
			"",
			"true",
			"true",
			"__Host-authelia_session_csrf",
			"false",
			"",
		},
		{
			"ShouldOverrideCSRFCookieName",
			"",
			"",
			"example2_session_csrf",
			"",
			"",
			"true",
			"false",
			"example2_session_csrf",
			"false",
			"",
		},
		{
			"ShouldOverrideFederation",
			"",
			"",
			"",
			"true",
			"auth.example.com",
			"true",
			"false",
			"__Host-authelia_session_csrf",
			"true",
			"auth.example.com",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := NewTemplatedFileOptions(&schema.Configuration{
				Session: schema.Session{
					SessionCookieCommon: schema.SessionCookieCommon{
						Name: "authelia_session",
					},
				},
			})

			data := opts.CommonData(
				"/", "/", "example.com", "nonce123", "en", "", tc.rememberMe, tc.passkeyLogin,
				tc.csrfCookieName, tc.federationLogin, tc.federationUpstreamHost,
			)

			assert.Equal(t, "/", data.Base)
			assert.Equal(t, "example.com", data.Domain)
			assert.Equal(t, "nonce123", data.CSPNonce)
			assert.Equal(t, "en", data.Language)
			assert.Equal(t, tc.expectedRM, data.RememberMe)
			assert.Equal(t, tc.expectedPL, data.PasskeyLogin)
			assert.Equal(t, opts.ExternalIdentityLogin, data.ExternalIdentityLogin)
			assert.Equal(t, tc.expectedCSRF, data.CSRFCookieName)
			assert.Equal(t, tc.expectedFedLogin, data.FederationLogin)
			assert.Equal(t, tc.expectedFedHost, data.FederationUpstreamHost)
		})
	}
}

func TestServeTemplatedFileShouldServePasskeyLoginPerOrigin(t *testing.T) {
	tmpl, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, tmpl.LoadTemplatedAssets(&ReadFilePortalIndex{}))

	parties := map[string]schema.WebAuthnRelyingParty{
		"login.example.com": {
			Origins: []*url.URL{{Scheme: "https", Host: "login.example.com"}},
		},
	}

	testCases := []struct {
		name     string
		config   schema.WebAuthn
		host     string
		expected string
	}{
		{"ShouldEnableWithoutRelyingParties", schema.WebAuthn{EnablePasskeyLogin: true}, "auth.example.com", "true"},
		{"ShouldEnableForRelyingPartyOrigin", schema.WebAuthn{EnablePasskeyLogin: true, RelyingParties: parties}, "login.example.com", "true"},
		{"ShouldDisableForUnlistedOrigin", schema.WebAuthn{EnablePasskeyLogin: true, RelyingParties: parties}, "auth.example.com", "false"},
		{"ShouldDisableWhenPasskeyLoginDisabled", schema.WebAuthn{RelyingParties: parties}, "login.example.com", "false"},
		{"ShouldDisableWhenWebAuthnDisabled", schema.WebAuthn{Disable: true, EnablePasskeyLogin: true}, "auth.example.com", "false"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Configuration.Server = schema.DefaultServerConfiguration
			mock.Ctx.Configuration.WebAuthn = tc.config

			handler := ServeTemplatedFile(tmpl.GetAssetIndexTemplate(), NewTemplatedFileOptions(&mock.Ctx.Configuration))

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, tc.host)

			handler(mock.Ctx)

			require.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			assert.Contains(t, string(mock.Ctx.Response.Body()), `data-passkeylogin="`+tc.expected+`"`)
		})
	}
}

func TestTemplatedFileOptionsOpenAPIData(t *testing.T) {
	testCases := []struct {
		name     string
		config   string
		cookie   string
		expected string
	}{
		{"ShouldReturnOpenAPIData", "", "example_session", "example_session"},
		{"ShouldReturnOpenAPIDataWithDefaultSessionCookieName", "", "", "authelia_session"},
		{"ShouldReturnOpenAPIDataWithConfiguredSessionCookieName", "configured_session", "", "configured_session"},
		{"ShouldReturnOpenAPIDataWithDomainSessionCookieName", "configured_session", "example_session", "example_session"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := NewTemplatedFileOptions(&schema.Configuration{Session: schema.Session{SessionCookieCommon: schema.SessionCookieCommon{Name: tc.config}}})

			data := opts.OpenAPIData("/", "/api", "example.com", tc.cookie, "nonce123")

			assert.Equal(t, "/", data.Base)
			assert.Equal(t, "/api", data.BaseURL)
			assert.Equal(t, "example.com", data.Domain)
			assert.False(t, data.HealthVerbose)
			assert.Equal(t, "nonce123", data.CSPNonce)
			assert.Equal(t, "__Host-Http-"+tc.expected, data.Session)
			assert.Equal(t, "__Secure-"+tc.expected+"_authz", data.SessionAuthz)
			assert.Equal(t, "__Host-Http-"+tc.expected+"_ua", data.SessionBinding)
			assert.Equal(t, "__Host-"+tc.expected+"_csrf", data.CSRFCookieName)
		})
	}
}

const (
	assetsOpenAPIPath = "public_html/api/openapi.yml"
	localOpenAPIPath  = "../../api/openapi.yml"
)

const tmplTestPortalIndex = `<!doctype html>
<html lang="{{ .Language }}">
    <head>
        <meta property="csp-nonce" content="{{ .CSPNonce }}" />
    </head>
    <body data-theme="{{ .Theme }}" data-rememberme="{{ .RememberMe }}" data-logoutconfirm="{{ .LogoutConfirm }}" data-passkeylogin="{{ .PasskeyLogin }}">
        <div id="root"></div>
    </body>
</html>`

var reTestCSPNonce = regexp.MustCompile(`'nonce-([a-zA-Z0-9]{32})'`)

type ReadFileOpenAPI struct{}

func (lfs *ReadFileOpenAPI) Open(name string) (fs.File, error) {
	switch name {
	case assetsOpenAPIPath:
		return os.Open(localOpenAPIPath)
	default:
		return assets.Open(name)
	}
}

func (lfs *ReadFileOpenAPI) ReadFile(name string) ([]byte, error) {
	switch name {
	case assetsOpenAPIPath:
		return os.ReadFile(localOpenAPIPath)
	default:
		return assets.ReadFile(name)
	}
}

type ReadFilePortalIndex struct{}

func (lfs *ReadFilePortalIndex) Open(name string) (fs.File, error) {
	return assets.Open(name)
}

func (lfs *ReadFilePortalIndex) ReadFile(name string) ([]byte, error) {
	switch name {
	case "public_html/index.html":
		return []byte(tmplTestPortalIndex), nil
	default:
		return assets.ReadFile(name)
	}
}
