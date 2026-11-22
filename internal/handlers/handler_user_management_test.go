// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
)

func TestDeleteUserDELETE(t *testing.T) {
	testCases := []struct {
		Name     string
		Username string
		Setup    func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert   func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name:     "ShouldDeleteByCanonicalNameWhenAddressedByEmail",
			Username: "john@example.com",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().
					GetUser("john@example.com").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)

				mock.UserProviderMock.EXPECT().DeleteUser("john").Return(nil)

				mock.StorageMock.EXPECT().DeleteTOTPConfiguration(mock.Ctx, "john").Return(nil)
				mock.StorageMock.EXPECT().DeleteWebAuthnCredentialByUsername(mock.Ctx, "john", "").Return(nil)
				mock.StorageMock.EXPECT().DeletePreferredDuoDevice(mock.Ctx, "john").Return(nil)
				mock.StorageMock.EXPECT().DeleteUserByUsername(mock.Ctx, "john").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Empty(t, mock.Ctx.Response.Body())
			},
		},
		{
			Name:     "ShouldLogStorageCleanupFailuresAndSucceed",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().
					GetUser("john").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)

				mock.UserProviderMock.EXPECT().DeleteUser("john").Return(nil)

				mock.StorageMock.EXPECT().DeleteTOTPConfiguration(mock.Ctx, "john").Return(errors.New("totp"))
				mock.StorageMock.EXPECT().DeleteWebAuthnCredentialByUsername(mock.Ctx, "john", "").Return(errors.New("webauthn"))
				mock.StorageMock.EXPECT().DeletePreferredDuoDevice(mock.Ctx, "john").Return(errors.New("duo"))
				mock.StorageMock.EXPECT().DeleteUserByUsername(mock.Ctx, "john").Return(errors.New("metadata"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Empty(t, mock.Ctx.Response.Body())
			},
		},
		{
			Name:     "ShouldReturnNotFoundAndNotTouchStorage",
			Username: "ghost",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("ghost").Return(nil, authentication.ErrUserNotFound)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert404KO(t, middlewares.ErrorMessageUserNotFound)
			},
		},
		{
			Name:     "ShouldReturnNotFoundAndNotTouchStorageWhenDeletedConcurrently",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().
					GetUser("john").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)

				mock.UserProviderMock.EXPECT().DeleteUser("john").Return(authentication.ErrUserNotFound)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert404KO(t, middlewares.ErrorMessageUserNotFound)
			},
		},
		{
			Name:     "ShouldReturnErrorAndNotTouchStorageWhenLookupFails",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(nil, errors.New("backend unavailable"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageUserDeleteFailed)
			},
		},
		{
			Name:     "ShouldReturnErrorAndNotTouchStorageWhenProviderFails",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().
					GetUser("john").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)

				mock.UserProviderMock.EXPECT().DeleteUser("john").Return(errors.New("delete failed"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageUserDeleteFailed)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = "admin"
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			mock.Ctx.SetUserValue("username", tc.Username)

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			DeleteUserDELETE(mock.Ctx)

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestAdminResetPasswordPOST(t *testing.T) {
	testCases := []struct {
		Name   string
		Setup  func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldReturnErrorWhenNotifierFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().SaveIdentityVerification(mock.Ctx, gomock.Any()).Return(nil)
				mock.NotifierMock.EXPECT().
					Send(gomock.Eq(mock.Ctx), gomock.Any(), gomock.Eq("Reset your password"), gomock.Any(), gomock.Any()).
					Return(errors.New("no notif"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageUserPasswordResetEmailFailed)
			},
		},
		{
			Name: "ShouldReturnErrorWhenIssuerUnknown",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "http")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageUserPasswordResetEmailFailed)
			},
		},
		{
			Name: "ShouldCreateWhenMailIsSent",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().SaveIdentityVerification(mock.Ctx, gomock.Any()).Return(nil)
				mock.NotifierMock.EXPECT().
					Send(gomock.Eq(mock.Ctx), gomock.Any(), gomock.Eq("Reset your password"), gomock.Any(), gomock.Any()).
					Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusCreated, mock.Ctx.Response.StatusCode())
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret = "secret"

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = "admin"
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			mock.UserProviderMock.EXPECT().
				GetDetails("john").
				Return(&authentication.UserDetails{Username: "john", Emails: []string{"john@example.com"}}, nil)

			mock.Ctx.SetUserValue("username", "john")

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			AdminResetPasswordPOST(mock.Ctx)

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestUserManagementAttributesGet(t *testing.T) {
	testCases := []struct {
		Name   string
		Setup  func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldReturnAttributes",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetRequiredAttributes().Return([]string{"username"})
				mock.UserProviderMock.EXPECT().GetSupportedAttributes().Return(map[string]authentication.UserManagementAttributeMetadata{"username": {Type: authentication.Text}})
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK","data":{"required_attributes":["username"],"supported_attributes":{"username":{"type":"text"}}}}`, string(mock.Ctx.Response.Body()))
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

			UserManagementAttributesGet(mock.Ctx)

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestChangeUserPATCH(t *testing.T) {
	testCases := []struct {
		Name   string
		Setup  func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldRejectMissingUpdateMask",
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUpdateMaskInvalid, fasthttp.StatusBadRequest)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = "admin"
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			mock.Ctx.SetUserValue("username", "john")

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			ChangeUserPATCH(mock.Ctx)

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestAdminChangePasswordPOST(t *testing.T) {
	testCases := []struct {
		Name   string
		Setup  func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldRejectInvalidBody",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString("not json")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessagePasswordChangeFailed)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = "admin"
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			mock.Ctx.SetUserValue("username", "john")

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			AdminChangePasswordPOST(mock.Ctx)

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}
