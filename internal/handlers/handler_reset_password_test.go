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
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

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
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/templates"
)

func TestResetPasswordDELETE(t *testing.T) {
	jti := uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500"))

	testCases := []struct {
		name           string
		setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		expected       string
		expectedStatus int
		expectedf      func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			"ShouldHandleBodyParseError",
			nil,
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred parsing reset password delete body", "unable to parse body: jsontext: unexpected EOF")
			},
		},
		{
			"ShouldHandleIssuerError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Del(fasthttp.HeaderXForwardedHost)
				mock.Ctx.Request.SetBodyString(`{"token":"abc"}`)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred determining the issuer", "missing required X-Forwarded-Host header")
			},
		},
		{
			"ShouldHandleRegenerateSessionError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				repository := setupTestFailingSessionRepository(t, mock)

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.WebAuthn = &session.WebAuthn{}

				require.NoError(t, mock.Ctx.SaveSession(&us))

				repository.errChangeID = errTestSessionBackend

				mock.Ctx.Request.SetBodyString(`{"token":"abc"}`)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred regenerating user session", "error occurred changing session ID: backend unavailable")
			},
		},
		{
			"ShouldHandleMalformedToken",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"token":"abc"}`)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating the identity verification token as it appears to be malformed, this potentially can occur if you've not copied the full link", "token is malformed: token contains an invalid number of segments")
			},
		},
		{
			"ShouldHandleExpiredToken",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				claims := newTestIdentityVerificationClaim(t, mock, jti, ActionResetPassword)
				claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute))

				setTestIdentityVerificationTokenBody(t, mock, claims, jwt.SigningMethodHS256, testJWTSecret)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating the identity verification token validity period as it appears to be expired", "token has invalid claims: token is expired by 1m0s")
			},
		},
		{
			"ShouldHandleTokenNotValidYet",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				claims := newTestIdentityVerificationClaim(t, mock, jti, ActionResetPassword)
				claims.NotBefore = jwt.NewNumericDate(time.Now().Add(time.Minute))

				setTestIdentityVerificationTokenBody(t, mock, claims, jwt.SigningMethodHS256, testJWTSecret)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating the identity verification token validity period as it appears to only be valid in the future", "token has invalid claims: token is not valid yet")
			},
		},
		{
			"ShouldHandleInvalidSignature",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				claims := newTestIdentityVerificationClaim(t, mock, jti, ActionResetPassword)

				setTestIdentityVerificationTokenBody(t, mock, claims, jwt.SigningMethodHS256, "not-the-configured-secret")
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating the identity verification token signature", "token signature is invalid: signature is invalid")
			},
		},
		{
			"ShouldHandleInvalidSigningAlgorithm",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				claims := newTestIdentityVerificationClaim(t, mock, jti, ActionResetPassword)

				setTestIdentityVerificationTokenBody(t, mock, claims, jwt.SigningMethodHS512, testJWTSecret)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating the identity verification token signature", "token signature is invalid: signing method HS512 is invalid")
			},
		},
		{
			"ShouldHandleInvalidIssuerClaim",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				claims := newTestIdentityVerificationClaim(t, mock, jti, ActionResetPassword)
				claims.Issuer = "https://auth.notexample.com"

				setTestIdentityVerificationTokenBody(t, mock, claims, jwt.SigningMethodHS256, testJWTSecret)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating the identity verification token", "token has invalid claims: token has invalid issuer")
			},
		},
		{
			"ShouldHandleMalformedClaims",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				claims := newTestIdentityVerificationClaim(t, mock, jti, ActionResetPassword)
				claims.ID = "not-a-uuid"

				setTestIdentityVerificationTokenBody(t, mock, claims, jwt.SigningMethodHS256, testJWTSecret)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred validating the identity verification token claims as they appear to be malformed", "invalid UUID length: 10")
			},
		},
		{
			"ShouldHandleMismatchedAction",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				claims := newTestIdentityVerificationClaim(t, mock, jti, "OtherAction")

				setTestIdentityVerificationTokenBody(t, mock, claims, jwt.SigningMethodHS256, testJWTSecret)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred revoking the identity verification token, the token action 'OtherAction' does not match the endpoint action 'ResetPassword' which is not allowed", nil)
			},
		},
		{
			"ShouldHandleStorageLoadError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				claims := newTestIdentityVerificationClaim(t, mock, jti, ActionResetPassword)

				setTestIdentityVerificationTokenBody(t, mock, claims, jwt.SigningMethodHS256, testJWTSecret)

				mock.StorageMock.
					EXPECT().
					LoadIdentityVerification(mock.Ctx, jti.String()).
					Return(nil, fmt.Errorf("failed to load"))
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred looking up identity verification during the revocation phase", "failed to load")
			},
		},
		{
			"ShouldHandleAlreadyRevoked",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				claims := newTestIdentityVerificationClaim(t, mock, jti, ActionResetPassword)

				setTestIdentityVerificationTokenBody(t, mock, claims, jwt.SigningMethodHS256, testJWTSecret)

				mock.StorageMock.
					EXPECT().
					LoadIdentityVerification(mock.Ctx, jti.String()).
					Return(&model.IdentityVerification{
						JTI:       jti,
						Username:  testUsername,
						Action:    ActionResetPassword,
						RevokedAt: sql.NullTime{Valid: true, Time: time.Now()},
					}, nil)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred revoking identity verification token as it's already revoked", nil)
			},
		},
		{
			"ShouldHandleStorageRevokeError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				claims := newTestIdentityVerificationClaim(t, mock, jti, ActionResetPassword)

				setTestIdentityVerificationTokenBody(t, mock, claims, jwt.SigningMethodHS256, testJWTSecret)

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadIdentityVerification(mock.Ctx, jti.String()).
						Return(&model.IdentityVerification{JTI: jti, Username: testUsername, Action: ActionResetPassword}, nil),
					mock.StorageMock.
						EXPECT().
						RevokeIdentityVerification(mock.Ctx, jti.String(), model.NewNullIP(net.ParseIP("0.0.0.0"))).
						Return(fmt.Errorf("failed to revoke")),
				)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred revoking identity verification when attempting to save the revocation status to the database", "failed to revoke")
			},
		},
		{
			"ShouldHandleValidToken",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				claims := newTestIdentityVerificationClaim(t, mock, jti, ActionResetPassword)

				setTestIdentityVerificationTokenBody(t, mock, claims, jwt.SigningMethodHS256, testJWTSecret)

				gomock.InOrder(
					mock.StorageMock.
						EXPECT().
						LoadIdentityVerification(mock.Ctx, jti.String()).
						Return(&model.IdentityVerification{JTI: jti, Username: testUsername, Action: ActionResetPassword}, nil),
					mock.StorageMock.
						EXPECT().
						RevokeIdentityVerification(mock.Ctx, jti.String(), model.NewNullIP(net.ParseIP("0.0.0.0"))).
						Return(nil),
				)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldRevokeAdminToken",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration = schema.Administration{Enabled: true, EnableUserManagement: true}

				setTestRevokeExpectations(t, mock, jti, ActionAdminResetPassword)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldRevokeAdminTokenWhenUserManagementDisabled",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestRevokeExpectations(t, mock, jti, ActionAdminResetPassword)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldRevokeSelfServiceTokenWhenSelfServiceDisabled",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.AuthenticationBackend.PasswordReset.Disable = true
				mock.Ctx.Configuration.Administration = schema.Administration{Enabled: true, EnableUserManagement: true}

				setTestRevokeExpectations(t, mock, jti, ActionResetPassword)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret = testJWTSecret
			mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTAlgorithm = "HS256"

			if tc.setup != nil {
				tc.setup(t, mock)
			}

			ResetPasswordDELETE(mock.Ctx)

			assert.Equal(t, tc.expectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))

			if tc.expectedf != nil {
				tc.expectedf(t, mock)
			}
		})
	}
}

func TestResetPasswordPOST(t *testing.T) {
	testCases := []struct {
		name           string
		setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		expected       string
		expectedStatus int
		expectedf      func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			"ShouldHandleRegenerateSessionError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				repository := setupTestFailingSessionRepository(t, mock)

				setTestPasswordResetUsername(t, mock)

				repository.errChangeID = errTestSessionBackend
			},
			`{"status":"KO","code":"password_reset_failed","message":"Unable to reset your password."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred regenerating user session", "error occurred changing session ID: backend unavailable")
			},
		},
		{
			"ShouldHandleNoIdentityVerification",
			nil,
			`{"status":"KO","code":"password_reset_failed","message":"Unable to reset your password."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred resetting the password as no identity verification process has been initiated", nil)
			},
		},
		{
			"ShouldHandleBodyParseError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetUsername(t, mock)
			},
			`{"status":"KO","code":"password_reset_failed","message":"Unable to reset your password."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred parsing the reset password request body", "unable to parse body: jsontext: unexpected EOF")
			},
		},
		{
			"ShouldHandlePasswordTooLongAsPolicyError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"password":"%s"}`, strings.Repeat("a", passwordMaxLength+1)))

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						GetDetailsCached(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.NotifierMock.
						EXPECT().
						Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: testEmail}, eventLogActionPasswordResetFailure, gomock.Any(), templates.EmailEventValues{
							Title:       eventLogActionPasswordResetFailure,
							DisplayName: testDisplayName,
							RemoteIP:    "0.0.0.0",
							Details:     map[string]any{"Action": "Password Reset"},
							BodyPrefix:  eventEmailActionPasswordModifyPrefix,
							BodyEvent:   eventEmailActionPasswordReset,
							BodySuffix:  eventEmailReasonPasswordPolicy,
						}).
						Return(nil),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordResetFailed, true))),
				)
			},
			`{"status":"KO","code":"password_policy","message":"Your supplied password does not meet the password policy requirements."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred checking the new password against the password policy", "password exceeds the maximum length of 256 bytes")
			},
		},
		{
			"ShouldHandlePasswordTooLongMultiByteAsPolicyError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"password":"%s"}`, strings.Repeat("é", passwordMaxLength/2)+"a"))

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						GetDetailsCached(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.NotifierMock.
						EXPECT().
						Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: testEmail}, eventLogActionPasswordResetFailure, gomock.Any(), templates.EmailEventValues{
							Title:       eventLogActionPasswordResetFailure,
							DisplayName: testDisplayName,
							RemoteIP:    "0.0.0.0",
							Details:     map[string]any{"Action": "Password Reset"},
							BodyPrefix:  eventEmailActionPasswordModifyPrefix,
							BodyEvent:   eventEmailActionPasswordReset,
							BodySuffix:  eventEmailReasonPasswordPolicy,
						}).
						Return(nil),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordResetFailed, true))),
				)
			},
			`{"status":"KO","code":"password_policy","message":"Your supplied password does not meet the password policy requirements."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred checking the new password against the password policy", "password exceeds the maximum length of 256 bytes")
			},
		},
		{
			"ShouldAcceptPasswordAtMaximumLengthMultiByte",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"password":"%s"}`, strings.Repeat("é", passwordMaxLength/2)))

				mock.UserProviderMock.
					EXPECT().
					UpdatePassword(testUsername, strings.Repeat("é", passwordMaxLength/2)).
					Return(fmt.Errorf("failed to update"))
			},
			`{"status":"KO","code":"password_reset_failed","message":"Unable to reset your password."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred updating the user password", "failed to update")
			},
		},
		{
			"ShouldHandlePasswordPolicyError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{
					Standard: schema.PasswordPolicyStandard{Enabled: true, MinLength: 8},
				})

				mock.Ctx.Request.SetBodyString(`{"password":"abc"}`)

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						GetDetailsCached(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.NotifierMock.
						EXPECT().
						Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: testEmail}, eventLogActionPasswordResetFailure, gomock.Any(), templates.EmailEventValues{
							Title:       eventLogActionPasswordResetFailure,
							DisplayName: testDisplayName,
							RemoteIP:    "0.0.0.0",
							Details:     map[string]any{"Action": "Password Reset"},
							BodyPrefix:  eventEmailActionPasswordModifyPrefix,
							BodyEvent:   eventEmailActionPasswordReset,
							BodySuffix:  eventEmailReasonPasswordPolicy,
						}).
						Return(nil),
					mock.EventsMock.
						EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordResetFailed, true))).
						Times(1),
				)
			},
			`{"status":"KO","code":"password_policy","message":"Your supplied password does not meet the password policy requirements."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred checking the new password against the password policy", "the supplied password does not met the security policy")
			},
		},
		{
			"ShouldHandleBackendComplexityError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				mock.UserProviderMock.
					EXPECT().
					UpdatePassword(testUsername, "password123").
					Return(fmt.Errorf("LDAP Result Code 19 \"Constraint Violation\": Password fails quality checking policy"))

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						GetDetailsCached(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.NotifierMock.
						EXPECT().
						Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: testEmail}, eventLogActionPasswordResetFailure, gomock.Any(), gomock.Any()).
						Return(nil),
					mock.EventsMock.
						EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordResetFailed, true))).
						Times(1),
				)
			},
			`{"status":"KO","code":"password_backend_complexity","message":"0000052D."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred updating the user password as it does not meet the complexity requirements of the backend", "LDAP Result Code 19 \"Constraint Violation\": Password fails quality checking policy")
			},
		},
		{
			"ShouldHandleBackendUpdateError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				mock.UserProviderMock.
					EXPECT().
					UpdatePassword(testUsername, "password123").
					Return(fmt.Errorf("failed to update"))
			},
			`{"status":"KO","code":"password_reset_failed","message":"Unable to reset your password."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred updating the user password", "failed to update")
			},
		},
		{
			"ShouldNotifyUserWhenPasswordIsUnchanged",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				mock.UserProviderMock.
					EXPECT().
					UpdatePassword(testUsername, "password123").
					Return(fmt.Errorf("LDAP Result Code 19 \"Constraint Violation\": Password is not being changed from existing value"))

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						GetDetailsCached(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.NotifierMock.
						EXPECT().
						Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: testEmail}, eventLogActionPasswordResetFailure, gomock.Any(), templates.EmailEventValues{
							Title:       eventLogActionPasswordResetFailure,
							DisplayName: testDisplayName,
							RemoteIP:    "0.0.0.0",
							Details:     map[string]any{"Action": "Password Reset"},
							BodyPrefix:  eventEmailActionPasswordModifyPrefix,
							BodyEvent:   eventEmailActionPasswordReset,
							BodySuffix:  eventEmailReasonPasswordReuse,
						}).
						Return(nil),
					mock.EventsMock.
						EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordResetFailed, true))).
						Times(1),
				)
			},
			`{"status":"KO","code":"password_reset_failed","message":"Unable to reset your password."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred updating the user password", "LDAP Result Code 19 \"Constraint Violation\": Password is not being changed from existing value")
			},
		},
		{
			"ShouldNotNotifyUserOfBackendFailures",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				mock.UserProviderMock.
					EXPECT().
					UpdatePassword(testUsername, "password123").
					Return(fmt.Errorf("LDAP Result Code 200 \"Network Error\": dial tcp 10.0.0.1:389: connect: connection refused"))
			},
			`{"status":"KO","code":"password_reset_failed","message":"Unable to reset your password."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred updating the user password", "LDAP Result Code 200 \"Network Error\": dial tcp 10.0.0.1:389: connect: connection refused")
			},
		},
		{
			"ShouldHandleUserDetailsError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						UpdatePassword(testUsername, "password123").
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(nil, fmt.Errorf("failed to get details")),
				)

				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordReset, false))).
					Times(1)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred retrieving user details", "failed to get details")

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Nil(t, us.PasswordResetUsername)
			},
		},
		{
			"ShouldClearTheRequiredPasswordChangeAttribute",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Providers.UserAttributeResolver = &expression.UserAttributes{}
				mock.Ctx.Configuration.AuthenticationBackend.PasswordChange.RequiredAttribute = "pwd_reset"
				mock.Ctx.Configuration.AuthenticationBackend.PasswordChange.ClearAttribute = "pwd_reset"

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						UpdatePassword(testUsername, "password123").
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetailsExtended(testUsername).
						Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: testUsername}, Extra: map[string]any{"pwd_reset": true}}, nil),
					mock.UserProviderMock.
						EXPECT().
						ClearExtraAttribute(testUsername, "pwd_reset").
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(nil, fmt.Errorf("failed to get details")),
				)

				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordReset, false))).
					Times(1)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleUserWithoutEmail",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						UpdatePassword(testUsername, "password123").
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName}, nil),
				)

				mock.EventsMock.EXPECT().
					Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordReset, false))).
					Times(1)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred retrieving user details: user has no email address configured", nil)
			},
		},
		{
			"ShouldNotWritePasswordChangedDateWhenAdministrationDisabled",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.Enabled = false

				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						UpdatePassword(testUsername, "password123").
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName}, nil),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordReset, false))),
				)

				mock.StorageMock.
					EXPECT().
					UpdatePasswordChangedDateByUsername(gomock.Any(), gomock.Any(), gomock.Any()).
					Times(0)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldUpdatePasswordChangedDateWithoutEmail",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Providers.Clock = &mock.Clock

				mock.Ctx.Configuration.Administration.Enabled = true

				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						UpdatePassword(testUsername, "password123").
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName}, nil),
					mock.StorageMock.
						EXPECT().
						UpdatePasswordChangedDateByUsername(mock.Ctx, testUsername, mock.Clock.Now()).
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName}, nil),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordReset, false))),
				)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldRecordPasswordChangedDateUnderCanonicalUsername",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.Enabled = true

				mock.Ctx.Providers.Clock = &mock.Clock

				username := "Alice"

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.PasswordResetUsername = &username

				require.NoError(t, mock.Ctx.SaveSession(&us))

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						UpdatePassword("Alice", "password123").
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails("Alice").
						Return(&authentication.UserDetails{Username: "alice", DisplayName: testDisplayName}, nil),
					mock.StorageMock.
						EXPECT().
						UpdatePasswordChangedDateByUsername(mock.Ctx, "alice", mock.Clock.Now()).
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails("Alice").
						Return(&authentication.UserDetails{Username: "alice", DisplayName: testDisplayName}, nil),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordReset, false))),
				)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldNotWritePasswordChangedDateWhenCanonicalUsernameLookupFails",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.Enabled = true

				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						UpdatePassword(testUsername, "password123").
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(nil, fmt.Errorf("lookup failed")),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName}, nil),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordReset, false))),
				)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.LogEntryN(2), "failed to resolve the canonical username of user 'john' to update their password changed date", "lookup failed")
			},
		},
		{
			"ShouldLogWhenPasswordChangedDateWriteFails",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.Enabled = true

				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						UpdatePassword(testUsername, "password123").
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName}, nil),
					mock.StorageMock.
						EXPECT().
						UpdatePasswordChangedDateByUsername(mock.Ctx, testUsername, gomock.Any()).
						Return(fmt.Errorf("metadata failed")),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName}, nil),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordReset, false))),
				)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.LogEntryN(2), "failed to update user password changed date for user 'john'", "metadata failed")
			},
		},
		{
			"ShouldHandleNotificationError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						UpdatePassword(testUsername, "password123").
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),

					mock.NotifierMock.
						EXPECT().
						Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: testEmail}, "Password changed successfully", gomock.Any(), gomock.Any()).
						Return(fmt.Errorf("failed to notify")),
					mock.EventsMock.
						EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordReset, false))),
				)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "failed to notify", nil)
			},
		},
		{
			"ShouldHandleSuccess",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						UpdatePassword(testUsername, "password123").
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),

					mock.NotifierMock.
						EXPECT().
						Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: testEmail}, "Password changed successfully", gomock.Any(), templates.EmailEventValues{
							Title:       "Password changed successfully",
							DisplayName: testDisplayName,
							RemoteIP:    "0.0.0.0",
							Details:     map[string]any{"Action": "Password Reset"},
							BodyPrefix:  eventEmailActionPasswordModifyPrefix,
							BodyEvent:   eventEmailActionPasswordReset,
							BodySuffix:  eventEmailActionPasswordModifySuffix,
						}).
						Return(nil),
					mock.EventsMock.
						EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordReset, true))),
				)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Nil(t, us.PasswordResetUsername)
			},
		},
		{
			"ShouldClearAdminElevation",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				username := testUsername

				us.Username = testUsername
				us.SetOneFactorPassword(mock.Ctx.GetClock().Now(), false)
				us.PasswordResetUsername = &username
				us.Elevations.User = &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Ctx.GetClock().Now().Add(10 * time.Minute)}
				us.Elevations.Admin = &session.Elevation{ID: 2, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Ctx.GetClock().Now().Add(30 * time.Minute)}

				require.NoError(t, mock.Ctx.SaveSession(&us))

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						UpdatePassword(testUsername, "password123").
						Return(nil),
					mock.StorageMock.
						EXPECT().
						RevokeOneTimeCodeByID(mock.Ctx, 2, model.NewIP(mock.Ctx.RemoteIP())).
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),

					mock.NotifierMock.
						EXPECT().
						Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: testEmail}, "Password changed successfully", gomock.Any(), gomock.Any()).
						Return(nil),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordReset, true))),
				)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Equal(t, testUsername, us.Username)
				assert.Nil(t, us.PasswordResetUsername)
				assert.Nil(t, us.Elevations.Admin)
				assert.NotNil(t, us.Elevations.User)
			},
		},
		{
			"ShouldClearAdminElevationWhenRevokeFails",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				username := testUsername

				us.Username = testUsername
				us.SetOneFactorPassword(mock.Ctx.GetClock().Now(), false)
				us.PasswordResetUsername = &username
				us.Elevations.User = &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Ctx.GetClock().Now().Add(10 * time.Minute)}
				us.Elevations.Admin = &session.Elevation{ID: 2, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Ctx.GetClock().Now().Add(30 * time.Minute)}

				require.NoError(t, mock.Ctx.SaveSession(&us))

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						UpdatePassword(testUsername, "password123").
						Return(nil),
					mock.StorageMock.
						EXPECT().
						RevokeOneTimeCodeByID(mock.Ctx, 2, model.NewIP(mock.Ctx.RemoteIP())).
						Return(errors.New("storage unavailable")),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),

					mock.NotifierMock.
						EXPECT().
						Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: testEmail}, "Password changed successfully", gomock.Any(), gomock.Any()).
						Return(nil),
					mock.EventsMock.EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordReset, true))),
				)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Equal(t, testUsername, us.Username)
				assert.Nil(t, us.PasswordResetUsername)
				assert.Nil(t, us.Elevations.Admin)

				mock.AssertLogEntryAdvanced(t, 1, logrus.ErrorLevel, "Error occurred revoking the administrator session elevation after the password reset", map[string]any{"username": testUsername, "error": "error revoking the administrator session elevation record: storage unavailable"})
			},
		},
		{
			"ShouldResetWithAdminGrantWhenResetDisabledWithUserManagement",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.AuthenticationBackend.PasswordReset.Disable = true
				mock.Ctx.Configuration.Administration = schema.Administration{Enabled: true, EnableUserManagement: true}

				setTestPasswordResetGrant(t, mock, ActionAdminResetPassword)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				setTestPasswordResetSuccessExpectations(mock)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Nil(t, us.PasswordResetUsername)
				assert.Equal(t, "", us.PasswordResetAction)
			},
		},
		{
			"ShouldRefuseSelfServiceGrantWhenSelfServiceDisabled",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.AuthenticationBackend.PasswordReset.Disable = true
				mock.Ctx.Configuration.Administration = schema.Administration{Enabled: true, EnableUserManagement: true}

				setTestPasswordResetGrant(t, mock, ActionResetPassword)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)
			},
			`{"status":"KO","code":"password_reset_failed","message":"Unable to reset your password."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred resetting the password as the identity verification token action 'ResetPassword' is not allowed as the self-service password reset is disabled", nil)

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Nil(t, us.PasswordResetUsername)
				assert.Equal(t, "", us.PasswordResetAction)
			},
		},
		{
			"ShouldRefuseSelfServiceGrantWhenCustomURLWithUserManagement",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.AuthenticationBackend.PasswordReset.CustomURL = url.URL{Scheme: "https", Host: "reset.example.com"}
				mock.Ctx.Configuration.Administration = schema.Administration{Enabled: true, EnableUserManagement: true}

				setTestPasswordResetGrant(t, mock, ActionResetPassword)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)
			},
			`{"status":"KO","code":"password_reset_failed","message":"Unable to reset your password."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred resetting the password as the identity verification token action 'ResetPassword' is not allowed as the self-service password reset is disabled", nil)

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Nil(t, us.PasswordResetUsername)
				assert.Equal(t, "", us.PasswordResetAction)
			},
		},
		{
			"ShouldRefuseAdminGrantWhenUserManagementDisabled",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration = schema.Administration{Enabled: true}

				setTestPasswordResetGrant(t, mock, ActionAdminResetPassword)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)
			},
			`{"status":"KO","code":"password_reset_failed","message":"Unable to reset your password."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred resetting the password as the identity verification token action 'AdminResetPassword' is not allowed as user management is disabled", nil)

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Nil(t, us.PasswordResetUsername)
				assert.Equal(t, "", us.PasswordResetAction)
			},
		},
		{
			"ShouldRefuseGrantWithOtherAction",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration = schema.Administration{Enabled: true, EnableUserManagement: true}

				setTestPasswordResetGrant(t, mock, "OtherAction")

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)
			},
			`{"status":"KO","code":"password_reset_failed","message":"Unable to reset your password."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred resetting the password as the identity verification token action 'OtherAction' is not allowed as it is not a password reset action", nil)

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Nil(t, us.PasswordResetUsername)
				assert.Equal(t, "", us.PasswordResetAction)
			},
		},
		{
			"ShouldTreatEmptyActionAsSelfService",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.AuthenticationBackend.PasswordReset.Disable = true
				mock.Ctx.Configuration.Administration = schema.Administration{Enabled: true, EnableUserManagement: true}

				setTestPasswordResetUsername(t, mock)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)
			},
			`{"status":"KO","code":"password_reset_failed","message":"Unable to reset your password."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred resetting the password as the identity verification token action 'ResetPassword' is not allowed as the self-service password reset is disabled", nil)

				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Nil(t, us.PasswordResetUsername)
			},
		},
		{
			"ShouldHandleSaveSessionErrorWhenRefusingGrant",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration = schema.Administration{Enabled: true}

				repository := setupTestFailingSessionRepository(t, mock)

				setTestPasswordResetGrant(t, mock, ActionAdminResetPassword)

				repository.errDelete = errTestSessionBackend

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)
			},
			`{"status":"KO","code":"password_reset_failed","message":"Unable to reset your password."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred saving the session while clearing the password reset state", "error occurred deleting session from backend: backend unavailable")
			},
		},
		{
			"ShouldClearActionOnSuccess",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setTestPasswordResetGrant(t, mock, ActionResetPassword)

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				setTestPasswordResetSuccessExpectations(mock)
			},
			`{"status":"OK"}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Nil(t, us.PasswordResetUsername)
				assert.Equal(t, "", us.PasswordResetAction)
			},
		},
		{
			"ShouldNotifyAndEmitWhenTheSessionCanNotBeSaved",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				repository := setupTestFailingSessionRepository(t, mock)

				setTestPasswordResetUsername(t, mock)

				repository.errDelete = errTestSessionBackend

				mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

				gomock.InOrder(
					mock.UserProviderMock.
						EXPECT().
						UpdatePassword(testUsername, "password123").
						Return(nil),
					mock.UserProviderMock.
						EXPECT().
						GetDetails(testUsername).
						Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
					mock.NotifierMock.
						EXPECT().
						Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: testEmail}, "Password changed successfully", gomock.Any(), gomock.Any()).
						Return(nil),
					mock.EventsMock.
						EXPECT().
						Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordReset, true))),
				)
			},
			`{"status":"KO","code":"operation_failed","message":"Operation failed."}`,
			fasthttp.StatusOK,
			nil,
		},
		{
			"ShouldHandleGetSessionError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")
			},
			`{"status":"KO","code":"password_reset_failed","message":"Unable to reset your password."}`,
			fasthttp.StatusOK,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), errStrUserSessionData, "unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})

			if tc.setup != nil {
				tc.setup(t, mock)
			}

			mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, gomock.Any()).Return(model.UserInfo{}, nil).AnyTimes()

			ResetPasswordPOST(mock.Ctx)

			assert.Equal(t, tc.expectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))

			if tc.expectedf != nil {
				tc.expectedf(t, mock)
			}
		})
	}
}

func TestResetPasswordPOSTShouldLogoutTheOtherSessions(t *testing.T) {
	const (
		complete   = `{"status":"OK"}`
		incomplete = `{"status":"OK","code":"password_reset_logout_incomplete","message":"The password has been reset but other sessions may still be signed in."}`
	)

	testCases := []struct {
		name          string
		info          model.UserInfo
		infoErr       error
		disableTOTP   bool
		failSessions  bool
		withoutOIDC   bool
		ended         bool
		revoked       bool
		expectedCode  int
		expected      string
		expectedLevel logrus.Level
		expectedLog   string
	}{
		{
			name:         "ShouldEndTheOtherSessionsAndRevokeOfflineAccessOfUserWithoutSecondFactor",
			info:         model.UserInfo{},
			ended:        true,
			revoked:      true,
			expectedCode: fasthttp.StatusOK,
			expected:     complete,
		},
		{
			name:          "ShouldKeepTheOtherSessionsOfUserWithTOTP",
			info:          model.UserInfo{HasTOTP: true},
			expectedCode:  fasthttp.StatusMultiStatus,
			expected:      incomplete,
			expectedLevel: logrus.InfoLevel,
			expectedLog:   "The other sessions of the user were not ended after the password reset as the user must perform second factor authentication to end them",
		},
		{
			name:          "ShouldKeepTheOtherSessionsOfUserWithWebAuthn",
			info:          model.UserInfo{HasWebAuthn: true},
			expectedCode:  fasthttp.StatusMultiStatus,
			expected:      incomplete,
			expectedLevel: logrus.InfoLevel,
			expectedLog:   "The other sessions of the user were not ended after the password reset as the user must perform second factor authentication to end them",
		},
		{
			name:          "ShouldKeepTheOtherSessionsOfUserWithDuo",
			info:          model.UserInfo{HasDuo: true},
			expectedCode:  fasthttp.StatusMultiStatus,
			expected:      incomplete,
			expectedLevel: logrus.InfoLevel,
			expectedLog:   "The other sessions of the user were not ended after the password reset as the user must perform second factor authentication to end them",
		},
		{
			name:          "ShouldKeepTheOtherSessionsOfUserWithSecondFactorWithoutOpenIDConnect",
			info:          model.UserInfo{HasTOTP: true},
			withoutOIDC:   true,
			expectedCode:  fasthttp.StatusMultiStatus,
			expected:      incomplete,
			expectedLevel: logrus.InfoLevel,
			expectedLog:   "The other sessions of the user were not ended after the password reset as the user must perform second factor authentication to end them",
		},
		{
			name:         "ShouldEndTheOtherSessionsWhenTheOnlySecondFactorMethodIsDisabled",
			info:         model.UserInfo{HasTOTP: true},
			disableTOTP:  true,
			ended:        true,
			revoked:      true,
			expectedCode: fasthttp.StatusOK,
			expected:     complete,
		},
		{
			name:          "ShouldKeepTheOtherSessionsWhenTheSecondFactorMethodsCanNotBeLoaded",
			infoErr:       errors.New("connection refused"),
			expectedCode:  fasthttp.StatusMultiStatus,
			expected:      incomplete,
			expectedLevel: logrus.ErrorLevel,
			expectedLog:   "Error occurred determining if the user has a second factor method after the password reset, their other sessions were not ended",
		},
		{
			name:         "ShouldEndTheOtherSessionsWithoutOpenIDConnect",
			withoutOIDC:  true,
			ended:        true,
			expectedCode: fasthttp.StatusOK,
			expected:     complete,
		},
		{
			name:          "ShouldWarnWhenTheOtherSessionsCanNotBeDestroyed",
			failSessions:  true,
			revoked:       true,
			expectedCode:  fasthttp.StatusMultiStatus,
			expected:      incomplete,
			expectedLevel: logrus.ErrorLevel,
			expectedLog:   "Some of the other sessions of the user could not be destroyed",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)
			mock.Ctx.Providers.PasswordPolicy = middlewares.NewPasswordPolicyProvider(schema.PasswordPolicy{})
			mock.Ctx.Configuration.TOTP.Disable = tc.disableTOTP

			rp := newTestBackChannelLogoutRP(t)

			setupTestOIDCLogoutProvider(t, mock, schema.IdentityProvidersOpenIDConnectClient{ID: "notified", BackChannelLogoutURI: rp.URL})

			provider, err := mock.Ctx.GetSessionProvider()
			require.NoError(t, err)

			other, user := newTestOtherSession(t, mock, testUsername), newTestOtherSession(t, mock, "fred")

			setTestPasswordResetUsername(t, mock)

			mock.Ctx.Request.SetBodyString(`{"password":"password123"}`)

			setTestPasswordResetSuccessExpectations(mock)

			mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, testUsername).Return(tc.info, tc.infoErr)

			if tc.revoked {
				mock.StorageMock.EXPECT().RevokeOAuth2SessionsByUsername(gomock.Any(), testUsername).Return(nil)
			}

			delivered := 0

			switch {
			case tc.withoutOIDC:
				mock.Ctx.Configuration.IdentityProviders.OIDC = nil
			case tc.ended, tc.failSessions:
				delivered = 1

				mock.StorageMock.EXPECT().LoadOAuth2SessionIDsByUsername(gomock.Any(), testUsername).Return([]model.OAuth2SessionID{{Issuer: provider.GetIssuer(), PublicID: "other"}}, nil)

				subject, err := mock.Ctx.Providers.OpenIDConnect.GetSubject(mock.Ctx, "", testUsername)
				require.NoError(t, err)

				setupTestBackChannelLogoutStore(mock, provider.GetIssuer(), "other", testBackChannelLogoutParticipant{sid: uuid.Must(uuid.NewRandom()).String(), clientID: "notified", subject: subject.String()})
			}

			if tc.failSessions {
				mock.Ctx.Providers.Session = &failingSessionProvider{Provider: mock.Ctx.Providers.Session, calls: new(int)}
			}

			ResetPasswordPOST(mock.Ctx)

			oidcBackChannelLogoutDeliveries.Wait()

			assert.Equal(t, tc.expectedCode, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))
			assert.Len(t, rp.Received(), delivered)

			if tc.ended {
				assert.Equal(t, "", other())
			} else {
				assert.Equal(t, testUsername, other())
			}

			assert.Equal(t, "fred", user())

			if tc.expectedLog != "" {
				assert.True(t, slices.ContainsFunc(mock.Hook.AllEntries(), func(entry *logrus.Entry) bool {
					return entry.Level == tc.expectedLevel && entry.Message == tc.expectedLog
				}))
			}
		})
	}
}

func TestResetPasswordIdentityStart(t *testing.T) {
	testCases := []struct {
		Name     string
		Username string
		Groups   []string
		Admin    bool
	}{
		{
			Name:     "ShouldStartResetForUser",
			Username: testUsername,
			Groups:   []string{"users"},
		},
		{
			Name:     "ShouldStartResetForAdministrator",
			Username: testUsername,
			Groups:   []string{"admins"},
			Admin:    true,
		},
		{
			Name:     "ShouldStoreCanonicalUsername",
			Username: "JOHN",
			Groups:   []string{"users"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret = "secret"

			if tc.Admin {
				us, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				us.Username = testUsername
				us.SetOneFactorPassword(mock.Clock.Now(), false)
				us.Elevations.Admin = &session.Elevation{ID: 2, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Clock.Now().Add(30 * time.Minute)}

				require.NoError(t, mock.Ctx.SaveSession(&us))
			}

			mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"username":"%s"}`, tc.Username))

			mock.UserProviderMock.EXPECT().
				GetDetails(tc.Username).
				Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail, "second@example.com"}, Groups: tc.Groups}, nil)

			mock.StorageMock.EXPECT().
				SaveIdentityVerification(mock.Ctx, gomock.Cond(func(verification model.IdentityVerification) bool {
					return verification.Username == testUsername && verification.Action == ActionResetPassword
				})).
				Return(nil)

			mock.NotifierMock.EXPECT().
				Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: testEmail}, "Reset your password", gomock.Any(), gomock.Any()).
				Return(nil)

			mock.EventsMock.EXPECT().
				Emit(mock.Ctx, gomock.Cond(func(event *events.Event) bool {
					data, ok := event.Data.(*events.DataIdentityVerification)

					return ok && event.Type == events.TypeUserIdentityVerificationStarted && data.Action == ActionResetPassword &&
						data.Username == testUsername && slices.Equal(data.Emails, []string{testEmail, "second@example.com"}) &&
						len(data.Notification.Recipients) == 1 && condNotification(data.Notification, true)
				}))

			ResetPasswordIdentityStart(mock.Ctx)

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
		})
	}
}

func TestResetPasswordIdentityFinish(t *testing.T) {
	jti := uuid.Must(uuid.Parse("01020304-0506-4722-8910-111213141500"))

	userManagement := schema.Administration{Enabled: true, EnableUserManagement: true}
	customURL := url.URL{Scheme: "https", Host: "reset.example.com"}

	testCases := []struct {
		Name           string
		Action         string
		Disable        bool
		CustomURL      url.URL
		Administration schema.Administration
		Accepted       bool
		ExpectedReason string
	}{
		{
			Name:     "ShouldAcceptSelfServiceTokenWhenSelfServiceEnabled",
			Action:   ActionResetPassword,
			Accepted: true,
		},
		{
			Name:           "ShouldRejectSelfServiceTokenWhenResetDisabledWithUserManagement",
			Action:         ActionResetPassword,
			Disable:        true,
			Administration: userManagement,
			ExpectedReason: "Error occurred handling the password reset identity verification token, the token action 'ResetPassword' is not allowed as the self-service password reset is disabled",
		},
		{
			Name:           "ShouldRejectSelfServiceTokenWhenCustomURLWithUserManagement",
			Action:         ActionResetPassword,
			CustomURL:      customURL,
			Administration: userManagement,
			ExpectedReason: "Error occurred handling the password reset identity verification token, the token action 'ResetPassword' is not allowed as the self-service password reset is disabled",
		},
		{
			Name:           "ShouldAcceptAdminTokenWhenResetEnabledWithUserManagement",
			Action:         ActionAdminResetPassword,
			Administration: userManagement,
			Accepted:       true,
		},
		{
			Name:           "ShouldAcceptAdminTokenWhenResetDisabledWithUserManagement",
			Action:         ActionAdminResetPassword,
			Disable:        true,
			Administration: userManagement,
			Accepted:       true,
		},
		{
			Name:           "ShouldAcceptAdminTokenWhenCustomURLWithUserManagement",
			Action:         ActionAdminResetPassword,
			CustomURL:      customURL,
			Administration: userManagement,
			Accepted:       true,
		},
		{
			Name:           "ShouldRejectAdminTokenWhenUserManagementDisabled",
			Action:         ActionAdminResetPassword,
			ExpectedReason: "Error occurred handling the password reset identity verification token, the token action 'AdminResetPassword' is not allowed as user management is disabled",
		},
		{
			Name:           "ShouldRejectAdminTokenWhenAdministrationEnabledWithoutUserManagement",
			Action:         ActionAdminResetPassword,
			Administration: schema.Administration{Enabled: true},
			ExpectedReason: "Error occurred handling the password reset identity verification token, the token action 'AdminResetPassword' is not allowed as user management is disabled",
		},
		{
			Name:           "ShouldRejectTokenWithOtherAction",
			Action:         "OtherAction",
			Administration: userManagement,
			ExpectedReason: "Error occurred handling the password reset identity verification token, the token action 'OtherAction' is not allowed as it is not a password reset action",
		},
		{
			Name:           "ShouldStoreActionInSessionForSelfServiceToken",
			Action:         ActionResetPassword,
			Administration: userManagement,
			Accepted:       true,
		},
		{
			Name:           "ShouldStoreActionInSessionForAdminToken",
			Action:         ActionAdminResetPassword,
			Administration: userManagement,
			Accepted:       true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret = testJWTSecret
			mock.Ctx.Configuration.AuthenticationBackend.PasswordReset.Disable = tc.Disable
			mock.Ctx.Configuration.AuthenticationBackend.PasswordReset.CustomURL = tc.CustomURL
			mock.Ctx.Configuration.Administration = tc.Administration

			setTestIdentityVerificationTokenBody(t, mock, newTestIdentityVerificationClaim(t, mock, jti, tc.Action), jwt.SigningMethodHS256, testJWTSecret)

			mock.StorageMock.EXPECT().FindIdentityVerification(mock.Ctx, jti.String()).Return(true, nil)

			if tc.Accepted {
				mock.StorageMock.EXPECT().ConsumeIdentityVerification(mock.Ctx, jti.String(), model.NewNullIP(net.ParseIP("0.0.0.0"))).Return(nil)
			}

			ResetPasswordIdentityFinish(mock.Ctx)

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

			us, err := mock.Ctx.GetSession()

			require.NoError(t, err)

			if tc.Accepted {
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
				require.NotNil(t, us.PasswordResetUsername)
				assert.Equal(t, testUsername, *us.PasswordResetUsername)
				assert.Equal(t, tc.Action, us.PasswordResetAction)
			} else {
				assert.Equal(t, `{"status":"KO","code":"operation_failed","message":"Operation failed."}`, string(mock.Ctx.Response.Body()))
				assert.Nil(t, us.PasswordResetUsername)
				assert.Equal(t, "", us.PasswordResetAction)

				entries := mock.Hook.AllEntries()

				require.GreaterOrEqual(t, len(entries), 2)
				AssertLogEntryMessageAndError(t, entries[len(entries)-2], tc.ExpectedReason, nil)
				AssertLogEntryMessageAndError(t, entries[len(entries)-1], fmt.Sprintf("Error occurred handling the identity verification token, the token action '%s' is not allowed by the endpoint", tc.Action), nil)
			}
		})
	}
}

func TestIdentityRetrieverFromStorage(t *testing.T) {
	testCases := []struct {
		name     string
		setup    func(t *testing.T, mock *mocks.MockAutheliaCtx)
		expected *session.Identity
		err      string
	}{
		{
			"ShouldHandleBodyParseError",
			nil,
			nil,
			"jsontext: unexpected EOF",
		},
		{
			"ShouldHandleUserProviderError",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"john"}`)

				mock.UserProviderMock.
					EXPECT().
					GetDetails(testUsername).
					Return(nil, fmt.Errorf("failed to get details"))
			},
			nil,
			"failed to get details",
		},
		{
			"ShouldHandleUserWithoutEmail",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"john"}`)

				mock.UserProviderMock.
					EXPECT().
					GetDetails(testUsername).
					Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName}, nil)
			},
			nil,
			"user john has no email address configured",
		},
		{
			"ShouldReturnIdentity",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"john"}`)

				mock.UserProviderMock.
					EXPECT().
					GetDetails(testUsername).
					Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil)
			},
			&session.Identity{Username: testUsername, DisplayName: testDisplayName, Email: testEmail, Emails: []string{testEmail}},
			"",
		},
		{
			"ShouldReturnCanonicalUsername",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"JOHN"}`)

				mock.UserProviderMock.
					EXPECT().
					GetDetails("JOHN").
					Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil)
			},
			&session.Identity{Username: testUsername, DisplayName: testDisplayName, Email: testEmail, Emails: []string{testEmail}},
			"",
		},
		{
			"ShouldReturnIdentityWithTheBackendUsername",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"J\u00d6HN\n"}`)

				mock.UserProviderMock.
					EXPECT().
					GetDetails("J\u00d6HN\n").
					Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil)
			},
			&session.Identity{Username: testUsername, DisplayName: testDisplayName, Email: testEmail, Emails: []string{testEmail}},
			"",
		},
		{
			"ShouldHandleUserWithoutEmailWithTheBackendUsername",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"username":"J\u00d6HN\n"}`)

				mock.UserProviderMock.
					EXPECT().
					GetDetails("J\u00d6HN\n").
					Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName}, nil)
			},
			nil,
			"user john has no email address configured",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			if tc.setup != nil {
				tc.setup(t, mock)
			}

			identity, err := identityRetrieverFromStorage(mock.Ctx)

			if tc.err == "" {
				require.NoError(t, err)
				assert.Equal(t, tc.expected, identity)
			} else {
				assert.EqualError(t, err, tc.err)
				assert.Nil(t, identity)
			}
		})
	}
}

func TestResetPasswordIdentityVerificationFinish(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	resetPasswordIdentityVerificationFinish(mock.Ctx, testUsername, ActionResetPassword)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))

	us, err := mock.Ctx.GetSession()

	require.NoError(t, err)
	require.NotNil(t, us.PasswordResetUsername)
	assert.Equal(t, testUsername, *us.PasswordResetUsername)
}

func TestResetPasswordIdentityVerificationFinishShouldHandleGetSessionError(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")

	resetPasswordIdentityVerificationFinish(mock.Ctx, testUsername, ActionResetPassword)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))

	AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Unable to get session to enable password reset in session for user ''", "unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")
}

func newTestIdentityVerificationClaim(t *testing.T, mock *mocks.MockAutheliaCtx, jti uuid.UUID, action string) *model.IdentityVerificationClaim {
	t.Helper()

	var (
		issuerURL *url.URL
		err       error
	)

	issuerURL, err = mock.Ctx.IssuerURL()

	require.NoError(t, err)

	verification := model.NewIdentityVerification(jti, testUsername, action, mock.Ctx.RemoteIP(), time.Minute*5)

	return verification.ToIdentityVerificationClaim(issuerURL)
}

func setTestIdentityVerificationTokenBody(t *testing.T, mock *mocks.MockAutheliaCtx, claims *model.IdentityVerificationClaim, method jwt.SigningMethod, secret string) {
	t.Helper()

	signed, err := jwt.NewWithClaims(method, claims).SignedString([]byte(secret))

	require.NoError(t, err)

	mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"token":"%s"}`, signed))
}

func setTestPasswordResetGrant(t *testing.T, mock *mocks.MockAutheliaCtx, action string) {
	t.Helper()

	us, err := mock.Ctx.GetSession()

	require.NoError(t, err)

	username := testUsername

	us.PasswordResetUsername = &username
	us.PasswordResetAction = action

	require.NoError(t, mock.Ctx.SaveSession(&us))
}

func setTestPasswordResetSuccessExpectations(mock *mocks.MockAutheliaCtx) {
	calls := []any{
		mock.UserProviderMock.
			EXPECT().
			UpdatePassword(testUsername, "password123").
			Return(nil),
	}

	if mock.Ctx.Configuration.Administration.Enabled {
		calls = append(calls, mock.UserProviderMock.
			EXPECT().
			GetDetails(testUsername).
			Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
			mock.StorageMock.
				EXPECT().
				UpdatePasswordChangedDateByUsername(mock.Ctx, testUsername, gomock.Any()).
				Return(nil))
	}

	calls = append(calls,
		mock.UserProviderMock.
			EXPECT().
			GetDetails(testUsername).
			Return(&authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}, nil),
		mock.NotifierMock.
			EXPECT().
			Send(mock.Ctx, mail.Address{Name: testDisplayName, Address: testEmail}, "Password changed successfully", gomock.Any(), gomock.Any()).
			Return(nil),
		mock.EventsMock.EXPECT().
			Emit(mock.Ctx, gomock.Cond(condUserPassword(events.TypeUserPasswordReset, true))),
	)

	gomock.InOrder(calls...)
}

func setTestRevokeExpectations(t *testing.T, mock *mocks.MockAutheliaCtx, jti uuid.UUID, action string) {
	t.Helper()

	setTestIdentityVerificationTokenBody(t, mock, newTestIdentityVerificationClaim(t, mock, jti, action), jwt.SigningMethodHS256, testJWTSecret)

	gomock.InOrder(
		mock.StorageMock.
			EXPECT().
			LoadIdentityVerification(mock.Ctx, jti.String()).
			Return(&model.IdentityVerification{JTI: jti, Username: testUsername, Action: action}, nil),
		mock.StorageMock.
			EXPECT().
			RevokeIdentityVerification(mock.Ctx, jti.String(), model.NewNullIP(net.ParseIP("0.0.0.0"))).
			Return(nil),
	)
}

func setTestPasswordResetUsername(t *testing.T, mock *mocks.MockAutheliaCtx) {
	t.Helper()

	us, err := mock.Ctx.GetSession()

	require.NoError(t, err)

	username := testUsername

	us.PasswordResetUsername = &username

	require.NoError(t, mock.Ctx.SaveSession(&us))
}
