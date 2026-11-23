// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"bufio"
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-ldap/ldap/v3"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/storage"
	"github.com/authelia/authelia/v4/internal/utils"
)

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
		expect func(up *mocks.MockUserProvider, sp *mocks.MockStorage)
		err    string
	}{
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

func newTestSupportedAttributes() map[string]authentication.UserManagementAttributeMetadata {
	return map[string]authentication.UserManagementAttributeMetadata{
		authentication.AttributeUsername:    {Type: authentication.Text, Label: "Username"},
		authentication.AttributePassword:    {Type: authentication.Password, Label: "Password"},
		authentication.AttributeDisplayName: {Type: authentication.Text, Label: "Display Name"},
		authentication.AttributeMail:        {Type: authentication.Text, Label: "Email"},
		authentication.AttributeGroups:      {Type: authentication.Groups, Multiple: true, Label: "Groups"},
		"extra.employee_id":                 {Type: authentication.Text, Label: "Employee ID"},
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
			assert.Less(t, strings.Index(out, authentication.AttributeUsername), strings.Index(out, authentication.AttributeMail))
		})
	}
}

func TestUsersRunE(t *testing.T) {
	testCases := []struct {
		Name  string
		runE  func(ctx *CmdCtx) CobraRunECmd
		flags func(cmd *cobra.Command)
		next  func(up *mocks.MockUserProvider) *gomock.Call
		err   string
	}{
		{
			Name: "Get",
			runE: func(ctx *CmdCtx) CobraRunECmd { return ctx.UsersGetRunE() },
			flags: func(cmd *cobra.Command) {
				cmd.Flags().String(cmdFlagNameFormat, cmdFlagValueFormatTable, "")
				cmd.Flags().StringSlice(cmdFlagNameFields, nil, "")
			},
			next: func(up *mocks.MockUserProvider) *gomock.Call {
				first := up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
				up.EXPECT().GetUser("john").Return(nil, errors.New("not found")).After(first)

				return first
			},
			err: "error occurred retrieving user 'john': not found",
		},
		{
			Name: "List",
			runE: func(ctx *CmdCtx) CobraRunECmd { return ctx.UsersListRunE() },
			flags: func(cmd *cobra.Command) {
				cmd.Flags().String(cmdFlagNameFormat, cmdFlagValueFormatTable, "")
				cmd.Flags().StringSlice(cmdFlagNameFields, nil, "")
			},
			next: func(up *mocks.MockUserProvider) *gomock.Call {
				first := up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
				up.EXPECT().ListUsers().Return(nil, errors.New("not found")).After(first)

				return first
			},
			err: "error occurred retrieving user list: not found",
		},
		{
			Name: "Add",
			runE: func(ctx *CmdCtx) CobraRunECmd { return ctx.UsersAddRunE() },
			next: func(up *mocks.MockUserProvider) *gomock.Call {
				first := up.EXPECT().GetRequiredAttributes().Return(nil)
				up.EXPECT().GetSupportedAttributes().Return(nil).After(first)

				return first
			},
			err: "username is required",
		},
		{
			Name: "Delete",
			runE: func(ctx *CmdCtx) CobraRunECmd { return ctx.UsersDeleteRunE() },
			next: func(up *mocks.MockUserProvider) *gomock.Call {
				return up.EXPECT().GetUser("john").Return(nil, errors.New("not found"))
			},
			err: "not found",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			t.Run("ShouldCheckSchema", func(t *testing.T) {
				ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
				defer ctrl.Finish()

				gomock.InOrder(
					storageProvider.EXPECT().SchemaVersion(gomock.Any()).Return(1, nil),
					storageProvider.EXPECT().SchemaLatestVersion().Return(1, nil),
					storageProvider.EXPECT().SchemaEncryptionCheckKey(gomock.Any(), false).Return(storage.EncryptionValidationResult{}, nil),
					tc.next(userProvider),
				)
				userProvider.EXPECT().Close().Return(nil)
				storageProvider.EXPECT().Close().Return(nil)

				cmd, _, _ := newTestCmd(t)

				if tc.flags != nil {
					tc.flags(cmd)
				}

				assert.EqualError(t, tc.runE(ctx)(cmd, []string{"john"}), tc.err)
			})

			t.Run("ShouldReturnSchemaError", func(t *testing.T) {
				ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
				defer ctrl.Finish()

				storageProvider.EXPECT().SchemaVersion(gomock.Any()).Return(0, nil)
				storageProvider.EXPECT().SchemaLatestVersion().Return(1, nil)
				userProvider.EXPECT().Close().Return(nil)
				storageProvider.EXPECT().Close().Return(nil)

				cmd, _, _ := newTestCmd(t)

				if tc.flags != nil {
					tc.flags(cmd)
				}

				assert.EqualError(t, tc.runE(ctx)(cmd, []string{"john"}), "command requires the use of a up to date schema version: storage schema outdated: version 0 is outdated please migrate to version 1 in order to use this command or use an older binary")
			})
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
			Name:  "ShouldIncludeMetadataInJSON",
			arg:   "JOHN",
			flags: map[string]string{cmdFlagNameFormat: cmdFlagValueFormatJSON},
			expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
				up.EXPECT().GetUser("JOHN").Return(john(), nil)
				sp.EXPECT().LoadUserInfoAndMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{Username: "john", Method: "totp", HasTOTP: true, LastLoggedIn: &loggedIn}, nil)
			},
			stdout: "[\n  {\n    \"display_name\": \"John Doe\",\n    \"has_totp\": true,\n    \"last_logged_in\": \"2026-01-02T03:04:05Z\",\n    \"mail\": [\n      \"john@example.com\"\n    ],\n    \"method\": \"totp\",\n    \"username\": \"john\"\n  }\n]\n",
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
			stdout: "[\n  {\n    \"display_name\": \"John Doe\",\n    \"username\": \"john\"\n  },\n  {\n    \"display_name\": \"Harry Potter\",\n    \"has_webauthn\": true,\n    \"user_created_at\": \"2026-01-02T03:04:05Z\",\n    \"username\": \"harry\"\n  }\n]\n",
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

// newTestFormatUsers builds a new user object for format testing.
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

func TestFormatUserOutput(t *testing.T) {
	t.Run("ShouldEncodeJSONAndStripEmptyFields", func(t *testing.T) {
		var buf bytes.Buffer

		err := FormatUserOutput(&buf, newTestFormatUsers(t), nil, cmdFlagValueFormatJSON)
		require.NoError(t, err)
		assert.Contains(t, buf.String(), `"username": "john"`)
		assert.NotContains(t, buf.String(), `"middle_name"`)
	})

	t.Run("ShouldRenderTableWithKnownAndExtraFields", func(t *testing.T) {
		users := newTestFormatUsers(t)

		var buf bytes.Buffer

		fields := []string{
			authentication.AttributeUsername,
			authentication.AttributeDisplayName,
			authentication.AttributeMail,
			authentication.AttributeGroups,
			authentication.AttributeGivenName,
			authentication.AttributeFamilyName,
			authentication.AttributeProfile,
			"extra.employee_id",
			"extra.unknown_field",
		}

		err := FormatUserOutput(&buf, users, fields, cmdFlagValueFormatTable)
		require.NoError(t, err)

		out := buf.String()
		assert.Contains(t, out, "john")
		assert.Contains(t, out, "John Doe")
		assert.Contains(t, out, "john@example.com")
		assert.Contains(t, out, "admins")
		assert.Contains(t, out, "123")
		assert.Contains(t, out, "https://example.com/john")
	})

	t.Run("ShouldFallBackToGeneratedLabelForUnknownField", func(t *testing.T) {
		var buf bytes.Buffer

		err := FormatUserOutput(&buf, newTestFormatUsers(t), []string{"extra.employee_id"}, cmdFlagValueFormatTable)
		require.NoError(t, err)
		assert.Contains(t, buf.String(), "Employee Id")
	})

	t.Run("ShouldJoinMultiValuedExtras", func(t *testing.T) {
		users := newTestFormatUsers(t)
		users[0].Extra = map[string]any{"any_tags": []any{"a", 2, "c"}, "string_tags": []string{"x", "y"}, "scalar": 7}

		var buf bytes.Buffer

		err := FormatUserOutput(&buf, users, []string{"extra.any_tags", "extra.string_tags", "extra.scalar"}, cmdFlagValueFormatTable)
		require.NoError(t, err)

		assert.Equal(t, ""+
			"+----------+-------------+--------+\n"+
			"| Any Tags | String Tags | Scalar |\n"+
			"+----------+-------------+--------+\n"+
			"| a, 2, c  | x, y        | 7      |\n"+
			"+----------+-------------+--------+\n", buf.String())
	})
}

func TestAttributeFieldLabel(t *testing.T) {
	testCases := []struct {
		name     string
		field    string
		expected string
	}{
		{name: "ShouldTitleCaseSingleWord", field: "gender", expected: "Gender"},
		{name: "ShouldTitleCaseSnakeCase", field: "phone_number", expected: "Phone Number"},
		{name: "ShouldStripExtraPrefix", field: "extra.employee_id", expected: "Employee Id"},
		{name: "ShouldTitleCaseNonASCII", field: "extra.élan_ǆungla", expected: "Élan ǅungla"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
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
		Payload     string
		Interactive bool
		User        *authentication.UserDetailsExtended
		Setup       func(ctx *CmdCtx)
		Expect      func(up *mocks.MockUserProvider, sp *mocks.MockStorage)
		CloseErr    error
		Err         string
		Stdout      string
		Stderr      string
	}{
		{
			Name: "ShouldCreateUserFromJSONStdin",
			User: &johnFull,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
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
			Stdout: "Successfully created user 'john'.\n",
		},
		{
			Name: "ShouldSkipMetadataCreationWhenAlreadyExists",
			User: &john,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(nil)
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, nil)
			},
			Stdout: "Successfully created user 'john'.\n",
		},
		{
			Name: "ShouldCreateMetadataOnce",
			User: &john,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil).Times(1)
				up.EXPECT().AddUser(gomock.Any()).Return(nil).Times(1)
				up.EXPECT().GetUser("john").Return(canonical, nil).Times(1)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, sql.ErrNoRows).Times(1)
				sp.EXPECT().CreateNewUserMetadata(gomock.Any(), "john").Return(nil).Times(1)
			},
			Stdout: "Successfully created user 'john'.\n",
		},
		{
			Name:    "ShouldErrorOnMalformedJSON",
			Payload: "{not-json",
			Err:     "error parsing user JSON: invalid character 'n' looking for beginning of object key string",
		},
		{
			Name:    "ShouldRejectUnknownJSONField",
			Payload: `{"username":"john","password":"apple123","emails":["john@example.com"]}`,
			Err:     "error parsing user JSON: unknown field 'emails'",
		},
		{
			Name:    "ShouldRejectUnknownJSONFields",
			Payload: `{"username":"john","password":"apple123","last_logged_in":"2026-01-01T00:00:00Z","displayName":"John"}`,
			Err:     "error parsing user JSON: unknown fields 'displayName', 'last_logged_in'",
		},
		{
			Name:    "ShouldRejectUnknownJSONAddressField",
			Payload: `{"username":"john","password":"apple123","address":{"locality":"Anytown","city":"Anytown"}}`,
			Err:     "error parsing user JSON: unknown field 'address.city'",
		},
		{
			Name:    "ShouldRejectNonObjectJSONAddress",
			Payload: `{"username":"john","password":"apple123","address":"1 Main St"}`,
			Err:     "error parsing user JSON: invalid address: json: cannot unmarshal string into Go value of type map[string]jsontext.Value",
		},
		{
			Name:    "ShouldAcceptKnownJSONAddressFields",
			Payload: `{"username":"john","password":"apple123","address":{"street_address":"1 Main St","locality":"Anytown","region":"CA","postal_code":"90210","country":"US"}}`,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).DoAndReturn(func(user *authentication.UserDetailsExtended) error {
					assert.Equal(t, &authentication.UserDetailsAddress{StreetAddress: "1 Main St", Locality: "Anytown", Region: "CA", PostalCode: "90210", Country: "US"}, user.Address)

					return nil
				})
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, nil)
			},
			Stdout: "Successfully created user 'john'.\n",
		},
		{
			Name: "ShouldReturnCloseError",
			User: &john,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(nil)
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, nil)
			},
			CloseErr: errors.New("close failed"),
			Err:      "error occurred closing the storage provider: close failed",
			Stdout:   "Successfully created user 'john'.\n",
		},
		{
			Name: "ShouldErrorOnMissingFile",
			Err:  "error reading file '/does/not/exist.json': open /does/not/exist.json: no such file or directory",
		},
		{
			Name: "ShouldRejectMissingUsername",
			User: &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, Password: "apple123"},
			Err:  "username is required",
		},
		{
			Name:        "ShouldRejectEmptyInteractiveUsername",
			Interactive: true,
			Payload:     "\n",
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
				up.EXPECT().GetSupportedAttributes().Return(map[string]authentication.UserManagementAttributeMetadata{authentication.AttributeUsername: {Type: authentication.Text}})
			},
			Err:    "username is required",
			Stdout: "Enter username: ",
		},
		{
			Name: "ShouldRejectEmptyPassword",
			User: &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}},
			Err:  "password is required",
		},
		{
			Name: "ShouldRejectInvalidUsername",
			User: &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john doe"}, Password: "apple123"},
			Err:  "username 'john doe' is invalid: The username must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, or a valid email address.",
		},
		{
			Name: "ShouldRejectInvalidEmail",
			User: &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john", Emails: []string{"not-an-email"}}, Password: "apple123"},
			Err:  "email address 'not-an-email' is invalid",
		},
		{
			Name: "ShouldRejectUnknownGroup",
			User: &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john", Groups: []string{"dev", "ops"}}, Password: "apple123"},
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ListGroups().Return([]string{"dev"}, nil)
			},
			Err: "group validation failed for user 'john': group not found: 'ops'",
		},
		{
			Name: "ShouldRejectUserDataTheBackendRejects",
			User: &john,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(errors.New("family name is required"))
			},
			Err: "validation failed for user 'john': family name is required",
		},
		{
			Name: "ShouldRejectPasswordViolatingPolicy",
			User: &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}, Password: "short"},
			Setup: func(ctx *CmdCtx) {
				ctx.config.PasswordPolicy.Standard.Enabled = true
				ctx.config.PasswordPolicy.Standard.MinLength = 20
			},
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
			},
			Err: "password does not meet policy requirements: the supplied password does not met the security policy",
		},
		{
			Name: "ShouldNotCreateMetadataWhenEntryAbsentAfterFailedAdd",
			User: &john,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(errors.New("backend unavailable"))
				up.EXPECT().GetUser("john").Return(nil, authentication.ErrUserNotFound)
			},
			Err: "error occurred creating user 'john': backend unavailable",
		},
		{
			Name: "ShouldNotLookUpUserWhenAddFailsBecauseUserExists",
			User: &john,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(authentication.ErrUserExists)
			},
			Err: "error occurred creating user 'john': user already exists",
		},
		{
			Name: "ShouldNotLookUpUserWhenAddFailsBecauseEntryExists",
			User: &john,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(ldap.NewError(ldap.LDAPResultEntryAlreadyExists, errors.New("exists")))
			},
			Err: "error occurred creating user 'john': LDAP Result Code 68 \"Entry Already Exists\": exists",
		},
		{
			Name: "ShouldReturnBothErrorsWhenLookupAfterFailedAddFails",
			User: &john,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(rollbackErr)
				up.EXPECT().GetUser("john").Return(nil, errors.New("connection refused"))
			},
			Err: "error occurred creating user 'john': failed to assign groups for user 'john': denied\nfailed to remove user 'john' after group assignment failure, the disabled entry 'cn=john,ou=users,dc=example,dc=com' was left behind: no\nerror occurred checking whether user 'john' exists after the failure: connection refused",
		},
		{
			Name: "ShouldCreateMetadataWhenEntryExistsAfterFailedAdd",
			User: &john,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				gomock.InOrder(
					up.EXPECT().ValidateUserData(gomock.Any()).Return(nil),
					up.EXPECT().AddUser(gomock.Any()).Return(rollbackErr),
					up.EXPECT().GetUser("john").Return(canonical, nil),
					sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, sql.ErrNoRows),
					sp.EXPECT().CreateNewUserMetadata(gomock.Any(), "john").Return(nil),
				)
			},
			Err: "error occurred creating user 'john': failed to assign groups for user 'john': denied\nfailed to remove user 'john' after group assignment failure, the disabled entry 'cn=john,ou=users,dc=example,dc=com' was left behind: no\nuser 'john' is present in the authentication backend; its metadata was ensured",
		},
		{
			Name: "ShouldReturnBackendErrorAloneWhenActiveDirectoryLeftoverIsNotFound",
			User: &john,
			Setup: func(ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.LDAP = &schema.AuthenticationBackendLDAP{Implementation: schema.LDAPImplementationActiveDirectory}
			},
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(rollbackErr)
				up.EXPECT().GetUser("john").Return(nil, authentication.ErrUserNotFound)
			},
			Err: "error occurred creating user 'john': failed to assign groups for user 'john': denied\nfailed to remove user 'john' after group assignment failure, the disabled entry 'cn=john,ou=users,dc=example,dc=com' was left behind: no",
		},
		{
			Name: "ShouldReportMetadataFailureWhenEntryExistsAfterFailedAdd",
			User: &john,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(errors.New("denied"))
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, sql.ErrNoRows)
				sp.EXPECT().CreateNewUserMetadata(gomock.Any(), "john").Return(errors.New("database locked"))
			},
			Err: "error occurred creating user 'john': denied\nuser 'john' is present in the authentication backend but its metadata could not be created: database locked",
		},
		{
			Name: "ShouldReportUserCreatedWhenMetadataFails",
			User: &john,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(nil)
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, sql.ErrNoRows)
				sp.EXPECT().CreateNewUserMetadata(gomock.Any(), "john").Return(errors.New("database locked"))
			},
			Err: "user 'john' was created but its metadata could not be created: database locked",
		},
		{
			Name: "ShouldReturnErrorWhenMetadataLoadFails",
			User: &john,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(nil)
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, errors.New("error retrieving user Metadata for user 'john': connection reset"))
			},
			Err: "user 'john' was created but its metadata could not be loaded: error retrieving user Metadata for user 'john': connection reset",
		},
		{
			Name: "ShouldReportUserCreatedWhenCanonicalLookupFails",
			User: &john,
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(nil)
				up.EXPECT().GetUser("john").Return(nil, errors.New("connection refused"))
			},
			Err: "user 'john' was created but its canonical username could not be retrieved to create its metadata: connection refused",
		},
		{
			Name: "ShouldWarnWhenFileWatchDisabled",
			User: &john,
			Setup: func(ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{}
			},
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(nil)
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, nil)
			},
			Stdout: "Successfully created user 'john'.\n",
			Stderr: "Warning: authentication_backend.file.watch is disabled, a running Authelia server will not see this change until it is restarted\n",
		},
		{
			Name: "ShouldNotWarnWhenFileWatchEnabled",
			User: &john,
			Setup: func(ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{Watch: true}
			},
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(nil)
				up.EXPECT().GetUser("john").Return(canonical, nil)
				sp.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, nil)
			},
			Stdout: "Successfully created user 'john'.\n",
		},
		{
			Name: "ShouldNotWarnWhenAddFailsWithFileWatchDisabled",
			User: &john,
			Setup: func(ctx *CmdCtx) {
				ctx.config.AuthenticationBackend.File = &schema.AuthenticationBackendFile{}
			},
			Expect: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				up.EXPECT().AddUser(gomock.Any()).Return(errors.New("backend unavailable"))
				up.EXPECT().GetUser("john").Return(nil, authentication.ErrUserNotFound)
			},
			Err: "error occurred creating user 'john': backend unavailable",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			if tc.Setup != nil {
				tc.Setup(ctx)
			}

			expectCheckSchemaSuccess(storageProvider)
			userProvider.EXPECT().Close().Return(nil)
			storageProvider.EXPECT().Close().Return(tc.CloseErr)

			if tc.Expect != nil {
				tc.Expect(userProvider, storageProvider)
			}

			cmd, stdout, stderr := newTestCmd(t)
			cmd.Flags().StringP(cmdFlagNameFile, "f", "", "")

			switch {
			case tc.Interactive:
				cmd.SetIn(strings.NewReader(tc.Payload))
			case tc.User != nil:
				payload, err := marshalTestUser(*tc.User)
				require.NoError(t, err)

				cmd.SetIn(strings.NewReader(payload))
				require.NoError(t, cmd.Flags().Set(cmdFlagNameFile, "-"))
			case tc.Payload != "":
				cmd.SetIn(strings.NewReader(tc.Payload))
				require.NoError(t, cmd.Flags().Set(cmdFlagNameFile, "-"))
			default:
				require.NoError(t, cmd.Flags().Set(cmdFlagNameFile, "/does/not/exist.json"))
			}

			err := ctx.UsersAddRunE()(cmd, nil)

			if tc.Err != "" {
				require.EqualError(t, err, tc.Err)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tc.Stdout, stdout.String())
			assert.Equal(t, tc.Stderr, stderr.String())
		})
	}
}

func TestUsersAddValidationError(t *testing.T) {
	user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john", Emails: []string{"bad"}}}

	testCases := []struct {
		Name     string
		Err      error
		Expected string
	}{
		{Name: "ShouldMapUsernameRequired", Err: &authentication.NewUserError{Reason: authentication.ErrUsernameIsRequired}, Expected: "username is required"},
		{Name: "ShouldMapUsernameInvalid", Err: &authentication.NewUserError{Reason: authentication.ErrUsernameInvalid}, Expected: "username 'john' is invalid: The username must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, or a valid email address."},
		{Name: "ShouldMapPasswordRequired", Err: &authentication.NewUserError{Reason: authentication.ErrPasswordIsRequired}, Expected: "password is required"},
		{Name: "ShouldMapDisplayNameInvalid", Err: &authentication.NewUserError{Reason: authentication.ErrDisplayNameInvalid}, Expected: "display name is invalid: The display name must be 1 to 100 printable characters with no line breaks or control characters."},
		{Name: "ShouldMapGroupNameInvalid", Err: &authentication.NewUserError{Reason: authentication.ErrGroupNameInvalid, Group: " admins"}, Expected: "group name ' admins' is invalid: The group name must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters."},
		{Name: "ShouldMapEmailInvalid", Err: &authentication.NewUserError{Reason: authentication.ErrEmailInvalid}, Expected: "email address 'bad' is invalid"},
		{Name: "ShouldMapGroupNotFound", Err: &authentication.NewUserError{Reason: authentication.ErrGroupNotFound, Err: fmt.Errorf("%w: 'ops'", authentication.ErrGroupNotFound)}, Expected: "group validation failed for user 'john': group not found: 'ops'"},
		{Name: "ShouldMapGroupLookupFailed", Err: &authentication.NewUserError{Reason: authentication.ErrGroupLookupFailed, Err: errors.New("connection refused")}, Expected: "error occurred retrieving groups to validate user 'john': connection refused"},
		{Name: "ShouldMapUserDataValidationFailed", Err: &authentication.NewUserError{Reason: authentication.ErrUserDataValidationFailed, Err: errors.New("family name is required")}, Expected: "validation failed for user 'john': family name is required"},
		{Name: "ShouldMapPasswordWeak", Err: &authentication.NewUserError{Reason: authentication.ErrPasswordWeak, Err: errors.New("too short")}, Expected: "password does not meet policy requirements: too short"},
		{Name: "ShouldWrapOtherErrors", Err: errors.New("something else"), Expected: "validation failed for user 'john': something else"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.EqualError(t, usersAddValidationError(user, tc.Err), tc.Expected)
		})
	}
}

// marshalTestUser builds the JSON payload used by `users add --file -` from a Go value instead of a checked-in
// fixture file.
func marshalTestUser(user authentication.UserDetailsExtended) (string, error) {
	data, err := json.Marshal(&user)
	if err != nil {
		return "", err
	}

	// The 'password' field is deliberately excluded from MarshalJSON (ingest-only), so it must be injected
	// manually to build a representative "add user" payload.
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
		Required  []string
		Supported map[string]authentication.UserManagementAttributeMetadata
		Input     string
		InReader  io.Reader
		Reader    *fakeTerminalReader
		Err       string
		Expect    func(t *testing.T, user *authentication.UserDetailsExtended)
	}{
		{
			Name:      "ShouldPromptSeveralAttributesFromSingleInput",
			Required:  []string{authentication.AttributeUsername, authentication.AttributeMail},
			Supported: supportedAll,
			Input:     "john\njohn@example.com\ngroups,extra.ids,extra.flags,extra.level,profile\nadmins, dev\n1, 2\nyes, no\n7\nhttps://example.com\n",
			Expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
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
			Required:  []string{authentication.AttributeUsername},
			Supported: map[string]authentication.UserManagementAttributeMetadata{authentication.AttributeUsername: {Type: authentication.Text}},
			Input:     "john",
			Expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Equal(t, "john", user.GetUsername())
			},
		},
		{
			Name:      "ShouldErrorOnEOFMidway",
			Required:  []string{authentication.AttributeUsername, authentication.AttributeMail},
			Supported: supportedAll,
			Input:     "john\n",
			Err:       "error reading mail: unexpected EOF",
		},
		{
			Name:      "ShouldReturnUserOnEOFAtOptionalSelection",
			Required:  []string{authentication.AttributeUsername},
			Supported: supportedAll,
			Input:     "john\n",
			Expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Equal(t, "john", user.GetUsername())
			},
		},
		{
			Name:      "ShouldErrorOnReadErrorAtOptionalSelection",
			Required:  []string{authentication.AttributeUsername},
			Supported: supportedAll,
			InReader:  io.MultiReader(strings.NewReader("john\n"), errReader{}),
			Err:       "error reading additional attributes: read failed",
		},
		{
			Name:      "ShouldSkipEmptyOptionalValues",
			Required:  []string{authentication.AttributeUsername},
			Supported: supportedAll,
			Input:     "john\nmail,profile,groups,extra.ids,extra.flags,extra.level\n\n\n\n\n\n\n",
			Expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Nil(t, user.Emails)
				assert.Nil(t, user.Profile)
				assert.Nil(t, user.Groups)
				assert.Nil(t, user.Extra)
			},
		},
		{
			Name:      "ShouldSkipEmptyOptionalSelection",
			Required:  []string{authentication.AttributeUsername},
			Supported: supportedAll,
			Input:     "john\n\n",
			Expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Nil(t, user.Emails)
			},
		},
		{
			Name:      "ShouldErrorOnUnsupportedOptionalSelection",
			Required:  []string{authentication.AttributeUsername},
			Supported: supportedAll,
			Input:     "john\nbogus\n",
			Err:       "attribute 'bogus' is not supported by the configured authentication backend",
		},
		{
			Name:      "ShouldErrorOnEOFForMultiValue",
			Required:  []string{authentication.AttributeGroups},
			Supported: supportedAll,
			Err:       "error reading groups: unexpected EOF",
		},
		{
			Name:      "ShouldErrorOnEOFForTypedValue",
			Required:  []string{"extra.level"},
			Supported: supportedAll,
			Err:       "error reading extra.level: unexpected EOF",
		},
		{
			Name:      "ShouldSkipTypedListWithOnlySeparators",
			Required:  []string{authentication.AttributeUsername},
			Supported: supportedAll,
			Input:     "john\nextra.ids\n, ,\n",
			Expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Nil(t, user.Extra)
			},
		},
		{
			Name:      "ShouldErrorOnInvalidMultiValuedNumber",
			Required:  []string{authentication.AttributeUsername},
			Supported: supportedAll,
			Input:     "john\nextra.ids\n1, x\n",
			Err:       "invalid value for attribute 'extra.ids': strconv.ParseInt: parsing \"x\": invalid syntax",
		},
		{
			Name:      "ShouldErrorOnInvalidMultiValuedBoolean",
			Required:  []string{authentication.AttributeUsername},
			Supported: supportedAll,
			Input:     "john\nextra.flags\nyes, maybe\n",
			Err:       "invalid value for attribute 'extra.flags': invalid boolean value: maybe",
		},
		{
			Name:      "ShouldPromptPasswordThroughInjectedReader",
			Required:  []string{authentication.AttributeUsername, authentication.AttributePassword},
			Supported: supportedAll,
			Input:     "john\n\n",
			Reader:    &fakeTerminalReader{passwords: []string{"secret", "secret"}},
			Expect: func(t *testing.T, user *authentication.UserDetailsExtended) {
				assert.Equal(t, "secret", user.Password)
			},
		},
		{
			Name:      "ShouldErrorOnPasswordNotTerminal",
			Required:  []string{authentication.AttributePassword},
			Supported: supportedAll,
			Reader:    &fakeTerminalReader{err: errors.New("you must either use an interactive terminal or use the --file flag")},
			Err:       "you must either use an interactive terminal or use the --file flag",
		},
		{
			Name:      "ShouldErrorOnUnsupportedRequiredAttribute",
			Required:  []string{authentication.AttributePassword},
			Supported: map[string]authentication.UserManagementAttributeMetadata{authentication.AttributeUsername: {Type: authentication.Text}},
			Err:       "required attribute 'password' is not supported by the configured authentication backend",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			if tc.Reader != nil {
				ctx.termReader = tc.Reader
			}

			userProvider.EXPECT().GetRequiredAttributes().Return(tc.Required)
			userProvider.EXPECT().GetSupportedAttributes().Return(tc.Supported)

			cmd, _, _ := newTestCmd(t)
			if tc.InReader != nil {
				cmd.SetIn(tc.InReader)
			} else {
				cmd.SetIn(strings.NewReader(tc.Input))
			}

			user, err := ctx.usersAddInteractive(cmd)

			if tc.Err != "" {
				assert.EqualError(t, err, tc.Err)
				assert.Nil(t, user)

				return
			}

			require.NoError(t, err)

			if tc.Expect != nil {
				tc.Expect(t, user)
			}
		})
	}
}

func TestUsersScanLine(t *testing.T) {
	testCases := []struct {
		Name   string
		Reader io.Reader
		Line   string
		Err    string
	}{
		{Name: "ShouldReturnTrimmedLine", Reader: strings.NewReader("  value \n"), Line: "value"},
		{Name: "ShouldErrorOnEOF", Reader: strings.NewReader(""), Err: "error reading thing: unexpected EOF"},
		{Name: "ShouldErrorOnReadError", Reader: errReader{}, Err: "error reading thing: read failed"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			line, err := usersScanLine(bufio.NewScanner(tc.Reader), "thing")

			if tc.Err != "" {
				assert.EqualError(t, err, tc.Err)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tc.Line, line)
		})
	}
}

func TestTerminalReader(t *testing.T) {
	fake := &fakeTerminalReader{confirmed: true}

	testCases := []struct {
		Name   string
		Reader TerminalReader
		Expect TerminalReader
	}{
		{Name: "ShouldDefaultToRealTerminal", Expect: terminalReader{}},
		{Name: "ShouldUseInjectedReader", Reader: fake, Expect: fake},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx := NewCmdCtx()
			ctx.termReader = tc.Reader

			assert.Equal(t, tc.Expect, ctx.terminal())
		})
	}

	t.Run("ShouldErrorRealReaderOffTerminal", func(t *testing.T) {
		_, err := terminalReader{}.ReadPassword("p", "file")
		assert.EqualError(t, err, "you must either use an interactive terminal or use the --file flag")

		_, err = terminalReader{}.ReadConfirmation("p", "YES")
		assert.EqualError(t, err, ErrStdinIsNotTerminal.Error())
	})

	t.Run("ShouldConfirmFake", func(t *testing.T) {
		confirmed, err := fake.ReadConfirmation("p", "YES")
		assert.NoError(t, err)
		assert.True(t, confirmed)
	})
}

func TestUsersPromptPassword(t *testing.T) {
	testCases := []struct {
		Name      string
		Passwords []string
		Err       error
		Expected  string
		Error     string
		Prompts   []string
	}{
		{
			Name:      "ShouldSetMatchingPasswords",
			Passwords: []string{"secret", "secret"},
			Expected:  "secret",
			Prompts:   []string{"Enter password: ", "Confirm password: "},
		},
		{
			Name:      "ShouldErrorOnMismatch",
			Passwords: []string{"secret", "other"},
			Error:     "passwords do not match",
		},
		{
			Name:  "ShouldErrorOnReadError",
			Err:   errors.New("failed to read the input from the terminal: boom"),
			Error: "failed to read the input from the terminal: boom",
		},
		{
			Name:      "ShouldErrorOnConfirmReadError",
			Passwords: []string{"secret"},
			Err:       errors.New("confirm boom"),
			Error:     "confirm boom",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx := NewCmdCtx()
			reader := &fakeTerminalReader{passwords: tc.Passwords, err: tc.Err}
			ctx.termReader = reader

			user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

			err := ctx.usersPromptPassword(user, authentication.AttributePassword, "password")

			if tc.Error != "" {
				assert.EqualError(t, err, tc.Error)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.Expected, user.Password)
			assert.Equal(t, tc.Prompts, reader.prompts)
			assert.Equal(t, []string{"file", "file"}, reader.flags)
		})
	}

	t.Run("ShouldNameFileFlagWhenNotTerminal", func(t *testing.T) {
		ctx := NewCmdCtx()

		user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

		err := ctx.usersPromptPassword(user, authentication.AttributePassword, "password")
		assert.EqualError(t, err, "you must either use an interactive terminal or use the --file flag")
	})
}

func TestUsersAddPromptAttribute(t *testing.T) {
	t.Run("ShouldPromptGroups", func(t *testing.T) {
		user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

		var out bytes.Buffer

		err := testPromptAttribute(strings.NewReader("admins, dev\n"), &out, user, authentication.AttributeGroups, authentication.UserManagementAttributeMetadata{Type: authentication.Groups})
		require.NoError(t, err)
		assert.Equal(t, []string{"admins", "dev"}, user.Groups)
	})

	testCases := []struct {
		Name   string
		Input  string
		Meta   authentication.UserManagementAttributeMetadata
		Attr   string
		Expect map[string]any
		Err    string
	}{
		{
			Name:   "ShouldPromptCheckboxTrue",
			Input:  "yes\n",
			Attr:   "extra.test_flag",
			Meta:   authentication.UserManagementAttributeMetadata{Type: authentication.Checkbox},
			Expect: map[string]any{"test_flag": true},
		},
		{
			Name:   "ShouldPromptCheckboxFalse",
			Input:  "no\n",
			Attr:   "extra.test_flag",
			Meta:   authentication.UserManagementAttributeMetadata{Type: authentication.Checkbox},
			Expect: map[string]any{"test_flag": false},
		},
		{
			Name:   "ShouldNotSetCheckboxWhenAnswerEmpty",
			Input:  "\n",
			Attr:   "extra.test_flag",
			Meta:   authentication.UserManagementAttributeMetadata{Type: authentication.Checkbox},
			Expect: nil,
		},
		{
			Name:   "ShouldNotSetCheckboxWhenAnswerBlank",
			Input:  "   \n",
			Attr:   "extra.test_flag",
			Meta:   authentication.UserManagementAttributeMetadata{Type: authentication.Checkbox},
			Expect: nil,
		},
		{
			Name:  "ShouldErrorOnInvalidCheckbox",
			Input: "maybe\n",
			Attr:  "extra.test_flag",
			Meta:  authentication.UserManagementAttributeMetadata{Type: authentication.Checkbox},
			Err:   "invalid value for attribute 'extra.test_flag': invalid boolean value: maybe",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

			var out bytes.Buffer

			err := testPromptAttribute(strings.NewReader(tc.Input), &out, user, tc.Attr, tc.Meta)

			if tc.Err != "" {
				assert.EqualError(t, err, tc.Err)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.Expect, user.Extra)
		})
	}

	t.Run("ShouldPromptNumber", func(t *testing.T) {
		user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

		var out bytes.Buffer

		err := testPromptAttribute(strings.NewReader("42\n"), &out, user, "extra.employee_number", authentication.UserManagementAttributeMetadata{Type: authentication.Number})
		require.NoError(t, err)
		assert.Equal(t, int64(42), user.Extra["employee_number"])
	})

	t.Run("ShouldErrorOnInvalidNumber", func(t *testing.T) {
		user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

		var out bytes.Buffer

		err := testPromptAttribute(strings.NewReader("not-a-number\n"), &out, user, "extra.employee_number", authentication.UserManagementAttributeMetadata{Type: authentication.Number})
		require.Error(t, err)
	})

	t.Run("ShouldPromptMultiValuedText", func(t *testing.T) {
		user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

		var out bytes.Buffer

		err := testPromptAttribute(strings.NewReader("a, b\n"), &out, user, "extra.tags", authentication.UserManagementAttributeMetadata{Type: authentication.Text, Multiple: true})
		require.NoError(t, err)
		assert.Equal(t, []string{"a", "b"}, user.Extra["tags"])
	})

	t.Run("ShouldErrorWhenScannerHasNoInput", func(t *testing.T) {
		user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

		var out bytes.Buffer

		err := testPromptAttribute(strings.NewReader(""), &out, user, authentication.AttributeDisplayName, authentication.UserManagementAttributeMetadata{Type: authentication.Text})
		assert.EqualError(t, err, "error reading display name: unexpected EOF")
		assert.Equal(t, "", user.DisplayName)
	})
}

func TestSplitTrimmedCSV(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected []string
	}{
		{name: "ShouldSplitAndTrim", have: "a, b ,c", expected: []string{"a", "b", "c"}},
		{name: "ShouldDropEmptyEntries", have: "a,,b,", expected: []string{"a", "b"}},
		{name: "ShouldReturnEmptySliceForEmptyString", have: "", expected: []string{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, splitTrimmedCSV(tc.have))
		})
	}
}

func TestUsersSetField(t *testing.T) {
	testCases := []struct {
		name    string
		attr    string
		value   string
		verify  func(t *testing.T, user *authentication.UserDetailsExtended)
		wantErr string
	}{
		{name: "ShouldSetUsername", attr: authentication.AttributeUsername, value: "john", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "john", u.Username)
		}},
		{name: "ShouldSetPassword", attr: authentication.AttributePassword, value: "secret", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "secret", u.Password)
		}},
		{name: "ShouldSetDisplayName", attr: authentication.AttributeDisplayName, value: "John Doe", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "John Doe", u.DisplayName)
		}},
		{name: "ShouldSetMailAsSingleEmail", attr: authentication.AttributeMail, value: "john@example.com", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, []string{"john@example.com"}, u.Emails)
		}},
		{name: "ShouldSetGivenName", attr: authentication.AttributeGivenName, value: "John", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "John", u.GivenName)
		}},
		{name: "ShouldSetFamilyName", attr: authentication.AttributeFamilyName, value: "Doe", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "Doe", u.FamilyName)
		}},
		{name: "ShouldSetMiddleName", attr: authentication.AttributeMiddleName, value: "Q", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "Q", u.MiddleName)
		}},
		{name: "ShouldSetCommonName", attr: authentication.AttributeCommonName, value: "JD", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "JD", u.CommonName)
		}},
		{name: "ShouldSetNickname", attr: authentication.AttributeNickname, value: "Johnny", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "Johnny", u.Nickname)
		}},
		{name: "ShouldSetGender", attr: authentication.AttributeGender, value: "male", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "male", u.Gender)
		}},
		{name: "ShouldSetBirthdate", attr: authentication.AttributeBirthdate, value: "2000-01-01", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "2000-01-01", u.Birthdate)
		}},
		{name: "ShouldSetZoneInfo", attr: authentication.AttributeZoneInfo, value: "America/New_York", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "America/New_York", u.ZoneInfo)
		}},
		{name: "ShouldSetPhoneNumber", attr: authentication.AttributePhoneNumber, value: "+15555550100", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "+15555550100", u.PhoneNumber)
		}},
		{name: "ShouldSetPhoneExtension", attr: authentication.AttributePhoneExtension, value: "123", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "123", u.PhoneExtension)
		}},
		{name: "ShouldSetProfileURL", attr: authentication.AttributeProfile, value: "https://example.com/john", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Profile)
			assert.Equal(t, "https://example.com/john", u.Profile.String())
		}},
		{name: "ShouldSetPictureURL", attr: authentication.AttributePicture, value: "https://example.com/john.png", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Picture)
			assert.Equal(t, "https://example.com/john.png", u.Picture.String())
		}},
		{name: "ShouldSetWebsiteURL", attr: authentication.AttributeWebsite, value: "https://example.com", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Website)
			assert.Equal(t, "https://example.com", u.Website.String())
		}},
		{name: "ShouldSetLocale", attr: authentication.AttributeLocale, value: "en-US", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Locale)
			assert.Equal(t, "en-US", u.Locale.String())
		}},
		{name: "ShouldSetStreetAddress", attr: authentication.AttributeAddressStreetAddress, value: "1 Main St", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Address)
			assert.Equal(t, "1 Main St", u.Address.StreetAddress)
		}},
		{name: "ShouldSetLocality", attr: authentication.AttributeAddressLocality, value: "Anytown", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Address)
			assert.Equal(t, "Anytown", u.Address.Locality)
		}},
		{name: "ShouldSetRegion", attr: authentication.AttributeAddressRegion, value: "CA", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Address)
			assert.Equal(t, "CA", u.Address.Region)
		}},
		{name: "ShouldSetPostalCode", attr: authentication.AttributeAddressPostalCode, value: "90210", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Address)
			assert.Equal(t, "90210", u.Address.PostalCode)
		}},
		{name: "ShouldSetCountry", attr: authentication.AttributeAddressCountry, value: "US", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			require.NotNil(t, u.Address)
			assert.Equal(t, "US", u.Address.Country)
		}},
		{name: "ShouldSetExtraAttribute", attr: "extra.employee_id", value: "123", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Equal(t, "123", u.Extra["employee_id"])
		}},
		{name: "ShouldErrorOnUnknownAttribute", attr: "not_a_real_attribute", value: "x", wantErr: "attribute 'not_a_real_attribute' is not supported"},
		{name: "ShouldErrorOnInvalidProfileURL", attr: authentication.AttributeProfile, value: "://bad", wantErr: "invalid URL for attribute 'profile': parse \"://bad\": missing protocol scheme"},
		{name: "ShouldErrorOnInvalidPictureURL", attr: authentication.AttributePicture, value: "://bad", wantErr: "invalid URL for attribute 'picture': parse \"://bad\": missing protocol scheme"},
		{name: "ShouldErrorOnInvalidWebsiteURL", attr: authentication.AttributeWebsite, value: "://bad", wantErr: "invalid URL for attribute 'website': parse \"://bad\": missing protocol scheme"},
		{name: "ShouldErrorOnInvalidLocale", attr: authentication.AttributeLocale, value: "not-a-locale!!", wantErr: "invalid locale for attribute 'locale': language: tag is not well-formed"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

			err := usersSetField(user, tc.attr, tc.value)

			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)

				return
			}

			require.NoError(t, err)
			tc.verify(t, user)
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
			Name:  "ShouldRevokeOAuth2State",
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
			}
		})
	}
}

func TestUsersGroupsListRunE(t *testing.T) {
	testCases := []struct {
		Name     string
		noFormat bool
		format   string
		expect   func(up *mocks.MockUserProvider)
		closeErr error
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

	t.Run("ShouldNotRequireStorage", func(t *testing.T) {
		t.Setenv(cmdFlagEnvNameConfig, "")

		dir := t.TempDir()
		database := filepath.Join(dir, "users.yml")
		config := filepath.Join(dir, "configuration.yml")

		require.NoError(t, os.WriteFile(database, testUserDatabaseContent, 0600))
		require.NoError(t, os.WriteFile(config, []byte("authentication_backend:\n  file:\n    path: '"+database+"'\n"), 0600))

		cmd := NewRootCmd()
		stdout := &bytes.Buffer{}
		cmd.SetOut(stdout)
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs([]string{"users", "groups", "list", "--config", config, "--format", "json"})

		require.NoError(t, cmd.Execute())
		assert.JSONEq(t, `["admins","dev"]`, stdout.String())
	})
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
			}
		})
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

type fakeTerminalReader struct {
	passwords      []string
	err            error
	prompts        []string
	flags          []string
	confirmed      bool
	confirmPrompts []string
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

func (f *fakeTerminalReader) ReadConfirmation(prompt, _ string) (bool, error) {
	f.confirmPrompts = append(f.confirmPrompts, prompt)

	return f.confirmed, f.err
}

func testPromptAttribute(in io.Reader, out io.Writer, user *authentication.UserDetailsExtended, attr string, meta authentication.UserManagementAttributeMetadata) error {
	return NewCmdCtx().usersAddPromptAttribute(bufio.NewScanner(in), out, user, attr, meta)
}
