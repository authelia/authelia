// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/authelia/authelia/v4/internal/oidc"
)

func TestNewLogoutScope(t *testing.T) {
	none, sessions, everything := oidc.LogoutScope{}, oidc.LogoutScope{Sessions: true}, oidc.LogoutScope{Sessions: true, Tokens: true}

	testCases := []struct {
		name     string
		event    oidc.LogoutEvent
		facts    oidc.LogoutFacts
		expected oidc.LogoutScope
	}{
		{"ShouldRetainTokensWhenUserSignsOutOtherSessions", oidc.LogoutEventUser, oidc.LogoutFacts{}, sessions},
		{"ShouldRevokeTokensWhenUserSignsOutEverywhere", oidc.LogoutEventUser, oidc.LogoutFacts{Everywhere: true}, everything},
		{"ShouldRetainTokensWhenPasswordIsChanged", oidc.LogoutEventPasswordChange, oidc.LogoutFacts{}, sessions},
		{"ShouldRevokeTokensWhenPasswordIsChangedAndUserSignsOutEverywhere", oidc.LogoutEventPasswordChange, oidc.LogoutFacts{Everywhere: true}, everything},
		{"ShouldRetainTokensWhenAdminSignsUserOut", oidc.LogoutEventAdmin, oidc.LogoutFacts{}, sessions},
		{"ShouldRevokeTokensWhenAdminSignsUserOutEverywhere", oidc.LogoutEventAdmin, oidc.LogoutFacts{Everywhere: true}, everything},
		{"ShouldRetainTokensWhenAdminSetsPassword", oidc.LogoutEventAdminPasswordChange, oidc.LogoutFacts{}, sessions},
		{"ShouldRevokeTokensWhenAdminSetsPasswordAndSignsUserOutEverywhere", oidc.LogoutEventAdminPasswordChange, oidc.LogoutFacts{Everywhere: true}, everything},
		{"ShouldRevokeTokensWhenPasswordIsResetWithoutSecondFactor", oidc.LogoutEventPasswordReset, oidc.LogoutFacts{}, everything},
		{"ShouldEndNothingWhenPasswordIsResetWithSecondFactor", oidc.LogoutEventPasswordReset, oidc.LogoutFacts{SecondFactor: true}, none},
		{"ShouldRetainTokensWhenUserIsFirstMissing", oidc.LogoutEventUserMissing, oidc.LogoutFacts{MissingChecks: 1}, sessions},
		{"ShouldRetainTokensWhenUserIsMissingTwice", oidc.LogoutEventUserMissing, oidc.LogoutFacts{MissingChecks: 2}, sessions},
		{"ShouldRevokeTokensWhenUserIsMissingThreeTimes", oidc.LogoutEventUserMissing, oidc.LogoutFacts{MissingChecks: 3}, everything},
		{"ShouldRetainTokensWhenBackendIsSuspect", oidc.LogoutEventUserMissing, oidc.LogoutFacts{MissingChecks: 3, MissingSuspect: true}, sessions},
		{"ShouldLeaveTokensToTheRemovalOfUserDataWhenUserIsDeleted", oidc.LogoutEventUserDeleted, oidc.LogoutFacts{}, sessions},
		{"ShouldEndNothingWhenEventIsUnknown", oidc.LogoutEvent(-1), oidc.LogoutFacts{Everywhere: true}, none},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, oidc.NewLogoutScope(tc.event, tc.facts))
		})
	}
}
