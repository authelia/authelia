// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package conformance

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509/pkix"
	"fmt"
	"net/url"
	"strings"

	"authelia.com/provider/jose"
	"authelia.com/provider/oauth2/token/jwt"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc"
)

// FAPI1SuiteBuilder builds a Suite for the FAPI 1.0 Advanced profile. The access tokens are always certificate-bound
// so the mutual TLS endpoint aliases served at MutualTLSURL are always used, and the clients either authenticate with
// tls_client_auth when MutualTLS is true or private_key_jwt. Authorization requests are either sent by value or when
// Pushed is true pushed, and responses are either plain (a hybrid code id_token response in the fragment) or when JARM
// is true signed JWT secured authorization responses.
type FAPI1SuiteBuilder struct {
	Brand        string
	MutualTLS    bool
	Pushed       bool
	JARM         bool
	Version      string
	Consent      string
	Policy       string
	SuiteURL     *url.URL
	AutheliaURL  *url.URL
	MutualTLSURL *url.URL
}

// Name returns the name of the profile the builder builds a Suite for.
func (b *FAPI1SuiteBuilder) Name() string {
	switch {
	case b.MutualTLS && b.Pushed:
		return NameFAPI1AdvancedMTLSPushedJARM
	case b.MutualTLS:
		return NameFAPI1AdvancedMTLSByValue
	case b.Pushed:
		return NameFAPI1AdvancedPrivateKeyJWTPushed
	default:
		return NameFAPI1AdvancedPrivateKeyJWTByValueJARM
	}
}

// Description returns the plan description naming release as the version of Authelia under test.
func (b *FAPI1SuiteBuilder) Description(release string) string {
	auth, request, response := "Private Key JWT", "By Value", "Plain Response"

	if b.MutualTLS {
		auth = "Mutual TLS"
	}

	if b.Pushed {
		request = "Pushed"
	}

	if b.JARM {
		response = "JARM"
	}

	return fmt.Sprintf("Authelia %s FAPI 1.0 Advanced %s %s %s Test Profile", release, auth, request, response)
}

func (b *FAPI1SuiteBuilder) variants() (auth, response, method string) {
	auth, response, method = oidc.ClientAuthMethodPrivateKeyJWT, "plain_response", "by_value"

	if b.MutualTLS {
		auth = fapi2VariantMutualTLS
	}

	if b.JARM {
		response = "jarm"
	}

	if b.Pushed {
		method = "pushed"
	}

	return auth, response, method
}

// Build returns the Suite for this builder.
func (b *FAPI1SuiteBuilder) Build() (suite Suite, err error) {
	aliasSuffix := fmt.Sprintf("%s-%s", b.Name(), b.Brand+strings.ReplaceAll(strings.ToLower(b.Version), ".", ""))
	description := b.Description(b.Version)

	auth, response, method := b.variants()

	suite = Suite{
		Name: b.Name(),
		Plan: Plan{
			Name: "fapi1-advanced-final-test-plan",
			Variant: &PlanVariant{
				ClientAuthType:         auth,
				FAPIProfile:            "plain_fapi",
				FAPIResponseMode:       response,
				FAPI1AuthRequestMethod: method,
			},
			Alias:       aliasSuffix,
			Publish:     "summary",
			Description: description,
			Server: PlanServer{
				DiscoveryURL:                  b.AutheliaURL.JoinPath(".well-known/openid-configuration").String(),
				AllowUnexpectedMetadataFields: allowUnexpectedMetadataFields,
			},
			Resource: &PlanResource{
				ResourceURL: b.AutheliaURL.JoinPath("api", "oidc", "userinfo").String(),
			},
		},
	}

	if b.MutualTLSURL != nil {
		suite.Plan.Resource.ResourceURL = b.MutualTLSURL.JoinPath("api", "oidc", "userinfo").String()
	}

	if b.SuiteURL == nil {
		return suite, nil
	}

	var rsaKey *rsa.PrivateKey

	if rsaKey, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
		return Suite{}, fmt.Errorf("error generating the RSA key: %w", err)
	}

	var ecKey *ecdsa.PrivateKey

	if ecKey, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
		return Suite{}, fmt.Errorf("error generating the ECDSA key: %w", err)
	}

	id := fmt.Sprintf("conformance-test-%s", aliasSuffix)
	idAlt := id + "-alt"

	kid := id + "-ps256"
	kidAlt := idAlt + "-es256"

	suite.Plan.Client = b.planClient(id, kid, oidc.SigningAlgRSAPSSUsingSHA256, rsaKey)
	suite.Plan.ClientAlternate = b.planClient(idAlt, kidAlt, oidc.SigningAlgECDSAUsingP256AndSHA256, ecKey)

	var jwk, jwkAlt schema.JWK

	if jwk, err = newFAPISchemaJWK(kid, oidc.SigningAlgRSAPSSUsingSHA256, &rsaKey.PublicKey); err != nil {
		return Suite{}, err
	}

	if jwkAlt, err = newFAPISchemaJWK(kidAlt, oidc.SigningAlgECDSAUsingP256AndSHA256, &ecKey.PublicKey); err != nil {
		return Suite{}, err
	}

	suite.Clients = []schema.IdentityProvidersOpenIDConnectClient{
		b.schemaClient(id, description, oidc.SigningAlgRSAPSSUsingSHA256, jwk, suite.Plan.Alias, ""),
		b.schemaClient(idAlt, fmt.Sprintf("%s (Alternate)", description), oidc.SigningAlgECDSAUsingP256AndSHA256, jwkAlt, suite.Plan.Alias, fapi2RedirectURIQuerySuffix),
	}

	if err = b.mutualTLS(&suite); err != nil {
		return Suite{}, err
	}

	return suite, nil
}

func (b *FAPI1SuiteBuilder) mutualTLS(suite *Suite) (err error) {
	var ca *fapiCertificate

	if ca, err = newFAPICertificate(pkix.Name{CommonName: fmt.Sprintf("ca-%s", suite.Plan.Alias), Organization: []string{fapiCertificateOrganization}}, nil); err != nil {
		return fmt.Errorf("error generating the mutual TLS certificate authority: %w", err)
	}

	suite.TrustAnchors = []string{ca.certificate}

	for i, target := range []**PlanMutualTLS{&suite.Plan.MutualTLS, &suite.Plan.MutualTLSAlternate} {
		var leaf *fapiCertificate

		subject := pkix.Name{CommonName: fmt.Sprintf("%s-%s", fapiCertificateRoles[i], suite.Plan.Alias), Organization: []string{fapiCertificateOrganization}}

		if leaf, err = newFAPICertificate(subject, ca); err != nil {
			return fmt.Errorf("error generating the mutual TLS certificate for '%s': %w", suite.Clients[i].ID, err)
		}

		*target = &PlanMutualTLS{Certificate: leaf.certificate, Key: leaf.key, CertificateAuthority: ca.certificate}

		if b.MutualTLS {
			suite.Clients[i].TLSClientAuthSubjectDN = leaf.subject
		}
	}

	return nil
}

func (b *FAPI1SuiteBuilder) planClient(id, kid, alg string, key crypto.PrivateKey) *PlanClient {
	return &PlanClient{
		ID:    id,
		Scope: fmt.Sprintf("%s %s %s %s", oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile, oidc.ScopeEmail),
		JWKS: &jose.JSONWebKeySet{
			Keys: []jose.JSONWebKey{
				{Key: key, KeyID: kid, Algorithm: alg, Use: "sig"},
			},
		},
	}
}

func (b *FAPI1SuiteBuilder) schemaClient(id, name, alg string, jwk schema.JWK, alias, suffix string) schema.IdentityProvidersOpenIDConnectClient {
	client := schema.IdentityProvidersOpenIDConnectClient{
		ID:                                      id,
		Name:                                    name,
		RedirectURIs:                            []string{b.SuiteURL.JoinPath("test", "a", alias, "callback").String() + suffix},
		AuthorizationPolicy:                     b.Policy,
		ConsentMode:                             b.Consent,
		Public:                                  false,
		Scopes:                                  []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile, oidc.ScopeEmail, oidc.ScopePhone, oidc.ScopeAddress},
		ResponseTypes:                           []string{oidc.ResponseTypeHybridFlowIDToken},
		GrantTypes:                              []string{oidc.GrantTypeAuthorizationCode, oidc.GrantTypeRefreshToken},
		ResponseModes:                           []string{oidc.ResponseModeFragment},
		TokenEndpointAuthMethod:                 oidc.ClientAuthMethodPrivateKeyJWT,
		TokenEndpointAuthSigningAlg:             alg,
		IDTokenSignedResponseAlg:                oidc.SigningAlgRSAPSSUsingSHA256,
		JSONWebKeys:                             []schema.JWK{jwk},
		TLSClientCertificateBoundAccessTokens:   true,
		DisableRefreshTokenRotation:             true,
		SecurityProfile:                         oidc.SecurityProfileFAPI1Advanced,
		RequestObjectSigningAlg:                 alg,
		RequireSignedRequestObject:              true,
		RequireRequestObjectAudienceAndLifetime: true,

		RequestObjectJWTValidationHeaderAllowEmptyType:   true,
		ClientAssertionJWTValidationHeaderAllowEmptyType: true,
		ClientAssertionJWTValidationHeaderAllowTypes:     []string{jwt.JSONWebTokenTypeClientAuthentication, jwt.JSONWebTokenTypeJWT},
	}

	if b.MutualTLS {
		client.TokenEndpointAuthMethod = oidc.ClientAuthMethodTLSClientAuth
		client.TokenEndpointAuthSigningAlg = ""
		client.ClientAssertionJWTValidationHeaderAllowEmptyType = false
		client.ClientAssertionJWTValidationHeaderAllowTypes = nil
	}

	if b.Pushed {
		client.RequirePushedAuthorizationRequests = true
		client.RequirePKCE = true
		client.PKCEChallengeMethod = oidc.PKCEChallengeMethodSHA256
	}

	if !b.JARM {
		client.GrantTypes = []string{oidc.GrantTypeAuthorizationCode, oidc.GrantTypeImplicit, oidc.GrantTypeRefreshToken}
	}

	if b.JARM {
		client.ResponseTypes = []string{oidc.ResponseTypeAuthorizationCodeFlow}
		client.ResponseModes = []string{oidc.ResponseModeJWT}
		client.AuthorizationSignedResponseAlg = oidc.SigningAlgRSAPSSUsingSHA256
	}

	return client
}

// FAPI1Builders returns the FAPI 1.0 Advanced conformance suite builders. The access tokens are certificate-bound for
// every builder so each serves its endpoint aliases at mutualTLSURL.
func FAPI1Builders(version, consent, policy, brand string, suiteURL, autheliaURL, mutualTLSURL *url.URL) []*FAPI1SuiteBuilder {
	return []*FAPI1SuiteBuilder{
		{brand, true, false, false, version, consent, policy, suiteURL, autheliaURL, mutualTLSURL},
		{brand, true, true, true, version, consent, policy, suiteURL, autheliaURL, mutualTLSURL},
		{brand, false, false, true, version, consent, policy, suiteURL, autheliaURL, mutualTLSURL},
		{brand, false, true, false, version, consent, policy, suiteURL, autheliaURL, mutualTLSURL},
	}
}
