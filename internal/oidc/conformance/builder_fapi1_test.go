// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package conformance

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/oidc"
)

func TestFAPI1Builders(t *testing.T) {
	suiteURL := &url.URL{Scheme: "https", Host: "conformance.example.com"}
	autheliaURL := &url.URL{Scheme: "https", Host: "auth.example.com"}
	mutualTLSURL := &url.URL{Scheme: "https", Host: "mtls.example.com"}

	builders := FAPI1Builders("4.40.0", "implicit", "one_factor", "authelia", suiteURL, autheliaURL, mutualTLSURL)

	require.Len(t, builders, 4)

	testCases := []struct {
		name     string
		builder  *FAPI1SuiteBuilder
		expected string
		auth     string
		response string
		method   string
		pushed   bool
		jarm     bool
		mtls     bool
	}{
		{"ShouldBuildMTLSByValue", builders[0], NameFAPI1AdvancedMTLSByValue, "mtls", "plain_response", "by_value", false, false, true},
		{"ShouldBuildMTLSPushedJARM", builders[1], NameFAPI1AdvancedMTLSPushedJARM, "mtls", "jarm", "pushed", true, true, true},
		{"ShouldBuildPrivateKeyJWTByValueJARM", builders[2], NameFAPI1AdvancedPrivateKeyJWTByValueJARM, "private_key_jwt", "jarm", "by_value", false, true, false},
		{"ShouldBuildPrivateKeyJWTPushed", builders[3], NameFAPI1AdvancedPrivateKeyJWTPushed, "private_key_jwt", "plain_response", "pushed", true, false, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.builder.Name())
			assert.Equal(t, tc.mtls, tc.builder.MutualTLS)
			assert.Equal(t, tc.pushed, tc.builder.Pushed)
			assert.Equal(t, tc.jarm, tc.builder.JARM)

			suite, err := tc.builder.Build()
			require.NoError(t, err)

			assert.Equal(t, tc.expected, suite.Name)
			assert.Equal(t, "fapi1-advanced-final-test-plan", suite.Plan.Name)
			assert.Equal(t, &PlanVariant{
				ClientAuthType:         tc.auth,
				FAPIProfile:            "plain_fapi",
				FAPIResponseMode:       tc.response,
				FAPI1AuthRequestMethod: tc.method,
			}, suite.Plan.Variant)

			assert.Equal(t, "https://mtls.example.com/api/oidc/userinfo", suite.Plan.Resource.ResourceURL)
			assert.Equal(t, "https://auth.example.com/.well-known/openid-configuration", suite.Plan.Server.DiscoveryURL)

			require.NotNil(t, suite.Plan.MutualTLS)
			require.NotNil(t, suite.Plan.MutualTLSAlternate)
			assert.Len(t, suite.TrustAnchors, 1)

			require.NotNil(t, suite.Plan.Client)
			require.NotNil(t, suite.Plan.ClientAlternate)
			assert.Equal(t, "", suite.Plan.Client.DPOPSigningAlgorithm)
			assert.Equal(t, "", suite.Plan.ClientAlternate.DPOPSigningAlgorithm)

			require.Len(t, suite.Clients, 2)

			for i, client := range suite.Clients {
				assert.Equal(t, oidc.SecurityProfileFAPI1Advanced, client.SecurityProfile)
				assert.False(t, client.Public)
				assert.True(t, client.TLSClientCertificateBoundAccessTokens)
				assert.False(t, client.DPoPBoundAccessTokens)
				assert.True(t, client.DisableRefreshTokenRotation)
				assert.True(t, client.RequireSignedRequestObject)
				assert.True(t, client.RequireRequestObjectAudienceAndLifetime)
				assert.True(t, client.RequestObjectJWTValidationHeaderAllowEmptyType)
				assert.Equal(t, "PS256", client.IDTokenSignedResponseAlg)
				assert.Equal(t, tc.pushed, client.RequirePushedAuthorizationRequests)
				assert.Equal(t, tc.pushed, client.RequirePKCE)

				if tc.pushed {
					assert.Equal(t, "S256", client.PKCEChallengeMethod)
				} else {
					assert.Equal(t, "", client.PKCEChallengeMethod)
				}

				if tc.jarm {
					assert.Equal(t, []string{"authorization_code", "refresh_token"}, client.GrantTypes)
					assert.Equal(t, []string{"code"}, client.ResponseTypes)
					assert.Equal(t, []string{"jwt"}, client.ResponseModes)
					assert.Equal(t, "PS256", client.AuthorizationSignedResponseAlg)
				} else {
					assert.Equal(t, []string{"authorization_code", "implicit", "refresh_token"}, client.GrantTypes)
					assert.Equal(t, []string{"code id_token"}, client.ResponseTypes)
					assert.Equal(t, []string{"fragment"}, client.ResponseModes)
					assert.Equal(t, "", client.AuthorizationSignedResponseAlg)
				}

				if tc.mtls {
					assert.Equal(t, "tls_client_auth", client.TokenEndpointAuthMethod)
					assert.NotEqual(t, "", client.TLSClientAuthSubjectDN)
					assert.False(t, client.ClientAssertionJWTValidationHeaderAllowEmptyType)
				} else {
					assert.Equal(t, "private_key_jwt", client.TokenEndpointAuthMethod)
					assert.Equal(t, "", client.TLSClientAuthSubjectDN)
					assert.True(t, client.ClientAssertionJWTValidationHeaderAllowEmptyType)
					assert.Equal(t, []string{"client-authentication+jwt", "JWT"}, client.ClientAssertionJWTValidationHeaderAllowTypes)
				}

				if i == 0 {
					assert.Equal(t, "PS256", client.RequestObjectSigningAlg)
				} else {
					assert.Equal(t, "ES256", client.RequestObjectSigningAlg)
				}
			}

			data, err := json.Marshal(suite.Plan.Variant)
			require.NoError(t, err)

			assert.Contains(t, string(data), `"fapi_auth_request_method":"`+tc.method+`"`)
			assert.NotContains(t, string(data), "sender_constrain")
			assert.NotContains(t, string(data), "fapi_request_method")
			assert.NotContains(t, string(data), "authorization_request_type")
			assert.NotContains(t, string(data), "openid")
		})
	}
}
