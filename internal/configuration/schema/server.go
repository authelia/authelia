// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package schema

import (
	"net"
	"net/url"
	"time"
)

// Server represents the configuration of the http server.
type Server struct {
	Address            *AddressTCP `koanf:"address" yaml:"address,omitempty" toml:"address,omitempty" json:"address,omitempty" jsonschema:"default=tcp://:9091/,title=Address" jsonschema_description:"The address to listen on."`
	AssetPath          string      `koanf:"asset_path" yaml:"asset_path,omitempty" toml:"asset_path,omitempty" json:"asset_path,omitempty" jsonschema:"title=Asset Path" jsonschema_description:"The directory where the server asset overrides reside."`
	DisableHealthcheck bool        `koanf:"disable_healthcheck" yaml:"disable_healthcheck" toml:"disable_healthcheck" json:"disable_healthcheck" jsonschema:"default=false,title=Disable Healthcheck" jsonschema_description:"Disables the healthcheck functionality."`

	TLS       ServerTLS       `koanf:"tls" yaml:"tls,omitempty" toml:"tls,omitempty" json:"tls,omitempty" jsonschema:"title=TLS" jsonschema_description:"The server TLS configuration."`
	Headers   ServerHeaders   `koanf:"headers" yaml:"headers,omitempty" toml:"headers,omitempty" json:"headers,omitempty" jsonschema:"title=Headers" jsonschema_description:"The server headers configuration."`
	Endpoints ServerEndpoints `koanf:"endpoints" yaml:"endpoints,omitempty" toml:"endpoints,omitempty" json:"endpoints,omitempty" jsonschema:"title=Endpoints" jsonschema_description:"The server endpoints configuration."`

	Buffers  ServerBuffers  `koanf:"buffers" yaml:"buffers,omitempty" toml:"buffers,omitempty" json:"buffers,omitempty" jsonschema:"title=Buffers" jsonschema_description:"The server buffers configuration."`
	Timeouts ServerTimeouts `koanf:"timeouts" yaml:"timeouts,omitempty" toml:"timeouts,omitempty" json:"timeouts,omitempty" jsonschema:"title=Timeouts" jsonschema_description:"The server timeouts configuration."`
}

// ServerEndpoints is the endpoints configuration for the HTTP server.
type ServerEndpoints struct {
	EnablePprof   bool `koanf:"enable_pprof" yaml:"enable_pprof" toml:"enable_pprof" json:"enable_pprof" jsonschema:"default=false,title=Enable PProf" jsonschema_description:"Enables the developer specific pprof endpoints which should not be used in production and only used for debugging purposes."`
	EnableExpvars bool `koanf:"enable_expvars" yaml:"enable_expvars" toml:"enable_expvars" json:"enable_expvars" jsonschema:"default=false,title=Enable ExpVars" jsonschema_description:"Enables the developer specific ExpVars endpoints which should not be used in production and only used for debugging purposes."`

	Health ServerEndpointHealth `koanf:"health" yaml:"health,omitempty" toml:"health,omitempty" json:"health,omitempty" jsonschema:"title=Health" jsonschema_description:"Configures the health check endpoints."`

	RateLimits ServerEndpointRateLimits `koanf:"rate_limits" yaml:"rate_limits,omitempty" toml:"rate_limits,omitempty" json:"rate_limits,omitempty" jsonschema:"title=Rate Limits" jsonschema_description:"Configure the endpoint rate limits."`

	Authz map[string]ServerEndpointsAuthz `koanf:"authz" yaml:"authz,omitempty" toml:"authz,omitempty" json:"authz,omitempty" jsonschema:"title=Authz" jsonschema_description:"Configures the Authorization endpoints."`
}

// ServerEndpointHealth is the health check endpoint configuration for the HTTP server.
type ServerEndpointHealth struct {
	Verbose  bool `koanf:"verbose" yaml:"verbose" toml:"verbose" json:"verbose" jsonschema:"default=false,title=Verbose" jsonschema_description:"Enables the verbose health check endpoint which probes the configured providers."`
	Detailed bool `koanf:"detailed" yaml:"detailed" toml:"detailed" json:"detailed" jsonschema:"default=false,title=Detailed" jsonschema_description:"Includes the provider error message in the verbose health check response which may disclose infrastructure information to unauthenticated clients."`

	Providers []string `koanf:"providers" yaml:"providers,omitempty" toml:"providers,omitempty" json:"providers,omitempty" jsonschema:"title=Providers,enum=storage,enum=cache,enum=user,enum=notification,enum=ntp,enum=expressions,enum=duo,enum=webauthn-metadata" jsonschema_description:"The providers probed by the verbose health check endpoint."`

	Cache *time.Duration `koanf:"cache" yaml:"cache,omitempty" toml:"cache,omitempty" json:"cache,omitempty" jsonschema:"title=Cache,default=10 seconds" jsonschema_description:"The duration a verbose health check result is reused for before the providers are probed again."`
}

// ServerEndpointsAuthz is the Authz endpoints configuration for the HTTP server.
type ServerEndpointsAuthz struct {
	Implementation string `koanf:"implementation" yaml:"implementation,omitempty" toml:"implementation,omitempty" json:"implementation,omitempty" jsonschema:"enum=ForwardAuth,enum=AuthRequest,enum=ExtAuthz,enum=Legacy,title=Implementation" jsonschema_description:"The specific Authorization implementation to use for this endpoint."`

	Headers map[string]ServerEndpointsAuthzHeader `koanf:"headers" yaml:"headers,omitempty" toml:"headers,omitempty" json:"headers,omitempty" jsonschema:"title=Headers" jsonschema_description:"The specific Authorization headers to use for this endpoint."`

	AuthnStrategies []ServerEndpointsAuthzAuthnStrategy `koanf:"authn_strategies" yaml:"authn_strategies,omitempty" toml:"authn_strategies,omitempty" json:"authn_strategies,omitempty" jsonschema:"title=Authn Strategies" jsonschema_description:"The specific Authorization strategies to use for this endpoint."`

	DisableAccessDeniedRedirect bool `koanf:"disable_access_denied_redirect" yaml:"disable_access_denied_redirect" toml:"disable_access_denied_redirect" json:"disable_access_denied_redirect" jsonschema:"default=false,title=Disable Access Denied Redirect" jsonschema_description:"Disables redirecting users denied by an access control rule to the access denied page, responding with the Forbidden status instead."`

	URIParser string `koanf:"uri_parser" yaml:"uri_parser,omitempty" toml:"uri_parser,omitempty" json:"uri_parser,omitempty" jsonschema:"title=URI Parser" jsonschema_description:"The name of the URI parser definition used for the request URI of this endpoint."`
}

// ServerEndpointsAuthzHeader is the Authz endpoint response header configuration for the HTTP server.
type ServerEndpointsAuthzHeader struct {
	UserAttribute string `koanf:"user_attribute" yaml:"user_attribute,omitempty" toml:"user_attribute,omitempty" json:"user_attribute,omitempty" jsonschema:"required,title=User Attribute" jsonschema_description:"The user attribute to use for the header."`
}

// ServerEndpointsAuthzAuthnStrategy is the Authz endpoints configuration for the HTTP server.
type ServerEndpointsAuthzAuthnStrategy struct {
	Name                     string        `koanf:"name" yaml:"name,omitempty" toml:"name,omitempty" json:"name,omitempty" jsonschema:"enum=HeaderAuthorization,enum=HeaderProxyAuthorization,enum=HeaderAuthRequestProxyAuthorization,enum=HeaderLegacy,enum=CookieSession,title=Name" jsonschema_description:"The name of the Authorization strategy to use."`
	Schemes                  []string      `koanf:"schemes" yaml:"schemes,omitempty" toml:"schemes,omitempty" json:"schemes,omitempty" jsonschema:"enum=basic,enum=bearer,enum=dpop,default=basic,title=Authorization Schemes" jsonschema_description:"The name of the authorization schemes to allow with the header strategies."`
	SchemeBasicCacheLifespan time.Duration `koanf:"scheme_basic_cache_lifespan" yaml:"scheme_basic_cache_lifespan,omitempty" toml:"scheme_basic_cache_lifespan,omitempty" json:"scheme_basic_cache_lifespan,omitempty" jsonschema:"default=0,title=Scheme Basic Cache Lifespan" jsonschema_description:"The lifespan for cached basic scheme authorization attempts."`
}

// ServerTLS represents the configuration of the http servers TLS options.
type ServerTLS struct {
	Certificate        string   `koanf:"certificate" yaml:"certificate,omitempty" toml:"certificate,omitempty" json:"certificate,omitempty" jsonschema:"title=Certificate" jsonschema_description:"Path to the Certificate."`
	Key                string   `koanf:"key" yaml:"key,omitempty" toml:"key,omitempty" json:"key,omitempty" jsonschema:"title=Key" jsonschema_description:"Path to the Private Key."`
	ClientCertificates []string `koanf:"client_certificates" yaml:"client_certificates,omitempty" toml:"client_certificates,omitempty" json:"client_certificates,omitempty" jsonschema:"uniqueItems,title=Client Certificates" jsonschema_description:"Path to the Client Certificates to trust for mTLS."`

	ClientAuthentication string `koanf:"client_authentication" yaml:"client_authentication,omitempty" toml:"client_authentication,omitempty" json:"client_authentication,omitempty" jsonschema:"default=require,enum=require,enum=verify_if_given,enum=request,title=Client Authentication" jsonschema_description:"The client certificate authentication policy of the listener when client certificates are configured."`
}

// ServerHeaders represents the customization of the http server headers.
type ServerHeaders struct {
	CSPTemplate CSPTemplate `koanf:"csp_template" yaml:"csp_template,omitempty" toml:"csp_template,omitempty" json:"csp_template,omitempty" jsonschema:"title=CSP Template" jsonschema_description:"The Content Security Policy template."`

	TrustedProxies ServerHeadersTrustedProxies `koanf:"trusted_proxies" yaml:"trusted_proxies,omitempty" toml:"trusted_proxies,omitempty" json:"trusted_proxies,omitempty" jsonschema:"title=Trusted Proxies" jsonschema_description:"Configures the removal of proxy headers from requests that do not originate from a trusted proxy."`
}

// ServerHeadersTrustedProxies represents the trusted proxies configuration of the http server.
type ServerHeadersTrustedProxies struct {
	Enable   bool         `koanf:"enable" yaml:"enable" toml:"enable" json:"enable" jsonschema:"default=false,title=Enable" jsonschema_description:"Enables the removal of proxy headers from requests that do not originate from a trusted proxy."`
	Networks []*net.IPNet `koanf:"networks" yaml:"networks,omitempty" toml:"networks,omitempty" json:"networks,omitempty" jsonschema:"title=Networks" jsonschema_description:"The remote IP's, network ranges in CIDR notation, or network definition names that are trusted as proxies, allowing proxy headers (X-Forwarded-*, X-Real-*, X-Original-*) from these sources."`

	WalkXForwardedFor bool `koanf:"walk_x_forwarded_for" yaml:"walk_x_forwarded_for" toml:"walk_x_forwarded_for" json:"walk_x_forwarded_for" jsonschema:"default=false,title=Walk X-Forwarded-For" jsonschema_description:"Determines the remote IP by walking the X-Forwarded-For header from right to left and using the first IP which is not trusted as a proxy."`
}

// ServerEndpointRateLimits represents the rate limiter configuration for each endpoint.
type ServerEndpointRateLimits struct {
	ResetPasswordStart                      ServerEndpointRateLimit `koanf:"reset_password_start" yaml:"reset_password_start,omitempty" toml:"reset_password_start,omitempty" json:"reset_password_start,omitempty" jsonschema:"title=Reset Password Start" jsonschema_description:"Configures the rate limiter which applies to the endpoint that initializes the reset password flow."`
	ResetPasswordFinish                     ServerEndpointRateLimit `koanf:"reset_password_finish" yaml:"reset_password_finish,omitempty" toml:"reset_password_finish,omitempty" json:"reset_password_finish,omitempty" jsonschema:"title=Reset Password Finish" jsonschema_description:"Configures the rate limiter which applies to endpoints which consume tokens for the reset password flow."`
	SecondFactorTOTP                        ServerEndpointRateLimit `koanf:"second_factor_totp" yaml:"second_factor_totp,omitempty" toml:"second_factor_totp,omitempty" json:"second_factor_totp,omitempty" jsonschema:"title=Second Factor TOTP" jsonschema_description:"Configures the rate limiter which applies to the TOTP endpoint code submissions for the second factor flow."`
	SecondFactorDuo                         ServerEndpointRateLimit `koanf:"second_factor_duo" yaml:"second_factor_duo,omitempty" toml:"second_factor_duo,omitempty" json:"second_factor_duo,omitempty" jsonschema:"title=Second Factor Duo" jsonschema_description:"Configures the rate limiter which applies to the Duo endpoint which initializes the application authorization flow for the second factor flow."`
	SecondFactorRecoveryCode                ServerEndpointRateLimit `koanf:"second_factor_recovery_code" yaml:"second_factor_recovery_code,omitempty" toml:"second_factor_recovery_code,omitempty" json:"second_factor_recovery_code,omitempty" jsonschema:"title=Second Factor Recovery Code" jsonschema_description:"Configures the rate limiter which applies to the Recovery Code endpoint code submissions for the second factor flow."`
	MobileCredentialRegistration            ServerEndpointRateLimit `koanf:"mobile_credential_registration" yaml:"mobile_credential_registration,omitempty" toml:"mobile_credential_registration,omitempty" json:"mobile_credential_registration,omitempty" jsonschema:"title=Mobile Credential Registration" jsonschema_description:"Configures the rate limiter which applies to the mobile credential registration endpoint."`
	MobileCredentialCheck                   ServerEndpointRateLimit `koanf:"mobile_credential_check" yaml:"mobile_credential_check,omitempty" toml:"mobile_credential_check,omitempty" json:"mobile_credential_check,omitempty" jsonschema:"title=Mobile Credential Check" jsonschema_description:"Configures the rate limiter which applies to the mobile credential pending challenge check endpoint."`
	MobileCredentialConfirmation            ServerEndpointRateLimit `koanf:"mobile_credential_confirmation" yaml:"mobile_credential_confirmation,omitempty" toml:"mobile_credential_confirmation,omitempty" json:"mobile_credential_confirmation,omitempty" jsonschema:"title=Mobile Credential Confirmation" jsonschema_description:"Configures the rate limiter which applies to the mobile credential challenge confirmation endpoint."`
	SecondFactorApp                         ServerEndpointRateLimit `koanf:"second_factor_app" yaml:"second_factor_app,omitempty" toml:"second_factor_app,omitempty" json:"second_factor_app,omitempty" jsonschema:"title=Second Factor App" jsonschema_description:"Configures the rate limiter which applies to the mobile credential endpoint which initializes the challenge for the second factor flow."`
	SecondFactorAppUser                     ServerEndpointRateLimit `koanf:"second_factor_app_user" yaml:"second_factor_app_user,omitempty" toml:"second_factor_app_user,omitempty" json:"second_factor_app_user,omitempty" jsonschema:"title=Second Factor App User" jsonschema_description:"Configures the rate limiter which applies per user to the mobile credential endpoint which initializes the challenge for the second factor flow. The number of requests in each bucket is halved when the sign in nonce length is 0."`
	SecondFactorPassword                    ServerEndpointRateLimit `koanf:"second_factor_password" yaml:"second_factor_password,omitempty" toml:"second_factor_password,omitempty" json:"second_factor_password,omitempty" jsonschema:"title=Second Factor Password" jsonschema_description:"Configures the rate limiter which applies to the Password endpoint for the second factor flow."`
	SessionElevationStart                   ServerEndpointRateLimit `koanf:"session_elevation_start" yaml:"session_elevation_start,omitempty" toml:"session_elevation_start,omitempty" json:"session_elevation_start,omitempty" jsonschema:"title=Session Elevation Start" jsonschema_description:"Configures the rate limiter which applies to the Elevated Session endpoint which initializes the code generation and notification for the elevated session flow."`
	Health                                  ServerEndpointRateLimit `koanf:"health" yaml:"health,omitempty" toml:"health,omitempty" json:"health,omitempty" jsonschema:"title=Health" jsonschema_description:"Configures the rate limiter which applies to the verbose health check endpoint."`
	SessionElevationFinish                  ServerEndpointRateLimit `koanf:"session_elevation_finish" yaml:"session_elevation_finish,omitempty" toml:"session_elevation_finish,omitempty" json:"session_elevation_finish,omitempty" jsonschema:"title=Session Elevation Finish" jsonschema_description:"Configures the rate limiter which applies to the Elevated Session endpoint which consumes the code for the elevated session flow."`
	OpenIDConnectAuthorization              ServerEndpointRateLimit `koanf:"openid_connect_authorization" yaml:"openid_connect_authorization,omitempty" toml:"openid_connect_authorization,omitempty" json:"openid_connect_authorization,omitempty" jsonschema:"title=OpenID Connect Authorization" jsonschema_description:"Configures the rate limiter which applies to the OpenID Connect 1.0 Authorization Endpoint. Only requests which store a new consent session for an unauthenticated user count towards the limit."`
	OpenIDConnectToken                      ServerEndpointRateLimit `koanf:"openid_connect_token" yaml:"openid_connect_token,omitempty" toml:"openid_connect_token,omitempty" json:"openid_connect_token,omitempty" jsonschema:"title=OpenID Connect Token" jsonschema_description:"Configures the rate limiter which applies to the OpenID Connect 1.0 Token Endpoint."`
	OpenIDConnectPushedAuthorizationRequest ServerEndpointRateLimit `koanf:"openid_connect_pushed_authorization_request" yaml:"openid_connect_pushed_authorization_request,omitempty" toml:"openid_connect_pushed_authorization_request,omitempty" json:"openid_connect_pushed_authorization_request,omitempty" jsonschema:"title=OpenID Connect Pushed Authorization Request" jsonschema_description:"Configures the rate limiter which applies to the OpenID Connect 1.0 Pushed Authorization Request Endpoint."`
	OpenIDConnectUserInfo                   ServerEndpointRateLimit `koanf:"openid_connect_userinfo" yaml:"openid_connect_userinfo,omitempty" toml:"openid_connect_userinfo,omitempty" json:"openid_connect_userinfo,omitempty" jsonschema:"title=OpenID Connect UserInfo" jsonschema_description:"Configures the rate limiter which applies to the OpenID Connect 1.0 UserInfo Endpoint."`
	OpenIDConnectIntrospection              ServerEndpointRateLimit `koanf:"openid_connect_introspection" yaml:"openid_connect_introspection,omitempty" toml:"openid_connect_introspection,omitempty" json:"openid_connect_introspection,omitempty" jsonschema:"title=OpenID Connect Introspection" jsonschema_description:"Configures the rate limiter which applies to the OpenID Connect 1.0 Introspection Endpoint."`
	OpenIDConnectRevocation                 ServerEndpointRateLimit `koanf:"openid_connect_revocation" yaml:"openid_connect_revocation,omitempty" toml:"openid_connect_revocation,omitempty" json:"openid_connect_revocation,omitempty" jsonschema:"title=OpenID Connect Revocation" jsonschema_description:"Configures the rate limiter which applies to the OpenID Connect 1.0 Revocation Endpoint."`
	OpenIDConnectEndSession                 ServerEndpointRateLimit `koanf:"openid_connect_end_session" yaml:"openid_connect_end_session,omitempty" toml:"openid_connect_end_session,omitempty" json:"openid_connect_end_session,omitempty" jsonschema:"title=OpenID Connect End Session" jsonschema_description:"Configures the rate limiter which applies to the OpenID Connect RP-Initiated Logout 1.0 End Session Endpoint."`
	OpenIDConnectCheckSession               ServerEndpointRateLimit `koanf:"openid_connect_check_session" yaml:"openid_connect_check_session,omitempty" toml:"openid_connect_check_session,omitempty" json:"openid_connect_check_session,omitempty" jsonschema:"title=OpenID Connect Check Session" jsonschema_description:"Configures the rate limiter which applies to the endpoint the OpenID Connect Session Management 1.0 OP iframe uses to validate the origin of a client. Only requests where the origin is not validated count towards the limit."`
	ExternalIdentityStart                   ServerEndpointRateLimit `koanf:"external_identity_start" yaml:"external_identity_start,omitempty" toml:"external_identity_start,omitempty" json:"external_identity_start,omitempty" jsonschema:"title=External Identity Start" jsonschema_description:"Configures the rate limiter which applies to the endpoint that initializes an external identity login."`
	ExternalIdentityCallback                ServerEndpointRateLimit `koanf:"external_identity_callback" yaml:"external_identity_callback,omitempty" toml:"external_identity_callback,omitempty" json:"external_identity_callback,omitempty" jsonschema:"title=External Identity Callback" jsonschema_description:"Configures the rate limiter which applies to the redirect URI endpoint for external identity logins."`
	OpenIDConnectUserCode                   ServerEndpointRateLimit `koanf:"openid_connect_user_code" yaml:"openid_connect_user_code,omitempty" toml:"openid_connect_user_code,omitempty" json:"openid_connect_user_code,omitempty" jsonschema:"title=OpenID Connect User Code" jsonschema_description:"Configures the rate limiter which applies to the endpoint which exchanges a Device Authorization Flow user code for a consent session. Only requests which fail to exchange a user code count towards the limit."`
}

// Endpoints returns a ServerEndpointRateLimitEndpoint for every configurable rate limiter in field order.
func (r *ServerEndpointRateLimits) Endpoints() []ServerEndpointRateLimitEndpoint {
	return []ServerEndpointRateLimitEndpoint{
		{Name: "reset_password_start", Config: &r.ResetPasswordStart},
		{Name: "reset_password_finish", Config: &r.ResetPasswordFinish},
		{Name: "second_factor_totp", Config: &r.SecondFactorTOTP},
		{Name: "second_factor_duo", Config: &r.SecondFactorDuo},
		{Name: "second_factor_recovery_code", Config: &r.SecondFactorRecoveryCode},
		{Name: "mobile_credential_registration", Config: &r.MobileCredentialRegistration},
		{Name: "mobile_credential_check", Config: &r.MobileCredentialCheck},
		{Name: "mobile_credential_confirmation", Config: &r.MobileCredentialConfirmation},
		{Name: "second_factor_app", Config: &r.SecondFactorApp},
		{Name: "second_factor_app_user", Config: &r.SecondFactorAppUser},
		{Name: "second_factor_password", Config: &r.SecondFactorPassword},
		{Name: "session_elevation_start", Config: &r.SessionElevationStart, Weight: weightElevatedSessionCodeLifespan},
		{Name: "health", Config: &r.Health},
		{Name: "session_elevation_finish", Config: &r.SessionElevationFinish, Weight: weightElevatedSessionElevationLifespan},
		{Name: "openid_connect_authorization", Config: &r.OpenIDConnectAuthorization},
		{Name: "openid_connect_token", Config: &r.OpenIDConnectToken},
		{Name: "openid_connect_pushed_authorization_request", Config: &r.OpenIDConnectPushedAuthorizationRequest},
		{Name: "openid_connect_userinfo", Config: &r.OpenIDConnectUserInfo},
		{Name: "openid_connect_introspection", Config: &r.OpenIDConnectIntrospection},
		{Name: "openid_connect_revocation", Config: &r.OpenIDConnectRevocation},
		{Name: "openid_connect_end_session", Config: &r.OpenIDConnectEndSession},
		{Name: "openid_connect_check_session", Config: &r.OpenIDConnectCheckSession},
		{Name: "external_identity_start", Config: &r.ExternalIdentityStart},
		{Name: "external_identity_callback", Config: &r.ExternalIdentityCallback},
		{Name: "openid_connect_user_code", Config: &r.OpenIDConnectUserCode},
	}
}

// ServerEndpointRateLimitEndpoint describes a single endpoint rate limit of ServerEndpointRateLimits.
type ServerEndpointRateLimitEndpoint struct {
	// Name is the configuration key of the endpoint rate limit.
	Name string

	// Config is the endpoint rate limit configuration.
	Config *ServerEndpointRateLimit

	// Weight returns the duration each default bucket period is multiplied by. A nil Weight means the default bucket
	// periods are absolute durations.
	Weight func(config *Configuration) time.Duration
}

func weightElevatedSessionCodeLifespan(config *Configuration) time.Duration {
	return config.IdentityValidation.ElevatedSession.CodeLifespan
}

func weightElevatedSessionElevationLifespan(config *Configuration) time.Duration {
	return config.IdentityValidation.ElevatedSession.ElevationLifespan
}

// ServerEndpointRateLimit represents the rate limiter configuration for a single endpoint.
type ServerEndpointRateLimit struct {
	Enable   bool                            `koanf:"enable" yaml:"enable" toml:"enable" json:"enable" jsonschema:"default=true,title=Enable" jsonschema_description:"Enables the rate limiter for this endpoint."`
	IPv6Mask int                             `koanf:"ipv6_mask" yaml:"ipv6_mask,omitempty" toml:"ipv6_mask,omitempty" json:"ipv6_mask,omitempty" jsonschema:"default=64,minimum=48,maximum=128,title=IPv6 Mask" jsonschema_description:"The prefix length used to group IPv6 addresses into a single rate limit bucket."`
	Buckets  []ServerEndpointRateLimitBucket `koanf:"buckets" yaml:"buckets,omitempty" toml:"buckets,omitempty" json:"buckets,omitempty" jsonschema:"title=Buckets" jsonschema_description:"The list of rate limit buckets."`
}

const (
	// DefaultServerEndpointRateLimitIPv6Mask is the default prefix length used to group IPv6 addresses.
	DefaultServerEndpointRateLimitIPv6Mask = 64

	// MinimumServerEndpointRateLimitIPv6Mask is the minimum permitted prefix length used to group IPv6 addresses.
	MinimumServerEndpointRateLimitIPv6Mask = 48

	// MaximumServerEndpointRateLimitIPv6Mask is the maximum permitted prefix length used to group IPv6 addresses.
	MaximumServerEndpointRateLimitIPv6Mask = 128
)

// ServerEndpointRateLimitBucket represents a single rate limit bucket.
type ServerEndpointRateLimitBucket struct {
	Period   time.Duration `koanf:"period" yaml:"period,omitempty" toml:"period,omitempty" json:"period,omitempty" jsonschema:"title=Period" jsonschema_description:"The period of time this rate limit bucket applies to."`
	Requests int           `koanf:"requests" yaml:"requests" toml:"requests" json:"requests" jsonschema:"title=Requests" jsonschema_description:"The number of requests allowed in this rate limit bucket for the configured period before the rate limit kicks in."`
}

var defaultServerEndpointHealthCache = 10 * time.Second

// DefaultServerConfiguration represents the default values of the Server.
var DefaultServerConfiguration = Server{
	TLS: ServerTLS{
		ClientAuthentication: ServerTLSClientAuthenticationRequire,
	},
	Address: &AddressTCP{Address{true, false, -1, 9091, nil, &url.URL{Scheme: AddressSchemeTCP, Host: ":9091", Path: "/"}}},
	Buffers: ServerBuffers{
		Read:  4096,
		Write: 4096,
	},
	Timeouts: ServerTimeouts{
		Read:  time.Second * 6,
		Write: time.Second * 6,
		Idle:  time.Second * 30,
	},
	Endpoints: ServerEndpoints{
		Authz: map[string]ServerEndpointsAuthz{
			AuthzEndpointNameLegacy: {
				Implementation: AuthzImplementationLegacy,
				AuthnStrategies: []ServerEndpointsAuthzAuthnStrategy{
					{
						Name: AuthzStrategyHeaderLegacy,
					},
					{
						Name: AuthzStrategyHeaderCookieSession,
					},
				},
			},
			AuthzEndpointNameAuthRequest: {
				Implementation: AuthzImplementationAuthRequest,
				Headers: map[string]ServerEndpointsAuthzHeader{
					HeaderRemoteUser: {
						UserAttribute: "username",
					},
					HeaderRemoteGroups: {
						UserAttribute: "groups",
					},
					HeaderRemoteName: {
						UserAttribute: "display_name",
					},
					HeaderRemoteEmail: {
						UserAttribute: "email",
					},
				},
				AuthnStrategies: []ServerEndpointsAuthzAuthnStrategy{
					{
						Name:    AuthzStrategyHeaderAuthorization,
						Schemes: []string{SchemeBasic},
					},
					{
						Name: AuthzStrategyHeaderCookieSession,
					},
				},
			},
			AuthzEndpointNameExtAuthz: {
				Implementation: AuthzImplementationExtAuthz,
				Headers: map[string]ServerEndpointsAuthzHeader{
					HeaderRemoteUser: {
						UserAttribute: "username",
					},
					HeaderRemoteGroups: {
						UserAttribute: "groups",
					},
					HeaderRemoteName: {
						UserAttribute: "display_name",
					},
					HeaderRemoteEmail: {
						UserAttribute: "email",
					},
				},
				AuthnStrategies: []ServerEndpointsAuthzAuthnStrategy{
					{
						Name:    AuthzStrategyHeaderAuthorization,
						Schemes: []string{SchemeBasic},
					},
					{
						Name: AuthzStrategyHeaderCookieSession,
					},
				},
			},
			AuthzEndpointNameForwardAuth: {
				Implementation: AuthzImplementationForwardAuth,
				Headers: map[string]ServerEndpointsAuthzHeader{
					HeaderRemoteUser: {
						UserAttribute: "username",
					},
					HeaderRemoteGroups: {
						UserAttribute: "groups",
					},
					HeaderRemoteName: {
						UserAttribute: "display_name",
					},
					HeaderRemoteEmail: {
						UserAttribute: "email",
					},
				},
				AuthnStrategies: []ServerEndpointsAuthzAuthnStrategy{
					{
						Name:    AuthzStrategyHeaderAuthorization,
						Schemes: []string{SchemeBasic},
					},
					{
						Name: AuthzStrategyHeaderCookieSession,
					},
				},
			},
		},
		Health: ServerEndpointHealth{
			Providers: []string{ProviderNameStorage, ProviderNameCache, ProviderNameUser},
			Cache:     &defaultServerEndpointHealthCache,
		},
		RateLimits: ServerEndpointRateLimits{
			Health: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 60},
				},
			},
			ResetPasswordStart: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 10 * time.Minute, Requests: 5},
					{Period: 15 * time.Minute, Requests: 10},
					{Period: 30 * time.Minute, Requests: 15},
				},
			},
			ResetPasswordFinish: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 10},
					{Period: 2 * time.Minute, Requests: 15},
				},
			},
			SecondFactorTOTP: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 30},
					{Period: 2 * time.Minute, Requests: 40},
					{Period: 10 * time.Minute, Requests: 50},
				},
			},
			SecondFactorApp: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 10},
					{Period: 2 * time.Minute, Requests: 15},
				},
			},
			SecondFactorAppUser: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 5},
					{Period: 10 * time.Minute, Requests: 20},
				},
			},
			SecondFactorRecoveryCode: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 10},
					{Period: 2 * time.Minute, Requests: 15},
				},
			},
			MobileCredentialRegistration: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 10},
					{Period: 10 * time.Minute, Requests: 20},
				},
			},
			MobileCredentialCheck: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 30},
					{Period: 10 * time.Minute, Requests: 120},
				},
			},
			MobileCredentialConfirmation: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 10},
					{Period: 10 * time.Minute, Requests: 30},
				},
			},
			SecondFactorPassword: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 5 * time.Minute, Requests: 30},
					{Period: 60 * time.Minute, Requests: 40},
				},
			},
			SecondFactorDuo: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 10},
					{Period: 2 * time.Minute, Requests: 15},
				},
			},
			SessionElevationStart: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1, Requests: 3},   // 3 requests per 1.0x of identity_validation.elevated_session.code_lifespan.
					{Period: 2, Requests: 5},   // 5 requests per 2.0x of identity_validation.elevated_session.code_lifespan.
					{Period: 12, Requests: 15}, // 15 requests per 12.0x of identity_validation.elevated_session.code_lifespan.
				},
			},
			SessionElevationFinish: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1, Requests: 3},  // 3 requests per 1.0x of identity_validation.elevated_session.elevation_lifespan.
					{Period: 2, Requests: 5},  // 5 requests per 2.0x of identity_validation.elevated_session.elevation_lifespan.
					{Period: 6, Requests: 15}, // 15 requests per 6.0x of identity_validation.elevated_session.elevation_lifespan.
				},
			},
			OpenIDConnectAuthorization: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 10 * time.Second, Requests: 60},
					{Period: 1 * time.Minute, Requests: 200},
				},
			},
			OpenIDConnectToken: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 30},
					{Period: 2 * time.Minute, Requests: 40},
					{Period: 10 * time.Minute, Requests: 50},
					{Period: time.Hour, Requests: 100},
				},
			},
			OpenIDConnectPushedAuthorizationRequest: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 30},
					{Period: 2 * time.Minute, Requests: 40},
					{Period: 10 * time.Minute, Requests: 50},
					{Period: time.Hour, Requests: 100},
				},
			},
			OpenIDConnectUserInfo: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 30},
					{Period: 2 * time.Minute, Requests: 40},
					{Period: 10 * time.Minute, Requests: 50},
					{Period: time.Hour, Requests: 100},
				},
			},
			OpenIDConnectIntrospection: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 30},
					{Period: 2 * time.Minute, Requests: 40},
					{Period: 10 * time.Minute, Requests: 50},
					{Period: time.Hour, Requests: 100},
				},
			},
			OpenIDConnectRevocation: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 30},
					{Period: 2 * time.Minute, Requests: 40},
					{Period: 10 * time.Minute, Requests: 50},
					{Period: time.Hour, Requests: 100},
				},
			},
			OpenIDConnectEndSession: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 30},
					{Period: 2 * time.Minute, Requests: 40},
					{Period: 10 * time.Minute, Requests: 50},
					{Period: time.Hour, Requests: 100},
				},
			},
			OpenIDConnectCheckSession: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 30},
					{Period: 2 * time.Minute, Requests: 40},
					{Period: 10 * time.Minute, Requests: 50},
					{Period: time.Hour, Requests: 100},
				},
			},
			ExternalIdentityStart: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 10},
					{Period: 10 * time.Minute, Requests: 30},
					{Period: time.Hour, Requests: 60},
				},
			},
			ExternalIdentityCallback: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 20},
					{Period: 10 * time.Minute, Requests: 60},
					{Period: time.Hour, Requests: 120},
				},
			},
			OpenIDConnectUserCode: ServerEndpointRateLimit{
				Buckets: []ServerEndpointRateLimitBucket{
					{Period: 1 * time.Minute, Requests: 5},
					{Period: 10 * time.Minute, Requests: 10},
					{Period: time.Hour, Requests: 20},
				},
			},
		},
	},
}
