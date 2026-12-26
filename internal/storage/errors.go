// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"errors"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/mattn/go-sqlite3"
)

var (
	// ErrNoAuthenticationLogs error thrown when no matching authentication logs have been found in DB.
	ErrNoAuthenticationLogs = errors.New("no matching authentication logs found")

	// ErrNoCurrentBans is an error which indicates no bans were found.
	ErrNoCurrentBans = errors.New("no current bans found")

	// ErrNoTOTPConfiguration error thrown when no TOTP configuration has been found in DB.
	ErrNoTOTPConfiguration = errors.New("no TOTP configuration for user")

	// ErrNoWebAuthnCredential error thrown when no WebAuthn credential handle has been found in DB.
	ErrNoWebAuthnCredential = errors.New("no WebAuthn credential found")

	// ErrNoDuoDevice error thrown when no Duo device and method has been found in DB.
	ErrNoDuoDevice = errors.New("no Duo device and method saved")

	// ErrRecoveryCodeNotActive is returned when a recovery code could not be consumed because it has already been
	// consumed or revoked.
	ErrRecoveryCodeNotActive = errors.New("recovery code is not active")

	// ErrNoExternalIdentityLink error thrown when no external identity link has been found in the database.
	ErrNoExternalIdentityLink = errors.New("no external identity link found")

	// ErrExternalIdentityLinkSignatureInvalid error thrown when an external identity link has been found in the database
	// but its signature is not valid, which indicates the link was not written by Authelia with the current key.
	ErrExternalIdentityLinkSignatureInvalid = errors.New("the external identity link signature is not valid")

	// ErrNoAvailableMigrations is returned when no available migrations can be found.
	ErrNoAvailableMigrations = errors.New("no available migrations")

	// ErrMigrateCurrentVersionSameAsTarget is returned when the target version is the same as the current.
	ErrMigrateCurrentVersionSameAsTarget = errors.New("current version is same as migration target, no action being taken")

	// ErrSchemaAlreadyUpToDate is returned when the schema is already up to date.
	ErrSchemaAlreadyUpToDate = errors.New("schema already up to date")

	// ErrNoMigrationsFound is returned when no migrations were found.
	ErrNoMigrationsFound = errors.New("no schema migrations found")

	// ErrSchemaEncryptionVersionUnsupported is returned when the schema is checked if the encryption key is valid for
	// the database but the schema doesn't support encryption.
	ErrSchemaEncryptionVersionUnsupported = errors.New("schema version doesn't support encryption")

	// ErrSchemaEncryptionInvalidKey is returned when the schema is checked if the encryption key is valid for
	// the database but the key doesn't appear to be valid.
	ErrSchemaEncryptionInvalidKey = errors.New("the configured encryption key does not appear to be valid for this database which may occur if the encryption key was changed in the configuration without using the cli to change it in the database")

	// ErrOAuth2SessionEnded is returned when the OpenID Connect session a client is recorded as participating in has
	// already ended.
	ErrOAuth2SessionEnded = errors.New("the openid connect session has ended")

	// ErrNoRowsAffected is returned when a query which should affect rows affects none.
	ErrNoRowsAffected = errors.New("no rows affected")

	// ErrMultipleRowsAffected is returned when a query which should affect a single row affects several.
	ErrMultipleRowsAffected = errors.New("multiple rows affected")
)

// Error formats for the storage provider.
const (
	ErrFmtMigrateUpTargetLessThanCurrent      = "schema up migration target version %d is less then the current version %d"
	ErrFmtMigrateUpTargetGreaterThanLatest    = "schema up migration target version %d is greater then the latest version %d which indicates it doesn't exist"
	ErrFmtMigrateDownTargetGreaterThanCurrent = "schema down migration target version %d is greater than the current version %d"
	ErrFmtMigrateDownTargetLessThanMinimum    = "schema down migration target version %d is less than the minimum version"
	ErrFmtMigrateAlreadyOnTargetVersion       = "schema migration target version %d is the same current version %d"
)

const (
	errFmtFailedMigration                     = "schema migration %d (%s) failed: %w"
	errFmtSchemaCurrentGreaterThanLatestKnown = "current schema version is greater than the latest known schema " +
		"version, you must downgrade to schema version %d before you can use this version of Authelia"
)

const (
	logFmtMigrationFromTo   = "Storage schema migration from %s to %s is being attempted"
	logFmtMigrationComplete = "Storage schema migration from %s to %s is complete"
	logFmtErrClosingConn    = "Error occurred closing SQL connection: %v"

	logFmtEncryptionChangeKeyTableComplete = "Finished re-encrypting %d row(s) in table '%s'"
)

const (
	errFmtMigrationPre1                 = "schema migration %s pre1 is no longer supported: you must use an older version of authelia to perform this migration: %s"
	errFmtMigrationPre1SuggestedVersion = "the suggested authelia version is 4.37.2"
)

// IsSerializationFailure returns true when the error indicates the database could not guarantee the serializable
// execution of a transaction, which covers SQLite lock contention, MySQL deadlocks and lock wait timeouts,
// MariaDB rows changed since the transaction snapshot, and PostgreSQL serialization failures and deadlocks. Operations
// which fail this way have not been applied and may succeed if they are attempted again.
func IsSerializationFailure(err error) (failure bool) {
	if err == nil {
		return false
	}

	var (
		errSQLite   sqlite3.Error
		errMySQL    *mysql.MySQLError
		errPostgres *pgconn.PgError
	)

	switch {
	case errors.As(err, &errSQLite):
		return errSQLite.Code == sqlite3.ErrBusy || errSQLite.Code == sqlite3.ErrLocked
	case errors.As(err, &errMySQL):
		return errMySQL.Number == codeMySQLLockDeadlock || errMySQL.Number == codeMySQLLockWaitTimeout || errMySQL.Number == codeMySQLRecordChanged
	case errors.As(err, &errPostgres):
		return errPostgres.Code == codePostgresSerializationFailure || errPostgres.Code == codePostgresDeadlockDetected
	default:
		return false
	}
}

// IsUniqueConstraintViolation returns true when the error indicates a statement was rejected because it would have
// duplicated a value in a column or set of columns with a unique constraint, which is what a concurrent insert of the
// same row fails with. The statement has not been applied, and the row which it conflicted with exists.
func IsUniqueConstraintViolation(err error) (violation bool) {
	if err == nil {
		return false
	}

	var (
		errSQLite   sqlite3.Error
		errMySQL    *mysql.MySQLError
		errPostgres *pgconn.PgError
	)

	switch {
	case errors.As(err, &errSQLite):
		return errSQLite.ExtendedCode == sqlite3.ErrConstraintUnique
	case errors.As(err, &errMySQL):
		return errMySQL.Number == codeMySQLDuplicateEntry
	case errors.As(err, &errPostgres):
		return errPostgres.Code == codePostgresUniqueViolation
	default:
		return false
	}
}

// IsUniqueViolation returns true when the error indicates a statement was rejected because it would have violated a
// unique or primary key constraint.
func IsUniqueViolation(err error) (violation bool) {
	if err == nil {
		return false
	}

	var (
		errSQLite   sqlite3.Error
		errMySQL    *mysql.MySQLError
		errPostgres *pgconn.PgError
	)

	switch {
	case errors.As(err, &errSQLite):
		return errSQLite.ExtendedCode == sqlite3.ErrConstraintUnique || errSQLite.ExtendedCode == sqlite3.ErrConstraintPrimaryKey
	case errors.As(err, &errMySQL):
		return errMySQL.Number == codeMySQLDuplicateEntry
	case errors.As(err, &errPostgres):
		return errPostgres.Code == codePostgresUniqueViolation
	default:
		return false
	}
}
