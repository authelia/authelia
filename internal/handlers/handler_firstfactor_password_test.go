// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/regulation"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestFirstFactorSuite(t *testing.T) {
	suite.Run(t, new(FirstFactorSuite))
	suite.Run(t, new(FirstFactorRedirectionSuite))
	suite.Run(t, new(FirstFactorReauthenticateSuite))
	suite.Run(t, new(FirstFactorReauthenticateRedirectionSuite))
}

func TestFirstFactorPasswordPOSTPasswordLength(t *testing.T) {
	testCases := []struct {
		Name     string
		Password string
		Setup    func(mock *mocks.MockAutheliaCtx, password string)
		Message  string
		Error    string
	}{
		{
			Name:     "ShouldMarkIncorrectPassword",
			Password: "hello",
			Setup: func(mock *mocks.MockAutheliaCtx, password string) {
				expectFirstFactorLengthDetailsAndBans(mock)

				gomock.InOrder(
					mock.UserProviderMock.EXPECT().CheckUserPassword(gomock.Eq(testValue), gomock.Eq(password)).Return(false, nil),
					mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newFirstFactorLengthAttempt(mock, testValue, false))).Return(nil),
				)

				expectAuthnFailure(mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)
			},
			Message: "Unsuccessful 1FA authentication attempt by user 'test'",
			Error:   "",
		},
		{
			Name:     "ShouldMarkPasswordTooLong",
			Password: strings.Repeat("a", passwordMaxLength+1),
			Setup: func(mock *mocks.MockAutheliaCtx, password string) {
				expectFirstFactorLengthDetailsAndBans(mock)

				mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newFirstFactorLengthAttempt(mock, testValue, false))).Return(nil)

				expectAuthnFailure(mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)
			},
			Message: "Unsuccessful 1FA authentication attempt by user 'test'",
			Error:   "password exceeds the maximum length of 256 bytes",
		},
		{
			Name:     "ShouldMarkPasswordTooLongMultiByte",
			Password: strings.Repeat("é", passwordMaxLength/2) + "a",
			Setup: func(mock *mocks.MockAutheliaCtx, password string) {
				expectFirstFactorLengthDetailsAndBans(mock)

				mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newFirstFactorLengthAttempt(mock, testValue, false))).Return(nil)

				expectAuthnFailure(mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)
			},
			Message: "Unsuccessful 1FA authentication attempt by user 'test'",
			Error:   "password exceeds the maximum length of 256 bytes",
		},
		{
			Name:     "ShouldCheckPasswordAtMaximumLengthMultiByte",
			Password: strings.Repeat("é", passwordMaxLength/2),
			Setup: func(mock *mocks.MockAutheliaCtx, password string) {
				expectFirstFactorLengthDetailsAndBans(mock)

				gomock.InOrder(
					mock.UserProviderMock.EXPECT().CheckUserPassword(gomock.Eq(testValue), gomock.Eq(password)).Return(false, nil),
					mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newFirstFactorLengthAttempt(mock, testValue, false))).Return(nil),
				)

				expectAuthnFailure(mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)
			},
			Message: "Unsuccessful 1FA authentication attempt by user 'test'",
			Error:   "",
		},
		{
			Name:     "ShouldMarkPasswordTooLongUnknownUser",
			Password: strings.Repeat("a", passwordMaxLength+1),
			Setup: func(mock *mocks.MockAutheliaCtx, password string) {
				gomock.InOrder(
					mock.UserProviderMock.EXPECT().GetDetails(gomock.Eq(testValue)).Return(nil, authentication.ErrUserNotFound),
					mock.StorageMock.EXPECT().LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
					mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newFirstFactorLengthAttempt(mock, "", false))).Return(nil),
				)

				expectAuthnFailure(mock, "", events.StageFirstFactor, events.MethodPassword, events.ReasonUserNotFound)
			},
			Message: "Error occurred getting details for user with username input 'test' which usually indicates they do not exist",
			Error:   "user not found",
		},
		{
			Name:     "ShouldMarkPasswordTooLongBannedUser",
			Password: strings.Repeat("a", passwordMaxLength+1),
			Setup: func(mock *mocks.MockAutheliaCtx, password string) {
				gomock.InOrder(
					mock.UserProviderMock.EXPECT().GetDetails(gomock.Eq(testValue)).Return(&authentication.UserDetails{Username: testValue}, nil),
					mock.StorageMock.EXPECT().LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return([]model.BannedIP{{ID: 1, IP: model.IP{IP: mock.Ctx.RemoteIP()}, Source: "regulation"}}, nil),
					mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newFirstFactorLengthAttempt(mock, testValue, true))).Return(nil),
				)

				expectAuthnFailure(mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonBanned)
			},
			Message: "Unsuccessful 1FA authentication attempt by user 'test' and they are banned until never expires",
			Error:   "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			if tc.Setup != nil {
				tc.Setup(mock, tc.Password)
			}

			body, err := json.Marshal(bodyFirstFactorRequest{Username: testValue, Password: tc.Password}) //nolint:gosec
			require.NoError(t, err)

			mock.Ctx.Request.SetBody(body)

			delayer := &testDelayer{}

			FirstFactorPasswordPOST(delayer)(mock.Ctx)

			assert.Equal(t, fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
			assert.Equal(t, `{"status":"KO","code":"authentication_failed","message":"Authentication failed. Check your credentials."}`, string(mock.Ctx.Response.Body()))
			assert.Equal(t, "application/json; charset=utf-8", string(mock.Ctx.Response.Header.ContentType()))
			assert.True(t, delayer.delayed)
			assert.False(t, delayer.successful)

			AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), tc.Message, tc.Error)
		})
	}
}

func TestFirstFactorReauthenticatePOSTPasswordLength(t *testing.T) {
	testCases := []struct {
		Name     string
		Password string
		Setup    func(mock *mocks.MockAutheliaCtx, password string)
		Error    string
	}{
		{
			Name:     "ShouldMarkIncorrectPassword",
			Password: "hello",
			Setup: func(mock *mocks.MockAutheliaCtx, password string) {
				expectFirstFactorLengthBans(mock)

				gomock.InOrder(
					mock.UserProviderMock.EXPECT().CheckUserPassword(gomock.Eq(testValue), gomock.Eq(password)).Return(false, nil),
					mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newFirstFactorLengthAttempt(mock, testValue, false))).Return(nil),
				)

				expectAuthnFailure(mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)
			},
			Error: "",
		},
		{
			Name:     "ShouldMarkPasswordTooLong",
			Password: strings.Repeat("a", passwordMaxLength+1),
			Setup: func(mock *mocks.MockAutheliaCtx, password string) {
				expectFirstFactorLengthBans(mock)

				mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newFirstFactorLengthAttempt(mock, testValue, false))).Return(nil)

				expectAuthnFailure(mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)
			},
			Error: "password exceeds the maximum length of 256 bytes",
		},
		{
			Name:     "ShouldMarkPasswordTooLongMultiByte",
			Password: strings.Repeat("é", passwordMaxLength/2) + "a",
			Setup: func(mock *mocks.MockAutheliaCtx, password string) {
				expectFirstFactorLengthBans(mock)

				mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newFirstFactorLengthAttempt(mock, testValue, false))).Return(nil)

				expectAuthnFailure(mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)
			},
			Error: "password exceeds the maximum length of 256 bytes",
		},
		{
			Name:     "ShouldCheckPasswordAtMaximumLengthMultiByte",
			Password: strings.Repeat("é", passwordMaxLength/2),
			Setup: func(mock *mocks.MockAutheliaCtx, password string) {
				expectFirstFactorLengthBans(mock)

				gomock.InOrder(
					mock.UserProviderMock.EXPECT().CheckUserPassword(gomock.Eq(testValue), gomock.Eq(password)).Return(false, nil),
					mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(newFirstFactorLengthAttempt(mock, testValue, false))).Return(nil),
				)

				expectAuthnFailure(mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)
			},
			Error: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = testValue
			userSession.SetOneFactorPasskey(mock.Ctx.GetClock().Now(), false, false, false, false)

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			if tc.Setup != nil {
				tc.Setup(mock, tc.Password)
			}

			body, err := json.Marshal(bodyFirstFactorReauthenticateRequest{Password: tc.Password}) //nolint:gosec
			require.NoError(t, err)

			mock.Ctx.Request.SetBody(body)

			delayer := &testDelayer{}

			FirstFactorReauthenticatePOST(delayer)(mock.Ctx)

			assert.Equal(t, fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
			assert.Equal(t, `{"status":"KO","code":"authentication_failed","message":"Authentication failed. Check your credentials."}`, string(mock.Ctx.Response.Body()))
			assert.Equal(t, "application/json; charset=utf-8", string(mock.Ctx.Response.Header.ContentType()))
			assert.True(t, delayer.delayed)
			assert.False(t, delayer.successful)

			AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Unsuccessful 1FA authentication attempt by user 'test'", tc.Error)
		})
	}
}

type FirstFactorSuite struct {
	suite.Suite

	mock *mocks.MockAutheliaCtx
}

func (s *FirstFactorSuite) SetupTest() {
	s.mock = mocks.NewMockAutheliaCtx(s.T())
}

func (s *FirstFactorSuite) TearDownTest() {
	s.mock.Close()
}

func (s *FirstFactorSuite) TestShouldFailIfBodyIsNil() {
	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Failed to parse 1FA request body", "unable to parse body: unexpected end of JSON input")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorSuite) TestShouldFailIfBodyIsInBadFormat() {
	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test"
	}`)
	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Failed to parse 1FA request body", "unable to validate body: password: non zero value required")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorSuite) TestShouldFailIfUserProviderCheckPasswordFail() {
	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq("test")).
		Return(&authentication.UserDetails{Username: "test"}, nil)

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(false, fmt.Errorf("failed"))

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
			Username:   "test",
			Successful: false,
			Banned:     false,
			Time:       s.mock.Clock.Now(),
			Type:       regulation.AuthType1FA,
			RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
		}))

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),

		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq("test")).Return(nil, nil),
	)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"keepMeLoggedIn": true
	}`)

	expectAuthnFailure(s.mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInternalError)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Unsuccessful 1FA authentication attempt by user 'test'", "failed")

	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorSuite) TestShouldCheckAuthenticationIsNotMarkedWhenProviderCheckPasswordError() {
	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq("test")).
			Return(&authentication.UserDetails{Username: testValue}, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),
		s.mock.UserProviderMock.
			EXPECT().
			CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
			Return(false, fmt.Errorf("invalid credentials")),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
				Username:   "test",
				Successful: false,
				Banned:     false,
				Time:       s.mock.Clock.Now(),
				Type:       regulation.AuthType1FA,
				RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
			})),
	)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"keepMeLoggedIn": true
	}`)

	expectAuthnFailure(s.mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInternalError)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Unsuccessful 1FA authentication attempt by user 'test'", "invalid credentials")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorSuite) TestShouldCheckAuthenticationIsMarkedWhenInvalidCredentials() {
	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(&authentication.UserDetails{
			Username: "test",
			Emails:   []string{"test@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(false, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
			Username:   testValue,
			Successful: false,
			Banned:     false,
			Time:       s.mock.Clock.Now(),
			Type:       regulation.AuthType1FA,
			RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
		}))

	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq("test")).Return(nil, nil)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"keepMeLoggedIn": true
	}`)

	expectAuthnFailure(s.mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)
}

func (s *FirstFactorSuite) TestShouldFailIfUserProviderGetDetailsFail() {
	attempt := model.AuthenticationAttempt{Time: s.mock.Clock.Now(), Type: regulation.AuthType1FA, RemoteIP: model.NewNullIPFromString("0.0.0.0")}

	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq(testValue)).
			Return(nil, fmt.Errorf("failed")),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(attempt)).
			Return(nil),
	)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"keepMeLoggedIn": true
	}`)

	expectAuthnFailure(s.mock, "", events.StageFirstFactor, events.MethodPassword, events.ReasonInternalError)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Error occurred getting details for user with username input 'test' which usually indicates they do not exist", "failed")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorSuite) TestShouldEmitUserNotFoundWhenUserProviderReportsTheUserIsMissing() {
	attempt := model.AuthenticationAttempt{Time: s.mock.Clock.Now(), Type: regulation.AuthType1FA, RemoteIP: model.NewNullIPFromString("0.0.0.0")}

	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq(testValue)).
			Return(nil, authentication.ErrUserNotFound),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(attempt)).
			Return(nil),
	)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"keepMeLoggedIn": true
	}`)

	expectAuthnFailure(s.mock, "", events.StageFirstFactor, events.MethodPassword, events.ReasonUserNotFound)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorSuite) TestShouldEscapeTheUsernameInputWhenUserProviderGetDetailsFail() {
	attempt := model.AuthenticationAttempt{Time: s.mock.Clock.Now(), Type: regulation.AuthType1FA, RemoteIP: model.NewNullIPFromString("0.0.0.0")}

	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq("t\u00ebst\nlevel=info")).
			Return(nil, fmt.Errorf("failed")),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(attempt)).
			Return(nil),
	)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "t\u00ebst\nlevel=info",
		"password": "hello",
		"keepMeLoggedIn": true
	}`)

	expectAuthnFailure(s.mock, "", events.StageFirstFactor, events.MethodPassword, events.ReasonInternalError)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), `Error occurred getting details for user with username input 't\u00ebst\nlevel=info' which usually indicates they do not exist`, "failed")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorSuite) TestShouldFailIfUserProviderGetDetailsFailAndGetIPFail() {
	attempt := model.AuthenticationAttempt{Time: s.mock.Clock.Now(), Type: regulation.AuthType1FA, RemoteIP: model.NewNullIPFromString("0.0.0.0")}

	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq(testValue)).
			Return(nil, fmt.Errorf("failed")),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, fmt.Errorf("failed")),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(attempt)).
			Return(nil),
	)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"keepMeLoggedIn": true
	}`)

	expectAuthnFailure(s.mock, "", events.StageFirstFactor, events.MethodPassword, events.ReasonInternalError)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Error occurred getting details for user with username input 'test' which usually indicates they do not exist", "failed")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorSuite) TestShouldFailIfUserProviderGetDetailsFailAndGetIPBanned() {
	attempt := model.AuthenticationAttempt{Time: s.mock.Clock.Now(), Type: regulation.AuthType1FA, RemoteIP: model.NewNullIPFromString("0.0.0.0"), Banned: true}

	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq(testValue)).
			Return(nil, fmt.Errorf("failed")),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return([]model.BannedIP{
			{
				ID:      1,
				Time:    time.Time{},
				Expires: sql.NullTime{},
				Expired: sql.NullTime{},
				Revoked: false,
				IP:      model.IP{IP: s.mock.Ctx.RemoteIP()},
				Source:  "regulation",
				Reason:  sql.NullString{},
			},
		}, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(attempt)).
			Return(nil),
	)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"keepMeLoggedIn": true
	}`)

	expectAuthnFailure(s.mock, "", events.StageFirstFactor, events.MethodPassword, events.ReasonBanned)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Error occurred getting details for user with username input 'test' which usually indicates they do not exist", "failed")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorSuite) TestShouldNotFailIfAuthenticationMarkFail() {
	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq("test")).
			Return(&authentication.UserDetails{
				Username: "test",
				Emails:   []string{"test@example.com"},
				Groups:   []string{"dev", "admins"},
			}, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),
		s.mock.UserProviderMock.
			EXPECT().
			CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
			Return(true, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
			Return(fmt.Errorf("failed")),
	)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"keepMeLoggedIn": true
	}`)

	expectAuthnSuccess(s.mock, testValue, events.StageFirstFactor, events.MethodPassword)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Failed to record 1FA authentication attempt", "failed")
	s.mock.Assert200OK(s.T(), nil)
}

func (s *FirstFactorSuite) TestShouldNotWriteMetadataWhenAdministrationDisabled() {
	s.expectFirstFactorMetadataSuccess(nil, false)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), nil)
}

func (s *FirstFactorSuite) TestShouldWriteSignInDateWhenAdministrationEnabled() {
	s.expectFirstFactorMetadataSuccess(nil, true)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), nil)
}

func (s *FirstFactorSuite) TestShouldLogWhenMetadataWriteFails() {
	s.expectFirstFactorMetadataSuccess(errors.New("metadata failed"), true)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), nil)

	s.mock.AssertLogEntryAdvanced(s.T(), 0, logrus.ErrorLevel, "failed to update user sign in date for user 'test'", map[string]any{"error": "metadata failed"})
}

func (s *FirstFactorSuite) TestShouldAuthenticateUserWithRememberMeChecked() {
	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(true, nil)

	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(&authentication.UserDetails{
			Username: testValue,
			Emails:   []string{"test@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq("test")).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(nil)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"keepMeLoggedIn": true
	}`)

	expectAuthnSuccess(s.mock, testValue, events.StageFirstFactor, events.MethodPassword)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	assert.Equal(s.T(), fasthttp.StatusOK, s.mock.Ctx.Response.StatusCode())
	assert.Equal(s.T(), []byte("{\"status\":\"OK\"}"), s.mock.Ctx.Response.Body())

	userSession, err := s.mock.Ctx.GetSession()
	s.Assert().NoError(err)

	assert.Equal(s.T(), testValue, userSession.Username)
	assert.Equal(s.T(), true, userSession.KeepMeLoggedIn)
	assert.Equal(s.T(), authentication.OneFactor, userSession.AuthenticationLevel(s.mock.Ctx.Configuration.WebAuthn.EnablePasskey2FA))
}

func (s *FirstFactorSuite) TestShouldNotCarryAdminElevationIntoNewSession() {
	previous, err := s.mock.Ctx.GetSession()
	s.Require().NoError(err)

	previous.Username = testValue
	previous.SetOneFactorPassword(s.mock.Ctx.GetClock().Now(), false)
	previous.SetTwoFactorTOTP(s.mock.Ctx.GetClock().Now())
	previous.Elevations.User = &session.Elevation{ID: 1, RemoteIP: s.mock.Ctx.RemoteIP(), Expires: s.mock.Ctx.GetClock().Now().Add(10 * time.Minute)}
	previous.Elevations.Admin = &session.Elevation{ID: 2, RemoteIP: s.mock.Ctx.RemoteIP(), Expires: s.mock.Ctx.GetClock().Now().Add(30 * time.Minute)}

	s.Require().NoError(s.mock.Ctx.SaveSession(&previous))

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(true, nil)

	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(&authentication.UserDetails{
			Username: testValue,
			Emails:   []string{"test@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(nil)

	s.mock.Ctx.Request.SetBodyString(`{"username":"test","password":"hello","keepMeLoggedIn":false}`)

	expectAuthnSuccess(s.mock, testValue, events.StageFirstFactor, events.MethodPassword)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.Equal(fasthttp.StatusOK, s.mock.Ctx.Response.StatusCode())
	s.Equal(`{"status":"OK"}`, string(s.mock.Ctx.Response.Body()))

	userSession, err := s.mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal(testValue, userSession.Username)
	s.Equal(authentication.OneFactor, userSession.AuthenticationLevel(s.mock.Ctx.Configuration.WebAuthn.EnablePasskey2FA))
	s.Nil(userSession.Elevations.Admin)
	s.Nil(userSession.Elevations.User)
}

func (s *FirstFactorSuite) TestShouldHoldUserWhenTheBackendRequiresAPasswordChange() {
	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(false, fmt.Errorf("%w: LDAP Result Code 49", authentication.ErrPasswordChangeRequired))

	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(&authentication.UserDetails{
			Username: testValue,
			Emails:   []string{"test@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq("test")).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(nil)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello"
	}`)

	expectAuthnSuccess(s.mock, testValue, events.StageFirstFactor, events.MethodPassword)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	assert.Equal(s.T(), fasthttp.StatusOK, s.mock.Ctx.Response.StatusCode())

	userSession, err := s.mock.Ctx.GetSession()
	s.Assert().NoError(err)

	assert.True(s.T(), userSession.IsPasswordChangeRequired())
	assert.Equal(s.T(), authentication.NotAuthenticated, userSession.AuthenticationLevel(s.mock.Ctx.Configuration.WebAuthn.EnablePasskey2FA))
}

func (s *FirstFactorSuite) TestShouldFailWhenThePasswordChangeRequirementCannotBeDetermined() {
	s.mock.Ctx.Providers.UserAttributeResolver = &expression.UserAttributes{}
	s.mock.Ctx.Configuration.AuthenticationBackend.PasswordChange.RequiredAttribute = "pwd_reset"

	s.mock.UserProviderMock.
		EXPECT().
		GetDetailsExtended(gomock.Eq(testValue)).
		Return(nil, fmt.Errorf("failed to mock the details"))

	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(nil)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello"
	}`)

	expectAuthnFailure(s.mock, "", events.StageFirstFactor, events.MethodPassword, events.ReasonInternalError)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Error occurred getting details for user with username input 'test' which usually indicates they do not exist", "failed to mock the details")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)

	userSession, err := s.mock.Ctx.GetSession()
	s.Assert().NoError(err)

	assert.False(s.T(), userSession.IsPasswordChangeRequired())
	assert.Equal(s.T(), authentication.NotAuthenticated, userSession.AuthenticationLevel(s.mock.Ctx.Configuration.WebAuthn.EnablePasskey2FA))
}

func (s *FirstFactorSuite) TestShouldNotHoldUserWhenPasswordChangeIsDisabled() {
	s.mock.Ctx.Configuration.AuthenticationBackend.PasswordChange.Disable = true

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(false, fmt.Errorf("%w: LDAP Result Code 49", authentication.ErrPasswordChangeRequired))

	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(&authentication.UserDetails{
			Username: testValue,
			Emails:   []string{"test@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq("test")).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(nil)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello"
	}`)

	expectAuthnFailure(s.mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInternalError)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	assert.Equal(s.T(), fasthttp.StatusUnauthorized, s.mock.Ctx.Response.StatusCode())

	userSession, err := s.mock.Ctx.GetSession()
	s.Assert().NoError(err)

	assert.False(s.T(), userSession.IsPasswordChangeRequired())
}

func (s *FirstFactorSuite) TestShouldAuthenticateUserWithRememberMeUnchecked() {
	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(true, nil)

	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(&authentication.UserDetails{
			Username: testValue,
			Emails:   []string{"test@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(nil)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false
	}`)

	expectAuthnSuccess(s.mock, testValue, events.StageFirstFactor, events.MethodPassword)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	assert.Equal(s.T(), fasthttp.StatusOK, s.mock.Ctx.Response.StatusCode())
	assert.Equal(s.T(), []byte("{\"status\":\"OK\"}"), s.mock.Ctx.Response.Body())

	userSession, err := s.mock.Ctx.GetSession()
	s.Assert().NoError(err)

	assert.Equal(s.T(), testValue, userSession.Username)
	assert.Equal(s.T(), false, userSession.KeepMeLoggedIn)
	assert.Equal(s.T(), authentication.OneFactor, userSession.AuthenticationLevel(s.mock.Ctx.Configuration.WebAuthn.EnablePasskey2FA))
}

func (s *FirstFactorSuite) TestShouldSaveUsernameFromAuthenticationBackendInSession() {
	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(&authentication.UserDetails{
			Username: "Test",
			Emails:   []string{"test@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq("Test")).Return(nil, nil)

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq("Test"), gomock.Eq("hello")).
		Return(true, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(nil)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": true
	}`)

	expectAuthnSuccess(s.mock, "Test", events.StageFirstFactor, events.MethodPassword)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	assert.Equal(s.T(), fasthttp.StatusOK, s.mock.Ctx.Response.StatusCode())
	assert.Equal(s.T(), []byte("{\"status\":\"OK\"}"), s.mock.Ctx.Response.Body())

	userSession, err := s.mock.Ctx.GetSession()
	s.Assert().NoError(err)

	assert.Equal(s.T(), "Test", userSession.Username)
	assert.Equal(s.T(), true, userSession.KeepMeLoggedIn)
	assert.Equal(s.T(), authentication.OneFactor, userSession.AuthenticationLevel(s.mock.Ctx.Configuration.WebAuthn.EnablePasskey2FA))
}

func (s *FirstFactorSuite) TestShouldFailIfUserIsBanned() {
	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq(testValue)).
			Return(&authentication.UserDetails{Username: testValue}, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).
			Return([]model.BannedIP{
				{
					ID:     1,
					IP:     model.IP{IP: s.mock.Ctx.RemoteIP()},
					Source: "regulation",
				},
			}, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
				Username:   testValue,
				Successful: false,
				Banned:     true,
				Time:       s.mock.Clock.Now(),
				Type:       regulation.AuthType1FA,
				RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
			})).
			Return(nil),
	)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello"
	}`)

	expectAuthnFailure(s.mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonBanned)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorSuite) TestShouldFailIfBanCheckFails() {
	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq(testValue)).
			Return(&authentication.UserDetails{Username: testValue}, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).
			Return(nil, fmt.Errorf("failed to load banned ip")),
	)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello"
	}`)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Failed to perform 1FA authentication regulation for user 'test'", "failed to load banned ip")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorSuite) TestShouldSkipRegulationOnPoolDeadlineError() {
	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq(testValue)).
			Return(&authentication.UserDetails{Username: testValue}, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),
		s.mock.UserProviderMock.
			EXPECT().
			CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
			Return(false, authentication.NewPoolCtxErr(context.DeadlineExceeded)),
	)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello"
	}`)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Unsuccessful 1FA authentication attempt by user 'test'", "context deadline exceeded")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorSuite) TestShouldFailIfSessionProviderUnavailableWithDelayer() {
	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq(testValue)).
			Return(&authentication.UserDetails{Username: testValue}, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),
		s.mock.UserProviderMock.
			EXPECT().
			CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
			Return(true, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
				Username:   testValue,
				Successful: true,
				Banned:     false,
				Time:       s.mock.Clock.Now(),
				Type:       regulation.AuthType1FA,
				RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
			})).
			Return(nil),
	)

	s.mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")
	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello"
	}`)

	expectAuthnSuccess(s.mock, testValue, events.StageFirstFactor, events.MethodPassword)

	FirstFactorPasswordPOST(middlewares.NewTimingAttackDelay(10, time.Millisecond))(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Failed to get session provider during 1FA attempt", "unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

type FirstFactorRedirectionSuite struct {
	suite.Suite

	mock *mocks.MockAutheliaCtx
}

func (s *FirstFactorRedirectionSuite) SetupTest() {
	s.mock = mocks.NewMockAutheliaCtx(s.T())
	s.mock.Ctx.Configuration.Session.Cookies[0].DefaultRedirectionURL = &url.URL{Scheme: "https", Host: "default.local"}
	s.mock.Ctx.Configuration.AccessControl.DefaultPolicy = testBypass
	s.mock.Ctx.Configuration.AccessControl.Rules = []schema.AccessControlRule{
		{
			Domains: []string{"default.local"},
			Policy:  "one_factor",
		},
	}
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&s.mock.Ctx.Configuration)

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(true, nil)

	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(&authentication.UserDetails{
			Username: testValue,
			Emails:   []string{"test@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(nil)

	expectAuthnSuccess(s.mock, testValue, events.StageFirstFactor, events.MethodPassword)
}

func (s *FirstFactorRedirectionSuite) TearDownTest() {
	s.mock.Close()
}

func (s *FirstFactorRedirectionSuite) TestShouldRedirectToDefaultURLWhenNoTargetURLProvidedAndTwoFactorDisabled() {
	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false
	}`)
	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), &redirectResponse{Redirect: "https://www.example.com"})
}

func (s *FirstFactorRedirectionSuite) TestShouldRedirectToDefaultURLWhenURLIsUnsafeAndTwoFactorDisabled() {
	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false,
		"targetURL": "http://notsafe.local"
	}`)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), &redirectResponse{Redirect: "https://www.example.com"})
}

func (s *FirstFactorRedirectionSuite) TestShouldReply200WhenNoTargetURLProvidedAndTwoFactorEnabled() {
	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil)

	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "two_factor",
		},
	})
	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false
	}`)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), nil)
}

func (s *FirstFactorRedirectionSuite) TestShouldReply200WhenUnsafeTargetURLProvidedAndTwoFactorEnabled() {
	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil)

	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"test.example.com"},
					Policy:  "one_factor",
				},
				{
					Domains: []string{"example.com"},
					Policy:  "two_factor",
				},
			},
		}})

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false
	}`)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), nil)
}

func (s *FirstFactorRedirectionSuite) TestShouldReplyWhenBadTargetURL() {
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"test.example.com"},
					Policy:  "one_factor",
				},
				{
					Domains: []string{"example.com"},
					Policy:  "two_factor",
				},
			},
		}})
	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false,
		"targetURL": "#https://23kjnm412jk3"
	}`)

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),

		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),
	)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorRedirectionSuite) TestShouldReplyTwoFactorOK() {
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"test.example.com"},
					Policy:  "one_factor",
				},
				{
					Domains: []string{"two-factor.example.com"},
					Policy:  "two_factor",
				},
			},
		}})
	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false,
		"targetURL": "https://two-factor.example.com"
	}`)

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),

		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),
	)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), nil)
}

func (s *FirstFactorRedirectionSuite) TestShouldReplyTwoTwoFactorUnsafe() {
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"test.example.com"},
					Policy:  "one_factor",
				},
				{
					Domains: []string{"two-factor.example.com"},
					Policy:  "two_factor",
				},
			},
		}})
	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false,
		"targetURL": "https://unsafe-domain.com"
	}`)

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),

		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),
	)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), nil)
}

func (s *FirstFactorRedirectionSuite) TestShouldReplyTwoTwoFactorSafe() {
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"test.example.com"},
					Policy:  "one_factor",
				},
				{
					Domains: []string{"two-factor.example.com"},
					Policy:  "two_factor",
				},
			},
		}})
	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false,
		"targetURL": "https://test.example.com"
	}`)

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),

		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),
	)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), &redirectResponse{Redirect: "https://test.example.com"})
}

func (s *FirstFactorRedirectionSuite) TestShouldReplyOpenIDConnectCantParseUUID() {
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"test.example.com"},
					Policy:  "one_factor",
				},
				{
					Domains: []string{"two-factor.example.com"},
					Policy:  "two_factor",
				},
			},
		}})

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false,
		"flow": "openid_connect",
		"flowID": "aaaaaaaaaaaaaaaaaaaaaaaaaaa-9107-4067-8d31-407ca59eb69c"
	}`)

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),
	)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageAuthenticationFailed)
	s.mock.AssertLogEntryAdvanced(s.T(), 0, logrus.ErrorLevel, "Error occurred parsing the consent session flow id", map[string]any{"error": "invalid UUID length: 55", "flow": "openid_connect", "flow_id": "aaaaaaaaaaaaaaaaaaaaaaaaaaa-9107-4067-8d31-407ca59eb69c", "subflow": ""})
}

func (s *FirstFactorRedirectionSuite) TestShouldReplyOpenIDConnectCantGetConsentSession() {
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"test.example.com"},
					Policy:  "one_factor",
				},
				{
					Domains: []string{"two-factor.example.com"},
					Policy:  "two_factor",
				},
			},
		}})
	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false,
		"flow": "openid_connect",
		"flowID": "d1ba0ad8-9107-4067-8d31-407ca59eb69c"
	}`)

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),

		s.mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Eq(s.mock.Ctx), gomock.Eq(uuid.Must(uuid.Parse("d1ba0ad8-9107-4067-8d31-407ca59eb69c")))).
			Return(nil, fmt.Errorf("failed to obtain")),
	)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageAuthenticationFailed)
	s.mock.AssertLogEntryAdvanced(s.T(), 0, logrus.ErrorLevel, "Error occurred loading the consent session", map[string]any{"error": "failed to obtain", "flow": "openid_connect", "flow_id": "d1ba0ad8-9107-4067-8d31-407ca59eb69c", "subflow": ""})
}

func (s *FirstFactorRedirectionSuite) TestShouldReplyOpenIDConnectConsentSessionAlreadyResponded() {
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"test.example.com"},
					Policy:  "one_factor",
				},
				{
					Domains: []string{"two-factor.example.com"},
					Policy:  "two_factor",
				},
			},
		}})
	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false,
		"flow": "openid_connect",
		"flowID": "d1ba0ad8-9107-4067-8d31-407ca59eb69c"
	}`)

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),

		s.mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Eq(s.mock.Ctx), gomock.Eq(uuid.Must(uuid.Parse("d1ba0ad8-9107-4067-8d31-407ca59eb69c")))).
			Return(&model.OAuth2ConsentSession{Binding: mocks.UserAgentBindingDigest, RespondedAt: sql.NullTime{Valid: true, Time: time.Now().Add(-time.Minute)}}, nil),
	)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageAuthenticationFailed)
	s.mock.AssertLogEntryAdvanced(s.T(), 0, logrus.ErrorLevel, "Failed to process consent session as it has already been responded to", map[string]any{"flow": "openid_connect", "flow_id": "d1ba0ad8-9107-4067-8d31-407ca59eb69c", "subflow": ""})
}

func (s *FirstFactorRedirectionSuite) TestShouldReplyOpenIDConnectCantGetClient() {
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"test.example.com"},
					Policy:  "one_factor",
				},
				{
					Domains: []string{"two-factor.example.com"},
					Policy:  "two_factor",
				},
			},
		}})

	s.mock.Ctx.Providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(&schema.Configuration{IdentityProviders: schema.IdentityProviders{OIDC: &schema.IdentityProvidersOpenIDConnect{}}}, s.mock.StorageMock, s.mock.Ctx.Providers.Templates)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false,
		"flow": "openid_connect",
		"flowID": "d1ba0ad8-9107-4067-8d31-407ca59eb69c"
	}`)

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),

		s.mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Eq(s.mock.Ctx), gomock.Eq(uuid.Must(uuid.Parse("d1ba0ad8-9107-4067-8d31-407ca59eb69c")))).
			Return(&model.OAuth2ConsentSession{Binding: mocks.UserAgentBindingDigest, ClientID: "abc"}, nil),
	)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageAuthenticationFailed)
	s.mock.AssertLogEntryAdvanced(s.T(), 0, logrus.ErrorLevel, "Error occurred loading the client for the consent session", map[string]any{"error": "invalid_client", "client_id": "abc", "flow": "openid_connect", "flow_id": "d1ba0ad8-9107-4067-8d31-407ca59eb69c", "subflow": ""})
}

func (s *FirstFactorRedirectionSuite) TestShouldReplyOpenIDConnectFormRequiresLogin() {
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"test.example.com"},
					Policy:  "one_factor",
				},
				{
					Domains: []string{"two-factor.example.com"},
					Policy:  "two_factor",
				},
			},
		}})

	config := &schema.Configuration{
		IdentityProviders: schema.IdentityProviders{
			OIDC: &schema.IdentityProvidersOpenIDConnect{
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID: "abc",
					},
				},
			},
		},
	}

	s.mock.Ctx.Providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(config, s.mock.StorageMock, s.mock.Ctx.Providers.Templates)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false,
		"flow": "openid_connect",
		"flowID": "d1ba0ad8-9107-4067-8d31-407ca59eb69c"
	}`)

	form := url.Values{
		"max_age": []string{"0"},
	}

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),

		s.mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Eq(s.mock.Ctx), gomock.Eq(uuid.Must(uuid.Parse("d1ba0ad8-9107-4067-8d31-407ca59eb69c")))).
			Return(&model.OAuth2ConsentSession{Binding: mocks.UserAgentBindingDigest, ClientID: "abc", Form: form.Encode()}, nil),
	)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), &redirectResponse{Redirect: "https://login.example.com:8080/consent/openid/decision?flow=openid_connect&flow_id=d1ba0ad8-9107-4067-8d31-407ca59eb69c"})
}

func (s *FirstFactorRedirectionSuite) TestShouldReplyOpenIDConnectFormRequiresLoginBadForm() {
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"test.example.com"},
					Policy:  "one_factor",
				},
				{
					Domains: []string{"two-factor.example.com"},
					Policy:  "two_factor",
				},
			},
		}})

	config := &schema.Configuration{
		IdentityProviders: schema.IdentityProviders{
			OIDC: &schema.IdentityProvidersOpenIDConnect{
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID: "abc",
					},
				},
			},
		},
	}

	s.mock.Ctx.Providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(config, s.mock.StorageMock, s.mock.Ctx.Providers.Templates)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false,
		"flow": "openid_connect",
		"flowID": "d1ba0ad8-9107-4067-8d31-407ca59eb69c"
	}`)

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),

		s.mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Eq(s.mock.Ctx), gomock.Eq(uuid.Must(uuid.Parse("d1ba0ad8-9107-4067-8d31-407ca59eb69c")))).
			Return(&model.OAuth2ConsentSession{Binding: mocks.UserAgentBindingDigest, ClientID: "abc", Form: "1238y12978y189gb128g1287g12807g128702g38172%1"}, nil),
	)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageAuthenticationFailed)
	s.mock.AssertLogEntryAdvanced(s.T(), 0, logrus.ErrorLevel, "Error occurred getting the original form from the consent session", map[string]any{"error": "invalid URL escape \"%1\"", "client_id": "abc", "flow": "openid_connect", "flow_id": "d1ba0ad8-9107-4067-8d31-407ca59eb69c", "subflow": "", "username": "test"})
}

func (s *FirstFactorRedirectionSuite) TestShouldReplyOpenIDConnectNeeds2FA() {
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"test.example.com"},
					Policy:  "one_factor",
				},
				{
					Domains: []string{"two-factor.example.com"},
					Policy:  "two_factor",
				},
			},
		}})

	config := &schema.Configuration{
		IdentityProviders: schema.IdentityProviders{
			OIDC: &schema.IdentityProvidersOpenIDConnect{
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID:                  "abc",
						AuthorizationPolicy: "two_factor",
					},
				},
			},
		},
	}

	s.mock.Ctx.Providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(config, s.mock.StorageMock, s.mock.Ctx.Providers.Templates)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false,
		"flow": "openid_connect",
		"flowID": "d1ba0ad8-9107-4067-8d31-407ca59eb69c"
	}`)

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),

		s.mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Eq(s.mock.Ctx), gomock.Eq(uuid.Must(uuid.Parse("d1ba0ad8-9107-4067-8d31-407ca59eb69c")))).
			Return(&model.OAuth2ConsentSession{Binding: mocks.UserAgentBindingDigest, ClientID: "abc", Form: ""}, nil),
	)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), nil)
	s.mock.AssertLogEntryAdvanced(s.T(), 0, logrus.InfoLevel, "OpenID Connect 1.0 client requires 2FA", map[string]any{"client_id": "abc", "flow": "openid_connect", "flow_id": "d1ba0ad8-9107-4067-8d31-407ca59eb69c", "subflow": ""})
}

func (s *FirstFactorRedirectionSuite) TestShouldReplyOpenIDConnectNeeds1FA() {
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"test.example.com"},
					Policy:  "one_factor",
				},
				{
					Domains: []string{"two-factor.example.com"},
					Policy:  "two_factor",
				},
			},
		}})

	config := &schema.Configuration{
		IdentityProviders: schema.IdentityProviders{
			OIDC: &schema.IdentityProvidersOpenIDConnect{
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID:                  "abc",
						AuthorizationPolicy: "one_factor",
					},
				},
			},
		},
	}

	s.mock.Ctx.Providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(config, s.mock.StorageMock, s.mock.Ctx.Providers.Templates)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"requestMethod": "GET",
		"keepMeLoggedIn": false,
		"flow": "openid_connect",
		"flowID": "d1ba0ad8-9107-4067-8d31-407ca59eb69c"
	}`)

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),

		s.mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Eq(s.mock.Ctx), gomock.Eq(uuid.Must(uuid.Parse("d1ba0ad8-9107-4067-8d31-407ca59eb69c")))).
			Return(&model.OAuth2ConsentSession{Binding: mocks.UserAgentBindingDigest, ChallengeID: uuid.Must(uuid.Parse("d1ba0ad8-9107-4067-8d31-407ca59eb69c")), ClientID: "abc", Form: "grant_type=authorization_code"}, nil),
	)

	FirstFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), &redirectResponse{Redirect: "https://login.example.com:8080/api/oidc/authorization?client_id=abc&consent_id=d1ba0ad8-9107-4067-8d31-407ca59eb69c"})
}

type FirstFactorReauthenticateSuite struct {
	suite.Suite

	mock *mocks.MockAutheliaCtx
}

func (s *FirstFactorReauthenticateSuite) SetupTest() {
	s.mock = mocks.NewMockAutheliaCtx(s.T())

	session, err := s.mock.Ctx.GetSession()

	s.Require().NoError(err)

	session.Username = testValue

	session.SetOneFactorPasskey(s.mock.Ctx.GetClock().Now(), false, false, false, false)

	s.Require().NoError(s.mock.Ctx.SaveSession(&session))
}

func (s *FirstFactorReauthenticateSuite) TearDownTest() {
	s.mock.Close()
}

func (s *FirstFactorReauthenticateSuite) ExpectNoBans() {
	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).
		Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).
		Return(nil, nil)
}

func (s *FirstFactorReauthenticateSuite) TestShouldFailIfBodyIsNil() {
	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Failed to parse 1FA request body", "unable to parse body: unexpected end of JSON input")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorReauthenticateSuite) TestShouldFailIfBodyIsInBadFormat() {
	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test"
	}`)
	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Failed to parse 1FA request body", "unable to validate body: password: non zero value required")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorReauthenticateSuite) TestShouldFailIfUserProviderCheckPasswordFail() {
	s.ExpectNoBans()

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(false, fmt.Errorf("failed"))

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
			Username:   testValue,
			Successful: false,
			Banned:     false,
			Time:       s.mock.Clock.Now(),
			Type:       regulation.AuthType1FA,
			RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
		}))

	s.mock.Ctx.Request.SetBodyString(`{
		"password": "hello"
	}`)

	expectAuthnFailure(s.mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInternalError)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Unsuccessful 1FA authentication attempt by user 'test'", "failed")

	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorReauthenticateSuite) TestShouldCheckAuthenticationIsNotMarkedWhenProviderCheckPasswordError() {
	s.ExpectNoBans()

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(false, fmt.Errorf("invalid credentials"))

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
			Username:   testValue,
			Successful: false,
			Banned:     false,
			Time:       s.mock.Clock.Now(),
			Type:       regulation.AuthType1FA,
			RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
		}))

	s.mock.Ctx.Request.SetBodyString(`{
		"password": "hello"
	}`)

	expectAuthnFailure(s.mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInternalError)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)
}

func (s *FirstFactorReauthenticateSuite) TestShouldCheckUserNotBanned() {
	s.mock.Ctx.Providers.Regulator = regulation.NewRegulator(schema.Regulation{MaxRetries: 2}, s.mock.StorageMock, &s.mock.Clock)

	s.ExpectNoBans()

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"keepMeLoggedIn": true
	}`)

	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
			Return(false, fmt.Errorf("invalid credentials")),

		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(gomock.Eq(s.mock.Ctx), gomock.Eq(model.AuthenticationAttempt{
				Username:   testValue,
				Successful: false,
				Banned:     false,
				Time:       s.mock.Clock.Now(),
				Type:       regulation.AuthType1FA,
				RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
			})))

	expectAuthnFailure(s.mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInternalError)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)
}

func (s *FirstFactorReauthenticateSuite) TestShouldCheckBannedUser() {
	s.mock.Ctx.Providers.Regulator = regulation.NewRegulator(schema.Regulation{MaxRetries: 2, FindTime: time.Hour, BanTime: time.Hour}, s.mock.StorageMock, &s.mock.Clock)

	expires := s.mock.Clock.Now().Add(time.Hour)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"keepMeLoggedIn": true
	}`)

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).
			Return(nil, nil),
		s.mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).
			Return([]model.BannedUser{{ID: 1, Username: testValue, Expires: sql.NullTime{Time: expires, Valid: true}}}, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(gomock.Eq(s.mock.Ctx), gomock.Eq(model.AuthenticationAttempt{
				Username:   testValue,
				Successful: false,
				Banned:     true,
				Time:       s.mock.Clock.Now(),
				Type:       regulation.AuthType1FA,
				RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
			})))

	expectAuthnFailure(s.mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonBanned)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorReauthenticateSuite) TestShouldNameTheUserWhenTheAddressIsBanned() {
	s.mock.Ctx.Providers.Regulator = regulation.NewRegulator(schema.Regulation{MaxRetries: 2, FindTime: time.Hour, BanTime: time.Hour}, s.mock.StorageMock, &s.mock.Clock)

	expires := s.mock.Clock.Now().Add(time.Hour)

	s.mock.Ctx.Request.SetBodyString(`{
		"username": "test",
		"password": "hello",
		"keepMeLoggedIn": true
	}`)

	gomock.InOrder(
		s.mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).
			Return([]model.BannedIP{{ID: 1, IP: model.NewIP(s.mock.Ctx.RemoteIP()), Expires: sql.NullTime{Time: expires, Valid: true}}}, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(gomock.Eq(s.mock.Ctx), gomock.Any()))

	expectAuthnFailure(s.mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonBanned)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorReauthenticateSuite) TestShouldCheckAuthenticationIsMarkedWhenInvalidCredentials() {
	s.ExpectNoBans()

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(false, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
			Username:   testValue,
			Successful: false,
			Banned:     false,
			Time:       s.mock.Clock.Now(),
			Type:       regulation.AuthType1FA,
			RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
		}))

	s.mock.Ctx.Request.SetBodyString(`{
		"password": "hello"
	}`)

	expectAuthnFailure(s.mock, testValue, events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)
}

func (s *FirstFactorReauthenticateSuite) TestShouldFailIfUserProviderGetDetailsFail() {
	s.ExpectNoBans()

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(true, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(nil)

	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(nil, fmt.Errorf("failed"))

	s.mock.Ctx.Request.SetBodyString(`{
		"password": "hello"
	}`)

	expectAuthnSuccess(s.mock, testValue, events.StageFirstFactor, events.MethodPassword)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Could not obtain profile details during 1FA authentication for user 'test'", "failed")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

func (s *FirstFactorReauthenticateSuite) TestShouldNotFailIfAuthenticationMarkFail() {
	s.ExpectNoBans()

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(true, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(fmt.Errorf("failed"))

	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(&authentication.UserDetails{
			Username: testValue,
			Emails:   []string{"test@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	s.mock.Ctx.Request.SetBodyString(`{
		"password": "hello"
	}`)

	expectAuthnSuccess(s.mock, testValue, events.StageFirstFactor, events.MethodPassword)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Failed to record 1FA authentication attempt", "failed")

	s.mock.Assert200OK(s.T(), nil)
}

func (s *FirstFactorReauthenticateSuite) TestShouldNotWriteMetadataWhenAdministrationDisabled() {
	s.expectReauthenticateMetadataSuccess(nil, false)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), nil)
}

func (s *FirstFactorReauthenticateSuite) TestShouldWriteSignInDateWhenAdministrationEnabled() {
	s.expectReauthenticateMetadataSuccess(nil, true)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), nil)
}

func (s *FirstFactorReauthenticateSuite) TestShouldLogWhenMetadataWriteFails() {
	s.expectReauthenticateMetadataSuccess(errors.New("metadata failed"), true)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), nil)

	s.mock.AssertLogEntryAdvanced(s.T(), 0, logrus.ErrorLevel, "failed to update user sign in date for user 'test'", map[string]any{"error": "metadata failed"})
}

func (s *FirstFactorReauthenticateSuite) TestShouldSaveUsernameFromAuthenticationBackendInSession() {
	s.ExpectNoBans()

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(true, nil)

	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(&authentication.UserDetails{
			Username: "Test",
			Emails:   []string{"test@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(nil)

	s.mock.Ctx.Request.SetBodyString(`{
		"password": "hello"
	}`)

	expectAuthnSuccess(s.mock, testValue, events.StageFirstFactor, events.MethodPassword)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	assert.Equal(s.T(), fasthttp.StatusOK, s.mock.Ctx.Response.StatusCode())
	assert.Equal(s.T(), []byte("{\"status\":\"OK\"}"), s.mock.Ctx.Response.Body())

	userSession, err := s.mock.Ctx.GetSession()
	s.Assert().NoError(err)

	assert.Equal(s.T(), "test", userSession.Username)
	assert.Equal(s.T(), false, userSession.KeepMeLoggedIn)
	assert.Equal(s.T(), authentication.OneFactor, userSession.AuthenticationLevel(s.mock.Ctx.Configuration.WebAuthn.EnablePasskey2FA))
}

func (s *FirstFactorReauthenticateSuite) TestShouldKeepAdminElevationWhenRegeneratingSession() {
	previous, err := s.mock.Ctx.GetSession()
	s.Require().NoError(err)

	previous.Elevations.Admin = &session.Elevation{ID: 2, RemoteIP: s.mock.Ctx.RemoteIP(), Expires: s.mock.Ctx.GetClock().Now().Add(30 * time.Minute).Truncate(time.Second)}

	s.Require().NoError(s.mock.Ctx.SaveSession(&previous))

	before := string(s.mock.Ctx.Response.Header.PeekCookie(session.SessionCookieName("authelia_session")))

	s.Require().NotEmpty(before)

	s.ExpectNoBans()

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(true, nil)

	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(&authentication.UserDetails{Username: testValue}, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(nil)

	s.mock.Ctx.Request.SetBodyString(`{"password":"hello"}`)

	expectAuthnSuccess(s.mock, testValue, events.StageFirstFactor, events.MethodPassword)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.Equal(fasthttp.StatusOK, s.mock.Ctx.Response.StatusCode())
	s.NotEqual(before, string(s.mock.Ctx.Response.Header.PeekCookie(session.SessionCookieName("authelia_session"))))

	userSession, err := s.mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal(previous.Elevations.Admin, userSession.Elevations.Admin)
}

func (s *FirstFactorReauthenticateSuite) TestShouldFailIfBanCheckFails() {
	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).
		Return(nil, fmt.Errorf("failed to load banned ip"))

	s.mock.Ctx.Request.SetBodyString(`{
		"password": "hello"
	}`)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.AssertLastLogMessage(s.T(), "Failed to perform 1FA authentication regulation for user 'test'", "failed to load banned ip")
	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
}

type FirstFactorReauthenticateRedirectionSuite struct {
	suite.Suite

	mock *mocks.MockAutheliaCtx
}

func (s *FirstFactorReauthenticateRedirectionSuite) SetupTest() {
	s.mock = mocks.NewMockAutheliaCtx(s.T())

	session, err := s.mock.Ctx.GetSession()

	s.Require().NoError(err)

	session.Username = testValue

	session.SetOneFactorPasskey(s.mock.Ctx.GetClock().Now(), false, false, false, false)

	s.Require().NoError(s.mock.Ctx.SaveSession(&session))

	s.mock.Ctx.Configuration.Session.Cookies[0].DefaultRedirectionURL = &url.URL{Scheme: "https", Host: "default.local"}
	s.mock.Ctx.Configuration.AccessControl.DefaultPolicy = testBypass
	s.mock.Ctx.Configuration.AccessControl.Rules = []schema.AccessControlRule{
		{
			Domains: []string{"default.local"},
			Policy:  "one_factor",
		},
	}
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&s.mock.Ctx.Configuration)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).
		Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).
		Return(nil, nil)

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(true, nil)

	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(&authentication.UserDetails{
			Username: testValue,
			Emails:   []string{"test@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(nil)

	expectAuthnSuccess(s.mock, testValue, events.StageFirstFactor, events.MethodPassword)
}

func (s *FirstFactorReauthenticateRedirectionSuite) TearDownTest() {
	s.mock.Close()
}

func (s *FirstFactorReauthenticateRedirectionSuite) TestShouldRedirectToDefaultURLWhenNoTargetURLProvidedAndTwoFactorDisabled() {
	s.mock.Ctx.Request.SetBodyString(`{
		"password": "hello"
	}`)
	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), &redirectResponse{Redirect: "https://www.example.com"})
}

func (s *FirstFactorReauthenticateRedirectionSuite) TestShouldRedirectToDefaultURLWhenURLIsUnsafeAndTwoFactorDisabled() {
	s.mock.Ctx.Request.SetBodyString(`{
		"password": "hello",
		"targetURL": "http://notsafe.local"
	}`)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), &redirectResponse{Redirect: "https://www.example.com"})
}

func (s *FirstFactorReauthenticateRedirectionSuite) TestShouldReply200WhenNoTargetURLProvidedAndTwoFactorEnabled() {
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "two_factor",
		},
	})
	s.mock.Ctx.Request.SetBodyString(`{
		"password": "hello"
	}`)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), nil)
}

func (s *FirstFactorReauthenticateRedirectionSuite) TestShouldReply200WhenUnsafeTargetURLProvidedAndTwoFactorEnabled() {
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"test.example.com"},
					Policy:  "one_factor",
				},
				{
					Domains: []string{"example.com"},
					Policy:  "two_factor",
				},
			},
		}})
	s.mock.Ctx.Request.SetBodyString(`{
		"password": "hello"
	}`)

	FirstFactorReauthenticatePOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), nil)
}

func (s *FirstFactorSuite) expectFirstFactorMetadataSuccess(metadataErr error, enabled bool) {
	s.mock.Ctx.Configuration.Administration.Enabled = enabled

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(true, nil)

	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(&authentication.UserDetails{Username: testValue, Emails: []string{"test@example.com"}}, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(s.mock.Ctx), gomock.Eq(model.NewIP(s.mock.Ctx.RemoteIP()))).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(s.mock.Ctx), gomock.Eq(testValue)).Return(nil, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(nil)

	if enabled {
		s.mock.StorageMock.
			EXPECT().
			UpdateUserSignInDateByUsername(s.mock.Ctx, gomock.Eq(testValue), gomock.Any()).
			Return(metadataErr)
	}

	s.mock.Ctx.Request.SetBodyString(`{"username":"test","password":"hello","keepMeLoggedIn":false}`)

	expectAuthnSuccess(s.mock, testValue, events.StageFirstFactor, events.MethodPassword)
}

func (s *FirstFactorReauthenticateSuite) expectReauthenticateMetadataSuccess(metadataErr error, enabled bool) {
	s.mock.Ctx.Configuration.Administration.Enabled = enabled

	s.ExpectNoBans()

	s.mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq(testValue), gomock.Eq("hello")).
		Return(true, nil)

	s.mock.UserProviderMock.
		EXPECT().
		GetDetails(gomock.Eq(testValue)).
		Return(&authentication.UserDetails{Username: testValue, Emails: []string{"test@example.com"}}, nil)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(s.mock.Ctx, gomock.Any()).
		Return(nil)

	if enabled {
		s.mock.StorageMock.
			EXPECT().
			UpdateUserSignInDateByUsername(s.mock.Ctx, gomock.Eq(testValue), gomock.Any()).
			Return(metadataErr)
	}

	s.mock.Ctx.Request.SetBodyString(`{"password":"hello"}`)

	expectAuthnSuccess(s.mock, testValue, events.StageFirstFactor, events.MethodPassword)
}

func expectFirstFactorLengthDetailsAndBans(mock *mocks.MockAutheliaCtx) {
	gomock.InOrder(
		mock.UserProviderMock.EXPECT().GetDetails(gomock.Eq(testValue)).Return(&authentication.UserDetails{Username: testValue}, nil),
		mock.StorageMock.EXPECT().LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
		mock.StorageMock.EXPECT().LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),
	)
}

func expectFirstFactorLengthBans(mock *mocks.MockAutheliaCtx) {
	gomock.InOrder(
		mock.StorageMock.EXPECT().LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
		mock.StorageMock.EXPECT().LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq(testValue)).Return(nil, nil),
	)
}

func newFirstFactorLengthAttempt(mock *mocks.MockAutheliaCtx, username string, banned bool) model.AuthenticationAttempt {
	return model.AuthenticationAttempt{
		Username:   username,
		Successful: false,
		Banned:     banned,
		Time:       mock.Clock.Now(),
		Type:       regulation.AuthType1FA,
		RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
	}
}
