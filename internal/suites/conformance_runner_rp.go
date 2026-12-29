// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/authelia/authelia/v4/internal/oidc/conformance"
)

// NewConformanceRelyingPartyRunner returns a ConformanceRunner for one Relying Party plan. Its modules are driven by
// signing in to Authelia with the external provider identified by provider, which is the conformance suite itself, or
// with the one providers has for the module. The sign ins are spaced by conformanceRelyingPartyKeysInterval when
// responseType returns the ID Token in the authorization response.
func NewConformanceRelyingPartyRunner(client *ConformanceClient, browser *ConformanceBrowser, planID string, modules []ConformancePlanModule, provider string, providers map[string]string, responseType string) *ConformanceRunner {
	runner := NewConformanceRunner(client, browser, planID, modules)

	user, link := conformanceRelyingPartyUsers[provider]

	runner.relyingParty = &conformanceRelyingParty{provider: provider, providers: providers, user: user, link: link}

	if slices.Contains(strings.Fields(responseType), "id_token") {
		runner.relyingParty.interval = conformanceRelyingPartyKeysInterval
	}

	return runner
}

func conformanceModulesForResponseType(modules []ConformancePlanModule, responseType string) (filtered []ConformancePlanModule) {
	if responseType == "" {
		return modules
	}

	for _, module := range modules {
		if module.Variant["response_type"] == responseType {
			filtered = append(filtered, module)
		}
	}

	if responseType == "id_token" {
		if i := slices.IndexFunc(filtered, func(module ConformancePlanModule) bool {
			return module.TestModule == conformanceRelyingPartyFirstModule
		}); i > 0 {
			first := filtered[i]
			filtered = slices.Insert(slices.Delete(filtered, i, i+1), 0, first)
		}
	}

	return filtered
}

func (r *ConformanceRunner) signInWithProvider(ctx context.Context, id, module string) (err error) {
	if r.browser == nil {
		return errors.New("the module needs a browser but the runner has none")
	}

	if module == conformanceRelyingPartyInitiateLoginModule {
		return r.initiateLogin(ctx, id, module)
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

	if returned, logout := conformanceRelyingPartyRPInitiatedLogouts[module]; logout {
		return r.logoutOfProvider(ctx, id, returned)
	}

	if ended, logout := conformanceRelyingPartyLogouts[module]; logout {
		return r.logoutWithProvider(ctx, id, ended)
	}

	return nil
}

// linkBeforeLogout links the identity with an instance of the module which is then abandoned. The session which links an
// identity is one which signed in with a password, so a logout is never about it, and a module which logs the user out
// only permits one sign in.
func (r *ConformanceRunner) linkBeforeLogout(ctx context.Context, module ConformancePlanModule, override ConformanceOverride) (err error) {
	if r.relyingParty == nil || !r.relyingParty.link || r.relyingParty.linked {
		return nil
	}

	_, reported := conformanceRelyingPartyLogouts[module.TestModule]
	_, initiated := conformanceRelyingPartyRPInitiatedLogouts[module.TestModule]

	if !reported && !initiated {
		return nil
	}

	id, state, err := r.createAndAdvance(ctx, module, override)
	if err != nil {
		return err
	}

	if state != conformanceStatusWaiting {
		return fmt.Errorf("the module is in the state '%s' rather than waiting for the identity to be linked", state)
	}

	return r.signInWithProviderLeg(ctx, id, module.TestModule)
}

func (r *ConformanceRunner) logoutOfProvider(ctx context.Context, id string, returned bool) (err error) {
	const target = "https://public.example.com:8080/"

	r.trace.Logf("Module '%s' signing out of Authelia", id)

	if err = r.browser.session.doOpen(ctx, r.browser.page, LoginBaseURL+"/logout?"+url.Values{"rd": {target}}.Encode()); err != nil {
		return fmt.Errorf("error signing out of Authelia: %w", err)
	}

	if _, err = r.client.WaitState(ctx, id, conformanceTerminalStates...); err != nil {
		return err
	}

	expected := LoginBaseURL + "/"

	if returned {
		expected = target
	}

	deadline := time.Now().Add(conformanceSettleTimeout)

	for r.browser.url() != expected {
		if time.Now().After(deadline) {
			return fmt.Errorf("expected the user to be returned to '%s' once they were signed out of the provider but they are at '%s'", expected, r.browser.url())
		}

		time.Sleep(conformanceDriveInterval)
	}

	r.trace.Logf("Module '%s' returned the user to '%s'", id, expected)

	if err = r.browser.session.doOpen(ctx, r.browser.page, LoginBaseURL+"/"); err != nil {
		return err
	}

	username, level, err := r.browser.session.doGetSessionState(r.browser.page)

	switch {
	case err != nil:
		return fmt.Errorf("error reading the session state after signing out: %w", err)
	case username != "" || level != 0:
		return fmt.Errorf("expected the account '%s' to be signed out of Authelia but it is not", username)
	default:
		return nil
	}
}

func (r *ConformanceRunner) logoutWithProvider(ctx context.Context, id string, ended bool) (err error) {
	observer := r.relyingParty.observer

	var session string

	if observer != nil {
		if session, err = observer.SignedIn(ctx, r.browser); err != nil {
			return fmt.Errorf("error signing in to the client of Authelia: %w", err)
		}
	}

	entries, err := r.client.Log(ctx, id)
	if err != nil {
		return err
	}

	uri, err := conformanceRelyingPartyEndSessionURL(entries, LoginBaseURL+"/")
	if err != nil {
		return err
	}

	r.trace.Logf("Module '%s' signing out of the provider", id)

	if err = r.endSessionAtProvider(ctx, id, uri); err != nil {
		return err
	}

	if err = r.browser.session.doOpen(ctx, r.browser.page, LoginBaseURL+"/"); err != nil {
		return err
	}

	username, level, err := r.browser.session.doGetSessionState(r.browser.page)
	if err != nil {
		return fmt.Errorf("error reading the session state after signing out of the provider: %w", err)
	}

	r.trace.Logf("Module '%s' left the account '%s' signed in at level %d after the logout", id, username, level)

	switch {
	case ended && (username != "" || level != 0):
		return fmt.Errorf("expected Authelia to end the session of the account '%s' when the provider reported the logout but it did not", username)
	case !ended && !ConformanceRelyingPartyAuthenticated(username, level, r.relyingParty.user.username):
		return errors.New("expected Authelia to refuse the logout and retain the session but it did not")
	}

	if observer != nil {
		return observer.SignedOut(ctx, session, ended)
	}

	return nil
}

func (r *ConformanceRunner) endSessionAtProvider(ctx context.Context, id, uri string) (err error) {
	stop, err := r.browser.correctFrontChannelLogout()
	if err != nil {
		return err
	}

	defer stop()

	if err = r.browser.session.doOpen(ctx, r.browser.page, uri); err != nil {
		return fmt.Errorf("error signing out of the provider: %w", err)
	}

	_, err = r.client.WaitState(ctx, id, conformanceTerminalStates...)

	return err
}

func conformanceRelyingPartyEndSessionURL(entries []ConformanceLogEntry, redirect string) (uri string, err error) {
	var endpoint, hint string

	for _, entry := range entries {
		if server, ok := entry.Fields["server_configuration"].(map[string]any); ok && endpoint == "" {
			endpoint, _ = server["end_session_endpoint"].(string)
		}

		if value, ok := entry.Fields["end_session_endpoint"].(string); ok && endpoint == "" {
			endpoint = value
		}

		if token, ok := entry.Fields["id_token"].(map[string]any); ok {
			if value, _ := token["verifiable_jws"].(string); value != "" {
				hint = value
			}
		}
	}

	if endpoint == "" || hint == "" {
		return "", fmt.Errorf("the module did not log an end session endpoint (found %t) and an ID Token (found %t)", endpoint != "", hint != "")
	}

	return endpoint + "?" + url.Values{"id_token_hint": {hint}, "post_logout_redirect_uri": {redirect}, "state": {"conformance"}}.Encode(), nil
}

func (r *ConformanceRunner) initiateLogin(ctx context.Context, id, module string) (err error) {
	status, err := r.client.BrowserStatus(ctx, id)
	if err != nil {
		return err
	}

	if len(status.URLs) != 1 {
		return fmt.Errorf("expected the module to ask for one URL to be visited but it asked for %d", len(status.URLs))
	}

	uri := status.URLs[0]

	r.trace.Logf("Module '%s' initiating a login with '%s'", id, uri)

	if err = r.client.Visit(ctx, id, uri); err != nil {
		return err
	}

	leg, err := r.browser.InitiateLogin(ctx, LoginBaseURL, r.relyingParty.providerOf(module), uri)
	if err != nil {
		return err
	}

	// The identity isn't linked to an account, so Authelia accepts it by proposing the link.
	leg.Accepted = leg.Proposed

	return ConformanceAssertRelyingPartyLeg(module, leg)
}

func (r *ConformanceRunner) signInWithProviderLeg(ctx context.Context, id, module string) (err error) {
	rp := r.relyingParty
	provider := rp.providerOf(module)

	if err = rp.wait(ctx); err != nil {
		return err
	}

	defer func() {
		rp.last = time.Now()
	}()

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
		"oidcc-client-test-nonce-unless-code-flow":                   true,
		"oidcc-client-test-invalid-athash":                           false,
		"oidcc-client-test-missing-athash":                           false,
		"oidcc-client-test-invalid-chash":                            false,
		"oidcc-client-test-missing-chash":                            false,
		"oidcc-client-test-scope-userinfo-claims":                    true,
		"oidcc-client-test-client-secret-basic":                      true,
		"oidcc-client-test-signing-key-rotation-just-before-signing": true,
		"oidcc-client-test-signing-key-rotation":                     true,
		"oidcc-client-test-request-uri-signed-rs256":                 true,
		"oidcc-client-test-request-uri-signed-none":                  true,
		"oidcc-client-test-userinfo-signed":                          true,
		"oidcc-client-test-rp-backchannel-rpinitlogout":              true,
		"oidcc-client-test-rp-frontchannel-rpinitlogout":             true,
		conformanceRelyingPartyInitiateLoginModule:                   true,
		"oidcc-client-test-rp-init-logout":                           true,
		"oidcc-client-test-rp-init-logout-other-state":               true,
		"oidcc-client-test-rp-init-logout-no-state":                  true,
		"oidcc-client-test-rp-backchannel-rpinitlogout-alg-none":     true,
		"oidcc-client-test-rp-backchannel-rpinitlogout-no-event":     true,
		"oidcc-client-test-rp-backchannel-rpinitlogout-with-nonce":   true,
		"oidcc-client-test-rp-backchannel-rpinitlogout-wrong-alg":    true,
		"oidcc-client-test-rp-backchannel-rpinitlogout-wrong-aud":    true,
		"oidcc-client-test-rp-backchannel-rpinitlogout-wrong-event":  true,
		"oidcc-client-test-rp-backchannel-rpinitlogout-wrong-iss":    true,
	}

	conformanceRelyingPartyLogouts = map[string]bool{
		"oidcc-client-test-rp-frontchannel-rpinitlogout":            true,
		"oidcc-client-test-rp-backchannel-rpinitlogout":             true,
		"oidcc-client-test-rp-backchannel-rpinitlogout-alg-none":    false,
		"oidcc-client-test-rp-backchannel-rpinitlogout-no-event":    false,
		"oidcc-client-test-rp-backchannel-rpinitlogout-with-nonce":  false,
		"oidcc-client-test-rp-backchannel-rpinitlogout-wrong-alg":   false,
		"oidcc-client-test-rp-backchannel-rpinitlogout-wrong-aud":   false,
		"oidcc-client-test-rp-backchannel-rpinitlogout-wrong-event": false,
		"oidcc-client-test-rp-backchannel-rpinitlogout-wrong-iss":   false,
	}

	conformanceRelyingPartyRPInitiatedLogouts = map[string]bool{
		"oidcc-client-test-rp-init-logout":             true,
		"oidcc-client-test-rp-init-logout-other-state": false,
		"oidcc-client-test-rp-init-logout-no-state":    false,
	}

	conformanceRelyingPartyStarted = map[string]bool{
		"oidcc-client-test-discovery-openid-config":   true,
		"oidcc-client-test-discovery-jwks-uri-keys":   true,
		"oidcc-client-test-discovery-issuer-mismatch": true,
		"oidcc-client-test-discovery-webfinger-acct":  true,
		"oidcc-client-test-discovery-webfinger-url":   true,
		"oidcc-client-test-dynamic-registration":      true,
	}

	conformanceRelyingPartyLegs = map[string]int{
		"oidcc-client-test-signing-key-rotation": 2,
	}

	conformanceRelyingPartyUsers = map[string]conformanceRelyingPartyUser{
		"conformance-" + conformance.NameRelyingPartyBasic:                {username: "harry", email: "harry.potter@authelia.com"},
		"conformance-" + conformance.NameRelyingPartyBasicFormPost:        {username: "bob", email: "bob.dylan@authelia.com"},
		"conformance-" + conformance.NameRelyingPartyImplicitIDToken:      {username: "hermione", email: "hermione.granger@authelia.com"},
		"conformance-" + conformance.NameRelyingPartyImplicitIDTokenToken: {username: "ron", email: "ron.weasley@authelia.com"},
		"conformance-" + conformance.NameRelyingPartyHybridIDToken:        {username: "ginny", email: "ginny.weasley@authelia.com"},
		"conformance-" + conformance.NameRelyingPartyHybridToken:          {username: "luna", email: "luna.lovegood@authelia.com"},
		"conformance-" + conformance.NameRelyingPartyHybridIDTokenToken:   {username: "neville", email: "neville.longbottom@authelia.com"},
		"conformance-" + conformance.NameRelyingPartyBackChannelLogout:    {username: "james", email: "james.dean@authelia.com"},
		"conformance-" + conformance.NameRelyingPartyFrontChannelLogout:   {username: "draco", email: "draco.malfoy@authelia.com"},
		"conformance-" + conformance.NameRelyingPartyRPInitiatedLogout:    {username: "cedric", email: "cedric.diggory@authelia.com"},
	}
)

type conformanceRelyingPartyUser struct {
	username string
	email    string
}

type conformanceRelyingPartyObserver interface {
	SignedIn(ctx context.Context, browser *ConformanceBrowser) (session string, err error)

	SignedOut(ctx context.Context, session string, ended bool) (err error)
}

type conformanceRelyingParty struct {
	provider  string
	providers map[string]string
	user      conformanceRelyingPartyUser
	link      bool
	linked    bool
	observer  conformanceRelyingPartyObserver

	interval time.Duration
	last     time.Time
}

func (rp *conformanceRelyingParty) wait(ctx context.Context) (err error) {
	if rp.interval == 0 || rp.last.IsZero() {
		return nil
	}

	timer := time.NewTimer(time.Until(rp.last.Add(rp.interval)))
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (rp *conformanceRelyingParty) providerOf(module string) string {
	if provider, ok := rp.providers[module]; ok {
		return provider
	}

	return rp.provider
}
