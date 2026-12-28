// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"authelia.com/client/oauth2"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestProvidersPreload(t *testing.T) {
	working, broken := newTestOpenIDConnectServer(t), newTestOpenIDConnectServer(t)

	broken.metadata = map[string]any{"issuer": "https://another.example.com"}

	discord, err := newDiscordProvider("discord", &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Discord", ClientID: "123", ClientSecret: "secret"}, providerOptions{})
	require.NoError(t, err)

	mapped := newClaimsMappedProvider(newTestOpenIDConnectProvider(t, working.Server, working.config()), map[string]string{"name": `"mapped"`})
	other := newTestOpenIDConnectProvider(t, broken.Server, broken.config())
	other.id = "broken"

	providers := NewProvidersWith(mapped, other, discord)

	require.True(t, providers.PreloadEnabled())

	actual := map[string]error{}

	providers.Preload(t.Context(), func(provider Provider, err error) { actual[provider.ID()] = err })

	require.Len(t, actual, 2)
	assert.NoError(t, actual["example"])
	assert.ErrorIs(t, actual["broken"], oauth2.ErrDiscoveryFailed)

	assert.Equal(t, 1, working.count("/.well-known/openid-configuration"))
	assert.Equal(t, 1, working.count("/jwks.json"))

	_, completion := working.authorize(t, mapped)

	_, err = mapped.Complete(t.Context(), completion)
	require.NoError(t, err)

	assert.Equal(t, 1, working.count("/.well-known/openid-configuration"))
	assert.Equal(t, 1, working.count("/jwks.json"))
}

func TestProvidersPreloadShouldNotPreventALaterSignIn(t *testing.T) {
	server := newTestOpenIDConnectServer(t)
	provider := newTestOpenIDConnectProvider(t, server.Server, server.config())

	ctx, cancel := context.WithCancel(t.Context())

	cancel()

	var actual error

	NewProvidersWith(provider).Preload(ctx, func(_ Provider, err error) { actual = err })

	require.ErrorIs(t, actual, context.Canceled)

	_, completion := server.authorize(t, provider)

	_, err := provider.Complete(t.Context(), completion)
	require.NoError(t, err)
}

func TestProvidersPreloadEnabled(t *testing.T) {
	discord, err := newDiscordProvider("discord", &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Discord", ClientID: "123", ClientSecret: "secret"}, providerOptions{})
	require.NoError(t, err)

	testCases := []struct {
		name     string
		have     *Providers
		expected bool
	}{
		{"ShouldHandleNil", nil, false},
		{"ShouldNotEnableWithoutMetadata", NewProvidersWith(discord), false},
		{"ShouldEnableForOpenIDConnect", NewProvidersWith(discord, &OpenIDConnectProvider{id: "example"}), true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.have.PreloadEnabled())
		})
	}
}
