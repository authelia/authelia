// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
)

func TestDeleteUserDELETE(t *testing.T) {
	cookies := map[string][]byte{}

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

				expectDeleteUserData(mock, "john")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Empty(t, mock.Ctx.Response.Body())
			},
		},
		{
			Name:     "ShouldRemoveAllUserState",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				ip := model.NewNullIP(mock.Ctx.RemoteIP())

				gomock.InOrder(
					mock.UserProviderMock.EXPECT().
						GetUser("john").
						Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil),
					mock.UserProviderMock.EXPECT().DeleteUser("john").Return(nil),
					mock.StorageMock.EXPECT().DeleteTOTPConfiguration(mock.Ctx, "john").Return(nil),
					mock.StorageMock.EXPECT().DeleteWebAuthnCredentialByUsername(mock.Ctx, "john", "").Return(nil),
					mock.StorageMock.EXPECT().DeleteWebAuthnUsersByUsername(mock.Ctx, "john").Return(nil),
					mock.StorageMock.EXPECT().DeletePreferredDuoDevice(mock.Ctx, "john").Return(nil),
					mock.StorageMock.EXPECT().RevokeRecoveryCodesByUsername(mock.Ctx, "john", ip).Return(nil),
					mock.StorageMock.EXPECT().LoadExternalIdentityLinksByUsername(mock.Ctx, "john").Return([]model.ExternalIdentityLink{{ID: 3}, {ID: 9}}, nil),
					mock.StorageMock.EXPECT().DeleteExternalIdentityLink(mock.Ctx, "john", 3).Return(nil),
					mock.StorageMock.EXPECT().DeleteExternalIdentityLink(mock.Ctx, "john", 9).Return(nil),
					mock.StorageMock.EXPECT().RevokeOAuth2SessionsByUsername(mock.Ctx, "john").Return(nil),
					mock.StorageMock.EXPECT().DeleteUserPreferencesByUsername(mock.Ctx, "john").Return(nil),
					mock.StorageMock.EXPECT().DeleteUserByUsername(mock.Ctx, "john").Return(nil),
				)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Empty(t, mock.Ctx.Response.Body())

				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "User was deleted by admin", map[string]any{"username": "john", "admin_username": "admin"})
			},
		},
		{
			Name:     "ShouldRevokeOAuth2State",
			Username: "john@example.com",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				ip := model.NewNullIP(mock.Ctx.RemoteIP())

				gomock.InOrder(
					mock.UserProviderMock.EXPECT().
						GetUser("john@example.com").
						Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil),
					mock.UserProviderMock.EXPECT().DeleteUser("john").Return(nil),
					mock.StorageMock.EXPECT().DeleteTOTPConfiguration(mock.Ctx, "john").Return(nil),
					mock.StorageMock.EXPECT().DeleteWebAuthnCredentialByUsername(mock.Ctx, "john", "").Return(nil),
					mock.StorageMock.EXPECT().DeleteWebAuthnUsersByUsername(mock.Ctx, "john").Return(nil),
					mock.StorageMock.EXPECT().DeletePreferredDuoDevice(mock.Ctx, "john").Return(nil),
					mock.StorageMock.EXPECT().RevokeRecoveryCodesByUsername(mock.Ctx, "john", ip).Return(nil),
					mock.StorageMock.EXPECT().LoadExternalIdentityLinksByUsername(mock.Ctx, "john").Return(nil, nil),
					mock.StorageMock.EXPECT().RevokeOAuth2SessionsByUsername(mock.Ctx, "john").Return(errors.New("error revoking oauth2 consent sessions for user 'john': boom")),
					mock.StorageMock.EXPECT().DeleteUserPreferencesByUsername(mock.Ctx, "john").Return(nil),
					mock.StorageMock.EXPECT().DeleteUserByUsername(mock.Ctx, "john").Return(nil),
				)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserDeleteIncomplete, fasthttp.StatusMultiStatus)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "User was deleted but some of their data could not be removed", map[string]any{
					"username":       "john",
					"admin_username": "admin",
					"error":          "error revoking the OAuth 2.0 sessions: error revoking oauth2 consent sessions for user 'john': boom",
				})
			},
		},
		{
			Name:     "ShouldDestroySessionsOnEveryDomain",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				for _, session := range []struct{ domain, username string }{{"example.com", "john"}, {"example2.com", "john"}, {"example2.com", "fred"}} {
					strategy, err := mock.Ctx.Providers.Session.GetStrategy(session.domain)
					require.NoError(t, err)

					ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, mock.Ctx.Configuration, mock.Ctx.Providers)

					userSession := strategy.New(session.username)

					require.NoError(t, strategy.Save(ctx, &userSession))

					cookies[session.domain+"/"+session.username] = ctx.Request.Header.Cookie(strategy.GetConfig().Name)
				}

				mock.UserProviderMock.EXPECT().
					GetUser("john").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)

				mock.UserProviderMock.EXPECT().DeleteUser("john").Return(nil)

				expectDeleteUserData(mock, "john")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Empty(t, mock.Ctx.Response.Body())

				for _, expected := range []struct{ domain, username, actual string }{{"example.com", "john", ""}, {"example2.com", "john", ""}, {"example2.com", "fred", "fred"}} {
					strategy, err := mock.Ctx.Providers.Session.GetStrategy(expected.domain)
					require.NoError(t, err)

					ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, mock.Ctx.Configuration, mock.Ctx.Providers)

					ctx.Request.Header.SetCookieBytesKV([]byte(strategy.GetConfig().Name), cookies[expected.domain+"/"+expected.username])

					userSession, err := strategy.Get(ctx)
					require.NoError(t, err)

					assert.Equal(t, expected.actual, userSession.Username)
				}
			},
		},
		{
			Name:     "ShouldReturnMultiStatusWhenCleanupFails",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				ip := model.NewNullIP(mock.Ctx.RemoteIP())

				mock.UserProviderMock.EXPECT().
					GetUser("john").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)

				mock.UserProviderMock.EXPECT().DeleteUser("john").Return(nil)

				mock.StorageMock.EXPECT().DeleteTOTPConfiguration(mock.Ctx, "john").Return(errors.New("totp"))
				mock.StorageMock.EXPECT().DeleteWebAuthnCredentialByUsername(mock.Ctx, "john", "").Return(nil)
				mock.StorageMock.EXPECT().DeleteWebAuthnUsersByUsername(mock.Ctx, "john").Return(nil)
				mock.StorageMock.EXPECT().DeletePreferredDuoDevice(mock.Ctx, "john").Return(nil)
				mock.StorageMock.EXPECT().RevokeRecoveryCodesByUsername(mock.Ctx, "john", ip).Return(nil)
				mock.StorageMock.EXPECT().LoadExternalIdentityLinksByUsername(mock.Ctx, "john").Return(nil, nil)
				mock.StorageMock.EXPECT().RevokeOAuth2SessionsByUsername(mock.Ctx, "john").Return(nil)
				mock.StorageMock.EXPECT().DeleteUserPreferencesByUsername(mock.Ctx, "john").Return(nil)
				mock.StorageMock.EXPECT().DeleteUserByUsername(mock.Ctx, "john").Return(errors.New("metadata"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserDeleteIncomplete, fasthttp.StatusMultiStatus)
				assert.Equal(t, `{"status":"KO","code":"user_delete_incomplete","message":"The user has been deleted but some of their data could not be removed."}`, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "User was deleted but some of their data could not be removed", map[string]any{
					"username":       "john",
					"admin_username": "admin",
					"error":          "error deleting the TOTP configuration: totp\nerror deleting the metadata: metadata",
				})
				mock.AssertLogEntryAdvanced(t, 1, logrus.InfoLevel, "User was deleted by admin", map[string]any{"username": "john", "admin_username": "admin"})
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

func expectDeleteUserData(mock *mocks.MockAutheliaCtx, username string) {
	mock.StorageMock.EXPECT().DeleteTOTPConfiguration(mock.Ctx, username).Return(nil)
	mock.StorageMock.EXPECT().DeleteWebAuthnCredentialByUsername(mock.Ctx, username, "").Return(nil)
	mock.StorageMock.EXPECT().DeleteWebAuthnUsersByUsername(mock.Ctx, username).Return(nil)
	mock.StorageMock.EXPECT().DeletePreferredDuoDevice(mock.Ctx, username).Return(nil)
	mock.StorageMock.EXPECT().RevokeRecoveryCodesByUsername(mock.Ctx, username, model.NewNullIP(mock.Ctx.RemoteIP())).Return(nil)
	mock.StorageMock.EXPECT().LoadExternalIdentityLinksByUsername(mock.Ctx, username).Return(nil, nil)
	mock.StorageMock.EXPECT().RevokeOAuth2SessionsByUsername(mock.Ctx, username).Return(nil)
	mock.StorageMock.EXPECT().DeleteUserPreferencesByUsername(mock.Ctx, username).Return(nil)
	mock.StorageMock.EXPECT().DeleteUserByUsername(mock.Ctx, username).Return(nil)
}
