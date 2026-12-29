// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/oidc/conformance"
)

func TestConformanceRelyingPartyAuthenticated(t *testing.T) {
	testCases := []struct {
		name     string
		username string
		level    int
		expected bool
	}{
		{"ShouldAcceptTheLinkedAccountSignedIn", "harry", 1, true},
		{"ShouldAcceptTheLinkedAccountWithASecondFactor", "harry", 2, true},
		{"ShouldRejectNoSession", "", 0, false},
		{"ShouldRejectAnotherAccount", "john", 1, false},
		{"ShouldRejectTheLinkedAccountWithoutAnAuthenticationLevel", "harry", 0, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, ConformanceRelyingPartyAuthenticated(tc.username, tc.level, "harry"))
		})
	}

	assert.False(t, ConformanceRelyingPartyAuthenticated("", 1, ""), "an account must be expected for a session to count as signed in")
}

func TestConformanceAssertRelyingPartyLeg(t *testing.T) {
	testCases := []struct {
		name     string
		module   string
		accepted bool
		err      string
	}{
		{"ShouldPassAnAcceptedHappyPath", "oidcc-client-test", true, ""},
		{"ShouldFailARejectedHappyPath", "oidcc-client-test", false, "expected Authelia to accept the identity asserted by the provider but it rejected it, redirecting to 'https://login.example.com:8080/'"},
		{"ShouldPassARejectedInvalidIssuer", "oidcc-client-test-invalid-iss", false, ""},
		{"ShouldFailAnAcceptedInvalidUserInfoSubject", "oidcc-client-test-userinfo-invalid-sub", true, "expected Authelia to reject the identity asserted by the provider but it accepted it, redirecting to 'https://login.example.com:8080/'"},
		{"ShouldPassEitherOutcomeOfMultipleMatchingKeys", "oidcc-client-test-kid-absent-multiple-jwks", true, ""},
		{"ShouldPassEitherOutcomeOfMultipleMatchingKeysRejected", "oidcc-client-test-kid-absent-multiple-jwks", false, ""},
		{"ShouldPassAModuleWithoutAnExpectation", "oidcc-client-test-some-future-module", false, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := ConformanceAssertRelyingPartyLeg(tc.module, ConformanceRelyingPartyLeg{Location: "https://login.example.com:8080/", Accepted: tc.accepted, Notified: !tc.accepted})

			if tc.err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.err)
			}
		})
	}
}

func TestConformanceRelyingPartyExpectationsNameClientModules(t *testing.T) {
	for module := range conformanceRelyingPartyExpectations {
		assert.Truef(t, strings.HasPrefix(module, "oidcc-client-test"), "'%s' is not a Relying Party module", module)
	}

	assert.True(t, conformanceRelyingPartyExpectations["oidcc-client-test"], "the first module of each plan is the one the identity is linked in, so it must be one Authelia accepts")
}

func TestConformanceRelyingPartyUsers(t *testing.T) {
	suiteURL, err := url.ParseRequestURI(oidcConformanceBaseURL)
	require.NoError(t, err)

	autheliaURL, err := url.ParseRequestURI(oidcConformanceAutheliaURL)
	require.NoError(t, err)

	usernames, emails := map[string]string{}, map[string]string{}

	for _, builder := range slices.Concat(conformance.RelyingPartyBuilders("k3j2x9ab", "authelia", suiteURL, autheliaURL), conformance.RelyingPartyFrontChannelBuilders("k3j2x9ab", "authelia", suiteURL, autheliaURL), conformance.RelyingPartyLogoutBuilders("k3j2x9ab", "authelia", suiteURL, autheliaURL), conformance.RelyingPartyInitiateLoginBuilders("k3j2x9ab", "authelia", suiteURL, autheliaURL)) {
		if builder.Name == conformance.NameRelyingPartyConfig || builder.Name == conformance.NameRelyingPartyInitiateLogin {
			assert.NotContainsf(t, conformanceRelyingPartyUsers, builder.ProviderID(), "the '%s' provider runs a profile which never links an identity", builder.ProviderID())

			continue
		}

		user, ok := conformanceRelyingPartyUsers[builder.ProviderID()]

		require.Truef(t, ok, "the '%s' provider has no account to link its identity to", builder.ProviderID())
		require.NotEmpty(t, user.username)
		require.NotEmpty(t, user.email)

		assert.NotContainsf(t, usernames, user.username, "the '%s' and '%s' providers link the same account, so their plans would contend for its session", usernames[user.username], builder.ProviderID())
		assert.NotContainsf(t, emails, user.email, "the '%s' and '%s' providers link accounts with the same email, so their plans could read each other's one-time codes", emails[user.email], builder.ProviderID())

		usernames[user.username], emails[user.email] = builder.ProviderID(), builder.ProviderID()

		assert.Containsf(t, readTestFile(t, "OIDCConformanceRP/users.yml"), "  "+user.username+":\n", "the account '%s' is not in the suite's user database", user.username)
		assert.Containsf(t, readTestFile(t, "OIDCConformanceRP/users.yml"), "email: "+user.email+"\n", "the email '%s' is not in the suite's user database", user.email)
	}
}

func TestConformanceRunner_RelyingPartyDrivesWaitingModulesWithTheBrowser(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/runner":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"m1"}`))
		case "/api/runner/m1/wait-state":
			_, _ = w.Write([]byte(`{"state":"WAITING"}`))
		case "/api/info/m1":
			_, _ = w.Write([]byte(`{"_id":"m1","status":"WAITING","result":"UNKNOWN"}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))

	defer server.Close()

	client, err := NewConformanceClient(server.URL)
	require.NoError(t, err)

	runner := NewConformanceRelyingPartyRunner(client, nil, "plan1", []ConformancePlanModule{{TestModule: "oidcc-client-test"}}, "conformance-rp-basic", nil, "")

	require.NotNil(t, runner.relyingParty)
	assert.Equal(t, "harry", runner.relyingParty.user.username)
	assert.True(t, runner.relyingParty.link)
	assert.False(t, runner.relyingParty.linked)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second*30)
	defer cancel()

	var outcomes []ConformanceOutcome

	for outcome := range runner.Run(ctx) {
		outcomes = append(outcomes, outcome)
	}

	require.Len(t, outcomes, 1)

	assert.Equal(t, "ClientTest", outcomes[0].Name)
	assert.Equal(t, "m1", outcomes[0].ID)
	assert.EqualError(t, outcomes[0].Err, "the module needs a browser but the runner has none",
		"a waiting Relying Party module is driven by signing in with the provider, not by visiting the suite's urls")
}

func TestConformanceModulesForResponseType(t *testing.T) {
	modules := []ConformancePlanModule{
		{TestModule: "a", Variant: map[string]string{"response_type": "id_token"}},
		{TestModule: "a", Variant: map[string]string{"response_type": "id_token token"}},
		{TestModule: "b", Variant: map[string]string{"response_type": "id_token"}},
	}

	assert.Equal(t, modules, conformanceModulesForResponseType(modules, ""))
	assert.Equal(t, []ConformancePlanModule{modules[0], modules[2]}, conformanceModulesForResponseType(modules, "id_token"))
	assert.Empty(t, conformanceModulesForResponseType(modules, "code token"))
}

func TestConformanceRelyingPartyWait(t *testing.T) {
	for responseType, expected := range map[string]time.Duration{
		"": 0, "code token": 0,
		"id_token": conformanceRelyingPartyKeysInterval, "id_token token": conformanceRelyingPartyKeysInterval,
		"code id_token": conformanceRelyingPartyKeysInterval, "code id_token token": conformanceRelyingPartyKeysInterval,
	} {
		assert.Equal(t, expected, NewConformanceRelyingPartyRunner(nil, nil, "plan1", nil, "conformance-rp-basic", nil, responseType).relyingParty.interval, responseType)
	}

	ctx, cancel := context.WithCancel(t.Context())

	assert.NoError(t, (&conformanceRelyingParty{interval: time.Hour}).wait(ctx), "the first sign in has none before it to wait for")
	assert.NoError(t, (&conformanceRelyingParty{interval: time.Second, last: time.Now().Add(-time.Minute)}).wait(ctx))

	started := time.Now()

	assert.NoError(t, (&conformanceRelyingParty{interval: 50 * time.Millisecond, last: started}).wait(ctx))
	assert.GreaterOrEqual(t, time.Since(started), 50*time.Millisecond)

	cancel()

	assert.ErrorIs(t, (&conformanceRelyingParty{interval: time.Hour, last: time.Now()}).wait(ctx), context.Canceled)
}

func TestConformanceModulesForResponseTypeShouldStartWithTheModuleWhichNeedsNoKeys(t *testing.T) {
	module := func(name, response string) ConformancePlanModule {
		return ConformancePlanModule{TestModule: name, Variant: map[string]string{"response_type": response}}
	}

	modules := []ConformancePlanModule{
		module("oidcc-client-test", "id_token"), module(conformanceRelyingPartyFirstModule, "id_token"), module("oidcc-client-test-invalid-iss", "id_token"),
		module("oidcc-client-test", "id_token token"), module(conformanceRelyingPartyFirstModule, "id_token token"),
	}

	assert.Equal(t, []ConformancePlanModule{modules[1], modules[0], modules[2]}, conformanceModulesForResponseType(modules, "id_token"))
	assert.Equal(t, modules[3:], conformanceModulesForResponseType(modules, "id_token token"))
	assert.Equal(t, conformanceRelyingPartyFirstModule, modules[1].TestModule, "the modules of the plan must not be reordered")
}

func TestConformanceRelyingPartyEndSessionURL(t *testing.T) {
	entries := []ConformanceLogEntry{
		{Fields: map[string]any{"server_configuration": map[string]any{"end_session_endpoint": "https://op.example.com/end"}}},
		{Fields: map[string]any{"id_token": map[string]any{"verifiable_jws": "first"}}},
		{Fields: map[string]any{"id_token": map[string]any{"claims": "ignored"}}},
		{Fields: map[string]any{"id_token": map[string]any{"verifiable_jws": "second"}}},
	}

	uri, err := conformanceRelyingPartyEndSessionURL(entries, "https://login.example.com:8080/")
	require.NoError(t, err)
	assert.Equal(t, "https://op.example.com/end?id_token_hint=second&post_logout_redirect_uri=https%3A%2F%2Flogin.example.com%3A8080%2F&state=conformance", uri)

	_, err = conformanceRelyingPartyEndSessionURL(entries[:1], "https://login.example.com:8080/")
	assert.EqualError(t, err, "the module did not log an end session endpoint (found true) and an ID Token (found false)")

	_, err = conformanceRelyingPartyEndSessionURL(entries[1:], "https://login.example.com:8080/")
	assert.EqualError(t, err, "the module did not log an end session endpoint (found false) and an ID Token (found true)")
}

func TestConformanceRelyingPartyLogoutsShouldBeExpectedToSignIn(t *testing.T) {
	for module := range conformanceRelyingPartyLogouts {
		assert.Truef(t, conformanceRelyingPartyExpectations[module], "the '%s' module logs the user out so it must be expected to sign in", module)
	}

	for module := range conformanceRelyingPartyRPInitiatedLogouts {
		assert.Truef(t, conformanceRelyingPartyExpectations[module], "the '%s' module logs the user out so it must be expected to sign in", module)
	}
}

func readTestFile(t *testing.T, name string) string {
	t.Helper()

	data, err := os.ReadFile(name)
	require.NoError(t, err)

	return string(data)
}

func TestConformanceRelyingPartyRejected(t *testing.T) {
	testCases := []struct {
		name     string
		location string
		expected bool
	}{
		{"ShouldDetectTheSignInErrorPage", "https://login.example.com:8080/?external_identity_error=true", true},
		{"ShouldDetectTheLinkedAccountsErrorPage", "https://login.example.com:8080/settings/external-identity?external_identity_error=true&link_provider=conformance-rp-basic", true},
		{"ShouldNotDetectTheLinkedAccountsPage", "https://login.example.com:8080/settings/external-identity", false},
		{"ShouldNotDetectAnInvalidLocation", "://", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, ConformanceRelyingPartyRejected(tc.location))
		})
	}
}

func TestConformanceAssertRelyingPartyLegRequiresANotificationForARejection(t *testing.T) {
	for _, module := range []string{"oidcc-client-test-invalid-iss", "oidcc-client-test-kid-absent-multiple-jwks", "oidcc-client-test-some-future-module"} {
		t.Run(module, func(t *testing.T) {
			err := ConformanceAssertRelyingPartyLeg(module, ConformanceRelyingPartyLeg{Location: "https://login.example.com:8080/?external_identity_error=true"})

			assert.EqualError(t, err, "expected Authelia to show an error notification when it rejected the identity asserted by the provider but it did not, redirecting to 'https://login.example.com:8080/?external_identity_error=true'")
		})
	}

	assert.NoError(t, ConformanceAssertRelyingPartyLeg("oidcc-client-test", ConformanceRelyingPartyLeg{Accepted: true}), "an accepted identity is not notified")
}

func TestConformanceRelyingPartyProposed(t *testing.T) {
	testCases := []struct {
		name     string
		location string
		provider string
		expected bool
	}{
		{"ShouldAcceptTheLinkPageForTheProvider", "https://login.example.com:8080/external-identity/link?link_provider=conformance-rp-config", "conformance-rp-config", true},
		{"ShouldRejectTheLinkPageForAnotherProvider", "https://login.example.com:8080/external-identity/link?link_provider=conformance-rp-basic", "conformance-rp-config", false},
		{"ShouldRejectTheLinkPageWithoutAProvider", "https://login.example.com:8080/external-identity/link", "", false},
		{"ShouldRejectTheErrorPage", "https://login.example.com:8080/?external_identity_error=true", "conformance-rp-config", false},
		{"ShouldRejectAnInvalidLocation", "://", "conformance-rp-config", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, ConformanceRelyingPartyProposed(tc.location, tc.provider))
		})
	}
}

func TestConformanceRelyingPartyDiscoveryModulesAreOnlyStarted(t *testing.T) {
	started := map[string]bool{}

	for _, module := range conformance.RelyingPartyDiscoveryModules {
		started[module.Name] = true

		assert.NotContainsf(t, conformanceRelyingPartyExpectations, module.Name, "the '%s' module is only started, so its identity is never asserted", module.Name)
	}

	// Every module of the Dynamic RP profile has a provider of its own, as each of them registers a client.
	for _, module := range conformance.RelyingPartyDynamicModules {
		if _, expected := conformanceRelyingPartyExpectations[module.Name]; !expected {
			started[module.Name] = true
		}
	}

	assert.Equal(t, started, conformanceRelyingPartyStarted, "only the provider of the plan has the redirect uri registered with it, so a module has a provider of its own exactly when it is only started")

	for module, legs := range conformanceRelyingPartyLegs {
		assert.Containsf(t, conformanceRelyingPartyExpectations, module, "the '%s' module has a number of sign ins but no expectation of how Authelia treats its identity", module)
		assert.Greaterf(t, legs, 1, "the '%s' module only needs more sign ins listed when it needs more than one", module)
	}
}

func TestConformanceRelyingPartyProviderOf(t *testing.T) {
	runner := NewConformanceRelyingPartyRunner(nil, nil, "plan1", nil, "conformance-rp-config", map[string]string{"oidcc-client-test-discovery-jwks-uri-keys": "conformance-rp-config-jwks"}, "")

	require.NotNil(t, runner.relyingParty)
	assert.False(t, runner.relyingParty.link)
	assert.Empty(t, runner.relyingParty.user)
	assert.Equal(t, "conformance-rp-config-jwks", runner.relyingParty.providerOf("oidcc-client-test-discovery-jwks-uri-keys"))
	assert.Equal(t, "conformance-rp-config", runner.relyingParty.providerOf("oidcc-client-test-signing-key-rotation"))
}

func TestConformanceRelyingPartyDynamicModulesAreHandled(t *testing.T) {
	for _, module := range conformance.RelyingPartyDynamicModules {
		_, expected := conformanceRelyingPartyExpectations[module.Name]

		assert.NotEqualf(t, expected, conformanceRelyingPartyStarted[module.Name], "the runner has to either start the '%s' module or expect an outcome of it", module.Name)
	}
}
