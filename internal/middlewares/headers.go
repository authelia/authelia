// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"

	"github.com/authelia/authelia/v4/internal/headers"
)

// The SecurityHeaders middleware adds several modern recommended security headers with safe values.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SetStandardSecurityHeaders(w)

		next.ServeHTTP(w, r)
	})
}

// The SecurityHeadersRelaxed middleware adds several modern recommended security headers with relaxed values.
func SecurityHeadersRelaxed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SetRelaxedSecurityHeaders(w)

		next.ServeHTTP(w, r)
	})
}

// The SecurityHeadersBase middleware adds several modern recommended security headers with relaxed values.
func SecurityHeadersBase(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SetBaseSecurityHeaders(w)

		next.ServeHTTP(w, r)
	})
}

// The SetStandardSecurityHeaders function adds several modern recommended security headers with safe values.
func SetStandardSecurityHeaders(w http.ResponseWriter) {
	SetBaseSecurityHeaders(w)

	w.Header().Set(headerCrossOriginOpenerPolicy, headerValueSameOrigin)
	w.Header().Set(headerCrossOriginEmbedderPolicy, headerValueRequireCORP)
	w.Header().Set(headerCrossOriginResourcePolicy, headerValueSameSite)
}

// The SetRelaxedSecurityHeaders function adds several modern recommended security headers with relaxed values.
func SetRelaxedSecurityHeaders(w http.ResponseWriter) {
	SetBaseSecurityHeaders(w)

	w.Header().Set(headerCrossOriginOpenerPolicy, headerValueSameOrigin)
	w.Header().Set(headerCrossOriginEmbedderPolicy, headerValueUnsafeNone)
	w.Header().Set(headerCrossOriginResourcePolicy, headerValueCrossOrigin)
}

// SetBaseSecurityHeaders sets the security headers applied to every response.
func SetBaseSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set(headers.XContentTypeOptions, headerValueNoSniff)
	w.Header().Set(headers.ReferrerPolicy, headerValueStrictOriginCrossOrigin)
	w.Header().Set(headerPermissionsPolicy, headerValuePermissionsPolicy)
	w.Header().Set(headers.XFrameOptions, headerValueDENY)
	w.Header().Set(headerXDNSPrefetchControl, headerValueOff)
}

// SecurityHeadersCSPNone middleware adds the Content-Security-Policy header with the value "default-src 'none';".
func SecurityHeadersCSPNone(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SetSecurityHeadersCSPNone(w)

		next.ServeHTTP(w, r)
	})
}

// SecurityHeadersCSPNoneOpenIDConnect middleware adds the Content-Security-Policy header with the value
// "default-src 'none'" except in special circumstances.
func SecurityHeadersCSPNoneOpenIDConnect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		withBuffer(w, r, func(resp *Response, r *http.Request) {
			SetUserValue(r, UserValueKeyOpenIDConnectResponseModeFormPost, false)

			next.ServeHTTP(resp, r)

			if modeFormPost, ok := UserValue(r, UserValueKeyOpenIDConnectResponseModeFormPost).(bool); ok && modeFormPost {
				resp.Header().Set(headers.ContentSecurityPolicy, headerValueCSPNoneFormPost)
			} else {
				resp.Header().Set(headers.ContentSecurityPolicy, headerValueCSPNone)
			}
		})
	})
}

// SecurityHeadersCSPSelf middleware adds the Content-Security-Policy header with the value "default-src 'self';".
func SecurityHeadersCSPSelf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(headers.ContentSecurityPolicy, headerValueCSPSelf)

		next.ServeHTTP(w, r)
	})
}

// SetSecurityHeadersCSPNone function adds the Content-Security-Policy header with the value "default-src 'none';".
func SetSecurityHeadersCSPNone(w http.ResponseWriter) {
	w.Header().Set(headers.ContentSecurityPolicy, headerValueCSPNone)
}

// SecurityHeadersNoStore middleware adds the Pragma no-cache and Cache-Control no-store headers.
func SecurityHeadersNoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(headers.Pragma, headerValueNoCache)
		w.Header().Set(headers.CacheControl, headerValueNoStore)

		next.ServeHTTP(w, r)
	})
}

// SecurityHeadersNoStoreAfter middleware adds the Cache-Control no-store and Pragma no-cache headers after the next
// handler has been executed, ensuring the header is present even if the next handler resets the response.
func SecurityHeadersNoStoreAfter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		withBuffer(w, r, func(resp *Response, r *http.Request) {
			next.ServeHTTP(resp, r)

			resp.Header().Set(headers.Pragma, headerValueNoCache)
			resp.Header().Set(headers.CacheControl, headerValueNoStore)
		})
	})
}
