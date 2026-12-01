// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"database/sql"
	"encoding/base64"
	"fmt"
	"net"
	"net/mail"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/templates"
)

func TestUserSessionElevationGET(t *testing.T) {
	testCases := []struct {
		name           string
		setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		expected       string
		expectedStatus int
		expectedf      func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			"ShouldHandleOneFactorFederatedIdentity",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.FederatedIdentity = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			`{"status":"OK","data":{"require_second_factor":false,"skip_second_factor":false,"can_skip_second_factor":false,"require_second_factor_sessions":true,"factor_knowledge":true,"elevated":false,"expires":0}}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldNotRequireADisabledSecondFactorMethodToEndSessions",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.TOTP.Disable = true

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			`{"status":"OK","data":{"require_second_factor":false,"skip_second_factor":false,"can_skip_second_factor":false,"require_second_factor_sessions":false,"factor_knowledge":true,"elevated":false,"expires":0}}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleOneFactor",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{
					DisplayName: testDisplayName,
					Method:      "totp",
					HasTOTP:     true,
					HasWebAuthn: true,
					HasDuo:      true,
				}, nil)
			},
			`{"status":"OK","data":{"require_second_factor":false,"skip_second_factor":false,"can_skip_second_factor":false,"require_second_factor_sessions":true,"factor_knowledge":true,"elevated":false,"expires":0}}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleOneFactorRequireSecondFactor",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.RequireSecondFactor = true

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{
					DisplayName: testDisplayName,
					Method:      "totp",
					HasTOTP:     true,
					HasWebAuthn: true,
					HasDuo:      true,
				}, nil)
			},
			`{"status":"OK","data":{"require_second_factor":true,"skip_second_factor":false,"can_skip_second_factor":false,"require_second_factor_sessions":true,"factor_knowledge":true,"elevated":false,"expires":0}}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleOneFactorRequireSecondFactorWithoutSecondFactor",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.RequireSecondFactor = true

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{
					DisplayName: testDisplayName,
					Method:      "totp",
					HasTOTP:     false,
					HasWebAuthn: false,
					HasDuo:      false,
				}, nil)
			},
			`{"status":"OK","data":{"require_second_factor":false,"skip_second_factor":false,"can_skip_second_factor":false,"require_second_factor_sessions":false,"factor_knowledge":true,"elevated":false,"expires":0}}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleOneFactorRequireSecondFactorMobileAppOnly",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.RequireSecondFactor = true

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{
					DisplayName:  testDisplayName,
					Method:       "mobile_app",
					HasMobileApp: true,
				}, nil)
			},
			`{"status":"OK","data":{"require_second_factor":true,"skip_second_factor":false,"can_skip_second_factor":false,"require_second_factor_sessions":true,"factor_knowledge":true,"elevated":false,"expires":0}}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleOneFactorRequireSecondFactorMobileAppOnlySignInDisabled",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.RequireSecondFactor = true
				mock.Ctx.Configuration.MobileCredential.DisableSignIn = true

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{
					DisplayName:  testDisplayName,
					Method:       "mobile_app",
					HasMobileApp: true,
				}, nil)
			},
			`{"status":"OK","data":{"require_second_factor":false,"skip_second_factor":false,"can_skip_second_factor":false,"require_second_factor_sessions":false,"factor_knowledge":true,"elevated":false,"expires":0}}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleOneFactorSkipSecondFactorMobileAppOnly",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.SkipSecondFactor = true

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{
					DisplayName:  testDisplayName,
					Method:       "mobile_app",
					HasMobileApp: true,
				}, nil)
			},
			`{"status":"OK","data":{"require_second_factor":false,"skip_second_factor":false,"can_skip_second_factor":true,"require_second_factor_sessions":true,"factor_knowledge":true,"elevated":false,"expires":0}}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleOneFactorSkipSecondFactor",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.SkipSecondFactor = true

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{
					DisplayName: testDisplayName,
					Method:      "totp",
					HasTOTP:     true,
					HasWebAuthn: true,
					HasDuo:      true,
				}, nil)
			},
			`{"status":"OK","data":{"require_second_factor":false,"skip_second_factor":false,"can_skip_second_factor":true,"require_second_factor_sessions":true,"factor_knowledge":true,"elevated":false,"expires":0}}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleTwoFactor",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true
				us.AuthenticationMethodRefs.WebAuthn = true

				require.NoError(t, mock.Ctx.SaveSession(&us))
			},
			`{"status":"OK","data":{"require_second_factor":false,"skip_second_factor":false,"can_skip_second_factor":false,"require_second_factor_sessions":false,"factor_knowledge":false,"elevated":false,"expires":0}}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleTwoFactorSkip",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.SkipSecondFactor = true

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true
				us.AuthenticationMethodRefs.WebAuthn = true

				require.NoError(t, mock.Ctx.SaveSession(&us))
			},
			`{"status":"OK","data":{"require_second_factor":false,"skip_second_factor":true,"can_skip_second_factor":false,"require_second_factor_sessions":false,"factor_knowledge":false,"elevated":false,"expires":0}}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleAnonymous",
			nil,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred retrieving user session elevation state", "user is anonymous")
			},
		},
		{
			"ShouldHandleBadSessionDomain",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred retrieving user session elevation state: error occurred retrieving the user session data", "unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")
			},
		},
		{
			"ShouldHandleElevated",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.SkipSecondFactor = true

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true
				us.AuthenticationMethodRefs.WebAuthn = true
				us.Elevations.User = &session.Elevation{
					ID:       1,
					RemoteIP: mock.Ctx.RemoteIP(),
					Expires:  mock.Clock.Now().Add(10 * time.Minute),
				}

				require.NoError(t, mock.Ctx.SaveSession(&us))
			},
			`{"status":"OK","data":{"require_second_factor":false,"skip_second_factor":true,"can_skip_second_factor":false,"require_second_factor_sessions":false,"factor_knowledge":false,"elevated":true,"expires":600}}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleElevatedCanSkip",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true
				us.AuthenticationMethodRefs.WebAuthn = true
				us.Elevations.User = &session.Elevation{
					ID:       1,
					RemoteIP: mock.Ctx.RemoteIP(),
					Expires:  mock.Clock.Now().Add(10 * time.Minute),
				}

				require.NoError(t, mock.Ctx.SaveSession(&us))
			},
			`{"status":"OK","data":{"require_second_factor":false,"skip_second_factor":false,"can_skip_second_factor":false,"require_second_factor_sessions":false,"factor_knowledge":false,"elevated":true,"expires":600}}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleElevationBadIP",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true
				us.AuthenticationMethodRefs.WebAuthn = true
				us.Elevations.User = &session.Elevation{
					ID:       1,
					RemoteIP: net.ParseIP("1.1.1.1"),
					Expires:  mock.Clock.Now().Add(10 * time.Minute),
				}

				require.NoError(t, mock.Ctx.SaveSession(&us))
			},
			`{"status":"OK","data":{"require_second_factor":false,"skip_second_factor":false,"can_skip_second_factor":false,"require_second_factor_sessions":false,"factor_knowledge":false,"elevated":false,"expires":0}}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				assert.Nil(t, us.Elevations.User)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "The user session elevation was created from a different remote IP so it has been destroyed", "")
			},
		},
		{
			"ShouldHandleElevationBadIPWhenRemoteIPCheckDisabled",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.DisableRemoteIPCheck = true

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true
				us.AuthenticationMethodRefs.WebAuthn = true
				us.Elevations.User = &session.Elevation{
					ID:       1,
					RemoteIP: net.ParseIP("2001:db8::1"),
					Expires:  mock.Clock.Now().Add(10 * time.Minute),
				}

				require.NoError(t, mock.Ctx.SaveSession(&us))
			},
			`{"status":"OK","data":{"require_second_factor":false,"skip_second_factor":false,"can_skip_second_factor":false,"require_second_factor_sessions":false,"factor_knowledge":false,"elevated":true,"expires":600}}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				require.NotNil(t, us.Elevations.User)
				assert.Equal(t, net.ParseIP("2001:db8::1"), us.Elevations.User.RemoteIP)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "The user session elevation was created from a different remote IP but the remote IP check is disabled so it has been ignored", "")
				assert.Equal(t, logrus.WarnLevel, mock.Hook.LastEntry().Level)
			},
		},
		{
			"ShouldHandleElevationExpired",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true
				us.AuthenticationMethodRefs.WebAuthn = true
				us.Elevations.User = &session.Elevation{
					ID:       1,
					RemoteIP: mock.Ctx.RemoteIP(),
					Expires:  mock.Clock.Now().Add(-time.Minute),
				}

				require.NoError(t, mock.Ctx.SaveSession(&us))
			},
			`{"status":"OK","data":{"require_second_factor":false,"skip_second_factor":false,"can_skip_second_factor":false,"require_second_factor_sessions":false,"factor_knowledge":false,"elevated":false,"expires":-60}}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				assert.Nil(t, us.Elevations.User)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Providers.Clock = &mock.Clock

			if tc.setup != nil {
				tc.setup(t, mock)
			}

			UserSessionElevationGET(mock.Ctx)

			assert.Equal(t, tc.expectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))

			if tc.expectedf != nil {
				tc.expectedf(t, mock)
			}
		})
	}
}

func TestUserSessionElevationPOST(t *testing.T) {
	testCases := []struct {
		name           string
		setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		expected       string
		expectedStatus int
		expectedf      func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			"ShouldHandleOneFactor",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				gomock.InOrder(
					mock.RandomMock.EXPECT().
						Read(gomock.Any()).
						SetArg(0, []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x22, 0x09, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15}).
						Return(16, nil),
					mock.RandomMock.EXPECT().
						BytesCustomErr(10, []byte(random.CharSetUnambiguousUpper)).
						Return([]byte("ABC123ABC1"), nil),
					mock.UserProviderMock.EXPECT().
						GetDetails(gomock.Eq(testUsername)).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.StorageMock.EXPECT().
						SaveOneTimeCode(mock.Ctx, model.OneTimeCode{
							PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
							IssuedAt:  mock.Clock.Now(),
							IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
							ExpiresAt: mock.Clock.Now().Add(time.Minute),
							Username:  testUsername,
							Intent:    model.OTCIntentUserSessionElevation,
							Code:      []byte("ABC123ABC1"),
						}).
						Return("abc123", nil),
					mock.NotifierMock.EXPECT().Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: "john@example.com"}, "Confirm your identity", gomock.Any(), templates.EmailIdentityVerificationOTCValues{
						Title:              "Confirm your identity",
						RevocationLinkURL:  "https://login.example.com:8080/revoke/one-time-code?id=AQIDBAUGRyKJEBESExQVAA",
						RevocationLinkText: "Revoke",
						DisplayName:        testDisplayName,
						Domain:             "example.com",
						RemoteIP:           "0.0.0.0",
						OneTimeCode:        "ABC123ABC1",
					}).
						Return(nil),
				)
			},
			`{"status":"OK","data":{"delete_id":"AQIDBAUGRyKJEBESExQVAA"}}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleOneFactorFailUserDetails",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				gomock.InOrder(
					mock.RandomMock.EXPECT().
						Read(gomock.Any()).
						SetArg(0, []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x22, 0x09, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15}).
						Return(16, nil),
					mock.RandomMock.EXPECT().
						BytesCustomErr(10, []byte(random.CharSetUnambiguousUpper)).
						Return([]byte("ABC123ABC1"), nil),
					mock.UserProviderMock.EXPECT().
						GetDetails(gomock.Eq(testUsername)).
						Return(nil, fmt.Errorf("failed to lookup user")),
				)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating user session elevation One-Time Code challenge for user 'john': error occurred retrieving the user details", "failed to lookup user")
			},
		},
		{
			"ShouldHandleOneFactorFailNoEmailAddress",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				gomock.InOrder(
					mock.RandomMock.EXPECT().
						Read(gomock.Any()).
						SetArg(0, []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x22, 0x09, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15}).
						Return(16, nil),
					mock.RandomMock.EXPECT().
						BytesCustomErr(10, []byte(random.CharSetUnambiguousUpper)).
						Return([]byte("ABC123ABC1"), nil),
					mock.UserProviderMock.EXPECT().
						GetDetails(gomock.Eq(testUsername)).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName}, nil),
				)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating user session elevation One-Time Code challenge for user 'john': error occurred retrieving the user details", "no email address was found for user")
			},
		},
		{
			"ShouldHandleOneFactorFailEmail",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				gomock.InOrder(
					mock.RandomMock.EXPECT().
						Read(gomock.Any()).
						SetArg(0, []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x22, 0x09, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15}).
						Return(16, nil),
					mock.RandomMock.EXPECT().
						BytesCustomErr(10, []byte(random.CharSetUnambiguousUpper)).
						Return([]byte("ABC123ABC1"), nil),
					mock.UserProviderMock.EXPECT().
						GetDetails(gomock.Eq(testUsername)).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.StorageMock.EXPECT().
						SaveOneTimeCode(mock.Ctx, model.OneTimeCode{
							PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
							IssuedAt:  mock.Clock.Now(),
							IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
							ExpiresAt: mock.Clock.Now().Add(time.Minute),
							Username:  testUsername,
							Intent:    model.OTCIntentUserSessionElevation,
							Code:      []byte("ABC123ABC1"),
						}).
						Return("abc123", nil),
					mock.NotifierMock.EXPECT().Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: "john@example.com"}, "Confirm your identity", gomock.Any(), templates.EmailIdentityVerificationOTCValues{
						Title:              "Confirm your identity",
						RevocationLinkURL:  "https://login.example.com:8080/revoke/one-time-code?id=AQIDBAUGRyKJEBESExQVAA",
						RevocationLinkText: "Revoke",
						DisplayName:        testDisplayName,
						Domain:             "example.com",
						RemoteIP:           "0.0.0.0",
						OneTimeCode:        "ABC123ABC1",
					}).
						Return(fmt.Errorf("rejected")),
				)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating user session elevation One-Time Code challenge for user 'john': error occurred sending the user the notification", "rejected")
			},
		},
		{
			"ShouldHandleOneFactorFailInsert",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				gomock.InOrder(
					mock.RandomMock.EXPECT().
						Read(gomock.Any()).
						SetArg(0, []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x22, 0x09, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15}).
						Return(16, nil),
					mock.RandomMock.EXPECT().
						BytesCustomErr(10, []byte(random.CharSetUnambiguousUpper)).
						Return([]byte("ABC123ABC1"), nil),
					mock.UserProviderMock.EXPECT().
						GetDetails(gomock.Eq(testUsername)).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.StorageMock.EXPECT().
						SaveOneTimeCode(mock.Ctx, model.OneTimeCode{
							PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
							IssuedAt:  mock.Clock.Now(),
							IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
							ExpiresAt: mock.Clock.Now().Add(time.Minute),
							Username:  testUsername,
							Intent:    model.OTCIntentUserSessionElevation,
							Code:      []byte("ABC123ABC1"),
						}).
						Return("", fmt.Errorf("failed to insert")),
				)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating user session elevation One-Time Code challenge for user 'john': error occurred saving the challenge to the storage backend", "failed to insert")
			},
		},
		{
			"ShouldHandleOneFactorFailGenerateOTC",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				gomock.InOrder(
					mock.RandomMock.EXPECT().
						Read(gomock.Any()).
						SetArg(0, []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x22, 0x09, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15}).
						Return(16, nil),
					mock.RandomMock.EXPECT().
						BytesCustomErr(10, []byte(random.CharSetUnambiguousUpper)).
						Return(nil, fmt.Errorf("deadlock")),
				)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating user session elevation One-Time Code challenge for user 'john': error occurred generating the challenge", "failed to generate random bytes: deadlock")
			},
		},
		{
			"ShouldHandleOneFactorFailGenerateUUID",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				gomock.InOrder(
					mock.RandomMock.EXPECT().
						Read(gomock.Any()).
						Return(0, fmt.Errorf("random unavailable")),
				)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating user session elevation One-Time Code challenge for user 'john': error occurred generating the challenge", "failed to generate public id: random unavailable")
			},
		},
		{
			"ShouldHandleAnonymous",
			nil,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating user session elevation One-Time Code challenge", "user is anonymous")
			},
		},
		{
			"ShouldHandleGetSessionError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating user session elevation One-Time Code challenge: error occurred retrieving the user session data", "unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")
			},
		},
		{
			"ShouldHandleIssuerError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername
				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				mock.Ctx.Request.Header.Del(fasthttp.HeaderXForwardedHost)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred determining issuer", "missing required X-Forwarded-Host header")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.IdentityValidation.ElevatedSession.Characters = 10
			mock.Ctx.Configuration.IdentityValidation.ElevatedSession.ElevationLifespan = time.Minute
			mock.Ctx.Configuration.IdentityValidation.ElevatedSession.CodeLifespan = time.Minute

			mock.Ctx.Providers.Clock = &mock.Clock
			mock.Ctx.Providers.Random = mock.RandomMock

			if tc.setup != nil {
				tc.setup(t, mock)
			}

			UserSessionElevationPOST(mock.Ctx)

			assert.Equal(t, tc.expectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))

			if tc.expectedf != nil {
				tc.expectedf(t, mock)
			}
		})
	}
}

func TestUserSessionElevationPUT(t *testing.T) {
	testCases := []struct {
		name           string
		setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		have           string
		expected       string
		expectedStatus int
		expectedf      func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			"ShouldHandleValidCode",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:        1,
					PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:  mock.Clock.Now(),
					IssuedIP:  model.NewIP(mock.Ctx.RemoteIP()),
					ExpiresAt: mock.Clock.Now().Add(time.Minute),
					Username:  testUsername,
					Intent:    model.OTCIntentUserSessionElevation,
					Code:      []byte("ABC123ABC1"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentUserSessionElevation, "ABC123ABC1").
						Return(code, nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername}, nil),
					mock.StorageMock.
						EXPECT().
						ConsumeOneTimeCode(mock.Ctx, code).
						Return(nil),
				)
			},
			`{"otc":"ABC123ABC1"}`,
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleValidCodeWithWhiteSpace",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:        1,
					PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:  mock.Clock.Now(),
					IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
					ExpiresAt: mock.Clock.Now().Add(time.Minute),
					Username:  testUsername,
					Intent:    model.OTCIntentUserSessionElevation,
					Code:      []byte("ABC123ABC1"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentUserSessionElevation, "ABC123ABC1").
						Return(code, nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername}, nil),
					mock.StorageMock.
						EXPECT().
						ConsumeOneTimeCode(mock.Ctx, code).
						Return(nil),
				)
			},
			`{"otc":"ABC123ABC1   "}`,
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleAnonymous",
			nil,
			`{"otc":"ABC123ABC1"}`,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating user session elevation One-Time Code challenge", "user is anonymous")
			},
		},
		{
			"ShouldHandleGetSessionError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")
			},
			`{"otc":"ABC123ABC1"}`,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating user session elevation One-Time Code challenge: error occurred retrieving the user session data", "unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")
			},
		},
		{
			"ShouldHandleInvalidCode",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:        1,
					PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:  mock.Clock.Now(),
					IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
					ExpiresAt: mock.Clock.Now().Add(time.Minute),
					Username:  testUsername,
					Intent:    model.OTCIntentUserSessionElevation,
					Code:      []byte("WRONG"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentUserSessionElevation, "ABC123ABC1").
						Return(code, nil),
				)
			},
			`{"otc":"ABC123ABC1"}`,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating user session elevation One-Time Code challenge for user 'john'", "the code does not match the code stored in the challenge")
			},
		},
		{
			"ShouldHandleBadJSON",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))
			},
			`{"otc":ABC123ABC1"}`,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusBadRequest,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating user session elevation One-Time Code challenge for user 'john': error parsing the request body", "unable to parse body: jsontext: invalid character 'A' at start of value within \"/otc\" after offset 7")
			},
		},
		{
			"ShouldHandleLongCodes",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))
			},
			`{"otc":"ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1ABC123ABC1"}`,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusBadRequest,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating user session elevation One-Time Code challenge for user 'john': expected maximum code length is 20 but the user provided code was 360 characters in length", "")
			},
		},
		{
			"ShouldHandleConsumeError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:        1,
					PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:  mock.Clock.Now(),
					IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
					ExpiresAt: mock.Clock.Now().Add(time.Minute),
					Username:  testUsername,
					Intent:    model.OTCIntentUserSessionElevation,
					Code:      []byte("ABC123ABC1"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentUserSessionElevation, "ABC123ABC1").
						Return(code, nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername}, nil),
					mock.StorageMock.
						EXPECT().
						ConsumeOneTimeCode(mock.Ctx, code).
						Return(fmt.Errorf("failed to consume")),
				)
			},
			`{"otc":"ABC123ABC1"}`,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating user session elevation One-Time Code challenge for user 'john': error occurred saving the consumption of the code to storage", "failed to consume")
			},
		},
		{
			"ShouldHandleAlreadyConsumedChallenge",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:         1,
					PublicID:   uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:   mock.Clock.Now(),
					IssuedIP:   model.NewIP(net.ParseIP("0.0.0.0")),
					ExpiresAt:  mock.Clock.Now().Add(time.Minute),
					Username:   testUsername,
					Intent:     model.OTCIntentUserSessionElevation,
					ConsumedAt: sql.NullTime{Valid: true, Time: mock.Clock.Now().Add(-time.Minute)},
					Code:       []byte("ABC123ABC1"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentUserSessionElevation, "ABC123ABC1").
						Return(code, nil),
				)
			},
			`{"otc":"ABC123ABC1"}`,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating user session elevation One-Time Code challenge for user 'john'", "the code challenge has already been consumed")
			},
		},
		{
			"ShouldHandleAlreadyRevokedChallenge",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:        1,
					PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:  mock.Clock.Now(),
					IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
					ExpiresAt: mock.Clock.Now().Add(time.Minute),
					Username:  testUsername,
					Intent:    model.OTCIntentUserSessionElevation,
					RevokedAt: sql.NullTime{Valid: true, Time: mock.Clock.Now().Add(-time.Minute)},
					Code:      []byte("ABC123ABC1"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentUserSessionElevation, "ABC123ABC1").
						Return(code, nil),
				)
			},
			`{"otc":"ABC123ABC1"}`,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating user session elevation One-Time Code challenge for user 'john'", "the code challenge has been revoked")
			},
		},
		{
			"ShouldHandleAlreadyExpiredChallenge",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:        1,
					PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:  mock.Clock.Now(),
					IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
					ExpiresAt: mock.Clock.Now().Add(-time.Minute),
					Username:  testUsername,
					Intent:    model.OTCIntentUserSessionElevation,
					Code:      []byte("ABC123ABC1"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentUserSessionElevation, "ABC123ABC1").
						Return(code, nil),
				)
			},
			`{"otc":"ABC123ABC1"}`,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating user session elevation One-Time Code challenge for user 'john'", "the code challenge has expired")
			},
		},
		{
			"ShouldHandleInvalidIntent",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:        1,
					PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:  mock.Clock.Now(),
					IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
					ExpiresAt: mock.Clock.Now().Add(time.Minute),
					Username:  testUsername,
					Intent:    "abc",
					Code:      []byte("ABC123ABC1"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentUserSessionElevation, "ABC123ABC1").
						Return(code, nil),
				)
			},
			`{"otc":"ABC123ABC1"}`,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating user session elevation One-Time Code challenge for user 'john'", "the code challenge has the 'abc' intent but the 'use' intent is required")
			},
		},
		{
			"ShouldRejectAdminIntentCode",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:        1,
					PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:  mock.Clock.Now(),
					IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
					ExpiresAt: mock.Clock.Now().Add(time.Minute),
					Username:  testUsername,
					Intent:    model.OTCIntentAdminSessionElevation,
					Code:      []byte("ABC123ABC1"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentUserSessionElevation, "ABC123ABC1").
						Return(code, nil),
				)
			},
			`{"otc":"ABC123ABC1"}`,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating user session elevation One-Time Code challenge for user 'john'", "the code challenge has the 'ase' intent but the 'use' intent is required")
			},
		},
		{
			"ShouldHandleNilChallenge",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentUserSessionElevation, "ABC123ABC1").
						Return(nil, nil),
				)
			},
			`{"otc":"ABC123ABC1"}`,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating user session elevation One-Time Code challenge for user 'john': error occurred retrieving the code challenge from the storage backend", "the code didn't match any recorded code challenges")
			},
		},
		{
			"ShouldHandleStorageError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentUserSessionElevation, "ABC123ABC1").
						Return(nil, fmt.Errorf("not found")),
				)
			},
			`{"otc":"ABC123ABC1"}`,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusForbidden,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating user session elevation One-Time Code challenge for user 'john': error occurred retrieving the code challenge from the storage backend", "not found")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.IdentityValidation.ElevatedSession.Characters = 10
			mock.Ctx.Configuration.IdentityValidation.ElevatedSession.ElevationLifespan = time.Minute
			mock.Ctx.Configuration.IdentityValidation.ElevatedSession.CodeLifespan = time.Minute

			mock.Ctx.Providers.Clock = &mock.Clock
			mock.Ctx.Providers.Random = mock.RandomMock

			if len(tc.have) != 0 {
				mock.Ctx.Request.SetBodyString(tc.have)
			}

			if tc.setup != nil {
				tc.setup(t, mock)
			}

			UserSessionElevationPUT(mock.Ctx)

			assert.Equal(t, tc.expectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))

			if tc.expectedf != nil {
				tc.expectedf(t, mock)
			}
		})
	}
}

func TestUserSessionElevationDELETE(t *testing.T) {
	id := uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500"))

	eid := base64.RawURLEncoding.EncodeToString(id[:])

	testCases := []struct {
		name           string
		setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		have           string
		expected       string
		expectedStatus int
		expectedf      func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			"ShouldHandleValidCode",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:        1,
					PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:  mock.Clock.Now(),
					IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
					ExpiresAt: mock.Clock.Now().Add(-time.Minute),
					Username:  testUsername,
					Intent:    model.OTCIntentUserSessionElevation,
					Code:      []byte("ABC123ABC1"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCodeByPublicID(mock.Ctx, id).
						Return(code, nil),
					mock.StorageMock.
						EXPECT().
						RevokeOneTimeCode(mock.Ctx, id, model.NewIP(net.ParseIP("0.0.0.0"))).
						Return(nil),
				)
			},
			eid,
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldRevokeAdminIntentCode",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:        1,
					PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:  mock.Clock.Now(),
					IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
					ExpiresAt: mock.Clock.Now().Add(time.Minute),
					Username:  testUsername,
					Intent:    model.OTCIntentAdminSessionElevation,
					Code:      []byte("ABC123ABC1"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCodeByPublicID(mock.Ctx, id).
						Return(code, nil),
					mock.StorageMock.
						EXPECT().
						RevokeOneTimeCode(mock.Ctx, id, model.NewIP(net.ParseIP("0.0.0.0"))).
						Return(nil),
				)
			},
			eid,
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleStorageRevokeError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:        1,
					PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:  mock.Clock.Now(),
					IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
					ExpiresAt: mock.Clock.Now().Add(-time.Minute),
					Username:  testUsername,
					Intent:    model.OTCIntentUserSessionElevation,
					Code:      []byte("ABC123ABC1"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCodeByPublicID(mock.Ctx, id).
						Return(code, nil),
					mock.StorageMock.
						EXPECT().
						RevokeOneTimeCode(mock.Ctx, id, model.NewIP(net.ParseIP("0.0.0.0"))).
						Return(fmt.Errorf("failed to update")),
				)
			},
			eid,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred revoking user session elevation One-Time Code challenge: error occurred saving the revocation to the storage backend", "failed to update")
			},
		},
		{
			"ShouldHandleStorageNilNil",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCodeByPublicID(mock.Ctx, id).
						Return(nil, nil),
				)
			},
			eid,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred revoking user session elevation One-Time Code challenge: error occurred retrieving the code challenge from the storage backend", "the provided one-time code public id '01020304-0506-4722-8910-111213141500' does not appear to exist")
			},
		},
		{
			"ShouldHandleStorageRevokeErrorBadIntent",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:        1,
					PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:  mock.Clock.Now(),
					IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
					ExpiresAt: mock.Clock.Now().Add(-time.Minute),
					Username:  testUsername,
					Intent:    "abc",
					Code:      []byte("ABC123ABC1"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCodeByPublicID(mock.Ctx, id).
						Return(code, nil),
				)
			},
			eid,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred revoking user session elevation One-Time Code challenge", "the code challenge has the 'abc' intent but the 'use' or 'ase' intent is required")
			},
		},
		{
			"ShouldHandleStorageRevokeErrorConsumed",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:         1,
					PublicID:   uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:   mock.Clock.Now(),
					IssuedIP:   model.NewIP(net.ParseIP("0.0.0.0")),
					ExpiresAt:  mock.Clock.Now().Add(-time.Minute),
					Username:   testUsername,
					ConsumedAt: sql.NullTime{Valid: true, Time: mock.Clock.Now().Add(-time.Minute)},
					Intent:     model.OTCIntentUserSessionElevation,
					Code:       []byte("ABC123ABC1"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCodeByPublicID(mock.Ctx, id).
						Return(code, nil),
				)
			},
			eid,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred revoking user session elevation One-Time Code challenge", "the code challenge has already been consumed")
			},
		},
		{
			"ShouldHandleStorageRevokeErrorRevoked",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				code := &model.OneTimeCode{
					ID:        1,
					PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
					IssuedAt:  mock.Clock.Now(),
					IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
					ExpiresAt: mock.Clock.Now().Add(-time.Minute),
					Username:  testUsername,
					RevokedAt: sql.NullTime{Valid: true, Time: mock.Clock.Now().Add(-time.Minute)},
					Intent:    model.OTCIntentUserSessionElevation,
					Code:      []byte("ABC123ABC1"),
				}

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCodeByPublicID(mock.Ctx, id).
						Return(code, nil),
				)
			},
			eid,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred revoking user session elevation One-Time Code challenge", "the code challenge has already been revoked")
			},
		},
		{
			"ShouldHandleStorageRevokeErrorStorage",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadOneTimeCodeByPublicID(mock.Ctx, id).
						Return(nil, fmt.Errorf("invalid user")),
				)
			},
			eid,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred revoking user session elevation One-Time Code challenge: error occurred retrieving the code challenge from the storage backend", "invalid user")
			},
		},
		{
			"ShouldHandleBadUUID",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))
			},
			base64.RawURLEncoding.EncodeToString([]byte("abc")),
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred revoking user session elevation One-Time Code challenge: error occurred parsing the identifier", "invalid UUID (got 3 bytes)")
			},
		},
		{
			"ShouldHandleBadBase64",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.Username = testUsername

				us.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&us))
			},
			"=====123123",
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred revoking user session elevation One-Time Code challenge: error occurred decoding the identifier", "illegal base64 data at input byte 0")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.IdentityValidation.ElevatedSession.Characters = 10
			mock.Ctx.Configuration.IdentityValidation.ElevatedSession.ElevationLifespan = time.Minute
			mock.Ctx.Configuration.IdentityValidation.ElevatedSession.CodeLifespan = time.Minute

			mock.Ctx.Providers.Clock = &mock.Clock
			mock.Ctx.Providers.Random = mock.RandomMock

			if len(tc.have) != 0 {
				mock.Ctx.SetUserValue("id", tc.have)
			}

			if tc.setup != nil {
				tc.setup(t, mock)
			}

			UserSessionElevateDELETE(mock.Ctx)

			assert.Equal(t, tc.expectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))

			if tc.expectedf != nil {
				tc.expectedf(t, mock)
			}
		})
	}
}

func TestUserSessionElevationPOSTShouldRegenerateSessionForPreventingSessionFixation(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Configuration.IdentityValidation.ElevatedSession.Characters = 10
	mock.Ctx.Configuration.IdentityValidation.ElevatedSession.ElevationLifespan = time.Minute
	mock.Ctx.Configuration.IdentityValidation.ElevatedSession.CodeLifespan = time.Minute

	mock.Ctx.Providers.Clock = &mock.Clock
	mock.Ctx.Providers.Random = mock.RandomMock

	us, err := mock.Ctx.GetSession()

	require.NoError(t, err)

	us.Username = testUsername

	us.AuthenticationMethodRefs.UsernameAndPassword = true

	require.NoError(t, mock.Ctx.SaveSession(&us))

	gomock.InOrder(
		mock.RandomMock.EXPECT().
			Read(gomock.Any()).
			SetArg(0, []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x22, 0x09, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15}).
			Return(16, nil),
		mock.RandomMock.EXPECT().
			BytesCustomErr(10, []byte(random.CharSetUnambiguousUpper)).
			Return([]byte("ABC123ABC1"), nil),
		mock.UserProviderMock.EXPECT().
			GetDetails(gomock.Eq(testUsername)).
			Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{"john@example.com"}}, nil),
		mock.StorageMock.EXPECT().
			SaveOneTimeCode(mock.Ctx, gomock.Any()).
			Return("abc123", nil),
		mock.NotifierMock.EXPECT().
			Send(mock.Ctx, gomock.Any(), "Confirm your identity", gomock.Any(), gomock.Any()).
			Return(nil),
	)

	before := string(mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session"))

	require.NotEmpty(t, before)

	beforeCSRF := getTestCookieValue(t, mock, session.CSRFCookieName("authelia_session"))

	UserSessionElevationPOST(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	assert.NotEqual(t, before, string(mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session")))

	assertTestCSRFTokenRotated(t, mock, beforeCSRF)
}

func TestUserSessionElevationPUTShouldRegenerateSessionForPreventingSessionFixation(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Configuration.IdentityValidation.ElevatedSession.Characters = 10
	mock.Ctx.Configuration.IdentityValidation.ElevatedSession.ElevationLifespan = time.Minute
	mock.Ctx.Configuration.IdentityValidation.ElevatedSession.CodeLifespan = time.Minute

	mock.Ctx.Providers.Clock = &mock.Clock
	mock.Ctx.Providers.Random = mock.RandomMock

	us, err := mock.Ctx.GetSession()

	require.NoError(t, err)

	us.Username = testUsername

	us.AuthenticationMethodRefs.UsernameAndPassword = true

	require.NoError(t, mock.Ctx.SaveSession(&us))

	code := &model.OneTimeCode{
		ID:        1,
		PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
		IssuedAt:  mock.Clock.Now(),
		IssuedIP:  model.NewIP(mock.Ctx.RemoteIP()),
		ExpiresAt: mock.Clock.Now().Add(time.Minute),
		Username:  testUsername,
		Intent:    model.OTCIntentUserSessionElevation,
		Code:      []byte("ABC123ABC1"),
	}

	gomock.InOrder(
		mock.StorageMock.EXPECT().
			LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentUserSessionElevation, "ABC123ABC1").
			Return(code, nil),
		mock.UserProviderMock.EXPECT().
			GetDetails(testUsername).
			Return(&authentication.UserDetails{Username: testUsername}, nil),
		mock.StorageMock.EXPECT().
			ConsumeOneTimeCode(mock.Ctx, code).
			Return(nil),
	)

	mock.Ctx.Request.SetBodyString(`{"otc":"ABC123ABC1"}`)

	before := string(mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session"))

	require.NotEmpty(t, before)

	beforeCSRF := getTestCookieValue(t, mock, session.CSRFCookieName("authelia_session"))

	UserSessionElevationPUT(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
	assert.NotEqual(t, before, string(mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session")))

	assertTestCSRFTokenRotated(t, mock, beforeCSRF)

	after, err := mock.Ctx.GetSession()

	require.NoError(t, err)
	require.NotNil(t, after.Elevations.User)
	assert.Equal(t, mock.Clock.Now().Add(time.Minute), after.Elevations.User.Expires)
}

func TestUserSessionElevationPUTShouldFailWithoutConsumingCodeWhenUserDetailsRefreshFails(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Configuration.IdentityValidation.ElevatedSession.Characters = 10
	mock.Ctx.Configuration.IdentityValidation.ElevatedSession.ElevationLifespan = time.Minute
	mock.Ctx.Configuration.IdentityValidation.ElevatedSession.CodeLifespan = time.Minute

	mock.Ctx.Providers.Clock = &mock.Clock
	mock.Ctx.Providers.Random = mock.RandomMock

	us, err := mock.Ctx.GetSession()

	require.NoError(t, err)

	us.Username = testUsername

	us.AuthenticationMethodRefs.UsernameAndPassword = true

	require.NoError(t, mock.Ctx.SaveSession(&us))

	code := &model.OneTimeCode{
		ID:        1,
		PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
		IssuedAt:  mock.Clock.Now(),
		IssuedIP:  model.NewIP(mock.Ctx.RemoteIP()),
		ExpiresAt: mock.Clock.Now().Add(time.Minute),
		Username:  testUsername,
		Intent:    model.OTCIntentUserSessionElevation,
		Code:      []byte("ABC123ABC1"),
	}

	gomock.InOrder(
		mock.StorageMock.EXPECT().
			LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentUserSessionElevation, "ABC123ABC1").
			Return(code, nil),
		mock.UserProviderMock.EXPECT().
			GetDetails(testUsername).
			Return(nil, fmt.Errorf("backend unavailable")),
	)

	mock.Ctx.Request.SetBodyString(`{"otc":"ABC123ABC1"}`)

	UserSessionElevationPUT(mock.Ctx)

	assert.Equal(t, fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
}

func getTestCookieValue(t *testing.T, mock *mocks.MockAutheliaCtx, name string) string {
	t.Helper()

	cookie := &fasthttp.Cookie{}
	cookie.SetKey(name)

	require.True(t, mock.Ctx.Response.Header.Cookie(cookie))
	require.NotEmpty(t, cookie.Value())

	return string(cookie.Value())
}

func assertTestCSRFTokenRotated(t *testing.T, mock *mocks.MockAutheliaCtx, before string) {
	t.Helper()

	after := getTestCookieValue(t, mock, session.CSRFCookieName("authelia_session"))

	assert.NotEqual(t, before, after)

	requestCtx := &fasthttp.RequestCtx{}

	mock.Ctx.Request.CopyTo(&requestCtx.Request)

	requestCtx.Request.Header.DelAllCookies()
	requestCtx.Request.Header.SetCookie(session.SessionCookieName("authelia_session"), getTestCookieValue(t, mock, session.SessionCookieName("authelia_session")))

	ctx := middlewares.NewAutheliaCtx(requestCtx, mock.Ctx.Configuration, mock.Ctx.Providers)

	provider, err := ctx.GetSessionProvider()
	require.NoError(t, err)

	assert.NoError(t, provider.VerifyCSRFToken(ctx, after))
	assert.ErrorIs(t, provider.VerifyCSRFToken(ctx, before), session.ErrCSRFTokenInvalid)
}
