// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"github.com/valyala/fasthttp"

	"github.com/authelia/otp"
	"github.com/authelia/otp/totp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/storage"
	"github.com/authelia/authelia/v4/internal/utils"
)

type StandaloneWebDriverSuite struct {
	*RodSuite
}

func NewStandaloneWebDriverSuite() *StandaloneWebDriverSuite {
	return &StandaloneWebDriverSuite{
		RodSuite: NewRodSuite(""),
	}
}

func (s *StandaloneWebDriverSuite) SetupSuite() {
	s.BaseSuite.SetupSuite()

	browser, err := NewRodSession(RodSessionWithCredentials(s))
	if err != nil {
		log.Fatal(err)
	}

	s.RodSession = browser
}

func (s *StandaloneWebDriverSuite) TearDownSuite() {
	err := s.Stop()
	if err != nil {
		log.Fatal(err)
	}
}

func (s *StandaloneWebDriverSuite) SetupTest() {
	s.doSetupTest(HomeBaseURL)
}

func (s *StandaloneWebDriverSuite) TearDownTest() {
	s.collectCoverage(s.Page)
	s.MustClose()
}

func (s *StandaloneWebDriverSuite) TestShouldLetUserKnowHeIsAlreadyAuthenticated() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	s.doRegisterTOTPAndLogin2FA(s.T(), s.Context(ctx), "john", "password", false, "")

	// Visit home page to change context.
	s.doVisit(s.T(), s.Context(ctx), HomeBaseURL)
	s.verifyIsHome(s.T(), s.Context(ctx))

	s.doVisit(s.T(), s.Context(ctx), GetLoginBaseURL(BaseDomain))
	s.verifyIsAuthenticatedPage(s.T(), s.Context(ctx))
}

func (s *StandaloneWebDriverSuite) TestShouldRedirectAfterOneFactorOnAnotherTab() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	targetURL := fmt.Sprintf("%s/secret.html", SingleFactorBaseURL)
	page2 := s.Browser().MustPage(targetURL)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
		s.collectScreenshot(ctx.Err(), page2)
		page2.MustClose()
	}()

	// The second tab has to have arrived at the portal before the first one logs in, since what this test
	// asserts is that the login on the first tab redirects it. Waiting for the page it is expected to be
	// showing says that; waiting for it to stop changing does not distinguish it from one still in flight.
	s.verifyIsFirstFactorPage(s.T(), page2.Context(ctx))

	s.MustActivate()
	s.verifyIsHome(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, targetURL)
	s.verifySecretAuthorized(s.T(), s.Page)

	page2.MustActivate()
	s.verifySecretAuthorized(s.T(), page2.Context(ctx))
}

func (s *StandaloneWebDriverSuite) TestShouldRedirectAlreadyAuthenticatedUser() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	s.doRegisterTOTPAndLogin2FA(s.T(), s.Context(ctx), "john", "password", false, "")

	// Visit home page to change context.
	s.doVisit(s.T(), s.Context(ctx), HomeBaseURL)
	s.verifyIsHome(s.T(), s.Context(ctx))

	s.doVisit(s.T(), s.Context(ctx), fmt.Sprintf("%s?rd=https://secure.example.com:8080", GetLoginBaseURL(BaseDomain)))

	_, err := s.ElementR("h1", "Public resource")
	require.NoError(s.T(), err)
	s.verifyURLIs(s.T(), s.Context(ctx), "https://secure.example.com:8080/")
}

func (s *StandaloneWebDriverSuite) TestShouldNotRedirectAlreadyAuthenticatedUserToUnsafeURL() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	s.doRegisterTOTPAndLogin2FA(s.T(), s.Context(ctx), "john", "password", false, "")

	// Visit home page to change context.
	s.doVisit(s.T(), s.Context(ctx), HomeBaseURL)
	s.verifyIsHome(s.T(), s.Context(ctx))

	s.doVisit(s.T(), s.Context(ctx), fmt.Sprintf("%s?rd=https://secure.example.local:8080", GetLoginBaseURL(BaseDomain)))
	s.verifyNotificationDisplayed(s.T(), s.Context(ctx), "Redirection was determined to be unsafe and aborted ensure the redirection URL is correct")
}

func (s *StandaloneWebDriverSuite) TestShouldCheckUserIsAskedToRegisterDevice() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	username := "john"
	password := "password"

	// Clean up any TOTP secret already in DB.
	provider, err := storage.NewSQLiteProvider(&storageLocalTmpConfig)
	require.NoError(s.T(), err)

	require.NoError(s.T(), provider.DeleteTOTPConfiguration(ctx, username))

	s.doLoginOneFactor(s.T(), s.Context(ctx), username, password, false, BaseDomain, "")

	s.WaitElementLocatedByClassName(s.T(), s.Context(ctx), "state-not-registered")

	s.doOpenSettingsAndRegisterTOTP(s.T(), s.Context(ctx), username)
	s.doLogout(s.T(), s.Context(ctx))

	s.doLoginOneFactor(s.T(), s.Context(ctx), username, password, false, BaseDomain, "")

	s.WaitElementLocatedByClassName(s.T(), s.Context(ctx), "state-method")
}

func (s *StandaloneWebDriverSuite) TestShouldPromptToRedirectAfterFirstMFAEnrollment() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	username := "harry"
	password := "password"
	targetURL := fmt.Sprintf("%s/secret.html", SecureBaseURL)

	// Clean up any TOTP secret already in DB.
	provider, err := storage.NewSQLiteProvider(&storageLocalTmpConfig)
	require.NoError(s.T(), err)

	require.NoError(s.T(), provider.DeleteTOTPConfiguration(ctx, username))

	// Visiting a resource that requires 2FA while unauthenticated lands on the login page with rd set; logging in
	// with only one factor then lands on the second factor page with rd preserved.
	s.doLoginOneFactor(s.T(), s.Context(ctx), username, password, false, BaseDomain, targetURL)
	s.verifyIsSecondFactorPage(s.T(), s.Context(ctx))

	// Clicking register navigates to the settings page, preserving rd.
	s.ClickElementLocatedByID(s.T(), s.Context(ctx), "register-link")

	credential := s.GetOneTimePassword(username)

	s.doRegisterTOTPStart(s.T(), s.Context(ctx), username)
	s.ClickElementLocatedByID(s.T(), s.Context(ctx), "dialog-next")
	s.ClickElementLocatedByID(s.T(), s.Context(ctx), "qr-toggle")

	values := s.doWaitSecretURL(s.T(), s.Context(ctx)).Query()

	credential.Secret = values.Get("secret")

	algorithm := otp.AlgorithmSHA1

	switch strings.ToUpper(values.Get("algorithm")) {
	case SHA1:
		algorithm = otp.AlgorithmSHA1
	case SHA256:
		algorithm = otp.AlgorithmSHA256
	case SHA512:
		algorithm = otp.AlgorithmSHA512
	}

	period, err := strconv.ParseUint(values.Get("period"), 10, 32)
	require.NoError(s.T(), err)

	digits, err := strconv.ParseInt(values.Get("digits"), 10, 32)
	require.NoError(s.T(), err)

	credential.ValidationOptions = totp.ValidateOpts{
		Period:    uint(period),
		Skew:      1,
		Digits:    otp.Digits(digits),
		Algorithm: algorithm,
	}

	s.ClickElementLocatedByID(s.T(), s.Context(ctx), "dialog-next")

	s.doRegisterTOTPFinish(s.T(), s.Context(ctx), username, credential)

	// This was the user's first MFA device while rd was set, so the redirect prompt should appear.
	s.WaitElementLocatedByID(s.T(), s.Context(ctx), "dialog-continue")
	s.ClickElementLocatedByID(s.T(), s.Context(ctx), "dialog-continue")

	s.verifyURLIs(s.T(), s.Context(ctx), targetURL)
}

type StandaloneSuite struct {
	*BaseSuite
}

func NewStandaloneSuite() *StandaloneSuite {
	return &StandaloneSuite{
		BaseSuite: &BaseSuite{
			Name: standaloneSuiteName,
		},
	}
}

func (s *StandaloneSuite) TestShouldRespectMethodsACL() {
	req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("%s/api/verify?rd=%s", AutheliaBaseURL, GetLoginBaseURL(BaseDomain)), nil)
	s.Assert().NoError(err)
	req.Header.Set("X-Forwarded-Method", fasthttp.MethodGet)
	req.Header.Set(fasthttp.HeaderXForwardedProto, "https")
	req.Header.Set(fasthttp.HeaderXForwardedHost, fmt.Sprintf("secure.%s", BaseDomain))
	req.Header.Set("X-Forwarded-URI", "/")
	req.Header.Set(fasthttp.HeaderAccept, "text/html; charset=utf8")

	client := NewHTTPClient()
	res, err := client.Do(req)
	s.Assert().NoError(err)
	s.Assert().Equal(fasthttp.StatusFound, res.StatusCode)
	body, err := io.ReadAll(res.Body)
	s.Assert().NoError(err)

	urlEncodedAdminURL := url.QueryEscape(SecureBaseURL + "/")
	s.Assert().Equal(fmt.Sprintf("<a href=\"%s\">302 Found</a>", utils.StringHTMLEscape(fmt.Sprintf("%s/?rd=%s&rm=GET", GetLoginBaseURL(BaseDomain), urlEncodedAdminURL))), string(body))

	req.Header.Set("X-Forwarded-Method", fasthttp.MethodOptions)

	res, err = client.Do(req)
	s.Assert().NoError(err)
	s.Assert().Equal(fasthttp.StatusOK, res.StatusCode)
}

func (s *StandaloneSuite) TestShouldRespectAccessDeniedRedirectOptOut() {
	testCases := []struct {
		name     string
		endpoint string
		expected int
	}{
		{"ShouldRedirectToTheAccessDeniedPage", "forward-auth", fasthttp.StatusFound},
		{"ShouldRespondForbiddenWhenDisabled", "forward-auth-no-redirect", fasthttp.StatusForbidden},
	}

	client := NewHTTPClient()

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("%s/api/authz/%s?authelia_url=%s", AutheliaBaseURL, tc.endpoint, url.QueryEscape(GetLoginBaseURL(BaseDomain))), nil)
			s.Require().NoError(err)

			req.Header.Set("X-Forwarded-Method", fasthttp.MethodGet)
			req.Header.Set(fasthttp.HeaderXForwardedProto, "https")
			req.Header.Set(fasthttp.HeaderXForwardedHost, fmt.Sprintf("deny.%s", BaseDomain))
			req.Header.Set("X-Forwarded-URI", "/secret.html")
			req.Header.Set(fasthttp.HeaderAccept, "text/html; charset=utf8")

			res, err := client.Do(req)
			s.Require().NoError(err)

			s.Assert().Equal(tc.expected, res.StatusCode)

			if tc.expected == fasthttp.StatusFound {
				s.Assert().Contains(res.Header.Get(fasthttp.HeaderLocation), "/error?ec=forbidden")
			} else {
				s.Assert().Equal("", res.Header.Get(fasthttp.HeaderLocation))
			}
		})
	}
}

func (s *StandaloneSuite) TestShouldRespondWithCorrectStatusCode() {
	req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("%s/api/verify?rd=%s", AutheliaBaseURL, GetLoginBaseURL(BaseDomain)), nil)
	s.Assert().NoError(err)
	req.Header.Set("X-Forwarded-Method", fasthttp.MethodGet)
	req.Header.Set(fasthttp.HeaderXForwardedProto, "https")
	req.Header.Set(fasthttp.HeaderXForwardedHost, fmt.Sprintf("secure.%s", BaseDomain))
	req.Header.Set("X-Forwarded-URI", "/")
	req.Header.Set(fasthttp.HeaderAccept, "text/html; charset=utf8")

	client := NewHTTPClient()
	res, err := client.Do(req)
	s.Assert().NoError(err)
	s.Assert().Equal(fasthttp.StatusFound, res.StatusCode)
	body, err := io.ReadAll(res.Body)
	s.Assert().NoError(err)

	urlEncodedAdminURL := url.QueryEscape(SecureBaseURL + "/")
	s.Assert().Equal(fmt.Sprintf("<a href=\"%s\">302 Found</a>", utils.StringHTMLEscape(fmt.Sprintf("%s/?rd=%s&rm=GET", GetLoginBaseURL(BaseDomain), urlEncodedAdminURL))), string(body))

	req.Header.Set("X-Forwarded-Method", fasthttp.MethodPost)

	res, err = client.Do(req)
	s.Assert().NoError(err)
	s.Assert().Equal(fasthttp.StatusSeeOther, res.StatusCode)
	body, err = io.ReadAll(res.Body)
	s.Assert().NoError(err)

	urlEncodedAdminURL = url.QueryEscape(SecureBaseURL + "/")
	s.Assert().Equal(fmt.Sprintf("<a href=\"%s\">303 See Other</a>", utils.StringHTMLEscape(fmt.Sprintf("%s/?rd=%s&rm=POST", GetLoginBaseURL(BaseDomain), urlEncodedAdminURL))), string(body))
}

// Standard case using nginx.
func (s *StandaloneSuite) TestShouldVerifyAPIVerifyUnauthorized() {
	req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("%s/api/verify", AutheliaBaseURL), nil)
	s.Assert().NoError(err)
	req.Header.Set(fasthttp.HeaderXForwardedProto, "https")
	req.Header.Set("X-Original-URL", AdminBaseURL)
	req.Header.Set(fasthttp.HeaderAccept, "text/html; charset=utf8")

	client := NewHTTPClient()
	res, err := client.Do(req)
	s.Assert().NoError(err)
	s.Assert().Equal(fasthttp.StatusUnauthorized, res.StatusCode)
	body, err := io.ReadAll(res.Body)
	s.Assert().NoError(err)
	s.Assert().Equal("401 Unauthorized", string(body))
}

// Standard case using Kubernetes.
func (s *StandaloneSuite) TestShouldVerifyAPIVerifyRedirectFromXOriginalURL() {
	req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("%s/api/verify?rd=%s", AutheliaBaseURL, GetLoginBaseURL(BaseDomain)), nil)
	s.Assert().NoError(err)
	req.Header.Set(fasthttp.HeaderXForwardedProto, "https")
	req.Header.Set("X-Original-URL", AdminBaseURL)
	req.Header.Set(fasthttp.HeaderAccept, "text/html; charset=utf8")

	client := NewHTTPClient()
	res, err := client.Do(req)
	s.Assert().NoError(err)
	s.Assert().Equal(fasthttp.StatusFound, res.StatusCode)
	body, err := io.ReadAll(res.Body)
	s.Assert().NoError(err)

	urlEncodedAdminURL := url.QueryEscape(AdminBaseURL)
	s.Assert().Equal(fmt.Sprintf("<a href=\"%s\">302 Found</a>", utils.StringHTMLEscape(fmt.Sprintf("%s/?rd=%s&rm=GET", GetLoginBaseURL(BaseDomain), urlEncodedAdminURL))), string(body))
}

func (s *StandaloneSuite) TestShouldVerifyAPIVerifyRedirectFromXOriginalHostURI() {
	req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("%s/api/verify?rd=%s", AutheliaBaseURL, GetLoginBaseURL(BaseDomain)), nil)
	s.Assert().NoError(err)
	req.Header.Set(fasthttp.HeaderXForwardedProto, "https")
	req.Header.Set(fasthttp.HeaderXForwardedHost, "secure.example.com:8080")
	req.Header.Set("X-Forwarded-URI", "/")
	req.Header.Set(fasthttp.HeaderAccept, "text/html; charset=utf8")

	client := NewHTTPClient()
	res, err := client.Do(req)
	s.Assert().NoError(err)
	s.Assert().Equal(fasthttp.StatusFound, res.StatusCode)
	body, err := io.ReadAll(res.Body)
	s.Assert().NoError(err)

	urlEncodedAdminURL := url.QueryEscape(SecureBaseURL + "/")
	s.Assert().Equal(fmt.Sprintf("<a href=\"%s\">302 Found</a>", utils.StringHTMLEscape(fmt.Sprintf("%s/?rd=%s&rm=GET", GetLoginBaseURL(BaseDomain), urlEncodedAdminURL))), string(body))
}

func (s *StandaloneSuite) doAuthzBasicRequest(endpoint, username, password string) *http.Response {
	req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("%s/api/authz/%s", AutheliaBaseURL, endpoint), nil)
	s.Require().NoError(err)

	req.Header.Set("X-Forwarded-Method", fasthttp.MethodGet)
	req.Header.Set(fasthttp.HeaderXForwardedProto, "https")
	req.Header.Set(fasthttp.HeaderXForwardedHost, fmt.Sprintf("singlefactor.%s", BaseDomain))
	req.Header.Set("X-Forwarded-URI", "/")
	req.Header.Set(fasthttp.HeaderAccept, "text/html; charset=utf8")

	if username != "" {
		req.SetBasicAuth(username, password)
	}

	res, err := NewHTTPClient().Do(req)
	s.Require().NoError(err)

	s.T().Cleanup(func() {
		_ = res.Body.Close()
	})

	return res
}

func (s *StandaloneSuite) TestShouldRespondWithDefaultAuthzHeaders() {
	res := s.doAuthzBasicRequest("forward-auth", "john", "password")

	s.Require().Equal(fasthttp.StatusOK, res.StatusCode)

	s.Assert().Equal("john", res.Header.Get("Remote-User"))
	s.Assert().ElementsMatch([]string{"admins", "dev"}, strings.Split(res.Header.Get("Remote-Groups"), ","))
	s.Assert().Equal("John Doe", res.Header.Get("Remote-Name"))
	s.Assert().Equal("john.doe@authelia.com", res.Header.Get("Remote-Email"))

	s.Assert().Empty(res.Header.Values("Remote-Given-Name"))
	s.Assert().Empty(res.Header.Values("Remote-Employee-Id"))
	s.Assert().Empty(res.Header.Values("Remote-Is-Admin"))
}

func (s *StandaloneSuite) TestShouldRespondWithConfiguredAuthzHeaders() {
	res := s.doAuthzBasicRequest("forward-auth-attributes", "john", "password")

	s.Require().Equal(fasthttp.StatusOK, res.StatusCode)

	s.Assert().Equal("john", res.Header.Get("Remote-User"))
	s.Assert().ElementsMatch([]string{"admins", "dev"}, strings.Split(res.Header.Get("Remote-Groups"), ","))
	s.Assert().Equal("John", res.Header.Get("Remote-Given-Name"))
	s.Assert().Equal("1001", res.Header.Get("Remote-Employee-Id"))
	s.Assert().Equal("true", res.Header.Get("Remote-Is-Admin"))

	s.Assert().Empty(res.Header.Values("Remote-Name"))
	s.Assert().Empty(res.Header.Values("Remote-Email"))
}

func (s *StandaloneSuite) TestShouldRespondWithConfiguredAuthzHeadersForUserWithoutAttributes() {
	res := s.doAuthzBasicRequest("forward-auth-attributes", "harry", "password")

	s.Require().Equal(fasthttp.StatusOK, res.StatusCode)

	s.Assert().Equal("harry", res.Header.Get("Remote-User"))
	s.Assert().Equal("", res.Header.Get("Remote-Groups"))
	s.Assert().Equal("", res.Header.Get("Remote-Given-Name"))
	s.Assert().Equal("", res.Header.Get("Remote-Employee-Id"))
	s.Assert().Equal("false", res.Header.Get("Remote-Is-Admin"))
}

func (s *StandaloneSuite) TestShouldNotRespondWithConfiguredAuthzHeadersWhenUnauthenticated() {
	res := s.doAuthzBasicRequest("forward-auth-attributes", "", "")

	s.Assert().Equal(fasthttp.StatusFound, res.StatusCode)

	for _, header := range []string{"Remote-User", "Remote-Groups", "Remote-Given-Name", "Remote-Employee-Id", "Remote-Is-Admin"} {
		s.Assert().Empty(res.Header.Values(header), header)
	}
}

func (s *StandaloneSuite) TestShouldServeVerboseHealthCheck() {
	client := NewHTTPClient()

	req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("%s/api/health/verbose", LoginBaseURL), nil)
	s.Require().NoError(err)

	res, err := client.Do(req)
	s.Require().NoError(err)

	defer res.Body.Close()

	s.Assert().Equal(fasthttp.StatusOK, res.StatusCode)

	body, err := io.ReadAll(res.Body)
	s.Require().NoError(err)

	health := struct {
		Status    string `json:"status"`
		Cached    bool   `json:"cached"`
		Providers map[string]struct {
			Status string `json:"status"`
			Took   string `json:"took"`
			Error  string `json:"error"`
		} `json:"providers"`
	}{}

	s.Require().NoError(json.Unmarshal(body, &health))

	s.Assert().Equal("ok", health.Status)

	// the suite configures these three, and each must have genuinely been probed.
	for _, name := range []string{"storage", "cache", "user"} {
		s.Require().Contains(health.Providers, name)
		s.Assert().Equal("ok", health.Providers[name].Status)
		s.Assert().NotEmpty(health.Providers[name].Took)

		// detailed is not enabled, so no provider message may be disclosed.
		s.Assert().Empty(health.Providers[name].Error)
	}
}

func (s *StandaloneSuite) TestShouldRecordMetrics() {
	client := NewHTTPClient()

	req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("%s/api/health", LoginBaseURL), nil)
	s.Require().NoError(err)

	res, err := client.Do(req)
	s.Require().NoError(err)
	s.Assert().Equal(fasthttp.StatusOK, fasthttp.StatusOK, res.StatusCode)

	req, err = http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("%s/metrics", LoginBaseURL), nil)
	s.Require().NoError(err)

	res, err = client.Do(req)
	s.Require().NoError(err)
	s.Assert().Equal(fasthttp.StatusOK, res.StatusCode)

	body, err := io.ReadAll(res.Body)
	s.Require().NoError(err)

	metrics := string(body)

	s.Assert().Contains(metrics, "authelia_request_duration_bucket{")
	s.Assert().Contains(metrics, "authelia_request_duration_sum{")
}

func (s *StandaloneSuite) TestStandaloneWebDriverScenario() {
	suite.Run(s.T(), NewStandaloneWebDriverSuite())
}

func (s *StandaloneSuite) Test1FAScenario() {
	suite.Run(s.T(), New1FAScenario())
}

func (s *StandaloneSuite) TestAccessDeniedScenario() {
	suite.Run(s.T(), NewAccessDeniedScenario())
}

func (s *StandaloneSuite) Test2FATOTPScenario() {
	suite.Run(s.T(), New2FATOTPScenario())
}

func (s *StandaloneSuite) TestBypassPolicyScenario() {
	suite.Run(s.T(), NewBypassPolicyScenario())
}

func (s *StandaloneSuite) TestBackendProtectionScenario() {
	suite.Run(s.T(), NewBackendProtectionScenario())
}

func (s *StandaloneSuite) TestResetPasswordScenario() {
	suite.Run(s.T(), NewResetPasswordScenario())
}

func (s *StandaloneSuite) TestChangePasswordScenario() {
	suite.Run(s.T(), NewChangePasswordScenario(NewPasswordChangeRequiredFileBackend(map[string]expression.ExtraAttribute{
		"employee_id":                   schema.AuthenticationBackendExtraAttribute{ValueType: "integer"},
		passwordChangeRequiredAttribute: schema.AuthenticationBackendExtraAttribute{ValueType: "boolean"},
	})))
}

func (s *StandaloneSuite) TestRequestMethodScenario() {
	suite.Run(s.T(), NewRequestMethodScenario())
}

func (s *StandaloneSuite) TestAvailableMethodsScenario() {
	suite.Run(s.T(), NewAvailableMethodsScenario([]string{"TIME-BASED ONE-TIME PASSWORD", "SECURITY KEY - WEBAUTHN"}))
}

func (s *StandaloneSuite) TestRedirectionURLScenario() {
	suite.Run(s.T(), NewRedirectionURLScenario())
}

func (s *StandaloneSuite) TestRedirectionCheckScenario() {
	suite.Run(s.T(), NewRedirectionCheckScenario())
}

func (s *StandaloneSuite) TestLanguageMenuScenario() {
	suite.Run(s.T(), NewLanguageMenuScenario())
}

func TestStandaloneSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewStandaloneSuite())
}
