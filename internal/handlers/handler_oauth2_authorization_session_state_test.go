// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
)

const testOIDCFormParameterSessionState = "session_state"

func TestOAuth2AuthorizationGETSessionState(t *testing.T) {
	testCases := []struct {
		name          string
		enabled       bool
		authenticated bool
		values        func(values url.Values)
		expected      bool
		expectedError string
	}{
		{"ShouldIncludeInSuccessfulResponse", true, true, nil, true, ""},
		{"ShouldNotIncludeWhenDisabled", false, true, nil, false, ""},
		{
			"ShouldNotIncludeWithoutOpenIDScope", true, true,
			func(values url.Values) {
				values.Set(oidc.FormParameterScope, oidc.ScopeProfile)
			},
			false, "",
		},
		{
			"ShouldIncludeInLoginRequiredError", true, false,
			func(values url.Values) {
				values.Set(oidc.FormParameterPrompt, oidc.PromptNone)
			},
			true, "login_required",
		},
		{
			"ShouldNotIncludeInLoginRequiredErrorWhenDisabled", false, false,
			func(values url.Values) {
				values.Set(oidc.FormParameterPrompt, oidc.PromptNone)
			},
			false, "login_required",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			setupTestOIDCSessionManagement(t, mock, tc.enabled)

			if tc.authenticated {
				us := newTestOIDCUserSession(1)

				require.NoError(t, mock.Ctx.SaveSession(&us))
			}

			values := newTestOIDCAuthorizationValues()

			if tc.values != nil {
				tc.values(values)
			}

			rw, r := newTestOAuth2Request(t, fasthttp.MethodGet, testOIDCAuthorizationEndpoint, values)

			OAuth2AuthorizationGET(mock.Ctx, rw, r)

			require.Equal(t, http.StatusSeeOther, rw.Code)

			location, err := url.Parse(rw.Header().Get(fasthttp.HeaderLocation))
			require.NoError(t, err)

			assert.Equal(t, tc.expectedError, location.Query().Get("error"))

			state := mock.Ctx.GetCookie(getTestUserAgentStateCookieName(t, mock))

			if !tc.enabled {
				assert.Empty(t, state)
			}

			if !tc.expected {
				assert.False(t, location.Query().Has(testOIDCFormParameterSessionState))

				return
			}

			require.NotEmpty(t, state)

			origin, ok := oauthelia2.SessionStateOrigin(location)
			require.True(t, ok)

			assert.True(t, oauthelia2.VerifySessionState(testOIDCAuthorizationCodeID, origin, state, location.Query().Get(testOIDCFormParameterSessionState)))
		})
	}
}

func TestOAuth2AuthorizationPOSTShouldNotReplaceUserAgentStateOfCrossSiteRequest(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	setupTestOIDCSessionManagement(t, mock, true)

	name := getTestUserAgentStateCookieName(t, mock)

	mock.Ctx.Request.Header.SetCookie(name, "signed-in-state")

	values := newTestOIDCAuthorizationValues()

	values.Set(oidc.FormParameterResponseType, "invalid")

	rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCAuthorizationEndpoint, values)

	OAuth2AuthorizationPOST(mock.Ctx, rw, r)

	location, err := url.Parse(rw.Header().Get(fasthttp.HeaderLocation))
	require.NoError(t, err)

	require.NotEmpty(t, location.Query().Get("error"))

	origin, ok := oauthelia2.SessionStateOrigin(location)
	require.True(t, ok)

	assert.True(t, oauthelia2.VerifySessionState(testOIDCAuthorizationCodeID, origin, "signed-in-state", location.Query().Get(testOIDCFormParameterSessionState)))
	assert.Empty(t, mock.Ctx.Response.Header.PeekCookie(name))
}

func TestOAuth2AuthorizationGETShouldReplaceStaleUserAgentStateBeforeLogin(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	setupTestOIDCSessionManagement(t, mock, true)

	us := newTestOIDCUserSession(1)

	require.NoError(t, mock.Ctx.SaveSession(&us))

	name := getTestUserAgentStateCookieName(t, mock)
	before := mock.Ctx.GetCookie(name)

	provider, err := mock.Ctx.GetSessionProvider()
	require.NoError(t, err)
	require.NoError(t, provider.DestroyByUsername(mock.Ctx, us.Username))

	mock.Ctx.Response.Header.DelAllCookies()

	mock.Ctx.CacheSession(provider.GetConfig().Domain, nil)

	rw, r := newTestOAuth2Request(t, fasthttp.MethodGet, testOIDCAuthorizationEndpoint, newTestOIDCAuthorizationValues())

	OAuth2AuthorizationGET(mock.Ctx, rw, r)

	assert.NotEmpty(t, before)
	assert.NotEmpty(t, mock.Ctx.Response.Header.PeekCookie(name))
	assert.NotEqual(t, before, mock.Ctx.GetCookie(name))
}

func setupTestOIDCSessionManagement(t *testing.T, mock *mocks.MockAutheliaCtx, enabled bool) {
	t.Helper()

	client := newTestOIDCAuthorizationCodeClient(t)
	client.ConsentMode = "implicit"
	client.Scopes = []string{oidc.ScopeOpenID, oidc.ScopeProfile}

	config := newTestOIDCConfig(t)
	config.SessionManagement.Enabled = enabled
	config.Clients = []schema.IdentityProvidersOpenIDConnectClient{client}

	setupTestOIDCProvider(t, mock, config)
	setupTestOIDCSessionStore(t, mock)
	setupTestOIDCConsentStore(t, mock)
	setupTestOIDCSubjectStore(t, mock)
	setupTestOIDCSessionIDStore(t, mock)
	setupTestOIDCUserDetails(t, mock)
	setupTestFailingSessionRepository(t, mock)
}

func getTestUserAgentStateCookieName(t *testing.T, mock *mocks.MockAutheliaCtx) string {
	t.Helper()

	provider, err := mock.Ctx.GetSessionProvider()
	require.NoError(t, err)

	return session.UserAgentStateCookieName(provider.GetConfig().Name)
}
