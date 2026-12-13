// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package clock

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRealClock(t *testing.T) {
	c := New()

	assert.WithinDuration(t, time.Now(), c.Now(), time.Second)

	before := c.Now()

	<-c.After(time.Millisecond * 100)

	after := c.Now()

	assert.WithinDuration(t, before, after, time.Millisecond*120)

	diff := after.Sub(before)

	assert.GreaterOrEqual(t, diff, time.Millisecond*100)

	done := make(chan struct{})

	var value atomic.Bool

	c.AfterFunc(time.Millisecond*20, func() {
		value.Store(true)

		close(done)
	})

	select {
	case <-done:
		t.Fatal("AfterFunc executed synchronously")
	default:
		assert.False(t, value.Load())
	}

	select {
	case <-done:
		assert.True(t, value.Load())
	case <-time.After(200 * time.Millisecond):
		t.Fatal("AfterFunc didn't execute within expected time")
	}
}

func TestRealClockGetJWTWithTimeFuncOption(t *testing.T) {
	const secret = "real-clock-test-secret"

	keyFunc := func(*jwt.Token) (any, error) { return []byte(secret), nil }

	sign := func(t *testing.T, exp time.Time) string {
		t.Helper()

		tokenString, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"exp": jwt.NewNumericDate(exp),
		}).SignedString([]byte(secret))
		require.NoError(t, err)

		return tokenString
	}

	c := New()

	t.Run("ValidWhenNotExpired", func(t *testing.T) {
		tokenString := sign(t, time.Now().Add(time.Hour))

		token, err := jwt.Parse(tokenString, keyFunc, c.GetJWTWithTimeFuncOption())
		require.NoError(t, err)
		assert.True(t, token.Valid)
	})

	t.Run("ExpiredWhenPastExpiry", func(t *testing.T) {
		tokenString := sign(t, time.Now().Add(-time.Hour))

		_, err := jwt.Parse(tokenString, keyFunc, c.GetJWTWithTimeFuncOption())
		assert.ErrorIs(t, err, jwt.ErrTokenExpired)
	})
}
