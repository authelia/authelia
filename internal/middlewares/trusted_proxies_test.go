// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/headers"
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
			"ShouldStripTrailerFromUntrusted",
			untrusted,
			"POST / HTTP/1.1\r\nHost: example.com\r\nTransfer-Encoding: chunked\r\n\r\n1\r\na\r\n0\r\nX-Original-URL: https://example.com/\r\n\r\n",
			"X-Original-URL",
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
		{
			"ShouldNotStripTrailerFromTrusted",
			trusted,
			"POST / HTTP/1.1\r\nHost: example.com\r\nTransfer-Encoding: chunked\r\n\r\n1\r\na\r\n0\r\nX-Original-URL: https://example.com/\r\n\r\n",
			"X-Original-URL",
			"https://example.com/",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := readTestRequest(t, tc.raw, tc.remote)

			var called bool

			NewTrustedProxies(schema.ServerHeadersTrustedProxies{Enable: true, Networks: []*net.IPNet{network}})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true

				_, err := io.ReadAll(r.Body)
				require.NoError(t, err)

				actual := r.Header.Get(tc.header)

				if strings.Contains(tc.name, "Trailer") {
					assert.Empty(t, actual)

					if tc.remote == trusted {
						actual = r.Trailer.Get(tc.header)
					}
				}

				assert.Equal(t, tc.expected, actual)
			})).ServeHTTP(NewResponse(), r)

			assert.True(t, called)
		})
	}
}

func TestNewTrustedProxiesShouldNotStripWhenDisabled(t *testing.T) {
	r := newTestRequest()
	r.RemoteAddr = "192.0.2.1:1234"
	r.Header.Set("X-Original-URL", "https://example.com/")

	NewTrustedProxies(schema.ServerHeadersTrustedProxies{})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "https://example.com/", r.Header.Get("X-Original-URL"))
	})).ServeHTTP(NewResponse(), r)
}

func TestNewTrustedProxiesShouldStripWhenEnabledWithoutNetworks(t *testing.T) {
	r := newTestRequest()
	r.RemoteAddr = "10.0.0.1:1234"
	r.Header.Set("X-Original-URL", "https://example.com/")

	var called bool

	NewTrustedProxies(schema.ServerHeadersTrustedProxies{Enable: true})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true

		assert.Empty(t, r.Header.Get("X-Original-URL"))
	})).ServeHTTP(NewResponse(), r)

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

			r := readTestRequest(t, raw+"\r\n", tc.remote)

			assert.Equal(t, tc.expected, TrustedProxiesRemoteIP(r, config).String())

			var called bool

			NewTrustedProxies(config)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true

				assert.Equal(t, tc.expected, RequestCtxRemoteIP(r).String())

				if tc.walk && tc.remote == trusted && tc.values != nil {
					assert.Equal(t, []string{tc.expected}, r.Header.Values(headers.XForwardedFor))
				}
			})).ServeHTTP(NewResponse(), r)

			assert.True(t, called)
		})
	}
}

func TestTrustedProxiesRemoteIPShouldUseHeaderWhenDisabled(t *testing.T) {
	r := newTestRequest()
	r.RemoteAddr = "192.0.2.1:1234"
	r.Header.Set(headers.XForwardedFor, "1.1.1.1, 203.0.113.9")

	assert.Equal(t, "1.1.1.1", TrustedProxiesRemoteIP(r, schema.ServerHeadersTrustedProxies{}).String())
}

func TestTrustedProxiesShouldTrustNonTCPPeer(t *testing.T) {
	config := schema.ServerHeadersTrustedProxies{Enable: true}

	r := newTestRequest()
	r.RemoteAddr = "@"
	r.Header.Set("X-Original-URL", "https://example.com/")
	r.Header.Set(headers.XForwardedFor, "1.1.1.1, 203.0.113.9")

	assert.Equal(t, "1.1.1.1", TrustedProxiesRemoteIP(r, config).String())

	config.WalkXForwardedFor = true

	assert.Equal(t, "203.0.113.9", TrustedProxiesRemoteIP(r, config).String())

	var called bool

	NewTrustedProxies(config)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true

		assert.Equal(t, "https://example.com/", r.Header.Get("X-Original-URL"))
		assert.Equal(t, "203.0.113.9", RequestCtxRemoteIP(r).String())
	})).ServeHTTP(NewResponse(), r)

	assert.True(t, called)
}

func TestTrustedProxiesShouldNotTrustUnknownPeer(t *testing.T) {
	r := newTestRequest()

	r.Header.Set("X-Original-URL", "https://example.com/")

	var called bool

	NewTrustedProxies(schema.ServerHeadersTrustedProxies{Enable: true})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true

		assert.Empty(t, r.Header.Get("X-Original-URL"))
	})).ServeHTTP(NewResponse(), r)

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

	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: NewTrustedProxies(config)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		results <- result{r.Header.Get("X-Original-URL"), RequestCtxRemoteIP(r).String()}
	}))}

	go func() {
		_ = server.Serve(listener)
	}()

	defer func() {
		_ = server.Close()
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
			assert.Equal(t, tc.expected, isTrustedAddr(tc.addr, tc.networks))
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
			r := readTestRequest(t, "GET "+uri+" HTTP/1.1\r\nHost: example.com\r\n\r\n", tc.remote)

			middleware := NewTrustedProxiesAuthz(schema.ServerHeadersTrustedProxies{Enable: true, Networks: []*net.IPNet{network}}, tc.implementation)
			require.NotNil(t, middleware)

			var called bool

			middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true

				assert.Equal(t, tc.expectAutheliaURL, r.URL.Query().Has(queryArgAutheliaURL))
				assert.Equal(t, tc.expectRD, r.URL.Query().Has(queryArgRedirect))
				assert.Equal(t, "abc", r.URL.Query().Get("other"))
				assert.Equal(t, uri, requestURI(r))
			})).ServeHTTP(NewResponse(), r)

			assert.True(t, called)
		})
	}

	assert.Nil(t, NewTrustedProxiesAuthz(schema.ServerHeadersTrustedProxies{Enable: true}, schema.AuthzImplementationExtAuthz))
	assert.Nil(t, NewTrustedProxiesAuthz(schema.ServerHeadersTrustedProxies{}, schema.AuthzImplementationForwardAuth))
}

func TestRequestRemoteAddr(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected net.Addr
	}{
		{"ShouldParseIPv4WithPort", "192.0.2.1:1234", &net.TCPAddr{IP: net.ParseIP("192.0.2.1"), Port: 1234}},
		{"ShouldParseIPv6WithPort", "[2001:db8::1]:1234", &net.TCPAddr{IP: net.ParseIP("2001:db8::1"), Port: 1234}},
		{"ShouldParseIPv4WithoutPort", "192.0.2.1", &net.TCPAddr{IP: net.ParseIP("192.0.2.1")}},
		{"ShouldParseIPv6WithoutPort", "2001:db8::1", &net.TCPAddr{IP: net.ParseIP("2001:db8::1")}},
		{"ShouldParseIPv6BracketsWithoutPort", "[2001:db8::1]", &net.TCPAddr{IP: net.ParseIP("2001:db8::1")}},
		{"ShouldParseIPv6WithZoneAndPort", "[fe80::1%eth0]:1234", &net.TCPAddr{IP: net.ParseIP("fe80::1"), Port: 1234}},
		{"ShouldParseIPv6WithZoneWithoutPort", "fe80::1%eth0", &net.TCPAddr{IP: net.ParseIP("fe80::1")}},
		{"ShouldParseIPv6BracketsWithZoneWithoutPort", "[fe80::1%eth0]", &net.TCPAddr{IP: net.ParseIP("fe80::1")}},
		{"ShouldParseUnixUnnamed", "", &net.UnixAddr{Name: "", Net: "unix"}},
		{"ShouldParseUnixAbstract", "@", &net.UnixAddr{Name: "@", Net: "unix"}},
		{"ShouldParseUnixPath", "/var/run/authelia.sock", &net.UnixAddr{Name: "/var/run/authelia.sock", Net: "unix"}},
		{"ShouldReturnZeroForInvalid", "invalid", &net.TCPAddr{IP: net.IPv4zero}},
		{"ShouldReturnZeroForHostname", "example.com:1234", &net.TCPAddr{IP: net.IPv4zero}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestRequest()
			r.RemoteAddr = tc.have

			assert.Equal(t, tc.expected, requestRemoteAddr(r))
		})
	}
}

func readTestRequest(t *testing.T, raw, remote string) *http.Request {
	r, err := http.ReadRequest(bufio.NewReader(strings.NewReader(raw)))
	require.NoError(t, err)

	r.RemoteAddr = net.JoinHostPort(remote, "1234")

	return r
}
