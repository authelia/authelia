// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"

	"github.com/hashicorp/go-retryablehttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

// DiscordProvider is an external identity provider which is Discord. Discord is an OAuth 2.0 provider rather than an
// OpenID Connect 1.0 Provider, so there is no ID Token to validate: the identity is the Discord user the access token,
// obtained directly from the token endpoint over TLS, belongs to as returned by the current user endpoint.
type DiscordProvider struct {
	id      string
	name    string
	logoURI string
	amr     authenticationMethodsReferencePolicy

	userEndpoint string

	rp     *relyingParty
	client *retryablehttp.Client
}

func newDiscordProvider(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, options providerOptions) (provider *DiscordProvider, err error) {
	provider = &DiscordProvider{
		id:           id,
		name:         config.Name,
		logoURI:      config.LogoURI,
		amr:          newAssertionlessAuthenticationMethodsReferencePolicy(config.AuthenticationMethodsReference.Default),
		userEndpoint: discordUserEndpoint,
		client:       newProviderClient(options.caCertPool),
	}

	if provider.rp, err = newOAuth2RelyingParty(id, config, discordIssuer, discordAuthorizationEndpoint, discordTokenEndpoint, options); err != nil {
		return nil, err
	}

	return provider, nil
}

// ID implements Provider.
func (p *DiscordProvider) ID() string {
	return p.id
}

// Name implements Provider.
func (p *DiscordProvider) Name() string {
	return p.name
}

// LogoURI implements Provider.
func (p *DiscordProvider) LogoURI() string {
	return p.logoURI
}

// Protocol implements Provider.
func (p *DiscordProvider) Protocol() string {
	return ProtocolOAuth2
}

// Type implements Provider.
func (p *DiscordProvider) Type() string {
	return ProviderTypeDiscord
}

// Issuer implements Provider.
func (p *DiscordProvider) Issuer() string {
	return discordIssuer
}

// ResponseMode implements Provider.
func (p *DiscordProvider) ResponseMode() string {
	return ResponseModeQuery
}

// SharedRedirectURI implements Provider. The shared redirect URI is not supported for Discord.
func (p *DiscordProvider) SharedRedirectURI() bool {
	return false
}

// AuthenticationMethodsReference implements Provider. Discord asserts nothing about how the user authenticated, so
// the configured default values, or the values of a password sign in, are always adopted.
func (p *DiscordProvider) AuthenticationMethodsReference(asserted []string) []string {
	return p.amr.resolve(asserted)
}

// AuthorizationRequest implements Provider.
func (p *DiscordProvider) AuthorizationRequest(ctx context.Context, options AuthorizationRequestOptions) (request *AuthorizationRequest, err error) {
	return p.rp.authorize(ctx, options.RedirectURI)
}

// IsResponseTo implements Provider.
func (p *DiscordProvider) IsResponseTo(handle []byte, parameters url.Values) bool {
	return p.rp.isResponseTo(handle, parameters)
}

// Complete implements Provider.
func (p *DiscordProvider) Complete(ctx context.Context, request CompletionRequest) (claims *IdentityClaims, err error) {
	result, _, err := p.rp.complete(ctx, request)
	if err != nil {
		return nil, err
	}

	accessToken := result.Token.AccessToken

	var user *discordUser

	if user, err = p.user(ctx, accessToken); err != nil {
		return nil, err
	}

	claims = &IdentityClaims{
		Issuer:            discordIssuer,
		Subject:           user.ID,
		PreferredUsername: user.Username,
		Name:              user.Username,
		RawProviders:      map[string]map[string]any{ProviderTypeDiscord: user.raw},
	}

	if user.GlobalName != nil && *user.GlobalName != "" {
		claims.Name = *user.GlobalName
	}

	if user.Email != nil && user.Verified != nil && *user.Verified {
		claims.Email = *user.Email
	}

	return claims, nil
}

func (p *DiscordProvider) user(ctx context.Context, accessToken string) (user *discordUser, err error) {
	var req *retryablehttp.Request

	if req, err = retryablehttp.NewRequestWithContext(ctx, http.MethodGet, p.userEndpoint, nil); err != nil {
		return nil, fmt.Errorf("error requesting the discord user: %w", err)
	}

	req.Header.Set(headerAccept, mimeApplicationJSON)
	req.Header.Set(headerAuthorization, "Bearer "+accessToken)

	var resp *http.Response

	if resp, err = p.client.Do(req); err != nil {
		return nil, fmt.Errorf("error requesting the discord user: %w", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("error requesting the discord user: %w: the user endpoint returned status code %d", ErrDiscordUserInvalid, resp.StatusCode)
	}

	if mediaType, _, _ := mime.ParseMediaType(resp.Header.Get(headerContentType)); mediaType != mimeApplicationJSON {
		return nil, fmt.Errorf("error requesting the discord user: %w: the content type '%s' is not '%s'", ErrDiscordUserInvalid, resp.Header.Get(headerContentType), mimeApplicationJSON)
	}

	var data []byte

	if data, err = io.ReadAll(io.LimitReader(resp.Body, userinfoResponseLimit)); err != nil {
		return nil, fmt.Errorf("error requesting the discord user: %w", err)
	}

	user = &discordUser{}

	if err = json.Unmarshal(data, user); err != nil {
		return nil, fmt.Errorf("error requesting the discord user: %w: %w", ErrDiscordUserInvalid, err)
	}

	if err = json.Unmarshal(data, &user.raw); err != nil {
		return nil, fmt.Errorf("error requesting the discord user: %w: %w", ErrDiscordUserInvalid, err)
	}

	if user.ID == "" {
		return nil, fmt.Errorf("error requesting the discord user: %w: the 'id' is required but it is absent", ErrDiscordUserInvalid)
	}

	return user, nil
}
