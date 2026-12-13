// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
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

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc/conformance"
)

func TestOIDCConformanceFAPI2Suite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewOIDCConformanceFAPI2Suite())
}

func TestOIDCConformanceFAPI2GenerateRoundTrip(t *testing.T) {
	t.Setenv("SUITE_TMP_PATH", t.TempDir())

	require.NoError(t, oidcConformanceFAPI2Generate())

	plans, err := oidcConformanceReadPlans(oidcConformanceFAPI2PlansFile)
	require.NoError(t, err)

	require.Len(t, plans, 4)

	data, err := os.ReadFile(SuiteTmpPath(oidcConformanceFAPI2ClientsFile))
	require.NoError(t, err)

	clients := &oidcConformanceClients{}
	require.NoError(t, yaml.Unmarshal(data, clients))

	require.Len(t, clients.IdentityProviders.OIDC.Clients, 8)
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
				assert.Equal(t, !tc.mtls, client.DPoPBoundAccessTokens)
				assert.Equal(t, tc.mtls, client.TLSClientCertificateBoundAccessTokens)
			}

			if !tc.mtls {
				assert.Nil(t, tc.plan.Plan.MutualTLS)
				assert.Nil(t, tc.plan.Plan.MutualTLSAlternate)
				assert.Equal(t, "ES256", tc.plan.Plan.Client.DPOPSigningAlgorithm)

				for _, client := range tc.clients {
					assert.Equal(t, "private_key_jwt", client.TokenEndpointAuthMethod)
					assert.Equal(t, "", client.TLSClientAuthSubjectDN)
				}

				return
			}

			assert.Equal(t, "", tc.plan.Plan.Client.DPOPSigningAlgorithm)
			assert.Equal(t, "", tc.plan.Plan.ClientAlternate.DPOPSigningAlgorithm)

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

				assert.Equal(t, "tls_client_auth", tc.clients[i].TokenEndpointAuthMethod)
				assert.Equal(t, leaf.Subject.String(), tc.clients[i].TLSClientAuthSubjectDN)
			}
		})
	}

	raw := map[string]any{}
	require.NoError(t, yaml.Unmarshal(data, &raw))
	assert.NotContains(t, raw, "authentication_backend")

	_, err = os.Stat(SuiteTmpPath(oidcConformancePlansFile))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestOIDCConformanceFAPI2PortalMutualTLS(t *testing.T) {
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

func TestOIDCConformanceFAPI2ComposeFiles(t *testing.T) {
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
				"internal/suites/OIDCConformanceFAPI2/compose.yml",
				"internal/suites/example/compose/authelia/compose.backend.{}.yml",
				"internal/suites/example/compose/authelia/compose.frontend.{}.yml",
				"internal/suites/example/compose/nginx/backend/compose.yml",
				"internal/suites/example/compose/nginx/portal/compose.yml",
				"internal/suites/example/compose/smtp/compose.yml",
				"internal/suites/example/compose/redis/compose.yml",
				"internal/suites/example/compose/postgres/compose.yml",
				"internal/suites/OIDCConformance/compose.mongodb.yml",
			},
		},
		{
			"ShouldExcludeMongoDBWithHost",
			"mongodb.example.com",
			[]string{
				"internal/suites/compose.yml",
				"internal/suites/OIDCConformanceFAPI2/compose.yml",
				"internal/suites/example/compose/authelia/compose.backend.{}.yml",
				"internal/suites/example/compose/authelia/compose.frontend.{}.yml",
				"internal/suites/example/compose/nginx/backend/compose.yml",
				"internal/suites/example/compose/nginx/portal/compose.yml",
				"internal/suites/example/compose/smtp/compose.yml",
				"internal/suites/example/compose/redis/compose.yml",
				"internal/suites/example/compose/postgres/compose.yml",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, oidcConformanceFAPI2ComposeFiles(tc.host))
		})
	}
}

var conformanceFAPI2AcceptedWarnings = map[string]string{}

// OIDCConformanceFAPI2Suite runs the OpenID Foundation conformance suite's FAPI 2.0 Security Profile and
// Message Signing plans against Authelia.
type OIDCConformanceFAPI2Suite struct {
	*ConformanceSuite
}

// NewOIDCConformanceFAPI2Suite returns a new *OIDCConformanceFAPI2Suite.
func NewOIDCConformanceFAPI2Suite() *OIDCConformanceFAPI2Suite {
	return &OIDCConformanceFAPI2Suite{
		ConformanceSuite: NewConformanceSuite(oidcConformanceFAPI2SuiteName, oidcConformanceFAPI2PlansFile, conformanceFAPI2AcceptedWarnings),
	}
}

// TestFAPI2SecurityProfile runs the FAPI 2.0 Security Profile plan.
func (s *OIDCConformanceFAPI2Suite) TestFAPI2SecurityProfile() {
	s.assertPlan(conformance.NameFAPI2SecurityProfile)
}

// TestFAPI2MessageSigning runs the FAPI 2.0 Message Signing plan.
func (s *OIDCConformanceFAPI2Suite) TestFAPI2MessageSigning() {
	s.assertPlan(conformance.NameFAPI2MessageSigning)
}

// TestFAPI2SecurityProfileMutualTLS runs the FAPI 2.0 Security Profile plan with mutual TLS client authentication and
// certificate-bound tokens.
func (s *OIDCConformanceFAPI2Suite) TestFAPI2SecurityProfileMutualTLS() {
	s.assertPlan(conformance.NameFAPI2SecurityProfileMTLS)
}

// TestFAPI2MessageSigningMutualTLS runs the FAPI 2.0 Message Signing plan with mutual TLS client authentication and
// certificate-bound tokens.
func (s *OIDCConformanceFAPI2Suite) TestFAPI2MessageSigningMutualTLS() {
	s.assertPlan(conformance.NameFAPI2MessageSigningMTLS)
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
