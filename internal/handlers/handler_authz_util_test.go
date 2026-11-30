// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/headers"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/utils"
)

func TestParseAuthzPortalURL(t *testing.T) {
	testCases := []struct {
		Name     string
		Have     []string
		Expected string
		Error    string
	}{
		{
			Name: "ShouldReturnNilForNilValue",
			Have: nil,
		},
		{
			Name:  "ShouldReturnErrorForEmptyValue",
			Have:  []string{""},
			Error: "parse \"\": empty url",
		},
		{
			Name:     "ShouldParseFirstOfMultipleValues",
			Have:     []string{"https://auth.example.com", "https://other.example.com"},
			Expected: "https://auth.example.com",
		},
		{
			Name:     "ShouldParseAbsoluteURL",
			Have:     []string{"https://auth.example.com"},
			Expected: "https://auth.example.com",
		},
		{
			Name:     "ShouldParseAbsoluteURLWithPath",
			Have:     []string{"https://auth.example.com/path"},
			Expected: "https://auth.example.com/path",
		},
		{
			Name:     "ShouldParseAbsoluteURLWithPort",
			Have:     []string{"https://auth.example.com:9091/"},
			Expected: "https://auth.example.com:9091/",
		},
		{
			Name:     "ShouldParseAbsoluteURLWithQuery",
			Have:     []string{"https://auth.example.com/?rd=https%3A%2F%2Fapp.example.com"},
			Expected: "https://auth.example.com/?rd=https%3A%2F%2Fapp.example.com",
		},
		{
			Name:  "ShouldReturnErrorForUserInfo",
			Have:  []string{"https://u@auth.example.com/"},
			Error: "url is ambiguous: url contains userinfo",
		},
		{
			Name:     "ShouldParseAbsolutePath",
			Have:     []string{"/path"},
			Expected: "/path",
		},
		{
			Name:  "ShouldReturnErrorForRelativePath",
			Have:  []string{"path"},
			Error: "parse \"path\": invalid URI for request",
		},
		{
			Name:  "ShouldReturnErrorForInvalidControlCharacter",
			Have:  []string{"https://auth.example.com/\x7f"},
			Error: "parse \"https://auth.example.com/\\x7f\": net/url: invalid control character in URL",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			actual, err := parseAuthzPortalURL(tc.Have, utils.DefaultURIParser())

			switch {
			case tc.Error != "":
				assert.EqualError(t, err, tc.Error)
				assert.Nil(t, actual)
			case tc.Expected == "":
				assert.NoError(t, err)
				assert.Nil(t, actual)
			default:
				assert.NoError(t, err)
				require.NotNil(t, actual)
				assert.Equal(t, tc.Expected, actual.String())
			}
		})
	}
}

func TestGetAuthzRedirectStatusCode(t *testing.T) {
	testCases := []struct {
		Name     string
		Method   string
		Accept   string
		XHR      bool
		Mode     string
		Dest     string
		Expected int
	}{
		{
			Name:     "ShouldReturnFoundForGet",
			Method:   http.MethodGet,
			Accept:   "text/html",
			Expected: http.StatusFound,
		},
		{
			Name:     "ShouldReturnFoundForOptions",
			Method:   http.MethodOptions,
			Accept:   "text/html",
			Expected: http.StatusFound,
		},
		{
			Name:     "ShouldReturnFoundForHead",
			Method:   http.MethodHead,
			Accept:   "text/html",
			Expected: http.StatusFound,
		},
		{
			Name:     "ShouldReturnFoundForEmptyMethod",
			Method:   "",
			Accept:   "text/html",
			Expected: http.StatusFound,
		},
		{
			Name:     "ShouldReturnSeeOtherForPost",
			Method:   http.MethodPost,
			Accept:   "text/html",
			Expected: http.StatusSeeOther,
		},
		{
			Name:     "ShouldReturnSeeOtherForPut",
			Method:   http.MethodPut,
			Accept:   "text/html",
			Expected: http.StatusSeeOther,
		},
		{
			Name:     "ShouldReturnSeeOtherForDelete",
			Method:   http.MethodDelete,
			Accept:   "text/html",
			Expected: http.StatusSeeOther,
		},
		{
			Name:     "ShouldReturnFoundForAcceptWildcard",
			Method:   http.MethodGet,
			Accept:   "*/*",
			Expected: http.StatusFound,
		},
		{
			Name:     "ShouldReturnFoundForAcceptListIncludingHTML",
			Method:   http.MethodGet,
			Accept:   "application/json, text/html;q=0.9",
			Expected: http.StatusFound,
		},
		{
			Name:     "ShouldReturnUnauthorizedForXHR",
			Method:   http.MethodGet,
			Accept:   "text/html",
			XHR:      true,
			Expected: http.StatusUnauthorized,
		},
		{
			Name:     "ShouldReturnUnauthorizedForXHRWithPost",
			Method:   http.MethodPost,
			Accept:   "text/html",
			XHR:      true,
			Expected: http.StatusUnauthorized,
		},
		{
			Name:     "ShouldReturnUnauthorizedWhenHTMLNotAccepted",
			Method:   http.MethodGet,
			Accept:   "application/json",
			Expected: http.StatusUnauthorized,
		},
		{
			Name:     "ShouldReturnUnauthorizedWhenAcceptEmpty",
			Method:   http.MethodGet,
			Expected: http.StatusUnauthorized,
		},
		{
			Name:     "ShouldReturnFoundForNavigate",
			Method:   http.MethodGet,
			Accept:   "text/html",
			Mode:     "navigate",
			Dest:     "document",
			Expected: http.StatusFound,
		},
		{
			Name:     "ShouldReturnSeeOtherForNavigateWithPost",
			Method:   http.MethodPost,
			Accept:   "text/html",
			Mode:     "navigate",
			Dest:     "document",
			Expected: http.StatusSeeOther,
		},
		{
			Name:     "ShouldReturnFoundForNavigateWithoutDest",
			Method:   http.MethodGet,
			Mode:     "navigate",
			Expected: http.StatusFound,
		},
		{
			Name:     "ShouldReturnFoundForNavigateWhenHTMLNotAccepted",
			Method:   http.MethodGet,
			Accept:   "application/json",
			Mode:     "navigate",
			Dest:     "document",
			Expected: http.StatusFound,
		},
		{
			Name:     "ShouldReturnUnauthorizedForFetchWithAcceptWildcard",
			Method:   http.MethodGet,
			Accept:   "*/*",
			Mode:     "cors",
			Dest:     "empty",
			Expected: http.StatusUnauthorized,
		},
		{
			Name:     "ShouldReturnUnauthorizedForSameOriginFetch",
			Method:   http.MethodGet,
			Accept:   "text/html",
			Mode:     "same-origin",
			Dest:     "empty",
			Expected: http.StatusUnauthorized,
		},
		{
			Name:     "ShouldReturnUnauthorizedForScript",
			Method:   http.MethodGet,
			Accept:   "*/*",
			Mode:     "no-cors",
			Dest:     "script",
			Expected: http.StatusUnauthorized,
		},
		{
			Name:     "ShouldReturnUnauthorizedForWebSocket",
			Method:   http.MethodGet,
			Accept:   "*/*",
			Mode:     "websocket",
			Dest:     "websocket",
			Expected: http.StatusUnauthorized,
		},
		{
			Name:     "ShouldReturnUnauthorizedForIFrameNavigate",
			Method:   http.MethodGet,
			Accept:   "text/html",
			Mode:     "navigate",
			Dest:     "iframe",
			Expected: http.StatusUnauthorized,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			if tc.Accept != "" {
				mock.Ctx.Request.Header.Set(headers.Accept, tc.Accept)
			}

			if tc.XHR {
				mock.Ctx.Request.Header.Set("X-Requested-With", "XMLHttpRequest")
			}

			if tc.Mode != "" {
				mock.Ctx.Request.Header.Set("Sec-Fetch-Mode", tc.Mode)
			}

			if tc.Dest != "" {
				mock.Ctx.Request.Header.Set("Sec-Fetch-Dest", tc.Dest)
			}

			assert.Equal(t, tc.Expected, getAuthzRedirectStatusCode(mock.Ctx, tc.Method))
		})
	}
}

func TestDoAuthzRedirect(t *testing.T) {
	testCases := []struct {
		Name         string
		Method       string
		StatusCode   int
		Expected     int
		ExpectedBody string
	}{
		{
			Name:         "ShouldRedirectWithBodyForGet",
			Method:       http.MethodGet,
			StatusCode:   http.StatusFound,
			Expected:     http.StatusFound,
			ExpectedBody: "<a href=\"https://auth.example.com/?rd=https%3A%2F%2Fapp.example.com\">302 Found</a>",
		},
		{
			Name:         "ShouldRedirectWithBodyForPost",
			Method:       http.MethodPost,
			StatusCode:   http.StatusSeeOther,
			Expected:     http.StatusSeeOther,
			ExpectedBody: "<a href=\"https://auth.example.com/?rd=https%3A%2F%2Fapp.example.com\">303 See Other</a>",
		},
		{
			Name:       "ShouldRedirectWithoutBodyForHead",
			Method:     http.MethodHead,
			StatusCode: http.StatusFound,
			Expected:   http.StatusFound,
		},
		{
			Name:       "ShouldRedirectWithoutBodyForHeadWithUnauthorized",
			Method:     http.MethodHead,
			StatusCode: http.StatusUnauthorized,
			Expected:   http.StatusUnauthorized,
		},
		{
			Name:         "ShouldRedirectWithBodyForUnauthorized",
			Method:       http.MethodGet,
			StatusCode:   http.StatusUnauthorized,
			Expected:     http.StatusUnauthorized,
			ExpectedBody: "<a href=\"https://auth.example.com/?rd=https%3A%2F%2Fapp.example.com\">401 Unauthorized</a>",
		},
	}

	redirectionURL, err := url.ParseRequestURI("https://auth.example.com/?rd=https%3A%2F%2Fapp.example.com")
	require.NoError(t, err)

	targetURL, err := url.ParseRequestURI("https://app.example.com")
	require.NoError(t, err)

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			authn := &Authn{
				Username: "john",
				Method:   friendlyMethod(tc.Method),
				Object:   authorization.NewObject(targetURL, tc.Method),
			}

			doAuthzRedirect(mock.Ctx, authn, redirectionURL, tc.StatusCode)

			assert.Equal(t, tc.Expected, mock.Ctx.Response.StatusCode())
			assert.Equal(t, redirectionURL.String(), mock.Ctx.Response.Header().Get(headers.Location))
			assert.Equal(t, tc.ExpectedBody, string(mock.Ctx.Response.Body()))
		})
	}
}

func TestGetSafeAutheliaURL(t *testing.T) {
	testCases := []struct {
		Name     string
		Have     string
		Domain   string
		Expected string
		Error    string
	}{
		{
			Name:     "ShouldAllowExactDomainMatch",
			Have:     "https://example.com",
			Domain:   "example.com",
			Expected: "https://example.com",
		},
		{
			Name:     "ShouldAllowSubdomain",
			Have:     "https://auth.example.com",
			Domain:   "example.com",
			Expected: "https://auth.example.com",
		},
		{
			Name:     "ShouldAllowDeepSubdomain",
			Have:     "https://auth.internal.example.com/path",
			Domain:   "example.com",
			Expected: "https://auth.internal.example.com/path",
		},
		{
			Name:     "ShouldAllowDomainWithLeadingPeriod",
			Have:     "https://auth.example.com",
			Domain:   ".example.com",
			Expected: "https://auth.example.com",
		},
		{
			Name:     "ShouldAllowMismatchedCase",
			Have:     "https://AUTH.Example.COM",
			Domain:   "example.com",
			Expected: "https://AUTH.Example.COM",
		},
		{
			Name:     "ShouldAllowPort",
			Have:     "https://auth.example.com:9091/",
			Domain:   "example.com",
			Expected: "https://auth.example.com:9091/",
		},
		{
			Name:     "ShouldAllowUppercaseScheme",
			Have:     "HTTPS://auth.example.com",
			Domain:   "example.com",
			Expected: "https://auth.example.com",
		},
		{
			Name:   "ShouldNotAllowSecureWebSocketScheme",
			Have:   "wss://auth.example.com",
			Domain: "example.com",
			Error:  "authelia url 'wss://auth.example.com' is not valid as the url has one or more invalid parts",
		},
		{
			Name:   "ShouldNotAllowUsername",
			Have:   "https://user@auth.example.com",
			Domain: "example.com",
			Error:  "authelia url 'https://user@auth.example.com' is not valid as the url has one or more invalid parts",
		},
		{ //nolint:gosec // Test Credentials.
			Name:   "ShouldNotAllowUsernameAndPasswordAndShouldRedactPassword",
			Have:   "https://user:secret@auth.example.com",
			Domain: "example.com",
			Error:  "authelia url 'https://user:xxxxx@auth.example.com' is not valid as the url has one or more invalid parts",
		},
		{
			Name:   "ShouldNotAllowEmptyUserinfo",
			Have:   "https://@auth.example.com",
			Domain: "example.com",
			Error:  "authelia url 'https://@auth.example.com' is not valid as the url has one or more invalid parts",
		},
		{
			Name:   "ShouldNotAllowInsecureScheme",
			Have:   "http://auth.example.com",
			Domain: "example.com",
			Error:  "authelia url 'http://auth.example.com' is not valid as the url has one or more invalid parts",
		},
		{
			Name:   "ShouldNotAllowInsecureWebSocketScheme",
			Have:   "ws://auth.example.com",
			Domain: "example.com",
			Error:  "authelia url 'ws://auth.example.com' is not valid as the url has one or more invalid parts",
		},
		{
			Name:   "ShouldReportDomainMismatchBeforeInvalidParts",
			Have:   "http://user@auth.example.org",
			Domain: "example.com",
			Error:  "authelia url 'http://user@auth.example.org' is not valid for detected domain 'example.com' as the url does not have the domain as a suffix",
		},
		{
			Name:   "ShouldNotAllowEmptyScheme",
			Have:   "//auth.example.com",
			Domain: "example.com",
			Error:  "authelia url '//auth.example.com' is not valid as the url has one or more invalid parts",
		},
		{
			Name:   "ShouldNotAllowDifferentDomain",
			Have:   "https://auth.example.org",
			Domain: "example.com",
			Error:  "authelia url 'https://auth.example.org' is not valid for detected domain 'example.com' as the url does not have the domain as a suffix",
		},
		{
			Name:   "ShouldNotAllowSuffixWithoutPeriodBoundary",
			Have:   "https://notexample.com",
			Domain: "example.com",
			Error:  "authelia url 'https://notexample.com' is not valid for detected domain 'example.com' as the url does not have the domain as a suffix",
		},
		{
			Name:   "ShouldNotAllowParentDomain",
			Have:   "https://example.com",
			Domain: "auth.example.com",
			Error:  "authelia url 'https://example.com' is not valid for detected domain 'auth.example.com' as the url does not have the domain as a suffix",
		},
		{
			Name:   "ShouldNotAllowDomainInPath",
			Have:   "https://auth.example.org/example.com",
			Domain: "example.com",
			Error:  "authelia url 'https://auth.example.org/example.com' is not valid for detected domain 'example.com' as the url does not have the domain as a suffix",
		},
		{
			Name:   "ShouldNotAllowEmptyDomain",
			Have:   "https://auth.example.com",
			Domain: "",
			Error:  "authelia url 'https://auth.example.com' is not valid for detected domain '' as the url does not have the domain as a suffix",
		},
		{
			Name:   "ShouldNotAllowEmptyHost",
			Have:   "https:///path",
			Domain: "example.com",
			Error:  "authelia url 'https:///path' is not valid for detected domain 'example.com' as the url does not have the domain as a suffix",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			have, err := url.Parse(tc.Have)
			require.NoError(t, err)

			actual, err := getSafeAutheliaURL(have, tc.Domain)

			if tc.Error == "" {
				assert.NoError(t, err)
				require.NotNil(t, actual)
				assert.Equal(t, tc.Expected, actual.String())
				assert.Same(t, have, actual)
			} else {
				assert.EqualError(t, err, tc.Error)
				assert.Nil(t, actual)
			}
		})
	}
}

func TestAuthzHeaderValue(t *testing.T) {
	testCases := []struct {
		Name     string
		Have     any
		Expected string
	}{
		{
			Name:     "ShouldHandleNil",
			Have:     nil,
			Expected: "",
		},
		{
			Name:     "ShouldHandleString",
			Have:     "john",
			Expected: "john",
		},
		{
			Name:     "ShouldJoinStringSlice",
			Have:     []string{"admins", "dev"},
			Expected: "admins,dev",
		},
		{
			Name:     "ShouldJoinEmptyStringSlice",
			Have:     []string{},
			Expected: "",
		},
		{
			Name:     "ShouldJoinAnySliceOfStrings",
			Have:     []any{"admins", "dev"},
			Expected: "admins,dev",
		},
		{
			Name:     "ShouldJoinAnySliceOfMixedValues",
			Have:     []any{"admins", 5, true, nil, 1.5},
			Expected: "admins,5,true,,1.5",
		},
		{
			Name:     "ShouldHandleBool",
			Have:     false,
			Expected: "false",
		},
		{
			Name:     "ShouldHandleInt",
			Have:     10000000,
			Expected: "10000000",
		},
		{
			Name:     "ShouldHandleInt64",
			Have:     int64(-5),
			Expected: "-5",
		},
		{
			Name:     "ShouldHandleUint",
			Have:     uint(5),
			Expected: "5",
		},
		{
			Name:     "ShouldHandleFloat64WithoutScientificNotation",
			Have:     float64(10000000),
			Expected: "10000000",
		},
		{
			Name:     "ShouldHandleFloat64WithFraction",
			Have:     1.5,
			Expected: "1.5",
		},
		{
			Name:     "ShouldHandleFloat32",
			Have:     float32(1.5),
			Expected: "1.5",
		},
		{
			Name:     "ShouldHandleTime",
			Have:     time.Date(2026, 9, 12, 17, 0, 0, 0, time.UTC),
			Expected: "2026-09-12T17:00:00Z",
		},
		{
			Name:     "ShouldFallbackToDefaultFormatting",
			Have:     map[string]string{"abc": "123"},
			Expected: "map[abc:123]",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, authzHeaderValue(tc.Have))
		})
	}
}

func TestAuthzHeadersRequireExtendedUserDetails(t *testing.T) {
	testCases := []struct {
		Name     string
		Have     []AuthzHeader
		Expected bool
	}{
		{
			Name:     "ShouldNotRequireExtendedForNoHeaders",
			Have:     nil,
			Expected: false,
		},
		{
			Name: "ShouldNotRequireExtendedForDefaultHeaders",
			Have: []AuthzHeader{
				{Key: schema.HeaderRemoteUser, Attribute: expression.AttributeUserUsername},
				{Key: schema.HeaderRemoteGroups, Attribute: expression.AttributeUserGroups},
				{Key: schema.HeaderRemoteName, Attribute: expression.AttributeUserDisplayName},
				{Key: schema.HeaderRemoteEmail, Attribute: expression.AttributeUserEmail},
			},
			Expected: false,
		},
		{
			Name: "ShouldNotRequireExtendedForOtherSessionAttributes",
			Have: []AuthzHeader{
				{Key: "Remote-Emails", Attribute: expression.AttributeUserEmails},
				{Key: "Remote-Emails-Extra", Attribute: expression.AttributeUserEmailsExtra},
				{Key: "Remote-Email-Verified", Attribute: expression.AttributeUserEmailVerified},
				{Key: "Remote-Updated-At", Attribute: expression.AttributeUserUpdatedAt},
			},
			Expected: false,
		},
		{
			Name: "ShouldRequireExtendedForStandardExtendedAttribute",
			Have: []AuthzHeader{
				{Key: schema.HeaderRemoteUser, Attribute: expression.AttributeUserUsername},
				{Key: "Remote-Given-Name", Attribute: expression.AttributeUserGivenName},
			},
			Expected: true,
		},
		{
			Name: "ShouldRequireExtendedForCustomAttribute",
			Have: []AuthzHeader{
				{Key: "Remote-Teams", Attribute: "teams"},
			},
			Expected: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, authzHeadersRequireExtendedUserDetails(tc.Have))
		})
	}
}

func TestRedactedURL(t *testing.T) {
	testCases := []struct {
		name     string
		have     *url.URL
		expected string
	}{
		{"ShouldReturnEmptyForNil", nil, ""},
		{"ShouldNotChangeWithoutCredentials", &url.URL{Scheme: "https", Host: "e.com", Path: "/a", RawQuery: "x=1"}, "https://e.com/a?x=1"},
		{"ShouldRedactUserInfo", &url.URL{Scheme: "https", User: url.UserPassword("u", "pw"), Host: "e.com"}, "https://u:xxxxx@e.com"},
		{"ShouldRedactQueryValue", &url.URL{Scheme: "https", Host: "e.com", RawQuery: "rd=https%3A%2F%2Fu%3Apw%40a.com%2F"}, "https://e.com?rd=https%3A%2F%2Fu%3Axxxxx%40a.com%2F"},
		{"ShouldRedactEachQueryValue", &url.URL{Scheme: "https", Host: "e.com", RawQuery: "a=https%3A%2F%2Fu%3Apw%40a.com&a=https%3A%2F%2Fv%3Apw%40b.com"}, "https://e.com?a=https%3A%2F%2Fu%3Axxxxx%40a.com&a=https%3A%2F%2Fv%3Axxxxx%40b.com"},
		{"ShouldRemoveUserInfoFromUnparsableQueryValue", &url.URL{Scheme: "https", Host: "e.com", RawQuery: "rd=https%3A%2F%2Fu%3Apw%40a.com%2F%25zz"}, "https://e.com?rd=https%3A%2F%2Fa.com%2F%25zz"},
		{"ShouldRemoveUserInfoFromUnparsableSchemeRelativeQueryValue", &url.URL{Scheme: "https", Host: "e.com", RawQuery: "rd=%2F%2Fu%3Apw%40a.com%2F%25zz"}, "https://e.com?rd=%2F%2Fa.com%2F%25zz"},
		{"ShouldRedactUserInfoAndQueryValue", &url.URL{Scheme: "https", User: url.UserPassword("u", "pw"), Host: "e.com", RawQuery: "rd=https%3A%2F%2Fv%3Apw%40a.com"}, "https://u:xxxxx@e.com?rd=https%3A%2F%2Fv%3Axxxxx%40a.com"},
		{"ShouldOnlyRedactMatchingQueryValues", &url.URL{Scheme: "https", Host: "e.com", RawQuery: "a=1&rd=https%3A%2F%2Fu%3Apw%40a.com&b=2"}, "https://e.com?a=1&b=2&rd=https%3A%2F%2Fu%3Axxxxx%40a.com"},
		{"ShouldNotChangeQueryValueWithAtButNoUserInfo", &url.URL{Scheme: "https", Host: "e.com", RawQuery: "email=a%40b.com"}, "https://e.com?email=a%40b.com"},
		{"ShouldRedactParsableSchemeRelativeQueryValue", &url.URL{Scheme: "https", Host: "e.com", RawQuery: "rd=%2F%2Fu%3Apw%40a.com%2F"}, "https://e.com?rd=%2F%2Fu%3Axxxxx%40a.com%2F"},
		{"ShouldSortQueryKeys", &url.URL{Scheme: "https", Host: "e.com", RawQuery: "b=2&a=1"}, "https://e.com?a=1&b=2"},
		{"ShouldNotMaskUsernameWithoutPassword", &url.URL{Scheme: "https", User: url.User("token"), Host: "e.com"}, "https://token@e.com"},
		{"ShouldDropMalformedQueryPairs", &url.URL{Scheme: "https", Host: "e.com", RawQuery: "a=1&b=%zz"}, "https://e.com?a=1"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, redactedURL(tc.have))
		})
	}
}

func TestRedactedURIString(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected string
	}{
		{"ShouldRedactParsable", "https://u:pw@a.com/", "https://u:xxxxx@a.com/"},
		{"ShouldRemoveUserInfoFromUnparsable", "https://u:pw@a.com/%zz", "https://a.com/%zz"},
		{"ShouldRemoveUserInfoFromUnparsableSchemeRelative", "//u:pw@a.com/%zz", "//a.com/%zz"},
		{"ShouldNotChangeUnparsableAbsolutePath", "/a@b/%zz", "/a@b/%zz"},
		{"ShouldReturnEmptyForEmpty", "", ""},
		{"ShouldNotChangeAtInPath", "https://a.com/x@y", "https://a.com/x@y"},
		{"ShouldRedactSchemeRelativeParsable", "//u:pw@a.com/", "//u:xxxxx@a.com/"},
		{"ShouldRemoveUserInfoWithAtInPasswordUnparsable", "https://u:p@ss@a.com/%zz", "https://a.com/%zz"},
		{"ShouldRemoveUsernameOnlyUnparsable", "https://u@a.com/%zz", "https://a.com/%zz"},
		{"ShouldKeepPortUnparsable", "https://u:pw@a.com:8443/%zz", "https://a.com:8443/%zz"},
		{"ShouldNotStripAtInPathOrQueryUnparsable", "https://a.com/%zz?e=a@b", "https://a.com/%zz?e=a@b"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, redactedURIString(tc.have))
		})
	}
}

func TestRedactedURLDoesNotMutateInput(t *testing.T) {
	have := &url.URL{Scheme: "https", User: url.UserPassword("u", "pw"), Host: "e.com", RawQuery: "rd=https%3A%2F%2Fu%3Apw%40a.com"}

	redactedURL(have)

	assert.Equal(t, "rd=https%3A%2F%2Fu%3Apw%40a.com", have.RawQuery)

	password, ok := have.User.Password()

	assert.True(t, ok)
	assert.Equal(t, "pw", password)
}
