// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func newDefaultFederationSessionConfig() schema.Configuration {
	config := newDefaultSessionConfig()

	config.Session.Cookies = append(config.Session.Cookies, schema.SessionCookie{
		Domain:      "example2.com",
		AutheliaURL: MustParseURL("https://auth.example2.com"),
		Federation: &schema.SessionCookieFederation{
			Enabled:             true,
			UpstreamAutheliaURL: MustParseURL("https://auth.example.com"),
		},
	})

	return config
}

func TestShouldValidateSessionCookieFederation(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultFederationSessionConfig()

	ValidateSession(&config, validator)

	assert.False(t, validator.HasWarnings())
	require.False(t, validator.HasErrors(), "unexpected errors: %v", validator.Errors())

	federation := config.Session.Cookies[1].Federation
	require.NotNil(t, federation)
	assert.True(t, federation.Enabled)
	assert.False(t, federation.AutoRedirect)
	assert.Equal(t, schema.DefaultSessionCookieFederationCallbackPath, federation.CallbackPath)
	assert.Equal(t, schema.DefaultSessionCookieFederationCodeTTL, federation.CodeTTL)
}

func TestShouldAllowSessionCookieFederationAutoRedirect(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultFederationSessionConfig()
	config.Session.Cookies[1].Federation.AutoRedirect = true

	ValidateSession(&config, validator)

	assert.False(t, validator.HasWarnings())
	require.False(t, validator.HasErrors(), "unexpected errors: %v", validator.Errors())
	assert.True(t, config.Session.Cookies[1].Federation.AutoRedirect)
}

func TestShouldIgnoreDisabledSessionCookieFederation(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultSessionConfig()

	config.Session.Cookies[0].Federation = &schema.SessionCookieFederation{
		Enabled:             false,
		UpstreamAutheliaURL: MustParseURL("not-a-url"),
		CallbackPath:        "invalid",
		CodeTTL:             time.Second,
		AllowedRedirectDomains: []string{
			"not a hostname",
		},
	}

	ValidateSession(&config, validator)

	assert.False(t, validator.HasWarnings())
	require.False(t, validator.HasErrors(), "unexpected errors: %v", validator.Errors())
}

func TestShouldValidateSessionCookieFederationUpstream(t *testing.T) {
	testCases := []struct {
		name     string
		have     func(config *schema.Configuration)
		expected string
	}{
		{
			name: "ShouldRequireUpstreamURL",
			have: func(config *schema.Configuration) {
				config.Session.Cookies[1].Federation.UpstreamAutheliaURL = nil
			},
			expected: "session: domain config #2 (domain 'example2.com'): option 'federation.upstream_authelia_url' is required",
		},
		{
			name: "ShouldRejectRelativeUpstreamURL",
			have: func(config *schema.Configuration) {
				config.Session.Cookies[1].Federation.UpstreamAutheliaURL = MustParseURL("auth.example.com")
			},
			expected: "session: domain config #2 (domain 'example2.com'): option 'federation.upstream_authelia_url' is not absolute with a value of 'auth.example.com'",
		},
		{
			name: "ShouldRejectInsecureUpstreamURL",
			have: func(config *schema.Configuration) {
				config.Session.Cookies[1].Federation.UpstreamAutheliaURL = MustParseURL("http://auth.example.com")
			},
			expected: "session: domain config #2 (domain 'example2.com'): option 'federation.upstream_authelia_url' does not have a secure scheme with a value of 'http://auth.example.com'",
		},
		{
			name: "ShouldRejectSelfReference",
			have: func(config *schema.Configuration) {
				config.Session.Cookies[1].Federation.UpstreamAutheliaURL = MustParseURL("https://auth.example2.com")
			},
			expected: "session: domain config #2 (domain 'example2.com'): option 'federation.upstream_authelia_url' with value 'https://auth.example2.com' references this session cookie configuration's own 'authelia_url' which is not permitted",
		},
		{
			name: "ShouldRequireUpstreamMatchConfiguredAutheliaURL",
			have: func(config *schema.Configuration) {
				config.Session.Cookies[1].Federation.UpstreamAutheliaURL = MustParseURL("https://auth.example3.com")
			},
			expected: "session: domain config #2 (domain 'example2.com'): option 'federation.upstream_authelia_url' with value 'https://auth.example3.com' must exactly match the 'authelia_url' of another configured session cookie",
		},
		{
			name: "ShouldRejectDifferentUpstreamPath",
			have: func(config *schema.Configuration) {
				config.Session.Cookies[1].Federation.UpstreamAutheliaURL = MustParseURL("https://auth.example.com/other")
			},
			expected: "session: domain config #2 (domain 'example2.com'): option 'federation.upstream_authelia_url' with value 'https://auth.example.com/other' must exactly match the 'authelia_url' of another configured session cookie",
		},
		{
			name: "ShouldRejectFederationChain",
			have: func(config *schema.Configuration) {
				config.Session.Cookies = append(config.Session.Cookies, schema.SessionCookie{
					Domain:      "example3.com",
					AutheliaURL: MustParseURL("https://auth.example3.com"),
					Federation: &schema.SessionCookieFederation{
						Enabled:             true,
						UpstreamAutheliaURL: MustParseURL("https://auth.example2.com"),
					},
				})
			},
			expected: "session: domain config #3 (domain 'example3.com'): option 'federation.upstream_authelia_url' with value 'https://auth.example2.com' references a session cookie which also has federation enabled which would create a federation chain",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := newDefaultFederationSessionConfig()

			tc.have(&config)

			ValidateSession(&config, validator)

			assert.False(t, validator.HasWarnings())
			require.Len(t, validator.Errors(), 1)
			assert.EqualError(t, validator.Errors()[0], tc.expected)
		})
	}
}

func TestShouldValidateSessionCookieFederationCodeTTL(t *testing.T) {
	testCases := []struct {
		name     string
		ttl      time.Duration
		expected string
	}{
		{"ShouldAcceptMinimum", 5 * time.Second, ""},
		{"ShouldAcceptMaximum", 120 * time.Second, ""},
		{"ShouldAcceptCustom", 45 * time.Second, ""},
		{"ShouldRejectBelowMinimum", 4 * time.Second, "session: domain config #2 (domain 'example2.com'): option 'federation.code_ttl' must be between 5s and 2m but it's configured as '4s'"},
		{"ShouldRejectAboveMaximum", 121 * time.Second, "session: domain config #2 (domain 'example2.com'): option 'federation.code_ttl' must be between 5s and 2m but it's configured as '2m1s'"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := newDefaultFederationSessionConfig()
			config.Session.Cookies[1].Federation.CodeTTL = tc.ttl

			ValidateSession(&config, validator)

			assert.False(t, validator.HasWarnings())

			if tc.expected == "" {
				assert.False(t, validator.HasErrors(), "unexpected errors: %v", validator.Errors())
				assert.Equal(t, tc.ttl, config.Session.Cookies[1].Federation.CodeTTL)
			} else {
				require.Len(t, validator.Errors(), 1)
				assert.EqualError(t, validator.Errors()[0], tc.expected)
			}
		})
	}
}

func TestShouldValidateSessionCookieFederationCallbackPath(t *testing.T) {
	testCases := []struct {
		name     string
		value    string
		expected string
	}{
		{"ShouldAcceptCustom", "/custom/federation/callback", ""},
		{"ShouldRejectRelative", "api/authz/federation/callback", "session: domain config #2 (domain 'example2.com'): option 'federation.callback_path' must be an absolute path starting with '/' without a query or fragment but it's configured as 'api/authz/federation/callback'"},
		{"ShouldRejectRoot", "/", "session: domain config #2 (domain 'example2.com'): option 'federation.callback_path' must be an absolute path starting with '/' without a query or fragment but it's configured as '/'"},
		{"ShouldRejectProtocolRelative", "//evil.example/callback", "session: domain config #2 (domain 'example2.com'): option 'federation.callback_path' must be an absolute path starting with '/' without a query or fragment but it's configured as '//evil.example/callback'"},
		{"ShouldRejectQuery", "/callback?foo=bar", "session: domain config #2 (domain 'example2.com'): option 'federation.callback_path' must be an absolute path starting with '/' without a query or fragment but it's configured as '/callback?foo=bar'"},
		{"ShouldRejectFragment", "/callback#fragment", "session: domain config #2 (domain 'example2.com'): option 'federation.callback_path' must be an absolute path starting with '/' without a query or fragment but it's configured as '/callback#fragment'"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := newDefaultFederationSessionConfig()
			config.Session.Cookies[1].Federation.CallbackPath = tc.value

			ValidateSession(&config, validator)

			assert.False(t, validator.HasWarnings())

			if tc.expected == "" {
				assert.False(t, validator.HasErrors(), "unexpected errors: %v", validator.Errors())
				assert.Equal(t, tc.value, config.Session.Cookies[1].Federation.CallbackPath)
			} else {
				require.Len(t, validator.Errors(), 1)
				assert.EqualError(t, validator.Errors()[0], tc.expected)
			}
		})
	}
}

func TestShouldValidateSessionCookieFederationAllowedRedirectDomains(t *testing.T) {
	testCases := []struct {
		name     string
		domains  []string
		expected []string
	}{
		{"ShouldAcceptInScopeDomains", []string{"example2.com", "app.example2.com", "sub.app.example2.com"}, nil},
		{"ShouldRejectInvalidHostname", []string{"not a hostname"}, []string{
			"session: domain config #2 (domain 'example2.com'): option 'federation.allowed_redirect_domains' item 'not a hostname' is not a valid hostname",
		}},
		{"ShouldRejectOutOfScopeDomain", []string{"example.com", "other.example2.com.evil.com"}, []string{
			"session: domain config #2 (domain 'example2.com'): option 'federation.allowed_redirect_domains' item 'example.com' is not within the cookie domain scope of domain 'example2.com'",
			"session: domain config #2 (domain 'example2.com'): option 'federation.allowed_redirect_domains' item 'other.example2.com.evil.com' is not within the cookie domain scope of domain 'example2.com'",
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := newDefaultFederationSessionConfig()
			config.Session.Cookies[1].Federation.AllowedRedirectDomains = tc.domains

			ValidateSession(&config, validator)

			assert.False(t, validator.HasWarnings())
			require.Len(t, validator.Errors(), len(tc.expected))

			for i, expected := range tc.expected {
				assert.EqualError(t, validator.Errors()[i], expected)
			}
		})
	}
}
