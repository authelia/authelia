// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/headers"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestOAuth2HandlersShouldRejectBodyReadErrors(t *testing.T) {
	testCases := []struct {
		name    string
		method  string
		path    string
		handler middlewares.RequestHandler
	}{
		{"ShouldRejectDeviceAuthorizationPOST", http.MethodPost, "/api/oidc/device-authorization", OAuth2DeviceAuthorizationPOST},
		{"ShouldRejectDeviceAuthorizationPUT", http.MethodPut, "/api/oidc/device-authorization", OAuth2DeviceAuthorizationPUT},
		{"ShouldRejectPushedAuthorizationRequest", http.MethodPost, "/api/oidc/pushed-authorization-request", OAuth2PushedAuthorizationRequest},
		{"ShouldRejectTokenPOST", http.MethodPost, "/api/oidc/token", OAuth2TokenPOST},
		{"ShouldRejectUserinfoPOST", http.MethodPost, "/api/oidc/userinfo", OpenIDConnectUserinfo},
		{"ShouldRejectIntrospectionPOST", http.MethodPost, "/api/oidc/introspection", OAuth2IntrospectionPOST},
		{"ShouldRejectRevocationPOST", http.MethodPost, "/api/oidc/revocation", OAuth2RevocationPOST},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtxWithUserSession(t, session.UserSession{Username: "john", CookieDomain: "example.com"})
			defer mock.Close()

			setupTestOIDCProvider(t, mock, nil)

			setTestOAuth2BodyReadError(mock, tc.method, tc.path)

			tc.handler(mock.Ctx)

			assert.Equal(t, http.StatusBadRequest, mock.Ctx.Response.StatusCode())
			assert.Equal(t, "application/json; charset=utf-8", mock.Ctx.Response.Header().Get(headers.ContentType))

			response := map[string]any{}

			require.NoError(t, json.Unmarshal(mock.Ctx.Response.Body(), &response))

			assert.Equal(t, "invalid_request", response["error"])

			entry := mock.Hook.LastEntry()

			require.NotNil(t, entry)

			assert.Equal(t, logrus.ErrorLevel, entry.Level)
			assert.Contains(t, fmt.Sprintf("%s %v", entry.Message, entry.Data[logrus.ErrorKey]), "read failure")
		})
	}
}

func TestOAuth2AuthorizationPOSTShouldRejectBodyReadErrors(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	setupTestOIDCProvider(t, mock, nil)

	setTestOAuth2BodyReadError(mock, http.MethodPost, "/api/oidc/authorization")

	OAuth2AuthorizationPOST(mock.Ctx)

	assert.Equal(t, http.StatusSeeOther, mock.Ctx.Response.StatusCode())

	location, err := url.Parse(mock.Ctx.Response.Header().Get(headers.Location))
	require.NoError(t, err)

	assert.Equal(t, "invalid_request", location.Query().Get("error"))
	assert.Equal(t, "400", location.Query().Get("error_status_code"))
	assert.Contains(t, mock.Hook.LastEntry().Message, "read failure")
}

func setTestOAuth2BodyReadError(mock *mocks.MockAutheliaCtx, method, path string) {
	mock.Ctx.Response.Reset()
	mock.SetRequestMethod(method)
	mock.SetRequestURI(path)

	mock.Ctx.Request.Body = io.NopCloser(io.MultiReader(strings.NewReader("grant_type=client_credentials&"), iotest.ErrReader(errors.New("read failure"))))
	mock.Ctx.Request.ContentLength = -1
	mock.Ctx.Request.Header.Set(headers.ContentType, "application/x-www-form-urlencoded")
}
