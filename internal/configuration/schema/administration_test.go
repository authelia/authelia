// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package schema

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAdministrationIsUserManagementEnabled(t *testing.T) {
	testCases := []struct {
		Name                 string
		Enabled              bool
		EnableUserManagement bool
		Expected             bool
	}{
		{Name: "ShouldBeDisabledByDefault"},
		{Name: "ShouldBeDisabledWithAdministrationOnly", Enabled: true},
		{Name: "ShouldBeDisabledWithUserManagementOnly", EnableUserManagement: true},
		{Name: "ShouldBeEnabledWithBoth", Enabled: true, EnableUserManagement: true, Expected: true},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			administration := Administration{Enabled: tc.Enabled, EnableUserManagement: tc.EnableUserManagement}

			assert.Equal(t, tc.Expected, administration.IsUserManagementEnabled())
		})
	}
}
