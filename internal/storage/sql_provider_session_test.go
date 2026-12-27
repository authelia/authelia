// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestStorageSessionShouldRoundTrip(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	const (
		issuer    = "an-issuer"
		signature = "a-signature"
		publicID  = "a-public-id"
		username  = "john"
	)

	data := []byte("the session data")

	require.NoError(t, provider.SessionSave(ctx, issuer, signature, publicID, username, time.Hour, data))

	actual, err := provider.SessionGet(ctx, issuer, signature)

	require.NoError(t, err)
	assertRecord(t, session.NewRecord(signature, data), actual)

	actual, err = provider.SessionGetByPublicID(ctx, issuer, publicID)

	require.NoError(t, err)
	assertRecord(t, session.NewRecord(signature, data), actual)

	ids, err := provider.SessionGetIDsByUsername(ctx, issuer, username)

	require.NoError(t, err)
	assert.Equal(t, []string{signature}, ids)
}

func TestStorageSessionShouldReturnNoDataWhenUnknown(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	record, err := provider.SessionGet(ctx, "an-issuer", "a-signature-which-does-not-exist")

	require.NoError(t, err)
	assert.Nil(t, record)

	record, err = provider.SessionGetByPublicID(ctx, "an-issuer", "a-public-id-which-does-not-exist")

	require.NoError(t, err)
	assert.Nil(t, record)
}

func TestStorageSessionShouldNotReturnDeletedSessionByPublicID(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, []byte("data")))

	record, err := provider.SessionGetByPublicID(ctx, "an-issuer", "a-public-id")

	require.NoError(t, err)
	require.NotNil(t, record)

	require.NoError(t, provider.SessionDelete(ctx, "an-issuer", "a-signature", "a-public-id", "john"))

	record, err = provider.SessionGetByPublicID(ctx, "an-issuer", "a-public-id")

	require.NoError(t, err)
	assert.Nil(t, record)
}

func TestStorageSessionShouldNotReturnDataForAnotherIssuer(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, []byte("data")))

	record, err := provider.SessionGet(ctx, "another-issuer", "a-signature")

	require.NoError(t, err)
	assert.Nil(t, record)
}

func TestStorageSessionShouldNotReturnExpiredData(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", -time.Hour, []byte("data")))

	record, err := provider.SessionGet(ctx, "an-issuer", "a-signature")

	require.NoError(t, err)
	assert.Nil(t, record)

	require.NoError(t, provider.SessionGarbageCollection(ctx))
}

func TestStorageSessionSaveShouldReplaceExistingSession(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, []byte("first")))
	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, []byte("second")))

	record, err := provider.SessionGet(ctx, "an-issuer", "a-signature")

	require.NoError(t, err)
	assertRecord(t, session.NewRecord("a-signature", []byte("second")), record)
}

func TestStorageSessionSaveDataShouldUpdateData(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, []byte("first")))
	require.NoError(t, provider.SessionSaveData(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, nil, []byte("second")))

	record, err := provider.SessionGet(ctx, "an-issuer", "a-signature")

	require.NoError(t, err)
	assertRecord(t, session.NewRecord("a-signature", []byte("second")), record)
}

func TestStorageSessionSaveDataShouldAcceptUnchangedData(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, []byte("first")))
	require.NoError(t, provider.SessionSaveData(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, nil, []byte("first")))
}

func TestStorageSessionSaveDataShouldNotCreateAMissingSession(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	assert.ErrorIs(t, provider.SessionSaveData(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, nil, []byte("data")), session.ErrSessionSuperseded)

	record, err := provider.SessionGet(ctx, "an-issuer", "a-signature")

	require.NoError(t, err)
	assert.Nil(t, record)
}

func TestStorageSessionSaveDataShouldOnlyUpdateUnchangedData(t *testing.T) {
	testCases := []struct {
		name     string
		setup    func(t *testing.T, ctx context.Context, provider *SQLiteProvider)
		previous []byte
		expected []byte
		err      error
	}{
		{"ShouldUpdateWhenUnchanged", nil, []byte("first"), []byte("second"), nil},
		{"ShouldNotUpdateWhenChanged", nil, []byte("stale"), []byte("first"), session.ErrSessionSuperseded},
		{
			"ShouldNotUpdateWhenDestroyed",
			func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.SessionDelete(ctx, "an-issuer", "a-signature", "a-public-id", "john"))
			},
			[]byte("first"),
			nil,
			session.ErrSessionSuperseded,
		},
		{
			"ShouldNotUpdateWhenMoved",
			func(t *testing.T, ctx context.Context, provider *SQLiteProvider) {
				require.NoError(t, provider.SessionChangeID(ctx, "an-issuer", "a-signature", "another-signature", "a-public-id", "john", time.Hour, []byte("first")))
			},
			[]byte("first"),
			nil,
			session.ErrSessionSuperseded,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, provider := newTestSessionProvider(t)

			require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, []byte("first")))

			if tc.setup != nil {
				tc.setup(t, ctx, provider)
			}

			err := provider.SessionSaveData(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, tc.previous, []byte("second"))

			if tc.err != nil {
				assert.ErrorIs(t, err, tc.err)
			} else {
				assert.NoError(t, err)
			}

			record, err := provider.SessionGet(ctx, "an-issuer", "a-signature")

			require.NoError(t, err)

			if tc.expected == nil {
				assert.True(t, record == nil || len(record.GetSessionData()) == 0)

				return
			}

			require.NotNil(t, record)
			assert.Equal(t, tc.expected, record.GetSessionData())
		})
	}
}

func TestStorageSessionChangeIDShouldMoveSession(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "old-signature", "a-public-id", "john", time.Hour, []byte("data")))
	require.NoError(t, provider.SessionChangeID(ctx, "an-issuer", "old-signature", "new-signature", "a-public-id", "john", time.Hour, []byte("resealed")))

	record, err := provider.SessionGet(ctx, "an-issuer", "old-signature")

	require.NoError(t, err)
	assert.Nil(t, record)

	record, err = provider.SessionGet(ctx, "an-issuer", "new-signature")

	require.NoError(t, err)
	assertRecord(t, session.NewRecord("new-signature", []byte("resealed")), record)

	record, err = provider.SessionGetByPublicID(ctx, "an-issuer", "a-public-id")

	require.NoError(t, err)
	assertRecord(t, session.NewRecord("new-signature", []byte("resealed")), record)
}

func TestStorageSessionSaveShouldDiscardStaleSaveAfterChangeID(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "old-signature", "a-public-id", "john", time.Hour, []byte("data")))
	require.NoError(t, provider.SessionChangeID(ctx, "an-issuer", "old-signature", "new-signature", "a-public-id", "john", time.Hour, []byte("resealed")))

	assert.ErrorIs(t, provider.SessionSave(ctx, "an-issuer", "old-signature", "a-public-id", "john", time.Hour, []byte("stale")), session.ErrSessionSuperseded)

	record, err := provider.SessionGet(ctx, "an-issuer", "old-signature")

	require.NoError(t, err)
	assert.Nil(t, record)

	record, err = provider.SessionGet(ctx, "an-issuer", "new-signature")

	require.NoError(t, err)
	assertRecord(t, session.NewRecord("new-signature", []byte("resealed")), record)

	record, err = provider.SessionGetByPublicID(ctx, "an-issuer", "a-public-id")

	require.NoError(t, err)
	assertRecord(t, session.NewRecord("new-signature", []byte("resealed")), record)
}

func TestStorageSessionSaveShouldReplacePublicIDOfExistingSignature(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", -time.Hour, []byte("expired")))
	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "another-public-id", "john", time.Hour, []byte("data")))

	record, err := provider.SessionGetByPublicID(ctx, "an-issuer", "another-public-id")

	require.NoError(t, err)
	assertRecord(t, session.NewRecord("a-signature", []byte("data")), record)

	record, err = provider.SessionGetByPublicID(ctx, "an-issuer", "a-public-id")

	require.NoError(t, err)
	assert.Nil(t, record)
}

func TestStorageSessionDeleteShouldRemoveSession(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, []byte("data")))
	require.NoError(t, provider.SessionDelete(ctx, "an-issuer", "a-signature", "a-public-id", "john"))

	record, err := provider.SessionGet(ctx, "an-issuer", "a-signature")

	require.NoError(t, err)
	assert.Nil(t, record)
}

func TestStorageSessionSaveShouldDiscardStaleSaveAfterDelete(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, []byte("data")))
	require.NoError(t, provider.SessionDelete(ctx, "an-issuer", "a-signature", "a-public-id", "john"))

	assert.ErrorIs(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, []byte("stale")), session.ErrSessionSuperseded)

	record, err := provider.SessionGet(ctx, "an-issuer", "a-signature")

	require.NoError(t, err)
	assert.Nil(t, record)

	record, err = provider.SessionGetByPublicID(ctx, "an-issuer", "a-public-id")

	require.NoError(t, err)
	assert.Nil(t, record)

	ids, err := provider.SessionGetIDsByUsername(ctx, "an-issuer", "john")

	require.NoError(t, err)
	assert.Empty(t, ids)

	assert.ErrorIs(t, provider.SessionChangeID(ctx, "an-issuer", "a-signature", "a-new-signature", "a-public-id", "john", time.Hour, []byte("moved")), session.ErrSessionSuperseded)

	record, err = provider.SessionGet(ctx, "an-issuer", "a-new-signature")

	require.NoError(t, err)
	assert.Nil(t, record)

	assert.ErrorIs(t, provider.SessionSaveData(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, nil, []byte("stale")), session.ErrSessionSuperseded)

	record, err = provider.SessionGet(ctx, "an-issuer", "a-signature")

	require.NoError(t, err)
	assert.Nil(t, record)
}

func TestStorageSessionSaveShouldAcceptAnUnchangedSession(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "", 0, []byte("data")))
	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "", 0, []byte("data")))

	record, err := provider.SessionGet(ctx, "an-issuer", "a-signature")

	require.NoError(t, err)
	assertRecord(t, session.NewRecord("a-signature", []byte("data")), record)
}

func TestStorageSessionGarbageCollectionShouldRemoveExpiredDestroyedSessions(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", -time.Second, []byte("data")))
	require.NoError(t, provider.SessionDelete(ctx, "an-issuer", "a-signature", "a-public-id", "john"))
	require.NoError(t, provider.SessionGarbageCollection(ctx))

	var count int

	require.NoError(t, provider.db.GetContext(ctx, &count, "SELECT COUNT(id) FROM session;"))
	assert.Equal(t, 0, count)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, []byte("data")))
}

func TestStorageSessionStrategyShouldNotRestoreASessionDestroyedByAnotherRequest(t *testing.T) {
	strategy := newTestSessionStrategy(t)

	login := &testSessionContext{Context: t.Context(), cookies: map[string]string{}}

	userSession := strategy.New("john")

	require.NoError(t, strategy.Save(login, &userSession))

	cookie := login.cookies["__Host-Http-authelia_session"]

	require.NotEmpty(t, cookie)

	stale := &testSessionContext{Context: t.Context(), cookies: map[string]string{"__Host-Http-authelia_session": cookie}}

	loaded, err := strategy.Get(stale)

	require.NoError(t, err)
	require.Equal(t, "john", loaded.Username)

	logout := &testSessionContext{Context: t.Context(), cookies: map[string]string{"__Host-Http-authelia_session": cookie}}

	require.NoError(t, strategy.Destroy(logout))

	loaded.LastActivity++

	require.ErrorIs(t, strategy.Save(stale, loaded), session.ErrSessionSuperseded)

	assert.Equal(t, 0, stale.set)

	fresh := &testSessionContext{Context: t.Context(), cookies: map[string]string{"__Host-Http-authelia_session": cookie}}

	actual, err := strategy.Get(fresh)

	require.NoError(t, err)
	assert.True(t, actual.IsAnonymous())
}

func TestStorageSessionRepositoryShouldBackSessionStrategy(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	config := &schema.Configuration{
		Session: schema.Session{
			SessionCookieCommon: schema.SessionCookieCommon{
				Name:       "authelia_session",
				SameSite:   "lax",
				Expiration: time.Hour,
				RememberMe: time.Hour * 24,
			},
			Cookies: []schema.SessionCookie{
				{
					SessionCookieCommon: schema.SessionCookieCommon{
						Name: "authelia_session", SameSite: "lax", Expiration: time.Hour, RememberMe: time.Hour * 24,
					},
					Domain: "example.com",
				},
			},
		},
	}

	sessionProvider, err := session.NewProvider(config, session.HMACKeys{Session: []byte("an-hmac-key"), SessionAuthz: []byte("an-authz-hmac-key"), SessionCSRF: []byte("a-csrf-hmac-key")}, clock.New(), random.NewMathematical(), NewSessionRepository(provider))
	require.NoError(t, err)

	strategy, err := sessionProvider.GetStrategy("example.com")
	require.NoError(t, err)

	sctx := &testSessionContext{Context: ctx, cookies: map[string]string{}}

	userSession := strategy.NewDefault()
	userSession.Username = "john"

	require.NoError(t, strategy.Save(sctx, &userSession))
	require.NotEmpty(t, sctx.cookies["__Host-Http-authelia_session"])

	actual, err := strategy.Get(sctx)

	require.NoError(t, err)
	assert.Equal(t, "john", actual.Username)
	assert.Equal(t, "example.com", actual.CookieDomain)

	require.NoError(t, strategy.Destroy(sctx))

	actual, err = strategy.Get(sctx)

	require.NoError(t, err)
	assert.True(t, actual.IsAnonymous())
}

func TestSQLProvider_SessionShouldResolveThroughTheAuthzCookie(t *testing.T) {
	strategy := newTestSessionStrategy(t)

	sctx := &testSessionContext{Context: t.Context(), cookies: map[string]string{}}

	userSession := strategy.New("john")

	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(sctx, &userSession))
	require.NotEmpty(t, sctx.cookies["__Secure-authelia_session_authz"])

	actx := &testSessionContext{Context: t.Context(), authz: true, cookies: map[string]string{"__Secure-authelia_session_authz": sctx.cookies["__Secure-authelia_session_authz"]}}

	view := strategy.Authz()

	actual, err := view.Get(actx)

	require.NoError(t, err)
	assert.Equal(t, "john", actual.Username)

	refresh := time.Unix(200, 0)

	actual.RefreshTTL = refresh

	require.NoError(t, view.SaveActivity(actx, actual))
	require.NoError(t, strategy.Regenerate(sctx))

	actual, err = view.Get(actx)

	require.NoError(t, err)
	assert.True(t, actual.IsAnonymous())

	actx.cookies["__Secure-authelia_session_authz"] = sctx.cookies["__Secure-authelia_session_authz"]

	actual, err = view.Get(actx)

	require.NoError(t, err)
	assert.Equal(t, "john", actual.Username)
	assert.True(t, refresh.Equal(actual.RefreshTTL))

	require.NoError(t, view.Destroy(actx))

	actual, err = strategy.Get(sctx)

	require.NoError(t, err)
	assert.True(t, actual.IsAnonymous())
}

func TestStorageSessionGetShouldReportTheTTL(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour, []byte("data")))

	record, err := provider.SessionGet(ctx, "an-issuer", "a-signature")

	require.NoError(t, err)
	require.NotNil(t, record)
	assert.InDelta(t, time.Hour.Seconds(), record.GetSessionTTL().Seconds(), 2)
}

func TestStorageSessionTouch(t *testing.T) {
	testCases := []struct {
		name     string
		initial  time.Duration
		destroy  bool
		touch    time.Duration
		expected time.Duration
	}{
		{"ShouldExtendTheSession", time.Minute, false, time.Hour, time.Hour},
		{"ShouldNotShortenTheSession", time.Hour, false, time.Minute, time.Hour},
		{"ShouldIgnoreAZeroExpiration", time.Minute, false, 0, time.Minute},
		{"ShouldNotExtendADestroyedSession", time.Minute, true, time.Hour, 0},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, provider := newTestSessionProvider(t)

			require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", tc.initial, []byte("data")))

			if tc.destroy {
				require.NoError(t, provider.SessionDelete(ctx, "an-issuer", "a-signature", "a-public-id", "john"))
			}

			require.NoError(t, provider.SessionTouch(ctx, "an-issuer", "a-signature", "a-public-id", "john", tc.touch))

			record, err := provider.SessionGet(ctx, "an-issuer", "a-signature")

			require.NoError(t, err)

			if tc.expected == 0 {
				assert.Nil(t, record)

				return
			}

			require.NotNil(t, record)
			assert.InDelta(t, tc.expected.Seconds(), record.GetSessionTTL().Seconds(), 2)
		})
	}
}

func TestStorageSessionTouchShouldNotReviveAnExpiredSession(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SessionSave(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Millisecond, []byte("data")))

	time.Sleep(time.Millisecond * 5)

	require.NoError(t, provider.SessionTouch(ctx, "an-issuer", "a-signature", "a-public-id", "john", time.Hour))

	record, err := provider.SessionGet(ctx, "an-issuer", "a-signature")

	require.NoError(t, err)
	assert.Nil(t, record)
}

type testSessionContext struct {
	context.Context

	cookies map[string]string
	set     int
	authz   bool
}

func (c *testSessionContext) GetCookie(name string) string {
	return c.cookies[name]
}

func (c *testSessionContext) IsAuthzEndpointRequest() bool {
	return c.authz
}

func (c *testSessionContext) IsFirstPartyRequest() bool {
	return false
}

func (c *testSessionContext) SetCookie(cookie *http.Cookie) {
	c.set++
	c.cookies[cookie.Name] = cookie.Value
}

func (c *testSessionContext) ClearCookie(cookie *http.Cookie) {
	delete(c.cookies, cookie.Name)
}

func newTestSessionStrategy(t *testing.T) session.Strategy {
	t.Helper()

	_, provider := newTestSessionProvider(t)

	config := &schema.Configuration{
		Session: schema.Session{
			SessionCookieCommon: schema.SessionCookieCommon{
				Name:       "authelia_session",
				SameSite:   "lax",
				Expiration: time.Hour,
				RememberMe: time.Hour * 24,
			},
			Cookies: []schema.SessionCookie{
				{
					SessionCookieCommon: schema.SessionCookieCommon{
						Name: "authelia_session", SameSite: "lax", Expiration: time.Hour, RememberMe: time.Hour * 24,
					},
					Domain: "example.com",
				},
			},
		},
	}

	sessionProvider, err := session.NewProvider(config, session.HMACKeys{Session: []byte("an-hmac-key"), SessionAuthz: []byte("an-authz-hmac-key"), SessionCSRF: []byte("a-csrf-hmac-key")}, clock.New(), random.NewMathematical(), NewSessionRepository(provider))
	require.NoError(t, err)

	strategy, err := sessionProvider.GetStrategy("example.com")
	require.NoError(t, err)

	return strategy
}

func (c *testSessionContext) RemoteIP() net.IP {
	return net.ParseIP("192.0.2.1")
}

func newTestSessionProvider(t *testing.T) (ctx context.Context, provider *SQLiteProvider) {
	t.Helper()

	config := &schema.Configuration{
		Storage: schema.Storage{
			EncryptionKey: "authelia-test-key-not-a-secret-authelia-test-key-not-a-secret",
			Local: &schema.StorageLocal{
				Path: filepath.Join(t.TempDir(), "db.sqlite3"),
			},
		},
	}

	ctx = t.Context()

	migrator, err := NewSQLiteProvider(config)
	require.NoError(t, err)
	require.NoError(t, migrator.SchemaMigrate(ctx, true, SchemaLatest))
	require.NoError(t, migrator.Close())

	provider, err = NewSQLiteProvider(config)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = provider.Close()
	})

	return ctx, provider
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
