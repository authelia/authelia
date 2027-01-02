// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
)

func TestLogoutPOSTExternalIdentityEndSession(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	const portal = "https://login.example.com:8080/"

	record := func(changes func(record *model.ExternalIdentitySession)) *model.ExternalIdentitySession {
		record := &model.ExternalIdentitySession{Provider: "example", Issuer: "https://op.example.com", ClientID: "client", IDToken: []byte("the.id.token")}

		if changes != nil {
			changes(record)
		}

		return record
	}

	testCases := []struct {
		name string
		body string

		disabled bool
		record   *model.ExternalIdentitySession
		loadErr  error
		saveErr  error

		expected string
	}{
		{name: "ShouldReturnToThePortal", body: `{}`, record: record(nil), expected: portal},
		{name: "ShouldOmitTheIDTokenWhenItWasNotRecorded", body: `{}`, record: record(func(r *model.ExternalIdentitySession) { r.IDToken = nil }), expected: portal},
		{name: "ShouldReturnToTheTarget", body: `{"targetURL":"https://www.example.com/a?b=c"}`, record: record(nil), expected: "https://www.example.com/a?b=c"},
		{name: "ShouldNotReturnToAnUnsafeTarget", body: `{"targetURL":"https://www.notexample.com"}`, record: record(nil), expected: portal},
		{name: "ShouldReturnToTheSignInForTheURLWhichIsRestored", body: `{"restoreURL":"https://www.example.com/a"}`, record: record(nil), expected: portal + "?rd=https%3A%2F%2Fwww.example.com%2Fa"},
		{name: "ShouldNotRestoreAnUnsafeURL", body: `{"restoreURL":"https://www.notexample.com"}`, record: record(nil), expected: portal},
		{name: "ShouldStillSignOutOfTheProviderWhenTheTargetIsNotSaved", body: `{}`, record: record(nil), saveErr: errors.New("bad conn"), expected: portal},
		{name: "ShouldNotSignOutOfTheProviderWithoutTheEndpoint", body: `{}`, disabled: true},
		{name: "ShouldNotSignOutOfTheProviderWhenSignedInWithAPassword", body: `{}`},
		{name: "ShouldNotSignOutOfTheProviderWhenTheRecordFailsToLoad", body: `{}`, loadErr: errors.New("bad conn")},
		{name: "ShouldNotSignOutOfAProviderWhichWasRemoved", body: `{}`, record: record(func(r *model.ExternalIdentitySession) { r.Provider = "removed" })},
		{name: "ShouldNotSendTheIDTokenToAnotherIssuer", body: `{}`, record: record(func(r *model.ExternalIdentitySession) { r.Issuer = "https://other.example.com" })},
		{name: "ShouldNotSendTheIDTokenOfAnotherClient", body: `{}`, record: record(func(r *model.ExternalIdentitySession) { r.ClientID = "other" })},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)

			defer mock.Close()

			config := newTestRelyingPartyProviderConfig("https://op.example.com/token", "", key, false)

			if !tc.disabled {
				config.Endpoints.EndSession = "https://op.example.com/logout?tenant=1"
			}

			mock.Ctx.Providers.ExternalIdentity = newTestExternalIdentityProviders(t, nil, "example", config)
			mock.Ctx.Request.SetHost("login.example.com:8080")

			us, issuer := mustSaveTestUserSession(t, mock, testUsername)

			if !tc.disabled {
				mock.StorageMock.EXPECT().LoadExternalIdentitySession(mock.Ctx, issuer, us.PublicID).Return(tc.record, tc.loadErr)
			}

			var saved model.ExternalIdentityEndSession

			if tc.expected != "" {
				mock.StorageMock.EXPECT().SaveExternalIdentityEndSession(mock.Ctx, gomock.Any()).DoAndReturn(func(_ any, session model.ExternalIdentityEndSession) error {
					saved = session

					return tc.saveErr
				})
			}

			mock.Ctx.Request.SetBodyString(tc.body)

			testLogoutPOST(mock)

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

			response := struct {
				Data bodyLogoutResponse `json:"data"`
			}{}

			require.NoError(t, json.Unmarshal(mock.Ctx.Response.Body(), &response))

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)
			assert.Empty(t, userSession.Username, "the user must be signed out of Authelia whatever happens with the provider")

			sent := testLogEntry(mock, testLogExternalIdentitySent)

			if tc.expected == "" {
				assert.Empty(t, response.Data.RedirectURL)
				assert.Nil(t, sent, "a user who isn't sent to the provider must not be logged as if they were")
				assert.Empty(t, response.Data.ProviderName)

				return
			}

			assert.Equal(t, "Example", response.Data.ProviderName)

			uri, err := url.Parse(response.Data.RedirectURL)
			require.NoError(t, err)

			query := uri.Query()

			assert.Equal(t, "https://op.example.com/logout", uri.Scheme+"://"+uri.Host+uri.Path)
			assert.Equal(t, "1", query.Get("tenant"))
			assert.Equal(t, "client", query.Get("client_id"))
			assert.Equal(t, len(tc.record.IDToken) != 0, query.Has("id_token_hint"))
			assert.Equal(t, string(tc.record.IDToken), query.Get("id_token_hint"))
			assert.Equal(t, "https://login.example.com:8080/api/oidc/post-logout", query.Get("post_logout_redirect_uri"))
			assert.Equal(t, model.NewExternalIdentityEndSessionSignature(query.Get("state")), saved.StateSignature)
			assert.Equal(t, tc.expected, saved.TargetURL)
			assert.True(t, saved.ExpiresAt.After(saved.CreatedAt))

			require.NotNil(t, sent)
			assert.Equal(t, logrus.InfoLevel, sent.Level)
			assert.Equal(t, testUsername, sent.Data[logging.FieldUsername])
			assert.Equal(t, "example", sent.Data[logging.FieldProvider])
			assert.Equal(t, saved.StateSignature, sent.Data[logging.FieldSignature])

			for _, entry := range mock.Hook.AllEntries() {
				line, err := entry.String()
				require.NoError(t, err)

				assert.NotContains(t, line, "the.id.token")
				assert.NotContains(t, line, query.Get("state"))
			}
		})
	}
}

func TestLogoutPOSTShouldNotSignOutOfTheProviderWhenSwitchingUser(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	config := newTestRelyingPartyProviderConfig("https://op.example.com/token", "", key, false)
	config.Endpoints.EndSession = "https://op.example.com/logout"

	mock.Ctx.Providers.ExternalIdentity = newTestExternalIdentityProviders(t, nil, "example", config)

	mustSaveTestUserSession(t, mock, testUsername)

	mock.Ctx.Request.SetBodyString(`{"flowID":"not-a-uuid"}`)

	testLogoutPOST(mock)

	assert.Equal(t, `{"status":"OK","data":{"safeTargetURL":false}}`, string(mock.Ctx.Response.Body()))
}

func TestLogoutGETShouldNameTheProvider(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	const (
		named = `{"status":"OK","data":{"pending":false,"providerName":"Example"}}`
		none  = `{"status":"OK","data":{"pending":false}}`
	)

	testCases := []struct {
		name      string
		anonymous bool

		// disabled is true when the provider has no end session endpoint configured.
		disabled bool
		record   *model.ExternalIdentitySession
		err      error
		logout   *model.OAuth2SessionLogout
		expected string
	}{
		{name: "ShouldNameTheProviderOfTheSession", record: &model.ExternalIdentitySession{Provider: "example", Issuer: "https://op.example.com", ClientID: "client"}, expected: named},
		{
			name:     "ShouldNameTheProviderWhenALogoutIsPending",
			record:   &model.ExternalIdentitySession{Provider: "example", Issuer: "https://op.example.com", ClientID: "client"},
			logout:   &model.OAuth2SessionLogout{},
			expected: `{"status":"OK","data":{"pending":true,"providerName":"Example"}}`,
		},
		{
			name:     "ShouldNameTheProviderWhenThePendingLogoutIsForAnotherUser",
			record:   &model.ExternalIdentitySession{Provider: "example", Issuer: "https://op.example.com", ClientID: "client"},
			logout:   &model.OAuth2SessionLogout{ClientID: testOIDCEndSessionClientID, Subject: "0b1d2c3e-4f5a-4b6c-8d7e-9f0a1b2c3d4e"},
			expected: `{"status":"OK","data":{"pending":false,"mismatch":true,"providerName":"Example"}}`,
		},
		{name: "ShouldNotNameAProviderWithoutTheEndpoint", disabled: true, expected: none},
		{name: "ShouldNotNameAProviderWhenSignedInWithAPassword", expected: none},
		{name: "ShouldNotNameAProviderWhenSignedOut", anonymous: true, expected: none},
		{name: "ShouldNotNameAProviderWhichWasRemoved", record: &model.ExternalIdentitySession{Provider: "removed", Issuer: "https://op.example.com", ClientID: "client"}, expected: none},
		{name: "ShouldNotNameAProviderWithAnotherIssuer", record: &model.ExternalIdentitySession{Provider: "example", Issuer: "https://other.example.com", ClientID: "client"}, expected: none},
		{name: "ShouldStillReportTheLogoutWhenTheRecordFailsToLoad", err: errors.New("bad conn"), expected: none},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			setupTestOIDCProvider(t, mock, newTestOIDCEndSessionConfig(t))

			mock.StorageMock.EXPECT().LoadUserOpaqueIdentifier(gomock.Any(), gomock.Any()).AnyTimes().Return(&model.UserOpaqueIdentifier{Username: "harry"}, nil)

			config := newTestRelyingPartyProviderConfig("https://op.example.com/token", "", key, false)

			if !tc.disabled {
				config.Endpoints.EndSession = "https://op.example.com/logout"
			}

			mock.Ctx.Providers.ExternalIdentity = newTestExternalIdentityProviders(t, nil, "example", config)

			if !tc.anonymous {
				us, issuer := mustSaveTestUserSession(t, mock, testUsername)

				if !tc.disabled {
					mock.StorageMock.EXPECT().LoadExternalIdentitySession(mock.Ctx, issuer, us.PublicID).Return(tc.record, tc.err)
				}
			}

			if tc.logout != nil {
				tc.logout.FlowID = uuid.MustParse(testLogoutFlowID)
				tc.logout.ExpiresAt = mock.Ctx.GetClock().Now().Add(time.Minute)

				mock.StorageMock.EXPECT().LoadOAuth2SessionLogout(gomock.Any(), tc.logout.FlowID).Return(tc.logout, nil)
				mock.Ctx.Request.URI().QueryArgs().Set(queryArgFlowID, testLogoutFlowID)
			}

			LogoutGET(mock.Ctx)

			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Body()))
		})
	}
}

func TestExternalIdentityPostLogoutGET(t *testing.T) {
	const (
		portal = "https://login.example.com:8080/"
		target = "https://app.example.com/bye?state=a%2Fb"
	)

	testCases := []struct {
		name     string
		query    string
		found    bool
		lifespan time.Duration
		err      error
		expected string
		level    logrus.Level
		message  string
	}{
		{"ShouldReturnToTheTarget", "?state=the-state", true, time.Minute, nil, target, logrus.InfoLevel, testLogExternalIdentityReturned},
		{"ShouldReturnToThePortalWhenExpired", "?state=the-state", true, 0, nil, portal, logrus.InfoLevel, testLogExternalIdentityReturnedExpired},
		{"ShouldReturnToThePortalForAnUnknownState", "?state=the-state", false, 0, nil, portal, logrus.DebugLevel, testLogExternalIdentityReturnedUnknown},
		{"ShouldReturnToThePortalWhenTheStorageFails", "?state=the-state", false, 0, errors.New("bad conn"), portal, logrus.ErrorLevel, "Error occurred loading the logout request the external provider returned the user from"},
		{"ShouldReturnToThePortalWithoutAState", "", false, 0, nil, portal, logrus.DebugLevel, testLogExternalIdentityReturnedNoState},
		{"ShouldReturnToThePortalWithAnEmptyState", "?state=", false, 0, nil, portal, logrus.DebugLevel, testLogExternalIdentityReturnedNoState},
		{"ShouldReturnToThePortalWithARepeatedState", "?state=the-state&state=other", false, 0, nil, portal, logrus.DebugLevel, testLogExternalIdentityReturnedNoState},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.SetLogLevel(logrus.DebugLevel)

			mock.Ctx.Request.SetRequestURI("/api/oidc/post-logout" + tc.query)
			mock.Ctx.Request.SetHost("login.example.com:8080")

			if tc.query == "?state=the-state" {
				var record *model.ExternalIdentityEndSession

				if tc.found {
					now := mock.Ctx.GetClock().Now()

					record = new(model.NewExternalIdentityEndSession("the-state", target, now, now.Add(tc.lifespan)))
				}

				mock.StorageMock.EXPECT().ConsumeExternalIdentityEndSession(mock.Ctx, model.NewExternalIdentityEndSessionSignature("the-state")).Return(record, tc.err)
			}

			ExternalIdentityPostLogoutGET(mock.Ctx)

			assert.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

			entry := testLogEntry(mock, tc.message)

			require.NotNil(t, entry)
			assert.Equal(t, tc.level, entry.Level)

			if tc.query == "?state=the-state" {
				assert.Equal(t, model.NewExternalIdentityEndSessionSignature("the-state"), entry.Data[logging.FieldSignature])
			}
		})
	}
}

func TestExternalIdentityPostLogoutGETShouldNotChangeTheTarget(t *testing.T) {
	testCases := []struct {
		name   string
		target string
	}{
		{"ShouldRetainAPrivateUseScheme", "com.example.app:/logged-out?state=abc"},
		{"ShouldRetainAPrivateUseSchemeWithAnAuthority", "myapp://logged-out?state=abc"},
		{"ShouldRetainRepeatedSlashes", "https://app.example.com/a//b?state=abc"},
		{"ShouldRetainEncodedCharacters", "https://app.example.com/a%2Fb/%7Ec?state=abc"},
		{"ShouldRetainDotSegments", "https://app.example.com/a/../b?state=abc"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Request.SetRequestURI("/api/oidc/post-logout?state=the-state")
			mock.Ctx.Request.SetHost("login.example.com:8080")

			now := mock.Ctx.GetClock().Now()
			record := model.NewExternalIdentityEndSession("the-state", tc.target, now, now.Add(time.Minute))

			mock.StorageMock.EXPECT().ConsumeExternalIdentityEndSession(mock.Ctx, record.StateSignature).Return(&record, nil)

			ExternalIdentityPostLogoutGET(mock.Ctx)

			assert.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.target, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
		})
	}
}

func testLogEntry(mock *mocks.MockAutheliaCtx, message string) *logrus.Entry {
	for _, entry := range mock.Hook.AllEntries() {
		if entry.Message == message {
			return entry
		}
	}

	return nil
}
