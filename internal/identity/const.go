// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"crypto/tls"
	"errors"
	"time"

	"authelia.com/client/oauth2"
)

const leewayClock = time.Minute

var supportedIDTokenSigningAlgs = []oauth2.SigningAlg{
	oauth2.SigningAlgES256, oauth2.SigningAlgES384, oauth2.SigningAlgES512,
	oauth2.SigningAlgPS256, oauth2.SigningAlgPS384, oauth2.SigningAlgPS512,
	oauth2.SigningAlgRS256, oauth2.SigningAlgRS384, oauth2.SigningAlgRS512,
}

// FAPI 1.0 Part 2: Advanced Section 8.6, FAPI 2.0 Security Profile Section 5.4.1.
var supportedFAPISigningAlgs = []oauth2.SigningAlg{oauth2.SigningAlgES256, oauth2.SigningAlgPS256}

// FAPI 1.0 Part 2: Advanced Section 8.5: only these are permitted for TLS 1.2. The others it permits aren't implemented.
var cipherSuitesFAPI1Advanced = []uint16{
	tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256, tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
}

// FAPI 1.0 Part 1: Baseline Section 7.1, FAPI 2.0 Security Profile Section 5.2.2: only those BCP195 recommends are permitted for TLS 1.2.
var cipherSuitesFAPI = []uint16{
	tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256, tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
	tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256, tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
}

const timeoutPreloadKeys = time.Second * 30

const timeoutEndSession = time.Second * 3

const (
	headerAccept      = "Accept"
	headerContentType = "Content-Type"

	mimeApplicationJSON = "application/json"

	claimPreferredUsername = "preferred_username"
	claimName              = "name"
	claimEmail             = "email"
	claimAuthnMethodRefs   = "amr"
	claimSessionID         = "sid"
	claimAuthTime          = "auth_time"

	parameterPrompt    = "prompt"
	parameterMaxAge    = "max_age"
	parameterACRValues = "acr_values"
	parameterClaims    = "claims"
	parameterIssuer    = "iss"
	parameterState     = "state"
	parameterResponse  = "response"
)

const (
	// ProtocolOAuth2 is the protocol of a provider which uses OAuth 2.0, which includes OpenID Connect 1.0.
	ProtocolOAuth2 = "oauth2"
)

const (
	// ProviderTypeOpenIDConnect is the type of a provider which is an OpenID Connect 1.0 Provider.
	ProviderTypeOpenIDConnect = "openid_connect"

	// ProviderTypeDiscord is the type of a provider which is Discord.
	ProviderTypeDiscord = "discord"

	// ProviderTypeGitHub is the type of a provider which is GitHub.
	ProviderTypeGitHub = "github"

	// ResponseModeQuery is the response mode which delivers the authorization response in the query of a GET request
	// to the redirect URI.
	ResponseModeQuery = "query"

	// ResponseModeFormPost is the response mode which delivers the authorization response in the form body of a POST
	// request to the redirect URI.
	ResponseModeFormPost = "form_post"

	// ResponseModeFragment is the response mode which delivers the authorization response in the fragment of the redirect
	// URI, which the browser never sends.
	ResponseModeFragment = "fragment"

	responseModeJWT         = "jwt"
	responseModeQueryJWT    = "query.jwt"
	responseModeFormPostJWT = "form_post.jwt"

	// ResponseTypeCode is the response type of the Authorization Code Flow.
	ResponseTypeCode = "code"

	// ResponseTypeIDToken is the response type of the Implicit Flow which only has an ID Token.
	ResponseTypeIDToken = "id_token"

	// ResponseTypeIDTokenToken is the response type of the Implicit Flow which has an ID Token and an access token.
	ResponseTypeIDTokenToken = "id_token token"

	// ResponseTypeCodeIDToken is the response type of the Hybrid Flow which has a code and an ID Token.
	ResponseTypeCodeIDToken = "code id_token"

	// ResponseTypeCodeToken is the response type of the Hybrid Flow which has a code and an access token.
	ResponseTypeCodeToken = "code token"

	// ResponseTypeCodeIDTokenToken is the response type of the Hybrid Flow which has a code, an ID Token, and an access
	// token.
	ResponseTypeCodeIDTokenToken = "code id_token token"
)

const (
	claimsMappingSourceIDToken  = "id_token"
	claimsMappingSourceUserInfo = "userinfo"
)

const (
	discordIssuer                = "https://discord.com"
	discordAuthorizationEndpoint = "https://discord.com/oauth2/authorize"
	discordTokenEndpoint         = "https://discord.com/api/oauth2/token" //nolint:gosec // This is a URL, not a credential.
	discordUserEndpoint          = "https://discord.com/api/v10/users/@me"
)

const (
	githubIssuer                = "https://github.com/login/oauth"
	githubAuthorizationEndpoint = "https://github.com/login/oauth/authorize"
	githubTokenEndpoint         = "https://github.com/login/oauth/access_token" //nolint:gosec // This is a URL, not a credential.
	githubUserEndpoint          = "https://api.github.com/user"
	githubEmailsEndpoint        = "https://api.github.com/user/emails"
	githubOrganizationsEndpoint = "https://api.github.com/user/orgs"
	githubTeamsEndpoint         = "https://api.github.com/user/teams"

	headerGitHubAPIVersion    = "X-GitHub-Api-Version"
	githubAPIVersion          = "2026-03-10"
	mimeApplicationGitHubJSON = "application/vnd.github+json"

	githubScopeReadOrg   = "read:org"
	githubScopeUser      = "user"
	githubScopeUserEmail = "user:email"

	githubClaimEmail         = "email"
	githubClaimEmails        = "emails"
	githubClaimPrimary       = "primary"
	githubClaimVerified      = "verified"
	githubClaimOrganizations = "organizations"
	githubClaimTeams         = "teams"

	githubListPerPage    = 100
	githubListPagesLimit = 10
)

const (
	headerAuthorization = "Authorization"

	userinfoResponseLimit = 1024 * 512
)

var (

	// ErrIdentityDisabled is returned when the claims mapping of a provider refused the sign in.
	ErrIdentityDisabled = errors.New("the claims mapping disabled the sign in")

	// ErrRedirectInsecure is returned when a provider responds with a redirect to a URL which does not use the https
	// scheme.
	ErrRedirectInsecure = errors.New("the provider redirected to a url which does not use the https scheme")

	// ErrDiscordUserInvalid is returned when the Discord current user response could not be used.
	ErrDiscordUserInvalid = errors.New("the discord user response is invalid")

	// ErrGitHubResponseInvalid is returned when a GitHub response could not be used.
	ErrGitHubResponseInvalid = errors.New("the github response is invalid")
)

const (
	logoutReplayIssuer = "external_identity_logout"
)

const (
	sessionCollectionFrequency = 15 * time.Minute
	sessionCollectionPage      = 500

	// SessionCollectionConfirm is how long the SessionCollector waits before it looks up a session which appeared to be
	// absent a second time, as a session is momentarily absent while its identifier is being regenerated.
	SessionCollectionConfirm = 2 * time.Second
)
