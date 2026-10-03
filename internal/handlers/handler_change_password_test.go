// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/notification"
	"github.com/authelia/authelia/v4/internal/regulation"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestChangePasswordPOST(t *testing.T) {
	testCases := []struct {
		Name           string
		Setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Expected       string
		ExpectedStatus int
		Assert         func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldClearAdminElevation",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				gomock.InOrder(
					mock.UserProviderMock.EXPECT().
						ChangePassword(testUsername, testPasswordOld, testPasswordNew).
						Return(nil),
					mock.StorageMock.EXPECT().
						RevokeOneTimeCodeByID(mock.Ctx, 2, model.NewIP(mock.Ctx.RemoteIP())).
						Return(nil),
					mock.UserProviderMock.EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.NotifierMock.EXPECT().
						Send(mock.Ctx, gomock.Any(), "Password changed successfully", gomock.Any(), gomock.Any()).
						Return(nil),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordChanged, true))),
				)
			},
			Expected:       "",
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Equal(t, testUsername, us.Username)
				assert.Nil(t, us.Elevations.Admin)
				assert.Equal(t, &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(10 * time.Minute)}, us.Elevations.User)
			},
		},
		{
			Name: "ShouldUpdatePasswordChangedDate",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.Enabled = true

				gomock.InOrder(
					mock.UserProviderMock.EXPECT().
						ChangePassword(testUsername, testPasswordOld, testPasswordNew).
						Return(nil),
					mock.StorageMock.EXPECT().
						UpdatePasswordChangedDateByUsername(mock.Ctx, testUsername, mock.Clock.Now()).
						Return(nil),
					mock.StorageMock.EXPECT().
						RevokeOneTimeCodeByID(mock.Ctx, 2, model.NewIP(mock.Ctx.RemoteIP())).
						Return(nil),
					mock.UserProviderMock.EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.NotifierMock.EXPECT().
						Send(mock.Ctx, gomock.Any(), "Password changed successfully", gomock.Any(), gomock.Any()).
						Return(nil),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordChanged, true))),
				)
			},
			Expected:       "",
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name: "ShouldLogWhenPasswordChangedDateWriteFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.Enabled = true

				gomock.InOrder(
					mock.UserProviderMock.EXPECT().
						ChangePassword(testUsername, testPasswordOld, testPasswordNew).
						Return(nil),
					mock.StorageMock.EXPECT().
						UpdatePasswordChangedDateByUsername(mock.Ctx, testUsername, mock.Clock.Now()).
						Return(errors.New("metadata failed")),
					mock.StorageMock.EXPECT().
						RevokeOneTimeCodeByID(mock.Ctx, 2, model.NewIP(mock.Ctx.RemoteIP())).
						Return(nil),
					mock.UserProviderMock.EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.NotifierMock.EXPECT().
						Send(mock.Ctx, gomock.Any(), "Password changed successfully", gomock.Any(), gomock.Any()).
						Return(nil),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordChanged, true))),
				)
			},
			Expected:       "",
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertLogEntryAdvanced(t, 1, logrus.ErrorLevel, "failed to update user password changed date for user 'john'", map[string]any{"error": "metadata failed"})
			},
		},
		{
			Name: "ShouldChangeOwnPasswordForAdministrator",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				gomock.InOrder(
					mock.UserProviderMock.EXPECT().
						ChangePassword(testUsername, testPasswordOld, testPasswordNew).
						Return(nil),
					mock.StorageMock.EXPECT().
						RevokeOneTimeCodeByID(mock.Ctx, 2, model.NewIP(mock.Ctx.RemoteIP())).
						Return(nil),
					mock.UserProviderMock.EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}, Groups: []string{"admins"}}, nil),
					mock.NotifierMock.EXPECT().
						Send(mock.Ctx, gomock.Any(), "Password changed successfully", gomock.Any(), gomock.Any()).
						Return(nil),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordChanged, true))),
				)
			},
			Expected:       "",
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Equal(t, testUsername, us.Username)
			},
		},
		{
			Name: "ShouldClearAdminElevationWhenRevokeFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				gomock.InOrder(
					mock.UserProviderMock.EXPECT().
						ChangePassword(testUsername, testPasswordOld, testPasswordNew).
						Return(nil),
					mock.StorageMock.EXPECT().
						RevokeOneTimeCodeByID(mock.Ctx, 2, model.NewIP(mock.Ctx.RemoteIP())).
						Return(errors.New("storage unavailable")),
					mock.UserProviderMock.EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.NotifierMock.EXPECT().
						Send(mock.Ctx, gomock.Any(), "Password changed successfully", gomock.Any(), gomock.Any()).
						Return(nil),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordChanged, true))),
				)
			},
			Expected:       "",
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Nil(t, us.Elevations.Admin)

				mock.AssertLogEntryAdvanced(t, 1, logrus.ErrorLevel, "Error occurred revoking the administrator session elevation after the password change", map[string]any{"username": testUsername, "error": "error revoking the administrator session elevation record: storage unavailable"})
			},
		},
		{
			Name: "ShouldKeepAdminElevationWhenOldPasswordIsIncorrect",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().
					ChangePassword(testUsername, testPasswordOld, testPasswordNew).
					Return(authentication.ErrIncorrectPassword)
			},
			Expected:       `{"status":"KO","code":"password_incorrect","message":"Incorrect Password"}`,
			ExpectedStatus: fasthttp.StatusUnauthorized,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Equal(t, &session.Elevation{ID: 2, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(30 * time.Minute)}, us.Elevations.Admin)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Providers.Clock = &mock.Clock
			mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

			us, err := mock.Ctx.GetSession()

			require.NoError(t, err)

			us.Username = testUsername
			us.SetOneFactorPassword(mock.Clock.Now(), false)
			us.Elevations.User = &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(10 * time.Minute)}
			us.Elevations.Admin = &session.Elevation{ID: 2, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(30 * time.Minute)}

			require.NoError(t, mock.Ctx.SaveSession(&us))

			mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"old_password":%q,"new_password":%q}`, testPasswordOld, testPasswordNew))

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			expectChangePasswordAttempt(mock, tc.ExpectedStatus == fasthttp.StatusOK)

			ChangePasswordPOST(nil)(mock.Ctx)

			assert.Equal(t, tc.ExpectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Expected, string(mock.Ctx.Response.Body()))

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestChangePasswordPOST_ShouldSucceedWithValidCredentials(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.Username = testUsername

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	oldPassword := testPasswordOld
	newPassword := testPasswordNew

	requestBody := changePasswordRequestBody{
		OldPassword: oldPassword,
		NewPassword: newPassword,
	}

	bodyBytes, err := json.Marshal(requestBody)
	assert.NoError(t, err)
	mock.Ctx.Request.SetBody(bodyBytes)

	mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

	mock.NotifierMock.EXPECT().
		Send(mock.Ctx, gomock.Any(), "Password changed successfully", gomock.Any(), gomock.Any()).
		Return(nil)

	mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordChanged, true))).
		Times(1)

	mock.UserProviderMock.EXPECT().
		ChangePassword(userSession.Username, oldPassword, newPassword).
		Return(nil)

	mock.UserProviderMock.EXPECT().
		GetDetails(testUsername).
		Return(&authentication.UserDetails{
			Emails: []string{testEmail},
		}, nil)

	expectChangePasswordAttempt(mock, true)

	ChangePasswordPOST(nil)(mock.Ctx)

	mock.AssertLogEntryAdvanced(t, 2, logrus.DebugLevel, "User has changed their password", map[string]any{"username": testUsername})

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
}

func TestChangePasswordPOST_ShouldDestroyTheOtherSessions(t *testing.T) {
	testCases := []struct {
		Name    string
		Failing bool
	}{
		{
			Name:    "ShouldKeepTheCurrentSession",
			Failing: false,
		},
		{
			Name:    "ShouldSucceedWhenTheOtherSessionsCanNotBeDestroyed",
			Failing: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)

			cookies := map[string][]byte{}

			for _, s := range []struct{ domain, username string }{{"example.com", testUsername}, {"example2.com", testUsername}, {"example2.com", "fred"}} {
				strategy, err := mock.Ctx.Providers.Session.GetStrategy(s.domain)
				require.NoError(t, err)

				ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, mock.Ctx.Configuration, mock.Ctx.Providers)

				userSession := strategy.New(s.username)

				require.NoError(t, strategy.Save(ctx, &userSession))

				cookies[s.domain+"/"+s.username] = ctx.Request.Header.Cookie(session.SessionCookieName(strategy.GetConfig().Name))
			}

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = testUsername

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			destroyed := 0

			if tc.Failing {
				mock.Ctx.Providers.Session = &failingSessionProvider{Provider: mock.Ctx.Providers.Session, calls: &destroyed}
			}

			bodyBytes, err := json.Marshal(changePasswordRequestBody{OldPassword: testPasswordOld, NewPassword: testPasswordNew})
			require.NoError(t, err)

			mock.Ctx.Request.SetBody(bodyBytes)

			mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

			mock.UserProviderMock.EXPECT().
				ChangePassword(testUsername, testPasswordOld, testPasswordNew).
				Return(nil)

			mock.UserProviderMock.EXPECT().
				GetDetails(testUsername).
				Return(&authentication.UserDetails{}, nil)

			mock.EventsMock.EXPECT().
				Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordChanged, false)))

			expectChangePasswordAttempt(mock, true)

			ChangePasswordPOST(nil)(mock.Ctx)

			if tc.Failing {
				assert.Equal(t, fasthttp.StatusMultiStatus, mock.Ctx.Response.StatusCode())
			} else {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			}

			provider, err := mock.Ctx.GetSessionProvider()
			require.NoError(t, err)

			name := session.SessionCookieName(provider.GetConfig().Name)

			cookie := fasthttp.AcquireCookie()
			defer fasthttp.ReleaseCookie(cookie)

			cookie.SetKey(name)

			require.True(t, mock.Ctx.Response.Header.Cookie(cookie))

			ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, mock.Ctx.Configuration, mock.Ctx.Providers)

			ctx.Request.Header.SetCookieBytesKV([]byte(name), cookie.Value())

			current, err := provider.Get(ctx)
			require.NoError(t, err)

			assert.Equal(t, testUsername, current.Username)

			if tc.Failing {
				assert.Equal(t, 1, destroyed)

				mock.AssertLogEntryAdvanced(t, 1, logrus.ErrorLevel, "Some of the other sessions of the user could not be destroyed", map[string]any{"username": testUsername, "error": "sessions not destroyed"})

				return
			}

			for _, expected := range []struct{ domain, username, actual string }{{"example.com", testUsername, ""}, {"example2.com", testUsername, ""}, {"example2.com", "fred", "fred"}} {
				strategy, err := mock.Ctx.Providers.Session.GetStrategy(expected.domain)
				require.NoError(t, err)

				ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, mock.Ctx.Configuration, mock.Ctx.Providers)

				ctx.Request.Header.SetCookieBytesKV([]byte(session.SessionCookieName(strategy.GetConfig().Name)), cookies[expected.domain+"/"+expected.username])

				other, err := strategy.Get(ctx)
				require.NoError(t, err)

				assert.Equal(t, expected.actual, other.Username)
			}
		})
	}
}

func TestChangePasswordPOST_ShouldLogoutTheOtherSessions(t *testing.T) {
	const incomplete = `{"status":"OK","code":"password_change_logout_incomplete","message":"The password has been changed but some sessions could not be signed out."}`

	testCases := []struct {
		Name         string
		Everywhere   bool
		Disabled     bool
		FailLoad     bool
		FailRevoke   int
		FailSessions bool
		FailEnd      bool
		Status       int
		Body         string
		Delivered    int
	}{
		{Name: "ShouldEndTheOtherSessionsAndRevokeEveryRefreshToken", Everywhere: true, Status: fasthttp.StatusOK, Delivered: 1},
		{Name: "ShouldRetryTheRevocation", Everywhere: true, FailRevoke: oidcLogoutEndAttempts - 1, Status: fasthttp.StatusOK, Delivered: 1},
		{Name: "ShouldWarnWhenTheRevocationFails", Everywhere: true, FailRevoke: oidcLogoutEndAttempts, Status: fasthttp.StatusMultiStatus, Body: incomplete, Delivered: 1},
		{Name: "ShouldWarnButRevokeWhenTheSessionsCanNotBeLoaded", Everywhere: true, FailLoad: true, Status: fasthttp.StatusMultiStatus, Body: incomplete},
		{Name: "ShouldWarnWhenTheOtherSessionsCanNotBeDestroyed", Everywhere: true, FailSessions: true, Status: fasthttp.StatusMultiStatus, Body: incomplete, Delivered: 1},
		{Name: "ShouldWarnWhenTheOtherOpenIDConnectSessionsCanNotBeEnded", Everywhere: true, FailEnd: true, Status: fasthttp.StatusMultiStatus, Body: incomplete, Delivered: 1},
		{Name: "ShouldSucceedWithoutOpenIDConnect", Everywhere: true, Disabled: true, Status: fasthttp.StatusOK},
		{Name: "ShouldOnlyEndTheOtherSessionsUnlessRequested", Status: fasthttp.StatusOK, Delivered: 1},
		{Name: "ShouldWarnWithoutLogoutEverywhereWhenTheSessionsCanNotBeLoaded", FailLoad: true, Status: fasthttp.StatusMultiStatus, Body: incomplete},
		{Name: "ShouldWarnWithoutLogoutEverywhereWhenTheOtherSessionsCanNotBeDestroyed", FailSessions: true, Status: fasthttp.StatusMultiStatus, Body: incomplete, Delivered: 1},
		{Name: "ShouldWarnWithoutLogoutEverywhereWhenTheOtherOpenIDConnectSessionsCanNotBeEnded", FailEnd: true, Status: fasthttp.StatusMultiStatus, Body: incomplete, Delivered: 1},
		{Name: "ShouldSucceedUnlessRequestedWithoutOpenIDConnect", Disabled: true, Status: fasthttp.StatusOK},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			rp := newTestBackChannelLogoutRP(t)

			userSession, issuer := setupTestBackChannelLogout(t, mock, schema.IdentityProvidersOpenIDConnectClient{ID: "notified", BackChannelLogoutURI: rp.URL})

			if tc.Disabled {
				mock.Ctx.Configuration.IdentityProviders.OIDC = nil
			}

			if !tc.Disabled {
				records := []model.OAuth2SessionID{
					{Issuer: issuer, PublicID: userSession.PublicID},
					{Issuer: issuer, PublicID: "other"},
					{Issuer: issuer, PublicID: "other", SectorID: "sector.example.com"},
				}

				if tc.FailEnd {
					records = append([]model.OAuth2SessionID{{Issuer: issuer, PublicID: "failing"}}, records...)

					mock.StorageMock.EXPECT().EndOAuth2Session(gomock.Any(), issuer, "failing", gomock.Any()).Return(nil, errors.New("connection refused")).Times(oidcLogoutEndAttempts)
				}

				if tc.FailLoad {
					mock.StorageMock.EXPECT().LoadOAuth2SessionIDsByUsername(gomock.Any(), testUsername).Return(nil, errors.New("connection refused"))
				} else {
					mock.StorageMock.EXPECT().LoadOAuth2SessionIDsByUsername(gomock.Any(), testUsername).Return(records, nil)

					subject, err := mock.Ctx.Providers.OpenIDConnect.GetSubject(mock.Ctx, "", testUsername)
					require.NoError(t, err)

					setupTestBackChannelLogoutStore(mock, issuer, "other", testBackChannelLogoutParticipant{sid: uuid.Must(uuid.NewRandom()).String(), clientID: "notified", subject: subject.String()})
				}

				if tc.FailRevoke > 0 {
					mock.StorageMock.EXPECT().RevokeOAuth2SessionsByUsername(gomock.Any(), testUsername).Return(errors.New("connection refused")).Times(tc.FailRevoke)
				}

				if tc.Everywhere && tc.FailRevoke < oidcLogoutEndAttempts {
					mock.StorageMock.EXPECT().RevokeOAuth2SessionsByUsername(gomock.Any(), testUsername).Return(nil)
				}
			}

			if tc.FailSessions {
				mock.Ctx.Providers.Session = &failingSessionProvider{Provider: mock.Ctx.Providers.Session, calls: new(int)}
			}

			bodyBytes, err := json.Marshal(changePasswordRequestBody{OldPassword: testPasswordOld, NewPassword: testPasswordNew, LogoutEverywhere: tc.Everywhere})
			require.NoError(t, err)

			mock.Ctx.Request.SetBody(bodyBytes)

			mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

			mock.UserProviderMock.EXPECT().ChangePassword(testUsername, testPasswordOld, testPasswordNew).Return(nil)
			mock.UserProviderMock.EXPECT().GetDetails(testUsername).Return(&authentication.UserDetails{}, nil)

			expectChangePasswordAttempt(mock, true)

			mock.EventsMock.EXPECT().
				Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordChanged, false))).
				Times(1)

			ChangePasswordPOST(nil)(mock.Ctx)

			oidcBackChannelLogoutDeliveries.Wait()

			assert.Equal(t, tc.Status, mock.Ctx.Response.StatusCode())

			if tc.Body != "" {
				assert.Equal(t, tc.Body, string(mock.Ctx.Response.Body()))
			}

			assert.Len(t, rp.Received(), tc.Delivered)

			current, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			assert.Equal(t, testUsername, current.Username)
			assert.Equal(t, userSession.PublicID, current.PublicID)
		})
	}
}

func TestChangePasswordPOST_ShouldClearTheAttributeAndDestroyTheHeldSession(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)

	mock.Ctx.Providers.UserAttributeResolver = &expression.UserAttributes{}

	mock.Ctx.Configuration.AuthenticationBackend.PasswordChange.RequiredAttribute = "pwd_reset"
	mock.Ctx.Configuration.AuthenticationBackend.PasswordChange.ClearAttribute = "pwd_reset"

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.SetPasswordChangeRequired(mock.Clock.Now(), testUsername)

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	bodyBytes, err := json.Marshal(changePasswordRequestBody{
		OldPassword: testPasswordOld,
		NewPassword: testPasswordNew,
	})

	assert.NoError(t, err)
	mock.Ctx.Request.SetBody(bodyBytes)

	mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().
			ChangePassword(testUsername, testPasswordOld, testPasswordNew).
			Return(nil),
		mock.UserProviderMock.EXPECT().
			GetDetailsExtended(testUsername).
			Return(&authentication.UserDetailsExtended{
				UserDetails: &authentication.UserDetails{Username: testUsername},
				Extra:       map[string]any{"pwd_reset": true},
			}, nil),
		mock.UserProviderMock.EXPECT().
			ClearExtraAttribute(testUsername, "pwd_reset").
			Return(nil),
		mock.UserProviderMock.EXPECT().
			GetDetails(testUsername).
			Return(&authentication.UserDetails{Emails: []string{testEmail}}, nil),
	)

	mock.NotifierMock.EXPECT().
		Send(mock.Ctx, gomock.Any(), "Password changed successfully", gomock.Any(), gomock.Any()).
		Return(nil)

	expectChangePasswordAttempt(mock, true)

	mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordChanged, true))).
		Times(1)

	ChangePasswordPOST(nil)(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	userSession, err = mock.Ctx.GetSession()
	assert.NoError(t, err)
	assert.False(t, userSession.IsPasswordChangeRequired())
	assert.Empty(t, userSession.Username)
}

func TestChangePasswordPOST_ShouldEndTheHeldSessionWhenTheClearFails(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Providers.UserAttributeResolver = &expression.UserAttributes{}

	mock.Ctx.Configuration.AuthenticationBackend.PasswordChange.RequiredAttribute = "pwd_reset"
	mock.Ctx.Configuration.AuthenticationBackend.PasswordChange.ClearAttribute = "pwd_reset"

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.SetPasswordChangeRequired(mock.Clock.Now(), testUsername)

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	bodyBytes, err := json.Marshal(changePasswordRequestBody{OldPassword: testPasswordOld, NewPassword: testPasswordNew})
	assert.NoError(t, err)
	mock.Ctx.Request.SetBody(bodyBytes)

	mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().
			ChangePassword(testUsername, testPasswordOld, testPasswordNew).
			Return(nil),
		mock.UserProviderMock.EXPECT().
			GetDetailsExtended(testUsername).
			Return(&authentication.UserDetailsExtended{
				UserDetails: &authentication.UserDetails{Username: testUsername},
				Extra:       map[string]any{"pwd_reset": true},
			}, nil),
		mock.UserProviderMock.EXPECT().
			ClearExtraAttribute(testUsername, "pwd_reset").
			Return(fmt.Errorf("failed to mock the clear")),
		mock.UserProviderMock.EXPECT().
			GetDetails(testUsername).
			Return(&authentication.UserDetails{Username: testUsername}, nil),
	)

	expectChangePasswordAttempt(mock, true)

	mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordChanged, false))).
		Times(1)

	ChangePasswordPOST(nil)(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	var entry *logrus.Entry

	for _, e := range mock.Hook.AllEntries() {
		if e.Level == logrus.ErrorLevel {
			entry = e
		}
	}

	require.NotNil(t, entry)
	assert.Equal(t, "Error occurred clearing the attribute which requires the user change their password, the password was changed so the user may sign in with it", entry.Message)
	assert.Equal(t, testUsername, entry.Data["username"])
	assert.Equal(t, "pwd_reset", entry.Data["attribute"])
	assert.EqualError(t, entry.Data["error"].(error), "error occurred clearing the 'pwd_reset' attribute which requires the user change their password: failed to mock the clear")

	userSession, err = mock.Ctx.GetSession()
	assert.NoError(t, err)
	assert.False(t, userSession.IsPasswordChangeRequired())
	assert.Empty(t, userSession.Username)
}

func TestChangePasswordPOST_ShouldFailWhenPasswordPolicyNotMet(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.Username = testUsername

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	oldPassword := testPasswordOld
	newPassword := "weak"

	requestBody := changePasswordRequestBody{
		OldPassword: oldPassword,
		NewPassword: newPassword,
	}

	bodyBytes, err := json.Marshal(requestBody)
	assert.NoError(t, err)
	mock.Ctx.Request.SetBody(bodyBytes)

	passwordPolicy := middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{
		Standard: schema.PasswordPolicyStandard{
			Enabled:          true,
			MinLength:        8,
			MaxLength:        64,
			RequireNumber:    true,
			RequireSpecial:   true,
			RequireUppercase: true,
			RequireLowercase: true,
		},
	})

	mock.Ctx.Providers.PasswordPolicy = passwordPolicy

	ChangePasswordPOST(nil)(mock.Ctx)

	mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to change password for user as their new password was weak or empty", map[string]any{"username": testUsername, "error": "the supplied password does not met the security policy"})

	errResponse := mock.GetResponseError(t)

	assert.Equal(t, "KO", errResponse.Status)
	assert.Equal(t, "Your supplied password does not meet the password policy requirements.", errResponse.Message)
	assert.Equal(t, messagePasswordWeak.Code, errResponse.Code)
}

func TestChangePasswordPOST_ShouldFailWhenRequestBodyIsInvalid(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.Username = testUsername

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	mock.Ctx.Request.SetBody([]byte(`{invalid json`))

	ChangePasswordPOST(nil)(mock.Ctx)

	mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to change password for user: unable to parse request body", map[string]any{"username": testUsername, "error": regexp.MustCompile(`^(unable to parse body: .+|unable to validate body: .+|Body is not valid)$`)})

	errResponse := mock.GetResponseError(t)
	assert.Equal(t, "KO", errResponse.Status)
	assert.Equal(t, messageUnableToChangePassword.Message, errResponse.Message)
	assert.Equal(t, messageUnableToChangePassword.Code, errResponse.Code)
}

func TestChangePasswordPOSTPasswordLength(t *testing.T) {
	testCases := []struct {
		Name        string
		OldPassword string
		NewPassword string
		Setup       func(mock *mocks.MockAutheliaCtx, oldPassword, newPassword string)
		Status      int
		Body        string
		Message     string
		Error       string
	}{
		{
			Name:        "ShouldRejectIncorrectOldPassword",
			OldPassword: testPasswordOld,
			NewPassword: testPasswordNew,
			Setup: func(mock *mocks.MockAutheliaCtx, oldPassword, newPassword string) {
				expectChangePasswordBanCheck(mock)

				gomock.InOrder(
					mock.UserProviderMock.EXPECT().ChangePassword(testUsername, oldPassword, newPassword).Return(authentication.ErrIncorrectPassword),
					mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newChangePasswordAttempt(mock, false))).Return(nil),
					expectChangePasswordAttemptEvent(mock, false),
				)
			},
			Status:  fasthttp.StatusUnauthorized,
			Body:    `{"status":"KO","code":"password_incorrect","message":"Incorrect Password"}`,
			Message: "Unable to change password for user as their old password was incorrect",
			Error:   "incorrect password",
		},
		{
			Name:        "ShouldRejectOldPasswordTooLongAsIncorrect",
			OldPassword: strings.Repeat("a", passwordMaxLength+1),
			NewPassword: testPasswordNew,
			Setup: func(mock *mocks.MockAutheliaCtx, _, _ string) {
				expectChangePasswordAttempt(mock, false)
			},
			Status:  fasthttp.StatusUnauthorized,
			Body:    `{"status":"KO","code":"password_incorrect","message":"Incorrect Password"}`,
			Message: "Unable to change password for user as their old password was incorrect",
			Error:   "incorrect password: password exceeds the maximum length of 256 bytes",
		},
		{
			Name:        "ShouldRejectOldPasswordTooLongMultiByteAsIncorrect",
			OldPassword: strings.Repeat("é", passwordMaxLength/2) + "a",
			NewPassword: testPasswordNew,
			Setup: func(mock *mocks.MockAutheliaCtx, _, _ string) {
				expectChangePasswordAttempt(mock, false)
			},
			Status:  fasthttp.StatusUnauthorized,
			Body:    `{"status":"KO","code":"password_incorrect","message":"Incorrect Password"}`,
			Message: "Unable to change password for user as their old password was incorrect",
			Error:   "incorrect password: password exceeds the maximum length of 256 bytes",
		},
		{
			Name:        "ShouldCheckOldPasswordAtMaximumLengthMultiByte",
			OldPassword: strings.Repeat("é", passwordMaxLength/2),
			NewPassword: testPasswordNew,
			Setup: func(mock *mocks.MockAutheliaCtx, oldPassword, newPassword string) {
				expectChangePasswordBanCheck(mock)

				gomock.InOrder(
					mock.UserProviderMock.EXPECT().ChangePassword(testUsername, oldPassword, newPassword).Return(authentication.ErrIncorrectPassword),
					mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newChangePasswordAttempt(mock, false))).Return(nil),
					expectChangePasswordAttemptEvent(mock, false),
				)
			},
			Status:  fasthttp.StatusUnauthorized,
			Body:    `{"status":"KO","code":"password_incorrect","message":"Incorrect Password"}`,
			Message: "Unable to change password for user as their old password was incorrect",
			Error:   "incorrect password",
		},
		{
			Name:        "ShouldRejectWeakNewPassword",
			OldPassword: testPasswordOld,
			NewPassword: "weak",
			Setup: func(mock *mocks.MockAutheliaCtx, _, _ string) {
				mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{Standard: schema.PasswordPolicyStandard{Enabled: true, MinLength: 8}})
			},
			Status:  fasthttp.StatusBadRequest,
			Body:    `{"status":"KO","code":"password_policy","message":"Your supplied password does not meet the password policy requirements."}`,
			Message: "Unable to change password for user as their new password was weak or empty",
			Error:   "the supplied password does not met the security policy",
		},
		{
			Name:        "ShouldRejectNewPasswordTooLongAsWeak",
			OldPassword: testPasswordOld,
			NewPassword: strings.Repeat("a", passwordMaxLength+1),
			Setup:       nil,
			Status:      fasthttp.StatusBadRequest,
			Body:        `{"status":"KO","code":"password_policy","message":"Your supplied password does not meet the password policy requirements."}`,
			Message:     "Unable to change password for user as their new password was weak or empty",
			Error:       "password exceeds the maximum length of 256 bytes",
		},
		{
			Name:        "ShouldRejectNewPasswordTooLongMultiByteAsWeak",
			OldPassword: testPasswordOld,
			NewPassword: strings.Repeat("é", passwordMaxLength/2) + "a",
			Setup:       nil,
			Status:      fasthttp.StatusBadRequest,
			Body:        `{"status":"KO","code":"password_policy","message":"Your supplied password does not meet the password policy requirements."}`,
			Message:     "Unable to change password for user as their new password was weak or empty",
			Error:       "password exceeds the maximum length of 256 bytes",
		},
		{
			Name:        "ShouldRejectBothPasswordsTooLongAsWeak",
			OldPassword: strings.Repeat("a", passwordMaxLength+1),
			NewPassword: strings.Repeat("a", passwordMaxLength+1),
			Setup:       nil,
			Status:      fasthttp.StatusBadRequest,
			Body:        `{"status":"KO","code":"password_policy","message":"Your supplied password does not meet the password policy requirements."}`,
			Message:     "Unable to change password for user as their new password was weak or empty",
			Error:       "password exceeds the maximum length of 256 bytes",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = testUsername

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

			if tc.Setup != nil {
				tc.Setup(mock, tc.OldPassword, tc.NewPassword)
			}

			body, err := json.Marshal(changePasswordRequestBody{OldPassword: tc.OldPassword, NewPassword: tc.NewPassword})
			require.NoError(t, err)

			mock.Ctx.Request.SetBody(body)

			delayer := &testDelayer{}

			ChangePasswordPOST(delayer)(mock.Ctx)

			assert.Equal(t, tc.Status, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Body, string(mock.Ctx.Response.Body()))
			assert.Equal(t, "application/json; charset=utf-8", string(mock.Ctx.Response.Header.ContentType()))

			assert.True(t, delayer.delayed)
			assert.False(t, delayer.successful)

			mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, tc.Message, map[string]any{"username": testUsername, "error": tc.Error})
		})
	}
}

func TestChangePasswordPOSTRegulation(t *testing.T) {
	testCases := []struct {
		Name        string
		OldPassword string
		Session     func(mock *mocks.MockAutheliaCtx, userSession *session.UserSession)
		Setup       func(mock *mocks.MockAutheliaCtx, oldPassword string)
		Status      int
		Body        string
		Successful  bool
		Message     string
		Error       any
	}{
		{
			Name:        "ShouldMarkIncorrectOldPassword",
			OldPassword: testPasswordOld,
			Session:     nil,
			Setup: func(mock *mocks.MockAutheliaCtx, oldPassword string) {
				expectChangePasswordBanCheck(mock)

				gomock.InOrder(
					mock.UserProviderMock.EXPECT().ChangePassword(testUsername, oldPassword, testPasswordNew).Return(authentication.ErrIncorrectPassword),
					mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newChangePasswordAttempt(mock, false))).Return(nil),
					expectChangePasswordAttemptEvent(mock, false),
				)
			},
			Status:     fasthttp.StatusUnauthorized,
			Body:       `{"status":"KO","code":"password_incorrect","message":"Incorrect Password"}`,
			Successful: false,
			Message:    "Unable to change password for user as their old password was incorrect",
			Error:      "incorrect password",
		},
		{
			Name:        "ShouldMarkOldPasswordTooLongAsIncorrect",
			OldPassword: strings.Repeat("a", passwordMaxLength+1),
			Session:     nil,
			Setup: func(mock *mocks.MockAutheliaCtx, _ string) {
				expectChangePasswordAttempt(mock, false)
			},
			Status:     fasthttp.StatusUnauthorized,
			Body:       `{"status":"KO","code":"password_incorrect","message":"Incorrect Password"}`,
			Successful: false,
			Message:    "Unable to change password for user as their old password was incorrect",
			Error:      "incorrect password: password exceeds the maximum length of 256 bytes",
		},
		{
			Name:        "ShouldRejectBannedUserWithoutCheckingPassword",
			OldPassword: testPasswordOld,
			Session:     nil,
			Setup: func(mock *mocks.MockAutheliaCtx, _ string) {
				gomock.InOrder(
					mock.StorageMock.EXPECT().LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
					mock.StorageMock.EXPECT().LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq(testUsername)).Return([]model.BannedUser{{ID: 1, Username: testUsername, Source: "regulation"}}, nil),
					mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
						Username:   testUsername,
						Successful: false,
						Banned:     true,
						Time:       mock.Clock.Now(),
						Type:       regulation.AuthType1FA,
						RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
					})).Return(nil),
					expectChangePasswordAttemptEvent(mock, false),
				)
			},
			Status:     fasthttp.StatusUnauthorized,
			Body:       `{"status":"KO","code":"password_incorrect","message":"Incorrect Password"}`,
			Successful: false,
			Message:    "Unsuccessful 1FA authentication attempt by user 'john' and they are banned until never expires",
			Error:      nil,
		},
		{
			Name:        "ShouldRejectBannedIPRecordingTheUsername",
			OldPassword: testPasswordOld,
			Session:     nil,
			Setup: func(mock *mocks.MockAutheliaCtx, _ string) {
				gomock.InOrder(
					mock.StorageMock.EXPECT().LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return([]model.BannedIP{{ID: 1, IP: model.IP{IP: mock.Ctx.RemoteIP()}, Source: "regulation"}}, nil),
					mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
						Username:   testUsername,
						Successful: false,
						Banned:     true,
						Time:       mock.Clock.Now(),
						Type:       regulation.AuthType1FA,
						RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
					})).Return(nil),
					expectChangePasswordAttemptEvent(mock, false),
				)
			},
			Status:     fasthttp.StatusUnauthorized,
			Body:       `{"status":"KO","code":"password_incorrect","message":"Incorrect Password"}`,
			Successful: false,
			Message:    "Unsuccessful 1FA authentication attempt by user 'john' and they are banned until never expires",
			Error:      nil,
		},
		{
			Name:        "ShouldFailWhenRegulationCheckFails",
			OldPassword: testPasswordOld,
			Session:     nil,
			Setup: func(mock *mocks.MockAutheliaCtx, _ string) {
				mock.StorageMock.EXPECT().LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, fmt.Errorf("failed to load"))
			},
			Status:     fasthttp.StatusUnauthorized,
			Body:       `{"status":"KO","code":"password_incorrect","message":"Incorrect Password"}`,
			Successful: false,
			Message:    "Failed to perform 1FA authentication regulation for user 'john'",
			Error:      "failed to load",
		},
		{
			Name:        "ShouldMarkSuccessfulChange",
			OldPassword: testPasswordOld,
			Session:     nil,
			Setup: func(mock *mocks.MockAutheliaCtx, oldPassword string) {
				expectChangePasswordAttempt(mock, true)

				gomock.InOrder(
					mock.UserProviderMock.EXPECT().ChangePassword(testUsername, oldPassword, testPasswordNew).Return(nil),
					mock.UserProviderMock.EXPECT().GetDetails(testUsername).Return(&authentication.UserDetails{Username: testUsername}, nil),
					mock.EventsMock.EXPECT().Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordChanged, false))),
				)
			},
			Status:     fasthttp.StatusOK,
			Body:       `{"status":"OK"}`,
			Successful: true,
			Message:    "user has no email address configured",
			Error:      nil,
		},
		{
			Name:        "ShouldMarkIncorrectOldPasswordForPasswordChangeRequiredUsername",
			OldPassword: testPasswordOld,
			Session: func(mock *mocks.MockAutheliaCtx, userSession *session.UserSession) {
				userSession.Username = ""
				userSession.SetPasswordChangeRequired(mock.Clock.Now(), testUsername)
			},
			Setup: func(mock *mocks.MockAutheliaCtx, oldPassword string) {
				expectChangePasswordBanCheck(mock)

				gomock.InOrder(
					mock.UserProviderMock.EXPECT().ChangePassword(testUsername, oldPassword, testPasswordNew).Return(authentication.ErrIncorrectPassword),
					mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newChangePasswordAttempt(mock, false))).Return(nil),
					expectChangePasswordAttemptEvent(mock, false),
				)
			},
			Status:     fasthttp.StatusUnauthorized,
			Body:       `{"status":"KO","code":"password_incorrect","message":"Incorrect Password"}`,
			Successful: false,
			Message:    "Unable to change password for user as their old password was incorrect",
			Error:      "incorrect password",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = testUsername

			if tc.Session != nil {
				tc.Session(mock, &userSession)
			}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

			if tc.Setup != nil {
				tc.Setup(mock, tc.OldPassword)
			}

			body, err := json.Marshal(changePasswordRequestBody{OldPassword: tc.OldPassword, NewPassword: testPasswordNew})
			require.NoError(t, err)

			mock.Ctx.Request.SetBody(body)

			delayer := &testDelayer{}

			ChangePasswordPOST(delayer)(mock.Ctx)

			assert.Equal(t, tc.Status, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Body, string(mock.Ctx.Response.Body()))
			assert.True(t, delayer.delayed)
			assert.Equal(t, tc.Successful, delayer.successful)

			AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), tc.Message, tc.Error)
		})
	}
}

func TestChangePasswordPOST_ShouldFailWhenOldPasswordIsIncorrect(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.Username = testUsername

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	oldPassword := testPasswordOld
	newPassword := testPasswordNew

	requestBody := changePasswordRequestBody{
		OldPassword: oldPassword,
		NewPassword: newPassword,
	}

	bodyBytes, err := json.Marshal(requestBody)
	assert.NoError(t, err)
	mock.Ctx.Request.SetBody(bodyBytes)

	mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

	mock.UserProviderMock.EXPECT().
		ChangePassword(testUsername, oldPassword, newPassword).
		Return(authentication.ErrIncorrectPassword)

	expectChangePasswordAttempt(mock, false)

	ChangePasswordPOST(nil)(mock.Ctx)

	mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to change password for user as their old password was incorrect", map[string]any{"username": testUsername, "error": "incorrect password"})

	errorField := mock.Hook.LastEntry().Data["error"]
	assert.ErrorIs(t, authentication.ErrIncorrectPassword, errorField.(error))

	errResponse := mock.GetResponseError(t)
	assert.Equal(t, "KO", errResponse.Status)
	assert.Equal(t, messageIncorrectPassword.Message, errResponse.Message)
	assert.Equal(t, messageIncorrectPassword.Code, errResponse.Code)
}

func TestChangePasswordPOST_ShouldFailWhenPasswordReuseIsNotAllowed(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.Username = testUsername

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	oldPassword := testPasswordOld
	newPassword := testPasswordOld

	requestBody := changePasswordRequestBody{
		OldPassword: oldPassword,
		NewPassword: newPassword,
	}

	bodyBytes, err := json.Marshal(requestBody)
	assert.NoError(t, err)
	mock.Ctx.Request.SetBody(bodyBytes)

	mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

	mock.UserProviderMock.EXPECT().
		ChangePassword(testUsername, oldPassword, newPassword).
		Return(authentication.ErrPasswordWeak)

	expectChangePasswordBanCheck(mock)

	ChangePasswordPOST(nil)(mock.Ctx)

	mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to change password for user as their new password was weak or empty", map[string]any{"username": testUsername, "error": "your supplied password does not meet the password policy requirements"})

	errorField := mock.Hook.LastEntry().Data["error"]
	assert.ErrorIs(t, authentication.ErrPasswordWeak, errorField.(error))

	errResponse := mock.GetResponseError(t)
	assert.Equal(t, "KO", errResponse.Status)
	assert.Equal(t, messagePasswordWeak.Message, errResponse.Message)
	assert.Equal(t, messagePasswordWeak.Code, errResponse.Code)
}

func TestChangePasswordPOST_ShouldSucceedButLogErrorWhenUserHasNoEmail(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.Username = testUsername

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	oldPassword := testPasswordOld
	newPassword := testPasswordNew

	requestBody := changePasswordRequestBody{
		OldPassword: oldPassword,
		NewPassword: newPassword,
	}

	bodyBytes, err := json.Marshal(requestBody)
	assert.NoError(t, err)
	mock.Ctx.Request.SetBody(bodyBytes)

	mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

	mock.UserProviderMock.EXPECT().
		ChangePassword(testUsername, oldPassword, newPassword).
		Return(nil)

	mock.UserProviderMock.EXPECT().
		GetDetails(testUsername).
		Return(&authentication.UserDetails{
			Emails: []string{},
		}, nil)

	expectChangePasswordAttempt(mock, true)

	mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordChanged, false))).
		Times(1)

	ChangePasswordPOST(nil)(mock.Ctx)

	mock.AssertLogEntryAdvanced(t, 2, logrus.DebugLevel, "User has changed their password", map[string]any{"username": testUsername})

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
}

func TestChangePasswordPOST_ShouldSucceedButLogErrorWhenNotificationFails(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.Username = testUsername

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	oldPassword := testPasswordOld
	newPassword := testPasswordNew

	requestBody := changePasswordRequestBody{
		OldPassword: oldPassword,
		NewPassword: newPassword,
	}

	bodyBytes, err := json.Marshal(requestBody)
	assert.NoError(t, err)
	mock.Ctx.Request.SetBody(bodyBytes)

	mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

	mock.UserProviderMock.EXPECT().
		ChangePassword(testUsername, testPasswordOld, newPassword).
		Return(nil)

	mock.UserProviderMock.EXPECT().
		GetDetails(testUsername).
		Return(&authentication.UserDetails{
			Emails: []string{testEmail},
		}, nil)

	mock.NotifierMock.EXPECT().
		Send(mock.Ctx, gomock.Any(), "Password changed successfully", gomock.Any(), gomock.Any()).
		Return(fmt.Errorf("notifier: smtp: failed to send message: connection refused"))

	expectChangePasswordAttempt(mock, true)

	mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordChanged, false))).
		Times(1)

	ChangePasswordPOST(nil)(mock.Ctx)

	mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to notify user of password change", map[string]any{"username": testUsername, "email": nil, "error": regexp.MustCompile(`^notifier: smtp: failed to .*: .+$`)})

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
}

func TestChangePasswordPOST_ShouldFailWhenSessionProviderUnavailable(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")

	ChangePasswordPOST(nil)(mock.Ctx)

	assert.Equal(t, fasthttp.StatusInternalServerError, mock.Ctx.Response.StatusCode())

	errResponse := mock.GetResponseError(t)
	assert.Equal(t, "KO", errResponse.Status)
	assert.Equal(t, messageUnableToChangePassword.Message, errResponse.Message)
	assert.Equal(t, messageUnableToChangePassword.Code, errResponse.Code)

	mock.AssertLastLogMessage(t, "Unable to change password for user: error occurred retrieving session provider", "unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")
}

func TestChangePasswordPOST_ShouldFailWhenAuthenticationFails(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.Username = testUsername

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	bodyBytes, err := json.Marshal(changePasswordRequestBody{OldPassword: testPasswordOld, NewPassword: testPasswordNew})
	assert.NoError(t, err)
	mock.Ctx.Request.SetBody(bodyBytes)

	mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

	mock.UserProviderMock.EXPECT().
		ChangePassword(testUsername, testPasswordOld, testPasswordNew).
		Return(authentication.ErrAuthenticationFailed)

	expectChangePasswordAttempt(mock, false)

	ChangePasswordPOST(nil)(mock.Ctx)

	assert.Equal(t, fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())

	errResponse := mock.GetResponseError(t)
	assert.Equal(t, "KO", errResponse.Status)
	assert.Equal(t, messageOperationFailed.Message, errResponse.Message)
	assert.Equal(t, messageOperationFailed.Code, errResponse.Code)

	mock.AssertLastLogMessage(t, "Unable to change password for user as authentication failed for the user", "authentication failed")
}

func TestChangePasswordPOST_ShouldFailWhenChangePasswordErrorIsUnknown(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.Username = testUsername

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	bodyBytes, err := json.Marshal(changePasswordRequestBody{OldPassword: testPasswordOld, NewPassword: testPasswordNew})
	assert.NoError(t, err)
	mock.Ctx.Request.SetBody(bodyBytes)

	mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

	mock.UserProviderMock.EXPECT().
		ChangePassword(testUsername, testPasswordOld, testPasswordNew).
		Return(fmt.Errorf("ldap: connection refused"))

	expectChangePasswordBanCheck(mock)

	ChangePasswordPOST(nil)(mock.Ctx)

	assert.Equal(t, fasthttp.StatusInternalServerError, mock.Ctx.Response.StatusCode())

	errResponse := mock.GetResponseError(t)
	assert.Equal(t, "KO", errResponse.Status)
	assert.Equal(t, messageOperationFailed.Message, errResponse.Message)
	assert.Equal(t, messageOperationFailed.Code, errResponse.Code)

	mock.AssertLastLogMessage(t, "Unable to change password for user for an unknown reason", "ldap: connection refused")
}

func TestChangePasswordPOST_ShouldSucceedButLogErrorWhenUserDetailsAreUnavailable(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.Username = testUsername

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	bodyBytes, err := json.Marshal(changePasswordRequestBody{OldPassword: testPasswordOld, NewPassword: testPasswordNew})
	assert.NoError(t, err)
	mock.Ctx.Request.SetBody(bodyBytes)

	mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

	mock.UserProviderMock.EXPECT().
		ChangePassword(testUsername, testPasswordOld, testPasswordNew).
		Return(nil)

	mock.UserProviderMock.EXPECT().
		GetDetails(testUsername).
		Return(nil, fmt.Errorf("user not found"))

	expectChangePasswordAttempt(mock, true)

	mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(func(event *events.Event) bool {
			data, ok := event.Data.(*events.DataUserPassword)

			return ok && event.Type == events.TypeUserPasswordChanged && data.Username == testUsername &&
				data.Notification != nil && !data.Notification.Sent && data.Notification.Error == "user not found"
		})).
		Times(1)

	ChangePasswordPOST(nil)(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	mock.AssertLastLogMessage(t, "Error occurred retrieving user details", "user not found")
}

func TestChangePasswordPOST_ShouldFailWhenSessionCannotBeRegenerated(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	repository := setupTestFailingSessionRepository(t, mock)

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.Username = testUsername

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	repository.errChangeID = errTestSessionBackend

	bodyBytes, err := json.Marshal(changePasswordRequestBody{OldPassword: testPasswordOld, NewPassword: testPasswordNew})
	assert.NoError(t, err)
	mock.Ctx.Request.SetBody(bodyBytes)

	mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

	ChangePasswordPOST(nil)(mock.Ctx)

	assert.Equal(t, fasthttp.StatusInternalServerError, mock.Ctx.Response.StatusCode())

	errResponse := mock.GetResponseError(t)
	assert.Equal(t, "KO", errResponse.Status)
	assert.Equal(t, messageUnableToChangePassword.Message, errResponse.Message)

	mock.AssertLastLogMessage(t, "Unable to change password for user: failed to regenerate session", "error occurred changing session ID: backend unavailable")
}

const (
	testPasswordOld = "old_password123"
	testPasswordNew = "new_password456"
)

func expectChangePasswordBanCheck(mock *mocks.MockAutheliaCtx) {
	gomock.InOrder(
		mock.StorageMock.EXPECT().LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
		mock.StorageMock.EXPECT().LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq(testUsername)).Return(nil, nil),
	)
}

func expectChangePasswordAttempt(mock *mocks.MockAutheliaCtx, successful bool) {
	gomock.InOrder(
		mock.StorageMock.EXPECT().LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
		mock.StorageMock.EXPECT().LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq(testUsername)).Return(nil, nil),
		mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newChangePasswordAttempt(mock, successful))).Return(nil),
		expectChangePasswordAttemptEvent(mock, successful),
	)
}

func expectChangePasswordAttemptEvent(mock *mocks.MockAutheliaCtx, successful bool) *gomock.Call {
	eventType := events.TypeSecurityAuthenticationFailed

	if successful {
		eventType = events.TypeSecurityAuthenticationSucceeded
	}

	return mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(func(event *events.Event) bool {
			data, ok := event.Data.(*events.DataAuthentication)

			return ok && event.Type == eventType && data.Username == testUsername &&
				data.Stage == events.StageFirstFactor && data.Method == events.MethodPassword
		}))
}

func newChangePasswordAttempt(mock *mocks.MockAutheliaCtx, successful bool) model.AuthenticationAttempt {
	return model.AuthenticationAttempt{
		Username:   testUsername,
		Successful: successful,
		Banned:     false,
		Time:       mock.Clock.Now(),
		Type:       regulation.AuthType1FA,
		RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
	}
}

func TestChangePasswordPOST_ShouldRecordASuppressedNotificationWhenTheNotifierIsDisabled(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)

	mock.Ctx.Configuration.Notifier.Disable = true
	mock.Ctx.Providers.Notifier = notification.NewDisabledNotifier()

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.Username = testUsername

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	requestBody := changePasswordRequestBody{
		OldPassword: testPasswordOld,
		NewPassword: testPasswordNew,
	}

	bodyBytes, err := json.Marshal(requestBody)
	assert.NoError(t, err)
	mock.Ctx.Request.SetBody(bodyBytes)

	mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

	mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(condUserPasswordSuppressed(events.TypeUserPasswordChanged))).
		Times(1)

	expectChangePasswordAttempt(mock, true)

	mock.UserProviderMock.EXPECT().
		ChangePassword(userSession.Username, testPasswordOld, testPasswordNew).
		Return(nil)

	mock.UserProviderMock.EXPECT().
		GetDetails(testUsername).
		Return(&authentication.UserDetails{
			Emails: []string{testEmail},
		}, nil)

	ChangePasswordPOST(nil)(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
}

func TestChangePasswordPOST_ShouldNotifyWhenTheSessionCannotBeSaved(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	repository := setupTestFailingSessionRepository(t, mock)

	userSession, err := mock.Ctx.GetSession()
	assert.NoError(t, err)

	userSession.Username = testUsername

	assert.NoError(t, mock.Ctx.SaveSession(&userSession))

	repository.errSave = []error{errTestSessionBackend}

	bodyBytes, err := json.Marshal(changePasswordRequestBody{OldPassword: testPasswordOld, NewPassword: testPasswordNew})
	assert.NoError(t, err)
	mock.Ctx.Request.SetBody(bodyBytes)

	mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

	expectChangePasswordAttempt(mock, true)

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().
			ChangePassword(testUsername, testPasswordOld, testPasswordNew).
			Return(nil),
		mock.UserProviderMock.EXPECT().
			GetDetails(testUsername).
			Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
		mock.NotifierMock.EXPECT().
			Send(mock.Ctx, gomock.Any(), "Password changed successfully", gomock.Any(), gomock.Any()).
			Return(nil),
		mock.EventsMock.EXPECT().
			Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordChanged, true))),
	)

	ChangePasswordPOST(nil)(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	assert.JSONEq(t, `{"status":"KO","code":"operation_failed","message":"Operation failed."}`, string(mock.Ctx.Response.Body()))
}
