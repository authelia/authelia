// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	conformanceReauthenticationLeg        = 1
	conformanceLogoutLeg                  = 1
	conformanceSessionManagementLogoutLeg = 2
	conformanceStatusConfigured           = "CONFIGURED"
	conformanceStatusWaiting              = "WAITING"
	conformanceStatusFinished             = "FINISHED"
	conformanceStatusInterrupted          = "INTERRUPTED"
	conformanceModuleTimeout              = time.Minute * 5
	conformancePlaceholderTimeout         = time.Second * 60
	conformanceUploadSettleInterval       = time.Second
	conformanceUploadSettleTimeout        = time.Second * 10
	conformancePlaceholderInterval        = time.Second
	conformanceOutcomeInfoTimeout         = time.Second * 10
	conformanceErrorSettleTimeout         = time.Second * 30
)

var (
	conformanceTerminalStates = []string{conformanceStatusFinished, conformanceStatusInterrupted}

	conformanceOverrides = map[string]ConformanceOverride{
		// The second authorization carries prompt=login, so Authelia must ask for credentials again despite the session.
		"oidcc-prompt-login": {Assert: conformanceAssertReauthentication, Screenshot: ConformanceScreenshotReauthentication},

		// The max age one module sets max_age=1 with a second of delay must force re-authentication and an auth_time claim.
		"oidcc-max-age-1": {Assert: conformanceAssertReauthentication, Screenshot: ConformanceScreenshotReauthentication},

		// The max age 1000 module sets max_age=10000 is longer than the session has existed, so the provider must not ask
		// again.
		"oidcc-max-age-10000": {Assert: conformanceAssertNoReauthentication},

		// The redirect_uri is not registered, so Authelia must show its own error page rather than send the browser to it.
		// This is the page the module's screenshot placeholder asks for.
		"oidcc-ensure-registered-redirect-uri": {Assert: conformanceAssertErrorPage, Screenshot: ConformanceScreenshotErrorPage},

		// The request object carries a registered redirect_uri and the query an unregistered one. The module accepts either
		// Authelia using the request object's and completing the flow, or showing its error page, and only asks for a
		// screenshot of the latter.
		"oidcc-ensure-request-object-with-redirect-uri": {Screenshot: ConformanceScreenshotErrorPage},

		// Every module whose upstream summary says to remove any cookies received from the provider, and no others. The
		// plans also carry oidcc-registration-logo-uri, -policy-uri and -tos-uri under that instruction, but those are
		// Dynamic OP modules and none of the profiles Authelia is certified for includes them.
		//
		// oidcc-prompt-none-not-logged-in is the one where a stale session is not merely untidy: prompt=none against a
		// live session returns a code, and the module is asserting that the provider errors instead, so it fails.
		"oidcc-display-page":              {ClearCookies: true},
		"oidcc-display-popup":             {ClearCookies: true},
		"oidcc-login-hint":                {ClearCookies: true},
		"oidcc-prompt-none-not-logged-in": {ClearCookies: true},
		"oidcc-ui-locales":                {ClearCookies: true},

		// Authelia requires pushed authorization requests, so it must show its own error page for an authorization
		// request made without one. This is the page the module's screenshot placeholder asks for.
		"fapi2-security-profile-final-ensure-unsigned-authorization-request-without-using-par-fails": {Assert: conformanceAssertErrorPage, Screenshot: ConformanceScreenshotErrorPage},

		// The module completes a flow with a request_uri and then sends the browser back to the same authorization URL,
		// which Authelia must refuse on its error page as the request_uri is one-time use.
		"fapi2-security-profile-final-par-attempt-reuse-request_uri": {Revisit: true, Screenshot: ConformanceScreenshotErrorPage},

		// The request_uri was pushed by the other client, so Authelia must refuse it on its error page.
		"fapi2-security-profile-final-par-attempt-to-use-request_uri-for-different-client": {Screenshot: ConformanceScreenshotErrorPage},

		// The module sleeps while WAITING until the request_uri expires, which is the pushed_authorization_request lifespan
		// the suite configures, before sending the browser to it. That lifespan must stay within the default patience.
		"fapi2-security-profile-final-par-attempt-to-use-expired-request_uri": {Screenshot: ConformanceScreenshotErrorPage},

		// The module sleeps for 62 seconds while WAITING after the callback, before redeeming the authorization code.
		"fapi2-security-profile-final-ensure-token-endpoint-fails-with-expired-auth-code": {Patience: 2 * time.Minute},

		// The module visits the authorization endpoint twice with the same request_uri and fails if the user signs in on
		// the first visit, so the first leg stops at the sign in form and no session may carry over from earlier modules.
		"fapi2-security-profile-final-par-ensure-reused-request-uri-prior-to-auth-completion-succeeds": {ClearCookies: true, DeferSignIn: true},

		// The user rejects the authorization request, and Authelia must return that to the client. The scopes of the plans
		// include offline_access, for which Authelia always asks for consent, so there is a decision to reject.
		"fapi2-security-profile-final-user-rejects-authentication": {RejectConsent: true, Assert: conformanceAssertConsentRejected},
		"fapi1-advanced-final-user-rejects-authentication":         {RejectConsent: true, Assert: conformanceAssertConsentRejected},

		// The redirect_uri is not registered, so Authelia must show its own error page rather than send the browser to it.
		"fapi1-advanced-final-ensure-registered-redirect-uri": {Assert: conformanceAssertErrorPage, Screenshot: ConformanceScreenshotErrorPage},

		// The modules which send an authorization request Authelia must refuse, and which accept either an error returned
		// to the client or Authelia's own error page, asking for a screenshot of the latter.
		"fapi1-advanced-final-ensure-request-object-with-long-nonce":                     {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-request-object-with-long-state":                     {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-request-object-without-exp-fails":                   {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-request-object-without-nbf-fails":                   {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-request-object-without-scope-fails":                 {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-request-object-without-redirect-uri-fails":          {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-expired-request-object-fails":                       {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-request-object-with-bad-aud-fails":                  {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-request-object-with-exp-over-60-fails":              {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-request-object-with-nbf-over-60-fails":              {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-signed-request-object-with-RS256-fails":             {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-request-object-signature-algorithm-is-not-none":     {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-request-object-with-invalid-signature-fails":        {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-matching-key-in-authorization-request":              {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-authorization-request-without-request-object-fails": {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-ensure-redirect-uri-in-authorization-request":              {Screenshot: ConformanceScreenshotErrorPage},

		// The pushed authorization request modules, which behave as their FAPI 2.0 counterparts do.
		"fapi1-advanced-final-par-attempt-reuse-request_uri":                                   {Revisit: true, Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-par-attempt-to-use-request_uri-for-different-client":             {Screenshot: ConformanceScreenshotErrorPage},
		"fapi1-advanced-final-par-ensure-reused-request-uri-prior-to-auth-completion-succeeds": {ClearCookies: true, DeferSignIn: true},

		// The RP-Initiated Logout modules authorize, then send the browser to the end session endpoint on the second leg.
		// Authelia always asks for the logout to be confirmed, and every module accepts that. These two carry a valid
		// id_token_hint and post_logout_redirect_uri, so the confirmed logout must return to the client.
		"oidcc-rp-initiated-logout":          {Assert: conformanceAssertPostLogoutRedirect},
		"oidcc-rp-initiated-logout-no-state": {Assert: conformanceAssertPostLogoutRedirect},

		// These carry no post_logout_redirect_uri, so Authelia must log the user out without sending them anywhere. The
		// placeholder asks for the resulting logged out page, which is the sign in form.
		"oidcc-rp-initiated-logout-no-params":                   {Assert: conformanceAssertSignedOut, Screenshot: ConformanceScreenshotSignedOut},
		"oidcc-rp-initiated-logout-no-post-logout-redirect-uri": {Assert: conformanceAssertSignedOut, Screenshot: ConformanceScreenshotSignedOut},
		"oidcc-rp-initiated-logout-only-state":                  {Assert: conformanceAssertSignedOut, Screenshot: ConformanceScreenshotSignedOut},

		// These carry a post_logout_redirect_uri which Authelia must not honor: one that is not registered, or one that
		// cannot be tied to a client because the id_token_hint is missing, forged or unsigned. The module accepts an
		// error page or a confirmation, and Authelia rejects the request outright, so it must be the error page.
		"oidcc-rp-initiated-logout-bad-post-logout-redirect-uri":            {Assert: conformanceAssertLogoutErrorPage, Screenshot: ConformanceScreenshotErrorPage},
		"oidcc-rp-initiated-logout-query-added-to-post-logout-redirect-uri": {Assert: conformanceAssertLogoutErrorPage, Screenshot: ConformanceScreenshotErrorPage},
		"oidcc-rp-initiated-logout-no-id-token-hint":                        {Assert: conformanceAssertLogoutErrorPage, Screenshot: ConformanceScreenshotErrorPage},
		"oidcc-rp-initiated-logout-bad-id-token-hint":                       {Assert: conformanceAssertLogoutErrorPage, Screenshot: ConformanceScreenshotErrorPage},
		"oidcc-rp-initiated-logout-modified-id-token-hint":                  {Assert: conformanceAssertLogoutErrorPage, Screenshot: ConformanceScreenshotErrorPage},

		// The Back-Channel Logout module authorizes, then sends the browser to the end session endpoint with a valid
		// id_token_hint and post_logout_redirect_uri on the second leg. The confirmed logout must deliver the Logout Token
		// to the client's backchannel_logout_uri, which the module validates itself, and return to the client.
		"oidcc-backchannel-rp-initiated-logout": {Assert: conformanceAssertPostLogoutRedirect},

		// The Front-Channel Logout module sends the browser to the end session endpoint on the second leg and waits for both
		// the iframe request to the client's frontchannel_logout_uri and the return to the client, in either order.
		"oidcc-frontchannel-rp-initiated-logout": {Assert: conformanceAssertPostLogoutRedirect},

		// The Session Management module checks the session_state in an iframe on a page of its own before and after the
		// logout, so the browser is sent to the end session endpoint on the third leg rather than the second. The module
		// validates the result of both checks itself.
		"oidcc-session-management-rp-initiated-logout": {Assert: conformanceAssertPostLogoutRedirectOn(conformanceSessionManagementLogoutLeg)},
	}

	conformanceUnattended = map[string]string{
		"oidcc-server-rotate-keys": "requires the provider's signing keys to be rotated by hand while the module waits",
	}
)

// ConformanceOutcome is the result of one module, produced off the test goroutine and asserted on it.
type ConformanceOutcome struct {
	Name    string
	Module  string
	ID      string
	Result  string
	Status  string
	LogURL  string
	Skipped bool
	Reason  string
	Err     error
	Trace   []string
}

// ConformanceOverride is the per module behavior which differs from the reactive default.
type ConformanceOverride struct {
	// ClearCookies discards the context's cookies before the module's first browser leg, for the modules whose
	// instructions are to remove any cookies received from the provider before proceeding.
	ClearCookies bool

	// Assert stands in for the screenshot the conformance suite would otherwise want. It is handed what the driver
	// observed over one browser leg, once that leg has been driven to its end, and its error becomes the module's
	// verdict. It is given the record rather than the browser because by the time a leg ends the browser is on the
	// conformance suite's callback, so nothing about Authelia's pages can be established from the live DOM any more.
	// The record carries the leg's index, so an expectation which belongs to the second authorization round trip is
	// not applied to the first.
	Assert func(leg ConformanceLeg) error

	// Screenshot is the page this module's screenshot placeholder asks for. A placeholder is only filled with a capture
	// of that page, so one from a module without it is left unfilled and the module stalls.
	Screenshot ConformanceScreenshot

	// Revisit drives a URL again each time the module asks for it, rather than once. The suite forgets a URL once it is
	// reported visited, so it only appears again when the module sends the browser back to it, as the modules which
	// reuse a request_uri do.
	Revisit bool

	// DeferSignIn stops the first leg at Authelia's sign in form rather than signing in, for the module which checks
	// that a request_uri is only consumed when the authorization completes. It visits the authorization endpoint twice
	// with the same request_uri and fails if the user signs in on the first visit. It implies Revisit.
	DeferSignIn bool

	// RejectConsent rejects the consent decision rather than accepting it, for the modules which check that a request the
	// user rejects is returned to the client as an error.
	RejectConsent bool

	// Patience is how long the module may stay WAITING without the runner making progress, in place of
	// conformancePlaceholderTimeout, for the modules which sleep while WAITING until a code or request_uri expires.
	Patience time.Duration

	// Timeout is how long the module may run, in place of conformanceModuleTimeout, for the modules which sleep for
	// longer than it allows.
	Timeout time.Duration
}

func (o ConformanceOverride) patience() time.Duration {
	if o.Patience > 0 {
		return o.Patience
	}

	return conformancePlaceholderTimeout
}

func (o ConformanceOverride) timeout() time.Duration {
	if o.Timeout > 0 {
		return o.Timeout
	}

	return conformanceModuleTimeout
}

// ConformanceScreenshot is a page a module's screenshot placeholder asks for.
type ConformanceScreenshot int

const (
	// ConformanceScreenshotNone is a module which asks for no screenshot.
	ConformanceScreenshotNone ConformanceScreenshot = iota

	// ConformanceScreenshotReauthentication is Authelia asking for the password again on the second authorization.
	ConformanceScreenshotReauthentication

	// ConformanceScreenshotErrorPage is Authelia's error page.
	ConformanceScreenshotErrorPage

	// ConformanceScreenshotSignedOut is the page Authelia leaves the user on after a logout with nowhere to return to.
	ConformanceScreenshotSignedOut
)

func (o ConformanceOverride) screenshotOf(leg ConformanceLeg) string {
	switch o.Screenshot {
	case ConformanceScreenshotReauthentication:
		if leg.Index == conformanceReauthenticationLeg {
			return leg.LoginScreenshot
		}
	case ConformanceScreenshotErrorPage:
		return leg.ErrorScreenshot
	case ConformanceScreenshotSignedOut:
		return leg.SignedOutScreenshot
	}

	return ""
}

func conformanceAssertReauthentication(leg ConformanceLeg) error {
	if leg.Index != conformanceReauthenticationLeg {
		return nil
	}

	if !leg.Reauthentication && !leg.FirstFactor {
		return errors.New("expected Authelia to ask for the password again on the second authorization but it did not")
	}

	return nil
}

func conformanceAssertNoReauthentication(leg ConformanceLeg) error {
	if leg.Index != conformanceReauthenticationLeg {
		return nil
	}

	if leg.Reauthentication || leg.FirstFactor {
		return errors.New("expected Authelia to reuse the existing session on the second authorization but it asked for the password again")
	}

	return nil
}

func conformanceAssertErrorPage(leg ConformanceLeg) error {
	if !leg.AutheliaError {
		return errors.New("expected Authelia to show an error page rather than redirect to the client but it did not")
	}

	return nil
}

func conformanceAssertConsentRejected(leg ConformanceLeg) error {
	switch {
	case !leg.ConsentRejected:
		return errors.New("expected Authelia to ask for consent so that it could be rejected but it did not")
	case leg.AutheliaError:
		return errors.New("expected Authelia to return the rejected consent to the client rather than show an error page but it did not")
	default:
		return nil
	}
}

func conformanceAssertPostLogoutRedirect(leg ConformanceLeg) error {
	return conformanceAssertPostLogoutRedirectOn(conformanceLogoutLeg)(leg)
}

func conformanceAssertPostLogoutRedirectOn(index int) func(leg ConformanceLeg) error {
	return func(leg ConformanceLeg) error {
		if leg.Index != index {
			return nil
		}

		switch {
		case !leg.SignOutConfirmation:
			return errors.New("expected Authelia to ask for the logout to be confirmed but it did not")
		case leg.AutheliaError:
			return errors.New("expected Authelia to return to the post_logout_redirect_uri after the logout but it showed an error page")
		case leg.SignedOut:
			return errors.New("expected Authelia to return to the post_logout_redirect_uri after the logout but it stayed on the sign in form")
		}

		return nil
	}
}

func conformanceAssertSignedOut(leg ConformanceLeg) error {
	if leg.Index != conformanceLogoutLeg {
		return nil
	}

	switch {
	case !leg.SignOutConfirmation:
		return errors.New("expected Authelia to ask for the logout to be confirmed but it did not")
	case !leg.SignedOut:
		return errors.New("expected Authelia to leave the user signed out on its own page but it did not")
	}

	return nil
}

func conformanceAssertLogoutErrorPage(leg ConformanceLeg) error {
	if leg.Index != conformanceLogoutLeg {
		return nil
	}

	return conformanceAssertErrorPage(leg)
}

// ConformanceRunner walks one plan's modules in order.
type ConformanceRunner struct {
	client  *ConformanceClient
	browser *ConformanceBrowser
	planID  string
	modules []ConformancePlanModule
	names   []string
	debug   bool
	trace   *ConformanceTrace

	relyingParty *conformanceRelyingParty
}

// NewConformanceRunner returns a ConformanceRunner for one plan. browser may be nil only when no module in modules
// reaches the WAITING state, which in practice means only in tests.
func NewConformanceRunner(client *ConformanceClient, browser *ConformanceBrowser, planID string, modules []ConformancePlanModule) *ConformanceRunner {
	return &ConformanceRunner{
		client:  client,
		browser: browser,
		planID:  planID,
		modules: modules,
		names:   ConformanceSubtestNames(modules),
	}
}

// Run walks the plan on its own goroutine and returns the channel its outcomes arrive on, one per module in plan
// order. The channel closes when the plan is done. Nothing here touches [testing.T]: an outcome carries its error so the
// test goroutine can be the one that fails.
func (r *ConformanceRunner) Run(ctx context.Context) <-chan ConformanceOutcome {
	outcomes := make(chan ConformanceOutcome, len(r.modules))

	go func() {
		defer close(outcomes)

		for i, module := range r.modules {
			outcomes <- r.run(ctx, r.names[i], module)
		}
	}()

	return outcomes
}

func (r *ConformanceRunner) run(ctx context.Context, name string, module ConformancePlanModule) (outcome ConformanceOutcome) {
	outcome = ConformanceOutcome{Name: name, Module: module.TestModule}

	r.trace = NewConformanceTrace(r.debug)

	if r.browser != nil {
		r.browser.trace = r.trace
	}

	defer func() {
		outcome.Trace = r.trace.Lines()
	}()

	if reason, ok := conformanceUnattended[module.TestModule]; ok {
		outcome.Skipped, outcome.Reason = true, reason

		return outcome
	}

	parent := ctx

	override := conformanceOverrides[module.TestModule]

	ctx, cancel := context.WithTimeout(ctx, override.timeout())
	defer cancel()

	if err := r.linkBeforeLogout(ctx, module, override); err != nil {
		outcome.Err = fmt.Errorf("error linking the identity: %w", err)

		return outcome
	}

	id, state, err := r.createAndAdvance(ctx, module, override)

	r.trace.Logf("Module '%s' created as '%s' in state '%s'", module.TestModule, id, state)

	if id != "" {
		outcome.ID, outcome.LogURL = id, r.client.LogDetailURL(id)
	}

	if err != nil {
		outcome.Err = err

		if id != "" {
			r.settleAfterError(parent, id)
		}

		return outcome
	}

	if state == conformanceStatusWaiting {
		if r.relyingParty != nil {
			err = r.signInWithProvider(ctx, id, module.TestModule)
		} else {
			err = r.interact(ctx, id, override)
		}

		if err != nil {
			outcome.Err = err
		}
	}

	if outcome.Err == nil {
		if _, err = r.client.WaitState(ctx, id, conformanceTerminalStates...); err != nil {
			outcome.Err = err
		}
	}

	if outcome.Err != nil {
		r.settleAfterError(parent, id)
	}

	infoCtx, infoCancel := context.WithTimeout(context.WithoutCancel(ctx), conformanceOutcomeInfoTimeout)
	defer infoCancel()

	info, err := r.client.Info(infoCtx, id)
	if err != nil {
		if outcome.Err == nil {
			outcome.Err = err
		}

		return outcome
	}

	outcome.Status, outcome.Result = info.Status, info.Result

	return outcome
}

func (r *ConformanceRunner) settleAfterError(parent context.Context, id string) {
	ctx, cancel := context.WithTimeout(parent, conformanceErrorSettleTimeout)
	defer cancel()

	state, err := r.client.WaitState(ctx, id, append([]string{conformanceStatusConfigured, conformanceStatusWaiting}, conformanceTerminalStates...)...)

	r.trace.Logf("Module '%s' settled in state '%s' after the suite failed it (%v)", id, state, err)
}

func (r *ConformanceRunner) createAndAdvance(ctx context.Context, module ConformancePlanModule, override ConformanceOverride) (id, state string, err error) {
	if id, err = r.client.CreateTest(ctx, r.planID, module.TestModule, module.Variant); err != nil {
		return "", "", fmt.Errorf("error creating module '%s': %w", module.TestModule, err)
	}

	if override.ClearCookies && r.browser != nil {
		if err = r.browser.ClearCookies(); err != nil {
			return id, "", err
		}
	}

	if state, err = r.client.WaitState(ctx, id, append([]string{conformanceStatusConfigured, conformanceStatusWaiting}, conformanceTerminalStates...)...); err != nil {
		return id, "", err
	}

	if state != conformanceStatusConfigured {
		return id, state, nil
	}

	if err = r.client.StartTest(ctx, id); err != nil {
		return id, "", err
	}

	state, err = r.client.WaitState(ctx, id, append([]string{conformanceStatusWaiting}, conformanceTerminalStates...)...)

	return id, state, err
}

func (r *ConformanceRunner) interact(ctx context.Context, id string, override ConformanceOverride) (err error) {
	if r.browser == nil {
		return errors.New("the module needs a browser but the runner has none")
	}

	legs := &conformanceLegs{visited: map[string]bool{}}

	var deadline time.Time

	for {
		if ctx.Err() != nil {
			return fmt.Errorf("module '%s' did not leave the WAITING state: %w", id, ctx.Err())
		}

		status, err := r.client.BrowserStatus(ctx, id)
		if err != nil {
			return err
		}

		if deadline.IsZero() {
			deadline = time.Now().Add(override.patience())
		}

		progressed, err := r.visitURLs(ctx, id, override, legs, status.URLs)
		if err != nil {
			return err
		}

		filled, pending, err := r.fillPlaceholders(ctx, id, legs.screenshot)
		if err != nil {
			return err
		}

		legs.pendingPlaceholder = pending

		done, settled, err := r.advance(ctx, id, filled)
		if err != nil {
			return err
		}

		if done {
			return nil
		}

		if progressed || filled || settled {
			deadline = time.Now().Add(override.patience())
		} else if time.Now().After(deadline) {
			return legs.stalled(id)
		}

		time.Sleep(conformancePlaceholderInterval)
	}
}

func (r *ConformanceRunner) advance(ctx context.Context, id string, filled bool) (done, settled bool, err error) {
	var state string

	if state, err = r.moduleState(ctx, id, filled); err != nil {
		return false, false, err
	}

	switch state {
	case conformanceStatusFinished, conformanceStatusInterrupted:
		return true, false, nil
	case conformanceStatusWaiting:
		return false, false, nil
	}

	r.trace.Logf("Module '%s' is in state '%s' between browser legs", id, state)

	if state, err = r.client.WaitState(ctx, id, append([]string{conformanceStatusWaiting}, conformanceTerminalStates...)...); err != nil {
		return false, false, err
	}

	return state != conformanceStatusWaiting, true, nil
}

type conformanceLegs struct {
	visited            map[string]bool
	deferred           bool
	count              int
	errorURL           string
	screenshot         string
	pendingPlaceholder bool
}

func (l *conformanceLegs) stalled(id string) error {
	if l.pendingPlaceholder {
		return fmt.Errorf("module '%s' is waiting for an evidence image, but no leg showed the page it asks for", id)
	}

	if l.errorURL != "" {
		return &ConformanceErrorPageStallError{ID: id, URL: l.errorURL}
	}

	return fmt.Errorf("module '%s' stayed in the WAITING state with nothing left to visit or fill", id)
}

// ConformanceErrorPageStallError is a module left waiting for the flow to return to the client after Authelia ended
// it on an error page, which the module had no placeholder for.
type ConformanceErrorPageStallError struct {
	ID  string
	URL string
}

// Error names the module and what Authelia's error page reported.
func (e *ConformanceErrorPageStallError) Error() string {
	return fmt.Sprintf("module '%s' is waiting for the flow to return to the client, but Authelia ended it on an error page and the module asked for no evidence image of it: %s",
		e.ID, conformanceDescribeErrorPage(e.URL))
}

func conformanceDescribeErrorPage(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return uri
	}

	query := u.Query()

	var parts []string

	for _, field := range []struct{ label, key string }{
		{"error", "error"},
		{"description", "error_description"},
		{"hint", "error_hint"},
		{"debug", "error_debug"},
	} {
		if value := query.Get(field.key); value != "" {
			parts = append(parts, fmt.Sprintf("%s '%s'", field.label, value))
		}
	}

	if len(parts) == 0 {
		return uri
	}

	return strings.Join(parts, ", ")
}

func (r *ConformanceRunner) visitURLs(ctx context.Context, id string, override ConformanceOverride, legs *conformanceLegs, urls []string) (progressed bool, err error) {
	for _, uri := range urls {
		if legs.visited[uri] {
			continue
		}

		if !override.Revisit && !override.DeferSignIn {
			legs.visited[uri] = true
		}

		progressed = true

		index := legs.count
		legs.count++

		// The suite's own browser reports a URL visited as soon as it loads it, before it signs in, and a module which
		// counts the visits of the authorization endpoint when the callback arrives relies on it, so the visit is
		// reported before the leg is driven for such a module.
		early := override.DeferSignIn

		if early {
			if err = r.client.Visit(ctx, id, uri); err != nil {
				return progressed, err
			}
		}

		var leg ConformanceLeg

		if override.DeferSignIn && !legs.deferred {
			legs.deferred = true

			r.trace.Logf("Loading leg %d at '%s' without signing in", index, uri)

			leg, err = r.browser.Load(ctx, index, uri)
		} else {
			r.trace.Logf("Driving leg %d at '%s'", index, uri)

			leg, err = r.browser.Drive(ctx, index, uri, override.RejectConsent)
		}

		if err != nil {
			return progressed, err
		}

		r.trace.Logf("Finished leg %d: first factor %t, consent %t, consent rejected %t, reauthentication %t, error page %t, sign out confirmation %t, signed out %t",
			index, leg.FirstFactor, leg.Consent, leg.ConsentRejected, leg.Reauthentication, leg.AutheliaError, leg.SignOutConfirmation, leg.SignedOut)

		legs.errorURL = leg.ErrorURL
		legs.screenshot = conformanceLatest(legs.screenshot, override.screenshotOf(leg))

		if override.Assert != nil {
			if err = override.Assert(leg); err != nil {
				return progressed, err
			}
		}

		if early {
			continue
		}

		if err = r.client.Visit(ctx, id, uri); err != nil {
			return progressed, err
		}
	}

	return progressed, nil
}

func (r *ConformanceRunner) fillPlaceholders(ctx context.Context, id, screenshot string) (filled, pending bool, err error) {
	entries, err := r.client.Log(ctx, id)
	if err != nil {
		return false, false, err
	}

	for _, entry := range entries {
		if entry.Upload == "" {
			continue
		}

		if screenshot == "" {
			pending = true

			continue
		}

		r.trace.Logf("Module '%s' uploading evidence image '%s'", id, entry.Upload)

		if err = r.client.UploadPlaceholder(ctx, id, entry.Upload, screenshot); err != nil {
			return filled, pending, err
		}

		filled = true
	}

	return filled, pending, nil
}

func (r *ConformanceRunner) awaitPlaceholderSettled(ctx context.Context, id string, interval, timeout time.Duration) (current string, err error) {
	deadline := time.Now().Add(timeout)

	for {
		var info *ConformanceTestInfo

		if info, err = r.client.Info(ctx, id); err != nil {
			return "", fmt.Errorf("error reading the status of module '%s' while waiting for it to take up its evidence image: %w", id, err)
		}

		if info.Status != conformanceStatusWaiting || time.Now().After(deadline) {
			return info.Status, nil
		}

		select {
		case <-ctx.Done():
			return "", fmt.Errorf("module '%s' did not leave the %s state after its evidence image was uploaded: %w", id, conformanceStatusWaiting, ctx.Err())
		case <-time.After(interval):
		}
	}
}

func (r *ConformanceRunner) moduleState(ctx context.Context, id string, filled bool) (state string, err error) {
	if filled {
		if state, err = r.awaitPlaceholderSettled(ctx, id, conformanceUploadSettleInterval, conformanceUploadSettleTimeout); err != nil {
			return "", err
		}

		r.trace.Logf("Module '%s' is in state '%s' after its evidence image was uploaded", id, state)

		return state, nil
	}

	var info *ConformanceTestInfo

	if info, err = r.client.Info(ctx, id); err != nil {
		return "", err
	}

	return info.Status, nil
}
