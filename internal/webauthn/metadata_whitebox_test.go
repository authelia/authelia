// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package webauthn

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/metadata"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/storage"
)

func TestNewMetadataProviderMemory(t *testing.T) {
	generator := newMetadataProviderMemory(&schema.Configuration{})

	assert.NotNil(t, generator)

	provider, err := generator(&metadata.Metadata{})
	assert.NoError(t, err)
	assert.NotNil(t, provider)
}

func TestStoreCachedMetadataProviderStartupCheck(t *testing.T) {
	mds := newTestMDS(t)

	t.Run("ShouldErrorWhenStoreNotConfigured", func(t *testing.T) {
		p := newTestMetadataProvider(t, mds, nil, &fakeMDS3Provider{}, testNow)

		err := p.StartupCheck()
		require.EqualError(t, err, "error initializing provider: storage is not configured")
	})

	t.Run("ShouldCacheCurrentMetadata", func(t *testing.T) {
		store := newFakeCachedDataStore()
		blob := mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))
		p := newTestMetadataProvider(t, mds, store, &fakeMDS3Provider{data: blob}, testNow)

		require.NoError(t, p.StartupCheck())
		assert.Equal(t, 1, p.number)
		assert.Equal(t, blob, store.data[cacheMDS3])
	})

	t.Run("ShouldIgnoreCacheLoadErrors", func(t *testing.T) {
		store := newFakeCachedDataStore()
		store.loadErr = errors.New("database unavailable")
		blob := mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))
		p := newTestMetadataProvider(t, mds, store, &fakeMDS3Provider{data: blob}, testNow)

		require.NoError(t, p.StartupCheck())
		assert.Equal(t, 1, p.number)
	})

	t.Run("ShouldUseCacheWhenCurrentUnavailableWithRelaxedPolicy", func(t *testing.T) {
		store := newFakeCachedDataStore()
		store.data[cacheMDS3] = mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))
		handler := &fakeMDS3Provider{err: errors.New("metadata service unavailable")}
		p := newTestMetadataProvider(t, mds, store, handler, testNow)
		p.cachePolicy = CachePolicyRelaxed

		require.NoError(t, p.StartupCheck())
		assert.Equal(t, 1, p.number)
	})

	t.Run("ShouldErrorWhenCurrentUnavailableWithStrictPolicy", func(t *testing.T) {
		store := newFakeCachedDataStore()
		store.data[cacheMDS3] = mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))
		handler := &fakeMDS3Provider{err: errors.New("metadata service unavailable")}
		p := newTestMetadataProvider(t, mds, store, handler, testNow)

		err := p.StartupCheck()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error initializing provider: error loading latest metadata")
	})

	t.Run("ShouldErrorWhenNoMetadataLoadedWithRelaxedPolicy", func(t *testing.T) {
		handler := &fakeMDS3Provider{err: errors.New("metadata service unavailable")}
		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), handler, testNow)
		p.cachePolicy = CachePolicyRelaxed

		err := p.StartupCheck()
		require.EqualError(t, err, "error initializing provider: no metadata was loaded")
	})

	t.Run("ShouldErrorWhenMetadataOutdated", func(t *testing.T) {
		blob := mds.blob(t, testPayload(1, "2026-01-01", testEntry(testAAGUID)))
		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), &fakeMDS3Provider{data: blob}, testNow)

		err := p.StartupCheck()
		require.EqualError(t, err, "error initializing provider: outdated metadata was loaded")
	})

	t.Run("ShouldNotSaveWhenMetadataNotModified", func(t *testing.T) {
		store := newFakeCachedDataStore()
		cached := mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))
		store.data[cacheMDS3] = cached
		p := newTestMetadataProvider(t, mds, store, &fakeMDS3Provider{}, testNow)

		require.NoError(t, p.StartupCheck())
		assert.Equal(t, 1, p.number)
		assert.Equal(t, cached, store.data[cacheMDS3])
	})

	t.Run("ShouldErrorWhenSaveCacheFails", func(t *testing.T) {
		store := newFakeCachedDataStore()
		store.saveErr = errors.New("database write failed")
		blob := mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))
		p := newTestMetadataProvider(t, mds, store, &fakeMDS3Provider{data: blob}, testNow)

		err := p.StartupCheck()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error saving metadata cache to database")
	})
}

func TestStoreCachedMetadataProviderGetEntry(t *testing.T) {
	mds := newTestMDS(t)

	t.Run("ShouldReturnEntryWhenNotOutdated", func(t *testing.T) {
		handler := &fakeMDS3Provider{data: mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))}
		p := newStartedTestMetadataProvider(t, mds, newFakeCachedDataStore(), handler, testNow)

		handler.calls = nil

		entry, err := p.GetEntry(context.Background(), testAAGUID)
		require.NoError(t, err)
		require.NotNil(t, entry)
		assert.Equal(t, testAAGUID, entry.AaGUID)
		assert.Empty(t, handler.calls)
	})

	t.Run("ShouldReturnNilWhenAAGUIDUnknown", func(t *testing.T) {
		handler := &fakeMDS3Provider{data: mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))}
		p := newStartedTestMetadataProvider(t, mds, newFakeCachedDataStore(), handler, testNow)

		entry, err := p.GetEntry(context.Background(), uuid.MustParse("00000000-0000-0000-0000-000000000001"))
		require.NoError(t, err)
		assert.Nil(t, entry)
	})

	t.Run("ShouldRefreshFromCacheWhenOutdated", func(t *testing.T) {
		store := newFakeCachedDataStore()
		handler := &fakeMDS3Provider{data: mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))}
		p := newStartedTestMetadataProvider(t, mds, store, handler, testNow)

		p.clock = fakeClock{now: testLater}
		handler.calls = nil

		entry, err := p.GetEntry(context.Background(), testAAGUID)
		require.NoError(t, err)
		require.NotNil(t, entry)
		assert.Empty(t, handler.calls, "the cached metadata should be used without contacting the metadata service")
		assert.Equal(t, handler.data, store.data[cacheMDS3])
	})

	t.Run("ShouldFallbackToMetadataServiceWhenCacheUnavailable", func(t *testing.T) {
		store := newFakeCachedDataStore()
		handler := &fakeMDS3Provider{data: mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))}
		p := newStartedTestMetadataProvider(t, mds, store, handler, testNow)

		updated := mds.blob(t, testPayload(2, "2037-12-01", testEntry(testAAGUID)))
		handler.data = updated
		store.loadErr = errors.New("database unavailable")
		p.clock = fakeClock{now: testLater}
		handler.calls = nil

		entry, err := p.GetEntry(context.Background(), testAAGUID)
		require.NoError(t, err)
		require.NotNil(t, entry)
		assert.Equal(t, []int{-1}, handler.calls)
		assert.Equal(t, updated, store.data[cacheMDS3])
		assert.Equal(t, 2, p.number)
	})

	t.Run("ShouldErrorWhenFallbackToMetadataServiceFails", func(t *testing.T) {
		store := newFakeCachedDataStore()
		handler := &fakeMDS3Provider{data: mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))}
		p := newStartedTestMetadataProvider(t, mds, store, handler, testNow)

		handler.data, handler.err = nil, errors.New("metadata service unavailable")
		store.loadErr = errors.New("database unavailable")
		p.clock = fakeClock{now: testLater}

		_, err := p.GetEntry(context.Background(), testAAGUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error loading latest metadata")
	})

	t.Run("ShouldErrorWhenOutdatedAndNoCacheAvailable", func(t *testing.T) {
		store := newFakeCachedDataStore()
		handler := &fakeMDS3Provider{data: mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))}
		p := newStartedTestMetadataProvider(t, mds, store, handler, testNow)

		store.data = map[string][]byte{}
		p.clock = fakeClock{now: testLater}

		_, err := p.GetEntry(context.Background(), testAAGUID)
		require.EqualError(t, err, "error saving metadata cache to database: data is empty")
	})

	t.Run("ShouldErrorWhenOutdatedCacheSaveFails", func(t *testing.T) {
		store := newFakeCachedDataStore()
		handler := &fakeMDS3Provider{data: mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))}
		p := newStartedTestMetadataProvider(t, mds, store, handler, testNow)

		store.saveErr = errors.New("database write failed")
		p.clock = fakeClock{now: testLater}

		_, err := p.GetEntry(context.Background(), testAAGUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error saving metadata cache to database")
	})

	t.Run("ShouldErrorWhenOutdatedCacheConfigureFails", func(t *testing.T) {
		store := newFakeCachedDataStore()
		handler := &fakeMDS3Provider{data: mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))}
		p := newStartedTestMetadataProvider(t, mds, store, handler, testNow)

		p.new = func(*metadata.Metadata) (metadata.Provider, error) {
			return nil, errors.New("provider construction failed")
		}
		p.clock = fakeClock{now: testLater}

		_, err := p.GetEntry(context.Background(), testAAGUID)
		require.EqualError(t, err, "provider construction failed")
	})
}

func TestStoreCachedMetadataProviderOutdated(t *testing.T) {
	p := &StoreCachedMetadataProvider{clock: fakeClock{now: testNow}, update: testNow.Add(time.Hour)}

	assert.False(t, p.Outdated())

	p.clock = fakeClock{now: testNow.Add(2 * time.Hour)}
	assert.True(t, p.Outdated())
}

func TestStoreCachedMetadataProviderLoad(t *testing.T) {
	mds := newTestMDS(t)

	t.Run("ShouldLoadCurrentMetadata", func(t *testing.T) {
		blob := mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))
		handler := &fakeMDS3Provider{data: blob}
		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), handler, testNow)

		resolved, data, err := p.Load(context.Background())
		require.NoError(t, err)
		require.NotNil(t, resolved)
		assert.Equal(t, blob, data)
		assert.Equal(t, 1, resolved.Parsed.Number)
		assert.Equal(t, []int{0}, handler.calls)
	})

	t.Run("ShouldLoadForcedMetadataFromLatestVersion", func(t *testing.T) {
		handler := &fakeMDS3Provider{data: mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))}
		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), handler, testNow)
		p.number = 1

		_, _, err := p.LoadForce(context.Background())
		require.NoError(t, err)
		assert.Equal(t, []int{-1}, handler.calls)
	})

	t.Run("ShouldReturnNilWhenNotModified", func(t *testing.T) {
		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), &fakeMDS3Provider{}, testNow)

		resolved, data, err := p.Load(context.Background())
		require.NoError(t, err)
		assert.Nil(t, resolved)
		assert.Nil(t, data)
	})

	t.Run("ShouldErrorWhenFetchFails", func(t *testing.T) {
		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), &fakeMDS3Provider{err: errors.New("boom")}, testNow)

		_, _, err := p.Load(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error loading latest metadata")
	})

	t.Run("ShouldErrorWhenDataIsNotValidMetadata", func(t *testing.T) {
		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), &fakeMDS3Provider{data: []byte("not a jwt")}, testNow)

		_, _, err := p.Load(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error parsing metadata")
	})

	t.Run("ShouldErrorWhenSignatureDoesNotMatchTrustAnchor", func(t *testing.T) {
		other := newTestMDS(t)
		blob := other.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))
		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), &fakeMDS3Provider{data: blob}, testNow)

		_, _, err := p.Load(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error parsing metadata")
	})

	t.Run("ShouldErrorWhenEntryInvalidAndParsingErrorsNotIgnored", func(t *testing.T) {
		invalid := map[string]any{"aaguid": "not-a-uuid", "timeOfLastStatusChange": "2020-01-01"}
		blob := mds.blob(t, testPayload(1, testFutureUpdate, invalid))
		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), &fakeMDS3Provider{data: blob}, testNow)
		p.decoder = mds.decoder(t)

		_, _, err := p.Load(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error parsing metadata")
	})

	t.Run("ShouldSkipInvalidEntryWhenParsingErrorsIgnored", func(t *testing.T) {
		invalid := map[string]any{"aaguid": "not-a-uuid", "timeOfLastStatusChange": "2020-01-01"}
		blob := mds.blob(t, testPayload(1, testFutureUpdate, invalid, testEntry(testAAGUID)))
		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), &fakeMDS3Provider{data: blob}, testNow)

		resolved, _, err := p.Load(context.Background())
		require.NoError(t, err)
		require.NotNil(t, resolved)
		assert.Len(t, resolved.Unparsed, 1)
		assert.Len(t, resolved.Parsed.Entries, 1)
	})

	t.Run("ShouldErrorWhenProviderConstructionFails", func(t *testing.T) {
		blob := mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))
		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), &fakeMDS3Provider{data: blob}, testNow)
		p.new = func(*metadata.Metadata) (metadata.Provider, error) {
			return nil, errors.New("provider construction failed")
		}

		_, _, err := p.Load(context.Background())
		require.EqualError(t, err, "provider construction failed")
	})
}

func TestStoreCachedMetadataProviderLoadFile(t *testing.T) {
	mds := newTestMDS(t)
	dir := t.TempDir()

	t.Run("ShouldErrorWhenFileMissing", func(t *testing.T) {
		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), &fakeMDS3Provider{}, testNow)

		_, _, err := p.LoadFile(context.Background(), filepath.Join(dir, "missing.jwt"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error reading file")
	})

	t.Run("ShouldErrorWhenFileIsNotValidMetadata", func(t *testing.T) {
		path := filepath.Join(dir, "invalid.jwt")
		require.NoError(t, os.WriteFile(path, []byte("not a jwt"), 0600))

		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), &fakeMDS3Provider{}, testNow)

		_, _, err := p.LoadFile(context.Background(), path)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error parsing metadata")
	})

	t.Run("ShouldLoadValidFile", func(t *testing.T) {
		blob := mds.blob(t, testPayload(3, testFutureUpdate, testEntry(testAAGUID)))
		path := filepath.Join(dir, "valid.jwt")
		require.NoError(t, os.WriteFile(path, blob, 0600))

		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), &fakeMDS3Provider{}, testNow)

		resolved, data, err := p.LoadFile(context.Background(), path)
		require.NoError(t, err)
		require.NotNil(t, resolved)
		assert.Equal(t, blob, data)
		assert.Equal(t, 3, resolved.Parsed.Number)
		assert.Equal(t, 3, p.number)
	})

	t.Run("ShouldErrorWhenProviderConstructionFails", func(t *testing.T) {
		blob := mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))
		path := filepath.Join(dir, "construction.jwt")
		require.NoError(t, os.WriteFile(path, blob, 0600))

		p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), &fakeMDS3Provider{}, testNow)
		p.new = func(*metadata.Metadata) (metadata.Provider, error) {
			return nil, errors.New("provider construction failed")
		}

		_, _, err := p.LoadFile(context.Background(), path)
		require.EqualError(t, err, "provider construction failed")
	})
}

func TestStoreCachedMetadataProviderCache(t *testing.T) {
	mds := newTestMDS(t)

	t.Run("LoadCache", func(t *testing.T) {
		t.Run("ShouldReturnNilWhenNoCacheExists", func(t *testing.T) {
			p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), &fakeMDS3Provider{}, testNow)

			resolved, data, err := p.LoadCache(context.Background())
			require.NoError(t, err)
			assert.Nil(t, resolved)
			assert.Nil(t, data)
		})

		t.Run("ShouldReturnNilWhenCacheValueIsNil", func(t *testing.T) {
			store := newFakeCachedDataStore()
			store.data[cacheMDS3] = nil
			p := newTestMetadataProvider(t, mds, store, &fakeMDS3Provider{}, testNow)

			resolved, data, err := p.LoadCache(context.Background())
			require.NoError(t, err)
			assert.Nil(t, resolved)
			assert.Nil(t, data)
		})

		t.Run("ShouldErrorWhenStoreFails", func(t *testing.T) {
			store := newFakeCachedDataStore()
			store.loadErr = errors.New("database unavailable")
			p := newTestMetadataProvider(t, mds, store, &fakeMDS3Provider{}, testNow)

			_, _, err := p.LoadCache(context.Background())
			require.Error(t, err)
			assert.Contains(t, err.Error(), "error loading metadata cache from database")
		})

		t.Run("ShouldErrorWhenCacheIsNotValidMetadata", func(t *testing.T) {
			store := newFakeCachedDataStore()
			store.data[cacheMDS3] = []byte("not a jwt")
			p := newTestMetadataProvider(t, mds, store, &fakeMDS3Provider{}, testNow)

			_, _, err := p.LoadCache(context.Background())
			require.Error(t, err)
			assert.Contains(t, err.Error(), "error parsing metadata cache from database")
		})

		t.Run("ShouldLoadAndConfigureCachedMetadata", func(t *testing.T) {
			store := newFakeCachedDataStore()
			blob := mds.blob(t, testPayload(4, testFutureUpdate, testEntry(testAAGUID)))
			store.data[cacheMDS3] = blob
			p := newTestMetadataProvider(t, mds, store, &fakeMDS3Provider{}, testNow)

			resolved, data, err := p.LoadCache(context.Background())
			require.NoError(t, err)
			require.NotNil(t, resolved)
			assert.Equal(t, blob, data)
			assert.Equal(t, 4, p.number)
		})

		t.Run("ShouldErrorWhenProviderConstructionFails", func(t *testing.T) {
			store := newFakeCachedDataStore()
			store.data[cacheMDS3] = mds.blob(t, testPayload(1, testFutureUpdate, testEntry(testAAGUID)))
			p := newTestMetadataProvider(t, mds, store, &fakeMDS3Provider{}, testNow)
			p.new = func(*metadata.Metadata) (metadata.Provider, error) {
				return nil, errors.New("provider construction failed")
			}

			_, _, err := p.LoadCache(context.Background())
			require.EqualError(t, err, "provider construction failed")
		})
	})

	t.Run("SaveCache", func(t *testing.T) {
		t.Run("ShouldErrorWhenDataEmpty", func(t *testing.T) {
			p := newTestMetadataProvider(t, mds, newFakeCachedDataStore(), &fakeMDS3Provider{}, testNow)

			require.EqualError(t, p.SaveCache(context.Background(), nil), "error saving metadata cache to database: data is empty")
		})

		t.Run("ShouldErrorWhenStoreFails", func(t *testing.T) {
			store := newFakeCachedDataStore()
			store.saveErr = errors.New("database write failed")
			p := newTestMetadataProvider(t, mds, store, &fakeMDS3Provider{}, testNow)

			err := p.SaveCache(context.Background(), []byte("data"))
			require.Error(t, err)
			assert.Contains(t, err.Error(), "error saving metadata cache to database")
		})

		t.Run("ShouldSaveData", func(t *testing.T) {
			store := newFakeCachedDataStore()
			p := newTestMetadataProvider(t, mds, store, &fakeMDS3Provider{}, testNow)

			require.NoError(t, p.SaveCache(context.Background(), []byte("data")))
			assert.Equal(t, []byte("data"), store.data[cacheMDS3])
		})
	})
}

func TestStoreCachedMetadataProviderConfigure(t *testing.T) {
	t.Run("ShouldIgnoreNilMetadata", func(t *testing.T) {
		p := &StoreCachedMetadataProvider{}

		require.NoError(t, p.configure(nil))
		assert.Nil(t, p.Provider)
	})

	t.Run("ShouldErrorWhenProviderConstructionFails", func(t *testing.T) {
		p := &StoreCachedMetadataProvider{new: func(*metadata.Metadata) (metadata.Provider, error) {
			return nil, errors.New("provider construction failed")
		}}

		require.EqualError(t, p.configure(&metadata.Metadata{}), "provider construction failed")
		assert.Nil(t, p.Provider)
	})

	t.Run("ShouldSetProviderNumberAndUpdate", func(t *testing.T) {
		next := time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC)
		p := &StoreCachedMetadataProvider{new: newMetadataProviderMemory(&schema.Configuration{})}
		mds := &metadata.Metadata{Parsed: metadata.Parsed{Number: 7, NextUpdate: next}}

		require.NoError(t, p.configure(mds))
		assert.NotNil(t, p.Provider)
		assert.Equal(t, 7, p.number)
		assert.Equal(t, next, p.update)
	})
}

func TestStoreCachedMetadataProviderLatest(t *testing.T) {
	t.Run("ShouldUseHandler", func(t *testing.T) {
		handler := &fakeMDS3Provider{data: []byte("data")}
		p := &StoreCachedMetadataProvider{handler: handler}

		data, err := p.latest(context.Background(), 5)
		require.NoError(t, err)
		assert.Equal(t, []byte("data"), data)
		assert.Equal(t, []int{5}, handler.calls)
	})

	t.Run("ShouldDefaultToProductionHandler", func(t *testing.T) {
		p := &StoreCachedMetadataProvider{}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := p.latest(ctx, 0)
		require.Error(t, err)
		assert.IsType(t, &productionMDS3Provider{}, p.handler)
	})
}

func TestProductionMDS3ProviderFetchMDS3(t *testing.T) {
	testCases := []struct {
		name            string
		current         int
		response        func(req *http.Request) (*http.Response, error)
		expectedData    []byte
		expectedErr     string
		expectedHeaders string
	}{
		{
			name:         "ShouldReturnBodyWhenOK",
			response:     respond(http.StatusOK, "payload"),
			expectedData: []byte("payload"),
		},
		{
			name:            "ShouldSendIfNoneMatchWhenCurrentKnown",
			current:         5,
			response:        respond(http.StatusNotModified, ""),
			expectedHeaders: "5",
		},
		{
			name:     "ShouldReturnNilWhenNotModified",
			response: respond(http.StatusNotModified, ""),
		},
		{
			name:        "ShouldErrorWhenTooManyRequests",
			response:    respond(http.StatusTooManyRequests, ""),
			expectedErr: "too many requests",
		},
		{
			name:        "ShouldErrorWhenUnexpectedStatus",
			response:    respond(http.StatusInternalServerError, ""),
			expectedErr: "unexpected status code: 500",
		},
		{
			name: "ShouldErrorWhenTransportFails",
			response: func(*http.Request) (*http.Response, error) {
				return nil, errors.New("connection refused")
			},
			expectedErr: "error getting latest metadata from metadata service",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var received *http.Request

			h := &productionMDS3Provider{client: &http.Client{Transport: fakeRoundTripper{fn: func(req *http.Request) (*http.Response, error) {
				received = req

				return tc.response(req)
			}}}}

			data, err := h.FetchMDS3(context.Background(), tc.current)

			require.NotNil(t, received)
			assert.Equal(t, http.MethodGet, received.Method)
			assert.Equal(t, metadata.ProductionMDSURL, received.URL.String())
			assert.Equal(t, tc.expectedHeaders, received.Header.Get(fasthttp.HeaderIfNoneMatch))

			if tc.expectedErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectedErr)
				assert.Nil(t, data)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.expectedData, data)
		})
	}

	t.Run("ShouldCreateDefaultClient", func(t *testing.T) {
		h := &productionMDS3Provider{}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := h.FetchMDS3(ctx, 0)
		require.Error(t, err)
		assert.NotNil(t, h.client)
	})
}

var (
	testAAGUID       = uuid.MustParse("7a6f4a1e-4c52-4b3e-8a1d-1f2e3d4c5b6a")
	testNow          = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	testLater        = time.Date(2037, 7, 1, 0, 0, 0, 0, time.UTC)
	testFutureUpdate = "2037-06-01"
)

type fakeClock struct {
	now time.Time
}

func (c fakeClock) Now() time.Time {
	return c.now
}

type fakeCachedDataStore struct {
	data    map[string][]byte
	loadErr error
	saveErr error
}

func newFakeCachedDataStore() *fakeCachedDataStore {
	return &fakeCachedDataStore{data: map[string][]byte{}}
}

func (s *fakeCachedDataStore) LoadCachedData(_ context.Context, name string) (*model.CachedData, error) {
	if s.loadErr != nil {
		return nil, s.loadErr
	}

	value, ok := s.data[name]
	if !ok {
		return nil, nil
	}

	return &model.CachedData{Name: name, Value: value}, nil
}

func (s *fakeCachedDataStore) SaveCachedData(_ context.Context, data model.CachedData) error {
	if s.saveErr != nil {
		return s.saveErr
	}

	s.data[data.Name] = data.Value

	return nil
}

func (s *fakeCachedDataStore) DeleteCachedData(_ context.Context, name string) error {
	delete(s.data, name)

	return nil
}

var _ storage.CachedDataProvider = (*fakeCachedDataStore)(nil)

type fakeMDS3Provider struct {
	data  []byte
	err   error
	calls []int
}

func (p *fakeMDS3Provider) FetchMDS3(_ context.Context, current int) ([]byte, error) {
	p.calls = append(p.calls, current)

	return p.data, p.err
}

type fakeRoundTripper struct {
	fn func(req *http.Request) (*http.Response, error)
}

func (rt fakeRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return rt.fn(req)
}

func respond(status int, body string) func(req *http.Request) (*http.Response, error) {
	return func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: status,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	}
}

// testMDS is a self-signed trust anchor used to sign MDS3 style blobs so the real decoding path can be exercised.
type testMDS struct {
	root string
	key  *ecdsa.PrivateKey
}

func newTestMDS(t *testing.T) testMDS {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Authelia Test Metadata Root"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	require.NoError(t, err)

	return testMDS{root: base64.StdEncoding.EncodeToString(der), key: key}
}

func (m testMDS) blob(t *testing.T, claims jwt.MapClaims) []byte {
	t.Helper()

	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["x5c"] = []string{m.root}

	signed, err := token.SignedString(m.key)
	require.NoError(t, err)

	return []byte(signed)
}

func (m testMDS) decoder(t *testing.T, opts ...metadata.DecoderOption) *metadata.Decoder {
	t.Helper()

	decoder, err := metadata.NewDecoder(append([]metadata.DecoderOption{metadata.WithRootCertificate(m.root)}, opts...)...)
	require.NoError(t, err)

	return decoder
}

func testPayload(number int, nextUpdate string, entries ...map[string]any) jwt.MapClaims {
	list := make([]any, 0, len(entries))

	for _, entry := range entries {
		list = append(list, entry)
	}

	return jwt.MapClaims{
		"legalHeader": "Test legal header",
		"no":          number,
		"nextUpdate":  nextUpdate,
		"entries":     list,
	}
}

func testEntry(aaguid uuid.UUID) map[string]any {
	return map[string]any{
		"aaguid":                 aaguid.String(),
		"timeOfLastStatusChange": "2020-01-01",
		"metadataStatement": map[string]any{
			"aaguid":      aaguid.String(),
			"description": "Test Authenticator",
		},
	}
}

func newTestMetadataProvider(t *testing.T, mds testMDS, store storage.CachedDataProvider, handler MDS3Provider, now time.Time) *StoreCachedMetadataProvider {
	t.Helper()

	return &StoreCachedMetadataProvider{
		new:         newMetadataProviderMemory(&schema.Configuration{}),
		clock:       fakeClock{now: now},
		store:       store,
		decoder:     mds.decoder(t, metadata.WithIgnoreEntryParsingErrors()),
		log:         logrus.NewEntry(logrus.New()),
		cachePolicy: CachePolicyStrict,
		handler:     handler,
	}
}

func newStartedTestMetadataProvider(t *testing.T, mds testMDS, store storage.CachedDataProvider, handler MDS3Provider, now time.Time) *StoreCachedMetadataProvider {
	t.Helper()

	p := newTestMetadataProvider(t, mds, store, handler, now)

	require.NoError(t, p.StartupCheck())

	return p
}
