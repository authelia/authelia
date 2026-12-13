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

type ForwardedHeadersScenario struct {
	suite.Suite

	client *http.Client
}

func NewForwardedHeadersScenario() *ForwardedHeadersScenario {
	return &ForwardedHeadersScenario{}
}

func (s *ForwardedHeadersScenario) SetupSuite() {
	s.client = NewHTTPClient()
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
