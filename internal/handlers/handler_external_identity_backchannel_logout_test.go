// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"crypto/rsa"
	"errors"
	"net/url"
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
	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestExternalIdentityBackChannelLogoutPOSTShouldLogoutTheClientsOfAuthelia(t *testing.T) {
	key, server, _ := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	mock := newTestOpenIDConnectCallbackMock(t)
	defer mock.Close()

	rp := newTestBackChannelLogoutRP(t)

	userSession, issuer := setupTestBackChannelLogout(t, mock, schema.IdentityProvidersOpenIDConnectClient{ID: "downstream", BackChannelLogoutURI: rp.URL})

	mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(t, server, "/token", key, false)

	subject, err := mock.Ctx.Providers.OpenIDConnect.GetSubject(mock.Ctx, "", testUsername)
	require.NoError(t, err)

	sid := uuid.Must(uuid.NewRandom()).String()

	setupTestBackChannelLogoutStore(mock, issuer, userSession.PublicID, testBackChannelLogoutParticipant{sid: sid, clientID: "downstream", subject: subject.String()})

	record := model.NewExternalIdentitySession(model.ExternalIdentitySession{Protocol: "oauth2", ID: 7, SessionIssuer: issuer, PublicID: userSession.PublicID, Provider: "example", Issuer: testExternalIdentityIssuer, Subject: "abc123", SessionID: "upstream-sid"})

	gomock.InOrder(
		mock.StorageMock.EXPECT().SaveExternalIdentityLogout(mock.Ctx, gomock.Any()).DoAndReturn(func(_ context.Context, logout model.ExternalIdentityLogout) error {
			assert.True(t, logout.Includes(record))
			assert.Equal(t, lifespanExternalIdentityLogout, logout.ExpiresAt.Sub(logout.ReceivedAt))

			return nil
		}),
		mock.StorageMock.EXPECT().LoadExternalIdentitySessionsByLogout(mock.Ctx, gomock.Any()).Return([]model.ExternalIdentitySession{record}, nil),
		mock.StorageMock.EXPECT().DeleteExternalIdentitySession(mock.Ctx, 7).Return(nil),
	)

	setTestExternalIdentityLogoutToken(t, mock, key, nil)

	ExternalIdentityBackChannelLogoutPOST(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	strategy, err := mock.Ctx.GetSessionProvider()
	require.NoError(t, err)

	exists, err := strategy.Exists(mock.Ctx, userSession.PublicID)
	require.NoError(t, err)
	assert.False(t, exists)

	logged := false

	for _, entry := range mock.Hook.AllEntries() {
		if entry.Message == "User has logged out" {
			logged = true

			assert.Equal(t, testUsername, entry.Data["username"])
			assert.Equal(t, logoutTriggerExternalIdentity, entry.Data["trigger"])
			assert.Equal(t, "example", entry.Data["provider"])
		}
	}

	assert.True(t, logged)

	received := rp.Received()

	require.Len(t, received, 1)
	assert.Equal(t, []any{"downstream"}, received[0][oidc.ClaimAudience])
	assert.Equal(t, sid, received[0][oidc.ClaimSessionID])
	assert.Equal(t, subject.String(), received[0][oidc.ClaimSubject])
}

func TestExternalIdentityBackChannelLogoutPOST(t *testing.T) {
	refused := errors.New("connection refused")

	testCases := []struct {
		name     string
		claims   map[string]any
		setup    func(mock *mocks.MockAutheliaCtx)
		request  func(ctx *fasthttp.RequestCtx)
		expected int
		message  string
	}{
		{
			name: "ShouldAcceptALogoutWithoutSessions",
			setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().SaveExternalIdentityLogout(mock.Ctx, gomock.Any()).Return(nil)
				mock.StorageMock.EXPECT().LoadExternalIdentitySessionsByLogout(mock.Ctx, gomock.Any()).Return(nil, nil)
			},
			expected: fasthttp.StatusOK,
		},
		{
			name: "ShouldRequestARetryWhenTheLogoutCanNotBeRecorded",
			setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().SaveExternalIdentityLogout(mock.Ctx, gomock.Any()).Return(refused)
			},
			expected: fasthttp.StatusServiceUnavailable,
			message:  "connection refused",
		},
		{
			name: "ShouldRequestARetryWhenTheSessionsCanNotBeLoaded",
			setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().SaveExternalIdentityLogout(mock.Ctx, gomock.Any()).Return(nil)
				mock.StorageMock.EXPECT().LoadExternalIdentitySessionsByLogout(mock.Ctx, gomock.Any()).Return(nil, refused)
			},
			expected: fasthttp.StatusServiceUnavailable,
			message:  "connection refused",
		},
		{
			name: "ShouldRetainTheRecordOfASessionWhichCanNotBeEndedAndEndTheOthers",
			setup: func(mock *mocks.MockAutheliaCtx) {
				strategy, _ := mock.Ctx.GetSessionProvider()

				mock.StorageMock.EXPECT().SaveExternalIdentityLogout(mock.Ctx, gomock.Any()).Return(nil)
				mock.StorageMock.EXPECT().LoadExternalIdentitySessionsByLogout(mock.Ctx, gomock.Any()).Return([]model.ExternalIdentitySession{
					{ID: 1, SessionIssuer: strategy.GetIssuer()},
					{ID: 2, SessionIssuer: strategy.GetIssuer(), PublicID: "b"},
				}, nil)
				mock.StorageMock.EXPECT().DeleteExternalIdentitySession(mock.Ctx, 2).Return(nil)
			},
			expected: fasthttp.StatusServiceUnavailable,
			message:  "the public identifier is empty",
		},
		{
			name:     "ShouldRefuseAnotherContentType",
			request:  func(ctx *fasthttp.RequestCtx) { ctx.Request.Header.SetContentType("application/json") },
			expected: fasthttp.StatusBadRequest,
			message:  "the content type of the request",
		},
		{
			name: "ShouldRefuseATokenInTheQuery",
			request: func(ctx *fasthttp.RequestCtx) {
				ctx.Request.SetRequestURI("/api/oidc/backchannel-logout?" + string(ctx.PostBody()))
				ctx.Request.SetBodyString("")
			},
			expected: fasthttp.StatusBadRequest,
		},
		{
			name:     "ShouldRefuseABodyWhichCanNotBeParsed",
			request:  func(ctx *fasthttp.RequestCtx) { ctx.Request.SetBodyString("logout_token=%zz") },
			expected: fasthttp.StatusBadRequest,
			message:  "the request can't be parsed",
		},
		{name: "ShouldRefuseAnUnknownIssuer", claims: map[string]any{"iss": "https://other.example.com"}, expected: fasthttp.StatusBadRequest, message: "no provider has the issuer and the client of the token"},
		{name: "ShouldRefuseAnUnknownAudience", claims: map[string]any{"aud": "other"}, expected: fasthttp.StatusBadRequest, message: "no provider has the issuer and the client of the token"},
		{name: "ShouldRefuseANonce", claims: map[string]any{"nonce": "abc"}, expected: fasthttp.StatusBadRequest},
		{name: "ShouldRefuseWithoutTheEvent", claims: map[string]any{"events": nil}, expected: fasthttp.StatusBadRequest},
	}

	key, server, _ := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)
			defer mock.Close()

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(t, server, "/token", key, false)

			if tc.setup != nil {
				tc.setup(mock)
			}

			token := setTestExternalIdentityLogoutToken(t, mock, key, tc.claims)

			if tc.request != nil {
				tc.request(mock.Ctx.RequestCtx)
			}

			ExternalIdentityBackChannelLogoutPOST(mock.Ctx)

			assert.Equal(t, tc.expected, mock.Ctx.Response.StatusCode())

			for _, entry := range mock.Hook.AllEntries() {
				line, err := entry.String()
				require.NoError(t, err)

				assert.NotContains(t, line, token)
			}

			if tc.expected != fasthttp.StatusOK {
				require.NotNil(t, mock.Hook.LastEntry())
				assert.Equal(t, logrus.ErrorLevel, mock.Hook.LastEntry().Level)
				assert.Equal(t, logFmtErrExternalIdentityBackChannelLogout, mock.Hook.LastEntry().Message)
				assert.ErrorContains(t, mock.Hook.LastEntry().Data[logrus.ErrorKey].(error), tc.message)
			}
		})
	}
}

func TestFirstFactorExternalIdentityCallbackGETShouldRecordTheSession(t *testing.T) {
	testCases := []struct {
		name     string
		save     error
		load     error
		logouts  func(now time.Time) []model.ExternalIdentityLogout
		expected bool

		// endSession is true when the provider has an end session endpoint configured.
		endSession bool
	}{
		{"ShouldRecord", nil, nil, nil, true, false},
		{"ShouldRecordTheIDTokenWhenTheProviderSignsTheUserOut", nil, nil, nil, true, true},
		{"ShouldIgnoreALogoutBeforeTheSignInStarted", nil, nil, func(now time.Time) []model.ExternalIdentityLogout {
			return []model.ExternalIdentityLogout{model.NewExternalIdentityLogout("oauth2", testExternalIdentityIssuer, "abc123", "", now.Add(-time.Minute), lifespanExternalIdentityLogout)}
		}, true, false},
		{"ShouldEndTheSessionWhenLoggedOutDuringTheSignIn", nil, nil, func(now time.Time) []model.ExternalIdentityLogout {
			return []model.ExternalIdentityLogout{model.NewExternalIdentityLogout("oauth2", testExternalIdentityIssuer, "abc123", "", now, lifespanExternalIdentityLogout)}
		}, false, false},
		{"ShouldEndTheSessionWhenItCanNotBeRecorded", errors.New("connection refused"), nil, nil, false, false},
		{"ShouldEndTheSessionWhenTheLogoutsCanNotBeLoaded", nil, errors.New("connection refused"), nil, false, false},
	}

	key, server, _ := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)
			defer mock.Close()

			config := newTestRelyingPartyProviderConfig(server.URL+"/token", "", key, false)

			if tc.endSession {
				config.Endpoints.EndSession = "https://op.example.com/logout"
			}

			mock.Ctx.Providers.ExternalIdentity = newTestExternalIdentityProviders(t, server, "example", config)
			mock.Ctx.SetUserValue("provider", "example")
			mock.Ctx.Request.SetRequestURI("/api/identity/example/callback?code=the-code&state=the-state&iss=https%3A%2F%2Fop.example.com&session_state=the-session-state")
			mock.Ctx.Request.SetHost("login.example.com:8080")

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			now := mock.Ctx.GetClock().Now()

			userSession.ExternalIdentity = &session.ExternalIdentityFlow{
				Provider: "example",
				Handle:   newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false),
				Expires:  now.Add(timeoutExternalIdentityFlow),
			}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			mock.StorageMock.EXPECT().LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", testExternalIdentityIssuer, "abc123").
				Return(&model.ExternalIdentityLink{ID: 1, Provider: "example", Issuer: testExternalIdentityIssuer, Subject: "abc123", Username: "john"}, nil)
			mock.StorageMock.EXPECT().LoadBannedIP(mock.Ctx, gomock.Any()).Return(nil, nil)
			mock.StorageMock.EXPECT().LoadBannedUser(mock.Ctx, "john").Return(nil, nil)
			mock.UserProviderMock.EXPECT().GetDetails("john").Return(&authentication.UserDetails{Username: "john", DisplayName: "John Smith", Emails: []string{"john@example.com"}}, nil)

			var record model.ExternalIdentitySession

			mock.StorageMock.EXPECT().SaveExternalIdentitySession(mock.Ctx, gomock.Any()).DoAndReturn(func(_ context.Context, session model.ExternalIdentitySession) error {
				record = session

				return tc.save
			})

			if tc.save == nil {
				var logouts []model.ExternalIdentityLogout

				if tc.logouts != nil {
					logouts = tc.logouts(now)
				}

				mock.StorageMock.EXPECT().LoadExternalIdentityLogoutsBySession(mock.Ctx, gomock.Any()).Return(logouts, tc.load)
			}

			if tc.expected {
				mock.StorageMock.EXPECT().UpdateExternalIdentityLinkSignIn(mock.Ctx, 1, gomock.Any()).Return(nil)
				mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Any()).Return(nil)
			}

			testExternalIdentityCallbackGET(mock, false)

			userSession, err = mock.Ctx.GetSession()
			require.NoError(t, err)

			assert.Equal(t, tc.expected, userSession.Username == "john")

			strategy, err := mock.Ctx.GetSessionProvider()
			require.NoError(t, err)

			stored, err := strategy.Exists(mock.Ctx, record.PublicID)
			require.NoError(t, err)

			assert.Equal(t, tc.expected, stored)

			assert.Equal(t, strategy.GetIssuer(), record.SessionIssuer)
			assert.NotEmpty(t, record.PublicID)
			assert.Equal(t, "example", record.Provider)
			assert.Equal(t, "client", record.ClientID)
			assert.Equal(t, testExternalIdentityIssuer, record.Issuer)
			assert.Equal(t, "abc123", record.Subject)
			assert.Equal(t, "the-session-state", record.SessionState)
			assert.NotEmpty(t, record.SubjectSignature)
			assert.Empty(t, record.SessionIDSignature)

			if tc.endSession {
				_, _, err = jwt.NewParser().ParseUnverified(string(record.IDToken), jwt.MapClaims{})
				assert.NoError(t, err)
			} else {
				assert.Empty(t, record.IDToken, "the ID Token must not be stored when nothing uses it")
			}

			if !tc.expected {
				assert.Equal(t, "https://login.example.com:8080/?external_identity_error=true", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
			}
		})
	}
}

func setTestExternalIdentityLogoutToken(t *testing.T, mock *mocks.MockAutheliaCtx, key *rsa.PrivateKey, changes map[string]any) (raw string) {
	t.Helper()

	now := time.Now()

	claims := jwt.MapClaims{
		"iss": testExternalIdentityIssuer, "aud": "client", "sub": "abc123", "sid": "upstream-sid", "jti": uuid.Must(uuid.NewRandom()).String(),
		"iat": now.Unix(), "exp": now.Add(time.Minute).Unix(),
		"events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}},
	}

	for name, value := range changes {
		if value == nil {
			delete(claims, name)
		} else {
			claims[name] = value
		}
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "kid1"
	token.Header["typ"] = "logout+jwt"

	raw, err := token.SignedString(key)
	require.NoError(t, err)

	mock.Ctx.Request.Header.SetMethod(fasthttp.MethodPost)
	mock.Ctx.Request.Header.SetContentType("application/x-www-form-urlencoded")
	mock.Ctx.Request.SetBodyString(url.Values{"logout_token": {raw}}.Encode())

	return raw
}

func TestEndExternalIdentitySessionShouldLogoutTheClientsOfARemovedDomain(t *testing.T) {
	mock := newTestOpenIDConnectCallbackMock(t)
	defer mock.Close()

	rp := newTestBackChannelLogoutRP(t)

	userSession, _ := setupTestBackChannelLogout(t, mock, schema.IdentityProvidersOpenIDConnectClient{ID: "downstream", BackChannelLogoutURI: rp.URL})

	subject, err := mock.Ctx.Providers.OpenIDConnect.GetSubject(mock.Ctx, "", testUsername)
	require.NoError(t, err)

	const removed = "the-issuer-of-a-domain-which-was-removed"

	sid := uuid.Must(uuid.NewRandom()).String()

	setupTestBackChannelLogoutStore(mock, removed, userSession.PublicID, testBackChannelLogoutParticipant{sid: sid, clientID: "downstream", subject: subject.String()})

	mock.StorageMock.EXPECT().DeleteExternalIdentitySession(mock.Ctx, 7).Return(nil)

	_, err = endExternalIdentitySession(mock.Ctx, model.ExternalIdentitySession{ID: 7, SessionIssuer: removed, PublicID: userSession.PublicID, Provider: "example"}, logoutTriggerExternalIdentity)
	require.NoError(t, err)

	received := rp.Received()

	require.Len(t, received, 1)
	assert.Equal(t, sid, received[0][oidc.ClaimSessionID])
}

func TestEndExternalIdentitySessionShouldLogoutTheClientsWhenTheSessionCanNotBeDestroyed(t *testing.T) {
	mock := newTestOpenIDConnectCallbackMock(t)
	defer mock.Close()

	rp := newTestBackChannelLogoutRP(t)

	userSession, issuer := setupTestBackChannelLogout(t, mock, schema.IdentityProvidersOpenIDConnectClient{ID: "downstream", BackChannelLogoutURI: rp.URL})

	subject, err := mock.Ctx.Providers.OpenIDConnect.GetSubject(mock.Ctx, "", testUsername)
	require.NoError(t, err)

	mock.Ctx.Providers.Session = &testDestroyFailingSessionProvider{Provider: mock.Ctx.Providers.Session}

	sid := uuid.Must(uuid.NewRandom()).String()

	setupTestBackChannelLogoutStore(mock, issuer, userSession.PublicID, testBackChannelLogoutParticipant{sid: sid, clientID: "downstream", subject: subject.String()})

	_, err = endExternalIdentitySession(mock.Ctx, model.ExternalIdentitySession{ID: 7, SessionIssuer: issuer, PublicID: userSession.PublicID, Provider: "example"}, logoutTriggerExternalIdentity)

	assert.EqualError(t, err, "session backend unavailable")

	received := rp.Received()

	require.Len(t, received, 1)
	assert.Equal(t, sid, received[0][oidc.ClaimSessionID])
}

func TestEndExternalIdentitySessionShouldReturnEveryFailure(t *testing.T) {
	mock := newTestOpenIDConnectCallbackMock(t)
	defer mock.Close()

	setupTestBackChannelLogout(t, mock, schema.IdentityProvidersOpenIDConnectClient{ID: "downstream", BackChannelLogoutURI: "https://app.example.com/logout"})

	mock.Ctx.Providers.Session = &testDestroyFailingSessionProvider{Provider: mock.Ctx.Providers.Session}

	mock.StorageMock.EXPECT().EndOAuth2Session(gomock.Any(), "issuer", "a", gomock.Any()).MinTimes(1).Return(nil, errors.New("connection refused"))

	_, err := endExternalIdentitySession(mock.Ctx, model.ExternalIdentitySession{ID: 7, SessionIssuer: "issuer", PublicID: "a"}, logoutTriggerExternalIdentity)

	assert.ErrorContains(t, err, "connection refused")
	assert.ErrorContains(t, err, "session backend unavailable")
}

type testDestroyFailingSessionProvider struct {
	session.Provider
}

func (*testDestroyFailingSessionProvider) DestroyByPublicID(context.Context, string, string) (username string, err error) {
	return "", errors.New("session backend unavailable")
}
