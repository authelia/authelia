// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func newMobileCredentialConfig() *schema.Configuration {
	return &schema.Configuration{MobileCredential: schema.MobileCredential{RegistrationNonceLength: 2, SignInNonceLength: 2}}
}

func TestValidateMobileCredentialShouldSetDefaults(t *testing.T) {
	config := newMobileCredentialConfig()
	v := schema.NewStructValidator()

	ValidateMobileCredential(config, v)

	assert.Len(t, v.Errors(), 0)
	assert.False(t, config.MobileCredential.Disable)
	assert.Equal(t, "Authelia", config.MobileCredential.DisplayName)
	assert.Equal(t, 5*time.Minute, config.MobileCredential.RegistrationTokenLifespan)
	assert.Equal(t, 2*time.Minute, config.MobileCredential.ChallengeLifespan)
	assert.Equal(t, 2, config.MobileCredential.RegistrationNonceLength)
	assert.Equal(t, 2, config.MobileCredential.SignInNonceLength)
	assert.Equal(t, schema.MobileCredentialAttestationModeRequired, config.MobileCredential.Attestation.Mode)
	assert.False(t, config.MobileCredential.Attestation.HasIdentities())
}

func TestValidateMobileCredentialShouldWarnWhenRequiredWithoutIdentities(t *testing.T) {
	config := newMobileCredentialConfig()
	v := schema.NewStructValidator()

	ValidateMobileCredential(config, v)

	require.Len(t, v.Warnings(), 1)
	assert.Len(t, v.Errors(), 0)
	assert.EqualError(t, v.Warnings()[0], "mobile_app: app registration is unavailable as the attestation 'mode' is 'required' and no trusted app identities are configured in 'mobile_app.attestation.apple' or 'mobile_app.attestation.android'")
}

func TestValidateMobileCredentialShouldSkipWhenDisabled(t *testing.T) {
	config := newMobileCredentialConfig()
	config.MobileCredential.Disable = true
	config.MobileCredential.RegistrationNonceLength = 9
	config.MobileCredential.Attestation.Mode = "foo"

	v := schema.NewStructValidator()

	ValidateMobileCredential(config, v)

	assert.Len(t, v.Errors(), 0)
	assert.Len(t, v.Warnings(), 0)
	assert.Equal(t, 9, config.MobileCredential.RegistrationNonceLength)
}

func TestValidateMobileCredentialNonce(t *testing.T) {
	testCases := []struct {
		name         string
		registration int
		signIn       int
		expectedReg  int
		errs         []string
		warnings     []string
	}{
		{"ShouldRejectRegistrationZero", 0, 2, 0, []string{
			"mobile_app: option 'registration_nonce_length' must be between 2 and 8 but it's configured as '0'",
		}, nil},
		{"ShouldAllowNumericAndAlphanumericLengths", 4, 5, 4, nil, nil},
		{"ShouldAllowMaximumLengths", 8, 8, 8, nil, nil},
		{"ShouldWarnSignInDisabled", 2, 0, 2, nil, []string{
			"mobile_app: option 'sign_in_nonce_length' is 0 which means sign in requests are approved without a number, which allows a user to approve a request they did not start and is not recommended",
		}},
		{"ShouldRejectRegistrationOne", 1, 2, 1, []string{
			"mobile_app: option 'registration_nonce_length' must be between 2 and 8 but it's configured as '1'",
		}, nil},
		{"ShouldRejectRegistrationNine", 9, 2, 9, []string{
			"mobile_app: option 'registration_nonce_length' must be between 2 and 8 but it's configured as '9'",
		}, nil},
		{"ShouldRejectSignInOne", 2, 1, 2, []string{
			"mobile_app: option 'sign_in_nonce_length' must be 0 or between 2 and 8 but it's configured as '1'",
		}, nil},
		{"ShouldRejectSignInNegative", 2, -1, 2, []string{
			"mobile_app: option 'sign_in_nonce_length' must be 0 or between 2 and 8 but it's configured as '-1'",
		}, nil},
		{"ShouldRejectSignInNine", 2, 9, 2, []string{
			"mobile_app: option 'sign_in_nonce_length' must be 0 or between 2 and 8 but it's configured as '9'",
		}, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := newMobileCredentialConfig()
			config.MobileCredential.RegistrationNonceLength = tc.registration
			config.MobileCredential.SignInNonceLength = tc.signIn
			config.MobileCredential.Attestation.Apple = []schema.MobileCredentialAppleIdentity{{TeamID: "ABCDE12345", BundleID: "com.example.app"}}
			config.MobileCredential.EnforceReauthentication = true
			v := schema.NewStructValidator()

			ValidateMobileCredential(config, v)

			assert.Equal(t, tc.expectedReg, config.MobileCredential.RegistrationNonceLength)

			require.Len(t, v.Errors(), len(tc.errs))

			for i, expected := range tc.errs {
				assert.EqualError(t, v.Errors()[i], expected)
			}

			require.Len(t, v.Warnings(), len(tc.warnings))

			for i, expected := range tc.warnings {
				assert.EqualError(t, v.Warnings()[i], expected)
			}
		})
	}
}

func TestValidateMobileCredentialLifespans(t *testing.T) {
	config := newMobileCredentialConfig()
	config.MobileCredential.RegistrationTokenLifespan = -time.Minute
	config.MobileCredential.ChallengeLifespan = -time.Minute
	v := schema.NewStructValidator()

	ValidateMobileCredential(config, v)

	require.Len(t, v.Errors(), 2)
	assert.EqualError(t, v.Errors()[0], "mobile_app: option 'registration_token_lifespan' must be greater than 0 but it's configured as '-1m0s'")
	assert.EqualError(t, v.Errors()[1], "mobile_app: option 'challenge_lifespan' must be greater than 0 but it's configured as '-1m0s'")
}

func TestValidateMobileCredentialShouldWarnOnLongChallengeLifespan(t *testing.T) {
	config := newMobileCredentialConfig()
	config.MobileCredential.ChallengeLifespan = 6 * time.Minute
	v := schema.NewStructValidator()

	ValidateMobileCredential(config, v)

	assert.Len(t, v.Errors(), 0)

	var found bool

	for _, w := range v.Warnings() {
		if strings.Contains(w.Error(), "challenge_lifespan") {
			found = true
		}
	}

	assert.True(t, found)
}

func TestValidateMobileCredentialMode(t *testing.T) {
	config := newMobileCredentialConfig()
	config.MobileCredential.Attestation.Mode = "foo"
	v := schema.NewStructValidator()

	ValidateMobileCredential(config, v)

	require.Len(t, v.Errors(), 1)
	assert.EqualError(t, v.Errors()[0], "mobile_app: attestation: option 'mode' must be one of 'required', 'preferred', or 'none' but it's configured as 'foo'")

	config = newMobileCredentialConfig()
	config.MobileCredential.Attestation.Mode = schema.MobileCredentialAttestationModeNone
	v = schema.NewStructValidator()

	ValidateMobileCredential(config, v)

	assert.Len(t, v.Errors(), 0)
	require.Len(t, v.Warnings(), 2)
	assert.Contains(t, v.Warnings()[0].Error(), "'none'")
	assert.EqualError(t, v.Warnings()[1], errMobileCredentialApprovalCheckNotEnforced)

	config = newMobileCredentialConfig()
	config.MobileCredential.Attestation.Mode = schema.MobileCredentialAttestationModePreferred
	v = schema.NewStructValidator()

	ValidateMobileCredential(config, v)

	assert.Len(t, v.Errors(), 0)
	require.Len(t, v.Warnings(), 2)
	assert.EqualError(t, v.Warnings()[0], "mobile_app: attestation: option 'mode' is 'preferred' which against an attacker is no stronger than 'none' and should only be used for testing")
	assert.EqualError(t, v.Warnings()[1], errMobileCredentialApprovalCheckNotEnforced)
}

func TestValidateMobileCredentialApple(t *testing.T) {
	testCases := []struct {
		name     string
		identity schema.MobileCredentialAppleIdentity
		env      string
		err      string
	}{
		{"ShouldDefaultEnvironment", schema.MobileCredentialAppleIdentity{TeamID: "ABCDE12345", BundleID: "com.example.app"}, "production", ""},
		{"ShouldAllowDevelopment", schema.MobileCredentialAppleIdentity{TeamID: "ABCDE12345", BundleID: "com.example.app", Environment: "development"}, "development", ""},
		{"ShouldRejectBadTeam", schema.MobileCredentialAppleIdentity{TeamID: "abcde12345", BundleID: "com.example.app"}, "", "mobile_app: attestation: apple: identity 1: option 'team_id' must match the pattern '^[A-Z0-9]{10}$' but it's configured as 'abcde12345'"},
		{"ShouldRejectMissingBundle", schema.MobileCredentialAppleIdentity{TeamID: "ABCDE12345"}, "", "mobile_app: attestation: apple: identity 1: option 'bundle_id' is required"},
		{"ShouldRejectBadEnvironment", schema.MobileCredentialAppleIdentity{TeamID: "ABCDE12345", BundleID: "com.example.app", Environment: "staging"}, "", "mobile_app: attestation: apple: identity 1: option 'environment' must be one of 'production' or 'development' but it's configured as 'staging'"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := newMobileCredentialConfig()
			config.MobileCredential.Attestation.Apple = []schema.MobileCredentialAppleIdentity{tc.identity}
			config.MobileCredential.EnforceReauthentication = true
			v := schema.NewStructValidator()

			ValidateMobileCredential(config, v)

			if tc.err == "" {
				assert.Len(t, v.Errors(), 0)
				assert.Len(t, v.Warnings(), 0)
				assert.Equal(t, tc.env, config.MobileCredential.Attestation.Apple[0].Environment)
			} else {
				require.Len(t, v.Errors(), 1)
				assert.EqualError(t, v.Errors()[0], tc.err)
			}
		})
	}
}

func TestValidateMobileCredentialAndroid(t *testing.T) {
	hex64 := strings.Repeat("ab", 32)
	colon := strings.TrimSuffix(strings.Repeat("AB:", 32), ":")

	testCases := []struct {
		name     string
		identity schema.MobileCredentialAndroidIdentity
		expected []string
		err      string
	}{
		{"ShouldAcceptHex", schema.MobileCredentialAndroidIdentity{PackageName: "com.example.app", SigningCertificateDigests: []string{strings.ToUpper(hex64)}}, []string{hex64}, ""},
		{"ShouldAcceptColon", schema.MobileCredentialAndroidIdentity{PackageName: "com.example.app", SigningCertificateDigests: []string{colon}}, []string{hex64}, ""},
		{"ShouldRejectMissingPackage", schema.MobileCredentialAndroidIdentity{SigningCertificateDigests: []string{hex64}}, nil, "mobile_app: attestation: android: identity 1: option 'package_name' is required"},
		{"ShouldRejectNoDigests", schema.MobileCredentialAndroidIdentity{PackageName: "com.example.app"}, nil, "mobile_app: attestation: android: identity 1: option 'signing_certificate_digests' must have at least one value"},
		{"ShouldRejectShortDigest", schema.MobileCredentialAndroidIdentity{PackageName: "com.example.app", SigningCertificateDigests: []string{"abcd"}}, nil, "mobile_app: attestation: android: identity 1: option 'signing_certificate_digests' value 1 must be 32 bytes as 64 hex characters or 32 colon separated hex pairs"},
		{"ShouldRejectNonHex", schema.MobileCredentialAndroidIdentity{PackageName: "com.example.app", SigningCertificateDigests: []string{strings.Repeat("zz", 32)}}, nil, "mobile_app: attestation: android: identity 1: option 'signing_certificate_digests' value 1 must be 32 bytes as 64 hex characters or 32 colon separated hex pairs"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := newMobileCredentialConfig()
			config.MobileCredential.Attestation.Android = []schema.MobileCredentialAndroidIdentity{tc.identity}
			v := schema.NewStructValidator()

			ValidateMobileCredential(config, v)

			if tc.err == "" {
				assert.Len(t, v.Errors(), 0)
				assert.Equal(t, tc.expected, config.MobileCredential.Attestation.Android[0].SigningCertificateDigests)
			} else {
				require.Len(t, v.Errors(), 1)
				assert.EqualError(t, v.Errors()[0], tc.err)
			}
		})
	}
}

func TestValidateMobileCredentialShouldKeepDisablePictures(t *testing.T) {
	for _, disable := range []bool{false, true} {
		config := newMobileCredentialConfig()
		config.MobileCredential.DisablePictures = disable
		config.MobileCredential.Attestation.Mode = schema.MobileCredentialAttestationModeNone

		v := schema.NewStructValidator()

		ValidateMobileCredential(config, v)

		assert.Len(t, v.Errors(), 0)
		assert.Equal(t, disable, config.MobileCredential.DisablePictures)
	}
}

func TestValidateMobileCredentialShouldWarnWhenApproveOnlyEnabled(t *testing.T) {
	config := newMobileCredentialConfig()
	config.MobileCredential.EnableApproveOnly = true
	config.MobileCredential.Attestation.Mode = schema.MobileCredentialAttestationModeNone

	v := schema.NewStructValidator()

	ValidateMobileCredential(config, v)

	assert.Len(t, v.Errors(), 0)
	require.Len(t, v.Warnings(), 3)
	assert.EqualError(t, v.Warnings()[0], "mobile_app: option 'enable_approve_only' is true which means users may choose to approve sign in requests without a number or pictures, which allows them to approve a request they did not start and is not recommended")
	assert.True(t, config.MobileCredential.EnableApproveOnly)
}

func TestValidateMobileCredentialShouldNotWarnWhenApproveOnlyDisabled(t *testing.T) {
	config := newMobileCredentialConfig()
	config.MobileCredential.Attestation.Mode = schema.MobileCredentialAttestationModeRequired
	config.MobileCredential.Attestation.Android = []schema.MobileCredentialAndroidIdentity{{PackageName: "com.example.app", SigningCertificateDigests: []string{strings.Repeat("ab", 32)}}}
	config.MobileCredential.EnforceReauthentication = true

	v := schema.NewStructValidator()

	ValidateMobileCredential(config, v)

	assert.Len(t, v.Errors(), 0)
	assert.Len(t, v.Warnings(), 0)
	assert.False(t, config.MobileCredential.EnableApproveOnly)
	assert.False(t, schema.DefaultMobileCredentialConfiguration.EnableApproveOnly)
}

func TestValidateMobileCredentialShouldKeepDisableSignIn(t *testing.T) {
	assert.False(t, schema.DefaultMobileCredentialConfiguration.DisableSignIn)

	for _, disable := range []bool{false, true} {
		config := newMobileCredentialConfig()
		config.MobileCredential.DisableSignIn = disable
		config.MobileCredential.Attestation.Mode = schema.MobileCredentialAttestationModeRequired
		config.MobileCredential.Attestation.Android = []schema.MobileCredentialAndroidIdentity{{PackageName: "com.example.app", SigningCertificateDigests: []string{strings.Repeat("ab", 32)}}}
		config.MobileCredential.EnforceReauthentication = true

		v := schema.NewStructValidator()

		ValidateMobileCredential(config, v)

		assert.Len(t, v.Errors(), 0)
		assert.Len(t, v.Warnings(), 0)
		assert.Equal(t, disable, config.MobileCredential.DisableSignIn)
	}
}

func TestValidateMobileCredentialApprovalCheck(t *testing.T) {
	assert.False(t, schema.DefaultMobileCredentialConfiguration.EnforceReauthentication)
	assert.False(t, schema.DefaultMobileCredentialConfiguration.EnforceBiometrics)

	testCases := []struct {
		name                     string
		mode                     string
		reauthentication         bool
		biometrics               bool
		expectedReauthentication bool
		warnings                 []string
	}{
		{"ShouldWarnNotEnforced", schema.MobileCredentialAttestationModeRequired, false, false, false, []string{errMobileCredentialApprovalCheckNotEnforced}},
		{"ShouldNotWarnReauthenticationAttested", schema.MobileCredentialAttestationModeRequired, true, false, true, nil},
		{"ShouldImplyReauthenticationFromBiometrics", schema.MobileCredentialAttestationModeRequired, false, true, true, nil},
		{"ShouldWarnReauthenticationNotAttested", schema.MobileCredentialAttestationModeNone, true, false, true, []string{
			errMobileCredentialModeNone,
			"mobile_app: option 'enforce_reauthentication' is true but the attestation 'mode' is 'none' which means a modified app can register a key which approves without biometrics or the passcode, so the option is only enforced when the attestation 'mode' is 'required'",
		}},
		{"ShouldWarnBiometricsNotAttested", schema.MobileCredentialAttestationModePreferred, false, true, true, []string{
			errMobileCredentialModePreferred,
			"mobile_app: option 'enforce_biometrics' is true but the attestation 'mode' is 'preferred' which means a modified app can register a key which approves without biometrics or the passcode, so the option is only enforced when the attestation 'mode' is 'required'",
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := newMobileCredentialConfig()
			config.MobileCredential.EnforceReauthentication = tc.reauthentication
			config.MobileCredential.EnforceBiometrics = tc.biometrics
			config.MobileCredential.Attestation.Mode = tc.mode
			config.MobileCredential.Attestation.Android = []schema.MobileCredentialAndroidIdentity{{PackageName: "com.example.app", SigningCertificateDigests: []string{strings.Repeat("ab", 32)}}}

			v := schema.NewStructValidator()

			ValidateMobileCredential(config, v)

			assert.Len(t, v.Errors(), 0)
			assert.Equal(t, tc.expectedReauthentication, config.MobileCredential.EnforceReauthentication)
			assert.Equal(t, tc.biometrics, config.MobileCredential.EnforceBiometrics)

			require.Len(t, v.Warnings(), len(tc.warnings))

			for i, expected := range tc.warnings {
				assert.EqualError(t, v.Warnings()[i], expected)
			}
		})
	}
}

func TestValidateMobileCredentialShouldNotWarnApprovalCheckWhenUnavailable(t *testing.T) {
	config := newMobileCredentialConfig()
	config.MobileCredential.EnforceBiometrics = true

	v := schema.NewStructValidator()

	ValidateMobileCredential(config, v)

	require.Len(t, v.Warnings(), 1)
	assert.Contains(t, v.Warnings()[0].Error(), "app registration is unavailable")
	assert.True(t, config.MobileCredential.EnforceReauthentication)
}
