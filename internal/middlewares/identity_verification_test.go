// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares_test

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/templates"
)

func TestIdentityVerificationStart_ShouldPanic(t *testing.T) {
	assert.PanicsWithError(t, "identity verification requires an identity retriever", func() {
		middlewares.IdentityVerificationStart(newArgs(nil), nil)
	})
}

func TestShouldFailStartingProcessIfUserHasNoEmailAddress(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	retriever := func(ctx *middlewares.AutheliaCtx) (*session.Identity, error) {
		return nil, fmt.Errorf("User does not have any email")
	}

	middlewares.IdentityVerificationStart(newArgs(retriever), nil)(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	assert.Equal(t, "User does not have any email", mock.Hook.LastEntry().Message)
}

func TestShouldFailIfJWTCannotBeSaved(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret = testJWTSecret
	mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTAlgorithm = ""

	mock.StorageMock.EXPECT().
		SaveIdentityVerification(mock.Ctx, gomock.Any()).
		Return(fmt.Errorf("cannot save"))

	args := newArgs(defaultRetriever)
	middlewares.IdentityVerificationStart(args, middlewares.NewTimingAttackDelay(10, time.Millisecond*10))(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	mock.AssertLastLogMessage(t, "Error occurred saving the identity verification", "cannot save")
}

func TestShouldFailSendingAnEmail(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret = testJWTSecret
	mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTAlgorithm = "HS512"
	mock.Ctx.Request.Header.Add(fasthttp.HeaderXForwardedProto, "http")
	mock.Ctx.Request.Header.Add(fasthttp.HeaderXForwardedHost, "host")

	mock.StorageMock.EXPECT().
		SaveIdentityVerification(mock.Ctx, gomock.Any()).
		Return(nil)

	mock.NotifierMock.EXPECT().
		Send(gomock.Eq(mock.Ctx), gomock.Eq(mail.Address{Address: "john@example.com"}), gomock.Eq("Title"), gomock.Any(), gomock.Any()).
		Return(fmt.Errorf("no notif"))

	mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(condIdentityVerification(false))).
		Times(1)

	args := newArgs(defaultRetriever)
	middlewares.IdentityVerificationStart(args, nil)(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	mock.AssertLastLogMessage(t, "Error occurred sending the identity verification email", "no notif")
}

func TestShouldSucceedIdentityVerificationStartProcess(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret = testJWTSecret
	mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTAlgorithm = "HS384"
	mock.Ctx.Request.Header.Add(fasthttp.HeaderXForwardedProto, "http")
	mock.Ctx.Request.Header.Add(fasthttp.HeaderXForwardedHost, "host")

	mock.StorageMock.EXPECT().
		SaveIdentityVerification(mock.Ctx, gomock.Any()).
		Return(nil)

	mock.NotifierMock.EXPECT().
		Send(gomock.Eq(mock.Ctx), gomock.Eq(mail.Address{Address: "john@example.com"}), gomock.Eq("Title"), gomock.Any(), gomock.Any()).
		Return(nil)

	mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(condIdentityVerification(true))).
		Times(1)

	args := newArgs(defaultRetriever)
	middlewares.IdentityVerificationStart(args, nil)(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	defer mock.Close()
}

func TestShouldSucceedIdentityVerificationStartProcessHS256(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret = testJWTSecret
	mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTAlgorithm = "HS256"
	mock.Ctx.Request.Header.Add(fasthttp.HeaderXForwardedProto, "http")
	mock.Ctx.Request.Header.Add(fasthttp.HeaderXForwardedHost, "host")

	mock.StorageMock.EXPECT().
		SaveIdentityVerification(mock.Ctx, gomock.Any()).
		Return(nil)

	mock.NotifierMock.EXPECT().
		Send(gomock.Eq(mock.Ctx), gomock.Eq(mail.Address{Address: "john@example.com"}), gomock.Eq("Title"), gomock.Any(), gomock.Any()).
		Return(nil)

	mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(condIdentityVerification(true))).
		Times(1)

	args := newArgs(defaultRetriever)
	middlewares.IdentityVerificationStart(args, nil)(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	defer mock.Close()
}

func TestIdentityVerificationStart(t *testing.T) {
	testCases := []struct {
		Name        string
		Setup       func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Retriever   func(ctx *middlewares.AutheliaCtx) (*session.Identity, error)
		Delay       bool
		DelayResult bool
		Assert      func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldReturnErrorWhenSaveFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().SaveIdentityVerification(mock.Ctx, gomock.Any()).Return(errors.New("cannot save"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert200KO(t, middlewares.ErrorMessageOperationFailed)
				mock.AssertLastLogMessage(t, "Error occurred saving the identity verification", "cannot save")
			},
		},
		{
			Name: "ShouldReturnErrorWhenNotifierFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().SaveIdentityVerification(mock.Ctx, gomock.Any()).Return(nil)
				mock.NotifierMock.EXPECT().Send(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(errors.New("no notif"))
				mock.EventsMock.EXPECT().Emit(mock.Ctx, gomock.Cond(condIdentityVerification(false)))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert200KO(t, middlewares.ErrorMessageOperationFailed)
				mock.AssertLastLogMessage(t, "Error occurred sending the identity verification email", "no notif")
			},
		},
		{
			Name: "ShouldReturnErrorWhenIssuerUnknown",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "http")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert200KO(t, middlewares.ErrorMessageOperationFailed)
				mock.AssertLastLogMessage(t, "Error occurred determining issuer for identity verification", "invalid X-Forwarded-Proto header value 'http'")
			},
		},
		{
			Name: "ShouldDelayAsFailureWhenNotifierFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().SaveIdentityVerification(mock.Ctx, gomock.Any()).Return(nil)
				mock.NotifierMock.EXPECT().Send(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(errors.New("no notif"))
				mock.EventsMock.EXPECT().Emit(mock.Ctx, gomock.Cond(condIdentityVerification(false)))
			},
			Delay:       true,
			DelayResult: false,
		},
		{
			Name: "ShouldDelayAsSuccessOnlyAfterMailIsSent",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().SaveIdentityVerification(mock.Ctx, gomock.Any()).Return(nil)
				mock.NotifierMock.EXPECT().Send(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
				mock.EventsMock.EXPECT().Emit(mock.Ctx, gomock.Cond(condIdentityVerification(true)))
			},
			Delay:       true,
			DelayResult: true,
		},
		{
			Name: "ShouldDelayAsFailureWhenIdentityUnknown",
			Retriever: func(ctx *middlewares.AutheliaCtx) (*session.Identity, error) {
				return nil, errors.New("unknown")
			},
			Delay:       true,
			DelayResult: false,
		},
		{
			Name: "ShouldNotDelayWhenIssuerUnknown",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "http")
			},
			Delay: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret = testJWTSecret

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			retriever := tc.Retriever

			if retriever == nil {
				retriever = defaultRetriever
			}

			var delayer middlewares.Delayer

			if tc.Assert == nil {
				mockDelayer := mocks.NewMockDelayer(mock.Ctrl)

				if tc.Delay {
					mockDelayer.EXPECT().Delay(gomock.Any(), gomock.Any(), gomock.Any()).Do(func(_ middlewares.TimingContext, _ time.Time, successfulPtr *bool) {
						assert.Equal(t, tc.DelayResult, *successfulPtr)
					})
				}

				delayer = mockDelayer
			}

			middlewares.IdentityVerificationStart(newArgs(retriever), delayer)(mock.Ctx)

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestMintTokenAndSendPasswordResetEmail(t *testing.T) {
	testCases := []struct {
		Name      string
		Algorithm string
		Secret    string
		Signer    middlewares.IdentityVerificationSigner
		Setup     func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Err       string
	}{
		{
			Name:      "ShouldSendWithHS256",
			Algorithm: "HS256",
			Secret:    testJWTSecret,
		},
		{
			Name:      "ShouldSendWithHS384",
			Algorithm: "HS384",
			Secret:    testJWTSecret,
		},
		{
			Name:      "ShouldSendWithHS512",
			Algorithm: "HS512",
			Secret:    testJWTSecret,
		},
		{
			Name:   "ShouldSendWithDefaultAlgorithm",
			Secret: testJWTSecret,
		},
		{
			Name:      "ShouldSendWithEmptySecret",
			Algorithm: "HS256",
			Secret:    "",
		},
		{
			Name:      "ShouldFailWhenSigningFails",
			Algorithm: "HS256",
			Secret:    testJWTSecret,
			Signer: func(token *jwt.Token, secret []byte) (string, error) {
				return "", errors.New("cannot sign")
			},
			Err: "cannot sign",
		},
		{
			Name:      "ShouldFailWhenStorageFails",
			Algorithm: "HS256",
			Secret:    testJWTSecret,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().SaveIdentityVerification(mock.Ctx, gomock.Any()).Return(errors.New("cannot save"))
			},
			Err: "cannot save",
		},
		{
			Name:      "ShouldFailWhenNotifierFails",
			Algorithm: "HS256",
			Secret:    testJWTSecret,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().SaveIdentityVerification(mock.Ctx, gomock.Any()).Return(nil)
				mock.NotifierMock.EXPECT().Send(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(errors.New("no notif"))
				mock.EventsMock.EXPECT().Emit(mock.Ctx, gomock.Cond(condIdentityVerification(false)))
			},
			Err: "no notif",
		},
		{
			Name:      "ShouldFailWhenIssuerUnknown",
			Algorithm: "HS256",
			Secret:    testJWTSecret,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "http")
			},
			Err: "invalid X-Forwarded-Proto header value 'http'",
		},
		{
			Name:      "ShouldFailWhenIdentifierGenerationFails",
			Algorithm: "HS256",
			Secret:    testJWTSecret,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				uuid.SetRand(strings.NewReader(""))

				t.Cleanup(func() {
					uuid.SetRand(nil)
				})
			},
			Err: "EOF",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret = tc.Secret
			mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTAlgorithm = tc.Algorithm

			if tc.Setup != nil {
				tc.Setup(t, mock)
			} else if tc.Err == "" {
				mock.StorageMock.EXPECT().SaveIdentityVerification(mock.Ctx, gomock.Any()).Return(nil)
				mock.NotifierMock.EXPECT().
					Send(gomock.Any(), gomock.Any(), gomock.Eq("Title"), gomock.Any(), gomock.Any()).
					Do(func(_ any, _ mail.Address, _ string, _ any, data any) {
						values, ok := data.(templates.EmailIdentityVerificationJWTValues)
						require.True(t, ok)

						assert.True(t, strings.HasPrefix(values.LinkURL, "https://login.example.com:8080/target?token="), values.LinkURL)
						assert.True(t, strings.HasPrefix(values.RevocationLinkURL, "https://login.example.com:8080/revoke?token="), values.RevocationLinkURL)

						link, err := url.Parse(values.LinkURL)
						require.NoError(t, err)

						revoke, err := url.Parse(values.RevocationLinkURL)
						require.NoError(t, err)

						assert.NotEmpty(t, link.Query().Get("token"))
						assert.Equal(t, link.Query().Get("token"), revoke.Query().Get("token"))
						assert.Equal(t, "Register", values.LinkText)
						assert.Equal(t, "Revoke", values.RevocationLinkText)
					}).
					Return(nil)
				mock.EventsMock.EXPECT().Emit(mock.Ctx, gomock.Cond(condIdentityVerification(true)))
			}

			args := newArgs(nil)
			args.RevokeEndpoint = "/revoke"
			args.MailButtonRevokeContent = "Revoke"

			var err error

			if tc.Signer != nil {
				err = middlewares.MintTokenWithSignerAndSendEmail(mock.Ctx, args, &session.Identity{Username: "john", Email: "john@example.com"}, tc.Signer)
			} else {
				err = middlewares.MintTokenAndSendPasswordResetEmail(mock.Ctx, args, &session.Identity{Username: "john", Email: "john@example.com"})
			}

			if tc.Err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Err)
			}
		})
	}
}

func TestIdentityVerificationFinish(t *testing.T) {
	testCases := []struct {
		Name           string
		Action         string
		Args           middlewares.IdentityVerificationFinishArgs
		Accepted       bool
		ExpectedLog    string
		ExpectedAction string
	}{
		{
			Name:   "ShouldUseIsActionValidFuncWhenSet",
			Action: "OTHER_ACTION",
			Args: middlewares.IdentityVerificationFinishArgs{
				ActionClaim:       "EXP_ACTION",
				IsActionValidFunc: func(ctx *middlewares.AutheliaCtx, action string) bool { return action == "OTHER_ACTION" },
			},
			Accepted:       true,
			ExpectedAction: "OTHER_ACTION",
		},
		{
			Name:   "ShouldRejectWhenIsActionValidFuncRefuses",
			Action: "EXP_ACTION",
			Args: middlewares.IdentityVerificationFinishArgs{
				ActionClaim:       "EXP_ACTION",
				IsActionValidFunc: func(ctx *middlewares.AutheliaCtx, action string) bool { return false },
			},
			ExpectedLog: "Error occurred handling the identity verification token, the token action 'EXP_ACTION' is not allowed by the endpoint",
		},
		{
			Name:        "ShouldCompareActionClaimWhenFuncIsNil",
			Action:      "OTHER_ACTION",
			Args:        middlewares.IdentityVerificationFinishArgs{ActionClaim: "EXP_ACTION"},
			ExpectedLog: "Error occurred handling the identity verification token, the token action 'OTHER_ACTION' does not match the endpoint action 'EXP_ACTION' which is not allowed",
		},
		{
			Name:           "ShouldPassActionToNext",
			Action:         "EXP_ACTION",
			Args:           middlewares.IdentityVerificationFinishArgs{ActionClaim: "EXP_ACTION"},
			Accepted:       true,
			ExpectedAction: "EXP_ACTION",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret = testJWTSecret

			token, verification := createToken(t, mock, "john", tc.Action, time.Now().Add(time.Minute))

			mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"token":"%s"}`, token))

			mock.StorageMock.EXPECT().
				FindIdentityVerification(mock.Ctx, verification.JTI.String()).
				Return(true, nil)

			if tc.Accepted {
				mock.StorageMock.EXPECT().
					ConsumeIdentityVerification(mock.Ctx, verification.JTI.String(), model.NewNullIP(mock.Ctx.RemoteIP())).
					Return(nil)
			}

			var (
				called                       bool
				actualUsername, actualAction string
			)

			middlewares.IdentityVerificationFinish(tc.Args, func(ctx *middlewares.AutheliaCtx, username, action string) {
				called, actualUsername, actualAction = true, username, action
			})(mock.Ctx)

			assert.Equal(t, tc.Accepted, called)

			if tc.Accepted {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, "", string(mock.Ctx.Response.Body()))
				assert.Equal(t, "john", actualUsername)
				assert.Equal(t, tc.ExpectedAction, actualAction)
			} else {
				mock.Assert200KO(t, middlewares.ErrorMessageOperationFailed)
				mock.AssertLastLogMessage(t, tc.ExpectedLog, "")
			}
		})
	}
}

func TestRunIdentityVerificationFinish(t *testing.T) {
	s := new(IdentityVerificationFinishProcess)
	suite.Run(t, s)
}

const testJWTSecret = "abc"

type IdentityVerificationFinishProcess struct {
	suite.Suite

	mock *mocks.MockAutheliaCtx
}

func (s *IdentityVerificationFinishProcess) SetupTest() {
	s.mock = mocks.NewMockAutheliaCtx(s.T())

	s.mock.Ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret = testJWTSecret
}

func (s *IdentityVerificationFinishProcess) TearDownTest() {
	s.mock.Close()
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfJSONBodyIsMalformed() {
	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred parsing the identity verification request", "jsontext: unexpected EOF")
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfTokenIsProvidedMoreThanOnce() {
	s.mock.Ctx.Request.SetBodyString(`{"token":"first","token":"second"}`)
	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred parsing the identity verification request", `jsontext: duplicate object member name "token"`)
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfTokenIsNotProvided() {
	s.mock.Ctx.Request.SetBodyString("{}")
	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageOperationFailed)
	assert.Equal(s.T(), "No token was provided for identity verification", s.mock.Hook.LastEntry().Message)
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfTokenIsNotFoundInDB() {
	token, verification := createToken(s.T(), s.mock, "john", "Login",
		time.Now().Add(1*time.Minute))

	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", token))

	s.mock.StorageMock.EXPECT().
		FindIdentityVerification(s.mock.Ctx, gomock.Eq(verification.JTI.String())).
		Return(false, nil)

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageIdentityTokenUsed)
	assert.Equal(s.T(), "Error occurred looking up identity verification during the validation phase, the token was not found in the database which could indicate it was never generated or was already used", s.mock.Hook.LastEntry().Message)
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfTokenIsInvalid() {
	s.mock.Ctx.Request.SetBodyString("{\"token\":\"abc\"}")

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageOperationFailed)
	assert.Equal(s.T(), "Error occurred validating the identity verification token as it appears to be malformed, this potentially can occur if you've not copied the full link", s.mock.Hook.LastEntry().Message)
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfTokenExpired() {
	args := newArgs(defaultRetriever)
	token, _ := createToken(s.T(), s.mock, "john", args.ActionClaim,
		time.Now().Add(-1*time.Minute))
	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", token))

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageIdentityTokenExpired)
	assert.Equal(s.T(), "Error occurred validating the identity verification token validity period as it appears to be expired", s.mock.Hook.LastEntry().Message)
}

func (s *IdentityVerificationFinishProcess) TestShouldFailForWrongAction() {
	token, verification := createToken(s.T(), s.mock, "", "",
		time.Now().Add(1*time.Minute))
	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", token))

	s.mock.StorageMock.EXPECT().
		FindIdentityVerification(s.mock.Ctx, gomock.Eq(verification.JTI.String())).
		Return(true, nil)

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageOperationFailed)
	assert.Equal(s.T(), "Error occurred handling the identity verification token, the token action '' does not match the endpoint action 'EXP_ACTION' which is not allowed", s.mock.Hook.LastEntry().Message)
}

func (s *IdentityVerificationFinishProcess) TestShouldFailForWrongUser() {
	token, verification := createToken(s.T(), s.mock, "harry", "EXP_ACTION",
		time.Now().Add(1*time.Minute))
	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", token))

	s.mock.StorageMock.EXPECT().
		FindIdentityVerification(s.mock.Ctx, gomock.Eq(verification.JTI.String())).
		Return(true, nil)

	args := newFinishArgs()
	args.IsTokenUserValidFunc = func(ctx *middlewares.AutheliaCtx, username string) bool { return false }
	middlewares.IdentityVerificationFinish(args, next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageOperationFailed)
	assert.Equal(s.T(), "Error occurred handling the identity verification token, the user is not allowed to use this token", s.mock.Hook.LastEntry().Message)
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfTokenCannotBeRemovedFromDB() {
	token, verification := createToken(s.T(), s.mock, "john", "EXP_ACTION",
		time.Now().Add(1*time.Minute))
	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", token))

	s.mock.StorageMock.EXPECT().
		FindIdentityVerification(s.mock.Ctx, gomock.Eq(verification.JTI.String())).
		Return(true, nil)

	s.mock.StorageMock.EXPECT().
		ConsumeIdentityVerification(s.mock.Ctx, gomock.Eq(verification.JTI.String()), gomock.Eq(model.NewNullIP(s.mock.Ctx.RemoteIP()))).
		Return(fmt.Errorf("cannot remove"))

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageOperationFailed)
	assert.Equal(s.T(), "Error occurred consuming the identity verification during the validation phase", s.mock.Hook.LastEntry().Message)
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfIssuerCannotBeDetermined() {
	s.mock.Ctx.Request.Header.Del(fasthttp.HeaderXForwardedHost)
	s.mock.Ctx.Request.SetBodyString("{\"token\":\"abc\"}")

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred determining the issuer", "missing required X-Forwarded-Host header")
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfSessionCannotBeRegenerated() {
	token, verification := createToken(s.T(), s.mock, "john", "EXP_ACTION",
		time.Now().Add(1*time.Minute))
	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", token))

	s.mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")

	s.mock.StorageMock.EXPECT().
		FindIdentityVerification(s.mock.Ctx, gomock.Eq(verification.JTI.String())).
		Return(true, nil)

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Unable to regenerate session during identity verification", "unable to regenerate user session: unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")
}

func (s *IdentityVerificationFinishProcess) TestShouldNotRegenerateSessionBeforeTokenIsValidated() {
	testCases := []struct {
		name  string
		setup func(t *testing.T)
	}{
		{
			"ShouldNotRegenerateOnMalformedToken",
			func(t *testing.T) {
				s.mock.Ctx.Request.SetBodyString("{\"token\":\"abc\"}")
			},
		},
		{
			"ShouldNotRegenerateOnExpiredToken",
			func(t *testing.T) {
				token, _ := createToken(s.T(), s.mock, "john", "EXP_ACTION", time.Now().Add(-1*time.Minute))
				s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", token))
			},
		},
		{
			"ShouldNotRegenerateOnInvalidSignature",
			func(t *testing.T) {
				claims := createClaims(s.T(), s.mock, uuid.New(), time.Now().Add(1*time.Minute))
				s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", createTokenFromClaims(s.T(), claims, jwt.SigningMethodHS256, "not-the-configured-secret")))
			},
		},
	}

	for _, tc := range testCases {
		s.T().Run(tc.name, func(t *testing.T) {
			s.SetupTest()

			defer s.TearDownTest()

			userSession := newTestAnonymousSessionWithState()

			require.NoError(t, s.mock.Ctx.SaveSession(&userSession))

			before := string(s.mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session"))

			require.NotEmpty(t, before)

			tc.setup(t)

			middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

			assert.Equal(t, before, string(s.mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session")))
		})
	}
}

func (s *IdentityVerificationFinishProcess) TestShouldRegenerateSessionBeforeConsumingToken() {
	token, verification := createToken(s.T(), s.mock, "john", "EXP_ACTION",
		time.Now().Add(1*time.Minute))
	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", token))

	s.mock.StorageMock.EXPECT().
		FindIdentityVerification(s.mock.Ctx, gomock.Eq(verification.JTI.String())).
		Return(true, nil)

	s.mock.StorageMock.EXPECT().
		ConsumeIdentityVerification(s.mock.Ctx, gomock.Eq(verification.JTI.String()), gomock.Eq(model.NewNullIP(s.mock.Ctx.RemoteIP()))).
		Return(fmt.Errorf("cannot consume"))

	userSession := newTestAnonymousSessionWithState()

	require.NoError(s.T(), s.mock.Ctx.SaveSession(&userSession))

	before := string(s.mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session"))

	require.NotEmpty(s.T(), before)

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageOperationFailed)
	assert.NotEqual(s.T(), before, string(s.mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session")))
}

func (s *IdentityVerificationFinishProcess) TestShouldRegenerateSessionForPreventingSessionFixation() {
	token, verification := createToken(s.T(), s.mock, "john", "EXP_ACTION",
		time.Now().Add(1*time.Minute))
	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", token))

	s.mock.StorageMock.EXPECT().
		FindIdentityVerification(s.mock.Ctx, gomock.Eq(verification.JTI.String())).
		Return(true, nil)

	s.mock.StorageMock.EXPECT().
		ConsumeIdentityVerification(s.mock.Ctx, gomock.Eq(verification.JTI.String()), gomock.Eq(model.NewNullIP(s.mock.Ctx.RemoteIP()))).
		Return(nil)

	userSession := newTestAnonymousSessionWithState()

	require.NoError(s.T(), s.mock.Ctx.SaveSession(&userSession))

	before := string(s.mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session"))

	require.NotEmpty(s.T(), before)

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	assert.Equal(s.T(), fasthttp.StatusOK, s.mock.Ctx.Response.StatusCode())
	assert.NotEqual(s.T(), before, string(s.mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session")))
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfTokenIsNotValidYet() {
	claims := createClaims(s.T(), s.mock, uuid.New(), time.Now().Add(1*time.Minute))
	claims.NotBefore = jwt.NewNumericDate(time.Now().Add(1 * time.Minute))

	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", createTokenFromClaims(s.T(), claims, jwt.SigningMethodHS256, testJWTSecret)))

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageIdentityTokenNotYetValid)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred validating the identity verification token validity period as it appears to only be valid in the future", "token has invalid claims: token is not valid yet")
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfTokenSignatureIsInvalid() {
	claims := createClaims(s.T(), s.mock, uuid.New(), time.Now().Add(1*time.Minute))

	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", createTokenFromClaims(s.T(), claims, jwt.SigningMethodHS256, "not-the-configured-secret")))

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageIdentityTokenInvalidSignature)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred validating the identity verification token signature", "token signature is invalid: signature is invalid")
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfTokenSigningAlgorithmIsNotConfigured() {
	claims := createClaims(s.T(), s.mock, uuid.New(), time.Now().Add(1*time.Minute))

	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", createTokenFromClaims(s.T(), claims, jwt.SigningMethodHS512, testJWTSecret)))

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageIdentityTokenInvalidSignature)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred validating the identity verification token signature", "token signature is invalid: signing method HS512 is invalid")
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfTokenIssuerIsInvalid() {
	claims := createClaims(s.T(), s.mock, uuid.New(), time.Now().Add(1*time.Minute))
	claims.Issuer = "https://auth.notexample.com"

	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", createTokenFromClaims(s.T(), claims, jwt.SigningMethodHS256, testJWTSecret)))

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred validating the identity verification token", "token has invalid claims: token has invalid issuer")
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfTokenClaimsAreMalformed() {
	claims := createClaims(s.T(), s.mock, uuid.New(), time.Now().Add(1*time.Minute))
	claims.ID = "not-a-uuid"

	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", createTokenFromClaims(s.T(), claims, jwt.SigningMethodHS256, testJWTSecret)))

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred validating the identity verification token claims as they appear to be malformed", "invalid UUID length: 10")
}

func (s *IdentityVerificationFinishProcess) TestShouldFailIfLookupErrors() {
	token, verification := createToken(s.T(), s.mock, "john", "EXP_ACTION",
		time.Now().Add(1*time.Minute))
	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", token))

	s.mock.StorageMock.EXPECT().
		FindIdentityVerification(s.mock.Ctx, gomock.Eq(verification.JTI.String())).
		Return(false, fmt.Errorf("failed to lookup"))

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	s.mock.Assert200KO(s.T(), middlewares.ErrorMessageOperationFailed)
	s.mock.AssertLastLogMessage(s.T(), "Error occurred looking up identity verification during the validation phase", "failed to lookup")
}

func (s *IdentityVerificationFinishProcess) TestShouldReturn200OnFinishComplete() {
	token, verification := createToken(s.T(), s.mock, "john", "EXP_ACTION",
		time.Now().Add(1*time.Minute))
	s.mock.Ctx.Request.SetBodyString(fmt.Sprintf("{\"token\":\"%s\"}", token))

	s.mock.StorageMock.EXPECT().
		FindIdentityVerification(s.mock.Ctx, gomock.Eq(verification.JTI.String())).
		Return(true, nil)

	s.mock.StorageMock.EXPECT().
		ConsumeIdentityVerification(s.mock.Ctx, gomock.Eq(verification.JTI.String()), gomock.Eq(model.NewNullIP(s.mock.Ctx.RemoteIP()))).
		Return(nil)

	middlewares.IdentityVerificationFinish(newFinishArgs(), next)(s.mock.Ctx)

	assert.Equal(s.T(), fasthttp.StatusOK, s.mock.Ctx.Response.StatusCode())
}

func condIdentityVerification(sent bool) func(event *events.Event) bool {
	return func(event *events.Event) bool {
		data, ok := event.Data.(*events.DataIdentityVerification)
		if !ok {
			return false
		}

		notification := data.Notification

		if notification == nil || notification.Sent != sent || (notification.Error != "") == sent {
			return false
		}

		return event.Type == events.TypeUserIdentityVerificationStarted && data.Action == "Claim" && data.Username == "john" && slices.Equal(data.Emails, []string{"john@example.com"}) &&
			data.Actor.Username == "john" && data.Actor.Role == events.ActorRoleUser
	}
}

func newArgs(retriever func(ctx *middlewares.AutheliaCtx) (*session.Identity, error)) middlewares.IdentityVerificationStartArgs {
	return middlewares.IdentityVerificationStartArgs{
		ActionClaim:           "Claim",
		MailButtonContent:     "Register",
		MailTitle:             "Title",
		TargetEndpoint:        "/target",
		IdentityRetrieverFunc: retriever,
	}
}

func defaultRetriever(ctx *middlewares.AutheliaCtx) (*session.Identity, error) {
	return &session.Identity{
		Username: "john",
		Email:    "john@example.com",
	}, nil
}

func createToken(t *testing.T, ctx *mocks.MockAutheliaCtx, username, action string, expiresAt time.Time) (data string, verification model.IdentityVerification) {
	t.Helper()

	verification = model.NewIdentityVerification(uuid.New(), username, action, ctx.Ctx.RemoteIP(), time.Minute*5)

	verification.ExpiresAt = expiresAt

	issuerURL, err := ctx.Ctx.IssuerURL()
	require.NoError(t, err)

	claims := verification.ToIdentityVerificationClaim(issuerURL)

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	ss, _ := token.SignedString([]byte(ctx.Ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret))

	return ss, verification
}

func next(ctx *middlewares.AutheliaCtx, username, action string) {}

func newFinishArgs() middlewares.IdentityVerificationFinishArgs {
	return middlewares.IdentityVerificationFinishArgs{
		ActionClaim:          "EXP_ACTION",
		IsTokenUserValidFunc: func(ctx *middlewares.AutheliaCtx, username string) bool { return true },
	}
}

func createClaims(t *testing.T, ctx *mocks.MockAutheliaCtx, jti uuid.UUID, expiresAt time.Time) (claims *model.IdentityVerificationClaim) {
	t.Helper()

	issuerURL, err := ctx.Ctx.IssuerURL()
	require.NoError(t, err)

	verification := model.NewIdentityVerification(jti, "john", "EXP_ACTION", ctx.Ctx.RemoteIP(), time.Minute*5)

	verification.ExpiresAt = expiresAt

	return verification.ToIdentityVerificationClaim(issuerURL)
}

func createTokenFromClaims(t *testing.T, claims *model.IdentityVerificationClaim, method jwt.SigningMethod, secret string) (data string) {
	t.Helper()

	data, err := jwt.NewWithClaims(method, claims).SignedString([]byte(secret))
	require.NoError(t, err)

	return data
}

func newTestAnonymousSessionWithState() session.UserSession {
	userSession := session.NewDefaultUserSession()

	username := "john"

	userSession.PasswordResetUsername = &username

	return userSession
}
