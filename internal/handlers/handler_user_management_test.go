// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/templates"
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
		{
			Name: "ShouldMintTokenWithAdminAction",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				var stored model.IdentityVerification

				mock.StorageMock.EXPECT().SaveIdentityVerification(mock.Ctx, gomock.Any()).
					DoAndReturn(func(_ context.Context, verification model.IdentityVerification) error {
						stored = verification

						return nil
					})
				mock.NotifierMock.EXPECT().
					Send(gomock.Eq(mock.Ctx), gomock.Any(), gomock.Eq("Reset your password"), gomock.Any(), gomock.Any()).
					DoAndReturn(func(_ context.Context, _ mail.Address, _ string, _ any, data any) error {
						values, ok := data.(templates.EmailIdentityVerificationJWTValues)
						require.True(t, ok)

						link, err := url.Parse(values.LinkURL)
						require.NoError(t, err)

						assert.Equal(t, "/reset-password/step2", link.Path)

						claims := &model.IdentityVerificationClaim{}

						_, err = jwt.ParseWithClaims(link.Query().Get("token"), claims, func(token *jwt.Token) (any, error) {
							return []byte("secret"), nil
						}, jwt.WithoutClaimsValidation())
						require.NoError(t, err)

						assert.Equal(t, ActionAdminResetPassword, claims.Action)
						assert.Equal(t, "john", claims.Username)
						assert.Equal(t, ActionAdminResetPassword, stored.Action)
						assert.Equal(t, "john", stored.Username)
						assert.Equal(t, claims.ID, stored.JTI.String())

						return nil
					})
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

func TestNewUserPOST(t *testing.T) {
	testCases := []struct {
		Name   string
		Setup  func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldReturnBadRequestWhenUserInvalid",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().
					AddUser(gomock.Any()).
					Return(fmt.Errorf("%w for user 'john': failed to convert extra attribute 'count': invalid integer value: 1.5", authentication.ErrUserInvalid))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Error occurred creating user 'john'", map[string]any{
					"error": "user details are invalid for user 'john': failed to convert extra attribute 'count': invalid integer value: 1.5",
				})
			},
		},
		{
			Name: "ShouldReturnBadRequestWhenGroupDoesNotExist",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"john","password":"apple123","groups":["ghost"]}`)

				mock.UserProviderMock.EXPECT().ListGroups().Return([]string{"admins"}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupNotFound, fasthttp.StatusBadRequest)
			},
		},
		{
			Name: "ShouldReturnInternalServerErrorWhenGroupsCannotBeListed",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"john","password":"apple123","groups":["admins"]}`)

				mock.UserProviderMock.EXPECT().ListGroups().Return(nil, fmt.Errorf("backend down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageOperationFailed, fasthttp.StatusInternalServerError)
			},
		},
		{
			Name: "ShouldAcceptExistingGroups",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"john","password":"apple123","groups":["admins"]}`)

				mock.UserProviderMock.EXPECT().ListGroups().Return([]string{"admins"}, nil)
				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().AddUser(gomock.Any()).Return(authentication.ErrUserInvalid)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserInvalid, fasthttp.StatusBadRequest)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})
			mock.Ctx.Request.SetBodyString(`{"username":"john","password":"apple123","mail":"john@example.com","extra":{"count":1.5}}`)

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			NewUserPOST(mock.Ctx)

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
		{
			Name: "ShouldReturnBadRequestWhenUserInvalid",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.QueryArgs().Set("update_mask", "given_name")
				mock.Ctx.Request.SetBodyString(`{"given_name":"Johnny"}`)

				mock.UserProviderMock.EXPECT().
					GetUser("john").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				mock.UserProviderMock.EXPECT().
					GetSupportedAttributes().
					Return(map[string]authentication.UserManagementAttributeMetadata{"given_name": {Type: authentication.Text}}).
					AnyTimes()
				mock.UserProviderMock.EXPECT().ValidatePartialUpdate(gomock.Any(), []string{"given_name"}).Return(nil)
				mock.UserProviderMock.EXPECT().
					UpdateUserWithMask("john", gomock.Any(), []string{"given_name"}).
					Return(fmt.Errorf("%w for user 'john': error loading authentication database: email 'x@example.com' is also a username which isn't allowed when email search is enabled", authentication.ErrUserInvalid))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Error occurred updating user 'john'", map[string]any{
					"error": "user details are invalid for user 'john': error loading authentication database: email 'x@example.com' is also a username which isn't allowed when email search is enabled",
				})
			},
		},
		{
			Name: "ShouldReturnBadRequestWhenGroupDoesNotExist",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchGroupsSetup(mock)

				mock.UserProviderMock.EXPECT().ListGroups().Return([]string{"admins"}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupNotFound, fasthttp.StatusBadRequest)
			},
		},
		{
			Name: "ShouldReturnInternalServerErrorWhenGroupsCannotBeListed",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchGroupsSetup(mock)

				mock.UserProviderMock.EXPECT().ListGroups().Return(nil, fmt.Errorf("backend down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageOperationFailed, fasthttp.StatusInternalServerError)
			},
		},
		{
			Name: "ShouldAcceptExistingGroups",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchGroupsSetup(mock)

				mock.Ctx.Request.SetBodyString(`{"groups":["admins"]}`)

				mock.UserProviderMock.EXPECT().ListGroups().Return([]string{"admins"}, nil)
				mock.UserProviderMock.EXPECT().ValidatePartialUpdate(gomock.Any(), []string{"groups"}).Return(nil)
				mock.UserProviderMock.EXPECT().UpdateUserWithMask("john", gomock.Any(), []string{"groups"}).Return(authentication.ErrUserInvalid)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserInvalid, fasthttp.StatusBadRequest)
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
	cookies := map[string][]byte{}

	destroyed := 0

	bodyOK := `{"status":"OK"}`
	bodyForbidden := `{"status":"KO","code":"user_self_password_change_forbidden","message":"An administrator cannot change their own password here. Use the password change in the user settings."}`
	password := `{"password":"Sup3rS3cret!Passw0rd"}`

	john := func(emails ...string) *authentication.UserDetailsExtended {
		return &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john", DisplayName: "John", Emails: emails}}
	}

	testCases := []struct {
		Name       string
		Username   string
		NoUsername bool
		Disabled   bool
		Body       string
		Setup      func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert     func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name:       "ShouldRequireUsername",
			NoUsername: true,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUsernameRequired, fasthttp.StatusBadRequest)
			},
		},
		{
			Name: "ShouldRejectInvalidBody",
			Body: "not json",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessagePasswordChangeFailed)
			},
		},
		{
			Name: "ShouldRejectWeakPassword",
			Body: `{"password":"a"}`,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessagePasswordPolicy, fasthttp.StatusBadRequest)
			},
		},
		{
			Name: "ShouldReturnNotFoundForUnknownUser",
			Body: password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(nil, authentication.ErrUserNotFound)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert404KO(t, middlewares.ErrorMessageUserNotFound)
			},
		},
		{
			Name: "ShouldReturnErrorWhenUserLookupFails",
			Body: password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(nil, errors.New("backend unavailable"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessagePasswordChangeFailed)
			},
		},
		{
			Name: "ShouldReturnWeakWhenBackendRejectsComplexity",
			Body: password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(errors.New("0000052D"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessagePasswordPolicy, fasthttp.StatusBadRequest)
			},
		},
		{
			Name: "ShouldNotDestroySessionsWhenChangeFails",
			Body: password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(errors.New("backend unavailable"))

				mock.Ctx.Providers.Session = &failingSessionProvider{Provider: mock.Ctx.Providers.Session, calls: &destroyed}
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageOperationFailed)

				assert.Equal(t, 0, destroyed)
			},
		},
		{
			Name: "ShouldChangePasswordWithoutNotifyingUserWithoutEmail",
			Body: password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldChangePasswordByCanonicalNameAndNotifyUser",
			Username: "john@example.com",
			Body:     password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john@example.com").Return(john("john@example.com"), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)
				mock.NotifierMock.EXPECT().
					Send(gomock.Eq(mock.Ctx), gomock.Any(), gomock.Eq("Password changed successfully"), gomock.Any(), gomock.Any()).
					Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldAnswerOKWhenNotifierFails",
			Body: password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(john("john@example.com"), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)
				mock.NotifierMock.EXPECT().
					Send(gomock.Eq(mock.Ctx), gomock.Any(), gomock.Eq("Password changed successfully"), gomock.Any(), gomock.Any()).
					Return(errors.New("no notif"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldDestroyTargetSessions",
			Body: password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				for _, s := range []struct{ domain, username string }{{"example.com", "john"}, {"example2.com", "john"}, {"example2.com", "fred"}, {"example.com", "admin"}} {
					strategy, err := mock.Ctx.Providers.Session.GetStrategy(s.domain)
					require.NoError(t, err)

					ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, mock.Ctx.Configuration, mock.Ctx.Providers)

					userSession := strategy.New(s.username)

					require.NoError(t, strategy.Save(ctx, &userSession))

					cookies[s.domain+"/"+s.username] = ctx.Request.Header.Cookie(strategy.GetConfig().Name)
				}

				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))

				for _, expected := range []struct{ domain, username, actual string }{{"example.com", "john", ""}, {"example2.com", "john", ""}, {"example2.com", "fred", "fred"}, {"example.com", "admin", "admin"}} {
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
			Name: "ShouldAnswerOKAndLogErrorWhenSessionDestructionFails",
			Body: password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)

				mock.Ctx.Providers.Session = &failingSessionProvider{Provider: mock.Ctx.Providers.Session, calls: &destroyed}
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))
				assert.Equal(t, 1, destroyed)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "User's password was changed but some of their sessions could not be destroyed", map[string]any{
					"username":       "john",
					"admin_username": "admin",
					"error":          "sessions not destroyed",
				})
			},
		},
		{
			Name:     "ShouldChangePasswordWhenUserPasswordChangeDisabled",
			Body:     password,
			Disabled: true,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldRefuseOwnAccount",
			Username: "admin",
			Body:     password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("admin").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "admin", Emails: []string{"admin@example.com"}}}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyForbidden, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldRefuseOwnAccountWhenAddressedByEmail",
			Username: "admin@example.com",
			Body:     password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("admin@example.com").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "admin", Emails: []string{"admin@example.com"}}}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyForbidden, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldRefuseOwnAccountWhenAddressedByDifferentCase",
			Username: "ADMIN",
			Body:     password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("ADMIN").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "Admin"}}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyForbidden, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldRefuseOwnAccountWhenUserPasswordChangeDisabled",
			Username: "admin",
			Body:     password,
			Disabled: true,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("admin").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "admin"}}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyForbidden, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldRefuseOwnAccountBeforeValidatingBody",
			Username: "admin",
			Body:     "",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("admin").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "admin"}}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyForbidden, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldAllowChangingAnotherAdministrator",
			Username: "root",
			Body:     password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("root").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "root", Groups: []string{"admins"}}}, nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("root", "Sup3rS3cret!Passw0rd").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			destroyed = 0

			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.AuthenticationBackend.PasswordChange.Disable = tc.Disabled
			mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{Standard: schema.PasswordPolicyStandard{Enabled: true, MinLength: 8}})

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = "admin"
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			if !tc.NoUsername {
				username := tc.Username
				if username == "" {
					username = "john"
				}

				mock.Ctx.SetUserValue("username", username)
			}

			mock.Ctx.Request.SetBodyString(tc.Body)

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

func TestValidateUpdateMask(t *testing.T) {
	testCases := []struct {
		Name      string
		Mask      []string
		Supported map[string]authentication.UserManagementAttributeMetadata
		Err       string
	}{
		{
			Name:      "ShouldAcceptSupportedField",
			Mask:      []string{"mail"},
			Supported: map[string]authentication.UserManagementAttributeMetadata{"mail": {Type: authentication.Email}},
		},
		{
			Name: "ShouldAcceptAddressSubfield",
			Mask: []string{"address.street_address", "address.locality", "address.region", "address.postal_code", "address.country"},
		},
		{
			Name: "ShouldRejectUnknownAddressSubfield",
			Mask: []string{"address.unknown"},
			Err:  "field 'address.unknown' is not a valid address field. Valid address fields: street_address, locality, region, postal_code, country",
		},
		{
			Name: "ShouldRejectNonAddressAttributeAsAddressSubfield",
			Mask: []string{"address.mail"},
			Err:  "field 'address.mail' is not a valid address field. Valid address fields: street_address, locality, region, postal_code, country",
		},
		{
			Name:      "ShouldRejectUsername",
			Mask:      []string{"username"},
			Supported: map[string]authentication.UserManagementAttributeMetadata{"username": {Type: authentication.Text}},
			Err:       "field 'username' is not a modifiable field",
		},
		{
			Name:      "ShouldRejectPassword",
			Mask:      []string{"password"},
			Supported: map[string]authentication.UserManagementAttributeMetadata{"password": {Type: authentication.Password}},
			Err:       "field 'password' is not a modifiable field",
		},
		{
			Name:      "ShouldRejectUnsupportedField",
			Mask:      []string{"nickname"},
			Supported: map[string]authentication.UserManagementAttributeMetadata{"mail": {Type: authentication.Email}},
			Err:       "field 'nickname' is not a valid or modifiable field. Supported fields: mail",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			err := validateUpdateMask(tc.Mask, tc.Supported)

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}
		})
	}
}

type failingSessionProvider struct {
	session.Provider

	calls *int
}

func (p *failingSessionProvider) DestroyByUsername(_ context.Context, _ string, _ ...string) error {
	*p.calls++

	return errors.New("sessions not destroyed")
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

func patchGroupsSetup(mock *mocks.MockAutheliaCtx) {
	mock.Ctx.QueryArgs().Set("update_mask", "groups")
	mock.Ctx.Request.SetBodyString(`{"groups":["ghost"]}`)

	mock.UserProviderMock.EXPECT().
		GetUser("john").
		Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
	mock.UserProviderMock.EXPECT().
		GetSupportedAttributes().
		Return(map[string]authentication.UserManagementAttributeMetadata{"groups": {Type: authentication.Text}}).
		AnyTimes()
}
