// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestOAuth2AuthorizationRateLimit(t *testing.T) {
	authenticated := newTestOIDCUserSession(1)

	testCases := []struct {
		name     string
		method   string
		handler  middlewares.AutheliaHandlerFunc
		session  *session.UserSession
		expected bool
	}{
		{"ShouldLimitAnonymousGET", fasthttp.MethodGet, OAuth2AuthorizationGET, nil, true},
		{"ShouldLimitPOST", fasthttp.MethodPost, OAuth2AuthorizationPOST, nil, true},
		{"ShouldNotLimitAuthenticatedGET", fasthttp.MethodGet, OAuth2AuthorizationGET, &authenticated, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var mock *mocks.MockAutheliaCtx

			if tc.session == nil {
				mock = mocks.NewMockAutheliaCtx(t)
			} else {
				mock = mocks.NewMockAutheliaCtxWithUserSession(t, *tc.session)
			}

			defer mock.Close()

			client := newTestOIDCAuthorizationCodeClient(t)
			client.AuthorizationPolicy = "two_factor"

			config := newTestOIDCConfig(t)
			config.Clients = []schema.IdentityProvidersOpenIDConnectClient{client}

			setupTestOIDCProvider(t, mock, config)

			if tc.session != nil {
				setupTestOIDCUserDetails(t, mock)
			}

			saved := 2

			if tc.expected {
				saved = 1
			}

			mock.StorageMock.EXPECT().SaveOAuth2ConsentSession(gomock.Any(), gomock.Any()).Return(nil).Times(saved)

			middleware := middlewares.NewRateLimiter(middlewares.WithRateLimitBuckets(middlewares.RateLimitBucketConfig{Period: time.Minute, Requests: 1})).MiddlewareDeferred()

			for i := range 2 {
				rw, r := newTestOAuth2Request(t, tc.method, testOIDCAuthorizationEndpoint, newTestOIDCAuthorizationValues())

				middleware(func(ctx *middlewares.AutheliaCtx) { tc.handler(ctx, rw, r) })(mock.Ctx)

				if i == 1 && tc.expected {
					require.Equal(t, http.StatusTooManyRequests, rw.Code)
					assert.NotEmpty(t, rw.Header().Get(fasthttp.HeaderRetryAfter))
					assert.Empty(t, rw.Header().Get(fasthttp.HeaderLocation))
					assert.Contains(t, rw.Body.String(), "temporarily_unavailable")

					continue
				}

				require.Equal(t, http.StatusSeeOther, rw.Code)
			}
		})
	}
}
