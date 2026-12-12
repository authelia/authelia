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
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/url"
	"strings"

	"authelia.com/provider/jose"
	"authelia.com/provider/oauth2/token/jwt"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc"
)

// FAPI2SuiteBuilder builds a Suite for the FAPI 2.0 Security Profile, or for FAPI 2.0 Message Signing which extends it
// with signed authorization requests and responses.
type FAPI2SuiteBuilder struct {
	Brand          string
	MessageSigning bool
	Version        string
	Consent        string
	Policy         string
	SuiteURL       *url.URL
	AutheliaURL    *url.URL
}

// Name returns the name of the profile the builder builds a Suite for.
func (b *FAPI2SuiteBuilder) Name() string {
	if b.MessageSigning {
		return NameFAPI2MessageSigning
	}

	return NameFAPI2SecurityProfile
}

// Description returns the plan description naming release as the version of Authelia under test.
func (b *FAPI2SuiteBuilder) Description(release string) string {
	if b.MessageSigning {
		return fmt.Sprintf("Authelia %s FAPI 2.0 Message Signing Test Profile", release)
	}

	return fmt.Sprintf("Authelia %s FAPI 2.0 Security Profile Test Profile", release)
}

// Build returns the Suite for this builder.
func (b *FAPI2SuiteBuilder) Build() (suite Suite, err error) {
	aliasSuffix := fmt.Sprintf("%s-%s", b.Name(), b.Brand+strings.ReplaceAll(strings.ToLower(b.Version), ".", ""))
	description := b.Description(b.Version)

	suite = Suite{
		Name: b.Name(),
		Plan: Plan{
			Name: "fapi2-security-profile-final-test-plan",
			Variant: &PlanVariant{
				ClientAuthType:           oidc.ClientAuthMethodPrivateKeyJWT,
				SenderConstrain:          "dpop",
				FAPIProfile:              "plain_fapi",
				OpenID:                   "openid_connect",
				AuthorizationRequestType: "simple",
				GrantManagement:          "disabled",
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

	if b.MessageSigning {
		suite.Plan.Name = "fapi2-message-signing-final-test-plan"
		suite.Plan.Variant.FAPIAuthRequestMethod = "signed_non_repudiation"
		suite.Plan.Variant.FAPIResponseMode = "jarm"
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

	if jwk, err = b.schemaJWK(kid, oidc.SigningAlgRSAPSSUsingSHA256, &rsaKey.PublicKey); err != nil {
		return Suite{}, err
	}

	if jwkAlt, err = b.schemaJWK(kidAlt, oidc.SigningAlgECDSAUsingP256AndSHA256, &ecKey.PublicKey); err != nil {
		return Suite{}, err
	}

	suite.Clients = []schema.IdentityProvidersOpenIDConnectClient{
		b.schemaClient(id, description, oidc.SigningAlgRSAPSSUsingSHA256, jwk, suite.Plan.Alias, ""),
		b.schemaClient(idAlt, fmt.Sprintf("%s (Alternate)", description), oidc.SigningAlgECDSAUsingP256AndSHA256, jwkAlt, suite.Plan.Alias, fapi2RedirectURIQuerySuffix),
	}

	return suite, nil
}

func (b *FAPI2SuiteBuilder) planClient(id, kid, alg string, key crypto.PrivateKey) *PlanClient {
	return &PlanClient{
		ID:                   id,
		Scope:                fmt.Sprintf("%s %s %s %s", oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile, oidc.ScopeEmail),
		DPOPSigningAlgorithm: oidc.SigningAlgECDSAUsingP256AndSHA256,
		JWKS: &jose.JSONWebKeySet{
			Keys: []jose.JSONWebKey{
				{Key: key, KeyID: kid, Algorithm: alg, Use: "sig"},
			},
		},
	}
}

func (b *FAPI2SuiteBuilder) schemaJWK(kid, alg string, public crypto.PublicKey) (jwk schema.JWK, err error) {
	var der []byte

	if der, err = x509.MarshalPKIXPublicKey(public); err != nil {
		return schema.JWK{}, fmt.Errorf("error marshaling the public key for '%s': %w", kid, err)
	}

	return schema.JWK{
		KeyID:     kid,
		Use:       "sig",
		Algorithm: alg,
		Key:       string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})),
	}, nil
}

func (b *FAPI2SuiteBuilder) schemaClient(id, name, alg string, jwk schema.JWK, alias, suffix string) schema.IdentityProvidersOpenIDConnectClient {
	client := schema.IdentityProvidersOpenIDConnectClient{
		ID:                                 id,
		Name:                               name,
		RedirectURIs:                       []string{b.SuiteURL.JoinPath("test", "a", alias, "callback").String() + suffix},
		AuthorizationPolicy:                b.Policy,
		ConsentMode:                        b.Consent,
		Public:                             false,
		Scopes:                             []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile, oidc.ScopeEmail, oidc.ScopePhone, oidc.ScopeAddress},
		ResponseTypes:                      []string{oidc.ResponseTypeAuthorizationCodeFlow},
		GrantTypes:                         []string{oidc.GrantTypeAuthorizationCode, oidc.GrantTypeRefreshToken},
		ResponseModes:                      []string{oidc.ResponseModeQuery},
		TokenEndpointAuthMethod:            oidc.ClientAuthMethodPrivateKeyJWT,
		TokenEndpointAuthSigningAlg:        alg,
		IDTokenSignedResponseAlg:           oidc.SigningAlgRSAPSSUsingSHA256,
		JSONWebKeys:                        []schema.JWK{jwk},
		RequirePushedAuthorizationRequests: true,
		RequirePKCE:                        true,
		PKCEChallengeMethod:                oidc.PKCEChallengeMethodSHA256,
		DPoPBoundAccessTokens:              true,
		DisableRefreshTokenRotation:        true,

		ClientAssertionJWTValidationHeaderAllowEmptyType: true,
		ClientAssertionJWTValidationHeaderAllowTypes:     []string{jwt.JSONWebTokenTypeClientAuthentication, jwt.JSONWebTokenTypeJWT},
	}

	if b.MessageSigning {
		client.ResponseModes = []string{oidc.ResponseModeJWT}
		client.AuthorizationSignedResponseAlg = oidc.SigningAlgRSAPSSUsingSHA256
		client.RequestObjectSigningAlg = alg
		client.RequireSignedRequestObject = true
		client.RequireRequestObjectAudienceAndLifetime = true
		client.RequestObjectJWTValidationHeaderAllowEmptyType = true
	}

	return client
}

// FAPI2Builders returns the FAPI 2.0 conformance suite builders.
func FAPI2Builders(version, consent, policy, brand string, suiteURL, autheliaURL *url.URL) []*FAPI2SuiteBuilder {
	return []*FAPI2SuiteBuilder{
		{brand, false, version, consent, policy, suiteURL, autheliaURL},
		{brand, true, version, consent, policy, suiteURL, autheliaURL},
	}
}
