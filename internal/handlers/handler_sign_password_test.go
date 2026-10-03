// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/regulation"
)

func TestSecondFactorPasswordPOSTShouldErrorSessionProviderUnavailable(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")
	mock.Ctx.Request.SetBody([]byte(`{"password":"123456"}`))

	SecondFactorPasswordPOST(nil)(mock.Ctx)

	mock.Assert401KO(t, messageAuthenticationFailed)

	AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Failed to get session provider during 2FA attempt", "unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")
}

func TestSecondFactorPasswordPOSTPasswordLength(t *testing.T) {
	testCases := []struct {
		Name     string
		Password string
		Check    bool
		Error    string
	}{
		{
			Name:     "ShouldMarkIncorrectPassword",
			Password: "123456",
			Check:    true,
			Error:    "",
		},
		{
			Name:     "ShouldMarkPasswordTooLong",
			Password: strings.Repeat("a", passwordMaxLength+1),
			Check:    false,
			Error:    "password exceeds the maximum length of 256 bytes",
		},
		{
			Name:     "ShouldMarkPasswordTooLongMultiByte",
			Password: strings.Repeat("é", passwordMaxLength/2) + "a",
			Check:    false,
			Error:    "password exceeds the maximum length of 256 bytes",
		},
		{
			Name:     "ShouldCheckPasswordAtMaximumLengthMultiByte",
			Password: strings.Repeat("é", passwordMaxLength/2),
			Check:    true,
			Error:    "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = testUsername
			userSession.AuthenticationMethodRefs.WebAuthn = true

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			attempt := model.AuthenticationAttempt{
				Username:   testUsername,
				Successful: false,
				Banned:     false,
				Time:       mock.Clock.Now(),
				Type:       regulation.AuthTypePassword,
				RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
			}

			if tc.Check {
				gomock.InOrder(
					mock.UserProviderMock.EXPECT().CheckUserPassword(gomock.Eq(testUsername), gomock.Eq(tc.Password)).Return(false, nil),
					mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(attempt)).Return(nil),
				)
			} else {
				mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Eq(attempt)).Return(nil)
			}

			expectAuthnFailure(mock, testUsername, events.StageSecondFactor, events.MethodPassword, events.ReasonInvalidCredentials)

			body, err := json.Marshal(bodySecondFactorPasswordRequest{Password: tc.Password}) //nolint:gosec
			require.NoError(t, err)

			mock.Ctx.Request.SetBody(body)

			delayer := &testDelayer{}

			SecondFactorPasswordPOST(delayer)(mock.Ctx)

			assert.Equal(t, fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
			assert.Equal(t, `{"status":"KO","code":"authentication_failed","message":"Authentication failed. Check your credentials."}`, string(mock.Ctx.Response.Body()))
			assert.Equal(t, "application/json; charset=utf-8", string(mock.Ctx.Response.Header.ContentType()))
			assert.True(t, delayer.delayed)
			assert.False(t, delayer.successful)

			AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Unsuccessful Password authentication attempt by user 'john'", tc.Error)
		})
	}
}

func TestRunHandlerSignPasswordSuite(t *testing.T) {
	suite.Run(t, new(HandlerSignPasswordSuite))
}

type HandlerSignPasswordSuite struct {
	suite.Suite

	mock *mocks.MockAutheliaCtx
}

func (s *HandlerSignPasswordSuite) SetupTest() {
	s.mock = mocks.NewMockAutheliaCtx(s.T())
	userSession, err := s.mock.Ctx.GetSession()
	s.Assert().NoError(err)

	userSession.Username = testUsername
	userSession.AuthenticationMethodRefs.WebAuthn = true
	userSession.AuthenticationMethodRefs.WebAuthnUserPresence = true
	userSession.AuthenticationMethodRefs.WebAuthnUserVerified = true

	s.Assert().NoError(s.mock.Ctx.SaveSession(&userSession))

	s.mock.Clock.Set(time.Unix(1701295903, 0))
	s.mock.Ctx.Providers.Clock = &s.mock.Clock
	s.mock.Ctx.Configuration.TOTP = schema.DefaultTOTPConfiguration
}

func (s *HandlerSignPasswordSuite) TearDownTest() {
	s.mock.Close()
}

func (s *HandlerSignPasswordSuite) AssertLastLogMessage(message string, err string) {
	AssertLogEntryMessageAndError(s.T(), s.mock.Hook.LastEntry(), message, err)
}

func (s *HandlerSignPasswordSuite) TestShouldRedirectUserToDefaultURL() {
	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			CheckUserPassword(gomock.Eq("john"), gomock.Eq("123456")).
			Return(true, nil),
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq(testUsername)).
			Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
				Username:   testUsername,
				Successful: true,
				Banned:     false,
				Time:       s.mock.Clock.Now(),
				Type:       regulation.AuthTypePassword,
				RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
			})).
			Return(nil),
	)

	s.mock.Ctx.Configuration.Session.Cookies[0].DefaultRedirectionURL = testRedirectionURL

	bodyBytes, err := json.Marshal(bodySecondFactorPasswordRequest{ //nolint:gosec
		Password: "123456",
	})

	s.Require().NoError(err)
	s.mock.Ctx.Request.SetBody(bodyBytes)

	expectAuthnSuccess(s.mock, testUsername, events.StageSecondFactor, events.MethodPassword)

	SecondFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), redirectResponse{
		Redirect: testRedirectionURLString,
	})
}

func (s *HandlerSignPasswordSuite) TestShouldHandleOpenIDConnect() {
	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			CheckUserPassword(gomock.Eq("john"), gomock.Eq("123456")).
			Return(true, nil),
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq(testUsername)).
			Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
				Username:   testUsername,
				Successful: true,
				Banned:     false,
				Time:       s.mock.Clock.Now(),
				Type:       regulation.AuthTypePassword,
				RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
			})).
			Return(nil),
	)

	s.mock.Ctx.Configuration.Session.Cookies[0].DefaultRedirectionURL = testRedirectionURL

	bodyBytes, err := json.Marshal(bodySecondFactorPasswordRequest{ //nolint:gosec
		Password: "123456",
		Flow:     flowNameOpenIDConnect,
		FlowID:   "abc",
	})
	s.Require().NoError(err)
	s.mock.Ctx.Request.SetBody(bodyBytes)

	expectAuthnSuccess(s.mock, testUsername, events.StageSecondFactor, events.MethodPassword)

	SecondFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageAuthenticationFailed)
	s.mock.AssertLogEntryAdvanced(s.T(), 0, logrus.ErrorLevel, "Error occurred parsing the consent session flow id", map[string]any{"error": "invalid UUID length: 3", "flow": "openid_connect", "flow_id": "abc", "subflow": ""})
}

func (s *HandlerSignPasswordSuite) TestShouldRedirectUserToDefaultURLDelayFunc() {
	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			CheckUserPassword(gomock.Eq("john"), gomock.Eq("123456")).
			Return(true, nil),
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq(testUsername)).
			Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
				Username:   testUsername,
				Successful: true,
				Banned:     false,
				Time:       s.mock.Clock.Now(),
				Type:       regulation.AuthTypePassword,
				RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
			})).
			Return(nil),
	)

	s.mock.Ctx.Configuration.Session.Cookies[0].DefaultRedirectionURL = testRedirectionURL

	bodyBytes, err := json.Marshal(bodySecondFactorPasswordRequest{ //nolint:gosec
		Password: "123456",
	})
	s.Require().NoError(err)
	s.mock.Ctx.Request.SetBody(bodyBytes)

	expectAuthnSuccess(s.mock, testUsername, events.StageSecondFactor, events.MethodPassword)

	SecondFactorPasswordPOST(middlewares.NewTimingAttackDelay(10, time.Millisecond))(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), redirectResponse{
		Redirect: testRedirectionURLString,
	})
}

func (s *HandlerSignPasswordSuite) TestShouldErrorMarkAttempt() {
	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			CheckUserPassword(gomock.Eq("john"), gomock.Eq("123456")).
			Return(true, nil),
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq(testUsername)).
			Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
				Username:   testUsername,
				Successful: true,
				Banned:     false,
				Time:       s.mock.Clock.Now(),
				Type:       regulation.AuthTypePassword,
				RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
			})).
			Return(fmt.Errorf("bad socket")),
	)

	s.mock.Ctx.Configuration.Session.Cookies[0].DefaultRedirectionURL = testRedirectionURL

	bodyBytes, err := json.Marshal(bodySecondFactorPasswordRequest{ //nolint:gosec
		Password: "123456",
	})
	s.Require().NoError(err)
	s.mock.Ctx.Request.SetBody(bodyBytes)

	expectAuthnSuccess(s.mock, testUsername, events.StageSecondFactor, events.MethodPassword)

	SecondFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), &redirectResponse{Redirect: "https://www.example.com"})
	s.AssertLastLogMessage("Failed to record Password authentication attempt", "bad socket")
}

func (s *HandlerSignPasswordSuite) TestShouldHandleBadPassword() {
	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			CheckUserPassword(gomock.Eq("john"), gomock.Eq("123456")).
			Return(false, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
				Username:   testUsername,
				Successful: false,
				Banned:     false,
				Time:       s.mock.Clock.Now(),
				Type:       regulation.AuthTypePassword,
				RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
			})).
			Return(nil),
	)

	s.mock.Ctx.Configuration.Session.Cookies[0].DefaultRedirectionURL = testRedirectionURL

	bodyBytes, err := json.Marshal(bodySecondFactorPasswordRequest{ //nolint:gosec
		Password: "123456",
	})
	s.Require().NoError(err)
	s.mock.Ctx.Request.SetBody(bodyBytes)

	expectAuthnFailure(s.mock, testUsername, events.StageSecondFactor, events.MethodPassword, events.ReasonInvalidCredentials)

	SecondFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
	s.AssertLastLogMessage("Unsuccessful Password authentication attempt by user 'john'", "")
}

func (s *HandlerSignPasswordSuite) TestShouldHandleBadPasswordMarkAttemptError() {
	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			CheckUserPassword(gomock.Eq("john"), gomock.Eq("123456")).
			Return(false, nil),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
				Username:   testUsername,
				Successful: false,
				Banned:     false,
				Time:       s.mock.Clock.Now(),
				Type:       regulation.AuthTypePassword,
				RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
			})).
			Return(fmt.Errorf("bad sockets")),
	)

	s.mock.Ctx.Configuration.Session.Cookies[0].DefaultRedirectionURL = testRedirectionURL

	bodyBytes, err := json.Marshal(bodySecondFactorPasswordRequest{ //nolint:gosec
		Password: "123456",
	})
	s.Require().NoError(err)
	s.mock.Ctx.Request.SetBody(bodyBytes)

	expectAuthnFailure(s.mock, testUsername, events.StageSecondFactor, events.MethodPassword, events.ReasonInvalidCredentials)

	SecondFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
	s.AssertLastLogMessage("Unsuccessful Password authentication attempt by user 'john'", "")
}

func (s *HandlerSignPasswordSuite) TestShouldHandleBadPasswordWithError() {
	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			CheckUserPassword(gomock.Eq("john"), gomock.Eq("123456")).
			Return(false, fmt.Errorf("bad user pass")),
		s.mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(s.mock.Ctx, gomock.Eq(model.AuthenticationAttempt{
				Username:   testUsername,
				Successful: false,
				Banned:     false,
				Time:       s.mock.Clock.Now(),
				Type:       regulation.AuthTypePassword,
				RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
			})).
			Return(nil),
	)

	s.mock.Ctx.Configuration.Session.Cookies[0].DefaultRedirectionURL = testRedirectionURL

	bodyBytes, err := json.Marshal(bodySecondFactorPasswordRequest{ //nolint:gosec
		Password: "123456",
	})
	s.Require().NoError(err)
	s.mock.Ctx.Request.SetBody(bodyBytes)

	expectAuthnFailure(s.mock, testUsername, events.StageSecondFactor, events.MethodPassword, events.ReasonInternalError)

	SecondFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
	s.AssertLastLogMessage("Unsuccessful Password authentication attempt by user 'john'", "bad user pass")
}

func (s *HandlerSignPasswordSuite) TestShouldErrorBadRequestBody() {
	s.mock.Ctx.Configuration.Session.Cookies[0].DefaultRedirectionURL = testRedirectionURL

	s.mock.Ctx.Request.SetBody([]byte(`{"password":`))

	SecondFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
	s.AssertLastLogMessage("Failed to parse 1FA request body", "unable to parse body: jsontext: unexpected EOF within \"/password\" after offset 12")
}

func (s *HandlerSignPasswordSuite) TestShouldHandleUserDetailsError() {
	gomock.InOrder(
		s.mock.UserProviderMock.
			EXPECT().
			CheckUserPassword(gomock.Eq("john"), gomock.Eq("123456")).
			Return(true, nil),
		s.mock.UserProviderMock.
			EXPECT().
			GetDetails(gomock.Eq(testUsername)).
			Return(nil, fmt.Errorf("failed to lookup user")),
	)

	s.mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(gomock.Any(), gomock.Any()).
		Times(0)

	bodyBytes, err := json.Marshal(bodySecondFactorPasswordRequest{ //nolint:gosec
		Password: "123456",
	})
	s.Require().NoError(err)
	s.mock.Ctx.Request.SetBody(bodyBytes)

	SecondFactorPasswordPOST(nil)(s.mock.Ctx)

	s.mock.Assert401KO(s.T(), messageAuthenticationFailed)
	s.AssertLastLogMessage("Could not obtain profile details during Password authentication for user 'john'", "failed to lookup user")
}
