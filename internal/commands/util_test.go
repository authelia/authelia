// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"bytes"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/utils"
)

func TestLoadXEnvCLIStringSliceValue(t *testing.T) {
	testCases := []struct {
		name                        string
		envKey, envValue, flagValue string
		flagDefault                 []string
		flag                        *pflag.Flag
		expected                    []string
		expectedResult              XEnvCLIResult
		expectedErr                 string
	}{
		{
			"ShouldParseFromEnv",
			"EXAMPLE_ONE", "abc",
			"example-one", []string{"flagdef"}, &pflag.Flag{Name: "example-one", Changed: false},
			[]string{"abc"}, XEnvCLIResultEnvironment, "",
		},
		{
			"ShouldParseMultipleFromEnv",
			"EXAMPLE_ONE", "abc,123",
			"example-one", []string{"flagdef"}, &pflag.Flag{Name: "example-one", Changed: false},
			[]string{"abc", "123"}, XEnvCLIResultEnvironment, "",
		},
		{
			"ShouldParseCLIExplicit",
			"EXAMPLE_ONE", "abc,123",
			"example-from-flag,123", []string{"flagdef"}, &pflag.Flag{Name: "example-one", Changed: true},
			[]string{"example-from-flag", "123"}, XEnvCLIResultCLIExplicit, "",
		},
		{
			"ShouldParseCLIImplicit",
			"EXAMPLE_ONE", "",
			"example-one", []string{"example-from-flag-default", "123"}, &pflag.Flag{Name: "example-one", Changed: false},
			[]string{"example-from-flag-default", "123"}, XEnvCLIResultCLIImplicit, "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := &cobra.Command{}

			if tc.flag != nil {
				cmd.Flags().StringSlice(tc.flag.Name, tc.flagDefault, "")

				if tc.flag.Changed {
					require.NoError(t, cmd.Flags().Set(tc.flag.Name, tc.flagValue))
				}
			}

			if tc.envValue != "" {
				t.Setenv(tc.envKey, tc.envValue)
			}

			actual, actualResult, actualErr := loadXEnvCLIStringSliceValue(cmd, tc.envKey, tc.flag.Name)

			assert.Equal(t, tc.expected, actual)
			assert.Equal(t, tc.expectedResult, actualResult)

			if tc.expectedErr == "" {
				assert.NoError(t, actualErr)
			} else {
				assert.EqualError(t, actualErr, tc.expectedErr)
			}
		})
	}
}

func TestLoadXEnvCLIStringValue(t *testing.T) {
	testCases := []struct {
		name                        string
		envKey, envValue, flagValue string
		flagDefault                 string
		flag                        *pflag.Flag
		expected                    string
		expectedResult              XEnvCLIResult
		expectedErr                 string
	}{
		{
			"ShouldParseFromEnv",
			"EXAMPLE_ONE", "abc",
			"example-one", "flagdef", &pflag.Flag{Name: "example-one", Changed: false},
			"abc", XEnvCLIResultEnvironment, "",
		},
		{
			"ShouldParseCLIExplicit",
			"EXAMPLE_ONE", "abc",
			"example-from-flag", "flagdef", &pflag.Flag{Name: "example-one", Changed: true},
			"example-from-flag", XEnvCLIResultCLIExplicit, "",
		},
		{
			"ShouldParseCLIImplicit",
			"EXAMPLE_ONE", "",
			"example-one", "example-from-flag-default", &pflag.Flag{Name: "example-one", Changed: false},
			"example-from-flag-default", XEnvCLIResultCLIImplicit, "",
		},
		{
			"ShouldParseCLIImplicitWhenEnvKeyEmpty",
			"", "",
			"example-one", "example-from-flag-default", &pflag.Flag{Name: "example-one", Changed: false},
			"example-from-flag-default", XEnvCLIResultCLIImplicit, "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := &cobra.Command{}

			if tc.flag != nil {
				cmd.Flags().String(tc.flag.Name, tc.flagDefault, "")

				if tc.flag.Changed {
					require.NoError(t, cmd.Flags().Set(tc.flag.Name, tc.flagValue))
				}
			}

			if tc.envValue != "" {
				t.Setenv(tc.envKey, tc.envValue)
			}

			actual, actualResult, actualErr := loadXEnvCLIStringValue(cmd, tc.envKey, tc.flag.Name)

			assert.Equal(t, tc.expected, actual)
			assert.Equal(t, tc.expectedResult, actualResult)

			if tc.expectedErr == "" {
				assert.NoError(t, actualErr)
			} else {
				assert.EqualError(t, actualErr, tc.expectedErr)
			}
		})
	}
}

func TestLoadXNormalizedPaths(t *testing.T) {
	root := t.TempDir()

	configdir := filepath.Join(root, "config")
	otherdir := filepath.Join(root, "other")

	require.NoError(t, os.Mkdir(configdir, 0700))
	require.NoError(t, os.Mkdir(otherdir, 0700))

	var (
		info os.FileInfo
		file *os.File
		err  error
	)

	ayml := filepath.Join(configdir, "a.yml")
	byml := filepath.Join(configdir, "b.yml")
	cyml := filepath.Join(otherdir, "c.yml")
	dyml := filepath.Join(otherdir, "d.yml")

	file, err = os.Create(ayml)

	require.NoError(t, err)

	require.NoError(t, file.Close())

	file, err = os.Create(byml)

	require.NoError(t, err)

	require.NoError(t, file.Close())

	file, err = os.Create(cyml)

	require.NoError(t, err)

	require.NoError(t, file.Close())

	info, err = os.Stat(configdir)

	require.NoError(t, err)
	require.True(t, info.IsDir())

	info, err = os.Stat(otherdir)

	require.NoError(t, err)
	require.True(t, info.IsDir())

	info, err = os.Stat(ayml)

	require.NoError(t, err)
	require.False(t, info.IsDir())

	info, err = os.Stat(byml)

	require.NoError(t, err)
	require.False(t, info.IsDir())

	info, err = os.Stat(cyml)

	require.NoError(t, err)
	require.False(t, info.IsDir())

	testCases := []struct {
		name           string
		haveX          XEnvCLIResult
		have, expected []string
		expectedErr    string
	}{
		{"ShouldAllowFiles",
			XEnvCLIResultCLIImplicit, []string{ayml},
			[]string{ayml},
			"",
		},
		{"ShouldSkipFilesNotExistImplicit",
			XEnvCLIResultCLIImplicit, []string{dyml},
			[]string(nil),
			"",
		},
		{"ShouldNotErrFilesNotExistExplicit",
			XEnvCLIResultCLIExplicit, []string{dyml},
			[]string{dyml},
			"",
		},
		{"ShouldSkipBlankPaths",
			XEnvCLIResultCLIExplicit, []string{"", " ", ayml},
			[]string{ayml},
			"",
		},
		{"ShouldAllowDirectories",
			XEnvCLIResultCLIImplicit, []string{configdir},
			[]string{configdir},
			"",
		},
		{"ShouldAllowFilesDirectories",
			XEnvCLIResultCLIImplicit, []string{ayml, otherdir},
			[]string{ayml, otherdir},
			"",
		},
		{"ShouldRaiseErrOnOverlappingFilesDirectories",
			XEnvCLIResultCLIImplicit, []string{ayml, configdir},
			nil, fmt.Sprintf("failed to load config directory '%s': the config file '%s' is in that directory which is not supported", configdir, ayml),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, actualErr := loadXNormalizedPaths(tc.have, tc.haveX)

			assert.Equal(t, tc.expected, actual)

			if tc.expectedErr == "" {
				assert.NoError(t, actualErr)
			} else {
				assert.EqualError(t, actualErr, tc.expectedErr)
			}
		})
	}
}

func TestFlagsGetUserIdentifiersGenerateOptions(t *testing.T) {
	testCases := []struct {
		name             string
		setup            func(flags *pflag.FlagSet)
		expectedUsers    []string
		expectedServices []string
		expectedSectors  []string
		err              string
	}{
		{
			"ShouldReturnDefaults",
			func(flags *pflag.FlagSet) {
				flags.StringSlice(cmdFlagNameUsers, nil, "")
				flags.StringSlice(cmdFlagNameServices, nil, "")
				flags.StringSlice(cmdFlagNameSectors, nil, "")
			},
			[]string{},
			[]string{},
			[]string{},
			"",
		},
		{
			"ShouldReturnValues",
			func(flags *pflag.FlagSet) {
				flags.StringSlice(cmdFlagNameUsers, []string{"john", "harry"}, "")
				flags.StringSlice(cmdFlagNameServices, []string{"openid"}, "")
				flags.StringSlice(cmdFlagNameSectors, []string{"example.com"}, "")
			},
			[]string{"john", "harry"},
			[]string{"openid"},
			[]string{"example.com"},
			"",
		},
		{
			"ShouldErrUsersWrongType",
			func(flags *pflag.FlagSet) {
				flags.Bool(cmdFlagNameUsers, false, "")
				flags.StringSlice(cmdFlagNameServices, nil, "")
				flags.StringSlice(cmdFlagNameSectors, nil, "")
			},
			nil,
			nil,
			nil,
			"trying to get stringSlice value of flag of type bool",
		},
		{
			"ShouldErrServicesWrongType",
			func(flags *pflag.FlagSet) {
				flags.StringSlice(cmdFlagNameUsers, nil, "")
				flags.Bool(cmdFlagNameServices, false, "")
				flags.StringSlice(cmdFlagNameSectors, nil, "")
			},
			nil,
			nil,
			nil,
			"trying to get stringSlice value of flag of type bool",
		},
		{
			"ShouldErrSectorsWrongType",
			func(flags *pflag.FlagSet) {
				flags.StringSlice(cmdFlagNameUsers, nil, "")
				flags.StringSlice(cmdFlagNameServices, nil, "")
				flags.Bool(cmdFlagNameSectors, false, "")
			},
			nil,
			nil,
			nil,
			"trying to get stringSlice value of flag of type bool",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			flags := pflag.NewFlagSet("test", pflag.ContinueOnError)

			tc.setup(flags)

			users, services, sectors, err := flagsGetUserIdentifiersGenerateOptions(flags)

			if tc.err == "" {
				assert.NoError(t, err)
				assert.Equal(t, tc.expectedUsers, users)
				assert.Equal(t, tc.expectedServices, services)
				assert.Equal(t, tc.expectedSectors, sectors)
			} else {
				assert.ErrorContains(t, err, tc.err)
			}
		})
	}
}

func TestFlagsGetRandomCharacters(t *testing.T) {
	testCases := []struct {
		name      string
		length    int
		charset   string
		chars     string
		setCharS  bool
		setChars  bool
		err       string
		resultLen int
		resultSet string
	}{
		{
			"ShouldReturnASCII",
			10, "ascii", "", true, false,
			"", 10, random.CharSetASCII,
		},
		{
			"ShouldReturnAlphanumeric",
			8, "alphanumeric", "", true, false,
			"", 8, random.CharSetAlphaNumeric,
		},
		{
			"ShouldReturnAlphanumericLower",
			5, "alphanumeric-lower", "", true, false,
			"", 5, random.CharSetAlphabeticLower + random.CharSetNumeric,
		},
		{
			"ShouldReturnAlphanumericUpper",
			5, "alphanumeric-upper", "", true, false,
			"", 5, random.CharSetAlphabeticUpper + random.CharSetNumeric,
		},
		{
			"ShouldReturnAlphabetic",
			6, "alphabetic", "", true, false,
			"", 6, random.CharSetAlphabetic,
		},
		{
			"ShouldReturnAlphabeticLower",
			6, "alphabetic-lower", "", true, false,
			"", 6, random.CharSetAlphabeticLower,
		},
		{
			"ShouldReturnAlphabeticUpper",
			6, "alphabetic-upper", "", true, false,
			"", 6, random.CharSetAlphabeticUpper,
		},
		{
			"ShouldReturnNumericHex",
			12, "numeric-hex", "", true, false,
			"", 12, random.CharSetNumericHex,
		},
		{
			"ShouldReturnNumeric",
			4, "numeric", "", true, false,
			"", 4, random.CharSetNumeric,
		},
		{
			"ShouldReturnRFC3986",
			10, "rfc3986", "", true, false,
			"", 10, random.CharSetRFC3986Unreserved,
		},
		{
			"ShouldReturnRFC3986Lower",
			10, "rfc3986-lower", "", true, false,
			"", 10, random.CharSetAlphabeticLower + random.CharSetNumeric + random.CharSetSymbolicRFC3986Unreserved,
		},
		{
			"ShouldReturnRFC3986Upper",
			10, "rfc3986-upper", "", true, false,
			"", 10, random.CharSetAlphabeticUpper + random.CharSetNumeric + random.CharSetSymbolicRFC3986Unreserved,
		},
		{
			"ShouldReturnCustomCharacters",
			10, "", "abc123", false, true,
			"", 10, "",
		},
		{
			"ShouldReturnDefaultCharsetWhenNeitherSet",
			10, "alphanumeric", "", false, false,
			"", 10, random.CharSetAlphaNumeric,
		},
		{
			"ShouldErrInvalidCharSet",
			10, "invalid", "", true, false,
			"flag '--charset' with value 'invalid' is invalid", 0, "",
		},
		{
			"ShouldErrZeroLength",
			0, "ascii", "", false, false,
			"flag --length with value '0' is invalid: must be at least 1", 0, "",
		},
		{
			"ShouldErrNegativeLength",
			-1, "ascii", "", false, false,
			"flag --length with value '-1' is invalid: must be at least 1", 0, "",
		},
		{
			"ShouldErrMutuallyExclusive",
			10, "ascii", "abc", true, true,
			"flag --charset and flag --characters are mutually exclusive", 0, "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
			flags.Int("length", tc.length, "")
			flags.String("charset", tc.charset, "")
			flags.String("characters", tc.chars, "")

			if tc.setCharS {
				require.NoError(t, flags.Set("charset", tc.charset))
			}

			if tc.setChars {
				require.NoError(t, flags.Set("characters", tc.chars))
			}

			result, err := flagsGetRandomCharacters(flags, "length", "charset", "characters")

			if tc.err == "" {
				assert.NoError(t, err)
				assert.Len(t, result, tc.resultLen)

				if tc.resultSet != "" {
					for _, c := range result {
						assert.Contains(t, tc.resultSet, string(c))
					}
				}
			} else {
				assert.ErrorContains(t, err, tc.err)
			}
		})
	}

	t.Run("ShouldErrLengthWrongFlagType", func(t *testing.T) {
		flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
		flags.String("length", "10", "")
		flags.String("charset", "ascii", "")
		flags.String("characters", "", "")

		_, err := flagsGetRandomCharacters(flags, "length", "charset", "characters")

		assert.ErrorContains(t, err, "trying to get int value of flag of type string")
	})
}

func TestFlagParseFileMode(t *testing.T) {
	testCases := []struct {
		name     string
		value    string
		expected os.FileMode
		err      string
	}{
		{
			"ShouldParse0600",
			"0600",
			os.FileMode(0600),
			"",
		},
		{
			"ShouldParse0644",
			"0644",
			os.FileMode(0644),
			"",
		},
		{
			"ShouldParse0755",
			"0755",
			os.FileMode(0755),
			"",
		},
		{
			"ShouldParse0700",
			"0700",
			os.FileMode(0700),
			"",
		},
		{
			"ShouldErrInvalidOctal",
			"999",
			os.FileMode(0),
			"strconv.ParseUint: parsing \"999\": invalid syntax",
		},
		{
			"ShouldErrNotANumber",
			"abc",
			os.FileMode(0),
			"strconv.ParseUint: parsing \"abc\": invalid syntax",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
			flags.String("mode", tc.value, "")

			mode, err := flagParseFileMode("mode", flags)

			if tc.err == "" {
				assert.NoError(t, err)
				assert.Equal(t, tc.expected, mode)
			} else {
				assert.ErrorContains(t, err, tc.err)
			}
		})
	}

	t.Run("ShouldErrWrongFlagType", func(t *testing.T) {
		flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
		flags.Bool("mode", false, "")

		_, err := flagParseFileMode("mode", flags)

		assert.ErrorContains(t, err, "trying to get string value of flag of type bool")
	})
}

func TestTermReadPasswordWithPrompt(t *testing.T) {
	testCases := []struct {
		name string
		flag string
		err  string
	}{
		{
			"ShouldErrNotTerminalNoFlag",
			"",
			"stdin is not a terminal",
		},
		{
			"ShouldErrNotTerminalSingleCharFlag",
			"p",
			"you must either use an interactive terminal or use the -p flag",
		},
		{
			"ShouldErrNotTerminalMultiCharFlag",
			"password",
			"you must either use an interactive terminal or use the --password flag",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			password, err := termReadPasswordWithPrompt("Enter: ", tc.flag)

			assert.Empty(t, password)
			assert.EqualError(t, err, tc.err)
		})
	}

	t.Run("ShouldErrGetTerminalNotTerminal", func(t *testing.T) {
		terminal, fd, state, err := getTerminal("prompt> ")

		assert.Nil(t, terminal)
		assert.Equal(t, -1, fd)
		assert.Nil(t, state)
		assert.ErrorIs(t, err, ErrStdinIsNotTerminal)
	})

	t.Run("ShouldErrTermReadConfirmationNotTerminal", func(t *testing.T) {
		confirmed, err := termReadConfirmation("Confirm: ", "YES")

		assert.False(t, confirmed)
		assert.Error(t, err)
	})
}

func TestWriteJSONSchema(t *testing.T) {
	testCases := []struct {
		name       string
		schemaName string
		expected   string
	}{
		{
			"ShouldWriteConfigurationSchemaHeader",
			"configuration",
			"# yaml-language-server: $schema=https://www.authelia.com/schemas/latest/json-schema/configuration.json\n\n",
		},
		{
			"ShouldWriteUserDatabaseSchemaHeader",
			"user-database",
			"# yaml-language-server: $schema=https://www.authelia.com/schemas/latest/json-schema/user-database.json\n\n",
		},
		{
			"ShouldWriteSchemaWithDotInName",
			"export.test",
			"# yaml-language-server: $schema=https://www.authelia.com/schemas/latest/json-schema/export.test.json\n\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			buf := new(bytes.Buffer)

			err := exportYAMLFileWriteJSONSchema(buf, tc.schemaName)

			assert.NoError(t, err)
			assert.Equal(t, tc.expected, buf.String())
		})
	}

	t.Run("ShouldReturnHeaderWriteError", func(t *testing.T) {
		w := &failingStringWriter{failAt: 0}

		err := exportYAMLFileWriteJSONSchema(w, "configuration")

		assert.EqualError(t, err, "write failed")
	})

	t.Run("ShouldReturnTrailingWriteError", func(t *testing.T) {
		w := &failingStringWriter{failAt: 1}

		err := exportYAMLFileWriteJSONSchema(w, "configuration")

		assert.EqualError(t, err, "write failed")
	})
}

func TestImportFile(t *testing.T) {
	type payload struct {
		Theme string `yaml:"theme" toml:"theme" json:"theme"`
	}

	testCases := []struct {
		name     string
		filename string
		body     string
		expected string
		err      string
	}{
		{
			"ShouldParseYML",
			"input.yml",
			"theme: light\n",
			"light",
			"",
		},
		{
			"ShouldParseYAML",
			"input.yaml",
			"theme: dark\n",
			"dark",
			"",
		},
		{
			"ShouldParseTOML",
			"input.toml",
			`theme = "auto"` + "\n",
			"auto",
			"",
		},
		{
			"ShouldParseJSON",
			"input.json",
			`{"theme":"grey"}`,
			"grey",
			"",
		},
		{
			"ShouldFallBackToYAMLForUnknownExtension",
			"input.cfg",
			"theme: light\n",
			"light",
			"",
		},
		{
			"ShouldFallBackToYAMLForNoExtension",
			"input",
			"theme: light\n",
			"light",
			"",
		},
		{
			"ShouldErrorOnMalformedYML",
			"input.yml",
			"theme:\n\t- bad",
			"",
			"found character that cannot start any token",
		},
		{
			"ShouldErrorOnMalformedYAML",
			"input.yaml",
			"theme:\n\t- bad",
			"",
			"found character that cannot start any token",
		},
		{
			"ShouldErrorOnMalformedTOML",
			"input.toml",
			"theme = ",
			"",
			"toml:",
		},
		{
			"ShouldImportJSONWithSchemaMember",
			"input.json",
			`{"$schema": "https://www.authelia.com/schemas/latest/json-schema/export.test.json", "theme": "dark"}`,
			"dark",
			"",
		},
		{
			"ShouldErrorOnMalformedJSON",
			"input.json",
			"{not-json",
			"",
			"invalid character",
		},
		{
			"ShouldErrorOnDuplicateNamesInJSON",
			"input.json",
			`{"theme":"dark","theme":"light"}`,
			"",
			`duplicate object member name "theme"`,
		},
		{
			"ShouldErrorOnMalformedYAMLWithUnknownExtension",
			"input.cfg",
			"theme:\n\t- bad",
			"",
			"found character that cannot start any token",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var out payload

			err := importFile(tc.filename, []byte(tc.body), &out)

			if tc.err == "" {
				require.NoError(t, err)
				assert.Equal(t, tc.expected, out.Theme)
			} else {
				assert.ErrorContains(t, err, tc.err)
			}
		})
	}
}

func TestExportFileJSON(t *testing.T) {
	credentials := model.WebAuthnCredentialDataExport{
		WebAuthnCredentials: []model.WebAuthnCredentialData{
			{ID: 1, CreatedAt: time.Unix(1000000000, 0).UTC(), RPID: "example.com", Username: "john", Description: "<Primary> & Backup"},
			{ID: 2, CreatedAt: time.Unix(1000000000, 0).UTC(), RPID: "example.com", Username: "jane", Transports: []string{"usb", "nfc"}, SignCount: math.MaxUint32},
		},
	}

	path := filepath.Join(t.TempDir(), "export.json")

	require.NoError(t, exportFile(path, credentials, jsonSchemaNameExportsWebAuthn))

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	assert.True(t, strings.HasSuffix(string(data), "}\n"))
	assert.Contains(t, string(data), `"<Primary> & Backup"`)
	assert.Contains(t, string(data), `"transports":[]`)
	assert.Contains(t, string(data), `"$schema":"https://`)

	var actual model.WebAuthnCredentialDataExport

	require.NoError(t, importFile(path, data, &actual))
	require.Len(t, actual.WebAuthnCredentials, 2)

	credentials.WebAuthnCredentials[0].Transports = []string{}

	assert.Equal(t, credentials, actual)

	require.NoError(t, exportFile(path, map[string]string{"name": "bad\xff"}, jsonSchemaNameExportsWebAuthn))

	data, err = os.ReadFile(path)
	require.NoError(t, err)

	assert.Contains(t, string(data), "\"name\":\"bad\ufffd\"")
}

func TestInjectJSONSchema(t *testing.T) {
	t.Run("ShouldInjectIntoStruct", func(t *testing.T) {
		type payload struct {
			Foo string `json:"foo"`
		}

		out, err := exportJSONFileInjectJSONSchema("export.test", payload{Foo: "bar"})

		require.NoError(t, err)

		m, ok := out.(map[string]any)
		require.True(t, ok)

		assert.Equal(t, "bar", m["foo"])
		assert.Equal(t, "https://www.authelia.com/schemas/latest/json-schema/export.test.json", m["$schema"])
	})

	t.Run("ShouldInjectIntoMap", func(t *testing.T) {
		out, err := exportJSONFileInjectJSONSchema("export.test", map[string]any{"a": 1, "b": "two"})

		require.NoError(t, err)

		m, ok := out.(map[string]any)
		require.True(t, ok)

		assert.Equal(t, "https://www.authelia.com/schemas/latest/json-schema/export.test.json", m["$schema"])
		assert.Equal(t, "two", m["b"])
	})

	t.Run("ShouldErrorOnNonObjectPayload", func(t *testing.T) {
		out, err := exportJSONFileInjectJSONSchema("export.test", []string{"a", "b"})

		assert.Nil(t, out)
		assert.ErrorContains(t, err, "payload is not a JSON object")
	})

	t.Run("ShouldErrorOnScalarPayload", func(t *testing.T) {
		out, err := exportJSONFileInjectJSONSchema("export.test", "string")

		assert.Nil(t, out)
		assert.ErrorContains(t, err, "payload is not a JSON object")
	})
}

func TestMarshal(t *testing.T) {
	type payload struct {
		WebAuthnCredentials []string `yaml:"webauthn_credentials" toml:"webauthn_credentials" json:"webauthn_credentials"`
	}

	v := payload{WebAuthnCredentials: []string{"alpha", "beta"}}

	testCases := []struct {
		name       string
		extension  string
		schemaName string
		assertion  func(t *testing.T, contents string)
	}{
		{
			"ShouldWriteYAMLWithSchemaHeader",
			utils.ExtYML,
			"export.test",
			func(t *testing.T, contents string) {
				assert.Contains(t, contents, "# yaml-language-server: $schema=https://www.authelia.com/schemas/latest/json-schema/export.test.json")
				assert.Contains(t, contents, "webauthn_credentials:")
				assert.Contains(t, contents, "- alpha")
			},
		},
		{
			"ShouldWriteYAMLWithoutSchemaWhenNameEmpty",
			utils.ExtYML,
			"",
			func(t *testing.T, contents string) {
				assert.NotContains(t, contents, "yaml-language-server")
				assert.Contains(t, contents, "webauthn_credentials:")
			},
		},
		{
			"ShouldNotWriteTOMLWithSchemaHeader",
			utils.ExtTOML,
			"export.test",
			func(t *testing.T, contents string) {
				assert.NotContains(t, contents, "# yaml-language-server: $schema=https://www.authelia.com/schemas/latest/json-schema/export.test.json")
				assert.Contains(t, contents, "webauthn_credentials")
			},
		},
		{
			"ShouldWriteJSONWithSchemaProperty",
			utils.ExtJSON,
			"export.test",
			func(t *testing.T, contents string) {
				assert.NotContains(t, contents, "yaml-language-server")

				var m map[string]any

				require.NoError(t, json.Unmarshal([]byte(contents), &m))

				assert.Equal(t, "https://www.authelia.com/schemas/latest/json-schema/export.test.json", m["$schema"])
				assert.Equal(t, []any{"alpha", "beta"}, m["webauthn_credentials"])
			},
		},
		{
			"ShouldWriteJSONWithoutSchemaWhenNameEmpty",
			utils.ExtJSON,
			"",
			func(t *testing.T, contents string) {
				var m map[string]any

				require.NoError(t, json.Unmarshal([]byte(contents), &m))

				_, has := m["$schema"]
				assert.False(t, has)
				assert.Equal(t, []any{"alpha", "beta"}, m["webauthn_credentials"])
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			filename := filepath.Join(dir, "out"+tc.extension)

			require.NoError(t, exportFile(filename, v, tc.schemaName))

			data, err := os.ReadFile(filename)
			require.NoError(t, err)

			tc.assertion(t, string(data))
		})
	}

	t.Run("ShouldErrorOnJSONWithNonObjectPayload", func(t *testing.T) {
		dir := t.TempDir()
		filename := filepath.Join(dir, "out.json")

		err := exportFile(filename, []string{"a", "b"}, "export.test")

		assert.ErrorContains(t, err, "payload is not a JSON object")
	})
}

func TestGetCryptoHashGenerateMapFlagsFromUse(t *testing.T) {
	testCases := []struct {
		name         string
		use          string
		expectedKeys []string
		expectedNil  bool
	}{
		{
			"ShouldReturnArgon2Flags",
			cmdUseHashArgon2,
			[]string{cmdFlagNameVariant, cmdFlagNameIterations, cmdFlagNameMemory, cmdFlagNameParallelism, cmdFlagNameKeySize, cmdFlagNameSaltSize},
			false,
		},
		{
			"ShouldReturnSHA2CryptFlags",
			cmdUseHashSHA2Crypt,
			[]string{cmdFlagNameVariant, cmdFlagNameIterations, cmdFlagNameSaltSize},
			false,
		},
		{
			"ShouldReturnPBKDF2Flags",
			cmdUseHashPBKDF2,
			[]string{cmdFlagNameVariant, cmdFlagNameIterations, cmdFlagNameSaltSize},
			false,
		},
		{
			"ShouldReturnBcryptFlags",
			cmdUseHashBcrypt,
			[]string{cmdFlagNameVariant, cmdFlagNameCost},
			false,
		},
		{
			"ShouldReturnScryptFlags",
			cmdUseHashScrypt,
			[]string{cmdFlagNameVariant, cmdFlagNameIterations, cmdFlagNameBlockSize, cmdFlagNameParallelism, cmdFlagNameKeySize, cmdFlagNameSaltSize},
			false,
		},
		{
			"ShouldReturnNilForUnknown",
			"unknown",
			nil,
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := getCryptoHashGenerateMapFlagsFromUse(tc.use)

			if tc.expectedNil {
				assert.Nil(t, result)
			} else {
				require.NotNil(t, result)

				for _, key := range tc.expectedKeys {
					assert.Contains(t, result, key)
				}

				assert.Len(t, result, len(tc.expectedKeys))
			}
		})
	}
}

func TestNewHelpTopic(t *testing.T) {
	testCases := []struct {
		name  string
		topic string
		short string
		body  string
	}{
		{
			"ShouldCreateHelpTopic",
			"test-topic",
			"A test topic",
			"This is the body of the test topic.",
		},
		{
			"ShouldCreateAnotherHelpTopic",
			"another-topic",
			"Another topic",
			"Another body.",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := newHelpTopic(tc.topic, tc.short, tc.body)

			assert.Equal(t, tc.topic, cmd.Use)
			assert.Equal(t, tc.short, cmd.Short)
		})
	}
}

func TestCmdHelpTopic(t *testing.T) {
	parent := &cobra.Command{Use: "parent"}
	child := &cobra.Command{Use: "child"}

	parent.AddCommand(child)

	buf := new(bytes.Buffer)

	child.SetOut(buf)
	parent.SetOut(buf)

	cmdHelpTopic(child, "This is help body text.", "child")

	output := buf.String()

	assert.Contains(t, output, "Help Topic: child")
	assert.Contains(t, output, "This is help body text.")
}

func TestLoadXNormalizedValuesPaths(t *testing.T) {
	t.Run("ShouldHandleNoPaths", func(t *testing.T) {
		paths, err := loadXNormalizedValuesPaths(nil)

		assert.NoError(t, err)
		assert.Nil(t, paths)
	})

	t.Run("ShouldNormalizeRelativePaths", func(t *testing.T) {
		paths, err := loadXNormalizedValuesPaths([]string{"./values.yml", filepath.Join("sub", "values.json")})

		require.NoError(t, err)
		require.Len(t, paths, 2)

		for _, path := range paths {
			assert.True(t, filepath.IsAbs(path), "expected '%s' to be an absolute path", path)
		}

		assert.Equal(t, "values.yml", filepath.Base(paths[0]))
		assert.Equal(t, filepath.Join("sub", "values.json"), filepath.Join(filepath.Base(filepath.Dir(paths[1])), filepath.Base(paths[1])))
	})

	t.Run("ShouldSkipEmptyPaths", func(t *testing.T) {
		paths, err := loadXNormalizedValuesPaths([]string{"./values.yml", "", " "})

		require.NoError(t, err)
		require.Len(t, paths, 1)
		assert.Equal(t, "values.yml", filepath.Base(paths[0]))
	})

	t.Run("ShouldNotModifyAbsolutePaths", func(t *testing.T) {
		expected := filepath.Join(t.TempDir(), "values.yml")

		paths, err := loadXNormalizedValuesPaths([]string{expected})

		require.NoError(t, err)
		assert.Equal(t, []string{expected}, paths)
	})
}

func TestLoadXEnvCLIConfigValues(t *testing.T) {
	testCases := []struct {
		name string
		env  map[string]string
		err  string
	}{
		{
			"ShouldSucceedDefaults",
			nil,
			"",
		},
		{
			"ShouldErrInvalidFilter",
			map[string]string{cmdFlagEnvNameConfigFilters: "invalidfilter"},
			"error occurred loading configuration: flag '--config.filters' is invalid:",
		},
		{
			"ShouldErrInvalidValuesFile",
			map[string]string{cmdFlagEnvNameConfigFilters: "template", cmdFlagEnvNameConfigFiltersValues: "./this-file-does-not-exist.yml"},
			"error occurred loading configuration: flag '--config.filters.values' is invalid: error reading values file:",
		},
		{
			"ShouldNotErrEmptyValuesFileEntries",
			map[string]string{cmdFlagEnvNameConfigFilters: "template", cmdFlagEnvNameConfigFiltersValues: ","},
			"",
		},
		{
			"ShouldNotErrInvalidValuesFileWithoutFilterWhichUtilizesValues",
			map[string]string{cmdFlagEnvNameConfigFiltersValues: "./this-file-does-not-exist.yml"},
			"",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := &cobra.Command{}
			cmd.Flags().StringSlice(cmdFlagNameConfig, []string{}, "")
			cmd.Flags().StringSlice(cmdFlagNameConfigFilters, nil, "")
			cmd.Flags().StringSlice(cmdFlagNameConfigFiltersValues, nil, "")
			cmd.Flags().String(cmdFlagNameConfigFiltersTemplateDelimiterLeft, "", "")
			cmd.Flags().String(cmdFlagNameConfigFiltersTemplateDelimiterRight, "", "")

			for k, v := range tc.env {
				t.Setenv(k, v)
			}

			configs, filters, err := loadXEnvCLIConfigValues(cmd, schema.NewStructValidator())

			if tc.err == "" {
				assert.NoError(t, err)

				_ = configs
				_ = filters
			} else {
				assert.ErrorContains(t, err, tc.err)
			}
		})
	}

	t.Run("ShouldErrorOnInvalidConfigFlagType", func(t *testing.T) {
		cmd := &cobra.Command{}
		cmd.Flags().Bool(cmdFlagNameConfig, false, "")

		_, _, err := loadXEnvCLIConfigValues(cmd, schema.NewStructValidator())

		assert.ErrorContains(t, err, "trying to get stringSlice value of flag of type bool")
	})

	t.Run("ShouldErrorOnOverlappingNormalizedPaths", func(t *testing.T) {
		dir := t.TempDir()
		file := filepath.Join(dir, "config.yml")

		require.NoError(t, os.WriteFile(file, []byte("---\n"), 0600))

		cmd := &cobra.Command{}
		cmd.Flags().StringSlice(cmdFlagNameConfig, nil, "")
		cmd.Flags().StringSlice(cmdFlagNameConfigFilters, nil, "")
		cmd.Flags().String(cmdFlagNameConfigFiltersTemplateDelimiterLeft, "", "")
		cmd.Flags().String(cmdFlagNameConfigFiltersTemplateDelimiterRight, "", "")

		require.NoError(t, cmd.Flags().Set(cmdFlagNameConfig, file))
		require.NoError(t, cmd.Flags().Set(cmdFlagNameConfig, dir))

		_, _, err := loadXEnvCLIConfigValues(cmd, schema.NewStructValidator())

		assert.ErrorContains(t, err, "is in that directory which is not supported")
	})

	t.Run("ShouldErrorOnInvalidFiltersFlagType", func(t *testing.T) {
		cmd := &cobra.Command{}
		cmd.Flags().StringSlice(cmdFlagNameConfig, nil, "")
		cmd.Flags().Bool(cmdFlagNameConfigFilters, false, "")

		_, _, err := loadXEnvCLIConfigValues(cmd, schema.NewStructValidator())

		assert.ErrorContains(t, err, "trying to get stringSlice value of flag of type bool")
	})

	t.Run("ShouldErrorOnInvalidLeftDelimiterFlagType", func(t *testing.T) {
		cmd := &cobra.Command{}
		cmd.Flags().StringSlice(cmdFlagNameConfig, nil, "")
		cmd.Flags().StringSlice(cmdFlagNameConfigFilters, nil, "")
		cmd.Flags().Bool(cmdFlagNameConfigFiltersTemplateDelimiterLeft, false, "")

		_, _, err := loadXEnvCLIConfigValues(cmd, schema.NewStructValidator())

		assert.ErrorContains(t, err, "trying to get string value of flag of type bool")
	})

	t.Run("ShouldErrorOnInvalidRightDelimiterFlagType", func(t *testing.T) {
		cmd := &cobra.Command{}
		cmd.Flags().StringSlice(cmdFlagNameConfig, nil, "")
		cmd.Flags().StringSlice(cmdFlagNameConfigFilters, nil, "")
		cmd.Flags().String(cmdFlagNameConfigFiltersTemplateDelimiterLeft, "", "")
		cmd.Flags().Bool(cmdFlagNameConfigFiltersTemplateDelimiterRight, false, "")

		_, _, err := loadXEnvCLIConfigValues(cmd, schema.NewStructValidator())

		assert.ErrorContains(t, err, "trying to get string value of flag of type bool")
	})

	newDeprecatedFiltersCmd := func() *cobra.Command {
		cmd := &cobra.Command{}
		cmd.Flags().StringSlice(cmdFlagNameConfig, nil, "")
		cmd.Flags().StringSlice(cmdFlagNameConfigFilters, nil, "")
		cmd.Flags().StringSlice(cmdFlagNameConfigExpFilters, nil, "")
		cmd.Flags().StringSlice(cmdFlagNameConfigFiltersValues, nil, "")
		cmd.Flags().String(cmdFlagNameConfigFiltersTemplateDelimiterLeft, "", "")
		cmd.Flags().String(cmdFlagNameConfigFiltersTemplateDelimiterRight, "", "")

		return cmd
	}

	t.Run("ShouldAcceptDeprecatedFiltersFlagWithWarning", func(t *testing.T) {
		cmd := newDeprecatedFiltersCmd()

		require.NoError(t, cmd.Flags().Set(cmdFlagNameConfigExpFilters, "template"))

		val := schema.NewStructValidator()

		_, filters, err := loadXEnvCLIConfigValues(cmd, val)

		require.NoError(t, err)
		require.Len(t, filters, 1)
		assert.Equal(t, "template", filters[0].Name())

		require.Len(t, val.Warnings(), 1)
		assert.EqualError(t, val.Warnings()[0], "the '--config.experimental.filters' flag is deprecated and will be removed in a future release, it should be replaced with the '--config.filters' flag")
		assert.Len(t, val.Errors(), 0)
	})

	t.Run("ShouldPreferDeprecatedFiltersFlagOverEnvironment", func(t *testing.T) {
		t.Setenv(cmdFlagEnvNameConfigFilters, "invalid")

		cmd := newDeprecatedFiltersCmd()

		require.NoError(t, cmd.Flags().Set(cmdFlagNameConfigExpFilters, "template"))

		val := schema.NewStructValidator()

		_, filters, err := loadXEnvCLIConfigValues(cmd, val)

		require.NoError(t, err)
		require.Len(t, filters, 1)
		assert.Len(t, val.Warnings(), 1)
	})

	t.Run("ShouldErrorWhenDeprecatedAndCurrentFiltersFlagsAreBothSet", func(t *testing.T) {
		cmd := newDeprecatedFiltersCmd()

		require.NoError(t, cmd.Flags().Set(cmdFlagNameConfigFilters, "template"))
		require.NoError(t, cmd.Flags().Set(cmdFlagNameConfigExpFilters, "template"))

		val := schema.NewStructValidator()

		configs, filters, err := loadXEnvCLIConfigValues(cmd, val)

		assert.EqualError(t, err, "error occurred loading configuration: flag '--config.filters' and flag '--config.experimental.filters' can't be specified at the same time, the '--config.experimental.filters' flag is deprecated and should be removed")
		assert.Nil(t, configs)
		assert.Nil(t, filters)
		assert.Len(t, val.Warnings(), 0)
	})

	t.Run("ShouldNotWarnWithoutDeprecatedFiltersFlag", func(t *testing.T) {
		cmd := newDeprecatedFiltersCmd()

		require.NoError(t, cmd.Flags().Set(cmdFlagNameConfigFilters, "template"))

		val := schema.NewStructValidator()

		_, filters, err := loadXEnvCLIConfigValues(cmd, val)

		require.NoError(t, err)
		require.Len(t, filters, 1)
		assert.Len(t, val.Warnings(), 0)
	})

	t.Run("ShouldErrorOnInvalidDeprecatedFiltersFlagType", func(t *testing.T) {
		cmd := &cobra.Command{}
		cmd.Flags().StringSlice(cmdFlagNameConfig, nil, "")
		cmd.Flags().Bool(cmdFlagNameConfigExpFilters, false, "")

		require.NoError(t, cmd.Flags().Set(cmdFlagNameConfigExpFilters, "true"))

		_, _, err := loadXEnvCLIConfigValues(cmd, schema.NewStructValidator())

		assert.ErrorContains(t, err, "trying to get stringSlice value of flag of type bool")
	})

	t.Run("ShouldSucceedWithConfigFiles", func(t *testing.T) {
		dir := t.TempDir()

		configFile := filepath.Join(dir, "config.yml")

		require.NoError(t, os.WriteFile(configFile, []byte("---\n"), 0600))

		cmd := &cobra.Command{}
		cmd.Flags().StringSlice(cmdFlagNameConfig, nil, "")
		cmd.Flags().StringSlice(cmdFlagNameConfigFilters, nil, "")
		cmd.Flags().StringSlice(cmdFlagNameConfigFiltersValues, nil, "")
		cmd.Flags().String(cmdFlagNameConfigFiltersTemplateDelimiterRight, "", "")
		cmd.Flags().String(cmdFlagNameConfigFiltersTemplateDelimiterLeft, "", "")

		require.NoError(t, cmd.Flags().Set(cmdFlagNameConfig, configFile))

		configs, filters, err := loadXEnvCLIConfigValues(cmd, schema.NewStructValidator())

		assert.NoError(t, err)
		assert.Len(t, configs, 1)
		assert.Contains(t, configs[0], "config.yml")
		assert.NotNil(t, filters)
	})
}

type TestX509SystemCertPoolFactory struct {
	pool *x509.CertPool
	err  error
}

func (f *TestX509SystemCertPoolFactory) SystemCertPool() (*x509.CertPool, error) {
	return f.pool, f.err
}

type failingStringWriter struct {
	failAt int
	calls  int
}

func (w *failingStringWriter) WriteString(s string) (int, error) {
	defer func() { w.calls++ }()

	if w.calls == w.failAt {
		return 0, fmt.Errorf("write failed")
	}

	return len(s), nil
}

func TestExportJSONSchemaNamesArePublished(t *testing.T) {
	for _, name := range []string{jsonSchemaNameExportsTOTP, jsonSchemaNameExportsWebAuthn, jsonSchemaNameExportsIdentifiers} {
		t.Run(name, func(t *testing.T) {
			assert.FileExists(t, filepath.Join("..", "..", "docs", "static", "schemas", "latest", "json-schema", name+utils.ExtJSON))
		})
	}
}

func TestExportFileImportFileRoundTrip(t *testing.T) {
	createdAt := time.Date(2025, 4, 11, 4, 1, 31, 0, time.UTC)
	lastUsedAt := time.Date(2025, 4, 12, 4, 1, 31, 0, time.UTC)

	extensions := []string{utils.ExtYML, utils.ExtYAML, utils.ExtTOML, utils.ExtJSON}

	t.Run("TOTPConfigurations", func(t *testing.T) {
		expected := model.TOTPConfiguration{
			CreatedAt:  createdAt,
			LastUsedAt: sql.NullTime{Valid: true, Time: lastUsedAt},
			Username:   "john",
			Issuer:     "authelia.com",
			Algorithm:  "SHA1",
			Digits:     6,
			Period:     30,
			Secret:     []byte("abc123secret"),
		}

		for _, extension := range extensions {
			t.Run(extension, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "totp"+extension)

				export := model.TOTPConfigurationExport{TOTPConfigurations: []model.TOTPConfiguration{expected}}

				require.NoError(t, exportFile(path, export.ToData(), jsonSchemaNameExportsTOTP))

				data, err := os.ReadFile(path)
				require.NoError(t, err)

				assert.Contains(t, string(data), "totp_configurations")
				assert.Contains(t, string(data), "john")
				assert.Contains(t, string(data), base64.StdEncoding.EncodeToString(expected.Secret))

				imported := &model.TOTPConfigurationDataExport{}

				require.NoError(t, importFile(path, data, imported))

				actual, err := imported.ToExport()
				require.NoError(t, err)
				require.Len(t, actual.TOTPConfigurations, 1)

				config := actual.TOTPConfigurations[0]

				assert.Equal(t, expected.Username, config.Username)
				assert.Equal(t, expected.Issuer, config.Issuer)
				assert.Equal(t, expected.Algorithm, config.Algorithm)
				assert.Equal(t, expected.Digits, config.Digits)
				assert.Equal(t, expected.Period, config.Period)
				assert.Equal(t, expected.Secret, config.Secret)
				assert.True(t, expected.CreatedAt.Equal(config.CreatedAt))
				assert.True(t, expected.LastUsedAt.Time.Equal(config.LastUsedAt.Time))
			})
		}
	})

	t.Run("WebAuthnCredentials", func(t *testing.T) {
		expected := model.WebAuthnCredential{
			CreatedAt:         createdAt,
			LastUsedAt:        sql.NullTime{Valid: true, Time: lastUsedAt},
			RPID:              "example.com",
			Username:          "john",
			Description:       "Primary",
			KID:               model.NewBase64([]byte("abc")),
			AAGUID:            uuid.NullUUID{Valid: true, UUID: uuid.MustParse("6acf852c-884f-4e9d-b184-292afa670e37")},
			AttestationType:   "packed",
			AttestationFormat: "packed",
			Attachment:        "cross-platform",
			Transport:         "usb,nfc",
			SignCount:         5,
			Discoverable:      true,
			Present:           true,
			Verified:          true,
			PublicKey:         []byte("public key"),
			Attestation:       []byte("attestation"),
		}

		for _, extension := range extensions {
			t.Run(extension, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "webauthn"+extension)

				export := model.WebAuthnCredentialExport{WebAuthnCredentials: []model.WebAuthnCredential{expected}}

				require.NoError(t, exportFile(path, export.ToData(), jsonSchemaNameExportsWebAuthn))

				data, err := os.ReadFile(path)
				require.NoError(t, err)

				assert.Contains(t, string(data), "webauthn_credentials")
				assert.Contains(t, string(data), "6acf852c-884f-4e9d-b184-292afa670e37")
				assert.Contains(t, string(data), base64.StdEncoding.EncodeToString(expected.PublicKey))

				imported := &model.WebAuthnCredentialDataExport{}

				require.NoError(t, importFile(path, data, imported))

				actual, err := imported.ToExport()
				require.NoError(t, err)
				require.Len(t, actual.WebAuthnCredentials, 1)

				credential := actual.WebAuthnCredentials[0]

				assert.Equal(t, expected.RPID, credential.RPID)
				assert.Equal(t, expected.Username, credential.Username)
				assert.Equal(t, expected.Description, credential.Description)
				assert.Equal(t, expected.KID, credential.KID)
				assert.Equal(t, expected.AAGUID, credential.AAGUID)
				assert.Equal(t, expected.AttestationType, credential.AttestationType)
				assert.Equal(t, expected.AttestationFormat, credential.AttestationFormat)
				assert.Equal(t, expected.Attachment, credential.Attachment)
				assert.Equal(t, expected.Transport, credential.Transport)
				assert.Equal(t, expected.SignCount, credential.SignCount)
				assert.Equal(t, expected.Discoverable, credential.Discoverable)
				assert.Equal(t, expected.Present, credential.Present)
				assert.Equal(t, expected.Verified, credential.Verified)
				assert.Equal(t, expected.PublicKey, credential.PublicKey)
				assert.Equal(t, expected.Attestation, credential.Attestation)
				assert.True(t, expected.CreatedAt.Equal(credential.CreatedAt))
				assert.True(t, expected.LastUsedAt.Time.Equal(credential.LastUsedAt.Time))
			})
		}
	})

	t.Run("UserOpaqueIdentifiers", func(t *testing.T) {
		expected := model.UserOpaqueIdentifier{
			ID:         10,
			Service:    "openid",
			SectorID:   "",
			Username:   "john",
			Identifier: uuid.MustParse("33e517d6-806f-47cb-bf35-c047c199b0f6"),
		}

		for _, extension := range extensions {
			t.Run(extension, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "identifiers"+extension)

				export := model.UserOpaqueIdentifiersExport{Identifiers: []model.UserOpaqueIdentifier{expected}}

				require.NoError(t, exportFile(path, export, jsonSchemaNameExportsIdentifiers))

				data, err := os.ReadFile(path)
				require.NoError(t, err)

				assert.Contains(t, string(data), "identifiers")
				assert.Contains(t, string(data), "33e517d6-806f-47cb-bf35-c047c199b0f6")
				assert.NotContains(t, string(data), "ID", "the database identifier must not be included in the export")

				imported := &model.UserOpaqueIdentifiersExport{}

				require.NoError(t, importFile(path, data, imported))

				require.Len(t, imported.Identifiers, 1)

				assert.Equal(t, model.UserOpaqueIdentifier{
					Service:    expected.Service,
					SectorID:   expected.SectorID,
					Username:   expected.Username,
					Identifier: expected.Identifier,
				}, imported.Identifiers[0])
			})
		}
	})
}

func TestRootCmdDeprecatedFiltersFlagIsHidden(t *testing.T) {
	cmd := NewRootCmd()

	flag := cmd.PersistentFlags().Lookup(cmdFlagNameConfigExpFilters)

	require.NotNil(t, flag)
	assert.True(t, flag.Hidden)

	buf := new(bytes.Buffer)

	cmd.SetOut(buf)
	cmd.SetErr(buf)
	cmd.SetArgs([]string{"--help"})

	require.NoError(t, cmd.Execute())

	assert.NotContains(t, buf.String(), cmdFlagNameConfigExpFilters)
	assert.Contains(t, buf.String(), cmdFlagNameConfigFilters)
}
