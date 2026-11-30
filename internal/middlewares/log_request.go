// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
)

// LogRequest provides trace logging for all requests.
func LogRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		withBuffer(w, r, func(resp *Response, r *http.Request) {
			log := NewRequestLogger(r)

			log.Trace("Request hit")

			next.ServeHTTP(resp, r)

			log.Tracef("Replied (status=%d)", resp.StatusCode())
		})
	})
}
