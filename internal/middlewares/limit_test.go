// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/headers"
)

func TestLimitRequestBodyRejectsContentLength(t *testing.T) {
	called := false

	handler := LimitRequestBody(10)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	r := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(bytes.Repeat([]byte("a"), 11)))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, r)

	assert.False(t, called)
	assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
	assert.Equal(t, "413 Request Entity Too Large", w.Body.String())
	assert.Equal(t, "text/plain; charset=utf-8", w.Header().Get(headers.ContentType))
}

func TestLimitRequestBodyRejectsContentLengthBuffered(t *testing.T) {
	called := false

	handler := LimitRequestBody(10)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	r := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(bytes.Repeat([]byte("a"), 11)))
	w := NewResponse()

	handler.ServeHTTP(w, r)

	assert.False(t, called)
	assert.Equal(t, http.StatusRequestEntityTooLarge, w.StatusCode())
	assert.Equal(t, "413 Request Entity Too Large", string(w.Body()))
	assert.Equal(t, "text/plain; charset=utf-8", w.Header().Get(headers.ContentType))
}

func TestLimitRequestBodyAllowsAtLimit(t *testing.T) {
	testCases := []struct {
		name          string
		contentLength int64
	}{
		{"ShouldAllowKnownLength", 10},
		{"ShouldAllowChunked", -1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				body []byte
				err  error
			)

			handler := LimitRequestBody(10)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err = io.ReadAll(r.Body)
			}))

			r := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(bytes.Repeat([]byte("a"), 10)))
			r.ContentLength = tc.contentLength

			handler.ServeHTTP(NewResponse(), r)

			require.NoError(t, err)
			assert.Len(t, body, 10)
		})
	}
}

func TestLimitRequestBodyNestedKeepsSmallest(t *testing.T) {
	testCases := []struct {
		name          string
		outer, inner  int64
		contentLength int64
		expected      int
		called        bool
	}{
		{"ShouldKeepInnerSmallestChunked", 100, 10, -1, http.StatusOK, true},
		{"ShouldKeepOuterSmallestChunked", 10, 100, -1, http.StatusOK, true},
		{"ShouldKeepInnerSmallestContentLength", 100, 10, 50, http.StatusRequestEntityTooLarge, false},
		{"ShouldKeepOuterSmallestContentLength", 10, 100, 50, http.StatusRequestEntityTooLarge, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				called bool
				body   []byte
				err    error
			)

			handler := LimitRequestBody(tc.outer)(LimitRequestBody(tc.inner)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				body, err = io.ReadAll(r.Body)
			})))

			r := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(bytes.Repeat([]byte("a"), 50)))
			r.ContentLength = tc.contentLength

			w := NewResponse()

			handler.ServeHTTP(w, r)

			assert.Equal(t, tc.called, called)
			assert.Equal(t, tc.expected, w.StatusCode())

			if !tc.called {
				return
			}

			var e *http.MaxBytesError

			require.True(t, errors.As(err, &e))
			assert.Equal(t, int64(10), e.Limit)
			assert.Len(t, body, 10)
		})
	}
}

func TestLimitRequestBodyShouldHandleNoBody(t *testing.T) {
	called := false

	handler := LimitRequestBody(10)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true

		assert.Equal(t, http.NoBody, r.Body)
	}))

	r := httptest.NewRequest(http.MethodGet, "/", nil)

	handler.ServeHTTP(NewResponse(), r)

	assert.True(t, called)
}
