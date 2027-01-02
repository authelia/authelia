// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package federation

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
)

func TestHashCode(t *testing.T) {
	first := HashCode("code-one")

	assert.Len(t, first, 64)
	assert.NotEqual(t, "code-one", first)
	assert.Equal(t, first, HashCode("code-one"))
	assert.NotEqual(t, first, HashCode("code-two"))
}

func TestMemoryStoreSaveAndConsume(t *testing.T) {
	store := NewMemoryStore()
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

	entry := Code{
		Subject:                              "john",
		Groups:                               []string{"admins"},
		AuthLevel:                            authentication.TwoFactor,
		FirstFactorAuthnTimestamp:            now.Add(-15 * time.Minute).Unix(),
		SecondFactorAuthnTimestamp:           now.Add(-10 * time.Minute).Unix(),
		SecondFactorPossessionAuthnTimestamp: now.Add(-10 * time.Minute).Unix(),
		AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
			KnowledgeBasedAuthentication: true,
			UsernameAndPassword:          true,
			WebAuthn:                     true,
			WebAuthnHardware:             true,
			WebAuthnUserPresence:         true,
			WebAuthnUserVerified:         true,
			Extra:                        []string{"custom"},
		},
		TargetDomain:   "example2.com",
		StateHash:      HashState("state-value"),
		ExpiresAt:      now.Add(30 * time.Second),
		KeepMeLoggedIn: true,
	}

	require.NoError(t, store.Save(context.Background(), "raw-code", entry))

	// Only the hash of the code is retained in memory.
	hash := HashCode("raw-code")
	require.Contains(t, store.codes, hash)
	assert.NotContains(t, store.codes, "raw-code")

	entry.Groups[0] = "mutated-after-save"
	entry.AuthenticationMethodRefs.Extra[0] = "mutated-amr"

	consumed, err := store.Consume(context.Background(), "raw-code", now)
	require.NoError(t, err)
	assert.Equal(t, "john", consumed.Subject)
	assert.Equal(t, []string{"admins"}, consumed.Groups)
	assert.Equal(t, authentication.TwoFactor, consumed.AuthLevel)
	assert.Equal(t, now.Add(-15*time.Minute).Unix(), consumed.FirstFactorAuthnTimestamp)
	assert.Equal(t, now.Add(-10*time.Minute).Unix(), consumed.SecondFactorAuthnTimestamp)
	assert.Equal(t, now.Add(-10*time.Minute).Unix(), consumed.SecondFactorPossessionAuthnTimestamp)
	assert.True(t, consumed.AuthenticationMethodRefs.WebAuthn)
	assert.True(t, consumed.AuthenticationMethodRefs.WebAuthnHardware)
	assert.Equal(t, []string{"custom"}, consumed.AuthenticationMethodRefs.Extra)
	assert.Equal(t, "example2.com", consumed.TargetDomain)
	assert.Equal(t, HashState("state-value"), consumed.StateHash)
	assert.True(t, consumed.KeepMeLoggedIn)
	assert.True(t, consumed.ExpiresAt.Equal(now.Add(30*time.Second)))

	_, err = store.Consume(context.Background(), "raw-code", now)
	assert.ErrorIs(t, err, ErrCodeNotFound)
}

func TestMemoryStoreErrors(t *testing.T) {
	store := NewMemoryStore()
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

	assert.ErrorIs(t, store.Save(context.Background(), "", Code{}), ErrCodeInvalid)
	_, err := store.Consume(context.Background(), "", now)
	assert.ErrorIs(t, err, ErrCodeNotFound)
	_, err = store.Consume(context.Background(), "unknown", now)
	assert.ErrorIs(t, err, ErrCodeNotFound)
}

func TestMemoryStoreExpiryAndReplay(t *testing.T) {
	store := NewMemoryStore()
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

	require.NoError(t, store.Save(context.Background(), "expiring-code", Code{
		Subject:   "john",
		ExpiresAt: now,
	}))

	_, err := store.Consume(context.Background(), "expiring-code", now)
	assert.ErrorIs(t, err, ErrCodeExpired)

	// The expired entry is removed as part of the atomic consume.
	assert.NotContains(t, store.codes, HashCode("expiring-code"))

	_, err = store.Consume(context.Background(), "expiring-code", now)
	assert.ErrorIs(t, err, ErrCodeNotFound)
}

func TestMemoryStoreConcurrentConsumeOnlySucceedsOnce(t *testing.T) {
	store := NewMemoryStore()
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

	const (
		workers = 64
		rounds  = 100
	)

	for range rounds {
		require.NoError(t, store.Save(context.Background(), "race-code", Code{
			Subject:   "john",
			ExpiresAt: now.Add(time.Minute),
		}))

		var (
			wg         sync.WaitGroup
			success    atomic.Int32
			notFound   atomic.Int32
			start      = make(chan struct{})
			unexpected atomic.Value
		)

		wg.Add(workers)

		for range workers {
			go func() {
				defer wg.Done()

				<-start

				entry, err := store.Consume(context.Background(), "race-code", now)
				switch {
				case err == nil:
					if entry.Subject != "john" {
						unexpected.Store("unexpected entry subject")
					}

					success.Add(1)
				case errors.Is(err, ErrCodeNotFound):
					notFound.Add(1)
				default:
					unexpected.Store(err)
				}
			}()
		}

		close(start)
		wg.Wait()

		require.Equal(t, int32(1), success.Load())
		require.Equal(t, int32(workers-1), notFound.Load())
		assert.Nil(t, unexpected.Load())
	}
}
