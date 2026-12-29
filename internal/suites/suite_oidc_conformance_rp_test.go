// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"crypto/rand"
	"crypto/rsa"
	"net"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.yaml.in/yaml/v4"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/configuration/validator"
	"github.com/authelia/authelia/v4/internal/oidc/conformance"
)

func TestOIDCConformanceRPSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewOIDCConformanceRPSuite())
}

func TestOIDCConformanceRPGenerateRoundTrip(t *testing.T) {
	t.Setenv("SUITE_TMP_PATH", t.TempDir())

	require.NoError(t, oidcConformanceRPGenerate())

	plans, err := oidcConformanceReadPlans(oidcConformanceRPPlansFile)
	require.NoError(t, err)

	expected := map[string]struct{ plan, responseType string }{
		conformance.NameRelyingPartyImplicitIDToken:      {"oidcc-client-implicit-certification-test-plan", "id_token"},
		conformance.NameRelyingPartyImplicitIDTokenToken: {"oidcc-client-implicit-certification-test-plan", "id_token token"},
		conformance.NameRelyingPartyHybridIDToken:        {"oidcc-client-hybrid-certification-test-plan", "code id_token"},
		conformance.NameRelyingPartyHybridToken:          {"oidcc-client-hybrid-certification-test-plan", "code token"},
		conformance.NameRelyingPartyHybridIDTokenToken:   {"oidcc-client-hybrid-certification-test-plan", "code id_token token"},
		conformance.NameRelyingPartyBackChannelLogout:    {"oidcc-client-back-channel-logout-rp-basic", ""},
		conformance.NameRelyingPartyFrontChannelLogout:   {"oidcc-client-front-channel-logout-rp-basic", ""},
		conformance.NameRelyingPartyRPInitiatedLogout:    {"oidcc-client-rp-initiated-logout-rp-basic", ""},
		conformance.NameRelyingPartyBasic:                {"oidcc-client-basic-certification-test-plan", ""},
		conformance.NameRelyingPartyBasicFormPost:        {"oidcc-client-formpost-basic-certification-test-plan", ""},
		conformance.NameRelyingPartyConfig:               {"oidcc-client-config-certification-test-plan", ""},
		conformance.NameRelyingPartyInitiateLogin:        {"oidcc-client-test-3rd-party-init-login-test-plan", ""},
	}

	require.Len(t, plans, len(expected))

	data, err := os.ReadFile(SuiteTmpPath(oidcConformanceRPClientsFile))
	require.NoError(t, err)

	clients := &oidcConformanceClients{}
	require.NoError(t, yaml.Unmarshal(data, clients))

	providers := clients.AuthenticationBackend.IdentityProviders.Clients

	assert.Len(t, providers, len(expected)+len(conformance.RelyingPartyDiscoveryModules))

	require.Len(t, clients.IdentityProviders.OIDC.Clients, 1)
	assert.Equal(t, conformanceDownstreamClientID, clients.IdentityProviders.OIDC.Clients[0].ID)

	for _, plan := range plans {
		want, ok := expected[plan.Name]
		require.Truef(t, ok, "unexpected profile '%s'", plan.Name)

		assert.Equal(t, want.plan, plan.PlanName)
		assert.Equal(t, want.responseType, plan.ResponseType)
		assert.Equal(t, "conformance-"+plan.Name, plan.Provider)

		require.NotNil(t, plan.Variant)
		assert.Equal(t, "static_client", plan.Variant.ClientRegistration)
		assert.Equal(t, "plain_http_request", plan.Variant.RequestType)

		require.NotNil(t, plan.Plan.Client)
		require.Contains(t, providers, plan.Provider)

		provider := providers[plan.Provider].OAuth2
		require.NotNil(t, provider)

		assert.Equal(t, want.responseType, provider.ResponseType)

		if want.responseType != "" {
			assert.Equal(t, "fragment", provider.ResponseMode)
		}

		assert.Equal(t, plan.Plan.Client.ID, provider.ClientID)
		assert.Equal(t, plan.Plan.Client.Secret, provider.ClientSecret)
		assert.Equal(t, oidcConformanceBaseURL+"/test/a/"+plan.Plan.Alias+"/", provider.Issuer)
		assert.Equal(t, oidcConformanceAutheliaURL+"/api/identity/"+plan.Provider+"/callback", plan.Plan.Client.RedirectURI)

		if plan.Name == conformance.NameRelyingPartyConfig {
			assert.Len(t, plan.ModuleProviders, len(conformance.RelyingPartyDiscoveryModules))
		} else {
			assert.Empty(t, plan.ModuleProviders)
		}

		for module, id := range plan.ModuleProviders {
			require.Containsf(t, providers, id, "the '%s' module's provider is not in the generated configuration", module)

			own := providers[id].OAuth2
			require.NotNil(t, own)

			assert.Equal(t, provider.Issuer, own.Issuer)
			assert.Equal(t, provider.ClientID, own.ClientID)
			assert.Equal(t, provider.ClientSecret, own.ClientSecret)
		}
	}
}

func TestConformanceDownstreamClientIsAcceptedByAuthelia(t *testing.T) {
	_, network, err := net.ParseCIDR("192.168.0.0/16")
	require.NoError(t, err)

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	config := &schema.Configuration{}
	config.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{
		HMACSecret:             "abc123abc123abc123abc123abc123abc123",
		JSONWebKeys:            []schema.JWK{{Key: key}},
		SpecialUseAddressGuard: schema.IdentityProvidersOpenIDConnectSpecialUseAddressGuard{AllowedNetworks: []*net.IPNet{network}},
		Clients:                []schema.IdentityProvidersOpenIDConnectClient{newConformanceDownstreamClient()},
	}

	val := schema.NewStructValidator()

	validator.ValidateIdentityProviders(validator.NewValidateCtx(), config, val)

	assert.Empty(t, val.Errors())

	for _, warning := range val.Warnings() {
		assert.NotContains(t, warning.Error(), conformanceDownstreamClientID)
	}
}

type OIDCConformanceRPSuite struct {
	*ConformanceSuite

	downstream *conformanceDownstream
}

func (s *OIDCConformanceRPSuite) SetupSuite() {
	s.Require().NoError(s.downstream.Start())
	s.ConformanceSuite.SetupSuite()
}

func (s *OIDCConformanceRPSuite) TearDownSuite() {
	s.ConformanceSuite.TearDownSuite()
	s.downstream.Stop()
}

func NewOIDCConformanceRPSuite() *OIDCConformanceRPSuite {
	s := &OIDCConformanceRPSuite{
		ConformanceSuite: NewConformanceSuite(oidcConformanceRPSuiteName, oidcConformanceRPPlansFile, nil),
		downstream:       &conformanceDownstream{},
	}

	s.observer = s.downstream

	return s
}

func (s *OIDCConformanceRPSuite) TestImplicitIDToken() {
	s.assertPlan(conformance.NameRelyingPartyImplicitIDToken)
}

func (s *OIDCConformanceRPSuite) TestImplicitIDTokenToken() {
	s.assertPlan(conformance.NameRelyingPartyImplicitIDTokenToken)
}

func (s *OIDCConformanceRPSuite) TestHybridIDToken() {
	s.assertPlan(conformance.NameRelyingPartyHybridIDToken)
}

func (s *OIDCConformanceRPSuite) TestHybridToken() {
	s.assertPlan(conformance.NameRelyingPartyHybridToken)
}

func (s *OIDCConformanceRPSuite) TestHybridIDTokenToken() {
	s.assertPlan(conformance.NameRelyingPartyHybridIDTokenToken)
}

func (s *OIDCConformanceRPSuite) TestBackChannelLogout() {
	s.assertPlan(conformance.NameRelyingPartyBackChannelLogout)
}

func (s *OIDCConformanceRPSuite) TestFrontChannelLogout() {
	s.assertPlan(conformance.NameRelyingPartyFrontChannelLogout)
}

func (s *OIDCConformanceRPSuite) TestRPInitiatedLogout() {
	s.assertPlan(conformance.NameRelyingPartyRPInitiatedLogout)
}

func (s *OIDCConformanceRPSuite) TestBasic() {
	s.assertPlan(conformance.NameRelyingPartyBasic)
}

func (s *OIDCConformanceRPSuite) TestBasicFormPost() {
	s.assertPlan(conformance.NameRelyingPartyBasicFormPost)
}

func (s *OIDCConformanceRPSuite) TestConfig() {
	s.assertPlan(conformance.NameRelyingPartyConfig)
}

func (s *OIDCConformanceRPSuite) TestDynamic() {
	if !oidcConformanceRPDynamic {
		s.T().Skip("Authelia doesn't support dynamic client registration")
	}

	s.assertPlan(conformance.NameRelyingPartyDynamic)
}

func (s *OIDCConformanceRPSuite) TestInitiateLogin() {
	s.assertPlan(conformance.NameRelyingPartyInitiateLogin)
}
