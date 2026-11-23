// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/storage"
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
	t.Run("ShouldErrorWhenNoBackendConfigured", func(t *testing.T) {
		ctx := NewCmdCtx()

		err := ctx.LoadProvidersUserBackendRunE(nil, nil)
		require.EqualError(t, err, "user management requires a configured authentication backend (file or ldap)")
	})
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
	ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
	defer ctrl.Finish()

	userProvider.EXPECT().GetSupportedAttributes().Return(newTestSupportedAttributes())
	userProvider.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername, authentication.AttributePassword})

	cmd, stdout, _ := newTestCmd(t)

	err := ctx.UsersSchemaPrintRunE()(cmd, nil)
	require.NoError(t, err)

	out := stdout.String()
	assert.Contains(t, out, "Attribute")
	assert.Contains(t, out, "Label")
	assert.Contains(t, out, "Type")
	assert.Contains(t, out, "Required")
	assert.Contains(t, out, "Multi-Valued")
	assert.Contains(t, out, authentication.AttributeUsername)
	assert.Contains(t, out, "extra.employee_id")

	// Required attributes should be listed before non-required ones.
	assert.Less(t, strings.Index(out, authentication.AttributeUsername), strings.Index(out, authentication.AttributeMail))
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
				cmd.Flags().StringP(cmdFlagNameFormat, "f", cmdFlagValueFormatTable, "")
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
				cmd.Flags().StringP(cmdFlagNameFormat, "f", cmdFlagValueFormatTable, "")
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
				up.EXPECT().ValidateUserData(gomock.Any()).Return(errors.New("invalid")).After(first)

				return first
			},
			err: "validation failed for user '': invalid",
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
				storageProvider.EXPECT().Close().Return(nil)

				cmd, _, _ := newTestCmd(t)

				if tc.flags != nil {
					tc.flags(cmd)
				}

				assert.EqualError(t, tc.runE(ctx)(cmd, []string{"john"}), tc.err)
			})

			t.Run("ShouldReturnSchemaError", func(t *testing.T) {
				ctx, ctrl, _, storageProvider := newTestUsersCmdCtx(t)
				defer ctrl.Finish()

				storageProvider.EXPECT().SchemaVersion(gomock.Any()).Return(0, nil)
				storageProvider.EXPECT().SchemaLatestVersion().Return(1, nil)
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
	t.Run("ShouldReturnUserWithDefaultFields", func(t *testing.T) {
		ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		user := &authentication.UserDetailsExtended{
			UserDetails: &authentication.UserDetails{Username: "john", DisplayName: "John Doe", Emails: []string{"john@example.com"}},
			Password:    "secret",
		}

		userProvider.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername, authentication.AttributePassword, authentication.AttributeDisplayName})
		userProvider.EXPECT().GetUser("john").Return(user, nil)
		expectCheckSchemaSuccess(storageProvider)
		storageProvider.EXPECT().Close().Return(nil)

		cmd, stdout, _ := newTestCmd(t)
		cmd.Flags().StringP(cmdFlagNameFormat, "f", cmdFlagValueFormatTable, "")
		cmd.Flags().StringSlice(cmdFlagNameFields, nil, "")

		err := ctx.UsersGetRunE()(cmd, []string{"john"})
		require.NoError(t, err)

		out := stdout.String()
		assert.Contains(t, out, "john")
		assert.Contains(t, out, "John Doe")
		assert.NotContains(t, out, "secret")
	})

	t.Run("ShouldRejectUnsupportedField", func(t *testing.T) {
		ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		userProvider.EXPECT().GetSupportedAttributes().Return(newTestSupportedAttributes())
		expectCheckSchemaSuccess(storageProvider)
		storageProvider.EXPECT().Close().Return(nil)

		cmd, _, _ := newTestCmd(t)
		cmd.Flags().StringP(cmdFlagNameFormat, "f", cmdFlagValueFormatTable, "")
		cmd.Flags().StringSlice(cmdFlagNameFields, nil, "")
		require.NoError(t, cmd.Flags().Set(cmdFlagNameFields, "not_a_real_field"))

		err := ctx.UsersGetRunE()(cmd, []string{"john"})
		require.EqualError(t, err, "field 'not_a_real_field' is not supported by the configured authentication backend")
	})

	t.Run("ShouldRejectJSONFormatWithFields", func(t *testing.T) {
		ctx, ctrl, _, storageProvider := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		expectCheckSchemaSuccess(storageProvider)
		storageProvider.EXPECT().Close().Return(nil)

		cmd, _, _ := newTestCmd(t)
		cmd.Flags().StringP(cmdFlagNameFormat, "f", cmdFlagValueFormatTable, "")
		cmd.Flags().StringSlice(cmdFlagNameFields, nil, "")
		require.NoError(t, cmd.Flags().Set(cmdFlagNameFormat, cmdFlagValueFormatJSON))
		require.NoError(t, cmd.Flags().Set(cmdFlagNameFields, authentication.AttributeUsername))

		err := ctx.UsersGetRunE()(cmd, []string{"john"})
		require.EqualError(t, err, "flag '--fields' cannot be used with '--format json'")
	})

	t.Run("ShouldWrapProviderError", func(t *testing.T) {
		ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		userProvider.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
		userProvider.EXPECT().GetUser("ghost").Return(nil, errors.New("not found"))
		expectCheckSchemaSuccess(storageProvider)
		storageProvider.EXPECT().Close().Return(nil)

		cmd, _, _ := newTestCmd(t)
		cmd.Flags().StringP(cmdFlagNameFormat, "f", cmdFlagValueFormatTable, "")
		cmd.Flags().StringSlice(cmdFlagNameFields, nil, "")

		err := ctx.UsersGetRunE()(cmd, []string{"ghost"})
		require.EqualError(t, err, "error occurred retrieving user 'ghost': not found")
	})

	t.Run("ShouldPanicWhenStorageCloseFails", func(t *testing.T) {
		ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		userProvider.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
		userProvider.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
		expectCheckSchemaSuccess(storageProvider)
		storageProvider.EXPECT().Close().Return(errors.New("close failed"))

		cmd, _, _ := newTestCmd(t)
		cmd.Flags().StringP(cmdFlagNameFormat, "f", cmdFlagValueFormatTable, "")
		cmd.Flags().StringSlice(cmdFlagNameFields, nil, "")

		assert.Panics(t, func() {
			_ = ctx.UsersGetRunE()(cmd, []string{"john"})
		})
	})
}

func TestUsersListRunE(t *testing.T) {
	t.Run("ShouldListUsersWithDefaultFields", func(t *testing.T) {
		ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		users := []authentication.UserDetailsExtended{
			{UserDetails: &authentication.UserDetails{Username: "john", DisplayName: "John Doe"}, Password: "secret"},
			{UserDetails: &authentication.UserDetails{Username: "harry", DisplayName: "Harry Potter"}, Password: "secret"},
		}

		userProvider.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername, authentication.AttributePassword, authentication.AttributeDisplayName})
		userProvider.EXPECT().ListUsers().Return(users, nil)
		expectCheckSchemaSuccess(storageProvider)
		storageProvider.EXPECT().Close().Return(nil)

		cmd, stdout, _ := newTestCmd(t)
		cmd.Flags().StringP(cmdFlagNameFormat, "f", cmdFlagValueFormatTable, "")
		cmd.Flags().StringSlice(cmdFlagNameFields, nil, "")

		err := ctx.UsersListRunE()(cmd, nil)
		require.NoError(t, err)

		out := stdout.String()
		assert.Contains(t, out, "john")
		assert.Contains(t, out, "harry")
		assert.NotContains(t, out, "secret")
	})

	t.Run("ShouldWrapProviderError", func(t *testing.T) {
		ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		userProvider.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
		userProvider.EXPECT().ListUsers().Return(nil, errors.New("boom"))
		expectCheckSchemaSuccess(storageProvider)
		storageProvider.EXPECT().Close().Return(nil)

		cmd, _, _ := newTestCmd(t)
		cmd.Flags().StringP(cmdFlagNameFormat, "f", cmdFlagValueFormatTable, "")
		cmd.Flags().StringSlice(cmdFlagNameFields, nil, "")

		err := ctx.UsersListRunE()(cmd, nil)
		require.EqualError(t, err, "error occurred retrieving user list: boom")
	})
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
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, attributeFieldLabel(tc.field))
		})
	}
}

func TestUsersAddRunEFromJSON(t *testing.T) {
	t.Run("ShouldCreateUserFromJSONStdin", func(t *testing.T) {
		ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		payload, err := marshalTestUser(authentication.UserDetailsExtended{
			UserDetails: &authentication.UserDetails{Username: "john", DisplayName: "John Doe", Emails: []string{"john@example.com"}},
			Password:    "apple123",
		})
		require.NoError(t, err)

		userProvider.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
		userProvider.EXPECT().AddUser(gomock.Any()).Return(nil)
		storageProvider.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, errors.New("not found"))
		storageProvider.EXPECT().CreateNewUserMetadata(gomock.Any(), "john").Return(nil)
		expectCheckSchemaSuccess(storageProvider)
		storageProvider.EXPECT().Close().Return(nil)

		cmd, stdout, _ := newTestCmd(t)
		cmd.SetIn(strings.NewReader(payload))
		cmd.Flags().StringP(cmdFlagNameFile, "f", "", "")
		require.NoError(t, cmd.Flags().Set(cmdFlagNameFile, "-"))

		err = ctx.UsersAddRunE()(cmd, nil)
		require.NoError(t, err)
		assert.Contains(t, stdout.String(), "Successfully created user 'john'.")
	})

	t.Run("ShouldSkipMetadataCreationWhenAlreadyExists", func(t *testing.T) {
		ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		payload, err := marshalTestUser(authentication.UserDetailsExtended{
			UserDetails: &authentication.UserDetails{Username: "john"},
			Password:    "apple123",
		})
		require.NoError(t, err)

		userProvider.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
		userProvider.EXPECT().AddUser(gomock.Any()).Return(nil)
		storageProvider.EXPECT().LoadUserMetadataByUsername(gomock.Any(), "john").Return(model.UserInfo{}, nil)
		expectCheckSchemaSuccess(storageProvider)
		storageProvider.EXPECT().Close().Return(nil)

		cmd, _, _ := newTestCmd(t)
		cmd.SetIn(strings.NewReader(payload))
		cmd.Flags().StringP(cmdFlagNameFile, "f", "", "")
		require.NoError(t, cmd.Flags().Set(cmdFlagNameFile, "-"))

		err = ctx.UsersAddRunE()(cmd, nil)
		require.NoError(t, err)
	})

	t.Run("ShouldErrorOnMalformedJSON", func(t *testing.T) {
		ctx, ctrl, _, storageProvider := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		expectCheckSchemaSuccess(storageProvider)
		storageProvider.EXPECT().Close().Return(nil)

		cmd, _, _ := newTestCmd(t)
		cmd.SetIn(strings.NewReader("{not-json"))
		cmd.Flags().StringP(cmdFlagNameFile, "f", "", "")
		require.NoError(t, cmd.Flags().Set(cmdFlagNameFile, "-"))

		err := ctx.UsersAddRunE()(cmd, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error parsing user JSON")
	})

	t.Run("ShouldErrorOnMissingFile", func(t *testing.T) {
		ctx, ctrl, _, storageProvider := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		expectCheckSchemaSuccess(storageProvider)
		storageProvider.EXPECT().Close().Return(nil)

		cmd, _, _ := newTestCmd(t)
		cmd.Flags().StringP(cmdFlagNameFile, "f", "", "")
		require.NoError(t, cmd.Flags().Set(cmdFlagNameFile, "/does/not/exist.json"))

		err := ctx.UsersAddRunE()(cmd, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error reading file")
	})

	t.Run("ShouldTranslateValidationErrors", func(t *testing.T) {
		testCases := []struct {
			name     string
			returned error
			expected string
		}{
			{name: "ShouldRequireUsername", returned: authentication.ErrUsernameIsRequired, expected: "username is required"},
			{name: "ShouldWrapOtherErrors", returned: errors.New("something else"), expected: "validation failed for user 'john': something else"},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
				defer ctrl.Finish()

				payload, err := marshalTestUser(authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}, Password: "apple123"})
				require.NoError(t, err)

				userProvider.EXPECT().ValidateUserData(gomock.Any()).Return(tc.returned)
				expectCheckSchemaSuccess(storageProvider)
				storageProvider.EXPECT().Close().Return(nil)

				cmd, _, _ := newTestCmd(t)
				cmd.SetIn(strings.NewReader(payload))
				cmd.Flags().StringP(cmdFlagNameFile, "f", "", "")
				require.NoError(t, cmd.Flags().Set(cmdFlagNameFile, "-"))

				err = ctx.UsersAddRunE()(cmd, nil)
				require.EqualError(t, err, tc.expected)
			})
		}
	})

	t.Run("ShouldRejectPasswordViolatingPolicy", func(t *testing.T) {
		ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		ctx.config.PasswordPolicy.Standard.Enabled = true
		ctx.config.PasswordPolicy.Standard.MinLength = 20

		payload, err := marshalTestUser(authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}, Password: "short"})
		require.NoError(t, err)

		userProvider.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
		expectCheckSchemaSuccess(storageProvider)
		storageProvider.EXPECT().Close().Return(nil)

		cmd, _, _ := newTestCmd(t)
		cmd.SetIn(strings.NewReader(payload))
		cmd.Flags().StringP(cmdFlagNameFile, "f", "", "")
		require.NoError(t, cmd.Flags().Set(cmdFlagNameFile, "-"))

		err = ctx.UsersAddRunE()(cmd, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "password does not meet policy requirements")
	})

	t.Run("ShouldWrapAddUserError", func(t *testing.T) {
		ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		payload, err := marshalTestUser(authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}, Password: "apple123"})
		require.NoError(t, err)

		userProvider.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
		userProvider.EXPECT().AddUser(gomock.Any()).Return(errors.New("backend unavailable"))
		expectCheckSchemaSuccess(storageProvider)
		storageProvider.EXPECT().Close().Return(nil)

		cmd, _, _ := newTestCmd(t)
		cmd.SetIn(strings.NewReader(payload))
		cmd.Flags().StringP(cmdFlagNameFile, "f", "", "")
		require.NoError(t, cmd.Flags().Set(cmdFlagNameFile, "-"))

		err = ctx.UsersAddRunE()(cmd, nil)
		require.EqualError(t, err, "error occurred creating user 'john': backend unavailable")
	})

	t.Run("ShouldRejectInvalidNames", func(t *testing.T) {
		testCases := []struct {
			Name     string
			User     authentication.UserDetailsExtended
			Expected string
		}{
			{
				Name:     "ShouldRejectInvalidUsername",
				User:     authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john doe"}, Password: "apple123"},
				Expected: "username 'john doe' is invalid: The username must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, or a valid email address.",
			},
			{
				Name:     "ShouldRejectInvalidGroup",
				User:     authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john", Groups: []string{"dev", " admins"}}, Password: "apple123"},
				Expected: "group name ' admins' is invalid: The group name must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters.",
			},
		}

		for _, tc := range testCases {
			t.Run(tc.Name, func(t *testing.T) {
				ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
				defer ctrl.Finish()

				payload, err := marshalTestUser(tc.User)
				require.NoError(t, err)

				userProvider.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				expectCheckSchemaSuccess(storageProvider)
				storageProvider.EXPECT().Close().Return(nil)

				cmd, _, _ := newTestCmd(t)
				cmd.SetIn(strings.NewReader(payload))
				cmd.Flags().StringP(cmdFlagNameFile, "f", "", "")
				require.NoError(t, cmd.Flags().Set(cmdFlagNameFile, "-"))

				err = ctx.UsersAddRunE()(cmd, nil)
				require.EqualError(t, err, tc.Expected)
			})
		}
	})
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

// TestUsersAddInteractive covers usersAddInteractive's required-attribute loop and its early return when the
// backend has no optional attributes. usersAddPromptAttribute opens a new bufio.Scanner over cmd.InOrStdin() for
// every prompt, so a test reader that yields more than one line per Read (e.g. strings.Reader) only behaves
// predictably across a single prompt: piping multi-line input into the interactive flow isn't a supported usage
// (`users add --file -` is the supported non-interactive path), so multi-prompt sequencing isn't covered here -
// per-prompt value parsing is already covered exhaustively by TestUsersAddPromptAttribute.
func TestUsersAddInteractive(t *testing.T) {
	ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
	defer ctrl.Finish()

	userProvider.EXPECT().GetRequiredAttributes().Return([]string{authentication.AttributeUsername})
	userProvider.EXPECT().GetSupportedAttributes().Return(map[string]authentication.UserManagementAttributeMetadata{
		authentication.AttributeUsername: {Type: authentication.Text},
	})

	cmd, _, _ := newTestCmd(t)
	cmd.SetIn(strings.NewReader("john\n"))

	user, err := ctx.usersAddInteractive(cmd)
	require.NoError(t, err)
	assert.Equal(t, "john", user.GetUsername())
}

func TestUsersAddPromptAttribute(t *testing.T) {
	t.Run("ShouldPromptGroups", func(t *testing.T) {
		user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

		var out bytes.Buffer

		err := usersAddPromptAttribute(strings.NewReader("admins, dev\n"), &out, user, authentication.AttributeGroups, authentication.UserManagementAttributeMetadata{Type: authentication.Groups})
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

			err := usersAddPromptAttribute(strings.NewReader(tc.Input), &out, user, tc.Attr, tc.Meta)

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

		err := usersAddPromptAttribute(strings.NewReader("42\n"), &out, user, "extra.employee_number", authentication.UserManagementAttributeMetadata{Type: authentication.Number})
		require.NoError(t, err)
		assert.Equal(t, int64(42), user.Extra["employee_number"])
	})

	t.Run("ShouldErrorOnInvalidNumber", func(t *testing.T) {
		user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

		var out bytes.Buffer

		err := usersAddPromptAttribute(strings.NewReader("not-a-number\n"), &out, user, "extra.employee_number", authentication.UserManagementAttributeMetadata{Type: authentication.Number})
		require.Error(t, err)
	})

	t.Run("ShouldPromptMultiValuedText", func(t *testing.T) {
		user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

		var out bytes.Buffer

		err := usersAddPromptAttribute(strings.NewReader("a, b\n"), &out, user, "extra.tags", authentication.UserManagementAttributeMetadata{Type: authentication.Text, Multiple: true})
		require.NoError(t, err)
		assert.Equal(t, []string{"a", "b"}, user.Extra["tags"])
	})

	t.Run("ShouldNoOpWhenScannerHasNoInput", func(t *testing.T) {
		user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

		var out bytes.Buffer

		err := usersAddPromptAttribute(strings.NewReader(""), &out, user, authentication.AttributeDisplayName, authentication.UserManagementAttributeMetadata{Type: authentication.Text})
		require.NoError(t, err)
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
		{name: "ShouldIgnoreUnknownAttribute", attr: "not_a_real_attribute", value: "x", verify: func(t *testing.T, u *authentication.UserDetailsExtended) {
			assert.Empty(t, u.Extra)
		}},
		{name: "ShouldErrorOnInvalidProfileURL", attr: authentication.AttributeProfile, value: "://bad", wantErr: "invalid URL for attribute 'profile'"},
		{name: "ShouldErrorOnInvalidPictureURL", attr: authentication.AttributePicture, value: "://bad", wantErr: "invalid URL for attribute 'picture'"},
		{name: "ShouldErrorOnInvalidWebsiteURL", attr: authentication.AttributeWebsite, value: "://bad", wantErr: "invalid URL for attribute 'website'"},
		{name: "ShouldErrorOnInvalidLocale", attr: authentication.AttributeLocale, value: "not-a-locale!!", wantErr: "invalid locale for attribute 'locale'"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

			err := usersSetField(user, tc.attr, tc.value)

			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)

				return
			}

			require.NoError(t, err)
			tc.verify(t, user)
		})
	}
}

func TestUsersSetFieldMultiple(t *testing.T) {
	t.Run("ShouldSetGroups", func(t *testing.T) {
		user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}
		require.NoError(t, usersSetFieldMultiple(user, authentication.AttributeGroups, []string{"admins", "dev"}))
		assert.Equal(t, []string{"admins", "dev"}, user.Groups)
	})

	t.Run("ShouldSetEmails", func(t *testing.T) {
		user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}
		require.NoError(t, usersSetFieldMultiple(user, authentication.AttributeMail, []string{"a@example.com", "b@example.com"}))
		assert.Equal(t, []string{"a@example.com", "b@example.com"}, user.Emails)
	})

	t.Run("ShouldSetExtraMultiValue", func(t *testing.T) {
		user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}
		require.NoError(t, usersSetFieldMultiple(user, "extra.tags", []string{"a", "b"}))
		assert.Equal(t, []string{"a", "b"}, user.Extra["tags"])
	})

	t.Run("ShouldIgnoreUnknownAttribute", func(t *testing.T) {
		user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}
		require.NoError(t, usersSetFieldMultiple(user, "not_a_real_attribute", []string{"a"}))
		assert.Empty(t, user.Extra)
	})
}

func TestUsersSetFieldBool(t *testing.T) {
	user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}
	require.NoError(t, usersSetFieldBool(user, "extra.test_flag", true))
	assert.Equal(t, true, user.Extra["test_flag"])

	user = &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}
	require.NoError(t, usersSetFieldBool(user, "not_a_real_attribute", true))
	assert.Empty(t, user.Extra)
}

func TestUsersSetFieldNumber(t *testing.T) {
	user := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}
	require.NoError(t, usersSetFieldNumber(user, "extra.employee_number", 42))
	assert.Equal(t, int64(42), user.Extra["employee_number"])

	user = &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}
	require.NoError(t, usersSetFieldNumber(user, "not_a_real_attribute", 42))
	assert.Empty(t, user.Extra)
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

	testCases := []struct {
		Name      string
		arg       string
		setup     func(up *mocks.MockUserProvider, sp *mocks.MockStorage)
		expectErr string
		expectOut string
		expectLog string
	}{
		{
			Name: "ShouldDeleteUserAndAllAssociatedData",
			arg:  "john",
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				up.EXPECT().DeleteUser("john").Return(nil)
				expectCleanup(sp, "john", nil)
			},
			expectOut: "Successfully deleted user 'john'.\n",
		},
		{
			Name: "ShouldUseCanonicalUsernameForCleanup",
			arg:  "JOHN",
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("JOHN").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				up.EXPECT().DeleteUser("john").Return(nil)
				expectCleanup(sp, "john", nil)
			},
			expectOut: "Successfully deleted user 'john'.\n",
		},
		{
			Name: "ShouldRevokeOAuth2State",
			arg:  "john",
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
			Name: "ShouldNotTouchStorageWhenBackendDeleteFails",
			arg:  "john",
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				up.EXPECT().DeleteUser("john").Return(errors.New("auth backend down"))
			},
			expectErr: "auth backend down",
			expectLog: "Error occurred deleting user 'john' from the authentication backend: auth backend down\n",
		},
		{
			Name: "ShouldJoinCleanupErrorsAfterSuccessfulDelete",
			arg:  "john",
			setup: func(up *mocks.MockUserProvider, sp *mocks.MockStorage) {
				up.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				up.EXPECT().DeleteUser("john").Return(nil)
				expectCleanup(sp, "john", map[string]error{"webauthn": errors.New("webauthn store down"), "oauth2": errors.New("oauth2 store down")})
			},
			expectErr: "error deleting the WebAuthn credentials: webauthn store down\nerror revoking the OAuth 2.0 sessions: oauth2 store down",
			expectLog: "Error occurred deleting data for user 'john': error deleting the WebAuthn credentials: webauthn store down\nerror revoking the OAuth 2.0 sessions: oauth2 store down\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx, ctrl, userProvider, storageProvider := newTestUsersCmdCtx(t)
			defer ctrl.Finish()

			expectCheckSchemaSuccess(storageProvider)
			storageProvider.EXPECT().Close().Return(nil)

			if tc.setup != nil {
				tc.setup(userProvider, storageProvider)
			}

			cmd, stdout, stderr := newTestCmd(t)

			err := ctx.UsersDeleteRunE()(cmd, []string{tc.arg})

			if tc.expectErr != "" {
				assert.EqualError(t, err, tc.expectErr)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.expectOut, stdout.String())
			assert.Equal(t, tc.expectLog, stderr.String())
		})
	}
}

func TestUsersGroupsListRunE(t *testing.T) {
	t.Run("ShouldRenderTable", func(t *testing.T) {
		ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		userProvider.EXPECT().ListGroups().Return([]string{"admins", "dev"}, nil)

		cmd, stdout, _ := newTestCmd(t)
		cmd.Flags().StringP(cmdFlagNameFormat, "f", cmdFlagValueFormatTable, "")

		err := ctx.UsersGroupsListRunE()(cmd, nil)
		require.NoError(t, err)
		assert.Contains(t, stdout.String(), "admins")
		assert.Contains(t, stdout.String(), "dev")
	})

	t.Run("ShouldRenderJSON", func(t *testing.T) {
		ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		userProvider.EXPECT().ListGroups().Return([]string{"admins"}, nil)

		cmd, stdout, _ := newTestCmd(t)
		cmd.Flags().StringP(cmdFlagNameFormat, "f", cmdFlagValueFormatTable, "")
		require.NoError(t, cmd.Flags().Set(cmdFlagNameFormat, cmdFlagValueFormatJSON))

		err := ctx.UsersGroupsListRunE()(cmd, nil)
		require.NoError(t, err)
		assert.JSONEq(t, `["admins"]`, stdout.String())
	})

	t.Run("ShouldWrapProviderError", func(t *testing.T) {
		ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		userProvider.EXPECT().ListGroups().Return(nil, errors.New("boom"))

		cmd, _, _ := newTestCmd(t)
		cmd.Flags().StringP(cmdFlagNameFormat, "f", cmdFlagValueFormatTable, "")

		err := ctx.UsersGroupsListRunE()(cmd, nil)
		require.EqualError(t, err, "error occurred retrieving groups: boom")
	})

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
	t.Run("ShouldCreateGroup", func(t *testing.T) {
		ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		userProvider.EXPECT().AddGroup("admins").Return(nil)

		cmd, stdout, _ := newTestCmd(t)

		err := ctx.UsersGroupsAddRunE()(cmd, []string{"admins"})
		require.NoError(t, err)
		assert.Contains(t, stdout.String(), "Successfully created group 'admins'.")
	})

	t.Run("ShouldWrapProviderError", func(t *testing.T) {
		ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		userProvider.EXPECT().AddGroup("admins").Return(errors.New("boom"))

		cmd, _, _ := newTestCmd(t)

		err := ctx.UsersGroupsAddRunE()(cmd, []string{"admins"})
		require.EqualError(t, err, "error occurred creating group 'admins': boom")
	})

	t.Run("ShouldRejectInvalidGroupName", func(t *testing.T) {
		ctx, ctrl, _, _ := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		cmd, _, _ := newTestCmd(t)

		err := ctx.UsersGroupsAddRunE()(cmd, []string{"admins "})
		require.EqualError(t, err, "group name 'admins ' is invalid: The group name must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters.")
	})
}

func TestUsersGroupsDeleteRunE(t *testing.T) {
	t.Run("ShouldDeleteGroup", func(t *testing.T) {
		ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		userProvider.EXPECT().DeleteGroup("admins").Return(nil)

		cmd, stdout, _ := newTestCmd(t)

		err := ctx.UsersGroupsDeleteRunE()(cmd, []string{"admins"})
		require.NoError(t, err)
		assert.Contains(t, stdout.String(), "Successfully deleted group 'admins'.")
	})

	t.Run("ShouldWrapProviderError", func(t *testing.T) {
		ctx, ctrl, userProvider, _ := newTestUsersCmdCtx(t)
		defer ctrl.Finish()

		userProvider.EXPECT().DeleteGroup("admins").Return(errors.New("boom"))

		cmd, _, _ := newTestCmd(t)

		err := ctx.UsersGroupsDeleteRunE()(cmd, []string{"admins"})
		require.EqualError(t, err, "error occurred deleting group 'admins': boom")
	})
}
