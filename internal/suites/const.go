// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"fmt"
	"os"
	"regexp"
	"time"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

// Domains used by the suites.
var (
	BaseDomain     = "example.com:8080"
	Example2DotCom = "example2.com:8080"
	Example3DotCom = "example3.com:8080"
)

// Hash algorithm name strings.
const (
	SHA1   = "SHA1"
	SHA256 = "SHA256"
	SHA512 = "SHA512"
)

// GetPathPrefix returns the prefix/url_base of the login portal.
func GetPathPrefix() string {
	return os.Getenv("PathPrefix")
}

// LoginBaseURLFmt the base URL of the login portal for specified baseDomain.
func LoginBaseURLFmt(baseDomain string) string {
	if baseDomain == "" {
		baseDomain = BaseDomain
	}

	return fmt.Sprintf("https://login.%s", baseDomain)
}

// LoginBaseURL the base URL of the login portal.
var LoginBaseURL = LoginBaseURLFmt(BaseDomain)

// SingleFactorBaseURLFmt the base URL of the singlefactor with custom domain.
func SingleFactorBaseURLFmt(baseDomain string) string {
	if baseDomain == "" {
		baseDomain = BaseDomain
	}

	return fmt.Sprintf("https://singlefactor.%s", baseDomain)
}

// SingleFactorBaseURL the base URL of the singlefactor domain.
var SingleFactorBaseURL = SingleFactorBaseURLFmt(BaseDomain)

// AdminBaseURL the base URL of the admin domain.
var AdminBaseURL = fmt.Sprintf("https://admin.%s", BaseDomain)

// MailBaseURL the base URL of the mail domain.
var MailBaseURL = fmt.Sprintf("https://mail.%s", BaseDomain)

// HomeBaseURL the base URL of the home domain.
var HomeBaseURL = fmt.Sprintf("https://home.%s", BaseDomain)

// PublicBaseURL the base URL of the public domain.
var PublicBaseURL = fmt.Sprintf("https://public.%s", BaseDomain)

// SecureBaseURL the base URL of the secure domain.
var SecureBaseURL = fmt.Sprintf("https://secure.%s", BaseDomain)

// DenyBaseURL the base URL of the dev domain.
var DenyBaseURL = fmt.Sprintf("https://deny.%s", BaseDomain)

// DevBaseURL the base URL of the dev domain.
var DevBaseURL = fmt.Sprintf("https://dev.%s", BaseDomain)

// MX1MailBaseURL the base URL of the mx1.mail domain.
var MX1MailBaseURL = fmt.Sprintf("https://mx1.mail.%s", BaseDomain)

// MX2MailBaseURL the base URL of the mx2.mail domain.
var MX2MailBaseURL = fmt.Sprintf("https://mx2.mail.%s", BaseDomain)

// OIDCBaseURL the base URL of the oidc domain.
var OIDCBaseURL = fmt.Sprintf("https://oidc.%s", BaseDomain)

// UpstreamBaseURL the base URL of the second Authelia instance which acts as the external OpenID Connect 1.0
// Provider in the OpenIDConnectRelyingParty suite.
var UpstreamBaseURL = fmt.Sprintf("https://auth-upstream.%s", BaseDomain)

// LinkedAccountsURL the URL of the Linked Accounts settings page.
var LinkedAccountsURL = fmt.Sprintf("%s/settings/external-identity", LoginBaseURL)

// DuoBaseURL the base URL of the Duo configuration API.
var DuoBaseURL = "https://duo.example.com"

// AutheliaBaseURL the base URL of Authelia service.
var AutheliaBaseURL = "https://authelia.example.com:9091"

const (
	t            = "true"
	testUsername = "john"
	testPassword = "password"
)

const (
	agentAddressOctet        = 10
	composeProjectDefault    = "authelia"
	containerLogLines        = 3000
	containerLogTailLines    = 15
	envFileProd              = "/web/.env.production"
	envFileDev               = "/web/.env.development"
	namespaceAuthelia        = "authelia"
	namespaceDashboard       = "kubernetes-dashboard"
	namespaceKube            = "kube-system"
	networkAuthelia          = "authelianet"
	notificationBinding      = "autheliaNotificationObserved"
	notificationPollInterval = time.Millisecond * 50
	redisMasterTimeout       = time.Second * 60
	suiteSubnetDefault       = "192.168.240"
	suiteTmpPathDefault      = "/tmp"
)

var (
	storageLocalTmpConfig = schema.Configuration{
		TOTP: schema.TOTP{
			Issuer:        "Authelia",
			DefaultPeriod: 6,
		},
		Storage: schema.Storage{
			EncryptionKey: "a_not_so_secure_encryption_key",
			Local: &schema.StorageLocal{
				Path: SuiteTmpPath("db.sqlite3"),
			},
		},
	}
)

const (
	conformanceSessionIDLength = 35
)

var (
	reConformancePercentEncoded = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)
	reConformanceSessionID      = regexp.MustCompile(`^[A-Za-z]{20}[0-9]{10}`)
)

const (
	oidcConformanceCertificateFile = "conformance.crt"
	oidcConformancePrivateKeyFile  = "conformance.pem"
)

const (
	conformanceDownstreamClientID     = "conformance-downstream"
	conformanceDownstreamClientSecret = "conformance-downstream-secret"
	conformanceDownstreamPort         = "18080"
	conformanceDownstreamRedirectURI  = "https://home.example.com:8080/"
	conformanceDownstreamTimeout      = 20 * time.Second
	conformanceDownstreamQuiet        = 2 * time.Second
)

const (
	// conformanceRelyingPartyKeysInterval is longer than the time Authelia waits before it fetches the keys of an external
	// provider again for an ID Token from the authorization response. Every module publishes new keys at the same URL, so the
	// ID Token of a module which starts sooner is refused for its unknown key, whatever the module checks.
	conformanceRelyingPartyKeysInterval        = 11 * time.Second
	conformanceRelyingPartyInitiateLoginModule = "oidcc-client-test-3rd-party-init-login"

	// conformanceRelyingPartyFirstModule only finishes once Authelia requests the keys of the provider when the only response
	// type is 'id_token'. Every module signs with the same keys and only changes their 'kid', so once Authelia has the keys of
	// any module it verifies the token of this module, which has no 'kid', without another request.
	conformanceRelyingPartyFirstModule = "oidcc-client-test-kid-absent-single-jwks"
)
