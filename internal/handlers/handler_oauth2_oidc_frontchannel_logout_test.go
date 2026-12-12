// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
)

func TestOIDCFrontChannelLogoutURIs(t *testing.T) {
	const (
		sid = "6e5bd1f9-1f0c-4b1e-9d38-5c1f4a5c2a11"
		uri = "https://app.example.com/logout"
	)

	testCases := []struct {
		name     string
		clients  []schema.IdentityProvidersOpenIDConnectClient
		ended    []model.OAuth2SessionEnded
		provider bool
		expected []string
	}{
		{
			name:     "ShouldBuildURIWithSessionParameters",
			clients:  []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCFrontChannelLogoutClient("app", uri, true)},
			ended:    []model.OAuth2SessionEnded{{SessionID: sid, ClientIDs: []string{"app"}}},
			provider: true,
			expected: []string{"https://app.example.com/logout?iss=https%3A%2F%2Fauth.example.com&sid=" + sid},
		},
		{
			name:     "ShouldBuildURIWithoutSessionParameters",
			clients:  []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCFrontChannelLogoutClient("app", uri, false)},
			ended:    []model.OAuth2SessionEnded{{SessionID: sid, ClientIDs: []string{"app"}}},
			provider: true,
			expected: []string{uri},
		},
		{
			name:     "ShouldSkipClientWithoutURI",
			clients:  []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCFrontChannelLogoutClient("app", "", false)},
			ended:    []model.OAuth2SessionEnded{{SessionID: sid, ClientIDs: []string{"app"}}},
			provider: true,
			expected: nil,
		},
		{
			name:     "ShouldSkipUnknownClient",
			clients:  []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCFrontChannelLogoutClient("app", uri, false)},
			ended:    []model.OAuth2SessionEnded{{SessionID: sid, ClientIDs: []string{"unknown", "app"}}},
			provider: true,
			expected: []string{uri},
		},
		{
			name: "ShouldDeduplicateURIs",
			clients: []schema.IdentityProvidersOpenIDConnectClient{
				newTestOIDCFrontChannelLogoutClient("app", uri, false),
				newTestOIDCFrontChannelLogoutClient("other", uri, false),
			},
			ended:    []model.OAuth2SessionEnded{{SessionID: sid, ClientIDs: []string{"app", "other"}}},
			provider: true,
			expected: []string{uri},
		},
		{
			name:     "ShouldSkipClientWithURIOfAnotherOrigin",
			clients:  []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCFrontChannelLogoutClient("app", "https://other.example.com/logout", false)},
			ended:    []model.OAuth2SessionEnded{{SessionID: sid, ClientIDs: []string{"app"}}},
			provider: true,
			expected: nil,
		},
		{
			name:     "ShouldReturnNilWithoutProvider",
			ended:    []model.OAuth2SessionEnded{{SessionID: sid, ClientIDs: []string{"app"}}},
			provider: false,
			expected: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Configuration.Session.Cookies[0].AutheliaURL = &url.URL{Scheme: "https", Host: "auth.example.com"}
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "auth.example.com")

			if tc.provider {
				config := newTestOIDCConfig(t)
				config.Clients = tc.clients

				setupTestOIDCProvider(t, mock, config)
			}

			assert.Equal(t, tc.expected, oidcFrontChannelLogoutURIs(mock.Ctx, tc.ended))
		})
	}
}

func newTestOIDCFrontChannelLogoutClient(id, uri string, required bool) schema.IdentityProvidersOpenIDConnectClient {
	return schema.IdentityProvidersOpenIDConnectClient{
		ID:                                id,
		Public:                            true,
		AuthorizationPolicy:               "one_factor",
		RedirectURIs:                      []string{"https://app.example.com/callback"},
		Scopes:                            []string{oidc.ScopeOpenID},
		ResponseTypes:                     []string{oidc.ResponseTypeAuthorizationCodeFlow},
		GrantTypes:                        []string{oidc.GrantTypeAuthorizationCode},
		TokenEndpointAuthMethod:           oidc.ClientAuthMethodNone,
		FrontChannelLogoutURI:             uri,
		FrontChannelLogoutSessionRequired: required,
	}
}
