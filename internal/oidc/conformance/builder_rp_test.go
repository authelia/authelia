// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package conformance

import (
	"maps"
	"net/url"
	"slices"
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

	testCases := []struct { //nolint:prealloc // The cases are literals.
		name      string
		builder   string
		plan      string
		mode      string
		response  string
		friendly  string
		variant   *PlanVariant
		providers []string
		modules   map[string]string
	}{
		{"ShouldHandleBasic", NameRelyingPartyBasic, "oidcc-client-basic-certification-test-plan", "query", "", "Basic RP", basic, []string{"conformance-rp-basic"}, nil},
		{"ShouldHandleBasicFormPost", NameRelyingPartyBasicFormPost, "oidcc-client-formpost-basic-certification-test-plan", "form_post", "", "Form Post Basic RP", basic, []string{"conformance-rp-basic-form-post"}, nil},
		{
			"ShouldHandleConfig", NameRelyingPartyConfig, "oidcc-client-config-certification-test-plan", "query", "", "Config RP", config,
			[]string{"conformance-rp-config", "conformance-rp-config-discovery", "conformance-rp-config-jwks", "conformance-rp-config-issuer"},
			map[string]string{
				"oidcc-client-test-discovery-openid-config":   "conformance-rp-config-discovery",
				"oidcc-client-test-discovery-jwks-uri-keys":   "conformance-rp-config-jwks",
				"oidcc-client-test-discovery-issuer-mismatch": "conformance-rp-config-issuer",
			},
		},
		{"ShouldHandleBackChannelLogout", NameRelyingPartyBackChannelLogout, "oidcc-client-back-channel-logout-rp-basic", "query", "", "Back-Channel RP", config, []string{"conformance-rp-backchannel"}, nil},
		{"ShouldHandleFrontChannelLogout", NameRelyingPartyFrontChannelLogout, "oidcc-client-front-channel-logout-rp-basic", "query", "", "Front-Channel RP", config, []string{"conformance-rp-frontchannel"}, nil},
		{"ShouldHandleRPInitiatedLogout", NameRelyingPartyRPInitiatedLogout, "oidcc-client-rp-initiated-logout-rp-basic", "query", "", "RP-Initiated RP", config, []string{"conformance-rp-rpinitiated"}, nil},
		{"ShouldHandleInitiateLogin", NameRelyingPartyInitiateLogin, "oidcc-client-test-3rd-party-init-login-test-plan", "query", "", "3rd Party-Init RP", &PlanVariant{ClientRegistration: "static_client", ClientAuthType: "client_secret_basic", ResponseMode: "default", ResponseType: "code", RequestType: "plain_http_request"}, []string{"conformance-rp-initiate-login"}, nil},
	}

	for _, tc := range []struct{ name, builder, plan, response, friendly string }{
		{"ShouldHandleImplicitIDToken", NameRelyingPartyImplicitIDToken, "oidcc-client-implicit-certification-test-plan", "id_token", "Implicit RP (id_token)"},
		{"ShouldHandleImplicitIDTokenToken", NameRelyingPartyImplicitIDTokenToken, "oidcc-client-implicit-certification-test-plan", "id_token token", "Implicit RP (id_token token)"},
		{"ShouldHandleHybridIDToken", NameRelyingPartyHybridIDToken, "oidcc-client-hybrid-certification-test-plan", "code id_token", "Hybrid RP (code id_token)"},
		{"ShouldHandleHybridToken", NameRelyingPartyHybridToken, "oidcc-client-hybrid-certification-test-plan", "code token", "Hybrid RP (code token)"},
		{"ShouldHandleHybridIDTokenToken", NameRelyingPartyHybridIDTokenToken, "oidcc-client-hybrid-certification-test-plan", "code id_token token", "Hybrid RP (code id_token token)"},
	} {
		testCases = append(testCases, struct {
			name      string
			builder   string
			plan      string
			mode      string
			response  string
			friendly  string
			variant   *PlanVariant
			providers []string
			modules   map[string]string
		}{tc.name, tc.builder, tc.plan, "fragment", tc.response, tc.friendly, basic, []string{"conformance-" + tc.builder}, nil})
	}

	builders := map[string]*RelyingPartyBuilder{}

	for _, builder := range slices.Concat(RelyingPartyBuilders("k3j2x9ab", "authelia", suiteURL, autheliaURL), RelyingPartyFrontChannelBuilders("k3j2x9ab", "authelia", suiteURL, autheliaURL), RelyingPartyLogoutBuilders("k3j2x9ab", "authelia", suiteURL, autheliaURL), RelyingPartyInitiateLoginBuilders("k3j2x9ab", "authelia", suiteURL, autheliaURL)) {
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

			if tc.builder == NameRelyingPartyBackChannelLogout || tc.builder == NameRelyingPartyRPInitiatedLogout {
				assert.Equal(t, "https://login.example.com:8080/api/oidc/backchannel-logout", suite.Plan.Client.BackChannelLogoutURI)
			} else {
				assert.Empty(t, suite.Plan.Client.BackChannelLogoutURI)
			}

			if tc.builder == NameRelyingPartyFrontChannelLogout {
				assert.Equal(t, "https://login.example.com:8080/api/oidc/frontchannel-logout", suite.Plan.Client.FrontChannelLogoutURI)
				assert.True(t, suite.Plan.Client.FrontChannelLogoutSessionRequired)
			} else {
				assert.Empty(t, suite.Plan.Client.FrontChannelLogoutURI)
				assert.False(t, suite.Plan.Client.FrontChannelLogoutSessionRequired)
			}

			endSession := suite.Providers["conformance-"+tc.builder].OAuth2.Endpoints.EndSession

			switch tc.builder {
			case NameRelyingPartyBackChannelLogout, NameRelyingPartyFrontChannelLogout:
				assert.Equal(t, []string{"https://login.example.com:8080/"}, suite.Plan.Client.PostLogoutRedirectURIs)
				assert.Empty(t, endSession)
			case NameRelyingPartyRPInitiatedLogout:
				assert.Equal(t, []string{"https://login.example.com:8080/api/oidc/post-logout"}, suite.Plan.Client.PostLogoutRedirectURIs)
				assert.Equal(t, suite.Providers["conformance-"+tc.builder].OAuth2.Issuer+"end_session_endpoint", endSession)
			default:
				assert.Empty(t, suite.Plan.Client.PostLogoutRedirectURIs)
				assert.Empty(t, endSession)
			}

			if tc.builder == NameRelyingPartyInitiateLogin {
				login := suite.Providers["conformance-"+tc.builder].OAuth2.InitiateLogin

				assert.True(t, login.Enable)
				assert.Len(t, login.ID, 40)
				assert.Equal(t, "https://login.example.com:8080/api/oidc/initiate-login/"+login.ID, suite.Plan.Client.InitiateLoginURI)
			} else {
				assert.Empty(t, suite.Plan.Client.InitiateLoginURI)
			}

			ids := make([]string, 0, len(suite.Providers))

			for id, client := range suite.Providers {
				ids = append(ids, id)

				require.NotNil(t, client.OAuth2)

				provider := client.OAuth2

				assert.Equal(t, "https://conformance.example.com:8443/test/a/"+alias+"/", provider.Issuer)
				assert.Equal(t, suite.Plan.Client.ID, provider.ClientID)
				assert.Equal(t, suite.Plan.Client.Secret, provider.ClientSecret)
				assert.Equal(t, tc.mode, provider.ResponseMode)
				assert.Equal(t, tc.response, provider.ResponseType)

				config := &schema.AuthenticationBackendIdentityProviders{OpenIDConnect: schema.AuthenticationBackendIdentityProvidersOpenIDConnect{InitiateLogin: schema.AuthenticationBackendIdentityProvidersOpenIDConnectInitiateLogin{Enable: true}}, Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{id: client}}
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

	config := &schema.AuthenticationBackendIdentityProviders{OpenIDConnect: schema.AuthenticationBackendIdentityProvidersOpenIDConnect{InitiateLogin: schema.AuthenticationBackendIdentityProvidersOpenIDConnectInitiateLogin{Enable: true}}, Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{}}

	for _, builder := range slices.Concat(RelyingPartyBuilders("k3j2x9ab", "authelia", suiteURL, autheliaURL), RelyingPartyFrontChannelBuilders("k3j2x9ab", "authelia", suiteURL, autheliaURL), RelyingPartyLogoutBuilders("k3j2x9ab", "authelia", suiteURL, autheliaURL), RelyingPartyInitiateLoginBuilders("k3j2x9ab", "authelia", suiteURL, autheliaURL)) {
		maps.Copy(config.Clients, builder.Build().Providers)
	}

	val := schema.NewStructValidator()

	validator.ValidateAuthenticationBackendIdentityProviders(config, val)

	assert.Empty(t, val.Errors())
	assert.Empty(t, val.Warnings())
}

func TestRelyingPartyBuilder_BuildDynamic(t *testing.T) {
	builders := RelyingPartyDynamicBuilders("k3j2x9ab", "authelia", &url.URL{Scheme: "https", Host: "conformance.example.com:8443"}, &url.URL{Scheme: "https", Host: "login.example.com:8080"})

	require.Len(t, builders, 1)

	suite := builders[0].Build()

	assert.Equal(t, "oidcc-client-dynamic-certification-test-plan", suite.Plan.Name)
	assert.Equal(t, &PlanVariant{ClientAuthType: "client_secret_basic", ResponseMode: "default"}, suite.Plan.Variant)
	assert.Nil(t, suite.Plan.Client)

	modules := builders[0].ModuleProviders()

	assert.Len(t, modules, 12)
	assert.ElementsMatch(t, slices.Collect(maps.Values(modules)), slices.Collect(maps.Keys(suite.Providers)))

	for id, client := range suite.Providers {
		assert.LessOrEqual(t, len(id), 32)

		require.NotNil(t, client.OAuth2)
		assert.Empty(t, client.OAuth2.ClientID)
		assert.Empty(t, client.OAuth2.ClientSecret)
	}

	assert.Equal(t, "RS256", suite.Providers[modules["oidcc-client-test-userinfo-signed"]].OAuth2.UserInfoSignedResponseAlg)
}
