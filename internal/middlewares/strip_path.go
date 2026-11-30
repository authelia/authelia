// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// StripPath strips the first level of a path.
func StripPath(path string) (middleware Middleware) {
	return func(next http.Handler) http.Handler {
		if len(path) == 0 || (len(path) == 1 && path[0] == '/') {
			return next
		}

		if path[0] != '/' {
			path = "/" + path
		}

		pattern := regexp.MustCompile(fmt.Sprintf("^%s([/?].*?)?$", path))

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			uri := requestURI(r)

			if pattern.MatchString(uri) {
				if stripped, ok := stripRequestURI(r, strings.TrimPrefix(uri, path)); ok {
					r = WithRequestState(stripped)

					SetUserValue(r, UserValueKeyBaseURL, path)
					SetUserValue(r, UserValueKeyRawURI, uri)
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

func stripRequestURI(r *http.Request, uri string) (stripped *http.Request, ok bool) {
	if len(uri) == 0 || uri[0] != '/' {
		uri = strSlash + uri
	}

	parsed, err := url.ParseRequestURI(uri)
	if err != nil {
		return r, false
	}

	stripped = r.WithContext(r.Context())

	u := &url.URL{}

	if r.URL != nil {
		*u = *r.URL
	}

	u.Path, u.RawPath, u.RawQuery, u.ForceQuery = parsed.Path, parsed.RawPath, parsed.RawQuery, parsed.ForceQuery

	stripped.URL = u
	stripped.RequestURI = uri

	return stripped, true
}
