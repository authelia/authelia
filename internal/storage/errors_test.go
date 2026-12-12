// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"errors"
	"fmt"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
)

func TestIsSerializationFailure(t *testing.T) {
	testCases := []struct {
		name     string
		err      error
		expected bool
	}{
		{name: "ShouldNotMatchNil", err: nil, expected: false},
		{name: "ShouldNotMatchGeneric", err: errors.New("some error"), expected: false},
		{name: "ShouldMatchSQLiteBusy", err: sqlite3.Error{Code: sqlite3.ErrBusy}, expected: true},
		{name: "ShouldMatchSQLiteLocked", err: sqlite3.Error{Code: sqlite3.ErrLocked}, expected: true},
		{name: "ShouldMatchSQLiteBusyWrapped", err: fmt.Errorf("error revoking oauth2 refresh token session: %w", sqlite3.Error{Code: sqlite3.ErrBusy}), expected: true},
		{name: "ShouldNotMatchSQLiteConstraint", err: sqlite3.Error{Code: sqlite3.ErrConstraint}, expected: false},
		{name: "ShouldMatchMySQLDeadlock", err: &mysql.MySQLError{Number: codeMySQLLockDeadlock}, expected: true},
		{name: "ShouldMatchMySQLLockWaitTimeout", err: &mysql.MySQLError{Number: codeMySQLLockWaitTimeout}, expected: true},
		{name: "ShouldMatchMySQLDeadlockWrapped", err: fmt.Errorf("error inserting oauth2 access token session: %w", &mysql.MySQLError{Number: codeMySQLLockDeadlock}), expected: true},
		{name: "ShouldMatchMariaDBRecordChanged", err: &mysql.MySQLError{Number: codeMySQLRecordChanged}, expected: true},
		{name: "ShouldMatchMariaDBRecordChangedWrapped", err: fmt.Errorf("error selecting oauth2 refresh token session state: %w", &mysql.MySQLError{Number: codeMySQLRecordChanged}), expected: true},
		{name: "ShouldNotMatchMySQLDuplicateEntry", err: &mysql.MySQLError{Number: 1062}, expected: false},
		{name: "ShouldMatchPostgresSerializationFailure", err: &pgconn.PgError{Code: codePostgresSerializationFailure}, expected: true},
		{name: "ShouldMatchPostgresDeadlockDetected", err: &pgconn.PgError{Code: codePostgresDeadlockDetected}, expected: true},
		{name: "ShouldMatchPostgresSerializationFailureWrapped", err: fmt.Errorf("error inserting oauth2 access token session: %w", &pgconn.PgError{Code: codePostgresSerializationFailure}), expected: true},
		{name: "ShouldNotMatchPostgresUniqueViolation", err: &pgconn.PgError{Code: "23505"}, expected: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, IsSerializationFailure(tc.err))
		})
	}
}

func TestIsUniqueConstraintViolation(t *testing.T) {
	testCases := []struct {
		name     string
		err      error
		expected bool
	}{
		{name: "ShouldNotMatchNil", err: nil, expected: false},
		{name: "ShouldNotMatchGeneric", err: errors.New("some error"), expected: false},
		{name: "ShouldMatchSQLiteUnique", err: sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintUnique}, expected: true},
		{name: "ShouldMatchSQLiteUniqueWrapped", err: fmt.Errorf("error inserting user opaque id: %w", sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintUnique}), expected: true},
		{name: "ShouldNotMatchSQLiteNotNull", err: sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintNotNull}, expected: false},
		{name: "ShouldNotMatchSQLiteBusy", err: sqlite3.Error{Code: sqlite3.ErrBusy}, expected: false},
		{name: "ShouldMatchMySQLDuplicateEntry", err: &mysql.MySQLError{Number: codeMySQLDuplicateEntry}, expected: true},
		{name: "ShouldMatchMySQLDuplicateEntryWrapped", err: fmt.Errorf("error inserting user opaque id: %w", &mysql.MySQLError{Number: codeMySQLDuplicateEntry}), expected: true},
		{name: "ShouldNotMatchMySQLDeadlock", err: &mysql.MySQLError{Number: codeMySQLLockDeadlock}, expected: false},
		{name: "ShouldMatchPostgresUniqueViolation", err: &pgconn.PgError{Code: codePostgresUniqueViolation}, expected: true},
		{name: "ShouldMatchPostgresUniqueViolationWrapped", err: fmt.Errorf("error inserting user opaque id: %w", &pgconn.PgError{Code: codePostgresUniqueViolation}), expected: true},
		{name: "ShouldNotMatchPostgresSerializationFailure", err: &pgconn.PgError{Code: codePostgresSerializationFailure}, expected: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, IsUniqueConstraintViolation(tc.err))
		})
	}
}

func TestIsUniqueViolation(t *testing.T) {
	testCases := []struct {
		name     string
		err      error
		expected bool
	}{
		{name: "ShouldNotMatchNil", err: nil, expected: false},
		{name: "ShouldNotMatchGeneric", err: errors.New("some error"), expected: false},
		{name: "ShouldMatchSQLiteUnique", err: sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintUnique}, expected: true},
		{name: "ShouldMatchSQLitePrimaryKey", err: sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintPrimaryKey}, expected: true},
		{name: "ShouldMatchSQLiteUniqueWrapped", err: fmt.Errorf("error upserting session: %w", sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintUnique}), expected: true},
		{name: "ShouldNotMatchSQLiteNotNull", err: sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintNotNull}, expected: false},
		{name: "ShouldNotMatchSQLiteBusy", err: sqlite3.Error{Code: sqlite3.ErrBusy}, expected: false},
		{name: "ShouldMatchMySQLDuplicateEntry", err: &mysql.MySQLError{Number: codeMySQLDuplicateEntry}, expected: true},
		{name: "ShouldMatchMySQLDuplicateEntryWrapped", err: fmt.Errorf("error upserting session: %w", &mysql.MySQLError{Number: codeMySQLDuplicateEntry}), expected: true},
		{name: "ShouldNotMatchMySQLDeadlock", err: &mysql.MySQLError{Number: codeMySQLLockDeadlock}, expected: false},
		{name: "ShouldMatchPostgresUniqueViolation", err: &pgconn.PgError{Code: codePostgresUniqueViolation}, expected: true},
		{name: "ShouldMatchPostgresUniqueViolationWrapped", err: fmt.Errorf("error upserting session: %w", &pgconn.PgError{Code: codePostgresUniqueViolation}), expected: true},
		{name: "ShouldNotMatchPostgresSerializationFailure", err: &pgconn.PgError{Code: codePostgresSerializationFailure}, expected: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, IsUniqueViolation(tc.err))
		})
	}
}
