// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"fmt"
	"os"
	"time"
)

// Domains used by the suites.
var (
	BaseDomain = "example.com:8080"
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

// MailBaseURL the base URL of the mail domain.
var MailBaseURL = fmt.Sprintf("https://mail.%s", BaseDomain)

// HomeBaseURL the base URL of the home domain.
var HomeBaseURL = fmt.Sprintf("https://home.%s", BaseDomain)

// PublicBaseURL the base URL of the public domain.
var PublicBaseURL = fmt.Sprintf("https://public.%s", BaseDomain)

// DuoBaseURL the base URL of the Duo configuration API.
var DuoBaseURL = "https://duo.example.com"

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
	suiteSubnetDefault       = "192.168.240"
	suiteTmpPathDefault      = "/tmp"
)
