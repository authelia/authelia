// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/storage"
)

func TestFirstFactorExternalIdentityCallbackReauthenticate(t *testing.T) {
	const (
		id       = "0e1b7cbf-3a0c-4f0e-9d0a-2d1d3f6b1f4e"
		decision = "https://login.example.com:8080/consent/openid/decision?"
		failure  = decision + "external_identity_error=true&flow=openid_connect&flow_id=" + id
	)

	now := time.Now().Truncate(time.Second)

	link := &model.ExternalIdentityLink{ID: 1, Provider: "example", Issuer: "https://op.example.com", Subject: "abc123", Username: testUsername}
	record := &model.ExternalIdentitySession{ID: 7, Provider: "example", Issuer: "https://op.example.com", Subject: "abc123", SessionID: "the-old-sid"}

	testCases := []struct {
		name     string
		have     any
		link     *model.ExternalIdentityLink
		linkErr  error
		record   *model.ExternalIdentitySession
		banned   bool
		saveErr  error
		expected string
		log      string
		signsOut bool
	}{
		{
			name: "ShouldReturnTheUserToTheApplication",
			have: now.Unix(), link: link, record: record,
			expected: "https://login.example.com:8080/api/oidc/authorization?",
		},
		{
			name: "ShouldRejectAnUnlinkedIdentity",
			have: now.Unix(), linkErr: storage.ErrNoExternalIdentityLink,
			expected: failure, log: logFmtErrExternalIdentityCallback + ": the user can't authenticate again with an external identity which isn't linked to them",
		},
		{
			name: "ShouldRejectTheIdentityOfAnotherUser",
			have: now.Unix(), link: &model.ExternalIdentityLink{ID: 2, Provider: "example", Username: "harry"},
			expected: failure, log: logFmtErrExternalIdentityCallback + ": the user can't authenticate again with an external identity which isn't linked to them",
		},
		{
			name: "ShouldRejectAnUnknownTime",
			link: link, expected: failure, log: logFmtErrExternalIdentityCallback + ": the external provider didn't show that the user authenticated again",
		},
		{
			name: "ShouldRejectAnEarlierTime",
			have: now.Add(-time.Hour * 2).Unix(), link: link,
			expected: failure, log: logFmtErrExternalIdentityCallback + ": the external provider didn't show that the user authenticated again",
		},
		{
			name: "ShouldRejectABannedUser",
			have: now.Unix(), link: link, banned: true, expected: failure,
		},
		{
			name: "ShouldRejectWhenTheUserSignedInAnotherWay",
			have: now.Unix(), link: link, expected: failure, log: "Unsuccessful 1FA authentication attempt by user 'john'",
		},
		{
			name: "ShouldRejectWhenTheUserSignedInWithAnotherProvider",
			have: now.Unix(), link: link, record: &model.ExternalIdentitySession{ID: 7, Provider: "another", Issuer: "https://op.example.com"},
			expected: failure, log: "Unsuccessful 1FA authentication attempt by user 'john'",
		},
		{
			name: "ShouldEndTheSessionWhenItCanNotBeRecorded",
			have: now.Unix(), link: link, record: record, saveErr: errors.New("connection refused"),
			expected: failure, log: "Unsuccessful 1FA authentication attempt by user 'john'", signsOut: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)
			defer mock.Close()

			setupTestOIDCAuthorizationCodeFlow(t, mock, newTestOIDCAuthorizationCodeClient(t))

			mock.Ctx.Configuration.Administration.Enabled = true

			key, server := newTestExternalIdentityUpstream(t, map[string]any{"auth_time": tc.have, "sid": "the-new-sid"})

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(t, server, "/token", key, false)

			consent := &model.OAuth2ConsentSession{
				ChallengeID: uuid.MustParse(id), ClientID: testOIDCAuthorizationCodeID, Binding: mocks.UserAgentBindingDigest,
				Form: "client_id=" + testOIDCAuthorizationCodeID + "&prompt=login", RequestedAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour),
			}

			require.NoError(t, mock.StorageMock.SaveOAuth2ConsentSession(mock.Ctx, consent))

			publicID := setTestExternalIdentityReauthentication(t, mock, id, now.Add(-time.Hour))

			before := string(mock.Ctx.Response.Header.PeekCookie(session.SessionCookieName("authelia_session")))

			mock.StorageMock.EXPECT().LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").Return(tc.link, tc.linkErr)
			mock.StorageMock.EXPECT().LoadBannedIP(mock.Ctx, gomock.Any()).Return(nil, nil).AnyTimes()
			mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Any()).Return(nil).AnyTimes()
			mock.StorageMock.EXPECT().LoadExternalIdentitySession(mock.Ctx, gomock.Any(), publicID).Return(tc.record, nil).AnyTimes()

			if tc.banned {
				mock.StorageMock.EXPECT().LoadBannedUser(mock.Ctx, testUsername).Return([]model.BannedUser{{ID: 1, Username: testUsername}}, nil)
			} else {
				mock.StorageMock.EXPECT().LoadBannedUser(mock.Ctx, testUsername).Return(nil, nil).AnyTimes()
			}

			var saved []model.ExternalIdentitySession

			if tc.record == record {
				mock.StorageMock.EXPECT().DeleteExternalIdentitySession(mock.Ctx, 7).Return(nil)
				mock.StorageMock.EXPECT().SaveExternalIdentitySession(mock.Ctx, gomock.Any()).DoAndReturn(func(_ any, value model.ExternalIdentitySession) error {
					saved = append(saved, value)

					return tc.saveErr
				})

				if tc.saveErr == nil {
					mock.StorageMock.EXPECT().LoadExternalIdentityLogoutsBySession(mock.Ctx, gomock.Any()).Return(nil, nil)
					mock.StorageMock.EXPECT().UpdateExternalIdentityLinkSignIn(mock.Ctx, 1, gomock.Any()).Return(nil)
					mock.StorageMock.EXPECT().UpdateUserSignInDateByUsername(mock.Ctx, testUsername, gomock.Any()).Return(nil)
				}
			}

			testExternalIdentityCallbackGET(mock, false)

			require.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())

			location := string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation))

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			assert.Nil(t, userSession.ExternalIdentity)
			assert.Nil(t, userSession.ExternalIdentityPending)

			if tc.expected == failure {
				assert.Equal(t, failure, location)
				assert.Equal(t, tc.signsOut, userSession.IsAnonymous())

				if !tc.signsOut {
					assert.Equal(t, now.Add(-time.Hour).Unix(), userSession.FirstFactorAuthnTimestamp)
				}

				if tc.log != "" {
					assert.True(t, slices.ContainsFunc(mock.Hook.AllEntries(), func(entry *logrus.Entry) bool { return entry.Message == tc.log }))
				}

				return
			}

			assert.Contains(t, location, tc.expected)
			assert.Equal(t, testUsername, userSession.Username)
			assert.Equal(t, publicID, userSession.PublicID)
			assert.Equal(t, now.Unix(), userSession.FirstFactorAuthnTimestamp)
			assert.False(t, userSession.FirstFactorAuthnUnverified)
			assert.NotEqual(t, before, string(mock.Ctx.Response.Header.PeekCookie(session.SessionCookieName("authelia_session"))))

			require.Len(t, saved, 1)
			assert.Equal(t, "the-new-sid", saved[0].SessionID)
			assert.Equal(t, publicID, saved[0].PublicID)
		})
	}
}

func TestExternalIdentityReauthenticationProvider(t *testing.T) {
	expected := &oidc.ConsentReauthenticationProvider{ID: "example", Type: "openid_connect", Name: "Example"}

	testCases := []struct {
		name     string
		password bool
		record   *model.ExternalIdentitySession
		err      error
		expected *oidc.ConsentReauthenticationProvider
	}{
		{name: "ShouldReturnTheProvider", record: &model.ExternalIdentitySession{Provider: "example", Issuer: "https://op.example.com"}, expected: expected},
		{name: "ShouldReturnNoneAfterAPassword", password: true},
		{name: "ShouldReturnNoneWithoutARecord"},
		{name: "ShouldReturnNoneWhenTheRecordCanNotBeLoaded", err: errors.New("connection refused")},
		{name: "ShouldReturnNoneForARemovedProvider", record: &model.ExternalIdentitySession{Provider: "removed", Issuer: "https://op.example.com"}},
		{name: "ShouldReturnNoneForAnotherIssuer", record: &model.ExternalIdentitySession{Provider: "example", Issuer: "https://another.example.com"}},
		{name: "ShouldReturnNoneForAProviderWithoutATime", record: &model.ExternalIdentitySession{Provider: "discord", Issuer: "https://discord.com"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)
			defer mock.Close()

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProviders(t)

			if tc.record != nil && tc.record.Provider == "discord" {
				mock.Ctx.Providers.ExternalIdentity = identity.NewProvidersWith(&stubExternalIdentityProvider{id: "discord", issuer: "https://discord.com"})
			}

			userSession := session.NewUserSession(testUsername)

			if tc.password {
				userSession.SetOneFactorPassword(mock.Ctx.GetClock().Now(), false)
			} else {
				userSession.SetOneFactorExternalIdentity(mock.Ctx.GetClock().Now(), time.Time{}, false)

				mock.StorageMock.EXPECT().LoadExternalIdentitySession(mock.Ctx, gomock.Any(), userSession.PublicID).Return(tc.record, tc.err)
			}

			assert.Equal(t, tc.expected, externalIdentityReauthenticationProvider(mock.Ctx, &userSession))
		})
	}
}

func TestOAuth2ConsentGETShouldOfferTheReauthenticationProvider(t *testing.T) {
	const id = "0e1b7cbf-3a0c-4f0e-9d0a-2d1d3f6b1f4e"

	now := time.Now()

	testCases := []struct {
		name     string
		have     string
		expected map[string]any
	}{
		{"ShouldOfferWhenALoginIsRequired", "&prompt=login", map[string]any{"id": "example", "type": "openid_connect", "name": "Example"}},
		{"ShouldNotOfferWhenALoginIsNotRequired", "", nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)
			defer mock.Close()

			setupTestOIDCAuthorizationCodeFlow(t, mock, newTestOIDCAuthorizationCodeClient(t))

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProviders(t)

			require.NoError(t, mock.StorageMock.SaveOAuth2ConsentSession(mock.Ctx, &model.OAuth2ConsentSession{
				ChallengeID: uuid.MustParse(id), ClientID: testOIDCAuthorizationCodeID, Binding: mocks.UserAgentBindingDigest,
				Form: "client_id=" + testOIDCAuthorizationCodeID + tc.have, RequestedAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour),
			}))

			publicID := setTestExternalIdentityReauthentication(t, mock, id, now.Add(-time.Hour))

			mock.StorageMock.EXPECT().LoadExternalIdentitySession(mock.Ctx, gomock.Any(), publicID).
				Return(&model.ExternalIdentitySession{Provider: "example", Issuer: "https://op.example.com"}, nil).AnyTimes()

			mock.Ctx.Request.SetRequestURI("/api/oidc/consent?flow_id=" + id)

			OAuth2ConsentGET(mock.Ctx)

			var body struct {
				Status string         `json:"status"`
				Data   map[string]any `json:"data"`
			}

			require.NoError(t, json.Unmarshal(mock.Ctx.Response.Body(), &body))
			require.Equal(t, "OK", body.Status)

			actual, ok := body.Data["reauthentication_provider"]

			assert.Equal(t, tc.expected != nil, ok)

			if ok {
				assert.Equal(t, tc.expected, actual)
			}
		})
	}
}

func TestExternalIdentityLoginShouldDecideTheAuthenticationTimeOfAnApplication(t *testing.T) {
	const essential = `{"id_token":{"auth_time":{"essential":true}}}`

	now := time.Now().Truncate(time.Second)

	testCases := []struct {
		name     string
		claim    any
		have     url.Values
		expected time.Time
		login    bool
		err      string
	}{
		{"ShouldReportTheTimeOfTheProvider", now.Add(-time.Hour).Unix(), url.Values{}, now.Add(-time.Hour), false, ""},
		{"ShouldAcceptATimeWithinTheMaximumAge", now.Add(-time.Hour).Unix(), url.Values{"max_age": {"7200"}}, now.Add(-time.Hour), false, ""},
		{"ShouldRequireALoginWhenTheTimeExceedsTheMaximumAge", now.Add(-time.Hour).Unix(), url.Values{"max_age": {"300"}}, time.Time{}, true, ""},
		{"ShouldReportTheTimeOfTheProviderWhenItIsEssential", now.Add(-time.Hour).Unix(), url.Values{"claims": {essential}}, now.Add(-time.Hour), false, ""},
		{"ShouldNotReportAnUnknownTime", nil, url.Values{}, time.Time{}, false, ""},
		{"ShouldNotReportAnUnknownTimeWhenItIsVoluntary", nil, url.Values{"claims": {`{"id_token":{"auth_time":null}}`}}, time.Time{}, false, ""},
		{"ShouldNotReportAnUnknownTimeWithPromptNone", nil, url.Values{"prompt": {"none"}}, time.Time{}, false, ""},
		{"ShouldRequireALoginWhenAnUnknownTimeIsEssential", nil, url.Values{"claims": {essential}}, time.Time{}, true, ""},
		{"ShouldRefusePromptNoneWhenAnUnknownTimeIsEssential", nil, url.Values{"claims": {essential}, "prompt": {"none"}}, time.Time{}, false, "login_required"},
		{"ShouldRefusePromptNoneForAMaximumAgeWithoutATime", nil, url.Values{"max_age": {"7200"}, "prompt": {"none"}}, time.Time{}, false, "login_required"},
		{"ShouldRequireALoginForAMaximumAgeWithoutATime", nil, url.Values{"max_age": {"7200"}}, time.Time{}, true, ""},
		{"ShouldRequireALoginForAPromptWithoutATime", nil, url.Values{"prompt": {"login"}}, time.Time{}, true, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)
			defer mock.Close()

			key, server := newTestExternalIdentityUpstream(t, map[string]any{"auth_time": tc.claim})

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(t, server, "/token", key, false)
			mock.Ctx.SetUserValue("provider", "example")
			mock.Ctx.Request.SetRequestURI("/api/identity/example/callback?code=the-code&state=the-state&iss=https%3A%2F%2Fop.example.com")
			mock.Ctx.Request.SetHost("login.example.com:8080")

			setTestExternalIdentityFlow(t, mock, identity.ResponseModeQuery, false)
			setupTestOpenIDConnectCallbackLinked(mock)

			testExternalIdentityCallbackGET(mock, false)

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)
			require.Equal(t, testUsername, userSession.Username)

			client := newTestOIDCAuthorizationCodeClient(t)
			client.ConsentMode = "implicit"

			setupTestOIDCAuthorizationCodeFlow(t, mock, client)

			values := newTestOIDCAuthorizationValues()

			maps.Copy(values, tc.have)

			if tc.err != "" {
				rw, r := newTestOAuth2Request(t, fasthttp.MethodGet, testOIDCAuthorizationEndpoint, values)

				OAuth2AuthorizationGET(mock.Ctx, rw, r)

				location, err := url.Parse(rw.Header().Get(fasthttp.HeaderLocation))
				require.NoError(t, err)

				assert.Equal(t, tc.err, location.Query().Get("error"))

				return
			}

			if tc.login {
				rw, r := newTestOAuth2Request(t, fasthttp.MethodGet, testOIDCAuthorizationEndpoint, values)

				OAuth2AuthorizationGET(mock.Ctx, rw, r)

				assert.Contains(t, rw.Header().Get(fasthttp.HeaderLocation), oidc.FrontendEndpointPathConsentDecision)

				return
			}

			rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
				testOIDCFormParameterGrantType:    []string{oidc.GrantTypeAuthorizationCode},
				oidc.FormParameterClientID:        []string{testOIDCAuthorizationCodeID},
				testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
				testOIDCFormParameterCode:         []string{mustGetTestOIDCAuthorizationCode(t, mock, values)},
				oidc.FormParameterRedirectURI:     []string{testOIDCRedirectURI},
			})

			OAuth2TokenPOST(mock.Ctx, rw, r)

			require.Equal(t, http.StatusOK, rw.Code)

			claims := mustGetTestOIDCIDTokenClaims(t, rw)

			if tc.expected.IsZero() {
				assert.NotContains(t, claims, oidc.ClaimAuthenticationTime)

				return
			}

			actual, ok := claims[oidc.ClaimAuthenticationTime].(float64)
			require.True(t, ok)

			assert.WithinDuration(t, tc.expected, time.Unix(int64(actual), 0), time.Second*10, strconv.FormatFloat(actual, 'f', 0, 64))
		})
	}
}

func setTestExternalIdentityReauthentication(t *testing.T, mock *mocks.MockAutheliaCtx, id string, authenticated time.Time) (publicID string) {
	t.Helper()

	mock.Ctx.SetUserValue("provider", "example")
	mock.Ctx.Request.SetRequestURI("/api/identity/example/callback?code=the-code&state=the-state&iss=https%3A%2F%2Fop.example.com")
	mock.Ctx.Request.SetHost("login.example.com:8080")

	strategy, err := mock.Ctx.GetSessionProvider()
	require.NoError(t, err)

	userSession := strategy.New(testUsername)

	userSession.SetOneFactorExternalIdentity(mock.Ctx.GetClock().Now(), authenticated, false)

	userSession.ExternalIdentity = &session.ExternalIdentityFlow{
		Provider: "example",
		Handle:   newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false),
		Expires:  mock.Ctx.GetClock().Now().Add(time.Minute * 3),
		Flow:     flowNameOpenIDConnect,
		FlowID:   id,
	}

	require.NoError(t, mock.Ctx.SaveSession(&userSession))

	return userSession.PublicID
}

func newTestExternalIdentityUpstream(t *testing.T, changes map[string]any) (key *rsa.PrivateKey, server *httptest.Server) {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	server = httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		claims := jwt.MapClaims{
			"iss": "https://op.example.com", "sub": "abc123", "aud": "client", "nonce": "the-nonce",
			"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
		}

		for name, value := range changes {
			if value != nil {
				claims[name] = value
			}
		}

		token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)

		token.Header["kid"] = "kid1"

		raw, err := token.SignedString(key)
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)

			return
		}

		rw.Header().Set("Content-Type", "application/json")

		_ = json.NewEncoder(rw).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "id_token": raw})
	}))

	t.Cleanup(server.Close)

	return key, server
}
