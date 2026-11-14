// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authorization_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/authelia/authelia/v4/internal/authorization"
)

func TestNewAuthenticationMethodsReferencesFromClaim(t *testing.T) {
	testCases := []struct {
		name     string
		have     []string
		expected authorization.AuthenticationMethodsReferences
	}{
		{
			"ShouldHandleWebAuthnSoftware",
			[]string{"pop", "swk", "mca", "mfa", "pwd", "otp"},
			authorization.AuthenticationMethodsReferences{WebAuthn: true, WebAuthnSoftware: true, UsernameAndPassword: true, TOTP: true, Extra: []string{"mca"}},
		},
		{
			"ShouldHandleWebAuthnHardware",
			[]string{"pop", "hwk", "mca", "mfa", "pwd", "sms", "user"},
			authorization.AuthenticationMethodsReferences{WebAuthn: true, WebAuthnHardware: true, UsernameAndPassword: true, Duo: true, WebAuthnUserPresence: true},
		},
		{
			"ShouldHandleWebAuthnHardwareAndKBA",
			[]string{"kba", "pop", "hwk", "mca", "mfa", "pwd", "sms", "user"},
			authorization.AuthenticationMethodsReferences{WebAuthn: true, WebAuthnHardware: true, UsernameAndPassword: true, Duo: true, WebAuthnUserPresence: true, KnowledgeBasedAuthentication: true},
		},
		{
			"ShouldHandleWebAuthnHardwareWithPINAndKBA",
			[]string{"kba", "pop", "hwk", "mca", "mfa", "pwd", "sms", "user", "pin"},
			authorization.AuthenticationMethodsReferences{WebAuthn: true, WebAuthnHardware: true, UsernameAndPassword: true, Duo: true, WebAuthnUserPresence: true, WebAuthnUserVerified: true, KnowledgeBasedAuthentication: true},
		},
		{
			"ShouldHandleRecoveryCodeWithPassword",
			[]string{"pwd", "kba", "rc", "mfa"},
			authorization.AuthenticationMethodsReferences{UsernameAndPassword: true, KnowledgeBasedAuthentication: true, RecoveryCode: true},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := authorization.NewAuthenticationMethodsReferencesFromClaim(tc.have)
			assert.Equal(t, tc.expected, actual)

			out := actual.MarshalRFC8176()

			assert.ElementsMatch(t, tc.have, out)
		})
	}
}

func TestNewAuthenticationMethodsReferencesFromClaimShouldDeduplicateExtra(t *testing.T) {
	testCases := []struct {
		name     string
		have     []string
		expected authorization.AuthenticationMethodsReferences
	}{
		{
			"ShouldDeduplicateUnknownValues",
			[]string{"pwd", "abc", "xyz", "abc"},
			authorization.AuthenticationMethodsReferences{UsernameAndPassword: true, Extra: []string{"abc", "xyz"}},
		},
		{
			"ShouldDeduplicateMultiChannelWhenNotImplied",
			[]string{"mca", "mca"},
			authorization.AuthenticationMethodsReferences{Extra: []string{"mca"}},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, authorization.NewAuthenticationMethodsReferencesFromClaim(tc.have))
		})
	}
}

func TestAuthenticationMethodsReferences(t *testing.T) {
	testCases := []struct {
		name     string
		have     authorization.AuthenticationMethodsReferences
		expected testAMRWant
	}{

		{
			name: "UsernameAndPassword",

			have: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true, KnowledgeBasedAuthentication: true},
			expected: testAMRWant{
				FactorKnowledge:            true,
				FactorPossession:           false,
				MultiFactorAuthentication:  false,
				ChannelBrowser:             true,
				ChannelService:             false,
				MultiChannelAuthentication: false,
				RFC8176:                    []string{"pwd", "kba"},
			},
		},
		{
			name: "TOTP",

			have: authorization.AuthenticationMethodsReferences{TOTP: true},
			expected: testAMRWant{
				FactorKnowledge:            false,
				FactorPossession:           true,
				MultiFactorAuthentication:  false,
				ChannelBrowser:             true,
				ChannelService:             false,
				MultiChannelAuthentication: false,
				RFC8176:                    []string{"otp"},
			},
		},
		{
			name: "WebAuthn",

			have: authorization.AuthenticationMethodsReferences{WebAuthn: true, WebAuthnHardware: true},
			expected: testAMRWant{
				FactorKnowledge:            false,
				FactorPossession:           true,
				MultiFactorAuthentication:  false,
				ChannelBrowser:             true,
				ChannelService:             false,
				MultiChannelAuthentication: false,
				RFC8176:                    []string{"hwk", "pop"},
			},
		},
		{
			name: "WebAuthnSoftware",

			have: authorization.AuthenticationMethodsReferences{WebAuthn: true, WebAuthnSoftware: true},
			expected: testAMRWant{
				FactorKnowledge:            false,
				FactorPossession:           true,
				MultiFactorAuthentication:  false,
				ChannelBrowser:             true,
				ChannelService:             false,
				MultiChannelAuthentication: false,
				RFC8176:                    []string{"swk", "pop"},
			},
		},
		{
			name: "WebAuthnUserPresence",

			have: authorization.AuthenticationMethodsReferences{WebAuthnUserPresence: true},
			expected: testAMRWant{
				FactorKnowledge:            false,
				FactorPossession:           false,
				MultiFactorAuthentication:  false,
				ChannelBrowser:             false,
				ChannelService:             false,
				MultiChannelAuthentication: false,
				RFC8176:                    []string{"user"},
			},
		},
		{
			name: "WebAuthnUserVerified",

			have: authorization.AuthenticationMethodsReferences{WebAuthnUserVerified: true},
			expected: testAMRWant{
				FactorKnowledge:            false,
				FactorPossession:           false,
				MultiFactorAuthentication:  false,
				ChannelBrowser:             false,
				ChannelService:             false,
				MultiChannelAuthentication: false,
				RFC8176:                    []string{"pin"},
			},
		},
		{
			name: "WebAuthnWithUserPresenceAndVerified",

			have: authorization.AuthenticationMethodsReferences{WebAuthn: true, WebAuthnHardware: true, WebAuthnUserVerified: true, WebAuthnUserPresence: true},
			expected: testAMRWant{
				FactorKnowledge:            false,
				FactorPossession:           true,
				MultiFactorAuthentication:  false,
				ChannelBrowser:             true,
				ChannelService:             false,
				MultiChannelAuthentication: false,
				RFC8176:                    []string{"hwk", "pop", "user", "pin"},
			},
		},
		{
			name: "RecoveryCode",

			have: authorization.AuthenticationMethodsReferences{RecoveryCode: true},
			expected: testAMRWant{
				FactorKnowledge:            false,
				FactorPossession:           true,
				MultiFactorAuthentication:  false,
				ChannelBrowser:             true,
				ChannelService:             false,
				MultiChannelAuthentication: false,
				RFC8176:                    []string{"rc"},
			},
		},
		{
			name: "UsernameAndPasswordWithRecoveryCode",

			have: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true, RecoveryCode: true},
			expected: testAMRWant{
				FactorKnowledge:            true,
				FactorPossession:           true,
				MultiFactorAuthentication:  true,
				ChannelBrowser:             true,
				ChannelService:             false,
				MultiChannelAuthentication: false,
				RFC8176:                    []string{"pwd", "rc", "mfa"},
			},
		},
		{
			name: "Duo",

			have: authorization.AuthenticationMethodsReferences{Duo: true},
			expected: testAMRWant{
				FactorKnowledge:            false,
				FactorPossession:           true,
				MultiFactorAuthentication:  false,
				ChannelBrowser:             false,
				ChannelService:             true,
				MultiChannelAuthentication: false,
				RFC8176:                    []string{"sms"},
			},
		},
		{
			name: "DuoWebAuthnTOTP",

			have: authorization.AuthenticationMethodsReferences{Duo: true, WebAuthn: true, WebAuthnHardware: true, TOTP: true},
			expected: testAMRWant{
				FactorKnowledge:            false,
				FactorPossession:           true,
				MultiFactorAuthentication:  false,
				ChannelBrowser:             true,
				ChannelService:             true,
				MultiChannelAuthentication: true,
				RFC8176:                    []string{"sms", "hwk", "pop", "otp", "mca"},
			},
		},
		{
			name: "DuoTOTP",

			have: authorization.AuthenticationMethodsReferences{Duo: true, TOTP: true},
			expected: testAMRWant{
				FactorKnowledge:            false,
				FactorPossession:           true,
				MultiFactorAuthentication:  false,
				ChannelBrowser:             true,
				ChannelService:             true,
				MultiChannelAuthentication: true,
				RFC8176:                    []string{"sms", "otp", "mca"},
			},
		},
		{
			name: "UsernameAndPasswordWithDuo",

			have: authorization.AuthenticationMethodsReferences{Duo: true, UsernameAndPassword: true},
			expected: testAMRWant{
				FactorKnowledge:            true,
				FactorPossession:           true,
				MultiFactorAuthentication:  true,
				ChannelBrowser:             true,
				ChannelService:             true,
				MultiChannelAuthentication: true,
				RFC8176:                    []string{"pwd", "sms", "mfa", "mca"},
			},
		},
		{
			name: "App",

			have: authorization.AuthenticationMethodsReferences{App: true},
			expected: testAMRWant{
				FactorKnowledge:            false,
				FactorPossession:           true,
				MultiFactorAuthentication:  false,
				ChannelBrowser:             false,
				ChannelService:             true,
				MultiChannelAuthentication: false,
				RFC8176:                    []string{"pop", "swk"},
			},
		},
		{
			name: "AppHardwareUserVerified",

			have: authorization.AuthenticationMethodsReferences{App: true, AppHardware: true, AppUserVerified: true},
			expected: testAMRWant{
				FactorKnowledge:            false,
				FactorPossession:           true,
				MultiFactorAuthentication:  false,
				ChannelBrowser:             false,
				ChannelService:             true,
				MultiChannelAuthentication: false,
				RFC8176:                    []string{"pop", "hwk", "user"},
			},
		},
		{
			name: "UsernameAndPasswordWithApp",

			have: authorization.AuthenticationMethodsReferences{App: true, UsernameAndPassword: true},
			expected: testAMRWant{
				FactorKnowledge:            true,
				FactorPossession:           true,
				MultiFactorAuthentication:  true,
				ChannelBrowser:             true,
				ChannelService:             true,
				MultiChannelAuthentication: true,
				RFC8176:                    []string{"pwd", "pop", "swk", "mfa", "mca"},
			},
		},
		{
			name: "AppWithWebAuthn",

			have: authorization.AuthenticationMethodsReferences{App: true, AppHardware: true, AppUserVerified: true, WebAuthn: true, WebAuthnHardware: true, WebAuthnUserPresence: true},
			expected: testAMRWant{
				FactorKnowledge:            false,
				FactorPossession:           true,
				MultiFactorAuthentication:  false,
				ChannelBrowser:             true,
				ChannelService:             true,
				MultiChannelAuthentication: true,
				RFC8176:                    []string{"pop", "hwk", "user", "mca"},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected.FactorKnowledge, tc.have.FactorKnowledge())
			assert.Equal(t, tc.expected.FactorPossession, tc.have.FactorPossession())
			assert.Equal(t, tc.expected.MultiFactorAuthentication, tc.have.MultiFactorAuthentication())
			assert.Equal(t, tc.expected.ChannelBrowser, tc.have.ChannelBrowser())
			assert.Equal(t, tc.expected.ChannelService, tc.have.ChannelService())
			assert.Equal(t, tc.expected.MultiChannelAuthentication, tc.have.MultiChannelAuthentication())

			isRFC8176 := tc.have.MarshalRFC8176()

			for _, amr := range tc.expected.RFC8176 {
				t.Run(fmt.Sprintf("has all wanted/%s", amr), func(t *testing.T) {
					assert.Contains(t, isRFC8176, amr)
				})
			}

			for _, amr := range isRFC8176 {
				t.Run(fmt.Sprintf("only has wanted/%s", amr), func(t *testing.T) {
					assert.Contains(t, tc.expected.RFC8176, amr)
				})
			}
		})
	}
}

func TestAuthenticationMethodsReferences_FederatedIdentity(t *testing.T) {
	testCases := []struct {
		Name     string
		Have     authorization.AuthenticationMethodsReferences
		Expected []string
	}{
		{
			Name:     "ShouldNotMarshalAnyValueForFederatedIdentityAlone",
			Have:     authorization.AuthenticationMethodsReferences{FederatedIdentity: true},
			Expected: nil,
		},
		{
			Name:     "ShouldNotAddAnyValueForFederatedIdentityAlongsideOtherValues",
			Have:     authorization.AuthenticationMethodsReferences{FederatedIdentity: true, UsernameAndPassword: true, TOTP: true},
			Expected: []string{"pwd", "otp", "mfa"},
		},
		{
			Name:     "ShouldNotAddAnyValueForFederatedIdentityAlongsideExtraValues",
			Have:     authorization.AuthenticationMethodsReferences{FederatedIdentity: true, Extra: []string{"face"}},
			Expected: []string{"face"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			without := tc.Have
			without.FederatedIdentity = false

			assert.Equal(t, tc.Expected, tc.Have.MarshalRFC8176())
			assert.Equal(t, without.MarshalRFC8176(), tc.Have.MarshalRFC8176())
		})
	}
}

func TestAuthenticationMethodsReferences_FederatedIdentityPredicates(t *testing.T) {
	have := authorization.AuthenticationMethodsReferences{FederatedIdentity: true}

	assert.False(t, have.FactorKnowledge())
	assert.False(t, have.FactorPossession())
	assert.False(t, have.MultiFactorAuthentication())
	assert.False(t, have.ChannelBrowser())
	assert.False(t, have.ChannelService())
	assert.False(t, have.MultiChannelAuthentication())
	assert.Empty(t, have.MarshalRFC8176())
}

func TestAuthenticationMethodsReferences_Merge(t *testing.T) {
	testCases := []struct {
		Name     string
		Have     authorization.AuthenticationMethodsReferences
		Other    authorization.AuthenticationMethodsReferences
		Expected authorization.AuthenticationMethodsReferences
	}{
		{
			Name:     "ShouldMergeEmptyValues",
			Have:     authorization.AuthenticationMethodsReferences{},
			Other:    authorization.AuthenticationMethodsReferences{},
			Expected: authorization.AuthenticationMethodsReferences{},
		},
		{
			Name:     "ShouldRetainTheOriginalValuesWhenTheOtherIsEmpty",
			Have:     authorization.AuthenticationMethodsReferences{UsernameAndPassword: true, KnowledgeBasedAuthentication: true, Extra: []string{"abc"}},
			Other:    authorization.AuthenticationMethodsReferences{},
			Expected: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true, KnowledgeBasedAuthentication: true, Extra: []string{"abc"}},
		},
		{
			Name:     "ShouldAdoptTheOtherValuesWhenTheOriginalIsEmpty",
			Have:     authorization.AuthenticationMethodsReferences{},
			Other:    authorization.AuthenticationMethodsReferences{TOTP: true, Extra: []string{"abc"}},
			Expected: authorization.AuthenticationMethodsReferences{TOTP: true, Extra: []string{"abc"}},
		},
		{
			Name:     "ShouldPerformALogicalOrOfEveryBooleanValue",
			Have:     authorization.AuthenticationMethodsReferences{UsernameAndPassword: true, WebAuthn: true, WebAuthnSoftware: true, WebAuthnUserPresence: true},
			Other:    authorization.AuthenticationMethodsReferences{KnowledgeBasedAuthentication: true, TOTP: true, Duo: true, WebAuthn: true, WebAuthnHardware: true, WebAuthnUserVerified: true, FederatedIdentity: true},
			Expected: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true, KnowledgeBasedAuthentication: true, TOTP: true, Duo: true, WebAuthn: true, WebAuthnHardware: true, WebAuthnSoftware: true, WebAuthnUserPresence: true, WebAuthnUserVerified: true, FederatedIdentity: true},
		},
		{
			Name:     "ShouldRetainFederatedIdentityFromTheOriginal",
			Have:     authorization.AuthenticationMethodsReferences{FederatedIdentity: true},
			Other:    authorization.AuthenticationMethodsReferences{UsernameAndPassword: true, TOTP: true},
			Expected: authorization.AuthenticationMethodsReferences{FederatedIdentity: true, UsernameAndPassword: true, TOTP: true},
		},
		{
			Name:     "ShouldNotDuplicateExtraValues",
			Have:     authorization.AuthenticationMethodsReferences{Extra: []string{"abc", "123"}},
			Other:    authorization.AuthenticationMethodsReferences{Extra: []string{"123", "xyz"}},
			Expected: authorization.AuthenticationMethodsReferences{Extra: []string{"abc", "123", "xyz"}},
		},
		{
			Name:     "ShouldNotDuplicateExtraValuesWithinTheSameValue",
			Have:     authorization.AuthenticationMethodsReferences{Extra: []string{"abc", "abc"}},
			Other:    authorization.AuthenticationMethodsReferences{Extra: []string{"abc"}},
			Expected: authorization.AuthenticationMethodsReferences{Extra: []string{"abc"}},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, tc.Have.Merge(tc.Other))
		})
	}
}

func TestAuthenticationMethodsReferencesShouldNotDuplicateAppValues(t *testing.T) {
	testCases := []struct {
		name     string
		have     authorization.AuthenticationMethodsReferences
		expected []string
	}{
		{
			"ShouldEmitSoftwareKey",
			authorization.AuthenticationMethodsReferences{UsernameAndPassword: true, App: true},
			[]string{"pwd", "pop", "swk", "mfa", "mca"},
		},
		{
			"ShouldEmitHardwareKeyAndUser",
			authorization.AuthenticationMethodsReferences{UsernameAndPassword: true, App: true, AppHardware: true, AppUserVerified: true},
			[]string{"pwd", "pop", "hwk", "user", "mfa", "mca"},
		},
		{
			"ShouldNotDuplicateWithWebAuthn",
			authorization.AuthenticationMethodsReferences{App: true, AppHardware: true, AppUserVerified: true, WebAuthn: true, WebAuthnHardware: true, WebAuthnUserPresence: true},
			[]string{"pop", "hwk", "user", "mca"},
		},
		{
			"ShouldEmitBothKeyTypes",
			authorization.AuthenticationMethodsReferences{App: true, WebAuthn: true, WebAuthnHardware: true},
			[]string{"pop", "hwk", "swk", "mca"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.ElementsMatch(t, tc.expected, tc.have.MarshalRFC8176())
		})
	}
}

type testAMRWant struct {
	FactorKnowledge, FactorPossession, MultiFactorAuthentication bool
	ChannelBrowser, ChannelService, MultiChannelAuthentication   bool

	RFC8176 []string
}
