// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package schema

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMTLSImplementations(t *testing.T) {
	testCases := []struct {
		name  string
		value string
		chain string
		other []string
		leaf  string
	}{
		{"ShouldHaveRFC9440", MTLSImplementationRFC9440, "Client-Cert-Chain", nil, "Client-Cert"},
		{"ShouldHaveNGINX", MTLSImplementationNGINX, "", []string{"SSL-Client-Verify", "SSL-Client-Subject-DN", "SSL-Client-Issuer-DN"}, "SSL-Client-Cert"},
		{"ShouldHaveEnvoy", MTLSImplementationEnvoy, "", nil, "X-Forwarded-Client-Cert"},
		{"ShouldHaveCaddy", MTLSImplementationCaddy, "", nil, "Client-Cert"},
		{"ShouldHaveTraefik", MTLSImplementationTraefik, "", []string{"X-Forwarded-Tls-Client-Cert-Info"}, "X-Forwarded-Tls-Client-Cert"},
		{"ShouldHaveHAProxy", MTLSImplementationHAProxy, "X-Client-Cert-Chain", nil, "Client-Cert"},
	}

	assert.Len(t, MTLSImplementations, len(testCases))

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			impl, ok := MTLSImplementations[tc.value]

			require.True(t, ok)
			assert.NotEmpty(t, impl.Leaf)
			assert.Equal(t, tc.leaf, impl.Leaf)
			assert.Equal(t, tc.chain, impl.Chain)
			assert.Equal(t, tc.other, impl.Other)
		})
	}
}

func TestMTLSHeaders(t *testing.T) {
	expected := []string{
		"Client-Cert",
		"Client-Cert-Chain",
		"SSL-Client-Cert",
		"SSL-Client-Verify",
		"SSL-Client-Subject-DN",
		"SSL-Client-Issuer-DN",
		"X-Forwarded-Client-Cert",
		"X-Forwarded-Tls-Client-Cert",
		"X-Forwarded-Tls-Client-Cert-Info",
		"X-Client-Cert-Chain",
	}

	headers := MTLSHeaders()

	assert.ElementsMatch(t, expected, headers)
	assert.Equal(t, headers, MTLSHeaders())

	for name, impl := range MTLSImplementations {
		t.Run(name, func(t *testing.T) {
			assert.Contains(t, headers, impl.Leaf)

			if impl.Chain != "" {
				assert.Contains(t, headers, impl.Chain)
			}

			for _, other := range impl.Other {
				assert.Contains(t, headers, other)
			}
		})
	}
}

func TestServerTLSClientAuthenticationDefault(t *testing.T) {
	assert.Equal(t, ServerTLSClientAuthenticationRequire, DefaultServerConfiguration.TLS.ClientAuthentication)
	assert.Equal(t, "require", ServerTLSClientAuthenticationRequire)
	assert.Equal(t, "verify_if_given", ServerTLSClientAuthenticationVerifyIfGiven)
	assert.Equal(t, "request", ServerTLSClientAuthenticationRequest)
}
