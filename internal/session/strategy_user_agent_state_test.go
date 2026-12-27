// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"context"
	"net/http"
	"strings"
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

func TestUserAgentStateShouldReplaceSignedInStateWithoutSessionCookieOnFirstPartyRequest(t *testing.T) {
	testCases := []struct {
		name string
		have func(strategy Strategy, ctx *testContext) (state string)
	}{
		{
			"ShouldReplaceOnUserAgentState",
			func(strategy Strategy, ctx *testContext) (state string) {
				state, ok := strategy.UserAgentState(ctx)
				require.True(t, ok)

				return state
			},
		},
		{
			"ShouldReplaceOnGet",
			func(strategy Strategy, ctx *testContext) (state string) {
				userSession, err := strategy.Get(ctx)
				require.NoError(t, err)
				assert.True(t, userSession.IsAnonymous())

				return ctx.cookies[UserAgentStateCookieName(testName)]
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			strategy := newTestUserAgentStateStrategy(t, newTestRepository())
			saved := newTestSavedContext(t, strategy, testUsername)

			before := saved.cookies[UserAgentStateCookieName(testName)]
			require.NotEmpty(t, before)

			ctx := newTestContext()
			ctx.firstParty = true
			ctx.cookies[UserAgentStateCookieName(testName)] = before

			state := tc.have(strategy, ctx)

			assert.Equal(t, 1, ctx.set)
			assert.NotEqual(t, before, state)
			assertSignedOutUserAgentState(t, strategy, ctx, before)
		})
	}
}

func TestUserAgentStateShouldNotReissueSignedOutStateOnFirstPartyRequest(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())

	expected, ok := strategy.UserAgentState(newTestContext())
	require.True(t, ok)

	ctx := newTestContext()
	ctx.firstParty = true
	ctx.cookies[UserAgentStateCookieName(testName)] = expected

	_, err := strategy.Get(ctx)
	require.NoError(t, err)

	state, ok := strategy.UserAgentState(ctx)

	assert.True(t, ok)
	assert.Equal(t, expected, state)
	assert.Zero(t, ctx.set)
}

func TestUserAgentStateShouldIssueMissingStateOnGet(t *testing.T) {
	testCases := []struct {
		name       string
		firstParty bool
		session    bool
		signedIn   bool
		expected   bool
	}{
		{"ShouldIssueSignedOutOnFirstPartyRequest", true, false, false, true},
		{"ShouldIssueSignedOutWithSessionCookieOfMissingSession", false, true, false, true},
		{"ShouldIssueSignedInWithSessionCookie", false, true, true, true},
		{"ShouldIssueSignedInOnFirstPartyRequest", true, true, true, true},
		{"ShouldNotIssueWithoutSessionCookieOnOtherRequest", false, false, false, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			strategy := newTestUserAgentStateStrategy(t, newTestRepository())
			ctx := newTestContext()

			var expected string

			switch {
			case tc.signedIn:
				ctx = newTestSavedContext(t, strategy, testUsername)
				expected = ctx.cookies[UserAgentStateCookieName(testName)]

				delete(ctx.cookies, UserAgentStateCookieName(testName))
				delete(ctx.jar, UserAgentStateCookieName(testName))
			case tc.session:
				ctx.cookies[testNameSession] = newTestCookie("a-session-which-no-longer-exists")
			}

			ctx.firstParty = tc.firstParty
			ctx.set = 0

			userSession, err := strategy.Get(ctx)
			require.NoError(t, err)

			assert.Equal(t, tc.signedIn, !userSession.IsAnonymous())

			if !tc.expected {
				assert.Zero(t, ctx.set)
				assert.NotContains(t, ctx.jar, UserAgentStateCookieName(testName))

				return
			}

			require.Contains(t, ctx.jar, UserAgentStateCookieName(testName))

			state := ctx.jar[UserAgentStateCookieName(testName)].Value

			if tc.signedIn {
				assert.Equal(t, expected, state)
			} else {
				assertIsSignedOutUserAgentState(t, strategy, state)
			}
		})
	}
}

func TestUserAgentStateShouldReplaceStaleState(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())
	ctx := newTestContext()

	ctx.cookies[testNameSession] = newTestCookie("a-session-which-no-longer-exists")
	ctx.cookies[UserAgentStateCookieName(testName)] = "abc"

	state, ok := strategy.UserAgentState(ctx)

	require.True(t, ok)
	assert.Equal(t, state, ctx.cookies[UserAgentStateCookieName(testName)])
	assertIsSignedOutUserAgentState(t, strategy, state)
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

func TestUserAgentStateShouldNotOutliveTheSessionCookie(t *testing.T) {
	now := time.Unix(1700000000, 0)

	config := schema.SessionCookie{
		SessionCookieCommon: schema.SessionCookieCommon{
			Name:       testName,
			SameSite:   "lax",
			Expiration: testExpiration,
			RememberMe: testRememberMe,
		},
		Domain: testDomain,
	}

	strategy, ok := NewStrategy(config, clock.NewFixed(now), newTestCodec(t), newTestRepository(), WithUserAgentState(true)).(*DefaultStrategy)
	require.True(t, ok)

	testCases := []struct {
		name     string
		expires  int64
		expected time.Time
	}{
		{"ShouldMatchSessionCookieIssuedNow", now.Add(testExpiration).Unix(), now.Add(sessionCookieLifetimeMinimum)},
		{"ShouldMatchSessionCookieIssuedEarlier", now.Add(-time.Hour).Add(testExpiration).Unix(), now.Add(-time.Hour).Add(sessionCookieLifetimeMinimum)},
		{"ShouldNotExceedLifetimeForFutureExpiry", now.Add(time.Hour).Add(testExpiration).Unix(), now.Add(sessionCookieLifetimeMinimum)},
		{"ShouldUseLifetimeWithoutExpiry", 0, now.Add(sessionCookieLifetimeMinimum)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newTestContext()

			userSession := strategy.New(testUsername)
			userSession.SetOneFactorPassword(now, false)
			userSession.Expires = tc.expires

			require.False(t, userSession.IsAnonymous())

			strategy.issueUserAgentState(ctx, &userSession)

			cookie := ctx.jar[UserAgentStateCookieName(testName)]

			require.NotNil(t, cookie)
			assert.Equal(t, tc.expected, cookie.Expires)
		})
	}
}

func TestUserAgentStateShouldNotIssueOnGetWithoutCookiesOrFirstPartyRequest(t *testing.T) {
	testCases := []struct {
		name    string
		cookies map[string]string
	}{
		{"ShouldNotIssueWithoutCookies", map[string]string{}},
		{"ShouldNotReplaceWithoutSessionCookie", map[string]string{UserAgentStateCookieName(testName): "abc"}},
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

func TestUserAgentStateShouldReplaceStateWhenItCanNotBeDeterminedIfTheSessionMoved(t *testing.T) {
	repository := &failingIssuerRepository{testRepository: newTestRepository()}
	strategy := newTestUserAgentStateStrategy(t, repository)

	p, ok := strategy.(*DefaultStrategy)
	require.True(t, ok)

	repository.issuer = p.authzIssuer

	ctx := newTestContext()

	ctx.cookies[testNameSession] = newTestCookie("an-identifier-which-does-not-exist")
	ctx.cookies[UserAgentStateCookieName(testName)] = "abc"

	state, ok := strategy.UserAgentState(ctx)
	require.True(t, ok)

	assert.Equal(t, 1, repository.calls)
	assert.Equal(t, 1, ctx.set)
	assert.NotEqual(t, "abc", state)
	assertIsSignedOutUserAgentState(t, strategy, state)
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

func TestUserAgentStateShouldDifferPerSignedOutUserAgent(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())

	first, ok := strategy.UserAgentState(newTestContext())
	require.True(t, ok)

	second, ok := strategy.UserAgentState(newTestContext())
	require.True(t, ok)

	assert.NotEqual(t, first, second)
	assertIsSignedOutUserAgentState(t, strategy, first)
	assertIsSignedOutUserAgentState(t, strategy, second)
}

func TestUserAgentStateShouldDifferPerSignOut(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())

	first := newTestSavedContext(t, strategy, testUsername)
	require.NoError(t, strategy.Destroy(first))

	second := newTestSavedContext(t, strategy, testUsername)
	require.NoError(t, strategy.Destroy(second))

	assert.NotEqual(t, first.cookies[UserAgentStateCookieName(testName)], second.cookies[UserAgentStateCookieName(testName)])
}

func TestUserAgentStateShouldKeepSignedOutStateWhileSignedOut(t *testing.T) {
	testCases := []struct {
		name string
		have func(t *testing.T, strategy Strategy, ctx *testContext)
	}{
		{
			"ShouldKeepOnUserAgentState",
			func(t *testing.T, strategy Strategy, ctx *testContext) {
				_, ok := strategy.UserAgentState(ctx)
				require.True(t, ok)
			},
		},
		{
			"ShouldKeepOnSaveOfAnonymousSession",
			func(t *testing.T, strategy Strategy, ctx *testContext) {
				userSession := newTestAnonymousSessionWithState(strategy)

				require.NoError(t, strategy.Save(ctx, &userSession))
			},
		},
		{
			"ShouldKeepOnDestroy",
			func(t *testing.T, strategy Strategy, ctx *testContext) {
				require.NoError(t, strategy.Destroy(ctx))
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			strategy := newTestUserAgentStateStrategy(t, newTestRepository())

			expected, ok := strategy.UserAgentState(newTestContext())
			require.True(t, ok)

			ctx := newTestContext()
			ctx.firstParty = true
			ctx.cookies[UserAgentStateCookieName(testName)] = expected

			tc.have(t, strategy, ctx)

			assert.Equal(t, expected, ctx.cookies[UserAgentStateCookieName(testName)])
		})
	}
}

func TestUserAgentStateShouldReplaceInvalidSignedOutState(t *testing.T) {
	strategy := newTestUserAgentStateStrategy(t, newTestRepository())

	valid, ok := strategy.UserAgentState(newTestContext())
	require.True(t, ok)

	nonce, signature, found := strings.Cut(valid, ".")
	require.True(t, found)

	other := newTestUserAgentStateStrategyWithDomain(t, newTestRepository(), "example2.com")

	elsewhere, ok := other.UserAgentState(newTestContext())
	require.True(t, ok)

	testCases := []struct {
		name  string
		state string
	}{
		{"ShouldReplaceConstant", "abc"},
		{"ShouldReplaceForgedSignature", nonce + "." + strings.Repeat("0", len(signature))},
		{"ShouldReplaceOtherNonce", strings.Repeat("a", len(nonce)) + "." + signature},
		{"ShouldReplaceEmptyNonce", "." + signature},
		{"ShouldReplaceMissingSignature", nonce},
		{"ShouldReplaceOtherDomain", elsewhere},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newTestContext()
			ctx.firstParty = true
			ctx.cookies[UserAgentStateCookieName(testName)] = tc.state

			state, ok := strategy.UserAgentState(ctx)
			require.True(t, ok)

			assert.Equal(t, 1, ctx.set)
			assert.NotEqual(t, tc.state, state)
			assertIsSignedOutUserAgentState(t, strategy, state)
		})
	}
}

func TestUserAgentStateShouldReturnFalseWhenNonceCannotBeGenerated(t *testing.T) {
	config := schema.SessionCookie{
		SessionCookieCommon: schema.SessionCookieCommon{
			Name:       testName,
			SameSite:   "lax",
			Expiration: testExpiration,
			RememberMe: testRememberMe,
		},
		Domain: testDomain,
	}

	codec, err := NewCodec(testSecret, newTestHMACKeys(), &failingRandom{Provider: random.NewMathematical()})
	require.NoError(t, err)

	strategy := NewStrategy(config, clock.New(), codec, newTestRepository(), WithUserAgentState(true))

	assertNoUserAgentState(t, strategy, newTestContext())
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
	assertIsSignedOutUserAgentState(t, strategy, cookie.Value)
}

func assertIsSignedOutUserAgentState(t *testing.T, strategy Strategy, state string) {
	t.Helper()

	p, ok := strategy.(*DefaultStrategy)
	require.True(t, ok)

	assert.True(t, p.isSignedOutUserAgentState(state), state)
}

func newTestUserAgentStateStrategy(t *testing.T, repository Repository) Strategy {
	t.Helper()

	return newTestUserAgentStateStrategyWithDomain(t, repository, testDomain)
}

func newTestUserAgentStateStrategyWithDomain(t *testing.T, repository Repository, domain string) Strategy {
	t.Helper()

	config := schema.SessionCookie{
		SessionCookieCommon: schema.SessionCookieCommon{
			Name:       testName,
			SameSite:   "lax",
			Expiration: testExpiration,
			RememberMe: testRememberMe,

			AnonymousExpiration: testAnonymousExpiration,
		},
		Domain: domain,
	}

	return NewStrategy(config, clock.New(), newTestCodec(t), repository, WithUserAgentState(true))
}

type failingIssuerRepository struct {
	*testRepository

	issuer string
	calls  int
}

func (r *failingIssuerRepository) Get(ctx context.Context, issuer, id string) (record Record, err error) {
	if issuer == r.issuer {
		r.calls++

		return nil, context.DeadlineExceeded
	}

	return r.testRepository.Get(ctx, issuer, id)
}
