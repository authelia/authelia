// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/authelia/authelia/v4/internal/headers"
)

// LimitRequestBody returns a middleware which rejects requests with a Content-Length larger than limit with a 413
// Request Entity Too Large response, and limits the number of bytes which can be read from the body of any other
// request to limit. Reading beyond the limit is recorded in the request state regardless of how the body is read, so
// the Bridge replies with a 413 Request Entity Too Large response once the handler returns. When applied more than
// once the smallest limit applies. A limit of zero or less disables it.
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
				r = WithRequestState(r)

				state, _ := requestStateFrom(r)

				r.Body = &limitedBody{ReadCloser: http.MaxBytesReader(w, r.Body, limit), state: state}
			}

			next.ServeHTTP(w, r)
		})
	}
}

type limitedBody struct {
	io.ReadCloser

	state *requestState
}

func (b *limitedBody) Read(p []byte) (n int, err error) {
	n, err = b.ReadCloser.Read(p)

	var e *http.MaxBytesError

	if err != nil && errors.As(err, &e) {
		b.state.setBodyTooLarge()
	}

	return n, err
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
