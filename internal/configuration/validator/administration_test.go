// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestValidateAdministration(t *testing.T) {
	testCases := []struct {
		Name     string
		have     schema.AdministrationElevatedSession
		enabled  bool
		userMgmt bool
		group    string
		expected schema.AdministrationElevatedSession
		errors   []string
		warnings []string
	}{
		{
			Name: "ShouldSetDefaultElevatedSessionLifespans",
			have: schema.AdministrationElevatedSession{Characters: 8},
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
			},
		},
		{
			Name: "ShouldNotChangeConfiguredElevatedSessionValues",
			have: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 2,
				ElevationLifespan:        time.Minute * 15,
				ReauthenticationLifespan: time.Minute * 20,
				Characters:               10,
				RequireSecondFactor:      true,
				RequireReauthentication:  schema.ElevatedSessionReauthenticationAny,
			},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 2,
				ElevationLifespan:        time.Minute * 15,
				ReauthenticationLifespan: time.Minute * 20,
				Characters:               10,
				RequireSecondFactor:      true,
				RequireReauthentication:  schema.ElevatedSessionReauthenticationAny,
			},
		},
		{
			Name: "ShouldDefaultNonPositiveCodeLifespan",
			have: schema.AdministrationElevatedSession{
				CodeLifespan:             -time.Minute,
				ElevationLifespan:        time.Minute * 15,
				ReauthenticationLifespan: time.Minute * 15,
				Characters:               8,
			},
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 15,
				ReauthenticationLifespan: time.Minute * 15,
				Characters:               8,
			},
		},
		{
			Name: "ShouldDefaultNonPositiveElevationLifespan",
			have: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 2,
				ElevationLifespan:        -time.Minute,
				ReauthenticationLifespan: time.Hour,
				Characters:               8,
			},
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 2,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Hour,
				Characters:               8,
			},
		},
		{
			Name: "ShouldDefaultReauthenticationLifespanToConfiguredElevationLifespan",
			have: schema.AdministrationElevatedSession{
				ElevationLifespan: time.Hour,
				Characters:        8,
			},
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Hour,
				ReauthenticationLifespan: time.Hour,
				Characters:               8,
			},
		},
		{
			Name: "ShouldDefaultReauthenticationLifespanToShorterConfiguredElevationLifespan",
			have: schema.AdministrationElevatedSession{
				ElevationLifespan: time.Minute * 10,
				Characters:        8,
			},
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 10,
				ReauthenticationLifespan: time.Minute * 10,
				Characters:               8,
			},
		},
		{
			Name: "ShouldDefaultNonPositiveReauthenticationLifespanToElevationLifespan",
			have: schema.AdministrationElevatedSession{
				ElevationLifespan:        time.Hour,
				ReauthenticationLifespan: -time.Minute,
				Characters:               8,
			},
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Hour,
				ReauthenticationLifespan: time.Hour,
				Characters:               8,
			},
		},
		{
			Name: "ShouldDefaultReauthenticationLifespanAfterDefaultingNonPositiveElevationLifespan",
			have: schema.AdministrationElevatedSession{
				ElevationLifespan:        -time.Minute,
				ReauthenticationLifespan: -time.Minute,
				Characters:               8,
			},
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
			},
		},
		{
			Name: "ShouldAcceptReauthenticationLifespanEqualToElevationLifespan",
			have: schema.AdministrationElevatedSession{
				ElevationLifespan:        time.Hour,
				ReauthenticationLifespan: time.Hour,
				Characters:               8,
			},
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Hour,
				ReauthenticationLifespan: time.Hour,
				Characters:               8,
			},
		},
		{
			Name: "ShouldAcceptReauthenticationLifespanGreaterThanElevationLifespan",
			have: schema.AdministrationElevatedSession{
				ElevationLifespan:        time.Hour,
				ReauthenticationLifespan: time.Hour * 2,
				Characters:               8,
			},
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Hour,
				ReauthenticationLifespan: time.Hour * 2,
				Characters:               8,
			},
		},
		{
			Name: "ShouldErrorOnReauthenticationLifespanBelowElevationLifespan",
			have: schema.AdministrationElevatedSession{
				ElevationLifespan:        time.Hour,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
			},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Hour,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
			},
			errors: []string{
				"administration: elevated_session: option 'reauthentication_lifespan' must be greater than or equal to option 'elevation_lifespan' but it's configured as '30m0s' while 'elevation_lifespan' is '1h0m0s'",
			},
		},
		{
			Name: "ShouldErrorOnReauthenticationLifespanBelowDefaultElevationLifespan",
			have: schema.AdministrationElevatedSession{
				ReauthenticationLifespan: time.Minute * 5,
				Characters:               8,
			},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 5,
				Characters:               8,
			},
			errors: []string{
				"administration: elevated_session: option 'reauthentication_lifespan' must be greater than or equal to option 'elevation_lifespan' but it's configured as '5m0s' while 'elevation_lifespan' is '30m0s'",
			},
		},
		{
			Name: "ShouldErrorOnReauthenticationLifespanWhenAdministrationDisabled",
			have: schema.AdministrationElevatedSession{
				ReauthenticationLifespan: time.Minute * 5,
				Characters:               8,
			},
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 5,
				Characters:               8,
			},
			errors: []string{
				"administration: elevated_session: option 'reauthentication_lifespan' must be greater than or equal to option 'elevation_lifespan' but it's configured as '5m0s' while 'elevation_lifespan' is '30m0s'",
			},
		},
		{
			Name:    "ShouldErrorOnZeroCharacters",
			have:    schema.AdministrationElevatedSession{},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
			},
			errors: []string{
				"administration: elevated_session: option 'characters' must be between 6 and 12 but it's configured as 0",
			},
		},
		{
			Name:    "ShouldErrorOnNegativeCharacters",
			have:    schema.AdministrationElevatedSession{Characters: -1},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               -1,
			},
			errors: []string{
				"administration: elevated_session: option 'characters' must be between 6 and 12 but it's configured as -1",
			},
		},
		{
			Name:    "ShouldErrorOnFiveCharacters",
			have:    schema.AdministrationElevatedSession{Characters: 5},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               5,
			},
			errors: []string{
				"administration: elevated_session: option 'characters' must be between 6 and 12 but it's configured as 5",
			},
		},
		{
			Name:    "ShouldAcceptSixCharacters",
			have:    schema.AdministrationElevatedSession{Characters: 6},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               6,
			},
		},
		{
			Name:    "ShouldAcceptEightCharacters",
			have:    schema.AdministrationElevatedSession{Characters: 8},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
			},
		},
		{
			Name:    "ShouldAcceptTwelveCharacters",
			have:    schema.AdministrationElevatedSession{Characters: 12},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               12,
			},
		},
		{
			Name:    "ShouldErrorOnThirteenCharacters",
			have:    schema.AdministrationElevatedSession{Characters: 13},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               13,
			},
			errors: []string{
				"administration: elevated_session: option 'characters' must be between 6 and 12 but it's configured as 13",
			},
		},
		{
			Name: "ShouldErrorOnCharactersWhenAdministrationDisabled",
			have: schema.AdministrationElevatedSession{},
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
			},
			errors: []string{
				"administration: elevated_session: option 'characters' must be between 6 and 12 but it's configured as 0",
			},
		},
		{
			Name:    "ShouldNotChangeRequireSecondFactorWhenFalse",
			have:    schema.AdministrationElevatedSession{Characters: 8, RequireSecondFactor: false},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
				RequireSecondFactor:      false,
			},
		},
		{
			Name:    "ShouldNotChangeRequireSecondFactorWhenTrue",
			have:    schema.AdministrationElevatedSession{Characters: 8, RequireSecondFactor: true},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
				RequireSecondFactor:      true,
			},
		},
		{
			Name:    "ShouldAcceptRequireReauthenticationPassword",
			have:    schema.AdministrationElevatedSession{Characters: 8, RequireReauthentication: schema.ElevatedSessionReauthenticationPassword},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
				RequireReauthentication:  schema.ElevatedSessionReauthenticationPassword,
			},
		},
		{
			Name:    "ShouldAcceptRequireReauthenticationSecondFactor",
			have:    schema.AdministrationElevatedSession{Characters: 8, RequireReauthentication: schema.ElevatedSessionReauthenticationSecondFactor},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
				RequireReauthentication:  schema.ElevatedSessionReauthenticationSecondFactor,
			},
		},
		{
			Name:    "ShouldAcceptRequireReauthenticationAny",
			have:    schema.AdministrationElevatedSession{Characters: 8, RequireReauthentication: schema.ElevatedSessionReauthenticationAny},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
				RequireReauthentication:  schema.ElevatedSessionReauthenticationAny,
			},
		},
		{
			Name:    "ShouldErrorOnRequireReauthenticationDisabled",
			have:    schema.AdministrationElevatedSession{Characters: 8, RequireReauthentication: schema.ElevatedSessionReauthenticationDisabled},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
				RequireReauthentication:  schema.ElevatedSessionReauthenticationDisabled,
			},
			errors: []string{
				"administration: elevated_session: option 'require_reauthentication' must not be 'disabled' as the administrator elevation always requires reauthentication: it must be one of 'password', 'second_factor', or 'any'",
			},
		},
		{
			Name: "ShouldErrorOnRequireReauthenticationDisabledWhenAdministrationDisabled",
			have: schema.AdministrationElevatedSession{Characters: 8, RequireReauthentication: schema.ElevatedSessionReauthenticationDisabled},
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
				RequireReauthentication:  schema.ElevatedSessionReauthenticationDisabled,
			},
			errors: []string{
				"administration: elevated_session: option 'require_reauthentication' must not be 'disabled' as the administrator elevation always requires reauthentication: it must be one of 'password', 'second_factor', or 'any'",
			},
		},
		{
			Name:    "ShouldErrorOnUnknownRequireReauthentication",
			have:    schema.AdministrationElevatedSession{Characters: 8, RequireReauthentication: "abc"},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
				RequireReauthentication:  "abc",
			},
			errors: []string{
				"administration: elevated_session: option 'require_reauthentication' must be one of 'password', 'second_factor', or 'any' but it's configured as 'abc'",
			},
		},
		{
			Name:    "ShouldLeaveUnsetRequireReauthenticationEmpty",
			have:    schema.AdministrationElevatedSession{Characters: 8, RequireSecondFactor: true},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
				RequireSecondFactor:      true,
			},
		},
		{
			Name:    "ShouldNotWarnWhenSecondFactorIsNotRequired",
			have:    schema.AdministrationElevatedSession{Characters: 8, RequireSecondFactor: false, RequireReauthentication: schema.ElevatedSessionReauthenticationPassword},
			enabled: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
				RequireReauthentication:  schema.ElevatedSessionReauthenticationPassword,
			},
		},
		{
			Name:     "ShouldWarnWhenUserManagementEnabledWithoutAdministration",
			have:     schema.AdministrationElevatedSession{Characters: 8},
			userMgmt: true,
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
			},
			warnings: []string{
				"administration: option 'enable_user_management' is enabled but option 'enabled' is not enabled so user management is not available",
			},
		},
		{
			Name:     "ShouldAcceptAdminGroupWithInnerSpace",
			have:     schema.AdministrationElevatedSession{Characters: 8},
			enabled:  true,
			userMgmt: true,
			group:    "my admins",
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
			},
		},
		{
			Name:    "ShouldWarnOnAdminGroupWithLeadingSpace",
			have:    schema.AdministrationElevatedSession{Characters: 8},
			enabled: true,
			group:   " admins",
			expected: schema.AdministrationElevatedSession{
				CodeLifespan:             time.Minute * 5,
				ElevationLifespan:        time.Minute * 30,
				ReauthenticationLifespan: time.Minute * 30,
				Characters:               8,
			},
			warnings: []string{
				"administration: option 'admin_group' has the value ' admins' which is not a valid group name so no user can be a member of it and administration will be unavailable: a group name may only contain letters, numbers, periods, underscores, hyphens, and inner spaces",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			group := tc.group

			if group == "" {
				group = schema.DefaultAdministrationConfiguration.AdminGroup
			}

			config := &schema.Configuration{
				Administration: schema.Administration{
					Enabled:              tc.enabled,
					EnableUserManagement: tc.userMgmt,
					AdminGroup:           tc.group,
					ElevatedSession:      tc.have,
				},
			}

			ValidateAdministration(config, validator)

			assert.Equal(t, schema.Administration{
				Enabled:              tc.enabled,
				EnableUserManagement: tc.userMgmt,
				AdminGroup:           group,
				ElevatedSession:      tc.expected,
			}, config.Administration)

			errs := validator.Errors()

			assert.Len(t, errs, len(tc.errors))

			for i, expected := range tc.errors {
				if i < len(errs) {
					assert.EqualError(t, errs[i], expected)
				}
			}

			warns := validator.Warnings()

			require.Len(t, warns, len(tc.warnings))

			for i, expected := range tc.warnings {
				assert.EqualError(t, warns[i], expected)
			}
		})
	}
}

func TestValidateAdministrationElevatedSession(t *testing.T) {
	testCases := []struct {
		Name     string
		setup    func(config *schema.Configuration)
		expected string
		errors   []string
	}{
		{
			Name: "ShouldDeriveSecondFactorWhenRequiredAndTOTPEnabled",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.ElevatedSession.RequireSecondFactor = true
				config.WebAuthn.Disable = true
			},
			expected: schema.ElevatedSessionReauthenticationSecondFactor,
		},
		{
			Name: "ShouldDeriveSecondFactorWhenRequiredAndOnlyWebAuthnEnabled",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.ElevatedSession.RequireSecondFactor = true
				config.TOTP.Disable = true
			},
			expected: schema.ElevatedSessionReauthenticationSecondFactor,
		},
		{
			Name: "ShouldDeriveSecondFactorWhenRequiredAndOnlyDuoConfigured",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.ElevatedSession.RequireSecondFactor = true
				config.TOTP.Disable = true
				config.WebAuthn.Disable = true
				config.DuoAPI = schema.DuoAPI{
					Hostname:       "api-123456789.example.com",
					IntegrationKey: "ABCDEF",
					SecretKey:      "SECRET",
				}
			},
			expected: schema.ElevatedSessionReauthenticationSecondFactor,
		},
		{
			Name: "ShouldDerivePasswordWhenSecondFactorNotRequired",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.ElevatedSession.RequireSecondFactor = false
			},
			expected: schema.ElevatedSessionReauthenticationPassword,
		},
		{
			Name: "ShouldDerivePasswordWhenSecondFactorNotRequiredAndNoMethodEnabled",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.ElevatedSession.RequireSecondFactor = false
				config.TOTP.Disable = true
				config.WebAuthn.Disable = true
			},
			expected: schema.ElevatedSessionReauthenticationPassword,
		},
		{
			Name: "ShouldDerivePasswordWhenOnlyDuoIsEnabledButUnconfigured",
			setup: func(config *schema.Configuration) {
				config.Administration.ElevatedSession.RequireSecondFactor = true
				config.TOTP.Disable = true
				config.WebAuthn.Disable = true
			},
			expected: schema.ElevatedSessionReauthenticationPassword,
		},
		{
			Name: "ShouldDeriveWhenAdministrationDisabled",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = false
				config.Administration.ElevatedSession.RequireSecondFactor = true
			},
			expected: schema.ElevatedSessionReauthenticationSecondFactor,
		},
		{
			Name: "ShouldTreatEmptyStringAsUnset",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.ElevatedSession.RequireSecondFactor = true
				config.Administration.ElevatedSession.RequireReauthentication = ""
			},
			expected: schema.ElevatedSessionReauthenticationSecondFactor,
		},
		{
			Name: "ShouldNotChangeExplicitPassword",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.ElevatedSession.RequireSecondFactor = true
				config.Administration.ElevatedSession.RequireReauthentication = schema.ElevatedSessionReauthenticationPassword
				config.WebAuthn.Disable = true
			},
			expected: schema.ElevatedSessionReauthenticationPassword,
		},
		{
			Name: "ShouldNotChangeExplicitSecondFactor",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.ElevatedSession.RequireSecondFactor = false
				config.Administration.ElevatedSession.RequireReauthentication = schema.ElevatedSessionReauthenticationSecondFactor
				config.TOTP.Disable = true
				config.WebAuthn.Disable = true
			},
			expected: schema.ElevatedSessionReauthenticationSecondFactor,
		},
		{
			Name: "ShouldNotChangeExplicitAny",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.ElevatedSession.RequireSecondFactor = true
				config.Administration.ElevatedSession.RequireReauthentication = schema.ElevatedSessionReauthenticationAny
			},
			expected: schema.ElevatedSessionReauthenticationAny,
		},
		{
			Name: "ShouldNotDeriveOverInvalidValue",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.ElevatedSession.RequireSecondFactor = true
				config.Administration.ElevatedSession.RequireReauthentication = schema.ElevatedSessionReauthenticationDisabled
			},
			expected: schema.ElevatedSessionReauthenticationDisabled,
			errors: []string{
				"administration: elevated_session: option 'require_reauthentication' must not be 'disabled' as the administrator elevation always requires reauthentication: it must be one of 'password', 'second_factor', or 'any'",
			},
		},
		{
			Name: "ShouldErrorWhenAdministrationEnabledWithoutSecondFactor",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.ElevatedSession.RequireSecondFactor = true
				config.TOTP.Disable = true
				config.WebAuthn.Disable = true
				config.DuoAPI.Disable = true
			},
			expected: schema.ElevatedSessionReauthenticationPassword,
			errors: []string{
				"administration: elevated_session: option 'require_second_factor' is enabled but no second factor method is enabled",
			},
		},
		{
			Name: "ShouldErrorWhenOnlyDuoIsEnabledButUnconfigured",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.ElevatedSession.RequireSecondFactor = true
				config.TOTP.Disable = true
				config.WebAuthn.Disable = true
			},
			expected: schema.ElevatedSessionReauthenticationPassword,
			errors: []string{
				"administration: elevated_session: option 'require_second_factor' is enabled but no second factor method is enabled",
			},
		},
		{
			Name: "ShouldNotErrorWhenAdministrationEnabledWithOneMethod",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.ElevatedSession.RequireSecondFactor = true
				config.WebAuthn.Disable = true
				config.DuoAPI.Disable = true
			},
			expected: schema.ElevatedSessionReauthenticationSecondFactor,
		},
		{
			Name: "ShouldNotErrorWhenAdministrationDisabled",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = false
				config.Administration.ElevatedSession.RequireSecondFactor = true
				config.TOTP.Disable = true
				config.WebAuthn.Disable = true
				config.DuoAPI.Disable = true
			},
			expected: schema.ElevatedSessionReauthenticationPassword,
		},
		{
			Name: "ShouldNotErrorWithoutSecondFactorWhenRequireSecondFactorIsFalse",
			setup: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.ElevatedSession.RequireSecondFactor = false
				config.TOTP.Disable = true
				config.WebAuthn.Disable = true
				config.DuoAPI.Disable = true
			},
			expected: schema.ElevatedSessionReauthenticationPassword,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := newDefaultConfig()

			if tc.setup != nil {
				tc.setup(&config)
			}

			ValidateConfiguration(&config, validator)

			assert.Equal(t, tc.expected, config.Administration.ElevatedSession.RequireReauthentication)

			errs := validator.Errors()

			assert.Len(t, errs, len(tc.errors))

			for i, expected := range tc.errors {
				if i < len(errs) {
					assert.EqualError(t, errs[i], expected)
				}
			}

			warns := validator.Warnings()

			if assert.Len(t, warns, 2) {
				assert.EqualError(t, warns[0], "access_control: no rules have been specified so the 'default_policy' of 'two_factor' is going to be applied to all requests")
			}
		})
	}
}
