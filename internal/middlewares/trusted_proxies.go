// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	hdr "github.com/authelia/authelia/v4/internal/headers"
)

// NewTrustedProxies returns a middleware that removes headers from requests where the client is not trusted as a
// proxy.
func NewTrustedProxies(config schema.ServerHeadersTrustedProxies) Middleware {
	return func(next http.Handler) http.Handler {
		if !config.Enable {
			return next
		}

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case !isTrustedPeer(r, config.Networks):
				deleteProxyHeaders(r.Header)
				deleteProxyHeaders(r.Trailer)
			case config.WalkXForwardedFor && len(r.Header.Values(hdr.XForwardedFor)) != 0:
				ip := walkXForwardedFor(r, config.Networks)

				r.Header.Set(hdr.XForwardedFor, ip.String())
			}

			next.ServeHTTP(w, r)
		})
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

	var arg string

	switch implementation {
	case schema.AuthzImplementationExtAuthz:
		return nil
	case schema.AuthzImplementationForwardAuth, schema.AuthzImplementationAuthRequest:
		arg = queryArgAutheliaURL
	default:
		arg = queryArgRedirect
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isTrustedPeer(r, config.Networks) {
				deleteQueryArg(r, arg)
			}

			next.ServeHTTP(w, r)
		})
	}
}

// TrustedProxiesRemoteIP returns the remote IP of a request which has not passed through the [NewTrustedProxies]
// middleware, such as one which failed to be read by the server.
func TrustedProxiesRemoteIP(r *http.Request, config schema.ServerHeadersTrustedProxies) net.IP {
	switch {
	case !config.Enable:
		return RequestCtxRemoteIP(r)
	case !isTrustedPeer(r, config.Networks):
		return requestPeerIP(r)
	case config.WalkXForwardedFor:
		return walkXForwardedFor(r, config.Networks)
	default:
		return RequestCtxRemoteIP(r)
	}
}

func isTrustedPeer(r *http.Request, networks []*net.IPNet) bool {
	return isTrustedAddr(requestRemoteAddr(r), networks)
}

func isTrustedAddr(addr net.Addr, networks []*net.IPNet) bool {
	switch addr := addr.(type) {
	case *net.UnixAddr:
		return true
	case *net.TCPAddr:
		return containsIP(addr.IP, networks)
	default:
		return false
	}
}

func walkXForwardedFor(r *http.Request, networks []*net.IPNet) (client net.IP) {
	client = requestPeerIP(r)

	values := r.Header.Values(hdr.XForwardedFor)

	if len(values) == 0 {
		return client
	}

	entries := strings.Split(strings.Join(values, ","), ",")

	for _, entry := range slices.Backward(entries) {
		ip := net.ParseIP(strings.TrimSpace(entry))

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

func deleteQueryArg(r *http.Request, arg string) {
	if r.URL == nil {
		return
	}

	query := parseQuery(r.URL.RawQuery)

	if _, ok := query[arg]; !ok {
		return
	}

	query.Del(arg)

	u := *r.URL

	u.RawQuery = query.Encode()

	r.URL = &u
}

func deleteProxyHeaders(header http.Header) {
	for key := range header {
		if proxyHeader(key) {
			delete(header, key)
		}
	}
}

func proxyHeader(key string) bool {
	lower := strings.ToLower(key)

	switch {
	case strings.HasPrefix(lower, headerPrefixXForwarded),
		strings.HasPrefix(lower, headerPrefixXOriginal),
		strings.HasPrefix(lower, headerPrefixXReal):
		return true
	case strings.EqualFold(key, hdr.Forwarded),
		strings.EqualFold(key, hdr.Via),
		strings.EqualFold(key, headerXAutheliaURL):
		return true
	default:
		return false
	}
}

func containsIP(ip net.IP, networks []*net.IPNet) bool {
	for _, network := range networks {
		if network.Contains(ip) {
			return true
		}
	}

	return false
}
