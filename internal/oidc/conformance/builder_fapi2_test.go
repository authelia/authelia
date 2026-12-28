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
	"github.com/authelia/authelia/v4/internal/oidc"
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
	assert.Nil(t, suite.Plan.MutualTLS)
	assert.Nil(t, suite.Plan.MutualTLSAlternate)
	assert.Empty(t, suite.TrustAnchors)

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
			assert.Equal(t, "", tc.client.TLSClientAuthSubjectDN)
			assert.False(t, tc.client.TLSClientCertificateBoundAccessTokens)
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
			assert.False(t, tc.client.DisableRefreshTokenRotation)
			assert.False(t, tc.client.RequirePushedAuthorizationRequests)
			assert.Equal(t, oidc.SecurityProfileFAPI2, tc.client.SecurityProfile)
			assert.False(t, tc.client.RequirePKCE)
			assert.Equal(t, "", tc.client.PKCEChallengeMethod)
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
			assert.False(t, tc.client.RequirePushedAuthorizationRequests)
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

func TestFAPI2SuiteBuilder_BuildMutualTLS(t *testing.T) {
	testCases := []struct {
		name           string
		messageSigning bool
		expected       string
		alias          string
		planName       string
		description    string
		variant        *PlanVariant
		responseModes  []string
	}{
		{
			"ShouldBuildSecurityProfile",
			false,
			NameFAPI2SecurityProfileMTLS,
			"fapi2-security-profile-mtls-authelia4400",
			"fapi2-security-profile-final-test-plan",
			"Authelia 4.40.0 FAPI 2.0 Security Profile Mutual TLS Test Profile",
			&PlanVariant{
				ClientAuthType:           "mtls",
				SenderConstrain:          "mtls",
				FAPIProfile:              "plain_fapi",
				OpenID:                   "openid_connect",
				AuthorizationRequestType: "simple",
				GrantManagement:          "disabled",
			},
			[]string{"query"},
		},
		{
			"ShouldBuildMessageSigning",
			true,
			NameFAPI2MessageSigningMTLS,
			"fapi2-message-signing-mtls-authelia4400",
			"fapi2-message-signing-final-test-plan",
			"Authelia 4.40.0 FAPI 2.0 Message Signing Mutual TLS Test Profile",
			&PlanVariant{
				ClientAuthType:           "mtls",
				SenderConstrain:          "mtls",
				FAPIProfile:              "plain_fapi",
				FAPIAuthRequestMethod:    "signed_non_repudiation",
				FAPIResponseMode:         "jarm",
				OpenID:                   "openid_connect",
				AuthorizationRequestType: "simple",
				GrantManagement:          "disabled",
			},
			[]string{"jwt"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			b := &FAPI2SuiteBuilder{
				Brand:            "authelia",
				MessageSigning:   tc.messageSigning,
				MutualTLS:        true,
				CertificateBound: true,
				Version:          "4.40.0",
				Consent:          "implicit",
				Policy:           "one_factor",
				SuiteURL:         &url.URL{Scheme: "https", Host: "conformance.example.com"},
				AutheliaURL:      &url.URL{Scheme: "https", Host: "auth.example.com"},
				MutualTLSURL:     &url.URL{Scheme: "https", Host: "mtls.example.com"},
			}

			suite, err := b.Build()
			require.NoError(t, err)

			assert.Equal(t, tc.expected, suite.Name)
			assert.Equal(t, tc.planName, suite.Plan.Name)
			assert.Equal(t, tc.alias, suite.Plan.Alias)
			assert.Equal(t, tc.description, suite.Plan.Description)
			assert.Equal(t, tc.variant, suite.Plan.Variant)
			assert.Equal(t, "https://auth.example.com/.well-known/openid-configuration", suite.Plan.Server.DiscoveryURL)
			assert.Equal(t, &PlanResource{ResourceURL: "https://mtls.example.com/api/oidc/userinfo"}, suite.Plan.Resource)

			require.Len(t, suite.TrustAnchors, 1)
			require.NotNil(t, suite.Plan.MutualTLS)
			require.NotNil(t, suite.Plan.MutualTLSAlternate)
			require.NotNil(t, suite.Plan.Client)
			require.NotNil(t, suite.Plan.ClientAlternate)
			require.Len(t, suite.Clients, 2)

			ca := fapi2TestParseCertificate(t, suite.TrustAnchors[0])

			assert.True(t, ca.IsCA)
			assert.Equal(t, "CN=ca-"+tc.alias+",O=Authelia", ca.Subject.String())

			roots := x509.NewCertPool()
			roots.AddCert(ca)

			clientID := "conformance-test-" + tc.alias

			testCases := []struct {
				name           string
				mtls           *PlanMutualTLS
				plan           *PlanClient
				client         schema.IdentityProvidersOpenIDConnectClient
				id             string
				subject        string
				alg            string
				responseModes  []string
				messageSigning bool
			}{
				{"Primary", suite.Plan.MutualTLS, suite.Plan.Client, suite.Clients[0], clientID, "CN=client-" + tc.alias + ",O=Authelia", "PS256", tc.responseModes, tc.messageSigning},
				{"Alternate", suite.Plan.MutualTLSAlternate, suite.Plan.ClientAlternate, suite.Clients[1], clientID + "-alt", "CN=client2-" + tc.alias + ",O=Authelia", "ES256", tc.responseModes, tc.messageSigning},
			}

			for _, tc := range testCases {
				t.Run(tc.name, func(t *testing.T) {
					assert.Equal(t, suite.TrustAnchors[0], tc.mtls.CertificateAuthority)

					leaf := fapi2TestParseCertificate(t, tc.mtls.Certificate)

					assert.False(t, leaf.IsCA)
					assert.Equal(t, tc.subject, leaf.Subject.String())
					assert.Equal(t, []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, leaf.ExtKeyUsage)

					_, err := leaf.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}})
					require.NoError(t, err)

					block, _ := pem.Decode([]byte(tc.mtls.Key))
					require.NotNil(t, block)
					assert.Equal(t, "PRIVATE KEY", block.Type)

					key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
					require.NoError(t, err)

					signer, ok := key.(crypto.Signer)
					require.True(t, ok)

					public, ok := signer.Public().(interface{ Equal(crypto.PublicKey) bool })
					require.True(t, ok)
					assert.True(t, public.Equal(leaf.PublicKey))

					assert.Equal(t, tc.id, tc.plan.ID)
					assert.Equal(t, "", tc.plan.DPOPSigningAlgorithm)
					require.NotNil(t, tc.plan.JWKS)
					require.Len(t, tc.plan.JWKS.Keys, 1)
					assert.Equal(t, tc.alg, tc.plan.JWKS.Keys[0].Algorithm)

					assert.Equal(t, tc.id, tc.client.ID)
					assert.Equal(t, "tls_client_auth", tc.client.TokenEndpointAuthMethod)
					assert.Equal(t, "", tc.client.TokenEndpointAuthSigningAlg)
					assert.Equal(t, tc.subject, tc.client.TLSClientAuthSubjectDN)
					assert.True(t, tc.client.TLSClientCertificateBoundAccessTokens)
					assert.False(t, tc.client.DPoPBoundAccessTokens)
					assert.False(t, tc.client.ClientAssertionJWTValidationHeaderAllowEmptyType)
					assert.Nil(t, tc.client.ClientAssertionJWTValidationHeaderAllowTypes)
					assert.Equal(t, tc.responseModes, tc.client.ResponseModes)
					assert.Equal(t, tc.messageSigning, tc.client.RequireSignedRequestObject)
					assert.Equal(t, "PS256", tc.client.IDTokenSignedResponseAlg)
					assert.False(t, tc.client.RequirePushedAuthorizationRequests)
					assert.False(t, tc.client.DisableRefreshTokenRotation)
					require.Len(t, tc.client.JSONWebKeys, 1)
					assert.Equal(t, tc.alg, tc.client.JSONWebKeys[0].Algorithm)
				})
			}
		})
	}
}

func TestFAPI2SuiteBuilder_BuildMutualTLSPlanJSON(t *testing.T) {
	b := &FAPI2SuiteBuilder{
		Brand:            "authelia",
		MutualTLS:        true,
		CertificateBound: true,
		Version:          "4.40.0",
		SuiteURL:         &url.URL{Scheme: "https", Host: "conformance.example.com"},
		AutheliaURL:      &url.URL{Scheme: "https", Host: "auth.example.com"},
		MutualTLSURL:     &url.URL{Scheme: "https", Host: "mtls.example.com"},
	}

	suite, err := b.Build()
	require.NoError(t, err)

	data, err := json.Marshal(suite.Plan)
	require.NoError(t, err)

	out := map[string]any{}
	require.NoError(t, json.Unmarshal(data, &out))

	testCases := []struct {
		name     string
		key      string
		expected *PlanMutualTLS
	}{
		{"ShouldMarshalPrimary", "mtls", suite.Plan.MutualTLS},
		{"ShouldMarshalAlternate", "mtls2", suite.Plan.MutualTLSAlternate},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mtls, ok := out[tc.key].(map[string]any)
			require.True(t, ok)

			assert.Equal(t, map[string]any{"cert": tc.expected.Certificate, "key": tc.expected.Key, "ca": tc.expected.CertificateAuthority}, mtls)
		})
	}
}

func TestFAPI2SuiteBuilder_BuildMutualTLSDistinct(t *testing.T) {
	builders := FAPI2Builders("4.40.0", "implicit", "one_factor", "authelia",
		&url.URL{Scheme: "https", Host: "conformance.example.com"},
		&url.URL{Scheme: "https", Host: "auth.example.com"},
		&url.URL{Scheme: "https", Host: "mtls.example.com"},
	)

	var anchors, subjects, ids []string

	for _, builder := range builders {
		suite, err := builder.Build()
		require.NoError(t, err)

		anchors = append(anchors, suite.TrustAnchors...)

		for _, client := range suite.Clients {
			ids = append(ids, client.ID)

			if client.TLSClientAuthSubjectDN != "" {
				subjects = append(subjects, client.TLSClientAuthSubjectDN)
			}
		}
	}

	testCases := []struct {
		name   string
		values []string
		length int
	}{
		{"ShouldHaveDistinctTrustAnchors", anchors, 4},
		{"ShouldHaveDistinctSubjects", subjects, 6},
		{"ShouldHaveDistinctClientIDs", ids, 12},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Len(t, tc.values, tc.length)

			seen := map[string]bool{}

			for _, value := range tc.values {
				assert.False(t, seen[value], value)

				seen[value] = true
			}
		})
	}
}

func TestFAPI2SuiteBuilder_Description(t *testing.T) {
	testCases := []struct {
		name     string
		builder  *FAPI2SuiteBuilder
		expected string
	}{
		{"ShouldDescribeSecurityProfile", &FAPI2SuiteBuilder{}, "Authelia commit abc FAPI 2.0 Security Profile Test Profile"},
		{"ShouldDescribeMessageSigning", &FAPI2SuiteBuilder{MessageSigning: true}, "Authelia commit abc FAPI 2.0 Message Signing Test Profile"},
		{"ShouldDescribeSecurityProfileMutualTLS", &FAPI2SuiteBuilder{MutualTLS: true, CertificateBound: true}, "Authelia commit abc FAPI 2.0 Security Profile Mutual TLS Test Profile"},
		{"ShouldDescribeMessageSigningMutualTLS", &FAPI2SuiteBuilder{MessageSigning: true, MutualTLS: true, CertificateBound: true}, "Authelia commit abc FAPI 2.0 Message Signing Mutual TLS Test Profile"},
		{"ShouldDescribeSecurityProfilePrivateKeyJWTWithMutualTLS", &FAPI2SuiteBuilder{CertificateBound: true}, "Authelia commit abc FAPI 2.0 Security Profile Private Key JWT with Mutual TLS Test Profile"},
		{"ShouldDescribeSecurityProfileMutualTLSWithDPoP", &FAPI2SuiteBuilder{MutualTLS: true}, "Authelia commit abc FAPI 2.0 Security Profile Mutual TLS with DPoP Test Profile"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.builder.Description("commit abc"))
		})
	}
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
	mutualTLSURL := &url.URL{Scheme: "https", Host: "mtls.example.com"}

	builders := FAPI2Builders("4.40.0", "implicit", "one_factor", "authelia", suiteURL, autheliaURL, mutualTLSURL)

	require.Len(t, builders, 6)

	testCases := []struct {
		name           string
		index          int
		expected       string
		messageSigning bool
		mutualTLS      bool
		bound          bool
	}{
		{"ShouldBuildSecurityProfile", 0, NameFAPI2SecurityProfile, false, false, false},
		{"ShouldBuildMessageSigning", 1, NameFAPI2MessageSigning, true, false, false},
		{"ShouldBuildSecurityProfileMutualTLS", 2, NameFAPI2SecurityProfileMTLS, false, true, true},
		{"ShouldBuildMessageSigningMutualTLS", 3, NameFAPI2MessageSigningMTLS, true, true, true},
		{"ShouldBuildSecurityProfilePrivateKeyJWTWithMutualTLS", 4, NameFAPI2SecurityProfileJWTMTLS, false, false, true},
		{"ShouldBuildSecurityProfileMutualTLSWithDPoP", 5, NameFAPI2SecurityProfileMTLSDPoP, false, true, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			builder := builders[tc.index]

			assert.Equal(t, tc.expected, builder.Name())
			assert.Equal(t, tc.messageSigning, builder.MessageSigning)
			assert.Equal(t, tc.mutualTLS, builder.MutualTLS)
			assert.Equal(t, tc.bound, builder.CertificateBound)
			assert.Equal(t, suiteURL, builder.SuiteURL)
			assert.Equal(t, autheliaURL, builder.AutheliaURL)
			assert.Equal(t, mutualTLSURL, builder.MutualTLSURL)
		})
	}
}

func fapi2TestParseCertificate(t *testing.T, value string) *x509.Certificate {
	t.Helper()

	block, rest := pem.Decode([]byte(value))
	require.NotNil(t, block)
	assert.Equal(t, "CERTIFICATE", block.Type)
	assert.Empty(t, rest)

	certificate, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)

	return certificate
}
