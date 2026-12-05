// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"io"
	"net/http"
	"strings"

	"github.com/stretchr/testify/suite"
	"github.com/valyala/fasthttp"
)

// ForwardedHeadersScenario sends forged X-Forwarded-Proto and X-Forwarded-Host headers straight to the backend, which
// must reject them in the templated documents and OpenID Connect discovery rather than render them.
type ForwardedHeadersScenario struct {
	suite.Suite

	client *http.Client
}

func NewForwardedHeadersScenario() *ForwardedHeadersScenario {
	return &ForwardedHeadersScenario{}
}

var forwardedHeadersForged = []struct {
	name, proto, host string
}{
	{"HostMarkup", "https", `other.example.net"><b>`},
	{"HostMarkupWithinTheCookieDomain", "https", `x"><b>.example.com`},
	{"HostSingleQuote", "https", "other.example.net' }, { url: 'https://other.example.net"},
	{"HostUserinfo", "https", "other.example.net@login.example.com:8080"},
	{"HostPath", "https", "other.example.net/login.example.com:8080"},
	{"SchemeMarkup", `https"><meta http-equiv="refresh" content="0;url=https://other.example.net">`, "login.example.com:8080"},
}

func (s *ForwardedHeadersScenario) SetupSuite() {
	s.client = NewHTTPClient()
}

func (s *ForwardedHeadersScenario) TestShouldRejectForgedHeadersAtTheBackend() {
	paths := []string{"/", "/api/", "/api/openapi.yml"}

	for _, path := range paths {
		s.Run("ValidHeaders"+path, func() {
			status, headers, _ := s.get(AutheliaBaseURL+path, "https", "login.example.com:8080")

			s.Equal(fasthttp.StatusOK, status)

			if path != "/api/openapi.yml" {
				s.Equal("no-store", headers.Get(fasthttp.HeaderCacheControl))
			}
		})
	}

	for _, tc := range forwardedHeadersForged {
		for _, path := range paths {
			s.Run(tc.name+path, func() {
				status, _, body := s.get(AutheliaBaseURL+path, tc.proto, tc.host)

				s.Equal(fasthttp.StatusBadRequest, status)
				s.Equal("400 Bad Request", string(body))
			})
		}

		s.Run(tc.name+"/.well-known/openid-configuration", func() {
			status, _, body := s.get(AutheliaBaseURL+"/.well-known/openid-configuration", tc.proto, tc.host)

			s.NotEqual(fasthttp.StatusOK, status)
			s.NotContains(string(body), "other.example.net")
			s.NotContains(string(body), "<b>")
		})
	}
}

func (s *ForwardedHeadersScenario) get(uri, proto, host string) (status int, headers http.Header, body []byte) {
	req, err := http.NewRequest(fasthttp.MethodGet, uri, nil)
	s.Require().NoError(err)

	req.Header.Set(fasthttp.HeaderXForwardedProto, proto)
	req.Header.Set(fasthttp.HeaderXForwardedHost, host)

	resp, err := s.client.Do(req)
	s.Require().NoError(err)

	defer resp.Body.Close()

	body, err = io.ReadAll(resp.Body)
	s.Require().NoError(err)

	return resp.StatusCode, resp.Header, []byte(strings.TrimSpace(string(body)))
}
