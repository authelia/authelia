// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package mobile

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const exMLDSA65Thumbprint = "jjnRRMQ5BEaNcdasb6ow-l2k_8pCKbFyUfxYcuNiMio"

type exMLDSA65Vector struct {
	KeyType   string `json:"kty"`
	Algorithm string `json:"alg"`
	Public    string `json:"pub"`
	Private   string `json:"priv"`
}

func exMLDSA65(t *testing.T) exMLDSA65Vector {
	data, err := os.ReadFile("testdata/vectors/mldsa65.json")
	require.NoError(t, err)

	var vector exMLDSA65Vector

	require.NoError(t, json.Unmarshal(data, &vector))
	require.Equal(t, "AKP", vector.KeyType)
	require.Equal(t, KeyAlgorithmMLDSA65, vector.Algorithm)

	return vector
}

func exMLDSA65ServerPrivateKey(t *testing.T) *ServerPrivateKey {
	seed, err := base64.RawURLEncoding.DecodeString(exMLDSA65(t).Private)
	require.NoError(t, err)

	key, err := ParseServerPrivateKey(KeyAlgorithmMLDSA65, "example-mldsa65-1", seed)
	require.NoError(t, err)

	return key
}

func TestShouldEncodeMLDSA65ServerKeyAsAKPJWK(t *testing.T) {
	vector := exMLDSA65(t)
	key := exMLDSA65ServerPrivateKey(t)

	jwk := key.ServerKey()

	assert.Equal(t, vector.Public, jwk.Public)
	assert.Equal(t, exMLDSA65Thumbprint, jwk.Thumbprint())
	assert.Equal(t, exMLDSA65Thumbprint, key.Thumbprint())

	pub, err := base64.RawURLEncoding.DecodeString(jwk.Public)
	require.NoError(t, err)
	assert.Len(t, pub, 1952)

	data, err := json.Marshal(jwk)
	require.NoError(t, err)

	assert.Equal(t, `{"kty":"AKP","alg":"ML-DSA-65","pub":"`+vector.Public+`","kid":"example-mldsa65-1"}`, string(data))

	for _, private := range []string{`"priv"`, `"seed"`, `"d"`, vector.Private} {
		assert.NotContains(t, string(data), private)
	}
}

func TestShouldBuildMLDSA65RegistrationString(t *testing.T) {
	key := exMLDSA65ServerPrivateKey(t)

	assert.Equal(t,
		"authelia-mobile-v1:register::aHR0cHM6Ly9hdXRoLmV4YW1wbGUuY29t::c1::v1::tpA::tpT::::::jjnRRMQ5BEaNcdasb6ow-l2k_8pCKbFyUfxYcuNiMio",
		RegistrationString("https://auth.example.com", "c1", "v1", "tpA", "tpT", "", "", key.Thumbprint()))
}

func TestShouldEncodeMLDSA87ServerKeyAsAKPJWK(t *testing.T) {
	key, err := GenerateServerPrivateKey(KeyAlgorithmMLDSA87)
	require.NoError(t, err)

	jwk := key.ServerKey()

	assert.Equal(t, "AKP", jwk.KeyType)
	assert.Equal(t, KeyAlgorithmMLDSA87, jwk.Algorithm)
	assert.Equal(t, key.KeyID, jwk.KeyID)
	assert.Empty(t, jwk.Curve)
	assert.Empty(t, jwk.X)
	assert.Empty(t, jwk.Y)
	assert.Empty(t, jwk.Use)

	pub, err := base64.RawURLEncoding.DecodeString(jwk.Public)
	require.NoError(t, err)
	assert.Len(t, pub, 2592)

	assert.Equal(t, akpThumbprint(KeyAlgorithmMLDSA87, jwk.Public), key.KeyID)
}

func akpThumbprint(alg, pub string) string {
	return ServerKey{KeyType: "AKP", Algorithm: alg, Public: pub}.Thumbprint()
}

func TestShouldSignResponseInEachAlgorithm(t *testing.T) {
	testCases := []struct {
		alg  string
		size int
	}{
		{KeyAlgorithmES256, 64},
		{KeyAlgorithmMLDSA65, 3309},
		{KeyAlgorithmMLDSA87, 4627},
	}

	for _, tc := range testCases {
		t.Run(tc.alg, func(t *testing.T) {
			key, err := GenerateServerPrivateKey(tc.alg)
			require.NoError(t, err)

			token, err := key.Sign(ResponseTypeChallenge, exCheck())
			require.NoError(t, err)

			parts := strings.Split(token, ".")
			require.Len(t, parts, 3)

			header, err := base64.RawURLEncoding.DecodeString(parts[0])
			require.NoError(t, err)
			assert.JSONEq(t, `{"alg":"`+tc.alg+`","typ":"authelia-mobile-challenge-v1+jwt","kid":"`+key.KeyID+`"}`, string(header))

			signature, err := base64.RawURLEncoding.DecodeString(parts[2])
			require.NoError(t, err)
			assert.Len(t, signature, tc.size)

			assert.True(t, key.VerifyResponse(token))

			other, err := GenerateServerPrivateKey(tc.alg)
			require.NoError(t, err)
			assert.False(t, other.VerifyResponse(token))

			tampered := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(signature[:len(signature)-1])
			assert.False(t, key.VerifyResponse(tampered))
			assert.False(t, key.VerifyResponse("nope"))
		})
	}
}

func TestShouldSignBeginResponseWithJWKHeader(t *testing.T) {
	key, err := NewServerPrivateKey("example-1", exServerPrivateKey(t))
	require.NoError(t, err)

	token, err := key.SignBegin(map[string]any{"iss": "https://auth.example.com"})
	require.NoError(t, err)

	parts := strings.Split(token, ".")
	require.Len(t, parts, 3)

	header, err := base64.RawURLEncoding.DecodeString(parts[0])
	require.NoError(t, err)

	assert.JSONEq(t, `{"alg":"ES256","typ":"authelia-mobile-begin-v1+jwt","kid":"example-1","jwk":{"kty":"EC","crv":"P-256","x":"`+exSigningX+`","y":"`+exSigningY+`","alg":"ES256","kid":"example-1","use":"sig"}}`, string(header))
	assert.NotContains(t, string(header), exSigningD)
	assert.True(t, key.VerifyResponse(token))
	assert.True(t, VerifyResponse(exServerPrivateKey(t).Public().(*ecdsa.PublicKey), token))
}

func TestShouldParseMLDSAKeys(t *testing.T) {
	testCases := []struct {
		alg    string
		params mldsa.Parameters
		prefix string
		size   int
		sig    int
	}{
		{KeyAlgorithmMLDSA65, mldsa.MLDSA65(), "308207b2300b0609608648016503040312038207a100", 1974, 3309},
		{KeyAlgorithmMLDSA87, mldsa.MLDSA87(), "30820a32300b060960864801650304031303820a2100", 2614, 4627},
	}

	for _, tc := range testCases {
		t.Run(tc.alg, func(t *testing.T) {
			priv, err := mldsa.GenerateKey(tc.params)
			require.NoError(t, err)

			spki, err := x509.MarshalPKIXPublicKey(priv.PublicKey())
			require.NoError(t, err)
			assert.Len(t, spki, tc.size)
			assert.Equal(t, tc.prefix, hex.EncodeToString(spki[:22]))

			pub, err := ParseKey(tc.alg, spki)
			require.NoError(t, err)
			assert.Equal(t, tc.alg, pub.Algorithm())

			sig, err := priv.Sign(nil, []byte("hello"), nil)
			require.NoError(t, err)
			assert.Len(t, sig, tc.sig)

			encoded := base64.RawURLEncoding.EncodeToString(sig)

			assert.True(t, VerifySignature(pub, "hello", encoded))
			assert.False(t, VerifySignature(pub, "other", encoded))
			assert.False(t, VerifySignature(pub, "hello", base64.RawURLEncoding.EncodeToString(sig[:len(sig)-1])))
			assert.False(t, VerifySignature(pub, "hello", base64.RawURLEncoding.EncodeToString(append(sig, 0))))

			ctx, err := priv.Sign(nil, []byte("hello"), &mldsa.Options{Context: "ctx"})
			require.NoError(t, err)
			assert.False(t, VerifySignature(pub, "hello", base64.RawURLEncoding.EncodeToString(ctx)))

			_, err = ParseKey(tc.alg, spki[:len(spki)-1])
			assert.Error(t, err)

			_, err = ParseKey(tc.alg, append(spki, 0))
			assert.Error(t, err)

			_, err = ParseKey(tc.alg, spki[22:])
			assert.Error(t, err)
		})
	}
}

func TestShouldRejectKeysOfAnotherAlgorithm(t *testing.T) {
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	es256, err := x509.MarshalPKIXPublicKey(&ec.PublicKey)
	require.NoError(t, err)

	spki := map[string][]byte{KeyAlgorithmES256: es256}

	for alg, params := range map[string]mldsa.Parameters{KeyAlgorithmMLDSA65: mldsa.MLDSA65(), KeyAlgorithmMLDSA87: mldsa.MLDSA87()} {
		priv, err := mldsa.GenerateKey(params)
		require.NoError(t, err)

		spki[alg], err = x509.MarshalPKIXPublicKey(priv.PublicKey())
		require.NoError(t, err)
	}

	for _, registration := range KeyAlgorithms {
		for alg, key := range spki {
			_, err := ParseKey(registration, key)

			if alg == registration {
				assert.NoError(t, err, "%s key in an %s registration", alg, registration)
			} else {
				assert.Error(t, err, "%s key in an %s registration", alg, registration)
			}
		}
	}

	_, err = ParseKey("ES384", es256)
	assert.EqualError(t, err, "key algorithm 'ES384' is not supported")
}

func TestShouldChooseKeyAlgorithm(t *testing.T) {
	testCases := []struct {
		name       string
		preference []string
		valid      bool
		expected   string
	}{
		{"ShouldChooseFirstSupported", []string{"ES384", "ES256"}, true, KeyAlgorithmES256},
		{"ShouldChooseMLDSA65", []string{"ML-DSA-65", "ES256"}, true, KeyAlgorithmMLDSA65},
		{"ShouldChooseMLDSA87", []string{"ML-DSA-87", "ML-DSA-65"}, true, KeyAlgorithmMLDSA87},
		{"ShouldChooseNoneWhenUnsupported", []string{"ES384", "EdDSA"}, true, ""},
		{"ShouldBeCaseSensitive", []string{"es256", "ml-dsa-65"}, true, ""},
		{"ShouldAllowEight", []string{"a", "b", "c", "d", "e", "f", "g", "ES256"}, true, KeyAlgorithmES256},
		{"ShouldRejectEmpty", []string{}, false, ""},
		{"ShouldRejectNil", nil, false, ""},
		{"ShouldRejectNine", []string{"a", "b", "c", "d", "e", "f", "g", "h", "ES256"}, false, ""},
		{"ShouldRejectRepeated", []string{"ES256", "ES256"}, false, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.valid, IsValidKeyPreference(tc.preference))

			if !tc.valid {
				return
			}

			alg, ok := PreferredKeyAlgorithm(tc.preference)

			assert.Equal(t, tc.expected, alg)
			assert.Equal(t, tc.expected != "", ok)
		})
	}
}

func TestShouldRoundTripMLDSAServerPrivateKey(t *testing.T) {
	key := exMLDSA65ServerPrivateKey(t)

	raw, err := key.Bytes()
	require.NoError(t, err)
	assert.Equal(t, exMLDSA65(t).Private, base64.RawURLEncoding.EncodeToString(raw))

	parsed, err := ParseServerPrivateKey(KeyAlgorithmMLDSA65, "example-mldsa65-1", raw)
	require.NoError(t, err)
	assert.Equal(t, exMLDSA65Thumbprint, parsed.Thumbprint())

	_, err = ParseServerPrivateKey(KeyAlgorithmMLDSA65, "example-mldsa65-1", raw[:31])
	assert.ErrorContains(t, err, "error parsing server private key")

	other, err := ParseServerPrivateKey(KeyAlgorithmMLDSA87, "example-mldsa65-1", raw)
	require.NoError(t, err)
	assert.NotEqual(t, exMLDSA65Thumbprint, other.Thumbprint())
}
