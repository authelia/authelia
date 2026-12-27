// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/storage"
)

func TestSessionIDCollector(t *testing.T) {
	r1 := model.OAuth2SessionID{ID: 1, Issuer: "https://example.com", PublicID: "pid1", SessionID: uuid.New()}
	r2 := model.OAuth2SessionID{ID: 2, Issuer: "https://example.com", PublicID: "pid2", SessionID: uuid.New()}
	r3 := model.OAuth2SessionID{ID: 3, Issuer: "https://example.com", PublicID: "pid3", SessionID: uuid.New()}
	r4 := model.OAuth2SessionID{ID: 4, Issuer: "https://example.com", PublicID: "pid4", SessionID: uuid.New()}
	r1b := model.OAuth2SessionID{ID: 2, Issuer: "https://example.com", SectorID: "b", PublicID: "pid1", SessionID: uuid.New()}

	refused := errors.New("connection refused")

	type run struct {
		ended int
		err   string
	}

	testCases := []struct {
		name      string
		pageSize  int
		maxRows   int
		confirm   time.Duration
		cancelled bool
		found     map[string][]bool
		errs      map[string]error
		setup     func(storage *mocks.MockStorage)
		between   func(lookup *testSessionIDLookup)
		runs      []run
		lookups   int
		latest    int
		unsure    []string
	}{
		{
			name:  "ShouldEndSessionsWhichNoLongerExist",
			found: map[string][]bool{"pid1": {false}},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 100, r1)
				expectEnd(storage, r1)
			},
			runs: []run{{ended: 1}},
		},
		{
			name:  "ShouldKeepSessionsWhichExist",
			found: map[string][]bool{"pid1": {true}},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 100, r1)
			},
			runs: []run{{}},
		},
		{
			name: "ShouldEndNothingOnRepositoryError",
			errs: map[string]error{"pid1": refused, "pid2": refused},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 100, r1, r2)
			},
			runs: []run{{err: "error checking if 2 sessions still exist: connection refused"}},
		},
		{
			name: "ShouldPropagateLoadError",
			setup: func(storage *mocks.MockStorage) {
				storage.EXPECT().LoadOAuth2SessionIDsOldest(gomock.Any(), 0, 100).Return(nil, refused)
			},
			runs: []run{{err: "connection refused"}},
		},
		{
			name:     "ShouldAdvanceCursorPastFirstPage",
			pageSize: 2,
			found:    map[string][]bool{"pid1": {true}, "pid2": {true}, "pid3": {false}},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 2, r1, r2)
				expectSessionIDsOldest(storage, 2, 2, r3)
				expectEnd(storage, r3)
			},
			runs: []run{{ended: 1}},
		},
		{
			name:  "ShouldOnlySkipTheSessionWhoseLookupFails",
			found: map[string][]bool{"pid1": {false}, "pid3": {false}, "pid4": {true}},
			errs:  map[string]error{"pid2": refused},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 100, r1, r2, r3, r4)
				expectEnd(storage, r1)
				expectEnd(storage, r3)
			},
			runs: []run{{ended: 2, err: "error checking if 1 sessions still exist: connection refused"}},
		},
		{
			name:  "ShouldNotLetASessionWhoseLookupAlwaysFailsBlockOthers",
			found: map[string][]bool{"pid2": {true, false}},
			errs:  map[string]error{"pid1": refused},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 100, r1, r2).Times(2)
				expectEnd(storage, r2)
			},
			runs: []run{{err: "error checking if 1 sessions still exist: connection refused"}, {ended: 1, err: "error checking if 1 sessions still exist: connection refused"}},
		},
		{
			name:  "ShouldAbandonPassWhenLookupsKeepFailingAndResumeAfterThem",
			found: map[string][]bool{"pid4": {false}},
			errs:  map[string]error{"pid1": refused, "pid2": refused, "pid3": refused},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 100, r1, r2, r3, r4)
				expectSessionIDsOldest(storage, 3, 100, r4)
				expectEnd(storage, r4)
			},
			runs: []run{{err: "error checking if 3 sessions still exist: connection refused"}, {ended: 1}},
		},
		{
			name:   "ShouldRestartSweepWhenAbandonedAtTheEnd",
			latest: 3,
			errs:   map[string]error{"pid1": refused, "pid2": refused, "pid3": refused},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 100, r1, r2, r3).Times(2)
			},
			runs: []run{{err: "error checking if 3 sessions still exist: connection refused"}, {err: "error checking if 3 sessions still exist: connection refused"}},
		},
		{
			name:    "ShouldNotEndSessionWhichCanNotBeConfirmed",
			found:   map[string][]bool{"pid1": {false}, "pid2": {false}},
			confirm: time.Millisecond,
			unsure:  []string{"pid1"},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 100, r1, r2)
				expectEnd(storage, r2)
			},
			runs: []run{{ended: 1, err: "error checking if 1 sessions still exist: connection refused"}},
		},
		{
			name:    "ShouldResumeAfterTheSessionsWhichCanNotBeConfirmed",
			found:   map[string][]bool{"pid1": {false}, "pid2": {false}, "pid3": {false}, "pid4": {false}},
			confirm: time.Millisecond,
			unsure:  []string{"pid1", "pid2", "pid3"},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 100, r1, r2, r3, r4)
				expectSessionIDsOldest(storage, 3, 100, r4)
				expectEnd(storage, r4)
			},
			runs: []run{{err: "error checking if 3 sessions still exist: connection refused"}, {ended: 1}},
		},
		{
			name:     "ShouldResumeAfterHittingRowCap",
			pageSize: 2,
			maxRows:  2,
			found:    map[string][]bool{"pid1": {true}, "pid2": {true}, "pid3": {false}, "pid4": {true}},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 2, r1, r2)
				expectSessionIDsOldest(storage, 2, 2, r3, r4)
				expectEnd(storage, r3)
			},
			runs: []run{{}, {ended: 1}},
		},
		{
			name:     "ShouldEndSkippedSessionOnTheNextSweep",
			pageSize: 2,
			found:    map[string][]bool{"pid1": {true}, "pid2": {true}},
			errs:     map[string]error{"pid3": refused},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 2, r1, r2).Times(2)
				expectSessionIDsOldest(storage, 2, 2, r3).Times(2)
				expectEnd(storage, r3)
			},
			between: func(lookup *testSessionIDLookup) {
				delete(lookup.errs, "pid3")
				lookup.found["pid3"] = []bool{false}
			},
			runs: []run{{err: "error checking if 1 sessions still exist: connection refused"}, {ended: 1}},
		},
		{
			name:     "ShouldFinishSweepAtLatestWhenItStarted",
			pageSize: 2,
			maxRows:  2,
			found:    map[string][]bool{"pid1": {true}, "pid2": {true}},
			setup: func(storage *mocks.MockStorage) {
				storage.EXPECT().LoadOAuth2SessionIDLatest(gomock.Any()).Return(2, nil)
				storage.EXPECT().LoadOAuth2SessionIDLatest(gomock.Any()).Return(3, nil)
				expectSessionIDsOldest(storage, 0, 2, r1, r2).Times(2)
			},
			runs: []run{{}, {}},
		},
		{
			name: "ShouldPropagateLatestError",
			setup: func(storage *mocks.MockStorage) {
				storage.EXPECT().LoadOAuth2SessionIDLatest(gomock.Any()).Return(0, refused)
			},
			runs: []run{{err: "connection refused"}},
		},
		{
			name: "ShouldDoNothingWithoutMappings",
			setup: func(storage *mocks.MockStorage) {
				storage.EXPECT().LoadOAuth2SessionIDLatest(gomock.Any()).Return(0, nil)
			},
			runs: []run{{}},
		},
		{
			name:  "ShouldResetCursorAfterReachingEnd",
			found: map[string][]bool{"pid1": {true}},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 100, r1).Times(2)
			},
			runs: []run{{}, {}},
		},
		{
			name:    "ShouldNotEndSessionWhichReappears",
			confirm: time.Millisecond,
			found:   map[string][]bool{"pid1": {false, true}},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 100, r1)
			},
			runs:    []run{{}},
			lookups: 2,
		},
		{
			name:  "ShouldEndEachSessionOnce",
			found: map[string][]bool{"pid1": {false}},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 100, r1, r1b)
				storage.EXPECT().EndOAuth2Session(gomock.Any(), r1.Issuer, r1.PublicID, gomock.Any()).Return([]model.OAuth2SessionEnded{{SessionID: r1.SessionID.String()}, {SessionID: r1b.SessionID.String()}}, nil)
				storage.EXPECT().RevokeOAuth2RefreshTokenSessionsBySessionID(gomock.Any(), r1.SessionID.String()).Return(nil)
				storage.EXPECT().RevokeOAuth2RefreshTokenSessionsBySessionID(gomock.Any(), r1b.SessionID.String()).Return(nil)
			},
			runs:    []run{{ended: 2}},
			lookups: 2,
		},
		{
			name:  "ShouldContinuePastStorageErrors",
			found: map[string][]bool{"pid1": {false}, "pid2": {false}, "pid3": {false}},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 100, r1, r2, r3)
				storage.EXPECT().EndOAuth2Session(gomock.Any(), r1.Issuer, r1.PublicID, gomock.Any()).Return(nil, errors.New("end failed"))
				storage.EXPECT().EndOAuth2Session(gomock.Any(), r2.Issuer, r2.PublicID, gomock.Any()).Return([]model.OAuth2SessionEnded{{SessionID: r2.SessionID.String()}}, nil)
				storage.EXPECT().RevokeOAuth2RefreshTokenSessionsBySessionID(gomock.Any(), r2.SessionID.String()).Return(errors.New("revoke failed"))
				expectEnd(storage, r3)
			},
			runs: []run{{ended: 2, err: "end failed\nrevoke failed"}},
		},
		{
			name:      "ShouldStopWaitingWhenCancelled",
			confirm:   time.Hour,
			cancelled: true,
			found:     map[string][]bool{"pid1": {false}},
			setup: func(storage *mocks.MockStorage) {
				expectSessionIDsOldest(storage, 0, 100, r1)
			},
			runs: []run{{err: "context canceled"}},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			storage := mocks.NewMockStorage(ctrl)

			if tc.setup != nil {
				tc.setup(storage)
			}

			storage.EXPECT().LoadOAuth2SessionIDLatest(gomock.Any()).Return(cmp.Or(tc.latest, 1000), nil).AnyTimes()

			lookup := &testSessionIDLookup{found: map[string][]bool{}, errs: map[string]error{}, calls: map[string]int{}, unsure: tc.unsure}

			for pid, found := range tc.found {
				lookup.found[pid] = found
			}

			for pid, err := range tc.errs {
				lookup.errs[pid] = err
			}

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			if tc.cancelled {
				cancel()
			}

			pageSize, maxRows := tc.pageSize, tc.maxRows

			if pageSize == 0 {
				pageSize = 100
			}

			if maxRows == 0 {
				maxRows = 1000
			}

			collector := oidc.NewSessionIDCollector(nil, storage, lookup, clock.NewFixed(testSessionIDCollectorNow), tc.confirm)

			for i, expected := range tc.runs {
				if i != 0 && tc.between != nil {
					tc.between(lookup)
				}

				ended, err := collector.Collect(ctx, pageSize, maxRows)

				assert.Equal(t, expected.ended, ended)

				if expected.err == "" {
					assert.NoError(t, err)
				} else {
					assert.EqualError(t, err, expected.err)
				}
			}

			if tc.lookups != 0 {
				assert.Equal(t, tc.lookups, lookup.calls["pid1"])
			}
		})
	}
}

func TestSessionIDCollectorShouldLogoutTheClientsOfAnExpiredSession(t *testing.T) {
	ctx := context.Background()

	var (
		mu       sync.Mutex
		received []string
	)

	rp := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		received = append(received, r.PostFormValue("logout_token"))

		rw.WriteHeader(http.StatusOK)
	}))

	t.Cleanup(rp.Close)

	store, err := storage.NewSQLiteProvider(&schema.Configuration{
		Storage: schema.Storage{
			EncryptionKey: "authelia-test-key-not-a-secret-authelia-test-key-not-a-secret",
			Local:         &schema.StorageLocal{Path: filepath.Join(t.TempDir(), "db.sqlite3")},
		},
	})

	require.NoError(t, err)
	require.NoError(t, store.StartupCheck())

	const issuerURL = "https://auth.example.com"

	identifier, err := model.NewUserOpaqueIdentifier("openid", "", "john")
	require.NoError(t, err)
	require.NoError(t, store.SaveUserOpaqueIdentifier(ctx, *identifier))

	sids := map[string]string{}

	for _, pid := range []string{"expired", "live"} {
		record, err := store.GetOrCreateOAuth2SessionID(ctx, "example.com", "", pid)
		require.NoError(t, err)

		sids[pid] = record.SessionID.String()

		require.NoError(t, store.SaveOAuth2SessionIDClient(ctx, "example.com", issuerURL, pid, sids[pid], "notified", "subject-"+pid))

		for _, mode := range []oauthelia2.RefreshTokenMode{oauthelia2.RefreshTokenModeOnline, oauthelia2.RefreshTokenModeOffline} {
			session := oidc.NewSession()
			session.Subject = identifier.Identifier.String()
			session.ChallengeID = model.MustNullUUID(model.NewRandomNullUUID())
			session.SetSessionID(sids[pid])
			session.SetRefreshTokenMode(mode)

			saved, err := model.NewOAuth2SessionFromRequest(fmt.Sprintf("%s-%s", pid, mode), &oauthelia2.Request{ID: uuid.NewString(), Client: &oidc.RegisteredClient{ID: "notified"}, Session: session})
			require.NoError(t, err)
			require.NoError(t, store.SaveOAuth2Session(ctx, storage.OAuth2SessionTypeRefreshToken, *saved))
		}
	}

	lookup := &testSessionIDLookup{found: map[string][]bool{"expired": {false}, "live": {true}}, errs: map[string]error{}, calls: map[string]int{}}

	ended, err := oidc.NewSessionIDCollector(nil, store, lookup, clock.New(), time.Millisecond).Collect(ctx, 100, 1000)
	require.NoError(t, err)
	assert.Equal(t, 1, ended)

	provider := newTestBackChannelLogoutProvider(t, schema.IdentityProvidersOpenIDConnectClient{ID: "notified", BackChannelLogoutURI: rp.URL})

	_, err = oidc.NewLogoutTaskCollector(store, clock.New(), oidc.NewBackChannelLogoutDeliverer(provider, oidc.DetachedContextProviders{Clock: clock.New()})).Collect(ctx, 100)
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()

	require.Len(t, received, 1)

	claims := jwt.MapClaims{}

	_, _, err = jwt.NewParser().ParseUnverified(received[0], claims)
	require.NoError(t, err)

	assert.Equal(t, issuerURL, claims[oidc.ClaimIssuer])
	assert.Equal(t, sids["expired"], claims[oidc.ClaimSessionID])
	assert.Equal(t, "subject-expired", claims[oidc.ClaimSubject])

	for signature, revoked := range map[string]bool{"expired-online": true, "expired-offline": false, "live-online": false, "live-offline": false} {
		session, err := store.LoadOAuth2Session(ctx, storage.OAuth2SessionTypeRefreshToken, signature)
		require.NoError(t, err)
		assert.Equal(t, revoked, session.Revoked, signature)
	}
}

func TestSessionIDCollectorFrequency(t *testing.T) {
	collector := oidc.NewSessionIDCollector(nil, nil, nil, clock.New(), 0)

	assert.Equal(t, 5*time.Minute, collector.GarbageCollectionFrequency(context.Background()))
}

func expectSessionIDsOldest(storage *mocks.MockStorage, after, limit int, records ...model.OAuth2SessionID) *gomock.Call {
	return storage.EXPECT().LoadOAuth2SessionIDsOldest(gomock.Any(), after, limit).Return(records, nil)
}

func expectEnd(storage *mocks.MockStorage, record model.OAuth2SessionID) {
	storage.EXPECT().EndOAuth2Session(gomock.Any(), record.Issuer, record.PublicID, gomock.Cond(func(schedule model.OAuth2SessionLogoutTaskSchedule) bool {
		return schedule.BackChannel != nil && schedule.BackChannel.NextAttemptAt.Equal(schedule.CreatedAt) && schedule.BackChannel.ExpiresAt.Equal(schedule.CreatedAt.Add(oidc.LogoutBackChannelLifespan))
	})).Return([]model.OAuth2SessionEnded{{SessionID: record.SessionID.String()}}, nil)
	storage.EXPECT().RevokeOAuth2RefreshTokenSessionsBySessionID(gomock.Any(), record.SessionID.String()).Return(nil)
}

var testSessionIDCollectorNow = time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

type testSessionIDLookup struct {
	found map[string][]bool
	errs  map[string]error
	calls map[string]int

	// unsure is the sessions which can only be looked up once.
	unsure []string
}

func (m *testSessionIDLookup) GetByPublicID(_ context.Context, _, pid string) (found bool, err error) {
	if err, ok := m.errs[pid]; ok {
		return false, err
	}

	if m.calls[pid] != 0 && slices.Contains(m.unsure, pid) {
		return false, errors.New("connection refused")
	}

	sequence := m.found[pid]
	if len(sequence) == 0 {
		return false, nil
	}

	found = sequence[min(m.calls[pid], len(sequence)-1)]
	m.calls[pid]++

	return found, nil
}
