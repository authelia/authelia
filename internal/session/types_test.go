// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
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
