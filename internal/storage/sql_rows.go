// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"database/sql"

	"github.com/rpadovani/sqlx-v2"

	"github.com/authelia/authelia/v4/internal/model"
)

// ConsentPreConfigRows holds and helps with retrieving multiple model.OAuth2ConsentSession rows.
type ConsentPreConfigRows struct {
	rows *sqlx.Rows
}

// NewConsentPreConfigRows returns a *ConsentPreConfigRows for the given *sqlx.Rows. It exists so consumers outside of
// this package, notably test doubles of the Provider, can produce a value which iterates like the real thing.
func NewConsentPreConfigRows(rows *sqlx.Rows) *ConsentPreConfigRows {
	return &ConsentPreConfigRows{rows: rows}
}

// Next is the row iterator.
func (r *ConsentPreConfigRows) Next() bool {
	if r.rows == nil {
		return false
	}

	return r.rows.Next()
}

// Close the rows.
func (r *ConsentPreConfigRows) Close() (err error) {
	if r.rows == nil {
		return nil
	}

	return r.rows.Close()
}

// Err returns the error, if any, encountered while iterating the rows. It must be checked once Next returns false as
// Next also returns false when the iteration fails.
func (r *ConsentPreConfigRows) Err() (err error) {
	if r.rows == nil {
		return nil
	}

	return r.rows.Err()
}

// Get returns the *model.OAuth2ConsentSession or scan error.
func (r *ConsentPreConfigRows) Get() (config *model.OAuth2ConsentPreConfig, err error) {
	if r.rows == nil {
		return nil, sql.ErrNoRows
	}

	config = &model.OAuth2ConsentPreConfig{}

	if err = r.rows.StructScan(config); err != nil {
		return nil, err
	}

	return config, nil
}
