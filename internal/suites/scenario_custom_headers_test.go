// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

type CustomHeadersScenario struct {
	*RodSuite
}

func NewCustomHeadersScenario() *CustomHeadersScenario {
	return &CustomHeadersScenario{
		RodSuite: NewRodSuite(""),
	}
}

func (s *CustomHeadersScenario) SetupSuite() {
	browser, err := NewRodSession(RodSessionWithCredentials(s))
	if err != nil {
		log.Fatal(err)
	}

	s.RodSession = browser
}

func (s *CustomHeadersScenario) TearDownSuite() {
	err := s.Stop()
	if err != nil {
		log.Fatal(err)
	}
}

func (s *CustomHeadersScenario) SetupTest() {
	s.doSetupTest(HomeBaseURL)
}

func (s *CustomHeadersScenario) TearDownTest() {
	s.collectCoverage(s.Page)
	s.MustClose()
}

func (s *CustomHeadersScenario) TestShouldNotForwardCustomHeaderForUnauthenticatedUser() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	s.doVisit(s.T(), s.Context(ctx), fmt.Sprintf("%s/headers", PublicBaseURL))

	body, err := s.Context(ctx).Element("body")
	s.Assert().NoError(err)

	b, err := body.Text()
	s.Assert().NoError(err)
	s.Assert().NotContains(b, "john")
	s.Assert().NotContains(b, "admins")
	s.Assert().NotContains(b, "John Doe")
	s.Assert().NotContains(b, "john.doe@authelia.com")
}

type Headers struct {
	ForwardedEmail  []string `json:"Remote-Email"`
	ForwardedGroups []string `json:"Remote-Groups"`
	ForwardedName   []string `json:"Remote-Name"`
	ForwardedUser   []string `json:"Remote-User"`
}

type HeadersPayload struct {
	Headers Headers `json:"headers"`
}

func (s *CustomHeadersScenario) TestShouldForwardCustomHeaderForAuthenticatedUser() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	expectedGroups := []string{"dev", "admins"}

	targetURL := fmt.Sprintf("%s/headers", PublicBaseURL)
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, targetURL)
	s.verifyIsPublic(s.T(), s.Context(ctx))

	body, err := s.Context(ctx).Element("body")
	s.Assert().NoError(err)
	s.Assert().NotNil(body)

	content, err := body.Text()
	s.Assert().NoError(err)
	s.Assert().NotNil(content)

	payload := HeadersPayload{}
	s.Require().NoError(json.Unmarshal([]byte(content), &payload))

	s.Require().NotEmpty(payload.Headers.ForwardedUser)
	s.Require().NotEmpty(payload.Headers.ForwardedGroups)
	s.Require().NotEmpty(payload.Headers.ForwardedName)
	s.Require().NotEmpty(payload.Headers.ForwardedEmail)

	groups := strings.Split(payload.Headers.ForwardedGroups[0], ",")

	s.Assert().Equal("john", payload.Headers.ForwardedUser[0])
	s.Assert().Equal("John Doe", payload.Headers.ForwardedName[0])
	s.Assert().Equal("john.doe@authelia.com", payload.Headers.ForwardedEmail[0])

	for _, group := range expectedGroups {
		s.Assert().Contains(groups, group)
	}
}

func verifyForgedRemoteHeadersRemoved(t *testing.T) {
	t.Helper()

	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/headers", PublicBaseURL), nil)
	require.NoError(t, err)

	forged := []string{"Remote-User", "Remote-Groups", "Remote-Name", "Remote-Email"}

	for _, name := range forged {
		req.Header.Set(name, "forged")
	}

	// This header is not removed, which proves the backend received the headers of this request.
	req.Header.Set("X-Forged-Control", "forged")

	resp, err := NewHTTPClient().Do(req)
	require.NoError(t, err)

	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)

	body := struct {
		Headers map[string][]string `json:"headers"`
	}{}

	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	require.Equal(t, []string{"forged"}, body.Headers["X-Forged-Control"])

	for _, name := range forged {
		assert.NotContains(t, body.Headers, name)
	}
}

func TestCustomHeadersScenario(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewCustomHeadersScenario())
}
