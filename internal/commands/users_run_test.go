// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-ldap/ldap/v3"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"golang.org/x/text/language"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/cache"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/storage"
	"github.com/authelia/authelia/v4/internal/utils"
)

func TestConfigValidateAdministrationRunE(t *testing.T) {
	testCases := []struct {
		Name   string
		setup  func(ctx *CmdCtx)
		err    string
		expect func(t *testing.T, ctx *CmdCtx)
	}{
		{
			Name: "ShouldReturnExistingValidatorErrors",
			setup: func(ctx *CmdCtx) {
				ctx.cconfig.validator.Push(errors.New("existing error"))
			},
			err: "existing error",
		},
		{
			Name: "ShouldAggregateMultipleValidationErrors",
			setup: func(ctx *CmdCtx) {
				ctx.cconfig.validator.Push(errors.New("first"))
				ctx.cconfig.validator.Push(errors.New("second"))
			},
			err: "first, second",
		},
		{
			Name: "ShouldDefaultAdminGroupAndPass",
			setup: func(ctx *CmdCtx) {
				ctx.config.Administration.ElevatedSession.Characters = 8
			},
			expect: func(t *testing.T, ctx *CmdCtx) {
				assert.Equal(t, schema.DefaultAdministrationConfiguration.AdminGroup, ctx.config.Administration.AdminGroup)
			},
		},
		{
			Name: "ShouldNotRequireSecondFactorConfiguration",
			setup: func(ctx *CmdCtx) {
				ctx.config.Administration.Enabled = true
				ctx.config.Administration.EnableUserManagement = true
				ctx.config.Administration.ElevatedSession.Characters = 8
				ctx.config.Administration.ElevatedSession.RequireSecondFactor = true
				ctx.config.TOTP.Disable = true
				ctx.config.WebAuthn.Disable = true
				ctx.config.DuoAPI.Disable = true
			},
		},
		{
			Name: "ShouldErrorOnDisabledElevatedSessionReauthentication",
			setup: func(ctx *CmdCtx) {
				ctx.config.Administration.ElevatedSession.Characters = 8
				ctx.config.Administration.ElevatedSession.RequireReauthentication = schema.ElevatedSessionReauthenticationDisabled
			},
			err: "administration: elevated_session: option 'require_reauthentication' must not be 'disabled' as the administrator elevation always requires reauthentication: it must be one of 'password', 'second_factor', or 'any'",
		},
		{
			Name: "ShouldErrorOnUnknownElevatedSessionReauthentication",
			setup: func(ctx *CmdCtx) {
				ctx.config.Administration.ElevatedSession.Characters = 8
				ctx.config.Administration.ElevatedSession.RequireReauthentication = "sometimes"
			},
			err: "administration: elevated_session: option 'require_reauthentication' must be one of 'password', 'second_factor', or 'any' but it's configured as 'sometimes'",
		},
		{
			Name: "ShouldAcceptUnsetElevatedSessionReauthentication",
			setup: func(ctx *CmdCtx) {
				ctx.config.Administration.ElevatedSession.Characters = 8
			},
			expect: func(t *testing.T, ctx *CmdCtx) {
				assert.Equal(t, "", ctx.config.Administration.ElevatedSession.RequireReauthentication)
			},
		},
		{
			Name: "ShouldAggregateMultipleAdministrationErrors",
			setup: func(ctx *CmdCtx) {
				ctx.config.Administration.ElevatedSession.Characters = 5
				ctx.config.Administration.ElevatedSession.RequireReauthentication = "sometimes"
			},
			err: "administration: elevated_session: option 'characters' must be between 6 and 12 but it's configured as 5, administration: elevated_session: option 'require_reauthentication' must be one of 'password', 'second_factor', or 'any' but it's configured as 'sometimes'",
		},
		{
			Name: "ShouldErrorOnOutOfRangeElevatedSessionCharacters",
			err:  "administration: elevated_session: option 'characters' must be between 6 and 12 but it's configured as 0",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx := NewCmdCtx()
			ctx.cconfig = NewCmdCtxConfig()

			if tc.setup != nil {
				tc.setup(ctx)
			}

			err := ctx.ConfigValidateAdministrationRunE(nil, nil)

			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.err)
			}

			if tc.expect != nil {
				tc.expect(t, ctx)
			}
		})
	}
}

func TestConfigValidateUserBackendRunE(t *testing.T) {
	testCases := []struct {
		Name   string
		setup  func(t *testing.T, ctx *CmdCtx)
		err    string
		expect func(t *testing.T, ctx *CmdCtx)
	}{
		{
			Name: "ShouldReturnExistingValidatorErrors",
			setup: func(t *testing.T, ctx *CmdCtx) {
				ctx.cconfig.validator.Push(errors.New("existing error"))
			},
			err: "existing error",
		},
		{
			Name: "ShouldAggregateExistingValidatorErrors",
			setup: func(t *testing.T, ctx *CmdCtx) {
				ctx.cconfig.validator.Push(errors.New("first"))
				ctx.cconfig.validator.Push(errors.New("second"))
			},
			err: "first, second",
		},
		{
			Name: "ShouldAggregateMultipleBackendErrors",
			setup: func(t *testing.T, ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{Path: "/tmp/users.yml"}
				ctx.config.PasswordPolicy.ZXCVBN.Enabled = true
				ctx.config.PasswordPolicy.ZXCVBN.MinScore = 5
				ctx.config.PasswordPolicy.Standard.Enabled = true
				ctx.config.PasswordPolicy.Standard.MinLength = -1
			},
			err: "password_policy: only a single password policy mechanism can be specified, password_policy: standard: option 'min_length' must be greater than 0 but it's configured as -1, password_policy: zxcvbn: option 'min_score' is invalid: must be between 1 and 4 but it's configured as 5",
		},
		{
			Name: "ShouldErrorWhenNoBackendConfigured",
			err:  "authentication_backend: you must ensure either the 'file' or 'ldap' authentication backend is configured",
		},
		{
			Name: "ShouldValidateUserManagementWhenAdministrationDisabled",
			setup: func(t *testing.T, ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{
					Path: "/tmp/users.yml",
					UserManagement: schema.AuthenticationBackendFileUserManagement{
						RequiredAttributes: []string{"mail", "common_name"},
					},
				}
			},
			err: "authentication_backend: file: user_management: option 'required_attributes' contains the attribute 'common_name' which is not a supported attribute: supported attributes are the user attributes and the configured extra attributes prefixed with 'extra.'",
		},
		{
			Name: "ShouldNotDuplicateUserManagementErrorsWhenAdministrationEnabled",
			setup: func(t *testing.T, ctx *CmdCtx) {
				ctx.config.Administration = schema.Administration{Enabled: true, EnableUserManagement: true}
				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{
					Path: "/tmp/users.yml",
					UserManagement: schema.AuthenticationBackendFileUserManagement{
						RequiredAttributes: []string{"mail", "common_name"},
					},
				}
			},
			err: "authentication_backend: file: user_management: option 'required_attributes' contains the attribute 'common_name' which is not a supported attribute: supported attributes are the user attributes and the configured extra attributes prefixed with 'extra.'",
		},
		{
			Name: "ShouldDefaultObjectClasses",
			setup: func(t *testing.T, ctx *CmdCtx) {
				address, err := schema.NewAddress("ldap://127.0.0.1:389")
				require.NoError(t, err)

				ctx.config.AuthenticationBackend.LDAP = &schema.AuthenticationBackendLDAP{
					Implementation: schema.LDAPImplementationRFC2307bis,
					Address:        &schema.AddressLDAP{Address: *address},
					BaseDN:         "dc=example,dc=com",
					User:           "cn=admin,dc=example,dc=com",
					Password:       "password",
				}
			},
			expect: func(t *testing.T, ctx *CmdCtx) {
				assert.Equal(t, schema.DefaultLDAPAuthenticationBackendConfigurationImplementationRFC2307bis.UserManagement.UserObjectClasses, ctx.config.AuthenticationBackend.LDAP.UserManagement.UserObjectClasses)
				assert.Equal(t, schema.DefaultLDAPAuthenticationBackendConfigurationImplementationRFC2307bis.UserManagement.GroupObjectClasses, ctx.config.AuthenticationBackend.LDAP.UserManagement.GroupObjectClasses)
			},
		},
		{
			Name: "ShouldApplyDefaultPasswordPolicy",
			setup: func(t *testing.T, ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{Path: "/tmp/users.yml"}
				ctx.config.PasswordPolicy.Standard.Enabled = true
			},
			expect: func(t *testing.T, ctx *CmdCtx) {
				assert.Equal(t, schema.DefaultPasswordPolicyConfiguration.Standard.MinLength, ctx.config.PasswordPolicy.Standard.MinLength)
				assert.Equal(t, schema.DefaultPasswordPolicyConfiguration.Standard.MaxLength, ctx.config.PasswordPolicy.Standard.MaxLength)
			},
		},
		{
			Name: "ShouldErrorOnInvalidPasswordPolicy",
			setup: func(t *testing.T, ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{Path: "/tmp/users.yml"}
				ctx.config.PasswordPolicy.ZXCVBN.Enabled = true
				ctx.config.PasswordPolicy.ZXCVBN.MinScore = 5
			},
			err: "password_policy: zxcvbn: option 'min_score' is invalid: must be between 1 and 4 but it's configured as 5",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx := NewCmdCtx()
			ctx.cconfig = NewCmdCtxConfig()

			if tc.setup != nil {
				tc.setup(t, ctx)
			}

			err := ctx.ConfigValidateUserBackendRunE(nil, nil)

			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.err)
			}

			if tc.expect != nil {
				tc.expect(t, ctx)
			}
		})
	}
}

func TestLoadProvidersUserBackendRunE(t *testing.T) {
	testCases := []struct {
		Name   string
		config func(t *testing.T, ctx *CmdCtx) string
		err    string
		assert func(t *testing.T, ctx *CmdCtx, path string)
	}{
		{
			Name: "ShouldErrorWhenNoBackendConfigured",
			err:  "user management requires a configured authentication backend (file or ldap)",
		},
		{
			Name: "ShouldNotCreateMissingUsersFile",
			config: func(t *testing.T, ctx *CmdCtx) string {
				path := filepath.Join(t.TempDir(), "users.yml")

				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{Path: path}

				return path
			},
			err: "error occurred initializing the authentication backend: user authentication database file doesn't exist at path '{path}'",
			assert: func(t *testing.T, ctx *CmdCtx, path string) {
				_, err := os.Stat(path)
				assert.True(t, os.IsNotExist(err))
				assert.Nil(t, ctx.providers.UserProvider)
			},
		},
		{
			Name: "ShouldErrorWhenStartupCheckFails",
			config: func(t *testing.T, ctx *CmdCtx) string {
				path := filepath.Join(t.TempDir(), "users.yml")

				require.NoError(t, os.WriteFile(path, []byte("users: [not a map"), 0600))

				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{Path: path, Password: schema.DefaultCIPasswordConfig}

				return path
			},
			err: "error occurred initializing the authentication backend: error reading the authentication database: could not parse the YAML database: yaml: line 2: did not find expected ',' or ']'",
			assert: func(t *testing.T, ctx *CmdCtx, path string) {
				assert.NotNil(t, ctx.providers.UserProvider)
			},
		},
		{
			Name: "ShouldLoadExistingUsersFile",
			config: func(t *testing.T, ctx *CmdCtx) string {
				path := filepath.Join(t.TempDir(), "users.yml")

				require.NoError(t, os.WriteFile(path, testUserDatabaseContent, 0600))

				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{Path: path, Password: schema.DefaultCIPasswordConfig}

				return path
			},
			assert: func(t *testing.T, ctx *CmdCtx, path string) {
				assert.NotNil(t, ctx.providers.UserProvider)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx := NewCmdCtx()

			var path string

			if tc.config != nil {
				path = tc.config(t, ctx)
			}

			err := ctx.LoadProvidersUserBackendRunE(nil, nil)

			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, strings.ReplaceAll(tc.err, "{path}", path))
			}

			if tc.assert != nil {
				tc.assert(t, ctx, path)
			}
		})
	}
}

func TestUsersLoadUserBackendPreRunE(t *testing.T) {
	testCases := []struct {
		Name   string
		file   bool
		broken bool
		expect func(up *mocks.MockUserProvider, sp *mocks.MockStorage)
		err    string
	}{
		{
			Name:   "ShouldCloseBuiltBackendAndStorageWhenStartupCheckFails",
			file:   true,
			broken: true,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				sp.EXPECT().Close().Return(errors.New("close failed"))
			},
			err: "error occurred initializing the authentication backend: error reading the authentication database: could not parse the YAML database: yaml: line 2: did not find expected ',' or ']'\nerror occurred closing the storage provider: close failed",
		},
		{
			Name: "ShouldCloseStorageWhenUserBackendFails",
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				sp.EXPECT().Close().Return(nil)
			},
			err: "user management requires a configured authentication backend (file or ldap)",
		},
		{
			Name: "ShouldReturnStorageCloseErrorWhenUserBackendFails",
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				sp.EXPECT().Close().Return(errors.New("close failed"))
			},
			err: "user management requires a configured authentication backend (file or ldap)\nerror occurred closing the storage provider: close failed",
		},
		{
			Name: "ShouldNotCloseProvidersWhenUserBackendLoads",
			file: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			if tc.file {
				ctx.config = newTestFileAuthConfig(t)
			}

			if tc.broken {
				require.NoError(t, os.WriteFile(ctx.config.AuthenticationBackend.File.Path, []byte("users: [not a map"), 0600))
			}

			if tc.expect != nil {
				tc.expect(userProvider, storageProvider)
			}

			err := ctx.usersLoadUserBackendPreRunE(nil, nil)

			if tc.err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.err)
			}
		})
	}
}

func TestUsersCloseProviders(t *testing.T) {
	testCases := []struct {
		Name      string
		err       error
		userErr   error
		storeErr  error
		noStorage bool
		expected  string
	}{
		{
			Name: "ShouldReturnNilWhenNothingFails",
		},
		{
			Name:     "ShouldReturnOriginalErrorWhenCloseSucceeds",
			err:      errors.New("run failed"),
			expected: "run failed",
		},
		{
			Name:     "ShouldReturnUserProviderCloseError",
			userErr:  errors.New("unbind failed"),
			expected: "error occurred closing the authentication backend: unbind failed",
		},
		{
			Name:     "ShouldReturnStorageCloseError",
			storeErr: errors.New("close failed"),
			expected: "error occurred closing the storage provider: close failed",
		},
		{
			Name:     "ShouldJoinAllErrors",
			err:      errors.New("run failed"),
			userErr:  errors.New("unbind failed"),
			storeErr: errors.New("close failed"),
			expected: "run failed\nerror occurred closing the authentication backend: unbind failed\nerror occurred closing the storage provider: close failed",
		},
		{
			Name:      "ShouldSkipUnloadedStorage",
			err:       errors.New("run failed"),
			noStorage: true,
			expected:  "run failed",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			userProvider.EXPECT().Close().Return(tc.userErr)

			if tc.noStorage {
				ctx.providers.StorageProvider = nil
			} else {
				storageProvider.EXPECT().Close().Return(tc.storeErr)
			}

			err := ctx.usersCloseProviders(tc.err)

			if tc.expected == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.expected)
			}
		})
	}
}

func TestUsersSchemaPrintRunE(t *testing.T) {
	testCases := []struct {
		Name     string
		closeErr error
		err      string
	}{
		{
			Name: "ShouldPrintRequiredAttributesFirst",
		},
		{
			Name:     "ShouldReturnCloseError",
			closeErr: errors.New("unbind failed"),
			err:      "error occurred closing the authentication backend: unbind failed",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			ctx.providers.StorageProvider = nil

			userProvider.EXPECT().GetSupportedAttributes().Return(newTestSupportedAttributes())
			userProvider.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername, authentication.AttributePassword})
			userProvider.EXPECT().Close().Return(tc.closeErr)

			cmd, stdout, _ := newTestCmd(t)

			err := ctx.UsersSchemaPrintRunE()(cmd, nil)

			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.err)
			}

			out := stdout.String()
			assert.Contains(t, out, "Attribute")
			assert.Contains(t, out, "Label")
			assert.Contains(t, out, "Type")
			assert.Contains(t, out, "Required")
			assert.Contains(t, out, "Multi-Valued")
			assert.Contains(t, out, authentication.AttributeUsername)
			assert.Contains(t, out, "extra.employee_id")
			assert.Contains(t, out, "Cost Center")
			assert.Less(t, strings.Index(out, authentication.AttributeUsername), strings.Index(out, authentication.AttributeMail))
		})
	}
}

func TestUsersRunE(t *testing.T) {
	getFlags := func(cmd *cobra.Command) {
		cmd.Flags().String(cmdFlagNameFormat, cmdFlagValueFormatTable, "")
		cmd.Flags().StringSlice(cmdFlagNameFields, nil, "")
	}

	getNext := func(up *mocks.MockUserProvider) *gomock.Call {
		first := up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
		up.EXPECT().GetUser("john").Return(nil, errors.New("not found")).After(first)

		return first
	}

	listNext := func(up *mocks.MockUserProvider) *gomock.Call {
		first := up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
		up.EXPECT().ListUsers().Return(nil, errors.New("not found")).After(first)

		return first
	}

	addNext := func(up *mocks.MockUserProvider) *gomock.Call {
		first := up.EXPECT().GetRequiredAttributes().Return(nil)
		up.EXPECT().GetSupportedAttributes().Return(nil).After(first)

		return first
	}

	deleteNext := func(up *mocks.MockUserProvider) *gomock.Call {
		return up.EXPECT().GetUser("john").Return(nil, errors.New("not found"))
	}

	outdated := "command requires the use of a up to date schema version: storage schema outdated: version 0 is outdated please migrate to version 1 in order to use this command or use an older binary"

	testCases := []struct {
		Name     string
		runE     func(ctx *CmdCtx) CobraRunECmd
		flags    func(cmd *cobra.Command)
		next     func(up *mocks.MockUserProvider) *gomock.Call
		outdated bool
		err      string
	}{
		{
			Name:  "ShouldCheckSchemaForGet",
			runE:  func(ctx *CmdCtx) CobraRunECmd { return ctx.UsersGetRunE() },
			flags: getFlags,
			next:  getNext,
			err:   "error occurred retrieving user 'john': not found",
		},
		{
			Name:     "ShouldReturnSchemaErrorForGet",
			runE:     func(ctx *CmdCtx) CobraRunECmd { return ctx.UsersGetRunE() },
			flags:    getFlags,
			outdated: true,
			err:      outdated,
		},
		{
			Name:  "ShouldCheckSchemaForList",
			runE:  func(ctx *CmdCtx) CobraRunECmd { return ctx.UsersListRunE() },
			flags: getFlags,
			next:  listNext,
			err:   "error occurred retrieving user list: not found",
		},
		{
			Name:     "ShouldReturnSchemaErrorForList",
			runE:     func(ctx *CmdCtx) CobraRunECmd { return ctx.UsersListRunE() },
			flags:    getFlags,
			outdated: true,
			err:      outdated,
		},
		{
			Name: "ShouldCheckSchemaForAdd",
			runE: func(ctx *CmdCtx) CobraRunECmd { return ctx.UsersAddRunE() },
			next: addNext,
			err:  "username is required",
		},
		{
			Name:     "ShouldReturnSchemaErrorForAdd",
			runE:     func(ctx *CmdCtx) CobraRunECmd { return ctx.UsersAddRunE() },
			outdated: true,
			err:      outdated,
		},
		{
			Name: "ShouldCheckSchemaForDelete",
			runE: func(ctx *CmdCtx) CobraRunECmd { return ctx.UsersDeleteRunE() },
			next: deleteNext,
			err:  "not found",
		},
		{
			Name:     "ShouldReturnSchemaErrorForDelete",
			runE:     func(ctx *CmdCtx) CobraRunECmd { return ctx.UsersDeleteRunE() },
			outdated: true,
			err:      outdated,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			if tc.outdated {
				storageProvider.EXPECT().SchemaVersion(gomock.Any()).Return(0, nil)
				storageProvider.EXPECT().SchemaLatestVersion().Return(1, nil)
			} else {
				gomock.InOrder(
					storageProvider.EXPECT().SchemaVersion(gomock.Any()).Return(1, nil),
					storageProvider.EXPECT().SchemaLatestVersion().Return(1, nil),
					storageProvider.EXPECT().SchemaEncryptionCheckKey(gomock.Any(), false).Return(storage.EncryptionValidationResult{}, nil),
					tc.next(userProvider),
				)
			}

			userProvider.EXPECT().Close().Return(nil)
			storageProvider.EXPECT().Close().Return(nil)

			cmd, _, _ := newTestCmd(t)

			if tc.flags != nil {
				tc.flags(cmd)
			}

			assert.EqualError(t, tc.runE(ctx)(cmd, []string{"john"}), tc.err)
		})
	}
}

func TestUsersGetRunE(t *testing.T) {
	loggedIn := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	john := func() *authentication.UserDetailsExtended {
		return &authentication.UserDetailsExtended{
			UserDetails: &authentication.UserDetails{Username: "john", DisplayName: "John Doe", Emails: []string{"john@example.com"}},
			Password:    "secret",
		}
	}

	testCases := []struct {
		Name     string
		arg      string
		flags    map[string]string
		expect   func(up *mocks.MockUserProvider, sp *mocks.MockStorage)
		closeErr error
		err      string
		stdout   string
	}{
		{
			Name: "ShouldReturnUserWithDefaultFields",
			arg:  "john",
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername, authentication.AttributePassword, authentication.AttributeDisplayName})
				up.EXPECT().GetUser("john").Return(john(), nil)
				sp.EXPECT().LoadUserInfoAndMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, sql.ErrNoRows)
			},
			stdout: "+----------+--------------+\n| Username | Display Name |\n+----------+--------------+\n| john     | John Doe     |\n+----------+--------------+\n",
		},
		{
			Name: "ShouldResolveBareRequiredExtraInDefaultFields",
			arg:  "john",
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				user := john()
				user.Extra = map[string]any{"employee_id": "123"}

				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername, "employee_id"})
				up.EXPECT().GetSupportedAttributes().Return(newTestSupportedAttributes())
				up.EXPECT().GetUser("john").Return(user, nil)
				sp.EXPECT().LoadUserInfoAndMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, sql.ErrNoRows)
			},
			stdout: "+----------+-------------+\n| Username | Employee Id |\n+----------+-------------+\n| john     | 123         |\n+----------+-------------+\n",
		},
		{
			Name:  "ShouldIncludeMetadataInJSON",
			arg:   "JOHN",
			flags: map[string]string{cmdFlagNameFormat: cmdFlagValueFormatJSON},
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
				up.EXPECT().GetUser("JOHN").Return(john(), nil)
				sp.EXPECT().LoadUserInfoAndMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{Username: "john", Method: "totp", HasTOTP: true, LastLoggedIn: &loggedIn}, nil)
			},
			stdout: "[\n  {\n    \"display_name\": \"John Doe\",\n    \"has_duo\": false,\n    \"has_totp\": true,\n    \"has_webauthn\": false,\n    \"last_logged_in\": \"2026-01-02T03:04:05Z\",\n    \"mail\": [\n      \"john@example.com\"\n    ],\n    \"method\": \"totp\",\n    \"username\": \"john\"\n  }\n]\n",
		},
		{
			Name: "ShouldReturnMetadataError",
			arg:  "john",
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
				up.EXPECT().GetUser("john").Return(john(), nil)
				sp.EXPECT().LoadUserInfoAndMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, errors.New("database locked"))
			},
			err: "error occurred retrieving metadata for user 'john': database locked",
		},
		{
			Name:  "ShouldRenderSelectedFields",
			arg:   "john",
			flags: map[string]string{cmdFlagNameFields: "mail,username"},
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetSupportedAttributes().Return(newTestSupportedAttributes())
				up.EXPECT().GetUser("john").Return(john(), nil)
				sp.EXPECT().LoadUserInfoAndMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, sql.ErrNoRows)
			},
			stdout: "+------------------+----------+\n| Email            | Username |\n+------------------+----------+\n| john@example.com | john     |\n+------------------+----------+\n",
		},
		{
			Name:  "ShouldRejectUnsupportedField",
			arg:   "john",
			flags: map[string]string{cmdFlagNameFields: "not_a_real_field"},
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetSupportedAttributes().Return(newTestSupportedAttributes())
			},
			err: "field 'not_a_real_field' is not supported by the configured authentication backend",
		},
		{
			Name:  "ShouldRejectPasswordField",
			arg:   "john",
			flags: map[string]string{cmdFlagNameFields: "username,password"},
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetSupportedAttributes().Return(newTestSupportedAttributes())
			},
			err: "field 'password' cannot be displayed",
		},
		{
			Name:  "ShouldRejectUnknownFormat",
			arg:   "john",
			flags: map[string]string{cmdFlagNameFormat: "yaml"},
			err:   "flag '--format' with value 'yaml' is invalid, must be one of 'table' or 'json'",
		},
		{
			Name:  "ShouldRejectJSONFormatWithFields",
			arg:   "john",
			flags: map[string]string{cmdFlagNameFormat: cmdFlagValueFormatJSON, cmdFlagNameFields: authentication.AttributeUsername},
			err:   "flag '--fields' cannot be used with '--format json'",
		},
		{
			Name: "ShouldWrapProviderError",
			arg:  "ghost",
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
				up.EXPECT().GetUser("ghost").Return(nil, errors.New("not found"))
			},
			err: "error occurred retrieving user 'ghost': not found",
		},
		{
			Name: "ShouldReturnCloseError",
			arg:  "john",
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
				up.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				sp.EXPECT().LoadUserInfoAndMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, sql.ErrNoRows)
			},
			closeErr: errors.New("close failed"),
			err:      "error occurred closing the storage provider: close failed",
			stdout:   "+----------+\n| Username |\n+----------+\n| john     |\n+----------+\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			expectCheckSchemaSuccess(storageProvider)
			userProvider.EXPECT().Close().Return(nil)
			storageProvider.EXPECT().Close().Return(tc.closeErr)

			if tc.expect != nil {
				tc.expect(userProvider, storageProvider)
			}

			cmd, stdout, _ := newTestCmd(t)
			cmd.Flags().String(cmdFlagNameFormat, cmdFlagValueFormatTable, "")
			cmd.Flags().StringSlice(cmdFlagNameFields, nil, "")

			for name, value := range tc.flags {
				require.NoError(t, cmd.Flags().Set(name, value))
			}

			err := ctx.UsersGetRunE()(cmd, []string{tc.arg})

			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.err)
			}

			assert.Equal(t, tc.stdout, stdout.String())
		})
	}
}

func TestUsersListRunE(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	users := func() []authentication.UserDetailsExtended {
		return []authentication.UserDetailsExtended{
			{UserDetails: &authentication.UserDetails{Username: "john", DisplayName: "John Doe"}, Password: "secret"},
			{UserDetails: &authentication.UserDetails{Username: "harry", DisplayName: "Harry Potter"}, Password: "secret"},
		}
	}

	testCases := []struct {
		Name         string
		flags        map[string]string
		stringFields bool
		expect       func(up *mocks.MockUserProvider, sp *mocks.MockStorage)
		closeErr     error
		err          string
		stdout       string
	}{
		{
			Name: "ShouldListUsersWithDefaultFields",
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername, authentication.AttributePassword, authentication.AttributeDisplayName})
				up.EXPECT().ListUsers().Return(users(), nil)
				sp.EXPECT().LoadAllUserInfoAndMetadata(gomock.Any()).Return(nil, nil)
			},
			stdout: "+----------+--------------+\n| Username | Display Name |\n+----------+--------------+\n| john     | John Doe     |\n| harry    | Harry Potter |\n+----------+--------------+\n",
		},
		{
			Name:  "ShouldIncludeMetadataInJSON",
			flags: map[string]string{cmdFlagNameFormat: cmdFlagValueFormatJSON},
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
				up.EXPECT().ListUsers().Return(users(), nil)
				sp.EXPECT().LoadAllUserInfoAndMetadata(gomock.Any()).Return([]model.UserInfo{{Username: "harry", HasWebAuthn: true, UserCreatedAt: &created}}, nil)
			},
			stdout: "[\n  {\n    \"display_name\": \"John Doe\",\n    \"has_duo\": false,\n    \"has_totp\": false,\n    \"has_webauthn\": false,\n    \"username\": \"john\"\n  },\n  {\n    \"display_name\": \"Harry Potter\",\n    \"has_duo\": false,\n    \"has_totp\": false,\n    \"has_webauthn\": true,\n    \"user_created_at\": \"2026-01-02T03:04:05Z\",\n    \"username\": \"harry\"\n  }\n]\n",
		},
		{
			Name: "ShouldReturnMetadataError",
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
				up.EXPECT().ListUsers().Return(users(), nil)
				sp.EXPECT().LoadAllUserInfoAndMetadata(gomock.Any()).Return(nil, errors.New("database locked"))
			},
			err: "error occurred retrieving user metadata: database locked",
		},
		{
			Name:  "ShouldRejectPasswordField",
			flags: map[string]string{cmdFlagNameFields: "password"},
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetSupportedAttributes().Return(newTestSupportedAttributes())
			},
			err: "field 'password' cannot be displayed",
		},
		{
			Name:  "ShouldRejectUnknownFormat",
			flags: map[string]string{cmdFlagNameFormat: "csv"},
			err:   "flag '--format' with value 'csv' is invalid, must be one of 'table' or 'json'",
		},
		{
			Name:         "ShouldErrorWhenFieldsFlagIsNotAList",
			stringFields: true,
			flags:        map[string]string{cmdFlagNameFields: "username"},
			err:          "trying to get stringSlice value of flag of type string",
		},
		{
			Name: "ShouldWrapProviderError",
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
				up.EXPECT().ListUsers().Return(nil, errors.New("boom"))
			},
			err: "error occurred retrieving user list: boom",
		},
		{
			Name: "ShouldReturnCloseError",
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
				up.EXPECT().ListUsers().Return(users(), nil)
				sp.EXPECT().LoadAllUserInfoAndMetadata(gomock.Any()).Return(nil, nil)
			},
			closeErr: errors.New("close failed"),
			err:      "error occurred closing the storage provider: close failed",
			stdout:   "+----------+\n| Username |\n+----------+\n| john     |\n| harry    |\n+----------+\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			expectCheckSchemaSuccess(storageProvider)
			userProvider.EXPECT().Close().Return(nil)
			storageProvider.EXPECT().Close().Return(tc.closeErr)

			if tc.expect != nil {
				tc.expect(userProvider, storageProvider)
			}

			cmd, stdout, _ := newTestCmd(t)
			cmd.Flags().String(cmdFlagNameFormat, cmdFlagValueFormatTable, "")

			if tc.stringFields {
				cmd.Flags().String(cmdFlagNameFields, "", "")
			} else {
				cmd.Flags().StringSlice(cmdFlagNameFields, nil, "")
			}

			for name, value := range tc.flags {
				require.NoError(t, cmd.Flags().Set(name, value))
			}

			err := ctx.UsersListRunE()(cmd, nil)

			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.err)
			}

			assert.Equal(t, tc.stdout, stdout.String())
		})
	}
}

func TestUsersResolveRequiredAttributes(t *testing.T) {
	supported := map[string]authentication.UserManagementAttributeMetadata{
		authentication.AttributeUsername:                        {},
		authentication.AttributeFamilyName:                      {},
		authentication.PrefixAttributeExtra + "employee_number": {},
		"cost_center": {},
	}

	testCases := []struct {
		Name     string
		required []string
		expected []string
	}{
		{
			Name:     "ShouldKeepBuiltInAttributes",
			required: []string{authentication.AttributeUsername, authentication.AttributePassword, authentication.AttributeFamilyName},
			expected: []string{authentication.AttributeUsername, authentication.AttributePassword, authentication.AttributeFamilyName},
		},
		{
			Name:     "ShouldPrefixBareExtraAttributes",
			required: []string{authentication.AttributeUsername, "employee_number"},
			expected: []string{authentication.AttributeUsername, authentication.PrefixAttributeExtra + "employee_number"},
		},
		{
			Name:     "ShouldKeepPrefixedExtraAttributes",
			required: []string{authentication.PrefixAttributeExtra + "employee_number"},
			expected: []string{authentication.PrefixAttributeExtra + "employee_number"},
		},
		{
			Name:     "ShouldKeepSupportedNames",
			required: []string{"cost_center"},
			expected: []string{"cost_center"},
		},
		{
			Name:     "ShouldKeepUnsupportedNames",
			required: []string{"unknown"},
			expected: []string{"unknown"},
		},
		{
			Name:     "ShouldHandleNil",
			required: nil,
			expected: []string{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.expected, usersResolveRequiredAttributes(tc.required, supported))
		})
	}
}

func TestFormatUserOutput(t *testing.T) {
	website, err := url.Parse("https://example.com/site")
	require.NoError(t, err)

	picture, err := url.Parse("https://example.com/pic.png")
	require.NoError(t, err)

	locale := language.MustParse("en-AU")

	testCases := []struct {
		Name        string
		setup       func(users []authentication.UserDetailsExtended)
		writer      io.Writer
		fields      []string
		format      string
		contains    []string
		notContains []string
		errRegexp   string
		expected    string
		err         string
	}{
		{
			Name:        "ShouldEncodeJSONAndStripEmptyFields",
			format:      cmdFlagValueFormatJSON,
			contains:    []string{`"username": "john"`},
			notContains: []string{`"middle_name"`},
		},
		{
			Name: "ShouldPreserveIntegerPrecisionInJSON",
			setup: func(users []authentication.UserDetailsExtended) {
				users[0].Extra = map[string]any{"employee_number": int64(9007199254740993)}
			},
			format:   cmdFlagValueFormatJSON,
			contains: []string{`"employee_number": 9007199254740993`},
		},
		{
			Name:   "ShouldRenderTableWithKnownAndExtraFields",
			format: cmdFlagValueFormatTable,
			fields: []string{
				authentication.AttributeUsername,
				authentication.AttributeDisplayName,
				authentication.AttributeMail,
				authentication.AttributeGroups,
				authentication.AttributeGivenName,
				authentication.AttributeFamilyName,
				authentication.AttributeProfile,
				"extra.employee_id",
				"extra.unknown_field",
			},
			contains: []string{"john", "John Doe", "john@example.com", "admins", "123", "https://example.com/john"},
		},
		{
			Name:     "ShouldFallBackToGeneratedLabelForUnknownField",
			format:   cmdFlagValueFormatTable,
			fields:   []string{"extra.employee_id"},
			contains: []string{"Employee Id"},
		},
		{
			Name: "ShouldJoinMultiValuedExtras",
			setup: func(users []authentication.UserDetailsExtended) {
				users[0].Extra = map[string]any{"any_tags": []any{"a", 2, "c"}, "string_tags": []string{"x", "y"}, "scalar": 7}
			},
			format: cmdFlagValueFormatTable,
			fields: []string{"extra.any_tags", "extra.string_tags", "extra.scalar"},
			expected: "" +
				"+----------+-------------+--------+\n" +
				"| Any Tags | String Tags | Scalar |\n" +
				"+----------+-------------+--------+\n" +
				"| a, 2, c  | x, y        | 7      |\n" +
				"+----------+-------------+--------+\n",
		},
		{
			Name: "ShouldRenderEveryKnownField",
			setup: func(users []authentication.UserDetailsExtended) {
				users[0].MiddleName = "Mid"
				users[0].CommonName = "John Common"
				users[0].Nickname = "Johnny"
				users[0].Gender = "male"
				users[0].Birthdate = "1990-01-02"
				users[0].Website = website
				users[0].Picture = picture
				users[0].ZoneInfo = "Australia/Melbourne"
				users[0].Locale = &locale
				users[0].PhoneNumber = "+61400000000"
				users[0].PhoneExtension = "123"
				users[0].Address = &authentication.UserDetailsAddress{StreetAddress: "1 Main St", Locality: "Melbourne", Region: "VIC", PostalCode: "3000", Country: "AU"}
			},
			format: cmdFlagValueFormatTable,
			fields: []string{
				authentication.AttributeMiddleName,
				authentication.AttributeCommonName,
				authentication.AttributeNickname,
				authentication.AttributeGender,
				authentication.AttributeBirthdate,
				authentication.AttributeWebsite,
				authentication.AttributePicture,
				authentication.AttributeZoneInfo,
				authentication.AttributeLocale,
				authentication.AttributePhoneNumber,
				authentication.AttributePhoneExtension,
				authentication.AttributeAddressStreetAddress,
				authentication.AttributeAddressLocality,
				authentication.AttributeAddressRegion,
				authentication.AttributeAddressPostalCode,
				authentication.AttributeAddressCountry,
			},
			contains: []string{"Mid", "John Common", "Johnny", "male", "1990-01-02", "https://example.com/site", "https://example.com/pic.png", "Australia/Melbourne", "en-AU", "+61400000000", "123", "1 Main St", "Melbourne", "VIC", "3000", "AU"},
		},
		{
			Name: "ShouldReplaceInvalidUTF8",
			setup: func(users []authentication.UserDetailsExtended) {
				users[0].Extra = map[string]any{"site": "bad\xff"}
			},
			format:   cmdFlagValueFormatJSON,
			contains: []string{"\"site\": \"bad\ufffd\""},
		},
		{
			Name: "ShouldRetainNumberPrecision",
			setup: func(users []authentication.UserDetailsExtended) {
				users[0].Extra = map[string]any{"id": int64(math.MaxInt64), "nested": map[string]any{"ids": []any{uint64(math.MaxUint64)}}}
			},
			format:   cmdFlagValueFormatJSON,
			contains: []string{`"id": 9223372036854775807`, `18446744073709551615`},
		},
		{
			Name: "ShouldReturnErrorWhenUserCannotBeEncodedAsJSON",
			setup: func(users []authentication.UserDetailsExtended) {
				users[0].Extra = map[string]any{"bad": make(chan int)}
			},
			format:    cmdFlagValueFormatJSON,
			errRegexp: `^error occurred encoding users as JSON: json: .+ within "/extra/bad"`,
		},
		{
			Name:   "ShouldReturnErrorWhenWriterFailsWritingJSON",
			writer: errWriter{},
			format: cmdFlagValueFormatJSON,
			err:    "error occurred encoding users as JSON: write failed",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			users := newTestFormatUsers(t)

			if tc.setup != nil {
				tc.setup(users)
			}

			var buf bytes.Buffer

			var writer io.Writer = &buf

			if tc.writer != nil {
				writer = tc.writer
			}

			err := FormatUserOutput(writer, users, tc.fields, tc.format)

			if tc.errRegexp != "" {
				require.Error(t, err)
				assert.Regexp(t, tc.errRegexp, err.Error())

				return
			}

			if tc.err != "" {
				assert.EqualError(t, err, tc.err)

				return
			}

			require.NoError(t, err)

			if tc.expected != "" {
				assert.Equal(t, tc.expected, buf.String())
			}

			for _, value := range tc.contains {
				assert.Contains(t, buf.String(), value)
			}

			for _, value := range tc.notContains {
				assert.NotContains(t, buf.String(), value)
			}
		})
	}
}

func TestAttributeFieldLabel(t *testing.T) {
	testCases := []struct {
		Name     string
		field    string
		expected string
	}{
		{Name: "ShouldTitleCaseSingleWord", field: "gender", expected: "Gender"},
		{Name: "ShouldTitleCaseSnakeCase", field: "phone_number", expected: "Phone Number"},
		{Name: "ShouldStripExtraPrefix", field: "extra.employee_id", expected: "Employee Id"},
		{Name: "ShouldTitleCaseNonASCII", field: "extra.élan_ǆungla", expected: "Élan ǅungla"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.expected, attributeFieldLabel(tc.field))
		})
	}
}

func TestUsersAddRunE(t *testing.T) {
	john := authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}, Password: "apple123"}
	johnFull := authentication.UserDetailsExtended{
		UserDetails: &authentication.UserDetails{Username: "John", DisplayName: "John Doe", Emails: []string{"john@example.com"}, Groups: []string{"dev"}},
		Password:    "apple123",
	}
	canonical := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}
	rollbackErr := errors.Join(errors.New("failed to assign groups for user 'john': denied"), errors.New("failed to remove user 'john' after group assignment failure, the disabled entry 'cn=john,ou=users,dc=example,dc=com' was left behind: no"))

	testCases := []struct {
		Name        string
		payload     string
		interactive bool
		user        *authentication.UserDetailsExtended
		setup       func(ctx *CmdCtx)
		expect      func(up *mocks.MockUserProvider, sp *mocks.MockStorage)
		closeErr    error
		err         string
		stdout      string
		stderr      string
	}{
		{
			Name: "ShouldCreateUserFromJSONStdin",
			user: &johnFull,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				gomock.InOrder(
					up.EXPECT().ListGroups().Return([]string{"dev"}, nil),
					up.EXPECT().ValidateUserData(gomock.Any()).Return(nil),
					up.EXPECT().AddUser(gomock.Any()).DoAndReturn(func(user *authentication.UserDetailsExtended) error {
						assert.Equal(t, "John", user.Username)
						assert.Equal(t, "John Doe", user.DisplayName)
						assert.Equal(t, []string{"john@example.com"}, user.Emails)
						assert.Equal(t, []string{"dev"}, user.Groups)
						assert.Equal(t, "apple123", user.Password)

						return nil
					}),
					up.EXPECT().GetUser("John").Return(canonical, nil),
					sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, sql.ErrNoRows),
					sp.EXPECT().CreateNewUserMetadata(gomock.Any(), "john").Return(nil),
				)
			},
			stdout: "Successfully created user 'john'.\n",
		},
		{
			Name: "ShouldSkipMetadataCreationWhenAlreadyExists",
			user: &john,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(nil)
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, nil)
			},
			stdout: "Successfully created user 'john'.\n",
		},
		{
			Name: "ShouldCreateMetadataOnce",
			user: &john,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil).Times(1)
				up.EXPECT().AddUser(gomock.Any()).Return(nil).Times(1)
				up.EXPECT().GetUser("john").Return(canonical, nil).Times(1)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, sql.ErrNoRows).Times(1)
				sp.EXPECT().CreateNewUserMetadata(gomock.Any(), "john").Return(nil).Times(1)
			},
			stdout: "Successfully created user 'john'.\n",
		},
		{
			Name:    "ShouldErrorOnMalformedJSON",
			payload: "{not-json",
			err:     "error parsing user JSON: jsontext: invalid character 'o' in literal null (expecting 'u') after offset 2",
		},
		{
			Name:    "ShouldRejectUnknownJSONField",
			payload: `{"username":"john","password":"apple123","emails":["john@example.com"]}`,
			err:     "error parsing user JSON: unknown field 'emails'",
		},
		{
			Name:    "ShouldRejectUnknownJSONFields",
			payload: `{"username":"john","password":"apple123","last_logged_in":"2026-01-01T00:00:00Z","displayName":"John"}`,
			err:     "error parsing user JSON: unknown fields 'displayName', 'last_logged_in'",
		},
		{
			Name:    "ShouldRejectUnknownJSONAddressField",
			payload: `{"username":"john","password":"apple123","address":{"locality":"Anytown","city":"Anytown"}}`,
			err:     "error parsing user JSON: unknown field 'address.city'",
		},
		{
			Name:    "ShouldRejectNonObjectJSONAddress",
			payload: `{"username":"john","password":"apple123","address":"1 Main St"}`,
			err:     "error parsing user JSON: invalid address: json: cannot unmarshal JSON string into Go map[string]jsontext.Value",
		},
		{
			Name:    "ShouldAcceptKnownJSONAddressFields",
			payload: `{"username":"john","password":"apple123","address":{"street_address":"1 Main St","locality":"Anytown","region":"CA","postal_code":"90210","country":"US"}}`,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).DoAndReturn(func(user *authentication.UserDetailsExtended) error {
					assert.Equal(t, &authentication.UserDetailsAddress{StreetAddress: "1 Main St", Locality: "Anytown", Region: "CA", PostalCode: "90210", Country: "US"}, user.Address)

					return nil
				})
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, nil)
			},
			stdout: "Successfully created user 'john'.\n",
		},
		{
			Name: "ShouldReturnCloseError",
			user: &john,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(nil)
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, nil)
			},
			closeErr: errors.New("close failed"),
			err:      "error occurred closing the storage provider: close failed",
			stdout:   "Successfully created user 'john'.\n",
		},
		{
			Name: "ShouldErrorOnMissingFile",
			err:  "error reading file '/does/not/exist.json': open /does/not/exist.json: no such file or directory",
		},
		{
			Name: "ShouldRejectMissingUsername",
			user: &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, Password: "apple123"},
			err:  "username is required",
		},
		{
			Name:        "ShouldRejectEmptyInteractiveUsername",
			interactive: true,
			payload:     "\n",
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
				up.EXPECT().GetSupportedAttributes().Return(map[string]authentication.UserManagementAttributeMetadata{authentication.AttributeUsername: {Type: authentication.Text}})
			},
			err:    "username is required",
			stdout: "Enter username: ",
		},
		{
			Name:        "ShouldReturnInteractiveError",
			interactive: true,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeMail})
				up.EXPECT().GetSupportedAttributes().Return(map[string]authentication.UserManagementAttributeMetadata{})
			},
			err: "required attribute 'mail' is not supported by the configured authentication backend",
		},
		{
			Name: "ShouldRejectEmptyPassword",
			user: &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}},
			err:  "password is required",
		},
		{
			Name: "ShouldRejectInvalidUsername",
			user: &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john doe"}, Password: "apple123"},
			err:  "username 'john doe' is invalid: The username must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, or a valid email address.",
		},
		{
			Name: "ShouldRejectInvalidEmail",
			user: &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john", Emails: []string{"not-an-email"}}, Password: "apple123"},
			err:  "email address 'not-an-email' is invalid",
		},
		{
			Name: "ShouldRejectUnknownGroup",
			user: &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john", Groups: []string{"dev", "ops"}}, Password: "apple123"},
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ListGroups().Return([]string{"dev"}, nil)
			},
			err: "group validation failed for user 'john': group not found: 'ops'",
		},
		{
			Name: "ShouldRejectUserDataTheBackendRejects",
			user: &john,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(errors.New("family name is required"))
			},
			err: "validation failed for user 'john': family name is required",
		},
		{
			Name: "ShouldRejectPasswordViolatingPolicy",
			user: &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}, Password: "short"},
			setup: func(ctx *CmdCtx) {
				ctx.config.PasswordPolicy.Standard.Enabled = true
				ctx.config.PasswordPolicy.Standard.MinLength = 20
			},
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
			},
			err: "password does not meet policy requirements: the supplied password does not met the security policy",
		},
		{
			Name: "ShouldNotCreateMetadataWhenEntryAbsentAfterFailedAdd",
			user: &john,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(errors.New("backend unavailable"))
				up.EXPECT().GetUser("john").Return(nil, authentication.ErrUserNotFound)
			},
			err: "error occurred creating user 'john': backend unavailable",
		},
		{
			Name: "ShouldNotLookUpUserWhenAddFailsBecauseUserExists",
			user: &john,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(authentication.ErrUserExists)
			},
			err: "error occurred creating user 'john': user already exists",
		},
		{
			Name: "ShouldNotLookUpUserWhenAddFailsBecauseEntryExists",
			user: &john,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(ldap.NewError(ldap.LDAPResultEntryAlreadyExists, errors.New("exists")))
			},
			err: "error occurred creating user 'john': LDAP Result Code 68 \"Entry Already Exists\": exists",
		},
		{
			Name: "ShouldReturnBothErrorsWhenLookupAfterFailedAddFails",
			user: &john,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(rollbackErr)
				up.EXPECT().GetUser("john").Return(nil, errors.New("connection refused"))
			},
			err: "error occurred creating user 'john': failed to assign groups for user 'john': denied\nfailed to remove user 'john' after group assignment failure, the disabled entry 'cn=john,ou=users,dc=example,dc=com' was left behind: no\nerror occurred checking whether user 'john' exists after the failure: connection refused",
		},
		{
			Name: "ShouldCreateMetadataWhenEntryExistsAfterFailedAdd",
			user: &john,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				gomock.InOrder(
					up.EXPECT().ValidateUserData(gomock.Any()).Return(nil),
					up.EXPECT().AddUser(gomock.Any()).Return(rollbackErr),
					up.EXPECT().GetUser("john").Return(canonical, nil),
					sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, sql.ErrNoRows),
					sp.EXPECT().CreateNewUserMetadata(gomock.Any(), "john").Return(nil),
				)
			},
			err: "error occurred creating user 'john': failed to assign groups for user 'john': denied\nfailed to remove user 'john' after group assignment failure, the disabled entry 'cn=john,ou=users,dc=example,dc=com' was left behind: no\nuser 'john' is present in the authentication backend; its metadata was ensured",
		},
		{
			Name: "ShouldReturnBackendErrorAloneWhenActiveDirectoryLeftoverIsNotFound",
			user: &john,
			setup: func(ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.LDAP = &schema.AuthenticationBackendLDAP{Implementation: schema.LDAPImplementationActiveDirectory}
			},
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(rollbackErr)
				up.EXPECT().GetUser("john").Return(nil, authentication.ErrUserNotFound)
			},
			err: "error occurred creating user 'john': failed to assign groups for user 'john': denied\nfailed to remove user 'john' after group assignment failure, the disabled entry 'cn=john,ou=users,dc=example,dc=com' was left behind: no",
		},
		{
			Name: "ShouldReportMetadataFailureWhenEntryExistsAfterFailedAdd",
			user: &john,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(errors.New("denied"))
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, sql.ErrNoRows)
				sp.EXPECT().CreateNewUserMetadata(gomock.Any(), "john").Return(errors.New("database locked"))
			},
			err: "error occurred creating user 'john': denied\nuser 'john' is present in the authentication backend but its metadata could not be created: database locked",
		},
		{
			Name: "ShouldReportUserCreatedWhenMetadataFails",
			user: &john,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(nil)
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, sql.ErrNoRows)
				sp.EXPECT().CreateNewUserMetadata(gomock.Any(), "john").Return(errors.New("database locked"))
			},
			err: "user 'john' was created but its metadata could not be created: database locked",
		},
		{
			Name: "ShouldReturnErrorWhenMetadataLoadFails",
			user: &john,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(nil)
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, errors.New("error retrieving user Metadata for user 'john': connection reset"))
			},
			err: "user 'john' was created but its metadata could not be loaded: error retrieving user Metadata for user 'john': connection reset",
		},
		{
			Name: "ShouldReportUserCreatedWhenCanonicalLookupFails",
			user: &john,
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(nil)
				up.EXPECT().GetUser("john").Return(nil, errors.New("connection refused"))
			},
			err: "user 'john' was created but its canonical username could not be retrieved to create its metadata: connection refused",
		},
		{
			Name: "ShouldWarnWhenFileWatchDisabled",
			user: &john,
			setup: func(ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{}
			},
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(nil)
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, nil)
			},
			stdout: "Successfully created user 'john'.\n",
			stderr: "Warning: authentication_backend.file.watch is disabled, a running Authelia server will not see this change until it is restarted\n",
		},
		{
			Name: "ShouldNotWarnWhenFileWatchEnabled",
			user: &john,
			setup: func(ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{Watch: true}
			},
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(nil)
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, nil)
			},
			stdout: "Successfully created user 'john'.\n",
		},
		{
			Name: "ShouldNotWarnWhenAddFailsWithFileWatchDisabled",
			user: &john,
			setup: func(ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{}
			},
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(errors.New("backend unavailable"))
				up.EXPECT().GetUser("john").Return(nil, authentication.ErrUserNotFound)
			},
			err: "error occurred creating user 'john': backend unavailable",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			if tc.setup != nil {
				tc.setup(ctx)
			}

			expectCheckSchemaSuccess(storageProvider)
			userProvider.EXPECT().Close().Return(nil)
			storageProvider.EXPECT().Close().Return(tc.closeErr)

			if tc.expect != nil {
				tc.expect(userProvider, storageProvider)
			}

			cmd, stdout, stderr := newTestCmd(t)
			cmd.Flags().StringP(cmdFlagNameFile, "f", "", "")

			switch {
			case tc.interactive:
				cmd.SetIn(strings.NewReader(tc.payload))
			case tc.user != nil:
				payload, err := marshalTestUser(*tc.user)
				require.NoError(t, err)

				cmd.SetIn(strings.NewReader(payload))
				require.NoError(t, cmd.Flags().Set(cmdFlagNameFile, "-"))
			case tc.payload != "":
				cmd.SetIn(strings.NewReader(tc.payload))
				require.NoError(t, cmd.Flags().Set(cmdFlagNameFile, "-"))
			default:
				require.NoError(t, cmd.Flags().Set(cmdFlagNameFile, "/does/not/exist.json"))
			}

			err := ctx.UsersAddRunE()(cmd, nil)

			if tc.err != "" {
				require.Error(t, err)

				// The wording is deliberately chosen at random by encoding/json/v2 once per process.
				require.Equal(t, tc.err, strings.ReplaceAll(err.Error(), "unable to unmarshal", "cannot unmarshal"))
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tc.stdout, stdout.String())
			assert.Equal(t, tc.stderr, stderr.String())
		})
	}
}

func TestUsersAddValidationError(t *testing.T) {
	user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john", Emails: []string{"bad"}}}

	testCases := []struct {
		Name     string
		err      error
		expected string
	}{
		{Name: "ShouldMapUsernameRequired", err: &authentication.NewUserError{Reason: authentication.ErrUsernameIsRequired}, expected: "username is required"},
		{Name: "ShouldMapUsernameInvalid", err: &authentication.NewUserError{Reason: authentication.ErrUsernameInvalid}, expected: "username 'john' is invalid: The username must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, or a valid email address."},
		{Name: "ShouldMapPasswordRequired", err: &authentication.NewUserError{Reason: authentication.ErrPasswordIsRequired}, expected: "password is required"},
		{Name: "ShouldMapDisplayNameInvalid", err: &authentication.NewUserError{Reason: authentication.ErrDisplayNameInvalid}, expected: "display name is invalid: The display name must be 1 to 100 printable characters with no line breaks or control characters."},
		{Name: "ShouldMapGroupNameInvalid", err: &authentication.NewUserError{Reason: authentication.ErrGroupNameInvalid, Group: " admins"}, expected: "group name ' admins' is invalid: The group name must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters."},
		{Name: "ShouldMapEmailInvalid", err: &authentication.NewUserError{Reason: authentication.ErrEmailInvalid}, expected: "email address 'bad' is invalid"},
		{Name: "ShouldMapEmailMultiple", err: &authentication.NewUserError{Reason: authentication.ErrEmailMultiple}, expected: "only one email address is allowed for user 'john'"},
		{Name: "ShouldMapGroupNotFound", err: &authentication.NewUserError{Reason: authentication.ErrGroupNotFound, Err: fmt.Errorf("%w: 'ops'", authentication.ErrGroupNotFound)}, expected: "group validation failed for user 'john': group not found: 'ops'"},
		{Name: "ShouldMapGroupLookupFailed", err: &authentication.NewUserError{Reason: authentication.ErrGroupLookupFailed, Err: errors.New("connection refused")}, expected: "error occurred retrieving groups to validate user 'john': connection refused"},
		{Name: "ShouldMapUserDataValidationFailed", err: &authentication.NewUserError{Reason: authentication.ErrUserDataValidationFailed, Err: errors.New("family name is required")}, expected: "validation failed for user 'john': family name is required"},
		{Name: "ShouldMapPasswordWeak", err: &authentication.NewUserError{Reason: authentication.ErrPasswordWeak, Err: errors.New("too short")}, expected: "password does not meet policy requirements: too short"},
		{Name: "ShouldWrapOtherErrors", err: errors.New("something else"), expected: "validation failed for user 'john': something else"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.EqualError(t, usersAddValidationError(user, tc.err), tc.expected)
		})
	}
}

func TestUsersAddFromJSON(t *testing.T) {
	testCases := []struct {
		Name     string
		file     func(t *testing.T) string
		stdin    io.Reader
		boolFlag bool
		err      string
		expect   func(t *testing.T, user *authentication.UserDetailsExtended)
	}{
		{
			Name: "ShouldReadUserFromFile",
			file: func(t *testing.T) string {
				path := filepath.Join(t.TempDir(), "user.json")

				require.NoError(t, os.WriteFile(path, []byte(`{"username":"john","password":"apple123"}`), 0600))

				return path
			},
			expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Equal(t, "john", user.Username)
				assert.Equal(t, "apple123", user.Password)
			},
		},
		{
			Name:  "ShouldReadUserFromStdin",
			file:  func(t *testing.T) string { return "-" },
			stdin: strings.NewReader(`{"username":"john"}`),
			expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Equal(t, "john", user.Username)
			},
		},
		{
			Name: "ShouldErrorWhenFileMissing",
			file: func(t *testing.T) string { return filepath.Join(t.TempDir(), "missing.json") },
			err:  "error reading file '{file}': open {file}: no such file or directory",
		},
		{
			Name:  "ShouldErrorWhenStdinFails",
			file:  func(t *testing.T) string { return "-" },
			stdin: errReader{},
			err:   "error reading from stdin: read failed",
		},
		{
			Name:  "ShouldErrorOnBadJSON",
			file:  func(t *testing.T) string { return "-" },
			stdin: strings.NewReader(`{"username":`),
			err:   "error parsing user JSON: jsontext: unexpected EOF within \"/username\" after offset 12",
		},
		{
			Name:  "ShouldErrorOnInvalidFieldType",
			file:  func(t *testing.T) string { return "-" },
			stdin: strings.NewReader(`{"username":"john","password":5}`),
			err:   "error parsing user JSON: json: cannot unmarshal JSON object into Go authentication.UserDetailsExtended: invalid password: json: cannot unmarshal JSON number into Go string",
		},
		{
			Name:  "ShouldErrorOnDuplicateNames",
			file:  func(t *testing.T) string { return "-" },
			stdin: strings.NewReader(`{"username":"john","username":"jane"}`),
			err:   "error parsing user JSON: jsontext: duplicate object member name \"username\"",
		},
		{
			Name:     "ShouldErrorWhenFileFlagIsNotAString",
			file:     func(t *testing.T) string { return "" },
			boolFlag: true,
			err:      "trying to get string value of flag of type bool",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			cmd, _, _ := newTestCmd(t)

			file := tc.file(t)

			if tc.boolFlag {
				cmd.Flags().Bool(cmdFlagNameFile, false, "")
			} else {
				cmd.Flags().String(cmdFlagNameFile, file, "")
			}

			if tc.stdin != nil {
				cmd.SetIn(tc.stdin)
			}

			user, err := usersAddFromJSON(cmd)

			if tc.err != "" {
				require.Error(t, err)

				// The wording is deliberately chosen at random by encoding/json/v2 once per process.
				assert.Equal(t, strings.ReplaceAll(tc.err, "{file}", file), strings.ReplaceAll(err.Error(), "unable to unmarshal", "cannot unmarshal"))
				assert.Nil(t, user)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, user)

			if tc.expect != nil {
				tc.expect(t, user)
			}
		})
	}
}

func TestUsersAddInteractive(t *testing.T) {
	supportedAll := map[string]authentication.UserManagementAttributeMetadata{
		authentication.AttributeUsername: {Type: authentication.Text},
		authentication.AttributePassword: {Type: authentication.Password},
		authentication.AttributeMail:     {Type: authentication.Text},
		authentication.AttributeProfile:  {Type: authentication.Text},
		authentication.AttributeGroups:   {Type: authentication.Groups},
		"extra.ids":                      {Type: authentication.Number, Multiple: true},
		"extra.flags":                    {Type: authentication.Checkbox, Multiple: true},
		"extra.level":                    {Type: authentication.Number},
	}

	testCases := []struct {
		Name      string
		required  []string
		supported map[string]authentication.UserManagementAttributeMetadata
		input     string
		inReader  io.Reader
		reader    *fakeTerminalReader
		err       string
		expect    func(t *testing.T, user *authentication.UserDetailsExtended)
	}{
		{
			Name:      "ShouldPromptSeveralAttributesFromSingleInput",
			required:  []string{authentication.AttributeUsername, authentication.AttributeMail},
			supported: supportedAll,
			input:     "john\njohn@example.com\ngroups,extra.ids,extra.flags,extra.level,profile\nadmins, dev\n1, 2\nyes, no\n7\nhttps://example.com\n",
			expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Equal(t, "john", user.GetUsername())
				assert.Equal(t, []string{"john@example.com"}, user.Emails)
				assert.Equal(t, []string{"admins", "dev"}, user.Groups)
				assert.Equal(t, []any{int64(1), int64(2)}, user.Extra["ids"])
				assert.Equal(t, []any{true, false}, user.Extra["flags"])

				ids, err := utils.ConvertAttributeValue(user.Extra["ids"], utils.AttributeValueTypeInteger, true)
				assert.NoError(t, err)
				assert.Equal(t, []any{int64(1), int64(2)}, ids)

				flags, err := utils.ConvertAttributeValue(user.Extra["flags"], utils.AttributeValueTypeBoolean, true)
				assert.NoError(t, err)
				assert.Equal(t, []any{true, false}, flags)
				assert.Equal(t, int64(7), user.Extra["level"])
				require.NotNil(t, user.Profile)
				assert.Equal(t, "https://example.com", user.Profile.String())
			},
		},
		{
			Name:      "ShouldReturnWhenNoOptionalAttributes",
			required:  []string{authentication.AttributeUsername},
			supported: map[string]authentication.UserManagementAttributeMetadata{authentication.AttributeUsername: {Type: authentication.Text}},
			input:     "john",
			expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Equal(t, "john", user.GetUsername())
			},
		},
		{
			Name:      "ShouldErrorOnEOFMidway",
			required:  []string{authentication.AttributeUsername, authentication.AttributeMail},
			supported: supportedAll,
			input:     "john\n",
			err:       "error reading mail: unexpected EOF",
		},
		{
			Name:      "ShouldReturnUserOnEOFAtOptionalSelection",
			required:  []string{authentication.AttributeUsername},
			supported: supportedAll,
			input:     "john\n",
			expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Equal(t, "john", user.GetUsername())
			},
		},
		{
			Name:      "ShouldErrorOnReadErrorAtOptionalSelection",
			required:  []string{authentication.AttributeUsername},
			supported: supportedAll,
			inReader:  io.MultiReader(strings.NewReader("john\n"), errReader{}),
			err:       "error reading additional attributes: read failed",
		},
		{
			Name:      "ShouldSkipEmptyOptionalValues",
			required:  []string{authentication.AttributeUsername},
			supported: supportedAll,
			input:     "john\nmail,profile,groups,extra.ids,extra.flags,extra.level\n\n\n\n\n\n\n",
			expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Nil(t, user.Emails)
				assert.Nil(t, user.Profile)
				assert.Nil(t, user.Groups)
				assert.Nil(t, user.Extra)
			},
		},
		{
			Name:      "ShouldSkipEmptyOptionalSelection",
			required:  []string{authentication.AttributeUsername},
			supported: supportedAll,
			input:     "john\n\n",
			expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Nil(t, user.Emails)
			},
		},
		{
			Name:      "ShouldErrorOnUnsupportedOptionalSelection",
			required:  []string{authentication.AttributeUsername},
			supported: supportedAll,
			input:     "john\nbogus\n",
			err:       "attribute 'bogus' is not supported by the configured authentication backend",
		},
		{
			Name:      "ShouldErrorOnEOFForMultiValue",
			required:  []string{authentication.AttributeGroups},
			supported: supportedAll,
			err:       "error reading groups: unexpected EOF",
		},
		{
			Name:      "ShouldErrorOnEOFForTypedValue",
			required:  []string{"extra.level"},
			supported: supportedAll,
			err:       "error reading extra.level: unexpected EOF",
		},
		{
			Name:      "ShouldSkipTypedListWithOnlySeparators",
			required:  []string{authentication.AttributeUsername},
			supported: supportedAll,
			input:     "john\nextra.ids\n, ,\n",
			expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Nil(t, user.Extra)
			},
		},
		{
			Name:      "ShouldErrorOnInvalidMultiValuedNumber",
			required:  []string{authentication.AttributeUsername},
			supported: supportedAll,
			input:     "john\nextra.ids\n1, x\n",
			err:       "invalid value for attribute 'extra.ids': strconv.ParseInt: parsing \"x\": invalid syntax",
		},
		{
			Name:      "ShouldErrorOnInvalidMultiValuedBoolean",
			required:  []string{authentication.AttributeUsername},
			supported: supportedAll,
			input:     "john\nextra.flags\nyes, maybe\n",
			err:       "invalid value for attribute 'extra.flags': invalid boolean value: maybe",
		},
		{
			Name:      "ShouldPromptPasswordThroughInjectedReader",
			required:  []string{authentication.AttributeUsername, authentication.AttributePassword},
			supported: supportedAll,
			input:     "john\n\n",
			reader:    &fakeTerminalReader{passwords: []string{"secret", "secret"}},
			expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Equal(t, "secret", user.Password)
			},
		},
		{
			Name:      "ShouldErrorOnPasswordNotTerminal",
			required:  []string{authentication.AttributePassword},
			supported: supportedAll,
			reader:    &fakeTerminalReader{err: errors.New("you must either use an interactive terminal or use the --file flag")},
			err:       "you must either use an interactive terminal or use the --file flag",
		},
		{
			Name:      "ShouldErrorOnUnsupportedRequiredAttribute",
			required:  []string{authentication.AttributePassword},
			supported: map[string]authentication.UserManagementAttributeMetadata{authentication.AttributeUsername: {Type: authentication.Text}},
			err:       "required attribute 'password' is not supported by the configured authentication backend",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			if tc.reader != nil {
				ctx.termReader = tc.reader
			}

			userProvider.EXPECT().GetRequiredAttributes().Return(tc.required)
			userProvider.EXPECT().GetSupportedAttributes().Return(tc.supported)

			cmd, _, _ := newTestCmd(t)
			if tc.inReader != nil {
				cmd.SetIn(tc.inReader)
			} else {
				cmd.SetIn(strings.NewReader(tc.input))
			}

			user, err := ctx.usersAddInteractive(cmd)

			if tc.err != "" {
				assert.EqualError(t, err, tc.err)
				assert.Nil(t, user)

				return
			}

			require.NoError(t, err)

			if tc.expect != nil {
				tc.expect(t, user)
			}
		})
	}
}

func TestUsersScanLine(t *testing.T) {
	testCases := []struct {
		Name   string
		reader io.Reader
		line   string
		err    string
	}{
		{Name: "ShouldReturnTrimmedLine", reader: strings.NewReader("  value \n"), line: "value"},
		{Name: "ShouldErrorOnEOF", reader: strings.NewReader(""), err: "error reading thing: unexpected EOF"},
		{Name: "ShouldErrorOnReadError", reader: errReader{}, err: "error reading thing: read failed"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			line, err := usersScanLine(bufio.NewScanner(tc.reader), "thing")

			if tc.err != "" {
				assert.EqualError(t, err, tc.err)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tc.line, line)
		})
	}
}

func TestTerminalReader(t *testing.T) {
	fake := &fakeTerminalReader{confirmed: true}

	testCases := []struct {
		Name   string
		reader TerminalReader
		expect TerminalReader
		assert func(t *testing.T)
	}{
		{
			Name:   "ShouldDefaultToRealTerminal",
			expect: terminalReader{},
		},
		{
			Name:   "ShouldUseInjectedReader",
			reader: fake,
			expect: fake,
		},
		{
			Name: "ShouldErrorRealReaderOffTerminal",
			assert: func(t *testing.T) {
				_, err := terminalReader{}.ReadPassword("p", "file")
				assert.EqualError(t, err, "you must either use an interactive terminal or use the --file flag")

				_, err = terminalReader{}.ReadConfirmation("p", "YES")
				assert.EqualError(t, err, ErrStdinIsNotTerminal.Error())
			},
		},
		{
			Name: "ShouldConfirmFake",
			assert: func(t *testing.T) {
				confirmed, err := fake.ReadConfirmation("p", "YES")
				assert.NoError(t, err)
				assert.True(t, confirmed)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			if tc.expect != nil {
				ctx := NewCmdCtx()
				ctx.termReader = tc.reader

				assert.Equal(t, tc.expect, ctx.terminal())
			}

			if tc.assert != nil {
				tc.assert(t)
			}
		})
	}
}

func TestUsersPromptPassword(t *testing.T) {
	testCases := []struct {
		Name      string
		passwords []string
		err       error
		expected  string
		error     string
		prompts   []string
		real      bool
	}{
		{
			Name:      "ShouldSetMatchingPasswords",
			passwords: []string{"secret", "secret"},
			expected:  "secret",
			prompts:   []string{"Enter password: ", "Confirm password: "},
		},
		{
			Name:      "ShouldErrorOnMismatch",
			passwords: []string{"secret", "other"},
			error:     "passwords do not match",
		},
		{
			Name:  "ShouldErrorOnReadError",
			err:   errors.New("failed to read the input from the terminal: boom"),
			error: "failed to read the input from the terminal: boom",
		},
		{
			Name:      "ShouldErrorOnConfirmReadError",
			passwords: []string{"secret"},
			err:       errors.New("confirm boom"),
			error:     "confirm boom",
		},
		{
			Name:  "ShouldNameFileFlagWhenNotTerminal",
			real:  true,
			error: "you must either use an interactive terminal or use the --file flag",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx := NewCmdCtx()
			reader := &fakeTerminalReader{passwords: tc.passwords, err: tc.err}

			if !tc.real {
				ctx.termReader = reader
			}

			user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

			err := ctx.usersPromptPassword(user, authentication.AttributePassword, "password")

			if tc.error != "" {
				assert.EqualError(t, err, tc.error)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.expected, user.Password)
			assert.Equal(t, tc.prompts, reader.prompts)
			assert.Equal(t, []string{"file", "file"}, reader.flags)
		})
	}
}

func TestUsersAddPromptAttribute(t *testing.T) {
	testCases := []struct {
		Name   string
		input  string
		meta   authentication.UserManagementAttributeMetadata
		attr   string
		expect map[string]any
		assert func(t *testing.T, user *authentication.UserDetailsExtended)
		err    string
	}{
		{
			Name:  "ShouldPromptGroups",
			input: "admins, dev\n",
			attr:  authentication.AttributeGroups,
			meta:  authentication.UserManagementAttributeMetadata{Type: authentication.Groups},
			assert: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Equal(t, []string{"admins", "dev"}, user.Groups)
			},
		},
		{
			Name:   "ShouldPromptCheckboxTrue",
			input:  "yes\n",
			attr:   "extra.test_flag",
			meta:   authentication.UserManagementAttributeMetadata{Type: authentication.Checkbox},
			expect: map[string]any{"test_flag": true},
		},
		{
			Name:   "ShouldPromptCheckboxFalse",
			input:  "no\n",
			attr:   "extra.test_flag",
			meta:   authentication.UserManagementAttributeMetadata{Type: authentication.Checkbox},
			expect: map[string]any{"test_flag": false},
		},
		{
			Name:   "ShouldNotSetCheckboxWhenAnswerEmpty",
			input:  "\n",
			attr:   "extra.test_flag",
			meta:   authentication.UserManagementAttributeMetadata{Type: authentication.Checkbox},
			expect: nil,
		},
		{
			Name:   "ShouldNotSetCheckboxWhenAnswerBlank",
			input:  "   \n",
			attr:   "extra.test_flag",
			meta:   authentication.UserManagementAttributeMetadata{Type: authentication.Checkbox},
			expect: nil,
		},
		{
			Name:  "ShouldErrorOnInvalidCheckbox",
			input: "maybe\n",
			attr:  "extra.test_flag",
			meta:  authentication.UserManagementAttributeMetadata{Type: authentication.Checkbox},
			err:   "invalid value for attribute 'extra.test_flag': invalid boolean value: maybe",
		},
		{
			Name:   "ShouldPromptNumber",
			input:  "42\n",
			attr:   "extra.employee_number",
			meta:   authentication.UserManagementAttributeMetadata{Type: authentication.Number},
			expect: map[string]any{"employee_number": int64(42)},
		},
		{
			Name:  "ShouldErrorOnInvalidNumber",
			input: "not-a-number\n",
			attr:  "extra.employee_number",
			meta:  authentication.UserManagementAttributeMetadata{Type: authentication.Number},
			err:   "invalid value for attribute 'extra.employee_number': strconv.ParseInt: parsing \"not-a-number\": invalid syntax",
		},
		{
			Name:   "ShouldPromptMultiValuedText",
			input:  "a, b\n",
			attr:   "extra.tags",
			meta:   authentication.UserManagementAttributeMetadata{Type: authentication.Text, Multiple: true},
			expect: map[string]any{"tags": []string{"a", "b"}},
		},
		{
			Name: "ShouldErrorWhenScannerHasNoInput",
			attr: authentication.AttributeDisplayName,
			meta: authentication.UserManagementAttributeMetadata{Type: authentication.Text},
			err:  "error reading display name: unexpected EOF",
			assert: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Equal(t, "", user.DisplayName)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

			var out bytes.Buffer

			err := testPromptAttribute(strings.NewReader(tc.input), &out, user, tc.attr, tc.meta)

			if tc.err != "" {
				assert.EqualError(t, err, tc.err)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.expect, user.Extra)

			if tc.assert != nil {
				tc.assert(t, user)
			}
		})
	}
}

func TestSplitTrimmedCSV(t *testing.T) {
	testCases := []struct {
		Name     string
		have     string
		expected []string
	}{
		{Name: "ShouldSplitAndTrim", have: "a, b ,c", expected: []string{"a", "b", "c"}},
		{Name: "ShouldDropEmptyEntries", have: "a,,b,", expected: []string{"a", "b"}},
		{Name: "ShouldReturnEmptySliceForEmptyString", have: "", expected: []string{}},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.expected, splitTrimmedCSV(tc.have))
		})
	}
}

func TestUsersSetField(t *testing.T) {
	testCases := []struct {
		Name   string
		attr   string
		value  string
		verify func(t *testing.T, user *authentication.UserDetailsExtended)
		err    string
	}{
		{Name: "ShouldSetUsername", attr: authentication.AttributeUsername, value: "john", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "john", u.Username)
		}},
		{Name: "ShouldSetPassword", attr: authentication.AttributePassword, value: "secret", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "secret", u.Password)
		}},
		{Name: "ShouldSetDisplayName", attr: authentication.AttributeDisplayName, value: "John Doe", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "John Doe", u.DisplayName)
		}},
		{Name: "ShouldSetMailAsSingleEmail", attr: authentication.AttributeMail, value: "john@example.com", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, []string{"john@example.com"}, u.Emails)
		}},
		{Name: "ShouldSetGivenName", attr: authentication.AttributeGivenName, value: "John", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "John", u.GivenName)
		}},
		{Name: "ShouldSetFamilyName", attr: authentication.AttributeFamilyName, value: "Doe", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "Doe", u.FamilyName)
		}},
		{Name: "ShouldSetMiddleName", attr: authentication.AttributeMiddleName, value: "Q", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "Q", u.MiddleName)
		}},
		{Name: "ShouldSetCommonName", attr: authentication.AttributeCommonName, value: "JD", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "JD", u.CommonName)
		}},
		{Name: "ShouldSetNickname", attr: authentication.AttributeNickname, value: "Johnny", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "Johnny", u.Nickname)
		}},
		{Name: "ShouldSetGender", attr: authentication.AttributeGender, value: "male", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "male", u.Gender)
		}},
		{Name: "ShouldSetBirthdate", attr: authentication.AttributeBirthdate, value: "2000-01-01", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "2000-01-01", u.Birthdate)
		}},
		{Name: "ShouldSetZoneInfo", attr: authentication.AttributeZoneInfo, value: "America/New_York", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "America/New_York", u.ZoneInfo)
		}},
		{Name: "ShouldSetPhoneNumber", attr: authentication.AttributePhoneNumber, value: "+15555550100", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "+15555550100", u.PhoneNumber)
		}},
		{Name: "ShouldSetPhoneExtension", attr: authentication.AttributePhoneExtension, value: "123", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "123", u.PhoneExtension)
		}},
		{Name: "ShouldSetProfileURL", attr: authentication.AttributeProfile, value: "https://example.com/john", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Profile)
			assert.Equal(t, "https://example.com/john", u.Profile.String())
		}},
		{Name: "ShouldSetPictureURL", attr: authentication.AttributePicture, value: "https://example.com/john.png", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Picture)
			assert.Equal(t, "https://example.com/john.png", u.Picture.String())
		}},
		{Name: "ShouldSetWebsiteURL", attr: authentication.AttributeWebsite, value: "https://example.com", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Website)
			assert.Equal(t, "https://example.com", u.Website.String())
		}},
		{Name: "ShouldSetLocale", attr: authentication.AttributeLocale, value: "en-US", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Locale)
			assert.Equal(t, "en-US", u.Locale.String())
		}},
		{Name: "ShouldSetStreetAddress", attr: authentication.AttributeAddressStreetAddress, value: "1 Main St", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Address)
			assert.Equal(t, "1 Main St", u.Address.StreetAddress)
		}},
		{Name: "ShouldSetLocality", attr: authentication.AttributeAddressLocality, value: "Anytown", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Address)
			assert.Equal(t, "Anytown", u.Address.Locality)
		}},
		{Name: "ShouldSetRegion", attr: authentication.AttributeAddressRegion, value: "CA", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Address)
			assert.Equal(t, "CA", u.Address.Region)
		}},
		{Name: "ShouldSetPostalCode", attr: authentication.AttributeAddressPostalCode, value: "90210", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Address)
			assert.Equal(t, "90210", u.Address.PostalCode)
		}},
		{Name: "ShouldSetCountry", attr: authentication.AttributeAddressCountry, value: "US", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Address)
			assert.Equal(t, "US", u.Address.Country)
		}},
		{Name: "ShouldSetExtraAttribute", attr: "extra.employee_id", value: "123", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "123", u.Extra["employee_id"])
		}},
		{Name: "ShouldErrorOnUnknownAttribute", attr: "not_a_real_attribute", value: "x", err: "attribute 'not_a_real_attribute' is not supported"},
		{Name: "ShouldErrorOnInvalidProfileURL", attr: authentication.AttributeProfile, value: "://bad", err: "error occurred parsing user details for 'john': failed to parse the 'profile' attribute with value '://bad': parse \"://bad\": missing protocol scheme"},
		{Name: "ShouldErrorOnInvalidPictureURL", attr: authentication.AttributePicture, value: "://bad", err: "error occurred parsing user details for 'john': failed to parse the 'picture' attribute with value '://bad': parse \"://bad\": missing protocol scheme"},
		{Name: "ShouldErrorOnInvalidWebsiteURL", attr: authentication.AttributeWebsite, value: "://bad", err: "error occurred parsing user details for 'john': failed to parse the 'website' attribute with value '://bad': parse \"://bad\": missing protocol scheme"},
		{Name: "ShouldErrorOnRelativeProfileURL", attr: authentication.AttributeProfile, value: "/john", err: "error occurred parsing user details for 'john': failed to parse the 'profile' attribute with value '/john': invalid URL scheme '' for the attribute"},
		{Name: "ShouldErrorOnFTPPictureURL", attr: authentication.AttributePicture, value: "ftp://example.com/john.png", err: "error occurred parsing user details for 'john': failed to parse the 'picture' attribute with value 'ftp://example.com/john.png': invalid URL scheme 'ftp' for the attribute"},
		{Name: "ShouldErrorOnRelativeWebsiteURL", attr: authentication.AttributeWebsite, value: "example.com", err: "error occurred parsing user details for 'john': failed to parse the 'website' attribute with value 'example.com': parse \"example.com\": invalid URI for request"},
		{Name: "ShouldErrorOnFTPWebsiteURL", attr: authentication.AttributeWebsite, value: "ftp://example.com", err: "error occurred parsing user details for 'john': failed to parse the 'website' attribute with value 'ftp://example.com': invalid URL scheme 'ftp' for the attribute"},
		{Name: "ShouldErrorOnInvalidLocale", attr: authentication.AttributeLocale, value: "not-a-locale!!", err: "invalid locale for attribute 'locale': language: tag is not well-formed"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}

			err := usersSetField(user, tc.attr, tc.value)

			if tc.err != "" {
				require.EqualError(t, err, tc.err)

				return
			}

			require.NoError(t, err)

			if tc.verify != nil {
				tc.verify(t, user)
			}
		})
	}
}

func TestUsersSetFieldMultiple(t *testing.T) {
	testCases := []struct {
		Name   string
		attr   string
		values []string
		verify func(t *testing.T, user *authentication.UserDetailsExtended)
		err    string
	}{
		{
			Name:   "ShouldSetGroups",
			attr:   authentication.AttributeGroups,
			values: []string{"admins", "dev"},
			verify: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Equal(t, []string{"admins", "dev"}, user.Groups)
			},
		},
		{
			Name:   "ShouldSetEmails",
			attr:   authentication.AttributeMail,
			values: []string{"a@example.com", "b@example.com"},
			verify: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Equal(t, []string{"a@example.com", "b@example.com"}, user.Emails)
			},
		},
		{
			Name:   "ShouldSetExtraMultiValue",
			attr:   "extra.tags",
			values: []string{"a", "b"},
			verify: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Equal(t, []string{"a", "b"}, user.Extra["tags"])
			},
		},
		{
			Name:   "ShouldErrorOnUnknownAttribute",
			attr:   "not_a_real_attribute",
			values: []string{"a"},
			err:    "attribute 'not_a_real_attribute' is not supported",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

			err := usersSetFieldMultiple(user, tc.attr, tc.values)

			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.err)
				assert.Empty(t, user.Extra)
			}

			if tc.verify != nil {
				tc.verify(t, user)
			}
		})
	}
}

func TestUsersSetExtra(t *testing.T) {
	testCases := []struct {
		Name     string
		attr     string
		expected map[string]any
		err      string
	}{
		{
			Name:     "ShouldSetExtra",
			attr:     "extra.test_flag",
			expected: map[string]any{"test_flag": true},
		},
		{
			Name: "ShouldErrorOnUnknownAttribute",
			attr: "not_a_real_attribute",
			err:  "attribute 'not_a_real_attribute' is not supported",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

			err := usersSetExtra(user, tc.attr, true)

			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.err)
			}

			assert.Equal(t, tc.expected, user.Extra)
		})
	}
}

func TestUsersDeleteRunE(t *testing.T) {
	expectCleanup := func(sp *mocks.MockStorage, username string, overrides map[string]error) {
		fail := func(key string) error {
			return overrides[key]
		}

		sp.EXPECT().DeleteTOTPConfiguration(gomock.Any(), username).Return(fail("totp"))
		sp.EXPECT().DeleteWebAuthnCredentialByUsername(gomock.Any(), username, "").Return(fail("webauthn"))
		sp.EXPECT().DeleteWebAuthnUsersByUsername(gomock.Any(), username).Return(nil)
		sp.EXPECT().DeletePreferredDuoDevice(gomock.Any(), username).Return(nil)
		sp.EXPECT().RevokeRecoveryCodesByUsername(gomock.Any(), username, model.NullIP{}).Return(nil)
		sp.EXPECT().DeleteIdentityVerificationsByUsername(gomock.Any(), username).Return(nil)
		sp.EXPECT().LoadExternalIdentityLinksByUsername(gomock.Any(), username).Return(nil, storage.ErrNoExternalIdentityLink)
		sp.EXPECT().RevokeOAuth2SessionsByUsername(gomock.Any(), username).Return(fail("oauth2"))
		sp.EXPECT().DeleteUserPreferencesByUsername(gomock.Any(), username).Return(nil)
		sp.EXPECT().DeleteUserByUsername(gomock.Any(), username).Return(nil)
	}

	john := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}
	prompt := "This will delete the user 'john' from the authentication backend and all data stored for them, this is not reversible, type 'DELETE' and press return to continue: "

	testCases := []struct {
		Name          string
		arg           string
		force         bool
		noForceFlag   bool
		terminal      *fakeTerminalReader
		setup         func(up *mocks.MockUserProvider, sp *mocks.MockStorage)
		ctxSetup      func(ctx *CmdCtx)
		closeErr      error
		expectErr     string
		expectOut     string
		expectLog     string
		expectPrompts []string
	}{
		{
			Name:     "ShouldPromptAndProceedWhenConfirmed",
			arg:      "john",
			terminal: &fakeTerminalReader{confirmed: true},
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				gomock.InOrder(
					up.EXPECT().GetUser("john").Return(john, nil),
					up.EXPECT().DeleteUser("john").Return(nil),
				)
				expectCleanup(sp, "john", nil)
			},
			expectOut:     "Successfully deleted user 'john'.\n",
			expectPrompts: []string{prompt},
		},
		{
			Name:     "ShouldAbortWhenDeclined",
			arg:      "john",
			terminal: &fakeTerminalReader{},
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(john, nil)
			},
			expectErr:     "cancelling deletion of user 'john' as it was not confirmed",
			expectPrompts: []string{prompt},
		},
		{
			Name:     "ShouldSkipPromptWithForce",
			arg:      "john",
			force:    true,
			terminal: &fakeTerminalReader{},
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(john, nil)
				up.EXPECT().DeleteUser("john").Return(nil)
				expectCleanup(sp, "john", nil)
			},
			expectOut: "Successfully deleted user 'john'.\n",
		},
		{
			Name:     "ShouldRequireForceWhenNotTerminal",
			arg:      "john",
			terminal: &fakeTerminalReader{err: ErrStdinIsNotTerminal},
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(john, nil)
			},
			expectErr:     "you must either use an interactive terminal or use the --force flag",
			expectPrompts: []string{prompt},
		},
		{
			Name:     "ShouldReturnTerminalError",
			arg:      "john",
			terminal: &fakeTerminalReader{err: errors.New("failed to read from the terminal: EOF")},
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(john, nil)
			},
			expectErr:     "failed to read from the terminal: EOF",
			expectPrompts: []string{prompt},
		},
		{
			Name:        "ShouldErrorWhenForceFlagUndefined",
			arg:         "john",
			noForceFlag: true,
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(john, nil)
			},
			expectErr: "flag \"force\" does not exist",
		},
		{
			Name:  "ShouldReturnCloseError",
			arg:   "john",
			force: true,
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(john, nil)
				up.EXPECT().DeleteUser("john").Return(nil)
				expectCleanup(sp, "john", nil)
			},
			closeErr:  errors.New("close failed"),
			expectErr: "error occurred closing the storage provider: close failed",
			expectOut: "Successfully deleted user 'john'.\n",
		},
		{
			Name:  "ShouldDeleteUserAndAllAssociatedData",
			arg:   "john",
			force: true,
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				up.EXPECT().DeleteUser("john").Return(nil)
				expectCleanup(sp, "john", nil)
			},
			expectOut: "Successfully deleted user 'john'.\n",
		},
		{
			Name:  "ShouldUseCanonicalUsernameForCleanup",
			arg:   "JOHN",
			force: true,
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("JOHN").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				up.EXPECT().DeleteUser("john").Return(nil)
				expectCleanup(sp, "john", nil)
			},
			expectOut: "Successfully deleted user 'john'.\n",
		},
		{
			Name: "ShouldNotTouchStorageWhenUserNotFound",
			arg:  "ghost",
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("ghost").Return(nil, authentication.ErrUserNotFound)
			},
			expectErr: authentication.ErrUserNotFound.Error(),
			expectLog: "Error occurred retrieving user 'ghost' from the authentication backend: " + authentication.ErrUserNotFound.Error() + "\n",
		},
		{
			Name:  "ShouldNotTouchStorageWhenBackendDeleteFails",
			arg:   "john",
			force: true,
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				up.EXPECT().DeleteUser("john").Return(errors.New("auth backend down"))
			},
			expectErr: "auth backend down",
			expectLog: "Error occurred deleting user 'john' from the authentication backend: auth backend down\n",
		},
		{
			Name:  "ShouldJoinCleanupErrorsAfterSuccessfulDelete",
			arg:   "john",
			force: true,
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				up.EXPECT().DeleteUser("john").Return(nil)
				expectCleanup(sp, "john", map[string]error{"webauthn": errors.New("webauthn store down"), "oauth2": errors.New("oauth2 store down")})
			},
			expectErr: "error deleting the WebAuthn credentials: webauthn store down\nerror revoking the OAuth 2.0 sessions: oauth2 store down",
			expectLog: "Error occurred deleting data for user 'john': error deleting the WebAuthn credentials: webauthn store down\nerror revoking the OAuth 2.0 sessions: oauth2 store down\n",
		},
		{
			Name:  "ShouldWarnWhenFileWatchDisabled",
			arg:   "john",
			force: true,
			ctxSetup: func(ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{}
			},
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				up.EXPECT().DeleteUser("john").Return(nil)
				expectCleanup(sp, "john", nil)
			},
			expectOut: "Successfully deleted user 'john'.\n",
			expectLog: "Warning: authentication_backend.file.watch is disabled, a running Authelia server will not see this change until it is restarted\n",
		},
		{
			Name:  "ShouldNotWarnWhenFileWatchEnabled",
			arg:   "john",
			force: true,
			ctxSetup: func(ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{Watch: true}
			},
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				up.EXPECT().DeleteUser("john").Return(nil)
				expectCleanup(sp, "john", nil)
			},
			expectOut: "Successfully deleted user 'john'.\n",
		},
		{
			Name:  "ShouldNotWarnWhenBackendDeleteFailsWithFileWatchDisabled",
			arg:   "john",
			force: true,
			ctxSetup: func(ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{}
			},
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				up.EXPECT().DeleteUser("john").Return(errors.New("auth backend down"))
			},
			expectErr: "auth backend down",
			expectLog: "Error occurred deleting user 'john' from the authentication backend: auth backend down\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			ctx.providers.Session = &fakeSessionProvider{}

			if tc.ctxSetup != nil {
				tc.ctxSetup(ctx)
			}

			if tc.terminal != nil {
				ctx.termReader = tc.terminal
			}

			expectCheckSchemaSuccess(storageProvider)
			userProvider.EXPECT().Close().Return(nil)
			storageProvider.EXPECT().Close().Return(tc.closeErr)

			if tc.setup != nil {
				tc.setup(userProvider, storageProvider)
			}

			cmd, stdout, stderr := newTestCmd(t)

			if !tc.noForceFlag {
				cmd.Flags().Bool(cmdFlagNameForce, false, "")
			}

			if tc.force {
				require.NoError(t, cmd.Flags().Set(cmdFlagNameForce, "true"))
			}

			err := ctx.UsersDeleteRunE()(cmd, []string{tc.arg})

			if tc.expectErr != "" {
				assert.EqualError(t, err, tc.expectErr)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.expectOut, stdout.String())
			assert.Equal(t, tc.expectLog, stderr.String())

			if tc.terminal != nil {
				assert.Equal(t, tc.expectPrompts, tc.terminal.confirmPrompts)

				for _, word := range tc.terminal.confirmWords {
					assert.Equal(t, "DELETE", word)
				}

				assert.Len(t, tc.terminal.confirmWords, len(tc.expectPrompts))
			}
		})
	}
}

type fakeSessionProvider struct {
	session.Provider

	destroyed []string
	err       error
}

func (p *fakeSessionProvider) DestroyByUsername(_ context.Context, username string, _ ...string) (err error) {
	p.destroyed = append(p.destroyed, username)

	return p.err
}

func TestUsersDeleteRunEShouldEndSessions(t *testing.T) {
	const (
		domain = "example.com"
		issuer = "https://auth.example.com"
	)

	john := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}

	testCases := []struct {
		name      string
		storage   string
		oidc      bool
		remaining map[string]int
		tasks     int
		log       string
	}{
		{"ShouldEndSessionsAndOpenIDConnectSessions", schema.SessionStorageInternal, true, map[string]int{"john": 0, "fred": 1}, 1, ""},
		{"ShouldOnlyEndSessionsWithoutOpenIDConnect", schema.SessionStorageInternal, false, map[string]int{"john": 0, "fred": 1}, 0, ""},
		{"ShouldWarnWhenSessionsAreInTheMemoryOfTheServer", schema.SessionStorageCache, true, map[string]int{"john": 1, "fred": 1}, 1, usersSessionMemoryWarning + "\n"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			store := newTestSQLiteStore(t)

			defer func() {
				_ = store.Close()
			}()

			ctx.providers.StorageProvider = &unclosableStorage{Provider: store}
			ctx.config.Session = schema.Session{
				Storage: tc.storage,
				Secret:  "a-session-secret-for-tests",
				Cookies: []schema.SessionCookie{{Domain: domain}},
			}

			if tc.oidc {
				ctx.config.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{}
			}

			// The sessions are saved the same way as the running server does, with the providers it would have.
			server := NewCmdCtx()

			server.config = ctx.config
			server.providers.StorageProvider = store
			server.providers.Cache = cache.NewMemory()

			require.NoError(t, server.providers.Finalize(server))

			strategy, err := server.providers.Session.GetStrategy(domain)
			require.NoError(t, err)

			repository, sector := storage.NewSessionRepository(store), strategy.GetIssuer()

			for username := range tc.remaining {
				subject := uuid.Must(uuid.NewRandom())

				require.NoError(t, repository.Save(t.Context(), sector, username+"-id", username+"-pid", username, time.Hour, []byte("data")))
				require.NoError(t, store.SaveUserOpaqueIdentifier(t.Context(), model.UserOpaqueIdentifier{Service: "openid", Username: username, Identifier: subject}))

				record, err := store.GetOrCreateOAuth2SessionID(t.Context(), sector, "", username+"-pid")
				require.NoError(t, err)
				require.NoError(t, store.SaveOAuth2SessionIDClient(t.Context(), sector, issuer, username+"-pid", record.SessionID.String(), "client", subject.String()))
			}

			userProvider.EXPECT().GetUser("john").Return(john, nil)
			userProvider.EXPECT().DeleteUser("john").Return(nil)
			userProvider.EXPECT().Close().Return(nil)

			cmd, _, stderr := newTestCmd(t)

			cmd.Flags().Bool(cmdFlagNameForce, true, "")

			require.NoError(t, ctx.UsersDeleteRunE()(cmd, []string{"john"}))

			assert.Equal(t, tc.log, stderr.String())

			for username, expected := range tc.remaining {
				ids, err := repository.GetIDsByUsername(t.Context(), sector, username)
				require.NoError(t, err)
				assert.Len(t, ids, expected, username)
			}

			// The Logout Token is due immediately as the running server is what delivers it.
			tasks, err := store.LoadOAuth2SessionLogoutTasksDue(t.Context(), time.Now(), 10)
			require.NoError(t, err)

			backchannel := 0

			for _, task := range tasks {
				if task.Kind == model.OAuth2SessionLogoutTaskKindBackChannel {
					backchannel++
				}
			}

			assert.Equal(t, tc.tasks, backchannel)
		})
	}
}

type unclosableStorage struct {
	storage.Provider
}

func (s *unclosableStorage) Close() (err error) {
	return nil
}

func TestUsersDeleteRunEShouldNotDeleteUserWhenSessionsCanNotBeReached(t *testing.T) {
	ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
	defer ctrl.Finish()

	expectCheckSchemaSuccess(storageProvider)
	storageProvider.EXPECT().LoadHMACKey(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, errors.New("no key"))
	storageProvider.EXPECT().Close().Return(nil)
	userProvider.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
	userProvider.EXPECT().Close().Return(nil)

	cmd, _, _ := newTestCmd(t)

	cmd.Flags().Bool(cmdFlagNameForce, true, "")

	assert.EqualError(t, ctx.UsersDeleteRunE()(cmd, []string{"john"}), "error occurred initializing the session provider: no key")
}

func TestUsersLogoutDeletedShouldReturnErrors(t *testing.T) {
	ctx, ctrl, _, storageProvider := newTestUsersCmdCtx(t)
	defer ctrl.Finish()

	provider := &fakeSessionProvider{err: errors.New("sessions down")}

	ctx.providers.Session = provider
	ctx.config.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{}

	storageProvider.EXPECT().LoadOAuth2SessionIDsByUsername(gomock.Any(), "john").Return(nil, errors.New("storage down")).AnyTimes()

	err := ctx.usersLogoutDeleted("john")

	require.Error(t, err)
	assert.ErrorContains(t, err, "error ending the sessions: sessions down\nerror ending the OpenID Connect sessions: ")
	assert.ErrorContains(t, err, "storage down")
	assert.Equal(t, []string{"john"}, provider.destroyed)
}

func TestConfigValidateSessionRunE(t *testing.T) {
	ctx, ctrl, _, _ := newTestUsersCmdCtx(t)
	defer ctrl.Finish()

	ctx.config.Session = schema.Session{Secret: "secret", Storage: "nowhere"}

	assert.ErrorContains(t, ctx.ConfigValidateSessionRunE(nil, nil), "storage")
	assert.Error(t, ctx.ConfigValidateSessionRunE(nil, nil))
}

func TestUsersGroupsListRunE(t *testing.T) {
	testCases := []struct {
		Name     string
		noFormat bool
		format   string
		expect   func(up *mocks.MockUserProvider)
		closeErr error
		rootArgs []string
		err      string
		stdout   string
	}{
		{
			Name: "ShouldRenderTable",
			expect: func(up *mocks.MockUserProvider) {
				up.EXPECT().ListGroups().Return([]string{"admins", "dev"}, nil)
			},
			stdout: "+--------+\n| Group  |\n+--------+\n| admins |\n| dev    |\n+--------+\n",
		},
		{
			Name:   "ShouldRenderJSON",
			format: cmdFlagValueFormatJSON,
			expect: func(up *mocks.MockUserProvider) {
				up.EXPECT().ListGroups().Return([]string{"admins"}, nil)
			},
			stdout: "[\n  \"admins\"\n]\n",
		},
		{
			Name:   "ShouldRejectUnknownFormat",
			format: "xml",
			err:    "flag '--format' with value 'xml' is invalid, must be one of 'table' or 'json'",
		},
		{
			Name:     "ShouldErrorWhenFormatFlagUndefined",
			noFormat: true,
			err:      "flag \"format\" does not exist",
		},
		{
			Name: "ShouldWrapProviderError",
			expect: func(up *mocks.MockUserProvider) {
				up.EXPECT().ListGroups().Return(nil, errors.New("boom"))
			},
			err: "error occurred retrieving groups: boom",
		},
		{
			Name: "ShouldReturnCloseError",
			expect: func(up *mocks.MockUserProvider) {
				up.EXPECT().ListGroups().Return([]string{"admins"}, nil)
			},
			closeErr: errors.New("unbind failed"),
			err:      "error occurred closing the authentication backend: unbind failed",
			stdout:   "+--------+\n| Group  |\n+--------+\n| admins |\n+--------+\n",
		},
		{
			Name:     "ShouldNotRequireStorage",
			rootArgs: []string{"users", "groups", "list", "--format", "json"},
			stdout:   `["admins","dev"]`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			if tc.rootArgs != nil {
				t.Setenv(cmdFlagEnvNameConfig, "")

				dir := t.TempDir()
				database := filepath.Join(dir, "users.yml")
				config := filepath.Join(dir, "configuration.yml")

				require.NoError(t, os.WriteFile(database, testUserDatabaseContent, 0600))
				require.NoError(t, os.WriteFile(config, []byte("authentication_backend:\n  file:\n    path: '"+database+"'\n"), 0600))

				root := NewRootCmd()
				out := &bytes.Buffer{}
				root.SetOut(out)
				root.SetErr(&bytes.Buffer{})
				root.SetArgs(append(tc.rootArgs, "--config", config))

				require.NoError(t, root.Execute())
				assert.JSONEq(t, tc.stdout, out.String())

				return
			}

			ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			ctx.providers.StorageProvider = nil

			userProvider.EXPECT().Close().Return(tc.closeErr)

			if tc.expect != nil {
				tc.expect(userProvider)
			}

			cmd, stdout, _ := newTestCmd(t)

			if !tc.noFormat {
				cmd.Flags().String(cmdFlagNameFormat, cmdFlagValueFormatTable, "")
			}

			if tc.format != "" {
				require.NoError(t, cmd.Flags().Set(cmdFlagNameFormat, tc.format))
			}

			err := ctx.UsersGroupsListRunE()(cmd, nil)

			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.err)
			}

			assert.Equal(t, tc.stdout, stdout.String())
		})
	}
}

func TestUsersGroupsAddRunE(t *testing.T) {
	testCases := []struct {
		Name     string
		group    string
		expect   func(up *mocks.MockUserProvider)
		closeErr error
		err      string
		stdout   string
	}{
		{
			Name:  "ShouldCreateGroup",
			group: "admins",
			expect: func(up *mocks.MockUserProvider) {
				up.EXPECT().AddGroup("admins").Return(nil)
			},
			stdout: "Successfully created group 'admins'.\n",
		},
		{
			Name:  "ShouldWrapProviderError",
			group: "admins",
			expect: func(up *mocks.MockUserProvider) {
				up.EXPECT().AddGroup("admins").Return(errors.New("boom"))
			},
			err: "error occurred creating group 'admins': boom",
		},
		{
			Name:  "ShouldRejectInvalidGroupName",
			group: "admins ",
			err:   "group name 'admins ' is invalid: The group name must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters.",
		},
		{
			Name:  "ShouldRejectDotGroupName",
			group: ".",
			err:   "group name '.' is invalid: The group name must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters.",
		},
		{
			Name:  "ShouldRejectDotDotGroupName",
			group: "..",
			err:   "group name '..' is invalid: The group name must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters.",
		},
		{
			Name:  "ShouldReturnCloseError",
			group: "admins",
			expect: func(up *mocks.MockUserProvider) {
				up.EXPECT().AddGroup("admins").Return(nil)
			},
			closeErr: errors.New("unbind failed"),
			err:      "error occurred closing the authentication backend: unbind failed",
			stdout:   "Successfully created group 'admins'.\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			ctx.providers.StorageProvider = nil

			userProvider.EXPECT().Close().Return(tc.closeErr)

			if tc.expect != nil {
				tc.expect(userProvider)
			}

			cmd, stdout, _ := newTestCmd(t)

			err := ctx.UsersGroupsAddRunE()(cmd, []string{tc.group})

			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.err)
			}

			assert.Equal(t, tc.stdout, stdout.String())
		})
	}
}

func TestUsersGroupsDeleteRunE(t *testing.T) {
	testCases := []struct {
		Name     string
		force    bool
		terminal *fakeTerminalReader
		expect   func(up *mocks.MockUserProvider)
		closeErr error
		err      string
		stdout   string
		prompts  []string
	}{
		{
			Name:     "ShouldPromptAndProceedWhenConfirmed",
			terminal: &fakeTerminalReader{confirmed: true},
			expect: func(up *mocks.MockUserProvider) {
				up.EXPECT().DeleteGroup("admins").Return(nil)
			},
			stdout:  "Successfully deleted group 'admins'.\n",
			prompts: []string{"This will delete the group 'admins' from the authentication backend, this is not reversible, type 'DELETE' and press return to continue: "},
		},
		{
			Name:     "ShouldAbortWhenDeclined",
			terminal: &fakeTerminalReader{},
			err:      "cancelling deletion of group 'admins' as it was not confirmed",
			prompts:  []string{"This will delete the group 'admins' from the authentication backend, this is not reversible, type 'DELETE' and press return to continue: "},
		},
		{
			Name:     "ShouldSkipPromptWithForce",
			force:    true,
			terminal: &fakeTerminalReader{},
			expect: func(up *mocks.MockUserProvider) {
				up.EXPECT().DeleteGroup("admins").Return(nil)
			},
			stdout: "Successfully deleted group 'admins'.\n",
		},
		{
			Name:     "ShouldRequireForceWhenNotTerminal",
			terminal: &fakeTerminalReader{err: ErrStdinIsNotTerminal},
			err:      "you must either use an interactive terminal or use the --force flag",
			prompts:  []string{"This will delete the group 'admins' from the authentication backend, this is not reversible, type 'DELETE' and press return to continue: "},
		},
		{
			Name:  "ShouldWrapProviderError",
			force: true,
			expect: func(up *mocks.MockUserProvider) {
				up.EXPECT().DeleteGroup("admins").Return(errors.New("boom"))
			},
			err: "error occurred deleting group 'admins': boom",
		},
		{
			Name:  "ShouldReturnCloseError",
			force: true,
			expect: func(up *mocks.MockUserProvider) {
				up.EXPECT().DeleteGroup("admins").Return(nil)
			},
			closeErr: errors.New("unbind failed"),
			err:      "error occurred closing the authentication backend: unbind failed",
			stdout:   "Successfully deleted group 'admins'.\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			ctx.providers.StorageProvider = nil

			if tc.terminal != nil {
				ctx.termReader = tc.terminal
			}

			userProvider.EXPECT().Close().Return(tc.closeErr)

			if tc.expect != nil {
				tc.expect(userProvider)
			}

			cmd, stdout, _ := newTestCmd(t)
			cmd.Flags().Bool(cmdFlagNameForce, false, "")

			if tc.force {
				require.NoError(t, cmd.Flags().Set(cmdFlagNameForce, "true"))
			}

			err := ctx.UsersGroupsDeleteRunE()(cmd, []string{"admins"})

			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.err)
			}

			assert.Equal(t, tc.stdout, stdout.String())

			if tc.terminal != nil {
				assert.Equal(t, tc.prompts, tc.terminal.confirmPrompts)

				for _, word := range tc.terminal.confirmWords {
					assert.Equal(t, "DELETE", word)
				}

				assert.Len(t, tc.terminal.confirmWords, len(tc.prompts))
			}
		})
	}
}

type errWriter struct{}

func (errWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

type fakeTerminalReader struct {
	passwords      []string
	err            error
	prompts        []string
	flags          []string
	confirmed      bool
	confirmPrompts []string
	confirmWords   []string
}

func (f *fakeTerminalReader) ReadPassword(prompt, flag string) (string, error) {
	f.prompts = append(f.prompts, prompt)
	f.flags = append(f.flags, flag)

	if len(f.passwords) == 0 {
		return "", f.err
	}

	password := f.passwords[0]
	f.passwords = f.passwords[1:]

	return password, nil
}

func (f *fakeTerminalReader) ReadConfirmation(prompt, word string) (bool, error) {
	f.confirmPrompts = append(f.confirmPrompts, prompt)
	f.confirmWords = append(f.confirmWords, word)

	return f.confirmed, f.err
}

func testPromptAttribute(in io.Reader, out io.Writer, user *authentication.UserDetailsExtended, attr string, meta authentication.UserManagementAttributeMetadata) error {
	return NewCmdCtx().usersAddPromptAttribute(bufio.NewScanner(in), out, user, attr, meta)
}

func newTestCmd(t *testing.T) (cmd *cobra.Command, stdout, stderr *bytes.Buffer) {
	t.Helper()

	cmd = &cobra.Command{Use: "test"}
	stdout, stderr = &bytes.Buffer{}, &bytes.Buffer{}
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)

	return cmd, stdout, stderr
}

func newTestUsersCmdCtx(t *testing.T) (ctx *CmdCtx, ctrl *gomock.Controller, userProvider *mocks.MockUserProvider, storageProvider *mocks.MockStorage) {
	t.Helper()

	ctrl = gomock.NewController(t)
	userProvider = mocks.NewMockUserProvider(ctrl)
	storageProvider = mocks.NewMockStorage(ctrl)

	ctx = NewCmdCtx()
	ctx.providers.UserProvider = userProvider
	ctx.providers.StorageProvider = storageProvider
	ctx.cconfig = NewCmdCtxConfig()

	return ctx, ctrl, userProvider, storageProvider
}

func newTestSupportedAttributes() map[string]authentication.UserManagementAttributeMetadata {
	return map[string]authentication.UserManagementAttributeMetadata{
		authentication.AttributeUsername:    {Type: authentication.Text, Label: "Username"},
		authentication.AttributePassword:    {Type: authentication.Password, Label: "Password"},
		authentication.AttributeDisplayName: {Type: authentication.Text, Label: "Display Name"},
		authentication.AttributeMail:        {Type: authentication.Text, Label: "Email"},
		authentication.AttributeGroups:      {Type: authentication.Groups, Multiple: true, Label: "Groups"},
		"extra.employee_id":                 {Type: authentication.Text, Label: "Employee ID"},
		"extra.cost_center":                 {Type: authentication.Text},
	}
}

func newTestFormatUsers(t *testing.T) []authentication.UserDetailsExtended {
	t.Helper()

	profile, err := url.Parse("https://example.com/john")
	require.NoError(t, err)

	return []authentication.UserDetailsExtended{
		{
			UserDetails: &authentication.UserDetails{Username: "john", DisplayName: "John Doe", Emails: []string{"john@example.com"}, Groups: []string{"admins"}},
			GivenName:   "John",
			FamilyName:  "Doe",
			Profile:     profile,
			Extra:       map[string]any{"employee_id": "123"},
		},
	}
}

func marshalTestUser(user authentication.UserDetailsExtended) (string, error) {
	data, err := json.Marshal(&user)
	if err != nil {
		return "", err
	}

	var m map[string]any

	if err = json.Unmarshal(data, &m); err != nil {
		return "", err
	}

	if user.Password != "" {
		m[authentication.AttributePassword] = user.Password
	}

	out, err := json.Marshal(m)
	if err != nil {
		return "", err
	}

	return string(out), nil
}
