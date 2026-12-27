// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestLogoutPOST(t *testing.T) {
	testCases := []struct {
		name      string
		setup     func(t *testing.T, mock *mocks.MockAutheliaCtx)
		have      string
		expected  string
		expectedf func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			"ShouldHandleNoTargetURL",
			nil,
			`{}`,
			`{"status":"OK","data":{"safeTargetURL":false}}`,
			nil,
		},
		{
			"ShouldHandleSafeTargetURL",
			nil,
			`{"targetURL":"https://www.example.com"}`,
			`{"status":"OK","data":{"safeTargetURL":true}}`,
			nil,
		},
		{
			"ShouldHandleUnsafeTargetURL",
			nil,
			`{"targetURL":"https://www.notexample.com"}`,
			`{"status":"OK","data":{"safeTargetURL":false}}`,
			nil,
		},
		{
			"ShouldHandleMalformedTargetURL",
			nil,
			`{"targetURL":"https//www.example.com"}`,
			`{"status":"OK","data":{"safeTargetURL":false}}`,
			nil,
		},
		{
			"ShouldDestroySessionWithAdminElevation",
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)

				us.SetOneFactorPassword(mock.Ctx.GetClock().Now(), false)
				us.SetTwoFactorTOTP(mock.Ctx.GetClock().Now())
				us.Elevations.Admin = &session.Elevation{ID: 1, RemoteIP: mock.Ctx.RemoteIP(), Expires: mock.Ctx.GetClock().Now().Add(30 * time.Minute)}

				require.NoError(t, mock.Ctx.SaveSession(&us))
			},
			`{}`,
			`{"status":"OK","data":{"safeTargetURL":false}}`,
			func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				us, err := mock.Ctx.GetSession()

				require.NoError(t, err)
				assert.Empty(t, us.Username)
				assert.Nil(t, us.Elevations.Admin)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Configuration.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{}

			us, issuer := mustSaveTestUserSession(t, mock, testUsername)

			mock.StorageMock.EXPECT().EndOAuth2Session(gomock.Any(), issuer, us.PublicID, gomock.Any()).Return(nil, nil)

			if tc.setup != nil {
				tc.setup(t, mock)
			}

			mock.Ctx.Request.SetBodyString(tc.have)

			testLogoutPOST(mock)

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))

			assert.True(t, strings.HasPrefix(string(mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session")), "__Host-Http-authelia_session=;"))

			if tc.expectedf != nil {
				tc.expectedf(t, mock)
			}
		})
	}
}

func TestLogoutGET(t *testing.T) {
	testCases := []struct {
		name     string
		logout   func(now time.Time) *model.OAuth2SessionLogout
		flowID   string
		expected string
	}{
		{
			"ShouldReportNothingPending",
			func(now time.Time) *model.OAuth2SessionLogout { return nil },
			testLogoutFlowID,
			`{"status":"OK","data":{"pending":false}}`,
		},
		{
			"ShouldReportPendingWithClient",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, Subject: testLogoutSubject, RedirectURI: testOIDCEndSessionPostLogout}, time.Minute),
			testLogoutFlowID,
			`{"status":"OK","data":{"pending":true,"clientID":"end-session-client","clientName":"End Session Client","redirectHost":"app.example.com","returnURL":"https://app.example.com/"}}`,
		},
		{
			"ShouldReportPendingWithRedirectHostButWithoutClientWhenNoTrustedHint",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: testOIDCEndSessionPostLogout}, time.Minute),
			testLogoutFlowID,
			`{"status":"OK","data":{"pending":true,"redirectHost":"app.example.com"}}`,
		},
		{
			"ShouldReportRedirectHostWithPort",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: "https://app.example.com:8443/logged-out"}, time.Minute),
			testLogoutFlowID,
			`{"status":"OK","data":{"pending":true,"redirectHost":"app.example.com:8443"}}`,
		},
		{
			"ShouldReportPendingWithoutClient",
			testLogoutPendingFn(model.OAuth2SessionLogout{}, time.Minute),
			testLogoutFlowID,
			`{"status":"OK","data":{"pending":true}}`,
		},
		{
			"ShouldNotReportExpired",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID}, -time.Second),
			testLogoutFlowID,
			`{"status":"OK","data":{"pending":false}}`,
		},
		{
			"ShouldNotReportWithoutFlowID",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID}, time.Minute),
			"",
			`{"status":"OK","data":{"pending":false}}`,
		},
		{
			"ShouldNotReportWithMismatchedFlowID",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID}, time.Minute),
			"0b1d2c3e-4f5a-4b6c-8d7e-9f0a1b2c3d4e",
			`{"status":"OK","data":{"pending":false}}`,
		},
		{
			"ShouldNotReportStoredLogoutWithoutFlowID",
			func(now time.Time) *model.OAuth2SessionLogout {
				return &model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, ExpiresAt: now.Add(time.Minute)}
			},
			"",
			`{"status":"OK","data":{"pending":false}}`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			config := newTestOIDCEndSessionConfig(t)
			config.Clients[0].Name = "End Session Client"

			setupTestOIDCProvider(t, mock, config)

			mock.StorageMock.EXPECT().
				LoadUserOpaqueIdentifier(gomock.Any(), uuid.MustParse(testLogoutSubject)).
				AnyTimes().
				Return(&model.UserOpaqueIdentifier{Username: testUsername}, nil)

			_, _ = setTestLogoutPending(t, mock, tc.logout(mock.Ctx.GetClock().Now()))

			if tc.flowID != "" {
				mock.Ctx.Request.URI().QueryArgs().Set(queryArgFlowID, tc.flowID)
			}

			LogoutGET(mock.Ctx)

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))
		})
	}
}

func TestLogoutReturnURL(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected string
	}{
		{"ShouldReturnTheRootOfTheSite", "https://app.example.com/logged-out?example=1#example", "https://app.example.com/"},
		{"ShouldRetainThePort", "https://app.example.com:8443/logged-out", "https://app.example.com:8443/"},
		{"ShouldNotRetainTheUserInformation", "https://user:pass@app.example.com/logged-out", "https://app.example.com/"},
		{"ShouldReturnNothingForANativeApplication", "com.example.app://logged-out", ""},
		{"ShouldReturnNothingForAScript", "javascript:alert(1)", ""},
		{"ShouldReturnNothingWithoutARedirectURI", "", ""},
		{"ShouldReturnNothingForAMalformedRedirectURI", "https://app.example.com:port", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, logoutReturnURL(&model.OAuth2SessionLogout{RedirectURI: tc.have}))
		})
	}
}

func TestLogoutPOSTWithPendingLogout(t *testing.T) {
	withFlow := `{"flowID":"` + testLogoutFlowID + `","confirmed":true}`

	testCases := []struct {
		name     string
		logout   func(now time.Time) *model.OAuth2SessionLogout
		body     string
		expected string
	}{
		{
			"ShouldRedirectToTheStoredURIWithState",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: testOIDCEndSessionPostLogout, State: "state abc"}, time.Minute),
			withFlow,
			`{"status":"OK","data":{"safeTargetURL":false,"redirectURL":"https://app.example.com/logged-out?state=state+abc"}}`,
		},
		{
			"ShouldAppendStateToTheStoredURIsExistingQuery",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: "https://app.example.com/logged-out?b=2&a=1", State: "abc"}, time.Minute),
			withFlow,
			`{"status":"OK","data":{"safeTargetURL":false,"redirectURL":"https://app.example.com/logged-out?b=2&a=1&state=abc"}}`,
		},
		{
			"ShouldKeepTheStoredURIExactlyAsRegistered",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: "HTTPS://App.example.com/logged-out?", State: "abc"}, time.Minute),
			withFlow,
			`{"status":"OK","data":{"safeTargetURL":false,"redirectURL":"HTTPS://App.example.com/logged-out?&state=abc"}}`,
		},
		{
			"ShouldRedirectToTheStoredURIWithoutState",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: testOIDCEndSessionPostLogout}, time.Minute),
			withFlow,
			`{"status":"OK","data":{"safeTargetURL":false,"redirectURL":"https://app.example.com/logged-out"}}`,
		},
		{
			"ShouldNotRedirectWithoutAStoredURI",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID}, time.Minute),
			withFlow,
			`{"status":"OK","data":{"safeTargetURL":false}}`,
		},
		{
			"ShouldNotRedirectWhenExpired",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: testOIDCEndSessionPostLogout}, -time.Second),
			withFlow,
			`{"status":"OK","data":{"safeTargetURL":false}}`,
		},
		{
			"ShouldNotRedirectWhenNotConfirmed",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: testOIDCEndSessionPostLogout}, time.Minute),
			`{"flowID":"` + testLogoutFlowID + `"}`,
			`{"status":"OK","data":{"safeTargetURL":false}}`,
		},
		{
			"ShouldNotRedirectAnOrdinaryLogoutWithoutFlowID",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: testOIDCEndSessionPostLogout}, time.Minute),
			`{}`,
			`{"status":"OK","data":{"safeTargetURL":false}}`,
		},
		{
			"ShouldNotRedirectWithMismatchedFlowID",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: testOIDCEndSessionPostLogout}, time.Minute),
			`{"flowID":"0b1d2c3e-4f5a-4b6c-8d7e-9f0a1b2c3d4e","confirmed":true}`,
			`{"status":"OK","data":{"safeTargetURL":false}}`,
		},
		{
			"ShouldNotRedirectStoredLogoutWithoutFlowID",
			func(now time.Time) *model.OAuth2SessionLogout {
				return &model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: testOIDCEndSessionPostLogout, ExpiresAt: now.Add(time.Minute)}
			},
			`{"flowID":"","confirmed":true}`,
			`{"status":"OK","data":{"safeTargetURL":false}}`,
		},
		{
			"ShouldNotAcceptAnOffDomainTargetURLEvenIfRegistered",
			func(now time.Time) *model.OAuth2SessionLogout { return nil },
			`{"targetURL":"https://app.example.net/logged-out"}`,
			`{"status":"OK","data":{"safeTargetURL":false}}`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			config := newTestOIDCEndSessionConfig(t)
			config.Clients[0].PostLogoutRedirectURIs = append(config.Clients[0].PostLogoutRedirectURIs, "https://app.example.net/logged-out")

			setupTestOIDCProvider(t, mock, config)

			us, _ := setTestLogoutPending(t, mock, tc.logout(mock.Ctx.GetClock().Now()))

			provider, err := mock.Ctx.GetSessionProvider()
			require.NoError(t, err)

			mock.StorageMock.EXPECT().EndOAuth2Session(gomock.Any(), provider.GetIssuer(), us.PublicID, gomock.Any()).Return(nil, nil)

			mock.Ctx.Request.SetBodyString(tc.body)

			testLogoutPOST(mock)

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))
			assert.True(t, strings.HasPrefix(string(mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session")), "__Host-Http-authelia_session=;"), "the session is always destroyed")
		})
	}
}

func TestLogoutDELETE(t *testing.T) {
	testCases := []struct {
		name      string
		logout    func(now time.Time) *model.OAuth2SessionLogout
		flowID    string
		cancelled bool
	}{
		{
			"ShouldCancelThePendingLogoutAndKeepTheSession",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: testOIDCEndSessionPostLogout}, time.Minute),
			testLogoutFlowID,
			true,
		},
		{
			"ShouldNotCancelWithoutFlowID",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: testOIDCEndSessionPostLogout}, time.Minute),
			"",
			false,
		},
		{
			"ShouldNotCancelWithMismatchedFlowID",
			testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: testOIDCEndSessionPostLogout}, time.Minute),
			"0b1d2c3e-4f5a-4b6c-8d7e-9f0a1b2c3d4e",
			false,
		},
		{
			"ShouldSucceedWithNothingPending",
			func(now time.Time) *model.OAuth2SessionLogout { return nil },
			testLogoutFlowID,
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			_, store := setTestLogoutPending(t, mock, tc.logout(mock.Ctx.GetClock().Now()))

			if tc.flowID != "" {
				mock.Ctx.Request.URI().QueryArgs().Set(queryArgFlowID, tc.flowID)
			}

			LogoutDELETE(mock.Ctx)

			mock.Assert200OK(t, nil)

			us, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			assert.Equal(t, testUsername, us.Username, "the user must remain logged in")

			assert.Equal(t, tc.cancelled, slices.Contains(store.deleted, uuid.MustParse(testLogoutFlowID)))
		})
	}
}

func TestLogoutPOSTShouldLogAndContinueWhenEndingTheSessionFails(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Configuration.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{}

	us, issuer := mustSaveTestUserSession(t, mock, testUsername)

	mock.StorageMock.EXPECT().EndOAuth2Session(gomock.Any(), issuer, us.PublicID, gomock.Any()).Times(3).Return(nil, errors.New("connection refused"))

	mock.Ctx.Request.SetBodyString(`{}`)

	testLogoutPOST(mock)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))

	AssertLogEntryMessageAndError(t, MustGetLogLastSeq(t, mock.Hook, 1), "Error occurred ending the OpenID Connect sessions during logout: they'll be ended once it's determined the session no longer exists", "connection refused")
}

func TestLogoutPOSTShouldNotRemoveSessionIDsWithoutOpenIDConnect(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Configuration.IdentityProviders.OIDC = nil

	us, _ := mustSaveTestUserSession(t, mock, testUsername)
	require.NotEmpty(t, us.PublicID)

	mock.Ctx.Request.SetBodyString(`{}`)

	testLogoutPOST(mock)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))
	assert.True(t, strings.HasPrefix(string(mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session")), "__Host-Http-authelia_session=;"))
}

func TestLogoutPOSTShouldLogoutOnBodyParseError(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Configuration.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{}

	us, issuer := mustSaveTestUserSession(t, mock, testUsername)

	mock.StorageMock.EXPECT().EndOAuth2Session(gomock.Any(), issuer, us.PublicID, gomock.Any()).Return(nil, nil)

	mock.Ctx.Request.SetBodyString("not a valid json")

	testLogoutPOST(mock)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))
	assert.True(t, strings.HasPrefix(string(mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session")), "__Host-Http-authelia_session=;"))

	AssertLogEntryMessageAndError(t, mock.Hook.AllEntries()[0], "Error occurred parsing the logout request body", "unable to parse body: jsontext: invalid character 'o' in literal null (expecting 'u') after offset 1")
}

func TestLogoutPOSTShouldHandleSessionDestroyError(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")
	mock.Ctx.Request.SetBodyString(`{}`)

	testLogoutPOST(mock)

	AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred destroying the user session during logout", "unable to destroy user session: unable to retrieve session cookie domain provider: no configured session cookie domain matches the url 'https://auth.notexample.com'")

	mock.Assert200KO(t, messageOperationFailed)
}

func TestLogoutPOSTShouldNotRemoveSessionIDsWhenTheSessionSurvives(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Configuration.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{}

	repository := setupTestFailingSessionRepository(t, mock)

	us, _ := mustSaveTestUserSession(t, mock, testUsername)
	require.NotEmpty(t, us.PublicID)

	repository.errDelete = errTestSessionBackend

	mock.Ctx.Request.SetBodyString(`{}`)

	testLogoutPOST(mock)

	mock.Assert200KO(t, messageOperationFailed)

	AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred destroying the user session during logout", "error occurred deleting session from backend: "+errTestSessionBackend.Error())

	us, err := mock.Ctx.GetSession()
	require.NoError(t, err)

	assert.Equal(t, testUsername, us.Username)
}

func TestOpenIDConnectStateDoesNotSurviveLogout(t *testing.T) {
	testCases := []struct {
		Name string
	}{
		{Name: "ShouldClearFlowAndPendingOnLogout"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = "john"
			userSession.ExternalIdentity = &session.ExternalIdentityFlow{Provider: "example"}
			userSession.ExternalIdentityPending = &session.ExternalIdentityPending{Provider: "example"}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			userSession, err = mock.Ctx.GetSession()
			require.NoError(t, err)
			require.NotNil(t, userSession.ExternalIdentity)
			require.NotNil(t, userSession.ExternalIdentityPending)
			assert.Equal(t, "example", userSession.ExternalIdentity.Provider)
			assert.Equal(t, "example", userSession.ExternalIdentityPending.Provider)

			testLogoutPOST(mock)

			userSession, err = mock.Ctx.GetSession()
			require.NoError(t, err)

			assert.Nil(t, userSession.ExternalIdentity)
			assert.Nil(t, userSession.ExternalIdentityPending)
		})
	}
}

func TestLogoutPOSTShouldBeRefusedCrossSiteByTheCSRFMiddleware(t *testing.T) {
	testCases := []struct {
		name      string
		site      string
		destroyed bool
	}{
		{"ShouldRefuseCrossSite", "cross-site", false},
		{"ShouldRefuseCrossSiteMixedCase", "Cross-Site", false},
		{"ShouldRefuseSameSite", "same-site", false},
		{"ShouldAllowSameOrigin", "same-origin", true},
		{"ShouldAllowWithoutFetchMetadata", "", true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			us, err := mock.Ctx.GetSession()

			require.NoError(t, err)

			us.Username = testUsername

			require.NoError(t, mock.Ctx.SaveSession(&us))

			mock.Ctx.Request.Header.DelCookie("__Host-Http-authelia_session")
			mock.Ctx.Response.Reset()

			if tc.site != "" {
				mock.Ctx.Request.Header.Set(headerSecFetchSite, tc.site)
			}

			mock.Ctx.Request.Header.SetMethod(fasthttp.MethodPost)
			mock.Ctx.Request.SetBodyString(`{}`)

			middlewares.CrossSiteRequestForgery(func(_ *fasthttp.RequestCtx) {
				testLogoutPOST(mock)
			})(mock.Ctx.RequestCtx)

			cleared := mock.Ctx.Response.Header.PeekCookie("__Secure-authelia_session_authz")

			if tc.destroyed {
				assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))
				assert.True(t, strings.HasPrefix(string(cleared), "__Secure-authelia_session_authz=;"))

				cookie := fasthttp.AcquireCookie()

				defer fasthttp.ReleaseCookie(cookie)

				require.NoError(t, cookie.ParseBytes(cleared))
				assert.False(t, cookie.Expire().IsZero())
				assert.True(t, cookie.Expire().Before(time.Now()))

				return
			}

			assert.Equal(t, fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
			assert.Empty(t, cleared)
			assert.Empty(t, mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session"))
		})
	}
}

func TestLogoutPOSTShouldLogTheLogout(t *testing.T) {
	const message = "User has logged out"

	setup := func(t *testing.T) (mock *mocks.MockAutheliaCtx, subject string) {
		mock = mocks.NewMockAutheliaCtx(t)

		mock.Ctx.Logger.Logger.SetLevel(logrus.InfoLevel)

		setupTestOIDCLogoutProvider(t, mock,
			schema.IdentityProvidersOpenIDConnectClient{ID: "one"},
			schema.IdentityProvidersOpenIDConnectClient{ID: "two"},
		)

		identifier, err := mock.Ctx.Providers.OpenIDConnect.GetSubject(mock.Ctx, "", testUsername)
		require.NoError(t, err)

		return mock, identifier.String()
	}

	t.Run("ShouldLogALogoutByTheUserWithEachClientCountedOnce", func(t *testing.T) {
		mock, _ := setup(t)
		defer mock.Close()

		userSession, issuer := mustSaveTestUserSession(t, mock, testUsername)

		a, b := uuid.Must(uuid.NewRandom()).String(), uuid.Must(uuid.NewRandom()).String()

		setupTestBackChannelLogoutStore(mock, issuer, userSession.PublicID,
			testBackChannelLogoutParticipant{sid: a, clientID: "one"},
			testBackChannelLogoutParticipant{sid: a, clientID: "two"},
			testBackChannelLogoutParticipant{sid: b, clientID: "one"},
		)

		testLogoutPOST(mock)

		entry := findLogEntry(mock, message)
		require.NotNil(t, entry)

		assert.Equal(t, logrus.InfoLevel, entry.Level)
		assert.Equal(t, testUsername, entry.Data["username"])
		assert.Equal(t, "user", entry.Data["trigger"])
		assert.Equal(t, 2, entry.Data["clients"])
		assert.NotContains(t, entry.Data, "client_id")
	})

	t.Run("ShouldLogTheClientWhichRequestedTheLogout", func(t *testing.T) {
		mock, subject := setup(t)
		defer mock.Close()

		userSession, issuer := setupTestOIDCLogoutPending(t, mock, testUsername, model.OAuth2SessionLogout{ClientID: "one", Subject: subject})

		setupTestBackChannelLogoutStore(mock, issuer, userSession.PublicID)

		testLogoutPOST(mock)

		entry := findLogEntry(mock, message)
		require.NotNil(t, entry)

		assert.Equal(t, "client", entry.Data["trigger"])
		assert.Equal(t, "one", entry.Data["client_id"])
	})

	t.Run("ShouldNotLogTheClientWithoutATrustedHint", func(t *testing.T) {
		mock, _ := setup(t)
		defer mock.Close()

		userSession, issuer := setupTestOIDCLogoutPending(t, mock, testUsername, model.OAuth2SessionLogout{ClientID: "one"})

		setupTestBackChannelLogoutStore(mock, issuer, userSession.PublicID)

		testLogoutPOST(mock)

		entry := findLogEntry(mock, message)
		require.NotNil(t, entry)

		assert.Equal(t, "client", entry.Data["trigger"])
		assert.NotContains(t, entry.Data, "client_id")
	})

	t.Run("ShouldNotLogAnAnonymousSession", func(t *testing.T) {
		mock, _ := setup(t)
		defer mock.Close()

		testLogoutPOST(mock)

		assert.Nil(t, findLogEntry(mock, message))
	})
}

func TestLogoutPOSTFrontChannelLogout(t *testing.T) {
	const uri = "https://app.example.com/logout"

	t.Run("ShouldReturnTheURIsOfTheEndedSessions", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		setupTestOIDCLogoutProvider(t, mock,
			newTestOIDCFrontChannelLogoutClient("app", uri, true),
			newTestOIDCFrontChannelLogoutClient("plain", "", false),
		)

		userSession, issuer := mustSaveTestUserSession(t, mock, testUsername)

		sid := uuid.Must(uuid.NewRandom()).String()

		setupTestBackChannelLogoutStore(mock, issuer, userSession.PublicID,
			testBackChannelLogoutParticipant{sid: sid, clientID: "app"},
			testBackChannelLogoutParticipant{sid: sid, clientID: "plain"},
		)

		issuerURL, err := mock.Ctx.IssuerURL()
		require.NoError(t, err)

		testLogoutPOST(mock)

		assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
		assert.Equal(t, fmt.Sprintf(`{"status":"OK","data":{"safeTargetURL":false,"frontChannelLogoutURIs":["%s?iss=%s&sid=%s"]}}`, uri, url.QueryEscape(issuerURL.String()), sid), string(mock.Ctx.Response.Body()))
	})

	t.Run("ShouldIncludeHintedSessionOfTheUser", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		setupTestOIDCLogoutProvider(t, mock, newTestOIDCFrontChannelLogoutClient("app", uri, false))

		subject, err := mock.Ctx.Providers.OpenIDConnect.GetSubject(mock.Ctx, "", testUsername)
		require.NoError(t, err)

		sid := uuid.Must(uuid.NewRandom()).String()

		userSession, issuer := setupTestOIDCLogoutPending(t, mock, testUsername, model.OAuth2SessionLogout{ClientID: "app", Subject: subject.String(), SessionID: sid})

		mock.StorageMock.EXPECT().LoadOAuth2SessionIDBySessionID(gomock.Any(), issuer, sid).AnyTimes().Return(nil, nil)

		setupTestBackChannelLogoutStore(mock, issuer, userSession.PublicID)

		testLogoutPOST(mock)

		assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
		assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false,"frontChannelLogoutURIs":["`+uri+`"]}}`, string(mock.Ctx.Response.Body()))
	})

	t.Run("ShouldNotIncludeHintedSessionOfAnotherUser", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		setupTestOIDCLogoutProvider(t, mock, newTestOIDCFrontChannelLogoutClient("app", uri, false))

		subject, err := mock.Ctx.Providers.OpenIDConnect.GetSubject(mock.Ctx, "", "another-user")
		require.NoError(t, err)

		sid := uuid.Must(uuid.NewRandom()).String()

		userSession, issuer := setupTestOIDCLogoutPending(t, mock, testUsername, model.OAuth2SessionLogout{ClientID: "app", Subject: subject.String(), SessionID: sid})

		mock.StorageMock.EXPECT().LoadOAuth2SessionIDBySessionID(gomock.Any(), issuer, sid).AnyTimes().Return(nil, nil)

		setupTestBackChannelLogoutStore(mock, issuer, userSession.PublicID)

		testLogoutPOST(mock)

		assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
		assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))
	})
}

func TestOIDCLogoutEndedSession(t *testing.T) {
	sid := uuid.Must(uuid.NewRandom()).String()

	testCases := []struct {
		name     string
		username string
		clientID string
		expected bool
	}{
		{"ShouldReturnTheHintedSessionOfTheUser", testUsername, "app", true},
		{"ShouldNotReturnTheHintedSessionOfAnotherUser", "another-user", "app", false},
		{"ShouldNotReturnTheHintedSessionWithoutClient", testUsername, "", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			setupTestOIDCLogoutProvider(t, mock, newTestOIDCFrontChannelLogoutClient("app", "https://app.example.com/logout", false))

			subject, err := mock.Ctx.Providers.OpenIDConnect.GetSubject(mock.Ctx, "", tc.username)
			require.NoError(t, err)

			setupTestBackChannelLogoutTasks(mock, &testBackChannelLogoutStore{tasks: map[int]model.OAuth2SessionLogoutTask{}})

			ended := oidcLogoutEndedSession(mock.Ctx, testUsername, &model.OAuth2SessionLogout{ClientID: tc.clientID, Subject: subject.String(), SessionID: sid})

			if tc.expected {
				assert.Equal(t, &model.OAuth2SessionEnded{SessionID: sid, ClientIDs: []string{tc.clientID}}, ended)
			} else {
				assert.Nil(t, ended)
			}
		})
	}
}

func TestRunLogoutSuite(t *testing.T) {
	s := new(LogoutSuite)
	suite.Run(t, s)
}

type LogoutSuite struct {
	suite.Suite

	mock *mocks.MockAutheliaCtx
}

func (s *LogoutSuite) SetupTest() {
	s.mock = mocks.NewMockAutheliaCtx(s.T())
	s.mock.Ctx.Configuration.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{}

	provider, err := s.mock.Ctx.GetSessionProvider()
	s.Assert().NoError(err)

	userSession, err := provider.Get(s.mock.Ctx)
	s.Assert().NoError(err)

	userSession.Username = testUsername
	s.Assert().NoError(provider.Save(s.mock.Ctx, userSession))
	s.Require().NotEmpty(userSession.PublicID)

	s.mock.StorageMock.EXPECT().EndOAuth2Session(gomock.Any(), provider.GetIssuer(), userSession.PublicID, gomock.Any()).Return(nil, nil)

	s.mock.Ctx.Request.SetBodyString(`{}`)
}

func (s *LogoutSuite) TearDownTest() {
	s.mock.Close()
}

func (s *LogoutSuite) TestShouldDestroySession() {
	LogoutPOST(s.mock.Ctx)
	b := s.mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session")

	assert.True(s.T(), strings.HasPrefix(string(b), "__Host-Http-authelia_session=;"))
}

func TestLogoutPOSTClearConsentSubject(t *testing.T) {
	t.Run("ShouldClearSubjectOfOwnConsentSession", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		mock.StorageMock.EXPECT().
			EndOAuth2Session(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			AnyTimes().
			Return(nil, nil)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		subject := uuid.Must(uuid.NewRandom())
		consent := newTestOIDCConsentSession(t, mock, subject)

		expectTestOIDCConsentSubject(t, mock, subject)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.StorageMock.EXPECT().
			ClearOAuth2ConsentSessionSubject(gomock.Any(), consent.ChallengeID, subject).
			Return(true, nil)

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flowID":"%s"}`, consent.ChallengeID))

		testLogoutPOST(mock)

		assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))

		us, err := mock.Ctx.GetSession()
		require.NoError(t, err)
		assert.True(t, us.IsAnonymous())
	})

	t.Run("ShouldNotClearSubjectWhenConsentSessionHasNone", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		mock.StorageMock.EXPECT().
			EndOAuth2Session(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			AnyTimes().
			Return(nil, nil)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		consent := newTestOIDCConsentSession(t, mock, uuid.Nil)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flowID":"%s"}`, consent.ChallengeID))

		testLogoutPOST(mock)

		assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))
	})

	t.Run("ShouldNotClearSubjectWhenAnonymous", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		mock.StorageMock.EXPECT().
			EndOAuth2Session(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			AnyTimes().
			Return(nil, nil)

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flowID":"%s"}`, uuid.Must(uuid.NewRandom())))

		testLogoutPOST(mock)

		assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))
	})

	t.Run("ShouldNotClearSubjectWithMalformedFlowID", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		mock.Ctx.Request.SetBodyString(`{"flowID":"not-a-uuid"}`)

		testLogoutPOST(mock)

		assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))
	})

	t.Run("ShouldContinueLogoutWhenClearFails", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		mock.StorageMock.EXPECT().
			EndOAuth2Session(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			AnyTimes().
			Return(nil, nil)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		subject := uuid.Must(uuid.NewRandom())
		consent := newTestOIDCConsentSession(t, mock, subject)

		expectTestOIDCConsentSubject(t, mock, subject)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.StorageMock.EXPECT().
			ClearOAuth2ConsentSessionSubject(gomock.Any(), consent.ChallengeID, subject).
			Return(false, fmt.Errorf("error in db"))

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flowID":"%s"}`, consent.ChallengeID))

		testLogoutPOST(mock)

		assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))

		AssertLogEntryMessageAndError(t, MustGetLogLastSeq(t, mock.Hook, 1), "Error occurred clearing the consent session subject during logout", "error in db")
	})
}

func TestLogoutPOSTShouldRetainThePendingLogoutWhenTheSessionSurvives(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	setupTestOIDCProvider(t, mock, newTestOIDCEndSessionConfig(t))

	repository := setupTestFailingSessionRepository(t, mock)

	us, store := setTestLogoutPending(t, mock, testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: testOIDCEndSessionPostLogout}, time.Minute)(mock.Ctx.GetClock().Now()))

	repository.errDelete = errTestSessionBackend

	mock.Ctx.Request.SetBodyString(`{"flowID":"` + testLogoutFlowID + `","confirmed":true}`)

	testLogoutPOST(mock)

	mock.Assert200KO(t, messageOperationFailed)
	assert.Empty(t, store.deleted)

	repository.errDelete = nil

	provider, err := mock.Ctx.GetSessionProvider()
	require.NoError(t, err)

	mock.StorageMock.EXPECT().EndOAuth2Session(gomock.Any(), provider.GetIssuer(), us.PublicID, gomock.Any()).Return(nil, nil)

	mock.Ctx.Response.Reset()
	mock.Ctx.Request.SetBodyString(`{"flowID":"` + testLogoutFlowID + `","confirmed":true}`)

	testLogoutPOST(mock)

	assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false,"redirectURL":"https://app.example.com/logged-out"}}`, string(mock.Ctx.Response.Body()))
	assert.Equal(t, []uuid.UUID{uuid.MustParse(testLogoutFlowID)}, store.deleted)
}

func TestLogoutPOSTShouldConsumeThePendingLogout(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	setupTestOIDCProvider(t, mock, newTestOIDCEndSessionConfig(t))

	us, store := setTestLogoutPending(t, mock, testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: testOIDCEndSessionPostLogout}, time.Minute)(mock.Ctx.GetClock().Now()))

	provider, err := mock.Ctx.GetSessionProvider()
	require.NoError(t, err)

	mock.StorageMock.EXPECT().EndOAuth2Session(gomock.Any(), provider.GetIssuer(), us.PublicID, gomock.Any()).Return(nil, nil)

	mock.Ctx.Request.SetBodyString(`{"flowID":"` + testLogoutFlowID + `","confirmed":true}`)

	testLogoutPOST(mock)

	assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false,"redirectURL":"https://app.example.com/logged-out"}}`, string(mock.Ctx.Response.Body()))
	assert.Equal(t, []uuid.UUID{uuid.MustParse(testLogoutFlowID)}, store.deleted)

	mock.Ctx.Response.Reset()
	mock.Ctx.Request.SetBodyString(`{"flowID":"` + testLogoutFlowID + `","confirmed":true}`)

	testLogoutPOST(mock)

	assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))
}

const (
	testLogoutFlowID  = "8c6f6e2a-5b3e-4f0a-9d1c-2e7b3a4f5c6d"
	testLogoutSubject = "3f1c2b7e-8a4d-4c9e-b5f6-1d2e3f4a5b6c"
)

type testLogoutStore struct {
	deleted []uuid.UUID
}

func TestLogoutPOSTShouldNotConsumeAPendingLogoutWhichWasNotConfirmed(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	setupTestOIDCProvider(t, mock, newTestOIDCEndSessionConfig(t))

	logout := testLogoutPendingFn(model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, RedirectURI: testOIDCEndSessionPostLogout}, time.Minute)

	us, store := setTestLogoutPending(t, mock, logout(mock.Ctx.GetClock().Now()))

	provider, err := mock.Ctx.GetSessionProvider()
	require.NoError(t, err)

	mock.StorageMock.EXPECT().EndOAuth2Session(gomock.Any(), provider.GetIssuer(), us.PublicID, gomock.Any()).Return(nil, nil)

	mock.Ctx.Request.SetBodyString(`{"flowID":"` + testLogoutFlowID + `"}`)

	testLogoutPOST(mock)

	assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))
	assert.Empty(t, store.deleted)
}

func setTestLogoutPending(t *testing.T, mock *mocks.MockAutheliaCtx, logout *model.OAuth2SessionLogout) (us session.UserSession, store *testLogoutStore) {
	t.Helper()

	us, _ = mustSaveTestUserSession(t, mock, testUsername)

	store = &testLogoutStore{}

	mock.StorageMock.EXPECT().
		LoadOAuth2SessionLogout(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, flowID uuid.UUID) (*model.OAuth2SessionLogout, error) {
			if logout == nil || logout.FlowID != flowID || slices.Contains(store.deleted, flowID) {
				return nil, nil
			}

			value := *logout

			return &value, nil
		})

	mock.StorageMock.EXPECT().
		DeleteOAuth2SessionLogout(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, flowID uuid.UUID) (bool, error) {
			removed := logout != nil && logout.FlowID == flowID && !slices.Contains(store.deleted, flowID)

			store.deleted = append(store.deleted, flowID)

			return removed, nil
		})

	return us, store
}

func testLogoutPendingFn(logout model.OAuth2SessionLogout, lifespan time.Duration) func(now time.Time) *model.OAuth2SessionLogout {
	return func(now time.Time) *model.OAuth2SessionLogout {
		if logout.FlowID == uuid.Nil {
			logout.FlowID = uuid.MustParse(testLogoutFlowID)
		}

		logout.ExpiresAt = now.Add(lifespan)

		return &logout
	}
}

func TestLogoutShouldLogTheValidationErrorByCause(t *testing.T) {
	testCases := []struct {
		name     string
		subject  string
		err      error
		level    logrus.Level
		expected string
	}{
		{"ShouldLogAHintOfAnotherEndUserAtDebug", "not-a-uuid", nil, logrus.DebugLevel, `{"status":"OK","data":{"pending":false,"mismatch":true}}`},
		{"ShouldLogAStorageErrorAtError", testLogoutSubject, errors.New("connection refused"), logrus.ErrorLevel, `{"status":"KO","code":"operation_failed","message":"Operation failed."}`},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("GET", func(t *testing.T) {
				mock := mocks.NewMockAutheliaCtx(t)
				defer mock.Close()

				mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)

				if tc.err != nil {
					mock.StorageMock.EXPECT().LoadUserOpaqueIdentifier(gomock.Any(), uuid.MustParse(tc.subject)).Return(nil, tc.err)
				}

				_, _ = setupTestOIDCLogoutPending(t, mock, testUsername, model.OAuth2SessionLogout{ClientID: "requester", Subject: tc.subject})

				mock.Ctx.Request.URI().QueryArgs().Set(queryArgFlowID, testLogoutFlowID)

				LogoutGET(mock.Ctx)

				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))

				entry := findLogEntry(mock, "Error occurred validating the pending logout")
				require.NotNil(t, entry)

				assert.Equal(t, tc.level, entry.Level)
			})

			t.Run("POST", func(t *testing.T) {
				mock := mocks.NewMockAutheliaCtx(t)
				defer mock.Close()

				mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)
				mock.Ctx.Configuration.IdentityProviders.OIDC = nil

				if tc.err != nil {
					mock.StorageMock.EXPECT().LoadUserOpaqueIdentifier(gomock.Any(), uuid.MustParse(tc.subject)).Return(nil, tc.err)
				}

				_, _ = setupTestOIDCLogoutPending(t, mock, testUsername, model.OAuth2SessionLogout{ClientID: "requester", Subject: tc.subject, RedirectURI: testOIDCEndSessionPostLogout})

				testLogoutPOST(mock)

				assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))

				entry := findLogEntry(mock, "Error occurred validating the pending logout: the user is logged out without it")
				require.NotNil(t, entry)

				assert.Equal(t, tc.level, entry.Level)
			})
		})
	}
}

func findLogEntry(mock *mocks.MockAutheliaCtx, message string) *logrus.Entry {
	for _, entry := range mock.Hook.AllEntries() {
		if entry.Message == message {
			return entry
		}
	}

	return nil
}

func TestLogoutGETShouldFailWhenThePendingLogoutFailsToLoad(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.StorageMock.EXPECT().LoadOAuth2SessionLogout(gomock.Any(), uuid.MustParse(testLogoutFlowID)).Return(nil, errors.New("connection refused"))

	mock.Ctx.Request.URI().QueryArgs().Set(queryArgFlowID, testLogoutFlowID)

	LogoutGET(mock.Ctx)

	mock.Assert200KO(t, messageOperationFailed)

	AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred loading the pending logout", "connection refused")
}

func TestLogoutGETShouldFailWhenTheSessionFailsToLoad(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.StorageMock.EXPECT().LoadOAuth2SessionLogout(gomock.Any(), uuid.MustParse(testLogoutFlowID)).Return(&model.OAuth2SessionLogout{FlowID: uuid.MustParse(testLogoutFlowID), ExpiresAt: mock.Ctx.GetClock().Now().Add(time.Minute)}, nil)

	mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")
	mock.Ctx.Request.URI().QueryArgs().Set(queryArgFlowID, testLogoutFlowID)

	LogoutGET(mock.Ctx)

	mock.Assert200KO(t, messageOperationFailed)

	entry := mock.Hook.LastEntry()
	require.NotNil(t, entry)

	assert.Equal(t, "Error occurred obtaining the user session to determine if a logout is pending", entry.Message)
	assert.Equal(t, logrus.ErrorLevel, entry.Level)
}

func TestLogoutDELETEShouldFailWhenCancellingFails(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	us, _ := mustSaveTestUserSession(t, mock, testUsername)

	mock.StorageMock.EXPECT().DeleteOAuth2SessionLogout(gomock.Any(), uuid.MustParse(testLogoutFlowID)).Return(false, errors.New("connection refused"))

	mock.Ctx.Request.URI().QueryArgs().Set(queryArgFlowID, testLogoutFlowID)

	LogoutDELETE(mock.Ctx)

	mock.Assert200KO(t, messageOperationFailed)

	AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred cancelling the pending logout", "connection refused")

	current, err := mock.Ctx.GetSession()
	require.NoError(t, err)

	assert.Equal(t, us.Username, current.Username)
}

func TestLogoutPOSTShouldLogoutWithoutThePendingLogoutWhenItFailsToLoad(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Configuration.IdentityProviders.OIDC = nil

	_, _ = mustSaveTestUserSession(t, mock, testUsername)

	mock.StorageMock.EXPECT().LoadOAuth2SessionLogout(gomock.Any(), uuid.MustParse(testLogoutFlowID)).Return(nil, errors.New("connection refused"))

	mock.Ctx.Request.SetBodyString(`{"flowID":"` + testLogoutFlowID + `","confirmed":true}`)

	testLogoutPOST(mock)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))
	assert.True(t, strings.HasPrefix(string(mock.Ctx.Response.Header.PeekCookie("__Host-Http-authelia_session")), "__Host-Http-authelia_session=;"))

	entry := findLogEntry(mock, "Error occurred loading the pending logout: the user is logged out without it")
	require.NotNil(t, entry)

	assert.Equal(t, logrus.ErrorLevel, entry.Level)
}

// testLogoutPOST performs the logout with one session cookie domain configured, so the response doesn't mention others.
func testLogoutPOST(mock *mocks.MockAutheliaCtx) {
	mock.Ctx.Configuration.Session.Cookies = mock.Ctx.Configuration.Session.Cookies[:1]

	LogoutPOST(mock.Ctx)
}

func TestLogoutPOSTShouldReturnOtherDomains(t *testing.T) {
	testCases := []struct {
		name     string
		username string
		domains  []string
		expected bool
	}{
		{"ShouldReturnWithOtherDomains", testUsername, []string{"example.com", "example2.com"}, true},
		{"ShouldNotReturnWithOneDomain", testUsername, []string{"example.com"}, false},
		{"ShouldNotReturnWhenNotLoggedIn", "", []string{"example.com", "example2.com"}, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Configuration.Session.Cookies = nil

			for _, domain := range tc.domains {
				mock.Ctx.Configuration.Session.Cookies = append(mock.Ctx.Configuration.Session.Cookies, schema.SessionCookie{Domain: domain})
			}

			if tc.username != "" {
				mustSaveTestUserSession(t, mock, tc.username)
			}

			LogoutPOST(mock.Ctx)

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

			if tc.expected {
				assert.Contains(t, string(mock.Ctx.Response.Body()), `"otherDomains":true`)
			} else {
				assert.NotContains(t, string(mock.Ctx.Response.Body()), "otherDomains")
			}
		})
	}
}

func TestLogoutPOSTShouldClearSiteData(t *testing.T) {
	testCases := []struct {
		name     string
		have     []string
		body     string
		expected string
	}{
		{"ShouldClearCache", []string{"cache"}, `{}`, `"cache"`},
		{"ShouldClearEverything", []string{"cache", "cookies", "storage"}, `{}`, `"cache", "cookies", "storage"`},
		{"ShouldNotSendHeaderWhenEmpty", []string{}, `{}`, ""},
		{"ShouldKeepCookiesWhenSwitchingUser", []string{"cache", "cookies", "storage"}, `{"flowID":"not-a-uuid"}`, `"cache", "storage"`},
		{"ShouldClearCookiesWhenTheConfirmedLogoutIsNotPending", []string{"cookies"}, `{"flowID":"not-a-uuid","confirmed":true}`, `"cookies"`},
		{"ShouldNotSendHeaderWhenSwitchingUserWithOnlyCookies", []string{"cookies"}, `{"flowID":"not-a-uuid"}`, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			setTestClearSiteData(t, mock, tc.have)

			mock.Ctx.Request.SetBodyString(tc.body)

			LogoutPOST(mock.Ctx)

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Header.Peek("Clear-Site-Data")))
		})
	}
}

func TestLogoutPOSTShouldClearCookiesWhenAClientRequestedTheLogout(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	setTestClearSiteData(t, mock, []string{"cookies"})

	logout := &model.OAuth2SessionLogout{FlowID: uuid.Must(uuid.NewRandom()), ExpiresAt: mock.Ctx.GetClock().Now().Add(time.Minute)}

	mock.StorageMock.EXPECT().LoadOAuth2SessionLogout(gomock.Any(), logout.FlowID).Return(logout, nil)
	mock.StorageMock.EXPECT().DeleteOAuth2SessionLogout(gomock.Any(), logout.FlowID).Return(true, nil)

	mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flowID":"%s","confirmed":true}`, logout.FlowID))

	LogoutPOST(mock.Ctx)

	assert.Equal(t, `"cookies"`, string(mock.Ctx.Response.Header.Peek("Clear-Site-Data")))
}

func TestLogoutPOSTShouldNotClearSiteDataWhenTheSessionIsNotDestroyed(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	repository := setTestClearSiteData(t, mock, []string{"cache"})

	mustSaveTestUserSession(t, mock, testUsername)

	repository.errDelete = errors.New("failed to delete")

	LogoutPOST(mock.Ctx)

	assert.Contains(t, string(mock.Ctx.Response.Body()), `"status":"KO"`)
	assert.Empty(t, mock.Ctx.Response.Header.Peek("Clear-Site-Data"))
}

func setTestClearSiteData(t *testing.T, mock *mocks.MockAutheliaCtx, values []string) (repository *failingSessionRepository) {
	t.Helper()

	for i := range mock.Ctx.Configuration.Session.Cookies {
		mock.Ctx.Configuration.Session.Cookies[i].ClearSiteData = values
	}

	return setupTestFailingSessionRepository(t, mock)
}
