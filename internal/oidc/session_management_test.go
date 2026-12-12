// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc"
)

type testUserAgentStateContext struct {
	context.Context

	state string
	ok    bool
}

func (c *testUserAgentStateContext) GetUserAgentState() (state string, ok bool) {
	return c.state, c.ok
}

func TestSessionStateStrategy_GetUserAgentState(t *testing.T) {
	testCases := []struct {
		name          string
		ctx           context.Context
		expected      string
		expectedState bool
	}{
		{"ShouldReturnState", &testUserAgentStateContext{context.Background(), "abc", true}, "abc", true},
		{"ShouldReturnNoState", &testUserAgentStateContext{context.Background(), "", false}, "", false},
		{"ShouldReturnNoStateForOtherContext", context.Background(), "", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			state, ok := (&oidc.SessionStateStrategy{}).GetUserAgentState(tc.ctx, oauthelia2.NewAuthorizeRequest())

			assert.Equal(t, tc.expected, state)
			assert.Equal(t, tc.expectedState, ok)
		})
	}
}

func TestOpenIDConnectProviderMetadataSessionManagement(t *testing.T) {
	testCases := []struct {
		name     string
		enabled  bool
		expected string
	}{
		{"ShouldAdvertiseWhenEnabled", true, "https://example.com/api/oidc/check-session"},
		{"ShouldNotAdvertiseWhenDisabled", false, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newDiscoveryTestProvider(t, func(config *schema.IdentityProvidersOpenIDConnect) {
				config.SessionManagement.Enabled = tc.enabled
			})

			metadata, err := provider.NewOpenIDConnectProviderMetadata(context.Background())
			require.NoError(t, err)

			data, err := json.Marshal(metadata)
			require.NoError(t, err)

			actual := map[string]any{}

			require.NoError(t, json.Unmarshal(data, &actual))

			if tc.expected == "" {
				assert.NotContains(t, actual, "check_session_iframe")
			} else {
				assert.Equal(t, tc.expected, actual["check_session_iframe"])
			}
		})
	}
}

func TestConfig_GetSessionStateStrategy(t *testing.T) {
	assert.Nil(t, (&oidc.Config{}).GetSessionStateStrategy(context.Background()))
	assert.NotNil(t, (&oidc.Config{SessionManagementEnabled: true}).GetSessionStateStrategy(context.Background()))
}
