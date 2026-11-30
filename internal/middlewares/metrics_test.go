// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestNewMetricsRequest(t *testing.T) {
	testCases := []struct {
		name       string
		method     string
		statusCode int
		expected   string
	}{
		{"ShouldRecordGET200", http.MethodGet, http.StatusOK, http.MethodGet},
		{"ShouldRecordPOST401", http.MethodPost, http.StatusUnauthorized, http.MethodPost},
		{"ShouldRecordDELETE404", http.MethodDelete, http.StatusNotFound, http.MethodDelete},
		{"ShouldRecordPUT500", http.MethodPut, http.StatusInternalServerError, http.MethodPut},
		{"ShouldRecordRFC4918Method", schema.MethodPropFind, http.StatusMultiStatus, schema.MethodPropFind},
		{"ShouldRecordIANAMethod", schema.MethodQuery, http.StatusOK, schema.MethodQuery},
		{"ShouldRecordLowercaseMethodUppercased", "get", http.StatusOK, http.MethodGet},
		{"ShouldRecordUnknownMethodAsUNKNOWN", "FOO", http.StatusMethodNotAllowed, "UNKNOWN"},
	}

	t.Run("ShouldReturnNilWhenRecorderNil", func(t *testing.T) {
		assert.Nil(t, NewMetricsRequest(nil))
	})

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := &mockMetricsRecorder{}

			middleware := NewMetricsRequest(recorder)

			require.NotNil(t, middleware)

			nextCalled := false

			handler := middleware(func(ctx *fasthttp.RequestCtx) {
				nextCalled = true

				ctx.Response.SetStatusCode(tc.statusCode)
			})

			ctx := newRequestCtx(tc.method, 0)
			handler(ctx)

			assert.True(t, nextCalled)
			require.Len(t, recorder.requestCalls, 1)
			assert.Equal(t, strconv.Itoa(tc.statusCode), recorder.requestCalls[0].statusCode)
			assert.Equal(t, tc.expected, recorder.requestCalls[0].requestMethod)
			assert.True(t, recorder.requestCalls[0].elapsed >= 0)
		})
	}
}

func TestNewMetricsRequestOpenIDConnect(t *testing.T) {
	testCases := []struct {
		name             string
		endpoint         string
		statusCode       int
		expectedEndpoint string
	}{
		{"ShouldRecordTokenEndpoint", "token", http.StatusOK, "token"},
		{"ShouldRecordWithHyphenReplacement", "pushed-authorization-request", http.StatusOK, "pushed_authorization_request"},
		{"ShouldRecordUserinfoEndpoint", "userinfo", http.StatusForbidden, "userinfo"},
	}

	t.Run("ShouldReturnNilWhenRecorderNil", func(t *testing.T) {
		assert.Nil(t, NewMetricsRequestOpenIDConnect(nil, "token"))
	})

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := &mockMetricsRecorder{}

			middleware := NewMetricsRequestOpenIDConnect(recorder, tc.endpoint)

			require.NotNil(t, middleware)

			nextCalled := false

			handler := middleware(func(ctx *fasthttp.RequestCtx) {
				nextCalled = true

				ctx.Response.SetStatusCode(tc.statusCode)
			})

			ctx := newRequestCtx(http.MethodPost, 0)
			handler(ctx)

			assert.True(t, nextCalled)
			require.Len(t, recorder.oidcCalls, 1)
			assert.Equal(t, tc.expectedEndpoint, recorder.oidcCalls[0].endpoint)
			assert.True(t, recorder.oidcCalls[0].elapsed >= 0)
		})
	}
}

func TestNewMetricsAuthzRequest(t *testing.T) {
	testCases := []struct {
		name       string
		statusCode int
	}{
		{"ShouldRecordAuthz200", http.StatusOK},
		{"ShouldRecordAuthz401", http.StatusUnauthorized},
		{"ShouldRecordAuthz403", http.StatusForbidden},
	}

	t.Run("ShouldReturnNilWhenRecorderNil", func(t *testing.T) {
		assert.Nil(t, NewMetricsAuthzRequest(nil))
	})

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := &mockMetricsRecorder{}

			middleware := NewMetricsAuthzRequest(recorder)

			require.NotNil(t, middleware)

			nextCalled := false

			handler := middleware(func(ctx *fasthttp.RequestCtx) {
				nextCalled = true

				ctx.Response.SetStatusCode(tc.statusCode)
			})

			ctx := newRequestCtx(http.MethodGet, 0)
			handler(ctx)

			assert.True(t, nextCalled)
			require.Len(t, recorder.authzCalls, 1)
			assert.Equal(t, strconv.Itoa(tc.statusCode), recorder.authzCalls[0].statusCode)
		})
	}
}

type mockMetricsRecorder struct {
	requestCalls []mockMetricsRequestCall
	oidcCalls    []mockMetricsOIDCCall
	authzCalls   []mockMetricsAuthzCall
	authDurCalls []mockMetricsAuthDurCall
}

type mockMetricsRequestCall struct {
	statusCode    string
	requestMethod string
	elapsed       time.Duration
}

type mockMetricsOIDCCall struct {
	endpoint   string
	statusCode string
	elapsed    time.Duration
}

type mockMetricsAuthzCall struct {
	statusCode string
}

type mockMetricsAuthDurCall struct {
	success bool
	elapsed time.Duration
}

func (m *mockMetricsRecorder) RecordRequest(statusCode, requestMethod string, elapsed time.Duration) {
	m.requestCalls = append(m.requestCalls, mockMetricsRequestCall{statusCode, requestMethod, elapsed})
}

func (m *mockMetricsRecorder) RecordRequestOpenIDConnect(endpoint, statusCode string, elapsed time.Duration) {
	m.oidcCalls = append(m.oidcCalls, mockMetricsOIDCCall{endpoint, statusCode, elapsed})
}

func (m *mockMetricsRecorder) RecordAuthz(statusCode string) {
	m.authzCalls = append(m.authzCalls, mockMetricsAuthzCall{statusCode})
}

func (m *mockMetricsRecorder) RecordAuthenticationDuration(success bool, elapsed time.Duration) {
	m.authDurCalls = append(m.authDurCalls, mockMetricsAuthDurCall{success, elapsed})
}

func (m *mockMetricsRecorder) RecordRecoveryCodesGenerated(_ int) {}

func newRequestCtx(method string, statusCode int) *fasthttp.RequestCtx {
	var (
		ctx fasthttp.RequestCtx
		req fasthttp.Request
	)

	req.Header.SetMethod(method)

	ctx.Init(&req, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}, nil)

	ctx.Response.SetStatusCode(statusCode)

	return &ctx
}
