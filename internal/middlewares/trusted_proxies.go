// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"bytes"
	"net"
	"slices"
	"strings"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
)

// NewTrustedProxies returns a middleware that removes headers from requests where the client is not trusted as a
// proxy. It always removes the client certificate headers, except for the names in keep which are only retained when
// the client is a trusted proxy. A trusted proxy never conveys the client certificate in a trailer, so a name present in
// the trailers is always removed.
func NewTrustedProxies(config schema.ServerHeadersTrustedProxies, keep ...string) Middleware {
	var remove, retain [][]byte

	for _, name := range schema.MTLSHeaders() {
		if slices.ContainsFunc(keep, func(k string) bool { return strings.EqualFold(k, name) }) {
			retain = append(retain, []byte(name))
		} else {
			remove = append(remove, []byte(name))
		}
	}

	all := append(slices.Clone(remove), retain...)

	return func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			trusted := config.Enable && isTrustedPeer(ctx, config.Networks)

			deleteCertificateHeaders(ctx, ctx.Request.Header.PeekTrailerKeys(), all)

			if trusted {
				deleteCertificateHeaders(ctx, ctx.Request.Header.PeekKeys(), remove)
			} else {
				deleteCertificateHeaders(ctx, ctx.Request.Header.PeekKeys(), all)
			}

			if !config.Enable {
				next(ctx)

				return
			}

			switch {
			case !trusted:
				deleteProxyHeaders(&ctx.Request.Header, ctx.Request.Header.PeekKeys())
				deleteProxyHeaders(&ctx.Request.Header, ctx.Request.Header.PeekTrailerKeys())
			case config.WalkXForwardedFor && len(ctx.Request.Header.PeekAll(fasthttp.HeaderXForwardedFor)) != 0:
				ip := walkXForwardedFor(ctx, config.Networks)

				ctx.Request.Header.DelBytes(headerXForwardedFor)
				ctx.Request.Header.SetBytesKV(headerXForwardedFor, []byte(ip.String()))
			}

			next(ctx)
		}
	}
}

func deleteCertificateHeaders(ctx *fasthttp.RequestCtx, keys, names [][]byte) {
	if len(names) == 0 {
		return
	}

	var found [][]byte

	for _, key := range keys {
		if slices.ContainsFunc(names, func(name []byte) bool { return bytes.EqualFold(name, key) }) {
			found = append(found, bytes.Clone(key))
		}
	}

	for _, key := range found {
		logging.Logger().WithFields(map[string]any{logging.FieldRemoteIP: ctx.RemoteAddr().String()}).
			Debugf("Removed client certificate header '%s' from request", key)

		ctx.Request.Header.DelBytes(key)
	}
}

// NewTrustedProxiesAuthz returns a middleware for an authz endpoint that removes the query argument the implementation
// uses to determine the portal URL from requests where the client is not trusted as a proxy. These arguments have other
// meanings outside of the authz endpoints so this must only be used with them. It returns nil if there is nothing to
// remove as the middleware is not enabled or the implementation does not use a query argument.
func NewTrustedProxiesAuthz(config schema.ServerHeadersTrustedProxies, implementation string) Basic {
	if !config.Enable {
		return nil
	}

	var arg []byte

	switch implementation {
	case schema.AuthzImplementationExtAuthz:
		return nil
	case schema.AuthzImplementationForwardAuth, schema.AuthzImplementationAuthRequest:
		arg = qryArgAutheliaURL
	default:
		arg = qryArgRedirect
	}

	return func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			if !isTrustedPeer(ctx, config.Networks) {
				ctx.QueryArgs().DelBytes(arg)
			}

			next(ctx)
		}
	}
}

// TrustedProxiesRemoteIP returns the remote IP of a request which has not passed through the [NewTrustedProxies]
// middleware, such as one which failed to be read by the server.
func TrustedProxiesRemoteIP(ctx *fasthttp.RequestCtx, config schema.ServerHeadersTrustedProxies) net.IP {
	switch {
	case !config.Enable:
		return RequestCtxRemoteIP(ctx)
	case !isTrustedPeer(ctx, config.Networks):
		return ctx.RemoteIP()
	case config.WalkXForwardedFor:
		return walkXForwardedFor(ctx, config.Networks)
	default:
		return RequestCtxRemoteIP(ctx)
	}
}

func isTrustedPeer(ctx *fasthttp.RequestCtx, networks []*net.IPNet) bool {
	switch addr := ctx.RemoteAddr().(type) {
	case *net.UnixAddr:
		return true
	case *net.TCPAddr:
		return containsIP(addr.IP, networks)
	default:
		return false
	}
}

func walkXForwardedFor(ctx *fasthttp.RequestCtx, networks []*net.IPNet) (client net.IP) {
	client = ctx.RemoteIP()

	values := ctx.Request.Header.PeekAll(fasthttp.HeaderXForwardedFor)

	if len(values) == 0 {
		return client
	}

	entries := bytes.Split(bytes.Join(values, []byte(",")), []byte(","))

	for _, entry := range slices.Backward(entries) {
		ip := net.ParseIP(string(bytes.TrimSpace(entry)))

		if ip == nil {
			return client
		}

		client = ip

		if !containsIP(ip, networks) {
			return client
		}
	}

	return client
}

func deleteProxyHeaders(header *fasthttp.RequestHeader, keys [][]byte) {
	for _, key := range keys {
		if !proxyHeader(key) {
			continue
		}

		header.DelBytes(key)
	}
}

func proxyHeader(key []byte) bool {
	if bytes.HasPrefix(key, headerPrefixXForwarded) {
		return true
	}

	if bytes.HasPrefix(key, headerPrefixXOriginal) {
		return true
	}

	if bytes.HasPrefix(key, headerPrefixXReal) {
		return true
	}

	if bytes.EqualFold(key, headerForwarded) {
		return true
	}

	if bytes.EqualFold(key, headerVia) {
		return true
	}

	if bytes.EqualFold(key, headerXAutheliaURL) {
		return true
	}

	return false
}

func containsIP(ip net.IP, networks []*net.IPNet) bool {
	for _, network := range networks {
		if network.Contains(ip) {
			return true
		}
	}

	return false
}
