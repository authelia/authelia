// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"database/sql"
	"encoding/base64"
	"fmt"
	"time"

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
	provider.sqlDeleteExpiredOAuth2ConsentSessions = fmt.Sprintf(queryFmtDeleteExpiredOAuth2ConsentSessionsSQLite, tableOAuth2ConsentSession)
	provider.sqlDeleteExpiredOAuth2DeviceCodeSessions = fmt.Sprintf(queryFmtDeleteExpiredOAuth2DeviceCodeSessionsSQLite, tableOAuth2DeviceCodeSession)
	provider.sqlDeleteExpiredOAuth2PushedAuthorizationSessions = fmt.Sprintf(queryFmtDeleteExpiredOAuth2PushedAuthorizationSessionsSQLite, tableOAuth2PARContext)
	provider.sqlDeleteExpiredExternalIdentityLogouts = fmt.Sprintf(queryFmtDeleteExpiredExternalIdentityLogoutsSQLite, tableExternalIdentityLogout)
	provider.sqlDeleteExpiredExternalIdentityEndSessions = fmt.Sprintf(queryFmtDeleteExpiredExternalIdentityLogoutsSQLite, tableExternalIdentityEndSession)

	return provider, nil
}

// DeleteStaleOAuth2ConsentSessions deletes the same consent sessions as the SQLProvider implementation. The session tables
// which reference them don't cascade as foreign keys are not enforced with SQLite, so this explicitly deletes the rows
// which reference them within the same transaction.
func (p *SQLiteProvider) DeleteStaleOAuth2ConsentSessions(ctx context.Context, before, accessIssuedAfter, refreshIssuedAfter time.Time) (deleted int, err error) {
	if ctx, err = p.BeginTX(ctx); err != nil {
		return 0, fmt.Errorf("error beginning transaction to delete stale oauth2 consent sessions: %w", err)
	}

	if deleted, err = p.deleteStaleOAuth2ConsentSessions(ctx, before, accessIssuedAfter, refreshIssuedAfter); err != nil {
		if rerr := p.Rollback(ctx); rerr != nil {
			return 0, fmt.Errorf("error rolling back transaction due to error: %w (rollback error: %w)", err, rerr)
		}

		return 0, err
	}

	if err = p.Commit(ctx); err != nil {
		return 0, fmt.Errorf("error committing transaction to delete stale oauth2 consent sessions: %w", err)
	}

	return deleted, nil
}

func (p *SQLiteProvider) deleteStaleOAuth2ConsentSessions(ctx context.Context, before, accessIssuedAfter, refreshIssuedAfter time.Time) (deleted int, err error) {
	for _, table := range []string{
		tableOAuth2AccessTokenSession,
		tableOAuth2AuthorizeCodeSession,
		tableOAuth2DeviceCodeSession,
		tableOAuth2OpenIDConnectSession,
		tableOAuth2PKCERequestSession,
		tableOAuth2RefreshTokenSession,
	} {
		query := fmt.Sprintf(queryFmtDeleteStaleOAuth2SessionsSQLite, tableOAuth2ConsentSession, tableOAuth2AccessTokenSession, tableOAuth2RefreshTokenSession, table)

		if _, err = p.conn(ctx).ExecContext(ctx, query, before.UTC(), before.UTC(), accessIssuedAfter.UTC(), refreshIssuedAfter.UTC()); err != nil {
			return 0, fmt.Errorf("error deleting the rows of the '%s' table which reference stale oauth2 consent sessions: %w", table, err)
		}
	}

	return p.SQLProvider.DeleteStaleOAuth2ConsentSessions(ctx, before, accessIssuedAfter, refreshIssuedAfter)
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
