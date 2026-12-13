// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/stretchr/testify/suite"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

type MutualTLSHeadersScenario struct {
	suite.Suite

	header             string
	requireCertificate bool

	certificate *tls.Certificate
	other       *tls.Certificate
	leaf        *x509.Certificate

	tokenEndpoint         string
	introspectionEndpoint string
}

func NewMutualTLSHeadersScenario(implementation string, requireCertificate bool) *MutualTLSHeadersScenario {
	return &MutualTLSHeadersScenario{
		header:             schema.MTLSImplementations[implementation].Leaf,
		requireCertificate: requireCertificate,
	}
}

func (s *MutualTLSHeadersScenario) SetupSuite() {
	certificate, err := tls.LoadX509KeyPair("common/pki/public.mtls.crt", "common/pki/private.mtls.pem")
	s.Require().NoError(err)

	s.leaf, err = x509.ParseCertificate(certificate.Certificate[0])
	s.Require().NoError(err)

	s.certificate = &certificate
	s.other = s.newSelfSignedCertificate()

	aliases := s.discoverMutualTLSEndpointAliases(60 * time.Second)

	s.tokenEndpoint = aliases["token_endpoint"]
	s.introspectionEndpoint = aliases["introspection_endpoint"]

	s.Require().True(strings.HasPrefix(s.tokenEndpoint, "https://mtls.example.com:"), s.tokenEndpoint)
	s.Require().True(strings.HasPrefix(s.introspectionEndpoint, "https://mtls.example.com:"), s.introspectionEndpoint)
}

func (s *MutualTLSHeadersScenario) TestShouldBindTheAccessTokenToTheClientCertificate() {
	client := s.newClient(s.certificate)

	status, body, err := s.request(client, s.tokenEndpoint, "", url.Values{"grant_type": []string{"client_credentials"}}, false)
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, status, body)

	token, ok := body["access_token"].(string)
	s.Require().True(ok, body)

	status, body, err = s.request(client, s.introspectionEndpoint, "", url.Values{"token": []string{token}}, false)
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, status, body)

	s.Equal(true, body["active"])

	cnf, ok := body["cnf"].(map[string]any)
	s.Require().True(ok, body)

	s.Equal(oauthelia2.X509CertificateSHA256Thumbprint(s.leaf), cnf["x5t#S256"])
}

func (s *MutualTLSHeadersScenario) TestShouldReplaceAForgedHeaderWithThePresentedCertificate() {
	status, body, err := s.request(s.newClient(s.other), s.tokenEndpoint, "", url.Values{"grant_type": []string{"client_credentials"}}, true)
	s.Require().NoError(err)

	s.Equal(http.StatusBadRequest, status, body)
	s.Equal("invalid_client", body["error"])
}

func (s *MutualTLSHeadersScenario) TestShouldNotTrustAForgedHeaderWithoutACertificate() {
	status, body, err := s.request(s.newClient(nil), s.tokenEndpoint, "", url.Values{"grant_type": []string{"client_credentials"}}, true)

	if s.requireCertificate {
		s.Error(err)

		return
	}

	s.Require().NoError(err)

	s.Equal(http.StatusBadRequest, status, body)
	s.Equal("invalid_client", body["error"])
}

func (s *MutualTLSHeadersScenario) TestShouldNotTrustAForgedHeaderOnTheMainHost() {
	status, body, err := s.request(s.newClient(nil), LoginBaseURL+"/api/oidc/token", "", url.Values{"grant_type": []string{"client_credentials"}}, true)
	s.Require().NoError(err)

	s.Equal(http.StatusBadRequest, status, body)
	s.Equal("invalid_client", body["error"])
}

func (s *MutualTLSHeadersScenario) TestShouldRemoveAForgedHeaderSentDirectlyToAuthelia() {
	status, body, err := s.request(s.newClient(nil), AutheliaBaseURL+"/api/oidc/token", strings.TrimPrefix(LoginBaseURL, "https://"), url.Values{"grant_type": []string{"client_credentials"}}, true)
	s.Require().NoError(err)

	s.Equal(http.StatusBadRequest, status, body)
	s.Equal("invalid_client", body["error"])
}

func (s *MutualTLSHeadersScenario) request(client *http.Client, endpoint, host string, form url.Values, forge bool) (status int, body map[string]any, err error) {
	form.Set("client_id", "mtls-self-signed")

	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, err
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	if host != "" {
		req.Host = host
	}

	if forge {
		req.Header.Set(s.header, fmt.Sprintf(":%s:", base64.StdEncoding.EncodeToString(s.leaf.Raw)))
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}

	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, err
	}

	if err = json.Unmarshal(data, &body); err != nil {
		return resp.StatusCode, nil, fmt.Errorf("failed to decode the response body '%s': %w", data, err)
	}

	return resp.StatusCode, body, nil
}

func (s *MutualTLSHeadersScenario) newClient(certificate *tls.Certificate) *http.Client {
	transport := NewHTTPTransport()

	if certificate != nil {
		transport.TLSClientConfig.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			return certificate, nil
		}
	}

	return &http.Client{
		Transport: transport,
		Timeout:   10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func (s *MutualTLSHeadersScenario) newSelfSignedCertificate() *tls.Certificate {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	s.Require().NoError(err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "mtls-unregistered.example.com"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	s.Require().NoError(err)

	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func (s *MutualTLSHeadersScenario) discoverMutualTLSEndpointAliases(timeout time.Duration) (aliases map[string]string) {
	client := NewHTTPClient()
	endpoint := fmt.Sprintf("%s/.well-known/openid-configuration", LoginBaseURL)
	deadline := time.Now().Add(timeout)

	for {
		var (
			metadata struct {
				Aliases map[string]string `json:"mtls_endpoint_aliases"`
			}
			err error
		)

		if err = s.fetchJSON(client, endpoint, &metadata); err == nil && len(metadata.Aliases) != 0 {
			return metadata.Aliases
		}

		if time.Now().After(deadline) {
			s.Require().FailNowf("failed to discover the mutual tls endpoint aliases", "within %s: %v", timeout, err)
		}

		time.Sleep(time.Second)
	}
}

func (s *MutualTLSHeadersScenario) fetchJSON(client *http.Client, endpoint string, v any) (err error) {
	resp, err := client.Get(endpoint)
	if err != nil {
		return err
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status code %d", resp.StatusCode)
	}

	return json.NewDecoder(resp.Body).Decode(v)
}
