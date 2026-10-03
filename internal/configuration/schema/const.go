// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package schema

import (
	"errors"
	"regexp"
	"slices"
	"time"

	"github.com/valyala/fasthttp"
)

// Provider names, used by the startup checks and the verbose health check endpoint.
const (
	ProviderNameNTP              = "ntp"
	ProviderNameStorage          = "storage"
	ProviderNameUser             = "user"
	ProviderNameCache            = "cache"
	ProviderNameNotification     = "notification"
	ProviderNameExpressions      = "expressions"
	ProviderNameDuo              = "duo"
	ProviderNameWebAuthnMetaData = "webauthn-metadata"
)

const (
	// SessionStorageInternal stores sessions in the storage backend.
	SessionStorageInternal = "internal"

	// SessionStorageCache stores sessions in the cache backend.
	SessionStorageCache = "cache"
)

const (
	// ClearSiteDataCache is the Clear-Site-Data type which clears the cached responses of the origin.
	ClearSiteDataCache = "cache"

	// ClearSiteDataCookies is the Clear-Site-Data type which clears the cookies of the entire registrable domain.
	ClearSiteDataCookies = "cookies"

	// ClearSiteDataStorage is the Clear-Site-Data type which clears the storage of the origin such as the local storage.
	ClearSiteDataStorage = "storage"
)

// PasswordMaxLength is the maximum length in bytes of a password which is accepted by any endpoint. The standard
// password policy option 'max_length' must not exceed this value.
const PasswordMaxLength = 256

// DefinitionURIParserDefault is the name of the URI parser definition which always exists and is used by any authz
// endpoint which doesn't configure a URI parser.
const DefinitionURIParserDefault = "default"

// ProviderNames are every provider which can be probed by name.
var ProviderNames = []string{
	ProviderNameStorage, ProviderNameCache, ProviderNameUser, ProviderNameNotification,
	ProviderNameNTP, ProviderNameExpressions, ProviderNameDuo, ProviderNameWebAuthnMetaData,
}

const (
	argon2   = "argon2"
	argon2id = "argon2id"
)

// Lower case hash algorithm name strings.
const (
	SHA1Lower   = "sha1"
	SHA224Lower = "sha224"
	SHA256Lower = "sha256"
	SHA384Lower = "sha384"
	SHA512Lower = "sha512"
)

const (
	// TLSVersion13 is the textual representation of TLS 1.3.
	TLSVersion13 = "TLS1.3"

	// TLSVersion12 is the textual representation of TLS 1.2.
	TLSVersion12 = "TLS1.2"

	// TLSVersion11 is the textual representation of TLS 1.1.
	TLSVersion11 = "TLS1.1"

	// TLSVersion10 is the textual representation of TLS 1.0.
	TLSVersion10 = "TLS1.0"

	// SSLVersion30 is the textual representation of SSL 3.0.
	SSLVersion30 = "SSL3.0"

	// Version13 is the textual representation of version 1.3.
	Version13 = "1.3"

	// Version12 is the textual representation of version 1.2.
	Version12 = "1.2"

	// Version11 is the textual representation of version 1.1.
	Version11 = "1.1"

	// Version10 is the textual representation of version 1.0.
	Version10 = "1.0"
)

// HTTP request methods defined by RFC4918 (WebDAV).
const (
	MethodCopy      = "COPY"
	MethodLock      = "LOCK"
	MethodMkCol     = "MKCOL"
	MethodMove      = "MOVE"
	MethodPropFind  = "PROPFIND"
	MethodPropPatch = "PROPPATCH"
	MethodUnlock    = "UNLOCK"
)

// HTTP request methods registered in the IANA HTTP Method Registry not otherwise defined by RFC7231 or RFC4918.
const (
	MethodACL               = "ACL"
	MethodBaselineControl   = "BASELINE-CONTROL"
	MethodBind              = "BIND"
	MethodCheckIn           = "CHECKIN"
	MethodCheckOut          = "CHECKOUT"
	MethodLabel             = "LABEL"
	MethodLink              = "LINK"
	MethodMerge             = "MERGE"
	MethodMkActivity        = "MKACTIVITY"
	MethodMkCalendar        = "MKCALENDAR"
	MethodMkRedirectRef     = "MKREDIRECTREF"
	MethodMkWorkspace       = "MKWORKSPACE"
	MethodOrderPatch        = "ORDERPATCH"
	MethodPri               = "PRI"
	MethodQuery             = "QUERY"
	MethodRebind            = "REBIND"
	MethodReport            = "REPORT"
	MethodSearch            = "SEARCH"
	MethodUnbind            = "UNBIND"
	MethodUnCheckOut        = "UNCHECKOUT"
	MethodUnlink            = "UNLINK"
	MethodUpdate            = "UPDATE"
	MethodUpdateRedirectRef = "UPDATEREDIRECTREF"
	MethodVersionControl    = "VERSION-CONTROL"
)

var (
	// HTTPMethodsRFC7231 is the list of HTTP request methods defined by RFC7231 and RFC5789.
	HTTPMethodsRFC7231 = []string{fasthttp.MethodGet, fasthttp.MethodHead, fasthttp.MethodPost, fasthttp.MethodPut, fasthttp.MethodPatch, fasthttp.MethodDelete, fasthttp.MethodTrace, fasthttp.MethodConnect, fasthttp.MethodOptions}

	// HTTPMethodsRFC4918 is the list of HTTP request methods defined by RFC4918 (WebDAV).
	HTTPMethodsRFC4918 = []string{MethodCopy, MethodLock, MethodMkCol, MethodMove, MethodPropFind, MethodPropPatch, MethodUnlock}

	// HTTPMethodsIANA is the list of HTTP request methods registered in the IANA HTTP Method Registry not otherwise
	// defined by RFC7231 or RFC4918.
	HTTPMethodsIANA = []string{MethodACL, MethodBaselineControl, MethodBind, MethodCheckIn, MethodCheckOut, MethodLabel, MethodLink, MethodMerge, MethodMkActivity, MethodMkCalendar, MethodMkRedirectRef, MethodMkWorkspace, MethodOrderPatch, MethodPri, MethodQuery, MethodRebind, MethodReport, MethodSearch, MethodUnbind, MethodUnCheckOut, MethodUnlink, MethodUpdate, MethodUpdateRedirectRef, MethodVersionControl}

	// HTTPMethods is the list of all HTTP request methods supported by Authelia.
	HTTPMethods = slices.Concat(HTTPMethodsRFC7231, HTTPMethodsRFC4918, HTTPMethodsIANA)
)

// ErrTLSVersionNotSupported returned when an unknown TLS version supplied.
var ErrTLSVersionNotSupported = errors.New("supplied tls version isn't supported")

const (
	// ProfileRefreshAlways represents a value for refresh_interval that's the same as 0ms.
	ProfileRefreshAlways = "always"

	// ProfileRefreshDisabled represents a Value for refresh_interval that disables the check entirely.
	ProfileRefreshDisabled = "disable"

	// RefreshIntervalDefault represents the default value of refresh_interval.
	RefreshIntervalDefault = time.Minute * 5
)

const (
	// HeaderRemoteUser is the header which by default communicates the username of the authenticated user.
	HeaderRemoteUser = "Remote-User"

	// HeaderRemoteGroups is the header which by default communicates the groups of the authenticated user.
	HeaderRemoteGroups = "Remote-Groups"

	// HeaderRemoteName is the header which by default communicates the display name of the authenticated user.
	HeaderRemoteName = "Remote-Name"

	// HeaderRemoteEmail is the header which by default communicates the email of the authenticated user.
	HeaderRemoteEmail = "Remote-Email"
)

const (
	// LDAPImplementationCustom is the string for the custom LDAP implementation.
	LDAPImplementationCustom = "custom"

	// LDAPImplementationActiveDirectory is the string for the Active Directory LDAP implementation.
	LDAPImplementationActiveDirectory = "activedirectory"

	// LDAPImplementationRFC2307bis is the string for the RFC2307bis LDAP implementation.
	LDAPImplementationRFC2307bis = "rfc2307bis"

	// LDAPImplementationFreeIPA is the string for the FreeIPA LDAP implementation.
	LDAPImplementationFreeIPA = "freeipa"

	// LDAPImplementationLLDAP is the string for the lldap LDAP implementation.
	LDAPImplementationLLDAP = "lldap"

	// LDAPImplementationGLAuth is the string for the GLAuth LDAP implementation.
	LDAPImplementationGLAuth = "glauth"

	// FileImplementation is the string for the file authentication backend implementation.
	FileImplementation = "file"
)

const (
	// LDAPGroupSearchModeFilter is the string for the filter group search mode.
	LDAPGroupSearchModeFilter = "filter"

	// LDAPGroupSearchModeMemberOf is the string for the memberOf group search mode.
	LDAPGroupSearchModeMemberOf = "memberof"
)

// TOTP Algorithm.
const (
	TOTPAlgorithmSHA1   = "SHA1"
	TOTPAlgorithmSHA256 = "SHA256"
	TOTPAlgorithmSHA512 = "SHA512"
)

const (
	// RememberMeDisabled represents the duration for a disabled remember me session configuration.
	RememberMeDisabled = time.Second * -1
)

var (
	// TOTPPossibleAlgorithms is a list of valid TOTP Algorithms.
	TOTPPossibleAlgorithms = []string{TOTPAlgorithmSHA1, TOTPAlgorithmSHA256, TOTPAlgorithmSHA512}
)

const (
	// TOTPSecretSizeDefault is the default secret size.
	TOTPSecretSizeDefault = 32

	// TOTPSecretSizeMinimum is the minimum secret size.
	TOTPSecretSizeMinimum = 20
)

var (
	// regexpHasScheme checks if a string has a scheme. Valid characters for schemes include alphanumeric, hyphen,
	// period, and plus characters.
	regexpHasScheme = regexp.MustCompile(`^[-+.a-zA-Z\d]*(://|:$)`)

	regexpIsUmask = regexp.MustCompile(`^[0-7]{3,4}$`)
)

const (
	policyTwoFactor = "two_factor"
)

const (
	addressQueryParamUmask = "umask"
	addressQueryParamPath  = "path"
)

const (
	blockCERTIFICATE = "CERTIFICATE"
)

// Authorization Schemes.
const (
	SchemeBasic  = "basic"
	SchemeBearer = "bearer"
	SchemeDPoP   = "dpop"
)

// Mutual TLS values.
const (
	MTLSImplementationRFC9440 = "rfc9440"
	MTLSImplementationNGINX   = "nginx"
	MTLSImplementationEnvoy   = "envoy"
	MTLSImplementationCaddy   = "caddy"
	MTLSImplementationTraefik = "traefik"
	MTLSImplementationHAProxy = "haproxy"
)

// Server TLS client authentication values.
const (
	ServerTLSClientAuthenticationRequire       = "require"
	ServerTLSClientAuthenticationVerifyIfGiven = "verify_if_given"
	ServerTLSClientAuthenticationRequest       = "request"
)

// Authz values.
const (
	AuthzEndpointNameLegacy      = "legacy"
	AuthzEndpointNameAuthRequest = "auth-request"
	AuthzEndpointNameExtAuthz    = "ext-authz"
	AuthzEndpointNameForwardAuth = "forward-auth"

	AuthzImplementationLegacy      = "Legacy"
	AuthzImplementationAuthRequest = "AuthRequest"
	AuthzImplementationExtAuthz    = "ExtAuthz"
	AuthzImplementationForwardAuth = "ForwardAuth"

	AuthzStrategyHeaderCookieSession                 = "CookieSession"
	AuthzStrategyHeaderAuthorization                 = "HeaderAuthorization"
	AuthzStrategyHeaderProxyAuthorization            = "HeaderProxyAuthorization"
	AuthzStrategyHeaderAuthRequestProxyAuthorization = "HeaderAuthRequestProxyAuthorization"
	AuthzStrategyHeaderLegacy                        = "HeaderLegacy"
)

const (
	ldapGroupSearchModeFilter = "filter"
)

const (
	ldapAttrDistinguishedName = "distinguishedName"
	ldapAttrMail              = "mail"
	ldapAttrUserID            = "uid"
	ldapAttrSAMAccountName    = "sAMAccountName"
	ldapAttrDisplayName       = "displayName"
	ldapAttrSurname           = "sn"
	ldapAttrGivenName         = "givenName"
	ldapAttrMiddleName        = "middleName"
	ldapAttrDescription       = "description"
	ldapAttrCommonName        = "cn"
	ldapAttrMemberOf          = "memberOf"
	ldapAttrGroupMember       = "member"
)

// Address Schemes.
const (
	AddressSchemeTCP            = "tcp"
	AddressSchemeTCP4           = "tcp4"
	AddressSchemeTCP6           = "tcp6"
	AddressSchemeUDP            = "udp"
	AddressSchemeUDP4           = "udp4"
	AddressSchemeUDP6           = "udp6"
	AddressSchemeUnix           = "unix"
	AddressSchemeLDAP           = "ldap"
	AddressSchemeLDAPS          = "ldaps"
	AddressSchemeLDAPI          = "ldapi"
	AddressSchemeSMTP           = "smtp"
	AddressSchemeSUBMISSION     = "submission"
	AddressSchemeSUBMISSIONS    = "submissions"
	AddressSchemeFileDescriptor = "fd"
)

// Elevated Session reauthentication modes.
const (
	ElevatedSessionReauthenticationDisabled     = "disabled"
	ElevatedSessionReauthenticationPassword     = "password"
	ElevatedSessionReauthenticationSecondFactor = "second_factor"
	ElevatedSessionReauthenticationAny          = "any"
)

const (
	// WebhookQueryParameterAccessToken is the query parameter added to a webhook destination address to carry the
	// token when it is not sent in the Authorization header.
	WebhookQueryParameterAccessToken = "access_token"

	// WebhookAuthenticationMethodHeader presents the token of a webhook destination in the Authorization header.
	WebhookAuthenticationMethodHeader = "header"

	// WebhookAuthenticationMethodQuery presents the token of a webhook destination in the access_token query
	// parameter of its address.
	WebhookAuthenticationMethodQuery = "query"

	// DefaultWebhookAuthenticationScheme is the default authorization scheme for a webhook destination.
	DefaultWebhookAuthenticationScheme = "Bearer"
)
