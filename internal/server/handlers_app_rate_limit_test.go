// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
)

func TestAppUserRateLimitOptions(t *testing.T) {
	limit := schema.ServerEndpointRateLimit{
		Enable: true,
		Buckets: []schema.ServerEndpointRateLimitBucket{
			{Period: time.Minute, Requests: 5},
			{Period: 10 * time.Minute, Requests: 20},
			{Period: time.Hour, Requests: 1},
		},
	}

	testCases := []struct {
		name     string
		limit    schema.ServerEndpointRateLimit
		nonce    int
		expected []int
	}{
		{"ShouldKeepRequestsWithNumber", limit, 2, []int{5, 20, 1}},
		{"ShouldHalveRequestsWithoutNumber", limit, 0, []int{3, 10, 1}},
		{"ShouldStayDisabled", schema.ServerEndpointRateLimit{Buckets: limit.Buckets}, 0, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.Configuration{}
			config.Server.Endpoints.RateLimits.SecondFactorAppUser = tc.limit
			config.MobileCredential.SignInNonceLength = tc.nonce

			options := &middlewares.RateLimiterOptions{}

			for _, opt := range appUserRateLimitOptions(config, middlewares.Providers{}) {
				opt(options)
			}

			requests := make([]int, 0, len(options.Buckets))

			for _, bucket := range options.Buckets {
				requests = append(requests, bucket.Requests)
			}

			if tc.expected == nil {
				assert.Empty(t, options.Buckets)
			} else {
				assert.Equal(t, tc.expected, requests)
			}

			assert.NotNil(t, options.NewBucket)
		})
	}
}

func TestAppApproveOnlyRateLimitOptions(t *testing.T) {
	limit := schema.ServerEndpointRateLimit{
		Enable: true,
		Buckets: []schema.ServerEndpointRateLimitBucket{
			{Period: time.Minute, Requests: 5},
			{Period: 10 * time.Minute, Requests: 20},
			{Period: time.Hour, Requests: 1},
		},
	}

	testCases := []struct {
		name      string
		limit     schema.ServerEndpointRateLimit
		enable    bool
		nonce     int
		expected  []int
		condition bool
	}{
		{"ShouldHalveRequestsForApproveOnly", limit, true, 2, []int{3, 10, 1}, true},
		{"ShouldPassThroughWhenApproveOnlyNotEnabled", limit, false, 2, nil, false},
		{"ShouldPassThroughWithoutNumberAsAlreadyHalved", limit, true, 0, nil, false},
		{"ShouldStayDisabled", schema.ServerEndpointRateLimit{Buckets: limit.Buckets}, true, 2, nil, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.Configuration{}
			config.Server.Endpoints.RateLimits.SecondFactorAppUser = tc.limit
			config.MobileCredential.SignInNonceLength = tc.nonce
			config.MobileCredential.EnableApproveOnly = tc.enable

			options := &middlewares.RateLimiterOptions{}

			for _, opt := range appApproveOnlyRateLimitOptions(config, middlewares.Providers{}) {
				opt(options)
			}

			requests := make([]int, 0, len(options.Buckets))

			for _, bucket := range options.Buckets {
				requests = append(requests, bucket.Requests)
			}

			if tc.expected == nil {
				assert.Empty(t, options.Buckets)
			} else {
				assert.Equal(t, tc.expected, requests)
			}

			assert.Equal(t, tc.condition, options.Condition != nil)
			assert.NotNil(t, options.NewBucket)
		})
	}
}
