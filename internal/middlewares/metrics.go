// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/authelia/authelia/v4/internal/metrics"
)

// NewMetricsRequest returns a middleware if provided with a metrics.Recorder, otherwise it returns nil.
func NewMetricsRequest(metrics metrics.Recorder) (middleware Basic) {
	if metrics == nil {
		return nil
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			withBuffer(w, r, func(resp *Response, r *http.Request) {
				started := time.Now()

				next.ServeHTTP(resp, r)

				statusCode := strconv.Itoa(resp.StatusCode())
				requestMethod := formatRequestMethod(r.Method)

				if requestMethod == "" {
					metrics.RecordRequest(statusCode, "UNKNOWN", time.Since(started))
				} else {
					metrics.RecordRequest(statusCode, requestMethod, time.Since(started))
				}
			})
		})
	}
}

// NewMetricsRequestOpenIDConnect returns a middleware if provided with a metrics.Recorder, otherwise it returns nil.
func NewMetricsRequestOpenIDConnect(metrics metrics.Recorder, endpoint string) (middleware Basic) {
	if metrics == nil {
		return nil
	}

	endpoint = strings.ReplaceAll(endpoint, "-", "_")

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			withBuffer(w, r, func(resp *Response, r *http.Request) {
				started := time.Now()

				next.ServeHTTP(resp, r)

				statusCode := strconv.Itoa(resp.StatusCode())

				metrics.RecordRequestOpenIDConnect(endpoint, statusCode, time.Since(started))
			})
		})
	}
}

// NewMetricsAuthzRequest returns a middleware if provided with a metrics.Recorder, otherwise it returns nil.
func NewMetricsAuthzRequest(metrics metrics.Recorder) (middleware Basic) {
	if metrics == nil {
		return nil
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			withBuffer(w, r, func(resp *Response, r *http.Request) {
				next.ServeHTTP(resp, r)

				statusCode := strconv.Itoa(resp.StatusCode())

				metrics.RecordAuthz(statusCode)
			})
		})
	}
}
