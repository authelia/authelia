// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"bytes"
	"database/sql"
	"encoding/hex"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/model"
)

func testAppDevice(deviceID, username string) model.MobileCredential {
	return model.MobileCredential{
		CreatedAt:                 time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		DeviceID:                  deviceID,
		Username:                  username,
		BaseURL:                   "https://auth.example.com",
		Name:                      "Jane's iPhone",
		Model:                     "iPhone15,2",
		Platform:                  "ios",
		DeviceKey:                 []byte{1, 2, 3},
		DeviceReauthenticationKey: []byte{1, 2, 4},
		DevicePresenceKey:         []byte{1, 2, 5},
		DeviceTransportKey:        []byte{4, 5, 6},
		ServerPrivateKey:          bytes.Repeat([]byte{0x5a}, 32),
		ServerKeyID:               "kid-" + deviceID,
		KeyAlgorithm:              "ES256",
		AttestationFormat:         "apple-appattest",
		AttestationIdentity:       sql.NullString{String: "TEAM.bundle", Valid: true},
		AttestationDetail:         sql.NullString{String: "production", Valid: true},
		AttestationKeyID:          []byte{7, 8},
		PullIDCurrent:             []byte{9, 9, 9},
		PullIDPrevious:            []byte{8, 8, 8},
		NonceMode:                 "pictures",
	}
}

func testAppSigned(r model.MobileCredentialRegistration) model.MobileCredentialRegistration {
	r.KeyAlgorithm = sql.NullString{String: "ES256", Valid: true}
	r.ServerPrivateKey = bytes.Repeat([]byte{0x5a}, 32)
	r.ServerKeyID = sql.NullString{String: "kid-" + hex.EncodeToString(r.Code), Valid: true}
	r.RegistrationPrivateKey = bytes.Repeat([]byte{0x6b}, 32)
	r.RegistrationKeyID = sql.NullString{String: "rkid-" + hex.EncodeToString(r.Code), Valid: true}

	return r
}

func testAppChallenge(confirmationID, username string, binding []byte, expires time.Time) model.MobileCredentialChallenge {
	return model.MobileCredentialChallenge{
		CreatedAt:      time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		ExpiresAt:      expires,
		ConfirmationID: confirmationID,
		Username:       username,
		PortalBinding:  binding,
		Challenge:      "challenge",
		Number:         "0042",
		NonceLength:    4,
		NonceMode:      "number",
		State:          model.MobileCredentialChallengeStatePending,
	}
}

func TestStorageMobileCredentialShouldRoundTrip(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	device := testAppDevice("device-1", "john")

	require.NoError(t, provider.SaveMobileCredential(ctx, device))

	actual, err := provider.LoadMobileCredentialByDeviceID(ctx, "device-1")
	require.NoError(t, err)

	device.ID = actual.ID

	assert.True(t, device.CreatedAt.Equal(actual.CreatedAt))

	device.CreatedAt = actual.CreatedAt

	assert.Equal(t, device, *actual)
	assert.NotZero(t, actual.ID)

	byID, err := provider.LoadMobileCredentialByID(ctx, actual.ID)
	require.NoError(t, err)
	assert.Nil(t, byID.ServerPrivateKey)

	byID.ServerPrivateKey = actual.ServerPrivateKey

	assert.Equal(t, *actual, *byID)

	require.NoError(t, provider.SaveMobileCredential(ctx, testAppDevice("device-2", "john")))
	require.NoError(t, provider.SaveMobileCredential(ctx, testAppDevice("device-3", "jane")))

	devices, err := provider.LoadMobileCredentialsByUsername(ctx, "john")
	require.NoError(t, err)
	require.Len(t, devices, 2)
	assert.Equal(t, "device-1", devices[0].DeviceID)
	assert.Equal(t, "device-2", devices[1].DeviceID)

	_, err = provider.LoadMobileCredentialByDeviceID(ctx, "missing")
	assert.ErrorIs(t, err, sql.ErrNoRows)

	_, err = provider.LoadMobileCredentialByID(ctx, 9999)
	assert.ErrorIs(t, err, sql.ErrNoRows)
}

func TestStorageMobileCredentialShouldRoundTripNullables(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	device := testAppDevice("device-1", "john")
	device.AttestationFormat = "none"
	device.AttestationIdentity = sql.NullString{}
	device.AttestationDetail = sql.NullString{}
	device.AttestationKeyID = nil
	device.PullIDPrevious = nil
	device.DeviceKey = nil
	device.DeviceReauthenticationKey = nil

	require.NoError(t, provider.SaveMobileCredential(ctx, device))

	actual, err := provider.LoadMobileCredentialByDeviceID(ctx, "device-1")
	require.NoError(t, err)

	assert.Nil(t, actual.DeviceKey)
	assert.Nil(t, actual.DeviceReauthenticationKey)
	assert.Equal(t, []byte{1, 2, 5}, actual.DevicePresenceKey)
	assert.Equal(t, []string{"none"}, actual.ApprovalChecks())

	assert.False(t, actual.LastUsedAt.Valid)
	assert.False(t, actual.AttestationIdentity.Valid)
	assert.False(t, actual.AttestationDetail.Valid)
	assert.Empty(t, actual.AttestationKeyID)
	assert.Empty(t, actual.PullIDPrevious)
}

func TestStorageMobileCredentialShouldNotAllowDuplicateDeviceID(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SaveMobileCredential(ctx, testAppDevice("device-1", "john")))
	assert.Error(t, provider.SaveMobileCredential(ctx, testAppDevice("device-1", "jane")))
}

func TestShouldNotRotatePullIDWhenCurrentChanged(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SaveMobileCredential(ctx, testAppDevice("device-1", "john")))

	device, err := provider.LoadMobileCredentialByDeviceID(ctx, "device-1")
	require.NoError(t, err)

	updated, err := provider.UpdateMobileCredentialPullIDs(ctx, device.ID, []byte{1, 1, 1}, []byte{2, 2, 2}, []byte{9, 9, 9})
	require.NoError(t, err)
	assert.False(t, updated)

	actual, err := provider.LoadMobileCredentialByID(ctx, device.ID)
	require.NoError(t, err)
	assert.Equal(t, device.PullIDCurrent, actual.PullIDCurrent)
	assert.Equal(t, device.PullIDPrevious, actual.PullIDPrevious)

	updated, err = provider.UpdateMobileCredentialPullIDs(ctx, device.ID, []byte{9, 9, 9}, []byte{2, 2, 2}, []byte{9, 9, 9})
	require.NoError(t, err)
	assert.True(t, updated)

	actual, err = provider.LoadMobileCredentialByID(ctx, device.ID)
	require.NoError(t, err)
	assert.Equal(t, []byte{2, 2, 2}, actual.PullIDCurrent)
	assert.Equal(t, []byte{9, 9, 9}, actual.PullIDPrevious)
}

func TestStorageMobileCredentialShouldUpdateNameAndLastUsed(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SaveMobileCredential(ctx, testAppDevice("device-1", "john")))

	device, err := provider.LoadMobileCredentialByDeviceID(ctx, "device-1")
	require.NoError(t, err)

	require.NoError(t, provider.UpdateMobileCredentialName(ctx, "jane", device.ID, "Stolen"))

	actual, err := provider.LoadMobileCredentialByID(ctx, device.ID)
	require.NoError(t, err)
	assert.Equal(t, "Jane's iPhone", actual.Name)

	require.NoError(t, provider.UpdateMobileCredentialName(ctx, "john", device.ID, "Work phone"))

	at := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

	require.NoError(t, provider.UpdateMobileCredentialLastUsed(ctx, device.ID, at))

	actual, err = provider.LoadMobileCredentialByID(ctx, device.ID)
	require.NoError(t, err)
	assert.Equal(t, "Work phone", actual.Name)
	assert.True(t, actual.LastUsedAt.Valid)
	assert.True(t, at.Equal(actual.LastUsedAt.Time))
}

func TestStorageMobileCredentialRegistrationShouldRoundTripAndUpdate(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	registration := testAppSigned(model.MobileCredentialRegistration{
		CreatedAt:     now,
		ExpiresAt:     now.Add(time.Minute * 5),
		Code:          []byte{1, 1},
		Username:      "john",
		PortalBinding: []byte{2, 2},
		BaseURL:       "https://auth.example.com",
		State:         model.MobileCredentialRegistrationStateIssued,
	})

	require.NoError(t, provider.SaveMobileCredentialRegistration(ctx, registration))

	actual, err := provider.LoadMobileCredentialRegistrationByCode(ctx, []byte{1, 1})
	require.NoError(t, err)

	registration.ID = actual.ID

	assert.True(t, registration.CreatedAt.Equal(actual.CreatedAt))
	assert.True(t, registration.ExpiresAt.Equal(actual.ExpiresAt))

	registration.CreatedAt, registration.ExpiresAt = actual.CreatedAt, actual.ExpiresAt
	registration.KeyAlgorithm, registration.ServerPrivateKey, registration.ServerKeyID = sql.NullString{}, nil, sql.NullString{}
	assert.Equal(t, registration, *actual)
	assert.Empty(t, actual.ConfirmationID)
	assert.False(t, actual.Challenge.Valid)

	actual.State = model.MobileCredentialRegistrationStateBegun
	actual.BegunAt = sql.NullTime{Time: now.Add(time.Second), Valid: true}
	actual.SessionExpiresAt = sql.NullTime{Time: now.Add(time.Minute), Valid: true}
	actual.ConfirmationID = []byte{3, 3}
	actual.Challenge = sql.NullString{String: "chal", Valid: true}
	actual.CodeChallenge = sql.NullString{String: "cc", Valid: true}
	actual.DevicePlatform = sql.NullString{String: "ios", Valid: true}
	actual.DeviceModel = sql.NullString{String: "iPhone", Valid: true}
	actual.DeviceName = sql.NullString{String: "Jane", Valid: true}
	actual.DeviceID = sql.NullString{String: "device-1", Valid: true}
	actual.KeyAlgorithm = sql.NullString{String: "ML-DSA-65", Valid: true}
	actual.ServerPrivateKey = bytes.Repeat([]byte{0x5a}, 32)
	actual.ServerKeyID = sql.NullString{String: "kid-0101", Valid: true}

	updated, err := provider.UpdateMobileCredentialRegistration(ctx, *actual, model.MobileCredentialRegistrationStateBegun)
	require.NoError(t, err)
	assert.False(t, updated)

	byCode, err := provider.LoadMobileCredentialRegistrationByCode(ctx, []byte{1, 1})
	require.NoError(t, err)
	assert.Equal(t, model.MobileCredentialRegistrationStateIssued, byCode.State)
	assert.False(t, byCode.Challenge.Valid)

	updated, err = provider.UpdateMobileCredentialRegistration(ctx, *actual, model.MobileCredentialRegistrationStateIssued)
	require.NoError(t, err)
	assert.True(t, updated)

	byConfirmation, err := provider.LoadMobileCredentialRegistrationByConfirmationID(ctx, []byte{3, 3})
	require.NoError(t, err)

	assert.Equal(t, model.MobileCredentialRegistrationStateBegun, byConfirmation.State)
	assert.Equal(t, "chal", byConfirmation.Challenge.String)
	assert.Equal(t, "device-1", byConfirmation.DeviceID.String)
	assert.True(t, now.Add(time.Second).Equal(byConfirmation.BegunAt.Time))
	assert.True(t, now.Add(time.Minute).Equal(byConfirmation.SessionExpiresAt.Time))

	_, err = provider.LoadMobileCredentialRegistrationByCode(ctx, []byte{9})
	assert.ErrorIs(t, err, sql.ErrNoRows)
}

func TestStorageMobileCredentialRegistrationShouldLoadNewestByPortalBindingAndCancel(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	for i, state := range []string{
		model.MobileCredentialRegistrationStateIssued,
		model.MobileCredentialRegistrationStateBegun,
		model.MobileCredentialRegistrationStateCompleted,
		model.MobileCredentialRegistrationStateIssued,
	} {
		binding := []byte{2, 2}

		if i == 3 {
			binding = []byte{5, 5}
		}

		require.NoError(t, provider.SaveMobileCredentialRegistration(ctx, testAppSigned(model.MobileCredentialRegistration{
			CreatedAt:     now,
			ExpiresAt:     now.Add(time.Minute),
			Code:          []byte{byte(i)},
			Username:      "john",
			PortalBinding: binding,
			BaseURL:       "https://auth.example.com",
			State:         state,
		})))
	}

	newest, err := provider.LoadMobileCredentialRegistrationByPortalBinding(ctx, []byte{2, 2})
	require.NoError(t, err)
	assert.Equal(t, []byte{2}, newest.Code)

	require.NoError(t, provider.CancelMobileCredentialRegistrations(ctx, []byte{2, 2}))

	for code, expected := range map[byte]string{
		0: model.MobileCredentialRegistrationStateCancelled,
		1: model.MobileCredentialRegistrationStateCancelled,
		2: model.MobileCredentialRegistrationStateCompleted,
		3: model.MobileCredentialRegistrationStateIssued,
	} {
		r, err := provider.LoadMobileCredentialRegistrationByCode(ctx, []byte{code})
		require.NoError(t, err)
		assert.Equal(t, expected, r.State)
	}

	_, err = provider.LoadMobileCredentialRegistrationByPortalBinding(ctx, []byte{7})
	assert.ErrorIs(t, err, sql.ErrNoRows)
}

func TestStorageMobileCredentialChallengeShouldEnforceNonceLength(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	now := time.Now().UTC()

	testCases := []struct {
		number string
		length int
		valid  bool
	}{
		{"", 0, true},
		{"1", 1, false},
		{"12", 2, true},
		{"ABCDEFGH", 8, true},
		{"123456789", 9, false},
	}

	for i, tc := range testCases {
		t.Run(strconv.Itoa(tc.length), func(t *testing.T) {
			c := testAppChallenge("conf-"+strconv.Itoa(i), "john", []byte{1}, now)
			c.Number, c.NonceLength = tc.number, tc.length

			err := provider.SaveMobileCredentialChallenge(ctx, c)

			if tc.valid {
				require.NoError(t, err)

				actual, err := provider.LoadMobileCredentialChallengeByConfirmationID(ctx, c.ConfirmationID)
				require.NoError(t, err)
				assert.Equal(t, tc.number, actual.Number)
				assert.Equal(t, tc.length, actual.NonceLength)
			} else {
				assert.Error(t, err)
			}
		})
	}
}

func TestStorageMobileCredentialChallengeShouldRoundTripAndUpdate(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	challenge := testAppChallenge("conf-1", "john", []byte{1, 2}, now.Add(time.Minute))
	challenge.PortalURL = sql.NullString{String: "https://auth.example.com", Valid: true}
	challenge.RemoteIP = sql.NullString{String: "192.0.2.1", Valid: true}

	require.NoError(t, provider.SaveMobileCredentialChallenge(ctx, challenge))

	actual, err := provider.LoadMobileCredentialChallengeByConfirmationID(ctx, "conf-1")
	require.NoError(t, err)

	challenge.ID = actual.ID

	assert.True(t, challenge.CreatedAt.Equal(actual.CreatedAt))
	assert.True(t, challenge.ExpiresAt.Equal(actual.ExpiresAt))

	challenge.CreatedAt, challenge.ExpiresAt = actual.CreatedAt, actual.ExpiresAt
	assert.Equal(t, challenge, *actual)

	actual.State = model.MobileCredentialChallengeStateApproved
	actual.BoundDeviceID = sql.NullString{String: "device-1", Valid: true}
	actual.BoundCodeChallenge = sql.NullString{String: "cc", Valid: true}
	actual.BoundJTI = sql.NullString{String: "jti-1", Valid: true}
	actual.BoundApprovalCheckMinimum = sql.NullString{String: "reauthentication", Valid: true}
	actual.DecidedAt = sql.NullTime{Time: now.Add(time.Second), Valid: true}
	actual.DecidedDeviceID = sql.NullString{String: "device-1", Valid: true}
	actual.ConsumedAt = sql.NullTime{Time: now.Add(2 * time.Second), Valid: true}
	actual.UserAgent = sql.NullString{String: "UA", Valid: true}
	actual.RequestedURL = sql.NullString{String: "https://app.example.com", Valid: true}

	updated, err := provider.UpdateMobileCredentialChallenge(ctx, *actual, model.MobileCredentialChallengeStateDenied)
	require.NoError(t, err)
	assert.False(t, updated)

	unchanged, err := provider.LoadMobileCredentialChallengeByConfirmationID(ctx, "conf-1")
	require.NoError(t, err)
	assert.Equal(t, model.MobileCredentialChallengeStatePending, unchanged.State)
	assert.False(t, unchanged.ConsumedAt.Valid)

	updated, err = provider.UpdateMobileCredentialChallenge(ctx, *actual, model.MobileCredentialChallengeStatePending)
	require.NoError(t, err)
	assert.True(t, updated)

	byBinding, err := provider.LoadMobileCredentialChallengeByPortalBinding(ctx, []byte{1, 2})
	require.NoError(t, err)

	assert.Equal(t, model.MobileCredentialChallengeStateApproved, byBinding.State)
	assert.Equal(t, "device-1", byBinding.BoundDeviceID.String)
	assert.Equal(t, "cc", byBinding.BoundCodeChallenge.String)
	assert.Equal(t, "jti-1", byBinding.BoundJTI.String)
	assert.Equal(t, "reauthentication", byBinding.BoundApprovalCheckMinimum.String)
	assert.Equal(t, "UA", byBinding.UserAgent.String)
	assert.True(t, now.Add(time.Second).Equal(byBinding.DecidedAt.Time))
	assert.True(t, now.Add(2*time.Second).Equal(byBinding.ConsumedAt.Time))

	_, err = provider.LoadMobileCredentialChallengeByConfirmationID(ctx, "missing")
	assert.ErrorIs(t, err, sql.ErrNoRows)
}

func TestStorageMobileCredentialChallengeShouldLoadNewestByPortalBindingAndVoid(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	require.NoError(t, provider.SaveMobileCredentialChallenge(ctx, testAppChallenge("a", "john", []byte{1}, now.Add(time.Minute))))
	require.NoError(t, provider.SaveMobileCredentialChallenge(ctx, testAppChallenge("b", "john", []byte{1}, now.Add(time.Minute))))

	approved := testAppChallenge("c", "john", []byte{1}, now.Add(time.Minute))
	approved.State = model.MobileCredentialChallengeStateApproved

	require.NoError(t, provider.SaveMobileCredentialChallenge(ctx, approved))
	require.NoError(t, provider.SaveMobileCredentialChallenge(ctx, testAppChallenge("d", "john", []byte{2}, now.Add(time.Minute))))

	newest, err := provider.LoadMobileCredentialChallengeByPortalBinding(ctx, []byte{1})
	require.NoError(t, err)
	assert.Equal(t, "c", newest.ConfirmationID)

	require.NoError(t, provider.VoidMobileCredentialChallengesByPortalBinding(ctx, []byte{1}))

	for id, expected := range map[string]string{
		"a": model.MobileCredentialChallengeStateVoided,
		"b": model.MobileCredentialChallengeStateVoided,
		"c": model.MobileCredentialChallengeStateApproved,
		"d": model.MobileCredentialChallengeStatePending,
	} {
		c, err := provider.LoadMobileCredentialChallengeByConfirmationID(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, expected, c.State)
	}

	_, err = provider.LoadMobileCredentialChallengeByPortalBinding(ctx, []byte{9})
	assert.ErrorIs(t, err, sql.ErrNoRows)
}

func TestStorageMobileCredentialChallengePendingShouldReturnOldestUnexpired(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	_, err := provider.LoadMobileCredentialChallengePending(ctx, "john", now)
	assert.ErrorIs(t, err, sql.ErrNoRows)

	expired := testAppChallenge("expired", "john", []byte{1}, now.Add(-time.Second))

	denied := testAppChallenge("denied", "john", []byte{1}, now.Add(time.Minute))
	denied.State = model.MobileCredentialChallengeStateDenied

	other := testAppChallenge("other", "jane", []byte{1}, now.Add(time.Minute))

	for _, c := range []model.MobileCredentialChallenge{
		expired,
		denied,
		other,
		testAppChallenge("first", "john", []byte{1}, now.Add(time.Minute)),
		testAppChallenge("second", "john", []byte{1}, now.Add(time.Hour)),
	} {
		require.NoError(t, provider.SaveMobileCredentialChallenge(ctx, c))
	}

	actual, err := provider.LoadMobileCredentialChallengePending(ctx, "john", now)
	require.NoError(t, err)
	assert.Equal(t, "first", actual.ConfirmationID)

	actual, err = provider.LoadMobileCredentialChallengePending(ctx, "john", now.Add(time.Minute))
	require.NoError(t, err)
	assert.Equal(t, "first", actual.ConfirmationID)

	actual, err = provider.LoadMobileCredentialChallengePending(ctx, "john", now.Add(time.Minute+time.Second))
	require.NoError(t, err)
	assert.Equal(t, "second", actual.ConfirmationID)
}

func TestStorageMobileCredentialRequestNonceShouldInsertOnce(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	expires := time.Now().Add(time.Minute)

	inserted, err := provider.SaveMobileCredentialRequestNonce(ctx, "device-1", "nonce-aaaaaaaaaaaaaaaa", expires)
	require.NoError(t, err)
	assert.True(t, inserted)

	inserted, err = provider.SaveMobileCredentialRequestNonce(ctx, "device-1", "nonce-aaaaaaaaaaaaaaaa", expires)
	require.NoError(t, err)
	assert.False(t, inserted)

	inserted, err = provider.SaveMobileCredentialRequestNonce(ctx, "device-2", "nonce-aaaaaaaaaaaaaaaa", expires)
	require.NoError(t, err)
	assert.True(t, inserted)
}

func TestStorageMobileCredentialDeleteDeviceShouldClearBindingsAndNonces(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	require.NoError(t, provider.SaveMobileCredential(ctx, testAppDevice("device-1", "john")))
	require.NoError(t, provider.SaveMobileCredential(ctx, testAppDevice("device-2", "john")))

	for _, id := range []string{"device-1", "device-2"} {
		_, err := provider.SaveMobileCredentialRequestNonce(ctx, id, "nonce-aaaaaaaaaaaaaaaa", now.Add(time.Hour))
		require.NoError(t, err)
	}

	bound := testAppChallenge("bound", "john", []byte{1}, now.Add(time.Hour))
	bound.BoundDeviceID = sql.NullString{String: "device-1", Valid: true}
	bound.BoundCodeChallenge = sql.NullString{String: "cc", Valid: true}
	bound.BoundJTI = sql.NullString{String: "jti", Valid: true}
	bound.BoundApprovalCheckMinimum = sql.NullString{String: "none", Valid: true}

	boundOther := testAppChallenge("other", "john", []byte{1}, now.Add(time.Hour))
	boundOther.BoundDeviceID = sql.NullString{String: "device-2", Valid: true}
	boundOther.BoundCodeChallenge = sql.NullString{String: "cc", Valid: true}

	approved := testAppChallenge("approved", "john", []byte{1}, now.Add(time.Hour))
	approved.State = model.MobileCredentialChallengeStateApproved
	approved.BoundDeviceID = sql.NullString{String: "device-1", Valid: true}

	for _, c := range []model.MobileCredentialChallenge{bound, boundOther, approved} {
		require.NoError(t, provider.SaveMobileCredentialChallenge(ctx, c))
	}

	require.NoError(t, provider.DeleteMobileCredential(ctx, "device-1"))

	_, err := provider.LoadMobileCredentialByDeviceID(ctx, "device-1")
	assert.ErrorIs(t, err, sql.ErrNoRows)

	_, err = provider.LoadMobileCredentialByDeviceID(ctx, "device-2")
	assert.NoError(t, err)

	c, err := provider.LoadMobileCredentialChallengeByConfirmationID(ctx, "bound")
	require.NoError(t, err)
	assert.False(t, c.BoundDeviceID.Valid)
	assert.False(t, c.BoundCodeChallenge.Valid)
	assert.False(t, c.BoundJTI.Valid)
	assert.False(t, c.BoundApprovalCheckMinimum.Valid)

	c, err = provider.LoadMobileCredentialChallengeByConfirmationID(ctx, "other")
	require.NoError(t, err)
	assert.Equal(t, "device-2", c.BoundDeviceID.String)

	c, err = provider.LoadMobileCredentialChallengeByConfirmationID(ctx, "approved")
	require.NoError(t, err)
	assert.Equal(t, "device-1", c.BoundDeviceID.String)

	inserted, err := provider.SaveMobileCredentialRequestNonce(ctx, "device-1", "nonce-aaaaaaaaaaaaaaaa", now.Add(time.Hour))
	require.NoError(t, err)
	assert.True(t, inserted)

	inserted, err = provider.SaveMobileCredentialRequestNonce(ctx, "device-2", "nonce-aaaaaaaaaaaaaaaa", now.Add(time.Hour))
	require.NoError(t, err)
	assert.False(t, inserted)
}

func TestStorageMobileCredentialLoadUserInfoShouldReportHasMobileApp(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SavePreferred2FAMethod(ctx, "john", "totp"))

	info, err := provider.LoadUserInfo(ctx, "john")
	require.NoError(t, err)
	assert.False(t, info.HasMobileApp)

	require.NoError(t, provider.SaveMobileCredential(ctx, testAppDevice("device-1", "john")))

	info, err = provider.LoadUserInfo(ctx, "john")
	require.NoError(t, err)
	assert.True(t, info.HasMobileApp)

	require.NoError(t, provider.SavePreferred2FAMethod(ctx, "jane", "totp"))

	info, err = provider.LoadUserInfo(ctx, "jane")
	require.NoError(t, err)
	assert.False(t, info.HasMobileApp)
}

func TestStorageMobileCredentialPruneShouldRemoveOnlyStaleRows(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	now := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)

	_, err := provider.SaveMobileCredentialRequestNonce(ctx, "d", "old-aaaaaaaaaaaaaaaaaa", now.Add(-time.Second))
	require.NoError(t, err)

	_, err = provider.SaveMobileCredentialRequestNonce(ctx, "d", "new-aaaaaaaaaaaaaaaaaa", now.Add(time.Minute))
	require.NoError(t, err)

	reg := func(code byte, state string, expires time.Time) model.MobileCredentialRegistration {
		return model.MobileCredentialRegistration{
			CreatedAt: expires, ExpiresAt: expires, Code: []byte{code}, Username: "john", PortalBinding: []byte{1}, BaseURL: "x", State: state,
		}
	}

	for _, r := range []model.MobileCredentialRegistration{
		reg(1, model.MobileCredentialRegistrationStateCompleted, now.Add(-48*time.Hour)),
		reg(2, model.MobileCredentialRegistrationStateCompleted, now.Add(-time.Hour)),
		reg(3, model.MobileCredentialRegistrationStateIssued, now.Add(-48*time.Hour)),
		reg(4, model.MobileCredentialRegistrationStateExpired, now.Add(-48*time.Hour)),
	} {
		require.NoError(t, provider.SaveMobileCredentialRegistration(ctx, testAppSigned(r)))
	}

	for _, c := range []model.MobileCredentialChallenge{
		testAppChallenge("old-denied", "john", []byte{1}, now.Add(-48*time.Hour)),
		testAppChallenge("old-pending", "john", []byte{1}, now.Add(-48*time.Hour)),
		testAppChallenge("recent", "john", []byte{1}, now.Add(-time.Hour)),
	} {
		if c.ConfirmationID == "old-denied" {
			c.State = model.MobileCredentialChallengeStateDenied
		}

		require.NoError(t, provider.SaveMobileCredentialChallenge(ctx, c))
	}

	require.NoError(t, provider.PruneMobileCredential(ctx, now))

	inserted, err := provider.SaveMobileCredentialRequestNonce(ctx, "d", "old-aaaaaaaaaaaaaaaaaa", now.Add(time.Minute))
	require.NoError(t, err)
	assert.True(t, inserted)

	inserted, err = provider.SaveMobileCredentialRequestNonce(ctx, "d", "new-aaaaaaaaaaaaaaaaaa", now.Add(time.Minute))
	require.NoError(t, err)
	assert.False(t, inserted)

	for code, kept := range map[byte]bool{1: false, 2: true, 3: false, 4: false} {
		_, err = provider.LoadMobileCredentialRegistrationByCode(ctx, []byte{code})

		if kept {
			assert.NoError(t, err)
		} else {
			assert.ErrorIs(t, err, sql.ErrNoRows)
		}
	}

	for id, kept := range map[string]bool{"old-denied": false, "old-pending": false, "recent": true} {
		_, err = provider.LoadMobileCredentialChallengeByConfirmationID(ctx, id)

		if kept {
			assert.NoError(t, err)
		} else {
			assert.ErrorIs(t, err, sql.ErrNoRows)
		}
	}
}

func TestStorageMobileCredentialMigrationShouldGoDownAndUp(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SaveMobileCredential(ctx, testAppDevice("device-1", "john")))

	require.NoError(t, provider.SchemaMigrate(ctx, false, 43))

	version, err := provider.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 43, version)

	require.NoError(t, provider.SchemaMigrate(ctx, true, 44))

	version, err = provider.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 44, version)

	_, err = provider.LoadMobileCredentialByDeviceID(ctx, "device-1")
	assert.ErrorIs(t, err, sql.ErrNoRows)
}

func TestStorageMobileCredentialChallengeShouldConsumeOnce(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	pending := testAppChallenge("pending", "john", []byte{1}, now.Add(time.Minute))
	approved := testAppChallenge("approved", "john", []byte{1}, now.Add(time.Minute))
	approved.State = model.MobileCredentialChallengeStateApproved

	require.NoError(t, provider.SaveMobileCredentialChallenge(ctx, pending))
	require.NoError(t, provider.SaveMobileCredentialChallenge(ctx, approved))

	p, err := provider.LoadMobileCredentialChallengeByConfirmationID(ctx, "pending")
	require.NoError(t, err)

	a, err := provider.LoadMobileCredentialChallengeByConfirmationID(ctx, "approved")
	require.NoError(t, err)

	consumed, err := provider.ConsumeMobileCredentialChallenge(ctx, p.ID, now, now)
	require.NoError(t, err)
	assert.False(t, consumed)

	consumed, err = provider.ConsumeMobileCredentialChallenge(ctx, a.ID, now, now.Add(time.Minute+time.Second))
	require.NoError(t, err)
	assert.False(t, consumed)

	consumed, err = provider.ConsumeMobileCredentialChallenge(ctx, a.ID, now, now.Add(time.Minute))
	require.NoError(t, err)
	assert.True(t, consumed)

	consumed, err = provider.ConsumeMobileCredentialChallenge(ctx, a.ID, now.Add(time.Second), now)
	require.NoError(t, err)
	assert.False(t, consumed)

	a, err = provider.LoadMobileCredentialChallengeByConfirmationID(ctx, "approved")
	require.NoError(t, err)
	assert.True(t, now.Equal(a.ConsumedAt.Time))
}

func TestStorageMobileCredentialChallengeDecisionShouldRequireBinding(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	expires := time.Now().Add(time.Hour)

	require.NoError(t, provider.SaveMobileCredentialChallenge(ctx, testAppChallenge("c-1", "john", []byte("binding"), expires)))

	loaded, err := provider.LoadMobileCredentialChallengeByConfirmationID(ctx, "c-1")
	require.NoError(t, err)

	decide := func(c model.MobileCredentialChallenge, state string) bool {
		c.State = state
		c.DecidedAt = sql.NullTime{Time: time.Now(), Valid: true}
		c.DecidedDeviceID = sql.NullString{String: "device-a", Valid: true}

		updated, err := provider.UpdateMobileCredentialChallengeDecision(ctx, c)
		require.NoError(t, err)

		return updated
	}

	stale := *loaded
	stale.BoundDeviceID = sql.NullString{String: "device-a", Valid: true}
	stale.BoundCodeChallenge = sql.NullString{String: "cc-a", Valid: true}

	assert.False(t, decide(stale, model.MobileCredentialChallengeStateApproved))

	bound := *loaded
	bound.BoundDeviceID = sql.NullString{String: "device-b", Valid: true}
	bound.BoundCodeChallenge = sql.NullString{String: "cc-b", Valid: true}
	bound.BoundJTI = sql.NullString{String: "jti-b", Valid: true}

	updated, err := provider.UpdateMobileCredentialChallenge(ctx, bound, model.MobileCredentialChallengeStatePending)
	require.NoError(t, err)
	require.True(t, updated)

	assert.False(t, decide(*loaded, model.MobileCredentialChallengeStateApproved))
	assert.False(t, decide(stale, model.MobileCredentialChallengeStateApproved))

	other := bound
	other.BoundCodeChallenge = sql.NullString{String: "cc-other", Valid: true}

	assert.False(t, decide(other, model.MobileCredentialChallengeStateApproved))

	otherJTI := bound
	otherJTI.BoundJTI = sql.NullString{String: "jti-other", Valid: true}

	assert.False(t, decide(otherJTI, model.MobileCredentialChallengeStateApproved))
	assert.True(t, decide(bound, model.MobileCredentialChallengeStateApproved))
	assert.False(t, decide(bound, model.MobileCredentialChallengeStateDenied))

	actual, err := provider.LoadMobileCredentialChallengeByConfirmationID(ctx, "c-1")
	require.NoError(t, err)
	assert.Equal(t, model.MobileCredentialChallengeStateApproved, actual.State)
	assert.Equal(t, "device-a", actual.DecidedDeviceID.String)
	assert.True(t, actual.DecidedAt.Valid)

	require.NoError(t, provider.SaveMobileCredentialChallenge(ctx, testAppChallenge("c-2", "john", []byte("binding"), expires)))

	unbound, err := provider.LoadMobileCredentialChallengeByConfirmationID(ctx, "c-2")
	require.NoError(t, err)

	assert.True(t, decide(*unbound, model.MobileCredentialChallengeStateVoided))
}

func TestStorageMobileCredentialShouldEncryptServerPrivateKey(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	device := testAppDevice("device-1", "john")

	require.NoError(t, provider.SaveMobileCredential(ctx, device))
	require.NoError(t, provider.SaveMobileCredential(ctx, testAppDevice("device-2", "john")))

	var raw []byte

	require.NoError(t, provider.db.GetContext(ctx, &raw, "SELECT server_private_key FROM mobile_credentials WHERE device_id = ?", "device-1"))
	assert.NotEmpty(t, raw)
	assert.False(t, bytes.Contains(raw, device.ServerPrivateKey))

	devices, err := provider.LoadMobileCredentialsByUsername(ctx, "john")
	require.NoError(t, err)
	require.Len(t, devices, 2)

	for _, d := range devices {
		assert.Nil(t, d.ServerPrivateKey)
		assert.NotEmpty(t, d.ServerKeyID)
	}

	_, err = provider.db.ExecContext(ctx, "UPDATE mobile_credentials SET server_private_key = ? WHERE device_id = ?", raw, "device-2")
	require.NoError(t, err)

	_, err = provider.LoadMobileCredentialByDeviceID(ctx, "device-2")
	assert.EqualError(t, err, "error decrypting mobile credential server private key: cipher: message authentication failed")
}

func TestStorageMobileCredentialShouldRequireServerPrivateKey(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	device := testAppDevice("device-1", "john")
	device.ServerPrivateKey = nil

	assert.EqualError(t, provider.SaveMobileCredential(ctx, device), "error inserting mobile credential for user 'john': the server private key is empty")

	device = testAppDevice("device-1", "john")
	device.ServerKeyID = ""

	assert.EqualError(t, provider.SaveMobileCredential(ctx, device), "error inserting mobile credential for user 'john': the server private key is empty")
}

func TestStorageMobileCredentialShouldRequireUniqueServerKeyID(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SaveMobileCredential(ctx, testAppDevice("device-1", "john")))

	duplicate := testAppDevice("device-2", "john")
	duplicate.ServerKeyID = "kid-device-1"

	assert.Error(t, provider.SaveMobileCredential(ctx, duplicate))
}

func TestStorageMobileCredentialRegistrationShouldHoldEachKeyOnlyInItsState(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	now := time.Now().UTC().Truncate(time.Second)

	stored := func(code byte, column string) ([]byte, sql.NullString) {
		var (
			raw []byte
			kid sql.NullString
		)

		require.NoError(t, provider.db.GetContext(ctx, &raw, "SELECT "+column+"_private_key FROM mobile_credential_registrations WHERE code = ?", []byte{code}))
		require.NoError(t, provider.db.GetContext(ctx, &kid, "SELECT "+column+"_key_id FROM mobile_credential_registrations WHERE code = ?", []byte{code}))

		return raw, kid
	}

	issued := testAppSigned(model.MobileCredentialRegistration{
		CreatedAt: now, ExpiresAt: now.Add(time.Minute), Code: []byte{1}, Username: "john", PortalBinding: []byte{1}, BaseURL: "x", State: model.MobileCredentialRegistrationStateIssued,
	})

	require.NoError(t, provider.SaveMobileCredentialRegistration(ctx, issued))

	raw, kid := stored(1, "registration")
	assert.NotEmpty(t, raw)
	assert.False(t, bytes.Contains(raw, issued.RegistrationPrivateKey))
	assert.Equal(t, issued.RegistrationKeyID, kid)

	raw, kid = stored(1, "server")
	assert.Nil(t, raw)
	assert.False(t, kid.Valid)

	loaded, err := provider.LoadMobileCredentialRegistrationByCode(ctx, []byte{1})
	require.NoError(t, err)
	assert.Equal(t, issued.RegistrationPrivateKey, loaded.RegistrationPrivateKey)
	assert.Nil(t, loaded.ServerPrivateKey)
	assert.False(t, loaded.KeyAlgorithm.Valid)

	begun := *loaded
	begun.State = model.MobileCredentialRegistrationStateBegun
	begun.KeyAlgorithm = sql.NullString{String: "ML-DSA-87", Valid: true}
	begun.ServerPrivateKey = issued.ServerPrivateKey
	begun.ServerKeyID = issued.ServerKeyID

	updated, err := provider.UpdateMobileCredentialRegistration(ctx, begun, model.MobileCredentialRegistrationStateIssued)
	require.NoError(t, err)
	require.True(t, updated)

	raw, kid = stored(1, "server")
	assert.NotEmpty(t, raw)
	assert.False(t, bytes.Contains(raw, issued.ServerPrivateKey))
	assert.Equal(t, issued.ServerKeyID, kid)

	raw, kid = stored(1, "registration")
	assert.Nil(t, raw)
	assert.False(t, kid.Valid)

	loaded, err = provider.LoadMobileCredentialRegistrationByCode(ctx, []byte{1})
	require.NoError(t, err)
	assert.Equal(t, issued.ServerPrivateKey, loaded.ServerPrivateKey)
	assert.Nil(t, loaded.RegistrationPrivateKey)
	assert.Equal(t, sql.NullString{String: "ML-DSA-87", Valid: true}, loaded.KeyAlgorithm)

	for code, state := range map[byte]string{10: model.MobileCredentialRegistrationStateCompleted, 11: model.MobileCredentialRegistrationStateVoided, 12: model.MobileCredentialRegistrationStateExpired} {
		t.Run(state, func(t *testing.T) {
			r := testAppSigned(model.MobileCredentialRegistration{
				CreatedAt: now, ExpiresAt: now.Add(time.Minute), Code: []byte{code}, Username: "john", PortalBinding: []byte{2}, BaseURL: "x", State: model.MobileCredentialRegistrationStateBegun,
			})

			require.NoError(t, provider.SaveMobileCredentialRegistration(ctx, r))

			current, err := provider.LoadMobileCredentialRegistrationByCode(ctx, []byte{code})
			require.NoError(t, err)

			settled := *current
			settled.State = state

			updated, err := provider.UpdateMobileCredentialRegistration(ctx, settled, model.MobileCredentialRegistrationStateBegun)
			require.NoError(t, err)
			require.True(t, updated)

			for _, column := range []string{"server", "registration"} {
				raw, kid := stored(code, column)
				assert.Nil(t, raw, column)
				assert.False(t, kid.Valid, column)
			}

			loaded, err := provider.LoadMobileCredentialRegistrationByCode(ctx, []byte{code})
			require.NoError(t, err)
			assert.Nil(t, loaded.ServerPrivateKey)
			assert.Nil(t, loaded.RegistrationPrivateKey)
		})
	}

	expired := testAppSigned(model.MobileCredentialRegistration{
		CreatedAt: now, ExpiresAt: now.Add(time.Minute), Code: []byte{20}, Username: "john", PortalBinding: []byte{3}, BaseURL: "x", State: model.MobileCredentialRegistrationStateIssued,
	})

	require.NoError(t, provider.SaveMobileCredentialRegistration(ctx, expired))

	current, err := provider.LoadMobileCredentialRegistrationByCode(ctx, []byte{20})
	require.NoError(t, err)

	current.State = model.MobileCredentialRegistrationStateExpired

	updated, err = provider.UpdateMobileCredentialRegistration(ctx, *current, model.MobileCredentialRegistrationStateIssued)
	require.NoError(t, err)
	require.True(t, updated)

	raw, kid = stored(20, "registration")
	assert.Nil(t, raw)
	assert.False(t, kid.Valid)

	require.NoError(t, provider.SaveMobileCredentialRegistration(ctx, testAppSigned(model.MobileCredentialRegistration{
		CreatedAt: now, ExpiresAt: now.Add(time.Minute), Code: []byte{21}, Username: "john", PortalBinding: []byte{4}, BaseURL: "x", State: model.MobileCredentialRegistrationStateIssued,
	})))

	require.NoError(t, provider.CancelMobileCredentialRegistrations(ctx, []byte{1}))
	require.NoError(t, provider.CancelMobileCredentialRegistrations(ctx, []byte{4}))

	for _, code := range []byte{1, 21} {
		for _, column := range []string{"server", "registration"} {
			raw, kid = stored(code, column)
			assert.Nil(t, raw, column)
			assert.False(t, kid.Valid, column)
		}
	}
}

func TestStorageMobileCredentialRegistrationShouldRequireServerPrivateKeyWhileOpen(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	now := time.Now().UTC()

	err := provider.SaveMobileCredentialRegistration(ctx, model.MobileCredentialRegistration{
		CreatedAt: now, ExpiresAt: now, Code: []byte{1}, Username: "john", PortalBinding: []byte{1}, BaseURL: "x", State: model.MobileCredentialRegistrationStateIssued,
	})

	assert.EqualError(t, err, "error encrypting mobile credential registration keys for user 'john': the registration private key is empty")

	err = provider.SaveMobileCredentialRegistration(ctx, model.MobileCredentialRegistration{
		CreatedAt: now, ExpiresAt: now, Code: []byte{2}, Username: "john", PortalBinding: []byte{1}, BaseURL: "x", State: model.MobileCredentialRegistrationStateBegun,
		ServerPrivateKey: []byte{1}, ServerKeyID: sql.NullString{String: "kid", Valid: true},
	})

	assert.EqualError(t, err, "error encrypting mobile credential registration keys for user 'john': the server private key is empty")
}

func TestStorageMobileCredentialPruneShouldClearExpiredServerPrivateKeys(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	now := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)

	reg := func(code byte, state string, expires time.Time, sessionExpires sql.NullTime) model.MobileCredentialRegistration {
		return testAppSigned(model.MobileCredentialRegistration{
			CreatedAt: now.Add(-time.Hour), ExpiresAt: expires, SessionExpiresAt: sessionExpires, Code: []byte{code}, Username: "john", PortalBinding: []byte{1}, BaseURL: "x", State: state,
		})
	}

	for _, r := range []model.MobileCredentialRegistration{
		reg(1, model.MobileCredentialRegistrationStateIssued, now.Add(-time.Minute), sql.NullTime{}),
		reg(2, model.MobileCredentialRegistrationStateIssued, now.Add(time.Minute), sql.NullTime{}),
		reg(3, model.MobileCredentialRegistrationStateBegun, now.Add(-time.Minute), sql.NullTime{Time: now.Add(-time.Second), Valid: true}),
		reg(4, model.MobileCredentialRegistrationStateBegun, now.Add(-time.Minute), sql.NullTime{Time: now.Add(time.Minute), Valid: true}),
	} {
		require.NoError(t, provider.SaveMobileCredentialRegistration(ctx, r))
	}

	require.NoError(t, provider.PruneMobileCredential(ctx, now))

	for code, kept := range map[byte]bool{1: false, 2: true, 3: false, 4: true} {
		r, err := provider.LoadMobileCredentialRegistrationByCode(ctx, []byte{code})
		require.NoError(t, err)

		key, kid := r.ServerPrivateKey, r.ServerKeyID

		if r.State == model.MobileCredentialRegistrationStateIssued {
			key, kid = r.RegistrationPrivateKey, r.RegistrationKeyID
		}

		if kept {
			assert.NotEmpty(t, key, code)
			assert.True(t, kid.Valid, code)
		} else {
			assert.Empty(t, key, code)
			assert.False(t, kid.Valid, code)
		}
	}
}

func TestStorageMobileCredentialShouldUpdateNonceMode(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	require.NoError(t, provider.SaveMobileCredential(ctx, testAppDevice("device-1", "john")))

	device, err := provider.LoadMobileCredentialByDeviceID(ctx, "device-1")
	require.NoError(t, err)
	assert.Equal(t, "pictures", device.NonceMode)

	require.NoError(t, provider.UpdateMobileCredentialNonceMode(ctx, "jane", device.ID, "number"))

	actual, err := provider.LoadMobileCredentialByID(ctx, device.ID)
	require.NoError(t, err)
	assert.Equal(t, "pictures", actual.NonceMode)

	require.NoError(t, provider.UpdateMobileCredentialNonceMode(ctx, "john", device.ID, "number"))

	actual, err = provider.LoadMobileCredentialByDeviceID(ctx, "device-1")
	require.NoError(t, err)
	assert.Equal(t, "number", actual.NonceMode)

	devices, err := provider.LoadMobileCredentialsByUsername(ctx, "john")
	require.NoError(t, err)
	require.Len(t, devices, 1)
	assert.Equal(t, "number", devices[0].NonceMode)
}

func TestStorageMobileCredentialShouldDefaultNonceModeToNumber(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	_, err := provider.db.ExecContext(ctx, `INSERT INTO mobile_credentials (device_id, username, base_url, name, model, platform, device_key, device_transport_key, server_private_key, server_key_id, key_algorithm, attestation_format, pull_id_current) VALUES ('device-1', 'john', 'https://auth.example.com', 'name', 'model', 'ios', X'01', X'02', X'03', 'kid', 'ES256', 'none', X'04');`)
	require.NoError(t, err)

	devices, err := provider.LoadMobileCredentialsByUsername(ctx, "john")
	require.NoError(t, err)
	require.Len(t, devices, 1)
	assert.Equal(t, "number", devices[0].NonceMode)

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	_, err = provider.db.ExecContext(ctx, `INSERT INTO mobile_credential_challenges (expires_at, confirmation_id, username, portal_binding, challenge, number, nonce_length, state) VALUES (?, 'conf-1', 'john', X'01', 'challenge', '42', 2, 'pending');`, now)
	require.NoError(t, err)

	challenge, err := provider.LoadMobileCredentialChallengeByConfirmationID(ctx, "conf-1")
	require.NoError(t, err)
	assert.Equal(t, "number", challenge.NonceMode)
	assert.False(t, challenge.Pictures.Valid)
}

func TestStorageMobileCredentialChallengeShouldKeepPictures(t *testing.T) {
	ctx, provider := newTestSessionProvider(t)

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	challenge := testAppChallenge("conf-1", "john", []byte{1, 2}, now.Add(time.Minute))
	challenge.NonceMode = "pictures"
	challenge.Number = "071342"
	challenge.NonceLength = 6
	challenge.Pictures = sql.NullString{String: "63,7,91,0,42,13,77,21,99,34,55,88", Valid: true}

	require.NoError(t, provider.SaveMobileCredentialChallenge(ctx, challenge))

	actual, err := provider.LoadMobileCredentialChallengeByConfirmationID(ctx, "conf-1")
	require.NoError(t, err)
	assert.Equal(t, "pictures", actual.NonceMode)
	assert.Equal(t, challenge.Pictures, actual.Pictures)
	assert.Equal(t, "071342", actual.Number)

	actual.NonceMode = "number"
	actual.Pictures = sql.NullString{String: "1,2,3", Valid: true}
	actual.BoundDeviceID = sql.NullString{String: "device-1", Valid: true}

	updated, err := provider.UpdateMobileCredentialChallenge(ctx, *actual, model.MobileCredentialChallengeStatePending)
	require.NoError(t, err)
	assert.True(t, updated)

	pending, err := provider.LoadMobileCredentialChallengePending(ctx, "john", now)
	require.NoError(t, err)
	assert.Equal(t, "pictures", pending.NonceMode)
	assert.Equal(t, challenge.Pictures, pending.Pictures)
	assert.Equal(t, "device-1", pending.BoundDeviceID.String)
}
