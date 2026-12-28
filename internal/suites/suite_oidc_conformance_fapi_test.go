// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.yaml.in/yaml/v4"

	"github.com/authelia/authelia/v4/internal/configuration"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/configuration/validator"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/oidc/conformance"
)

func TestOIDCConformanceFAPISuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewOIDCConformanceFAPISuite())
}

func TestOIDCConformanceFAPIGenerateRoundTrip(t *testing.T) {
	t.Setenv("SUITE_TMP_PATH", t.TempDir())

	require.NoError(t, oidcConformanceFAPIGenerate())

	plans, err := oidcConformanceReadPlans(oidcConformanceFAPIPlansFile)
	require.NoError(t, err)

	require.Len(t, plans, 10)

	data, err := os.ReadFile(SuiteTmpPath(oidcConformanceFAPIClientsFile))
	require.NoError(t, err)

	clients := &oidcConformanceClients{}
	require.NoError(t, yaml.Unmarshal(data, clients))

	require.Len(t, clients.IdentityProviders.OIDC.Clients, 20)
	require.NotNil(t, clients.IdentityProviders.OIDC.MTLS)

	anchors := x509.NewCertPool()
	require.True(t, anchors.AppendCertsFromPEM([]byte(clients.IdentityProviders.OIDC.MTLS.TrustAnchors)))

	testCases := []struct {
		name      string
		plan      OIDCConformancePlanFile
		clients   []schema.IdentityProvidersOpenIDConnectClient
		expected  string
		planName  string
		signed    bool
		mtls      bool
		auth      string
		resource  string
		constrain string
	}{
		{"ShouldGenerateSecurityProfile", plans[0], clients.IdentityProviders.OIDC.Clients[0:2], conformance.NameFAPI2SecurityProfile, "fapi2-security-profile-final-test-plan", false, false, "private_key_jwt", "https://login.example.com:8080/api/oidc/userinfo", "dpop"},
		{"ShouldGenerateMessageSigning", plans[1], clients.IdentityProviders.OIDC.Clients[2:4], conformance.NameFAPI2MessageSigning, "fapi2-message-signing-final-test-plan", true, false, "private_key_jwt", "https://login.example.com:8080/api/oidc/userinfo", "dpop"},
		{"ShouldGenerateSecurityProfileMutualTLS", plans[2], clients.IdentityProviders.OIDC.Clients[4:6], conformance.NameFAPI2SecurityProfileMTLS, "fapi2-security-profile-final-test-plan", false, true, "mtls", "https://mtls.example.com:8080/api/oidc/userinfo", "mtls"},
		{"ShouldGenerateMessageSigningMutualTLS", plans[3], clients.IdentityProviders.OIDC.Clients[6:8], conformance.NameFAPI2MessageSigningMTLS, "fapi2-message-signing-final-test-plan", true, true, "mtls", "https://mtls.example.com:8080/api/oidc/userinfo", "mtls"},
		{"ShouldGenerateSecurityProfilePrivateKeyJWTWithMutualTLS", plans[4], clients.IdentityProviders.OIDC.Clients[8:10], conformance.NameFAPI2SecurityProfileJWTMTLS, "fapi2-security-profile-final-test-plan", false, true, "private_key_jwt", "https://mtls.example.com:8080/api/oidc/userinfo", "mtls"},
		{"ShouldGenerateSecurityProfileMutualTLSWithDPoP", plans[5], clients.IdentityProviders.OIDC.Clients[10:12], conformance.NameFAPI2SecurityProfileMTLSDPoP, "fapi2-security-profile-final-test-plan", false, true, "mtls", "https://login.example.com:8080/api/oidc/userinfo", "dpop"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.plan.Name)
			assert.Equal(t, tc.planName, tc.plan.PlanName)
			require.NotNil(t, tc.plan.Variant)
			assert.Equal(t, tc.constrain, tc.plan.Variant.SenderConstrain)
			assert.Equal(t, tc.auth, tc.plan.Variant.ClientAuthType)
			require.NotNil(t, tc.plan.Plan.Client)
			require.NotNil(t, tc.plan.Plan.ClientAlternate)
			require.NotNil(t, tc.plan.Plan.Resource)
			assert.Equal(t, tc.resource, tc.plan.Plan.Resource.ResourceURL)
			assert.Equal(t, "https://login.example.com:8080/.well-known/openid-configuration", tc.plan.Plan.Server.DiscoveryURL)

			assert.Equal(t, tc.plan.Plan.Client.ID, tc.clients[0].ID)
			assert.Equal(t, tc.plan.Plan.ClientAlternate.ID, tc.clients[1].ID)

			for _, client := range tc.clients {
				assert.Equal(t, tc.signed, client.RequireSignedRequestObject)
				assert.Equal(t, tc.signed, client.RequireRequestObjectAudienceAndLifetime)
				assert.Equal(t, tc.signed, client.RequestObjectJWTValidationHeaderAllowEmptyType)
				assert.Equal(t, tc.constrain == "dpop", client.DPoPBoundAccessTokens)
				assert.Equal(t, tc.constrain == "mtls", client.TLSClientCertificateBoundAccessTokens)
			}

			alg := ""

			if tc.constrain == "dpop" {
				alg = "ES256"
			}

			assert.Equal(t, alg, tc.plan.Plan.Client.DPOPSigningAlgorithm)
			assert.Equal(t, alg, tc.plan.Plan.ClientAlternate.DPOPSigningAlgorithm)

			if !tc.mtls {
				assert.Nil(t, tc.plan.Plan.MutualTLS)
				assert.Nil(t, tc.plan.Plan.MutualTLSAlternate)

				for _, client := range tc.clients {
					assert.Equal(t, "private_key_jwt", client.TokenEndpointAuthMethod)
					assert.Equal(t, "", client.TLSClientAuthSubjectDN)
				}

				return
			}

			for i, mtls := range []*conformance.PlanMutualTLS{tc.plan.Plan.MutualTLS, tc.plan.Plan.MutualTLSAlternate} {
				require.NotNil(t, mtls)
				assert.NotEmpty(t, mtls.Key)
				assert.Contains(t, clients.IdentityProviders.OIDC.MTLS.TrustAnchors, mtls.CertificateAuthority)

				block, _ := pem.Decode([]byte(mtls.Certificate))
				require.NotNil(t, block)

				leaf, err := x509.ParseCertificate(block.Bytes)
				require.NoError(t, err)

				_, err = leaf.Verify(x509.VerifyOptions{Roots: anchors, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}})
				require.NoError(t, err)

				if tc.auth != "mtls" {
					assert.Equal(t, tc.auth, tc.clients[i].TokenEndpointAuthMethod)
					assert.Equal(t, "", tc.clients[i].TLSClientAuthSubjectDN)

					continue
				}

				assert.Equal(t, "tls_client_auth", tc.clients[i].TokenEndpointAuthMethod)
				assert.Equal(t, leaf.Subject.String(), tc.clients[i].TLSClientAuthSubjectDN)
			}
		})
	}

	raw := map[string]any{}
	require.NoError(t, yaml.Unmarshal(data, &raw))
	assert.NotContains(t, raw, "authentication_backend")

	_, err = os.Stat(SuiteTmpPath(oidcConformanceOPPlansFile))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestOIDCConformanceFAPIGenerateFAPI1(t *testing.T) {
	t.Setenv("SUITE_TMP_PATH", t.TempDir())

	require.NoError(t, oidcConformanceFAPIGenerate())

	plans, err := oidcConformanceReadPlans(oidcConformanceFAPIPlansFile)
	require.NoError(t, err)

	require.Len(t, plans, 10)

	data, err := os.ReadFile(SuiteTmpPath(oidcConformanceFAPIClientsFile))
	require.NoError(t, err)

	clients := &oidcConformanceClients{}
	require.NoError(t, yaml.Unmarshal(data, clients))

	require.Len(t, clients.IdentityProviders.OIDC.Clients, 20)

	testCases := []struct {
		name     string
		plan     OIDCConformancePlanFile
		clients  []schema.IdentityProvidersOpenIDConnectClient
		expected string
		auth     string
		response string
		method   string
	}{
		{"ShouldGenerateMTLSByValue", plans[6], clients.IdentityProviders.OIDC.Clients[12:14], conformance.NameFAPI1AdvancedMTLSByValue, "mtls", "plain_response", "by_value"},
		{"ShouldGenerateMTLSPushedJARM", plans[7], clients.IdentityProviders.OIDC.Clients[14:16], conformance.NameFAPI1AdvancedMTLSPushedJARM, "mtls", "jarm", "pushed"},
		{"ShouldGeneratePrivateKeyJWTByValueJARM", plans[8], clients.IdentityProviders.OIDC.Clients[16:18], conformance.NameFAPI1AdvancedPrivateKeyJWTByValueJARM, "private_key_jwt", "jarm", "by_value"},
		{"ShouldGeneratePrivateKeyJWTPushed", plans[9], clients.IdentityProviders.OIDC.Clients[18:20], conformance.NameFAPI1AdvancedPrivateKeyJWTPushed, "private_key_jwt", "plain_response", "pushed"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.plan.Name)
			assert.Equal(t, "fapi1-advanced-final-test-plan", tc.plan.PlanName)
			require.NotNil(t, tc.plan.Variant)
			assert.Equal(t, tc.auth, tc.plan.Variant.ClientAuthType)
			assert.Equal(t, tc.response, tc.plan.Variant.FAPIResponseMode)
			assert.Equal(t, tc.method, tc.plan.Variant.FAPI1AuthRequestMethod)
			assert.Equal(t, "https://mtls.example.com:8080/api/oidc/userinfo", tc.plan.Plan.Resource.ResourceURL)
			assert.Equal(t, tc.plan.Plan.Client.ID, tc.clients[0].ID)
			assert.Equal(t, tc.plan.Plan.ClientAlternate.ID, tc.clients[1].ID)
			assert.NotNil(t, tc.plan.Plan.MutualTLS)
			assert.NotNil(t, tc.plan.Plan.MutualTLSAlternate)
			assert.Contains(t, clients.IdentityProviders.OIDC.MTLS.TrustAnchors, tc.plan.Plan.MutualTLS.CertificateAuthority)
		})
	}
}

func TestOIDCConformanceFAPIGeneratedClientsShouldValidate(t *testing.T) {
	t.Setenv("SUITE_TMP_PATH", t.TempDir())

	require.NoError(t, oidcConformanceFAPIGenerate())

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)

	material := strings.Repeat("a", 32)

	provider, err := yaml.Marshal(map[string]any{
		"server": map[string]any{
			"headers": map[string]any{
				"trusted_proxies": map[string]any{"enable": true, "networks": []string{"192.168.0.100/32"}},
			},
		},
		"session": map[string]any{
			"secret": material,
			"cookies": []map[string]any{
				{"domain": "example.com", "authelia_url": "https://login.example.com:8080"},
			},
		},
		"identity_providers": map[string]any{
			"oidc": map[string]any{
				"hmac_secret": material,
				"dpop":        map[string]any{"enabled": true, "nonce_enforced": true},
				"mtls": map[string]any{
					"enabled":        true,
					"implementation": "nginx",
					"endpoint_aliases": []map[string]any{
						{"issuer": "https://login.example.com:8080", "url": "https://mtls.example.com:8080"},
					},
				},
				"jwks": []map[string]any{
					{"key_id": "rs256", "key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))},
					{"key_id": "ps256", "algorithm": "PS256", "key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))},
				},
			},
		},
	})
	require.NoError(t, err)

	val := schema.NewStructValidator()

	keys, config, err := configuration.Load(val, configuration.NewBytesSource(provider), configuration.NewFileSource(SuiteTmpPath(oidcConformanceFAPIClientsFile)))
	require.NoError(t, err)

	validator.ValidateKeys(keys, configuration.GetMultiKeyMappedDeprecationKeys(), configuration.DefaultEnvPrefix, val)

	assert.Empty(t, val.Errors())

	require.NotNil(t, config.IdentityProviders.OIDC)
	require.Len(t, config.IdentityProviders.OIDC.Clients, 20)

	validator.ValidateIdentityProviders(validator.NewValidateCtx(), config, val)

	assert.Empty(t, val.Errors())

	oidcProvider, err := oidc.NewOpenIDConnectProvider(config, nil, nil)

	require.NoError(t, err)
	assert.NotNil(t, oidcProvider)
}

func TestOIDCConformanceFAPIPortalMutualTLS(t *testing.T) {
	data, err := os.ReadFile("example/compose/nginx/portal/nginx.conf")
	require.NoError(t, err)

	servers := nginxTestServerBlocks(string(data))

	var mtls []string

	for _, server := range servers {
		if strings.Contains(server, `server_name ~^mtls\.example([0-9])*\.com$;`) {
			mtls = append(mtls, server)
		}
	}

	require.Len(t, mtls, 1)

	testCases := []struct {
		name     string
		servers  []string
		expected string
	}{
		{"ShouldForwardTheCertificateOnTheMutualTLSHost", mtls, "proxy_set_header  SSL-Client-Cert $ssl_client_escaped_cert;"},
		{"ShouldClearTheCertificateOnEveryOtherHost", slices.DeleteFunc(slices.Clone(servers), func(server string) bool { return server == mtls[0] }), `SSL-Client-Cert "";`},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var checked int

			for _, server := range tc.servers {
				for _, location := range nginxTestLocationBlocks(server) {
					if !regexp.MustCompile(`proxy_pass\s+\$(backend_endpoint|metrics_endpoint|upstream_authelia);`).MatchString(location) {
						continue
					}

					checked++

					assert.Contains(t, location, tc.expected)
					assert.Equal(t, 1, strings.Count(location, "SSL-Client-Cert"))
				}
			}

			assert.NotZero(t, checked)
		})
	}

	assert.Contains(t, mtls[0], "ssl_verify_client optional_no_ca;")
	assert.Contains(t, mtls[0], "ssl_ciphers         ECDHE-RSA-AES128-GCM-SHA256:ECDHE-RSA-AES256-GCM-SHA384;")
	assert.Contains(t, mtls[0], "ssl_protocols       TLSv1.2 TLSv1.3;")
	assert.Contains(t, mtls[0], "ssl_prefer_server_ciphers on;")

	compose, err := os.ReadFile("example/compose/nginx/portal/compose.yml")
	require.NoError(t, err)

	assert.Contains(t, string(compose), "- mtls.example.com\n")
}

func TestOIDCConformanceFAPIComposeFiles(t *testing.T) {
	testCases := []struct {
		name     string
		host     string
		expected []string
	}{
		{
			"ShouldIncludeMongoDBWhenNoHost",
			"",
			[]string{
				"internal/suites/compose.yml",
				"internal/suites/OIDCConformanceFAPI/compose.yml",
				"internal/suites/example/compose/authelia/compose.backend.{}.yml",
				"internal/suites/example/compose/authelia/compose.frontend.{}.yml",
				"internal/suites/example/compose/nginx/backend/compose.yml",
				"internal/suites/example/compose/nginx/portal/compose.yml",
				"internal/suites/example/compose/oidc-conformance/compose.yml",
				"internal/suites/example/compose/smtp/compose.yml",
				"internal/suites/example/compose/redis/compose.yml",
				"internal/suites/example/compose/postgres/compose.yml",
				"internal/suites/OIDCConformanceOP/compose.mongodb.yml",
			},
		},
		{
			"ShouldExcludeMongoDBWithHost",
			"mongodb.example.com",
			[]string{
				"internal/suites/compose.yml",
				"internal/suites/OIDCConformanceFAPI/compose.yml",
				"internal/suites/example/compose/authelia/compose.backend.{}.yml",
				"internal/suites/example/compose/authelia/compose.frontend.{}.yml",
				"internal/suites/example/compose/nginx/backend/compose.yml",
				"internal/suites/example/compose/nginx/portal/compose.yml",
				"internal/suites/example/compose/oidc-conformance/compose.yml",
				"internal/suites/example/compose/smtp/compose.yml",
				"internal/suites/example/compose/redis/compose.yml",
				"internal/suites/example/compose/postgres/compose.yml",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, oidcConformanceFAPIComposeFiles(tc.host))
		})
	}
}

var conformanceFAPIAcceptedWarnings = map[string]string{
	// CheckForUnexpectedClaimsInIdToken (OIDCC-5.1).
	"fapi2-security-profile-final-test-claims-parameter-identity-claims": "The ID Token carries the sid claim defined by OpenID Connect Front-Channel Logout 1.0 and Back-Channel Logout 1.0, which the suite does not recognize as a known claim",
}

// OIDCConformanceFAPISuite runs the OpenID Foundation conformance suite's FAPI 2.0 Security Profile,
// FAPI 2.0 Message Signing and FAPI 1.0 Advanced plans against Authelia.
type OIDCConformanceFAPISuite struct {
	*ConformanceSuite
}

// NewOIDCConformanceFAPISuite returns a new *OIDCConformanceFAPISuite.
func NewOIDCConformanceFAPISuite() *OIDCConformanceFAPISuite {
	return &OIDCConformanceFAPISuite{
		ConformanceSuite: NewConformanceSuite(oidcConformanceFAPISuiteName, oidcConformanceFAPIPlansFile, conformanceFAPIAcceptedWarnings),
	}
}

// TestFAPI2SecurityProfile runs the FAPI 2.0 Security Profile plan.
func (s *OIDCConformanceFAPISuite) TestFAPI2SecurityProfile() {
	s.assertPlan(conformance.NameFAPI2SecurityProfile)
}

// TestFAPI2MessageSigning runs the FAPI 2.0 Message Signing plan.
func (s *OIDCConformanceFAPISuite) TestFAPI2MessageSigning() {
	s.assertPlan(conformance.NameFAPI2MessageSigning)
}

// TestFAPI2SecurityProfileMutualTLS runs the FAPI 2.0 Security Profile plan with mutual TLS client authentication and
// certificate-bound tokens.
func (s *OIDCConformanceFAPISuite) TestFAPI2SecurityProfileMutualTLS() {
	s.assertPlan(conformance.NameFAPI2SecurityProfileMTLS)
}

// TestFAPI2MessageSigningMutualTLS runs the FAPI 2.0 Message Signing plan with mutual TLS client authentication and
// certificate-bound tokens.
func (s *OIDCConformanceFAPISuite) TestFAPI2MessageSigningMutualTLS() {
	s.assertPlan(conformance.NameFAPI2MessageSigningMTLS)
}

func (s *OIDCConformanceFAPISuite) TestFAPI2SecurityProfilePrivateKeyJWTWithMutualTLS() {
	s.assertPlan(conformance.NameFAPI2SecurityProfileJWTMTLS)
}

func (s *OIDCConformanceFAPISuite) TestFAPI2SecurityProfileMutualTLSWithDPoP() {
	s.assertPlan(conformance.NameFAPI2SecurityProfileMTLSDPoP)
}

// TestFAPI1AdvancedMTLSByValue runs the FAPI 1.0 Advanced plan with mutual TLS client authentication, requests by value
// and plain responses.
func (s *OIDCConformanceFAPISuite) TestFAPI1AdvancedMTLSByValue() {
	s.assertPlan(conformance.NameFAPI1AdvancedMTLSByValue)
}

// TestFAPI1AdvancedMTLSPushedJARM runs the FAPI 1.0 Advanced plan with mutual TLS client authentication, pushed
// authorization requests and JARM responses.
func (s *OIDCConformanceFAPISuite) TestFAPI1AdvancedMTLSPushedJARM() {
	s.assertPlan(conformance.NameFAPI1AdvancedMTLSPushedJARM)
}

// TestFAPI1AdvancedPrivateKeyJWTByValueJARM runs the FAPI 1.0 Advanced plan with private_key_jwt client authentication,
// requests by value and JARM responses.
func (s *OIDCConformanceFAPISuite) TestFAPI1AdvancedPrivateKeyJWTByValueJARM() {
	s.assertPlan(conformance.NameFAPI1AdvancedPrivateKeyJWTByValueJARM)
}

// TestFAPI1AdvancedPrivateKeyJWTPushed runs the FAPI 1.0 Advanced plan with private_key_jwt client authentication,
// pushed authorization requests and plain responses.
func (s *OIDCConformanceFAPISuite) TestFAPI1AdvancedPrivateKeyJWTPushed() {
	s.assertPlan(conformance.NameFAPI1AdvancedPrivateKeyJWTPushed)
}

func nginxTestServerBlocks(conf string) []string {
	return nginxTestBlocks(conf, regexp.MustCompile(`(?m)^\s*server\s*\{\s*$`))
}

func nginxTestLocationBlocks(server string) []string {
	return nginxTestBlocks(server, regexp.MustCompile(`(?m)^\s*location\s+[^{]*\{\s*$`))
}

func nginxTestBlocks(conf string, start *regexp.Regexp) (blocks []string) {
	for _, loc := range start.FindAllStringIndex(conf, -1) {
		depth := 0

		for i := loc[0]; i < len(conf); i++ {
			switch conf[i] {
			case '{':
				depth++
			case '}':
				depth--
			}

			if depth == 0 && conf[i] == '}' {
				blocks = append(blocks, conf[loc[0]:i+1])

				break
			}
		}
	}

	return blocks
}
