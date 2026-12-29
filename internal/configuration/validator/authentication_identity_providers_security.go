// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"crypto/rsa"
	"fmt"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/utils"
)

func externalIdentityHasSecurityProfile(config *schema.AuthenticationBackendIdentityProvidersClientOAuth2) bool {
	return config.SecurityProfile != "" && config.SecurityProfile != oidc.SecurityProfileNone
}

// The defaults of the options a security profile only permits one value of are that value.
func validateAuthenticationBackendIdentityProvidersClientSecurityProfileDefaults(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	switch config.SecurityProfile {
	case "", oidc.SecurityProfileNone, oidc.SecurityProfileFAPI1Baseline:
		return
	case oidc.SecurityProfileFAPI1Advanced:
		if config.ResponseMode == "" && (config.ResponseType == "" || config.ResponseType == "code") {
			config.ResponseMode = oidc.ResponseModeJWT
		}
	case oidc.SecurityProfileFAPI2:
		config.RequirePushedAuthorizationRequests = true
	default:
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientSecurityProfile, id, utils.StringJoinOr(oidc.SecurityProfileNames), config.SecurityProfile))
	}
}

// The relying party library also refuses what a security profile doesn't permit, but it describes that with the names of
// its own options.
func validateAuthenticationBackendIdentityProvidersClientSecurityProfile(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	profile, methods := config.SecurityProfile, validExternalIdentityFAPIAuthMethods

	switch profile {
	case oidc.SecurityProfileFAPI1Baseline:
		methods = validExternalIdentityFAPI1BaselineAuthMethods

		validateAuthenticationBackendIdentityProvidersClientFAPI1(id, config, validator)
	case oidc.SecurityProfileFAPI1Advanced:
		validateAuthenticationBackendIdentityProvidersClientFAPI1(id, config, validator)
		validateAuthenticationBackendIdentityProvidersClientFAPI1Advanced(id, config, validator)
		validateAuthenticationBackendIdentityProvidersClientFAPIAlgs(id, config, validator)
	case oidc.SecurityProfileFAPI2:
		validateAuthenticationBackendIdentityProvidersClientFAPI2(id, config, validator)
		validateAuthenticationBackendIdentityProvidersClientFAPIAlgs(id, config, validator)
	default:
		return
	}

	if !utils.IsStringInSlice(config.TokenEndpointAuthMethod, methods) {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientProfileValue, id, "token_endpoint_auth_method", oneOf(methods), profile, config.TokenEndpointAuthMethod))
	}

	validateAuthenticationBackendIdentityProvidersClientProfileForbidden(id, profile, []externalIdentityOption{
		{"discovery.disable", config.Discovery.Disable},
		{"endpoints", config.Endpoints != schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{}},
		{"jwks", len(config.JSONWebKeys) != 0},
	}, validator)
}

func validateAuthenticationBackendIdentityProvidersClientFAPIAlgs(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	algs := []struct{ name, value string }{
		{"id_token_signed_response_alg", config.IDTokenSignedResponseAlg},
		{"userinfo_signed_response_alg", config.UserInfoSignedResponseAlg},
		{"authorization_signed_response_alg", config.AuthorizationSignedResponseAlg},
		{"token_endpoint_auth_signing_key.algorithm", config.TokenEndpointAuthSigningKey.Algorithm},
		{"request_object_signing_key.algorithm", config.RequestObjectSigningKey.Algorithm},
		{"dpop_signing_key.algorithm", config.DPoPSigningKey.Algorithm},
	}

	for _, alg := range algs {
		if alg.value != "" && !utils.IsStringInSlice(alg.value, validExternalIdentityFAPIAlgs) {
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientProfileValue, id, alg.name, oneOf(validExternalIdentityFAPIAlgs), config.SecurityProfile, alg.value))
		}
	}
}

func validateAuthenticationBackendIdentityProvidersClientFAPI1(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	if !utils.IsStringInSlice(config.ResponseType, validExternalIdentityFAPI1ResponseTypes) {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientProfileValue, id, "response_type", oneOf(validExternalIdentityFAPI1ResponseTypes), config.SecurityProfile, config.ResponseType))
	}

	validateAuthenticationBackendIdentityProvidersClientProfileForbidden(id, config.SecurityProfile, []externalIdentityOption{
		{"shared_redirect_uri", config.SharedRedirectURI},
		{"disable_nonce", config.DisableNonce},
	}, validator)
}

func validateAuthenticationBackendIdentityProvidersClientFAPI1Advanced(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	if config.ResponseType == "code" && config.ResponseMode != oidc.ResponseModeJWT {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientProfileValue, id, "response_mode", "'jwt'", config.SecurityProfile, config.ResponseMode))
	}

	if config.RequestObjectSigningKey.Key == nil {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientProfileRequired, id, "request_object_signing_key", config.SecurityProfile))
	}

	if !config.TLS.CertificateChain.HasCertificates() {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientProfileRequired, id, "tls", config.SecurityProfile))
	}
}

func validateAuthenticationBackendIdentityProvidersClientFAPI2(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	if config.ResponseType != "code" {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientProfileValue, id, "response_type", "'code'", config.SecurityProfile, config.ResponseType))
	}

	if config.DPoPSigningKey.Key == nil && !config.TLS.CertificateChain.HasCertificates() {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientProfileBound, id, config.SecurityProfile))
	}

	if config.AllowMissingIssuerParameter && !utils.IsStringInSlice(config.ResponseMode, validExternalIdentitySignedResponseModes) {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientProfileIssuer, id, config.SecurityProfile, utils.StringJoinOr(validExternalIdentitySignedResponseModes)))
	}
}

func validateAuthenticationBackendIdentityProvidersClientProfileForbidden(id, profile string, options []externalIdentityOption, validator *schema.StructValidator) {
	for _, option := range options {
		if option.configured {
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientProfileForbidden, id, option.name, profile))
		}
	}
}

func oneOf(values []string) string {
	return "one of " + utils.StringJoinOr(values)
}

func validateAuthenticationBackendIdentityProvidersClientAuthSigningAlg(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	if config.TokenEndpointAuthMethod != oidc.ClientAuthMethodClientSecretJWT {
		if config.TokenEndpointAuthSigningAlg != "" {
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientAuthSigningAlgMethod, id, config.TokenEndpointAuthMethod))
		}

		return
	}

	if config.TokenEndpointAuthSigningAlg == "" {
		config.TokenEndpointAuthSigningAlg = oidc.SigningAlgHMACUsingSHA256
	}

	// RFC7518 Section 3.2: the key must be at least as long as the output of the hash.
	minimum := map[string]int{oidc.SigningAlgHMACUsingSHA256: 32, oidc.SigningAlgHMACUsingSHA384: 48, oidc.SigningAlgHMACUsingSHA512: 64}[config.TokenEndpointAuthSigningAlg]

	switch n := len(config.ClientSecret); {
	case minimum == 0:
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientAuthSigningAlg, id, utils.StringJoinOr(validExternalIdentitySecretAlgs), config.TokenEndpointAuthSigningAlg))
	case n != 0 && n < minimum:
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientSecretLength, id, minimum, config.TokenEndpointAuthSigningAlg, n))
	}
}

func validateAuthenticationBackendIdentityProvidersClientTLS(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	certificate, key := config.TLS.CertificateChain.HasCertificates(), config.TLS.PrivateKey != nil

	switch {
	case !certificate && !key:
		switch config.TokenEndpointAuthMethod {
		case oidc.ClientAuthMethodTLSClientAuth, oidc.ClientAuthMethodSelfSignedTLSClientAuth:
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientTLSRequired, id, config.TokenEndpointAuthMethod))
		}
	case !certificate:
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientTLSOption, id, "certificate_chain", "private_key"))
	case !key:
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientTLSOption, id, "private_key", "certificate_chain"))
	case !config.TLS.CertificateChain.EqualKey(config.TLS.PrivateKey):
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientTLSMismatch, id))
	}
}

func validateAuthenticationBackendIdentityProvidersClientRequestObjects(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	if config.RequestObjectSigningKey.Key != nil {
		validateAuthenticationBackendIdentityProvidersClientSigningKey(id, "request_object_signing_key", config, &config.RequestObjectSigningKey, validator)
	}
}

func validateAuthenticationBackendIdentityProvidersClientDPoP(id string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, validator *schema.StructValidator) {
	if config.DPoPSigningKey.Key == nil {
		return
	}

	key := &schema.AuthenticationBackendIdentityProvidersClientOAuth2SigningKey{Algorithm: config.DPoPSigningKey.Algorithm, Key: config.DPoPSigningKey.Key}

	validateAuthenticationBackendIdentityProvidersClientSigningKey(id, "dpop_signing_key", config, key, validator)

	config.DPoPSigningKey.Algorithm = key.Algorithm
}

func validateAuthenticationBackendIdentityProvidersClientSigningKey(id, name string, config *schema.AuthenticationBackendIdentityProvidersClientOAuth2, key *schema.AuthenticationBackendIdentityProvidersClientOAuth2SigningKey, validator *schema.StructValidator) {
	k, isRSA := key.Key.(*rsa.PrivateKey)

	// The usual default isn't an algorithm these profiles permit.
	if key.Algorithm == "" && isRSA && (config.SecurityProfile == oidc.SecurityProfileFAPI1Advanced || config.SecurityProfile == oidc.SecurityProfileFAPI2) {
		key.Algorithm = oidc.SigningAlgRSAPSSUsingSHA256
	}

	props, err := schemaJWKGetProperties(schema.JWK{Use: oidc.KeyUseSignature, Algorithm: key.Algorithm, Key: key.Key})
	if err != nil {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientSigningKeyInvalid, id, name, err))

		return
	}

	if key.Algorithm == "" {
		key.Algorithm = props.Algorithm
	}

	if !utils.IsStringInSlice(key.Algorithm, validExternalIdentityAlgs) {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientSigningKeyAlg, id, name, utils.StringJoinOr(validExternalIdentityAlgs), key.Algorithm))

		return
	}

	if err = jwkSigningAlgSupportsKey(key.Algorithm, key.Key); err != nil {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientSigningKeyInvalid, id, name, err))

		return
	}

	if isRSA && k.N.BitLen() < 2048 {
		validator.Push(fmt.Errorf(errFmtIdentityProvidersClientSigningKeyBits, id, name, k.N.BitLen()))

		return
	}

	if key.KeyID == "" {
		if key.KeyID, err = jwkCalculateKID(key.Key, props, key.Algorithm); err != nil {
			validator.Push(fmt.Errorf(errFmtIdentityProvidersClientSigningKeyInvalid, id, name, err))
		}
	}
}
