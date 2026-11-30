// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/headers"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/utils"
)

func TestRunExtAuthzAuthzSuite(t *testing.T) {
	suite.Run(t, NewExtAuthzAuthzSuite())
}

func TestHandleAuthzGetObjectExtAuthz(t *testing.T) {
	testCases := []struct {
		name          string
		target        string
		expectedURL   string
		expectedPath  string
		expectedQuery string
	}{
		{
			"ShouldHandleNoQuery",
			"https://app.example.com/subpath",
			"https://app.example.com/subpath",
			"/subpath",
			"",
		},
		{
			"ShouldHandleQuery",
			"https://app.example.com/subpath?abc=123&xyz=a%20b",
			"https://app.example.com/subpath?abc=123&xyz=a%20b",
			"/subpath?abc=123&xyz=a%20b",
			"abc=123&xyz=a%20b",
		},
		{
			"ShouldHandleQueryNoPath",
			"https://app.example.com/?abc=123",
			"https://app.example.com/?abc=123",
			"/?abc=123",
			"abc=123",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			targetURI, err := url.ParseRequestURI(tc.target)
			require.NoError(t, err)

			setRequestExtAuthz(mock.Ctx, http.MethodGet, targetURI, true, false)

			object, err := handleAuthzGetObjectExtAuthz(mock.Ctx, utils.DefaultURIParser())
			require.NoError(t, err)

			assert.Equal(t, tc.expectedURL, object.URL.String())
			assert.Equal(t, tc.expectedPath, object.Path)
			assert.Equal(t, tc.expectedQuery, object.URL.RawQuery)
			assert.Equal(t, http.MethodGet, object.Method)
		})
	}
}

func NewExtAuthzAuthzSuite() *ExtAuthzAuthzSuite {
	return &ExtAuthzAuthzSuite{
		AuthzSuite: &AuthzSuite{
			implementation: AuthzImplExtAuthz,
			setRequest:     setRequestExtAuthz,
		},
	}
}

type ExtAuthzAuthzSuite struct {
	*AuthzSuite
}

func (s *ExtAuthzAuthzSuite) TestShouldHandleAllMethodsDeny() {
	for _, method := range testRequestMethods {
		s.T().Run(fmt.Sprintf("Method%s", method), func(t *testing.T) {
			for _, pairURI := range []urlpair{
				{s.RequireParseRequestURI("https://one-factor.example.com"), s.RequireParseRequestURI("https://login.example.com:8080/")},
				{s.RequireParseRequestURI("https://one-factor.example.com/subpath"), s.RequireParseRequestURI("https://login.example.com:8080/")},
				{s.RequireParseRequestURI("https://one-factor.example2.com"), s.RequireParseRequestURI("https://auth.example2.com/")},
				{s.RequireParseRequestURI("https://one-factor.example2.com/subpath"), s.RequireParseRequestURI("https://auth.example2.com/")},
			} {
				t.Run(pairURI.TargetURI.String(), func(t *testing.T) {
					expected := s.RequireParseRequestURI(pairURI.AutheliaURI.String())

					authz := s.BuildWithDelayer()

					mock := mocks.NewMockAutheliaCtx(t)
					defer mock.Close()

					s.setRequest(mock.Ctx, method, pairURI.TargetURI, true, false)

					handleAuthzRequest(authz, mock.Ctx)

					switch method {
					case http.MethodGet, http.MethodOptions, http.MethodHead:
						assert.Equal(t, http.StatusFound, mock.Ctx.Response.StatusCode())
					default:
						assert.Equal(t, http.StatusSeeOther, mock.Ctx.Response.StatusCode())
					}

					query := expected.Query()
					query.Set(queryArgRD, pairURI.TargetURI.String())
					query.Set(queryArgRM, method)
					expected.RawQuery = query.Encode()

					assert.Equal(t, expected.String(), string(mock.Ctx.Response.Header.Peek(headers.Location)))
				})
			}
		})
	}
}

func (s *ExtAuthzAuthzSuite) TestShouldHandleAllMethodsOverrideAutheliaURLDeny() {
	for _, method := range testRequestMethods {
		s.T().Run(fmt.Sprintf("Method%s", method), func(t *testing.T) {
			for _, pairURI := range []urlpair{
				{s.RequireParseRequestURI("https://one-factor.example.com"), s.RequireParseRequestURI("https://auth-from-override.example.com/")},
				{s.RequireParseRequestURI("https://one-factor.example.com/subpath"), s.RequireParseRequestURI("https://auth-from-override.example.com/")},
				{s.RequireParseRequestURI("https://one-factor.example2.com"), s.RequireParseRequestURI("https://auth-from-override.example2.com/")},
				{s.RequireParseRequestURI("https://one-factor.example2.com/subpath"), s.RequireParseRequestURI("https://auth-from-override.example2.com/")},
			} {
				t.Run(pairURI.TargetURI.String(), func(t *testing.T) {
					expected := s.RequireParseRequestURI(pairURI.AutheliaURI.String())

					authz := s.BuildWithDelayer()

					mock := mocks.NewMockAutheliaCtx(t)
					defer mock.Close()

					mock.Ctx.Request.Header.Set("X-Authelia-Url", pairURI.AutheliaURI.String())
					s.setRequest(mock.Ctx, method, pairURI.TargetURI, true, false)

					handleAuthzRequest(authz, mock.Ctx)

					switch method {
					case http.MethodGet, http.MethodOptions, http.MethodHead:
						assert.Equal(t, http.StatusFound, mock.Ctx.Response.StatusCode())
					default:
						assert.Equal(t, http.StatusSeeOther, mock.Ctx.Response.StatusCode())
					}

					query := expected.Query()
					query.Set(queryArgRD, pairURI.TargetURI.String())
					query.Set(queryArgRM, method)
					expected.RawQuery = query.Encode()

					assert.Equal(t, expected.String(), string(mock.Ctx.Response.Header.Peek(headers.Location)))
				})
			}
		})
	}
}

func (s *ExtAuthzAuthzSuite) TestShouldHandleAllMethodsMissingAutheliaURLDeny() {
	for _, method := range testRequestMethods {
		s.T().Run(fmt.Sprintf("Method%s", method), func(t *testing.T) {
			for _, targetURI := range []*url.URL{
				s.RequireParseRequestURI("https://bypass.example.com"),
				s.RequireParseRequestURI("https://bypass.example.com/subpath"),
				s.RequireParseRequestURI("https://bypass.example2.com"),
				s.RequireParseRequestURI("https://bypass.example2.com/subpath"),
			} {
				t.Run(targetURI.String(), func(t *testing.T) {
					authz := s.BuildWithDelayer()

					mock := mocks.NewMockAutheliaCtx(t)
					defer mock.Close()

					s.ConfigureMockSessionProviderWithoutAutheliaURLs(mock)

					s.setRequest(mock.Ctx, method, targetURI, true, false)

					handleAuthzRequest(authz, mock.Ctx)

					assert.Equal(t, http.StatusBadRequest, mock.Ctx.Response.StatusCode())
					assert.Equal(t, fmt.Sprintf("%d %s", http.StatusBadRequest, http.StatusText(http.StatusBadRequest)), string(mock.Ctx.Response.Body()))
					assert.Equal(t, "", string(mock.Ctx.Response.Header.Peek(headers.Location)))
					assert.Equal(t, "text/plain; charset=utf-8", string(mock.Ctx.Response.Header.Peek(headers.ContentType)))
				})
			}
		})
	}
}

func (s *ExtAuthzAuthzSuite) TestShouldHandleAllMethodsXHRDeny() {
	for _, method := range testRequestMethods {
		s.T().Run(fmt.Sprintf("Method%s", method), func(t *testing.T) {
			for xname, x := range testXHR {
				t.Run(xname, func(t *testing.T) {
					for _, pairURI := range []urlpair{
						{s.RequireParseRequestURI("https://one-factor.example.com"), s.RequireParseRequestURI("https://login.example.com:8080/")},
						{s.RequireParseRequestURI("https://one-factor.example.com/subpath"), s.RequireParseRequestURI("https://login.example.com:8080/")},
						{s.RequireParseRequestURI("https://one-factor.example2.com"), s.RequireParseRequestURI("https://auth.example2.com/")},
						{s.RequireParseRequestURI("https://one-factor.example2.com/subpath"), s.RequireParseRequestURI("https://auth.example2.com/")},
					} {
						t.Run(pairURI.TargetURI.String(), func(t *testing.T) {
							expected := s.RequireParseRequestURI(pairURI.AutheliaURI.String())

							authz := s.BuildWithDelayer()

							mock := mocks.NewMockAutheliaCtx(t)
							defer mock.Close()

							s.setRequest(mock.Ctx, method, pairURI.TargetURI, x, x)

							mock.Ctx.SetUserValue(middlewares.UserValueRouterKeyExtAuthzPath, pairURI.TargetURI.Path)

							handleAuthzRequest(authz, mock.Ctx)

							assert.Equal(t, http.StatusUnauthorized, mock.Ctx.Response.StatusCode())

							query := expected.Query()
							query.Set(queryArgRD, pairURI.TargetURI.String())
							query.Set(queryArgRM, method)
							expected.RawQuery = query.Encode()

							assert.Equal(t, expected.String(), string(mock.Ctx.Response.Header.Peek(headers.Location)))
						})
					}
				})
			}
		})
	}
}

func (s *ExtAuthzAuthzSuite) TestShouldHandleInvalidMethodCharsDeny() {
	for _, method := range testRequestMethods {
		method += "1"

		s.T().Run(fmt.Sprintf("Method%s", method), func(t *testing.T) {
			for _, targetURI := range []*url.URL{
				s.RequireParseRequestURI("https://bypass.example.com"),
				s.RequireParseRequestURI("https://bypass.example.com/subpath"),
				s.RequireParseRequestURI("https://bypass.example2.com"),
				s.RequireParseRequestURI("https://bypass.example2.com/subpath"),
			} {
				t.Run(targetURI.String(), func(t *testing.T) {
					authz := s.BuildWithDelayer()

					mock := mocks.NewMockAutheliaCtx(t)
					defer mock.Close()

					s.setRequest(mock.Ctx, method, targetURI, true, false)

					handleAuthzRequest(authz, mock.Ctx)

					assert.Equal(t, http.StatusBadRequest, mock.Ctx.Response.StatusCode())
					assert.Equal(t, []byte(nil), mock.Ctx.Response.Header.Peek(headers.Location))
				})
			}
		})
	}
}

func (s *ExtAuthzAuthzSuite) TestShouldHandleMissingHostDeny() {
	for _, method := range testRequestMethods {
		s.T().Run(fmt.Sprintf("Method%s", method), func(t *testing.T) {
			authz := s.BuildWithDelayer()

			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			s.setRequest(mock.Ctx, method, nil, true, false)

			handleAuthzRequest(authz, mock.Ctx)

			assert.Equal(t, http.StatusBadRequest, mock.Ctx.Response.StatusCode())
			assert.Equal(t, []byte(nil), mock.Ctx.Response.Header.Peek(headers.Location))
		})
	}
}

func (s *ExtAuthzAuthzSuite) TestShouldHandleAllMethodsAllow() {
	for _, method := range testRequestMethods {
		s.T().Run(fmt.Sprintf("Method%s", method), func(t *testing.T) {
			for _, targetURI := range []*url.URL{
				s.RequireParseRequestURI("https://bypass.example.com"),
				s.RequireParseRequestURI("https://bypass.example.com/subpath"),
				s.RequireParseRequestURI("https://bypass.example2.com"),
				s.RequireParseRequestURI("https://bypass.example2.com/subpath"),
			} {
				t.Run(targetURI.String(), func(t *testing.T) {
					authz := s.BuildWithDelayer()

					mock := mocks.NewMockAutheliaCtx(t)
					defer mock.Close()

					s.setRequest(mock.Ctx, method, targetURI, true, false)

					handleAuthzRequest(authz, mock.Ctx)

					assert.Equal(t, http.StatusOK, mock.Ctx.Response.StatusCode())
					assert.Equal(t, []byte(nil), mock.Ctx.Response.Header.Peek(headers.Location))
				})
			}
		})
	}
}

func (s *ExtAuthzAuthzSuite) TestShouldHandleAllMethodsAllowXHR() {
	for _, method := range testRequestMethods {
		s.T().Run(fmt.Sprintf("Method%s", method), func(t *testing.T) {
			for xname, x := range testXHR {
				t.Run(xname, func(t *testing.T) {
					for _, targetURI := range []*url.URL{
						s.RequireParseRequestURI("https://bypass.example.com"),
						s.RequireParseRequestURI("https://bypass.example.com/subpath"),
						s.RequireParseRequestURI("https://bypass.example2.com"),
						s.RequireParseRequestURI("https://bypass.example2.com/subpath"),
					} {
						t.Run(targetURI.String(), func(t *testing.T) {
							authz := s.BuildWithDelayer()

							mock := mocks.NewMockAutheliaCtx(t)
							defer mock.Close()

							s.setRequest(mock.Ctx, method, targetURI, x, x)

							handleAuthzRequest(authz, mock.Ctx)

							assert.Equal(t, http.StatusOK, mock.Ctx.Response.StatusCode())
							assert.Equal(t, []byte(nil), mock.Ctx.Response.Header.Peek(headers.Location))
						})
					}
				})
			}
		})
	}
}

func (s *ExtAuthzAuthzSuite) TestShouldHandleAllMethodsWithMethodsACL() {
	for _, method := range testRequestMethods {
		s.T().Run(fmt.Sprintf("Method%s", method), func(t *testing.T) {
			for _, methodACL := range testRequestMethods {
				targetURI := s.RequireParseRequestURI(fmt.Sprintf("https://bypass-%s.example.com", strings.ToLower(methodACL)))
				t.Run(targetURI.String(), func(t *testing.T) {
					authz := s.BuildWithDelayer()

					mock := mocks.NewMockAutheliaCtx(t)
					defer mock.Close()

					s.setRequest(mock.Ctx, method, targetURI, true, false)

					handleAuthzRequest(authz, mock.Ctx)

					if method == methodACL {
						assert.Equal(t, http.StatusOK, mock.Ctx.Response.StatusCode())
						assert.Equal(t, []byte(nil), mock.Ctx.Response.Header.Peek(headers.Location))
					} else {
						expected := s.RequireParseRequestURI("https://login.example.com:8080/")

						query := expected.Query()
						query.Set(queryArgRD, targetURI.String())
						query.Set(queryArgRM, method)
						expected.RawQuery = query.Encode()

						switch method {
						case http.MethodHead:
							assert.Equal(t, http.StatusFound, mock.Ctx.Response.StatusCode())
							assert.Nil(t, mock.Ctx.Response.Body())
						case http.MethodGet, http.MethodOptions:
							assert.Equal(t, http.StatusFound, mock.Ctx.Response.StatusCode())
							assert.Equal(t, fmt.Sprintf(`<a href="%s">%d %s</a>`, utils.StringHTMLEscape(expected.String()), http.StatusFound, http.StatusText(http.StatusFound)), string(mock.Ctx.Response.Body()))
						default:
							assert.Equal(t, http.StatusSeeOther, mock.Ctx.Response.StatusCode())
							assert.Equal(t, fmt.Sprintf(`<a href="%s">%d %s</a>`, utils.StringHTMLEscape(expected.String()), http.StatusSeeOther, http.StatusText(http.StatusSeeOther)), string(mock.Ctx.Response.Body()))
						}

						assert.Equal(t, expected.String(), string(mock.Ctx.Response.Header.Peek(headers.Location)))
					}
				})
			}
		})
	}
}

func (s *ExtAuthzAuthzSuite) TestShouldHandleInvalidURLForCVE202132637() {
	testCases := []struct {
		name         string
		scheme, host []byte
		path         string
		expected     int
	}{
		{"Should401UnauthorizedWithNullByte",
			[]byte("https"), []byte{0, 110, 111, 116, 45, 111, 110, 101, 45, 102, 97, 99, 116, 111, 114, 46, 101, 120, 97, 109, 112, 108, 101, 46, 99, 111, 109}, "/path-example",
			http.StatusBadRequest,
		},
		{"Should200OkWithoutNullByte",
			[]byte("https"), []byte{110, 111, 116, 45, 111, 110, 101, 45, 102, 97, 99, 116, 111, 114, 46, 101, 120, 97, 109, 112, 108, 101, 46, 99, 111, 109}, "/path-example",
			http.StatusOK,
		},
	}

	for _, tc := range testCases {
		s.T().Run(tc.name, func(t *testing.T) {
			for _, method := range testRequestMethods {
				t.Run(fmt.Sprintf("Method%s", method), func(t *testing.T) {
					authz := s.BuildWithDelayer()

					mock := mocks.NewMockAutheliaCtx(t)
					defer mock.Close()

					mock.Ctx.Configuration.AccessControl.DefaultPolicy = testBypass
					mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&mock.Ctx.Configuration)

					mock.Ctx.Request.SetHostBytes(tc.host)
					mock.Ctx.Request.Header.SetMethodBytes([]byte(method))
					mock.Ctx.Request.Header.SetBytesKV([]byte(headers.XForwardedProto), tc.scheme)
					mock.Ctx.Request.Header.Del(headers.XForwardedHost)
					mock.Ctx.Request.Header.Set(headers.Accept, "text/html; charset=utf-8")
					mock.Ctx.SetUserValue(middlewares.UserValueRouterKeyExtAuthzPath, tc.path)

					handleAuthzRequest(authz, mock.Ctx)

					assert.Equal(t, tc.expected, mock.Ctx.Response.StatusCode())
					assert.Equal(t, []byte(nil), mock.Ctx.Response.Header.Peek(headers.Location))
				})
			}
		})
	}
}

func (s *ExtAuthzAuthzSuite) TestShouldNotHandleAuthRequestAllMethodsAllow() {
	for _, method := range testRequestMethods {
		s.T().Run(fmt.Sprintf("OriginalMethod%s", method), func(t *testing.T) {
			for _, targetURI := range []*url.URL{
				s.RequireParseRequestURI("https://bypass.example.com"),
				s.RequireParseRequestURI("https://bypass.example.com/subpath"),
				s.RequireParseRequestURI("https://bypass.example2.com"),
				s.RequireParseRequestURI("https://bypass.example2.com/subpath"),
			} {
				t.Run(targetURI.String(), func(t *testing.T) {
					authz := s.BuildWithDelayer()

					mock := mocks.NewMockAutheliaCtx(t)

					defer mock.Close()

					setRequestAuthRequest(mock.Ctx, method, targetURI, true, false)

					handleAuthzRequest(authz, mock.Ctx)

					assert.Equal(t, http.StatusBadRequest, mock.Ctx.Response.StatusCode())
					assert.Equal(t, []byte(nil), mock.Ctx.Response.Header.Peek(headers.Location))
				})
			}
		})
	}
}

func (s *ExtAuthzAuthzSuite) TestShouldNotHandleAuthRequestAllMethodsWithMethodsACL() {
	for _, method := range testRequestMethods {
		s.T().Run(fmt.Sprintf("Method%s", method), func(t *testing.T) {
			for _, methodACL := range testRequestMethods {
				targetURI := s.RequireParseRequestURI(fmt.Sprintf("https://bypass-%s.example.com", strings.ToLower(methodACL)))
				t.Run(targetURI.String(), func(t *testing.T) {
					authz := s.BuildWithDelayer()

					mock := mocks.NewMockAutheliaCtx(t)
					defer mock.Close()

					setRequestAuthRequest(mock.Ctx, method, targetURI, true, false)

					handleAuthzRequest(authz, mock.Ctx)

					assert.Equal(t, http.StatusBadRequest, mock.Ctx.Response.StatusCode())
					assert.Equal(t, []byte(nil), mock.Ctx.Response.Header.Peek(headers.Location))
				})
			}
		})
	}
}

func (s *ExtAuthzAuthzSuite) TestShouldNotHandleForwardAuthAllMethodsAllow() {
	for _, method := range testRequestMethods {
		s.T().Run(fmt.Sprintf("Method%s", method), func(t *testing.T) {
			for _, targetURI := range []*url.URL{
				s.RequireParseRequestURI("https://bypass.example.com"),
				s.RequireParseRequestURI("https://bypass.example.com/subpath"),
				s.RequireParseRequestURI("https://bypass.example2.com"),
				s.RequireParseRequestURI("https://bypass.example2.com/subpath"),
			} {
				t.Run(targetURI.String(), func(t *testing.T) {
					authz := s.BuildWithDelayer()

					mock := mocks.NewMockAutheliaCtx(t)
					defer mock.Close()

					setRequestForwardAuth(mock.Ctx, method, targetURI, true, false)

					handleAuthzRequest(authz, mock.Ctx)

					assert.Equal(t, http.StatusBadRequest, mock.Ctx.Response.StatusCode())
					assert.Equal(t, []byte(nil), mock.Ctx.Response.Header.Peek(headers.Location))
				})
			}
		})
	}
}

func (s *ExtAuthzAuthzSuite) TestShouldNotHandleForwardAuthAllMethodsAllowXHR() {
	for _, method := range testRequestMethods {
		s.T().Run(fmt.Sprintf("Method%s", method), func(t *testing.T) {
			for xname, x := range testXHR {
				t.Run(xname, func(t *testing.T) {
					for _, targetURI := range []*url.URL{
						s.RequireParseRequestURI("https://bypass.example.com"),
						s.RequireParseRequestURI("https://bypass.example.com/subpath"),
						s.RequireParseRequestURI("https://bypass.example2.com"),
						s.RequireParseRequestURI("https://bypass.example2.com/subpath"),
					} {
						t.Run(targetURI.String(), func(t *testing.T) {
							authz := s.BuildWithDelayer()

							mock := mocks.NewMockAutheliaCtx(t)
							defer mock.Close()

							setRequestForwardAuth(mock.Ctx, method, targetURI, x, x)

							handleAuthzRequest(authz, mock.Ctx)

							assert.Equal(t, http.StatusBadRequest, mock.Ctx.Response.StatusCode())
							assert.Equal(t, []byte(nil), mock.Ctx.Response.Header.Peek(headers.Location))
						})
					}
				})
			}
		})
	}
}

func (s *ExtAuthzAuthzSuite) TestShouldNotHandleForwardAuthAllMethodsWithMethodsACL() {
	for _, method := range testRequestMethods {
		s.T().Run(fmt.Sprintf("Method%s", method), func(t *testing.T) {
			for _, methodACL := range testRequestMethods {
				targetURI := s.RequireParseRequestURI(fmt.Sprintf("https://bypass-%s.example.com", strings.ToLower(methodACL)))
				t.Run(targetURI.String(), func(t *testing.T) {
					authz := s.BuildWithDelayer()

					mock := mocks.NewMockAutheliaCtx(t)
					defer mock.Close()

					setRequestForwardAuth(mock.Ctx, method, targetURI, true, false)

					handleAuthzRequest(authz, mock.Ctx)

					assert.Equal(t, http.StatusBadRequest, mock.Ctx.Response.StatusCode())
					assert.Equal(t, []byte(nil), mock.Ctx.Response.Header.Peek(headers.Location))
				})
			}
		})
	}
}

func setRequestExtAuthz(ctx *middlewares.AutheliaCtx, method string, targetURI *url.URL, accept, xhr bool) {
	ctx.Request.Header.Del(headers.XForwardedHost)

	if method != "" {
		ctx.Request.Header.SetMethodBytes([]byte(method))
	}

	if targetURI != nil {
		ctx.Request.SetHost(targetURI.Host)
		ctx.Request.Header.Set(headers.XForwardedProto, targetURI.Scheme)
		ctx.SetUserValue(middlewares.UserValueRouterKeyExtAuthzPath, targetURI.Path)
		ctx.Request.URI().SetQueryString(targetURI.RawQuery)
	}

	setRequestXHRValues(ctx, accept, xhr)
}
