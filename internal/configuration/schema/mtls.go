// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package schema

import (
	"slices"
)

// MTLSImplementation describes the headers a TLS terminating proxy implementation uses to forward the client
// certificate.
type MTLSImplementation struct {
	Leaf  string
	Chain string
	Other []string
}

// MTLSImplementations is the table of known TLS terminating proxy implementations keyed by their configuration value.
var MTLSImplementations = map[string]MTLSImplementation{
	MTLSImplementationRFC9440: {
		Leaf:  "Client-Cert",
		Chain: "Client-Cert-Chain",
	},
	MTLSImplementationNGINX: {
		Leaf:  "SSL-Client-Cert",
		Other: []string{"SSL-Client-Verify", "SSL-Client-Subject-DN", "SSL-Client-Issuer-DN"},
	},
	MTLSImplementationEnvoy: {
		Leaf: "X-Forwarded-Client-Cert",
	},
	MTLSImplementationCaddy: {
		Leaf: "Client-Cert",
	},
	MTLSImplementationTraefik: {
		Leaf:  "X-Forwarded-Tls-Client-Cert",
		Other: []string{"X-Forwarded-Tls-Client-Cert-Info"},
	},
	MTLSImplementationHAProxy: {
		Leaf:  "Client-Cert",
		Chain: "X-Client-Cert-Chain",
	},
}

// MTLSHeaders returns the de-duplicated union of every header in MTLSImplementations in a stable order.
func MTLSHeaders() (headers []string) {
	names := make([]string, 0, len(MTLSImplementations))

	for name := range MTLSImplementations {
		names = append(names, name)
	}

	slices.Sort(names)

	for _, name := range names {
		impl := MTLSImplementations[name]

		for _, header := range append([]string{impl.Leaf, impl.Chain}, impl.Other...) {
			if header != "" && !slices.Contains(headers, header) {
				headers = append(headers, header)
			}
		}
	}

	return headers
}
