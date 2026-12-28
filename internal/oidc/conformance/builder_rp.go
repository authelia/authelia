// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package conformance

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/random"
)

// RelyingPartyBuilder builds a Suite which asserts the conformance of Authelia as an OpenID Connect 1.0 Relying Party.
// Its plan's client is the external provider registration Authelia uses, and its providers are what Authelia is
// configured with to use the conformance suite as that external provider. Every provider shares the issuer and the
// client of the plan, and only the first of them has its redirect URI registered with the plan.
type RelyingPartyBuilder struct {
	Brand       string
	Name        string
	Friendly    string
	Version     string
	Modules     []RelyingPartyModule
	SuiteURL    *url.URL
	AutheliaURL *url.URL
}

// Description returns the plan description naming release as the version of Authelia under test.
func (b *RelyingPartyBuilder) Description(release string) string {
	return fmt.Sprintf("Authelia %s %s Relying Party Certification Profile", release, b.Friendly)
}

// ProviderID returns the id of the provider which runs every module without a provider of its own. It is independent
// of the version so the sign in button the suite drives has a stable identifier.
func (b *RelyingPartyBuilder) ProviderID() string {
	return "conformance-" + b.Name
}

// ModuleProviders returns the ids of the providers of the modules which have one of their own, by the name of the module.
func (b *RelyingPartyBuilder) ModuleProviders() (providers map[string]string) {
	for _, module := range b.Modules {
		if providers == nil {
			providers = make(map[string]string, len(b.Modules))
		}

		providers[module.Name] = b.moduleProviderID(module)
	}

	return providers
}

func (b *RelyingPartyBuilder) moduleProviderID(module RelyingPartyModule) string {
	return b.ProviderID() + "-" + module.Suffix
}

// Build returns the Suite for this builder.
func (b *RelyingPartyBuilder) Build() Suite {
	var apiname, mode string

	variant := &PlanVariant{
		ClientRegistration: "static_client",
		RequestType:        "plain_http_request",
	}

	switch b.Name {
	case NameRelyingPartyConfig:
		apiname, mode = "oidcc-client-config-certification-test-plan", "query"
		variant.ClientAuthType, variant.ResponseMode = "client_secret_basic", "default"
	case NameRelyingPartyBasic:
		apiname, mode = "oidcc-client-basic-certification-test-plan", "query"
	case NameRelyingPartyBasicFormPost:
		apiname, mode = "oidcc-client-formpost-basic-certification-test-plan", "form_post"
	}

	alias := fmt.Sprintf("conformance-%s-%s%s", b.Name, b.Brand, strings.ReplaceAll(strings.ToLower(b.Version), ".", ""))
	id := b.ProviderID()
	secret := random.New().StringCustom(80, random.CharSetAlphaNumeric)

	suite := Suite{
		Name: "conformance-" + b.Name,
		Plan: Plan{
			Name:        apiname,
			Alias:       alias,
			Description: b.Description(b.Version),
			Publish:     "summary",
			Variant:     variant,
			Client: &PlanClient{
				ID:          alias,
				Secret:      secret,
				RedirectURI: b.AutheliaURL.JoinPath("api", "identity", id, "callback").String(), //nolint:gosec // Test URLs.
			},
		},
	}

	issuer := b.SuiteURL.JoinPath("test", "a", alias).String() + "/" //nolint:gosec // Test URLs.

	client := func(name string) schema.AuthenticationBackendIdentityProvidersClient {
		return schema.AuthenticationBackendIdentityProvidersClient{
			OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
				Name:                    name,
				Issuer:                  issuer,
				ClientID:                suite.Plan.Client.ID,
				ClientSecret:            secret,
				Scopes:                  []string{"openid", "profile", "email"},
				ResponseMode:            mode,
				TokenEndpointAuthMethod: "client_secret_basic",

				// The conformance suite doesn't support or declare any of these.
				AllowMissingIssuerParameter: true,
				AllowUndeclaredPKCE:         true,

				// It declares support for the claims parameter but fails every test which has one, as it expects an object
				// rather than the JSON a query parameter must be.
				AuthorizationParameters: map[string]string{"claims": ""},
			},
		}
	}

	suite.Providers = map[string]schema.AuthenticationBackendIdentityProvidersClient{id: client(b.Friendly)}

	for _, module := range b.Modules {
		suite.Providers[b.moduleProviderID(module)] = client(fmt.Sprintf("%s (%s)", b.Friendly, module.Suffix))
	}

	return suite
}

// RelyingPartyBuilders returns the conformance suite builders for every Relying Party profile Authelia is tested
// against, in a fixed order.
func RelyingPartyBuilders(version, brand string, suiteURL, autheliaURL *url.URL) []*RelyingPartyBuilder {
	return []*RelyingPartyBuilder{
		{Brand: brand, Name: NameRelyingPartyBasic, Friendly: "Basic RP", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL},
		{Brand: brand, Name: NameRelyingPartyBasicFormPost, Friendly: "Form Post Basic RP", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL},
		{Brand: brand, Name: NameRelyingPartyConfig, Friendly: "Config RP", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL, Modules: RelyingPartyDiscoveryModules},
	}
}
