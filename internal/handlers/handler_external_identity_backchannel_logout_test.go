// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestFirstFactorExternalIdentityCallbackGETShouldRecordTheSession(t *testing.T) {
	testCases := []struct {
		name     string
		save     error
		load     error
		logouts  func(now time.Time) []model.ExternalIdentityLogout
		expected bool
	}{
		{"ShouldRecord", nil, nil, nil, true},
		{"ShouldIgnoreALogoutBeforeTheSignInStarted", nil, nil, func(now time.Time) []model.ExternalIdentityLogout {
			return []model.ExternalIdentityLogout{model.NewExternalIdentityLogout("oauth2", testExternalIdentityIssuer, "abc123", "", now.Add(-time.Minute), lifespanExternalIdentityLogout)}
		}, true},
		{"ShouldEndTheSessionWhenLoggedOutDuringTheSignIn", nil, nil, func(now time.Time) []model.ExternalIdentityLogout {
			return []model.ExternalIdentityLogout{model.NewExternalIdentityLogout("oauth2", testExternalIdentityIssuer, "abc123", "", now, lifespanExternalIdentityLogout)}
		}, false},
		{"ShouldEndTheSessionWhenItCanNotBeRecorded", errors.New("connection refused"), nil, nil, false},
		{"ShouldEndTheSessionWhenTheLogoutsCanNotBeLoaded", nil, errors.New("connection refused"), nil, false},
	}

	key, server, _ := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)
			defer mock.Close()

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(t, server, "/token", key, false)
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

			_, _, err = jwt.NewParser().ParseUnverified(string(record.IDToken), jwt.MapClaims{})
			assert.NoError(t, err)

			if !tc.expected {
				assert.Equal(t, "https://login.example.com:8080/?external_identity_error=true", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
			}
		})
	}
}
