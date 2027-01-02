// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/identity"
)

func TestProvisionExternalIdentityPreloader(t *testing.T) {
	testCases := []struct {
		name     string
		have     *schema.AuthenticationBackendIdentityProvidersClientOAuth2
		expected bool
	}{
		{"ShouldNotProvisionWithoutProviders", nil, false},
		{"ShouldNotProvisionWithoutAProviderWhichHasMetadata", &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: identity.ProviderTypeDiscord, Name: "Discord", ClientID: "123", ClientSecret: "secret"}, false},
		{"ShouldProvisionForOpenIDConnect", &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Example", Issuer: "https://op.example.com", ClientID: "client"}, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newMockServiceCtx()

			if tc.have != nil {
				ctx.providers.ExternalIdentity = newTestExternalIdentityProviders(t, tc.have, nil)
			}

			service, err := ProvisionExternalIdentityPreloader(ctx)
			require.NoError(t, err)

			if !tc.expected {
				assert.Nil(t, service)

				return
			}

			require.NotNil(t, service)
			assert.Equal(t, serviceTypePreloader, service.ServiceType())
			assert.Equal(t, serviceNameExternalIdentity, service.ServiceName())
			assert.NotNil(t, service.Log())
		})
	}
}

func TestExternalIdentityPreloaderRun(t *testing.T) {
	testCases := []struct {
		name     string
		issuer   string
		expected logrus.Level
	}{
		{"ShouldReportSuccess", "", logrus.DebugLevel},
		{"ShouldWarnAboutAnotherIssuer", "https://another.example.com", logrus.WarnLevel},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var server *httptest.Server

			server = httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				rw.Header().Set("Content-Type", "application/json")

				if r.URL.Path == "/jwks.json" {
					_, _ = rw.Write([]byte(`{"keys":[]}`))

					return
				}

				issuer := server.URL

				if tc.issuer != "" {
					issuer = tc.issuer
				}

				_, _ = rw.Write([]byte(`{"issuer":"` + issuer + `","authorization_endpoint":"` + server.URL + `/authorize","token_endpoint":"` + server.URL + `/token","jwks_uri":"` + server.URL + `/jwks.json","code_challenge_methods_supported":["S256"]}`))
			}))

			defer server.Close()

			service, hook := newTestExternalIdentityPreloader(t, server)

			require.NoError(t, service.Run())
			require.Len(t, hook.AllEntries(), 1)

			assert.Equal(t, tc.expected, hook.LastEntry().Level)
			assert.Equal(t, "example", hook.LastEntry().Data[logFieldProvider])
		})
	}
}

func TestExternalIdentityPreloaderShouldStopWithoutAWarning(t *testing.T) {
	requested, release := make(chan struct{}, 1), make(chan struct{})

	server := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		select {
		case requested <- struct{}{}:
		default:
		}

		<-release
	}))

	defer server.Close()
	defer close(release)

	service, hook := newTestExternalIdentityPreloader(t, server)

	done := make(chan error, 1)

	go func() { done <- service.Run() }()

	select {
	case <-requested:
	case <-time.After(time.Second * 5):
		t.Fatal("the provider was not requested")
	}

	service.Shutdown()
	service.Shutdown()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second * 5):
		t.Fatal("the service did not stop")
	}

	assert.Empty(t, hook.AllEntries())
}

func newTestExternalIdentityPreloader(t *testing.T, server *httptest.Server) (service *ExternalIdentityPreloader, hook *test.Hook) {
	t.Helper()

	pool := x509.NewCertPool()
	pool.AddCert(server.Certificate())

	logger, hook := test.NewNullLogger()
	logger.SetLevel(logrus.DebugLevel)

	providers := newTestExternalIdentityProviders(t, &schema.AuthenticationBackendIdentityProvidersClientOAuth2{Name: "Example", Issuer: server.URL, ClientID: "client", ClientSecret: "secret", TokenEndpointAuthMethod: "client_secret_basic", Scopes: []string{"openid"}}, pool)

	return NewExternalIdentityPreloader(serviceNameExternalIdentity, providers, context.Background(), logrus.NewEntry(logger)), hook
}

func newTestExternalIdentityProviders(t *testing.T, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, pool *x509.CertPool) (providers *identity.Providers) {
	t.Helper()

	providers, err := identity.NewProviders(&schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{"example": {OAuth2: config}}}, pool, nil, nil, nil)
	require.NoError(t, err)

	return providers
}
