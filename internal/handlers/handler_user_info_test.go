// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
)

func TestGetUserGET(t *testing.T) {
	loginAt := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)

	testCases := []struct {
		Name     string
		Username any
		Setup    func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert   func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name:     "ShouldRejectInvalidPathEncodingInUsername",
			Username: "jo%zzhn",
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUsernameInvalid, fasthttp.StatusBadRequest)
			},
		},
		{
			Name: "ShouldRequireUsernameInPath",
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUsernameRequired, fasthttp.StatusBadRequest)
			},
		},
		{
			Name:     "ShouldReturnSecondFactorFlags",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(authentication.NewUser("john", "").Build(), nil)
				mock.StorageMock.EXPECT().LoadUserInfoAndMetadataByUsername(mock.Ctx, "john").Return(model.UserInfo{
					Username:     "john",
					Method:       "webauthn",
					LastLoggedIn: &loginAt,
					HasTOTP:      true,
					HasWebAuthn:  true,
					HasDuo:       true,
				}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.JSONEq(t, `{"status":"OK","data":{"username":"john","display_name":"","mail":[],"groups":[],"last_logged_in":"2026-01-02T10:00:00Z","method":"webauthn","has_totp":true,"has_webauthn":true,"has_duo":true}}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldLookUpMetadataByCanonicalName",
			Username: "JOHN",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("JOHN").Return(authentication.NewUser("john", "").Build(), nil)
				mock.StorageMock.EXPECT().LoadUserInfoAndMetadataByUsername(mock.Ctx, "john").Return(model.UserInfo{Username: "john", Method: "totp", HasTOTP: true}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.JSONEq(t, `{"status":"OK","data":{"username":"john","display_name":"","mail":[],"groups":[],"method":"totp","has_totp":true}}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldReturnDetailsWhenUserHasNoStoredData",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(authentication.NewUser("john", "").Build(), nil)
				mock.StorageMock.EXPECT().LoadUserInfoAndMetadataByUsername(mock.Ctx, "john").Return(model.UserInfo{}, sql.ErrNoRows)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.JSONEq(t, `{"status":"OK","data":{"username":"john","display_name":"","mail":[],"groups":[]}}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldReturnDisabledUser",
			Username: "disabled",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("disabled").Return(authentication.NewUser("disabled", "").WithDisplayName("Disabled User").Build(), nil)
				mock.StorageMock.EXPECT().LoadUserInfoAndMetadataByUsername(mock.Ctx, "disabled").Return(model.UserInfo{}, sql.ErrNoRows)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.JSONEq(t, `{"status":"OK","data":{"username":"disabled","display_name":"Disabled User","mail":[],"groups":[]}}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldReturnNotFound",
			Username: "ghost",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("ghost").Return(nil, authentication.ErrUserNotFound)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert404KO(t, middlewares.ErrorMessageUserNotFound)
			},
		},
		{
			Name:     "ShouldReturnErrorWhenProviderFails",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(nil, errors.New("backend down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageOperationFailed)
			},
		},
		{
			Name:     "ShouldReturnErrorWhenStorageFails",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(authentication.NewUser("john", "").Build(), nil)
				mock.StorageMock.EXPECT().LoadUserInfoAndMetadataByUsername(mock.Ctx, "john").Return(model.UserInfo{}, errors.New("storage down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageOperationFailed)
			},
		},
		{
			Name:     "ShouldReturnErrorWhenResponseCannotBeEncoded",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(authentication.NewUser("john", "").WithExtra("score", math.Inf(1)).Build(), nil)
				mock.StorageMock.EXPECT().LoadUserInfoAndMetadataByUsername(mock.Ctx, "john").Return(model.UserInfo{Username: "john"}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageOperationFailed)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to set user info response in body: unable to marshal JSON body: json: error calling MarshalJSON for type *authentication.UserDetailsExtended: json: unsupported value: +Inf", nil)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			if tc.Username != nil {
				mock.Ctx.SetUserValue("username", tc.Username)
			}

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			GetUserGET(mock.Ctx)

			tc.Assert(t, mock)
		})
	}
}

func TestUserInfoEndpoint_SetCorrectMethod(t *testing.T) {
	expectedResponses := []expectedResponse{
		{
			db: &model.UserInfo{
				Method: "totp",
			},
			err: nil,
		},
		{
			db: &model.UserInfo{
				Method:      "webauthn",
				HasWebAuthn: true,
				HasTOTP:     true,
			},
			err: nil,
		},
		{
			db: &model.UserInfo{
				Method:      "webauthn",
				HasWebAuthn: true,
				HasTOTP:     false,
			},
			err: nil,
		},
		{
			db: &model.UserInfo{
				Method:      "mobile_push",
				HasWebAuthn: false,
				HasTOTP:     false,
			},
			err: nil,
		},
		{
			db:  &model.UserInfo{},
			err: sql.ErrNoRows,
		},
		{
			db:  &model.UserInfo{},
			err: errors.New("invalid thing"),
		},
	}

	for _, resp := range expectedResponses {
		if resp.api == nil {
			resp.api = resp.db
		}

		mock := mocks.NewMockAutheliaCtx(t)

		userSession, err := mock.Ctx.GetSession()
		assert.NoError(t, err)

		userSession.Username = testUsername
		userSession.AuthenticationMethodRefs.UsernameAndPassword = true
		assert.NoError(t, mock.Ctx.SaveSession(&userSession))

		mock.StorageMock.
			EXPECT().
			LoadUserInfo(mock.Ctx, gomock.Eq("john")).
			Return(*resp.db, resp.err)

		mock.StorageMock.
			EXPECT().
			CountUnusedRecoveryCodesByUsername(gomock.Any(), gomock.Any()).
			AnyTimes().
			Return(0, nil)

		if resp.err == nil {
			mock.UserProviderMock.
				EXPECT().
				GetDetailsCached(gomock.Eq("john")).
				Return(&authentication.UserDetails{Username: "john", DisplayName: "John Smith", Emails: []string{"john@example.com"}}, nil)
		}

		UserInfoGET(mock.Ctx)

		if resp.err == nil {
			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

			actualPreferences := model.UserInfo{}

			mock.GetResponseData(t, &actualPreferences)

			assert.Equal(t, resp.api.Method, actualPreferences.Method)
			assert.Equal(t, resp.api.HasWebAuthn, actualPreferences.HasWebAuthn)
			assert.Equal(t, resp.api.HasTOTP, actualPreferences.HasTOTP)
			assert.Equal(t, resp.api.HasDuo, actualPreferences.HasDuo)
		} else {
			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

			errResponse := mock.GetResponseError(t)

			assert.Equal(t, "KO", errResponse.Status)
			assert.Equal(t, "Operation failed.", errResponse.Message)
		}

		mock.Close()
	}
}

func TestUserInfoGET(t *testing.T) {
	testCases := []struct {
		Name     string
		Config   func(config *schema.Configuration)
		Groups   []string
		Emails   []string
		Expected string
	}{
		{
			Name: "ShouldIncludeAdministrationForAdmin",
			Config: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.EnableUserManagement = true
				config.Administration.AdminGroup = "admins"
			},
			Groups:   []string{"dev", "admins"},
			Emails:   []string{"john@example.com"},
			Expected: `{"display_name":"John Smith","emails":["j**n@example.com"],"method":"totp","has_totp":true,"has_webauthn":false,"has_duo":false,"has_recovery_codes":false,"low_recovery_codes":false,"settings_require_second_factor":false,"administration":{"user_management":true,"group_management":true}}`,
		},
		{
			Name: "ShouldIncludeAdministrationWithoutManagementForAdmin",
			Config: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.AdminGroup = "admins"
			},
			Groups:   []string{"admins"},
			Expected: `{"display_name":"John Smith","emails":null,"method":"totp","has_totp":true,"has_webauthn":false,"has_duo":false,"has_recovery_codes":false,"low_recovery_codes":false,"settings_require_second_factor":false,"administration":{"user_management":false,"group_management":false}}`,
		},
		{
			Name: "ShouldOmitAdministrationForNonAdmin",
			Config: func(config *schema.Configuration) {
				config.Administration.Enabled = true
				config.Administration.EnableUserManagement = true
				config.Administration.AdminGroup = "admins"
			},
			Groups:   []string{"dev"},
			Emails:   []string{"john@example.com"},
			Expected: `{"display_name":"John Smith","emails":["j**n@example.com"],"method":"totp","has_totp":true,"has_webauthn":false,"has_duo":false,"has_recovery_codes":false,"low_recovery_codes":false,"settings_require_second_factor":false}`,
		},
		{
			Name: "ShouldOmitAdministrationWhenDisabled",
			Config: func(config *schema.Configuration) {
				config.Administration.Enabled = false
				config.Administration.EnableUserManagement = true
				config.Administration.AdminGroup = "admins"
			},
			Groups:   []string{"admins"},
			Emails:   []string{"john@example.com"},
			Expected: `{"display_name":"John Smith","emails":["j**n@example.com"],"method":"totp","has_totp":true,"has_webauthn":false,"has_duo":false,"has_recovery_codes":false,"low_recovery_codes":false,"settings_require_second_factor":false}`,
		},
		{
			Name: "ShouldNotIncludeAdminListFields",
			Config: func(config *schema.Configuration) {
				config.Administration.Enabled = false
			},
			Groups:   []string{"admins", "dev"},
			Emails:   []string{"john@example.com"},
			Expected: `{"display_name":"John Smith","emails":["j**n@example.com"],"method":"totp","has_totp":true,"has_webauthn":false,"has_duo":false,"has_recovery_codes":false,"low_recovery_codes":false,"settings_require_second_factor":false}`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			if tc.Config != nil {
				tc.Config(&mock.Ctx.Configuration)
			}

			userSession, err := mock.Ctx.GetSession()
			assert.NoError(t, err)

			userSession.Username = testUsername
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true
			assert.NoError(t, mock.Ctx.SaveSession(&userSession))

			now := time.Now()

			mock.StorageMock.EXPECT().
				LoadUserInfo(mock.Ctx, gomock.Eq("john")).
				Return(model.UserInfo{Method: "totp", HasTOTP: true, LastLoggedIn: &now, LastPasswordChange: &now, UserCreatedAt: &now}, nil)

			mock.StorageMock.EXPECT().
				CountUnusedRecoveryCodesByUsername(gomock.Any(), gomock.Any()).
				AnyTimes().
				Return(0, nil)

			mock.UserProviderMock.EXPECT().
				GetDetailsCached(gomock.Eq("john")).
				Return(&authentication.UserDetails{Username: "john", DisplayName: "John Smith", Emails: tc.Emails, Groups: tc.Groups}, nil)

			UserInfoGET(mock.Ctx)

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			assert.Equal(t, `{"status":"OK","data":`+tc.Expected+`}`, string(mock.Ctx.Response.Body()))
		})
	}
}

func TestUserInfoPOST(t *testing.T) {
	testCases := []struct {
		Name     string
		Expected string
	}{
		{
			Name:     "ShouldMatchMasterResponseShape",
			Expected: `{"display_name":"John Smith","emails":null,"method":"totp","has_totp":true,"has_webauthn":false,"has_duo":false,"has_recovery_codes":false,"low_recovery_codes":false,"settings_require_second_factor":false}`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.Administration.Enabled = true
			mock.Ctx.Configuration.Administration.AdminGroup = "admins"

			userSession, err := mock.Ctx.GetSession()
			assert.NoError(t, err)

			userSession.Username = testUsername
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true
			assert.NoError(t, mock.Ctx.SaveSession(&userSession))

			now := time.Now()

			mock.StorageMock.EXPECT().
				LoadPreferred2FAMethod(mock.Ctx, gomock.Eq("john")).
				Return("totp", nil)

			mock.StorageMock.EXPECT().
				LoadUserInfo(mock.Ctx, gomock.Eq("john")).
				Return(model.UserInfo{Method: "totp", HasTOTP: true, LastLoggedIn: &now, LastPasswordChange: &now, UserCreatedAt: &now}, nil)

			mock.StorageMock.EXPECT().
				CountUnusedRecoveryCodesByUsername(gomock.Any(), gomock.Any()).
				AnyTimes().
				Return(0, nil)

			mock.UserProviderMock.EXPECT().
				GetDetailsCached(gomock.Eq("john")).
				Return(&authentication.UserDetails{Username: "john", DisplayName: "John Smith", Emails: []string{"john@example.com"}, Groups: []string{"admins"}}, nil)

			UserInfoPOST(mock.Ctx)

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			assert.Equal(t, `{"status":"OK","data":`+tc.Expected+`}`, string(mock.Ctx.Response.Body()))
		})
	}
}

func TestUserInfoEndpoint_SetDefaultMethod(t *testing.T) {
	expectedResponses := []expectedResponseAlt{
		{
			name: "ShouldSetMethodToTotpByDefaultEvenWhenUserDoesn't have totp configured and no preferred method",
			db: &model.UserInfo{
				Method:      "",
				HasTOTP:     false,
				HasWebAuthn: false,
				HasDuo:      false,
			},
			api: &model.UserInfo{
				Method:      "totp",
				HasTOTP:     false,
				HasWebAuthn: false,
				HasDuo:      false,
			},
			config:  &schema.Configuration{},
			loadErr: nil,
			saveErr: nil,
		},
		{
			name: "ShouldSetMethodToDuoByDefaultWhenUserHasDUOConfiguredAndNoPreferredMethod",
			db: &model.UserInfo{
				Method:      "",
				HasTOTP:     false,
				HasWebAuthn: false,
				HasDuo:      true,
			},
			api: &model.UserInfo{
				Method:      "mobile_push",
				HasTOTP:     false,
				HasWebAuthn: false,
				HasDuo:      true,
			},
			config:  &schema.Configuration{},
			loadErr: nil,
			saveErr: nil,
		},
		{
			name: "ShouldSetMethodToTotpByDefaultWhenUserHasDuoConfiguredAndNoPreferredMethodButDUOIsNotEnabled",
			db: &model.UserInfo{
				Method:      "",
				HasTOTP:     false,
				HasWebAuthn: false,
				HasDuo:      true,
			},
			api: &model.UserInfo{
				Method:      "totp",
				HasTOTP:     false,
				HasWebAuthn: false,
				HasDuo:      false,
			},
			config:  &schema.Configuration{DuoAPI: schema.DuoAPI{Disable: true}},
			loadErr: nil,
			saveErr: nil,
		},
		{
			name: "ShouldSetMethodToDuoByDefaultWhenUserHasDUOConfiguredAndNoPreferredMethod",
			db: &model.UserInfo{
				Method:      "",
				HasTOTP:     true,
				HasWebAuthn: true,
				HasDuo:      true,
			},
			api: &model.UserInfo{
				Method:      "webauthn",
				HasTOTP:     false,
				HasWebAuthn: true,
				HasDuo:      true,
			},
			config: &schema.Configuration{
				TOTP: schema.TOTP{
					Disable: true,
				},
			},
			loadErr: nil,
			saveErr: nil,
		},
		{
			name: "ShouldDefaultNewUsersToTOTPIfAllEnabled",
			db: &model.UserInfo{
				Method:      "",
				HasTOTP:     false,
				HasWebAuthn: false,
				HasDuo:      false,
			},
			api: &model.UserInfo{
				Method:      "totp",
				HasTOTP:     true,
				HasWebAuthn: true,
				HasDuo:      true,
			},
			config:  &schema.Configuration{},
			loadErr: nil,
			saveErr: errors.New("could not save"),
		},
	}

	for _, resp := range expectedResponses {
		t.Run(resp.name, func(t *testing.T) {
			if resp.api == nil {
				resp.api = resp.db
			}

			mock := mocks.NewMockAutheliaCtx(t)
			sessionConfig := mock.Ctx.Configuration.Session

			if resp.config != nil {
				mock.Ctx.Configuration = *resp.config
				mock.Ctx.Configuration.Session = sessionConfig
			}

			userSession, err := mock.Ctx.GetSession()
			assert.NoError(t, err)

			userSession.Username = testUsername
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true
			assert.NoError(t, mock.Ctx.SaveSession(&userSession))

			mock.StorageMock.
				EXPECT().
				CountUnusedRecoveryCodesByUsername(gomock.Any(), gomock.Any()).
				AnyTimes().
				Return(0, nil)

			if resp.db.Method == "" {
				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadPreferred2FAMethod(mock.Ctx, gomock.Eq("john")).
						Return("", sql.ErrNoRows),
					mock.StorageMock.
						EXPECT().
						SavePreferred2FAMethod(mock.Ctx, gomock.Eq("john"), gomock.Eq("")).
						Return(resp.saveErr),
					mock.StorageMock.
						EXPECT().
						LoadUserInfo(mock.Ctx, gomock.Eq("john")).
						Return(*resp.db, nil),
					mock.StorageMock.EXPECT().
						SavePreferred2FAMethod(mock.Ctx, gomock.Eq("john"), gomock.Eq(resp.api.Method)).
						Return(resp.saveErr),
				)
			} else {
				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadPreferred2FAMethod(mock.Ctx, gomock.Eq("john")).
						Return(resp.db.Method, nil),
					mock.StorageMock.
						EXPECT().
						LoadUserInfo(mock.Ctx, gomock.Eq("john")).
						Return(*resp.db, nil),
					mock.StorageMock.EXPECT().
						SavePreferred2FAMethod(mock.Ctx, gomock.Eq("john"), gomock.Eq(resp.api.Method)).
						Return(resp.saveErr),
				)
			}

			mock.UserProviderMock.
				EXPECT().
				GetDetailsCached(gomock.Eq("john")).
				Return(&authentication.UserDetails{Username: "john", DisplayName: "John Smith", Emails: []string{"john@example.com"}}, nil)

			UserInfoPOST(mock.Ctx)

			if resp.loadErr == nil && resp.saveErr == nil {
				t.Run(fmt.Sprintf("%s/%s", resp.name, "expected status code"), func(t *testing.T) {
					assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				})

				actualPreferences := model.UserInfo{}

				mock.GetResponseData(t, &actualPreferences)

				t.Run("expected method", func(t *testing.T) {
					assert.Equal(t, resp.api.Method, actualPreferences.Method)
				})

				t.Run("registered webauthn", func(t *testing.T) {
					assert.Equal(t, resp.api.HasWebAuthn, actualPreferences.HasWebAuthn)
				})

				t.Run("registered totp", func(t *testing.T) {
					assert.Equal(t, resp.api.HasTOTP, actualPreferences.HasTOTP)
				})

				t.Run("registered duo", func(t *testing.T) {
					assert.Equal(t, resp.api.HasDuo, actualPreferences.HasDuo)
				})
			} else {
				t.Run("expected status code", func(t *testing.T) {
					assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				})

				errResponse := mock.GetResponseError(t)

				assert.Equal(t, "KO", errResponse.Status)
				assert.Equal(t, "Operation failed.", errResponse.Message)
			}

			mock.Close()
		})
	}
}

func TestUserInfoShouldReportSettingsSecondFactor(t *testing.T) {
	testCases := []struct {
		name     string
		required bool
		level    authentication.Level
		info     model.UserInfo
		expected bool
	}{
		{"ShouldNotRequireWhenDisabled", false, authentication.OneFactor, model.UserInfo{HasTOTP: true}, false},
		{"ShouldRequireWithTOTP", true, authentication.OneFactor, model.UserInfo{HasTOTP: true}, true},
		{"ShouldRequireWithWebAuthn", true, authentication.OneFactor, model.UserInfo{HasWebAuthn: true}, true},
		{"ShouldRequireWithDuo", true, authentication.OneFactor, model.UserInfo{HasDuo: true}, true},
		{"ShouldNotRequireWithoutMethods", true, authentication.OneFactor, model.UserInfo{}, false},
		{"ShouldNotRequireAfterSecondFactor", true, authentication.TwoFactor, model.UserInfo{HasTOTP: true}, false},
	}

	handlers := []struct {
		name    string
		handler middlewares.RequestHandler
	}{
		{"GET", UserInfoGET},
		{"POST", UserInfoPOST},
	}

	for _, tc := range testCases {
		for _, h := range handlers {
			t.Run(tc.name+"/"+h.name, func(t *testing.T) {
				mock := mocks.NewMockAutheliaCtx(t)

				defer mock.Close()

				mock.Ctx.Configuration.UserSettings.RequireSecondFactor = tc.required

				userSession, err := mock.Ctx.GetSession()
				assert.NoError(t, err)

				userSession.Username = testUsername
				userSession.AuthenticationMethodRefs.UsernameAndPassword = true
				userSession.AuthenticationMethodRefs.TOTP = tc.level == authentication.TwoFactor
				assert.NoError(t, mock.Ctx.SaveSession(&userSession))

				mock.StorageMock.EXPECT().LoadPreferred2FAMethod(mock.Ctx, testUsername).
					Return("", nil).AnyTimes()
				mock.StorageMock.EXPECT().SavePreferred2FAMethod(mock.Ctx, testUsername, gomock.Any()).
					Return(nil).AnyTimes()
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(tc.info, nil)
				mock.StorageMock.EXPECT().CountUnusedRecoveryCodesByUsername(gomock.Any(), gomock.Any()).
					Return(0, nil).AnyTimes()
				mock.UserProviderMock.EXPECT().GetDetailsCached(testUsername).
					Return(&authentication.UserDetails{Username: testUsername}, nil)

				h.handler(mock.Ctx)

				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

				actual := model.UserInfo{}

				mock.GetResponseData(t, &actual)

				assert.Equal(t, tc.expected, actual.SettingsRequireSecondFactor)
			})
		}
	}
}

func TestPopulateRecoveryCodesUserInfo(t *testing.T) {
	testCases := []struct {
		name         string
		disable      bool
		count        int
		err          error
		expectedHas  bool
		expectedLow  bool
		expectedLog  string
		expectedCall bool
	}{
		{"ShouldSkipWhenDisabled", true, 0, nil, false, false, "", false},
		{"ShouldHandleCountError", false, 0, errors.New("query failed"), false, false, "Error counting unused recovery codes for user 'john'", true},
		{"ShouldHandleNoCodes", false, 0, nil, false, false, "", true},
		{"ShouldHandleOneCode", false, 1, nil, true, true, "", true},
		{"ShouldHandleTwoCodes", false, 2, nil, true, true, "", true},
		{"ShouldHandleThreeCodes", false, 3, nil, true, false, "", true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Configuration.RecoveryCodes.Disable = tc.disable

			if tc.expectedCall {
				mock.StorageMock.EXPECT().
					CountUnusedRecoveryCodesByUsername(gomock.Any(), gomock.Eq(testUsername)).
					Return(tc.count, tc.err)
			}

			info := model.UserInfo{HasRecoveryCodes: tc.disable, LowRecoveryCodes: tc.disable}

			populateRecoveryCodesUserInfo(mock.Ctx, testUsername, &info)

			assert.Equal(t, tc.disable || tc.expectedHas, info.HasRecoveryCodes)
			assert.Equal(t, tc.disable || tc.expectedLow, info.LowRecoveryCodes)

			if tc.expectedLog == "" {
				assert.Nil(t, mock.Hook.LastEntry())
			} else {
				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, tc.expectedLog, map[string]any{"error": tc.err.Error()})
			}
		})
	}
}

func TestFetchSuite(t *testing.T) {
	suite.Run(t, &FetchSuite{})
}

func TestSaveSuite(t *testing.T) {
	suite.Run(t, &SaveSuite{})
}

func TestUserInfoShouldHandleGetSessionError(t *testing.T) {
	testCases := []struct {
		name           string
		handler        func(ctx *middlewares.AutheliaCtx)
		expectedStatus int
	}{
		{
			"ShouldHandleUserInfoGET",
			UserInfoGET,
			fasthttp.StatusForbidden,
		},
		{
			"ShouldHandleUserInfoPOST",
			UserInfoPOST,
			fasthttp.StatusForbidden,
		},
		{
			"ShouldHandleMethodPreferencePOST",
			MethodPreferencePOST,
			fasthttp.StatusOK,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")

			tc.handler(mock.Ctx)

			assert.Equal(t, tc.expectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, `{"status":"KO","code":"operation_failed","message":"Operation failed."}`, string(mock.Ctx.Response.Body()))

			mock.AssertLastLogMessage(t, "Error occurred retrieving user session", "unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")
		})
	}
}

func TestAllUsersInfoGET(t *testing.T) {
	loginAt := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)

	testCases := []struct {
		Name   string
		Setup  func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldMergeMetadataIntoUsers",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ListUsers().Return([]authentication.UserDetailsExtended{
					*authentication.NewUser("john", "").WithDisplayName("John").Build(),
					*authentication.NewUser("jane", "").Build(),
				}, nil)
				mock.StorageMock.EXPECT().LoadAllUserInfoAndMetadata(mock.Ctx).Return([]model.UserInfo{
					{Username: "john", Method: "totp", LastLoggedIn: &loginAt, HasTOTP: true},
					{Username: "ghost", Method: "webauthn", HasWebAuthn: true},
				}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.JSONEq(t, `{"status":"OK","data":[{"username":"john","display_name":"John","mail":[],"groups":[],"last_logged_in":"2026-01-02T10:00:00Z","method":"totp","has_totp":true},{"username":"jane","display_name":"","mail":[],"groups":[]}]}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldReturnEmptyListWithoutUsers",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ListUsers().Return(nil, nil)
				mock.StorageMock.EXPECT().LoadAllUserInfoAndMetadata(mock.Ctx).Return(nil, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK","data":[]}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldReturnErrorWhenProviderFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ListUsers().Return(nil, errors.New("backend down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageOperationFailed)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Error occurred retrieving users", map[string]any{"error": "backend down"})
			},
		},
		{
			Name: "ShouldReturnErrorWhenStorageFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ListUsers().Return([]authentication.UserDetailsExtended{*authentication.NewUser("john", "").Build()}, nil)
				mock.StorageMock.EXPECT().LoadAllUserInfoAndMetadata(mock.Ctx).Return(nil, errors.New("storage down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageOperationFailed)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "unable to load user attributes", map[string]any{"error": "storage down"})
			},
		},
		{
			Name: "ShouldReturnErrorWhenResponseCannotBeEncoded",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ListUsers().Return([]authentication.UserDetailsExtended{*authentication.NewUser("john", "").WithExtra("score", math.NaN()).Build()}, nil)
				mock.StorageMock.EXPECT().LoadAllUserInfoAndMetadata(mock.Ctx).Return(nil, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageOperationFailed)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to set user info response in body: unable to marshal JSON body: json: error calling MarshalJSON for type *authentication.UserDetailsExtended: json: unsupported value: NaN", nil)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			AllUsersInfoGET(mock.Ctx)

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

type FetchSuite struct {
	suite.Suite
	mock *mocks.MockAutheliaCtx
}

func (s *FetchSuite) SetupTest() {
	s.mock = mocks.NewMockAutheliaCtx(s.T())
	userSession, err := s.mock.Ctx.GetSession()
	s.Assert().NoError(err)

	userSession.Username = testUsername
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	s.Assert().NoError(s.mock.Ctx.SaveSession(&userSession))
}

func (s *FetchSuite) TearDownTest() {
	s.mock.Close()
}

func (s *FetchSuite) TestShouldReturnError500WhenStorageFailsToLoad() {
	s.mock.StorageMock.EXPECT().
		LoadUserInfo(s.mock.Ctx, gomock.Eq("john")).
		Return(model.UserInfo{}, fmt.Errorf("failure"))

	UserInfoGET(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred loading the user information", "failure")
	assert.Equal(s.T(), logrus.ErrorLevel, s.mock.Hook.LastEntry().Level)
}

func (s *FetchSuite) TestShouldLogErrorWhenPreferredMethodLookupFails() {
	gomock.InOrder(
		s.mock.StorageMock.EXPECT().
			LoadPreferred2FAMethod(s.mock.Ctx, gomock.Eq("john")).
			Return("", fmt.Errorf("failed to lookup")),
		s.mock.StorageMock.EXPECT().
			LoadUserInfo(s.mock.Ctx, gomock.Eq("john")).
			Return(model.UserInfo{}, fmt.Errorf("failure")),
	)

	UserInfoPOST(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageOperationFailed)
	assert.Equal(s.T(), "Error occurred looking up the user preferred second factor method while loading the user information", s.mock.Hook.Entries[0].Message)
}

func (s *FetchSuite) TestShouldLogErrorWhenDefaultPreferredMethodCannotBeSaved() {
	gomock.InOrder(
		s.mock.StorageMock.EXPECT().
			LoadPreferred2FAMethod(s.mock.Ctx, gomock.Eq("john")).
			Return("", sql.ErrNoRows),
		s.mock.StorageMock.EXPECT().
			SavePreferred2FAMethod(s.mock.Ctx, gomock.Eq("john"), gomock.Eq("")).
			Return(fmt.Errorf("failed to save")),
		s.mock.StorageMock.EXPECT().
			LoadUserInfo(s.mock.Ctx, gomock.Eq("john")).
			Return(model.UserInfo{}, fmt.Errorf("failure")),
	)

	UserInfoPOST(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageOperationFailed)
	assert.Equal(s.T(), "Error occurred saving the user preferred second factor method while loading the user information", s.mock.Hook.Entries[0].Message)
}

func (s *FetchSuite) TestShouldReturnErrorWhenUserDetailsFailToLoadGET() {
	gomock.InOrder(
		s.mock.StorageMock.EXPECT().
			LoadUserInfo(s.mock.Ctx, gomock.Eq("john")).
			Return(model.UserInfo{Method: "totp"}, nil),
		s.mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(nil, errors.New("failed to lookup user")),
	)

	UserInfoGET(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred returning user information for user 'john': error occurred loading user details", "failed to lookup user")
}

func (s *FetchSuite) TestShouldReturnErrorWhenUserDetailsFailToLoadPOST() {
	gomock.InOrder(
		s.mock.StorageMock.EXPECT().
			LoadPreferred2FAMethod(s.mock.Ctx, gomock.Eq("john")).
			Return("totp", nil),
		s.mock.StorageMock.EXPECT().
			LoadUserInfo(s.mock.Ctx, gomock.Eq("john")).
			Return(model.UserInfo{Method: "totp"}, nil),
		s.mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(nil, errors.New("failed to lookup user")),
	)

	UserInfoPOST(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred returning user information for user 'john': error occurred loading user details", "failed to lookup user")
}

type expectedResponse struct {
	db  *model.UserInfo
	api *model.UserInfo
	err error
}

type expectedResponseAlt struct {
	name string

	db      *model.UserInfo
	api     *model.UserInfo
	loadErr error
	saveErr error
	config  *schema.Configuration
}

type SaveSuite struct {
	suite.Suite
	mock *mocks.MockAutheliaCtx
}

func (s *SaveSuite) SetupTest() {
	s.mock = mocks.NewMockAutheliaCtx(s.T())
	userSession, err := s.mock.Ctx.GetSession()
	s.Assert().NoError(err)

	userSession.Username = testUsername
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	s.Assert().NoError(s.mock.Ctx.SaveSession(&userSession))
}

func (s *SaveSuite) TearDownTest() {
	s.mock.Close()
}

func (s *SaveSuite) TestShouldReturnError500WhenNoBodyProvided() {
	s.mock.Ctx.Request.SetBody(nil)
	MethodPreferencePOST(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred parsing the second factor method preference request body", "unable to parse body: unexpected end of JSON input")
	assert.Equal(s.T(), logrus.ErrorLevel, s.mock.Hook.LastEntry().Level)
}

func (s *SaveSuite) TestShouldReturnError500WhenMalformedBodyProvided() {
	s.mock.Ctx.Request.SetBody([]byte("{\"method\":\"abc\""))
	MethodPreferencePOST(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred parsing the second factor method preference request body", "unable to parse body: unexpected end of JSON input")
	assert.Equal(s.T(), logrus.ErrorLevel, s.mock.Hook.LastEntry().Level)
}

func (s *SaveSuite) TestShouldReturnError500WhenBadBodyProvided() {
	s.mock.Ctx.Request.SetBody([]byte("{\"weird_key\":\"abc\"}"))
	MethodPreferencePOST(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred parsing the second factor method preference request body", "unable to validate body: method: non zero value required")
	assert.Equal(s.T(), logrus.ErrorLevel, s.mock.Hook.LastEntry().Level)
}

func (s *SaveSuite) TestShouldReturnError500WhenBadMethodProvided() {
	s.mock.Ctx.Request.SetBody([]byte("{\"method\":\"abc\"}"))
	MethodPreferencePOST(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred setting the second factor method preference as the method 'abc' is unknown or unavailable, it should be one of totp, webauthn, mobile_push", "")
	assert.Equal(s.T(), logrus.ErrorLevel, s.mock.Hook.LastEntry().Level)
}

func (s *SaveSuite) TestShouldReturnError500WhenDatabaseFailsToSave() {
	s.mock.Ctx.Request.SetBody([]byte("{\"method\":\"webauthn\"}"))
	s.mock.StorageMock.EXPECT().
		SavePreferred2FAMethod(s.mock.Ctx, gomock.Eq("john"), gomock.Eq("webauthn")).
		Return(fmt.Errorf("Failure"))

	MethodPreferencePOST(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), messageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred saving the new preferred second factor method", "Failure")
	assert.Equal(s.T(), logrus.ErrorLevel, s.mock.Hook.LastEntry().Level)
}

func (s *SaveSuite) TestShouldReturn200WhenMethodIsSuccessfullySaved() {
	s.mock.Ctx.Request.SetBody([]byte("{\"method\":\"webauthn\"}"))
	s.mock.StorageMock.EXPECT().
		SavePreferred2FAMethod(s.mock.Ctx, gomock.Eq("john"), gomock.Eq("webauthn")).
		Return(nil)

	MethodPreferencePOST(s.mock.Ctx)

	assert.Equal(s.T(), fasthttp.StatusOK, s.mock.Ctx.Response.StatusCode())
}
