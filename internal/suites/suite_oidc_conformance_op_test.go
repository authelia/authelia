// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.yaml.in/yaml/v4"

	"github.com/authelia/authelia/v4/internal/oidc/conformance"
	"github.com/authelia/authelia/v4/internal/utils"
)

func TestOIDCConformanceOPSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewOIDCConformanceOPSuite())
}

func TestOIDCConformanceOPGenerateRoundTrip(t *testing.T) {
	t.Setenv("SUITE_TMP_PATH", t.TempDir())

	require.NoError(t, oidcConformanceOPGenerate())

	plans, err := oidcConformanceReadPlans(oidcConformanceOPPlansFile)
	require.NoError(t, err)

	expected := map[string]struct {
		plan    string
		variant bool
	}{
		conformance.NameConfig:             {"oidcc-config-certification-test-plan", false},
		conformance.NameBasic:              {"oidcc-basic-certification-test-plan", true},
		conformance.NameBasicFormPost:      {"oidcc-formpost-basic-certification-test-plan", true},
		conformance.NameHybrid:             {"oidcc-hybrid-certification-test-plan", true},
		conformance.NameHybridFormPost:     {"oidcc-formpost-hybrid-certification-test-plan", true},
		conformance.NameImplicit:           {"oidcc-implicit-certification-test-plan", true},
		conformance.NameImplicitFormPost:   {"oidcc-formpost-implicit-certification-test-plan", true},
		conformance.NameRPInitiatedLogout:  {"oidcc-rp-initiated-logout-certification-test-plan", true},
		conformance.NameBackChannelLogout:  {"oidcc-backchannel-rp-initiated-logout-certification-test-plan", true},
		conformance.NameFrontChannelLogout: {"oidcc-frontchannel-rp-initiated-logout-certification-test-plan", true},
		conformance.NameSessionManagement:  {"oidcc-session-management-certification-test-plan", true},
	}

	require.Len(t, plans, len(expected))

	data, err := os.ReadFile(SuiteTmpPath(oidcConformanceOPClientsFile))
	require.NoError(t, err)

	clients := &oidcConformanceClients{}
	require.NoError(t, yaml.Unmarshal(data, clients))

	assert.Nil(t, clients.IdentityProviders.OIDC.MTLS)
	assert.NotContains(t, string(data), "mtls")
	assert.NotContains(t, string(data), "authentication_backend", "the providers are those of the OIDCConformanceRP suite")

	ids := map[string]bool{}

	for _, client := range clients.IdentityProviders.OIDC.Clients {
		ids[client.ID] = true
	}

	require.NotEmpty(t, ids)

	for _, plan := range plans {
		want, ok := expected[plan.Name]

		require.Truef(t, ok, "unexpected profile '%s'", plan.Name)

		assert.Equalf(t, want.plan, plan.PlanName, "the '%s' profile lost its conformance plan name", plan.Name)
		assert.NotEmptyf(t, plan.Plan.Alias, "the '%s' profile lost its alias", plan.Name)
		assert.Emptyf(t, plan.Provider, "the '%s' profile is not one of the relying party", plan.Name)
		assert.NotEmptyf(t, plan.Plan.Server.DiscoveryURL, "the '%s' profile lost its discovery url", plan.Name)

		if want.variant {
			require.NotNilf(t, plan.Variant, "the '%s' profile lost its variant", plan.Name)
			assert.Equal(t, "static_client", plan.Variant.ClientRegistration)

			if plan.Name == conformance.NameRPInitiatedLogout || plan.Name == conformance.NameBackChannelLogout || plan.Name == conformance.NameFrontChannelLogout || plan.Name == conformance.NameSessionManagement {
				assert.Empty(t, plan.Variant.ServerMetadata, "the logout plan fixes the server metadata itself and rejects it being set again")
				assert.Equal(t, "code", plan.Variant.ResponseType, "the logout plan does not fix the response type itself")
			} else {
				assert.Equal(t, "discovery", plan.Variant.ServerMetadata)
			}
		} else {
			assert.Nilf(t, plan.Variant, "the '%s' profile gained a variant", plan.Name)
		}

		if plan.Name == conformance.NameConfig {
			assert.Nil(t, plan.Plan.Client)

			continue
		}

		require.NotNilf(t, plan.Plan.Client, "the '%s' profile lost its client", plan.Name)
		assert.NotEmpty(t, plan.Plan.Client.Secret)
		assert.Truef(t, ids[plan.Plan.Client.ID], "the '%s' profile's client '%s' is not in the generated configuration", plan.Name, plan.Plan.Client.ID)
		require.NotNilf(t, plan.Plan.ClientAlternate, "the '%s' profile lost its alternate client", plan.Name)
		require.NotNilf(t, plan.Plan.ClientSecretPost, "the '%s' profile lost its secret post client", plan.Name)

		assert.Truef(t, ids[plan.Plan.ClientAlternate.ID], "the '%s' profile's alternate client '%s' is not in the generated configuration", plan.Name, plan.Plan.ClientAlternate.ID)
		assert.Truef(t, ids[plan.Plan.ClientSecretPost.ID], "the '%s' profile's secret post client '%s' is not in the generated configuration", plan.Name, plan.Plan.ClientSecretPost.ID)
	}
}

var (
	conformanceAcceptedResults  = []string{"PASSED", "REVIEW", conformanceResultSkipped}
	conformanceAcceptedWarnings = map[string]string{
		// ValidateIdTokenACRClaimAgainstAcrValuesRequest (OIDCC-3.1.2.1, OIDCC-15.1).
		"oidcc-ensure-request-with-acr-values-succeeds": "Authelia does not select an acr from acr_values, which is a voluntary request, so the ID Token carries the fallback acr '0' rather than one of the requested values",
	}
)

func conformanceResultAccepted(acceptedWarnings map[string]string, module, result string) bool {
	if utils.IsStringInSlice(result, conformanceAcceptedResults) {
		return true
	}

	_, ok := acceptedWarnings[module]

	return ok && result == "WARNING"
}

// conformanceOutcomeAccepted reports whether a module passes: the suite drove it without error, it was not interrupted,
// and its result is accepted. A module is interrupted when it stops before running to completion, so its result says
// nothing about the conformance of what it did not get to check.
func conformanceOutcomeAccepted(acceptedWarnings map[string]string, outcome ConformanceOutcome) bool {
	return outcome.Err == nil && outcome.Status != conformanceStatusInterrupted && conformanceResultAccepted(acceptedWarnings, outcome.Module, outcome.Result)
}

const (
	conformanceResultSkipped     = "SKIPPED"
	conformanceDiagnosticTimeout = time.Second * 30
	conformancePlanTimeout       = time.Minute * 75
	conformanceDrainTimeout      = time.Second * 45
	conformanceArchiveDir        = "oidc-conformance-plans"
)

type OIDCConformanceOPSuite struct {
	*ConformanceSuite
}

func NewOIDCConformanceOPSuite() *OIDCConformanceOPSuite {
	return &OIDCConformanceOPSuite{
		ConformanceSuite: NewConformanceSuite(oidcConformanceOPSuiteName, oidcConformanceOPPlansFile, conformanceAcceptedWarnings),
	}
}

// TestConfig runs the Config OP certification profile.
func (s *OIDCConformanceOPSuite) TestConfig() {
	s.assertPlan(conformance.NameConfig)
}

// TestBasic runs the Basic OP certification profile.
func (s *OIDCConformanceOPSuite) TestBasic() {
	s.assertPlan(conformance.NameBasic)
}

// TestBasicFormPost runs the Basic OP certification profile with the form post response mode.
func (s *OIDCConformanceOPSuite) TestBasicFormPost() {
	s.assertPlan(conformance.NameBasicFormPost)
}

// TestHybrid runs the Hybrid OP certification profile.
func (s *OIDCConformanceOPSuite) TestHybrid() {
	s.assertPlan(conformance.NameHybrid)
}

// TestHybridFormPost runs the Hybrid OP certification profile with the form post response mode.
func (s *OIDCConformanceOPSuite) TestHybridFormPost() {
	s.assertPlan(conformance.NameHybridFormPost)
}

// TestImplicit runs the Implicit OP certification profile.
func (s *OIDCConformanceOPSuite) TestImplicit() {
	s.assertPlan(conformance.NameImplicit)
}

// TestImplicitFormPost runs the Implicit OP certification profile with the form post response mode.
func (s *OIDCConformanceOPSuite) TestImplicitFormPost() {
	s.assertPlan(conformance.NameImplicitFormPost)
}

func (s *OIDCConformanceOPSuite) TestRPInitiatedLogout() {
	s.assertPlan(conformance.NameRPInitiatedLogout)
}

func (s *OIDCConformanceOPSuite) TestBackChannelLogout() {
	s.assertPlan(conformance.NameBackChannelLogout)
}

func (s *OIDCConformanceOPSuite) TestFrontChannelLogout() {
	s.assertPlan(conformance.NameFrontChannelLogout)
}

func (s *OIDCConformanceOPSuite) TestSessionManagement() {
	s.assertPlan(conformance.NameSessionManagement)
}

func conformanceArchiveReference(plan, liveURL string) string {
	if build, job := os.Getenv("BUILDKITE_BUILD_URL"), os.Getenv("BUILDKITE_JOB_ID"); os.Getenv("CI") == t && build != "" && job != "" {
		return fmt.Sprintf("%s/%s in the job's artifacts: %s/waterfall?jid=%s&tab=artifacts", conformanceArchiveDir, conformanceArchiveName(plan), build, job)
	}

	return fmt.Sprintf("%s, or the live log while the suite is up: %s", conformanceArchivePath(plan), liveURL)
}

func conformancePlanSummary(plan string, accepted, failed, skipped int) string {
	return fmt.Sprintf("Plan '%s': %d accepted, %d failed, %d skipped", plan, accepted, failed, skipped)
}

func conformanceArchiveName(plan string) string {
	return fmt.Sprintf("conformance-%s.zip", plan)
}

func conformanceArchivePath(plan string) string {
	if os.Getenv("CI") == t {
		return filepath.Join("../..", conformanceArchiveDir, conformanceArchiveName(plan))
	}

	return filepath.Join(os.TempDir(), "authelia-suites-"+conformanceArchiveDir, composeProjectName(), conformanceArchiveName(plan))
}
