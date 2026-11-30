// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"fmt"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/suite"
)

// WARNING: This scenario is intended to be used with TLS enabled in the authelia backend.

type BackendProtectionScenario struct {
	suite.Suite

	client *http.Client
}

func NewBackendProtectionScenario() *BackendProtectionScenario {
	return &BackendProtectionScenario{}
}

func (s *BackendProtectionScenario) SetupSuite() {
	s.client = &http.Client{
		Transport: NewHTTPTransport(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func (s *BackendProtectionScenario) AssertRequestStatusCode(method, url string, expectedStatusCode int) {
	s.Run(fmt.Sprintf("%s/%s", method, url), func() {
		req, err := http.NewRequest(method, url, nil)
		s.Assert().NoError(err)

		res, err := s.client.Do(req)

		s.Assert().NoError(err)
		s.Assert().Equal(expectedStatusCode, res.StatusCode)
	})
}

func (s *BackendProtectionScenario) AssertRequestStatusCodeBody(method, url, body string, expectedStatusCode int) {
	s.Run(fmt.Sprintf("%s/%s", method, url), func() {
		req, err := http.NewRequest(method, url, nil)
		s.Assert().NoError(err)

		res, err := s.client.Do(req)

		s.Assert().NoError(err)

		s.Assert().Equal(expectedStatusCode, res.StatusCode)

		data, err := io.ReadAll(res.Body)
		s.Require().NoError(err)
		s.Assert().Equal(body, string(data))
	})
}

func (s *BackendProtectionScenario) TestProtectionOfBackendEndpoints() {
	s.AssertRequestStatusCode(http.MethodGet, fmt.Sprintf("%s/api/secondfactor/totp", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodPost, fmt.Sprintf("%s/api/secondfactor/totp", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodDelete, fmt.Sprintf("%s/api/secondfactor/totp", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodGet, fmt.Sprintf("%s/api/secondfactor/totp/register", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodPut, fmt.Sprintf("%s/api/secondfactor/totp/register", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodPost, fmt.Sprintf("%s/api/secondfactor/totp/register", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodDelete, fmt.Sprintf("%s/api/secondfactor/totp/register", AutheliaBaseURL), http.StatusForbidden)

	s.AssertRequestStatusCode(http.MethodGet, fmt.Sprintf("%s/api/secondfactor/webauthn", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodPost, fmt.Sprintf("%s/api/secondfactor/webauthn", AutheliaBaseURL), http.StatusForbidden)

	s.AssertRequestStatusCode(http.MethodGet, fmt.Sprintf("%s/api/secondfactor/webauthn/credentials", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodPut, fmt.Sprintf("%s/api/secondfactor/webauthn/credential/register", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodPost, fmt.Sprintf("%s/api/secondfactor/webauthn/credential/register", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodPut, fmt.Sprintf("%s/api/secondfactor/webauthn/credential/1", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodDelete, fmt.Sprintf("%s/api/secondfactor/webauthn/credential/1", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodPost, fmt.Sprintf("%s/api/user/info/2fa_method", AutheliaBaseURL), http.StatusForbidden)

	s.AssertRequestStatusCode(http.MethodGet, fmt.Sprintf("%s/api/user/info", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodGet, fmt.Sprintf("%s/api/user/session/elevation", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodPost, fmt.Sprintf("%s/api/user/session/elevation", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCode(http.MethodPut, fmt.Sprintf("%s/api/user/session/elevation", AutheliaBaseURL), http.StatusForbidden)
	s.AssertRequestStatusCodeBody(http.MethodDelete, fmt.Sprintf("%s/api/user/session/elevation/1", AutheliaBaseURL), `{"status":"KO","code":"operation_failed","message":"Operation failed."}`, http.StatusOK)
	s.AssertRequestStatusCode(http.MethodGet, fmt.Sprintf("%s/api/configuration", AutheliaBaseURL), http.StatusForbidden)
}

func (s *BackendProtectionScenario) TestInvalidEndpointsReturn404() {
	s.AssertRequestStatusCode(http.MethodGet, fmt.Sprintf("%s/api/not_existing", AutheliaBaseURL), http.StatusNotFound)
	s.AssertRequestStatusCode(http.MethodHead, fmt.Sprintf("%s/api/not_existing", AutheliaBaseURL), http.StatusNotFound)
	s.AssertRequestStatusCode(http.MethodPost, fmt.Sprintf("%s/api/not_existing", AutheliaBaseURL), http.StatusNotFound)

	s.AssertRequestStatusCode(http.MethodGet, fmt.Sprintf("%s/api/not_existing/second", AutheliaBaseURL), http.StatusNotFound)
	s.AssertRequestStatusCode(http.MethodHead, fmt.Sprintf("%s/api/not_existing/second", AutheliaBaseURL), http.StatusNotFound)
	s.AssertRequestStatusCode(http.MethodPost, fmt.Sprintf("%s/api/not_existing/second", AutheliaBaseURL), http.StatusNotFound)
}

func (s *BackendProtectionScenario) TestInvalidEndpointsReturn405() {
	s.AssertRequestStatusCode(http.MethodPut, fmt.Sprintf("%s/api/configuration", AutheliaBaseURL), http.StatusMethodNotAllowed)
}

func TestRunBackendProtection(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewBackendProtectionScenario())
}
