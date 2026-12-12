// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"database/sql"
	"encoding/base64"
	"fmt"

	"github.com/mattn/go-sqlite3"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

// SQLiteProvider is a SQLite3 provider.
type SQLiteProvider struct {
	SQLProvider
}

// NewSQLiteProvider constructs a SQLite provider.
func NewSQLiteProvider(config *schema.Configuration) (provider *SQLiteProvider, err error) {
	var p SQLProvider

	if p, err = NewSQLProvider(config, providerSQLite, "sqlite3e", fmt.Sprintf(dsnFmtSQLite, config.Storage.Local.Path)); err != nil {
		return nil, err
	}

	provider = &SQLiteProvider{
		SQLProvider: p,
	}

	// All providers have differing SELECT existing table statements.
	provider.sqlSelectExistingTables = querySQLiteSelectExistingTables

	provider.sqlUpsertSession = fmt.Sprintf(queryFmtUpsertSessionSQLite, tableSession)
	provider.sqlUpsertNewUserMetadata = fmt.Sprintf(queryFmtUpsertNewUserMetadataSQLite, tableUserMetadata)
	provider.sqlUpsertUserMetadataSignInByUsername = fmt.Sprintf(queryFmtUpsertUserMetadataSignInByUsernameSQLite, tableUserMetadata)
	provider.sqlUpsertUserMetadataPasswordChangedByUsername = fmt.Sprintf(queryFmtUpsertUserMetadataPasswordChangedByUsernameSQLite, tableUserMetadata)
	provider.sqlUpsertUserMetadataDetailsDigestByUsername = fmt.Sprintf(queryFmtUpsertUserMetadataDetailsDigestByUsernameSQLite, tableUserMetadata)
	provider.sqlInsertOAuth2BlacklistedJTI = fmt.Sprintf(queryFmtInsertOAuth2BlacklistedJTISQLite, tableOAuth2BlacklistedJTI)
	provider.sqlInsertOAuth2BlacklistedIssuerJTI = fmt.Sprintf(queryFmtInsertOAuth2BlacklistedIssuerJTISQLite, tableOAuth2BlacklistedIssuerJTI)
	provider.sqlDeleteExpiredOAuth2BlacklistedIssuerJTIs = fmt.Sprintf(queryFmtDeleteExpiredOAuth2BlacklistedIssuerJTIsSQLite, tableOAuth2BlacklistedIssuerJTI)
	provider.sqlInsertOAuth2RequestReplay = fmt.Sprintf(queryFmtInsertOAuth2RequestReplaySQLite, tableOAuth2RequestReplay)
	provider.sqlLockRecoveryCodesByUsername = fmt.Sprintf(queryFmtLockRecoveryCodesByUsernameSQLite, tableRecoveryCodesLock)
	provider.sqlDeleteExpiredOAuth2BlacklistedJTIs = fmt.Sprintf(queryFmtDeleteExpiredOAuth2BlacklistedJTIsSQLite, tableOAuth2BlacklistedJTI)
	provider.sqlDeleteExpiredOAuth2RequestReplays = fmt.Sprintf(queryFmtDeleteExpiredOAuth2RequestReplaysSQLite, tableOAuth2RequestReplay)

	return provider, nil
}

func sqlite3BLOBToTEXTBase64(data []byte) (b64 string) {
	return base64.StdEncoding.EncodeToString(data)
}

func sqlite3TEXTBase64ToBLOB(b64 string) (data []byte, err error) {
	return base64.StdEncoding.DecodeString(b64)
}

func init() {
	sql.Register("sqlite3e", &sqlite3.SQLiteDriver{
		ConnectHook: func(conn *sqlite3.SQLiteConn) (err error) {
			if err = conn.RegisterFunc("BIN2B64", sqlite3BLOBToTEXTBase64, true); err != nil {
				return err
			}

			if err = conn.RegisterFunc("B642BIN", sqlite3TEXTBase64ToBLOB, true); err != nil {
				return err
			}

			return nil
		},
	})
}
