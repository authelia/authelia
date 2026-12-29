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
	Brand    string
	Name     string
	Friendly string
	Version  string
	Modules  []RelyingPartyModule

	// ResponseType is the response type of the provider, and is empty for a profile which only has one. A plan of the
	// Implicit RP or Hybrid RP profile has modules for several response types, but only registers one redirect URI and
	// so can only be used with one provider. There is a builder for each response type, which only runs its modules.
	ResponseType string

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
	case NameRelyingPartyImplicitIDToken, NameRelyingPartyImplicitIDTokenToken:
		apiname, mode = "oidcc-client-implicit-certification-test-plan", "fragment"
	case NameRelyingPartyHybridIDToken, NameRelyingPartyHybridToken, NameRelyingPartyHybridIDTokenToken:
		apiname, mode = "oidcc-client-hybrid-certification-test-plan", "fragment"
	case NameRelyingPartyBackChannelLogout:
		apiname, mode = "oidcc-client-back-channel-logout-rp-basic", "query"
		variant.ClientAuthType, variant.ResponseMode = "client_secret_basic", "default"
	case NameRelyingPartyFrontChannelLogout:
		apiname, mode = "oidcc-client-front-channel-logout-rp-basic", "query"
		variant.ClientAuthType, variant.ResponseMode = "client_secret_basic", "default"
	case NameRelyingPartyRPInitiatedLogout:
		apiname, mode = "oidcc-client-rp-initiated-logout-rp-basic", "query"
		variant.ClientAuthType, variant.ResponseMode = "client_secret_basic", "default"
	case NameRelyingPartyDynamic:
		// The plan decides the registration, the request, and the response type.
		apiname, mode = "oidcc-client-dynamic-certification-test-plan", "query"
		variant = &PlanVariant{ClientAuthType: "client_secret_basic", ResponseMode: "default"}
	case NameRelyingPartyInitiateLogin:
		apiname, mode = "oidcc-client-test-3rd-party-init-login-test-plan", "query"
		variant.ClientAuthType, variant.ResponseMode, variant.ResponseType = "client_secret_basic", "default", "code"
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

	b.registerLogout(suite.Plan.Client)

	issuer := b.SuiteURL.JoinPath("test", "a", alias).String() + "/" //nolint:gosec // Test URLs.

	client := func(name string) schema.AuthenticationBackendIdentityProvidersClient {
		return schema.AuthenticationBackendIdentityProvidersClient{
			OAuth2: &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
				Name:                    name,
				Issuer:                  issuer,
				ClientID:                suite.Plan.Client.ID,
				ClientSecret:            secret,
				Scopes:                  []string{"openid", "profile", "email"},
				ResponseType:            b.ResponseType,
				ResponseMode:            mode,
				TokenEndpointAuthMethod: "client_secret_basic",

				// The conformance suite doesn't support or declare any of these.
				AllowMissingIssuerParameter: true,
				AllowUndeclaredPKCE:         true,
				AllowUntypedLogoutTokens:    true,

				// It declares support for the claims parameter but fails every test which has one, as it expects an object
				// rather than the JSON a query parameter must be.
				AuthorizationParameters: map[string]string{"claims": ""},
			},
		}
	}

	suite.Providers = map[string]schema.AuthenticationBackendIdentityProvidersClient{id: client(b.Friendly)}

	if b.Name == NameRelyingPartyRPInitiatedLogout {
		suite.Providers[id].OAuth2.Endpoints.EndSession = issuer + "end_session_endpoint"
	}

	if b.Name == NameRelyingPartyInitiateLogin {
		login := random.New().StringCustom(40, random.CharSetAlphaNumeric)

		suite.Plan.Client.InitiateLoginURI = b.AutheliaURL.JoinPath("api", "oidc", "initiate-login", login).String() //nolint:gosec // The value is generated.
		suite.Providers[id].OAuth2.InitiateLogin = schema.AuthenticationBackendIdentityProvidersClientOAuth2InitiateLogin{Enable: true, ID: login}
	}

	for _, module := range b.Modules {
		suite.Providers[b.moduleProviderID(module)] = client(fmt.Sprintf("%s (%s)", b.Friendly, module.Suffix))
	}

	if b.Name == NameRelyingPartyDynamic {
		b.registerDynamically(&suite)
	}

	return suite
}

// registerDynamically removes the client which is registered in advance, as each provider has to register its own. The
// options which have Authelia do that, find the issuer with WebFinger, and send the request object with the 'request_uri'
// parameter don't exist, and this is where they have to be configured.
func (b *RelyingPartyBuilder) registerDynamically(suite *Suite) {
	delete(suite.Providers, b.ProviderID())

	suite.Plan.Client = nil

	for _, module := range b.Modules {
		client := suite.Providers[b.moduleProviderID(module)].OAuth2

		client.ClientID, client.ClientSecret = "", ""

		if module.Suffix == "userinfo" {
			client.UserInfoSignedResponseAlg = "RS256"
		}
	}
}

func (b *RelyingPartyBuilder) registerLogout(client *PlanClient) {
	switch b.Name {
	case NameRelyingPartyBackChannelLogout:
		client.BackChannelLogoutURI = b.AutheliaURL.JoinPath("api", "oidc", "backchannel-logout").String()
		client.PostLogoutRedirectURIs = []string{b.AutheliaURL.JoinPath("/").String()}
	case NameRelyingPartyFrontChannelLogout:
		client.FrontChannelLogoutURI = b.AutheliaURL.JoinPath("api", "oidc", "frontchannel-logout").String()
		client.FrontChannelLogoutSessionRequired = true
		client.PostLogoutRedirectURIs = []string{b.AutheliaURL.JoinPath("/").String()}
	case NameRelyingPartyRPInitiatedLogout:
		// The conformance suite requires a client of this profile to support one of the other logouts as well.
		client.BackChannelLogoutURI = b.AutheliaURL.JoinPath("api", "oidc", "backchannel-logout").String()
		client.PostLogoutRedirectURIs = []string{b.AutheliaURL.JoinPath("api", "oidc", "post-logout").String()}
	}
}

// RelyingPartyBuilders returns the conformance suite builders for the Relying Party profiles which use the Authorization
// Code Flow, in a fixed order.
func RelyingPartyBuilders(version, brand string, suiteURL, autheliaURL *url.URL) []*RelyingPartyBuilder {
	return []*RelyingPartyBuilder{
		{Brand: brand, Name: NameRelyingPartyBasic, Friendly: "Basic RP", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL},
		{Brand: brand, Name: NameRelyingPartyBasicFormPost, Friendly: "Form Post Basic RP", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL},
		{Brand: brand, Name: NameRelyingPartyConfig, Friendly: "Config RP", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL, Modules: RelyingPartyDiscoveryModules},
	}
}

// RelyingPartyFrontChannelBuilders returns the conformance suite builders for the Relying Party profiles which use the
// Implicit Flow and the Hybrid Flow, in a fixed order.
func RelyingPartyFrontChannelBuilders(version, brand string, suiteURL, autheliaURL *url.URL) []*RelyingPartyBuilder {
	return []*RelyingPartyBuilder{
		{Brand: brand, Name: NameRelyingPartyImplicitIDToken, Friendly: "Implicit RP (id_token)", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL, ResponseType: "id_token"},
		{Brand: brand, Name: NameRelyingPartyImplicitIDTokenToken, Friendly: "Implicit RP (id_token token)", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL, ResponseType: "id_token token"},
		{Brand: brand, Name: NameRelyingPartyHybridIDToken, Friendly: "Hybrid RP (code id_token)", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL, ResponseType: "code id_token"},
		{Brand: brand, Name: NameRelyingPartyHybridToken, Friendly: "Hybrid RP (code token)", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL, ResponseType: "code token"},
		{Brand: brand, Name: NameRelyingPartyHybridIDTokenToken, Friendly: "Hybrid RP (code id_token token)", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL, ResponseType: "code id_token token"},
	}
}

// RelyingPartyLogoutBuilders returns the conformance suite builders for the Relying Party profiles of the OpenID Connect
// 1.0 logout specifications, in a fixed order.
func RelyingPartyLogoutBuilders(version, brand string, suiteURL, autheliaURL *url.URL) []*RelyingPartyBuilder {
	return []*RelyingPartyBuilder{
		{Brand: brand, Name: NameRelyingPartyBackChannelLogout, Friendly: "Back-Channel RP", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL},
		{Brand: brand, Name: NameRelyingPartyFrontChannelLogout, Friendly: "Front-Channel RP", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL},
		{Brand: brand, Name: NameRelyingPartyRPInitiatedLogout, Friendly: "RP-Initiated RP", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL},
	}
}

// RelyingPartyDynamicBuilders returns the conformance suite builder for the Dynamic RP profile. Authelia can't be configured
// with its providers, as it doesn't support dynamic client registration.
func RelyingPartyDynamicBuilders(version, brand string, suiteURL, autheliaURL *url.URL) []*RelyingPartyBuilder {
	return []*RelyingPartyBuilder{
		{Brand: brand, Name: NameRelyingPartyDynamic, Friendly: "Dynamic RP", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL, Modules: RelyingPartyDynamicModules},
	}
}

// RelyingPartyInitiateLoginBuilders returns the conformance suite builders for the Relying Party profile of a login which
// is initiated by a third party. Authelia has to enable it for all providers to use them.
func RelyingPartyInitiateLoginBuilders(version, brand string, suiteURL, autheliaURL *url.URL) []*RelyingPartyBuilder {
	return []*RelyingPartyBuilder{
		{Brand: brand, Name: NameRelyingPartyInitiateLogin, Friendly: "3rd Party-Init RP", Version: version, SuiteURL: suiteURL, AutheliaURL: autheliaURL},
	}
}
