// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"os"

	"github.com/sirupsen/logrus"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
)

// New Create Authelia's internal web server with the given configuration and providers.
func New(config *schema.Configuration, providers middlewares.Providers) (server *fasthttp.Server, listener net.Listener, paths []string, isTLS bool, err error) {
	var handler fasthttp.RequestHandler

	if err = providers.Templates.LoadTemplatedAssets(templatedAssets()); err != nil {
		return nil, nil, nil, false, fmt.Errorf("error occurred initializing main server: error occurred loading templated assets: %w", err)
	}

	if handler, err = handlerMain(config, providers); err != nil {
		return nil, nil, nil, false, fmt.Errorf("error occurred initializing main server: error occurred loading the handlers: %w", err)
	}

	server = &fasthttp.Server{
		ErrorHandler:          handleError("server", config.Server.Headers.TrustedProxies),
		Handler:               handler,
		NoDefaultServerHeader: true,
		ReadBufferSize:        config.Server.Buffers.Read,
		WriteBufferSize:       config.Server.Buffers.Write,
		ReadTimeout:           config.Server.Timeouts.Read,
		WriteTimeout:          config.Server.Timeouts.Write,
		IdleTimeout:           config.Server.Timeouts.Idle,
		Logger:                logging.LoggerPrintf(logrus.DebugLevel),
	}

	if listener, err = config.Server.Address.Listener(); err != nil {
		return nil, nil, nil, false, fmt.Errorf("error occurred initializing main server listener for address '%s': %w", config.Server.Address.String(), err)
	}

	if config.Server.TLS.Certificate != "" && config.Server.TLS.Key != "" {
		isTLS = true

		if err = server.AppendCert(config.Server.TLS.Certificate, config.Server.TLS.Key); err != nil {
			return nil, nil, nil, false, fmt.Errorf("error occurred initializing main server tls parameters: failed to load certificate '%s' or private key '%s': %w", config.Server.TLS.Certificate, config.Server.TLS.Key, err)
		}

		if len(config.Server.TLS.ClientCertificates) > 0 {
			caCertPool := x509.NewCertPool()

			var cert []byte

			for _, path := range config.Server.TLS.ClientCertificates {
				if cert, err = os.ReadFile(path); err != nil {
					return nil, nil, nil, false, fmt.Errorf("error occurred initializing main server tls parameters: failed to load client certificate '%s': %w", path, err)
				}

				caCertPool.AppendCertsFromPEM(cert)
			}

			// ClientCAs should never be nil, otherwise the system cert pool is used for client authentication
			// but we don't want everybody on the Internet to be able to authenticate.
			server.TLSConfig.ClientCAs = caCertPool
			server.TLSConfig.ClientAuth = clientAuthType(config.Server.TLS.ClientAuthentication)
		} else if config.Server.TLS.ClientAuthentication == schema.ServerTLSClientAuthenticationRequest {
			server.TLSConfig.ClientAuth = tls.RequestClientCert
		}

		listener = tls.NewListener(listener, server.TLSConfig.Clone())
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

func clientAuthType(mode string) tls.ClientAuthType {
	switch mode {
	case schema.ServerTLSClientAuthenticationVerifyIfGiven:
		return tls.VerifyClientCertIfGiven
	case schema.ServerTLSClientAuthenticationRequest:
		return tls.RequestClientCert
	default:
		return tls.RequireAndVerifyClientCert
	}
}

// NewMetrics creates a metrics server.
func NewMetrics(config *schema.Configuration, providers middlewares.Providers) (server *fasthttp.Server, listener net.Listener, paths []string, tls bool, err error) {
	if providers.Metrics == nil {
		return
	}

	server = &fasthttp.Server{
		ErrorHandler:          handleError("telemetry.metrics", config.Server.Headers.TrustedProxies),
		NoDefaultServerHeader: true,
		Handler:               handlerMetrics(providers.Metrics, config.Telemetry.Metrics.Address.RouterPath()),
		ReadBufferSize:        config.Telemetry.Metrics.Buffers.Read,
		WriteBufferSize:       config.Telemetry.Metrics.Buffers.Write,
		ReadTimeout:           config.Telemetry.Metrics.Timeouts.Read,
		WriteTimeout:          config.Telemetry.Metrics.Timeouts.Write,
		IdleTimeout:           config.Telemetry.Metrics.Timeouts.Idle,
		Logger:                logging.LoggerPrintf(logrus.DebugLevel),
	}

	if listener, err = config.Telemetry.Metrics.Address.Listener(); err != nil {
		return nil, nil, nil, false, fmt.Errorf("error occurred initializing metrics telemetry server listener for address '%s': %w", config.Telemetry.Metrics.Address.String(), err)
	}

	return server, listener, []string{config.Telemetry.Metrics.Address.RouterPath()}, false, nil
}
