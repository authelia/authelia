// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package mobile

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/url"
)

// ServerKey is the public JWK of the server key as the device pins it.
type ServerKey struct {
	KeyType   string `json:"kty"`
	Curve     string `json:"crv"`
	X         string `json:"x"`
	Y         string `json:"y"`
	KeyID     string `json:"kid"`
	Algorithm string `json:"alg"`
	Use       string `json:"use"`
}

// ServerPrivateKey is the ES256 key which signs every response the device acts on after registration begins.
type ServerPrivateKey struct {
	KeyID string
	Key   *ecdsa.PrivateKey
}

// NewServerPrivateKey returns a ServerPrivateKey after checking the key is a P-256 private key. An empty key id defaults to the
// RFC 7638 thumbprint of the key.
func NewServerPrivateKey(kid string, key any) (*ServerPrivateKey, error) {
	private, ok := key.(*ecdsa.PrivateKey)
	if !ok || private == nil {
		return nil, fmt.Errorf("server private key must be an ECDSA P-256 private key but it's a %T", key)
	}

	if private.Curve != elliptic.P256() {
		return nil, fmt.Errorf("server private key must be an ECDSA P-256 private key but it uses the curve %s", private.Curve.Params().Name)
	}

	if kid == "" {
		kid = JWKThumbprint(&private.PublicKey)
	}

	return &ServerPrivateKey{KeyID: kid, Key: private}, nil
}

// GenerateServerPrivateKey returns a new P-256 ServerPrivateKey from a cryptographically secure random source, with its RFC 7638
// thumbprint as the key id.
func GenerateServerPrivateKey() (*ServerPrivateKey, error) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("error generating server private key: %w", err)
	}

	return NewServerPrivateKey("", private)
}

// ParseServerPrivateKey returns the ServerPrivateKey for the raw private scalar produced by Bytes and its key id.
func ParseServerPrivateKey(kid string, raw []byte) (*ServerPrivateKey, error) {
	private, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, fmt.Errorf("error parsing server private key: %w", err)
	}

	return NewServerPrivateKey(kid, private)
}

// Bytes returns the raw private scalar of the server private key, which is a secret.
func (k *ServerPrivateKey) Bytes() ([]byte, error) {
	return k.Key.Bytes()
}

// ServerKey returns the public JWK of the server key.
func (k *ServerPrivateKey) ServerKey() ServerKey {
	x, y := jwkCoordinates(&k.Key.PublicKey)

	return ServerKey{KeyType: "EC", Curve: "P-256", X: x, Y: y, KeyID: k.KeyID, Algorithm: ResponseAlgorithm, Use: "sig"}
}

// Thumbprint returns the RFC 7638 thumbprint of the server key, which is the QR code k parameter.
func (k *ServerPrivateKey) Thumbprint() string {
	return JWKThumbprint(&k.Key.PublicKey)
}

// Sign returns the compact serialization of a JWS signed with ES256 with the given typ and claims.
func (k *ServerPrivateKey) Sign(typ string, claims any) (token string, err error) {
	header, err := json.Marshal(ResponseHeader{Algorithm: ResponseAlgorithm, Type: typ, KeyID: k.KeyID})
	if err != nil {
		return "", fmt.Errorf("error encoding the response header: %w", err)
	}

	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("error encoding the response claims: %w", err)
	}

	input := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)

	digest := sha256.Sum256([]byte(input))

	r, s, err := ecdsa.Sign(rand.Reader, k.Key, digest[:])
	if err != nil {
		return "", fmt.Errorf("error signing the response: %w", err)
	}

	signature := make([]byte, 64)

	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])

	return input + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// ResponseHeader is the JOSE header of a signed response.
type ResponseHeader struct {
	Algorithm string `json:"alg"`
	Type      string `json:"typ"`
	KeyID     string `json:"kid"`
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

// JWKThumbprint returns the RFC 7638 SHA-256 thumbprint of a P-256 public key.
func JWKThumbprint(key *ecdsa.PublicKey) string {
	x, y := jwkCoordinates(key)

	h := sha256.Sum256([]byte(`{"crv":"P-256","kty":"EC","x":"` + x + `","y":"` + y + `"}`))

	return base64.RawURLEncoding.EncodeToString(h[:])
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
