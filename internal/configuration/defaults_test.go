// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package configuration

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestDefaults(t *testing.T) {
	testCases := []struct {
		Name     string
		key      string
		present  bool
		expected any
	}{
		{
			Name:     "ShouldRequireSecondFactorForAdministrationElevatedSession",
			key:      "administration.elevated_session.require_second_factor",
			present:  true,
			expected: true,
		},
		{
			Name:     "ShouldDefaultAdministrationElevatedSessionCharacters",
			key:      "administration.elevated_session.characters",
			present:  true,
			expected: 8,
		},
		{
			Name:     "ShouldDefaultIdentityValidationElevatedSessionCharacters",
			key:      "identity_validation.elevated_session.characters",
			present:  true,
			expected: 8,
		},
		{
			Name:    "ShouldNotDefaultAdministrationElevatedSessionRequireReauthentication",
			key:     "administration.elevated_session.require_reauthentication",
			present: false,
		},
		{
			Name:    "ShouldNotDefaultAdministrationElevatedSessionReauthenticationLifespan",
			key:     "administration.elevated_session.reauthentication_lifespan",
			present: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			value, ok := Defaults()[tc.key]

			assert.Equal(t, tc.present, ok)
			assert.Equal(t, tc.expected, value)
		})
	}
}

func TestShouldEnableAllServerEndpointRateLimitsByDefault(t *testing.T) {
	rt := reflect.TypeFor[schema.ServerEndpointRateLimits]()

	for i := range rt.NumField() {
		name := rt.Field(i).Tag.Get("koanf")

		t.Run(name, func(t *testing.T) {
			assert.Equal(t, true, defaults["server.endpoints.rate_limits."+name+".enable"])
		})
	}
}
