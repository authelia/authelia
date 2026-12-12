// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"errors"
	"fmt"

	"github.com/authelia/authelia/v4/internal/oidc/conformance"
)

// NewConformanceRelyingPartyRunner returns a ConformanceRunner for one Relying Party plan. Its modules are driven by
// signing in to Authelia with the external provider identified by provider, which is the conformance suite itself, or
// with the one providers has for the module.
func NewConformanceRelyingPartyRunner(client *ConformanceClient, browser *ConformanceBrowser, planID string, modules []ConformancePlanModule, provider string, providers map[string]string) *ConformanceRunner {
	runner := NewConformanceRunner(client, browser, planID, modules)

	user, link := conformanceRelyingPartyUsers[provider]

	runner.relyingParty = &conformanceRelyingParty{provider: provider, providers: providers, user: user, link: link}

	return runner
}

func (r *ConformanceRunner) signInWithProvider(ctx context.Context, id, module string) (err error) {
	if r.browser == nil {
		return errors.New("the module needs a browser but the runner has none")
	}

	if conformanceRelyingPartyStarted[module] {
		provider := r.relyingParty.providerOf(module)

		r.trace.Logf("Module '%s' starting the sign in with the '%s' provider and leaving the outcome to the module", id, provider)

		return r.browser.StartWithProvider(ctx, LoginBaseURL, provider)
	}

	for range max(conformanceRelyingPartyLegs[module], 1) {
		if err = r.signInWithProviderLeg(ctx, id, module); err != nil {
			return err
		}
	}

	return nil
}

func (r *ConformanceRunner) signInWithProviderLeg(ctx context.Context, id, module string) (err error) {
	rp := r.relyingParty
	provider := rp.providerOf(module)

	var leg ConformanceRelyingPartyLeg

	if rp.link && !rp.linked && conformanceRelyingPartyExpectations[module] {
		r.trace.Logf("Module '%s' linking the '%s' provider to the account '%s'", id, provider, rp.user.username)

		if leg, err = r.browser.LinkWithProvider(ctx, LoginBaseURL, provider, rp.user.username, rp.user.email); err != nil {
			return err
		}

		rp.linked = leg.Accepted
	} else {
		r.trace.Logf("Module '%s' signing in with the '%s' provider", id, provider)

		if leg, err = r.browser.SignInWithProvider(ctx, LoginBaseURL, provider, rp.user.username); err != nil {
			return err
		}

		if !rp.link {
			leg.Accepted = leg.Proposed
		}
	}

	r.trace.Logf("Module '%s' callback '%s' redirected to '%s', accepted %t", id, leg.Callback, leg.Location, leg.Accepted)

	return ConformanceAssertRelyingPartyLeg(module, leg)
}

// ConformanceAssertRelyingPartyLeg returns an error when Authelia's treatment of the identity asserted by module is
// not the expected one.
func ConformanceAssertRelyingPartyLeg(module string, leg ConformanceRelyingPartyLeg) error {
	if !leg.Accepted && !leg.Notified {
		return fmt.Errorf("expected Authelia to show an error notification when it rejected the identity asserted by the provider but it did not, redirecting to '%s'", leg.Location)
	}

	expected, ok := conformanceRelyingPartyExpectations[module]

	switch {
	case !ok || expected == leg.Accepted:
		return nil
	case expected:
		return fmt.Errorf("expected Authelia to accept the identity asserted by the provider but it rejected it, redirecting to '%s'", leg.Location)
	default:
		return fmt.Errorf("expected Authelia to reject the identity asserted by the provider but it accepted it, redirecting to '%s'", leg.Location)
	}
}

var (
	conformanceRelyingPartyExpectations = map[string]bool{
		"oidcc-client-test":                                          true,
		"oidcc-client-test-invalid-iss":                              false,
		"oidcc-client-test-missing-sub":                              false,
		"oidcc-client-test-invalid-aud":                              false,
		"oidcc-client-test-missing-iat":                              false,
		"oidcc-client-test-kid-absent-single-jwks":                   true,
		"oidcc-client-test-idtoken-sig-rs256":                        true,
		"oidcc-client-test-idtoken-sig-none":                         false,
		"oidcc-client-test-invalid-sig-rs256":                        false,
		"oidcc-client-test-userinfo-invalid-sub":                     false,
		"oidcc-client-test-nonce-invalid":                            false,
		"oidcc-client-test-scope-userinfo-claims":                    true,
		"oidcc-client-test-client-secret-basic":                      true,
		"oidcc-client-test-signing-key-rotation-just-before-signing": true,
		"oidcc-client-test-signing-key-rotation":                     true,
	}

	conformanceRelyingPartyStarted = map[string]bool{
		"oidcc-client-test-discovery-openid-config":   true,
		"oidcc-client-test-discovery-jwks-uri-keys":   true,
		"oidcc-client-test-discovery-issuer-mismatch": true,
	}

	conformanceRelyingPartyLegs = map[string]int{
		"oidcc-client-test-signing-key-rotation": 2,
	}

	conformanceRelyingPartyUsers = map[string]conformanceRelyingPartyUser{
		"conformance-" + conformance.NameRelyingPartyBasic:         {username: "harry", email: "harry.potter@authelia.com"},
		"conformance-" + conformance.NameRelyingPartyBasicFormPost: {username: "bob", email: "bob.dylan@authelia.com"},
	}
)

type conformanceRelyingPartyUser struct {
	username string
	email    string
}

type conformanceRelyingParty struct {
	provider  string
	providers map[string]string
	user      conformanceRelyingPartyUser
	link      bool
	linked    bool
}

func (rp *conformanceRelyingParty) providerOf(module string) string {
	if provider, ok := rp.providers[module]; ok {
		return provider
	}

	return rp.provider
}
