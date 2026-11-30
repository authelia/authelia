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
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/headers"
)

type testBridgeBody struct {
	Value string `json:"value"`
}

func newTestBridgeParseBody() http.Handler {
	return LimitRequestBody(RequestBodyLimitAPI)(NewBridgeBuilder(schema.Configuration{}, NewProvidersBasic()).Build()(func(ctx *AutheliaCtx) {
		var body testBridgeBody

		if err := ctx.ParseBody(&body); err != nil {
			ctx.ReplyBadRequest()

			return
		}

		ctx.ReplyOK()
	}))
}

func newTestOverrunBody() io.Reader {
	return strings.NewReader(`{"value":"` + strings.Repeat("a", 70000) + `"}`)
}

func TestBridgeShouldReply413OnChunkedOverrun(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", newTestOverrunBody())
	r.ContentLength = -1
	r.Header.Set(headers.Accept, "text/html")

	w := httptest.NewRecorder()

	newTestBridgeParseBody().ServeHTTP(w, r)

	assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
	assert.Equal(t, "413 Request Entity Too Large", w.Body.String())
	assert.Equal(t, "text/plain; charset=utf-8", w.Header().Get(headers.ContentType))
}

func TestBridgeShouldReply413JSONOnChunkedOverrun(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", newTestOverrunBody())
	r.ContentLength = -1
	r.Header.Set(headers.Accept, "application/json")

	w := NewResponse()

	newTestBridgeParseBody().ServeHTTP(w, r)

	assert.Equal(t, http.StatusRequestEntityTooLarge, w.StatusCode())
	assert.JSONEq(t, `{"status":"KO","message":"Request Entity Too Large"}`, string(w.Body()))
	assert.Equal(t, ContentTypeApplicationJSON, w.Header().Get(headers.ContentType))
}

func TestBridgeShouldReplyWithinLimit(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"value":"abc"}`))
	r.ContentLength = -1

	w := httptest.NewRecorder()

	newTestBridgeParseBody().ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, `{"status":"OK"}`, w.Body.String())
	assert.Equal(t, "15", w.Header().Get(headers.ContentLength))
}

func TestBridgeShouldUseBufferedResponse(t *testing.T) {
	var actual *Response

	w := NewResponse()

	NewBridgeBuilder(schema.Configuration{}, NewProvidersBasic()).Build()(func(ctx *AutheliaCtx) {
		actual = ctx.Response

		ctx.SetStatusCode(http.StatusTeapot)
	}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))

	assert.Same(t, w, actual)
	assert.Equal(t, http.StatusTeapot, w.StatusCode())
}

func TestBridgeShouldApplyMiddlewaresInOrder(t *testing.T) {
	pre := func(name string) Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(name))

				next.ServeHTTP(w, r)
			})
		}
	}

	post := func(name string) AutheliaMiddleware {
		return func(next RequestHandler) RequestHandler {
			return func(ctx *AutheliaCtx) {
				_, _ = ctx.Response.Write([]byte(name))

				next(ctx)
			}
		}
	}

	w := NewResponse()

	NewBridgeBuilder(schema.Configuration{}, NewProvidersBasic()).
		WithPreMiddlewares(pre("A"), nil, pre("B")).
		WithPostMiddlewares(post("C"), nil, post("D")).
		Build()(func(ctx *AutheliaCtx) {
		_, _ = ctx.Response.Write([]byte("E"))
	}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))

	assert.Equal(t, "ABCDE", string(w.Body()))
}

func TestPostBodyIsReReadable(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("example body"))

	ctx := NewAutheliaCtx(NewResponse(), r, schema.Configuration{}, NewProvidersBasic())

	body, err := ctx.PostBody()
	require.NoError(t, err)
	assert.Equal(t, "example body", string(body))

	again, err := io.ReadAll(ctx.Request.Body)
	require.NoError(t, err)
	assert.Equal(t, "example body", string(again))

	body, err = ctx.PostBody()
	require.NoError(t, err)
	assert.Equal(t, "example body", string(body))

	again, err = io.ReadAll(ctx.Request.Body)
	require.NoError(t, err)
	assert.Equal(t, "example body", string(again))
}

func TestPostBodyShouldHandleNoBody(t *testing.T) {
	testCases := []struct {
		name string
		body io.ReadCloser
	}{
		{"ShouldHandleNil", nil},
		{"ShouldHandleNoBody", http.NoBody},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", nil)
			r.Body = tc.body

			ctx := NewAutheliaCtx(NewResponse(), r, schema.Configuration{}, NewProvidersBasic())

			body, err := ctx.PostBody()
			require.NoError(t, err)
			assert.Empty(t, body)

			again, err := io.ReadAll(ctx.Request.Body)
			require.NoError(t, err)
			assert.Empty(t, again)
		})
	}
}

func TestPostBodyShouldCacheError(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Body = http.MaxBytesReader(NewResponse(), io.NopCloser(bytes.NewReader(bytes.Repeat([]byte("a"), 20))), 10)

	ctx := NewAutheliaCtx(NewResponse(), r, schema.Configuration{}, NewProvidersBasic())

	_, err := ctx.PostBody()
	require.Error(t, err)

	_, again := ctx.PostBody()
	assert.Equal(t, err, again)

	var e *http.MaxBytesError

	assert.True(t, errors.As(again, &e))
}

func TestBridgeAdaptorShouldReply413OnChunkedOverrunInParseForm(t *testing.T) {
	var invoked bool

	handler := LimitRequestBody(64)(NewBridgeBuilder(schema.Configuration{}, NewProvidersBasic()).Build()(
		NewHTTPToAutheliaHandlerAdaptor(func(ctx *AutheliaCtx, rw http.ResponseWriter, r *http.Request) {
			invoked = true

			if err := r.ParseForm(); err != nil {
				rw.WriteHeader(http.StatusBadRequest)

				return
			}

			rw.WriteHeader(http.StatusOK)
		}),
	))

	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("value="+strings.Repeat("a", 1024)))
	r.ContentLength = -1
	r.Header.Set(headers.ContentType, "application/x-www-form-urlencoded")

	w := httptest.NewRecorder()

	handler.ServeHTTP(w, r)

	assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
	assert.False(t, invoked)
}

func TestAutheliaCtxResetBodyShouldRereadRequestBody(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("a"))

	ctx := NewAutheliaCtx(NewResponse(), r, schema.Configuration{}, NewProvidersBasic())

	body, err := ctx.PostBody()
	require.NoError(t, err)
	assert.Equal(t, "a", string(body))

	ctx.Request.Body = io.NopCloser(strings.NewReader("b"))

	body, err = ctx.PostBody()
	require.NoError(t, err)
	assert.Equal(t, "a", string(body))

	ctx.Request.Body = io.NopCloser(strings.NewReader("b"))

	ctx.ResetBody()

	body, err = ctx.PostBody()
	require.NoError(t, err)
	assert.Equal(t, "b", string(body))

	ctx.Request.Body = http.MaxBytesReader(NewResponse(), io.NopCloser(bytes.NewReader(bytes.Repeat([]byte("a"), 20))), 10)

	ctx.ResetBody()

	_, err = ctx.PostBody()
	require.Error(t, err)

	ctx.Request.Body = io.NopCloser(strings.NewReader("c"))

	ctx.ResetBody()

	body, err = ctx.PostBody()
	require.NoError(t, err)
	assert.Equal(t, "c", string(body))
}

func newTestOverrunForm() *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("value="+strings.Repeat("a", 1024)))
	r.ContentLength = -1
	r.Header.Set(headers.ContentType, "application/x-www-form-urlencoded")

	return r
}

func TestBridgeShouldReply413OnOverrunOutsidePostBody(t *testing.T) {
	testCases := []struct {
		name    string
		handler RequestHandler
	}{
		{
			"ShouldReply413OnDirectBodyRead",
			func(ctx *AutheliaCtx) {
				if _, err := io.ReadAll(ctx.Request.Body); err != nil {
					ctx.ReplyBadRequest()

					return
				}

				ctx.ReplyOK()
			},
		},
		{
			"ShouldReply413OnDirectBodyReadIgnoringError",
			func(ctx *AutheliaCtx) {
				_, _ = io.ReadAll(ctx.Request.Body)

				ctx.ReplyOK()
			},
		},
		{
			"ShouldReply413OnParseForm",
			func(ctx *AutheliaCtx) {
				if err := ctx.Request.ParseForm(); err != nil {
					ctx.ReplyBadRequest()

					return
				}

				ctx.ReplyOK()
			},
		},
		{
			"ShouldReply413OnInnerMaxBytesReaderLargerThanOuter",
			func(ctx *AutheliaCtx) {
				ctx.Request.Body = http.MaxBytesReader(ctx.Response, ctx.Request.Body, 10<<20)

				if err := ctx.Request.ParseForm(); err != nil {
					ctx.ReplyBadRequest()

					return
				}

				ctx.ReplyOK()
			},
		},
		{
			"ShouldReply413OnPostBody",
			func(ctx *AutheliaCtx) {
				if _, err := ctx.PostBody(); err != nil {
					ctx.ReplyBadRequest()

					return
				}

				ctx.ReplyOK()
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			handler := LimitRequestBody(64)(NewBridgeBuilder(schema.Configuration{}, NewProvidersBasic()).Build()(tc.handler))

			w := httptest.NewRecorder()

			handler.ServeHTTP(w, newTestOverrunForm())

			assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
			assert.Equal(t, "413 Request Entity Too Large", w.Body.String())
		})
	}
}

func TestBridgeShouldNotReply413OnInnerMaxBytesReaderSmallerThanOuter(t *testing.T) {
	handler := LimitRequestBody(4096)(NewBridgeBuilder(schema.Configuration{}, NewProvidersBasic()).Build()(func(ctx *AutheliaCtx) {
		ctx.Request.Body = http.MaxBytesReader(ctx.Response, ctx.Request.Body, 64)

		if err := ctx.Request.ParseForm(); err != nil {
			ctx.ReplyBadRequest()

			return
		}

		ctx.ReplyOK()
	}))

	w := httptest.NewRecorder()

	handler.ServeHTTP(w, newTestOverrunForm())

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestBridgeShouldNotReply413OnOtherReadError(t *testing.T) {
	handler := LimitRequestBody(64)(NewBridgeBuilder(schema.Configuration{}, NewProvidersBasic()).Build()(func(ctx *AutheliaCtx) {
		if _, err := io.ReadAll(ctx.Request.Body); err != nil {
			ctx.ReplyBadRequest()

			return
		}

		ctx.ReplyOK()
	}))

	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Body = io.NopCloser(iotest.ErrReader(errors.New("read failure")))
	r.ContentLength = -1

	w := httptest.NewRecorder()

	handler.ServeHTTP(w, r)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestBridgeShouldReply413AndCloseConnectionOnServerOverrun(t *testing.T) {
	server := httptest.NewServer(LimitRequestBody(64)(NewBridgeBuilder(schema.Configuration{}, NewProvidersBasic()).Build()(func(ctx *AutheliaCtx) {
		_, _ = io.ReadAll(ctx.Request.Body)

		ctx.ReplyOK()
	})))

	defer server.Close()

	r, err := http.NewRequest(http.MethodPost, server.URL, io.NopCloser(strings.NewReader(strings.Repeat("a", 4096))))
	require.NoError(t, err)

	r.ContentLength = -1

	resp, err := server.Client().Do(r)
	require.NoError(t, err)

	defer resp.Body.Close()

	assert.Equal(t, http.StatusRequestEntityTooLarge, resp.StatusCode)
	assert.True(t, resp.Close)
}

func TestBridgeShouldPassRequest(t *testing.T) {
	var (
		request *http.Request
		body    []byte
		err     error
	)

	handler := NewBridgeBuilder(schema.Configuration{}, NewProvidersBasic()).Build()(func(ctx *AutheliaCtx) {
		request = ctx.Request

		body, err = io.ReadAll(ctx.Request.Body)
	})

	r := httptest.NewRequest(http.MethodPost, "http://auth.example.com/api/oidc/token?example=abc", strings.NewReader("grant_type=authorization_code"))
	r.RemoteAddr = "192.168.1.5:41234"

	handler.ServeHTTP(NewResponse(), r)

	require.NotNil(t, request)
	require.NoError(t, err)

	assert.Equal(t, "grant_type=authorization_code", string(body))
	assert.Equal(t, http.MethodPost, request.Method)
	assert.Equal(t, "auth.example.com", request.Host)
	assert.Equal(t, "192.168.1.5:41234", request.RemoteAddr)
	assert.Equal(t, int64(29), request.ContentLength)
	assert.Equal(t, "/api/oidc/token", request.URL.Path)
	assert.Equal(t, "example=abc", request.URL.RawQuery)
	assert.Equal(t, "abc", request.URL.Query().Get("example"))
}
