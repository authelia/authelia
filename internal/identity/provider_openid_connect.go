// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"authelia.com/client/oauth2"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

// OpenIDConnectProvider is an external identity provider which is an OpenID Connect 1.0 Provider.
type OpenIDConnectProvider struct {
	id                string
	name              string
	logoURI           string
	issuer            string
	clientID          string
	responseType      string
	responseMode      string
	sharedRedirectURI bool
	endSession        bool
	ignoresLogin      bool
	parameters        map[string]string
	amr               authenticationMethodsReferencePolicy

	rp *relyingParty
}

func newOpenIDConnectProvider(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, options providerOptions) (provider *OpenIDConnectProvider, err error) {
	provider = &OpenIDConnectProvider{
		id:                id,
		name:              config.Name,
		logoURI:           config.LogoURI,
		issuer:            config.Issuer,
		clientID:          config.ClientID,
		responseType:      config.ResponseType,
		responseMode:      config.ResponseMode,
		sharedRedirectURI: config.SharedRedirectURI,
		endSession:        config.Endpoints.EndSession != "",
		ignoresLogin:      config.AllowIgnoredLoginPrompt,
		parameters:        config.AuthorizationParameters,
		amr:               newAuthenticationMethodsReferencePolicy(config.AuthenticationMethodsReference),
	}

	if provider.responseMode == "" {
		provider.responseMode = ResponseModeQuery

		if responseTypeHasToken(provider.responseType) {
			provider.responseMode = ResponseModeFormPost
		}
	}

	provider.responseMode = deliveryResponseMode(provider.responseMode)

	if provider.rp, err = newOpenIDConnectRelyingParty(id, config, options); err != nil {
		return nil, err
	}

	return provider, nil
}

// ID implements Provider.
func (p *OpenIDConnectProvider) ID() string {
	return p.id
}

// Name implements Provider.
func (p *OpenIDConnectProvider) Name() string {
	return p.name
}

// LogoURI implements Provider.
func (p *OpenIDConnectProvider) LogoURI() string {
	return p.logoURI
}

// Protocol implements Provider.
func (p *OpenIDConnectProvider) Protocol() string {
	return ProtocolOAuth2
}

// Type implements Provider.
func (p *OpenIDConnectProvider) Type() string {
	return ProviderTypeOpenIDConnect
}

// Issuer implements Provider.
func (p *OpenIDConnectProvider) Issuer() string {
	return p.issuer
}

// ResponseMode implements Provider.
func (p *OpenIDConnectProvider) ResponseMode() string {
	return p.responseMode
}

// SharedRedirectURI implements Provider.
func (p *OpenIDConnectProvider) SharedRedirectURI() bool {
	return p.sharedRedirectURI
}

// AuthenticationMethodsReference implements Provider.
func (p *OpenIDConnectProvider) AuthenticationMethodsReference(asserted []string) []string {
	return p.amr.resolve(asserted)
}

// AuthorizationRequest implements Provider.
func (p *OpenIDConnectProvider) AuthorizationRequest(ctx context.Context, options AuthorizationRequestOptions) (request *AuthorizationRequest, err error) {
	opts := p.parameterOptions(options)

	// The configured value is used as it is, which includes an empty one as that has the parameter not be sent.
	if _, configured := p.parameters[parameterClaims]; !configured {
		var supported bool

		if supported, err = p.rp.supportsClaims(ctx); err != nil {
			return nil, err
		}

		// OpenID Connect Core 1.0 Section 5.5.1: this is a voluntary claim, so a provider which can't return it isn't refused.
		if supported {
			opts = append(opts, oauth2.WithClaims(oauth2.ClaimsRequest{IDToken: map[string]oauth2.ClaimRequest{claimAuthTime: {}}}))
		}
	}

	if options.Language != "" {
		opts = append(opts, oauth2.WithUILocales(options.Language))
	}

	if options.LoginHint != "" {
		opts = append(opts, oauth2.WithLoginHint(options.LoginHint))
	}

	switch p.responseType {
	case "", ResponseTypeCode:
		break
	case ResponseTypeIDToken, ResponseTypeIDTokenToken:
		opts = append(opts, oauth2.WithImplicitFlow(oauth2.ImplicitResponseType(p.responseType)))
	default:
		opts = append(opts, oauth2.WithHybridFlow(oauth2.HybridResponseType(p.responseType)))
	}

	if request, err = p.rp.authorize(ctx, options.RedirectURI, opts...); err != nil {
		return nil, err
	}

	p.rp.preloadKeys()

	return request, nil
}

func (p *OpenIDConnectProvider) parameterOptions(options AuthorizationRequestOptions) (opts []oauth2.AuthorizeOption) {
	opts = make([]oauth2.AuthorizeOption, 0, len(p.parameters)+5)

	prompt := p.prompt(options)

	if prompt != "" {
		opts = append(opts, oauth2.WithParameter(parameterPrompt, prompt))
	}

	// A provider only has to say when the user authenticated when the request limits how long ago that may be. One which is
	// allowed to ignore the request to authenticate the user again isn't held to it.
	//
	// ASVS v5.0.0-6.8.4, v5.0.0-7.6.1: the ID Token must prove the user authenticated after the request.
	reauthenticate := options.Reauthenticate && !p.ignoresLogin

	if reauthenticate {
		opts = append(opts, oauth2.WithMaxAge(0))
	}

	// ASVS v5.0.0-6.8.4: the ID Token must have one of the authentication contexts which were requested.
	if values := p.parameters[parameterACRValues]; values != "" {
		opts = append(opts, oauth2.WithRequiredACR(values))
	}

	for name, value := range p.parameters {
		// The hint for this request takes precedence over the one which is configured for every request.
		if name == "login_hint" && options.LoginHint != "" {
			continue
		}

		if name == parameterMaxAge && reauthenticate {
			continue
		}

		if value != "" && name != parameterPrompt {
			opts = append(opts, oauth2.WithParameter(name, value))
		}
	}

	return opts
}

// IsResponseTo implements Provider.
func (p *OpenIDConnectProvider) IsResponseTo(handle []byte, parameters url.Values) bool {
	return p.rp.isResponseTo(handle, parameters)
}

// Complete implements Provider. The ID Token is the one the code is exchanged for, or that of the authorization response
// when the response type has no code. It is fully validated, and the UserInfo Endpoint is only requested after that, as its response is only trusted to the extent it describes the subject of
// that ID Token. A non-empty display claim of the UserInfo Response replaces the same claim of the ID Token, while a
// display claim the UserInfo Response omits or leaves empty keeps the value of the ID Token. An authentication from before
// the request is refused when the request asked for another.
func (p *OpenIDConnectProvider) Complete(ctx context.Context, request CompletionRequest) (claims *IdentityClaims, err error) {
	result, authenticated, err := p.rp.complete(ctx, request)
	if err != nil {
		return nil, err
	}

	if result.IDToken == nil {
		return nil, fmt.Errorf("error completing the authorization: %w", oauth2.ErrIDTokenMissing)
	}

	idToken := result.IDToken.Claims

	userinfo, err := p.rp.userinfo(ctx, result)
	if err != nil {
		return nil, err
	}

	return &IdentityClaims{
		Issuer:                         result.Issuer,
		Subject:                        idToken.Subject(),
		PreferredUsername:              displayClaim(claimPreferredUsername, userinfo, idToken),
		Name:                           displayClaim(claimName, userinfo, idToken),
		Email:                          displayClaim(claimEmail, userinfo, idToken),
		AuthenticationMethodsReference: idToken.Strings(claimAuthnMethodRefs),
		AuthenticatedAt:                authenticated,
		ClientID:                       p.clientID,
		SessionID:                      idToken.String(claimSessionID),
		SessionState:                   result.SessionState,
		IDToken:                        result.IDToken.Raw,
		RawIDToken:                     idToken,
		RawUserInfo:                    userinfo,
	}, nil
}

func displayClaim(name string, sources ...oauth2.Claims) string {
	for _, source := range sources {
		if value := source.String(name); value != "" {
			return value
		}
	}

	return ""
}

func (p *OpenIDConnectProvider) prompt(options AuthorizationRequestOptions) string {
	prompt := p.parameters[parameterPrompt]

	if (options.Interactive && !isPromptInteractive(prompt)) || (options.Reauthenticate && !isPromptLogin(prompt)) {
		return string(oauth2.PromptLogin)
	}

	return prompt
}

func isPromptLogin(prompt string) bool {
	return slices.Contains(strings.Fields(prompt), string(oauth2.PromptLogin))
}

func responseTypeHasCode(responseType string) bool {
	return responseType != ResponseTypeIDToken && responseType != ResponseTypeIDTokenToken
}

func responseTypeHasToken(responseType string) bool {
	return responseType != "" && responseType != ResponseTypeCode
}

func isPromptInteractive(prompt string) bool {
	values := strings.Fields(prompt)

	return len(values) != 0 && !slices.ContainsFunc(values, func(value string) bool {
		switch oauth2.Prompt(value) {
		case oauth2.PromptLogin, oauth2.PromptConsent, oauth2.PromptSelectAccount:
			return false
		default:
			return true
		}
	})
}
