// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/authelia/authelia/v4/internal/headers"
)

func NewRequestMethodScenario() *RequestMethodScenario {
	return &RequestMethodScenario{}
}

type RequestMethodScenario struct {
	suite.Suite

	client *http.Client
}

func (s *RequestMethodScenario) SetupSuite() {
	s.client = &http.Client{
		Transport: NewHTTPTransport(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func (s *RequestMethodScenario) TestShouldRespondWithAppropriateMethodNotAllowedHeaders() {
	testCases := []struct {
		name     string
		method   string
		uri      string
		expected []string
	}{
		{"RootPathShouldShowAllowedMethodsOnInvalidRequest", http.MethodPost, AutheliaBaseURL, []string{http.MethodGet, http.MethodHead, http.MethodOptions}},
		{"OpenAPISpecificationShouldShowAllowedMethodsOnInvalidRequest", http.MethodPost, fmt.Sprintf("%s/api/openapi.yml", AutheliaBaseURL), []string{http.MethodGet, http.MethodHead, http.MethodOptions}},
		{"LocalesShouldShowAllowedMethodsOnInvalidRequest", http.MethodPost, fmt.Sprintf("%s/locales/en/portal.json", AutheliaBaseURL), []string{http.MethodGet, http.MethodHead, http.MethodOptions}},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			req, err := http.NewRequest(tc.method, tc.uri, nil)
			s.Assert().NoError(err)

			res, err := s.client.Do(req)

			s.Assert().NoError(err)
			s.Assert().Equal(http.StatusMethodNotAllowed, res.StatusCode)
			s.Assert().Equal(strings.Join(tc.expected, ", "), res.Header.Get(headers.Allow))
		})
	}
}

func (s *RequestMethodScenario) TestShouldRespondWithAppropriateResponseWithMethodHEAD() {
	testCases := []struct {
		name                  string
		uri                   string
		expectedStatus        int
		expectedContentLength bool
	}{
		{"RootPathShouldShowContentLengthAndRespondOK", AutheliaBaseURL, http.StatusOK, true},
		{"OpenAPISpecShouldShowContentLengthAndRespondOK", fmt.Sprintf("%s/api/openapi.yml", AutheliaBaseURL), http.StatusOK, true},
		{"LocalesShouldShowContentLengthAndRespondOK", fmt.Sprintf("%s/locales/en/portal.json", AutheliaBaseURL), http.StatusOK, true},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			req, err := http.NewRequest(http.MethodHead, tc.uri, nil)
			s.Assert().NoError(err)

			res, err := s.client.Do(req)

			s.Assert().NoError(err)
			s.Assert().Equal(tc.expectedStatus, res.StatusCode)

			if tc.expectedContentLength {
				s.Assert().NotEqual(0, res.ContentLength)
			} else {
				s.Assert().Equal(0, res.ContentLength)
			}

			data, err := io.ReadAll(res.Body)

			s.Assert().NoError(err)
			s.Assert().Len(data, 0)
		})
	}
}

func TestRunRequestMethod(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewRequestMethodScenario())
}
