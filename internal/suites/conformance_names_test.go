// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConformanceSubtestNames(t *testing.T) {
	testCases := []struct {
		name     string
		have     []ConformancePlanModule
		expected []string
	}{
		{
			"ShouldStripPrefixAndPascalCase",
			[]ConformancePlanModule{{TestModule: "oidcc-server"}},
			[]string{"Server"},
		},
		{
			"ShouldPascalCaseEverySegment",
			[]ConformancePlanModule{{TestModule: "oidcc-ensure-request-without-nonce-succeeds-for-code-flow"}},
			[]string{"EnsureRequestWithoutNonceSucceedsForCodeFlow"},
		},
		{
			"ShouldKeepDigits",
			[]ConformancePlanModule{{TestModule: "oidcc-max-age-10000"}},
			[]string{"MaxAge10000"},
		},
		{
			"ShouldHandleModulesWithoutThePrefix",
			[]ConformancePlanModule{{TestModule: "oidcc-config-certification"}, {TestModule: "discovery-issuer-not-matching-config"}},
			[]string{"ConfigCertification", "DiscoveryIssuerNotMatchingConfig"},
		},
		{
			"ShouldNotSuffixUniqueModules",
			[]ConformancePlanModule{
				{TestModule: "oidcc-server", Variant: map[string]string{"response_type": "code"}},
				{TestModule: "oidcc-scope-address", Variant: map[string]string{"response_type": "code"}},
			},
			[]string{"Server", "ScopeAddress"},
		},
		{
			"ShouldSuffixRepeatedModulesWithTheirVariant",
			[]ConformancePlanModule{
				{TestModule: "oidcc-server", Variant: map[string]string{"response_type": "code id_token"}},
				{TestModule: "oidcc-server", Variant: map[string]string{"response_type": "code id_token token"}},
			},
			[]string{"ServerCodeIdToken", "ServerCodeIdTokenToken"},
		},
		{
			"ShouldOrderVariantKeysDeterministically",
			[]ConformancePlanModule{
				{TestModule: "oidcc-server", Variant: map[string]string{"response_type": "code", "response_mode": "form_post"}},
				{TestModule: "oidcc-server", Variant: map[string]string{"response_type": "code", "response_mode": "query"}},
			},
			[]string{"ServerFormPostCode", "ServerQueryCode"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, ConformanceSubtestNames(tc.have))
		})
	}
}

func TestConformanceResultAccepted(t *testing.T) {
	testCases := []struct {
		name     string
		accepted map[string]string
		module   string
		result   string
		expected bool
	}{
		{"ShouldAcceptPassedFromAnyModule", conformanceAcceptedWarnings, "oidcc-server", "PASSED", true},
		{"ShouldAcceptReviewFromAnyModule", conformanceAcceptedWarnings, "oidcc-server", "REVIEW", true},
		{"ShouldAcceptSkippedFromAnyModule", conformanceAcceptedWarnings, "oidcc-server", "SKIPPED", true},
		{"ShouldAcceptAWarningFromAListedModule", conformanceAcceptedWarnings, "oidcc-ensure-request-with-acr-values-succeeds", "WARNING", true},
		{"ShouldRejectAWarningFromAnUnlistedModule", conformanceAcceptedWarnings, "oidcc-scope-profile", "WARNING", false},
		{"ShouldRejectAFailureFromAListedModule", conformanceAcceptedWarnings, "oidcc-ensure-request-with-acr-values-succeeds", "FAILED", false},
		{"ShouldRejectAFailure", conformanceAcceptedWarnings, "oidcc-server", "FAILED", false},
		{"ShouldRejectWarningNotInGivenMap", map[string]string{}, "oidcc-ensure-request-with-acr-values-succeeds", "WARNING", false},
		{"ShouldRejectAnUnknownResult", conformanceAcceptedWarnings, "oidcc-server", "", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, conformanceResultAccepted(tc.accepted, tc.module, tc.result))
		})
	}

	for module, reason := range conformanceAcceptedWarnings {
		assert.NotEmptyf(t, reason, "the WARNING accepted from '%s' must say why it is expected", module)
	}
}

func TestConformanceArchivePath(t *testing.T) {
	t.Run("ShouldWriteWhereTheCIArtifactPathCollectsIt", func(t *testing.T) {
		t.Setenv("CI", "true")

		assert.Equal(t, filepath.Join("..", "..", "oidc-conformance-plans", "conformance-basic.zip"), conformanceArchivePath("basic"))
	})

	t.Run("ShouldWriteToTheTemporaryDirectoryOutsideCI", func(t *testing.T) {
		t.Setenv("CI", "")

		assert.Equal(t, filepath.Join(os.TempDir(), "authelia-suites-oidc-conformance-plans", composeProjectName(), "conformance-basic.zip"), conformanceArchivePath("basic"))
	})
}

func TestBuildkiteLogMarkers(t *testing.T) {
	t.Run("ShouldMarkGroupsInBuildkiteWhenDebugging", func(t *testing.T) {
		t.Setenv("BUILDKITE", "true")
		t.Setenv("SUITE_DEBUG", "true")

		assert.Equal(t, "--- OIDC Conformance Plan: basic", buildkiteGroup("OIDC Conformance Plan: basic"))
		assert.Equal(t, "^^^ +++", buildkiteExpandGroup())
	})

	t.Run("ShouldMarkNothingInBuildkiteWhenNotDebugging", func(t *testing.T) {
		t.Setenv("BUILDKITE", "true")
		t.Setenv("SUITE_DEBUG", "")

		assert.Empty(t, buildkiteGroup("OIDC Conformance Plan: basic"))
		assert.Empty(t, buildkiteExpandGroup())
	})

	t.Run("ShouldMarkNothingOutsideBuildkite", func(t *testing.T) {
		t.Setenv("BUILDKITE", "")
		t.Setenv("SUITE_DEBUG", "true")

		assert.Empty(t, buildkiteGroup("OIDC Conformance Plan: basic"))
		assert.Empty(t, buildkiteExpandGroup())
	})
}

func TestConformancePlanSummary(t *testing.T) {
	assert.Equal(t, "Plan 'basic': 45 accepted, 2 failed, 1 skipped", conformancePlanSummary("basic", 45, 2, 1))
}

func TestConformanceArchiveReference(t *testing.T) {
	t.Run("ShouldLinkTheJobsArtifactsInBuildkite", func(t *testing.T) {
		t.Setenv("CI", "true")
		t.Setenv("BUILDKITE_BUILD_URL", "https://buildkite.com/authelia/authelia/builds/58611")
		t.Setenv("BUILDKITE_JOB_ID", "0192")

		assert.Equal(t, "oidc-conformance-plans/conformance-basic.zip in the job's artifacts: https://buildkite.com/authelia/authelia/builds/58611/waterfall?jid=0192&tab=artifacts",
			conformanceArchiveReference("basic", "https://conformance.example.com:8443/log-detail.html?log=m1"))
	})

	t.Run("ShouldPointAtTheLiveLogElsewhere", func(t *testing.T) {
		t.Setenv("CI", "")
		t.Setenv("BUILDKITE_BUILD_URL", "")
		t.Setenv("BUILDKITE_JOB_ID", "")

		assert.Equal(t, conformanceArchivePath("basic")+", or the live log while the suite is up: https://conformance.example.com:8443/log-detail.html?log=m1",
			conformanceArchiveReference("basic", "https://conformance.example.com:8443/log-detail.html?log=m1"))
	})
}

func TestOIDCConformanceRelease(t *testing.T) {
	testCases := []struct {
		name                                string
		commit, branch, pullRequest, header string
		expected                            string
	}{
		{"ShouldNameTheReleaseMergedIntoMaster", "7498f635a5f3", "master", "false", "release: v4.39.24 (#13070)", "release v4.39.24 commit 7498f635a5f3"},
		{"ShouldNameTheReleaseWithoutTheVPrefix", "7498f635a5f3", "master", "false", "release: 4.39.24", "release v4.39.24 commit 7498f635a5f3"},
		{"ShouldNameMasterOutsideARelease", "7498f635a5f3", "master", "false", "fix(oidc): something (#13071)", "branch master commit 7498f635a5f3"},
		{"ShouldNotNameAReleaseOutsideMaster", "7498f635a5f3", "release-prep", "13069", "release: v4.39.24", "branch release-prep commit 7498f635a5f3"},
		{"ShouldNameTheBranch", "7498f635a5f3", "ci/oidc-conformance-authelia-login", "13335", "ci(suites): something", "branch ci/oidc-conformance-authelia-login commit 7498f635a5f3"},
		{"ShouldNameThePullRequestOfAnExternalContribution", "7498f635a5f3", "someone:fix-thing", "13336", "fix(oidc): something", "PR #13336 commit 7498f635a5f3"},
		{"ShouldNameTheBranchOfAnExternalContributionWithoutAPullRequest", "7498f635a5f3", "someone:fix-thing", "false", "fix(oidc): something", "branch someone:fix-thing commit 7498f635a5f3"},
		{"ShouldNameOnlyTheCommitOnADetachedHead", "7498f635a5f3", "HEAD", "", "fix(oidc): something", "commit 7498f635a5f3"},
		{"ShouldNameOnlyTheCommitWithoutABranch", "7498f635a5f3", "", "", "", "commit 7498f635a5f3"},
		{"ShouldLeaveTheBuildersVersionWithoutACommit", "", "master", "false", "release: v4.39.24", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, oidcConformanceRelease(tc.commit, tc.branch, tc.pullRequest, tc.header))
		})
	}
}

func TestConformanceOutcomeAccepted(t *testing.T) {
	testCases := []struct {
		name     string
		outcome  ConformanceOutcome
		expected bool
	}{
		{"ShouldAcceptAFinishedPass", ConformanceOutcome{Module: "oidcc-server", Status: "FINISHED", Result: "PASSED"}, true},
		{"ShouldAcceptAFinishedListedWarning", ConformanceOutcome{Module: "oidcc-ensure-request-with-acr-values-succeeds", Status: "FINISHED", Result: "WARNING"}, true},
		{"ShouldRejectAnInterruptedReview", ConformanceOutcome{Module: "oidcc-server", Status: "INTERRUPTED", Result: "REVIEW"}, false},
		{"ShouldRejectAnInterruptedPass", ConformanceOutcome{Module: "oidcc-server", Status: "INTERRUPTED", Result: "PASSED"}, false},
		{"ShouldRejectAFinishedFailure", ConformanceOutcome{Module: "oidcc-server", Status: "FINISHED", Result: "FAILED"}, false},
		{"ShouldRejectASuiteError", ConformanceOutcome{Module: "oidcc-server", Status: "FINISHED", Result: "PASSED", Err: errors.New("stalled")}, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, conformanceOutcomeAccepted(conformanceAcceptedWarnings, tc.outcome))
		})
	}
}
