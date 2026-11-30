// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
)

// AuthzEndpoint marks every request handled by next as a request to an authz endpoint, which decides which session
// cookie is honored for it: the authz cookie is honored only on requests marked this way, and the session cookie only
// on requests which aren't. It must wrap the handler where the authz endpoint routes are registered so that every
// middleware which reads the session observes the mark.
func AuthzEndpoint(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = WithRequestState(r)

		SetUserValue(r, UserValueKeyAuthzEndpoint, true)

		next.ServeHTTP(w, r)
	})
}
