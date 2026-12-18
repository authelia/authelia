// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestNewTrustedProxies(t *testing.T) {
	_, network, err := net.ParseCIDR("10.0.0.0/8")
	require.NoError(t, err)

	const (
		trusted   = "10.0.0.1"
		untrusted = "192.0.2.1"
	)

	testCases := []struct {
		name     string
		remote   string
		raw      string
		header   string
		expected string
	}{
		{
			"ShouldStripHeaderFromUntrusted",
			untrusted,
			"GET / HTTP/1.1\r\nHost: example.com\r\nX-Original-URL: https://example.com/\r\n\r\n",
			"X-Original-URL",
			"",
		},
		{
			"ShouldStripXAutheliaURLFromUntrusted",
			untrusted,
			"GET / HTTP/1.1\r\nHost: example.com\r\nX-Authelia-URL: https://example.com/\r\n\r\n",
			"X-Authelia-URL",
			"",
		},
		{
			"ShouldStripXRealFromUntrusted",
			untrusted,
			"GET / HTTP/1.1\r\nHost: example.com\r\nX-Real-IP: 192.0.2.2\r\n\r\n",
			"X-Real-IP",
			"",
		},
		{
			"ShouldStripXForwardedFromUntrusted",
			untrusted,
			"GET / HTTP/1.1\r\nHost: example.com\r\nX-Forwarded-For: 192.0.2.2\r\n\r\n",
			"X-Forwarded-For",
			"",
		},
		{
			"ShouldStripForwardedFromUntrusted",
			untrusted,
			"GET / HTTP/1.1\r\nHost: example.com\r\nForwarded: for=192.0.2.2\r\n\r\n",
			"Forwarded",
			"",
		},
		{
			"ShouldStripViaFromUntrusted",
			untrusted,
			"GET / HTTP/1.1\r\nHost: example.com\r\nVia: 1.1 example\r\n\r\n",
			"Via",
			"",
		},
		{
			"ShouldStripLowerCaseHeaderFromUntrusted",
			untrusted,
			"GET / HTTP/1.1\r\nHost: example.com\r\nx-forwarded-host: example.com\r\n\r\n",
			"X-Forwarded-Host",
			"",
		},
		{
			"ShouldStripLowerCaseExactHeaderFromUntrusted",
			untrusted,
			"GET / HTTP/1.1\r\nHost: example.com\r\nx-authelia-url: https://example.com/\r\n\r\n",
			"X-Authelia-URL",
			"",
		},
		{
			"ShouldNotStripProxyAuthorizationFromUntrusted",
			untrusted,
			"GET / HTTP/1.1\r\nHost: example.com\r\nProxy-Authorization: Basic abc\r\n\r\n",
			"Proxy-Authorization",
			"Basic abc",
		},
		{
			"ShouldStripHeaderFromUntrustedIPv6",
			"2001:db8::1",
			"GET / HTTP/1.1\r\nHost: example.com\r\nX-Original-URL: https://example.com/\r\n\r\n",
			"X-Original-URL",
			"",
		},
		{
			"ShouldNotStripHeaderFromTrustedIPv4Mapped",
			"::ffff:10.0.0.1",
			"GET / HTTP/1.1\r\nHost: example.com\r\nX-Original-URL: https://example.com/\r\n\r\n",
			"X-Original-URL",
			"https://example.com/",
		},
		{
			"ShouldNotStripOtherHeaderFromUntrusted",
			untrusted,
			"GET / HTTP/1.1\r\nHost: example.com\r\nX-Other: abc\r\n\r\n",
			"X-Other",
			"abc",
		},
		{
			"ShouldNotStripHeaderFromTrusted",
			trusted,
			"GET / HTTP/1.1\r\nHost: example.com\r\nX-Original-URL: https://example.com/\r\n\r\n",
			"X-Original-URL",
			"https://example.com/",
		},
		{
			"ShouldNotStripXAutheliaURLFromTrusted",
			trusted,
			"GET / HTTP/1.1\r\nHost: example.com\r\nX-Authelia-URL: https://example.com/\r\n\r\n",
			"X-Authelia-URL",
			"https://example.com/",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}

			ctx.Init(&fasthttp.Request{}, &net.TCPAddr{IP: net.ParseIP(tc.remote), Port: 1234}, nil)

			require.NoError(t, ctx.Request.Read(bufio.NewReader(strings.NewReader(tc.raw))))

			var called bool

			NewTrustedProxies(schema.ServerHeadersTrustedProxies{Enable: true, Networks: []*net.IPNet{network}})(func(ctx *fasthttp.RequestCtx) {
				called = true

				assert.Equal(t, tc.expected, string(ctx.Request.Header.Peek(tc.header)))
			})(ctx)

			assert.True(t, called)
		})
	}
}

func TestNewTrustedProxiesTrailers(t *testing.T) {
	_, network, err := net.ParseCIDR("10.0.0.0/8")
	require.NoError(t, err)

	const (
		trusted   = "10.0.0.1"
		untrusted = "192.0.2.1"
	)

	trailer := func(lines ...string) string {
		return "POST / HTTP/1.1\r\nHost: example.com\r\nTransfer-Encoding: chunked\r\n\r\n1\r\na\r\n0\r\n" + strings.Join(lines, "\r\n") + "\r\n\r\n"
	}

	enabled := schema.ServerHeadersTrustedProxies{Enable: true, Networks: []*net.IPNet{network}}

	testCases := []struct {
		name     string
		remote   string
		config   schema.ServerHeadersTrustedProxies
		raw      string
		header   string
		expected string
	}{
		{"ShouldStripTrailerFromUntrusted", untrusted, enabled, trailer("X-Original-URL: https://example.com/"), "X-Original-URL", ""},
		{"ShouldStripLowerCaseTrailerFromUntrusted", untrusted, enabled, trailer("x-original-url: https://example.com/"), "X-Original-URL", ""},
		{"ShouldStripForwardedTrailerFromUntrusted", untrusted, enabled, trailer("Forwarded: for=192.0.2.2"), "Forwarded", ""},
		{"ShouldStripViaTrailerFromUntrusted", untrusted, enabled, trailer("Via: 1.1 example"), "Via", ""},
		{"ShouldStripXAutheliaURLTrailerFromUntrusted", untrusted, enabled, trailer("X-Authelia-URL: https://example.com/"), "X-Authelia-URL", ""},
		{"ShouldStripEachTrailerFromUntrusted", untrusted, enabled, trailer("Via: 1.1 example", "X-Original-URL: https://example.com/"), "X-Original-URL", ""},
		{"ShouldNotStripOtherTrailerFromUntrusted", untrusted, enabled, trailer("X-Other: abc", "X-Original-URL: https://example.com/"), "X-Other", "abc"},
		{"ShouldNotStripTrailerFromTrusted", trusted, enabled, trailer("X-Original-URL: https://example.com/"), "X-Original-URL", "https://example.com/"},
		{"ShouldNotStripTrailerWhenDisabled", untrusted, schema.ServerHeadersTrustedProxies{}, trailer("X-Original-URL: https://example.com/"), "X-Original-URL", "https://example.com/"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}

			ctx.Init(&fasthttp.Request{}, &net.TCPAddr{IP: net.ParseIP(tc.remote), Port: 1234}, nil)

			require.NoError(t, ctx.Request.Read(bufio.NewReader(strings.NewReader(tc.raw))))
			require.NotEmpty(t, ctx.Request.Header.PeekTrailer(tc.header))

			var called bool

			NewTrustedProxies(tc.config)(func(ctx *fasthttp.RequestCtx) {
				called = true

				assert.Equal(t, tc.expected, string(ctx.Request.Header.PeekTrailer(tc.header)))
				assert.Empty(t, ctx.Request.Header.Peek(tc.header))
				assert.Equal(t, "a", string(ctx.Request.Body()))
			})(ctx)

			assert.True(t, called)
		})
	}
}

func TestNewTrustedProxiesShouldNotStripWhenDisabled(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}

	ctx.Init(&fasthttp.Request{}, &net.TCPAddr{IP: net.ParseIP("192.0.2.1"), Port: 1234}, nil)
	ctx.Request.Header.Set("X-Original-URL", "https://example.com/")

	NewTrustedProxies(schema.ServerHeadersTrustedProxies{})(func(ctx *fasthttp.RequestCtx) {
		assert.Equal(t, "https://example.com/", string(ctx.Request.Header.Peek("X-Original-URL")))
	})(ctx)
}

func TestNewTrustedProxiesShouldStripWhenEnabledWithoutNetworks(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}

	ctx.Init(&fasthttp.Request{}, &net.TCPAddr{IP: net.ParseIP("10.0.0.1"), Port: 1234}, nil)
	ctx.Request.Header.Set("X-Original-URL", "https://example.com/")

	var called bool

	NewTrustedProxies(schema.ServerHeadersTrustedProxies{Enable: true})(func(ctx *fasthttp.RequestCtx) {
		called = true

		assert.Empty(t, ctx.Request.Header.Peek("X-Original-URL"))
	})(ctx)

	assert.True(t, called)
}

func TestTrustedProxiesWalkXForwardedFor(t *testing.T) {
	_, network, err := net.ParseCIDR("10.0.0.0/8")
	require.NoError(t, err)

	const (
		trusted   = "10.0.0.1"
		untrusted = "192.0.2.1"
	)

	testCases := []struct {
		name     string
		remote   string
		walk     bool
		values   []string
		expected string
	}{
		{"ShouldReturnRightMostUntrusted", trusted, true, []string{"1.1.1.1, 203.0.113.9"}, "203.0.113.9"},
		{"ShouldSkipTrustedHops", trusted, true, []string{"1.1.1.1, 203.0.113.9, 10.0.0.2, 10.0.0.3"}, "203.0.113.9"},
		{"ShouldReturnLeftMostWhenAllTrusted", trusted, true, []string{"10.0.0.2, 10.0.0.3"}, "10.0.0.2"},
		{"ShouldCombineHeaderLines", trusted, true, []string{"203.0.113.9, 10.0.0.2", "10.0.0.3"}, "203.0.113.9"},
		{"ShouldNotUseEarlierLineOverLaterUntrusted", trusted, true, []string{"1.1.1.1", "203.0.113.9"}, "203.0.113.9"},
		{"ShouldStopAtInvalid", trusted, true, []string{"1.1.1.1, invalid, 10.0.0.2"}, "10.0.0.2"},
		{"ShouldReturnRemoteWhenRightMostInvalid", trusted, true, []string{"1.1.1.1, invalid"}, trusted},
		{"ShouldReturnRemoteWhenEntryEmpty", trusted, true, []string{"1.1.1.1,"}, trusted},
		{"ShouldTreatPortAsInvalid", trusted, true, []string{"1.1.1.1, 203.0.113.9:443"}, trusted},
		{"ShouldHandleIPv6", trusted, true, []string{"1.1.1.1, 2001:db8::1, 10.0.0.2"}, "2001:db8::1"},
		{"ShouldSkipIPv4MappedTrusted", trusted, true, []string{"203.0.113.9, ::ffff:10.0.0.2"}, "203.0.113.9"},
		{"ShouldWalkWhenFirstLineEmpty", trusted, true, []string{"", "1.1.1.1, 203.0.113.9, 10.0.0.2"}, "203.0.113.9"},
		{"ShouldReturnRemoteWhenOnlyLineEmpty", trusted, true, []string{""}, trusted},
		{"ShouldReturnRemoteWithoutHeader", trusted, true, nil, trusted},
		{"ShouldReturnRemoteWhenUntrustedPeer", untrusted, true, []string{"1.1.1.1"}, untrusted},
		{"ShouldReturnLeftMostWithoutWalk", trusted, false, []string{"1.1.1.1, 203.0.113.9"}, "1.1.1.1"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			raw := "GET / HTTP/1.1\r\nHost: example.com\r\n"

			for _, value := range tc.values {
				raw += "X-Forwarded-For: " + value + "\r\n"
			}

			config := schema.ServerHeadersTrustedProxies{Enable: true, Networks: []*net.IPNet{network}, WalkXForwardedFor: tc.walk}

			ctx := &fasthttp.RequestCtx{}

			ctx.Init(&fasthttp.Request{}, &net.TCPAddr{IP: net.ParseIP(tc.remote), Port: 1234}, nil)

			require.NoError(t, ctx.Request.Read(bufio.NewReader(strings.NewReader(raw+"\r\n"))))

			assert.Equal(t, tc.expected, TrustedProxiesRemoteIP(ctx, config).String())

			var called bool

			NewTrustedProxies(config)(func(ctx *fasthttp.RequestCtx) {
				called = true

				assert.Equal(t, tc.expected, RequestCtxRemoteIP(ctx).String())

				if tc.walk && tc.remote == trusted && tc.values != nil {
					assert.Equal(t, [][]byte{[]byte(tc.expected)}, ctx.Request.Header.PeekAll(fasthttp.HeaderXForwardedFor))
				}
			})(ctx)

			assert.True(t, called)
		})
	}
}

func TestTrustedProxiesRemoteIPShouldUseHeaderWhenDisabled(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}

	ctx.Init(&fasthttp.Request{}, &net.TCPAddr{IP: net.ParseIP("192.0.2.1"), Port: 1234}, nil)
	ctx.Request.Header.Set(fasthttp.HeaderXForwardedFor, "1.1.1.1, 203.0.113.9")

	assert.Equal(t, "1.1.1.1", TrustedProxiesRemoteIP(ctx, schema.ServerHeadersTrustedProxies{}).String())
}

func TestTrustedProxiesShouldTrustNonTCPPeer(t *testing.T) {
	config := schema.ServerHeadersTrustedProxies{Enable: true}

	ctx := &fasthttp.RequestCtx{}

	ctx.Init(&fasthttp.Request{}, &net.UnixAddr{Name: "@", Net: "unix"}, nil)
	ctx.Request.Header.Set("X-Original-URL", "https://example.com/")
	ctx.Request.Header.Set(fasthttp.HeaderXForwardedFor, "1.1.1.1, 203.0.113.9")

	assert.Equal(t, "1.1.1.1", TrustedProxiesRemoteIP(ctx, config).String())

	config.WalkXForwardedFor = true

	assert.Equal(t, "203.0.113.9", TrustedProxiesRemoteIP(ctx, config).String())

	var called bool

	NewTrustedProxies(config)(func(ctx *fasthttp.RequestCtx) {
		called = true

		assert.Equal(t, "https://example.com/", string(ctx.Request.Header.Peek("X-Original-URL")))
		assert.Equal(t, "203.0.113.9", RequestCtxRemoteIP(ctx).String())
	})(ctx)

	assert.True(t, called)
}

func TestTrustedProxiesShouldNotTrustUnknownPeer(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}

	ctx.Request.Header.Set("X-Original-URL", "https://example.com/")

	var called bool

	NewTrustedProxies(schema.ServerHeadersTrustedProxies{Enable: true})(func(ctx *fasthttp.RequestCtx) {
		called = true

		assert.Empty(t, ctx.Request.Header.Peek("X-Original-URL"))
	})(ctx)

	assert.True(t, called)
}

func TestTrustedProxiesShouldTrustUnixSocketListener(t *testing.T) {
	dir, err := os.MkdirTemp("", "authelia")
	require.NoError(t, err)

	defer os.RemoveAll(dir)

	listener, err := net.Listen("unix", filepath.Join(dir, "s.sock"))
	require.NoError(t, err)

	type result struct {
		url, ip string
	}

	results := make(chan result, 1)

	config := schema.ServerHeadersTrustedProxies{Enable: true, WalkXForwardedFor: true}

	server := &fasthttp.Server{Handler: NewTrustedProxies(config)(func(ctx *fasthttp.RequestCtx) {
		results <- result{string(ctx.Request.Header.Peek("X-Original-URL")), RequestCtxRemoteIP(ctx).String()}
	})}

	go func() {
		_ = server.Serve(listener)
	}()

	defer func() {
		_ = server.Shutdown()
	}()

	conn, err := net.Dial("unix", listener.Addr().String())
	require.NoError(t, err)

	defer conn.Close()

	_, err = conn.Write([]byte("GET / HTTP/1.1\r\nHost: example.com\r\nX-Original-URL: https://example.com/\r\nX-Forwarded-For: 1.1.1.1, 203.0.113.9\r\nConnection: close\r\n\r\n"))
	require.NoError(t, err)

	select {
	case actual := <-results:
		assert.Equal(t, result{"https://example.com/", "203.0.113.9"}, actual)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the request")
	}
}

func TestIsTrustedPeer(t *testing.T) {
	_, network4, err := net.ParseCIDR("10.0.0.0/8")
	require.NoError(t, err)

	_, network6, err := net.ParseCIDR("2001:db8::/32")
	require.NoError(t, err)

	networks := []*net.IPNet{network4, network6}

	testCases := []struct {
		name     string
		addr     net.Addr
		networks []*net.IPNet
		expected bool
	}{
		{"ShouldTrustTCPPeerInNetwork", &net.TCPAddr{IP: net.ParseIP("10.0.0.1"), Port: 1234}, networks, true},
		{"ShouldTrustTCPPeerInIPv6Network", &net.TCPAddr{IP: net.ParseIP("2001:db8::1"), Port: 1234}, networks, true},
		{"ShouldTrustTCPPeerIPv4MappedIPv6InNetwork", &net.TCPAddr{IP: net.ParseIP("::ffff:10.0.0.1"), Port: 1234}, networks, true},
		{"ShouldNotTrustTCPPeerNotInNetwork", &net.TCPAddr{IP: net.ParseIP("192.0.2.1"), Port: 1234}, networks, false},
		{"ShouldNotTrustTCPPeerNotInIPv6Network", &net.TCPAddr{IP: net.ParseIP("2001:db9::1"), Port: 1234}, networks, false},
		{"ShouldNotTrustTCPPeerWithoutNetworks", &net.TCPAddr{IP: net.ParseIP("10.0.0.1"), Port: 1234}, nil, false},
		{"ShouldNotTrustTCPPeerLoopbackNotInNetwork", &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 1234}, networks, false},
		{"ShouldNotTrustNilAddr", nil, networks, false},
		{"ShouldTrustUnixSocketPeer", &net.UnixAddr{Name: "/var/run/authelia.sock", Net: "unix"}, networks, true},
		{"ShouldTrustUnixSocketPeerWithoutNetworks", &net.UnixAddr{Name: "/var/run/authelia.sock", Net: "unix"}, nil, true},
		{"ShouldTrustUnixSocketPeerUnnamed", &net.UnixAddr{Name: "@", Net: "unix"}, nil, true},
		{"ShouldTrustUnixSocketPeerUnixPacket", &net.UnixAddr{Name: "/var/run/authelia.sock", Net: "unixpacket"}, nil, true},
		{"ShouldNotTrustUDPPeerInNetwork", &net.UDPAddr{IP: net.ParseIP("10.0.0.1"), Port: 1234}, networks, false},
		{"ShouldNotTrustUDPPeerNotInNetwork", &net.UDPAddr{IP: net.ParseIP("192.0.2.1"), Port: 1234}, networks, false},
		{"ShouldNotTrustUDPPeerWithoutNetworks", &net.UDPAddr{IP: net.ParseIP("192.0.2.1"), Port: 1234}, nil, false},
		{"ShouldNotTrustUnknownAddrType", &testAddr{network: "custom", address: "10.0.0.1:1234"}, networks, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}

			ctx.Init(&fasthttp.Request{}, tc.addr, nil)

			assert.Equal(t, tc.expected, isTrustedPeer(ctx, tc.networks))
		})
	}
}

type testAddr struct {
	network, address string
}

func (a *testAddr) Network() string { return a.network }
func (a *testAddr) String() string  { return a.address }

func TestNewTrustedProxiesAuthz(t *testing.T) {
	_, network, err := net.ParseCIDR("10.0.0.0/8")
	require.NoError(t, err)

	const (
		trusted   = "10.0.0.1"
		untrusted = "192.0.2.1"
		uri       = "/api/authz/x?authelia_url=https://auth.example.com/&rd=https://auth.example.com/&other=abc"
	)

	testCases := []struct {
		name              string
		implementation    string
		remote            string
		expectAutheliaURL bool
		expectRD          bool
	}{
		{"ShouldRemoveAutheliaURLForwardAuth", schema.AuthzImplementationForwardAuth, untrusted, false, true},
		{"ShouldRemoveAutheliaURLAuthRequest", schema.AuthzImplementationAuthRequest, untrusted, false, true},
		{"ShouldRemoveRDLegacy", schema.AuthzImplementationLegacy, untrusted, true, false},
		{"ShouldRemoveRDDefault", "", untrusted, true, false},
		{"ShouldNotRemoveForwardAuthTrusted", schema.AuthzImplementationForwardAuth, trusted, true, true},
		{"ShouldNotRemoveAuthRequestTrusted", schema.AuthzImplementationAuthRequest, trusted, true, true},
		{"ShouldNotRemoveLegacyTrusted", schema.AuthzImplementationLegacy, trusted, true, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}

			ctx.Init(&fasthttp.Request{}, &net.TCPAddr{IP: net.ParseIP(tc.remote), Port: 1234}, nil)
			ctx.Request.SetRequestURI(uri)

			middleware := NewTrustedProxiesAuthz(schema.ServerHeadersTrustedProxies{Enable: true, Networks: []*net.IPNet{network}}, tc.implementation)
			require.NotNil(t, middleware)

			var called bool

			middleware(func(ctx *fasthttp.RequestCtx) {
				called = true

				assert.Equal(t, tc.expectAutheliaURL, ctx.QueryArgs().Has(queryArgAutheliaURL))
				assert.Equal(t, tc.expectRD, ctx.QueryArgs().Has(queryArgRedirect))
				assert.Equal(t, "abc", string(ctx.QueryArgs().Peek("other")))
				assert.Equal(t, uri, string(ctx.RequestURI()))
			})(ctx)

			assert.True(t, called)
		})
	}

	assert.Nil(t, NewTrustedProxiesAuthz(schema.ServerHeadersTrustedProxies{Enable: true}, schema.AuthzImplementationExtAuthz))
	assert.Nil(t, NewTrustedProxiesAuthz(schema.ServerHeadersTrustedProxies{}, schema.AuthzImplementationForwardAuth))
}

func TestNewTrustedProxiesCertificateHeaders(t *testing.T) {
	_, network, err := net.ParseCIDR("10.0.0.0/8")
	require.NoError(t, err)

	const (
		trusted   = "10.0.0.1"
		untrusted = "192.0.2.1"
	)

	all := schema.MTLSHeaders()

	rawAll := func(mixed bool) string {
		var b strings.Builder

		b.WriteString("GET / HTTP/1.1\r\nHost: example.com\r\nX-Unrelated: keep\r\n")

		for _, name := range all {
			if mixed {
				name = mixedCase(name)
			}

			b.WriteString(name + ": value-" + name + "\r\n")
		}

		b.WriteString("\r\n")

		return b.String()
	}

	implementations := make([]string, 0, len(schema.MTLSImplementations))

	for name := range schema.MTLSImplementations {
		implementations = append(implementations, name)
	}

	slices.Sort(implementations)

	type testCase struct {
		name   string
		remote string
		raw    string
		config schema.ServerHeadersTrustedProxies
		keep   []string
		kept   []string
	}

	enabled := schema.ServerHeadersTrustedProxies{Enable: true, Networks: []*net.IPNet{network}}

	testCases := make([]testCase, 0, 11+3*len(implementations))

	testCases = append(testCases, []testCase{
		{"ShouldRemoveAllFromTrustedEnabledWhenNothingKept", trusted, rawAll(false), enabled, nil, nil},
		{"ShouldRemoveAllFromUntrustedEnabledWhenNothingKept", untrusted, rawAll(true), enabled, nil, nil},
		{"ShouldRemoveAllFromTrustedDisabledWhenNothingKept", trusted, rawAll(false), schema.ServerHeadersTrustedProxies{}, nil, nil},
		{"ShouldRemoveAllFromUntrustedDisabledWhenNothingKept", untrusted, rawAll(true), schema.ServerHeadersTrustedProxies{}, nil, nil},
		{"ShouldRemoveAllFromEnabledWithoutNetworks", trusted, rawAll(true), schema.ServerHeadersTrustedProxies{Enable: true}, []string{"Client-Cert"}, nil},
		{
			"ShouldRemoveTrailerFromUntrusted", untrusted,
			"POST / HTTP/1.1\r\nHost: example.com\r\nTransfer-Encoding: chunked\r\n\r\n1\r\na\r\n0\r\nClient-Cert: forged\r\nSSL-Client-Cert: forged\r\n\r\n",
			enabled, []string{"Client-Cert"}, nil,
		},
		{
			"ShouldRemoveTrailerFromTrusted", trusted,
			"POST / HTTP/1.1\r\nHost: example.com\r\nTransfer-Encoding: chunked\r\n\r\n1\r\na\r\n0\r\nClient-Cert: forged\r\nSSL-Client-Cert: forged\r\n\r\n",
			enabled, []string{"Client-Cert"}, nil,
		},
		{
			"ShouldRemoveHeaderAndTrailerFromTrusted", trusted,
			"POST / HTTP/1.1\r\nHost: example.com\r\nClient-Cert: ok\r\nTransfer-Encoding: chunked\r\n\r\n1\r\na\r\n0\r\nClient-Cert: forged\r\n\r\n",
			enabled, []string{"Client-Cert"}, nil,
		},
		{
			"ShouldRemoveMixedCaseTrailerFromTrusted", trusted,
			"POST / HTTP/1.1\r\nHost: example.com\r\nTransfer-Encoding: chunked\r\n\r\n1\r\na\r\n0\r\ncLiEnT-cErT: forged\r\nX-Other-Trailer: keep\r\n\r\n",
			enabled, []string{"Client-Cert"}, nil,
		},
		{
			"ShouldRemoveTrailerWhenDisabled", trusted,
			"POST / HTTP/1.1\r\nHost: example.com\r\nTransfer-Encoding: chunked\r\n\r\n1\r\na\r\n0\r\nClient-Cert: forged\r\nX-Other-Trailer: keep\r\n\r\n",
			schema.ServerHeadersTrustedProxies{}, []string{"Client-Cert"}, nil,
		},
		{
			"ShouldKeepTwoLinesFromTrusted", trusted,
			"GET / HTTP/1.1\r\nHost: example.com\r\nClient-Cert: :YQ==:\r\nClient-Cert: :Yg==:\r\n\r\n",
			enabled, []string{"Client-Cert"}, []string{"Client-Cert"},
		},
	}...)

	for _, name := range implementations {
		impl := schema.MTLSImplementations[name]

		keep := []string{impl.Leaf}
		if impl.Chain != "" {
			keep = append(keep, impl.Chain)
		}

		testCases = append(testCases,
			testCase{"ShouldKeepOnlyImplementationHeadersFromTrusted/" + name, trusted, rawAll(false), enabled, keep, keep},
			testCase{"ShouldRemoveAllFromUntrusted/" + name, untrusted, rawAll(true), enabled, keep, nil},
			testCase{"ShouldRemoveAllWhenDisabled/" + name, trusted, rawAll(true), schema.ServerHeadersTrustedProxies{}, keep, nil},
		)
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}

			ctx.Init(&fasthttp.Request{}, &net.TCPAddr{IP: net.ParseIP(tc.remote), Port: 1234}, nil)

			require.NoError(t, ctx.Request.Read(bufio.NewReader(strings.NewReader(tc.raw))))

			var called bool

			NewTrustedProxies(tc.config, tc.keep...)(func(ctx *fasthttp.RequestCtx) {
				called = true

				for _, header := range all {
					values := ctx.Request.Header.PeekAll(header)

					if slices.Contains(tc.kept, header) {
						assert.NotEmpty(t, values, header)

						if strings.Contains(tc.raw, "value-"+header) {
							assert.Equal(t, "value-"+header, string(values[0]))
						}

						continue
					}

					assert.Empty(t, values, header)
				}

				for _, header := range all {
					assert.Empty(t, ctx.Request.Header.PeekAllTrailer(header), header)
				}

				if strings.Contains(tc.raw, "X-Other-Trailer") {
					assert.Equal(t, "keep", string(ctx.Request.Header.PeekTrailer("X-Other-Trailer")))
				}
			})(ctx)

			assert.True(t, called)

			if strings.Contains(tc.raw, "X-Unrelated") {
				assert.Equal(t, "keep", string(ctx.Request.Header.Peek("X-Unrelated")))
			}

			if strings.Contains(tc.name, "TwoLines") {
				assert.Len(t, ctx.Request.Header.PeekAll("Client-Cert"), 2)
			}
		})
	}
}

func TestNewTrustedProxiesCertificateHeadersShouldKeepForUnixSocketPeer(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}

	ctx.Init(&fasthttp.Request{}, &net.UnixAddr{Name: "s.sock", Net: "unix"}, nil)
	ctx.Request.Header.Add("Client-Cert", ":YQ==:")
	ctx.Request.Header.Add("SSL-Client-Cert", "forged")

	var called bool

	NewTrustedProxies(schema.ServerHeadersTrustedProxies{Enable: true}, "Client-Cert")(func(ctx *fasthttp.RequestCtx) {
		called = true

		assert.Equal(t, ":YQ==:", string(ctx.Request.Header.Peek("Client-Cert")))
		assert.Empty(t, ctx.Request.Header.Peek("SSL-Client-Cert"))
	})(ctx)

	assert.True(t, called)
}

func mixedCase(s string) string {
	var b strings.Builder

	for i, r := range s {
		if i%2 == 0 {
			b.WriteString(strings.ToLower(string(r)))
		} else {
			b.WriteString(strings.ToUpper(string(r)))
		}
	}

	return b.String()
}
