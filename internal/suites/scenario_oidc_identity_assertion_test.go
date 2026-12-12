// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"

	"authelia.com/provider/jose"
	"authelia.com/provider/jose/jwt"

	"github.com/authelia/authelia/v4/internal/oidc"
)

type OIDCIdentityAssertionScenario struct {
	suite.Suite

	client *http.Client
	key    *rsa.PrivateKey
}

func NewOIDCIdentityAssertionScenario() *OIDCIdentityAssertionScenario {
	return &OIDCIdentityAssertionScenario{}
}

func (s *OIDCIdentityAssertionScenario) SetupSuite() {
	s.client = NewHTTPClient()

	data, err := os.ReadFile("common/pki/private.backend.pem")
	s.Require().NoError(err)

	block, _ := pem.Decode(data)
	s.Require().NotNil(block)

	var (
		key any
		ok  bool
	)

	if key, err = x509.ParsePKCS8PrivateKey(block.Bytes); err != nil {
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	}

	s.Require().NoError(err)

	s.key, ok = key.(*rsa.PrivateKey)
	s.Require().True(ok)
}

func (s *OIDCIdentityAssertionScenario) post(path string, form url.Values) (status int, body map[string]any) {
	form.Set("client_id", "idjag-redeem")
	form.Set("client_secret", "foobar")

	resp, err := s.client.PostForm(fmt.Sprintf("%s/api/oidc/%s", LoginBaseURL, path), form)
	s.Require().NoError(err)

	defer resp.Body.Close()

	s.Require().NoError(json.NewDecoder(resp.Body).Decode(&body))

	return resp.StatusCode, body
}

func (s *OIDCIdentityAssertionScenario) grant(key *rsa.PrivateKey, amr string) (assertion string) {
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "idp"}},
		(&jose.SignerOptions{}).WithType("oauth-id-jag+jwt"),
	)
	s.Require().NoError(err)

	now := time.Now()

	assertion, err = jwt.Signed(signer).Claims(map[string]any{
		oidc.ClaimIssuer:                         "https://idp.example.com",
		oidc.ClaimSubject:                        "john",
		oidc.ClaimAudience:                       LoginBaseURL,
		oidc.ClaimClientIdentifier:               "idjag-redeem",
		oidc.ClaimJWTID:                          uuid.NewString(),
		oidc.ClaimIssuedAt:                       now.Unix(),
		oidc.ClaimExpirationTime:                 now.Add(time.Minute * 5).Unix(),
		oidc.ClaimScope:                          oidc.ScopeProfile,
		oidc.ClaimAuthenticationMethodsReference: []string{amr},
	}).Serialize()
	s.Require().NoError(err)

	return assertion
}

func (s *OIDCIdentityAssertionScenario) redeem(assertion string) (status int, body map[string]any) {
	return s.post("token", url.Values{"grant_type": {oidc.GrantTypeJWTBearer}, "assertion": {assertion}})
}

func (s *OIDCIdentityAssertionScenario) TestShouldRedeemGrantOnlyOnce() {
	assertion := s.grant(s.key, "mfa")

	status, body := s.redeem(assertion)
	s.Require().Equal(http.StatusOK, status, body)

	token, ok := body["access_token"].(string)
	s.Require().True(ok)

	status, introspection := s.post("introspection", url.Values{"token": {token}})
	s.Require().Equal(http.StatusOK, status, introspection)
	s.Equal(true, introspection[oidc.ClaimActive])
	s.Equal("idjag-redeem", introspection[oidc.ClaimClientIdentifier])
	s.Equal(oidc.ScopeProfile, introspection[oidc.ClaimScope])
	s.NotEmpty(introspection[oidc.ClaimSubject])

	status, body = s.redeem(assertion)
	s.Equal(http.StatusBadRequest, status, body)
	s.Equal("invalid_grant", body["error"], body)
}

func (s *OIDCIdentityAssertionScenario) TestShouldNotApplyNetworkRuleToClientIP() {
	status, body := s.redeem(s.grant(s.key, "pwd"))

	s.Equal(http.StatusBadRequest, status, body)
	s.Equal("invalid_grant", body["error"], body)
	s.Contains(body["error_description"], "is insufficient for the client's authorization policy")
}

func (s *OIDCIdentityAssertionScenario) TestShouldRejectGrantSignedWithUntrustedKey() {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	s.Require().NoError(err)

	status, body := s.redeem(s.grant(key, "mfa"))

	s.Equal(http.StatusBadRequest, status, body)
	s.Equal("invalid_grant", body["error"], body)
}

func TestRunOIDCIdentityAssertion(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewOIDCIdentityAssertionScenario())
}
