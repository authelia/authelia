// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/model"
)

func TestSQLProviderOAuth2SessionID(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	t.Run("ShouldBeIdempotent", func(t *testing.T) {
		first, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "", "public-id")
		require.NoError(t, err)
		require.NotNil(t, first)

		second, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "", "public-id")
		require.NoError(t, err)
		require.NotNil(t, second)

		assert.Equal(t, first.SessionID, second.SessionID)
		assert.Equal(t, uuid.Version(4), first.SessionID.Version())
	})

	t.Run("ShouldSeparateSectors", func(t *testing.T) {
		a, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "https://a.example.com", "sector-public-id")
		require.NoError(t, err)

		b, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "https://b.example.com", "sector-public-id")
		require.NoError(t, err)

		assert.NotEqual(t, a.SessionID, b.SessionID)
	})

	t.Run("ShouldRoundTripBySessionID", func(t *testing.T) {
		created, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "", "roundtrip-public-id")
		require.NoError(t, err)

		loaded, err := provider.LoadOAuth2SessionIDBySessionID(ctx, "issuer", created.SessionID.String())
		require.NoError(t, err)
		require.NotNil(t, loaded)

		assert.Equal(t, "roundtrip-public-id", loaded.PublicID)
	})

	t.Run("ShouldReturnNilWhenAbsent", func(t *testing.T) {
		loaded, err := provider.LoadOAuth2SessionIDBySessionID(ctx, "issuer", uuid.Must(uuid.NewRandom()).String())

		assert.NoError(t, err)
		assert.Nil(t, loaded)
	})

	t.Run("ShouldSeparateIssuers", func(t *testing.T) {
		a, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer-a", "", "shared-public-id")
		require.NoError(t, err)

		loaded, err := provider.LoadOAuth2SessionIDBySessionID(ctx, "issuer-b", a.SessionID.String())

		assert.NoError(t, err)
		assert.Nil(t, loaded)
	})

	t.Run("ShouldEndEverySectorByPublicID", func(t *testing.T) {
		a, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "https://a.example.com", "end-public-id")
		require.NoError(t, err)

		b, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "https://b.example.com", "end-public-id")
		require.NoError(t, err)

		unrelated, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "https://a.example.com", "end-unrelated-public-id")
		require.NoError(t, err)

		ended, err := provider.EndOAuth2Session(ctx, "issuer", "end-public-id", testLogoutSchedule())
		require.NoError(t, err)
		assert.Equal(t, []model.OAuth2SessionEnded{
			{SessionID: a.SessionID.String(), ClientIDs: []string{}},
			{SessionID: b.SessionID.String(), ClientIDs: []string{}},
		}, ended)

		for _, record := range []*model.OAuth2SessionID{a, b} {
			loaded, err := provider.LoadOAuth2SessionIDBySessionID(ctx, "issuer", record.SessionID.String())
			require.NoError(t, err)
			assert.Nil(t, loaded)

			isEnded, err := provider.IsOAuth2SessionEnded(ctx, record.SessionID.String())
			require.NoError(t, err)
			assert.True(t, isEnded)
		}

		loaded, err := provider.LoadOAuth2SessionIDBySessionID(ctx, "issuer", unrelated.SessionID.String())
		require.NoError(t, err)
		assert.NotNil(t, loaded)

		isEnded, err := provider.IsOAuth2SessionEnded(ctx, unrelated.SessionID.String())
		require.NoError(t, err)
		assert.False(t, isEnded)

		ended, err = provider.EndOAuth2Session(ctx, "issuer", "end-public-id", testLogoutSchedule())
		require.NoError(t, err)
		assert.Empty(t, ended)
	})

	t.Run("ShouldEndOnlyMatchingIssuer", func(t *testing.T) {
		created, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer-end-single", "", "end-single-public-id")
		require.NoError(t, err)

		ended, err := provider.EndOAuth2Session(ctx, "issuer-end-single-other", "end-single-public-id", testLogoutSchedule())
		require.NoError(t, err)
		assert.Empty(t, ended)

		loaded, err := provider.LoadOAuth2SessionIDBySessionID(ctx, "issuer-end-single", created.SessionID.String())
		require.NoError(t, err)
		assert.NotNil(t, loaded)
	})

	t.Run("ShouldPageOldestByAfterAndLimit", func(t *testing.T) {
		paging := newTestSQLiteProvider(t)
		require.NoError(t, paging.StartupCheck())

		first, err := paging.GetOrCreateOAuth2SessionID(ctx, "issuer-paging", "", "paging-public-id-1")
		require.NoError(t, err)

		_, err = paging.GetOrCreateOAuth2SessionID(ctx, "issuer-paging", "", "paging-public-id-2")
		require.NoError(t, err)

		_, err = paging.GetOrCreateOAuth2SessionID(ctx, "issuer-paging", "", "paging-public-id-3")
		require.NoError(t, err)

		firstLoaded, err := paging.LoadOAuth2SessionIDBySessionID(ctx, "issuer-paging", first.SessionID.String())
		require.NoError(t, err)
		require.NotNil(t, firstLoaded)

		page, err := paging.LoadOAuth2SessionIDsOldest(ctx, 0, 1)
		require.NoError(t, err)
		require.Len(t, page, 1)
		assert.Equal(t, firstLoaded.ID, page[0].ID)
		assert.Equal(t, "paging-public-id-1", page[0].PublicID)

		next, err := paging.LoadOAuth2SessionIDsOldest(ctx, page[0].ID, 1)
		require.NoError(t, err)
		require.Len(t, next, 1)
		assert.NotEqual(t, page[0].ID, next[0].ID)
		assert.Equal(t, "paging-public-id-2", next[0].PublicID)
	})

	t.Run("ShouldLoadLatest", func(t *testing.T) {
		latest := newTestSQLiteProvider(t)
		require.NoError(t, latest.StartupCheck())

		id, err := latest.LoadOAuth2SessionIDLatest(ctx)
		require.NoError(t, err)
		assert.Equal(t, 0, id)

		_, err = latest.GetOrCreateOAuth2SessionID(ctx, "issuer-latest", "", "latest-public-id-1")
		require.NoError(t, err)

		created, err := latest.GetOrCreateOAuth2SessionID(ctx, "issuer-latest", "", "latest-public-id-2")
		require.NoError(t, err)

		loaded, err := latest.LoadOAuth2SessionIDBySessionID(ctx, "issuer-latest", created.SessionID.String())
		require.NoError(t, err)
		require.NotNil(t, loaded)

		id, err = latest.LoadOAuth2SessionIDLatest(ctx)
		require.NoError(t, err)
		assert.Equal(t, loaded.ID, id)
	})
}

func TestSQLProviderOAuth2SessionIDClient(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	participants := func(t *testing.T, publicID string) (count int) {
		t.Helper()

		require.NoError(t, provider.db.GetContext(ctx, &count, "SELECT COUNT(id) FROM oauth2_session_id_client WHERE public_id = ?", publicID))

		return count
	}

	backChannel := func() model.OAuth2SessionLogoutTaskSchedule {
		schedule := testLogoutSchedule()
		schedule.BackChannel = &model.OAuth2SessionLogoutTaskScheduleBackChannel{NextAttemptAt: schedule.CreatedAt.Add(time.Minute), ExpiresAt: schedule.CreatedAt.Add(24 * time.Hour)}

		return schedule
	}

	t.Run("ShouldCreateABackChannelTaskForEachClientOnce", func(t *testing.T) {
		a, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "https://a.example.com", "clients-public-id")
		require.NoError(t, err)

		b, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "https://b.example.com", "clients-public-id")
		require.NoError(t, err)

		require.NoError(t, provider.SaveOAuth2SessionIDClient(ctx, "issuer", "https://auth.example.com", "clients-public-id", a.SessionID.String(), "client-a", "subject-a"))
		require.NoError(t, provider.SaveOAuth2SessionIDClient(ctx, "issuer", "https://auth.example.com", "clients-public-id", a.SessionID.String(), "client-b", "subject-a"))
		require.NoError(t, provider.SaveOAuth2SessionIDClient(ctx, "issuer", "https://auth.example.com", "clients-public-id", a.SessionID.String(), "client-a", "subject-a"))
		require.NoError(t, provider.SaveOAuth2SessionIDClient(ctx, "issuer", "https://other.example.com", "clients-public-id", b.SessionID.String(), "client-c", ""))

		assert.Equal(t, 3, participants(t, "clients-public-id"))

		schedule := backChannel()

		ended, err := provider.EndOAuth2Session(ctx, "issuer", "clients-public-id", schedule)
		require.NoError(t, err)
		assert.Equal(t, []model.OAuth2SessionEnded{
			{SessionID: a.SessionID.String(), ClientIDs: []string{"client-a", "client-b"}},
			{SessionID: b.SessionID.String(), ClientIDs: []string{"client-c"}},
		}, ended)

		assert.Equal(t, 0, participants(t, "clients-public-id"))

		tasks, err := provider.LoadOAuth2SessionLogoutTasksBySessionID(ctx, a.SessionID.String(), model.OAuth2SessionLogoutTaskKindBackChannel)
		require.NoError(t, err)
		require.Len(t, tasks, 2)

		for i, clientID := range []string{"client-a", "client-b"} {
			assert.Equal(t, clientID, tasks[i].ClientID)
			assert.Equal(t, "subject-a", tasks[i].Subject)
			assert.Equal(t, "https://auth.example.com", tasks[i].IssuerURL)
			assert.Equal(t, 0, tasks[i].Attempts)
			assert.True(t, schedule.BackChannel.NextAttemptAt.Equal(tasks[i].NextAttemptAt))
			assert.True(t, schedule.BackChannel.ExpiresAt.Equal(tasks[i].ExpiresAt))
		}

		tasks, err = provider.LoadOAuth2SessionLogoutTasksBySessionID(ctx, b.SessionID.String(), model.OAuth2SessionLogoutTaskKindBackChannel)
		require.NoError(t, err)
		require.Len(t, tasks, 1)
		assert.Equal(t, "client-c", tasks[0].ClientID)
		assert.Equal(t, "", tasks[0].Subject)
		assert.Equal(t, "https://other.example.com", tasks[0].IssuerURL)

		tasks, err = provider.LoadOAuth2SessionLogoutTasksBySessionID(ctx, b.SessionID.String(), model.OAuth2SessionLogoutTaskKindRevoke)
		require.NoError(t, err)
		require.Len(t, tasks, 1)
	})

	t.Run("ShouldNotCreateBackChannelTasksWithoutASchedule", func(t *testing.T) {
		record, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "", "expired-public-id")
		require.NoError(t, err)

		require.NoError(t, provider.SaveOAuth2SessionIDClient(ctx, "issuer", "https://auth.example.com", "expired-public-id", record.SessionID.String(), "client-a", "subject"))

		_, err = provider.EndOAuth2Session(ctx, "issuer", "expired-public-id", testLogoutSchedule())
		require.NoError(t, err)

		tasks, err := provider.LoadOAuth2SessionLogoutTasksBySessionID(ctx, record.SessionID.String(), model.OAuth2SessionLogoutTaskKindBackChannel)
		require.NoError(t, err)
		assert.Empty(t, tasks)
		assert.Equal(t, 0, participants(t, "expired-public-id"))
	})

	t.Run("ShouldNotRecordAClientOfAnEndedSession", func(t *testing.T) {
		record, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "", "ended-public-id")
		require.NoError(t, err)

		_, err = provider.EndOAuth2Session(ctx, "issuer", "ended-public-id", backChannel())
		require.NoError(t, err)

		assert.ErrorIs(t, provider.SaveOAuth2SessionIDClient(ctx, "issuer", "https://auth.example.com", "ended-public-id", record.SessionID.String(), "client-a", "subject"), ErrOAuth2SessionEnded)
		assert.ErrorIs(t, provider.SaveOAuth2SessionIDClient(ctx, "other-issuer", "https://auth.example.com", "ended-public-id", uuid.NewString(), "client-a", "subject"), ErrOAuth2SessionEnded)
		assert.Equal(t, 0, participants(t, "ended-public-id"))
	})

	t.Run("ShouldEndOnlyTheClientsOfTheEndedSession", func(t *testing.T) {
		record, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "", "logout-public-id")
		require.NoError(t, err)

		other, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "", "other-public-id")
		require.NoError(t, err)

		require.NoError(t, provider.SaveOAuth2SessionIDClient(ctx, "issuer", "https://auth.example.com", "logout-public-id", record.SessionID.String(), "client-a", "subject"))
		require.NoError(t, provider.SaveOAuth2SessionIDClient(ctx, "issuer", "https://auth.example.com", "other-public-id", other.SessionID.String(), "client-a", "subject"))

		_, err = provider.EndOAuth2Session(ctx, "issuer", "logout-public-id", backChannel())
		require.NoError(t, err)

		assert.Equal(t, 0, participants(t, "logout-public-id"))
		assert.Equal(t, 1, participants(t, "other-public-id"))

		tasks, err := provider.LoadOAuth2SessionLogoutTasksBySessionID(ctx, other.SessionID.String(), model.OAuth2SessionLogoutTaskKindBackChannel)
		require.NoError(t, err)
		assert.Empty(t, tasks)
	})
}

func TestSQLProviderOAuth2SessionsShouldPersistSessionID(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	sid := model.NewNullString(uuid.Must(uuid.NewRandom()).String())

	for _, sessionType := range []OAuth2SessionType{
		OAuth2SessionTypeAccessToken,
		OAuth2SessionTypeAuthorizeCode,
		OAuth2SessionTypeOpenIDConnect,
		OAuth2SessionTypePKCEChallenge,
		OAuth2SessionTypeRefreshToken,
	} {
		t.Run(sessionType.String(), func(t *testing.T) {
			signature := "sig-" + sessionType.String()

			require.NoError(t, provider.SaveOAuth2Session(ctx, sessionType, model.OAuth2Session{
				ChallengeID: model.MustNullUUID(model.NewRandomNullUUID()),
				Subject:     model.NewNullString("john"),
				RequestID:   "req-" + sessionType.String(),
				ClientID:    "client-id",
				SessionID:   sid,
				Signature:   signature,
				Active:      true,
				Session:     []byte(`{}`),
			}))

			session, err := provider.LoadOAuth2Session(ctx, sessionType, signature)
			require.NoError(t, err)

			assert.Equal(t, "client-id", session.ClientID)
			assert.Equal(t, sid, session.SessionID)
		})
	}

	t.Run("ShouldPersistAbsentSessionID", func(t *testing.T) {
		require.NoError(t, provider.SaveOAuth2Session(ctx, OAuth2SessionTypeAccessToken, model.OAuth2Session{
			RequestID: "req-no-sid",
			ClientID:  "client-id",
			Signature: "sig-no-sid",
			Active:    true,
			Session:   []byte(`{}`),
		}))

		session, err := provider.LoadOAuth2Session(ctx, OAuth2SessionTypeAccessToken, "sig-no-sid")
		require.NoError(t, err)

		assert.False(t, session.SessionID.Valid)
	})

	t.Run("DeviceCode", func(t *testing.T) {
		device := &model.OAuth2DeviceCodeSession{
			RequestID:         "req-device",
			ClientID:          "client-id",
			Signature:         "sig-device",
			UserCodeSignature: "sig-user-code",
			Active:            true,
			Session:           []byte(`{}`),
		}

		require.NoError(t, provider.SaveOAuth2DeviceCodeSession(ctx, device))

		loaded, err := provider.LoadOAuth2DeviceCodeSession(ctx, "sig-device")
		require.NoError(t, err)

		assert.Equal(t, "client-id", loaded.ClientID)
		assert.False(t, loaded.SessionID.Valid, "the session identifier is not known until the End-User authorizes the device")

		loaded.SessionID = sid

		require.NoError(t, provider.UpdateOAuth2DeviceCodeSessionData(ctx, loaded))

		loaded, err = provider.LoadOAuth2DeviceCodeSession(ctx, "sig-device")
		require.NoError(t, err)

		assert.Equal(t, sid, loaded.SessionID)

		loaded.SessionID = model.NewNullString("")

		require.NoError(t, provider.UpdateOAuth2DeviceCodeSession(ctx, loaded))

		loaded, err = provider.LoadOAuth2DeviceCodeSession(ctx, "sig-device")
		require.NoError(t, err)

		assert.False(t, loaded.SessionID.Valid)
	})

	t.Run("PushedAuthorization", func(t *testing.T) {
		require.NoError(t, provider.SaveOAuth2PushedAuthorizationSession(ctx, model.OAuth2PushedAuthorizationSession{
			RequestID: "req-par",
			ClientID:  "client-id",
			SessionID: sid,
			Signature: "sig-par",
			Session:   []byte(`{}`),
		}))

		par, err := provider.LoadOAuth2PushedAuthorizationSession(ctx, "sig-par")
		require.NoError(t, err)

		assert.Equal(t, "client-id", par.ClientID)
		assert.Equal(t, sid, par.SessionID)

		par.SessionID = model.NewNullString("")

		require.NoError(t, provider.UpdateOAuth2PushedAuthorizationSession(ctx, *par))

		par, err = provider.LoadOAuth2PushedAuthorizationSession(ctx, "sig-par")
		require.NoError(t, err)

		assert.False(t, par.SessionID.Valid)
	})

	t.Run("ShouldPersistTheSessionIDOnDeviceCodeDecision", func(t *testing.T) {
		sid := uuid.Must(uuid.NewRandom()).String()

		challenge := uuid.NullUUID{UUID: uuid.Must(uuid.NewRandom()), Valid: true}

		device := &model.OAuth2DeviceCodeSession{
			Signature:         "sig-device-decide",
			RequestID:         "req-device-decide",
			ClientID:          "client",
			UserCodeSignature: "sig-user-device-decide",
			Status:            model.OAuth2DeviceCodeStatusNew,
			Active:            true,
			Session:           []byte(`{}`),
		}

		require.NoError(t, provider.SaveOAuth2DeviceCodeSession(ctx, device))

		claimed := *device
		claimed.ChallengeID, claimed.Status = challenge, model.OAuth2DeviceCodeStatusClaimed

		require.NoError(t, provider.ClaimOAuth2DeviceCodeSession(ctx, &claimed))

		require.NoError(t, provider.DecideOAuth2DeviceCodeSession(ctx, &model.OAuth2DeviceCodeSession{
			Signature:   "sig-device-decide",
			ChallengeID: challenge,
			ClientID:    "client",
			SessionID:   model.NewNullString(sid),
			Status:      int(oauthelia2.DeviceAuthorizeStatusApproved),
			Session:     []byte(`{}`),
		}))

		device, err := provider.LoadOAuth2DeviceCodeSession(ctx, "sig-device-decide")
		require.NoError(t, err)

		assert.Equal(t, model.NewNullString(sid), device.SessionID)
	})
}

func TestSQLProviderOAuth2Logout(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	save := func(t *testing.T, sessionType OAuth2SessionType, signature, clientID, subject, sid, mode string) {
		t.Helper()

		require.NoError(t, provider.SaveOAuth2Session(ctx, sessionType, model.OAuth2Session{
			ChallengeID:      model.MustNullUUID(model.NewRandomNullUUID()),
			RequestID:        "req-" + signature,
			ClientID:         clientID,
			SessionID:        model.NewNullString(sid),
			Signature:        signature,
			Subject:          model.NewNullString(subject),
			RefreshTokenMode: mode,
			Active:           true,
			Session:          []byte(`{}`),
		}))
	}

	revoked := func(t *testing.T, sessionType OAuth2SessionType, signature string) bool {
		t.Helper()

		session, err := provider.LoadOAuth2Session(ctx, sessionType, signature)
		if errors.Is(err, sql.ErrNoRows) {
			return true
		}

		require.NoError(t, err)

		return session.Revoked
	}

	t.Run("ShouldRevokeOnlyOnlineRefreshTokensBySessionID", func(t *testing.T) {
		sid, other := uuid.Must(uuid.NewRandom()).String(), uuid.Must(uuid.NewRandom()).String()

		save(t, OAuth2SessionTypeAccessToken, "sid-access", "client", "john", sid, "")
		save(t, OAuth2SessionTypeAuthorizeCode, "sid-code", "client", "john", sid, "")
		save(t, OAuth2SessionTypeOpenIDConnect, "sid-openid", "client", "john", sid, "")
		save(t, OAuth2SessionTypePKCEChallenge, "sid-pkce", "client", "john", sid, "")
		save(t, OAuth2SessionTypeRefreshToken, "sid-refresh", "client", "john", sid, "online")
		save(t, OAuth2SessionTypeRefreshToken, "sid-refresh-unrecorded", "client", "john", sid, "")
		save(t, OAuth2SessionTypeRefreshToken, "sid-refresh-offline", "client", "john", sid, "offline")
		save(t, OAuth2SessionTypeRefreshToken, "other-refresh", "client", "john", other, "online")

		require.NoError(t, provider.RevokeOAuth2RefreshTokenSessionsBySessionID(ctx, sid))

		assert.False(t, revoked(t, OAuth2SessionTypeAccessToken, "sid-access"))
		assert.False(t, revoked(t, OAuth2SessionTypeAuthorizeCode, "sid-code"))
		assert.False(t, revoked(t, OAuth2SessionTypeOpenIDConnect, "sid-openid"))
		assert.False(t, revoked(t, OAuth2SessionTypePKCEChallenge, "sid-pkce"))
		assert.True(t, revoked(t, OAuth2SessionTypeRefreshToken, "sid-refresh"))
		assert.True(t, revoked(t, OAuth2SessionTypeRefreshToken, "sid-refresh-unrecorded"))
		assert.False(t, revoked(t, OAuth2SessionTypeRefreshToken, "sid-refresh-offline"))
		assert.False(t, revoked(t, OAuth2SessionTypeRefreshToken, "other-refresh"))

		require.NoError(t, provider.RevokeOAuth2RefreshTokenSessionsBySessionID(ctx, sid))
	})

	t.Run("ShouldNotConsumeRefreshTokensRevokedBySessionID", func(t *testing.T) {
		sid := uuid.Must(uuid.NewRandom()).String()

		save(t, OAuth2SessionTypeRefreshToken, "consume-refresh", "client", "john", sid, "online")

		require.NoError(t, provider.RevokeOAuth2RefreshTokenSessionsBySessionID(ctx, sid))

		assert.EqualError(t, provider.DeactivateOAuth2Session(ctx, OAuth2SessionTypeRefreshToken, "consume-refresh"), "error deactivating oauth2 refresh token session with signature 'consume-refresh': no rows affected")
		assert.EqualError(t, provider.UpdateOAuth2RefreshTokenSessionRequest(ctx, model.OAuth2Session{Signature: "consume-refresh", Session: []byte(`{}`)}), "error updating oauth2 refresh_token session with signature 'consume-refresh': no rows affected")
	})

	t.Run("ShouldRoundTripRefreshTokenMode", func(t *testing.T) {
		sid := uuid.Must(uuid.NewRandom()).String()

		save(t, OAuth2SessionTypeRefreshToken, "mode-refresh", "client", "john", sid, "offline")

		session, err := provider.LoadOAuth2Session(ctx, OAuth2SessionTypeRefreshToken, "mode-refresh")
		require.NoError(t, err)
		assert.Equal(t, "offline", session.RefreshTokenMode)

		require.NoError(t, provider.UpdateOAuth2RefreshTokenSessionRequest(ctx, model.OAuth2Session{Signature: "mode-refresh", RefreshTokenMode: "online", Session: []byte(`{}`)}))

		session, err = provider.LoadOAuth2Session(ctx, OAuth2SessionTypeRefreshToken, "mode-refresh")
		require.NoError(t, err)
		assert.Equal(t, "online", session.RefreshTokenMode)
	})

	t.Run("ShouldConsumeSessionsWhichAreNotRevoked", func(t *testing.T) {
		sid := uuid.Must(uuid.NewRandom()).String()

		save(t, OAuth2SessionTypeAuthorizeCode, "active-code", "client", "john", sid, "online")
		save(t, OAuth2SessionTypeRefreshToken, "active-refresh", "client", "john", sid, "online")

		require.NoError(t, provider.UpdateOAuth2RefreshTokenSessionRequest(ctx, model.OAuth2Session{Signature: "active-refresh", Session: []byte(`{}`)}))
		require.NoError(t, provider.DeactivateOAuth2Session(ctx, OAuth2SessionTypeAuthorizeCode, "active-code"))
		require.NoError(t, provider.DeactivateOAuth2Session(ctx, OAuth2SessionTypeRefreshToken, "active-refresh"))
	})
}

func TestSQLProviderOAuth2LogoutEndedSession(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	save := func(t *testing.T, sessionType OAuth2SessionType, signature, sid string) {
		t.Helper()

		require.NoError(t, provider.SaveOAuth2Session(ctx, sessionType, model.OAuth2Session{
			ChallengeID: model.MustNullUUID(model.NewRandomNullUUID()),
			RequestID:   "req-" + signature,
			ClientID:    "client",
			SessionID:   model.NewNullString(sid),
			Signature:   signature,
			Subject:     model.NewNullString("john"),
			Active:      true,
			Session:     []byte(`{}`),
		}))
	}

	saveDevice := func(t *testing.T, signature, sid string) {
		t.Helper()

		require.NoError(t, provider.SaveOAuth2DeviceCodeSession(ctx, &model.OAuth2DeviceCodeSession{
			Signature:         signature,
			RequestID:         "req-" + signature,
			ClientID:          "client",
			UserCodeSignature: "user-" + signature,
			SessionID:         model.NewNullString(sid),
			Active:            true,
			Session:           []byte(`{}`),
		}))
	}

	ended := uuid.Must(uuid.NewRandom()).String()
	live := uuid.Must(uuid.NewRandom()).String()

	require.NoError(t, provider.SaveOAuth2SessionLogoutTask(ctx, testLogoutSchedule().RevokeTask(ended)))

	testCases := []struct {
		name        string
		sessionType OAuth2SessionType
		sid         string
		expected    string
	}{
		{"ShouldNotConsumeAuthorizeCodeOfEndedSession", OAuth2SessionTypeAuthorizeCode, ended, "error deactivating oauth2 authorization code session with signature 'ShouldNotConsumeAuthorizeCodeOfEndedSession': no rows affected"},
		{"ShouldNotConsumeDeviceCodeOfEndedSession", OAuth2SessionTypeDeviceAuthorizeCode, ended, "error deactivating oauth2 device code session with signature 'ShouldNotConsumeDeviceCodeOfEndedSession': no rows affected"},
		{"ShouldConsumeAuthorizeCodeOfLiveSession", OAuth2SessionTypeAuthorizeCode, live, ""},
		{"ShouldConsumeDeviceCodeOfLiveSession", OAuth2SessionTypeDeviceAuthorizeCode, live, ""},
		{"ShouldConsumeAuthorizeCodeWithoutSession", OAuth2SessionTypeAuthorizeCode, "", ""},
		{"ShouldConsumeDeviceCodeWithoutSession", OAuth2SessionTypeDeviceAuthorizeCode, "", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.sessionType == OAuth2SessionTypeDeviceAuthorizeCode {
				saveDevice(t, tc.name, tc.sid)
			} else {
				save(t, tc.sessionType, tc.name, tc.sid)
			}

			err := provider.DeactivateOAuth2Session(ctx, tc.sessionType, tc.name)

			if tc.expected == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.expected)
			}
		})
	}

	t.Run("ShouldReadEndedWithinTransaction", func(t *testing.T) {
		tx, err := provider.BeginTX(ctx)
		require.NoError(t, err)

		value, err := provider.IsOAuth2SessionEnded(tx, ended)
		require.NoError(t, err)
		assert.True(t, value)

		value, err = provider.IsOAuth2SessionEnded(tx, live)
		require.NoError(t, err)
		assert.False(t, value)

		require.NoError(t, provider.Rollback(tx))
	})

	t.Run("ShouldNotConsumeCodesOfEndedSessionWithinTransaction", func(t *testing.T) {
		save(t, OAuth2SessionTypeAuthorizeCode, "tx-code-ended", ended)
		save(t, OAuth2SessionTypeAuthorizeCode, "tx-code-live", live)
		saveDevice(t, "tx-device-ended", ended)

		tx, err := provider.BeginTX(ctx)
		require.NoError(t, err)

		assert.EqualError(t, provider.DeactivateOAuth2Session(tx, OAuth2SessionTypeAuthorizeCode, "tx-code-ended"), "error deactivating oauth2 authorization code session with signature 'tx-code-ended': no rows affected")
		assert.EqualError(t, provider.DeactivateOAuth2Session(tx, OAuth2SessionTypeDeviceAuthorizeCode, "tx-device-ended"), "error deactivating oauth2 device code session with signature 'tx-device-ended': no rows affected")
		assert.NoError(t, provider.DeactivateOAuth2Session(tx, OAuth2SessionTypeAuthorizeCode, "tx-code-live"))

		require.NoError(t, provider.Commit(tx))
	})
}

func TestSQLProviderOAuth2SessionLogoutTask(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := context.Background()

	now := time.Now().Truncate(time.Second)
	sid := uuid.Must(uuid.NewRandom()).String()

	schedule := model.OAuth2SessionLogoutTaskSchedule{CreatedAt: now, NextAttemptAt: now.Add(time.Minute), ExpiresAt: now.Add(time.Hour)}

	require.NoError(t, provider.SaveOAuth2SessionLogoutTask(ctx, schedule.RevokeTask(sid)))
	require.NoError(t, provider.SaveOAuth2SessionLogoutTask(ctx, model.OAuth2SessionLogoutTaskSchedule{CreatedAt: now, NextAttemptAt: now, ExpiresAt: now}.RevokeTask(sid)))

	tasks, err := provider.LoadOAuth2SessionLogoutTasksDue(ctx, now, 10)
	require.NoError(t, err)
	assert.Empty(t, tasks)

	tasks, err = provider.LoadOAuth2SessionLogoutTasksDue(ctx, now.Add(time.Minute), 10)
	require.NoError(t, err)
	require.Len(t, tasks, 1)

	task := tasks[0]

	assert.Equal(t, model.OAuth2SessionLogoutTaskKindRevoke, task.Kind)
	assert.Equal(t, sid, task.SessionID)
	assert.Equal(t, 0, task.Attempts)
	assert.True(t, now.Add(time.Hour).Equal(task.ExpiresAt))

	claimed, err := provider.ClaimOAuth2SessionLogoutTask(ctx, task.ID, task.Attempts, now.Add(2*time.Minute))
	require.NoError(t, err)
	assert.True(t, claimed)

	claimed, err = provider.ClaimOAuth2SessionLogoutTask(ctx, task.ID, task.Attempts, now.Add(2*time.Minute))
	require.NoError(t, err)
	assert.False(t, claimed)

	rescheduled, err := provider.RescheduleOAuth2SessionLogoutTask(ctx, task.ID, task.Attempts, now.Add(time.Hour))
	require.NoError(t, err)
	assert.False(t, rescheduled)

	rescheduled, err = provider.RescheduleOAuth2SessionLogoutTask(ctx, task.ID, task.Attempts+1, now.Add(time.Hour))
	require.NoError(t, err)
	assert.True(t, rescheduled)

	tasks, err = provider.LoadOAuth2SessionLogoutTasksDue(ctx, now.Add(30*time.Minute), 10)
	require.NoError(t, err)
	assert.Empty(t, tasks)

	deleted, err := provider.DeleteOAuth2SessionLogoutTask(ctx, task.ID, task.Attempts)
	require.NoError(t, err)
	assert.False(t, deleted)

	deleted, err = provider.DeleteOAuth2SessionLogoutTask(ctx, task.ID, task.Attempts+1)
	require.NoError(t, err)
	assert.True(t, deleted)

	ended, err := provider.IsOAuth2SessionEnded(ctx, sid)
	require.NoError(t, err)
	assert.False(t, ended)
}

func testLogoutSchedule() model.OAuth2SessionLogoutTaskSchedule {
	now := time.Now()

	return model.OAuth2SessionLogoutTaskSchedule{CreatedAt: now, NextAttemptAt: now.Add(time.Minute), ExpiresAt: now.Add(time.Hour)}
}

func TestSQLProviderOAuth2SessionIDClientConcurrentWithEnd(t *testing.T) {
	testCases := []struct {
		name    string
		clients int
	}{
		{name: "ShouldNotLoseClientsWithEightRecorders", clients: 8},
		{name: "ShouldNotLoseClientsWithThirtyTwoRecorders", clients: 32},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestSQLiteProvider(t)
			require.NoError(t, provider.StartupCheck())

			testSQLProviderOAuth2SessionIDClientConcurrentWithEnd(t, &provider.SQLProvider, tc.clients)
		})
	}
}

func testSQLProviderOAuth2SessionIDClientConcurrentWithEnd(t *testing.T, provider *SQLProvider, clients int) {
	t.Helper()

	ctx := context.Background()

	publicID := uuid.NewString()

	record, err := provider.GetOrCreateOAuth2SessionID(ctx, "issuer", "", publicID)
	require.NoError(t, err)

	sid := record.SessionID.String()

	schedule := testLogoutSchedule()
	schedule.BackChannel = &model.OAuth2SessionLogoutTaskScheduleBackChannel{NextAttemptAt: schedule.CreatedAt.Add(time.Minute), ExpiresAt: schedule.CreatedAt.Add(24 * time.Hour)}

	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		recorded []string
		errs     []error
	)

	for i := range clients {
		wg.Go(func() {
			clientID := fmt.Sprintf("client-%d", i)

			switch err := provider.SaveOAuth2SessionIDClient(ctx, "issuer", "https://auth.example.com", publicID, sid, clientID, "subject"); {
			case err == nil:
				mu.Lock()

				recorded = append(recorded, clientID)
				mu.Unlock()
			case errors.Is(err, ErrOAuth2SessionEnded):
			default:
				mu.Lock()

				errs = append(errs, err)
				mu.Unlock()
			}
		})

		if i == clients/2 {
			wg.Go(func() {
				if _, err := provider.EndOAuth2Session(ctx, "issuer", publicID, schedule); err != nil {
					mu.Lock()

					errs = append(errs, err)
					mu.Unlock()
				}
			})
		}
	}

	wg.Wait()

	require.Empty(t, errs)

	tasks, err := provider.LoadOAuth2SessionLogoutTasksBySessionID(ctx, sid, model.OAuth2SessionLogoutTaskKindBackChannel)
	require.NoError(t, err)

	notified := make([]string, 0, len(tasks))

	for _, task := range tasks {
		notified = append(notified, task.ClientID)
	}

	assert.ElementsMatch(t, recorded, notified)

	var remaining int

	require.NoError(t, provider.db.GetContext(ctx, &remaining, provider.db.Rebind("SELECT COUNT(id) FROM oauth2_session_id_client WHERE public_id = ?"), publicID))
	assert.Equal(t, 0, remaining)
}
