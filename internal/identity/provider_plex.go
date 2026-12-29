// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/hashicorp/go-retryablehttp"

	"authelia.com/client/oauth2"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/utils"
)

// PlexProvider is an external identity provider which is Plex. Plex offers neither OAuth 2.0 nor OpenID Connect 1.0 to
// third parties, so the user is signed in with the PIN flow Plex apps use: a PIN is created, the user approves it at
// Plex, and the token Plex issues for the approved PIN is retrieved directly from Plex over TLS. The identity is the
// Plex account that token belongs to.
type PlexProvider struct {
	id       string
	name     string
	logoURI  string
	clientID string
	amr      authenticationMethodsReferencePolicy

	authorizationEndpoint string
	pinsEndpoint          string
	userEndpoint          string

	random random.Provider
	client *retryablehttp.Client
}

func newPlexProvider(id string, config *schema.AuthenticationBackendIdentityProvidersClientPlex, options providerOptions) *PlexProvider {
	source := options.random

	if source == nil {
		source = random.New()
	}

	return &PlexProvider{
		id:                    id,
		name:                  config.Name,
		logoURI:               config.LogoURI,
		clientID:              config.ClientID,
		amr:                   newAssertionlessAuthenticationMethodsReferencePolicy(nil),
		authorizationEndpoint: plexAuthorizationEndpoint,
		pinsEndpoint:          plexPINsEndpoint,
		userEndpoint:          plexUserEndpoint,
		random:                source,
		client:                newProviderClient(options.caCertPool),
	}
}

// ID implements Provider.
func (p *PlexProvider) ID() string {
	return p.id
}

// Name implements Provider.
func (p *PlexProvider) Name() string {
	return p.name
}

// LogoURI implements Provider.
func (p *PlexProvider) LogoURI() string {
	return p.logoURI
}

// Type implements Provider.
func (p *PlexProvider) Type() string {
	return ProviderTypePlex
}

// Issuer implements Provider.
func (p *PlexProvider) Issuer() string {
	return plexIssuer
}

// ResponseMode implements Provider.
func (p *PlexProvider) ResponseMode() string {
	return ResponseModeQuery
}

// SharedRedirectURI implements Provider. Plex does not send the 'iss' parameter the shared redirect URI requires.
func (p *PlexProvider) SharedRedirectURI() bool {
	return false
}

// AuthenticationMethodsReference implements Provider. Plex asserts nothing about how the user authenticated, so the
// configured default values, or the values of a password sign in, are always adopted.
func (p *PlexProvider) AuthenticationMethodsReference(asserted []string) []string {
	return p.amr.resolve(asserted)
}

// AuthorizationRequest implements Provider. Plex returns the user to the forward URL exactly as it was given, so the
// state and the PIN id are carried in its query. The state, PIN id, and PIN code are also retained in the handle so the PIN
// which is completed is always the one this flow created, whatever the browser returns.
func (p *PlexProvider) AuthorizationRequest(ctx context.Context, options AuthorizationRequestOptions) (request *AuthorizationRequest, err error) {
	var data []byte

	if data, err = p.random.BytesCustomErr(32, nil); err != nil {
		return nil, fmt.Errorf("error generating the authorization request: %w", err)
	}

	device := newPlexDevice(options.RedirectURI, options.Language)

	pin := &plexPIN{}

	if err = p.do(ctx, http.MethodPost, p.pinsEndpoint+"?strong=true", "", device, pin); err != nil {
		return nil, fmt.Errorf("error creating the plex pin: %w", err)
	}

	if pin.ID == 0 || pin.Code == "" {
		return nil, fmt.Errorf("error creating the plex pin: %w: the 'id' and 'code' are required but one or both are absent", ErrPlexResponseInvalid)
	}

	id, state := strconv.FormatInt(pin.ID, 10), base64.RawURLEncoding.EncodeToString(data)

	request = &AuthorizationRequest{
		Handle: []byte(strings.Join([]string{state, id, pin.Code}, ":")),
	}

	forward := options.RedirectURI + "?" + url.Values{"state": []string{state}, "code": []string{id}}.Encode()

	request.URL = p.authorizationEndpoint + "#?" + url.Values{
		"clientID":                    []string{p.clientID},
		"code":                        []string{pin.Code},
		"forwardUrl":                  []string{forward},
		"context[device][product]":    []string{plexProduct},
		"context[device][version]":    []string{device.version},
		"context[device][deviceName]": []string{device.name},
	}.Encode()

	return request, nil
}

// IsResponseTo implements Provider.
func (p *PlexProvider) IsResponseTo(handle []byte, parameters url.Values) bool {
	state, _, _ := strings.Cut(string(handle), ":")

	return isStateEqual(parameters, oauth2.State{State: state})
}

// Complete implements Provider.
func (p *PlexProvider) Complete(ctx context.Context, request CompletionRequest) (claims *IdentityClaims, err error) {
	parts := strings.SplitN(string(request.Handle), ":", 3)

	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return nil, fmt.Errorf("error retrieving the plex pin: %w", ErrHandleInvalid)
	}

	state, id, code := parts[0], parts[1], parts[2]

	if subtle.ConstantTimeCompare([]byte(request.Parameters.Get("state")), []byte(state)) != 1 {
		return nil, fmt.Errorf("error retrieving the plex pin: %w", ErrPlexStateMismatch)
	}

	if issuer := request.Parameters.Get("iss"); issuer != "" && issuer != plexIssuer {
		return nil, fmt.Errorf("error retrieving the plex pin: %w", ErrPlexIssuerMismatch)
	}

	if subtle.ConstantTimeCompare([]byte(request.Parameters.Get("code")), []byte(id)) != 1 {
		return nil, fmt.Errorf("error retrieving the plex pin: %w", ErrPlexPINMismatch)
	}

	device := newPlexDevice(request.RedirectURI, request.Language)

	pin := &plexPIN{}

	if err = p.do(ctx, http.MethodGet, p.pinsEndpoint+"/"+url.PathEscape(id)+"?"+url.Values{"code": []string{code}}.Encode(), "", device, pin); err != nil {
		return nil, fmt.Errorf("error retrieving the plex pin: %w", err)
	}

	if pin.AuthToken == nil || *pin.AuthToken == "" {
		return nil, fmt.Errorf("error retrieving the plex pin: %w", ErrPlexPINUnauthorized)
	}

	user := &plexUser{}

	if err = p.do(ctx, http.MethodGet, p.userEndpoint, *pin.AuthToken, device, user); err != nil {
		return nil, fmt.Errorf("error requesting the plex user: %w", err)
	}

	if user.UUID == "" {
		return nil, fmt.Errorf("error requesting the plex user: %w: the 'uuid' is required but it is absent", ErrPlexResponseInvalid)
	}

	claims = &IdentityClaims{
		Issuer:            plexIssuer,
		Subject:           user.UUID,
		PreferredUsername: user.Username,
		Name:              user.Username,
		Email:             user.Email,
		RawProviders:      map[string]map[string]any{ProviderTypePlex: user.raw},
	}

	if user.Title != "" {
		claims.Name = user.Title
	}

	return claims, nil
}

func newPlexDevice(redirectURI, language string) plexDevice {
	device := plexDevice{name: plexProduct, version: utils.Version(), language: language}

	if uri, err := url.Parse(redirectURI); err == nil && uri.Scheme != "" && uri.Host != "" {
		device.name = fmt.Sprintf("%s (%s://%s)", plexProduct, uri.Scheme, uri.Host)
	}

	return device
}

func (p *PlexProvider) do(ctx context.Context, method, endpoint, token string, device plexDevice, v any) (err error) {
	var req *retryablehttp.Request

	if req, err = retryablehttp.NewRequestWithContext(ctx, method, endpoint, nil); err != nil {
		return err
	}

	req.Header.Set(headerAccept, mimeApplicationJSON)
	req.Header.Set(headerPlexProduct, plexProduct)
	req.Header.Set(headerPlexVersion, device.version)
	req.Header.Set(headerPlexClientIdentifier, p.clientID)
	req.Header.Set(headerPlexDeviceName, device.name)

	if device.language != "" {
		req.Header.Set(headerPlexLanguage, device.language)
	}

	if token != "" {
		req.Header.Set(headerPlexToken, token)
	}

	var resp *http.Response

	if resp, err = p.client.Do(req); err != nil {
		return err
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("%w: the endpoint returned status code %d", ErrPlexResponseInvalid, resp.StatusCode)
	}

	if mediaType, _, _ := mime.ParseMediaType(resp.Header.Get(headerContentType)); mediaType != mimeApplicationJSON {
		return fmt.Errorf("%w: the content type '%s' is not '%s'", ErrPlexResponseInvalid, resp.Header.Get(headerContentType), mimeApplicationJSON)
	}

	var data []byte

	if data, err = io.ReadAll(io.LimitReader(resp.Body, userinfoResponseLimit)); err != nil {
		return err
	}

	if err = json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%w: %w", ErrPlexResponseInvalid, err)
	}

	return nil
}
