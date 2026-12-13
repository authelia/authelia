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

	byValueGrants := []string{"authorization_code", "implicit", "refresh_token"}
	jarmGrants := []string{"authorization_code", "refresh_token"}
	jwtAssertionTypes := []string{"client-authentication+jwt", "JWT"}

	testCases := []struct {
		Name                    string
		Builder                 *FAPI1SuiteBuilder
		Expected                string
		Auth                    string
		Response                string
		Method                  string
		Pushed                  bool
		JARM                    bool
		MTLS                    bool
		PKCEChallengeMethod     string
		GrantTypes              []string
		ResponseTypes           []string
		ResponseModes           []string
		AuthorizationSignedAlg  string
		SubjectDN               bool
		AssertionAllowEmptyType bool
		AssertionAllowTypes     []string
	}{
		{"ShouldBuildMTLSByValue", builders[0], NameFAPI1AdvancedMTLSByValue, "mtls", "plain_response", "by_value", false, false, true, "", byValueGrants, []string{"code id_token"}, []string{"fragment"}, "", true, false, nil},
		{"ShouldBuildMTLSPushedJARM", builders[1], NameFAPI1AdvancedMTLSPushedJARM, "mtls", "jarm", "pushed", true, true, true, "S256", jarmGrants, []string{"code"}, []string{"jwt"}, "PS256", true, false, nil},
		{"ShouldBuildPrivateKeyJWTByValueJARM", builders[2], NameFAPI1AdvancedPrivateKeyJWTByValueJARM, "private_key_jwt", "jarm", "by_value", false, true, false, "", jarmGrants, []string{"code"}, []string{"jwt"}, "PS256", false, true, jwtAssertionTypes},
		{"ShouldBuildPrivateKeyJWTPushed", builders[3], NameFAPI1AdvancedPrivateKeyJWTPushed, "private_key_jwt", "plain_response", "pushed", true, false, false, "S256", byValueGrants, []string{"code id_token"}, []string{"fragment"}, "", false, true, jwtAssertionTypes},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, tc.Builder.Name())
			assert.Equal(t, tc.MTLS, tc.Builder.MutualTLS)
			assert.Equal(t, tc.Pushed, tc.Builder.Pushed)
			assert.Equal(t, tc.JARM, tc.Builder.JARM)

			suite, err := tc.Builder.Build()
			require.NoError(t, err)

			assert.Equal(t, tc.Expected, suite.Name)
			assert.Equal(t, "fapi1-advanced-final-test-plan", suite.Plan.Name)
			assert.Equal(t, &PlanVariant{
				ClientAuthType:         tc.Auth,
				FAPIProfile:            "plain_fapi",
				FAPIResponseMode:       tc.Response,
				FAPI1AuthRequestMethod: tc.Method,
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
				assert.Equal(t, tc.Pushed, client.RequirePushedAuthorizationRequests)
				assert.Equal(t, tc.Pushed, client.RequirePKCE)
				assert.Equal(t, tc.PKCEChallengeMethod, client.PKCEChallengeMethod)
				assert.Equal(t, tc.GrantTypes, client.GrantTypes)
				assert.Equal(t, tc.ResponseTypes, client.ResponseTypes)
				assert.Equal(t, tc.ResponseModes, client.ResponseModes)
				assert.Equal(t, tc.AuthorizationSignedAlg, client.AuthorizationSignedResponseAlg)
				assert.Equal(t, tc.Auth == "mtls", client.TokenEndpointAuthMethod == "tls_client_auth")
				assert.Equal(t, tc.Auth == "private_key_jwt", client.TokenEndpointAuthMethod == "private_key_jwt")
				assert.Equal(t, tc.SubjectDN, client.TLSClientAuthSubjectDN != "")
				assert.Equal(t, tc.AssertionAllowEmptyType, client.ClientAssertionJWTValidationHeaderAllowEmptyType)
				assert.Equal(t, tc.AssertionAllowTypes, client.ClientAssertionJWTValidationHeaderAllowTypes)

				assert.Equal(t, []string{"PS256", "ES256"}[i], client.RequestObjectSigningAlg)
			}

			data, err := json.Marshal(suite.Plan.Variant)
			require.NoError(t, err)

			assert.Contains(t, string(data), `"fapi_auth_request_method":"`+tc.Method+`"`)
			assert.NotContains(t, string(data), "sender_constrain")
			assert.NotContains(t, string(data), "fapi_request_method")
			assert.NotContains(t, string(data), "authorization_request_type")
			assert.NotContains(t, string(data), "openid")
		})
	}
}
