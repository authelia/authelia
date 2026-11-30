// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
	"time"
)

// ArbitraryDelay returns a middleware which ensures the request takes at least the given duration.
func ArbitraryDelay(delay time.Duration) Basic {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()

			next.ServeHTTP(w, r)

			delta := delay - time.Since(started)

			if delta < 0 {
				return
			}

			time.Sleep(delta)
		})
	}
}
