// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"authelia.com/provider/jose"
	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/handler/openid"
	fjwt "authelia.com/provider/oauth2/token/jwt"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/expression"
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

func (s *AuthzSuite) BuilderWithDPoPScheme() (builder *AuthzBuilder) {
	header := NewHeaderAuthorizationAuthnStrategy(time.Duration(0), model.AuthorizationSchemeBasic.String(), model.AuthorizationSchemeBearer.String(), model.AuthorizationSchemeDPoP.String())
	header.delay = middlewares.NewTimingAttackDelay(1, time.Millisecond).SetMinimumDelay(10).SetRecord(false)

	switch s.implementation {
	case AuthzImplExtAuthz:
		return NewAuthzBuilder().WithImplementationExtAuthz().WithStrategies(header, NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways()))
	case AuthzImplForwardAuth:
		return NewAuthzBuilder().WithImplementationForwardAuth().WithStrategies(header, NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways()))
	case AuthzImplAuthRequest:
		return NewAuthzBuilder().WithImplementationAuthRequest().WithStrategies(header, NewCookieSessionAuthnStrategy(schema.NewRefreshIntervalDurationAlways()))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpaaaaaaaaaaaaaaaa")

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate)))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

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
		RequestMethod: fasthttp.MethodGet,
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

	expectAuthnSuccess(mock, "john", events.StageFirstFactor, events.MethodPassword)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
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

			s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

			handleAuthzRequest(authz, mock.Ctx)

			switch s.implementation {
			case AuthzImplLegacy:
				assert.Equal(t, fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
			default:
				assert.Equal(t, fasthttp.StatusBadRequest, mock.Ctx.Response.StatusCode())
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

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
		RequestMethod: fasthttp.MethodGet,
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

	expectAuthnSuccess(mock, "john", events.StageFirstFactor, events.MethodPassword)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq("john")).
		Return(nil, fmt.Errorf("generic failure"))

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate)))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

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

	expectAuthnFailure(mock, "", events.StageFirstFactor, events.MethodPassword, events.ReasonUserNotFound)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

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

	expectAuthnFailure(mock, "", events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic Sm9objpwYXNzd29yZA==")

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    true,
		Banned:        false,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    targetURI.String(),
		RequestMethod: fasthttp.MethodGet,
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

	expectAuthnSuccess(mock, "john", events.StageFirstFactor, events.MethodPassword)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	mock.Ctx.Request.Reset()
	mock.Ctx.Response.Reset()

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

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

		expectAuthnSuccess(mock, "john", events.StageFirstFactor, events.MethodPassword)
	}

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq("john")).
		Return(nil, fmt.Errorf("generic failure"))

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate)))
	}

	mock.Ctx.Request.Reset()
	mock.Ctx.Response.Reset()

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	mock.UserProviderMock.EXPECT().
		GetDetailsCached(gomock.Eq("john")).
		Return(nil, fmt.Errorf("generic failure"))

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate)))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    false,
		Banned:        false,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://one-factor.example.com",
		RequestMethod: fasthttp.MethodGet,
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

	expectAuthnFailure(mock, "john", events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate)))
	}

	mock.Ctx.Request.Reset()
	mock.Ctx.Response.Reset()

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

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

	expectAuthnFailure(mock, "john", events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate)))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    false,
		Banned:        false,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://one-factor.example.com",
		RequestMethod: fasthttp.MethodGet,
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

	expectAuthnFailure(mock, "john", events.StageFirstFactor, events.MethodPassword, events.ReasonInternalError)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate)))
	}

	mock.Ctx.Request.Reset()
	mock.Ctx.Response.Reset()

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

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

	expectAuthnFailure(mock, "john", events.StageFirstFactor, events.MethodPassword, events.ReasonInternalError)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate)))
	}
}

func (s *AuthzSuite) TestShouldTreatPasswordTooLongAsIncorrectUsingBasicScheme() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	testCases := []struct {
		Name     string
		Password string
		Check    bool
	}{
		{
			Name:     "ShouldRejectIncorrectPassword",
			Password: "password",
			Check:    true,
		},
		{
			Name:     "ShouldRejectPasswordTooLong",
			Password: strings.Repeat("a", passwordMaxLength+1),
			Check:    false,
		},
		{
			Name:     "ShouldRejectPasswordTooLongMultiByte",
			Password: strings.Repeat("é", passwordMaxLength/2) + "a",
			Check:    false,
		},
		{
			Name:     "ShouldCheckPasswordAtMaximumLengthMultiByte",
			Password: strings.Repeat("é", passwordMaxLength/2),
			Check:    true,
		},
	}

	expected := s.doBasicSchemePasswordAttempt("password", true)

	s.Contains([]int{fasthttp.StatusUnauthorized, fasthttp.StatusProxyAuthRequired}, expected.status)

	for _, tc := range testCases {
		s.Run(tc.Name, func() {
			s.Equal(expected, s.doBasicSchemePasswordAttempt(tc.Password, tc.Check))
		})
	}
}

func (s *AuthzSuite) doBasicSchemePasswordAttempt(password string, check bool) (response authzBasicSchemeResponse) {
	authz := s.BuilderWithBearerScheme().Build()

	delayer := &testDelayer{}

	for _, strategy := range authz.strategies {
		switch v := strategy.(type) {
		case *HeaderAuthnStrategy:
			v.delay = delayer
		case *HeaderLegacyAuthnStrategy:
			v.delay = delayer
		}
	}

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	setUpMockClock(mock)

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic "+base64.StdEncoding.EncodeToString([]byte("john:"+password)))

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    false,
		Banned:        false,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://one-factor.example.com",
		RequestMethod: fasthttp.MethodGet,
	}

	calls := []any{
		mock.UserProviderMock.EXPECT().GetDetailsCached(gomock.Eq("john")).Return(&authentication.UserDetails{Username: "john"}, nil),
		mock.StorageMock.EXPECT().LoadBannedIP(gomock.Eq(mock.Ctx), gomock.Eq(model.NewIP(mock.Ctx.RemoteIP()))).Return(nil, nil),
		mock.StorageMock.EXPECT().LoadBannedUser(gomock.Eq(mock.Ctx), gomock.Eq("john")).Return(nil, nil),
	}

	if check {
		calls = append(calls, mock.UserProviderMock.EXPECT().CheckUserPassword(gomock.Eq("john"), gomock.Eq(password)).Return(false, nil))
	}

	calls = append(calls, mock.StorageMock.EXPECT().AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil))

	gomock.InOrder(calls...)

	expectAuthnFailure(mock, "john", events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)

	handleAuthzRequest(authz, mock.Ctx)

	s.True(delayer.cached)
	s.False(delayer.successful)

	return authzBasicSchemeResponse{
		status:            mock.Ctx.Response.StatusCode(),
		body:              string(mock.Ctx.Response.Body()),
		contentType:       string(mock.Ctx.Response.Header.ContentType()),
		location:          string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)),
		wwwAuthenticate:   string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)),
		proxyAuthenticate: string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate)),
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	expires := mock.Ctx.Providers.Clock.Now().Add(time.Minute)

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    false,
		Banned:        true,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://one-factor.example.com",
		RequestMethod: fasthttp.MethodGet,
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

	expectAuthnFailure(mock, "john", events.StageFirstFactor, events.MethodPassword, events.ReasonBanned)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate)))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	expires := mock.Ctx.Providers.Clock.Now().Add(time.Minute)

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    false,
		Banned:        true,
		Username:      model.NewIP(mock.Ctx.RemoteIP()).String(),
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://one-factor.example.com",
		RequestMethod: fasthttp.MethodGet,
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

	expectAuthnFailure(mock, testUsername, events.StageFirstFactor, events.MethodPassword, events.ReasonBanned)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate)))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic Sk9ITjpwYXNzd29yZA==")

	expires := mock.Ctx.Providers.Clock.Now().Add(time.Minute)

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    false,
		Banned:        true,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://one-factor.example.com",
		RequestMethod: fasthttp.MethodGet,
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

	expectAuthnFailure(mock, "john", events.StageFirstFactor, events.MethodPassword, events.ReasonBanned)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate)))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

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
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate)))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	mock.UserProviderMock.
		EXPECT().
		GetDetailsCached(gomock.Eq("john")).Return(nil, fmt.Errorf("generic failure"))

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
}

func (s *AuthzSuite) TestShouldVerifyBypassWithErrorToGetDetailsUsingBearerScheme() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	targetURI := s.RequireParseRequestURI("https://bypass.example.com")

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Bearer am9objpwYXNzd29yZA==")

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
}

func (s *AuthzSuite) TestShouldVerifyBypassWithErrorToGetDetailsUsingBearerSchemePossibleToken() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuildWithDelayer()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	targetURI := s.RequireParseRequestURI("https://bypass.example.com")

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Bearer authelia_at_aaaa.aaaaaa")

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
}

func (s *AuthzSuite) TestShouldVerifyOneFactorWithErrorToGetDetailsUsingBearerScheme() {
	if s.setRequest == nil {
		s.T().Skip()
	}

	authz := s.BuilderWithBearerScheme().Build()

	mock := mocks.NewMockAutheliaCtx(s.T())

	defer mock.Close()

	targetURI := s.RequireParseRequestURI("https://one-factor.example.com")

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Bearer am9objpwYXNzd29yZA==")

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplExtAuthz, AuthzImplForwardAuth:
		s.Equal(fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Bearer authelia_at_aaaa.aaaaaa")

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplExtAuthz, AuthzImplForwardAuth:
		s.Equal(fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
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

	mock.Ctx.Providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(&mock.Ctx.Configuration, mock.StorageMock, mock.Ctx.Providers.Templates)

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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Bearer "+token)

	mock.StorageMock.EXPECT().
		LoadOAuth2Session(gomock.Any(), gomock.Eq(storage.OAuth2SessionTypeAccessToken), gomock.Eq(signature)).
		Return(oauthSession, nil)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
}

func (s *AuthzSuite) TestShouldValidateDPoPProofsUsingBearerAuthorization() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	const (
		schemeBearer = "Bearer"
		targetURI    = "https://one-factor.example.com/api"
		unusableJKT  = "D6Nq0uHi1xL9fbLBu6xVGvKtOsBqiOxfHy_hOZlLzHM"
	)

	testCases := []struct {
		Name              string
		Bound             bool
		Scheme            string
		Proof             bool
		Duplicate         bool
		Enforced          bool
		NonceEnforced     bool
		NonceSaveErr      error
		ExpectedStatus    int
		ExpectedChallenge string
		ExpectedNonce     bool
	}{
		{
			Name:              "ShouldRejectBoundTokenPresentedAsBearer",
			Bound:             true,
			Scheme:            schemeBearer,
			ExpectedStatus:    fasthttp.StatusUnauthorized,
			ExpectedChallenge: `Bearer error="invalid_token"`,
		},
		{
			Name:              "ShouldRejectBoundTokenPresentedAsBearerWithValidProof",
			Bound:             true,
			Scheme:            schemeBearer,
			Proof:             true,
			ExpectedStatus:    fasthttp.StatusUnauthorized,
			ExpectedChallenge: `Bearer error="invalid_token"`,
		},
		{
			Name:              "ShouldRejectBoundTokenPresentedAsDPoPWithDuplicateProofHeaders",
			Bound:             true,
			Scheme:            oidc.SchemeDPoP,
			Proof:             true,
			Duplicate:         true,
			ExpectedStatus:    fasthttp.StatusUnauthorized,
			ExpectedChallenge: `DPoP error="invalid_dpop_proof"`,
		},
		{
			Name:              "ShouldRejectUnboundTokenPresentedAsDPoP",
			Scheme:            oidc.SchemeDPoP,
			ExpectedStatus:    fasthttp.StatusUnauthorized,
			ExpectedChallenge: `DPoP error="invalid_token"`,
		},
		{
			Name:              "ShouldRejectBoundTokenPresentedAsDPoPWithoutProof",
			Bound:             true,
			Scheme:            oidc.SchemeDPoP,
			ExpectedStatus:    fasthttp.StatusUnauthorized,
			ExpectedChallenge: `DPoP error="invalid_dpop_proof"`,
		},
		{
			Name:              "ShouldChallengeBoundTokenPresentedAsDPoPWithProofMissingNonce",
			Bound:             true,
			Scheme:            oidc.SchemeDPoP,
			Proof:             true,
			NonceEnforced:     true,
			ExpectedStatus:    fasthttp.StatusUnauthorized,
			ExpectedChallenge: `DPoP error="use_dpop_nonce"`,
			ExpectedNonce:     true,
		},
		{
			Name:              "ShouldChallengeWithServerErrorWhenNonceCannotBeSaved",
			Bound:             true,
			Scheme:            oidc.SchemeDPoP,
			Proof:             true,
			NonceEnforced:     true,
			NonceSaveErr:      fmt.Errorf("bad conn"),
			ExpectedStatus:    fasthttp.StatusUnauthorized,
			ExpectedChallenge: `DPoP error="server_error"`,
		},
		{
			Name:           "ShouldAllowBoundTokenPresentedAsDPoPWithValidProof",
			Bound:          true,
			Scheme:         oidc.SchemeDPoP,
			Proof:          true,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:           "ShouldAllowUnboundTokenPresentedAsBearer",
			Scheme:         schemeBearer,
			ExpectedStatus: fasthttp.StatusOK,
		},
		{
			Name:              "ShouldRejectUnboundTokenPresentedAsBearerWhenEnforced",
			Scheme:            schemeBearer,
			Enforced:          true,
			ExpectedStatus:    fasthttp.StatusUnauthorized,
			ExpectedChallenge: `Bearer error="invalid_token"`,
		},
	}

	for _, tc := range testCases {
		s.T().Run(tc.Name, func(t *testing.T) {
			authz := s.BuilderWithDPoPScheme().Build()

			s.ApplyTestDelayer(authz)

			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			setUpMockClock(mock)

			target := s.RequireParseRequestURI(targetURI)

			audience := []string{targetURI, targetURI + "/"}

			mock.Ctx.Configuration.IdentityProviders = schema.IdentityProviders{
				OIDC: &schema.IdentityProvidersOpenIDConnect{
					HMACSecret: "abcdefghijklmnopqrstuvwxyz123456",
					Discovery: schema.IdentityProvidersOpenIDConnectDiscovery{
						BearerAuthorization: true,
					},
					DPoP: schema.IdentityProvidersOpenIDConnectDPoP{
						Enabled:       true,
						Enforced:      tc.Enforced,
						ClockSkew:     time.Minute,
						NonceEnforced: tc.NonceEnforced,
						NonceLifespan: time.Minute,
					},
					Clients: []schema.IdentityProvidersOpenIDConnectClient{
						{
							ID:                  "test-dpop-client",
							Scopes:              []string{oidc.ScopeAutheliaBearerAuthz},
							Audience:            audience,
							GrantTypes:          []string{oidc.GrantTypeClientCredentials},
							AuthorizationPolicy: "one_factor",
						},
					},
				},
			}

			mock.Ctx.Providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(&mock.Ctx.Configuration, mock.StorageMock, mock.Ctx.Providers.Templates)

			client, err := mock.Ctx.Providers.OpenIDConnect.GetRegisteredClient(mock.Ctx, "test-dpop-client")
			require.NoError(t, err)

			var (
				key *ecdsa.PrivateKey
				jkt string
			)

			switch {
			case tc.Proof:
				key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
				require.NoError(t, err)

				jkt, err = fjwt.ThumbprintJWK(&jose.JSONWebKey{Key: key.Public()})
				require.NoError(t, err)
			case tc.Bound:
				jkt = unusableJKT
			}

			now := mock.Ctx.Providers.Clock.Now()

			oidcSession := &oidc.Session{
				ClientID:          "test-dpop-client",
				ClientCredentials: true,
				DefaultSession: &openid.DefaultSession{
					JWKThumbprint: jkt,
					Headers:       &fjwt.Headers{Extra: map[string]any{}},
					Claims: &fjwt.IDTokenClaims{
						Issuer:   "https://auth.example.com",
						Subject:  "test-dpop-client",
						IssuedAt: fjwt.NewNumericDate(now),
						Extra:    map[string]any{},
					},
					RequestedAt: now,
				},
			}

			requester := &oauthelia2.AccessRequest{
				GrantTypes: oauthelia2.Arguments{oidc.GrantTypeClientCredentials},
				Request: oauthelia2.Request{
					ID:                "request-dpop",
					RequestedAt:       now,
					Client:            client,
					RequestedScope:    oauthelia2.Arguments{oidc.ScopeAutheliaBearerAuthz},
					GrantedScope:      oauthelia2.Arguments{oidc.ScopeAutheliaBearerAuthz},
					RequestedAudience: oauthelia2.Arguments(audience),
					GrantedAudience:   oauthelia2.Arguments(audience),
					Session:           oidcSession,
					Form:              url.Values{},
				},
			}

			token, signature, err := mock.Ctx.Providers.OpenIDConnect.Strategy.Core.GenerateAccessToken(mock.Ctx, requester)
			require.NoError(t, err)

			oauthSession, err := model.NewOAuth2SessionFromRequest(signature, requester)
			require.NoError(t, err)

			s.setRequest(mock.Ctx, fasthttp.MethodGet, target, true, false)

			mock.Ctx.Request.Header.Set(fasthttp.HeaderAuthorization, tc.Scheme+" "+token)

			var proof string

			if tc.Proof {
				proof = newTestDPoPProof(t, key, fasthttp.MethodGet, targetURI, token)

				mock.Ctx.Request.Header.Set(oidc.HeaderDPoP, proof)

				if tc.Duplicate {
					mock.Ctx.Request.Header.Add(oidc.HeaderDPoP, proof)
				}
			}

			if tc.Proof && tc.Scheme == oidc.SchemeDPoP && !tc.Duplicate {
				if tc.NonceEnforced {
					mock.StorageMock.EXPECT().
						SaveOAuth2DPoPNonce(gomock.Any(), gomock.Any()).
						Return(tc.NonceSaveErr)
				} else {
					mock.StorageMock.EXPECT().
						CheckAndSetOAuth2DPoPProofUsed(gomock.Any(), newTestDPoPProofMatcher(t, proof, jkt, fasthttp.MethodGet, targetURI), gomock.Any()).
						Return(false, nil)
				}
			}

			mock.StorageMock.EXPECT().
				LoadOAuth2Session(gomock.Any(), gomock.Eq(storage.OAuth2SessionTypeAccessToken), gomock.Eq(signature)).
				Return(oauthSession, nil)

			authz.Handler(mock.Ctx)

			assert.Equal(t, tc.ExpectedStatus, mock.Ctx.Response.StatusCode())

			challenge := string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))

			if tc.ExpectedChallenge == "" {
				assert.Equal(t, "", challenge)
			} else {
				assert.Contains(t, challenge, tc.ExpectedChallenge)
				assert.Contains(t, challenge, `algs="RS256 RS384 RS512 ES256 ES384 ES512 PS256 PS384 PS512 Ed25519 EdDSA"`)
			}

			if tc.ExpectedNonce {
				assert.NotEmpty(t, string(mock.Ctx.Response.Header.Peek(oidc.HeaderDPoPNonce)))
			} else {
				assert.Empty(t, string(mock.Ctx.Response.Header.Peek(oidc.HeaderDPoPNonce)))
			}
		})
	}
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

	mock.Ctx.Providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(&mock.Ctx.Configuration, mock.StorageMock, mock.Ctx.Providers.Templates)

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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Bearer "+token)

	mock.StorageMock.EXPECT().
		LoadOAuth2Session(gomock.Any(), gomock.Eq(storage.OAuth2SessionTypeAccessToken), gomock.Eq(signature)).
		Return(oauthSession, nil)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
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

	mock.Ctx.Providers.OpenIDConnect, _ = oidc.NewOpenIDConnectProvider(&mock.Ctx.Configuration, mock.StorageMock, mock.Ctx.Providers.Templates)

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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Bearer "+token)

	mock.StorageMock.EXPECT().
		LoadOAuth2Session(gomock.Any(), gomock.Eq(storage.OAuth2SessionTypeAccessToken), gomock.Eq(signature)).
		Return(oauthSession, nil)

	handleAuthzRequest(authz, mock.Ctx)

	return mock.Ctx.Response.StatusCode()
}

func (s *AuthzSuite) ExpectedBearerRejectionStatusCode() (statusCode int) {
	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		return fasthttp.StatusUnauthorized
	default:
		return fasthttp.StatusProxyAuthRequired
	}
}

func (s *AuthzSuite) TestShouldAuthenticateAsClientUsingBearerSchemeResourceIndicatorPrefix() {
	if s.setRequest == nil || s.implementation == AuthzImplLegacy {
		s.T().Skip()
	}

	s.Equal(fasthttp.StatusOK, s.bearerSchemeClientCredentialsResourceScenario(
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

	s.Equal(fasthttp.StatusOK, s.bearerSchemeClientCredentialsResourceScenario(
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

	s.Equal(fasthttp.StatusOK, s.bearerSchemeClientCredentialsResourceScenario(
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

	s.Equal(fasthttp.StatusOK, s.bearerSchemeClientCredentialsResourceScenario(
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

	s.Equal(fasthttp.StatusOK, s.bearerSchemeClientCredentialsResourceScenario(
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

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

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal(testUsername, string(mock.Ctx.Response.Header.PeekBytes(headerRemoteUser)))
	s.Equal("John Smith", string(mock.Ctx.Response.Header.PeekBytes(headerRemoteName)))
	s.Equal("abc,123", string(mock.Ctx.Response.Header.PeekBytes(headerRemoteGroups)))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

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

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal(testUsername, string(mock.Ctx.Response.Header.PeekBytes(headerRemoteUser)))
	s.Equal("John", string(mock.Ctx.Response.Header.Peek("Remote-Given-Name")))
	s.Equal("devs,ops", string(mock.Ctx.Response.Header.Peek("Remote-Teams")))
	s.Equal("10000000", string(mock.Ctx.Response.Header.Peek("Remote-Employee-Id")))
	s.Equal("false", string(mock.Ctx.Response.Header.Peek("Remote-Contractor")))
	s.Equal("", string(mock.Ctx.Response.Header.Peek("Remote-Unknown")))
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

			s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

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

			s.Equal("", string(mock.Ctx.Response.Header.PeekBytes(headerRemoteUser)))
			s.Equal("", string(mock.Ctx.Response.Header.Peek("Remote-Given-Name")))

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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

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

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal(testUsername, string(mock.Ctx.Response.Header.PeekBytes(headerRemoteUser)))
	s.Equal("John Smith", string(mock.Ctx.Response.Header.PeekBytes(headerRemoteName)))
	s.Equal("admins,dev", string(mock.Ctx.Response.Header.PeekBytes(headerRemoteGroups)))
	s.Equal("john@example.com", string(mock.Ctx.Response.Header.PeekBytes(headerRemoteEmail)))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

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
		RequestMethod: fasthttp.MethodGet,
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

	expectAuthnSuccess(mock, "john", events.StageFirstFactor, events.MethodPassword)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	attempt := model.AuthenticationAttempt{
		Time:          mock.Ctx.Providers.Clock.Now(),
		Successful:    true,
		Banned:        false,
		Username:      "john",
		Type:          regulation.AuthType1FA,
		RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
		RequestURI:    "https://one-factor.example.com",
		RequestMethod: fasthttp.MethodGet,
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

	if s.implementation == AuthzImplLegacy {
		expectAuthnSuccess(mock, "john", events.StageFirstFactor, events.MethodPassword).Times(2)
	} else {
		expectAuthnSuccess(mock, "john", events.StageFirstFactor, events.MethodPassword)
	}

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))

	mock.Ctx.Request.Reset()
	mock.Ctx.Response.Reset()

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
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

			s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

			mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, fmt.Sprintf("%s am9objpwYXNzd29yZA==", tc.scheme))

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
				RequestMethod: fasthttp.MethodGet,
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

			expectAuthnSuccess(mock, "john", events.StageFirstFactor, events.MethodPassword)

			handleAuthzRequest(authz, mock.Ctx)

			s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
			s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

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
		RequestMethod: fasthttp.MethodGet,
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

	expectAuthnSuccess(mock, "john", events.StageFirstFactor, events.MethodPassword)

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
	default:
		s.Equal(fasthttp.StatusProxyAuthRequired, mock.Ctx.Response.StatusCode())
		s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
		s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate)))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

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
		RequestMethod: fasthttp.MethodGet,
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

	expectAuthnSuccess(mock, "john", events.StageFirstFactor, events.MethodPassword)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderAuthorization, "Basic am9objpwYXNzd29yZA==")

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
			RequestMethod: fasthttp.MethodGet,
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

	expectAuthnSuccess(mock, "john", events.StageFirstFactor, events.MethodPassword)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate))
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderAuthorization, "")

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderAuthorization, "Basic am9objpwYXNzd29yZA==")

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
			RequestMethod: fasthttp.MethodGet,
		}

		mock.StorageMock.
			EXPECT().
			AppendAuthenticationLog(gomock.Eq(mock.Ctx), gomock.Eq(attempt)).Return(nil)
	}

	mock.UserProviderMock.EXPECT().
		CheckUserPassword(gomock.Eq("john"), gomock.Eq("password")).
		Return(false, nil)

	expectAuthnFailure(mock, "john", events.StageFirstFactor, events.MethodPassword, events.ReasonInvalidCredentials)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.Set(fasthttp.HeaderProxyAuthorization, "Basic am9objpwYXNzd29yZA==")

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	s.Equal(`Basic realm="Authorization Required"`, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderWWWAuthenticate)))
	s.Equal([]byte(nil), mock.Ctx.Response.Header.Peek(fasthttp.HeaderProxyAuthenticate))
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

			s.setRequest(mock.Ctx, fasthttp.MethodGet, s.RequireParseRequestURI(tc.target), true, false)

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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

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

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	targetURI = s.RequireParseRequestURI("https://admin.example.com")

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	userSession, err = mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal(user.Username, userSession.Username)
	s.Equal(authentication.TwoFactor, userSession.AuthenticationLevel(false))
	s.Equal(mock.Clock.Now().Unix(), userSession.LastActivity)
	s.Equal(utils.RFC3339Zero, userSession.RefreshTTL.Unix())

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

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

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	userSession, err = mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal(mock.Clock.Now().Add(5*time.Minute).Unix(), userSession.RefreshTTL.Unix())

	userSession.RefreshTTL = mock.Clock.Now().Add(-1 * time.Minute)

	s.Require().NoError(mock.Ctx.SaveSession(&userSession))

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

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

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	mock.Clock.Set(mock.Clock.Now().Add(6 * time.Minute))

	handleAuthzRequest(authz, mock.Ctx)

	switch s.implementation {
	case AuthzImplAuthRequest, AuthzImplLegacy:
		s.Equal(fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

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
		s.Equal(fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
	}

	mock.Clock.Set(mock.Clock.Now().Add(6 * time.Minute))

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.SetBytesK(headerSessionUsername, testUsername)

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

	s.Equal(fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	userSession, err = mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal(testUsername, userSession.Username)
	s.Equal(authentication.OneFactor, userSession.AuthenticationLevel(false))
	s.Equal(mock.Clock.Now().Unix(), userSession.LastActivity)
}

func (s *AuthzSuite) TestShouldCheckInvalidSessionUsernameHeaderAndReturn401AndDestroySession() {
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	mock.Ctx.Request.Header.SetBytesK(headerSessionUsername, "root")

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
		s.Equal(fasthttp.StatusUnauthorized, mock.Ctx.Response.StatusCode())
	default:
		s.Equal(fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
		location := s.RequireParseRequestURI(mock.Ctx.Configuration.Session.Cookies[0].AutheliaURL.String())

		if location.Path == "" {
			location.Path = "/"
		}

		query := location.Query()
		query.Set(queryArgRD, targetURI.String())
		query.Set(queryArgRM, fasthttp.MethodGet)

		location.RawQuery = query.Encode()

		s.Equal(location.String(), string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	}

	userSession, err = mock.Ctx.GetSession()
	s.Require().NoError(err)

	s.Equal("", userSession.Username)
	s.Equal(authentication.NotAuthenticated, userSession.AuthenticationLevel(false))
	s.True(userSession.IsAnonymous())
	s.Equal(int64(0), userSession.LastActivity)
	s.Empty(mock.Ctx.Request.Header.Cookie(mock.Ctx.Configuration.Session.Cookies[0].Name))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

	expected := fasthttp.StatusBadRequest

	switch s.implementation {
	case AuthzImplLegacy:
		expected = fasthttp.StatusUnauthorized

		mock.Ctx.RequestCtx.QueryArgs().Set(queryArgRD, "JKL$#N%KJ#@$N")
	case AuthzImplForwardAuth, AuthzImplAuthRequest:
		mock.Ctx.RequestCtx.QueryArgs().Set("authelia_url", "JKL$#N%KJ#@$N")
	case AuthzImplExtAuthz:
		mock.Ctx.Request.Header.Set("X-Authelia-URL", "JKL$#N%KJ#@$N")
	}

	handleAuthzRequest(authz, mock.Ctx)

	s.Equal(expected, mock.Ctx.Response.StatusCode())
	s.Equal(fmt.Sprintf("%d %s", expected, fasthttp.StatusMessage(expected)), string(mock.Ctx.Response.Body()))
	s.Equal("", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
	s.Equal("text/plain; charset=utf-8", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderContentType)))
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

			s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, tc.xhr)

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
			query.Set(queryArgRM, fasthttp.MethodGet)

			location.RawQuery = query.Encode()

			switch {
			case s.implementation == AuthzImplLegacy:
				s.Equal(fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
				s.Equal("", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
			case s.implementation == AuthzImplAuthRequest:
				s.Equal(fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
				s.Equal(location.String(), string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
			case tc.xhr:
				s.Equal(fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
				s.Equal("", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
			default:
				s.Equal(fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
				s.Equal(location.String(), string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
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

	s.setRequest(mock.Ctx, fasthttp.MethodGet, targetURI, true, false)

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

	s.Equal(fasthttp.StatusForbidden, mock.Ctx.Response.StatusCode())
	s.Equal("", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
}

func TestAuthzGetForbiddenRedirectionURL(t *testing.T) {
	object := authorization.Object{
		URL:    &url.URL{Scheme: "https", Host: "deny.example.com", Path: "/secret.html"},
		Method: fasthttp.MethodGet,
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
		RequestMethod: fasthttp.MethodGet,
	}
}

func setRequestXHRValues(ctx *middlewares.AutheliaCtx, accept, xhr bool) {
	if accept {
		ctx.Request.Header.Set(fasthttp.HeaderAccept, "text/html; charset=utf-8")
	}

	if xhr {
		ctx.Request.Header.Set(fasthttp.HeaderXRequestedWith, "XMLHttpRequest")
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

	defer ctx.RemoveUserValue(middlewares.UserValueKeyAuthzEndpoint)

	f()
}

func handleAuthzRequest(authz *Authz, ctx *middlewares.AutheliaCtx) {
	withAuthzRequest(ctx, func() {
		authz.Handler(ctx)
	})
}

type authzBasicSchemeResponse struct {
	status            int
	body              string
	contentType       string
	location          string
	wwwAuthenticate   string
	proxyAuthenticate string
}
