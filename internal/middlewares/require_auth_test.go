// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/cache"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestRequireElevated(t *testing.T) {
	type elevation struct {
		id      int
		expires time.Duration
		ip      net.IP
	}

	type response struct {
		Status string                                `json:"status"`
		Data   middlewares.ElevatedForbiddenResponse `json:"data"`
	}

	testCases := []struct {
		name              string
		level             authentication.Level
		elevation         *elevation
		require2FA        bool
		skip2fA           bool
		setup             func(t *testing.T, mock *mocks.MockAutheliaCtx)
		expected          int
		expected1FA       bool
		expected2FA       bool
		expectedElevation bool
	}{
		{
			"ShouldPassAuthenticatedElevatedUser",
			authentication.OneFactor,
			&elevation{
				1, time.Minute, net.ParseIP("127.0.0.1"),
			},
			false,
			false,
			nil,
			fasthttp.StatusOK,
			false,
			false,
			false,
		},
		{
			"ShouldRequireElevation",
			authentication.OneFactor,
			nil,
			false,
			false,
			nil,
			fasthttp.StatusForbidden,
			false,
			false,
			true,
		},
		{
			"ShouldRequireElevationExpired",
			authentication.OneFactor,
			&elevation{
				1, time.Minute * -1, net.ParseIP("127.0.0.1"),
			},
			false,
			false,
			nil,
			fasthttp.StatusForbidden,
			false,
			false,
			true,
		},
		{
			"ShouldRequireElevationBadIP",
			authentication.OneFactor,
			&elevation{
				1, time.Minute, net.ParseIP("127.0.0.2"),
			},
			false,
			false,
			nil,
			fasthttp.StatusForbidden,
			false,
			false,
			true,
		},
		{
			"ShouldPassElevationBadIPWhenRemoteIPCheckDisabled",
			authentication.OneFactor,
			&elevation{
				1, time.Minute, net.ParseIP("2001:db8::1"),
			},
			false,
			false,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.DisableRemoteIPCheck = true
			},
			fasthttp.StatusOK,
			false,
			false,
			false,
		},
		{
			"ShouldRequireElevationExpiredWhenRemoteIPCheckDisabled",
			authentication.OneFactor,
			&elevation{
				1, time.Minute * -1, net.ParseIP("2001:db8::1"),
			},
			false,
			false,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.DisableRemoteIPCheck = true
			},
			fasthttp.StatusForbidden,
			false,
			false,
			true,
		},
		{
			"ShouldRequire2FAWhenElevated",
			authentication.OneFactor,
			&elevation{
				1, time.Minute, net.ParseIP("127.0.0.1"),
			},
			true,
			false,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).
					Return(model.UserInfo{HasWebAuthn: true}, nil)
			},
			fasthttp.StatusForbidden,
			false,
			true,
			false,
		},
		{
			"ShouldNotRequire2FAWhenNotSetup",
			authentication.OneFactor,
			&elevation{
				1, time.Minute, net.ParseIP("127.0.0.1"),
			},
			true,
			false,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).
					Return(model.UserInfo{}, nil)
			},
			fasthttp.StatusOK,
			false,
			false,
			false,
		},
		{
			"ShouldRequire2FAWhenError",
			authentication.OneFactor,
			&elevation{
				1, time.Minute, net.ParseIP("127.0.0.1"),
			},
			true,
			false,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).
					Return(model.UserInfo{}, errors.New("example"))
			},
			fasthttp.StatusForbidden,
			false,
			true,
			false,
		},
		{
			"ShouldPass2FAUser",
			authentication.TwoFactor,
			nil,
			false,
			true,
			nil,
			fasthttp.StatusOK,
			false,
			false,
			false,
		},
		{
			"ShouldRequireElevation1FAUser",
			authentication.OneFactor,
			nil,
			false,
			true,
			nil,
			fasthttp.StatusForbidden,
			false,
			false,
			true,
		},
		{
			"ShouldRequireAuthentication",
			authentication.NotAuthenticated,
			nil,
			false,
			true,
			nil,
			fasthttp.StatusForbidden,
			true,
			false,
			false,
		},
		{
			"ShouldNotAcceptAdminElevation",
			authentication.OneFactor,
			nil,
			false,
			false,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				userSession.Elevations.Admin = &session.Elevation{ID: 1, Expires: mock.Clock.Now().Add(time.Minute), RemoteIP: net.ParseIP("127.0.0.1")}

				require.NoError(t, mock.Ctx.SaveSession(&userSession))
			},
			fasthttp.StatusForbidden,
			false,
			false,
			true,
		},
		{
			"ShouldNotReadAdministrationReauthentication",
			authentication.OneFactor,
			&elevation{
				1, time.Minute, net.ParseIP("127.0.0.1"),
			},
			false,
			false,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.ElevatedSession = schema.AdministrationElevatedSession{
					CodeLifespan:             time.Minute,
					ElevationLifespan:        time.Minute,
					Characters:               8,
					RequireSecondFactor:      true,
					RequireReauthentication:  schema.ElevatedSessionReauthenticationPassword,
					ReauthenticationLifespan: time.Minute,
				}

				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				userSession.FirstFactorAuthnTimestamp = mock.Clock.Now().Add(-time.Hour).Unix()

				require.NoError(t, mock.Ctx.SaveSession(&userSession))
			},
			fasthttp.StatusOK,
			false,
			false,
			false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.IdentityValidation.ElevatedSession = schema.IdentityValidationElevatedSession{
				CodeLifespan:        time.Minute,
				ElevationLifespan:   time.Minute,
				Characters:          8,
				RequireSecondFactor: tc.require2FA,
				SkipSecondFactor:    tc.skip2fA,
			}

			mock.Ctx.Providers.Clock = &mock.Clock
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedFor, "127.0.0.1")

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			switch tc.level {
			case authentication.OneFactor:
				userSession.Username = john
				userSession.AuthenticationMethodRefs.UsernameAndPassword = true
				userSession.AuthenticationMethodRefs.WebAuthn = false
			case authentication.TwoFactor:
				userSession.Username = john
				userSession.AuthenticationMethodRefs.UsernameAndPassword = true
				userSession.AuthenticationMethodRefs.WebAuthn = true
			case authentication.NotAuthenticated:
				userSession.AuthenticationMethodRefs.UsernameAndPassword = false
				userSession.AuthenticationMethodRefs.WebAuthn = false
			}

			if tc.elevation != nil {
				userSession.Elevations.User = &session.Elevation{
					ID:       tc.elevation.id,
					Expires:  mock.Clock.Now().Add(tc.elevation.expires),
					RemoteIP: tc.elevation.ip,
				}
			}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			if tc.setup != nil {
				tc.setup(t, mock)
			}

			handler := middlewares.RequireElevated(NilHandler)

			handler(mock.Ctx)

			assert.Equal(t, tc.expected, mock.Ctx.Response.StatusCode())

			if tc.expected == fasthttp.StatusOK {
				assert.Equal(t, "text/plain; charset=utf-8", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderContentType)))
				assert.Equal(t, "Example Nil", string(mock.Ctx.Response.Body()))
			} else {
				data := &response{}

				require.NoError(t, json.Unmarshal(mock.Ctx.Response.Body(), data))

				assert.Equal(t, tc.expectedElevation, data.Data.Elevation)
				assert.Equal(t, tc.expected1FA, data.Data.FirstFactor)
				assert.Equal(t, tc.expected2FA, data.Data.SecondFactor)
			}
		})
	}
}

func TestRequireSettingsSecondFactor(t *testing.T) {
	type response struct {
		Status string                                `json:"status"`
		Data   middlewares.ElevatedForbiddenResponse `json:"data"`
	}

	testCases := []struct {
		name         string
		level        authentication.Level
		require2FA   bool
		elevation2FA bool
		setup        func(t *testing.T, mock *mocks.MockAutheliaCtx)
		expected     int
		expected1FA  bool
		expected2FA  bool
	}{
		{
			"ShouldPass1FAUserWhenNotRequired",
			authentication.OneFactor,
			false,
			false,
			nil,
			fasthttp.StatusOK,
			false,
			false,
		},
		{
			"ShouldPass1FAUserWhenOnlyRequiredForElevation",
			authentication.OneFactor,
			false,
			true,
			nil,
			fasthttp.StatusOK,
			false,
			false,
		},
		{
			"ShouldPass2FAUser",
			authentication.TwoFactor,
			true,
			false,
			nil,
			fasthttp.StatusOK,
			false,
			false,
		},
		{
			"ShouldRequire2FAWhenWebAuthnSetup",
			authentication.OneFactor,
			true,
			false,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).
					Return(model.UserInfo{HasWebAuthn: true}, nil)
			},
			fasthttp.StatusForbidden,
			false,
			true,
		},
		{
			"ShouldRequire2FAWhenTOTPSetup",
			authentication.OneFactor,
			true,
			false,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).
					Return(model.UserInfo{HasTOTP: true}, nil)
			},
			fasthttp.StatusForbidden,
			false,
			true,
		},
		{
			"ShouldNotRequire2FAWhenNotSetup",
			authentication.OneFactor,
			true,
			false,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).
					Return(model.UserInfo{}, nil)
			},
			fasthttp.StatusOK,
			false,
			false,
		},
		{
			"ShouldRequire2FAWhenError",
			authentication.OneFactor,
			true,
			false,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).
					Return(model.UserInfo{}, errors.New("example"))
			},
			fasthttp.StatusForbidden,
			false,
			true,
		},
		{
			"ShouldRequireAuthentication",
			authentication.NotAuthenticated,
			true,
			false,
			nil,
			fasthttp.StatusForbidden,
			true,
			false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.IdentityValidation.ElevatedSession.RequireSecondFactor = tc.elevation2FA
			mock.Ctx.Configuration.UserSettings.RequireSecondFactor = tc.require2FA

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			switch tc.level {
			case authentication.OneFactor:
				userSession.Username = john
				userSession.AuthenticationMethodRefs.UsernameAndPassword = true
				userSession.AuthenticationMethodRefs.WebAuthn = false
			case authentication.TwoFactor:
				userSession.Username = john
				userSession.AuthenticationMethodRefs.UsernameAndPassword = true
				userSession.AuthenticationMethodRefs.WebAuthn = true
			case authentication.NotAuthenticated:
				userSession.AuthenticationMethodRefs.UsernameAndPassword = false
				userSession.AuthenticationMethodRefs.WebAuthn = false
			}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			if tc.setup != nil {
				tc.setup(t, mock)
			}

			handler := middlewares.RequireSettingsSecondFactor(NilHandler)

			handler(mock.Ctx)

			assert.Equal(t, tc.expected, mock.Ctx.Response.StatusCode())

			if tc.expected == fasthttp.StatusOK {
				assert.Equal(t, "text/plain; charset=utf-8", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderContentType)))
				assert.Equal(t, "Example Nil", string(mock.Ctx.Response.Body()))
			} else {
				data := &response{}

				require.NoError(t, json.Unmarshal(mock.Ctx.Response.Body(), data))

				assert.False(t, data.Data.Elevation)
				assert.Equal(t, tc.expected1FA, data.Data.FirstFactor)
				assert.Equal(t, tc.expected2FA, data.Data.SecondFactor)
			}
		})
	}
}

func TestRequireElevatedOrPasswordChangeRequiredShouldRequireSettingsSecondFactor(t *testing.T) {
	testCases := []struct {
		name     string
		held     bool
		info     *model.UserInfo
		expected bool
	}{
		{"ShouldAdmitASessionHeldPendingAPasswordChange", true, nil, true},
		{"ShouldAdmitAnElevatedSessionWithoutASecondFactor", false, &model.UserInfo{}, true},
		{"ShouldRefuseAnElevatedSessionWithASecondFactor", false, &model.UserInfo{HasTOTP: true}, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Configuration.UserSettings.RequireSecondFactor = true
			mock.Ctx.Providers.Clock = &mock.Clock
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedFor, "127.0.0.1")

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			if tc.held {
				userSession.SetPasswordChangeRequired(time.Unix(1700000000, 0), john)
			} else {
				userSession.Username = john
				userSession.AuthenticationMethodRefs.UsernameAndPassword = true
				userSession.Elevations.User = &session.Elevation{
					ID:       1,
					Expires:  mock.Clock.Now().Add(time.Minute),
					RemoteIP: net.ParseIP("127.0.0.1"),
				}
			}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			if tc.info != nil {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(*tc.info, nil)
			}

			var reached bool

			middlewares.RequireElevatedOrPasswordChangeRequired(func(ctx *middlewares.AutheliaCtx) { reached = true })(mock.Ctx)

			assert.Equal(t, tc.expected, reached)
		})
	}
}

func TestRequireAdminElevated(t *testing.T) {
	const (
		bodyFirstFactor      = `{"status":"KO","data":{"admin_elevation":false,"first_factor":true,"second_factor":false,"reauthentication":false}}`
		bodySecondFactor     = `{"status":"KO","data":{"admin_elevation":false,"first_factor":false,"second_factor":true,"reauthentication":false}}`
		bodyReauthentication = `{"status":"KO","data":{"admin_elevation":false,"first_factor":false,"second_factor":false,"reauthentication":true}}`
		bodyAdminElevation   = `{"status":"KO","data":{"admin_elevation":true,"first_factor":false,"second_factor":false,"reauthentication":false}}`
		bodyForbidden        = "403 Forbidden"
		bodyNext             = "Example Nil"
	)

	testCases := []struct {
		Name           string
		Config         schema.AdministrationElevatedSession
		Setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Prior          bool
		ExpectedStatus int
		Expected       string
		Assert         func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name:   "ShouldPassElevatedAdminAtTwoFactor",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)

				expectTestAdminElevationRecord(mock)
			},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       bodyNext,
		},
		{
			Name:           "ShouldForbidAnonymous",
			Config:         newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyFirstFactor,
		},
		{
			Name:   "ShouldForbidWhenSessionLookupFails",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestSessionRepository(t, mock, &failingSessionRepository{Repository: cache.NewSessionRepository(cache.NewMemory())})

				mock.Ctx.Request.Header.SetCookie(session.SessionCookieName("authelia_session"), newTestSessionCookie("a-session-which-cannot-be-retrieved"))
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyFirstFactor,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertLastLogMessage(t, "Error occurred attempting to lookup user session during an administrator elevation check.", "error occurred getting session from backend: context deadline exceeded")
			},
		},
		{
			Name:   "ShouldForbidNonAdminAndClearElevation",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				mock.UserProviderMock.EXPECT().GetDetails(john).Return(&authentication.UserDetails{Username: john, Groups: []string{"users"}}, nil)

				expectTestAdminElevationRevoke(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, nil)
				mock.AssertLastLogMessage(t, "A user who is not a member of the administrator group attempted to access an administrator elevated protected endpoint.", "")
			},
		},
		{
			Name:   "ShouldForbidNonAdminWithoutElevation",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
				})

				mock.UserProviderMock.EXPECT().GetDetails(john).Return(&authentication.UserDetails{Username: john}, nil)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, nil)
			},
		},
		{
			Name:   "ShouldForbidWhenProviderFails",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				mock.UserProviderMock.EXPECT().GetDetails(john).Return(nil, errors.New("backend unavailable"))

				expectTestAdminElevationRevoke(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, nil)
				mock.AssertLastLogMessage(t, "Error occurred loading the user details during an administrator elevation check.", "backend unavailable")
			},
		},
		{
			Name:   "ShouldForbidOneFactorAdmin",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				expectTestAdminDetails(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodySecondFactor,
		},
		{
			Name:   "ShouldPassElevatedAdminAtOneFactorWhenSecondFactorNotRequired",
			Config: newTestAdminElevatedSessionConfig(false, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)

				expectTestAdminElevationRecord(mock)
			},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       bodyNext,
		},
		{
			Name:   "ShouldForbidOneFactorAdminElevatedBeforeSecondFactorWasRequired",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodySecondFactor,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP))
			},
		},
		{
			Name:   "ShouldRequireAdminElevationAtOneFactorWhenSecondFactorNotRequired",
			Config: newTestAdminElevatedSessionConfig(false, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				expectTestAdminDetails(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyAdminElevation,
		},
		{
			Name:   "ShouldRequireAdminElevation",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
				})

				expectTestAdminDetails(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyAdminElevation,
		},
		{
			Name:   "ShouldForbidWhenReauthenticationRequired",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.FirstFactorAuthnTimestamp = mock.Clock.Now().Add(-time.Minute * 31).Unix()
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyReauthentication,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP))
			},
		},
		{
			Name:   "ShouldPassAgainOnceReauthenticated",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.FirstFactorAuthnTimestamp = mock.Clock.Now().Add(-time.Minute * 31).Unix()
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				mock.UserProviderMock.EXPECT().GetDetails(john).Return(&authentication.UserDetails{Username: john, Groups: []string{testAdminGroup}}, nil).Times(2)

				expectTestAdminElevationRecord(mock)

				middlewares.RequireAdminElevated(NilHandler)(mock.Ctx)

				require.Equal(t, fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
				require.Equal(t, bodyReauthentication, string(mock.Ctx.Response.Body()))

				mock.Ctx.Response.Reset()

				setTestAdminSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorReauthenticate(mock.Clock.Now())
				})
			},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       bodyNext,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP))
			},
		},
		{
			Name:   "ShouldCheckReauthenticationBeforeSecondFactor",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now().Add(-time.Minute*31), false)
				})

				expectTestAdminDetails(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyReauthentication,
		},
		{
			Name:   "ShouldCheckReauthenticationBeforeElevation",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.FirstFactorAuthnTimestamp = mock.Clock.Now().Add(-time.Minute * 31).Unix()
				})

				expectTestAdminDetails(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyReauthentication,
		},
		{
			Name:   "ShouldForbidWhenUserInfoLookupFails",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationSecondFactor),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{}, errors.New("storage unavailable"))
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyReauthentication,
		},
		{
			Name:   "ShouldPassWhenSecondFactorReauthenticationIsFresh",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationSecondFactor),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasTOTP: true}, nil)

				expectTestAdminElevationRecord(mock)
			},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       bodyNext,
		},
		{
			Name:   "ShouldTreatEmptyModeAsPassword",
			Config: newTestAdminElevatedSessionConfig(true, ""),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.FirstFactorAuthnTimestamp = mock.Clock.Now().Add(-time.Minute * 31).Unix()
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyReauthentication,
		},
		{
			Name:   "ShouldUseAdministrationReauthenticationSettingsNotIdentityValidation",
			Config: newTestAdminElevatedSessionConfig(false, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession = schema.IdentityValidationElevatedSession{
					CodeLifespan:        time.Minute,
					ElevationLifespan:   time.Minute,
					Characters:          6,
					RequireSecondFactor: true,
					SkipSecondFactor:    false,
				}

				setTestAdminSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now().Add(-time.Minute*10), false)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)

				expectTestAdminElevationRecord(mock)
			},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       bodyNext,
		},
		{
			Name:   "ShouldNotAcceptUserElevation",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.User = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyAdminElevation,
		},
		{
			Name:   "ShouldRequireAdminElevationAtTwoFactorWhenSkipSecondFactor",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.SkipSecondFactor = true

				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
				})

				expectTestAdminDetails(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyAdminElevation,
		},
		{
			Name:   "ShouldRejectExpiredAndClear",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, -time.Second, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)

				expectTestAdminElevationRevoke(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyAdminElevation,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, nil)
				mock.AssertLastLogMessage(t, "The administrator session elevation was expired. It will be destroyed and the users access will be forbidden.", "")
			},
		},
		{
			Name:   "ShouldRejectRemoteIPChangeAndClear",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, "127.0.0.2")
				})

				expectTestAdminDetails(mock)

				expectTestAdminElevationRevoke(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyAdminElevation,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, nil)
				mock.AssertLastLogMessage(t, "The administrator session elevation did not have a matching IP. It will be destroyed and the users access will be forbidden.", "")
			},
		},
		{
			Name:   "ShouldRejectExpiredAndClearWhenRevokeFails",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, -time.Second, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)

				mock.StorageMock.EXPECT().RevokeOneTimeCodeByID(mock.Ctx, 1, model.NewIP(net.ParseIP(testAdminElevationIP))).Return(errors.New("storage unavailable"))
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyAdminElevation,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, nil)
				mock.AssertLastLogMessage(t, "Error occurred trying to revoke the administrator session elevation.", "error revoking the administrator session elevation record: storage unavailable")
			},
		},
		{
			Name:   "ShouldRejectExpiredWhenSessionSaveFails",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				repository := &failingSaveSessionRepository{Repository: cache.NewSessionRepository(cache.NewMemory())}

				setTestSessionRepository(t, mock, repository)

				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, -time.Second, testAdminElevationIP)
				})

				repository.err = errors.New("save failed")

				expectTestAdminDetails(mock)

				expectTestAdminElevationRevoke(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyAdminElevation,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertLastLogMessage(t, "Error occurred trying to save the user session after destroying the administrator session elevation.", "error occurred saving session authz index: save failed")
			},
		},
		{
			Name:   "ShouldForbidWhenElevationRecordRevoked",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)

				mock.StorageMock.EXPECT().LoadOneTimeCodeByID(mock.Ctx, 1).Return(&model.OneTimeCode{
					ID:         1,
					Username:   john,
					Intent:     model.OTCIntentAdminSessionElevation,
					ConsumedAt: sql.NullTime{Valid: true, Time: time.Unix(1700000000, 0)},
					RevokedAt:  sql.NullTime{Valid: true, Time: time.Unix(1700000100, 0)},
				}, nil)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyAdminElevation,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, nil)
				mock.AssertLastLogMessage(t, "The administrator session elevation was revoked or is otherwise no longer valid. It will be destroyed and the users access will be forbidden.", "")
			},
		},
		{
			Name:   "ShouldForbidWhenElevationRecordMissing",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)

				mock.StorageMock.EXPECT().LoadOneTimeCodeByID(mock.Ctx, 1).Return(nil, nil)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyAdminElevation,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, nil)
				mock.AssertLastLogMessage(t, "The administrator session elevation was revoked or is otherwise no longer valid. It will be destroyed and the users access will be forbidden.", "")
			},
		},
		{
			Name:   "ShouldForbidWhenElevationRecordBelongsToAnotherUser",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)

				mock.StorageMock.EXPECT().LoadOneTimeCodeByID(mock.Ctx, 1).Return(newTestAdminElevationRecord("harry"), nil)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyAdminElevation,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, nil)
				mock.AssertLastLogMessage(t, "The administrator session elevation was revoked or is otherwise no longer valid. It will be destroyed and the users access will be forbidden.", "")
			},
		},
		{
			Name:   "ShouldForbidWhenElevationRecordHasAnotherIntent",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)

				mock.StorageMock.EXPECT().LoadOneTimeCodeByID(mock.Ctx, 1).Return(&model.OneTimeCode{
					ID:         1,
					Username:   john,
					Intent:     model.OTCIntentUserSessionElevation,
					ConsumedAt: sql.NullTime{Valid: true, Time: time.Unix(1700000000, 0)},
				}, nil)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyAdminElevation,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, nil)
				mock.AssertLastLogMessage(t, "The administrator session elevation was revoked or is otherwise no longer valid. It will be destroyed and the users access will be forbidden.", "")
			},
		},
		{
			Name:   "ShouldForbidWhenElevationRecordNotConsumed",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)

				mock.StorageMock.EXPECT().LoadOneTimeCodeByID(mock.Ctx, 1).Return(&model.OneTimeCode{
					ID:       1,
					Username: john,
					Intent:   model.OTCIntentAdminSessionElevation,
				}, nil)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyAdminElevation,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, nil)
				mock.AssertLastLogMessage(t, "The administrator session elevation was revoked or is otherwise no longer valid. It will be destroyed and the users access will be forbidden.", "")
			},
		},
		{
			Name:   "ShouldForbidWhenElevationRecordLookupFails",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)

				mock.StorageMock.EXPECT().LoadOneTimeCodeByID(mock.Ctx, 1).Return(nil, errors.New("storage unavailable"))
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyAdminElevation,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP))
				mock.AssertLastLogMessage(t, "Error occurred loading the administrator session elevation record. The users access will be forbidden.", "storage unavailable")
			},
		},
		{
			Name:   "ShouldUseUncachedDetails",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				mock.UserProviderMock.EXPECT().GetDetailsCached(gomock.Any()).Times(0)

				expectTestAdminDetails(mock)

				expectTestAdminElevationRecord(mock)
			},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       bodyNext,
		},
		{
			Name:   "ShouldForbidAdminRemovedFromGroupAfterElevation",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					setTestTwoFactor(mock, us)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				gomock.InOrder(
					mock.UserProviderMock.EXPECT().GetDetails(john).Return(&authentication.UserDetails{Username: john, Groups: []string{testAdminGroup}}, nil),
					mock.UserProviderMock.EXPECT().GetDetails(john).Return(&authentication.UserDetails{Username: john, Groups: []string{"users"}}, nil),
				)

				expectTestAdminElevationRecord(mock)

				expectTestAdminElevationRevoke(mock)
			},
			Prior:          true,
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodyForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, nil)
			},
		},
		{
			Name:   "ShouldTreatPasskeyAsTwoFactorOnlyWhenEnabled",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.WebAuthn.EnablePasskey2FA = true

				setTestAdminSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPasskey(mock.Clock.Now(), false, true, true, true)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)

				expectTestAdminElevationRecord(mock)
			},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       bodyNext,
		},
		{
			Name:   "ShouldNotTreatPasskeyAsTwoFactorWhenNotEnabled",
			Config: newTestAdminElevatedSessionConfig(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.WebAuthn.EnablePasskey2FA = false

				setTestAdminSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPasskey(mock.Clock.Now(), false, true, true, true)
					us.Elevations.Admin = newTestAdminElevation(mock, time.Minute*10, testAdminElevationIP)
				})

				expectTestAdminDetails(mock)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       bodySecondFactor,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.Administration.AdminGroup = testAdminGroup
			mock.Ctx.Configuration.Administration.ElevatedSession = tc.Config
			mock.Ctx.Providers.Clock = &mock.Clock
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedFor, testAdminElevationIP)

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			if tc.Prior {
				middlewares.RequireAdminElevated(NilHandler)(mock.Ctx)

				require.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				require.Equal(t, bodyNext, string(mock.Ctx.Response.Body()))

				mock.Ctx.Response.Reset()
			}

			middlewares.RequireAdminElevated(NilHandler)(mock.Ctx)

			assert.Equal(t, tc.ExpectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Expected, string(mock.Ctx.Response.Body()))

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestRequireAdminUser(t *testing.T) {
	testCases := []struct {
		Name           string
		Setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		ExpectedStatus int
		Expected       string
		Assert         func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldPassAdmin",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				expectTestAdminDetails(mock)
			},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       "Example Nil",
		},
		{
			Name: "ShouldForbidNonAdmin",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				mock.UserProviderMock.EXPECT().GetDetails(john).Return(&authentication.UserDetails{Username: john, Groups: []string{"users"}}, nil)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       "403 Forbidden",
		},
		{
			Name: "ShouldForbidWhenProviderFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				mock.UserProviderMock.EXPECT().GetDetails(john).Return(nil, errors.New("backend unavailable"))
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       "403 Forbidden",
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertLastLogMessage(t, "Error occurred loading the user details while checking the administrator group membership.", "backend unavailable")
			},
		},
		{
			Name:           "ShouldForbidAnonymous",
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       "403 Forbidden",
		},
		{
			Name: "ShouldForbidWhenSessionLookupFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestSessionRepository(t, mock, &failingSessionRepository{Repository: cache.NewSessionRepository(cache.NewMemory())})

				mock.Ctx.Request.Header.SetCookie(session.SessionCookieName("authelia_session"), newTestSessionCookie("a-session-which-cannot-be-retrieved"))
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       "403 Forbidden",
		},
		{
			Name: "ShouldUseUncachedDetails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				mock.UserProviderMock.EXPECT().GetDetailsCached(gomock.Any()).Times(0)

				expectTestAdminDetails(mock)
			},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       "Example Nil",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.Administration.AdminGroup = testAdminGroup
			mock.Ctx.Providers.Clock = &mock.Clock

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			middlewares.RequireAdminUser(NilHandler)(mock.Ctx)

			assert.Equal(t, tc.ExpectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Expected, string(mock.Ctx.Response.Body()))

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestRequire1FA(t *testing.T) {
	testCases := []struct {
		Name           string
		Setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		ExpectedStatus int
		Expected       string
	}{
		{
			Name:           "ShouldForbidAnonymous",
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       "403 Forbidden",
		},
		{
			Name: "ShouldPassOneFactor",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})
			},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       "Example Nil",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Providers.Clock = &mock.Clock

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			middlewares.Require1FA(NilHandler)(mock.Ctx)

			assert.Equal(t, tc.ExpectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Expected, string(mock.Ctx.Response.Body()))
		})
	}
}

func NilHandler(ctx *middlewares.AutheliaCtx) {
	ctx.SetContentTypeTextPlain()
	ctx.Response.SetBodyString("Example Nil")
}

const (
	testAdminGroup       = "admins"
	testAdminElevationIP = "127.0.0.1"
)

func newTestAdminElevatedSessionConfig(requireSecondFactor bool, mode string) schema.AdministrationElevatedSession {
	return schema.AdministrationElevatedSession{
		CodeLifespan:             time.Minute * 5,
		ElevationLifespan:        time.Minute * 30,
		Characters:               8,
		RequireSecondFactor:      requireSecondFactor,
		RequireReauthentication:  mode,
		ReauthenticationLifespan: time.Minute * 30,
	}
}

func newTestAdminElevation(mock *mocks.MockAutheliaCtx, expires time.Duration, ip string) *session.Elevation {
	return &session.Elevation{ID: 1, Expires: mock.Clock.Now().Add(expires), RemoteIP: net.ParseIP(ip)}
}

func setTestTwoFactor(mock *mocks.MockAutheliaCtx, us *session.UserSession) {
	us.SetOneFactorPassword(mock.Clock.Now(), false)
	us.SetTwoFactorTOTP(mock.Clock.Now())
}

func setTestAdminSession(t *testing.T, mock *mocks.MockAutheliaCtx, update func(us *session.UserSession)) {
	t.Helper()

	us, err := mock.Ctx.GetSession()
	require.NoError(t, err)

	us.Username = john

	update(&us)

	require.NoError(t, mock.Ctx.SaveSession(&us))
}

func setTestSessionRepository(t *testing.T, mock *mocks.MockAutheliaCtx, repository session.Repository) {
	t.Helper()

	provider, err := session.NewProvider(&mock.Ctx.Configuration, mocks.NewTestSessionHMACKeys(), mock.Ctx.Providers.Clock, mock.Ctx.Providers.Random, repository)
	require.NoError(t, err)

	mock.Ctx.Providers.Session = provider
}

func expectTestAdminElevationRecord(mock *mocks.MockAutheliaCtx) {
	mock.StorageMock.EXPECT().LoadOneTimeCodeByID(mock.Ctx, 1).Return(newTestAdminElevationRecord(john), nil)
}

func expectTestAdminElevationRevoke(mock *mocks.MockAutheliaCtx) {
	mock.StorageMock.EXPECT().RevokeOneTimeCodeByID(mock.Ctx, 1, model.NewIP(net.ParseIP(testAdminElevationIP))).Return(nil)
}

func newTestAdminElevationRecord(username string) *model.OneTimeCode {
	return &model.OneTimeCode{
		ID:         1,
		Username:   username,
		Intent:     model.OTCIntentAdminSessionElevation,
		ConsumedAt: sql.NullTime{Valid: true, Time: time.Unix(1700000000, 0)},
	}
}

func expectTestAdminDetails(mock *mocks.MockAutheliaCtx) {
	mock.UserProviderMock.EXPECT().GetDetails(john).Return(&authentication.UserDetails{Username: john, Groups: []string{testAdminGroup}}, nil)
}

func assertTestAdminElevation(t *testing.T, mock *mocks.MockAutheliaCtx, expected *session.Elevation) {
	t.Helper()

	us, err := mock.Ctx.GetSession()
	require.NoError(t, err)

	assert.Equal(t, expected, us.Elevations.Admin)
}

type failingSaveSessionRepository struct {
	session.Repository

	err error
}

func (r *failingSaveSessionRepository) Save(ctx context.Context, issuer, id, pid, username string, expiration time.Duration, data []byte) (err error) {
	if r.err != nil {
		return r.err
	}

	return r.Repository.Save(ctx, issuer, id, pid, username, expiration, data)
}

func TestRequireElevatedOrPasswordChangeRequired(t *testing.T) {
	testCases := []struct {
		name     string
		setup    func(s *session.UserSession)
		expected bool
	}{
		{
			"ShouldAdmitASessionHeldPendingAPasswordChange",
			func(s *session.UserSession) {
				s.SetPasswordChangeRequired(time.Unix(1700000000, 0), "john")
			},
			true,
		},
		{
			"ShouldRefuseAnAnonymousSession",
			func(s *session.UserSession) {},
			false,
		},
		{
			"ShouldRefuseAnUnelevatedOneFactorSession",
			func(s *session.UserSession) {
				s.Username = "john"
				s.AuthenticationMethodRefs.UsernameAndPassword = true
				s.AuthenticationMethodRefs.KnowledgeBasedAuthentication = true
			},
			false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			tc.setup(&userSession)
			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			var reached bool

			middlewares.RequireElevatedOrPasswordChangeRequired(func(ctx *middlewares.AutheliaCtx) { reached = true })(mock.Ctx)

			assert.Equal(t, tc.expected, reached)
		})
	}
}
