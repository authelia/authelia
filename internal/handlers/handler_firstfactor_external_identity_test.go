// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"authelia.com/client/oauth2"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
)

func TestFirstFactorExternalIdentityProvidersGET(t *testing.T) {
	testCases := []struct {
		Name     string
		Setup    func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Expected string
	}{
		{
			Name: "ShouldListConfiguredProviders",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProviders(t)
			},
			Expected: `{"status":"OK","data":{"providers":[{"id":"example","type":"openid_connect","name":"Example"}]}}`,
		},
		{
			Name: "ShouldListTheLogoURIWhenConfigured",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Providers.ExternalIdentity = newTestExternalIdentityProviders(t, nil, "discord",
					schema.AuthenticationBackendIdentityProvidersClientOAuth2{Type: "discord", Name: "Discord", ClientID: "abc", ClientSecret: "secret", LogoURI: "https://cdn.example.com/discord.png"},
				)
			},
			Expected: `{"status":"OK","data":{"providers":[{"id":"discord","type":"discord","name":"Discord","logo_uri":"https://cdn.example.com/discord.png"}]}}`,
		},
		{
			Name:     "ShouldReturnEmptyListWhenNotConfigured",
			Setup:    nil,
			Expected: `{"status":"OK","data":{"providers":[]}}`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			FirstFactorExternalIdentityProvidersGET(mock.Ctx)

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Expected, string(mock.Ctx.Response.Body()))
		})
	}
}

func TestFirstFactorExternalIdentityPOST(t *testing.T) {
	testCases := []struct {
		Name     string
		Provider string
		Body     string
		Assert   func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name:     "ShouldStoreFlowStateAndReturnAuthorizationURL",
			Provider: "example",
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				body := struct {
					Data bodyPOSTExternalIdentityStartResponse `json:"data"`
				}{}

				require.NoError(t, json.Unmarshal(mock.Ctx.Response.Body(), &body))

				uri, err := url.Parse(body.Data.AuthorizationURL)
				require.NoError(t, err)

				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)
				require.NotNil(t, userSession.ExternalIdentity)

				var state oauth2.State

				_, err = state.UnmarshalMsg(userSession.ExternalIdentity.Handle)
				require.NoError(t, err)

				assert.Equal(t, "example", userSession.ExternalIdentity.Provider)
				assert.Equal(t, state.State, uri.Query().Get("state"))
				assert.Equal(t, state.Nonce, uri.Query().Get("nonce"))
				assert.Equal(t, "S256", uri.Query().Get("code_challenge_method"))
				assert.NotEmpty(t, state.CodeVerifier)
				assert.NotEqual(t, state.CodeVerifier, uri.Query().Get("code_challenge"))
				assert.False(t, userSession.ExternalIdentity.Expires.IsZero())
				assert.Equal(t, "fr-CA", userSession.ExternalIdentity.Language)
			},
		},
		{
			Name:     "ShouldDiscardALanguageWhichIsNotALanguageTag",
			Provider: "example",
			Body:     `{"targetURL":"https://app.example.com","requestMethod":"GET","keepMeLoggedIn":false,"language":"en\r\nX-Injected: true"}`,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)
				require.NotNil(t, userSession.ExternalIdentity)

				assert.Empty(t, userSession.ExternalIdentity.Language)
			},
		},
		{
			Name:     "ShouldStoreTheFlowParameters",
			Provider: "example",
			Body:     `{"targetURL":"","requestMethod":"","keepMeLoggedIn":false,"language":"en","flow":"openid_connect","flowID":"abc","subflow":"device_authorization","userCode":"ABCD-EFGH"}`,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)
				require.NotNil(t, userSession.ExternalIdentity)

				assert.Equal(t, "openid_connect", userSession.ExternalIdentity.Flow)
				assert.Equal(t, "abc", userSession.ExternalIdentity.FlowID)
				assert.Equal(t, "device_authorization", userSession.ExternalIdentity.SubFlow)
				assert.Equal(t, "ABCD-EFGH", userSession.ExternalIdentity.UserCode)
			},
		},
		{
			Name:     "ShouldRejectAnUnknownFlow",
			Provider: "example",
			Body:     `{"keepMeLoggedIn":false,"flow":"not-a-flow","flowID":"abc"}`,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, `{"status":"KO","code":"external_identity_login_failed","message":"Could not start the external login."}`, string(mock.Ctx.Response.Body()))

				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)
				assert.Nil(t, userSession.ExternalIdentity)
			},
		},
		{
			Name:     "ShouldRejectAnUnknownSubflow",
			Provider: "example",
			Body:     `{"keepMeLoggedIn":false,"flow":"openid_connect","subflow":"not-a-subflow"}`,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, `{"status":"KO","code":"external_identity_login_failed","message":"Could not start the external login."}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldRejectFlowParametersWithoutAFlow",
			Provider: "example",
			Body:     `{"keepMeLoggedIn":false,"flowID":"abc"}`,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, `{"status":"KO","code":"external_identity_login_failed","message":"Could not start the external login."}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldRejectAnOverlongUserCode",
			Provider: "example",
			Body:     `{"keepMeLoggedIn":false,"flow":"openid_connect","subflow":"device_authorization","userCode":"ABCDEFGHIJKLMNOPQRSTUVWXYZABCDEFGHIJ"}`,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, `{"status":"KO","code":"external_identity_login_failed","message":"Could not start the external login."}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldRejectAnOverlongTargetURL",
			Provider: "example",
			Body:     `{"keepMeLoggedIn":false,"targetURL":"https://app.example.com/` + strings.Repeat("a", 4096) + `","requestMethod":"GET"}`,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, `{"status":"KO","code":"external_identity_login_failed","message":"Could not start the external login."}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldRejectAnOverlongRequestMethod",
			Provider: "example",
			Body:     `{"keepMeLoggedIn":false,"targetURL":"https://app.example.com","requestMethod":"` + strings.Repeat("A", 33) + `"}`,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, `{"status":"KO","code":"external_identity_login_failed","message":"Could not start the external login."}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name:     "ShouldRejectUnknownProvider",
			Provider: "missing",
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, `{"status":"KO","code":"external_identity_login_failed","message":"Could not start the external login."}`, string(mock.Ctx.Response.Body()))

				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)
				assert.Nil(t, userSession.ExternalIdentity)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)

			defer mock.Close()

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProviders(t)
			mock.Ctx.SetUserValue("provider", tc.Provider)
			body := tc.Body

			if body == "" {
				body = `{"targetURL":"https://app.example.com","requestMethod":"GET","keepMeLoggedIn":false,"language":"fr-CA"}`
			}

			mock.Ctx.Request.SetBodyString(body)

			FirstFactorExternalIdentityPOST(mock.Ctx)

			assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestFirstFactorExternalIdentityPOSTShouldRequireANewAuthentication(t *testing.T) {
	const id = "0e1b7cbf-3a0c-4f0e-9d0a-2d1d3f6b1f4e"

	testCases := []struct {
		name     string
		flowID   string
		subflow  string
		form     string
		binding  string
		err      error
		load     bool
		expected string
	}{
		{name: "ShouldAskWithAMaximumAge", flowID: id, form: "client_id=a&max_age=300", load: true, expected: "login"},
		{name: "ShouldAskWithPromptLogin", flowID: id, form: "client_id=a&prompt=login", load: true, expected: "login"},
		{name: "ShouldNotAskWithoutEither", flowID: id, form: "client_id=a&prompt=consent", load: true},
		{name: "ShouldNotAskWhenOnlyTheTimeIsEssential", flowID: id, form: "client_id=a&claims=%7B%22id_token%22%3A%7B%22auth_time%22%3A%7B%22essential%22%3Atrue%7D%7D%7D", load: true},
		{name: "ShouldAskWhenTheRequestCanNotBeLoaded", flowID: id, err: errors.New("connection refused"), load: true, expected: "login"},
		{name: "ShouldAskWhenTheRequestIsOfAnotherBrowser", flowID: id, form: "client_id=a", binding: "other", load: true, expected: "login"},
		{name: "ShouldAskWhenTheFlowIDIsInvalid", flowID: "abc", expected: "login"},
		{name: "ShouldNotAskWithoutAFlowID"},
		{name: "ShouldNotAskForADevice", flowID: id, subflow: "device_authorization"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)

			defer mock.Close()

			if tc.binding == "" {
				tc.binding = mocks.UserAgentBindingDigest
			}

			if tc.load {
				consent := &model.OAuth2ConsentSession{Form: tc.form, Binding: tc.binding, RequestedAt: mock.Ctx.GetClock().Now()}

				if tc.err != nil {
					consent = nil
				}

				mock.StorageMock.EXPECT().LoadOAuth2ConsentSessionByChallengeID(mock.Ctx, uuid.MustParse(id)).Return(consent, tc.err)
			}

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProviders(t)
			mock.Ctx.SetUserValue("provider", "example")
			mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flow":"openid_connect","flowID":%q,"subflow":%q}`, tc.flowID, tc.subflow))

			FirstFactorExternalIdentityPOST(mock.Ctx)

			response := struct {
				Data bodyPOSTExternalIdentityStartResponse `json:"data"`
			}{}

			require.NoError(t, json.Unmarshal(mock.Ctx.Response.Body(), &response))

			uri, err := url.Parse(response.Data.AuthorizationURL)
			require.NoError(t, err)

			assert.Equal(t, "client", uri.Query().Get("client_id"))
			assert.Equal(t, tc.expected, uri.Query().Get("prompt"))
		})
	}
}

//nolint:gosec // Test Credentials.
func newTestRelyingPartyProviders(t *testing.T) *identity.Providers {
	return newTestExternalIdentityProviders(t, nil, "example", schema.AuthenticationBackendIdentityProvidersClientOAuth2{
		Name: "Example", Issuer: "https://op.example.com",
		ClientID: "client", ClientSecret: "secret",
		Scopes:                   []string{"openid", "email"},
		TokenEndpointAuthMethod:  "client_secret_basic",
		IDTokenSignedResponseAlg: "RS256",
		PKCE:                     schema.AuthenticationBackendIdentityProvidersClientOAuth2PKCE{ChallengeMethod: "S256"},
		Discovery:                schema.AuthenticationBackendIdentityProvidersClientOAuth2Discovery{Disable: true},
		AllowUndeclaredPKCE:      true,
		Endpoints: schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{
			Authorization: "https://op.example.com/authorize",
			Token:         "https://op.example.com/token",
			JSONWebKeys:   "https://op.example.com/jwks.json",
		},
	})
}
