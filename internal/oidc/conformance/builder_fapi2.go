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
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"time"

	"authelia.com/provider/jose"
	"authelia.com/provider/oauth2/token/jwt"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc"
)

// FAPI2SuiteBuilder builds a Suite for the FAPI 2.0 Security Profile, or for FAPI 2.0 Message Signing which extends it
// with signed authorization requests and responses. The clients authenticate with private_key_jwt, or with tls_client_auth
// when MutualTLS is true. Their tokens are sender-constrained with DPoP, or are certificate-bound when CertificateBound is
// true. Either of these uses the mutual TLS endpoint aliases served at MutualTLSURL.
type FAPI2SuiteBuilder struct {
	Brand            string
	MessageSigning   bool
	MutualTLS        bool
	CertificateBound bool
	Version          string
	Consent          string
	Policy           string
	SuiteURL         *url.URL
	AutheliaURL      *url.URL
	MutualTLSURL     *url.URL
}

// Name returns the name of the profile the builder builds a Suite for.
func (b *FAPI2SuiteBuilder) Name() string {
	name := NameFAPI2SecurityProfile

	if b.MessageSigning {
		name = NameFAPI2MessageSigning
	}

	switch {
	case b.MutualTLS && b.CertificateBound:
		return name + "-mtls"
	case b.MutualTLS:
		return name + "-mtls-dpop"
	case b.CertificateBound:
		return name + "-jwt-mtls"
	default:
		return name
	}
}

// Description returns the plan description naming release as the version of Authelia under test.
func (b *FAPI2SuiteBuilder) Description(release string) string {
	profile := "Security Profile"

	if b.MessageSigning {
		profile = "Message Signing"
	}

	switch {
	case b.MutualTLS && b.CertificateBound:
		profile += " Mutual TLS"
	case b.MutualTLS:
		profile += " Mutual TLS with DPoP"
	case b.CertificateBound:
		profile += " Private Key JWT with Mutual TLS"
	}

	return fmt.Sprintf("Authelia %s FAPI 2.0 %s Test Profile", release, profile)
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

	if b.MutualTLS {
		suite.Plan.Variant.ClientAuthType = fapi2VariantMutualTLS
	}

	if b.CertificateBound {
		suite.Plan.Variant.SenderConstrain = fapi2VariantMutualTLS

		if b.MutualTLSURL != nil {
			suite.Plan.Resource.ResourceURL = b.MutualTLSURL.JoinPath("api", "oidc", "userinfo").String()
		}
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

	if b.MutualTLS || b.CertificateBound {
		if err = b.mutualTLS(&suite); err != nil {
			return Suite{}, err
		}
	}

	return suite, nil
}

func (b *FAPI2SuiteBuilder) mutualTLS(suite *Suite) (err error) {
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

func (b *FAPI2SuiteBuilder) planClient(id, kid, alg string, key crypto.PrivateKey) *PlanClient {
	client := &PlanClient{
		ID:    id,
		Scope: fmt.Sprintf("%s %s %s %s", oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile, oidc.ScopeEmail),
		JWKS: &jose.JSONWebKeySet{
			Keys: []jose.JSONWebKey{
				{Key: key, KeyID: kid, Algorithm: alg, Use: "sig"},
			},
		},
	}

	if !b.CertificateBound {
		client.DPOPSigningAlgorithm = oidc.SigningAlgECDSAUsingP256AndSHA256
	}

	return client
}

func newFAPISchemaJWK(kid, alg string, public crypto.PublicKey) (jwk schema.JWK, err error) {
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
		ID:                          id,
		Name:                        name,
		RedirectURIs:                []string{b.SuiteURL.JoinPath("test", "a", alias, "callback").String() + suffix}, //nolint:gosec // Test URLs.
		AuthorizationPolicy:         b.Policy,
		ConsentMode:                 b.Consent,
		Public:                      false,
		Scopes:                      []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile, oidc.ScopeEmail, oidc.ScopePhone, oidc.ScopeAddress},
		ResponseTypes:               []string{oidc.ResponseTypeAuthorizationCodeFlow},
		GrantTypes:                  []string{oidc.GrantTypeAuthorizationCode, oidc.GrantTypeRefreshToken},
		ResponseModes:               []string{oidc.ResponseModeQuery},
		TokenEndpointAuthMethod:     oidc.ClientAuthMethodPrivateKeyJWT,
		TokenEndpointAuthSigningAlg: alg,
		IDTokenSignedResponseAlg:    oidc.SigningAlgRSAPSSUsingSHA256,
		JSONWebKeys:                 []schema.JWK{jwk},
		DPoPBoundAccessTokens:       true,
		SecurityProfile:             oidc.SecurityProfileFAPI2,

		ClientAssertionJWTValidationHeaderAllowEmptyType: true,
		ClientAssertionJWTValidationHeaderAllowTypes:     []string{jwt.JSONWebTokenTypeClientAuthentication, jwt.JSONWebTokenTypeJWT},
	}

	if b.MutualTLS {
		client.TokenEndpointAuthMethod = oidc.ClientAuthMethodTLSClientAuth
		client.TokenEndpointAuthSigningAlg = ""
		client.ClientAssertionJWTValidationHeaderAllowEmptyType = false
		client.ClientAssertionJWTValidationHeaderAllowTypes = nil
	}

	if b.CertificateBound {
		client.DPoPBoundAccessTokens = false
		client.TLSClientCertificateBoundAccessTokens = true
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

// FAPI2Builders returns the FAPI 2.0 conformance suite builders. The mutual TLS builders serve their endpoint aliases at
// mutualTLSURL.
func FAPI2Builders(version, consent, policy, brand string, suiteURL, autheliaURL, mutualTLSURL *url.URL) []*FAPI2SuiteBuilder {
	return []*FAPI2SuiteBuilder{
		{brand, false, false, false, version, consent, policy, suiteURL, autheliaURL, mutualTLSURL},
		{brand, true, false, false, version, consent, policy, suiteURL, autheliaURL, mutualTLSURL},
		{brand, false, true, true, version, consent, policy, suiteURL, autheliaURL, mutualTLSURL},
		{brand, true, true, true, version, consent, policy, suiteURL, autheliaURL, mutualTLSURL},
		{brand, false, false, true, version, consent, policy, suiteURL, autheliaURL, mutualTLSURL},
		{brand, false, true, false, version, consent, policy, suiteURL, autheliaURL, mutualTLSURL},
	}
}

const fapiCertificateOrganization = "Authelia"

// fapiCertificateRoles distinguishes the subjects of the client certificates of the clients of a Suite, in the order of
// the clients. The common name is kept within the 64 characters X.520 permits by using these rather than the client id.
var fapiCertificateRoles = []string{"client", "client2"}

// fapiCertificate is a PEM encoded certificate, its PEM encoded PKCS #8 private key, and its subject in RFC 4514 form.
type fapiCertificate struct {
	certificate string
	key         string
	subject     string

	parsed  *x509.Certificate
	private *ecdsa.PrivateKey
}

// newFAPICertificate returns a certificate authority for subject when issuer is nil, otherwise a client certificate for
// subject issued by issuer.
func newFAPICertificate(subject pkix.Name, issuer *fapiCertificate) (certificate *fapiCertificate, err error) {
	var key *ecdsa.PrivateKey

	if key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
		return nil, fmt.Errorf("error generating the key: %w", err)
	}

	var serial *big.Int

	if serial, err = rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128)); err != nil {
		return nil, fmt.Errorf("error generating the serial number: %w", err)
	}

	now := time.Now()

	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               subject,
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(time.Hour * 24 * 30),
		BasicConstraintsValid: true,
	}

	parent, signer := template, key

	if issuer == nil {
		template.IsCA = true
		template.MaxPathLenZero = true
		template.KeyUsage = x509.KeyUsageCertSign | x509.KeyUsageCRLSign
	} else {
		template.KeyUsage = x509.KeyUsageDigitalSignature
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
		parent, signer = issuer.parsed, issuer.private
	}

	var der, pkcs8 []byte

	if der, err = x509.CreateCertificate(rand.Reader, template, parent, &key.PublicKey, signer); err != nil {
		return nil, fmt.Errorf("error creating the certificate: %w", err)
	}

	certificate = &fapiCertificate{private: key}

	if certificate.parsed, err = x509.ParseCertificate(der); err != nil {
		return nil, fmt.Errorf("error parsing the certificate: %w", err)
	}

	if pkcs8, err = x509.MarshalPKCS8PrivateKey(key); err != nil {
		return nil, fmt.Errorf("error marshaling the key: %w", err)
	}

	certificate.certificate = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	certificate.key = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}))
	certificate.subject = certificate.parsed.Subject.String()

	return certificate, nil
}
