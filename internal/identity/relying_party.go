// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/url"
	"strings"
	"time"

	"authelia.com/client/oauth2"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc"
)

type relyingParty struct {
	id     string
	client *oauth2.Client
}

// newOpenIDConnectRelyingParty returns the relyingParty of an OpenID Connect 1.0 Provider. No request is made here, as the
// availability of a third party must never determine whether Authelia is able to start. Discovery is performed in the
// background once it has, or else the first time the provider is used, and a failure of it is retried the next time.
func newOpenIDConnectRelyingParty(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, options providerOptions) (rp *relyingParty, err error) {
	c, err := newClientConfig(id, config, options)
	if err != nil {
		return nil, err
	}

	c.Issuer = config.Issuer
	c.Scopes = config.Scopes
	c.Discovery = oauth2.DiscoveryOpenID
	c.ResponseMode = oauth2.ResponseMode(config.ResponseMode)
	c.RequirePAR = config.RequirePushedAuthorizationRequests
	c.IDTokenSigningAlg = oauth2.SigningAlg(config.IDTokenSignedResponseAlg)
	c.UserInfoSigningAlg = oauth2.SigningAlg(config.UserInfoSignedResponseAlg)
	c.PermittedSigningAlgs = supportedIDTokenSigningAlgs

	c.Metadata = oauth2.Metadata{
		AuthorizationEndpoint:              config.Endpoints.Authorization,
		TokenEndpoint:                      config.Endpoints.Token,
		UserInfoEndpoint:                   config.Endpoints.UserInfo,
		JWKSURI:                            config.Endpoints.JSONWebKeys,
		PushedAuthorizationRequestEndpoint: config.Endpoints.PushedAuthorizationRequest,
		EndSessionEndpoint:                 config.Endpoints.EndSession,
	}

	if config.Discovery.Disable {
		c.Discovery = oauth2.DiscoveryDisabled
	}

	// The option can only add the requirement. It must not remove the requirement of a provider which advertises support.
	if config.AuthorizationResponseIssParameterSupported {
		c.Metadata.AuthorizationResponseIssParameterSupported = new(true)
	}

	if len(config.JSONWebKeys) != 0 {
		c.Keys = oauth2.StaticKeys(oidc.NewJSONWebKeySetPublic(config.JSONWebKeys))
	}

	// The library refuses a client authentication method the provider doesn't advertise even when it never authenticates. A
	// client without a secret which gets no code only authenticates to push the authorization request, so what the provider
	// advertises for the token endpoint isn't relevant to it.
	if config.TokenEndpointAuthMethod == "none" && !responseTypeHasCode(config.ResponseType) && !config.RequirePushedAuthorizationRequests {
		c.Metadata.TokenEndpointAuthMethodsSupported = []string{"none"}
	}

	opts, err := configureSecurity(&c, config, options)
	if err != nil {
		return nil, fmt.Errorf("error configuring provider '%s': %w", id, err)
	}

	return newRelyingParty(id, c, opts...)
}

func newOAuth2RelyingParty(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, issuer, authorizationEndpoint, tokenEndpoint string, options providerOptions) (rp *relyingParty, err error) {
	c, err := newClientConfig(id, config, options)
	if err != nil {
		return nil, err
	}

	c.Issuer = issuer
	c.Discovery = oauth2.DiscoveryDisabled
	c.Metadata = oauth2.Metadata{
		AuthorizationEndpoint: authorizationEndpoint,
		TokenEndpoint:         tokenEndpoint,

		// Both GitHub and Discord publish this in their own metadata, which isn't fetched.
		CodeChallengeMethodsSupported: []string{"S256"},
	}

	for scope := range strings.FieldsSeq(strings.Join(config.Scopes, " ")) {
		if scope != oauth2.ScopeOpenID {
			c.Scopes = append(c.Scopes, scope)
		}
	}

	return newRelyingParty(id, c)
}

func newClientConfig(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, options providerOptions) (c oauth2.Config, err error) {
	auth, err := newClientAuth(config)
	if err != nil {
		return c, fmt.Errorf("error configuring provider '%s': %w", id, err)
	}

	c = oauth2.Config{
		ClientID:     config.ClientID,
		Auth:         auth,
		HTTPClient:   newRequestClient(options.caCertPool),
		FetchClient:  newFetchClient(options.caCertPool),
		LogoutReplay: options.replay,

		// The library then refuses a configuration where a response may not include the issuer.
		SharedRedirectURI: config.SharedRedirectURI,

		Leeway: leewayClock,

		// Each of these protections is required unless the administrator says that the provider lacks it.
		AllowMissingIssuerParameter: config.AllowMissingIssuerParameter,
		AllowUndeclaredPKCE:         config.AllowUndeclaredPKCE,
		AllowUntypedLogoutTokens:    config.AllowUntypedLogoutTokens,
		AllowIncompleteUserInfo:     config.AllowIncompleteUserInfo,
		AllowIgnoredLoginPrompt:     config.AllowIgnoredLoginPrompt,
		AllowInvalidAuthTime:        config.AllowInvalidAuthTime,
		DisableNonce:                config.DisableNonce,
	}

	if options.clock != nil {
		c.Clock = options.clock.Now
	}

	if options.random != nil {
		c.Rand = options.random
	}

	return c, nil
}

func newClientAuth(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) (auth oauth2.ClientAuth, err error) {
	switch config.TokenEndpointAuthMethod {
	case oidc.ClientAuthMethodClientSecretBasic:
		return oauth2.ClientSecretBasic(config.ClientSecret), nil
	case oidc.ClientAuthMethodClientSecretPost:
		return oauth2.ClientSecretPost(config.ClientSecret), nil
	case oidc.ClientAuthMethodPrivateKeyJWT:
		key := config.TokenEndpointAuthSigningKey

		return oauth2.PrivateKeyJWT(key.Key, oauth2.SigningAlg(key.Algorithm), key.KeyID)
	case oidc.ClientAuthMethodClientSecretJWT:
		return oauth2.ClientSecretJWT(config.ClientSecret, oauth2.SigningAlg(config.TokenEndpointAuthSigningAlg))
	case oidc.ClientAuthMethodTLSClientAuth:
		return oauth2.TLSClientAuth(), nil
	case oidc.ClientAuthMethodSelfSignedTLSClientAuth:
		return oauth2.SelfSignedTLSClientAuth(), nil
	default:
		return oauth2.NoClientSecret(), nil
	}
}

func newRelyingParty(id string, config oauth2.Config, opts ...oauth2.ClientOption) (rp *relyingParty, err error) {
	rp = &relyingParty{id: id}

	if rp.client, err = oauth2.NewClient(config, opts...); err != nil {
		return nil, fmt.Errorf("error configuring provider '%s': %w", id, err)
	}

	return rp, nil
}

// authenticatedAt returns when the ID Token says the user authenticated, which is the zero time when it doesn't say. When
// the provider was asked to authenticate the user again, a time which is only slightly before that is taken to be when it
// was asked. The clocks of the two parties may differ, and a user who did authenticate again would otherwise appear not to
// have. An earlier time is kept, as it's of an older authentication, which is only accepted when that is allowed.
func authenticatedAt(state oauth2.State, claim *int64) (authenticated time.Time) {
	if claim == nil {
		return time.Time{}
	}

	authenticated = time.Unix(*claim, 0)

	requested := state.CreatedAt.Truncate(time.Second)

	if state.LoginRequested && authenticated.Before(requested) && !authenticated.Before(requested.Add(-leewayClock)) {
		return requested
	}

	return authenticated
}

func (r *relyingParty) supportsClaims(ctx context.Context) (supported bool, err error) {
	metadata, err := r.client.Resolve(providerContext{ctx})
	if err != nil {
		return false, fmt.Errorf("error constructing the authorization request for provider '%s': %w", r.id, err)
	}

	return metadata.ClaimsParameterSupported != nil && *metadata.ClaimsParameterSupported, nil
}

func (r *relyingParty) authorize(ctx context.Context, redirectURI string, opts ...oauth2.AuthorizeOption) (request *AuthorizationRequest, err error) {
	authorization, err := r.client.Authorize(providerContext{ctx}, redirectURI, opts...)
	if err != nil {
		return nil, fmt.Errorf("error constructing the authorization request for provider '%s': %w", r.id, err)
	}

	handle, err := authorization.State.MarshalMsg(nil)
	if err != nil {
		return nil, fmt.Errorf("error constructing the authorization request for provider '%s': %w", r.id, err)
	}

	return &AuthorizationRequest{URL: authorization.URL, Handle: handle}, nil
}

// preloadKeys obtains the keys of the provider in the background when they aren't known yet, so that they're usually there
// by the time the user returns with an ID Token. It doesn't use the context of the request which started the sign in, as
// that ends first. A failure isn't reported, as the keys are obtained again when they're needed and that failure is.
func (r *relyingParty) preloadKeys() {
	go func() {
		_ = r.preload(context.Background())
	}()
}

func (r *relyingParty) preload(ctx context.Context) (err error) {
	ctx, cancel := context.WithTimeout(ctx, timeoutPreloadKeys)

	defer cancel()

	return r.client.PreloadKeys(ctx)
}

// ASVS v5.0.0-10.2.1: the response is only that of the authorization request when it has the state of the request.
func (r *relyingParty) isResponseTo(handle []byte, parameters url.Values) bool {
	state, err := unmarshalState(handle)

	return err == nil && isStateEqual(parameters, state)
}

func unmarshalState(handle []byte) (state oauth2.State, err error) {
	remaining, err := state.UnmarshalMsg(handle)

	// The error is not included as it may quote the state, which contains secrets.
	if err != nil || len(remaining) != 0 {
		return oauth2.State{}, ErrHandleInvalid
	}

	return state, nil
}

func isStateEqual(parameters url.Values, state oauth2.State) bool {
	value := parameters.Get(parameterState)

	if isResponseModeSigned(string(state.ResponseMode)) {
		value = readSignedAuthorizationResponse(parameters).State
	}

	return state.State != "" && subtle.ConstantTimeCompare([]byte(value), []byte(state.State)) == 1
}

func (r *relyingParty) complete(ctx context.Context, request CompletionRequest) (result *oauth2.Result, authenticated time.Time, err error) {
	state, err := unmarshalState(request.Handle)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("error completing the authorization: %w", err)
	}

	if request.RedirectURI != state.RedirectURI {
		return nil, time.Time{}, fmt.Errorf("error completing the authorization: %w", ErrRedirectURIMismatch)
	}

	if result, err = r.client.Callback(providerContext{ctx}, state, oauth2.ResponseMode(request.ResponseMode), request.Parameters); err != nil {
		return nil, time.Time{}, fmt.Errorf("error completing the authorization: %w", err)
	}

	return result, authenticatedAt(state, result.AuthTime), nil
}

// ParseAuthorizationResponseFragment returns the parameters of an authorization response which was delivered with the
// fragment response mode. The fragment must be exactly as the browser has it.
func ParseAuthorizationResponseFragment(fragment string) (parameters url.Values, err error) {
	if _, parameters, err = oauth2.CallbackFragment(fragment); err != nil {
		return nil, fmt.Errorf("error parsing the fragment of the authorization response: %w", err)
	}

	return parameters, nil
}

func (r *relyingParty) userinfo(ctx context.Context, result *oauth2.Result) (claims oauth2.Claims, err error) {
	if result.Token.AccessToken == "" {
		return nil, nil
	}

	ctx = providerContext{ctx}

	metadata, err := r.client.Resolve(ctx)
	if err != nil {
		return nil, fmt.Errorf("error requesting the userinfo: %w", err)
	}

	if metadata.UserInfoEndpoint == "" {
		return nil, nil
	}

	userinfo, err := r.client.UserInfo(ctx, result)
	if err != nil {
		return nil, fmt.Errorf("error requesting the userinfo: %w", err)
	}

	return userinfo.Claims, nil
}

// providerContext is a context without the values of the request. The metadata and keys of a provider are shared by every
// request which waits for them, so obtaining them can outlive the request which started it, and the values of a request
// must not be read once it has been handled as its context is then reused for another request.
type providerContext struct {
	context.Context
}

// Value implements [context.Context].
func (providerContext) Value(_ any) any {
	return nil
}
