// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"errors"
	"time"
)

// ErrRepositoryGet is returned when the Repository fails to retrieve a session, as distinct from a session which is
// absent or which can't be opened.
var ErrRepositoryGet = errors.New("error occurred getting session from backend")

// ErrSessionSuperseded is returned by a Repository which discarded a save because the session was moved to another
// identifier or destroyed after it was retrieved, such as when a request which loaded the session before it was
// regenerated or logged out completes afterwards.
var ErrSessionSuperseded = errors.New("session has been superseded by another session identifier or destroyed")

// ErrNotPermittedOnAuthzEndpointRequest is returned when the session of a request to an authorization endpoint is
// saved, regenerated, or destroyed through the Strategy, as those endpoints only honor the authorization cookie.
var ErrNotPermittedOnAuthzEndpointRequest = errors.New("the session cookie is not honored on authorization endpoints")

// ErrNotPermittedOnPortalRequest is returned when the session of a request which isn't to an authorization endpoint
// is destroyed through the AuthzStrategy, as only those endpoints honor the authorization cookie.
var ErrNotPermittedOnPortalRequest = errors.New("the authorization cookie is only honored on authorization endpoints")

var (
	// ErrCSRFTokenNoSession is returned when the request has no established session, and therefore has no CSRF token.
	ErrCSRFTokenNoSession = errors.New("the request has no established session")

	// ErrCSRFTokenInvalid is returned when the CSRF token doesn't match the CSRF token of the established session.
	ErrCSRFTokenInvalid = errors.New("the CSRF token is invalid")
)

const (
	sessionIDLength = 32

	hkdfKeyInfoCodec = "authelia:kdf:session:codec:encryption_key:v1"

	cookieDeletionOffset = time.Hour * 24

	sessionCookieLifetimeMinimum = time.Hour * 24 * 30

	issuerPrefixAuthz   = "authz:"
	cacheKeyPrefixAuthz = "authz:"

	authzIndexPublicIDLength = 36

	authzIndexMoved           = "moved"
	authzIndexMovedExpiration = time.Minute

	sessionTouchDivisor = 10

	csrfSecretEstablishAttempts = 3

	destroyByUsernamePasses = 5
)

const (
	// CookieNameSuffixAuthz is appended to the session cookie name to derive the name of the authz cookie, which is the
	// only cookie the authorization endpoints honor.
	CookieNameSuffixAuthz = "_authz"

	cookieValuePrefixAuthz = "authelia:session:authz:v1:"

	// CookieNameSuffixCSRFToken is appended to the session cookie name to derive the name of the cookie which delivers the
	// CSRF token for the current session to the user agent, so that the token cookie of each session cookie domain is
	// distinctly named.
	CookieNameSuffixCSRFToken = "_csrf"

	// CookieNamePrefixHost is prepended to the name of the CSRF token cookie, which instructs the user agent to only
	// accept the cookie when it's secure, host only, and scoped to every path. This prevents another host such as a
	// sibling subdomain from setting a cookie which takes its place.
	CookieNamePrefixHost = "__Host-"

	// CookieNamePrefixHostHTTP is prepended to the name of the session cookie, which instructs the user agent to only
	// accept the cookie under the same conditions as CookieNamePrefixHost, and additionally only when it's HTTP only and
	// set by the server. This prevents a script from setting a cookie which takes its place.
	CookieNamePrefixHostHTTP = "__Host-Http-"

	// CookieNamePrefixSecure is prepended to the name of the authz cookie, which instructs the user agent to only accept
	// the cookie when it's secure. The authz cookie is scoped to the cookie domain so it can't be host only.
	CookieNamePrefixSecure = "__Secure-"

	cookieValuePrefixCSRFToken = "authelia:session:csrf-token:v1:"

	// CookieNameSuffixUserAgentBinding is appended to the session cookie name to derive the name of the user agent
	// binding cookie, which binds records such as the OpenID Connect 1.0 consent sessions a user agent creates to that
	// user agent.
	CookieNameSuffixUserAgentBinding = "_ua"

	cookieMaxAgeUserAgentBinding = 3600

	// CookieNameSuffixUserAgentState is appended to the session cookie name to derive the name of the user agent state
	// cookie, which the OpenID Connect Session Management 1.0 check session iframe reads to detect that the user signed
	// in or out.
	CookieNameSuffixUserAgentState = "_ua_state"

	cookieValuePrefixUserAgentState          = "authelia:session:user-agent-state:v1:"
	cookieValuePrefixUserAgentStateSignedOut = "authelia:session:user-agent-state:signed-out:v1:"
)

// The names of the HMAC keys the session codec requires, which are the names they are stored under.
const (
	HMACKeyNameSession      = "session"
	HMACKeyNameSessionAuthz = "session_authz"
	HMACKeyNameSessionCSRF  = "session_csrf"
)

var (
	expireUnlimited time.Time
)
