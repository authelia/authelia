// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestOpenIDConnectProviderEndSessionShouldNotWaitForAnUnresponsiveProvider(t *testing.T) {
	release := make(chan struct{})

	server := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))

	defer server.Close()
	defer close(release)

	provider := newTestOpenIDConnectProvider(t, server, schema.AuthenticationBackendIdentityProvidersClientOAuth2{
		Name: "Example", Issuer: server.URL, ClientID: "client", ClientSecret: "secret", Scopes: []string{"openid"},
		TokenEndpointAuthMethod: "client_secret_basic", IDTokenSignedResponseAlg: "RS256",
		PKCE: schema.AuthenticationBackendIdentityProvidersClientOAuth2PKCE{ChallengeMethod: "S256"},
	})

	started := time.Now()

	request, err := provider.EndSession(t.Context(), "the.id.token", "https://login.example.com/api/oidc/post-logout")

	assert.Nil(t, request)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(started), time.Second*5)
}
