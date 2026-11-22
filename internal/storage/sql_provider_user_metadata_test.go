// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/model"
)

func TestSQLProviderRevokeOAuth2SessionsByUsername(t *testing.T) {
	testCases := []struct {
		Name   string
		Setup  func(t *testing.T, ctx context.Context, provider *SQLiteProvider)
		Err    string
		Assert func(t *testing.T, ctx context.Context, provider *SQLiteProvider)
	}{
		{
			Name: "ShouldRevokeEveryTable",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataOAuth2State(t, ctx, provider, "john", testUserMetadataSubjectJohn, time.Now().Add(time.Hour))
				newTestUserMetadataOAuth2State(t, ctx, provider, "fred", testUserMetadataSubjectFred, time.Now().Add(time.Hour))
			},
			Err: "",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assertTestUserMetadataOAuth2StateRevoked(t, ctx, provider, testUserMetadataSubjectJohn)
				assertTestUserMetadataOAuth2StateActive(t, ctx, provider, testUserMetadataSubjectFred)

				opaqueID, err := provider.LoadUserOpaqueIdentifier(ctx, testUserMetadataSubjectJohn)
				require.NoError(t, err)
				require.NotNil(t, opaqueID)
				assert.Equal(t, "john", opaqueID.Username)
			},
		},
		{
			Name: "ShouldNotExtendAnExpiredConsentSession",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataOAuth2State(t, ctx, provider, "john", testUserMetadataSubjectJohn, testUserMetadataExpired)
			},
			Err: "",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.True(t, testUserMetadataExpired.Equal(loadTestUserMetadataConsentSessionExpiresAt(t, ctx, provider, testUserMetadataSubjectJohn)))
			},
		},
		{
			Name: "ShouldDoNothingWhenTheUserHasNoOpaqueIdentifiers",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataOAuth2State(t, ctx, provider, "fred", testUserMetadataSubjectFred, time.Now().Add(time.Hour))
			},
			Err: "",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assertTestUserMetadataOAuth2StateActive(t, ctx, provider, testUserMetadataSubjectFred)
			},
		},
		{
			Name: "ShouldRollBackEveryTableWhenAStatementFails",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataOAuth2State(t, ctx, provider, "john", testUserMetadataSubjectJohn, time.Now().Add(time.Hour))
				newTestUserMetadataFailingConsentSessionUpdate(t, ctx, provider)
			},
			Err: "error revoking oauth2 consent sessions for user 'john': boom",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assertTestUserMetadataOAuth2StateActive(t, ctx, provider, testUserMetadataSubjectJohn)
			},
		},
		{
			Name: "ShouldReturnTheRollbackError",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataOAuth2State(t, ctx, provider, "john", testUserMetadataSubjectJohn, time.Now().Add(time.Hour))
				newTestUserMetadataFailingConsentSessionUpdate(t, ctx, provider)

				provider.db = &testUserMetadataSQLXDB{SQLXDB: provider.db, rollbackErr: errors.New("rollback failed")}
			},
			Err: "error revoking oauth2 consent sessions for user 'john': boom: error rolling back transaction: rollback failed",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assertTestUserMetadataOAuth2StateActive(t, ctx, provider, testUserMetadataSubjectJohn)
			},
		},
		{
			Name: "ShouldReturnTheBeginError",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataOAuth2State(t, ctx, provider, "john", testUserMetadataSubjectJohn, time.Now().Add(time.Hour))

				provider.db = &testUserMetadataSQLXDB{SQLXDB: provider.db, beginErr: errors.New("begin failed")}
			},
			Err: "error beginning transaction to revoke oauth2 sessions for user 'john': begin failed",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assertTestUserMetadataOAuth2StateActive(t, ctx, provider, testUserMetadataSubjectJohn)
			},
		},
		{
			Name: "ShouldReturnTheCommitError",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataOAuth2State(t, ctx, provider, "john", testUserMetadataSubjectJohn, time.Now().Add(time.Hour))

				provider.db = &testUserMetadataSQLXDB{SQLXDB: provider.db, commitErr: errors.New("commit failed")}
			},
			Err: "error committing transaction to revoke oauth2 sessions for user 'john': commit failed",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assertTestUserMetadataOAuth2StateActive(t, ctx, provider, testUserMetadataSubjectJohn)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			provider := newTestSQLiteProvider(t)

			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			if tc.Setup != nil {
				tc.Setup(t, ctx, provider)
			}

			err := provider.RevokeOAuth2SessionsByUsername(ctx, "john")

			if tc.Err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.Err)
			}

			if tc.Assert != nil {
				tc.Assert(t, ctx, provider)
			}
		})
	}
}

func TestSQLProviderUserMetadata(t *testing.T) {
	testCases := []struct {
		Name   string
		Setup  func(t *testing.T, ctx context.Context, provider *SQLiteProvider)
		Invoke func(ctx context.Context, provider *SQLiteProvider) error
		Assert func(t *testing.T, ctx context.Context, provider *SQLiteProvider)
	}{
		{
			Name: "ShouldDeleteUserPreferences",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.SavePreferred2FAMethod(ctx, "john", "totp"))
				require.NoError(t, provider.SavePreferred2FAMethod(ctx, "fred", "webauthn"))
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.DeleteUserPreferencesByUsername(ctx, "john")
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				_, err := provider.LoadPreferred2FAMethod(ctx, "john")
				assert.ErrorIs(t, err, sql.ErrNoRows)

				method, err := provider.LoadPreferred2FAMethod(ctx, "fred")
				require.NoError(t, err)
				assert.Equal(t, "webauthn", method)
			},
		},
		{
			Name: "ShouldDeleteUserPreferencesWhenMissing",
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.DeleteUserPreferencesByUsername(ctx, "john")
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				_, err := provider.LoadPreferred2FAMethod(ctx, "john")
				assert.ErrorIs(t, err, sql.ErrNoRows)
			},
		},
		{
			Name: "ShouldDeleteWebAuthnUserHandle",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.SaveWebAuthnUser(ctx, model.WebAuthnUser{RPID: "example.com", Username: "john", UserID: "john-example-com"}))
				require.NoError(t, provider.SaveWebAuthnUser(ctx, model.WebAuthnUser{RPID: "example.org", Username: "john", UserID: "john-example-org"}))
				require.NoError(t, provider.SaveWebAuthnUser(ctx, model.WebAuthnUser{RPID: "example.com", Username: "fred", UserID: "fred-example-com"}))
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.DeleteWebAuthnUsersByUsername(ctx, "john")
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				user, err := provider.LoadWebAuthnUser(ctx, "example.com", "john")
				require.NoError(t, err)
				assert.Nil(t, user)

				user, err = provider.LoadWebAuthnUser(ctx, "example.org", "john")
				require.NoError(t, err)
				assert.Nil(t, user)

				user, err = provider.LoadWebAuthnUser(ctx, "example.com", "fred")
				require.NoError(t, err)
				require.NotNil(t, user)
				assert.Equal(t, "fred-example-com", user.UserID)
			},
		},
		{
			Name: "ShouldDeleteWebAuthnUserHandleWhenMissing",
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.DeleteWebAuthnUsersByUsername(ctx, "john")
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				user, err := provider.LoadWebAuthnUser(ctx, "example.com", "john")
				require.NoError(t, err)
				assert.Nil(t, user)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)

			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			if tc.Setup != nil {
				tc.Setup(t, ctx, provider)
			}

			require.NoError(t, tc.Invoke(ctx, provider))

			if tc.Assert != nil {
				tc.Assert(t, ctx, provider)
			}
		})
	}
}

var (
	testUserMetadataSubjectJohn = uuid.MustParse("6a8c1c2d-6f3e-4f4b-9b8e-1d2c3b4a5f60")
	testUserMetadataSubjectFred = uuid.MustParse("0f1e2d3c-4b5a-4968-8776-5a4b3c2d1e0f")

	testUserMetadataExpired = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

	testUserMetadataOAuth2SessionTables = []string{
		tableOAuth2AccessTokenSession,
		tableOAuth2AuthorizeCodeSession,
		tableOAuth2DeviceCodeSession,
		tableOAuth2OpenIDConnectSession,
		tableOAuth2PKCERequestSession,
		tableOAuth2RefreshTokenSession,
	}
)

func newTestUserMetadataOpaqueIdentifier(t *testing.T, ctx context.Context, provider *SQLiteProvider, username string, subject uuid.UUID) {
	t.Helper()

	require.NoError(t, provider.SaveUserOpaqueIdentifier(ctx, model.UserOpaqueIdentifier{
		Service:    "openid",
		SectorID:   username,
		Username:   username,
		Identifier: subject,
	}))
}

func newTestUserMetadataPreConfiguration(t *testing.T, ctx context.Context, provider *SQLiteProvider, subject uuid.UUID) {
	t.Helper()

	_, err := provider.SaveOAuth2ConsentPreConfiguration(ctx, model.OAuth2ConsentPreConfig{
		ClientID:  "test-client",
		Subject:   subject,
		CreatedAt: time.Now().Truncate(time.Second),
		Scopes:    model.StringSlicePipeDelimited{"openid"},
	})

	require.NoError(t, err)
}

func newTestUserMetadataOAuth2Sessions(t *testing.T, ctx context.Context, provider *SQLiteProvider, username string, subject uuid.UUID) {
	t.Helper()

	newTestUserMetadataOpaqueIdentifier(t, ctx, provider, username, subject)

	for _, sessionType := range []OAuth2SessionType{
		OAuth2SessionTypeAccessToken,
		OAuth2SessionTypeAuthorizeCode,
		OAuth2SessionTypeOpenIDConnect,
		OAuth2SessionTypePKCEChallenge,
		OAuth2SessionTypeRefreshToken,
	} {
		require.NoError(t, provider.SaveOAuth2Session(ctx, sessionType, model.OAuth2Session{
			ChallengeID:     model.MustNullUUID(model.NewRandomNullUUID()),
			RequestID:       fmt.Sprintf("%s-%s", username, sessionType),
			ClientID:        "test-client",
			Signature:       fmt.Sprintf("%s-%s", username, sessionType),
			Subject:         sql.NullString{Valid: true, String: subject.String()},
			Active:          true,
			RequestedScopes: model.StringSlicePipeDelimited{"openid"},
			GrantedScopes:   model.StringSlicePipeDelimited{"openid"},
			Session:         []byte("{}"),
		}))
	}

	require.NoError(t, provider.SaveOAuth2DeviceCodeSession(ctx, &model.OAuth2DeviceCodeSession{
		RequestID:         fmt.Sprintf("%s-device", username),
		ClientID:          "test-client",
		Signature:         fmt.Sprintf("%s-device", username),
		UserCodeSignature: fmt.Sprintf("%s-user-code", username),
		Subject:           sql.NullString{Valid: true, String: subject.String()},
		RequestedAt:       time.Now(),
		CheckedAt:         time.Now(),
		RequestedScopes:   model.StringSlicePipeDelimited{"openid"},
		GrantedScopes:     model.StringSlicePipeDelimited{"openid"},
		Active:            true,
		Session:           []byte("{}"),
	}))
}

func countTestUserMetadataRows(t *testing.T, ctx context.Context, provider *SQLiteProvider, table string, subject uuid.UUID, condition string) (count int) {
	t.Helper()

	require.NoError(t, provider.db.GetContext(ctx, &count, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE subject = ? AND (%s);", table, condition), subject.String()))

	return count
}

type testUserMetadataSQLXDB struct {
	SQLXDB

	beginErr    error
	commitErr   error
	rollbackErr error
}

func (db *testUserMetadataSQLXDB) BeginTxx(ctx context.Context, opts *sql.TxOptions) (tx SQLXTx, err error) {
	if db.beginErr != nil {
		return nil, db.beginErr
	}

	if tx, err = db.SQLXDB.BeginTxx(ctx, opts); err != nil {
		return nil, err
	}

	return &testUserMetadataSQLXTx{SQLXTx: tx, commitErr: db.commitErr, rollbackErr: db.rollbackErr}, nil
}

type testUserMetadataSQLXTx struct {
	SQLXTx

	commitErr   error
	rollbackErr error
}

func (tx *testUserMetadataSQLXTx) Commit() (err error) {
	if tx.commitErr != nil {
		_ = tx.SQLXTx.Rollback()

		return tx.commitErr
	}

	return tx.SQLXTx.Commit()
}

func (tx *testUserMetadataSQLXTx) Rollback() (err error) {
	if err = tx.SQLXTx.Rollback(); err != nil {
		return err
	}

	return tx.rollbackErr
}

func newTestUserMetadataOAuth2State(t *testing.T, ctx context.Context, provider *SQLiteProvider, username string, subject uuid.UUID, expires time.Time) {
	t.Helper()

	newTestUserMetadataOAuth2Sessions(t, ctx, provider, username, subject)
	newTestUserMetadataPreConfiguration(t, ctx, provider, subject)

	require.NoError(t, provider.SaveOAuth2ConsentSession(ctx, &model.OAuth2ConsentSession{
		ChallengeID:     uuid.New(),
		ClientID:        "test-client",
		Subject:         uuid.NullUUID{UUID: subject, Valid: true},
		RequestedAt:     time.Now(),
		ExpiresAt:       expires,
		RequestedScopes: model.StringSlicePipeDelimited{"openid"},
		GrantedScopes:   model.StringSlicePipeDelimited{"openid"},
	}))
}

func newTestUserMetadataFailingConsentSessionUpdate(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
	t.Helper()

	_, err := provider.db.ExecContext(ctx, fmt.Sprintf("CREATE TRIGGER test_fail_update BEFORE UPDATE ON %s BEGIN SELECT RAISE(ABORT, 'boom'); END;", tableOAuth2ConsentSession))

	require.NoError(t, err)
}

func assertTestUserMetadataOAuth2StateActive(t *testing.T, ctx context.Context, provider *SQLiteProvider, subject uuid.UUID) {
	t.Helper()

	for _, table := range testUserMetadataOAuth2SessionTables {
		assert.Equal(t, 1, countTestUserMetadataRows(t, ctx, provider, table, subject, "active = TRUE AND revoked = FALSE"), table)
	}

	assert.Equal(t, 1, countTestUserMetadataRows(t, ctx, provider, tableOAuth2ConsentPreConfiguration, subject, "revoked = FALSE"))
	assert.True(t, loadTestUserMetadataConsentSessionExpiresAt(t, ctx, provider, subject).After(time.Now()))
}

func assertTestUserMetadataOAuth2StateRevoked(t *testing.T, ctx context.Context, provider *SQLiteProvider, subject uuid.UUID) {
	t.Helper()

	for _, table := range testUserMetadataOAuth2SessionTables {
		assert.Equal(t, 0, countTestUserMetadataRows(t, ctx, provider, table, subject, "active = TRUE OR revoked = FALSE"), table)
		assert.Equal(t, 1, countTestUserMetadataRows(t, ctx, provider, table, subject, "active = FALSE AND revoked = TRUE"), table)
	}

	assert.Equal(t, 1, countTestUserMetadataRows(t, ctx, provider, tableOAuth2ConsentPreConfiguration, subject, "revoked = TRUE"))
	assert.False(t, loadTestUserMetadataConsentSessionExpiresAt(t, ctx, provider, subject).After(time.Now()))
}

func loadTestUserMetadataConsentSessionExpiresAt(t *testing.T, ctx context.Context, provider *SQLiteProvider, subject uuid.UUID) time.Time {
	t.Helper()

	var row struct {
		ExpiresAt time.Time `db:"expires_at"`
	}

	require.NoError(t, provider.db.GetContext(ctx, &row, fmt.Sprintf("SELECT expires_at FROM %s WHERE subject = ?;", tableOAuth2ConsentSession), subject.String()))

	return row.ExpiresAt
}
