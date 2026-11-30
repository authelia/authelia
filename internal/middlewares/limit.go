// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
)

// LimitRequestBody returns a middleware which rejects requests with a Content-Length larger than limit with a 413
// Request Entity Too Large response, and limits the number of bytes which can be read from the body of any other
// request to limit. When applied more than once the smallest limit applies.
func LimitRequestBody(limit int64) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > limit {
				writeStatusText(w, http.StatusRequestEntityTooLarge)

				return
			}

			if r.Body != nil && r.Body != http.NoBody {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}

			next.ServeHTTP(w, r)
		})
	}
}
