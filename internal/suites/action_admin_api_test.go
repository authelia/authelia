// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/stretchr/testify/suite"
	"github.com/valyala/fasthttp"

	"github.com/authelia/otp"
	"github.com/authelia/otp/totp"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/session"
)

const (
	emailSubjectConfirmIdentityAdministration = "[Authelia] Confirm your identity for administration"

	adminAPIEmailTimeout          = time.Second * 15
	adminAPIElevationMinRemaining = 120
)

var adminAPIUserEmails = map[string]string{
	"john": "john.doe@authelia.com",
	"bob":  "bob.dylan@authelia.com",
}

type AdminAPIScenario struct {
	suite.Suite

	client  *http.Client
	cookies []*http.Cookie

	elevated     bool
	adminCookies []*http.Cookie
	credentials  map[string]*adminAPICredentialTOTP
}

type adminAPICredentialTOTP struct {
	secret string
	opts   totp.ValidateOpts
}

type adminAPIResponse[T any] struct {
	Status string `json:"status"`
	Data   T      `json:"data"`
}

type adminAPIElevatedForbidden struct {
	AdminElevation   bool `json:"admin_elevation"`
	FirstFactor      bool `json:"first_factor"`
	SecondFactor     bool `json:"second_factor"`
	Reauthentication bool `json:"reauthentication"`
}

type adminAPIElevationState struct {
	Elevated                bool `json:"elevated"`
	Expires                 int  `json:"expires"`
	SecondFactor            bool `json:"second_factor"`
	RequireReauthentication bool `json:"require_reauthentication"`
}

type adminAPITOTPOptions struct {
	Algorithm string `json:"algorithm"`
	Length    int    `json:"length"`
	Period    int    `json:"period"`
}

type adminAPITOTPKey struct {
	Base32Secret string `json:"base32_secret"`
}

func (s *AdminAPIScenario) SetupSuite() {
	s.client = NewHTTPClient()
	s.credentials = map[string]*adminAPICredentialTOTP{}
	s.adminCookies = nil
	s.elevated = false
	s.logout()
}

func (s *AdminAPIScenario) logout() {
	if s.elevated {
		s.adminCookies = cloneCookies(s.cookies)
	}

	s.cookies = make([]*http.Cookie, 0)
	s.elevated = false
}

//nolint:unparam
func (s *AdminAPIScenario) login(username, password string) {
	s.logout()

	res, body := s.doRequest(fasthttp.MethodPost, "/api/firstfactor", map[string]any{
		"username":       username,
		"password":       password,
		"KeepMeLoggedIn": false,
	})

	s.Require().Equal(http.StatusOK, res.StatusCode, "Login failed: %s", string(body))
	s.Require().NotEmpty(s.cookies, "No cookies received")

	// The portal posts the user information after every login, which creates the preferences record the second
	// factor enrollment lookups depend on; without it the result depends on whether a browser scenario ran first.
	res, body = s.doRequest(fasthttp.MethodPost, "/api/user/info", nil)
	s.Require().Equal(http.StatusOK, res.StatusCode, "Initializing the user information failed: %s", string(body))
}

func (s *AdminAPIScenario) loginAdmin() {
	s.logout()

	if s.adminCookies != nil {
		s.cookies = cloneCookies(s.adminCookies)

		if s.isAdminElevationUsable() {
			s.elevated = true

			return
		}

		s.adminCookies = nil
	}

	s.login(adminUsername, adminPassword)
	s.doAdminElevation(adminUsername)

	s.elevated = true
	s.adminCookies = cloneCookies(s.cookies)
}

func (s *AdminAPIScenario) isAdminElevationUsable() bool {
	res, body := s.doRequest(fasthttp.MethodGet, "/api/admin/session/elevation", nil)
	if res.StatusCode != http.StatusOK {
		return false
	}

	var response adminAPIResponse[adminAPIElevationState]

	if err := json.Unmarshal(body, &response); err != nil {
		return false
	}

	return response.Data.Elevated && !response.Data.RequireReauthentication && !response.Data.SecondFactor && response.Data.Expires > adminAPIElevationMinRemaining
}

func (s *AdminAPIScenario) doAdminElevation(username string) {
	email := s.doGetUserEmail(username)

	s.doEnsureTOTP(username, email)
	s.doSecondFactor(username)

	seen, err := doGetEmailMessageIDsForRecipient(emailSubjectConfirmIdentityAdministration, email)
	s.Require().NoError(err)

	res, body := s.doRequest(fasthttp.MethodPost, "/api/admin/session/elevation", nil)
	s.Require().Equal(http.StatusOK, res.StatusCode, "Requesting the administrator elevation failed: %s", string(body))

	code, err := doAwaitNewOneTimeCodeForRecipient(emailSubjectConfirmIdentityAdministration, email, seen, adminAPIEmailTimeout)
	s.Require().NoError(err)

	res, body = s.doRequest(fasthttp.MethodPut, "/api/admin/session/elevation", map[string]any{"otc": code})
	s.Require().Equal(http.StatusOK, res.StatusCode, "Submitting the administrator elevation code failed: %s", string(body))
}

func (s *AdminAPIScenario) doGetUserEmail(username string) string {
	email, ok := adminAPIUserEmails[username]
	s.Require().True(ok, "The user '%s' has no known email address", username)

	return email
}

func (s *AdminAPIScenario) doUserElevation(email string) {
	seen, err := doGetEmailMessageIDsForRecipient(emailSubjectConfirmIdentity, email)
	s.Require().NoError(err)

	res, body := s.doRequest(fasthttp.MethodPost, "/api/user/session/elevation", nil)
	s.Require().Equal(http.StatusOK, res.StatusCode, "Requesting the user elevation failed: %s", string(body))

	code, err := doAwaitNewOneTimeCodeForRecipient(emailSubjectConfirmIdentity, email, seen, adminAPIEmailTimeout)
	s.Require().NoError(err)

	res, body = s.doRequest(fasthttp.MethodPut, "/api/user/session/elevation", map[string]any{"otc": code})
	s.Require().Equal(http.StatusOK, res.StatusCode, "Submitting the user elevation code failed: %s", string(body))
}

func (s *AdminAPIScenario) doEnsureTOTP(username, email string) {
	if _, ok := s.credentials[username]; ok {
		return
	}

	s.doUserElevation(email)

	res, body := s.doRequest(fasthttp.MethodGet, "/api/secondfactor/totp/register", nil)
	s.Require().Equal(http.StatusOK, res.StatusCode, "Retrieving the TOTP registration options failed: %s", string(body))

	var options adminAPIResponse[adminAPITOTPOptions]

	s.Require().NoError(json.Unmarshal(body, &options))

	res, body = s.doRequest(fasthttp.MethodPut, "/api/secondfactor/totp/register", map[string]any{
		"algorithm": options.Data.Algorithm,
		"length":    options.Data.Length,
		"period":    options.Data.Period,
	})
	s.Require().Equal(http.StatusOK, res.StatusCode, "Starting the TOTP registration failed: %s", string(body))

	var key adminAPIResponse[adminAPITOTPKey]

	s.Require().NoError(json.Unmarshal(body, &key))
	s.Require().NotEmpty(key.Data.Base32Secret)

	credential := &adminAPICredentialTOTP{
		secret: key.Data.Base32Secret,
		opts: totp.ValidateOpts{
			Period:    uint(options.Data.Period),
			Skew:      1,
			Digits:    otp.Digits(options.Data.Length),
			Algorithm: adminAPIAlgorithm(options.Data.Algorithm),
		},
	}

	passcode, err := credential.generate()
	s.Require().NoError(err)

	res, body = s.doRequest(fasthttp.MethodPost, "/api/secondfactor/totp/register", map[string]any{"token": passcode})
	s.Require().Equal(http.StatusOK, res.StatusCode, "Finishing the TOTP registration failed: %s", string(body))

	s.credentials[username] = credential
}

func (s *AdminAPIScenario) doSecondFactor(username string) {
	credential, ok := s.credentials[username]
	s.Require().True(ok, "No TOTP credential is registered for '%s'", username)

	passcode, err := credential.generate()
	s.Require().NoError(err)

	res, body := s.doRequest(fasthttp.MethodPost, "/api/secondfactor/totp", map[string]any{"token": passcode})
	s.Require().Equal(http.StatusOK, res.StatusCode, "The second factor failed: %s", string(body))
}

func (s *AdminAPIScenario) apiRequest(method, path string, body any) (*http.Response, []byte) {
	res, responseBody := s.doRequest(method, path, body)

	if s.elevated && res.StatusCode == http.StatusForbidden && isAdminAPIReauthenticationRequired(responseBody) {
		s.doSecondFactor(adminUsername)

		res, responseBody = s.doRequest(method, path, body)
	}

	return res, responseBody
}

func (s *AdminAPIScenario) doCreateUser(user map[string]any) {
	res, body := s.apiRequest(http.MethodPost, "/api/admin/users", user)
	s.Require().Equal(http.StatusCreated, res.StatusCode, "Failed to create user: %s", string(body))
}

func (s *AdminAPIScenario) doGetUser(username string) authentication.UserDetailsExtended {
	res, body := s.apiRequest(http.MethodGet, fmt.Sprintf("/api/admin/users/%s", username), nil)
	s.Require().Equal(http.StatusOK, res.StatusCode, string(body))

	var response adminAPIResponse[authentication.UserDetailsExtended]

	s.Require().NoError(json.Unmarshal(body, &response))
	s.Assert().Equal("OK", response.Status)

	return response.Data
}

func (s *AdminAPIScenario) doCreateGroup(name string) {
	res, body := s.apiRequest(http.MethodPost, "/api/admin/groups", map[string]any{"name": name})
	s.Require().Equal(http.StatusCreated, res.StatusCode, "Failed to create group: %s", string(body))
}

func (s *AdminAPIScenario) doGetGroups() []string {
	res, body := s.apiRequest(http.MethodGet, "/api/admin/groups", nil)
	s.Require().Equal(http.StatusOK, res.StatusCode, string(body))

	var response adminAPIResponse[[]string]

	s.Require().NoError(json.Unmarshal(body, &response))
	s.Assert().Equal("OK", response.Status)

	return response.Data
}

func (s *AdminAPIScenario) doRequest(method, path string, body any) (*http.Response, []byte) {
	var reqBody io.Reader

	if body != nil {
		jsonBody, err := json.Marshal(body)
		s.Require().NoError(err)

		reqBody = bytes.NewBuffer(jsonBody)
	}

	req, err := http.NewRequest(method, fmt.Sprintf("%s%s", LoginBaseURL, path), reqBody)
	s.Require().NoError(err)

	if body != nil {
		req.Header.Set(fasthttp.HeaderContentType, "application/json")
	}

	origin, err := url.Parse(LoginBaseURL)
	s.Require().NoError(err)

	req.Header.Set(fasthttp.HeaderOrigin, fmt.Sprintf("%s://%s", origin.Scheme, origin.Host))
	req.Header.Set("Sec-Fetch-Site", "same-origin")

	for _, cookie := range s.cookies {
		req.AddCookie(cookie)

		if strings.HasPrefix(cookie.Name, session.CookieNamePrefixHost) && strings.HasSuffix(cookie.Name, session.CookieNameSuffixCSRFToken) {
			req.Header.Set("X-CSRF-Token", cookie.Value)
		}
	}

	res, err := s.client.Do(req)
	s.Require().NoError(err)

	s.storeCookies(res.Cookies())

	responseBody, err := io.ReadAll(res.Body)
	s.Require().NoError(err)

	_ = res.Body.Close()

	return res, responseBody
}

func (s *AdminAPIScenario) storeCookies(newCookies []*http.Cookie) {
	for _, newCookie := range newCookies {
		found := false

		for i, existingCookie := range s.cookies {
			if existingCookie.Name == newCookie.Name {
				s.cookies[i] = newCookie
				found = true

				break
			}
		}

		if !found {
			s.cookies = append(s.cookies, newCookie)
		}
	}
}

func (c *adminAPICredentialTOTP) generate() (passcode string, err error) {
	// The suites running these scenarios disable the TOTP reuse security policy, so a code may be reused within its step.
	return totp.GenerateCodeCustom(c.secret, time.Now(), c.opts)
}

func isAdminAPIReauthenticationRequired(body []byte) bool {
	var response adminAPIResponse[adminAPIElevatedForbidden]

	if err := json.Unmarshal(body, &response); err != nil {
		return false
	}

	return response.Data.Reauthentication
}

func adminAPIAlgorithm(algorithm string) otp.Algorithm {
	switch strings.ToUpper(algorithm) {
	case SHA256:
		return otp.AlgorithmSHA256
	case SHA512:
		return otp.AlgorithmSHA512
	default:
		return otp.AlgorithmSHA1
	}
}

func cloneCookies(cookies []*http.Cookie) []*http.Cookie {
	clone := make([]*http.Cookie, len(cookies))

	copy(clone, cookies)

	return clone
}
