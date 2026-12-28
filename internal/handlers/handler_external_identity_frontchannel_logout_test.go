// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
)

func TestExternalIdentityFrontChannelLogoutGETShouldLogoutTheClientsOfAuthelia(t *testing.T) {
	mock := newTestOpenIDConnectCallbackMock(t)
	defer mock.Close()

	userSession, issuer := setupTestBackChannelLogout(t, mock, schema.IdentityProvidersOpenIDConnectClient{
		ID: "downstream", RedirectURIs: []string{"https://app.example.com/callback"}, FrontChannelLogoutURI: "https://app.example.com/logout?a=b", FrontChannelLogoutSessionRequired: true,
	})

	mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProviders(t)

	sid := uuid.Must(uuid.NewRandom()).String()

	setupTestBackChannelLogoutStore(mock, issuer, userSession.PublicID, testBackChannelLogoutParticipant{sid: sid, clientID: "downstream", subject: "subject"})

	record := model.NewExternalIdentitySession(model.ExternalIdentitySession{Protocol: "oauth2", ID: 7, SessionIssuer: issuer, PublicID: userSession.PublicID, Issuer: testExternalIdentityIssuer, Subject: "abc123", SessionID: "upstream-sid"})

	gomock.InOrder(
		mock.StorageMock.EXPECT().LoadExternalIdentitySessionsByLogout(mock.Ctx, gomock.Any()).DoAndReturn(func(_ context.Context, logout model.ExternalIdentityLogout) ([]model.ExternalIdentitySession, error) {
			assert.True(t, logout.Includes(record))
			assert.Empty(t, logout.SubjectSignature)

			return []model.ExternalIdentitySession{record}, nil
		}),
		mock.StorageMock.EXPECT().DeleteExternalIdentitySession(mock.Ctx, 7).Return(nil),
	)

	mock.Ctx.Request.Header.DelAllCookies()
	setTestFrontChannelLogoutRequest(mock, url.Values{"iss": {testExternalIdentityIssuer}, "sid": {"upstream-sid"}})
	mock.Ctx.Request.Header.Set("Sec-Fetch-Dest", "iframe")
	mock.Ctx.Request.Header.Set("Sec-Fetch-Site", "cross-site")

	ExternalIdentityFrontChannelLogoutGET(mock.Ctx)

	assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	strategy, err := mock.Ctx.GetSessionProvider()
	require.NoError(t, err)

	exists, err := strategy.Exists(mock.Ctx, userSession.PublicID)
	require.NoError(t, err)
	assert.False(t, exists)

	body := string(mock.Ctx.Response.Body())

	assert.Equal(t, 1, strings.Count(body, "<iframe "))
	assert.Contains(t, body, `<iframe src="https://app.example.com/logout?a=b&amp;`)
	assert.Contains(t, body, "sid="+sid)
	assert.NotContains(t, body, "upstream-sid")
	assert.Equal(t, middlewares.CSPNoneFramed+"; frame-src https://app.example.com", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderContentSecurityPolicy)))
}

func TestExternalIdentityFrontChannelLogoutGET(t *testing.T) {
	valid := url.Values{"iss": {testExternalIdentityIssuer}, "sid": {"upstream-sid"}}

	load := func(sessions []model.ExternalIdentitySession, err error) func(mock *mocks.MockAutheliaCtx) {
		return func(mock *mocks.MockAutheliaCtx) {
			mock.StorageMock.EXPECT().LoadExternalIdentitySessionsByLogout(mock.Ctx, gomock.Any()).Return(sessions, err)
		}
	}

	testCases := []struct {
		name        string
		parameters  url.Values
		destination string
		setup       func(mock *mocks.MockAutheliaCtx)
		expected    int
	}{
		{"ShouldNotRevealThatThereIsNoSession", valid, "iframe", load(nil, nil), fasthttp.StatusOK},
		{"ShouldPermitABrowserWithoutFetchMetadata", valid, "", load(nil, nil), fasthttp.StatusOK},
		{"ShouldReportAStorageFailure", valid, "iframe", load(nil, errors.New("connection refused")), fasthttp.StatusServiceUnavailable},
		{"ShouldRefuseANavigation", valid, "document", nil, fasthttp.StatusForbidden},
		{"ShouldRefuseAnImage", valid, "image", nil, fasthttp.StatusForbidden},
		{"ShouldRefuseNoParameters", url.Values{}, "iframe", nil, fasthttp.StatusBadRequest},
		{"ShouldRefuseOnlyTheIssuer", url.Values{"iss": {testExternalIdentityIssuer}}, "iframe", nil, fasthttp.StatusBadRequest},
		{"ShouldRefuseOnlyTheSession", url.Values{"sid": {"upstream-sid"}}, "iframe", nil, fasthttp.StatusBadRequest},
		{"ShouldRefuseAnEmptySession", url.Values{"iss": {testExternalIdentityIssuer}, "sid": {""}}, "iframe", nil, fasthttp.StatusBadRequest},
		{"ShouldRefuseARepeatedSession", url.Values{"iss": {testExternalIdentityIssuer}, "sid": {"a", "b"}}, "iframe", nil, fasthttp.StatusBadRequest},
		{"ShouldRefuseALongSession", url.Values{"iss": {testExternalIdentityIssuer}, "sid": {strings.Repeat("a", 2049)}}, "iframe", nil, fasthttp.StatusBadRequest},
		{"ShouldRefuseAnotherIssuer", url.Values{"iss": {"https://evil.example.org"}, "sid": {"upstream-sid"}}, "iframe", nil, fasthttp.StatusBadRequest},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)
			defer mock.Close()

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProviders(t)

			userSession, _ := mustSaveTestUserSession(t, mock, testUsername)

			if tc.setup != nil {
				tc.setup(mock)
			}

			setTestFrontChannelLogoutRequest(mock, tc.parameters)

			if tc.destination != "" {
				mock.Ctx.Request.Header.Set("Sec-Fetch-Dest", tc.destination)
			}

			ExternalIdentityFrontChannelLogoutGET(mock.Ctx)

			assert.Equal(t, tc.expected, mock.Ctx.Response.StatusCode())
			assert.NotContains(t, string(mock.Ctx.Response.Body()), "<iframe")

			strategy, err := mock.Ctx.GetSessionProvider()
			require.NoError(t, err)

			exists, err := strategy.Exists(mock.Ctx, userSession.PublicID)
			require.NoError(t, err)
			assert.True(t, exists)
		})
	}
}

func setTestFrontChannelLogoutRequest(mock *mocks.MockAutheliaCtx, parameters url.Values) {
	mock.Ctx.Request.Header.SetMethod(fasthttp.MethodGet)
	mock.Ctx.Request.SetRequestURI("/api/oidc/frontchannel-logout?" + parameters.Encode())
}
