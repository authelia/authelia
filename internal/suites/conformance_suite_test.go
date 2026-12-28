// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// ConformanceSuite is the reusable base of the OpenID Foundation conformance suites. It creates each plan and drives its
// runner during setup, and asserts the outcome of a plan for the suites that embed it. It has no test methods itself.
type ConformanceSuite struct {
	*RodSuite

	plansFile        string
	acceptedWarnings map[string]string
	client           *ConformanceClient
	cancel           context.CancelFunc
	browsers         []*ConformanceBrowser
	outcomes         map[string]<-chan ConformanceOutcome
	planIDs          map[string]string

	observer conformanceRelyingPartyObserver
}

// NewConformanceSuite returns a new *ConformanceSuite which reads its plans from the given generated plans file and
// accepts a WARNING result from the modules in the given map.
func NewConformanceSuite(name, plansFile string, acceptedWarnings map[string]string) *ConformanceSuite {
	return &ConformanceSuite{
		RodSuite:         NewRodSuite(name),
		plansFile:        plansFile,
		acceptedWarnings: acceptedWarnings,
		outcomes:         map[string]<-chan ConformanceOutcome{},
		planIDs:          map[string]string{},
	}
}

// SetupSuite creates every plan and starts a runner per plan.
func (s *ConformanceSuite) SetupSuite() {
	s.BaseSuite.SetupSuite()

	complete := false

	defer func() {
		if !complete {
			s.release()
		}
	}()

	plans, err := oidcConformanceReadPlans(s.plansFile)
	s.Require().NoError(err)

	s.client, err = NewConformanceClient(oidcConformanceBaseURL)
	s.Require().NoError(err)

	session, err := NewRodSession()
	s.Require().NoError(err)

	s.RodSession = session

	ctx, cancel := context.WithTimeout(context.Background(), conformancePlanTimeout)

	s.cancel = cancel

	for _, plan := range plans {
		plan := plan

		created, err := s.client.CreatePlan(ctx, plan.PlanName, plan.Variant, &plan.Plan)
		s.Require().NoErrorf(err, "error creating the '%s' plan", plan.Name)

		s.planIDs[plan.Name] = created.ID

		browser, err := NewConformanceBrowser(s.RodSession)
		s.Require().NoError(err)

		s.browsers = append(s.browsers, browser)

		for module := range plan.ModuleProviders {
			s.Require().Truef(slices.ContainsFunc(created.Modules, func(m ConformancePlanModule) bool { return m.TestModule == module }), "the '%s' plan has no '%s' module", plan.Name, module)
		}

		modules := conformanceModulesForResponseType(created.Modules, plan.ResponseType)

		s.Require().NotEmptyf(modules, "the '%s' plan has no modules for the '%s' response type", plan.Name, plan.ResponseType)

		var runner *ConformanceRunner

		if plan.Provider != "" {
			runner = NewConformanceRelyingPartyRunner(s.client, browser, created.ID, modules, plan.Provider, plan.ModuleProviders, plan.ResponseType)
			runner.relyingParty.observer = s.observer
		} else {
			runner = NewConformanceRunner(s.client, browser, created.ID, modules)
		}

		runner.debug = suiteDebug()

		s.outcomes[plan.Name] = runner.Run(ctx)
	}

	complete = true
}

func (s *ConformanceSuite) release() {
	if s.cancel != nil {
		s.cancel()
	}

	s.drainRunners()

	for _, browser := range s.browsers {
		browser.Close()
	}

	if s.RodSession != nil {
		if err := s.Stop(); err != nil {
			s.T().Logf("error stopping rod session: %v", err)
		}
	}
}

func (s *ConformanceSuite) drainRunners() {
	for name, outcomes := range s.outcomes {
		timer := time.NewTimer(conformanceDrainTimeout)

		for drained := false; !drained; {
			select {
			case _, ok := <-outcomes:
				if !ok {
					drained = true
				}
			case <-timer.C:
				s.T().Logf("timed out after %s waiting for the '%s' plan's runner to finish", conformanceDrainTimeout, name)

				drained = true
			}
		}

		timer.Stop()
	}
}

// TearDownSuite exports each plan's log for the CI artifacts, then releases the runners, browser contexts and rod
// session via release.
func (s *ConformanceSuite) TearDownSuite() {
	emitBuildkiteMarker(buildkiteGroup("OIDC Conformance Finalization: teardown"))

	if s.client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute*2)
		defer cancel()

		for name, id := range s.planIDs {
			path := conformanceArchivePath(name)

			if err := s.client.ExportPlanHTML(ctx, id, path); err != nil {
				s.T().Logf("Error exporting the '%s' plan log: %v", name, err)

				continue
			}

			s.T().Logf("Exported the '%s' plan log to '%s'", name, path)
		}
	}

	s.release()
}

func (s *ConformanceSuite) assertPlan(name string) {
	outcomes, ok := s.outcomes[name]
	s.Require().Truef(ok, "the '%s' plan was not created", name)

	emitBuildkiteMarker(buildkiteGroup("OIDC Conformance Plan: " + name))

	count, accepted, failed, skipped, expanded := 0, 0, 0, 0, false

	for outcome := range outcomes {
		outcome := outcome
		count++

		s.Run(outcome.Name, func() {
			t := s.T()

			if len(outcome.Trace) != 0 {
				t.Log("Trace:\n" + strings.Join(outcome.Trace, "\n"))
			}

			if outcome.Skipped {
				skipped++

				t.Skipf("%s cannot run unattended: %s", outcome.Module, outcome.Reason)

				return
			}

			if !conformanceOutcomeAccepted(s.acceptedWarnings, outcome) {
				failed++

				s.reportFailure(t, name, outcome)

				if !expanded {
					emitBuildkiteMarker(buildkiteExpandGroup())

					expanded = true
				}
			}

			require.NoError(t, outcome.Err)
			require.NotEqualf(t, conformanceStatusInterrupted, outcome.Status,
				"module '%s' was interrupted with the result '%s' and the status '%s'", outcome.Module, outcome.Result, outcome.Status)
			require.Truef(t, conformanceResultAccepted(s.acceptedWarnings, outcome.Module, outcome.Result),
				"module '%s' finished with the result '%s' and the status '%s'", outcome.Module, outcome.Result, outcome.Status)

			if outcome.Result == conformanceResultSkipped {
				skipped++

				t.Skipf("%s was skipped by the conformance suite, so what it checks was not tested, see %s", outcome.Module, conformanceArchiveReference(name, outcome.LogURL))
			}

			accepted++

			if outcome.Result == "WARNING" {
				s.reportAcceptedWarning(outcome)
			}
		})
	}

	s.T().Log(conformancePlanSummary(name, accepted, failed, skipped))

	s.Require().NotZerof(count, "the '%s' plan produced no modules", name)
}

func (s *ConformanceSuite) reportAcceptedWarning(outcome ConformanceOutcome) {
	reason := s.acceptedWarnings[outcome.Module]

	if s.client == nil || outcome.ID == "" {
		s.T().Logf("Module '%s' finished with the accepted result 'WARNING' and the status '%s': %s.", outcome.Module, outcome.Status, reason)

		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), conformanceDiagnosticTimeout)
	defer cancel()

	entries, err := s.client.Log(ctx, outcome.ID)
	if err != nil {
		s.T().Logf("Module '%s' finished with the accepted result 'WARNING' and the status '%s': %s. Its log could not be read: %v", outcome.Module, outcome.Status, reason, err)

		return
	}

	s.T().Log(ConformanceAcceptedWarningReport(outcome.Module, outcome.Status, reason, entries))
}

func (s *ConformanceSuite) reportFailure(t *testing.T, plan string, outcome ConformanceOutcome) {
	t.Logf("Module '%s' of the '%s' plan finished with the result '%s' and the status '%s'.", outcome.Module, plan, outcome.Result, outcome.Status)

	if outcome.Err != nil {
		t.Logf("Suite error: %v", outcome.Err)
	}

	if outcome.ID == "" {
		t.Log("The module was never created, so the conformance server has no log for it.")

		return
	}

	if s.client == nil {
		return
	}

	t.Logf("Module id %s, in %s", outcome.ID, conformanceArchiveReference(plan, outcome.LogURL))

	ctx, cancel := context.WithTimeout(context.Background(), conformanceDiagnosticTimeout)
	defer cancel()

	entries, err := s.client.Log(ctx, outcome.ID)
	if err != nil {
		t.Logf("The module's log could not be read for this report: %v", err)

		return
	}

	var stall *ConformanceErrorPageStallError

	switch detail := ConformanceDiagnostics(entries); {
	case detail != "":
		t.Logf("Conformance log entries that did not pass:%s", detail)
	case errors.As(outcome.Err, &stall):
		t.Logf("The module logged no failing entries because it is still waiting for the callback Authelia's error page never sent.")
	default:
		t.Logf("The module logged no failing entries, which points at the suite driving it rather than at the provider.")
	}
}
