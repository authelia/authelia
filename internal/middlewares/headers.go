// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"github.com/valyala/fasthttp"
)

// The SecurityHeaders middleware adds several modern recommended security headers with safe values.
func SecurityHeaders(next fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		SetStandardSecurityHeaders(ctx)

		next(ctx)
	}
}

// The SecurityHeadersRelaxed middleware adds several modern recommended security headers with relaxed values.
func SecurityHeadersRelaxed(next fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		SetRelaxedSecurityHeaders(ctx)

		next(ctx)
	}
}

// The SecurityHeadersBase middleware adds several modern recommended security headers with relaxed values.
func SecurityHeadersBase(next fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		SetBaseSecurityHeaders(ctx)

		next(ctx)
	}
}

// The SetStandardSecurityHeaders function adds several modern recommended security headers with safe values.
func SetStandardSecurityHeaders(ctx *fasthttp.RequestCtx) {
	SetBaseSecurityHeaders(ctx)

	ctx.Response.Header.SetBytesKV(headerCrossOriginOpenerPolicy, headerValueSameOrigin)
	ctx.Response.Header.SetBytesKV(headerCrossOriginEmbedderPolicy, headerValueRequireCORP)
	ctx.Response.Header.SetBytesKV(headerCrossOriginResourcePolicy, headerValueSameSite)
}

// The SetRelaxedSecurityHeaders function adds several modern recommended security headers with relaxed values.
func SetRelaxedSecurityHeaders(ctx *fasthttp.RequestCtx) {
	SetBaseSecurityHeaders(ctx)

	ctx.Response.Header.SetBytesKV(headerCrossOriginOpenerPolicy, headerValueSameOrigin)
	ctx.Response.Header.SetBytesKV(headerCrossOriginEmbedderPolicy, headerValueUnsafeNone)
	ctx.Response.Header.SetBytesKV(headerCrossOriginResourcePolicy, headerValueCrossOrigin)
}

// SetBaseSecurityHeaders sets the security headers applied to every response.
func SetBaseSecurityHeaders(ctx *fasthttp.RequestCtx) {
	ctx.Response.Header.SetBytesKV(headerXContentTypeOptions, headerValueNoSniff)
	ctx.Response.Header.SetBytesKV(headerReferrerPolicy, headerValueStrictOriginCrossOrigin)
	ctx.Response.Header.SetBytesKV(headerPermissionsPolicy, headerValuePermissionsPolicy)
	ctx.Response.Header.SetBytesKV(headerXFrameOptions, headerValueDENY)
	ctx.Response.Header.SetBytesKV(headerXDNSPrefetchControl, headerValueOff)
}

// SecurityHeadersCSPNone middleware adds the Content-Security-Policy header with the value "default-src 'none';".
func SecurityHeadersCSPNone(next fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		SetSecurityHeadersCSPNone(ctx)

		next(ctx)
	}
}

// SecurityHeadersCSPNoneOpenIDConnect middleware adds the Content-Security-Policy header with the value
// "default-src 'none'" except in special circumstances.
func SecurityHeadersCSPNoneOpenIDConnect(next fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		ctx.SetUserValue(UserValueKeyOpenIDConnectResponseModeFormPost, false)
		ctx.SetUserValue(UserValueKeyExternalIdentityResponseModeFragment, false)

		next(ctx)

		if modeFormPost, ok := ctx.UserValue(UserValueKeyOpenIDConnectResponseModeFormPost).(bool); ok && modeFormPost {
			ctx.Response.Header.SetBytesKV(headerContentSecurityPolicy, headerValueCSPNoneFormPost)
		} else if modeFragment, ok := ctx.UserValue(UserValueKeyExternalIdentityResponseModeFragment).(bool); ok && modeFragment {
			ctx.Response.Header.SetBytesKV(headerContentSecurityPolicy, headerValueCSPNoneFragment)
		} else {
			ctx.Response.Header.SetBytesKV(headerContentSecurityPolicy, headerValueCSPNone)
		}
	}
}

// SecurityHeadersCSPNoneFramed middleware adds the Content-Security-Policy header with the value of CSPNoneFramed, unless
// the handler does, and removes the header which forbids framing. It must only be used for a response the user can't
// interact with.
func SecurityHeadersCSPNoneFramed(next fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		next(ctx)

		ctx.Response.Header.DelBytes(headerXFrameOptions)

		if len(ctx.Response.Header.PeekBytes(headerContentSecurityPolicy)) == 0 {
			ctx.Response.Header.SetBytesK(headerContentSecurityPolicy, CSPNoneFramed)
		}
	}
}

// SecurityHeadersCSPSelf middleware adds the Content-Security-Policy header with the value "default-src 'self';".
func SecurityHeadersCSPSelf(next fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		ctx.Response.Header.SetBytesKV(headerContentSecurityPolicy, headerValueCSPSelf)

		next(ctx)
	}
}

// SetSecurityHeadersCSPNone function adds the Content-Security-Policy header with the value "default-src 'none';".
func SetSecurityHeadersCSPNone(ctx *fasthttp.RequestCtx) {
	ctx.Response.Header.SetBytesKV(headerContentSecurityPolicy, headerValueCSPNone)
}

// SecurityHeadersNoStore middleware adds the Pragma no-cache and Cache-Control no-store headers.
func SecurityHeadersNoStore(next fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		ctx.Response.Header.SetBytesKV(headerPragma, headerValueNoCache)
		ctx.Response.Header.SetBytesKV(headerCacheControl, headerValueNoStore)

		next(ctx)
	}
}

// SecurityHeadersNoStoreAfter middleware adds the Cache-Control no-store and Pragma no-cache headers after the next
// handler has been executed, ensuring the header is present even if the next handler resets the response.
func SecurityHeadersNoStoreAfter(next fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		next(ctx)

		ctx.Response.Header.SetBytesKV(headerPragma, headerValueNoCache)
		ctx.Response.Header.SetBytesKV(headerCacheControl, headerValueNoStore)
	}
}
