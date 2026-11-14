// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestShouldRaiseErrorWithUndefinedJWTSecretKey(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultConfig()
	config.IdentityValidation.ResetPassword.JWTSecret = ""

	ValidateConfiguration(&config, validator)
	require.Len(t, validator.Errors(), 1)
	require.Len(t, validator.Warnings(), 2)

	assert.EqualError(t, validator.Errors()[0], "identity_validation: reset_password: option 'jwt_secret' is required when the reset password functionality isn't disabled")
	assert.EqualError(t, validator.Warnings()[0], "access_control: no rules have been specified so the 'default_policy' of 'two_factor' is going to be applied to all requests")
}

func TestShouldErrorOnInvalidAlgorithms(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultConfig()
	config.IdentityValidation.ResetPassword.JWTAlgorithm = "RS256"

	ValidateConfiguration(&config, validator)
	require.Len(t, validator.Errors(), 1)
	require.Len(t, validator.Warnings(), 2)

	assert.EqualError(t, validator.Errors()[0], "identity_validation: reset_password: option 'jwt_algorithm' must be one of 'HS256', 'HS384', or 'HS512' but it's configured as 'RS256'")
	assert.EqualError(t, validator.Warnings()[0], "access_control: no rules have been specified so the 'default_policy' of 'two_factor' is going to be applied to all requests")
}

func TestValidateIdentityValidationElevatedSessionCharacters(t *testing.T) {
	const warning = "access_control: no rules have been specified so the 'default_policy' of 'two_factor' is going to be applied to all requests"

	testCases := []struct {
		Name       string
		characters int
		err        string
	}{
		{Name: "ShouldErrorOnZero", characters: 0, err: "identity_validation: elevated_session: option 'characters' must be between 6 and 12 but it's configured as 0"},
		{Name: "ShouldErrorOnNegative", characters: -1, err: "identity_validation: elevated_session: option 'characters' must be between 6 and 12 but it's configured as -1"},
		{Name: "ShouldErrorOnFive", characters: 5, err: "identity_validation: elevated_session: option 'characters' must be between 6 and 12 but it's configured as 5"},
		{Name: "ShouldAcceptSix", characters: 6},
		{Name: "ShouldAcceptEight", characters: 8},
		{Name: "ShouldAcceptTwelve", characters: 12},
		{Name: "ShouldErrorOnThirteen", characters: 13, err: "identity_validation: elevated_session: option 'characters' must be between 6 and 12 but it's configured as 13"},
		{Name: "ShouldErrorOnForty", characters: 40, err: "identity_validation: elevated_session: option 'characters' must be between 6 and 12 but it's configured as 40"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := newDefaultConfig()
			config.IdentityValidation.ElevatedSession.Characters = tc.characters

			ValidateConfiguration(&config, validator)

			if tc.err == "" {
				assert.Len(t, validator.Errors(), 0)
			} else {
				require.Len(t, validator.Errors(), 1)
				assert.EqualError(t, validator.Errors()[0], tc.err)
			}

			require.Len(t, validator.Warnings(), 2)
			assert.EqualError(t, validator.Warnings()[0], warning)
		})
	}
}

func TestValidateIdentityValidation(t *testing.T) {
	testCases := []struct {
		Name           string
		Disable        bool
		Administration schema.Administration
		JWTSecret      string
		Expected       []string
	}{
		{
			Name:     "ShouldRequireResetSecretWhenResetEnabled",
			Expected: []string{"identity_validation: reset_password: option 'jwt_secret' is required when the reset password functionality isn't disabled"},
		},
		{
			Name:           "ShouldRequireResetSecretWhenResetDisabledWithUserManagement",
			Disable:        true,
			Administration: schema.Administration{Enabled: true, EnableUserManagement: true},
			Expected:       []string{"identity_validation: reset_password: option 'jwt_secret' is required when user management is enabled even if the reset password functionality is disabled: administrators send password reset links to users which are signed with it"},
		},
		{
			Name:           "ShouldRequireResetSecretWhenResetEnabledWithUserManagement",
			Administration: schema.Administration{Enabled: true, EnableUserManagement: true},
			Expected:       []string{"identity_validation: reset_password: option 'jwt_secret' is required when the reset password functionality isn't disabled"},
		},
		{
			Name:           "ShouldAcceptResetSecretWhenResetDisabledWithUserManagement",
			Disable:        true,
			Administration: schema.Administration{Enabled: true, EnableUserManagement: true},
			JWTSecret:      testJWTSecret,
		},
		{
			Name:    "ShouldNotRequireResetSecretWhenResetDisabledWithoutUserManagement",
			Disable: true,
		},
		{
			Name:           "ShouldNotRequireResetSecretWhenAdministrationEnabledWithoutUserManagement",
			Disable:        true,
			Administration: schema.Administration{Enabled: true},
		},
		{
			Name:           "ShouldNotRequireResetSecretWhenUserManagementEnabledWithoutAdministration",
			Disable:        true,
			Administration: schema.Administration{EnableUserManagement: true},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := &schema.Configuration{
				AuthenticationBackend: schema.AuthenticationBackend{
					PasswordReset: schema.AuthenticationBackendPasswordReset{Disable: tc.Disable},
				},
				Administration: tc.Administration,
				IdentityValidation: schema.IdentityValidation{
					ResetPassword:   schema.IdentityValidationResetPassword{JWTSecret: tc.JWTSecret},
					ElevatedSession: schema.IdentityValidationElevatedSession{Characters: 8},
				},
			}

			ValidateIdentityValidation(config, validator)

			actual := make([]string, 0, len(validator.Errors()))

			for _, err := range validator.Errors() {
				actual = append(actual, err.Error())
			}

			assert.ElementsMatch(t, tc.Expected, actual)
			assert.Len(t, validator.Warnings(), 0)
		})
	}
}

func TestShouldWarnOnDisableRemoteIPCheck(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultConfig()
	config.IdentityValidation.ElevatedSession.DisableRemoteIPCheck = true

	ValidateConfiguration(&config, validator)
	require.Len(t, validator.Errors(), 0)
	require.Len(t, validator.Warnings(), 3)

	assert.EqualError(t, validator.Warnings()[0], "identity_validation: elevated_session: option 'experimental_insecure_disable_remote_ip_check' is enabled: this option is experimental, insecure, not recommended, and may be removed at any time")
	assert.EqualError(t, validator.Warnings()[1], "access_control: no rules have been specified so the 'default_policy' of 'two_factor' is going to be applied to all requests")
	assert.Contains(t, validator.Warnings()[2].Error(), "mobile_credential: app registration is unavailable")
}
