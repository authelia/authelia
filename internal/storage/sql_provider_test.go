// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/model"
)

func TestNewProvider(t *testing.T) {
	testCases := []struct {
		name     string
		config   *schema.Configuration
		expectNl bool
	}{
		{
			"ShouldReturnSQLiteProvider",
			&schema.Configuration{
				Storage: schema.Storage{
					EncryptionKey: "authelia-test-key-not-a-secret-authelia-test-key-not-a-secret",
					Local:         &schema.StorageLocal{Path: filepath.Join(t.TempDir(), "db.sqlite3")},
				},
			},
			false,
		},
		{
			"ShouldReturnNilForNoStorage",
			&schema.Configuration{},
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider, err := NewProvider(tc.config, nil)

			assert.NoError(t, err)

			if tc.expectNl {
				assert.Nil(t, provider)
			} else {
				assert.NotNil(t, provider)
			}
		})
	}
}

func TestSQLProviderStartupAndClose(t *testing.T) {
	t.Run("ShouldStartupAndClose", func(t *testing.T) {
		provider := newTestSQLiteProvider(t)

		require.NoError(t, provider.StartupCheck())
		require.NoError(t, provider.Close())
	})
}

func TestSQLProviderPreferred2FAMethod(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	testCases := []struct {
		name           string
		username       string
		method         string
		expectedMethod string
	}{
		{"ShouldSaveAndLoadTOTP", "john", "totp", "totp"},
		{"ShouldSaveAndLoadWebauthn", "jane", "webauthn", "webauthn"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, provider.SavePreferred2FAMethod(ctx, tc.username, tc.method))

			method, err := provider.LoadPreferred2FAMethod(ctx, tc.username)

			assert.NoError(t, err)
			assert.Equal(t, tc.expectedMethod, method)
		})
	}

	t.Run("ShouldErrForUnknownUser", func(t *testing.T) {
		_, err := provider.LoadPreferred2FAMethod(ctx, "unknown")

		assert.Error(t, err)
	})
}

func TestSQLProviderUserOpaqueIdentifier(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldSaveAndLoadBySignature", func(t *testing.T) {
		id, err := uuid.NewRandom()
		require.NoError(t, err)

		opaqueID := model.UserOpaqueIdentifier{
			Service:    "openid",
			SectorID:   "example.com",
			Username:   "john",
			Identifier: id,
		}

		require.NoError(t, provider.SaveUserOpaqueIdentifier(ctx, opaqueID))

		loaded, err := provider.LoadUserOpaqueIdentifierBySignature(ctx, "openid", "example.com", "john")

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "john", loaded.Username)
		assert.Equal(t, id, loaded.Identifier)
	})

	t.Run("ShouldLoadByIdentifier", func(t *testing.T) {
		identifiers, err := provider.LoadUserOpaqueIdentifiers(ctx)
		require.NoError(t, err)
		require.NotEmpty(t, identifiers)

		loaded, err := provider.LoadUserOpaqueIdentifier(ctx, identifiers[0].Identifier)

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, identifiers[0].Username, loaded.Username)
	})

	t.Run("ShouldReturnNilForUnknownIdentifier", func(t *testing.T) {
		loaded, err := provider.LoadUserOpaqueIdentifierBySignature(ctx, "openid", "unknown.com", "nobody")

		assert.NoError(t, err)
		assert.Nil(t, loaded)
	})
}

func TestSQLProviderExternalIdentityLinks(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	var linkID int

	t.Run("ShouldSaveAndLoadLinkBySubject", func(t *testing.T) {
		require.NoError(t, provider.SaveExternalIdentityLink(ctx, model.ExternalIdentityLink{
			CreatedAt:      time.Now().Truncate(time.Second),
			Protocol:       "oauth2",
			Type:           "openid_connect",
			Provider:       "example",
			Issuer:         "https://op.example.com",
			Subject:        "abc123",
			Username:       "john",
			RemoteUsername: sql.NullString{Valid: true, String: "john@op"},
			Email:          sql.NullString{Valid: true, String: "john@op.example.com"},
		}))

		loaded, err := provider.LoadExternalIdentityLinkBySubject(ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123")

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "john", loaded.Username)
		assert.Equal(t, "example", loaded.Provider)
		assert.Equal(t, "https://op.example.com", loaded.Issuer)
		assert.Equal(t, "abc123", loaded.Subject)
		assert.Equal(t, "oauth2", loaded.Protocol)
		assert.Equal(t, "openid_connect", loaded.Type)
		assert.True(t, loaded.RemoteUsername.Valid)
		assert.Equal(t, "john@op", loaded.RemoteUsername.String)
		assert.True(t, loaded.Email.Valid)
		assert.Equal(t, "john@op.example.com", loaded.Email.String)
		assert.False(t, loaded.LastUsedAt.Valid)

		linkID = loaded.ID
	})

	t.Run("ShouldRejectDuplicateIssuerSubject", func(t *testing.T) {
		err := provider.SaveExternalIdentityLink(ctx, model.ExternalIdentityLink{
			CreatedAt: time.Now().Truncate(time.Second),
			Protocol:  "oauth2",
			Type:      "openid_connect",
			Provider:  "other",
			Issuer:    "https://op.example.com",
			Subject:   "abc123",
			Username:  "jane",
		})

		require.EqualError(t, err, "error inserting external identity link for user 'jane': UNIQUE constraint failed: user_external_identity_links.protocol, user_external_identity_links.type, user_external_identity_links.issuer, user_external_identity_links.subject")
	})

	t.Run("ShouldDistinguishIssuersSharingLongPrefix", func(t *testing.T) {
		prefix := "https://op.example.com/" + strings.Repeat("a", 191)

		require.NoError(t, provider.SaveExternalIdentityLink(ctx, model.ExternalIdentityLink{
			CreatedAt: time.Now().Truncate(time.Second),
			Protocol:  "oauth2",
			Type:      "openid_connect",
			Provider:  "prefix1",
			Issuer:    prefix + "/one",
			Subject:   "prefixed",
			Username:  "prefix",
		}))

		require.NoError(t, provider.SaveExternalIdentityLink(ctx, model.ExternalIdentityLink{
			CreatedAt: time.Now().Truncate(time.Second),
			Protocol:  "oauth2",
			Type:      "openid_connect",
			Provider:  "prefix2",
			Issuer:    prefix + "/two",
			Subject:   "prefixed",
			Username:  "prefix",
		}))

		for name, issuer := range map[string]string{"prefix1": prefix + "/one", "prefix2": prefix + "/two"} {
			loaded, err := provider.LoadExternalIdentityLinkBySubject(ctx, "oauth2", "openid_connect", issuer, "prefixed")

			require.NoError(t, err)
			assert.Equal(t, name, loaded.Provider)
			assert.Equal(t, issuer, loaded.Issuer)
		}
	})

	t.Run("ShouldRejectDuplicateUsernameProvider", func(t *testing.T) {
		err := provider.SaveExternalIdentityLink(ctx, model.ExternalIdentityLink{
			CreatedAt: time.Now().Truncate(time.Second),
			Protocol:  "oauth2",
			Type:      "openid_connect",
			Provider:  "example",
			Issuer:    "https://op2.example.com",
			Subject:   "def456",
			Username:  "john",
		})

		require.EqualError(t, err, "error inserting external identity link for user 'john': UNIQUE constraint failed: user_external_identity_links.username, user_external_identity_links.provider")
	})

	t.Run("ShouldTreatSubjectsAsCaseSensitive", func(t *testing.T) {
		require.NoError(t, provider.SaveExternalIdentityLink(ctx, model.ExternalIdentityLink{
			CreatedAt: time.Now().Truncate(time.Second),
			Protocol:  "oauth2",
			Type:      "openid_connect",
			Provider:  "cased",
			Issuer:    "https://op.example.com",
			Subject:   "ABC123",
			Username:  "mary",
		}))

		loaded, err := provider.LoadExternalIdentityLinkBySubject(ctx, "oauth2", "openid_connect", "https://op.example.com", "ABC123")

		require.NoError(t, err)
		assert.Equal(t, "mary", loaded.Username)

		loaded, err = provider.LoadExternalIdentityLinkBySubject(ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123")

		require.NoError(t, err)
		assert.Equal(t, "john", loaded.Username)

		_, err = provider.LoadExternalIdentityLinkBySubject(ctx, "oauth2", "openid_connect", "https://OP.example.com", "abc123")

		assert.ErrorIs(t, err, ErrNoExternalIdentityLink)
	})

	t.Run("ShouldLoadLinkByID", func(t *testing.T) {
		loaded, err := provider.LoadExternalIdentityLinkByID(ctx, linkID)

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "john", loaded.Username)
		assert.Equal(t, linkID, loaded.ID)
	})

	t.Run("ShouldSaveAndLoadLinksByUsername", func(t *testing.T) {
		require.NoError(t, provider.SaveExternalIdentityLink(ctx, model.ExternalIdentityLink{
			CreatedAt: time.Now().Truncate(time.Second),
			Protocol:  "oauth2",
			Type:      "openid_connect",
			Provider:  "other",
			Issuer:    "https://op3.example.com",
			Subject:   "ghi789",
			Username:  "john",
		}))

		links, err := provider.LoadExternalIdentityLinksByUsername(ctx, "john")

		require.NoError(t, err)
		require.Len(t, links, 2)
		assert.Equal(t, "example", links[0].Provider)
		assert.Equal(t, "other", links[1].Provider)
		assert.True(t, links[0].SignatureValid)
		assert.True(t, links[1].SignatureValid)
	})

	t.Run("ShouldReturnEmptyForUnknownUsername", func(t *testing.T) {
		links, err := provider.LoadExternalIdentityLinksByUsername(ctx, "nobody")

		require.NoError(t, err)
		assert.Empty(t, links)
	})

	t.Run("ShouldUpdateSignIn", func(t *testing.T) {
		now := time.Now().Truncate(time.Second)

		require.NoError(t, provider.UpdateExternalIdentityLinkSignIn(ctx, linkID, now))

		loaded, err := provider.LoadExternalIdentityLinkByID(ctx, linkID)

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.True(t, loaded.LastUsedAt.Valid)
		assert.WithinDuration(t, now, loaded.LastUsedAt.Time, time.Second)
	})

	t.Run("ShouldReturnErrNoExternalIdentityLinkWhenSubjectAbsent", func(t *testing.T) {
		loaded, err := provider.LoadExternalIdentityLinkBySubject(ctx, "oauth2", "openid_connect", "https://op.example.com", "missing")

		assert.Nil(t, loaded)
		require.EqualError(t, err, "no external identity link found")
	})

	t.Run("ShouldReturnErrNoExternalIdentityLinkWhenTypeDiffers", func(t *testing.T) {
		loaded, err := provider.LoadExternalIdentityLinkBySubject(ctx, "oauth2", "discord", "https://op.example.com", "abc123")

		assert.Nil(t, loaded)
		require.EqualError(t, err, "no external identity link found")
	})

	t.Run("ShouldAllowTheSameIssuerAndSubjectForADifferentType", func(t *testing.T) {
		require.NoError(t, provider.SaveExternalIdentityLink(ctx, model.ExternalIdentityLink{
			CreatedAt: time.Now().Truncate(time.Second),
			Protocol:  "oauth2",
			Type:      "github",
			Provider:  "github",
			Issuer:    "https://op.example.com",
			Subject:   "abc123",
			Username:  "jane",
		}))

		loaded, err := provider.LoadExternalIdentityLinkBySubject(ctx, "oauth2", "github", "https://op.example.com", "abc123")

		require.NoError(t, err)
		assert.Equal(t, "jane", loaded.Username)
		assert.Equal(t, "github", loaded.Type)
	})

	t.Run("ShouldReturnErrNoExternalIdentityLinkWhenProtocolDiffers", func(t *testing.T) {
		loaded, err := provider.LoadExternalIdentityLinkBySubject(ctx, "saml2", "openid_connect", "https://op.example.com", "abc123")

		assert.Nil(t, loaded)
		require.EqualError(t, err, "no external identity link found")
	})

	t.Run("ShouldAllowTheSameIssuerAndSubjectForADifferentProtocol", func(t *testing.T) {
		require.NoError(t, provider.SaveExternalIdentityLink(ctx, model.ExternalIdentityLink{
			CreatedAt: time.Now().Truncate(time.Second),
			Protocol:  "saml2",
			Type:      "openid_connect",
			Provider:  "saml",
			Issuer:    "https://op.example.com",
			Subject:   "abc123",
			Username:  "jane",
		}))

		loaded, err := provider.LoadExternalIdentityLinkBySubject(ctx, "saml2", "openid_connect", "https://op.example.com", "abc123")

		require.NoError(t, err)
		assert.Equal(t, "jane", loaded.Username)
		assert.Equal(t, "saml2", loaded.Protocol)
	})

	t.Run("ShouldReturnErrNoExternalIdentityLinkWhenIDAbsent", func(t *testing.T) {
		loaded, err := provider.LoadExternalIdentityLinkByID(ctx, 999999)

		assert.Nil(t, loaded)
		require.EqualError(t, err, "no external identity link found")
	})

	t.Run("ShouldNotDeleteLinkForWrongUsername", func(t *testing.T) {
		require.NoError(t, provider.DeleteExternalIdentityLink(ctx, "jane", linkID))

		loaded, err := provider.LoadExternalIdentityLinkByID(ctx, linkID)

		require.NoError(t, err)
		require.NotNil(t, loaded)
	})

	t.Run("ShouldDeleteLinkScopedToUser", func(t *testing.T) {
		require.NoError(t, provider.DeleteExternalIdentityLink(ctx, "john", linkID))

		loaded, err := provider.LoadExternalIdentityLinkByID(ctx, linkID)

		assert.Nil(t, loaded)
		require.EqualError(t, err, "no external identity link found")
	})
}

func TestSQLProviderExternalIdentityLinkSignature(t *testing.T) {
	testCases := []struct {
		name   string
		column string
		value  string
	}{
		{"ShouldRejectTamperedProtocol", "protocol", "saml2"},
		{"ShouldRejectTamperedType", "type", "discord"},
		{"ShouldRejectTamperedProvider", "provider", "other"},
		{"ShouldRejectTamperedIssuer", "issuer", "https://evil.example.com"},
		{"ShouldRejectTamperedSubject", "subject", "evil"},
		{"ShouldRejectTamperedUsername", "username", "admin"},
		{"ShouldRejectTamperedSignature", "signature", strings.Repeat("0", 128)},
		{"ShouldRejectEmptySignature", "signature", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProvider(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			require.NoError(t, provider.SaveExternalIdentityLink(ctx, model.ExternalIdentityLink{
				CreatedAt: time.Now().Truncate(time.Second),
				Protocol:  "oauth2",
				Type:      "openid_connect",
				Provider:  "example",
				Issuer:    "https://op.example.com",
				Subject:   "abc123",
				Username:  "john",
			}))

			loaded, err := provider.LoadExternalIdentityLinkBySubject(ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123")
			require.NoError(t, err)
			require.Len(t, loaded.Signature, 128)

			_, err = provider.db.ExecContext(ctx, fmt.Sprintf("UPDATE user_external_identity_links SET %s = ? WHERE id = ?;", tc.column), tc.value, loaded.ID)
			require.NoError(t, err)

			protocol, providerType, issuer, subject, username := "oauth2", "openid_connect", "https://op.example.com", "abc123", "john"

			switch tc.column {
			case "protocol":
				protocol = tc.value
			case "type":
				providerType = tc.value
			case "issuer":
				issuer = tc.value
			case "subject":
				subject = tc.value
			case "username":
				username = tc.value
			}

			link, err := provider.LoadExternalIdentityLinkBySubject(ctx, protocol, providerType, issuer, subject)
			assert.Nil(t, link)
			assert.ErrorIs(t, err, ErrExternalIdentityLinkSignatureInvalid)

			link, err = provider.LoadExternalIdentityLinkByID(ctx, loaded.ID)
			assert.Nil(t, link)
			assert.ErrorIs(t, err, ErrExternalIdentityLinkSignatureInvalid)

			links, err := provider.LoadExternalIdentityLinksByUsername(ctx, username)
			require.NoError(t, err)
			require.Len(t, links, 1)
			assert.Equal(t, loaded.ID, links[0].ID)
			assert.False(t, links[0].SignatureValid)
		})
	}

	t.Run("ShouldNotProduceTheSameSignatureForShiftedValues", func(t *testing.T) {
		key := []byte("key")

		a := externalIdentityLinkSignature(key, &model.ExternalIdentityLink{Provider: "example", Issuer: "https://op.example.com/a", Subject: "b", Username: "john"})
		b := externalIdentityLinkSignature(key, &model.ExternalIdentityLink{Provider: "example", Issuer: "https://op.example.com/", Subject: "ab", Username: "john"})

		assert.NotEqual(t, a, b)
	})

	t.Run("ShouldRotateKeySigningValidLinksAndDeletingInvalidLinks", func(t *testing.T) {
		provider := newTestSQLiteProvider(t)
		require.NoError(t, provider.StartupCheck())

		ctx := context.Background()

		for _, subject := range []string{"valid", "invalid"} {
			require.NoError(t, provider.SaveExternalIdentityLink(ctx, model.ExternalIdentityLink{
				CreatedAt: time.Now().Truncate(time.Second),
				Protocol:  "oauth2",
				Type:      "openid_connect",
				Provider:  subject,
				Issuer:    "https://op.example.com",
				Subject:   subject,
				Username:  "john",
			}))
		}

		_, err := provider.db.ExecContext(ctx, "UPDATE user_external_identity_links SET username = ? WHERE subject = ?;", "admin", "invalid")
		require.NoError(t, err)

		before, err := provider.LoadExternalIdentityLinkBySubject(ctx, "oauth2", "openid_connect", "https://op.example.com", "valid")
		require.NoError(t, err)

		previous := provider.keys.externalIdentityLinkHMAC

		require.NoError(t, provider.SchemaEncryptionRotateHMACKey(ctx, "external_identity_link"))

		assert.NotEqual(t, previous, provider.keys.externalIdentityLinkHMAC)

		after, err := provider.LoadExternalIdentityLinkBySubject(ctx, "oauth2", "openid_connect", "https://op.example.com", "valid")
		require.NoError(t, err)
		assert.Equal(t, before.ID, after.ID)
		assert.NotEqual(t, before.Signature, after.Signature)

		_, err = provider.LoadExternalIdentityLinkBySubject(ctx, "oauth2", "openid_connect", "https://op.example.com", "invalid")
		assert.ErrorIs(t, err, ErrNoExternalIdentityLink)

		key, err := provider.getHMACExternalIdentityLink(ctx)
		require.NoError(t, err)
		assert.Equal(t, provider.keys.externalIdentityLinkHMAC, key)
	})
}

func TestSQLProviderTOTPConfiguration(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldSaveAndLoad", func(t *testing.T) {
		config := model.TOTPConfiguration{
			CreatedAt: time.Now().Truncate(time.Second),
			Username:  "john",
			Issuer:    "Authelia",
			Algorithm: "SHA1",
			Digits:    6,
			Period:    30,
			Secret:    []byte("JBSWY3DPEHPK3PXP"),
		}

		require.NoError(t, provider.SaveTOTPConfiguration(ctx, config))

		loaded, err := provider.LoadTOTPConfiguration(ctx, "john")

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "john", loaded.Username)
		assert.Equal(t, "Authelia", loaded.Issuer)
		assert.Equal(t, uint32(6), loaded.Digits)
	})

	t.Run("ShouldReturnErrForUnknownUser", func(t *testing.T) {
		loaded, err := provider.LoadTOTPConfiguration(ctx, "nobody")

		assert.Error(t, err)
		assert.Nil(t, loaded)
	})

	t.Run("ShouldDeleteConfiguration", func(t *testing.T) {
		require.NoError(t, provider.DeleteTOTPConfiguration(ctx, "john"))

		loaded, err := provider.LoadTOTPConfiguration(ctx, "john")

		assert.Error(t, err)
		assert.Nil(t, loaded)
	})

	t.Run("ShouldLoadConfigurations", func(t *testing.T) {
		require.NoError(t, provider.SaveTOTPConfiguration(ctx, model.TOTPConfiguration{
			CreatedAt: time.Now().Truncate(time.Second),
			Username:  "alice",
			Issuer:    "Authelia",
			Algorithm: "SHA1",
			Digits:    6,
			Period:    30,
			Secret:    []byte("SECRET1"),
		}))

		configs, err := provider.LoadTOTPConfigurations(ctx, 10, 0)

		assert.NoError(t, err)
		assert.NotEmpty(t, configs)
	})

	t.Run("ShouldUpdateSignIn", func(t *testing.T) {
		loaded, err := provider.LoadTOTPConfiguration(ctx, "alice")
		require.NoError(t, err)

		now := sql.NullTime{Valid: true, Time: time.Now().Truncate(time.Second)}

		require.NoError(t, provider.UpdateTOTPConfigurationSignIn(ctx, loaded.ID, now))
	})

	t.Run("ShouldSaveAndCheckHistory", func(t *testing.T) {
		require.NoError(t, provider.SaveTOTPHistory(ctx, "alice", 12345))

		exists, err := provider.ExistsTOTPHistory(ctx, "alice", 12345)

		assert.NoError(t, err)
		assert.True(t, exists)

		exists, err = provider.ExistsTOTPHistory(ctx, "alice", 99999)

		assert.NoError(t, err)
		assert.False(t, exists)
	})
}

func TestSQLProviderTransactions(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	t.Run("ShouldBeginAndCommit", func(t *testing.T) {
		ctx, err := provider.BeginTX(context.Background())
		require.NoError(t, err)

		require.NoError(t, provider.SavePreferred2FAMethod(ctx, "tx-user", "totp"))
		require.NoError(t, provider.Commit(ctx))

		method, err := provider.LoadPreferred2FAMethod(context.Background(), "tx-user")

		assert.NoError(t, err)
		assert.Equal(t, "totp", method)
	})

	t.Run("ShouldBeginAndRollback", func(t *testing.T) {
		ctx, err := provider.BeginTX(context.Background())
		require.NoError(t, err)

		require.NoError(t, provider.Rollback(ctx))
	})

	t.Run("ShouldRollbackDiscardWrites", func(t *testing.T) {
		ctx, err := provider.BeginTX(context.Background())
		require.NoError(t, err)

		require.NoError(t, provider.SaveOAuth2BlacklistedJTI(ctx, model.OAuth2BlacklistedJTI{
			ClientID:  "client",
			Signature: "tx-rollback-jti",
			ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
		}))

		require.NoError(t, provider.Rollback(ctx))

		_, err = provider.LoadOAuth2BlacklistedJTI(context.Background(), "client", "tx-rollback-jti")

		assert.EqualError(t, err, "error selecting oauth2 blacklisted JTI with signature 'tx-rollback-jti' for client 'client': sql: no rows in result set")
	})

	t.Run("ShouldCommitPersistWrites", func(t *testing.T) {
		ctx, err := provider.BeginTX(context.Background())
		require.NoError(t, err)

		require.NoError(t, provider.SaveOAuth2BlacklistedJTI(ctx, model.OAuth2BlacklistedJTI{
			ClientID:  "client",
			Signature: "tx-commit-jti",
			ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
		}))

		require.NoError(t, provider.Commit(ctx))

		jti, err := provider.LoadOAuth2BlacklistedJTI(context.Background(), "client", "tx-commit-jti")

		require.NoError(t, err)
		assert.Equal(t, "tx-commit-jti", jti.Signature)
	})
}

func TestSQLProviderWebAuthn(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldSaveAndLoadUser", func(t *testing.T) {
		user := model.WebAuthnUser{
			RPID:     "example.com",
			Username: "john",
			UserID:   "user-john-123",
		}

		require.NoError(t, provider.SaveWebAuthnUser(ctx, user))

		loaded, err := provider.LoadWebAuthnUser(ctx, "example.com", "john")

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "john", loaded.Username)
	})

	t.Run("ShouldLoadUserByUserID", func(t *testing.T) {
		loaded, err := provider.LoadWebAuthnUserByUserID(ctx, "example.com", "user-john-123")

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "john", loaded.Username)
	})

	t.Run("ShouldSaveAndLoadCredential", func(t *testing.T) {
		cred := model.WebAuthnCredential{
			CreatedAt:       time.Now().Truncate(time.Second),
			RPID:            "example.com",
			Username:        "john",
			Description:     "my-key",
			KID:             model.NewBase64([]byte("kid-1")),
			AttestationType: "none",
			Attachment:      "cross-platform",
			PublicKey:       []byte("fake-public-key"),
		}

		require.NoError(t, provider.SaveWebAuthnCredential(ctx, cred))

		creds, err := provider.LoadWebAuthnCredentialsByUsername(ctx, "example.com", "john")

		require.NoError(t, err)
		require.NotEmpty(t, creds)
		assert.Equal(t, "my-key", creds[0].Description)
	})

	t.Run("ShouldLoadCredentials", func(t *testing.T) {
		creds, err := provider.LoadWebAuthnCredentials(ctx, 10, 0)

		require.NoError(t, err)
		assert.NotEmpty(t, creds)
	})

	t.Run("ShouldLoadCredentialByID", func(t *testing.T) {
		creds, err := provider.LoadWebAuthnCredentials(ctx, 1, 0)
		require.NoError(t, err)
		require.NotEmpty(t, creds)

		cred, err := provider.LoadWebAuthnCredentialByID(ctx, creds[0].ID)

		require.NoError(t, err)
		require.NotNil(t, cred)
		assert.Equal(t, creds[0].Description, cred.Description)
	})

	t.Run("ShouldUpdateCredentialDescription", func(t *testing.T) {
		creds, err := provider.LoadWebAuthnCredentialsByUsername(ctx, "example.com", "john")
		require.NoError(t, err)
		require.NotEmpty(t, creds)

		require.NoError(t, provider.UpdateWebAuthnCredentialDescription(ctx, "john", creds[0].ID, "updated-key"))

		updated, err := provider.LoadWebAuthnCredentialByID(ctx, creds[0].ID)

		require.NoError(t, err)
		assert.Equal(t, "updated-key", updated.Description)
	})

	t.Run("ShouldUpdateCredentialSignIn", func(t *testing.T) {
		creds, err := provider.LoadWebAuthnCredentialsByUsername(ctx, "example.com", "john")
		require.NoError(t, err)
		require.NotEmpty(t, creds)

		creds[0].SignCount = 5

		require.NoError(t, provider.UpdateWebAuthnCredentialSignIn(ctx, creds[0]))
	})

	t.Run("ShouldDeleteCredentialByKID", func(t *testing.T) {
		cred := model.WebAuthnCredential{
			CreatedAt:       time.Now().Truncate(time.Second),
			RPID:            "example.com",
			Username:        "john",
			Description:     "delete-me",
			KID:             model.NewBase64([]byte("kid-delete")),
			AttestationType: "none",
			Attachment:      "cross-platform",
			PublicKey:       []byte("fake-key"),
		}

		require.NoError(t, provider.SaveWebAuthnCredential(ctx, cred))
		require.NoError(t, provider.DeleteWebAuthnCredential(ctx, model.NewBase64([]byte("kid-delete")).String()))
	})

	t.Run("ShouldDeleteCredentialByUsername", func(t *testing.T) {
		require.NoError(t, provider.DeleteWebAuthnCredentialByUsername(ctx, "john", ""))
	})
}

func TestUpdateWebAuthnCredentialSignInRebindsCiphertext(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	credential := model.WebAuthnCredential{
		CreatedAt:       time.Now().Truncate(time.Second),
		RPID:            "",
		Username:        "john",
		Description:     "rebind",
		KID:             model.NewBase64([]byte("kid-rebind")),
		AttestationType: "packed",
		Attachment:      "cross-platform",
		PublicKey:       []byte("fake-public-key"),
	}

	require.NoError(t, provider.SaveWebAuthnCredential(ctx, credential))

	credentials, err := provider.LoadWebAuthnCredentialsByUsername(ctx, "", "john")

	require.NoError(t, err)
	require.Len(t, credentials, 1)

	stored := credentials[0]

	var before []byte

	require.NoError(t, provider.db.GetContext(ctx, &before, fmt.Sprintf("SELECT public_key FROM %s WHERE id = ?", tableWebAuthnCredentials), stored.ID))

	stored.RPID = "example.com"
	stored.SignCount = 42

	require.NoError(t, provider.UpdateWebAuthnCredentialSignIn(ctx, stored))

	var after []byte

	require.NoError(t, provider.db.GetContext(ctx, &after, fmt.Sprintf("SELECT public_key FROM %s WHERE id = ?", tableWebAuthnCredentials), stored.ID))

	assert.NotEqual(t, before, after)

	reloaded, err := provider.LoadWebAuthnCredentialByID(ctx, stored.ID)

	require.NoError(t, err)
	assert.Equal(t, "example.com", reloaded.RPID)
	assert.Equal(t, uint32(42), reloaded.SignCount)
	assert.Equal(t, []byte("fake-public-key"), reloaded.PublicKey)
}

func TestSQLProviderIdentityVerification(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldSaveAndFind", func(t *testing.T) {
		jti, err := uuid.NewRandom()
		require.NoError(t, err)

		verification := model.IdentityVerification{
			JTI:       jti,
			IssuedAt:  time.Now().Truncate(time.Second),
			IssuedIP:  model.NewIP(net.ParseIP("127.0.0.1")),
			ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
			Action:    "reset_password",
			Username:  "john",
		}

		require.NoError(t, provider.SaveIdentityVerification(ctx, verification))

		found, err := provider.FindIdentityVerification(ctx, jti.String())

		require.NoError(t, err)
		assert.True(t, found)
	})

	t.Run("ShouldNotFindNonExistent", func(t *testing.T) {
		id, _ := uuid.NewRandom()

		found, err := provider.FindIdentityVerification(ctx, id.String())

		require.NoError(t, err)
		assert.False(t, found)
	})

	t.Run("ShouldConsumeVerification", func(t *testing.T) {
		jti, err := uuid.NewRandom()
		require.NoError(t, err)

		verification := model.IdentityVerification{
			JTI:       jti,
			IssuedAt:  time.Now().Truncate(time.Second),
			IssuedIP:  model.NewIP(net.ParseIP("127.0.0.1")),
			ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
			Action:    "reset_password",
			Username:  "john",
		}

		require.NoError(t, provider.SaveIdentityVerification(ctx, verification))
		require.NoError(t, provider.ConsumeIdentityVerification(ctx, jti.String(), model.NullIP{}))
	})

	t.Run("ShouldNotConsumeVerificationTwice", func(t *testing.T) {
		jti, err := uuid.NewRandom()
		require.NoError(t, err)

		verification := model.IdentityVerification{
			JTI:       jti,
			IssuedAt:  time.Now().Truncate(time.Second),
			IssuedIP:  model.NewIP(net.ParseIP("127.0.0.1")),
			ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
			Action:    "reset_password",
			Username:  "john",
		}

		require.NoError(t, provider.SaveIdentityVerification(ctx, verification))
		require.NoError(t, provider.ConsumeIdentityVerification(ctx, jti.String(), model.NewNullIP(net.ParseIP("127.0.0.1"))))
		require.EqualError(t, provider.ConsumeIdentityVerification(ctx, jti.String(), model.NewNullIP(net.ParseIP("127.0.0.1"))), "no rows affected")
	})

	t.Run("ShouldNotConsumeVerificationTwiceWithNullIP", func(t *testing.T) {
		jti, err := uuid.NewRandom()
		require.NoError(t, err)

		verification := model.IdentityVerification{
			JTI:       jti,
			IssuedAt:  time.Now().Truncate(time.Second),
			IssuedIP:  model.NewIP(net.ParseIP("127.0.0.1")),
			ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
			Action:    "reset_password",
			Username:  "john",
		}

		require.NoError(t, provider.SaveIdentityVerification(ctx, verification))
		require.NoError(t, provider.ConsumeIdentityVerification(ctx, jti.String(), model.NullIP{}))
		require.EqualError(t, provider.ConsumeIdentityVerification(ctx, jti.String(), model.NullIP{}), "no rows affected")
	})

	t.Run("ShouldNotConsumeNonExistentVerification", func(t *testing.T) {
		jti, err := uuid.NewRandom()
		require.NoError(t, err)

		require.EqualError(t, provider.ConsumeIdentityVerification(ctx, jti.String(), model.NullIP{}), "no rows affected")
	})

	t.Run("ShouldRevokeVerification", func(t *testing.T) {
		jti, err := uuid.NewRandom()
		require.NoError(t, err)

		verification := model.IdentityVerification{
			JTI:       jti,
			IssuedAt:  time.Now().Truncate(time.Second),
			IssuedIP:  model.NewIP(net.ParseIP("127.0.0.1")),
			ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
			Action:    "reset_password",
			Username:  "john",
		}

		require.NoError(t, provider.SaveIdentityVerification(ctx, verification))
		require.NoError(t, provider.RevokeIdentityVerification(ctx, jti.String(), model.NullIP{}))
	})

	t.Run("ShouldNotRevokeVerificationTwice", func(t *testing.T) {
		jti, err := uuid.NewRandom()
		require.NoError(t, err)

		verification := model.IdentityVerification{
			JTI:       jti,
			IssuedAt:  time.Now().Truncate(time.Second),
			IssuedIP:  model.NewIP(net.ParseIP("127.0.0.1")),
			ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
			Action:    "reset_password",
			Username:  "john",
		}

		require.NoError(t, provider.SaveIdentityVerification(ctx, verification))
		require.NoError(t, provider.RevokeIdentityVerification(ctx, jti.String(), model.NewNullIP(net.ParseIP("127.0.0.1"))))
		require.EqualError(t, provider.RevokeIdentityVerification(ctx, jti.String(), model.NewNullIP(net.ParseIP("127.0.0.1"))), "no rows affected")
	})

	t.Run("ShouldNotRevokeVerificationTwiceWithNullIP", func(t *testing.T) {
		jti, err := uuid.NewRandom()
		require.NoError(t, err)

		verification := model.IdentityVerification{
			JTI:       jti,
			IssuedAt:  time.Now().Truncate(time.Second),
			IssuedIP:  model.NewIP(net.ParseIP("127.0.0.1")),
			ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
			Action:    "reset_password",
			Username:  "john",
		}

		require.NoError(t, provider.SaveIdentityVerification(ctx, verification))
		require.NoError(t, provider.RevokeIdentityVerification(ctx, jti.String(), model.NullIP{}))
		require.EqualError(t, provider.RevokeIdentityVerification(ctx, jti.String(), model.NullIP{}), "no rows affected")
	})

	t.Run("ShouldNotRevokeNonExistentVerification", func(t *testing.T) {
		jti, err := uuid.NewRandom()
		require.NoError(t, err)

		require.EqualError(t, provider.RevokeIdentityVerification(ctx, jti.String(), model.NullIP{}), "no rows affected")
	})

	t.Run("ShouldConsumeRevokedVerification", func(t *testing.T) {
		jti, err := uuid.NewRandom()
		require.NoError(t, err)

		verification := model.IdentityVerification{
			JTI:       jti,
			IssuedAt:  time.Now().Truncate(time.Second),
			IssuedIP:  model.NewIP(net.ParseIP("127.0.0.1")),
			ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
			Action:    "reset_password",
			Username:  "john",
		}

		require.NoError(t, provider.SaveIdentityVerification(ctx, verification))
		require.NoError(t, provider.RevokeIdentityVerification(ctx, jti.String(), model.NullIP{}))
		require.NoError(t, provider.ConsumeIdentityVerification(ctx, jti.String(), model.NullIP{}))
	})
}

func TestSQLProviderDuoDevice(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldSaveAndLoadDuoDevice", func(t *testing.T) {
		require.NoError(t, provider.SavePreferredDuoDevice(ctx, model.DuoDevice{
			Username: "john",
			Device:   "DXYZ123",
			Method:   "push",
		}))

		device, err := provider.LoadPreferredDuoDevice(ctx, "john")

		require.NoError(t, err)
		assert.Equal(t, "DXYZ123", device.Device)
		assert.Equal(t, "push", device.Method)
	})

	t.Run("ShouldErrForUnknownUser", func(t *testing.T) {
		_, err := provider.LoadPreferredDuoDevice(ctx, "nobody")

		assert.Error(t, err)
	})

	t.Run("ShouldDeleteDuoDevice", func(t *testing.T) {
		require.NoError(t, provider.DeletePreferredDuoDevice(ctx, "john"))

		_, err := provider.LoadPreferredDuoDevice(ctx, "john")

		assert.Error(t, err)
	})
}

func TestSQLProviderAuthenticationLog(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldAppendLog", func(t *testing.T) {
		attempt := model.AuthenticationAttempt{
			Time:       time.Now().Truncate(time.Second),
			Successful: false,
			Banned:     false,
			Username:   "john",
			Type:       "1fa",
			RemoteIP:   model.NewNullIP(net.ParseIP("127.0.0.1")),
		}

		require.NoError(t, provider.AppendAuthenticationLog(ctx, attempt))
	})

	t.Run("ShouldLoadRegulationRecords", func(t *testing.T) {
		records, err := provider.LoadRegulationRecordsByUser(ctx, "john", time.Now().Add(-time.Hour), 10)

		assert.NoError(t, err)
		assert.NotNil(t, records)
	})
}

func TestSQLProviderLoadUserInfo(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldReturnDefaultForUnknownUser", func(t *testing.T) {
		info, err := provider.LoadUserInfo(ctx, "unknown")

		assert.NoError(t, err)
		assert.Equal(t, "", info.Method)
	})

	t.Run("ShouldReturnInfoForUserWith2FA", func(t *testing.T) {
		require.NoError(t, provider.SavePreferred2FAMethod(ctx, "john", "totp"))
		require.NoError(t, provider.SaveTOTPConfiguration(ctx, model.TOTPConfiguration{
			CreatedAt: time.Now().Truncate(time.Second),
			Username:  "john",
			Issuer:    "Authelia",
			Algorithm: "SHA1",
			Digits:    6,
			Period:    30,
			Secret:    []byte("SECRET"),
		}))

		info, err := provider.LoadUserInfo(ctx, "john")

		assert.NoError(t, err)
		assert.Equal(t, "totp", info.Method)
		assert.True(t, info.HasTOTP)
	})

	t.Run("ShouldReturnInfoForUserWith2FAWithoutPreferences", func(t *testing.T) {
		require.NoError(t, provider.SaveTOTPConfiguration(ctx, model.TOTPConfiguration{
			CreatedAt: time.Now().Truncate(time.Second),
			Username:  "harry",
			Issuer:    "Authelia",
			Algorithm: "SHA1",
			Digits:    6,
			Period:    30,
			Secret:    []byte("SECRET"),
		}))

		info, err := provider.LoadUserInfo(ctx, "harry")

		assert.NoError(t, err)
		assert.Equal(t, "", info.Method)
		assert.True(t, info.HasTOTP)
		assert.False(t, info.HasWebAuthn)
		assert.False(t, info.HasDuo)
	})
}

func TestSQLProviderCachedData(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldSaveAndLoadCachedData", func(t *testing.T) {
		require.NoError(t, provider.SaveCachedData(ctx, model.CachedData{Name: "test-key", Value: []byte("test-data")}))

		data, err := provider.LoadCachedData(ctx, "test-key")

		require.NoError(t, err)
		require.NotNil(t, data)
		assert.Equal(t, []byte("test-data"), data.Value)
	})

	t.Run("ShouldReturnNilForUnknownKey", func(t *testing.T) {
		data, err := provider.LoadCachedData(ctx, "unknown-key")

		assert.NoError(t, err)
		assert.Nil(t, data)
	})

	t.Run("ShouldDeleteCachedData", func(t *testing.T) {
		require.NoError(t, provider.SaveCachedData(ctx, model.CachedData{Name: "delete-me", Value: []byte("data")}))
		require.NoError(t, provider.DeleteCachedData(ctx, "delete-me"))

		data, err := provider.LoadCachedData(ctx, "delete-me")

		assert.NoError(t, err)
		assert.Nil(t, data)
	})
}

func TestSQLProviderOAuth2ConsentSession(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	challengeID, err := uuid.NewRandom()
	require.NoError(t, err)

	t.Run("ShouldSaveAndLoadConsentSession", func(t *testing.T) {
		consent := &model.OAuth2ConsentSession{
			ChallengeID:     challengeID,
			ClientID:        "test-client",
			RequestedAt:     time.Now().Truncate(time.Second),
			ExpiresAt:       time.Now().Add(time.Hour).Truncate(time.Second),
			RequestedScopes: model.StringSlicePipeDelimited{"openid", "profile"},
		}

		require.NoError(t, provider.SaveOAuth2ConsentSession(ctx, consent))

		loaded, err := provider.LoadOAuth2ConsentSessionByChallengeID(ctx, challengeID)

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "test-client", loaded.ClientID)
	})

	t.Run("ShouldClaimUnboundConsentSessionOnce", func(t *testing.T) {
		loaded, err := provider.LoadOAuth2ConsentSessionByChallengeID(ctx, challengeID)
		require.NoError(t, err)
		require.Empty(t, loaded.Binding)

		loaded.Binding = "first"

		require.NoError(t, provider.SaveOAuth2ConsentSessionBinding(ctx, loaded))

		loaded.Binding = "second"

		assert.ErrorIs(t, provider.SaveOAuth2ConsentSessionBinding(ctx, loaded), ErrNoRowsAffected)

		reloaded, err := provider.LoadOAuth2ConsentSessionByChallengeID(ctx, challengeID)
		require.NoError(t, err)
		assert.Equal(t, "first", reloaded.Binding)
	})

	t.Run("ShouldClearConsentSubjectOnlyForOwner", func(t *testing.T) {
		subject, other := uuid.MustParse("e79b6494-8852-4439-860c-159f2cba83dc"), uuid.MustParse("5f1a7d6c-30c8-4d9b-9b0c-6f2f7a1f5e11")

		loaded, err := provider.LoadOAuth2ConsentSessionByChallengeID(ctx, challengeID)
		require.NoError(t, err)

		loaded.Subject = uuid.NullUUID{UUID: subject, Valid: true}

		_, err = provider.conn(ctx).ExecContext(ctx, "UPDATE oauth2_consent_session SET subject = ? WHERE id = ?;", loaded.Subject, loaded.ID)
		require.NoError(t, err)

		cleared, err := provider.ClearOAuth2ConsentSessionSubject(ctx, challengeID, other)
		require.NoError(t, err)
		assert.False(t, cleared)

		reloaded, err := provider.LoadOAuth2ConsentSessionByChallengeID(ctx, challengeID)
		require.NoError(t, err)
		assert.Equal(t, uuid.NullUUID{UUID: subject, Valid: true}, reloaded.Subject)

		cleared, err = provider.ClearOAuth2ConsentSessionSubject(ctx, challengeID, subject)
		require.NoError(t, err)
		assert.True(t, cleared)

		reloaded, err = provider.LoadOAuth2ConsentSessionByChallengeID(ctx, challengeID)
		require.NoError(t, err)
		assert.False(t, reloaded.Subject.Valid)
	})

	t.Run("ShouldSaveConsentResponse", func(t *testing.T) {
		loaded, err := provider.LoadOAuth2ConsentSessionByChallengeID(ctx, challengeID)
		require.NoError(t, err)

		loaded.GrantedScopes = model.StringSlicePipeDelimited{"openid", "profile"}
		loaded.GrantedAudience = model.StringSlicePipeDelimited{"aud-a"}
		loaded.GrantedResource = model.StringSlicePipeDelimited{"https://api.example.com"}

		require.NoError(t, provider.SaveOAuth2ConsentSessionResponse(ctx, loaded, true))

		reloaded, err := provider.LoadOAuth2ConsentSessionByChallengeID(ctx, challengeID)
		require.NoError(t, err)
		require.NotNil(t, reloaded)
		assert.Equal(t, model.StringSlicePipeDelimited{"openid", "profile"}, reloaded.GrantedScopes)
		assert.Equal(t, model.StringSlicePipeDelimited{"aud-a"}, reloaded.GrantedAudience)
		assert.Equal(t, model.StringSlicePipeDelimited{"https://api.example.com"}, reloaded.GrantedResource)
	})

	t.Run("ShouldNotClaimRespondedConsentSession", func(t *testing.T) {
		unbound, err := uuid.NewRandom()
		require.NoError(t, err)

		consent := &model.OAuth2ConsentSession{
			ChallengeID: unbound,
			ClientID:    "test-client",
			RequestedAt: time.Now().Truncate(time.Second),
			ExpiresAt:   time.Now().Add(time.Hour).Truncate(time.Second),
		}

		require.NoError(t, provider.SaveOAuth2ConsentSession(ctx, consent))

		loaded, err := provider.LoadOAuth2ConsentSessionByChallengeID(ctx, unbound)
		require.NoError(t, err)

		require.NoError(t, provider.SaveOAuth2ConsentSessionResponse(ctx, loaded, false))

		loaded.Binding = "late"

		assert.ErrorIs(t, provider.SaveOAuth2ConsentSessionBinding(ctx, loaded), ErrNoRowsAffected)
	})

	t.Run("ShouldNotClearConsentSubjectAfterResponse", func(t *testing.T) {
		loaded, err := provider.LoadOAuth2ConsentSessionByChallengeID(ctx, challengeID)
		require.NoError(t, err)
		require.True(t, loaded.RespondedAt.Valid)

		cleared, err := provider.ClearOAuth2ConsentSessionSubject(ctx, challengeID, loaded.Subject.UUID)
		require.NoError(t, err)
		assert.False(t, cleared)
	})

	t.Run("ShouldSaveConsentGranted", func(t *testing.T) {
		loaded, err := provider.LoadOAuth2ConsentSessionByChallengeID(ctx, challengeID)
		require.NoError(t, err)

		require.NoError(t, provider.SaveOAuth2ConsentSessionGranted(ctx, loaded.ID))
	})

	t.Run("ShouldErrLoadNonExistentChallenge", func(t *testing.T) {
		badID, _ := uuid.NewRandom()

		_, err := provider.LoadOAuth2ConsentSessionByChallengeID(ctx, badID)

		assert.Error(t, err)
	})
}

func TestSQLProviderOAuth2Session(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	challengeID := model.MustNullUUID(model.NewRandomNullUUID())

	session := model.OAuth2Session{
		ChallengeID:     challengeID,
		RequestID:       "req-123",
		ClientID:        "test-client",
		Signature:       "sig-123",
		Subject:         sql.NullString{Valid: true, String: "john"},
		Active:          true,
		RequestedScopes: model.StringSlicePipeDelimited{"openid"},
		GrantedScopes:   model.StringSlicePipeDelimited{"openid"},
		Session:         []byte("{}"),
	}

	t.Run("ShouldSaveAndLoadSession", func(t *testing.T) {
		require.NoError(t, provider.SaveOAuth2Session(ctx, OAuth2SessionTypeAccessToken, session))

		loaded, err := provider.LoadOAuth2Session(ctx, OAuth2SessionTypeAccessToken, "sig-123")

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "req-123", loaded.RequestID)
		assert.True(t, loaded.Active)
	})

	t.Run("ShouldDeactivateSession", func(t *testing.T) {
		require.NoError(t, provider.DeactivateOAuth2Session(ctx, OAuth2SessionTypeAccessToken, "sig-123"))

		loaded, err := provider.LoadOAuth2Session(ctx, OAuth2SessionTypeAccessToken, "sig-123")

		require.NoError(t, err)
		assert.False(t, loaded.Active)
	})

	t.Run("ShouldSaveAndRevokeSession", func(t *testing.T) {
		s := session
		s.Signature = "sig-revoke"
		s.ChallengeID = model.MustNullUUID(model.NewRandomNullUUID())

		require.NoError(t, provider.SaveOAuth2Session(ctx, OAuth2SessionTypeRefreshToken, s))
		require.NoError(t, provider.RevokeOAuth2Session(ctx, OAuth2SessionTypeRefreshToken, "sig-revoke"))
	})

	t.Run("ShouldDeactivateByRequestID", func(t *testing.T) {
		s := session
		s.Signature = "sig-deact-req"
		s.RequestID = "req-deact"
		s.ChallengeID = model.MustNullUUID(model.NewRandomNullUUID())
		s.Active = true

		require.NoError(t, provider.SaveOAuth2Session(ctx, OAuth2SessionTypeAuthorizeCode, s))
		require.NoError(t, provider.DeactivateOAuth2SessionByRequestID(ctx, OAuth2SessionTypeAuthorizeCode, "req-deact"))
	})

	t.Run("ShouldRevokeByRequestID", func(t *testing.T) {
		s := session
		s.Signature = "sig-rev-req"
		s.RequestID = "req-rev"
		s.ChallengeID = model.MustNullUUID(model.NewRandomNullUUID())

		require.NoError(t, provider.SaveOAuth2Session(ctx, OAuth2SessionTypeOpenIDConnect, s))
		require.NoError(t, provider.RevokeOAuth2SessionByRequestID(ctx, OAuth2SessionTypeOpenIDConnect, "req-rev"))
	})
}

func TestSQLProviderOAuth2DeviceCodeSession(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	deviceSession := &model.OAuth2DeviceCodeSession{
		Signature:         "dev-sig-123",
		RequestID:         "dev-req-123",
		ClientID:          "test-client",
		UserCodeSignature: "user-code-123",
		Active:            true,
		RequestedScopes:   model.StringSlicePipeDelimited{"openid"},
		GrantedScopes:     model.StringSlicePipeDelimited{"openid"},
		Session:           []byte("{}"),
		RequestedAt:       time.Now().Truncate(time.Second),
	}

	t.Run("ShouldSaveAndLoadBySignature", func(t *testing.T) {
		require.NoError(t, provider.SaveOAuth2DeviceCodeSession(ctx, deviceSession))

		loaded, err := provider.LoadOAuth2DeviceCodeSession(ctx, "dev-sig-123")

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "dev-req-123", loaded.RequestID)
		assert.True(t, loaded.Active)
	})

	t.Run("ShouldLoadByUserCode", func(t *testing.T) {
		loaded, err := provider.LoadOAuth2DeviceCodeSessionByUserCode(ctx, "user-code-123")

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "dev-req-123", loaded.RequestID)
	})

	t.Run("ShouldUpdateDeviceCodeSessionData", func(t *testing.T) {
		deviceSession.GrantedScopes = model.StringSlicePipeDelimited{"openid", "profile"}
		deviceSession.Session = []byte(`{"updated":true}`)

		require.NoError(t, provider.UpdateOAuth2DeviceCodeSessionData(ctx, deviceSession))
	})

	t.Run("ShouldDeactivateDeviceCodeSession", func(t *testing.T) {
		require.NoError(t, provider.DeactivateOAuth2DeviceCodeSession(ctx, "dev-sig-123"))

		loaded, err := provider.LoadOAuth2DeviceCodeSession(ctx, "dev-sig-123")

		require.NoError(t, err)
		assert.False(t, loaded.Active)
	})
}

func TestSQLProviderOAuth2PARContext(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	par := model.OAuth2PushedAuthorizationSession{
		Signature:   "par-sig-123",
		RequestID:   "par-req-123",
		ClientID:    "test-client",
		RequestedAt: time.Now().Truncate(time.Second),
		Session:     []byte("{}"),
	}

	t.Run("ShouldSaveAndLoad", func(t *testing.T) {
		require.NoError(t, provider.SaveOAuth2PushedAuthorizationSession(ctx, par))

		loaded, err := provider.LoadOAuth2PushedAuthorizationSession(ctx, "par-sig-123")

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "par-req-123", loaded.RequestID)
	})

	t.Run("ShouldRevoke", func(t *testing.T) {
		require.NoError(t, provider.RevokeOAuth2PushedAuthorizationSession(ctx, "par-sig-123"))

		loaded, err := provider.LoadOAuth2PushedAuthorizationSession(ctx, "par-sig-123")

		require.NoError(t, err)
		assert.True(t, loaded.Revoked)
	})
}

func TestSQLProviderOAuth2BlacklistedJTI(t *testing.T) {
	testCases := []struct {
		Name     string
		Existing []model.OAuth2BlacklistedJTI
		Save     model.OAuth2BlacklistedJTI
		Err      string
	}{
		{
			Name: "ShouldSave",
			Save: model.OAuth2BlacklistedJTI{ClientID: "client-a", Signature: "jti-sig", ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second)},
		},
		{
			Name:     "ShouldRefuseKnown",
			Existing: []model.OAuth2BlacklistedJTI{{ClientID: "client-a", Signature: "jti-sig", ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second)}},
			Save:     model.OAuth2BlacklistedJTI{ClientID: "client-a", Signature: "jti-sig", ExpiresAt: time.Now().Add(2 * time.Hour).Truncate(time.Second)},
			Err:      "error inserting oauth2 blacklisted JTI with signature 'jti-sig' for client 'client-a': no rows affected",
		},
		{
			Name:     "ShouldReplaceExpired",
			Existing: []model.OAuth2BlacklistedJTI{{ClientID: "client-a", Signature: "jti-sig", ExpiresAt: time.Now().Add(-time.Hour).Truncate(time.Second)}},
			Save:     model.OAuth2BlacklistedJTI{ClientID: "client-a", Signature: "jti-sig", ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second)},
		},
		{
			Name:     "ShouldRefuseKnownInAnotherTimeZone",
			Existing: []model.OAuth2BlacklistedJTI{{ClientID: "client-a", Signature: "jti-sig", ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second).In(time.FixedZone("UTC-12", -12*60*60))}},
			Save:     model.OAuth2BlacklistedJTI{ClientID: "client-a", Signature: "jti-sig", ExpiresAt: time.Now().Add(2 * time.Hour).Truncate(time.Second)},
			Err:      "error inserting oauth2 blacklisted JTI with signature 'jti-sig' for client 'client-a': no rows affected",
		},
		{
			Name:     "ShouldScopeToClient",
			Existing: []model.OAuth2BlacklistedJTI{{ClientID: "client-a", Signature: "jti-sig", ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second)}},
			Save:     model.OAuth2BlacklistedJTI{ClientID: "client-b", Signature: "jti-sig", ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second)},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			for _, existing := range tc.Existing {
				require.NoError(t, provider.SaveOAuth2BlacklistedJTI(ctx, existing))
			}

			err := provider.SaveOAuth2BlacklistedJTI(ctx, tc.Save)

			if tc.Err != "" {
				assert.EqualError(t, err, tc.Err)

				return
			}

			require.NoError(t, err)

			loaded, err := provider.LoadOAuth2BlacklistedJTI(ctx, tc.Save.ClientID, tc.Save.Signature)

			require.NoError(t, err)
			assert.Equal(t, tc.Save.ClientID, loaded.ClientID)
			assert.Equal(t, tc.Save.Signature, loaded.Signature)
			assert.True(t, tc.Save.ExpiresAt.Equal(loaded.ExpiresAt))
		})
	}

	t.Run("ShouldReturnErrForUnknown", func(t *testing.T) {
		provider := newTestSQLiteProviderWithEncryption(t)
		require.NoError(t, provider.StartupCheck())

		_, err := provider.LoadOAuth2BlacklistedJTI(context.Background(), "client", "unknown")

		assert.EqualError(t, err, "error selecting oauth2 blacklisted JTI with signature 'unknown' for client 'client': sql: no rows in result set")
	})
}

func TestSQLProviderSaveLoadOAuth2BlacklistedIssuerJTI(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	jti := model.NewOAuth2BlacklistedIssuerJTI("https://idp.example.com", "abc", time.Now().Add(time.Hour).Truncate(time.Second))

	require.NoError(t, provider.SaveOAuth2BlacklistedIssuerJTI(ctx, jti))

	loaded, err := provider.LoadOAuth2BlacklistedIssuerJTI(ctx, jti.Issuer, jti.Signature)

	require.NoError(t, err)
	assert.Equal(t, jti.Issuer, loaded.Issuer)
	assert.Equal(t, jti.Signature, loaded.Signature)
	assert.True(t, jti.ExpiresAt.Equal(loaded.ExpiresAt))

	_, err = provider.LoadOAuth2BlacklistedIssuerJTI(ctx, "https://other.example.com", jti.Signature)

	assert.ErrorIs(t, err, sql.ErrNoRows)
}

func TestSQLProviderSaveOAuth2BlacklistedIssuerJTIDuplicate(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	jti := model.NewOAuth2BlacklistedIssuerJTI("https://idp.example.com", "abc", time.Now().Add(time.Hour))

	require.NoError(t, provider.SaveOAuth2BlacklistedIssuerJTI(ctx, jti))

	err := provider.SaveOAuth2BlacklistedIssuerJTI(ctx, jti)

	assert.ErrorIs(t, err, ErrNoRowsAffected)

	other := model.NewOAuth2BlacklistedIssuerJTI("https://other.example.com", "abc", time.Now().Add(time.Hour))

	assert.NoError(t, provider.SaveOAuth2BlacklistedIssuerJTI(ctx, other))

	expired := model.NewOAuth2BlacklistedIssuerJTI("https://idp.example.com", "old", time.Now().Add(-time.Hour))

	insertTestOAuth2BlacklistedIssuerJTI(t, provider, expired)

	expired.ExpiresAt = time.Now().Add(time.Hour)

	assert.NoError(t, provider.SaveOAuth2BlacklistedIssuerJTI(ctx, expired))
}

func TestSQLProviderSaveOAuth2BlacklistedIssuerJTIExpired(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	expired := model.NewOAuth2BlacklistedIssuerJTI("https://idp.example.com", "abc", time.Now().Add(-time.Second))

	assert.ErrorIs(t, provider.SaveOAuth2BlacklistedIssuerJTI(ctx, expired), ErrNoRowsAffected)

	_, err := provider.LoadOAuth2BlacklistedIssuerJTI(ctx, expired.Issuer, expired.Signature)
	assert.ErrorIs(t, err, sql.ErrNoRows)

	insertTestOAuth2BlacklistedIssuerJTI(t, provider, expired)

	assert.ErrorIs(t, provider.SaveOAuth2BlacklistedIssuerJTI(ctx, expired), ErrNoRowsAffected)
}

func TestSQLProviderSaveOAuth2BlacklistedIssuerJTICaseSensitiveIssuer(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	upper := model.NewOAuth2BlacklistedIssuerJTI("https://idp.example.com/Realm", "abc", time.Now().Add(time.Hour))
	lower := model.NewOAuth2BlacklistedIssuerJTI("https://idp.example.com/realm", "abc", time.Now().Add(time.Hour))

	require.NoError(t, provider.SaveOAuth2BlacklistedIssuerJTI(ctx, upper))

	_, err := provider.LoadOAuth2BlacklistedIssuerJTI(ctx, lower.Issuer, lower.Signature)
	assert.ErrorIs(t, err, sql.ErrNoRows)

	assert.NoError(t, provider.SaveOAuth2BlacklistedIssuerJTI(ctx, lower))
}

func insertTestOAuth2BlacklistedIssuerJTI(t *testing.T, provider *SQLiteProvider, jti model.OAuth2BlacklistedIssuerJTI) {
	t.Helper()

	_, err := provider.db.ExecContext(context.Background(), "INSERT INTO oauth2_blacklisted_iss_jti (issuer, signature, expires_at) VALUES (?, ?, ?);", jti.Issuer, jti.Signature, jti.ExpiresAt.UTC())

	require.NoError(t, err)
}

func TestSQLProviderDeleteExpiredOAuth2BlacklistedIssuerJTIs(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	insertTestOAuth2BlacklistedIssuerJTI(t, provider, model.NewOAuth2BlacklistedIssuerJTI("https://idp.example.com", "expired", time.Now().Add(-time.Hour)))
	require.NoError(t, provider.SaveOAuth2BlacklistedIssuerJTI(ctx, model.NewOAuth2BlacklistedIssuerJTI("https://idp.example.com", "live", time.Now().Add(time.Hour))))

	require.NoError(t, provider.DeleteExpiredOAuth2BlacklistedIssuerJTIs(ctx, time.Now()))

	_, err := provider.LoadOAuth2BlacklistedIssuerJTI(ctx, "https://idp.example.com", model.NewOAuth2BlacklistedJTISignature("expired"))
	assert.ErrorIs(t, err, sql.ErrNoRows)

	_, err = provider.LoadOAuth2BlacklistedIssuerJTI(ctx, "https://idp.example.com", model.NewOAuth2BlacklistedJTISignature("live"))
	assert.NoError(t, err)
}

func TestSQLProviderOAuth2RequestReplay(t *testing.T) {
	testCases := []struct {
		Name     string
		Existing []model.OAuth2RequestReplay
		Save     model.OAuth2RequestReplay
		Err      string
	}{
		{
			Name: "ShouldSave",
			Save: model.OAuth2RequestReplay{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-a", Signature: "sig", ExpiresAt: time.Now().Add(time.Hour)},
		},
		{
			Name:     "ShouldRefuseKnown",
			Existing: []model.OAuth2RequestReplay{{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-a", Signature: "sig", ExpiresAt: time.Now().Add(time.Hour)}},
			Save:     model.OAuth2RequestReplay{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-a", Signature: "sig", ExpiresAt: time.Now().Add(time.Hour)},
			Err:      "error inserting oauth2 request replay of type 'pkce_challenge' with signature 'sig' for client 'client-a': no rows affected",
		},
		{
			Name:     "ShouldReplaceExpired",
			Existing: []model.OAuth2RequestReplay{{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-a", Signature: "sig", ExpiresAt: time.Now().Add(-time.Hour)}},
			Save:     model.OAuth2RequestReplay{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-a", Signature: "sig", ExpiresAt: time.Now().Add(time.Hour)},
		},
		{
			Name:     "ShouldScopeToClient",
			Existing: []model.OAuth2RequestReplay{{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-a", Signature: "sig", ExpiresAt: time.Now().Add(time.Hour)}},
			Save:     model.OAuth2RequestReplay{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-b", Signature: "sig", ExpiresAt: time.Now().Add(time.Hour)},
		},
		{
			Name:     "ShouldRefuseKnownInAnotherTimeZone",
			Existing: []model.OAuth2RequestReplay{{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-a", Signature: "sig", ExpiresAt: time.Now().Add(time.Hour).In(time.FixedZone("UTC-12", -12*60*60))}},
			Save:     model.OAuth2RequestReplay{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-a", Signature: "sig", ExpiresAt: time.Now().Add(time.Hour).UTC()},
			Err:      "error inserting oauth2 request replay of type 'pkce_challenge' with signature 'sig' for client 'client-a': no rows affected",
		},
		{
			Name:     "ShouldScopeToType",
			Existing: []model.OAuth2RequestReplay{{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-a", Signature: "sig", ExpiresAt: time.Now().Add(time.Hour)}},
			Save:     model.OAuth2RequestReplay{Type: model.OAuth2RequestReplayTypeOpenIDConnectNonce, ClientID: "client-a", Signature: "sig", ExpiresAt: time.Now().Add(time.Hour)},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			for _, existing := range tc.Existing {
				require.NoError(t, provider.SaveOAuth2RequestReplay(ctx, existing))
			}

			err := provider.SaveOAuth2RequestReplay(ctx, tc.Save)

			if tc.Err != "" {
				assert.EqualError(t, err, tc.Err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestSQLProviderOAuth2RequestReplayLegacyTimeZone(t *testing.T) {
	testCases := []struct {
		name     string
		offset   int
		expires  time.Duration
		expected string
	}{
		{"ShouldRefuseUnexpiredWithNegativeOffset", -12 * 60 * 60, time.Hour, "error inserting oauth2 request replay of type 'pkce_challenge' with signature 'sig' for client 'client-a': no rows affected"},
		{"ShouldRefuseUnexpiredWithPositiveOffset", 14 * 60 * 60, time.Hour, "error inserting oauth2 request replay of type 'pkce_challenge' with signature 'sig' for client 'client-a': no rows affected"},
		{"ShouldReplaceExpiredWithNegativeOffset", -12 * 60 * 60, -time.Hour, ""},
		{"ShouldReplaceExpiredWithPositiveOffset", 14 * 60 * 60, -time.Hour, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			legacy := time.Now().Add(tc.expires).In(time.FixedZone("legacy", tc.offset)).Format("2006-01-02 15:04:05.999999999-07:00")

			_, err := provider.db.ExecContext(ctx, "INSERT INTO oauth2_request_replay (type, client_id, signature, expires_at) VALUES (?, ?, ?, ?)", model.OAuth2RequestReplayTypePKCEChallenge, "client-a", "sig", legacy)
			require.NoError(t, err)

			err = provider.SaveOAuth2RequestReplay(ctx, model.OAuth2RequestReplay{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-a", Signature: "sig", ExpiresAt: time.Now().Add(time.Hour)})

			if tc.expected == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.expected)
			}
		})
	}
}

func TestSQLProviderDeleteExpiredOAuth2BlacklistedJTIsAndRequestReplays(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	zone := time.FixedZone("UTC-12", -12*60*60)

	now := time.Now().Truncate(time.Second)

	require.NoError(t, provider.SaveOAuth2BlacklistedJTI(ctx, model.OAuth2BlacklistedJTI{ClientID: "client-a", Signature: "expired", ExpiresAt: now.Add(-time.Hour)}))
	require.NoError(t, provider.SaveOAuth2BlacklistedJTI(ctx, model.OAuth2BlacklistedJTI{ClientID: "client-a", Signature: "expired-now", ExpiresAt: now}))
	require.NoError(t, provider.SaveOAuth2BlacklistedJTI(ctx, model.OAuth2BlacklistedJTI{ClientID: "client-a", Signature: "live", ExpiresAt: now.Add(time.Hour)}))

	require.NoError(t, provider.SaveOAuth2RequestReplay(ctx, model.OAuth2RequestReplay{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-a", Signature: "expired", ExpiresAt: now.Add(-time.Hour)}))
	require.NoError(t, provider.SaveOAuth2RequestReplay(ctx, model.OAuth2RequestReplay{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-a", Signature: "expired-zone", ExpiresAt: now.Add(-time.Hour).In(zone)}))
	require.NoError(t, provider.SaveOAuth2RequestReplay(ctx, model.OAuth2RequestReplay{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-a", Signature: "expired-now", ExpiresAt: now}))
	require.NoError(t, provider.SaveOAuth2RequestReplay(ctx, model.OAuth2RequestReplay{Type: model.OAuth2RequestReplayTypePKCEChallenge, ClientID: "client-a", Signature: "live", ExpiresAt: now.Add(time.Hour)}))

	require.NoError(t, provider.DeleteExpiredOAuth2BlacklistedJTIs(ctx, now))
	require.NoError(t, provider.DeleteExpiredOAuth2RequestReplays(ctx, now.In(zone)))

	for _, table := range []string{"oauth2_blacklisted_jti", "oauth2_request_replay"} {
		var count int

		require.NoError(t, provider.db.GetContext(ctx, &count, "SELECT COUNT(*) FROM "+table))
		assert.Equal(t, 1, count, table)

		var signature string

		require.NoError(t, provider.db.GetContext(ctx, &signature, "SELECT signature FROM "+table))
		assert.Equal(t, "live", signature, table)
	}
}

func TestSQLProviderBannedUser(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldSaveAndLoadByUsername", func(t *testing.T) {
		ban := &model.BannedUser{
			Username: "baduser",
			Source:   "cli",
			Expires:  sql.NullTime{Valid: true, Time: time.Now().Add(time.Hour).Truncate(time.Second)},
		}

		require.NoError(t, provider.SaveBannedUser(ctx, ban))

		bans, err := provider.LoadBannedUser(ctx, "baduser")

		require.NoError(t, err)
		assert.NotEmpty(t, bans)
		assert.Equal(t, "baduser", bans[0].Username)
	})

	t.Run("ShouldLoadByID", func(t *testing.T) {
		bans, err := provider.LoadBannedUser(ctx, "baduser")
		require.NoError(t, err)
		require.NotEmpty(t, bans)

		ban, err := provider.LoadBannedUserByID(ctx, bans[0].ID)

		require.NoError(t, err)
		assert.Equal(t, "baduser", ban.Username)
	})

	t.Run("ShouldLoadBannedUsers", func(t *testing.T) {
		bans, err := provider.LoadBannedUsers(ctx, 10, 0)

		require.NoError(t, err)
		assert.NotEmpty(t, bans)
	})

	t.Run("ShouldRevokeBan", func(t *testing.T) {
		bans, err := provider.LoadBannedUser(ctx, "baduser")
		require.NoError(t, err)
		require.NotEmpty(t, bans)

		require.NoError(t, provider.RevokeBannedUser(ctx, bans[0].ID, time.Now()))
	})
}

func TestSQLProviderBannedIP(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldSaveAndLoadByIP", func(t *testing.T) {
		ban := &model.BannedIP{
			IP:      model.NewIP(net.ParseIP("192.168.1.100")),
			Source:  "cli",
			Expires: sql.NullTime{Valid: true, Time: time.Now().Add(time.Hour).Truncate(time.Second)},
		}

		require.NoError(t, provider.SaveBannedIP(ctx, ban))

		bans, err := provider.LoadBannedIP(ctx, model.NewIP(net.ParseIP("192.168.1.100")))

		require.NoError(t, err)
		assert.NotEmpty(t, bans)
	})

	t.Run("ShouldLoadByID", func(t *testing.T) {
		bans, err := provider.LoadBannedIP(ctx, model.NewIP(net.ParseIP("192.168.1.100")))
		require.NoError(t, err)
		require.NotEmpty(t, bans)

		ban, err := provider.LoadBannedIPByID(ctx, bans[0].ID)

		require.NoError(t, err)
		assert.Equal(t, "192.168.1.100", ban.IP.String())
	})

	t.Run("ShouldLoadBannedIPs", func(t *testing.T) {
		bans, err := provider.LoadBannedIPs(ctx, 10, 0)

		require.NoError(t, err)
		assert.NotEmpty(t, bans)
	})

	t.Run("ShouldRevokeBan", func(t *testing.T) {
		bans, err := provider.LoadBannedIP(ctx, model.NewIP(net.ParseIP("192.168.1.100")))
		require.NoError(t, err)
		require.NotEmpty(t, bans)

		require.NoError(t, provider.RevokeBannedIP(ctx, bans[0].ID, time.Now()))
	})
}

func TestSQLProviderLoadRegulationRecordsByIP(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldReturnEmptyForUnknownIP", func(t *testing.T) {
		records, err := provider.LoadRegulationRecordsByIP(ctx, model.NewIP(net.ParseIP("10.0.0.1")), time.Now().Add(-time.Hour), 10)

		assert.NoError(t, err)
		assert.Empty(t, records)
	})
}

func TestSQLProviderOneTimeCode(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	publicID, err := uuid.NewRandom()
	require.NoError(t, err)

	code := model.OneTimeCode{
		PublicID:  publicID,
		IssuedAt:  time.Now().Truncate(time.Second),
		IssuedIP:  model.NewIP(net.ParseIP("127.0.0.1")),
		ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
		Username:  "john",
		Intent:    "reset_password",
		Code:      []byte("123456"),
	}

	var signature string

	t.Run("ShouldSaveOneTimeCode", func(t *testing.T) {
		var err error

		signature, err = provider.SaveOneTimeCode(ctx, code)

		require.NoError(t, err)
		assert.NotEmpty(t, signature)
	})

	t.Run("ShouldLoadOneTimeCode", func(t *testing.T) {
		loaded, err := provider.LoadOneTimeCode(ctx, "john", model.NewIP(net.ParseIP("127.0.0.1")), "reset_password", "123456")

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "john", loaded.Username)
	})

	t.Run("ShouldLoadOneTimeCodeBySignature", func(t *testing.T) {
		loaded, err := provider.LoadOneTimeCodeBySignature(ctx, signature)

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "john", loaded.Username)
	})

	t.Run("ShouldLoadOneTimeCodeByPublicID", func(t *testing.T) {
		loaded, err := provider.LoadOneTimeCodeByPublicID(ctx, publicID)

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "john", loaded.Username)
	})

	t.Run("ShouldConsumeOneTimeCode", func(t *testing.T) {
		loaded, err := provider.LoadOneTimeCodeBySignature(ctx, signature)
		require.NoError(t, err)

		loaded.ConsumedAt = sql.NullTime{Valid: true, Time: time.Now().Truncate(time.Second)}
		loaded.ConsumedIP = model.NewNullIP(net.ParseIP("127.0.0.1"))

		require.NoError(t, provider.ConsumeOneTimeCode(ctx, loaded))
	})

	t.Run("ShouldRevokeOneTimeCode", func(t *testing.T) {
		pubID2, _ := uuid.NewRandom()

		code2 := model.OneTimeCode{
			PublicID:  pubID2,
			IssuedAt:  time.Now().Truncate(time.Second),
			IssuedIP:  model.NewIP(net.ParseIP("127.0.0.1")),
			ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
			Username:  "jane",
			Intent:    "reset_password",
			Code:      []byte("654321"),
		}

		_, err := provider.SaveOneTimeCode(ctx, code2)
		require.NoError(t, err)

		require.NoError(t, provider.RevokeOneTimeCode(ctx, pubID2, model.NewIP(net.ParseIP("127.0.0.1"))))
	})

	t.Run("ShouldLoadOneTimeCodeByID", func(t *testing.T) {
		loaded, err := provider.LoadOneTimeCodeBySignature(ctx, signature)
		require.NoError(t, err)
		require.NotNil(t, loaded)

		byID, err := provider.LoadOneTimeCodeByID(ctx, loaded.ID)

		require.NoError(t, err)
		require.NotNil(t, byID)
		assert.Equal(t, loaded.ID, byID.ID)
	})

	t.Run("ShouldNotLoadOneTimeCodeAcrossIntents", func(t *testing.T) {
		pubID3, err := uuid.NewRandom()
		require.NoError(t, err)

		_, err = provider.SaveOneTimeCode(ctx, model.OneTimeCode{
			PublicID:  pubID3,
			IssuedAt:  time.Now().Truncate(time.Second),
			IssuedIP:  model.NewIP(net.ParseIP("127.0.0.1")),
			ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
			Username:  "john",
			Intent:    model.OTCIntentUserSessionElevation,
			Code:      []byte("ABC123ABC1"),
		})
		require.NoError(t, err)

		loaded, err := provider.LoadOneTimeCode(ctx, "john", model.NewIP(net.ParseIP("127.0.0.1")), model.OTCIntentAdminSessionElevation, "ABC123ABC1")

		assert.NoError(t, err)
		assert.Nil(t, loaded)

		loaded, err = provider.LoadOneTimeCode(ctx, "john", model.NewIP(net.ParseIP("127.0.0.1")), model.OTCIntentUserSessionElevation, "ABC123ABC1")

		assert.NoError(t, err)
		assert.NotNil(t, loaded)
	})

	t.Run("ShouldReturnNilForUnknownCode", func(t *testing.T) {
		loaded, err := provider.LoadOneTimeCode(ctx, "nobody", model.NewIP(net.ParseIP("192.168.1.1")), "unknown", "000000")

		assert.NoError(t, err)
		assert.Nil(t, loaded)
	})
}

func TestSQLProviderRevokeOneTimeCodeByID(t *testing.T) {
	testCases := []struct {
		Name     string
		Consume  bool
		Revoke   bool
		Unknown  bool
		Expected bool
	}{
		{
			Name:     "ShouldRevokeConsumedOneTimeCode",
			Consume:  true,
			Revoke:   false,
			Unknown:  false,
			Expected: true,
		},
		{
			Name:     "ShouldRevokePendingOneTimeCode",
			Consume:  false,
			Revoke:   false,
			Unknown:  false,
			Expected: true,
		},
		{
			Name:     "ShouldNotFailWhenAlreadyRevoked",
			Consume:  true,
			Revoke:   true,
			Unknown:  false,
			Expected: true,
		},
		{
			Name:     "ShouldNotFailWhenUnknown",
			Consume:  false,
			Revoke:   false,
			Unknown:  true,
			Expected: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			provider := newTestSQLiteProvider(t)

			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()
			ip := model.NewIP(net.ParseIP("127.0.0.1"))

			publicID, err := uuid.NewRandom()
			require.NoError(t, err)

			signature, err := provider.SaveOneTimeCode(ctx, model.OneTimeCode{
				PublicID:  publicID,
				IssuedAt:  time.Now().Truncate(time.Second),
				IssuedIP:  ip,
				ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
				Username:  "john",
				Intent:    model.OTCIntentAdminSessionElevation,
				Code:      []byte("ABC123ABC1"),
			})
			require.NoError(t, err)

			code, err := provider.LoadOneTimeCodeBySignature(ctx, signature)
			require.NoError(t, err)

			if tc.Consume {
				code.ConsumedAt = sql.NullTime{Valid: true, Time: time.Now().Truncate(time.Second)}
				code.ConsumedIP = model.NewNullIP(ip.IP)

				require.NoError(t, provider.ConsumeOneTimeCode(ctx, code))
			}

			if tc.Revoke {
				require.NoError(t, provider.RevokeOneTimeCodeByID(ctx, code.ID, ip))
			}

			id := code.ID

			if tc.Unknown {
				id += 100
			}

			require.NoError(t, provider.RevokeOneTimeCodeByID(ctx, id, ip))

			loaded, err := provider.LoadOneTimeCodeByID(ctx, code.ID)
			require.NoError(t, err)

			assert.Equal(t, tc.Expected, loaded.RevokedAt.Valid)
			assert.Equal(t, tc.Consume, loaded.ConsumedAt.Valid)
		})
	}
}

func TestSQLProviderLoadIdentityVerification(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldSaveAndLoad", func(t *testing.T) {
		jti, err := uuid.NewRandom()
		require.NoError(t, err)

		verification := model.IdentityVerification{
			JTI:       jti,
			IssuedAt:  time.Now().Truncate(time.Second),
			IssuedIP:  model.NewIP(net.ParseIP("127.0.0.1")),
			ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
			Action:    "reset_password",
			Username:  "john",
		}

		require.NoError(t, provider.SaveIdentityVerification(ctx, verification))

		loaded, err := provider.LoadIdentityVerification(ctx, jti.String())

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, "john", loaded.Username)
		assert.Equal(t, "reset_password", loaded.Action)
	})

	t.Run("ShouldErrForUnknown", func(t *testing.T) {
		id, _ := uuid.NewRandom()

		_, err := provider.LoadIdentityVerification(ctx, id.String())

		assert.Error(t, err)
	})
}

func TestSQLProviderOAuth2ConsentPreConfiguration(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	subject, _ := uuid.NewRandom()

	t.Run("ShouldSaveAndLoadPreConfiguration", func(t *testing.T) {
		config := model.OAuth2ConsentPreConfig{
			ClientID:  "test-client",
			Subject:   subject,
			CreatedAt: time.Now().Truncate(time.Second),
			Scopes:    model.StringSlicePipeDelimited{"openid", "profile"},
			Audience:  model.StringSlicePipeDelimited{"https://example.com"},
		}

		id, err := provider.SaveOAuth2ConsentPreConfiguration(ctx, config)

		require.NoError(t, err)
		assert.Greater(t, id, int64(0))
	})

	t.Run("ShouldLoadPreConfigurations", func(t *testing.T) {
		rows, err := provider.LoadOAuth2ConsentPreConfigurations(ctx, "test-client", subject, time.Now())

		require.NoError(t, err)
		require.NotNil(t, rows)

		rows.Close()
	})

	t.Run("ShouldSaveAndLoadPreConfigurationKeyBinding", func(t *testing.T) {
		keySubject, _ := uuid.NewRandom()

		config := model.OAuth2ConsentPreConfig{
			ClientID:          "key-client",
			Subject:           keySubject,
			CreatedAt:         time.Now().Truncate(time.Second),
			Scopes:            model.StringSlicePipeDelimited{"openid", "bound_key"},
			DPoPJWKThumbprint: sql.NullString{String: "0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I", Valid: true},
		}

		_, err := provider.SaveOAuth2ConsentPreConfiguration(ctx, config)
		require.NoError(t, err)

		rows, err := provider.LoadOAuth2ConsentPreConfigurations(ctx, "key-client", keySubject, time.Now())
		require.NoError(t, err)

		defer rows.Close()

		require.True(t, rows.Next())

		loaded, err := rows.Get()
		require.NoError(t, err)

		assert.Equal(t, config.DPoPJWKThumbprint, loaded.DPoPJWKThumbprint)
		assert.True(t, loaded.HasKeyBinding("0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I"))
	})

	t.Run("ShouldReturnEmptyForUnknownClient", func(t *testing.T) {
		unknownSubject, _ := uuid.NewRandom()

		rows, err := provider.LoadOAuth2ConsentPreConfigurations(ctx, "unknown-client", unknownSubject, time.Now())

		require.NoError(t, err)
		require.NotNil(t, rows)

		rows.Close()
	})
}

func TestSQLProviderUpdateOAuth2PARContext(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldErrWhenIDIsZero", func(t *testing.T) {
		par := model.OAuth2PushedAuthorizationSession{
			ID:        0,
			Signature: "par-sig",
			RequestID: "par-req",
		}

		err := provider.UpdateOAuth2PushedAuthorizationSession(ctx, par)

		assert.ErrorContains(t, err, "the id was a zero value")
	})

	t.Run("ShouldUpdateExistingPAR", func(t *testing.T) {
		par := model.OAuth2PushedAuthorizationSession{
			Signature:   "par-update-sig",
			RequestID:   "par-update-req",
			ClientID:    "test-client",
			RequestedAt: time.Now().Truncate(time.Second),
			Session:     []byte("{}"),
		}

		require.NoError(t, provider.SaveOAuth2PushedAuthorizationSession(ctx, par))

		loaded, err := provider.LoadOAuth2PushedAuthorizationSession(ctx, "par-update-sig")
		require.NoError(t, err)

		loaded.ClientID = "updated-client-id-par"

		require.NoError(t, provider.UpdateOAuth2PushedAuthorizationSession(ctx, *loaded))
	})
}

func TestSQLProviderUpdateOAuth2DeviceCodeSession(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldUpdateFullSession", func(t *testing.T) {
		session := &model.OAuth2DeviceCodeSession{
			Signature:         "dev-update-sig",
			RequestID:         "dev-update-req",
			ClientID:          "test-client",
			UserCodeSignature: "user-update-code",
			Active:            true,
			RequestedScopes:   model.StringSlicePipeDelimited{"openid"},
			GrantedScopes:     model.StringSlicePipeDelimited{"openid"},
			Session:           []byte("{}"),
			RequestedAt:       time.Now().Truncate(time.Second),
		}

		require.NoError(t, provider.SaveOAuth2DeviceCodeSession(ctx, session))

		session.ClientID = "updated-client"
		session.Session = []byte(`{"updated":true}`)

		require.NoError(t, provider.UpdateOAuth2DeviceCodeSession(ctx, session))
	})
}

func TestSQLProviderOAuth2SessionAllTypes(t *testing.T) {
	testCases := []struct {
		name         string
		sessionType  OAuth2SessionType
		loadsRevoked bool
	}{
		{"ShouldHandleAccessToken", OAuth2SessionTypeAccessToken, false},
		{"ShouldHandleRefreshToken", OAuth2SessionTypeRefreshToken, true},
		{"ShouldHandleAuthorizeCode", OAuth2SessionTypeAuthorizeCode, false},
		{"ShouldHandleOpenIDConnect", OAuth2SessionTypeOpenIDConnect, false},
		{"ShouldHandlePKCEChallenge", OAuth2SessionTypePKCEChallenge, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			challengeID := model.MustNullUUID(model.NewRandomNullUUID())
			sig, _ := uuid.NewRandom()

			session := model.OAuth2Session{
				ChallengeID:     challengeID,
				RequestID:       "req-" + sig.String(),
				ClientID:        "test-client",
				Signature:       sig.String(),
				Subject:         sql.NullString{Valid: true, String: "john"},
				Active:          true,
				RequestedScopes: model.StringSlicePipeDelimited{"openid"},
				GrantedScopes:   model.StringSlicePipeDelimited{"openid"},
				Session:         []byte("{}"),
			}

			require.NoError(t, provider.SaveOAuth2Session(ctx, tc.sessionType, session))

			loaded, err := provider.LoadOAuth2Session(ctx, tc.sessionType, sig.String())
			require.NoError(t, err)
			require.NotNil(t, loaded)
			assert.True(t, loaded.Active)

			require.NoError(t, provider.DeactivateOAuth2Session(ctx, tc.sessionType, sig.String()))

			loaded, err = provider.LoadOAuth2Session(ctx, tc.sessionType, sig.String())
			require.NoError(t, err)
			assert.False(t, loaded.Active)

			require.NoError(t, provider.RevokeOAuth2Session(ctx, tc.sessionType, sig.String()))
			assert.ErrorIs(t, provider.RevokeOAuth2Session(ctx, tc.sessionType, sig.String()), ErrNoRowsAffected)

			loaded, err = provider.LoadOAuth2Session(ctx, tc.sessionType, sig.String())

			if tc.loadsRevoked {
				require.NoError(t, err)
				assert.True(t, loaded.Revoked)
			} else {
				assert.ErrorIs(t, err, sql.ErrNoRows)
			}
		})
	}
}

func TestSQLProviderOAuth2ResourceColumns(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	testCases := []struct {
		Name   string
		table  string
		column string
	}{
		{"ShouldHaveAccessTokenSessionRequestedResource", "oauth2_access_token_session", "requested_resource"},
		{"ShouldHaveAccessTokenSessionGrantedResource", "oauth2_access_token_session", "granted_resource"},
		{"ShouldHaveAuthorizationCodeSessionRequestedResource", "oauth2_authorization_code_session", "requested_resource"},
		{"ShouldHaveAuthorizationCodeSessionGrantedResource", "oauth2_authorization_code_session", "granted_resource"},
		{"ShouldHaveOpenIDConnectSessionRequestedResource", "oauth2_openid_connect_session", "requested_resource"},
		{"ShouldHaveOpenIDConnectSessionGrantedResource", "oauth2_openid_connect_session", "granted_resource"},
		{"ShouldHavePKCERequestSessionRequestedResource", "oauth2_pkce_request_session", "requested_resource"},
		{"ShouldHavePKCERequestSessionGrantedResource", "oauth2_pkce_request_session", "granted_resource"},
		{"ShouldHaveRefreshTokenSessionRequestedResource", "oauth2_refresh_token_session", "requested_resource"},
		{"ShouldHaveRefreshTokenSessionGrantedResource", "oauth2_refresh_token_session", "granted_resource"},
		{"ShouldHaveDeviceCodeSessionRequestedResource", "oauth2_device_code_session", "requested_resource"},
		{"ShouldHaveDeviceCodeSessionGrantedResource", "oauth2_device_code_session", "granted_resource"},
		{"ShouldHaveConsentSessionRequestedResource", "oauth2_consent_session", "requested_resource"},
		{"ShouldHaveConsentSessionGrantedResource", "oauth2_consent_session", "granted_resource"},
		{"ShouldHaveParContextResource", "oauth2_par_context", "resource"},
		{"ShouldHaveConsentPreConfigurationResource", "oauth2_consent_preconfiguration", "resource"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			var n int

			err := provider.db.GetContext(ctx, &n, "SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?", tc.table, tc.column)

			require.NoError(t, err)
			assert.Equal(t, 1, n)
		})
	}
}

func TestSQLProviderOAuth2ResourceRoundTrip(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldRoundTripConsentSessionResource", func(t *testing.T) {
		challenge, err := uuid.NewRandom()
		require.NoError(t, err)

		subject, err := uuid.NewRandom()
		require.NoError(t, err)

		require.NoError(t, provider.SaveUserOpaqueIdentifier(ctx, model.UserOpaqueIdentifier{
			Service:    "openid",
			SectorID:   "example.com",
			Username:   "resource-consent",
			Identifier: subject,
		}))

		consent := model.OAuth2ConsentSession{
			ChallengeID:       challenge,
			ClientID:          "test-client",
			Subject:           uuid.NullUUID{UUID: subject, Valid: true},
			RequestedAt:       time.Unix(1700000000, 0),
			ExpiresAt:         time.Unix(1700003600, 0),
			Form:              "",
			RequestedScopes:   model.StringSlicePipeDelimited{"openid"},
			GrantedScopes:     model.StringSlicePipeDelimited{"openid"},
			RequestedAudience: model.StringSlicePipeDelimited{"aud-a"},
			GrantedAudience:   model.StringSlicePipeDelimited{"aud-a"},
			RequestedResource: model.StringSlicePipeDelimited{"https://api.example.com"},
			GrantedResource:   model.StringSlicePipeDelimited{"https://api.example.com"},
		}

		require.NoError(t, provider.SaveOAuth2ConsentSession(ctx, &consent))

		loaded, err := provider.LoadOAuth2ConsentSessionByChallengeID(ctx, challenge)

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, model.StringSlicePipeDelimited{"https://api.example.com"}, loaded.RequestedResource)
		assert.Equal(t, model.StringSlicePipeDelimited{"https://api.example.com"}, loaded.GrantedResource)
		assert.Equal(t, model.StringSlicePipeDelimited{"aud-a"}, loaded.RequestedAudience)
	})

	t.Run("ShouldRoundTripOAuth2SessionResource", func(t *testing.T) {
		sig, err := uuid.NewRandom()
		require.NoError(t, err)

		session := model.OAuth2Session{
			ChallengeID:       model.MustNullUUID(model.NewRandomNullUUID()),
			RequestID:         "req-" + sig.String(),
			ClientID:          "test-client",
			Signature:         sig.String(),
			Subject:           sql.NullString{Valid: true, String: "john"},
			Active:            true,
			RequestedScopes:   model.StringSlicePipeDelimited{"openid"},
			GrantedScopes:     model.StringSlicePipeDelimited{"openid"},
			RequestedAudience: model.StringSlicePipeDelimited{"aud-a"},
			GrantedAudience:   model.StringSlicePipeDelimited{"aud-a"},
			RequestedResource: model.StringSlicePipeDelimited{"https://api.example.com"},
			GrantedResource:   model.StringSlicePipeDelimited{"https://api.example.com"},
			Session:           []byte("{}"),
		}

		require.NoError(t, provider.SaveOAuth2Session(ctx, OAuth2SessionTypeAccessToken, session))

		loaded, err := provider.LoadOAuth2Session(ctx, OAuth2SessionTypeAccessToken, sig.String())

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, model.StringSlicePipeDelimited{"https://api.example.com"}, loaded.RequestedResource)
		assert.Equal(t, model.StringSlicePipeDelimited{"https://api.example.com"}, loaded.GrantedResource)
		assert.Equal(t, model.StringSlicePipeDelimited{"aud-a"}, loaded.RequestedAudience)
	})

	t.Run("ShouldRoundTripDeviceCodeSessionResource", func(t *testing.T) {
		session := &model.OAuth2DeviceCodeSession{
			Signature:         "dev-resource-sig",
			RequestID:         "dev-resource-req",
			ClientID:          "test-client",
			UserCodeSignature: "dev-resource-user-code",
			Active:            true,
			RequestedScopes:   model.StringSlicePipeDelimited{"openid"},
			GrantedScopes:     model.StringSlicePipeDelimited{"openid"},
			RequestedAudience: model.StringSlicePipeDelimited{"aud-a"},
			GrantedAudience:   model.StringSlicePipeDelimited{"aud-a"},
			RequestedResource: model.StringSlicePipeDelimited{"https://api.example.com"},
			GrantedResource:   model.StringSlicePipeDelimited{"https://api.example.com"},
			Session:           []byte("{}"),
			RequestedAt:       time.Unix(1700000000, 0),
		}

		require.NoError(t, provider.SaveOAuth2DeviceCodeSession(ctx, session))

		loaded, err := provider.LoadOAuth2DeviceCodeSession(ctx, "dev-resource-sig")

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, model.StringSlicePipeDelimited{"https://api.example.com"}, loaded.RequestedResource)
		assert.Equal(t, model.StringSlicePipeDelimited{"https://api.example.com"}, loaded.GrantedResource)
		assert.Equal(t, model.StringSlicePipeDelimited{"aud-a"}, loaded.RequestedAudience)
	})

	t.Run("ShouldRoundTripPushedAuthorizationSessionResource", func(t *testing.T) {
		par := model.OAuth2PushedAuthorizationSession{
			Signature:   "par-resource-sig",
			RequestID:   "par-resource-req",
			ClientID:    "test-client",
			RequestedAt: time.Unix(1700000000, 0),
			Audience:    model.StringSlicePipeDelimited{"aud-a"},
			Resource:    model.StringSlicePipeDelimited{"https://api.example.com"},
			Session:     []byte("{}"),
		}

		require.NoError(t, provider.SaveOAuth2PushedAuthorizationSession(ctx, par))

		loaded, err := provider.LoadOAuth2PushedAuthorizationSession(ctx, "par-resource-sig")

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, model.StringSlicePipeDelimited{"https://api.example.com"}, loaded.Resource)
		assert.Equal(t, model.StringSlicePipeDelimited{"aud-a"}, loaded.Audience)
	})

	t.Run("ShouldRoundTripConsentPreConfigResource", func(t *testing.T) {
		subject, err := uuid.NewRandom()
		require.NoError(t, err)

		config := model.OAuth2ConsentPreConfig{
			ClientID:  "test-client-resource",
			Subject:   subject,
			CreatedAt: time.Unix(1700000000, 0),
			Scopes:    model.StringSlicePipeDelimited{"openid"},
			Audience:  model.StringSlicePipeDelimited{"aud-a"},
			Resource:  model.StringSlicePipeDelimited{"https://api.example.com"},
		}

		id, err := provider.SaveOAuth2ConsentPreConfiguration(ctx, config)

		require.NoError(t, err)
		assert.Greater(t, id, int64(0))

		rows, err := provider.LoadOAuth2ConsentPreConfigurations(ctx, "test-client-resource", subject, time.Unix(1700000000, 0))

		require.NoError(t, err)
		require.NotNil(t, rows)

		defer rows.Close()

		require.True(t, rows.Next())

		loaded, err := rows.Get()

		require.NoError(t, err)
		require.NotNil(t, loaded)
		assert.Equal(t, model.StringSlicePipeDelimited{"https://api.example.com"}, loaded.Resource)
		assert.Equal(t, model.StringSlicePipeDelimited{"aud-a"}, loaded.Audience)
	})
}

func newTestSQLiteProvider(t *testing.T) *SQLiteProvider {
	t.Helper()

	return newTestSQLiteProviderAtPath(t, filepath.Join(t.TempDir(), "db.sqlite3"))
}

func newTestSQLiteProviderAtPath(t *testing.T, path string) *SQLiteProvider {
	t.Helper()

	config := &schema.Configuration{
		Storage: schema.Storage{
			EncryptionKey: "authelia-test-key-not-a-secret-authelia-test-key-not-a-secret",
			Local: &schema.StorageLocal{
				Path: path,
			},
		},
	}

	provider, err := NewSQLiteProvider(config)

	require.NoError(t, err)
	require.NotNil(t, provider)

	return provider
}

func TestSQLProviderLoadOAuth2ConsentSessionLatestGranted(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	subject, other := uuid.Must(uuid.NewRandom()), uuid.Must(uuid.NewRandom())

	require.NoError(t, provider.SaveUserOpaqueIdentifier(ctx, model.UserOpaqueIdentifier{Service: "openid", Username: "john", Identifier: subject}))
	require.NoError(t, provider.SaveUserOpaqueIdentifier(ctx, model.UserOpaqueIdentifier{Service: "openid", Username: "fred", Identifier: other}))

	now := time.Unix(1700000000, 0).UTC()

	save := func(clientID string, subject uuid.UUID, authorized, granted bool, responded time.Time, scopes ...string) {
		require.NoError(t, provider.SaveOAuth2ConsentSession(ctx, &model.OAuth2ConsentSession{
			ChallengeID:     uuid.Must(uuid.NewRandom()),
			ClientID:        clientID,
			Subject:         uuid.NullUUID{UUID: subject, Valid: true},
			Authorized:      authorized,
			Granted:         granted,
			RequestedAt:     responded.Add(-time.Minute),
			ExpiresAt:       responded.Add(time.Hour),
			RespondedAt:     sql.NullTime{Time: responded, Valid: true},
			RequestedScopes: scopes,
			GrantedScopes:   scopes,
		}))
	}

	t.Run("ShouldReturnNoRowsWithoutConsent", func(t *testing.T) {
		consent, err := provider.LoadOAuth2ConsentSessionLatestGranted(ctx, "app", subject)

		assert.Nil(t, consent)
		assert.ErrorIs(t, err, sql.ErrNoRows)
	})

	save("app", subject, true, true, now, "openid")
	save("app", subject, true, true, now.Add(time.Minute), "openid", "profile")
	save("app", subject, true, false, now.Add(2*time.Minute), "openid", "profile", "email")
	save("app", subject, false, false, now.Add(3*time.Minute), "openid", "groups")
	save("other-app", subject, true, true, now.Add(4*time.Minute), "openid", "address")
	save("app", other, true, true, now.Add(5*time.Minute), "openid", "phone")
	save("implicit-app", subject, false, true, now, "openid", "email")
	save("implicit-app", subject, false, false, now.Add(time.Minute), "openid", "groups")

	t.Run("ShouldReturnLatestGrantedConsent", func(t *testing.T) {
		consent, err := provider.LoadOAuth2ConsentSessionLatestGranted(ctx, "app", subject)

		require.NoError(t, err)
		assert.Equal(t, model.StringSlicePipeDelimited{"openid", "profile"}, consent.GrantedScopes)
	})

	t.Run("ShouldScopeToClient", func(t *testing.T) {
		consent, err := provider.LoadOAuth2ConsentSessionLatestGranted(ctx, "other-app", subject)

		require.NoError(t, err)
		assert.Equal(t, model.StringSlicePipeDelimited{"openid", "address"}, consent.GrantedScopes)
	})

	t.Run("ShouldReturnGrantedConsentWithoutExplicitAuthorization", func(t *testing.T) {
		consent, err := provider.LoadOAuth2ConsentSessionLatestGranted(ctx, "implicit-app", subject)

		require.NoError(t, err)
		assert.Equal(t, model.StringSlicePipeDelimited{"openid", "email"}, consent.GrantedScopes)
	})

	t.Run("ShouldScopeToSubject", func(t *testing.T) {
		consent, err := provider.LoadOAuth2ConsentSessionLatestGranted(ctx, "app", other)

		require.NoError(t, err)
		assert.Equal(t, model.StringSlicePipeDelimited{"openid", "phone"}, consent.GrantedScopes)
	})
}

func TestSQLProviderOAuth2BlacklistedIssuerJTIClosedDatabase(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())
	require.NoError(t, provider.db.Close())

	ctx := context.Background()

	err := provider.SaveOAuth2BlacklistedIssuerJTI(ctx, model.NewOAuth2BlacklistedIssuerJTI("https://idp.example.com", "abc", time.Now().Add(time.Hour)))

	assert.ErrorContains(t, err, "error inserting oauth2 blacklisted JTI")
	assert.NotErrorIs(t, err, ErrNoRowsAffected)

	assert.ErrorContains(t, provider.DeleteExpiredOAuth2BlacklistedIssuerJTIs(ctx, time.Now()), "error deleting expired oauth2 blacklisted issuer jtis")
}

func TestSQLProviderOAuth2RefreshTokenSessionGraceDeadline(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	session := model.OAuth2Session{
		ChallengeID: model.MustNullUUID(model.NewRandomNullUUID()),
		RequestID:   "req",
		Subject:     sql.NullString{String: uuid.NewString(), Valid: true},
		ClientID:    "app",
		Signature:   "rt",
		RequestedAt: time.Now(),
		Active:      true,
		Session:     []byte("{}"),
	}

	require.NoError(t, provider.SaveOAuth2Session(ctx, OAuth2SessionTypeRefreshToken, session))

	deadline := time.Date(2030, time.January, 2, 3, 4, 5, 678901000, time.UTC)

	require.NoError(t, provider.UpdateOAuth2RefreshTokenSessionGraceDeadline(ctx, "rt", deadline))
	assert.ErrorIs(t, provider.UpdateOAuth2RefreshTokenSessionGraceDeadline(ctx, "rt", deadline.Add(time.Second)), ErrNoRowsAffected)
	assert.ErrorIs(t, provider.UpdateOAuth2RefreshTokenSessionGraceDeadline(ctx, "missing", deadline), ErrNoRowsAffected)

	tx, err := provider.BeginTX(ctx)
	require.NoError(t, err)

	defer func() {
		assert.NoError(t, provider.Rollback(tx))
	}()

	actual, err := provider.LoadOAuth2Session(tx, OAuth2SessionTypeRefreshToken, "rt")
	require.NoError(t, err)

	assert.True(t, actual.Active)
	assert.True(t, deadline.Equal(actual.GraceDeadline.Time))
}

func TestSQLProviderOAuth2RefreshTokenSessionGraceDeadlineClosedDatabase(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())
	require.NoError(t, provider.db.Close())

	ctx := context.Background()

	state, err := provider.LoadOAuth2RefreshTokenSessionState(ctx, "rt")

	assert.ErrorContains(t, err, "error selecting oauth2 refresh token session state with signature 'rt'")
	assert.Nil(t, state)

	err = provider.UpdateOAuth2RefreshTokenSessionGraceDeadline(ctx, "rt", time.Now())

	assert.ErrorContains(t, err, "error updating oauth2 refresh_token session grace deadline with signature 'rt'")
	assert.NotErrorIs(t, err, ErrNoRowsAffected)
}
