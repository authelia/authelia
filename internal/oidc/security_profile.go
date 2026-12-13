// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"

	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/compose"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/storage"
)

// NewSecurityProfile returns the security profile a client is held to given the value configured for the client and the
// value configured for the provider. A client value overrides the provider value, and an empty value is none.
func NewSecurityProfile(client, provider string) (profile string) {
	switch {
	case client != "":
		return client
	case provider != "":
		return provider
	default:
		return SecurityProfileNone
	}
}

// ValidateSecurityProfiles checks the registrations of the clients held to a security profile, and that the provider
// can hold them to it. Each support check runs once for each of the issuers, or once with the ctx as is when there are
// none.
func (p *OpenIDConnectProvider) ValidateSecurityProfiles(ctx context.Context, issuers ...*url.URL) (err error) {
	var store *MemoryClientStore

	if p.Store != nil {
		store, _ = p.ClientStore.(*MemoryClientStore)
	}

	if store == nil {
		return errors.New("the clients could not be iterated")
	}

	ids := make([]string, 0, len(store.clients))

	for id := range store.clients {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	var (
		errs  []error
		fapi1 = map[oauthelia2.FAPI1SecurityProfile]bool{}
		fapi2 bool
	)

	for _, id := range ids {
		client, ok := store.clients[id].(*RegisteredClient)
		if !ok {
			continue
		}

		if profile := client.GetFAPI1SecurityProfile(); profile != oauthelia2.FAPI1SecurityProfileNone {
			fapi1[profile] = true

			if err = compose.ValidateFAPI1SecurityProfileClient(client, profile); err != nil {
				errs = append(errs, splitErrors(err)...)
			}

			errs = append(errs, validateSecurityProfileClientAlgorithms(client, profile.String(), securityProfileSectionFAPI1Algorithms, securityProfileSectionFAPI1ClientAuth, fapi1ClientAuthMethods(client, profile))...)
		}

		if client.GetFAPI2SecurityProfile() {
			fapi2 = true

			if err = compose.ValidateFAPI2SecurityProfileClient(client); err != nil {
				errs = append(errs, splitErrors(err)...)
			}

			errs = append(errs, validateSecurityProfileClientAlgorithms(client, securityProfileLabelFAPI2, securityProfileSectionFAPI2Cryptography, securityProfileSectionFAPI2General, oauthelia2.FAPI2SecurityProfileClientAuthMethods)...)
		}
	}

	if len(fapi1) != 0 || fapi2 {
		if len(issuers) == 0 {
			errs = append(errs, errors.New("the security profiles require the option 'session.cookies[].authelia_url' to be configured to determine the issuer"))
		} else {
			errs = append(errs, p.validateSecurityProfileSupport(ctx, issuers, fapi1, fapi2)...)
		}
	}

	return errors.Join(uniqueErrors(errs)...)
}

func (p *OpenIDConnectProvider) validateSecurityProfileSupport(ctx context.Context, issuers []*url.URL, fapi1 map[oauthelia2.FAPI1SecurityProfile]bool, fapi2 bool) (errs []error) {
	strategy := []any{p.Strategy.Core, p.Strategy.OpenID}

	byIssuer := make([][]error, len(issuers))

	for i, issuer := range issuers {
		target := &issuerContext{Context: ctx, issuer: issuer}

		for _, profile := range []oauthelia2.FAPI1SecurityProfile{oauthelia2.FAPI1SecurityProfileBaseline, oauthelia2.FAPI1SecurityProfileAdvanced} {
			if !fapi1[profile] {
				continue
			}

			if err := compose.ValidateFAPI1SecurityProfileClientSupport(target, p.Config, profile, strategy...); err != nil {
				byIssuer[i] = append(byIssuer[i], splitErrors(err)...)
			}
		}

		if fapi2 {
			if err := compose.ValidateFAPI2SecurityProfileClientSupport(target, p.Config, strategy...); err != nil {
				byIssuer[i] = append(byIssuer[i], splitErrors(err)...)
			}
		}
	}

	counts := map[string]int{}

	for _, group := range byIssuer {
		for _, text := range uniqueErrorTexts(group) {
			counts[text]++
		}
	}

	for i, group := range byIssuer {
		for _, err := range group {
			switch {
			case counts[err.Error()] == len(issuers):
				errs = append(errs, err)
			default:
				errs = append(errs, fmt.Errorf("issuer '%s': %w", issuers[i].String(), err))
			}
		}
	}

	return errs
}

func uniqueErrorTexts(errs []error) (texts []string) {
	seen := map[string]bool{}

	for _, err := range errs {
		if !seen[err.Error()] {
			seen[err.Error()] = true

			texts = append(texts, err.Error())
		}
	}

	return texts
}

func splitErrors(err error) (errs []error) {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, e := range joined.Unwrap() {
			errs = append(errs, splitErrors(e)...)
		}

		return errs
	}

	return []error{err}
}

// fapi1ClientAuthMethods returns the client authentication methods a FAPI 1.0 profile permits the client.
//
// See: https://openid.net/specs/openid-financial-api-part-1-1_0.html#section-5.2.2
// See: https://openid.net/specs/openid-financial-api-part-2-1_0.html#section-5.2.2
func fapi1ClientAuthMethods(client *RegisteredClient, profile oauthelia2.FAPI1SecurityProfile) (methods []string) {
	switch {
	case profile == oauthelia2.FAPI1SecurityProfileAdvanced:
		return oauthelia2.FAPI1AdvancedClientAuthMethods
	case client.IsPublic():
		return []string{ClientAuthMethodNone}
	default:
		return oauthelia2.FAPI1BaselineClientAuthMethods
	}
}

func clientRegistersJWTResponseMode(client *RegisteredClient) bool {
	return slices.ContainsFunc(client.GetResponseModes(), func(mode oauthelia2.ResponseModeType) bool {
		switch mode {
		case oauthelia2.ResponseModeJWT, oauthelia2.ResponseModeQueryJWT, oauthelia2.ResponseModeFragmentJWT, oauthelia2.ResponseModeFormPostJWT:
			return true
		default:
			return false
		}
	})
}

func validateSecurityProfileClientAlgorithms(client *RegisteredClient, label, algSection, authSection string, methods []string) (errs []error) {
	if method := client.GetTokenEndpointAuthMethod(); !slices.Contains(methods, method) {
		errs = append(errs, fmt.Errorf("%s Section %s: the client '%s' must use one of the token endpoint authentication methods '%s', but it uses '%s'", label, authSection, client.GetID(), strings.Join(methods, "', '"), method))
	}

	permitted := oauthelia2.SecurityProfileSigningAlgValues(context.Background(), nil, client)
	if permitted == nil {
		return errs
	}

	algs := []struct {
		option string
		value  string
	}{
		{"id_token_signed_response_alg", client.GetIDTokenSignedResponseAlg()},
		{"request_object_signing_alg", client.RequestObjectSigningAlg},
		{"authorization_signed_response_alg", client.AuthorizationSignedResponseAlg},
		{"introspection_signed_response_alg", client.IntrospectionSignedResponseAlg},
		{"token_endpoint_auth_signing_alg", client.TokenEndpointAuthSigningAlg},
	}

	for _, alg := range algs {
		if alg.value == "" || (alg.option == "authorization_signed_response_alg" && !clientRegistersJWTResponseMode(client)) || (alg.option == "introspection_signed_response_alg" && alg.value == SigningAlgNone) || slices.Contains(permitted, alg.value) {
			continue
		}

		errs = append(errs, fmt.Errorf("%s Section %s: the client '%s' option '%s' must be one of '%s', but it is '%s'", label, algSection, client.GetID(), alg.option, strings.Join(permitted, "', '"), alg.value))
	}

	return errs
}

func uniqueErrors(errs []error) (unique []error) {
	seen := map[string]bool{}

	for _, err := range errs {
		if seen[err.Error()] {
			continue
		}

		seen[err.Error()] = true

		unique = append(unique, err)
	}

	return unique
}

const (
	securityProfileLabelFAPI2 = "FAPI 2.0 Security Profile"

	securityProfileSectionFAPI1ClientAuth   = "5.2.2"
	securityProfileSectionFAPI1Algorithms   = "8.6"
	securityProfileSectionFAPI2General      = "5.3.2.1"
	securityProfileSectionFAPI2Cryptography = "5.4.1"
)

type issuerContext struct {
	context.Context

	issuer *url.URL
}

func (c *issuerContext) IssuerURL() (issuerURL *url.URL, err error) {
	return c.issuer, nil
}

func (c *issuerContext) GetClock() (clock clock.Provider) {
	return nil
}

func (c *issuerContext) GetRandom() (random random.Provider) {
	return nil
}

func (c *issuerContext) GetConfiguration() (config *schema.Configuration) {
	return nil
}

func (c *issuerContext) GetProviderStorage() storage.Provider {
	return nil
}

func (c *issuerContext) GetUserProvider() authentication.UserProvider {
	return nil
}

func (c *issuerContext) GetProviderUserAttributeResolver() expression.UserAttributeResolver {
	return nil
}
