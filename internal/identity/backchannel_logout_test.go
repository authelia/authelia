// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"authelia.com/client/oauth2"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/storage"
)

func TestProvidersBackChannelLogout(t *testing.T) {
	server := newTestOpenIDConnectServer(t)

	config := server.config()
	first, second := config, config
	first.ClientID, second.ClientID = "first", "second"

	replay := &testLogoutReplayStorage{records: map[string]time.Time{}}
	options := providerOptions{caCertPool: newTestCertPool(server.Server), replay: NewLogoutReplay(replay, clock.New())}

	a, err := newOpenIDConnectProvider("a", &first, options)
	require.NoError(t, err)

	b, err := newOpenIDConnectProvider("b", &second, options)
	require.NoError(t, err)

	discord, err := newDiscordProvider("discord", &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: ProviderTypeDiscord, Name: "Discord", ClientID: "discord", ClientSecret: "secret"}, options)
	require.NoError(t, err)

	providers := NewProvidersWith(a, newClaimsMappedProvider(b, map[string]string{"email": "claims.alt"}), discord)

	other, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	claims := func(changes map[string]any) jwt.MapClaims {
		now := time.Now()

		return merge(map[string]any{
			"iss": server.URL, "aud": "second", "sub": "abc123", "sid": "the-sid", "jti": fmt.Sprint(now.UnixNano()),
			"iat": now.Unix(), "exp": now.Add(time.Minute).Unix(),
			"events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}},
		}, changes)
	}

	testCases := []struct {
		name     string
		have     string
		provider string
		expected BackChannelLogout
		err      error
	}{
		{"ShouldChooseTheProviderWithTheClient", signTestLogoutToken(t, server, claims(nil)), "b", BackChannelLogout{Issuer: server.URL, Subject: "abc123", SessionID: "the-sid"}, nil},
		{"ShouldAcceptAListOfAudiences", signTestLogoutToken(t, server, claims(map[string]any{"aud": []string{"first"}})), "a", BackChannelLogout{Issuer: server.URL, Subject: "abc123", SessionID: "the-sid"}, nil},
		{"ShouldAcceptOnlyASubject", signTestLogoutToken(t, server, claims(map[string]any{"sid": nil})), "b", BackChannelLogout{Issuer: server.URL, Subject: "abc123"}, nil},
		{"ShouldRefuseAnotherKey", signTestLogoutTokenWith(t, jwt.SigningMethodRS256, other, "kid1", claims(nil)), "", BackChannelLogout{}, oauth2.ErrSignatureInvalid},
		{"ShouldRefuseNoAlgorithm", signTestLogoutTokenWith(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, "", claims(nil)), "", BackChannelLogout{}, oauth2.ErrSignatureInvalid},
		{"ShouldRefuseAnUnknownClient", signTestLogoutToken(t, server, claims(map[string]any{"aud": "third"})), "", BackChannelLogout{}, ErrLogoutTokenInvalid},
		{"ShouldRefuseAnUnknownIssuer", signTestLogoutToken(t, server, claims(map[string]any{"iss": "https://other.example.com"})), "", BackChannelLogout{}, ErrLogoutTokenInvalid},
		{"ShouldRefuseWithoutAnAudience", signTestLogoutToken(t, server, claims(map[string]any{"aud": nil})), "", BackChannelLogout{}, ErrLogoutTokenInvalid},
		{"ShouldRefuseAValueWhichIsNotAToken", "abc", "", BackChannelLogout{}, ErrLogoutTokenInvalid},
		{"ShouldRefuseAnInvalidPayload", "a.!.c", "", BackChannelLogout{}, ErrLogoutTokenInvalid},
		{"ShouldRefuseNoValue", "", "", BackChannelLogout{}, ErrLogoutTokenInvalid},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				used   string
				logout BackChannelLogout
			)

			err := providers.BackChannelLogout(t.Context(), url.Values{"logout_token": {tc.have}}, func(_ context.Context, provider Provider, l BackChannelLogout) error {
				used, logout = provider.ID(), l

				return nil
			})

			if tc.err != nil {
				assert.ErrorIs(t, err, ErrLogoutTokenInvalid)
				assert.ErrorIs(t, err, tc.err)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.provider, used)
			assert.Equal(t, tc.expected, logout)
		})
	}

	t.Run("ShouldNotEndTheSessionsAgainForARepeatedToken", func(t *testing.T) {
		parameters := url.Values{"logout_token": {signTestLogoutToken(t, server, claims(map[string]any{"jti": "replayed"}))}}

		calls := 0
		end := func(context.Context, Provider, BackChannelLogout) error {
			calls++

			return nil
		}

		require.NoError(t, providers.BackChannelLogout(t.Context(), parameters, end))
		require.NoError(t, providers.BackChannelLogout(t.Context(), parameters, end))
		assert.Equal(t, 1, calls)
	})

	t.Run("ShouldAcceptTheSameTokenAfterAFailure", func(t *testing.T) {
		parameters := url.Values{"logout_token": {signTestLogoutToken(t, server, claims(map[string]any{"jti": "retried"}))}}
		refused := errors.New("connection refused")

		err := providers.BackChannelLogout(t.Context(), parameters, func(context.Context, Provider, BackChannelLogout) error { return refused })
		require.ErrorIs(t, err, refused)
		assert.NotErrorIs(t, err, ErrLogoutTokenInvalid)

		calls := 0

		require.NoError(t, providers.BackChannelLogout(t.Context(), parameters, func(context.Context, Provider, BackChannelLogout) error {
			calls++

			return nil
		}))
		assert.Equal(t, 1, calls)
	})

	t.Run("ShouldNotRefuseTheTokenWhenTheStorageFails", func(t *testing.T) {
		replay.err = errors.New("connection refused")

		err := providers.BackChannelLogout(t.Context(), url.Values{"logout_token": {signTestLogoutToken(t, server, claims(nil))}}, func(context.Context, Provider, BackChannelLogout) error { return nil })

		require.ErrorIs(t, err, replay.err)
		assert.NotErrorIs(t, err, ErrLogoutTokenInvalid)
	})
}

func TestLogoutReplayShouldNotReportAnExpiredRecord(t *testing.T) {
	now := time.Unix(1700000000, 0)
	fixed := clock.NewFixed(now)
	replay := NewLogoutReplay(&testLogoutReplayStorage{records: map[string]time.Time{}}, fixed)

	require.NoError(t, replay.Record(t.Context(), "key", now.Add(time.Minute)))
	require.NoError(t, replay.Record(t.Context(), "key", now.Add(time.Minute)))

	used, err := replay.Used(t.Context(), "key")
	require.NoError(t, err)
	assert.True(t, used)

	fixed.Set(now.Add(time.Minute * 2))

	used, err = replay.Used(t.Context(), "key")
	require.NoError(t, err)
	assert.False(t, used)
}

func TestSessionCollector(t *testing.T) {
	refused := errors.New("connection refused")

	testCases := []struct {
		name     string
		found    map[string][]bool
		err      error
		expected []int
	}{
		{"ShouldRemoveTheRecordsOfAbsentSessions", map[string][]bool{"a": {true}, "b": {false, false}}, nil, []int{2}},
		{"ShouldRetainASessionWhichWasBeingRegenerated", map[string][]bool{"a": {false, true}, "b": {false, false}}, nil, []int{2}},
		{"ShouldRemoveNothingWhenALookupFails", map[string][]bool{"a": {false, false}, "b": {false, false}}, refused, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			store := &testSessionCollectorStorage{sessions: []model.ExternalIdentitySession{{ID: 1, PublicID: "a"}, {ID: 2, PublicID: "b"}}}
			collector := NewSessionCollector(store, &testSessionLookup{found: tc.found, err: tc.err}, clock.New(), time.Millisecond)

			err := collector.GarbageCollection(t.Context())

			if tc.err == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, tc.err)
			}

			assert.Equal(t, tc.expected, store.deleted)
			assert.Equal(t, 2, store.expired)
			assert.Equal(t, 15*time.Minute, collector.GarbageCollectionFrequency(t.Context()))
		})
	}
}

func TestProvidersBackChannelLogoutTokenType(t *testing.T) {
	server := newTestOpenIDConnectServer(t)

	testCases := []struct {
		name     string
		have     any
		allow    bool
		expected bool
	}{
		{"ShouldAcceptTheType", "logout+jwt", false, true},
		{"ShouldRefuseTheGenericTypeByDefault", "JWT", false, false},
		{"ShouldRefuseNoTypeByDefault", nil, false, false},
		{"ShouldAcceptTheTypeWhenUntypedAllowed", "logout+jwt", true, true},
		{"ShouldAcceptTheGenericTypeWhenUntypedAllowed", "JWT", true, true},
		{"ShouldAcceptNoTypeWhenUntypedAllowed", nil, true, true},
		{"ShouldRefuseAnotherTypeWhenUntypedAllowed", "at+jwt", true, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := server.config()
			config.AllowUntypedLogoutTokens = tc.allow

			provider, err := newOpenIDConnectProvider("example", &config, providerOptions{caCertPool: newTestCertPool(server.Server), replay: NewLogoutReplay(&testLogoutReplayStorage{records: map[string]time.Time{}}, clock.New())})
			require.NoError(t, err)

			now := time.Now()

			token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
				"iss": server.URL, "aud": "client", "sub": "abc123", "jti": "the-jti", "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(),
				"events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}},
			})

			token.Header["kid"] = "kid1"

			if tc.have == nil {
				delete(token.Header, "typ")
			} else {
				token.Header["typ"] = tc.have
			}

			raw, err := token.SignedString(server.key)
			require.NoError(t, err)

			called := false

			err = NewProvidersWith(provider).BackChannelLogout(t.Context(), url.Values{"logout_token": {raw}}, func(context.Context, Provider, BackChannelLogout) error {
				called = true

				return nil
			})

			assert.Equal(t, tc.expected, called)

			if tc.expected {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, ErrLogoutTokenInvalid)
			}
		})
	}
}

type testLogoutReplayStorage struct {
	records map[string]time.Time
	err     error
}

func (s *testLogoutReplayStorage) SaveOAuth2BlacklistedIssuerJTI(_ context.Context, jti model.OAuth2BlacklistedIssuerJTI) error {
	if s.err != nil {
		return s.err
	}

	if _, ok := s.records[jti.Signature]; ok {
		return fmt.Errorf("error inserting: %w", storage.ErrNoRowsAffected)
	}

	s.records[jti.Signature] = jti.ExpiresAt

	return nil
}

func (s *testLogoutReplayStorage) LoadOAuth2BlacklistedIssuerJTI(_ context.Context, issuer, signature string) (*model.OAuth2BlacklistedIssuerJTI, error) {
	if s.err != nil {
		return nil, s.err
	}

	expires, ok := s.records[signature]
	if !ok {
		return nil, fmt.Errorf("error selecting: %w", sql.ErrNoRows)
	}

	return &model.OAuth2BlacklistedIssuerJTI{Issuer: issuer, Signature: signature, ExpiresAt: expires}, nil
}

type testSessionLookup struct {
	found map[string][]bool
	err   error
}

func (l *testSessionLookup) GetByPublicID(_ context.Context, _, pid string) (found bool, err error) {
	if l.err != nil {
		return false, l.err
	}

	found = l.found[pid][0]
	l.found[pid] = l.found[pid][1:]

	return found, nil
}

type testSessionCollectorStorage struct {
	sessions []model.ExternalIdentitySession
	deleted  []int
	expired  int
}

func (s *testSessionCollectorStorage) LoadExternalIdentitySessions(_ context.Context, after, _ int) (sessions []model.ExternalIdentitySession, err error) {
	for _, session := range s.sessions {
		if session.ID > after {
			sessions = append(sessions, session)
		}
	}

	return sessions, nil
}

func (s *testSessionCollectorStorage) DeleteExternalIdentitySession(_ context.Context, id int) error {
	s.deleted = append(s.deleted, id)

	return nil
}

func (s *testSessionCollectorStorage) DeleteExpiredExternalIdentityEndSessions(context.Context, time.Time) error {
	return nil
}

func (s *testSessionCollectorStorage) DeleteExpiredExternalIdentityLogouts(context.Context, time.Time) error {
	s.expired++

	return nil
}

func (s *testSessionCollectorStorage) DeleteExpiredOAuth2BlacklistedIssuerJTIs(context.Context, time.Time) error {
	s.expired++

	return nil
}

func signTestLogoutToken(t *testing.T, server *testOpenIDConnectServer, claims jwt.MapClaims) string {
	t.Helper()

	return signTestLogoutTokenWith(t, jwt.SigningMethodRS256, server.key, "kid1", claims)
}

func signTestLogoutTokenWith(t *testing.T, method jwt.SigningMethod, key any, kid string, claims jwt.MapClaims) string {
	t.Helper()

	token := jwt.NewWithClaims(method, claims)

	token.Header["typ"] = "logout+jwt"

	if kid != "" {
		token.Header["kid"] = kid
	}

	raw, err := token.SignedString(key)
	require.NoError(t, err)

	return raw
}
