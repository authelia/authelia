// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package schema

import (
	"net/url"
	"time"
)

// Session represents the configuration related to user sessions.
type Session struct {
	SessionCookieCommon `koanf:",squash" yaml:",inline"`

	Secret string `koanf:"secret" yaml:"secret,omitempty" toml:"secret,omitempty" json:"secret,omitempty" jsonschema:"title=Secret" jsonschema_description:"Secret used to encrypt the session data."`

	Storage string `koanf:"storage" yaml:"storage,omitempty" toml:"storage,omitempty" json:"storage,omitempty" jsonschema:"default=internal,title=Storage,enum=internal,enum=cache" jsonschema_description:"The storage provider to use for session storage."`

	Cookies []SessionCookie `koanf:"cookies" yaml:"cookies,omitempty" toml:"cookies,omitempty" json:"cookies,omitempty" jsonschema:"title=Cookies" jsonschema_description:"List of cookie domain configurations."`

	// Deprecated: Use the session cookies option with the same name instead.
	Domain string `koanf:"domain" yaml:"domain,omitempty" toml:"domain,omitempty" json:"domain,omitempty" jsonschema:"deprecated,title=Domain"`
}

// SessionCookieCommon represents the session cookie configuration options shared by every session cookie domain.
type SessionCookieCommon struct {
	Name       string        `koanf:"name" yaml:"name,omitempty" toml:"name,omitempty" json:"name,omitempty" jsonschema:"default=authelia_session,title=Name" jsonschema_description:"The name the session cookies are derived from. Authelia adds a prefix, and a suffix for every cookie except the session cookie, so it must not start with a cookie name prefix."`
	SameSite   string        `koanf:"same_site" yaml:"same_site,omitempty" toml:"same_site,omitempty" json:"same_site,omitempty" jsonschema:"default=lax,enum=lax,enum=strict,enum=none,title=Same Site" jsonschema_description:"The same site value of the authorization cookie. The session cookie and CSRF token cookie always use strict."`
	Expiration time.Duration `koanf:"expiration" yaml:"expiration,omitempty" toml:"expiration,omitempty" json:"expiration,omitempty" jsonschema:"default=1 hour,title=Expiration" jsonschema_description:"The session expiration when remember me is not checked."`
	Inactivity time.Duration `koanf:"inactivity" yaml:"inactivity,omitempty" toml:"inactivity,omitempty" json:"inactivity,omitempty" jsonschema:"default=5 minutes,title=Inactivity" jsonschema_description:"The session inactivity timeout."`
	RememberMe time.Duration `koanf:"remember_me" yaml:"remember_me,omitempty" toml:"remember_me,omitempty" json:"remember_me,omitempty" jsonschema:"default=30 days,title=Remember Me" jsonschema_description:"The session expiration when remember me is checked."`

	AnonymousExpiration time.Duration `koanf:"anonymous_expiration" yaml:"anonymous_expiration,omitempty" toml:"anonymous_expiration,omitempty" json:"anonymous_expiration,omitempty" jsonschema:"default=10 minutes,title=Anonymous Expiration" jsonschema_description:"The expiration of sessions which do not belong to a user."`

	DisableRememberMe bool `yaml:"-" toml:"-" json:"-"`
}

// SessionCookie represents the configuration for a cookie domain.
type SessionCookie struct {
	SessionCookieCommon `koanf:",squash" yaml:",inline"`

	Domain                string   `koanf:"domain" yaml:"domain,omitempty" toml:"domain,omitempty" json:"domain,omitempty" jsonschema:"format=hostname,title=Domain" jsonschema_description:"The domain for this session cookie configuration."`
	AutheliaURL           *url.URL `koanf:"authelia_url" yaml:"authelia_url,omitempty" toml:"authelia_url,omitempty" json:"authelia_url,omitempty" jsonschema:"format=uri,title=Authelia URL" jsonschema_description:"The Root Authelia URL to redirect users to for this session cookie configuration."`
	DefaultRedirectionURL *url.URL `koanf:"default_redirection_url" yaml:"default_redirection_url,omitempty" toml:"default_redirection_url,omitempty" json:"default_redirection_url,omitempty" jsonschema:"format=uri,title=Default Redirection URL" jsonschema_description:"The default redirection URL for this session cookie configuration."`

	AnchorRemoteIP *SessionCookieAnchorRemoteIP `koanf:"anchor_remote_ip" yaml:"anchor_remote_ip,omitempty" toml:"anchor_remote_ip,omitempty" json:"anchor_remote_ip,omitempty" jsonschema:"title=Anchor Remote IP" jsonschema_description:"Destroys sessions for this session cookie configuration when they're used from a remote IP outside of the network they were created from."`

  ClearSiteData []string `koanf:"clear_site_data" yaml:"clear_site_data,omitempty" toml:"clear_site_data,omitempty" json:"clear_site_data,omitempty" jsonschema:"default=cache,uniqueItems,enum=cache,enum=cookies,enum=storage,title=Clear Site Data" jsonschema_description:"The types of data the browser is asked to clear for this session cookie configuration when the user logs out, using the Clear-Site-Data header. An empty list disables the header."`
  
	Federation *SessionCookieFederation `koanf:"federation" yaml:"federation,omitempty" toml:"federation,omitempty" json:"federation,omitempty" jsonschema:"title=Federation" jsonschema_description:"Opt-in cross-domain session federation which delegates authentication to another configured Authelia URL."`

  Legacy bool `yaml:"-" toml:"-" json:"-"`
}

// SessionCookieFederation represents the configuration for cross-domain session federation on a session cookie
// domain. A cookie domain configured as a federated secondary delegates authentication to a primary Authelia URL and
// creates its own local session after a short-lived single-use code is exchanged.
type SessionCookieFederation struct {
	Enabled                bool          `koanf:"enabled" yaml:"enabled,omitempty" toml:"enabled,omitempty" json:"enabled,omitempty" jsonschema:"default=false,title=Enabled" jsonschema_description:"Enables cross-domain session federation for this session cookie domain."`
	AutoRedirect           bool          `koanf:"auto_redirect" yaml:"auto_redirect,omitempty" toml:"auto_redirect,omitempty" json:"auto_redirect,omitempty" jsonschema:"default=false,title=Auto Redirect" jsonschema_description:"Automatically redirects unauthenticated browsers visiting the portal root to the upstream Authelia URL instead of displaying a federation sign-in button."`
	UpstreamAutheliaURL    *url.URL      `koanf:"upstream_authelia_url" yaml:"upstream_authelia_url,omitempty" toml:"upstream_authelia_url,omitempty" json:"upstream_authelia_url,omitempty" jsonschema:"format=uri,title=Upstream Authelia URL" jsonschema_description:"The Authelia URL of another configured session cookie domain which authenticates users for this federated domain. It must exactly match another configured authelia_url."`
	CallbackPath           string        `koanf:"callback_path" yaml:"callback_path,omitempty" toml:"callback_path,omitempty" json:"callback_path,omitempty" jsonschema:"default=/api/authz/federation/callback,title=Callback Path" jsonschema_description:"The absolute path on this Authelia URL which receives the federation callback."`
	CodeTTL                time.Duration `koanf:"code_ttl" yaml:"code_ttl,omitempty" toml:"code_ttl,omitempty" json:"code_ttl,omitempty" jsonschema:"default=30s,title=Code TTL" jsonschema_description:"The lifetime of a single-use federation code."`
	AllowedRedirectDomains []string      `koanf:"allowed_redirect_domains" yaml:"allowed_redirect_domains,omitempty" toml:"allowed_redirect_domains,omitempty" json:"allowed_redirect_domains,omitempty" jsonschema:"title=Allowed Redirect Domains" jsonschema_description:"The domains which are permitted as post-federation redirection targets. Each domain must be within the cookie domain scope of this session cookie configuration."`
}

// SessionCookieAnchorRemoteIP represents the configuration for anchoring the sessions of a cookie domain to the network
// of the remote IP.
type SessionCookieAnchorRemoteIP struct {
	IPv4Mask int `koanf:"ipv4_mask" yaml:"ipv4_mask,omitempty" toml:"ipv4_mask,omitempty" json:"ipv4_mask,omitempty" jsonschema:"default=32,minimum=1,maximum=32,title=IPv4 Mask" jsonschema_description:"The prefix length of the network sessions are anchored to when the remote IP is an IPv4 address."`
	IPv6Mask int `koanf:"ipv6_mask" yaml:"ipv6_mask,omitempty" toml:"ipv6_mask,omitempty" json:"ipv6_mask,omitempty" jsonschema:"default=64,minimum=1,maximum=128,title=IPv6 Mask" jsonschema_description:"The prefix length of the network sessions are anchored to when the remote IP is an IPv6 address."`
}

// DefaultSessionCookieAnchorRemoteIP is the default configuration for anchoring sessions to the network of the remote
// IP when it's configured.
var DefaultSessionCookieAnchorRemoteIP = SessionCookieAnchorRemoteIP{
	IPv4Mask: 32,
	IPv6Mask: 64,
}

// DefaultSessionCookieClearSiteData is the default types of data the browser is asked to clear when the user logs out.
var DefaultSessionCookieClearSiteData = []string{ClearSiteDataCache}

// Defaults for cross-domain session federation.
const (
	// DefaultSessionCookieFederationCallbackPath is the default callback path for a federated session cookie domain.
	DefaultSessionCookieFederationCallbackPath = "/api/authz/federation/callback"

	// DefaultSessionCookieFederationCodeTTL is the default lifetime of a federation code.
	DefaultSessionCookieFederationCodeTTL = 30 * time.Second

	// MinimumSessionCookieFederationCodeTTL is the minimum permitted lifetime of a federation code.
	MinimumSessionCookieFederationCodeTTL = 5 * time.Second

	// MaximumSessionCookieFederationCodeTTL is the maximum permitted lifetime of a federation code.
	MaximumSessionCookieFederationCodeTTL = 120 * time.Second
)

// DefaultSessionConfiguration is the default session configuration.
var DefaultSessionConfiguration = Session{
	Storage: "internal",
	SessionCookieCommon: SessionCookieCommon{
		Name:       "authelia_session",
		Expiration: time.Hour,
		Inactivity: time.Minute * 5,
		RememberMe: time.Hour * 24 * 30,
		SameSite:   "lax",

		AnonymousExpiration: time.Minute * 10,
	},
}
