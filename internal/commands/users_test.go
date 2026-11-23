// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewUsersCmdShouldRegisterSubcommands(t *testing.T) {
	ctx := NewCmdCtx()
	cmd := newUsersCmd(ctx)

	assert.Equal(t, "users", cmd.Use)
	require.NoError(t, cmd.Args(cmd, []string{}))
	require.Error(t, cmd.Args(cmd, []string{"unexpected"}))
	assert.NotNil(t, cmd.PersistentPreRunE)

	expected := []string{"get", "list", "add", "delete", "groups", "schema"}

	names := make([]string, 0, len(cmd.Commands()))

	for _, sub := range cmd.Commands() {
		names = append(names, sub.Name())
	}

	for _, name := range expected {
		assert.Contains(t, names, name)
	}
}

func TestNewUsersGetCmd(t *testing.T) {
	ctx := NewCmdCtx()
	cmd := newUsersGetCmd(ctx)

	assert.Equal(t, "get <username>", cmd.Use)
	assert.NotNil(t, cmd.RunE)
	assert.NotNil(t, cmd.PreRunE)

	flag := cmd.Flags().Lookup(cmdFlagNameFormat)
	require.NotNil(t, flag)
	assert.Equal(t, cmdFlagValueFormatTable, flag.DefValue)
	assert.Equal(t, "", flag.Shorthand)

	assert.NotNil(t, cmd.Flags().Lookup(cmdFlagNameFields))

	require.NoError(t, cmd.Args(cmd, []string{"john"}))
	require.Error(t, cmd.Args(cmd, []string{}))
	require.Error(t, cmd.Args(cmd, []string{"john", "extra"}))
}

func TestNewUsersListCmd(t *testing.T) {
	ctx := NewCmdCtx()
	cmd := newUsersListCmd(ctx)

	assert.Equal(t, "list", cmd.Use)
	assert.NotNil(t, cmd.RunE)
	assert.NotNil(t, cmd.PreRunE)

	flag := cmd.Flags().Lookup(cmdFlagNameFormat)
	require.NotNil(t, flag)
	assert.Equal(t, cmdFlagValueFormatTable, flag.DefValue)
	assert.Equal(t, "", flag.Shorthand)

	require.NoError(t, cmd.Args(cmd, []string{}))
	require.Error(t, cmd.Args(cmd, []string{"unexpected"}))
}

func TestNewUsersAddCmd(t *testing.T) {
	ctx := NewCmdCtx()
	cmd := newUsersAddCmd(ctx)

	assert.Equal(t, "add", cmd.Use)
	assert.NotNil(t, cmd.RunE)
	assert.NotNil(t, cmd.PreRunE)

	flag := cmd.Flags().Lookup(cmdFlagNameFile)
	require.NotNil(t, flag)
	assert.Equal(t, "", flag.DefValue)

	require.NoError(t, cmd.Args(cmd, []string{}))
	require.Error(t, cmd.Args(cmd, []string{"unexpected"}))
}

func TestNewUsersDeleteCmd(t *testing.T) {
	ctx := NewCmdCtx()
	cmd := newUsersDeleteCmd(ctx)

	assert.Equal(t, "delete <username>", cmd.Use)
	assert.NotNil(t, cmd.RunE)
	assert.NotNil(t, cmd.PreRunE)

	flag := cmd.Flags().Lookup(cmdFlagNameForce)
	require.NotNil(t, flag)
	assert.Equal(t, "false", flag.DefValue)
	assert.Equal(t, "", flag.Shorthand)

	require.NoError(t, cmd.Args(cmd, []string{"john"}))
	require.Error(t, cmd.Args(cmd, []string{}))
}

func TestNewUsersGroupsCmdShouldRegisterSubcommands(t *testing.T) {
	ctx := NewCmdCtx()
	cmd := newUsersGroupsCmd(ctx)

	assert.Equal(t, "groups", cmd.Use)

	expected := []string{"list", "add", "delete"}
	names := make([]string, 0, len(cmd.Commands()))

	for _, sub := range cmd.Commands() {
		names = append(names, sub.Name())
	}

	for _, name := range expected {
		assert.Contains(t, names, name)
	}

	require.NoError(t, cmd.Args(cmd, []string{}))
}

func TestNewUsersGroupsListCmd(t *testing.T) {
	ctx := NewCmdCtx()
	cmd := newUsersGroupsListCmd(ctx)

	assert.Equal(t, "list", cmd.Use)
	assert.NotNil(t, cmd.RunE)
	assert.NotNil(t, cmd.PreRunE)

	flag := cmd.Flags().Lookup(cmdFlagNameFormat)
	require.NotNil(t, flag)
	assert.Equal(t, cmdFlagValueFormatTable, flag.DefValue)
	assert.Equal(t, "", flag.Shorthand)
}

func TestNewUsersGroupsAddCmd(t *testing.T) {
	ctx := NewCmdCtx()
	cmd := newUsersGroupsAddCmd(ctx)

	assert.Equal(t, "add <group>", cmd.Use)
	assert.NotNil(t, cmd.RunE)
	assert.NotNil(t, cmd.PreRunE)

	require.NoError(t, cmd.Args(cmd, []string{"admins"}))
	require.Error(t, cmd.Args(cmd, []string{}))
}

func TestNewUsersGroupsDeleteCmd(t *testing.T) {
	ctx := NewCmdCtx()
	cmd := newUsersGroupsDeleteCmd(ctx)

	assert.Equal(t, "delete <group>", cmd.Use)
	assert.NotNil(t, cmd.RunE)
	assert.NotNil(t, cmd.PreRunE)

	flag := cmd.Flags().Lookup(cmdFlagNameForce)
	require.NotNil(t, flag)
	assert.Equal(t, "false", flag.DefValue)
	assert.Equal(t, "", flag.Shorthand)

	require.NoError(t, cmd.Args(cmd, []string{"admins"}))
	require.Error(t, cmd.Args(cmd, []string{}))
}

func TestNewUsersSchemaCmd(t *testing.T) {
	ctx := NewCmdCtx()
	cmd := newUsersSchemaCmd(ctx)

	assert.Equal(t, "schema", cmd.Use)
	assert.NotNil(t, cmd.RunE)
	assert.NotNil(t, cmd.PreRunE)
	require.NoError(t, cmd.Args(cmd, []string{}))
}

func TestUsersCmdExecute(t *testing.T) {
	fileConfig := func(t *testing.T, dir string) (config, subject string) {
		database := filepath.Join(dir, "users.yml")

		require.NoError(t, os.WriteFile(database, testUserDatabaseContent, 0600))

		return "authentication_backend:\n  file:\n    path: '" + database + "'\n", ""
	}

	badCertificatesConfig := func(t *testing.T, dir string) (config, subject string) {
		certificates := filepath.Join(dir, "certs")

		require.NoError(t, os.MkdirAll(certificates, 0000))

		config, _ = fileConfig(t, dir)

		return config + "certificates_directory: '" + certificates + "'\n", certificates
	}

	ldapConfig := func(trusted bool) func(t *testing.T, dir string) (config, subject string) {
		return func(t *testing.T, dir string) (config, subject string) {
			address, certificate := newTestUsersLDAPSServer(t)

			config = fmt.Sprintf("authentication_backend:\n  ldap:\n    implementation: 'rfc2307bis'\n    address: 'ldaps://%s'\n    base_dn: 'dc=example,dc=com'\n    user: 'cn=admin,dc=example,dc=com'\n    password: 'password'\n", address)

			if trusted {
				require.NoError(t, os.MkdirAll(filepath.Join(dir, "certs"), 0700))
				require.NoError(t, os.WriteFile(filepath.Join(dir, "certs", "ca.crt"), certificate, 0600))

				config += "certificates_directory: '" + filepath.Join(dir, "certs") + "'\n"
			}

			return config, address
		}
	}

	testCases := []struct {
		Name     string
		config   func(t *testing.T, dir string) (config, subject string)
		args     []string
		expected string
		err      string
	}{
		{
			Name:     "ShouldRunSchemaWithoutStorage",
			config:   fileConfig,
			args:     []string{"users", "schema"},
			expected: "| username        | Username     | text     | yes      | no           |",
		},
		{
			Name:   "ShouldRunGroupsAddWithoutStorage",
			config: fileConfig,
			args:   []string{"users", "groups", "add", "engineering"},
			err:    "error occurred creating group 'engineering': standalone group creation is not supported for file-based authentication - groups are managed as user attributes",
		},
		{
			Name:   "ShouldRunGroupsDeleteWithoutStorage",
			config: fileConfig,
			args:   []string{"users", "groups", "delete", "dev"},
			err:    "error occurred deleting group 'dev': standalone group deletion is not supported for file-based authentication - groups are managed as user attributes",
		},
		{
			Name:   "ShouldRejectFormatShorthand",
			config: fileConfig,
			args:   []string{"users", "groups", "list", "-f", "json"},
			err:    "unknown shorthand flag: 'f' in -f",
		},
		{
			Name:   "ShouldRejectUnknownGroupsListFormat",
			config: fileConfig,
			args:   []string{"users", "groups", "list", "--format", "yaml"},
			err:    "flag '--format' with value 'yaml' is invalid, must be one of 'table' or 'json'",
		},
		{
			Name:     "ShouldPrintHelpForUsersWithoutSubcommand",
			config:   fileConfig,
			args:     []string{"users"},
			expected: "Available Commands:",
		},
		{
			Name:     "ShouldPrintHelpForUsersGroupsWithoutSubcommand",
			config:   fileConfig,
			args:     []string{"users", "groups"},
			expected: "Available Commands:",
		},
		{
			Name:   "ShouldRejectUnknownUsersSubcommand",
			config: fileConfig,
			args:   []string{"users", "update"},
			err:    "unknown command \"update\" for \"authelia users\"",
		},
		{
			Name:   "ShouldRejectUnknownUsersGroupsSubcommand",
			config: fileConfig,
			args:   []string{"users", "groups", "bogus"},
			err:    "unknown command \"bogus\" for \"authelia users groups\"",
		},
		{
			Name:   "ShouldApplyStorageFlagsToUsersCommands",
			config: fileConfig,
			args:   []string{"users", "get", "john", "--encryption-key", "short", "--sqlite.path", "users.db"},
			err:    "storage: option 'encryption_key' must be 20 characters or longer",
		},
		{
			Name:   "ShouldRequireStorageForGet",
			config: fileConfig,
			args:   []string{"users", "get", "john"},
			err:    "storage: option 'encryption_key' is required, storage: configuration for a 'local', 'mysql' or 'postgres' database must be provided",
		},
		{
			Name:   "ShouldErrorSchemaOnBadCertificatesDirectory",
			config: badCertificatesConfig,
			args:   []string{"users", "schema"},
			err:    "had the following errors loading the trusted certificates: could not read certificates from directory open {subject}: permission denied",
		},
		{
			Name:   "ShouldErrorGroupsListOnBadCertificatesDirectory",
			config: badCertificatesConfig,
			args:   []string{"users", "groups", "list"},
			err:    "had the following errors loading the trusted certificates: could not read certificates from directory open {subject}: permission denied",
		},
		{
			Name:   "ShouldPassTrustedCertificatesToUserBackend",
			config: ldapConfig(true),
			args:   []string{"users", "schema"},
			err:    "error occurred initializing the authentication backend: error occurred performing bind: LDAP Result Code 200 \"Network Error\": ldap: connection closed",
		},
		{
			Name:   "ShouldNotTrustUnknownCertificatesInUserBackend",
			config: ldapConfig(false),
			args:   []string{"users", "schema"},
			err:    "error occurred initializing the authentication backend: error occurred dialing address: error occurred attempting to dial LDAP server at 'ldaps://{subject}': LDAP Result Code 200 \"Network Error\": tls: failed to verify certificate: x509: certificate signed by unknown authority",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			t.Setenv(cmdFlagEnvNameConfig, "")

			dir := t.TempDir()
			config := filepath.Join(dir, "configuration.yml")

			content, subject := tc.config(t, dir)

			require.NoError(t, os.WriteFile(config, []byte(content), 0600))

			cmd := NewRootCmd()
			stdout := &bytes.Buffer{}
			cmd.SetOut(stdout)
			cmd.SetErr(&bytes.Buffer{})
			cmd.SetArgs(append(tc.args, "--config", config))

			err := cmd.Execute()

			if tc.err == "" {
				require.NoError(t, err)
				assert.Contains(t, stdout.String(), tc.expected)
			} else {
				require.EqualError(t, err, strings.ReplaceAll(tc.err, "{subject}", subject))
			}
		})
	}
}

func newTestUsersLDAPSServer(t *testing.T) (address string, certificate []byte) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "127.0.0.1"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)

	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
		MinVersion:   tls.VersionTLS12,
	})
	require.NoError(t, err)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}

			if tlsConn, ok := conn.(*tls.Conn); ok {
				_ = tlsConn.Handshake()
			}

			_ = conn.Close()
		}
	}()

	t.Cleanup(func() {
		_ = ln.Close()
	})

	return ln.Addr().String(), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}
