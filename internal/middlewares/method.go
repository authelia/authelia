// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
)

// NewMethodMaxLength returns a middleware which rejects requests with a method longer than the provided length with a
// 400 Bad Request response.
func NewMethodMaxLength(length int) Basic {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(r.Method) > length {
				writeStatusText(w, http.StatusBadRequest)

				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
