// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/utils"
)

// ValidateSession validates and update session configuration.
func ValidateSession(config *schema.Configuration, validator *schema.StructValidator) {
	if config.Session.Name == "" {
		config.Session.Name = schema.DefaultSessionConfiguration.Name
	}

	validateSession(config, validator)
}

func validateSession(config *schema.Configuration, validator *schema.StructValidator) {
	validateSessionStorage(config, validator)

	if config.Session.Expiration <= 0 {
		config.Session.Expiration = schema.DefaultSessionConfiguration.Expiration // 1 hour.
	}

	if config.Session.Inactivity <= 0 {
		config.Session.Inactivity = schema.DefaultSessionConfiguration.Inactivity // 5 min.
	}

	if config.Session.AnonymousExpiration <= 0 {
		config.Session.AnonymousExpiration = schema.DefaultSessionConfiguration.AnonymousExpiration // 10 min.
	}

	switch {
	case config.Session.RememberMe == schema.RememberMeDisabled:
		config.Session.DisableRememberMe = true
	case config.Session.RememberMe <= 0:
		config.Session.RememberMe = schema.DefaultSessionConfiguration.RememberMe // 1 month.
	}

	if config.Session.SameSite == "" {
		config.Session.SameSite = schema.DefaultSessionConfiguration.SameSite
	} else if !utils.IsStringInSlice(config.Session.SameSite, validSessionSameSiteValues) {
		validator.Push(fmt.Errorf(errFmtSessionSameSite, utils.StringJoinOr(validSessionSameSiteValues), config.Session.SameSite))
	}

	cookies := len(config.Session.Cookies)
	n := len(config.Session.Domain) //nolint:staticcheck

	if cookies != 0 && config.DefaultRedirectionURL != nil { //nolint:staticcheck
		validator.Push(errors.New(errFmtSessionLegacyRedirectionURL))
	}

	switch {
	case cookies == 0 && n != 0:
		validator.PushWarning(errors.New(errFmtSessionDomainLegacy))

		config.Session.Cookies = append(config.Session.Cookies, schema.SessionCookie{
			SessionCookieCommon: schema.SessionCookieCommon{
				Name:              config.Session.Name,
				SameSite:          config.Session.SameSite,
				Expiration:        config.Session.Expiration,
				Inactivity:        config.Session.Inactivity,
				RememberMe:        config.Session.RememberMe,
				DisableRememberMe: config.Session.DisableRememberMe,

				AnonymousExpiration: config.Session.AnonymousExpiration,
			},
			Domain:                config.Session.Domain,        //nolint:staticcheck
			DefaultRedirectionURL: config.DefaultRedirectionURL, //nolint:staticcheck
			Legacy:                true,
		})
	case cookies != 0 && n != 0:
		validator.Push(errors.New(errFmtSessionLegacyAndWarning))
	}

	validateSessionCookieDomains(&config.Session, validator)
	validateSessionFederationCallbackRoutes(config, validator)
}

func validateSessionFederationCallbackRoutes(config *schema.Configuration, validator *schema.StructValidator) {
	reserved := map[string]struct{}{
		"/manifest.json":         {},
		"/robots.txt":            {},
		"/favicon.ico":           {},
		"/static/media/logo.png": {},
		"/static/{filepath:*}":   {},
		"/locales":               {},
		"/locales/{language:[a-z]{1,3}}-{variant:[a-zA-Z0-9-]+}/{namespace:[a-z]+}.json": {},
		"/locales/{language:[a-z]{1,3}}/{namespace:[a-z]+}.json":                         {},
		"/api":                                 {},
		"/api/index.html":                      {},
		"/api/openapi.yml":                     {},
		"/api/favicon-16x16.png":               {},
		"/api/favicon-32x32.png":               {},
		"/api/index.css":                       {},
		"/api/oauth2-redirect.html":            {},
		"/api/swagger-ui-bundle.js":            {},
		"/api/swagger-ui-standalone-preset.js": {},
		"/api/swagger-ui.css":                  {},
		"/api/health":                          {},
		"/api/authz/federation/start":          {},
		"/api/authz/federation/authorize":      {},
		"/api/state":                           {},
		"/api/configuration":                   {},
		"/api/configuration/password-policy":   {},
	}

	if config.Server.Endpoints.Health.Verbose {
		reserved["/api/health/verbose"] = struct{}{}
	}

	for name := range config.Server.Endpoints.Authz {
		reserved[path.Join("/api/authz", name)] = struct{}{}
		if name == "legacy" {
			reserved["/api/verify"] = struct{}{}
			reserved["/api/verify/{extauthz:*}"] = struct{}{}
		}
	}

	for i, cookie := range config.Session.Cookies {
		if cookie.Federation == nil || !cookie.Federation.Enabled {
			continue
		}

		if _, ok := reserved[cookie.Federation.CallbackPath]; ok {
			validator.Push(fmt.Errorf(errFmtSessionDomainFederationCallbackRoute, sessionDomainDescriptor(i, cookie), cookie.Federation.CallbackPath))
		}
	}
}

func validateSessionStorage(config *schema.Configuration, validator *schema.StructValidator) {
	if config.Session.Storage == "" {
		config.Session.Storage = schema.DefaultSessionConfiguration.Storage
	} else if !utils.IsStringInSlice(config.Session.Storage, validSessionStorageValues) {
		validator.Push(fmt.Errorf(errFmtSessionStorage, utils.StringJoinOr(validSessionStorageValues), config.Session.Storage))
	}

	validateSessionSecret(config, validator)
}

func validateSessionSecret(config *schema.Configuration, validator *schema.StructValidator) {
	if config.Session.Secret != "" {
		return
	}

	switch config.Session.Storage {
	case schema.SessionStorageInternal:
		if config.Storage.EncryptionKey == "" {
			validator.Push(fmt.Errorf(errFmtSessionOptionRequired, "secret"))

			return
		}

		config.Session.Secret = config.Storage.EncryptionKey

		validator.PushWarning(errors.New(errStrSessionSecretFallback))
	case schema.SessionStorageCache:
		validator.Push(fmt.Errorf(errFmtSessionSecretRequired, schema.SessionStorageCache))
	default:
		validator.Push(fmt.Errorf(errFmtSessionOptionRequired, "secret"))
	}
}

func validateSessionCookieDomains(config *schema.Session, validator *schema.StructValidator) {
	if len(config.Cookies) == 0 {
		validator.Push(fmt.Errorf(errFmtSessionOptionRequired, "cookies"))
	}

	domains := make([]string, 0, len(config.Cookies))

	for i, d := range config.Cookies {
		validateSessionDomainName(i, config, validator)

		validateSessionUniqueCookieDomain(i, config, domains, validator)

		validateSessionCookieName(i, config, validator)

		validateSessionCookiesURLs(i, config, validator)

		validateSessionExpiration(i, config)

		validateSessionRememberMe(i, config)

		validateSessionSameSite(i, config, validator)

		validateSessionAnchorRemoteIP(i, config, validator)

		validateSessionClearSiteData(i, config, validator)
		domains = append(domains, d.Domain)
	}

	// Validate federation after all cookie URLs are normalized so upstream matching is independent of cookie order.
	for i := range config.Cookies {
		validateSessionCookieFederation(i, config, validator)
	}
}

func validateSessionCookieFederation(i int, config *schema.Session, validator *schema.StructValidator) {
	d := config.Cookies[i]
	f := d.Federation

	if f == nil || !f.Enabled {
		return
	}

	if f.CallbackPath == "" {
		f.CallbackPath = schema.DefaultSessionCookieFederationCallbackPath
	}

	if f.CodeTTL == 0 {
		f.CodeTTL = schema.DefaultSessionCookieFederationCodeTTL
	}

	validateSessionCookieFederationUpstream(i, config, validator)

	if f.CodeTTL < schema.MinimumSessionCookieFederationCodeTTL ||
		f.CodeTTL > schema.MaximumSessionCookieFederationCodeTTL {
		validator.Push(fmt.Errorf(errFmtSessionDomainFederationCodeTTL, sessionDomainDescriptor(i, d), f.CodeTTL))
	}

	if !validSessionFederationCallbackPath(f.CallbackPath) {
		validator.Push(fmt.Errorf(errFmtSessionDomainFederationCallbackPath, sessionDomainDescriptor(i, d), f.CallbackPath))
	}

	for _, domain := range f.AllowedRedirectDomains {
		if !utils.IsHostnameValid(domain) {
			validator.Push(fmt.Errorf(errFmtSessionDomainFederationRedirectInvalid, sessionDomainDescriptor(i, d), domain))

			continue
		}

		if !utils.HasDomainSuffix(domain, d.Domain) {
			validator.Push(fmt.Errorf(
				errFmtSessionDomainFederationRedirectScope, sessionDomainDescriptor(i, d), domain, d.Domain,
			))
		}
	}
}

func validateSessionCookieFederationUpstream(i int, config *schema.Session, validator *schema.StructValidator) {
	d := config.Cookies[i]
	f := d.Federation
	upstream := f.UpstreamAutheliaURL

	if upstream == nil {
		validator.Push(fmt.Errorf(errFmtSessionDomainFederationUpstreamRequired, sessionDomainDescriptor(i, d)))

		return
	}

	if !upstream.IsAbs() {
		validator.Push(fmt.Errorf(errFmtSessionDomainFederationURLNotAbsolute, sessionDomainDescriptor(i, d), upstream))

		return
	}

	if !utils.IsURISecure(upstream) {
		validator.Push(fmt.Errorf(errFmtSessionDomainFederationURLInsecure, sessionDomainDescriptor(i, d), upstream))

		return
	}

	upstreamNormalized := *upstream
	normalizeSessionAutheliaURL(&upstreamNormalized)

	if d.AutheliaURL != nil && utils.EqualURLs(&upstreamNormalized, d.AutheliaURL) {
		validator.Push(fmt.Errorf(errFmtSessionDomainFederationUpstreamSelf, sessionDomainDescriptor(i, d), upstream))

		return
	}

	var target *schema.SessionCookie

	for j := range config.Cookies {
		if j == i || config.Cookies[j].AutheliaURL == nil {
			continue
		}

		if utils.EqualURLs(&upstreamNormalized, config.Cookies[j].AutheliaURL) {
			target = &config.Cookies[j]

			break
		}
	}

	if target == nil {
		validator.Push(fmt.Errorf(errFmtSessionDomainFederationUpstreamMissing, sessionDomainDescriptor(i, d), upstream))

		return
	}

	if target.Federation != nil && target.Federation.Enabled {
		validator.Push(fmt.Errorf(errFmtSessionDomainFederationUpstreamChain, sessionDomainDescriptor(i, d), upstream))
	}
}

func validSessionFederationCallbackPath(value string) bool {
	if value == "" || value == "/" || strings.HasPrefix(value, "//") || strings.ContainsAny(value, "?#") {
		return false
	}

	if !strings.HasPrefix(value, "/") {
		return false
	}

	u, err := url.ParseRequestURI(value)

	return err == nil && u.Scheme == "" && u.Host == "" && u.Path == value && path.Clean(value) == value
}

func normalizeSessionAutheliaURL(value *url.URL) {
	if value.IsAbs() && value.Path != "" && value.Path != "/" && !strings.HasSuffix(value.Path, "/") {
		value.Path += "/"
	}
}

func validateSessionDomainName(i int, config *schema.Session, validator *schema.StructValidator) {
	var d = config.Cookies[i]

	if strings.HasPrefix(d.Domain, ".") {
		validator.PushWarning(fmt.Errorf(errFmtSessionDomainHasPeriodPrefix, sessionDomainDescriptor(i, d)))
	}

	if strings.Contains(d.Domain, ":") {
		if host, _, err := net.SplitHostPort(d.Domain); err == nil {
			validator.PushWarning(fmt.Errorf(errFmtSessionDomainHasPort, sessionDomainDescriptor(i, d), d.Domain, host))
		}
	}

	switch {
	case d.Domain == "":
		validator.Push(fmt.Errorf(errFmtSessionDomainOptionRequired, sessionDomainDescriptor(i, d), attrSessionDomain))
		return
	case strings.HasPrefix(d.Domain, "*."):
		validator.Push(fmt.Errorf(errFmtSessionDomainMustBeRoot, sessionDomainDescriptor(i, d), d.Domain))
		return
	case net.ParseIP(d.Domain) != nil:
		return
	case !strings.Contains(d.Domain, "."):
		validator.Push(fmt.Errorf(errFmtSessionDomainInvalidDomainNoDots, sessionDomainDescriptor(i, d)))
		return
	case !reDomainCharacters.MatchString(d.Domain):
		validator.Push(fmt.Errorf(errFmtSessionDomainInvalidDomain, sessionDomainDescriptor(i, d)))
		return
	}

	if isCookieDomainAPublicSuffix(d.Domain) {
		validator.Push(fmt.Errorf(errFmtSessionDomainInvalidDomainPublic, sessionDomainDescriptor(i, d)))
	}
}

func validateSessionCookieName(i int, config *schema.Session, validator *schema.StructValidator) {
	if config.Cookies[i].Name == "" {
		config.Cookies[i].Name = config.Name
	}

	name := strings.ToLower(config.Cookies[i].Name)

	for _, prefix := range []string{cookieNamePrefixHost, cookieNamePrefixSecure, cookieNamePrefixHTTP} {
		if strings.HasPrefix(name, strings.ToLower(prefix)) {
			validator.Push(fmt.Errorf(errFmtSessionDomainNamePrefix, sessionDomainDescriptor(i, config.Cookies[i]), prefix, config.Cookies[i].Name))
		}
	}
}

func validateSessionExpiration(i int, config *schema.Session) {
	if config.Cookies[i].Expiration <= 0 {
		config.Cookies[i].Expiration = config.Expiration
	}

	if config.Cookies[i].Inactivity <= 0 {
		config.Cookies[i].Inactivity = config.Inactivity
	}

	if config.Cookies[i].AnonymousExpiration <= 0 {
		config.Cookies[i].AnonymousExpiration = config.AnonymousExpiration
	}
}

func validateSessionUniqueCookieDomain(i int, config *schema.Session, domains []string, validator *schema.StructValidator) {
	var d = config.Cookies[i]
	if utils.IsStringInSliceF(d.Domain, domains, utils.HasDomainSuffix) {
		if utils.IsStringInSlice(d.Domain, domains) {
			validator.Push(fmt.Errorf(errFmtSessionDomainDuplicate, sessionDomainDescriptor(i, d)))
		} else {
			validator.Push(fmt.Errorf(errFmtSessionDomainDuplicateCookieScope, sessionDomainDescriptor(i, d)))
		}
	}
}

//nolint:gocyclo
func validateSessionCookiesURLs(i int, config *schema.Session, validator *schema.StructValidator) {
	var d = config.Cookies[i]

	if d.AutheliaURL == nil {
		if !d.Legacy && d.Domain != "" {
			validator.Push(fmt.Errorf(errFmtSessionDomainOptionRequired, sessionDomainDescriptor(i, d), attrSessionAutheliaURL))
		}
	} else {
		normalizeSessionAutheliaURL(d.AutheliaURL)

		if !d.AutheliaURL.IsAbs() {
			validator.Push(fmt.Errorf(errFmtSessionDomainURLNotAbsolute, sessionDomainDescriptor(i, d), attrSessionAutheliaURL, d.AutheliaURL))
		} else if !utils.IsURISecure(d.AutheliaURL) {
			validator.Push(fmt.Errorf(errFmtSessionDomainURLInsecure, sessionDomainDescriptor(i, d), attrSessionAutheliaURL, d.AutheliaURL))
		}

		if d.Domain != "" && !utils.HasURIDomainSuffix(d.AutheliaURL, d.Domain) {
			validator.Push(fmt.Errorf(errFmtSessionDomainURLNotInCookieScope, sessionDomainDescriptor(i, d), attrSessionAutheliaURL, d.Domain, d.AutheliaURL))
		}
	}

	if d.DefaultRedirectionURL != nil {
		if !d.DefaultRedirectionURL.IsAbs() {
			validator.Push(fmt.Errorf(errFmtSessionDomainURLNotAbsolute, sessionDomainDescriptor(i, d), attrDefaultRedirectionURL, d.DefaultRedirectionURL))
		} else if !utils.IsURISecure(d.DefaultRedirectionURL) {
			validator.Push(fmt.Errorf(errFmtSessionDomainURLInsecure, sessionDomainDescriptor(i, d), attrDefaultRedirectionURL, d.DefaultRedirectionURL))
		}

		if d.Domain != "" && !utils.HasURIDomainSuffix(d.DefaultRedirectionURL, d.Domain) {
			if d.Legacy {
				validator.PushWarning(fmt.Errorf(errFmtSessionDomainURLNotInCookieScope, sessionDomainDescriptor(i, d), attrDefaultRedirectionURL, d.Domain, d.DefaultRedirectionURL))
				d.DefaultRedirectionURL = nil
			} else {
				validator.Push(fmt.Errorf(errFmtSessionDomainURLNotInCookieScope, sessionDomainDescriptor(i, d), attrDefaultRedirectionURL, d.Domain, d.DefaultRedirectionURL))
			}
		}

		if d.AutheliaURL != nil && utils.EqualURLs(d.AutheliaURL, d.DefaultRedirectionURL) {
			validator.Push(fmt.Errorf(errFmtSessionDomainAutheliaURLAndRedirectionURLEqual, sessionDomainDescriptor(i, d), d.DefaultRedirectionURL, d.AutheliaURL))
		}
	}

	config.Cookies[i] = d
}

func validateSessionRememberMe(i int, config *schema.Session) {
	if config.Cookies[i].RememberMe <= 0 && config.Cookies[i].RememberMe != schema.RememberMeDisabled {
		config.Cookies[i].RememberMe = config.RememberMe
	}

	if config.Cookies[i].RememberMe == schema.RememberMeDisabled {
		config.Cookies[i].DisableRememberMe = true
	}
}

func validateSessionSameSite(i int, config *schema.Session, validator *schema.StructValidator) {
	if config.Cookies[i].SameSite == "" {
		if utils.IsStringInSlice(config.SameSite, validSessionSameSiteValues) {
			config.Cookies[i].SameSite = config.SameSite
		} else {
			config.Cookies[i].SameSite = schema.DefaultSessionConfiguration.SameSite
		}
	} else if !utils.IsStringInSlice(config.Cookies[i].SameSite, validSessionSameSiteValues) {
		validator.Push(fmt.Errorf(errFmtSessionDomainSameSite, sessionDomainDescriptor(i, config.Cookies[i]), utils.StringJoinOr(validSessionSameSiteValues), config.Cookies[i].SameSite))
	}
}

func validateSessionAnchorRemoteIP(i int, config *schema.Session, validator *schema.StructValidator) {
	anchor := config.Cookies[i].AnchorRemoteIP

	if anchor == nil {
		return
	}

	if anchor.IPv4Mask == 0 {
		anchor.IPv4Mask = schema.DefaultSessionCookieAnchorRemoteIP.IPv4Mask
	} else if anchor.IPv4Mask < 1 || anchor.IPv4Mask > 32 {
		validator.Push(fmt.Errorf(errFmtSessionDomainAnchorRemoteIPMask, sessionDomainDescriptor(i, config.Cookies[i]), "ipv4_mask", 32, anchor.IPv4Mask))
	}

	if anchor.IPv6Mask == 0 {
		anchor.IPv6Mask = schema.DefaultSessionCookieAnchorRemoteIP.IPv6Mask
	} else if anchor.IPv6Mask < 1 || anchor.IPv6Mask > 128 {
		validator.Push(fmt.Errorf(errFmtSessionDomainAnchorRemoteIPMask, sessionDomainDescriptor(i, config.Cookies[i]), "ipv6_mask", 128, anchor.IPv6Mask))
	}
}

func validateSessionClearSiteData(i int, config *schema.Session, validator *schema.StructValidator) {
	// An empty list is an explicit choice to not clear anything, so only an absent one takes the default value.
	if config.Cookies[i].ClearSiteData == nil {
		config.Cookies[i].ClearSiteData = slices.Clone(schema.DefaultSessionCookieClearSiteData)

		return
	}

	var invalid []string

	for _, value := range config.Cookies[i].ClearSiteData {
		if !utils.IsStringInSlice(value, validSessionClearSiteDataValues) {
			invalid = append(invalid, value)
		}
	}

	if len(invalid) != 0 {
		validator.Push(fmt.Errorf(errFmtSessionDomainClearSiteData, sessionDomainDescriptor(i, config.Cookies[i]), utils.StringJoinAnd(validSessionClearSiteDataValues), utils.StringJoinAnd(invalid)))
	}
}

func sessionDomainDescriptor(position int, domain schema.SessionCookie) string {
	return fmt.Sprintf("#%d (domain '%s')", position+1, domain.Domain)
}
