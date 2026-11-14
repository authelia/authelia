// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
)

func TestUserRateLimitBucketShouldKeyByUsername(t *testing.T) {
	bucket := middlewares.NewUserRateLimitBucket(middlewares.RateLimitBucketConfig{Period: time.Minute, Requests: 2})

	fetch := func(username, ip string) *middlewares.BucketLimiter {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedFor, ip)

		if username != "" {
			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = username

			require.NoError(t, mock.Ctx.SaveSession(&userSession))
		}

		return bucket.FetchCtx(mock.Ctx)
	}

	john := fetch("john", "198.51.100.1")

	assert.Same(t, john, fetch("john", "198.51.100.2"))
	assert.Same(t, john, fetch("JOHN", "198.51.100.3"))
	assert.NotSame(t, john, fetch("harry", "198.51.100.1"))

	anonymous := fetch("", "198.51.100.1")

	assert.NotSame(t, john, anonymous)
	assert.Same(t, anonymous, fetch("", "198.51.100.1"))
	assert.NotSame(t, anonymous, fetch("", "198.51.100.9"))
}

func TestUserRateLimitBucketShouldLimitAcrossAddresses(t *testing.T) {
	bucket := middlewares.NewUserRateLimitBucket(middlewares.RateLimitBucketConfig{Period: time.Minute, Requests: 2})

	now := time.Now()

	for i, ip := range []string{"198.51.100.1", "198.51.100.2", "198.51.100.3"} {
		mock := mocks.NewMockAutheliaCtx(t)

		mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedFor, ip)

		userSession, err := mock.Ctx.GetSession()
		require.NoError(t, err)

		userSession.Username = "john"

		require.NoError(t, mock.Ctx.SaveSession(&userSession))

		assert.Equal(t, i < 2, bucket.FetchCtx(mock.Ctx).AllowN(now, 1), ip)

		mock.Close()
	}
}
