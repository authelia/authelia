// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"

	"github.com/sirupsen/logrus"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
)

// New Create Authelia's internal web server with the given configuration and providers. When isTLS is true the
// server must be started with ServeTLS using empty certificate and key paths as the certificates are configured in the
// TLSConfig, otherwise with Serve.
func New(config *schema.Configuration, providers middlewares.Providers) (server *http.Server, listener net.Listener, paths []string, isTLS bool, err error) {
	var handler http.Handler

	if err = providers.Templates.LoadTemplatedAssets(assets); err != nil {
		return nil, nil, nil, false, fmt.Errorf("error occurred initializing main server: error occurred loading templated assets: %w", err)
	}

	if handler, err = handlerMain(config, providers); err != nil {
		return nil, nil, nil, false, fmt.Errorf("error occurred initializing main server: error occurred loading the handlers: %w", err)
	}

	isTLS = config.Server.TLS.Certificate != "" && config.Server.TLS.Key != ""

	server = newServer(handler, config.Server.Buffers, config.Server.Timeouts, isTLS)

	if listener, err = config.Server.Address.Listener(); err != nil {
		return nil, nil, nil, false, fmt.Errorf("error occurred initializing main server listener for address '%s': %w", config.Server.Address.String(), err)
	}

	if isTLS {
		if err = configureTLS(server, config.Server.TLS); err != nil {
			_ = listener.Close()

			return nil, nil, nil, false, err
		}
	}

	paths = []string{"/"}

	switch config.Server.Address.RouterPath() {
	case "/", "":
		break
	default:
		paths = append(paths, config.Server.Address.RouterPath())
	}

	return server, listener, paths, isTLS, nil
}

// NewMetrics creates a metrics server.
func NewMetrics(config *schema.Configuration, providers middlewares.Providers) (server *http.Server, listener net.Listener, paths []string, tls bool, err error) {
	if providers.Metrics == nil {
		return
	}

	server = newServer(handlerMetrics(providers.Metrics, config.Telemetry.Metrics.Address.RouterPath()), config.Telemetry.Metrics.Buffers, config.Telemetry.Metrics.Timeouts, false)

	if listener, err = config.Telemetry.Metrics.Address.Listener(); err != nil {
		return nil, nil, nil, false, fmt.Errorf("error occurred initializing metrics telemetry server listener for address '%s': %w", config.Telemetry.Metrics.Address.String(), err)
	}

	return server, listener, []string{config.Telemetry.Metrics.Address.RouterPath()}, false, nil
}

func configureTLS(server *http.Server, config schema.ServerTLS) (err error) {
	var certificate tls.Certificate

	if certificate, err = tls.LoadX509KeyPair(config.Certificate, config.Key); err != nil {
		return fmt.Errorf("error occurred initializing main server tls parameters: failed to load certificate '%s' or private key '%s': %w", config.Certificate, config.Key, err)
	}

	server.TLSConfig = &tls.Config{
		Certificates: []tls.Certificate{certificate},
		MinVersion:   tls.VersionTLS12,
	}

	if len(config.ClientCertificates) == 0 {
		return nil
	}

	caCertPool := x509.NewCertPool()

	var cert []byte

	for _, path := range config.ClientCertificates {
		if cert, err = os.ReadFile(path); err != nil {
			return fmt.Errorf("error occurred initializing main server tls parameters: failed to load client certificate '%s': %w", path, err)
		}

		caCertPool.AppendCertsFromPEM(cert)
	}

	// ClientCAs should never be nil, otherwise the system cert pool is used for client authentication
	// but we don't want everybody on the Internet to be able to authenticate.
	server.TLSConfig.ClientCAs = caCertPool
	server.TLSConfig.ClientAuth = tls.RequireAndVerifyClientCert

	return nil
}

func newServer(handler http.Handler, buffers schema.ServerBuffers, timeouts schema.ServerTimeouts, isTLS bool) *http.Server {
	protocols := &http.Protocols{}

	protocols.SetHTTP1(true)

	if isTLS {
		protocols.SetHTTP2(true)
	} else {
		protocols.SetUnencryptedHTTP2(true)
	}

	return &http.Server{
		Handler:        handler,
		ReadTimeout:    timeouts.Read,
		WriteTimeout:   timeouts.Write,
		IdleTimeout:    timeouts.Idle,
		MaxHeaderBytes: buffers.Read,
		ErrorLog:       log.New(&debugLogWriter{logger: logging.LoggerPrintf(logrus.DebugLevel)}, "", 0),
		Protocols:      protocols,
	}
}

type debugLogWriter struct {
	logger *logging.PrintfLogger
}

func (w *debugLogWriter) Write(p []byte) (n int, err error) {
	w.logger.Printf("%s", strings.TrimSuffix(string(p), "\n"))

	return len(p), nil
}
