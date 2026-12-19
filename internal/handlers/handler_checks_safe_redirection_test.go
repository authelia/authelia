// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"net"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestCheckSafeRedirection(t *testing.T) {
	testCases := []struct {
		name        string
		userSession session.UserSession
		have        string
		expected    int
		ok          bool
		authLevel   string
	}{
		{
			"ShouldReturnUnauthorized",
			session.UserSession{CookieDomain: "example.com"},
			"http://myapp.example.com",
			fasthttp.StatusUnauthorized,
			false,
			"",
		},
		{
			"ShouldReturnTrueOnGoodDomain",
			session.UserSession{CookieDomain: "example.com", Username: "john", AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true}},
			"https://myapp.example.com",
			fasthttp.StatusOK,
			true,
			authLevelCheckSufficient,
		},
		{
			"ShouldNotDetermineAuthLevelOnAnotherCookieDomain",
			session.UserSession{CookieDomain: "example.com", Username: "john", AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true}},
			"https://one-factor.example2.com",
			fasthttp.StatusOK,
			true,
			"",
		},
		{
			"ShouldReturnFalseOnGoodDomainWithBadScheme",
			session.UserSession{CookieDomain: "example.com", Username: "john", AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true}},
			"http://myapp.example.com",
			fasthttp.StatusOK,
			false,
			"",
		},
		{
			"ShouldReturnFalseOnBadDomainWithGoodScheme",
			session.UserSession{CookieDomain: "example.com", Username: "john", AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true}},
			"https://myapp.notgood.com",
			fasthttp.StatusOK,
			false,
			"",
		},
		{
			"ShouldReturnFalseOnBadDomainWithBadScheme",
			session.UserSession{CookieDomain: "example.com", Username: "john", AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true}},
			"http://myapp.notgood.com",
			fasthttp.StatusOK,
			false,
			"",
		},
		{
			"ShouldReturnFalseOnHostnameWithFullwidthSolidus",
			session.UserSession{CookieDomain: "example.com", Username: "john", AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true}},
			"https://evil.com\uFF0F.example.com/",
			fasthttp.StatusOK,
			false,
			"",
		},
		{
			"ShouldReturnFalseOnHostnameWithEncodedFullwidthSolidus",
			session.UserSession{CookieDomain: "example.com", Username: "john", AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true}},
			"https://evil.com%EF%BC%8F.example.com/",
			fasthttp.StatusOK,
			false,
			"",
		},
		{
			"ShouldReturnFalseOnHostnameWithEmptyLabel",
			session.UserSession{CookieDomain: "example.com", Username: "john", AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true}},
			"https://.example.com/",
			fasthttp.StatusOK,
			false,
			"",
		},
		{
			"ShouldReturnFalseOnHostnameWithUnderscore",
			session.UserSession{CookieDomain: "example.com", Username: "john", AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true}},
			"https://my_app.example.com/",
			fasthttp.StatusOK,
			false,
			"",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtxWithUserSession(t, tc.userSession)
			defer mock.Close()

			if tc.authLevel != "" {
				mock.UserProviderMock.EXPECT().
					GetDetailsCached(tc.userSession.Username).
					Return(&authentication.UserDetails{Username: tc.userSession.Username}, nil)
			}

			mock.SetRequestBody(t, checkURIWithinDomainRequestBody{
				URI: tc.have,
			})

			CheckSafeRedirectionPOST(mock.Ctx)

			assert.Equal(t, tc.expected, mock.Ctx.Response.StatusCode())

			if tc.expected == fasthttp.StatusOK {
				mock.Assert200OK(t, checkURIWithinDomainResponseBody{
					OK:        tc.ok,
					AuthLevel: tc.authLevel,
				})
			}
		})
	}
}

func TestShouldFailOnInvalidBody(t *testing.T) {
	mock := mocks.NewMockAutheliaCtxWithUserSession(t, session.UserSession{
		CookieDomain: exampleDotCom,
		Username:     "john",
		AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
			UsernameAndPassword: true,
		},
	})

	defer mock.Close()

	mock.Ctx.Configuration.Session.Domain = exampleDotCom //nolint:staticcheck

	mock.SetRequestBody(t, "not a valid json")

	CheckSafeRedirectionPOST(mock.Ctx)
	mock.Assert200KO(t, messageOperationFailed)
	AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred parsing the safe redirection request body", "unable to parse body: json: cannot unmarshal string into Go value of type handlers.checkURIWithinDomainRequestBody")
}

func TestShouldFailOnGetSessionError(t *testing.T) {
	mock := mocks.NewMockAutheliaCtx(t)

	defer mock.Close()

	mock.Ctx.Request.Header.Set("X-Original-URL", "https://auth.notexample.com")

	CheckSafeRedirectionPOST(mock.Ctx)

	assert.Equal(t, fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
}

func TestShouldFailOnInvalidURL(t *testing.T) {
	mock := mocks.NewMockAutheliaCtxWithUserSession(t, session.UserSession{
		CookieDomain: exampleDotCom,
		Username:     "john",
		AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
			UsernameAndPassword: true,
		},
	})
	defer mock.Close()

	mock.Ctx.Configuration.Session.Domain = exampleDotCom //nolint:staticcheck

	mock.SetRequestBody(t, checkURIWithinDomainRequestBody{
		URI: "https//invalid-url",
	})

	CheckSafeRedirectionPOST(mock.Ctx)
	mock.Assert200KO(t, messageOperationFailed)
	AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred determining if the URI 'https//invalid-url' is safe to redirect to as it could not be parsed", "parse \"https//invalid-url\": invalid URI for request")
}

func TestCheckSafeRedirectionAuthLevel(t *testing.T) {
	oneFactor := authorization.AuthenticationMethodsReferences{UsernameAndPassword: true}
	twoFactor := authorization.AuthenticationMethodsReferences{UsernameAndPassword: true, TOTP: true}

	testCases := []struct {
		name     string
		uri      string
		groups   []string
		amr      authorization.AuthenticationMethodsReferences
		expected string
	}{
		{"ShouldBeSufficientForOneFactorAtOneFactor", "https://one-factor.example.com/", nil, oneFactor, authLevelCheckSufficient},
		{"ShouldBeInsufficientForTwoFactorAtOneFactor", "https://two-factor.example.com/", nil, oneFactor, authLevelCheckInsufficient},
		{"ShouldBeSufficientForTwoFactorAtTwoFactor", "https://two-factor.example.com/", nil, twoFactor, authLevelCheckSufficient},
		{"ShouldBeSufficientForBypass", "https://bypass.example.com/", nil, oneFactor, authLevelCheckSufficient},
		{"ShouldBeSufficientForDeny", "https://deny.example.com/", nil, twoFactor, authLevelCheckSufficient},
		{"ShouldUseTheUserGroups", "https://admin.example.com/", []string{"admin"}, oneFactor, authLevelCheckInsufficient},
		{"ShouldFallToTheDefaultPolicyWithoutTheGroup", "https://admin.example.com/", []string{"dev"}, oneFactor, authLevelCheckSufficient},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtxWithUserSession(t, session.UserSession{
				CookieDomain:             exampleDotCom,
				Username:                 testUsername,
				AuthenticationMethodRefs: tc.amr,
			})
			defer mock.Close()

			mock.UserProviderMock.EXPECT().
				GetDetailsCached(testUsername).
				Return(&authentication.UserDetails{Username: testUsername, Groups: tc.groups}, nil)

			mock.SetRequestBody(t, checkURIWithinDomainRequestBody{
				URI: tc.uri,
			})

			CheckSafeRedirectionPOST(mock.Ctx)

			mock.Assert200OK(t, checkURIWithinDomainResponseBody{
				OK:        true,
				AuthLevel: tc.expected,
			})
		})
	}
}

func TestCheckSafeRedirectionAuthLevelShouldEvaluateForGET(t *testing.T) {
	mock := mocks.NewMockAutheliaCtxWithUserSession(t, session.UserSession{
		CookieDomain:             exampleDotCom,
		Username:                 testUsername,
		AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true},
	})
	defer mock.Close()

	mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"app.example.com"},
					Methods: []string{fasthttp.MethodGet},
					Policy:  "two_factor",
				},
			},
		},
	})

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(testUsername).
		Return(&authentication.UserDetails{Username: testUsername}, nil)

	mock.SetRequestBody(t, checkURIWithinDomainRequestBody{
		URI: "https://app.example.com/",
	})

	CheckSafeRedirectionPOST(mock.Ctx)

	mock.Assert200OK(t, checkURIWithinDomainResponseBody{
		OK:        true,
		AuthLevel: authLevelCheckInsufficient,
	})
}

func TestCheckSafeRedirectionAuthLevelShouldIgnoreTheFragment(t *testing.T) {
	mock := mocks.NewMockAutheliaCtxWithUserSession(t, session.UserSession{
		CookieDomain:             exampleDotCom,
		Username:                 testUsername,
		AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true},
	})
	defer mock.Close()

	mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules: []schema.AccessControlRule{
				{
					Domains:   []string{"app.example.com"},
					Resources: []regexp.Regexp{*regexp.MustCompile("^/admin$")},
					Policy:    "two_factor",
				},
			},
		},
	})

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(testUsername).
		Return(&authentication.UserDetails{Username: testUsername}, nil)

	mock.SetRequestBody(t, checkURIWithinDomainRequestBody{
		URI: "https://app.example.com/admin#x",
	})

	CheckSafeRedirectionPOST(mock.Ctx)

	mock.Assert200OK(t, checkURIWithinDomainResponseBody{
		OK:        true,
		AuthLevel: authLevelCheckInsufficient,
	})
}

func TestCheckSafeRedirectionShouldOmitAuthLevelOnUserDetailsError(t *testing.T) {
	mock := mocks.NewMockAutheliaCtxWithUserSession(t, session.UserSession{
		CookieDomain:             exampleDotCom,
		Username:                 testUsername,
		AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true},
	})
	defer mock.Close()

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(testUsername).
		Return(nil, errors.New("failed to connect"))

	mock.SetRequestBody(t, checkURIWithinDomainRequestBody{ //nolint:gosec // Test Credentials.
		URI: "https://user:secret@one-factor.example.com/",
	})

	CheckSafeRedirectionPOST(mock.Ctx)

	mock.Assert200OK(t, checkURIWithinDomainResponseBody{
		OK: true,
	})
	AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred determining the auth level the URI 'https://user:xxxxx@one-factor.example.com/' requires of user 'john': error occurred loading user details", "failed to connect")
}

func TestCheckSafeRedirectionShouldOmitAuthLevelWithoutUserDetails(t *testing.T) {
	mock := mocks.NewMockAutheliaCtxWithUserSession(t, session.UserSession{
		CookieDomain:             exampleDotCom,
		Username:                 testUsername,
		AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true},
	})
	defer mock.Close()

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(testUsername).
		Return(nil, nil)

	mock.SetRequestBody(t, checkURIWithinDomainRequestBody{
		URI: "https://one-factor.example.com/",
	})

	CheckSafeRedirectionPOST(mock.Ctx)

	mock.Assert200OK(t, checkURIWithinDomainResponseBody{
		OK: true,
	})
	AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred determining the auth level the URI 'https://one-factor.example.com/' requires of user 'john': no user details were returned", "")
}

func TestCheckSafeRedirectionAuthLevelShouldUseTheRemoteIP(t *testing.T) {
	_, lan, err := net.ParseCIDR("10.0.0.0/8")
	require.NoError(t, err)

	testCases := []struct {
		name     string
		ip       string
		expected string
	}{
		{"ShouldApplyTheNetworkRuleInsideTheNetwork", "10.1.2.3", authLevelCheckInsufficient},
		{"ShouldNotApplyTheNetworkRuleOutsideTheNetwork", "192.168.1.2", authLevelCheckSufficient},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtxWithUserSession(t, session.UserSession{
				CookieDomain:             exampleDotCom,
				Username:                 testUsername,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true},
			})
			defer mock.Close()

			mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
				AccessControl: schema.AccessControl{
					DefaultPolicy: "one_factor",
					Rules: []schema.AccessControlRule{
						{
							Domains:  []string{"app.example.com"},
							Networks: []*net.IPNet{lan},
							Policy:   "two_factor",
						},
					},
				},
			})

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedFor, tc.ip)

			mock.UserProviderMock.EXPECT().
				GetDetailsCached(testUsername).
				Return(&authentication.UserDetails{Username: testUsername}, nil)

			mock.SetRequestBody(t, checkURIWithinDomainRequestBody{
				URI: "https://app.example.com/",
			})

			CheckSafeRedirectionPOST(mock.Ctx)

			mock.Assert200OK(t, checkURIWithinDomainResponseBody{
				OK:        true,
				AuthLevel: tc.expected,
			})
		})
	}
}
