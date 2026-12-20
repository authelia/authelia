// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package mobile

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/url"
)

// ServerKey is the public JWK of a key Authelia signs with: an EC P-256 key for ES256, and an AKP key for ML-DSA. It
// never carries a private member.
type ServerKey struct {
	KeyType   string `json:"kty"`
	Curve     string `json:"crv,omitempty"`
	X         string `json:"x,omitempty"`
	Y         string `json:"y,omitempty"`
	Algorithm string `json:"alg"`
	Public    string `json:"pub,omitempty"`
	KeyID     string `json:"kid"`
	Use       string `json:"use,omitempty"`
}

// ServerPrivateKey is a key Authelia signs responses with: the server key of a credential, in the algorithm of its
// registration, or the ES256 registration key of a registration code.
type ServerPrivateKey struct {
	KeyID     string
	Algorithm string

	ec *ecdsa.PrivateKey
	ml *mldsa.PrivateKey
}

// NewServerPrivateKey returns a ServerPrivateKey after checking the key is a P-256 or an ML-DSA-65 or ML-DSA-87
// private key. An empty key id defaults to the RFC 7638 thumbprint of the key.
func NewServerPrivateKey(kid string, key any) (k *ServerPrivateKey, err error) {
	switch private := key.(type) {
	case *ecdsa.PrivateKey:
		switch {
		case private == nil:
			return nil, fmt.Errorf("server private key must be an ECDSA P-256 or ML-DSA private key but it's a %T", key)
		case private.Curve != elliptic.P256():
			return nil, fmt.Errorf("server private key must be an ECDSA P-256 private key but it uses the curve %s", private.Curve.Params().Name)
		}

		k = &ServerPrivateKey{Algorithm: KeyAlgorithmES256, ec: private}
	case *mldsa.PrivateKey:
		if private == nil {
			return nil, fmt.Errorf("server private key must be an ECDSA P-256 or ML-DSA private key but it's a %T", key)
		}

		switch private.PublicKey().Parameters() {
		case mldsa.MLDSA65():
			k = &ServerPrivateKey{Algorithm: KeyAlgorithmMLDSA65, ml: private}
		case mldsa.MLDSA87():
			k = &ServerPrivateKey{Algorithm: KeyAlgorithmMLDSA87, ml: private}
		default:
			return nil, fmt.Errorf("server private key must be an ML-DSA-65 or ML-DSA-87 private key but it's an %s key", private.PublicKey().Parameters())
		}
	default:
		return nil, fmt.Errorf("server private key must be an ECDSA P-256 or ML-DSA private key but it's a %T", key)
	}

	if kid == "" {
		kid = k.Thumbprint()
	}

	k.KeyID = kid

	return k, nil
}

// GenerateServerPrivateKey returns a new ServerPrivateKey of the key algorithm from a cryptographically secure random
// source, with its RFC 7638 thumbprint as the key id.
func GenerateServerPrivateKey(alg string) (*ServerPrivateKey, error) {
	var (
		key any
		err error
	)

	if alg == KeyAlgorithmES256 {
		key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	} else if params, _, ok := mldsaParameters(alg); ok {
		key, err = mldsa.GenerateKey(params)
	} else {
		return nil, fmt.Errorf("error generating server private key: key algorithm '%s' is not supported", alg)
	}

	if err != nil {
		return nil, fmt.Errorf("error generating server private key: %w", err)
	}

	return NewServerPrivateKey("", key)
}

// GenerateRegistrationPrivateKey returns a new ES256 registration key from a cryptographically secure random source,
// with its RFC 7638 thumbprint as the key id.
func GenerateRegistrationPrivateKey() (*ServerPrivateKey, error) {
	return GenerateServerPrivateKey(KeyAlgorithmES256)
}

// ParseServerPrivateKey returns the ServerPrivateKey of the key algorithm for the raw private key produced by Bytes and
// its key id.
func ParseServerPrivateKey(alg, kid string, raw []byte) (*ServerPrivateKey, error) {
	var (
		key any
		err error
	)

	if alg == KeyAlgorithmES256 {
		key, err = ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	} else if params, _, ok := mldsaParameters(alg); ok {
		key, err = mldsa.NewPrivateKey(params, raw)
	} else {
		return nil, fmt.Errorf("error parsing server private key: key algorithm '%s' is not supported", alg)
	}

	if err != nil {
		return nil, fmt.Errorf("error parsing server private key: %w", err)
	}

	return NewServerPrivateKey(kid, key)
}

// Public returns the public key of the key: an *[ecdsa.PublicKey] for ES256, and an *[mldsa.PublicKey] for ML-DSA.
func (k *ServerPrivateKey) Public() crypto.PublicKey {
	if k.ml != nil {
		return k.ml.PublicKey()
	}

	return &k.ec.PublicKey
}

// Bytes returns the raw private key, which is a secret: the private scalar for ES256, and the seed for ML-DSA.
func (k *ServerPrivateKey) Bytes() ([]byte, error) {
	if k.ml != nil {
		return k.ml.Bytes(), nil
	}

	return k.ec.Bytes()
}

// ServerKey returns the public JWK of the key.
func (k *ServerPrivateKey) ServerKey() ServerKey {
	if k.ml != nil {
		return ServerKey{KeyType: "AKP", Algorithm: k.Algorithm, Public: base64.RawURLEncoding.EncodeToString(k.ml.PublicKey().Bytes()), KeyID: k.KeyID}
	}

	x, y := jwkCoordinates(&k.ec.PublicKey)

	return ServerKey{KeyType: "EC", Curve: "P-256", X: x, Y: y, KeyID: k.KeyID, Algorithm: KeyAlgorithmES256, Use: "sig"}
}

// Thumbprint returns the RFC 7638 thumbprint of the key. For a registration key it is the QR code k parameter, and
// for a server key it is the server key thumbprint of the registration string.
func (k *ServerPrivateKey) Thumbprint() string {
	return k.ServerKey().Thumbprint()
}

// Sign returns the compact serialization of a JWS signed in the algorithm of the key with the given typ and claims.
func (k *ServerPrivateKey) Sign(typ string, claims any) (token string, err error) {
	return k.sign(ResponseHeader{Algorithm: k.Algorithm, Type: typ, KeyID: k.KeyID}, claims)
}

// SignBegin returns the compact serialization of a registration begin response JWS, whose header also carries the
// public JWK of the key.
func (k *ServerPrivateKey) SignBegin(claims any) (token string, err error) {
	return k.sign(BeginHeader{Algorithm: k.Algorithm, Type: ResponseTypeBegin, KeyID: k.KeyID, JWK: k.ServerKey()}, claims)
}

func (k *ServerPrivateKey) sign(header, claims any) (token string, err error) {
	encodedHeader, err := json.Marshal(header)
	if err != nil {
		return "", fmt.Errorf("error encoding the response header: %w", err)
	}

	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("error encoding the response claims: %w", err)
	}

	input := base64.RawURLEncoding.EncodeToString(encodedHeader) + "." + base64.RawURLEncoding.EncodeToString(payload)

	var signature []byte

	if k.ml != nil {
		if signature, err = k.ml.Sign(nil, []byte(input), nil); err != nil {
			return "", fmt.Errorf("error signing the response: %w", err)
		}
	} else {
		digest := sha256.Sum256([]byte(input))

		r, s, err := ecdsa.Sign(rand.Reader, k.ec, digest[:])
		if err != nil {
			return "", fmt.Errorf("error signing the response: %w", err)
		}

		signature = make([]byte, 64)

		r.FillBytes(signature[:32])
		s.FillBytes(signature[32:])
	}

	return input + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// ResponseHeader is the JOSE header of a signed response.
type ResponseHeader struct {
	Algorithm string `json:"alg"`
	Type      string `json:"typ"`
	KeyID     string `json:"kid"`
}

// BeginHeader is the JOSE header of the registration begin response, which carries the registration key.
type BeginHeader struct {
	Algorithm string    `json:"alg"`
	Type      string    `json:"typ"`
	KeyID     string    `json:"kid"`
	JWK       ServerKey `json:"jwk"`
}

// ResponseClaims are the claims every signed response carries. Endpoint specific claims are added by embedding this in
// another struct, which keeps these claims first and in this order.
type ResponseClaims struct {
	Issuer       string `json:"iss"`
	IssuedAt     int64  `json:"iat"`
	ExpiresAt    int64  `json:"exp"`
	JTI          string `json:"jti"`
	Subject      string `json:"sub"`
	Audience     string `json:"aud"`
	Method       string `json:"htm"`
	URL          string `json:"htu"`
	RequestNonce string `json:"request_nonce,omitempty"`
}

// BeginClaims are the common claims of the registration begin response, which has no device or user to bind to.
type BeginClaims struct {
	Issuer    string `json:"iss"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	JTI       string `json:"jti"`
	Method    string `json:"htm"`
	URL       string `json:"htu"`
}

// Thumbprint returns the RFC 7638 SHA-256 thumbprint of the JWK: over crv, kty, x and y for an EC key, and over alg,
// kty and pub for an AKP key.
func (k ServerKey) Thumbprint() string {
	var input string

	switch k.KeyType {
	case "AKP":
		input = `{"alg":"` + k.Algorithm + `","kty":"AKP","pub":"` + k.Public + `"}`
	default:
		input = `{"crv":"` + k.Curve + `","kty":"` + k.KeyType + `","x":"` + k.X + `","y":"` + k.Y + `"}`
	}

	h := sha256.Sum256([]byte(input))

	return base64.RawURLEncoding.EncodeToString(h[:])
}

// JWKThumbprint returns the RFC 7638 SHA-256 thumbprint of a P-256 public key.
func JWKThumbprint(key *ecdsa.PublicKey) string {
	x, y := jwkCoordinates(key)

	return ServerKey{KeyType: "EC", Curve: "P-256", X: x, Y: y}.Thumbprint()
}

// VerifyResponse verifies the signature of a compact JWS with the public key of the server key, in the algorithm of
// that key. It does not check any claim.
func (k *ServerPrivateKey) VerifyResponse(token string) bool {
	input, signature, ok := cutSignature(token)
	if !ok {
		return false
	}

	if k.ml != nil {
		return len(signature) == k.ml.PublicKey().Parameters().SignatureSize() && mldsa.Verify(k.ml.PublicKey(), []byte(input), signature, nil) == nil
	}

	return VerifyResponse(&k.ec.PublicKey, token)
}

// VerifyResponse verifies the ES256 signature of a compact JWS with the public key. It does not check any claim.
func VerifyResponse(key *ecdsa.PublicKey, token string) bool {
	input, signature, ok := cutSignature(token)
	if !ok || len(signature) != 64 {
		return false
	}

	digest := sha256.Sum256([]byte(input))

	return ecdsa.Verify(key, digest[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:]))
}

// Origin returns the origin of a normalized base URL: its scheme, host and port without the path.
func Origin(baseURL string) (string, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("error parsing the base url: %w", err)
	}

	if u.Scheme == "" || u.Host == "" {
		return "", errors.New("base url is not absolute")
	}

	return u.Scheme + "://" + u.Host, nil
}

func cutSignature(token string) (input string, signature []byte, ok bool) {
	for i := len(token) - 1; i >= 0; i-- {
		if token[i] == '.' {
			var err error

			if signature, err = base64.RawURLEncoding.DecodeString(token[i+1:]); err != nil {
				return "", nil, false
			}

			return token[:i], signature, true
		}
	}

	return "", nil, false
}

func jwkCoordinates(key *ecdsa.PublicKey) (x, y string) {
	uncompressed, err := key.Bytes()
	if err != nil || len(uncompressed) != 65 {
		return "", ""
	}

	return base64.RawURLEncoding.EncodeToString(uncompressed[1:33]), base64.RawURLEncoding.EncodeToString(uncompressed[33:])
}
