// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"crypto/tls"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestNewMySQLProvider(t *testing.T) {
	standardAddress, err := schema.NewAddress("tcp://mysql")
	require.NoError(t, err)

	testCases := []struct {
		name string
		have *schema.Configuration
	}{
		{
			"ShouldHandleBasic",
			&schema.Configuration{
				Storage: schema.Storage{
					EncryptionKey: "testing-key-only",
					MySQL: &schema.StorageMySQL{
						StorageSQL: schema.StorageSQL{
							Address:  &schema.AddressTCP{Address: *standardAddress},
							Database: "authelia",
						},
					},
				},
			},
		},
		{
			"ShouldHandleTLS",
			&schema.Configuration{
				Storage: schema.Storage{
					EncryptionKey: "testing-key-only",
					MySQL: &schema.StorageMySQL{
						StorageSQL: schema.StorageSQL{
							Address:  &schema.AddressTCP{Address: *standardAddress},
							Database: "authelia",
							TLS: &schema.TLS{
								MinimumVersion: schema.TLSVersion{Value: tls.VersionTLS12},
								MaximumVersion: schema.TLSVersion{Value: tls.VersionTLS13},
								SkipVerify:     false,
								ServerName:     "mysql",
							},
						},
					},
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider, err := NewMySQLProvider(tc.have, nil)

			require.NoError(t, err)
			assert.NotNil(t, provider)
		})
	}
}

func TestDSNMySQLShouldNotReportFoundRows(t *testing.T) {
	address, err := schema.NewAddress("tcp://mysql")
	require.NoError(t, err)

	config, err := mysql.ParseDSN(dsnMySQL(&schema.StorageMySQL{
		StorageSQL: schema.StorageSQL{
			Address:  &schema.AddressTCP{Address: *address},
			Database: "authelia",
		},
	}, nil))
	require.NoError(t, err)

	assert.False(t, config.ClientFoundRows)
}

func TestNewMySQLProviderLocksRefreshTokenSessionInTransaction(t *testing.T) {
	address, err := schema.NewAddress("tcp://mysql:3306")
	require.NoError(t, err)

	provider, err := NewMySQLProvider(&schema.Configuration{
		Storage: schema.Storage{
			EncryptionKey: "authelia-test-key-not-a-secret-authelia-test-key-not-a-secret",
			MySQL:         &schema.StorageMySQL{StorageSQL: schema.StorageSQL{Address: &schema.AddressTCP{Address: *address}}},
		},
	}, nil)
	require.NoError(t, err)

	assert.Contains(t, provider.sqlSelectOAuth2RefreshTokenSessionTX, "FOR UPDATE")
	assert.Contains(t, provider.sqlSelectOAuth2RefreshTokenSessionState, "FOR UPDATE")
	assert.NotContains(t, provider.sqlSelectOAuth2RefreshTokenSession, "FOR UPDATE")
}
