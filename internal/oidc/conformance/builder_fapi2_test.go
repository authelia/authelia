// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package conformance

import (
	"crypto"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestFAPI2SuiteBuilder_Build(t *testing.T) {
	b := &FAPI2SuiteBuilder{
		Brand:       "authelia",
		Version:     "4.40.0",
		Consent:     "implicit",
		Policy:      "one_factor",
		SuiteURL:    &url.URL{Scheme: "https", Host: "conformance.example.com"},
		AutheliaURL: &url.URL{Scheme: "https", Host: "auth.example.com"},
	}

	suite, err := b.Build()
	require.NoError(t, err)

	alias := "fapi2-security-profile-authelia4400"
	clientID := "conformance-test-" + alias

	assert.Equal(t, "fapi2-security-profile-final-test-plan", suite.Plan.Name)
	assert.Equal(t, alias, suite.Plan.Alias)
	assert.Equal(t, "https://auth.example.com/.well-known/openid-configuration", suite.Plan.Server.DiscoveryURL)
	assert.Equal(t, []string{"refresh_token_expiration_types_supported"}, suite.Plan.Server.AllowUnexpectedMetadataFields)
	assert.Equal(t, &PlanResource{ResourceURL: "https://auth.example.com/api/oidc/userinfo"}, suite.Plan.Resource)
	assert.Equal(t, &PlanVariant{
		ClientAuthType:           "private_key_jwt",
		SenderConstrain:          "dpop",
		FAPIProfile:              "plain_fapi",
		OpenID:                   "openid_connect",
		AuthorizationRequestType: "simple",
		GrantManagement:          "disabled",
	}, suite.Plan.Variant)

	assert.Nil(t, suite.Plan.ClientSecretPost)

	require.NotNil(t, suite.Plan.Client)
	require.NotNil(t, suite.Plan.ClientAlternate)
	require.Len(t, suite.Clients, 2)

	testCases := []struct {
		name     string
		plan     *PlanClient
		client   schema.IdentityProvidersOpenIDConnectClient
		id       string
		alg      string
		kid      string
		redirect string
	}{
		{"ShouldBuildPrimary", suite.Plan.Client, suite.Clients[0], clientID, "PS256", clientID + "-ps256", "https://conformance.example.com/test/a/" + alias + "/callback"},
		{"ShouldBuildAlternate", suite.Plan.ClientAlternate, suite.Clients[1], clientID + "-alt", "ES256", clientID + "-alt-es256", "https://conformance.example.com/test/a/" + alias + "/callback?dummy1=lorem&dummy2=ipsum"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.id, tc.plan.ID)
			assert.Equal(t, "", tc.plan.Secret)
			assert.Equal(t, "openid offline_access profile email", tc.plan.Scope)
			assert.Equal(t, "ES256", tc.plan.DPOPSigningAlgorithm)

			require.NotNil(t, tc.plan.JWKS)
			require.Len(t, tc.plan.JWKS.Keys, 1)
			assert.Equal(t, tc.alg, tc.plan.JWKS.Keys[0].Algorithm)
			assert.Equal(t, "sig", tc.plan.JWKS.Keys[0].Use)
			assert.Equal(t, tc.kid, tc.plan.JWKS.Keys[0].KeyID)

			assert.Equal(t, tc.id, tc.client.ID)
			assert.False(t, tc.client.Public)
			assert.Nil(t, tc.client.Secret)
			assert.Equal(t, "private_key_jwt", tc.client.TokenEndpointAuthMethod)
			assert.Equal(t, tc.alg, tc.client.TokenEndpointAuthSigningAlg)
			assert.Equal(t, "PS256", tc.client.IDTokenSignedResponseAlg)
			assert.Equal(t, schema.IdentityProvidersOpenIDConnectClientURIs{tc.redirect}, tc.client.RedirectURIs)
			assert.Equal(t, []string{"code"}, tc.client.ResponseTypes)
			assert.Equal(t, []string{"query"}, tc.client.ResponseModes)
			assert.False(t, tc.client.RequireSignedRequestObject)
			assert.False(t, tc.client.RequireRequestObjectAudienceAndLifetime)
			assert.False(t, tc.client.RequestObjectJWTValidationHeaderAllowEmptyType)
			assert.Equal(t, "", tc.client.RequestObjectSigningAlg)
			assert.Equal(t, "", tc.client.AuthorizationSignedResponseAlg)
			assert.Equal(t, []string{"authorization_code", "refresh_token"}, tc.client.GrantTypes)
			assert.Equal(t, []string{"openid", "offline_access", "profile", "email", "phone", "address"}, tc.client.Scopes)
			assert.True(t, tc.client.DisableRefreshTokenRotation)
			assert.True(t, tc.client.RequirePushedAuthorizationRequests)
			assert.True(t, tc.client.RequirePKCE)
			assert.Equal(t, "S256", tc.client.PKCEChallengeMethod)
			assert.True(t, tc.client.DPoPBoundAccessTokens)
			assert.True(t, tc.client.ClientAssertionJWTValidationHeaderAllowEmptyType)
			assert.Equal(t, []string{"client-authentication+jwt", "JWT"}, tc.client.ClientAssertionJWTValidationHeaderAllowTypes)
			assert.Equal(t, "one_factor", tc.client.AuthorizationPolicy)
			assert.Equal(t, "implicit", tc.client.ConsentMode)

			require.Len(t, tc.client.JSONWebKeys, 1)
			assert.Equal(t, tc.kid, tc.client.JSONWebKeys[0].KeyID)
			assert.Equal(t, tc.alg, tc.client.JSONWebKeys[0].Algorithm)
			assert.Equal(t, "sig", tc.client.JSONWebKeys[0].Use)
		})
	}
}

func TestFAPI2SuiteBuilder_BuildMessageSigning(t *testing.T) {
	b := &FAPI2SuiteBuilder{
		Brand:          "authelia",
		MessageSigning: true,
		Version:        "4.40.0",
		Consent:        "implicit",
		Policy:         "one_factor",
		SuiteURL:       &url.URL{Scheme: "https", Host: "conformance.example.com"},
		AutheliaURL:    &url.URL{Scheme: "https", Host: "auth.example.com"},
	}

	suite, err := b.Build()
	require.NoError(t, err)

	alias := "fapi2-message-signing-authelia4400"

	assert.Equal(t, "fapi2-message-signing", suite.Name)
	assert.Equal(t, "fapi2-message-signing-final-test-plan", suite.Plan.Name)
	assert.Equal(t, alias, suite.Plan.Alias)
	assert.Equal(t, "Authelia 4.40.0 FAPI 2.0 Message Signing Test Profile", suite.Plan.Description)
	assert.Equal(t, &PlanVariant{
		ClientAuthType:           "private_key_jwt",
		SenderConstrain:          "dpop",
		FAPIProfile:              "plain_fapi",
		FAPIAuthRequestMethod:    "signed_non_repudiation",
		FAPIResponseMode:         "jarm",
		OpenID:                   "openid_connect",
		AuthorizationRequestType: "simple",
		GrantManagement:          "disabled",
	}, suite.Plan.Variant)

	require.Len(t, suite.Clients, 2)

	testCases := []struct {
		name   string
		client schema.IdentityProvidersOpenIDConnectClient
		id     string
		alg    string
	}{
		{"ShouldBuildPrimary", suite.Clients[0], "conformance-test-" + alias, "PS256"},
		{"ShouldBuildAlternate", suite.Clients[1], "conformance-test-" + alias + "-alt", "ES256"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.id, tc.client.ID)
			assert.Equal(t, []string{"jwt"}, tc.client.ResponseModes)
			assert.True(t, tc.client.RequireSignedRequestObject)
			assert.True(t, tc.client.RequireRequestObjectAudienceAndLifetime)
			assert.True(t, tc.client.RequestObjectJWTValidationHeaderAllowEmptyType)
			assert.Equal(t, tc.alg, tc.client.RequestObjectSigningAlg)
			assert.Equal(t, "PS256", tc.client.AuthorizationSignedResponseAlg)
			assert.Equal(t, "PS256", tc.client.IDTokenSignedResponseAlg)
			assert.True(t, tc.client.RequirePushedAuthorizationRequests)
			assert.True(t, tc.client.DPoPBoundAccessTokens)
		})
	}
}

func TestFAPI2SuiteBuilder_BuildKeysMatch(t *testing.T) {
	b := &FAPI2SuiteBuilder{
		Brand:       "authelia",
		Version:     "4.40.0",
		SuiteURL:    &url.URL{Scheme: "https", Host: "conformance.example.com"},
		AutheliaURL: &url.URL{Scheme: "https", Host: "auth.example.com"},
	}

	suite, err := b.Build()
	require.NoError(t, err)
	require.Len(t, suite.Clients, 2)

	plans := []*PlanClient{suite.Plan.Client, suite.Plan.ClientAlternate}

	testCases := []struct {
		name  string
		index int
	}{
		{"ShouldMatchPrimary", 0},
		{"ShouldMatchAlternate", 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			jwk := plans[tc.index].JWKS.Keys[0]

			assert.False(t, jwk.IsPublic())
			assert.Equal(t, jwk.KeyID, suite.Clients[tc.index].JSONWebKeys[0].KeyID)

			pemStr, ok := suite.Clients[tc.index].JSONWebKeys[0].Key.(string)
			require.True(t, ok)

			block, _ := pem.Decode([]byte(pemStr))
			require.NotNil(t, block)
			assert.Equal(t, "PUBLIC KEY", block.Type)

			parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
			require.NoError(t, err)

			public, ok := parsed.(interface{ Equal(crypto.PublicKey) bool })
			require.True(t, ok)

			assert.True(t, public.Equal(jwk.Public().Key))
		})
	}
}

func TestFAPI2SuiteBuilder_Description(t *testing.T) {
	b := &FAPI2SuiteBuilder{}

	assert.Equal(t, "Authelia commit abc FAPI 2.0 Security Profile Test Profile", b.Description("commit abc"))
}

func TestFAPI2SuiteBuilder_VariantJSON(t *testing.T) {
	testCases := []struct {
		name     string
		expected string
	}{
		{
			"ShouldMarshalOnlyVariantsNotFixedByThePlan",
			`{"client_auth_type":"private_key_jwt","fapi_profile":"plain_fapi","sender_constrain":"dpop","authorization_request_type":"simple","openid":"openid_connect","grant_management":"disabled"}`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			b := &FAPI2SuiteBuilder{
				Brand:       "authelia",
				Version:     "4.40.0",
				Consent:     "implicit",
				Policy:      "one_factor",
				AutheliaURL: &url.URL{Scheme: "https", Host: "auth.example.com"},
			}

			suite, err := b.Build()
			require.NoError(t, err)

			data, err := json.Marshal(suite.Plan.Variant)
			require.NoError(t, err)

			assert.Equal(t, tc.expected, string(data))
			assert.NotContains(t, string(data), "fapi_request_method")
			assert.NotContains(t, string(data), "fapi_response_mode")
		})
	}
}

func TestFAPI2Builders(t *testing.T) {
	suiteURL := &url.URL{Scheme: "https", Host: "conformance.example.com"}
	autheliaURL := &url.URL{Scheme: "https", Host: "auth.example.com"}

	builders := FAPI2Builders("4.40.0", "implicit", "one_factor", "authelia", suiteURL, autheliaURL)

	require.Len(t, builders, 2)
	assert.Equal(t, NameFAPI2SecurityProfile, builders[0].Name())
	assert.Equal(t, NameFAPI2MessageSigning, builders[1].Name())
}
