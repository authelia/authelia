// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/random"
)

func TestUserAgentStateCookieName(t *testing.T) {
	assert.Equal(t, "__Host-authelia_session_ua_state", UserAgentStateCookieName("authelia_session"))
}

func TestUserAgentStateShouldNotIssueWhenDisabled(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestSavedContext(t, strategy, testUsername)

	assertNoUserAgentState(t, strategy, ctx)

	require.NoError(t, strategy.Regenerate(ctx))

	assertNoUserAgentState(t, strategy, ctx)

	require.NoError(t, strategy.Destroy(ctx))

	assertNoUserAgentState(t, strategy, ctx)
}

func TestUserAgentStateShouldIssueOnSave(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())
	ctx := newTestSavedContext(t, strategy, testUsername)

	cookie := ctx.jar[UserAgentStateCookieName(testName)]

	require.NotNil(t, cookie)
	assert.NotEmpty(t, cookie.Value)
	assert.Equal(t, "/", cookie.Path)
	assert.Empty(t, cookie.Domain)
	assert.True(t, cookie.Secure)
	assert.False(t, cookie.HttpOnly)
	assert.Equal(t, http.SameSiteNoneMode, cookie.SameSite)
	assert.WithinDuration(t, ctx.jar[testNameSession].Expires, cookie.Expires, time.Second)

	state, ok := strategy.UserAgentState(ctx)

	assert.True(t, ok)
	assert.Equal(t, cookie.Value, state)
}

func TestUserAgentStateShouldNotExposeTheCSRFToken(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())
	ctx := newTestSavedContext(t, strategy, testUsername)

	state, ok := strategy.UserAgentState(ctx)
	require.True(t, ok)

	assert.ErrorIs(t, strategy.VerifyCSRFToken(ctx, state), ErrCSRFTokenInvalid)
}

func TestUserAgentStateShouldChangeOnLogin(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())
	ctx := newTestContext()

	userSession := newTestAnonymousSessionWithState(strategy)

	require.NoError(t, strategy.Save(ctx, &userSession))

	anonymous, ok := strategy.UserAgentState(ctx)
	require.True(t, ok)

	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))

	authenticated, ok := strategy.UserAgentState(ctx)
	require.True(t, ok)

	assert.NotEqual(t, anonymous, authenticated)
	assert.Equal(t, authenticated, ctx.cookies[UserAgentStateCookieName(testName)])
}

func TestUserAgentStateShouldNotChangeOnRegenerate(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())
	ctx := newTestSavedContext(t, strategy, testUsername)

	before := ctx.cookies[UserAgentStateCookieName(testName)]

	delete(ctx.jar, UserAgentStateCookieName(testName))

	require.NoError(t, strategy.Regenerate(ctx))

	require.Contains(t, ctx.jar, UserAgentStateCookieName(testName))
	assert.NotEmpty(t, before)
	assert.Equal(t, before, ctx.cookies[UserAgentStateCookieName(testName)])
}

func TestUserAgentStateShouldDifferPerSession(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())

	first, ok := strategy.UserAgentState(newTestSavedContext(t, strategy, testUsername))
	require.True(t, ok)

	second, ok := strategy.UserAgentState(newTestSavedContext(t, strategy, testUsername))
	require.True(t, ok)

	assert.NotEqual(t, first, second)
}

func TestUserAgentStateShouldChangeButNotClearOnDestroy(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())
	ctx := newTestSavedContext(t, strategy, testUsername)

	before := ctx.cookies[UserAgentStateCookieName(testName)]

	require.NoError(t, strategy.Destroy(ctx))

	assertSignedOutUserAgentState(t, strategy, ctx, before)
}

func TestUserAgentStateShouldChangeWhenSessionIsDiscarded(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())
	ctx := newTestSavedContext(t, strategy, testUsername)

	before := ctx.cookies[UserAgentStateCookieName(testName)]

	userSession := strategy.NewDefault()

	require.NoError(t, strategy.Save(ctx, &userSession))

	assertSignedOutUserAgentState(t, strategy, ctx, before)
}

func TestUserAgentStateShouldIssueForNewUserAgent(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())
	ctx := newTestContext()

	state, ok := strategy.UserAgentState(ctx)

	assert.True(t, ok)
	assert.NotEmpty(t, state)
	assert.Equal(t, state, ctx.cookies[UserAgentStateCookieName(testName)])
}

func TestUserAgentStateShouldKeepStateWithoutSessionCookie(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())
	ctx := newTestContext()

	ctx.cookies[UserAgentStateCookieName(testName)] = "abc"

	state, ok := strategy.UserAgentState(ctx)

	assert.True(t, ok)
	assert.Equal(t, "abc", state)
	assert.Zero(t, ctx.set)
}

func TestUserAgentStateShouldReplaceStaleState(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())
	ctx := newTestContext()

	ctx.cookies[testNameSession] = newTestCookie("a-session-which-no-longer-exists")
	ctx.cookies[UserAgentStateCookieName(testName)] = "abc"

	state, ok := strategy.UserAgentState(ctx)

	require.True(t, ok)
	assert.Equal(t, state, ctx.cookies[UserAgentStateCookieName(testName)])

	expected, ok := strategy.UserAgentState(newTestContext())

	require.True(t, ok)
	assert.Equal(t, expected, state)
}

func TestUserAgentStateShouldReplaceStaleStateOnGet(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())
	ctx := newTestSavedContext(t, strategy, testUsername)

	before := ctx.cookies[UserAgentStateCookieName(testName)]

	require.NoError(t, strategy.DestroyByUsername(ctx, testUsername))

	userSession, err := strategy.Get(ctx)
	require.NoError(t, err)

	assert.True(t, userSession.IsAnonymous())
	assertSignedOutUserAgentState(t, strategy, ctx, before)
}

func TestUserAgentStateShouldNotIssueOnGetWithoutBothCookies(t *testing.T) {
	testCases := []struct {
		name    string
		cookies map[string]string
	}{
		{"ShouldNotIssueWithoutCookies", map[string]string{}},
		{"ShouldNotIssueWithoutSessionCookie", map[string]string{UserAgentStateCookieName(testName): "abc"}},
		{"ShouldNotIssueWithoutStateCookie", map[string]string{testNameSession: newTestCookie("a-session-which-no-longer-exists")}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			strategy := newTestUserAgentStateStrategy(t, newTestRepository())
			ctx := newTestContext()

			for name, value := range tc.cookies {
				ctx.cookies[name] = value
			}

			_, err := strategy.Get(ctx)
			require.NoError(t, err)

			assert.Zero(t, ctx.set)
		})
	}
}

func TestUserAgentStateShouldKeepStateOfMovedSession(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())
	ctx := newTestSavedContext(t, strategy, testUsername)

	late := newTestContext()

	for _, name := range []string{testNameSession, UserAgentStateCookieName(testName)} {
		late.cookies[name] = ctx.cookies[name]
	}

	expected := ctx.cookies[UserAgentStateCookieName(testName)]

	require.NoError(t, strategy.Regenerate(ctx))

	_, err := strategy.Get(late)
	require.NoError(t, err)

	state, ok := strategy.UserAgentState(late)

	assert.True(t, ok)
	assert.Equal(t, expected, state)
	assert.Zero(t, late.set)
}

func TestUserAgentStateShouldNotReissueCurrentState(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())
	ctx := newTestSavedContext(t, strategy, testUsername)

	before := ctx.set

	_, ok := strategy.UserAgentState(ctx)

	assert.True(t, ok)
	assert.Equal(t, before, ctx.set)
}

func TestUserAgentStateShouldNotIssueOnAuthzEndpointRequest(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())
	ctx := newTestAuthzContext(newTestSavedContext(t, strategy, testUsername))

	assertNoUserAgentState(t, strategy, ctx)

	require.NoError(t, strategy.Authz().Destroy(ctx))

	assertNoUserAgentState(t, strategy, ctx)
}

func TestUserAgentStateShouldReturnFalseOnRepositoryFailure(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, &failingRepository{testRepository: newTestRepository()})
	ctx := newTestContext()

	ctx.cookies[testNameSession] = newTestCookie("an-identifier-which-cannot-be-retrieved")

	assertNoUserAgentState(t, strategy, ctx)
}

func TestNewProviderShouldEnableUserAgentState(t *testing.T) {
	testCases := []struct {
		name     string
		oidc     *schema.IdentityProvidersOpenIDConnect
		expected bool
	}{
		{"ShouldDisableWithoutOpenIDConnect", nil, false},
		{"ShouldDisableByDefault", &schema.IdentityProvidersOpenIDConnect{}, false},
		{"ShouldEnable", &schema.IdentityProvidersOpenIDConnect{SessionManagement: schema.IdentityProvidersOpenIDConnectSessionManagement{Enabled: true}}, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.Configuration{
				IdentityProviders: schema.IdentityProviders{OIDC: tc.oidc},
				Session: schema.Session{
					Secret:  testSecret,
					Cookies: []schema.SessionCookie{{SessionCookieCommon: schema.SessionCookieCommon{Name: testName}, Domain: testDomain}},
				},
			}

			provider, err := NewProvider(config, newTestHMACKeys(), clock.New(), random.NewMathematical(), newTestRepository())
			require.NoError(t, err)

			strategy, err := provider.GetStrategy(testDomain)
			require.NoError(t, err)

			_, ok := strategy.UserAgentState(newTestContext())

			assert.Equal(t, tc.expected, ok)
		})
	}
}

func assertNoUserAgentState(t *testing.T, strategy Strategy, ctx *testContext) {
	t.Helper()

	state, ok := strategy.UserAgentState(ctx)

	assert.False(t, ok)
	assert.Empty(t, state)
	assert.NotContains(t, ctx.jar, UserAgentStateCookieName(testName))
}

func assertSignedOutUserAgentState(t *testing.T, strategy Strategy, ctx *testContext, before string) {
	t.Helper()

	cookie := ctx.jar[UserAgentStateCookieName(testName)]

	require.NotNil(t, cookie)
	assert.NotEmpty(t, cookie.Value)
	assert.NotEqual(t, before, cookie.Value)
	assert.True(t, cookie.Expires.After(time.Now()))

	expected, ok := strategy.UserAgentState(newTestContext())

	require.True(t, ok)
	assert.Equal(t, expected, cookie.Value)
}

func newTestUserAgentStateStrategy(t *testing.T, repository Repository) Strategy {
	t.Helper()

	config := schema.SessionCookie{
		SessionCookieCommon: schema.SessionCookieCommon{
			Name:       testName,
			SameSite:   "lax",
			Expiration: testExpiration,
			RememberMe: testRememberMe,

			AnonymousExpiration: testAnonymousExpiration,
		},
		Domain: testDomain,
	}

	return NewStrategy(config, clock.New(), newTestCodec(t), repository, WithUserAgentState(true))
}
