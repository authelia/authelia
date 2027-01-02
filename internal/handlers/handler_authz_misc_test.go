// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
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
	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestAuthzImplementation(t *testing.T) {
	assert.Equal(t, "Legacy", AuthzImplLegacy.String())
	assert.Equal(t, "", AuthzImplementation(-1).String())
}

func TestFriendlyMethod(t *testing.T) {
	assert.Equal(t, "unknown", friendlyMethod(""))
	assert.Equal(t, "GET", friendlyMethod(fasthttp.MethodGet))
}

func TestCookieSessionAuthnStrategyFlags(t *testing.T) {
	strategy := NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways())

	assert.False(t, strategy.CanHandleUnauthorized())
	assert.False(t, strategy.HeaderStrategy())

	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	strategy.HandleUnauthorized(mock.Ctx, &Authn{}, nil)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	assert.Equal(t, []byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
}

func TestCookieSessionAuthnStrategyShouldReturnErrorWhenUserDetailsFail(t *testing.T) {
	strategy := NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways())

	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	targetURI := &url.URL{Scheme: "https", Host: "app.example.com"}

	primary, err := mock.Ctx.GetSessionManagerByTargetURI(targetURI)
	require.NoError(t, err)

	userSession := session.NewUserSession(testUsername)
	userSession.CookieDomain = "example.com"
	userSession.SetOneFactorPassword(mock.Ctx.GetClock().Now(), false)

	require.NoError(t, primary.SaveSession(&userSession))

	manager, err := mock.Ctx.GetAuthzSessionManagerByTargetURI(targetURI)
	require.NoError(t, err)

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq(testUsername)).
		Return(nil, fmt.Errorf("failed to lookup user"))

	withAuthzRequest(mock.Ctx, func() {
		_, err = strategy.Get(mock.Ctx, manager, nil)
	})

	assert.EqualError(t, err, "failed to retrieve user details: failed to lookup user")
}

func TestHandleGetBasicShouldRejectEmptyCredentialsWithDelay(t *testing.T) {
	testCases := []struct {
		Name        string
		Setup       func(authz *model.Authorization)
		ExpectError string
	}{
		{
			Name:        "ShouldRejectUnparsedAuthorization",
			Setup:       nil,
			ExpectError: "failed to validate parsed credentials of Proxy-Authorization header: the username or password was empty",
		},
		{
			Name: "ShouldRejectNonBasicScheme",
			Setup: func(authz *model.Authorization) {
				require.NoError(t, authz.ParseBearer("abc123"))
			},
			ExpectError: "failed to validate parsed credentials of Proxy-Authorization header: the username or password was empty",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.UserProviderMock.EXPECT().GetDetails(gomock.Any()).Times(0)
			mock.UserProviderMock.EXPECT().CheckUserPassword(gomock.Any(), gomock.Any()).Times(0)

			authz := model.NewAuthorization()

			if tc.Setup != nil {
				tc.Setup(authz)
			}

			authn := &Authn{Level: authentication.NotAuthenticated, Username: anonymous}
			authn.Header.Authorization = authz

			delayer := &testDelayer{}

			targetURL, err := url.Parse("https://app.example.com/")
			require.NoError(t, err)

			object := authorization.NewObject(targetURL, fasthttp.MethodGet)

			details, level, err := handleGetBasic(mock.Ctx, delayer, authn, &object, headerProxyAuthorization, DefaultBasicAuthHandler, true)

			require.EqualError(t, err, tc.ExpectError)
			assert.Nil(t, details)
			assert.Equal(t, authentication.NotAuthenticated, level)
			assert.True(t, delayer.cached)
		})
	}
}

func TestHandleGetBasicShouldEscapeTheUsernameWhenTheUserIsNotFound(t *testing.T) {
	testCases := []struct {
		Name        string
		Setup       func(mock *mocks.MockAutheliaCtx, username string)
		Reason      string
		ExpectError string
	}{
		{
			Name: "ShouldEscapeWhenNotFound",
			Setup: func(mock *mocks.MockAutheliaCtx, username string) {
				mock.UserProviderMock.EXPECT().GetDetailsExtendedCached(gomock.Eq(username)).Return(nil, authentication.ErrUserNotFound)
			},
			Reason:      events.ReasonUserNotFound,
			ExpectError: `failed to retrieve user details for user j\u00f6hn\nlevel=info: user not found`,
		},
		{
			Name: "ShouldEscapeWhenNoDetails",
			Setup: func(mock *mocks.MockAutheliaCtx, username string) {
				mock.UserProviderMock.EXPECT().GetDetailsExtendedCached(gomock.Eq(username)).Return(nil, nil)
			},
			Reason:      events.ReasonInvalidCredentials,
			ExpectError: `failed to retrieve user details for user j\u00f6hn\nlevel=info: no user details were returned`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			username := "j\u00f6hn\nlevel=info"

			tc.Setup(mock, username)

			mock.StorageMock.EXPECT().LoadBannedIP(gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()
			mock.StorageMock.EXPECT().AppendAuthenticationLog(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()

			expectAuthnFailure(mock, "", events.StageFirstFactor, events.MethodPassword, tc.Reason)

			authz := model.NewAuthorization()
			require.NoError(t, authz.ParseBasic(username, "password"))

			authn := &Authn{Level: authentication.NotAuthenticated, Username: anonymous}
			authn.Header.Authorization = authz

			targetURL, err := url.Parse("https://app.example.com/")
			require.NoError(t, err)

			object := authorization.NewObject(targetURL, fasthttp.MethodGet)

			details, level, err := handleGetBasic(mock.Ctx, &testDelayer{}, authn, &object, headerProxyAuthorization, DefaultBasicAuthHandler, true)

			require.EqualError(t, err, tc.ExpectError)
			assert.Nil(t, details)
			assert.Equal(t, authentication.NotAuthenticated, level)

			var found bool

			for _, entry := range mock.Hook.AllEntries() {
				if entry.Data["username"] == `j\u00f6hn\nlevel=info` {
					found = true
				}

				assert.NotEqual(t, username, entry.Data["username"])
			}

			assert.True(t, found)
		})
	}
}

func TestHandleAuthnCookieValidateShouldEscapeTheSessionUsernameHeader(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	userSession := session.NewUserSession(testUsername)
	userSession.SetOneFactorPassword(mock.Ctx.GetClock().Now(), false)

	mock.Ctx.Request.Header.SetBytesKV(headerSessionUsername, []byte("h\u00e4rry\x1b[31m"))

	assert.True(t, handleAuthnCookieValidate(mock.Ctx, &userSession))

	entry := mock.Hook.LastEntry()
	require.NotNil(t, entry)
	assert.Equal(t, `Session for user does not match the Session-Username header with value 'h\u00e4rry\x1b[31m' which could be a sign of a cookie hijack`, entry.Message)
}

func TestHandleVerifyGETAuthorizationBearerResolveUser(t *testing.T) {
	testCases := []struct {
		Name          string
		Username      string
		ClientID      string
		CCS           bool
		Level         authentication.Level
		Setup         func(mock *mocks.MockAutheliaCtx)
		ExpectDetails *authentication.UserDetailsExtended
		ExpectError   string
	}{
		{
			Name:     "ShouldReturnClientIDForClientCredentialsWithoutCallingGetDetails",
			Username: "",
			ClientID: "client-abc",
			CCS:      true,
			Level:    authentication.OneFactor,
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetDetailsExtendedCached(gomock.Any()).Times(0)
			},
			ExpectDetails: nil,
		},
		{
			Name:     "ShouldResolveDetailsForUserBoundToken",
			Username: "john",
			ClientID: "",
			CCS:      false,
			Level:    authentication.OneFactor,
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetDetailsExtended(gomock.Any()).Times(0)
				mock.UserProviderMock.EXPECT().
					GetDetailsExtendedCached(gomock.Eq("john")).
					Return(&authentication.UserDetailsExtended{
						UserDetails: &authentication.UserDetails{Username: "john"},
					}, nil)
			},
			ExpectDetails: &authentication.UserDetailsExtended{
				UserDetails: &authentication.UserDetails{Username: "john"},
			},
		},
		{
			Name:     "ShouldReturnErrorWhenGetDetailsFails",
			Username: "ghost",
			ClientID: "",
			CCS:      false,
			Level:    authentication.OneFactor,
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().
					GetDetailsExtendedCached(gomock.Eq("ghost")).
					Return(nil, fmt.Errorf("boom"))
			},
			ExpectError: "failed to retrieve user details for user ghost: boom",
		},
		{
			Name:     "ShouldReturnErrorWhenUserNotFound",
			Username: "missing",
			ClientID: "",
			CCS:      false,
			Level:    authentication.OneFactor,
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().
					GetDetailsExtendedCached(gomock.Eq("missing")).
					Return(nil, authentication.ErrUserNotFound)
			},
			ExpectError: "failed to retrieve user details for user missing: user not found",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			if tc.Setup != nil {
				tc.Setup(mock)
			}

			details, clientID, ccs, level, err := handleVerifyGETAuthorizationBearerResolveUser(mock.Ctx, tc.Username, tc.ClientID, tc.CCS, tc.Level, true)

			if tc.ExpectError != "" {
				require.EqualError(t, err, tc.ExpectError)
				assert.Nil(t, details)
				assert.Empty(t, clientID)
				assert.False(t, ccs)
				assert.Equal(t, authentication.NotAuthenticated, level)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.ExpectDetails, details)
			assert.Equal(t, tc.ClientID, clientID)
			assert.Equal(t, tc.CCS, ccs)
			assert.Equal(t, tc.Level, level)
		})
	}
}

func TestCookieSessionAuthnStrategyGetShouldDestroyCookieWithMismatchedDomain(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	provider, err := mock.Ctx.GetSessionProvider()
	require.NoError(t, err)

	userSession := provider.NewDefault()

	userSession.Username = testUsername
	userSession.CookieDomain = "notexample.com"

	manager := &mismatchedCookieDomainManager{AuthzManager: session.NewEncapsulatedAuthzSession(provider.Authz(), mock.Ctx), userSession: userSession}

	strategy := NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways())

	var authn *Authn

	withAuthzRequest(mock.Ctx, func() {
		authn, err = strategy.Get(mock.Ctx, manager, &authorization.Object{})
	})

	require.NoError(t, err)
	assert.Equal(t, anonymous, authn.Username)
	assert.Equal(t, authentication.NotAuthenticated, authn.Level)

	assert.Equal(t, "Destroying session cookie as the cookie domain 'notexample.com' does not match the requests detected cookie domain 'example.com' which may be a sign a user tried to move this cookie from one domain to another", mock.Hook.AllEntries()[0].Message)
}

func TestHandleAuthzUnauthorizedLegacy(t *testing.T) {
	t.Run("ShouldRequestBasicSchemeForAuthorizationAuthn", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		targetURI, err := url.ParseRequestURI("https://one-factor.example.com/")
		require.NoError(t, err)

		authn := &Authn{
			Username: anonymous,
			Type:     AuthnTypeAuthorization,
			Object:   authorization.NewObject(targetURI, fasthttp.MethodGet),
		}

		handleAuthzUnauthorizedLegacy(mock.Ctx, authn, nil)

		assert.Equal(t, fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		assert.Regexp(t, `^Basic realm=`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
	})
}

func TestCookieSessionAuthnStrategyShouldOnlyHonorTheAuthzCookie(t *testing.T) {
	testCases := []struct {
		name     string
		remove   string
		expected string
	}{
		{"ShouldAuthenticateWithBothCookies", "", testUsername},
		{"ShouldAuthenticateWithOnlyTheAuthzCookie", "__Host-Http-authelia_session", testUsername},
		{"ShouldNotAuthenticateWithOnlyThePrimaryCookie", "__Secure-authelia_session_authz", anonymous},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			targetURI := &url.URL{Scheme: "https", Host: "app.example.com"}

			primary, err := mock.Ctx.GetSessionManagerByTargetURI(targetURI)
			require.NoError(t, err)

			userSession := session.NewUserSession(testUsername)
			userSession.CookieDomain = "example.com"
			userSession.SetOneFactorPassword(mock.Ctx.GetClock().Now(), false)

			require.NoError(t, primary.SaveSession(&userSession))

			if tc.remove != "" {
				mock.Ctx.Request.Header.DelCookie(tc.remove)
			}

			mock.UserProviderMock.EXPECT().
				GetDetailsCached(gomock.Eq(testUsername)).
				Return(&authentication.UserDetails{Username: testUsername}, nil).
				AnyTimes()

			manager, err := mock.Ctx.GetAuthzSessionManagerByTargetURI(targetURI)
			require.NoError(t, err)

			var authn *Authn

			withAuthzRequest(mock.Ctx, func() {
				authn, err = NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways()).Get(mock.Ctx, manager, nil)
			})

			require.NoError(t, err)
			assert.Equal(t, tc.expected, authn.Username)
		})
	}
}

func TestSessionShouldNotBeResolvedFromTheAuthzCookieByTheAPI(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	userSession := mock.Ctx.NewSession()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(mock.Ctx.GetClock().Now(), false)

	require.NoError(t, mock.Ctx.SaveSession(&userSession))

	saved, err := mock.Ctx.GetSession()

	require.NoError(t, err)
	require.Equal(t, testUsername, saved.Username)
	require.False(t, saved.IsAnonymous())

	authz := mock.Ctx.Request.Header.Cookie("__Secure-authelia_session_authz")

	require.NotEmpty(t, authz)

	other := mocks.NewMockAutheliaCtx(t)
	defer other.Close()

	other.Ctx.Providers.Session = mock.Ctx.Providers.Session
	other.Ctx.Request.Header.SetCookieBytesKV([]byte("__Secure-authelia_session_authz"), authz)

	actual, err := other.Ctx.GetSession()

	require.NoError(t, err)
	assert.Equal(t, "", actual.Username)
	assert.True(t, actual.IsAnonymous())
}

func TestSessionShouldRecoverTheAuthzCookieOnTheNextPortalRequest(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	userSession := mock.Ctx.NewSession()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(mock.Ctx.GetClock().Now(), false)

	require.NoError(t, mock.Ctx.SaveSession(&userSession))

	primary := mock.Ctx.Request.Header.Cookie("__Host-Http-authelia_session")
	issued := mock.Ctx.Request.Header.Cookie("__Secure-authelia_session_authz")

	require.NotEmpty(t, primary)
	require.NotEmpty(t, issued)

	other := mocks.NewMockAutheliaCtx(t)
	defer other.Close()

	other.Ctx.Providers.Session = mock.Ctx.Providers.Session
	other.Ctx.Request.Header.SetCookieBytesKV([]byte("__Host-Http-authelia_session"), primary)

	targetURI := &url.URL{Scheme: "https", Host: "app.example.com"}

	manager, err := other.Ctx.GetAuthzSessionManagerByTargetURI(targetURI)
	require.NoError(t, err)

	var before session.UserSession

	withAuthzRequest(other.Ctx, func() {
		before, err = manager.GetSession()
	})

	require.NoError(t, err)
	require.True(t, before.IsAnonymous())

	actual, err := other.Ctx.GetSession()

	require.NoError(t, err)
	assert.Equal(t, testUsername, actual.Username)
	assert.False(t, actual.IsAnonymous())

	healed := other.Ctx.Request.Header.Cookie("__Secure-authelia_session_authz")

	require.NotEmpty(t, healed)

	assert.Equal(t, issued, healed)
	assert.Equal(t, primary, other.Ctx.Request.Header.Cookie("__Host-Http-authelia_session"))

	cookie := fasthttp.AcquireCookie()
	defer fasthttp.ReleaseCookie(cookie)

	cookie.SetKey("__Secure-authelia_session_authz")

	require.True(t, other.Ctx.Response.Header.Cookie(cookie))
	assert.Equal(t, healed, cookie.Value())

	cookie.Reset()
	cookie.SetKey("__Host-Http-authelia_session")

	assert.False(t, other.Ctx.Response.Header.Cookie(cookie))

	manager, err = other.Ctx.GetAuthzSessionManagerByTargetURI(targetURI)
	require.NoError(t, err)

	var resolved session.UserSession

	withAuthzRequest(other.Ctx, func() {
		resolved, err = manager.GetSession()
	})

	require.NoError(t, err)
	assert.Equal(t, testUsername, resolved.Username)
	assert.False(t, resolved.IsAnonymous())
}

func TestAuthzShouldNotHonorTheSessionCookieAlone(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	userSession := mock.Ctx.NewSession()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(mock.Ctx.GetClock().Now(), false)

	require.NoError(t, mock.Ctx.SaveSession(&userSession))

	mock.Ctx.SetUserValue(middlewares.UserValueKeyAuthzEndpoint, true)

	actual, err := mock.Ctx.GetSession()

	require.NoError(t, err)
	assert.Equal(t, "", actual.Username)
	assert.True(t, actual.IsAnonymous())

	assert.ErrorIs(t, mock.Ctx.SaveSession(&userSession), session.ErrNotPermittedOnAuthzEndpointRequest)

	mock.Ctx.RemoveUserValue(middlewares.UserValueKeyAuthzEndpoint)

	actual, err = mock.Ctx.GetSession()

	require.NoError(t, err)
	assert.Equal(t, testUsername, actual.Username)
}

func TestHandleVerifyGETAuthorizationBearerSubject(t *testing.T) {
	subject := uuid.MustParse("e79b6494-8852-4439-860c-159f2cba83dc")

	testCases := []struct {
		name       string
		subject    string
		identifier *model.UserOpaqueIdentifier
		err        error
		expected   string
		invalid    bool
	}{
		{"ShouldAllowSubjectOfTheUser", subject.String(), &model.UserOpaqueIdentifier{Identifier: subject, Username: "john"}, nil, "", false},
		{"ShouldAllowSubjectOfTheUserWithDifferentCase", subject.String(), &model.UserOpaqueIdentifier{Identifier: subject, Username: "John"}, nil, "", false},
		{"ShouldRejectSubjectOfAnotherUser", subject.String(), &model.UserOpaqueIdentifier{Identifier: subject, Username: "fred"}, nil, "the subject 'e79b6494-8852-4439-860c-159f2cba83dc' of the token for user 'john' belongs to user 'fred'", true},
		{"ShouldRejectSubjectWhichDoesNotExist", subject.String(), nil, nil, "the subject 'e79b6494-8852-4439-860c-159f2cba83dc' of the token for user 'john' does not exist", true},
		{"ShouldRejectWithoutSubject", "", nil, nil, "the subject of the token is not a valid opaque identifier: invalid UUID length: 0", true},
		{"ShouldRejectWhenTheStorageFails", subject.String(), nil, fmt.Errorf("connection refused"), "failed to load the subject of the token for user 'john': connection refused", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			if tc.subject != "" {
				mock.StorageMock.EXPECT().LoadUserOpaqueIdentifier(gomock.Any(), subject).Return(tc.identifier, tc.err)
			}

			authn := &Authn{}

			err := handleVerifyGETAuthorizationBearerSubject(mock.Ctx, authn, "john", tc.subject)

			if tc.expected == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.expected)
			}

			if tc.invalid {
				require.NotNil(t, authn.Header.Error)
				assert.Equal(t, "invalid_token", authn.Header.Error.ErrorField)
			} else {
				assert.Nil(t, authn.Header.Error)
			}
		})
	}
}

type testDelayer struct {
	cached     bool
	delayed    bool
	successful bool
}

func (d *testDelayer) Delay(_ middlewares.TimingContext, _ time.Time, successful *bool) {
	d.delayed = true

	if successful != nil {
		d.successful = *successful
	}
}

func (d *testDelayer) CachedDelay(_ middlewares.TimingContext, _ time.Time, _, successful *bool) {
	d.cached = true

	if successful != nil {
		d.successful = *successful
	}
}

type mismatchedCookieDomainManager struct {
	session.AuthzManager

	userSession session.UserSession
}

func (m *mismatchedCookieDomainManager) GetSession() (userSession session.UserSession, err error) {
	return m.userSession, nil
}

func TestHandleGetUserDetailsShouldOnlyRetrieveExtendedDetailsWhenRequired(t *testing.T) {
	basic := &authentication.UserDetails{Username: testUsername, Groups: []string{"basic"}}
	extended := &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: testUsername, Groups: []string{"extended"}}}

	testCases := []struct {
		name     string
		extended bool
		setup    func(mock *mocks.MockAutheliaCtx)
		groups   []string
		nilValue bool
		err      string
	}{
		{
			"ShouldUseBasicDetails",
			false,
			func(mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetDetailsCached(testUsername).Return(basic, nil)
			},
			[]string{"basic"}, false, "",
		},
		{
			"ShouldUseExtendedDetails",
			true,
			func(mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetDetailsExtendedCached(testUsername).Return(extended, nil)
			},
			[]string{"extended"}, false, "",
		},
		{
			"ShouldHandleNoBasicDetails",
			false,
			func(mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetDetailsCached(testUsername).Return(nil, nil)
			},
			nil, true, "",
		},
		{
			"ShouldReturnBasicError",
			false,
			func(mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().GetDetailsCached(testUsername).Return(nil, fmt.Errorf("backend failure"))
			},
			nil, true, "backend failure",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			tc.setup(mock)

			details, err := handleGetUserDetails(mock.Ctx, testUsername, tc.extended)

			if tc.err != "" {
				require.EqualError(t, err, tc.err)
			} else {
				require.NoError(t, err)
			}

			if tc.nilValue {
				assert.Nil(t, details)

				return
			}

			require.NotNil(t, details)
			assert.Equal(t, tc.groups, details.GetGroups())
		})
	}
}

func TestHandleGetSessionUserDetailsShouldNotContactBackendForAnonymousSession(t *testing.T) {
	for _, extended := range []bool{false, true} {
		mock := mocks.NewMockAutheliaCtx(t)

		details, err := handleGetSessionUserDetails(mock.Ctx, "", extended)

		require.NoError(t, err)
		assert.Equal(t, "", details.GetUsername())

		mock.Close()
	}
}

func TestHandleGetSessionUserDetailsShouldHonorExtendedFlag(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().GetDetailsCached(testUsername).Return(&authentication.UserDetails{Username: testUsername}, nil),
		mock.UserProviderMock.EXPECT().GetDetailsExtendedCached(testUsername).Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: testUsername}}, nil),
	)

	details, err := handleGetSessionUserDetails(mock.Ctx, testUsername, false)
	require.NoError(t, err)
	assert.Equal(t, testUsername, details.GetUsername())

	details, err = handleGetSessionUserDetails(mock.Ctx, testUsername, true)
	require.NoError(t, err)
	assert.Equal(t, testUsername, details.GetUsername())
}

type testBearerIntrospectionProvider struct {
	client      oidc.Client
	requester   oauthelia2.AccessRequester
	mtlsEnforce bool
	mtlsHeader  string
}

func (p *testBearerIntrospectionProvider) GetMTLSEnforce(_ context.Context) bool {
	return p.mtlsEnforce
}

func (p *testBearerIntrospectionProvider) GetMTLSClientCertificateHeader(_ context.Context) string {
	return p.mtlsHeader
}

func (p *testBearerIntrospectionProvider) GetAudienceStrategy(_ context.Context) oauthelia2.AudienceStrategy {
	return nil
}

func (p *testBearerIntrospectionProvider) GetResourceStrategy(_ context.Context) oauthelia2.ResourceStrategy {
	return nil
}

func (p *testBearerIntrospectionProvider) GetDPoPStrategy(_ context.Context) oauthelia2.DPoPStrategy {
	return nil
}

func (p *testBearerIntrospectionProvider) GetDPoPNonceRequired(_ context.Context) bool {
	return false
}

func (p *testBearerIntrospectionProvider) GetDPoPEnforce(_ context.Context) bool {
	return false
}

func (p *testBearerIntrospectionProvider) GetRegisteredClient(_ context.Context, _ string) (oidc.Client, error) {
	return p.client, nil
}

func (p *testBearerIntrospectionProvider) IntrospectToken(_ context.Context, _ string, _ oauthelia2.TokenUse, _ oauthelia2.Session, _ ...string) (oauthelia2.TokenUse, oauthelia2.AccessRequester, error) {
	return oauthelia2.AccessToken, p.requester, nil
}

func TestHandleVerifyGETAuthorizationBearerIntrospectionAudience(t *testing.T) {
	testCases := []struct {
		name           string
		url            string
		strategy       string
		grantAudience  []string
		grantResource  []string
		clientAudience []string
		clientResource []string
		expected       string
	}{
		{"ShouldAcceptCanonicalTargetWithoutQuery", "https://A.example.com:443/api/?page=2#frag", "", []string{"https://a.example.com/api/"}, nil, []string{"https://a.example.com/api/"}, nil, ""},
		{"ShouldAcceptCanonicalTargetWithoutUserInfo", "https://user:pass@a.example.com/api/", "", []string{"https://a.example.com/api/"}, nil, []string{"https://a.example.com/api/"}, nil, ""},
		{"ShouldAcceptResourceSubpathWithPrefixStrategy", "https://a.example.com/api/v1", oidc.StrategyPrefix, nil, []string{"https://a.example.com/api"}, nil, []string{"https://a.example.com/api"}, ""},
		{"ShouldRejectResourceSubpathByDefault", "https://a.example.com/api/v1", "", nil, []string{"https://a.example.com/api"}, nil, []string{"https://a.example.com/api"}, "the granted audience and resource does not match the request"},
		{"ShouldRejectGrantMismatchWithClientMatch", "https://a.example.com/api/a%2Fb", "", []string{"https://a.example.com/api/a/b"}, nil, []string{"https://a.example.com/api/a%2Fb"}, nil, "the granted audience and resource does not match the request"},
		{"ShouldRejectClientMismatchWithGrantMatch", "https://a.example.com/api/a%2Fb", "", []string{"https://a.example.com/api/a%2Fb"}, nil, []string{"https://a.example.com/api/a/b"}, nil, "is registered but does not permit an audience for the url"},
		{"ShouldRejectClientResourceMismatchWithGrantMatch", "https://a.example.com/api/v1", oidc.StrategyPrefix, nil, []string{"https://a.example.com/api"}, nil, []string{"https://a.example.com/other"}, "is registered but does not permit an audience for the url"},
		{"ShouldAcceptResourceForRFC3986Path", "https://a.example.com/public//../admin", oidc.StrategyPrefix, nil, []string{"https://a.example.com/public"}, nil, []string{"https://a.example.com/"}, ""},
		{"ShouldRejectResourceForMergedPath", "https://a.example.com/public//../admin", oidc.StrategyPrefix, nil, []string{"https://a.example.com/admin"}, nil, []string{"https://a.example.com/"}, "the granted audience and resource does not match the request"},
		{"ShouldAcceptAudienceForRFC3986Path", "https://a.example.com/public//../admin", "", []string{"https://a.example.com/public/admin"}, nil, []string{"https://a.example.com/public/admin"}, nil, ""},
		{"ShouldRejectClientResourceForMergedPath", "https://a.example.com/public//../admin", oidc.StrategyPrefix, nil, []string{"https://a.example.com/"}, nil, []string{"https://a.example.com/admin"}, "does not permit an audience for the url"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			target, err := url.ParseRequestURI(tc.url)
			require.NoError(t, err)

			object := authorization.NewObject(target, "GET")

			session := oidc.NewSession()
			session.ClientID = "client"
			session.ClientCredentials = true

			requester := &oauthelia2.AccessRequest{
				Request: oauthelia2.Request{
					GrantedAudience: tc.grantAudience,
					GrantedResource: tc.grantResource,
					Session:         session,
				},
			}

			provider := &testBearerIntrospectionProvider{
				client: &oidc.RegisteredClient{
					ID:               "client",
					Scopes:           []string{oidc.ScopeAutheliaBearerAuthz},
					Audience:         tc.clientAudience,
					Resource:         tc.clientResource,
					ResourceStrategy: oidc.NewResourceStrategy(tc.strategy),
				},
				requester: requester,
			}

			authn := &Authn{Header: HeaderAuthorization{Authorization: &model.Authorization{}}}

			require.NoError(t, authn.Header.Authorization.ParseBearer("abc123"))

			_, _, clientID, _, _, err := handleVerifyGETAuthorizationBearerIntrospection(t.Context(), provider, authn, &object, nil, nil)

			if tc.expected == "" {
				assert.NoError(t, err)
				assert.Equal(t, "client", clientID)
			} else {
				assert.ErrorContains(t, err, tc.expected)
			}
		})
	}
}

func TestHandleVerifyGETAuthorizationBearerIntrospectionJWTAccessToken(t *testing.T) {
	testCases := []struct {
		name      string
		stateless bool
	}{
		{"ShouldAuthorizeStatefulIntrospection", false},
		{"ShouldAuthorizeStatelessIntrospection", true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			client := newTestOIDCClientCredentialsClient(t)
			client.AccessTokenSignedResponseAlg = oidc.SigningAlgRSAUsingSHA256
			client.AccessTokenSignedResponseKeyID = testOIDCKeyID
			client.Audience = []string{"https://app.example.com/"}

			config := newTestOIDCConfig(t)
			config.Discovery.JWTResponseAccessTokens = true
			config.EnableJWTAccessTokenStatelessIntrospection = tc.stateless
			config.Clients = []schema.IdentityProvidersOpenIDConnectClient{client}

			setupTestOIDCProvider(t, mock, config)
			setupTestOIDCSessionStore(t, mock)

			rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
				testOIDCFormParameterGrantType:    []string{oidc.GrantTypeClientCredentials},
				oidc.FormParameterClientID:        []string{testOIDCClientCredentialsID},
				testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
				oidc.FormParameterScope:           []string{testOIDCScopeBearerAuthz},
				testOIDCFormParameterAudience:     []string{"https://app.example.com/"},
			})

			OAuth2TokenPOST(mock.Ctx, rw, r)

			require.Equal(t, http.StatusOK, rw.Code)

			token, ok := getTestOAuth2ErrorResponse(t, rw)["access_token"].(string)

			require.True(t, ok)
			require.True(t, strings.HasPrefix(token, "eyJ"))

			target, err := url.ParseRequestURI("https://app.example.com")
			require.NoError(t, err)

			object := authorization.NewObject(target, fasthttp.MethodGet)

			authn := &Authn{Header: HeaderAuthorization{Authorization: &model.Authorization{}}}

			require.NoError(t, authn.Header.Authorization.ParseBearer(token))

			_, _, clientID, ccs, level, err := handleVerifyGETAuthorizationBearerIntrospection(mock.Ctx, mock.Ctx.Providers.OpenIDConnect, authn, &object, nil, nil)

			require.NoError(t, err)
			assert.Equal(t, testOIDCClientCredentialsID, clientID)
			assert.True(t, ccs)
			assert.Equal(t, authentication.OneFactor, level)
		})
	}
}

func TestHandleVerifyGETAuthorizationBearerMTLS(t *testing.T) {
	ca, caKey := newTestMTLSCertificate(t, "ca", "", nil, nil)
	leaf, _ := newTestMTLSCertificate(t, "client", "client.example.com", ca, caKey)
	other, _ := newTestMTLSCertificate(t, "other", "other.example.com", ca, caKey)

	encode := func(cert *x509.Certificate) []byte {
		return []byte(":" + base64.StdEncoding.EncodeToString(cert.Raw) + ":")
	}

	testCases := []struct {
		name     string
		enforce  bool
		header   string
		bound    string
		values   [][]byte
		expected string
	}{
		{"ShouldAllowUnboundToken", false, "Client-Cert", "", nil, ""},
		{"ShouldAllowUnboundTokenWithCertificate", false, "Client-Cert", "", [][]byte{encode(leaf)}, ""},
		{"ShouldRejectUnboundTokenWhenEnforced", true, "Client-Cert", "", nil, "error validating the client certificate binding: The access token provided is expired, revoked, malformed, or invalid for other reasons. The credential used to authenticate the request is not bound to a client certificate. Mutual-TLS is enforced, so every credential presented to authenticate a request must be bound to a client certificate, but this credential records no binding."},
		{"ShouldAllowBoundTokenWithMatchingCertificate", false, "Client-Cert", oauthelia2.X509CertificateSHA256Thumbprint(leaf), [][]byte{encode(leaf)}, ""},
		{"ShouldRejectBoundTokenWithDifferentCertificate", false, "Client-Cert", oauthelia2.X509CertificateSHA256Thumbprint(leaf), [][]byte{encode(other)}, "error validating the client certificate binding: The access token provided is expired, revoked, malformed, or invalid for other reasons. The client certificate does not match the certificate the access token is bound to."},
		{"ShouldRejectBoundTokenWithoutCertificate", false, "Client-Cert", oauthelia2.X509CertificateSHA256Thumbprint(leaf), nil, "error validating the client certificate binding: The access token provided is expired, revoked, malformed, or invalid for other reasons. The access token is bound to a client certificate but the request was not made over a mutually authenticated TLS connection."},
		{"ShouldRejectBoundTokenInConnectionMode", false, "", oauthelia2.X509CertificateSHA256Thumbprint(leaf), [][]byte{encode(leaf)}, "error validating the client certificate binding: The access token provided is expired, revoked, malformed, or invalid for other reasons. The access token is bound to a client certificate which cannot be verified at this endpoint. The access token is bound to a client certificate but no trusted proxy client certificate header is configured, and the connection to this endpoint is not the client's."},
		{"ShouldRejectBoundTokenWithDuplicateHeaders", false, "Client-Cert", oauthelia2.X509CertificateSHA256Thumbprint(leaf), [][]byte{encode(leaf), encode(leaf)}, "error validating the client certificate binding: The access token provided is expired, revoked, malformed, or invalid for other reasons. The client certificate could not be read. the client certificate header was present more than once"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := &testBearerIntrospectionProvider{mtlsEnforce: tc.enforce, mtlsHeader: tc.header}

			session := oidc.NewSession()
			session.SetClientCertificateSHA256Thumbprint(tc.bound)

			err := handleVerifyGETAuthorizationBearerMTLS(context.Background(), provider, session, tc.values)

			if tc.expected == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.expected)
			}
		})
	}
}
