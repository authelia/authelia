// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"cmp"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/idna"

	"authelia.com/provider/jose"
	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/token/jwt"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/utils"
)

// ValidateIdentityProviders validates and updates the IdentityProviders configuration.
func ValidateIdentityProviders(ctx *ValidateCtx, config *schema.Configuration, validator *schema.StructValidator) {
	validateOIDC(ctx, config, validator)
}

func validateOIDC(ctx *ValidateCtx, config *schema.Configuration, validator *schema.StructValidator) {
	if config == nil || config.IdentityProviders.OIDC == nil {
		return
	}

	config.IdentityProviders.OIDC.Discovery.Scopes = append(config.IdentityProviders.OIDC.Discovery.Scopes, validOIDCClientScopes...)

	setOIDCDefaults(config)

	validateOIDCIssuer(config.IdentityProviders.OIDC, validator)
	validateOIDCAuthorizationPolicies(config, validator)
	validateOIDCLifespans(config, validator)
	validateOIDCDPoP(config, validator)
	validateOIDCMTLS(config, validator)
	validateOIDCBackChannelLogout(config, validator)
	validateOIDCClaims(config, validator)
	validateOIDCScopes(config, validator)

	sort.Sort(oidc.SortedSigningAlgs(config.IdentityProviders.OIDC.Discovery.ResponseObjectSigningAlgs))

	switch {
	case config.IdentityProviders.OIDC.MinimumParameterEntropy == -1:
		validator.PushWarning(errors.New(errFmtOIDCProviderInsecureDisabledParameterEntropy))
	case config.IdentityProviders.OIDC.MinimumParameterEntropy <= 0:
		config.IdentityProviders.OIDC.MinimumParameterEntropy = oauthelia2.MinParameterEntropy
	case config.IdentityProviders.OIDC.MinimumParameterEntropy < oauthelia2.MinParameterEntropy:
		validator.PushWarning(fmt.Errorf(errFmtOIDCProviderInsecureParameterEntropyUnsafe, oauthelia2.MinParameterEntropy, config.IdentityProviders.OIDC.MinimumParameterEntropy))
	}

	switch config.IdentityProviders.OIDC.EnforcePKCE {
	case "always", "never", "public_clients_only":
		break
	default:
		validator.Push(fmt.Errorf(errFmtOIDCProviderEnforcePKCEInvalidValue, config.IdentityProviders.OIDC.EnforcePKCE))
	}

	switch config.IdentityProviders.OIDC.AudienceStrategy {
	case oidc.StrategyExact, oidc.StrategyWildcard:
		break
	default:
		validator.Push(fmt.Errorf(errFmtOIDCProviderInvalidValue, attrOIDCAudienceStrategy, utils.StringJoinOr(oidc.AudienceStrategyNames), config.IdentityProviders.OIDC.AudienceStrategy))
	}

	switch config.IdentityProviders.OIDC.ResourceStrategy {
	case oidc.StrategyExact, oidc.StrategyPrefix, oidc.StrategyWildcard:
		break
	default:
		validator.Push(fmt.Errorf(errFmtOIDCProviderInvalidValue, attrOIDCResourceStrategy, utils.StringJoinOr(oidc.ResourceStrategyNames), config.IdentityProviders.OIDC.ResourceStrategy))
	}

	switch config.IdentityProviders.OIDC.SecurityProfile {
	case "", oidc.SecurityProfileNone, oidc.SecurityProfileFAPI1Baseline, oidc.SecurityProfileFAPI1Advanced, oidc.SecurityProfileFAPI2:
		break
	default:
		validator.Push(fmt.Errorf(errFmtOIDCProviderInvalidValue, attrOIDCSecurityProfile, utils.StringJoinOr(oidc.SecurityProfileNames), config.IdentityProviders.OIDC.SecurityProfile))
	}

	validateOIDCTokenExchange(config, validator)

	validateOIDCOptionsCORS(config.IdentityProviders.OIDC, validator)

	if len(config.IdentityProviders.OIDC.Clients) == 0 {
		validator.Push(errors.New(errFmtOIDCProviderNoClientsConfigured))
	} else {
		validateOIDCClients(ctx, config.IdentityProviders.OIDC, validator)
	}

	autheliaURLs := make([]*url.URL, 0, len(config.Session.Cookies))

	for _, cookie := range config.Session.Cookies {
		if cookie.AutheliaURL != nil {
			autheliaURLs = append(autheliaURLs, cookie.AutheliaURL)
		}
	}

	validateOIDCIDJAG(ctx, config.IdentityProviders.OIDC, validator, autheliaURLs)

	validateOIDCFrontChannelLogoutCSPTemplate(config, validator)
}

func validateOIDCIDJAG(_ *ValidateCtx, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, autheliaURLs []*url.URL) {
	idjag := &config.IdentityAssertionAuthorizationGrant

	switch {
	case idjag.Lifespan == durationZero:
		idjag.Lifespan = schema.DefaultOpenIDConnectConfiguration.IdentityAssertionAuthorizationGrant.Lifespan
	case idjag.Lifespan < durationZero:
		validator.Push(fmt.Errorf(errFmtOIDCIDJAGLifespanInvalid, idjag.Lifespan))
	case idjag.Lifespan > time.Hour:
		validator.PushWarning(fmt.Errorf(errFmtOIDCIDJAGLifespanLong, idjag.Lifespan))
	}

	if idjag.AccessTokenAllowance < durationZero {
		validator.Push(fmt.Errorf(errFmtOIDCIDJAGAccessTokenAllowanceInvalid, idjag.AccessTokenAllowance))
	}

	if idjag.SingleUse == nil {
		idjag.SingleUse = new(true)
	}

	validateOIDCIDJAGResourceAuthorizationServers(config, validator, autheliaURLs)
	validateOIDCIDJAGTrustedIssuers(config, validator, autheliaURLs)
}

func isOIDCIDJAGAutheliaIssuer(value string, autheliaURLs []*url.URL) bool {
	for _, u := range autheliaURLs {
		if strings.TrimRight(u.String(), "/") == strings.TrimRight(value, "/") {
			return true
		}
	}

	return false
}

func validateOIDCIDJAGResourceAuthorizationServers(config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, autheliaURLs []*url.URL) {
	servers := config.IdentityAssertionAuthorizationGrant.ResourceAuthorizationServers

	issuers := make(map[string]int, len(servers))

	for i := range servers {
		n := i + 1

		if servers[i].Issuer == nil || servers[i].Issuer.String() == "" {
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGRASIssuerMissing, n))

			continue
		}

		issuer := servers[i].Issuer.String()

		switch {
		case servers[i].Issuer.Scheme != schemeHTTPS || servers[i].Issuer.Host == "":
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGRASIssuerNotAbsoluteHTTPS, n, issuer))
		case isOIDCIDJAGAutheliaIssuer(issuer, autheliaURLs):
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGRASIssuerAutheliaIssuer, n, attrOIDCIssuer, issuer))
		}

		if _, ok := issuers[issuer]; ok {
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGRASIssuerDuplicate, n, issuer))

			continue
		}

		issuers[issuer] = i
	}

	aliases := map[string]int{}

	for i := range servers {
		n := i + 1

		for _, alias := range servers[i].Aliases {
			switch {
			case alias == "":
				validator.Push(fmt.Errorf(errFmtOIDCIDJAGRASAliasEmpty, n))

				continue
			case isOIDCIDJAGAutheliaIssuer(alias, autheliaURLs):
				validator.Push(fmt.Errorf(errFmtOIDCIDJAGRASIssuerAutheliaIssuer, n, attrOIDCAliases, alias))

				continue
			}

			if _, ok := issuers[alias]; ok {
				validator.Push(fmt.Errorf(errFmtOIDCIDJAGRASAliasDuplicate, n, alias))

				continue
			}

			if _, ok := aliases[alias]; ok {
				validator.Push(fmt.Errorf(errFmtOIDCIDJAGRASAliasDuplicate, n, alias))

				continue
			}

			aliases[alias] = i
		}

		validateOIDCIDJAGResourceAuthorizationServer(n, &servers[i], config, validator)
	}
}

func validateOIDCIDJAGTrustedIssuers(config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, autheliaURLs []*url.URL) {
	issuers := config.IdentityAssertionAuthorizationGrant.TrustedIssuers

	seen := make([]string, 0, len(issuers))
	listed := map[string]bool{}

	for i := range issuers {
		n := i + 1
		issuer := &issuers[i]

		if issuer.Issuer == nil || issuer.Issuer.String() == "" {
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerIssuerMissing, n))
		} else {
			value := issuer.Issuer.String()

			switch {
			case isOIDCIDJAGAutheliaIssuer(value, autheliaURLs):
				validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerIssuerAutheliaIssuer, n, value))
			case len(value) > oidcIDJAGTrustedIssuerMaxLength:
				validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerIssuerTooLong, n, oidcIDJAGTrustedIssuerMaxLength, len(value)))
			case utils.IsStringInSlice(value, seen):
				validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerIssuerDuplicate, n, value))
			}

			seen = append(seen, value)
		}

		validateOIDCIDJAGTrustedIssuerKeys(n, issuer, validator)
		validateOIDCIDJAGTrustedIssuerSigningAlgorithms(n, issuer, validator)
		validateOIDCIDJAGTrustedIssuerClients(n, issuer, config, validator)

		for _, resource := range issuer.Resources {
			if u, err := url.Parse(resource); err != nil || !u.IsAbs() {
				validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerResourceInvalid, n, resource))
			}
		}

		if issuer.UsernameClaim == "" {
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerUsernameClaimMissing, n))
		}

		if _, err := expression.NewAuthenticationMethodsReferencesMapping(issuer.AuthenticationMethodsReferences); err != nil {
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerAMRInvalid, n, err))
		}

		for _, id := range issuer.Clients {
			listed[id] = true
		}
	}

	validateOIDCClientsIDJAGGrantTypes(config, listed, validator)
}

func validateOIDCClientsIDJAGGrantTypes(config *schema.IdentityProvidersOpenIDConnect, listed map[string]bool, validator *schema.StructValidator) {
	for c := range config.Clients {
		client := &config.Clients[c]

		for _, grantType := range []string{oidc.GrantTypeJWTBearer, oidc.GrantTypeJWTDPoP} {
			if !utils.IsStringInSlice(grantType, client.GrantTypes) {
				continue
			}

			if !listed[client.ID] {
				validator.Push(fmt.Errorf(errFmtOIDCClientIDJAGGrantTypeNotTrusted, client.ID, grantType))
			}

			if grantType == oidc.GrantTypeJWTDPoP && !config.DPoP.Enabled {
				validator.Push(fmt.Errorf(errFmtOIDCClientIDJAGGrantTypeDPoPDisabled, client.ID))
			}
		}
	}
}

func validateOIDCIDJAGTrustedIssuerKeys(n int, issuer *schema.IdentityProvidersOpenIDConnectIDJAGTrustedIssuer, validator *schema.StructValidator) {
	switch {
	case issuer.JSONWebKeysURI != nil && len(issuer.JSONWebKeys) != 0:
		validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerKeysBoth, n))
	case issuer.JSONWebKeysURI != nil:
		if issuer.JSONWebKeysURI.Scheme != schemeHTTPS {
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerKeysURIScheme, n, issuer.JSONWebKeysURI.Scheme))
		}

		if issuer.JSONWebKeysURI.Host == "" {
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerKeysURIHost, n))
		}
	case len(issuer.JSONWebKeys) != 0:
		prefix := fmt.Sprintf(errFmtOIDCIDJAGTrustedIssuerOption, n) + "'jwks': "

		validateJWKSKeys(prefix, issuer.JSONWebKeys, []string{oidc.KeyUseSignature}, validOIDCIDJAGTrustedIssuerSigningAlgs, true, validator, nil)
	default:
		validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerKeysNeither, n))
	}
}

func validateOIDCIDJAGTrustedIssuerSigningAlgorithms(n int, issuer *schema.IdentityProvidersOpenIDConnectIDJAGTrustedIssuer, validator *schema.StructValidator) {
	if len(issuer.SigningAlgorithms) == 0 {
		issuer.SigningAlgorithms = []string{oidc.SigningAlgRSAUsingSHA256}

		return
	}

	for _, alg := range issuer.SigningAlgorithms {
		if !utils.IsStringInSlice(alg, validOIDCIDJAGTrustedIssuerSigningAlgs) {
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerSigningAlgsInvalid, n, utils.StringJoinOr(validOIDCIDJAGTrustedIssuerSigningAlgs), alg))
		}
	}
}

func validateOIDCIDJAGTrustedIssuerClients(n int, issuer *schema.IdentityProvidersOpenIDConnectIDJAGTrustedIssuer, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if len(issuer.Clients) == 0 {
		validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerClientsEmpty, n))

		return
	}

	for _, id := range issuer.Clients {
		var client *schema.IdentityProvidersOpenIDConnectClient

		for c := range config.Clients {
			if config.Clients[c].ID == id {
				client = &config.Clients[c]

				break
			}
		}

		switch {
		case client == nil:
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerClientsUnknown, n, id))
		case client.Public:
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerClientsPublic, n, id))
		case client.TokenEndpointAuthMethod == oidc.ClientAuthMethodNone:
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerClientsAuthMethodNone, n, id))
		case !utils.IsStringInSlice(oidc.GrantTypeJWTBearer, client.GrantTypes) && !utils.IsStringInSlice(oidc.GrantTypeJWTDPoP, client.GrantTypes):
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerClientsGrantType, n, id))
		case client.ConsentMode == oidc.ClientConsentModeExplicit.String():
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerClientsConsentMode, n, id, client.ConsentMode))
		case issuer.AuthenticationMethodsReferences == "" && !isOIDCAuthorizationPolicyOneFactorPermitted(config, client.AuthorizationPolicy):
			validator.PushWarning(fmt.Errorf(errFmtOIDCIDJAGTrustedIssuerClientsPolicyUnsatisfiable, n, id, client.AuthorizationPolicy))
		}
	}
}

func isOIDCAuthorizationPolicyOneFactorPermitted(config *schema.IdentityProvidersOpenIDConnect, name string) bool {
	switch name {
	case policyOneFactor:
		return true
	case policyTwoFactor:
		return false
	}

	policy, ok := config.AuthorizationPolicies[name]
	if !ok {
		return true
	}

	if policy.DefaultPolicy == policyOneFactor {
		return true
	}

	for _, rule := range policy.Rules {
		if rule.Policy == policyOneFactor && len(rule.Networks) == 0 {
			return true
		}
	}

	return false
}

func validateOIDCIDJAGResourceAuthorizationServer(n int, server *schema.IdentityProvidersOpenIDConnectIDJAGResourceAuthorizationServer, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if server.SigningAlgorithm == "" {
		server.SigningAlgorithm = oidc.SigningAlgRSAUsingSHA256
	}

	if server.SigningAlgorithm != oidc.SigningAlgRSAUsingSHA256 && !utils.IsStringInSlice(server.SigningAlgorithm, config.Discovery.ResponseObjectSigningAlgs) {
		validator.Push(fmt.Errorf(errFmtOIDCIDJAGRASSigningAlgInvalid, n, utils.StringJoinOr(config.Discovery.ResponseObjectSigningAlgs), server.SigningAlgorithm))
	}

	if server.MaxAge < durationZero {
		validator.Push(fmt.Errorf(errFmtOIDCIDJAGRASMaxAgeInvalid, n, server.MaxAge))
	}

	if server.SubjectClientID == "" {
		validator.Push(fmt.Errorf(errFmtOIDCIDJAGRASSubjectClientIDMissing, n))
	} else if !slices.ContainsFunc(config.Clients, func(client schema.IdentityProvidersOpenIDConnectClient) bool {
		return client.ID == server.SubjectClientID
	}) {
		validator.Push(fmt.Errorf(errFmtOIDCIDJAGRASSubjectClientIDUnknown, n, server.SubjectClientID))
	}

	if server.ClaimsPolicy != "" {
		if _, ok := config.ClaimsPolicies[server.ClaimsPolicy]; !ok {
			validator.Push(fmt.Errorf(errFmtOIDCIDJAGRASClaimsPolicyUnknown, n, server.ClaimsPolicy))
		}
	}
}

func validateOIDCClientIDJAG(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	client := &config.Clients[c]

	requested := utils.IsStringInSlice(oidc.TokenTypeIDJAG, client.RequestTokenTypesSupported)
	te := utils.IsStringInSlice(oidc.GrantTypeTokenExchange, client.GrantTypes)

	if len(client.IDJAGRelationships) != 0 {
		if !te {
			validator.Push(fmt.Errorf(errFmtOIDCClientIDJAGWithoutGrantType, client.ID, attrOIDCIDJAGRelationships))
		}

		if !requested {
			validator.Push(fmt.Errorf(errFmtOIDCClientIDJAGWithoutTokenType, client.ID, attrOIDCIDJAGRelationships))
		}
	}

	if requested && te {
		if len(client.IDJAGRelationships) == 0 {
			validator.Push(fmt.Errorf(errFmtOIDCClientIDJAGTokenTypeWithoutRelationships, client.ID, attrOIDCIDJAGRelationships))
		}

		if !utils.IsStringInSlice(oidc.TokenTypeIDToken, client.SubjectTokenTypesSupported) && !utils.IsStringInSlice(oidc.TokenTypeRefreshToken, client.SubjectTokenTypesSupported) {
			validator.Push(fmt.Errorf(errFmtOIDCClientIDJAGTokenTypeWithoutSubjectTokenType, client.ID))
		}
	}

	seen := make([]string, 0, len(client.IDJAGRelationships))

	for i := range client.IDJAGRelationships {
		validateOIDCClientIDJAGRelationship(c, i, config, validator, &seen)
	}
}

func validateOIDCClientIDJAGRelationship(c, i int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, seen *[]string) {
	client := &config.Clients[c]
	relationship := &client.IDJAGRelationships[i]
	n := i + 1

	if relationship.Issuer == nil || relationship.Issuer.String() == "" {
		validator.Push(fmt.Errorf(errFmtOIDCClientIDJAGRelationshipIssuerMissing, client.ID, attrOIDCIDJAGRelationships, n))
	} else {
		issuer := relationship.Issuer.String()

		switch {
		case utils.IsStringInSlice(issuer, *seen):
			validator.Push(fmt.Errorf(errFmtOIDCClientIDJAGRelationshipIssuerDuplicate, client.ID, attrOIDCIDJAGRelationships, n, issuer))
		case !slices.ContainsFunc(config.IdentityAssertionAuthorizationGrant.ResourceAuthorizationServers, func(server schema.IdentityProvidersOpenIDConnectIDJAGResourceAuthorizationServer) bool {
			return server.Issuer != nil && server.Issuer.String() == issuer
		}):
			validator.Push(fmt.Errorf(errFmtOIDCClientIDJAGRelationshipIssuerUnknown, client.ID, attrOIDCIDJAGRelationships, n, issuer))
		}

		*seen = append(*seen, issuer)
	}

	if relationship.ClientID == "" {
		validator.Push(fmt.Errorf(errFmtOIDCClientIDJAGRelationshipClientIDMissing, client.ID, attrOIDCIDJAGRelationships, n))
	}

	for _, resource := range relationship.Resources {
		if u, err := url.Parse(resource); err != nil || !u.IsAbs() || u.Fragment != "" || strings.Contains(resource, "#") {
			validator.Push(fmt.Errorf(errFmtOIDCClientIDJAGRelationshipResourceInvalid, client.ID, attrOIDCIDJAGRelationships, n, resource))
		}
	}
}

func validateOIDCFrontChannelLogoutCSPTemplate(config *schema.Configuration, validator *schema.StructValidator) {
	if config.Server.Headers.CSPTemplate == "" || strings.Contains(string(config.Server.Headers.CSPTemplate), placeholderCSPOIDCClientFrontChannelLogoutURIs) {
		return
	}

	for _, client := range config.IdentityProviders.OIDC.Clients {
		if client.FrontChannelLogoutURI != "" {
			validator.PushWarning(fmt.Errorf(errFmtOIDCFrontChannelLogoutCSPTemplateWarn, placeholderCSPOIDCClientFrontChannelLogoutURIs, placeholderCSPOIDCClientFrontChannelLogoutURIs))

			return
		}
	}
}

func validateOIDCAuthorizationPolicies(config *schema.Configuration, validator *schema.StructValidator) {
	config.IdentityProviders.OIDC.Discovery.AuthorizationPolicies = []string{policyOneFactor, policyTwoFactor}

	for name, policy := range config.IdentityProviders.OIDC.AuthorizationPolicies {
		add := true

		switch name {
		case "":
			validator.Push(errors.New(errFmtOIDCPolicyInvalidName))

			add = false
		case policyOneFactor, policyTwoFactor, policyDeny:
			validator.Push(fmt.Errorf(errFmtOIDCPolicyInvalidNameStandard, name, "name", utils.StringJoinAnd([]string{policyOneFactor, policyTwoFactor, policyDeny}), name))

			add = false
		}

		switch policy.DefaultPolicy {
		case "":
			policy.DefaultPolicy = schema.DefaultOpenIDConnectPolicyConfiguration.DefaultPolicy
		case policyOneFactor, policyTwoFactor, policyDeny:
			break
		default:
			validator.Push(fmt.Errorf(errFmtOIDCPolicyInvalidDefaultPolicy, name, utils.StringJoinAnd([]string{policyOneFactor, policyTwoFactor, policyDeny}), policy.DefaultPolicy))
		}

		if len(policy.Rules) == 0 {
			validator.Push(fmt.Errorf(errFmtOIDCPolicyMissingOption, name, "rules"))
		}

		for i := range policy.Rules {
			validateOIDCAuthorizationPoliciesRule(name, i, config, validator)
		}

		config.IdentityProviders.OIDC.AuthorizationPolicies[name] = policy

		if add {
			config.IdentityProviders.OIDC.Discovery.AuthorizationPolicies = append(config.IdentityProviders.OIDC.Discovery.AuthorizationPolicies, name)
		}
	}
}

func validateOIDCAuthorizationPoliciesRule(name string, i int, config *schema.Configuration, validator *schema.StructValidator) {
	switch config.IdentityProviders.OIDC.AuthorizationPolicies[name].Rules[i].Policy {
	case "":
		config.IdentityProviders.OIDC.AuthorizationPolicies[name].Rules[i].Policy = schema.DefaultOpenIDConnectPolicyConfiguration.DefaultPolicy
	case policyOneFactor, policyTwoFactor, policyDeny:
		break
	default:
		validator.Push(fmt.Errorf(errFmtOIDCPolicyRuleInvalidPolicy, name, i+1, utils.StringJoinAnd([]string{policyOneFactor, policyTwoFactor, policyDeny}), config.IdentityProviders.OIDC.AuthorizationPolicies[name].Rules[i].Policy))
	}

	if len(config.IdentityProviders.OIDC.AuthorizationPolicies[name].Rules[i].Subjects) == 0 && len(config.IdentityProviders.OIDC.AuthorizationPolicies[name].Rules[i].Networks) == 0 {
		validator.Push(fmt.Errorf(errFmtOIDCPolicyRuleMissingOption, name, i+1))

		return
	}

	for _, subjectRule := range config.IdentityProviders.OIDC.AuthorizationPolicies[name].Rules[i].Subjects {
		for _, subject := range subjectRule {
			if !IsSubjectValidBasic(subject) {
				validator.Push(fmt.Errorf(errFmtOIDCPolicyRuleInvalidSubject, name, i+1, subject))
			}
		}
	}
}

func validateOIDCLifespans(config *schema.Configuration, validator *schema.StructValidator) {
	setOIDCDefaultLifespansRefreshTokenMaximum(&config.IdentityProviders.OIDC.Lifespans)

	if config.IdentityProviders.OIDC.Lifespans.RefreshTokenGracePeriod < 0 || config.IdentityProviders.OIDC.Lifespans.RefreshTokenGracePeriod > oidcRefreshTokenGracePeriodMaximum {
		validator.Push(fmt.Errorf(errFmtOIDCProviderLifespansRefreshTokenGracePeriodRange, oidcRefreshTokenGracePeriodMaximum, config.IdentityProviders.OIDC.Lifespans.RefreshTokenGracePeriod))
	}

	if par := config.IdentityProviders.OIDC.Lifespans.PushedAuthorizationRequest; par != durationZero && (par < oidcPushedAuthorizationRequestLifespanMinimum || par >= oidcPushedAuthorizationRequestLifespanLimit) {
		validator.Push(fmt.Errorf(errFmtOIDCProviderLifespansPushedAuthorizationRequestRange, oidcPushedAuthorizationRequestLifespanMinimum, oidcPushedAuthorizationRequestLifespanLimit, par))
	}

	for name, lifespan := range config.IdentityProviders.OIDC.Lifespans.Custom {
		config.IdentityProviders.OIDC.Discovery.Lifespans = append(config.IdentityProviders.OIDC.Discovery.Lifespans, name)

		if lifespan.RefreshTokenGracePeriod > oidcRefreshTokenGracePeriodMaximum {
			validator.Push(fmt.Errorf(errFmtOIDCProviderLifespansCustomRefreshTokenGracePeriodMaximum, name, oidcRefreshTokenGracePeriodMaximum, lifespan.RefreshTokenGracePeriod))
		}
	}
}

// setOIDCDefaultLifespansRefreshTokenMaximum applies the default maximum when none is configured. A refresh token
// lifespan which was configured to be longer is not shortened by a default the administrator didn't configure, so in that
// case the lifespan is the maximum.
func setOIDCDefaultLifespansRefreshTokenMaximum(lifespans *schema.IdentityProvidersOpenIDConnectLifespans) {
	if lifespans.RefreshTokenMaximum != durationZero {
		return
	}

	lifespans.RefreshTokenMaximum = max(schema.DefaultOpenIDConnectConfiguration.Lifespans.RefreshTokenMaximum, lifespans.RefreshToken)

	for name, lifespan := range lifespans.Custom {
		if lifespan.RefreshTokenMaximum != durationZero {
			continue
		}

		longest := max(
			lifespan.RefreshToken,
			lifespan.Grants.AuthorizeCode.RefreshToken,
			lifespan.Grants.DeviceCode.RefreshToken,
			lifespan.Grants.Implicit.RefreshToken,
			lifespan.Grants.ClientCredentials.RefreshToken,
			lifespan.Grants.RefreshToken.RefreshToken,
			lifespan.Grants.JWTBearer.RefreshToken,
			lifespan.Grants.TokenExchange.RefreshToken,
		)

		if longest > lifespans.RefreshTokenMaximum {
			lifespan.RefreshTokenMaximum = longest

			lifespans.Custom[name] = lifespan
		}
	}
}

func validateOIDCBackChannelLogout(config *schema.Configuration, validator *schema.StructValidator) {
	logout := &config.IdentityProviders.OIDC.BackChannelLogout

	switch {
	case logout.Lifespan == durationZero:
		logout.Lifespan = schema.DefaultOpenIDConnectConfiguration.BackChannelLogout.Lifespan
	case logout.Lifespan < time.Second:
		validator.Push(fmt.Errorf(errFmtOIDCProviderBackChannelLogoutLifespanShort, logout.Lifespan))
	case logout.Lifespan > maximumOIDCBackChannelLogoutLifespan:
		validator.PushWarning(fmt.Errorf(errFmtOIDCProviderBackChannelLogoutLifespanLong, logout.Lifespan))
	}

	switch {
	case logout.Concurrency == 0:
		logout.Concurrency = schema.DefaultOpenIDConnectConfiguration.BackChannelLogout.Concurrency
	case logout.Concurrency < 0:
		validator.Push(fmt.Errorf(errFmtOIDCProviderBackChannelLogoutConcurrency, logout.Concurrency))
	}
}

func validateOIDCDPoP(config *schema.Configuration, validator *schema.StructValidator) {
	dpop := config.IdentityProviders.OIDC.DPoP

	if dpop.NonceLifespan < durationZero {
		validator.Push(fmt.Errorf(errFmtOIDCProviderDPoPDurationNotPositive, "nonce_lifespan", dpop.NonceLifespan))
	}

	if dpop.ProofLifespan < durationZero {
		validator.Push(fmt.Errorf(errFmtOIDCProviderDPoPDurationNotPositive, "proof_lifespan", dpop.ProofLifespan))
	}

	if dpop.ClockSkew < durationZero {
		validator.Push(fmt.Errorf(errFmtOIDCProviderDPoPDurationNotPositive, "clock_skew", dpop.ClockSkew))
	}

	validateOIDCDPoPDurationsExcessive(dpop, validator)
	validateOIDCDPoPAllowedAlgorithms(config, validator)

	if dpop.Enabled {
		return
	}

	if dpop.Enforced {
		validator.Push(fmt.Errorf(errFmtOIDCProviderDPoPOptionRequiresEnabled, "enforced"))
	}

	if dpop.NonceEnforced {
		validator.Push(fmt.Errorf(errFmtOIDCProviderDPoPOptionRequiresEnabled, "nonce_enforced"))
	}

	if dpop.NonceStateless {
		validator.Push(fmt.Errorf(errFmtOIDCProviderDPoPOptionRequiresEnabled, "nonce_stateless"))
	}

	if dpop.KeyBinding {
		validator.Push(fmt.Errorf(errFmtOIDCProviderDPoPOptionRequiresEnabled, "key_binding"))
	}

	if dpop.StrictRefreshTokenBinding {
		validator.Push(fmt.Errorf(errFmtOIDCProviderDPoPOptionRequiresEnabled, "strict_refresh_token_binding"))
	}
}

func validateOIDCDPoPDurationsExcessive(dpop schema.IdentityProvidersOpenIDConnectDPoP, validator *schema.StructValidator) {
	if dpop.ProofLifespan > maximumOIDCDPoPProofLifespan {
		validator.PushWarning(fmt.Errorf(errFmtOIDCProviderDPoPDurationExcessive, "proof_lifespan", dpop.ProofLifespan, maximumOIDCDPoPProofLifespan))
	}

	if dpop.ClockSkew > maximumOIDCDPoPClockSkew {
		validator.PushWarning(fmt.Errorf(errFmtOIDCProviderDPoPDurationExcessive, "clock_skew", dpop.ClockSkew, maximumOIDCDPoPClockSkew))
	}

	if dpop.NonceLifespan > maximumOIDCDPoPNonceLifespan {
		validator.PushWarning(fmt.Errorf(errFmtOIDCProviderDPoPDurationExcessive, "nonce_lifespan", dpop.NonceLifespan, maximumOIDCDPoPNonceLifespan))
	}
}

func validateOIDCDPoPAllowedAlgorithms(config *schema.Configuration, validator *schema.StructValidator) {
	if len(config.IdentityProviders.OIDC.DPoP.AllowedAlgorithms) == 0 {
		config.IdentityProviders.OIDC.DPoP.AllowedAlgorithms = oidc.DPoPSigningAlgValuesSupported()

		return
	}

	for _, alg := range config.IdentityProviders.OIDC.DPoP.AllowedAlgorithms {
		if !utils.IsStringInSlice(alg, validOIDCIssuerJWKSigningAlgs) {
			validator.Push(fmt.Errorf(errFmtOIDCProviderDPoPAllowedAlgorithmsInvalid, utils.StringJoinOr(validOIDCIssuerJWKSigningAlgs), alg))
		}
	}
}

//nolint:gocyclo
func validateOIDCClaims(config *schema.Configuration, validator *schema.StructValidator) {
	for name, policy := range config.IdentityProviders.OIDC.ClaimsPolicies {
		var claims []string

		seen := make(map[string]string, len(policy.CustomClaims))

		for key, properties := range policy.CustomClaims {
			if properties.Name == "" {
				properties.Name = key
				policy.CustomClaims[key] = properties
			}

			if properties.Attribute == "" {
				properties.Attribute = key
				policy.CustomClaims[key] = properties
			}

			if utils.IsStringInSlice(properties.Name, validOIDCReservedClaims) {
				validator.Push(fmt.Errorf("identity_providers: oidc: claims_policies: %s: custom_claims: claim with name '%s' can't be used in a claims policy as it's a standard claim", name, properties.Name))
			}

			if !utils.IsStringInSlice(properties.Name, claims) {
				claims = append(claims, properties.Name)
			}

			if !utils.IsStringInSlice(properties.Name, config.IdentityProviders.OIDC.Discovery.Claims) {
				config.IdentityProviders.OIDC.Discovery.Claims = append(config.IdentityProviders.OIDC.Discovery.Claims, properties.Name)
			}

			if k, ok := seen[properties.Name]; ok {
				validator.Push(fmt.Errorf("identity_providers: oidc: claims_policies: %s: custom_claims: claim with name '%s' is mapped in both '%s' and the '%s' claim configurations", name, properties.Name, key, k))
			} else {
				seen[properties.Name] = key
			}

			if !isUserAttributeValid(properties.Attribute, config) {
				validator.Push(fmt.Errorf("identity_providers: oidc: claims_policies: %s: claim with name '%s' has an attribute name '%s' which is not a known attribute", name, properties.Name, properties.Attribute))
			}
		}

		for _, claim := range policy.IDToken {
			if utils.IsStringInSlice(claim, validOIDCReservedIDTokenClaims) {
				validator.Push(fmt.Errorf("identity_providers: oidc: claims_policies: %s: id_token: claim with name '%s' can't be used in a claims policy as it's a standard claim", name, claim))
			} else if !utils.IsStringInSlice(claim, claims) && !utils.IsStringInSlice(claim, validOIDCClientClaims) {
				validator.Push(fmt.Errorf("identity_providers: oidc: claims_policies: %s: id_token: claim with name '%s' is not known", name, claim))
			}
		}

		switch policy.IDTokenAudienceMode {
		case "":
			policy.IDTokenAudienceMode = oidc.IDTokenAudienceModeSpecification
		case oidc.IDTokenAudienceModeSpecification, oidc.IDTokenAudienceModeExperimentalMerged:
			break
		default:
			validator.Push(fmt.Errorf("identity_providers: oidc: claims_policies: %s: option 'id_token_audience_mode' must be one of %s but it's configured as '%s'", name, utils.StringJoinOr([]string{oidc.IDTokenAudienceModeSpecification, oidc.IDTokenAudienceModeExperimentalMerged}), policy.IDTokenAudienceMode))
		}

		for _, claim := range policy.AccessToken {
			if utils.IsStringInSlice(claim, validOIDCReservedClaims) {
				validator.Push(fmt.Errorf("identity_providers: oidc: claims_policies: %s: access_token: claim with name '%s' can't be used in a claims policy as it's a standard claim", name, claim))
			} else if !utils.IsStringInSlice(claim, claims) && !utils.IsStringInSlice(claim, validOIDCClientClaims) {
				validator.Push(fmt.Errorf("identity_providers: oidc: claims_policies: %s: access_token: claim with name '%s' is not known", name, claim))
			}
		}

		config.IdentityProviders.OIDC.ClaimsPolicies[name] = policy
	}
}

func validateOIDCScopes(config *schema.Configuration, validator *schema.StructValidator) {
	for scope, properties := range config.IdentityProviders.OIDC.Scopes {
		if !utils.IsStringInSlice(scope, validOIDCReservedCustomizableScopes) {
			if utils.IsStringInSlice(scope, validOIDCClientScopes) {
				validator.Push(fmt.Errorf("identity_providers: oidc: scopes: scope with name '%s' can't be used as a custom scope because it's a standard scope", scope))
			} else if strings.HasPrefix(scope, "authelia.") {
				validator.Push(fmt.Errorf("identity_providers: oidc: scopes: scope with name '%s' can't be used as a custom scope because all scopes prefixed with 'authelia.' are reserved", scope))
			}
		}

		if !utils.IsStringInSlice(scope, config.IdentityProviders.OIDC.Discovery.Scopes) {
			config.IdentityProviders.OIDC.Discovery.Scopes = append(config.IdentityProviders.OIDC.Discovery.Scopes, scope)
		}

		for _, claim := range properties.Claims {
			if utils.IsStringInSlice(claim, validOIDCReservedClaims) {
				validator.Push(fmt.Errorf("identity_providers: oidc: scopes: %s: claim with name '%s' can't be used in a custom scope as it's a standard claim", scope, claim))
			} else if !utils.IsStringInSlice(claim, config.IdentityProviders.OIDC.Discovery.Claims) && !utils.IsStringInSlice(claim, validOIDCClientClaims) {
				validator.Push(fmt.Errorf("identity_providers: oidc: scopes: %s: claim with name '%s' is not a known claim", scope, claim))
			}
		}
	}
}

//nolint:gocyclo
func isUserAttributeValid(name string, config *schema.Configuration) (valid bool) {
	if _, ok := config.Definitions.UserAttributes[name]; ok {
		return true
	}

	if config.AuthenticationBackend.LDAP != nil {
		switch name {
		case attributeUserUsername, attributeUserDisplayName, attributeUserGroups, attributeUserEmail, attributeUserEmails:
			return true
		case attributeUserGivenName:
			return config.AuthenticationBackend.LDAP.Attributes.GivenName != ""
		case attributeUserMiddleName:
			return config.AuthenticationBackend.LDAP.Attributes.MiddleName != ""
		case attributeUserFamilyName:
			return config.AuthenticationBackend.LDAP.Attributes.FamilyName != ""
		case attributeUserNickname:
			return config.AuthenticationBackend.LDAP.Attributes.Nickname != ""
		case attributeUserProfile:
			return config.AuthenticationBackend.LDAP.Attributes.Profile != ""
		case attributeUserPicture:
			return config.AuthenticationBackend.LDAP.Attributes.Picture != ""
		case attributeUserWebsite:
			return config.AuthenticationBackend.LDAP.Attributes.Website != ""
		case attributeUserGender:
			return config.AuthenticationBackend.LDAP.Attributes.Gender != ""
		case attributeUserBirthdate:
			return config.AuthenticationBackend.LDAP.Attributes.Birthdate != ""
		case attributeUserZoneInfo:
			return config.AuthenticationBackend.LDAP.Attributes.ZoneInfo != ""
		case attributeUserLocale:
			return config.AuthenticationBackend.LDAP.Attributes.Locale != ""
		case attributeUserPhoneNumber:
			return config.AuthenticationBackend.LDAP.Attributes.PhoneNumber != ""
		case attributeUserPhoneExtension:
			return config.AuthenticationBackend.LDAP.Attributes.PhoneExtension != ""
		case attributeUserStreetAddress:
			return config.AuthenticationBackend.LDAP.Attributes.StreetAddress != ""
		case attributeUserLocality:
			return config.AuthenticationBackend.LDAP.Attributes.Locality != ""
		case attributeUserRegion:
			return config.AuthenticationBackend.LDAP.Attributes.Region != ""
		case attributeUserPostalCode:
			return config.AuthenticationBackend.LDAP.Attributes.PostalCode != ""
		case attributeUserCountry:
			return config.AuthenticationBackend.LDAP.Attributes.Country != ""
		default:
			if config.AuthenticationBackend.LDAP.Attributes.Extra == nil {
				return false
			}

			for key, attr := range config.AuthenticationBackend.LDAP.Attributes.Extra {
				if attr.Name != "" {
					if attr.Name == name {
						return true
					}
				} else if key == name {
					return true
				}
			}

			return false
		}
	}

	if utils.IsStringInSlice(name, validUserAttributes) {
		return true
	}

	if config.AuthenticationBackend.File == nil {
		return false
	}

	if _, ok := config.AuthenticationBackend.File.ExtraAttributes[name]; ok {
		return true
	}

	return false
}

func validateOIDCIssuer(config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	switch {
	case len(config.JSONWebKeys) != 0 && (config.IssuerPrivateKey != nil || config.IssuerCertificateChain.HasCertificates()):
		validator.Push(fmt.Errorf("identity_providers: oidc: option `jwks` must not be configured at the same time as 'issuer_private_key' or 'issuer_certificate_chain'"))
	case config.IssuerPrivateKey != nil:
		validateOIDCIssuerPrivateKey(config)

		fallthrough
	case len(config.JSONWebKeys) != 0:
		validateOIDCIssuerJSONWebKeys(config, validator)
		validateOIDDIssuerSigningAlgsDiscovery(config, validator)
	default:
		validator.Push(errors.New(errFmtOIDCProviderNoPrivateKey))
	}
}

func validateOIDDIssuerSigningAlgsDiscovery(config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	alg := config.DiscoverySignedResponseAlg

	config.DiscoverySignedResponseAlg, config.DiscoverySignedResponseKeyID = validateOIDCAlgKIDDefault(config, config.DiscoverySignedResponseAlg, config.DiscoverySignedResponseKeyID, schema.DefaultOpenIDConnectConfiguration.DiscoverySignedResponseAlg)

	switch config.DiscoverySignedResponseKeyID {
	case "":
		switch config.DiscoverySignedResponseAlg {
		case "", oidc.SigningAlgNone, oidc.SigningAlgRSAUsingSHA256:
			break
		default:
			if !utils.IsStringInSlice(config.DiscoverySignedResponseAlg, config.Discovery.ResponseObjectSigningAlgs) {
				validator.Push(fmt.Errorf(errFmtOIDCProviderInvalidValue, attrOIDCDiscoSigAlg, utils.StringJoinOr(append(config.Discovery.ResponseObjectSigningAlgs, oidc.SigningAlgNone)), config.DiscoverySignedResponseAlg))
			}
		}
	default:
		if !utils.IsStringInSlice(config.DiscoverySignedResponseKeyID, config.Discovery.ResponseObjectSigningKeyIDs) {
			validator.Push(fmt.Errorf(errFmtOIDCProviderInvalidValue, attrOIDCDiscoSigKID, utils.StringJoinOr(config.Discovery.ResponseObjectSigningKeyIDs), config.DiscoverySignedResponseKeyID))
		} else if config.DiscoverySignedResponseAlg = getResponseObjectAlgFromKID(config, config.DiscoverySignedResponseKeyID, config.DiscoverySignedResponseAlg); alg != "" && alg != config.DiscoverySignedResponseAlg {
			validator.Push(fmt.Errorf(errFmtOIDCProviderSigAlgKeyIDMismatch, attrOIDCDiscoSigAlg, config.DiscoverySignedResponseAlg, attrOIDCDiscoSigKID, config.DiscoverySignedResponseKeyID, alg))
		}
	}

	if config.DiscoverySignedResponseAlg == oidc.SigningAlgEdDSA {
		validator.PushWarning(fmt.Errorf(errFmtOIDCProviderSigAlgDeprecated, attrOIDCDiscoSigAlg, oidc.SigningAlgEdDSA, oidc.SigningAlgEd25519))
	}
}

func validateOIDCIssuerPrivateKey(config *schema.IdentityProvidersOpenIDConnect) {
	config.JSONWebKeys = append([]schema.JWK{{
		Algorithm:        oidc.SigningAlgRSAUsingSHA256,
		Use:              oidc.KeyUseSignature,
		Key:              config.IssuerPrivateKey,
		CertificateChain: config.IssuerCertificateChain,
	}}, config.JSONWebKeys...)
}

//nolint:gocyclo
func validateOIDCIssuerJSONWebKeys(config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	var (
		props *JWKProperties
		err   error
	)

	config.Discovery.ResponseObjectSigningKeyIDs = []string{}
	config.Discovery.ResponseObjectEncryptionKeyIDs = []string{}
	config.Discovery.DefaultSigKeyIDs = map[string]string{}
	config.Discovery.DefaultEncKeyIDs = map[string]string{}

	for i := 0; i < len(config.JSONWebKeys); i++ {
		if config.JSONWebKeys[i].Key == nil {
			if len(config.JSONWebKeys[i].KeyID) != 0 {
				validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysWithKeyID, i+1, config.JSONWebKeys[i].KeyID))
			} else {
				validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysMissing, i+1))
			}

			continue
		}

		if key, ok := config.JSONWebKeys[i].Key.(*rsa.PrivateKey); ok && key.N == nil {
			validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysInvalid, i+1))

			continue
		}

		if props, err = schemaJWKGetProperties(config.JSONWebKeys[i]); err != nil {
			validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysProperties, i+1, config.JSONWebKeys[i].KeyID, err))

			continue
		}

		switch n := len(config.JSONWebKeys[i].KeyID); {
		case n == 0:
			if config.JSONWebKeys[i].KeyID, err = jwkCalculateKID(config.JSONWebKeys[i].Key, props, config.JSONWebKeys[i].Algorithm); err != nil {
				validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysCalcThumbprint, i+1, err))

				continue
			}
		case n > 100:
			validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysKeyIDLength, i+1, config.JSONWebKeys[i].KeyID))
		}

		switch config.JSONWebKeys[i].Use {
		case oidc.KeyUseEncryption:
			if config.JSONWebKeys[i].KeyID != "" && utils.IsStringInSlice(config.JSONWebKeys[i].KeyID, config.Discovery.ResponseObjectEncryptionKeyIDs) {
				validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysAttributeNotUnique, i+1, config.JSONWebKeys[i].KeyID, attrOIDCKeyID))
			}

			config.Discovery.ResponseObjectEncryptionKeyIDs = append(config.Discovery.ResponseObjectEncryptionKeyIDs, config.JSONWebKeys[i].KeyID)
		default:
			if config.JSONWebKeys[i].KeyID != "" && utils.IsStringInSlice(config.JSONWebKeys[i].KeyID, config.Discovery.ResponseObjectSigningKeyIDs) {
				validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysAttributeNotUnique, i+1, config.JSONWebKeys[i].KeyID, attrOIDCKeyID))
			}

			config.Discovery.ResponseObjectSigningKeyIDs = append(config.Discovery.ResponseObjectSigningKeyIDs, config.JSONWebKeys[i].KeyID)
		}

		if !reOpenIDConnectKID.MatchString(config.JSONWebKeys[i].KeyID) {
			validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysKeyIDNotValid, i+1, config.JSONWebKeys[i].KeyID))
		}

		validateOIDCIssuerPrivateKeysUseAlg(i, props, config, validator)
		validateOIDCIssuerPrivateKeyPair(i, config, validator)
	}

	if len(config.Discovery.ResponseObjectSigningAlgs) != 0 && !utils.IsStringInSlice(oidc.SigningAlgRSAUsingSHA256, config.Discovery.ResponseObjectSigningAlgs) {
		validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysNoRS256, oidc.SigningAlgRSAUsingSHA256, utils.StringJoinAnd(config.Discovery.ResponseObjectSigningAlgs)))
	}
}

func validateOIDCIssuerPrivateKeysUseAlg(i int, props *JWKProperties, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if config.JSONWebKeys[i].Use == "" {
		config.JSONWebKeys[i].Use = props.Use
	}

	switch config.JSONWebKeys[i].Use {
	case oidc.KeyUseSignature:
		validateOIDCIssuerPrivateKeysSigAlg(i, props, config, validator)
	case oidc.KeyUseEncryption:
		validateOIDCIssuerPrivateKeysEncAlg(i, props, config, validator)
	default:
		validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysInvalidOptionOneOf, i+1, config.JSONWebKeys[i].KeyID, attrOIDCKeyUse, utils.StringJoinOr([]string{oidc.KeyUseSignature, oidc.KeyUseEncryption}), config.JSONWebKeys[i].Use))
	}
}

func validateOIDCIssuerPrivateKeysSigAlg(i int, props *JWKProperties, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	switch {
	case config.JSONWebKeys[i].Algorithm == "":
		config.JSONWebKeys[i].Algorithm = props.Algorithm

		fallthrough
	case utils.IsStringInSlice(config.JSONWebKeys[i].Algorithm, validOIDCIssuerJWKSigningAlgs):
		if config.JSONWebKeys[i].KeyID != "" && config.JSONWebKeys[i].Algorithm != "" {
			if _, ok := config.Discovery.DefaultSigKeyIDs[config.JSONWebKeys[i].Algorithm]; !ok {
				config.Discovery.DefaultSigKeyIDs[config.JSONWebKeys[i].Algorithm] = config.JSONWebKeys[i].KeyID
			}
		}
	default:
		validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysInvalidOptionOneOf, i+1, config.JSONWebKeys[i].KeyID, attrOIDCAlgorithm, utils.StringJoinOr(validOIDCIssuerJWKSigningAlgs), config.JSONWebKeys[i].Algorithm))
	}

	if config.JSONWebKeys[i].Algorithm != "" {
		config.Discovery.ResponseObjectSigningAlgs = appendOIDCSigningAlg(config.Discovery.ResponseObjectSigningAlgs, config.JSONWebKeys[i].Algorithm)

		if config.JSONWebKeys[i].Algorithm == oidc.SigningAlgEdDSA {
			validator.PushWarning(fmt.Errorf(errFmtOIDCProviderPrivateKeysSigAlgDeprecated, i+1, config.JSONWebKeys[i].KeyID, oidc.SigningAlgEdDSA, oidc.SigningAlgEd25519))
		}
	}
}

func validateOIDCIssuerPrivateKeysEncAlg(i int, props *JWKProperties, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	switch {
	case config.JSONWebKeys[i].Algorithm == "":
		config.JSONWebKeys[i].Algorithm = props.Algorithm

		fallthrough
	case utils.IsStringInSlice(config.JSONWebKeys[i].Algorithm, validOIDCJWKEncryptionAlgs):
		if config.JSONWebKeys[i].KeyID != "" && config.JSONWebKeys[i].Algorithm != "" {
			if _, ok := config.Discovery.DefaultEncKeyIDs[config.JSONWebKeys[i].Algorithm]; !ok {
				config.Discovery.DefaultEncKeyIDs[config.JSONWebKeys[i].Algorithm] = config.JSONWebKeys[i].KeyID
			}
		}
	default:
		validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysInvalidOptionOneOf, i+1, config.JSONWebKeys[i].KeyID, attrOIDCAlgorithm, utils.StringJoinOr(validOIDCJWKEncryptionAlgs), config.JSONWebKeys[i].Algorithm))
	}

	if config.JSONWebKeys[i].Algorithm == oidc.EncryptionAlgRSA15 && !config.EnableRSA15KeyManagement {
		validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysRSA15NotEnabled, i+1, config.JSONWebKeys[i].KeyID, config.JSONWebKeys[i].Algorithm))
	}

	if config.JSONWebKeys[i].Algorithm != "" {
		if !utils.IsStringInSlice(config.JSONWebKeys[i].Algorithm, config.Discovery.ResponseObjectEncryptionAlgs) {
			config.Discovery.ResponseObjectEncryptionAlgs = append(config.Discovery.ResponseObjectEncryptionAlgs, config.JSONWebKeys[i].Algorithm)
		}
	}
}

func validateOIDCIssuerPrivateKeyPair(i int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	var (
		checkEqualKey bool
		err           error
	)

	switch key := config.JSONWebKeys[i].Key.(type) {
	case *rsa.PrivateKey:
		checkEqualKey = true

		if key.Size() < 256 {
			checkEqualKey = false

			validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysRSAKeyLessThan2048Bits, i+1, config.JSONWebKeys[i].KeyID, key.Size()*8))
		}
	case *ecdsa.PrivateKey:
		checkEqualKey = true
	case ed25519.PrivateKey:
		checkEqualKey = true
	default:
		if utils.IsMLDSAPrivateKey(key) {
			checkEqualKey = true

			break
		}

		validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysKeyNotSupported, i+1, config.JSONWebKeys[i].KeyID, key))
	}

	if checkEqualKey {
		if err = jwkValidateJOSE(config.JSONWebKeys[i]); err != nil {
			validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysNotUsable, i+1, config.JSONWebKeys[i].KeyID, err))
		}
	}

	if config.JSONWebKeys[i].CertificateChain.HasCertificates() {
		if checkEqualKey && !config.JSONWebKeys[i].CertificateChain.EqualKey(config.JSONWebKeys[i].Key) {
			validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysKeyCertificateMismatch, i+1, config.JSONWebKeys[i].KeyID))
		}

		if err = config.JSONWebKeys[i].CertificateChain.Validate(); err != nil {
			validator.Push(fmt.Errorf(errFmtOIDCProviderPrivateKeysCertificateChainInvalid, i+1, config.JSONWebKeys[i].KeyID, err))
		}
	}
}

func setOIDCDefaults(config *schema.Configuration) {
	if config.IdentityProviders.OIDC.Lifespans.AccessToken == durationZero {
		config.IdentityProviders.OIDC.Lifespans.AccessToken = schema.DefaultOpenIDConnectConfiguration.Lifespans.AccessToken
	}

	if config.IdentityProviders.OIDC.Lifespans.RefreshToken == durationZero {
		config.IdentityProviders.OIDC.Lifespans.RefreshToken = schema.DefaultOpenIDConnectConfiguration.Lifespans.RefreshToken
	}

	if config.IdentityProviders.OIDC.Lifespans.IDToken == durationZero {
		config.IdentityProviders.OIDC.Lifespans.IDToken = schema.DefaultOpenIDConnectConfiguration.Lifespans.IDToken
	}

	if config.IdentityProviders.OIDC.Lifespans.AuthorizeCode == durationZero {
		config.IdentityProviders.OIDC.Lifespans.AuthorizeCode = schema.DefaultOpenIDConnectConfiguration.Lifespans.AuthorizeCode
	}

	if config.IdentityProviders.OIDC.Lifespans.PushedAuthorizationRequest == durationZero {
		config.IdentityProviders.OIDC.Lifespans.PushedAuthorizationRequest = schema.DefaultOpenIDConnectConfiguration.Lifespans.PushedAuthorizationRequest
	}

	if config.IdentityProviders.OIDC.Lifespans.DeviceCode == durationZero {
		config.IdentityProviders.OIDC.Lifespans.DeviceCode = schema.DefaultOpenIDConnectConfiguration.Lifespans.DeviceCode
	}

	if config.IdentityProviders.OIDC.EnforcePKCE == "" {
		config.IdentityProviders.OIDC.EnforcePKCE = schema.DefaultOpenIDConnectConfiguration.EnforcePKCE
	}

	if config.IdentityProviders.OIDC.AudienceStrategy == "" {
		config.IdentityProviders.OIDC.AudienceStrategy = schema.DefaultOpenIDConnectConfiguration.AudienceStrategy
	}

	if config.IdentityProviders.OIDC.ResourceStrategy == "" {
		config.IdentityProviders.OIDC.ResourceStrategy = schema.DefaultOpenIDConnectConfiguration.ResourceStrategy
	}

	if config.IdentityProviders.OIDC.DPoP.NonceLifespan == durationZero {
		config.IdentityProviders.OIDC.DPoP.NonceLifespan = schema.DefaultOpenIDConnectConfiguration.DPoP.NonceLifespan
	}

	if config.IdentityProviders.OIDC.DPoP.ProofLifespan == durationZero {
		config.IdentityProviders.OIDC.DPoP.ProofLifespan = schema.DefaultOpenIDConnectConfiguration.DPoP.ProofLifespan
	}

	if config.IdentityProviders.OIDC.DPoP.ClockSkew == durationZero {
		config.IdentityProviders.OIDC.DPoP.ClockSkew = schema.DefaultOpenIDConnectConfiguration.DPoP.ClockSkew
	}

	if config.IdentityProviders.OIDC.TokenExchange.MaxActorChainDepth == 0 {
		config.IdentityProviders.OIDC.TokenExchange.MaxActorChainDepth = schema.DefaultOpenIDConnectConfiguration.TokenExchange.MaxActorChainDepth
	}

	setOIDCTokenExchangeDefaults(config)
}

func setOIDCTokenExchangeDefaults(config *schema.Configuration) {
	if len(config.IdentityProviders.OIDC.TokenExchange.TokenTypes) == 0 {
		config.IdentityProviders.OIDC.TokenExchange.TokenTypes = slices.Clone(schema.DefaultOpenIDConnectConfiguration.TokenExchange.TokenTypes)
	}

	if config.IdentityProviders.OIDC.TokenExchange.DefaultRequestedTokenType == "" {
		config.IdentityProviders.OIDC.TokenExchange.DefaultRequestedTokenType = schema.DefaultOpenIDConnectConfiguration.TokenExchange.DefaultRequestedTokenType
	}

	if config.IdentityProviders.OIDC.TokenExchange.TransactionTokens.Lifespan == durationZero {
		config.IdentityProviders.OIDC.TokenExchange.TransactionTokens.Lifespan = schema.DefaultOpenIDConnectConfiguration.TokenExchange.TransactionTokens.Lifespan
	}

	if config.IdentityProviders.OIDC.TokenExchange.TransactionTokens.SigningAlgorithm == "" {
		config.IdentityProviders.OIDC.TokenExchange.TransactionTokens.SigningAlgorithm = schema.DefaultOpenIDConnectConfiguration.TokenExchange.TransactionTokens.SigningAlgorithm
	}

	if config.IdentityProviders.OIDC.TokenExchange.TransactionTokens.Replacement.MaxChainLength == 0 {
		config.IdentityProviders.OIDC.TokenExchange.TransactionTokens.Replacement.MaxChainLength = schema.DefaultOpenIDConnectConfiguration.TokenExchange.TransactionTokens.Replacement.MaxChainLength
	}
}

func validateOIDCTokenExchange(config *schema.Configuration, validator *schema.StructValidator) {
	te := &config.IdentityProviders.OIDC.TokenExchange

	if te.MaxActorChainDepth < 1 {
		validator.Push(fmt.Errorf(errFmtOIDCProviderTokenExchangeMaxActorChainDepth, te.MaxActorChainDepth))
	}

	invalid, duplicates := validateList(te.TokenTypes, validOIDCTokenExchangeTokenTypes, true)

	for _, value := range invalid {
		validator.Push(fmt.Errorf(errFmtOIDCProviderTokenExchangeInvalidTokenType, utils.StringJoinOr(validOIDCTokenExchangeTokenTypes), value))
	}

	if len(duplicates) != 0 {
		validator.PushWarning(fmt.Errorf(errFmtOIDCProviderTokenExchangeDuplicateTokenTypes, utils.StringJoinAnd(duplicates)))
	}

	switch {
	case te.DefaultRequestedTokenType == oidc.TokenTypeRefreshToken, te.DefaultRequestedTokenType == oidc.TokenTypeTxnToken, te.DefaultRequestedTokenType == oidc.TokenTypeIDJAG:
		validator.Push(fmt.Errorf(errFmtOIDCProviderTokenExchangeDefaultInvalid, te.DefaultRequestedTokenType))
	case !utils.IsStringInSlice(te.DefaultRequestedTokenType, te.TokenTypes):
		validator.Push(fmt.Errorf(errFmtOIDCProviderTokenExchangeDefaultNotConfigured, utils.StringJoinOr(te.TokenTypes), te.DefaultRequestedTokenType))
	}

	validateOIDCTokenExchangeTransactionTokens(config, validator)
	validateOIDCTokenExchangeIDJAG(config, validator)
}

func validateOIDCTokenExchangeIDJAG(config *schema.Configuration, validator *schema.StructValidator) {
	listed := utils.IsStringInSlice(oidc.TokenTypeIDJAG, config.IdentityProviders.OIDC.TokenExchange.TokenTypes)
	servers := len(config.IdentityProviders.OIDC.IdentityAssertionAuthorizationGrant.ResourceAuthorizationServers) != 0

	switch {
	case listed && !servers:
		validator.Push(errors.New(errFmtOIDCProviderTokenExchangeIDJAGWithoutServers))
	case servers && !listed:
		validator.Push(errors.New(errFmtOIDCIDJAGServersWithoutTokenType))
	}
}

func validateOIDCTokenExchangeTransactionTokens(config *schema.Configuration, validator *schema.StructValidator) {
	te := &config.IdentityProviders.OIDC.TokenExchange
	txn := &te.TransactionTokens

	if txn.Lifespan < durationZero {
		validator.Push(fmt.Errorf(errFmtOIDCProviderTokenExchangeTxnTokensLifespan, txn.Lifespan))
	}

	if txn.Replacement.MaxChainLength < 1 {
		validator.Push(fmt.Errorf(errFmtOIDCProviderTokenExchangeTxnTokensChainLength, txn.Replacement.MaxChainLength))
	}

	if !utils.IsStringInSlice(oidc.TokenTypeTxnToken, te.TokenTypes) {
		if txn.TrustDomain != "" || txn.Issuer != "" || txn.CopyRequestParameters || txn.Replacement.Enabled {
			validator.Push(errors.New(errFmtOIDCProviderTokenExchangeTxnTokensWithoutType))
		}

		return
	}

	if txn.TrustDomain == "" {
		validator.Push(errors.New(errFmtOIDCProviderTokenExchangeTxnTokensTrustDomain))
	}

	if !utils.IsStringInSlice(txn.SigningAlgorithm, config.IdentityProviders.OIDC.Discovery.ResponseObjectSigningAlgs) {
		validator.Push(fmt.Errorf(errFmtOIDCProviderTokenExchangeTxnTokensSigningAlg, utils.StringJoinOr(config.IdentityProviders.OIDC.Discovery.ResponseObjectSigningAlgs), txn.SigningAlgorithm))
	}
}

func validateOIDCOptionsCORS(config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	validateOIDCOptionsCORSAllowedOrigins(config, validator)

	if config.CORS.AllowedOriginsFromClientRedirectURIs {
		validateOIDCOptionsCORSAllowedOriginsFromClientRedirectURIs(config)
	}

	validateOIDCOptionsCORSEndpoints(config, validator)
}

func validateOIDCOptionsCORSAllowedOrigins(config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	for _, origin := range config.CORS.AllowedOrigins {
		if origin.String() == "*" {
			if len(config.CORS.AllowedOrigins) != 1 {
				validator.Push(errors.New(errFmtOIDCCORSInvalidOriginWildcard))
			}

			if config.CORS.AllowedOriginsFromClientRedirectURIs {
				validator.Push(errors.New(errFmtOIDCCORSInvalidOriginWildcardWithClients))
			}

			continue
		}

		if origin.Path != "" {
			validator.Push(fmt.Errorf(errFmtOIDCCORSInvalidOrigin, origin.String(), "path"))
		}

		if origin.RawQuery != "" {
			validator.Push(fmt.Errorf(errFmtOIDCCORSInvalidOrigin, origin.String(), "query string"))
		}

		if err := normalizeOIDCCORSOrigin(origin); err != nil {
			validator.Push(fmt.Errorf(errFmtOIDCCORSInvalidOriginHost, origin.String(), err))
		}
	}
}

func normalizeOIDCCORSOrigin(origin *url.URL) (err error) {
	hostname := origin.Hostname()

	if hostname == "" {
		return nil
	}

	if net.ParseIP(hostname) == nil {
		if hostname, err = idnaProfileOrigin.ToASCII(hostname); err != nil {
			return err
		}
	}

	scheme, port := strings.ToLower(origin.Scheme), origin.Port()

	if (scheme == schemeHTTPS && port == "443") || (scheme == schemeHTTP && port == "80") {
		port = ""
	}

	hostname = strings.ToLower(hostname)

	switch {
	case port != "":
		hostname = net.JoinHostPort(hostname, port)
	case strings.Contains(hostname, ":"):
		hostname = "[" + hostname + "]"
	}

	origin.Scheme, origin.Host = scheme, hostname

	return nil
}

func validateOIDCOptionsCORSAllowedOriginsFromClientRedirectURIs(config *schema.IdentityProvidersOpenIDConnect) {
	for _, client := range config.Clients {
		for _, redirectURI := range client.RedirectURIs {
			uri, err := url.ParseRequestURI(redirectURI)
			if err != nil || (uri.Scheme != schemeHTTP && uri.Scheme != schemeHTTPS) || uri.Hostname() == "localhost" {
				continue
			}

			origin := utils.OriginFromURL(uri)

			if normalizeOIDCCORSOrigin(origin) != nil {
				continue
			}

			if !utils.IsURLInSlice(origin, config.CORS.AllowedOrigins) {
				config.CORS.AllowedOrigins = append(config.CORS.AllowedOrigins, origin)
			}
		}
	}
}

func validateOIDCOptionsCORSEndpoints(config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	endpoints := make([]string, 0, len(config.CORS.Endpoints))

	for _, endpoint := range config.CORS.Endpoints {
		switch {
		case endpoint == oidc.EndpointAuthorization:
			validator.PushWarning(errors.New(errFmtOIDCCORSAuthorizationEndpoint))

			continue
		case !utils.IsStringInSlice(endpoint, validOIDCCORSEndpoints):
			validator.Push(fmt.Errorf(errFmtOIDCCORSInvalidEndpoint, endpoint, utils.StringJoinOr(validOIDCCORSEndpoints)))
		}

		endpoints = append(endpoints, endpoint)
	}

	config.CORS.Endpoints = endpoints
}

func validateOIDCClients(ctx *ValidateCtx, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	var (
		errDeprecated bool

		clientIDs, duplicateClientIDs, blankClientIDs, defaultScopesClientIDs []string
	)

	ctx.cacheSectorIdentifierURIs = map[string][]string{}
	ctx.cacheLogoURIProbes = map[string]error{}

	errDeprecatedFunc := func() { errDeprecated = true }

	for c, client := range config.Clients {
		n := len(client.ID)

		switch {
		case n == 0:
			blankClientIDs = append(blankClientIDs, "#"+strconv.Itoa(c+1))
		case n > 100:
			validator.Push(fmt.Errorf(errFmtOIDCClientIDTooLong, client.ID, n))
		case !reRFC3986Unreserved.MatchString(client.ID):
			validator.Push(fmt.Errorf(errFmtOIDCClientIDInvalidCharacters, client.ID))
		default:
			if client.Name == "" {
				config.Clients[c].Name = client.ID
			}

			if utils.IsStringInSlice(client.ID, clientIDs) {
				if !utils.IsStringInSlice(client.ID, duplicateClientIDs) {
					duplicateClientIDs = append(duplicateClientIDs, client.ID)
				}
			} else {
				clientIDs = append(clientIDs, client.ID)
			}
		}

		if n != 0 && len(client.Scopes) == 0 && !slices.Contains(client.GrantTypes, oidc.GrantTypeClientCredentials) {
			defaultScopesClientIDs = append(defaultScopesClientIDs, client.ID)
		}

		validateOIDCClient(ctx, c, config, validator, errDeprecatedFunc)
	}

	// DEFAULT MISS ASVS v5.0.0-10.4.11: a client which has no 'scopes' configured is permitted more than it may require.
	if len(defaultScopesClientIDs) != 0 {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientsDefaultScopes, utils.StringJoinAnd(schema.DefaultOpenIDConnectClientConfiguration.Scopes), utils.StringJoinAnd(defaultScopesClientIDs)))
	}

	if errDeprecated {
		validator.PushWarning(errors.New(errFmtOIDCClientsDeprecated))
	}

	if len(blankClientIDs) != 0 {
		validator.Push(fmt.Errorf(errFmtOIDCClientsWithEmptyID, utils.StringJoinBuild(", ", "or", "", blankClientIDs)))
	}

	if len(duplicateClientIDs) != 0 {
		validator.Push(fmt.Errorf(errFmtOIDCClientsDuplicateID, utils.StringJoinOr(duplicateClientIDs)))
	}

	ctx.cacheSectorIdentifierURIs = nil
	ctx.cacheLogoURIProbes = nil
}

//nolint:gocyclo
func validateOIDCClient(ctx *ValidateCtx, c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, errDeprecatedFunc func()) {
	ccg := utils.IsStringInSlice(oidc.GrantTypeClientCredentials, config.Clients[c].GrantTypes)

	switch {
	case ccg:
		if config.Clients[c].AuthorizationPolicy == "" {
			config.Clients[c].AuthorizationPolicy = policyOneFactor
		} else if config.Clients[c].AuthorizationPolicy != policyOneFactor {
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue, config.Clients[c].ID, "authorization_policy", utils.StringJoinOr([]string{policyOneFactor}), config.Clients[c].AuthorizationPolicy))
		}
	case config.Clients[c].AuthorizationPolicy == "":
		config.Clients[c].AuthorizationPolicy = schema.DefaultOpenIDConnectClientConfiguration.AuthorizationPolicy
	case utils.IsStringInSlice(config.Clients[c].AuthorizationPolicy, config.Discovery.AuthorizationPolicies):
		break
	default:
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue, config.Clients[c].ID, "authorization_policy", utils.StringJoinOr(config.Discovery.AuthorizationPolicies), config.Clients[c].AuthorizationPolicy))
	}

	switch {
	case config.Clients[c].Lifespan == "", utils.IsStringInSlice(config.Clients[c].Lifespan, config.Discovery.Lifespans):
		break
	default:
		if len(config.Discovery.Lifespans) == 0 {
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidLifespan, config.Clients[c].ID, config.Clients[c].Lifespan))
		} else {
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue, config.Clients[c].ID, "lifespan", utils.StringJoinOr(config.Discovery.Lifespans), config.Clients[c].Lifespan))
		}
	}

	switch config.Clients[c].PKCEChallengeMethod {
	case "", oidc.PKCEChallengeMethodPlain, oidc.PKCEChallengeMethodSHA256:
		break
	default:
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue, config.Clients[c].ID, attrOIDCPKCEChallengeMethod, utils.StringJoinOr([]string{oidc.PKCEChallengeMethodPlain, oidc.PKCEChallengeMethodSHA256}), config.Clients[c].PKCEChallengeMethod))
	}

	switch config.Clients[c].RequestedAudienceMode {
	case "":
		config.Clients[c].RequestedAudienceMode = schema.DefaultOpenIDConnectClientConfiguration.RequestedAudienceMode
	case oidc.ClientRequestedAudienceModeExplicit.String(), oidc.ClientRequestedAudienceModeImplicit.String():
		break
	default:
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue, config.Clients[c].ID, attrOIDCRequestedAudienceMode, utils.StringJoinOr([]string{oidc.ClientRequestedAudienceModeExplicit.String(), oidc.ClientRequestedAudienceModeImplicit.String()}), config.Clients[c].RequestedAudienceMode))
	}

	switch config.Clients[c].RequestedResourceMode {
	case "":
		config.Clients[c].RequestedResourceMode = schema.DefaultOpenIDConnectClientConfiguration.RequestedResourceMode
	case oidc.ClientRequestedResourceModeExplicit.String(), oidc.ClientRequestedResourceModeImplicit.String():
		break
	default:
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue, config.Clients[c].ID, attrOIDCRequestedResourceMode, utils.StringJoinOr([]string{oidc.ClientRequestedResourceModeExplicit.String(), oidc.ClientRequestedResourceModeImplicit.String()}), config.Clients[c].RequestedResourceMode))
	}

	switch config.Clients[c].AudienceStrategy {
	case "", oidc.StrategyExact, oidc.StrategyWildcard:
		break
	default:
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue, config.Clients[c].ID, attrOIDCAudienceStrategy, utils.StringJoinOr(oidc.AudienceStrategyNames), config.Clients[c].AudienceStrategy))
	}

	switch config.Clients[c].ResourceStrategy {
	case "", oidc.StrategyExact, oidc.StrategyPrefix, oidc.StrategyWildcard:
		break
	default:
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue, config.Clients[c].ID, attrOIDCResourceStrategy, utils.StringJoinOr(oidc.ResourceStrategyNames), config.Clients[c].ResourceStrategy))
	}

	switch config.Clients[c].SecurityProfile {
	case "", oidc.SecurityProfileNone, oidc.SecurityProfileFAPI1Baseline, oidc.SecurityProfileFAPI1Advanced, oidc.SecurityProfileFAPI2:
		break
	default:
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue, config.Clients[c].ID, attrOIDCSecurityProfile, utils.StringJoinOr(oidc.SecurityProfileNames), config.Clients[c].SecurityProfile))
	}

	validateOIDCClientDPoP(c, config, validator)
	validateOIDCClientMTLS(c, config, validator)
	validateOIDCClientKeyBinding(c, config, validator)

	setDefaults := validateOIDCClientScopesSpecialBearerAuthz(c, config, ccg, validator)

	validateOIDCClientConsentMode(c, config, validator, setDefaults)

	validateOIDCClientScopes(c, config, validator, ccg, errDeprecatedFunc)
	validateOIDCClientResponseTypes(c, config, validator, setDefaults, errDeprecatedFunc)
	validateOIDCClientScopesOfflineAccess(c, config, validator, errDeprecatedFunc)
	validateOIDCClientDPoPResponseTypes(c, config, validator)
	validateOIDCClientMTLSResponseTypes(c, config, validator)
	validateOIDCClientResponseModes(c, config, validator, setDefaults, errDeprecatedFunc)
	validateOIDCClientGrantTypes(c, config, validator, setDefaults, errDeprecatedFunc)
	validateOIDCClientTokenExchange(c, config, validator)
	validateOIDCClientIDJAG(c, config, validator)

	explicitApplicationType := validateOIDCClientApplicationType(c, config, validator)

	validateOIDCClientRedirectURIs(c, config, validator, attrOIDCRedirectURIs, config.Clients[c].RedirectURIs, explicitApplicationType, errDeprecatedFunc)
	validateOIDCClientRedirectURIs(c, config, validator, attrOIDCPostLogoutRedirectURIs, config.Clients[c].PostLogoutRedirectURIs, explicitApplicationType, errDeprecatedFunc)
	validateOIDCClientRefreshTokenRotation(c, config, validator)
	validateOIDCClientBackChannelLogoutURI(c, config, validator)
	validateOIDCClientFrontChannelLogoutURI(c, config, validator)
	validateOIDCClientRequestURIs(c, config, validator)
	validateOIDCClientResource(c, config, validator)
	validateOIDCClientImplicitWildcards(c, config, validator)
	validateOIDCClientIntrospectionAudience(c, config, validator)

	validateOIDDClientSigningAlgs(c, config, validator)
	validateOIDDClientEncryptionAlgs(c, config, validator)

	validateOIDCClientSectorIdentifier(ctx, c, config, validator, errDeprecatedFunc)

	validateOIDCClientLogoURI(ctx, c, config, validator)

	validateOIDCClientPublicKeys(c, config, validator)
	validateOIDCClientRequestObjectSigningAlg(c, config, validator)
	validateOIDCClientEncryptionKeys(c, config, validator)
	validateOIDCClientRequireSignedRequestObject(c, config, validator)

	validateOIDCClientRequestObjectJWTValidationHeader(c, config, validator)

	validateOIDCClientAssertionJWTValidationHeader(c, config, validator)

	var (
		method, alg                                  string
		confidential, public, econfidential, epublic bool
	)

	method, alg, econfidential, epublic = validateOIDCClientEndpointAuth(c, config, attrOIDCTokenAuthMethod, config.Clients[c].TokenEndpointAuthMethod, attrOIDCTokenAuthSigningAlg, config.Clients[c].TokenEndpointAuthSigningAlg, validator)
	confidential = boolApply(confidential, econfidential)
	public = boolApply(public, epublic)

	config.Clients[c].TokenEndpointAuthMethod = method
	config.Clients[c].TokenEndpointAuthSigningAlg = alg

	inherit := isOIDCClientEndpointAuthInheritable(c, config)

	econfidential, epublic = validateOIDCClientEndpointAuthOrInherit(c, config, inherit, attrOIDCRevocationAuthMethod, &config.Clients[c].RevocationEndpointAuthMethod, attrOIDCRevocationAuthSigningAlg, &config.Clients[c].RevocationEndpointAuthSigningAlg, validator)
	confidential = boolApply(confidential, econfidential)
	public = boolApply(public, epublic)

	econfidential, epublic = validateOIDCClientEndpointAuthOrInherit(c, config, inherit, attrOIDCIntrospectionAuthMethod, &config.Clients[c].IntrospectionEndpointAuthMethod, attrOIDCIntrospectionAuthSigningAlg, &config.Clients[c].IntrospectionEndpointAuthSigningAlg, validator)
	confidential = boolApply(confidential, econfidential)
	public = boolApply(public, epublic)

	if config.Clients[c].Discovery.ClientSecretPlainText && !config.Clients[c].Discovery.RequestObjectSymmetricSigEncAlg && !config.Clients[c].Discovery.ResponseObjectSymmetricSigEncAlg {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidSecretPlainText, config.Clients[c].ID))
	}

	if confidential {
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidSecret, config.Clients[c].ID))
	}

	if public {
		validator.Push(fmt.Errorf(errFmtOIDCClientPublicInvalidSecret, config.Clients[c].ID))
	}
}

func isOIDCClientEndpointAuthInheritable(c int, config *schema.IdentityProvidersOpenIDConnect) bool {
	switch config.Clients[c].TokenEndpointAuthMethod {
	case oidc.ClientAuthMethodPrivateKeyJWT, oidc.ClientAuthMethodTLSClientAuth, oidc.ClientAuthMethodSelfSignedTLSClientAuth:
		return true
	case oidc.ClientAuthMethodNone:
		return !config.Clients[c].Public && isOIDCClientImplicitFlowOnly(c, config)
	default:
		return false
	}
}

func validateOIDCClientEndpointAuthOrInherit(c int, config *schema.IdentityProvidersOpenIDConnect, inherit bool, keyMethod string, method *string, keyAlg string, alg *string, validator *schema.StructValidator) (secretConfidential, secretPublic bool) {
	if inherit && *method == "" {
		*method = config.Clients[c].TokenEndpointAuthMethod

		if *alg == "" {
			*alg = config.Clients[c].TokenEndpointAuthSigningAlg

			return false, false
		}
	}

	*method, *alg, secretConfidential, secretPublic = validateOIDCClientEndpointAuth(c, config, keyMethod, *method, keyAlg, *alg, validator)

	return secretConfidential, secretPublic
}

func isOIDCClientImplicitFlowOnly(c int, config *schema.IdentityProvidersOpenIDConnect) bool {
	return len(config.Clients[c].ResponseTypes) != 0 && utils.IsStringSliceContainsAll(config.Clients[c].ResponseTypes, validOIDCClientResponseTypesImplicitFlow)
}

func validateOIDCClientRequestObjectJWTValidationHeader(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if config.Clients[c].RequestObjectJWTValidationHeaderAllowEmptyType && config.Clients[c].RequestObjectSigningAlg != oidc.SigningAlgNone {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientRequestObjectInsecureEmptyType, config.Clients[c].ID, attrOIDCRequestObjectAllowEmptyType))
	}
}

func validateOIDCClientAssertionJWTValidationHeader(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if config.Clients[c].ClientAssertionJWTValidationHeaderAllowEmptyType {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientClientAssertionInsecureEmptyType, config.Clients[c].ID, attrOIDCClientAssertionAllowEmptyType))
	}

	if len(config.Clients[c].ClientAssertionJWTValidationHeaderAllowTypes) == 0 {
		return
	}

	var duplicates, inexplicit []string

	seen := map[string]bool{}

	for i, t := range config.Clients[c].ClientAssertionJWTValidationHeaderAllowTypes {
		if t == "" {
			validator.Push(fmt.Errorf(errFmtOIDCClientEmptyEntry, config.Clients[c].ID, attrOIDCClientAssertionAllowTypes, i))

			continue
		}

		if seen[t] {
			duplicates = append(duplicates, t)
		}

		seen[t] = true

		if t != jwt.JSONWebTokenTypeClientAuthentication {
			inexplicit = append(inexplicit, t)
		}
	}

	if len(duplicates) != 0 {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidEntryDuplicates, config.Clients[c].ID, attrOIDCClientAssertionAllowTypes, utils.StringJoinAnd(duplicates)))
	}

	if len(inexplicit) != 0 {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientClientAssertionInsecureTypes, config.Clients[c].ID, attrOIDCClientAssertionAllowTypes, utils.StringJoinAnd(inexplicit), jwt.JSONWebTokenTypeClientAuthentication))
	}
}

func validateOIDCClientDPoP(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if config.DPoP.Enabled {
		return
	}

	if config.Clients[c].DPoPBoundAccessTokens {
		validator.Push(fmt.Errorf(errFmtOIDCClientDPoPOptionRequiresEnabled, config.Clients[c].ID, "dpop_bound_access_tokens"))
	}

	if config.Clients[c].DPoPStrictRefreshTokenBinding {
		validator.Push(fmt.Errorf(errFmtOIDCClientDPoPOptionRequiresEnabled, config.Clients[c].ID, "dpop_strict_refresh_token_binding"))
	}
}

func validateOIDCClientDPoPResponseTypes(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if !config.DPoP.Enabled || (!config.DPoP.Enforced && !config.Clients[c].DPoPBoundAccessTokens) {
		return
	}

	if invalid := getOIDCClientResponseTypesToken(config.Clients[c]); len(invalid) != 0 {
		validator.Push(fmt.Errorf(errFmtOIDCClientDPoPResponseTypesToken, config.Clients[c].ID, utils.StringJoinAnd(invalid)))
	}
}

func validateOIDCClientMTLSResponseTypes(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if !config.MTLS.Enabled || (!config.MTLS.Enforced && !config.Clients[c].TLSClientCertificateBoundAccessTokens) {
		return
	}

	if invalid := getOIDCClientResponseTypesToken(config.Clients[c]); len(invalid) != 0 {
		validator.Push(fmt.Errorf(errFmtOIDCClientMTLSResponseTypesToken, config.Clients[c].ID, utils.StringJoinAnd(invalid)))
	}
}

func getOIDCClientResponseTypesToken(client schema.IdentityProvidersOpenIDConnectClient) (responseTypes []string) {
	for _, responseType := range client.ResponseTypes {
		if slices.Contains(strings.Fields(responseType), oidc.ResponseTypeImplicitFlowToken) {
			responseTypes = append(responseTypes, responseType)
		}
	}

	return responseTypes
}

func validateOIDCClientKeyBinding(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if config.DPoP.Enabled && config.DPoP.KeyBinding {
		return
	}

	if !utils.IsStringInSlice(oidc.ScopeBoundKey, config.Clients[c].Scopes) {
		return
	}

	validator.PushWarning(fmt.Errorf(errFmtOIDCClientScopeKeyBindingDisabled, config.Clients[c].ID))
}

func validateOIDCClientPublicKeys(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	switch {
	case config.Clients[c].JSONWebKeysURI != nil && len(config.Clients[c].JSONWebKeys) != 0:
		validator.Push(fmt.Errorf(errFmtOIDCClientPublicKeysBothURIAndValuesConfigured, config.Clients[c].ID))
	case config.Clients[c].JSONWebKeysURI != nil:
		if config.Clients[c].JSONWebKeysURI.Scheme != schemeHTTPS {
			validator.Push(fmt.Errorf(errFmtOIDCClientPublicKeysURIInvalidScheme, config.Clients[c].ID, config.Clients[c].JSONWebKeysURI.Scheme))
		}
	case len(config.Clients[c].JSONWebKeys) != 0:
		validateOIDCClientJSONWebKeysList(c, config, validator)
	}
}

func validateOIDCClientRequireSignedRequestObject(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if config.Clients[c].RequestObjectSigningAlg != oidc.SigningAlgNone {
		return
	}

	switch {
	case config.Clients[c].RequireSignedRequestObject:
		validator.Push(fmt.Errorf(errFmtOIDCClientRequireSignedRequestObjectAlgNone, config.Clients[c].ID, "client"))
	case config.RequireSignedRequestObject:
		validator.Push(fmt.Errorf(errFmtOIDCClientRequireSignedRequestObjectAlgNone, config.Clients[c].ID, "provider"))
	}
}

func validateOIDCClientJSONWebKeysList(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	client := &config.Clients[c]

	prefix := fmt.Sprintf("identity_providers: oidc: clients: client '%s': jwks: ", client.ID)

	validateJWKSKeys(prefix, client.JSONWebKeys, []string{oidc.KeyUseSignature, oidc.KeyUseEncryption}, validOIDCIssuerJWKSigningAlgs, false, validator, func(alg string) {
		config.Discovery.RequestObjectSigningAlgs = appendOIDCSigningAlg(config.Discovery.RequestObjectSigningAlgs, alg)
		client.Discovery.RequestObjectSigningAlgs = appendOIDCSigningAlg(client.Discovery.RequestObjectSigningAlgs, alg)

		if alg == oidc.SigningAlgEdDSA {
			validator.PushWarning(fmt.Errorf(errFmtOIDCClientSigAlgDeprecated, client.ID, attrOIDCAlgorithm, oidc.SigningAlgEdDSA, oidc.SigningAlgEd25519))
		}
	})
}

//nolint:gocyclo
func validateJWKSKeys(prefix string, keys []schema.JWK, allowedUses, allowedAlgs []string, uniqueKeyID bool, validator *schema.StructValidator, onAlg func(alg string)) {
	var (
		props *JWKProperties
		err   error
	)

	seen := make([]string, 0, len(keys))

	ed := utils.IsStringInSlice(oidc.SigningAlgEd25519, allowedAlgs) || utils.IsStringInSlice(oidc.SigningAlgEdDSA, allowedAlgs)

	errFmtNotSupported := errFmtJWKSKeyKeyNotRSAOrECDSA

	if ed || utils.IsStringSliceContainsAny(oidc.SigningAlgsMLDSA, allowedAlgs) {
		errFmtNotSupported = errFmtJWKSKeyNotSupported
	}

	for i := range keys {
		jwk := &keys[i]

		if jwk.KeyID == "" {
			validator.Push(errors.New(prefix + fmt.Sprintf(errFmtJWKSKeyInvalidOptionMissingOneOf, i+1, attrOIDCKeyID)))
		} else if uniqueKeyID {
			if utils.IsStringInSlice(jwk.KeyID, seen) {
				validator.Push(errors.New(prefix + fmt.Sprintf(errFmtJWKSKeyIDDuplicate, i+1, jwk.KeyID)))
			}

			seen = append(seen, jwk.KeyID)
		}

		if props, err = schemaJWKGetProperties(*jwk); err != nil {
			validator.Push(fmt.Errorf("%s%w", prefix, fmt.Errorf(errFmtJWKSKeyProperties, i+1, jwk.KeyID, err)))

			continue
		}

		if jwk.Key == nil {
			if len(jwk.KeyID) != 0 {
				validator.Push(errors.New(prefix + fmt.Sprintf(errFmtJWKSKeyWithIDInvalidOptionMissingOneOf, i+1, jwk.KeyID, attrOIDCKey)))
			} else {
				validator.Push(errors.New(prefix + fmt.Sprintf(errFmtJWKSKeyInvalidOptionMissingOneOf, i+1, attrOIDCKey)))
			}

			continue
		}

		validateJWKSKeyUseAlg(prefix, i, jwk, props, allowedUses, allowedAlgs, validator, onAlg)

		var checkEqualKey bool

		switch key := jwk.Key.(type) {
		case *rsa.PublicKey:
			checkEqualKey = true

			switch {
			case key.N == nil:
				checkEqualKey = false

				validator.Push(errors.New(prefix + fmt.Sprintf(errFmtJWKSKeyKeyMalformed, i+1)))
			case key.Size() < 256:
				checkEqualKey = false

				validator.Push(errors.New(prefix + fmt.Sprintf(errFmtJWKSKeyRSAKeyLessThan2048Bits, i+1, jwk.KeyID, key.Size()*8)))
			case key.N.BitLen() > jose.DefaultMaxRSAModulusBits:
				checkEqualKey = false

				validator.Push(errors.New(prefix + fmt.Sprintf(errFmtJWKSKeyRSAKeyGreaterThanMaximumBits, i+1, jwk.KeyID, key.N.BitLen(), jose.DefaultMaxRSAModulusBits)))
			}
		case *ecdsa.PublicKey:
			checkEqualKey = true
		case ed25519.PublicKey:
			switch {
			case !ed:
				validator.Push(errors.New(prefix + fmt.Sprintf(errFmtNotSupported, i+1, jwk.KeyID, key)))
			case jwk.Use == oidc.KeyUseEncryption:
				validator.Push(errors.New(prefix + fmt.Sprintf(errFmtJWKSKeyEncKeyNotRSAOrECDSA, i+1, jwk.KeyID, key)))
			default:
				checkEqualKey = true
			}
		default:
			switch alg, mldsa := oidc.SigningAlgFromMLDSAKey(key); {
			case !mldsa || !utils.IsStringInSlice(alg, allowedAlgs) || !(&jose.JSONWebKey{Key: key}).IsPublic():
				validator.Push(errors.New(prefix + fmt.Sprintf(errFmtNotSupported, i+1, jwk.KeyID, key)))
			case jwk.Use == oidc.KeyUseEncryption:
				validator.Push(errors.New(prefix + fmt.Sprintf(errFmtJWKSKeyEncKeyNotRSAOrECDSA, i+1, jwk.KeyID, key)))
			default:
				checkEqualKey = true
			}
		}

		if checkEqualKey {
			if err = jwkValidateJOSE(*jwk); err != nil {
				validator.Push(fmt.Errorf("%s%w", prefix, fmt.Errorf(errFmtJWKSKeyNotUsable, i+1, jwk.KeyID, err)))
			}
		}

		if jwk.CertificateChain.HasCertificates() {
			if checkEqualKey && !jwk.CertificateChain.EqualKey(jwk.Key) {
				validator.Push(errors.New(prefix + fmt.Sprintf(errFmtJWKSKeyCertificateChainKeyMismatch, i+1, jwk.KeyID)))
			}

			if err = jwk.CertificateChain.Validate(); err != nil {
				validator.Push(fmt.Errorf("%s%w", prefix, fmt.Errorf(errFmtJWKSKeyCertificateChainInvalid, i+1, jwk.KeyID, err)))
			}
		}
	}
}

func validateOIDCClientRequestObjectSigningAlg(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	alg := config.Clients[c].RequestObjectSigningAlg

	switch {
	case alg == "", alg == oidc.SigningAlgNone:
		return
	case utils.IsStringInSlice(alg, validOIDCClientTokenEndpointAuthSigAlgsClientSecretJWT):
		config.Clients[c].Discovery.RequestObjectSymmetricSigEncAlg = true

		if !config.Clients[c].Discovery.ClientSecretPlainText {
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidSecretNotPlainText, config.Clients[c].ID, attrOIDCRequestObjectSigningAlg, alg))
		}
	case !utils.IsStringInSlice(alg, validOIDCIssuerJWKSigningAlgs):
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue, config.Clients[c].ID, attrOIDCRequestObjectSigningAlg, utils.StringJoinOr(append(append([]string{oidc.SigningAlgNone}, validOIDCClientTokenEndpointAuthSigAlgsClientSecretJWT...), validOIDCIssuerJWKSigningAlgs...)), alg))
	case config.Clients[c].JSONWebKeysURI != nil:
		break
	case len(config.Clients[c].JSONWebKeys) == 0:
		validator.Push(fmt.Errorf(errFmtOIDCClientRequestObjectSigningAlgNoKeys, config.Clients[c].ID, alg))
	case !utils.IsStringInSlice(alg, config.Clients[c].Discovery.RequestObjectSigningAlgs):
		validator.Push(fmt.Errorf(errFmtOIDCClientPublicKeysROSAMissingAlgorithm, config.Clients[c].ID, utils.StringJoinOr(config.Clients[c].Discovery.RequestObjectSigningAlgs)))
	}

	if alg == oidc.SigningAlgEdDSA {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientSigAlgDeprecated, config.Clients[c].ID, attrOIDCRequestObjectSigningAlg, oidc.SigningAlgEdDSA, oidc.SigningAlgEd25519))
	}
}

func validateJWKSKeyUseAlg(prefix string, i int, jwk *schema.JWK, props *JWKProperties, allowedUses, allowedAlgs []string, validator *schema.StructValidator, onAlg func(alg string)) {
	switch {
	case jwk.Use == "":
		jwk.Use = props.Use
	case utils.IsStringInSlice(jwk.Use, allowedUses):
		break
	default:
		validator.Push(errors.New(prefix + fmt.Sprintf(errFmtJWKSKeyInvalidOptionOneOf, i+1, jwk.KeyID, attrOIDCKeyUse, utils.StringJoinOr(allowedUses), jwk.Use)))
	}

	if jwk.Use == oidc.KeyUseEncryption && utils.IsStringInSlice(oidc.KeyUseEncryption, allowedUses) {
		validateJWKSKeyEncAlg(prefix, i, jwk, props, validator)

		return
	}

	switch {
	case jwk.Algorithm == "":
		jwk.Algorithm = props.Algorithm
	case utils.IsStringInSlice(jwk.Algorithm, allowedAlgs):
		break
	default:
		validator.Push(errors.New(prefix + fmt.Sprintf(errFmtJWKSKeyInvalidOptionOneOf, i+1, jwk.KeyID, attrOIDCAlgorithm, utils.StringJoinOr(allowedAlgs), jwk.Algorithm)))

		return
	}

	if jwk.Algorithm != "" && onAlg != nil {
		onAlg(jwk.Algorithm)
	}
}

func validateJWKSKeyEncAlg(prefix string, i int, jwk *schema.JWK, props *JWKProperties, validator *schema.StructValidator) {
	switch {
	case jwk.Algorithm == "":
		jwk.Algorithm = props.Algorithm
	case utils.IsStringInSlice(jwk.Algorithm, validOIDCClientJWKPublicKeyEncryptionAlgs):
		break
	default:
		validator.Push(errors.New(prefix + fmt.Sprintf(errFmtJWKSKeyInvalidOptionOneOf, i+1, jwk.KeyID, attrOIDCAlgorithm, utils.StringJoinOr(validOIDCClientJWKPublicKeyEncryptionAlgs), jwk.Algorithm)))

		return
	}

	if jwk.Algorithm == "" {
		return
	}

	if err := jwkEncryptionAlgSupportsKey(jwk.Algorithm, jwk.Key); err != nil {
		validator.Push(fmt.Errorf("%s%w", prefix, fmt.Errorf(errFmtJWKSKeyNotUsable, i+1, jwk.KeyID, err)))
	}
}

func validateOIDCClientSectorIdentifier(ctx *ValidateCtx, c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, errDeprecatedFunc func()) {
	if config.Clients[c].SectorIdentifierURI == nil {
		return
	}

	if config.Clients[c].SectorIdentifierURI.String() == "" {
		config.Clients[c].SectorIdentifierURI = nil

		return
	}

	valid := true

	redacted := config.Clients[c].SectorIdentifierURI.Redacted()

	if !config.Clients[c].SectorIdentifierURI.IsAbs() {
		errDeprecatedFunc()
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidSectorIdentifierAbsolute, config.Clients[c].ID, redacted))

		valid = false
	} else if config.Clients[c].SectorIdentifierURI.Scheme != schemeHTTPS {
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidSectorIdentifierScheme, config.Clients[c].ID, redacted, config.Clients[c].SectorIdentifierURI.Scheme))

		valid = false
	}

	if config.Clients[c].SectorIdentifierURI.Fragment != "" {
		errDeprecatedFunc()
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidSectorIdentifier, config.Clients[c].ID, redacted, "fragment", "fragment", config.Clients[c].SectorIdentifierURI.Fragment))

		valid = false
	}

	if config.Clients[c].SectorIdentifierURI.User != nil {
		if config.Clients[c].SectorIdentifierURI.User.Username() != "" {
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidSectorIdentifier, config.Clients[c].ID, redacted, "username", "username", config.Clients[c].SectorIdentifierURI.User.Username()))
		}

		if _, set := config.Clients[c].SectorIdentifierURI.User.Password(); set {
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidSectorIdentifierPassword, config.Clients[c].ID, redacted))
		}

		valid = false
	}

	if valid {
		if err := oidc.ValidateSectorIdentifierURI(ctx, ctx.cacheSectorIdentifierURIs, config.Clients[c].SectorIdentifierURI, config.Clients[c].RedirectURIs); err != nil {
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidSectorIdentifierRedirect, config.Clients[c].ID, redacted, err))
		}
	}
}

func validateOIDCClientLogoURI(ctx *ValidateCtx, c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if config.Clients[c].LogoURI == nil {
		return
	}

	if config.Clients[c].LogoURI.String() == "" {
		config.Clients[c].LogoURI = nil

		return
	}

	valid := true

	switch {
	case !config.Clients[c].LogoURI.IsAbs():
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidLogoURIAbsolute, config.Clients[c].ID, config.Clients[c].LogoURI.String()))

		valid = false
	case config.Clients[c].LogoURI.Scheme != schemeHTTPS:
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidLogoURIScheme, config.Clients[c].ID, config.Clients[c].LogoURI.String(), config.Clients[c].LogoURI.Scheme))

		valid = false
	case config.Clients[c].LogoURI.Hostname() == "":
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidLogoURIHost, config.Clients[c].ID, config.Clients[c].LogoURI.String()))

		valid = false
	}

	redacted := config.Clients[c].LogoURI.Redacted()

	if config.Clients[c].LogoURI.Fragment != "" {
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidLogoURI, config.Clients[c].ID, redacted, "fragment", "fragment", config.Clients[c].LogoURI.Fragment))

		valid = false
	}

	if config.Clients[c].LogoURI.User != nil {
		if config.Clients[c].LogoURI.User.Username() != "" {
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidLogoURI, config.Clients[c].ID, redacted, "username", "username", config.Clients[c].LogoURI.User.Username()))
		}

		if _, set := config.Clients[c].LogoURI.User.Password(); set {
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidLogoURI, config.Clients[c].ID, redacted, "password", "password", "<redacted>"))
		}

		valid = false
	}

	if valid {
		if _, ok := oidc.CSPHostSource(config.Clients[c].LogoURI); !ok {
			validator.PushWarning(fmt.Errorf(errFmtOIDCClientLogoURIHostCSP, config.Clients[c].ID, redacted, config.Clients[c].LogoURI.Hostname()))
		}

		if err := oidc.ValidateLogoURIIsImage(ctx, ctx.cacheLogoURIProbes, config.Clients[c].LogoURI); err != nil {
			validator.PushWarning(fmt.Errorf(errFmtOIDCClientLogoURINotImage, config.Clients[c].ID, config.Clients[c].LogoURI.String(), err))
		}
	}
}

func validateOIDCClientConsentMode(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, setDefaults bool) {
	switch {
	case utils.IsStringInSlice(config.Clients[c].ConsentMode, []string{"", auto}):
		if !setDefaults {
			break
		}

		if config.Clients[c].ConsentPreConfiguredDuration != nil {
			config.Clients[c].ConsentMode = oidc.ClientConsentModePreConfigured.String()
		} else {
			config.Clients[c].ConsentMode = oidc.ClientConsentModeExplicit.String()
		}
	case utils.IsStringInSlice(config.Clients[c].ConsentMode, validOIDCClientConsentModes):
		break
	default:
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidConsentMode, config.Clients[c].ID, utils.StringJoinOr(append(validOIDCClientConsentModes, auto)), config.Clients[c].ConsentMode))
	}

	if config.Clients[c].ConsentMode == oidc.ClientConsentModePreConfigured.String() && config.Clients[c].ConsentPreConfiguredDuration == nil {
		config.Clients[c].ConsentPreConfiguredDuration = schema.DefaultOpenIDConnectClientConfiguration.ConsentPreConfiguredDuration
	}
}

func validateOIDCClientScopes(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, ccg bool, errDeprecatedFunc func()) {
	if len(config.Clients[c].Scopes) == 0 && !ccg {
		config.Clients[c].Scopes = schema.DefaultOpenIDConnectClientConfiguration.Scopes
	}

	invalid, duplicates := validateList(config.Clients[c].Scopes, config.Discovery.Scopes, true)

	if len(duplicates) != 0 {
		errDeprecatedFunc()

		validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidEntryDuplicates, config.Clients[c].ID, attrOIDCScopes, utils.StringJoinAnd(duplicates)))
	}

	if ccg {
		validateOIDCClientScopesClientCredentialsGrant(c, config, validator)
	} else if len(invalid) != 0 {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientUnknownScopeEntries, config.Clients[c].ID, attrOIDCScopes, utils.StringJoinOr(config.Discovery.Scopes), utils.StringJoinAnd(invalid)))
	}

	var claims *schema.IdentityProvidersOpenIDConnectClaimsPolicy

	if config.Clients[c].ClaimsPolicy != "" {
		if v, ok := config.ClaimsPolicies[config.Clients[c].ClaimsPolicy]; ok {
			claims = &v
		} else {
			validator.Push(fmt.Errorf("identity_providers: oidc: clients: client '%s': option '%s' is not the name of a configured claims policy", config.Clients[c].ID, "claims_policy"))
		}
	}

	for _, scope := range config.Clients[c].Scopes {
		if utils.IsStringInSlice(scope, validOIDCClientScopes) {
			continue
		}

		properties, ok := config.Scopes[scope]
		if !ok {
			continue
		}

		if claims == nil {
			continue
		}

		for _, claim := range properties.Claims {
			if utils.IsStringInSlice(claim, validOIDCClientClaims) {
				continue
			}

			if mapping := claims.CustomClaims.GetCustomClaimByName(claim); mapping.Name == "" {
				validator.Push(fmt.Errorf("identity_providers: oidc: clients: client '%s': option 'scopes' contains value '%s' which requires claim '%s' but the claim is not a claim provided by 'claims_policy' with the name '%s' or a standard claim", config.Clients[c].ID, scope, claim, config.Clients[c].ClaimsPolicy))
			}
		}
	}
}

func validateOIDCClientScopesOfflineAccess(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, errDeprecatedFunc func()) {
	if utils.IsStringSliceContainsAny([]string{oidc.ScopeOfflineAccess, oidc.ScopeOffline, oidc.ScopeOnlineAccess}, config.Clients[c].Scopes) &&
		!utils.IsStringSliceContainsAny(validOIDCClientResponseTypesRefreshToken, config.Clients[c].ResponseTypes) {
		errDeprecatedFunc()

		validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidRefreshTokenOptionWithoutCodeResponseType,
			config.Clients[c].ID, attrOIDCScopes,
			utils.StringJoinOr([]string{oidc.ScopeOfflineAccess, oidc.ScopeOffline, oidc.ScopeOnlineAccess}),
			utils.StringJoinOr(validOIDCClientResponseTypesRefreshToken)),
		)
	}
}

//nolint:gocyclo
func validateOIDCClientScopesSpecialBearerAuthz(c int, config *schema.IdentityProvidersOpenIDConnect, ccg bool, validator *schema.StructValidator) bool {
	if !utils.IsStringInSlice(oidc.ScopeAutheliaBearerAuthz, config.Clients[c].Scopes) {
		return true
	}

	if !config.Discovery.BearerAuthorization {
		config.Discovery.BearerAuthorization = true
	}

	if !utils.IsStringSliceContainsAll(config.Clients[c].Scopes, validOIDCClientScopesBearerAuthz) {
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEntriesScope, config.Clients[c].ID, attrOIDCScopes, utils.StringJoinAnd(validOIDCClientScopesBearerAuthz), oidc.ScopeAutheliaBearerAuthz, utils.StringJoinAnd(config.Clients[c].Scopes)))
	}

	if len(config.Clients[c].GrantTypes) == 0 {
		validator.Push(fmt.Errorf(errFmtOIDCClientEmptyEntriesScope, config.Clients[c].ID, attrOIDCGrantTypes, utils.StringJoinAnd(validOIDCClientGrantTypesBearerAuthz), oidc.ScopeAutheliaBearerAuthz))
	} else {
		invalid, _ := validateList(config.Clients[c].GrantTypes, validOIDCClientGrantTypesBearerAuthz, false)

		if len(invalid) != 0 {
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEntriesScope, config.Clients[c].ID, attrOIDCGrantTypes, utils.StringJoinAnd(validOIDCClientGrantTypesBearerAuthz), oidc.ScopeAutheliaBearerAuthz, utils.StringJoinAnd(invalid)))
		}
	}

	if len(config.Clients[c].Audience) == 0 && len(config.Clients[c].Resource) == 0 {
		validator.Push(fmt.Errorf(errFmtOIDCClientOptionRequiredEitherScope, config.Clients[c].ID, attrOIDCAudience, attrOIDCResource, oidc.ScopeAutheliaBearerAuthz))
	}

	if !ccg {
		if !config.Clients[c].RequirePushedAuthorizationRequests {
			validator.Push(fmt.Errorf(errFmtOIDCClientOptionMustScope, config.Clients[c].ID, "require_pushed_authorization_requests", "'true'", oidc.ScopeAutheliaBearerAuthz, "false"))
		}

		if !config.Clients[c].RequirePKCE {
			validator.Push(fmt.Errorf(errFmtOIDCClientOptionMustScope, config.Clients[c].ID, "require_pkce", "'true'", oidc.ScopeAutheliaBearerAuthz, "false"))
		} else if config.Clients[c].PKCEChallengeMethod != oidc.PKCEChallengeMethodSHA256 {
			validator.Push(fmt.Errorf(errFmtOIDCClientOptionMustScope, config.Clients[c].ID, attrOIDCPKCEChallengeMethod, "'"+oidc.PKCEChallengeMethodSHA256+"'", oidc.ScopeAutheliaBearerAuthz, config.Clients[c].PKCEChallengeMethod))
		}

		if config.Clients[c].ConsentMode != oidc.ClientConsentModeExplicit.String() {
			validator.Push(fmt.Errorf(errFmtOIDCClientOptionMustScope, config.Clients[c].ID, "consent_mode", "'"+oidc.ClientConsentModeExplicit.String()+"'", oidc.ScopeAutheliaBearerAuthz, config.Clients[c].ConsentMode))
		}

		if len(config.Clients[c].ResponseTypes) == 0 {
			validator.Push(fmt.Errorf(errFmtOIDCClientEmptyEntriesScope, config.Clients[c].ID, attrOIDCResponseTypes, utils.StringJoinAnd(validOIDCClientResponseTypesBearerAuthz), oidc.ScopeAutheliaBearerAuthz))
		} else if !utils.IsStringSliceContainsAll(config.Clients[c].ResponseTypes, validOIDCClientResponseTypesBearerAuthz) ||
			!utils.IsStringSliceContainsAny(config.Clients[c].ResponseTypes, validOIDCClientResponseTypesBearerAuthz) {
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEntriesScope, config.Clients[c].ID, attrOIDCResponseTypes, utils.StringJoinAnd(validOIDCClientResponseTypesBearerAuthz), oidc.ScopeAutheliaBearerAuthz, utils.StringJoinAnd(config.Clients[c].ResponseTypes)))
		}

		if len(config.Clients[c].ResponseModes) == 0 {
			validator.Push(fmt.Errorf(errFmtOIDCClientEmptyEntriesScope, config.Clients[c].ID, attrOIDCResponseModes, utils.StringJoinAnd(validOIDCClientResponseModesBearerAuthz), oidc.ScopeAutheliaBearerAuthz))
		} else if !utils.IsStringSliceContainsAll(config.Clients[c].ResponseModes, validOIDCClientResponseModesBearerAuthz) ||
			!utils.IsStringSliceContainsAny(config.Clients[c].ResponseModes, validOIDCClientResponseModesBearerAuthz) {
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEntriesScope, config.Clients[c].ID, attrOIDCResponseModes, utils.StringJoinAnd(validOIDCClientResponseModesBearerAuthz), oidc.ScopeAutheliaBearerAuthz, utils.StringJoinAnd(config.Clients[c].ResponseModes)))
		}
	}

	if config.Clients[c].Public {
		if config.Clients[c].TokenEndpointAuthMethod != oidc.ClientAuthMethodNone {
			validator.Push(fmt.Errorf(errFmtOIDCClientOptionMustScopeClientType, config.Clients[c].ID, attrOIDCTokenAuthMethod, "'"+oidc.ClientAuthMethodNone+"'", oidc.ScopeAutheliaBearerAuthz, "public", config.Clients[c].TokenEndpointAuthMethod))
		}
	} else {
		switch config.Clients[c].TokenEndpointAuthMethod {
		case oidc.ClientAuthMethodClientSecretBasic, oidc.ClientAuthMethodClientSecretJWT, oidc.ClientAuthMethodPrivateKeyJWT:
			break
		default:
			validator.Push(fmt.Errorf(errFmtOIDCClientOptionMustScopeClientType, config.Clients[c].ID, attrOIDCTokenAuthMethod, utils.StringJoinOr([]string{oidc.ClientAuthMethodClientSecretBasic, oidc.ClientAuthMethodClientSecretJWT, oidc.ClientAuthMethodPrivateKeyJWT}), oidc.ScopeAutheliaBearerAuthz, "confidential", config.Clients[c].TokenEndpointAuthMethod))
		}
	}

	return false
}

func validateOIDCClientScopesClientCredentialsGrant(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	invalid := validateListNotAllowed(config.Clients[c].Scopes, []string{oidc.ScopeOpenID, oidc.ScopeOffline, oidc.ScopeOfflineAccess, oidc.ScopeOnlineAccess})

	if len(invalid) > 0 {
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEntriesClientCredentials, config.Clients[c].ID, utils.StringJoinAnd(config.Clients[c].Scopes), utils.StringJoinOr(invalid)))
	}
}

func validateOIDCClientResponseTypes(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, setDefaults bool, errDeprecatedFunc func()) {
	if len(config.Clients[c].ResponseTypes) == 0 {
		if !setDefaults {
			return
		}

		config.Clients[c].ResponseTypes = schema.DefaultOpenIDConnectClientConfiguration.ResponseTypes
	}

	invalid, duplicates := validateList(config.Clients[c].ResponseTypes, validOIDCClientResponseTypes, true)

	if len(invalid) != 0 {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidEntries, config.Clients[c].ID, attrOIDCResponseTypes, utils.StringJoinOr(validOIDCClientResponseTypes), utils.StringJoinAnd(invalid)))
	}

	if len(duplicates) != 0 {
		errDeprecatedFunc()

		validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidEntryDuplicates, config.Clients[c].ID, attrOIDCResponseTypes, utils.StringJoinAnd(duplicates)))
	}
}

func validateOIDCClientResponseModes(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, setDefaults bool, errDeprecatedFunc func()) {
	if len(config.Clients[c].ResponseModes) != 0 {
		if setDefaults {
			validateOIDCClientResponseModesDefaults(c, config, validator)
		}
	} else {
		if !setDefaults {
			return
		}

		config.Clients[c].ResponseModes = schema.DefaultOpenIDConnectClientConfiguration.ResponseModes

		for _, responseType := range config.Clients[c].ResponseTypes {
			switch responseType {
			case oidc.ResponseTypeAuthorizationCodeFlow:
				if !utils.IsStringInSlice(oidc.ResponseModeQuery, config.Clients[c].ResponseModes) {
					config.Clients[c].ResponseModes = append(config.Clients[c].ResponseModes, oidc.ResponseModeQuery)
				}
			case oidc.ResponseTypeImplicitFlowIDToken, oidc.ResponseTypeImplicitFlowToken, oidc.ResponseTypeImplicitFlowBoth,
				oidc.ResponseTypeHybridFlowIDToken, oidc.ResponseTypeHybridFlowToken, oidc.ResponseTypeHybridFlowBoth:
				if !utils.IsStringInSlice(oidc.ResponseModeFragment, config.Clients[c].ResponseModes) {
					config.Clients[c].ResponseModes = append(config.Clients[c].ResponseModes, oidc.ResponseModeFragment)
				}
			}
		}
	}

	invalid, duplicates := validateList(config.Clients[c].ResponseModes, validOIDCClientResponseModes, true)

	if len(invalid) != 0 {
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEntries, config.Clients[c].ID, attrOIDCResponseModes, utils.StringJoinOr(validOIDCClientResponseModes), utils.StringJoinAnd(invalid)))
	}

	if len(duplicates) != 0 {
		errDeprecatedFunc()

		validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidEntryDuplicates, config.Clients[c].ID, attrOIDCResponseModes, utils.StringJoinAnd(duplicates)))
	}
}

func validateOIDCClientResponseModesDefaults(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	var query, fragment []string

	for _, responseType := range config.Clients[c].ResponseTypes {
		switch responseType {
		case oidc.ResponseTypeAuthorizationCodeFlow:
			if !utils.IsStringInSlice(oidc.ResponseModeQuery, config.Clients[c].ResponseModes) {
				query = append(query, responseType)
			}
		case oidc.ResponseTypeImplicitFlowIDToken, oidc.ResponseTypeImplicitFlowToken, oidc.ResponseTypeImplicitFlowBoth,
			oidc.ResponseTypeHybridFlowIDToken, oidc.ResponseTypeHybridFlowToken, oidc.ResponseTypeHybridFlowBoth:
			if !utils.IsStringInSlice(oidc.ResponseModeFragment, config.Clients[c].ResponseModes) {
				fragment = append(fragment, responseType)
			}
		}
	}

	if len(query) != 0 {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientResponseModesMissingDefault, config.Clients[c].ID, oidc.ResponseModeQuery, utils.StringJoinAnd(query)))
	}

	if len(fragment) != 0 {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientResponseModesMissingDefault, config.Clients[c].ID, oidc.ResponseModeFragment, utils.StringJoinAnd(fragment)))
	}
}

func validateOIDCClientGrantTypes(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, setDefaults bool, errDeprecatedFunc func()) {
	if len(config.Clients[c].GrantTypes) == 0 {
		if !setDefaults {
			return
		}

		validateOIDCClientGrantTypesSetDefaults(c, config)
	}

	validateOIDCClientGrantTypesCheckRelated(c, config, validator, errDeprecatedFunc)
	validateOIDCClientGrantTypesCheckResponseTypes(c, config, validator)

	invalid, duplicates := validateList(config.Clients[c].GrantTypes, validOIDCClientGrantTypes, true)

	if len(invalid) != 0 {
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEntries, config.Clients[c].ID, attrOIDCGrantTypes, utils.StringJoinOr(validOIDCClientGrantTypes), utils.StringJoinAnd(invalid)))
	}

	if len(duplicates) != 0 {
		errDeprecatedFunc()

		validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidEntryDuplicates, config.Clients[c].ID, attrOIDCGrantTypes, utils.StringJoinAnd(duplicates)))
	}
}

func validateOIDCClientGrantTypesSetDefaults(c int, config *schema.IdentityProvidersOpenIDConnect) {
	for _, responseType := range config.Clients[c].ResponseTypes {
		switch responseType {
		case oidc.ResponseTypeAuthorizationCodeFlow:
			if !utils.IsStringInSlice(oidc.GrantTypeAuthorizationCode, config.Clients[c].GrantTypes) {
				config.Clients[c].GrantTypes = append(config.Clients[c].GrantTypes, oidc.GrantTypeAuthorizationCode)
			}
		case oidc.ResponseTypeImplicitFlowIDToken, oidc.ResponseTypeImplicitFlowToken, oidc.ResponseTypeImplicitFlowBoth:
			if !utils.IsStringInSlice(oidc.GrantTypeImplicit, config.Clients[c].GrantTypes) {
				config.Clients[c].GrantTypes = append(config.Clients[c].GrantTypes, oidc.GrantTypeImplicit)
			}
		case oidc.ResponseTypeHybridFlowIDToken, oidc.ResponseTypeHybridFlowToken, oidc.ResponseTypeHybridFlowBoth:
			if !utils.IsStringInSlice(oidc.GrantTypeAuthorizationCode, config.Clients[c].GrantTypes) {
				config.Clients[c].GrantTypes = append(config.Clients[c].GrantTypes, oidc.GrantTypeAuthorizationCode)
			}

			if !utils.IsStringInSlice(oidc.GrantTypeImplicit, config.Clients[c].GrantTypes) {
				config.Clients[c].GrantTypes = append(config.Clients[c].GrantTypes, oidc.GrantTypeImplicit)
			}
		}
	}
}

//nolint:gocyclo
func validateOIDCClientGrantTypesCheckRelated(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, errDeprecatedFunc func()) {
	for _, grantType := range config.Clients[c].GrantTypes {
		switch grantType {
		case oidc.GrantTypeAuthorizationCode:
			if !utils.IsStringInSlice(oidc.ResponseTypeAuthorizationCodeFlow, config.Clients[c].ResponseTypes) && !utils.IsStringSliceContainsAny(validOIDCClientResponseTypesHybridFlow, config.Clients[c].ResponseTypes) {
				errDeprecatedFunc()

				validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidGrantTypeMatch, config.Clients[c].ID, grantType, "for either the authorization code or hybrid flow", utils.StringJoinOr(append([]string{oidc.ResponseTypeAuthorizationCodeFlow}, validOIDCClientResponseTypesHybridFlow...)), utils.StringJoinAnd(config.Clients[c].ResponseTypes)))
			}
		case oidc.GrantTypeImplicit:
			if !utils.IsStringSliceContainsAny(validOIDCClientResponseTypesImplicitFlow, config.Clients[c].ResponseTypes) && !utils.IsStringSliceContainsAny(validOIDCClientResponseTypesHybridFlow, config.Clients[c].ResponseTypes) {
				errDeprecatedFunc()

				validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidGrantTypeMatch, config.Clients[c].ID, grantType, "for either the implicit or hybrid flow", utils.StringJoinOr(append(append([]string{}, validOIDCClientResponseTypesImplicitFlow...), validOIDCClientResponseTypesHybridFlow...)), utils.StringJoinAnd(config.Clients[c].ResponseTypes)))
			}
		case oidc.GrantTypeClientCredentials:
			if config.Clients[c].Public {
				validator.Push(fmt.Errorf(errFmtOIDCClientInvalidGrantTypePublic, config.Clients[c].ID, oidc.GrantTypeClientCredentials))
			}
		case oidc.GrantTypeTokenExchange:
			if config.Clients[c].Public {
				validator.Push(fmt.Errorf(errFmtOIDCClientInvalidGrantTypePublic, config.Clients[c].ID, oidc.GrantTypeTokenExchange))
			} else if config.Clients[c].TokenEndpointAuthMethod == oidc.ClientAuthMethodNone {
				validator.Push(fmt.Errorf(errFmtOIDCClientInvalidGrantTypeAuthMethodNone, config.Clients[c].ID, oidc.GrantTypeTokenExchange))
			}
		case oidc.GrantTypeRefreshToken:
			if !utils.IsStringSliceContainsAny([]string{oidc.ScopeOfflineAccess, oidc.ScopeOffline, oidc.ScopeOnlineAccess}, config.Clients[c].Scopes) {
				errDeprecatedFunc()

				validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidGrantTypeRefresh, config.Clients[c].ID))
			}

			if !utils.IsStringSliceContainsAny(validOIDCClientResponseTypesRefreshToken, config.Clients[c].ResponseTypes) {
				errDeprecatedFunc()

				validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidRefreshTokenOptionWithoutCodeResponseType,
					config.Clients[c].ID, attrOIDCGrantTypes,
					utils.StringJoinOr([]string{oidc.GrantTypeRefreshToken}),
					utils.StringJoinOr(validOIDCClientResponseTypesRefreshToken)),
				)
			}
		}
	}
}

func validateOIDCClientGrantTypesCheckResponseTypes(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	for _, responseType := range config.Clients[c].ResponseTypes {
		var required []string

		switch responseType {
		case oidc.ResponseTypeImplicitFlowIDToken, oidc.ResponseTypeImplicitFlowToken, oidc.ResponseTypeImplicitFlowBoth:
			required = []string{oidc.GrantTypeImplicit}
		case oidc.ResponseTypeHybridFlowIDToken, oidc.ResponseTypeHybridFlowToken, oidc.ResponseTypeHybridFlowBoth:
			required = []string{oidc.GrantTypeAuthorizationCode, oidc.GrantTypeImplicit}
		default:
			continue
		}

		var missing []string

		for _, grantType := range required {
			if !utils.IsStringInSlice(grantType, config.Clients[c].GrantTypes) {
				missing = append(missing, grantType)
			}
		}

		if len(missing) != 0 {
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidResponseTypeGrantTypeMissing, config.Clients[c].ID, utils.StringJoinAnd(missing), responseType))
		}
	}
}

func validateOIDCClientTokenExchange(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	te := utils.IsStringInSlice(oidc.GrantTypeTokenExchange, config.Clients[c].GrantTypes)

	validateOIDCClientTokenExchangeOptions(c, config, validator, te)
	validateOIDCClientTokenExchangeClients(c, config, validator, attrOIDCSubjectTokenClientsSupported, config.Clients[c].SubjectTokenClientsSupported)
	validateOIDCClientTokenExchangeClients(c, config, validator, attrOIDCActorTokenClientsSupported, config.Clients[c].ActorTokenClientsSupported)

	if config.Clients[c].ActorTokenWithoutMayActAllowed {
		switch {
		case !te:
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeWithoutGrantType, config.Clients[c].ID, attrOIDCActorTokenWithoutMayActAllowed))
		case len(config.Clients[c].ActorTokenTypesSupported) == 0:
			// An empty 'actor_token_types_supported' is UNRESTRICTED, not disabled: the grant handler only applies
			// the list when it is non-empty. Combined with this option the client may present any supported token
			// type as an 'actor_token' with the RFC8693 Section 4.4 'may_act' check disabled.
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeMayActWithAllActorTokens, config.Clients[c].ID, attrOIDCActorTokenWithoutMayActAllowed, attrOIDCActorTokenTypesSupported))
		}
	}

	validateOIDCClientTokenExchangeMayAct(c, config, validator)

	if !te {
		return
	}

	validateOIDCClientTokenExchangeDefaults(c, config, validator)
	validateOIDCClientTokenExchangeEffective(c, config, validator)
}

func validateOIDCClientTokenExchangeEffective(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	client := config.Clients[c]

	if client.TokenExchangeTxnTokenReplacement {
		if mode := getOIDCClientConsentModeEffective(client); mode != oidc.ClientConsentModeImplicit.String() && mode != oidc.ClientConsentModePreConfigured.String() {
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeReplacementConsentMode, client.ID, attrOIDCTokenExchangeTxnTokenReplacement, oidc.ClientConsentModeImplicit, oidc.ClientConsentModePreConfigured, mode))
		}
	}

	if utils.IsStringInSlice(oidc.TokenTypeTxnToken, client.SubjectTokenTypesSupported) && !utils.IsStringInSlice(oidc.TokenTypeTxnToken, client.RequestTokenTypesSupported) {
		validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeTokenTypeRequiresOther, client.ID, attrOIDCSubjectTokenTypesSupported, oidc.TokenTypeTxnToken, attrOIDCRequestTokenTypesSupported, fmt.Sprintf("'%s'", oidc.TokenTypeTxnToken)))
	}

	if utils.IsStringInSlice(oidc.TokenTypeIDToken, client.RequestTokenTypesSupported) && !utils.IsStringInSlice(oidc.TokenTypeIDToken, client.SubjectTokenTypesSupported) && !utils.IsStringInSlice(oidc.TokenTypeRefreshToken, client.SubjectTokenTypesSupported) {
		validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeTokenTypeRequiresOther, client.ID, attrOIDCRequestTokenTypesSupported, oidc.TokenTypeIDToken, attrOIDCSubjectTokenTypesSupported, utils.StringJoinOr([]string{oidc.TokenTypeIDToken, oidc.TokenTypeRefreshToken})))
	}
}

func getOIDCClientConsentModeEffective(client schema.IdentityProvidersOpenIDConnectClient) string {
	switch client.ConsentMode {
	case "", auto:
		if client.ConsentPreConfiguredDuration != nil {
			return oidc.ClientConsentModePreConfigured.String()
		}

		return oidc.ClientConsentModeExplicit.String()
	default:
		return client.ConsentMode
	}
}

func validateOIDCClientTokenExchangeOptions(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, te bool) {
	validateOIDCClientTokenExchangeTokenTypes(c, config, validator, te)

	// The issuer options are JWT 'iss' claim values compared as opaque strings by the library; RFC 8693 does
	// not require them to take any particular form, so only the grant type gating is enforced here, not content.
	issuerOptions := []struct {
		attr   string
		values []string
	}{
		{attrOIDCSubjectTokenIssuersSupported, config.Clients[c].SubjectTokenIssuersSupported},
		{attrOIDCActorTokenIssuersSupported, config.Clients[c].ActorTokenIssuersSupported},
	}

	for _, option := range issuerOptions {
		if len(option.values) == 0 {
			continue
		}

		if !te {
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeWithoutGrantType, config.Clients[c].ID, option.attr))
		}
	}

	boolOptions := []struct {
		attr string
		set  bool
	}{
		{attrOIDCTokenExchangeRefreshTokenAllowed, config.Clients[c].TokenExchangeRefreshTokenAllowed},
		{attrOIDCOwnAccessTokenExchangeAllowed, config.Clients[c].OwnAccessTokenExchangeAllowed},
		{attrOIDCOwnAccessTokenExchangeTargetsRestricted, config.Clients[c].OwnAccessTokenExchangeTargetsRestricted != nil},
		{attrOIDCOwnRefreshTokenExchangeAllowed, config.Clients[c].OwnRefreshTokenExchangeAllowed},
		{attrOIDCOwnIDTokenExchangeAllowed, config.Clients[c].OwnIDTokenExchangeAllowed},
		{attrOIDCImpersonationAllowed, config.Clients[c].ImpersonationAllowed},
		{attrOIDCTokenExchangeTxnTokenReplacement, config.Clients[c].TokenExchangeTxnTokenReplacement},
	}

	for _, option := range boolOptions {
		if option.set && !te {
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeWithoutGrantType, config.Clients[c].ID, option.attr))
		}
	}
}

func validateOIDCClientTokenExchangeTokenTypes(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, te bool) {
	enabled := config.TokenExchange.TokenTypes

	options := []struct {
		attr   string
		values []string
	}{
		{attrOIDCSubjectTokenTypesSupported, config.Clients[c].SubjectTokenTypesSupported},
		{attrOIDCActorTokenTypesSupported, config.Clients[c].ActorTokenTypesSupported},
		{attrOIDCRequestTokenTypesSupported, config.Clients[c].RequestTokenTypesSupported},
	}

	for _, option := range options {
		if len(option.values) == 0 {
			continue
		}

		if !te {
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeWithoutGrantType, config.Clients[c].ID, option.attr))

			continue
		}

		invalid, duplicates := validateList(option.values, enabled, true)

		for _, value := range option.values {
			switch {
			case option.attr == attrOIDCActorTokenTypesSupported && value == oidc.TokenTypeTxnToken:
				validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeActorTxnToken, config.Clients[c].ID, option.attr, value))
			case option.attr != attrOIDCRequestTokenTypesSupported && value == oidc.TokenTypeIDJAG:
				validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeIDJAGNotExchangeable, config.Clients[c].ID, option.attr, value))
			}
		}

		if len(invalid) != 0 {
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeTokenTypeNotEnabled, config.Clients[c].ID, option.attr, utils.StringJoinAnd(invalid)))
		}

		if len(duplicates) != 0 {
			validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidEntryDuplicates, config.Clients[c].ID, option.attr, utils.StringJoinAnd(duplicates)))
		}
	}

	if !te {
		return
	}

	validateOIDCClientTokenExchangeTxnToken(c, config, validator)
}

func validateOIDCClientTokenExchangeTxnToken(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	client := config.Clients[c]

	if utils.IsStringInSlice(oidc.TokenTypeTxnToken, client.SubjectTokenTypesSupported) && !client.TokenExchangeTxnTokenReplacement {
		validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeSubjectTxnTokenWithoutReplacement, client.ID, attrOIDCSubjectTokenTypesSupported, oidc.TokenTypeTxnToken, attrOIDCTokenExchangeTxnTokenReplacement))
	}

	if client.TokenExchangeTxnTokenReplacement && !config.TokenExchange.TransactionTokens.Replacement.Enabled {
		validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeReplacementNotEnabled, client.ID, attrOIDCTokenExchangeTxnTokenReplacement))
	}

	if client.TokenExchangeTxnTokenReplacement && getOIDCClientAuthorizationPolicyDefault(config, client.AuthorizationPolicy) == policyTwoFactor {
		// Only the default level is considered: the rules of a named policy depend on the subject at runtime, so a
		// policy whose default is 'one_factor' but which has 'two_factor' rules is not warned about.
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientTokenExchangeReplacementTwoFactor, client.ID, attrOIDCTokenExchangeTxnTokenReplacement, client.AuthorizationPolicy))
	}

	if utils.IsStringInSlice(oidc.TokenTypeTxnToken, client.RequestTokenTypesSupported) {
		if td := config.TokenExchange.TransactionTokens.TrustDomain; !utils.IsStringInSlice(td, client.Audience) {
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeTxnTokenAudience, client.ID, td, attrOIDCRequestTokenTypesSupported, oidc.TokenTypeTxnToken))
		}
	}
}

func getOIDCClientAuthorizationPolicyDefault(config *schema.IdentityProvidersOpenIDConnect, name string) string {
	if policy, ok := config.AuthorizationPolicies[name]; ok {
		return policy.DefaultPolicy
	}

	return name
}

func validateOIDCClientTokenExchangeDefaults(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	// Copy rather than alias: assigning the package-level slice directly would let a later append on one client's
	// configuration mutate the shared default.
	if len(config.Clients[c].SubjectTokenTypesSupported) == 0 {
		for _, value := range validOIDCClientTokenExchangeSubjectTokenTypesDefault {
			if utils.IsStringInSlice(value, config.TokenExchange.TokenTypes) {
				config.Clients[c].SubjectTokenTypesSupported = append(config.Clients[c].SubjectTokenTypesSupported, value)
			}
		}

		if len(config.Clients[c].SubjectTokenTypesSupported) == 0 {
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeSubjectTypesDefaultEmpty, config.Clients[c].ID, attrOIDCSubjectTokenTypesSupported, utils.StringJoinAnd(validOIDCClientTokenExchangeSubjectTokenTypesDefault)))
		}
	}

	if len(config.Clients[c].RequestTokenTypesSupported) == 0 {
		config.Clients[c].RequestTokenTypesSupported = []string{config.TokenExchange.DefaultRequestedTokenType}
	}

	if utils.IsStringInSlice(oidc.TokenTypeRefreshToken, config.Clients[c].RequestTokenTypesSupported) {
		if !config.Clients[c].TokenExchangeRefreshTokenAllowed {
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeRefreshTokenNotAllowed, config.Clients[c].ID, attrOIDCRequestTokenTypesSupported, oidc.TokenTypeRefreshToken, attrOIDCTokenExchangeRefreshTokenAllowed))
		}

		if !utils.IsStringInSlice(oidc.GrantTypeRefreshToken, config.Clients[c].GrantTypes) {
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeRefreshTokenWithoutGrantType, config.Clients[c].ID, attrOIDCRequestTokenTypesSupported, oidc.TokenTypeRefreshToken))
		}
	}

	switch {
	case config.Clients[c].OwnAccessTokenExchangeTargetsRestricted == nil:
		config.Clients[c].OwnAccessTokenExchangeTargetsRestricted = new(true)
	case !config.Clients[c].OwnAccessTokenExchangeAllowed:
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientTokenExchangeOptionNoEffect, config.Clients[c].ID, attrOIDCOwnAccessTokenExchangeTargetsRestricted, attrOIDCOwnAccessTokenExchangeAllowed))
	}
}

func validateOIDCClientTokenExchangeMayAct(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	mayAct := config.Clients[c].TokenExchangeMayAct

	if mayAct == nil {
		return
	}

	if mayAct.ClientID == "" && mayAct.Subject == "" {
		validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeMayActEmpty, config.Clients[c].ID, attrOIDCTokenExchangeMayAct))

		return
	}

	if mayAct.ClientID == "" {
		return
	}

	validateOIDCClientTokenExchangeReferencedClient(c, config, validator, attrOIDCTokenExchangeMayAct, mayAct.ClientID)
}

func validateOIDCClientTokenExchangeReferencedClient(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, attr, id string) {
	// Self-reference (id == config.Clients[c].ID) is permitted deliberately: a client authorizing itself is a
	// legitimate arrangement, so the lookup below does not special-case or skip the client's own ID.
	for i := range config.Clients {
		if config.Clients[i].ID != id {
			continue
		}

		if !utils.IsStringInSlice(oidc.GrantTypeTokenExchange, config.Clients[i].GrantTypes) {
			// The grant handler checks the grant types of the client PERFORMING the exchange, so a referenced
			// client without the grant type is permitted by this policy yet fails every exchange at runtime.
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeClientWithoutGrantType, config.Clients[c].ID, attr, id))
		}

		return
	}

	validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeUnknownClient, config.Clients[c].ID, attr, id))
}

func isOIDCClientTokenExchangeClientTarget(config *schema.IdentityProvidersOpenIDConnect, c int, id string) (target bool) {
	client := config.Clients[c]

	audience := oidc.NewAudienceStrategy(cmp.Or(client.AudienceStrategy, config.AudienceStrategy, schema.DefaultOpenIDConnectConfiguration.AudienceStrategy))
	if audience == nil {
		audience = oauthelia2.ExactAudienceStrategy
	}

	if audience(client.Audience, []string{id}) == nil {
		return true
	}

	resource := oidc.NewResourceStrategy(cmp.Or(client.ResourceStrategy, config.ResourceStrategy, schema.DefaultOpenIDConnectConfiguration.ResourceStrategy))
	if resource == nil {
		resource = oauthelia2.ExactResourceStrategy
	}

	return resource(client.Resource, []string{id}) == nil
}

func validateOIDCClientTokenExchangeClients(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, attr string, policies []schema.IdentityProvidersOpenIDConnectClientTokenExchangePolicy) {
	// These options are configured on the client the exchanged tokens were issued to, which does not itself perform a
	// Token Exchange, so they are not gated on this client having the Token Exchange grant type.
	if len(policies) == 0 {
		return
	}

	seen := map[string]bool{}

	for _, policy := range policies {
		// Duplicate entries for the same client are rejected here at the config level. This is deliberately
		// stricter than RegisteredClient.GetTokenExchangePermitted (internal/oidc/client.go), which composes
		// duplicate entries with union semantics as defense in depth for a RegisteredClient constructed
		// programmatically, bypassing this validator entirely.
		if seen[policy.ClientID] {
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeDuplicateClient, config.Clients[c].ID, attr, policy.ClientID))

			continue
		}

		seen[policy.ClientID] = true

		validateOIDCClientTokenExchangeReferencedClient(c, config, validator, attr, policy.ClientID)

		// The provider only accepts a token issued to another client when its granted audience or resource includes the
		// client performing the exchange, so a referenced client which this client can never be granted either for is
		// permitted by this policy yet fails every exchange at runtime.
		if policy.ClientID != config.Clients[c].ID && !isOIDCClientTokenExchangeClientTarget(config, c, policy.ClientID) {
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeClientNotInAudience, config.Clients[c].ID, attr, policy.ClientID))
		}

		invalid, duplicates := validateList(policy.RequestedTokenTypes, config.TokenExchange.TokenTypes, true)

		if len(invalid) != 0 {
			validator.Push(fmt.Errorf(errFmtOIDCClientTokenExchangeTokenTypeNotEnabled, config.Clients[c].ID, attr, utils.StringJoinAnd(invalid)))
		}

		if len(duplicates) != 0 {
			validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidEntryDuplicates, config.Clients[c].ID, attr, utils.StringJoinAnd(duplicates)))
		}
	}
}

func validateOIDCClientRedirectURIs(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, option string, uris []string, explicit bool, errDeprecatedFunc func()) {
	for _, uri := range uris {
		validateOIDCClientRedirectURI(c, config, validator, option, uri, explicit)
	}

	_, duplicates := validateList(uris, nil, true)

	if len(duplicates) != 0 {
		errDeprecatedFunc()

		validator.PushWarning(fmt.Errorf(errFmtOIDCClientInvalidEntryDuplicates, config.Clients[c].ID, option, utils.StringJoinAnd(duplicates)))
	}
}

func validateOIDCClientRedirectURI(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator, option, uri string, explicit bool) {
	client := config.Clients[c]

	if uri == oidc.RedirectURISpecialOAuth2InstalledApp {
		switch {
		case option != attrOIDCRedirectURIs:
			validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURIInstalledAppOption, client.ID, option, uri, attrOIDCRedirectURIs))
		case !client.Public:
			validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURIPublic, client.ID, option, uri))
		case client.ApplicationType == oidc.ApplicationTypeWeb:
			validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURIWebInstalledApp, client.ID, option, uri))
		}

		return
	}

	parsed, err := url.Parse(uri)

	switch {
	case err != nil:
		validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURICantBeParsed, client.ID, option, uri, err))

		return
	case !parsed.IsAbs():
		validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURIAbsolute, client.ID, option, uri))

		return
	case utils.IsStringInSlice(parsed.Scheme, validOIDCClientRedirectURIForbiddenSchemes):
		validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURIScheme, client.ID, option, uri, parsed.Scheme))

		return
	}

	if strings.Contains(uri, "#") {
		validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURIFragment, client.ID, option, uri))
	}

	validateOIDCClientRedirectURIResponseParameter(client, validator, option, uri, parsed)

	switch {
	case parsed.Scheme != schemeHTTP && parsed.Scheme != schemeHTTPS:
		validateOIDCClientRedirectURIPrivateUseScheme(client, validator, option, uri, parsed)
	case parsed.Hostname() == "":
		validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURIHost, client.ID, option, uri))
	case parsed.Scheme == schemeHTTP:
		validateOIDCClientRedirectURIHTTP(client, oidc.NewSecurityProfile(client.SecurityProfile, config.SecurityProfile), validator, option, uri, parsed, explicit)
	default:
		validateOIDCClientRedirectURIHTTPS(client, validator, option, uri, parsed)
	}
}

func validateOIDCClientRedirectURIPrivateUseScheme(client schema.IdentityProvidersOpenIDConnectClient, validator *schema.StructValidator, option, uri string, parsed *url.URL) {
	switch {
	case client.ApplicationType != oidc.ApplicationTypeWeb:
		return
	case client.Public || utils.IsStringInSlice(oidc.GrantTypeImplicit, client.GrantTypes):
		validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURIWebPrivateUseScheme, client.ID, option, uri, parsed.Scheme))
	default:
		// An application with both a server and a mobile application often uses a single confidential client for them. This
		// isn't an error as only the implicit flow is explicitly restricted to the https scheme for web clients, and as the
		// application may not support PKCE which is required of a native client.
		//
		// See: https://openid.net/specs/openid-connect-registration-1_0.html#ClientMetadata
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientRedirectURIWebConfidentialPrivateUseScheme, client.ID, option, uri, parsed.Scheme))
	}
}

func validateOIDCClientRedirectURIHTTPS(client schema.IdentityProvidersOpenIDConnectClient, validator *schema.StructValidator, option, uri string, parsed *url.URL) {
	if client.ApplicationType == oidc.ApplicationTypeWeb && utils.IsStringInSlice(oidc.GrantTypeImplicit, client.GrantTypes) && oauthelia2.IsLocalhost(parsed) {
		validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURIWebImplicitLoopback, client.ID, option, uri))
	}
}

func validateOIDCClientRedirectURIResponseParameter(client schema.IdentityProvidersOpenIDConnectClient, validator *schema.StructValidator, option, uri string, parsed *url.URL) {
	if option == attrOIDCPostLogoutRedirectURIs {
		if parsed.Query().Has(oidc.FormParameterState) {
			validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURILogoutResponseParameter, client.ID, option, uri, oidc.FormParameterState))
		}

		return
	}

	if name, found := oauthelia2.GetRedirectURIAuthorizationResponseParameter(parsed); found {
		validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURIAuthorizationResponseParameter, client.ID, option, uri, name))
	}
}

func validateOIDCClientRedirectURIHTTP(client schema.IdentityProvidersOpenIDConnectClient, profile string, validator *schema.StructValidator, option, uri string, parsed *url.URL, explicit bool) {
	native := client.ApplicationType == oidc.ApplicationTypeNative

	switch {
	case option == attrOIDCPostLogoutRedirectURIs && client.Public:
		// Unlike a redirect URI this has no exception for the loopback address of a native application.
		//
		// See: https://openid.net/specs/openid-connect-rpinitiated-1_0.html#ClientMetadata
		validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURIPublicHTTP, client.ID, option, uri))
	case !oauthelia2.IsLocalhost(parsed):
		validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURIInsecure, client.ID, option, uri))
	case client.ApplicationType == oidc.ApplicationTypeWeb:
		validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURILoopbackNotNative, client.ID, option, uri, client.ApplicationType))
	case native && profile == oidc.SecurityProfileFAPI2 && !isLoopbackIP(parsed.Hostname()):
		validator.Push(fmt.Errorf(errFmtOIDCClientRedirectURINativeLoopbackFAPI2, client.ID, option, uri, parsed.Hostname(), profile))
	case native && explicit && !isLoopbackIPLiteral(parsed.Hostname()):
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientRedirectURINativeLoopback, client.ID, option, uri, parsed.Hostname()))
	}
}

func validateOIDCClientRefreshTokenRotation(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if config.Clients[c].DisableRefreshTokenRotation && config.Clients[c].Public {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientRefreshTokenRotationPublic, config.Clients[c].ID))
	}
}

func validateOIDCClientApplicationType(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) (explicit bool) {
	explicit = config.Clients[c].ApplicationType != ""

	switch config.Clients[c].ApplicationType {
	case "":
		config.Clients[c].ApplicationType = validateOIDCClientApplicationTypeDefault(config.Clients[c])
	case oidc.ApplicationTypeWeb, oidc.ApplicationTypeNative:
		break
	default:
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue, config.Clients[c].ID, attrOIDCApplicationType, utils.StringJoinOr([]string{oidc.ApplicationTypeWeb, oidc.ApplicationTypeNative}), config.Clients[c].ApplicationType))

		return explicit
	}

	if config.Clients[c].ApplicationType == oidc.ApplicationTypeNative && utils.IsStringInSlice(oidc.GrantTypeImplicit, config.Clients[c].GrantTypes) {
		validator.Push(fmt.Errorf(errFmtOIDCClientApplicationTypeNativeImplicit, config.Clients[c].ID, utils.StringJoinAnd(config.Clients[c].ResponseTypes)))
	}

	return explicit
}

func validateOIDCClientApplicationTypeDefault(client schema.IdentityProvidersOpenIDConnectClient) (applicationType string) {
	if !client.Public || utils.IsStringInSlice(oidc.GrantTypeImplicit, client.GrantTypes) {
		return schema.DefaultOpenIDConnectClientConfiguration.ApplicationType
	}

	for _, redirectURI := range slices.Concat(client.RedirectURIs, client.PostLogoutRedirectURIs) {
		if redirectURI == oidc.RedirectURISpecialOAuth2InstalledApp {
			return oidc.ApplicationTypeNative
		}

		parsed, err := url.Parse(redirectURI)
		if err != nil || !parsed.IsAbs() {
			continue
		}

		switch parsed.Scheme {
		case schemeHTTPS:
			continue
		case schemeHTTP:
			if oauthelia2.IsLocalhost(parsed) {
				return oidc.ApplicationTypeNative
			}
		default:
			return oidc.ApplicationTypeNative
		}
	}

	return schema.DefaultOpenIDConnectClientConfiguration.ApplicationType
}

func validateOIDCClientBackChannelLogoutURI(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	uri := config.Clients[c].BackChannelLogoutURI

	if uri == "" {
		if config.Clients[c].BackChannelLogoutSessionRequired {
			validator.PushWarning(fmt.Errorf(errFmtOIDCClientBackChannelLogoutSessionRequired, config.Clients[c].ID))
		}

		return
	}

	var (
		parsed *url.URL
		err    error
	)

	if parsed, err = url.Parse(uri); err != nil {
		validator.Push(fmt.Errorf(errFmtOIDCClientBackChannelLogoutURICantBeParsed, config.Clients[c].ID, uri, err))

		return
	}

	if !parsed.IsAbs() {
		validator.Push(fmt.Errorf(errFmtOIDCClientBackChannelLogoutURIAbsolute, config.Clients[c].ID, uri))

		return
	}

	switch parsed.Scheme {
	case schemeHTTPS:
	case schemeHTTP:
		if config.Clients[c].Public {
			validator.Push(fmt.Errorf(errFmtOIDCClientBackChannelLogoutURIPublicHTTP, config.Clients[c].ID, uri))
		}
	default:
		validator.Push(fmt.Errorf(errFmtOIDCClientBackChannelLogoutURIScheme, config.Clients[c].ID, uri, parsed.Scheme))

		return
	}

	if parsed.Hostname() == "" {
		validator.Push(fmt.Errorf(errFmtOIDCClientBackChannelLogoutURIHost, config.Clients[c].ID, uri))
	} else if isOIDCSpecialUseAddressGuarded(config, parsed.Hostname()) {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientBackChannelLogoutURISpecialUseAddress, config.Clients[c].ID, uri, parsed.Hostname()))
	}

	if strings.Contains(uri, "#") {
		validator.Push(fmt.Errorf(errFmtOIDCClientBackChannelLogoutURIFragment, config.Clients[c].ID, uri))
	}

	if _, err = url.ParseQuery(parsed.RawQuery); err != nil {
		validator.Push(fmt.Errorf(errFmtOIDCClientBackChannelLogoutURIQuery, config.Clients[c].ID, uri, err))
	}
}

func isOIDCSpecialUseAddressGuarded(config *schema.IdentityProvidersOpenIDConnect, host string) bool {
	if config.SpecialUseAddressGuard.Disable {
		return false
	}

	var addrs []netip.Addr

	if strings.EqualFold(host, "localhost") {
		addrs = []netip.Addr{netip.AddrFrom4([4]byte{127, 0, 0, 1}), netip.IPv6Loopback()}
	} else if addr, err := netip.ParseAddr(host); err == nil && oauthelia2.IsSpecialUseAddress(addr) {
		addrs = []netip.Addr{addr.Unmap().WithZone("")}
	} else {
		return false
	}

	for _, addr := range addrs {
		for _, network := range config.SpecialUseAddressGuard.AllowedNetworks {
			if network != nil && network.Contains(addr.AsSlice()) {
				return false
			}
		}
	}

	return true
}

func validateOIDCClientFrontChannelLogoutURI(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	uri := config.Clients[c].FrontChannelLogoutURI

	if uri == "" {
		return
	}

	var (
		parsed *url.URL
		query  url.Values
		err    error
	)

	if parsed, err = url.Parse(uri); err != nil {
		validator.Push(fmt.Errorf(errFmtOIDCClientFrontChannelLogoutURICantBeParsed, config.Clients[c].ID, uri, err))

		return
	}

	if !parsed.IsAbs() {
		validator.Push(fmt.Errorf(errFmtOIDCClientFrontChannelLogoutURIAbsolute, config.Clients[c].ID, uri))

		return
	}

	if parsed.Scheme != schemeHTTPS {
		validator.Push(fmt.Errorf(errFmtOIDCClientFrontChannelLogoutURIScheme, config.Clients[c].ID, uri, parsed.Scheme))

		return
	}

	display := uri

	if parsed.User != nil {
		display = parsed.Redacted()

		validator.Push(fmt.Errorf(errFmtOIDCClientFrontChannelLogoutURIUserInfo, config.Clients[c].ID, display))
	}

	hostValid := validateOIDCClientFrontChannelLogoutURIHost(c, display, parsed, config, validator)

	if strings.Contains(uri, "#") {
		validator.Push(fmt.Errorf(errFmtOIDCClientFrontChannelLogoutURIFragment, config.Clients[c].ID, display))
	}

	if query, err = url.ParseQuery(parsed.RawQuery); err != nil {
		validator.Push(fmt.Errorf(errFmtOIDCClientFrontChannelLogoutURIQuery, config.Clients[c].ID, display, err))
	} else if query.Has("iss") || query.Has("sid") {
		validator.Push(fmt.Errorf(errFmtOIDCClientFrontChannelLogoutURIReservedParameters, config.Clients[c].ID, display))
	}

	if hostValid && !oidcClientURIMatchesAnyOrigin(parsed, config.Clients[c].RedirectURIs) {
		validator.Push(fmt.Errorf(errFmtOIDCClientFrontChannelLogoutURIOrigin, config.Clients[c].ID, display))
	}
}

func validateOIDCClientFrontChannelLogoutURIHost(c int, uri string, parsed *url.URL, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) (valid bool) {
	host := parsed.Hostname()

	if net.ParseIP(host) == nil {
		ascii, err := idna.Lookup.ToASCII(host)
		if err != nil {
			validator.Push(fmt.Errorf(errFmtOIDCClientFrontChannelLogoutURIHostInvalid, config.Clients[c].ID, uri, host, err))

			return false
		}

		host = ascii
	}

	switch {
	case host == "":
		validator.Push(fmt.Errorf(errFmtOIDCClientFrontChannelLogoutURIHost, config.Clients[c].ID, uri))

		return false
	case net.ParseIP(host) != nil || oidc.HostEndsInNumber(host):
		validator.Push(fmt.Errorf(errFmtOIDCClientFrontChannelLogoutURIIPAddress, config.Clients[c].ID, uri, host))

		return false
	default:
		return true
	}
}

func oidcClientURIMatchesAnyOrigin(target *url.URL, candidates []string) bool {
	origin, ok := oidcClientURIOrigin(target)
	if !ok {
		return false
	}

	for _, candidate := range candidates {
		parsed, err := url.Parse(candidate)
		if err != nil {
			continue
		}

		if other, ok := oidcClientURIOrigin(parsed); ok && other == origin {
			return true
		}
	}

	return false
}

func oidcClientURIOrigin(u *url.URL) (origin string, ok bool) {
	host, err := idna.Lookup.ToASCII(u.Hostname())
	if err != nil {
		return "", false
	}

	port := u.Port()

	if port == "" && strings.EqualFold(u.Scheme, schemeHTTPS) {
		port = "443"
	}

	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(host) + ":" + port, true
}

func validateOIDCClientRequestURIs(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	var (
		parsedRequestURI *url.URL
		err              error
	)

	for _, requestURI := range config.Clients[c].RequestURIs {
		if parsedRequestURI, err = url.Parse(requestURI); err != nil {
			validator.Push(fmt.Errorf(errFmtOIDCClientRequestURICantBeParsed, config.Clients[c].ID, requestURI, err))
			continue
		}

		if !parsedRequestURI.IsAbs() {
			validator.Push(fmt.Errorf(errFmtOIDCClientRequestURINotAbsolute, config.Clients[c].ID, requestURI))
		} else if parsedRequestURI.Scheme != schemeHTTPS {
			validator.Push(fmt.Errorf(errFmtOIDCClientRequestURIInvalidScheme, config.Clients[c].ID, requestURI, parsedRequestURI.Scheme))
		}
	}

	_, duplicates := validateList(config.Clients[c].RequestURIs, nil, true)

	if len(duplicates) != 0 {
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEntryDuplicates, config.Clients[c].ID, attrOIDCRequestURIs, utils.StringJoinAnd(duplicates)))
	}
}

func validateOIDCClientResource(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	var (
		parsedResource *url.URL
		err            error
	)

	for _, resource := range config.Clients[c].Resource {
		if parsedResource, err = url.Parse(resource); err != nil {
			validator.Push(fmt.Errorf(errFmtOIDCClientResourceCantBeParsed, config.Clients[c].ID, resource, err))
			continue
		}

		if !parsedResource.IsAbs() {
			validator.Push(fmt.Errorf(errFmtOIDCClientResourceNotAbsolute, config.Clients[c].ID, resource))
		}

		if strings.Contains(resource, "#") {
			validator.Push(fmt.Errorf(errFmtOIDCClientResourceFragment, config.Clients[c].ID, resource))
		}
	}

	_, duplicates := validateList(config.Clients[c].Resource, nil, true)

	if len(duplicates) != 0 {
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEntryDuplicates, config.Clients[c].ID, attrOIDCResource, utils.StringJoinAnd(duplicates)))
	}
}

func validateOIDCClientImplicitWildcards(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	audienceStrategy := config.Clients[c].AudienceStrategy
	if audienceStrategy == "" {
		audienceStrategy = config.AudienceStrategy
	}

	if audienceStrategy == oidc.StrategyWildcard && config.Clients[c].RequestedAudienceMode == oidc.ClientRequestedAudienceModeImplicit.String() {
		if wildcards := validateOIDCClientWildcardValues(config.Clients[c].Audience); len(wildcards) != 0 {
			validator.Push(fmt.Errorf(errFmtOIDCClientImplicitWildcard, config.Clients[c].ID, attrOIDCAudience, attrOIDCRequestedAudienceMode, attrOIDCAudienceStrategy, utils.StringJoinAnd(wildcards)))
		}
	}

	resourceStrategy := config.Clients[c].ResourceStrategy
	if resourceStrategy == "" {
		resourceStrategy = config.ResourceStrategy
	}

	if resourceStrategy == oidc.StrategyWildcard && config.Clients[c].RequestedResourceMode == oidc.ClientRequestedResourceModeImplicit.String() {
		if wildcards := validateOIDCClientWildcardValues(config.Clients[c].Resource); len(wildcards) != 0 {
			validator.Push(fmt.Errorf(errFmtOIDCClientImplicitWildcard, config.Clients[c].ID, attrOIDCResource, attrOIDCRequestedResourceMode, attrOIDCResourceStrategy, utils.StringJoinAnd(wildcards)))
		}
	}
}

func validateOIDCClientWildcardValues(values []string) (wildcards []string) {
	for _, value := range values {
		if strings.HasSuffix(value, "/*") {
			wildcards = append(wildcards, value)
		}
	}

	return wildcards
}

func validateOIDCClientIntrospectionAudience(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	for i, audience := range config.Clients[c].IntrospectionAudience {
		if audience == "" {
			validator.Push(fmt.Errorf(errFmtOIDCClientEmptyEntry, config.Clients[c].ID, attrOIDCIntrospectionAudience, i))
		}
	}

	_, duplicates := validateList(config.Clients[c].IntrospectionAudience, nil, true)

	if len(duplicates) != 0 {
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEntryDuplicates, config.Clients[c].ID, attrOIDCIntrospectionAudience, utils.StringJoinAnd(duplicates)))
	}
}

//nolint:gocyclo
func validateOIDCClientEndpointAuth(c int, config *schema.IdentityProvidersOpenIDConnect, keyMethod, valueMethod, keyAlg, valueAlg string, validator *schema.StructValidator) (method, alg string, secretConfidential, secretPublic bool) {
	implicit := isOIDCClientImplicitFlowOnly(c, config)

	if config.Clients[c].Secret.Valid() {
		config.Clients[c].Discovery.ClientSecretPlainText = config.Clients[c].Secret.IsPlainText()
	}

	switch {
	case valueMethod == "":
		if config.Clients[c].Public {
			valueMethod = oidc.ClientAuthMethodNone
		} else {
			valueMethod = oidc.ClientAuthMethodClientSecretBasic
		}
	case !utils.IsStringInSlice(valueMethod, validOIDCClientTokenEndpointAuthMethods):
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue,
			config.Clients[c].ID, keyMethod, utils.StringJoinOr(validOIDCClientTokenEndpointAuthMethods), valueMethod))

		return valueMethod, valueAlg, secretConfidential, secretPublic
	case valueMethod == oidc.ClientAuthMethodNone && !config.Clients[c].Public && !implicit:
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEndpointAuthMethod,
			config.Clients[c].ID, keyMethod, utils.StringJoinOr(validOIDCClientTokenEndpointAuthMethodsConfidential), utils.StringJoinAnd(validOIDCClientResponseTypesImplicitFlow), valueMethod))
	case valueMethod != oidc.ClientAuthMethodNone && config.Clients[c].Public:
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEndpointAuthMethodPublic,
			config.Clients[c].ID, keyMethod, valueMethod))
	}

	secret := false

	switch valueMethod {
	case oidc.ClientAuthMethodClientSecretJWT:
		valueAlg = validateOIDCClientEndpointAuthClientSecretJWT(c, config, keyMethod, valueMethod, keyAlg, valueAlg, validator)

		secret = true
	case oidc.ClientAuthMethodClientSecretPost, oidc.ClientAuthMethodClientSecretBasic:
		secret = true
	case oidc.ClientAuthMethodPrivateKeyJWT:
		validateOIDCClientEndpointAuthPublicKeyJWT(c, config, keyMethod, valueMethod, keyAlg, valueAlg, validator)
	}

	if secret {
		if config.Clients[c].Public {
			return valueMethod, valueAlg, secretConfidential, secretPublic
		}

		if !config.Clients[c].Secret.Valid() {
			secretConfidential = true
		} else if valueMethod == oidc.ClientAuthMethodClientSecretJWT {
			config.Clients[c].Discovery.RequestObjectSymmetricSigEncAlg = true

			if !config.Clients[c].Discovery.ClientSecretPlainText {
				validator.Push(fmt.Errorf(errFmtOIDCClientInvalidSecretNotPlainText, config.Clients[c].ID, keyMethod, oidc.ClientAuthMethodClientSecretJWT))
			}
		}
	} else if config.Clients[c].Secret != nil {
		if config.Clients[c].Public {
			secretPublic = true
		} else {
			validator.Push(fmt.Errorf(errFmtOIDCClientPublicInvalidSecretClientAuthMethod, config.Clients[c].ID, keyMethod, valueMethod))
		}
	}

	return valueMethod, valueAlg, secretConfidential, secretPublic
}

func validateOIDCClientEndpointAuthClientSecretJWT(c int, config *schema.IdentityProvidersOpenIDConnect, keyMethod, valueMethod, keyAlg, valueAlg string, validator *schema.StructValidator) (alg string) {
	switch {
	case valueAlg == "":
		valueAlg = oidc.SigningAlgHMACUsingSHA256
	case !utils.IsStringInSlice(valueAlg, validOIDCClientTokenEndpointAuthSigAlgsClientSecretJWT):
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEndpointAuthSigAlg, config.Clients[c].ID, keyAlg, utils.StringJoinOr(validOIDCClientTokenEndpointAuthSigAlgsClientSecretJWT), keyMethod, valueMethod))
	}

	return valueAlg
}

func validateOIDCClientEndpointAuthPublicKeyJWT(c int, config *schema.IdentityProvidersOpenIDConnect, keyMethod, valueMethod, keyAlg, valueAlg string, validator *schema.StructValidator) {
	switch {
	case valueAlg == "":
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEndpointAuthSigAlgMissingPrivateKeyJWT, config.Clients[c].ID, keyAlg, keyMethod))
	case !utils.IsStringInSlice(valueAlg, validOIDCIssuerJWKSigningAlgs):
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEndpointAuthSigAlg, config.Clients[c].ID, keyAlg, utils.StringJoinOr(validOIDCIssuerJWKSigningAlgs), keyMethod, valueMethod))
	}

	if valueAlg == oidc.SigningAlgEdDSA {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientSigAlgDeprecated, config.Clients[c].ID, keyAlg, oidc.SigningAlgEdDSA, oidc.SigningAlgEd25519))
	}

	if config.Clients[c].JSONWebKeysURI == nil {
		switch {
		case len(config.Clients[c].JSONWebKeys) == 0:
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidPublicKeysPrivateKeyJWT, config.Clients[c].ID, keyMethod))
		case len(config.Clients[c].Discovery.RequestObjectSigningAlgs) == 0:
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidPublicKeysPrivateKeyJWTNoSigKeys, config.Clients[c].ID, keyMethod))
		case valueAlg != "" && !utils.IsStringInSlice(valueAlg, config.Clients[c].Discovery.RequestObjectSigningAlgs):
			validator.Push(fmt.Errorf(errFmtOIDCClientInvalidEndpointAuthSigAlgReg, config.Clients[c].ID, keyAlg, utils.StringJoinOr(config.Clients[c].Discovery.RequestObjectSigningAlgs), keyMethod, valueMethod))
		}
	}
}

func validateOIDDClientSigningAlgs(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if config.Clients[c].Secret.Valid() {
		config.Clients[c].Discovery.ClientSecretPlainText = config.Clients[c].Secret.IsPlainText()
	}

	config.Clients[c].AuthorizationSignedResponseAlg, config.Clients[c].AuthorizationSignedResponseKeyID = validateOIDDClientSigningAlg(c, config, config.Clients[c].AuthorizationSignedResponseAlg, schema.DefaultOpenIDConnectClientConfiguration.AuthorizationSignedResponseAlg, config.Clients[c].AuthorizationSignedResponseKeyID, attrOIDCAuthorizationPrefix, validator)
	config.Clients[c].IDTokenSignedResponseAlg, config.Clients[c].IDTokenSignedResponseKeyID = validateOIDDClientSigningAlg(c, config, config.Clients[c].IDTokenSignedResponseAlg, schema.DefaultOpenIDConnectClientConfiguration.IDTokenSignedResponseAlg, config.Clients[c].IDTokenSignedResponseKeyID, attrOIDCIDTokenPrefix, validator)
	config.Clients[c].AccessTokenSignedResponseAlg, config.Clients[c].AccessTokenSignedResponseKeyID = validateOIDDClientSigningAlg(c, config, config.Clients[c].AccessTokenSignedResponseAlg, schema.DefaultOpenIDConnectClientConfiguration.AccessTokenSignedResponseAlg, config.Clients[c].AccessTokenSignedResponseKeyID, attrOIDCAccessTokenPrefix, validator)
	config.Clients[c].UserinfoSignedResponseAlg, config.Clients[c].UserinfoSignedResponseKeyID = validateOIDDClientSigningAlg(c, config, config.Clients[c].UserinfoSignedResponseAlg, schema.DefaultOpenIDConnectClientConfiguration.UserinfoSignedResponseAlg, config.Clients[c].UserinfoSignedResponseKeyID, attrOIDCUserinfoPrefix, validator)
	config.Clients[c].IntrospectionSignedResponseAlg, config.Clients[c].IntrospectionSignedResponseKeyID = validateOIDDClientSigningAlg(c, config, config.Clients[c].IntrospectionSignedResponseAlg, schema.DefaultOpenIDConnectClientConfiguration.IntrospectionSignedResponseAlg, config.Clients[c].IntrospectionSignedResponseKeyID, attrOIDCIntrospectionPrefix, validator)

	validateOIDCClientAccessTokenJWTAudience(c, config, validator)
}

func validateOIDCClientAccessTokenJWTAudience(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	switch config.Clients[c].AccessTokenSignedResponseAlg {
	case "", oidc.SigningAlgNone:
		return
	}

	if len(config.Clients[c].Audience) != 0 {
		return
	}

	validator.PushWarning(fmt.Errorf(errFmtOIDCClientAccessTokenJWTNoAudience, config.Clients[c].ID, config.Clients[c].AccessTokenSignedResponseAlg))
}

func validateOIDDClientSigningAlg(c int, config *schema.IdentityProvidersOpenIDConnect, alg, defaultAlg, kid, attribute string, validator *schema.StructValidator) (outAlg, outKID string) {
	outAlg, outKID = validateOIDCAlgKIDDefault(config, alg, kid, defaultAlg)

	key := fmt.Sprintf("%s_signed_response_alg", attribute)

	if outAlg == oidc.SigningAlgEdDSA {
		validator.PushWarning(fmt.Errorf(errFmtOIDCClientSigAlgDeprecated, config.Clients[c].ID, key, oidc.SigningAlgEdDSA, oidc.SigningAlgEd25519))
	}

	if !config.Discovery.JWTResponseAccessTokens && attribute == attrOIDCAccessTokenPrefix {
		switch outAlg {
		case "", oidc.SigningAlgNone:
			break
		default:
			config.Discovery.JWTResponseAccessTokens = true
		}
	}

	switch outKID {
	case "":
		switch outAlg {
		case "", oidc.SigningAlgRSAUsingSHA256:
			break
		case oidc.SigningAlgNone:
			switch attribute {
			case attrOIDCIDTokenPrefix, attrOIDCAuthorizationPrefix:
				validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue,
					config.Clients[c].ID, key, utils.StringJoinOr(config.Discovery.ResponseObjectSigningAlgs), outAlg))
			}
		default:
			if jwt.IsSignedJWTClientSecretAlgStr(outAlg) {
				config.Clients[c].Discovery.ResponseObjectSymmetricSigEncAlg = true

				if !config.Clients[c].Discovery.ClientSecretPlainText {
					validator.Push(fmt.Errorf(errFmtOIDCClientInvalidSecretNotPlainText, config.Clients[c].ID, key, outAlg))
				}

				break
			}

			if !utils.IsStringInSlice(outAlg, config.Discovery.ResponseObjectSigningAlgs) {
				if attribute == attrOIDCIDTokenPrefix {
					validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue,
						config.Clients[c].ID, key, utils.StringJoinOr(config.Discovery.ResponseObjectSigningAlgs), outAlg))
				} else {
					validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue,
						config.Clients[c].ID, key, utils.StringJoinOr(append(config.Discovery.ResponseObjectSigningAlgs, oidc.SigningAlgNone)), outAlg))
				}
			}
		}
	default:
		outAlg = validateOIDDClientSigningAlgKeyID(c, config, alg, outAlg, outKID, attribute, validator)
	}

	return
}

func validateOIDDClientSigningAlgKeyID(c int, config *schema.IdentityProvidersOpenIDConnect, alg, outAlg, kid, attribute string, validator *schema.StructValidator) string {
	keyKID := fmt.Sprintf("%s_signed_response_key_id", attribute)

	if !utils.IsStringInSlice(kid, config.Discovery.ResponseObjectSigningKeyIDs) {
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue,
			config.Clients[c].ID, keyKID, utils.StringJoinOr(config.Discovery.ResponseObjectSigningKeyIDs), kid))

		return outAlg
	}

	outAlg = getResponseObjectAlgFromKID(config, kid, outAlg)

	if alg != "" && alg != outAlg {
		validator.Push(fmt.Errorf(errFmtOIDCClientSigAlgKeyIDMismatch, config.Clients[c].ID, fmt.Sprintf("%s_signed_response_alg", attribute), outAlg, keyKID, kid, alg))
	}

	return outAlg
}

func validateOIDDClientEncryptionAlgs(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if config.Clients[c].Secret.Valid() {
		config.Clients[c].Discovery.ClientSecretPlainText = config.Clients[c].Secret.IsPlainText()
	}

	config.Clients[c].AuthorizationEncryptedResponseEnc = validateOIDDClientEncryptionAlg(c, config, config.Clients[c].AuthorizationEncryptedResponseAlg, config.Clients[c].AuthorizationSignedResponseAlg, config.Clients[c].AuthorizationEncryptedResponseEnc, config.Clients[c].AuthorizationEncryptedResponseKeyID, attrOIDCAuthorizationPrefix, validator)
	config.Clients[c].IDTokenEncryptedResponseEnc = validateOIDDClientEncryptionAlg(c, config, config.Clients[c].IDTokenEncryptedResponseAlg, config.Clients[c].IDTokenSignedResponseAlg, config.Clients[c].IDTokenEncryptedResponseEnc, config.Clients[c].IDTokenEncryptedResponseKeyID, attrOIDCIDTokenPrefix, validator)
	config.Clients[c].AccessTokenEncryptedResponseEnc = validateOIDDClientEncryptionAlg(c, config, config.Clients[c].AccessTokenEncryptedResponseAlg, config.Clients[c].AccessTokenSignedResponseAlg, config.Clients[c].AccessTokenEncryptedResponseEnc, config.Clients[c].AccessTokenEncryptedResponseKeyID, attrOIDCAccessTokenPrefix, validator)
	config.Clients[c].UserinfoEncryptedResponseEnc = validateOIDDClientEncryptionAlg(c, config, config.Clients[c].UserinfoEncryptedResponseAlg, config.Clients[c].UserinfoSignedResponseAlg, config.Clients[c].UserinfoEncryptedResponseEnc, config.Clients[c].UserinfoEncryptedResponseKeyID, attrOIDCUserinfoPrefix, validator)
	config.Clients[c].IntrospectionEncryptedResponseEnc = validateOIDDClientEncryptionAlg(c, config, config.Clients[c].IntrospectionEncryptedResponseAlg, config.Clients[c].IntrospectionSignedResponseAlg, config.Clients[c].IntrospectionEncryptedResponseEnc, config.Clients[c].IntrospectionEncryptedResponseKeyID, attrOIDCIntrospectionPrefix, validator)
}

func validateOIDCClientEncryptionKeys(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	if config.Clients[c].JSONWebKeysURI != nil || len(config.Clients[c].JSONWebKeys) == 0 {
		return
	}

	values := []struct {
		attribute, alg, kid string
	}{
		{attrOIDCAuthorizationPrefix, config.Clients[c].AuthorizationEncryptedResponseAlg, config.Clients[c].AuthorizationEncryptedResponseKeyID},
		{attrOIDCIDTokenPrefix, config.Clients[c].IDTokenEncryptedResponseAlg, config.Clients[c].IDTokenEncryptedResponseKeyID},
		{attrOIDCAccessTokenPrefix, config.Clients[c].AccessTokenEncryptedResponseAlg, config.Clients[c].AccessTokenEncryptedResponseKeyID},
		{attrOIDCUserinfoPrefix, config.Clients[c].UserinfoEncryptedResponseAlg, config.Clients[c].UserinfoEncryptedResponseKeyID},
		{attrOIDCIntrospectionPrefix, config.Clients[c].IntrospectionEncryptedResponseAlg, config.Clients[c].IntrospectionEncryptedResponseKeyID},
	}

	for _, value := range values {
		if jwt.IsNoneAlg(value.alg) || jwt.IsEncryptedJWTClientSecretAlgStr(value.alg) || !utils.IsStringInSlice(value.alg, validOIDCClientJWKPublicKeyEncryptionAlgs) {
			continue
		}

		if validateOIDCClientEncryptionKeysHasKey(c, config, value.alg, value.kid) {
			continue
		}

		if value.kid == "" {
			validator.Push(fmt.Errorf(errFmtOIDCClientEncryptionKeyMissing, config.Clients[c].ID, value.attribute, value.alg, value.alg))
		} else {
			validator.Push(fmt.Errorf(errFmtOIDCClientEncryptionKeyMissingKeyID, config.Clients[c].ID, value.attribute, value.alg, value.alg, value.kid))
		}
	}
}

func validateOIDCClientEncryptionKeysHasKey(c int, config *schema.IdentityProvidersOpenIDConnect, alg, kid string) bool {
	for _, jwk := range config.Clients[c].JSONWebKeys {
		if jwk.Use == oidc.KeyUseEncryption && jwk.Algorithm == alg && (kid == "" || jwk.KeyID == kid) {
			return true
		}
	}

	return false
}

func validateOIDDClientEncryptionAlg(c int, config *schema.IdentityProvidersOpenIDConnect, alg, sigAlg, enc, kid, attribute string, validator *schema.StructValidator) (outEnc string) {
	outEnc = enc

	if len(kid) == 0 && jwt.IsNoneAlg(alg) {
		return
	}

	key := fmt.Sprintf("%s_encrypted_response_alg", attribute)

	if !utils.IsStringInSlice(alg, validOIDCClientJWKEncryptionKeyAlgs) {
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue,
			config.Clients[c].ID, key, utils.StringJoinOr(validOIDCClientJWKEncryptionKeyAlgs), alg))
	} else {
		if alg == oidc.EncryptionAlgRSA15 && !config.EnableRSA15KeyManagement {
			validator.Push(fmt.Errorf(errFmtOIDCClientRSA15NotEnabled, config.Clients[c].ID, key, alg))
		}

		if jwt.IsEncryptedJWTClientSecretAlgStr(alg) {
			config.Clients[c].Discovery.ResponseObjectSymmetricSigEncAlg = true

			if !config.Clients[c].Discovery.ClientSecretPlainText {
				validator.Push(fmt.Errorf(errFmtOIDCClientInvalidSecretNotPlainText, config.Clients[c].ID, key, alg))
			}
		}

		if !jwt.IsEncryptedJWTClientSecretAlgStr(alg) && config.Clients[c].JSONWebKeysURI == nil && len(config.Clients[c].JSONWebKeys) == 0 {
			validator.Push(fmt.Errorf(errFmtOIDCClientOption+"'jwks_uri' or 'jwks' must be configured when '%s_encrypted_response_alg' is set to '%s'", config.Clients[c].ID, attribute, alg))
		}

		if jwt.IsNoneAlg(sigAlg) {
			validator.Push(fmt.Errorf(errFmtOIDCClientOption+"'%s_encrypted_response_alg' must either not be configured or set to 'none' if '%s_signed_response_alg' is set to '%s'", config.Clients[c].ID, attribute, attribute, sigAlg))
		}
	}

	if len(outEnc) == 0 {
		outEnc = oidc.EncryptionEncA128CBCHS256
	}

	if !utils.IsStringInSlice(outEnc, validOIDCClientJWKContentEncryptionAlgs) {
		validator.Push(fmt.Errorf(errFmtOIDCClientInvalidValue,
			config.Clients[c].ID, fmt.Sprintf("%s_encrypted_response_enc", attribute), utils.StringJoinOr(validOIDCClientJWKContentEncryptionAlgs), outEnc))
	}

	return
}

func validateOIDCAlgKIDDefault(config *schema.IdentityProvidersOpenIDConnect, algCurrent, kidCurrent, algDefault string) (alg, kid string) {
	alg, kid = algCurrent, kidCurrent

	switch balg, bkid := len(alg) != 0, len(kid) != 0; {
	case balg && bkid:
		return
	case !balg && !bkid:
		if algDefault == "" {
			return
		}

		alg = algDefault
	}

	switch balg, bkid := len(alg) != 0, len(kid) != 0; {
	case !balg && !bkid:
		return
	case !bkid:
		for _, jwk := range config.JSONWebKeys {
			if alg == jwk.Algorithm {
				kid = jwk.KeyID

				return
			}
		}
	case !balg:
		for _, jwk := range config.JSONWebKeys {
			if kid == jwk.KeyID {
				alg = jwk.Algorithm

				return
			}
		}
	}

	return
}

func validateOIDCMTLS(config *schema.Configuration, validator *schema.StructValidator) {
	mtls := config.IdentityProviders.OIDC.MTLS

	validateOIDCMTLSOptions(config, validator)

	if !mtls.Enabled {
		if len(mtls.EndpointAliases) != 0 {
			validator.Push(errors.New(errFmtOIDCProviderMTLSAliasRequiresEnabled))
		}

		return
	}

	if config.IdentityProviders.OIDC.DPoP.Enforced && mtls.Enforced {
		validator.Push(errors.New(errFmtOIDCProviderMTLSEnforcedDPoPEnforced))
	}

	validateOIDCMTLSImplementation(config, validator)

	if !isOIDCMTLSTLSClientAuthAvailable(config) {
		validator.PushWarning(errors.New(errFmtOIDCProviderMTLSNoTrustAnchors))

		for _, client := range config.IdentityProviders.OIDC.Clients {
			for _, attr := range []struct{ key, method string }{
				{attrOIDCTokenAuthMethod, client.TokenEndpointAuthMethod},
				{attrOIDCRevocationAuthMethod, client.RevocationEndpointAuthMethod},
				{attrOIDCIntrospectionAuthMethod, client.IntrospectionEndpointAuthMethod},
			} {
				if attr.method == oidc.ClientAuthMethodTLSClientAuth {
					validator.Push(fmt.Errorf(errFmtOIDCClientMTLSUnavailable, client.ID, attr.key))
				}
			}
		}
	}

	validateOIDCMTLSEndpointAliases(config, validator)
}

func validateOIDCMTLSOptions(config *schema.Configuration, validator *schema.StructValidator) {
	mtls := config.IdentityProviders.OIDC.MTLS

	if mtls.Enabled {
		return
	}

	if mtls.Enforced {
		validator.Push(fmt.Errorf(errFmtOIDCProviderMTLSOptionRequiresEnabled, "enforced"))
	}

	if mtls.StrictRefreshTokenBinding {
		validator.Push(fmt.Errorf(errFmtOIDCProviderMTLSOptionRequiresEnabled, "strict_refresh_token_binding"))
	}

	if _, ok := schema.MTLSImplementations[mtls.Implementation]; mtls.Implementation != "" && !ok {
		validator.Push(fmt.Errorf(errFmtOIDCProviderMTLSImplementation, utils.StringJoinOr(validOIDCMTLSImplementations), mtls.Implementation))
	}
}

func validateOIDCMTLSImplementation(config *schema.Configuration, validator *schema.StructValidator) {
	implementation := config.IdentityProviders.OIDC.MTLS.Implementation

	if implementation == "" {
		if !isServerTLSServed(config) || config.Server.TLS.ClientAuthentication == schema.ServerTLSClientAuthenticationRequire {
			validator.Push(errors.New(errFmtOIDCProviderMTLSConnectionMode))
		}

		return
	}

	if _, ok := schema.MTLSImplementations[implementation]; !ok {
		validator.Push(fmt.Errorf(errFmtOIDCProviderMTLSImplementation, utils.StringJoinOr(validOIDCMTLSImplementations), implementation))

		return
	}

	if !config.Server.Headers.TrustedProxies.Enable {
		validator.Push(errors.New(errFmtOIDCProviderMTLSImplementationProxies))
	}

	if len(config.Server.Headers.TrustedProxies.Networks) == 0 && (config.Server.Address == nil || !config.Server.Address.IsUnixDomainSocket()) {
		validator.Push(errors.New(errFmtOIDCProviderMTLSImplementationNetworks))
	}
}

func isServerTLSServed(config *schema.Configuration) bool {
	return config.Server.TLS.Certificate != "" && config.Server.TLS.Key != ""
}

func isOIDCMTLSTLSClientAuthAvailable(config *schema.Configuration) bool {
	mtls := config.IdentityProviders.OIDC.MTLS

	if mtls.TrustAnchors.HasCertificates() {
		return true
	}

	return mtls.Implementation == "" && isServerTLSServed(config) &&
		config.Server.TLS.ClientAuthentication == schema.ServerTLSClientAuthenticationVerifyIfGiven &&
		len(config.Server.TLS.ClientCertificates) != 0
}

func validateOIDCMTLSEndpointAliases(config *schema.Configuration, validator *schema.StructValidator) {
	var (
		issuers = make([]string, 0, len(config.Session.Cookies))
		hosts   = make([]string, 0, len(config.Session.Cookies))
		seen    = map[string]bool{}
	)

	for _, cookie := range config.Session.Cookies {
		if cookie.AutheliaURL == nil {
			continue
		}

		issuers = append(issuers, normalizeOIDCMTLSURL(cookie.AutheliaURL))
		hosts = append(hosts, strings.ToLower(cookie.AutheliaURL.Host))
	}

	for i, alias := range config.IdentityProviders.OIDC.MTLS.EndpointAliases {
		n := i + 1

		issuerValid := isOIDCMTLSURLAbsoluteHTTPS(alias.Issuer)
		urlValid := isOIDCMTLSURLAbsoluteHTTPS(alias.URL)

		if !issuerValid {
			validator.Push(fmt.Errorf(errFmtOIDCProviderMTLSAliasOption, n, "issuer", stringOIDCMTLSURL(alias.Issuer)))
		} else if !utils.IsStringInSlice(normalizeOIDCMTLSURL(alias.Issuer), issuers) {
			validator.Push(fmt.Errorf(errFmtOIDCProviderMTLSAliasIssuerUnknown, n, alias.Issuer.String()))
		}

		if !urlValid {
			validator.Push(fmt.Errorf(errFmtOIDCProviderMTLSAliasOption, n, "url", stringOIDCMTLSURL(alias.URL)))

			continue
		}

		if utils.IsStringInSlice(strings.ToLower(alias.URL.Host), hosts) {
			validator.Push(fmt.Errorf(errFmtOIDCProviderMTLSAliasURLHost, n, alias.URL.String()))
		}

		if path := strings.Trim(alias.URL.Path, "/"); path != "" {
			validator.Push(fmt.Errorf(errFmtOIDCProviderMTLSAliasURLPath, n, alias.URL.String()))
		}

		key := normalizeOIDCMTLSURL(alias.URL)

		if seen[key] {
			validator.Push(fmt.Errorf(errFmtOIDCProviderMTLSAliasURLDuplicate, n, alias.URL.String()))
		}

		seen[key] = true
	}
}

func isOIDCMTLSURLAbsoluteHTTPS(u *url.URL) bool {
	return u != nil && u.IsAbs() && strings.EqualFold(u.Scheme, schemeHTTPS) && u.Host != ""
}

func stringOIDCMTLSURL(u *url.URL) string {
	if u == nil {
		return ""
	}

	return u.String()
}

func normalizeOIDCMTLSURL(u *url.URL) string {
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host) + strings.TrimRight(u.Path, "/")
}

func validateOIDCClientMTLS(c int, config *schema.IdentityProvidersOpenIDConnect, validator *schema.StructValidator) {
	client := config.Clients[c]

	var (
		tlsKey, selfKey string
		bound           = client.TLSClientCertificateBoundAccessTokens
	)

	for _, attr := range []struct{ key, method string }{
		{attrOIDCTokenAuthMethod, client.TokenEndpointAuthMethod},
		{attrOIDCRevocationAuthMethod, client.RevocationEndpointAuthMethod},
		{attrOIDCIntrospectionAuthMethod, client.IntrospectionEndpointAuthMethod},
	} {
		switch attr.method {
		case oidc.ClientAuthMethodTLSClientAuth:
			if tlsKey == "" {
				tlsKey = attr.key
			}
		case oidc.ClientAuthMethodSelfSignedTLSClientAuth:
			if selfKey == "" {
				selfKey = attr.key
			}
		default:
			continue
		}

		if !config.MTLS.Enabled {
			validator.Push(fmt.Errorf(errFmtOIDCClientMTLSOptionRequiresEnabled, client.ID, attr.key))
		}
	}

	if bound && !config.MTLS.Enabled {
		validator.Push(fmt.Errorf(errFmtOIDCClientMTLSOptionRequiresEnabled, client.ID, "tls_client_certificate_bound_access_tokens"))
	}

	if tlsKey != "" {
		validateOIDCClientMTLSSubject(client, tlsKey, validator)
	}

	if selfKey != "" {
		validateOIDCClientMTLSSelfSigned(client, validator)
	}
}

func validateOIDCClientMTLSSubject(client schema.IdentityProvidersOpenIDConnectClient, key string, validator *schema.StructValidator) {
	var count int

	for _, v := range []string{client.TLSClientAuthSubjectDN, client.TLSClientAuthSANDNS, client.TLSClientAuthSANURI, client.TLSClientAuthSANIP, client.TLSClientAuthSANEmail} {
		if v != "" {
			count++
		}
	}

	if count != 1 {
		validator.Push(fmt.Errorf(errFmtOIDCClientMTLSSubjectCount, client.ID, key, count))
	}

	if client.TLSClientAuthSubjectDN != "" {
		if strings.TrimSpace(client.TLSClientAuthSubjectDN) == "" || !oauthelia2.EqualDistinguishedNames(client.TLSClientAuthSubjectDN, client.TLSClientAuthSubjectDN) {
			validator.Push(fmt.Errorf(errFmtOIDCClientMTLSSubjectDN, client.ID, client.TLSClientAuthSubjectDN))
		}
	}

	if client.TLSClientAuthSANIP != "" && net.ParseIP(client.TLSClientAuthSANIP) == nil {
		validator.Push(fmt.Errorf(errFmtOIDCClientMTLSSubjectIP, client.ID, client.TLSClientAuthSANIP))
	}

	if client.TLSClientAuthSANURI != "" {
		if u, err := url.Parse(client.TLSClientAuthSANURI); err != nil || !u.IsAbs() {
			validator.Push(fmt.Errorf(errFmtOIDCClientMTLSSubjectURI, client.ID, client.TLSClientAuthSANURI))
		}
	}
}

func validateOIDCClientMTLSSelfSigned(client schema.IdentityProvidersOpenIDConnectClient, validator *schema.StructValidator) {
	switch {
	case client.JSONWebKeysURI != nil:
		return
	case len(client.JSONWebKeys) == 0:
		validator.Push(fmt.Errorf(errFmtOIDCClientMTLSSelfSignedNoKeys, client.ID))
	default:
		for _, jwk := range client.JSONWebKeys {
			if jwk.CertificateChain.HasCertificates() {
				return
			}
		}

		validator.Push(fmt.Errorf(errFmtOIDCClientMTLSSelfSignedNoCerts, client.ID))
	}
}
