// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/federation"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
)

const (
	testFederationPrimaryDomain   = "example.com"
	testFederationSecondaryDomain = "example2.com"
	testFederationPrimaryHost     = "login.example.com:8080"
	testFederationSecondaryHost   = "auth.example2.com"
)

type testFederationCookie struct {
	Name     string
	Value    string
	Path     string
	Domain   string
	MaxAge   int
	Secure   bool
	HTTPOnly bool
	SameSite fasthttp.CookieSameSite
	Expires  time.Time
}

type testFederationEnv struct {
	t         *testing.T
	mock      *mocks.MockAutheliaCtx
	config    schema.Configuration
	clock     *clock.Fixed
	providers middlewares.Providers
	store     *federation.MemoryStore
}

func testFederationMustParseURL(value string) *url.URL {
	u, err := url.Parse(value)
	if err != nil {
		panic(err)
	}

	return u
}

func newTestFederationEnv(t *testing.T, mutate ...func(config *schema.Configuration)) *testFederationEnv {
	t.Helper()

	mock := mocks.NewMockAutheliaCtx(t)

	config := mock.Ctx.Configuration
	config.Session.Secret = "test-federation-session-secret-with-sufficient-length"

	for i := range config.Session.Cookies {
		config.Session.Cookies[i].SameSite = "lax"
		config.Session.Cookies[i].Inactivity = time.Minute * 5
		config.Session.Cookies[i].Expiration = time.Hour
		config.Session.Cookies[i].RememberMe = time.Hour * 24 * 30
	}

	config.Session.Cookies[1].AutheliaURL = testFederationMustParseURL("https://auth.example2.com")
	config.Session.Cookies[1].Federation = &schema.SessionCookieFederation{
		Enabled:             true,
		AutoRedirect:        true,
		UpstreamAutheliaURL: testFederationMustParseURL("https://login.example.com:8080"),
		CodeTTL:             schema.DefaultSessionCookieFederationCodeTTL,
	}

	for _, m := range mutate {
		m(&config)
	}

	clockProvider := clock.NewFixed(time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC))
	providers := mock.Ctx.Providers
	providers.Clock = clockProvider
	providers.Federation = federation.NewMemoryStore()

	provider, err := mocks.NewSessionProvider(&config, clockProvider, providers.Random)
	require.NoError(t, err)

	providers.Session = provider

	return &testFederationEnv{
		t:         t,
		mock:      mock,
		config:    config,
		clock:     clockProvider,
		providers: providers,
		store:     providers.Federation.(*federation.MemoryStore),
	}
}

func (e *testFederationEnv) request(host, uri string, jar map[string]string) *middlewares.AutheliaCtx {
	e.t.Helper()

	request := &fasthttp.RequestCtx{}
	request.Request.Header.SetMethod(fasthttp.MethodGet)
	request.Request.SetRequestURI(uri)
	request.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
	request.Request.Header.Set(fasthttp.HeaderXForwardedHost, host)

	for name, value := range jar {
		request.Request.Header.SetCookie(name, value)
	}

	return middlewares.NewAutheliaCtx(request, e.config, e.providers)
}

func (e *testFederationEnv) saveSession(domain, host, username string, twoFactor bool) (jar map[string]string, userSession *session.UserSession) {
	e.t.Helper()

	strategy, err := e.providers.Session.GetStrategy(domain)
	require.NoError(e.t, err)

	ctx := e.request(host, "/", nil)
	us := strategy.New(username)
	now := e.clock.Now()
	us.SetOneFactorPassword(now, true)
	if twoFactor {
		us.SetTwoFactorTOTP(now)
	}

	require.NoError(e.t, strategy.Save(ctx, &us))

	jar = map[string]string{}
	testFederationApplyResponseCookies(jar, testFederationResponseCookies(e.t, ctx))

	return jar, &us
}

func (e *testFederationEnv) initiate(secondaryRootURI string) (state, stateCookie string, cookies []testFederationCookie) {
	e.t.Helper()

	ctx := e.request(testFederationSecondaryHost, secondaryRootURI, nil)

	FederationPortalRootGET(nil)(ctx)

	require.Equal(e.t, fasthttp.StatusFound, ctx.Response.StatusCode())

	cookies = testFederationResponseCookies(e.t, ctx)

	location, err := url.Parse(string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	require.NoError(e.t, err)

	require.Equal(e.t, testFederationPrimaryHost, location.Host)
	assert.Equal(e.t, "/api/authz/federation/authorize", location.Path)
	assert.Equal(e.t, testFederationSecondaryDomain, location.Query().Get("domain"))

	state = location.Query().Get("state")
	require.NotEmpty(e.t, state)

	var ok bool
	for _, cookie := range cookies {
		if cookie.Name == federation.StateCookieName {
			stateCookie, ok = cookie.Value, true

			break
		}
	}

	require.True(e.t, ok, "the federation state cookie was not issued")
	require.NotEmpty(e.t, stateCookie)

	return state, stateCookie, cookies
}

func (e *testFederationEnv) authorize(primaryJar map[string]string, state string) (code, callbackURL string) {
	e.t.Helper()

	uri := "/api/authz/federation/authorize" + "?domain=" + url.QueryEscape(testFederationSecondaryDomain) + "&state=" + url.QueryEscape(state)
	ctx := e.request(testFederationPrimaryHost, uri, primaryJar)

	FederationAuthorizeGET(ctx)

	require.Equal(e.t, fasthttp.StatusFound, ctx.Response.StatusCode())
	assert.Equal(e.t, "no-referrer", string(ctx.Response.Header.Peek(fasthttp.HeaderReferrerPolicy)))

	location, err := url.Parse(string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	require.NoError(e.t, err)

	require.Equal(e.t, testFederationSecondaryHost, location.Host)
	assert.Equal(e.t, "/api/authz/federation/callback", location.Path)
	assert.Equal(e.t, state, location.Query().Get("state"))

	code = location.Query().Get("code")
	require.NotEmpty(e.t, code)

	return code, location.String()
}

func (e *testFederationEnv) callback(jar map[string]string, code, state string) *middlewares.AutheliaCtx {
	e.t.Helper()

	uri := "/api/authz/federation/callback" + "?code=" + url.QueryEscape(code) + "&state=" + url.QueryEscape(state)
	ctx := e.request(testFederationSecondaryHost, uri, jar)

	FederationCallbackGET(ctx)

	return ctx
}

func testFederationResponseCookies(t *testing.T, ctx *middlewares.AutheliaCtx) (cookies []testFederationCookie) {
	t.Helper()

	rawCookies := ctx.Response.Header.PeekAll(fasthttp.HeaderSetCookie)
	cookies = make([]testFederationCookie, 0, len(rawCookies))

	for _, raw := range rawCookies {
		cookie := fasthttp.AcquireCookie()

		require.NoError(t, cookie.ParseBytes(raw))

		cookies = append(cookies, testFederationCookie{
			Name:     string(cookie.Key()),
			Value:    string(cookie.Value()),
			Path:     string(cookie.Path()),
			Domain:   string(cookie.Domain()),
			MaxAge:   cookie.MaxAge(),
			Secure:   cookie.Secure(),
			HTTPOnly: cookie.HTTPOnly(),
			SameSite: cookie.SameSite(),
			Expires:  cookie.Expire(),
		})

		fasthttp.ReleaseCookie(cookie)
	}

	return cookies
}

func testFederationApplyResponseCookies(jar map[string]string, cookies []testFederationCookie) {
	for _, cookie := range cookies {
		if cookie.MaxAge < 0 || cookie.Value == "" {
			delete(jar, cookie.Name)

			continue
		}

		jar[cookie.Name] = cookie.Value
	}
}

func testFederationFindCookie(cookies []testFederationCookie, name string) (cookie testFederationCookie, ok bool) {
	for _, cookie = range cookies {
		if cookie.Name == name {
			return cookie, true
		}
	}

	return cookie, false
}

func TestFederationPortalRootAndFullFlow(t *testing.T) {
	env := newTestFederationEnv(t)

	primaryJar, primarySession := env.saveSession(testFederationPrimaryDomain, testFederationPrimaryHost, "john", false)
	primaryCookieName := session.SessionCookieName("authelia_session")
	primarySessionCookie := primaryJar[primaryCookieName]
	require.NotEmpty(t, primarySessionCookie)

	state, stateCookie, rootCookies := env.initiate("/?rd=" + url.QueryEscape("https://app.example2.com/dashboard"))

	stateCookieValue, ok := testFederationFindCookie(rootCookies, federation.StateCookieName)
	require.True(t, ok)
	assert.Equal(t, stateCookie, stateCookieValue.Value)
	assert.Equal(t, "/api/authz/federation/callback", stateCookieValue.Path)
	assert.True(t, stateCookieValue.Secure)
	assert.True(t, stateCookieValue.HTTPOnly)
	assert.Equal(t, fasthttp.CookieSameSiteLaxMode, stateCookieValue.SameSite)
	assert.Equal(t, int(federation.StateTTL/time.Second), stateCookieValue.MaxAge)

	code, callbackURL := env.authorize(primaryJar, state)
	assert.NotContains(t, callbackURL, primarySessionCookie)
	assert.NotContains(t, callbackURL, env.config.Session.Secret)

	secondaryJar := map[string]string{federation.StateCookieName: stateCookie}
	callbackCtx := env.callback(secondaryJar, code, state)

	require.Equal(t, fasthttp.StatusFound, callbackCtx.Response.StatusCode())
	assert.Equal(t, "no-referrer", string(callbackCtx.Response.Header.Peek(fasthttp.HeaderReferrerPolicy)))
	assert.Equal(t, "https://app.example2.com/dashboard", string(callbackCtx.Response.Header.Peek(fasthttp.HeaderLocation)))

	callbackCookies := testFederationResponseCookies(t, callbackCtx)

	clearedState, ok := testFederationFindCookie(callbackCookies, federation.StateCookieName)
	require.True(t, ok)
	assert.Empty(t, clearedState.Value)
	assert.Equal(t, -1, clearedState.MaxAge)
	assert.Equal(t, "/api/authz/federation/callback", clearedState.Path)
	assert.True(t, clearedState.Secure)
	assert.True(t, clearedState.HTTPOnly)
	assert.Equal(t, fasthttp.CookieSameSiteLaxMode, clearedState.SameSite)

	testFederationApplyResponseCookies(secondaryJar, callbackCookies)
	assert.NotContains(t, secondaryJar, federation.StateCookieName)

	secondarySessionCookie := secondaryJar[session.SessionCookieName("authelia_session")]
	require.NotEmpty(t, secondarySessionCookie)
	assert.NotEqual(t, primarySessionCookie, secondarySessionCookie)

	secondaryCtx := env.request(testFederationSecondaryHost, "/", secondaryJar)
	secondarySession, err := secondaryCtx.GetSession()
	require.NoError(t, err)

	assert.Equal(t, "john", secondarySession.Username)
	assert.Equal(t, testFederationSecondaryDomain, secondarySession.CookieDomain)
	assert.Equal(t, authentication.OneFactor, secondarySession.AuthenticationLevel(false))
	assert.True(t, secondarySession.KeepMeLoggedIn)
	assert.NotEqual(t, primarySession.PublicID, secondarySession.PublicID)

	// The primary session and its cookie remain intact and usable after the secondary session is created.
	assert.Equal(t, primarySessionCookie, primaryJar[primaryCookieName])

	primaryCtx := env.request(testFederationPrimaryHost, "/", primaryJar)
	primaryAfter, err := primaryCtx.GetSession()
	require.NoError(t, err)

	assert.Equal(t, "john", primaryAfter.Username)
	assert.Equal(t, testFederationPrimaryDomain, primaryAfter.CookieDomain)
	assert.Equal(t, authentication.OneFactor, primaryAfter.AuthenticationLevel(false))
	assert.Equal(t, primarySession.PublicID, primaryAfter.PublicID)

	// Replaying the single-use code must fail and must not issue a session.
	replayJar := map[string]string{federation.StateCookieName: stateCookie}
	replayCtx := env.callback(replayJar, code, state)

	assert.Equal(t, fasthttp.StatusBadRequest, replayCtx.Response.StatusCode())
	assert.Equal(t, "no-referrer", string(replayCtx.Response.Header.Peek(fasthttp.HeaderReferrerPolicy)))
	assert.Empty(t, string(replayCtx.Response.Header.Peek(fasthttp.HeaderLocation)))
	assert.NotContains(t, string(replayCtx.Response.Header.Peek(fasthttp.HeaderSetCookie)), session.SessionCookieName("authelia_session"))
}

func TestFederationCallbackPropagatesTwoFactorAndDefaultRedirect(t *testing.T) {
	env := newTestFederationEnv(t)

	primaryJar, _ := env.saveSession(testFederationPrimaryDomain, testFederationPrimaryHost, "jane", true)

	state, stateCookie, _ := env.initiate("/")
	code, _ := env.authorize(primaryJar, state)

	secondaryJar := map[string]string{federation.StateCookieName: stateCookie}
	ctx := env.callback(secondaryJar, code, state)

	require.Equal(t, fasthttp.StatusFound, ctx.Response.StatusCode())
	assert.Equal(t, "https://www.example2.com/", string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

	cookies := testFederationResponseCookies(t, ctx)
	testFederationApplyResponseCookies(secondaryJar, cookies)

	secondarySession, err := env.request(testFederationSecondaryHost, "/", secondaryJar).GetSession()
	require.NoError(t, err)

	assert.Equal(t, "jane", secondarySession.Username)
	assert.Equal(t, authentication.TwoFactor, secondarySession.AuthenticationLevel(false))
	assert.True(t, secondarySession.AuthenticationMethodRefs.TOTP)
	assert.True(t, secondarySession.KeepMeLoggedIn)
}

func TestFederationCallbackPropagatesAuthnTimestampsAndAMRs(t *testing.T) {
	t.Run("PreservesPasswordAndWebAuthnWithOriginalTimestamps", func(t *testing.T) {
		env := newTestFederationEnv(t)

		strategy, err := env.providers.Session.GetStrategy(testFederationPrimaryDomain)
		require.NoError(t, err)

		firstFactorTime := env.clock.Now()
		secondFactorTime := firstFactorTime.Add(45 * time.Second)
		callbackTime := firstFactorTime.Add(5 * time.Minute)

		primaryCtx := env.request(testFederationPrimaryHost, "/", nil)
		primarySession := strategy.New("alice")
		primarySession.SetOneFactorPassword(firstFactorTime, true)
		primarySession.SetTwoFactorWebAuthn(secondFactorTime, true, true, true)
		primarySession.AuthenticationMethodRefs.Extra = []string{"custom-amr"}
		require.NoError(t, strategy.Save(primaryCtx, &primarySession))

		primaryJar := map[string]string{}
		testFederationApplyResponseCookies(primaryJar, testFederationResponseCookies(t, primaryCtx))

		env.clock.Set(callbackTime)

		state, stateCookie, _ := env.initiate("/")
		code, _ := env.authorize(primaryJar, state)

		secondaryJar := map[string]string{federation.StateCookieName: stateCookie}
		ctx := env.callback(secondaryJar, code, state)
		require.Equal(t, fasthttp.StatusFound, ctx.Response.StatusCode())
		testFederationApplyResponseCookies(secondaryJar, testFederationResponseCookies(t, ctx))

		secondarySession, err := env.request(testFederationSecondaryHost, "/", secondaryJar).GetSession()
		require.NoError(t, err)

		assert.Equal(t, firstFactorTime.Unix(), secondarySession.FirstFactorAuthnTimestamp)
		assert.Equal(t, secondFactorTime.Unix(), secondarySession.SecondFactorAuthnTimestamp)
		assert.Equal(t, secondFactorTime.Unix(), secondarySession.SecondFactorPossessionAuthnTimestamp)
		assert.Equal(t, callbackTime.Unix(), secondarySession.LastActivity)
		assert.Equal(t, primarySession.AuthenticationMethodRefs, secondarySession.AuthenticationMethodRefs)
		assert.False(t, secondarySession.AuthenticationMethodRefs.TOTP)
		assert.True(t, secondarySession.AuthenticationMethodRefs.WebAuthn)
		assert.True(t, secondarySession.AuthenticationMethodRefs.WebAuthnHardware)
		assert.True(t, secondarySession.AuthenticationMethodRefs.WebAuthnUserPresence)
		assert.True(t, secondarySession.AuthenticationMethodRefs.WebAuthnUserVerified)
		assert.Equal(t, authentication.TwoFactor, secondarySession.AuthenticationLevel(false))
		assert.True(t, secondarySession.KeepMeLoggedIn)
	})

	t.Run("PreservesPasskey2FAWithoutSynthesizingPasswordOrTOTP", func(t *testing.T) {
		env := newTestFederationEnv(t, func(config *schema.Configuration) {
			config.WebAuthn.EnablePasskey2FA = true
		})

		strategy, err := env.providers.Session.GetStrategy(testFederationPrimaryDomain)
		require.NoError(t, err)

		loginTime := env.clock.Now()
		primaryCtx := env.request(testFederationPrimaryHost, "/", nil)
		primarySession := strategy.New("bob")
		primarySession.SetOneFactorPasskey(loginTime, false, true, true, true)
		require.NoError(t, strategy.Save(primaryCtx, &primarySession))

		primaryJar := map[string]string{}
		testFederationApplyResponseCookies(primaryJar, testFederationResponseCookies(t, primaryCtx))

		env.clock.Set(loginTime.Add(2 * time.Minute))

		state, stateCookie, _ := env.initiate("/")
		code, _ := env.authorize(primaryJar, state)

		secondaryJar := map[string]string{federation.StateCookieName: stateCookie}
		ctx := env.callback(secondaryJar, code, state)
		require.Equal(t, fasthttp.StatusFound, ctx.Response.StatusCode())
		testFederationApplyResponseCookies(secondaryJar, testFederationResponseCookies(t, ctx))

		secondarySession, err := env.request(testFederationSecondaryHost, "/", secondaryJar).GetSession()
		require.NoError(t, err)

		assert.Equal(t, loginTime.Unix(), secondarySession.FirstFactorAuthnTimestamp)
		assert.False(t, secondarySession.AuthenticationMethodRefs.FactorKnowledge())
		assert.False(t, secondarySession.AuthenticationMethodRefs.TOTP)
		assert.True(t, secondarySession.AuthenticationMethodRefs.WebAuthn)
		assert.Equal(t, authentication.TwoFactor, secondarySession.AuthenticationLevel(true))
		assert.Equal(t, authentication.OneFactor, secondarySession.AuthenticationLevel(false))
		assert.False(t, secondarySession.KeepMeLoggedIn)
	})

	t.Run("PreservesExternalIdentityAndHonorsDisableRememberMe", func(t *testing.T) {
		env := newTestFederationEnv(t, func(config *schema.Configuration) {
			config.Session.Cookies[1].DisableRememberMe = true
		})

		strategy, err := env.providers.Session.GetStrategy(testFederationPrimaryDomain)
		require.NoError(t, err)

		loginTime := env.clock.Now()
		primaryCtx := env.request(testFederationPrimaryHost, "/", nil)
		primarySession := strategy.New("carol")
		primarySession.SetOneFactorExternalIdentity(loginTime, loginTime, true)
		require.NoError(t, strategy.Save(primaryCtx, &primarySession))

		primaryJar := map[string]string{}
		testFederationApplyResponseCookies(primaryJar, testFederationResponseCookies(t, primaryCtx))

		state, stateCookie, _ := env.initiate("/")
		code, _ := env.authorize(primaryJar, state)

		secondaryJar := map[string]string{federation.StateCookieName: stateCookie}
		ctx := env.callback(secondaryJar, code, state)
		require.Equal(t, fasthttp.StatusFound, ctx.Response.StatusCode())
		testFederationApplyResponseCookies(secondaryJar, testFederationResponseCookies(t, ctx))

		secondarySession, err := env.request(testFederationSecondaryHost, "/", secondaryJar).GetSession()
		require.NoError(t, err)

		assert.Equal(t, loginTime.Unix(), secondarySession.FirstFactorAuthnTimestamp)
		assert.True(t, secondarySession.AuthenticationMethodRefs.FederatedIdentity)
		assert.False(t, secondarySession.AuthenticationMethodRefs.UsernameAndPassword)
		assert.Equal(t, authentication.OneFactor, secondarySession.AuthenticationLevel(false))
		assert.False(t, secondarySession.KeepMeLoggedIn)
	})
}

func TestFederationAuthorizeRedirectsUnauthenticatedUserToUpstreamLogin(t *testing.T) {
	env := newTestFederationEnv(t)

	state, _, _ := env.initiate("/")

	uri := "/api/authz/federation/authorize" + "?domain=" + url.QueryEscape(testFederationSecondaryDomain) + "&state=" + url.QueryEscape(state)
	ctx := env.request(testFederationPrimaryHost, uri, nil)

	FederationAuthorizeGET(ctx)

	require.Equal(t, fasthttp.StatusFound, ctx.Response.StatusCode())

	location, err := url.Parse(string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	require.NoError(t, err)

	assert.Equal(t, testFederationPrimaryHost, location.Host)
	assert.Equal(t, testFederationPrimaryHost, "login.example.com:8080")
	assert.Empty(t, location.Query().Get("code"))

	authorizeURL, err := url.Parse(location.Query().Get("rd"))
	require.NoError(t, err)

	assert.Equal(t, "https", authorizeURL.Scheme)
	assert.Equal(t, testFederationPrimaryHost, authorizeURL.Host)
	assert.Equal(t, "/api/authz/federation/authorize", authorizeURL.Path)
	assert.Equal(t, testFederationSecondaryDomain, authorizeURL.Query().Get("domain"))
	assert.Equal(t, state, authorizeURL.Query().Get("state"))
}

func TestFederationAuthorizeRejectsInvalidRequests(t *testing.T) {
	testCases := []struct {
		name   string
		uri    string
		domain string
	}{
		{"ShouldRejectMissingParams", "/api/authz/federation/authorize", ""},
		{"ShouldRejectUnknownDomain", "/api/authz/federation/authorize" + "?domain=unknown.example&state=state", "unknown.example"},
		{"ShouldRejectNonFederatedPrimaryDomain", "/api/authz/federation/authorize" + "?domain=example.com&state=state", "example.com"},
		{"ShouldRejectControlCharacters", "/api/authz/federation/authorize" + "?domain=example2.com&state=bad%00state", "example2.com"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			env := newTestFederationEnv(t)
			ctx := env.request(testFederationPrimaryHost, tc.uri, nil)

			FederationAuthorizeGET(ctx)

			assert.Equal(t, fasthttp.StatusBadRequest, ctx.Response.StatusCode())
			assert.Equal(t, "no-referrer", string(ctx.Response.Header.Peek(fasthttp.HeaderReferrerPolicy)))
			assert.Empty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
		})
	}
}

func TestFederationCallbackRejectsStateMismatchWithoutConsumingCode(t *testing.T) {
	env := newTestFederationEnv(t)

	primaryJar, _ := env.saveSession(testFederationPrimaryDomain, testFederationPrimaryHost, "john", false)
	state, stateCookie, _ := env.initiate("/")
	code, _ := env.authorize(primaryJar, state)

	ctx := env.callback(map[string]string{federation.StateCookieName: stateCookie}, code, state+"tampered")

	assert.Equal(t, fasthttp.StatusBadRequest, ctx.Response.StatusCode())
	assert.Equal(t, "no-referrer", string(ctx.Response.Header.Peek(fasthttp.HeaderReferrerPolicy)))
	assert.Empty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

	cookies := testFederationResponseCookies(t, ctx)
	clearedState, ok := testFederationFindCookie(cookies, federation.StateCookieName)
	require.True(t, ok)
	assert.Empty(t, clearedState.Value)
	assert.Equal(t, -1, clearedState.MaxAge)

	// The code was not consumed by the mismatched state attempt.
	secondaryJar := map[string]string{federation.StateCookieName: stateCookie}
	ctx = env.callback(secondaryJar, code, state)
	assert.Equal(t, fasthttp.StatusFound, ctx.Response.StatusCode())
}

func TestFederationCallbackRejectsExpiredAndMissingCode(t *testing.T) {
	t.Run("ShouldRejectExpiredCode", func(t *testing.T) {
		env := newTestFederationEnv(t)

		primaryJar, _ := env.saveSession(testFederationPrimaryDomain, testFederationPrimaryHost, "john", false)
		state, stateCookie, _ := env.initiate("/")
		code, _ := env.authorize(primaryJar, state)

		env.clock.Set(env.clock.Now().Add(schema.DefaultSessionCookieFederationCodeTTL + time.Second))

		ctx := env.callback(map[string]string{federation.StateCookieName: stateCookie}, code, state)

		assert.Equal(t, fasthttp.StatusBadRequest, ctx.Response.StatusCode())
		assert.Empty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
		assert.NotContains(t, string(ctx.Response.Header.Peek(fasthttp.HeaderSetCookie)), session.SessionCookieName("authelia_session"))
	})

	t.Run("ShouldRejectMissingCode", func(t *testing.T) {
		env := newTestFederationEnv(t)

		state, stateCookie, _ := env.initiate("/")

		ctx := env.callback(map[string]string{federation.StateCookieName: stateCookie}, "", state)

		assert.Equal(t, fasthttp.StatusBadRequest, ctx.Response.StatusCode())
		assert.Empty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	})

	t.Run("ShouldRejectMissingStateCookie", func(t *testing.T) {
		env := newTestFederationEnv(t)

		ctx := env.callback(nil, "some-code", "some-state")

		assert.Equal(t, fasthttp.StatusBadRequest, ctx.Response.StatusCode())
		assert.Empty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	})

	t.Run("ShouldRejectExpiredStateCookie", func(t *testing.T) {
		env := newTestFederationEnv(t)

		primaryJar, _ := env.saveSession(testFederationPrimaryDomain, testFederationPrimaryHost, "john", false)
		state, stateCookie, _ := env.initiate("/")
		code, _ := env.authorize(primaryJar, state)

		env.clock.Set(env.clock.Now().Add(federation.StateTTL + time.Second))

		ctx := env.callback(map[string]string{federation.StateCookieName: stateCookie}, code, state)

		assert.Equal(t, fasthttp.StatusBadRequest, ctx.Response.StatusCode())
	})
}

func TestFederationRejectsOpenRedirects(t *testing.T) {
	env := newTestFederationEnv(t, func(config *schema.Configuration) {
		config.Session.Cookies[1].Federation.AllowedRedirectDomains = []string{"app.example2.com"}
	})

	testCases := []struct {
		name string
		rd   string
	}{
		{"ShouldRejectExternalDomain", "https://evil.example/"},
		{"ShouldRejectSchemeRelative", "//evil.example/"},
		{"ShouldRejectInsecureScheme", "http://app.example2.com/"},
		{"ShouldRejectUserInfo", "https://user@app.example2.com/"},
		{"ShouldRejectSubdomainSuffixConfusion", "https://app.example2.com.evil.example/"},
		{"ShouldRejectDisallowedInScopeDomain", "https://other.example2.com/"},
		{"ShouldRejectLookalikeDomain", "https://app.example2.com.evil.example/"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := env.request(testFederationSecondaryHost, "/?rd="+url.QueryEscape(tc.rd), nil)

			FederationPortalRootGET(nil)(ctx)

			assert.Equal(t, fasthttp.StatusBadRequest, ctx.Response.StatusCode())
			assert.Equal(t, "no-referrer", string(ctx.Response.Header.Peek(fasthttp.HeaderReferrerPolicy)))
			assert.Equal(t, "no-store", string(ctx.Response.Header.Peek(fasthttp.HeaderCacheControl)))
			assert.Empty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
			assert.Empty(t, ctx.Response.Header.PeekCookie(federation.StateCookieName))
		})
	}

	t.Run("ShouldAcceptConfiguredAllowedDomain", func(t *testing.T) {
		state, _, cookies := env.initiate("/?rd=" + url.QueryEscape("https://app.example2.com/landing"))
		assert.NotEmpty(t, state)
		assert.Len(t, cookies, 1)
	})

	t.Run("ShouldRejectTamperedStateRedirect", func(t *testing.T) {
		codec := federation.NewStateCodec(env.config.Session.Secret)
		sealed, err := codec.Seal(federation.State{
			Value:        "state-value",
			TargetDomain: testFederationSecondaryDomain,
			Redirect:     "https://evil.example/",
			ExpiresAt:    env.clock.Now().Add(federation.StateTTL).Unix(),
		})
		require.NoError(t, err)

		ctx := env.callback(map[string]string{federation.StateCookieName: sealed}, "code", "state-value")

		assert.Equal(t, fasthttp.StatusBadRequest, ctx.Response.StatusCode())
		assert.Empty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	})
}

func TestFederationPortalRootDelegatesWhenAuthenticated(t *testing.T) {
	env := newTestFederationEnv(t)

	secondaryJar, _ := env.saveSession(testFederationSecondaryDomain, testFederationSecondaryHost, "john", false)
	ctx := env.request(testFederationSecondaryHost, "/", secondaryJar)

	called := false
	FederationPortalRootGET(func(ctx *middlewares.AutheliaCtx) {
		called = true
		ctx.SetStatusCode(fasthttp.StatusNoContent)
	})(ctx)

	assert.True(t, called)
	assert.Equal(t, fasthttp.StatusNoContent, ctx.Response.StatusCode())
	assert.Empty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
}

func TestFederationPortalRootDoesNothingWhenDisabled(t *testing.T) {
	env := newTestFederationEnv(t, func(config *schema.Configuration) {
		config.Session.Cookies[1].Federation.Enabled = false
	})

	ctx := env.request(testFederationSecondaryHost, "/", nil)

	called := false
	FederationPortalRootGET(func(ctx *middlewares.AutheliaCtx) {
		called = true
		ctx.SetStatusCode(fasthttp.StatusNoContent)
	})(ctx)

	assert.True(t, called)
	assert.Equal(t, fasthttp.StatusNoContent, ctx.Response.StatusCode())
	assert.Empty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
}

func TestFederationPortalRootSkipsOpenIDConnectFlow(t *testing.T) {
	env := newTestFederationEnv(t)

	t.Run("ShouldDelegateForOpenIDConnectAuthorizationFlow", func(t *testing.T) {
		ctx := env.request(testFederationSecondaryHost, "/?flow=openid_connect&flow_id=00000000-0000-0000-0000-000000000001", nil)

		called := false
		FederationPortalRootGET(func(ctx *middlewares.AutheliaCtx) {
			called = true
			ctx.SetStatusCode(fasthttp.StatusOK)
		})(ctx)

		assert.True(t, called)
		assert.Equal(t, fasthttp.StatusOK, ctx.Response.StatusCode())
		assert.Empty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
		assert.Empty(t, ctx.Response.Header.PeekCookie(federation.StateCookieName))
	})

	t.Run("ShouldDelegateForOpenIDConnectDeviceAuthorizationFlow", func(t *testing.T) {
		ctx := env.request(testFederationSecondaryHost, "/?flow=openid_connect&subflow=device_authorization&user_code=ABCDEFGH", nil)

		called := false
		FederationPortalRootGET(func(ctx *middlewares.AutheliaCtx) {
			called = true
			ctx.SetStatusCode(fasthttp.StatusOK)
		})(ctx)

		assert.True(t, called)
		assert.Equal(t, fasthttp.StatusOK, ctx.Response.StatusCode())
		assert.Empty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
		assert.Empty(t, ctx.Response.Header.PeekCookie(federation.StateCookieName))
	})

	t.Run("ShouldAutoRedirectForNonOpenIDConnectFlow", func(t *testing.T) {
		ctx := env.request(testFederationSecondaryHost, "/?flow=login&rd="+url.QueryEscape("https://app.example2.com/dashboard"), nil)

		called := false
		FederationPortalRootGET(func(ctx *middlewares.AutheliaCtx) {
			called = true
		})(ctx)

		assert.False(t, called)
		assert.Equal(t, fasthttp.StatusFound, ctx.Response.StatusCode())
		assert.NotEmpty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
		assert.NotEmpty(t, ctx.Response.Header.PeekCookie(federation.StateCookieName))
	})
}

func TestFederationCallbackRedirectHasNoSensitiveQuery(t *testing.T) {
	env := newTestFederationEnv(t)

	primaryJar, _ := env.saveSession(testFederationPrimaryDomain, testFederationPrimaryHost, "john", false)
	state, stateCookie, _ := env.initiate("/?rd=" + url.QueryEscape("https://app.example2.com/path?foo=bar"))
	code, _ := env.authorize(primaryJar, state)

	ctx := env.callback(map[string]string{federation.StateCookieName: stateCookie}, code, state)

	require.Equal(t, fasthttp.StatusFound, ctx.Response.StatusCode())

	location := string(ctx.Response.Header.Peek(fasthttp.HeaderLocation))
	assert.Equal(t, "https://app.example2.com/path?foo=bar", location)
	assert.False(t, strings.Contains(location, code))
	assert.False(t, strings.Contains(location, state))
}

func TestFederationPortalRootDelegatesByDefault(t *testing.T) {
	env := newTestFederationEnv(t, func(config *schema.Configuration) {
		config.Session.Cookies[1].Federation.AutoRedirect = false
	})

	ctx := env.request(testFederationSecondaryHost, "/?rd="+url.QueryEscape("https://app.example2.com/dashboard"), nil)

	called := false
	FederationPortalRootGET(func(ctx *middlewares.AutheliaCtx) {
		called = true
		ctx.SetStatusCode(fasthttp.StatusOK)
	})(ctx)

	assert.True(t, called)
	assert.Equal(t, fasthttp.StatusOK, ctx.Response.StatusCode())
	assert.Empty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	assert.Empty(t, ctx.Response.Header.PeekCookie(federation.StateCookieName))
}

func TestFederationStartInitiatesFlow(t *testing.T) {
	env := newTestFederationEnv(t, func(config *schema.Configuration) {
		config.Session.Cookies[1].Federation.AutoRedirect = false
	})

	ctx := env.request(testFederationSecondaryHost, "/api/authz/federation/start"+"?rd="+url.QueryEscape("https://app.example2.com/dashboard"), nil)
	FederationStartGET(ctx)

	require.Equal(t, fasthttp.StatusFound, ctx.Response.StatusCode())
	assert.Equal(t, "no-referrer", string(ctx.Response.Header.Peek(fasthttp.HeaderReferrerPolicy)))
	assert.Equal(t, "no-store", string(ctx.Response.Header.Peek(fasthttp.HeaderCacheControl)))

	location, err := url.Parse(string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	require.NoError(t, err)
	assert.Equal(t, testFederationPrimaryHost, location.Host)
	assert.Equal(t, "/api/authz/federation/authorize", location.Path)
	assert.Equal(t, testFederationSecondaryDomain, location.Query().Get("domain"))
	state := location.Query().Get("state")
	require.NotEmpty(t, state)

	cookies := testFederationResponseCookies(t, ctx)
	stateCookie, ok := testFederationFindCookie(cookies, federation.StateCookieName)
	require.True(t, ok)
	assert.Equal(t, "/api/authz/federation/callback", stateCookie.Path)
	assert.True(t, stateCookie.Secure)
	assert.True(t, stateCookie.HTTPOnly)
	assert.Equal(t, fasthttp.CookieSameSiteLaxMode, stateCookie.SameSite)

	primaryJar, _ := env.saveSession(testFederationPrimaryDomain, testFederationPrimaryHost, "john", false)
	code, _ := env.authorize(primaryJar, state)

	callbackCtx := env.callback(map[string]string{federation.StateCookieName: stateCookie.Value}, code, state)
	require.Equal(t, fasthttp.StatusFound, callbackCtx.Response.StatusCode())
	assert.Equal(t, "https://app.example2.com/dashboard", string(callbackCtx.Response.Header.Peek(fasthttp.HeaderLocation)))
}

func TestFederationStartEdgeCases(t *testing.T) {
	t.Run("ShouldRejectWhenDisabled", func(t *testing.T) {
		env := newTestFederationEnv(t, func(config *schema.Configuration) {
			config.Session.Cookies[1].Federation.Enabled = false
		})

		ctx := env.request(testFederationSecondaryHost, "/api/authz/federation/start", nil)
		FederationStartGET(ctx)

		assert.Equal(t, fasthttp.StatusBadRequest, ctx.Response.StatusCode())
		assert.Empty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	})

	t.Run("ShouldRejectOpenRedirect", func(t *testing.T) {
		env := newTestFederationEnv(t, func(config *schema.Configuration) {
			config.Session.Cookies[1].Federation.AutoRedirect = false
		})

		ctx := env.request(testFederationSecondaryHost, "/api/authz/federation/start"+"?rd="+url.QueryEscape("https://evil.example/"), nil)
		FederationStartGET(ctx)

		assert.Equal(t, fasthttp.StatusBadRequest, ctx.Response.StatusCode())
		assert.Empty(t, string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
		assert.Empty(t, ctx.Response.Header.PeekCookie(federation.StateCookieName))
	})

	t.Run("ShouldRedirectWhenAlreadyAuthenticated", func(t *testing.T) {
		env := newTestFederationEnv(t, func(config *schema.Configuration) {
			config.Session.Cookies[1].Federation.AutoRedirect = false
		})

		secondaryJar, _ := env.saveSession(testFederationSecondaryDomain, testFederationSecondaryHost, "john", false)
		ctx := env.request(testFederationSecondaryHost, "/api/authz/federation/start"+"?rd="+url.QueryEscape("https://app.example2.com/home"), secondaryJar)
		FederationStartGET(ctx)

		require.Equal(t, fasthttp.StatusFound, ctx.Response.StatusCode())
		assert.Equal(t, "https://app.example2.com/home", string(ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
		assert.Empty(t, ctx.Response.Header.PeekCookie(federation.StateCookieName))
	})
}

func TestFederationSecondarySessionPopulatesUserDetails(t *testing.T) {
	env := newTestFederationEnv(t, func(config *schema.Configuration) {
		config.Session.Cookies[1].Federation.AutoRedirect = false
		config.AccessControl = schema.AccessControl{
			DefaultPolicy: "deny",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"dockge.example2.com"},
					Subjects: [][]string{
						{"group:admins"},
						{"group:spires"},
					},
					Policy: "one_factor",
				},
				{
					Domains: []string{"restricted.example2.com"},
					Subjects: [][]string{
						{"group:other"},
					},
					Policy: "one_factor",
				},
			},
		}
	})
	env.providers.Authorizer = authorization.NewAuthorizer(&env.config)

	details := &authentication.UserDetails{
		Username:    "john",
		DisplayName: "John Smith",
		Emails:      []string{"john@example.com"},
		Groups:      []string{"admins", "spires"},
	}

	env.mock.UserProviderMock.EXPECT().GetDetailsCached(gomock.Eq("john")).Return(details, nil).AnyTimes()
	env.mock.StorageMock.EXPECT().LoadUserInfo(gomock.Any(), gomock.Eq("john")).Return(model.UserInfo{
		Username: "john",
		Method:   "totp",
	}, nil).AnyTimes()
	env.mock.StorageMock.EXPECT().CountUnusedRecoveryCodesByUsername(gomock.Any(), gomock.Eq("john")).Return(0, nil).AnyTimes()

	primaryJar, _ := env.saveSession(testFederationPrimaryDomain, testFederationPrimaryHost, "john", false)

	startCtx := env.request(testFederationSecondaryHost, "/api/authz/federation/start"+"?rd="+url.QueryEscape("https://dockge.example2.com/"), nil)
	FederationStartGET(startCtx)
	require.Equal(t, fasthttp.StatusFound, startCtx.Response.StatusCode())

	location, err := url.Parse(string(startCtx.Response.Header.Peek(fasthttp.HeaderLocation)))
	require.NoError(t, err)
	state := location.Query().Get("state")

	stateCookie, ok := testFederationFindCookie(testFederationResponseCookies(t, startCtx), federation.StateCookieName)
	require.True(t, ok)

	code, _ := env.authorize(primaryJar, state)

	secondaryJar := map[string]string{federation.StateCookieName: stateCookie.Value}
	callbackCtx := env.callback(secondaryJar, code, state)
	require.Equal(t, fasthttp.StatusFound, callbackCtx.Response.StatusCode())
	testFederationApplyResponseCookies(secondaryJar, testFederationResponseCookies(t, callbackCtx))

	authz := NewAuthzBuilder().
		WithConfig(&env.config).
		WithEndpointConfig(schema.ServerEndpointsAuthz{
			Implementation: AuthzImplForwardAuth.String(),
			Headers: map[string]schema.ServerEndpointsAuthzHeader{
				schema.HeaderRemoteUser:   {UserAttribute: "username"},
				schema.HeaderRemoteGroups: {UserAttribute: "groups"},
				schema.HeaderRemoteEmail:  {UserAttribute: "email"},
				schema.HeaderRemoteName:   {UserAttribute: "display_name"},
			},
		}).
		Build()

	t.Run("ForwardAuthAllowsMatchingGroupAndPopulatesHeaders", func(t *testing.T) {
		ctx := env.request(testFederationSecondaryHost, "/api/authz/forward-auth", secondaryJar)
		ctx.Request.Header.Set("X-Forwarded-Method", fasthttp.MethodGet)
		ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "dockge.example2.com")
		ctx.Request.Header.Set("X-Forwarded-URI", "/")

		handleAuthzRequest(authz, ctx)

		assert.Equal(t, fasthttp.StatusOK, ctx.Response.StatusCode())
		assert.Equal(t, "john", string(ctx.Response.Header.Peek(schema.HeaderRemoteUser)))
		assert.Equal(t, "admins,spires", string(ctx.Response.Header.Peek(schema.HeaderRemoteGroups)))
		assert.Equal(t, "john@example.com", string(ctx.Response.Header.Peek(schema.HeaderRemoteEmail)))
		assert.Equal(t, "John Smith", string(ctx.Response.Header.Peek(schema.HeaderRemoteName)))
	})

	t.Run("ForwardAuthDeniesNonMatchingGroup", func(t *testing.T) {
		ctx := env.request(testFederationSecondaryHost, "/api/authz/forward-auth", secondaryJar)
		ctx.Request.Header.Set("X-Forwarded-Method", fasthttp.MethodGet)
		ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "restricted.example2.com")
		ctx.Request.Header.Set("X-Forwarded-URI", "/")

		handleAuthzRequest(authz, ctx)

		assert.Equal(t, fasthttp.StatusForbidden, ctx.Response.StatusCode())
	})

	t.Run("UserInfoPopulatesDisplayNameAndEmails", func(t *testing.T) {
		ctx := env.request(testFederationSecondaryHost, "/api/user/info", secondaryJar)
		UserInfoGET(ctx)

		assert.Equal(t, fasthttp.StatusOK, ctx.Response.StatusCode())
		body := string(ctx.Response.Body())
		assert.Contains(t, body, `"display_name":"John Smith"`)
		assert.Contains(t, body, `"emails":["j**n@example.com"]`)
	})
}
