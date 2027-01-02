// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package embed

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/random"
)

func TestContext(t *testing.T) {
	ctx := &ctxEmbed{}

	assert.Nil(t, ctx.GetConfiguration())
	assert.Nil(t, ctx.GetLogger())

	providers := ctx.GetProviders()

	assert.Nil(t, providers.StorageProvider)
	assert.Nil(t, providers.Notifier)
	assert.Nil(t, providers.UserProvider)
	assert.Nil(t, providers.Session)
	assert.Nil(t, providers.WebAuthnMetaData)
	assert.Nil(t, providers.Metrics)
	assert.Nil(t, providers.Templates)
	assert.Nil(t, providers.Random)
	assert.Nil(t, providers.OpenIDConnect)
	assert.Nil(t, providers.UserAttributeResolver)
	assert.Nil(t, providers.Authorizer)
	assert.Nil(t, providers.NTP)
	assert.Nil(t, providers.TOTP)
}

func TestContextWithValues(t *testing.T) {
	ctx := &ctxEmbed{
		Configuration: &Configuration{},
		Logger:        logrus.NewEntry(logging.Logger()),
	}

	assert.NotNil(t, ctx.GetConfiguration())
	assert.NotNil(t, ctx.GetLogger())
}

func TestNewShouldErrorWhenNoPathsProvided(t *testing.T) {
	ctx, val, err := New(nil, nil, nil)
	assert.Nil(t, ctx)
	assert.Nil(t, val)
	assert.EqualError(t, err, "no paths provided")
}

func TestNewShouldErrorWhenFilterIsInvalid(t *testing.T) {
	ctx, val, err := New([]string{"../../internal/configuration/test_resources/config.yml"}, []string{"abc"}, nil)
	assert.Nil(t, ctx)
	assert.Nil(t, val)
	assert.EqualError(t, err, "error occurred loading filters: invalid filter named 'abc'")
}

func TestNewShouldErrorWhenConfigurationIsInvalid(t *testing.T) {
	ctx, val, err := New([]string{"../../internal/configuration/test_resources/config.webauthn.yml"}, nil, nil)
	assert.Nil(t, ctx)
	require.NotNil(t, val)
	assert.EqualError(t, err, "configuration validation errors")
	assert.True(t, val.HasErrors())
}

func TestNewShouldErrorWhenConfigurationFileIsMissing(t *testing.T) {
	ctx, val, err := New([]string{filepath.Join(t.TempDir(), "missing.yml")}, nil, nil)
	assert.Nil(t, ctx)
	require.NotNil(t, val)
	assert.EqualError(t, err, "configuration validation errors")
	assert.True(t, val.HasErrors())
}

func TestNewShouldErrorWhenProvidersAreInvalid(t *testing.T) {
	templates := t.TempDir()

	// An unparsable template override causes the templates provider to fail, which surfaces as a provider error.
	require.NoError(t, os.WriteFile(filepath.Join(templates, templatesNameEmailEvent+".txt"), []byte("{{ .Broken"), 0o600))

	path := writeTestConfig(t, filepath.Join(t.TempDir(), "db.sqlite3"), templates)

	ctx, val, err := New([]string{path}, nil, nil)
	assert.Nil(t, ctx)
	require.NotNil(t, val)
	assert.EqualError(t, err, "provider validation errors")
	assert.True(t, val.HasErrors())
}

func TestNewShouldReturnContext(t *testing.T) {
	path := writeTestConfig(t, filepath.Join(t.TempDir(), "db.sqlite3"), "")

	ctx, val, err := New([]string{path}, nil, nil)
	require.NoError(t, err)
	assert.Nil(t, val)
	require.NotNil(t, ctx)

	assert.NotNil(t, ctx.GetConfiguration())
	assert.NotNil(t, ctx.GetLogger())
	assert.NotNil(t, ctx.GetProviders().StorageProvider)
	assert.Equal(t, []string{path}, ctx.GetConfigurationPaths())
}

const templatesNameEmailEvent = "Event"

func writeTestConfig(t *testing.T, dbPath, templatePath string) string {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "configuration.yml")

	config := fmt.Sprintf(`
authentication_backend:
  file:
    path: %[1]s/users.yml
identity_validation:
  reset_password:
    jwt_secret: abcdefghijklmnopqrstuvwxyz
access_control:
  default_policy: one_factor
session:
  secret: abcdefghijklmnopqrstuvwxyz
  cookies:
    - domain: example.com
      authelia_url: https://auth.example.com
storage:
  encryption_key: abcdefghijklmnopqrstuvwxyz
  local:
    path: %[2]s
notifier:
  template_path: '%[3]s'
  filesystem:
    filename: %[1]s/notifications.txt
`, dir, dbPath, templatePath)

	require.NoError(t, os.WriteFile(path, []byte(config), 0o600))

	return path
}

func TestContextAccessors(t *testing.T) {
	ctx := &ctxEmbed{ConfigurationPaths: []string{"a.yml", "b.yml"}}

	assert.Equal(t, []string{"a.yml", "b.yml"}, ctx.GetConfigurationPaths())
	assert.Nil(t, ctx.RemoteIP())
}

func TestContextGetClockAndRandomCreateDefaults(t *testing.T) {
	ctx := &ctxEmbed{}

	assert.Nil(t, ctx.Providers.Clock)
	assert.Nil(t, ctx.Providers.Random)

	clk := ctx.GetClock()
	require.NotNil(t, clk)
	assert.Same(t, clk, ctx.GetClock(), "the clock should be retained after first creation")

	rnd := ctx.GetRandom()
	require.NotNil(t, rnd)
	assert.Same(t, rnd, ctx.GetRandom(), "the random should be retained after first creation")
}

func TestContextGetClockAndRandomReturnExistingProviders(t *testing.T) {
	clk := clock.New()
	rnd := random.New()

	ctx := &ctxEmbed{Providers: Providers{Clock: clk, Random: rnd}}

	assert.Same(t, clk, ctx.GetClock())
	assert.Same(t, rnd, ctx.GetRandom())
}

func TestContextSetProviders(t *testing.T) {
	ctx := &ctxEmbed{}

	ctx.SetProviders(middlewares.Providers{Clock: clock.New()})

	assert.NotNil(t, ctx.GetProviders().Clock)
	assert.NotNil(t, ctx.Providers.Clock)
}
