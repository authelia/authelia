// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
)

const (
	oidcGracePeriodClientID    = "refresh-token-grace"
	oidcGracePeriodRedirectURI = "https://oidc.example.com:8080/oauth2/callback"
	oidcGracePeriodDuration    = 10 * time.Second
)

type OIDCRefreshTokenGracePeriodScenario struct {
	suite.Suite

	client *http.Client
}

func NewOIDCRefreshTokenGracePeriodScenario() *OIDCRefreshTokenGracePeriodScenario {
	return &OIDCRefreshTokenGracePeriodScenario{}
}

func (s *OIDCRefreshTokenGracePeriodScenario) SetupSuite() {
	jar, err := cookiejar.New(nil)
	s.Require().NoError(err)

	s.client = NewHTTPClient()
	s.client.Jar = jar

	s.postJSON("/api/firstfactor", map[string]any{"username": testUsername, "password": testPassword, "keepMeLoggedIn": false})
}

func (s *OIDCRefreshTokenGracePeriodScenario) postJSON(path string, body map[string]any) (data map[string]any) {
	raw, err := json.Marshal(body)
	s.Require().NoError(err)

	req, err := http.NewRequest(http.MethodPost, LoginBaseURL+path, bytes.NewReader(raw))
	s.Require().NoError(err)

	req.Header.Set("Content-Type", "application/json")

	for _, cookie := range s.client.Jar.Cookies(req.URL) {
		if strings.HasSuffix(cookie.Name, session.CookieNameSuffixCSRFToken) {
			req.Header.Set("X-CSRF-Token", cookie.Value)
		}
	}

	resp, err := s.client.Do(req)
	s.Require().NoError(err)

	defer resp.Body.Close()

	s.Require().Equal(http.StatusOK, resp.StatusCode, path)

	var response struct {
		Status string         `json:"status"`
		Data   map[string]any `json:"data"`
	}

	s.Require().NoError(json.NewDecoder(resp.Body).Decode(&response))
	s.Require().Equal("OK", response.Status, path)

	return response.Data
}

func (s *OIDCRefreshTokenGracePeriodScenario) location(uri string) (location *url.URL) {
	resp, err := s.client.Get(uri)
	s.Require().NoError(err)

	defer resp.Body.Close()

	location, err = resp.Location()
	s.Require().NoError(err, "status %d", resp.StatusCode)

	return location
}

func (s *OIDCRefreshTokenGracePeriodScenario) token(form url.Values) (status int, body map[string]any, err error) {
	form.Set("client_id", oidcGracePeriodClientID)
	form.Set("client_secret", "foobar")

	resp, err := s.client.PostForm(LoginBaseURL+"/api/oidc/token", form)
	if err != nil {
		return 0, nil, err
	}

	defer resp.Body.Close()

	return resp.StatusCode, body, json.NewDecoder(resp.Body).Decode(&body)
}

func (s *OIDCRefreshTokenGracePeriodScenario) authorize() (refreshToken string) {
	location := s.location(fmt.Sprintf("%s/api/oidc/authorization?%s", LoginBaseURL, url.Values{
		"client_id":     {oidcGracePeriodClientID},
		"redirect_uri":  {oidcGracePeriodRedirectURI},
		"response_type": {"code"},
		"scope":         {oidc.ScopeOpenID + " " + oidc.ScopeOfflineAccess},
		"state":         {"a-sufficiently-long-state"},
	}.Encode()))

	flowID := location.Query().Get("flow_id")
	s.Require().NotEmpty(flowID, location.String())

	data := s.postJSON("/api/oidc/consent", map[string]any{"flow_id": flowID, "client_id": oidcGracePeriodClientID, "consent": true})

	redirectURI, ok := data["redirect_uri"].(string)
	s.Require().True(ok, data)

	location = s.location(redirectURI)

	code := location.Query().Get("code")
	s.Require().NotEmpty(code, location.String())

	status, body, err := s.token(url.Values{"grant_type": {oidc.GrantTypeAuthorizationCode}, "code": {code}, "redirect_uri": {oidcGracePeriodRedirectURI}})
	s.Require().NoError(err)

	return s.requireRefreshToken(status, body)
}

func (s *OIDCRefreshTokenGracePeriodScenario) refresh(refreshToken string) (status int, body map[string]any, err error) {
	return s.token(url.Values{"grant_type": {oidc.GrantTypeRefreshToken}, "refresh_token": {refreshToken}})
}

func (s *OIDCRefreshTokenGracePeriodScenario) requireRefreshToken(status int, body map[string]any) (refreshToken string) {
	s.Require().Equal(http.StatusOK, status, body)

	refreshToken, ok := body["refresh_token"].(string)
	s.Require().True(ok, body)

	return refreshToken
}

func (s *OIDCRefreshTokenGracePeriodScenario) mustRefresh(refreshToken string) (next string) {
	status, body, err := s.refresh(refreshToken)
	s.Require().NoError(err)

	return s.requireRefreshToken(status, body)
}

func (s *OIDCRefreshTokenGracePeriodScenario) assertInvalidGrant(refreshToken string) {
	status, body, err := s.refresh(refreshToken)
	s.Require().NoError(err)

	s.Equal(http.StatusBadRequest, status, body)
	s.Equal("invalid_grant", body["error"], body)
}

func (s *OIDCRefreshTokenGracePeriodScenario) TestShouldRetryWithinGracePeriodAndRevokeGrantAfterIt() {
	original := s.authorize()

	first := s.mustRefresh(original)
	rotated := time.Now()
	second := s.mustRefresh(original)

	s.NotEqual(first, second)

	first, second = s.mustRefresh(first), s.mustRefresh(second)

	time.Sleep(time.Until(rotated.Add(oidcGracePeriodDuration + time.Second)))

	s.assertInvalidGrant(original)
	s.assertInvalidGrant(first)
	s.assertInvalidGrant(second)
}

func (s *OIDCRefreshTokenGracePeriodScenario) TestShouldAcceptConcurrentRequestsWithinGracePeriod() {
	const (
		rounds   = 3
		requests = 4
	)

	for range rounds {
		original := s.authorize()

		type result struct {
			status int
			body   map[string]any
			err    error
		}

		results := make([]result, requests)

		var wg sync.WaitGroup

		for i := range results {
			wg.Go(func() {
				r := &results[i]

				for range 3 {
					if r.status, r.body, r.err = s.refresh(original); r.err != nil || r.body["error"] != "invalid_request" {
						return
					}
				}
			})
		}

		wg.Wait()

		issued := map[string]struct{}{}

		for _, r := range results {
			s.Require().NoError(r.err)

			issued[s.requireRefreshToken(r.status, r.body)] = struct{}{}
		}

		s.Len(issued, requests)
	}
}

func TestRunOIDCRefreshTokenGracePeriod(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewOIDCRefreshTokenGracePeriodScenario())
}
