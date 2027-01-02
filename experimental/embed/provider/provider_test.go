// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/notification"
	"github.com/authelia/authelia/v4/internal/session"
)

func newTestConfig(t *testing.T) *schema.Configuration {
	t.Helper()

	config := &schema.Configuration{}

	config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{Path: t.TempDir() + "/users.yml"}
	config.Notifier.FileSystem = &schema.NotifierFileSystem{Filename: t.TempDir() + "/notifications.txt"}
	config.Storage.Local = &schema.StorageLocal{Path: t.TempDir() + "/db.sqlite3"}
	config.Storage.EncryptionKey = "abc"
	config.Session.Secret = "abc"

	return config
}

func TestNewAuthentication(t *testing.T) {
	config := newTestConfig(t)

	assert.NotNil(t, NewAuthenticationFile(config))
	assert.NotNil(t, NewAuthenticationLDAP(&schema.Configuration{AuthenticationBackend: schema.AuthenticationBackend{LDAP: &schema.AuthenticationBackendLDAP{}}}, nil))
}

func TestNewNotificationSMTP(t *testing.T) {
	config := newTestConfig(t)
	config.Notifier.SMTP = &schema.NotifierSMTP{Address: &schema.AddressSMTP{}}

	assert.NotNil(t, NewNotificationSMTP(config, nil))
}

func TestNewNotificationFile(t *testing.T) {
	config := newTestConfig(t)

	notifier := NewNotificationFile(config, nil)

	require.NotNil(t, notifier)
	assert.IsType(t, &notification.FileNotifier{}, notifier)
}

func TestNewStorage(t *testing.T) {
	config := newTestConfig(t)

	storage, err := NewStorageSQLite(config)
	require.NoError(t, err)
	assert.NotNil(t, storage)
}

func TestNewStorageMySQLAndPostgreSQL(t *testing.T) {
	config := newTestConfig(t)

	config.Storage.MySQL = &schema.StorageMySQL{Address: &schema.AddressTCP{}}

	mysql, err := NewStorageMySQL(config, nil)
	require.NoError(t, err)
	assert.NotNil(t, mysql)

	config.Storage.PostgreSQL = &schema.StoragePostgreSQL{Address: &schema.AddressTCP{}}

	postgres, err := NewStoragePostgreSQL(config, nil)
	require.NoError(t, err)
	assert.NotNil(t, postgres)
}

func TestNewGeneral(t *testing.T) {
	config := newTestConfig(t)

	assert.NotNil(t, NewClock())
	assert.NotNil(t, NewRandom())
	assert.NotNil(t, NewMetrics())
	assert.NotNil(t, NewAuthorizer(config))
	assert.NotNil(t, NewRegulator(config, nil, NewClock()))
	assert.NotNil(t, NewNTP(config))
	assert.NotNil(t, NewTOTP(config))
	assert.NotNil(t, NewPasswordPolicy(config))
	assert.NotNil(t, NewUserAttributeResolver(config))

	templates, err := NewTemplates(config)
	assert.NoError(t, err)
	assert.NotNil(t, templates)

	sessionProvider, err := NewSession(config, session.HMACKeys{}, NewClock(), NewRandom(), nil)
	assert.Error(t, err)
	assert.Nil(t, sessionProvider)

	metadata, err := NewMetaDataService(config, nil)
	assert.NoError(t, err)
	assert.Nil(t, metadata)
}

func TestNewOpenIDConnectReturnsNilWithoutOIDC(t *testing.T) {
	assert.Nil(t, NewOpenIDConnect(newTestConfig(t), nil, nil))
}

func TestNewProvidesProviders(t *testing.T) {
	config := newTestConfig(t)

	providers, _, errs := New(config, nil)
	assert.Empty(t, errs)
	assert.NotNil(t, providers.StorageProvider)
	assert.NotNil(t, providers.Authorizer)
}
