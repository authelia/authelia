// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"crypto/x509"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/utils"
)

// MySQLProvider is a MySQL provider.
type MySQLProvider struct {
	SQLProvider
}

// NewMySQLProvider a MySQL provider.
func NewMySQLProvider(config *schema.Configuration, caCertPool *x509.CertPool) (provider *MySQLProvider, err error) {
	var sqlProvider SQLProvider

	if sqlProvider, err = NewSQLProvider(config, providerMySQL, providerMySQL, dsnMySQL(config.Storage.MySQL, caCertPool)); err != nil {
		return nil, err
	}

	provider = &MySQLProvider{
		SQLProvider: sqlProvider,
	}

	// All providers have differing SELECT existing table statements.
	provider.sqlSelectExistingTables = queryMySQLSelectExistingTables

	provider.sqlFmtRenameTable = queryFmtMySQLRenameTable

	// MySQL doesn't support a conditional ON CONFLICT operation but has an ON DUPLICATE KEY operation instead.
	provider.sqlUpsertOAuth2DPoPProof = fmt.Sprintf(queryFmtUpsertOAuth2DPoPProofMySQL, tableOAuth2DPoPProof)

	// A locking read is required as a consistent read in a REPEATABLE READ transaction may not observe the state a
	// concurrent rotation of the refresh token committed.
	provider.sqlSelectOAuth2RefreshTokenSessionState = fmt.Sprintf(queryFmtSelectOAuth2RefreshTokenSessionStateForUpdate, tableOAuth2RefreshTokenSession)

	// The session is read before the state in the transaction which rotates the refresh token. MariaDB rejects a locking
	// read of a row which changed since the transaction took its snapshot (innodb_snapshot_isolation, on by default since
	// 11.6.2), so the first read must lock the row as well rather than take that snapshot before waiting for the lock.
	provider.sqlSelectOAuth2RefreshTokenSessionTX = fmt.Sprintf(queryFmtSelectOAuth2RefreshTokenSessionForUpdate, tableOAuth2RefreshTokenSession)

	return provider, nil
}

func dsnMySQL(config *schema.StorageMySQL, caCertPool *x509.CertPool) (dataSourceName string) {
	dsnConfig := mysql.NewConfig()

	dsnConfig.Net = config.Address.Network()
	dsnConfig.Addr = config.Address.NetworkAddress()

	if config.TLS != nil {
		dsnConfig.TLSConfig = fmt.Sprintf("authelia-%s-storage", utils.Version())

		_ = mysql.RegisterTLSConfig(dsnConfig.TLSConfig, utils.NewTLSConfig(config.TLS, caCertPool))
	}

	dsnConfig.DBName = config.Database
	dsnConfig.User = config.Username
	dsnConfig.Passwd = config.Password
	dsnConfig.Timeout = config.Timeout
	dsnConfig.MultiStatements = true
	dsnConfig.ParseTime = true
	dsnConfig.RejectReadOnly = true
	dsnConfig.Loc = time.Local
	dsnConfig.Collation = "utf8mb4_unicode_520_ci"
	dsnConfig.ConnectionAttributes = fmt.Sprintf("program_name:authelia,program_version:%s", strings.ReplaceAll(utils.Version(), ",", ""))

	return dsnConfig.FormatDSN()
}
