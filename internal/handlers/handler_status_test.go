// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/authelia/authelia/v4/internal/headers"
	"github.com/authelia/authelia/v4/internal/mocks"
)

func TestStatus(t *testing.T) {
	testCases := []struct {
		name string
		code int
	}{
		{"ShouldHandleOK", http.StatusOK},
		{"ShouldHandleNotFound", http.StatusNotFound},
		{"ShouldHandleMethodNotAllowed", http.StatusMethodNotAllowed},
		{"ShouldHandleBadGateway", http.StatusBadGateway},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()

			Status(tc.code)(w, httptest.NewRequest(http.MethodGet, "/", nil))

			assert.Equal(t, tc.code, w.Code)
			assert.Equal(t, fmt.Sprintf("%d %s", tc.code, http.StatusText(tc.code)), w.Body.String())
			assert.Equal(t, "text/plain; charset=utf-8", w.Header().Get(headers.ContentType))
		})
	}
}

func TestSetStatusCodeResponse(t *testing.T) {
	testCases := []struct {
		name string
		code int
	}{
		{"ShouldHandleOK", http.StatusOK},
		{"ShouldHandleForbidden", http.StatusForbidden},
		{"ShouldHandleUnauthorized", http.StatusUnauthorized},
		{"ShouldHandleInternalServerError", http.StatusInternalServerError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Response.Header().Set(headers.Location, "https://example.com")
			mock.Ctx.SetBodyString("this should be discarded")

			SetStatusCodeResponse(mock.Ctx.Response, tc.code)

			assert.Equal(t, tc.code, mock.Ctx.Response.StatusCode())
			assert.Equal(t, fmt.Sprintf("%d %s", tc.code, http.StatusText(tc.code)), string(mock.Ctx.Response.Body()))
			assert.Equal(t, "text/plain; charset=utf-8", mock.Ctx.Response.Header().Get(headers.ContentType))
			assert.NotContains(t, mock.Ctx.Response.Header(), headers.Location)
		})
	}
}
