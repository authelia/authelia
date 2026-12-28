// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"net/url"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"authelia.com/client/oauth2"

	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/storage"
)

func TestFirstFactorExternalIdentityCallbackResponseModes(t *testing.T) {
	key, server, _ := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	testCases := []struct {
		Name     string
		Mode     string
		Method   string
		Query    url.Values
		Form     url.Values
		Setup    func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Location string
		Retained bool
	}{
		{
			Name:   "ShouldHandleFormPostResponse",
			Mode:   identity.ResponseModeFormPost,
			Method: fasthttp.MethodPost,
			Form:   url.Values{"code": {"the-code"}, "state": {"the-state"}, "iss": {"https://op.example.com"}, "external_identity_relay": {"true"}},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
					Return(nil, storage.ErrNoExternalIdentityLink)
			},
			Location: "https://login.example.com:8080/external-identity/link?link_provider=example",
		},
		{
			Name:     "ShouldIgnoreQueryParametersOfFormPostResponse",
			Mode:     identity.ResponseModeFormPost,
			Method:   fasthttp.MethodPost,
			Query:    url.Values{"code": {"the-code"}, "state": {"the-state"}, "iss": {"https://op.example.com"}},
			Form:     url.Values{"external_identity_relay": {"true"}},
			Location: "https://login.example.com:8080/?external_identity_error=true",
			Retained: true,
		},
		{
			Name:     "ShouldRejectQueryResponseForFormPostProvider",
			Mode:     identity.ResponseModeFormPost,
			Method:   fasthttp.MethodGet,
			Query:    url.Values{"code": {"the-code"}, "state": {"the-state"}, "iss": {"https://op.example.com"}},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectARepeatedParameter",
			Mode:     identity.ResponseModeQuery,
			Method:   fasthttp.MethodGet,
			Query:    url.Values{"code": {"the-code", "another-code"}, "state": {"the-state"}, "iss": {"https://op.example.com"}},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectFormPostResponseForQueryProvider",
			Mode:     identity.ResponseModeQuery,
			Method:   fasthttp.MethodPost,
			Form:     url.Values{"code": {"the-code"}, "state": {"the-state"}, "iss": {"https://op.example.com"}},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)

			defer mock.Close()

			mock.Ctx.Providers.ExternalIdentity = newTestExternalIdentityProvidersWithResponseMode(t, server, key, tc.Mode)

			mock.Ctx.SetUserValue("provider", "example")
			mock.Ctx.Request.Header.SetMethod(tc.Method)
			mock.Ctx.Request.SetRequestURI("/api/identity/example/callback?" + tc.Query.Encode())
			mock.Ctx.Request.SetHost("login.example.com:8080")

			if tc.Form != nil {
				mock.Ctx.Request.Header.SetContentType("application/x-www-form-urlencoded")
				mock.Ctx.Request.SetBodyString(tc.Form.Encode())
			}

			setTestExternalIdentityFlow(t, mock, tc.Mode, false)

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			if tc.Method == fasthttp.MethodPost {
				FirstFactorExternalIdentityCallbackPOST(mock.Ctx)
			} else {
				testExternalIdentityCallbackGET(mock, false)
			}

			assert.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Location, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			assert.Equal(t, tc.Retained, userSession.ExternalIdentity != nil, "the flow must be consumed by its response whatever the response mode")
			assert.True(t, userSession.IsAnonymous())
		})
	}
}

func TestFirstFactorExternalIdentityCallbackFormPostRelay(t *testing.T) {
	key, server, requests := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	t.Run("ShouldRelayFormPostResponseFromThePortalOrigin", func(t *testing.T) {
		mock := newTestOpenIDConnectCallbackMock(t)

		defer mock.Close()

		mock.Ctx.Providers.ExternalIdentity = newTestExternalIdentityProvidersWithResponseMode(t, server, key, identity.ResponseModeFormPost)

		mock.Ctx.SetUserValue("provider", "example")
		mock.Ctx.Request.Header.SetMethod(fasthttp.MethodPost)
		mock.Ctx.Request.SetRequestURI("/api/identity/example/callback")
		mock.Ctx.Request.SetHost("login.example.com:8080")
		mock.Ctx.Request.Header.SetContentType("application/x-www-form-urlencoded")
		mock.Ctx.Request.SetBodyString(url.Values{
			"code":          {"the-code"},
			"state":         {`the-state"><script>alert(1)</script>`},
			"iss":           {"https://op.example.com"},
			"session_state": {"the-session-state"},
			"unexpected":    {"planted"},
		}.Encode())

		setTestExternalIdentityFlow(t, mock, identity.ResponseModeFormPost, false)

		observed := requests.Load()

		FirstFactorExternalIdentityCallbackPOST(mock.Ctx)

		assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
		assert.Equal(t, "text/html; charset=utf-8", string(mock.Ctx.Response.Header.ContentType()))
		assert.Equal(t, true, mock.Ctx.UserValue(middlewares.UserValueKeyOpenIDConnectResponseModeFormPost))

		body := string(mock.Ctx.Response.Body())

		assert.Contains(t, body, `action="https://login.example.com:8080/api/identity/example/callback"`)
		assert.Contains(t, body, `name="code" value="the-code"`)
		assert.Contains(t, body, `name="iss" value="https://op.example.com"`)
		assert.Contains(t, body, `name="session_state" value="the-session-state"`)
		assert.Contains(t, body, `name="external_identity_relay" value="form_post"`)
		assert.NotContains(t, body, "planted", "only the parameters of an authorization response are relayed")
		assert.NotContains(t, body, `"><script>alert(1)</script>`, "relayed values must be escaped")

		assert.Equal(t, observed, requests.Load(), "the provider must not be contacted until the response is relayed")

		userSession, err := mock.Ctx.GetSession()
		require.NoError(t, err)

		assert.NotNil(t, userSession.ExternalIdentity, "the flow must not be consumed until the response is relayed")
	})

	t.Run("ShouldNotRelayToAnInvalidForwardedHost", func(t *testing.T) {
		mock := newTestOpenIDConnectCallbackMock(t)

		defer mock.Close()

		mock.Ctx.Providers.ExternalIdentity = newTestExternalIdentityProvidersWithResponseMode(t, server, key, identity.ResponseModeFormPost)

		mock.Ctx.SetUserValue("provider", "example")
		mock.Ctx.Request.Header.SetMethod(fasthttp.MethodPost)
		mock.Ctx.Request.SetRequestURI("/api/identity/example/callback")
		mock.Ctx.Request.SetHost("login.example.com:8080")
		mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "other.example.net@login.example.com:8080")
		mock.Ctx.Request.Header.SetContentType("application/x-www-form-urlencoded")
		mock.Ctx.Request.SetBodyString(url.Values{"code": {"the-code"}, "state": {"the-state"}, "iss": {"https://op.example.com"}}.Encode())

		observed := requests.Load()

		FirstFactorExternalIdentityCallbackPOST(mock.Ctx)

		location := string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation))

		assert.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
		assert.Equal(t, "http://login.example.com:8080/?external_identity_error=true", location)
		assert.NotContains(t, location, "other.example.net")
		assert.NotContains(t, string(mock.Ctx.Response.Body()), "the-code", "the authorization response must not be relayed")
		assert.Equal(t, observed, requests.Load(), "the provider must not be contacted")
	})

	t.Run("ShouldNotRelayForAnUnknownProvider", func(t *testing.T) {
		mock := newTestOpenIDConnectCallbackMock(t)

		defer mock.Close()

		mock.Ctx.Providers.ExternalIdentity = newTestExternalIdentityProvidersWithResponseMode(t, server, key, identity.ResponseModeFormPost)

		mock.Ctx.SetUserValue("provider", "missing")
		mock.Ctx.Request.Header.SetMethod(fasthttp.MethodPost)
		mock.Ctx.Request.SetRequestURI("/api/identity/missing/callback")
		mock.Ctx.Request.SetHost("login.example.com:8080")
		mock.Ctx.Request.Header.SetContentType("application/x-www-form-urlencoded")
		mock.Ctx.Request.SetBodyString(url.Values{"code": {"the-code"}, "state": {"the-state"}, "iss": {"https://op.example.com"}}.Encode())

		FirstFactorExternalIdentityCallbackPOST(mock.Ctx)

		assert.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
		assert.Equal(t, "https://login.example.com:8080/?external_identity_error=true", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	})
}

func TestFirstFactorExternalIdentityCallbackFragment(t *testing.T) {
	key, server, _ := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	const path = "/api/identity/example/callback"

	setup := func(t *testing.T, responseMode, query string) *mocks.MockAutheliaCtx {
		mock := newTestOpenIDConnectCallbackMock(t)

		config := newTestRelyingPartyProviderConfig(server.URL+"/token", "", key, false)
		config.ResponseType, config.ResponseMode = identity.ResponseTypeIDToken, responseMode

		mock.Ctx.Providers.ExternalIdentity = newTestExternalIdentityProviders(t, server, "example", config)

		mock.Ctx.SetUserValue("provider", "example")
		mock.Ctx.Request.SetRequestURI(path + query)
		mock.Ctx.Request.SetHost("login.example.com:8080")

		return mock
	}

	start := func(t *testing.T, mock *mocks.MockAutheliaCtx) oauth2.State {
		provider, ok := mock.Ctx.Providers.ExternalIdentity.Get("example")
		require.True(t, ok)

		request, err := provider.AuthorizationRequest(mock.Ctx, identity.AuthorizationRequestOptions{RedirectURI: "https://login.example.com:8080" + path})
		require.NoError(t, err)

		userSession, err := mock.Ctx.GetSession()
		require.NoError(t, err)

		userSession.ExternalIdentity = &session.ExternalIdentityFlow{Provider: "example", Handle: request.Handle, Expires: mock.Ctx.GetClock().Now().Add(time.Minute * 3)}

		require.NoError(t, mock.Ctx.SaveSession(&userSession))

		var state oauth2.State

		_, err = state.UnmarshalMsg(request.Handle)
		require.NoError(t, err)

		return state
	}

	fragment := func(t *testing.T, state oauth2.State) string {
		now := time.Now()

		token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"iss": "https://op.example.com", "sub": "abc123", "aud": "client", "nonce": state.Nonce, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
		})
		token.Header["kid"] = "kid1"

		raw, err := token.SignedString(key)
		require.NoError(t, err)

		return "#" + url.Values{"id_token": {raw}, "state": {state.State}, "iss": {"https://op.example.com"}}.Encode()
	}

	post := func(mock *mocks.MockAutheliaCtx, form url.Values) {
		mock.Ctx.Request.Header.SetMethod(fasthttp.MethodPost)
		mock.Ctx.Request.Header.SetContentType("application/x-www-form-urlencoded")
		mock.Ctx.Request.SetBodyString(form.Encode())

		FirstFactorExternalIdentityCallbackPOST(mock.Ctx)
	}

	t.Run("ShouldRespondWithTheRelayPage", func(t *testing.T) {
		mock := setup(t, identity.ResponseModeFragment, "")

		defer mock.Close()

		start(t, mock)

		FirstFactorExternalIdentityCallbackGET(mock.Ctx)

		body := string(mock.Ctx.Response.Body())

		assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
		assert.Equal(t, true, mock.Ctx.UserValue(middlewares.UserValueKeyExternalIdentityResponseModeFragment))
		assert.Contains(t, body, `action="https://login.example.com:8080/api/identity/example/callback"`)
		assert.Contains(t, body, `name="external_identity_relay" value="fragment"`)

		userSession, err := mock.Ctx.GetSession()
		require.NoError(t, err)
		assert.NotNil(t, userSession.ExternalIdentity, "the flow must not be consumed until the response is relayed")
	})

	t.Run("ShouldRespondWithTheRelayPageForTheSharedRedirectURI", func(t *testing.T) {
		mock := setup(t, identity.ResponseModeFragment, "")

		defer mock.Close()

		config := newTestRelyingPartyProviderConfig(server.URL+"/token", "", key, false)
		config.ResponseType, config.ResponseMode, config.SharedRedirectURI = identity.ResponseTypeIDToken, identity.ResponseModeFragment, true

		mock.Ctx.Providers.ExternalIdentity = newTestExternalIdentityProviders(t, server, "example", config)

		FirstFactorExternalIdentitySharedCallbackGET(mock.Ctx)

		assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
		assert.Contains(t, string(mock.Ctx.Response.Body()), `action="https://login.example.com:8080/api/identity/callback"`)
	})

	const (
		link    = "https://login.example.com:8080/external-identity/link?link_provider=example"
		failure = "https://login.example.com:8080/?external_identity_error=true"
	)

	testCases := []struct {
		name     string
		mode     string
		form     func(fragment string) url.Values
		expected string
		retained bool
	}{
		{"ShouldAcceptARelayedFragment", identity.ResponseModeFragment, func(fragment string) url.Values {
			return url.Values{"external_identity_relay": {"fragment"}, "external_identity_fragment": {fragment}}
		}, link, false},
		{"ShouldRejectARelayedFragmentWithARepeatedParameter", identity.ResponseModeFragment, func(fragment string) url.Values {
			return url.Values{"external_identity_relay": {"fragment"}, "external_identity_fragment": {fragment + "&state=another"}}
		}, failure, false},
		{"ShouldRejectAnInvalidFragment", identity.ResponseModeFragment, func(fragment string) url.Values {
			return url.Values{"external_identity_relay": {"fragment"}, "external_identity_fragment": {"#a" + fragment}}
		}, failure, true},
		{"ShouldRejectAnEmptyFragment", identity.ResponseModeFragment, func(_ string) url.Values {
			return url.Values{"external_identity_relay": {"fragment"}}
		}, failure, true},
		{"ShouldRejectAFormPostForAFragmentProvider", identity.ResponseModeFragment, func(fragment string) url.Values {
			values, _ := url.ParseQuery(fragment[1:])

			return values
		}, failure, false},
		{"ShouldRejectAFragmentForAFormPostProvider", identity.ResponseModeFormPost, func(fragment string) url.Values {
			return url.Values{"external_identity_relay": {"fragment"}, "external_identity_fragment": {fragment}}
		}, failure, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := setup(t, tc.mode, "")

			defer mock.Close()

			state := start(t, mock)

			if tc.expected == link {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
					Return(nil, storage.ErrNoExternalIdentityLink)
			}

			post(mock, tc.form(fragment(t, state)))

			assert.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.expected, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)
			assert.Equal(t, tc.retained, userSession.ExternalIdentity != nil, "the flow must be consumed by its response whatever the outcome")
		})
	}

	for _, relay := range []string{"fragment", "true"} {
		for header, origin := range map[string]string{"Sec-Fetch-Site": "same-site", fasthttp.HeaderOrigin: "https://app.example.com:8080"} {
			t.Run("ShouldRefuseAResponseRelayedByAnotherOrigin/"+relay+"/"+header, func(t *testing.T) {
				mock := setup(t, identity.ResponseModeFragment, "")

				defer mock.Close()

				state := start(t, mock)

				mock.Ctx.Request.Header.Set(header, origin)

				post(mock, url.Values{"external_identity_relay": {relay}, "external_identity_fragment": {fragment(t, state)}})

				assert.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
				assert.Equal(t, failure, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)
				assert.NotNil(t, userSession.ExternalIdentity, "another origin must not end the flow in progress")
			})
		}
	}

	t.Run("ShouldAcceptAResponseRelayedByThePortal", func(t *testing.T) {
		mock := setup(t, identity.ResponseModeFragment, "")

		defer mock.Close()

		state := start(t, mock)

		mock.Ctx.Request.Header.Set("Sec-Fetch-Site", "same-origin")
		mock.StorageMock.EXPECT().
			LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
			Return(nil, storage.ErrNoExternalIdentityLink)

		post(mock, url.Values{"external_identity_relay": {"fragment"}, "external_identity_fragment": {fragment(t, state)}})

		assert.Equal(t, link, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	})

	t.Run("ShouldRelayAndAcceptTheTokensOfAFormPost", func(t *testing.T) {
		mock := setup(t, identity.ResponseModeFormPost, "")

		defer mock.Close()

		values, err := url.ParseQuery(fragment(t, start(t, mock))[1:])
		require.NoError(t, err)

		post(mock, values)

		require.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
		assert.Contains(t, string(mock.Ctx.Response.Body()), `name="id_token" value="`+values.Get("id_token")+`"`)

		mock.StorageMock.EXPECT().
			LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
			Return(nil, storage.ErrNoExternalIdentityLink)

		mock.Ctx.Response.Reset()

		mock.Ctx.Request.PostArgs().Set("external_identity_relay", "true")

		FirstFactorExternalIdentityCallbackPOST(mock.Ctx)

		assert.Equal(t, link, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	})

	t.Run("ShouldRejectAQueryForAFragmentProvider", func(t *testing.T) {
		mock := setup(t, identity.ResponseModeFragment, "?error=access_denied&state=abc")

		defer mock.Close()

		start(t, mock)

		FirstFactorExternalIdentityCallbackGET(mock.Ctx)

		assert.Equal(t, failure, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	})
}

func TestFirstFactorExternalIdentityCallbackUserInfo(t *testing.T) {
	key, server, requests := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	testCases := []struct {
		Name     string
		Path     string
		Setup    func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert   func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Location string
	}{
		{
			Name: "ShouldAuthenticateLinkedUserWhenTheUserInfoSubjectMatches",
			Path: "/userinfo",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setupTestOpenIDConnectCallbackLinked(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, "john", userSession.Username)
			},
			Location: "https://app.example.com/",
		},
		{
			Name: "ShouldRejectUserInfoSubjectMismatch",
			Path: "/userinfo-invalid-sub",
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.True(t, userSession.IsAnonymous())
				assert.Nil(t, userSession.ExternalIdentityPending)
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)

			defer mock.Close()

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstreamUserInfo(t, server, "/token", tc.Path, key, false)
			mock.Ctx.SetUserValue("provider", "example")
			mock.Ctx.Request.SetRequestURI("/api/identity/example/callback?code=the-code&state=the-state&iss=https%3A%2F%2Fop.example.com")
			mock.Ctx.Request.SetHost("login.example.com:8080")

			setTestExternalIdentityFlow(t, mock, identity.ResponseModeQuery, false)

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			before := requests.Load()

			testExternalIdentityCallbackGET(mock, false)

			assert.Equal(t, int64(2), requests.Load()-before, "the token and userinfo endpoints must each be requested once")
			assert.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Location, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

			tc.Assert(t, mock)
		})
	}
}

func setTestExternalIdentityFlow(t *testing.T, mock *mocks.MockAutheliaCtx, mode string, shared bool) {
	userSession, err := mock.Ctx.GetSession()
	require.NoError(t, err)

	userSession.ExternalIdentity = &session.ExternalIdentityFlow{
		Provider:      "example",
		Handle:        newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", mode, shared),
		TargetURL:     "https://app.example.com",
		RequestMethod: fasthttp.MethodGet,
		Expires:       mock.Ctx.GetClock().Now().Add(time.Minute * 3),
	}

	require.NoError(t, mock.Ctx.SaveSession(&userSession))
}
