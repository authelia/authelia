// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"fmt"
	"net"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestValidateSessionSecret(t *testing.T) {
	testCases := []struct {
		name     string
		have     schema.Configuration
		expected string
		warns    []string
		errs     []string
	}{
		{
			"ShouldNotOverrideConfiguredSecret",
			schema.Configuration{
				Session: schema.Session{Secret: testJWTSecret, Storage: schema.SessionStorageInternal},
				Storage: schema.Storage{EncryptionKey: testEncryptionKey},
			},
			testJWTSecret,
			nil,
			nil,
		},
		{
			"ShouldUseStorageEncryptionKeyWithInternalStorage",
			schema.Configuration{
				Session: schema.Session{Storage: schema.SessionStorageInternal},
				Storage: schema.Storage{EncryptionKey: testEncryptionKey},
			},
			testEncryptionKey,
			[]string{
				"session: option 'secret' is not configured so the storage option 'encryption_key' has been used to derive the session encryption key instead: it's strongly recommended you explicitly configure this option",
			},
			nil,
		},
		{
			"ShouldUseStorageEncryptionKeyWithDefaultStorage",
			schema.Configuration{
				Storage: schema.Storage{EncryptionKey: testEncryptionKey},
			},
			testEncryptionKey,
			[]string{
				"session: option 'secret' is not configured so the storage option 'encryption_key' has been used to derive the session encryption key instead: it's strongly recommended you explicitly configure this option",
			},
			nil,
		},
		{
			"ShouldRaiseErrorOnInternalStorageWithoutEncryptionKey",
			schema.Configuration{
				Session: schema.Session{Storage: schema.SessionStorageInternal},
			},
			"",
			nil,
			[]string{
				"session: option 'secret' is required",
			},
		},
		{
			"ShouldRaiseErrorOnCacheStorage",
			schema.Configuration{
				Session: schema.Session{Storage: schema.SessionStorageCache},
				Storage: schema.Storage{EncryptionKey: testEncryptionKey},
			},
			"",
			nil,
			[]string{
				"session: option 'secret' is required when option 'storage' is configured as 'cache'",
			},
		},
		{
			"ShouldRaiseErrorOnUnknownStorage",
			schema.Configuration{
				Session: schema.Session{Storage: "redis"},
				Storage: schema.Storage{EncryptionKey: testEncryptionKey},
			},
			"",
			nil,
			[]string{
				"session: option 'storage' must be one of 'cache' or 'internal' but it's configured as 'redis'",
				"session: option 'secret' is required",
			},
		},
	}

	validator := schema.NewStructValidator()

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator.Clear()

			have := tc.have

			validateSessionStorage(&have, validator)

			warns := validator.Warnings()
			require.Len(t, warns, len(tc.warns))

			for i, err := range warns {
				assert.EqualError(t, err, tc.warns[i])
			}

			errs := validator.Errors()
			require.Len(t, errs, len(tc.errs))

			for i, err := range errs {
				assert.EqualError(t, err, tc.errs[i])
			}

			assert.Equal(t, tc.expected, have.Session.Secret)
		})
	}
}

func TestShouldSetDefaultSessionValues(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()

	ValidateSession(&config, validator)

	assert.Len(t, validator.Warnings(), 0)
	assert.Len(t, validator.Errors(), 0)
	assert.Equal(t, schema.DefaultSessionConfiguration.Name, config.Session.Name)
	assert.Equal(t, schema.DefaultSessionConfiguration.Inactivity, config.Session.Inactivity)
	assert.Equal(t, schema.DefaultSessionConfiguration.Expiration, config.Session.Expiration)
	assert.Equal(t, schema.DefaultSessionConfiguration.RememberMe, config.Session.RememberMe)
	assert.Equal(t, schema.DefaultSessionConfiguration.SameSite, config.Session.SameSite)
}

func TestShouldSetDefaultSessionDomainsValues(t *testing.T) {
	testCases := []struct {
		name     string
		have     schema.Configuration
		expected schema.Configuration
		warns    []string
		errs     []string
	}{
		{
			"ShouldSetGoodDefaultValues",
			schema.Configuration{
				Session: schema.Session{
					Secret: testJWTSecret,
					SessionCookieCommon: schema.SessionCookieCommon{
						SameSite: "lax", Expiration: time.Hour, Inactivity: time.Minute, RememberMe: time.Hour * 2,
					},
					Domain: exampleDotCom, //nolint:staticcheck
				},
			},
			schema.Configuration{
				Session: schema.Session{
					Secret:  testJWTSecret,
					Storage: schema.DefaultSessionConfiguration.Storage,
					SessionCookieCommon: schema.SessionCookieCommon{
						Name: "authelia_session", SameSite: "lax", Expiration: time.Hour, Inactivity: time.Minute, RememberMe: time.Hour * 2, AnonymousExpiration: time.Minute * 10,
					},
					Domain: exampleDotCom, //nolint:staticcheck
					Cookies: []schema.SessionCookie{
						{
							SessionCookieCommon: schema.SessionCookieCommon{
								Name: "authelia_session", SameSite: "lax", Expiration: time.Hour,
								Inactivity: time.Minute, RememberMe: time.Hour * 2, AnonymousExpiration: time.Minute * 10,
							},
							Domain:        exampleDotCom,
							ClearSiteData: schema.DefaultSessionCookieClearSiteData,
							Legacy:        true,
						},
					},
				},
			},
			[]string{
				"session: option 'domain' is deprecated in v4.38.0 and has been replaced by a multi-domain configuration: this has automatically been mapped for you but you will need to adjust your configuration to remove this message and receive the latest messages",
			},
			nil,
		},
		{
			"ShouldNotSetBadDefaultValues",
			schema.Configuration{
				Session: schema.Session{
					Secret: testJWTSecret,
					SessionCookieCommon: schema.SessionCookieCommon{
						SameSite: "BAD VALUE", Expiration: time.Hour, Inactivity: time.Minute, RememberMe: time.Hour * 2,
					},
					Cookies: []schema.SessionCookie{
						{
							SessionCookieCommon: schema.SessionCookieCommon{
								Name:       "authelia_session",
								Expiration: time.Hour, Inactivity: time.Minute, RememberMe: time.Hour * 2,
							},
							Domain:      exampleDotCom,
							AutheliaURL: &url.URL{Scheme: schemeHTTPS, Host: authdot + exampleDotCom},
						},
					},
				},
			},
			schema.Configuration{
				Session: schema.Session{
					Secret:  testJWTSecret,
					Storage: schema.DefaultSessionConfiguration.Storage,
					SessionCookieCommon: schema.SessionCookieCommon{
						Name: "authelia_session", SameSite: "BAD VALUE", Expiration: time.Hour, Inactivity: time.Minute, RememberMe: time.Hour * 2, AnonymousExpiration: time.Minute * 10,
					},
					Cookies: []schema.SessionCookie{
						{
							SessionCookieCommon: schema.SessionCookieCommon{
								Name: "authelia_session", SameSite: schema.DefaultSessionConfiguration.SameSite,
								Expiration: time.Hour, Inactivity: time.Minute, RememberMe: time.Hour * 2, AnonymousExpiration: time.Minute * 10,
							},
							Domain:        exampleDotCom,
							ClearSiteData: schema.DefaultSessionCookieClearSiteData,
							AutheliaURL:   &url.URL{Scheme: schemeHTTPS, Host: authdot + exampleDotCom},
						},
					},
				},
			},
			nil,
			[]string{
				"session: option 'same_site' must be one of 'none', 'lax', or 'strict' but it's configured as 'BAD VALUE'",
			},
		},
		{
			"ShouldRaiseErrorOnUnknownStorage",
			schema.Configuration{
				Session: schema.Session{
					Secret:  testJWTSecret,
					Storage: "redis",
					SessionCookieCommon: schema.SessionCookieCommon{
						SameSite: "lax", Expiration: time.Hour, Inactivity: time.Minute, RememberMe: time.Hour * 2,
					},
					Cookies: []schema.SessionCookie{
						{
							SessionCookieCommon: schema.SessionCookieCommon{
								Name:       "authelia_session",
								Expiration: time.Hour, Inactivity: time.Minute, RememberMe: time.Hour * 2,
							},
							Domain:      exampleDotCom,
							AutheliaURL: &url.URL{Scheme: schemeHTTPS, Host: authdot + exampleDotCom},
						},
					},
				},
			},
			schema.Configuration{
				Session: schema.Session{
					Secret:  testJWTSecret,
					Storage: "redis",
					SessionCookieCommon: schema.SessionCookieCommon{
						Name: "authelia_session", SameSite: "lax", Expiration: time.Hour, Inactivity: time.Minute, RememberMe: time.Hour * 2, AnonymousExpiration: time.Minute * 10,
					},
					Cookies: []schema.SessionCookie{
						{
							SessionCookieCommon: schema.SessionCookieCommon{
								Name: "authelia_session", SameSite: "lax",
								Expiration: time.Hour, Inactivity: time.Minute, RememberMe: time.Hour * 2, AnonymousExpiration: time.Minute * 10,
							},
							Domain:        exampleDotCom,
							ClearSiteData: schema.DefaultSessionCookieClearSiteData,
							AutheliaURL:   &url.URL{Scheme: schemeHTTPS, Host: authdot + exampleDotCom},
						},
					},
				},
			},
			nil,
			[]string{
				"session: option 'storage' must be one of 'cache' or 'internal' but it's configured as 'redis'",
			},
		},
		{
			"ShouldSetDefaultValuesForEachConfig",
			schema.Configuration{
				Session: schema.Session{
					Secret: testJWTSecret,
					SessionCookieCommon: schema.SessionCookieCommon{
						Name: "default_session", SameSite: "lax", Expiration: time.Hour, Inactivity: time.Minute,
						RememberMe: schema.RememberMeDisabled, AnonymousExpiration: time.Minute * 3,
					},
					Cookies: []schema.SessionCookie{
						{
							Domain:      exampleDotCom,
							AutheliaURL: &url.URL{Scheme: schemeHTTPS, Host: authdot + exampleDotCom},
						},
						{
							SessionCookieCommon: schema.SessionCookieCommon{
								Name: "authelia_session", SameSite: "strict", AnonymousExpiration: time.Minute * 20,
							},
							Domain:      "example2.com",
							AutheliaURL: &url.URL{Scheme: schemeHTTPS, Host: "auth.example2.com"},
						},
					},
				},
			},
			schema.Configuration{
				Session: schema.Session{
					Secret:  testJWTSecret,
					Storage: schema.DefaultSessionConfiguration.Storage,
					SessionCookieCommon: schema.SessionCookieCommon{
						Name: "default_session", SameSite: "lax", Expiration: time.Hour, Inactivity: time.Minute,
						RememberMe: schema.RememberMeDisabled, DisableRememberMe: true, AnonymousExpiration: time.Minute * 3,
					},
					Cookies: []schema.SessionCookie{
						{
							SessionCookieCommon: schema.SessionCookieCommon{
								Name: "default_session", SameSite: "lax",
								Expiration: time.Hour, Inactivity: time.Minute, RememberMe: schema.RememberMeDisabled, DisableRememberMe: true,
								AnonymousExpiration: time.Minute * 3,
							},
							Domain:        exampleDotCom,
							ClearSiteData: schema.DefaultSessionCookieClearSiteData,
							AutheliaURL:   &url.URL{Scheme: schemeHTTPS, Host: authdot + exampleDotCom},
						},
						{
							SessionCookieCommon: schema.SessionCookieCommon{
								Name: "authelia_session", SameSite: "strict",
								Expiration: time.Hour, Inactivity: time.Minute, RememberMe: schema.RememberMeDisabled, DisableRememberMe: true,
								AnonymousExpiration: time.Minute * 20,
							},
							Domain:        "example2.com",
							ClearSiteData: schema.DefaultSessionCookieClearSiteData,
							AutheliaURL:   &url.URL{Scheme: schemeHTTPS, Host: "auth.example2.com"},
						},
					},
				},
			},
			nil,
			nil,
		},
		{
			"ShouldErrorOnEmptyConfig",
			schema.Configuration{
				Session: schema.Session{
					Secret: testJWTSecret,
					SessionCookieCommon: schema.SessionCookieCommon{
						Name: "", SameSite: "",
					},
					Domain:  "", //nolint:staticcheck
					Cookies: []schema.SessionCookie{},
				},
			},
			schema.Configuration{
				Session: schema.Session{
					Secret:  testJWTSecret,
					Storage: schema.DefaultSessionConfiguration.Storage,
					SessionCookieCommon: schema.SessionCookieCommon{
						Name: "authelia_session", SameSite: "lax", Expiration: time.Hour, Inactivity: time.Minute * 5, RememberMe: time.Hour * 24 * 30, AnonymousExpiration: time.Minute * 10,
					},
					Cookies: []schema.SessionCookie{},
				},
			},
			nil,
			[]string{
				"session: option 'cookies' is required",
			},
		},
	}

	validator := schema.NewStructValidator()

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator.Clear()

			have := tc.have

			ValidateSession(&have, validator)

			warns := validator.Warnings()
			require.Len(t, warns, len(tc.warns))

			for i, err := range warns {
				assert.EqualError(t, err, tc.warns[i])
			}

			errs := validator.Errors()
			require.Len(t, validator.Errors(), len(tc.errs))

			for i, err := range errs {
				assert.EqualError(t, err, tc.errs[i])
			}

			assert.Equal(t, tc.expected.Session, have.Session)
		})
	}
}

func TestShouldSetDefaultSessionValuesWhenNegative(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()

	config.Session.Expiration, config.Session.Inactivity, config.Session.RememberMe, config.Session.AnonymousExpiration = -1, -1, -2, -1

	ValidateSession(&config, validator)

	assert.Len(t, validator.Warnings(), 0)
	assert.Len(t, validator.Errors(), 0)
	assert.Equal(t, schema.DefaultSessionConfiguration.Inactivity, config.Session.Inactivity)
	assert.Equal(t, schema.DefaultSessionConfiguration.Expiration, config.Session.Expiration)
	assert.Equal(t, schema.DefaultSessionConfiguration.RememberMe, config.Session.RememberMe)
	assert.Equal(t, schema.DefaultSessionConfiguration.AnonymousExpiration, config.Session.AnonymousExpiration)
	assert.Equal(t, schema.DefaultSessionConfiguration.AnonymousExpiration, config.Session.Cookies[0].AnonymousExpiration)
}

func TestShouldWarnSessionValuesWhenPotentiallyInvalid(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()

	config.Session.Cookies[0].Domain = ".example.com"

	ValidateSession(&config, validator)

	require.Len(t, validator.Warnings(), 1)
	require.Len(t, validator.Errors(), 1)

	assert.EqualError(t, validator.Warnings()[0], "session: domain config #1 (domain '.example.com'): option 'domain' has a prefix of '.' which is not supported or intended behavior: you can use this at your own risk but we recommend removing it")
	assert.EqualError(t, validator.Errors()[0], "session: domain config #1 (domain '.example.com'): option 'domain' does not appear to be a valid cookie domain or an ip address")
}

func TestShouldErrorWithoutSessionDomainAutheliaURL(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()

	config.Session.Cookies[0].AutheliaURL = nil

	ValidateSession(&config, validator)

	require.Len(t, validator.Warnings(), 0)
	assert.Len(t, validator.Errors(), 1)

	assert.EqualError(t, validator.Errors()[0], "session: domain config #1 (domain 'example.com'): option 'authelia_url' is required")
}

func TestShouldRaiseErrorWhenHaveDuplicatedDomainName(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()
	config.Session.Cookies = append(config.Session.Cookies, schema.SessionCookie{
		Domain:      exampleDotCom,
		AutheliaURL: MustParseURL("https://login.example.com"),
	})
	config.Session.Cookies = append(config.Session.Cookies, schema.SessionCookie{
		Domain:      exampleDotCom,
		AutheliaURL: MustParseURL("https://login.example.com"),
	})

	ValidateSession(&config, validator)
	assert.False(t, validator.HasWarnings())
	require.Len(t, validator.Errors(), 2)
	assert.EqualError(t, validator.Errors()[0], "session: domain config #2 (domain 'example.com'): option 'domain' is a duplicate value for another configured session domain")
	assert.EqualError(t, validator.Errors()[1], "session: domain config #3 (domain 'example.com'): option 'domain' is a duplicate value for another configured session domain")
}

func TestShouldRaiseErrorWhenHaveNonAbsAutheliaURL(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()
	config.Session.Domain = "" //nolint:staticcheck
	config.Session.Cookies = []schema.SessionCookie{
		{
			Domain:      exampleDotCom,
			AutheliaURL: MustParseURL("login.example.com"),
		},
	}

	ValidateSession(&config, validator)
	assert.False(t, validator.HasWarnings())
	require.Len(t, validator.Errors(), 2)
	assert.EqualError(t, validator.Errors()[0], "session: domain config #1 (domain 'example.com'): option 'authelia_url' is not absolute with a value of 'login.example.com'")
	assert.EqualError(t, validator.Errors()[1], "session: domain config #1 (domain 'example.com'): option 'authelia_url' does not share a cookie scope with domain 'example.com' with a value of 'login.example.com'")
}

func TestShouldRaiseErrorWhenHaveNonAbsDefaultRedirectionURL(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()
	config.Session.Domain = "" //nolint:staticcheck
	config.Session.Cookies = []schema.SessionCookie{
		{
			Domain:                exampleDotCom,
			AutheliaURL:           MustParseURL("https://login.example.com"),
			DefaultRedirectionURL: MustParseURL("home.example.com"),
		},
		{
			Domain:                "example2.com",
			AutheliaURL:           MustParseURL("https://login.example2.com"),
			DefaultRedirectionURL: MustParseURL("https://google.com"),
		},
		{
			Legacy:                true,
			Domain:                "example3.com",
			AutheliaURL:           MustParseURL("https://login.example3.com"),
			DefaultRedirectionURL: MustParseURL("https://google.com"),
		},
	}

	ValidateSession(&config, validator)
	require.Len(t, validator.Warnings(), 1)
	require.Len(t, validator.Errors(), 3)
	assert.EqualError(t, validator.Errors()[0], "session: domain config #1 (domain 'example.com'): option 'default_redirection_url' is not absolute with a value of 'home.example.com'")
	assert.EqualError(t, validator.Errors()[1], "session: domain config #1 (domain 'example.com'): option 'default_redirection_url' does not share a cookie scope with domain 'example.com' with a value of 'home.example.com'")
	assert.EqualError(t, validator.Errors()[2], "session: domain config #2 (domain 'example2.com'): option 'default_redirection_url' does not share a cookie scope with domain 'example2.com' with a value of 'https://google.com'")
	assert.EqualError(t, validator.Warnings()[0], "session: domain config #3 (domain 'example3.com'): option 'default_redirection_url' does not share a cookie scope with domain 'example3.com' with a value of 'https://google.com'")
}

func TestShouldRaiseErrorWhenHaveNonSecureDefaultRedirectionURL(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()
	config.Session.Domain = "" //nolint:staticcheck
	config.Session.Cookies = []schema.SessionCookie{
		{
			Domain:                exampleDotCom,
			AutheliaURL:           MustParseURL("https://login.example.com"),
			DefaultRedirectionURL: MustParseURL("http://home.example.com"),
		},
	}

	ValidateSession(&config, validator)
	assert.False(t, validator.HasWarnings())
	require.Len(t, validator.Errors(), 1)
	assert.EqualError(t, validator.Errors()[0], "session: domain config #1 (domain 'example.com'): option 'default_redirection_url' does not have a secure scheme with a value of 'http://home.example.com'")
}

func TestShouldRaiseErrorWhenHaveDefaultRedirectionURLEqualAutheliaURL(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()
	config.Session.Domain = "" //nolint:staticcheck
	config.Session.Cookies = []schema.SessionCookie{
		{
			Domain:                exampleDotCom,
			AutheliaURL:           MustParseURL("https://login.example.com"),
			DefaultRedirectionURL: MustParseURL("https://login.example.com"),
		},
	}

	ValidateSession(&config, validator)
	assert.False(t, validator.HasWarnings())
	require.Len(t, validator.Errors(), 1)
	assert.EqualError(t, validator.Errors()[0], "session: domain config #1 (domain 'example.com'): option 'default_redirection_url' with value 'https://login.example.com' is effectively equal to option 'authelia_url' with value 'https://login.example.com' which is not permitted")
}

func TestShouldRaiseErrorWhenSubdomainConflicts(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()
	config.Session.Cookies = append(config.Session.Cookies, schema.SessionCookie{
		Domain:      exampleDotCom,
		AutheliaURL: MustParseURL("https://login.example.com"),
	})
	config.Session.Cookies = append(config.Session.Cookies, schema.SessionCookie{
		Domain:      "internal.example.com",
		AutheliaURL: MustParseURL("https://login.internal.example.com"),
	})

	ValidateSession(&config, validator)
	assert.False(t, validator.HasWarnings())
	require.Len(t, validator.Errors(), 2)
	assert.EqualError(t, validator.Errors()[0], "session: domain config #2 (domain 'example.com'): option 'domain' is a duplicate value for another configured session domain")
	assert.EqualError(t, validator.Errors()[1], "session: domain config #3 (domain 'internal.example.com'): option 'domain' shares the same cookie domain scope as another configured session domain")
}

func TestShouldRaiseErrorWhenDomainIsInvalid(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		warnings []string
		expected []string
	}{
		{"ShouldNotRaiseErrorOnValidDomain", exampleDotCom, nil, nil},
		{"ShouldNotRaiseErrorOnValidIPLocalHost1", "127.0.0.1", nil, nil},
		{"ShouldNotRaiseErrorOnValidIPLocalHost30", "127.0.0.30", nil, nil},
		{"ShouldNotRaiseErrorOnValidIPClassC40", "192.168.0.40", nil, nil},
		{"ShouldNotRaiseErrorOnValidIPClassC40", "fe80::", nil, nil},
		{"ShouldNotRaiseWarningOnValidIPv6WithMultipleColons", "2001:db8::1", nil, nil},
		{"ShouldNotRaiseWarningOnValidIPv6Loopback", "::1", nil, nil},
		{
			"ShouldRaiseWarningOnDomainWithPort", "example.com:8443",
			[]string{"session: domain config #1 (domain 'example.com:8443'): option 'domain' with value 'example.com:8443' should probably have value 'example.com' as it appears to include a port which is not supported and will likely fail to start and is otherwise unsupported"},
			[]string{
				"session: domain config #1 (domain 'example.com:8443'): option 'domain' does not appear to be a valid cookie domain or an ip address",
				"session: domain config #1 (domain 'example.com:8443'): option 'authelia_url' does not share a cookie scope with domain 'example.com:8443' with a value of 'https://auth.example.com:8443'",
			},
		},
		{"ShouldRaiseErrorOnMissingDomain", "", nil, []string{"session: domain config #1 (domain ''): option 'domain' is required"}},
		{"ShouldRaiseErrorOnDomainWithInvalidChars", "example!.com", nil, []string{"session: domain config #1 (domain 'example!.com'): option 'domain' does not appear to be a valid cookie domain or an ip address"}},
		{"ShouldNotRaiseErrorOnSingleLetterDomain", "a.b.c", nil, nil},
		{"ShouldNotRaiseErrorOnDomainWithHyphen", "example-domain.com", nil, nil},
		{"ShouldRaiseErrorOnDomainWithInvalidHyphen", "example-.com", nil, []string{"session: domain config #1 (domain 'example-.com'): option 'domain' does not appear to be a valid cookie domain or an ip address"}},
		{"ShouldRaiseErrorOnDomainWithoutDots", "localhost", nil, []string{"session: domain config #1 (domain 'localhost'): option 'domain' is not a valid cookie domain: must have at least a single period or be an ip address"}},
		{"ShouldRaiseErrorOnPublicDomainDuckDNS", "duckdns.org", nil, []string{"session: domain config #1 (domain 'duckdns.org'): option 'domain' is not a valid cookie domain: the domain is part of the special public suffix list"}},
		{"ShouldNotRaiseErrorOnSuffixOfPublicDomainDuckDNS", "example.duckdns.org", nil, nil},
		{"ShouldRaiseWarningOnDomainWithLeadingDot", ".example.com", []string{"session: domain config #1 (domain '.example.com'): option 'domain' has a prefix of '.' which is not supported or intended behavior: you can use this at your own risk but we recommend removing it"}, []string{"session: domain config #1 (domain '.example.com'): option 'domain' does not appear to be a valid cookie domain or an ip address"}},
		{"ShouldRaiseErrorOnDomainWithLeadingStarDot", "*.example.com", nil, []string{"session: domain config #1 (domain '*.example.com'): option 'domain' must be the domain you wish to protect not a wildcard domain but it's configured as '*.example.com'"}},
		{"ShouldRaiseErrorOnDomainNotSet", "", nil, []string{"session: domain config #1 (domain ''): option 'domain' is required"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := newDefaultSessionConfig()
			config.Session.Domain = "" //nolint:staticcheck

			config.Session.Cookies = []schema.SessionCookie{
				{
					Domain: tc.have,
				},
			}

			if tc.have != "" {
				if ip := net.ParseIP(tc.have); ip == nil {
					config.Session.Cookies[0].AutheliaURL = &url.URL{Scheme: schemeHTTPS, Host: authdot + tc.have}
				} else {
					if ip.To4() == nil {
						config.Session.Cookies[0].AutheliaURL = &url.URL{Scheme: schemeHTTPS, Host: fmt.Sprintf("[%s]", tc.have)}
					} else {
						config.Session.Cookies[0].AutheliaURL = &url.URL{Scheme: schemeHTTPS, Host: tc.have}
					}
				}
			}

			ValidateSession(&config, validator)

			require.Len(t, validator.Warnings(), len(tc.warnings))
			require.Len(t, validator.Errors(), len(tc.expected))

			for i, expected := range tc.warnings {
				assert.EqualError(t, validator.Warnings()[i], expected)
			}

			for i, expected := range tc.expected {
				assert.EqualError(t, validator.Errors()[i], expected)
			}
		})
	}
}

func TestShouldRaiseErrorWhenPortalURLIsInvalid(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected []string
	}{
		{"ShouldRaiseErrorOnInvalidScope", "https://example2.com/login", []string{"session: domain config #1 (domain 'example.com'): option 'authelia_url' does not share a cookie scope with domain 'example.com' with a value of 'https://example2.com/login/'"}},
		{"ShouldRaiseErrorOnInvalidScheme", "http://example.com/login", []string{"session: domain config #1 (domain 'example.com'): option 'authelia_url' does not have a secure scheme with a value of 'http://example.com/login/'"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := newDefaultSessionConfig()
			config.Session.Domain = "" //nolint:staticcheck
			config.Session.Cookies = []schema.SessionCookie{
				{
					SessionCookieCommon: schema.SessionCookieCommon{
						Name: "authelia_session",
					},
					Domain:      exampleDotCom,
					AutheliaURL: MustParseURL(tc.have)},
			}

			ValidateSession(&config, validator)

			assert.Len(t, validator.Warnings(), 0)
			require.Len(t, validator.Errors(), len(tc.expected))

			for i, expected := range tc.expected {
				assert.EqualError(t, validator.Errors()[i], expected)
			}
		})
	}
}

func TestShouldRaiseErrorWhenSameSiteSetIncorrectlyGlobal(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()
	config.Session.SameSite = "NOne"

	ValidateSession(&config, validator)

	assert.False(t, validator.HasWarnings())
	require.Len(t, validator.Errors(), 1)

	assert.EqualError(t, validator.Errors()[0], "session: option 'same_site' must be one of 'none', 'lax', or 'strict' but it's configured as 'NOne'")
}

func TestShouldRaiseErrorWhenSameSiteSetIncorrectly(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()
	config.Session.Cookies[0].SameSite = "NONe"

	ValidateSession(&config, validator)

	assert.False(t, validator.HasWarnings())
	require.Len(t, validator.Errors(), 1)

	assert.EqualError(t, validator.Errors()[0], "session: domain config #1 (domain 'example.com'): option 'same_site' must be one of 'none', 'lax', or 'strict' but it's configured as 'NONe'")
}

func TestShouldRaiseErrorWhenCookieNameHasPrefix(t *testing.T) {
	testCases := []struct {
		name     string
		value    string
		expected string
	}{
		{"ShouldRejectHostPrefix", "__Host-authelia_session", "session: domain config #1 (domain 'example.com'): option 'name' must not start with '__Host-' as the cookie name prefixes are added automatically but it's configured as '__Host-authelia_session'"},
		{"ShouldRejectHostHTTPPrefix", "__Host-Http-authelia_session", "session: domain config #1 (domain 'example.com'): option 'name' must not start with '__Host-' as the cookie name prefixes are added automatically but it's configured as '__Host-Http-authelia_session'"},
		{"ShouldRejectHTTPPrefix", "__Http-authelia_session", "session: domain config #1 (domain 'example.com'): option 'name' must not start with '__Http-' as the cookie name prefixes are added automatically but it's configured as '__Http-authelia_session'"},
		{"ShouldRejectHTTPPrefixCaseInsensitive", "__http-authelia_session", "session: domain config #1 (domain 'example.com'): option 'name' must not start with '__Http-' as the cookie name prefixes are added automatically but it's configured as '__http-authelia_session'"},
		{"ShouldRejectSecurePrefix", "__Secure-authelia_session", "session: domain config #1 (domain 'example.com'): option 'name' must not start with '__Secure-' as the cookie name prefixes are added automatically but it's configured as '__Secure-authelia_session'"},
		{"ShouldRejectHostPrefixCaseInsensitive", "__host-authelia_session", "session: domain config #1 (domain 'example.com'): option 'name' must not start with '__Host-' as the cookie name prefixes are added automatically but it's configured as '__host-authelia_session'"},
		{"ShouldRejectSecurePrefixCaseInsensitive", "__SECURE-authelia_session", "session: domain config #1 (domain 'example.com'): option 'name' must not start with '__Secure-' as the cookie name prefixes are added automatically but it's configured as '__SECURE-authelia_session'"},
		{"ShouldRejectInheritedPrefix", "", "session: domain config #1 (domain 'example.com'): option 'name' must not start with '__Host-' as the cookie name prefixes are added automatically but it's configured as '__Host-global'"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := newDefaultSessionConfig()
			config.Session.Name = "__Host-global"
			config.Session.Cookies[0].Name = tc.value

			ValidateSession(&config, validator)

			assert.False(t, validator.HasWarnings())
			require.Len(t, validator.Errors(), 1)

			assert.EqualError(t, validator.Errors()[0], tc.expected)
		})
	}
}

func TestShouldNotRaiseErrorWhenCookieNameContainsPrefixNotAtStart(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()
	config.Session.Cookies[0].Name = "authelia__Host-session"

	ValidateSession(&config, validator)

	assert.False(t, validator.HasWarnings())
	assert.Len(t, validator.Errors(), 0)
}

func TestShouldNotRaiseErrorWhenSameSiteSetCorrectly(t *testing.T) {
	validator := schema.NewStructValidator()

	var config schema.Configuration

	validOptions := []string{"none", "lax", "strict"}

	for _, opt := range validOptions {
		validator.Clear()

		config = newDefaultSessionConfig()
		config.Session.SameSite = opt

		ValidateSession(&config, validator)

		assert.Len(t, validator.Warnings(), 0)
		assert.Len(t, validator.Errors(), 0)
	}
}

func TestValidateSessionAnchorRemoteIP(t *testing.T) {
	testCases := []struct {
		name     string
		have     *schema.SessionCookieAnchorRemoteIP
		expected *schema.SessionCookieAnchorRemoteIP
		errs     []string
	}{
		{
			"ShouldNotAnchorByDefault",
			nil,
			nil,
			nil,
		},
		{
			"ShouldSetDefaultsWhenConfiguredWithoutValues",
			&schema.SessionCookieAnchorRemoteIP{},
			&schema.SessionCookieAnchorRemoteIP{IPv4Mask: 32, IPv6Mask: 64},
			nil,
		},
		{
			"ShouldSetDefaultIPv6Mask",
			&schema.SessionCookieAnchorRemoteIP{IPv4Mask: 24},
			&schema.SessionCookieAnchorRemoteIP{IPv4Mask: 24, IPv6Mask: 64},
			nil,
		},
		{
			"ShouldSetDefaultIPv4Mask",
			&schema.SessionCookieAnchorRemoteIP{IPv6Mask: 56},
			&schema.SessionCookieAnchorRemoteIP{IPv4Mask: 32, IPv6Mask: 56},
			nil,
		},
		{
			"ShouldNotOverrideConfiguredValues",
			&schema.SessionCookieAnchorRemoteIP{IPv4Mask: 1, IPv6Mask: 128},
			&schema.SessionCookieAnchorRemoteIP{IPv4Mask: 1, IPv6Mask: 128},
			nil,
		},
		{
			"ShouldRaiseErrorWhenMasksTooLarge",
			&schema.SessionCookieAnchorRemoteIP{IPv4Mask: 33, IPv6Mask: 129},
			&schema.SessionCookieAnchorRemoteIP{IPv4Mask: 33, IPv6Mask: 129},
			[]string{
				"session: domain config #1 (domain 'example.com'): option 'anchor_remote_ip' option 'ipv4_mask' must be between 1 and 32 but it's configured as 33",
				"session: domain config #1 (domain 'example.com'): option 'anchor_remote_ip' option 'ipv6_mask' must be between 1 and 128 but it's configured as 129",
			},
		},
		{
			"ShouldRaiseErrorWhenMasksNegative",
			&schema.SessionCookieAnchorRemoteIP{IPv4Mask: -1, IPv6Mask: -1},
			&schema.SessionCookieAnchorRemoteIP{IPv4Mask: -1, IPv6Mask: -1},
			[]string{
				"session: domain config #1 (domain 'example.com'): option 'anchor_remote_ip' option 'ipv4_mask' must be between 1 and 32 but it's configured as -1",
				"session: domain config #1 (domain 'example.com'): option 'anchor_remote_ip' option 'ipv6_mask' must be between 1 and 128 but it's configured as -1",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := newDefaultSessionConfig()

			config.Session.Cookies[0].AnchorRemoteIP = tc.have

			ValidateSession(&config, validator)

			assert.Len(t, validator.Warnings(), 0)
			require.Len(t, validator.Errors(), len(tc.errs))

			for i, err := range tc.errs {
				assert.EqualError(t, validator.Errors()[i], err)
			}

			assert.Equal(t, tc.expected, config.Session.Cookies[0].AnchorRemoteIP)
		})
	}
}

func TestShouldSetDefaultWhenNegativeAndNotOverrideDisabledRememberMe(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()
	config.Session.Inactivity = -1
	config.Session.Expiration = -1
	config.Session.RememberMe = schema.RememberMeDisabled

	ValidateSession(&config, validator)

	assert.Len(t, validator.Warnings(), 0)
	assert.Len(t, validator.Errors(), 0)

	assert.Equal(t, schema.DefaultSessionConfiguration.Inactivity, config.Session.Inactivity)
	assert.Equal(t, schema.DefaultSessionConfiguration.Expiration, config.Session.Expiration)
	assert.Equal(t, schema.RememberMeDisabled, config.Session.RememberMe)
	assert.True(t, config.Session.DisableRememberMe)
}

func TestShouldSetDefaultRememberMeDuration(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()

	ValidateSession(&config, validator)

	assert.Len(t, validator.Warnings(), 0)
	assert.Len(t, validator.Errors(), 0)

	assert.Equal(t, config.Session.RememberMe, schema.DefaultSessionConfiguration.RememberMe)
}

func TestShouldNotAllowLegacyAndModernCookiesConfig(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()

	config.Session.Domain = exampleDotCom //nolint:staticcheck

	ValidateSession(&config, validator)

	assert.Len(t, validator.Warnings(), 0)
	require.Len(t, validator.Errors(), 1)

	assert.EqualError(t, validator.Errors()[0], "session: option 'domain' and option 'cookies' can't be specified at the same time")
}

func TestValidateSessionClearSiteData(t *testing.T) {
	testCases := []struct {
		name     string
		have     []string
		expected []string
		errs     []string
	}{
		{"ShouldSetDefaultWhenAbsent", nil, []string{"cache"}, nil},
		{"ShouldNotSetDefaultWhenEmpty", []string{}, []string{}, nil},
		{"ShouldAllowEveryValue", []string{"cache", "cookies", "storage"}, []string{"cache", "cookies", "storage"}, nil},
		{
			"ShouldRaiseErrorWhenInvalid",
			[]string{"cache", "executionContexts", "*"},
			[]string{"cache", "executionContexts", "*"},
			[]string{"session: domain config #1 (domain 'example.com'): option 'clear_site_data' must only have the values 'cache', 'cookies', and 'storage' but the values 'executionContexts' and '*' are present"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := newDefaultSessionConfig()

			config.Session.Cookies[0].ClearSiteData = tc.have

			ValidateSession(&config, validator)

			assert.Len(t, validator.Warnings(), 0)
			require.Len(t, validator.Errors(), len(tc.errs))

			for i, err := range tc.errs {
				assert.EqualError(t, validator.Errors()[i], err)
			}

			assert.Equal(t, tc.expected, config.Session.Cookies[0].ClearSiteData)
		})
	}
}

func newDefaultSessionConfig() schema.Configuration {
	config := schema.Session{}
	config.Secret = testJWTSecret
	config.Cookies = []schema.SessionCookie{
		{
			Domain:      exampleDotCom,
			AutheliaURL: &url.URL{Scheme: schemeHTTPS, Host: "auth.example.com"},
		},
	}

	return schema.Configuration{Session: config}
}

func MustParseURL(uri string) *url.URL {
	u, err := url.Parse(uri)
	if err != nil {
		panic(err)
	}

	return u
}
