// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type trackingReadCloser struct {
	io.Reader
	closed bool
}

func (r *trackingReadCloser) Close() error {
	r.closed = true
	return nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestGetSectorIdentifierURICacheClosesBody(t *testing.T) {
	testCases := []struct {
		name      string
		body      string
		expectErr bool
	}{
		{name: "ValidJSON", body: `["https://app.example.com/callback"]`},
		{name: "InvalidJSON", body: `not json`, expectErr: true},
	}

	u, err := url.Parse("https://example.com/sector.json")
	require.NoError(t, err)

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tracker := &trackingReadCloser{Reader: strings.NewReader(tc.body)}
			client := &http.Client{
				Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     make(http.Header),
						Body:       tracker,
					}, nil
				}),
			}

			_, callErr := getSectorIdentifierURICache(&testClientContext{client: client}, nil, u)
			if tc.expectErr {
				assert.Error(t, callErr)
			} else {
				assert.NoError(t, callErr)
			}

			assert.True(t, tracker.closed, "expected sector identifier response body to be closed")
		})
	}
}
