// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/random"
)

func TestNewProvider(t *testing.T) {
	config := &schema.Configuration{
		Session: schema.Session{
			Secret: testSecret,
			Cookies: []schema.SessionCookie{
				{
					SessionCookieCommon: schema.SessionCookieCommon{Name: testName, SameSite: "lax", Expiration: testExpiration},
					Domain:              testDomain,
				},
				{
					SessionCookieCommon: schema.SessionCookieCommon{Name: "other_session", SameSite: "strict", Expiration: testExpiration},
					Domain:              "example.org",
				},
			},
		},
	}

	provider, err := NewProvider(config, newTestHMACKeys(), clock.New(), random.NewMathematical(), newTestRepository())

	require.NoError(t, err)
	require.NotNil(t, provider)

	testCases := []struct {
		name     string
		domain   string
		expected string
		err      string
	}{
		{"ShouldReturnStrategyForFirstDomain", testDomain, testName, ""},
		{"ShouldReturnStrategyForSecondDomain", "example.org", "other_session", ""},
		{"ShouldReturnErrorForUnknownDomain", "example.net", "", "not found"},
		{"ShouldReturnErrorForSubdomainOfConfiguredDomain", "sub.example.com", "", "not found"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			strategy, err := provider.GetStrategy(tc.domain)

			if tc.err != "" {
				assert.EqualError(t, err, tc.err)
				assert.Nil(t, strategy)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, strategy)

			assert.Equal(t, tc.domain, strategy.GetConfig().Domain)
			assert.Equal(t, tc.expected, strategy.GetConfig().Name)
		})
	}
}

func TestDefaultProvider_StartupCheck(t *testing.T) {
	provider, err := NewProvider(&schema.Configuration{Session: schema.Session{Secret: testSecret}}, newTestHMACKeys(), clock.New(), random.NewMathematical(), newTestRepository())

	require.NoError(t, err)

	defaultProvider, ok := provider.(*DefaultProvider)
	require.True(t, ok)

	assert.NoError(t, defaultProvider.StartupCheck())

	_, err = defaultProvider.GetStrategy(testDomain)
	assert.EqualError(t, err, "not found")
}

func TestDefaultProviderDestroyByUsername(t *testing.T) {
	testCases := []struct {
		Name       string
		Repository func(base *testRepository) Repository
		Exclude    bool
		Expected   string
		Remaining  int
	}{
		{
			Name:       "ShouldDestroySessionsOnEveryDomain",
			Repository: nil,
			Exclude:    false,
			Expected:   "",
			Remaining:  1,
		},
		{
			Name:       "ShouldKeepTheExcludedSession",
			Repository: nil,
			Exclude:    true,
			Expected:   "",
			Remaining:  2,
		},
		{
			Name: "ShouldAttemptEveryDomainAndJoinTheFailures",
			Repository: func(base *testRepository) Repository {
				return &destroyFailingRepository{testRepository: base, lookup: true}
			},
			Exclude: false,
			Expected: "error destroying the sessions on the cookie domain 'example.com': error occurred retrieving the sessions from backend: lookup failed\n" +
				"error destroying the sessions on the cookie domain 'example.org': error occurred retrieving the sessions from backend: lookup failed",
			Remaining: 3,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			base := newTestRepository()

			var repository Repository = base

			if tc.Repository != nil {
				repository = tc.Repository(base)
			}

			provider := &DefaultProvider{strategies: map[string]Strategy{}}

			for _, domain := range []string{"example.org", testDomain} {
				provider.strategies[domain] = newTestStrategyWithRepository(t, repository, func(config *schema.SessionCookie) {
					config.Domain = domain
				})
			}

			var exclude []string

			for _, session := range []struct{ domain, username string }{{testDomain, testUsername}, {"example.org", testUsername}, {"example.org", "fred"}} {
				strategy, err := provider.GetStrategy(session.domain)
				require.NoError(t, err)

				userSession := strategy.New(session.username)

				require.NoError(t, strategy.Save(newTestContext(), &userSession))

				if tc.Exclude && session.domain == "example.org" && session.username == testUsername {
					exclude = append(exclude, userSession.PublicID)
				}
			}

			err := provider.DestroyByUsername(context.Background(), testUsername, exclude...)

			if tc.Expected == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Expected)
			}

			assert.Len(t, base.data, tc.Remaining)
		})
	}
}

func TestNewProviderShouldReturnCodecErrors(t *testing.T) {
	keys := newTestHMACKeys()
	keys.SessionCSRF = nil

	provider, err := NewProvider(&schema.Configuration{Session: schema.Session{Secret: testSecret}}, keys, clock.New(), random.NewMathematical(), newTestRepository())

	assert.Nil(t, provider)
	assert.EqualError(t, err, "error occurred creating the session codec: every hmac key is required")
}
