// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package schema

// AuthenticationBackendIdentityProviders represents the configuration of the external identity providers users may
// authenticate with.
type AuthenticationBackendIdentityProviders struct {
	OpenIDConnect AuthenticationBackendIdentityProvidersOpenIDConnect `koanf:"openid_connect" yaml:"openid_connect,omitempty" toml:"openid_connect,omitempty" json:"openid_connect,omitempty" jsonschema:"title=OpenID Connect" jsonschema_description:"Configures the options which apply to every OpenID Connect 1.0 provider."`

	Clients map[string]AuthenticationBackendIdentityProvidersClient `koanf:"clients" yaml:"clients,omitempty" toml:"clients,omitempty" json:"clients,omitempty" jsonschema:"title=Clients" jsonschema_description:"The external identity providers users may authenticate with. The key is the identifier Authelia uses for the provider, which appears in URLs and stored links."`
}

// AuthenticationBackendIdentityProvidersOpenIDConnect represents the options which apply to every OpenID Connect 1.0 provider.
type AuthenticationBackendIdentityProvidersOpenIDConnect struct {
	InitiateLogin      AuthenticationBackendIdentityProvidersOpenIDConnectInitiateLogin      `koanf:"initiate_login" yaml:"initiate_login,omitempty" toml:"initiate_login,omitempty" json:"initiate_login,omitempty" jsonschema:"title=Initiate Login" jsonschema_description:"Configures if a third party may initiate a login with an external provider as described by OpenID Connect Core 1.0 Section 4."`
	FrontChannelLogout AuthenticationBackendIdentityProvidersOpenIDConnectFrontChannelLogout `koanf:"frontchannel_logout" yaml:"frontchannel_logout,omitempty" toml:"frontchannel_logout,omitempty" json:"frontchannel_logout,omitempty" jsonschema:"title=Front-Channel Logout" jsonschema_description:"Configures if an external provider can sign users out of Authelia with OpenID Connect Front-Channel Logout 1.0."`
}

// AuthenticationBackendIdentityProvidersOpenIDConnectFrontChannelLogout represents if the providers can sign users out with a
// Front-Channel Logout.
type AuthenticationBackendIdentityProvidersOpenIDConnectFrontChannelLogout struct {
	Enable bool `koanf:"enable" yaml:"enable" toml:"enable" json:"enable" jsonschema:"default=false,title=Enable" jsonschema_description:"Enables the Front-Channel Logout endpoint for every OpenID Connect 1.0 provider."`
}

// AuthenticationBackendIdentityProvidersOpenIDConnectInitiateLogin represents if a third party may initiate a login.
type AuthenticationBackendIdentityProvidersOpenIDConnectInitiateLogin struct {
	Enable bool `koanf:"enable" yaml:"enable" toml:"enable" json:"enable" jsonschema:"default=false,title=Enable" jsonschema_description:"Enables the endpoint a third party uses to initiate a login. Each client must also enable it."`
}

// AuthenticationBackendIdentityProvidersClient represents a single external identity provider.
type AuthenticationBackendIdentityProvidersClient struct {
	OAuth2 *AuthenticationBackendIdentityProvidersClientOAuth2 `koanf:"oauth2" yaml:"oauth2,omitempty" toml:"oauth2,omitempty" json:"oauth2,omitempty" jsonschema:"required,title=OAuth 2.0" jsonschema_description:"The configuration of a provider which uses OAuth 2.0 or OpenID Connect 1.0."`
}

// AuthenticationBackendIdentityProvidersClientOAuth2 represents an external identity provider which uses OAuth 2.0 or
// OpenID Connect 1.0.
type AuthenticationBackendIdentityProvidersClientOAuth2 struct {
	Type    string `koanf:"type" yaml:"type,omitempty" toml:"type,omitempty" json:"type,omitempty" jsonschema:"default=openid_connect,enum=openid_connect,enum=discord,enum=github,title=Type" jsonschema_description:"The type of the external identity provider."`
	Name    string `koanf:"name" yaml:"name,omitempty" toml:"name,omitempty" json:"name,omitempty" jsonschema:"required,title=Name" jsonschema_description:"The display name for this provider shown on the login page."`
	LogoURI string `koanf:"logo_uri" yaml:"logo_uri,omitempty" toml:"logo_uri,omitempty" json:"logo_uri,omitempty" jsonschema:"format=uri,title=Logo URI" jsonschema_description:"The URL of a logo for this provider which is displayed on its sign in button."`
	Issuer  string `koanf:"issuer" yaml:"issuer,omitempty" toml:"issuer,omitempty" json:"issuer,omitempty" jsonschema:"format=uri,title=Issuer" jsonschema_description:"The issuer identifier of the external provider."`

	ClientID     string `koanf:"client_id" yaml:"client_id,omitempty" toml:"client_id,omitempty" json:"client_id,omitempty" jsonschema:"required,title=Client ID" jsonschema_description:"The client identifier issued to Authelia by the external provider."`
	ClientSecret string `koanf:"client_secret" yaml:"client_secret,omitempty" toml:"client_secret,omitempty" json:"client_secret,omitempty" jsonschema:"title=Client Secret" jsonschema_description:"The client secret issued to Authelia by the external provider."`

	Scopes []string `koanf:"scopes" yaml:"scopes,omitempty" toml:"scopes,omitempty" json:"scopes,omitempty" jsonschema:"default=openid,default=profile,default=email,title=Scopes" jsonschema_description:"The scopes requested from the external provider."`

	AuthorizationResponseIssParameterSupported bool `koanf:"authorization_response_iss_parameter_supported" yaml:"authorization_response_iss_parameter_supported" toml:"authorization_response_iss_parameter_supported" json:"authorization_response_iss_parameter_supported" jsonschema:"default=false,title=Authorization Response Issuer Parameter Supported" jsonschema_description:"Requires the external provider to send the iss parameter in the authorization response as described by RFC9207. This is also required when the discovery document advertises support for it."`
	RequirePushedAuthorizationRequests         bool `koanf:"require_pushed_authorization_requests" yaml:"require_pushed_authorization_requests" toml:"require_pushed_authorization_requests" json:"require_pushed_authorization_requests" jsonschema:"default=false,title=Require Pushed Authorization Requests" jsonschema_description:"Sends every authorization request to the external provider as a Pushed Authorization Request as described by RFC9126. Pushed Authorization Requests are also used when the discovery document requires them."`

	AuthorizationParameters map[string]string `koanf:"authorization_parameters" yaml:"authorization_parameters,omitempty" toml:"authorization_parameters,omitempty" json:"authorization_parameters,omitempty" jsonschema:"title=Authorization Parameters" jsonschema_description:"Additional parameters included in every authorization request sent to the external provider. The openid_connect type sends the prompt parameter with the value login unless it is configured here, and parameters with an empty value are not sent."`

	SharedRedirectURI bool `koanf:"shared_redirect_uri" yaml:"shared_redirect_uri" toml:"shared_redirect_uri" json:"shared_redirect_uri" jsonschema:"default=false,title=Shared Redirect URI" jsonschema_description:"Uses the redirect URI shared by every provider configured to use it rather than the redirect URI of this provider. An authorization response delivered to the shared redirect URI must include the iss parameter described by RFC9207."`

	AllowMissingIssuerParameter bool `koanf:"allow_missing_issuer_parameter" yaml:"allow_missing_issuer_parameter" toml:"allow_missing_issuer_parameter" json:"allow_missing_issuer_parameter" jsonschema:"default=false,title=Allow Missing Issuer Parameter" jsonschema_description:"Accepts an authorization response without the iss parameter described by RFC9207 from an external provider which does not support it."`
	AllowUndeclaredPKCE         bool `koanf:"allow_undeclared_pkce" yaml:"allow_undeclared_pkce" toml:"allow_undeclared_pkce" json:"allow_undeclared_pkce" jsonschema:"default=false,title=Allow Undeclared PKCE" jsonschema_description:"Permits an external provider which does not declare the Proof Key for Code Exchange code challenge methods it supports."`
	AllowUntypedLogoutTokens    bool `koanf:"allow_untyped_logout_tokens" yaml:"allow_untyped_logout_tokens" toml:"allow_untyped_logout_tokens" json:"allow_untyped_logout_tokens" jsonschema:"default=false,title=Allow Untyped Logout Tokens" jsonschema_description:"Accepts a Back-Channel Logout Token which does not have the explicit type 'logout+jwt'."`
	AllowIncompleteUserInfo     bool `koanf:"allow_incomplete_userinfo" yaml:"allow_incomplete_userinfo" toml:"allow_incomplete_userinfo" json:"allow_incomplete_userinfo" jsonschema:"default=false,title=Allow Incomplete UserInfo" jsonschema_description:"Accepts a signed UserInfo response which does not have the iss or aud claims."`
	AllowIgnoredLoginPrompt     bool `koanf:"allow_ignored_login_prompt" yaml:"allow_ignored_login_prompt" toml:"allow_ignored_login_prompt" json:"allow_ignored_login_prompt" jsonschema:"default=false,title=Allow Ignored Login Prompt" jsonschema_description:"Permits a provider which was asked to authenticate the user again but reports that it didn't."`
	AllowInvalidAuthTime        bool `koanf:"allow_invalid_auth_time" yaml:"allow_invalid_auth_time" toml:"allow_invalid_auth_time" json:"allow_invalid_auth_time" jsonschema:"default=false,title=Allow Invalid Authentication Time" jsonschema_description:"Permits an ID Token whose auth_time claim is in the future or isn't a number."`
	DisableNonce                bool `koanf:"disable_nonce" yaml:"disable_nonce" toml:"disable_nonce" json:"disable_nonce" jsonschema:"default=false,title=Disable Nonce" jsonschema_description:"Sends no nonce parameter to a provider which doesn't support it."`

	SecurityProfile string `koanf:"security_profile" yaml:"security_profile,omitempty" toml:"security_profile,omitempty" json:"security_profile,omitempty" jsonschema:"default=none,enum=none,enum=fapi1_baseline,enum=fapi1_advanced,enum=fapi2,title=Security Profile" jsonschema_description:"The security profile this provider is held to."`

	ResponseType                   string `koanf:"response_type" yaml:"response_type,omitempty" toml:"response_type,omitempty" json:"response_type,omitempty" jsonschema:"default=code,enum=code,enum=id_token,enum=id_token token,enum=code id_token,enum=code token,enum=code id_token token,title=Response Type" jsonschema_description:"The response type requested from the external provider which decides if the Authorization Code Flow, Implicit Flow, or Hybrid Flow is used."`
	ResponseMode                   string `koanf:"response_mode" yaml:"response_mode,omitempty" toml:"response_mode,omitempty" json:"response_mode,omitempty" jsonschema:"enum=query,enum=form_post,enum=fragment,enum=jwt,enum=query.jwt,enum=form_post.jwt,title=Response Mode" jsonschema_description:"The response mode the external provider is asked to deliver the authorization response with. The default is query for the code response type, and form_post for any other response type."`
	TokenEndpointAuthMethod        string `koanf:"token_endpoint_auth_method" yaml:"token_endpoint_auth_method,omitempty" toml:"token_endpoint_auth_method,omitempty" json:"token_endpoint_auth_method,omitempty" jsonschema:"default=client_secret_basic,enum=client_secret_basic,enum=client_secret_post,enum=client_secret_jwt,enum=private_key_jwt,enum=tls_client_auth,enum=self_signed_tls_client_auth,enum=none,title=Token Endpoint Auth Method" jsonschema_description:"The client authentication method used at the token endpoint."`
	IDTokenSignedResponseAlg       string `koanf:"id_token_signed_response_alg" yaml:"id_token_signed_response_alg,omitempty" toml:"id_token_signed_response_alg,omitempty" json:"id_token_signed_response_alg,omitempty" jsonschema:"enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=RS256,enum=RS384,enum=RS512,title=ID Token Signed Response Algorithm" jsonschema_description:"The JWS algorithm the ID Token must be signed with. When not configured it is selected from the algorithms the discovery document advertises, preferring RS256, and is RS256 when discovery is disabled."`
	UserInfoSignedResponseAlg      string `koanf:"userinfo_signed_response_alg" yaml:"userinfo_signed_response_alg,omitempty" toml:"userinfo_signed_response_alg,omitempty" json:"userinfo_signed_response_alg,omitempty" jsonschema:"enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=RS256,enum=RS384,enum=RS512,title=UserInfo Signed Response Algorithm" jsonschema_description:"The JWS algorithm the UserInfo Response must be signed with. When not configured the UserInfo Response must not be signed."`
	AuthorizationSignedResponseAlg string `koanf:"authorization_signed_response_alg" yaml:"authorization_signed_response_alg,omitempty" toml:"authorization_signed_response_alg,omitempty" json:"authorization_signed_response_alg,omitempty" jsonschema:"enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=RS256,enum=RS384,enum=RS512,title=Authorization Signed Response Algorithm" jsonschema_description:"The JWS algorithm the authorization response must be signed with when the response mode is a signed one. When not configured it is selected from the algorithms the discovery document advertises, and is RS256 when discovery is disabled."`
	TokenEndpointAuthSigningAlg    string `koanf:"token_endpoint_auth_signing_alg" yaml:"token_endpoint_auth_signing_alg,omitempty" toml:"token_endpoint_auth_signing_alg,omitempty" json:"token_endpoint_auth_signing_alg,omitempty" jsonschema:"enum=HS256,enum=HS384,enum=HS512,title=Token Endpoint Auth Signing Algorithm" jsonschema_description:"The JWS algorithm Authelia authenticates to the external provider with when the client authentication method is client_secret_jwt. The default is HS256."`

	TokenEndpointAuthSigningKey AuthenticationBackendIdentityProvidersClientOAuth2SigningKey `koanf:"token_endpoint_auth_signing_key" yaml:"token_endpoint_auth_signing_key,omitempty" toml:"token_endpoint_auth_signing_key,omitempty" json:"token_endpoint_auth_signing_key,omitempty" jsonschema:"title=Token Endpoint Auth Signing Key" jsonschema_description:"The private key Authelia authenticates to the external provider with when the client authentication method is private_key_jwt."`
	RequestObjectSigningKey     AuthenticationBackendIdentityProvidersClientOAuth2SigningKey `koanf:"request_object_signing_key" yaml:"request_object_signing_key,omitempty" toml:"request_object_signing_key,omitempty" json:"request_object_signing_key,omitempty" jsonschema:"title=Request Object Signing Key" jsonschema_description:"The private key Authelia signs every authorization request with as described by RFC9101."`
	DPoPSigningKey              AuthenticationBackendIdentityProvidersClientOAuth2DPoPKey    `koanf:"dpop_signing_key" yaml:"dpop_signing_key,omitempty" toml:"dpop_signing_key,omitempty" json:"dpop_signing_key,omitempty" jsonschema:"title=DPoP Signing Key" jsonschema_description:"The private key the access tokens issued to Authelia are bound to with DPoP as described by RFC9449."`
	TLS                         AuthenticationBackendIdentityProvidersClientOAuth2TLS        `koanf:"tls" yaml:"tls,omitempty" toml:"tls,omitempty" json:"tls,omitempty" jsonschema:"title=TLS" jsonschema_description:"The certificate Authelia presents to the external provider for mutual TLS as described by RFC8705."`

	PKCE                           AuthenticationBackendIdentityProvidersClientOAuth2PKCE          `koanf:"pkce" yaml:"pkce,omitempty" toml:"pkce,omitempty" json:"pkce,omitempty" jsonschema:"title=PKCE" jsonschema_description:"Proof Key for Code Exchange configuration."`
	AuthenticationMethodsReference AuthenticationBackendIdentityProvidersClientOAuth2AMR           `koanf:"authentication_methods_reference" yaml:"authentication_methods_reference,omitempty" toml:"authentication_methods_reference,omitempty" json:"authentication_methods_reference,omitempty" jsonschema:"title=Authentication Methods Reference" jsonschema_description:"Configures the handling of the amr claim from this provider."`
	Discovery                      AuthenticationBackendIdentityProvidersClientOAuth2Discovery     `koanf:"discovery" yaml:"discovery,omitempty" toml:"discovery,omitempty" json:"discovery,omitempty" jsonschema:"title=Discovery" jsonschema_description:"Configures OpenID Connect Discovery 1.0 behavior for this provider."`
	InitiateLogin                  AuthenticationBackendIdentityProvidersClientOAuth2InitiateLogin `koanf:"initiate_login" yaml:"initiate_login,omitempty" toml:"initiate_login,omitempty" json:"initiate_login,omitempty" jsonschema:"title=Initiate Login" jsonschema_description:"Configures if a third party may initiate a login with this provider."`
	Endpoints                      AuthenticationBackendIdentityProvidersClientOAuth2Endpoints     `koanf:"endpoints" yaml:"endpoints,omitempty" toml:"endpoints,omitempty" json:"endpoints,omitempty" jsonschema:"title=Endpoints" jsonschema_description:"Explicit endpoints which override or replace discovery."`

	ClaimsMapping map[string]string `koanf:"claims_mapping" yaml:"claims_mapping,omitempty" toml:"claims_mapping,omitempty" json:"claims_mapping,omitempty" jsonschema:"title=Claims Mapping" jsonschema_description:"Common Expression Language expressions which remap the upstream claims to the result claims 'preferred_username', 'name', 'email', and 'amr', or which refuse the sign in with 'disabled'. Only configured claims are overridden."`

	JSONWebKeys []JWK `koanf:"jwks" yaml:"jwks,omitempty" toml:"jwks,omitempty" json:"jwks,omitempty" jsonschema:"title=JSON Web Keys" jsonschema_description:"Inline JSON Web Keys used to verify ID Tokens instead of fetching them."`
}

// AuthenticationBackendIdentityProvidersClientOAuth2SigningKey represents a private key Authelia signs what it
// sends to an OpenID Connect 1.0 provider with.
type AuthenticationBackendIdentityProvidersClientOAuth2SigningKey struct {
	KeyID     string                  `koanf:"key_id" yaml:"key_id,omitempty" toml:"key_id,omitempty" json:"key_id,omitempty" jsonschema:"maxLength=100,title=Key ID" jsonschema_description:"The ID of this key which must be the one the external provider knows it by. The default is derived from the key."`
	Algorithm string                  `koanf:"algorithm" yaml:"algorithm,omitempty" toml:"algorithm,omitempty" json:"algorithm,omitempty" jsonschema:"enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=RS256,enum=RS384,enum=RS512,title=Algorithm" jsonschema_description:"The JWS algorithm this key is used with. The default is RS256 for an RSA key and the algorithm of the curve for an ECDSA key."`
	Key       CryptographicPrivateKey `koanf:"key" yaml:"key,omitempty" toml:"key,omitempty" json:"key,omitempty" jsonschema:"title=Key" jsonschema_description:"The private key material in Base64 PEM format."`
}

// AuthenticationBackendIdentityProvidersClientOAuth2DPoPKey represents the private key the access tokens of an OpenID
// Connect 1.0 provider are bound to. It has no identifier, as each proof includes the public key.
type AuthenticationBackendIdentityProvidersClientOAuth2DPoPKey struct {
	Algorithm string                  `koanf:"algorithm" yaml:"algorithm,omitempty" toml:"algorithm,omitempty" json:"algorithm,omitempty" jsonschema:"enum=ES256,enum=ES384,enum=ES512,enum=PS256,enum=PS384,enum=PS512,enum=RS256,enum=RS384,enum=RS512,title=Algorithm" jsonschema_description:"The JWS algorithm this key is used with. The default is RS256 for an RSA key and the algorithm of the curve for an ECDSA key."`
	Key       CryptographicPrivateKey `koanf:"key" yaml:"key,omitempty" toml:"key,omitempty" json:"key,omitempty" jsonschema:"title=Key" jsonschema_description:"The private key material in Base64 PEM format."`
}

// AuthenticationBackendIdentityProvidersClientOAuth2TLS represents the certificate Authelia presents to an OpenID Connect
// 1.0 provider.
type AuthenticationBackendIdentityProvidersClientOAuth2TLS struct {
	CertificateChain X509CertificateChain    `koanf:"certificate_chain" yaml:"certificate_chain,omitempty" toml:"certificate_chain,omitempty" json:"certificate_chain,omitempty" jsonschema:"title=Certificate Chain" jsonschema_description:"The certificate chain in Base64 PEM format."`
	PrivateKey       CryptographicPrivateKey `koanf:"private_key" yaml:"private_key,omitempty" toml:"private_key,omitempty" json:"private_key,omitempty" jsonschema:"title=Private Key" jsonschema_description:"The private key of the certificate in Base64 PEM format."`
}

// AuthenticationBackendIdentityProvidersClientOAuth2PKCE represents the PKCE configuration for an OAuth 2.0 provider.
type AuthenticationBackendIdentityProvidersClientOAuth2PKCE struct {
	ChallengeMethod string `koanf:"challenge_method" yaml:"challenge_method,omitempty" toml:"challenge_method,omitempty" json:"challenge_method,omitempty" jsonschema:"default=S256,enum=S256,title=Challenge Method" jsonschema_description:"The PKCE code challenge method."`
}

// AuthenticationBackendIdentityProvidersClientOAuth2AMR represents the amr claim handling for an OAuth 2.0 provider.
type AuthenticationBackendIdentityProvidersClientOAuth2AMR struct {
	Trust    bool     `koanf:"trust" yaml:"trust" toml:"trust" json:"trust" jsonschema:"default=false,title=Trust" jsonschema_description:"Trusts the amr claim from this provider and merges it into the session authentication method references."`
	Default  []string `koanf:"default" yaml:"default,omitempty" toml:"default,omitempty" json:"default,omitempty" jsonschema:"title=Default" jsonschema_description:"The amr values merged into the session authentication method references when this provider does not assert any, or in place of the values it asserts when override is enabled."`
	Override bool     `koanf:"override" yaml:"override" toml:"override" json:"override" jsonschema:"default=false,title=Override" jsonschema_description:"Merges the default amr values into the session authentication method references in place of any values this provider asserts."`
}

// AuthenticationBackendIdentityProvidersClientOAuth2InitiateLogin represents if and how a third party may initiate a login
// with an OpenID Connect 1.0 provider.
type AuthenticationBackendIdentityProvidersClientOAuth2InitiateLogin struct {
	Enable bool   `koanf:"enable" yaml:"enable" toml:"enable" json:"enable" jsonschema:"default=false,title=Enable" jsonschema_description:"Permits a third party to initiate a login with this provider. This has no effect unless it is also enabled for all providers."`
	ID     string `koanf:"id" yaml:"id,omitempty" toml:"id,omitempty" json:"id,omitempty" jsonschema:"title=ID" jsonschema_description:"The last part of the path of the endpoint a third party uses to initiate a login with this provider. The default is the key of the client."`
}

// AuthenticationBackendIdentityProvidersClientOAuth2Discovery represents the discovery configuration for an OAuth 2.0 provider.
type AuthenticationBackendIdentityProvidersClientOAuth2Discovery struct {
	Disable bool `koanf:"disable" yaml:"disable" toml:"disable" json:"disable" jsonschema:"default=false,title=Disable" jsonschema_description:"Disables OpenID Connect Discovery 1.0 requiring all endpoints to be explicitly configured."`
}

// AuthenticationBackendIdentityProvidersClientOAuth2Endpoints represents explicit endpoints for an OAuth 2.0 provider.
type AuthenticationBackendIdentityProvidersClientOAuth2Endpoints struct {
	Authorization string `koanf:"authorization" yaml:"authorization,omitempty" toml:"authorization,omitempty" json:"authorization,omitempty" jsonschema:"format=uri,title=Authorization Endpoint" jsonschema_description:"The authorization endpoint of the external provider."`
	Token         string `koanf:"token" yaml:"token,omitempty" toml:"token,omitempty" json:"token,omitempty" jsonschema:"format=uri,title=Token Endpoint" jsonschema_description:"The token endpoint of the external provider."`
	UserInfo      string `koanf:"userinfo" yaml:"userinfo,omitempty" toml:"userinfo,omitempty" json:"userinfo,omitempty" jsonschema:"format=uri,title=UserInfo Endpoint" jsonschema_description:"The UserInfo endpoint of the external provider."`
	JSONWebKeys   string `koanf:"jwks" yaml:"jwks,omitempty" toml:"jwks,omitempty" json:"jwks,omitempty" jsonschema:"format=uri,title=JSON Web Key Set URI" jsonschema_description:"The JSON Web Key Set URI of the external provider."`

	PushedAuthorizationRequest string `koanf:"pushed_authorization_request" yaml:"pushed_authorization_request,omitempty" toml:"pushed_authorization_request,omitempty" json:"pushed_authorization_request,omitempty" jsonschema:"format=uri,title=Pushed Authorization Request Endpoint" jsonschema_description:"The Pushed Authorization Request endpoint of the external provider."`

	EndSession string `koanf:"end_session" yaml:"end_session,omitempty" toml:"end_session,omitempty" json:"end_session,omitempty" jsonschema:"format=uri,title=End Session Endpoint" jsonschema_description:"The end session endpoint of the external provider. Users are only signed out of the external provider when they sign out of Authelia if this is configured, even if the discovery document has it."`
}
