// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewMethodMaxLength(t *testing.T) {
	testCases := []struct {
		name         string
		length       int
		method       string
		expected     int
		expectedBody string
		expectedNext bool
	}{
		{
			"ShouldAllowGET",
			32,
			http.MethodGet,
			http.StatusOK,
			"",
			true,
		},
		{
			"ShouldAllowExactLength",
			32,
			"ABCDEFGHIJKLMNOPQRSTUVWXYZABCDEF",
			http.StatusOK,
			"",
			true,
		},
		{
			"ShouldRejectOverLength",
			32,
			"ABCDEFGHIJKLMNOPQRSTUVWXYZABCDEFGH",
			http.StatusBadRequest,
			"400 Bad Request",
			false,
		},
		{
			"ShouldRejectOneOverLength",
			32,
			"ABCDEFGHIJKLMNOPQRSTUVWXYZABCDEFG",
			http.StatusBadRequest,
			"400 Bad Request",
			false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newTestRequestCtx()

			ctx.Request.Method = tc.method

			called := false

			handler := NewMethodMaxLength(tc.length)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
			}))

			ctx.serve(handler)

			assert.Equal(t, tc.expectedNext, called)
			assert.Equal(t, tc.expected, ctx.Response.StatusCode())
			assert.Equal(t, tc.expectedBody, string(ctx.Response.Body()))
		})
	}
}
