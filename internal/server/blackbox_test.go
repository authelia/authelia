// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/templates"
)

var blackboxRouterPaths = []string{"", "/authelia"}

func serve(t *testing.T, srv any, ln net.Listener, isTLS bool) {
	t.Helper()

	s, ok := srv.(*http.Server)
	require.True(t, ok)

	done := make(chan struct{})

	go func() {
		defer close(done)

		if isTLS {
			_ = s.ServeTLS(ln, "", "")
		} else {
			_ = s.Serve(ln)
		}
	}()

	t.Cleanup(func() {
		_ = s.Shutdown(context.Background())

		<-done
	})
}

func newBlackboxServer(t *testing.T, routerPath string) (baseURL string) {
	t.Helper()

	config := &schema.Configuration{
		Server: schema.DefaultServerConfiguration,
	}

	address := schema.NewAddressFromNetworkPathValues(schema.AddressSchemeTCP, "127.0.0.1", 0, routerPath)

	config.Server.Address = &schema.AddressTCP{Address: address}

	providers := middlewares.NewProvidersBasic()
	providers.Random = random.NewMathematical()

	var err error

	providers.Templates, err = templates.New(templates.Config{})
	require.NoError(t, err)

	srv, ln, _, isTLS, err := New(config, providers)
	require.NoError(t, err)

	serve(t, srv, ln, isTLS)

	return fmt.Sprintf("http://%s%s", ln.Addr().String(), routerPath)
}

func newBlackboxClient() *http.Client {
	return &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{DisableKeepAlives: true},
	}
}

func blackboxDo(t *testing.T, method, target string, header http.Header) (res *http.Response, data []byte) {
	t.Helper()

	req, err := http.NewRequest(method, target, nil)
	require.NoError(t, err)

	for k, v := range header {
		req.Header[k] = v
	}

	res, err = newBlackboxClient().Do(req)
	require.NoError(t, err)

	defer res.Body.Close()

	data, err = io.ReadAll(res.Body)
	require.NoError(t, err)

	return res, data
}

func forEachBlackboxRouterPath(t *testing.T, f func(t *testing.T, routerPath, base string)) {
	t.Helper()

	for _, routerPath := range blackboxRouterPaths {
		t.Run("RouterPath"+strings.ReplaceAll(routerPath, "/", ""), func(t *testing.T) {
			f(t, routerPath, newBlackboxServer(t, routerPath))
		})
	}
}

func TestServerShouldServeIndexGETAndHEAD(t *testing.T) {
	forEachBlackboxRouterPath(t, func(t *testing.T, _, base string) {
		get, getBody := blackboxDo(t, http.MethodGet, base+"/", nil)

		assert.Equal(t, http.StatusOK, get.StatusCode)
		assert.Contains(t, get.Header.Get("Content-Type"), "text/html")
		assert.Equal(t, strconv.Itoa(len(getBody)), get.Header.Get("Content-Length"))

		head, headBody := blackboxDo(t, http.MethodHead, base+"/", nil)

		assert.Equal(t, http.StatusOK, head.StatusCode)
		assert.Equal(t, get.Header.Get("Content-Type"), head.Header.Get("Content-Type"))
		assert.Equal(t, get.Header.Get("Content-Length"), head.Header.Get("Content-Length"))
		assert.Empty(t, headBody)
	})
}

func TestServerShouldRedirectTrailingSlash(t *testing.T) {
	forEachBlackboxRouterPath(t, func(t *testing.T, routerPath, base string) {
		res, _ := blackboxDo(t, http.MethodGet, base+"/api/health/", nil)

		assert.Equal(t, http.StatusMovedPermanently, res.StatusCode)

		u, err := url.Parse(res.Header.Get("Location"))
		require.NoError(t, err)
		assert.Equal(t, routerPath+"/api/health", u.Path)

		res, _ = blackboxDo(t, http.MethodPost, base+"/api/firstfactor/", nil)

		assert.Equal(t, http.StatusPermanentRedirect, res.StatusCode)

		u, err = url.Parse(res.Header.Get("Location"))
		require.NoError(t, err)
		assert.Equal(t, routerPath+"/api/firstfactor", u.Path)
	})
}

func TestServerShouldAnswerAutomaticOPTIONS(t *testing.T) {
	forEachBlackboxRouterPath(t, func(t *testing.T, _, base string) {
		res, _ := blackboxDo(t, http.MethodOptions, base+"/api/health", nil)

		assert.Equal(t, http.StatusOK, res.StatusCode)
		assert.Contains(t, res.Header.Get("Allow"), "GET")
		assert.Contains(t, res.Header.Get("Allow"), "HEAD")
	})
}

func TestServerShouldReply405(t *testing.T) {
	forEachBlackboxRouterPath(t, func(t *testing.T, _, base string) {
		res, body := blackboxDo(t, http.MethodDelete, base+"/api/health", nil)

		assert.Equal(t, http.StatusMethodNotAllowed, res.StatusCode)
		assert.Equal(t, "405 Method Not Allowed", string(body))
		assert.Contains(t, res.Header.Get("Allow"), "GET")
	})
}

func TestServerShouldFallbackNotFoundToIndex(t *testing.T) {
	forEachBlackboxRouterPath(t, func(t *testing.T, _, base string) {
		_, indexBody := blackboxDo(t, http.MethodGet, base+"/", nil)

		res, body := blackboxDo(t, http.MethodGet, base+"/some/spa/route", nil)

		assert.Equal(t, http.StatusOK, res.StatusCode)
		assert.Contains(t, res.Header.Get("Content-Type"), "text/html")
		assert.Equal(t, string(indexBody), string(body))

		res, _ = blackboxDo(t, http.MethodGet, base+"/api/nonexistent", nil)

		assert.Equal(t, http.StatusNotFound, res.StatusCode)
	})
}

func TestServerShouldServeLocales(t *testing.T) {
	forEachBlackboxRouterPath(t, func(t *testing.T, _, base string) {
		for path, status := range map[string]int{
			"/locales/en/portal.json":    http.StatusOK,
			"/locales/en-US/portal.json": http.StatusOK,
			"/locales/EN/portal.json":    http.StatusNotFound,
		} {
			res, body := blackboxDo(t, http.MethodGet, base+path, nil)

			assert.Equal(t, status, res.StatusCode, path)

			if status == http.StatusOK {
				assert.Contains(t, res.Header.Get("Content-Type"), "application/json", path)
				assert.True(t, json.Valid(body), path)
			}
		}
	})
}

func TestServerShouldServeStaticCatchAll(t *testing.T) {
	forEachBlackboxRouterPath(t, func(t *testing.T, _, base string) {
		res, _ := blackboxDo(t, http.MethodGet, base+"/static/js/missing.js", nil)

		assert.Equal(t, http.StatusNotFound, res.StatusCode)

		res, _ = blackboxDo(t, http.MethodHead, base+"/static/js/missing.js", nil)

		assert.Equal(t, http.StatusNotFound, res.StatusCode)

		res, _ = blackboxDo(t, http.MethodGet, base+"/api/openapi.yml", nil)

		assert.Equal(t, http.StatusOK, res.StatusCode)
	})
}

func TestServerShouldReply431OnLargeHeaders(t *testing.T) {
	forEachBlackboxRouterPath(t, func(t *testing.T, _, base string) {
		res, _ := blackboxDo(t, http.MethodGet, base+"/", http.Header{"X-Large": {strings.Repeat("a", 16*1024)}})

		assert.Equal(t, http.StatusRequestHeaderFieldsTooLarge, res.StatusCode)
	})
}

func TestServerShouldReply413OnLargeBody(t *testing.T) {
	forEachBlackboxRouterPath(t, func(t *testing.T, _, base string) {
		u, err := url.Parse(base)
		require.NoError(t, err)

		conn, err := net.Dial("tcp", u.Host)
		require.NoError(t, err)

		defer conn.Close()

		require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

		_, err = fmt.Fprintf(conn, "POST %s/api/firstfactor HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nContent-Length: 4194305\r\n\r\n", u.Path, u.Host)
		require.NoError(t, err)

		res, err := http.ReadResponse(bufio.NewReader(conn), nil)
		require.NoError(t, err)

		defer res.Body.Close()

		assert.Equal(t, http.StatusRequestEntityTooLarge, res.StatusCode)
	})
}

func newBlackboxAuthzServer(t *testing.T, routerPath string, mutate func(config *schema.Configuration)) (baseURL string) {
	t.Helper()

	config := &schema.Configuration{
		Server: schema.DefaultServerConfiguration,
	}

	address := schema.NewAddressFromNetworkPathValues(schema.AddressSchemeTCP, "127.0.0.1", 0, routerPath)

	config.Server.Address = &schema.AddressTCP{Address: address}
	config.Session.Cookies = []schema.SessionCookie{
		{
			SessionCookieCommon: schema.SessionCookieCommon{
				Name:       "authelia_session",
				RememberMe: schema.DefaultSessionConfiguration.RememberMe,
				Expiration: schema.DefaultSessionConfiguration.Expiration,
			},
			Domain: "example.com",
		},
	}
	config.AccessControl.DefaultPolicy = "one_factor"

	if mutate != nil {
		mutate(config)
	}

	providers := middlewares.NewProvidersBasic()
	providers.Random = random.NewMathematical()

	var err error

	providers.Templates, err = templates.New(templates.Config{})
	require.NoError(t, err)

	providers.Session, err = mocks.NewSessionProvider(config, providers.Clock, providers.Random)
	require.NoError(t, err)

	providers.Authorizer = authorization.NewAuthorizer(config)
	providers.UserProvider = mocks.NewMockUserProvider(gomock.NewController(t))
	providers.UserAttributeResolver = expression.NewUserAttributes(config)

	srv, ln, _, isTLS, err := New(config, providers)
	require.NoError(t, err)

	serve(t, srv, ln, isTLS)

	scheme := "http"

	if isTLS {
		scheme = "https"
	}

	return fmt.Sprintf("%s://%s%s", scheme, ln.Addr().String(), routerPath)
}

func newBlackboxCertificate(t *testing.T) (certificate, key string) {
	t.Helper()

	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)
	require.NoError(t, err)

	keyDER, err := x509.MarshalECPrivateKey(privateKey)
	require.NoError(t, err)

	dir := t.TempDir()

	certificate, key = filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key")

	require.NoError(t, os.WriteFile(certificate, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	require.NoError(t, os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))

	return certificate, key
}

func newBlackboxH2CClient() *http.Client {
	protocols := &http.Protocols{}

	protocols.SetUnencryptedHTTP2(true)

	return &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{Protocols: protocols},
	}
}

type blackboxZeroReader struct{}

func (blackboxZeroReader) Read(p []byte) (n int, err error) {
	for i := range p {
		p[i] = '0'
	}

	return len(p), nil
}

func TestServerShouldServeH2C(t *testing.T) {
	forEachBlackboxRouterPath(t, func(t *testing.T, _, base string) {
		res, err := newBlackboxH2CClient().Get(base + "/api/health")
		require.NoError(t, err)

		defer res.Body.Close()

		assert.Equal(t, http.StatusOK, res.StatusCode)
		assert.Equal(t, 2, res.ProtoMajor)
	})
}

func TestServerShouldServeHTTP1(t *testing.T) {
	forEachBlackboxRouterPath(t, func(t *testing.T, _, base string) {
		res, _ := blackboxDo(t, http.MethodGet, base+"/api/health", nil)

		assert.Equal(t, http.StatusOK, res.StatusCode)
		assert.Equal(t, 1, res.ProtoMajor)
	})
}

func TestServerShouldServeH2OverTLS(t *testing.T) {
	certificate, key := newBlackboxCertificate(t)

	for _, routerPath := range blackboxRouterPaths {
		t.Run("RouterPath"+strings.ReplaceAll(routerPath, "/", ""), func(t *testing.T) {
			base := newBlackboxAuthzServer(t, routerPath, func(config *schema.Configuration) {
				config.Server.TLS.Certificate, config.Server.TLS.Key = certificate, key
			})

			client := &http.Client{Transport: &http.Transport{
				TLSClientConfig:   &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // Test only.
				ForceAttemptHTTP2: true,
			}}

			res, err := client.Get(base + "/api/health")
			require.NoError(t, err)

			defer res.Body.Close()

			assert.Equal(t, http.StatusOK, res.StatusCode)
			assert.Equal(t, 2, res.ProtoMajor)
			require.NotNil(t, res.TLS)
			assert.Equal(t, "h2", res.TLS.NegotiatedProtocol)

			res, err = (&http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}).Get(base + "/api/health") //nolint:gosec // Test only.
			require.NoError(t, err)

			defer res.Body.Close()

			assert.Equal(t, http.StatusOK, res.StatusCode)
			assert.Equal(t, 1, res.ProtoMajor)
		})
	}
}

func TestServerShouldReply413OverH2C(t *testing.T) {
	for _, routerPath := range blackboxRouterPaths {
		t.Run("RouterPath"+strings.ReplaceAll(routerPath, "/", ""), func(t *testing.T) {
			base := newBlackboxAuthzServer(t, routerPath, nil)

			req, err := http.NewRequest(http.MethodPost, base+"/api/firstfactor", io.LimitReader(blackboxZeroReader{}, 70000))
			require.NoError(t, err)

			req.Host = "login.example.com"
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json")

			res, err := newBlackboxH2CClient().Do(req)
			require.NoError(t, err)

			defer res.Body.Close()

			assert.Equal(t, int64(0), req.ContentLength)
			assert.Equal(t, 2, res.ProtoMajor)
			assert.Equal(t, http.StatusRequestEntityTooLarge, res.StatusCode)
		})
	}
}

func TestServerShouldNotNormalizePathsBeforeRouting(t *testing.T) {
	forEachBlackboxRouterPath(t, func(t *testing.T, routerPath, base string) {
		u, err := url.Parse(base)
		require.NoError(t, err)

		for target, status := range map[string]int{
			routerPath + "/api//health":       http.StatusNotFound,
			routerPath + "/api/./health":      http.StatusNotFound,
			routerPath + "/api/x/../health":   http.StatusNotFound,
			"/authelia/../api/health":         http.StatusNotFound,
			routerPath + "/api//health/":      http.StatusNotFound,
			routerPath + "/api/health":        http.StatusOK,
			routerPath + "//":                 http.StatusOK,
			routerPath + "/some//spa/../path": http.StatusOK,
		} {
			res := blackboxRawDo(t, u.Host, http.MethodGet, target)

			assert.Equal(t, status, res.StatusCode, target)
			assert.Empty(t, res.Header.Get("Location"), target)
		}
	})
}

func TestServerShouldNotDecodeAuthzPathBeforeAuthorization(t *testing.T) {
	for _, routerPath := range blackboxRouterPaths {
		t.Run("RouterPath"+strings.ReplaceAll(routerPath, "/", ""), func(t *testing.T) {
			base := newBlackboxAuthzServer(t, routerPath, func(config *schema.Configuration) {
				config.AccessControl.Rules = []schema.AccessControlRule{
					{Domains: []string{"app.example.com"}, Resources: []regexp.Regexp{*regexp.MustCompile(`^/public`)}, Policy: "bypass"},
					{Domains: []string{"app.example.com"}, Resources: []regexp.Regexp{*regexp.MustCompile(`^/admin`)}, Policy: "deny"},
					{Domains: []string{"app.example.com"}, Resources: []regexp.Regexp{*regexp.MustCompile(`^/p q$`)}, Policy: "bypass"},
					{Domains: []string{"app.example.com"}, Resources: []regexp.Regexp{*regexp.MustCompile(`^/p%20q$`)}, Policy: "deny"},
				}
			})

			testCases := []struct {
				name   string
				target string
				header http.Header
				status int
			}{
				{"ShouldAllowPublic", "/api/authz/ext-authz//public", nil, http.StatusOK},
				{"ShouldDenyAdmin", "/api/authz/ext-authz//admin", nil, http.StatusForbidden},
				{"ShouldDenyEncodedQuestionMarkDotSegments", "/api/authz/ext-authz//public%3F/../../admin", nil, http.StatusForbidden},
				{"ShouldDenyLowerEncodedQuestionMarkDotSegments", "/api/authz/ext-authz//public%3f/../../admin", nil, http.StatusForbidden},
				{"ShouldDenyEncodedQuestionMarkDotSegmentsWithQuery", "/api/authz/ext-authz//public%3F/../../admin?x=1", nil, http.StatusForbidden},
				{"ShouldDenyEncodedHashDotSegments", "/api/authz/ext-authz//public%23/../../admin", nil, http.StatusForbidden},
				{"ShouldDenyDotSegments", "/api/authz/ext-authz//public/../admin", nil, http.StatusForbidden},
				{"ShouldDecodeSpaceOnce", "/api/authz/ext-authz//p%20q", nil, http.StatusOK},
				{"ShouldNotDecodePercentTwice", "/api/authz/ext-authz//p%2520q", nil, http.StatusForbidden},
				{"ShouldIgnoreLegacyPath", "/api/verify//public%3F/../../admin", http.Header{"X-Forwarded-Uri": {"/admin"}}, http.StatusForbidden},
				{"ShouldIgnoreLegacyPathHash", "/api/verify//public%23/../../admin", http.Header{"X-Forwarded-Uri": {"/admin"}}, http.StatusForbidden},
			}

			for _, tc := range testCases {
				t.Run(tc.name, func(t *testing.T) {
					req, err := http.NewRequest(http.MethodGet, base+tc.target, nil)
					require.NoError(t, err)

					req.Host = "app.example.com"
					req.Header.Set("X-Forwarded-Proto", "https")
					req.Header.Set("X-Forwarded-Host", "app.example.com")
					req.Header.Set("X-Forwarded-Method", http.MethodGet)
					req.Header.Set("X-Authelia-URL", "https://auth.example.com/")

					for k, v := range tc.header {
						req.Header[k] = v
					}

					assert.Equal(t, routerPath+tc.target, req.URL.RequestURI())

					res, err := newBlackboxClient().Do(req)
					require.NoError(t, err)

					defer res.Body.Close()

					assert.Equal(t, tc.status, res.StatusCode)
				})
			}
		})
	}
}

func TestServerShouldParseQueryArgumentsLeniently(t *testing.T) {
	for _, routerPath := range blackboxRouterPaths {
		t.Run("RouterPath"+strings.ReplaceAll(routerPath, "/", ""), func(t *testing.T) {
			base := newBlackboxAuthzServer(t, routerPath, nil)

			testCases := []struct {
				name     string
				query    string
				header   http.Header
				status   int
				location string
			}{
				{"ShouldKeepSemicolonInQuery", "?rd=https://login.example.com/?x=a;b", nil, http.StatusFound, "https://login.example.com/?rd=https%3A%2F%2Fapp.example.com%2F&rm=GET"},
				{"ShouldKeepEncodedSemicolonInQuery", "?rd=https%3A%2F%2Flogin.example.com%2F%3Fx%3Da;b", nil, http.StatusFound, "https://login.example.com/?rd=https%3A%2F%2Fapp.example.com%2F&rm=GET"},
				{"ShouldKeepInvalidEscapeInQuery", "?rd=https://login.example.com/?x=%zz", nil, http.StatusFound, "https://login.example.com/?rd=https%3A%2F%2Fapp.example.com%2F&rm=GET"},
				{"ShouldKeepSemicolonInPath", "?rd=https://login.example.com/a;b", nil, http.StatusUnauthorized, ""},
				{"ShouldPreferInvalidQueryOverHeader", "?rd=https://login.example.com/%zz&y=1", http.Header{"X-Authelia-URL": {"https://auth.example.com/"}}, http.StatusUnauthorized, ""},
				{"ShouldIgnoreSemicolonInOtherArgs", "?x=1;y=2&rd=https://login.example.com/", nil, http.StatusFound, "https://login.example.com/?rd=https%3A%2F%2Fapp.example.com%2F&rm=GET"},
			}

			for _, tc := range testCases {
				t.Run(tc.name, func(t *testing.T) {
					header := http.Header{"X-Original-URL": {"https://app.example.com/"}, "Accept": {"text/html"}}

					for k, v := range tc.header {
						header[k] = v
					}

					res, _ := blackboxDo(t, http.MethodGet, base+"/api/verify"+tc.query, header)

					assert.Equal(t, tc.status, res.StatusCode)
					assert.Equal(t, tc.location, res.Header.Get("Location"))
				})
			}
		})
	}
}

func TestServerShouldTrustUnixSocketPeers(t *testing.T) {
	dir, err := os.MkdirTemp("", "authelia")
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = os.RemoveAll(dir)
	})

	_, network, err := net.ParseCIDR("10.0.0.0/8")
	require.NoError(t, err)

	trusted := schema.ServerHeadersTrustedProxies{Enable: true, Networks: []*net.IPNet{network}}

	socket := filepath.Join(dir, "authelia.sock")

	address, err := schema.NewAddress("unix://" + socket)
	require.NoError(t, err)

	newBlackboxAuthzServer(t, "", func(config *schema.Configuration) {
		config.Server.Address = &schema.AddressTCP{Address: *address}
		config.Server.Headers.TrustedProxies = trusted
	})

	baseTCP := newBlackboxAuthzServer(t, "", func(config *schema.Configuration) {
		config.Server.Headers.TrustedProxies = trusted
	})

	clientUnix := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socket)
			},
		},
	}

	testCases := []struct {
		name     string
		client   *http.Client
		base     string
		status   int
		location string
	}{
		{"ShouldTrustUnixSocketPeer", clientUnix, "http://unix", http.StatusFound, "https://login.example.com/?rd=https%3A%2F%2Fapp.example.com%2F&rm=GET"},
		{"ShouldNotTrustUntrustedTCPPeer", newBlackboxClient(), baseTCP, http.StatusUnauthorized, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, tc.base+"/api/verify?rd=https://login.example.com/", nil)
			require.NoError(t, err)

			req.Header.Set("X-Original-URL", "https://app.example.com/")
			req.Header.Set("Accept", "text/html")

			res, err := tc.client.Do(req)
			require.NoError(t, err)

			defer res.Body.Close()

			assert.Equal(t, tc.status, res.StatusCode)
			assert.Equal(t, tc.location, res.Header.Get("Location"))
		})
	}
}

func blackboxRawDo(t *testing.T, host, method, target string) (res *http.Response) {
	t.Helper()

	conn, err := net.Dial("tcp", host)
	require.NoError(t, err)

	defer conn.Close()

	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	_, err = fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", method, target, host)
	require.NoError(t, err)

	res, err = http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: method})
	require.NoError(t, err)

	_, err = io.Copy(io.Discard, res.Body)
	require.NoError(t, err)

	require.NoError(t, res.Body.Close())

	return res
}

func TestServerShouldApplyRequestBodyLimits(t *testing.T) {
	for _, routerPath := range blackboxRouterPaths {
		t.Run("RouterPath"+strings.ReplaceAll(routerPath, "/", ""), func(t *testing.T) {
			base := newBlackboxAuthzServer(t, routerPath, nil)

			testCases := []struct {
				name   string
				path   string
				size   int
				status int
			}{
				{"ShouldAllowAPIBodyAtLimit", "/api/checks/safe-redirection", 65536, http.StatusUnauthorized},
				{"ShouldRejectAPIBodyOverLimit", "/api/checks/safe-redirection", 65537, http.StatusRequestEntityTooLarge},
				{"ShouldRejectAPIBodyOverLimitBeforeCSRF", "/api/firstfactor", 65537, http.StatusRequestEntityTooLarge},
				{"ShouldNotApplyAPILimitToAuthz", "/api/verify", 65537, http.StatusUnauthorized},
			}

			for _, tc := range testCases {
				t.Run(tc.name, func(t *testing.T) {
					req, err := http.NewRequest(http.MethodPost, base+tc.path, strings.NewReader(strings.Repeat("0", tc.size)))
					require.NoError(t, err)

					req.Host = "login.example.com"
					req.Header.Set("Content-Type", "application/json")
					req.Header.Set("X-Original-URL", "https://app.example.com/")

					res, err := newBlackboxClient().Do(req)
					require.NoError(t, err)

					defer res.Body.Close()

					assert.Equal(t, tc.status, res.StatusCode)
				})
			}
		})
	}
}

func TestServerShouldApplyConfiguredRequestBodyLimit(t *testing.T) {
	base := newBlackboxAuthzServer(t, "", func(config *schema.Configuration) {
		config.Server.Limits.RequestBody = 1024
	})

	testCases := []struct {
		name     string
		size     int
		rejected bool
	}{
		{"ShouldRejectOverConfiguredLimit", 2048, true},
		{"ShouldAllowUnderConfiguredLimit", 512, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodPost, base+"/api/firstfactor", strings.NewReader(strings.Repeat("0", tc.size)))
			require.NoError(t, err)

			req.Host = "login.example.com"
			req.Header.Set("Content-Type", "application/json")

			res, err := newBlackboxClient().Do(req)
			require.NoError(t, err)

			defer res.Body.Close()

			assert.Equal(t, tc.rejected, res.StatusCode == http.StatusRequestEntityTooLarge)
		})
	}
}

func TestServerShouldAllowDefaultRequestBodyLimitOutsideAPI(t *testing.T) {
	base := newBlackboxAuthzServer(t, "", nil)

	req, err := http.NewRequest(http.MethodPost, base+"/api/verify", strings.NewReader(strings.Repeat("0", 65537)))
	require.NoError(t, err)

	req.Host = "login.example.com"
	req.Header.Set("X-Original-URL", "https://app.example.com/")

	res, err := newBlackboxClient().Do(req)
	require.NoError(t, err)

	defer res.Body.Close()

	assert.Equal(t, http.StatusUnauthorized, res.StatusCode)
}
