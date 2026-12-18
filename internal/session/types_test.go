// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinylib/msgp/msgp"
)

func TestUserSessionDecodeMsg(t *testing.T) {
	expires := time.Unix(1700000000, 0).UTC()

	legacy := func() (b []byte) {
		user := &Elevation{ID: 1, RemoteIP: net.ParseIP("192.0.2.1"), Expires: expires}

		b = msgp.AppendMapHeader(nil, 1)
		b = msgp.AppendString(b, "e")
		b = msgp.AppendMapHeader(b, 1)
		b = msgp.AppendString(b, "u")

		b, _ = user.MarshalMsg(b)

		return b
	}

	testCases := []struct {
		Name   string
		Have   func(t *testing.T) []byte
		Assert func(t *testing.T, actual UserSession)
	}{
		{
			Name: "ShouldDecodeSessionWithoutAdminKey",
			Have: func(t *testing.T) []byte { return legacy() },
			Assert: func(t *testing.T, actual UserSession) {
				require.NotNil(t, actual.Elevations.User)
				assert.Equal(t, 1, actual.Elevations.User.ID)
				assert.Nil(t, actual.Elevations.Admin)
			},
		},
		{
			Name: "ShouldRoundTripAdminElevation",
			Have: func(t *testing.T) []byte {
				b, err := (&UserSession{Elevations: Elevations{User: &Elevation{ID: 1}, Admin: &Elevation{ID: 2, RemoteIP: net.ParseIP("192.0.2.2"), Expires: expires}}}).MarshalMsg(nil)

				require.NoError(t, err)

				return b
			},
			Assert: func(t *testing.T, actual UserSession) {
				require.NotNil(t, actual.Elevations.User)
				require.NotNil(t, actual.Elevations.Admin)
				assert.Equal(t, 1, actual.Elevations.User.ID)
				assert.Equal(t, 2, actual.Elevations.Admin.ID)
				assert.Equal(t, "192.0.2.2", actual.Elevations.Admin.RemoteIP.String())
				assert.True(t, expires.Equal(actual.Elevations.Admin.Expires))
			},
		},
		{
			Name: "ShouldDecodeSessionWithoutPossessionTimestamp",
			Have: func(t *testing.T) []byte {
				b := msgp.AppendMapHeader(nil, 3)
				b = msgp.AppendString(b, "u")
				b = msgp.AppendString(b, "john")
				b = msgp.AppendString(b, "ffa")
				b = msgp.AppendInt64(b, 10000)
				b = msgp.AppendString(b, "mfa")
				b = msgp.AppendInt64(b, 20000)

				return b
			},
			Assert: func(t *testing.T, actual UserSession) {
				assert.Equal(t, "john", actual.Username)
				assert.Equal(t, int64(10000), actual.FirstFactorAuthnTimestamp)
				assert.Equal(t, int64(20000), actual.SecondFactorAuthnTimestamp)
				assert.Equal(t, int64(0), actual.SecondFactorPossessionAuthnTimestamp)
			},
		},
		{
			Name: "ShouldRoundTripPossessionTimestamp",
			Have: func(t *testing.T) []byte {
				b, err := (&UserSession{SecondFactorAuthnTimestamp: 20000, SecondFactorPossessionAuthnTimestamp: 20000}).MarshalMsg(nil)

				require.NoError(t, err)

				return b
			},
			Assert: func(t *testing.T, actual UserSession) {
				assert.Equal(t, int64(20000), actual.SecondFactorAuthnTimestamp)
				assert.Equal(t, int64(20000), actual.SecondFactorPossessionAuthnTimestamp)
			},
		},
		{
			Name: "ShouldDecodeSessionWithoutPasswordResetAction",
			Have: func(t *testing.T) []byte {
				b := msgp.AppendMapHeader(nil, 2)
				b = msgp.AppendString(b, "u")
				b = msgp.AppendString(b, "john")
				b = msgp.AppendString(b, "pru")
				b = msgp.AppendString(b, "john")

				return b
			},
			Assert: func(t *testing.T, actual UserSession) {
				require.NotNil(t, actual.PasswordResetUsername)
				assert.Equal(t, "john", *actual.PasswordResetUsername)
				assert.Equal(t, "", actual.PasswordResetAction)
			},
		},
		{
			Name: "ShouldRoundTripPasswordResetAction",
			Have: func(t *testing.T) []byte {
				b, err := (&UserSession{PasswordResetUsername: new("john"), PasswordResetAction: "AdminResetPassword"}).MarshalMsg(nil)

				require.NoError(t, err)

				return b
			},
			Assert: func(t *testing.T, actual UserSession) {
				require.NotNil(t, actual.PasswordResetUsername)
				assert.Equal(t, "john", *actual.PasswordResetUsername)
				assert.Equal(t, "AdminResetPassword", actual.PasswordResetAction)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			var actual UserSession

			remaining, err := actual.UnmarshalMsg(tc.Have(t))

			require.NoError(t, err)
			assert.Empty(t, remaining)

			if tc.Assert != nil {
				tc.Assert(t, actual)
			}
		})
	}
}

func TestUserSessionOpenIDConnectStateDefaults(t *testing.T) {
	testCases := []struct {
		Name string
		Have UserSession
	}{
		{
			Name: "ShouldNotBeSetOnNewSession",
			Have: NewDefaultUserSession(),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Nil(t, tc.Have.ExternalIdentity)
			assert.Nil(t, tc.Have.ExternalIdentityPending)
		})
	}
}

type usernameAssignment struct {
	file  string
	line  int
	ident string
	kind  string
}

// recordingBackend is a Backend which records the name and arguments of the last call made to it, and returns the
// configured results.
type recordingBackend struct {
	name string
	args []any

	record    Record
	ids       []string
	err       error
	startup   error
	frequency time.Duration
}

func (b *recordingBackend) note(name string, args ...any) {
	b.name = name
	b.args = args
}

func (b *recordingBackend) StartupCheck() (err error) {
	b.note("StartupCheck")

	return b.startup
}

func (b *recordingBackend) SessionGet(_ context.Context, issuer, id string) (Record, error) {
	b.note("SessionGet", issuer, id)

	return b.record, b.err
}

func (b *recordingBackend) SessionGetByPublicID(_ context.Context, issuer, pid string) (Record, error) {
	b.note("SessionGetByPublicID", issuer, pid)

	return b.record, b.err
}

func (b *recordingBackend) SessionGetIDsByUsername(_ context.Context, issuer, username string) ([]string, error) {
	b.note("SessionGetIDsByUsername", issuer, username)

	return b.ids, b.err
}

func (b *recordingBackend) SessionSave(_ context.Context, issuer, id, pid, username string, expiration time.Duration, data []byte) error {
	b.note("SessionSave", issuer, id, pid, username, expiration, data)

	return b.err
}

func (b *recordingBackend) SessionSaveData(_ context.Context, issuer, id, pid, username string, expiration time.Duration, previous, data []byte) error {
	b.note("SessionSaveData", issuer, id, pid, username, expiration, previous, data)

	return b.err
}

func (b *recordingBackend) SessionTouch(_ context.Context, issuer, id, pid, username string, expiration time.Duration) error {
	b.note("SessionTouch", issuer, id, pid, username, expiration)

	return b.err
}

func (b *recordingBackend) SessionDelete(_ context.Context, issuer, id, pid, username string) error {
	b.note("SessionDelete", issuer, id, pid, username)

	return b.err
}

func (b *recordingBackend) SessionChangeID(_ context.Context, issuer, oldID, id, pid, username string, expiration time.Duration, data []byte) error {
	b.note("SessionChangeID", issuer, oldID, id, pid, username, expiration, data)

	return b.err
}

func (b *recordingBackend) SessionGarbageCollection(_ context.Context) error {
	b.note("SessionGarbageCollection")

	return b.err
}

func (b *recordingBackend) SessionGarbageCollectionFrequency(_ context.Context) time.Duration {
	b.note("SessionGarbageCollectionFrequency")

	return b.frequency
}

func TestBackendRepositoryShouldDelegateToBackend(t *testing.T) {
	ctx := t.Context()
	errBackend := errors.New("backend failure")
	record := NewRecordWithTTL("signature", []byte("data"), time.Minute)

	backend := &recordingBackend{record: record, ids: []string{"one", "two"}, frequency: time.Hour}
	repository := NewRepository(backend)

	require.IsType(t, BackendRepository{}, repository)
	assert.Same(t, backend, repository.(BackendRepository).Backend)

	t.Run("StartupCheck", func(t *testing.T) {
		backend.startup = errBackend

		assert.ErrorIs(t, repository.StartupCheck(), errBackend)
		assert.Equal(t, "StartupCheck", backend.name)

		backend.startup = nil

		assert.NoError(t, repository.StartupCheck())
	})

	t.Run("Get", func(t *testing.T) {
		actual, err := repository.Get(ctx, "issuer", "id")
		require.NoError(t, err)
		assert.Equal(t, record, actual)
		assert.Equal(t, "SessionGet", backend.name)
		assert.Equal(t, []any{"issuer", "id"}, backend.args)
	})

	t.Run("GetByPublicID", func(t *testing.T) {
		actual, err := repository.GetByPublicID(ctx, "issuer", "pid")
		require.NoError(t, err)
		assert.Equal(t, record, actual)
		assert.Equal(t, "SessionGetByPublicID", backend.name)
		assert.Equal(t, []any{"issuer", "pid"}, backend.args)
	})

	t.Run("GetIDsByUsername", func(t *testing.T) {
		ids, err := repository.GetIDsByUsername(ctx, "issuer", "john")
		require.NoError(t, err)
		assert.Equal(t, []string{"one", "two"}, ids)
		assert.Equal(t, "SessionGetIDsByUsername", backend.name)
		assert.Equal(t, []any{"issuer", "john"}, backend.args)
	})

	t.Run("Save", func(t *testing.T) {
		assert.NoError(t, repository.Save(ctx, "issuer", "id", "pid", "john", time.Minute, []byte("data")))
		assert.Equal(t, "SessionSave", backend.name)
		assert.Equal(t, []any{"issuer", "id", "pid", "john", time.Minute, []byte("data")}, backend.args)
	})

	t.Run("SaveData", func(t *testing.T) {
		assert.NoError(t, repository.SaveData(ctx, "issuer", "id", "pid", "john", time.Minute, []byte("previous"), []byte("data")))
		assert.Equal(t, "SessionSaveData", backend.name)
		assert.Equal(t, []any{"issuer", "id", "pid", "john", time.Minute, []byte("previous"), []byte("data")}, backend.args)
	})

	t.Run("Touch", func(t *testing.T) {
		assert.NoError(t, repository.Touch(ctx, "issuer", "id", "pid", "john", time.Minute))
		assert.Equal(t, "SessionTouch", backend.name)
		assert.Equal(t, []any{"issuer", "id", "pid", "john", time.Minute}, backend.args)
	})

	t.Run("Delete", func(t *testing.T) {
		assert.NoError(t, repository.Delete(ctx, "issuer", "id", "pid", "john"))
		assert.Equal(t, "SessionDelete", backend.name)
		assert.Equal(t, []any{"issuer", "id", "pid", "john"}, backend.args)
	})

	t.Run("ChangeID", func(t *testing.T) {
		assert.NoError(t, repository.ChangeID(ctx, "issuer", "old", "new", "pid", "john", time.Minute, []byte("data")))
		assert.Equal(t, "SessionChangeID", backend.name)
		assert.Equal(t, []any{"issuer", "old", "new", "pid", "john", time.Minute, []byte("data")}, backend.args)
	})

	t.Run("GarbageCollection", func(t *testing.T) {
		assert.NoError(t, repository.GarbageCollection(ctx))
		assert.Equal(t, "SessionGarbageCollection", backend.name)
	})

	t.Run("GarbageCollectionFrequency", func(t *testing.T) {
		assert.Equal(t, time.Hour, repository.GarbageCollectionFrequency(ctx))
		assert.Equal(t, "SessionGarbageCollectionFrequency", backend.name)
	})

	t.Run("ReturnsBackendErrors", func(t *testing.T) {
		backend.err = errBackend
		defer func() { backend.err = nil }()

		_, err := repository.Get(ctx, "issuer", "id")
		assert.ErrorIs(t, err, errBackend)

		_, err = repository.GetByPublicID(ctx, "issuer", "pid")
		assert.ErrorIs(t, err, errBackend)

		_, err = repository.GetIDsByUsername(ctx, "issuer", "john")
		assert.ErrorIs(t, err, errBackend)

		assert.ErrorIs(t, repository.Save(ctx, "issuer", "id", "pid", "john", time.Minute, nil), errBackend)
		assert.ErrorIs(t, repository.SaveData(ctx, "issuer", "id", "pid", "john", time.Minute, nil, nil), errBackend)
		assert.ErrorIs(t, repository.Touch(ctx, "issuer", "id", "pid", "john", time.Minute), errBackend)
		assert.ErrorIs(t, repository.Delete(ctx, "issuer", "id", "pid", "john"), errBackend)
		assert.ErrorIs(t, repository.ChangeID(ctx, "issuer", "old", "new", "pid", "john", time.Minute, nil), errBackend)
		assert.ErrorIs(t, repository.GarbageCollection(ctx), errBackend)
	})
}

func TestNewRecordShouldReportSignatureAndDataWithoutTTL(t *testing.T) {
	record := NewRecord("signature", []byte("data"))

	assert.Equal(t, "signature", record.GetSessionSignature())
	assert.Equal(t, []byte("data"), record.GetSessionData())
	assert.Equal(t, time.Duration(0), record.GetSessionTTL())
}

func TestNewRecordWithTTLShouldReportTTL(t *testing.T) {
	record := NewRecordWithTTL("signature", []byte("data"), 5*time.Minute)

	assert.Equal(t, "signature", record.GetSessionSignature())
	assert.Equal(t, []byte("data"), record.GetSessionData())
	assert.Equal(t, 5*time.Minute, record.GetSessionTTL())
}

func TestIdentityAddressShouldReturnMailAddress(t *testing.T) {
	identity := Identity{Username: "john", Email: "john@example.com", DisplayName: "John Doe"}

	address := identity.Address()

	assert.Equal(t, "John Doe", address.Name)
	assert.Equal(t, "john@example.com", address.Address)
}
