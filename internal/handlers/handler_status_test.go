// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/headers"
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
			ctx := &fasthttp.RequestCtx{}

			Status(tc.code)(ctx)

			assert.Equal(t, tc.code, ctx.Response.StatusCode())
			assert.Equal(t, fmt.Sprintf("%d %s", tc.code, http.StatusText(tc.code)), string(ctx.Response.Body()))
			assert.Equal(t, "text/plain; charset=utf-8", string(ctx.Response.Header.ContentType()))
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
			ctx := &fasthttp.RequestCtx{}

			ctx.Response.Header.Set(headers.Location, "https://example.com")
			ctx.SetBodyString("this should be discarded")

			SetStatusCodeResponse(ctx, tc.code)

			assert.Equal(t, tc.code, ctx.Response.StatusCode())
			assert.Equal(t, fmt.Sprintf("%d %s", tc.code, http.StatusText(tc.code)), string(ctx.Response.Body()))
			assert.Equal(t, "text/plain; charset=utf-8", string(ctx.Response.Header.ContentType()))
			assert.Equal(t, "", string(ctx.Response.Header.Peek(headers.Location)))
		})
	}
}
