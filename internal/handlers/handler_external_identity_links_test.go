// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/storage"
)

func TestUserExternalIdentityLinksGET(t *testing.T) {
	testCases := []struct {
		Name    string
		Pending *session.ExternalIdentityPending
		Setup   func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert  func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldReturnLinksWithoutPending",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinksByUsername(mock.Ctx, "john").
					Return([]model.ExternalIdentityLink{{ID: 1, Provider: "example", Issuer: "https://op.example.com", Subject: "abc123", Username: "john", RemoteUsername: sql.NullString{String: "john", Valid: true}, SignatureValid: true}}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Contains(t, string(mock.Ctx.Response.Body()), `"subject":"abc123"`)
				assert.Contains(t, string(mock.Ctx.Response.Body()), `"provider":"example","provider_name":"Example"`)
				assert.NotContains(t, string(mock.Ctx.Response.Body()), `"pending"`)
				assert.NotContains(t, string(mock.Ctx.Response.Body()), `"username":`)
			},
		},
		{
			Name: "ShouldFallBackToTheProviderIDWhenTheProviderIsNoLongerConfigured",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinksByUsername(mock.Ctx, "john").
					Return([]model.ExternalIdentityLink{{ID: 1, Provider: "removed", Issuer: "https://op.example.com", Subject: "abc123", Username: "john", SignatureValid: true}}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Contains(t, string(mock.Ctx.Response.Body()), `"provider":"removed","provider_name":"removed"`)
			},
		},
		{
			Name: "ShouldListLinksWithAnInvalidSignatureWithoutTheirValues",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinksByUsername(mock.Ctx, "john").
					Return([]model.ExternalIdentityLink{
						{ID: 1, Provider: "example", Issuer: "https://op.example.com", Subject: "abc123", Username: "john", SignatureValid: true},
						{ID: 2, Provider: "other", Issuer: "https://evil.example.com", Subject: "planted", Username: "john", RemoteUsername: sql.NullString{String: "attacker", Valid: true}, SignatureValid: false},
					}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				body := string(mock.Ctx.Response.Body())

				assert.Contains(t, body, `"subject":"abc123"`)
				assert.Contains(t, body, `"id":2,`)
				assert.Contains(t, body, `"provider":"other","provider_name":"other","issuer":"","subject":"","invalid":true`)
				assert.NotContains(t, body, "evil.example.com")
				assert.NotContains(t, body, "planted")
				assert.NotContains(t, body, "attacker")
				assert.Equal(t, 1, strings.Count(body, `"invalid":true`))
			},
		},
		{
			Name:    "ShouldIncludeUnexpiredPending",
			Pending: &session.ExternalIdentityPending{Provider: "example", Issuer: "https://op.example.com", Subject: "xyz789", RemoteUsername: "jane"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinksByUsername(mock.Ctx, "john").
					Return(nil, storage.ErrNoExternalIdentityLink)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Contains(t, string(mock.Ctx.Response.Body()), `"subject":"xyz789"`)
				assert.Contains(t, string(mock.Ctx.Response.Body()), `"provider_name":"Example"`)
			},
		},
		{
			Name:    "ShouldOmitExpiredPending",
			Pending: &session.ExternalIdentityPending{Provider: "example", Issuer: "https://op.example.com", Subject: "xyz789", Expires: time.Unix(1, 0)},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinksByUsername(mock.Ctx, "john").
					Return(nil, storage.ErrNoExternalIdentityLink)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.NotContains(t, string(mock.Ctx.Response.Body()), `xyz789`)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProviders(t)

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = "john"
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true

			if tc.Pending != nil {
				if tc.Pending.Expires.IsZero() {
					tc.Pending.Expires = mock.Ctx.Providers.Clock.Now().Add(time.Minute * 15)
				}

				userSession.ExternalIdentityPending = tc.Pending
			}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			UserExternalIdentityLinksGET(mock.Ctx)

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestUserExternalIdentityLinkPUT(t *testing.T) {
	testCases := []struct {
		Name     string
		Pending  *session.ExternalIdentityPending
		Setup    func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Expected string
		Assert   func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name:    "ShouldSaveTheLinkAndClearPending",
			Pending: &session.ExternalIdentityPending{Provider: "example", Type: "openid_connect", Issuer: "https://op.example.com", Subject: "xyz789", RemoteUsername: "jane", Email: "jane@op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					SaveExternalIdentityLink(mock.Ctx, gomock.Any()).
					DoAndReturn(func(_ context.Context, link model.ExternalIdentityLink) error {
						assert.Equal(t, "openid_connect", link.Type)
						assert.Equal(t, sql.NullString{String: "jane", Valid: true}, link.RemoteUsername)
						assert.Equal(t, sql.NullString{String: "jane@op.example.com", Valid: true}, link.Email)

						return nil
					})
			},
			Expected: `{"status":"OK"}`,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Nil(t, userSession.ExternalIdentityPending)
			},
		},
		{
			Name:     "ShouldRejectWhenNothingPending",
			Pending:  nil,
			Setup:    nil,
			Expected: `{"status":"KO","code":"external_identity_link_none_pending","message":"There is no external account awaiting a decision."}`,
			Assert:   nil,
		},
		{
			Name:     "ShouldRejectExpiredPending",
			Pending:  &session.ExternalIdentityPending{Provider: "example", Issuer: "https://op.example.com", Subject: "xyz789", Expires: time.Unix(1, 0)},
			Setup:    nil,
			Expected: `{"status":"KO","code":"external_identity_link_none_pending","message":"There is no external account awaiting a decision."}`,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Nil(t, userSession.ExternalIdentityPending)
			},
		},
		{
			Name:    "ShouldReportConflict",
			Pending: &session.ExternalIdentityPending{Provider: "example", Issuer: "https://op.example.com", Subject: "xyz789"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					SaveExternalIdentityLink(mock.Ctx, gomock.Any()).
					Return(errors.New("error inserting OpenID Connect 1.0 link for user 'john': UNIQUE constraint failed: user_external_identity_links.issuer, user_external_identity_links.subject"))
			},
			Expected: `{"status":"KO","code":"external_identity_link_conflict","message":"That external account is already linked."}`,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.NotNil(t, userSession.ExternalIdentityPending)
			},
		},
		{
			Name:    "ShouldReportFailureOnOtherStorageError",
			Pending: &session.ExternalIdentityPending{Provider: "example", Issuer: "https://op.example.com", Subject: "xyz789"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					SaveExternalIdentityLink(mock.Ctx, gomock.Any()).
					Return(errors.New("error inserting OpenID Connect 1.0 link for user 'john': disk I/O error"))
			},
			Expected: `{"status":"KO","code":"external_identity_link_failed","message":"Unable to link the external account."}`,
			Assert:   nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProviders(t)

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = "john"
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true

			if tc.Pending != nil {
				if tc.Pending.Expires.IsZero() {
					tc.Pending.Expires = mock.Ctx.Providers.Clock.Now().Add(time.Minute * 15)
				}

				userSession.ExternalIdentityPending = tc.Pending
			}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			UserExternalIdentityLinkPUT(mock.Ctx)

			assert.Equal(t, tc.Expected, string(mock.Ctx.Response.Body()))

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestUserExternalIdentityLinkPUTRequiresElevatedSession(t *testing.T) {
	testCases := []struct {
		Name     string
		Elevated bool
		Setup    func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Expected int
		Assert   func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name:     "ShouldRejectAuthenticatedNonElevatedSession",
			Elevated: false,
			Setup:    nil,
			Expected: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Contains(t, string(mock.Ctx.Response.Body()), `"elevation":true`)

				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.NotNil(t, userSession.ExternalIdentityPending)
			},
		},
		{
			Name:     "ShouldAllowElevatedSession",
			Elevated: true,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					SaveExternalIdentityLink(mock.Ctx, gomock.Any()).
					Return(nil)
			},
			Expected: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Providers.Clock = &mock.Clock
			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProviders(t)
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedFor, "127.0.0.1")

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = "john"
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true
			userSession.ExternalIdentityPending = &session.ExternalIdentityPending{
				Provider: "example",
				Issuer:   "https://op.example.com",
				Subject:  "xyz789",
				Expires:  mock.Ctx.Providers.Clock.Now().Add(time.Minute * 15),
			}

			if tc.Elevated {
				userSession.Elevations.User = &session.Elevation{
					ID:       1,
					Expires:  mock.Ctx.Providers.Clock.Now().Add(time.Minute),
					RemoteIP: net.ParseIP("127.0.0.1"),
				}
			}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			handler := middlewares.RequireElevated(UserExternalIdentityLinkPUT)

			handler(mock.Ctx)

			assert.Equal(t, tc.Expected, mock.Ctx.Response.StatusCode())

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestUserExternalIdentityLinkPendingDELETE(t *testing.T) {
	testCases := []struct {
		Name    string
		Pending *session.ExternalIdentityPending
	}{
		{
			Name:    "ShouldClearThePendingProposal",
			Pending: &session.ExternalIdentityPending{Provider: "example", Issuer: "https://op.example.com", Subject: "xyz789"},
		},
		{
			Name:    "ShouldSucceedWhenNothingPending",
			Pending: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = "john"
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true

			if tc.Pending != nil {
				tc.Pending.Expires = mock.Ctx.Providers.Clock.Now().Add(time.Minute * 15)
				userSession.ExternalIdentityPending = tc.Pending
			}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			UserExternalIdentityLinkPendingDELETE(mock.Ctx)

			assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))

			userSession, err = mock.Ctx.GetSession()
			require.NoError(t, err)

			assert.Nil(t, userSession.ExternalIdentityPending)
		})
	}
}

func TestUserExternalIdentityLinkDELETE(t *testing.T) {
	testCases := []struct {
		Name     string
		ID       string
		Setup    func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Expected string
	}{
		{
			Name: "ShouldDeleteScopedToTheUser",
			ID:   "1",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadExternalIdentityLinksByUsername(mock.Ctx, "john").Return(nil, storage.ErrNoExternalIdentityLink)
				mock.StorageMock.EXPECT().
					DeleteExternalIdentityLink(mock.Ctx, "john", 1).
					Return(nil)
			},
			Expected: `{"status":"OK"}`,
		},
		{
			Name: "ShouldNotDeleteWhenTheLinkCanNotBeLoaded",
			ID:   "1",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadExternalIdentityLinksByUsername(mock.Ctx, "john").Return(nil, errors.New("connection refused"))
			},
			Expected: `{"status":"KO","code":"external_identity_unlink_failed","message":"Unable to remove the external account link."}`,
		},
		{
			Name:     "ShouldRejectNonNumericID",
			ID:       "abc",
			Setup:    nil,
			Expected: `{"status":"KO","code":"external_identity_unlink_failed","message":"Unable to remove the external account link."}`,
		},
		{
			Name: "ShouldRejectWhenLinkBelongsToAnotherUser",
			ID:   "2",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadExternalIdentityLinksByUsername(mock.Ctx, "john").Return(nil, storage.ErrNoExternalIdentityLink)
				mock.StorageMock.EXPECT().
					DeleteExternalIdentityLink(mock.Ctx, "john", 2).
					Return(storage.ErrNoExternalIdentityLink)
			},
			Expected: `{"status":"KO","code":"external_identity_unlink_failed","message":"Unable to remove the external account link."}`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = "john"
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			mock.Ctx.SetUserValue("linkID", tc.ID)

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			UserExternalIdentityLinkDELETE(mock.Ctx)

			assert.Equal(t, tc.Expected, string(mock.Ctx.Response.Body()))
		})
	}
}

func TestUserExternalIdentityLinkDELETERequiresElevatedSession(t *testing.T) {
	testCases := []struct {
		Name     string
		Elevated bool
		Setup    func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Expected int
		Assert   func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name:     "ShouldRejectAuthenticatedNonElevatedSession",
			Elevated: false,
			Setup:    nil,
			Expected: fasthttp.StatusForbidden,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Contains(t, string(mock.Ctx.Response.Body()), `"elevation":true`)
			},
		},
		{
			Name:     "ShouldAllowElevatedSession",
			Elevated: true,
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadExternalIdentityLinksByUsername(mock.Ctx, "john").Return(nil, storage.ErrNoExternalIdentityLink)
				mock.StorageMock.EXPECT().
					DeleteExternalIdentityLink(mock.Ctx, "john", 1).
					Return(nil)
			},
			Expected: fasthttp.StatusOK,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Providers.Clock = &mock.Clock
			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedFor, "127.0.0.1")

			mock.Ctx.SetUserValue("linkID", "1")

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.Username = "john"
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true

			if tc.Elevated {
				userSession.Elevations.User = &session.Elevation{
					ID:       1,
					Expires:  mock.Ctx.Providers.Clock.Now().Add(time.Minute),
					RemoteIP: net.ParseIP("127.0.0.1"),
				}
			}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			handler := middlewares.RequireElevated(UserExternalIdentityLinkDELETE)

			handler(mock.Ctx)

			assert.Equal(t, tc.Expected, mock.Ctx.Response.StatusCode())

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestUserExternalIdentityLinkDELETEShouldEndTheSessions(t *testing.T) {
	const (
		issuer     = "https://discord.com"
		subject    = "80351110224678912"
		incomplete = `{"status":"OK","code":"user_sessions_logout_incomplete","message":"Some sessions could not be signed out."}`
	)

	refused := errors.New("connection refused")

	testCases := []struct {
		name          string
		invalid       bool
		save          error
		load          error
		remove        error
		expectedCode  int
		expectedBody  string
		expectedEnded bool
	}{
		{name: "ShouldEndTheOtherSessions", expectedCode: fasthttp.StatusOK, expectedBody: `{"status":"OK"}`, expectedEnded: true},
		{name: "ShouldEndTheOtherSessionsWhenTheLogoutCanNotBeRecorded", save: refused, expectedCode: fasthttp.StatusMultiStatus, expectedBody: incomplete, expectedEnded: true},
		{name: "ShouldWarnWhenTheSessionsCanNotBeLoaded", load: refused, expectedCode: fasthttp.StatusMultiStatus, expectedBody: incomplete},
		{name: "ShouldWarnWhenTheRecordCanNotBeDeleted", remove: refused, expectedCode: fasthttp.StatusMultiStatus, expectedBody: incomplete, expectedEnded: true},
		{name: "ShouldNotTrustALinkWithAnInvalidSignature", invalid: true, expectedCode: fasthttp.StatusMultiStatus, expectedBody: incomplete},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			strategy, err := mock.Ctx.GetSessionProvider()
			require.NoError(t, err)

			create := func() (publicID string) {
				mock.Ctx.Request.Header.DelAllCookies()
				mock.Ctx.Response.Header.DelAllCookies()

				userSession := strategy.New("john")
				userSession.AuthenticationMethodRefs.FederatedIdentity = true

				require.NoError(t, strategy.Save(mock.Ctx, &userSession))
				require.NotEmpty(t, userSession.PublicID)

				return userSession.PublicID
			}

			stolen, password, current := create(), create(), create()

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)
			require.Equal(t, current, userSession.PublicID)

			record := func(id int, publicID string) model.ExternalIdentitySession {
				return model.NewExternalIdentitySession(model.ExternalIdentitySession{Protocol: "oauth2", ID: id, SessionIssuer: strategy.GetIssuer(), PublicID: publicID, Provider: "discord", Issuer: issuer, Subject: subject})
			}

			calls := []any{
				mock.StorageMock.EXPECT().LoadExternalIdentityLinksByUsername(mock.Ctx, "john").Return([]model.ExternalIdentityLink{
					{ID: 1, Provider: "github", Issuer: "https://github.com", Subject: "1", Username: "john", SignatureValid: true},
					{ID: 2, Protocol: "oauth2", Provider: "discord", Issuer: issuer, Subject: subject, Username: "john", SignatureValid: !tc.invalid},
				}, nil),
				mock.StorageMock.EXPECT().DeleteExternalIdentityLink(mock.Ctx, "john", 2).Return(nil),
			}

			if !tc.invalid {
				calls = append(calls,
					mock.StorageMock.EXPECT().SaveExternalIdentityLogout(mock.Ctx, gomock.Any()).DoAndReturn(func(_ context.Context, logout model.ExternalIdentityLogout) error {
						now := mock.Ctx.GetClock().Now()

						assert.True(t, logout.IncludesSignIn(record(0, "other"), now.Add(-time.Minute), now), "a sign in which is in progress must be refused")
						assert.False(t, logout.IncludesSignIn(record(0, "other"), now.Add(time.Minute), now.Add(time.Minute)), "the user must be able to link the account again and use it")

						return tc.save
					}),
					mock.StorageMock.EXPECT().LoadExternalIdentitySessionsByLogout(mock.Ctx, gomock.Any()).
						Return([]model.ExternalIdentitySession{record(5, current), record(6, stolen)}, tc.load),
				)
			}

			if tc.expectedEnded {
				calls = append(calls, mock.StorageMock.EXPECT().DeleteExternalIdentitySession(mock.Ctx, 6).Return(tc.remove))
			}

			gomock.InOrder(calls...)

			mock.Ctx.SetUserValue("linkID", "2")

			UserExternalIdentityLinkDELETE(mock.Ctx)

			assert.Equal(t, tc.expectedCode, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expectedBody, string(mock.Ctx.Response.Body()))

			for publicID, expected := range map[string]bool{stolen: !tc.expectedEnded, password: true, current: true} {
				exists, err := strategy.Exists(mock.Ctx, publicID)
				require.NoError(t, err)
				assert.Equal(t, expected, exists)
			}
		})
	}
}
