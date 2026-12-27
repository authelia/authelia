// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"
	"sync"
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
			Name: "ShouldSweepRefreshAndAccessTokensFirstAndLast",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataOAuth2State(t, ctx, provider, "john", testUserMetadataSubjectJohn, time.Now().Add(time.Hour))

				provider.db = &testUserMetadataSQLXDB{SQLXDB: provider.db}
			},
			Err: "",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				db, ok := provider.db.(*testUserMetadataSQLXDB)
				require.True(t, ok)
				require.Len(t, db.queries, 10)

				assert.Equal(t, provider.sqlRevokeOAuth2RefreshTokenSessionsByUsername, db.queries[0])
				assert.Equal(t, provider.sqlRevokeOAuth2AccessTokenSessionsByUsername, db.queries[1])
				assert.Equal(t, provider.sqlRevokeOAuth2RefreshTokenSessionsByUsername, db.queries[8])
				assert.Equal(t, provider.sqlRevokeOAuth2AccessTokenSessionsByUsername, db.queries[9])

				assertTestUserMetadataOAuth2StateRevoked(t, ctx, provider, testUserMetadataSubjectJohn)
			},
		},
		{
			Name: "ShouldNotExtendExpiredConsentSession",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataOAuth2State(t, ctx, provider, "john", testUserMetadataSubjectJohn, testUserMetadataExpired)
			},
			Err: "",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.True(t, testUserMetadataExpired.Equal(loadTestUserMetadataConsentSessionExpiresAt(t, ctx, provider, testUserMetadataSubjectJohn)))
			},
		},
		{
			Name: "ShouldDoNothingWhenUserHasNoOpaqueIdentifiers",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataOAuth2State(t, ctx, provider, "fred", testUserMetadataSubjectFred, time.Now().Add(time.Hour))
			},
			Err: "",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assertTestUserMetadataOAuth2StateActive(t, ctx, provider, testUserMetadataSubjectFred)
			},
		},
		{
			Name: "ShouldRollBackEveryTableWhenStatementFails",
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
			Name: "ShouldReturnRollbackError",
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

func TestSQLProviderRevokeOAuth2SessionsByUsernameShouldRevokeEveryRefreshTokenMode(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	for username, subject := range map[string]uuid.UUID{"john": testUserMetadataSubjectJohn, "fred": testUserMetadataSubjectFred} {
		newTestUserMetadataOAuth2Sessions(t, ctx, provider, username, subject)

		for _, mode := range []string{"online", "offline"} {
			require.NoError(t, provider.SaveOAuth2Session(ctx, OAuth2SessionTypeRefreshToken, model.OAuth2Session{
				ChallengeID:      model.MustNullUUID(model.NewRandomNullUUID()),
				RequestID:        username + "-" + mode,
				ClientID:         "test-client",
				Signature:        username + "-" + mode,
				Subject:          sql.NullString{Valid: true, String: subject.String()},
				Active:           true,
				Session:          []byte("{}"),
				RefreshTokenMode: mode,
			}))
		}
	}

	require.NoError(t, provider.RevokeOAuth2SessionsByUsername(ctx, "john"))

	assert.Equal(t, 0, countTestUserMetadataRows(t, ctx, provider, tableOAuth2RefreshTokenSession, testUserMetadataSubjectJohn, "(active = TRUE OR revoked = FALSE)"))
	assert.Equal(t, 0, countTestUserMetadataRows(t, ctx, provider, tableOAuth2AccessTokenSession, testUserMetadataSubjectJohn, "(active = TRUE OR revoked = FALSE)"))
	assert.Equal(t, 1, countTestUserMetadataRows(t, ctx, provider, tableOAuth2AccessTokenSession, testUserMetadataSubjectFred, "active = TRUE AND revoked = FALSE"))
	assert.Equal(t, 3, countTestUserMetadataRows(t, ctx, provider, tableOAuth2RefreshTokenSession, testUserMetadataSubjectFred, "active = TRUE AND revoked = FALSE"))

	require.NoError(t, provider.db.Close())

	assert.Error(t, provider.RevokeOAuth2SessionsByUsername(ctx, "john"))
}

func TestSQLProviderLoadOAuth2SessionIDsByUsername(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	newTestUserMetadataOpaqueIdentifier(t, ctx, provider, "john", testUserMetadataSubjectJohn)
	newTestUserMetadataOpaqueIdentifier(t, ctx, provider, "fred", testUserMetadataSubjectFred)

	var expected []uuid.UUID

	for _, s := range []struct {
		issuer, publicID string
		subject          uuid.UUID
	}{
		{"issuer-a", "john-a", testUserMetadataSubjectJohn},
		{"issuer-a", "fred-a", testUserMetadataSubjectFred},
		{"issuer-b", "john-b", testUserMetadataSubjectJohn},
	} {
		record, err := provider.GetOrCreateOAuth2SessionID(ctx, s.issuer, "", s.publicID)
		require.NoError(t, err)

		for _, clientID := range []string{"client-a", "client-b"} {
			require.NoError(t, provider.SaveOAuth2SessionIDClient(ctx, s.issuer, "https://auth.example.com", s.publicID, record.SessionID.String(), clientID, s.subject.String()))
		}

		if s.subject == testUserMetadataSubjectJohn {
			expected = append(expected, record.SessionID)
		}
	}

	for _, s := range []struct {
		publicID string
		subject  uuid.UUID
		revoked  bool
	}{
		{"john-refresh", testUserMetadataSubjectJohn, false},
		{"john-revoked", testUserMetadataSubjectJohn, true},
		{"fred-refresh", testUserMetadataSubjectFred, false},
	} {
		record, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer-b", "", s.publicID)
		require.NoError(t, err)

		require.NoError(t, provider.SaveOAuth2Session(ctx, OAuth2SessionTypeRefreshToken, model.OAuth2Session{
			ChallengeID:      model.MustNullUUID(model.NewRandomNullUUID()),
			RequestID:        s.publicID,
			ClientID:         "client-c",
			SessionID:        sql.NullString{Valid: true, String: record.SessionID.String()},
			Signature:        s.publicID,
			Subject:          sql.NullString{Valid: true, String: s.subject.String()},
			Active:           true,
			Revoked:          s.revoked,
			Session:          []byte("{}"),
			RefreshTokenMode: "online",
		}))

		if s.publicID == "john-refresh" {
			expected = append(expected, record.SessionID)
		}
	}

	records, err := provider.LoadOAuth2SessionIDsByUsername(ctx, "john")
	require.NoError(t, err)
	require.Len(t, records, 3)

	assert.Equal(t, expected, []uuid.UUID{records[0].SessionID, records[1].SessionID, records[2].SessionID})
	assert.Equal(t, "issuer-a", records[0].Issuer)
	assert.Equal(t, "john-a", records[0].PublicID)
	assert.Equal(t, "issuer-b", records[1].Issuer)

	records, err = provider.LoadOAuth2SessionIDsByUsername(ctx, "nobody")
	require.NoError(t, err)
	assert.Empty(t, records)

	require.NoError(t, provider.db.Close())

	_, err = provider.LoadOAuth2SessionIDsByUsername(ctx, "john")
	assert.Error(t, err)
}

func TestSQLProviderLoadOAuth2Usernames(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	usernames, err := provider.LoadOAuth2Usernames(ctx)
	require.NoError(t, err)
	assert.Empty(t, usernames)

	subjects := map[string]uuid.UUID{}

	for _, username := range []string{"session", "refresh", "both", "revoked", "nothing"} {
		subjects[username] = uuid.Must(uuid.NewRandom())

		newTestUserMetadataOpaqueIdentifier(t, ctx, provider, username, subjects[username])
	}

	for _, username := range []string{"session", "both"} {
		record, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "", username)
		require.NoError(t, err)

		for _, clientID := range []string{"client-a", "client-b"} {
			require.NoError(t, provider.SaveOAuth2SessionIDClient(ctx, "issuer", "https://auth.example.com", username, record.SessionID.String(), clientID, subjects[username].String()))
		}
	}

	// The refresh tokens don't have a session, as is the case for one granted offline access whose session ended.
	for username, revoked := range map[string]bool{"refresh": false, "both": false, "revoked": true} {
		require.NoError(t, provider.SaveOAuth2Session(ctx, OAuth2SessionTypeRefreshToken, model.OAuth2Session{
			ChallengeID:      model.MustNullUUID(model.NewRandomNullUUID()),
			RequestID:        username,
			ClientID:         "client-c",
			Signature:        username,
			Subject:          sql.NullString{Valid: true, String: subjects[username].String()},
			Active:           true,
			Revoked:          revoked,
			Session:          []byte("{}"),
			RefreshTokenMode: "offline",
		}))
	}

	usernames, err = provider.LoadOAuth2Usernames(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"both", "refresh", "session"}, usernames)

	require.NoError(t, provider.RevokeOAuth2SessionsByUsername(ctx, "refresh"))

	usernames, err = provider.LoadOAuth2Usernames(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"both", "session"}, usernames)

	require.NoError(t, provider.db.Close())

	_, err = provider.LoadOAuth2Usernames(ctx)
	assert.Error(t, err)
}

func TestSQLProviderDeleteIdentityVerificationsByUsername(t *testing.T) {
	testCases := []struct {
		Name   string
		Setup  func(t *testing.T, ctx context.Context, provider *SQLiteProvider)
		Err    string
		Assert func(t *testing.T, ctx context.Context, provider *SQLiteProvider)
	}{
		{
			Name: "ShouldDeletePendingVerificationsOfTheUser",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataIdentityVerifications(t, ctx, provider)
			},
			Err: "",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assertTestUserMetadataIdentityVerificationExists(t, ctx, provider, testUserMetadataJTIPending, false)
				assertTestUserMetadataIdentityVerificationExists(t, ctx, provider, testUserMetadataJTIAdminPending, false)
				assertTestUserMetadataIdentityVerificationExists(t, ctx, provider, testUserMetadataJTIRevoked, false)
				assertTestUserMetadataIdentityVerificationExists(t, ctx, provider, testUserMetadataJTIConsumed, true)
				assertTestUserMetadataIdentityVerificationExists(t, ctx, provider, testUserMetadataJTIOther, true)
			},
		},
		{
			Name:   "ShouldDoNothingWhenUserHasNoVerifications",
			Setup:  nil,
			Err:    "",
			Assert: nil,
		},
		{
			Name: "ShouldReturnErrorWhenStatementFails",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataIdentityVerifications(t, ctx, provider)

				_, err := provider.db.ExecContext(ctx, fmt.Sprintf("CREATE TRIGGER test_fail_delete_verification BEFORE DELETE ON %s BEGIN SELECT RAISE(ABORT, 'boom'); END;", tableIdentityVerification))

				require.NoError(t, err)
			},
			Err: "error deleting pending identity verifications for user 'john': boom",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assertTestUserMetadataIdentityVerificationExists(t, ctx, provider, testUserMetadataJTIPending, true)
				assertTestUserMetadataIdentityVerificationExists(t, ctx, provider, testUserMetadataJTIAdminPending, true)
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

			err := provider.DeleteIdentityVerificationsByUsername(ctx, "john")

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
		Err    string
		Assert func(t *testing.T, ctx context.Context, provider *SQLiteProvider)
	}{
		{
			Name: "ShouldCreateOnFirstSignIn",
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataFirst)
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "john"))

				info, err := provider.LoadUserMetadataByUsername(ctx, "john")
				require.NoError(t, err)
				require.NotNil(t, info.LastLoggedIn)
				assert.True(t, testUserMetadataFirst.Equal(*info.LastLoggedIn))
				assert.Nil(t, info.LastPasswordChange)
				assert.Nil(t, info.UserCreatedAt)
			},
		},
		{
			Name: "ShouldUpdateOnSecondSignIn",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.CreateNewUserMetadata(ctx, "john"))
				require.NoError(t, provider.UpdatePasswordChangedDateByUsername(ctx, "john", testUserMetadataFirst))
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataFirst))
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "fred", testUserMetadataFirst))
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataSecond)
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "john"))

				info, err := provider.LoadUserMetadataByUsername(ctx, "john")
				require.NoError(t, err)
				require.NotNil(t, info.LastLoggedIn)
				assert.True(t, testUserMetadataSecond.Equal(*info.LastLoggedIn))
				require.NotNil(t, info.LastPasswordChange)
				assert.True(t, testUserMetadataFirst.Equal(*info.LastPasswordChange))
				assert.NotNil(t, info.UserCreatedAt)

				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "fred"))

				info, err = provider.LoadUserMetadataByUsername(ctx, "fred")
				require.NoError(t, err)
				require.NotNil(t, info.LastLoggedIn)
				assert.True(t, testUserMetadataFirst.Equal(*info.LastLoggedIn))
			},
		},
		{
			Name: "ShouldUpsertSignInDateConcurrently",
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return invokeTestUserMetadataConcurrently(func(at time.Time) error {
					return provider.UpdateUserSignInDateByUsername(ctx, "john", at)
				})
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "john"))

				info, err := provider.LoadUserMetadataByUsername(ctx, "john")
				require.NoError(t, err)
				require.NotNil(t, info.LastLoggedIn)
				assert.False(t, info.LastLoggedIn.Before(testUserMetadataFirst))
				assert.Nil(t, info.LastPasswordChange)
			},
		},
		{
			Name: "ShouldReturnErrorOnSignInDateFailure",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataFailingInsert(t, ctx, provider)
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataFirst)
			},
			Err: "error updating latest sign in time for user 'john': boom",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 0, countTestUserMetadataUserRows(t, ctx, provider, "john"))
			},
		},
		{
			Name: "ShouldCreateOnFirstPasswordChange",
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.UpdatePasswordChangedDateByUsername(ctx, "john", testUserMetadataFirst)
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "john"))

				info, err := provider.LoadUserMetadataByUsername(ctx, "john")
				require.NoError(t, err)
				require.NotNil(t, info.LastPasswordChange)
				assert.True(t, testUserMetadataFirst.Equal(*info.LastPasswordChange))
				assert.Nil(t, info.LastLoggedIn)
				assert.Nil(t, info.UserCreatedAt)
			},
		},
		{
			Name: "ShouldUpdateOnSecondPasswordChange",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.CreateNewUserMetadata(ctx, "john"))
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataFirst))
				require.NoError(t, provider.UpdatePasswordChangedDateByUsername(ctx, "john", testUserMetadataFirst))
				require.NoError(t, provider.UpdatePasswordChangedDateByUsername(ctx, "fred", testUserMetadataFirst))
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.UpdatePasswordChangedDateByUsername(ctx, "john", testUserMetadataSecond)
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "john"))

				info, err := provider.LoadUserMetadataByUsername(ctx, "john")
				require.NoError(t, err)
				require.NotNil(t, info.LastPasswordChange)
				assert.True(t, testUserMetadataSecond.Equal(*info.LastPasswordChange))
				require.NotNil(t, info.LastLoggedIn)
				assert.True(t, testUserMetadataFirst.Equal(*info.LastLoggedIn))
				assert.NotNil(t, info.UserCreatedAt)

				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "fred"))

				info, err = provider.LoadUserMetadataByUsername(ctx, "fred")
				require.NoError(t, err)
				require.NotNil(t, info.LastPasswordChange)
				assert.True(t, testUserMetadataFirst.Equal(*info.LastPasswordChange))
			},
		},
		{
			Name: "ShouldUpsertPasswordChangedDateConcurrently",
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return invokeTestUserMetadataConcurrently(func(at time.Time) error {
					return provider.UpdatePasswordChangedDateByUsername(ctx, "john", at)
				})
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "john"))

				info, err := provider.LoadUserMetadataByUsername(ctx, "john")
				require.NoError(t, err)
				require.NotNil(t, info.LastPasswordChange)
				assert.False(t, info.LastPasswordChange.Before(testUserMetadataFirst))
				assert.Nil(t, info.LastLoggedIn)
			},
		},
		{
			Name: "ShouldReturnErrorOnPasswordChangedDateFailure",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataFailingInsert(t, ctx, provider)
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.UpdatePasswordChangedDateByUsername(ctx, "john", testUserMetadataFirst)
			},
			Err: "error updating latest password change time for user 'john': boom",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 0, countTestUserMetadataUserRows(t, ctx, provider, "john"))
			},
		},
		{
			Name: "ShouldReturnInfoForUserWithoutMetadataRow",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.SavePreferred2FAMethod(ctx, "john", "totp"))
				newTestUserMetadataTOTP(t, ctx, provider, "john")
				newTestUserMetadataWebAuthn(t, ctx, provider, "john")
				newTestUserMetadataDuo(t, ctx, provider, "john")
			},
			Invoke: invokeTestUserMetadataLoadAll,
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assertTestUserMetadataLoadAll(t, ctx, provider, []model.UserInfo{
					{Username: "john", Method: "totp", HasTOTP: true, HasWebAuthn: true, HasDuo: true},
				})
			},
		},
		{
			Name: "ShouldReturnInfoForUserWithOnlySecondFactors",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataTOTP(t, ctx, provider, "alice")
				newTestUserMetadataWebAuthn(t, ctx, provider, "bob")
				newTestUserMetadataDuo(t, ctx, provider, "fred")
			},
			Invoke: invokeTestUserMetadataLoadAll,
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assertTestUserMetadataLoadAll(t, ctx, provider, []model.UserInfo{
					{Username: "alice", HasTOTP: true},
					{Username: "bob", HasWebAuthn: true},
					{Username: "fred", HasDuo: true},
				})
			},
		},
		{
			Name: "ShouldReturnInfoForUserWithOnlyMetadataRow",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataSecond))
				require.NoError(t, provider.UpdatePasswordChangedDateByUsername(ctx, "john", testUserMetadataFirst))
			},
			Invoke: invokeTestUserMetadataLoadAll,
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assertTestUserMetadataLoadAll(t, ctx, provider, []model.UserInfo{
					{Username: "john", LastLoggedIn: &testUserMetadataSecond, LastPasswordChange: &testUserMetadataFirst},
				})
			},
		},
		{
			Name: "ShouldReturnInfoForUserWithBoth",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataSecond))
				require.NoError(t, provider.SavePreferred2FAMethod(ctx, "john", "webauthn"))
				newTestUserMetadataWebAuthn(t, ctx, provider, "john")
				require.NoError(t, provider.UpdatePasswordChangedDateByUsername(ctx, "fred", testUserMetadataFirst))
				require.NoError(t, provider.SavePreferred2FAMethod(ctx, "alice", "mobile_push"))
				newTestUserMetadataDuo(t, ctx, provider, "alice")
			},
			Invoke: invokeTestUserMetadataLoadAll,
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assertTestUserMetadataLoadAll(t, ctx, provider, []model.UserInfo{
					{Username: "alice", Method: "mobile_push", HasDuo: true},
					{Username: "fred", LastPasswordChange: &testUserMetadataFirst},
					{Username: "john", Method: "webauthn", LastLoggedIn: &testUserMetadataSecond, HasWebAuthn: true},
				})
			},
		},
		{
			Name: "ShouldLoadInfoAndMetadataByUsername",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataSecond))
				require.NoError(t, provider.SavePreferred2FAMethod(ctx, "john", "webauthn"))
				newTestUserMetadataWebAuthn(t, ctx, provider, "john")
				newTestUserMetadataDuo(t, ctx, provider, "fred")
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				_, err := provider.LoadUserInfoAndMetadataByUsername(ctx, "john")

				return err
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				info, err := provider.LoadUserInfoAndMetadataByUsername(ctx, "john")

				require.NoError(t, err)
				assert.Equal(t, model.UserInfo{Username: "john", Method: "webauthn", LastLoggedIn: &testUserMetadataSecond, HasWebAuthn: true}, info)

				info, err = provider.LoadUserInfoAndMetadataByUsername(ctx, "fred")

				require.NoError(t, err)
				assert.Equal(t, model.UserInfo{Username: "fred", HasDuo: true}, info)
			},
		},
		{
			Name: "ShouldReturnNoRowsForUnknownUsername",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataSecond))
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				_, err := provider.LoadUserInfoAndMetadataByUsername(ctx, "ghost")

				return err
			},
			Err: "sql: no rows in result set",
		},
		{
			Name: "ShouldReturnErrorOnLoadInfoAndMetadataByUsernameFailure",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				_, err := provider.db.ExecContext(ctx, "DROP TABLE "+tableUserPreferences)

				require.NoError(t, err)
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				_, err := provider.LoadUserInfoAndMetadataByUsername(ctx, "john")

				return err
			},
			Err: "error selecting user info and metadata for user 'john': no such table: user_preferences",
		},
		{
			Name:   "ShouldReturnNoInfoWithoutUsers",
			Invoke: invokeTestUserMetadataLoadAll,
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assertTestUserMetadataLoadAll(t, ctx, provider, nil)
			},
		},
		{
			Name: "ShouldReturnErrorOnCreateUserMetadataFailure",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				_, err := provider.db.ExecContext(ctx, "DROP TABLE "+tableUserMetadata)

				require.NoError(t, err)
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.CreateNewUserMetadata(ctx, "john")
			},
			Err: "error creating new user Metadata for user 'john': no such table: user_metadata",
		},
		{
			Name: "ShouldReturnNoRowsOnLoadUserMetadataMissing",
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				_, err := provider.LoadUserMetadataByUsername(ctx, "ghost")

				return err
			},
			Err: "sql: no rows in result set",
		},
		{
			Name: "ShouldReturnErrorOnLoadUserMetadataFailure",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				_, err := provider.db.ExecContext(ctx, "DROP TABLE "+tableUserMetadata)

				require.NoError(t, err)
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				_, err := provider.LoadUserMetadataByUsername(ctx, "john")

				return err
			},
			Err: "error retrieving user Metadata for user 'john': no such table: user_metadata",
		},
		{
			Name: "ShouldReturnErrorOnLoadAllInfoAndMetadataQueryFailure",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				_, err := provider.db.ExecContext(ctx, "DROP TABLE "+tableUserPreferences)

				require.NoError(t, err)
			},
			Invoke: invokeTestUserMetadataLoadAll,
			Err:    "error selecting user info and Metadata for all users: no such table: user_preferences",
		},
		{
			Name: "ShouldReturnErrorOnLoadAllInfoAndMetadataScanFailure",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				_, err := provider.db.ExecContext(ctx, fmt.Sprintf("INSERT INTO %s (username, last_logged_in) VALUES ('john', x'00')", tableUserMetadata))

				require.NoError(t, err)
			},
			Invoke: invokeTestUserMetadataLoadAll,
			Err:    "error scanning all user info and metadata: sql: Scan error on column index 2, name \"last_logged_in\": unsupported Scan, storing driver.Value type []uint8 into type *time.Time",
		},
		{
			Name: "ShouldReturnErrorOnLoadAllInfoAndMetadataIterationFailure",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.CreateNewUserMetadata(ctx, "john"))
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				failing := &testUserMetadataFailingRowsConnection{SQLXConnection: provider.db}

				defer failing.Close()

				_, err := provider.LoadAllUserInfoAndMetadata(context.WithValue(ctx, ctxKeyConnection, SQLXConnection(failing)))

				return err
			},
			Err: "error iterating user info and metadata: iteration failed",
		},
		{
			Name: "ShouldDeleteUser",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataFirst))
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "fred", testUserMetadataFirst))
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.DeleteUserByUsername(ctx, "john")
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 0, countTestUserMetadataUserRows(t, ctx, provider, "john"))
				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "fred"))
			},
		},
		{
			Name: "ShouldDeleteUserWhenMissing",
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.DeleteUserByUsername(ctx, "ghost")
			},
		},
		{
			Name: "ShouldReplaceExistingRecordOnCreateTwice",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.CreateNewUserMetadata(ctx, "john"))
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.CreateNewUserMetadata(ctx, "john")
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "john"))

				info, err := provider.LoadUserMetadataByUsername(ctx, "john")
				require.NoError(t, err)
				assert.NotNil(t, info.UserCreatedAt)
				assert.Nil(t, info.LastLoggedIn)
				assert.Nil(t, info.LastPasswordChange)
			},
		},
		{
			Name: "ShouldResetExistingRecordOnCreate",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataFirst))
				require.NoError(t, provider.UpdatePasswordChangedDateByUsername(ctx, "john", testUserMetadataFirst))
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "fred", testUserMetadataFirst))
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.CreateNewUserMetadata(ctx, "john")
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "john"))

				info, err := provider.LoadUserMetadataByUsername(ctx, "john")
				require.NoError(t, err)
				assert.NotNil(t, info.UserCreatedAt)
				assert.Nil(t, info.LastLoggedIn)
				assert.Nil(t, info.LastPasswordChange)

				info, err = provider.LoadUserMetadataByUsername(ctx, "fred")
				require.NoError(t, err)
				require.NotNil(t, info.LastLoggedIn)
				assert.True(t, testUserMetadataFirst.Equal(*info.LastLoggedIn))
				assert.Nil(t, info.UserCreatedAt)
			},
		},
		{
			Name: "ShouldSetCreatedAtWhenSignInRecordExists",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataFirst))
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.CreateNewUserMetadata(ctx, "john")
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "john"))

				info, err := provider.LoadUserMetadataByUsername(ctx, "john")
				require.NoError(t, err)
				assert.NotNil(t, info.UserCreatedAt)
				assert.Nil(t, info.LastLoggedIn)
				assert.Nil(t, info.LastPasswordChange)
			},
		},
		{
			Name: "ShouldTreatUsernamesDifferingByCaseAsDistinctRows",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.CreateNewUserMetadata(ctx, "john"))
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.CreateNewUserMetadata(ctx, "John")
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "john"))
				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "John"))
			},
		},
		{
			Name: "ShouldReturnErrorOnClosedDatabaseCreateNewUserMetadata",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.db.Close())
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.CreateNewUserMetadata(ctx, "john")
			},
			Err: "error creating new user Metadata for user 'john': sql: database is closed",
		},
		{
			Name: "ShouldReturnErrorOnClosedDatabaseLoadUserMetadataByUsername",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.db.Close())
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				_, err := provider.LoadUserMetadataByUsername(ctx, "john")

				return err
			},
			Err: "error retrieving user Metadata for user 'john': sql: database is closed",
		},
		{
			Name: "ShouldReturnErrorOnClosedDatabaseUpdateUserSignInDateByUsername",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.db.Close())
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataFirst)
			},
			Err: "error updating latest sign in time for user 'john': sql: database is closed",
		},
		{
			Name: "ShouldReturnErrorOnClosedDatabaseUpdatePasswordChangedDateByUsername",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.db.Close())
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.UpdatePasswordChangedDateByUsername(ctx, "john", testUserMetadataFirst)
			},
			Err: "error updating latest password change time for user 'john': sql: database is closed",
		},
		{
			Name: "ShouldReturnErrorOnClosedDatabaseLoadUserInfoAndMetadataByUsername",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.db.Close())
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				_, err := provider.LoadUserInfoAndMetadataByUsername(ctx, "john")

				return err
			},
			Err: "error selecting user info and metadata for user 'john': sql: database is closed",
		},
		{
			Name: "ShouldReturnErrorOnClosedDatabaseLoadAllUserInfoAndMetadata",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.db.Close())
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				_, err := provider.LoadAllUserInfoAndMetadata(ctx)

				return err
			},
			Err: "error selecting user info and Metadata for all users: sql: database is closed",
		},
		{
			Name: "ShouldReturnErrorOnClosedDatabaseDeleteUserByUsername",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.db.Close())
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.DeleteUserByUsername(ctx, "john")
			},
			Err: "error deleting user Metadata for user 'john': sql: database is closed",
		},
		{
			Name: "ShouldReturnErrorOnClosedDatabaseDeleteUserPreferencesByUsername",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.db.Close())
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.DeleteUserPreferencesByUsername(ctx, "john")
			},
			Err: "error deleting preferences for user 'john': sql: database is closed",
		},
		{
			Name: "ShouldReturnErrorOnClosedDatabaseDeleteWebAuthnUsersByUsername",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.db.Close())
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.DeleteWebAuthnUsersByUsername(ctx, "john")
			},
			Err: "error deleting WebAuthn user handles for user 'john': sql: database is closed",
		},
		{
			Name: "ShouldReturnErrorOnDeleteUserFailure",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataFirst))
				newTestUserMetadataFailingDelete(t, ctx, provider)
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.DeleteUserByUsername(ctx, "john")
			},
			Err: "error deleting user Metadata for user 'john': boom",
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 1, countTestUserMetadataUserRows(t, ctx, provider, "john"))
			},
		},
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

			err := tc.Invoke(ctx, provider)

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

func TestSQLProviderUserDetailsDigest(t *testing.T) {
	testCases := []struct {
		Name     string
		Setup    func(t *testing.T, ctx context.Context, provider *SQLiteProvider)
		Invoke   func(ctx context.Context, provider *SQLiteProvider) (*model.UserDetailsDigest, error)
		Expected *model.UserDetailsDigest
		Err      string
	}{
		{
			Name: "ShouldReturnNilWithoutRecord",
			Invoke: func(ctx context.Context, provider *SQLiteProvider) (*model.UserDetailsDigest, error) {
				return provider.LoadUserDetailsDigest(ctx, "john")
			},
		},
		{
			Name: "ShouldReturnNilWithoutDigest",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataFirst))
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) (*model.UserDetailsDigest, error) {
				return provider.LoadUserDetailsDigest(ctx, "john")
			},
		},
		{
			Name: "ShouldSaveAndLoad",
			Invoke: func(ctx context.Context, provider *SQLiteProvider) (*model.UserDetailsDigest, error) {
				if err := provider.SaveUserDetailsDigest(ctx, "john", model.UserDetailsDigest{Digest: "abc", UpdatedAt: testUserMetadataFirst}); err != nil {
					return nil, err
				}

				return provider.LoadUserDetailsDigest(ctx, "john")
			},
			Expected: &model.UserDetailsDigest{Digest: "abc", UpdatedAt: testUserMetadataFirst},
		},
		{
			Name: "ShouldReplaceAndKeepOtherMetadata",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.UpdateUserSignInDateByUsername(ctx, "john", testUserMetadataFirst))
				require.NoError(t, provider.SaveUserDetailsDigest(ctx, "john", model.UserDetailsDigest{Digest: "abc", UpdatedAt: testUserMetadataFirst}))
				require.NoError(t, provider.SaveUserDetailsDigest(ctx, "fred", model.UserDetailsDigest{Digest: "fred", UpdatedAt: testUserMetadataFirst}))
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) (*model.UserDetailsDigest, error) {
				if err := provider.SaveUserDetailsDigest(ctx, "john", model.UserDetailsDigest{Digest: "def", UpdatedAt: testUserMetadataSecond}); err != nil {
					return nil, err
				}

				info, err := provider.LoadUserMetadataByUsername(ctx, "john")
				if err != nil {
					return nil, err
				}

				if info.LastLoggedIn == nil || !testUserMetadataFirst.Equal(*info.LastLoggedIn) {
					return nil, errors.New("last logged in was not kept")
				}

				fred, err := provider.LoadUserDetailsDigest(ctx, "fred")
				if err != nil {
					return nil, err
				}

				if fred == nil || fred.Digest != "fred" {
					return nil, errors.New("another user was changed")
				}

				return provider.LoadUserDetailsDigest(ctx, "john")
			},
			Expected: &model.UserDetailsDigest{Digest: "def", UpdatedAt: testUserMetadataSecond},
		},
		{
			Name: "ShouldClearWhenNewUserMetadataCreated",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.SaveUserDetailsDigest(ctx, "john", model.UserDetailsDigest{Digest: "abc", UpdatedAt: testUserMetadataFirst}))
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) (*model.UserDetailsDigest, error) {
				if err := provider.CreateNewUserMetadata(ctx, "john"); err != nil {
					return nil, err
				}

				return provider.LoadUserDetailsDigest(ctx, "john")
			},
		},
		{
			Name: "ShouldReturnErrorOnSaveFailure",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataFailingInsert(t, ctx, provider)
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) (*model.UserDetailsDigest, error) {
				return nil, provider.SaveUserDetailsDigest(ctx, "john", model.UserDetailsDigest{Digest: "abc", UpdatedAt: testUserMetadataFirst})
			},
			Err: "error saving the user details digest for user 'john': boom",
		},
		{
			Name: "ShouldReturnErrorOnLoadFailure",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				_, err := provider.db.ExecContext(ctx, fmt.Sprintf("DROP TABLE %s;", tableUserMetadata))

				require.NoError(t, err)
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) (*model.UserDetailsDigest, error) {
				return provider.LoadUserDetailsDigest(ctx, "john")
			},
			Err: "error retrieving the user details digest for user 'john': no such table: user_metadata",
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

			actual, err := tc.Invoke(ctx, provider)

			if tc.Err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.Err)
			}

			if tc.Expected == nil {
				assert.Nil(t, actual)
			} else {
				require.NotNil(t, actual)
				assert.Equal(t, tc.Expected.Digest, actual.Digest)
				assert.True(t, tc.Expected.UpdatedAt.Equal(actual.UpdatedAt))
			}
		})
	}
}

var (
	testUserMetadataSubjectJohn = uuid.MustParse("6a8c1c2d-6f3e-4f4b-9b8e-1d2c3b4a5f60")
	testUserMetadataSubjectFred = uuid.MustParse("0f1e2d3c-4b5a-4968-8776-5a4b3c2d1e0f")

	testUserMetadataJTIPending      = uuid.MustParse("1b6a4f0e-2a5c-4d3e-8f71-0c9b8a7d6e51")
	testUserMetadataJTIAdminPending = uuid.MustParse("2c7b5a1f-3b6d-4e4f-9a82-1d0c9b8e7f62")
	testUserMetadataJTIRevoked      = uuid.MustParse("3d8c6b2a-4c7e-4f5a-8b93-2e1d0c9f8a73")
	testUserMetadataJTIConsumed     = uuid.MustParse("4e9d7c3b-5d8f-4a6b-9ca4-3f2e1d0a9b84")
	testUserMetadataJTIOther        = uuid.MustParse("5fae8d4c-6e9a-4b7c-8db5-4a3f2e1b0c95")

	testUserMetadataExpired = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	testUserMetadataFirst   = time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	testUserMetadataSecond  = time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)

	testUserMetadataOAuth2SessionTables = []string{
		tableOAuth2AccessTokenSession,
		tableOAuth2AuthorizeCodeSession,
		tableOAuth2DeviceCodeSession,
		tableOAuth2OpenIDConnectSession,
		tableOAuth2PKCERequestSession,
		tableOAuth2RefreshTokenSession,
	}
)

func newTestUserMetadataIdentityVerifications(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
	t.Helper()

	ip := model.NewIP(net.ParseIP("127.0.0.1"))
	now := time.Now()

	verifications := []struct {
		jti      uuid.UUID
		username string
		action   string
	}{
		{testUserMetadataJTIPending, "john", "ResetPassword"},
		{testUserMetadataJTIAdminPending, "john", "AdminResetPassword"},
		{testUserMetadataJTIRevoked, "john", "ResetPassword"},
		{testUserMetadataJTIConsumed, "john", "ResetPassword"},
		{testUserMetadataJTIOther, "fred", "ResetPassword"},
	}

	for _, v := range verifications {
		require.NoError(t, provider.SaveIdentityVerification(ctx, model.IdentityVerification{
			JTI:       v.jti,
			IssuedAt:  now,
			IssuedIP:  ip,
			ExpiresAt: now.Add(time.Hour),
			Action:    v.action,
			Username:  v.username,
		}))
	}

	require.NoError(t, provider.RevokeIdentityVerification(ctx, testUserMetadataJTIRevoked.String(), model.NewNullIP(ip.IP)))
	require.NoError(t, provider.ConsumeIdentityVerification(ctx, testUserMetadataJTIConsumed.String(), model.NewNullIP(ip.IP)))
}

func assertTestUserMetadataIdentityVerificationExists(t *testing.T, ctx context.Context, provider *SQLiteProvider, jti uuid.UUID, exists bool) {
	t.Helper()

	verification, err := provider.LoadIdentityVerification(ctx, jti.String())

	if exists {
		require.NoError(t, err)
		assert.Equal(t, jti, verification.JTI)
	} else {
		assert.ErrorIs(t, err, sql.ErrNoRows)
		assert.Nil(t, verification)
	}
}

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

func countTestUserMetadataUserRows(t *testing.T, ctx context.Context, provider *SQLiteProvider, username string) (count int) {
	t.Helper()

	require.NoError(t, provider.db.GetContext(ctx, &count, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE username = ?;", tableUserMetadata), username))

	return count
}

func invokeTestUserMetadataConcurrently(invoke func(at time.Time) error) error {
	const n = 16

	var (
		wg   sync.WaitGroup
		errs = make([]error, n)
	)

	start := make(chan struct{})

	for i := range n {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			errs[i] = invoke(testUserMetadataFirst.Add(time.Duration(i) * time.Second))
		}()
	}

	close(start)

	wg.Wait()

	return errors.Join(errs...)
}

func invokeTestUserMetadataLoadAll(ctx context.Context, provider *SQLiteProvider) error {
	_, err := provider.LoadAllUserInfoAndMetadata(ctx)

	return err
}

func assertTestUserMetadataLoadAll(t *testing.T, ctx context.Context, provider *SQLiteProvider, expected []model.UserInfo) {
	t.Helper()

	actual, err := provider.LoadAllUserInfoAndMetadata(ctx)

	require.NoError(t, err)
	assert.Equal(t, expected, actual)
}

func newTestUserMetadataTOTP(t *testing.T, ctx context.Context, provider *SQLiteProvider, username string) {
	t.Helper()

	require.NoError(t, provider.SaveTOTPConfiguration(ctx, model.TOTPConfiguration{
		CreatedAt: testUserMetadataFirst,
		Username:  username,
		Issuer:    "Authelia",
		Algorithm: "SHA1",
		Digits:    6,
		Period:    30,
		Secret:    []byte("JBSWY3DPEHPK3PXP"),
	}))
}

func newTestUserMetadataWebAuthn(t *testing.T, ctx context.Context, provider *SQLiteProvider, username string) {
	t.Helper()

	require.NoError(t, provider.SaveWebAuthnCredential(ctx, model.WebAuthnCredential{
		CreatedAt:   testUserMetadataFirst,
		RPID:        "example.com",
		Username:    username,
		Description: "key",
		KID:         model.NewBase64([]byte(username)),
		Attachment:  "cross-platform",
		PublicKey:   []byte("fake-public-key"),
	}))
}

func newTestUserMetadataDuo(t *testing.T, ctx context.Context, provider *SQLiteProvider, username string) {
	t.Helper()

	require.NoError(t, provider.SavePreferredDuoDevice(ctx, model.DuoDevice{Username: username, Device: "ABC123", Method: "push"}))
}

func newTestUserMetadataFailingDelete(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
	t.Helper()

	_, err := provider.db.ExecContext(ctx, fmt.Sprintf("CREATE TRIGGER test_fail_delete BEFORE DELETE ON %s BEGIN SELECT RAISE(ABORT, 'boom'); END;", tableUserMetadata))

	require.NoError(t, err)
}

func newTestUserMetadataFailingInsert(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
	t.Helper()

	_, err := provider.db.ExecContext(ctx, fmt.Sprintf("CREATE TRIGGER test_fail_insert BEFORE INSERT ON %s BEGIN SELECT RAISE(ABORT, 'boom'); END;", tableUserMetadata))

	require.NoError(t, err)
}

type testUserMetadataFailingRowsConnection struct {
	SQLXConnection

	dbs []*sql.DB
}

func (c *testUserMetadataFailingRowsConnection) QueryContext(ctx context.Context, query string, args ...any) (rows *sql.Rows, err error) {
	db := sql.OpenDB(testUserMetadataFailingRowsConnector{})

	c.dbs = append(c.dbs, db)

	return db.QueryContext(ctx, query, args...)
}

func (c *testUserMetadataFailingRowsConnection) Close() {
	for _, db := range c.dbs {
		_ = db.Close()
	}
}

type testUserMetadataFailingRowsConnector struct{}

func (testUserMetadataFailingRowsConnector) Connect(context.Context) (driver.Conn, error) {
	return testUserMetadataFailingRowsConn{}, nil
}

func (testUserMetadataFailingRowsConnector) Driver() driver.Driver {
	return nil
}

type testUserMetadataFailingRowsConn struct{}

func (testUserMetadataFailingRowsConn) Prepare(string) (driver.Stmt, error) {
	return testUserMetadataFailingRowsStmt{}, nil
}

func (testUserMetadataFailingRowsConn) Close() error {
	return nil
}

func (testUserMetadataFailingRowsConn) Begin() (driver.Tx, error) {
	return nil, errors.New("not supported")
}

type testUserMetadataFailingRowsStmt struct{}

func (testUserMetadataFailingRowsStmt) Close() error {
	return nil
}

func (testUserMetadataFailingRowsStmt) NumInput() int {
	return -1
}

func (testUserMetadataFailingRowsStmt) Exec([]driver.Value) (driver.Result, error) {
	return nil, errors.New("not supported")
}

func (testUserMetadataFailingRowsStmt) Query([]driver.Value) (driver.Rows, error) {
	return &testUserMetadataFailingRows{}, nil
}

type testUserMetadataFailingRows struct {
	read bool
}

func (r *testUserMetadataFailingRows) Columns() []string {
	return []string{"username", "second_factor_method", "last_logged_in", "last_password_change", "user_created_at", "has_totp", "has_webauthn", "has_duo"}
}

func (r *testUserMetadataFailingRows) Close() error {
	return nil
}

func (r *testUserMetadataFailingRows) Next(dest []driver.Value) error {
	if r.read {
		return errors.New("iteration failed")
	}

	r.read = true

	copy(dest, []driver.Value{"john", "", nil, nil, nil, false, false, false})

	return nil
}

type testUserMetadataSQLXDB struct {
	SQLXDB

	beginErr    error
	commitErr   error
	rollbackErr error
	queries     []string
}

func (db *testUserMetadataSQLXDB) BeginTxx(ctx context.Context, opts *sql.TxOptions) (tx SQLXTx, err error) {
	if db.beginErr != nil {
		return nil, db.beginErr
	}

	if tx, err = db.SQLXDB.BeginTxx(ctx, opts); err != nil {
		return nil, err
	}

	return &testUserMetadataSQLXTx{SQLXTx: tx, db: db, commitErr: db.commitErr, rollbackErr: db.rollbackErr}, nil
}

type testUserMetadataSQLXTx struct {
	SQLXTx

	db          *testUserMetadataSQLXDB
	commitErr   error
	rollbackErr error
}

func (tx *testUserMetadataSQLXTx) ExecContext(ctx context.Context, query string, args ...any) (result sql.Result, err error) {
	tx.db.queries = append(tx.db.queries, query)

	return tx.SQLXTx.ExecContext(ctx, query, args...)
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
