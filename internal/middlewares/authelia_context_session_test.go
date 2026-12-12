// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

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

	mock.Ctx.Request.Header.SetCookie("__Host-Http-authelia_session", newTestSessionCookie("a-session-which-cannot-be-opened"))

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
	ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, schema.Configuration{}, middlewares.NewProvidersBasic())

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
		expected fasthttp.CookieSameSite
	}{
		{"ShouldNotApplyWhenUnset", 0, fasthttp.CookieSameSiteDisabled},
		{"ShouldApplyDefault", http.SameSiteDefaultMode, fasthttp.CookieSameSiteDefaultMode},
		{"ShouldApplyLax", http.SameSiteLaxMode, fasthttp.CookieSameSiteLaxMode},
		{"ShouldApplyStrict", http.SameSiteStrictMode, fasthttp.CookieSameSiteStrictMode},
		{"ShouldApplyNone", http.SameSiteNoneMode, fasthttp.CookieSameSiteNoneMode},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			//nolint:gosec // The SameSite attribute is deliberately varied, including insecure values, to observe how each is applied.
			mock.Ctx.SetCookie(&http.Cookie{Name: "test", Value: "value", Domain: "example.com", Path: "/", Secure: true, HttpOnly: true, SameSite: tc.have})

			cookie := fasthttp.AcquireCookie()

			defer fasthttp.ReleaseCookie(cookie)

			cookie.SetKey("test")

			require.True(t, mock.Ctx.Response.Header.Cookie(cookie))

			assert.Equal(t, tc.expected, cookie.SameSite())
			assert.Equal(t, "value", string(cookie.Value()))
			assert.Equal(t, "value", string(mock.Ctx.Request.Header.Cookie("test")))
		})
	}
}

func TestAutheliaCtxClearCookieShouldExpireTheCookie(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.SetCookie(&http.Cookie{Name: "test", Value: "value", Domain: "example.com", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})

	mock.Ctx.ClearCookie(&http.Cookie{Name: "test", Value: "value", Domain: "example.com", Path: "/", Expires: time.Unix(0, 0), Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})

	cookie := fasthttp.AcquireCookie()

	defer fasthttp.ReleaseCookie(cookie)

	cookie.SetKey("test")

	require.True(t, mock.Ctx.Response.Header.Cookie(cookie))

	assert.Empty(t, cookie.Value())
	assert.Equal(t, "example.com", string(cookie.Domain()))
	assert.Equal(t, "/", string(cookie.Path()))
	assert.True(t, cookie.Secure())
	assert.True(t, cookie.HTTPOnly())
	assert.True(t, cookie.Expire().Before(time.Now()))
	assert.Empty(t, mock.Ctx.Request.Header.Cookie("test"))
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

			mock.Ctx.Request.Header.SetCookie("__Host-Http-authelia_session", tc.cookie)

			userSession, err := mock.Ctx.GetSession()

			require.NoError(t, err)
			assert.True(t, userSession.IsAnonymous())
			assert.Empty(t, userSession.PublicID)

			username := "john"

			userSession.PasswordResetUsername = &username

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			cookie := fasthttp.AcquireCookie()
			defer fasthttp.ReleaseCookie(cookie)

			cookie.SetKey("__Host-Http-authelia_session")

			require.True(t, mock.Ctx.Response.Header.Cookie(cookie))

			value := string(cookie.Value())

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

			mock.Ctx.Request.SetRequestURI(tc.have)

			var actual bool

			handler := func(_ *fasthttp.RequestCtx) {
				actual = mock.Ctx.IsAuthzEndpointRequest()
			}

			if tc.marked {
				handler = middlewares.AuthzEndpoint(handler)
			}

			handler(mock.Ctx.RequestCtx)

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

func TestAutheliaCtx_IsFirstPartyRequest(t *testing.T) {
	testCases := []struct {
		name     string
		site     string
		dest     string
		expected bool
	}{
		{"ShouldBeTrueForSameOrigin", "same-origin", "empty", true},
		{"ShouldBeTrueForSameOriginDocument", "same-origin", "document", true},
		{"ShouldBeTrueForSameOriginMixedCase", "Same-Origin", "Empty", true},
		{"ShouldBeTrueForUserInitiated", "none", "document", true},
		{"ShouldBeTrueForSameOriginWithoutDest", "same-origin", "", true},
		{"ShouldBeFalseForSameOriginIFrame", "same-origin", "iframe", false},
		{"ShouldBeFalseForSameOriginFrame", "same-origin", "frame", false},
		{"ShouldBeFalseForSameOriginObject", "same-origin", "object", false},
		{"ShouldBeFalseForSameOriginEmbed", "same-origin", "embed", false},
		{"ShouldBeFalseForSameOriginIFrameMixedCase", "same-origin", "IFrame", false},
		{"ShouldBeFalseForSameSite", "same-site", "empty", false},
		{"ShouldBeFalseForSameSiteDocument", "same-site", "document", false},
		{"ShouldBeFalseForSameSiteIFrame", "same-site", "iframe", false},
		{"ShouldBeFalseForCrossSite", "cross-site", "document", false},
		{"ShouldBeFalseForCrossSiteMixedCase", "Cross-Site", "empty", false},
		{"ShouldBeFalseWithoutSite", "", "document", false},
		{"ShouldBeFalseWithoutHeaders", "", "", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			if tc.site != "" {
				mock.Ctx.Request.Header.Set("Sec-Fetch-Site", tc.site)
			}

			if tc.dest != "" {
				mock.Ctx.Request.Header.Set("Sec-Fetch-Dest", tc.dest)
			}

			assert.Equal(t, tc.expected, mock.Ctx.IsFirstPartyRequest())
		})
	}
}

func TestAuthzEndpointShouldMarkTheRequestBehindStripPath(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	var actual bool

	handler := middlewares.AuthzEndpoint(middlewares.StripPath("/authelia")(func(_ *fasthttp.RequestCtx) {
		actual = mock.Ctx.IsAuthzEndpointRequest()
	}))

	mock.Ctx.Request.SetRequestURI("/authelia/api/verify")

	handler(mock.Ctx.RequestCtx)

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
