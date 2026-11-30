// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/handler/openid"
	fjwt "authelia.com/provider/oauth2/token/jwt"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/headers"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/regulation"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/storage"
	"github.com/authelia/authelia/v4/internal/utils"
)

type AuthzSuite struct {
	suite.Suite

	implementation AuthzImplementation
	builder        *AuthzBuilder
	setRequest     func(ctx *middlewares.AutheliaCtx, method string, targetURI *url.URL, accept bool, xhr bool)
}

func (s *AuthzSuite) GetMock(config *schema.Configuration, targetURI *url.URL, session *session.UserSession) *mocks.MockAutheliaCtx {
	mock := mocks.NewMockAutheliaCtx(s.T())

	if session != nil {
		domain := mock.Ctx.GetCookieDomainFromTargetURI(targetURI)

		provider, err := mock.Ctx.GetCookieDomainSessionProvider(domain)
		s.Require().NoError(err)

		s.Require().NoError(provider.Save(mock.Ctx, session))
	}

	return mock
}

func (s *AuthzSuite) RequireParseRequestURI(rawURL string) *url.URL {
	u, err := url.ParseRequestURI(rawURL)

	s.Require().NoError(err)

	return u
}

func (s *AuthzSuite) ConfigureMockSessionProviderWithoutAutheliaURLs(mock *mocks.MockAutheliaCtx) {
	for i := range mock.Ctx.Configuration.Session.Cookies {
		mock.Ctx.Configuration.Session.Cookies[i].AutheliaURL = nil
	}

	mock.ResetSessionProvider()
}

func (s *AuthzSuite) Builder() (builder *AuthzBuilder) {
	if s.builder != nil {
		return s.builder
	}

	switch s.implementation {
	case AuthzImplExtAuthz:
		return NewAuthzBuilder().WithImplementationExtAuthz().WithEndpointHeaders(schema.DefaultServerConfiguration.Endpoints.Authz[schema.AuthzEndpointNameExtAuthz].Headers)
	case AuthzImplForwardAuth:
		return NewAuthzBuilder().WithImplementationForwardAuth().WithEndpointHeaders(schema.DefaultServerConfiguration.Endpoints.Authz[schema.AuthzEndpointNameForwardAuth].Headers)
	case AuthzImplAuthRequest:
		return NewAuthzBuilder().WithImplementationAuthRequest().WithEndpointHeaders(schema.DefaultServerConfiguration.Endpoints.Authz[schema.AuthzEndpointNameAuthRequest].Headers)
	case AuthzImplLegacy:
		return NewAuthzBuilder().WithImplementationLegacy()
	}

	s.T().FailNow()

	return
}

func (s *AuthzSuite) BuildWithDelayer() (authz *Authz) {
	authz = s.Builder().Build()

	s.ApplyTestDelayer(authz)

	return authz
}

func (s *AuthzSuite) ApplyTestDelayer(authz *Authz) {
	for i, v := range authz.strategies {
		switch strategy := v.(type) {
		case *HeaderAuthnStrategy:
			strategy.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

			authz.strategies[i] = strategy
		case *HeaderLegacyAuthnStrategy:
			strategy.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

			authz.strategies[i] = strategy
		}
	}
}

func (s *AuthzSuite) BuilderWithBearerScheme() (builder *AuthzBuilder) {
	proxyHeader := NewHeaderProxyAuthorizationAuthnStrategy(time.Duration(0), model.AuthorizationSchemeBasic.String(), model.AuthorizationSchemeBearer.String())
	proxyHeader.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

	proxyAuthHeader := NewHeaderProxyAuthorizationAuthRequestAuthnStrategy(time.Duration(0), model.AuthorizationSchemeBasic.String(), model.AuthorizationSchemeBearer.String())
	proxyAuthHeader.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

	legacyHeader := NewHeaderLegacyAuthnStrategy()
	legacyHeader.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

	switch s.implementation {
	case AuthzImplExtAuthz:
		return NewAuthzBuilder().WithImplementationExtAuthz().WithStrategies(proxyHeader, NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways()))
	case AuthzImplForwardAuth:
		return NewAuthzBuilder().WithImplementationForwardAuth().WithStrategies(proxyHeader, NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways()))
	case AuthzImplAuthRequest:
		return NewAuthzBuilder().WithImplementationAuthRequest().WithStrategies(proxyAuthHeader, NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways()))
	case AuthzImplLegacy:
		return NewAuthzBuilder().WithImplementationLegacy().WithStrategies(legacyHeader, NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways()))
	default:
		s.T().FailNow()
	}

	return nil
}

func (s *AuthzSuite) BuilderWithProxyAuthorizationBasicSchemeCached() (builder *AuthzBuilder) {
	proxyHeader := NewHeaderProxyAuthorizationAuthnStrategy(time.Minute, model.AuthorizationSchemeBasic.String(), model.AuthorizationSchemeBearer.String())
	proxyHeader.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

	proxyAuthHeader := NewHeaderProxyAuthorizationAuthRequestAuthnStrategy(time.Minute, model.AuthorizationSchemeBasic.String(), model.AuthorizationSchemeBearer.String())
	proxyAuthHeader.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

	legacyHeader := NewHeaderLegacyAuthnStrategy()
	legacyHeader.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

	switch s.implementation {
	case AuthzImplExtAuthz:
		return NewAuthzBuilder().WithImplementationExtAuthz().WithStrategies(proxyHeader, NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways()))
	case AuthzImplForwardAuth:
		return NewAuthzBuilder().WithImplementationForwardAuth().WithStrategies(proxyHeader, NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways()))
	case AuthzImplAuthRequest:
		return NewAuthzBuilder().WithImplementationAuthRequest().WithStrategies(proxyAuthHeader, NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways()))
	case AuthzImplLegacy:
		return NewAuthzBuilder().WithImplementationLegacy().WithStrategies(legacyHeader, NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways()))
	default:
		s.T().FailNow()
	}

	return nil
}

func (s *AuthzSuite) TestShouldNotBeAbleToParseBasicAuth() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	targetURI := s.RequireParseRequestURI("https://test.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpaaaaaaaaaaaaaaaa")

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	}
}

func (s *AuthzSuite) TestShouldApplyDefaultPolicy() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://test.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil)

	mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil)

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    true,
		Banned:        false,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://test.example.com",
		RequestMethod: http.MethodGet,
	}

	mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil)

	mock.UserProviderMock.
		EXPECT().
		CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).Return(true, nil)

	mock.UserProviderMock.
		EXPECT().
		GetDetailsCached(gomock.Eq("john")).
		Return(&authentication.UserDetails{Username: "john", Emails: []string{"john@example.com"}, Groups: []string{"dev", "admins"}}, nil)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusForbidden, mock.Ctx.Response.StatusCode())
	s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
	s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
}

func (s *AuthzSuite) TestShouldDenyObject() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	testCases := []struct {
		name  string
		value string
	}{
		{
			"NotProtected",
			"https://test.not-a-protected-domain.com",
		},
		{
			"Insecure",
			"http://test.example.com",
		},
		{
			"InvalidHostnameUnderscore",
			"https://foo_bar.example.com",
		},
		{
			"InvalidHostnameEmptyLabel",
			"https://test..example.com",
		},
	}

	authz := s.BuildWithDelayer()

	for _, tc := range testCases {
		s.T().Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			targetURI := s.RequireParseRequestURI(tc.value)

			s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

			handleAuthzRequest(authz, mock.Ctx)

			switch s.implementation {
			case AuthzImplLegacy:
				assert.Equal(t, http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
			default:
				assert.Equal(t, http.StatusBadRequest, mock.Ctx.Response.StatusCode())
			}
		})
	}
}

func (s *AuthzSuite) TestShouldApplyPolicyOfBypassDomain() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://bypass.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil)

	mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil)

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    true,
		Banned:        false,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://bypass.example.com",
		RequestMethod: http.MethodGet,
	}

	mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil)

	mock.UserProviderMock.EXPECT().
		CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
		Return(true, nil)

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq("john")).
		Return(&authentication.UserDetails{
			Username: "john",
			Emails:   []string{"john@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
	s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
}

func (s *AuthzSuite) TestShouldVerifyFailureToGetDetailsUsingBasicScheme() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq("john")).
		Return(nil, fmt.Errorf("generic failure"))

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	}
}

func (s *AuthzSuite) TestShouldMarkAuthenticationAttemptWhenUserNotFoundUsingBasicScheme() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(nil, authentication.ErrUserNotFound),
		mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
		mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attemptUnknownUser(mock, targetURI.String()))).Return(nil),
	)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
	}
}

func (s *AuthzSuite) TestShouldMarkAuthenticationAttemptWhenUserDetailsNilUsingBasicScheme() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(nil, nil),
		mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
		mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attemptUnknownUser(mock, targetURI.String()))).Return(nil),
	)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
	}
}

func (s *AuthzSuite) TestShouldCacheBasicSchemeUsingCanonicalUsername() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuilderWithProxyAuthorizationBasicSchemeCached().Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic Sm9objpwYXNzd29yZA==")

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    true,
		Banned:        false,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    targetURI.String(),
		RequestMethod: http.MethodGet,
	}

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("John")).Return(&authentication.UserDetails{Username: "john"}, nil),
		mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
		mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil),
		mock.UserProviderMock.EXPECT().
			CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).Return(true, nil),
		mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil),
	)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())

	resetTestRequest(mock.Ctx)
	mock.Ctx.Response.Reset()

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("john")).Return(&authentication.UserDetails{Username: "john"}, nil),
		mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
		mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil),
	)

	if s.implementation == AuthzImplLegacy {
		gomock.InOrder(
			mock.UserProviderMock.EXPECT().
				CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).Return(true, nil),
			mock.StorageMock.
				EXPECT().
				AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil),
		)
	}

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
}

func (s *AuthzSuite) TestShouldVerifyFailureToGetDetailsUsingBasicSchemeCached() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuilderWithProxyAuthorizationBasicSchemeCached().Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq("john")).
		Return(nil, fmt.Errorf("generic failure"))

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	}

	resetTestRequest(mock.Ctx)
	mock.Ctx.Response.Reset()

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq("john")).
		Return(nil, fmt.Errorf("generic failure"))

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	}
}

func (s *AuthzSuite) TestShouldVerifyFailureToCheckPasswordUsingBasicSchemeCached() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuilderWithProxyAuthorizationBasicSchemeCached().Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    false,
		Banned:        false,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://one-factor.example.com",
		RequestMethod: http.MethodGet,
	}

	gomock.InOrder(
		mock.UserProviderMock.
			EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(&authentication.UserDetails{Username: "john"}, nil),
		mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
		mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil),
		mock.UserProviderMock.EXPECT().
			CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
			Return(false, nil),
		mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil),
	)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	}

	resetTestRequest(mock.Ctx)
	mock.Ctx.Response.Reset()

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	gomock.InOrder(
		mock.UserProviderMock.
			EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(&authentication.UserDetails{Username: "john"}, nil),
		mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
		mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil),
		mock.UserProviderMock.EXPECT().
			CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
			Return(false, nil),
		mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil),
	)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	}
}

func (s *AuthzSuite) TestShouldVerifyErrorToCheckPasswordUsingBasicSchemeCached() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuilderWithProxyAuthorizationBasicSchemeCached().Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    false,
		Banned:        false,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://one-factor.example.com",
		RequestMethod: http.MethodGet,
	}

	gomock.InOrder(
		mock.UserProviderMock.
			EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(&authentication.UserDetails{Username: "john"}, nil),
		mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
		mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil),
		mock.UserProviderMock.EXPECT().
			CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
			Return(false, fmt.Errorf("bad data")),
		mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil),
	)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	}

	resetTestRequest(mock.Ctx)
	mock.Ctx.Response.Reset()

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	gomock.InOrder(
		mock.UserProviderMock.
			EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(&authentication.UserDetails{Username: "john"}, nil),
		mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
		mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil),
		mock.UserProviderMock.EXPECT().
			CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
			Return(false, fmt.Errorf("bad data")),
		mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil),
	)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	}
}

func (s *AuthzSuite) TestShouldRejectBannedUserUsingBasicScheme() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	expires := mock.Ctx.Providers.Clock.Now().Add(time.Minute)

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    false,
		Banned:        true,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://one-factor.example.com",
		RequestMethod: http.MethodGet,
	}

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(&authentication.UserDetails{Username: "john"}, nil),
		mock.StorageMock.EXPECT().
			LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).
			Return(nil, nil),
		mock.StorageMock.EXPECT().
			LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).
			Return([]model.BannedUser{{ID: 1, Username: "john", Expires: sql.NullTime{Time: expires, Valid: true}}}, nil),
		mock.StorageMock.EXPECT().
			AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).
			Return(nil),
	)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	}
}

func (s *AuthzSuite) TestShouldRejectBannedIPUsingBasicScheme() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	expires := mock.Ctx.Providers.Clock.Now().Add(time.Minute)

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    false,
		Banned:        true,
		Username:      model.NewIP(mock.Ctx.RemoteIP()).String(),
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://one-factor.example.com",
		RequestMethod: http.MethodGet,
	}

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(&authentication.UserDetails{Username: "john"}, nil),
		mock.StorageMock.EXPECT().
			LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).
			Return([]model.BannedIP{{ID: 1, IP: model.NewIP(mock.Ctx.RemoteIP()), Expires: sql.NullTime{Time: expires, Valid: true}}}, nil),
		mock.StorageMock.EXPECT().
			AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).
			Return(nil),
	)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	}
}

func (s *AuthzSuite) TestShouldRejectBannedCanonicalUserUsingBasicScheme() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic Sk9ITjpwYXNzd29yZA==")

	expires := mock.Ctx.Providers.Clock.Now().Add(time.Minute)

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    false,
		Banned:        true,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://one-factor.example.com",
		RequestMethod: http.MethodGet,
	}

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("JOHN")).
			Return(&authentication.UserDetails{Username: "john"}, nil),
		mock.StorageMock.EXPECT().
			LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).
			Return(nil, nil),
		mock.StorageMock.EXPECT().
			LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).
			Return([]model.BannedUser{{ID: 1, Username: "john", Expires: sql.NullTime{Time: expires, Valid: true}}}, nil),
		mock.StorageMock.EXPECT().
			AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).
			Return(nil),
	)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	}
}

func (s *AuthzSuite) TestShouldHandleBanCheckStorageErrorUsingBasicScheme() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(&authentication.UserDetails{Username: "john"}, nil),
		mock.StorageMock.EXPECT().
			LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).
			Return(nil, fmt.Errorf("database unreachable")),
	)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	}
}

func (s *AuthzSuite) TestShouldVerifyBypassWithErrorToGetDetailsUsingBasicScheme() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://bypass.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	mock.UserProviderMock.
		EXPECT().
		GetDetailsCached(gomock.Eq("john")).Return(nil, fmt.Errorf("generic failure"))

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
}

func (s *AuthzSuite) TestShouldVerifyBypassWithErrorToGetDetailsUsingBearerScheme() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	targetURI := s.RequireParseRequestURI("https://bypass.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Bearer am9objpwYXNzd29yZA==")

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
}

func (s *AuthzSuite) TestShouldVerifyBypassWithErrorToGetDetailsUsingBearerSchemePossibleToken() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	targetURI := s.RequireParseRequestURI("https://bypass.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Bearer authelia_at_aaaa.aaaaaa")

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
}

func (s *AuthzSuite) TestShouldVerifyOneFactorWithErrorToGetDetailsUsingBearerScheme() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuilderWithBearerScheme().Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Bearer am9objpwYXNzd29yZA==")

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplExtAuthz, AuthzImplForwardAuth:
		s.Equal(http.StatusFound, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	}
}

func (s *AuthzSuite) TestShouldVerifyOneFactorWithErrorToGetDetailsUsingBearerSchemePossibleToken() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuilderWithBearerScheme().Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Bearer authelia_at_aaaa.aaaaaa")

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplExtAuthz, AuthzImplForwardAuth:
		s.Equal(http.StatusFound, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	}
}

func (s *AuthzSuite) TestShouldAuthenticateAsClientUsingBearerSchemeClientCredentials() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	authz := s.BuilderWithBearerScheme().Build()

	s.ApplyTestDelayer(authz)

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	audience := []string{"https://one-factor.example.com", "https://one-factor.example.com/"}

	mock.Ctx.Configuration.IdentityProviders = schema.IdentityProviders{
		OIDC: &schema.IdentityProvidersOpenIDConnect{
			HMACSecret: "abcdefghijklmnopqrstuvwxyz123456",
			Discovery: schema.IdentityProvidersOpenIDConnectDiscovery{
				BearerAuthorization: true,
			},
			Clients: []schema.IdentityProvidersOpenIDConnectClient{
				{
					ID:                  "test-ccs-client",
					Scopes:              []string{oidc.ScopeAutheliaBearerAuthz},
					Audience:            audience,
					GrantTypes:          []string{oidc.GrantTypeClientCredentials},
					AuthorizationPolicy: "one_factor",
				},
			},
		},
	}

	mock.Ctx.Providers.OpenIDConnect = oidc.NewOpenIDConnectProvider(&mock.Ctx.Configuration, mock.StorageMock, mock.Ctx.Providers.Templates)

	client, err := mock.Ctx.Providers.OpenIDConnect.GetRegisteredClient(mock.Ctx, "test-ccs-client")
	s.Require().NoError(err)

	now := mock.Ctx.Providers.Clock.Now()

	session := &oidc.Session{
		ClientID:          "test-ccs-client",
		ClientCredentials: true,
		DefaultSession: &openid.DefaultSession{
			Headers: &fjwt.Headers{Extra: map[string]any{}},
			Claims: &fjwt.IDTokenClaims{
				Issuer:   "https://auth.example.com",
				Subject:  "test-ccs-client",
				IssuedAt: fjwt.NewNumericDate(now),
				Extra:    map[string]any{},
			},
			RequestedAt: now,
		},
	}

	requester := &oauthelia2.AccessRequest{
		GrantTypes: oauthelia2.Arguments{oidc.GrantTypeClientCredentials},
		Request: oauthelia2.Request{
			ID:                "request-ccs",
			RequestedAt:       now,
			Client:            client,
			RequestedScope:    oauthelia2.Arguments{oidc.ScopeAutheliaBearerAuthz},
			GrantedScope:      oauthelia2.Arguments{oidc.ScopeAutheliaBearerAuthz},
			RequestedAudience: oauthelia2.Arguments(audience),
			GrantedAudience:   oauthelia2.Arguments(audience),
			Session:           session,
			Form:              url.Values{},
		},
	}

	token, signature, err := mock.Ctx.Providers.OpenIDConnect.Strategy.Core.GenerateAccessToken(mock.Ctx, requester)
	s.Require().NoError(err)

	oauthSession, err := model.NewOAuth2SessionFromRequest(signature, requester)
	s.Require().NoError(err)

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Bearer "+token)

	mock.StorageMock.EXPECT().
		LoadOAuth2Session(gomock.Any(), gomock.Eq(storage.OAuth2SessionTypeAccessToken), gomock.Eq(signature)).
		Return(oauthSession, nil)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
	s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
}

func (s *AuthzSuite) TestShouldRejectBearerSchemeClientCredentialsWithoutBearerAuthzScope() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	authz := s.BuilderWithBearerScheme().Build()

	s.ApplyTestDelayer(authz)

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	audience := []string{"https://one-factor.example.com", "https://one-factor.example.com/"}

	mock.Ctx.Configuration.IdentityProviders = schema.IdentityProviders{
		OIDC: &schema.IdentityProvidersOpenIDConnect{
			HMACSecret: "abcdefghijklmnopqrstuvwxyz123456",
			Discovery: schema.IdentityProvidersOpenIDConnectDiscovery{
				BearerAuthorization: true,
			},
			Clients: []schema.IdentityProvidersOpenIDConnectClient{
				{
					ID:                  "test-ccs-client",
					Scopes:              []string{"openid"},
					Audience:            audience,
					GrantTypes:          []string{oidc.GrantTypeClientCredentials},
					AuthorizationPolicy: "one_factor",
				},
			},
		},
	}

	mock.Ctx.Providers.OpenIDConnect = oidc.NewOpenIDConnectProvider(&mock.Ctx.Configuration, mock.StorageMock, mock.Ctx.Providers.Templates)

	client, err := mock.Ctx.Providers.OpenIDConnect.GetRegisteredClient(mock.Ctx, "test-ccs-client")
	s.Require().NoError(err)

	now := mock.Ctx.Providers.Clock.Now()

	session := &oidc.Session{
		ClientID:          "test-ccs-client",
		ClientCredentials: true,
		DefaultSession: &openid.DefaultSession{
			Headers: &fjwt.Headers{Extra: map[string]any{}},
			Claims: &fjwt.IDTokenClaims{
				Issuer:   "https://auth.example.com",
				Subject:  "test-ccs-client",
				IssuedAt: fjwt.NewNumericDate(now),
				Extra:    map[string]any{},
			},
			RequestedAt: now,
		},
	}

	requester := &oauthelia2.AccessRequest{
		GrantTypes: oauthelia2.Arguments{oidc.GrantTypeClientCredentials},
		Request: oauthelia2.Request{
			ID:                "request-ccs-noauthz",
			RequestedAt:       now,
			Client:            client,
			RequestedScope:    oauthelia2.Arguments{"openid"},
			GrantedScope:      oauthelia2.Arguments{"openid"},
			RequestedAudience: oauthelia2.Arguments(audience),
			GrantedAudience:   oauthelia2.Arguments(audience),
			Session:           session,
			Form:              url.Values{},
		},
	}

	token, signature, err := mock.Ctx.Providers.OpenIDConnect.Strategy.Core.GenerateAccessToken(mock.Ctx, requester)
	s.Require().NoError(err)

	oauthSession, err := model.NewOAuth2SessionFromRequest(signature, requester)
	s.Require().NoError(err)

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Bearer "+token)

	mock.StorageMock.EXPECT().
		LoadOAuth2Session(gomock.Any(), gomock.Eq(storage.OAuth2SessionTypeAccessToken), gomock.Eq(signature)).
		Return(oauthSession, nil)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
	}
}

func (s *AuthzSuite) bearerSchemeClientCredentialsResourceScenario(target, strategy string, permitted, resource []string) (statusCode int) {
	authz := s.BuilderWithBearerScheme().Build()

	s.ApplyTestDelayer(authz)

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI(target)

	mock.Ctx.Configuration.IdentityProviders = schema.IdentityProviders{
		OIDC: &schema.IdentityProvidersOpenIDConnect{
			HMACSecret: "abcdefghijklmnopqrstuvwxyz123456",
			Discovery: schema.IdentityProvidersOpenIDConnectDiscovery{
				BearerAuthorization: true,
			},
			Clients: []schema.IdentityProvidersOpenIDConnectClient{
				{
					ID:                  "test-ccs-client",
					Scopes:              []string{oidc.ScopeAutheliaBearerAuthz},
					Resource:            permitted,
					ResourceStrategy:    strategy,
					GrantTypes:          []string{oidc.GrantTypeClientCredentials},
					AuthorizationPolicy: "one_factor",
				},
			},
		},
	}

	mock.Ctx.Providers.OpenIDConnect = oidc.NewOpenIDConnectProvider(&mock.Ctx.Configuration, mock.StorageMock, mock.Ctx.Providers.Templates)

	client, err := mock.Ctx.Providers.OpenIDConnect.GetRegisteredClient(mock.Ctx, "test-ccs-client")
	s.Require().NoError(err)

	now := mock.Ctx.Providers.Clock.Now()

	session := &oidc.Session{
		ClientID:          "test-ccs-client",
		ClientCredentials: true,
		DefaultSession: &openid.DefaultSession{
			Headers: &fjwt.Headers{Extra: map[string]any{}},
			Claims: &fjwt.IDTokenClaims{
				Issuer:   "https://auth.example.com",
				Subject:  "test-ccs-client",
				IssuedAt: fjwt.NewNumericDate(now),
				Extra:    map[string]any{},
			},
			RequestedAt: now,
		},
	}

	requester := &oauthelia2.AccessRequest{
		GrantTypes: oauthelia2.Arguments{oidc.GrantTypeClientCredentials},
		Request: oauthelia2.Request{
			ID:                "request-ccs-resource",
			RequestedAt:       now,
			Client:            client,
			RequestedScope:    oauthelia2.Arguments{oidc.ScopeAutheliaBearerAuthz},
			GrantedScope:      oauthelia2.Arguments{oidc.ScopeAutheliaBearerAuthz},
			RequestedResource: oauthelia2.Arguments(resource),
			GrantedResource:   oauthelia2.Arguments(resource),
			Session:           session,
			Form:              url.Values{},
		},
	}

	token, signature, err := mock.Ctx.Providers.OpenIDConnect.Strategy.Core.GenerateAccessToken(mock.Ctx, requester)
	s.Require().NoError(err)

	oauthSession, err := model.NewOAuth2SessionFromRequest(signature, requester)
	s.Require().NoError(err)

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Bearer "+token)

	mock.StorageMock.EXPECT().
		LoadOAuth2Session(gomock.Any(), gomock.Eq(storage.OAuth2SessionTypeAccessToken), gomock.Eq(signature)).
		Return(oauthSession, nil)

	handleAuthzRequest(authz, mock.Ctx)

	return mock.Ctx.Response.StatusCode()
}

func (s *AuthzSuite) ExpectedBearerRejectionStatusCode() (statusCode int) {
	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		return http.StatusUnauthorized
	default:
		return http.StatusProxyAuthRequired
	}
}

func (s *AuthzSuite) TestShouldAuthenticateAsClientUsingBearerSchemeResourceIndicatorPrefix() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	s.Equal(http.StatusOK, s.bearerSchemeClientCredentialsResourceScenario(
		"https://one-factor.example.com/api/v1/users",
		oidc.StrategyPrefix,
		[]string{"https://one-factor.example.com"},
		[]string{"https://one-factor.example.com"},
	))
}

func (s *AuthzSuite) TestShouldAuthenticateAsClientUsingBearerSchemeResourceIndicatorPrefixWithPath() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	s.Equal(http.StatusOK, s.bearerSchemeClientCredentialsResourceScenario(
		"https://one-factor.example.com/api/v1/users",
		oidc.StrategyPrefix,
		[]string{"https://one-factor.example.com/api"},
		[]string{"https://one-factor.example.com/api"},
	))
}

func (s *AuthzSuite) TestShouldAuthenticateAsClientUsingBearerSchemeResourceIndicatorPrefixWithQuery() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	s.Equal(http.StatusOK, s.bearerSchemeClientCredentialsResourceScenario(
		"https://one-factor.example.com/api/v1/users?page=2&sort=name",
		oidc.StrategyPrefix,
		[]string{"https://one-factor.example.com/api"},
		[]string{"https://one-factor.example.com/api"},
	))
}

func (s *AuthzSuite) TestShouldAuthenticateAsClientUsingBearerSchemeResourceIndicatorPrefixWithDotSegments() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	s.Equal(http.StatusOK, s.bearerSchemeClientCredentialsResourceScenario(
		"https://one-factor.example.com/api/v1/../v2/users",
		oidc.StrategyPrefix,
		[]string{"https://one-factor.example.com/api"},
		[]string{"https://one-factor.example.com/api"},
	))
}

func (s *AuthzSuite) TestShouldRejectBearerSchemeResourceIndicatorWithDotSegmentsOutsideGrantedPrefix() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	s.Equal(s.ExpectedBearerRejectionStatusCode(), s.bearerSchemeClientCredentialsResourceScenario(
		"https://one-factor.example.com/api/../admin",
		oidc.StrategyPrefix,
		[]string{"https://one-factor.example.com/api"},
		[]string{"https://one-factor.example.com/api"},
	))
}

func (s *AuthzSuite) TestShouldRejectBearerSchemeResourceIndicatorOutsideGrantedPrefix() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	s.Equal(s.ExpectedBearerRejectionStatusCode(), s.bearerSchemeClientCredentialsResourceScenario(
		"https://one-factor.example.com/admin",
		oidc.StrategyPrefix,
		[]string{"https://one-factor.example.com"},
		[]string{"https://one-factor.example.com/api"},
	))
}

func (s *AuthzSuite) TestShouldRejectBearerSchemeResourceIndicatorOnPartialPathSegment() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	s.Equal(s.ExpectedBearerRejectionStatusCode(), s.bearerSchemeClientCredentialsResourceScenario(
		"https://one-factor.example.com/apiv2",
		oidc.StrategyPrefix,
		[]string{"https://one-factor.example.com"},
		[]string{"https://one-factor.example.com/api"},
	))
}

func (s *AuthzSuite) TestShouldRejectBearerSchemeResourceIndicatorNotPermittedByClientResource() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	s.Equal(s.ExpectedBearerRejectionStatusCode(), s.bearerSchemeClientCredentialsResourceScenario(
		"https://one-factor.example.com/admin",
		oidc.StrategyPrefix,
		[]string{"https://one-factor.example.com/api"},
		[]string{"https://one-factor.example.com"},
	))
}

func (s *AuthzSuite) TestShouldAuthenticateAsClientUsingBearerSchemeResourceIndicatorExactByDefault() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	s.Equal(http.StatusOK, s.bearerSchemeClientCredentialsResourceScenario(
		"https://one-factor.example.com/api?page=2",
		"",
		[]string{"https://one-factor.example.com/api"},
		[]string{"https://one-factor.example.com/api"},
	))
}

func (s *AuthzSuite) TestShouldRejectBearerSchemeResourceIndicatorSubpathByDefault() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	s.Equal(s.ExpectedBearerRejectionStatusCode(), s.bearerSchemeClientCredentialsResourceScenario(
		"https://one-factor.example.com/api/v1/users",
		"",
		[]string{"https://one-factor.example.com/api"},
		[]string{"https://one-factor.example.com/api"},
	))
}

func (s *AuthzSuite) TestShouldNotFailOnMissingEmail() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	authz := s.Builder().WithConfig(&mock.Ctx.Configuration).Build()

	targetURI := s.RequireParseRequestURI("https://bypass.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	userSession, err := mock.Ctx.GetSession()
	s.Require().NoError(err)

	userSession.Username = testUsername
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	userSession.RefreshTTL = mock.Clock.Now().Add(5 * time.Minute)

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq(testUsername)).
		Return(&authentication.UserDetails{
			Username:    testUsername,
			DisplayName: "John Smith",
			Groups:      []string{"abc", "123"},
		}, nil)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal(testUsername, mock.Ctx.Response.Header().Get(headerRemoteUser))
	s.Equal("John Smith", mock.Ctx.Response.Header().Get(headerRemoteName))
	s.Equal("abc,123", mock.Ctx.Response.Header().Get(headerRemoteGroups))
}

func (s *AuthzSuite) TestShouldSetHeadersFromExtendedUserAttributes() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	authz := s.Builder().WithConfig(&mock.Ctx.Configuration).WithEndpointHeaders(map[string]schema.ServerEndpointsAuthzHeader{
		schema.HeaderRemoteUser: {UserAttribute: expression.AttributeUserUsername},
		"Remote-Given-Name":     {UserAttribute: expression.AttributeUserGivenName},
		"Remote-Teams":          {UserAttribute: "teams"},
		"Remote-Employee-Id":    {UserAttribute: "employee_id"},
		"Remote-Contractor":     {UserAttribute: "contractor"},
		"Remote-Unknown":        {UserAttribute: "unknown"},
	}).Build()

	targetURI := s.RequireParseRequestURI("https://bypass.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	userSession, err := mock.Ctx.GetSession()
	s.Require().NoError(err)

	userSession.Username = testUsername
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	userSession.RefreshTTL = mock.Clock.Now().Add(5 * time.Minute)

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	mock.UserProviderMock.EXPECT().
		GetDetailsExtendedCached(gomock.Eq(testUsername)).
		Return(&authentication.UserDetailsExtended{
			GivenName: "John",
			UserDetails: &authentication.UserDetails{
				Username:    testUsername,
				DisplayName: "John Smith",
				Groups:      []string{"admins", "dev"},
				Emails:      []string{"john@example.com"},
			},
			Extra: map[string]any{
				"teams":       []any{"devs", "ops"},
				"employee_id": float64(10000000),
				"contractor":  false,
			},
		}, nil).Times(1)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal(testUsername, mock.Ctx.Response.Header().Get(headerRemoteUser))
	s.Equal("John", mock.Ctx.Response.Header().Get("Remote-Given-Name"))
	s.Equal("devs,ops", mock.Ctx.Response.Header().Get("Remote-Teams"))
	s.Equal("10000000", mock.Ctx.Response.Header().Get("Remote-Employee-Id"))
	s.Equal("false", mock.Ctx.Response.Header().Get("Remote-Contractor"))
	s.Equal("", mock.Ctx.Response.Header().Get("Remote-Unknown"))
}

func (s *AuthzSuite) TestShouldNotAuthenticateWhenExtendedUserDetailsAreEmpty() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	testCases := []struct {
		name    string
		details *authentication.UserDetailsExtended
	}{
		{"ShouldHandleNil", nil},
		{"ShouldHandleEmptyUsername", &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			mock := mocks.NewMockAutheliaCtx(s.T())

			defer mock.Close()

			setUpMockClock(mock)

			authz := s.Builder().WithConfig(&mock.Ctx.Configuration).WithEndpointHeaders(map[string]schema.ServerEndpointsAuthzHeader{
				schema.HeaderRemoteUser: {UserAttribute: expression.AttributeUserUsername},
				"Remote-Given-Name":     {UserAttribute: expression.AttributeUserGivenName},
			}).Build()

			targetURI := s.RequireParseRequestURI("https://bypass.example.com")

			s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

			userSession, err := mock.Ctx.GetSession()
			s.Require().NoError(err)

			userSession.Username = testUsername
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true
			userSession.RefreshTTL = mock.Clock.Now().Add(5 * time.Minute)

			s.Require().NoError(mock.Ctx.SaveSession(&userSession))

			mock.UserProviderMock.EXPECT().
				GetDetailsExtendedCached(gomock.Eq(testUsername)).
				Return(tc.details, nil).Times(1)

			handleAuthzRequest(authz, mock.Ctx)

			s.Equal("", mock.Ctx.Response.Header().Get(headerRemoteUser))
			s.Equal("", mock.Ctx.Response.Header().Get("Remote-Given-Name"))

			userSession, err = mock.Ctx.GetSession()
			s.Require().NoError(err)

			s.Equal("", userSession.Username)
		})
	}
}

func (s *AuthzSuite) TestShouldSetDefaultHeadersFromCachedUserDetails() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	authz := s.Builder().WithConfig(&mock.Ctx.Configuration).Build()

	targetURI := s.RequireParseRequestURI("https://bypass.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	userSession, err := mock.Ctx.GetSession()
	s.Require().NoError(err)

	userSession.Username = testUsername
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	userSession.RefreshTTL = mock.Clock.Now().Add(5 * time.Minute)

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	mock.UserProviderMock.EXPECT().GetDetails(gomock.Any()).Times(0)
	mock.UserProviderMock.EXPECT().GetDetailsExtended(gomock.Any()).Times(0)
	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq(testUsername)).
		Return(&authentication.UserDetails{
			Username:    testUsername,
			DisplayName: "John Smith",
			Groups:      []string{"admins", "dev"},
			Emails:      []string{"john@example.com"},
		}, nil).Times(1)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal(testUsername, mock.Ctx.Response.Header().Get(headerRemoteUser))
	s.Equal("John Smith", mock.Ctx.Response.Header().Get(headerRemoteName))
	s.Equal("admins,dev", mock.Ctx.Response.Header().Get(headerRemoteGroups))
	s.Equal("john@example.com", mock.Ctx.Response.Header().Get(headerRemoteEmail))
}

func (s *AuthzSuite) TestShouldApplyPolicyOfOneFactorDomain() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil)

	mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil)

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    true,
		Banned:        false,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://one-factor.example.com",
		RequestMethod: http.MethodGet,
	}

	mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil)

	mock.UserProviderMock.EXPECT().
		CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
		Return(true, nil)

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq("john")).
		Return(&authentication.UserDetails{
			Username: "john",
			Emails:   []string{"john@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
	s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
}

func (s *AuthzSuite) TestShouldApplyPolicyOfOneFactorDomainCached() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuilderWithProxyAuthorizationBasicSchemeCached().Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    true,
		Banned:        false,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://one-factor.example.com",
		RequestMethod: http.MethodGet,
	}

	if s.implementation == AuthzImplLegacy {
		gomock.InOrder(
			mock.UserProviderMock.EXPECT().
				GetDetailsCached(gomock.Eq("john")).
				Return(&authentication.UserDetails{
					Username: "john",
					Emails:   []string{"john@example.com"},
					Groups:   []string{"dev", "admins"},
				}, nil),
			mock.StorageMock.
				EXPECT().
				LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
			mock.StorageMock.
				EXPECT().
				LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil),
			mock.UserProviderMock.EXPECT().
				CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
				Return(true, nil),
			mock.StorageMock.
				EXPECT().
				AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil),
			mock.UserProviderMock.EXPECT().
				GetDetailsCached(gomock.Eq("john")).
				Return(&authentication.UserDetails{
					Username: "john",
					Emails:   []string{"john@example.com"},
					Groups:   []string{"dev", "admins"},
				}, nil),
			mock.StorageMock.
				EXPECT().
				LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
			mock.StorageMock.
				EXPECT().
				LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil),
			mock.UserProviderMock.EXPECT().
				CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
				Return(true, nil),
			mock.StorageMock.
				EXPECT().
				AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil),
		)
	} else {
		gomock.InOrder(
			mock.UserProviderMock.EXPECT().
				GetDetailsCached(gomock.Eq("john")).
				Return(&authentication.UserDetails{
					Username: "john",
					Emails:   []string{"john@example.com"},
					Groups:   []string{"dev", "admins"},
				}, nil),
			mock.StorageMock.
				EXPECT().
				LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
			mock.StorageMock.
				EXPECT().
				LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil),
			mock.UserProviderMock.EXPECT().
				CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
				Return(true, nil),
			mock.StorageMock.
				EXPECT().
				AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil),
			mock.UserProviderMock.EXPECT().
				GetDetailsCached(gomock.Eq("john")).
				Return(&authentication.UserDetails{
					Username: "john",
					Emails:   []string{"john@example.com"},
					Groups:   []string{"dev", "admins"},
				}, nil),
			mock.StorageMock.
				EXPECT().
				LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
			mock.StorageMock.
				EXPECT().
				LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil),
		)
	}

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
	s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))

	resetTestRequest(mock.Ctx)
	mock.Ctx.Response.Reset()

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
	s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
}

func (s *AuthzSuite) TestShouldHandleAnyCaseSchemeParameter() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	testCases := []struct {
		name, scheme string
	}{
		{"Standard", "Basic"},
		{"LowerCase", "basic"},
		{"UpperCase", "BASIC"},
		{"MixedCase", "BaSIc"},
	}

	authz := s.BuildWithDelayer()

	for _, tc := range testCases {
		s.T().Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(s.T())

			defer mock.Close()

			setUpMockClock(mock)

			targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

			s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

			mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, fmt.Sprintf("%s am9objpwYXNzd29yZA==", tc.scheme))

			mock.StorageMock.
				EXPECT().
				LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil)

			mock.StorageMock.
				EXPECT().
				LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil)

			attempt := model.AuthenticationAttempt{
				Time:          mock.Ctx.Providers.Clock.Now(),
				Successful:    true,
				Banned:        false,
				Username:      "john",
				Type:          regulation.AuthType1FA,
				RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
				RequestURI:    "https://one-factor.example.com",
				RequestMethod: http.MethodGet,
			}

			mock.StorageMock.
				EXPECT().
				AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil)

			mock.UserProviderMock.EXPECT().
				CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
				Return(true, nil)

			mock.UserProviderMock.EXPECT().
				GetDetailsCached(gomock.Eq("john")).
				Return(&authentication.UserDetails{
					Username: "john",
					Emails:   []string{"john@example.com"},
					Groups:   []string{"dev", "admins"},
				}, nil)

			handleAuthzRequest(authz, mock.Ctx)

			s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
			s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
			s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
		})
	}
}

func (s *AuthzSuite) TestShouldApplyPolicyOfTwoFactorDomain() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://two-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil)

	mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil)

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    true,
		Banned:        false,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://two-factor.example.com",
		RequestMethod: http.MethodGet,
	}

	mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil)

	mock.UserProviderMock.EXPECT().
		CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
		Return(true, nil)

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq("john")).
		Return(&authentication.UserDetails{
			Username: "john",
			Emails:   []string{"john@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	default:
		s.Equal(http.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
	}
}

func (s *AuthzSuite) TestShouldApplyPolicyOfDenyDomain() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://deny.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	mock.StorageMock.
		EXPECT().
		LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil)

	mock.StorageMock.
		EXPECT().
		LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil)

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    true,
		Banned:        false,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://deny.example.com",
		RequestMethod: http.MethodGet,
	}

	mock.StorageMock.
		EXPECT().
		AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil)

	mock.UserProviderMock.EXPECT().
		CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
		Return(true, nil)

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq("john")).
		Return(&authentication.UserDetails{
			Username: "john",
			Emails:   []string{"john@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusForbidden, mock.Ctx.Response.StatusCode())
	s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
	s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
}

func (s *AuthzSuite) TestShouldApplyPolicyOfOneFactorDomainWithAuthorizationHeader() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	builder := s.Builder()

	header := NewHeaderAuthorizationAuthnStrategy(time.Duration(0), "basic")
	header.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

	headerProxy := NewHeaderProxyAuthorizationAuthnStrategy(time.Duration(0), "basic")
	headerProxy.delay = header.delay

	builder = builder.WithStrategies(
		header,
		headerProxy,
		NewCookieSessionAuthnStrategy(builder.config.RefreshInterval),
	)

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.Authorization, "Basic am9objpwYXNzd29yZA==")

	switch s.implementation {
	case AuthzImplLegacy:
		break
	default:
		mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil)

		mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil)

		attempt := model.AuthenticationAttempt{
			Time:          mock.Ctx.Providers.Clock.Now(),
			Successful:    true,
			Banned:        false,
			Username:      "john",
			Type:          regulation.AuthType1FA,
			RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
			RequestURI:    "https://one-factor.example.com",
			RequestMethod: http.MethodGet,
		}

		mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil)
	}

	mock.UserProviderMock.EXPECT().
		CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
		Return(true, nil)

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq("john")).
		Return(&authentication.UserDetails{
			Username: "john",
			Emails:   []string{"john@example.com"},
			Groups:   []string{"dev", "admins"},
		}, nil)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal("", mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
	s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
}

func (s *AuthzSuite) TestShouldHandleAuthzWithoutHeaderNoCookie() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	builder := s.Builder()

	header := NewHeaderAuthorizationAuthnStrategy(time.Duration(0), "basic")
	header.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

	headerAuth := NewHeaderProxyAuthorizationAuthRequestAuthnStrategy(time.Duration(0), "basic")
	headerAuth.delay = header.delay

	builder = builder.WithStrategies(
		header,
		headerAuth,
	)

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
	s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
}

func (s *AuthzSuite) TestShouldHandleAuthzWithEmptyAuthorizationHeader() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	builder := s.Builder()

	header := NewHeaderAuthorizationAuthnStrategy(time.Duration(0), "basic")
	header.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

	headerProxy := NewHeaderProxyAuthorizationAuthRequestAuthnStrategy(time.Duration(0), "basic")
	headerProxy.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

	builder = builder.WithStrategies(
		header,
		headerProxy,
	)

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.Authorization, "")

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
	s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
}

func (s *AuthzSuite) TestShouldHandleAuthzWithAuthorizationHeaderInvalidPassword() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	builder := s.Builder()

	header := NewHeaderAuthorizationAuthnStrategy(time.Duration(0), "basic")
	header.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

	headerProxy := NewHeaderProxyAuthorizationAuthRequestAuthnStrategy(time.Duration(0), "basic")
	headerProxy.delay = header.delay

	builder = builder.WithStrategies(
		header,
		headerProxy,
	)

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.Authorization, "Basic am9objpwYXNzd29yZA==")

	switch s.implementation {
	case AuthzImplLegacy:
		break
	default:
		mock.UserProviderMock.
			EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(&authentication.UserDetails{Username: "john"}, nil)

		mock.StorageMock.
			EXPECT().
			LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil)

		mock.StorageMock.
			EXPECT().
			LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil)

		attempt := model.AuthenticationAttempt{
			Time:          mock.Ctx.Providers.Clock.Now(),
			Successful:    false,
			Banned:        false,
			Username:      "john",
			Type:          regulation.AuthType1FA,
			RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
			RequestURI:    "https://one-factor.example.com",
			RequestMethod: http.MethodGet,
		}

		mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil)
	}

	mock.UserProviderMock.EXPECT().
		CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
		Return(false, nil)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
	s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
}

func (s *AuthzSuite) TestShouldHandleAuthzWithIncorrectAuthHeader() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	builder := s.Builder()

	header := NewHeaderAuthorizationAuthnStrategy(time.Duration(0), "basic")
	header.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

	builder = builder.WithStrategies(
		header,
	)

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headers.ProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	s.Equal(`Basic realm="Authorization Required"`, mock.Ctx.Response.Header().Get(headers.WWWAuthenticate))
	s.Equal("", mock.Ctx.Response.Header().Get(headers.ProxyAuthenticate))
}

func (s *AuthzSuite) TestShouldLogSessionUserDetailsFailureAndKeepSession() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	testCases := []struct {
		name    string
		target  string
		level   logrus.Level
		message string
	}{
		{"ShouldLogErrorForOneFactorRule", "https://one-factor.example.com", logrus.ErrorLevel, "Error occurred while attempting to authenticate a request"},
		{"ShouldLogErrorForSubjectRule", "https://admin.example.com", logrus.ErrorLevel, "Error occurred while attempting to authenticate a request"},
		{"ShouldLogDebugForBypassRule", "https://bypass.example.com", logrus.DebugLevel, "The matched rule was a bypass rule however an error occurred processing the authorization request"},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			authz := s.Builder().Build()

			mock := mocks.NewMockAutheliaCtx(s.T())

			defer mock.Close()

			setUpMockClock(mock)

			mock.Hook.Reset()

			mock.Ctx.Logger.Logger.SetLevel(logrus.DebugLevel)

			s.setRequest(mock.Ctx, http.MethodGet, s.RequireParseRequestURI(tc.target), true, false)

			userSession, err := mock.Ctx.GetSession()
			s.Require().NoError(err)

			userSession.Username = testUsername
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true
			userSession.RefreshTTL = mock.Clock.Now().Add(5 * time.Minute)

			s.Require().NoError(mock.Ctx.SaveSession(&userSession))

			mock.UserProviderMock.EXPECT().
				GetDetailsCached(gomock.Eq(testUsername)).
				Return(nil, fmt.Errorf("backend unreachable"))

			handleAuthzRequest(authz, mock.Ctx)

			var entries []*logrus.Entry

			for _, entry := range mock.Hook.AllEntries() {
				if entry.Message == tc.message {
					entries = append(entries, entry)
				}
			}

			s.Require().Len(entries, 1)
			s.Equal(tc.level, entries[0].Level)
			s.EqualError(entries[0].Data["error"].(error), "failed to retrieve user details: backend unreachable")

			current, err := mock.Ctx.GetSession()
			s.Require().NoError(err)
			s.Equal(testUsername, current.Username)
		})
	}
}

func (s *AuthzSuite) TestShouldNotDestroySessionWhenInactiveForTooLongRememberMe() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	builder := s.Builder()

	builder = builder.WithStrategies(
		NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDuration(testInactivity)),
	)

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	mock.Ctx.Configuration.Session.Cookies[0].Inactivity = testInactivity
	mock.ResetSessionProvider()

	targetURI := s.RequireParseRequestURI("https://two-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	userSession, err := mock.Ctx.GetSession()
	s.Require().NoError(err)

	userSession.Username = testUsername
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	userSession.AuthenticationMethodRefs.WebAuthn = true
	userSession.LastActivity = 0
	userSession.KeepMeLoggedIn = true
	userSession.RefreshTTL = mock.Clock.Now().Add(5 * time.Minute)

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq(testUsername)).
		Return(&authentication.UserDetails{Username: testUsername}, nil)

	handleAuthzRequest(authz, mock.Ctx)

	userSession, err = mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal(testUsername, userSession.Username)
	s.Equal(authentication.TwoFactor, userSession.AuthenticationLevel(false))
	s.Equal(int64(0), userSession.LastActivity)
}

func (s *AuthzSuite) TestShouldNotDestroySessionWhenNotInactiveForTooLong() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	builder := s.Builder()

	builder = builder.WithStrategies(
		NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDuration(testInactivity)),
	)

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	mock.Ctx.Configuration.Session.Cookies[0].Inactivity = testInactivity
	mock.ResetSessionProvider()

	targetURI := s.RequireParseRequestURI("https://two-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	last := mock.Clock.Now().Add(-1 * time.Second)

	userSession, err := mock.Ctx.GetSession()
	s.Require().NoError(err)

	userSession.Username = testUsername
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	userSession.AuthenticationMethodRefs.WebAuthn = true
	userSession.LastActivity = last.Unix()
	userSession.RefreshTTL = mock.Clock.Now().Add(5 * time.Minute)

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq(testUsername)).
		Return(&authentication.UserDetails{Username: testUsername}, nil)

	handleAuthzRequest(authz, mock.Ctx)

	userSession, err = mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal(testUsername, userSession.Username)
	s.Equal(authentication.TwoFactor, userSession.AuthenticationLevel(false))
	s.Equal(last.Unix(), userSession.LastActivity)
}

func (s *AuthzSuite) TestShouldNotDestroySessionWhenHittingForbiddenResources() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	builder := s.Builder()

	builder = builder.WithStrategies(
		NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDuration(testInactivity)),
	)

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	mock.Ctx.Configuration.Session.Cookies[0].Inactivity = testInactivity
	mock.ResetSessionProvider()

	targetURI := s.RequireParseRequestURI("https://deny.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	last := mock.Clock.Now().Add(-3 * time.Second)

	userSession, err := mock.Ctx.GetSession()
	s.Require().NoError(err)

	userSession.Username = testUsername
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	userSession.AuthenticationMethodRefs.WebAuthn = true
	userSession.LastActivity = last.Unix()
	userSession.RefreshTTL = mock.Clock.Now().Add(5 * time.Minute)

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq(testUsername)).
		Return(&authentication.UserDetails{Username: testUsername}, nil)

	handleAuthzRequest(authz, mock.Ctx)

	userSession, err = mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal(testUsername, userSession.Username)
	s.Equal(authentication.TwoFactor, userSession.AuthenticationLevel(false))
	s.Equal(last.Unix(), userSession.LastActivity)
}

func (s *AuthzSuite) TestShouldNotRefreshUserDetailsFromBackendWhenRefreshDisabled() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	builder := s.Builder()

	builder = builder.WithStrategies(
		NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationNever()),
	)

	authz := builder.Build()

	user := &authentication.UserDetails{
		Username: "john",
		Groups: []string{
			"admin",
			"users",
		},
		Emails: []string{
			"john@example.com",
		},
	}

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	mock.Clock.Set(time.Now())

	mock.Ctx.Providers.Clock = &mock.Clock
	mock.Ctx.Configuration.AuthenticationBackend.RefreshInterval = schema.NewRefreshIntervalDurationNever()
	mock.Ctx.Configuration.Session.Cookies[0].Inactivity = testInactivity
	mock.ResetSessionProvider()

	targetURI := s.RequireParseRequestURI("https://two-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	userSession, err := mock.Ctx.GetSession()
	s.Require().NoError(err)

	userSession.Username = user.Username
	userSession.KeepMeLoggedIn = true
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	userSession.AuthenticationMethodRefs.WebAuthn = true
	userSession.LastActivity = mock.Clock.Now().Unix()

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq(testUsername)).
		Return(user, nil).
		Times(3)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())

	targetURI = s.RequireParseRequestURI("https://admin.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())

	userSession, err = mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal(user.Username, userSession.Username)
	s.Equal(authentication.TwoFactor, userSession.AuthenticationLevel(false))
	s.Equal(mock.Clock.Now().Unix(), userSession.LastActivity)
	s.Equal(utils.RFC3339Zero, userSession.RefreshTTL.Unix())

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())

	userSession, err = mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal(user.Username, userSession.Username)
	s.Equal(authentication.TwoFactor, userSession.AuthenticationLevel(false))
	s.Equal(mock.Clock.Now().Unix(), userSession.LastActivity)
	s.Equal(utils.RFC3339Zero, userSession.RefreshTTL.Unix())
}

func (s *AuthzSuite) TestShouldDestroySessionWhenUserDoesNotExist() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	builder := s.Builder()

	builder = builder.WithStrategies(
		NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDuration(5 * time.Minute)),
	)

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	mock.Ctx.Configuration.Session.Cookies[0].Inactivity = testInactivity
	mock.ResetSessionProvider()

	targetURI := s.RequireParseRequestURI("https://two-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	user := &authentication.UserDetails{
		Username: "john",
		Groups: []string{
			"admin",
			"users",
		},
		Emails: []string{
			"john@example.com",
		},
	}

	userSession, err := mock.Ctx.GetSession()
	s.Require().NoError(err)

	userSession.Username = user.Username
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	userSession.AuthenticationMethodRefs.WebAuthn = true
	userSession.LastActivity = mock.Clock.Now().Unix()
	userSession.RefreshTTL = mock.Clock.Now().Add(-1 * time.Minute)
	userSession.KeepMeLoggedIn = true

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(user, nil).
			Times(1),
		mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(nil, authentication.ErrUserNotFound).
			Times(1),
	)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())

	userSession, err = mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal(mock.Clock.Now().Add(5*time.Minute).Unix(), userSession.RefreshTTL.Unix())

	userSession.RefreshTTL = mock.Clock.Now().Add(-1 * time.Minute)

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(http.StatusFound, mock.Ctx.Response.StatusCode())
	}

	userSession, err = mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal("", userSession.Username)
	s.Equal(authentication.NotAuthenticated, userSession.AuthenticationLevel(false))
	s.True(userSession.IsAnonymous())
}

func (s *AuthzSuite) TestShouldUpdateRemovedUserGroupsFromBackendAndDeny() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	builder := s.Builder()

	builder = builder.WithStrategies(
		NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDuration(5 * time.Minute)),
	)

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	mock.Ctx.Configuration.Session.Cookies[0].Inactivity = testInactivity
	mock.ResetSessionProvider()

	targetURI := s.RequireParseRequestURI("https://admin.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	user := &authentication.UserDetails{
		Username: "john",
		Groups: []string{
			"admin",
			"users",
		},
		Emails: []string{
			"john@example.com",
		},
	}

	userSession, err := mock.Ctx.GetSession()
	s.Require().NoError(err)

	userSession.Username = user.Username
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	userSession.AuthenticationMethodRefs.WebAuthn = true
	userSession.LastActivity = mock.Clock.Now().Unix()
	userSession.RefreshTTL = mock.Clock.Now().Add(-1 * time.Minute)
	userSession.KeepMeLoggedIn = true

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(user, nil).
			Times(1),
		mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(&authentication.UserDetails{
				Username: "john",
				Groups: []string{
					"users",
				},
				Emails: []string{
					"john@example.com",
				},
			}, nil).
			Times(1),
	)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())

	mock.Clock.Set(mock.Clock.Now().Add(6 * time.Minute))

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusForbidden, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(http.StatusFound, mock.Ctx.Response.StatusCode())
	}
}

func (s *AuthzSuite) TestShouldUpdateAddedUserGroupsFromBackendAndDeny() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	builder := s.Builder()

	builder = builder.WithStrategies(
		NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDuration(5 * time.Minute)),
	)

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	mock.Ctx.Configuration.Session.Cookies[0].Inactivity = testInactivity
	mock.ResetSessionProvider()

	targetURI := s.RequireParseRequestURI("https://admin.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	user := &authentication.UserDetails{
		Username: "john",
		Groups: []string{
			"users",
		},
		Emails: []string{
			"john@example.com",
		},
	}

	userSession, err := mock.Ctx.GetSession()
	s.Require().NoError(err)

	userSession.Username = user.Username
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	userSession.AuthenticationMethodRefs.WebAuthn = true
	userSession.LastActivity = mock.Clock.Now().Unix()
	userSession.RefreshTTL = mock.Clock.Now().Add(-1 * time.Minute)
	userSession.KeepMeLoggedIn = true

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	gomock.InOrder(
		mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(user, nil).
			Times(1),
		mock.UserProviderMock.EXPECT().
			GetDetailsCached(gomock.Eq("john")).
			Return(&authentication.UserDetails{
				Username: "john",
				Groups: []string{
					"admin",
					"users",
				},
				Emails: []string{
					"john@example.com",
				},
			}, nil).
			Times(1),
	)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusForbidden, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(http.StatusFound, mock.Ctx.Response.StatusCode())
	}

	mock.Clock.Set(mock.Clock.Now().Add(6 * time.Minute))

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())
}

func (s *AuthzSuite) TestShouldCheckValidSessionUsernameHeaderAndReturn200() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	builder := s.Builder()

	builder = builder.WithStrategies(
		NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDuration(testInactivity)),
	)

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	mock.Ctx.Configuration.Session.Cookies[0].Inactivity = testInactivity
	mock.ResetSessionProvider()

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headerSessionUsername, testUsername)

	userSession, err := mock.Ctx.GetSession()
	s.Require().NoError(err)

	userSession.Username = testUsername
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	userSession.LastActivity = mock.Clock.Now().Unix()
	userSession.RefreshTTL = mock.Clock.Now().Add(5 * time.Minute)

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq(testUsername)).
		Return(&authentication.UserDetails{Username: testUsername}, nil)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusOK, mock.Ctx.Response.StatusCode())

	userSession, err = mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal(testUsername, userSession.Username)
	s.Equal(authentication.OneFactor, userSession.AuthenticationLevel(false))
	s.Equal(mock.Clock.Now().Unix(), userSession.LastActivity)
}

func (s *AuthzSuite) TestShouldCheckInvalidSessionUsernameHeaderAndReturn401AndDestroySession() {
	s.checkInvalidSessionUsernameHeader("root")
}

func (s *AuthzSuite) TestShouldCheckEmptySessionUsernameHeaderAndReturn401AndDestroySession() {
	s.checkInvalidSessionUsernameHeader("")
}

func (s *AuthzSuite) checkInvalidSessionUsernameHeader(value string) {
	if s.setRequest == nil {
		s.T().Skip()
	}

	builder := s.Builder()

	builder = builder.WithStrategies(
		NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDuration(5 * time.Minute)),
	)

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	mock.Ctx.Configuration.Session.Cookies[0].Inactivity = testInactivity
	mock.ResetSessionProvider()

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(headerSessionUsername, value)

	userSession, err := mock.Ctx.GetSession()
	s.Require().NoError(err)

	userSession.Username = testUsername
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	userSession.LastActivity = mock.Clock.Now().Unix()
	userSession.RefreshTTL = mock.Clock.Now().Add(5 * time.Minute)

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(http.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(http.StatusFound, mock.Ctx.Response.StatusCode())
		location := s.RequireParseRequestURI(mock.Ctx.Configuration.Session.Cookies[0].AutheliaURL.String())

		if location.Path == "" {
			location.Path = "/"
		}

		query := location.Query()
		query.Set(queryArgRD, targetURI.String())
		query.Set(queryArgRM, http.MethodGet)

		location.RawQuery = query.Encode()

		s.Equal(location.String(), mock.Ctx.Response.Header().Get(headers.Location))
	}

	userSession, err = mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal("", userSession.Username)
	s.Equal(authentication.NotAuthenticated, userSession.AuthenticationLevel(false))
	s.True(userSession.IsAnonymous())
	s.Equal(int64(0), userSession.LastActivity)
	s.Empty(testRequestCookieValue(mock.Ctx.Request, mock.Ctx.Configuration.Session.Cookies[0].Name))
}

func (s *AuthzSuite) TestShouldFailToParsePortalURL() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	builder := s.Builder()

	builder = builder.WithStrategies(
		NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDuration(testInactivity)),
	)

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	mock.Ctx.Configuration.Session.Cookies[0].Inactivity = testInactivity
	mock.ResetSessionProvider()

	targetURI := s.RequireParseRequestURI("https://bypass.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	expected := http.StatusBadRequest

	switch s.implementation {
	case AuthzImplLegacy:
		expected = http.StatusUnauthorized

		setTestQueryArg(mock.Ctx, queryArgRD, "JKL$#N%KJ#@$N")
	case AuthzImplForwardAuth, AuthzImplAuthRequest:
		setTestQueryArg(mock.Ctx, "authelia_url", "JKL$#N%KJ#@$N")
	case AuthzImplExtAuthz:
		mock.Ctx.Request.Header.Set("X-Authelia-URL", "JKL$#N%KJ#@$N")
	}

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(expected, mock.Ctx.Response.StatusCode())
	s.Equal(fmt.Sprintf("%d %s", expected, http.StatusText(expected)), string(mock.Ctx.Response.Body()))
	s.Equal("", mock.Ctx.Response.Header().Get(headers.Location))
	s.Equal("text/plain; charset=utf-8", mock.Ctx.Response.Header().Get(headers.ContentType))
}

func (s *AuthzSuite) TestShouldFailToParseEmptyPortalURL() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	testCases := []struct {
		name   string
		suffix string
	}{
		{"ShouldRejectEmptyValue", "="},
		{"ShouldRejectBareArgument", ""},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			authz := s.Builder().WithStrategies(
				NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDuration(testInactivity)),
			).Build()

			mock := mocks.NewMockAutheliaCtx(s.T())

			defer mock.Close()

			mock.Ctx.Configuration.Session.Cookies[0].Inactivity = testInactivity
			mock.ResetSessionProvider()

			targetURI := s.RequireParseRequestURI("https://bypass.example.com")

			s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

			arg, expected := queryArgAutheliaURL, http.StatusBadRequest

			if s.implementation == AuthzImplLegacy {
				arg, expected = queryArgRD, http.StatusUnauthorized
			}

			if s.implementation == AuthzImplExtAuthz {
				mock.Ctx.Request.Header.Set(headerXAutheliaURL, "")
			} else {
				mock.Ctx.Request.URL.RawQuery = arg + tc.suffix
			}

			handleAuthzRequest(authz, mock.Ctx)

			s.Equal(expected, mock.Ctx.Response.StatusCode())
			s.Equal(fmt.Sprintf("%d %s", expected, http.StatusText(expected)), string(mock.Ctx.Response.Body()))
			s.Equal("", mock.Ctx.Response.Header().Get(headers.Location))
		})
	}
}

func (s *AuthzSuite) TestShouldHandleForbiddenCookieSession() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	testCases := []struct {
		name string
		xhr  bool
	}{
		{"ShouldHandleBrowser", false},
		{"ShouldHandleXHR", true},
	}

	for _, tc := range testCases {
		s.Run(tc.name, func() {
			builder := s.Builder()

			builder = builder.WithStrategies(
				NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDuration(5 * time.Minute)),
			)

			authz := builder.Build()

			mock := mocks.NewMockAutheliaCtx(s.T())

			defer mock.Close()

			setUpMockClock(mock)

			mock.Ctx.Configuration.Session.Cookies[0].Inactivity = testInactivity
			mock.ResetSessionProvider()

			targetURI := s.RequireParseRequestURI("https://deny.example.com")

			s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, tc.xhr)

			userSession, err := mock.Ctx.GetSession()
			s.Require().NoError(err)

			userSession.Username = testUsername
			userSession.AuthenticationMethodRefs.UsernameAndPassword = true
			userSession.LastActivity = mock.Clock.Now().Unix()
			userSession.RefreshTTL = mock.Clock.Now().Add(5 * time.Minute)

			s.Require().NoError(mock.Ctx.SaveSession(&userSession))

			mock.UserProviderMock.EXPECT().
				GetDetailsCached(gomock.Eq(testUsername)).
				Return(&authentication.UserDetails{Username: testUsername}, nil).
				Times(1)

			handleAuthzRequest(authz, mock.Ctx)

			location := s.RequireParseRequestURI(mock.Ctx.Configuration.Session.Cookies[0].AutheliaURL.String())

			if location.Path == "" {
				location.Path = "/"
			}

			location = location.JoinPath("error")

			query := location.Query()
			query.Set("ec", "forbidden")
			query.Set(queryArgRD, targetURI.String())
			query.Set(queryArgRM, http.MethodGet)

			location.RawQuery = query.Encode()

			switch {
			case s.implementation == AuthzImplLegacy:
				s.Equal(http.StatusForbidden, mock.Ctx.Response.StatusCode())
				s.Equal("", mock.Ctx.Response.Header().Get(headers.Location))
			case s.implementation == AuthzImplAuthRequest:
				s.Equal(http.StatusForbidden, mock.Ctx.Response.StatusCode())
				s.Equal(location.String(), mock.Ctx.Response.Header().Get(headers.Location))
			case tc.xhr:
				s.Equal(http.StatusForbidden, mock.Ctx.Response.StatusCode())
				s.Equal("", mock.Ctx.Response.Header().Get(headers.Location))
			default:
				s.Equal(http.StatusFound, mock.Ctx.Response.StatusCode())
				s.Equal(location.String(), mock.Ctx.Response.Header().Get(headers.Location))
			}
		})
	}
}

func (s *AuthzSuite) TestShouldHandleForbiddenCookieSessionWithAccessDeniedRedirectDisabled() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	builder := s.Builder()

	builder = builder.
		WithEndpointConfig(schema.ServerEndpointsAuthz{Implementation: s.implementation.String(), DisableAccessDeniedRedirect: true}).
		WithStrategies(NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDuration(5 * time.Minute)))

	authz := builder.Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	mock.Ctx.Configuration.Session.Cookies[0].Inactivity = testInactivity
	mock.ResetSessionProvider()

	targetURI := s.RequireParseRequestURI("https://deny.example.com")

	s.setRequest(mock.Ctx, http.MethodGet, targetURI, true, false)

	userSession, err := mock.Ctx.GetSession()
	s.Require().NoError(err)

	userSession.Username = testUsername
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true
	userSession.LastActivity = mock.Clock.Now().Unix()
	userSession.RefreshTTL = mock.Clock.Now().Add(5 * time.Minute)

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq(testUsername)).
		Return(&authentication.UserDetails{Username: testUsername}, nil).
		Times(1)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(http.StatusForbidden, mock.Ctx.Response.StatusCode())
	s.Equal("", mock.Ctx.Response.Header().Get(headers.Location))
}

func TestAuthzGetForbiddenRedirectionURL(t *testing.T) {
	object := authorization.Object{
		URL:    &url.URL{Scheme: "https", Host: "deny.example.com", Path: "/secret.html"},
		Method: http.MethodGet,
	}

	testCases := []struct {
		name     string
		have     string
		expected string
	}{
		{"ShouldReturnNilWithoutAutheliaURL", "", ""},
		{"ShouldJoinRootPath", "https://auth.example.com", "https://auth.example.com/error?ec=forbidden&rd=https%3A%2F%2Fdeny.example.com%2Fsecret.html&rm=GET"},
		{"ShouldJoinBasePath", "https://example.com/authelia", "https://example.com/authelia/error?ec=forbidden&rd=https%3A%2F%2Fdeny.example.com%2Fsecret.html&rm=GET"},
		{"ShouldJoinBasePathWithTrailingSlash", "https://example.com/authelia/", "https://example.com/authelia/error?ec=forbidden&rd=https%3A%2F%2Fdeny.example.com%2Fsecret.html&rm=GET"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var autheliaURL *url.URL

			if tc.have != "" {
				var err error

				autheliaURL, err = url.ParseRequestURI(tc.have)
				require.NoError(t, err)
			}

			actual := (&Authz{}).getForbiddenRedirectionURL(&object, autheliaURL)

			if tc.expected == "" {
				assert.Nil(t, actual)
			} else {
				assert.Equal(t, tc.expected, actual.String())
			}
		})
	}
}

type urlpair struct {
	TargetURI   *url.URL
	AutheliaURI *url.URL
}

func attemptUnknownUser(mock *mocks.MockAutheliaCtx, requestURI string) model.AuthenticationAttempt {
	return model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    false,
		Banned:        false,
		Username:      "",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    requestURI,
		RequestMethod: http.MethodGet,
	}
}

func setRequestXHRValues(ctx *middlewares.AutheliaCtx, accept, xhr bool) {
	if accept {
		ctx.Request.Header.Set(headers.Accept, "text/html; charset=utf-8")
	}

	if xhr {
		ctx.Request.Header.Set(headers.XRequestedWith, "XMLHttpRequest")
	}
}

func setUpMockClock(mock *mocks.MockAutheliaCtx) {
	mock.Ctx.Providers.Clock = &mock.Clock
	mock.Clock.Set(time.Now())
}

func withAuthzRequest(ctx *middlewares.AutheliaCtx, f func()) {
	if ctx.IsAuthzEndpointRequest() {
		f()

		return
	}

	ctx.SetUserValue(middlewares.UserValueKeyAuthzEndpoint, true)

	defer ctx.SetUserValue(middlewares.UserValueKeyAuthzEndpoint, nil)

	f()
}

func handleAuthzRequest(authz *Authz, ctx *middlewares.AutheliaCtx) {
	withAuthzRequest(ctx, func() {
		authz.Handler(ctx)
	})
}
