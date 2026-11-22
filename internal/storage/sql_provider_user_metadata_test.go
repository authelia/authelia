// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/model"
)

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
		{
			Name: "ShouldRevokeOAuth2Sessions",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataOAuth2Sessions(t, ctx, provider, "john", testUserMetadataSubjectJohn)
				newTestUserMetadataOAuth2Sessions(t, ctx, provider, "fred", testUserMetadataSubjectFred)
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.RevokeOAuth2SessionsByUsername(ctx, "john")
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				for _, table := range testUserMetadataOAuth2SessionTables {
					assert.Equal(t, 0, countTestUserMetadataRows(t, ctx, provider, table, testUserMetadataSubjectJohn, "active = TRUE OR revoked = FALSE"), table)
					assert.Equal(t, 1, countTestUserMetadataRows(t, ctx, provider, table, testUserMetadataSubjectJohn, "active = FALSE AND revoked = TRUE"), table)
					assert.Equal(t, 1, countTestUserMetadataRows(t, ctx, provider, table, testUserMetadataSubjectFred, "active = TRUE AND revoked = FALSE"), table)
				}

				opaqueID, err := provider.LoadUserOpaqueIdentifier(ctx, testUserMetadataSubjectJohn)
				require.NoError(t, err)
				require.NotNil(t, opaqueID)
				assert.Equal(t, "john", opaqueID.Username)
			},
		},
		{
			Name: "ShouldRevokeOAuth2SessionsWhenMissing",
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.RevokeOAuth2SessionsByUsername(ctx, "john")
			},
			Assert: nil,
		},
		{
			Name: "ShouldRevokeOAuth2ConsentPreConfigurations",
			Setup: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				newTestUserMetadataOpaqueIdentifier(t, ctx, provider, "john", testUserMetadataSubjectJohn)
				newTestUserMetadataOpaqueIdentifier(t, ctx, provider, "fred", testUserMetadataSubjectFred)
				newTestUserMetadataPreConfiguration(t, ctx, provider, testUserMetadataSubjectJohn)
				newTestUserMetadataPreConfiguration(t, ctx, provider, testUserMetadataSubjectFred)
			},
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.RevokeOAuth2ConsentPreConfigurationsByUsername(ctx, "john")
			},
			Assert: func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				assert.Equal(t, 1, countTestUserMetadataRows(t, ctx, provider, tableOAuth2ConsentPreConfiguration, testUserMetadataSubjectJohn, "revoked = TRUE"))
				assert.Equal(t, 1, countTestUserMetadataRows(t, ctx, provider, tableOAuth2ConsentPreConfiguration, testUserMetadataSubjectFred, "revoked = FALSE"))
			},
		},
		{
			Name: "ShouldRevokeOAuth2ConsentPreConfigurationsWhenMissing",
			Invoke: func(ctx context.Context, provider *SQLiteProvider) error {
				return provider.RevokeOAuth2ConsentPreConfigurationsByUsername(ctx, "john")
			},
			Assert: nil,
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
