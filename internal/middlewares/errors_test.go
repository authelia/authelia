// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/headers"
)

func TestRecoverErr(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		expected any
	}{
		{
			"ShouldHandleNil",
			nil,
			nil,
		},
		{
			"ShouldHandleString",
			"a string",
			fmt.Errorf("recovered panic: a string"),
		},
		{
			"ShouldHandleWrapped",
			fmt.Errorf("a string"),
			fmt.Errorf("recovered panic: %w", fmt.Errorf("a string")),
		},
		{
			"ShouldHandleInt",
			5,
			fmt.Errorf("recovered panic with unknown type: 5"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, recoverErr(tc.have))
		})
	}
}

func TestRecoverPanic(t *testing.T) {
	type testCase struct {
		name                        string
		next                        http.HandlerFunc
		expectedStatus              int
		expectedBody                string
		expectedContentTypeContains string
	}

	testCases := []testCase{
		{
			name: "ShouldRecoverFromStringPanic",
			next: func(w http.ResponseWriter, r *http.Request) {
				panic("boom")
			},
			expectedStatus:              http.StatusInternalServerError,
			expectedBody:                "500 Internal Server Error",
			expectedContentTypeContains: "text/plain",
		},
		{
			name: "ShouldRecoverFromErrorPanic",
			next: func(w http.ResponseWriter, r *http.Request) {
				panic(errors.New("fail"))
			},
			expectedStatus:              http.StatusInternalServerError,
			expectedBody:                "500 Internal Server Error",
			expectedContentTypeContains: "text/plain",
		},
		{
			name: "ShouldRecoverFromUnknownTypePanic",
			next: func(w http.ResponseWriter, r *http.Request) {
				panic(struct{}{})
			},
			expectedStatus:              http.StatusInternalServerError,
			expectedBody:                "500 Internal Server Error",
			expectedContentTypeContains: "text/plain",
		},
		{
			name: "ShouldPassThroughWithoutPanic",
			next: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set(headers.ContentType, "application/json")
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte("ok"))
			},
			expectedStatus:              http.StatusCreated,
			expectedBody:                "ok",
			expectedContentTypeContains: "application/json",
		},
		{
			name: "ShouldResetResponseAfterPanic",
			next: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("partial"))

				panic("oops")
			},
			expectedStatus:              http.StatusInternalServerError,
			expectedBody:                "500 Internal Server Error",
			expectedContentTypeContains: "text/plain",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newTestRequestCtx()
			ctx.Request.Host = "example.com"
			h := RecoverPanic(tc.next)
			ctx.serve(h)

			require.Equal(t, tc.expectedStatus, ctx.Response.StatusCode())

			if tc.expectedBody != "" {
				require.Equal(t, tc.expectedBody, string(ctx.Response.Body()))
			}

			if tc.expectedContentTypeContains != "" {
				assert.Contains(t, ctx.Response.Header().Get(headers.ContentType), tc.expectedContentTypeContains)
			}
		})
	}
}
