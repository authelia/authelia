// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/cache"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestAutheliaCtxShouldFallBackToADefaultSessionWhenTheSessionCannotBeOpened(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	provider, err := session.NewProvider(&mock.Ctx.Configuration, mocks.NewTestSessionHMACKeys(), mock.Ctx.Providers.Clock, mock.Ctx.Providers.Random, &mismatchedSessionRepository{Repository: cache.NewSessionRepository(cache.NewMemory())})
	require.NoError(t, err)

	mock.Ctx.Providers.Session = provider

	setTestRequestCookie(mock.Ctx.Request, "__Host-Http-authelia_session", newTestSessionCookie("a-session-which-cannot-be-opened"))

	userSession, err := mock.Ctx.GetSession()

	require.NoError(t, err)

	assert.True(t, userSession.IsAnonymous())
	assert.Equal(t, "example.com", userSession.CookieDomain)

	mock.AssertLastLogMessage(t, "Unable to retrieve user session", "error occurred getting session: signature does not match the session identifier")
}

func TestAutheliaCtxShouldResolveTheSessionFromTheRequestDomain(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	manager, err := mock.Ctx.GetSessionManagerByTargetURI(&url.URL{Scheme: "https", Host: "app.example.com"})

	require.NoError(t, err)
	require.NotNil(t, manager)

	assert.Equal(t, "example.com", manager.GetSessionConfig().Domain)
	assert.Equal(t, "example.com", mock.Ctx.NewSession().CookieDomain)
	assert.Equal(t, "example.com", mock.Ctx.GetSessionConfig().Domain)

	userSession := session.NewUserSession("john")
	userSession.CookieDomain = "example.com"

	require.NoError(t, mock.Ctx.SaveSession(&userSession))
	require.NoError(t, mock.Ctx.DestroySession())
}

func TestAutheliaCtxShouldReturnDefaultsWhenTheSessionProviderIsUnavailable(t *testing.T) {
	ctx := middlewares.NewAutheliaCtx(middlewares.NewResponse(), httptest.NewRequest(http.MethodGet, "/", nil), schema.Configuration{}, middlewares.NewProvidersBasic())

	userSession := ctx.NewSession()

	assert.True(t, userSession.IsAnonymous())
	assert.Equal(t, schema.SessionCookie{}, ctx.GetSessionConfig())

	manager, err := ctx.GetSessionManagerByTargetURI(&url.URL{Scheme: "https", Host: "app.example.com"})

	assert.Nil(t, manager)
	assert.EqualError(t, err, "unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://app.example.com'")
}

func TestAutheliaCtxSetCookieShouldApplySameSite(t *testing.T) {
	testCases := []struct {
		name     string
		have     http.SameSite
		expected http.SameSite
	}{
		{"ShouldNotApplyWhenUnset", 0, 0},
		{"ShouldApplyDefault", http.SameSiteDefaultMode, 0},
		{"ShouldApplyLax", http.SameSiteLaxMode, http.SameSiteLaxMode},
		{"ShouldApplyStrict", http.SameSiteStrictMode, http.SameSiteStrictMode},
		{"ShouldApplyNone", http.SameSiteNoneMode, http.SameSiteNoneMode},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			//nolint:gosec // The SameSite attribute is deliberately varied, including insecure values, to observe how each is applied.
			mock.Ctx.SetCookie(&http.Cookie{Name: "test", Value: "value", Domain: "example.com", Path: "/", Secure: true, HttpOnly: true, SameSite: tc.have})

			cookie := responseCookie(mock.Ctx.Response, "test")

			require.NotNil(t, cookie)

			assert.Equal(t, tc.expected, cookie.SameSite)
			assert.Equal(t, "value", cookie.Value)

			requestCookie, err := mock.Ctx.Request.Cookie("test")

			require.NoError(t, err)
			assert.Equal(t, "value", requestCookie.Value)
		})
	}
}

func TestAutheliaCtxClearCookieShouldExpireTheCookie(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.SetCookie(&http.Cookie{Name: "test", Value: "value", Domain: "example.com", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})

	mock.Ctx.ClearCookie(&http.Cookie{Name: "test", Value: "value", Domain: "example.com", Path: "/", Expires: time.Unix(0, 0), Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})

	cookie := responseCookie(mock.Ctx.Response, "test")

	require.NotNil(t, cookie)

	assert.Empty(t, cookie.Value)
	assert.Equal(t, "example.com", cookie.Domain)
	assert.Equal(t, "/", cookie.Path)
	assert.True(t, cookie.Secure)
	assert.True(t, cookie.HttpOnly)
	assert.True(t, cookie.Expires.Before(time.Now()))

	for _, requestCookie := range mock.Ctx.Request.Cookies() {
		if requestCookie.Name == "test" {
			assert.Empty(t, requestCookie.Value)
		}
	}
}

func TestAutheliaCtxShouldTreatAnInvalidSessionCookieAsANewAnonymousSession(t *testing.T) {
	testCases := []struct {
		name   string
		cookie string
	}{
		{"ShouldHandleNonBase64", "not!valid"},
		{"ShouldHandlePaddedBase64URL", base64.URLEncoding.EncodeToString(make([]byte, 32))},
		{"ShouldHandleStandardBase64", "++++++++++++++++++++++++++++++++++++++++++8"},
		{"ShouldHandleShortIdentifier", base64.RawURLEncoding.EncodeToString([]byte("a"))},
		{"ShouldHandleLongIdentifier", base64.RawURLEncoding.EncodeToString(make([]byte, 33))},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			setTestRequestCookie(mock.Ctx.Request, "__Host-Http-authelia_session", tc.cookie)

			userSession, err := mock.Ctx.GetSession()

			require.NoError(t, err)
			assert.True(t, userSession.IsAnonymous())
			assert.Empty(t, userSession.PublicID)

			username := "john"

			userSession.PasswordResetUsername = &username

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			cookie := responseCookie(mock.Ctx.Response, "__Host-Http-authelia_session")

			require.NotNil(t, cookie)

			value := cookie.Value

			assert.NotEqual(t, tc.cookie, value)

			id, err := base64.RawURLEncoding.DecodeString(value)

			require.NoError(t, err)
			assert.Len(t, id, 32)
		})
	}
}

func TestAutheliaCtx_IsAuthzEndpointRequest(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		marked   bool
		expected bool
	}{
		{"ShouldHandleMarkedLegacy", "/api/verify", true, true},
		{"ShouldHandleMarkedAuthz", "/api/authz/forward-auth", true, true},
		{"ShouldHandleMarkedOtherPath", "/api/state", true, true},
		{"ShouldNotHandleUnmarkedLegacy", "/api/verify", false, false},
		{"ShouldNotHandleUnmarkedAuthz", "/api/authz/forward-auth", false, false},
		{"ShouldNotHandleUnmarkedPortal", "/", false, false},
		{"ShouldNotHandleUnmarkedAPI", "/api/state", false, false},
		{"ShouldNotHandleUnmarkedEncodedTraversalToLegacy", "/api/secondfactor/webauthn/credential/..%2f..%2f..%2f..%2fapi%2fverify", false, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.SetRequestURI(tc.have)

			var actual bool

			var handler http.Handler = http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
				actual = mock.Ctx.IsAuthzEndpointRequest()
			})

			if tc.marked {
				handler = middlewares.AuthzEndpoint(handler)
			}

			handler.ServeHTTP(mock.Ctx.Response, mock.Ctx.Request)

			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestAutheliaCtx_IsAuthzEndpointRequestShouldIgnoreAnUnexpectedValue(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.SetUserValue(middlewares.UserValueKeyAuthzEndpoint, "true")

	assert.False(t, mock.Ctx.IsAuthzEndpointRequest())

	mock.Ctx.SetUserValue(middlewares.UserValueKeyAuthzEndpoint, false)

	assert.False(t, mock.Ctx.IsAuthzEndpointRequest())
}

func TestAuthzEndpointShouldMarkTheRequestBehindStripPath(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	var actual bool

	handler := middlewares.AuthzEndpoint(middlewares.StripPath("/authelia")(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		actual = mock.Ctx.IsAuthzEndpointRequest()
	})))

	mock.SetRequestURI("/authelia/api/verify")

	handler.ServeHTTP(mock.Ctx.Response, mock.Ctx.Request)

	assert.True(t, actual)
}

func newTestSessionCookie(label string) string {
	id := sha256.Sum256([]byte(label))

	return base64.RawURLEncoding.EncodeToString(id[:])
}

type mismatchedSessionRepository struct {
	session.Repository
}

func (r *mismatchedSessionRepository) Get(_ context.Context, _, _ string) (record session.Record, err error) {
	return session.NewRecord("a-signature-which-was-not-requested", []byte("data")), nil
}
