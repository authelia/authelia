// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package conformance

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"authelia.com/provider/jose"
)

func TestPlanClientMarshalJSON(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	testCases := []struct {
		Name   string
		Client any
		Expect string
		Assert func(t *testing.T, out map[string]any)
	}{
		{
			Name:   "ShouldOmitJWKSWhenNil",
			Client: PlanClient{ID: "a"},
			Expect: `{"client_id":"a"}`,
		},
		{
			Name: "ShouldMarshalJWKSAsObject",
			Client: PlanClient{ID: "a", JWKS: &jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
				{Key: key, KeyID: "k1", Algorithm: "ES256", Use: "sig"},
			}}},
			Assert: func(t *testing.T, out map[string]any) {
				jwks, ok := out["jwks"].(map[string]any)
				require.True(t, ok)

				keys, ok := jwks["keys"].([]any)
				require.True(t, ok)
				require.Len(t, keys, 1)

				k, ok := keys[0].(map[string]any)
				require.True(t, ok)

				assert.Equal(t, "k1", k["kid"])
				assert.NotEmpty(t, k["d"])
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			data, err := json.Marshal(tc.Client)
			require.NoError(t, err)

			if tc.Expect != "" {
				assert.Equal(t, tc.Expect, string(data))
			}

			if tc.Assert != nil {
				var out map[string]any

				require.NoError(t, json.Unmarshal(data, &out))

				tc.Assert(t, out)
			}
		})
	}
}

func TestPlanVariantMarshalJSON(t *testing.T) {
	testCases := []struct {
		Name    string
		Variant PlanVariant
		Expect  string
	}{
		{"ShouldMarshalGrantManagement", PlanVariant{GrantManagement: "disabled"}, `{"grant_management":"disabled"}`},
		{"ShouldMarshalFAPIRequestMethod", PlanVariant{FAPIAuthRequestMethod: "unsigned"}, `{"fapi_request_method":"unsigned"}`},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			data, err := json.Marshal(tc.Variant)
			require.NoError(t, err)

			assert.Equal(t, tc.Expect, string(data))
		})
	}
}

func TestPlanMutualTLSMarshalJSON(t *testing.T) {
	testCases := []struct {
		Name   string
		Plan   Plan
		Expect string
	}{
		{
			"ShouldOmitWhenNil",
			Plan{Alias: "a"},
			`{"alias":"a","description":"","publish":"","server":{}}`,
		},
		{
			"ShouldMarshalConformanceKeys",
			Plan{
				Alias:              "a",
				MutualTLS:          &PlanMutualTLS{Certificate: "c1", Key: "k1", CertificateAuthority: "ca1"},
				MutualTLSAlternate: &PlanMutualTLS{Certificate: "c2", Key: "k2"},
			},
			`{"alias":"a","description":"","publish":"","server":{},"mtls":{"cert":"c1","key":"k1","ca":"ca1"},"mtls2":{"cert":"c2","key":"k2"}}`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			data, err := json.Marshal(tc.Plan)
			require.NoError(t, err)

			assert.Equal(t, tc.Expect, string(data))
		})
	}
}
