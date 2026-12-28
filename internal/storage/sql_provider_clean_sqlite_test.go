// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/model"
)

func TestSQLiteProviderStaleOAuth2ConsentSessionsShouldKeepValidTokens(t *testing.T) {
	config := &schema.Configuration{
		Storage: schema.Storage{
			EncryptionKey: "authelia-test-key-not-a-secret-authelia-test-key-not-a-secret",
			Local: &schema.StorageLocal{
				Path: filepath.Join(t.TempDir(), "db.sqlite3"),
			},
		},
	}

	provider, err := NewSQLiteProvider(config)
	require.NoError(t, err)
	require.NoError(t, provider.StartupCheck())

	defer provider.Close()

	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	subject := uuid.New()

	_, err = provider.db.ExecContext(ctx, `INSERT INTO user_opaque_identifier (service, sector_id, username, identifier) VALUES ('openid', '', 'john', ?);`, subject.String())
	require.NoError(t, err)

	consent := func(name string) uuid.UUID {
		challengeID := uuid.New()

		_, err := provider.db.ExecContext(ctx, `
			INSERT INTO oauth2_consent_session (challenge_id, client_id, subject, authorized, granted, requested_at, responded_at, expires_at, form_data, requested_scopes, granted_scopes)
			VALUES (?, ?, ?, TRUE, TRUE, ?, ?, ?, '', 'openid', 'openid');`,
			challengeID.String(), name, subject.String(), now.Add(-time.Hour*2), now.Add(-time.Hour*2), now.Add(-time.Hour))
		require.NoError(t, err)

		return challengeID
	}

	token := func(table string, challengeID uuid.UUID, issued time.Time, active, revoked bool) {
		_, err := provider.db.ExecContext(ctx, `
			INSERT INTO `+table+` (challenge_id, request_id, client_id, signature, subject, requested_at, requested_scopes, granted_scopes, active, revoked, form_data, session_data)
			VALUES (?, ?, 'client', ?, ?, ?, 'openid', 'openid', ?, ?, '', ?);`,
			challengeID.String(), uuid.NewString(), uuid.NewString(), subject.String(), issued, active, revoked, []byte("{}"))
		require.NoError(t, err)
	}

	accessIssuedAfter, refreshIssuedAfter := now.Add(-time.Hour), now.Add(-time.Hour*24)

	consent("none")

	refreshLive := consent("refresh-live")
	token(tableOAuth2RefreshTokenSession, refreshLive, now.Add(-time.Hour*25), false, false)
	token(tableOAuth2RefreshTokenSession, refreshLive, now.Add(-time.Hour), true, false)

	refreshExpired := consent("refresh-expired")
	token(tableOAuth2RefreshTokenSession, refreshExpired, now.Add(-time.Hour*48), true, false)

	refreshRotated := consent("refresh-rotated")
	token(tableOAuth2RefreshTokenSession, refreshRotated, now.Add(-time.Hour), false, false)

	refreshRevoked := consent("refresh-revoked")
	token(tableOAuth2RefreshTokenSession, refreshRevoked, now.Add(-time.Hour), true, true)

	accessLive := consent("access-live")
	token(tableOAuth2AccessTokenSession, accessLive, now.Add(-time.Minute*10), true, false)

	accessExpired := consent("access-expired")
	token(tableOAuth2AccessTokenSession, accessExpired, now.Add(-time.Hour*2), true, false)

	for _, table := range []string{tableOAuth2AuthorizeCodeSession, tableOAuth2OpenIDConnectSession, tableOAuth2PKCERequestSession} {
		token(table, accessLive, now.Add(-time.Hour*2), false, false)
		token(table, accessExpired, now.Add(-time.Hour*2), false, false)
	}

	device := func(challengeID uuid.UUID) {
		_, err := provider.db.ExecContext(ctx, `
			INSERT INTO oauth2_device_code_session (challenge_id, request_id, client_id, signature, user_code_signature, status, subject, requested_at, requested_scopes, granted_scopes, active, form_data, session_data)
			VALUES (?, ?, 'client', ?, ?, 0, ?, ?, '', '', FALSE, '', ?);`, challengeID.String(), uuid.NewString(), uuid.NewString(), uuid.NewString(), subject.String(), now.Add(-time.Hour*2), []byte("{}"))
		require.NoError(t, err)
	}

	device(accessLive)
	device(accessExpired)

	accessRevoked := consent("access-revoked")
	token(tableOAuth2AccessTokenSession, accessRevoked, now.Add(-time.Minute*10), true, true)

	count, err := provider.CountStaleOAuth2ConsentSessions(ctx, now, accessIssuedAfter, time.Time{})
	require.NoError(t, err)
	assert.Equal(t, 5, count, "a refresh token which never expires should keep its consent session however old it is")

	count, err = provider.CountStaleOAuth2ConsentSessions(ctx, now, accessIssuedAfter, refreshIssuedAfter)
	require.NoError(t, err)
	assert.Equal(t, 6, count)

	deleted, err := provider.DeleteStaleOAuth2ConsentSessions(ctx, now, accessIssuedAfter, refreshIssuedAfter)
	require.NoError(t, err)
	assert.Equal(t, 6, deleted)

	var remaining []string

	require.NoError(t, provider.db.SelectContext(ctx, &remaining, `SELECT challenge_id FROM oauth2_consent_session ORDER BY id;`))
	assert.Equal(t, []string{refreshLive.String(), accessLive.String()}, remaining)

	for table, expected := range map[string][]string{
		tableOAuth2AccessTokenSession:   {accessLive.String()},
		tableOAuth2AuthorizeCodeSession: {accessLive.String()},
		tableOAuth2DeviceCodeSession:    {accessLive.String()},
		tableOAuth2OpenIDConnectSession: {accessLive.String()},
		tableOAuth2PKCERequestSession:   {accessLive.String()},
		tableOAuth2RefreshTokenSession:  {refreshLive.String(), refreshLive.String()},
	} {
		var challenges []string

		require.NoError(t, provider.db.SelectContext(ctx, &challenges, "SELECT challenge_id FROM "+table+" ORDER BY id;"))
		assert.Equal(t, expected, challenges, table)
	}
}

func TestSQLiteProviderExpiredOAuth2ConsentSessions(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	zone := time.FixedZone("UTC-12", -12*60*60)

	testCases := []struct {
		name     string
		remove   func(ctx context.Context, provider *SQLiteProvider) (err error)
		expected []string
	}{
		{
			"ShouldOnlyCollectSessionsWithoutResponse",
			func(ctx context.Context, provider *SQLiteProvider) (err error) {
				return provider.DeleteExpiredOAuth2ConsentSessions(ctx, now.In(zone))
			},
			[]string{"pending", "responded"},
		},
		{
			"ShouldCleanAllExpiredSessions",
			func(ctx context.Context, provider *SQLiteProvider) (err error) {
				var count, deleted int

				if count, err = provider.CountStaleOAuth2ConsentSessions(ctx, now.In(zone), now, now); err != nil {
					return err
				}

				if deleted, err = provider.DeleteStaleOAuth2ConsentSessions(ctx, now.In(zone), now, now); err != nil {
					return err
				}

				assert.Equal(t, 2, count)
				assert.Equal(t, 2, deleted)

				return nil
			},
			[]string{"pending"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := t.Context()

			save := func(name string, expires time.Time, responded bool) {
				consent := &model.OAuth2ConsentSession{ChallengeID: uuid.New(), ClientID: name, RequestedAt: now.Add(-time.Hour * 2), ExpiresAt: expires}

				if responded {
					consent.SetRespondedAt(now.Add(-time.Hour*2), 0)
				}

				require.NoError(t, provider.SaveOAuth2ConsentSession(ctx, consent))
			}

			save("pending", now.Add(time.Minute), false)
			save("abandoned", now.Add(-time.Minute), false)
			save("responded", now.Add(-time.Minute), true)

			require.NoError(t, tc.remove(ctx, provider))

			var remaining []string

			require.NoError(t, provider.db.SelectContext(ctx, &remaining, `SELECT client_id FROM oauth2_consent_session ORDER BY id;`))
			assert.Equal(t, tc.expected, remaining)
		})
	}
}

func TestSQLiteProviderExpiredOAuth2UnconsumedSessions(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := t.Context()
	before := time.Now().UTC().Truncate(time.Second)
	zone := time.FixedZone("UTC-12", -12*60*60)

	rows := []struct {
		name            string
		requested       time.Time
		active, revoked bool
	}{
		{"expired", before.Add(-time.Second), true, false},
		{"expired-zone", before.Add(-time.Second).In(zone), true, false},
		{"consumed", before.Add(-time.Second), false, true},
		{"live", before.Add(time.Second), true, false},
	}

	for _, row := range rows {
		_, err := provider.db.ExecContext(ctx, `
			INSERT INTO oauth2_device_code_session (request_id, client_id, signature, user_code_signature, status, requested_at, requested_scopes, granted_scopes, active, form_data, session_data)
			VALUES (?, ?, ?, ?, 0, ?, '', '', ?, '', ?);`, row.name, row.name, row.name, row.name, row.requested, row.active, []byte("{}"))
		require.NoError(t, err)

		require.NoError(t, provider.SaveOAuth2PushedAuthorizationSession(ctx, model.OAuth2PushedAuthorizationSession{Signature: row.name, RequestID: row.name, ClientID: row.name, RequestedAt: row.requested, Revoked: row.revoked, Session: []byte("{}")}))
	}

	require.NoError(t, provider.DeleteExpiredOAuth2DeviceCodeSessions(ctx, before.In(zone)))
	require.NoError(t, provider.DeleteExpiredOAuth2PushedAuthorizationSessions(ctx, before.In(zone)))

	for _, table := range []string{tableOAuth2DeviceCodeSession, tableOAuth2PARContext} {
		var remaining []string

		require.NoError(t, provider.db.SelectContext(ctx, &remaining, "SELECT client_id FROM "+table+" ORDER BY id;"))
		assert.Equal(t, []string{"consumed", "live"}, remaining, table)
	}
}

func TestSQLiteProviderDeleteStaleOAuth2ConsentSessionsShouldRollback(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := t.Context()
	now := time.Now().UTC()

	consent := &model.OAuth2ConsentSession{ChallengeID: uuid.New(), ClientID: "client", RequestedAt: now.Add(-time.Hour * 2), ExpiresAt: now.Add(-time.Hour)}
	require.NoError(t, provider.SaveOAuth2ConsentSession(ctx, consent))

	_, err := provider.db.ExecContext(ctx, `
		INSERT INTO oauth2_device_code_session (challenge_id, request_id, client_id, signature, user_code_signature, status, requested_scopes, granted_scopes, form_data, session_data)
		VALUES (?, 'request', 'client', 'signature', 'user-code', 0, '', '', '', ?);`, consent.ChallengeID.String(), []byte("{}"))

	require.NoError(t, err)

	_, err = provider.db.ExecContext(ctx, `CREATE TRIGGER fail_delete BEFORE DELETE ON oauth2_consent_session BEGIN SELECT RAISE(ABORT, 'refused'); END;`)
	require.NoError(t, err)

	deleted, err := provider.DeleteStaleOAuth2ConsentSessions(ctx, now, now, now)
	assert.EqualError(t, err, "error deleting stale oauth2 consent sessions: refused")
	assert.Equal(t, 0, deleted)

	var count int

	require.NoError(t, provider.db.GetContext(ctx, &count, "SELECT COUNT(*) FROM oauth2_device_code_session;"))
	assert.Equal(t, 1, count)
}
