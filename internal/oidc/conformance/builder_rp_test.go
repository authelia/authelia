// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package conformance

import (
	"maps"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/configuration/validator"
	"github.com/authelia/authelia/v4/internal/utils"
)

func TestRelyingPartyBuilder_Build(t *testing.T) {
	suiteURL := &url.URL{Scheme: "https", Host: "conformance.example.com:8443"}
	autheliaURL := &url.URL{Scheme: "https", Host: "login.example.com:8080"}

	basic := &PlanVariant{ClientRegistration: "static_client", RequestType: "plain_http_request"}
	config := &PlanVariant{ClientRegistration: "static_client", ClientAuthType: "client_secret_basic", ResponseMode: "default", RequestType: "plain_http_request"}

	testCases := []struct {
		name      string
		builder   string
		plan      string
		mode      string
		friendly  string
		variant   *PlanVariant
		providers []string
		modules   map[string]string
	}{
		{"ShouldHandleBasic", NameRelyingPartyBasic, "oidcc-client-basic-certification-test-plan", "query", "Basic RP", basic, []string{"conformance-rp-basic"}, nil},
		{"ShouldHandleBasicFormPost", NameRelyingPartyBasicFormPost, "oidcc-client-formpost-basic-certification-test-plan", "form_post", "Form Post Basic RP", basic, []string{"conformance-rp-basic-form-post"}, nil},
		{
			"ShouldHandleConfig", NameRelyingPartyConfig, "oidcc-client-config-certification-test-plan", "query", "Config RP", config,
			[]string{"conformance-rp-config", "conformance-rp-config-discovery", "conformance-rp-config-jwks", "conformance-rp-config-issuer"},
			map[string]string{
				"oidcc-client-test-discovery-openid-config":   "conformance-rp-config-discovery",
				"oidcc-client-test-discovery-jwks-uri-keys":   "conformance-rp-config-jwks",
				"oidcc-client-test-discovery-issuer-mismatch": "conformance-rp-config-issuer",
			},
		},
	}

	builders := map[string]*RelyingPartyBuilder{}

	for _, builder := range RelyingPartyBuilders("k3j2x9ab", "authelia", suiteURL, autheliaURL) {
		require.NotContains(t, builders, builder.Name)

		builders[builder.Name] = builder
	}

	require.Len(t, builders, len(testCases))

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			builder, ok := builders[tc.builder]
			require.True(t, ok)

			assert.Equal(t, "conformance-"+tc.builder, builder.ProviderID())
			assert.Equal(t, tc.modules, builder.ModuleProviders())

			suite := builder.Build()

			alias := "conformance-" + tc.builder + "-autheliak3j2x9ab"

			assert.Equal(t, tc.plan, suite.Plan.Name)
			assert.Equal(t, alias, suite.Plan.Alias)
			assert.Equal(t, "Authelia k3j2x9ab "+tc.friendly+" Relying Party Certification Profile", suite.Plan.Description)
			assert.Equal(t, tc.variant, suite.Plan.Variant)
			assert.Empty(t, suite.Clients)

			require.NotNil(t, suite.Plan.Client)
			assert.Equal(t, alias, suite.Plan.Client.ID)
			assert.Len(t, suite.Plan.Client.Secret, 80)
			assert.Equal(t, "https://login.example.com:8080/api/identity/conformance-"+tc.builder+"/callback", suite.Plan.Client.RedirectURI)

			ids := make([]string, 0, len(suite.Providers))

			for id, client := range suite.Providers {
				ids = append(ids, id)

				require.NotNil(t, client.OAuth2)

				provider := client.OAuth2

				assert.Equal(t, "https://conformance.example.com:8443/test/a/"+alias+"/", provider.Issuer)
				assert.Equal(t, suite.Plan.Client.ID, provider.ClientID)
				assert.Equal(t, suite.Plan.Client.Secret, provider.ClientSecret)
				assert.Equal(t, tc.mode, provider.ResponseMode)

				config := &schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{id: client}}
				val := schema.NewStructValidator()

				validator.ValidateAuthenticationBackendIdentityProviders(config, val)

				assert.Empty(t, val.Errors())
				assert.Empty(t, val.Warnings())
			}

			assert.ElementsMatch(t, tc.providers, ids)
		})
	}
}

func TestRelyingPartyBuilders_ShouldGenerateProvidersAutheliaAcceptsTogether(t *testing.T) {
	if !utils.Dev {
		t.Skip("providers can only share an issuer in a development build")
	}

	t.Setenv("X_AUTHELIA_DEV_EXTID_OPENID_CONNECT_ALLOW_DUPLICATE_ISSUER", "true")

	suiteURL := &url.URL{Scheme: "https", Host: "conformance.example.com:8443"}
	autheliaURL := &url.URL{Scheme: "https", Host: "login.example.com:8080"}

	config := &schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{}}

	for _, builder := range RelyingPartyBuilders("k3j2x9ab", "authelia", suiteURL, autheliaURL) {
		maps.Copy(config.Clients, builder.Build().Providers)
	}

	val := schema.NewStructValidator()

	validator.ValidateAuthenticationBackendIdentityProviders(config, val)

	assert.Empty(t, val.Errors())
	assert.Empty(t, val.Warnings())
}
