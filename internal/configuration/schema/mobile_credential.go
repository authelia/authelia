// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package schema

import (
	"time"
)

const (
	// MobileCredentialAttestationModeRequired requires a valid attestation from a trusted app identity.
	MobileCredentialAttestationModeRequired = "required"

	// MobileCredentialAttestationModePreferred verifies attestation when the device provides it.
	MobileCredentialAttestationModePreferred = "preferred"

	// MobileCredentialAttestationModeNone does not verify attestation.
	MobileCredentialAttestationModeNone = "none"
)

// MobileCredential represents the configuration related to the Authelia mobile credential.
type MobileCredential struct {
	Disable                   bool                        `koanf:"disable" yaml:"disable" toml:"disable" json:"disable" jsonschema:"default=false,title=Disable" jsonschema_description:"Disables the mobile credential second factor method."`
	DisplayName               string                      `koanf:"display_name" yaml:"display_name,omitempty" toml:"display_name,omitempty" json:"display_name,omitempty" jsonschema:"default=Authelia,title=Display Name" jsonschema_description:"The name shown in the app for this server."`
	RegistrationTokenLifespan time.Duration               `koanf:"registration_token_lifespan" yaml:"registration_token_lifespan,omitempty" toml:"registration_token_lifespan,omitempty" json:"registration_token_lifespan,omitempty" jsonschema:"default=5 minutes,title=Registration Token Lifespan" jsonschema_description:"How long the registration QR code remains valid."`
	ChallengeLifespan         time.Duration               `koanf:"challenge_lifespan" yaml:"challenge_lifespan,omitempty" toml:"challenge_lifespan,omitempty" json:"challenge_lifespan,omitempty" jsonschema:"default=2 minutes,title=Challenge Lifespan" jsonschema_description:"How long a sign in challenge remains valid."`
	RegistrationNonceLength   int                         `koanf:"registration_nonce_length" yaml:"registration_nonce_length,omitempty" toml:"registration_nonce_length,omitempty" json:"registration_nonce_length,omitempty" jsonschema:"default=2,minimum=2,maximum=8,title=Registration Nonce Length" jsonschema_description:"The number of characters in the registration number matching prompt. A length of 2 to 4 is numeric and a length of 5 to 8 is alphanumeric."`
	SignInNonceLength         int                         `koanf:"sign_in_nonce_length" yaml:"sign_in_nonce_length" toml:"sign_in_nonce_length" json:"sign_in_nonce_length" jsonschema:"default=2,minimum=0,maximum=8,title=Sign In Nonce Length" jsonschema_description:"The number of characters in the sign in number matching prompt, or 0 to approve without a number. A length of 2 to 4 is numeric and a length of 5 to 8 is alphanumeric."`
	DisablePictures           bool                        `koanf:"disable_pictures" yaml:"disable_pictures" toml:"disable_pictures" json:"disable_pictures" jsonschema:"default=false,title=Disable Pictures" jsonschema_description:"Stops offering the pictures sign in mode, where the user picks the 3 pictures the portal shows in the app. The number mode is always offered."`
	EnableApproveOnly         bool                        `koanf:"enable_approve_only" yaml:"enable_approve_only" toml:"enable_approve_only" json:"enable_approve_only" jsonschema:"default=false,title=Enable Approve Only" jsonschema_description:"Offers the approve only sign in mode, where the user approves in the app without entering a number or picking pictures. This is not recommended."`
	DisableSignIn             bool                        `koanf:"disable_sign_in" yaml:"disable_sign_in" toml:"disable_sign_in" json:"disable_sign_in" jsonschema:"default=false,title=Disable Sign In" jsonschema_description:"Makes the app registration only: users can register, view and remove their devices, but the app is not offered as a second factor method."`
	EnforceReauthentication   bool                        `koanf:"enforce_reauthentication" yaml:"enforce_reauthentication" toml:"enforce_reauthentication" json:"enforce_reauthentication" jsonschema:"default=false,title=Enforce Reauthentication" jsonschema_description:"Requires every approval to be checked with biometrics or the device passcode, refusing approvals with a tap. This is only enforced when the attestation mode is required."`
	EnforceBiometrics         bool                        `koanf:"enforce_biometrics" yaml:"enforce_biometrics" toml:"enforce_biometrics" json:"enforce_biometrics" jsonschema:"default=false,title=Enforce Biometrics" jsonschema_description:"Requires every approval to be checked with a strong biometric. Implies enforce_reauthentication. This is only enforced when the attestation mode is required."`
	Attestation               MobileCredentialAttestation `koanf:"attestation" yaml:"attestation,omitempty" toml:"attestation,omitempty" json:"attestation,omitempty" jsonschema:"title=Attestation" jsonschema_description:"Device attestation settings."`
}

// MobileCredentialAttestation represents the attestation configuration of the mobile credential.
type MobileCredentialAttestation struct {
	Mode    string                            `koanf:"mode" yaml:"mode,omitempty" toml:"mode,omitempty" json:"mode,omitempty" jsonschema:"default=required,enum=required,enum=preferred,enum=none,title=Mode" jsonschema_description:"The attestation mode."`
	Apple   []MobileCredentialAppleIdentity   `koanf:"apple" yaml:"apple,omitempty" toml:"apple,omitempty" json:"apple,omitempty" jsonschema:"title=Apple" jsonschema_description:"The trusted Apple app identities."`
	Android []MobileCredentialAndroidIdentity `koanf:"android" yaml:"android,omitempty" toml:"android,omitempty" json:"android,omitempty" jsonschema:"title=Android" jsonschema_description:"The trusted Android app identities."`
}

// HasIdentities returns true if any trusted app identity is configured.
func (a MobileCredentialAttestation) HasIdentities() bool {
	return len(a.Apple) != 0 || len(a.Android) != 0
}

// MobileCredentialAppleIdentity represents a trusted Apple app identity.
type MobileCredentialAppleIdentity struct {
	TeamID      string `koanf:"team_id" yaml:"team_id" toml:"team_id" json:"team_id" jsonschema:"title=Team ID" jsonschema_description:"The Apple developer team identifier."`
	BundleID    string `koanf:"bundle_id" yaml:"bundle_id" toml:"bundle_id" json:"bundle_id" jsonschema:"title=Bundle ID" jsonschema_description:"The app bundle identifier."`
	Environment string `koanf:"environment" yaml:"environment,omitempty" toml:"environment,omitempty" json:"environment,omitempty" jsonschema:"default=production,enum=production,enum=development,title=Environment" jsonschema_description:"The App Attest environment."`
}

// MobileCredentialAndroidIdentity represents a trusted Android app identity.
type MobileCredentialAndroidIdentity struct {
	PackageName               string   `koanf:"package_name" yaml:"package_name" toml:"package_name" json:"package_name" jsonschema:"title=Package Name" jsonschema_description:"The Android package name."`
	SigningCertificateDigests []string `koanf:"signing_certificate_digests" yaml:"signing_certificate_digests" toml:"signing_certificate_digests" json:"signing_certificate_digests" jsonschema:"title=Signing Certificate Digests" jsonschema_description:"The SHA-256 digests of the trusted signing certificates."`
}

// DefaultMobileCredentialConfiguration describes the default values for the mobile credential.
var DefaultMobileCredentialConfiguration = MobileCredential{
	DisplayName:               "Authelia",
	RegistrationTokenLifespan: 5 * time.Minute,
	ChallengeLifespan:         2 * time.Minute,
	RegistrationNonceLength:   2,
	SignInNonceLength:         2,
	Attestation: MobileCredentialAttestation{
		Mode: MobileCredentialAttestationModeRequired,
	},
}
