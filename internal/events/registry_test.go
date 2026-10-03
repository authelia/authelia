// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package events

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegistryShouldContainEveryEventType(t *testing.T) {
	expected := []string{
		TypeAdminUserIdentityVerificationStarted,
		TypeAdminUserPasswordChanged,
		TypeAdminUserSessionElevationRequested,
		TypeSecurityAuthenticationFailed,
		TypeSecurityAuthenticationSucceeded,
		TypeSecurityBanApplied,
		TypeSecurityBanExpired,
		TypeSystemStartupCheck,
		TypeUserCredentialRecoveryCodeUsed,
		TypeUserCredentialRecoveryCodesGenerated,
		TypeUserCredentialTOTPAdded,
		TypeUserCredentialTOTPRemoved,
		TypeUserCredentialWebAuthnAdded,
		TypeUserCredentialWebAuthnRemoved,
		TypeUserIdentityVerificationStarted,
		TypeUserPasswordChanged,
		TypeUserPasswordReset,
		TypeUserPasswordResetFailed,
		TypeUserSessionElevationRequested,
	}

	assert.Equal(t, expected, Registered())
}

func TestMatch(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected []string
	}{
		{"ShouldResolveAnExactName", TypeUserPasswordChanged, []string{TypeUserPasswordChanged}},
		{
			"ShouldResolveAGlob",
			"com.authelia.user.credential.*",
			[]string{
				TypeUserCredentialRecoveryCodeUsed,
				TypeUserCredentialRecoveryCodesGenerated,
				TypeUserCredentialTOTPAdded,
				TypeUserCredentialTOTPRemoved,
				TypeUserCredentialWebAuthnAdded,
				TypeUserCredentialWebAuthnRemoved,
			},
		},
		{
			"ShouldOnlySelectAdministratorTypes",
			"com.authelia.admin.*",
			[]string{
				TypeAdminUserIdentityVerificationStarted,
				TypeAdminUserPasswordChanged,
				TypeAdminUserSessionElevationRequested,
			},
		},
		{
			"ShouldOnlySelectUserTypes",
			"com.authelia.user.*",
			[]string{
				TypeUserCredentialRecoveryCodeUsed,
				TypeUserCredentialRecoveryCodesGenerated,
				TypeUserCredentialTOTPAdded,
				TypeUserCredentialTOTPRemoved,
				TypeUserCredentialWebAuthnAdded,
				TypeUserCredentialWebAuthnRemoved,
				TypeUserIdentityVerificationStarted,
				TypeUserPasswordChanged,
				TypeUserPasswordReset,
				TypeUserPasswordResetFailed,
				TypeUserSessionElevationRequested,
			},
		},
		{"ShouldResolveEveryTypeForTheWildcard", "*", Registered()},
		{"ShouldResolveNothingForAnUnknownGlob", "users.*", nil},
		{"ShouldResolveNothingForAnUnknownName", "com.authelia.user.password.rotated", nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, Match(tc.have))
		})
	}
}

func TestDescriptorShouldProvideDataSchema(t *testing.T) {
	descriptor, ok := Lookup(TypeUserPasswordChanged)

	require.True(t, ok)
	assert.Equal(t, "https://www.authelia.com/schemas/webhooks/v1/com.authelia.user.password.changed.json", descriptor.DataSchema)
}

func TestEveryRegisteredTypeShouldProduceMatchingData(t *testing.T) {
	for _, name := range Registered() {
		descriptor, ok := Lookup(name)

		require.True(t, ok, name)
		require.NotNil(t, descriptor.New, name)
		assert.Equal(t, name, descriptor.New().EventType(), name)
	}
}
