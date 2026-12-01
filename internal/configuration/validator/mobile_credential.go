// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mobile"
	"github.com/authelia/authelia/v4/internal/utils"
)

var (
	regexpAppleTeamID = regexp.MustCompile(`^[A-Z0-9]{10}$`)

	validMobileCredentialModes = []string{schema.MobileCredentialAttestationModeRequired, schema.MobileCredentialAttestationModePreferred, schema.MobileCredentialAttestationModeNone}
)

// ValidateMobileCredential validates and updates the mobile credential configuration.
func ValidateMobileCredential(config *schema.Configuration, validator *schema.StructValidator) {
	c := &config.MobileCredential

	if c.Disable {
		return
	}

	defaults := schema.DefaultMobileCredentialConfiguration

	if c.DisplayName == "" {
		c.DisplayName = defaults.DisplayName
	}

	switch {
	case c.RegistrationTokenLifespan == 0:
		c.RegistrationTokenLifespan = defaults.RegistrationTokenLifespan
	case c.RegistrationTokenLifespan < 0:
		validator.Push(fmt.Errorf(errFmtMobileCredentialLifespan, "registration_token_lifespan", c.RegistrationTokenLifespan))
	}

	switch {
	case c.ChallengeLifespan == 0:
		c.ChallengeLifespan = defaults.ChallengeLifespan
	case c.ChallengeLifespan < 0:
		validator.Push(fmt.Errorf(errFmtMobileCredentialLifespan, "challenge_lifespan", c.ChallengeLifespan))
	case c.ChallengeLifespan > 5*time.Minute:
		validator.PushWarning(fmt.Errorf(errFmtMobileCredentialChallengeLifespanLong, c.ChallengeLifespan))
	}

	if !mobile.IsValidNonceLength(c.RegistrationNonceLength, false) {
		validator.Push(fmt.Errorf(errFmtMobileCredentialRegistrationNonceLength, c.RegistrationNonceLength))
	}

	switch {
	case c.SignInNonceLength == 0:
		validator.PushWarning(errors.New(errMobileCredentialSignInNonceDisabled))
	case !mobile.IsValidNonceLength(c.SignInNonceLength, true):
		validator.Push(fmt.Errorf(errFmtMobileCredentialSignInNonceLength, c.SignInNonceLength))
	}

	if c.EnableApproveOnly {
		validator.PushWarning(errors.New(errMobileCredentialApproveOnlyEnabled))
	}

	validateMobileCredentialAttestation(c, validator)

	reasons := mobileCredentialUnavailableReasons(c)

	validateMobileCredentialApprovalCheck(c, len(reasons) == 0, validator)

	if len(reasons) != 0 {
		validator.PushWarning(fmt.Errorf(errFmtMobileCredentialUnavailable, strings.Join(reasons, " and ")))
	}
}

func validateMobileCredentialApprovalCheck(c *schema.MobileCredential, available bool, validator *schema.StructValidator) {
	if c.EnforceBiometrics {
		c.EnforceReauthentication = true
	}

	switch {
	case !available:
		return
	case !c.EnforceReauthentication:
		validator.PushWarning(errors.New(errMobileCredentialApprovalCheckNotEnforced))
	case c.Attestation.Mode != schema.MobileCredentialAttestationModeRequired:
		option := "enforce_reauthentication"

		if c.EnforceBiometrics {
			option = "enforce_biometrics"
		}

		validator.PushWarning(fmt.Errorf(errFmtMobileCredentialApprovalCheckNotAttested, option, c.Attestation.Mode))
	}
}

func mobileCredentialUnavailableReasons(c *schema.MobileCredential) (reasons []string) {
	switch c.Attestation.Mode {
	case "", schema.MobileCredentialAttestationModeRequired:
		if !c.Attestation.HasIdentities() {
			reasons = append(reasons, "the attestation 'mode' is 'required' and no trusted app identities are configured in 'mobile_app.attestation.apple' or 'mobile_app.attestation.android'")
		}
	}

	return reasons
}

func validateMobileCredentialAttestation(c *schema.MobileCredential, validator *schema.StructValidator) {
	a := &c.Attestation

	if a.Mode == "" {
		a.Mode = schema.DefaultMobileCredentialConfiguration.Attestation.Mode
	}

	switch a.Mode {
	case schema.MobileCredentialAttestationModeRequired:
	case schema.MobileCredentialAttestationModePreferred:
		validator.PushWarning(errors.New(errMobileCredentialModePreferred))
	case schema.MobileCredentialAttestationModeNone:
		validator.PushWarning(errors.New(errMobileCredentialModeNone))
	default:
		validator.Push(fmt.Errorf(errFmtMobileCredentialMode, utils.StringJoinOr(validMobileCredentialModes), a.Mode))
	}

	for i := range a.Apple {
		validateMobileCredentialApple(i+1, &a.Apple[i], validator)
	}

	for i := range a.Android {
		validateMobileCredentialAndroid(i+1, &a.Android[i], validator)
	}
}

func validateMobileCredentialApple(n int, identity *schema.MobileCredentialAppleIdentity, validator *schema.StructValidator) {
	if !regexpAppleTeamID.MatchString(identity.TeamID) {
		validator.Push(fmt.Errorf(errFmtMobileCredentialAppleTeamID, n, identity.TeamID))
	}

	if identity.BundleID == "" {
		validator.Push(fmt.Errorf(errFmtMobileCredentialIdentityMissing, "apple", n, "bundle_id"))
	}

	switch identity.Environment {
	case "":
		identity.Environment = "production"
	case "production", "development":
	default:
		validator.Push(fmt.Errorf(errFmtMobileCredentialAppleEnvironment, n, identity.Environment))
	}
}

func validateMobileCredentialAndroid(n int, identity *schema.MobileCredentialAndroidIdentity, validator *schema.StructValidator) {
	if identity.PackageName == "" {
		validator.Push(fmt.Errorf(errFmtMobileCredentialIdentityMissing, "android", n, "package_name"))
	}

	if len(identity.SigningCertificateDigests) == 0 {
		validator.Push(fmt.Errorf(errFmtMobileCredentialAndroidNoDigests, n))

		return
	}

	for i, digest := range identity.SigningCertificateDigests {
		normalized, ok := normalizeMobileCredentialDigest(digest)
		if !ok {
			validator.Push(fmt.Errorf(errFmtMobileCredentialAndroidDigest, n, i+1))

			continue
		}

		identity.SigningCertificateDigests[i] = normalized
	}
}

func normalizeMobileCredentialDigest(digest string) (string, bool) {
	digest = strings.ToLower(strings.TrimSpace(digest))

	if strings.Contains(digest, ":") {
		parts := strings.Split(digest, ":")

		if len(parts) != 32 {
			return "", false
		}

		for _, part := range parts {
			if len(part) != 2 {
				return "", false
			}
		}

		digest = strings.Join(parts, "")
	}

	if len(digest) != 64 {
		return "", false
	}

	if _, err := hex.DecodeString(digest); err != nil {
		return "", false
	}

	return digest, true
}
