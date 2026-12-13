// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"crypto/sha256"

	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/utils"
)

const ProviderMySQL = providerMySQL

var CtxKeyConnection = ctxKeyConnection

var CtxKeyTransaction = ctxKeyTransaction

func NewSQLProviderForTesting(db SQLXDB) *SQLProvider {
	key, err := utils.DeriveCryptographicKey([]byte("test-encryption-key"), hkdfKeyInfo, sha256.New)
	if err != nil {
		panic(err)
	}

	return &SQLProvider{
		db:   db,
		name: providerSQLite,
		log:  logging.Logger(),
		keys: SQLProviderKeys{
			encryption:               key,
			externalIdentityLinkHMAC: []byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
		},
		aad: aadRow,
	}
}

func NewSQLProviderForTestingWithKey(db SQLXDB, key []byte) *SQLProvider {
	return &SQLProvider{
		db:   db,
		name: providerSQLite,
		log:  logging.Logger(),
		keys: SQLProviderKeys{
			encryption:               key,
			externalIdentityLinkHMAC: []byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
		},
		aad: aadRow,
	}
}

func NewSQLProviderForTestingWithName(db SQLXDB, name string) *SQLProvider {
	p := NewSQLProviderForTesting(db)

	p.name = name
	p.sqlInsertMigration = "INSERT INTO migrations"

	return p
}

func (p *SQLProvider) Conn(ctx context.Context) SQLXConnection {
	return p.conn(ctx)
}

func (p *SQLProvider) SchemaMigrateApply(ctx context.Context, conn SQLXConnection, migration model.SchemaMigration, prior, target int) error {
	return p.schemaMigrateApply(ctx, conn, migration, prior, target)
}

func (p *SQLProvider) Encrypt(clearText, aad []byte) ([]byte, error) {
	return utils.Encrypt(clearText, aad, p.keys.encryption)
}
