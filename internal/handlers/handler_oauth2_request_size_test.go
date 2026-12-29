// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"cmp"
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
)

func TestOAuth2StoredRequestSize(t *testing.T) {
	authorization := newTestOIDCAuthorizationValues()

	par := newTestOIDCAuthorizationValues()
	par.Set(testOIDCFormParameterClientSecret, testOIDCClientSecretValue)

	device := url.Values{oidc.FormParameterClientID: []string{testOIDCDeviceCodeID}, testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue}, oidc.FormParameterScope: []string{oidc.ScopeOpenID}}

	endpoints := []struct {
		name    string
		uri     string
		handler middlewares.AutheliaHandlerFunc
		values  url.Values
		limit   int
		success int
	}{
		{"Authorization", testOIDCAuthorizationEndpoint, OAuth2AuthorizationPOST, authorization, 10 << 10, http.StatusSeeOther},
		{"PushedAuthorization", testOIDCPAREndpoint, OAuth2PushedAuthorizationRequest, par, oauth2RequestFormMaxBytes, http.StatusCreated},
		{"DeviceAuthorization", testOIDCDeviceAuthorizationEndpoint, OAuth2DeviceAuthorizationPOST, device, 32 << 10, http.StatusOK},
	}

	testCases := []struct {
		name     string
		have     string
		size     int
		expected bool
	}{
		{"ShouldStoreLargeForm", "a", 0, true},
		{"ShouldRefuseLargeBody", "a", oauth2RequestBodyMaxBytes + 1, false},
		{"ShouldRefuseBodyWithLargeEncodedForm", "<", oauth2RequestBodyMaxBytes / 2, false},
	}

	for _, endpoint := range endpoints {
		for _, tc := range testCases {
			t.Run(endpoint.name+"/"+tc.name, func(t *testing.T) {
				mock := mocks.NewMockAutheliaCtx(t)
				defer mock.Close()

				config := newTestOIDCConfig(t)
				config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t), newTestOIDCDeviceCodeClient(t)}

				setupTestOIDCProvider(t, mock, config)

				var form string

				if tc.expected {
					mock.StorageMock.EXPECT().LoadOAuth2DeviceCodeSessionByUserCode(gomock.Any(), gomock.Any()).Return(nil, sql.ErrNoRows).AnyTimes()
					mock.StorageMock.EXPECT().SaveOAuth2ConsentSession(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, consent *model.OAuth2ConsentSession) error {
						form = consent.Form

						return nil
					}).AnyTimes()
					mock.StorageMock.EXPECT().SaveOAuth2PushedAuthorizationSession(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, par model.OAuth2PushedAuthorizationSession) error {
						form = par.Form

						return nil
					}).AnyTimes()
					mock.StorageMock.EXPECT().SaveOAuth2DeviceCodeSession(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, device *model.OAuth2DeviceCodeSession) error {
						form = device.Form

						return nil
					}).AnyTimes()
				}

				body := endpoint.values.Encode() + "&extra="
				body += strings.Repeat(tc.have, cmp.Or(tc.size, endpoint.limit)-len(body))

				r := httptest.NewRequest(fasthttp.MethodPost, endpoint.uri, strings.NewReader(body))
				r.Header.Set(fasthttp.HeaderContentType, "application/x-www-form-urlencoded")

				rw := httptest.NewRecorder()

				endpoint.handler(mock.Ctx, rw, r.WithContext(mock.Ctx))

				if tc.expected {
					require.Equal(t, endpoint.success, rw.Code, rw.Body.String())
					assert.NotEmpty(t, form)
					assert.LessOrEqual(t, len(form), oauth2RequestFormMaxBytes)

					return
				}

				assert.Contains(t, rw.Header().Get(fasthttp.HeaderLocation)+rw.Body.String(), "invalid_request")
			})
		}
	}
}
