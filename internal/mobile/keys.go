// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package mobile

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
)

const (
	// KeyAlgorithmES256 is the ECDSA P-256 with SHA-256 key algorithm.
	KeyAlgorithmES256 = "ES256"

	// KeyAlgorithmMLDSA65 is the ML-DSA-65 key algorithm.
	KeyAlgorithmMLDSA65 = "ML-DSA-65"

	// KeyAlgorithmMLDSA87 is the ML-DSA-87 key algorithm.
	KeyAlgorithmMLDSA87 = "ML-DSA-87"

	// KeyPreferenceMaximum is the maximum number of algorithms in a key preference.
	KeyPreferenceMaximum = 8
)

// KeyAlgorithms are the key algorithms Authelia supports for a registration.
var KeyAlgorithms = []string{KeyAlgorithmES256, KeyAlgorithmMLDSA65, KeyAlgorithmMLDSA87}

var (
	spkiPrefixMLDSA65 = mustHex("308207b2300b0609608648016503040312038207a100")
	spkiPrefixMLDSA87 = mustHex("30820a32300b060960864801650304031303820a2100")
)

// IsKeyAlgorithm returns true if Authelia supports the key algorithm.
func IsKeyAlgorithm(alg string) bool {
	return slices.Contains(KeyAlgorithms, alg)
}

// IsValidKeyPreference returns true if the key preference has 1 to 8 distinct names. Names which are not supported are
// not an error.
func IsValidKeyPreference(preference []string) bool {
	if len(preference) == 0 || len(preference) > KeyPreferenceMaximum {
		return false
	}

	for i, alg := range preference {
		if slices.Contains(preference[:i], alg) {
			return false
		}
	}

	return true
}

// PreferredKeyAlgorithm returns the first algorithm of the preference which Authelia supports, and false if it
// supports none of them.
func PreferredKeyAlgorithm(preference []string) (alg string, ok bool) {
	for _, alg = range preference {
		if IsKeyAlgorithm(alg) {
			return alg, true
		}
	}

	return "", false
}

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

// PublicKey is a public key the device registered, in the algorithm of its registration.
type PublicKey struct {
	algorithm string
	ec        *ecdsa.PublicKey
	ml        *mldsa.PublicKey
}

// Algorithm returns the key algorithm of the key.
func (k *PublicKey) Algorithm() string {
	return k.algorithm
}

// ParseKey parses a SPKI DER encoded public key of the given key algorithm. A key of any other algorithm is an error.
// An ML-DSA key is the X.509 ML-DSA SubjectPublicKeyInfo: a fixed prefix for its parameter set and the raw key.
func ParseKey(alg string, spki []byte) (*PublicKey, error) {
	if alg == KeyAlgorithmES256 {
		key, err := x509.ParsePKIXPublicKey(spki)
		if err != nil {
			return nil, fmt.Errorf("error parsing public key: %w", err)
		}

		pub, ok := key.(*ecdsa.PublicKey)
		if !ok {
			return nil, errors.New("public key is not an ECDSA key")
		}

		if pub.Curve != elliptic.P256() {
			return nil, errors.New("public key is not a P-256 key")
		}

		return &PublicKey{algorithm: alg, ec: pub}, nil
	}

	params, prefix, ok := mldsaParameters(alg)
	if !ok {
		return nil, fmt.Errorf("key algorithm '%s' is not supported", alg)
	}

	if len(spki) != len(prefix)+params.PublicKeySize() || !bytes.HasPrefix(spki, prefix) {
		return nil, fmt.Errorf("public key is not an %s key", alg)
	}

	pub, err := mldsa.NewPublicKey(params, spki[len(prefix):])
	if err != nil {
		return nil, fmt.Errorf("error parsing public key: %w", err)
	}

	return &PublicKey{algorithm: alg, ml: pub}, nil
}

// Thumbprint returns the base64url SHA-256 of the SPKI bytes.
func Thumbprint(spki []byte) string {
	h := sha256.Sum256(spki)

	return base64.RawURLEncoding.EncodeToString(h[:])
}

// VerifySignature verifies a base64url signature from the device over the message: a DER ECDSA signature over its
// SHA-256 for ES256, and a raw pure ML-DSA signature with the empty context for ML-DSA. Any decoding error returns
// false.
func VerifySignature(pub *PublicKey, message string, signature string) bool {
	if pub == nil {
		return false
	}

	raw, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return false
	}

	switch {
	case pub.ec != nil:
		h := sha256.Sum256([]byte(message))

		return ecdsa.VerifyASN1(pub.ec, h[:], raw)
	case pub.ml != nil:
		if len(raw) != pub.ml.Parameters().SignatureSize() {
			return false
		}

		return mldsa.Verify(pub.ml, []byte(message), raw, nil) == nil
	default:
		return false
	}
}

func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}

	return b
}
