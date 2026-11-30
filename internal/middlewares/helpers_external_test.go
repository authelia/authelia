// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares_test

import (
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/authelia/authelia/v4/internal/middlewares"
)

func responseCookie(resp *middlewares.Response, name string) *http.Cookie {
	r := http.Response{Header: resp.Header()}

	for _, cookie := range r.Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}

	return nil
}

func setTestRequestCookie(r *http.Request, name, value string) {
	cookies := r.Cookies()

	r.Header.Del("Cookie")

	for _, cookie := range cookies {
		if cookie.Name != name {
			r.AddCookie(cookie)
		}
	}

	r.Header.Add("Cookie", name+"="+value)
}

func newZeroRequest() *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)

	r.Host = ""
	r.RemoteAddr = "0.0.0.0:0"
	r.TLS = nil
	r.RequestURI = "/"

	return middlewares.WithRequestState(r)
}

func sessionSetCookie(resp *middlewares.Response) string {
	for _, value := range resp.Header().Values("Set-Cookie") {
		if strings.HasPrefix(value, "__Host-Http-authelia_session=") {
			return value
		}
	}

	return ""
}
