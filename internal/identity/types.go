// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"encoding/json/v2"
	"net/url"
	"time"
)

// IdentityClaims represents the validated claims Authelia consumes from an ID Token.
type IdentityClaims struct {
	Issuer                         string
	Subject                        string
	PreferredUsername              string
	Name                           string
	Email                          string
	AuthenticationMethodsReference []string

	// AuthenticatedAt is when the user authenticated at the provider, which is the zero time when the provider didn't say.
	AuthenticatedAt time.Time

	// ClientID is the identifier Authelia is registered with the provider with. Like the other values of the session at
	// the provider it's only set by an OpenID Connect 1.0 Provider.
	ClientID string

	// SessionID is the 'sid' claim of the ID Token, which is empty when it has none.
	SessionID string

	// SessionState is the 'session_state' of the authorization response, which is empty when it has none.
	SessionState string

	// IDToken is the ID Token as it was issued.
	IDToken string

	// RawIDToken is the claims of the ID Token, which only the claims mapping expressions consume.
	RawIDToken map[string]any

	// RawUserInfo is the claims of the UserInfo Response, or the equivalent response of a provider which is not an
	// OpenID Connect 1.0 Provider, which only the claims mapping expressions consume.
	RawUserInfo map[string]any

	// RawProviders is the claims specific to the type of a provider by the name of their source, which only the claims
	// mapping expressions consume.
	RawProviders map[string]map[string]any
}

// Provider is an external identity provider users may sign in to Authelia with.
type Provider interface {
	// ID returns the identifier of the provider, which appears in its URLs and in the account links made with it.
	ID() string

	// Name returns the display name of the provider.
	Name() string

	// LogoURI returns the URL of the logo displayed on the sign in button of the provider, which may be empty.
	LogoURI() string

	// Protocol returns the protocol the provider uses, which is the name of the option it's configured with.
	Protocol() string

	// Type returns the type of the provider.
	Type() string

	// Issuer returns the issuer which, together with the subject of an identity, identifies the identity in account
	// links.
	Issuer() string

	// ResponseMode returns the response mode the provider delivers the authorization response with. That of a response which
	// is signed is the one which delivers it the same way.
	ResponseMode() string

	// SharedRedirectURI returns true when the provider uses the redirect URI shared by every provider configured to use
	// it rather than a redirect URI of its own. An authorization response delivered to the shared redirect URI must
	// carry the 'iss' parameter described by RFC9207.
	SharedRedirectURI() bool

	// AuthenticationMethodsReference returns the Authentication Method Reference values a session adopts for an identity
	// the provider asserted the given values for, which may be none.
	AuthenticationMethodsReference(asserted []string) []string

	// AuthorizationRequest constructs an authorization request for the provider.
	AuthorizationRequest(ctx context.Context, options AuthorizationRequestOptions) (request *AuthorizationRequest, err error)

	// IsResponseTo returns true when the authorization response has the state of the authorization request the handle is of.
	// Anything else about the response is only validated by Complete.
	IsResponseTo(handle []byte, parameters url.Values) bool

	// Complete validates the authorization response against the handle of the authorization request, completes the
	// authorization with it, and returns the identity it established. This includes the 'state' parameter, the 'iss'
	// parameter described by RFC9207, and an error response. The identity is only returned once everything the provider
	// type requires of it is validated. The caller must ensure a handle is only ever used once.
	Complete(ctx context.Context, request CompletionRequest) (claims *IdentityClaims, err error)
}

// AuthorizationRequestOptions represents the values an authorization request is constructed with.
type AuthorizationRequestOptions struct {
	RedirectURI string

	// Language is the language tag of the language the user chose in the portal, which may be empty.
	Language string

	// Reauthenticate requires that the provider is asked to authenticate the user again and to say when it did, whatever the
	// configured parameters are. Only an OpenID Connect 1.0 Provider can be asked to.
	Reauthenticate bool

	// LoginHint tells the provider who is expected to sign in, which may be empty. It's never verified.
	LoginHint string

	// Interactive requires that the provider is asked to interact with the user, for a login the user may not have started.
	Interactive bool
}

// AuthorizationRequest represents a constructed authorization request.
type AuthorizationRequest struct {
	URL string

	// Handle is what the provider must be given to complete the authorization. It contains secrets, so it must only be
	// stored in the session of the user the request is for, and must never be logged.
	Handle []byte
}

// CompletionRequest represents the values an authorization is completed with.
type CompletionRequest struct {
	// Parameters are the parameters of the authorization response, including any which are repeated.
	Parameters url.Values

	// ResponseMode is the response mode the authorization response was delivered with.
	ResponseMode string

	// Handle is the handle of the authorization request.
	Handle []byte

	// RedirectURI is the redirect URI the authorization response was delivered to.
	RedirectURI string

	Language string
}

type discordUser struct {
	ID         string  `json:"id"`
	Username   string  `json:"username"`
	GlobalName *string `json:"global_name"`
	Email      *string `json:"email"`
	Verified   *bool   `json:"verified"`

	raw map[string]any
}

type githubUser struct {
	ID    int64   `json:"id"`
	Login string  `json:"login"`
	Name  *string `json:"name"`

	raw map[string]any
}

// UnmarshalJSON retains the raw claims of the user alongside the values Authelia consumes.
func (u *githubUser) UnmarshalJSON(data []byte) (err error) {
	type alias githubUser

	if err = json.Unmarshal(data, (*alias)(u)); err != nil {
		return err
	}

	return json.Unmarshal(data, &u.raw)
}
