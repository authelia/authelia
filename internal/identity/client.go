// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/hashicorp/go-retryablehttp"

	"authelia.com/client/oauth2"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/random"
)

type providerOptions struct {
	caCertPool *x509.CertPool
	clock      clock.Provider
	random     random.Provider
	replay     oauth2.LogoutReplay
}

func newProviderClient(caCertPool *x509.CertPool, cipherSuites ...uint16) (client *retryablehttp.Client) {
	client = retryablehttp.NewClient()
	client.Logger = nil
	client.RetryMax = 2
	client.HTTPClient = newRequestClient(caCertPool, cipherSuites...)
	client.HTTPClient.CheckRedirect = checkProviderRedirect
	client.CheckRetry = func(ctx context.Context, resp *http.Response, err error) (bool, error) {
		if errors.Is(err, ErrRedirectInsecure) {
			return false, err
		}

		return retryablehttp.DefaultRetryPolicy(ctx, resp, err)
	}

	return client
}

// newRequestClient returns the client for requests which have credentials, such as those with an authorization code. They
// are never retried, as the provider may have used the credential even though the request failed.
func newRequestClient(caCertPool *x509.CertPool, cipherSuites ...uint16) (client *http.Client) {
	return &http.Client{Timeout: time.Second * 10, Transport: newProviderTransport(caCertPool, cipherSuites...)}
}

// newFetchClient returns the client for the metadata and keys of a provider, which are retried. The last response is
// returned once the retries are exhausted, so that the error describes it.
func newFetchClient(caCertPool *x509.CertPool, cipherSuites ...uint16) (client *http.Client) {
	retryable := newProviderClient(caCertPool, cipherSuites...)

	retryable.ErrorHandler = retryablehttp.PassthroughErrorHandler

	return retryable.StandardClient()
}

func checkProviderRedirect(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" {
		return fmt.Errorf("%w: the location is '%s'", ErrRedirectInsecure, req.URL.Redacted())
	}

	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}

	return nil
}

func newProviderTransport(caCertPool *x509.CertPool, cipherSuites ...uint16) (transport *http.Transport) {
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = t.Clone()
	} else {
		transport = &http.Transport{}
	}

	transport.TLSClientConfig = &tls.Config{RootCAs: caCertPool, MinVersion: tls.VersionTLS12, CipherSuites: cipherSuites}

	return transport
}
