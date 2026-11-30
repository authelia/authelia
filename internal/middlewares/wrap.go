// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net"
	"net/http"
	"strings"

	"github.com/authelia/authelia/v4/internal/headers"
)

// Wrap a handler with another middleware if it isn't nil.
func Wrap(middleware Basic, next http.Handler) (handler http.Handler) {
	if middleware == nil {
		return next
	}

	return middleware(next)
}

// MultiWrap allows wrapping a handler with additional middlewares if they are not nil.
func MultiWrap(next http.Handler, middlewares ...Basic) (handler http.Handler) {
	for i := len(middlewares) - 1; i >= 0; i-- {
		if middlewares[i] == nil {
			continue
		}

		next = middlewares[i](next)
	}

	return next
}

// RequestCtxRemoteIP returns the remote IP of the given request. This is the left most value of the first
// X-Forwarded-For header that is not empty if it is a valid IP, otherwise it is the TCP remote IP.
func RequestCtxRemoteIP(r *http.Request) net.IP {
	for _, header := range r.Header.Values(headers.XForwardedFor) {
		if len(strings.TrimSpace(header)) == 0 {
			continue
		}

		value, _, _ := strings.Cut(header, ",")

		if ip := net.ParseIP(strings.TrimSpace(value)); ip != nil {
			return ip
		}

		break
	}

	return requestPeerIP(r)
}
