// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package cache

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/session"
)

func TestMemoryShouldReturnNilWithoutErrorForAbsentSession(t *testing.T) {
	provider := NewMemory()

	record, err := provider.SessionGetByPublicID(context.Background(), "issuer", "absent")

	assert.NoError(t, err)
	assert.Nil(t, record)
}

func TestMemoryShouldReturnNilWithoutErrorForDeletedSession(t *testing.T) {
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(context.Background(), "issuer", "id", "pid", "john", time.Hour, []byte("data")))

	record, err := provider.SessionGetByPublicID(context.Background(), "issuer", "pid")

	require.NoError(t, err)
	require.NotNil(t, record)

	require.NoError(t, provider.SessionDelete(context.Background(), "issuer", "id", "pid", "john"))

	record, err = provider.SessionGetByPublicID(context.Background(), "issuer", "pid")

	assert.NoError(t, err)
	assert.Nil(t, record)
}

func TestMemory_SessionGetExpiry(t *testing.T) {
	testCases := []struct {
		Name     string
		Expire   bool
		Expected session.Record
	}{
		{"ShouldReturnRecordWhenUnexpired", false, session.NewRecord("id", []byte("data"))},
		{"ShouldReturnNoRecordWhenExpired", true, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx := t.Context()
			provider := NewMemory()

			require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))

			if tc.Expire {
				provider.session[provider.key("example.com", "id")].expires = time.Now().Add(-time.Second)
			}

			record, err := provider.SessionGet(ctx, "example.com", "id")
			assert.NoError(t, err)
			assertRecord(t, tc.Expected, record)

			record, err = provider.SessionGetByPublicID(ctx, "example.com", "pid")
			assert.NoError(t, err)
			assertRecord(t, tc.Expected, record)

			ids, err := provider.SessionGetIDsByUsername(ctx, "example.com", "john")
			assert.NoError(t, err)

			if tc.Expire {
				assert.Empty(t, ids)
			} else {
				assert.Equal(t, []string{"id"}, ids)
			}
		})
	}
}

func TestMemory_SessionNeverExpiresWithZeroExpiration(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", 0, []byte("data")))

	assert.True(t, provider.session[provider.key("example.com", "id")].expires.IsZero())

	record, err := provider.SessionGet(ctx, "example.com", "id")
	assert.NoError(t, err)
	assertRecord(t, session.NewRecord("id", []byte("data")), record)
}

func TestMemory_SessionSaveDataRefreshesExpiry(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))

	provider.session[provider.key("example.com", "id")].expires = time.Now().Add(-time.Second)

	require.NoError(t, provider.SessionSaveData(ctx, "example.com", "id", "pid", "john", time.Hour, nil, []byte("updated")))

	record, err := provider.SessionGet(ctx, "example.com", "id")
	assert.NoError(t, err)
	assertRecord(t, session.NewRecord("id", []byte("updated")), record)
}

func TestMemory_SessionSaveDataShouldOnlyUpdateUnchangedData(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))

	assert.ErrorIs(t, provider.SessionSaveData(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("stale"), []byte("lost")), session.ErrSessionSuperseded)

	record, err := provider.SessionGet(ctx, "example.com", "id")
	require.NoError(t, err)
	assertRecord(t, session.NewRecord("id", []byte("data")), record)

	require.NoError(t, provider.SessionSaveData(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data"), []byte("updated")))

	record, err = provider.SessionGet(ctx, "example.com", "id")
	require.NoError(t, err)
	assertRecord(t, session.NewRecord("id", []byte("updated")), record)
}

func TestMemory_SessionSaveDataNotFound(t *testing.T) {
	provider := NewMemory()

	err := provider.SessionSaveData(t.Context(), "example.com", "id", "pid", "john", time.Hour, nil, []byte("data"))
	assert.ErrorIs(t, err, session.ErrSessionSuperseded)
	assert.Empty(t, provider.session)
}

func TestMemory_SessionSaveDataShouldNotWriteAMovedSession(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))
	require.NoError(t, provider.SessionChangeID(ctx, "example.com", "id", "id2", "pid", "john", time.Hour, []byte("moved")))

	assert.ErrorIs(t, provider.SessionSaveData(ctx, "example.com", "id", "pid", "john", time.Hour, nil, []byte("stale")), session.ErrSessionSuperseded)

	record, err := provider.SessionGet(ctx, "example.com", "id")
	require.NoError(t, err)
	assert.Nil(t, record)

	record, err = provider.SessionGet(ctx, "example.com", "id2")
	require.NoError(t, err)
	assertRecord(t, session.NewRecord("id2", []byte("moved")), record)
}

func TestMemory_SessionUsernameLookup(t *testing.T) {
	testCases := []struct {
		Name     string
		Username string
		Saves    int
		Expected []string
	}{
		{"ShouldNotDuplicateIDsOnRepeatedSaves", "john", 5, []string{"id"}},
		{"ShouldNotIndexAnonymousSessions", "", 5, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx := t.Context()
			provider := NewMemory()

			for range tc.Saves {
				require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", tc.Username, time.Hour, []byte("data")))
			}

			if tc.Expected == nil {
				assert.Empty(t, provider.lookupUsername)
			} else {
				assert.Equal(t, tc.Expected, provider.lookupUsername[provider.key("example.com", tc.Username)])
			}
		})
	}
}

func TestMemory_SessionSavePublicIDLookup(t *testing.T) {
	testCases := []struct {
		Name     string
		PublicID string
		Retired  bool
	}{
		{"ShouldRetireTheLookupOfTheReplacedSession", "pid2", true},
		{"ShouldPreserveTheLookupWhenThePublicIDIsUnchanged", "pid", false},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctx := t.Context()
			provider := NewMemory()

			require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))
			require.NoError(t, provider.SessionSave(ctx, "example.com", "id", tc.PublicID, "john", time.Hour, []byte("replaced")))

			record, err := provider.SessionGetByPublicID(ctx, "example.com", tc.PublicID)
			assert.NoError(t, err)
			assertRecord(t, session.NewRecord("id", []byte("replaced")), record)

			record, err = provider.SessionGetByPublicID(ctx, "example.com", "pid")
			assert.NoError(t, err)

			if tc.Retired {
				assert.Nil(t, record)
				assert.Len(t, provider.lookupPublicID, 1)
			} else {
				assertRecord(t, session.NewRecord("id", []byte("replaced")), record)
			}
		})
	}
}

func TestMemory_SessionSaveDoesNotLeakPublicIDLookups(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	for i := range 100 {
		require.NoError(t, provider.SessionSave(ctx, "example.com", "id", fmt.Sprintf("pid%d", i), "john", time.Hour, []byte("data")))
	}

	assert.Len(t, provider.lookupPublicID, 1)

	require.NoError(t, provider.SessionDelete(ctx, "example.com", "id", "pid99", "john"))

	assert.Empty(t, provider.lookupPublicID)
	require.Len(t, provider.session, 1)
	assert.True(t, provider.session[provider.key("example.com", "id")].destroyed)
}

func TestMemory_SessionChangeID(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))
	require.NoError(t, provider.SessionChangeID(ctx, "example.com", "id", "id2", "pid2", "john", time.Hour, []byte("resealed")))

	record, err := provider.SessionGet(ctx, "example.com", "id2")
	assert.NoError(t, err)
	assertRecord(t, session.NewRecord("id2", []byte("resealed")), record)

	record, err = provider.SessionGet(ctx, "example.com", "id")
	assert.NoError(t, err)
	assert.Nil(t, record)

	record, err = provider.SessionGetByPublicID(ctx, "example.com", "pid2")
	assert.NoError(t, err)
	assertRecord(t, session.NewRecord("id2", []byte("resealed")), record)

	record, err = provider.SessionGetByPublicID(ctx, "example.com", "pid")
	assert.NoError(t, err)
	assert.Nil(t, record)

	assert.Len(t, provider.lookupPublicID, 1)
	assert.Equal(t, []string{"id2"}, provider.lookupUsername[provider.key("example.com", "john")])
}

func TestMemory_SessionChangeIDMissingSession(t *testing.T) {
	provider := NewMemory()

	assert.ErrorIs(t, provider.SessionChangeID(t.Context(), "example.com", "id", "id2", "pid2", "john", time.Hour, []byte("resealed")), session.ErrSessionSuperseded)
	assert.Empty(t, provider.session)
	assert.Empty(t, provider.lookupPublicID)
	assert.Empty(t, provider.lookupUsername)
}

func TestMemory_SessionChangeIDExpiredSession(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))

	provider.session[provider.key("example.com", "id")].expires = time.Now().Add(-time.Second)

	assert.ErrorIs(t, provider.SessionChangeID(ctx, "example.com", "id", "id2", "", "", time.Hour, []byte("anonymous")), session.ErrSessionSuperseded)

	record, err := provider.SessionGet(ctx, "example.com", "id2")
	assert.NoError(t, err)
	assert.Nil(t, record)

	ids, err := provider.SessionGetIDsByUsername(ctx, "example.com", "john")
	assert.NoError(t, err)
	assert.NotContains(t, ids, "id2")
}

func TestMemory_SessionSaveShouldDiscardStaleSaveAfterChangeID(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))
	require.NoError(t, provider.SessionChangeID(ctx, "example.com", "id", "id2", "pid", "john", time.Hour, []byte("resealed")))

	assert.ErrorIs(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("stale")), session.ErrSessionSuperseded)

	record, err := provider.SessionGet(ctx, "example.com", "id")
	assert.NoError(t, err)
	assert.Nil(t, record)

	record, err = provider.SessionGet(ctx, "example.com", "id2")
	assert.NoError(t, err)
	assertRecord(t, session.NewRecord("id2", []byte("resealed")), record)

	record, err = provider.SessionGetByPublicID(ctx, "example.com", "pid")
	assert.NoError(t, err)
	assertRecord(t, session.NewRecord("id2", []byte("resealed")), record)

	assert.Len(t, provider.session, 1)
	assert.Equal(t, []string{"id2"}, provider.lookupUsername[provider.key("example.com", "john")])
}

func TestMemory_SessionSaveShouldDiscardStaleSaveAfterDelete(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))
	require.NoError(t, provider.SessionDelete(ctx, "example.com", "id", "pid", "john"))

	assert.ErrorIs(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("stale")), session.ErrSessionSuperseded)
	assert.ErrorIs(t, provider.SessionSaveData(ctx, "example.com", "id", "pid", "john", time.Hour, nil, []byte("stale")), session.ErrSessionSuperseded)

	record, err := provider.SessionGet(ctx, "example.com", "id")
	assert.NoError(t, err)
	assert.Nil(t, record)

	record, err = provider.SessionGetByPublicID(ctx, "example.com", "pid")
	assert.NoError(t, err)
	assert.Nil(t, record)

	ids, err := provider.SessionGetIDsByUsername(ctx, "example.com", "john")
	assert.NoError(t, err)
	assert.Empty(t, ids)

	assert.ErrorIs(t, provider.SessionChangeID(ctx, "example.com", "id", "id2", "pid", "john", time.Hour, []byte("moved")), session.ErrSessionSuperseded)

	record, err = provider.SessionGet(ctx, "example.com", "id2")
	assert.NoError(t, err)
	assert.Nil(t, record)

	require.NoError(t, provider.SessionDelete(ctx, "example.com", "id", "pid", "john"))
	assert.True(t, provider.session[provider.key("example.com", "id")].destroyed)
}

func TestMemory_SessionGarbageCollectionShouldRemoveExpiredDestroyedSessions(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))
	require.NoError(t, provider.SessionDelete(ctx, "example.com", "id", "pid", "john"))

	provider.session[provider.key("example.com", "id")].expires = time.Now().Add(-time.Second)

	require.NoError(t, provider.SessionGarbageCollection(ctx))
	assert.Empty(t, provider.session)

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))
}

func TestMemory_SessionSaveShouldRetireTheUsernameLookupOfTheReplacedSession(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))
	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid2", "jane", time.Hour, []byte("replaced")))

	ids, err := provider.SessionGetIDsByUsername(ctx, "example.com", "john")
	assert.NoError(t, err)
	assert.Empty(t, ids)

	ids, err = provider.SessionGetIDsByUsername(ctx, "example.com", "jane")
	assert.NoError(t, err)
	assert.Equal(t, []string{"id"}, ids)

	record, err := provider.SessionGetByPublicID(ctx, "example.com", "pid")
	assert.NoError(t, err)
	assert.Nil(t, record)
}

func TestMemory_SessionSaveShouldNotDiscardWhenThePublicIDLookupIsStale(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	provider.lookupPublicID[provider.key("example.com", "pid")] = "gone"

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))

	record, err := provider.SessionGetByPublicID(ctx, "example.com", "pid")
	assert.NoError(t, err)
	assertRecord(t, session.NewRecord("id", []byte("data")), record)
}

func TestMemory_SessionSaveShouldNotDiscardWhenThePublicIDBelongsToAnotherIssuer(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(ctx, "example.org", "other", "pid", "john", time.Hour, []byte("other")))
	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))

	record, err := provider.SessionGet(ctx, "example.com", "id")
	assert.NoError(t, err)
	assertRecord(t, session.NewRecord("id", []byte("data")), record)
}

func TestMemory_SessionDelete(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))
	require.NoError(t, provider.SessionSave(ctx, "example.com", "id2", "pid2", "john", time.Hour, []byte("data")))
	require.NoError(t, provider.SessionDelete(ctx, "example.com", "id", "pid", "john"))

	assert.Equal(t, []string{"id2"}, provider.lookupUsername[provider.key("example.com", "john")])

	require.NoError(t, provider.SessionDelete(ctx, "example.com", "id2", "pid2", "john"))

	require.Len(t, provider.session, 2)

	for _, item := range provider.session {
		assert.True(t, item.destroyed)
		assert.Nil(t, item.data)
		assert.Empty(t, item.username)
	}

	assert.Empty(t, provider.lookupPublicID)
	assert.Empty(t, provider.lookupUsername)
}

func TestMemory_SessionGarbageCollection(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))
	require.NoError(t, provider.SessionSave(ctx, "example.com", "id2", "pid2", "jane", time.Hour, []byte("data")))

	provider.session[provider.key("example.com", "id")].expires = time.Now().Add(-time.Second)

	require.NoError(t, provider.SessionGarbageCollection(ctx))

	assert.Len(t, provider.session, 1)
	assert.Len(t, provider.lookupPublicID, 1)
	assert.NotContains(t, provider.lookupUsername, provider.key("example.com", "john"))
	assert.Equal(t, []string{"id2"}, provider.lookupUsername[provider.key("example.com", "jane")])
}

func TestMemory_SessionConcurrentAccess(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	wg := &sync.WaitGroup{}

	for i := range 8 {
		id := fmt.Sprintf("id%d", i)

		require.NoError(t, provider.SessionSave(ctx, "example.com", id, fmt.Sprintf("pid%d", i), "john", time.Hour, []byte("data")))

		wg.Go(func() {
			for range 50 {
				_, _ = provider.SessionGet(ctx, "example.com", id)
				_, _ = provider.SessionGetIDsByUsername(ctx, "example.com", "john")
				_ = provider.SessionSaveData(ctx, "example.com", id, "pid", "john", time.Hour, nil, []byte("updated"))
				_ = provider.SessionGarbageCollection(ctx)
			}
		})
	}

	wg.Wait()

	ids, err := provider.SessionGetIDsByUsername(ctx, "example.com", "john")
	assert.NoError(t, err)
	assert.Len(t, ids, 8)
}

func TestMemory_SessionGetShouldReportTheTTL(t *testing.T) {
	ctx := t.Context()
	provider := NewMemory()

	require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", time.Hour, []byte("data")))

	record, err := provider.SessionGet(ctx, "example.com", "id")
	require.NoError(t, err)
	require.NotNil(t, record)

	assert.InDelta(t, time.Hour.Seconds(), record.GetSessionTTL().Seconds(), 1)
	assert.LessOrEqual(t, record.GetSessionTTL(), time.Hour)

	require.NoError(t, provider.SessionSave(ctx, "example.com", "forever", "pid2", "john", 0, []byte("data")))

	record, err = provider.SessionGet(ctx, "example.com", "forever")
	require.NoError(t, err)
	require.NotNil(t, record)

	assert.Equal(t, time.Duration(0), record.GetSessionTTL())
}

func TestMemory_SessionTouch(t *testing.T) {
	testCases := []struct {
		name     string
		initial  time.Duration
		setup    func(provider *Memory)
		touch    time.Duration
		expected time.Duration
	}{
		{"ShouldExtendTheSession", time.Minute, nil, time.Hour, time.Hour},
		{"ShouldNotShortenTheSession", time.Hour, nil, time.Minute, time.Hour},
		{"ShouldNotExtendASessionWhichDoesNotExpire", 0, nil, time.Hour, 0},
		{"ShouldNotExtendADestroyedSession", time.Minute, func(provider *Memory) {
			provider.session[provider.key("example.com", "id")].destroyed = true
		}, time.Hour, time.Minute},
		{"ShouldNotExtendAnExpiredSession", time.Minute, func(provider *Memory) {
			provider.session[provider.key("example.com", "id")].expires = time.Now().Add(-time.Second)
		}, time.Hour, -time.Second},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			provider := NewMemory()

			require.NoError(t, provider.SessionSave(ctx, "example.com", "id", "pid", "john", tc.initial, []byte("data")))

			if tc.setup != nil {
				tc.setup(provider)
			}

			require.NoError(t, provider.SessionTouch(ctx, "example.com", "id", "pid", "john", tc.touch))

			item := provider.session[provider.key("example.com", "id")]

			assert.InDelta(t, tc.expected.Seconds(), item.ttl(time.Now()).Seconds(), 1)
		})
	}
}

func TestMemory_SessionTouchShouldIgnoreAMissingSession(t *testing.T) {
	provider := NewMemory()

	assert.NoError(t, provider.SessionTouch(t.Context(), "example.com", "id", "pid", "john", time.Hour))
	assert.Empty(t, provider.session)
}

func assertRecord(t *testing.T, expected, actual session.Record) {
	t.Helper()

	if expected == nil {
		assert.Nil(t, actual)

		return
	}

	require.NotNil(t, actual)
	assert.Equal(t, expected.GetSessionSignature(), actual.GetSessionSignature())
	assert.Equal(t, expected.GetSessionData(), actual.GetSessionData())
}
