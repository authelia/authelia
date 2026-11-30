// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"errors"
	"net"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

const (
	headerXAutheliaURL = "X-Authelia-URL"

	headerSecFetchMode = "Sec-Fetch-Mode"
	headerSecFetchDest = "Sec-Fetch-Dest"
	headerSecFetchSite = "Sec-Fetch-Site"

	headerXForwardedURI    = "X-Forwarded-URI"
	headerXOriginalURL     = "X-Original-URL"
	headerXOriginalMethod  = "X-Original-Method"
	headerXForwardedMethod = "X-Forwarded-Method"
	headerXCSRFToken       = "X-CSRF-Token" //nolint:gosec // This is a header name not a credential.

	headerPermissionsPolicy         = "Permissions-Policy"
	headerCrossOriginOpenerPolicy   = "Cross-Origin-Opener-Policy"
	headerCrossOriginEmbedderPolicy = "Cross-Origin-Embedder-Policy"
	headerCrossOriginResourcePolicy = "Cross-Origin-Resource-Policy"
	headerXDNSPrefetchControl       = "X-DNS-Prefetch-Control"
)

const (
	headerPrefixXForwarded = "x-forwarded-"
	headerPrefixXOriginal  = "x-original-"
	headerPrefixXReal      = "x-real-"
)

// Header value strings.
const (
	HeaderCacheControlNotStore = "no-store"
	HeaderPragmaNoCache        = "no-cache"
)

const (
	headerValueFalse           = "false"
	headerValueTrue            = "true"
	headerValueOff             = "off"
	headerValueMaxAge          = "100"
	headerValueVary            = "Accept-Encoding, Origin"
	headerValueVaryWildcard    = "Accept-Encoding"
	headerValueOriginWildcard  = "*"
	headerValueZero            = "0"
	headerValueCSPNone         = "default-src 'none'"
	headerValueCSPNoneFormPost = "default-src 'none'; script-src 'sha256-skflBqA90WuHvoczvimLdj49ExKdizFjX2Itd6xKZdU='"
	headerValueCSPSelf         = "default-src 'self'"

	headerValueNoSniff                 = "nosniff"
	headerValueStrictOriginCrossOrigin = "strict-origin-when-cross-origin"
	headerValueDENY                    = "DENY"
	headerValueSameOrigin              = "same-origin"
	headerValueNone                    = "none"
	headerValueCrossOrigin             = "cross-origin"
	headerValueSameSite                = "same-site"
	headerValueUnsafeNone              = "unsafe-none"
	headerValueRequireCORP             = "require-corp"
	headerValueNoCache                 = HeaderPragmaNoCache
	headerValueNoStore                 = HeaderCacheControlNotStore
	headerValuePermissionsPolicy       = "accelerometer=(), autoplay=(), camera=(), display-capture=(), geolocation=(), gyroscope=(), keyboard-map=(), magnetometer=(), microphone=(), midi=(), payment=(), picture-in-picture=(), screen-wake-lock=(), sync-xhr=(), xr-spatial-tracking=(), interest-cohort=()"
)

const (
	strProtoHTTP2 = "HTTP/2"
	strProtoHTTPS = "https"
	strProtoHTTP  = "http"
	strSlash      = "/"
	localhost     = "127.0.0.1"

	queryArgRedirect    = "rd"
	queryArgAutheliaURL = "authelia_url"
	queryArgToken       = "token"
)

const healthCheckEnv = `# Written by Authelia Process
X_AUTHELIA_HEALTHCHECK=1
X_AUTHELIA_HEALTHCHECK_SCHEME=%s
X_AUTHELIA_HEALTHCHECK_HOST=%s
X_AUTHELIA_HEALTHCHECK_PORT=%d
X_AUTHELIA_HEALTHCHECK_PATH=%s
`

// User value keys.
const (
	UserValueKeyBaseURL                           = "authelia.base_url"
	UserValueKeyOpenIDConnectResponseModeFormPost = "authelia.oidc.response_mode_form_post"
	UserValueKeyRawURI                            = "authelia.raw_uri"
	UserValueRateLimitExempt                      = "authelia.rate_limit_exempt"
	UserValueKeyAuthzEndpoint                     = "authelia.authz_endpoint"
)

// Startup check log messages and provider names.
const (
	LogMessageStartupCheckError      = "Error occurred running a startup check"
	LogMessageStartupCheckPerforming = "Performing Startup Check"

	ProviderNameNTP              = schema.ProviderNameNTP
	ProviderNameStorage          = schema.ProviderNameStorage
	ProviderNameCache            = schema.ProviderNameCache
	ProviderNameUser             = schema.ProviderNameUser
	ProviderNameNotification     = schema.ProviderNameNotification
	ProviderNameExpressions      = schema.ProviderNameExpressions
	ProviderNameDuo              = schema.ProviderNameDuo
	ProviderNameWebAuthnMetaData = schema.ProviderNameWebAuthnMetaData
)

// Request body limits in bytes.
const (
	RequestBodyLimitDefault int64 = 4194304
	RequestBodyLimitAPI     int64 = 65536
)

// Content Type strings.
const (
	ContentTypeApplicationJSON = "application/json; charset=utf-8"
	ContentTypeApplicationJWT  = "application/jwt; charset=utf-8"
)

const (
	headerSeparator = ", "

	contentTypeTextPlain                 = "text/plain; charset=utf-8"
	contentTypeTextHTML                  = "text/html; charset=utf-8"
	contentTypeApplicationJSON           = ContentTypeApplicationJSON
	contentTypeApplicationYAML           = "application/yaml; charset=utf-8"
	contentTypeApplicationFormURLEncoded = "application/x-www-form-urlencoded"
)

// bodyOpenIDConnectRateLimitExceeded is the JSON body returned by HandlerRateLimitOpenIDConnect. OAuth 2.0 has no
// canonical rate-limit error code; temporarily_unavailable is borrowed from RFC 6749 §4.1.2.1 because its
// "try again later" semantics align with rate limiting and clients tend to treat it as a retryable condition.
const (
	bodyOpenIDConnectRateLimitExceeded = `{"error":"temporarily_unavailable","error_description":"Too many requests. The endpoint is temporarily unavailable. Try again later."}`
)

const (
	headerValueXRequestedWithXHR = "XMLHttpRequest"

	headerValueSecFetchModeNavigate = "navigate"
	headerValueSecFetchDestDocument = "document"
)

const okMessage = `{"status":"OK"}`

var (
	messageOperationFailed                      = ErrorMessageOperationFailed
	messageIdentityVerificationTokenAlreadyUsed = ErrorMessageIdentityTokenUsed
	messageIdentityVerificationTokenHasExpired  = ErrorMessageIdentityTokenExpired
	messageIdentityVerificationTokenNotValidYet = ErrorMessageIdentityTokenNotYetValid
	messageIdentityVerificationTokenSig         = ErrorMessageIdentityTokenInvalidSignature
)

var errPasswordPolicyNoMet = errors.New("the supplied password does not met the security policy")

var ipv6TranslationPrefix = &net.IPNet{IP: net.ParseIP("64:ff9b::"), Mask: net.CIDRMask(96, net.IPv6len*8)}
