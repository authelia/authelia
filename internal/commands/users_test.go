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

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewUsersCmd(t *testing.T) {
	type argsCase struct {
		args []string
		err  string
	}

	type flagCase struct {
		name      string
		def       string
		shorthand string
	}

	testCases := []struct {
		Name          string
		new           func(ctx *CmdCtx) *cobra.Command
		use           string
		subcommands   []string
		runE          bool
		preRunE       bool
		persistentPre bool
		flags         []flagCase
		args          []argsCase
	}{
		{
			Name:          "ShouldCreateUsers",
			new:           newUsersCmd,
			use:           "users",
			subcommands:   []string{"get", "list", "add", "delete", "groups", "schema"},
			persistentPre: true,
			runE:          true,
			args: []argsCase{
				{args: []string{}},
				{args: []string{"unexpected"}, err: "unknown command \"unexpected\" for \"users\""},
			},
		},
		{
			Name:    "ShouldCreateUsersGet",
			new:     newUsersGetCmd,
			use:     "get <username>",
			runE:    true,
			preRunE: true,
			flags: []flagCase{
				{name: cmdFlagNameFormat, def: cmdFlagValueFormatTable},
				{name: cmdFlagNameFields, def: "[]"},
			},
			args: []argsCase{
				{args: []string{"john"}},
				{args: []string{}, err: "accepts 1 arg(s), received 0"},
				{args: []string{"john", "extra"}, err: "accepts 1 arg(s), received 2"},
			},
		},
		{
			Name:    "ShouldCreateUsersList",
			new:     newUsersListCmd,
			use:     "list",
			runE:    true,
			preRunE: true,
			flags: []flagCase{
				{name: cmdFlagNameFormat, def: cmdFlagValueFormatTable},
			},
			args: []argsCase{
				{args: []string{}},
				{args: []string{"unexpected"}, err: "unknown command \"unexpected\" for \"list\""},
			},
		},
		{
			Name:    "ShouldCreateUsersAdd",
			new:     newUsersAddCmd,
			use:     "add",
			runE:    true,
			preRunE: true,
			flags: []flagCase{
				{name: cmdFlagNameFile, shorthand: "f"},
			},
			args: []argsCase{
				{args: []string{}},
				{args: []string{"unexpected"}, err: "unknown command \"unexpected\" for \"add\""},
			},
		},
		{
			Name:    "ShouldCreateUsersDelete",
			new:     newUsersDeleteCmd,
			use:     "delete <username>",
			runE:    true,
			preRunE: true,
			flags: []flagCase{
				{name: cmdFlagNameForce, def: "false"},
			},
			args: []argsCase{
				{args: []string{"john"}},
				{args: []string{}, err: "accepts 1 arg(s), received 0"},
			},
		},
		{
			Name:        "ShouldCreateUsersGroups",
			new:         newUsersGroupsCmd,
			use:         "groups",
			subcommands: []string{"list", "add", "delete"},
			runE:        true,
			args: []argsCase{
				{args: []string{}},
			},
		},
		{
			Name:    "ShouldCreateUsersGroupsList",
			new:     newUsersGroupsListCmd,
			use:     "list",
			runE:    true,
			preRunE: true,
			flags: []flagCase{
				{name: cmdFlagNameFormat, def: cmdFlagValueFormatTable},
			},
		},
		{
			Name:    "ShouldCreateUsersGroupsAdd",
			new:     newUsersGroupsAddCmd,
			use:     "add <group>",
			runE:    true,
			preRunE: true,
			args: []argsCase{
				{args: []string{"admins"}},
				{args: []string{}, err: "accepts 1 arg(s), received 0"},
			},
		},
		{
			Name:    "ShouldCreateUsersGroupsDelete",
			new:     newUsersGroupsDeleteCmd,
			use:     "delete <group>",
			runE:    true,
			preRunE: true,
			flags: []flagCase{
				{name: cmdFlagNameForce, def: "false"},
			},
			args: []argsCase{
				{args: []string{"admins"}},
				{args: []string{}, err: "accepts 1 arg(s), received 0"},
			},
		},
		{
			Name:    "ShouldCreateUsersSchema",
			new:     newUsersSchemaCmd,
			use:     "schema",
			runE:    true,
			preRunE: true,
			args: []argsCase{
				{args: []string{}},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			cmd := tc.new(NewCmdCtx())

			assert.Equal(t, tc.use, cmd.Use)
			assert.Equal(t, tc.runE, cmd.RunE != nil)
			assert.Equal(t, tc.preRunE, cmd.PreRunE != nil)
			assert.Equal(t, tc.persistentPre, cmd.PersistentPreRunE != nil)

			names := make([]string, 0, len(cmd.Commands()))

			for _, sub := range cmd.Commands() {
				names = append(names, sub.Name())
			}

			for _, name := range tc.subcommands {
				assert.Contains(t, names, name)
			}

			for _, fc := range tc.flags {
				flag := cmd.Flags().Lookup(fc.name)

				require.NotNil(t, flag)
				assert.Equal(t, fc.def, flag.DefValue)
				assert.Equal(t, fc.shorthand, flag.Shorthand)
			}

			for _, ac := range tc.args {
				if ac.err == "" {
					assert.NoError(t, cmd.Args(cmd, ac.args))
				} else {
					assert.EqualError(t, cmd.Args(cmd, ac.args), ac.err)
				}
			}
		})
	}
}

func TestUsersCmdExecute(t *testing.T) {
	fileConfig := func(t *testing.T, dir string) (config, subject string) {
		database := filepath.Join(dir, "users.yml")

		require.NoError(t, os.WriteFile(database, testUserDatabaseContent, 0600))

		return "authentication_backend:\n  file:\n    path: '" + database + "'\n", ""
	}

	invalidConfig := func(t *testing.T, dir string) (config, subject string) {
		return "authentication_backend:\n  unknown_option: 'value'\n", ""
	}

	badCertificatesConfig := func(t *testing.T, dir string) (config, subject string) {
		certificates := filepath.Join(dir, "certs")

		require.NoError(t, os.WriteFile(certificates, nil, 0600))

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
			config:   invalidConfig,
			args:     []string{"users"},
			expected: "Available Commands:",
		},
		{
			Name:     "ShouldPrintHelpForUsersGroupsWithoutSubcommand",
			config:   invalidConfig,
			args:     []string{"users", "groups"},
			expected: "Available Commands:",
		},
		{
			Name:   "ShouldLoadConfigurationForSchema",
			config: invalidConfig,
			args:   []string{"users", "schema"},
			err:    "authentication_backend: you must ensure either the 'file' or 'ldap' authentication backend is configured",
		},
		{
			Name:   "ShouldRejectUnknownUsersFlag",
			config: fileConfig,
			args:   []string{"users", "--unknown-flag"},
			err:    "unknown flag: --unknown-flag",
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
			err:    "had the following errors loading the trusted certificates: could not read certificates from directory open {subject}: not a directory",
		},
		{
			Name:   "ShouldErrorGroupsListOnBadCertificatesDirectory",
			config: badCertificatesConfig,
			args:   []string{"users", "groups", "list"},
			err:    "had the following errors loading the trusted certificates: could not read certificates from directory open {subject}: not a directory",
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
