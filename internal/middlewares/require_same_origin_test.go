// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
)

func TestRequireSameOrigin(t *testing.T) {
	testCases := []struct {
		Name           string
		Method         string
		Headers        map[string]string
		Setup          func(t *testing.T, mock *mocks.MockAutheliaCtx)
		ExpectedStatus int
		Expected       string
		Assert         func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name:           "ShouldPassSameOrigin",
			Method:         fasthttp.MethodPost,
			Headers:        map[string]string{"Sec-Fetch-Site": "same-origin", fasthttp.HeaderOrigin: "https://login.example.com:8080"},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       "Example Nil",
		},
		{
			Name:           "ShouldPassSameOriginIgnoringCase",
			Method:         fasthttp.MethodDelete,
			Headers:        map[string]string{"Sec-Fetch-Site": "Same-Origin", fasthttp.HeaderOrigin: "HTTPS://LOGIN.EXAMPLE.COM:8080"},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       "Example Nil",
		},
		{
			Name:           "ShouldPassSameOriginFetchSiteWithoutOrigin",
			Method:         fasthttp.MethodPut,
			Headers:        map[string]string{"Sec-Fetch-Site": "same-origin"},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       "Example Nil",
		},
		{
			Name:           "ShouldPassMatchingOriginWithoutFetchSite",
			Method:         fasthttp.MethodPatch,
			Headers:        map[string]string{fasthttp.HeaderOrigin: "https://login.example.com:8080"},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       "Example Nil",
		},
		{
			Name:           "ShouldForbidCrossSiteFetchSite",
			Method:         fasthttp.MethodPost,
			Headers:        map[string]string{"Sec-Fetch-Site": "cross-site", fasthttp.HeaderOrigin: "https://login.example.com:8080"},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       "403 Forbidden",
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertLastLogMessage(t, "A cross-site request was made to an endpoint which only allows same origin requests.", "")
			},
		},
		{
			Name:           "ShouldForbidSameSiteFetchSite",
			Method:         fasthttp.MethodPost,
			Headers:        map[string]string{"Sec-Fetch-Site": "same-site"},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       "403 Forbidden",
		},
		{
			Name:           "ShouldForbidMismatchedOrigin",
			Method:         fasthttp.MethodPost,
			Headers:        map[string]string{fasthttp.HeaderOrigin: "https://evil.example.com"},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       "403 Forbidden",
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertLastLogMessage(t, "A request with a mismatched origin was made to an endpoint which only allows same origin requests.", "")
			},
		},
		{
			Name:           "ShouldForbidMismatchedOriginScheme",
			Method:         fasthttp.MethodPost,
			Headers:        map[string]string{"Sec-Fetch-Site": "same-origin", fasthttp.HeaderOrigin: "http://login.example.com:8080"},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       "403 Forbidden",
		},
		{
			Name:           "ShouldForbidNullOrigin",
			Method:         fasthttp.MethodPost,
			Headers:        map[string]string{fasthttp.HeaderOrigin: "null"},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       "403 Forbidden",
		},
		{
			Name:           "ShouldForbidUnparsableOrigin",
			Method:         fasthttp.MethodPost,
			Headers:        map[string]string{fasthttp.HeaderOrigin: "https://[::1"},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       "403 Forbidden",
		},
		{
			Name:    "ShouldForbidOriginWhenRequestOriginUnknown",
			Method:  fasthttp.MethodPost,
			Headers: map[string]string{fasthttp.HeaderOrigin: "https://login.example.com:8080"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.Header.Del(fasthttp.HeaderXForwardedHost)
			},
			ExpectedStatus: fasthttp.StatusForbidden,
			Expected:       "403 Forbidden",
		},
		{
			Name:           "ShouldPassNeitherHeader",
			Method:         fasthttp.MethodPost,
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       "Example Nil",
		},
		{
			Name:           "ShouldNotCheckGET",
			Method:         fasthttp.MethodGet,
			Headers:        map[string]string{"Sec-Fetch-Site": "cross-site", fasthttp.HeaderOrigin: "https://evil.example.com"},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       "Example Nil",
		},
		{
			Name:           "ShouldNotCheckHEAD",
			Method:         fasthttp.MethodHead,
			Headers:        map[string]string{"Sec-Fetch-Site": "cross-site", fasthttp.HeaderOrigin: "https://evil.example.com"},
			ExpectedStatus: fasthttp.StatusOK,
			Expected:       "Example Nil",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Request.Header.SetMethod(tc.Method)

			for key, value := range tc.Headers {
				mock.Ctx.Request.Header.Set(key, value)
			}

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			middlewares.RequireSameOrigin(NilHandler)(mock.Ctx)

			assert.Equal(t, tc.ExpectedStatus, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Expected, string(mock.Ctx.Response.Body()))

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}
