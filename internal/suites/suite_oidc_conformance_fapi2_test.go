// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.yaml.in/yaml/v4"

	"github.com/authelia/authelia/v4/internal/oidc/conformance"
)

func TestOIDCConformanceFAPI2Suite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping suite test in short mode")
	}

	suite.Run(t, NewOIDCConformanceFAPI2Suite())
}

func TestOIDCConformanceFAPI2GenerateRoundTrip(t *testing.T) {
	t.Setenv("SUITE_TMP_PATH", t.TempDir())

	require.NoError(t, oidcConformanceFAPI2Generate())

	plans, err := oidcConformanceReadPlans(oidcConformanceFAPI2PlansFile)
	require.NoError(t, err)

	require.Len(t, plans, 1)

	plan := plans[0]

	assert.Equal(t, conformance.NameFAPI2SecurityProfile, plan.Name)
	assert.Equal(t, "fapi2-security-profile-final-test-plan", plan.PlanName)
	require.NotNil(t, plan.Variant)
	assert.Equal(t, "dpop", plan.Variant.SenderConstrain)
	require.NotNil(t, plan.Plan.Client)
	require.NotNil(t, plan.Plan.ClientAlternate)

	data, err := os.ReadFile(SuiteTmpPath(oidcConformanceFAPI2ClientsFile))
	require.NoError(t, err)

	clients := &oidcConformanceClients{}
	require.NoError(t, yaml.Unmarshal(data, clients))

	require.Len(t, clients.IdentityProviders.OIDC.Clients, 2)

	ids := []string{clients.IdentityProviders.OIDC.Clients[0].ID, clients.IdentityProviders.OIDC.Clients[1].ID}

	assert.ElementsMatch(t, []string{plan.Plan.Client.ID, plan.Plan.ClientAlternate.ID}, ids)

	raw := map[string]any{}
	require.NoError(t, yaml.Unmarshal(data, &raw))
	assert.NotContains(t, raw, "authentication_backend")

	_, err = os.Stat(SuiteTmpPath(oidcConformancePlansFile))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestOIDCConformanceFAPI2ComposeFiles(t *testing.T) {
	testCases := []struct {
		name     string
		host     string
		expected []string
	}{
		{
			"ShouldIncludeMongoDBWhenNoHost",
			"",
			[]string{
				"internal/suites/compose.yml",
				"internal/suites/OIDCConformanceFAPI2/compose.yml",
				"internal/suites/example/compose/authelia/compose.backend.{}.yml",
				"internal/suites/example/compose/authelia/compose.frontend.{}.yml",
				"internal/suites/example/compose/nginx/backend/compose.yml",
				"internal/suites/example/compose/nginx/portal/compose.yml",
				"internal/suites/example/compose/smtp/compose.yml",
				"internal/suites/example/compose/redis/compose.yml",
				"internal/suites/example/compose/postgres/compose.yml",
				"internal/suites/OIDCConformance/compose.mongodb.yml",
			},
		},
		{
			"ShouldExcludeMongoDBWithHost",
			"mongodb.example.com",
			[]string{
				"internal/suites/compose.yml",
				"internal/suites/OIDCConformanceFAPI2/compose.yml",
				"internal/suites/example/compose/authelia/compose.backend.{}.yml",
				"internal/suites/example/compose/authelia/compose.frontend.{}.yml",
				"internal/suites/example/compose/nginx/backend/compose.yml",
				"internal/suites/example/compose/nginx/portal/compose.yml",
				"internal/suites/example/compose/smtp/compose.yml",
				"internal/suites/example/compose/redis/compose.yml",
				"internal/suites/example/compose/postgres/compose.yml",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, oidcConformanceFAPI2ComposeFiles(tc.host))
		})
	}
}

var conformanceFAPI2AcceptedWarnings = map[string]string{}

// OIDCConformanceFAPI2Suite runs the OpenID Foundation conformance suite's FAPI 2.0 Security Profile plan against
// Authelia.
type OIDCConformanceFAPI2Suite struct {
	*ConformanceSuite
}

// NewOIDCConformanceFAPI2Suite returns a new *OIDCConformanceFAPI2Suite.
func NewOIDCConformanceFAPI2Suite() *OIDCConformanceFAPI2Suite {
	return &OIDCConformanceFAPI2Suite{
		ConformanceSuite: NewConformanceSuite(oidcConformanceFAPI2SuiteName, oidcConformanceFAPI2PlansFile, conformanceFAPI2AcceptedWarnings),
	}
}

// TestFAPI2SecurityProfile runs the FAPI 2.0 Security Profile plan.
func (s *OIDCConformanceFAPI2Suite) TestFAPI2SecurityProfile() {
	s.assertPlan(conformance.NameFAPI2SecurityProfile)
}
