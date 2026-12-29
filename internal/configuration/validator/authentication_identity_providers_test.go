// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/utils"
)

func TestValidateAuthenticationBackendIdentityProviders(t *testing.T) {
	testCases := []struct {
		name     string
		have     *schema.AuthenticationBackendIdentityProviders
		expected *schema.AuthenticationBackendIdentityProviders
		errors   []string
	}{
		{
			name: "ShouldValidateMinimalProviderAndApplyDefaults",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret"}},
				},
			},
			expected: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
						Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret",
						Scopes:                  []string{"openid", "profile", "email"},
						Type:                    "openid_connect",
						ResponseType:            "code",
						ResponseMode:            "query",
						TokenEndpointAuthMethod: "client_secret_basic",
						PKCE:                    schema.AuthenticationBackendIdentityProvidersClientOAuth2PKCE{ChallengeMethod: "S256"},
						AuthorizationParameters: map[string]string{"prompt": "login"},
					}},
				},
			},
		},
		{
			name: "ShouldDefaultIDTokenSigningAlgWhenDiscoveryIsDisabled",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
						Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret",
						Discovery:           schema.AuthenticationBackendIdentityProvidersClientOAuth2Discovery{Disable: true},
						AllowUndeclaredPKCE: true,
						Endpoints: schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{ //nolint:gosec // Test URLs.
							Authorization: "https://accounts.google.com/authorize",
							Token:         "https://accounts.google.com/token",
							JSONWebKeys:   "https://accounts.google.com/jwks.json",
						},
					}},
				},
			},
			expected: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
						Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret",
						Scopes:                   []string{"openid", "profile", "email"},
						Type:                     "openid_connect",
						ResponseType:             "code",
						ResponseMode:             "query",
						TokenEndpointAuthMethod:  "client_secret_basic",
						IDTokenSignedResponseAlg: "RS256",
						PKCE:                     schema.AuthenticationBackendIdentityProvidersClientOAuth2PKCE{ChallengeMethod: "S256"},
						AuthorizationParameters:  map[string]string{"prompt": "login"},
						Discovery:                schema.AuthenticationBackendIdentityProvidersClientOAuth2Discovery{Disable: true},
						AllowUndeclaredPKCE:      true,
						Endpoints: schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{ //nolint:gosec // Test URLs.
							Authorization: "https://accounts.google.com/authorize",
							Token:         "https://accounts.google.com/token",
							JSONWebKeys:   "https://accounts.google.com/jwks.json",
						},
					}},
				},
			},
		},
		{
			name: "ShouldForceOpenIDScope",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", Scopes: []string{"email"}}},
				},
			},
			expected: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
						Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret",
						Scopes:                  []string{"openid", "email"},
						Type:                    "openid_connect",
						ResponseType:            "code",
						ResponseMode:            "query",
						TokenEndpointAuthMethod: "client_secret_basic",
						PKCE:                    schema.AuthenticationBackendIdentityProvidersClientOAuth2PKCE{ChallengeMethod: "S256"},
						AuthorizationParameters: map[string]string{"prompt": "login"},
					}},
				},
			},
		},
		{
			name: "ShouldRaiseErrorOnInvalidID",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"Google!": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'Google!': the key must match the pattern '^[a-z0-9][a-z0-9_-]{0,31}$'"},
		},
		{
			name: "ShouldAllowOneDiscordAndPlexProviderAndOpenIDConnectProvidersWithDifferentIssuers",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google":  {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret"}},
					"example": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Example", Issuer: "https://id.example.com", ClientID: "abc", ClientSecret: "secret"}},
					"discord": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "discord", Name: "Discord", ClientID: "123", ClientSecret: "secret"}},
					"plex":    {Plex: &schema.AuthenticationBackendIdentityProvidersClientPlex{Name: "Plex", ClientID: "authelia-client"}},
				},
			},
		},
		{
			name: "ShouldRaiseErrorOnMultipleDiscordProviders",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"discord":  {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "discord", Name: "Discord", ClientID: "123", ClientSecret: "secret"}},
					"discord2": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "discord", Name: "Discord 2", ClientID: "456", ClientSecret: "secret"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: only one client may be for the provider 'discord' but it's configured for the clients 'discord' and 'discord2'"},
		},
		{
			name: "ShouldRaiseErrorOnMultiplePlexProviders",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"plex":  {Plex: &schema.AuthenticationBackendIdentityProvidersClientPlex{Name: "Plex", ClientID: "a"}},
					"plex2": {Plex: &schema.AuthenticationBackendIdentityProvidersClientPlex{Name: "Plex 2", ClientID: "b"}},
					"plex3": {Plex: &schema.AuthenticationBackendIdentityProvidersClientPlex{Name: "Plex 3", ClientID: "c"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: only one client may be for the provider 'plex' but it's configured for the clients 'plex', 'plex2', and 'plex3'"},
		},
		{
			name: "ShouldRaiseErrorOnMultipleGitHubProviders",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"github":  {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "github", Name: "GitHub", ClientID: "a", ClientSecret: "secret"}},
					"github2": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "github", Name: "GitHub 2", ClientID: "b", ClientSecret: "secret"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: only one client may be for the provider 'github' but it's configured for the clients 'github' and 'github2'"},
		},
		{
			name: "ShouldRaiseErrorOnDuplicateOpenIDConnectIssuer",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google":  {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret"}},
					"example": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Example", Issuer: "https://id.example.com", ClientID: "abc", ClientSecret: "secret"}},
					"google2": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "openid_connect", Name: "Google 2", Issuer: "https://accounts.google.com", ClientID: "def", ClientSecret: "secret"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: option 'issuer' must be unique for 'openid_connect' clients but 'https://accounts.google.com' is configured for the clients 'google' and 'google2'"},
		},
		{
			name: "ShouldAcceptAnHTTPSLogoURI",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", LogoURI: "https://cdn.example.com/logo.png"}},
				},
			},
		},
		{
			name: "ShouldAcceptAnImageDataLogoURI",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", LogoURI: "data:image/svg+xml;base64,PHN2Zy8+"}},
				},
			},
		},
		{
			name: "ShouldAcceptAnImageDataLogoURIWithoutBase64",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", LogoURI: "data:image/svg+xml,%3Csvg%2F%3E"}},
				},
			},
		},
		{
			name: "ShouldAcceptAnImageDataLogoURIWithParameters",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", LogoURI: "data:image/svg+xml;charset=utf-8,%3Csvg%2F%3E"}},
				},
			},
		},
		{
			name: "ShouldAcceptAnImageDataLogoURIWithVendorSubtype",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", LogoURI: "data:image/vnd.microsoft.icon;base64,AAAB"}},
				},
			},
		},
		{
			name: "ShouldAcceptAnImageDataLogoURIRegardlessOfCase",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", LogoURI: "DATA:Image/PNG;base64,iVBORw0KGgo="}},
				},
			},
		},
		{
			name: "ShouldRaiseErrorOnInsecureLogoURI",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", LogoURI: "http://cdn.example.com/logo.png"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'logo_uri' must have the 'https' scheme or be a 'data' URI with an image media type but it's configured as 'http://cdn.example.com/logo.png'"},
		},
		{
			name: "ShouldRaiseErrorOnRelativeLogoURI",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", LogoURI: "/logo.png"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'logo_uri' must have the 'https' scheme or be a 'data' URI with an image media type but it's configured as '/logo.png'"},
		},
		{
			name: "ShouldRaiseErrorOnNonImageDataLogoURI",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", LogoURI: "data:text/html;base64,PGgxLz4="}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'logo_uri' must have the 'https' scheme or be a 'data' URI with an image media type but it's configured as 'data:text/html;base64,PGgxLz4='"},
		},
		{
			name: "ShouldRaiseErrorOnImageDataLogoURIWithoutData",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", LogoURI: "data:image/png"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'logo_uri' must have the 'https' scheme or be a 'data' URI with an image media type but it's configured as 'data:image/png'"},
		},
		{
			name: "ShouldRaiseErrorOnImageDataLogoURIWithoutComma",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", LogoURI: "data:image/png;base64"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'logo_uri' must have the 'https' scheme or be a 'data' URI with an image media type but it's configured as 'data:image/png;base64'"},
		},
		{
			name: "ShouldRaiseErrorOnImageDataLogoURIWithoutSubtype",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", LogoURI: "data:image/;base64,AAAB"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'logo_uri' must have the 'https' scheme or be a 'data' URI with an image media type but it's configured as 'data:image/;base64,AAAB'"},
		},
		{
			name: "ShouldRaiseErrorOnUnparsableLogoURI",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", LogoURI: "https://cdn.example.com/\x7f"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'logo_uri' must be a valid URL but it could not be parsed: parse \"https://cdn.example.com/\\x7f\": net/url: invalid control character in URL"},
		},
		{
			name: "ShouldAcceptALogoURIOnABuiltInProvider",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"discord": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "discord", Name: "Discord", ClientID: "abc", ClientSecret: "secret", LogoURI: "https://cdn.example.com/logo.png"}},
				},
			},
		},
		{
			name: "ShouldRaiseErrorOnInsecureIssuer",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "http://accounts.google.com", ClientID: "abc", ClientSecret: "secret"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'issuer' must have the 'https' scheme but it's configured as 'http'"},
		},
		{
			name: "ShouldRaiseErrorOnInsecureEndpoints",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
						Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret",
						Endpoints: schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{ //nolint:gosec // Test URLs.
							Authorization: "http://accounts.google.com/authorize",
							Token:         "http://accounts.google.com/token",
							UserInfo:      "http://accounts.google.com/userinfo",
							JSONWebKeys:   "http://accounts.google.com/jwks.json",
						},
					}},
				},
			},
			errors: []string{
				"authentication_backend: identity_providers: clients: client 'google': oauth2: endpoints: option 'authorization' must have the 'https' scheme but it's configured as 'http'",
				"authentication_backend: identity_providers: clients: client 'google': oauth2: endpoints: option 'token' must have the 'https' scheme but it's configured as 'http'",
				"authentication_backend: identity_providers: clients: client 'google': oauth2: endpoints: option 'userinfo' must have the 'https' scheme but it's configured as 'http'",
				"authentication_backend: identity_providers: clients: client 'google': oauth2: endpoints: option 'jwks' must have the 'https' scheme but it's configured as 'http'",
			},
		},
		{
			name: "ShouldRaiseErrorOnUnparsableEndpoint",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
						Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret",
						Endpoints: schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{ //nolint:gosec // Test URLs.
							Token: "https://accounts.google.com/token\x00",
						},
					}},
				},
			},
			errors: []string{
				"authentication_backend: identity_providers: clients: client 'google': oauth2: endpoints: option 'token' must be a valid URL but it could not be parsed: parse \"https://accounts.google.com/token\\x00\": net/url: invalid control character in URL",
			},
		},
		{
			name: "ShouldRaiseErrorOnOpaqueIssuer",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https:accounts.google.com", ClientID: "abc", ClientSecret: "secret"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'issuer' must be an absolute URL with a host but it's configured as 'https:accounts.google.com'"},
		},
		{
			name: "ShouldRaiseErrorOnIssuerWithQuery",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com?tenant=abc", ClientID: "abc", ClientSecret: "secret"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'issuer' must not have a query or fragment but it's configured as 'https://accounts.google.com?tenant=abc'"},
		},
		{
			name: "ShouldRaiseErrorOnIssuerWithFragment",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com#abc", ClientID: "abc", ClientSecret: "secret"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'issuer' must not have a query or fragment but it's configured as 'https://accounts.google.com#abc'"},
		},
		{
			name: "ShouldRaiseErrorOnOpaqueEndpoints",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
						Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret",
						Endpoints: schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{ //nolint:gosec // Test URLs.
							Authorization:              "https:accounts.google.com/authorize",
							Token:                      "https:accounts.google.com/token",
							PushedAuthorizationRequest: "/par",
						},
					}},
				},
			},
			errors: []string{
				"authentication_backend: identity_providers: clients: client 'google': oauth2: endpoints: option 'authorization' must be an absolute URL with a host but it's configured as 'https:accounts.google.com/authorize'",
				"authentication_backend: identity_providers: clients: client 'google': oauth2: endpoints: option 'token' must be an absolute URL with a host but it's configured as 'https:accounts.google.com/token'",
				"authentication_backend: identity_providers: clients: client 'google': oauth2: endpoints: option 'pushed_authorization_request' must have the 'https' scheme but it's configured as ''",
			},
		},
		{
			name: "ShouldRaiseErrorOnInvalidResponseMode",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", ResponseMode: "fragment"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'response_mode' must be one of 'query', 'form_post', 'jwt', 'query.jwt', or 'form_post.jwt' when the 'response_type' is 'code' but it's configured as 'fragment'"},
		},
		{
			name: "ShouldAcceptFormPostResponseMode",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", ResponseMode: "form_post"}},
				},
			},
		},
		{
			name: "ShouldRaiseErrorOnSymmetricAlg",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", IDTokenSignedResponseAlg: "HS256"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'id_token_signed_response_alg' must be one of 'ES256', 'ES384', 'ES512', 'PS256', 'PS384', 'PS512', 'RS256', 'RS384', or 'RS512' but it's configured as 'HS256'"},
		},
		{
			name: "ShouldRaiseErrorOnUnsupportedUserInfoSigningAlg",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", UserInfoSignedResponseAlg: "none"}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'userinfo_signed_response_alg' must be one of 'ES256', 'ES384', 'ES512', 'PS256', 'PS384', 'PS512', 'RS256', 'RS384', or 'RS512' but it's configured as 'none'"},
		},
		{
			name: "ShouldAllowUserInfoSigningAlg",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", UserInfoSignedResponseAlg: "ES256"}},
				},
			},
		},
		{
			name: "ShouldRaiseErrorOnPlainPKCE",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", PKCE: schema.AuthenticationBackendIdentityProvidersClientOAuth2PKCE{ChallengeMethod: "plain"}}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: pkce: option 'challenge_method' must be 'S256' but it's configured as 'plain'"},
		},
		{
			name: "ShouldRaiseErrorOnDiscoveryDisabledWithoutEndpoints",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret", Discovery: schema.AuthenticationBackendIdentityProvidersClientOAuth2Discovery{Disable: true}}},
				},
			},
			errors: []string{
				"authentication_backend: identity_providers: clients: client 'google': oauth2: endpoints: option 'authorization' is required when discovery is disabled but it's not configured",
				"authentication_backend: identity_providers: clients: client 'google': oauth2: endpoints: option 'token' is required when discovery is disabled but it's not configured",
				"authentication_backend: identity_providers: clients: client 'google': oauth2: endpoints: option 'jwks' is required when discovery is disabled and no 'jwks' are configured but it's not configured",
				"authentication_backend: identity_providers: clients: client 'google': oauth2: option 'allow_undeclared_pkce' must be enabled when discovery is disabled and the 'response_type' includes 'code' as the provider can't declare its support",
			},
		},
		{
			name: "ShouldRaiseErrorOnRequiredPushedAuthorizationRequestsWithoutEndpointWhenDiscoveryIsDisabled",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
						Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret",
						RequirePushedAuthorizationRequests: true,
						Discovery:                          schema.AuthenticationBackendIdentityProvidersClientOAuth2Discovery{Disable: true},
						AllowUndeclaredPKCE:                true,
						Endpoints: schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{ //nolint:gosec // Test URLs.
							Authorization: "https://accounts.google.com/authorize",
							Token:         "https://accounts.google.com/token",
							JSONWebKeys:   "https://accounts.google.com/jwks.json",
						},
					}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: endpoints: option 'pushed_authorization_request' is required when 'require_pushed_authorization_requests' is enabled and discovery is disabled but it's not configured"},
		},
		{
			name: "ShouldRaiseErrorOnInsecurePushedAuthorizationRequestEndpoint",
			have: &schema.AuthenticationBackendIdentityProviders{
				Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
					"google": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
						Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret",
						Endpoints: schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{PushedAuthorizationRequest: "http://accounts.google.com/par"},
					}},
				},
			},
			errors: []string{"authentication_backend: identity_providers: clients: client 'google': oauth2: endpoints: option 'pushed_authorization_request' must have the 'https' scheme but it's configured as 'http'"},
		},
		{
			name:   "ShouldRaiseErrorOnNoProviders",
			have:   &schema.AuthenticationBackendIdentityProviders{},
			errors: []string{"authentication_backend: identity_providers: option 'clients' is required but it's not configured"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			val := schema.NewStructValidator()

			ValidateAuthenticationBackendIdentityProviders(tc.have, val)

			assert.Len(t, val.Warnings(), 0)

			errs := val.Errors()

			require.Len(t, errs, len(tc.errors))

			for i, expected := range tc.errors {
				assert.EqualError(t, errs[i], expected)
			}

			if tc.expected != nil {
				assert.Equal(t, tc.expected, tc.have)
			}
		})
	}
}

func TestValidateAuthenticationBackendIdentityProvidersAllowDuplicateIssuer(t *testing.T) {
	have := func() *schema.AuthenticationBackendIdentityProviders {
		return &schema.AuthenticationBackendIdentityProviders{
			Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
				"google":  {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google", Issuer: "https://accounts.google.com", ClientID: "abc", ClientSecret: "secret"}},
				"google2": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Google 2", Issuer: "https://accounts.google.com", ClientID: "def", ClientSecret: "secret"}},
			},
		}
	}

	errDuplicate := "authentication_backend: identity_providers: clients: option 'issuer' must be unique for 'openid_connect' clients but 'https://accounts.google.com' is configured for the clients 'google' and 'google2'"

	testCases := []struct {
		name     string
		have     string
		expected bool
	}{
		{"ShouldSkipWhenTrue", "true", utils.Dev},
		{"ShouldNotSkipWhenTrueUppercase", "TRUE", false},
		{"ShouldNotSkipWhenOne", "1", false},
		{"ShouldNotSkipWhenEmpty", "", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envExternalIdentityOpenIDConnectAllowDuplicateIssuer, tc.have)

			val := schema.NewStructValidator()

			ValidateAuthenticationBackendIdentityProviders(have(), val)

			if tc.expected {
				assert.Len(t, val.Errors(), 0)
			} else {
				require.Len(t, val.Errors(), 1)
				assert.EqualError(t, val.Errors()[0], errDuplicate)
			}
		})
	}
}

func TestValidateAuthenticationBackendIdentityProvidersDiscord(t *testing.T) {
	testCases := []struct {
		name     string
		have     schema.AuthenticationBackendIdentityProvidersClientOAuth2
		expected *schema.AuthenticationBackendIdentityProvidersClientOAuth2
		errors   []string
	}{
		{
			name: "ShouldApplyDefaults",
			have: schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "discord", Name: "Discord", ClientID: "123", ClientSecret: "secret"},
			expected: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
				Type: "discord", Name: "Discord", ClientID: "123", ClientSecret: "secret",
				Scopes:                  []string{"identify", "email"},
				ResponseType:            "code",
				ResponseMode:            "query",
				TokenEndpointAuthMethod: "client_secret_basic",
				PKCE:                    schema.AuthenticationBackendIdentityProvidersClientOAuth2PKCE{ChallengeMethod: "S256"},
			},
		},
		{
			name: "ShouldForceIdentifyScope",
			have: schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "discord", Name: "Discord", ClientID: "123", ClientSecret: "secret", Scopes: []string{"email"}, TokenEndpointAuthMethod: "client_secret_post"},
			expected: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
				Type: "discord", Name: "Discord", ClientID: "123", ClientSecret: "secret",
				Scopes:                  []string{"identify", "email"},
				ResponseType:            "code",
				ResponseMode:            "query",
				TokenEndpointAuthMethod: "client_secret_post",
				PKCE:                    schema.AuthenticationBackendIdentityProvidersClientOAuth2PKCE{ChallengeMethod: "S256"},
			},
		},
		{
			name: "ShouldRaiseErrorOnOpenIDConnectOptions",
			have: schema.AuthenticationBackendIdentityProvidersClientOAuth2{
				Type: "discord", Name: "Discord", ClientID: "123", ClientSecret: "secret",
				Issuer:                         "https://discord.com",
				IDTokenSignedResponseAlg:       "RS256",
				AuthenticationMethodsReference: schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Trust: true},
				Discovery:                      schema.AuthenticationBackendIdentityProvidersClientOAuth2Discovery{Disable: true},
				Endpoints:                      schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{Authorization: "https://discord.com/oauth2/authorize", Token: "https://discord.com/api/oauth2/token", UserInfo: "https://discord.com/api/v10/users/@me", JSONWebKeys: "https://discord.com/api/oauth2/keys"}, //nolint:gosec // Test URLs.
				AllowUndeclaredPKCE:            true,
				AllowIgnoredLoginPrompt:        true,
				AllowInvalidAuthTime:           true,
				DisableNonce:                   true,
				AllowIncompleteUserInfo:        true,
				JSONWebKeys:                    []schema.JWK{{KeyID: "kid1"}},
			},
			errors: []string{
				"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'issuer' is not supported by the 'discord' provider type but it's configured",
				"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'id_token_signed_response_alg' is not supported by the 'discord' provider type but it's configured",
				"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'authentication_methods_reference.trust' is not supported by the 'discord' provider type but it's configured",
				"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'discovery.disable' is not supported by the 'discord' provider type but it's configured",
				"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'allow_undeclared_pkce' is not supported by the 'discord' provider type but it's configured",
				"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'allow_incomplete_userinfo' is not supported by the 'discord' provider type but it's configured",
				"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'allow_ignored_login_prompt' is not supported by the 'discord' provider type but it's configured",
				"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'allow_invalid_auth_time' is not supported by the 'discord' provider type but it's configured",
				"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'disable_nonce' is not supported by the 'discord' provider type but it's configured",
				"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'endpoints' is not supported by the 'discord' provider type but it's configured",
				"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'jwks' is not supported by the 'discord' provider type but it's configured",
			},
		},
		{
			name:   "ShouldRaiseErrorOnSharedRedirectURI",
			have:   schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "discord", Name: "Discord", ClientID: "123", ClientSecret: "secret", SharedRedirectURI: true},
			errors: []string{"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'shared_redirect_uri' is not supported by the 'discord' provider type but it's configured"},
		},
		{
			name:   "ShouldRaiseErrorOnFormPostResponseMode",
			have:   schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "discord", Name: "Discord", ClientID: "123", ClientSecret: "secret", ResponseMode: "form_post"},
			errors: []string{"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'response_mode' must be one of 'query' when the 'response_type' is 'code' but it's configured as 'form_post'"},
		},
		{
			name:   "ShouldRaiseErrorOnNoneAuthMethod",
			have:   schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "discord", Name: "Discord", ClientID: "123", TokenEndpointAuthMethod: "none"},
			errors: []string{"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'token_endpoint_auth_method' must be one of 'client_secret_basic' or 'client_secret_post' but it's configured as 'none'"},
		},
		{
			name:   "ShouldRaiseErrorOnMissingSecret",
			have:   schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "discord", Name: "Discord", ClientID: "123"},
			errors: []string{"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'client_secret' is required when the 'token_endpoint_auth_method' is 'client_secret_basic' but it's not configured"},
		},
		{
			name:   "ShouldRaiseErrorOnInvalidClaimsMappingExpression",
			have:   schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "discord", Name: "Discord", ClientID: "123", ClientSecret: "secret", ClaimsMapping: map[string]string{"amr": `"mfa"`}},
			errors: []string{"authentication_backend: identity_providers: clients: client 'discord': oauth2: claims_mapping: the claim 'amr' has an invalid expression: the result type must be 'list(string)' but it is 'string'"},
		},
		{
			name:   "ShouldRaiseErrorOnUnknownType",
			have:   schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "twitch", Name: "Twitch", ClientID: "123", ClientSecret: "secret"},
			errors: []string{"authentication_backend: identity_providers: clients: client 'discord': oauth2: option 'type' must be one of 'openid_connect', 'discord', or 'github' but it's configured as 'twitch'"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{"discord": {OAuth2: &tc.have}}}
			val := schema.NewStructValidator()

			ValidateAuthenticationBackendIdentityProviders(config, val)

			errs := make([]string, 0, len(val.Errors()))

			for _, err := range val.Errors() {
				errs = append(errs, err.Error())
			}

			if len(tc.errors) == 0 {
				assert.Empty(t, errs)
			} else {
				assert.Equal(t, tc.errors, errs)
			}

			if tc.expected != nil {
				assert.Equal(t, *tc.expected, *config.Clients["discord"].OAuth2)
			}
		})
	}
}

func TestValidateAuthenticationBackendIdentityProvidersGitHub(t *testing.T) {
	testCases := []struct {
		name     string
		have     schema.AuthenticationBackendIdentityProvidersClientOAuth2
		expected *schema.AuthenticationBackendIdentityProvidersClientOAuth2
		errors   []string
	}{
		{
			name: "ShouldApplyDefaults",
			have: schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "github", Name: "GitHub", ClientID: "Iv1.abc", ClientSecret: "secret"},
			expected: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
				Type: "github", Name: "GitHub", ClientID: "Iv1.abc", ClientSecret: "secret",
				Scopes:                  []string{"read:user", "user:email"},
				ResponseType:            "code",
				ResponseMode:            "query",
				TokenEndpointAuthMethod: "client_secret_basic",
				PKCE:                    schema.AuthenticationBackendIdentityProvidersClientOAuth2PKCE{ChallengeMethod: "S256"},
			},
		},
		{
			name: "ShouldKeepTheConfiguredScopes",
			have: schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "github", Name: "GitHub", ClientID: "Iv1.abc", ClientSecret: "secret", Scopes: []string{"read:user"}, TokenEndpointAuthMethod: "client_secret_post"},
			expected: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
				Type: "github", Name: "GitHub", ClientID: "Iv1.abc", ClientSecret: "secret",
				Scopes:                  []string{"read:user"},
				ResponseType:            "code",
				ResponseMode:            "query",
				TokenEndpointAuthMethod: "client_secret_post",
				PKCE:                    schema.AuthenticationBackendIdentityProvidersClientOAuth2PKCE{ChallengeMethod: "S256"},
			},
		},
		{
			name: "ShouldAllowSharedRedirectURI",
			have: schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "github", Name: "GitHub", ClientID: "Iv1.abc", ClientSecret: "secret", SharedRedirectURI: true},
		},
		{
			name: "ShouldRaiseErrorOnOpenIDConnectOptions",
			have: schema.AuthenticationBackendIdentityProvidersClientOAuth2{
				Type: "github", Name: "GitHub", ClientID: "Iv1.abc", ClientSecret: "secret",
				Issuer:                   "https://github.com",
				IDTokenSignedResponseAlg: "RS256",
			},
			errors: []string{
				"authentication_backend: identity_providers: clients: client 'github': oauth2: option 'issuer' is not supported by the 'github' provider type but it's configured",
				"authentication_backend: identity_providers: clients: client 'github': oauth2: option 'id_token_signed_response_alg' is not supported by the 'github' provider type but it's configured",
			},
		},
		{
			name:   "ShouldRaiseErrorOnFormPostResponseMode",
			have:   schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "github", Name: "GitHub", ClientID: "Iv1.abc", ClientSecret: "secret", ResponseMode: "form_post"},
			errors: []string{"authentication_backend: identity_providers: clients: client 'github': oauth2: option 'response_mode' must be one of 'query' when the 'response_type' is 'code' but it's configured as 'form_post'"},
		},
		{
			name:   "ShouldRaiseErrorOnInvalidClaimsMappingExpression",
			have:   schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "github", Name: "GitHub", ClientID: "123", ClientSecret: "secret", ClaimsMapping: map[string]string{"amr": `"mfa"`}},
			errors: []string{"authentication_backend: identity_providers: clients: client 'github': oauth2: claims_mapping: the claim 'amr' has an invalid expression: the result type must be 'list(string)' but it is 'string'"},
		},
		{
			name:   "ShouldRaiseErrorOnMissingSecret",
			have:   schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "github", Name: "GitHub", ClientID: "Iv1.abc"},
			errors: []string{"authentication_backend: identity_providers: clients: client 'github': oauth2: option 'client_secret' is required when the 'token_endpoint_auth_method' is 'client_secret_basic' but it's not configured"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{"github": {OAuth2: &tc.have}}}
			val := schema.NewStructValidator()

			ValidateAuthenticationBackendIdentityProviders(config, val)

			errs := make([]string, 0, len(val.Errors()))

			for _, err := range val.Errors() {
				errs = append(errs, err.Error())
			}

			if len(tc.errors) == 0 {
				assert.Empty(t, errs)
			} else {
				assert.Equal(t, tc.errors, errs)
			}

			if tc.expected != nil {
				assert.Equal(t, *tc.expected, *config.Clients["github"].OAuth2)
			}
		})
	}
}

func TestValidateAuthenticationBackendIdentityProvidersAuthenticationMethodsReference(t *testing.T) {
	testCases := []struct {
		name     string
		kind     string
		have     schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR
		expected []string
	}{
		{
			name: "ShouldAllowDefaultWithoutTrust",
			have: schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Default: []string{"pwd", "otp"}},
		},
		{
			name: "ShouldAllowOverride",
			have: schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Trust: true, Default: []string{"pwd"}, Override: true},
		},
		{
			name:     "ShouldRaiseErrorOnOverrideWithoutDefault",
			have:     schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Trust: true, Override: true},
			expected: []string{"authentication_backend: identity_providers: clients: client 'example': oauth2: authentication_methods_reference: option 'default' is required when 'override' is enabled but it's not configured"},
		},
		{
			name:     "ShouldRaiseErrorOnEmptyDefault",
			have:     schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Default: []string{"pwd", ""}},
			expected: []string{"authentication_backend: identity_providers: clients: client 'example': oauth2: authentication_methods_reference: option 'default' must not contain empty values"},
		},
		{
			name: "ShouldAllowDefaultForDiscord",
			kind: "discord",
			have: schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Default: []string{"pwd"}},
		},
		{
			name:     "ShouldRaiseErrorOnEmptyDefaultForDiscord",
			kind:     "discord",
			have:     schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Default: []string{""}},
			expected: []string{"authentication_backend: identity_providers: clients: client 'example': oauth2: authentication_methods_reference: option 'default' must not contain empty values"},
		},
		{
			name: "ShouldRaiseErrorOnOverrideForDiscord",
			kind: "discord",
			have: schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{Default: []string{"pwd"}, Override: true},
			expected: []string{
				"authentication_backend: identity_providers: clients: client 'example': oauth2: option 'authentication_methods_reference.override' is not supported by the 'discord' provider type but it's configured",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := schema.AuthenticationBackendIdentityProvidersClientOAuth2{
				Type: tc.kind, Name: "Example", ClientID: "abc", ClientSecret: "secret",
				AuthenticationMethodsReference: tc.have,
			}

			if tc.kind != "discord" {
				provider.Issuer = "https://id.example.com"
			}

			config := &schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{"example": {OAuth2: &provider}}}
			val := schema.NewStructValidator()

			ValidateAuthenticationBackendIdentityProviders(config, val)

			errs := make([]string, 0, len(val.Errors()))

			for _, err := range val.Errors() {
				errs = append(errs, err.Error())
			}

			if len(tc.expected) == 0 {
				assert.Empty(t, errs)
			} else {
				assert.Equal(t, tc.expected, errs)
			}

			assert.Equal(t, tc.have, config.Clients["example"].OAuth2.AuthenticationMethodsReference)
		})
	}
}

func TestValidateAuthenticationBackendIdentityProvidersAuthorizationParameters(t *testing.T) {
	testCases := []struct {
		name     string
		have     map[string]string
		expected map[string]string
		errors   []string
	}{
		{
			name:     "ShouldDefaultPromptLogin",
			expected: map[string]string{"prompt": "login"},
		},
		{
			name:     "ShouldDefaultPromptLoginAlongsideOtherParameters",
			have:     map[string]string{"hd": "example.com"},
			expected: map[string]string{"hd": "example.com", "prompt": "login"},
		},
		{
			name:     "ShouldKeepEmptyPrompt",
			have:     map[string]string{"prompt": ""},
			expected: map[string]string{"prompt": ""},
		},
		{
			name:     "ShouldKeepConfiguredPrompt",
			have:     map[string]string{"prompt": "select_account"},
			expected: map[string]string{"prompt": "select_account"},
		},
		{
			name:     "ShouldRaiseErrorOnReservedParameters",
			have:     map[string]string{"state": "abc", "client_id": "abc", "prompt": ""},
			expected: map[string]string{"state": "abc", "client_id": "abc", "prompt": ""},
			errors: []string{
				"authentication_backend: identity_providers: clients: client 'example': oauth2: authorization_parameters: parameter 'client_id' must not be configured as it's set by Authelia",
				"authentication_backend: identity_providers: clients: client 'example': oauth2: authorization_parameters: parameter 'state' must not be configured as it's set by Authelia",
			},
		},
		{
			name:     "ShouldRaiseErrorOnInvalidName",
			have:     map[string]string{"bad name": "abc"},
			expected: map[string]string{"bad name": "abc", "prompt": "login"},
			errors: []string{
				"authentication_backend: identity_providers: clients: client 'example': oauth2: authorization_parameters: parameter 'bad name' must match the pattern '^[A-Za-z0-9_-]+$'",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
				"example": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
					Name: "Example", Issuer: "https://id.example.com", ClientID: "abc", ClientSecret: "secret",
					AuthorizationParameters: tc.have,
				}},
			}}

			val := schema.NewStructValidator()

			ValidateAuthenticationBackendIdentityProviders(config, val)

			errs := make([]string, 0, len(val.Errors()))

			for _, err := range val.Errors() {
				errs = append(errs, err.Error())
			}

			if len(tc.errors) == 0 {
				assert.Empty(t, errs)
			} else {
				assert.Equal(t, tc.errors, errs)
			}

			assert.Equal(t, tc.expected, config.Clients["example"].OAuth2.AuthorizationParameters)
		})
	}
}

func TestValidateAuthenticationBackendIdentityProvidersOfflineAccess(t *testing.T) {
	const warning = "authentication_backend: identity_providers: clients: client 'example': oauth2: option 'scopes' should not have the value 'offline_access' as Authelia never uses the refresh token which it requests"

	testCases := []struct {
		name     string
		have     []string
		expected []string
	}{
		{"ShouldNotWarnForTheDefaultScopes", nil, nil},
		{"ShouldNotWarnForOtherScopes", []string{"openid", "email"}, nil},
		{"ShouldWarn", []string{"openid", "offline_access"}, []string{warning}},
		{"ShouldWarnWhenItIsInAListOfScopes", []string{"openid email offline_access"}, []string{warning}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
				"example": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Example", Issuer: "https://id.example.com", ClientID: "abc", ClientSecret: "secret", Scopes: tc.have}},
			}}

			val := schema.NewStructValidator()

			ValidateAuthenticationBackendIdentityProviders(config, val)

			assert.Empty(t, val.Errors())
			require.Len(t, val.Warnings(), len(tc.expected))

			for i, expected := range tc.expected {
				assert.EqualError(t, val.Warnings()[i], expected)
			}
		})
	}
}

func TestValidateAuthenticationBackendIdentityProvidersClaimsMapping(t *testing.T) {
	testCases := []struct {
		name     string
		mapping  map[string]string
		expected string
	}{
		{"ShouldAllowUnset", nil, ""},
		{"ShouldAllowValid", map[string]string{"email": "claims.alt", "amr": `amr + ["mfa"]`, "disabled": "claims.locked == true"}, ""},
		{
			"ShouldRejectSubject",
			map[string]string{"sub": "claims.id"},
			"authentication_backend: identity_providers: clients: client 'example': oauth2: claims_mapping: the claim 'sub' can't be mapped: it must be one of 'amr', 'disabled', 'email', 'name', or 'preferred_username'",
		},
		{
			"ShouldRejectInvalidType",
			map[string]string{"amr": `"mfa"`},
			"authentication_backend: identity_providers: clients: client 'example': oauth2: claims_mapping: the claim 'amr' has an invalid expression: the result type must be 'list(string)' but it is 'string'",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()

			validateAuthenticationBackendIdentityProvidersClientClaimsMapping("example", "oauth2", tc.mapping, validator)

			if tc.expected == "" {
				assert.Empty(t, validator.Errors())

				return
			}

			require.Len(t, validator.Errors(), 1)
			assert.EqualError(t, validator.Errors()[0], tc.expected)
		})
	}
}

func TestValidateAuthenticationBackendIdentityProvidersPlex(t *testing.T) {
	testCases := []struct {
		name     string
		have     schema.AuthenticationBackendIdentityProvidersClientPlex
		expected []string
	}{
		{
			name: "ShouldValidate",
			have: schema.AuthenticationBackendIdentityProvidersClientPlex{Name: "Plex", ClientID: "authelia-client"},
		},
		{
			name: "ShouldAllowEveryOption",
			have: schema.AuthenticationBackendIdentityProvidersClientPlex{
				Name: "Plex", ClientID: "authelia-client", LogoURI: "https://cdn.example.com/plex.png",
				ClaimsMapping: map[string]string{"name": "claims.plex.friendlyName"},
			},
		},
		{
			name: "ShouldRaiseErrorOnMissingRequiredOptions",
			expected: []string{
				"authentication_backend: identity_providers: clients: client 'plex': plex: option 'name' is required but it's not configured",
				"authentication_backend: identity_providers: clients: client 'plex': plex: option 'client_id' is required but it's not configured",
			},
		},
		{
			name:     "ShouldRaiseErrorOnInvalidLogoURI",
			have:     schema.AuthenticationBackendIdentityProvidersClientPlex{Name: "Plex", ClientID: "authelia-client", LogoURI: "http://cdn.example.com/plex.png"},
			expected: []string{"authentication_backend: identity_providers: clients: client 'plex': plex: option 'logo_uri' must have the 'https' scheme or be a 'data' URI with an image media type but it's configured as 'http://cdn.example.com/plex.png'"},
		},
		{
			name:     "ShouldRaiseErrorOnInvalidClaimsMappingExpression",
			have:     schema.AuthenticationBackendIdentityProvidersClientPlex{Name: "Plex", ClientID: "authelia-client", ClaimsMapping: map[string]string{"name": "true"}},
			expected: []string{"authentication_backend: identity_providers: clients: client 'plex': plex: claims_mapping: the claim 'name' has an invalid expression: the result type must be 'string' but it is 'bool'"},
		},
		{
			name:     "ShouldRaiseErrorOnAuthenticationMethodsReferenceClaimsMapping",
			have:     schema.AuthenticationBackendIdentityProvidersClientPlex{Name: "Plex", ClientID: "authelia-client", ClaimsMapping: map[string]string{"amr": `amr + ["otp"]`}},
			expected: []string{"authentication_backend: identity_providers: clients: client 'plex': plex: claims_mapping: the claim 'amr' can't be mapped as a sign in with Plex is always a password sign in"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			have := tc.have
			config := &schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{"plex": {Plex: &have}}}
			val := schema.NewStructValidator()

			ValidateAuthenticationBackendIdentityProviders(config, val)

			assertTestIdentityProvidersErrors(t, tc.expected, val)
			assert.Equal(t, tc.have, *config.Clients["plex"].Plex)
		})
	}
}

func TestValidateAuthenticationBackendIdentityProvidersOptions(t *testing.T) {
	config := &schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
		"none": {},
		"both": {
			OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Example", Issuer: "https://id.example.com", ClientID: "abc", ClientSecret: "secret"},
			Plex:   &schema.AuthenticationBackendIdentityProvidersClientPlex{Name: "Plex", ClientID: "abc"},
		},
		"typed": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "plex", Name: "Plex", ClientID: "abc"}},
	}}

	val := schema.NewStructValidator()

	ValidateAuthenticationBackendIdentityProviders(config, val)

	assertTestIdentityProvidersErrors(t, []string{
		"authentication_backend: identity_providers: clients: client 'both': only one of the options 'oauth2' or 'plex' may be configured but both are configured",
		"authentication_backend: identity_providers: clients: client 'none': one of the options 'oauth2' or 'plex' is required but neither is configured",
		"authentication_backend: identity_providers: clients: client 'typed': oauth2: option 'type' must be one of 'openid_connect', 'discord', or 'github' but it's configured as 'plex'",
	}, val)
}

func TestValidateAuthenticationBackendIdentityProvidersResponseType(t *testing.T) {
	const prefix = "authentication_backend: identity_providers: clients: client 'example': oauth2: "

	testCases := []struct {
		name         string
		have         schema.AuthenticationBackendIdentityProvidersClientOAuth2
		expectedMode string
		expectedAuth string
		errors       []string
	}{
		{"ShouldDefaultToFormPostForImplicit", schema.AuthenticationBackendIdentityProvidersClientOAuth2{ResponseType: "id_token", ClientSecret: "secret"}, "form_post", "client_secret_basic", nil},
		{"ShouldNotRequireASecretForImplicit", schema.AuthenticationBackendIdentityProvidersClientOAuth2{ResponseType: "id_token token"}, "form_post", "none", nil},
		{
			"ShouldRequireASecretForImplicitWhenTheRequestIsPushed", schema.AuthenticationBackendIdentityProvidersClientOAuth2{ResponseType: "id_token", RequirePushedAuthorizationRequests: true}, "form_post", "client_secret_basic",
			[]string{prefix + "option 'client_secret' is required when the 'token_endpoint_auth_method' is 'client_secret_basic' but it's not configured"},
		},
		{
			"ShouldRequireASecretForHybrid", schema.AuthenticationBackendIdentityProvidersClientOAuth2{ResponseType: "code id_token"}, "form_post", "client_secret_basic",
			[]string{prefix + "option 'client_secret' is required when the 'token_endpoint_auth_method' is 'client_secret_basic' but it's not configured"},
		},
		{"ShouldAllowFragmentForHybrid", schema.AuthenticationBackendIdentityProvidersClientOAuth2{ResponseType: "code id_token token", ResponseMode: "fragment", ClientSecret: "secret"}, "fragment", "client_secret_basic", nil},
		{
			"ShouldRejectQueryForHybrid", schema.AuthenticationBackendIdentityProvidersClientOAuth2{ResponseType: "code token", ResponseMode: "query", ClientSecret: "secret"}, "query", "client_secret_basic",
			[]string{prefix + "option 'response_mode' must be one of 'form_post', 'fragment', or 'form_post.jwt' when the 'response_type' is 'code token' but it's configured as 'query'"},
		},
		{
			"ShouldRejectUnknown", schema.AuthenticationBackendIdentityProvidersClientOAuth2{ResponseType: "token", ClientSecret: "secret"}, "form_post", "client_secret_basic",
			[]string{prefix + "option 'response_type' must be one of 'code', 'id_token', 'id_token token', 'code id_token', 'code token', or 'code id_token token' but it's configured as 'token'"},
		},
		{
			"ShouldNotRequireTheTokenEndpointForImplicit", schema.AuthenticationBackendIdentityProvidersClientOAuth2{
				ResponseType: "id_token",
				Discovery:    schema.AuthenticationBackendIdentityProvidersClientOAuth2Discovery{Disable: true},
				Endpoints:    schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{Authorization: "https://id.example.com/authorize", JSONWebKeys: "https://id.example.com/jwks.json"},
			}, "form_post", "none", nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			have := tc.have
			have.Name, have.Issuer, have.ClientID = "Example", "https://id.example.com", "abc"

			val := schema.NewStructValidator()

			ValidateAuthenticationBackendIdentityProviders(&schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{"example": {OAuth2: &have}}}, val)

			assertTestIdentityProvidersErrors(t, tc.errors, val)
			assert.Equal(t, tc.expectedMode, have.ResponseMode)
			assert.Equal(t, tc.expectedAuth, have.TokenEndpointAuthMethod)
		})
	}

	for _, kind := range []string{"discord", "github"} {
		t.Run("ShouldOnlyAllowCodeFor_"+kind, func(t *testing.T) {
			have := schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: kind, Name: "Example", ClientID: "abc", ClientSecret: "secret", ResponseType: "id_token"}
			val := schema.NewStructValidator()

			ValidateAuthenticationBackendIdentityProviders(&schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{"example": {OAuth2: &have}}}, val)

			assertTestIdentityProvidersErrors(t, []string{prefix + "option 'response_type' must be one of 'code' but it's configured as 'id_token'"}, val)
		})
	}
}

func TestValidateIdentityProvidersClientIssuerParameter(t *testing.T) {
	testCases := []struct {
		name     string
		have     schema.AuthenticationBackendIdentityProvidersClientOAuth2
		expected []string
	}{
		{"ShouldAllowTheDefault", schema.AuthenticationBackendIdentityProvidersClientOAuth2{SharedRedirectURI: true, AuthorizationResponseIssParameterSupported: true}, nil},
		{"ShouldAllowAMissingParameter", schema.AuthenticationBackendIdentityProvidersClientOAuth2{AllowMissingIssuerParameter: true}, nil},
		{
			"ShouldRefuseTheSharedRedirectURI", schema.AuthenticationBackendIdentityProvidersClientOAuth2{AllowMissingIssuerParameter: true, SharedRedirectURI: true},
			[]string{"authentication_backend: identity_providers: clients: client 'example': oauth2: option 'allow_missing_issuer_parameter' must not be enabled when 'shared_redirect_uri' is enabled"},
		},
		{
			"ShouldRefuseDeclaredSupport", schema.AuthenticationBackendIdentityProvidersClientOAuth2{AllowMissingIssuerParameter: true, AuthorizationResponseIssParameterSupported: true},
			[]string{"authentication_backend: identity_providers: clients: client 'example': oauth2: option 'allow_missing_issuer_parameter' must not be enabled when 'authorization_response_iss_parameter_supported' is enabled"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()

			validateAuthenticationBackendIdentityProvidersClientIssuerParameter("example", &tc.have, validator)

			require.Len(t, validator.Errors(), len(tc.expected))

			for i, expected := range tc.expected {
				assert.EqualError(t, validator.Errors()[i], expected)
			}
		})
	}
}

func TestValidateAuthenticationBackendIdentityProvidersClientNonce(t *testing.T) {
	testCases := []struct {
		name     string
		have     schema.AuthenticationBackendIdentityProvidersClientOAuth2
		expected []string
	}{
		{"ShouldSendTheNonce", schema.AuthenticationBackendIdentityProvidersClientOAuth2{AllowUndeclaredPKCE: true}, nil},
		{"ShouldAllowDisablingTheNonce", schema.AuthenticationBackendIdentityProvidersClientOAuth2{DisableNonce: true}, nil},
		{"ShouldAllowDisablingTheNonceWithACode", schema.AuthenticationBackendIdentityProvidersClientOAuth2{DisableNonce: true, ResponseType: "code"}, nil},
		{
			"ShouldRefuseDisablingTheNonceWithATokenFromTheBrowser", schema.AuthenticationBackendIdentityProvidersClientOAuth2{DisableNonce: true, ResponseType: "code id_token"},
			[]string{"authentication_backend: identity_providers: clients: client 'example': oauth2: option 'disable_nonce' must not be enabled when the 'response_type' is 'code id_token' as it's required unless the 'response_type' is 'code'"},
		},
		{
			"ShouldRefuseDisablingBothProtections", schema.AuthenticationBackendIdentityProvidersClientOAuth2{DisableNonce: true, AllowUndeclaredPKCE: true},
			[]string{"authentication_backend: identity_providers: clients: client 'example': oauth2: option 'disable_nonce' must not be enabled when 'allow_undeclared_pkce' is enabled as nothing then protects the sign in from replay"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()

			validateAuthenticationBackendIdentityProvidersClientNonce("example", &tc.have, validator)

			require.Len(t, validator.Errors(), len(tc.expected))

			for i, expected := range tc.expected {
				assert.EqualError(t, validator.Errors()[i], expected)
			}
		})
	}
}

func TestValidateAuthenticationBackendIdentityProvidersClientAuthSigningKey(t *testing.T) {
	const prefix = "authentication_backend: identity_providers: clients: client 'example': oauth2: "

	type signingKey = schema.AuthenticationBackendIdentityProvidersClientOAuth2SigningKey

	testCases := []struct {
		name     string
		typ      string
		method   string
		secret   string
		have     signingKey
		expected signingKey
		errors   []string
	}{
		{
			name: "ShouldSetTheDefaultsOfAnRSAKey", method: "private_key_jwt",
			have:     signingKey{Key: keyRSA2048},
			expected: signingKey{KeyID: "35db6c-rs256", Algorithm: "RS256", Key: keyRSA2048},
		},
		{
			name: "ShouldSetTheDefaultsOfAnECDSAKey", method: "private_key_jwt",
			have:     signingKey{Key: keyECDSAP256},
			expected: signingKey{KeyID: "d0fe7d-es256", Algorithm: "ES256", Key: keyECDSAP256},
		},
		{
			name: "ShouldKeepTheConfiguredValues", method: "private_key_jwt",
			have:     signingKey{KeyID: "abc", Algorithm: "PS512", Key: keyRSA2048},
			expected: signingKey{KeyID: "abc", Algorithm: "PS512", Key: keyRSA2048},
		},
		{
			name: "ShouldRequireTheKey", method: "private_key_jwt",
			errors: []string{prefix + "option 'token_endpoint_auth_signing_key' is required when the 'token_endpoint_auth_method' is 'private_key_jwt' but it's not configured"},
		},
		{
			name: "ShouldRejectTheKeyWithAnotherMethod", method: "client_secret_post", secret: "secret",
			have:     signingKey{Key: keyRSA2048},
			expected: signingKey{Key: keyRSA2048},
			errors:   []string{prefix + "option 'token_endpoint_auth_signing_key' can only be configured when the 'token_endpoint_auth_method' is 'private_key_jwt' but it's configured as 'client_secret_post'"},
		},
		{
			name: "ShouldRejectAnUnknownAlgorithm", method: "private_key_jwt",
			have:     signingKey{Algorithm: "HS256", Key: keyRSA2048},
			expected: signingKey{Algorithm: "HS256", Key: keyRSA2048},
			errors:   []string{prefix + "token_endpoint_auth_signing_key: option 'algorithm' must be one of 'ES256', 'ES384', 'ES512', 'PS256', 'PS384', 'PS512', 'RS256', 'RS384', or 'RS512' but it's configured as 'HS256'"},
		},
		{
			name: "ShouldRejectAnUnsupportedKey", method: "private_key_jwt",
			have:     signingKey{Key: keyEd25519},
			expected: signingKey{Algorithm: "Ed25519", Key: keyEd25519},
			errors:   []string{prefix + "token_endpoint_auth_signing_key: option 'algorithm' must be one of 'ES256', 'ES384', 'ES512', 'PS256', 'PS384', 'PS512', 'RS256', 'RS384', or 'RS512' but it's configured as 'Ed25519'"},
		},
		{
			name: "ShouldRejectAnAlgorithmOfAnotherKey", method: "private_key_jwt",
			have:     signingKey{Algorithm: "ES384", Key: keyECDSAP256},
			expected: signingKey{Algorithm: "ES384", Key: keyECDSAP256},
			errors:   []string{prefix + "token_endpoint_auth_signing_key: option 'key' is invalid: the 'ES384' algorithm requires an ECDSA P-384 key but the key is a ECDSA P-256 key"},
		},
		{
			name: "ShouldRejectAShortKey", method: "private_key_jwt",
			have:     signingKey{Key: keyRSA1024},
			expected: signingKey{Algorithm: "RS256", Key: keyRSA1024},
			errors:   []string{prefix + "token_endpoint_auth_signing_key: option 'key' must be an RSA key with at least 2048 bits but it has 1024"},
		},
		{
			name: "ShouldRejectTheMethodForGitHub", typ: "github", method: "private_key_jwt", secret: "secret",
			have:     signingKey{Key: keyRSA2048},
			expected: signingKey{Key: keyRSA2048},
			errors: []string{
				prefix + "option 'token_endpoint_auth_signing_key' is not supported by the 'github' provider type but it's configured",
				prefix + "option 'token_endpoint_auth_method' must be one of 'client_secret_basic' or 'client_secret_post' but it's configured as 'private_key_jwt'",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: tc.typ, Name: "Example", ClientID: "abc", ClientSecret: tc.secret, TokenEndpointAuthMethod: tc.method, TokenEndpointAuthSigningKey: tc.have}

			if tc.typ == "" {
				client.Issuer = "https://op.example.com"
			}

			val := schema.NewStructValidator()

			ValidateAuthenticationBackendIdentityProviders(&schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{"example": {OAuth2: client}}}, val)

			errs := make([]string, 0, len(val.Errors()))

			for _, err := range val.Errors() {
				errs = append(errs, err.Error())
			}

			assert.ElementsMatch(t, tc.errors, errs)
			assert.Equal(t, tc.expected, client.TokenEndpointAuthSigningKey)
		})
	}
}

func assertTestIdentityProvidersErrors(t *testing.T, expected []string, validator *schema.StructValidator) {
	t.Helper()

	actual := make([]string, 0, len(validator.Errors()))

	for _, err := range validator.Errors() {
		actual = append(actual, err.Error())
	}

	if len(expected) == 0 {
		assert.Empty(t, actual)

		return
	}

	assert.Equal(t, expected, actual)
}
