// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"errors"
	"net"
	"time"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

const (
	testDomain               = "example.com"
	testExpiration           = time.Second * 40
	testRememberMe           = time.Hour * 24
	testAnonymousExpiration  = time.Second * 20
	testName                 = "my_session"
	testNameAuthz            = "__Secure-my_session_authz"
	testNameSession          = "__Host-Http-my_session"
	testNameCSRF             = "__Host-my_session_csrf"
	testNameUserAgentBinding = "__Host-Http-my_session_ua"
	testUsername             = "john"
	testSecret               = "a-secret-value"
	testHMACKey              = "an-hmac-key"
	testHMACKeyAuthz         = "an-authz-hmac-key"
	testHMACKeyCSRF          = "a-csrf-hmac-key"
)

var errTestFailure = errors.New("bad stuff")

var (
	testRemoteIP      = net.ParseIP("192.0.2.1")
	testOtherRemoteIP = net.ParseIP("198.51.100.1")

	testAnchorHost    = &schema.SessionCookieAnchorRemoteIP{IPv4Mask: 32, IPv6Mask: 128}
	testAnchorNetwork = &schema.SessionCookieAnchorRemoteIP{IPv4Mask: 24, IPv6Mask: 64}
)
