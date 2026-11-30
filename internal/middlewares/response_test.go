// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/headers"
)

func TestResponseDefaultsTo200(t *testing.T) {
	resp := NewResponse()

	assert.Equal(t, http.StatusOK, resp.StatusCode())
}

func TestResponseWriteHeaderThenWrite(t *testing.T) {
	resp := NewResponse()

	resp.WriteHeader(http.StatusTeapot)

	n, err := resp.Write([]byte("abc"))
	require.NoError(t, err)

	assert.Equal(t, 3, n)
	assert.Equal(t, http.StatusTeapot, resp.StatusCode())
	assert.Equal(t, []byte("abc"), resp.Body())

	resp.WriteHeader(http.StatusAccepted)

	assert.Equal(t, http.StatusAccepted, resp.StatusCode())
}

func TestResponseWriteImpliesOK(t *testing.T) {
	resp := NewResponse()

	_, err := resp.Write([]byte("x"))
	require.NoError(t, err)

	assert.Equal(t, http.StatusOK, resp.StatusCode())
}

func TestResponseBodyHelpers(t *testing.T) {
	resp := NewResponse()

	resp.SetBodyString("a")
	resp.AppendBodyString("b")

	assert.Equal(t, []byte("ab"), resp.Body())

	resp.SetBody([]byte("z"))

	assert.Equal(t, []byte("z"), resp.Body())

	resp.ResetBody()

	assert.Empty(t, resp.Body())
}

func TestResponseSetBodyShouldNotAliasCallerSlice(t *testing.T) {
	backing := make([]byte, 3, 16)
	copy(backing, "abc")

	resp := NewResponse()

	resp.SetBody(backing)

	_, err := resp.Write([]byte("def"))
	require.NoError(t, err)

	assert.Equal(t, []byte("abcdef"), resp.Body())
	assert.Equal(t, []byte("abc"), backing)
	assert.Equal(t, make([]byte, 13), backing[len(backing):cap(backing)])
}

func TestResponseResetClearsAll(t *testing.T) {
	resp := NewResponse()

	resp.SetStatusCode(http.StatusTeapot)
	resp.Header().Set("X-Test", "value")
	resp.SetBodyString("body")

	resp.Reset()

	assert.Equal(t, http.StatusOK, resp.StatusCode())
	assert.Empty(t, resp.Header())
	assert.Empty(t, resp.Body())
}

func TestResponseFlushWritesStatusHeadersBody(t *testing.T) {
	resp := NewResponse()

	resp.SetStatusCode(http.StatusCreated)
	resp.Header().Set("X-Test", "value")
	resp.SetBodyString("hello")

	rec := httptest.NewRecorder()

	require.NoError(t, resp.Flush(rec, false))

	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, "value", rec.Header().Get("X-Test"))
	assert.Equal(t, "5", rec.Header().Get(headers.ContentLength))
	assert.Equal(t, "hello", rec.Body.String())
}

func TestResponseFlushKeepsExplicitContentLength(t *testing.T) {
	resp := NewResponse()

	resp.SetBodyString("hi")
	resp.Header().Set(headers.ContentLength, "42")

	rec := httptest.NewRecorder()

	require.NoError(t, resp.Flush(rec, true))

	assert.Equal(t, "42", rec.Header().Get(headers.ContentLength))
}

func TestResponseBodyRewriteDropsStaleContentLength(t *testing.T) {
	testCases := []struct {
		name     string
		mutate   func(resp *Response)
		expected string
	}{
		{"SetBodyString", func(resp *Response) { resp.SetBodyString("x") }, "1"},
		{"SetBody", func(resp *Response) { resp.SetBody([]byte("xy")) }, "2"},
		{"AppendBodyString", func(resp *Response) { resp.AppendBodyString("x") }, "1"},
		{"ResetBody", func(resp *Response) { resp.ResetBody() }, "0"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp := NewResponse()

			resp.Header().Set(headers.ContentLength, "42")

			tc.mutate(resp)

			rec := httptest.NewRecorder()

			require.NoError(t, resp.Flush(rec, false))

			assert.Equal(t, tc.expected, rec.Header().Get(headers.ContentLength))
		})
	}
}

func TestResponseFlushHEADOmitsBody(t *testing.T) {
	resp := NewResponse()

	resp.SetBodyString("hello")

	rec := &countingWriter{ResponseRecorder: httptest.NewRecorder()}

	require.NoError(t, resp.Flush(rec, true))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, strconv.Itoa(5), rec.Header().Get(headers.ContentLength))
	assert.Equal(t, 0, rec.written)
	assert.Empty(t, rec.Body.String())
}

func TestResponseFlushNoBodyStatuses(t *testing.T) {
	for _, status := range []int{http.StatusContinue, http.StatusNoContent, http.StatusNotModified} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			resp := NewResponse()

			resp.SetStatusCode(status)
			resp.SetBodyString("hello")

			rec := &countingWriter{ResponseRecorder: httptest.NewRecorder()}

			require.NoError(t, resp.Flush(rec, false))

			assert.Equal(t, status, rec.Code)
			assert.Empty(t, rec.Header().Values(headers.ContentLength))
			assert.Equal(t, 0, rec.written)
		})
	}
}

func TestResponseFlushPreservesMultiValueHeaders(t *testing.T) {
	resp := NewResponse()

	resp.Header().Add(headers.SetCookie, "a=1")
	resp.Header().Add(headers.SetCookie, "b=2")

	rec := httptest.NewRecorder()

	require.NoError(t, resp.Flush(rec, false))

	assert.Equal(t, []string{"a=1", "b=2"}, rec.Header().Values(headers.SetCookie))
}

func TestResponseFlushStripsHopByHopHeaders(t *testing.T) {
	resp := NewResponse()

	resp.Header().Set(headers.Connection, "close")
	resp.Header().Set(headers.KeepAlive, "timeout=5")
	resp.Header().Set(headers.TransferEncoding, "chunked")
	resp.Header().Set(headers.Upgrade, "h2c")
	resp.Header().Set(headers.ProxyConnection, "keep-alive")
	resp.Header().Set("X-Keep", "yes")

	rec := httptest.NewRecorder()

	require.NoError(t, resp.Flush(rec, false))

	for _, name := range []string{headers.Connection, headers.KeepAlive, headers.TransferEncoding, headers.Upgrade, headers.ProxyConnection} {
		assert.Empty(t, rec.Header().Values(name), name)
	}

	assert.Equal(t, "yes", rec.Header().Get("X-Keep"))
}

func TestResponseFromWriter(t *testing.T) {
	resp := NewResponse()

	got, ok := ResponseFromWriter(resp)

	assert.True(t, ok)
	assert.Same(t, resp, got)

	got, ok = ResponseFromWriter(httptest.NewRecorder())

	assert.False(t, ok)
	assert.Nil(t, got)
}

func TestBufferUserValueVisibleToOuterAfterNext(t *testing.T) {
	var seen any

	outer := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r)

			seen = UserValue(r, "key")
		})
	}

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SetUserValue(r.WithContext(r.Context()), "key", "value")

		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("ok"))
	})

	handler := Buffer(outer(inner))

	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	assert.Equal(t, "value", seen)
	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Equal(t, "ok", rec.Body.String())
}

func TestBufferHEAD(t *testing.T) {
	handler := Buffer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello"))
	}))

	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/", nil))

	assert.Equal(t, "5", rec.Header().Get(headers.ContentLength))
	assert.Empty(t, rec.Body.String())
}

func TestBufferProvidesResponse(t *testing.T) {
	var ok bool

	handler := Buffer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, ok = ResponseFromWriter(w)
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	assert.True(t, ok)
}

func TestWithRequestState(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)

	assert.Nil(t, UserValue(r, "k"))

	assert.NotPanics(t, func() { SetUserValue(r, "k", "v") })

	assert.Nil(t, UserValue(r, "k"))

	r = WithRequestState(r)

	SetUserValue(r, "k", "v")

	assert.Equal(t, "v", UserValue(r, "k"))

	again := WithRequestState(r)

	assert.Same(t, r, again)
	assert.Equal(t, "v", UserValue(again, "k"))
}

type countingWriter struct {
	*httptest.ResponseRecorder

	written int
}

func (w *countingWriter) Write(b []byte) (int, error) {
	w.written += len(b)

	return w.ResponseRecorder.Write(b)
}
