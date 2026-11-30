// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"testing"
	"time"

	"github.com/authelia/authelia/v4/internal/headers"

	"github.com/go-chi/chi/v5"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/cache"
	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/regulation"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/templates"
)

func newMockSessionProvider(config *schema.Configuration, clock clock.Provider, random random.Provider) (provider session.Provider, err error) {
	return session.NewProvider(config, testSessionHMACKeys, clock, random, cache.NewSessionRepository(cache.NewMemory()))
}

// NewSessionProvider returns a session.Provider backed by an in-memory repository for use in tests.
func NewSessionProvider(config *schema.Configuration, clock clock.Provider, random random.Provider) (provider session.Provider, err error) {
	return newMockSessionProvider(config, clock, random)
}

// ResetSessionProvider rebuilds the session provider from the current configuration. Tests which mutate the session
// configuration after the mock is created must call this for the change to take effect.
func (m *MockAutheliaCtx) ResetSessionProvider() {
	provider, err := newMockSessionProvider(&m.Ctx.Configuration, m.Ctx.Providers.Clock, m.Ctx.Providers.Random)
	if err != nil {
		panic(err)
	}

	m.Ctx.Providers.Session = provider
}

// MockAutheliaCtx a mock of AutheliaCtx.
type MockAutheliaCtx struct {
	// Logger hook.
	Hook *test.Hook
	Ctx  *middlewares.AutheliaCtx
	Ctrl *gomock.Controller

	// Providers.
	UserProviderMock *MockUserProvider
	StorageMock      *MockStorage
	NotifierMock     *MockNotifier
	TOTPMock         *MockTOTP
	RandomMock       *MockRandom
	DuoMock          *MockDuoProvider

	Clock clock.Fixed
}

// UserAgentBinding is the value of the user agent binding cookie every request of a MockAutheliaCtx carries,
// which binds the consent sessions in fixtures to the mock user agent.
const UserAgentBinding = "YXV0aGVsaWEtb2F1dGgyLWJpbmRpbmctZml4dHVyZSE"

// UserAgentBindingDigest is the digest of UserAgentBinding which is stored with the consent sessions in fixtures
// bound to the mock user agent.
const UserAgentBindingDigest = "98891c8676d35235024a91777e7262b096117b93f6647433c1dbfb43666d8d55"

// NewMockAutheliaCtx create an instance of AutheliaCtx mock.
func NewMockAutheliaCtx(t *testing.T) *MockAutheliaCtx {
	mockAuthelia := new(MockAutheliaCtx)
	mockAuthelia.Clock = clock.Fixed{}

	datetime, _ := time.Parse("2006-Jan-02", "2013-Feb-03")
	mockAuthelia.Clock.Set(datetime)

	config := schema.Configuration{
		IdentityValidation: schema.IdentityValidation{
			ResetPassword: schema.IdentityValidationResetPassword{
				JWTAlgorithm: "HS256",
			},
		},
	}

	config.Session.Cookies = []schema.SessionCookie{
		{
			SessionCookieCommon: schema.SessionCookieCommon{
				Name:       "authelia_session",
				RememberMe: schema.DefaultSessionConfiguration.RememberMe,
				Expiration: schema.DefaultSessionConfiguration.Expiration,
			},
			Domain:                "example.com",
			DefaultRedirectionURL: &url.URL{Scheme: "https", Host: "www.example.com"},
			AutheliaURL:           &url.URL{Scheme: "https", Host: "login.example.com:8080"},
		},
		{
			SessionCookieCommon: schema.SessionCookieCommon{
				Name:       "authelia_session",
				RememberMe: schema.DefaultSessionConfiguration.RememberMe,
				Expiration: schema.DefaultSessionConfiguration.Expiration,
			},
			Domain:                "example2.com",
			DefaultRedirectionURL: &url.URL{Scheme: "https", Host: "www.example2.com"},
			AutheliaURL:           &url.URL{Scheme: "https", Host: "auth.example2.com"},
		},
	}

	config.AuthenticationBackend.RefreshInterval = schema.NewRefreshIntervalDuration(schema.RefreshIntervalDefault)
	config.AccessControl = schema.AccessControl{
		DefaultPolicy: "deny",
		Rules: []schema.AccessControlRule{
			{
				Domains: []string{"bypass.example.com"},
				Policy:  "bypass",
			},
			{
				Domains: []string{"bypass-get.example.com"},
				Policy:  "bypass",
				Methods: []string{http.MethodGet},
			},
			{
				Domains: []string{"bypass-head.example.com"},
				Policy:  "bypass",
				Methods: []string{http.MethodHead},
			},
			{
				Domains: []string{"bypass-options.example.com"},
				Policy:  "bypass",
				Methods: []string{http.MethodOptions},
			},
			{
				Domains: []string{"bypass-trace.example.com"},
				Policy:  "bypass",
				Methods: []string{http.MethodTrace},
			},
			{
				Domains: []string{"bypass-put.example.com"},
				Policy:  "bypass",
				Methods: []string{http.MethodPut},
			},
			{
				Domains: []string{"bypass-patch.example.com"},
				Policy:  "bypass",
				Methods: []string{http.MethodPatch},
			},
			{
				Domains: []string{"bypass-post.example.com"},
				Policy:  "bypass",
				Methods: []string{http.MethodPost},
			},
			{
				Domains: []string{"bypass-delete.example.com"},
				Policy:  "bypass",
				Methods: []string{http.MethodDelete},
			},
			{
				Domains: []string{"bypass-connect.example.com"},
				Policy:  "bypass",
				Methods: []string{http.MethodConnect},
			},
			{
				Domains: []string{
					"bypass-get.example.com", "bypass-head.example.com", "bypass-options.example.com",
					"bypass-trace.example.com", "bypass-put.example.com", "bypass-patch.example.com",
					"bypass-post.example.com", "bypass-delete.example.com", "bypass-connect.example.com",
				},
				Policy: "one_factor",
			},
			{
				Domains: []string{"one-factor.example.com"},
				Policy:  "one_factor",
			},
			{
				Domains: []string{"two-factor.example.com"},
				Policy:  "two_factor",
			},
			{
				Domains: []string{"deny.example.com"},
				Policy:  "deny",
			},
			{
				Domains:  []string{"admin.example.com"},
				Policy:   "two_factor",
				Subjects: [][]string{{"group:admin"}},
			},
			{
				Domains:  []string{"grafana.example.com"},
				Policy:   "two_factor",
				Subjects: [][]string{{"group:grafana"}},
			},
			{
				Domains: []string{"bypass.example2.com"},
				Policy:  "bypass",
			},
			{
				Domains: []string{"one-factor.example2.com"},
				Policy:  "one_factor",
			},
			{
				Domains: []string{"two-factor.example2.com"},
				Policy:  "two_factor",
			},
			{
				Domains: []string{"deny.example2.com"},
				Policy:  "deny",
			},
			{
				Domains:  []string{"admin.example2.com"},
				Policy:   "two_factor",
				Subjects: [][]string{{"group:admin"}},
			},
			{
				Domains:  []string{"grafana.example2.com"},
				Policy:   "two_factor",
				Subjects: [][]string{{"group:grafana"}},
			},
		},
	}

	providers := middlewares.NewProvidersBasic()

	mockAuthelia.Ctrl = gomock.NewController(t)
	mockAuthelia.UserProviderMock = NewMockUserProvider(mockAuthelia.Ctrl)
	providers.UserProvider = mockAuthelia.UserProviderMock

	mockAuthelia.StorageMock = NewMockStorage(mockAuthelia.Ctrl)
	providers.StorageProvider = mockAuthelia.StorageMock

	mockAuthelia.NotifierMock = NewMockNotifier(mockAuthelia.Ctrl)
	providers.Notifier = mockAuthelia.NotifierMock

	providers.Authorizer = authorization.NewAuthorizer(
		&config)

	providers.UserAttributeResolver = expression.NewUserAttributes(&config)

	providers.Regulator = regulation.NewRegulator(config.Regulation, providers.StorageProvider, &mockAuthelia.Clock)

	mockAuthelia.DuoMock = NewMockDuoProvider(mockAuthelia.Ctrl)
	providers.Duo = mockAuthelia.DuoMock

	mockAuthelia.TOTPMock = NewMockTOTP(mockAuthelia.Ctrl)
	providers.TOTP = mockAuthelia.TOTPMock

	mockAuthelia.RandomMock = NewMockRandom(mockAuthelia.Ctrl)

	providers.Random = random.NewMathematical()

	providers.Clock = clock.New()

	var err error
	if providers.Templates, err = templates.New(templates.Config{}); err != nil {
		panic(err)
	}

	if providers.Session, err = newMockSessionProvider(&config, providers.Clock, providers.Random); err != nil {
		panic(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Host = ""
	request.RemoteAddr = "0.0.0.0:0"
	request.TLS = nil
	request.RequestURI = "/"

	request.Header.Set(headers.XForwardedProto, "https")
	request.Header.Set(headers.XForwardedHost, "login.example.com:8080")
	request.AddCookie(&http.Cookie{Name: session.UserAgentBindingCookieName("authelia_session"), Value: UserAgentBinding})

	ctx := middlewares.NewAutheliaCtx(middlewares.NewResponse(), middlewares.WithRequestState(request), config, providers)
	mockAuthelia.Ctx = ctx

	logger, hook := test.NewNullLogger()
	mockAuthelia.Hook = hook

	mockAuthelia.Ctx.Logger = logrus.NewEntry(logger)

	return mockAuthelia
}

// NewMockAutheliaCtxWithUserSession create an instance of AutheliaCtx mock with predefined user session.
func NewMockAutheliaCtxWithUserSession(t *testing.T, userSession session.UserSession) *MockAutheliaCtx {
	t.Helper()

	mock := NewMockAutheliaCtx(t)
	err := mock.Ctx.SaveSession(&userSession)
	require.NoError(t, err)

	return mock
}

// Close close the mock.
func (m *MockAutheliaCtx) Close() {
	m.Hook.Reset()
	m.Ctrl.Finish()
}

func (m *MockAutheliaCtx) SetLogLevel(level logrus.Level) {
	logger := logrus.New()
	logger.Out = io.Discard
	logger.SetLevel(level)

	m.Hook = test.NewLocal(logger)
	m.Ctx.Logger = logrus.NewEntry(logger)
}

// SetRequestBody sets the request body. A []byte or string is used as is, anything else is marshaled as JSON.
func (m *MockAutheliaCtx) SetRequestBody(t *testing.T, body any) {
	var (
		data []byte
		err  error
	)

	switch v := body.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		data, err = json.Marshal(body)
		require.NoError(t, err)
	}

	m.Ctx.Request.Body = io.NopCloser(bytes.NewReader(data))
	m.Ctx.Request.ContentLength = int64(len(data))
	m.Ctx.ResetBody()
}

// SetRequestMethod sets the request method.
func (m *MockAutheliaCtx) SetRequestMethod(method string) {
	m.Ctx.Request.Method = method
}

// SetRequestURI sets the request URI and the URL of the request to match it.
func (m *MockAutheliaCtx) SetRequestURI(uri string) {
	u, err := url.ParseRequestURI(uri)
	if err != nil {
		u = &url.URL{Path: uri}
	}

	m.Ctx.Request.RequestURI = uri
	m.Ctx.Request.URL = u
}

// SetRouteParams installs a chi route context on the request with the given name and value pairs.
func (m *MockAutheliaCtx) SetRouteParams(kv ...string) {
	rctx := chi.NewRouteContext()

	for i := 0; i+1 < len(kv); i += 2 {
		rctx.URLParams.Add(kv[i], kv[i+1])
	}

	m.Ctx.Request = m.Ctx.Request.WithContext(context.WithValue(m.Ctx.Request.Context(), chi.RouteCtxKey, rctx))
}

func (m *MockAutheliaCtx) LogEntryN(n int) *logrus.Entry {
	entries := m.Hook.AllEntries()

	if i := len(entries) - (1 + n); i < 0 {
		return nil
	} else {
		return entries[i]
	}
}

// AssertKO assert an error response from the service.
func (m *MockAutheliaCtx) AssertKO(t *testing.T, message middlewares.ErrorMessage, code int) {
	assert.Equal(t, code, m.Ctx.Response.StatusCode())
	assert.Equal(t, fmt.Sprintf("{\"status\":\"KO\",\"code\":\"%s\",\"message\":\"%s\"}", message.Code, message.Message), string(m.Ctx.Response.Body()))
}

// Assert401KO assert an error response from the service.
func (m *MockAutheliaCtx) Assert401KO(t *testing.T, message middlewares.ErrorMessage) {
	m.AssertKO(t, message, http.StatusUnauthorized)
}

// Assert403KO assert an error response from the service.
func (m *MockAutheliaCtx) Assert403KO(t *testing.T, message middlewares.ErrorMessage) {
	m.AssertKO(t, message, http.StatusForbidden)
}

// Assert404KO assert an error response from the service.
func (m *MockAutheliaCtx) Assert404KO(t *testing.T, message middlewares.ErrorMessage) {
	m.AssertKO(t, message, http.StatusNotFound)
}

// Assert500KO assert an error response from the service.
func (m *MockAutheliaCtx) Assert500KO(t *testing.T, message middlewares.ErrorMessage) {
	m.AssertKO(t, message, http.StatusInternalServerError)
}

// Assert200KO assert an error response from the service.
func (m *MockAutheliaCtx) Assert200KO(t *testing.T, message middlewares.ErrorMessage) {
	m.AssertKO(t, message, http.StatusOK)
}

// Assert200OK assert a successful response from the service.
func (m *MockAutheliaCtx) Assert200OK(t *testing.T, data interface{}) {
	assert.Equal(t, http.StatusOK, m.Ctx.Response.StatusCode())

	response := middlewares.OKResponse{
		Status: "OK",
		Data:   data,
	}

	b, err := json.Marshal(response)

	assert.NoError(t, err)
	assert.Equal(t, string(b), string(m.Ctx.Response.Body()))
}

func (m *MockAutheliaCtx) AssertLastLogMessageRegexp(t *testing.T, message, err *regexp.Regexp) {
	entry := m.Hook.LastEntry()

	require.NotNil(t, entry)

	if message != nil {
		assert.Regexp(t, message, entry.Message)
	}

	v, ok := entry.Data["error"]

	if err == nil {
		assert.False(t, ok)
		assert.Nil(t, v)
	} else {
		assert.True(t, ok)
		require.NotNil(t, v)

		theErr, ok := v.(error)
		assert.True(t, ok)
		require.NotNil(t, theErr)

		assert.Regexp(t, err, theErr.Error())
	}
}

func (m *MockAutheliaCtx) AssertLastLogMessage(t *testing.T, message, err string) {
	entry := m.Hook.LastEntry()

	require.NotNil(t, entry)

	assert.Equal(t, message, entry.Message)

	v, ok := entry.Data["error"]

	if err == "" {
		assert.False(t, ok)
		assert.Nil(t, v)
	} else {
		assert.True(t, ok)
		require.NotNil(t, v)

		theErr, ok := v.(error)
		assert.True(t, ok)
		require.NotNil(t, theErr)

		assert.EqualError(t, theErr, err)
	}
}

func (m *MockAutheliaCtx) AssertLogEntryAdvanced(t *testing.T, n int, level logrus.Level, message any, fields map[string]any) {
	entry := m.LogEntryN(n)

	require.NotNil(t, entry)

	assert.Equal(t, level, entry.Level)

	AssertIsStringEqualOrRegexp(t, message, entry.Message)

	for field, expected := range fields {
		require.Contains(t, entry.Data, field)

		AssertIsStringEqualOrRegexp(t, expected, entry.Data[field])
	}
}

// GetResponseData retrieves a response from the service.
func (m *MockAutheliaCtx) GetResponseData(t *testing.T, data interface{}) {
	okResponse := middlewares.OKResponse{}
	okResponse.Data = data
	err := json.Unmarshal(m.Ctx.Response.Body(), &okResponse)
	require.NoError(t, err)
}

// GetResponseError retrieves an error response from the service.
func (m *MockAutheliaCtx) GetResponseError(t *testing.T) (errResponse middlewares.ErrorResponse) {
	err := json.Unmarshal(m.Ctx.Response.Body(), &errResponse)
	require.NoError(t, err)

	return errResponse
}

func AssertIsStringEqualOrRegexp(t *testing.T, expected any, actual any) {
	t.Helper()

	switch v := expected.(type) {
	case string:
		switch a := actual.(type) {
		case error:
			assert.EqualError(t, a, v)
		default:
			assert.Equal(t, v, a)
		}
	case *regexp.Regexp:
		switch a := actual.(type) {
		case error:
			assert.Regexp(t, v, a.Error())
		default:
			assert.Regexp(t, v, a)
		}
	case nil:
		break
	default:
		t.Fatal("Expected value must be a string or Regexp")
	}
}
