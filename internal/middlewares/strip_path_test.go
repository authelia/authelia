// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStripPath(t *testing.T) {
	testCases := []struct {
		name        string
		path        string
		uri         string
		expected    string
		expectedRaw string
		expectedURI string
	}{
		{
			"ShouldHandleEmpty",
			"",
			"",
			"",
			"",
			"",
		},
		{
			"ShouldHandleSingleSlash",
			"/",
			"",
			"",
			"",
			"",
		},
		{
			"ShouldHandleAuthPathNoPath",
			"/auth",
			"/",
			"",
			"",
			"/",
		},
		{
			"ShouldHandleAuthPathNoPathQuery",
			"/auth",
			"/?rd=abc",
			"",
			"",
			"/?rd=abc",
		},
		{
			"ShouldHandleAuthPathNoPathQueryNoSlash",
			"/auth",
			"?rd=abc",
			"",
			"",
			"/?rd=abc",
		},
		{
			"ShouldHandleAuthPath",
			"/auth",
			"/auth",
			"/auth",
			"/auth",
			"/",
		},
		{
			"ShouldHandleAuthSubPath",
			"/auth",
			"/auth/example",
			"/auth",
			"/auth/example",
			"/example",
		},
		{
			"ShouldHandleAuthSubPathQuery",
			"/auth",
			"/auth?rd=123",
			"/auth",
			"/auth?rd=123",
			"/?rd=123",
		},
		{
			"ShouldHandleAuthSubPathQueryWithTrailingSlash",
			"/auth",
			"/auth/?rd=123",
			"/auth",
			"/auth/?rd=123",
			"/?rd=123",
		},
		{
			"ShouldHandleShortSubPath",
			"/a",
			"/api/example",
			"",
			"",
			"/api/example",
		},
		{
			"ShouldHandleShortSubPathQuery",
			"/a",
			"/api/example?rd=123",
			"",
			"",
			"/api/example?rd=123",
		},
		{
			"ShouldHandleShortSubPathQueryWithTrailingSlash",
			"/a",
			"/api/example/?rd=123",
			"",
			"",
			"/api/example/?rd=123",
		},
		{
			"ShouldHandleAuthPathNoLeadingSlash",
			"auth",
			"/auth",
			"/auth",
			"/auth",
			"/",
		},
		{
			"ShouldHandleAuthSubPathNoLeadingSlash",
			"auth",
			"/auth/example",
			"/auth",
			"/auth/example",
			"/example",
		},
		{
			"ShouldHandleEncodedSlash",
			"/authelia",
			"/authelia/api/a%2Fb",
			"/authelia",
			"/authelia/api/a%2Fb",
			"/api/a%2Fb",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				next     http.Handler
				captured *http.Request
			)

			if tc.path != "" && tc.path != "/" {
				next = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					captured = r
				})
			}

			handler := StripPath(tc.path)(next)

			if tc.path == "" || tc.path == "/" {
				assert.Nil(t, handler)

				return
			}

			u, err := url.Parse(tc.uri)
			require.NoError(t, err)

			r := WithRequestState(&http.Request{Method: http.MethodGet, URL: u, RequestURI: tc.uri, Header: http.Header{}})

			handler.ServeHTTP(NewResponse(), r)

			require.NotNil(t, captured)

			baseURL := UserValue(captured, UserValueKeyBaseURL)
			rawURI := UserValue(captured, UserValueKeyRawURI)

			if tc.expected == "" {
				assert.Nil(t, baseURL)
			} else {
				assert.Equal(t, tc.expected, baseURL)
			}

			if tc.expectedRaw == "" {
				assert.Nil(t, rawURI)
			} else {
				assert.Equal(t, tc.expectedRaw, rawURI)
			}

			assert.Equal(t, tc.expectedURI, requestURI(captured))

			expected := u

			if tc.expected != "" {
				expected, err = url.ParseRequestURI(tc.expectedURI)
				require.NoError(t, err)
			}

			require.NotNil(t, captured.URL)

			assert.Equal(t, expected.Path, captured.URL.Path)
			assert.Equal(t, expected.RawPath, captured.URL.RawPath)
			assert.Equal(t, expected.RawQuery, captured.URL.RawQuery)
		})
	}
}

func TestStripPathShouldPreserveEncodedSlashInURL(t *testing.T) {
	var captured *http.Request

	handler := StripPath("/authelia")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = r
	}))

	u, err := url.Parse("/authelia/api/a%2Fb")
	require.NoError(t, err)

	handler.ServeHTTP(NewResponse(), WithRequestState(&http.Request{Method: http.MethodGet, URL: u, RequestURI: "/authelia/api/a%2Fb", Header: http.Header{}}))

	require.NotNil(t, captured)
	require.NotNil(t, captured.URL)

	assert.Equal(t, "/api/a/b", captured.URL.Path)
	assert.Equal(t, "/api/a%2Fb", captured.URL.RawPath)
	assert.Equal(t, "/api/a%2Fb", captured.URL.EscapedPath())
}
