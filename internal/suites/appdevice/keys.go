// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package appdevice

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"slices"
)

const (
	// KeyAlgorithmES256 is the ECDSA P-256 with SHA-256 key algorithm.
	KeyAlgorithmES256 = "ES256"

	// KeyAlgorithmMLDSA65 is the ML-DSA-65 key algorithm.
	KeyAlgorithmMLDSA65 = "ML-DSA-65"

	// KeyAlgorithmMLDSA87 is the ML-DSA-87 key algorithm.
	KeyAlgorithmMLDSA87 = "ML-DSA-87"
)

// KeyAlgorithms are the key algorithms the device supports.
var KeyAlgorithms = []string{KeyAlgorithmES256, KeyAlgorithmMLDSA65, KeyAlgorithmMLDSA87}

var (
	spkiPrefixMLDSA65, _ = hex.DecodeString("308207b2300b0609608648016503040312038207a100")
	spkiPrefixMLDSA87, _ = hex.DecodeString("30820a32300b060960864801650304031303820a2100")
)

func mldsaParameters(alg string) (params mldsa.Parameters, prefix []byte, ok bool) {
	switch alg {
	case KeyAlgorithmMLDSA65:
		return mldsa.MLDSA65(), spkiPrefixMLDSA65, true
	case KeyAlgorithmMLDSA87:
		return mldsa.MLDSA87(), spkiPrefixMLDSA87, true
	default:
		return mldsa.Parameters{}, nil, false
	}
}

// PrivateKey is a software key of the device in one of the key algorithms.
type PrivateKey struct {
	algorithm string
	ec        *ecdsa.PrivateKey
	ml        *mldsa.PrivateKey
}

// GenerateKey returns a new PrivateKey of the key algorithm.
func GenerateKey(alg string) (*PrivateKey, error) {
	if alg == KeyAlgorithmES256 {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}

		return &PrivateKey{algorithm: alg, ec: key}, nil
	}

	params, _, ok := mldsaParameters(alg)
	if !ok {
		return nil, fmt.Errorf("key algorithm '%s' is not supported", alg)
	}

	key, err := mldsa.GenerateKey(params)
	if err != nil {
		return nil, err
	}

	return &PrivateKey{algorithm: alg, ml: key}, nil
}

// NewECDSAPrivateKey returns the PrivateKey of an ECDSA private key, for negative tests which need a key of another
// curve.
func NewECDSAPrivateKey(key *ecdsa.PrivateKey) *PrivateKey {
	return &PrivateKey{algorithm: KeyAlgorithmES256, ec: key}
}

// Algorithm returns the key algorithm of the key.
func (k *PrivateKey) Algorithm() string {
	return k.algorithm
}

// SPKI returns the SPKI DER encoding of the public key: the PKIX encoding for ES256, and the fixed ML-DSA prefix of the
// parameter set followed by the raw public key for ML-DSA.
func (k *PrivateKey) SPKI() ([]byte, error) {
	if k.ml != nil {
		_, prefix, _ := mldsaParameters(k.algorithm)

		return append(slices.Clone(prefix), k.ml.PublicKey().Bytes()...), nil
	}

	return x509.MarshalPKIXPublicKey(&k.ec.PublicKey)
}

// Sign returns the base64url signature of the message: a DER ECDSA signature over its SHA-256 for ES256, and a raw pure
// ML-DSA signature with the empty context for ML-DSA.
func (k *PrivateKey) Sign(message string) (string, error) {
	var (
		sig []byte
		err error
	)

	if k.ml != nil {
		sig, err = k.ml.Sign(nil, []byte(message), nil)
	} else {
		h := sha256.Sum256([]byte(message))

		sig, err = ecdsa.SignASN1(rand.Reader, k.ec, h[:])
	}

	if err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(sig), nil
}

// Equal returns true if both keys are the same key.
func (k *PrivateKey) Equal(other *PrivateKey) bool {
	switch {
	case k == nil || other == nil:
		return k == other
	case k.ec != nil && other.ec != nil:
		return k.ec.Equal(other.ec)
	case k.ml != nil && other.ml != nil:
		return k.ml.Equal(other.ml)
	default:
		return false
	}
}

// PublicKey is a server key of the device, parsed from its JWK.
type PublicKey struct {
	algorithm string
	ec        *ecdsa.PublicKey
	ml        *mldsa.PublicKey
}

// Algorithm returns the key algorithm of the key.
func (k *PublicKey) Algorithm() string {
	return k.algorithm
}

// Equal returns true if the key is the given public key, an *[ecdsa.PublicKey] or an *[mldsa.PublicKey].
func (k *PublicKey) Equal(other any) bool {
	if k == nil {
		return false
	}

	switch key := other.(type) {
	case *ecdsa.PublicKey:
		return k.ec != nil && k.ec.Equal(key)
	case *mldsa.PublicKey:
		return k.ml != nil && k.ml.Equal(key)
	case *PublicKey:
		return key != nil && ((k.ec != nil && k.ec.Equal(key.ec)) || (k.ml != nil && key.ml != nil && k.ml.Equal(key.ml)))
	default:
		return false
	}
}

// Thumbprint returns the RFC 7638 SHA-256 thumbprint of the key.
func (k *PublicKey) Thumbprint() string {
	if k.ml != nil {
		return AKPThumbprint(k.algorithm, k.ml.Bytes())
	}

	return JWKThumbprint(k.ec)
}

func (k *PublicKey) verify(input string, signature []byte) bool {
	if k.ml != nil {
		return len(signature) == k.ml.Parameters().SignatureSize() && mldsa.Verify(k.ml, []byte(input), signature, nil) == nil
	}

	if len(signature) != 64 {
		return false
	}

	digest := sha256.Sum256([]byte(input))

	return ecdsa.Verify(k.ec, digest[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:]))
}

// AKPThumbprint returns the RFC 7638 SHA-256 thumbprint of an AKP JWK of the algorithm and raw public key.
func AKPThumbprint(alg string, pub []byte) string {
	h := sha256.Sum256([]byte(`{"alg":"` + alg + `","kty":"AKP","pub":"` + base64.RawURLEncoding.EncodeToString(pub) + `"}`))

	return base64.RawURLEncoding.EncodeToString(h[:])
}

// ParseJWK parses a public JWK of the key algorithm, which must not carry a private member, returning the key and its
// key id.
//
//nolint:gocyclo
func ParseJWK(alg string, raw any) (key *PublicKey, kid string, err error) {
	jwk, ok := raw.(map[string]any)
	if !ok {
		return nil, "", ErrInvalidResponse
	}

	for _, private := range []string{"d", "priv", "seed"} {
		if _, ok = jwk[private]; ok {
			return nil, "", ErrInvalidResponse
		}
	}

	if kid, ok = jwk["kid"].(string); !ok || kid == "" {
		return nil, "", ErrInvalidResponse
	}

	if value, ok := jwk["alg"]; ok && value != alg {
		return nil, "", ErrInvalidResponse
	}

	if alg == KeyAlgorithmES256 {
		if jwk["kty"] != "EC" || jwk["crv"] != "P-256" {
			return nil, "", ErrInvalidResponse
		}

		x, okX := jwkBytes(jwk, "x", 32)
		y, okY := jwkBytes(jwk, "y", 32)

		if !okX || !okY {
			return nil, "", ErrInvalidResponse
		}

		pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
		if err != nil {
			return nil, "", ErrInvalidResponse
		}

		return &PublicKey{algorithm: alg, ec: pub}, kid, nil
	}

	params, _, ok := mldsaParameters(alg)
	if !ok || jwk["kty"] != "AKP" || jwk["alg"] != alg {
		return nil, "", ErrInvalidResponse
	}

	b, ok := jwkBytes(jwk, "pub", params.PublicKeySize())
	if !ok {
		return nil, "", ErrInvalidResponse
	}

	pub, err := mldsa.NewPublicKey(params, b)
	if err != nil {
		return nil, "", ErrInvalidResponse
	}

	return &PublicKey{algorithm: alg, ml: pub}, kid, nil
}

func jwkBytes(jwk map[string]any, name string, size int) ([]byte, bool) {
	v, ok := jwk[name].(string)
	if !ok {
		return nil, false
	}

	b, err := base64.RawURLEncoding.Strict().DecodeString(v)
	if err != nil || len(b) != size {
		return nil, false
	}

	return b, true
}

// NewPublicKey returns the PublicKey of an *[ecdsa.PublicKey] of the P-256 curve or an *[mldsa.PublicKey] of the ML-DSA-65
// or ML-DSA-87 parameter sets.
func NewPublicKey(key any) (*PublicKey, error) {
	switch pub := key.(type) {
	case *ecdsa.PublicKey:
		if pub.Curve != elliptic.P256() {
			return nil, fmt.Errorf("public key is not a P-256 key")
		}

		return &PublicKey{algorithm: KeyAlgorithmES256, ec: pub}, nil
	case *mldsa.PublicKey:
		switch pub.Parameters() {
		case mldsa.MLDSA65():
			return &PublicKey{algorithm: KeyAlgorithmMLDSA65, ml: pub}, nil
		case mldsa.MLDSA87():
			return &PublicKey{algorithm: KeyAlgorithmMLDSA87, ml: pub}, nil
		}
	}

	return nil, fmt.Errorf("public key of type %T is not supported", key)
}
