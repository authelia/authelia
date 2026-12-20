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
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/utils"
)

func TestSchemaEncryptionCheckKey(t *testing.T) {
	testCases := []struct {
		name    string
		verbose bool
	}{
		{"ShouldSucceedNonVerbose", false},
		{"ShouldSucceedVerbose", true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			result, err := provider.SchemaEncryptionCheckKey(ctx, tc.verbose)

			assert.NoError(t, err)
			assert.True(t, result.Success())
		})
	}
}

func TestSchemaEncryptionCheckKeyWithData(t *testing.T) {
	testCases := []struct {
		name     string
		seedTOTP bool
		verbose  bool
	}{
		{"ShouldSucceedEmptyVerbose", false, true},
		{"ShouldSucceedWithTOTPVerbose", true, true},
		{"ShouldSucceedWithTOTPNonVerbose", true, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			if tc.seedTOTP {
				require.NoError(t, provider.SaveTOTPConfiguration(ctx, model.TOTPConfiguration{
					CreatedAt: time.Now().Truncate(time.Second),
					Username:  "john",
					Issuer:    "Authelia",
					Algorithm: "SHA1",
					Digits:    6,
					Period:    30,
					Secret:    []byte("JBSWY3DPEHPK3PXP"),
				}))
			}

			result, err := provider.SchemaEncryptionCheckKey(ctx, tc.verbose)

			assert.NoError(t, err)
			assert.True(t, result.Success())

			if tc.verbose {
				assert.NotEmpty(t, result.Tables)
			}
		})
	}
}

func TestSchemaEncryptionChangeKey(t *testing.T) {
	testCases := []struct {
		name   string
		newKey string
		err    string
	}{
		{
			"ShouldSucceedChangeKey",
			"authelia-new-test-key-not-a-secret-authelia-new-key",
			"",
		},
		{
			"ShouldErrSameKey",
			"authelia-test-key-not-a-secret-authelia-test-key-not-a-secret",
			"error changing the storage encryption key: the old key and the new key are the same",
		},
		{
			"ShouldErrEmptyKey",
			"",
			"error deriving cryptographic key: value is empty",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			err := provider.SchemaEncryptionChangeKey(ctx, tc.newKey)

			if tc.err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.err)
			}
		})
	}
}

func TestSchemaEncryptionChangeKeyWithData(t *testing.T) {
	testCases := []struct {
		name string
	}{
		{"ShouldSucceedChangeKeyWithTOTPData"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			require.NoError(t, provider.SaveTOTPConfiguration(ctx, model.TOTPConfiguration{
				CreatedAt: time.Now().Truncate(time.Second),
				Username:  "john",
				Issuer:    "Authelia",
				Algorithm: "SHA1",
				Digits:    6,
				Period:    30,
				Secret:    []byte("JBSWY3DPEHPK3PXP"),
			}))

			err := provider.SchemaEncryptionChangeKey(ctx, "authelia-new-test-key-not-a-secret-authelia-new-key")

			assert.NoError(t, err)
		})
	}
}

func TestSchemaEncryptionChangeKeyAtColumnScopedSchema(t *testing.T) {
	provider := newTestSQLiteProvider(t)

	ctx := context.Background()

	require.NoError(t, provider.SchemaMigrate(ctx, true, schemaVersionEncryptionKeyDerivation))
	require.NoError(t, provider.SchemaEncryptionChangeKey(ctx, "authelia-new-key-not-a-secret-authelia-new-key-not-a-secret"))
}

func TestSchemaEncryptionChangeKeyShouldRollbackOnCorruptData(t *testing.T) {
	testCases := []struct {
		name string
	}{
		{"ShouldRollbackWhenTOTPSecretCannotBeDecrypted"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			require.NoError(t, provider.SaveTOTPConfiguration(ctx, model.TOTPConfiguration{
				CreatedAt: time.Now().Truncate(time.Second),
				Username:  "john",
				Issuer:    "Authelia",
				Algorithm: "SHA1",
				Digits:    6,
				Period:    30,
				Secret:    []byte("JBSWY3DPEHPK3PXP"),
			}))

			_, err := provider.db.ExecContext(ctx, fmt.Sprintf("UPDATE %s SET %s = ?", tableTOTPConfigurations, columnSecret), []byte("this-is-not-valid-ciphertext"))
			require.NoError(t, err)

			err = provider.SchemaEncryptionChangeKey(ctx, "authelia-new-test-key-not-a-secret-authelia-new-key")
			assert.EqualError(t, err, "error changing the storage encryption key: error decrypting TOTP configuration secret with id '1': cipher: message authentication failed")

			var secret []byte

			require.NoError(t, provider.db.GetContext(ctx, &secret, fmt.Sprintf("SELECT %s FROM %s WHERE username = ?", columnSecret, tableTOTPConfigurations), "john"))
			assert.Equal(t, []byte("this-is-not-valid-ciphertext"), secret)
		})
	}
}

func TestSchemaEncryptionChangeKeyShouldSkipEmptyCachedData(t *testing.T) {
	testCases := []struct {
		name string
	}{
		{"ShouldSkipCachedDataRowWithEmptyValue"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			_, err := provider.db.ExecContext(ctx, provider.sqlUpsertCachedData, "empty-cache", time.Now(), true, []byte{})
			require.NoError(t, err)

			require.NoError(t, provider.SchemaEncryptionChangeKey(ctx, "authelia-new-test-key-not-a-secret-authelia-new-key"))
		})
	}
}

func TestSchemaEncryptionChangeKeyShouldErrOnCorruptData(t *testing.T) {
	testCases := []struct {
		name   string
		table  string
		column string
		err    string
	}{
		{
			name:   "ShouldErrOnCorruptOneTimeCode",
			table:  tableOneTimeCode,
			column: columnCode,
			err:    "error changing the storage encryption key: error decrypting one-time code with id '1': cipher: message authentication failed",
		},
		{
			name:   "ShouldErrOnCorruptTOTPSecret",
			table:  tableTOTPConfigurations,
			column: columnSecret,
			err:    "error changing the storage encryption key: error decrypting TOTP configuration secret with id '1': cipher: message authentication failed",
		},
		{
			name:   "ShouldErrOnCorruptWebAuthnPublicKey",
			table:  tableWebAuthnCredentials,
			column: "public_key",
			err:    "error changing the storage encryption key: error decrypting WebAuthn credential public key with id '1': cipher: message authentication failed",
		},
		{
			name:   "ShouldErrOnCorruptWebAuthnAttestation",
			table:  tableWebAuthnCredentials,
			column: "attestation",
			err:    "error changing the storage encryption key: error decrypting WebAuthn credential attestation with id '1': cipher: message authentication failed",
		},
		{
			name:   "ShouldErrOnCorruptCachedData",
			table:  tableCachedData,
			column: columnValue,
			err:    "error changing the storage encryption key: error decrypting cached data value id '1': cipher: message authentication failed",
		},
		{
			name:   "ShouldErrOnCorruptOAuth2SessionData",
			table:  tableOAuth2AccessTokenSession,
			column: columnSessionData,
			err:    "error changing the storage encryption key: error decrypting oauth2 access token session data with id '1': cipher: message authentication failed",
		},
		{
			name:   "ShouldErrOnCorruptMobileCredentialServerPrivateKey",
			table:  tableMobileCredentials,
			column: columnServerPrivateKey,
			err:    "error changing the storage encryption key: error decrypting mobile credential server private key with id '1': cipher: message authentication failed",
		},
		{
			name:   "ShouldErrOnCorruptMobileCredentialRegistrationServerPrivateKey",
			table:  tableMobileCredentialRegistrations,
			column: columnServerPrivateKey,
			err:    "error changing the storage encryption key: error decrypting mobile credential registration server private key with id '1': cipher: message authentication failed",
		},
		{
			name:   "ShouldErrOnCorruptMobileCredentialRegistrationPrivateKey",
			table:  tableMobileCredentialRegistrations,
			column: columnRegistrationPrivateKey,
			err:    "error changing the storage encryption key: error decrypting mobile credential registration registration private key with id '1': cipher: message authentication failed",
		},
		{
			name:   "ShouldErrOnCorruptEncryptionValue",
			table:  tableEncryption,
			column: columnValue,
			err:    "error changing the storage encryption key: error decrypting encryption value with id '1': cipher: message authentication failed",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			seedAllEncryptedData(t, provider, ctx)

			_, err := provider.db.ExecContext(ctx, fmt.Sprintf("UPDATE %s SET %s = ?", tc.table, tc.column), []byte("this-is-not-valid-ciphertext"))
			require.NoError(t, err)

			assert.EqualError(t, provider.SchemaEncryptionChangeKey(ctx, "authelia-new-test-key-not-a-secret-authelia-new-key"), tc.err)

			var value []byte

			require.NoError(t, provider.db.GetContext(ctx, &value, fmt.Sprintf("SELECT %s FROM %s WHERE id = ?", tc.column, tc.table), 1))
			assert.Equal(t, []byte("this-is-not-valid-ciphertext"), value)
		})
	}
}

func TestSchemaEncryptionChangeKeyShouldErrOnTableQueryErrors(t *testing.T) {
	testCases := []struct {
		name  string
		table string
		err   string
	}{
		{
			name:  "ShouldErrOnOneTimeCodeQueryError",
			table: tableOneTimeCode,
			err:   "error changing the storage encryption key: sqlx: error in GetContext query: no such table: one_time_code",
		},
		{
			name:  "ShouldErrOnTOTPQueryError",
			table: tableTOTPConfigurations,
			err:   "error changing the storage encryption key: sqlx: error in GetContext query: no such table: totp_configurations",
		},
		{
			name:  "ShouldErrOnWebAuthnQueryError",
			table: tableWebAuthnCredentials,
			err:   "error changing the storage encryption key: sqlx: error in GetContext query: no such table: webauthn_credentials",
		},
		{
			name:  "ShouldErrOnCachedDataQueryError",
			table: tableCachedData,
			err:   "error changing the storage encryption key: error selecting cached data: sqlx: error in SelectContext query: no such table: cached_data",
		},
		{
			name:  "ShouldErrOnOAuth2SessionQueryError",
			table: tableOAuth2AccessTokenSession,
			err:   "error changing the storage encryption key: sqlx: error in GetContext query: no such table: oauth2_access_token_session",
		},
		{
			name:  "ShouldErrOnEncryptionQueryError",
			table: tableEncryption,
			err:   "error changing the storage encryption key: sqlx: error in GetContext query: no such table: encryption",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			_, err := provider.db.ExecContext(ctx, fmt.Sprintf("DROP TABLE %s", tc.table))
			require.NoError(t, err)

			err = provider.SchemaEncryptionChangeKey(ctx, "authelia-new-test-key-not-a-secret-authelia-new-key")

			assert.EqualError(t, err, tc.err)
		})
	}
}

func TestSchemaEncryptionCheckKeyVersionUnsupported(t *testing.T) {
	testCases := []struct {
		name string
	}{
		{"ShouldErrWhenSchemaNotMigrated"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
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
			require.NotNil(t, provider)

			_, err = provider.SchemaEncryptionCheckKey(context.Background(), false)

			assert.ErrorIs(t, err, ErrSchemaEncryptionVersionUnsupported)
		})
	}
}

func TestSchemaEncryptionUpgradeFromLegacyKey(t *testing.T) {
	testCases := []struct {
		name     string
		seedTOTP bool
	}{
		{"ShouldUpgradeCheckValueOnly", false},
		{"ShouldUpgradeCheckValueAndData", true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)

			legacyKey := utils.DeriveLegacyCryptographicKey([]byte(provider.config.Storage.EncryptionKey))

			ctx := context.Background()

			require.NoError(t, provider.SchemaMigrate(ctx, true, schemaVersionEncryptionKeyDerivation-1))

			checkValue, err := utils.Encrypt([]byte(uuid.Must(uuid.NewRandom()).String()), nil, legacyKey)
			require.NoError(t, err)

			_, err = provider.db.ExecContext(ctx, provider.sqlUpsertEncryptionValue, encryptionNameCheck, checkValue)
			require.NoError(t, err)

			if tc.seedTOTP {
				secret, err := utils.Encrypt([]byte("JBSWY3DPEHPK3PXP"), nil, legacyKey)
				require.NoError(t, err)

				_, err = provider.db.ExecContext(ctx, provider.sqlUpsertTOTPConfig,
					time.Now().Truncate(time.Second), sql.NullTime{},
					"john", "Authelia",
					"SHA1", 6, 30, secret)
				require.NoError(t, err)
			}

			require.NoError(t, provider.StartupCheck())

			version, err := provider.SchemaVersion(ctx)
			require.NoError(t, err)
			assert.GreaterOrEqual(t, version, schemaVersionEncryptionKeyDerivation)

			result, err := provider.SchemaEncryptionCheckKey(ctx, true)
			require.NoError(t, err)
			assert.True(t, result.Success())

			if tc.seedTOTP {
				config, err := provider.LoadTOTPConfiguration(ctx, "john")
				require.NoError(t, err)
				assert.Equal(t, []byte("JBSWY3DPEHPK3PXP"), config.Secret)
			}
		})
	}
}

func TestStorageUserTOTPShouldRoundTripWithoutStartupCheck(t *testing.T) {
	config := &schema.Configuration{
		Storage: schema.Storage{
			EncryptionKey: "authelia-test-key-not-a-secret-authelia-test-key-not-a-secret",
			Local: &schema.StorageLocal{
				Path: filepath.Join(t.TempDir(), "db.sqlite3"),
			},
		},
	}

	ctx := context.Background()

	migrator, err := NewSQLiteProvider(config)
	require.NoError(t, err)
	require.NoError(t, migrator.SchemaMigrate(ctx, true, SchemaLatest))
	require.NoError(t, migrator.Close())

	provider, err := NewSQLiteProvider(config)
	require.NoError(t, err)

	require.NoError(t, provider.SaveTOTPConfiguration(ctx, model.TOTPConfiguration{
		CreatedAt: time.Now().Truncate(time.Second),
		Username:  "john",
		Issuer:    "Authelia",
		Algorithm: "SHA1",
		Digits:    6,
		Period:    30,
		Secret:    []byte("JBSWY3DPEHPK3PXP"),
	}))

	loaded, err := provider.LoadTOTPConfiguration(ctx, "john")
	require.NoError(t, err)
	assert.Equal(t, []byte("JBSWY3DPEHPK3PXP"), loaded.Secret)

	configs, err := provider.LoadTOTPConfigurations(ctx, 10, 0)
	require.NoError(t, err)
	require.Len(t, configs, 1)
	assert.Equal(t, []byte("JBSWY3DPEHPK3PXP"), configs[0].Secret)
}

func TestSchemaEncryptionChangeKeyWithAllData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.sqlite3")

	const (
		oldKey = "authelia-test-key-not-a-secret-authelia-test-key-not-a-secret"
		newKey = "authelia-new-test-key-not-a-secret-authelia-new-key-value-ok"
	)

	newProvider := func(key string) *SQLiteProvider {
		config := &schema.Configuration{
			Storage: schema.Storage{
				EncryptionKey: key,
				Local:         &schema.StorageLocal{Path: path},
			},
		}

		provider, err := NewSQLiteProvider(config)
		require.NoError(t, err)
		require.NotNil(t, provider)

		return provider
	}

	ctx := context.Background()

	provider := newProvider(oldKey)
	require.NoError(t, provider.StartupCheck())

	seedAllEncryptedData(t, provider, ctx)

	require.NoError(t, provider.SchemaEncryptionChangeKey(ctx, newKey))
	require.NoError(t, provider.Close())

	provider = newProvider(newKey)
	require.NoError(t, provider.StartupCheck())

	result, err := provider.SchemaEncryptionCheckKey(ctx, true)
	require.NoError(t, err)
	assert.True(t, result.Success())

	totp, err := provider.LoadTOTPConfiguration(ctx, "john")
	require.NoError(t, err)
	assert.Equal(t, []byte("JBSWY3DPEHPK3PXP"), totp.Secret)

	credentials, err := provider.LoadWebAuthnCredentialsByUsername(ctx, "example.com", "john")
	require.NoError(t, err)
	require.Len(t, credentials, 1)
	assert.Equal(t, []byte("fake-public-key"), credentials[0].PublicKey)
	assert.Equal(t, []byte("fake-attestation"), credentials[0].Attestation)

	code, err := provider.LoadOneTimeCode(ctx, "john", model.NewIP(net.ParseIP("127.0.0.1")), "reset_password", "123456")
	require.NoError(t, err)
	assert.Equal(t, []byte("123456"), code.Code)

	session, err := provider.LoadOAuth2Session(ctx, OAuth2SessionTypeAccessToken, "sig-123")
	require.NoError(t, err)
	assert.Equal(t, []byte(`{"access":"token"}`), session.Session)

	device, err := provider.LoadOAuth2DeviceCodeSession(ctx, "dev-sig-123")
	require.NoError(t, err)
	assert.Equal(t, []byte(`{"device":"code"}`), device.Session)

	par, err := provider.LoadOAuth2PushedAuthorizationSession(ctx, "par-sig-123")
	require.NoError(t, err)
	assert.Equal(t, []byte(`{"par":"session"}`), par.Session)

	cached, err := provider.LoadCachedData(ctx, "cache-key")
	require.NoError(t, err)
	assert.Equal(t, []byte("cache-value"), cached.Value)

	require.NoError(t, provider.Close())
}

func TestSchemaEncryptionCheckKeyWithInvalidData(t *testing.T) {
	testCases := []struct {
		name    string
		table   string
		column  string
		corrupt func(t *testing.T, provider *SQLiteProvider, ctx context.Context)
	}{
		{
			name:   "ShouldReportInvalidTOTPSecret",
			table:  tableTOTPConfigurations,
			column: columnSecret,
			corrupt: func(t *testing.T, provider *SQLiteProvider, ctx context.Context) {
				require.NoError(t, provider.SaveTOTPConfiguration(ctx, model.TOTPConfiguration{
					CreatedAt: time.Now().Truncate(time.Second),
					Username:  "john",
					Issuer:    "Authelia",
					Algorithm: "SHA1",
					Digits:    6,
					Period:    30,
					Secret:    []byte("JBSWY3DPEHPK3PXP"),
				}))
			},
		},
		{
			name:   "ShouldReportInvalidCachedDataValue",
			table:  tableCachedData,
			column: columnValue,
			corrupt: func(t *testing.T, provider *SQLiteProvider, ctx context.Context) {
				require.NoError(t, provider.SaveCachedData(ctx, model.CachedData{
					Name:      "cache-key",
					Value:     []byte("cache-value"),
					Encrypted: true,
				}))
			},
		},
		{
			name:   "ShouldReportInvalidOneTimeCode",
			table:  tableOneTimeCode,
			column: columnCode,
			corrupt: func(t *testing.T, provider *SQLiteProvider, ctx context.Context) {
				_, err := provider.SaveOneTimeCode(ctx, model.OneTimeCode{
					PublicID:  uuid.Must(uuid.NewRandom()),
					IssuedAt:  time.Now().Truncate(time.Second),
					IssuedIP:  model.NewIP(net.ParseIP("127.0.0.1")),
					ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
					Username:  "john",
					Intent:    "reset_password",
					Code:      []byte("123456"),
				})
				require.NoError(t, err)
			},
		},
		{
			name:   "ShouldReportInvalidWebAuthnPublicKey",
			table:  tableWebAuthnCredentials,
			column: "public_key",
			corrupt: func(t *testing.T, provider *SQLiteProvider, ctx context.Context) {
				require.NoError(t, provider.SaveWebAuthnCredential(ctx, model.WebAuthnCredential{
					CreatedAt:       time.Now().Truncate(time.Second),
					RPID:            "example.com",
					Username:        "john",
					Description:     "my-key",
					KID:             model.NewBase64([]byte("kid-1")),
					AttestationType: "none",
					Attachment:      "cross-platform",
					PublicKey:       []byte("fake-public-key"),
					Attestation:     []byte("fake-attestation"),
				}))
			},
		},
		{
			name:   "ShouldReportInvalidOAuth2SessionData",
			table:  tableOAuth2AccessTokenSession,
			column: columnSessionData,
			corrupt: func(t *testing.T, provider *SQLiteProvider, ctx context.Context) {
				require.NoError(t, provider.SaveOAuth2Session(ctx, OAuth2SessionTypeAccessToken, model.OAuth2Session{
					ChallengeID:     model.MustNullUUID(model.NewRandomNullUUID()),
					RequestID:       "req-123",
					ClientID:        "test-client",
					Signature:       "sig-123",
					Subject:         sql.NullString{Valid: true, String: "john"},
					Active:          true,
					RequestedScopes: model.StringSlicePipeDelimited{"openid"},
					GrantedScopes:   model.StringSlicePipeDelimited{"openid"},
					Session:         []byte(`{"access":"token"}`),
				}))
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			tc.corrupt(t, provider, ctx)

			_, err := provider.db.ExecContext(ctx, fmt.Sprintf("UPDATE %s SET %s = ?", tc.table, tc.column), []byte("this-is-not-valid-ciphertext"))
			require.NoError(t, err)

			result, err := provider.SchemaEncryptionCheckKey(ctx, true)
			require.NoError(t, err)

			assert.False(t, result.Success())
			assert.NotZero(t, result.Tables[tc.table].Invalid)
		})
	}
}

func TestSchemaEncryptionCheckKeyShouldReportTableQueryErrors(t *testing.T) {
	testCases := []struct {
		name  string
		table string
	}{
		{"ShouldReportOneTimeCodeQueryError", tableOneTimeCode},
		{"ShouldReportTOTPQueryError", tableTOTPConfigurations},
		{"ShouldReportWebAuthnQueryError", tableWebAuthnCredentials},
		{"ShouldReportCachedDataQueryError", tableCachedData},
		{"ShouldReportOAuth2SessionQueryError", tableOAuth2AccessTokenSession},
		{"ShouldReportEncryptionQueryError", tableEncryption},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			_, err := provider.db.ExecContext(ctx, fmt.Sprintf("DROP TABLE %s", tc.table))
			require.NoError(t, err)

			result, err := provider.SchemaEncryptionCheckKey(ctx, true)
			require.NoError(t, err)

			assert.False(t, result.Success())
			assert.Error(t, result.Tables[tc.table].Error)
		})
	}
}

func TestSchemaEncryptionChangeKeyPopulatesRowScopes(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	var values []encEncryption

	require.NoError(t, provider.db.SelectContext(ctx, &values, fmt.Sprintf(queryFmtSelectEncryptionEncryptedData, tableEncryption)))
	require.NotEmpty(t, values)

	for _, value := range values {
		assert.NotEmpty(t, value.Name)
	}
}

func TestRowScopedAADRejectsSubstitutedCiphertext(t *testing.T) {
	testCases := []struct {
		name   string
		table  string
		column string
		rowA   string
		rowB   string
	}{
		{
			name:   "ShouldRejectSubstitutedTOTPSecret",
			table:  tableTOTPConfigurations,
			column: columnSecret,
			rowA:   "john",
			rowB:   "harry",
		},
		{
			name:   "ShouldRejectSubstitutedEncryptionValue",
			table:  tableEncryption,
			column: columnValue,
			rowA:   "hmac_key_otc",
			rowB:   "hmac_key_otp",
		},
		{
			name:   "ShouldRejectSubstitutedOneTimeCode",
			table:  tableOneTimeCode,
			column: columnCode,
			rowA:   "signature-a",
			rowB:   "signature-b",
		},
		{
			name:   "ShouldRejectSubstitutedMobileCredentialServerPrivateKey",
			table:  tableMobileCredentials,
			column: columnServerPrivateKey,
			rowA:   "device-a",
			rowB:   "device-b",
		},
		{
			name:   "ShouldRejectSubstitutedCachedData",
			table:  tableCachedData,
			column: columnValue,
			rowA:   "name-a",
			rowB:   "name-b",
		},
	}

	key := make([]byte, 32)

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ciphertext, err := utils.Encrypt([]byte("secret-value"), aadRow.Get(tc.table, tc.column, tc.rowA), key)
			require.NoError(t, err)

			plaintext, err := utils.Decrypt(ciphertext, aadRow.Get(tc.table, tc.column, tc.rowA), key)

			require.NoError(t, err)
			assert.Equal(t, []byte("secret-value"), plaintext)

			_, err = utils.Decrypt(ciphertext, aadRow.Get(tc.table, tc.column, tc.rowB), key)

			assert.EqualError(t, err, "cipher: message authentication failed")
		})
	}
}

func TestRowScopedIssuerAADRejectsSubstitutedCredential(t *testing.T) {
	key := make([]byte, 32)

	ciphertext, err := utils.Encrypt([]byte("public-key"), aadRow.GetIssuer(tableWebAuthnCredentials, "public_key", "kid-a", "example.com"), key)
	require.NoError(t, err)

	_, err = utils.Decrypt(ciphertext, aadRow.GetIssuer(tableWebAuthnCredentials, "public_key", "kid-b", "example.com"), key)

	assert.EqualError(t, err, "cipher: message authentication failed")

	_, err = utils.Decrypt(ciphertext, aadRow.GetIssuer(tableWebAuthnCredentials, "public_key", "kid-a", "other.example.com"), key)

	assert.EqualError(t, err, "cipher: message authentication failed")
}

func TestStorageRejectsSwappedTOTPSecrets(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	for _, username := range []string{"john", "harry"} {
		config := model.TOTPConfiguration{
			CreatedAt: time.Now().Truncate(time.Second),
			Username:  username,
			Issuer:    "example.com",
			Algorithm: "SHA1",
			Digits:    6,
			Period:    30,
			Secret:    []byte("secret-" + username),
		}

		require.NoError(t, provider.SaveTOTPConfiguration(ctx, config))
	}

	_, err := provider.db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET secret = (SELECT secret FROM %s WHERE username = 'harry') WHERE username = 'john';`, tableTOTPConfigurations, tableTOTPConfigurations))
	require.NoError(t, err)

	_, err = provider.LoadTOTPConfiguration(ctx, "john")

	assert.EqualError(t, err, "error decrypting TOTP secret for user 'john': cipher: message authentication failed")
}

func TestStorageRejectsSwappedWebAuthnCredentials(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	for _, kid := range []string{"kid-a", "kid-b"} {
		require.NoError(t, provider.SaveWebAuthnCredential(ctx, model.WebAuthnCredential{
			CreatedAt:       time.Now().Truncate(time.Second),
			RPID:            "example.com",
			Username:        "john",
			Description:     kid,
			KID:             model.NewBase64([]byte(kid)),
			AttestationType: "packed",
			Attachment:      "cross-platform",
			PublicKey:       []byte("public-key-" + kid),
		}))
	}

	credentials, err := provider.LoadWebAuthnCredentialsByUsername(ctx, "example.com", "john")

	require.NoError(t, err)
	require.Len(t, credentials, 2)

	_, err = provider.db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET public_key = (SELECT public_key FROM %s WHERE description = 'kid-b') WHERE description = 'kid-a';`, tableWebAuthnCredentials, tableWebAuthnCredentials))
	require.NoError(t, err)

	_, err = provider.LoadWebAuthnCredentialByID(ctx, credentials[0].ID)

	assert.EqualError(t, err, fmt.Sprintf("error decrypting WebAuthn credential public key of credential with id '%d' for user 'john': cipher: message authentication failed", credentials[0].ID))
}

func TestStorageRejectsWebAuthnCredentialMovedBetweenRelyingParties(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	require.NoError(t, provider.SaveWebAuthnCredential(ctx, model.WebAuthnCredential{
		CreatedAt:       time.Now().Truncate(time.Second),
		RPID:            "example.com",
		Username:        "john",
		Description:     "moved",
		KID:             model.NewBase64([]byte("kid-moved")),
		AttestationType: "packed",
		Attachment:      "cross-platform",
		PublicKey:       []byte("public-key-moved"),
	}))

	credentials, err := provider.LoadWebAuthnCredentialsByUsername(ctx, "example.com", "john")

	require.NoError(t, err)
	require.Len(t, credentials, 1)

	_, err = provider.db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET rpid = ? WHERE id = ?;`, tableWebAuthnCredentials), "other.example.com", credentials[0].ID)
	require.NoError(t, err)

	_, err = provider.LoadWebAuthnCredentialByID(ctx, credentials[0].ID)

	assert.EqualError(t, err, fmt.Sprintf("error decrypting WebAuthn credential public key of credential with id '%d' for user 'john': cipher: message authentication failed", credentials[0].ID))
}

func TestSchemaEncryptionChangeKeyShouldReencryptMobileCredentialServerPrivateKeys(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	seedAllEncryptedData(t, provider, ctx)

	device, err := provider.LoadMobileCredentialByDeviceID(ctx, "device-1")
	require.NoError(t, err)

	issued, err := provider.LoadMobileCredentialRegistrationByCode(ctx, []byte{1})
	require.NoError(t, err)
	require.NotEmpty(t, issued.RegistrationPrivateKey)

	begun, err := provider.LoadMobileCredentialRegistrationByCode(ctx, []byte{2})
	require.NoError(t, err)
	require.NotEmpty(t, begun.ServerPrivateKey)

	newKey := "authelia-new-test-key-not-a-secret-authelia-new-key"

	require.NoError(t, provider.SchemaEncryptionChangeKey(ctx, newKey))

	_, err = provider.LoadMobileCredentialByDeviceID(ctx, "device-1")
	assert.ErrorContains(t, err, "error decrypting mobile credential server private key")

	provider.config.Storage.EncryptionKey = newKey

	rotated, err := NewSQLiteProvider(provider.config)
	require.NoError(t, err)

	t.Cleanup(func() { _ = rotated.Close() })

	actualDevice, err := rotated.LoadMobileCredentialByDeviceID(ctx, "device-1")
	require.NoError(t, err)
	assert.Equal(t, device.ServerPrivateKey, actualDevice.ServerPrivateKey)

	actualIssued, err := rotated.LoadMobileCredentialRegistrationByCode(ctx, []byte{1})
	require.NoError(t, err)
	assert.Equal(t, issued.RegistrationPrivateKey, actualIssued.RegistrationPrivateKey)

	actualBegun, err := rotated.LoadMobileCredentialRegistrationByCode(ctx, []byte{2})
	require.NoError(t, err)
	assert.Equal(t, begun.ServerPrivateKey, actualBegun.ServerPrivateKey)

	result, err := rotated.SchemaEncryptionCheckKey(ctx, true)
	require.NoError(t, err)
	assert.True(t, result.Success())
	assert.Equal(t, 1, result.Tables[tableMobileCredentials].Total)
	assert.Equal(t, 2, result.Tables[tableMobileCredentialRegistrations].Total)
}

func TestSchemaEncryptionCheckKeyShouldReportInvalidMobileCredentialServerPrivateKeys(t *testing.T) {
	testCases := []struct {
		name, table, column string
	}{
		{"MobileCredentialServerPrivateKey", tableMobileCredentials, columnServerPrivateKey},
		{"MobileCredentialRegistrationServerPrivateKey", tableMobileCredentialRegistrations, columnServerPrivateKey},
		{"MobileCredentialRegistrationPrivateKey", tableMobileCredentialRegistrations, columnRegistrationPrivateKey},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProviderWithEncryption(t)
			require.NoError(t, provider.StartupCheck())

			ctx := context.Background()

			seedAllEncryptedData(t, provider, ctx)

			_, err := provider.db.ExecContext(ctx, fmt.Sprintf("UPDATE %s SET %s = ? WHERE %s IS NOT NULL", tc.table, tc.column, tc.column), []byte("this-is-not-valid-ciphertext"))
			require.NoError(t, err)

			result, err := provider.SchemaEncryptionCheckKey(ctx, true)
			require.NoError(t, err)

			assert.False(t, result.Success())
			assert.Equal(t, 1, result.Tables[tc.table].Invalid)
		})
	}
}

func TestSchemaEncryptionShouldSkipMissingMobileCredentialTables(t *testing.T) {
	provider := newTestSQLiteProviderWithEncryption(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	for _, table := range []string{tableMobileCredentials, tableMobileCredentialRegistrations} {
		_, err := provider.db.ExecContext(ctx, fmt.Sprintf("DROP TABLE %s", table))
		require.NoError(t, err)
	}

	result, err := provider.SchemaEncryptionCheckKey(ctx, true)
	require.NoError(t, err)
	assert.True(t, result.Success())
	assert.Zero(t, result.Tables[tableMobileCredentials].Total)
	assert.Zero(t, result.Tables[tableMobileCredentialRegistrations].Total)

	assert.NoError(t, provider.SchemaEncryptionChangeKey(ctx, "authelia-new-test-key-not-a-secret-authelia-new-key"))
}

func seedAllEncryptedData(t *testing.T, provider *SQLiteProvider, ctx context.Context) {
	t.Helper()

	require.NoError(t, provider.SaveTOTPConfiguration(ctx, model.TOTPConfiguration{
		CreatedAt: time.Now().Truncate(time.Second),
		Username:  "john",
		Issuer:    "Authelia",
		Algorithm: "SHA1",
		Digits:    6,
		Period:    30,
		Secret:    []byte("JBSWY3DPEHPK3PXP"),
	}))

	require.NoError(t, provider.SaveWebAuthnCredential(ctx, model.WebAuthnCredential{
		CreatedAt:       time.Now().Truncate(time.Second),
		RPID:            "example.com",
		Username:        "john",
		Description:     "my-key",
		KID:             model.NewBase64([]byte("kid-1")),
		AttestationType: "none",
		Attachment:      "cross-platform",
		PublicKey:       []byte("fake-public-key"),
		Attestation:     []byte("fake-attestation"),
	}))

	_, err := provider.SaveOneTimeCode(ctx, model.OneTimeCode{
		PublicID:  uuid.Must(uuid.NewRandom()),
		IssuedAt:  time.Now().Truncate(time.Second),
		IssuedIP:  model.NewIP(net.ParseIP("127.0.0.1")),
		ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Second),
		Username:  "john",
		Intent:    "reset_password",
		Code:      []byte("123456"),
	})
	require.NoError(t, err)

	require.NoError(t, provider.SaveOAuth2Session(ctx, OAuth2SessionTypeAccessToken, model.OAuth2Session{
		ChallengeID:     model.MustNullUUID(model.NewRandomNullUUID()),
		RequestID:       "req-123",
		ClientID:        "test-client",
		Signature:       "sig-123",
		Subject:         sql.NullString{Valid: true, String: "john"},
		Active:          true,
		RequestedScopes: model.StringSlicePipeDelimited{"openid"},
		GrantedScopes:   model.StringSlicePipeDelimited{"openid"},
		Session:         []byte(`{"access":"token"}`),
	}))

	require.NoError(t, provider.SaveOAuth2DeviceCodeSession(ctx, &model.OAuth2DeviceCodeSession{
		Signature:         "dev-sig-123",
		RequestID:         "dev-req-123",
		ClientID:          "test-client",
		UserCodeSignature: "user-code-123",
		Active:            true,
		RequestedScopes:   model.StringSlicePipeDelimited{"openid"},
		GrantedScopes:     model.StringSlicePipeDelimited{"openid"},
		Session:           []byte(`{"device":"code"}`),
		RequestedAt:       time.Now().Truncate(time.Second),
	}))

	require.NoError(t, provider.SaveOAuth2PushedAuthorizationSession(ctx, model.OAuth2PushedAuthorizationSession{
		Signature:   "par-sig-123",
		RequestID:   "par-req-123",
		ClientID:    "test-client",
		RequestedAt: time.Now().Truncate(time.Second),
		Session:     []byte(`{"par":"session"}`),
	}))

	require.NoError(t, provider.SaveCachedData(ctx, model.CachedData{
		Name:      "cache-key",
		Value:     []byte("cache-value"),
		Encrypted: true,
	}))

	require.NoError(t, provider.SaveMobileCredential(ctx, testAppDevice("device-1", "john")))

	now := time.Now().Truncate(time.Second)

	require.NoError(t, provider.SaveMobileCredentialRegistration(ctx, testAppSigned(model.MobileCredentialRegistration{
		CreatedAt: now, ExpiresAt: now.Add(time.Minute), Code: []byte{1}, Username: "john", PortalBinding: []byte{1}, BaseURL: "x", State: model.MobileCredentialRegistrationStateIssued,
	})))

	require.NoError(t, provider.SaveMobileCredentialRegistration(ctx, testAppSigned(model.MobileCredentialRegistration{
		CreatedAt: now, ExpiresAt: now.Add(time.Minute), Code: []byte{2}, Username: "john", PortalBinding: []byte{2}, BaseURL: "x", State: model.MobileCredentialRegistrationStateBegun,
	})))
}

func newTestSQLiteProviderWithEncryption(t *testing.T) *SQLiteProvider {
	t.Helper()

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
	require.NotNil(t, provider)

	return provider
}
