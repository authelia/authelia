// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package federation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
)

var (
	// ErrCodeNotFound is returned when a federation code doesn't exist, was already consumed, or is otherwise unknown.
	ErrCodeNotFound = errors.New("federation code not found")

	// ErrCodeExpired is returned when a federation code exists but has expired.
	ErrCodeExpired = errors.New("federation code expired")

	// ErrCodeInvalid is returned when a federation code is empty or malformed.
	ErrCodeInvalid = errors.New("federation code is invalid")
)

// Code is the single-use payload exchanged from an upstream Authelia instance to a federated secondary one. Only the
// hash of the code which refers to it is ever persisted, and only the hash of the state which initiated it is stored.
type Code struct {
	Subject                              string
	Groups                               []string
	AuthLevel                            authentication.Level
	FirstFactorAuthnTimestamp            int64
	FirstFactorAuthnUnverified           bool
	SecondFactorAuthnTimestamp           int64
	SecondFactorPossessionAuthnTimestamp int64
	AuthenticationMethodRefs             authorization.AuthenticationMethodsReferences
	TargetDomain                         string
	StateHash                            string
	ExpiresAt                            time.Time
	KeepMeLoggedIn                       bool
}

// Store is the single-use store for federation codes. Implementations must consume a code atomically so concurrent
// attempts to redeem the same code can never both succeed.
type Store interface {
	Save(ctx context.Context, code string, entry Code) error
	Consume(ctx context.Context, code string, now time.Time) (Code, error)
}

// HashCode returns the irreversible SHA-256 hash of a federation code which is the only representation of the code
// persisted by a Store.
func HashCode(code string) string {
	sum := sha256.Sum256([]byte(code))

	return hex.EncodeToString(sum[:])
}

// HashState returns the irreversible SHA-256 hash of a federation state value.
func HashState(state string) string {
	sum := sha256.Sum256([]byte("authelia:federation:state:v1:" + state))

	return hex.EncodeToString(sum[:])
}

// NewMemoryStore returns a new in-process federation code store with single-use atomic consumption.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{codes: map[string]Code{}}
}

// MemoryStore is an in-process federation code Store suited to a single Authelia instance. It stores entries against
// the hash of their code rather than the code itself and uses a mutex to make lookup and deletion atomic.
type MemoryStore struct {
	mu    sync.Mutex
	codes map[string]Code
}

// Save stores a federation code entry against the hash of the code.
func (s *MemoryStore) Save(_ context.Context, code string, entry Code) error {
	if code == "" {
		return ErrCodeInvalid
	}

	key := HashCode(code)
	value := cloneCode(entry)
	now := time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.codes == nil {
		s.codes = map[string]Code{}
	}

	for storedKey, storedEntry := range s.codes {
		if !storedEntry.ExpiresAt.After(now) {
			delete(s.codes, storedKey)
		}
	}

	s.codes[key] = value

	return nil
}

// Consume atomically retrieves and deletes the federation code entry. An expired entry is also deleted and reported
// as ErrCodeExpired. The returned entry is a copy which shares no mutable slices with the stored entry.
func (s *MemoryStore) Consume(_ context.Context, code string, now time.Time) (Code, error) {
	if code == "" {
		return Code{}, ErrCodeNotFound
	}

	key := HashCode(code)

	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.codes[key]
	if !ok {
		return Code{}, ErrCodeNotFound
	}

	delete(s.codes, key)

	if !entry.ExpiresAt.After(now) {
		return Code{}, ErrCodeExpired
	}

	return cloneCode(entry), nil
}

func cloneCode(entry Code) Code {
	entry.Groups = slices.Clone(entry.Groups)
	entry.AuthenticationMethodRefs.Extra = slices.Clone(entry.AuthenticationMethodRefs.Extra)

	return entry
}

var (
	_ Store = (*MemoryStore)(nil)
)
