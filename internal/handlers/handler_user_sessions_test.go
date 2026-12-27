// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestUserSessionsLogoutPOST(t *testing.T) {
	const (
		complete   = `{"status":"OK"}`
		incomplete = `{"status":"OK","code":"user_sessions_logout_incomplete","message":"Some sessions could not be signed out."}`
	)

	testCases := []struct {
		name         string
		body         string
		everywhere   bool
		withoutOIDC  bool
		failSessions bool
		failLoad     bool
		failRevoke   bool
		delivered    int
		expectedCode int
		expected     string
	}{
		{name: "ShouldEndTheOtherSessions", body: `{"logout_everywhere":false}`, delivered: 1, expectedCode: fasthttp.StatusOK, expected: complete},
		{name: "ShouldNotRevokeOfflineAccessByDefault", body: `{}`, delivered: 1, expectedCode: fasthttp.StatusOK, expected: complete},
		{name: "ShouldEndTheOtherSessionsAndRevokeEveryRefreshToken", body: `{"logout_everywhere":true}`, everywhere: true, delivered: 1, expectedCode: fasthttp.StatusOK, expected: complete},
		{name: "ShouldEndTheOtherSessionsWithoutOpenIDConnect", body: `{"logout_everywhere":true}`, withoutOIDC: true, expectedCode: fasthttp.StatusOK, expected: complete},
		{name: "ShouldWarnWhenTheOtherSessionsCanNotBeDestroyed", body: `{}`, failSessions: true, delivered: 1, expectedCode: fasthttp.StatusMultiStatus, expected: incomplete},
		{name: "ShouldWarnWhenTheOpenIDConnectSessionsCanNotBeLoaded", body: `{}`, failLoad: true, expectedCode: fasthttp.StatusMultiStatus, expected: incomplete},
		{name: "ShouldWarnWhenTheRefreshTokensCanNotBeRevoked", body: `{"logout_everywhere":true}`, everywhere: true, failRevoke: true, delivered: 1, expectedCode: fasthttp.StatusMultiStatus, expected: incomplete},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			rp := newTestBackChannelLogoutRP(t)

			setupTestOIDCLogoutProvider(t, mock, schema.IdentityProvidersOpenIDConnectClient{ID: "notified", BackChannelLogoutURI: rp.URL})

			userSession, issuer := newTestAuthenticatedSession(t, mock)

			other, user := newTestOtherSession(t, mock, testUsername), newTestOtherSession(t, mock, "fred")

			switch {
			case tc.withoutOIDC:
				mock.Ctx.Configuration.IdentityProviders.OIDC = nil
			case tc.failLoad:
				mock.StorageMock.EXPECT().LoadOAuth2SessionIDsByUsername(gomock.Any(), testUsername).Return(nil, errors.New("connection refused"))
			default:
				mock.StorageMock.EXPECT().LoadOAuth2SessionIDsByUsername(gomock.Any(), testUsername).Return([]model.OAuth2SessionID{
					{Issuer: issuer, PublicID: userSession.PublicID},
					{Issuer: issuer, PublicID: "other"},
				}, nil)

				subject, err := mock.Ctx.Providers.OpenIDConnect.GetSubject(mock.Ctx, "", testUsername)
				require.NoError(t, err)

				setupTestBackChannelLogoutStore(mock, issuer, "other", testBackChannelLogoutParticipant{sid: uuid.Must(uuid.NewRandom()).String(), clientID: "notified", subject: subject.String()})
			}

			switch {
			case tc.failRevoke:
				mock.StorageMock.EXPECT().RevokeOAuth2RefreshTokenSessionsByUsername(gomock.Any(), testUsername).Return(errors.New("connection refused")).Times(oidcLogoutEndAttempts)
			case tc.everywhere:
				mock.StorageMock.EXPECT().RevokeOAuth2RefreshTokenSessionsByUsername(gomock.Any(), testUsername).Return(nil)
			}

			if tc.failSessions {
				mock.Ctx.Providers.Session = &failingSessionProvider{Provider: mock.Ctx.Providers.Session, calls: new(int)}
			}

			mock.Ctx.Request.SetBodyString(tc.body)

			UserSessionsLogoutPOST(mock.Ctx)

			oidcBackChannelLogoutDeliveries.Wait()

			assert.Equal(t, tc.expectedCode, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))
			assert.Len(t, rp.Received(), tc.delivered)

			if tc.failSessions {
				assert.Equal(t, testUsername, other())
			} else {
				assert.Equal(t, "", other())
			}

			assert.Equal(t, "fred", user())

			current, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			assert.Equal(t, testUsername, current.Username)
			assert.Equal(t, userSession.PublicID, current.PublicID)
		})
	}
}

func TestUserSessionsLogoutPOSTShouldHandleErrors(t *testing.T) {
	testCases := []struct {
		name         string
		setup        func(t *testing.T, mock *mocks.MockAutheliaCtx)
		expectedCode int
		expectedLog  string
		expectedErr  string
	}{
		{
			"ShouldRefuseAnonymousUser",
			nil,
			fasthttp.StatusForbidden,
			"Error occurred ending the other sessions of the user",
			"user is anonymous",
		},
		{
			"ShouldHandleGetSessionError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")
			},
			fasthttp.StatusForbidden,
			"Error occurred ending the other sessions of the user: error occurred retrieving the user session data",
			"unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'",
		},
		{
			"ShouldHandleBodyParseError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				newTestAuthenticatedSession(t, mock)
			},
			fasthttp.StatusBadRequest,
			"Error occurred ending the other sessions of user 'john': error parsing the request body",
			"unable to parse body: unexpected end of JSON input",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			if tc.setup != nil {
				tc.setup(t, mock)
			}

			UserSessionsLogoutPOST(mock.Ctx)

			assert.Equal(t, tc.expectedCode, mock.Ctx.Response.StatusCode())
			assert.Equal(t, `{"status":"KO","code":"operation_failed","message":"Operation failed."}`, string(mock.Ctx.Response.Body()))
			AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), tc.expectedLog, tc.expectedErr)
		})
	}
}

func newTestAuthenticatedSession(t *testing.T, mock *mocks.MockAutheliaCtx) (userSession session.UserSession, issuer string) {
	t.Helper()

	strategy, err := mock.Ctx.GetSessionProvider()
	require.NoError(t, err)

	userSession = strategy.New(testUsername)

	userSession.SetOneFactorPassword(mock.Ctx.GetClock().Now(), false)

	require.NoError(t, mock.Ctx.SaveSession(&userSession))

	return userSession, strategy.GetIssuer()
}

// newTestOtherSession saves a session of the user from another user agent, and returns a function which returns the
// username of that session, which is empty once the session has been destroyed.
func newTestOtherSession(t *testing.T, mock *mocks.MockAutheliaCtx, username string) (current func() string) {
	t.Helper()

	strategy, err := mock.Ctx.GetSessionProvider()
	require.NoError(t, err)

	ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, mock.Ctx.Configuration, mock.Ctx.Providers)

	userSession := strategy.New(username)

	require.NoError(t, strategy.Save(ctx, &userSession))

	name := session.SessionCookieName(strategy.GetConfig().Name)
	value := string(ctx.Request.Header.Cookie(name))

	return func() string {
		ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, mock.Ctx.Configuration, mock.Ctx.Providers)

		ctx.Request.Header.SetCookie(name, value)

		actual, err := strategy.Get(ctx)
		require.NoError(t, err)

		return actual.Username
	}
}
