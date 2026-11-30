// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"bytes"
	"errors"
	"fmt"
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

func TestLimitRequestBodyShouldMatchBridgeResponse(t *testing.T) {
	testCases := []struct {
		name   string
		accept string
	}{
		{"ShouldReplyJSON", "application/json"},
		{"ShouldReplyJSONWhenFirstAcceptsAny", "*/*"},
		{"ShouldReplyJSONWithParameters", "text/html, application/json;q=0.9"},
		{"ShouldReplyText", "text/html"},
		{"ShouldReplyTextWithoutAccept", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			responses := make([]*httptest.ResponseRecorder, 0, 2)

			for _, contentLength := range []int64{70002, -1} {
				r := httptest.NewRequest(http.MethodPost, "/", newTestOverrunBody())
				r.ContentLength = contentLength

				if tc.accept != "" {
					r.Header.Set(headers.Accept, tc.accept)
				}

				w := httptest.NewRecorder()

				newTestBridgeParseBody().ServeHTTP(w, r)

				assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)

				responses = append(responses, w)
			}

			assert.Equal(t, responses[1].Body.String(), responses[0].Body.String())
			assert.Equal(t, responses[1].Header().Get(headers.ContentType), responses[0].Header().Get(headers.ContentType))
		})
	}
}

func TestLimitRequestBodyShouldReplyJSONOnContentLength(t *testing.T) {
	for _, w := range []http.ResponseWriter{httptest.NewRecorder(), NewResponse()} {
		r := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(bytes.Repeat([]byte("a"), 11)))
		r.Header.Set(headers.Accept, "application/json")

		LimitRequestBody(10)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fail()
		})).ServeHTTP(w, r)

		switch resp := w.(type) {
		case *httptest.ResponseRecorder:
			assert.Equal(t, http.StatusRequestEntityTooLarge, resp.Code)
			assert.JSONEq(t, `{"status":"KO","message":"Request Entity Too Large"}`, resp.Body.String())
			assert.Equal(t, ContentTypeApplicationJSON, resp.Header().Get(headers.ContentType))
		case *Response:
			assert.Equal(t, http.StatusRequestEntityTooLarge, resp.StatusCode())
			assert.JSONEq(t, `{"status":"KO","message":"Request Entity Too Large"}`, string(resp.Body()))
			assert.Equal(t, ContentTypeApplicationJSON, resp.Header().Get(headers.ContentType))
		}
	}
}

func TestLimitRequestBodyShouldPassThroughWithoutLimit(t *testing.T) {
	for _, limit := range []int64{0, -1} {
		t.Run(fmt.Sprintf("Limit%d", limit), func(t *testing.T) {
			body := bytes.NewReader(bytes.Repeat([]byte("a"), 100))

			var (
				called bool
				data   []byte
				err    error
			)

			r := httptest.NewRequest(http.MethodPost, "/", body)

			reader := r.Body

			LimitRequestBody(limit)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true

				assert.Equal(t, reader, r.Body)

				data, err = io.ReadAll(r.Body)
			})).ServeHTTP(NewResponse(), r)

			assert.True(t, called)
			require.NoError(t, err)
			assert.Len(t, data, 100)
		})
	}
}

type testCloseRecorder struct {
	io.Reader

	closed bool
}

func (r *testCloseRecorder) Close() error {
	r.closed = true

	return nil
}

func TestLimitRequestBodyShouldPreserveCloser(t *testing.T) {
	body := &testCloseRecorder{Reader: bytes.NewReader(bytes.Repeat([]byte("a"), 5))}

	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Body = body

	LimitRequestBody(10)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.Body.Close())
	})).ServeHTTP(NewResponse(), r)

	assert.True(t, body.closed)
}

func TestLimitRequestBodyShouldRecordOverrun(t *testing.T) {
	testCases := []struct {
		name     string
		size     int
		expected bool
	}{
		{"ShouldRecordOverrun", 11, true},
		{"ShouldNotRecordAtLimit", 10, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var actual bool

			r := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(bytes.Repeat([]byte("a"), tc.size)))
			r.ContentLength = -1

			LimitRequestBody(100)(LimitRequestBody(10)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.ReadAll(r.Body)

				actual = isRequestBodyTooLarge(r)
			}))).ServeHTTP(NewResponse(), r)

			assert.Equal(t, tc.expected, actual)
		})
	}
}
