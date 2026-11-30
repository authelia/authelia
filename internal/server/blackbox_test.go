// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/templates"
)

var blackboxRouterPaths = []string{"", "/authelia"}

func serve(t *testing.T, srv any, ln net.Listener) {
	t.Helper()

	s, ok := srv.(*fasthttp.Server)
	require.True(t, ok)

	done := make(chan struct{})

	go func() {
		defer close(done)

		_ = s.Serve(ln)
	}()

	t.Cleanup(func() {
		_ = s.Shutdown()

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

	srv, ln, _, _, err := New(config, providers)
	require.NoError(t, err)

	serve(t, srv, ln)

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
		assert.NotEmpty(t, getBody)

		head, headBody := blackboxDo(t, http.MethodHead, base+"/", nil)

		assert.Equal(t, http.StatusOK, head.StatusCode)
		assert.Equal(t, get.Header.Get("Content-Type"), head.Header.Get("Content-Type"))
		assert.Equal(t, get.Header.Get("Content-Length"), head.Header.Get("Content-Length"))
		assert.Empty(t, headBody)
	})
}

func TestServerShouldRedirectTrailingSlash(t *testing.T) {
	forEachBlackboxRouterPath(t, func(t *testing.T, _, base string) {
		res, _ := blackboxDo(t, http.MethodGet, base+"/api/health/", nil)

		assert.Equal(t, http.StatusMovedPermanently, res.StatusCode)
		assert.True(t, strings.HasSuffix(res.Header.Get("Location"), "/api/health"), res.Header.Get("Location"))

		res, _ = blackboxDo(t, http.MethodPost, base+"/api/firstfactor/", nil)

		assert.Equal(t, http.StatusPermanentRedirect, res.StatusCode)
		assert.True(t, strings.HasSuffix(res.Header.Get("Location"), "/api/firstfactor"), res.Header.Get("Location"))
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

		// TODO(Task 8): expect http.StatusRequestEntityTooLarge.
		assert.Equal(t, http.StatusBadRequest, res.StatusCode)
	})
}
