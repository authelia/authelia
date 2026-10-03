// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-ldap/ldap/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/templates"
)

func TestDeleteUserDELETE(t *testing.T) {
	cookies := map[string][]byte{}

	destroyed := 0

	var rp *testBackChannelLogoutRP

	testCases := []struct {
		Name     string
		Username string
		Setup    func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert   func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name:     "ShouldRefuseSelfDelete",
			Username: "admin",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().
					GetUser("admin").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "admin"}}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"KO","code":"user_self_delete_forbidden","message":"An administrator cannot delete their own account."}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldRefuseSelfDeleteWhenAddressedByEmail",
			Username: "Admin@example.com",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().
					GetUser("Admin@example.com").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "Admin"}}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert403KO(t, middlewares.ErrorMessageUserSelfDeleteForbidden)
			},
		},
		{
			Name:     "ShouldDeleteByCanonicalNameWhenAddressedByEmail",
			Username: "john@example.com",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().
					GetUser("john@example.com").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)

				mock.UserProviderMock.EXPECT().DeleteUser("john").Return(nil)

				expectDeleteUserData(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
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
					mock.StorageMock.EXPECT().DeleteIdentityVerificationsByUsername(mock.Ctx, "john").Return(nil),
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
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "User was deleted by admin", map[string]any{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0"})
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
					mock.StorageMock.EXPECT().DeleteIdentityVerificationsByUsername(mock.Ctx, "john").Return(nil),
					mock.StorageMock.EXPECT().LoadExternalIdentityLinksByUsername(mock.Ctx, "john").Return(nil, nil),
					mock.StorageMock.EXPECT().RevokeOAuth2SessionsByUsername(mock.Ctx, "john").Return(errors.New("error revoking oauth2 consent sessions for user 'john': boom")),
					mock.StorageMock.EXPECT().DeleteUserPreferencesByUsername(mock.Ctx, "john").Return(nil),
					mock.StorageMock.EXPECT().DeleteUserByUsername(mock.Ctx, "john").Return(nil),
				)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusMultiStatus, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK","code":"user_delete_incomplete","message":"The user has been deleted but some of their data could not be removed."}`, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "User was deleted but some of their data could not be removed", map[string]any{
					"username":  "john",
					"admin":     "admin",
					"remote_ip": "0.0.0.0",
					"error":     "error revoking the OAuth 2.0 sessions: error revoking oauth2 consent sessions for user 'john': boom",
				})
			},
		},
		{
			Name:     "ShouldReturnMultiStatusWhenOnlySessionDestroyFails",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Providers.Session = &failingSessionProvider{Provider: mock.Ctx.Providers.Session, calls: &destroyed}

				mock.UserProviderMock.EXPECT().
					GetUser("john").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)

				mock.UserProviderMock.EXPECT().DeleteUser("john").Return(nil)

				expectDeleteUserData(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, 1, destroyed)
				assert.Equal(t, fasthttp.StatusMultiStatus, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK","code":"user_delete_incomplete","message":"The user has been deleted but some of their data could not be removed."}`, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "User was deleted but some of their data could not be removed", map[string]any{
					"username":  "john",
					"admin":     "admin",
					"remote_ip": "0.0.0.0",
					"error":     "sessions not destroyed",
				})
				mock.AssertLogEntryAdvanced(t, 1, logrus.InfoLevel, "User was deleted by admin", map[string]any{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0"})
			},
		},
		{
			Name:     "ShouldEndTheOpenIDConnectSessions",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				rp = setupTestUserManagementOIDCLogout(t, mock, false)

				mock.UserProviderMock.EXPECT().
					GetUser("john").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)

				mock.UserProviderMock.EXPECT().DeleteUser("john").Return(nil)

				expectDeleteUserData(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				oidcBackChannelLogoutDeliveries.Wait()

				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
				assert.Len(t, rp.Received(), 1)
			},
		},
		{
			Name:     "ShouldDestroyTheSessionsBeforeEndingTheOpenIDConnectSessions",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setupTestOIDCLogoutProvider(t, mock)

				mock.UserProviderMock.EXPECT().
					GetUser("john").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)

				mock.UserProviderMock.EXPECT().DeleteUser("john").Return(nil)

				before := destroyed

				mock.Ctx.Providers.Session = &failingSessionProvider{Provider: mock.Ctx.Providers.Session, calls: &destroyed}

				mock.StorageMock.EXPECT().LoadOAuth2SessionIDsByUsername(gomock.Any(), "john").DoAndReturn(func(_ context.Context, _ string) ([]model.OAuth2SessionID, error) {
					assert.Equal(t, before+1, destroyed)

					return nil, nil
				})

				expectDeleteUserData(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusMultiStatus, mock.Ctx.Response.StatusCode())
			},
		},
		{
			Name:     "ShouldReturnMultiStatusWhenTheOpenIDConnectSessionsCanNotBeEnded",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				rp = setupTestUserManagementOIDCLogout(t, mock, true)

				mock.UserProviderMock.EXPECT().
					GetUser("john").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)

				mock.UserProviderMock.EXPECT().DeleteUser("john").Return(nil)

				expectDeleteUserData(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				oidcBackChannelLogoutDeliveries.Wait()

				assert.Equal(t, fasthttp.StatusMultiStatus, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK","code":"user_delete_incomplete","message":"The user has been deleted but some of their data could not be removed."}`, string(mock.Ctx.Response.Body()))
				assert.Empty(t, rp.Received())

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "User was deleted but some of their data could not be removed", map[string]any{
					"username":  "john",
					"admin":     "admin",
					"remote_ip": "0.0.0.0",
					"error":     "error ending the OpenID Connect sessions",
				})
			},
		},
		{
			Name:     "ShouldDestroySessionsOnEveryDomain",
			Username: "john",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				for _, s := range []struct{ domain, username string }{{"example.com", "john"}, {"example2.com", "john"}, {"example2.com", "fred"}} {
					strategy, err := mock.Ctx.Providers.Session.GetStrategy(s.domain)
					require.NoError(t, err)

					ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, mock.Ctx.Configuration, mock.Ctx.Providers)

					userSession := strategy.New(s.username)

					require.NoError(t, strategy.Save(ctx, &userSession))

					cookies[t.Name()+"/"+s.domain+"/"+s.username] = ctx.Request.Header.Cookie(session.SessionCookieName(strategy.GetConfig().Name))
				}

				mock.UserProviderMock.EXPECT().
					GetUser("john").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)

				mock.UserProviderMock.EXPECT().DeleteUser("john").Return(nil)

				expectDeleteUserData(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))

				for _, expected := range []struct{ domain, username, actual string }{{"example.com", "john", ""}, {"example2.com", "john", ""}, {"example2.com", "fred", "fred"}} {
					strategy, err := mock.Ctx.Providers.Session.GetStrategy(expected.domain)
					require.NoError(t, err)

					ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, mock.Ctx.Configuration, mock.Ctx.Providers)

					ctx.Request.Header.SetCookieBytesKV([]byte(session.SessionCookieName(strategy.GetConfig().Name)), cookies[t.Name()+"/"+expected.domain+"/"+expected.username])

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
				mock.StorageMock.EXPECT().DeleteIdentityVerificationsByUsername(mock.Ctx, "john").Return(nil)
				mock.StorageMock.EXPECT().LoadExternalIdentityLinksByUsername(mock.Ctx, "john").Return(nil, nil)
				mock.StorageMock.EXPECT().RevokeOAuth2SessionsByUsername(mock.Ctx, "john").Return(nil)
				mock.StorageMock.EXPECT().DeleteUserPreferencesByUsername(mock.Ctx, "john").Return(nil)
				mock.StorageMock.EXPECT().DeleteUserByUsername(mock.Ctx, "john").Return(errors.New("metadata"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusMultiStatus, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK","code":"user_delete_incomplete","message":"The user has been deleted but some of their data could not be removed."}`, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "User was deleted but some of their data could not be removed", map[string]any{
					"username":  "john",
					"admin":     "admin",
					"remote_ip": "0.0.0.0",
					"error":     "error deleting the TOTP configuration: totp\nerror deleting the metadata: metadata",
				})
				mock.AssertLogEntryAdvanced(t, 1, logrus.InfoLevel, "User was deleted by admin", map[string]any{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0"})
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
		{
			Name:     "ShouldDecodeEncodedUsernameInPath",
			Username: "john%40example.com",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().
					GetUser("john@example.com").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)

				mock.UserProviderMock.EXPECT().DeleteUser("john").Return(nil)

				expectDeleteUserData(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldRejectInvalidPathEncodingInUsername",
			Username: "jo%zzhn",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUsernameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to read the username from the path as it is not correctly encoded", map[string]any{
					"error": `invalid URL escape "%zz"`,
				})
			},
		},
		{
			Name:     "ShouldRequireUsernameInPath",
			Username: "",
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUsernameRequired, fasthttp.StatusBadRequest)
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
	bodyOK := `{"status":"OK"}`
	bodySelf := `{"status":"KO","code":"user_self_reset_forbidden","message":"An administrator cannot send themselves a password reset. Use the password change in the user settings."}`
	bodyNotFound := `{"status":"KO","code":"user_not_found","message":"User not found."}`
	bodyNoEmail := `{"status":"KO","code":"user_no_email","message":"The user has no email address. Change their password directly instead."}`
	bodyFailed := `{"status":"KO","code":"user_password_reset_email_failed","message":"Unable to send password reset email."}`

	user := func(username string, emails ...string) *authentication.UserDetailsExtended {
		return &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: username, DisplayName: "Display", Emails: emails}}
	}

	expectSend := func(t *testing.T, mock *mocks.MockAutheliaCtx, address, username, linkHost string) {
		var stored model.IdentityVerification

		mock.StorageMock.EXPECT().SaveIdentityVerification(mock.Ctx, gomock.Any()).
			DoAndReturn(func(_ context.Context, verification model.IdentityVerification) error {
				stored = verification

				return nil
			})
		mock.EventsMock.EXPECT().
			Emit(mock.Ctx, gomock.Cond(condAdminIdentityVerification(true)))
		mock.NotifierMock.EXPECT().
			Send(gomock.Eq(mock.Ctx), gomock.Any(), gomock.Eq("Reset your password"), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, to mail.Address, _ string, _ any, data any) error {
				assert.Equal(t, address, to.Address)

				values, ok := data.(templates.EmailIdentityVerificationJWTValues)
				require.True(t, ok)

				link, err := url.Parse(values.LinkURL)
				require.NoError(t, err)

				assert.Equal(t, linkHost, link.Host)
				assert.Equal(t, "/reset-password/step2", link.Path)

				claims := &model.IdentityVerificationClaim{}

				_, err = jwt.ParseWithClaims(link.Query().Get("token"), claims, func(token *jwt.Token) (any, error) {
					return []byte("secret"), nil
				}, jwt.WithoutClaimsValidation())
				require.NoError(t, err)

				assert.Equal(t, ActionAdminResetPassword, claims.Action)
				assert.Equal(t, username, claims.Username)
				assert.Equal(t, ActionAdminResetPassword, stored.Action)
				assert.Equal(t, username, stored.Username)
				assert.Equal(t, claims.ID, stored.JTI.String())

				return nil
			})
	}

	assertOK := func(t *testing.T, mock *mocks.MockAutheliaCtx) {
		assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
		assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))
	}

	assertSelf := func(t *testing.T, mock *mocks.MockAutheliaCtx) {
		assert.Equal(t, fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
		assert.Equal(t, bodySelf, string(mock.Ctx.Response.Body()))
	}

	testCases := []struct {
		Name       string
		Username   string
		NoUsername bool
		Setup      func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert     func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name:       "ShouldRequireUsername",
			NoUsername: true,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusBadRequest, mock.Ctx.Response.StatusCode())
			},
		},
		{
			Name: "ShouldSendMail",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(user("john", "john@example.com"), nil)

				expectSend(t, mock, "john@example.com", "john", "login.example.com:8080")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertOK(t, mock)

				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "User's password reset was initiated by admin", map[string]any{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0"})
			},
		},
		{
			Name: "ShouldSendMailWhenPasswordResetDisabled",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.AuthenticationBackend.PasswordReset.Disable = true

				mock.UserProviderMock.EXPECT().GetUser("john").Return(user("john", "john@example.com"), nil)

				expectSend(t, mock, "john@example.com", "john", "login.example.com:8080")
			},
			Assert: assertOK,
		},
		{
			Name: "ShouldSendMailWhenCustomURLConfigured",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.AuthenticationBackend.PasswordReset.CustomURL = url.URL{Scheme: "https", Host: "reset.example.com"}

				mock.UserProviderMock.EXPECT().GetUser("john").Return(user("john", "john@example.com"), nil)

				expectSend(t, mock, "john@example.com", "john", "login.example.com:8080")
			},
			Assert: assertOK,
		},
		{
			Name: "ShouldNotReturnTokenOrAddress",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(user("john", "john@example.com"), nil)

				expectSend(t, mock, "john@example.com", "john", "login.example.com:8080")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertOK(t, mock)

				assert.NotContains(t, string(mock.Ctx.Response.Body()), "john@example.com")
				assert.NotContains(t, string(mock.Ctx.Response.Body()), "token")
			},
		},
		{
			Name:     "ShouldUseCanonicalUsernameWhenAddressedByEmail",
			Username: "john@example.com",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john@example.com").Return(user("john", "john@example.com"), nil)

				expectSend(t, mock, "john@example.com", "john", "login.example.com:8080")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertOK(t, mock)

				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "User's password reset was initiated by admin", map[string]any{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0"})
			},
		},
		{
			Name:     "ShouldDecodeEncodedUsernameInPath",
			Username: "john%40example.com",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john@example.com").Return(user("john", "john@example.com"), nil)

				expectSend(t, mock, "john@example.com", "john", "login.example.com:8080")
			},
			Assert: assertOK,
		},
		{
			Name:     "ShouldRejectInvalidPathEncodingInUsername",
			Username: "jo%zzhn",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUsernameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to read the username from the path as it is not correctly encoded", map[string]any{
					"error": `invalid URL escape "%zz"`,
				})
			},
		},
		{
			Name:     "ShouldAllowResettingAnotherAdministrator",
			Username: "root",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				root := user("root", "root@example.com")
				root.Groups = []string{"admins"}

				mock.UserProviderMock.EXPECT().GetUser("root").Return(root, nil)

				expectSend(t, mock, "root@example.com", "root", "login.example.com:8080")
			},
			Assert: assertOK,
		},
		{
			Name:     "ShouldRefuseSelfReset",
			Username: "admin",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.UserProviderMock.EXPECT().GetUser("admin").Return(user("admin", "admin@example.com"), nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assertSelf(t, mock)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to reset password for user as it is the account of the administrator making the request", map[string]any{"admin": "admin", "username": "admin", "remote_ip": "0.0.0.0"})
			},
		},
		{
			Name:     "ShouldRefuseSelfResetWhenAddressedByEmail",
			Username: "admin@example.com",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("admin@example.com").Return(user("admin", "admin@example.com"), nil)
			},
			Assert: assertSelf,
		},
		{
			Name:     "ShouldRefuseSelfResetWhenAddressedByDifferentCase",
			Username: "ADMIN",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("ADMIN").Return(user("Admin", "admin@example.com"), nil)
			},
			Assert: assertSelf,
		},
		{
			Name:     "ShouldRefuseSelfResetBeforeCheckingEmail",
			Username: "admin",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("admin").Return(user("admin"), nil)
			},
			Assert: assertSelf,
		},
		{
			Name:     "ShouldReturnNotFound",
			Username: "missing",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.UserProviderMock.EXPECT().GetUser("missing").Return(nil, authentication.ErrUserNotFound)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusNotFound, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyNotFound, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "User 'missing' not found for password reset", nil)
			},
		},
		{
			Name: "ShouldReturnConflictWithoutEmail",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.UserProviderMock.EXPECT().GetUser("john").Return(user("john"), nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusConflict, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyNoEmail, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to reset password for user as they have no email address", map[string]any{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0"})
			},
		},
		{
			Name: "ShouldReturnErrorWhenProviderFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(nil, errors.New("backend down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusInternalServerError, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyFailed, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to retrieve specified user 'john' for password reset", map[string]any{"error": "backend down"})
			},
		},
		{
			Name: "ShouldReturnErrorWhenStorageFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(user("john", "john@example.com"), nil)
				mock.StorageMock.EXPECT().SaveIdentityVerification(mock.Ctx, gomock.Any()).Return(errors.New("no storage"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusInternalServerError, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyFailed, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldReturnErrorWhenNotifierFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(user("john", "john@example.com"), nil)
				mock.StorageMock.EXPECT().SaveIdentityVerification(mock.Ctx, gomock.Any()).Return(nil)
				mock.NotifierMock.EXPECT().
					Send(gomock.Eq(mock.Ctx), gomock.Any(), gomock.Eq("Reset your password"), gomock.Any(), gomock.Any()).
					Return(errors.New("no notif"))
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condAdminIdentityVerification(false)))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageUserPasswordResetEmailFailed)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "unable to send reset password email", map[string]any{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0"})
			},
		},
		{
			Name: "ShouldReturnErrorWhenIssuerUnknown",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "http")

				mock.UserProviderMock.EXPECT().GetUser("john").Return(user("john", "john@example.com"), nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageUserPasswordResetEmailFailed)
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

			mock.UserProviderMock.EXPECT().GetDetailsCached("admin").Return(&authentication.UserDetails{Username: "admin", DisplayName: "Admin", Emails: []string{"admin@example.com"}}, nil).AnyTimes()

			if !tc.NoUsername {
				username := tc.Username
				if username == "" {
					username = "john"
				}

				mock.Ctx.SetUserValue("username", username)
			}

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

func TestUserManagementAttributesGET(t *testing.T) {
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
				assert.Equal(t, `{"status":"OK","data":{"required_attributes":["username"],"supported_attributes":{"username":{"type":"text","multiple":false}},"username_rule":{"pattern":"^[a-zA-Z0-9._-]{1,100}$","email_pattern":"^[a-zA-Z0-9+_~!#$%&'*/=?^{|}-]+(?:\\.[a-zA-Z0-9+_~!#$%&'*/=?^{|}-]+)*@(?:[a-zA-Z0-9-]+\\.)+[a-zA-Z0-9-]+$","min_length":1,"max_length":100},"group_rule":{"pattern":"^[a-zA-Z0-9._-]([a-zA-Z0-9._ -]{0,98}[a-zA-Z0-9._-])?$","min_length":1,"max_length":100}}}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldReturnFileBackendAttributes",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Providers.UserProvider = newTestFileUserProvider(t)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK","data":{"required_attributes":["username","password","display_name","mail"],"supported_attributes":{"birthdate":{"type":"date","multiple":false},"country":{"type":"text","multiple":false},"display_name":{"type":"text","multiple":false},"family_name":{"type":"text","multiple":false},"gender":{"type":"text","multiple":false},"given_name":{"type":"text","multiple":false},"groups":{"type":"text","multiple":true},"locale":{"type":"text","multiple":false},"locality":{"type":"text","multiple":false},"mail":{"type":"email","multiple":false},"middle_name":{"type":"text","multiple":false},"nickname":{"type":"text","multiple":false},"password":{"type":"password","multiple":false},"phone_extension":{"type":"text","multiple":false},"phone_number":{"type":"tel","multiple":false},"picture":{"type":"url","multiple":false},"postal_code":{"type":"text","multiple":false},"profile":{"type":"url","multiple":false},"region":{"type":"text","multiple":false},"street_address":{"type":"text","multiple":false},"username":{"type":"text","multiple":false},"website":{"type":"url","multiple":false},"zoneinfo":{"type":"text","multiple":false}},"username_rule":{"pattern":"^[a-zA-Z0-9._-]{1,100}$","email_pattern":"^[a-zA-Z0-9+_~!#$%&'*/=?^{|}-]+(?:\\.[a-zA-Z0-9+_~!#$%&'*/=?^{|}-]+)*@(?:[a-zA-Z0-9-]+\\.)+[a-zA-Z0-9-]+$","min_length":1,"max_length":100},"group_rule":{"pattern":"^[a-zA-Z0-9._-]([a-zA-Z0-9._ -]{0,98}[a-zA-Z0-9._-])?$","min_length":1,"max_length":100}}}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldReturnLDAPBackendAttributes",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				config := schema.DefaultLDAPAuthenticationBackendConfigurationImplementationRFC2307bis

				mock.Ctx.Providers.UserProvider = authentication.NewLDAPUserProviderWithFactory(&config, false, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK","data":{"required_attributes":["username","password","family_name","mail"],"supported_attributes":{"display_name":{"type":"text","multiple":false},"family_name":{"type":"text","multiple":false},"given_name":{"type":"text","multiple":false},"groups":{"type":"groups","multiple":true},"mail":{"type":"email","multiple":false},"password":{"type":"password","multiple":false},"username":{"type":"text","multiple":false}},"username_rule":{"pattern":"^[a-zA-Z0-9._-]{1,100}$","email_pattern":"^[a-zA-Z0-9+_~!#$%&'*/=?^{|}-]+(?:\\.[a-zA-Z0-9+_~!#$%&'*/=?^{|}-]+)*@(?:[a-zA-Z0-9-]+\\.)+[a-zA-Z0-9-]+$","min_length":1,"max_length":100},"group_rule":{"pattern":"^[a-zA-Z0-9._-]([a-zA-Z0-9._ -]{0,98}[a-zA-Z0-9._-])?$","min_length":1,"max_length":100}}}`, string(mock.Ctx.Response.Body()))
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

			UserManagementAttributesGET(mock.Ctx)

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestNewUserPOST(t *testing.T) {
	bodyPolicyRejected := `{"status":"KO","code":"password_policy","message":"Your supplied password does not meet the password policy requirements."}`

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

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to create user 'john'", map[string]any{
					"error": "user details are invalid for user 'john': failed to convert extra attribute 'count': invalid integer value: 1.5",
				})
			},
		},
		{
			Name: "ShouldReturnBadRequestForEmptyBody",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString("")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageInvalidRequest, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to create user: unable to parse request body", map[string]any{
					"error": "unable to parse body: jsontext: unexpected EOF",
				})
			},
		},
		{
			Name: "ShouldReturnBadRequestForMalformedBody",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString("not json")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageInvalidRequest, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to create user: unable to parse request body", map[string]any{
					"error": "unable to parse body: jsontext: invalid character 'o' in literal null (expecting 'u') after offset 1",
				})
			},
		},
		{
			Name: "ShouldReturnBadRequestForBodyWithoutDetails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Request.SetBodyString(`{"password":"apple123"}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUsernameRequired, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to create user: the request body did not include a username", nil)
			},
		},
		{
			Name: "ShouldReturnBadRequestForEmptyObject",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUsernameRequired, fasthttp.StatusBadRequest)
			},
		},
		{
			Name: "ShouldReturnBadRequestWithoutPassword",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Request.SetBodyString(`{"username":"john","mail":"john@example.com"}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessagePasswordPolicy, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to create user 'john': the request body did not include a password", nil)
			},
		},
		{
			Name: "ShouldReturnBadRequestWithEmptyPassword",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"john","password":"","mail":"john@example.com"}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessagePasswordPolicy, fasthttp.StatusBadRequest)
			},
		},
		{
			Name: "ShouldBuildUserFromEveryProvidedAttribute",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"john","password":"apple123","display_name":"John Doe","mail":"john@example.com","common_name":"John Q Doe","given_name":"John","family_name":"Doe","middle_name":"Quincy","nickname":"Johnny","gender":"male","birthdate":"1990-01-02","phone_number":"+1 555 0100","phone_extension":"42","zoneinfo":"Australia/Melbourne","address":{"street_address":"1 Main St","locality":"Melbourne","region":"VIC","postal_code":"3000","country":"AU"},"extra":{"count":1}}`)

				expected := &authentication.UserDetailsExtended{
					GivenName:      "John",
					FamilyName:     "Doe",
					MiddleName:     "Quincy",
					CommonName:     "John Q Doe",
					Nickname:       "Johnny",
					Gender:         "male",
					Birthdate:      "1990-01-02",
					ZoneInfo:       "Australia/Melbourne",
					PhoneNumber:    "+1 555 0100",
					PhoneExtension: "42",
					Address: &authentication.UserDetailsAddress{
						StreetAddress: "1 Main St",
						Locality:      "Melbourne",
						Region:        "VIC",
						PostalCode:    "3000",
						Country:       "AU",
					},
					Extra: map[string]any{"count": float64(1)},
					UserDetails: &authentication.UserDetails{
						Username:    "john",
						DisplayName: "John Doe",
						Emails:      []string{"john@example.com"},
						Groups:      []string{},
					},
					Password: "apple123",
				}

				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Eq(expected)).Return(nil)
				mock.UserProviderMock.EXPECT().AddUser(gomock.Eq(expected)).Return(nil)
				mock.UserProviderMock.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				mock.StorageMock.EXPECT().CreateNewUserMetadata(mock.Ctx, "john").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusCreated, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldReturnBadRequestWhenProviderValidationFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(errors.New("family_name is required"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageOperationFailed, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Validation failed for new user 'john'", map[string]any{
					"error": "family_name is required",
				})
			},
		},
		{
			Name: "ShouldRejectInvalidEmail",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Request.SetBodyString(`{"username":"john","password":"apple123","mail":"not-an-email"}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserEmailInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to add user 'john': invalid email address", nil)
			},
		},
		{
			Name: "ShouldRejectMultipleEmails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Request.SetBodyString(`{"username":"john","password":"apple123","mail":["john@example.com","alt@example.com"]}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserEmailMultiple, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to add user 'john': only one email address is allowed", nil)
			},
		},
		{
			Name: "ShouldReturnBadRequestWhenPasswordDoesNotMeetPolicy",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{Standard: schema.PasswordPolicyStandard{Enabled: true, MinLength: 20}})

				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusBadRequest, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyPolicyRejected, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to create user 'john' as their password does not meet the password policy", map[string]any{
					"error": "the supplied password does not met the security policy",
				})
			},
		},
		{
			Name: "ShouldRejectPasswordTooLong",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Providers.PasswordPolicy = nil
				mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"username":"john","password":"%s","mail":"john@example.com"}`, strings.Repeat("a", passwordMaxLength+1)))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusBadRequest, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyPolicyRejected, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to create user 'john' as their password does not meet the password policy", map[string]any{
					"error": "password exceeds the maximum length of 256 bytes",
				})
			},
		},
		{
			Name: "ShouldAcceptPasswordAtMaximumLength",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"username":"john","password":"%s","mail":"john@example.com"}`, strings.Repeat("a", passwordMaxLength)))

				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().AddUser(gomock.Any()).Return(errors.New("backend down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageOperationFailed)
			},
		},
		{
			Name: "ShouldMapConstraintViolationToPasswordPolicy",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().
					AddUser(gomock.Any()).
					Return(&authentication.SetPasswordError{Err: fmt.Errorf("failed to set password for user 'john': %w", ldap.NewError(ldap.LDAPResultConstraintViolation, errors.New("password rejected")))})
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessagePasswordPolicy, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to create user 'john'", map[string]any{
					"error": "failed to set password for user 'john': LDAP Result Code 19 \"Constraint Violation\": password rejected",
				})
			},
		},
		{
			Name: "ShouldMapConstraintViolationToPasswordPolicyWhenJoinedWithRollbackError",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().
					AddUser(gomock.Any()).
					Return(errors.Join(&authentication.SetPasswordError{Err: ldap.NewError(ldap.LDAPResultConstraintViolation, errors.New("password rejected"))}, ldap.NewError(ldap.LDAPResultUnwillingToPerform, errors.New("rollback failed"))))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessagePasswordPolicy, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to create user 'john'", map[string]any{
					"error": "LDAP Result Code 19 \"Constraint Violation\": password rejected\nLDAP Result Code 53 \"Unwilling To Perform\": rollback failed",
				})
			},
		},
		{
			Name: "ShouldNotMapConstraintViolationOutsidePasswordStepToPasswordPolicy",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().
					AddUser(gomock.Any()).
					Return(fmt.Errorf("unable to create user 'john': %w", ldap.NewError(ldap.LDAPResultConstraintViolation, errors.New("attribute value too long"))))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageOperationFailed, fasthttp.StatusInternalServerError)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to create user 'john'", map[string]any{
					"error": "unable to create user 'john': LDAP Result Code 19 \"Constraint Violation\": attribute value too long",
				})
			},
		},
		{
			Name: "ShouldNotMapOtherPasswordStepFailureToPasswordPolicy",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().
					AddUser(gomock.Any()).
					Return(&authentication.SetPasswordError{Err: ldap.NewError(ldap.LDAPResultBusy, errors.New("busy"))})
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageOperationFailed, fasthttp.StatusInternalServerError)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to create user 'john'", map[string]any{
					"error": "LDAP Result Code 51 \"Busy\": busy",
				})
			},
		},
		{
			Name: "ShouldReturnConflictWhenLDAPEntryAlreadyExists",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().
					AddUser(gomock.Any()).
					Return(ldap.NewError(ldap.LDAPResultEntryAlreadyExists, errors.New("exists")))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserAlreadyExists, fasthttp.StatusConflict)
			},
		},
		{
			Name: "ShouldReturnConflictWhenUserExists",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().AddUser(gomock.Any()).Return(authentication.ErrUserExists)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserAlreadyExists, fasthttp.StatusConflict)
			},
		},
		{
			Name: "ShouldReturnInternalServerErrorWhenAddFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().AddUser(gomock.Any()).Return(errors.New("backend down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageOperationFailed)
			},
		},
		{
			Name: "ShouldReturnMultiStatusWithOKBodyWhenMetadataFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().AddUser(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				mock.StorageMock.EXPECT().CreateNewUserMetadata(mock.Ctx, "john").Return(errors.New("metadata"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusMultiStatus, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK","code":"user_create_incomplete","message":"The user has been created but metadata creation failed."}`, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "User 'john' was created but their metadata could not be created", map[string]any{
					"error": "metadata",
				})
				mock.AssertLogEntryAdvanced(t, 1, logrus.InfoLevel, "User was created by admin", map[string]any{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0"})
			},
		},
		{
			Name: "ShouldReplyOKOnSuccess",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().AddUser(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().GetUser("john").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				mock.StorageMock.EXPECT().CreateNewUserMetadata(mock.Ctx, "john").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusCreated, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "User was created by admin", map[string]any{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0"})
			},
		},
		{
			Name: "ShouldCreateMetadataUnderCanonicalUsername",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"John","password":"apple123"}`)

				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().AddUser(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().GetUser("John").Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				mock.StorageMock.EXPECT().CreateNewUserMetadata(mock.Ctx, "john").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusCreated, mock.Ctx.Response.StatusCode())
			},
		},
		{
			Name: "ShouldReturnMultiStatusWhenCanonicalUsernameLookupFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().AddUser(gomock.Any()).Return(nil)
				mock.UserProviderMock.EXPECT().GetUser("john").Return(nil, errors.New("lookup"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusMultiStatus, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK","code":"user_create_incomplete","message":"The user has been created but metadata creation failed."}`, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "User 'john' was created but their canonical username could not be retrieved to create their metadata", map[string]any{
					"error": "lookup",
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
			Name: "ShouldLogWhenGroupDoesNotExist",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Request.SetBodyString(`{"username":"john","password":"apple123","groups":["ghost"]}`)

				mock.UserProviderMock.EXPECT().ListGroups().Return([]string{"admins"}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupNotFound, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Group validation failed: group not found: 'ghost'", nil)
			},
		},
		{
			Name: "ShouldLogWhenGroupsCannotBeListed",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"john","password":"apple123","groups":["admins"]}`)

				mock.UserProviderMock.EXPECT().ListGroups().Return(nil, fmt.Errorf("backend down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageOperationFailed, fasthttp.StatusInternalServerError)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Error occurred retrieving groups", map[string]any{"error": "backend down"})
			},
		},
		{
			Name: "ShouldPassBuiltUserDataToAddUser",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"john","password":"apple123","display_name":"John Smith","mail":["john@example.com"],"groups":["admins"],"given_name":"John","family_name":"Smith","address":{"locality":"Melbourne"},"extra":{"count":1.5}}`)

				expected := &authentication.UserDetailsExtended{
					UserDetails: &authentication.UserDetails{Username: "john", DisplayName: "John Smith", Emails: []string{"john@example.com"}, Groups: []string{"admins"}},
					Password:    "apple123",
					GivenName:   "John",
					FamilyName:  "Smith",
					Address:     &authentication.UserDetailsAddress{Locality: "Melbourne"},
					Extra:       map[string]any{"count": 1.5},
				}

				mock.UserProviderMock.EXPECT().ListGroups().Return([]string{"admins"}, nil)
				mock.UserProviderMock.EXPECT().ValidateUserData(gomock.Eq(expected)).Return(nil)
				mock.UserProviderMock.EXPECT().AddUser(gomock.Eq(expected)).Return(authentication.ErrUserInvalid)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserInvalid, fasthttp.StatusBadRequest)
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
		{
			Name: "ShouldRejectInvalidUsername",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Request.SetBodyString(`{"username":"jo=hn","password":"apple123"}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUsernameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to create user 'jo=hn': the username is invalid", nil)
			},
		},
		{
			Name: "ShouldRejectSingleDotUsername",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Request.SetBodyString(`{"username":".","password":"apple123"}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUsernameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to create user '.': the username is invalid", nil)
			},
		},
		{
			Name: "ShouldRejectDoubleDotUsername",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Request.SetBodyString(`{"username":"..","password":"apple123"}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUsernameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to create user '..': the username is invalid", nil)
			},
		},
		{
			Name: "ShouldRejectUsernameWithSpace",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Request.SetBodyString(`{"username":"john doe","password":"apple123"}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUsernameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to create user 'john doe': the username is invalid", nil)
			},
		},
		{
			Name: "ShouldRejectControlCharactersInDisplayName",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Request.SetBodyString(`{"username":"john","password":"apple123","display_name":"John\nDoe"}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserDisplayNameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to create user 'john': the display name is invalid", nil)
			},
		},
		{
			Name: "ShouldRejectInvalidGroupNameOnFileBackend",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Providers.UserProvider = authentication.NewFileUserProvider(&schema.AuthenticationBackendFile{})
				mock.Ctx.Request.SetBodyString(`{"username":"john","password":"apple123","groups":["admins"," padded"]}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupNameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to create user 'john': the group name ' padded' is invalid", nil)
			},
		},
		{
			Name: "ShouldAcceptExistingDirectoryGroupWithOtherCharacters",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"john","password":"apple123","groups":["R&D"]}`)

				mock.UserProviderMock.EXPECT().ListGroups().Return([]string{"R&D"}, nil)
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

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = "admin"
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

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

func TestHandleNewUserValidationError(t *testing.T) {
	testCases := []struct {
		Name   string
		Err    error
		Assert func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldReturnOperationFailedForUntypedError",
			Err:  fmt.Errorf("unexpected"),
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageOperationFailed, fasthttp.StatusInternalServerError)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to create user 'john'", map[string]any{"error": "unexpected"})
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			handleNewUserValidationError(mock.Ctx, &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, tc.Err)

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
			Name: "ShouldRefuseSelfDemotion",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.AdminGroup = "admins"
				mock.Ctx.SetUserValue("username", "admin@example.com")
				mock.Ctx.QueryArgs().Set("update_mask", "groups")
				mock.Ctx.Request.SetBodyString(`{"groups":["dev"]}`)

				mock.UserProviderMock.EXPECT().
					GetUser("admin@example.com").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "admin", Groups: []string{"admins", "dev"}}}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert403KO(t, middlewares.ErrorMessageUserSelfDemoteForbidden)
			},
		},
		{
			Name: "ShouldRefuseSelfDemotionWhenAdminGroupDiffersByCase",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.AdminGroup = "admins"
				mock.Ctx.SetUserValue("username", "admin@example.com")
				mock.Ctx.QueryArgs().Set("update_mask", "groups")
				mock.Ctx.Request.SetBodyString(`{"groups":["Admins","dev"]}`)

				mock.UserProviderMock.EXPECT().
					GetUser("admin@example.com").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "admin", Groups: []string{"admins", "dev"}}}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert403KO(t, middlewares.ErrorMessageUserSelfDemoteForbidden)
			},
		},
		{
			Name: "ShouldAllowSelfUpdateKeepingAdminGroup",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.AdminGroup = "admins"
				mock.Ctx.SetUserValue("username", "admin@example.com")
				mock.Ctx.QueryArgs().Set("update_mask", "groups")
				mock.Ctx.Request.SetBodyString(`{"groups":["admins","dev"]}`)

				mock.UserProviderMock.EXPECT().
					GetUser("admin@example.com").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "admin", Groups: []string{"admins", "dev"}}}, nil)
				mock.UserProviderMock.EXPECT().
					GetSupportedAttributes().
					Return(map[string]authentication.UserManagementAttributeMetadata{"groups": {Type: authentication.Text}}).
					AnyTimes()
				mock.UserProviderMock.EXPECT().ListGroups().Return([]string{"admins", "dev"}, nil)
				mock.UserProviderMock.EXPECT().ValidatePartialUpdate(gomock.Any(), []string{"groups"}).Return(nil)
				mock.UserProviderMock.EXPECT().UpdateUserWithMask("admin", gomock.Any(), []string{"groups"}).Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldUseResolvedUsernameWhenPathIsEmail",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.SetUserValue("username", "john@example.com")
				mock.Ctx.QueryArgs().Set("update_mask", "given_name")
				mock.Ctx.Request.SetBodyString(`{"given_name":"Johnny"}`)

				mock.UserProviderMock.EXPECT().
					GetUser("john@example.com").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				mock.UserProviderMock.EXPECT().
					GetSupportedAttributes().
					Return(map[string]authentication.UserManagementAttributeMetadata{"given_name": {Type: authentication.Text}}).
					AnyTimes()
				mock.UserProviderMock.EXPECT().
					ValidatePartialUpdate(&authentication.UserDetailsExtended{GivenName: "Johnny", UserDetails: &authentication.UserDetails{Username: "john"}}, []string{"given_name"}).
					Return(nil)
				mock.UserProviderMock.EXPECT().
					UpdateUserWithMask("john", &authentication.UserDetailsExtended{GivenName: "Johnny", UserDetails: &authentication.UserDetails{Username: "john"}}, []string{"given_name"}).
					Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "User was modified by admin", map[string]any{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0", "fields": "given_name"})
			},
		},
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
			Name: "ShouldReturnNotFoundForUnknownUser",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.QueryArgs().Set("update_mask", "given_name")
				mock.Ctx.Request.SetBodyString(`{"given_name":"Johnny"}`)

				mock.UserProviderMock.EXPECT().GetUser("john").Return(nil, authentication.ErrUserNotFound)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert404KO(t, middlewares.ErrorMessageUserNotFound)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "User 'john' not found for modification", nil)
			},
		},
		{
			Name: "ShouldReturnErrorWhenLookupFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.QueryArgs().Set("update_mask", "given_name")
				mock.Ctx.Request.SetBodyString(`{"given_name":"Johnny"}`)

				mock.UserProviderMock.EXPECT().GetUser("john").Return(nil, errors.New("backend down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageUserModifyFailed)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to retrieve user 'john' for modification", map[string]any{
					"error": "backend down",
				})
			},
		},
		{
			Name: "ShouldReturnBadRequestForMalformedBody",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.QueryArgs().Set("update_mask", "given_name")
				mock.Ctx.Request.SetBodyString("not json")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageInvalidRequest, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to modify user 'john': unable to parse request body", map[string]any{
					"error": "unable to parse body: jsontext: invalid character 'o' in literal null (expecting 'u') after offset 1",
				})
			},
		},
		{
			Name: "ShouldReturnBadRequestForInvalidEmail",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.QueryArgs().Set("update_mask", "mail")
				mock.Ctx.Request.SetBodyString(`{"mail":"not-an-email"}`)

				mock.UserProviderMock.EXPECT().
					GetUser("john").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				mock.UserProviderMock.EXPECT().
					GetSupportedAttributes().
					Return(map[string]authentication.UserManagementAttributeMetadata{"mail": {Type: authentication.Text}}).
					AnyTimes()
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserEmailInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to modify user 'john': invalid email address", nil)
			},
		},
		{
			Name: "ShouldReturnConflictWhenEmailInUse",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchGivenNameSetup(mock)

				mock.UserProviderMock.EXPECT().
					UpdateUserWithMask("john", gomock.Any(), []string{"given_name"}).
					Return(authentication.ErrUserExists)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserAlreadyExists, fasthttp.StatusConflict)
			},
		},
		{
			Name: "ShouldReturnNotFoundWhenUserRemovedDuringUpdate",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchGivenNameSetup(mock)

				mock.UserProviderMock.EXPECT().
					UpdateUserWithMask("john", gomock.Any(), []string{"given_name"}).
					Return(authentication.ErrUserNotFound)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert404KO(t, middlewares.ErrorMessageUserNotFound)
			},
		},
		{
			Name: "ShouldReturnInternalServerErrorWhenUpdateFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchGivenNameSetup(mock)

				mock.UserProviderMock.EXPECT().
					UpdateUserWithMask("john", gomock.Any(), []string{"given_name"}).
					Return(errors.New("backend down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageUserModifyFailed)
			},
		},
		{
			Name: "ShouldReplyOKOnSuccess",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchGivenNameSetup(mock)

				mock.UserProviderMock.EXPECT().
					UpdateUserWithMask("john", gomock.Any(), []string{"given_name"}).
					Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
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
		{
			Name: "ShouldRejectControlCharactersInDisplayName",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.QueryArgs().Set("update_mask", "display_name")
				mock.Ctx.Request.SetBodyString(`{"display_name":"John\tDoe"}`)

				mock.UserProviderMock.EXPECT().
					GetUser("john").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
				mock.UserProviderMock.EXPECT().
					GetSupportedAttributes().
					Return(map[string]authentication.UserManagementAttributeMetadata{"display_name": {Type: authentication.Text}}).
					AnyTimes()
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserDisplayNameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to modify user 'john': the display name is invalid", nil)
			},
		},
		{
			Name: "ShouldRejectInvalidGroupNameOnFileBackend",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Providers.UserProvider = newTestFileUserProvider(t)
				mock.Ctx.QueryArgs().Set("update_mask", "groups")
				mock.Ctx.Request.SetBodyString(`{"groups":["admins","a,b"]}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupNameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to modify user 'john': the group name 'a,b' is invalid", nil)
			},
		},
		{
			Name: "ShouldAcceptGroupNameWithInnerSpaceOnFileBackend",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Providers.UserProvider = newTestFileUserProvider(t)
				mock.Ctx.QueryArgs().Set("update_mask", "groups")
				mock.Ctx.Request.SetBodyString(`{"groups":["my group"]}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldAcceptExistingDirectoryGroupWithOtherCharacters",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchGroupsSetup(mock)

				mock.Ctx.Request.SetBodyString(`{"groups":["R&D"]}`)

				mock.UserProviderMock.EXPECT().ListGroups().Return([]string{"R&D"}, nil)
				mock.UserProviderMock.EXPECT().ValidatePartialUpdate(gomock.Any(), []string{"groups"}).Return(nil)
				mock.UserProviderMock.EXPECT().UpdateUserWithMask("john", gomock.Any(), []string{"groups"}).Return(authentication.ErrUserInvalid)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserInvalid, fasthttp.StatusBadRequest)
			},
		},
		{
			Name: "ShouldDecodeEncodedUsernameInPath",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.SetUserValue("username", "john%40example.com")
				mock.Ctx.QueryArgs().Set("update_mask", "given_name")
				mock.Ctx.Request.SetBodyString(`{"given_name":"Johnny"}`)

				mock.UserProviderMock.EXPECT().
					GetUser("john@example.com").
					Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john@example.com"}}, nil)
				mock.UserProviderMock.EXPECT().
					GetSupportedAttributes().
					Return(map[string]authentication.UserManagementAttributeMetadata{"given_name": {Type: authentication.Text}}).
					AnyTimes()
				mock.UserProviderMock.EXPECT().ValidatePartialUpdate(gomock.Any(), []string{"given_name"}).Return(nil)
				mock.UserProviderMock.EXPECT().UpdateUserWithMask("john@example.com", gomock.Any(), []string{"given_name"}).Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			},
		},
		{
			Name: "ShouldRejectInvalidPathEncodingInUsername",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.SetUserValue("username", "jo%zzhn")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUsernameInvalid, fasthttp.StatusBadRequest)
			},
		},
		{
			Name: "ShouldClearGroupsWhenMaskedAndOmitted",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchMaskSetup(mock, "groups", `{}`, "groups")

				mock.UserProviderMock.EXPECT().ListGroups().Return([]string{"admins"}, nil)
				patchExpectUpdate(mock, &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john", Groups: []string{}}}, "groups")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldClearOptionalAttributeWhenMaskedAndOmitted",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchMaskSetup(mock, "given_name", `{}`, "given_name")
				patchExpectUpdate(mock, &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, "given_name")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			},
		},
		{
			Name: "ShouldClearExtraWhenMaskedAndOmitted",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchMaskSetup(mock, "extra.badge", `{}`, "extra.badge")
				patchExpectUpdate(mock, &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}, Extra: map[string]any{"badge": ""}}, "extra.badge")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			},
		},
		{
			Name: "ShouldSetExtraFromBody",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchMaskSetup(mock, "extra.badge", `{"extra":{"badge":"gold"}}`, "extra.badge")
				patchExpectUpdate(mock, &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}, Extra: map[string]any{"badge": "gold"}}, "extra.badge")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			},
		},
		{
			Name: "ShouldTranslateAddressFieldsForProvider",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchMaskSetup(mock, "street_address,country", `{"address":{"street_address":"1 Main St","country":"NZ"}}`, "street_address", "country")
				patchExpectUpdate(mock, &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}, Address: &authentication.UserDetailsAddress{StreetAddress: "1 Main St", Country: "NZ"}}, "address.street_address", "address.country")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			},
		},
		{
			Name: "ShouldClearAddressFieldWhenAddressOmitted",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchMaskSetup(mock, "locality", `{}`, "locality")
				patchExpectUpdate(mock, &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}, Address: &authentication.UserDetailsAddress{}}, "address.locality")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			},
		},
		{
			Name: "ShouldRejectEmptyRequiredAttribute",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				patchMaskSetup(mock, "family_name", `{"family_name":""}`, "family_name")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserAttributeRequired, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to modify user 'john': the required attribute 'family_name' can't be cleared", nil)
			},
		},
		{
			Name: "ShouldRejectEmptyDisplayName",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				patchMaskSetup(mock, "display_name", `{"display_name":""}`, "display_name")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserAttributeRequired, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to modify user 'john': the required attribute 'display_name' can't be cleared", nil)
			},
		},
		{
			Name: "ShouldRejectEmptyMail",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.UserProviderMock.EXPECT().GetRequiredAttributes().Return([]string{"username", "password", "display_name"})

				patchMaskSetup(mock, "mail", `{}`, "mail")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserAttributeRequired, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to modify user 'john': the required attribute 'mail' can't be cleared", nil)
			},
		},
		{
			Name: "ShouldRejectMultipleMails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				patchMaskSetup(mock, "mail", `{"mail":["john@example.com","johnny@example.com"]}`, "mail")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserEmailMultiple, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to modify user 'john': only one email address is supported", nil)
			},
		},
		{
			Name: "ShouldUpdateSingleMail",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchMaskSetup(mock, "mail", `{"mail":"johnny@example.com"}`, "mail")
				patchExpectUpdate(mock, &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john", Emails: []string{"johnny@example.com"}}}, "mail")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			},
		},
		{
			Name: "ShouldRejectEmptyRequiredExtra",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.UserProviderMock.EXPECT().GetRequiredAttributes().Return([]string{"username", "password", "extra.badges"})

				patchMaskSetup(mock, "extra.badges", `{"extra":{"badges":[]}}`, "extra.badges")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserAttributeRequired, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to modify user 'john': the required attribute 'extra.badges' can't be cleared", nil)
			},
		},
		{
			Name: "ShouldRejectEmptyRequiredExtraNamedWithoutPrefix",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetRequiredAttributes().Return([]string{"username", "password", "badge"})

				patchMaskSetup(mock, "extra.badge", `{"extra":{"badge":null}}`, "extra.badge")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserAttributeRequired, fasthttp.StatusBadRequest)
			},
		},
		{
			Name: "ShouldNotTreatRequiredStandardAttributeAsRequiredExtra",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetRequiredAttributes().Return([]string{"username", "password", "nickname"})

				patchMaskSetup(mock, "extra.nickname", `{}`, "extra.nickname")
				patchExpectUpdate(mock, &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}, Extra: map[string]any{"nickname": ""}}, "extra.nickname")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			},
		},
		{
			Name: "ShouldAcceptZeroForRequiredExtra",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetRequiredAttributes().Return([]string{"username", "password", "extra.level"})

				patchMaskSetup(mock, "extra.level", `{"extra":{"level":0}}`, "extra.level")
				patchExpectUpdate(mock, &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}, Extra: map[string]any{"level": float64(0)}}, "extra.level")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			},
		},
		{
			Name: "ShouldRejectUnknownMaskPath",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchMaskSetup(mock, "address.street_address", `{"address":{"street_address":"1 Main St"}}`, "street_address")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUpdateMaskInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Invalid update_mask", map[string]any{
					"error": "field 'address.street_address' is not a valid or modifiable field. Supported fields: street_address",
				})
			},
		},
		{
			Name: "ShouldRejectCommonName",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchMaskSetup(mock, "common_name", `{"common_name":"John Doe"}`, "given_name")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUpdateMaskInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Invalid update_mask", map[string]any{
					"error": "field 'common_name' is not a modifiable field",
				})
			},
		},
		{
			Name: "ShouldDeduplicateMask",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchMaskSetup(mock, " given_name,given_name, , given_name ", `{"given_name":"Johnny"}`, "given_name")
				patchExpectUpdate(mock, &authentication.UserDetailsExtended{GivenName: "Johnny", UserDetails: &authentication.UserDetails{Username: "john"}}, "given_name")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "User was modified by admin", map[string]any{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0", "fields": "given_name"})
			},
		},
		{
			Name: "ShouldLogMailOnlyChangeWithoutValues",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchMaskSetup(mock, "mail", `{"mail":"new@example.com"}`, "mail")
				patchExpectUpdate(mock, &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john", Emails: []string{"new@example.com"}}}, "mail")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "User was modified by admin", map[string]any{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0", "fields": "mail"})

				assert.Equal(t, logrus.Fields{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0", "fields": "mail"}, mock.LogEntryN(0).Data)
				assert.NotContains(t, mock.LogEntryN(0).Message, "new@example.com")
			},
		},
		{
			Name: "ShouldLogAddressAndExtraChangeWithAPINames",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchMaskSetup(mock, "locality,extra.employee_id", `{"address":{"locality":"Paris"},"extra":{"employee_id":"7"}}`, "locality", "extra.employee_id")
				patchExpectUpdate(mock, &authentication.UserDetailsExtended{
					UserDetails: &authentication.UserDetails{Username: "john"},
					Address:     &authentication.UserDetailsAddress{Locality: "Paris"},
					Extra:       map[string]any{"employee_id": "7"},
				}, "address.locality", "extra.employee_id")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "User was modified by admin", map[string]any{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0", "fields": "locality,extra.employee_id"})
			},
		},
		{
			Name: "ShouldRejectPasswordInMask",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.QueryArgs().Set("update_mask", "password")
				mock.Ctx.Request.SetBodyString(`{}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserPasswordModifyUnsupported, fasthttp.StatusBadRequest)
			},
		},
		{
			Name: "ShouldReturnBadRequestWhenPartialUpdateInvalid",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchMaskSetup(mock, "street_address", `{"address":{"street_address":"1 Main St"}}`, "street_address")

				mock.UserProviderMock.EXPECT().
					ValidatePartialUpdate(gomock.Any(), []string{"address.street_address"}).
					Return(errors.New("invalid street address"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageInvalidRequest, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Validation failed for user 'john'", map[string]any{
					"error": "invalid street address",
				})
			},
		},
		{
			Name: "ShouldReturnBadRequestWhenGroupRemovedDuringUpdate",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				patchMaskSetup(mock, "groups", `{"groups":["dev"]}`, "groups")

				mock.UserProviderMock.EXPECT().ListGroups().Return([]string{"dev"}, nil)
				mock.UserProviderMock.EXPECT().ValidatePartialUpdate(gomock.Any(), []string{"groups"}).Return(nil)
				mock.UserProviderMock.EXPECT().
					UpdateUserWithMask("john", gomock.Any(), []string{"groups"}).
					Return(fmt.Errorf("%w: 'dev'", authentication.ErrGroupNotFound))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupNotFound, fasthttp.StatusBadRequest)
			},
		},
		{
			Name: "ShouldRejectBlankMask",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.QueryArgs().Set("update_mask", " , ")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUpdateMaskInvalid, fasthttp.StatusBadRequest)
			},
		},
		{
			Name: "ShouldAcceptEveryAdvertisedPath",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Providers.UserProvider = newTestFileUserProviderWithConfig(t, &schema.AuthenticationBackendFile{
					ExtraAttributes: map[string]schema.AuthenticationBackendExtraAttribute{
						"badge": {ValueType: "string"},
						"level": {ValueType: "integer"},
					},
				})

				UserManagementAttributesGET(mock.Ctx)

				response := struct {
					Data UserManagementAttributesResponse `json:"data"`
				}{}

				require.NoError(t, json.Unmarshal(mock.Ctx.Response.Body(), &response))

				mock.Ctx.Response.Reset()

				values := map[string]any{
					"display_name":    "John Doe",
					"given_name":      "John",
					"family_name":     "Doe",
					"middle_name":     "Q",
					"nickname":        "Johnny",
					"gender":          "male",
					"birthdate":       "1990-01-01",
					"website":         "https://example.com/website",
					"profile":         "https://example.com/profile",
					"picture":         "https://example.com/picture.png",
					"zoneinfo":        "Europe/London",
					"locale":          "en-GB",
					"phone_number":    "+1 555 0100",
					"phone_extension": "123",
					"mail":            "john.doe@example.com",
					"groups":          []string{"dev"},
				}

				address := map[string]any{
					"street_address": "1 Main St",
					"locality":       "Springfield",
					"region":         "State",
					"postal_code":    "12345",
					"country":        "NZ",
				}

				extra := map[string]any{
					"badge": "gold",
					"level": 3,
				}

				var mask []string

				for _, field := range slices.Sorted(maps.Keys(response.Data.SupportedFields)) {
					if attribute, ok := authentication.LookupUserAttribute(field); ok && !attribute.Maskable {
						continue
					}

					name, isExtra := strings.CutPrefix(field, authentication.PrefixAttributeExtra)

					switch {
					case isExtra:
						require.Contains(t, extra, name)
					case address[field] != nil:
					default:
						require.Contains(t, values, field)
					}

					mask = append(mask, field)
				}

				require.Len(t, mask, 23)

				values["address"] = address
				values["extra"] = extra

				body, err := json.Marshal(values)
				require.NoError(t, err)

				mock.Ctx.QueryArgs().Set("update_mask", strings.Join(mask, ","))
				mock.Ctx.Request.SetBody(body)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))

				details, err := mock.Ctx.Providers.UserProvider.GetUser("john")
				require.NoError(t, err)

				assert.Equal(t, "John Doe", details.DisplayName)
				assert.Equal(t, []string{"john.doe@example.com"}, details.Emails)
				assert.Equal(t, []string{"dev"}, details.Groups)
				assert.Equal(t, "Q", details.MiddleName)
				assert.Equal(t, "https://example.com/website", details.GetWebsite())
				assert.Equal(t, "en-GB", details.GetLocale())
				assert.Equal(t, "1 Main St", details.GetStreetAddress())
				assert.Equal(t, "NZ", details.GetCountry())
				assert.Equal(t, map[string]any{"badge": "gold", "level": 3}, details.Extra)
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

			mock.UserProviderMock.EXPECT().GetRequiredAttributes().Return([]string{"username", "password", "family_name", "mail"}).AnyTimes()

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

	var rp *testBackChannelLogoutRP

	bodyOK := `{"status":"OK"}`
	bodyPolicyRejected := `{"status":"KO","code":"password_policy","message":"Your supplied password does not meet the password policy requirements."}`
	bodyForbidden := `{"status":"KO","code":"user_self_password_change_forbidden","message":"An administrator cannot change their own password here. Use the password change in the user settings."}`
	bodyIncomplete := `{"status":"OK","code":"user_password_change_logout_incomplete","message":"The password has been changed but some of the user's sessions could not be signed out."}`
	password := `{"password":"Sup3rS3cret!Passw0rd"}`
	everywhere := `{"password":"Sup3rS3cret!Passw0rd","logout_everywhere":true}`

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
			Name: "ShouldReturnBadRequestForMalformedBody",
			Body: "not json",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageInvalidRequest, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to change password for user: unable to parse request body", map[string]any{
					"username": "john",
					"error":    "unable to parse body: jsontext: invalid character 'o' in literal null (expecting 'u') after offset 1",
				})
			},
		},
		{
			Name: "ShouldRejectEmptyPassword",
			Body: `{"password":""}`,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessagePasswordPolicy, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to change password for user as the request body did not include a password", map[string]any{
					"username": "john",
				})
			},
		},
		{
			Name: "ShouldRejectWeakPassword",
			Body: `{"password":"a"}`,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusBadRequest, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyPolicyRejected, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldRejectPasswordTooLong",
			Body: fmt.Sprintf(`{"password":"%s"}`, strings.Repeat("a", passwordMaxLength+1)),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Providers.PasswordPolicy = nil

				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusBadRequest, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyPolicyRejected, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to change password for user as their new password was weak or empty", map[string]any{
					"username": "john",
					"error":    "password exceeds the maximum length of 256 bytes",
				})
			},
		},
		{
			Name: "ShouldAcceptPasswordAtMaximumLength",
			Body: fmt.Sprintf(`{"password":"%s"}`, strings.Repeat("a", passwordMaxLength)),
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", strings.Repeat("a", passwordMaxLength)).Return(errors.New("backend unavailable"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageOperationFailed)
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
			Body: everywhere,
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
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, false))))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldEndTheSessionsWithoutRevokingOfflineRefreshTokensWhenNotLoggingOutEverywhere",
			Body: password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				rp = setupTestUserManagementOIDCLogout(t, mock, false)

				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, false))))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				oidcBackChannelLogoutDeliveries.Wait()

				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))
				assert.Len(t, rp.Received(), 1)
			},
		},
		{
			Name: "ShouldWarnWhenTheSessionsCanNotBeDestroyedWhenNotLoggingOutEverywhere",
			Body: password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, false))))

				mock.Ctx.Providers.Session = &failingSessionProvider{Provider: mock.Ctx.Providers.Session, calls: &destroyed}
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusMultiStatus, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyIncomplete, string(mock.Ctx.Response.Body()))
				assert.Equal(t, 1, destroyed)
			},
		},
		{
			Name: "ShouldEndTheOpenIDConnectSessions",
			Body: everywhere,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				rp = setupTestUserManagementOIDCLogout(t, mock, false)

				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, false))))
				mock.StorageMock.EXPECT().RevokeOAuth2SessionsByUsername(gomock.Any(), "john").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				oidcBackChannelLogoutDeliveries.Wait()

				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))
				assert.Len(t, rp.Received(), 1)
			},
		},
		{
			Name: "ShouldWarnWhenTheRefreshTokensCanNotBeRevoked",
			Body: everywhere,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				rp = setupTestUserManagementOIDCLogout(t, mock, false)

				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, false))))
				mock.StorageMock.EXPECT().RevokeOAuth2SessionsByUsername(gomock.Any(), "john").Return(errors.New("connection refused")).Times(oidcLogoutEndAttempts)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				oidcBackChannelLogoutDeliveries.Wait()

				assert.Equal(t, fasthttp.StatusMultiStatus, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyIncomplete, string(mock.Ctx.Response.Body()))
				assert.Len(t, rp.Received(), 1)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Error occurred revoking the refresh tokens, access tokens, and remembered consent of user 'john': their access tokens and offline refresh tokens remain usable until they expire", map[string]any{
					"error": "connection refused",
				})
			},
		},
		{
			Name: "ShouldWarnWhenTheOpenIDConnectSessionsCanNotBeEnded",
			Body: everywhere,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				rp = setupTestUserManagementOIDCLogout(t, mock, true)

				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, false))))
				mock.StorageMock.EXPECT().RevokeOAuth2SessionsByUsername(gomock.Any(), "john").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				oidcBackChannelLogoutDeliveries.Wait()

				assert.Equal(t, fasthttp.StatusMultiStatus, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyIncomplete, string(mock.Ctx.Response.Body()))
				assert.Empty(t, rp.Received())

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "User's password was changed but some of their OpenID Connect sessions could not be ended", map[string]any{
					"username":  "john",
					"admin":     "admin",
					"remote_ip": "0.0.0.0",
				})
			},
		},
		{
			Name: "ShouldUpdatePasswordChangedDate",
			Body: password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.Enabled = true

				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)
				mock.StorageMock.EXPECT().UpdatePasswordChangedDateByUsername(mock.Ctx, "john", gomock.Any()).Return(nil)
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, false))))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldLogWhenPasswordChangedDateWriteFails",
			Body: password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.Enabled = true

				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)
				mock.StorageMock.EXPECT().UpdatePasswordChangedDateByUsername(mock.Ctx, "john", gomock.Any()).Return(errors.New("metadata failed"))
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, false))))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "failed to update user password changed date for user 'john'", map[string]any{"error": "metadata failed"})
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
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, true))))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldDecodeEncodedUsernameInPath",
			Username: "john%40example.com",
			Body:     password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john@example.com").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, false))))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldRejectInvalidPathEncodingInUsername",
			Username: "jo%zzhn",
			Body:     password,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageUserUsernameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to read the username from the path as it is not correctly encoded", map[string]any{
					"error": `invalid URL escape "%zz"`,
				})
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
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, false))))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldDestroyTargetSessions",
			Body: everywhere,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				for _, s := range []struct{ domain, username string }{{"example.com", "john"}, {"example2.com", "john"}, {"example2.com", "fred"}, {"example.com", "admin"}} {
					strategy, err := mock.Ctx.Providers.Session.GetStrategy(s.domain)
					require.NoError(t, err)

					ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, mock.Ctx.Configuration, mock.Ctx.Providers)

					userSession := strategy.New(s.username)

					require.NoError(t, strategy.Save(ctx, &userSession))

					cookies[t.Name()+"/"+s.domain+"/"+s.username] = ctx.Request.Header.Cookie(session.SessionCookieName(strategy.GetConfig().Name))
				}

				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, false))))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))

				for _, expected := range []struct{ domain, username, actual string }{{"example.com", "john", ""}, {"example2.com", "john", ""}, {"example2.com", "fred", "fred"}, {"example.com", "admin", "admin"}} {
					strategy, err := mock.Ctx.Providers.Session.GetStrategy(expected.domain)
					require.NoError(t, err)

					ctx := middlewares.NewAutheliaCtx(&fasthttp.RequestCtx{}, mock.Ctx.Configuration, mock.Ctx.Providers)

					ctx.Request.Header.SetCookieBytesKV([]byte(session.SessionCookieName(strategy.GetConfig().Name)), cookies[t.Name()+"/"+expected.domain+"/"+expected.username])

					userSession, err := strategy.Get(ctx)
					require.NoError(t, err)

					assert.Equal(t, expected.actual, userSession.Username)
				}
			},
		},
		{
			Name: "ShouldWarnAndLogErrorWhenSessionDestructionFails",
			Body: everywhere,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetUser("john").Return(john(), nil)
				mock.UserProviderMock.EXPECT().UpdatePassword("john", "Sup3rS3cret!Passw0rd").Return(nil)

				mock.Ctx.Providers.Session = &failingSessionProvider{Provider: mock.Ctx.Providers.Session, calls: &destroyed}
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, false))))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusMultiStatus, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyIncomplete, string(mock.Ctx.Response.Body()))
				assert.Equal(t, 1, destroyed)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "User's password was changed but some of their sessions could not be destroyed", map[string]any{
					"username":  "john",
					"admin":     "admin",
					"remote_ip": "0.0.0.0",
					"error":     "sessions not destroyed",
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
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, false))))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, bodyOK, string(mock.Ctx.Response.Body()))

				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "User's password was changed by admin", map[string]any{"admin": "admin", "username": "john", "remote_ip": "0.0.0.0"})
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
				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condActorAdministrator(condUserPassword(events.TypeAdminUserPasswordChanged, false))))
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

			mock.UserProviderMock.EXPECT().GetDetailsCached("admin").Return(&authentication.UserDetails{Username: "admin", DisplayName: "Admin", Emails: []string{"admin@example.com"}}, nil).AnyTimes()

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
			Name: "ShouldAcceptAddressFields",
			Mask: []string{"street_address", "locality", "region", "postal_code", "country"},
			Supported: map[string]authentication.UserManagementAttributeMetadata{
				"street_address": {Type: authentication.Text},
				"locality":       {Type: authentication.Text},
				"region":         {Type: authentication.Text},
				"postal_code":    {Type: authentication.Text},
				"country":        {Type: authentication.Text},
			},
		},
		{
			Name:      "ShouldAcceptExtraField",
			Mask:      []string{"extra.badge"},
			Supported: map[string]authentication.UserManagementAttributeMetadata{"extra.badge": {Type: authentication.Text}},
		},
		{
			Name:      "ShouldRejectPrefixedAddressField",
			Mask:      []string{"address.street_address"},
			Supported: map[string]authentication.UserManagementAttributeMetadata{"street_address": {Type: authentication.Text}},
			Err:       "field 'address.street_address' is not a valid or modifiable field. Supported fields: street_address",
		},
		{
			Name:      "ShouldRejectAddressObject",
			Mask:      []string{"address"},
			Supported: map[string]authentication.UserManagementAttributeMetadata{"street_address": {Type: authentication.Text}},
			Err:       "field 'address' is not a valid or modifiable field. Supported fields: street_address",
		},
		{
			Name:      "ShouldRejectExtraObject",
			Mask:      []string{"extra"},
			Supported: map[string]authentication.UserManagementAttributeMetadata{"extra.badge": {Type: authentication.Text}},
			Err:       "field 'extra' is not a valid or modifiable field. Supported fields: extra.badge",
		},
		{
			Name:      "ShouldRejectUnconfiguredExtraField",
			Mask:      []string{"extra.level"},
			Supported: map[string]authentication.UserManagementAttributeMetadata{"extra.badge": {Type: authentication.Text}},
			Err:       "field 'extra.level' is not a valid or modifiable field. Supported fields: extra.badge",
		},
		{
			Name:      "ShouldRejectCommonName",
			Mask:      []string{"common_name"},
			Supported: map[string]authentication.UserManagementAttributeMetadata{"common_name": {Type: authentication.Text}},
			Err:       "field 'common_name' is not a modifiable field",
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
		{
			Name: "ShouldRejectUnknownMaskPath",
			Mask: []string{"mail", "unknown"},
			Supported: map[string]authentication.UserManagementAttributeMetadata{
				"username":    {Type: authentication.Text},
				"password":    {Type: authentication.Password},
				"mail":        {Type: authentication.Email},
				"groups":      {Type: authentication.Groups},
				"extra.badge": {Type: authentication.Text},
			},
			Err: "field 'unknown' is not a valid or modifiable field. Supported fields: extra.badge, groups, mail",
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

func TestAdminLogoutUserPOST(t *testing.T) {
	const (
		complete   = `{"status":"OK"}`
		incomplete = `{"status":"OK","code":"user_logout_incomplete","message":"Some of the user's sessions could not be signed out."}`
		others     = `{"logout_everywhere":false}`
		everywhere = `{"logout_everywhere":true}`
	)

	testCases := []struct {
		name           string
		username       string
		body           string
		userErr        error
		failSessions   bool
		failEnd        bool
		revoke         bool
		revokeErr      error
		expectedCode   int
		expected       string
		expectedKO     *middlewares.ErrorMessage
		expectedEnded  bool
		expectedLogged bool
	}{
		{name: "ShouldEndTheSessionsAndKeepOfflineAccess", username: "john", body: others, expectedCode: fasthttp.StatusOK, expected: complete, expectedEnded: true, expectedLogged: true},
		{name: "ShouldEndTheSessionsAndRevokeOfflineAccess", username: "john", body: everywhere, revoke: true, expectedCode: fasthttp.StatusOK, expected: complete, expectedEnded: true, expectedLogged: true},
		{name: "ShouldWarnWhenTheSessionsCanNotBeDestroyed", username: "john", body: others, failSessions: true, expectedCode: fasthttp.StatusMultiStatus, expected: incomplete},
		{name: "ShouldWarnWhenTheOpenIDConnectSessionsCanNotBeEnded", username: "john", body: others, failEnd: true, expectedCode: fasthttp.StatusMultiStatus, expected: incomplete, expectedEnded: true},
		{name: "ShouldWarnWhenOfflineAccessCanNotBeRevoked", username: "john", body: everywhere, revoke: true, revokeErr: errors.New("connection refused"), expectedCode: fasthttp.StatusMultiStatus, expected: incomplete, expectedEnded: true},
		{name: "ShouldForbidTheAdministratorsOwnAccount", username: "admin", body: everywhere, expectedCode: fasthttp.StatusForbidden, expectedKO: &middlewares.ErrorMessageUserSelfLogoutForbidden},
		{name: "ShouldReturnNotFound", username: "john", body: others, userErr: authentication.ErrUserNotFound, expectedCode: fasthttp.StatusNotFound, expectedKO: &middlewares.ErrorMessageUserNotFound},
		{name: "ShouldReturnErrorWhenTheUserCanNotBeRetrieved", username: "john", body: others, userErr: errors.New("backend unavailable"), expectedCode: fasthttp.StatusInternalServerError, expectedKO: &middlewares.ErrorMessageOperationFailed},
		{name: "ShouldRejectMalformedBody", username: "john", body: "not json", expectedCode: fasthttp.StatusBadRequest, expectedKO: &middlewares.ErrorMessageInvalidRequest},
		{name: "ShouldRequireUsername", body: others, expectedCode: fasthttp.StatusBadRequest, expectedKO: &middlewares.ErrorMessageUserUsernameRequired},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.SetLogLevel(logrus.InfoLevel)

			var rp *testBackChannelLogoutRP

			if tc.expectedKO == nil {
				rp = setupTestUserManagementOIDCLogout(t, mock, tc.failEnd)
			}

			other := newTestOtherSession(t, mock, "john")

			if tc.failSessions {
				mock.Ctx.Providers.Session = &failingSessionProvider{Provider: mock.Ctx.Providers.Session, calls: new(int)}
			}

			admin, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			admin.Username = "admin"

			require.NoError(t, mock.Ctx.SaveSession(&admin))

			if tc.username != "" {
				mock.Ctx.SetUserValue("username", tc.username)

				mock.UserProviderMock.EXPECT().GetUser(tc.username).Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: tc.username}}, tc.userErr)
			}

			if tc.revoke {
				call := mock.StorageMock.EXPECT().RevokeOAuth2SessionsByUsername(gomock.Any(), "john").Return(tc.revokeErr)

				if tc.revokeErr != nil {
					call.Times(oidcLogoutEndAttempts)
				}
			}

			mock.Ctx.Request.SetBodyString(tc.body)

			AdminLogoutUserPOST(mock.Ctx)

			oidcBackChannelLogoutDeliveries.Wait()

			if tc.expectedKO != nil {
				mock.AssertKO(t, *tc.expectedKO, tc.expectedCode)
			} else {
				assert.Equal(t, tc.expectedCode, mock.Ctx.Response.StatusCode())
				assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))
				assert.Equal(t, tc.failEnd, len(rp.Received()) == 0)
			}

			if tc.expectedEnded {
				assert.Empty(t, other())
			} else {
				assert.Equal(t, "john", other())
			}

			entry := findLogEntry(mock, "User was signed out by admin")

			if tc.expectedLogged {
				require.NotNil(t, entry)
				assert.Equal(t, "admin", entry.Data["admin"])
				assert.Equal(t, "john", entry.Data["username"])
				assert.Equal(t, tc.revoke, entry.Data["everywhere"])
			} else {
				assert.Nil(t, entry)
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

func setupTestUserManagementOIDCLogout(t *testing.T, mock *mocks.MockAutheliaCtx, failEnd bool) (rp *testBackChannelLogoutRP) {
	t.Helper()

	rp = newTestBackChannelLogoutRP(t)

	setupTestOIDCLogoutProvider(t, mock, schema.IdentityProvidersOpenIDConnectClient{ID: "notified", BackChannelLogoutURI: rp.URL})

	provider, err := mock.Ctx.GetSessionProvider()
	require.NoError(t, err)

	issuer := provider.GetIssuer()

	mock.StorageMock.EXPECT().LoadOAuth2SessionIDsByUsername(gomock.Any(), "john").Return([]model.OAuth2SessionID{{Issuer: issuer, PublicID: "john-session"}}, nil)

	if failEnd {
		mock.StorageMock.EXPECT().EndOAuth2Session(gomock.Any(), issuer, "john-session", gomock.Any()).Return(nil, errors.New("connection refused")).Times(oidcLogoutEndAttempts)

		return rp
	}

	subject, err := mock.Ctx.Providers.OpenIDConnect.GetSubject(mock.Ctx, "", "john")
	require.NoError(t, err)

	setupTestBackChannelLogoutStore(mock, issuer, "john-session", testBackChannelLogoutParticipant{sid: uuid.Must(uuid.NewRandom()).String(), clientID: "notified", subject: subject.String()})

	return rp
}

func expectDeleteUserData(mock *mocks.MockAutheliaCtx) {
	mock.StorageMock.EXPECT().DeleteTOTPConfiguration(mock.Ctx, "john").Return(nil)
	mock.StorageMock.EXPECT().DeleteWebAuthnCredentialByUsername(mock.Ctx, "john", "").Return(nil)
	mock.StorageMock.EXPECT().DeleteWebAuthnUsersByUsername(mock.Ctx, "john").Return(nil)
	mock.StorageMock.EXPECT().DeletePreferredDuoDevice(mock.Ctx, "john").Return(nil)
	mock.StorageMock.EXPECT().RevokeRecoveryCodesByUsername(mock.Ctx, "john", model.NewNullIP(mock.Ctx.RemoteIP())).Return(nil)
	mock.StorageMock.EXPECT().DeleteIdentityVerificationsByUsername(mock.Ctx, "john").Return(nil)
	mock.StorageMock.EXPECT().LoadExternalIdentityLinksByUsername(mock.Ctx, "john").Return(nil, nil)
	mock.StorageMock.EXPECT().RevokeOAuth2SessionsByUsername(mock.Ctx, "john").Return(nil)
	mock.StorageMock.EXPECT().DeleteUserPreferencesByUsername(mock.Ctx, "john").Return(nil)
	mock.StorageMock.EXPECT().DeleteUserByUsername(mock.Ctx, "john").Return(nil)
}

func newTestFileUserProvider(t *testing.T) *authentication.FileUserProvider {
	t.Helper()

	return newTestFileUserProviderWithConfig(t, &schema.AuthenticationBackendFile{})
}

func newTestFileUserProviderWithConfig(t *testing.T, config *schema.AuthenticationBackendFile) *authentication.FileUserProvider {
	t.Helper()

	config.Path = filepath.Join(t.TempDir(), "users.yml")

	require.NoError(t, os.WriteFile(config.Path, []byte("users:\n  john:\n    displayname: John\n    password: \"$argon2id$v=19$m=32768,t=1,p=8$eUhVT1dQa082YVk2VUhDMQ$E8QI4jHbUBt3EdsU1NFDu4Bq5jObKNx7nBKSn1EYQxk\"\n    email: john@example.com\n"), 0o600))

	provider := authentication.NewFileUserProvider(config)

	_, err := provider.Reload()
	require.NoError(t, err)

	return provider
}

func patchMaskSetup(mock *mocks.MockAutheliaCtx, mask, body string, supported ...string) {
	metadata := make(map[string]authentication.UserManagementAttributeMetadata, len(supported))

	for _, field := range supported {
		metadata[field] = authentication.UserManagementAttributeMetadata{Type: authentication.Text}
	}

	mock.Ctx.QueryArgs().Set("update_mask", mask)
	mock.Ctx.Request.SetBodyString(body)

	mock.UserProviderMock.EXPECT().
		GetUser("john").
		Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: "john"}}, nil)
	mock.UserProviderMock.EXPECT().
		GetSupportedAttributes().
		Return(metadata).
		AnyTimes()
}

func patchExpectUpdate(mock *mocks.MockAutheliaCtx, partial *authentication.UserDetailsExtended, mask ...string) {
	mock.UserProviderMock.EXPECT().ValidatePartialUpdate(partial, mask).Return(nil)
	mock.UserProviderMock.EXPECT().UpdateUserWithMask("john", partial, mask).Return(nil)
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

func patchGivenNameSetup(mock *mocks.MockAutheliaCtx) {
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
}
