// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/headers"
	"github.com/authelia/authelia/v4/internal/mocks"
)

func TestWebAuthnWellKnownGET(t *testing.T) {
	testCases := []struct {
		name                string
		setup               func(t *testing.T, mock *mocks.MockAutheliaCtx)
		expectedStatus      int
		expectedBody        string
		expectedContentType string
	}{
		{
			"ShouldReturnBadRequestWhenOriginCannotBeDetermined",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				t.Helper()

				mock.Ctx.Request.Header.Del(headers.XForwardedHost)
			},
			http.StatusBadRequest,
			"",
			"",
		},
		{
			"ShouldReturnNotFoundWhenNoRelatedOriginConfigured",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				t.Helper()

				mock.Ctx.Configuration.WebAuthn.RelyingParties = nil
			},
			http.StatusNotFound,
			"",
			"",
		},
		{
			"ShouldReturnNotFoundWhenRelatedOriginsEmptyMap",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				t.Helper()

				mock.Ctx.Configuration.WebAuthn.RelyingParties = map[string]schema.WebAuthnRelyingParty{}
			},
			http.StatusNotFound,
			"",
			"",
		},
		{
			"ShouldReturnNotFoundWhenOriginNotInConfig",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				t.Helper()

				mock.Ctx.Configuration.WebAuthn.RelyingParties = map[string]schema.WebAuthnRelyingParty{
					"other.com": {
						Origins: []*url.URL{
							{Scheme: "http", Host: "other.com"},
						},
					},
				}
			},
			http.StatusNotFound,
			"",
			"",
		},
		{
			"ShouldReturnNotFoundWhenHostnameIsOnlyARelatedOrigin",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				t.Helper()

				mock.Ctx.Configuration.WebAuthn.RelyingParties = map[string]schema.WebAuthnRelyingParty{
					"example.com": {
						Origins: []*url.URL{
							{Scheme: "https", Host: "example.com"},
							{Scheme: "https", Host: "login.example.com:8080"},
						},
					},
				}
			},
			http.StatusNotFound,
			"",
			"",
		},
		{
			"ShouldReturnOriginsWhenMatched",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				t.Helper()

				mock.Ctx.Configuration.WebAuthn.RelyingParties = map[string]schema.WebAuthnRelyingParty{
					"login.example.com": {
						Origins: []*url.URL{
							{Scheme: "https", Host: "login.example.com"},
							{Scheme: "https", Host: "auth.example.com"},
						},
					},
				}
			},
			http.StatusOK,
			"{\"origins\":[\"https://login.example.com\",\"https://auth.example.com\"]}\n",
			"application/json; charset=utf-8",
		},
		{
			"ShouldReturnSingleOriginWhenMatched",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				t.Helper()

				mock.Ctx.Request.Header.Set(headers.XForwardedHost, "example.com")

				mock.Ctx.Configuration.WebAuthn.RelyingParties = map[string]schema.WebAuthnRelyingParty{
					"example.com": {
						Origins: []*url.URL{
							{Scheme: "https", Host: "login.example.com"},
						},
					},
				}
			},
			http.StatusOK,
			"{\"origins\":[\"https://login.example.com\"]}\n",
			"application/json; charset=utf-8",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			if tc.setup != nil {
				tc.setup(t, mock)
			}

			WebAuthnWellKnownGET(mock.Ctx)

			assert.Equal(t, tc.expectedStatus, mock.Ctx.Response.StatusCode())

			if tc.expectedBody != "" {
				assert.Equal(t, tc.expectedBody, string(mock.Ctx.Response.Body()))
			}

			if tc.expectedContentType != "" {
				assert.Equal(t, tc.expectedContentType, mock.Ctx.Response.Header().Get(headers.ContentType))
			}
		})
	}
}
