// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"database/sql"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/regulation"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestHandle1FAResponse(t *testing.T) {
	testCases := []struct {
		name      string
		targetURI string
		method    string
		expected  string
		expectedf func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			"ShouldRedirectWithoutRequestMethod",
			"https://app.example.com/",
			"",
			`{"status":"OK","data":{"redirect":"https://app.example.com/"}}`,
			nil,
		},
		{
			"ShouldRedirectWithUppercaseRequestMethod",
			"https://app.example.com/",
			fasthttp.MethodGet,
			`{"status":"OK","data":{"redirect":"https://app.example.com/"}}`,
			nil,
		},
		{
			"ShouldRedirectWithLowercaseRequestMethod",
			"https://app.example.com/",
			"get",
			`{"status":"OK","data":{"redirect":"https://app.example.com/"}}`,
			nil,
		},
		{
			"ShouldPreserveFragment",
			"https://app.example.com/#/dashboard",
			fasthttp.MethodGet,
			`{"status":"OK","data":{"redirect":"https://app.example.com/#/dashboard"}}`,
			nil,
		},
		{
			"ShouldPreserveQuery",
			"https://app.example.com/?a=1&b=2",
			fasthttp.MethodGet,
			`{"status":"OK","data":{"redirect":"https://app.example.com/?a=1\u0026b=2"}}`,
			nil,
		},
		{
			"ShouldNotRedirectToUnsafeTargetURI",
			"https://evil.example.org/",
			fasthttp.MethodGet,
			`{"status":"OK"}`,
			nil,
		},
		{
			"ShouldNotRedirectToTargetURIRequiringTwoFactor",
			"https://two-factor.example.com/",
			fasthttp.MethodGet,
			`{"status":"OK"}`,
			nil,
		},
		{
			"ShouldNotRedirectWithoutTargetURI",
			"",
			fasthttp.MethodGet,
			`{"status":"OK"}`,
			nil,
		},
		{
			"ShouldHandleInvalidRequestMethod",
			"https://app.example.com/",
			"GET1",
			`{"status":"KO","code":"authentication_failed","message":"Authentication failed. Check your credentials."}`,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred parsing the target URL 'https://app.example.com/'", "method header with value 'GET1' has invalid characters")
			},
		},
		{
			"ShouldRedactPasswordInUnparsableTargetURI",
			"https://user:secret@app.example.com/%zz",
			fasthttp.MethodGet,
			`{"status":"KO","code":"authentication_failed","message":"Authentication failed. Check your credentials."}`,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred parsing the target URL 'https://app.example.com/%zz'", "error occurred parsing object url: parse \"https://app.example.com/%zz\": invalid url")
			},
		},
		{
			"ShouldRedactPasswordInUnparsableSchemeRelativeTargetURI",
			"//user:secret@app.example.com/%zz",
			fasthttp.MethodGet,
			`{"status":"KO","code":"authentication_failed","message":"Authentication failed. Check your credentials."}`,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred parsing the target URL '//app.example.com/%zz'", "error occurred parsing object url: parse \"//app.example.com/%zz\": invalid url")
			},
		},
		{
			"ShouldRedirectAmbiguousTargetURI",
			"https://app.example.com/a;jsessionid=1",
			fasthttp.MethodGet,
			`{"status":"OK","data":{"redirect":"https://app.example.com/a;jsessionid=1"}}`,
			nil,
		},
		{
			"ShouldHandleInvalidTargetURI",
			"notaurl",
			fasthttp.MethodGet,
			`{"status":"KO","code":"authentication_failed","message":"Authentication failed. Check your credentials."}`,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred parsing the target URL 'notaurl'", "error occurred parsing object url: parse \"notaurl\": invalid URI for request")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			Handle1FAResponse(mock.Ctx, tc.targetURI, tc.method, testUsername, nil)

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))

			if tc.expectedf != nil {
				tc.expectedf(t, mock)
			}
		})
	}
}

func TestHandlePasskeyResponse(t *testing.T) {
	t.Run("ShouldUseTwoFactorResponseWhenTwoFactor", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		HandlePasskeyResponse(mock.Ctx, testRedirectionURLString, fasthttp.MethodGet, testUsername, nil, true)

		mock.Assert200OK(t, redirectResponse{Redirect: testRedirectionURLString})
	})

	t.Run("ShouldUseOneFactorResponseWhenNotTwoFactor", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
			AccessControl: schema.AccessControl{DefaultPolicy: "one_factor"},
		})

		HandlePasskeyResponse(mock.Ctx, testRedirectionURLString, fasthttp.MethodGet, testUsername, nil, false)

		mock.Assert200OK(t, redirectResponse{Redirect: testRedirectionURLString})
	})

	t.Run("ShouldFallBackToDefaultRedirectionURLWhenNoTargetURL", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		HandlePasskeyResponse(mock.Ctx, "", fasthttp.MethodGet, testUsername, nil, true)

		mock.Assert200OK(t, redirectResponse{Redirect: testRedirectionURLString})
	})
}

func TestDoMarkAuthenticationAttempt(t *testing.T) {
	t.Run("ShouldRecordRequestDetailsFromReferer", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		mock.Ctx.Request.Header.SetReferer("https://login.example.com:8080/?rd=https%3A%2F%2Fapp.example.com%2Fpath&rm=POST")

		mock.StorageMock.EXPECT().
			AppendAuthenticationLog(gomock.Any(), gomock.Eq(model.AuthenticationAttempt{
				Username:      testUsername,
				Successful:    true,
				Banned:        false,
				Time:          mock.Clock.Now(),
				Type:          regulation.AuthType1FA,
				RemoteIP:      model.NewNullIPFromString("0.0.0.0"),
				RequestURI:    "https://app.example.com/path",
				RequestMethod: fasthttp.MethodPost,
			})).
			Return(nil)

		doMarkAuthenticationAttempt(mock.Ctx, true, regulation.NewBan(regulation.BanTypeNone, testUsername, nil), regulation.AuthType1FA, nil)
	})

	t.Run("ShouldIgnoreMalformedReferer", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		mock.Ctx.Request.Header.SetReferer("not a url")

		mock.StorageMock.EXPECT().
			AppendAuthenticationLog(gomock.Any(), gomock.Eq(model.AuthenticationAttempt{
				Username:   testUsername,
				Successful: false,
				Banned:     false,
				Time:       mock.Clock.Now(),
				Type:       regulation.AuthType1FA,
				RemoteIP:   model.NewNullIPFromString("0.0.0.0"),
			})).
			Return(nil)

		doMarkAuthenticationAttempt(mock.Ctx, false, regulation.NewBan(regulation.BanTypeNone, testUsername, nil), regulation.AuthType1FA, nil)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Unsuccessful 1FA authentication attempt by user 'john'", nil)
	})

	t.Run("ShouldLogBannedUser", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		mock.StorageMock.EXPECT().
			AppendAuthenticationLog(gomock.Any(), gomock.Any()).
			Return(nil)

		doMarkAuthenticationAttempt(mock.Ctx, false, regulation.NewBan(regulation.BanTypeUser, testUsername, nil), regulation.AuthType1FA, nil)

		assert.Contains(t, mock.Hook.LastEntry().Message, "they are banned until")
	})
}

func TestHandle2FAResponse(t *testing.T) {
	t.Run("ShouldReplyOKWhenNoDefaultRedirectionURL", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		mock.Ctx.Configuration.Session.Cookies[0].DefaultRedirectionURL = nil
		mock.ResetSessionProvider()

		Handle2FAResponse(mock.Ctx, "")

		mock.Assert200OK(t, nil)
	})

	t.Run("ShouldHandleMalformedTargetURI", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		Handle2FAResponse(mock.Ctx, "!@#not a uri")

		mock.Assert200KO(t, messageMFAValidationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), regexpUnsafeTargetURI, regexpAnyError)
	})

	t.Run("ShouldRedactPasswordInUnparsableTargetURI", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		Handle2FAResponse(mock.Ctx, "https://user:secret@app.example.com/%zz")

		mock.Assert200KO(t, messageMFAValidationFailed)

		assert.NotContains(t, mock.Hook.LastEntry().Message, "secret")
	})

	t.Run("ShouldRedactPasswordInUnparsableSchemeRelativeTargetURI", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		Handle2FAResponse(mock.Ctx, "//user:secret@app.example.com/%zz")

		mock.Assert200KO(t, messageMFAValidationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred determining if the URI '//app.example.com/%zz' is safe to redirect to as it could not be parsed", "error occurred parsing object url: parse \"//app.example.com/%zz\": invalid url")
	})

	t.Run("ShouldRedirectAmbiguousTargetURI", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		Handle2FAResponse(mock.Ctx, "https://app.example.com/a;jsessionid=1")

		mock.Assert200OK(t, redirectResponse{Redirect: "https://app.example.com/a;jsessionid=1"})
	})

	t.Run("ShouldReplyOKWhenTargetURIUnsafe", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		Handle2FAResponse(mock.Ctx, "https://not-a-configured-domain.local")

		mock.Assert200OK(t, nil)
	})

	t.Run("ShouldNotRedirectToInvalidHostnameWithinDomain", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		Handle2FAResponse(mock.Ctx, "https://evil.com\uFF0F.example.com/")

		mock.Assert200OK(t, nil)
		assert.NotContains(t, string(mock.Ctx.Response.Body()), "evil.com")
	})
}

func TestHandleFlowResponseOpenIDConnectNoSubflow(t *testing.T) {
	newConsent := func(t *testing.T, mock *mocks.MockAutheliaCtx) *model.OAuth2ConsentSession {
		t.Helper()

		return newTestOIDCConsentSession(t, mock, uuid.Must(uuid.NewRandom()))
	}

	t.Run("ShouldHandleAnonymousUser", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		consent := newConsent(t, mock)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		userSession := session.UserSession{}

		handleFlowResponse(mock.Ctx, &userSession, &authentication.UserDetails{}, consent.ChallengeID.String(), flowNameOpenIDConnect, "", "")

		mock.Assert200KO(t, messageAuthenticationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Failed to redirect for consent as the user is anonymous", nil)
	})

	t.Run("ShouldHandleBadIssuer", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		consent := newConsent(t, mock)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		_, err := mock.Ctx.GetSessionProvider()
		require.NoError(t, err)

		clearForwardedHeaders(mock)

		userSession := newTestOIDCUserSession(1)

		handleFlowResponse(mock.Ctx, &userSession, newTestOIDCUserDetails(), consent.ChallengeID.String(), flowNameOpenIDConnect, "", "")

		mock.Assert200KO(t, messageAuthenticationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred determining the issuer", "missing required X-Forwarded-Host header")
	})

	t.Run("ShouldRedirectToConsentDecisionWhenFormRequiresLogin", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		consent := newConsent(t, mock)
		consent.Form = url.Values{oidc.FormParameterPrompt: []string{oidc.PromptLogin}}.Encode()
		consent.RequestedAt = mock.Ctx.GetClock().Now().Add(time.Hour)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		userSession := newTestOIDCUserSession(1)

		handleFlowResponse(mock.Ctx, &userSession, newTestOIDCUserDetails(), consent.ChallengeID.String(), flowNameOpenIDConnect, "", "")

		body := redirectResponse{}

		mock.GetResponseData(t, &body)

		target, err := url.Parse(body.Redirect)

		require.NoError(t, err)

		assert.Equal(t, oidc.FrontendEndpointPathConsentDecision, target.Path)
		assert.Equal(t, consent.ChallengeID.String(), target.Query().Get(queryArgFlowID))
	})

	t.Run("ShouldRedirectToAuthorizationWhenAuthenticationSufficient", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		consent := newConsent(t, mock)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		userSession := newTestOIDCUserSession(1)

		handleFlowResponse(mock.Ctx, &userSession, newTestOIDCUserDetails(), consent.ChallengeID.String(), flowNameOpenIDConnect, "", "")

		body := redirectResponse{}

		mock.GetResponseData(t, &body)

		target, err := url.Parse(body.Redirect)

		require.NoError(t, err)

		assert.Equal(t, oidc.EndpointPathAuthorization, target.Path)
		assert.Equal(t, consent.ChallengeID.String(), target.Query().Get(queryArgConsentID))
	})

	t.Run("ShouldRedirectToAuthorizationWhenPromptLoginAndMaxAgeZeroAuthenticatedAfterRequested", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		consent := newConsent(t, mock)
		consent.Form = url.Values{oidc.FormParameterPrompt: []string{oidc.PromptLogin}, oidc.FormParameterMaximumAge: []string{"0"}}.Encode()
		consent.RequestedAt = mock.Ctx.GetClock().Now().Add(-time.Hour)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		userSession := newTestOIDCUserSession(1)

		handleFlowResponse(mock.Ctx, &userSession, newTestOIDCUserDetails(), consent.ChallengeID.String(), flowNameOpenIDConnect, "", "")

		body := redirectResponse{}

		mock.GetResponseData(t, &body)

		target, err := url.Parse(body.Redirect)

		require.NoError(t, err)

		assert.Equal(t, oidc.EndpointPathAuthorization, target.Path)
		assert.Equal(t, consent.ChallengeID.String(), target.Query().Get(queryArgConsentID))
	})

	t.Run("ShouldHandleMalformedFormOnConsentSession", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		consent := newConsent(t, mock)
		consent.Form = "%zz"

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		userSession := newTestOIDCUserSession(1)

		handleFlowResponse(mock.Ctx, &userSession, newTestOIDCUserDetails(), consent.ChallengeID.String(), flowNameOpenIDConnect, "", "")

		assertConsentCompletionRedirect(t, mock, "", "")

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred getting the original form from the consent session", regexpAnyError)
	})

	t.Run("ShouldHandleMalformedFlowID", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		userSession := newTestOIDCUserSession(1)

		handleFlowResponse(mock.Ctx, &userSession, newTestOIDCUserDetails(), "not-a-uuid", flowNameOpenIDConnect, "", "")

		assertConsentCompletionRedirect(t, mock, "", "")

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred parsing the consent session flow id", regexpAnyError)
	})

	t.Run("ShouldHandleUnknownConsentSession", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		flowID := uuid.Must(uuid.NewRandom())

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), flowID).
			Return(nil, sql.ErrNoRows)

		userSession := newTestOIDCUserSession(1)

		handleFlowResponse(mock.Ctx, &userSession, newTestOIDCUserDetails(), flowID.String(), flowNameOpenIDConnect, "", "")

		assertConsentCompletionRedirect(t, mock, "", "")

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred loading the consent session", "sql: no rows in result set")
	})

	t.Run("ShouldHandleConsentSessionAlreadyRespondedTo", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		consent := newConsent(t, mock)
		consent.SetRespondedAt(mock.Ctx.GetClock().Now().Add(-time.Minute), 0)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		userSession := newTestOIDCUserSession(1)

		handleFlowResponse(mock.Ctx, &userSession, newTestOIDCUserDetails(), consent.ChallengeID.String(), flowNameOpenIDConnect, "", "")

		assertConsentCompletionRedirect(t, mock, "", "")

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Failed to process consent session as it has already been responded to", nil)
	})

	t.Run("ShouldHandleUnregisteredClient", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = nil

		setupTestOIDCProvider(t, mock, config)

		consent := newConsent(t, mock)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		userSession := newTestOIDCUserSession(1)

		handleFlowResponse(mock.Ctx, &userSession, newTestOIDCUserDetails(), consent.ChallengeID.String(), flowNameOpenIDConnect, "", "")

		assertConsentCompletionRedirect(t, mock, "", "")

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred loading the client for the consent session", regexpAnyError)
	})
}

func TestHandleFlowResponseOpenIDConnectErrorDebug(t *testing.T) {
	setup := func(t *testing.T, debug bool) *mocks.MockAutheliaCtx {
		t.Helper()

		mock := mocks.NewMockAutheliaCtx(t)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}
		config.EnableClientDebugMessages = debug

		setupTestOIDCProvider(t, mock, config)

		return mock
	}

	respondedConsent := func(t *testing.T, mock *mocks.MockAutheliaCtx) *model.OAuth2ConsentSession {
		t.Helper()

		consent := newTestOIDCConsentSession(t, mock, uuid.Must(uuid.NewRandom()))
		consent.SetRespondedAt(mock.Ctx.GetClock().Now().Add(-time.Minute), 0)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		return consent
	}

	t.Run("ShouldExcludeSpecificCauseWhenDebugDisabled", func(t *testing.T) {
		mock := setup(t, false)
		defer mock.Close()

		consent := respondedConsent(t, mock)

		userSession := newTestOIDCUserSession(1)

		handleFlowResponse(mock.Ctx, &userSession, newTestOIDCUserDetails(), consent.ChallengeID.String(), flowNameOpenIDConnect, "", "")

		assertConsentCompletionRedirect(t, mock, "", "")
	})

	t.Run("ShouldIncludeSpecificCauseWhenDebugEnabled", func(t *testing.T) {
		mock := setup(t, true)
		defer mock.Close()

		consent := respondedConsent(t, mock)

		userSession := newTestOIDCUserSession(1)

		handleFlowResponse(mock.Ctx, &userSession, newTestOIDCUserDetails(), consent.ChallengeID.String(), flowNameOpenIDConnect, "", "")

		assertConsentCompletionRedirect(t, mock, "", "invalid_request: "+oidc.ErrConsentCouldNotPerform.HintField)
	})

	t.Run("ShouldFallBackToDescriptionWhenCauseHasNoHint", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = nil
		config.EnableClientDebugMessages = true

		setupTestOIDCProvider(t, mock, config)

		consent := newTestOIDCConsentSession(t, mock, uuid.Must(uuid.NewRandom()))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		userSession := newTestOIDCUserSession(1)

		handleFlowResponse(mock.Ctx, &userSession, newTestOIDCUserDetails(), consent.ChallengeID.String(), flowNameOpenIDConnect, "", "")

		assertConsentCompletionRedirect(t, mock, "", "invalid_client: "+oauthelia2.ErrInvalidClient.DescriptionField)
	})

	t.Run("ShouldIncludeSpecificCauseForDeviceSubflowWhenDebugEnabled", func(t *testing.T) {
		mock := setup(t, true)
		defer mock.Close()

		userSession := newTestOIDCUserSession(1)

		handleFlowResponse(mock.Ctx, &userSession, newTestOIDCUserDetails(), "", flowNameOpenIDConnect, flowOpenIDConnectSubFlowNameDeviceAuthorization, strings.Repeat("A", 33))

		assertConsentCompletionRedirect(t, mock, flowOpenIDConnectSubFlowNameDeviceAuthorization, "invalid_request: "+oidc.ErrDeviceCodeMalformedUserCode.HintField)
	})
}

func TestHandle1FAResponseShouldIgnoreFragmentForRequiredLevel(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains:   []string{"app.example.com"},
					Resources: []regexp.Regexp{*regexp.MustCompile("^/admin$")},
					Policy:    "two_factor",
				},
			},
		},
	})

	Handle1FAResponse(mock.Ctx, "https://app.example.com/admin#x", fasthttp.MethodGet, testUsername, nil)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	assert.NotContains(t, string(mock.Ctx.Response.Body()), "redirect")
	assert.Equal(t, "https://app.example.com/admin requires 2FA, cannot be redirected yet", mock.Hook.LastEntry().Message)
}
