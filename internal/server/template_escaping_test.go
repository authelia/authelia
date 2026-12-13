// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bufio"
	"bytes"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.yaml.in/yaml/v4"
	"golang.org/x/net/html"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/templates"
)

func TestShouldPipeEveryProductionIndexPlaceholderThroughHTML(t *testing.T) {
	reAction := regexp.MustCompile(`\{\{.*?\}\}`)
	reEscaped := regexp.MustCompile(`^\{\{ *\.\w+ *\| *html *\}\}$`)

	for _, name := range []string{"../../web/index.html", "../../web/.env.production"} {
		data, err := os.ReadFile(name)
		require.NoError(t, err)

		actions := reAction.FindAllString(string(data), -1)
		require.NotEmpty(t, actions, name)

		for _, action := range actions {
			assert.Regexp(t, reEscaped, action, "every placeholder in %s must end with '| html'", name)
		}
	}
}

func TestServeTemplatedFileProductionIndexShouldEscapeConfiguredURLs(t *testing.T) {
	policy, err := url.Parse(`https://example.com/policy?a=" onmouseover="x&b='<i>`)
	require.NoError(t, err)

	registration, err := url.Parse(`https://example.com/register?a="><meta http-equiv=refresh content=0;url=//other.example.net>`)
	require.NoError(t, err)

	mock := newProductionIndexMock(t)
	defer mock.Close()

	mock.Ctx.Configuration.PrivacyPolicy = schema.PrivacyPolicy{Enabled: true, PolicyURL: policy}
	mock.Ctx.Configuration.AuthenticationBackend.Registration.CustomURL = *registration

	ServeTemplatedFile(loadProductionIndex(t).GetAssetIndexTemplate(), NewTemplatedFileOptions(&mock.Ctx.Configuration))(mock.Ctx)

	require.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	elements := parseHTMLElements(t, mock.Ctx.Response.Body())

	assert.ElementsMatch(t, []string{"html", "head", "base", "meta", "meta", "meta", "meta", "link", "link", "title", "body", "noscript", "div", "script", "link"}, elementNames(elements))

	body := findElement(elements, "body")
	require.NotNil(t, body)

	for _, attr := range body.Attr {
		assert.True(t, strings.HasPrefix(attr.Key, "data-"), "unexpected attribute %q on body", attr.Key)
	}

	for _, tc := range []struct {
		attr     string
		expected *url.URL
	}{
		{"data-privacypolicyurl", policy},
		{"data-registrationurl", registration},
	} {
		value := attrValue(body, tc.attr)

		actual, err := url.Parse(value)
		require.NoError(t, err, tc.attr)

		assert.Equal(t, tc.expected.Query(), actual.Query(), "attribute %s must keep the configured query", tc.attr)
	}
}

func TestServeTemplatedFileProductionIndexShouldRenderBaseURL(t *testing.T) {
	mock := newProductionIndexMock(t)
	defer mock.Close()

	ServeTemplatedFile(loadProductionIndex(t).GetAssetIndexTemplate(), NewTemplatedFileOptions(&mock.Ctx.Configuration))(mock.Ctx)

	require.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	base := findElement(parseHTMLElements(t, mock.Ctx.Response.Body()), "base")
	require.NotNil(t, base)

	assert.Equal(t, "https://auth.example.com/", attrValue(base, "href"))
	assert.Equal(t, middlewares.HeaderCacheControlNotStore, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderCacheControl)))
	assert.Contains(t, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderContentSecurityPolicy)), "form-action 'self'")
}

func TestServeTemplatedHandlersShouldValidateRootURL(t *testing.T) {
	provider := loadProductionIndex(t)

	opts := NewTemplatedFileOptions(&schema.Configuration{Server: schema.DefaultServerConfiguration})

	handlers := []struct {
		name    string
		handler middlewares.RequestHandler
	}{
		{"Index", ServeTemplatedFile(provider.GetAssetIndexTemplate(), opts)},
		{"OpenAPIIndex", ServeTemplatedOpenAPI(provider.GetAssetOpenAPIIndexTemplate(), opts)},
		{"OpenAPISpec", ETagRootURL(ServeTemplatedOpenAPI(provider.GetAssetOpenAPISpecTemplate(), opts))},
	}

	testCases := []struct {
		name     string
		proto    string
		host     string
		expected int
	}{
		{"ShouldAllowHTTPS", "https", "auth.example.com", fasthttp.StatusOK},
		{"ShouldAllowHTTP", "http", "auth.example.com", fasthttp.StatusOK},
		{"ShouldAllowUpperCaseScheme", "HTTPS", "auth.example.com", fasthttp.StatusOK},
		{"ShouldAllowPort", "https", "auth.example.com:9091", fasthttp.StatusOK},
		{"ShouldAllowUnderscore", "https", "auth_svc.example.com", fasthttp.StatusOK},
		{"ShouldAllowTrailingPeriod", "https", "auth.example.com.", fasthttp.StatusOK},
		{"ShouldAllowIPv6", "https", "[::1]:9091", fasthttp.StatusOK},
		{"ShouldRejectSchemeMarkup", `https"><meta http-equiv="refresh" content="0;url=https://other.example.net"><x y="`, "auth.example.com", fasthttp.StatusBadRequest},
		{"ShouldRejectUnknownScheme", "javascript", "auth.example.com", fasthttp.StatusBadRequest},
		{"ShouldRejectHostMarkup", "https", `auth.example.com"><plaintext>`, fasthttp.StatusBadRequest},
		{"ShouldRejectHostSingleQuote", "https", "auth.example.com' }, { url: 'https://other.example.net", fasthttp.StatusBadRequest},
		{"ShouldRejectHostSpace", "https", "auth example.com", fasthttp.StatusBadRequest},
	}

	for _, h := range handlers {
		for _, tc := range testCases {
			t.Run(h.name+"/"+tc.name, func(t *testing.T) {
				mock := mocks.NewMockAutheliaCtx(t)
				defer mock.Close()

				mock.Ctx.Configuration.Server = schema.DefaultServerConfiguration

				mock.Ctx.Request.Header.SetMethod(fasthttp.MethodGet)
				mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, tc.proto)
				mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, tc.host)

				h.handler(mock.Ctx)

				require.Equal(t, tc.expected, mock.Ctx.Response.StatusCode())

				if tc.expected != fasthttp.StatusOK {
					assert.Equal(t, "400 Bad Request", string(mock.Ctx.Response.Body()))
					assert.NotContains(t, string(mock.Ctx.Response.Body()), "other.example.net")

					return
				}

				if h.name == "OpenAPISpec" {
					var doc struct {
						Servers []struct {
							URL string `yaml:"url"`
						} `yaml:"servers"`
					}

					require.NoError(t, yaml.Unmarshal(mock.Ctx.Response.Body(), &doc))
					require.Len(t, doc.Servers, 1)
					assert.Equal(t, tc.proto+"://"+tc.host, doc.Servers[0].URL)
					assert.Equal(t, string(headerValueCacheControlETaggedAssets), string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderCacheControl)))
				} else {
					assert.Equal(t, middlewares.HeaderCacheControlNotStore, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderCacheControl)))
				}
			})
		}
	}
}

func TestETagRootURLShouldMatchPerRootURL(t *testing.T) {
	provider := loadProductionIndex(t)

	handler := ETagRootURL(ServeTemplatedOpenAPI(provider.GetAssetOpenAPISpecTemplate(), NewTemplatedFileOptions(&schema.Configuration{Server: schema.DefaultServerConfiguration})))

	serve := func(host string, etag []byte) *mocks.MockAutheliaCtx {
		mock := mocks.NewMockAutheliaCtx(t)

		mock.Ctx.Configuration.Server = schema.DefaultServerConfiguration

		mock.Ctx.Request.Header.SetMethod(fasthttp.MethodGet)
		mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
		mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, host)

		if etag != nil {
			mock.Ctx.Request.Header.SetBytesKV(headerIfNoneMatch, etag)
		}

		handler(mock.Ctx)

		return mock
	}

	first := serve("auth.example.com", nil)
	defer first.Close()

	require.Equal(t, fasthttp.StatusOK, first.Ctx.Response.StatusCode())

	etag := append([]byte(nil), first.Ctx.Response.Header.PeekBytes(headerETag)...)
	require.NotEmpty(t, etag)

	matched := serve("auth.example.com", etag)
	defer matched.Close()

	assert.Equal(t, fasthttp.StatusNotModified, matched.Ctx.Response.StatusCode())
	assert.Empty(t, matched.Ctx.Response.Body())
	assert.Equal(t, etag, matched.Ctx.Response.Header.PeekBytes(headerETag))

	other := serve("other.example.com", etag)
	defer other.Close()

	assert.Equal(t, fasthttp.StatusOK, other.Ctx.Response.StatusCode())
	assert.NotEqual(t, etag, other.Ctx.Response.Header.PeekBytes(headerETag))
	assert.Contains(t, string(other.Ctx.Response.Body()), "https://other.example.com")
}

func TestETagRootURLShouldHandleHEAD(t *testing.T) {
	provider := loadProductionIndex(t)

	handler := ETagRootURL(ServeTemplatedOpenAPI(provider.GetAssetOpenAPISpecTemplate(), NewTemplatedFileOptions(&schema.Configuration{Server: schema.DefaultServerConfiguration})))

	serve := func(method, host string, etag []byte) *mocks.MockAutheliaCtx {
		mock := mocks.NewMockAutheliaCtx(t)

		mock.Ctx.Configuration.Server = schema.DefaultServerConfiguration

		mock.Ctx.Request.Header.SetMethod(method)
		mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
		mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, host)

		if etag != nil {
			mock.Ctx.Request.Header.SetBytesKV(headerIfNoneMatch, etag)
		}

		handler(mock.Ctx)

		return mock
	}

	get := serve(fasthttp.MethodGet, "auth.example.com", nil)
	defer get.Close()

	require.Equal(t, fasthttp.StatusOK, get.Ctx.Response.StatusCode())

	body := append([]byte(nil), get.Ctx.Response.Body()...)
	etag := append([]byte(nil), get.Ctx.Response.Header.PeekBytes(headerETag)...)

	require.NotEmpty(t, body)
	require.NotEmpty(t, etag)

	testCases := []struct {
		name     string
		host     string
		etag     []byte
		expected int
	}{
		{"ShouldReturnTheETagOfTheGETRequest", "auth.example.com", nil, fasthttp.StatusOK},
		{"ShouldReturnNotModifiedWithAMatchingETag", "auth.example.com", etag, fasthttp.StatusNotModified},
		{"ShouldReturnTheETagWithAnotherETag", "auth.example.com", []byte(`"other"`), fasthttp.StatusOK},
		{"ShouldNotReturnAnETagForAnInvalidHost", `auth.example.com"><b>`, etag, fasthttp.StatusBadRequest},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := serve(fasthttp.MethodHead, tc.host, tc.etag)
			defer mock.Close()

			assert.True(t, mock.Ctx.IsHead(), "the request method must be restored")
			assert.Equal(t, tc.expected, mock.Ctx.Response.StatusCode())

			switch tc.expected {
			case fasthttp.StatusBadRequest:
				assert.Empty(t, mock.Ctx.Response.Header.PeekBytes(headerETag))
			default:
				assert.Equal(t, etag, mock.Ctx.Response.Header.PeekBytes(headerETag))
				assert.Equal(t, string(headerValueCacheControlETaggedAssets), string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderCacheControl)))
				assert.Empty(t, mock.Ctx.Response.Body())
			}

			if tc.expected == fasthttp.StatusOK {
				assert.True(t, mock.Ctx.Response.SkipBody)
				assert.Equal(t, len(body), mock.Ctx.Response.Header.ContentLength())
			}
		})
	}
}

func newProductionIndexMock(t *testing.T) *mocks.MockAutheliaCtx {
	mock := mocks.NewMockAutheliaCtx(t)

	mock.Ctx.Configuration.Server = schema.DefaultServerConfiguration
	mock.Ctx.Configuration.Session = schema.Session{Cookies: []schema.SessionCookie{{Domain: "example.com"}}}

	mock.ResetSessionProvider()

	mock.Ctx.Request.Header.SetMethod(fasthttp.MethodGet)
	mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
	mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "auth.example.com")
	mock.Ctx.Request.Header.Set("X-Forwarded-URI", "/")

	return mock
}

func loadProductionIndex(t *testing.T) *templates.Provider {
	// Produce the index the way the Vite build does: each %VITE_*% placeholder takes its value from the env file.
	index, err := os.ReadFile("../../web/index.html")
	require.NoError(t, err)

	env, err := os.ReadFile("../../web/.env.production")
	require.NoError(t, err)

	scanner := bufio.NewScanner(bytes.NewReader(env))

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		require.True(t, ok, line)

		index = bytes.ReplaceAll(index, []byte("%"+key+"%"), []byte(value))
	}

	require.NotContains(t, string(index), "%VITE_")

	spec, err := os.ReadFile(localOpenAPIPath)
	require.NoError(t, err)

	api, err := assets.ReadFile(templates.AssetPathAPIIndex)
	require.NoError(t, err)

	provider, err := templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, provider.LoadTemplatedAssets(fstest.MapFS{
		templates.AssetPathIndex:    {Data: index},
		templates.AssetPathAPIIndex: {Data: api},
		templates.AssetPathAPISpec:  {Data: spec},
	}))

	return provider
}

func parseHTMLElements(t *testing.T, body []byte) (elements []*html.Node) {
	doc, err := html.Parse(bytes.NewReader(body))
	require.NoError(t, err)

	for n := range doc.Descendants() {
		if n.Type == html.ElementNode {
			elements = append(elements, n)
		}
	}

	return elements
}

func elementNames(elements []*html.Node) (names []string) {
	for _, n := range elements {
		names = append(names, n.Data)
	}

	return names
}

func findElement(elements []*html.Node, name string) *html.Node {
	for _, n := range elements {
		if n.Data == name {
			return n
		}
	}

	return nil
}

func attrValue(n *html.Node, key string) string {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}

	return ""
}
