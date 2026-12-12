// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"net/http"
	"net/url"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/random"
)

func TestOpenIDConnectCheckSessionGET(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	setupTestOIDCSessionManagement(t, mock, true)

	mock.Ctx.Providers.Random = random.NewMathematical()
	mock.Ctx.Response.Header.Set(fasthttp.HeaderXFrameOptions, "DENY")

	rw, r := newTestOAuth2Request(t, fasthttp.MethodGet, "https://login.example.com:8080"+oidc.EndpointPathCheckSession, nil)

	OpenIDConnectCheckSessionGET(mock.Ctx, rw, r)

	require.Equal(t, http.StatusOK, rw.Code)

	body := rw.Body.String()

	matches := regexp.MustCompile(`<script nonce="([a-zA-Z0-9]{32})">`).FindStringSubmatch(body)

	require.Len(t, matches, 2)

	assert.Contains(t, rw.Header().Get(fasthttp.HeaderContentType), "text/html")
	assert.Equal(t, "no-store", rw.Header().Get(fasthttp.HeaderCacheControl))
	assert.Equal(t, "default-src 'none'; script-src 'nonce-"+matches[1]+"'; connect-src 'self'; base-uri 'none'; frame-ancestors *", rw.Header().Get(fasthttp.HeaderContentSecurityPolicy))
	assert.Empty(t, mock.Ctx.Response.Header.Peek(fasthttp.HeaderXFrameOptions))
	assert.Equal(t, "cross-origin", rw.Header().Get(fasthttp.HeaderCrossOriginResourcePolicy))
	assert.Equal(t, "require-corp", rw.Header().Get("Cross-Origin-Embedder-Policy"))
	assert.Contains(t, body, `"`+getTestUserAgentStateCookieName(t, mock)+`"`)
	assert.Contains(t, body, `"/api/oidc/check-session/origin"`)
}

func TestOpenIDConnectCheckSessionGETShouldReturnNotFoundWithoutSessionProvider(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	setupTestOIDCSessionManagement(t, mock, true)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "login.example.org")

	rw, r := newTestOAuth2Request(t, fasthttp.MethodGet, "https://login.example.org"+oidc.EndpointPathCheckSession, nil)

	OpenIDConnectCheckSessionGET(mock.Ctx, rw, r)

	assert.Equal(t, http.StatusNotFound, rw.Code)
}

func TestOpenIDConnectCheckSessionOriginGET(t *testing.T) {
	client := newTestOIDCAuthorizationCodeClient(t)

	uri, err := url.Parse(client.RedirectURIs[0])
	require.NoError(t, err)

	origin := uri.Scheme + "://" + uri.Host

	testCases := []struct {
		name     string
		clientID string
		origin   string
		expected int
	}{
		{"ShouldAllowRegisteredOrigin", client.ID, origin, http.StatusNoContent},
		{"ShouldRejectOtherOrigin", client.ID, "https://evil.example.org", http.StatusForbidden},
		{"ShouldRejectUnknownClient", "unknown", origin, http.StatusForbidden},
		{"ShouldRejectOriginWithPath", client.ID, origin + "/path", http.StatusForbidden},
		{"ShouldRejectMissingClient", "", origin, http.StatusBadRequest},
		{"ShouldRejectMissingOrigin", client.ID, "", http.StatusBadRequest},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			setupTestOIDCSessionManagement(t, mock, true)

			values := url.Values{}

			if tc.clientID != "" {
				values.Set(oidc.FormParameterClientID, tc.clientID)
			}

			if tc.origin != "" {
				values.Set("origin", tc.origin)
			}

			rw, r := newTestOAuth2Request(t, fasthttp.MethodGet, "https://login.example.com:8080"+oidc.EndpointPathCheckSessionOrigin, values)

			OpenIDConnectCheckSessionOriginGET(mock.Ctx, rw, r)

			assert.Equal(t, tc.expected, rw.Code)
			assert.Empty(t, rw.Body.String())
		})
	}
}
