// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package mobile

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	exSigningX = "UE5ZBWZmwj30-U-6G5EFKOE5P9xK5jloT0OWfddSE0k"
	exSigningY = "Ngz6AONRwYcUo35v5yML26rvpicW-hxybgOrz5TyQiQ"
	exSigningD = "ldi2wBs9jqT_WldejCO-RE1Rc8A8fQmLIpDrOHg3Buc"

	exCheckResponse = "eyJhbGciOiJFUzI1NiIsInR5cCI6ImF1dGhlbGlhLW1vYmlsZS1jaGFsbGVuZ2UtdjErand0Iiwia2lkIjoiZXhhbXBsZS0xIn0.eyJpc3MiOiJodHRwczovL2F1dGguZXhhbXBsZS5jb20iLCJpYXQiOjE3OTQxMjUwODcsImV4cCI6MTc5NDEyNTE0NywianRpIjoiSnozazBKOGtRMGUyWWI2clh2NGgwZyIsInN1YiI6ImpvaG4iLCJhdWQiOiJkZXYxIiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXV0aC5leGFtcGxlLmNvbS9hcGkvc2Vjb25kZmFjdG9yL2FwcC9jaGFsbGVuZ2UvcDEiLCJyZXF1ZXN0X25vbmNlIjoiQUFFQ0F3UUZCZ2NJQ1FvTERBME9EdyIsInB1bGxfaWQiOiJwMiIsIm5vbmNlX21vZGUiOiJudW1iZXIiLCJub25jZV9tb2RlcyI6WyJudW1iZXIiLCJwaWN0dXJlcyJdLCJzaWduX2luX2VuYWJsZWQiOnRydWUsImFwcHJvdmFsX2NoZWNrX21pbmltdW0iOiJub25lIiwiY2hhbGxlbmdlIjpudWxsfQ.OjBkU4F881_uH10SG3LCJAdunih83W4GdbtAMCv6SpgbMl2N0HFI5iIOVP8VcEUYgihAHksgxPuvCPrN2GNYUA"
)

type exCheckClaims struct {
	ResponseClaims

	PullID               string    `json:"pull_id"`
	NonceMode            string    `json:"nonce_mode"`
	NonceModes           []string  `json:"nonce_modes"`
	SignInEnabled        bool      `json:"sign_in_enabled"`
	ApprovalCheckMinimum string    `json:"approval_check_minimum"`
	Challenge            *struct{} `json:"challenge"`
}

func exServerPrivateKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()

	d, err := base64.RawURLEncoding.DecodeString(exSigningD)
	require.NoError(t, err)

	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), d)
	require.NoError(t, err)

	x, y := jwkCoordinates(&key.PublicKey)
	require.Equal(t, exSigningX, x)
	require.Equal(t, exSigningY, y)

	return key
}

func exCheck() exCheckClaims {
	return exCheckClaims{
		ResponseClaims: ResponseClaims{
			Issuer:       "https://auth.example.com",
			IssuedAt:     1794125087,
			ExpiresAt:    1794125147,
			JTI:          exJTI,
			Subject:      "john",
			Audience:     "dev1",
			Method:       "POST",
			URL:          "https://auth.example.com/api/secondfactor/app/challenge/p1",
			RequestNonce: "AAECAwQFBgcICQoLDA0ODw",
		},
		PullID:               "p2",
		NonceMode:            NonceModeNumber,
		NonceModes:           []string{NonceModeNumber, NonceModePictures},
		SignInEnabled:        true,
		ApprovalCheckMinimum: ApprovalCheckNone,
	}
}

func TestShouldComputeServerKeyThumbprint(t *testing.T) {
	key, err := NewServerPrivateKey("example-1", exServerPrivateKey(t))
	require.NoError(t, err)

	assert.Equal(t, exSigning, key.Thumbprint())
	assert.Equal(t, exSigning, JWKThumbprint(key.Public().(*ecdsa.PublicKey)))

	assert.Equal(t,
		"authelia-mobile-v1:register::aHR0cHM6Ly9hdXRoLmV4YW1wbGUuY29t::c1::v1::tpA::tpT::::::x6uaylKw9R3xXGTex6y9iDXikO9Jhk-AVng6TTRZqGM",
		RegistrationString("https://auth.example.com", "c1", "v1", "tpA", "tpT", "", "", key.Thumbprint()))
}

func TestShouldEncodeServerKey(t *testing.T) {
	key, err := NewServerPrivateKey("example-1", exServerPrivateKey(t))
	require.NoError(t, err)

	data, err := json.Marshal(key.ServerKey())
	require.NoError(t, err)

	assert.JSONEq(t, `{"kty":"EC","crv":"P-256","x":"`+exSigningX+`","y":"`+exSigningY+`","kid":"example-1","alg":"ES256","use":"sig"}`, string(data))
	assert.NotContains(t, string(data), exSigningD)
}

func TestShouldDefaultServerKeyID(t *testing.T) {
	key, err := NewServerPrivateKey("", exServerPrivateKey(t))
	require.NoError(t, err)

	assert.Equal(t, exSigning, key.KeyID)
}

func TestShouldRejectUnusableServerPrivateKey(t *testing.T) {
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)

	_, edKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	testCases := []struct {
		name string
		key  any
		err  string
	}{
		{"ShouldRejectNil", nil, "server private key must be an ECDSA P-256 or ML-DSA private key but it's a <nil>"},
		{"ShouldRejectNilECDSA", (*ecdsa.PrivateKey)(nil), "server private key must be an ECDSA P-256 or ML-DSA private key but it's a *ecdsa.PrivateKey"},
		{"ShouldRejectNilMLDSA", (*mldsa.PrivateKey)(nil), "server private key must be an ECDSA P-256 or ML-DSA private key but it's a *mldsa.PrivateKey"},
		{"ShouldRejectEd25519", edKey, "server private key must be an ECDSA P-256 or ML-DSA private key but it's a ed25519.PrivateKey"},
		{"ShouldRejectP384", p384, "server private key must be an ECDSA P-256 private key but it uses the curve P-384"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			key, err := NewServerPrivateKey("kid", tc.key)

			assert.EqualError(t, err, tc.err)
			assert.Nil(t, key)
		})
	}
}

func TestShouldVerifySpecCheckResponse(t *testing.T) {
	key := exServerPrivateKey(t)

	assert.True(t, VerifyResponse(&key.PublicKey, exCheckResponse))

	parts := strings.Split(exCheckResponse, ".")
	require.Len(t, parts, 3)

	key2, err := NewServerPrivateKey("example-1", key)
	require.NoError(t, err)

	header, err := json.Marshal(ResponseHeader{Algorithm: KeyAlgorithmES256, Type: ResponseTypeChallenge, KeyID: key2.KeyID})
	require.NoError(t, err)

	payload, err := json.Marshal(exCheck())
	require.NoError(t, err)

	assert.Equal(t, parts[0], base64.RawURLEncoding.EncodeToString(header))
	assert.Equal(t, parts[1], base64.RawURLEncoding.EncodeToString(payload))

	tampered := parts[0] + "." + base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(payload), `"john"`, `"jane"`, 1))) + "." + parts[2]

	assert.False(t, VerifyResponse(&key.PublicKey, tampered))
}

func TestShouldSignResponse(t *testing.T) {
	key, err := NewServerPrivateKey("example-1", exServerPrivateKey(t))
	require.NoError(t, err)

	token, err := key.Sign(ResponseTypeChallenge, exCheck())
	require.NoError(t, err)

	parts := strings.Split(token, ".")
	require.Len(t, parts, 3)

	expected := strings.Split(exCheckResponse, ".")

	assert.Equal(t, expected[0], parts[0])
	assert.Equal(t, expected[1], parts[1])
	assert.True(t, key.VerifyResponse(token))

	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	require.NoError(t, err)
	assert.Len(t, signature, 64)

	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	assert.False(t, VerifyResponse(&other.PublicKey, token))
}

func TestShouldOmitRequestNonceWhenEmpty(t *testing.T) {
	data, err := json.Marshal(ResponseClaims{Issuer: "https://auth.example.com"})
	require.NoError(t, err)

	assert.NotContains(t, string(data), "request_nonce")
}

func TestShouldNotSignUnencodableClaims(t *testing.T) {
	key, err := NewServerPrivateKey("example-1", exServerPrivateKey(t))
	require.NoError(t, err)

	token, err := key.Sign(ResponseTypeChallenge, map[string]any{"bad": make(chan int)})

	assert.ErrorContains(t, err, "error encoding the response claims")
	assert.Empty(t, token)
}

func TestShouldNotVerifyMalformedResponse(t *testing.T) {
	key := exServerPrivateKey(t)

	for _, token := range []string{"", "abc", "a.b.!!", "a.b.AAAA"} {
		assert.False(t, VerifyResponse(&key.PublicKey, token), token)
	}
}

func TestShouldComputeOrigin(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected string
		err      string
	}{
		{"ShouldStripPath", "https://auth.example.com/authelia", "https://auth.example.com", ""},
		{"ShouldKeepPort", "https://auth.example.com:8443/authelia", "https://auth.example.com:8443", ""},
		{"ShouldRejectRelative", "/authelia", "", "base url is not absolute"},
		{"ShouldRejectInvalid", "https://auth.example.com/%zz", "", "error parsing the base url: parse \"https://auth.example.com/%zz\": invalid URL escape \"%zz\""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			origin, err := Origin(tc.have)

			if tc.err != "" {
				assert.EqualError(t, err, tc.err)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.expected, origin)
		})
	}
}

func TestShouldGenerateUniqueServerPrivateKeys(t *testing.T) {
	for _, alg := range KeyAlgorithms {
		t.Run(alg, func(t *testing.T) {
			first, err := GenerateServerPrivateKey(alg)
			require.NoError(t, err)

			second, err := GenerateServerPrivateKey(alg)
			require.NoError(t, err)

			assert.Equal(t, alg, first.Algorithm)
			assert.Equal(t, first.Thumbprint(), first.KeyID)
			assert.NotEqual(t, first.KeyID, second.KeyID)
			assert.NotEqual(t, first.Public(), second.Public())
		})
	}

	_, err := GenerateServerPrivateKey("ES384")
	assert.EqualError(t, err, "error generating server private key: key algorithm 'ES384' is not supported")
}

func TestShouldRoundTripServerPrivateKey(t *testing.T) {
	key, err := NewServerPrivateKey("example-1", exServerPrivateKey(t))
	require.NoError(t, err)

	raw, err := key.Bytes()
	require.NoError(t, err)
	assert.Equal(t, exSigningD, base64.RawURLEncoding.EncodeToString(raw))

	parsed, err := ParseServerPrivateKey(KeyAlgorithmES256, "example-1", raw)
	require.NoError(t, err)
	assert.True(t, key.Public().(*ecdsa.PublicKey).Equal(parsed.Public()))
	assert.Equal(t, "example-1", parsed.KeyID)
	assert.Equal(t, exSigning, parsed.Thumbprint())

	_, err = ParseServerPrivateKey(KeyAlgorithmES256, "example-1", []byte{1, 2, 3})
	assert.ErrorContains(t, err, "error parsing server private key")

	_, err = ParseServerPrivateKey("ES384", "example-1", raw)
	assert.ErrorContains(t, err, "key algorithm 'ES384' is not supported")
}
