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
	"slices"
	"strconv"

	"github.com/hashicorp/go-retryablehttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

// GitHubProvider is an external identity provider which is GitHub. GitHub is an OAuth 2.0 provider rather than an
// OpenID Connect 1.0 Provider, so there is no ID Token to validate: the identity is the GitHub user the access token,
// obtained directly from the token endpoint over TLS, belongs to as returned by the authenticated user endpoint.
type GitHubProvider struct {
	id                string
	name              string
	logoURI           string
	scopes            []string
	sharedRedirectURI bool
	amr               authenticationMethodsReferencePolicy

	userEndpoint          string
	emailsEndpoint        string
	organizationsEndpoint string
	teamsEndpoint         string

	rp     *relyingParty
	client *retryablehttp.Client
}

func newGitHubProvider(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, options providerOptions) (provider *GitHubProvider, err error) {
	provider = &GitHubProvider{
		id:                    id,
		name:                  config.Name,
		logoURI:               config.LogoURI,
		scopes:                config.Scopes,
		sharedRedirectURI:     config.SharedRedirectURI,
		amr:                   newAssertionlessAuthenticationMethodsReferencePolicy(config.AuthenticationMethodsReference.Default),
		userEndpoint:          githubUserEndpoint,
		emailsEndpoint:        githubEmailsEndpoint,
		organizationsEndpoint: githubOrganizationsEndpoint,
		teamsEndpoint:         githubTeamsEndpoint,
		client:                newProviderClient(options.caCertPool),
	}

	if provider.rp, err = newOAuth2RelyingParty(id, config, githubIssuer, githubAuthorizationEndpoint, githubTokenEndpoint, options); err != nil {
		return nil, err
	}

	return provider, nil
}

// ID implements Provider.
func (p *GitHubProvider) ID() string {
	return p.id
}

// Name implements Provider.
func (p *GitHubProvider) Name() string {
	return p.name
}

// LogoURI implements Provider.
func (p *GitHubProvider) LogoURI() string {
	return p.logoURI
}

// Protocol implements Provider.
func (p *GitHubProvider) Protocol() string {
	return ProtocolOAuth2
}

// Type implements Provider.
func (p *GitHubProvider) Type() string {
	return ProviderTypeGitHub
}

// Issuer implements Provider.
func (p *GitHubProvider) Issuer() string {
	return githubIssuer
}

// ResponseMode implements Provider.
func (p *GitHubProvider) ResponseMode() string {
	return ResponseModeQuery
}

// SharedRedirectURI implements Provider.
func (p *GitHubProvider) SharedRedirectURI() bool {
	return p.sharedRedirectURI
}

// AuthenticationMethodsReference implements Provider. GitHub asserts nothing about how the user authenticated, so the
// configured default values, or the values of a password sign in, are always adopted.
func (p *GitHubProvider) AuthenticationMethodsReference(asserted []string) []string {
	return p.amr.resolve(asserted)
}

// AuthorizationRequest implements Provider.
func (p *GitHubProvider) AuthorizationRequest(ctx context.Context, options AuthorizationRequestOptions) (request *AuthorizationRequest, err error) {
	return p.rp.authorize(ctx, options.RedirectURI)
}

// IsResponseTo implements Provider.
func (p *GitHubProvider) IsResponseTo(handle []byte, parameters url.Values) bool {
	return p.rp.isResponseTo(handle, parameters)
}

// Complete implements Provider.
func (p *GitHubProvider) Complete(ctx context.Context, request CompletionRequest) (claims *IdentityClaims, err error) {
	result, _, err := p.rp.complete(ctx, request)
	if err != nil {
		return nil, err
	}

	accessToken := result.Token.AccessToken

	user := &githubUser{}

	if err = p.get(ctx, p.userEndpoint, accessToken, user); err != nil {
		return nil, fmt.Errorf("error requesting the github user: %w", err)
	}

	if user.ID == 0 {
		return nil, fmt.Errorf("error requesting the github user: %w: the 'id' is required but it is absent", ErrGitHubResponseInvalid)
	}

	if slices.Contains(p.scopes, githubScopeReadOrg) {
		if err = p.memberships(ctx, accessToken, user.raw); err != nil {
			return nil, err
		}
	}

	var primary string

	// Any failure is returned, rather than the claims being incomplete, as a claims mapping may decide whether a user can
	// sign in based on them. This is decided by the configured scopes and not the granted scopes, as a user can reduce the
	// scopes they grant and must not be able to avoid a claims mapping by doing so.
	if p.emailsScoped() {
		var emails []any

		if emails, primary, err = p.emails(ctx, accessToken); err != nil {
			return nil, fmt.Errorf("error requesting the github emails: %w", err)
		}

		user.raw[githubClaimEmails] = emails
	}

	claims = &IdentityClaims{
		Issuer:            githubIssuer,
		Subject:           strconv.FormatInt(user.ID, 10),
		PreferredUsername: user.Login,
		Name:              user.Login,
		Email:             primary,
		RawProviders:      map[string]map[string]any{ProviderTypeGitHub: user.raw},
	}

	if user.Name != nil && *user.Name != "" {
		claims.Name = *user.Name
	}

	return claims, nil
}

func (p *GitHubProvider) memberships(ctx context.Context, accessToken string, raw map[string]any) (err error) {
	if raw[githubClaimOrganizations], err = p.list(ctx, p.organizationsEndpoint, accessToken); err != nil {
		return fmt.Errorf("error requesting the github organizations: %w", err)
	}

	if raw[githubClaimTeams], err = p.list(ctx, p.teamsEndpoint, accessToken); err != nil {
		return fmt.Errorf("error requesting the github teams: %w", err)
	}

	return nil
}

func (p *GitHubProvider) list(ctx context.Context, endpoint, accessToken string) (items []any, err error) {
	var parsed *url.URL

	if parsed, err = url.Parse(endpoint); err != nil {
		return nil, err
	}

	items = []any{}

	for page := 1; page <= githubListPagesLimit; page++ {
		query := parsed.Query()

		query.Set("per_page", strconv.Itoa(githubListPerPage))
		query.Set("page", strconv.Itoa(page))

		parsed.RawQuery = query.Encode()

		var current []any

		if err = p.get(ctx, parsed.String(), accessToken, &current); err != nil {
			return nil, err
		}

		items = append(items, current...)

		if len(current) < githubListPerPage {
			return items, nil
		}
	}

	return nil, fmt.Errorf("%w: the list exceeds %d pages", ErrGitHubResponseInvalid, githubListPagesLimit)
}

func (p *GitHubProvider) emailsScoped() bool {
	return slices.Contains(p.scopes, githubScopeUserEmail) || slices.Contains(p.scopes, githubScopeUser)
}

func (p *GitHubProvider) emails(ctx context.Context, accessToken string) (emails []any, primary string, err error) {
	if emails, err = p.list(ctx, p.emailsEndpoint, accessToken); err != nil {
		return nil, "", err
	}

	for i, item := range emails {
		entry, ok := item.(map[string]any)
		if !ok {
			return nil, "", fmt.Errorf("%w: the email address at index %d is not an object", ErrGitHubResponseInvalid, i)
		}

		address, okAddress := entry[githubClaimEmail].(string)
		isPrimary, okPrimary := entry[githubClaimPrimary].(bool)
		isVerified, okVerified := entry[githubClaimVerified].(bool)

		if !okAddress || !okPrimary || !okVerified {
			return nil, "", fmt.Errorf("%w: the email address at index %d requires the '%s', '%s', and '%s' properties", ErrGitHubResponseInvalid, i, githubClaimEmail, githubClaimPrimary, githubClaimVerified)
		}

		if primary == "" && isPrimary && isVerified {
			primary = address
		}
	}

	return emails, primary, nil
}

func (p *GitHubProvider) get(ctx context.Context, endpoint, accessToken string, v any) (err error) {
	var req *retryablehttp.Request

	if req, err = retryablehttp.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil); err != nil {
		return err
	}

	req.Header.Set(headerAccept, mimeApplicationGitHubJSON)
	req.Header.Set(headerAuthorization, "Bearer "+accessToken)
	req.Header.Set(headerGitHubAPIVersion, githubAPIVersion)

	var resp *http.Response

	if resp, err = p.client.Do(req); err != nil {
		return err
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: the endpoint returned status code %d", ErrGitHubResponseInvalid, resp.StatusCode)
	}

	if mediaType, _, _ := mime.ParseMediaType(resp.Header.Get(headerContentType)); mediaType != mimeApplicationJSON && mediaType != mimeApplicationGitHubJSON {
		return fmt.Errorf("%w: the content type '%s' is not '%s' or '%s'", ErrGitHubResponseInvalid, resp.Header.Get(headerContentType), mimeApplicationJSON, mimeApplicationGitHubJSON)
	}

	var data []byte

	if data, err = io.ReadAll(io.LimitReader(resp.Body, userinfoResponseLimit)); err != nil {
		return err
	}

	if err = json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%w: %w", ErrGitHubResponseInvalid, err)
	}

	return nil
}
