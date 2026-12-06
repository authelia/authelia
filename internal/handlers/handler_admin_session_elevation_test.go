// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/templates"
)

func TestAdminSessionElevationGET(t *testing.T) {
	testCases := []struct {
		Name           string
		Config         schema.AdministrationElevatedSession
		Setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Expected       string
		ExpectedStatus int
		Assert         func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name:   "ShouldReportNotElevatedAtOneFactorWithSecondFactorMethod",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":true,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldReportNotElevatedAtOneFactorWithoutSecondFactorMethod",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{}, nil)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":true,"has_second_factor":false,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldNotReportDisabledSecondFactorMethod",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.TOTP.Disable = true
				mock.Ctx.Configuration.WebAuthn.Disable = true
				mock.Ctx.Configuration.DuoAPI.Disable = true

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true, HasWebAuthn: true, HasDuo: true}, nil)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":true,"has_second_factor":false,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldReportEnabledDuoMethod",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasDuo: true}, nil)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":true,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldReportNotElevatedAtTwoFactors",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorWebAuthn(mock.Clock.Now(), true, true, true)
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasWebAuthn: true}, nil)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldReportElevatedWithRemainingSeconds",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
					us.Elevations.Admin = &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(30 * time.Minute)}
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)

				expectTestAdminElevationRecord(mock)
			},
			Expected:       `{"status":"OK","data":{"elevated":true,"expires":1800,"second_factor":false,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Equal(t, &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(30 * time.Minute)}, us.Elevations.Admin)
			},
		},
		{
			Name:   "ShouldRoundUpRemainingSecondsAtOneTenthOfASecond",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
					us.Elevations.Admin = &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(100 * time.Millisecond)}
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)

				expectTestAdminElevationRecord(mock)
			},
			Expected:       `{"status":"OK","data":{"elevated":true,"expires":1,"second_factor":false,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldReportRemainingSecondsAtExactlyOneSecond",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
					us.Elevations.Admin = &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(time.Second)}
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)

				expectTestAdminElevationRecord(mock)
			},
			Expected:       `{"status":"OK","data":{"elevated":true,"expires":1,"second_factor":false,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldRoundUpRemainingSecondsAtHalfASecondBelowThirtyMinutes",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
					us.Elevations.Admin = &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(29*time.Minute + 59*time.Second + 500*time.Millisecond)}
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)

				expectTestAdminElevationRecord(mock)
			},
			Expected:       `{"status":"OK","data":{"elevated":true,"expires":1800,"second_factor":false,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldReportNotElevatedWhenElevationRecordRevoked",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
					us.Elevations.Admin = &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(30 * time.Minute)}
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)

				mock.StorageMock.EXPECT().LoadOneTimeCodeByID(mock.Ctx, 1).Return(&model.OneTimeCode{
					ID:         1,
					Username:   testUsername,
					Intent:     model.OTCIntentAdminSessionElevation,
					ConsumedAt: sql.NullTime{Valid: true, Time: mock.Clock.Now()},
					RevokedAt:  sql.NullTime{Valid: true, Time: mock.Clock.Now()},
				}, nil)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Nil(t, us.Elevations.Admin)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "The administrator session elevation was revoked or is otherwise no longer valid so it has been destroyed", nil)
			},
		},
		{
			Name:   "ShouldReportNotElevatedWhenElevationRecordLookupFails",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
					us.Elevations.Admin = &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(30 * time.Minute)}
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)

				mock.StorageMock.EXPECT().LoadOneTimeCodeByID(mock.Ctx, 1).Return(nil, errors.New("storage unavailable"))
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Equal(t, &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(30 * time.Minute)}, us.Elevations.Admin)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred retrieving administrator session elevation state for user 'john': error occurred loading the administrator session elevation record", "storage unavailable")
			},
		},
		{
			Name:   "ShouldNotReportUserElevationAsAdminElevation",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
					us.Elevations.User = &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(30 * time.Minute)}
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldDestroyExpiredElevation",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
					us.Elevations.Admin = &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(-time.Minute)}
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)

				expectTestAdminElevationRevoke(mock, 1, nil)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":-60,"second_factor":false,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Nil(t, us.Elevations.Admin)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "The administrator session elevation has already expired so it has been destroyed", nil)
			},
		},
		{
			Name:   "ShouldDestroyElevationFromDifferentRemoteIP",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
					us.Elevations.Admin = &session.Elevation{ID: 1, RemoteIP: net.ParseIP("1.1.1.1"), Expires: mock.Clock.Now().Add(30 * time.Minute)}
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)

				expectTestAdminElevationRevoke(mock, 1, nil)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Nil(t, us.Elevations.Admin)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "The administrator session elevation was created from a different remote IP so it has been destroyed", nil)
			},
		},
		{
			Name:   "ShouldHandleSaveSessionErrorWhenDestroyingElevation",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				repository := setupTestFailingSessionRepository(t, mock)

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
					us.Elevations.Admin = &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(-time.Minute)}
				})

				repository.errSave = []error{nil, errTestSessionBackend}

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)

				expectTestAdminElevationRevoke(mock, 1, nil)
			},
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred retrieving administrator session elevation state for user 'john': error occurred saving the user session data", "error occurred saving session to registry: backend unavailable")
			},
		},
		{
			Name:   "ShouldNotReportCodeOrPasswordFields",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.SkipSecondFactor = false

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldNotReportCodeOrPasswordFieldsWhenSkipSecondFactor",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.SkipSecondFactor = true

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldNotReadIdentityValidationRequireSecondFactor",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.RequireSecondFactor = false

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":true,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldNotReportSecondFactorWhenNotRequired",
			Config: newTestAdminElevatedSession(false, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.RequireSecondFactor = true

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldReportReauthenticationRequiredWithPassword",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now().Add(-time.Hour), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":true,"require_reauthentication":true,"reauthentication_methods":["password"]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldReportReauthenticationRequiredWithSecondFactor",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationSecondFactor),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now().Add(-time.Hour))
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil).Times(2)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":true,"require_reauthentication":true,"reauthentication_methods":["second_factor"]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldReportBothMethodsInAnyMode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationAny),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now().Add(-time.Hour), false)
					us.SetTwoFactorTOTP(mock.Clock.Now().Add(-time.Hour))
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil).Times(2)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":true,"require_reauthentication":true,"reauthentication_methods":["password","second_factor"]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldReportReauthenticationNotRequiredWhenFresh",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationAny),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil).Times(2)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":true,"require_reauthentication":false,"reauthentication_methods":[]}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldReportReauthenticationRequiredWhenUserInfoLookupFails",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationSecondFactor),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{}, fmt.Errorf("failed to load")).Times(2)
			},
			Expected:       `{"status":"OK","data":{"elevated":false,"expires":0,"second_factor":false,"has_second_factor":false,"require_reauthentication":true,"reauthentication_methods":["second_factor"]}}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.LogEntryN(1), "Error occurred retrieving administrator session elevation state for user 'john': error occurred loading the user information", "failed to load")
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred attempting to lookup user information during a reauthentication check.", "failed to load")
			},
		},
		{
			Name:           "ShouldHandleAnonymous",
			Config:         newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred retrieving administrator session elevation state", "user is anonymous")
			},
		},
		{
			Name:   "ShouldHandleGetSessionError",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")
			},
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred retrieving administrator session elevation state: error occurred retrieving the user session data", "unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Providers.Clock = &mock.Clock
			mock.Ctx.Configuration.Administration.ElevatedSession = tc.Config

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			AdminSessionElevationGET(mock.Ctx)

			assert.Equal(t, tc.ExpectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Expected, string(mock.Ctx.Response.Body()))

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestAdminSessionElevationPOST(t *testing.T) {
	var before, beforeCSRF string

	testCases := []struct {
		Name           string
		Config         schema.AdministrationElevatedSession
		Setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Expected       string
		ExpectedStatus int
		Assert         func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name:   "ShouldSendCodeWithAdministratorIntent",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				expectTestAdminElevationCodeSent(mock, 8, 5*time.Minute)
			},
			Expected:       `{"status":"OK","data":{"delete_id":"AQIDBAUGRyKJEBESExQVAA"}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldUseAdministrationSettingsNotIdentityValidation",
			Config: schema.AdministrationElevatedSession{CodeLifespan: 7 * time.Minute, ElevationLifespan: 30 * time.Minute, Characters: 12, RequireSecondFactor: true, RequireReauthentication: schema.ElevatedSessionReauthenticationPassword, ReauthenticationLifespan: 30 * time.Minute},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession = schema.IdentityValidationElevatedSession{CodeLifespan: time.Minute, ElevationLifespan: 10 * time.Minute, Characters: 6, RequireSecondFactor: false, SkipSecondFactor: true}

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				expectTestAdminElevationCodeSent(mock, 12, 7*time.Minute)
			},
			Expected:       `{"status":"OK","data":{"delete_id":"AQIDBAUGRyKJEBESExQVAA"}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldRegenerateSession",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				before = string(mock.Ctx.Response.Header.PeekCookie(session.SessionCookieName("authelia_session")))

				require.NotEmpty(t, before)

				beforeCSRF = getTestCookieValue(t, mock, session.CSRFCookieName("authelia_session"))

				expectTestAdminElevationCodeSent(mock, 8, 5*time.Minute)
			},
			Expected:       `{"status":"OK","data":{"delete_id":"AQIDBAUGRyKJEBESExQVAA"}}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.NotEqual(t, before, string(mock.Ctx.Response.Header.PeekCookie(session.SessionCookieName("authelia_session"))))

				assertTestCSRFTokenRotated(t, mock, beforeCSRF)
			},
		},
		{
			Name:   "ShouldRefuseWhenReauthenticationRequired",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now().Add(-time.Hour), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})
			},
			Expected:       testBodyAdminElevationReauthentication,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating administrator session elevation One-Time Code challenge for user 'john': the user must reauthenticate", nil)
			},
		},
		{
			Name:   "ShouldCheckReauthenticationBeforeSecondFactor",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now().Add(-time.Hour), false)
				})
			},
			Expected:       testBodyAdminElevationReauthentication,
			ExpectedStatus: fasthttp.StatusForbidden,
		},
		{
			Name:   "ShouldSendCodeWhenAuthenticationIsFresh",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationSecondFactor),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now().Add(-time.Hour), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)

				expectTestAdminElevationCodeSent(mock, 8, 5*time.Minute)
			},
			Expected:       `{"status":"OK","data":{"delete_id":"AQIDBAUGRyKJEBESExQVAA"}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldRefuseBelowTwoFactors",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})
			},
			Expected:       testBodyAdminElevationSecondFactor,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating administrator session elevation One-Time Code challenge for user 'john': the user must perform second factor authentication", nil)
			},
		},
		{
			Name:   "ShouldRefuseBelowTwoFactorsWhenIdentityValidationDoesNotRequireSecondFactor",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.RequireSecondFactor = false
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.SkipSecondFactor = true

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})
			},
			Expected:       testBodyAdminElevationSecondFactor,
			ExpectedStatus: fasthttp.StatusForbidden,
		},
		{
			Name:   "ShouldSendCodeAtOneFactorWhenSecondFactorNotRequired",
			Config: newTestAdminElevatedSession(false, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.RequireSecondFactor = true

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				expectTestAdminElevationCodeSent(mock, 8, 5*time.Minute)
			},
			Expected:       `{"status":"OK","data":{"delete_id":"AQIDBAUGRyKJEBESExQVAA"}}`,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:   "ShouldSendCodeWhenSkipSecondFactor",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.SkipSecondFactor = true

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				expectTestAdminElevationCodeSent(mock, 8, 5*time.Minute)
			},
			Expected:       `{"status":"OK","data":{"delete_id":"AQIDBAUGRyKJEBESExQVAA"}}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Nil(t, us.Elevations.Admin)
			},
		},
		{
			Name:   "ShouldHandleNoEmailAddress",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				gomock.InOrder(
					mock.RandomMock.EXPECT().
						Read(gomock.Any()).
						SetArg(0, []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x22, 0x09, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15}).
						Return(16, nil),
					mock.RandomMock.EXPECT().
						BytesCustomErr(8, []byte(random.CharSetUnambiguousUpper)).
						Return([]byte("ABCD2345"), nil),
					mock.UserProviderMock.EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName}, nil),
				)
			},
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating administrator session elevation One-Time Code challenge for user 'john': error occurred retrieving the user details", "no email address was found for user")
			},
		},
		{
			Name:   "ShouldHandleNotifierError",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				gomock.InOrder(
					mock.RandomMock.EXPECT().
						Read(gomock.Any()).
						SetArg(0, []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x22, 0x09, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15}).
						Return(16, nil),
					mock.RandomMock.EXPECT().
						BytesCustomErr(8, []byte(random.CharSetUnambiguousUpper)).
						Return([]byte("ABCD2345"), nil),
					mock.UserProviderMock.EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.StorageMock.EXPECT().
						SaveOneTimeCode(mock.Ctx, gomock.Any()).
						Return("abc123", nil),
					mock.NotifierMock.EXPECT().
						Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: testEmail}, "Confirm your identity for administration", gomock.Any(), gomock.Any()).
						Return(fmt.Errorf("rejected")),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condSessionElevation(events.TypeAdminUserSessionElevationRequested, false))),
				)
			},
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating administrator session elevation One-Time Code challenge for user 'john': error occurred sending the user the notification", "rejected")
			},
		},
		{
			Name:   "ShouldHandleStorageError",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				gomock.InOrder(
					mock.RandomMock.EXPECT().
						Read(gomock.Any()).
						SetArg(0, []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x22, 0x09, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15}).
						Return(16, nil),
					mock.RandomMock.EXPECT().
						BytesCustomErr(8, []byte(random.CharSetUnambiguousUpper)).
						Return([]byte("ABCD2345"), nil),
					mock.UserProviderMock.EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.StorageMock.EXPECT().
						SaveOneTimeCode(mock.Ctx, gomock.Any()).
						Return("", fmt.Errorf("failed to insert")),
				)
			},
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating administrator session elevation One-Time Code challenge for user 'john': error occurred saving the challenge to the storage backend", "failed to insert")
			},
		},
		{
			Name:   "ShouldHandleIssuerError",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				mock.Ctx.Request.Header.Del(fasthttp.HeaderXForwardedHost)
			},
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating administrator session elevation One-Time Code challenge for user 'john': error occurred determining the issuer", "missing required X-Forwarded-Host header")
			},
		},
		{
			Name:   "ShouldHandleRegenerateSessionError",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				repository := setupTestAdminElevationFailingSessionRepository(t, mock)

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				repository.errChangeID = errTestSessionBackend
			},
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating administrator session elevation One-Time Code challenge for user 'john': error occurred regenerating the session", "error occurred changing session ID: backend unavailable")
			},
		},
		{
			Name:           "ShouldHandleAnonymous",
			Config:         newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating administrator session elevation One-Time Code challenge", "user is anonymous")
			},
		},
		{
			Name:   "ShouldHandleGetSessionError",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")
			},
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred creating administrator session elevation One-Time Code challenge: error occurred retrieving the user session data", "unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Providers.Clock = &mock.Clock
			mock.Ctx.Providers.Random = mock.RandomMock
			mock.Ctx.Configuration.Administration.ElevatedSession = tc.Config

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			AdminSessionElevationPOST(mock.Ctx)

			assert.Equal(t, tc.ExpectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Expected, string(mock.Ctx.Response.Body()))

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestAdminSessionElevationPUT(t *testing.T) {
	var before, beforeCSRF string

	testCases := []struct {
		Name           string
		Config         schema.AdministrationElevatedSession
		Setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Have           string
		Expected       string
		ExpectedStatus int
		Assert         func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name:   "ShouldElevate",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				expectTestAdminElevationCodeConsumed(mock, newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation))
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"OK"}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, 30*time.Minute)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "The administrator session elevation has been created", nil)
			},
		},
		{
			Name:   "ShouldElevateWithLowerCaseCodeAndWhiteSpace",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				expectTestAdminElevationCodeConsumed(mock, newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation))
			},
			Have:           `{"otc":" abcd2345  "}`,
			Expected:       `{"status":"OK"}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, 30*time.Minute)
			},
		},
		{
			Name:   "ShouldUseAdministrationElevationLifespanNotIdentityValidation",
			Config: schema.AdministrationElevatedSession{CodeLifespan: 5 * time.Minute, ElevationLifespan: 10 * time.Minute, Characters: 8, RequireSecondFactor: true, RequireReauthentication: schema.ElevatedSessionReauthenticationPassword, ReauthenticationLifespan: 30 * time.Minute},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession = schema.IdentityValidationElevatedSession{CodeLifespan: time.Minute, ElevationLifespan: 30 * time.Minute, Characters: 6}

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				expectTestAdminElevationCodeConsumed(mock, newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation))
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"OK"}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, 10*time.Minute)
			},
		},
		{
			Name:   "ShouldRegenerateSessionBeforeStoringElevation",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				before = string(mock.Ctx.Response.Header.PeekCookie(session.SessionCookieName("authelia_session")))

				require.NotEmpty(t, before)

				beforeCSRF = getTestCookieValue(t, mock, session.CSRFCookieName("authelia_session"))

				expectTestAdminElevationCodeConsumed(mock, newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation))
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"OK"}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.NotEqual(t, before, string(mock.Ctx.Response.Header.PeekCookie(session.SessionCookieName("authelia_session"))))

				assertTestCSRFTokenRotated(t, mock, beforeCSRF)

				assertTestAdminElevation(t, mock, 30*time.Minute)
			},
		},
		{
			Name:   "ShouldRejectCodeOmitted",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})
			},
			Have:           `{}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusBadRequest,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john': the user did not provide a code", nil)
			},
		},
		{
			Name:   "ShouldIgnorePasswordInBody",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				expectTestAdminElevationCodeConsumed(mock, newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation))
			},
			Have:           `{"otc":"ABCD2345","password":"wrong"}`,
			Expected:       `{"status":"OK"}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, 30*time.Minute)
			},
		},
		{
			Name:   "ShouldRefuseWhenReauthenticationRequiredInPasswordMode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now().Add(-time.Hour), false)
					us.SetTwoFactorTOTP(mock.Clock.Now().Add(-time.Hour))
				})
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       testBodyAdminElevationReauthentication,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john': the user must reauthenticate", nil)
			},
		},
		{
			Name:   "ShouldRefuseWhenReauthenticationRequiredInSecondFactorMode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationSecondFactor),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now().Add(-time.Hour), false)
					us.SetTwoFactorTOTP(mock.Clock.Now().Add(-time.Hour))
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       testBodyAdminElevationReauthentication,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)
			},
		},
		{
			Name:   "ShouldRefuseWhenReauthenticationRequiredInAnyMode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationAny),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now().Add(-time.Hour), false)
					us.SetTwoFactorTOTP(mock.Clock.Now().Add(-time.Hour))
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       testBodyAdminElevationReauthentication,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)
			},
		},
		{
			Name:   "ShouldRefuseStaleFirstFactorInPasswordMode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now().Add(-time.Hour), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       testBodyAdminElevationReauthentication,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)
			},
		},
		{
			Name:   "ShouldRefuseTwoFactorSessionWithoutPossessionFactorInSecondFactorMode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationSecondFactor),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorRecoveryCode(mock.Clock.Now())
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       testBodyAdminElevationReauthentication,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)
			},
		},
		{
			Name:   "ShouldElevateWithFreshPossessionFactorInSecondFactorMode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationSecondFactor),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now().Add(-time.Hour), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)

				expectTestAdminElevationCodeConsumed(mock, newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation))
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"OK"}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, 30*time.Minute)
			},
		},
		{
			Name:   "ShouldElevateWithFreshFirstFactorInSecondFactorModeWhenAdministratorHasNoMethod",
			Config: newTestAdminElevatedSession(false, schema.ElevatedSessionReauthenticationSecondFactor),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{}, nil)

				expectTestAdminElevationCodeConsumed(mock, newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation))
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"OK"}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, 30*time.Minute)
			},
		},
		{
			Name:   "ShouldElevateWithFreshFirstFactorInAnyMode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationAny),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetTwoFactorTOTP(mock.Clock.Now().Add(-time.Hour))
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)

				expectTestAdminElevationCodeConsumed(mock, newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation))
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"OK"}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, 30*time.Minute)
			},
		},
		{
			Name:   "ShouldElevateWithFreshPossessionFactorInAnyMode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationAny),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now().Add(-time.Hour), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)

				expectTestAdminElevationCodeConsumed(mock, newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation))
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"OK"}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, 30*time.Minute)
			},
		},
		{
			Name:   "ShouldNeverElevateOnCodeAloneInPasswordMode",
			Config: newTestAdminElevatedSession(false, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationStaleSession(t, mock)

				expectTestAdminElevationCodeNotUsed(mock)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       testBodyAdminElevationReauthentication,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)
			},
		},
		{
			Name:   "ShouldNeverElevateOnCodeAloneInSecondFactorMode",
			Config: newTestAdminElevatedSession(false, schema.ElevatedSessionReauthenticationSecondFactor),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationStaleSession(t, mock)

				expectTestAdminElevationCodeNotUsed(mock)

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       testBodyAdminElevationReauthentication,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)
			},
		},
		{
			Name:   "ShouldNeverElevateOnCodeAloneInAnyMode",
			Config: newTestAdminElevatedSession(false, schema.ElevatedSessionReauthenticationAny),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationStaleSession(t, mock)

				expectTestAdminElevationCodeNotUsed(mock)

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       testBodyAdminElevationReauthentication,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)
			},
		},
		{
			Name:   "ShouldNeverElevateOnCodeAloneInEmptyMode",
			Config: newTestAdminElevatedSession(false, ""),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationStaleSession(t, mock)

				expectTestAdminElevationCodeNotUsed(mock)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       testBodyAdminElevationReauthentication,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)
			},
		},
		{
			Name:   "ShouldNeverElevateOnCodeAloneInDisabledMode",
			Config: newTestAdminElevatedSession(false, schema.ElevatedSessionReauthenticationDisabled),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationStaleSession(t, mock)

				expectTestAdminElevationCodeNotUsed(mock)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       testBodyAdminElevationReauthentication,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)
			},
		},
		{
			Name:   "ShouldNeverElevateOnCodeAloneInUnknownMode",
			Config: newTestAdminElevatedSession(false, "never"),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationStaleSession(t, mock)

				expectTestAdminElevationCodeNotUsed(mock)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       testBodyAdminElevationReauthentication,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)
			},
		},
		{
			Name:   "ShouldTreatEmptyModeAsPassword",
			Config: newTestAdminElevatedSession(false, ""),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				expectTestAdminElevationCodeConsumed(mock, newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation))
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"OK"}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, 30*time.Minute)
			},
		},
		{
			Name:   "ShouldRefuseWhenUserInfoLookupFails",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationSecondFactor),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})

				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(model.UserInfo{}, fmt.Errorf("failed to load"))
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       testBodyAdminElevationReauthentication,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)
			},
		},
		{
			Name:   "ShouldRequireCodeWhenSkipSecondFactor",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.SkipSecondFactor = true

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
				})
			},
			Have:           `{}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusBadRequest,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)
			},
		},
		{
			Name:   "ShouldRefuseBelowTwoFactorsWhenSecondFactorRequired",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.RequireSecondFactor = false

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       testBodyAdminElevationSecondFactor,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john': the user must perform second factor authentication", nil)
			},
		},
		{
			Name:   "ShouldElevateAtOneFactorWhenSecondFactorNotRequired",
			Config: newTestAdminElevatedSession(false, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.RequireSecondFactor = true

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})

				expectTestAdminElevationCodeConsumed(mock, newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation))
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"OK"}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestAdminElevation(t, mock, 30*time.Minute)
			},
		},
		{
			Name:   "ShouldStillRequireCodeWhenSecondFactorNotRequired",
			Config: newTestAdminElevatedSession(false, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
				})
			},
			Have:           `{"otc":"   "}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusBadRequest,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)
			},
		},
		{
			Name:   "ShouldRejectUserIntentCode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationTwoFactorSession(t, mock)

				mock.StorageMock.EXPECT().
					LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentAdminSessionElevation, "ABCD2345").
					Return(newTestAdminElevationCode(mock, model.OTCIntentUserSessionElevation), nil)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john'", "the code challenge has the 'use' intent but the 'ase' intent is required")
			},
		},
		{
			Name:   "ShouldRejectExpiredCode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationTwoFactorSession(t, mock)

				code := newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation)
				code.ExpiresAt = mock.Clock.Now().Add(-time.Minute)

				mock.StorageMock.EXPECT().
					LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentAdminSessionElevation, "ABCD2345").
					Return(code, nil)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john'", "the code challenge has expired")
			},
		},
		{
			Name:   "ShouldRejectRevokedCode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationTwoFactorSession(t, mock)

				code := newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation)
				code.RevokedAt = sql.NullTime{Time: mock.Clock.Now(), Valid: true}

				mock.StorageMock.EXPECT().
					LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentAdminSessionElevation, "ABCD2345").
					Return(code, nil)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john'", "the code challenge has been revoked")
			},
		},
		{
			Name:   "ShouldRejectConsumedCode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationTwoFactorSession(t, mock)

				code := newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation)
				code.ConsumedAt = sql.NullTime{Time: mock.Clock.Now(), Valid: true}

				mock.StorageMock.EXPECT().
					LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentAdminSessionElevation, "ABCD2345").
					Return(code, nil)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john'", "the code challenge has already been consumed")
			},
		},
		{
			Name:   "ShouldRejectMismatchedCode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationTwoFactorSession(t, mock)

				code := newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation)
				code.Code = []byte("WXYZ6789")

				mock.StorageMock.EXPECT().
					LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentAdminSessionElevation, "ABCD2345").
					Return(code, nil)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john'", "the code does not match the code stored in the challenge")
			},
		},
		{
			Name:   "ShouldRejectUnknownCode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationTwoFactorSession(t, mock)

				mock.StorageMock.EXPECT().
					LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentAdminSessionElevation, "ABCD2345").
					Return(nil, nil)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john': error occurred retrieving the code challenge from the storage backend", "the code didn't match any recorded code challenges")
			},
		},
		{
			Name:   "ShouldHandleCodeStorageError",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationTwoFactorSession(t, mock)

				mock.StorageMock.EXPECT().
					LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentAdminSessionElevation, "ABCD2345").
					Return(nil, fmt.Errorf("not found"))
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john': error occurred retrieving the code challenge from the storage backend", "not found")
			},
		},
		{
			Name:   "ShouldHandleConsumeError",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationTwoFactorSession(t, mock)

				code := newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation)

				gomock.InOrder(
					mock.StorageMock.EXPECT().
						LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentAdminSessionElevation, "ABCD2345").
						Return(code, nil),
					mock.StorageMock.EXPECT().
						ConsumeOneTimeCode(mock.Ctx, code).
						Return(fmt.Errorf("failed to consume")),
				)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john': error occurred saving the consumption of the code to storage", "failed to consume")
			},
		},
		{
			Name:   "ShouldHandleRegenerateSessionErrorWithoutConsumingCode",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				repository := setupTestAdminElevationFailingSessionRepository(t, mock)

				setTestAdminElevationTwoFactorSession(t, mock)

				repository.errChangeID = errTestSessionBackend

				mock.StorageMock.EXPECT().
					LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentAdminSessionElevation, "ABCD2345").
					Return(newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation), nil)
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john': error occurred regenerating the session", "error occurred changing session ID: backend unavailable")
			},
		},
		{
			Name:   "ShouldHandleSaveSessionError",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				repository := setupTestAdminElevationFailingSessionRepository(t, mock)

				setTestAdminElevationTwoFactorSession(t, mock)

				repository.errSave = []error{nil, nil, nil, errTestSessionBackend}

				expectTestAdminElevationCodeConsumed(mock, newTestAdminElevationCode(mock, model.OTCIntentAdminSessionElevation))
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john': error occurred saving the user session data", "error occurred saving session to registry: backend unavailable")
			},
		},
		{
			Name:   "ShouldHandleBodyParseError",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationTwoFactorSession(t, mock)
			},
			Have:           `ABCD2345`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusBadRequest,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john': error parsing the request body", "unable to parse body: invalid character 'A' looking for beginning of value")
			},
		},
		{
			Name:   "ShouldRejectCodeTooLong",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationTwoFactorSession(t, mock)
			},
			Have:           `{"otc":"ABCD2345ABCD2345ABCD2"}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusBadRequest,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge for user 'john': expected maximum code length is 20 but the user provided code was 21 characters in length", nil)
			},
		},
		{
			Name:           "ShouldHandleAnonymous",
			Config:         newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge", "user is anonymous")
			},
		},
		{
			Name:   "ShouldHandleGetSessionError",
			Config: newTestAdminElevatedSession(true, schema.ElevatedSessionReauthenticationPassword),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")
			},
			Have:           `{"otc":"ABCD2345"}`,
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating administrator session elevation One-Time Code challenge: error occurred retrieving the user session data", "unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Providers.Clock = &mock.Clock
			mock.Ctx.Providers.Random = mock.RandomMock
			mock.Ctx.Configuration.Administration.ElevatedSession = tc.Config

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			mock.Ctx.Request.SetBodyString(tc.Have)

			AdminSessionElevationPUT(mock.Ctx)

			assert.Equal(t, tc.ExpectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Expected, string(mock.Ctx.Response.Body()))

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestAdminSessionElevationDELETE(t *testing.T) {
	testCases := []struct {
		Name           string
		Setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Expected       string
		ExpectedStatus int
		Assert         func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldClearOnlyAdminElevation",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
					us.Elevations.User = &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(10 * time.Minute)}
					us.Elevations.Admin = &session.Elevation{ID: 2, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(30 * time.Minute)}
				})

				expectTestAdminElevationRevoke(mock, 2, nil)
			},
			Expected:       `{"status":"OK"}`,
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
			Name: "ShouldSucceedWithoutAdminElevation",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationTwoFactorSession(t, mock)
			},
			Expected:       `{"status":"OK"}`,
			ExpectedStatus: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)
			},
		},
		{
			Name: "ShouldHandleSaveSessionError",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				repository := setupTestFailingSessionRepository(t, mock)

				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.Elevations.Admin = &session.Elevation{ID: 2, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(30 * time.Minute)}
				})

				repository.errSave = []error{nil, errTestSessionBackend}

				expectTestAdminElevationRevoke(mock, 2, nil)
			},
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred deleting administrator session elevation for user 'john': error occurred saving the user session data", "error occurred saving session to registry: backend unavailable")
			},
		},
		{
			Name: "ShouldClearElevationAndFailWhenRevokeFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
					us.SetOneFactorPassword(mock.Clock.Now(), false)
					us.SetTwoFactorTOTP(mock.Clock.Now())
					us.Elevations.Admin = &session.Elevation{ID: 2, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(30 * time.Minute)}
				})

				expectTestAdminElevationRevoke(mock, 2, errors.New("storage unavailable"))
			},
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertTestNoAdminElevation(t, mock)

				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred deleting administrator session elevation for user 'john': error occurred revoking the administrator session elevation", "error revoking the administrator session elevation record: storage unavailable")
			},
		},
		{
			Name:           "ShouldHandleAnonymous",
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred deleting administrator session elevation", "user is anonymous")
			},
		},
		{
			Name: "ShouldHandleGetSessionError",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")
			},
			Expected:       `{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			ExpectedStatus: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred deleting administrator session elevation: error occurred retrieving the user session data", "unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")
			},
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

			AdminSessionElevationDELETE(mock.Ctx)

			assert.Equal(t, tc.ExpectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Expected, string(mock.Ctx.Response.Body()))

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

const (
	testBodyAdminElevationReauthentication = `{"status":"KO","data":{"admin_elevation":false,"first_factor":false,"second_factor":false,"reauthentication":true}}`
	testBodyAdminElevationSecondFactor     = `{"status":"KO","data":{"admin_elevation":false,"first_factor":false,"second_factor":true,"reauthentication":false}}`
)

func newTestAdminElevatedSession(requireSecondFactor bool, mode string) schema.AdministrationElevatedSession {
	return schema.AdministrationElevatedSession{
		CodeLifespan:             5 * time.Minute,
		ElevationLifespan:        30 * time.Minute,
		Characters:               8,
		RequireSecondFactor:      requireSecondFactor,
		RequireReauthentication:  mode,
		ReauthenticationLifespan: 30 * time.Minute,
	}
}

func newTestAdminElevationCode(mock *mocks.MockAutheliaCtx, intent string) *model.OneTimeCode {
	return &model.OneTimeCode{
		ID:        1,
		PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
		IssuedAt:  mock.Clock.Now(),
		IssuedIP:  model.NewIP(mock.Ctx.RemoteIP()),
		ExpiresAt: mock.Clock.Now().Add(5 * time.Minute),
		Username:  testUsername,
		Intent:    intent,
		Code:      []byte("ABCD2345"),
	}
}

func setTestAdminElevationSession(t *testing.T, mock *mocks.MockAutheliaCtx, update func(us *session.UserSession)) {
	t.Helper()

	us, err := mock.Ctx.GetSession()

	require.NoError(t, err)

	us.Username = testUsername

	update(&us)

	require.NoError(t, mock.Ctx.SaveSession(&us))
}

func setupTestAdminElevationFailingSessionRepository(t *testing.T, mock *mocks.MockAutheliaCtx) (repository *failingSessionRepository) {
	t.Helper()

	mock.Ctx.Providers.Random = random.New()

	repository = setupTestFailingSessionRepository(t, mock)

	mock.Ctx.Providers.Random = mock.RandomMock

	return repository
}

func setTestAdminElevationTwoFactorSession(t *testing.T, mock *mocks.MockAutheliaCtx) {
	t.Helper()

	setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
		us.SetOneFactorPassword(mock.Clock.Now(), false)
		us.SetTwoFactorTOTP(mock.Clock.Now())
	})
}

func setTestAdminElevationStaleSession(t *testing.T, mock *mocks.MockAutheliaCtx) {
	t.Helper()

	setTestAdminElevationSession(t, mock, func(us *session.UserSession) {
		us.SetOneFactorPassword(mock.Clock.Now().Add(-time.Hour), false)
		us.SetTwoFactorTOTP(mock.Clock.Now().Add(-time.Hour))
	})
}

func expectTestAdminElevationCodeSent(mock *mocks.MockAutheliaCtx, characters int, lifespan time.Duration) {
	gomock.InOrder(
		mock.RandomMock.EXPECT().
			Read(gomock.Any()).
			SetArg(0, []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x22, 0x09, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15}).
			Return(16, nil),
		mock.RandomMock.EXPECT().
			BytesCustomErr(characters, []byte(random.CharSetUnambiguousUpper)).
			Return([]byte("ABCD2345"), nil),
		mock.UserProviderMock.EXPECT().
			GetDetails(testUsername).
			Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
		mock.StorageMock.EXPECT().
			SaveOneTimeCode(mock.Ctx, model.OneTimeCode{
				PublicID:  uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500")),
				IssuedAt:  mock.Clock.Now(),
				IssuedIP:  model.NewIP(net.ParseIP("0.0.0.0")),
				ExpiresAt: mock.Clock.Now().Add(lifespan),
				Username:  testUsername,
				Intent:    model.OTCIntentAdminSessionElevation,
				Code:      []byte("ABCD2345"),
			}).
			Return("abc123", nil),
		mock.NotifierMock.EXPECT().
			Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: testEmail}, "Confirm your identity for administration", gomock.Any(), templates.EmailIdentityVerificationOTCValues{
				Title:              "Confirm your identity for administration",
				RevocationLinkURL:  "https://login.example.com:8080/revoke/one-time-code?id=AQIDBAUGRyKJEBESExQVAA",
				RevocationLinkText: "Revoke",
				DisplayName:        testDisplayName,
				Domain:             "example.com",
				RemoteIP:           "0.0.0.0",
				OneTimeCode:        "ABCD2345",
			}).
			Return(nil),
		mock.EventsMock.EXPECT().
			Emit(mock.Ctx, gomock.Cond(condSessionElevation(events.TypeAdminUserSessionElevationRequested, true))),
	)
}

func expectTestAdminElevationCodeConsumed(mock *mocks.MockAutheliaCtx, code *model.OneTimeCode) {
	gomock.InOrder(
		mock.StorageMock.EXPECT().
			LoadOneTimeCode(mock.Ctx, testUsername, model.NewIP(mock.Ctx.RemoteIP()), model.OTCIntentAdminSessionElevation, "ABCD2345").
			Return(code, nil),
		mock.StorageMock.EXPECT().
			ConsumeOneTimeCode(mock.Ctx, code).
			Return(nil),
	)
}

func expectTestAdminElevationRecord(mock *mocks.MockAutheliaCtx) {
	mock.StorageMock.EXPECT().LoadOneTimeCodeByID(mock.Ctx, 1).Return(&model.OneTimeCode{
		ID:         1,
		Username:   testUsername,
		Intent:     model.OTCIntentAdminSessionElevation,
		ConsumedAt: sql.NullTime{Valid: true, Time: mock.Clock.Now()},
	}, nil)
}

func expectTestAdminElevationRevoke(mock *mocks.MockAutheliaCtx, id int, err error) {
	mock.StorageMock.EXPECT().RevokeOneTimeCodeByID(mock.Ctx, id, model.NewIP(mock.Ctx.RemoteIP())).Return(err)
}

func expectTestAdminElevationCodeNotUsed(mock *mocks.MockAutheliaCtx) {
	mock.StorageMock.EXPECT().
		LoadOneTimeCode(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Times(0)
	mock.StorageMock.EXPECT().
		ConsumeOneTimeCode(gomock.Any(), gomock.Any()).
		Times(0)
}

func assertTestAdminElevation(t *testing.T, mock *mocks.MockAutheliaCtx, lifespan time.Duration) {
	t.Helper()

	us, err := mock.Ctx.GetSession()

	require.NoError(t, err)
	assert.Equal(t, &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(lifespan)}, us.Elevations.Admin)
	assert.Nil(t, us.Elevations.User)
}

func assertTestNoAdminElevation(t *testing.T, mock *mocks.MockAutheliaCtx) {
	t.Helper()

	us, err := mock.Ctx.GetSession()

	require.NoError(t, err)
	assert.Nil(t, us.Elevations.Admin)
}
