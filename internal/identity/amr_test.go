// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestAuthenticationMethodsReferencePolicy(t *testing.T) {
	testCases := []struct {
		name     string
		config   schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR
		asserted []string
		expected []string
	}{
		{"ShouldAdoptNothingByDefault", schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{}, []string{"pwd", "otp"}, nil},
		{"ShouldAdoptNothingWithoutAnAssertionByDefault", schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{}, nil, nil},
		{"ShouldAdoptTrustedAssertion", schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Trust: true}, []string{"pwd", "otp"}, []string{"pwd", "otp"}},
		{"ShouldAdoptTrustedAssertionOverTheDefault", schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Trust: true, Default: []string{"pwd"}}, []string{"hwk"}, []string{"hwk"}},
		{"ShouldAdoptTheDefaultWithoutAnAssertion", schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Trust: true, Default: []string{"pwd"}}, nil, []string{"pwd"}},
		{"ShouldAdoptTheDefaultWithAnEmptyAssertion", schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Default: []string{"pwd"}}, []string{}, []string{"pwd"}},
		{"ShouldNotAdoptTheDefaultOverAnUntrustedAssertion", schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Default: []string{"pwd"}}, []string{"otp"}, nil},
		{"ShouldAdoptTheOverride", schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Trust: true, Default: []string{"pwd", "otp"}, Override: true}, []string{"hwk"}, []string{"pwd", "otp"}},
		{"ShouldAdoptTheOverrideWithoutTrust", schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Default: []string{"pwd"}, Override: true}, []string{"hwk"}, []string{"pwd"}},
		{"ShouldAdoptTheOverrideWithoutAnAssertion", schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Default: []string{"pwd"}, Override: true}, nil, []string{"pwd"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, newAuthenticationMethodsReferencePolicy(tc.config).resolve(tc.asserted))
		})
	}
}
