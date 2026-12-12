// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package conformance

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestMustHash(t *testing.T) {
	assert.NotPanics(t, func() {
		MustHash("password")
	})
}

func TestSuiteBuilder_Description(t *testing.T) {
	certification := &SuiteBuilder{Friendly: "Basic", Certification: true, Version: "k3j2x9ab", AutheliaURL: &url.URL{Scheme: "https", Host: "auth.example.com"}}
	test := &SuiteBuilder{Friendly: "Basic (Form Post)", Version: "k3j2x9ab"}

	assert.Equal(t, "Authelia v4.39.24 (commit 7498f635) Basic Certification Profile", certification.Description("v4.39.24 (commit 7498f635)"))
	assert.Equal(t, "Authelia commit 7498f635 Basic (Form Post) Test Profile", test.Description("commit 7498f635"))
	assert.Equal(t, certification.Build().Plan.Description, certification.Description(certification.Version), "the build describes the plan by its version")
}

func TestSuiteBuilder_Build(t *testing.T) {
	suiteURL := &url.URL{
		Scheme: "https",
		Host:   "conformance.example.com",
	}

	autheliaURL := &url.URL{
		Scheme: "https",
		Host:   "auth.example.com",
	}

	secret := MustHash("password")

	testCases := []struct {
		name     string
		have     *SuiteBuilder
		expected Suite
	}{
		{
			"ShouldHandleConfig",
			&SuiteBuilder{"authelia", "config", "Config", true, "4.40", "implicit", "one_factor", nil, autheliaURL},
			Suite{
				Name: "conformance-config",
				Plan: Plan{
					Name:        "oidcc-config-certification-test-plan",
					Alias:       "conformance-config-authelia440",
					Description: "Authelia 4.40 Config Certification Profile",
					Publish:     "summary",
					Server: PlanServer{
						DiscoveryURL:                  "https://auth.example.com/.well-known/openid-configuration",
						AllowUnexpectedMetadataFields: []string{"refresh_token_expiration_types_supported"},
					},
				},
			},
		},
		{
			"ShouldHandleBasicTestProfile",
			&SuiteBuilder{"authelia", "basic", "Basic", false, "4.40", "implicit", "one_factor", nil, autheliaURL},
			Suite{
				Name: "basic",
				Plan: Plan{
					Name:        "oidcc-basic-certification-test-plan",
					Alias:       "basic-authelia440",
					Description: "Authelia 4.40 Basic Test Profile",
					Publish:     "summary",
					Variant: &PlanVariant{
						ServerMetadata:     "discovery",
						ClientRegistration: "static_client",
					},
					Server: PlanServer{
						DiscoveryURL:                  "https://auth.example.com/.well-known/openid-configuration",
						AllowUnexpectedMetadataFields: []string{"refresh_token_expiration_types_supported"},
					},
				},
			},
		},
		{
			"ShouldHandleBasic",
			&SuiteBuilder{"authelia", "basic", "Basic", true, "4.40", "implicit", "one_factor", suiteURL, autheliaURL},
			Suite{
				Name: "conformance-basic",
				Plan: Plan{
					Name:        "oidcc-basic-certification-test-plan",
					Alias:       "conformance-basic-authelia440",
					Description: "Authelia 4.40 Basic Certification Profile",
					Publish:     "summary",
					Variant: &PlanVariant{
						ServerMetadata:     "discovery",
						ClientRegistration: "static_client",
					},
					Server: PlanServer{
						DiscoveryURL:                  "https://auth.example.com/.well-known/openid-configuration",
						AllowUnexpectedMetadataFields: []string{"refresh_token_expiration_types_supported"},
					},
					Client: &PlanClient{
						ID:     "conformance-certification-basic-authelia440",
						Secret: "present",
					},
					ClientAlternate: &PlanClient{
						ID:     "conformance-certification-basic-authelia440-alt",
						Secret: "present",
					},
					ClientSecretPost: &PlanClient{
						ID:     "conformance-certification-basic-authelia440-post",
						Secret: "present",
					},
				},
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID:     "conformance-certification-basic-authelia440",
						Name:   "Authelia 4.40 Basic Certification Profile",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-basic-authelia440/callback",
						},
						ResponseModes:           []string{"query", "query.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-basic-authelia440-alt",
						Name:   "Authelia 4.40 Basic Certification Profile (Alternate)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-basic-authelia440/callback",
						},
						ResponseModes:           []string{"query", "query.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-basic-authelia440-post",
						Name:   "Authelia 4.40 Basic Certification Profile (Secret Post)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-basic-authelia440/callback",
						},
						ResponseModes:           []string{"query", "query.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_post",
					},
				},
			},
		},
		{
			"ShouldHandleBasicFormPost",
			&SuiteBuilder{"authelia", "basic-form-post", "Basic (Form Post)", true, "4.40", "implicit", "one_factor", suiteURL, autheliaURL},
			Suite{
				Name: "conformance-basic-form-post",
				Plan: Plan{
					Name:        "oidcc-formpost-basic-certification-test-plan",
					Alias:       "conformance-basic-form-post-authelia440",
					Description: "Authelia 4.40 Basic (Form Post) Certification Profile",
					Publish:     "summary",
					Variant: &PlanVariant{
						ServerMetadata:     "discovery",
						ClientRegistration: "static_client",
					},
					Server: PlanServer{
						DiscoveryURL:                  "https://auth.example.com/.well-known/openid-configuration",
						AllowUnexpectedMetadataFields: []string{"refresh_token_expiration_types_supported"},
					},
					Client: &PlanClient{
						ID:     "conformance-certification-basic-form-post-authelia440",
						Secret: "present",
					},
					ClientAlternate: &PlanClient{
						ID:     "conformance-certification-basic-form-post-authelia440-alt",
						Secret: "present",
					},
					ClientSecretPost: &PlanClient{
						ID:     "conformance-certification-basic-form-post-authelia440-post",
						Secret: "present",
					},
				},
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID:     "conformance-certification-basic-form-post-authelia440",
						Name:   "Authelia 4.40 Basic (Form Post) Certification Profile",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-basic-form-post-authelia440/callback",
						},
						ResponseModes:           []string{"form_post", "form_post.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-basic-form-post-authelia440-alt",
						Name:   "Authelia 4.40 Basic (Form Post) Certification Profile (Alternate)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-basic-form-post-authelia440/callback",
						},
						ResponseModes:           []string{"form_post", "form_post.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-basic-form-post-authelia440-post",
						Name:   "Authelia 4.40 Basic (Form Post) Certification Profile (Secret Post)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-basic-form-post-authelia440/callback",
						},
						ResponseModes:           []string{"form_post", "form_post.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_post",
					},
				},
			},
		},
		{
			"ShouldHandleImplicit",
			&SuiteBuilder{"authelia", "implicit", "Implicit", true, "4.40", "implicit", "one_factor", suiteURL, autheliaURL},
			Suite{
				Name: "conformance-implicit",
				Plan: Plan{
					Name:        "oidcc-implicit-certification-test-plan",
					Alias:       "conformance-implicit-authelia440",
					Description: "Authelia 4.40 Implicit Certification Profile",
					Publish:     "summary",
					Variant: &PlanVariant{
						ServerMetadata:     "discovery",
						ClientRegistration: "static_client",
					},
					Server: PlanServer{
						DiscoveryURL:                  "https://auth.example.com/.well-known/openid-configuration",
						AllowUnexpectedMetadataFields: []string{"refresh_token_expiration_types_supported"},
					},
					Client: &PlanClient{
						ID:     "conformance-certification-implicit-authelia440",
						Secret: "present",
					},
					ClientAlternate: &PlanClient{
						ID:     "conformance-certification-implicit-authelia440-alt",
						Secret: "present",
					},
					ClientSecretPost: &PlanClient{
						ID:     "conformance-certification-implicit-authelia440-post",
						Secret: "present",
					},
				},
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID:     "conformance-certification-implicit-authelia440",
						Name:   "Authelia 4.40 Implicit Certification Profile",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-implicit-authelia440/callback",
						},
						ResponseModes:           []string{"fragment", "fragment.jwt", "query", "query.jwt"},
						ResponseTypes:           []string{"code", "id_token", "token", "id_token token"},
						GrantTypes:              []string{"authorization_code", "implicit", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-implicit-authelia440-alt",
						Name:   "Authelia 4.40 Implicit Certification Profile (Alternate)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-implicit-authelia440/callback",
						},
						ResponseModes:           []string{"fragment", "fragment.jwt", "query", "query.jwt"},
						ResponseTypes:           []string{"code", "id_token", "token", "id_token token"},
						GrantTypes:              []string{"authorization_code", "implicit", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-implicit-authelia440-post",
						Name:   "Authelia 4.40 Implicit Certification Profile (Secret Post)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-implicit-authelia440/callback",
						},
						ResponseModes:           []string{"fragment", "fragment.jwt", "query", "query.jwt"},
						ResponseTypes:           []string{"code", "id_token", "token", "id_token token"},
						GrantTypes:              []string{"authorization_code", "implicit", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_post",
					},
				},
			},
		},
		{
			"ShouldHandleImplicitFormPost",
			&SuiteBuilder{"authelia", "implicit-form-post", "Implicit (Form Post)", true, "4.40", "implicit", "one_factor", suiteURL, autheliaURL},
			Suite{
				Name: "conformance-implicit-form-post",
				Plan: Plan{
					Name:        "oidcc-formpost-implicit-certification-test-plan",
					Alias:       "conformance-implicit-form-post-authelia440",
					Description: "Authelia 4.40 Implicit (Form Post) Certification Profile",
					Publish:     "summary",
					Variant: &PlanVariant{
						ServerMetadata:     "discovery",
						ClientRegistration: "static_client",
					},
					Server: PlanServer{
						DiscoveryURL:                  "https://auth.example.com/.well-known/openid-configuration",
						AllowUnexpectedMetadataFields: []string{"refresh_token_expiration_types_supported"},
					},
					Client: &PlanClient{
						ID:     "conformance-certification-implicit-form-post-authelia440",
						Secret: "present",
					},
					ClientAlternate: &PlanClient{
						ID:     "conformance-certification-implicit-form-post-authelia440-alt",
						Secret: "present",
					},
					ClientSecretPost: &PlanClient{
						ID:     "conformance-certification-implicit-form-post-authelia440-post",
						Secret: "present",
					},
				},
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID:     "conformance-certification-implicit-form-post-authelia440",
						Name:   "Authelia 4.40 Implicit (Form Post) Certification Profile",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-implicit-form-post-authelia440/callback",
						},
						ResponseModes:           []string{"form_post", "form_post.jwt"},
						ResponseTypes:           []string{"code", "id_token", "token", "id_token token"},
						GrantTypes:              []string{"authorization_code", "implicit", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-implicit-form-post-authelia440-alt",
						Name:   "Authelia 4.40 Implicit (Form Post) Certification Profile (Alternate)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-implicit-form-post-authelia440/callback",
						},
						ResponseModes:           []string{"form_post", "form_post.jwt"},
						ResponseTypes:           []string{"code", "id_token", "token", "id_token token"},
						GrantTypes:              []string{"authorization_code", "implicit", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-implicit-form-post-authelia440-post",
						Name:   "Authelia 4.40 Implicit (Form Post) Certification Profile (Secret Post)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-implicit-form-post-authelia440/callback",
						},
						ResponseModes:           []string{"form_post", "form_post.jwt"},
						ResponseTypes:           []string{"code", "id_token", "token", "id_token token"},
						GrantTypes:              []string{"authorization_code", "implicit", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_post",
					},
				},
			},
		},
		{
			"ShouldHandleHybrid",
			&SuiteBuilder{"authelia", "hybrid", "Hybrid", true, "4.40", "implicit", "one_factor", suiteURL, autheliaURL},
			Suite{
				Name: "conformance-hybrid",
				Plan: Plan{
					Name:        "oidcc-hybrid-certification-test-plan",
					Alias:       "conformance-hybrid-authelia440",
					Description: "Authelia 4.40 Hybrid Certification Profile",
					Publish:     "summary",
					Variant: &PlanVariant{
						ServerMetadata:     "discovery",
						ClientRegistration: "static_client",
					},
					Server: PlanServer{
						DiscoveryURL:                  "https://auth.example.com/.well-known/openid-configuration",
						AllowUnexpectedMetadataFields: []string{"refresh_token_expiration_types_supported"},
					},
					Client: &PlanClient{
						ID:     "conformance-certification-hybrid-authelia440",
						Secret: "present",
					},
					ClientAlternate: &PlanClient{
						ID:     "conformance-certification-hybrid-authelia440-alt",
						Secret: "present",
					},
					ClientSecretPost: &PlanClient{
						ID:     "conformance-certification-hybrid-authelia440-post",
						Secret: "present",
					},
				},
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID:     "conformance-certification-hybrid-authelia440",
						Name:   "Authelia 4.40 Hybrid Certification Profile",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-hybrid-authelia440/callback",
						},
						ResponseModes:           []string{"fragment", "fragment.jwt", "query", "query.jwt"},
						ResponseTypes:           []string{"code", "code id_token", "code token", "code id_token token"},
						GrantTypes:              []string{"authorization_code", "implicit", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-hybrid-authelia440-alt",
						Name:   "Authelia 4.40 Hybrid Certification Profile (Alternate)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-hybrid-authelia440/callback",
						},
						ResponseModes:           []string{"fragment", "fragment.jwt", "query", "query.jwt"},
						ResponseTypes:           []string{"code", "code id_token", "code token", "code id_token token"},
						GrantTypes:              []string{"authorization_code", "implicit", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-hybrid-authelia440-post",
						Name:   "Authelia 4.40 Hybrid Certification Profile (Secret Post)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-hybrid-authelia440/callback",
						},
						ResponseModes:           []string{"fragment", "fragment.jwt", "query", "query.jwt"},
						ResponseTypes:           []string{"code", "code id_token", "code token", "code id_token token"},
						GrantTypes:              []string{"authorization_code", "implicit", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_post",
					},
				},
			},
		},
		{
			"ShouldHandleHybridFormPost",
			&SuiteBuilder{"authelia", "hybrid-form-post", "Hybrid (Form Post)", true, "4.40", "implicit", "one_factor", suiteURL, autheliaURL},
			Suite{
				Name: "conformance-hybrid-form-post",
				Plan: Plan{
					Name:        "oidcc-formpost-hybrid-certification-test-plan",
					Alias:       "conformance-hybrid-form-post-authelia440",
					Description: "Authelia 4.40 Hybrid (Form Post) Certification Profile",
					Publish:     "summary",
					Variant: &PlanVariant{
						ServerMetadata:     "discovery",
						ClientRegistration: "static_client",
					},
					Server: PlanServer{
						DiscoveryURL:                  "https://auth.example.com/.well-known/openid-configuration",
						AllowUnexpectedMetadataFields: []string{"refresh_token_expiration_types_supported"},
					},
					Client: &PlanClient{
						ID:     "conformance-certification-hybrid-form-post-authelia440",
						Secret: "present",
					},
					ClientAlternate: &PlanClient{
						ID:     "conformance-certification-hybrid-form-post-authelia440-alt",
						Secret: "present",
					},
					ClientSecretPost: &PlanClient{
						ID:     "conformance-certification-hybrid-form-post-authelia440-post",
						Secret: "present",
					},
				},
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID:     "conformance-certification-hybrid-form-post-authelia440",
						Name:   "Authelia 4.40 Hybrid (Form Post) Certification Profile",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-hybrid-form-post-authelia440/callback",
						},
						ResponseModes:           []string{"form_post", "form_post.jwt"},
						ResponseTypes:           []string{"code", "code id_token", "code token", "code id_token token"},
						GrantTypes:              []string{"authorization_code", "implicit", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-hybrid-form-post-authelia440-alt",
						Name:   "Authelia 4.40 Hybrid (Form Post) Certification Profile (Alternate)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-hybrid-form-post-authelia440/callback",
						},
						ResponseModes:           []string{"form_post", "form_post.jwt"},
						ResponseTypes:           []string{"code", "code id_token", "code token", "code id_token token"},
						GrantTypes:              []string{"authorization_code", "implicit", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-hybrid-form-post-authelia440-post",
						Name:   "Authelia 4.40 Hybrid (Form Post) Certification Profile (Secret Post)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-hybrid-form-post-authelia440/callback",
						},
						ResponseModes:           []string{"form_post", "form_post.jwt"},
						ResponseTypes:           []string{"code", "code id_token", "code token", "code id_token token"},
						GrantTypes:              []string{"authorization_code", "implicit", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_post",
					},
				},
			},
		},
		{
			"ShouldHandleRPInitiatedLogout",
			&SuiteBuilder{"authelia", "rp-initiated-logout", "RP-Initiated Logout", true, "4.40", "implicit", "one_factor", suiteURL, autheliaURL},
			Suite{
				Name: "conformance-rp-initiated-logout",
				Plan: Plan{
					Name:        "oidcc-rp-initiated-logout-certification-test-plan",
					Alias:       "conformance-rp-initiated-logout-authelia440",
					Description: "Authelia 4.40 RP-Initiated Logout Certification Profile",
					Publish:     "summary",
					Variant: &PlanVariant{
						ClientRegistration: "static_client",
						ResponseType:       "code",
					},
					Server: PlanServer{
						DiscoveryURL:                  "https://auth.example.com/.well-known/openid-configuration",
						AllowUnexpectedMetadataFields: []string{"refresh_token_expiration_types_supported"},
					},
					Client: &PlanClient{
						ID:     "conformance-certification-rp-initiated-logout-authelia440",
						Secret: "present",
					},
					ClientAlternate: &PlanClient{
						ID:     "conformance-certification-rp-initiated-logout-authelia440-alt",
						Secret: "present",
					},
					ClientSecretPost: &PlanClient{
						ID:     "conformance-certification-rp-initiated-logout-authelia440-post",
						Secret: "present",
					},
				},
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID:     "conformance-certification-rp-initiated-logout-authelia440",
						Name:   "Authelia 4.40 RP-Initiated Logout Certification Profile",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-rp-initiated-logout-authelia440/callback",
						},
						PostLogoutRedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-rp-initiated-logout-authelia440/post_logout_redirect",
						},
						ResponseModes:           []string{"query", "query.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-rp-initiated-logout-authelia440-alt",
						Name:   "Authelia 4.40 RP-Initiated Logout Certification Profile (Alternate)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-rp-initiated-logout-authelia440/callback",
						},
						PostLogoutRedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-rp-initiated-logout-authelia440/post_logout_redirect",
						},
						ResponseModes:           []string{"query", "query.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-rp-initiated-logout-authelia440-post",
						Name:   "Authelia 4.40 RP-Initiated Logout Certification Profile (Secret Post)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-rp-initiated-logout-authelia440/callback",
						},
						PostLogoutRedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-rp-initiated-logout-authelia440/post_logout_redirect",
						},
						ResponseModes:           []string{"query", "query.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_post",
					},
				},
			},
		},
		{
			"ShouldHandleBackChannelLogout",
			&SuiteBuilder{"authelia", "backchannel-logout", "Back-Channel Logout", true, "4.40", "implicit", "one_factor", suiteURL, autheliaURL},
			Suite{
				Name: "conformance-backchannel-logout",
				Plan: Plan{
					Name:        "oidcc-backchannel-rp-initiated-logout-certification-test-plan",
					Alias:       "conformance-backchannel-logout-authelia440",
					Description: "Authelia 4.40 Back-Channel Logout Certification Profile",
					Publish:     "summary",
					Variant: &PlanVariant{
						ClientRegistration: "static_client",
						ResponseType:       "code",
					},
					Server: PlanServer{
						DiscoveryURL:                  "https://auth.example.com/.well-known/openid-configuration",
						AllowUnexpectedMetadataFields: []string{"refresh_token_expiration_types_supported"},
					},
					Client: &PlanClient{
						ID:     "conformance-certification-backchannel-logout-authelia440",
						Secret: "present",
					},
					ClientAlternate: &PlanClient{
						ID:     "conformance-certification-backchannel-logout-authelia440-alt",
						Secret: "present",
					},
					ClientSecretPost: &PlanClient{
						ID:     "conformance-certification-backchannel-logout-authelia440-post",
						Secret: "present",
					},
				},
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID:     "conformance-certification-backchannel-logout-authelia440",
						Name:   "Authelia 4.40 Back-Channel Logout Certification Profile",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-backchannel-logout-authelia440/callback",
						},
						PostLogoutRedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-backchannel-logout-authelia440/post_logout_redirect",
						},
						BackChannelLogoutURI:    "https://conformance.example.com/test/a/conformance-backchannel-logout-authelia440/backchannel_logout",
						ResponseModes:           []string{"query", "query.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-backchannel-logout-authelia440-alt",
						Name:   "Authelia 4.40 Back-Channel Logout Certification Profile (Alternate)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-backchannel-logout-authelia440/callback",
						},
						PostLogoutRedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-backchannel-logout-authelia440/post_logout_redirect",
						},
						BackChannelLogoutURI:    "https://conformance.example.com/test/a/conformance-backchannel-logout-authelia440/backchannel_logout",
						ResponseModes:           []string{"query", "query.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-backchannel-logout-authelia440-post",
						Name:   "Authelia 4.40 Back-Channel Logout Certification Profile (Secret Post)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-backchannel-logout-authelia440/callback",
						},
						PostLogoutRedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-backchannel-logout-authelia440/post_logout_redirect",
						},
						BackChannelLogoutURI:    "https://conformance.example.com/test/a/conformance-backchannel-logout-authelia440/backchannel_logout",
						ResponseModes:           []string{"query", "query.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_post",
					},
				},
			},
		},
		{
			"ShouldHandleFrontChannelLogout",
			&SuiteBuilder{"authelia", "frontchannel-logout", "Front-Channel Logout", true, "4.40", "implicit", "one_factor", suiteURL, autheliaURL},
			Suite{
				Name: "conformance-frontchannel-logout",
				Plan: Plan{
					Name:        "oidcc-frontchannel-rp-initiated-logout-certification-test-plan",
					Alias:       "conformance-frontchannel-logout-authelia440",
					Description: "Authelia 4.40 Front-Channel Logout Certification Profile",
					Publish:     "summary",
					Variant: &PlanVariant{
						ClientRegistration: "static_client",
						ResponseType:       "code",
					},
					Server: PlanServer{
						DiscoveryURL:                  "https://auth.example.com/.well-known/openid-configuration",
						AllowUnexpectedMetadataFields: []string{"refresh_token_expiration_types_supported"},
					},
					Client: &PlanClient{
						ID:     "conformance-certification-frontchannel-logout-authelia440",
						Secret: "present",
					},
					ClientAlternate: &PlanClient{
						ID:     "conformance-certification-frontchannel-logout-authelia440-alt",
						Secret: "present",
					},
					ClientSecretPost: &PlanClient{
						ID:     "conformance-certification-frontchannel-logout-authelia440-post",
						Secret: "present",
					},
				},
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID:     "conformance-certification-frontchannel-logout-authelia440",
						Name:   "Authelia 4.40 Front-Channel Logout Certification Profile",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-frontchannel-logout-authelia440/callback",
						},
						PostLogoutRedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-frontchannel-logout-authelia440/post_logout_redirect",
						},
						FrontChannelLogoutSessionRequired: true,
						FrontChannelLogoutURI:             "https://conformance.example.com/test/a/conformance-frontchannel-logout-authelia440/frontchannel_logout",
						ResponseModes:                     []string{"query", "query.jwt"},
						ResponseTypes:                     []string{"code"},
						GrantTypes:                        []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod:           "client_secret_basic",
					},
					{
						ID:     "conformance-certification-frontchannel-logout-authelia440-alt",
						Name:   "Authelia 4.40 Front-Channel Logout Certification Profile (Alternate)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-frontchannel-logout-authelia440/callback",
						},
						PostLogoutRedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-frontchannel-logout-authelia440/post_logout_redirect",
						},
						FrontChannelLogoutSessionRequired: true,
						FrontChannelLogoutURI:             "https://conformance.example.com/test/a/conformance-frontchannel-logout-authelia440/frontchannel_logout",
						ResponseModes:                     []string{"query", "query.jwt"},
						ResponseTypes:                     []string{"code"},
						GrantTypes:                        []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod:           "client_secret_basic",
					},
					{
						ID:     "conformance-certification-frontchannel-logout-authelia440-post",
						Name:   "Authelia 4.40 Front-Channel Logout Certification Profile (Secret Post)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-frontchannel-logout-authelia440/callback",
						},
						PostLogoutRedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-frontchannel-logout-authelia440/post_logout_redirect",
						},
						FrontChannelLogoutSessionRequired: true,
						FrontChannelLogoutURI:             "https://conformance.example.com/test/a/conformance-frontchannel-logout-authelia440/frontchannel_logout",
						ResponseModes:                     []string{"query", "query.jwt"},
						ResponseTypes:                     []string{"code"},
						GrantTypes:                        []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod:           "client_secret_post",
					},
				},
			},
		},
		{
			"ShouldHandleSessionManagement",
			&SuiteBuilder{"authelia", "session-management", "Session Management", true, "4.40", "implicit", "one_factor", suiteURL, autheliaURL},
			Suite{
				Name: "conformance-session-management",
				Plan: Plan{
					Name:        "oidcc-session-management-certification-test-plan",
					Alias:       "conformance-session-management-authelia440",
					Description: "Authelia 4.40 Session Management Certification Profile",
					Publish:     "summary",
					Variant: &PlanVariant{
						ClientRegistration: "static_client",
						ResponseType:       "code",
					},
					Server: PlanServer{
						DiscoveryURL:                  "https://auth.example.com/.well-known/openid-configuration",
						AllowUnexpectedMetadataFields: []string{"refresh_token_expiration_types_supported"},
					},
					Client: &PlanClient{
						ID:     "conformance-certification-session-management-authelia440",
						Secret: "present",
					},
					ClientAlternate: &PlanClient{
						ID:     "conformance-certification-session-management-authelia440-alt",
						Secret: "present",
					},
					ClientSecretPost: &PlanClient{
						ID:     "conformance-certification-session-management-authelia440-post",
						Secret: "present",
					},
				},
				Clients: []schema.IdentityProvidersOpenIDConnectClient{
					{
						ID:     "conformance-certification-session-management-authelia440",
						Name:   "Authelia 4.40 Session Management Certification Profile",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-session-management-authelia440/callback",
						},
						PostLogoutRedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-session-management-authelia440/post_logout_redirect",
						},
						ResponseModes:           []string{"query", "query.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-session-management-authelia440-alt",
						Name:   "Authelia 4.40 Session Management Certification Profile (Alternate)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-session-management-authelia440/callback",
						},
						PostLogoutRedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-session-management-authelia440/post_logout_redirect",
						},
						ResponseModes:           []string{"query", "query.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_basic",
					},
					{
						ID:     "conformance-certification-session-management-authelia440-post",
						Name:   "Authelia 4.40 Session Management Certification Profile (Secret Post)",
						Secret: secret,
						RedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-session-management-authelia440/callback",
						},
						PostLogoutRedirectURIs: []string{
							"https://conformance.example.com/test/a/conformance-session-management-authelia440/post_logout_redirect",
						},
						ResponseModes:           []string{"query", "query.jwt"},
						ResponseTypes:           []string{"code"},
						GrantTypes:              []string{"authorization_code", "refresh_token"},
						TokenEndpointAuthMethod: "client_secret_post",
					},
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := tc.have.Build()

			assert.Equal(t, tc.expected.Name, actual.Name)
			assert.Equal(t, tc.expected.Plan.Name, actual.Plan.Name)
			assert.Equal(t, tc.expected.Plan.Variant, actual.Plan.Variant)

			assert.Equal(t, tc.expected.Plan.Alias, actual.Plan.Alias)
			assert.Equal(t, tc.expected.Plan.Description, actual.Plan.Description)
			assert.Equal(t, tc.expected.Plan.Publish, actual.Plan.Publish)
			assert.Equal(t, tc.expected.Plan.Server, actual.Plan.Server)

			require.Equal(t, len(tc.expected.Clients), len(actual.Clients))

			for i, expected := range tc.expected.Clients {
				assert.Equal(t, expected.ID, actual.Clients[i].ID)
				assert.Equal(t, expected.Name, actual.Clients[i].Name)
				assert.Equal(t, expected.Secret.Valid(), actual.Clients[i].Secret.Valid())

				assert.Equal(t, expected.RedirectURIs, actual.Clients[i].RedirectURIs)
				assert.Equal(t, expected.PostLogoutRedirectURIs, actual.Clients[i].PostLogoutRedirectURIs)
				assert.Equal(t, expected.FrontChannelLogoutURI, actual.Clients[i].FrontChannelLogoutURI)
				assert.Equal(t, expected.FrontChannelLogoutSessionRequired, actual.Clients[i].FrontChannelLogoutSessionRequired)
				assert.Equal(t, expected.ResponseModes, actual.Clients[i].ResponseModes)
				assert.Equal(t, expected.ResponseTypes, actual.Clients[i].ResponseTypes)
				assert.Equal(t, expected.GrantTypes, actual.Clients[i].GrantTypes)
				assert.Equal(t, expected.TokenEndpointAuthMethod, actual.Clients[i].TokenEndpointAuthMethod)
			}

			if tc.expected.Plan.Client != nil {
				require.NotNil(t, actual.Plan.Client)
				assert.Equal(t, tc.expected.Plan.Client.ID, actual.Plan.Client.ID)

				if len(tc.expected.Plan.Client.Secret) != 0 {
					assert.NotEmpty(t, actual.Plan.Client.Secret)
				} else {
					assert.Empty(t, actual.Plan.Client.Secret)
				}
			} else {
				assert.Nil(t, actual.Plan.Client)
			}

			if tc.expected.Plan.ClientAlternate != nil {
				require.NotNil(t, actual.Plan.ClientAlternate)
				assert.Equal(t, tc.expected.Plan.ClientAlternate.ID, actual.Plan.ClientAlternate.ID)
			} else {
				assert.Nil(t, actual.Plan.ClientAlternate)
			}

			if tc.expected.Plan.ClientSecretPost != nil {
				require.NotNil(t, actual.Plan.ClientSecretPost)
				assert.Equal(t, tc.expected.Plan.ClientSecretPost.ID, actual.Plan.ClientSecretPost.ID)
			} else {
				assert.Nil(t, actual.Plan.ClientSecretPost)
			}
		})
	}
}

func TestBuilders(t *testing.T) {
	suiteURL := &url.URL{Scheme: "https", Host: "conformance.example.com"}
	autheliaURL := &url.URL{Scheme: "https", Host: "auth.example.com"}

	builders := Builders("4.40", "implicit", "one_factor", "authelia", suiteURL, autheliaURL)

	names := make([]string, len(builders))

	for i, builder := range builders {
		names[i] = builder.Name

		assert.True(t, builder.Certification, builder.Name)
		assert.Equal(t, "authelia", builder.Brand, builder.Name)
		assert.Equal(t, "4.40", builder.Version, builder.Name)
		assert.Equal(t, "implicit", builder.Consent, builder.Name)
		assert.Equal(t, "one_factor", builder.Policy, builder.Name)
		assert.Equal(t, autheliaURL, builder.AutheliaURL, builder.Name)

		if builder.Name == NameConfig {
			assert.Nil(t, builder.SuiteURL, "the config profile registers no clients, so it has no suite to redirect to")
		} else {
			assert.Equal(t, suiteURL, builder.SuiteURL, builder.Name)
		}
	}

	assert.Equal(t, []string{NameConfig, NameBasic, NameBasicFormPost, NameHybrid, NameHybridFormPost, NameImplicit, NameImplicitFormPost, NameRPInitiatedLogout, NameBackChannelLogout, NameFrontChannelLogout, NameSessionManagement}, names)
}
