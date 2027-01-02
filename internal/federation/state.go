// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package federation

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var (
	// ErrStateInvalid is returned when a federation state cookie is malformed, has an invalid signature, or is missing
	// required values.
	ErrStateInvalid = errors.New("federation state cookie is invalid")

	// ErrStateExpired is returned when a federation state cookie has expired.
	ErrStateExpired = errors.New("federation state cookie expired")
)

// State is the authenticated payload carried by the short-lived state cookie during the federation flow.
type State struct {
	Value        string `json:"state"`
	TargetDomain string `json:"domain"`
	Redirect     string `json:"rd,omitempty"`
	ExpiresAt    int64  `json:"exp"`
}

// Expired returns true when the state is no longer valid at the provided time.
func (s State) Expired(now time.Time) bool {
	return s.ExpiresAt <= now.Unix()
}

// NewStateCodec returns a StateCodec derived from the provided secret.
func NewStateCodec(secret string) *StateCodec {
	sum := sha256.Sum256([]byte("authelia:federation:state:v1:" + secret))

	return &StateCodec{key: sum[:]}
}

// StateCodec seals and opens federation state values with an HMAC-SHA256 authentication tag.
type StateCodec struct {
	key []byte
}

// Seal serializes and authenticates the state into a URL-safe cookie value.
func (c *StateCodec) Seal(state State) (string, error) {
	payload, err := json.Marshal(state)
	if err != nil {
		return "", err
	}

	encoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := c.mac([]byte(encoded))

	return encoded + "." + base64.RawURLEncoding.EncodeToString(mac), nil
}

// Open verifies and deserializes a sealed state cookie value, rejecting tampered and expired values.
func (c *StateCodec) Open(value string, now time.Time) (State, error) {
	var state State

	encoded, encodedMAC, ok := strings.Cut(value, ".")
	if !ok || encoded == "" || encodedMAC == "" || strings.Contains(encodedMAC, ".") {
		return state, ErrStateInvalid
	}

	mac, err := base64.RawURLEncoding.DecodeString(encodedMAC)
	if err != nil || len(mac) != sha256.Size {
		return state, ErrStateInvalid
	}

	expected := c.mac([]byte(encoded))
	if !hmac.Equal(mac, expected) {
		return state, ErrStateInvalid
	}

	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return state, ErrStateInvalid
	}

	if err = json.Unmarshal(payload, &state); err != nil {
		return state, ErrStateInvalid
	}

	if state.Value == "" || state.TargetDomain == "" || state.ExpiresAt == 0 {
		return State{}, ErrStateInvalid
	}

	if state.Expired(now) {
		return State{}, ErrStateExpired
	}

	return state, nil
}

func (c *StateCodec) mac(payload []byte) []byte {
	m := hmac.New(sha256.New, c.key)
	_, _ = m.Write(payload)

	return m.Sum(nil)
}
