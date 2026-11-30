// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/authelia/authelia/v4/internal/headers"
)

// LimitRequestBody returns a middleware which rejects requests with a Content-Length larger than limit with a 413
// Request Entity Too Large response, and limits the number of bytes which can be read from the body of any other
// request to limit. When applied more than once the smallest limit applies. A limit of zero or less disables it.
func LimitRequestBody(limit int64) Middleware {
	return func(next http.Handler) http.Handler {
		if limit <= 0 {
			return next
		}

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > limit {
				writeRequestEntityTooLarge(w, r)

				return
			}

			if r.Body != nil && r.Body != http.NoBody {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}

			next.ServeHTTP(w, r)
		})
	}
}

func writeRequestEntityTooLarge(w http.ResponseWriter, r *http.Request) {
	contentType, body := requestEntityTooLargeBody(r)

	w.Header().Set(headers.ContentType, contentType)

	if resp, ok := ResponseFromWriter(w); ok {
		resp.SetStatusCode(http.StatusRequestEntityTooLarge)
		resp.SetBody(body)

		return
	}

	w.Header().Set(headers.ContentLength, strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusRequestEntityTooLarge)

	_, _ = w.Write(body)
}

func requestEntityTooLargeBody(r *http.Request) (contentType string, body []byte) {
	if acceptsMIME(r, "application/json") {
		if body, err := json.Marshal(ErrorResponse{Status: "KO", Message: http.StatusText(http.StatusRequestEntityTooLarge)}); err == nil {
			return contentTypeApplicationJSON, body
		}
	}

	return contentTypeTextPlain, fmt.Appendf(nil, "%d %s", http.StatusRequestEntityTooLarge, http.StatusText(http.StatusRequestEntityTooLarge))
}
