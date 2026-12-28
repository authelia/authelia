// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"context"
	"crypto/sha512"
	"crypto/tls"
	"crypto/x509"
	"hash"
	"html/template"
	"log/slog"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-resilient/resilient"

	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/clock"
	"authelia.com/provider/oauth2/handler/idjag"
	"authelia.com/provider/oauth2/handler/oauth2"
	"authelia.com/provider/oauth2/handler/oidckb"
	"authelia.com/provider/oauth2/handler/openid"
	"authelia.com/provider/oauth2/handler/par"
	"authelia.com/provider/oauth2/handler/pkce"
	"authelia.com/provider/oauth2/handler/rfc8628"
	"authelia.com/provider/oauth2/handler/rfc8693"
	"authelia.com/provider/oauth2/handler/rfc8705"
	"authelia.com/provider/oauth2/handler/rfc9449"
	"authelia.com/provider/oauth2/i18n"
	"authelia.com/provider/oauth2/token/jwt"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/templates"
	"github.com/authelia/authelia/v4/internal/utils"
)

// NewConfig returns a new *Config given the identity providers configuration, issuer, and templates provider.
func NewConfig(config *schema.IdentityProvidersOpenIDConnect, issuer *Issuer, templates *templates.Provider) (c *Config) {
	c = &Config{
		GlobalSecret:               []byte(utils.HashSHA256FromString(config.HMACSecret)),
		SendDebugMessagesToClients: config.EnableClientDebugMessages,
		MinParameterEntropy:        config.MinimumParameterEntropy,
		HTTPClient:                 NewHTTPClient(nil),
		Lifespans: LifespansConfig{
			IdentityProvidersOpenIDConnectLifespanToken: config.Lifespans.IdentityProvidersOpenIDConnectLifespanToken,
			RFC8628Code:             config.Lifespans.DeviceCode,
			RefreshTokenMaximum:     config.Lifespans.RefreshTokenMaximum,
			RefreshTokenGracePeriod: config.Lifespans.RefreshTokenGracePeriod,
		},
		ProofKeyCodeExchange: ProofKeyCodeExchangeConfig{
			Enforce:                   config.EnforcePKCE == "always",
			EnforcePublicClients:      config.EnforcePKCE != "never",
			AllowPlainChallengeMethod: config.EnablePKCEPlainChallenge,
		},
		PAR: PARConfig{
			Require:            config.RequirePushedAuthorizationRequests,
			RequireRedirectURI: config.RequirePushedAuthorizationRequestsRedirectURI,
			ContextLifespan:    config.Lifespans.PushedAuthorizationRequest,
			URIPrefix:          RedirectURIPrefixPushedAuthorizationRequestURN,
		},
		RFC8693: RFC8693Config{
			TokenTypes:                NewRFC8693TokenTypes(&config.TokenExchange, issuer),
			DefaultRequestedTokenType: defaultRequestedTokenType(&config.TokenExchange),
			MaxActorChainDepth:        config.TokenExchange.MaxActorChainDepth,
		},
		JWTAccessToken: JWTAccessTokenConfig{
			Enable:                       config.Discovery.JWTResponseAccessTokens,
			EnableStatelessIntrospection: config.EnableJWTAccessTokenStatelessIntrospection,
		},
		DPoP: DPoPConfig{
			Enabled:                   config.DPoP.Enabled,
			Enforced:                  config.DPoP.Enforced,
			KeyBinding:                config.DPoP.KeyBinding,
			NonceEnforced:             config.DPoP.NonceEnforced,
			NonceStateless:            config.DPoP.NonceStateless,
			NonceLifespan:             config.DPoP.NonceLifespan,
			ProofLifespan:             config.DPoP.ProofLifespan,
			ClockSkew:                 config.DPoP.ClockSkew,
			StrictRefreshTokenBinding: config.DPoP.StrictRefreshTokenBinding,
			SigningAlgValuesSupported: config.DPoP.AllowedAlgorithms,
		},
		MTLS:                         newMTLSConfig(config.MTLS),
		BackChannelLogoutLifespan:    config.BackChannelLogout.Lifespan,
		BackChannelLogoutConcurrency: config.BackChannelLogout.Concurrency,
		SessionManagementEnabled:     config.SessionManagement.Enabled,
		Strategy: StrategyConfig{
			Audience: NewAudienceStrategy(config.AudienceStrategy),
			Resource: NewResourceStrategy(config.ResourceStrategy),
		},
		JWTSecuredAuthorizationLifespan:                    config.Lifespans.JWTSecuredAuthorization,
		RequireSignedRequestObject:                         config.RequireSignedRequestObject,
		RevokeRefreshTokensExplicit:                        true,
		EnforceRevokeFlowRevokeRefreshTokensExplicitClient: true,
		EnforceClientAssertionIssuerAudience:               !config.EnableClientAssertionLegacyAudience,
		EnableRSA15KeyManagement:                           config.EnableRSA15KeyManagement,
		AccessTokenURIQueryParameterEnabled:                config.EnableAccessTokenURIQueryParameter,
		DisableSpecialUseAddressGuard:                      config.SpecialUseAddressGuard.Disable,
		SpecialUseAddressGuardAllowedNetworks:              config.SpecialUseAddressGuard.AllowedNetworks,
		RFC8628EnableVerificationURIComplete:               config.EnableDeviceCodeVerificationURIComplete,
		ClientCredentialsFlowImplicitGrantRequested:        true,
		Templates:                    templates,
		DiscoverySignedResponseKeyID: config.DiscoverySignedResponseKeyID,
		DiscoverySignedResponseAlg:   config.DiscoverySignedResponseAlg,
	}

	c.Strategy.JWT = NewJWTStrategy(c, issuer)

	if config.Discovery.JWTResponseAccessTokens {
		c.Strategy.Core = oauth2.NewCoreStrategy(c, fmtAutheliaOpaqueOAuth2Token, c.Strategy.JWT)
	} else {
		c.Strategy.Core = oauth2.NewCoreStrategy(c, fmtAutheliaOpaqueOAuth2Token, nil)
	}

	strategyOpenID := &openid.DefaultStrategy{
		Strategy: c.Strategy.JWT,
		Config:   c,
	}

	// The one strategy satisfies both interfaces; they are separate fields because
	// openid.OpenIDConnectTokenStrategy only describes ID Token generation.
	c.Strategy.OpenID, c.Strategy.BackChannelLogout = strategyOpenID, strategyOpenID

	c.Strategy.IDTokenValidation = &openid.DefaultIDTokenValidationStrategy{
		Strategy: c.Strategy.JWT,
	}

	if c.SessionManagementEnabled {
		c.Strategy.SessionState = &SessionStateStrategy{}
	}

	return c
}

// Config is an implementation of the oauthelia2.Configurator.
type Config struct {
	// GlobalSecret is the global secret used to sign and verify signatures.
	GlobalSecret []byte

	// RotatedGlobalSecrets is a list of global secrets that are used to verify signatures.
	RotatedGlobalSecrets [][]byte

	// Issuer is the fallback issuer identifier used when the request does not identify one.
	Issuer string

	// DiscoverySignedResponseKeyID is the key id of the issuer key which signs the discovery metadata.
	DiscoverySignedResponseKeyID string

	// DiscoverySignedResponseAlg is the algorithm which signs the discovery metadata. The discovery metadata is not
	// signed when it and DiscoverySignedResponseKeyID are both empty, or when it is 'none'.
	DiscoverySignedResponseAlg string

	SendDebugMessagesToClients    bool
	DisableRefreshTokenValidation bool
	DisableRefreshTokenRotation   bool
	IncludeRedirectScopeParameter bool

	EnforceClientAssertionIssuerAudience bool

	RequireRequestObjectAudienceAndLifetime bool
	RequestObjectMaximumLifetime            time.Duration

	// EnableRSA15KeyManagement permits the RSA1_5 key management algorithm.
	EnableRSA15KeyManagement bool

	// AccessTokenURIQueryParameterEnabled permits the access token to be sent in the 'access_token' URI query
	// parameter.
	AccessTokenURIQueryParameterEnabled bool

	// DisableSpecialUseAddressGuard permits fetches of client supplied locations to connect to special-use addresses.
	DisableSpecialUseAddressGuard bool

	// SpecialUseAddressGuardAllowedNetworks are the networks the special-use address guard permits connections to.
	SpecialUseAddressGuardAllowedNetworks []*net.IPNet

	// RFC8628EnableVerificationURIComplete includes the verification_uri_complete in device authorization responses.
	RFC8628EnableVerificationURIComplete bool

	BackChannelLogoutLifespan    time.Duration
	BackChannelLogoutConcurrency int

	// SessionManagementEnabled enables OpenID Connect Session Management 1.0.
	SessionManagementEnabled bool

	backChannelLogoutSlots          chan struct{}
	backChannelLogoutSlotsOnce      sync.Once
	backChannelLogoutClientSlots    map[string]chan struct{}
	backChannelLogoutClientSlotsMux sync.Mutex

	JWTScopeField  jwt.JWTScopeFieldEnum
	JWTMaxDuration time.Duration
	JWTClockSkew   time.Duration

	JWTSecuredAuthorizationLifespan time.Duration
	RequireSignedRequestObject      bool

	JWTAccessToken JWTAccessTokenConfig
	DPoP           DPoPConfig
	MTLS           MTLSConfig

	Hash      HashConfig
	Strategy  StrategyConfig
	PAR       PARConfig
	Handlers  HandlersConfig
	Lifespans LifespansConfig
	RFC8693   RFC8693Config
	IDJAG     *IDJAGConfig

	ProofKeyCodeExchange ProofKeyCodeExchangeConfig
	GrantTypeJWTBearer   GrantTypeJWTBearerConfig

	TokenURL string

	RFC8628UserVerificationURL string

	RevokeRefreshTokensExplicit                        bool
	EnforceRevokeFlowRevokeRefreshTokensExplicitClient bool
	EnforceJWTProfileAccessTokens                      bool
	ClientCredentialsFlowImplicitGrantRequested        bool

	TokenEntropy        int
	MinParameterEntropy int

	SanitationWhiteList []string
	AllowedPrompts      []string
	RefreshTokenScopes  []string

	HTTPClient     *resilient.Client
	MessageCatalog i18n.MessageCatalog

	Templates *templates.Provider
}

// GetJWTStrategy returns the JWT strategy.
func (c *Config) GetJWTStrategy(ctx context.Context) jwt.Strategy {
	return c.Strategy.JWT
}

// RFC8693Config holds specific oauthelia2.Configurator information for RFC8693 Token Exchange.
type RFC8693Config struct {
	TokenTypes                map[string]oauthelia2.RFC8693TokenType
	DefaultRequestedTokenType string
	MaxActorChainDepth        int
}

// LifespansConfig holds specific oauthelia2.Configurator information for token lifespans.
type LifespansConfig struct {
	schema.IdentityProvidersOpenIDConnectLifespanToken

	VerifiableCredentialsNonce time.Duration

	RFC8628Code    time.Duration
	RFC8628Polling time.Duration

	RefreshTokenMaximum     time.Duration
	RefreshTokenGracePeriod time.Duration
}

// HashConfig holds specific oauthelia2.Configurator information for hashing.
type HashConfig struct {
	HMAC func() (h hash.Hash)
}

// StrategyConfig holds specific oauthelia2.Configurator information for various strategies.
type StrategyConfig struct {
	Core                            oauth2.CoreStrategy
	OpenID                          openid.OpenIDConnectTokenStrategy
	Audience                        oauthelia2.AudienceStrategy
	Resource                        oauthelia2.ResourceStrategy
	Scope                           oauthelia2.ScopeStrategy
	JWT                             jwt.Strategy
	JWKSFetcher                     jwt.JWKSFetcherStrategy
	ClientAuthentication            oauthelia2.ClientAuthenticationStrategy
	AuthorizeErrorFieldResponse     oauthelia2.AuthorizeErrorFieldResponseStrategy
	TokenEndpointClientAuth         oauthelia2.EndpointClientAuthStrategy
	RevocationEndpointClientAuth    oauthelia2.EndpointClientAuthStrategy
	IntrospectionEndpointClientAuth oauthelia2.EndpointClientAuthStrategy
	IDTokenValidation               oauthelia2.TokenValidationStrategy
	DPoP                            oauthelia2.DPoPStrategy
	BackChannelLogout               oauthelia2.BackChannelLogoutTokenStrategy
	SessionState                    oauthelia2.SessionStateStrategy
}

// JWTAccessTokenConfig represents the JWT Access Token config.
type JWTAccessTokenConfig struct {
	Enable                       bool
	EnableStatelessIntrospection bool
}

// DPoPConfig holds specific oauthelia2.Configurator information for RFC9449 Demonstrating Proof of Possession.
type DPoPConfig struct {
	Enabled                   bool
	Enforced                  bool
	KeyBinding                bool
	NonceEnforced             bool
	NonceStateless            bool
	StrictRefreshTokenBinding bool
	SigningAlgValuesSupported []string

	ClockSkew     time.Duration
	NonceLifespan time.Duration
	ProofLifespan time.Duration
}

// PARConfig holds specific oauthelia2.Configurator information for Pushed Authorization Requests.
type PARConfig struct {
	Require            bool
	RequireRedirectURI bool
	URIPrefix          string
	ContextLifespan    time.Duration
}

// HandlersConfig holds specific oauthelia2.Configurator handlers configuration information.
type HandlersConfig struct {
	// ResponseMode provides an extension handler for custom response modes.
	ResponseMode oauthelia2.ResponseModeHandlers

	// ResponseModeParameter provides an extension handler for custom response mode parameters added later after the
	// response mode is assured.
	ResponseModeParameter oauthelia2.ResponseModeParameterHandlers

	// AuthorizeEndpoint is a list of handlers that are called before the authorization endpoint is served.
	AuthorizeEndpoint oauthelia2.AuthorizeEndpointHandlers

	// TokenEndpoint is a list of handlers that are called before the token endpoint is served.
	TokenEndpoint oauthelia2.TokenEndpointHandlers

	// TokenIntrospection is a list of handlers that are called before the token introspection endpoint is served.
	TokenIntrospection oauthelia2.TokenIntrospectionHandlers

	// Revocation is a list of handlers that are called before the revocation endpoint is served.
	Revocation oauthelia2.RevocationHandlers

	// PushedAuthorizeEndpoint is a list of handlers that are called before the PAR endpoint is served.
	PushedAuthorizeEndpoint oauthelia2.PushedAuthorizeEndpointHandlers

	RFC8628DeviceAuthorizeEndpoint oauthelia2.RFC8628DeviceAuthorizeEndpointHandlers

	RFC8628UserAuthorizeEndpoint oauthelia2.RFC8628UserAuthorizeEndpointHandlers

	// AuthorizeEndpointBinding is a list of handlers which bind a sender-constrained credential to an authorization
	// response.
	AuthorizeEndpointBinding oauthelia2.AuthorizeEndpointBindingHandlers

	// TokenEndpointBinding is a list of handlers which bind a sender-constrained credential to a token response.
	TokenEndpointBinding oauthelia2.TokenEndpointBindingHandlers

	// RFC8628DeviceAuthorizeEndpointBinding is a list of handlers which bind a sender-constrained credential to a
	// device authorization response.
	RFC8628DeviceAuthorizeEndpointBinding oauthelia2.RFC8628DeviceAuthorizeEndpointBindingHandlers

	// RFC7591ClientRegistrationEndpoint is a list of handlers that are called before the RFC 7591 Dynamic Client
	// Registration endpoint is served. It is empty as this Authorization Server does not serve that endpoint.
	RFC7591ClientRegistrationEndpoint oauthelia2.RFC7591ClientRegistrationEndpointHandlers

	// RFC7592ClientConfigurationEndpoint is a list of handlers that are called before the RFC 7592 Dynamic Client
	// Registration Management endpoint is served. It is empty as this Authorization Server does not serve that
	// endpoint.
	RFC7592ClientConfigurationEndpoint oauthelia2.RFC7592ClientConfigurationEndpointHandlers
}

// GrantTypeJWTBearerConfig holds specific oauthelia2.Configurator information for the JWT Bearer Grant Type.
type GrantTypeJWTBearerConfig struct {
	OptionalClientAuth bool
	OptionalJTIClaim   bool
	OptionalIssuedDate bool
}

// ProofKeyCodeExchangeConfig holds specific oauthelia2.Configurator information for PKCE.
type ProofKeyCodeExchangeConfig struct {
	Enforce                       bool
	EnforcePublicClients          bool
	AllowPlainChallengeMethod     bool
	MissingVerifierInvalidRequest bool
}

// StatelessJWTStrategy is a strategy which handles stateless JWT profile access tokens.
type StatelessJWTStrategy struct {
	jwt.Strategy
	oauth2.CoreStrategy
}

// LoadHandlers reloads the handlers based on the current configuration.
func (c *Config) LoadHandlers(store *Store) {
	validator := openid.NewOpenIDConnectRequestValidator(c.Strategy.JWT, c)

	refreshTokenScopes := c.GetRefreshTokenScopes(context.Background())

	var (
		handlerDPoPAuthorize       any
		handlerDPoPDeviceAuthorize any
		handlerDPoPToken           any

		handlerMTLSToken any

		handlerTxnToken any

		handlerKeyBindingAuthorize       any
		handlerKeyBindingDeviceAuthorize any
		handlerKeyBindingUserAuthorize   any
		handlerKeyBindingToken           any
	)

	if _, ok := c.RFC8693.TokenTypes[TokenTypeTxnToken]; ok {
		handlerTxnToken = &rfc8693.TxnTokenTypeHandler{Config: c, Strategy: c.Strategy.JWT, Storage: store}
	}

	if c.DPoP.Enabled {
		c.Strategy.DPoP = rfc9449.NewDefaultStrategy(c, store)

		handlerDPoPAuthorize = &rfc9449.AuthorizeHandler{Config: c}
		handlerDPoPDeviceAuthorize = &rfc9449.DeviceAuthorizeHandler{Config: c}
		handlerDPoPToken = &rfc9449.Handler{Config: c, Strategy: c.Strategy.DPoP}

		if c.DPoP.KeyBinding {
			handlerKeyBindingAuthorize = &oidckb.AuthorizeHandler{Config: c}
			handlerKeyBindingDeviceAuthorize = &oidckb.DeviceAuthorizeHandler{Config: c}
			handlerKeyBindingUserAuthorize = &oidckb.UserAuthorizeHandler{Config: c}
			handlerKeyBindingToken = &oidckb.Handler{Config: c}
		} else {
			// Grants granted key binding while it was enabled can't keep their ID Token confirmation, so they're refused
			// rather than redeemed for an ID Token which silently drops it.
			handlerKeyBindingToken = &keyBindingDisabledTokenBindingHandler{}
		}
	} else {
		// Grants bound while DPoP was enabled can't have their binding verified, so they're refused rather than
		// redeemed without a proof.
		handlerDPoPToken = &dpopDisabledTokenBindingHandler{}
	}

	if c.MTLS.Enabled {
		handlerMTLSToken = &rfc8705.Handler{Config: c}
	} else {
		// Grants bound while mutual-TLS was enabled can't have their binding verified, so they're refused rather than
		// redeemed without the certificate.
		handlerMTLSToken = &mtlsDisabledTokenBindingHandler{}
	}

	var statelessJWT any

	if c.JWTAccessToken.Enable && c.JWTAccessToken.EnableStatelessIntrospection {
		stateless := &oauth2.StatelessJWTValidator{
			StatelessJWTStrategy: &StatelessJWTStrategy{
				Strategy:     c.Strategy.JWT,
				CoreStrategy: c.Strategy.Core,
			},
			Config: c,
		}

		if store != nil {
			stateless.Clients = store
		}

		statelessJWT = stateless
	}

	var (
		handlerIDJAGIssue  any
		handlerIDJAGRedeem any
	)

	if _, ok := c.RFC8693.TokenTypes[TokenTypeIDJAG]; ok {
		handlerIDJAGIssue = &idjag.IssueHandler{Config: c, Strategy: c.Strategy.JWT, Storage: store}
	}

	if c.IDJAG != nil && len(c.IDJAG.TrustedIssuers) != 0 {
		handlerIDJAGRedeem = &idjag.RedeemHandler{
			Config:  c,
			Storage: store,
			HandleHelper: &oauth2.HandleHelper{
				AccessTokenStrategy: c.Strategy.Core,
				AccessTokenStorage:  store,
				Config:              c,
			},
		}
	}

	handlers := []any{
		handlerDPoPAuthorize,
		handlerDPoPDeviceAuthorize,
		handlerKeyBindingAuthorize,
		handlerKeyBindingDeviceAuthorize,

		&oauth2.AuthorizeExplicitGrantHandler{
			AccessTokenStrategy:    c.Strategy.Core,
			RefreshTokenStrategy:   c.Strategy.Core,
			AuthorizeCodeStrategy:  c.Strategy.Core,
			CoreStorage:            store,
			TokenRevocationStorage: store,
			Config:                 c,
		},
		&oauth2.AuthorizeImplicitGrantTypeHandler{
			AccessTokenStrategy: c.Strategy.Core,
			AccessTokenStorage:  store,
			Config:              c,
		},
		&oauth2.ClientCredentialsGrantHandler{
			HandleHelper: &oauth2.HandleHelper{
				AccessTokenStrategy: c.Strategy.Core,
				AccessTokenStorage:  store,
				Config:              c,
			},
			Config: c,
		},
		&oauth2.RefreshTokenGrantHandler{
			AccessTokenStrategy:    c.Strategy.Core,
			RefreshTokenStrategy:   c.Strategy.Core,
			TokenRevocationStorage: store,
			Config:                 c,
		},
		&rfc8628.DeviceAuthorizeHandler{
			Storage:  store,
			Strategy: c.Strategy.Core,
			Config:   c,
		},
		&rfc8628.DeviceAuthorizeTokenEndpointHandler{
			CodeTokenEndpointHandler: &rfc8628.DeviceCodeTokenHandler{
				Strategy: c.Strategy.Core,
				Storage:  store,
				Config:   c,
			},
			AccessTokenStrategy:    c.Strategy.Core,
			RefreshTokenStrategy:   c.Strategy.Core,
			CoreStorage:            store,
			TokenRevocationStorage: store,
			Config:                 c,
		},

		&openid.OpenIDConnectExplicitHandler{
			IDTokenHandleHelper: &openid.IDTokenHandleHelper{
				IDTokenStrategy: c.Strategy.OpenID,
			},
			OpenIDConnectRequestValidator: validator,
			AuthorizeCodeStrategy:         c.Strategy.Core,
			OpenIDConnectRequestStorage:   store,
			Config:                        c,
		},
		&openid.OpenIDConnectImplicitHandler{
			AuthorizeImplicitGrantTypeHandler: &oauth2.AuthorizeImplicitGrantTypeHandler{
				AccessTokenStrategy: c.Strategy.Core,
				AccessTokenStorage:  store,
				Config:              c,
			},
			IDTokenHandleHelper: &openid.IDTokenHandleHelper{
				IDTokenStrategy: c.Strategy.OpenID,
			},
			OpenIDConnectRequestValidator: validator,
			OpenIDConnectRequestStorage:   store,
			Config:                        c,
		},
		&openid.OpenIDConnectHybridHandler{
			AuthorizeExplicitGrantHandler: &oauth2.AuthorizeExplicitGrantHandler{
				AccessTokenStrategy:   c.Strategy.Core,
				RefreshTokenStrategy:  c.Strategy.Core,
				AuthorizeCodeStrategy: c.Strategy.Core,
				CoreStorage:           store,
				Config:                c,
			},
			Config: c,
			AuthorizeImplicitGrantTypeHandler: &oauth2.AuthorizeImplicitGrantTypeHandler{
				AccessTokenStrategy: c.Strategy.Core,
				AccessTokenStorage:  store,
				Config:              c,
			},
			IDTokenHandleHelper: &openid.IDTokenHandleHelper{
				IDTokenStrategy: c.Strategy.OpenID,
			},
			OpenIDConnectRequestValidator: validator,
			OpenIDConnectRequestStorage:   store,
		},
		&openid.OpenIDConnectRefreshHandler{
			IDTokenHandleHelper: &openid.IDTokenHandleHelper{
				IDTokenStrategy: c.Strategy.OpenID,
			},
			Config: c,
		},
		&openid.OpenIDConnectDeviceAuthorizeHandler{
			OpenIDConnectRequestStorage:   store,
			OpenIDConnectRequestValidator: validator,
			CodeTokenEndpointHandler: &rfc8628.DeviceCodeTokenHandler{
				Strategy: c.Strategy.Core,
				Storage:  store,
				Config:   c,
			},
			Config: c,
			IDTokenHandleHelper: &openid.IDTokenHandleHelper{
				IDTokenStrategy: c.Strategy.OpenID,
			},
		},
		handlerKeyBindingUserAuthorize,
		&rfc8628.UserAuthorizeHandler{
			Storage:  store,
			Strategy: c.Strategy.Core,
			Config:   c,
		},

		statelessJWT,
		&oauth2.CoreValidator{
			CoreStrategy: c.Strategy.Core,
			CoreStorage:  store,
			Config:       c,
		},

		&oauth2.TokenRevocationHandler{
			AccessTokenStrategy:    c.Strategy.Core,
			RefreshTokenStrategy:   c.Strategy.Core,
			TokenRevocationStorage: store,
			Config:                 c,
		},

		&pkce.Handler{
			AuthorizeCodeStrategy: c.Strategy.Core,
			Storage:               store,
			Config:                c,
		},

		&par.PushedAuthorizeHandler{
			Storage: store,
			Config:  c,
		},

		&rfc8693.TokenExchangeGrantHandler{
			Config:           c,
			ScopeStrategy:    c.Strategy.Scope,
			AudienceStrategy: c.Strategy.Audience,
			ResourceStrategy: c.Strategy.Resource,
		},
		&rfc8693.AccessTokenTypeHandler{
			Config:                 c,
			AccessTokenLifespan:    c.Lifespans.AccessToken,
			RefreshTokenLifespan:   c.Lifespans.RefreshToken,
			RefreshTokenScopes:     refreshTokenScopes,
			ScopeStrategy:          c.Strategy.Scope,
			CoreStrategy:           c.Strategy.Core,
			Storage:                store,
			TokenRevocationStorage: store,
		},
		&rfc8693.RefreshTokenTypeHandler{
			Config:                 c,
			RefreshTokenLifespan:   c.Lifespans.RefreshToken,
			RefreshTokenScopes:     refreshTokenScopes,
			ScopeStrategy:          c.Strategy.Scope,
			CoreStrategy:           c.Strategy.Core,
			Storage:                store,
			TokenRevocationStorage: store,
		},
		&rfc8693.IDTokenTypeHandler{
			Config:             c,
			Strategy:           c.Strategy.JWT,
			IssueStrategy:      c.Strategy.OpenID,
			ValidationStrategy: &IDTokenSubjectValidationStrategy{TokenValidationStrategy: &openid.DefaultIDTokenValidationStrategy{Strategy: c.Strategy.JWT}},
			Storage:            store,
		},
		handlerIDJAGIssue,
		handlerTxnToken,
		&rfc8693.ActorTokenValidationHandler{},

		&oauthelia2.DefaultResponseModeHandler{
			Config: c,
		},
		&oauthelia2.RFC9207ResponseModeParameterHandler{
			Config: c,
		},
		&oauthelia2.SessionStateResponseModeParameterHandler{
			Config: c,
		},

		handlerDPoPToken,
		handlerMTLSToken,
		handlerKeyBindingToken,
		handlerIDJAGRedeem,
	}

	x := HandlersConfig{
		ResponseMode: []oauthelia2.ResponseModeHandler{&oauthelia2.DefaultResponseModeHandler{Config: c}},
	}

	for _, handler := range handlers {
		x.Append(handler)
	}

	c.Handlers = x
}

// Append registers a handler against every endpoint list whose interface it satisfies. A handler commonly satisfies
// several, and a nil handler is one the configuration did not enable, so it is skipped rather than registered.
func (h *HandlersConfig) Append(handler any) {
	if handler == nil {
		return
	}

	if x, ok := handler.(oauthelia2.AuthorizeEndpointHandler); ok {
		h.AuthorizeEndpoint.Append(x)
	}

	if x, ok := handler.(oauthelia2.RFC8628DeviceAuthorizeEndpointHandler); ok {
		h.RFC8628DeviceAuthorizeEndpoint.Append(x)
	}

	if x, ok := handler.(oauthelia2.RFC8628UserAuthorizeEndpointHandler); ok {
		h.RFC8628UserAuthorizeEndpoint.Append(x)
	}

	if x, ok := handler.(oauthelia2.TokenEndpointHandler); ok {
		h.TokenEndpoint.Append(x)
	}

	if x, ok := handler.(oauthelia2.TokenIntrospector); ok {
		h.TokenIntrospection.Append(x)
	}

	if x, ok := handler.(oauthelia2.RevocationHandler); ok {
		h.Revocation.Append(x)
	}

	if x, ok := handler.(oauthelia2.PushedAuthorizeEndpointHandler); ok {
		h.PushedAuthorizeEndpoint.Append(x)
	}

	if x, ok := handler.(oauthelia2.ResponseModeHandler); ok {
		h.ResponseMode.Append(x)
	}

	if x, ok := handler.(oauthelia2.ResponseModeParameterHandler); ok {
		h.ResponseModeParameter.Append(x)
	}

	if x, ok := handler.(oauthelia2.AuthorizeEndpointBindingHandler); ok {
		h.AuthorizeEndpointBinding.Append(x)
	}

	if x, ok := handler.(oauthelia2.RFC8628DeviceAuthorizeEndpointBindingHandler); ok {
		h.RFC8628DeviceAuthorizeEndpointBinding.Append(x)
	}

	if x, ok := handler.(oauthelia2.TokenEndpointBindingHandler); ok {
		h.TokenEndpointBinding.Append(x)
	}
}

// GetAllowedPrompts returns the allowed prompts.
func (c *Config) GetAllowedPrompts(ctx context.Context) (prompts []string) {
	if len(c.AllowedPrompts) == 0 {
		c.AllowedPrompts = []string{PromptNone, PromptLogin, PromptConsent, PromptSelectAccount}
	}

	return c.AllowedPrompts
}

// GetEnforcePKCE returns the enforcement of PKCE.
func (c *Config) GetEnforcePKCE(ctx context.Context) (enforce bool) {
	return c.ProofKeyCodeExchange.Enforce
}

// GetAllowPublicClientsWithoutPKCE returns true if public clients may use the authorization code flow without PKCE.
func (c *Config) GetAllowPublicClientsWithoutPKCE(ctx context.Context) (allow bool) {
	return !c.GetEnforcePKCE(ctx) && !c.ProofKeyCodeExchange.EnforcePublicClients
}

// GetEnablePKCEPlainChallengeMethod returns the enable PKCE plain challenge method.
func (c *Config) GetEnablePKCEPlainChallengeMethod(ctx context.Context) (enable bool) {
	return c.ProofKeyCodeExchange.AllowPlainChallengeMethod
}

// GetPKCEMissingVerifierInvalidRequest returns true if a token request which omits the 'code_verifier' for an
// authorization code issued with a 'code_challenge' fails as 'invalid_request' rather than 'invalid_grant'.
func (c *Config) GetPKCEMissingVerifierInvalidRequest(ctx context.Context) (enable bool) {
	return c.ProofKeyCodeExchange.MissingVerifierInvalidRequest
}

// GetGrantTypeJWTBearerCanSkipClientAuth returns the grant type JWT bearer can skip client auth.
func (c *Config) GetGrantTypeJWTBearerCanSkipClientAuth(ctx context.Context) (skip bool) {
	return c.GrantTypeJWTBearer.OptionalClientAuth
}

// GetGrantTypeJWTBearerIDOptional returns the grant type JWT bearer ID optional.
func (c *Config) GetGrantTypeJWTBearerIDOptional(ctx context.Context) (optional bool) {
	return c.GrantTypeJWTBearer.OptionalJTIClaim
}

// GetGrantTypeJWTBearerIssuedDateOptional returns the grant type JWT bearer issued date optional.
func (c *Config) GetGrantTypeJWTBearerIssuedDateOptional(ctx context.Context) (optional bool) {
	return c.GrantTypeJWTBearer.OptionalIssuedDate
}

// GetJWTMaxDuration returns the JWT max duration.
func (c *Config) GetJWTMaxDuration(ctx context.Context) (duration time.Duration) {
	if c.JWTMaxDuration == 0 {
		c.JWTMaxDuration = time.Hour * 24
	}

	return c.JWTMaxDuration
}

// GetJWTClockSkew returns how far into the future an 'iat' or 'nbf' claim may be in a JWT received from a client.
// Defaults to 10 seconds when zero, is disabled when negative, and is capped at 60 seconds.
func (c *Config) GetJWTClockSkew(ctx context.Context) (skew time.Duration) {
	switch {
	case c.JWTClockSkew == 0:
		return jwtClockSkewDefault
	case c.JWTClockSkew < 0:
		return 0
	default:
		return min(c.JWTClockSkew, jwtClockSkewMaximum)
	}
}

// GetRedirectSecureChecker returns nil so the redirect URL security is validated by
// oauthelia2.IsRedirectURISecureForClient which only permits the 'http' scheme for native clients using a loopback
// redirect URI.
func (c *Config) GetRedirectSecureChecker(ctx context.Context) func(context.Context, *url.URL) (secure bool) {
	return nil
}

// GetIncludeRedirectScopeParam returns true if the granted scopes are returned as the 'scope' parameter of an
// authorization response of the authorization code flow, which RFC6749 Section 4.1.2 does not define.
func (c *Config) GetIncludeRedirectScopeParam(ctx context.Context) (include bool) {
	return c.IncludeRedirectScopeParameter
}

// GetSanitationWhiteList is a whitelist of form values that are required by the token endpoint. These values
// are safe for storage in a database (cleartext).
func (c *Config) GetSanitationWhiteList(ctx context.Context) (whitelist []string) {
	return c.SanitationWhiteList
}

// GetJWTScopeField returns the JWT scope field.
func (c *Config) GetJWTScopeField(ctx context.Context) (field jwt.JWTScopeFieldEnum) {
	if c.JWTScopeField == jwt.JWTScopeFieldUnset {
		c.JWTScopeField = jwt.JWTScopeFieldList
	}

	return c.JWTScopeField
}

// GetIssuer returns the issuer identifier derived from the request, or the configured fallback when the request does
// not identify one.
func (c *Config) GetIssuer(ctx context.Context) (issuer string) {
	if octx := c.GetContext(ctx); octx != nil {
		if iss, err := octx.IssuerURL(); err == nil {
			return iss.String()
		}
	}

	return c.Issuer
}

// GetIntrospectionJWTResponseStrategy returns jwt.Signer for Introspection JWT Responses.
func (c *Config) GetIntrospectionJWTResponseStrategy(ctx context.Context) jwt.Strategy {
	return c.Strategy.JWT
}

// GetDisableRefreshTokenValidation returns the disable refresh token validation flag.
func (c *Config) GetDisableRefreshTokenValidation(ctx context.Context) (disable bool) {
	return c.DisableRefreshTokenValidation
}

// GetDisableRefreshTokenRotation returns the disable refresh token rotation flag.
func (c *Config) GetDisableRefreshTokenRotation(ctx context.Context) (disable bool) {
	return c.DisableRefreshTokenRotation
}

// GetJWTSecuredAuthorizeResponseModeLifespan returns the configured JWT Secured Authorization lifespan.
func (c *Config) GetJWTSecuredAuthorizeResponseModeLifespan(ctx context.Context) (lifespan time.Duration) {
	if c.JWTSecuredAuthorizationLifespan.Seconds() <= 0 {
		c.JWTSecuredAuthorizationLifespan = lifespanJWTSecuredAuthorizationDefault
	}

	return c.JWTSecuredAuthorizationLifespan
}

// GetJWTSecuredAuthorizeResponseModeStrategy returns jwt.Signer for JWT Secured Authorization Responses.
func (c *Config) GetJWTSecuredAuthorizeResponseModeStrategy(ctx context.Context) (strategy jwt.Strategy) {
	return c.Strategy.JWT
}

// GetAccessTokenLifespan returns the access token lifespan.
func (c *Config) GetAccessTokenLifespan(ctx context.Context) (lifespan time.Duration) {
	if c.Lifespans.AccessToken.Seconds() <= 0 {
		c.Lifespans.AccessToken = lifespanTokenDefault
	}

	return c.Lifespans.AccessToken
}

// GetRefreshTokenLifespan returns the refresh token lifespan.
func (c *Config) GetRefreshTokenLifespan(ctx context.Context) (lifespan time.Duration) {
	if c.Lifespans.RefreshToken.Seconds() <= 0 {
		c.Lifespans.RefreshToken = lifespanRefreshTokenDefault
	}

	return c.Lifespans.RefreshToken
}

// GetRefreshTokenMaximumLifespan returns the maximum lifespan of the refresh tokens of a grant. A value of 0 applies no
// limit.
func (c *Config) GetRefreshTokenMaximumLifespan(ctx context.Context) (lifespan time.Duration) {
	return c.Lifespans.RefreshTokenMaximum
}

// GetRefreshTokenGracePeriod returns the time a rotated refresh token remains redeemable after it is first redeemed. A
// value of 0 disables the grace period.
func (c *Config) GetRefreshTokenGracePeriod(ctx context.Context) (grace time.Duration) {
	return c.Lifespans.RefreshTokenGracePeriod
}

// GetDisableRefreshTokenExpirationParameters returns false as the refresh token expiration parameters are always
// included in token responses, refresh token introspection responses, and the authorization server metadata.
func (c *Config) GetDisableRefreshTokenExpirationParameters(ctx context.Context) (disable bool) {
	return false
}

// GetIDTokenLifespan returns the ID token lifespan.
func (c *Config) GetIDTokenLifespan(ctx context.Context) (lifespan time.Duration) {
	if c.Lifespans.IDToken.Seconds() <= 0 {
		c.Lifespans.IDToken = lifespanTokenDefault
	}

	return c.Lifespans.IDToken
}

// GetAuthorizeCodeLifespan returns the authorization code lifespan.
func (c *Config) GetAuthorizeCodeLifespan(ctx context.Context) (lifespan time.Duration) {
	if c.Lifespans.AuthorizeCode.Seconds() <= 0 {
		c.Lifespans.AuthorizeCode = lifespanAuthorizeCodeDefault
	}

	return c.Lifespans.AuthorizeCode
}

// GetRFC8628CodeLifespan returns the RFC8628 device code lifespan.
func (c *Config) GetRFC8628CodeLifespan(ctx context.Context) time.Duration {
	if c.Lifespans.RFC8628Code.Seconds() <= 0 {
		c.Lifespans.RFC8628Code = lifespanRFC8628CodeDefault
	}

	return c.Lifespans.RFC8628Code
}

// GetPushedAuthorizeContextLifespan is the lifespan of the short-lived PAR context.
func (c *Config) GetPushedAuthorizeContextLifespan(ctx context.Context) (lifespan time.Duration) {
	if c.PAR.ContextLifespan.Seconds() <= 0 {
		c.PAR.ContextLifespan = lifespanPARContextDefault
	}

	return c.PAR.ContextLifespan
}

// GetVerifiableCredentialsNonceLifespan is the lifespan of the verifiable credentials' nonce.
func (c *Config) GetVerifiableCredentialsNonceLifespan(ctx context.Context) (lifespan time.Duration) {
	if c.Lifespans.VerifiableCredentialsNonce.Seconds() == 0 {
		c.Lifespans.VerifiableCredentialsNonce = lifespanVerifiableCredentialsNonceDefault
	}

	return c.Lifespans.VerifiableCredentialsNonce
}

// GetTokenEntropy returns the token entropy.
func (c *Config) GetTokenEntropy(ctx context.Context) (entropy int) {
	if c.TokenEntropy == 0 {
		c.TokenEntropy = 32
	}

	return c.TokenEntropy
}

// GetGlobalSecretKey returns the global secret as a key without an identifier or an algorithm, as the strategy which
// signs the opaque tokens uses neither. There is no key for a specific algorithm.
func (c *Config) GetGlobalSecretKey(ctx context.Context, algorithm string) (key *oauthelia2.HMACKey, err error) {
	if algorithm != "" || len(c.GlobalSecret) == 0 {
		return nil, nil
	}

	return &oauthelia2.HMACKey{Secret: c.GlobalSecret}, nil
}

// GetGlobalSecretKeyByID returns no key as the global secrets have no identifiers.
func (c *Config) GetGlobalSecretKeyByID(ctx context.Context, id string) (key *oauthelia2.HMACKey, err error) {
	return nil, nil
}

// GetRotatedGlobalSecretKeys returns the rotated global secrets as keys, which are only used to verify.
func (c *Config) GetRotatedGlobalSecretKeys(ctx context.Context) (keys []oauthelia2.HMACKey, err error) {
	for _, secret := range c.RotatedGlobalSecrets {
		keys = append(keys, oauthelia2.HMACKey{Secret: secret})
	}

	return keys, nil
}

// GetHMACAlgorithm returns an empty string as the opaque tokens are signed with the hash function of GetHMACHasher.
func (c *Config) GetHMACAlgorithm(ctx context.Context) (algorithm string) {
	return ""
}

// NewHTTPClient returns the client used for the requests this provider makes to other parties, such as delivering
// Logout Tokens to a client's 'backchannel_logout_uri', which trusts the given certificate pool. A nil pool trusts the
// system certificate pool. Requests are logged to the Authelia logger, and are retried a bounded number of times with a
// short backoff so a retried request completes within the timeouts of the requests the provider makes.
func NewHTTPClient(pool *x509.CertPool) (client *resilient.Client) {
	return resilient.New(
		resilient.WithLogger(slog.New(logging.NewLeveledHandler())),
		resilient.WithRetryMax(httpClientRetryMax),
		resilient.WithRetryWait(httpClientRetryWaitMin, httpClientRetryWaitMax),
		resilient.WithTLSClientConfig(&tls.Config{
			RootCAs:    pool,
			MinVersion: tls.VersionTLS12,
		}),
	)
}

// GetHTTPClient returns the HTTP client provider.
func (c *Config) GetHTTPClient(ctx context.Context) (client *resilient.Client) {
	if c.HTTPClient == nil {
		c.HTTPClient = resilient.New(resilient.WithAttemptTimeout(oauthelia2.DefaultFetchAttemptTimeout))
	}

	return c.HTTPClient
}

// GetRefreshTokenOnlineScopes returns the refresh token online scopes, which give a grant without any of the refresh
// token scopes an online refresh token.
func (c *Config) GetRefreshTokenOnlineScopes(ctx context.Context) (scopes []string) {
	return []string{ScopeOnlineAccess}
}

// GetRefreshTokenScopes returns the refresh token scopes.
func (c *Config) GetRefreshTokenScopes(ctx context.Context) (scopes []string) {
	if c.RefreshTokenScopes == nil {
		c.RefreshTokenScopes = []string{ScopeOffline, ScopeOfflineAccess}
	}

	return c.RefreshTokenScopes
}

// GetScopeStrategy returns the scope strategy.
func (c *Config) GetScopeStrategy(ctx context.Context) (strategy oauthelia2.ScopeStrategy) {
	if c.Strategy.Scope == nil {
		c.Strategy.Scope = oauthelia2.ExactScopeStrategy
	}

	return c.Strategy.Scope
}

// GetAudienceStrategy returns the audience strategy.
func (c *Config) GetAudienceStrategy(ctx context.Context) (strategy oauthelia2.AudienceStrategy) {
	if c.Strategy.Audience == nil {
		c.Strategy.Audience = oauthelia2.DefaultAudienceStrategy
	}

	return c.Strategy.Audience
}

// GetResourceStrategy returns the resource strategy.
func (c *Config) GetResourceStrategy(ctx context.Context) (strategy oauthelia2.ResourceStrategy) {
	if c.Strategy.Resource == nil {
		c.Strategy.Resource = oauthelia2.ExactResourceStrategy
	}

	return c.Strategy.Resource
}

// GetClientCredentialsFlowImplicitGrantRequested returns the client credentials flow implicit grant requested flag.
func (c *Config) GetClientCredentialsFlowImplicitGrantRequested(ctx context.Context) (implicit bool) {
	return c.ClientCredentialsFlowImplicitGrantRequested
}

// GetMinParameterEntropy returns the minimum parameter entropy.
func (c *Config) GetMinParameterEntropy(_ context.Context) (entropy int) {
	if c.MinParameterEntropy == 0 {
		c.MinParameterEntropy = oauthelia2.MinParameterEntropy
	}

	return c.MinParameterEntropy
}

// GetHMACHasher returns the hash function.
func (c *Config) GetHMACHasher(ctx context.Context) func() (h hash.Hash) {
	if c.Hash.HMAC == nil {
		c.Hash.HMAC = sha512.New512_256
	}

	return c.Hash.HMAC
}

// GetSendDebugMessagesToClients returns the send debug messages to clients.
func (c *Config) GetSendDebugMessagesToClients(ctx context.Context) (send bool) {
	return c.SendDebugMessagesToClients
}

// GetJWKSFetcherStrategy returns the JWKS fetcher strategy.
func (c *Config) GetJWKSFetcherStrategy(ctx context.Context) (strategy jwt.JWKSFetcherStrategy) {
	if c.Strategy.JWKSFetcher == nil {
		c.Strategy.JWKSFetcher = oauthelia2.NewDefaultJWKSFetcherStrategy()
	}

	return c.Strategy.JWKSFetcher
}

// GetClientAuthenticationStrategy returns the client authentication strategy.
func (c *Config) GetClientAuthenticationStrategy(ctx context.Context) (strategy oauthelia2.ClientAuthenticationStrategy) {
	return c.Strategy.ClientAuthentication
}

// GetMessageCatalog returns the message catalog.
func (c *Config) GetMessageCatalog(ctx context.Context) (catalog i18n.MessageCatalog) {
	return c.MessageCatalog
}

// GetFormPostHTMLTemplate returns the form post HTML template.
func (c *Config) GetFormPostHTMLTemplate(ctx context.Context) (tmpl *template.Template) {
	if c.Templates == nil {
		return nil
	}

	return c.Templates.GetOpenIDConnectAuthorizeResponseFormPostTemplate()
}

// GetFormPostResponseWriter returns a FormPostResponseWriter which should be utilized for writing the
// form post response type.
func (c *Config) GetFormPostResponseWriter(ctx context.Context) oauthelia2.FormPostResponseWriter {
	return oauthelia2.DefaultFormPostResponseWriter
}

func (c *Config) getEndpointURL(ctx context.Context, path, fallback string) (endpointURL string) {
	var octx Context

	if octx = c.GetContext(ctx); octx == nil {
		return fallback
	}

	switch issuerURL, err := octx.IssuerURL(); err {
	case nil:
		return strings.ToLower(issuerURL.JoinPath(path).String()) //nolint:gosec // The path is a constant.
	default:
		return fallback
	}
}

// GetUseLegacyErrorFormat returns whether to use the legacy error format.
//
// Deprecated: Do not use this flag anymore.
func (c *Config) GetUseLegacyErrorFormat(ctx context.Context) (use bool) {
	return false
}

// GetAuthorizeEndpointHandlers returns the authorize endpoint handlers.
func (c *Config) GetAuthorizeEndpointHandlers(ctx context.Context) (handlers oauthelia2.AuthorizeEndpointHandlers) {
	return c.Handlers.AuthorizeEndpoint
}

// GetTokenEndpointHandlers returns the token endpoint handlers.
func (c *Config) GetTokenEndpointHandlers(ctx context.Context) (handlers oauthelia2.TokenEndpointHandlers) {
	return c.Handlers.TokenEndpoint
}

// GetTokenIntrospectionHandlers returns the token introspection handlers.
func (c *Config) GetTokenIntrospectionHandlers(ctx context.Context) (handlers oauthelia2.TokenIntrospectionHandlers) {
	return c.Handlers.TokenIntrospection
}

// GetRevocationHandlers returns the revocation handlers.
func (c *Config) GetRevocationHandlers(ctx context.Context) (handlers oauthelia2.RevocationHandlers) {
	return c.Handlers.Revocation
}

// GetPushedAuthorizeEndpointHandlers returns the handlers.
func (c *Config) GetPushedAuthorizeEndpointHandlers(ctx context.Context) oauthelia2.PushedAuthorizeEndpointHandlers {
	return c.Handlers.PushedAuthorizeEndpoint
}

// GetPushedAuthorizeRequestURIPrefix is the request URI prefix. This is
// usually 'urn:ietf:params:oauth:request_uri:'.
func (c *Config) GetPushedAuthorizeRequestURIPrefix(ctx context.Context) string {
	if c.PAR.URIPrefix == "" {
		c.PAR.URIPrefix = RedirectURIPrefixPushedAuthorizationRequestURN
	}

	return c.PAR.URIPrefix
}

// GetRequirePushedAuthorizationRequests indicates if the use of Pushed Authorization Requests is globally required.
// In this mode, a client cannot pass authorize parameters at the 'authorize' endpoint. The 'authorize' endpoint
// must contain the PAR request_uri.
func (c *Config) GetRequirePushedAuthorizationRequests(ctx context.Context) (enforce bool) {
	return c.PAR.Require
}

// GetRequireRedirectURIPushedAuthorizationRequests returns true if the 'redirect_uri' parameter is required in Pushed
// Authorization Requests even when the client has a single registered redirect URI.
func (c *Config) GetRequireRedirectURIPushedAuthorizationRequests(ctx context.Context) (require bool) {
	return c.PAR.RequireRedirectURI
}

// GetResponseModeHandlers returns the response mode handlers.
func (c *Config) GetResponseModeHandlers(ctx context.Context) oauthelia2.ResponseModeHandlers {
	return c.Handlers.ResponseMode
}

// GetResponseModeParameterHandlers returns the response mode parameter handlers.
func (c *Config) GetResponseModeParameterHandlers(ctx context.Context) oauthelia2.ResponseModeParameterHandlers {
	return c.Handlers.ResponseModeParameter
}

// GetRevokeRefreshTokensExplicit returns the revoke refresh tokens explicit flag.
func (c *Config) GetRevokeRefreshTokensExplicit(ctx context.Context) (explicit bool) {
	return c.RevokeRefreshTokensExplicit
}

// GetEnforceRevokeFlowRevokeRefreshTokensExplicitClient returns the enforce revoke flow revoke refresh tokens explicit client flag.
func (c *Config) GetEnforceRevokeFlowRevokeRefreshTokensExplicitClient(ctx context.Context) (enforce bool) {
	return c.EnforceRevokeFlowRevokeRefreshTokensExplicitClient
}

// GetAllowedJWTAssertionAudiences returns the audiences which are allowed for JWT assertions.
func (c *Config) GetAllowedJWTAssertionAudiences(ctx context.Context) (audiences []string) {
	var octx Context

	if octx = c.GetContext(ctx); octx == nil {
		return nil
	}

	var (
		issuer *url.URL
		err    error
	)
	if issuer, err = octx.IssuerURL(); err != nil {
		logging.Logger().WithError(err).Error("Error retrieving issuer")
		return nil
	}

	return []string{
		issuer.String(),
		issuer.JoinPath(EndpointPathToken).String(),
		issuer.JoinPath(EndpointPathPushedAuthorizationRequest).String(),
	}
}

// GetRFC8628UserVerificationURL returns the RFC8628 user verification URL.
func (c *Config) GetRFC8628UserVerificationURL(ctx context.Context) string {
	return c.getEndpointURL(ctx, FrontendEndpointPathConsentDeviceAuthorization, c.RFC8628UserVerificationURL)
}

// GetRFC8628TokenPollingInterval returns the RFC8628 token polling interval.
func (c *Config) GetRFC8628TokenPollingInterval(ctx context.Context) (interval time.Duration) {
	if c.Lifespans.RFC8628Polling.Seconds() == 0 {
		c.Lifespans.RFC8628Polling = lifespanRFC8628PollingIntervalDefault
	}

	return c.Lifespans.RFC8628Polling
}

// GetRFC8628DeviceAuthorizeEndpointHandlers returns the RFC8628 Device Authorize Endpoint handlers.
func (c *Config) GetRFC8628DeviceAuthorizeEndpointHandlers(ctx context.Context) oauthelia2.RFC8628DeviceAuthorizeEndpointHandlers {
	return c.Handlers.RFC8628DeviceAuthorizeEndpoint
}

// GetRFC8628UserAuthorizeEndpointHandlers returns the RFC8628 User Authorize Endpoint handlers.
func (c *Config) GetRFC8628UserAuthorizeEndpointHandlers(ctx context.Context) oauthelia2.RFC8628UserAuthorizeEndpointHandlers {
	return c.Handlers.RFC8628UserAuthorizeEndpoint
}

// GetRFC8693TokenTypes returns the RFC8693 token types.
func (c *Config) GetRFC8693TokenTypes(ctx context.Context) map[string]oauthelia2.RFC8693TokenType {
	return c.RFC8693.TokenTypes
}

// GetDefaultRFC8693RequestedTokenType returns the default RFC8693 requested token type.
func (c *Config) GetDefaultRFC8693RequestedTokenType(ctx context.Context) string {
	return c.RFC8693.DefaultRequestedTokenType
}

// GetEnforceJWTProfileAccessTokens returns the enforce JWT profile access tokens flag.
func (c *Config) GetEnforceJWTProfileAccessTokens(ctx context.Context) (enforce bool) {
	return c.EnforceJWTProfileAccessTokens
}

// GetAuthorizeErrorFieldResponseStrategy returns the authorize error field response strategy.
func (c *Config) GetAuthorizeErrorFieldResponseStrategy(ctx context.Context) (strategy oauthelia2.AuthorizeErrorFieldResponseStrategy) {
	if c.Strategy.AuthorizeErrorFieldResponse == nil {
		c.Strategy.AuthorizeErrorFieldResponse = &RedirectAuthorizeErrorFieldResponseStrategy{Config: c}
	}

	return c.Strategy.AuthorizeErrorFieldResponse
}

// GetTokenEndpointClientAuthStrategy returns the Token Endpoint client authentication strategy.
func (c *Config) GetTokenEndpointClientAuthStrategy(ctx context.Context) (strategy oauthelia2.EndpointClientAuthStrategy) {
	if c.Strategy.TokenEndpointClientAuth == nil {
		c.Strategy.TokenEndpointClientAuth = &oauthelia2.TokenEndpointClientAuthStrategy{}
	}

	return c.Strategy.TokenEndpointClientAuth
}

// GetRevocationEndpointClientAuthStrategy returns the Revocation Endpoint client authentication strategy.
func (c *Config) GetRevocationEndpointClientAuthStrategy(ctx context.Context) (strategy oauthelia2.EndpointClientAuthStrategy) {
	if c.Strategy.RevocationEndpointClientAuth == nil {
		c.Strategy.RevocationEndpointClientAuth = &oauthelia2.RevocationEndpointClientAuthStrategy{}
	}

	return c.Strategy.RevocationEndpointClientAuth
}

// GetIntrospectionEndpointClientAuthStrategy returns the Introspection Endpoint client authentication strategy.
func (c *Config) GetIntrospectionEndpointClientAuthStrategy(ctx context.Context) (strategy oauthelia2.EndpointClientAuthStrategy) {
	if c.Strategy.IntrospectionEndpointClientAuth == nil {
		c.Strategy.IntrospectionEndpointClientAuth = &oauthelia2.IntrospectionEndpointClientAuthStrategy{}
	}

	return c.Strategy.IntrospectionEndpointClientAuth
}

// GetIDJAGLifespan returns the lifespan of an issued Identity Assertion JWT Authorization Grant.
func (c *Config) GetIDJAGLifespan(ctx context.Context) (lifespan time.Duration) {
	if c.IDJAG == nil {
		return idjagLifespanDefault
	}

	return c.IDJAG.Lifespan
}

// GetIDJAGSingleUse returns true when an Identity Assertion JWT Authorization Grant may only be redeemed once.
func (c *Config) GetIDJAGSingleUse(ctx context.Context) (single bool) {
	return c.IDJAG == nil || c.IDJAG.SingleUse
}

// GetIDJAGAccessTokenAllowance returns how long an access token issued for an Identity Assertion JWT Authorization
// Grant may outlive the grant.
func (c *Config) GetIDJAGAccessTokenAllowance(ctx context.Context) (allowance time.Duration) {
	if c.IDJAG == nil {
		return 0
	}

	return c.IDJAG.AccessTokenAllowance
}

// GetIDJAGResourceOptional returns true when a client may omit the 'resource' parameter when requesting an Identity
// Assertion JWT Authorization Grant even though its relationship lists resources.
func (c *Config) GetIDJAGResourceOptional(ctx context.Context) (optional bool) {
	return c.IDJAG != nil && c.IDJAG.ResourceOptional
}

// GetDPoPEnabled returns the DPoP enabled flag.
func (c *Config) GetDPoPEnabled(ctx context.Context) (enabled bool) {
	return c.DPoP.Enabled
}

// GetDPoPEnforce returns the DPoP enforcement flag.
func (c *Config) GetDPoPEnforce(ctx context.Context) (enforce bool) {
	return c.DPoP.Enforced
}

// GetDPoPAllowedJWSAlgorithms returns the allowed DPoP JWS algorithms, falling back to the defaults when none are
// configured. This is both the value advertised in the discovery document and the value proofs are validated against.
func (c *Config) GetDPoPAllowedJWSAlgorithms(ctx context.Context) (algs []string) {
	if len(c.DPoP.SigningAlgValuesSupported) == 0 {
		return DPoPSigningAlgValuesSupported()
	}

	return c.DPoP.SigningAlgValuesSupported
}

// GetDPoPClockSkew returns the DPoP clock skew.
func (c *Config) GetDPoPClockSkew(ctx context.Context) (skew time.Duration) {
	return c.DPoP.ClockSkew
}

// GetDPoPNonceRequired returns the DPoP nonce required flag.
func (c *Config) GetDPoPNonceRequired(ctx context.Context) (required bool) {
	return c.DPoP.NonceEnforced
}

// GetDPoPNonceStateless returns true if DPoP nonces carry the time at the server and are authenticated with a key
// derived from the global secret rather than being stored.
func (c *Config) GetDPoPNonceStateless(ctx context.Context) (stateless bool) {
	return c.DPoP.NonceStateless
}

// GetDPoPNonceLifespan returns the DPoP nonce lifespan.
func (c *Config) GetDPoPNonceLifespan(ctx context.Context) (lifespan time.Duration) {
	return c.DPoP.NonceLifespan
}

// GetDPoPStrategy returns the DPoP strategy.
func (c *Config) GetDPoPStrategy(ctx context.Context) (strategy oauthelia2.DPoPStrategy) {
	return c.Strategy.DPoP
}

// GetOIDCKeyBindingEnabled returns the OpenID Connect Key Binding 1.0 enabled flag. It is not combined with the DPoP
// enabled flag: every provider path which consults this one consults that one beside it, as key binding carries no
// meaning without a proof of possession to bind.
func (c *Config) GetOIDCKeyBindingEnabled(ctx context.Context) (enabled bool) {
	return c.DPoP.KeyBinding
}

// GetMTLSEnabled returns true if RFC 8705 Mutual-TLS Client Authentication and Certificate-Bound Access Tokens are
// enabled.
func (c *Config) GetMTLSEnabled(ctx context.Context) (enabled bool) {
	return c.MTLS.Enabled
}

// GetAllowedIntrospectionAudiences returns the audiences an Access Token used to authenticate a request to the
// introspection endpoint may carry. An empty list is not a disabled check: it makes the provider expect the URL the
// request was made to instead, which is the behavior this implementation has always had as it exposes no
// configuration for this value.
func (c *Config) GetAllowedIntrospectionAudiences(ctx context.Context) (audiences []string) {
	return nil
}

// GetDPoPProofLifespan returns the DPoP proof lifespan, which together with the clock skew fixes the window a proof
// is accepted in.
func (c *Config) GetDPoPProofLifespan(ctx context.Context) (lifespan time.Duration) {
	if c.DPoP.ProofLifespan <= 0 {
		return lifespanDPoPProofDefault
	}

	return c.DPoP.ProofLifespan
}

// GetMTLSEnforce returns true if certificate-bound access tokens are required for every client.
func (c *Config) GetMTLSEnforce(ctx context.Context) (enforce bool) {
	return c.MTLS.Enforced
}

// GetMTLSClientCertificateHeader returns the header the configured TLS terminating proxy implementation forwards the
// client certificate in. An empty string means no implementation is configured, so the certificate is only read from
// the TLS connection itself and a forwarded certificate is never read.
func (c *Config) GetMTLSClientCertificateHeader(ctx context.Context) (header string) {
	return c.MTLS.ClientCertificateHeader
}

// GetMTLSClientCertificateChainHeader returns the header the configured TLS terminating proxy implementation forwards
// the client certificate chain in, or an empty string when it forwards none.
func (c *Config) GetMTLSClientCertificateChainHeader(ctx context.Context) (header string) {
	return c.MTLS.ClientCertificateChainHeader
}

// GetMTLSClientCertificateRoots returns the configured trust anchors client certificate chains are validated against
// for the 'tls_client_auth' method, or nil when none are configured, in which case only a chain validated by the TLS
// listener is accepted.
func (c *Config) GetMTLSClientCertificateRoots(ctx context.Context) (roots *x509.CertPool) {
	return c.MTLS.Roots
}

// GetMTLSClientCertificateIntermediates returns the configured intermediate certificates used to build client
// certificate chains, or nil when none are configured.
func (c *Config) GetMTLSClientCertificateIntermediates(ctx context.Context) (intermediates *x509.CertPool) {
	return c.MTLS.Intermediates
}

// GetAllowedIntrospectionScopes returns the scopes an Access Token used to authenticate a request to the
// introspection endpoint may carry. No configuration exposes this value so the provider default of no additional
// scope requirement applies.
func (c *Config) GetAllowedIntrospectionScopes(ctx context.Context) (scopes []string) {
	return nil
}

// GetAcceptBoundTokensWhenBindingDisabled returns false so that a grant or token bound to a DPoP key or a client
// certificate is rejected while that binding method is disabled, rather than being accepted as a bearer credential.
func (c *Config) GetAcceptBoundTokensWhenBindingDisabled(ctx context.Context) (accept bool) {
	return false
}

// GetEnforceSenderConstrainedAccessTokens returns false as no configuration requires every access token to be sender
// constrained by either binding method, each of which is enforced by its own configuration instead.
func (c *Config) GetEnforceSenderConstrainedAccessTokens(ctx context.Context) (enforce bool) {
	return false
}

// GetRFC8628EnforceSenderConstrainedAccessTokens returns false as no configuration requires the tokens of the device
// authorization grant to be sender constrained.
func (c *Config) GetRFC8628EnforceSenderConstrainedAccessTokens(ctx context.Context) (enforce bool) {
	return false
}

// GetCIBAEnforceSenderConstrainedAccessTokens returns false as Client-Initiated Backchannel Authentication is not
// supported.
func (c *Config) GetCIBAEnforceSenderConstrainedAccessTokens(ctx context.Context) (enforce bool) {
	return false
}

// GetEnforceIntrospectionPermission returns false as no configuration restricts which clients may call the
// introspection endpoint.
func (c *Config) GetEnforceIntrospectionPermission(ctx context.Context) (enforce bool) {
	return false
}

// GetRequireStringClientAssertionAudience returns false as no configuration requires the audience of a client
// assertion to be a JSON string.
func (c *Config) GetRequireStringClientAssertionAudience(ctx context.Context) (require bool) {
	return false
}

// GetFAPI2SecurityProfile returns false as no configuration holds the whole provider to the FAPI 2.0 Security Profile.
func (c *Config) GetFAPI2SecurityProfile(ctx context.Context) (enabled bool) {
	return false
}

// GetFAPI1SecurityProfile returns oauthelia2.FAPI1SecurityProfileNone as no configuration holds the whole provider to
// a FAPI 1.0 profile.
func (c *Config) GetFAPI1SecurityProfile(ctx context.Context) (profile oauthelia2.FAPI1SecurityProfile) {
	return oauthelia2.FAPI1SecurityProfileNone
}

// GetAuthorizationSignedResponseAlgValues returns nil so that every algorithm the JARM strategy supports may sign a
// JWT Secured Authorization Response Mode response.
func (c *Config) GetAuthorizationSignedResponseAlgValues(ctx context.Context) (algs []string) {
	return nil
}

// GetIntrospectionSignedResponseAlgValues returns nil so that every algorithm the introspection strategy supports may
// sign an introspection response.
func (c *Config) GetIntrospectionSignedResponseAlgValues(ctx context.Context) (algs []string) {
	return nil
}

// GetEnforceAuthenticationRequirements returns false as no configuration makes an authorization request fail when the
// End-User authentication does not satisfy the requested 'acr_values' and 'max_age'.
func (c *Config) GetEnforceAuthenticationRequirements(ctx context.Context) (enforce bool) {
	return false
}

// GetRFC8628UserCodeRateLimiter returns nil as no configuration exposes a limit on user code attempts.
func (c *Config) GetRFC8628UserCodeRateLimiter(ctx context.Context) (limiter oauthelia2.RFC8628UserCodeRateLimiter) {
	return nil
}

// GetClock returns nil which selects the system time.
func (c *Config) GetClock(ctx context.Context) (clock clock.Clock) {
	return nil
}

// GetIntrospectionEndpointClientAuthDisabled returns false as the introspection endpoint always requires client
// authentication in this implementation.
func (c *Config) GetIntrospectionEndpointClientAuthDisabled(ctx context.Context) (disabled bool) {
	return false
}

// GetDisableClientAssertionIssuerAudience returns true when a JWT client authentication assertion is not required to
// carry this server's issuer identifier as the sole value of its 'aud' claim as RFC 10070 Section 4 requires.
func (c *Config) GetDisableClientAssertionIssuerAudience(ctx context.Context) (disable bool) {
	return !c.EnforceClientAssertionIssuerAudience
}

// GetRequireSignedRequestObject indicates if all authorization requests must be provided as a signed Request Object
// via either the 'request' or 'request_uri' parameter. This is equivalent to the 'require_signed_request_object'
// authorization server metadata value.
func (c *Config) GetRequireSignedRequestObject(ctx context.Context) (require bool) {
	return c.RequireSignedRequestObject
}

// GetRequireSignedRequestObjectSkipPushedAuthorizationRequests returns false as no global Request Object requirement
// is configured for it to exempt.
func (c *Config) GetRequireSignedRequestObjectSkipPushedAuthorizationRequests(ctx context.Context) (skip bool) {
	return false
}

// GetRequireRequestObjectAudienceAndLifetime returns true if a Request Object must contain the 'aud', 'nbf' and 'exp'
// claims with a lifetime bounded by GetRequestObjectMaximumLifetime.
func (c *Config) GetRequireRequestObjectAudienceAndLifetime(ctx context.Context) (require bool) {
	return c.RequireRequestObjectAudienceAndLifetime
}

// GetRequestObjectMaximumLifetime returns the bound applied to a Request Object's 'nbf' and 'exp' claims. Defaults to
// 60 minutes when zero, and is disabled when negative.
func (c *Config) GetRequestObjectMaximumLifetime(ctx context.Context) (lifetime time.Duration) {
	switch {
	case c.RequestObjectMaximumLifetime == 0:
		return lifespanRequestObjectMaximumDefault
	case c.RequestObjectMaximumLifetime < 0:
		return 0
	default:
		return c.RequestObjectMaximumLifetime
	}
}

// GetIDTokenValidationStrategy returns the ID Token validation strategy used by RP-Initiated Logout.
func (c *Config) GetIDTokenValidationStrategy(ctx context.Context) (strategy oauthelia2.TokenValidationStrategy) {
	return c.Strategy.IDTokenValidation
}

// GetBackChannelLogoutTokenStrategy returns the Back-Channel Logout token strategy used to generate the Logout
// Tokens delivered to Relying Parties.
func (c *Config) GetBackChannelLogoutTokenStrategy(ctx context.Context) (strategy oauthelia2.BackChannelLogoutTokenStrategy) {
	return c.Strategy.BackChannelLogout
}

// GetBackChannelLogoutLifespan returns the lifespan of a Back-Channel Logout Token.
func (c *Config) GetBackChannelLogoutLifespan(ctx context.Context) (lifespan time.Duration) {
	if c.BackChannelLogoutLifespan <= 0 {
		return lifespanBackChannelLogoutDefault
	}

	return c.BackChannelLogoutLifespan
}

// GetFrontChannelLogoutEnabled returns true as OpenID Connect Front-Channel Logout 1.0 is always advertised.
func (c *Config) GetFrontChannelLogoutEnabled(ctx context.Context) (enabled bool) {
	return true
}

// GetSessionStateStrategy returns the OpenID Connect Session Management 1.0 strategy, which is nil when it isn't enabled.
func (c *Config) GetSessionStateStrategy(ctx context.Context) (strategy oauthelia2.SessionStateStrategy) {
	if !c.SessionManagementEnabled {
		return nil
	}

	if c.Strategy.SessionState == nil {
		c.Strategy.SessionState = &SessionStateStrategy{}
	}

	return c.Strategy.SessionState
}

// GetBackChannelLogoutConcurrency returns the number of Back-Channel Logout requests performed concurrently.
func (c *Config) GetBackChannelLogoutConcurrency(ctx context.Context) (n int) {
	if c.BackChannelLogoutConcurrency <= 0 {
		return backChannelLogoutConcurrencyDefault
	}

	return c.BackChannelLogoutConcurrency
}

// AcquireBackChannelLogoutSlot blocks until a Back-Channel Logout request to the client may be performed, or the
// context is done. The GetBackChannelLogoutConcurrency limit is shared by every Back-Channel Logout request this
// provider performs, so it bounds the outbound requests of every logout combined, and a quarter of it, at least one, is
// the limit for a single client, so a client which doesn't respond can't hold every slot. The client's limit is
// acquired first, so a request waiting for it doesn't hold a slot another client could use. The returned function
// releases the slot.
func (c *Config) AcquireBackChannelLogoutSlot(ctx context.Context, clientID string) (release func(), err error) {
	concurrency := c.GetBackChannelLogoutConcurrency(ctx)

	c.backChannelLogoutSlotsOnce.Do(func() {
		c.backChannelLogoutSlots = make(chan struct{}, concurrency)
		c.backChannelLogoutClientSlots = map[string]chan struct{}{}
	})

	client := c.backChannelLogoutClientSlot(clientID, concurrency)

	select {
	case client <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	select {
	case c.backChannelLogoutSlots <- struct{}{}:
		return func() {
			<-c.backChannelLogoutSlots
			<-client
		}, nil
	case <-ctx.Done():
		<-client

		return nil, ctx.Err()
	}
}

func (c *Config) backChannelLogoutClientSlot(clientID string, concurrency int) (slots chan struct{}) {
	c.backChannelLogoutClientSlotsMux.Lock()

	defer c.backChannelLogoutClientSlotsMux.Unlock()

	var ok bool

	if slots, ok = c.backChannelLogoutClientSlots[clientID]; !ok {
		slots = make(chan struct{}, max(1, concurrency/backChannelLogoutClientConcurrencyDivisor))

		c.backChannelLogoutClientSlots[clientID] = slots
	}

	return slots
}

// GetAuthorizeEndpointBindingHandlers returns the authorization endpoint binding handlers. The RFC 9449 Section 10.1
// 'dpop_jkt' handler is registered here while DPoP is enabled, and nothing otherwise as this Authorization Server
// implements no other sender-constraining binding at that endpoint.
func (c *Config) GetAuthorizeEndpointBindingHandlers(ctx context.Context) (handlers oauthelia2.AuthorizeEndpointBindingHandlers) {
	return c.Handlers.AuthorizeEndpointBinding
}

// GetRFC8628DeviceAuthorizeEndpointBindingHandlers returns the device authorization endpoint binding handlers. The
// RFC 9449 Section 10.1 'dpop_jkt' handler is registered here while DPoP is enabled, binding the device code to the
// client's proof-of-possession key, and nothing otherwise.
func (c *Config) GetRFC8628DeviceAuthorizeEndpointBindingHandlers(ctx context.Context) (handlers oauthelia2.RFC8628DeviceAuthorizeEndpointBindingHandlers) {
	return c.Handlers.RFC8628DeviceAuthorizeEndpointBinding
}

// GetTokenEndpointBindingHandlers returns the token endpoint binding handlers. The RFC 9449 handler is registered
// here while DPoP is enabled and the RFC 8705 handler while mutual-TLS is enabled. While either is disabled a handler
// which refuses grants bound by that method is registered in its place.
func (c *Config) GetTokenEndpointBindingHandlers(ctx context.Context) (handlers oauthelia2.TokenEndpointBindingHandlers) {
	return c.Handlers.TokenEndpointBinding
}

// The RFC 7591 Dynamic Client Registration and RFC 7592 Dynamic Client Registration Management surfaces below are
// deliberately inert. This Authorization Server registers clients from its configuration, so no registration endpoint
// is served: the handler lists are empty, which is what stops the provider routing to them, and the remaining values
// describe an endpoint which does not exist. The Store reports the same by refusing to create, update, or delete a
// client.

// GetRFC7591ClientRegistrationEndpointURL returns an empty string as no RFC 7591 registration endpoint is served.
func (c *Config) GetRFC7591ClientRegistrationEndpointURL(ctx context.Context) (endpoint string) {
	return ""
}

// GetRFC7591ClientRegistrationGlobalSecretKey returns no key as no RFC 7591 registration endpoint is served.
func (c *Config) GetRFC7591ClientRegistrationGlobalSecretKey(ctx context.Context, algorithm string) (key *oauthelia2.HMACKey, err error) {
	return nil, nil
}

// GetRFC7591ClientRegistrationGlobalSecretKeyByID returns no key as no RFC 7591 registration endpoint is served.
func (c *Config) GetRFC7591ClientRegistrationGlobalSecretKeyByID(ctx context.Context, id string) (key *oauthelia2.HMACKey, err error) {
	return nil, nil
}

// GetRFC7591ClientRegistrationRotatedGlobalSecretKeys returns no keys as no RFC 7591 registration endpoint is served.
func (c *Config) GetRFC7591ClientRegistrationRotatedGlobalSecretKeys(ctx context.Context) (keys []oauthelia2.HMACKey, err error) {
	return nil, nil
}

// GetRFC7591ClientSecretLifespan returns zero as no RFC 7591 registration endpoint is served.
func (c *Config) GetRFC7591ClientSecretLifespan(ctx context.Context) (lifespan time.Duration) {
	return 0
}

// GetRFC7591ClientRegistrationStrategy returns nil as no RFC 7591 registration endpoint is served.
func (c *Config) GetRFC7591ClientRegistrationStrategy(ctx context.Context) (strategy oauthelia2.ClientRegistrationStrategy) {
	return nil
}

// GetRFC7591ClientRegistrationMetadataStrategy returns nil as no RFC 7591 registration endpoint is served.
func (c *Config) GetRFC7591ClientRegistrationMetadataStrategy(ctx context.Context) (strategy oauthelia2.ClientRegistrationMetadataStrategy) {
	return nil
}

// GetRFC7591ClientRegistrationEndpointAuthStrategy returns nil as no RFC 7591 registration endpoint is served.
func (c *Config) GetRFC7591ClientRegistrationEndpointAuthStrategy(ctx context.Context) (strategy oauthelia2.ClientRegistrationEndpointAuthStrategy) {
	return nil
}

// GetRFC7591ClientRegistrationValidators returns no validators as no RFC 7591 registration endpoint is served.
func (c *Config) GetRFC7591ClientRegistrationValidators(ctx context.Context) (validators []oauthelia2.ClientRegistrationValidator) {
	return nil
}

// GetRFC7591ClientRegistrationEndpointAudiences returns no audiences as no RFC 7591 registration endpoint is served.
func (c *Config) GetRFC7591ClientRegistrationEndpointAudiences(ctx context.Context) (audiences []string) {
	return nil
}

// GetRFC7591ClientRegistrationScopes returns no scopes as no RFC 7591 registration endpoint is served.
func (c *Config) GetRFC7591ClientRegistrationScopes(ctx context.Context) (scopes []string) {
	return nil
}

// GetRFC7591ClientRegistrationGrantTypes returns no grant types as no RFC 7591 registration endpoint is served.
func (c *Config) GetRFC7591ClientRegistrationGrantTypes(ctx context.Context) (grantTypes []string) {
	return nil
}

// GetRFC7591AllowNativeImplicitGrant returns false as no RFC 7591 registration endpoint is served.
func (c *Config) GetRFC7591AllowNativeImplicitGrant(ctx context.Context) (allow bool) {
	return false
}

// GetRFC7591ClientRegistrationEndpointHandlers returns no handlers, which is what prevents the provider serving an
// RFC 7591 registration endpoint.
func (c *Config) GetRFC7591ClientRegistrationEndpointHandlers(ctx context.Context) (handlers oauthelia2.RFC7591ClientRegistrationEndpointHandlers) {
	return c.Handlers.RFC7591ClientRegistrationEndpoint
}

// GetRFC7592ClientConfigurationEndpointHandlers returns no handlers, which is what prevents the provider serving an
// RFC 7592 client configuration endpoint.
func (c *Config) GetRFC7592ClientConfigurationEndpointHandlers(ctx context.Context) (handlers oauthelia2.RFC7592ClientConfigurationEndpointHandlers) {
	return c.Handlers.RFC7592ClientConfigurationEndpoint
}

// GetAccessTokenURIQueryParameterEnabled returns true if the access token may be sent in the URI query.
func (c *Config) GetAccessTokenURIQueryParameterEnabled(ctx context.Context) (enabled bool) {
	return c.AccessTokenURIQueryParameterEnabled
}

// GetEnableRSA15KeyManagement returns true if the RSA1_5 key management algorithm is permitted.
func (c *Config) GetEnableRSA15KeyManagement(ctx context.Context) (enable bool) {
	return c.EnableRSA15KeyManagement
}

// GetDisableSpecialUseAddressGuard returns true if fetches of client supplied locations may connect to special-use
// addresses.
func (c *Config) GetDisableSpecialUseAddressGuard(ctx context.Context) (disable bool) {
	return c.DisableSpecialUseAddressGuard
}

// GetSpecialUseAddressGuardAllowedNetworks returns the networks the special-use address guard permits.
func (c *Config) GetSpecialUseAddressGuardAllowedNetworks(ctx context.Context) (networks []*net.IPNet) {
	return c.SpecialUseAddressGuardAllowedNetworks
}

// GetClientJWKSFetcherStrategy returns the strategy used to fetch the 'jwks_uri' of a client.
func (c *Config) GetClientJWKSFetcherStrategy(ctx context.Context, client any) (strategy jwt.JWKSFetcherStrategy) {
	return oauthelia2.SpecialUseAddressGuardJWKSFetcherStrategy(ctx, c, c.GetJWKSFetcherStrategy(ctx))
}

// GetRFC8628VerificationURIComplete returns true if the verification_uri_complete is included in device
// authorization responses.
func (c *Config) GetRFC8628VerificationURIComplete(ctx context.Context) (enabled bool) {
	return c.RFC8628EnableVerificationURIComplete
}

// GetRFC8628UserCodeSubjectBinding returns false as the storage does not bind a user code to the first subject who
// presents it.
func (c *Config) GetRFC8628UserCodeSubjectBinding(ctx context.Context) (enforce bool) {
	return false
}

// GetCIBATokenDeliveryModes returns nil as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBATokenDeliveryModes(ctx context.Context) (modes []string) {
	return nil
}

// GetCIBAAuthRequestLifespan returns 0 as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBAAuthRequestLifespan(ctx context.Context) (lifespan time.Duration) {
	return 0
}

// GetCIBARequestedExpiryMinimum returns 0 as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBARequestedExpiryMinimum(ctx context.Context) (minimum time.Duration) {
	return 0
}

// GetCIBARequestedExpiryMaximum returns 0 as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBARequestedExpiryMaximum(ctx context.Context) (maximum time.Duration) {
	return 0
}

// GetCIBAPollingInterval returns 0 as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBAPollingInterval(ctx context.Context) (interval time.Duration) {
	return 0
}

// GetCIBALongPollingTimeout returns 0 as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBALongPollingTimeout(ctx context.Context) (timeout time.Duration) {
	return 0
}

// GetCIBASlowDownLimit returns 0 as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBASlowDownLimit(ctx context.Context) (limit int) {
	return 0
}

// GetCIBAUserCodeSupported returns false as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBAUserCodeSupported(ctx context.Context) (supported bool) {
	return false
}

// GetCIBARequestSigningAlgValues returns nil as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBARequestSigningAlgValues(ctx context.Context) (algs []string) {
	return nil
}

// GetCIBARequireOpenIDScope returns true as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBARequireOpenIDScope(ctx context.Context) (require bool) {
	return true
}

// GetCIBAIDTokenHintMaximumAge returns 0 as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBAIDTokenHintMaximumAge(ctx context.Context) (age time.Duration) {
	return 0
}

// GetCIBARequireBindingMessage returns true as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBARequireBindingMessage(ctx context.Context) (require bool) {
	return true
}

// GetCIBAMaximumBindingMessageLength returns 0 as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBAMaximumBindingMessageLength(ctx context.Context) (length int) {
	return 0
}

// GetCIBARequireRequestContext returns false as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBARequireRequestContext(ctx context.Context) (require bool) {
	return false
}

// GetCIBASignedRequestMaximumLifetime returns 0 as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBASignedRequestMaximumLifetime(ctx context.Context) (lifetime time.Duration) {
	return 0
}

// GetCIBARequireSingleAudienceAssertion returns false as Client Initiated Backchannel Authentication is not
// supported.
func (c *Config) GetCIBARequireSingleAudienceAssertion(ctx context.Context) (require bool) {
	return false
}

// GetCIBALoginHintTokenTypes returns nil as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetCIBALoginHintTokenTypes(ctx context.Context) (types []string) {
	return nil
}

// GetBackChannelNotifier returns nil as Client Initiated Backchannel Authentication is not supported.
func (c *Config) GetBackChannelNotifier(ctx context.Context) (notifier oauthelia2.BackChannelNotifier) {
	return nil
}

// GetBackChannelAuthenticationEndpointHandlers returns nil as Client Initiated Backchannel Authentication is not
// supported.
func (c *Config) GetBackChannelAuthenticationEndpointHandlers(ctx context.Context) (handlers oauthelia2.BackChannelAuthenticationEndpointHandlers) {
	return nil
}

// GetBackChannelAuthenticationEndpointBindingHandlers returns nil as Client Initiated Backchannel Authentication is not
// supported.
func (c *Config) GetBackChannelAuthenticationEndpointBindingHandlers(ctx context.Context) (handlers oauthelia2.BackChannelAuthenticationEndpointBindingHandlers) {
	return nil
}

// GetBackChannelAuthenticationDecisionHandlers returns nil as Client Initiated Backchannel Authentication is not
// supported.
func (c *Config) GetBackChannelAuthenticationDecisionHandlers(ctx context.Context) (handlers oauthelia2.BackChannelAuthenticationDecisionHandlers) {
	return nil
}

// GetPreserveIDTokenNullClaims returns false so that a claim without a value is omitted from an ID Token.
func (c *Config) GetPreserveIDTokenNullClaims(ctx context.Context) (preserve bool) {
	return false
}

// GetPreserveUserinfoNullClaims returns false so that a claim without a value is omitted from a UserInfo Response, as
// OpenID Connect Core 1.0 Section 5.3.2 describes.
func (c *Config) GetPreserveUserinfoNullClaims(ctx context.Context) (preserve bool) {
	return false
}

// GetContext returns the OpenID Connect 1.0 Context from the given context.
func (c *Config) GetContext(ctx context.Context) (octx Context) {
	var ok bool

	if octx, ok = ctx.Value(model.CtxKeyAutheliaCtx).(Context); ok {
		return octx
	}

	if octx, ok = ctx.(Context); ok {
		return octx
	}

	return nil
}

var (
	_ oauthelia2.Configurator                           = (*Config)(nil)
	_ oauthelia2.FrontChannelLogoutProvider             = (*Config)(nil)
	_ oauthelia2.RFC8628VerificationURICompleteProvider = (*Config)(nil)
	_ oauthelia2.RFC8628UserCodeSubjectBindingProvider  = (*Config)(nil)
	_ jwt.EnableRSA15KeyManagementProvider              = (*Config)(nil)
)
