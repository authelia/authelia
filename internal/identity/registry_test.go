// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"authelia.com/client/oauth2"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestNewProvidersShouldBuildEachType(t *testing.T) {
	providers, err := NewProviders(&schema.AuthenticationBackendIdentityProviders{
		Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
			"example": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: ProviderTypeOpenIDConnect, Name: "Example", Issuer: "https://op.example.com", ClientID: "client", ResponseMode: ResponseModeFormPost, AuthenticationMethodsReference: schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Trust: true}}},
			"discord": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: ProviderTypeDiscord, Name: "Discord", ClientID: "123", ClientSecret: "secret"}},
			"untyped": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Untyped", Issuer: "https://untyped.example.com", ClientID: "client"}},
		},
	}, nil, nil, nil)

	require.NoError(t, err)
	require.NotNil(t, providers)
	require.Len(t, providers.All(), 3)

	assert.Equal(t, []string{"discord", "example", "untyped"}, []string{providers.All()[0].ID(), providers.All()[1].ID(), providers.All()[2].ID()})

	example, ok := providers.Get("example")
	require.True(t, ok)
	require.IsType(t, &OpenIDConnectProvider{}, example)

	assert.Equal(t, "Example", example.Name())
	assert.Equal(t, ProviderTypeOpenIDConnect, example.Type())
	assert.Equal(t, "https://op.example.com", example.Issuer())
	assert.Equal(t, ResponseModeFormPost, example.ResponseMode())
	assert.Equal(t, []string{"pwd", "otp"}, example.AuthenticationMethodsReference([]string{"pwd", "otp"}))

	discord, ok := providers.Get("discord")
	require.True(t, ok)
	require.IsType(t, &DiscordProvider{}, discord)

	assert.Equal(t, "Discord", discord.Name())
	assert.Equal(t, ProviderTypeDiscord, discord.Type())
	assert.Equal(t, "https://discord.com", discord.Issuer())
	assert.Equal(t, ResponseModeQuery, discord.ResponseMode())
	assert.Equal(t, []string{"pwd", "kba"}, discord.AuthenticationMethodsReference(nil), "without default values a provider which asserts nothing adopts the values of a password sign in")
	assert.Equal(t, []string{"pwd", "kba"}, discord.AuthenticationMethodsReference([]string{"otp"}), "a provider which asserts nothing never adopts asserted values")

	untyped, ok := providers.Get("untyped")
	require.True(t, ok)
	assert.IsType(t, &OpenIDConnectProvider{}, untyped, "a provider without a type is an OpenID Connect 1.0 Provider")
	assert.Equal(t, ResponseModeQuery, untyped.ResponseMode())

	_, ok = providers.Get("missing")
	assert.False(t, ok)
}

func TestProvidersShouldHandleNil(t *testing.T) {
	var providers *Providers

	for _, config := range []*schema.AuthenticationBackendIdentityProviders{nil, {}} {
		built, err := NewProviders(config, nil, nil, nil)

		assert.NoError(t, err)
		assert.Nil(t, built)
	}

	assert.Nil(t, providers.All())

	provider, ok := providers.Get("example")

	assert.Nil(t, provider)
	assert.False(t, ok)
}

func TestProvidersLogoURI(t *testing.T) {
	testCases := []struct {
		Name     string
		Type     string
		Issuer   string
		LogoURI  string
		Expected string
	}{
		{"ShouldCarryTheLogoURIOfAnOpenIDConnectProvider", ProviderTypeOpenIDConnect, "https://op.example.com", "https://cdn.example.com/op.png", "https://cdn.example.com/op.png"},
		{"ShouldCarryTheLogoURIOfADiscordProvider", ProviderTypeDiscord, "", "https://cdn.example.com/discord.png", "https://cdn.example.com/discord.png"},
		{"ShouldCarryTheLogoURIOfAGitHubProvider", ProviderTypeGitHub, "", "https://cdn.example.com/github.png", "https://cdn.example.com/github.png"},
		{"ShouldCarryTheLogoURIOfAPlexProvider", ProviderTypePlex, "", "data:image/svg+xml;base64,PHN2Zy8+", "data:image/svg+xml;base64,PHN2Zy8+"},
		{"ShouldBeEmptyWhenItIsNotConfigured", ProviderTypeGitHub, "", "", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			client := schema.AuthenticationBackendIdentityProvidersClient{
				OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: tc.Type, Name: "Provider", Issuer: tc.Issuer, ClientID: "abc", ClientSecret: "secret", LogoURI: tc.LogoURI},
			}

			if tc.Type == ProviderTypePlex {
				client = schema.AuthenticationBackendIdentityProvidersClient{Plex: &schema.AuthenticationBackendIdentityProvidersClientPlex{Name: "Provider", ClientID: "abc", LogoURI: tc.LogoURI}}
			}

			providers, err := NewProviders(&schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{"provider": client}}, nil, nil, nil)
			require.NoError(t, err)

			provider, ok := providers.Get("provider")

			require.True(t, ok)
			assert.Equal(t, tc.Expected, provider.LogoURI())
		})
	}
}

func TestNewProvidersShouldRaiseErrorOnAnUnusableProvider(t *testing.T) {
	providers, err := NewProviders(&schema.AuthenticationBackendIdentityProviders{
		Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
			"example": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: ProviderTypeOpenIDConnect, Issuer: "http://op.example.com", ClientID: "client"}},
		},
	}, nil, nil, nil)

	assert.Nil(t, providers)
	require.ErrorIs(t, err, oauth2.ErrConfigInvalid)
	assert.ErrorContains(t, err, "error configuring provider 'example': ")
}

func TestNewProvidersShouldRaiseErrorWithoutProviderOptions(t *testing.T) {
	providers, err := NewProviders(&schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{"example": {}}}, nil, nil, nil)

	assert.Nil(t, providers)
	assert.EqualError(t, err, "error configuring provider 'example': no provider options are configured")
}
