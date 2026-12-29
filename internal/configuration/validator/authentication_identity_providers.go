// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/utils"
)

// ValidateAuthenticationBackendIdentityProviders validates and updates the external identity providers configuration.
func ValidateAuthenticationBackendIdentityProviders(config *schema.AuthenticationBackendIdentityProviders, validator *schema.StructValidator) {
	if len(config.Clients) == 0 {
		validator.Push(errors.New(errFmtIdentityProvidersClientsRequired))

		return
	}

	for _, id := range slices.Sorted(maps.Keys(config.Clients)) {
		validateAuthenticationBackendIdentityProvidersClient(id, config.Clients[id], validator)
	}

	validateAuthenticationBackendIdentityProvidersClientsUnique(config, validator)
}

func validateAuthenticationBackendIdentityProvidersClientsUnique(config *schema.AuthenticationBackendIdentityProviders, validator *schema.StructValidator) {
	types, issuers := map[string][]string{}, map[string][]string{}

	for _, id := range slices.Sorted(maps.Keys(config.Clients)) {
		client := config.Clients[id]

		switch {
		case client.OAuth2 != nil && client.Plex != nil:
			continue
		case client.Plex != nil:
			types[externalIdentityTypePlex] = append(types[externalIdentityTypePlex], id)
		case client.OAuth2 == nil:
			continue
		case client.OAuth2.Type == externalIdentityTypeDiscord, client.OAuth2.Type == externalIdentityTypeGitHub:
			types[client.OAuth2.Type] = append(types[client.OAuth2.Type], id)
		case client.OAuth2.Type == externalIdentityTypeOpenIDConnect && client.OAuth2.Issuer != "":
			issuers[client.OAuth2.Issuer] = append(issuers[client.OAuth2.Issuer], id)
		}
	}

	for _, providerType := range []string{externalIdentityTypeDiscord, externalIdentityTypePlex, externalIdentityTypeGitHub} {
		if len(types[providerType]) > 1 {
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientTypeDuplicate, providerType, utils.StringJoinAnd(types[providerType])))
		}
	}

	if utils.Dev && os.Getenv(envExternalIdentityOpenIDConnectAllowDuplicateIssuer) == "true" {
		return
	}

	for _, issuer := range slices.Sorted(maps.Keys(issuers)) {
		if len(issuers[issuer]) > 1 {
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientIssuerDuplicate, issuer, utils.StringJoinAnd(issuers[issuer])))
		}
	}
}

func validateAuthenticationBackendIdentityProvidersClient(id string, config schema.AuthenticationBackendIdentityProvidersClient, validator *schema.StructValidator) {
	if !reExternalIdentityProviderID.MatchString(id) {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientID, id, reExternalIdentityProviderID.String()))

		return
	}

	switch {
	case config.OAuth2 != nil && config.Plex != nil:
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientOptionsMultiple, id))
	case config.OAuth2 != nil:
		validateAuthenticationBackendIdentityProvidersClientOAuth2(id, config.OAuth2, validator)
	case config.Plex != nil:
		validateAuthenticationBackendIdentityProvidersClientPlex(id, config.Plex, validator)
	default:
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientOptionsNone, id))
	}
}

func validateAuthenticationBackendIdentityProvidersClientPlex(id string, config *schema.AuthenticationBackendIdentityProvidersClientPlex, validator *schema.StructValidator) {
	validateAuthenticationBackendIdentityProvidersClientCommon(id, externalIdentityOptionPlex, config.Name, config.ClientID, config.LogoURI, validator)

	// Plex asserts nothing about how the user authenticated, so a sign in with it is only ever a password sign in.
	if _, ok := config.ClaimsMapping["amr"]; ok {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientPlexClaimsMappingAMR, id))
	}

	validateAuthenticationBackendIdentityProvidersClientClaimsMapping(id, externalIdentityOptionPlex, config.ClaimsMapping, validator)
}

func validateAuthenticationBackendIdentityProvidersClientCommon(id, option, name, clientID, logoURI string, validator *schema.StructValidator) {
	if name == "" {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientOptionRequired, id, option, "name"))
	}

	if clientID == "" {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientOptionRequired, id, option, "client_id"))
	}

	validateAuthenticationBackendIdentityProvidersClientLogoURI(id, option, logoURI, validator)
}

func validateAuthenticationBackendIdentityProvidersClientOAuth2(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	validateAuthenticationBackendIdentityProvidersClientCommon(id, externalIdentityOptionOAuth2, config.Name, config.ClientID, config.LogoURI, validator)
	validateAuthenticationBackendIdentityProvidersClientIssuerParameter(id, config, validator)

	switch config.Type {
	case "", externalIdentityTypeOpenIDConnect:
		config.Type = externalIdentityTypeOpenIDConnect

		validateAuthenticationBackendIdentityProvidersClientOpenIDConnect(id, config, validator)
	case externalIdentityTypeDiscord:
		validateAuthenticationBackendIdentityProvidersClientDiscord(id, config, validator)
	case externalIdentityTypeGitHub:
		validateAuthenticationBackendIdentityProvidersClientGitHub(id, config, validator)
	default:
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientType, id, utils.StringJoinOr(validExternalIdentityTypes), config.Type))
	}
}

func validateAuthenticationBackendIdentityProvidersClientOpenIDConnect(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	validateAuthenticationBackendIdentityProvidersClientIssuer(id, config, validator)
	validateAuthenticationBackendIdentityProvidersClientScopes(config, "openid", defaultExternalIdentityOpenIDConnectScopes)

	if slices.Contains(strings.Fields(strings.Join(config.Scopes, " ")), oidc.ScopeOfflineAccess) {
		validator.PushWarning(fmt.Errorf(errFmtIdentityProvidersClientScopeOfflineAccess, id))
	}

	validateAuthenticationBackendIdentityProvidersClientSecurityProfileDefaults(id, config, validator)
	validateAuthenticationBackendIdentityProvidersClientResponseType(id, config, validExternalIdentityResponseTypes, validator)

	// The query must never carry a token.
	modes := validExternalIdentityTokenResponseModes

	if config.ResponseType == "code" {
		modes = validExternalIdentityResponseModes
	}

	validateAuthenticationBackendIdentityProvidersClientResponseMode(id, config, modes, validator)

	// Nothing requires client authentication when there is no code to exchange and the request is not pushed.
	if config.TokenEndpointAuthMethod == "" && config.ClientSecret == "" && !externalIdentityUsesCode(config) && !config.RequirePushedAuthorizationRequests {
		config.TokenEndpointAuthMethod = "none"
	}

	validateAuthenticationBackendIdentityProvidersClientAuthMethod(id, config, validExternalIdentityAuthMethods, validator)
	validateAuthenticationBackendIdentityProvidersClientAuthSigningKey(id, config, validator)
	validateAuthenticationBackendIdentityProvidersClientAuthSigningAlg(id, config, validator)
	validateAuthenticationBackendIdentityProvidersClientTLS(id, config, validator)
	validateAuthenticationBackendIdentityProvidersClientRequestObjects(id, config, validator)
	validateAuthenticationBackendIdentityProvidersClientDPoP(id, config, validator)

	validateAuthenticationBackendIdentityProvidersClientSigningAlgs(id, config, validator)
	validateAuthenticationBackendIdentityProvidersClientAuthorizationSigningAlg(id, config, validator)
	validateAuthenticationBackendIdentityProvidersClientPKCE(id, config, validator)
	validateAuthenticationBackendIdentityProvidersClientNonce(id, config, validator)
	validateAuthenticationBackendIdentityProvidersClientAuthorizationParameters(id, config, validator)
	validateAuthenticationBackendIdentityProvidersClientAMR(id, config, validator)
	validateAuthenticationBackendIdentityProvidersClientClaimsMapping(id, externalIdentityOptionOAuth2, config.ClaimsMapping, validator)
	validateAuthenticationBackendIdentityProvidersClientEndpoints(id, config, validator)

	if config.Discovery.Disable {
		validateAuthenticationBackendIdentityProvidersClientDiscoveryDisabled(id, config, validator)
	}

	validateAuthenticationBackendIdentityProvidersClientSecurityProfile(id, config, validator)
}

// The parameter is the only thing which tells the providers which share a redirect URI apart, so it can't be optional.
func validateAuthenticationBackendIdentityProvidersClientIssuerParameter(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	if !config.AllowMissingIssuerParameter {
		return
	}

	if config.SharedRedirectURI {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientIssuerParameter, id, "shared_redirect_uri"))
	}

	if config.AuthorizationResponseIssParameterSupported {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientIssuerParameter, id, "authorization_response_iss_parameter_supported"))
	}
}

// Without a nonce only Proof Key for Code Exchange prevents an ID Token of another sign in from being used.
func validateAuthenticationBackendIdentityProvidersClientNonce(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	if config.DisableNonce && config.AllowUndeclaredPKCE {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientNonce, id))
	}

	if config.DisableNonce && config.ResponseType != "" && config.ResponseType != "code" {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientNonceResponseType, id, config.ResponseType))
	}
}

func validateAuthenticationBackendIdentityProvidersClientSigningAlgs(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	switch config.IDTokenSignedResponseAlg {
	case "":
		if config.Discovery.Disable {
			config.IDTokenSignedResponseAlg = "RS256"
		}
	default:
		if !utils.IsStringInSlice(config.IDTokenSignedResponseAlg, validExternalIdentityAlgs) {
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientAlg, id, utils.StringJoinOr(validExternalIdentityAlgs), config.IDTokenSignedResponseAlg))
		}
	}

	if config.UserInfoSignedResponseAlg != "" && !utils.IsStringInSlice(config.UserInfoSignedResponseAlg, validExternalIdentityAlgs) {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientUserInfoAlg, id, utils.StringJoinOr(validExternalIdentityAlgs), config.UserInfoSignedResponseAlg))
	}
}

func validateAuthenticationBackendIdentityProvidersClientAuthorizationSigningAlg(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	signed := utils.IsStringInSlice(config.ResponseMode, validExternalIdentitySignedResponseModes)

	switch {
	case config.AuthorizationSignedResponseAlg == "":
		if signed && config.Discovery.Disable {
			config.AuthorizationSignedResponseAlg = "RS256"
		}
	case !signed:
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientAuthorizationAlgMode, id, utils.StringJoinOr(validExternalIdentitySignedResponseModes), config.ResponseMode))
	case !utils.IsStringInSlice(config.AuthorizationSignedResponseAlg, validExternalIdentityAlgs):
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientAuthorizationAlg, id, utils.StringJoinOr(validExternalIdentityAlgs), config.AuthorizationSignedResponseAlg))
	}
}

func validateAuthenticationBackendIdentityProvidersClientDiscoveryDisabled(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	if config.Endpoints.Authorization == "" {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientEndpoint, id, "authorization"))
	}

	if config.Endpoints.Token == "" && externalIdentityUsesCode(config) {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientEndpoint, id, "token"))
	}

	if config.Endpoints.JSONWebKeys == "" && len(config.JSONWebKeys) == 0 {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientEndpointJWKS, id))
	}

	if !config.AllowUndeclaredPKCE && externalIdentityUsesCode(config) {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientUndeclaredPKCE, id))
	}

	if config.RequirePushedAuthorizationRequests && config.Endpoints.PushedAuthorizationRequest == "" {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientEndpointPAR, id))
	}
}

func validateAuthenticationBackendIdentityProvidersClientDiscord(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	validateAuthenticationBackendIdentityProvidersClientUnsupported(id, config, append(externalIdentityOpenIDConnectOnlyOptions(config), externalIdentityOption{"shared_redirect_uri", config.SharedRedirectURI}), validator)

	validateAuthenticationBackendIdentityProvidersClientScopes(config, "identify", defaultExternalIdentityDiscordScopes)
	validateAuthenticationBackendIdentityProvidersClientResponseType(id, config, validExternalIdentityCodeResponseTypes, validator)
	validateAuthenticationBackendIdentityProvidersClientResponseMode(id, config, validExternalIdentityQueryResponseModes, validator)
	validateAuthenticationBackendIdentityProvidersClientAuthMethod(id, config, validExternalIdentityConfidentialMethods, validator)
	validateAuthenticationBackendIdentityProvidersClientPKCE(id, config, validator)
	validateAuthenticationBackendIdentityProvidersClientAMRDefault(id, config.AuthenticationMethodsReference.Default, validator)
	validateAuthenticationBackendIdentityProvidersClientClaimsMapping(id, externalIdentityOptionOAuth2, config.ClaimsMapping, validator)
}

func validateAuthenticationBackendIdentityProvidersClientGitHub(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	validateAuthenticationBackendIdentityProvidersClientUnsupported(id, config, externalIdentityOpenIDConnectOnlyOptions(config), validator)

	if len(config.Scopes) == 0 {
		config.Scopes = append([]string(nil), defaultExternalIdentityGitHubScopes...)
	}

	validateAuthenticationBackendIdentityProvidersClientResponseType(id, config, validExternalIdentityCodeResponseTypes, validator)
	validateAuthenticationBackendIdentityProvidersClientResponseMode(id, config, validExternalIdentityQueryResponseModes, validator)
	validateAuthenticationBackendIdentityProvidersClientAuthMethod(id, config, validExternalIdentityConfidentialMethods, validator)
	validateAuthenticationBackendIdentityProvidersClientPKCE(id, config, validator)
	validateAuthenticationBackendIdentityProvidersClientAMRDefault(id, config.AuthenticationMethodsReference.Default, validator)
	validateAuthenticationBackendIdentityProvidersClientClaimsMapping(id, externalIdentityOptionOAuth2, config.ClaimsMapping, validator)
}

type externalIdentityOption struct {
	name       string
	configured bool
}

func externalIdentityOpenIDConnectOnlyOptions(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) []externalIdentityOption {
	return []externalIdentityOption{
		{"issuer", config.Issuer != ""},
		{"id_token_signed_response_alg", config.IDTokenSignedResponseAlg != ""},
		{"authentication_methods_reference.trust", config.AuthenticationMethodsReference.Trust},
		{"authentication_methods_reference.override", config.AuthenticationMethodsReference.Override},
		{"discovery.disable", config.Discovery.Disable},
		{"authorization_response_iss_parameter_supported", config.AuthorizationResponseIssParameterSupported},
		{"require_pushed_authorization_requests", config.RequirePushedAuthorizationRequests},
		{"allow_undeclared_pkce", config.AllowUndeclaredPKCE},
		{"allow_incomplete_userinfo", config.AllowIncompleteUserInfo},
		{"allow_ignored_login_prompt", config.AllowIgnoredLoginPrompt},
		{"allow_invalid_auth_time", config.AllowInvalidAuthTime},
		{"disable_nonce", config.DisableNonce},
		{"token_endpoint_auth_signing_key", config.TokenEndpointAuthSigningKey.Key != nil},
		{"token_endpoint_auth_signing_alg", config.TokenEndpointAuthSigningAlg != ""},
		{"request_object_signing_key", config.RequestObjectSigningKey.Key != nil},
		{"dpop_signing_key", config.DPoPSigningKey.Key != nil},
		{"tls", config.TLS.CertificateChain.HasCertificates() || config.TLS.PrivateKey != nil},
		{"security_profile", externalIdentityHasSecurityProfile(config)},
		{"authorization_signed_response_alg", config.AuthorizationSignedResponseAlg != ""},
		{"userinfo_signed_response_alg", config.UserInfoSignedResponseAlg != ""},
		{"endpoints", config.Endpoints != schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{}},
		{"jwks", len(config.JSONWebKeys) != 0},
	}
}

func validateAuthenticationBackendIdentityProvidersClientUnsupported(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, options []externalIdentityOption, validator *schema.StructValidator) {
	for _, option := range options {
		if option.configured {
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientOptionUnsupported, id, option.name, config.Type))
		}
	}
}

func validateAuthenticationBackendIdentityProvidersClientScopes(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, required string, defaults []string) {
	if len(config.Scopes) == 0 {
		config.Scopes = append([]string(nil), defaults...)
	} else if !utils.IsStringInSlice(required, config.Scopes) {
		config.Scopes = append([]string{required}, config.Scopes...)
	}
}

func validateAuthenticationBackendIdentityProvidersClientResponseType(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, valid []string, validator *schema.StructValidator) {
	switch {
	case config.ResponseType == "":
		config.ResponseType = "code"
	case !utils.IsStringInSlice(config.ResponseType, valid):
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientResponseType, id, utils.StringJoinOr(valid), config.ResponseType))
	}
}

func validateAuthenticationBackendIdentityProvidersClientResponseMode(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, valid []string, validator *schema.StructValidator) {
	switch {
	case config.ResponseMode == "":
		config.ResponseMode = valid[0]
	case !utils.IsStringInSlice(config.ResponseMode, valid):
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientResponseMode, id, utils.StringJoinOr(valid), config.ResponseType, config.ResponseMode))
	}
}

func externalIdentityUsesCode(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) bool {
	return config.ResponseType != "id_token" && config.ResponseType != "id_token token"
}

func validateAuthenticationBackendIdentityProvidersClientAuthMethod(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, valid []string, validator *schema.StructValidator) {
	switch {
	case config.TokenEndpointAuthMethod == "":
		config.TokenEndpointAuthMethod = "client_secret_basic"
	case !utils.IsStringInSlice(config.TokenEndpointAuthMethod, valid):
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientAuthMethod, id, utils.StringJoinOr(valid), config.TokenEndpointAuthMethod))

		return
	}

	switch config.TokenEndpointAuthMethod {
	case "none", "private_key_jwt", "tls_client_auth", "self_signed_tls_client_auth":
		break
	default:
		if config.ClientSecret == "" {
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientSecretRequired, id, config.TokenEndpointAuthMethod))
		}
	}
}

func validateAuthenticationBackendIdentityProvidersClientAuthSigningKey(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	key := &config.TokenEndpointAuthSigningKey

	switch {
	case config.TokenEndpointAuthMethod != oidc.ClientAuthMethodPrivateKeyJWT:
		if key.Key != nil {
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientSigningKeyMethod, id, config.TokenEndpointAuthMethod))
		}

		return
	case key.Key == nil:
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientSigningKeyRequired, id))

		return
	}

	validateAuthenticationBackendIdentityProvidersClientSigningKey(id, "token_endpoint_auth_signing_key", config, key, validator)
}

func validateAuthenticationBackendIdentityProvidersClientPKCE(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	switch config.PKCE.ChallengeMethod {
	case "":
		config.PKCE.ChallengeMethod = "S256"
	case "S256":
		break
	default:
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientPKCE, id, config.PKCE.ChallengeMethod))
	}
}

func validateAuthenticationBackendIdentityProvidersClientAuthorizationParameters(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	names := make([]string, 0, len(config.AuthorizationParameters))

	for name := range config.AuthorizationParameters {
		names = append(names, name)
	}

	slices.Sort(names)

	for _, name := range names {
		switch {
		case !reExternalIdentityAuthParamName.MatchString(name):
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientParamName, id, name, reExternalIdentityAuthParamName.String()))
		case utils.IsStringInSlice(name, reservedExternalIdentityAuthParams):
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientParamReserved, id, name))
		}
	}

	if _, ok := config.AuthorizationParameters["prompt"]; !ok {
		if config.AuthorizationParameters == nil {
			config.AuthorizationParameters = map[string]string{}
		}

		config.AuthorizationParameters["prompt"] = "login"
	}
}

func validateAuthenticationBackendIdentityProvidersClientEndpoints(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	endpoints := []struct {
		name  string
		value string
	}{
		{"authorization", config.Endpoints.Authorization},
		{"token", config.Endpoints.Token},
		{"userinfo", config.Endpoints.UserInfo},
		{"jwks", config.Endpoints.JSONWebKeys},
		{"pushed_authorization_request", config.Endpoints.PushedAuthorizationRequest},
	}

	for _, endpoint := range endpoints {
		if endpoint.value == "" {
			continue
		}

		parsed, err := url.Parse(endpoint.value)
		if err != nil {
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientEndpointParse, id, endpoint.name, err))

			continue
		}

		switch {
		case parsed.Scheme != schemeHTTPS:
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientEndpointScheme, id, endpoint.name, parsed.Scheme))
		case parsed.Host == "":
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientEndpointHost, id, endpoint.name, endpoint.value))
		}
	}
}

func validateAuthenticationBackendIdentityProvidersClientIssuer(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	if config.Issuer == "" {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientOptionRequired, id, externalIdentityOptionOAuth2, "issuer"))

		return
	}

	issuer, err := url.Parse(config.Issuer)
	if err != nil {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientIssuerParse, id, err))

		return
	}

	switch {
	case issuer.Scheme != schemeHTTPS:
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientIssuerScheme, id, issuer.Scheme))
	case issuer.Host == "":
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientIssuerHost, id, config.Issuer))
	case issuer.RawQuery != "" || issuer.Fragment != "" || issuer.ForceQuery:
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientIssuerQuery, id, config.Issuer))
	}
}

func validateAuthenticationBackendIdentityProvidersClientLogoURI(id, option string, logoURI string, validator *schema.StructValidator) {
	if logoURI == "" {
		return
	}

	logo, err := url.Parse(logoURI)
	if err != nil {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientLogoURIParse, id, option, err))

		return
	}

	switch logo.Scheme {
	case schemeHTTPS:
		if logo.Host != "" {
			return
		}
	case schemeData:
		if reExternalIdentityLogoURIDataImage.MatchString(logoURI) {
			return
		}
	}

	validator.Push(fmt.Errorf(errFmtIdentityProvidersClientLogoURI, id, option, logoURI))
}

func validateAuthenticationBackendIdentityProvidersClientClaimsMapping(id, option string, mapping map[string]string, validator *schema.StructValidator) {
	if _, err := expression.NewClaimsMapping(mapping); err != nil {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientClaimsMapping, id, option, err))
	}
}

func validateAuthenticationBackendIdentityProvidersClientAMR(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	if config.AuthenticationMethodsReference.Override && len(config.AuthenticationMethodsReference.Default) == 0 {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientAMROverride, id))
	}

	validateAuthenticationBackendIdentityProvidersClientAMRDefault(id, config.AuthenticationMethodsReference.Default, validator)
}

func validateAuthenticationBackendIdentityProvidersClientAMRDefault(id string, values []string, validator *schema.StructValidator) {
	if utils.IsStringInSlice("", values) {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientAMRDefaultEmpty, id))
	}
}
