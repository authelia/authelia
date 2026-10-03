// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/metrics"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/templates"
	"github.com/authelia/authelia/v4/internal/utils"
)

func TestShouldRaiseErrorWhenClientDoesNotSkipVerify(t *testing.T) {
	privateKeyBuilder := utils.ECDSAKeyBuilder{}.WithCurve(elliptic.P256())
	certificateContext, err := NewCertificateContext(privateKeyBuilder)
	require.NoError(t, err)

	defer certificateContext.Close()

	tlsServerContext, err := NewTLSServerContext(schema.Configuration{
		Server: schema.Server{
			Address: &schema.AddressTCP{Address: schema.NewAddressFromNetworkValues("tcp", "127.0.0.1", 0)},
			TLS: schema.ServerTLS{
				Certificate: certificateContext.Certificates[0].CertFile.Name(),
				Key:         certificateContext.Certificates[0].KeyFile.Name(),
			},
		},
	})
	require.NoError(t, err)

	defer tlsServerContext.Close()

	req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("https://local.example.com:%d", tlsServerContext.Port()), nil)
	require.NoError(t, err)

	_, err = NewTestClient(nil).Do(req)
	require.Error(t, err)

	require.Contains(t, err.Error(), "x509: certificate signed by unknown authority")
}

func TestShouldServeOverTLSWhenClientDoesSkipVerify(t *testing.T) {
	privateKeyBuilder := utils.ECDSAKeyBuilder{}.WithCurve(elliptic.P256())
	certificateContext, err := NewCertificateContext(privateKeyBuilder)
	require.NoError(t, err)

	defer certificateContext.Close()

	tlsServerContext, err := NewTLSServerContext(schema.Configuration{
		Server: schema.Server{
			Address: &schema.AddressTCP{Address: schema.NewAddressFromNetworkValues("tcp", "127.0.0.1", 0)},
			TLS: schema.ServerTLS{
				Certificate: certificateContext.Certificates[0].CertFile.Name(),
				Key:         certificateContext.Certificates[0].KeyFile.Name(),
			},
		},
	})
	require.NoError(t, err)

	defer tlsServerContext.Close()

	req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("https://local.example.com:%d/api/notfound", tlsServerContext.Port()), nil)
	require.NoError(t, err)

	client := NewTestClient(&tls.Config{InsecureSkipVerify: true}) //nolint:gosec // Needs to be enabled in tests. Not used in production.

	res, err := client.Do(req)
	require.NoError(t, err)

	defer res.Body.Close()

	_, err = io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.Equal(t, "404 Not Found", res.Status)
}

func TestShouldServeOverTLSWhenClientHasProperRootCA(t *testing.T) {
	privateKeyBuilder := utils.ECDSAKeyBuilder{}.WithCurve(elliptic.P256())
	certificateContext, err := NewCertificateContext(privateKeyBuilder)
	require.NoError(t, err)

	defer certificateContext.Close()

	tlsServerContext, err := NewTLSServerContext(schema.Configuration{
		Server: schema.Server{
			Address: &schema.AddressTCP{Address: schema.NewAddressFromNetworkValues("tcp", "127.0.0.1", 0)},
			TLS: schema.ServerTLS{
				Certificate: certificateContext.Certificates[0].CertFile.Name(),
				Key:         certificateContext.Certificates[0].KeyFile.Name(),
			},
		},
	})
	require.NoError(t, err)

	defer tlsServerContext.Close()

	req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("https://local.example.com:%d/api/notfound", tlsServerContext.Port()), nil)
	require.NoError(t, err)

	block, _ := pem.Decode(certificateContext.Certificates[0].CertificatePEM)
	c, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)

	rootCAs := x509.NewCertPool()
	rootCAs.AddCert(c)

	client := NewTestClient(&tls.Config{
		RootCAs:    rootCAs,
		MinVersion: tls.VersionTLS13,
	})

	res, err := client.Do(req)
	require.NoError(t, err)

	defer res.Body.Close()

	_, err = io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.Equal(t, "404 Not Found", res.Status)
}

func TestShouldRaiseWhenMutualTLSIsConfiguredAndClientIsNotAuthenticated(t *testing.T) {
	privateKeyBuilder := utils.ECDSAKeyBuilder{}.WithCurve(elliptic.P256())
	certificateContext, err := NewCertificateContext(privateKeyBuilder)
	require.NoError(t, err)

	defer certificateContext.Close()

	clientCert, err := certificateContext.GenerateCertificate()
	require.NoError(t, err)

	tlsServerContext, err := NewTLSServerContext(schema.Configuration{
		Server: schema.Server{
			Address: &schema.AddressTCP{Address: schema.NewAddressFromNetworkValues("tcp", "127.0.0.1", 0)},
			TLS: schema.ServerTLS{
				Certificate:        certificateContext.Certificates[0].CertFile.Name(),
				Key:                certificateContext.Certificates[0].KeyFile.Name(),
				ClientCertificates: []string{clientCert.CertFile.Name()},
			},
		},
	})
	require.NoError(t, err)

	defer tlsServerContext.Close()

	req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("https://local.example.com:%d/api/notfound", tlsServerContext.Port()), nil)
	require.NoError(t, err)

	rootCAs := x509.NewCertPool()
	rootCAs.AddCert(certificateContext.Certificates[0].Certificate)

	client := NewTestClient(&tls.Config{
		RootCAs:    rootCAs,
		MinVersion: tls.VersionTLS13,
	})

	_, err = client.Do(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "remote error: tls: certificate required")
}

func TestShouldServeProperlyWhenMutualTLSIsConfiguredAndClientIsAuthenticated(t *testing.T) {
	privateKeyBuilder := utils.ECDSAKeyBuilder{}.WithCurve(elliptic.P256())
	certificateContext, err := NewCertificateContext(privateKeyBuilder)
	require.NoError(t, err)

	defer certificateContext.Close()

	clientCert, err := certificateContext.GenerateCertificate()
	require.NoError(t, err)

	tlsServerContext, err := NewTLSServerContext(schema.Configuration{
		Server: schema.Server{
			Address: &schema.AddressTCP{Address: schema.NewAddressFromNetworkValues("tcp", "127.0.0.1", 0)},
			TLS: schema.ServerTLS{
				Certificate:        certificateContext.Certificates[0].CertFile.Name(),
				Key:                certificateContext.Certificates[0].KeyFile.Name(),
				ClientCertificates: []string{clientCert.CertFile.Name()},
			},
		},
	})
	require.NoError(t, err)

	defer tlsServerContext.Close()

	req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("https://local.example.com:%d/api/notfound", tlsServerContext.Port()), nil)
	require.NoError(t, err)

	rootCAs := x509.NewCertPool()
	rootCAs.AddCert(certificateContext.Certificates[0].Certificate)

	cCert, err := certificateContext.Certificates[1].TLSCertificate()
	require.NoError(t, err)

	client := NewTestClient(&tls.Config{
		RootCAs:      rootCAs,
		Certificates: []tls.Certificate{cCert},
		MinVersion:   tls.VersionTLS13,
	})

	res, err := client.Do(req)
	require.NoError(t, err)

	defer res.Body.Close()

	_, err = io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.Equal(t, "404 Not Found", res.Status)
}

func TestShouldHandleClientAuthenticationModes(t *testing.T) {
	privateKeyBuilder := utils.ECDSAKeyBuilder{}.WithCurve(elliptic.P256())

	certificateContext, err := NewCertificateContext(privateKeyBuilder)
	require.NoError(t, err)

	defer certificateContext.Close()

	trustedClient, err := certificateContext.GenerateCertificate()
	require.NoError(t, err)

	otherContext, err := NewCertificateContext(privateKeyBuilder)
	require.NoError(t, err)

	defer otherContext.Close()

	otherClient, err := otherContext.GenerateCertificate()
	require.NoError(t, err)

	untrustedClient, err := otherClient.TLSCertificate()
	require.NoError(t, err)

	trusted, err := certificateContext.Certificates[1].TLSCertificate()
	require.NoError(t, err)

	trustedCN := certificateContext.Certificates[1].Certificate.Subject.CommonName
	untrustedCN := otherClient.Certificate.Subject.CommonName

	testCases := []struct {
		name      string
		mode      string
		cas       bool
		cert      *tls.Certificate
		expectErr string
		peers     string
	}{
		{name: "ShouldRequestWithoutCertificate", mode: schema.ServerTLSClientAuthenticationRequest, peers: "0"},
		{name: "ShouldRequestWithSelfSignedCertificate", mode: schema.ServerTLSClientAuthenticationRequest, cert: &untrustedClient, peers: "1:" + untrustedCN},
		{name: "ShouldRequestWithCAsAndNoCertificate", mode: schema.ServerTLSClientAuthenticationRequest, cas: true, peers: "0"},
		{name: "ShouldVerifyIfGivenWithoutCertificate", mode: schema.ServerTLSClientAuthenticationVerifyIfGiven, cas: true, peers: "0"},
		{name: "ShouldVerifyIfGivenWithTrustedCertificate", mode: schema.ServerTLSClientAuthenticationVerifyIfGiven, cas: true, cert: &trusted, peers: "1:" + trustedCN},
		{name: "ShouldVerifyIfGivenRejectUntrustedCertificate", mode: schema.ServerTLSClientAuthenticationVerifyIfGiven, cas: true, cert: &untrustedClient, expectErr: "remote error: tls: unknown certificate authority"},
		{name: "ShouldRequireRejectNoCertificate", mode: schema.ServerTLSClientAuthenticationRequire, cas: true, expectErr: "remote error: tls: certificate required"},
		{name: "ShouldRequireDefaultRejectNoCertificate", cas: true, expectErr: "remote error: tls: certificate required"},
		{name: "ShouldRequireAcceptTrustedCertificate", mode: schema.ServerTLSClientAuthenticationRequire, cas: true, cert: &trusted, peers: "1:" + trustedCN},
		{name: "ShouldRequireWithoutCAsAcceptNoCertificate", mode: schema.ServerTLSClientAuthenticationRequire, peers: "0"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tlsConfig := schema.ServerTLS{
				Certificate:          certificateContext.Certificates[0].CertFile.Name(),
				Key:                  certificateContext.Certificates[0].KeyFile.Name(),
				ClientAuthentication: tc.mode,
			}

			if tc.cas {
				tlsConfig.ClientCertificates = []string{trustedClient.CertFile.Name()}
			}

			tlsServerContext, err := NewTLSServerContext(schema.Configuration{
				Server: schema.Server{
					Address: schema.DefaultServerConfiguration.Address,
					TLS:     tlsConfig,
				},
			})
			require.NoError(t, err)

			defer tlsServerContext.Close()

			req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("https://local.example.com:%d/test/peer-certificates", tlsServerContext.Port()), nil)
			require.NoError(t, err)

			rootCAs := x509.NewCertPool()
			rootCAs.AddCert(certificateContext.Certificates[0].Certificate)

			clientConfig := &tls.Config{RootCAs: rootCAs, MinVersion: tls.VersionTLS13}

			if tc.cert != nil {
				clientConfig.Certificates = []tls.Certificate{*tc.cert}
			}

			res, err := NewTestClient(clientConfig).Do(req)
			if tc.expectErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectErr)

				return
			}

			require.NoError(t, err)

			defer res.Body.Close()

			body, err := io.ReadAll(res.Body)
			require.NoError(t, err)

			assert.Equal(t, "200 OK", res.Status)
			assert.Equal(t, tc.peers, string(body))
		})
	}
}

func TestNewMetrics(t *testing.T) {
	mustNewPrometheus := func(t *testing.T) metrics.Provider {
		prometheus, err := metrics.NewPrometheus()
		require.NoError(t, err)

		return prometheus
	}

	testCases := []struct {
		name           string
		config         *schema.Configuration
		providers      middlewares.Providers
		expectServer   bool
		expectListener bool
		err            bool
	}{
		{
			"ShouldReturnNilWhenMetricsProviderNil",
			&schema.Configuration{},
			middlewares.Providers{},
			false,
			false,
			false,
		},
		{
			"ShouldCreateServerWhenMetricsEnabled",
			&schema.Configuration{
				Telemetry: schema.Telemetry{
					Metrics: schema.TelemetryMetrics{
						Enabled: true,
						Address: &schema.AddressTCP{
							Address: schema.NewAddressFromNetworkPathValues("tcp", "127.0.0.1", 0, "/metrics"),
						},
					},
				},
			},
			middlewares.Providers{
				Metrics: mustNewPrometheus(t),
			},
			true,
			true,
			false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server, listener, paths, isTLS, err := NewMetrics(tc.config, tc.providers)

			if tc.err {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			if tc.expectServer {
				assert.NotNil(t, server)
				assert.NotEmpty(t, paths)
				assert.False(t, isTLS)
			} else {
				assert.Nil(t, server)
			}

			if tc.expectListener {
				assert.NotNil(t, listener)

				if listener != nil {
					listener.Close()
				}
			} else {
				assert.Nil(t, listener)
			}
		})
	}
}

type TemporaryCertificate struct {
	CertFile *os.File
	KeyFile  *os.File

	Certificate *x509.Certificate

	CertificatePEM []byte
	KeyPEM         []byte
}

func (tc TemporaryCertificate) TLSCertificate() (tls.Certificate, error) {
	return tls.LoadX509KeyPair(tc.CertFile.Name(), tc.KeyFile.Name())
}

func (tc *TemporaryCertificate) Close() {
	if tc.CertFile != nil {
		tc.CertFile.Close()
	}

	if tc.KeyFile != nil {
		tc.KeyFile.Close()
	}
}

type CertificateContext struct {
	Certificates      []TemporaryCertificate
	privateKeyBuilder utils.PrivateKeyBuilder
}

func NewCertificateContext(privateKeyBuilder utils.PrivateKeyBuilder) (*CertificateContext, error) {
	certificateContext := new(CertificateContext)
	certificateContext.privateKeyBuilder = privateKeyBuilder

	cert, err := certificateContext.GenerateCertificate()
	if err != nil {
		return nil, err
	}

	certificateContext.Certificates = []TemporaryCertificate{*cert}

	return certificateContext, nil
}

func (cc *CertificateContext) GenerateCertificate() (*TemporaryCertificate, error) {
	certBytes, keyBytes, err := utils.GenerateCertificate(cc.privateKeyBuilder,
		[]string{"authelia.com", "example.org", "local.example.com"},
		time.Now(), 3*time.Hour, false)
	if err != nil {
		return nil, fmt.Errorf("unable to generate certificate: %v", err)
	}

	tmpCertificate := new(TemporaryCertificate)

	certFile, err := os.CreateTemp("", "cert")
	if err != nil {
		return nil, fmt.Errorf("unable to create temp file for certificate: %v", err)
	}

	tmpCertificate.CertFile = certFile
	tmpCertificate.CertificatePEM = certBytes

	block, _ := pem.Decode(certBytes)

	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("unable to parse certificate: %v", err)
	}

	tmpCertificate.Certificate = c

	err = os.WriteFile(tmpCertificate.CertFile.Name(), certBytes, 0600)
	if err != nil {
		tmpCertificate.Close()
		return nil, fmt.Errorf("unable to write certificates in file: %v", err)
	}

	keyFile, err := os.CreateTemp("", "key")
	if err != nil {
		tmpCertificate.Close()
		return nil, fmt.Errorf("unable to create temp file for private key: %v", err)
	}

	tmpCertificate.KeyFile = keyFile
	tmpCertificate.KeyPEM = keyBytes

	err = os.WriteFile(tmpCertificate.KeyFile.Name(), keyBytes, 0600)
	if err != nil {
		tmpCertificate.Close()
		return nil, fmt.Errorf("unable to write private key in file: %v", err)
	}

	cc.Certificates = append(cc.Certificates, *tmpCertificate)

	return tmpCertificate, nil
}

func (cc *CertificateContext) Close() {
	for _, tc := range cc.Certificates {
		tc.Close()
	}
}

type TLSServerContext struct {
	server *fasthttp.Server
	port   int
}

func NewTLSServerContext(configuration schema.Configuration) (serverContext *TLSServerContext, err error) {
	serverContext = new(TLSServerContext)

	providers := middlewares.NewProvidersBasic()

	providers.Random = random.NewMathematical()

	providers.Templates, err = templates.New(templates.Config{EmailTemplatesPath: configuration.Notifier.TemplatePath})
	if err != nil {
		return nil, err
	}

	s, listener, _, _, err := New(&configuration, providers)
	if err != nil {
		return nil, err
	}

	next := s.Handler

	s.Handler = func(ctx *fasthttp.RequestCtx) {
		if string(ctx.Path()) != "/test/peer-certificates" {
			next(ctx)

			return
		}

		state := ctx.TLSConnectionState()
		if state == nil || len(state.PeerCertificates) == 0 {
			ctx.SetBodyString("0")

			return
		}

		ctx.SetBodyString(fmt.Sprintf("%d:%s", len(state.PeerCertificates), state.PeerCertificates[0].Subject.CommonName))
	}

	serverContext.server = s

	go func() {
		err := s.Serve(listener)
		if err != nil {
			logging.Logger().Fatal(err)
		}
	}()

	addrSplit := strings.Split(listener.Addr().String(), ":")
	if len(addrSplit) > 1 {
		port, err := strconv.ParseInt(addrSplit[len(addrSplit)-1], 10, 32)
		if err != nil {
			return nil, fmt.Errorf("unable to parse port from address: %v", err)
		}

		serverContext.port = int(port)
	}

	return serverContext, nil
}

func (sc *TLSServerContext) Port() int {
	return sc.port
}

func (sc *TLSServerContext) Close() error {
	return sc.server.Shutdown()
}

func NewTestClient(config *tls.Config) *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: config,
			DialContext:     dialLoopback,
		},
	}
}

func dialLoopback(ctx context.Context, network, addr string) (conn net.Conn, err error) {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}

	dialer := &net.Dialer{}

	return dialer.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
}
