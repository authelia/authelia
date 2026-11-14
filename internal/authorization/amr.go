// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authorization

import "github.com/authelia/authelia/v4/internal/utils"

// NewAuthenticationMethodsReferencesFromClaim translate AMR claim arrays into a struct.
//
//nolint:gocyclo // This function is entirely clear even with the complexity.
func NewAuthenticationMethodsReferencesFromClaim(claim []string) (amr AuthenticationMethodsReferences) {
	var extras []string

	for _, ref := range claim {
		switch ref {
		case AMRKnowledgeBasedAuthentication:
			amr.KnowledgeBasedAuthentication = true
		case AMRPasswordBasedAuthentication:
			amr.UsernameAndPassword = true
		case AMROneTimePassword:
			amr.TOTP = true
		case AMRShortMessageService:
			amr.Duo = true
		case AMRRecoveryCode:
			amr.RecoveryCode = true
		case AMRProofOfPossession:
			amr.WebAuthn = true
		case AMRHardwareSecuredKey:
			amr.WebAuthn = true
			amr.WebAuthnHardware = true
		case AMRSoftwareSecuredKey:
			amr.WebAuthn = true
			amr.WebAuthnSoftware = true
		case AMRPersonalIdentificationNumber:
			amr.WebAuthnUserVerified = true
		case AMRUserPresence:
			amr.WebAuthnUserPresence = true
		default:
			extras = append(extras, ref)
		}
	}

	for _, extra := range extras {
		switch extra {
		case AMRMultiFactorAuthentication:
			if amr.MultiFactorAuthentication() {
				continue
			}
		case AMRMultiChannelAuthentication:
			if amr.MultiChannelAuthentication() {
				continue
			}
		}

		if utils.IsStringInSlice(extra, amr.Extra) {
			continue
		}

		amr.Extra = append(amr.Extra, extra)
	}

	return amr
}

// AuthenticationMethodsReferences holds AMR information.
type AuthenticationMethodsReferences struct {
	KnowledgeBasedAuthentication bool
	UsernameAndPassword          bool
	TOTP                         bool
	Duo                          bool
	WebAuthn                     bool
	WebAuthnHardware             bool
	WebAuthnSoftware             bool
	WebAuthnUserPresence         bool
	WebAuthnUserVerified         bool
	RecoveryCode                 bool
	App                          bool
	AppHardware                  bool
	AppUserVerified              bool

	FederatedIdentity bool

	Extra []string
}

// Merge returns the union of this AuthenticationMethodsReferences and another. Every boolean value is the logical OR
// of the two values, and the Extra values of both are appended in order provided they are not already present.
//
//nolint:gocyclo // Each boolean is merged with a single logical OR so the function is simple to understand.
func (r AuthenticationMethodsReferences) Merge(other AuthenticationMethodsReferences) (merged AuthenticationMethodsReferences) {
	merged = AuthenticationMethodsReferences{
		KnowledgeBasedAuthentication: r.KnowledgeBasedAuthentication || other.KnowledgeBasedAuthentication,
		UsernameAndPassword:          r.UsernameAndPassword || other.UsernameAndPassword,
		TOTP:                         r.TOTP || other.TOTP,
		Duo:                          r.Duo || other.Duo,
		WebAuthn:                     r.WebAuthn || other.WebAuthn,
		WebAuthnHardware:             r.WebAuthnHardware || other.WebAuthnHardware,
		WebAuthnSoftware:             r.WebAuthnSoftware || other.WebAuthnSoftware,
		WebAuthnUserPresence:         r.WebAuthnUserPresence || other.WebAuthnUserPresence,
		WebAuthnUserVerified:         r.WebAuthnUserVerified || other.WebAuthnUserVerified,
		RecoveryCode:                 r.RecoveryCode || other.RecoveryCode,
		App:                          r.App || other.App,
		AppHardware:                  r.AppHardware || other.AppHardware,
		AppUserVerified:              r.AppUserVerified || other.AppUserVerified,
		FederatedIdentity:            r.FederatedIdentity || other.FederatedIdentity,
	}

	for _, extra := range r.Extra {
		if utils.IsStringInSlice(extra, merged.Extra) {
			continue
		}

		merged.Extra = append(merged.Extra, extra)
	}

	for _, extra := range other.Extra {
		if utils.IsStringInSlice(extra, merged.Extra) {
			continue
		}

		merged.Extra = append(merged.Extra, extra)
	}

	return merged
}

// FactorKnowledge returns true if a "something you know" factor of authentication was used.
func (r AuthenticationMethodsReferences) FactorKnowledge() bool {
	return r.UsernameAndPassword || r.KnowledgeBasedAuthentication
}

// FactorPossession returns true if a "something you have" factor of authentication was used.
func (r AuthenticationMethodsReferences) FactorPossession() bool {
	return r.TOTP || r.Duo || r.WebAuthn || r.WebAuthnHardware || r.WebAuthnSoftware || r.RecoveryCode || r.App
}

// MultiFactorAuthentication returns true if multiple factors were used.
func (r AuthenticationMethodsReferences) MultiFactorAuthentication() bool {
	return r.FactorKnowledge() && r.FactorPossession()
}

// ChannelBrowser returns true if a browser was used to authenticate.
func (r AuthenticationMethodsReferences) ChannelBrowser() bool {
	return r.UsernameAndPassword || r.TOTP || r.WebAuthn || r.WebAuthnHardware || r.WebAuthnSoftware || r.RecoveryCode
}

// ChannelService returns true if a non-browser service was used to authenticate.
func (r AuthenticationMethodsReferences) ChannelService() bool {
	return r.Duo || r.App
}

// MultiChannelAuthentication returns true if the user used more than one channel to authenticate.
func (r AuthenticationMethodsReferences) MultiChannelAuthentication() bool {
	return r.ChannelBrowser() && r.ChannelService()
}

// MarshalRFC8176 returns the AMR claim slice of strings in the RFC8176 format.
// https://datatracker.ietf.org/doc/html/rfc8176
//
//nolint:gocyclo // The function is simple to understand.
func (r AuthenticationMethodsReferences) MarshalRFC8176() []string {
	var amr []string

	if r.UsernameAndPassword {
		amr = append(amr, AMRPasswordBasedAuthentication)
	}

	if r.KnowledgeBasedAuthentication {
		amr = append(amr, AMRKnowledgeBasedAuthentication)
	}

	if r.TOTP {
		amr = append(amr, AMROneTimePassword)
	}

	if r.Duo {
		amr = append(amr, AMRShortMessageService)
	}

	if r.WebAuthn || r.WebAuthnHardware || r.WebAuthnSoftware || r.App {
		amr = append(amr, AMRProofOfPossession)
	}

	if r.WebAuthnHardware || (r.App && r.AppHardware) {
		amr = append(amr, AMRHardwareSecuredKey)
	}

	if r.WebAuthnSoftware || (r.App && !r.AppHardware) {
		amr = append(amr, AMRSoftwareSecuredKey)
	}

	if r.WebAuthnUserPresence || (r.App && r.AppUserVerified) {
		amr = append(amr, AMRUserPresence)
	}

	if r.WebAuthnUserVerified {
		amr = append(amr, AMRPersonalIdentificationNumber)
	}

	if r.RecoveryCode {
		amr = append(amr, AMRRecoveryCode)
	}

	if r.MultiFactorAuthentication() {
		amr = append(amr, AMRMultiFactorAuthentication)
	}

	if r.MultiChannelAuthentication() {
		amr = append(amr, AMRMultiChannelAuthentication)
	}

	for _, extra := range r.Extra {
		if utils.IsStringInSlice(extra, amr) {
			continue
		}

		amr = append(amr, extra)
	}

	return amr
}
