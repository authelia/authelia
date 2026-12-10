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

func TestTestingClock(t *testing.T) {
	c := NewFixed(time.Unix(0, 0))

	assert.Equal(t, int64(0), c.Now().Unix())
	c.now = time.Unix(20, 0)

	assert.Equal(t, int64(20), c.Now().Unix())
	assert.Equal(t, int64(20000000000), c.Now().UnixNano())

	c.Set(time.Unix(16000000, 0))

	assert.Equal(t, int64(16000000), c.Now().Unix())

	before := c.Now()

	<-c.After(time.Millisecond * 100)

	assert.Equal(t, before, c.Now())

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

func TestFixedClockAfterAndAfterFuncDoNotDependOnFixedTime(t *testing.T) {
	c := NewFixed(time.Unix(0, 0))

	c.Set(time.Unix(1<<40, 0))

	select {
	case <-c.After(time.Millisecond):
	case <-time.After(time.Second):
		t.Fatal("After didn't fire within expected time")
	}

	done := make(chan struct{})

	c.AfterFunc(time.Millisecond, func() { close(done) })

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("AfterFunc didn't fire within expected time")
	}
}

func TestFixedClockGetJWTWithTimeFuncOption(t *testing.T) {
	const secret = "fixed-clock-test-secret"

	keyFunc := func(*jwt.Token) (any, error) { return []byte(secret), nil }

	start := time.Unix(1_000_000, 0)
	exp := start.Add(time.Hour)

	claims := jwt.MapClaims{"exp": jwt.NewNumericDate(exp)}

	tokenString, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	require.NoError(t, err)

	c := NewFixed(start)

	t.Run("ValidBeforeExpiry", func(t *testing.T) {
		token, err := jwt.Parse(tokenString, keyFunc, c.GetJWTWithTimeFuncOption())
		require.NoError(t, err)
		assert.True(t, token.Valid)
	})

	t.Run("ExpiredAfterClockAdvanced", func(t *testing.T) {
		c.Set(exp.Add(time.Second))

		_, err := jwt.Parse(tokenString, keyFunc, c.GetJWTWithTimeFuncOption())
		assert.ErrorIs(t, err, jwt.ErrTokenExpired)
	})

	t.Run("OptionReadsClockOnEachCall", func(t *testing.T) {
		c.Set(start)

		option := c.GetJWTWithTimeFuncOption()

		_, err := jwt.Parse(tokenString, keyFunc, option)
		require.NoError(t, err)

		c.Set(exp.Add(time.Minute))

		_, err = jwt.Parse(tokenString, keyFunc, option)
		assert.ErrorIs(t, err, jwt.ErrTokenExpired)
	})
}
