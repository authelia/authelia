// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package federation

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStateCodecSealOpen(t *testing.T) {
	codec := NewStateCodec("test-secret")
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

	input := State{
		Value:        "state-value",
		TargetDomain: "example2.com",
		Redirect:     "https://app.example2.com/",
		ExpiresAt:    now.Add(StateTTL).Unix(),
	}

	sealed, err := codec.Seal(input)
	require.NoError(t, err)
	assert.NotContains(t, sealed, "state-value")

	opened, err := codec.Open(sealed, now)
	require.NoError(t, err)
	assert.Equal(t, input, opened)
}

func TestStateCodecRejectsInvalidState(t *testing.T) {
	codec := NewStateCodec("test-secret")
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

	testCases := []struct {
		name  string
		have  string
		error error
	}{
		{"ShouldRejectEmpty", "", ErrStateInvalid},
		{"ShouldRejectMissingMAC", "payload", ErrStateInvalid},
		{"ShouldRejectMalformedMAC", "payload.not-base64!", ErrStateInvalid},
		{"ShouldRejectMalformedPayload", "not-base64!.abc", ErrStateInvalid},
		{"ShouldRejectTamperedPayload", "AAAA." + strings.Repeat("A", 43), ErrStateInvalid},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			state, err := codec.Open(tc.have, now)
			assert.ErrorIs(t, err, tc.error)
			assert.Equal(t, State{}, state)
		})
	}
}

func TestStateCodecRejectsTamperingAndWrongSecret(t *testing.T) {
	codec := NewStateCodec("test-secret")
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

	sealed, err := codec.Seal(State{
		Value:        "state-value",
		TargetDomain: "example2.com",
		Redirect:     "https://app.example2.com/",
		ExpiresAt:    now.Add(StateTTL).Unix(),
	})
	require.NoError(t, err)

	tampered := "x" + sealed[1:]
	state, err := codec.Open(tampered, now)
	assert.ErrorIs(t, err, ErrStateInvalid)
	assert.Equal(t, State{}, state)

	other := NewStateCodec("another-secret")
	state, err = other.Open(sealed, now)
	assert.ErrorIs(t, err, ErrStateInvalid)
	assert.Equal(t, State{}, state)
}

func TestStateCodecRejectsExpired(t *testing.T) {
	codec := NewStateCodec("test-secret")
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

	sealed, err := codec.Seal(State{
		Value:        "state-value",
		TargetDomain: "example2.com",
		ExpiresAt:    now.Add(-time.Second).Unix(),
	})
	require.NoError(t, err)

	state, err := codec.Open(sealed, now)
	assert.ErrorIs(t, err, ErrStateExpired)
	assert.Equal(t, State{}, state)
}

func TestStateCodecRejectsMissingRequiredFields(t *testing.T) {
	codec := NewStateCodec("test-secret")
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

	for _, state := range []State{
		{TargetDomain: "example2.com", ExpiresAt: now.Add(time.Minute).Unix()},
		{Value: "state-value", ExpiresAt: now.Add(time.Minute).Unix()},
		{Value: "state-value", TargetDomain: "example2.com"},
	} {
		sealed, err := codec.Seal(state)
		require.NoError(t, err)

		opened, err := codec.Open(sealed, now)
		assert.ErrorIs(t, err, ErrStateInvalid)
		assert.Equal(t, State{}, opened)
	}
}
