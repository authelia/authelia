// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/authelia/authelia/v4/internal/headers"
)

// The CrossSiteRequestForgery middleware rejects requests using an unsafe method which the browser indicates did not
// originate from the same origin. The Sec-Fetch-Site request header is used when it's available, falling back to
// comparing the Origin request header to the origin of the request. Requests which include neither header were not
// made by a browser capable of making cross-origin requests on behalf of a user and are permitted.
//
// Unlike the SameSite cookie attribute this rejects requests from other origins which are the same site, such as other
// subdomains of the session cookie domain.
func CrossSiteRequestForgery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isSafeMethod(r) || isSameOriginRequest(r) {
			next.ServeHTTP(w, r)

			return
		}

		writeStatusText(w, http.StatusForbidden)
	})
}

func isSafeMethod(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}

func isSameOriginRequest(r *http.Request) bool {
	if site := r.Header.Get(headerSecFetchSite); len(site) != 0 {
		return site == headerValueSameOrigin || site == headerValueNone
	}

	origin := r.Header.Get(headers.Origin)

	if len(origin) == 0 {
		return true
	}

	return isOriginEqual(origin, getXForwardedProto(r), getXForwardedHost(r))
}

func isOriginEqual(origin, proto, host string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil {
		return false
	}

	scheme := strings.ToLower(proto)

	if !strings.EqualFold(u.Scheme, scheme) {
		return false
	}

	return strings.EqualFold(normalizeOriginHost(scheme, u.Host), normalizeOriginHost(scheme, host))
}

func normalizeOriginHost(scheme, host string) string {
	hostname, port, err := net.SplitHostPort(host)
	if err != nil {
		return host
	}

	switch {
	case scheme == "https" && port == "443", scheme == "http" && port == "80":
		if strings.Contains(hostname, ":") {
			return "[" + hostname + "]"
		}

		return hostname
	default:
		return host
	}
}
