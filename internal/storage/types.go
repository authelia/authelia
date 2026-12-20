// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"database/sql"
	"time"

	"github.com/rpadovani/sqlx-v2"
)

// SQLXDB represents a *sqlx.DB allowing for mocks.
type SQLXDB interface {
	SQLXConnection

	Beginx() (tx SQLXTx, err error)
	BeginTxx(ctx context.Context, opts *sql.TxOptions) (tx SQLXTx, err error)

	Ping() (err error)
	Close() (err error)
}

// SQLXTx is a SQLXConnection which represents a transaction.
type SQLXTx interface {
	SQLXConnection

	Commit() (err error)
	Rollback() (err error)
}

// SQLXConnection is a *sqlx.DB or *sqlx.Tx.
type SQLXConnection interface {
	sqlx.Execer
	sqlx.ExecerContext

	sqlx.Preparer
	sqlx.PreparerContext

	sqlx.Queryer
	sqlx.QueryerContext

	sqlx.Ext
	sqlx.ExtContext

	Rebind(query string) (rebound string)

	NamedQuery(query string, arg any) (*sqlx.Rows, error)
	NamedQueryContext(ctx context.Context, query string, arg any) (rows *sqlx.Rows, err error)

	NamedExec(query string, arg any) (result sql.Result, err error)
	NamedExecContext(ctx context.Context, query string, arg any) (result sql.Result, err error)

	Select(dest any, query string, args ...any) (err error)
	SelectContext(ctx context.Context, dest any, query string, args ...any) (err error)

	Get(dest any, query string, args ...any) (err error)
	GetContext(ctx context.Context, dest any, query string, args ...any) (err error)

	MustExec(query string, args ...any) (result sql.Result)
	MustExecContext(ctx context.Context, query string, args ...any) (result sql.Result)

	Preparex(query string) (statement *sqlx.Stmt, err error)
	PreparexContext(ctx context.Context, query string) (statement *sqlx.Stmt, err error)

	PrepareNamed(query string) (statement *sqlx.NamedStmt, err error)
	PrepareNamedContext(ctx context.Context, query string) (statement *sqlx.NamedStmt, err error)
}

// SQLXWrapDB wraps a sqlx.DB so it satisfies the SQLXConnection interface.
type SQLXWrapDB struct {
	*sqlx.DB
}

// Beginx begins a transaction.
func (db *SQLXWrapDB) Beginx() (tx SQLXTx, err error) {
	return db.DB.Beginx()
}

// BeginTxx begins a transaction with the given context and options.
func (db *SQLXWrapDB) BeginTxx(ctx context.Context, opts *sql.TxOptions) (tx SQLXTx, err error) {
	return db.DB.BeginTxx(ctx, opts)
}

// EncryptionChangeKeyFunc handles encryption key changes for a specific table or tables.
type EncryptionChangeKeyFunc func(ctx context.Context, provider *SQLProvider, conn SQLXConnection, init bool, decrypt, encrypt EncryptionAAD, key []byte) (err error)

// EncryptionCheckKeyFunc handles encryption key checking for a specific table or tables.
type EncryptionCheckKeyFunc func(ctx context.Context, provider *SQLProvider, aad EncryptionAAD) (table string, result EncryptionValidationTableResult)

type encOAuth2Session struct {
	ID        int    `db:"id"`
	Signature string `db:"signature"`
	Session   []byte `db:"session_data"`
}

type encWebAuthnCredential struct {
	ID          int    `db:"id"`
	RPID        string `db:"rpid"`
	KID         string `db:"kid"`
	PublicKey   []byte `db:"public_key"`
	Attestation []byte `db:"attestation"`
}

type encCachedData struct {
	ID    int    `db:"id"`
	Name  string `db:"name"`
	Value []byte `db:"value"`
}

type encTOTPConfiguration struct {
	ID       int    `db:"id"`
	Username string `db:"username"`
	Secret   []byte `db:"secret"`
}

type encMobileCredential struct {
	ID               int    `db:"id"`
	DeviceID         string `db:"device_id"`
	ServerPrivateKey []byte `db:"server_private_key"`
}

type encMobileCredentialRegistration struct {
	ID               int    `db:"id"`
	Code             []byte `db:"code"`
	ServerPrivateKey []byte `db:"server_private_key"`

	RegistrationPrivateKey []byte `db:"registration_private_key"`
}

type encOneTimeCode struct {
	ID        int    `db:"id"`
	Signature string `db:"signature"`
	Code      []byte `db:"code"`
}

type encEncryption struct {
	ID    int    `db:"id"`
	Name  string `db:"name"`
	Value []byte `db:"value"`
}

type banExpiresExpired struct {
	Expires sql.NullTime `db:"expires"`
	Expired sql.NullTime `db:"expired"`
	Revoked bool         `db:"revoked"`
}

func (b *banExpiresExpired) Expiration() time.Time {
	if b.Revoked && b.Expired.Valid {
		return b.Expired.Time
	}

	if b.Expires.Valid {
		return b.Expires.Time
	}

	return time.Unix(0, 0)
}

// EncryptionValidationResult contains information about the success of a schema encryption validation.
type EncryptionValidationResult struct {
	InvalidCheckValue bool
	Tables            map[string]EncryptionValidationTableResult
}

// Success returns true if no validation errors occurred.
func (r EncryptionValidationResult) Success() bool {
	if r.InvalidCheckValue {
		return false
	}

	for _, table := range r.Tables {
		if table.Invalid != 0 || table.Error != nil {
			return false
		}
	}

	return true
}

// Checked returns true the validation completed all phases even if there were errors.
func (r EncryptionValidationResult) Checked() bool {
	for _, table := range r.Tables {
		if table.Error != nil {
			return false
		}
	}

	return true
}

// EncryptionValidationTableResult contains information about the success of a table schema encryption validation.
type EncryptionValidationTableResult struct {
	Error   error
	Total   int
	Invalid int
}

// ResultDescriptor returns a string representing the result.
func (r EncryptionValidationTableResult) ResultDescriptor() string {
	if r.Total == 0 {
		return na
	}

	if r.Error != nil || r.Invalid != 0 {
		return "FAILURE"
	}

	return "SUCCESS"
}

// AuthLogStats contains information about the authentication_logs table.
type AuthLogStats struct {
	Total        int64        `db:"total"`
	SuccessCount int64        `db:"success_count"`
	FailureCount int64        `db:"failure_count"`
	BannedCount  int64        `db:"banned_count"`
	Oldest       sql.NullTime `db:"-"`
	Newest       sql.NullTime `db:"-"`
}

// DeleteAuthLogStats contains the count and ID range of authentication_logs records eligible for pruning.
type DeleteAuthLogStats struct {
	TotalCount int64 `db:"total"`
	MinID      int64 `db:"min"`
	MaxID      int64 `db:"max"`
}

// DeleteAuthLogResults contains the outcome and timing metrics of an authentication_logs prune operation.
type DeleteAuthLogResults struct {
	TotalBatches     int
	TotalDeleted     int64
	TotalTime        time.Duration
	AverageTime      time.Duration
	RecordsPerSecond int
}

// OAuth2SessionType represents the potential OAuth 2.0 session types.
type OAuth2SessionType int

// Representation of specific OAuth 2.0 session types.
const (
	OAuth2SessionTypeAccessToken OAuth2SessionType = iota
	OAuth2SessionTypeAuthorizeCode
	OAuth2SessionTypeDeviceAuthorizeCode
	OAuth2SessionTypeOpenIDConnect
	OAuth2SessionTypePAR
	OAuth2SessionTypePKCEChallenge
	OAuth2SessionTypeRefreshToken
)

// String returns a string representation of this OAuth2SessionType.
func (s OAuth2SessionType) String() string {
	switch s {
	case OAuth2SessionTypeAccessToken:
		return "access token"
	case OAuth2SessionTypeAuthorizeCode:
		return "authorization code"
	case OAuth2SessionTypeDeviceAuthorizeCode:
		return "device code"
	case OAuth2SessionTypeOpenIDConnect:
		return "openid connect"
	case OAuth2SessionTypePAR:
		return "pushed authorization request context"
	case OAuth2SessionTypePKCEChallenge:
		return "pkce challenge"
	case OAuth2SessionTypeRefreshToken:
		return "refresh token"
	default:
		return "invalid"
	}
}

// AAD returns the additional authenticated data for this session type.
func (s OAuth2SessionType) AAD() string {
	switch s {
	case OAuth2SessionTypePAR:
		return tableAADPushedAuthorizationRequestSession
	default:
		return s.Table()
	}
}

// Table returns the table name for this session type.
func (s OAuth2SessionType) Table() string {
	switch s {
	case OAuth2SessionTypeAccessToken:
		return tableOAuth2AccessTokenSession
	case OAuth2SessionTypeAuthorizeCode:
		return tableOAuth2AuthorizeCodeSession
	case OAuth2SessionTypeDeviceAuthorizeCode:
		return tableOAuth2DeviceCodeSession
	case OAuth2SessionTypeOpenIDConnect:
		return tableOAuth2OpenIDConnectSession
	case OAuth2SessionTypePAR:
		return tableOAuth2PARContext
	case OAuth2SessionTypePKCEChallenge:
		return tableOAuth2PKCERequestSession
	case OAuth2SessionTypeRefreshToken:
		return tableOAuth2RefreshTokenSession
	default:
		return ""
	}
}

type sessionRow struct {
	Signature  string    `db:"signature"`
	Expiration time.Time `db:"expiration"`
	Data       []byte    `db:"data"`
}

func (r sessionRow) ttl(now time.Time) time.Duration {
	return r.Expiration.Sub(now)
}
