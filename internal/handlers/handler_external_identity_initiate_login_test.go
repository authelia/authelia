// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"maps"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/mocks"
)

func TestExternalIdentityInitiateLogin(t *testing.T) {
	const (
		portal = "https://login.example.com:8080/"
		target = "https://app.example.com/path?a=b"
	)

	type expected struct {
		status   int
		location string
		started  bool
		relayed  bool
	}

	valid := url.Values{"iss": {testExternalIdentityIssuer}, "login_hint": {"john@example.com"}, "target_link_uri": {target}}

	with := func(name string, values ...string) url.Values {
		changed := url.Values{}

		maps.Copy(changed, valid)

		if changed[name] = values; len(values) == 0 {
			changed.Del(name)
		}

		return changed
	}

	relayed := map[string]string{"Sec-Fetch-Site": "same-origin", "Sec-Fetch-Dest": "document"}

	testCases := []struct {
		name       string
		id         string
		post       bool
		headers    map[string]string
		parameters url.Values
		username   string
		target     string
		expected   expected
	}{
		{"ShouldStart", "random", true, relayed, valid, "", target, expected{status: fasthttp.StatusSeeOther, started: true}},
		{"ShouldStartWithoutATarget", "random", true, relayed, with("target_link_uri"), "", "", expected{status: fasthttp.StatusSeeOther, started: true}},
		{"ShouldIgnoreATargetOfAnotherDomain", "random", true, relayed, with("target_link_uri", "https://evil.example.org/"), "", "", expected{status: fasthttp.StatusSeeOther, started: true}},
		{"ShouldIgnoreAnInsecureTarget", "random", true, relayed, with("target_link_uri", "http://app.example.com/"), "", "", expected{status: fasthttp.StatusSeeOther, started: true}},
		{"ShouldIgnoreAScriptTarget", "random", true, relayed, with("target_link_uri", "javascript:alert(1)"), "", "", expected{status: fasthttp.StatusSeeOther, started: true}},
		{"ShouldRelayANavigation", "random", false, nil, valid, "", "", expected{status: fasthttp.StatusOK, relayed: true}},
		{"ShouldRelayACrossSiteNavigation", "random", false, map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Dest": "document"}, valid, "", "", expected{status: fasthttp.StatusOK, relayed: true}},
		{"ShouldRelayASameOriginNavigation", "random", false, map[string]string{"Sec-Fetch-Site": "same-origin"}, valid, "", "", expected{status: fasthttp.StatusOK, relayed: true}},
		{"ShouldRelayANavigationWhichIsMarkedAsRelayed", "random", false, map[string]string{"Sec-Fetch-Site": "same-origin"}, with("external_identity_relay", "true"), "", "", expected{status: fasthttp.StatusOK, relayed: true}},
		{"ShouldRelayAFormOfABrowserWithoutAnOrigin", "random", true, nil, valid, "", "", expected{status: fasthttp.StatusOK, relayed: true}},
		{"ShouldRelayACrossSiteForm", "random", true, map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Dest": "document"}, valid, "", "", expected{status: fasthttp.StatusOK, relayed: true}},
		{"ShouldRelayACrossSiteFormOfABrowserWithoutFetchMetadata", "random", true, map[string]string{"Origin": testExternalIdentityIssuer}, valid, "", "", expected{status: fasthttp.StatusOK, relayed: true}},
		{"ShouldStartFromARelayedForm", "random", true, map[string]string{"Sec-Fetch-Site": "same-origin"}, with("external_identity_relay", "true"), "", target, expected{status: fasthttp.StatusSeeOther, started: true}},
		{"ShouldRefuseARelayedFormFromAnotherOrigin", "random", true, map[string]string{"Sec-Fetch-Site": "cross-site"}, with("external_identity_relay", "true"), "", "", expected{status: fasthttp.StatusBadRequest}},
		{"ShouldRefuseAnotherContentType", "random", true, map[string]string{"Content-Type": "application/json"}, valid, "", "", expected{status: fasthttp.StatusBadRequest}},
		{"ShouldNotRelayAnInvalidForm", "random", true, map[string]string{"Sec-Fetch-Site": "cross-site"}, with("iss", "https://evil.example.org"), "", "", expected{status: fasthttp.StatusBadRequest}},
		{"ShouldNotChangeTheSessionOfASignedInUser", "random", true, relayed, valid, "john", "", expected{status: fasthttp.StatusSeeOther, location: target}},
		{"ShouldNotRedirectASignedInUserToAnotherDomain", "random", true, relayed, with("target_link_uri", "https://evil.example.org/"), "john", "", expected{status: fasthttp.StatusSeeOther, location: portal}},
		{"ShouldRefuseAnotherIssuer", "random", false, nil, with("iss", "https://evil.example.org"), "", "", expected{status: fasthttp.StatusBadRequest}},
		{"ShouldRefuseASimilarIssuer", "random", false, nil, with("iss", testExternalIdentityIssuer+"/"), "", "", expected{status: fasthttp.StatusBadRequest}},
		{"ShouldRefuseAnAbsentIssuer", "random", false, nil, with("iss"), "", "", expected{status: fasthttp.StatusBadRequest}},
		{"ShouldRefuseARepeatedIssuer", "random", false, nil, with("iss", testExternalIdentityIssuer, testExternalIdentityIssuer), "", "", expected{status: fasthttp.StatusBadRequest}},
		{"ShouldRefuseALongHint", "random", false, nil, with("login_hint", strings.Repeat("a", 1025)), "", "", expected{status: fasthttp.StatusBadRequest}},
		{"ShouldRefuseALongTarget", "random", false, nil, with("target_link_uri", "https://app.example.com/"+strings.Repeat("a", 4096)), "", "", expected{status: fasthttp.StatusBadRequest}},
		{"ShouldRefuseAFrame", "random", false, map[string]string{"Sec-Fetch-Dest": "iframe"}, valid, "", "", expected{status: fasthttp.StatusForbidden}},
		{"ShouldNotFindTheKeyWhenTheIdentifierIsChanged", "example", false, nil, valid, "", "", expected{status: fasthttp.StatusNotFound}},
		{"ShouldNotFindAnUnknownIdentifier", "unknown", false, nil, valid, "", "", expected{status: fasthttp.StatusNotFound}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)

			defer mock.Close()

			mock.Ctx.Providers.ExternalIdentity = newTestInitiateLoginProviders(t, true, true, "random")

			mock.Ctx.SetUserValue("id", tc.id)

			if tc.username != "" {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				userSession.Username = tc.username
				userSession.AuthenticationMethodRefs.UsernameAndPassword = true

				require.NoError(t, mock.Ctx.SaveSession(&userSession))
			}

			if tc.post {
				mock.Ctx.Request.Header.SetMethod(fasthttp.MethodPost)
				mock.Ctx.Request.Header.SetContentType("application/x-www-form-urlencoded")

				form := tc.parameters

				if tc.expected.started || tc.username != "" {
					form = with("external_identity_relay", "true")

					maps.Copy(form, tc.parameters)

					if !tc.parameters.Has("target_link_uri") {
						form.Del("target_link_uri")
					}
				}

				mock.Ctx.Request.SetBodyString(form.Encode())
			} else {
				mock.Ctx.Request.SetRequestURI("/api/oidc/initiate-login/" + tc.id + "?" + tc.parameters.Encode())
			}

			for name, value := range tc.headers {
				mock.Ctx.Request.Header.Set(name, value)
			}

			if tc.post {
				ExternalIdentityInitiateLoginPOST(mock.Ctx)
			} else {
				ExternalIdentityInitiateLoginGET(mock.Ctx)
			}

			assert.Equal(t, tc.expected.status, mock.Ctx.Response.StatusCode())

			location := string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation))

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			assert.Equal(t, tc.username, userSession.Username)

			assertInitiateLoginRelay(t, mock, tc.expected.relayed)

			if !tc.expected.started {
				assert.Nil(t, userSession.ExternalIdentity)
				assert.Equal(t, tc.expected.location, location)

				return
			}

			uri, err := url.Parse(location)
			require.NoError(t, err)

			assert.Equal(t, "op.example.com", uri.Host)
			assert.Equal(t, "john@example.com", uri.Query().Get("login_hint"))
			assert.Equal(t, "login", uri.Query().Get("prompt"))
			assert.NotEmpty(t, uri.Query().Get("state"))

			require.NotNil(t, userSession.ExternalIdentity)

			assert.Equal(t, "example", userSession.ExternalIdentity.Provider)
			assert.Equal(t, tc.target, userSession.ExternalIdentity.TargetURL)
			assert.False(t, userSession.ExternalIdentity.KeepMeLoggedIn)
		})
	}
}

func TestExternalIdentityInitiateLoginShouldRequireBothOptions(t *testing.T) {
	testCases := []struct {
		name           string
		global, client bool
		id             string
		request        string
		expected       int
	}{
		{"ShouldPermitTheKeyByDefault", true, true, "", "example", fasthttp.StatusOK},
		{"ShouldRefuseWhenOnlyEnabledGlobally", true, false, "", "example", fasthttp.StatusNotFound},
		{"ShouldRefuseWhenOnlyEnabledForTheClient", false, true, "", "example", fasthttp.StatusNotFound},
		{"ShouldRefuseAConfiguredIdentifierWhichIsNotEnabled", true, false, "random", "random", fasthttp.StatusNotFound},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)

			defer mock.Close()

			mock.Ctx.Providers.ExternalIdentity = newTestInitiateLoginProviders(t, tc.global, tc.client, tc.id)

			mock.Ctx.SetUserValue("id", tc.request)
			mock.Ctx.Request.SetRequestURI("/api/oidc/initiate-login/" + tc.request + "?iss=" + url.QueryEscape(testExternalIdentityIssuer))

			ExternalIdentityInitiateLoginGET(mock.Ctx)

			assert.Equal(t, tc.expected, mock.Ctx.Response.StatusCode())
		})
	}
}

func assertInitiateLoginRelay(t *testing.T, mock *mocks.MockAutheliaCtx, relayed bool) {
	t.Helper()

	body := string(mock.Ctx.Response.Body())

	if !relayed {
		assert.NotContains(t, body, "external_identity_relay")

		return
	}

	assert.Contains(t, body, `action="https://login.example.com:8080/api/oidc/initiate-login/random"`)
	assert.Contains(t, body, `name="iss" value="https://op.example.com"`)
	assert.Contains(t, body, `name="login_hint" value="john@example.com"`)
	assert.Contains(t, body, `name="target_link_uri" value="https://app.example.com/path?a=b"`)
	assert.Contains(t, body, `name="external_identity_relay" value="true"`)
}

//nolint:gosec // Test Credentials.
func newTestInitiateLoginProviders(t *testing.T, global, client bool, id string) *identity.Providers {
	t.Helper()

	providers, err := identity.NewProviders(&schema.AuthenticationBackendIdentityProviders{
		OpenIDConnect: schema.AuthenticationBackendIdentityProvidersOpenIDConnect{InitiateLogin: schema.AuthenticationBackendIdentityProvidersOpenIDConnectInitiateLogin{Enable: global}},
		Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{
			"example": {OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
				Name: "Example", Issuer: testExternalIdentityIssuer,
				ClientID: "client", ClientSecret: "secret",
				Scopes:                  []string{"openid", "email"},
				TokenEndpointAuthMethod: "client_secret_basic",
				AuthorizationParameters: map[string]string{"login_hint": "configured@example.com", "prompt": "none"},
				Discovery:               schema.AuthenticationBackendIdentityProvidersClientOAuth2Discovery{Disable: true},
				AllowUndeclaredPKCE:     true,
				InitiateLogin:           schema.AuthenticationBackendIdentityProvidersClientOAuth2InitiateLogin{Enable: client, ID: id},
				Endpoints: schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{
					Authorization: "https://op.example.com/authorize",
					Token:         "https://op.example.com/token",
					JSONWebKeys:   "https://op.example.com/jwks.json",
				},
			}},
		},
	}, nil, nil, nil, nil)
	require.NoError(t, err)

	return providers
}
