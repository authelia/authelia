// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"fmt"
	"time"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

const (
	testVisitIndex = `<!doctype html>
<html><head><script type="module" src="./static/chunk.js"></script></head>
<body><div id="root"></div></body></html>`

	testVisitChunk            = `document.getElementById('root').textContent = 'rendered';`
	conformanceTestScreenshot = "data:image/png;base64,iVBORw0KGgo="

	shortTimeoutsCookieExpiration = 10 * time.Second
	adminUsername                 = "john"
	adminPassword                 = "password"
	nonAdminUsername              = "bob"
	nonAdminPassword              = "password"
	nonExistentUsername           = "nonexistentuser"
	nonExistentGroupName          = "nonexistentgroup"
	testUserUsername              = "testuser"
	testUserUsername2             = "testuser2"
	testUserEmail                 = "testuser@example.com"
	testGroupName                 = "testgroup"
	testGroupName2                = "testgroup2"
	adminGroupName                = "authelia-admin"

	elementStatesHTML = `<style>body{margin:0}button{width:120px;height:40px}</style>
<button id="ok">ok</button>
<button id="disabled" disabled style="pointer-events:none">disabled</button>
<div style="position:relative;width:120px;height:40px"><button id="covered">covered</button>
<div id="veil" style="position:absolute;inset:0"></div></div>
<button id="offscreen" style="position:absolute;left:-9999px">off</button>
<input id="field" type="text">`
)

var (
	adminAPIUserEmails = map[string]string{
		"john": "john.doe@authelia.com",
		"bob":  "bob.dylan@authelia.com",
	}

	forwardedHeadersForged = []struct {
		name, proto, host string
	}{
		{"HostMarkup", "https", `other.example.net"><b>`},
		{"HostMarkupWithinTheCookieDomain", "https", `x"><b>.example.com`},
		{"HostSingleQuote", "https", "other.example.net' }, { url: 'https://other.example.net"},
		{"HostUserinfo", "https", "other.example.net@login.example.com:8080"},
		{"HostPath", "https", "other.example.net/login.example.com:8080"},
		{"SchemeMarkup", `https"><meta http-equiv="refresh" content="0;url=https://other.example.net">`, "login.example.com:8080"},
	}

	redirectionAuthorizations = map[string]bool{
		"https://www.google.fr":                         false,
		"https://public.example.com.a:8080/secret.html": false,
		"http://secure.example.com:8080/secret.html":    false,
		"https://secure.example.com:8080/secret.html":   true,
	}

	logoutRedirectionURLs = map[string]bool{
		"https://www.google.fr":                                false,
		"https://public.example-not-right.com:8080/index.html": false,
		"http://public.example.com:8080/index.html":            false,
		"https://public.example.com:8080/index.html":           true,
	}

	redisNodeServices = map[string]string{
		"redis-node-0": SuiteAddress(110),
		"redis-node-1": SuiteAddress(111),
		"redis-node-2": SuiteAddress(112),
	}

	UserJohn  = "john"
	UserBob   = "bob"
	UserHarry = "harry"
	Users     = []string{UserJohn, UserBob, UserHarry}

	expectedAuthorizations = map[string](map[string]bool){
		fmt.Sprintf("%s/secret.html", PublicBaseURL): {
			UserJohn: true, UserBob: true, UserHarry: true,
		},
		fmt.Sprintf("%s/secret.html", SecureBaseURL): {
			UserJohn: true, UserBob: true, UserHarry: true,
		},
		fmt.Sprintf("%s/secret.html", AdminBaseURL): {
			UserJohn: true, UserBob: false, UserHarry: false,
		},
		fmt.Sprintf("%s/secret.html", SingleFactorBaseURL): {
			UserJohn: true, UserBob: true, UserHarry: true,
		},
		fmt.Sprintf("%s/secret.html", MX1MailBaseURL): {
			UserJohn: true, UserBob: true, UserHarry: false,
		},
		fmt.Sprintf("%s/secret.html", MX2MailBaseURL): {
			UserJohn: false, UserBob: true, UserHarry: false,
		},

		fmt.Sprintf("%s/groups/admin/secret.html", DevBaseURL): {
			UserJohn: true, UserBob: false, UserHarry: false,
		},
		fmt.Sprintf("%s/groups/dev/secret.html", DevBaseURL): {
			UserJohn: true, UserBob: true, UserHarry: false,
		},
		fmt.Sprintf("%s/users/john/secret.html", DevBaseURL): {
			UserJohn: true, UserBob: false, UserHarry: false,
		},
		fmt.Sprintf("%s/users/harry/secret.html", DevBaseURL): {
			UserJohn: true, UserBob: false, UserHarry: true,
		},
		fmt.Sprintf("%s/users/bob/secret.html", DevBaseURL): {
			UserJohn: true, UserBob: true, UserHarry: false,
		},
	}
)

const (
	emailSubjectConfirmIdentityAdministration = "[Authelia] Confirm your identity for administration"

	adminAPIEmailTimeout          = time.Second * 15
	adminAPIElevationMinRemaining = 120
)

const (
	visitDropped visitFailure = iota
	visitRefused
)

const (
	oidcDeviceCodeClientID     = "device-code"
	oidcDeviceCodeClientSecret = "foobar"
	oidcDeviceCodeScope        = "openid profile email groups"
	oidcDeviceCodePollTimeout  = 45 * time.Second
)

const (
	openIDConnectRelyingPartyProviderID    = "upstream"
	openIDConnectRelyingPartyProviderName  = "Upstream"
	openIDConnectRelyingPartyCallbackPath  = "/api/identity/upstream/callback"
	openIDConnectRelyingPartySignInButton  = "external-identity-sign-in-button-upstream"
	openIDConnectRelyingPartyLinkButton    = "external-identity-link-start-upstream"
	openIDConnectRelyingPartyPendingPanel  = "external-identity-link-pending-panel"
	openIDConnectRelyingPartyLinksPanel    = "external-identity-links-panel"
	openIDConnectRelyingPartyLinkNotice    = "external-identity-link-notice"
	openIDConnectRelyingPartyLinkSelector  = `[id^='external-identity-link-'][id$='-description']`
	openIDConnectRelyingPartyDeleteButton  = `[id^='external-identity-link-'][id$='-delete']`
	openIDConnectRelyingPartyResumeQueryFm = "%s/external-identity/link?link_provider=%s"
)

const (
	uiTestUserUsername     = "uitestuser"
	uiTestUserPassword     = "UiTestPassw0rd!"
	uiTestUserNewPassword  = "UiTestNewPassw0rd!"
	uiTestUserEmail        = "uitestuser@example.com"
	uiTestUserDisplayName  = "UI Test User"
	uiTestUserGivenName    = "Ui"
	uiTestUserFamilyName   = "Tester"
	uiTestUserDisplayName2 = "UI Test User Renamed"
	uiTestGroupName        = "uitestgroup"

	uiTestResetUserUsername    = "uitestresetuser"
	uiTestResetUserPassword    = "UiTestResetPassw0rd!"
	uiTestResetUserNewPassword = "UiTestResetNewPassw0rd!"
	uiTestResetUserEmail       = "uitestresetuser@example.com"
	uiTestResetUserDisplayName = "UI Test Reset User"
	uiTestResetUserGivenName   = "Ui"
	uiTestResetUserFamilyName  = "Resetter"
)

var (
	conformanceAcceptedResults  = []string{"PASSED", "REVIEW", "SKIPPED"}
	conformanceAcceptedWarnings = map[string]string{
		"oidcc-ensure-request-with-acr-values-succeeds": "Authelia does not select an acr from acr_values, which is a voluntary request, so the ID Token carries the fallback acr '0' rather than one of the requested values",
	}
)

const (
	conformanceDiagnosticTimeout = time.Second * 30
	conformancePlanTimeout       = time.Minute * 75
	conformanceDrainTimeout      = time.Second * 45
	conformanceArchiveDir        = "oidc-conformance-plans"
)

var (
	Example2DotCom = "example2.com:8080"
	Example3DotCom = "example3.com:8080"
)

var (
	SingleFactorBaseURL = SingleFactorBaseURLFmt(BaseDomain)
	AdminBaseURL        = fmt.Sprintf("https://admin.%s", BaseDomain)
	SecureBaseURL       = fmt.Sprintf("https://secure.%s", BaseDomain)
	DenyBaseURL         = fmt.Sprintf("https://deny.%s", BaseDomain)
	DevBaseURL          = fmt.Sprintf("https://dev.%s", BaseDomain)
	MX1MailBaseURL      = fmt.Sprintf("https://mx1.mail.%s", BaseDomain)
	MX2MailBaseURL      = fmt.Sprintf("https://mx2.mail.%s", BaseDomain)
	OIDCBaseURL         = fmt.Sprintf("https://oidc.%s", BaseDomain)
	UpstreamBaseURL     = fmt.Sprintf("https://auth-upstream.%s", BaseDomain)
	LinkedAccountsURL   = fmt.Sprintf("%s/settings/external-identity", LoginBaseURL)
	AutheliaBaseURL     = "https://authelia.example.com:9091"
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

const redisMasterTimeout = time.Second * 60

const pamTOTPSecret = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP" //nolint:gosec // Test fixture TOTP secret, not a real credential.

const passwordChangeRequiredReplaced = "new-password"
