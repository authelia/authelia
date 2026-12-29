// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package schema

import (
	"crypto/rsa"
	"net"
	"net/url"
	"time"

	"github.com/iancoleman/orderedmap"

	"github.com/authelia/jsonschema"
)

// IdentityProviders represents the Identity Providers configuration for Authelia.
type IdentityProviders struct {
	OIDC *IdentityProvidersOpenIDConnect `koanf:"oidc" yaml:"oidc,omitempty" toml:"oidc,omitempty" json:"oidc,omitempty" jsonschema:"title=OpenID Connect 1.0" jsonschema_description:"OpenID Connect 1.0 configuration."`
}

// IdentityProvidersOpenIDConnect represents the configuration for OpenID Connect 1.0.
type IdentityProvidersOpenIDConnect struct {
	HMACSecret  string `koanf:"hmac_secret" yaml:"hmac_secret,omitempty" toml:"hmac_secret,omitempty" json:"hmac_secret,omitempty" jsonschema:"title=HMAC Secret" jsonschema_description:"The HMAC Secret used to sign Access Tokens."`
	JSONWebKeys []JWK  `koanf:"jwks" yaml:"jwks,omitempty" toml:"jwks,omitempty" json:"jwks,omitempty" jsonschema:"title=Issuer JSON Web Keys" jsonschema_description:"The JWK's which are to be used to sign various objects like ID Tokens."`

	EnableClientDebugMessages bool `koanf:"enable_client_debug_messages" yaml:"enable_client_debug_messages" toml:"enable_client_debug_messages" json:"enable_client_debug_messages" jsonschema:"default=false,title=Enable Client Debug Messages" jsonschema_description:"Enables additional debug messages for clients."`
	MinimumParameterEntropy   int  `koanf:"minimum_parameter_entropy" yaml:"minimum_parameter_entropy" toml:"minimum_parameter_entropy" json:"minimum_parameter_entropy" jsonschema:"default=8,minimum=-1,title=Minimum Parameter Entropy" jsonschema_description:"The minimum entropy of the nonce parameter."`

	EnforcePKCE              string `koanf:"enforce_pkce" yaml:"enforce_pkce,omitempty" toml:"enforce_pkce,omitempty" json:"enforce_pkce,omitempty" jsonschema:"default=public_clients_only,enum=public_clients_only,enum=never,enum=always,title=Enforce PKCE" jsonschema_description:"Controls enforcement of the use of Proof Key for Code Exchange on all clients."`
	EnablePKCEPlainChallenge bool   `koanf:"enable_pkce_plain_challenge" yaml:"enable_pkce_plain_challenge" toml:"enable_pkce_plain_challenge" json:"enable_pkce_plain_challenge" jsonschema:"default=false,title=Enable PKCE Plain Challenge" jsonschema_description:"Enables use of the discouraged plain Proof Key for Code Exchange challenges."`

	EnableJWTAccessTokenStatelessIntrospection bool `koanf:"enable_jwt_access_token_stateless_introspection" yaml:"enable_jwt_access_token_stateless_introspection" toml:"enable_jwt_access_token_stateless_introspection" json:"enable_jwt_access_token_stateless_introspection" jsonschema:"title=Enable JWT Access Token Stateless Introspection" jsonschema_description:"Allows the use of stateless introspection of JWT Access Tokens which is not recommended."`

	DiscoverySignedResponseAlg   string `koanf:"discovery_signed_response_alg" yaml:"discovery_signed_response_alg,omitempty" toml:"discovery_signed_response_alg,omitempty" json:"discovery_signed_response_alg,omitempty" jsonschema:"default=none,enum=,enum=none,enum=RS256,enum=RS384,enum=RS512,enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=Ed25519,enum=EdDSA,enum=ML-DSA-44,enum=ML-DSA-65,enum=ML-DSA-87,title=Discovery Response Signing Algorithm" jsonschema_description:"The Algorithm this provider uses to sign the Discovery and Metadata Document responses. The Edwards-curve identifier 'EdDSA' is also accepted for compatibility with RFC 8037, however RFC 9864 deprecates it in favor of 'Ed25519' which is recommended instead."`
	DiscoverySignedResponseKeyID string `koanf:"discovery_signed_response_key_id" yaml:"discovery_signed_response_key_id,omitempty" toml:"discovery_signed_response_key_id,omitempty" json:"discovery_signed_response_key_id,omitempty" jsonschema:"title=Discovery Response Signing Key ID" jsonschema_description:"The Key ID this provider uses to sign the Discovery and Metadata Document responses (overrides the 'discovery_signed_response_alg')."`

	AudienceStrategy string `koanf:"audience_strategy" yaml:"audience_strategy,omitempty" toml:"audience_strategy,omitempty" json:"audience_strategy,omitempty" jsonschema:"default=exact,enum=exact,enum=wildcard,title=Audience Strategy" jsonschema_description:"The strategy used to match requested audience values against the audience values a client is permitted to request."`
	ResourceStrategy string `koanf:"resource_strategy" yaml:"resource_strategy,omitempty" toml:"resource_strategy,omitempty" json:"resource_strategy,omitempty" jsonschema:"default=exact,enum=exact,enum=prefix,enum=wildcard,title=Resource Strategy" jsonschema_description:"The strategy used to match requested resource indicators against the resource values a client is permitted to request."`

	EnableClientAssertionLegacyAudience bool `koanf:"enable_client_assertion_legacy_audience" yaml:"enable_client_assertion_legacy_audience" toml:"enable_client_assertion_legacy_audience" json:"enable_client_assertion_legacy_audience" jsonschema:"default=false,title=Enable Client Assertion Legacy Audience" jsonschema_description:"Allows JWT client authentication assertions to use the endpoint URL or carry multiple audience values instead of requiring the issuer identifier as the sole audience value."`

	EnableRSA15KeyManagement                bool `koanf:"enable_rsa1_5_key_management" yaml:"enable_rsa1_5_key_management" toml:"enable_rsa1_5_key_management" json:"enable_rsa1_5_key_management" jsonschema:"default=false,title=Enable RSA1_5 Key Management" jsonschema_description:"Permits the RSA1_5 JWE key management algorithm which is vulnerable to padding oracle attacks."`
	EnableAccessTokenURIQueryParameter      bool `koanf:"enable_access_token_uri_query_parameter" yaml:"enable_access_token_uri_query_parameter" toml:"enable_access_token_uri_query_parameter" json:"enable_access_token_uri_query_parameter" jsonschema:"default=false,title=Enable Access Token URI Query Parameter" jsonschema_description:"Permits Bearer Access Tokens to be sent in the 'access_token' URI query parameter."`
	EnableDeviceCodeVerificationURIComplete bool `koanf:"enable_device_code_verification_uri_complete" yaml:"enable_device_code_verification_uri_complete" toml:"enable_device_code_verification_uri_complete" json:"enable_device_code_verification_uri_complete" jsonschema:"default=false,title=Enable Device Code Verification URI Complete" jsonschema_description:"Includes the 'verification_uri_complete' which embeds the user code in the Device Authorization Response."`

	SpecialUseAddressGuard IdentityProvidersOpenIDConnectSpecialUseAddressGuard `koanf:"special_use_address_guard" yaml:"special_use_address_guard,omitempty" toml:"special_use_address_guard,omitempty" json:"special_use_address_guard,omitempty" jsonschema:"title=Special Use Address Guard" jsonschema_description:"Configuration options for the guard which refuses connections to special-use addresses such as loopback and private addresses when fetching client supplied locations."`

	SecurityProfile string `koanf:"security_profile" yaml:"security_profile" toml:"security_profile" json:"security_profile" jsonschema:"default=none,enum=none,enum=fapi1_baseline,enum=fapi1_advanced,enum=fapi2,title=Security Profile" jsonschema_description:"The security profile clients are held to by default, which a client may override."`

	RequirePushedAuthorizationRequests            bool `koanf:"require_pushed_authorization_requests" yaml:"require_pushed_authorization_requests" toml:"require_pushed_authorization_requests" json:"require_pushed_authorization_requests" jsonschema:"title=Require Pushed Authorization Requests" jsonschema_description:"Requires Pushed Authorization Requests for all clients for this Issuer."`
	RequirePushedAuthorizationRequestsRedirectURI bool `koanf:"require_pushed_authorization_requests_redirect_uri" yaml:"require_pushed_authorization_requests_redirect_uri" toml:"require_pushed_authorization_requests_redirect_uri" json:"require_pushed_authorization_requests_redirect_uri" jsonschema:"default=false,title=Require Pushed Authorization Requests Redirect URI" jsonschema_description:"Requires the redirect_uri parameter in every Pushed Authorization Request for this Issuer, even when the client has only one registered redirect URI."`
	RequireSignedRequestObject                    bool `koanf:"require_signed_request_object" yaml:"require_signed_request_object" toml:"require_signed_request_object" json:"require_signed_request_object" jsonschema:"default=false,title=Require Signed Request Object" jsonschema_description:"Requires all authorization requests for all clients for this Issuer be provided as a signed Request Object."`

	CORS IdentityProvidersOpenIDConnectCORS `koanf:"cors" yaml:"cors,omitempty" toml:"cors,omitempty" json:"cors,omitempty" jsonschema:"title=CORS" jsonschema_description:"Configuration options for Cross-Origin Request Sharing."`

	BackChannelLogout IdentityProvidersOpenIDConnectBackChannelLogout `koanf:"backchannel_logout" yaml:"backchannel_logout,omitempty" toml:"backchannel_logout,omitempty" json:"backchannel_logout,omitempty" jsonschema:"title=Back-Channel Logout" jsonschema_description:"Configuration options for OpenID Connect Back-Channel Logout 1.0."`

	SessionManagement IdentityProvidersOpenIDConnectSessionManagement `koanf:"session_management" yaml:"session_management,omitempty" toml:"session_management,omitempty" json:"session_management,omitempty" jsonschema:"title=Session Management" jsonschema_description:"Configuration options for OpenID Connect Session Management 1.0."`

	Clients []IdentityProvidersOpenIDConnectClient `koanf:"clients" yaml:"clients,omitempty" toml:"clients,omitempty" json:"clients,omitempty" jsonschema:"title=Clients" jsonschema_description:"OpenID Connect 1.0 clients registry."`

	AuthorizationPolicies map[string]IdentityProvidersOpenIDConnectPolicy       `koanf:"authorization_policies" yaml:"authorization_policies,omitempty" toml:"authorization_policies,omitempty" json:"authorization_policies,omitempty" jsonschema:"title=Authorization Policies" jsonschema_description:"Custom client authorization policies."`
	Lifespans             IdentityProvidersOpenIDConnectLifespans               `koanf:"lifespans" yaml:"lifespans,omitempty" toml:"lifespans,omitempty" json:"lifespans,omitempty" jsonschema:"title=Lifespans" jsonschema_description:"Token lifespans configuration."`
	ClaimsPolicies        map[string]IdentityProvidersOpenIDConnectClaimsPolicy `koanf:"claims_policies" yaml:"claims_policies,omitempty" toml:"claims_policies,omitempty" json:"claims_policies,omitempty" jsonschema:"title=Claims Policies" jsonschema_description:"The dictionary of claims policies which can be applied to clients."`
	Scopes                map[string]IdentityProvidersOpenIDConnectScope        `koanf:"scopes" yaml:"scopes,omitempty" toml:"scopes,omitempty" json:"scopes,omitempty" jsonschema:"title=Scopes" jsonschema_description:"List of custom scopes."`

	TokenExchange IdentityProvidersOpenIDConnectTokenExchange `koanf:"token_exchange" yaml:"token_exchange,omitempty" toml:"token_exchange,omitempty" json:"token_exchange,omitempty" jsonschema:"title=Token Exchange" jsonschema_description:"Token Exchange configuration."`
	DPoP          IdentityProvidersOpenIDConnectDPoP          `koanf:"dpop" yaml:"dpop,omitempty" toml:"dpop,omitempty" json:"dpop,omitempty" jsonschema:"title=DPoP" jsonschema_description:"Demonstrating Proof of Possession configuration"`
	MTLS          IdentityProvidersOpenIDConnectMTLS          `koanf:"mtls" yaml:"mtls,omitempty" toml:"mtls,omitempty" json:"mtls,omitempty" jsonschema:"title=Mutual TLS" jsonschema_description:"RFC8705 Mutual-TLS client authentication and certificate-bound access token configuration"`

	IdentityAssertionAuthorizationGrant IdentityProvidersOpenIDConnectIDJAG `koanf:"identity_assertion_authorization_grant" yaml:"identity_assertion_authorization_grant,omitempty" toml:"identity_assertion_authorization_grant,omitempty" json:"identity_assertion_authorization_grant,omitempty" jsonschema:"title=Identity Assertion Authorization Grant" jsonschema_description:"Identity Assertion JWT Authorization Grant (ID-JAG) configuration."`

	Discovery IdentityProvidersOpenIDConnectDiscovery `yaml:"-" toml:"-" json:"-"` // MetaData value. Not configurable by users.

	IssuerCertificateChain X509CertificateChain `koanf:"issuer_certificate_chain" yaml:"issuer_certificate_chain,omitempty" toml:"issuer_certificate_chain,omitempty" json:"issuer_certificate_chain,omitempty" jsonschema:"title=Issuer Certificate Chain,deprecated" jsonschema_description:"The Issuer Certificate Chain with an RSA Public Key used to sign ID Tokens."`
	IssuerPrivateKey       *rsa.PrivateKey      `koanf:"issuer_private_key" yaml:"issuer_private_key,omitempty" toml:"issuer_private_key,omitempty" json:"issuer_private_key,omitempty" jsonschema:"title=Issuer Private Key,deprecated" jsonschema_description:"The Issuer Private Key with an RSA Private Key used to sign ID Tokens."`
}

// IdentityProvidersOpenIDConnectMTLS represents the RFC8705 Mutual-TLS configuration.
type IdentityProvidersOpenIDConnectMTLS struct {
	Enabled                   bool                                              `koanf:"enabled" yaml:"enabled,omitempty" toml:"enabled,omitempty" json:"enabled,omitempty" jsonschema:"title=Enabled" jsonschema_description:"Determines if the Issuer has enabled Mutual-TLS client authentication and certificate-bound access tokens."`
	Enforced                  bool                                              `koanf:"enforced" yaml:"enforced,omitempty" toml:"enforced,omitempty" json:"enforced,omitempty" jsonschema:"title=Enforced" jsonschema_description:"Determines if the Issuer requires certificate-bound access tokens for all clients."`
	StrictRefreshTokenBinding bool                                              `koanf:"strict_refresh_token_binding" yaml:"strict_refresh_token_binding,omitempty" toml:"strict_refresh_token_binding,omitempty" json:"strict_refresh_token_binding,omitempty" jsonschema:"title=Strict Refresh Token Binding,default=false" jsonschema_description:"Determines if the certificate-bound Refresh Tokens of confidential clients may only be redeemed with the certificate they are bound to."`
	Implementation            string                                            `koanf:"implementation" yaml:"implementation,omitempty" toml:"implementation,omitempty" json:"implementation,omitempty" jsonschema:"enum=,enum=rfc9440,enum=nginx,enum=envoy,enum=caddy,enum=traefik,enum=haproxy,title=Implementation" jsonschema_description:"The TLS terminating proxy implementation which forwards the client certificate in headers."`
	TrustAnchors              X509CertificateChain                              `koanf:"trust_anchors" yaml:"trust_anchors,omitempty" toml:"trust_anchors,omitempty" json:"trust_anchors,omitempty" jsonschema:"title=Trust Anchors" jsonschema_description:"The PEM encoded certificates trusted to issue client certificates for the tls_client_auth method."`
	Intermediates             X509CertificateChain                              `koanf:"intermediates" yaml:"intermediates,omitempty" toml:"intermediates,omitempty" json:"intermediates,omitempty" jsonschema:"title=Intermediates" jsonschema_description:"The PEM encoded intermediate certificates used to build client certificate chains for the tls_client_auth method."`
	EndpointAliases           []IdentityProvidersOpenIDConnectMTLSEndpointAlias `koanf:"endpoint_aliases" yaml:"endpoint_aliases,omitempty" toml:"endpoint_aliases,omitempty" json:"endpoint_aliases,omitempty" jsonschema:"title=Endpoint Aliases" jsonschema_description:"The mutual TLS endpoint aliases advertised for specific issuers."`
}

// IdentityProvidersOpenIDConnectMTLSEndpointAlias represents a Mutual-TLS endpoint alias.
type IdentityProvidersOpenIDConnectMTLSEndpointAlias struct {
	Issuer *url.URL `koanf:"issuer" yaml:"issuer,omitempty" toml:"issuer,omitempty" json:"issuer,omitempty" jsonschema:"title=Issuer" jsonschema_description:"The issuer the alias applies to."`
	URL    *url.URL `koanf:"url" yaml:"url,omitempty" toml:"url,omitempty" json:"url,omitempty" jsonschema:"title=URL" jsonschema_description:"The base URL of the alias which is served by a listener requesting client certificates."`
}

// IdentityProvidersOpenIDConnectDPoP represents the DPoP configuration.
type IdentityProvidersOpenIDConnectDPoP struct {
	Enabled        bool          `koanf:"enabled" yaml:"enabled,omitempty" toml:"enabled,omitempty" json:"enabled,omitempty" jsonschema:"title=Enabled" jsonschema_description:"Determines if the Issuer has enabled DPoP usage."`
	Enforced       bool          `koanf:"enforced" yaml:"enforced,omitempty" toml:"enforced,omitempty" json:"enforced,omitempty" jsonschema:"title=Enforced" jsonschema_description:"Determines if the Issuer enforces DPoP usage."`
	KeyBinding     bool          `koanf:"key_binding" yaml:"key_binding,omitempty" toml:"key_binding,omitempty" json:"key_binding,omitempty" jsonschema:"title=Key Binding" jsonschema_description:"Determines if the Issuer has enabled OpenID Connect Key Binding 1.0 usage."`
	NonceEnforced  bool          `koanf:"nonce_enforced" yaml:"nonce_enforced,omitempty" toml:"nonce_enforced,omitempty" json:"nonce_enforced,omitempty" jsonschema:"title=Nonce Enforced" jsonschema_description:"Determines if the Issuer enforces DPoP nonce usage."`
	NonceStateless bool          `koanf:"nonce_stateless" yaml:"nonce_stateless,omitempty" toml:"nonce_stateless,omitempty" json:"nonce_stateless,omitempty" jsonschema:"title=Nonce Stateless,default=false" jsonschema_description:"Determines if the Issuer DPoP nonces carry the time at the server and are authenticated with a key derived from the HMAC secret rather than being stored."`
	NonceLifespan  time.Duration `koanf:"nonce_lifespan" yaml:"nonce_lifespan,omitempty" toml:"nonce_lifespan,omitempty" json:"nonce_lifespan,omitempty" jsonschema:"title=Nonce Lifespan" jsonschema_description:"Determines the Issuer DPoP nonce lifespans."`
	ProofLifespan  time.Duration `koanf:"proof_lifespan" yaml:"proof_lifespan,omitempty" toml:"proof_lifespan,omitempty" json:"proof_lifespan,omitempty" jsonschema:"title=Proof Lifespan" jsonschema_description:"Determines how long after the issued at time a DPoP proof remains valid."`
	ClockSkew      time.Duration `koanf:"clock_skew" yaml:"clock_skew,omitempty" toml:"clock_skew,omitempty" json:"clock_skew,omitempty" jsonschema:"title=Proof Clock Skew" jsonschema_description:"Determines the Issuer DPoP policy surrounding which proofs are accepted based on the time they were issued."`

	StrictRefreshTokenBinding bool     `koanf:"strict_refresh_token_binding" yaml:"strict_refresh_token_binding,omitempty" toml:"strict_refresh_token_binding,omitempty" json:"strict_refresh_token_binding,omitempty" jsonschema:"title=Strict Refresh Token Binding,default=false" jsonschema_description:"Determines if the DPoP bound Refresh Tokens of confidential clients may only be redeemed with a proof for the key they are bound to, rather than being re-bound to the key of the presented proof."`
	AllowedAlgorithms         []string `koanf:"allowed_algorithms" yaml:"allowed_algorithms,omitempty" toml:"allowed_algorithms,omitempty" json:"allowed_algorithms,omitempty" jsonschema:"enum=RS256,enum=RS384,enum=RS512,enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=Ed25519,enum=EdDSA,enum=ML-DSA-44,enum=ML-DSA-65,enum=ML-DSA-87,uniqueItems,title=Allowed Algorithms" jsonschema_description:"The JWS algorithms a DPoP proof may be signed with."`
}

// IdentityProvidersOpenIDConnectClaimsPolicy represents the claims policy configuration.
type IdentityProvidersOpenIDConnectClaimsPolicy struct {
	IDToken     []string `koanf:"id_token" yaml:"id_token,omitempty" toml:"id_token,omitempty" json:"id_token,omitempty" jsonschema:"title=ID Token" jsonschema_description:"The list of claims to automatically apply to an ID Token in addition to the specified ID Token Claims."`
	AccessToken []string `koanf:"access_token" yaml:"access_token,omitempty" toml:"access_token,omitempty" json:"access_token,omitempty" jsonschema:"title=Access Token" jsonschema_description:"The list of claims to automatically apply to an Access Token in addition to the specified Access Token Claims."`

	IDTokenAudienceMode string `koanf:"id_token_audience_mode" yaml:"id_token_audience_mode,omitempty" toml:"id_token_audience_mode,omitempty" json:"id_token_audience_mode,omitempty" jsonschema:"default=specification,title=ID Token Audience Mode,enum=specification,enum=experimental-merged" jsonschema_description:"Sets the mode for ID Token audience derivation for clients that use this policy."`

	CustomClaims IdentityProvidersOpenIDConnectCustomClaims `koanf:"custom_claims" yaml:"custom_claims,omitempty" toml:"custom_claims,omitempty" json:"custom_claims,omitempty" jsonschema:"title=Custom Claims" jsonschema_description:"The custom claims available in this policy in addition to the Standard Claims."`
}

// IdentityProvidersOpenIDConnectCustomClaims represents the custom claims configuration.
type IdentityProvidersOpenIDConnectCustomClaims map[string]IdentityProvidersOpenIDConnectCustomClaim

// GetCustomClaimByName returns the custom claim with the given name.
func (c IdentityProvidersOpenIDConnectCustomClaims) GetCustomClaimByName(name string) IdentityProvidersOpenIDConnectCustomClaim {
	for _, properties := range c {
		if properties.Name == name {
			return properties
		}
	}

	return IdentityProvidersOpenIDConnectCustomClaim{}
}

// IdentityProvidersOpenIDConnectCustomClaim represents a single custom claim configuration.
type IdentityProvidersOpenIDConnectCustomClaim struct {
	Name      string `koanf:"name" yaml:"name" toml:"name,omitempty" json:"name,omitempty" jsonschema:"title=Name" jsonschema_description:"The name of claim."`
	Attribute string `koanf:"attribute" yaml:"attribute,omitempty" toml:"attribute,omitempty" json:"attribute,omitempty" jsonschema:"title=Attribute" jsonschema_description:"The attribute that populates this claim."`
}

// IdentityProvidersOpenIDConnectScope represents a single custom scope configuration.
type IdentityProvidersOpenIDConnectScope struct {
	Claims []string `koanf:"claims" yaml:"claims,omitempty" toml:"claims,omitempty" json:"claims,omitempty" jsonschema:"title=Claims" jsonschema_description:"The list of claims that this scope includes. When this scope is used by a client the clients claim policy must satisfy every claim."`
}

// IdentityProvidersOpenIDConnectPolicy configuration for OpenID Connect 1.0 authorization policies.
type IdentityProvidersOpenIDConnectPolicy struct {
	DefaultPolicy string `koanf:"default_policy" yaml:"default_policy,omitempty" toml:"default_policy,omitempty" json:"default_policy,omitempty" jsonschema:"enum=one_factor,enum=two_factor,enum=deny,title=Default Policy" jsonschema_description:"The default policy action for this policy."`

	Rules []IdentityProvidersOpenIDConnectPolicyRule `koanf:"rules" yaml:"rules,omitempty" toml:"rules,omitempty" json:"rules,omitempty" jsonschema:"title=Rules" jsonschema_description:"The list of rules for this policy."`
}

// IdentityProvidersOpenIDConnectPolicyRule configuration for OpenID Connect 1.0 authorization policies rules.
type IdentityProvidersOpenIDConnectPolicyRule struct {
	Policy   string                    `koanf:"policy" yaml:"policy,omitempty" toml:"policy,omitempty" json:"policy,omitempty" jsonschema:"enum=one_factor,enum=two_factor,enum=deny,title=Policy" jsonschema_description:"The policy to apply to this rule."`
	Subjects AccessControlRuleSubjects `koanf:"subject" yaml:"subject,omitempty" toml:"subject,omitempty" json:"subject,omitempty" jsonschema:"title=Subject" jsonschema_description:"Subject criteria of the Authorization for this rule to be a match."`
	Networks []*net.IPNet              `koanf:"networks" yaml:"networks,omitempty" toml:"networks,omitempty" json:"networks,omitempty" jsonschema:"title=Networks" jsonschema_description:"Networks criteria of the Authorization for this rule to be a match."`
}

// IdentityProvidersOpenIDConnectDiscovery is information discovered during validation reused for the discovery handlers.
type IdentityProvidersOpenIDConnectDiscovery struct {
	Claims                           []string
	Scopes                           []string
	AuthorizationPolicies            []string
	Lifespans                        []string
	DefaultSigKeyIDs                 map[string]string
	DefaultEncKeyIDs                 map[string]string
	DefaultKeyID                     string
	ResponseObjectSigningKeyIDs      []string
	ResponseObjectEncryptionKeyIDs   []string
	ResponseObjectSigningAlgs        []string
	ResponseObjectEncryptionAlgs     []string
	RequestObjectSigningAlgs         []string
	JWTResponseAccessTokens          bool
	BearerAuthorization              bool
	ClientSecretPlainText            bool
	ResponseObjectSymmetricSigEncAlg bool
	RequestObjectSymmetricSigEncAlg  bool
}

// IdentityProvidersOpenIDConnectLifespans represents the token lifespan configuration.
type IdentityProvidersOpenIDConnectLifespans struct {
	IdentityProvidersOpenIDConnectLifespanToken `koanf:",squash" yaml:",inline"`

	DeviceCode                 time.Duration `koanf:"device_code" yaml:"device_code,omitempty" toml:"device_code,omitempty" json:"device_code,omitempty" jsonschema:"default=10 minutes,title=Device Code Lifespan" jsonschema_description:"The duration an Device Code is valid for."`
	RefreshTokenMaximum        time.Duration `koanf:"refresh_token_maximum" yaml:"refresh_token_maximum,omitempty" toml:"refresh_token_maximum,omitempty" json:"refresh_token_maximum,omitempty" jsonschema:"default=90 days,title=Refresh Token Maximum Lifespan" jsonschema_description:"The maximum duration after the first Refresh Token of a grant is issued beyond which no Refresh Token of the grant may expire. A value of 0 uses the default value and a negative value applies no limit."`
	RefreshTokenGracePeriod    time.Duration `koanf:"refresh_token_grace_period" yaml:"refresh_token_grace_period,omitempty" toml:"refresh_token_grace_period,omitempty" json:"refresh_token_grace_period,omitempty" jsonschema:"default=0 seconds,title=Refresh Token Grace Period" jsonschema_description:"The duration a rotated Refresh Token remains redeemable after it is first redeemed. A value of 0 disables the grace period."`
	PushedAuthorizationRequest time.Duration `koanf:"pushed_authorization_request" yaml:"pushed_authorization_request,omitempty" toml:"pushed_authorization_request,omitempty" json:"pushed_authorization_request,omitempty" jsonschema:"default=5 minutes,title=Pushed Authorization Request Lifespan" jsonschema_description:"The duration a Pushed Authorization Request is valid for, which includes the time the user takes to sign in."`
	JWTSecuredAuthorization    time.Duration `koanf:"jwt_secured_authorization" yaml:"jwt_secured_authorization,omitempty" toml:"jwt_secured_authorization,omitempty" json:"jwt_secured_authorization,omitempty" jsonschema:"default=5 minutes,title=JARM" jsonschema_description:"Allows tuning the token lifespan for the JWT Secured Authorization Response Modes (JARM)."`

	Custom map[string]IdentityProvidersOpenIDConnectLifespan `koanf:"custom" yaml:"custom,omitempty" toml:"custom,omitempty" json:"custom,omitempty" jsonschema:"title=Custom Lifespans" jsonschema_description:"Allows creating custom lifespans to be used by individual clients."`
}

// IdentityProvidersOpenIDConnectLifespan allows tuning the lifespans for OpenID Connect 1.0 issued tokens.
type IdentityProvidersOpenIDConnectLifespan struct {
	IdentityProvidersOpenIDConnectLifespanToken `koanf:",squash" yaml:",inline"`

	DeviceCode              time.Duration `koanf:"device_code" yaml:"device_code,omitempty" toml:"device_code,omitempty" json:"device_code,omitempty" jsonschema:"default=10 minutes,title=Device Code Lifespan" jsonschema_description:"The duration an Device Code is valid for."`
	RefreshTokenMaximum     time.Duration `koanf:"refresh_token_maximum" yaml:"refresh_token_maximum,omitempty" toml:"refresh_token_maximum,omitempty" json:"refresh_token_maximum,omitempty" jsonschema:"title=Refresh Token Maximum Lifespan" jsonschema_description:"The maximum duration after the first Refresh Token of a grant is issued beyond which no Refresh Token of the grant may expire. A value of 0 uses the global value and a negative value applies no limit."`
	RefreshTokenGracePeriod time.Duration `koanf:"refresh_token_grace_period" yaml:"refresh_token_grace_period,omitempty" toml:"refresh_token_grace_period,omitempty" json:"refresh_token_grace_period,omitempty" jsonschema:"title=Refresh Token Grace Period" jsonschema_description:"The duration a rotated Refresh Token remains redeemable after it is first redeemed. A value of 0 uses the global value and a negative value disables the grace period."`

	Grants IdentityProvidersOpenIDConnectLifespanGrants `koanf:"grants" yaml:"grants,omitempty" toml:"grants,omitempty" json:"grants,omitempty" jsonschema:"title=Grant Types" jsonschema_description:"Allows tuning the token lifespans for individual grant types."`
}

// IdentityProvidersOpenIDConnectLifespanGrants allows tuning the lifespans for each grant type.
type IdentityProvidersOpenIDConnectLifespanGrants struct {
	AuthorizeCode     IdentityProvidersOpenIDConnectLifespanToken `koanf:"authorize_code" yaml:"authorize_code,omitempty" toml:"authorize_code,omitempty" json:"authorize_code,omitempty" jsonschema:"title=Authorize Code Grant" jsonschema_description:"Allows tuning the token lifespans for the authorize code grant."`
	DeviceCode        IdentityProvidersOpenIDConnectLifespanToken `koanf:"device_code" yaml:"device_code,omitempty" toml:"device_code,omitempty" json:"device_code,omitempty" jsonschema:"title=Device Code Grant" jsonschema_description:"Allows tuning the token lifespans for the device code grant."`
	Implicit          IdentityProvidersOpenIDConnectLifespanToken `koanf:"implicit" yaml:"implicit,omitempty" toml:"implicit,omitempty" json:"implicit,omitempty" jsonschema:"title=Implicit Grant" jsonschema_description:"Allows tuning the token lifespans for the implicit flow and grant."`
	ClientCredentials IdentityProvidersOpenIDConnectLifespanToken `koanf:"client_credentials" yaml:"client_credentials,omitempty" toml:"client_credentials,omitempty" json:"client_credentials,omitempty" jsonschema:"title=Client Credentials Grant" jsonschema_description:"Allows tuning the token lifespans for the client credentials grant."`
	RefreshToken      IdentityProvidersOpenIDConnectLifespanToken `koanf:"refresh_token" yaml:"refresh_token,omitempty" toml:"refresh_token,omitempty" json:"refresh_token,omitempty" jsonschema:"title=Refresh Token Grant" jsonschema_description:"Allows tuning the token lifespans for the refresh token grant."`
	JWTBearer         IdentityProvidersOpenIDConnectLifespanToken `koanf:"jwt_bearer" yaml:"jwt_bearer,omitempty" toml:"jwt_bearer,omitempty" json:"jwt_bearer,omitempty" jsonschema:"title=JWT Bearer Grant" jsonschema_description:"Allows tuning the token lifespans for the JWT bearer grant."`
	TokenExchange     IdentityProvidersOpenIDConnectLifespanToken `koanf:"token_exchange" yaml:"token_exchange,omitempty" toml:"token_exchange,omitempty" json:"token_exchange,omitempty" jsonschema:"title=Token Exchange Grant" jsonschema_description:"Allows tuning the token lifespans for the token exchange grant."`
}

// IdentityProvidersOpenIDConnectLifespanToken allows tuning the lifespans for each token type.
type IdentityProvidersOpenIDConnectLifespanToken struct {
	AccessToken   time.Duration `koanf:"access_token" yaml:"access_token,omitempty" toml:"access_token,omitempty" json:"access_token,omitempty" jsonschema:"default=60 minutes,title=Access Token Lifespan" jsonschema_description:"The duration an Access Token is valid for."`
	RefreshToken  time.Duration `koanf:"refresh_token" yaml:"refresh_token,omitempty" toml:"refresh_token,omitempty" json:"refresh_token,omitempty" jsonschema:"default=90 minutes,title=Refresh Token Lifespan" jsonschema_description:"The duration a Refresh Token is valid for."`
	IDToken       time.Duration `koanf:"id_token" yaml:"id_token,omitempty" toml:"id_token,omitempty" json:"id_token,omitempty" jsonschema:"default=60 minutes,title=ID Token Lifespan" jsonschema_description:"The duration an ID Token is valid for."`
	AuthorizeCode time.Duration `koanf:"authorize_code" yaml:"authorize_code,omitempty" toml:"authorize_code,omitempty" json:"authorize_code,omitempty" jsonschema:"default=1 minute,title=Authorize Code Lifespan" jsonschema_description:"The duration an Authorization Code is valid for."`
}

// IdentityProvidersOpenIDConnectTokenExchange represents the global OAuth 2.0 Token Exchange configuration.
type IdentityProvidersOpenIDConnectTokenExchange struct {
	MaxActorChainDepth int `koanf:"max_actor_chain_depth" yaml:"max_actor_chain_depth,omitempty" toml:"max_actor_chain_depth,omitempty" json:"max_actor_chain_depth,omitempty" jsonschema:"default=8,minimum=1,title=Maximum Actor Chain Depth" jsonschema_description:"The maximum depth of the nested 'act' claim chain permitted in a Token Exchange."`

	TokenTypes                []string                                        `koanf:"token_types" yaml:"token_types,omitempty" toml:"token_types,omitempty" json:"token_types,omitempty" jsonschema:"enum=urn:ietf:params:oauth:token-type:access_token,enum=urn:ietf:params:oauth:token-type:refresh_token,enum=urn:ietf:params:oauth:token-type:id_token,enum=urn:ietf:params:oauth:token-type:txn_token,enum=urn:ietf:params:oauth:token-type:id-jag,uniqueItems,title=Token Types" jsonschema_description:"The token types the Token Exchange grant is enabled for."`
	DefaultRequestedTokenType string                                          `koanf:"default_requested_token_type" yaml:"default_requested_token_type,omitempty" toml:"default_requested_token_type,omitempty" json:"default_requested_token_type,omitempty" jsonschema:"default=urn:ietf:params:oauth:token-type:access_token,enum=urn:ietf:params:oauth:token-type:access_token,enum=urn:ietf:params:oauth:token-type:id_token,title=Default Requested Token Type" jsonschema_description:"The token type issued when a Token Exchange request omits the 'requested_token_type' parameter."`
	TransactionTokens         IdentityProvidersOpenIDConnectTransactionTokens `koanf:"transaction_tokens" yaml:"transaction_tokens,omitempty" toml:"transaction_tokens,omitempty" json:"transaction_tokens,omitempty" jsonschema:"title=Transaction Tokens" jsonschema_description:"Transaction Token configuration for the Token Exchange grant."`
}

// IdentityProvidersOpenIDConnectTransactionTokens represents the Transaction Token configuration of the OAuth 2.0 Token Exchange.
type IdentityProvidersOpenIDConnectTransactionTokens struct {
	TrustDomain           string                                                     `koanf:"trust_domain" yaml:"trust_domain,omitempty" toml:"trust_domain,omitempty" json:"trust_domain,omitempty" jsonschema:"title=Trust Domain" jsonschema_description:"The trust domain the Transaction Tokens are issued for, which must be supplied as the 'audience' of the request."`
	Issuer                string                                                     `koanf:"issuer" yaml:"issuer,omitempty" toml:"issuer,omitempty" json:"issuer,omitempty" jsonschema:"title=Issuer" jsonschema_description:"The issuer claim value of issued Transaction Tokens."`
	Lifespan              time.Duration                                              `koanf:"lifespan" yaml:"lifespan,omitempty" toml:"lifespan,omitempty" json:"lifespan,omitempty" jsonschema:"default=5 minutes,title=Lifespan" jsonschema_description:"The duration an issued Transaction Token is valid for."`
	SigningAlgorithm      string                                                     `koanf:"signing_algorithm" yaml:"signing_algorithm,omitempty" toml:"signing_algorithm,omitempty" json:"signing_algorithm,omitempty" jsonschema:"default=RS256,title=Signing Algorithm" jsonschema_description:"The JWS algorithm used to sign issued Transaction Tokens."`
	CopyRequestParameters bool                                                       `koanf:"copy_request_parameters" yaml:"copy_request_parameters,omitempty" toml:"copy_request_parameters,omitempty" json:"copy_request_parameters,omitempty" jsonschema:"default=false,title=Copy Request Parameters" jsonschema_description:"Copies the request parameters into the Transaction Token."`
	Replacement           IdentityProvidersOpenIDConnectTransactionTokensReplacement `koanf:"replacement" yaml:"replacement,omitempty" toml:"replacement,omitempty" json:"replacement,omitempty" jsonschema:"title=Replacement" jsonschema_description:"Transaction Token replacement configuration."`
}

// IdentityProvidersOpenIDConnectTransactionTokensReplacement represents the Transaction Token replacement configuration.
type IdentityProvidersOpenIDConnectTransactionTokensReplacement struct {
	Enabled        bool `koanf:"enabled" yaml:"enabled,omitempty" toml:"enabled,omitempty" json:"enabled,omitempty" jsonschema:"default=false,title=Enabled" jsonschema_description:"Enables the replacement of Transaction Tokens."`
	MaxChainLength int  `koanf:"max_chain_length" yaml:"max_chain_length,omitempty" toml:"max_chain_length,omitempty" json:"max_chain_length,omitempty" jsonschema:"default=8,minimum=1,title=Maximum Chain Length" jsonschema_description:"The maximum length of the Transaction Token replacement chain."`
}

// IdentityProvidersOpenIDConnectIDJAG represents the global Identity Assertion JWT Authorization Grant configuration.
type IdentityProvidersOpenIDConnectIDJAG struct {
	Lifespan             time.Duration `koanf:"lifespan" yaml:"lifespan,omitempty" toml:"lifespan,omitempty" json:"lifespan,omitempty" jsonschema:"default=5 minutes,title=Lifespan" jsonschema_description:"The duration an Identity Assertion Authorization Grant issued by this provider is valid for."`
	SingleUse            *bool         `koanf:"single_use" yaml:"single_use,omitempty" toml:"single_use,omitempty" json:"single_use,omitempty" jsonschema:"default=true,title=Single Use" jsonschema_description:"Determines if an Identity Assertion Authorization Grant presented to this provider may only be redeemed once."`
	AccessTokenAllowance time.Duration `koanf:"access_token_allowance" yaml:"access_token_allowance,omitempty" toml:"access_token_allowance,omitempty" json:"access_token_allowance,omitempty" jsonschema:"default=0 seconds,title=Access Token Allowance" jsonschema_description:"The additional duration the Access Token issued from a redeemed Identity Assertion Authorization Grant may remain valid beyond the lifespan of the grant."`
	ResourceOptional     bool          `koanf:"resource_optional" yaml:"resource_optional,omitempty" toml:"resource_optional,omitempty" json:"resource_optional,omitempty" jsonschema:"default=false,title=Resource Optional" jsonschema_description:"Determines if the 'resource' parameter is optional when requesting an Identity Assertion Authorization Grant for relationships which define resources."`

	ResourceAuthorizationServers []IdentityProvidersOpenIDConnectIDJAGResourceAuthorizationServer `koanf:"resource_authorization_servers" yaml:"resource_authorization_servers,omitempty" toml:"resource_authorization_servers,omitempty" json:"resource_authorization_servers,omitempty" jsonschema:"title=Resource Authorization Servers" jsonschema_description:"The Resource Authorization Servers which Identity Assertion Authorization Grants may be issued for."`
	TrustedIssuers               []IdentityProvidersOpenIDConnectIDJAGTrustedIssuer               `koanf:"trusted_issuers" yaml:"trusted_issuers,omitempty" toml:"trusted_issuers,omitempty" json:"trusted_issuers,omitempty" jsonschema:"title=Trusted Issuers" jsonschema_description:"The external issuers whose Identity Assertion Authorization Grants this provider accepts."`
}

// IdentityProvidersOpenIDConnectIDJAGResourceAuthorizationServer represents a Resource Authorization Server which
// Identity Assertion Authorization Grants may be issued for.
type IdentityProvidersOpenIDConnectIDJAGResourceAuthorizationServer struct {
	Issuer           *url.URL      `koanf:"issuer" yaml:"issuer" toml:"issuer" json:"issuer" jsonschema:"required,format=uri,title=Issuer" jsonschema_description:"The issuer identifier of the Resource Authorization Server which is used as the audience of the grant."`
	Aliases          []string      `koanf:"aliases" yaml:"aliases,omitempty" toml:"aliases,omitempty" json:"aliases,omitempty" jsonschema:"uniqueItems,title=Aliases" jsonschema_description:"Additional 'audience' values which identify this Resource Authorization Server."`
	SigningAlgorithm string        `koanf:"signing_algorithm" yaml:"signing_algorithm,omitempty" toml:"signing_algorithm,omitempty" json:"signing_algorithm,omitempty" jsonschema:"default=RS256,title=Signing Algorithm" jsonschema_description:"The JWS algorithm used to sign grants issued for this Resource Authorization Server."`
	MaxAge           time.Duration `koanf:"max_age" yaml:"max_age,omitempty" toml:"max_age,omitempty" json:"max_age,omitempty" jsonschema:"default=0 seconds,title=Maximum Age" jsonschema_description:"The maximum duration since the user last authenticated that is permitted for a grant to be issued. The value 0 applies no maximum."`
	SubjectClientID  string        `koanf:"subject_client_id" yaml:"subject_client_id" toml:"subject_client_id" json:"subject_client_id" jsonschema:"required,title=Subject Client ID" jsonschema_description:"The registered client which represents this Resource Authorization Server as a relying party and determines the 'sub' value of the grant."`
	ClaimsPolicy     string        `koanf:"claims_policy" yaml:"claims_policy,omitempty" toml:"claims_policy,omitempty" json:"claims_policy,omitempty" jsonschema:"title=Claims Policy" jsonschema_description:"The name of the claims policy whose claims are included in the grant. When omitted no additional claims are included."`

	JWTDPoPSupported bool `koanf:"jwt_dpop_supported" yaml:"jwt_dpop_supported,omitempty" toml:"jwt_dpop_supported,omitempty" json:"jwt_dpop_supported,omitempty" jsonschema:"default=false,title=JWT DPoP Supported" jsonschema_description:"Determines if the Resource Authorization Server supports DPoP bound Identity Assertion Authorization Grants. When false a Token Exchange for this server using a DPoP bound session is refused."`

	MTLSSupported bool `koanf:"mtls_supported" yaml:"mtls_supported,omitempty" toml:"mtls_supported,omitempty" json:"mtls_supported,omitempty" jsonschema:"default=false,title=Mutual TLS Supported" jsonschema_description:"Determines if the Resource Authorization Server supports client certificate bound Identity Assertion Authorization Grants. When false a Token Exchange for this server using a client certificate bound session is refused."`
}

// IdentityProvidersOpenIDConnectIDJAGTrustedIssuer represents an external issuer whose Identity Assertion
// Authorization Grants this provider accepts.
type IdentityProvidersOpenIDConnectIDJAGTrustedIssuer struct {
	Issuer                          *url.URL `koanf:"issuer" yaml:"issuer" toml:"issuer" json:"issuer" jsonschema:"required,format=uri,title=Issuer" jsonschema_description:"The issuer identifier matched against the 'iss' claim of presented grants."`
	JSONWebKeys                     []JWK    `koanf:"jwks" yaml:"jwks,omitempty" toml:"jwks,omitempty" json:"jwks,omitempty" jsonschema:"title=JSON Web Keys" jsonschema_description:"List of arbitrary Public Keys used to validate grants from this issuer. Takes precedence over and is mutually exclusive with the 'jwks_uri' option."`
	JSONWebKeysURI                  *url.URL `koanf:"jwks_uri" yaml:"jwks_uri,omitempty" toml:"jwks_uri,omitempty" json:"jwks_uri,omitempty" jsonschema:"format=uri,title=JSON Web Keys URI" jsonschema_description:"URI of the JWKS endpoint which contains the Public Keys used to validate grants from this issuer. Mutually exclusive with the 'jwks' option."`
	SigningAlgorithms               []string `koanf:"signing_algorithms" yaml:"signing_algorithms,omitempty" toml:"signing_algorithms,omitempty" json:"signing_algorithms,omitempty" jsonschema:"default=RS256,uniqueItems,title=Signing Algorithms" jsonschema_description:"The JWS algorithms grants from this issuer may be signed with. Only RS, PS, and ES algorithms are supported."`
	Clients                         []string `koanf:"clients" yaml:"clients" toml:"clients" json:"clients" jsonschema:"required,minItems=1,uniqueItems,title=Clients" jsonschema_description:"The registered clients which are permitted to present grants from this issuer."`
	Resources                       []string `koanf:"resources" yaml:"resources,omitempty" toml:"resources,omitempty" json:"resources,omitempty" jsonschema:"uniqueItems,title=Resources" jsonschema_description:"The resources this provider treats as governed for grants presented from this issuer."`
	UsernameClaim                   string   `koanf:"username_claim" yaml:"username_claim" toml:"username_claim" json:"username_claim" jsonschema:"required,title=Username Claim" jsonschema_description:"The claim of the grant whose value is the username of the user in this provider."`
	AuthenticationMethodsReferences string   `koanf:"authentication_methods_references" yaml:"authentication_methods_references,omitempty" toml:"authentication_methods_references,omitempty" json:"authentication_methods_references,omitempty" jsonschema:"title=Authentication Methods References" jsonschema_description:"A Common Expression Language expression which maps the verified claims of the grant to the RFC8176 authentication methods references recorded for the redeemed token."`
}

// IdentityProvidersOpenIDConnectClientIDJAGRelationship represents the relationship of a client with a Resource
// Authorization Server for the purpose of Identity Assertion Authorization Grants.
type IdentityProvidersOpenIDConnectClientIDJAGRelationship struct {
	Issuer                    *url.URL `koanf:"issuer" yaml:"issuer" toml:"issuer" json:"issuer" jsonschema:"required,format=uri,title=Issuer" jsonschema_description:"The issuer of the configured Resource Authorization Server this relationship applies to."`
	ClientID                  string   `koanf:"client_id" yaml:"client_id" toml:"client_id" json:"client_id" jsonschema:"required,title=Client ID" jsonschema_description:"The identifier of this client at the Resource Authorization Server."`
	Scopes                    []string `koanf:"scopes" yaml:"scopes,omitempty" toml:"scopes,omitempty" json:"scopes,omitempty" jsonschema:"uniqueItems,title=Scopes" jsonschema_description:"The scopes at the Resource Authorization Server which may be requested. When omitted no scopes are permitted."`
	Resources                 []string `koanf:"resources" yaml:"resources,omitempty" toml:"resources,omitempty" json:"resources,omitempty" jsonschema:"uniqueItems,title=Resources" jsonschema_description:"The resources which may be requested for this relationship."`
	AuthorizationDetailsTypes []string `koanf:"authorization_details_types" yaml:"authorization_details_types,omitempty" toml:"authorization_details_types,omitempty" json:"authorization_details_types,omitempty" jsonschema:"uniqueItems,title=Authorization Details Types" jsonschema_description:"The authorization details types which may be requested for this relationship. When omitted no authorization details types are permitted."`
}

// IdentityProvidersOpenIDConnectCORS represents an OpenID Connect 1.0 CORS config.
type IdentityProvidersOpenIDConnectCORS struct {
	Endpoints      []string   `koanf:"endpoints" yaml:"endpoints,omitempty" toml:"endpoints,omitempty" json:"endpoints,omitempty" jsonschema:"uniqueItems,enum=device-authorization,enum=pushed-authorization-request,enum=token,enum=introspection,enum=revocation,enum=userinfo,enum=end-session,title=Endpoints" jsonschema_description:"List of endpoints to enable CORS handling for."`
	AllowedOrigins []*url.URL `koanf:"allowed_origins" yaml:"allowed_origins,omitempty" toml:"allowed_origins,omitempty" json:"allowed_origins,omitempty" jsonschema:"format=uri,title=Allowed Origins" jsonschema_description:"List of arbitrary allowed origins for CORS requests."`

	AllowedOriginsFromClientRedirectURIs bool `koanf:"allowed_origins_from_client_redirect_uris" yaml:"allowed_origins_from_client_redirect_uris" toml:"allowed_origins_from_client_redirect_uris" json:"allowed_origins_from_client_redirect_uris" jsonschema:"default=false,title=Allowed Origins From Client Redirect URIs" jsonschema_description:"Automatically include the redirect URIs from the registered clients."`
}

// IdentityProvidersOpenIDConnectSpecialUseAddressGuard represents the configuration of the guard which refuses
// connections to special-use addresses when fetching client supplied locations.
type IdentityProvidersOpenIDConnectSpecialUseAddressGuard struct {
	Disable         bool         `koanf:"disable" yaml:"disable" toml:"disable" json:"disable" jsonschema:"default=false,title=Disable" jsonschema_description:"Disables the guard which permits client supplied locations such as the 'jwks_uri' and 'request_uri' to be fetched from special-use addresses such as loopback and private addresses."`
	AllowedNetworks []*net.IPNet `koanf:"allowed_networks" yaml:"allowed_networks,omitempty" toml:"allowed_networks,omitempty" json:"allowed_networks,omitempty" jsonschema:"title=Allowed Networks" jsonschema_description:"The networks the guard permits client supplied locations to be fetched from even when they are special-use addresses."`
}

// IdentityProvidersOpenIDConnectClientTokenExchangePolicy represents a single entry in the
// 'subject_token_clients_supported' or 'actor_token_clients_supported' option. It permits a registered client to
// perform a Token Exchange using tokens issued to this client as the 'subject_token' or 'actor_token' respectively,
// optionally restricted to specific requested token types.
type IdentityProvidersOpenIDConnectClientTokenExchangePolicy struct {
	ClientID            string   `koanf:"client_id" yaml:"client_id" toml:"client_id" json:"client_id" jsonschema:"required,title=Client ID" jsonschema_description:"The identifier of the registered client permitted to perform the Token Exchange."`
	RequestedTokenTypes []string `koanf:"requested_token_types" yaml:"requested_token_types,omitempty" toml:"requested_token_types,omitempty" json:"requested_token_types" jsonschema:"enum=urn:ietf:params:oauth:token-type:access_token,enum=urn:ietf:params:oauth:token-type:refresh_token,enum=urn:ietf:params:oauth:token-type:id_token,enum=urn:ietf:params:oauth:token-type:txn_token,enum=urn:ietf:params:oauth:token-type:id-jag,uniqueItems,title=Requested Token Types" jsonschema_description:"The token types this client may request via 'requested_token_type' when exchanging tokens issued to this client. An empty list permits any token type the requesting client is itself permitted to request."`
}

// JSONSchema returns the JSON Schema for this type, permitting the bare client identifier shorthand documented on
// the 'subject_token_clients_supported' and 'actor_token_clients_supported' options in addition to the structured
// mapping.
func (IdentityProvidersOpenIDConnectClientTokenExchangePolicy) JSONSchema() *jsonschema.Schema {
	properties := orderedmap.New()

	properties.Set("client_id", &jsonschema.Schema{
		Type:        jsonschema.TypeString,
		Title:       "Client ID",
		Description: "The identifier of the registered client permitted to perform the Token Exchange.",
	})
	properties.Set("requested_token_types", &jsonschema.Schema{
		Type: jsonschema.TypeArray,
		Items: &jsonschema.Schema{
			Type: jsonschema.TypeString,
			Enum: []any{
				"urn:ietf:params:oauth:token-type:access_token",
				"urn:ietf:params:oauth:token-type:refresh_token",
				"urn:ietf:params:oauth:token-type:id_token",
				"urn:ietf:params:oauth:token-type:txn_token",
				"urn:ietf:params:oauth:token-type:id-jag",
			},
		},
		UniqueItems: true,
		Title:       "Requested Token Types",
		Description: "The token types this client may request via 'requested_token_type' when exchanging tokens issued to this client. An empty list permits any token type the requesting client is itself permitted to request.",
	})

	return &jsonschema.Schema{
		OneOf: []*jsonschema.Schema{
			{
				Type: jsonschema.TypeString,
			},
			{
				Type:                 jsonschema.TypeObject,
				Properties:           properties,
				Required:             []string{"client_id"},
				AdditionalProperties: jsonschema.FalseSchema,
			},
		},
	}
}

// IdentityProvidersOpenIDConnectClientMayAct represents the 'token_exchange_may_act' option which is issued as the
// RFC8693 Section 4.4 'may_act' claim on tokens issued to the client.
type IdentityProvidersOpenIDConnectClientMayAct struct {
	ClientID string `koanf:"client_id" yaml:"client_id,omitempty" toml:"client_id,omitempty" json:"client_id,omitempty" jsonschema:"title=Client ID" jsonschema_description:"The identifier of the registered client which is permitted to act on behalf of the subject."`
	Subject  string `koanf:"subject" yaml:"subject,omitempty" toml:"subject,omitempty" json:"subject,omitempty" jsonschema:"title=Subject" jsonschema_description:"The subject identifier of the actor which is permitted to act on behalf of the subject."`
}

// JSONSchema returns the JSON Schema for this type, requiring at least one of the 'client_id' or 'subject' members.
func (IdentityProvidersOpenIDConnectClientMayAct) JSONSchema() *jsonschema.Schema {
	properties := orderedmap.New()

	properties.Set("client_id", &jsonschema.Schema{
		Type:        jsonschema.TypeString,
		MinLength:   1,
		Title:       "Client ID",
		Description: "The identifier of the registered client which is permitted to act on behalf of the subject.",
	})
	properties.Set("subject", &jsonschema.Schema{
		Type:        jsonschema.TypeString,
		MinLength:   1,
		Title:       "Subject",
		Description: "The subject identifier of the actor which is permitted to act on behalf of the subject.",
	})

	return &jsonschema.Schema{
		Type:                 jsonschema.TypeObject,
		Properties:           properties,
		AdditionalProperties: jsonschema.FalseSchema,
		AnyOf: []*jsonschema.Schema{
			{Required: []string{"client_id"}},
			{Required: []string{"subject"}},
		},
	}
}

// IdentityProvidersOpenIDConnectBackChannelLogout represents the OpenID Connect Back-Channel Logout 1.0
// configuration for this provider.
type IdentityProvidersOpenIDConnectBackChannelLogout struct {
	Lifespan    time.Duration `koanf:"lifespan" yaml:"lifespan,omitempty" toml:"lifespan,omitempty" json:"lifespan,omitempty" jsonschema:"default=2 minutes,title=Lifespan" jsonschema_description:"The duration a Logout Token is valid for, which also bounds how long a single delivery waits for the client to respond."`
	Concurrency int           `koanf:"concurrency" yaml:"concurrency,omitempty" toml:"concurrency,omitempty" json:"concurrency,omitempty" jsonschema:"default=10,minimum=1,title=Concurrency" jsonschema_description:"The maximum number of Logout Tokens delivered concurrently."`
}

// IdentityProvidersOpenIDConnectSessionManagement represents the OpenID Connect Session Management 1.0 configuration
// for this provider.
type IdentityProvidersOpenIDConnectSessionManagement struct {
	Enabled bool `koanf:"enabled" yaml:"enabled" toml:"enabled" json:"enabled" jsonschema:"default=false,title=Enabled" jsonschema_description:"Enables OpenID Connect Session Management 1.0."`
}

// IdentityProvidersOpenIDConnectClient represents a configuration for an OpenID Connect 1.0 client.
type IdentityProvidersOpenIDConnectClient struct {
	ID                  string          `koanf:"client_id" yaml:"client_id" toml:"client_id" json:"client_id" jsonschema:"required,minLength=1,title=Client ID" jsonschema_description:"The Client ID."`
	Name                string          `koanf:"client_name" yaml:"client_name,omitempty" toml:"client_name,omitempty" json:"client_name" jsonschema:"title=Client Name" jsonschema_description:"The Client Name displayed to End-Users."`
	Secret              *PasswordDigest `koanf:"client_secret" yaml:"client_secret,omitempty" toml:"client_secret,omitempty" json:"client_secret" jsonschema:"title=Client Secret" jsonschema_description:"The Client Secret for Client Authentication."`
	SectorIdentifierURI *url.URL        `koanf:"sector_identifier_uri" yaml:"sector_identifier_uri,omitempty" toml:"sector_identifier_uri,omitempty" json:"sector_identifier_uri" jsonschema:"title=Sector Identifier URI" jsonschema_description:"The Client Sector Identifier URI for Privacy Isolation via Pairwise subject types."`
	LogoURI             *url.URL        `koanf:"logo_uri" yaml:"logo_uri,omitempty" toml:"logo_uri,omitempty" json:"logo_uri" jsonschema:"title=Logo URI" jsonschema_description:"URL of an image displayed to End-Users on the consent screen as defined by OpenID Connect Dynamic Client Registration 1.0; must be an absolute https URL pointing to a valid image file."`
	Public              bool            `koanf:"public" yaml:"public" toml:"public" json:"public" jsonschema:"default=false,title=Public" jsonschema_description:"Enables the Public Client Type."`
	ApplicationType     string          `koanf:"application_type" yaml:"application_type,omitempty" toml:"application_type,omitempty" json:"application_type,omitempty" jsonschema:"default=web,enum=web,enum=native,title=Application Type" jsonschema_description:"The Application Type of the client which determines if the client is a native application."`

	RedirectURIs           IdentityProvidersOpenIDConnectClientURIs `koanf:"redirect_uris" yaml:"redirect_uris,omitempty" toml:"redirect_uris,omitempty" json:"redirect_uris" jsonschema:"title=Redirect URIs" jsonschema_description:"List of whitelisted redirect URIs."`
	RequestURIs            IdentityProvidersOpenIDConnectClientURIs `koanf:"request_uris" yaml:"request_uris,omitempty" toml:"request_uris,omitempty" json:"request_uris" jsonschema:"title=Request URIs" jsonschema_description:"List of whitelisted request URIs."`
	PostLogoutRedirectURIs IdentityProvidersOpenIDConnectClientURIs `koanf:"post_logout_redirect_uris" yaml:"post_logout_redirect_uris,omitempty" toml:"post_logout_redirect_uris,omitempty" json:"post_logout_redirect_uris" jsonschema:"title=Post Logout Redirect URIs" jsonschema_description:"List of whitelisted post logout redirect URIs."`

	BackChannelLogoutURI             string `koanf:"backchannel_logout_uri" yaml:"backchannel_logout_uri,omitempty" toml:"backchannel_logout_uri,omitempty" json:"backchannel_logout_uri" jsonschema:"title=Back-Channel Logout URI" jsonschema_description:"The URI this provider delivers Logout Tokens to when a session this client participates in ends."`
	BackChannelLogoutSessionRequired bool   `koanf:"backchannel_logout_session_required" yaml:"backchannel_logout_session_required" toml:"backchannel_logout_session_required" json:"backchannel_logout_session_required" jsonschema:"default=false,title=Back-Channel Logout Session Required" jsonschema_description:"Requires the 'sid' claim be included in the Logout Tokens delivered to this client."`

	FrontChannelLogoutURI             string `koanf:"frontchannel_logout_uri" yaml:"frontchannel_logout_uri,omitempty" toml:"frontchannel_logout_uri,omitempty" json:"frontchannel_logout_uri" jsonschema:"title=Front-Channel Logout URI" jsonschema_description:"The URI this provider loads in the browser of the End-User when a session this client participates in ends."`
	FrontChannelLogoutSessionRequired bool   `koanf:"frontchannel_logout_session_required" yaml:"frontchannel_logout_session_required" toml:"frontchannel_logout_session_required" json:"frontchannel_logout_session_required" jsonschema:"default=false,title=Front-Channel Logout Session Required" jsonschema_description:"Requires the 'iss' and 'sid' query parameters be included in the Front-Channel Logout URI loaded for this client."`

	Audience              []string `koanf:"audience" yaml:"audience,omitempty" toml:"audience,omitempty" json:"audience" jsonschema:"uniqueItems,title=Audience" jsonschema_description:"List of authorized audience values."`
	Resource              []string `koanf:"resource" yaml:"resource,omitempty" toml:"resource,omitempty" json:"resource" jsonschema:"uniqueItems,title=Resource" jsonschema_description:"List of authorized resource values."`
	IntrospectionAudience []string `koanf:"introspection_audience" yaml:"introspection_audience,omitempty" toml:"introspection_audience,omitempty" json:"introspection_audience" jsonschema:"uniqueItems,title=Introspection Audience" jsonschema_description:"List of audience and resource values this client serves as a resource server at the introspection endpoint. When empty the client may only introspect the tokens issued to it."`
	Scopes                []string `koanf:"scopes" yaml:"scopes,omitempty" toml:"scopes,omitempty" json:"scopes" jsonschema:"required,enum=openid,enum=offline_access,enum=profile,enum=email,enum=address,enum=phone,enum=groups,enum=authelia.bearer.authz,enum=authelia.pam,enum=bound_key,uniqueItems,title=Scopes" jsonschema_description:"The Scopes this client is allowed request and be granted."`
	GrantTypes            []string `koanf:"grant_types" yaml:"grant_types,omitempty" toml:"grant_types,omitempty" json:"grant_types" jsonschema:"enum=authorization_code,enum=implicit,enum=refresh_token,enum=client_credentials,enum=urn:ietf:params:oauth:grant-type:device_code,enum=urn:ietf:params:oauth:grant-type:token-exchange,enum=urn:ietf:params:oauth:grant-type:jwt-bearer,enum=urn:ietf:params:oauth:grant-type:jwt-dpop,uniqueItems,title=Grant Types" jsonschema_description:"The Grant Types this client is allowed to use for the protected endpoints."`
	ResponseTypes         []string `koanf:"response_types" yaml:"response_types,omitempty" toml:"response_types,omitempty" json:"response_types" jsonschema:"enum=code,enum=id_token token,enum=id_token,enum=token,enum=code token,enum=code id_token,enum=code id_token token,uniqueItems,title=Response Types" jsonschema_description:"The Response Types the client is authorized to request."`
	ResponseModes         []string `koanf:"response_modes" yaml:"response_modes,omitempty" toml:"response_modes,omitempty" json:"response_modes" jsonschema:"enum=form_post,enum=form_post.jwt,enum=query,enum=query.jwt,enum=fragment,enum=fragment.jwt,enum=jwt,uniqueItems,title=Response Modes" jsonschema_description:"The Response Modes this client is authorized request."`

	AuthorizationPolicy string `koanf:"authorization_policy" yaml:"authorization_policy,omitempty" toml:"authorization_policy,omitempty" json:"authorization_policy" jsonschema:"title=Authorization Policy" jsonschema_description:"The Authorization Policy to apply to this client."`
	Lifespan            string `koanf:"lifespan" yaml:"lifespan,omitempty" toml:"lifespan,omitempty" json:"lifespan" jsonschema:"title=Lifespan Name" jsonschema_description:"The name of the custom lifespan to utilize for this client."`
	ClaimsPolicy        string `koanf:"claims_policy" yaml:"claims_policy,omitempty" toml:"claims_policy,omitempty" json:"claims_policy" jsonschema:"title=Claims Policy" jsonschema_description:"The claims policy to apply to this client."`

	RequestedAudienceMode        string         `koanf:"requested_audience_mode" yaml:"requested_audience_mode,omitempty" toml:"requested_audience_mode,omitempty" json:"requested_audience_mode" jsonschema:"enum=explicit,enum=implicit,title=Requested Audience Modes" jsonschema_description:"The Requested Audience Modes used for this client."`
	RequestedResourceMode        string         `koanf:"requested_resource_mode" yaml:"requested_resource_mode,omitempty" toml:"requested_resource_mode,omitempty" json:"requested_resource_mode" jsonschema:"enum=explicit,enum=implicit,title=Requested Resource Modes" jsonschema_description:"The Requested Resource Modes used for this client."`
	AudienceStrategy             string         `koanf:"audience_strategy" yaml:"audience_strategy,omitempty" toml:"audience_strategy,omitempty" json:"audience_strategy" jsonschema:"enum=,enum=exact,enum=wildcard,title=Audience Strategy" jsonschema_description:"The strategy used to match requested audience values for this client. Defaults to the provider strategy."`
	ResourceStrategy             string         `koanf:"resource_strategy" yaml:"resource_strategy,omitempty" toml:"resource_strategy,omitempty" json:"resource_strategy" jsonschema:"enum=,enum=exact,enum=prefix,enum=wildcard,title=Resource Strategy" jsonschema_description:"The strategy used to match requested resource indicators for this client. Defaults to the provider strategy."`
	ConsentMode                  string         `koanf:"consent_mode" yaml:"consent_mode,omitempty" toml:"consent_mode,omitempty" json:"consent_mode" jsonschema:"enum=auto,enum=explicit,enum=implicit,enum=pre-configured,title=Consent Modes" jsonschema_description:"The Consent Modes used for this client."`
	ConsentPreConfiguredDuration *time.Duration `koanf:"pre_configured_consent_duration" yaml:"pre_configured_consent_duration,omitempty" toml:"pre_configured_consent_duration,omitempty" json:"pre_configured_consent_duration" jsonschema:"default=7 days,title=Pre-Configured Consent Duration" jsonschema_description:"The Pre-Configured Consent Duration when using Consent Modes pre-configured for this client."`

	SecurityProfile string `koanf:"security_profile" yaml:"security_profile,omitempty" toml:"security_profile,omitempty" json:"security_profile,omitempty" jsonschema:"enum=,enum=none,enum=fapi1_baseline,enum=fapi1_advanced,enum=fapi2,title=Security Profile" jsonschema_description:"The security profile this client is held to. Defaults to the provider security profile."`

	RequirePushedAuthorizationRequests      bool `koanf:"require_pushed_authorization_requests" yaml:"require_pushed_authorization_requests,omitempty" toml:"require_pushed_authorization_requests,omitempty" json:"require_pushed_authorization_requests" jsonschema:"default=false,title=Require Pushed Authorization Requests" jsonschema_description:"Requires Pushed Authorization Requests for this client to perform an authorization."`
	RequireSignedRequestObject              bool `koanf:"require_signed_request_object" yaml:"require_signed_request_object,omitempty" toml:"require_signed_request_object,omitempty" json:"require_signed_request_object" jsonschema:"default=false,title=Require Signed Request Object" jsonschema_description:"Requires all authorization requests for this client be provided as a signed Request Object."`
	RequireRequestObjectAudienceAndLifetime bool `koanf:"require_request_object_audience_and_lifetime" yaml:"require_request_object_audience_and_lifetime,omitempty" toml:"require_request_object_audience_and_lifetime,omitempty" json:"require_request_object_audience_and_lifetime" jsonschema:"default=false,title=Require Request Object Audience And Lifetime" jsonschema_description:"Requires every Request Object from this client to contain the 'aud', 'nbf', and 'exp' claims with a lifetime of at most 60 minutes."`
	RequirePKCE                             bool `koanf:"require_pkce" yaml:"require_pkce,omitempty" toml:"require_pkce,omitempty" json:"require_pkce" jsonschema:"default=false,title=Require PKCE" jsonschema_description:"Requires a Proof Key for this client to perform Code Exchange."`

	DisableRefreshTokenRotation bool `koanf:"disable_refresh_token_rotation" yaml:"disable_refresh_token_rotation,omitempty" toml:"disable_refresh_token_rotation,omitempty" json:"disable_refresh_token_rotation" jsonschema:"default=false,title=Disable Refresh Token Rotation" jsonschema_description:"Keeps the presented refresh token during the refresh token grant rather than issuing a new one. This has no effect for public clients."`

	DeviceCodeVerificationURIComplete bool `koanf:"device_code_verification_uri_complete" yaml:"device_code_verification_uri_complete,omitempty" toml:"device_code_verification_uri_complete,omitempty" json:"device_code_verification_uri_complete" jsonschema:"default=false,title=Device Code Verification URI Complete" jsonschema_description:"Includes the 'verification_uri_complete' which embeds the user code in the Device Authorization Response for this client."`

	PKCEChallengeMethod string `koanf:"pkce_challenge_method" yaml:"pkce_challenge_method,omitempty" toml:"pkce_challenge_method,omitempty" json:"pkce_challenge_method" jsonschema:"enum=,enum=plain,enum=S256,title=PKCE Challenge Method" jsonschema_description:"The PKCE Challenge Method enforced on this client."`

	AuthorizationSignedResponseAlg      string `koanf:"authorization_signed_response_alg" yaml:"authorization_signed_response_alg,omitempty" toml:"authorization_signed_response_alg,omitempty" json:"authorization_signed_response_alg" jsonschema:"default=RS256,enum=,enum=HS256,enum=HS384,enum=HS512,enum=RS256,enum=RS384,enum=RS512,enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=Ed25519,enum=EdDSA,enum=ML-DSA-44,enum=ML-DSA-65,enum=ML-DSA-87,title=Authorization Signing Algorithm" jsonschema_description:"The JOSE signing algorithm (JWS) this client uses to sign the Authorization objects that it generates and responds with. i.e. the JWS 'alg' value. The Edwards-curve identifier 'EdDSA' is also accepted for compatibility with RFC 8037, however RFC 9864 deprecates it in favor of 'Ed25519' which is recommended instead."`
	AuthorizationSignedResponseKeyID    string `koanf:"authorization_signed_response_key_id" yaml:"authorization_signed_response_key_id,omitempty" toml:"authorization_signed_response_key_id,omitempty" json:"authorization_signed_response_key_id" jsonschema:"title=Authorization Signing Key ID" jsonschema_description:"The Key ID of a JOSE signing key (JWS) this client uses to sign the Authorization objects that it generates and responds with. This value overrides the 'authorization_signed_response_alg'. i.e. the JWS 'kid' value."`
	AuthorizationEncryptedResponseAlg   string `koanf:"authorization_encrypted_response_alg" yaml:"authorization_encrypted_response_alg,omitempty" toml:"authorization_encrypted_response_alg,omitempty" json:"authorization_encrypted_response_alg" jsonschema:"default=none,enum=,enum=none,enum=RSA1_5,enum=RSA-OAEP,enum=RSA-OAEP-256,enum=A128KW,enum=A192KW,enum=A256KW,enum=dir,enum=ECDH-ES,enum=ECDH-ES+A128KW,enum=ECDH-ES+A192KW,enum=ECDH-ES+A256KW,enum=A128GCMKW,enum=A192GCMKW,enum=A256GCMKW,enum=PBES2-HS256+A128KW,enum=PBES2-HS384+A192KW,enum=PBES2-HS512+A256KW,title=Authorization Encryption Algorithm (CEK)" jsonschema_description:"The JOSE encryption algorithm (JWE) this client uses to encrypt the Authorization objects CEK that it generates and responds with. i.e. the JWE 'alg' value."`
	AuthorizationEncryptedResponseEnc   string `koanf:"authorization_encrypted_response_enc" yaml:"authorization_encrypted_response_enc,omitempty" toml:"authorization_encrypted_response_enc,omitempty" json:"authorization_encrypted_response_enc" jsonschema:"default=A128CBC-HS256,enum=,enum=A128CBC-HS256,enum=A192CBC-HS384,enum=A256CBC-HS512,enum=A128GCM,enum=A192GCM,enum=A256GCM,title=Authorization Encryption Algorithm (Content)" jsonschema_description:"The JOSE encryption algorithm (JWE) this client uses to encrypt the Authorization objects content that it generates and responds with. i.e. the JWE 'enc' value."`
	AuthorizationEncryptedResponseKeyID string `koanf:"authorization_encrypted_response_key_id" yaml:"authorization_encrypted_response_key_id,omitempty" toml:"authorization_encrypted_response_key_id,omitempty" json:"authorization_encrypted_response_key_id" jsonschema:"title=Authorization Signing Key ID" jsonschema_description:"The Key ID of a JOSE encryption key (JWE) this client uses to encrypt the Authorization objects that it generates and responds with. This value overrides the 'authorization_encrypted_response_alg' and 'authorization_encrypted_response_enc'. i.e. the JWE 'kid' value."`

	IDTokenSignedResponseAlg      string `koanf:"id_token_signed_response_alg" yaml:"id_token_signed_response_alg,omitempty" toml:"id_token_signed_response_alg,omitempty" json:"id_token_signed_response_alg" jsonschema:"default=RS256,enum=,enum=HS256,enum=HS384,enum=HS512,enum=RS256,enum=RS384,enum=RS512,enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=Ed25519,enum=EdDSA,enum=ML-DSA-44,enum=ML-DSA-65,enum=ML-DSA-87,title=ID Token Signing Algorithm" jsonschema_description:"The JOSE signing algorithm (JWS) this client uses to sign the ID Token objects that it generates and responds with. i.e. the JWS 'alg' value. The Edwards-curve identifier 'EdDSA' is also accepted for compatibility with RFC 8037, however RFC 9864 deprecates it in favor of 'Ed25519' which is recommended instead."`
	IDTokenSignedResponseKeyID    string `koanf:"id_token_signed_response_key_id" yaml:"id_token_signed_response_key_id,omitempty" toml:"id_token_signed_response_key_id,omitempty" json:"id_token_signed_response_key_id" jsonschema:"title=ID Token Signing Key ID" jsonschema_description:"The Key ID of a JOSE signing key (JWS) this client uses to sign the ID Token objects that it generates and responds with. This value overrides the 'id_token_signed_response_alg'. i.e. the JWS 'kid' value."`
	IDTokenEncryptedResponseAlg   string `koanf:"id_token_encrypted_response_alg" yaml:"id_token_encrypted_response_alg,omitempty" toml:"id_token_encrypted_response_alg,omitempty" json:"id_token_encrypted_response_alg" jsonschema:"default=none,enum=,enum=none,enum=RSA1_5,enum=RSA-OAEP,enum=RSA-OAEP-256,enum=A128KW,enum=A192KW,enum=A256KW,enum=dir,enum=ECDH-ES,enum=ECDH-ES+A128KW,enum=ECDH-ES+A192KW,enum=ECDH-ES+A256KW,enum=A128GCMKW,enum=A192GCMKW,enum=A256GCMKW,enum=PBES2-HS256+A128KW,enum=PBES2-HS384+A192KW,enum=PBES2-HS512+A256KW,title=ID Token Encryption Algorithm (CEK)" jsonschema_description:"The JOSE encryption algorithm (JWE) this client uses to encrypt the ID Token objects CEK that it generates and responds with. i.e. the JWE 'alg' value."`
	IDTokenEncryptedResponseEnc   string `koanf:"id_token_encrypted_response_enc" yaml:"id_token_encrypted_response_enc,omitempty" toml:"id_token_encrypted_response_enc,omitempty" json:"id_token_encrypted_response_enc" jsonschema:"default=A128CBC-HS256,enum=,enum=A128CBC-HS256,enum=A192CBC-HS384,enum=A256CBC-HS512,enum=A128GCM,enum=A192GCM,enum=A256GCM,title=ID Token Encryption Algorithm (Content)" jsonschema_description:"The JOSE encryption algorithm (JWE) this client uses to encrypt the ID Token objects content that it generates and responds with. i.e. the JWE 'enc' value."`
	IDTokenEncryptedResponseKeyID string `koanf:"id_token_encrypted_response_key_id" yaml:"id_token_encrypted_response_key_id,omitempty" toml:"id_token_encrypted_response_key_id,omitempty" json:"id_token_encrypted_response_key_id" jsonschema:"title=ID Token Signing Key ID" jsonschema_description:"The Key ID of a JOSE encryption key (JWE) this client uses to encrypt the ID Token objects that it generates and responds with. This value overrides the 'id_token_encrypted_response_alg' and 'id_token_encrypted_response_enc'. i.e. the JWE 'kid' value."`

	AccessTokenSignedResponseAlg      string `koanf:"access_token_signed_response_alg" yaml:"access_token_signed_response_alg,omitempty" toml:"access_token_signed_response_alg,omitempty" json:"access_token_signed_response_alg" jsonschema:"default=none,enum=,enum=none,enum=HS256,enum=HS384,enum=HS512,enum=RS256,enum=RS384,enum=RS512,enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=Ed25519,enum=EdDSA,enum=ML-DSA-44,enum=ML-DSA-65,enum=ML-DSA-87,title=Access Token Signing Algorithm" jsonschema_description:"The JOSE signing algorithm (JWS) this client uses to sign the Access Token objects that it generates and responds with. i.e. the JWS 'alg' value. The Edwards-curve identifier 'EdDSA' is also accepted for compatibility with RFC 8037, however RFC 9864 deprecates it in favor of 'Ed25519' which is recommended instead."`
	AccessTokenSignedResponseKeyID    string `koanf:"access_token_signed_response_key_id" yaml:"access_token_signed_response_key_id,omitempty" toml:"access_token_signed_response_key_id,omitempty" json:"access_token_signed_response_key_id" jsonschema:"title=Access Token Signing Key ID" jsonschema_description:"The Key ID of a JOSE signing key (JWS) this client uses to sign the Access Token objects that it generates and responds with. This value overrides the 'access_token_signed_response_alg'. i.e. the JWS 'kid' value."`
	AccessTokenEncryptedResponseAlg   string `koanf:"access_token_encrypted_response_alg" yaml:"access_token_encrypted_response_alg,omitempty" toml:"access_token_encrypted_response_alg,omitempty" json:"access_token_encrypted_response_alg" jsonschema:"default=none,enum=,enum=none,enum=RSA1_5,enum=RSA-OAEP,enum=RSA-OAEP-256,enum=A128KW,enum=A192KW,enum=A256KW,enum=dir,enum=ECDH-ES,enum=ECDH-ES+A128KW,enum=ECDH-ES+A192KW,enum=ECDH-ES+A256KW,enum=A128GCMKW,enum=A192GCMKW,enum=A256GCMKW,enum=PBES2-HS256+A128KW,enum=PBES2-HS384+A192KW,enum=PBES2-HS512+A256KW,title=Access Token Encryption Algorithm (CEK)" jsonschema_description:"The JOSE encryption algorithm (JWE) this client uses to encrypt the Access Token objects CEK that it generates and responds with. i.e. the JWE 'alg' value."`
	AccessTokenEncryptedResponseEnc   string `koanf:"access_token_encrypted_response_enc" yaml:"access_token_encrypted_response_enc,omitempty" toml:"access_token_encrypted_response_enc,omitempty" json:"access_token_encrypted_response_enc" jsonschema:"default=A128CBC-HS256,enum=,enum=A128CBC-HS256,enum=A192CBC-HS384,enum=A256CBC-HS512,enum=A128GCM,enum=A192GCM,enum=A256GCM,title=Access Token Encryption Algorithm (Content)" jsonschema_description:"The JOSE encryption algorithm (JWE) this client uses to encrypt the Access Token objects content that it generates and responds with. i.e. the JWE 'enc' value."`
	AccessTokenEncryptedResponseKeyID string `koanf:"access_token_encrypted_response_key_id" yaml:"access_token_encrypted_response_key_id,omitempty" toml:"access_token_encrypted_response_key_id,omitempty" json:"access_token_encrypted_response_key_id" jsonschema:"title=Access Token Signing Key ID" jsonschema_description:"The Key ID of a JOSE encryption key (JWE) this client uses to encrypt the Access Token objects that it generates and responds with. This value overrides the 'access_token_encrypted_response_alg' and 'access_token_encrypted_response_enc'. i.e. the JWE 'kid' value."`

	UserinfoSignedResponseAlg      string `koanf:"userinfo_signed_response_alg" yaml:"userinfo_signed_response_alg,omitempty" toml:"userinfo_signed_response_alg,omitempty" json:"userinfo_signed_response_alg" jsonschema:"default=none,enum=,enum=none,enum=HS256,enum=HS384,enum=HS512,enum=RS256,enum=RS384,enum=RS512,enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=Ed25519,enum=EdDSA,enum=ML-DSA-44,enum=ML-DSA-65,enum=ML-DSA-87,title=Userinfo Signing Algorithm" jsonschema_description:"The JOSE signing algorithm (JWS) this client uses to sign the Userinfo objects that it generates and responds with. i.e. the JWS 'alg' value. The Edwards-curve identifier 'EdDSA' is also accepted for compatibility with RFC 8037, however RFC 9864 deprecates it in favor of 'Ed25519' which is recommended instead."`
	UserinfoSignedResponseKeyID    string `koanf:"userinfo_signed_response_key_id" yaml:"userinfo_signed_response_key_id,omitempty" toml:"userinfo_signed_response_key_id,omitempty" json:"userinfo_signed_response_key_id" jsonschema:"title=Userinfo Signing Key ID" jsonschema_description:"The Key ID of a JOSE signing key (JWS) this client uses to sign the Userinfo objects that it generates and responds with. This value overrides the 'userinfo_signed_response_alg'. i.e. the JWS 'kid' value."`
	UserinfoEncryptedResponseAlg   string `koanf:"userinfo_encrypted_response_alg" yaml:"userinfo_encrypted_response_alg,omitempty" toml:"userinfo_encrypted_response_alg,omitempty" json:"userinfo_encrypted_response_alg" jsonschema:"default=none,enum=,enum=none,enum=RSA1_5,enum=RSA-OAEP,enum=RSA-OAEP-256,enum=A128KW,enum=A192KW,enum=A256KW,enum=dir,enum=ECDH-ES,enum=ECDH-ES+A128KW,enum=ECDH-ES+A192KW,enum=ECDH-ES+A256KW,enum=A128GCMKW,enum=A192GCMKW,enum=A256GCMKW,enum=PBES2-HS256+A128KW,enum=PBES2-HS384+A192KW,enum=PBES2-HS512+A256KW,title=Userinfo Encryption Algorithm (CEK)" jsonschema_description:"The JOSE encryption algorithm (JWE) this client uses to encrypt the Userinfo objects CEK that it generates and responds with. i.e. the JWE 'alg' value."`
	UserinfoEncryptedResponseEnc   string `koanf:"userinfo_encrypted_response_enc" yaml:"userinfo_encrypted_response_enc,omitempty" toml:"userinfo_encrypted_response_enc,omitempty" json:"userinfo_encrypted_response_enc" jsonschema:"default=A128CBC-HS256,enum=,enum=A128CBC-HS256,enum=A192CBC-HS384,enum=A256CBC-HS512,enum=A128GCM,enum=A192GCM,enum=A256GCM,title=Userinfo Encryption Algorithm (Content)" jsonschema_description:"The JOSE encryption algorithm (JWE) this client uses to encrypt the Userinfo objects content that it generates and responds with. i.e. the JWE 'enc' value."`
	UserinfoEncryptedResponseKeyID string `koanf:"userinfo_encrypted_response_key_id" yaml:"userinfo_encrypted_response_key_id,omitempty" toml:"userinfo_encrypted_response_key_id,omitempty" json:"userinfo_encrypted_response_key_id" jsonschema:"title=Userinfo Signing Key ID" jsonschema_description:"The Key ID of a JOSE encryption key (JWE) this client uses to encrypt the Userinfo objects that it generates and responds with. This value overrides the 'userinfo_encrypted_response_alg' and 'userinfo_encrypted_response_enc'. i.e. the JWE 'kid' value."`

	IntrospectionSignedResponseAlg      string `koanf:"introspection_signed_response_alg" yaml:"introspection_signed_response_alg,omitempty" toml:"introspection_signed_response_alg,omitempty" json:"introspection_signed_response_alg" jsonschema:"default=none,enum=,enum=none,enum=HS256,enum=HS384,enum=HS512,enum=RS256,enum=RS384,enum=RS512,enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=Ed25519,enum=EdDSA,enum=ML-DSA-44,enum=ML-DSA-65,enum=ML-DSA-87,title=Introspection Signing Algorithm" jsonschema_description:"The JOSE signing algorithm (JWS) this client uses to sign the Introspection objects that it generates and responds with. i.e. the JWS 'alg' value. The Edwards-curve identifier 'EdDSA' is also accepted for compatibility with RFC 8037, however RFC 9864 deprecates it in favor of 'Ed25519' which is recommended instead."`
	IntrospectionSignedResponseKeyID    string `koanf:"introspection_signed_response_key_id" yaml:"introspection_signed_response_key_id,omitempty" toml:"introspection_signed_response_key_id,omitempty" json:"introspection_signed_response_key_id" jsonschema:"title=Introspection Signing Key ID" jsonschema_description:"The Key ID of a JOSE signing key (JWS) this client uses to sign the Introspection objects that it generates and responds with. This value overrides the 'introspection_signed_response_alg'. i.e. the JWS 'kid' value."`
	IntrospectionEncryptedResponseAlg   string `koanf:"introspection_encrypted_response_alg" yaml:"introspection_encrypted_response_alg,omitempty" toml:"introspection_encrypted_response_alg,omitempty" json:"introspection_encrypted_response_alg" jsonschema:"default=none,enum=,enum=none,enum=RSA1_5,enum=RSA-OAEP,enum=RSA-OAEP-256,enum=A128KW,enum=A192KW,enum=A256KW,enum=dir,enum=ECDH-ES,enum=ECDH-ES+A128KW,enum=ECDH-ES+A192KW,enum=ECDH-ES+A256KW,enum=A128GCMKW,enum=A192GCMKW,enum=A256GCMKW,enum=PBES2-HS256+A128KW,enum=PBES2-HS384+A192KW,enum=PBES2-HS512+A256KW,title=Introspection Encryption Algorithm (CEK)" jsonschema_description:"The JOSE encryption algorithm (JWE) this client uses to encrypt the Introspection objects CEK that it generates and responds with. i.e. the JWE 'alg' value."`
	IntrospectionEncryptedResponseEnc   string `koanf:"introspection_encrypted_response_enc" yaml:"introspection_encrypted_response_enc,omitempty" toml:"introspection_encrypted_response_enc,omitempty" json:"introspection_encrypted_response_enc" jsonschema:"default=A128CBC-HS256,enum=,enum=A128CBC-HS256,enum=A192CBC-HS384,enum=A256CBC-HS512,enum=A128GCM,enum=A192GCM,enum=A256GCM,title=Introspection Encryption Algorithm (Content)" jsonschema_description:"The JOSE encryption algorithm (JWE) this client uses to encrypt the Introspection objects content that it generates and responds with. i.e. the JWE 'enc' value."`
	IntrospectionEncryptedResponseKeyID string `koanf:"introspection_encrypted_response_key_id" yaml:"introspection_encrypted_response_key_id,omitempty" toml:"introspection_encrypted_response_key_id,omitempty" json:"introspection_encrypted_response_key_id" jsonschema:"title=Introspection Signing Key ID" jsonschema_description:"The Key ID of a JOSE encryption key (JWE) this client uses to encrypt the Introspection objects that it generates and responds with. This value overrides the 'introspection_encrypted_response_alg' and 'introspection_encrypted_response_enc'. i.e. the JWE 'kid' value."`

	RequestObjectSigningAlg    string `koanf:"request_object_signing_alg" yaml:"request_object_signing_alg,omitempty" toml:"request_object_signing_alg,omitempty" json:"request_object_signing_alg" jsonschema:"enum=,enum=none,enum=RS256,enum=RS384,enum=RS512,enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=Ed25519,enum=EdDSA,enum=ML-DSA-44,enum=ML-DSA-65,enum=ML-DSA-87,title=Request Object Signing Algorithm" jsonschema_description:"The JOSE signing algorithm (JWS) this client must use to sign Request Objects that it uses. i.e. the JWS 'alg' value. The Edwards-curve identifier 'EdDSA' is also accepted for compatibility with RFC 8037, however RFC 9864 deprecates it in favor of 'Ed25519' which is recommended instead."`
	RequestObjectEncryptionAlg string `koanf:"request_object_encryption_alg" yaml:"request_object_encryption_alg,omitempty" toml:"request_object_encryption_alg,omitempty" json:"request_object_encryption_alg" jsonschema:"default=none,enum=,enum=none,enum=RSA1_5,enum=RSA-OAEP,enum=RSA-OAEP-256,enum=A128KW,enum=A192KW,enum=A256KW,enum=dir,enum=ECDH-ES,enum=ECDH-ES+A128KW,enum=ECDH-ES+A192KW,enum=ECDH-ES+A256KW,enum=A128GCMKW,enum=A192GCMKW,enum=A256GCMKW,enum=PBES2-HS256+A128KW,enum=PBES2-HS384+A192KW,enum=PBES2-HS512+A256KW,title=Request Object Encryption Algorithm (CEK)"  jsonschema_description:"The JOSE encryption algorithm (JWE) this client must use to encrypt the Request Object CEK. i.e. the JWE 'alg' value."`
	RequestObjectEncryptionEnc string `koanf:"request_object_encryption_enc" yaml:"request_object_encryption_enc,omitempty" toml:"request_object_encryption_enc,omitempty" json:"request_object_encryption_enc" jsonschema:"default=A128CBC-HS256,enum=,enum=A128CBC-HS256,enum=A192CBC-HS384,enum=A256CBC-HS512,enum=A128GCM,enum=A192GCM,enum=A256GCM,title=Request Object Encryption Algorithm (Content)" jsonschema_description:"The JOSE encryption algorithm (JWE) this client must use to encrypt the Request Object content. i.e. the JWE 'enc' value."`

	TokenEndpointAuthMethod     string `koanf:"token_endpoint_auth_method" yaml:"token_endpoint_auth_method,omitempty" toml:"token_endpoint_auth_method,omitempty" json:"token_endpoint_auth_method" jsonschema:"default=client_secret_basic,enum=,enum=none,enum=client_secret_post,enum=client_secret_basic,enum=private_key_jwt,enum=client_secret_jwt,enum=tls_client_auth,enum=self_signed_tls_client_auth,title=Token Endpoint Auth Method" jsonschema_description:"The Token Endpoint Auth Method enforced by the provider for this client."`
	TokenEndpointAuthSigningAlg string `koanf:"token_endpoint_auth_signing_alg" yaml:"token_endpoint_auth_signing_alg,omitempty" toml:"token_endpoint_auth_signing_alg,omitempty" json:"token_endpoint_auth_signing_alg" jsonschema:"enum=,enum=HS256,enum=HS384,enum=HS512,enum=RS256,enum=RS384,enum=RS512,enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=Ed25519,enum=EdDSA,enum=ML-DSA-44,enum=ML-DSA-65,enum=ML-DSA-87,title=Token Endpoint Auth Signing Algorithm" jsonschema_description:"The Token Endpoint Auth Signing Algorithm the provider accepts for this client. The Edwards-curve identifier 'EdDSA' is also accepted for compatibility with RFC 8037, however RFC 9864 deprecates it in favor of 'Ed25519' which is recommended instead."`

	RevocationEndpointAuthMethod     string `koanf:"revocation_endpoint_auth_method" yaml:"revocation_endpoint_auth_method,omitempty" toml:"revocation_endpoint_auth_method,omitempty" json:"revocation_endpoint_auth_method" jsonschema:"default=client_secret_basic,enum=,enum=none,enum=client_secret_post,enum=client_secret_basic,enum=private_key_jwt,enum=client_secret_jwt,enum=tls_client_auth,enum=self_signed_tls_client_auth,title=Revocation Endpoint Auth Method" jsonschema_description:"The Revocation Endpoint Auth Method enforced by the provider for this client."`
	RevocationEndpointAuthSigningAlg string `koanf:"revocation_endpoint_auth_signing_alg" yaml:"revocation_endpoint_auth_signing_alg,omitempty" toml:"revocation_endpoint_auth_signing_alg,omitempty" json:"revocation_endpoint_auth_signing_alg" jsonschema:"enum=,enum=HS256,enum=HS384,enum=HS512,enum=RS256,enum=RS384,enum=RS512,enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=Ed25519,enum=EdDSA,enum=ML-DSA-44,enum=ML-DSA-65,enum=ML-DSA-87,title=Revocation Endpoint Auth Signing Algorithm" jsonschema_description:"The Revocation Endpoint Auth Signing Algorithm the provider accepts for this client. The Edwards-curve identifier 'EdDSA' is also accepted for compatibility with RFC 8037, however RFC 9864 deprecates it in favor of 'Ed25519' which is recommended instead."`

	IntrospectionEndpointAuthMethod     string `koanf:"introspection_endpoint_auth_method" yaml:"introspection_endpoint_auth_method,omitempty" toml:"introspection_endpoint_auth_method,omitempty" json:"introspection_endpoint_auth_method" jsonschema:"default=client_secret_basic,enum=,enum=none,enum=client_secret_post,enum=client_secret_basic,enum=private_key_jwt,enum=client_secret_jwt,enum=tls_client_auth,enum=self_signed_tls_client_auth,title=Introspection Endpoint Auth Method" jsonschema_description:"The Introspection Endpoint Auth Method enforced by the provider for this client."`
	IntrospectionEndpointAuthSigningAlg string `koanf:"introspection_endpoint_auth_signing_alg" yaml:"introspection_endpoint_auth_signing_alg,omitempty" toml:"introspection_endpoint_auth_signing_alg,omitempty" json:"introspection_endpoint_auth_signing_alg" jsonschema:"enum=,enum=HS256,enum=HS384,enum=HS512,enum=RS256,enum=RS384,enum=RS512,enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=Ed25519,enum=EdDSA,enum=ML-DSA-44,enum=ML-DSA-65,enum=ML-DSA-87,title=Introspection Endpoint Auth Signing Algorithm" jsonschema_description:"The Introspection Endpoint Auth Signing Algorithm the provider accepts for this client. The Edwards-curve identifier 'EdDSA' is also accepted for compatibility with RFC 8037, however RFC 9864 deprecates it in favor of 'Ed25519' which is recommended instead."`

	AllowMultipleAuthenticationMethods bool `koanf:"allow_multiple_auth_methods" yaml:"allow_multiple_auth_methods,omitempty" toml:"allow_multiple_auth_methods,omitempty" json:"allow_multiple_auth_methods" jsonschema:"title=Allow Multiple Authentication Methods" jsonschema_description:"Permits this registered client to accept misbehaving clients which use a broad authentication approach. This is not standards complaint, use at your own security risk."`

	RequestObjectJWTValidationHeaderAllowEmptyType   bool                                                      `koanf:"request_object_jwt_validation_header_allow_empty_type" yaml:"request_object_jwt_validation_header_allow_empty_type,omitempty" toml:"request_object_jwt_validation_header_allow_empty_type,omitempty" json:"request_object_jwt_validation_header_allow_empty_type" jsonschema:"default=false,title=Request Object JWT Validation Header Allow Empty Type" jsonschema_description:"Permits this registered client to send signed Request Objects which omit the JWT 'typ' header. Explicit typing guards a Request Object against being confused with another JWT, so this is not recommended, use at your own security risk."`
	ClientAssertionJWTValidationHeaderAllowEmptyType bool                                                      `koanf:"client_assertion_jwt_validation_header_allow_empty_type" yaml:"client_assertion_jwt_validation_header_allow_empty_type,omitempty" toml:"client_assertion_jwt_validation_header_allow_empty_type,omitempty" json:"client_assertion_jwt_validation_header_allow_empty_type" jsonschema:"default=false,title=Client Assertion JWT Validation Header Allow Empty Type" jsonschema_description:"Permits this registered client to send Client Assertions which omit the JWT 'typ' header. Explicit typing guards an assertion against being confused with another JWT, so this is not recommended, use at your own security risk."`
	ClientAssertionJWTValidationHeaderAllowTypes     []string                                                  `koanf:"client_assertion_jwt_validation_header_allow_types" yaml:"client_assertion_jwt_validation_header_allow_types,omitempty" toml:"client_assertion_jwt_validation_header_allow_types,omitempty" json:"client_assertion_jwt_validation_header_allow_types" jsonschema:"title=Client Assertion JWT Validation Header Allow Types" jsonschema_description:"The JWT 'typ' header values this registered client is permitted to send Client Assertions with. Defaults to only the explicit 'client-authentication+jwt' type. Permitting the generic 'JWT' type is not recommended, use at your own security risk."`
	SubjectTokenTypesSupported                       []string                                                  `koanf:"subject_token_types_supported" yaml:"subject_token_types_supported,omitempty" toml:"subject_token_types_supported,omitempty" json:"subject_token_types_supported" jsonschema:"enum=urn:ietf:params:oauth:token-type:access_token,enum=urn:ietf:params:oauth:token-type:refresh_token,enum=urn:ietf:params:oauth:token-type:id_token,enum=urn:ietf:params:oauth:token-type:txn_token,uniqueItems,title=Subject Token Types Supported" jsonschema_description:"The Token Exchange subject token types this client is permitted to present as the 'subject_token'."`
	SubjectTokenIssuersSupported                     []string                                                  `koanf:"subject_token_issuers_supported" yaml:"subject_token_issuers_supported,omitempty" toml:"subject_token_issuers_supported,omitempty" json:"subject_token_issuers_supported" jsonschema:"title=Subject Token Issuers Supported" jsonschema_description:"The JWT 'iss' claim values this client is permitted to present as the 'subject_token'. This option only applies to the 'id_token' subject token type. An empty list disables the per-client issuer check, in which case the 'id_token' issuer must match this provider's own issuer."`
	ActorTokenTypesSupported                         []string                                                  `koanf:"actor_token_types_supported" yaml:"actor_token_types_supported,omitempty" toml:"actor_token_types_supported,omitempty" json:"actor_token_types_supported" jsonschema:"enum=urn:ietf:params:oauth:token-type:access_token,enum=urn:ietf:params:oauth:token-type:refresh_token,enum=urn:ietf:params:oauth:token-type:id_token,uniqueItems,title=Actor Token Types Supported" jsonschema_description:"The Token Exchange actor token types this client is permitted to present as the 'actor_token'."`
	ActorTokenIssuersSupported                       []string                                                  `koanf:"actor_token_issuers_supported" yaml:"actor_token_issuers_supported,omitempty" toml:"actor_token_issuers_supported,omitempty" json:"actor_token_issuers_supported" jsonschema:"title=Actor Token Issuers Supported" jsonschema_description:"The JWT 'iss' claim values this client is permitted to present as the 'actor_token'. This option only applies to the 'id_token' actor token type. An empty list disables the per-client issuer check, in which case the 'id_token' issuer must match this provider's own issuer."`
	ActorTokenWithoutMayActAllowed                   bool                                                      `koanf:"actor_token_without_may_act_allowed" yaml:"actor_token_without_may_act_allowed,omitempty" toml:"actor_token_without_may_act_allowed,omitempty" json:"actor_token_without_may_act_allowed" jsonschema:"default=false,title=Actor Token Without May Act Allowed" jsonschema_description:"Permits this client to perform delegation with an 'actor_token' on subject tokens that do not include a 'may_act' claim. Enable this only when an out-of-band authorization mechanism verifies that the actor is permitted to act on behalf of the subject."`
	RequestTokenTypesSupported                       []string                                                  `koanf:"request_token_types_supported" yaml:"request_token_types_supported,omitempty" toml:"request_token_types_supported,omitempty" json:"request_token_types_supported" jsonschema:"enum=urn:ietf:params:oauth:token-type:access_token,enum=urn:ietf:params:oauth:token-type:refresh_token,enum=urn:ietf:params:oauth:token-type:id_token,enum=urn:ietf:params:oauth:token-type:txn_token,enum=urn:ietf:params:oauth:token-type:id-jag,uniqueItems,title=Requested Token Types Supported" jsonschema_description:"The Token Exchange token types this client is permitted to request via the 'requested_token_type'."`
	SubjectTokenClientsSupported                     []IdentityProvidersOpenIDConnectClientTokenExchangePolicy `koanf:"subject_token_clients_supported" yaml:"subject_token_clients_supported,omitempty" toml:"subject_token_clients_supported,omitempty" json:"subject_token_clients_supported" jsonschema:"title=Subject Token Clients Supported" jsonschema_description:"The registered clients permitted to perform a Token Exchange using tokens that were issued to this client as the 'subject_token'. Each entry is either a client identifier string or a mapping with 'client_id' and optional 'requested_token_types'."`
	ActorTokenClientsSupported                       []IdentityProvidersOpenIDConnectClientTokenExchangePolicy `koanf:"actor_token_clients_supported" yaml:"actor_token_clients_supported,omitempty" toml:"actor_token_clients_supported,omitempty" json:"actor_token_clients_supported" jsonschema:"title=Actor Token Clients Supported" jsonschema_description:"The registered clients permitted to perform a Token Exchange using tokens that were issued to this client as the 'actor_token'. Each entry is either a client identifier string or a mapping with 'client_id' and optional 'requested_token_types'."`
	TokenExchangeRefreshTokenAllowed                 bool                                                      `koanf:"token_exchange_refresh_token_allowed" yaml:"token_exchange_refresh_token_allowed,omitempty" toml:"token_exchange_refresh_token_allowed,omitempty" json:"token_exchange_refresh_token_allowed" jsonschema:"default=false,title=Token Exchange Refresh Token Allowed" jsonschema_description:"Permits this client to be issued a Refresh Token via a Token Exchange."`
	TokenExchangeTxnTokenReplacement                 bool                                                      `koanf:"token_exchange_txn_token_replacement" yaml:"token_exchange_txn_token_replacement,omitempty" toml:"token_exchange_txn_token_replacement,omitempty" json:"token_exchange_txn_token_replacement" jsonschema:"default=false,title=Token Exchange Transaction Token Replacement" jsonschema_description:"Permits this client to replace Transaction Tokens via a Token Exchange."`
	OwnAccessTokenExchangeAllowed                    bool                                                      `koanf:"own_access_token_exchange_allowed" yaml:"own_access_token_exchange_allowed,omitempty" toml:"own_access_token_exchange_allowed,omitempty" json:"own_access_token_exchange_allowed" jsonschema:"default=false,title=Own Access Token Exchange Allowed" jsonschema_description:"Permits this client to exchange an Access Token which was issued to itself."`
	OwnAccessTokenExchangeTargetsRestricted          *bool                                                     `koanf:"own_access_token_exchange_targets_restricted" yaml:"own_access_token_exchange_targets_restricted,omitempty" toml:"own_access_token_exchange_targets_restricted,omitempty" json:"own_access_token_exchange_targets_restricted,omitempty" jsonschema:"default=true,title=Own Access Token Exchange Targets Restricted" jsonschema_description:"Restricts the audience and resource of Access Tokens issued when this client exchanges an Access Token which was issued to itself to those of the original Access Token."`
	OwnRefreshTokenExchangeAllowed                   bool                                                      `koanf:"own_refresh_token_exchange_allowed" yaml:"own_refresh_token_exchange_allowed,omitempty" toml:"own_refresh_token_exchange_allowed,omitempty" json:"own_refresh_token_exchange_allowed" jsonschema:"default=false,title=Own Refresh Token Exchange Allowed" jsonschema_description:"Permits this client to exchange a Refresh Token which was issued to itself."`
	OwnIDTokenExchangeAllowed                        bool                                                      `koanf:"own_id_token_exchange_allowed" yaml:"own_id_token_exchange_allowed,omitempty" toml:"own_id_token_exchange_allowed,omitempty" json:"own_id_token_exchange_allowed" jsonschema:"default=false,title=Own ID Token Exchange Allowed" jsonschema_description:"Permits this client to exchange an ID Token which was issued to itself."`
	ImpersonationAllowed                             bool                                                      `koanf:"impersonation_allowed" yaml:"impersonation_allowed,omitempty" toml:"impersonation_allowed,omitempty" json:"impersonation_allowed" jsonschema:"default=false,title=Impersonation Allowed" jsonschema_description:"Permits this client to perform a Token Exchange without an 'actor_token' using a 'subject_token' which was issued to another client."`
	TokenExchangeMayAct                              *IdentityProvidersOpenIDConnectClientMayAct               `koanf:"token_exchange_may_act" yaml:"token_exchange_may_act,omitempty" toml:"token_exchange_may_act,omitempty" json:"token_exchange_may_act,omitempty" jsonschema:"title=Token Exchange May Act" jsonschema_description:"The actor issued as the RFC8693 Section 4.4 'may_act' claim on tokens issued to this client for a user."`

	IDJAGRelationships    []IdentityProvidersOpenIDConnectClientIDJAGRelationship `koanf:"identity_assertion_authorization_grant_relationships" yaml:"identity_assertion_authorization_grant_relationships,omitempty" toml:"identity_assertion_authorization_grant_relationships,omitempty" json:"identity_assertion_authorization_grant_relationships,omitempty" jsonschema:"title=Identity Assertion Authorization Grant Relationships" jsonschema_description:"The Resource Authorization Servers this client may request Identity Assertion Authorization Grants for."`
	IDJAGResourceOptional bool                                                    `koanf:"identity_assertion_authorization_grant_resource_optional" yaml:"identity_assertion_authorization_grant_resource_optional,omitempty" toml:"identity_assertion_authorization_grant_resource_optional,omitempty" json:"identity_assertion_authorization_grant_resource_optional,omitempty" jsonschema:"default=false,title=Identity Assertion Authorization Grant Resource Optional" jsonschema_description:"Determines if the 'resource' parameter is optional when this client requests an Identity Assertion Authorization Grant for relationships which define resources."`

	DPoPBoundAccessTokens                 bool   `koanf:"dpop_bound_access_tokens" yaml:"dpop_bound_access_tokens,omitempty" toml:"dpop_bound_access_tokens,omitempty" json:"dpop_bound_access_tokens,omitempty" jsonschema:"title=DPoP Bound Access Tokens,default=false" jsonschema_description:"Enforces DPoP bound Access Tokens for this client."`
	TLSClientAuthSubjectDN                string `koanf:"tls_client_auth_subject_dn" yaml:"tls_client_auth_subject_dn,omitempty" toml:"tls_client_auth_subject_dn,omitempty" json:"tls_client_auth_subject_dn,omitempty" jsonschema:"title=TLS Client Auth Subject DN" jsonschema_description:"The expected certificate subject distinguished name for the tls_client_auth method."`
	TLSClientAuthSANDNS                   string `koanf:"tls_client_auth_san_dns" yaml:"tls_client_auth_san_dns,omitempty" toml:"tls_client_auth_san_dns,omitempty" json:"tls_client_auth_san_dns,omitempty" jsonschema:"title=TLS Client Auth SAN DNS" jsonschema_description:"The expected dNSName subject alternative name for the tls_client_auth method."`
	TLSClientAuthSANURI                   string `koanf:"tls_client_auth_san_uri" yaml:"tls_client_auth_san_uri,omitempty" toml:"tls_client_auth_san_uri,omitempty" json:"tls_client_auth_san_uri,omitempty" jsonschema:"title=TLS Client Auth SAN URI" jsonschema_description:"The expected uniformResourceIdentifier subject alternative name for the tls_client_auth method."`
	TLSClientAuthSANIP                    string `koanf:"tls_client_auth_san_ip" yaml:"tls_client_auth_san_ip,omitempty" toml:"tls_client_auth_san_ip,omitempty" json:"tls_client_auth_san_ip,omitempty" jsonschema:"title=TLS Client Auth SAN IP" jsonschema_description:"The expected iPAddress subject alternative name for the tls_client_auth method."`
	TLSClientAuthSANEmail                 string `koanf:"tls_client_auth_san_email" yaml:"tls_client_auth_san_email,omitempty" toml:"tls_client_auth_san_email,omitempty" json:"tls_client_auth_san_email,omitempty" jsonschema:"title=TLS Client Auth SAN Email" jsonschema_description:"The expected rfc822Name subject alternative name for the tls_client_auth method."`
	TLSClientCertificateBoundAccessTokens bool   `koanf:"tls_client_certificate_bound_access_tokens" yaml:"tls_client_certificate_bound_access_tokens,omitempty" toml:"tls_client_certificate_bound_access_tokens,omitempty" json:"tls_client_certificate_bound_access_tokens,omitempty" jsonschema:"title=TLS Client Certificate Bound Access Tokens,default=false" jsonschema_description:"Binds Access Tokens issued to this client to the client certificate it presents."`

	DPoPStrictRefreshTokenBinding bool `koanf:"dpop_strict_refresh_token_binding" yaml:"dpop_strict_refresh_token_binding,omitempty" toml:"dpop_strict_refresh_token_binding,omitempty" json:"dpop_strict_refresh_token_binding,omitempty" jsonschema:"title=DPoP Strict Refresh Token Binding,default=false" jsonschema_description:"Determines if the DPoP bound Refresh Tokens of this client may only be redeemed with a proof for the key they are bound to, rather than being re-bound to the key of the presented proof."`

	JSONWebKeysURI *url.URL `koanf:"jwks_uri" yaml:"jwks_uri,omitempty" toml:"jwks_uri,omitempty" json:"jwks_uri" jsonschema:"title=JSON Web Keys URI" jsonschema_description:"URI of the JWKS endpoint which contains the Public Keys used to validate request objects and the 'private_key_jwt' client authentication method for this client."`
	JSONWebKeys    []JWK    `koanf:"jwks" yaml:"jwks,omitempty" toml:"jwks,omitempty" json:"jwks" jsonschema:"title=JSON Web Keys" jsonschema_description:"List of arbitrary Public Keys used to validate request objects and the 'private_key_jwt' client authentication method for this client."`

	Discovery IdentityProvidersOpenIDConnectDiscovery `yaml:"-" json:"-"` // MetaData value. Not configurable by users.
}

// DefaultOpenIDConnectConfiguration contains defaults for OIDC.
var DefaultOpenIDConnectConfiguration = IdentityProvidersOpenIDConnect{
	Lifespans: IdentityProvidersOpenIDConnectLifespans{
		IdentityProvidersOpenIDConnectLifespanToken: IdentityProvidersOpenIDConnectLifespanToken{
			AccessToken:   time.Hour,
			AuthorizeCode: time.Minute,
			IDToken:       time.Hour,
			RefreshToken:  time.Minute * 90,
		},
		DeviceCode:                 time.Minute * 10,
		RefreshTokenMaximum:        time.Hour * 24 * 90,
		PushedAuthorizationRequest: time.Minute * 5,
	},
	TokenExchange: IdentityProvidersOpenIDConnectTokenExchange{ //nolint:gosec // These are token type identifiers, not credentials.
		MaxActorChainDepth: 8,
		TokenTypes: []string{
			"urn:ietf:params:oauth:token-type:access_token",
			"urn:ietf:params:oauth:token-type:refresh_token",
			"urn:ietf:params:oauth:token-type:id_token",
		},
		DefaultRequestedTokenType: "urn:ietf:params:oauth:token-type:access_token",
		TransactionTokens: IdentityProvidersOpenIDConnectTransactionTokens{
			Lifespan:         time.Minute * 5,
			SigningAlgorithm: "RS256",
			Replacement: IdentityProvidersOpenIDConnectTransactionTokensReplacement{
				MaxChainLength: 8,
			},
		},
	},
	IdentityAssertionAuthorizationGrant: IdentityProvidersOpenIDConnectIDJAG{
		Lifespan: time.Minute * 5,
	},
	BackChannelLogout: IdentityProvidersOpenIDConnectBackChannelLogout{
		Lifespan:    time.Minute * 2,
		Concurrency: 10,
	},
	EnforcePKCE:      "public_clients_only",
	AudienceStrategy: "exact",
	ResourceStrategy: "exact",
	DPoP: IdentityProvidersOpenIDConnectDPoP{
		NonceLifespan: time.Minute * 5,
		ProofLifespan: time.Second * 10,
		ClockSkew:     time.Second * 30,
	},
}

// DefaultOpenIDConnectPolicyConfiguration is the default OpenID Connect 1.0 authorization policy configuration.
var DefaultOpenIDConnectPolicyConfiguration = IdentityProvidersOpenIDConnectPolicy{
	DefaultPolicy: policyTwoFactor,
}

var defaultOIDCClientConsentPreConfiguredDuration = time.Hour * 24 * 7

// DefaultOpenIDConnectClientConfiguration contains defaults for OIDC Clients.
var DefaultOpenIDConnectClientConfiguration = IdentityProvidersOpenIDConnectClient{
	ApplicationType:                "web",
	AuthorizationPolicy:            policyTwoFactor,
	Scopes:                         []string{"openid", "groups", "profile", "email"},
	ResponseTypes:                  []string{"code"},
	ResponseModes:                  []string{"form_post"},
	AuthorizationSignedResponseAlg: "RS256",
	IDTokenSignedResponseAlg:       "RS256",
	AccessTokenSignedResponseAlg:   "none",
	UserinfoSignedResponseAlg:      "none",
	IntrospectionSignedResponseAlg: "none",
	RequestedAudienceMode:          "explicit",
	RequestedResourceMode:          "explicit",
	ConsentMode:                    "auto",
	ConsentPreConfiguredDuration:   &defaultOIDCClientConsentPreConfiguredDuration,
}
