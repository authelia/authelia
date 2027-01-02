// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConformanceBrowser_Drive(t *testing.T) {
	driver := newConformanceTestBrowser(t)
	portal := conformanceFakePortal(t)

	drive := func(t *testing.T, index int, path string) ConformanceLeg {
		t.Helper()

		ctx, cancel := context.WithTimeout(context.Background(), time.Second*30)
		defer cancel()

		leg, err := driver.Drive(ctx, index, portal.URL+path, false)
		require.NoError(t, err)

		return leg
	}

	t.Run("ShouldSignInThenAnswerTheConsentFormsReauthentication", func(t *testing.T) {
		leg := drive(t, 1, "/authorize-reauthenticate")

		assert.Equal(t, 1, leg.Index)
		assert.True(t, leg.FirstFactor)
		assert.True(t, leg.Consent)
		assert.True(t, leg.Reauthentication)
		assert.False(t, leg.AutheliaError)
		assert.True(t, strings.HasPrefix(leg.LoginScreenshot, "data:image/png;base64,"), "the password step is captured")
		assert.Empty(t, leg.ErrorScreenshot)
	})

	t.Run("ShouldAcceptConsentWhichAsksForNoPassword", func(t *testing.T) {
		leg := drive(t, 0, "/consent")

		assert.True(t, leg.Consent)
		assert.False(t, leg.Reauthentication)
		assert.False(t, leg.FirstFactor)
		assert.Empty(t, leg.LoginScreenshot)
	})

	t.Run("ShouldRejectConsent", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second*30)
		defer cancel()

		leg, err := driver.Drive(ctx, 0, portal.URL+"/consent", true)
		require.NoError(t, err)

		assert.True(t, leg.Consent)
		assert.True(t, leg.ConsentRejected)
		assert.False(t, leg.AutheliaError)
		assert.Contains(t, driver.url(), "error=access_denied")
	})

	t.Run("ShouldDriveALegWhichStartsOnTheLastLegsCallback", func(t *testing.T) {
		drive(t, 0, "/consent")

		leg := drive(t, 1, "/error")

		assert.True(t, leg.AutheliaError)
	})

	t.Run("ShouldEndTheLegOnAnAutheliaErrorPage", func(t *testing.T) {
		leg := drive(t, 0, "/error")

		assert.True(t, leg.AutheliaError)
		assert.Equal(t, portal.URL+"/error", leg.ErrorURL)
		assert.True(t, strings.HasPrefix(leg.ErrorScreenshot, "data:image/png;base64,"), "the error page is captured")
	})

	t.Run("ShouldConfirmTheSignOutAndFollowThePostLogoutRedirect", func(t *testing.T) {
		leg := drive(t, 1, "/logout-redirect")

		assert.Equal(t, 1, leg.Index)
		assert.True(t, leg.SignOutConfirmation)
		assert.False(t, leg.SignedOut)
		assert.Empty(t, leg.SignedOutScreenshot)
		assert.False(t, leg.FirstFactor)
		assert.False(t, leg.AutheliaError)
	})

	t.Run("ShouldEndTheLegOnTheSignInFormAfterASignOutWithoutARedirect", func(t *testing.T) {
		leg := drive(t, 1, "/logout")

		assert.True(t, leg.SignOutConfirmation)
		assert.True(t, leg.SignedOut)
		assert.True(t, strings.HasPrefix(leg.SignedOutScreenshot, "data:image/png;base64,"), "the signed out page is captured")
		assert.False(t, leg.FirstFactor, "the driver must not sign back in after the logout")
		assert.Empty(t, leg.LoginScreenshot)
	})

	t.Run("ShouldHandCoverageOverAsThePageIsLeft", func(t *testing.T) {
		before, _ := os.ReadDir(coverageDir)

		drive(t, 0, "/coverage")

		assert.Eventually(t, func() bool {
			after, _ := os.ReadDir(coverageDir)

			return len(after) > len(before)
		}, time.Second*5, time.Millisecond*50)
	})

	t.Run("ShouldClearTheContextsCookies", func(t *testing.T) {
		drive(t, 0, "/authorize")

		cookies, err := driver.page.Cookies(nil)
		require.NoError(t, err)
		require.NotEmpty(t, cookies)

		require.NoError(t, driver.ClearCookies())

		cookies, err = driver.page.Cookies(nil)
		require.NoError(t, err)
		assert.Empty(t, cookies)
	})

	t.Run("ShouldReportANavigationWhichFailed", func(t *testing.T) {
		_, err := driver.Drive(context.Background(), 0, "http://127.0.0.1:1/", false)

		assert.ErrorContains(t, err, "error navigating to 'http://127.0.0.1:1/'")
	})

	t.Run("ShouldStopWhenTheContextHasExpired", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := driver.Drive(ctx, 0, portal.URL+"/error", false)

		assert.ErrorContains(t, err, "did not reach the conformance callback")
	})
}

func TestConformanceRunner_VisitURLsDrivesEachLeg(t *testing.T) {
	driver := newConformanceTestBrowser(t)
	portal := conformanceFakePortal(t)

	var (
		mu      sync.Mutex
		visited []string
	)

	visit := func(status int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()

			visited = append(visited, r.URL.Query().Get("url"))
			mu.Unlock()

			w.WriteHeader(status)
		}
	}

	t.Run("ShouldVisitALegOnceItIsDriven", func(t *testing.T) {
		client := newConformanceFakeClient(t, map[string]http.HandlerFunc{"/api/runner/browser/m1/visit": visit(http.StatusNoContent)})

		runner := NewConformanceRunner(client, driver, "plan1", nil)
		runner.trace = NewConformanceTrace(true)

		legs := &conformanceLegs{visited: map[string]bool{}}

		progressed, err := runner.visitURLs(context.Background(), "m1", ConformanceOverride{Screenshot: ConformanceScreenshotErrorPage}, legs, []string{portal.URL + "/error"})

		require.NoError(t, err)
		assert.True(t, progressed)
		assert.Equal(t, portal.URL+"/error", legs.errorURL)
		assert.True(t, strings.HasPrefix(legs.screenshot, "data:image/png;base64,"))
		assert.Equal(t, []string{portal.URL + "/error"}, visited)
		assert.Len(t, runner.trace.Lines(), 2, "the leg is traced as it starts and as it ends")
	})

	t.Run("ShouldVisitBeforeDrivingWhenSignInIsDeferred", func(t *testing.T) {
		var events []string

		deferred := conformanceFakePortal(t)
		handler := deferred.Config.Handler

		deferred.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()

			events = append(events, r.URL.Path)
			mu.Unlock()

			handler.ServeHTTP(w, r)
		})

		client := newConformanceFakeClient(t, map[string]http.HandlerFunc{"/api/runner/browser/m1/visit": func(w http.ResponseWriter, _ *http.Request) {
			mu.Lock()

			events = append(events, "visit")
			mu.Unlock()

			w.WriteHeader(http.StatusNoContent)
		}})

		runner := NewConformanceRunner(client, driver, "plan1", nil)
		legs := &conformanceLegs{visited: map[string]bool{}}
		override := ConformanceOverride{DeferSignIn: true}

		_, err := runner.visitURLs(context.Background(), "m1", override, legs, []string{deferred.URL + "/authorize"})
		require.NoError(t, err)

		mu.Lock()
		first := slices.Clone(events)
		events = nil
		mu.Unlock()

		_, err = runner.visitURLs(context.Background(), "m1", override, legs, []string{deferred.URL + "/authorize"})
		require.NoError(t, err)

		require.NotEmpty(t, first)
		assert.Equal(t, "visit", first[0])
		assert.NotContains(t, first, "/consent")

		require.NotEmpty(t, events)
		assert.Equal(t, "visit", events[0])
		assert.Contains(t, events, "/consent")
		assert.Equal(t, 1, slices.Index(events, "/authorize"))
		assert.Equal(t, 2, legs.count)
	})

	t.Run("ShouldNotVisitALegWhoseAssertionFailed", func(t *testing.T) {
		client := newConformanceFakeClient(t, map[string]http.HandlerFunc{})

		legs := &conformanceLegs{visited: map[string]bool{}}

		_, err := NewConformanceRunner(client, driver, "plan1", nil).visitURLs(context.Background(), "m1", ConformanceOverride{Assert: conformanceAssertErrorPage}, legs, []string{portal.URL + "/consent"})

		assert.EqualError(t, err, "expected Authelia to show an error page rather than redirect to the client but it did not")
	})

	t.Run("ShouldReportAVisitWhichFailed", func(t *testing.T) {
		client := newConformanceFakeClient(t, map[string]http.HandlerFunc{"/api/runner/browser/m1/visit": visit(http.StatusInternalServerError)})

		legs := &conformanceLegs{visited: map[string]bool{}}

		_, err := NewConformanceRunner(client, driver, "plan1", nil).visitURLs(context.Background(), "m1", ConformanceOverride{}, legs, []string{portal.URL + "/consent-reauthenticate"})

		assert.ErrorContains(t, err, "expected status 204 but got 500")
	})

	t.Run("ShouldReportALegWhichCouldNotBeDriven", func(t *testing.T) {
		client := newConformanceFakeClient(t, map[string]http.HandlerFunc{})

		legs := &conformanceLegs{visited: map[string]bool{}}

		_, err := NewConformanceRunner(client, driver, "plan1", nil).visitURLs(context.Background(), "m1", ConformanceOverride{}, legs, []string{"http://127.0.0.1:1/"})

		assert.ErrorContains(t, err, "error navigating")
	})
}

func TestConformanceBrowser_Screenshot(t *testing.T) {
	driver := newConformanceTestBrowser(t)

	capture := func(t *testing.T, body string) image.Image {
		t.Helper()

		require.NoError(t, driver.page.SetDocumentContent("<!DOCTYPE html><html><body style='margin:0'>"+body+"</body></html>"))

		_, encoded, found := strings.Cut(driver.screenshot(), ",")
		require.True(t, found)

		data, err := base64.StdEncoding.DecodeString(encoded)
		require.NoError(t, err)

		decoded, err := png.Decode(bytes.NewReader(data))
		require.NoError(t, err)

		return decoded
	}

	t.Run("ShouldCaptureThePartOfThePageBelowTheWindow", func(t *testing.T) {
		captured := capture(t, `<div style="height:3000px;background:#f00"></div><div style="height:100px;background:#00f"></div>`)

		require.Equal(t, 3100, captured.Bounds().Dy())
		assert.Equal(t, color.NRGBA{B: 255, A: 255}, color.NRGBAModel.Convert(captured.At(10, 3050)))
	})

	t.Run("ShouldCaptureThePageOnceItStopsMoving", func(t *testing.T) {
		captured := capture(t, `<style>@keyframes appear { from { opacity: 0 } to { opacity: 1 } }</style>
<div style="height:100px;background:#00f;animation:appear 1s linear"></div>`)

		assert.Equal(t, color.NRGBA{B: 255, A: 255}, color.NRGBAModel.Convert(captured.At(10, 50)))
	})

	t.Run("ShouldNotWaitForAnimationsWhichNeverEnd", func(t *testing.T) {
		started := time.Now()

		capture(t, `<style>@keyframes spin { to { transform: rotate(360deg) } }</style>
<div style="height:100px;width:100px;background:#00f;animation:spin 1s linear infinite"></div>`)

		assert.Less(t, time.Since(started), conformanceStillTimeout)
	})
}

func TestConformanceBrowser_RecoverLostPages(t *testing.T) {
	driver := newConformanceTestBrowser(t)

	load := func(t *testing.T, page string) (leg ConformanceLeg, documents int32, err error) {
		t.Helper()

		var count atomic.Int32

		mux := http.NewServeMux()

		mux.HandleFunc("/{$}", func(w http.ResponseWriter, _ *http.Request) {
			count.Add(1)
			w.Header().Set("Content-Type", "text/html")
			_, _ = fmt.Fprint(w, page)
		})

		mux.HandleFunc("/index.js", func(w http.ResponseWriter, _ *http.Request) {
			if count.Load() == 1 {
				panic(http.ErrAbortHandler)
			}

			w.Header().Set("Content-Type", "text/javascript")
			_, _ = fmt.Fprint(w, `document.getElementById('root').innerHTML = '<div id="first-factor-stage"></div>';`)
		})

		server := httptest.NewServer(mux)
		t.Cleanup(server.Close)

		ctx, cancel := context.WithTimeout(context.Background(), pageRenderTimeout+time.Second*5)
		defer cancel()

		leg, err = driver.Load(ctx, 0, server.URL+"/")

		return leg, count.Load(), err
	}

	t.Run("ShouldReloadAPageWhichRenderedNothing", func(t *testing.T) {
		leg, documents, err := load(t, `<!DOCTYPE html><html><body><div id="root"></div><script type="module" src="/index.js"></script></body></html>`)

		require.NoError(t, err)
		assert.True(t, leg.FirstFactor)
		assert.Equal(t, int32(2), documents, "the page is reloaded once")
	})

	t.Run("ShouldNotReloadAPageWhichRendered", func(t *testing.T) {
		_, documents, err := load(t, `<!DOCTYPE html><html><body><div id="root">You're being signed out</div><script type="module" src="/index.js"></script></body></html>`)

		assert.ErrorContains(t, err, "was not recognized")
		assert.Equal(t, int32(1), documents, "a page the driver has no action for isn't a blank one")
	})
}

func TestConformanceBrowser_AfterClose(t *testing.T) {
	driver := newConformanceTestBrowser(t)

	driver.Close()

	assert.Empty(t, driver.url())
	assert.Empty(t, driver.title())
	assert.False(t, driver.has(conformanceSelectorFirstFactor))
	assert.Empty(t, driver.screenshot())

	assert.NotPanics(t, driver.Close, "closing twice is harmless")
}

func TestConformanceRunner_WithABrowser(t *testing.T) {
	driver := newConformanceTestBrowser(t)

	t.Run("ShouldClearCookiesForAModuleWhichAsksForIt", func(t *testing.T) {
		client := newConformanceFakeClient(t, map[string]http.HandlerFunc{
			"/api/runner":               conformanceReply(http.StatusCreated, `{"id":"m1"}`),
			"/api/runner/m1/wait-state": conformanceReply(http.StatusOK, `{"state":"FINISHED"}`),
			"/api/info/m1":              conformanceReply(http.StatusOK, `{"_id":"m1","status":"FINISHED","result":"PASSED"}`),
		})

		ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
		defer cancel()

		var outcomes []ConformanceOutcome

		for outcome := range NewConformanceRunner(client, driver, "plan1", []ConformancePlanModule{{TestModule: "oidcc-display-page"}}).Run(ctx) {
			outcomes = append(outcomes, outcome)
		}

		require.Len(t, outcomes, 1)
		require.NoError(t, outcomes[0].Err)
		assert.Equal(t, "PASSED", outcomes[0].Result)
	})

	t.Run("ShouldReportALegWhichCouldNotBeDriven", func(t *testing.T) {
		client := newConformanceFakeClient(t, map[string]http.HandlerFunc{
			"/api/runner/browser/m1": conformanceReply(http.StatusOK, `{"urls":["http://127.0.0.1:1/"]}`),
		})

		ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
		defer cancel()

		err := NewConformanceRunner(client, driver, "plan1", nil).interact(ctx, "m1", ConformanceOverride{})

		assert.ErrorContains(t, err, "error navigating to 'http://127.0.0.1:1/'")
	})
}

func conformanceFakePortal(t *testing.T) *httptest.Server {
	t.Helper()

	const (
		callback = "/test/a/alias/callback?code=abc"
		rejected = "/test/a/alias/callback?error=access_denied"
	)

	page := func(w http.ResponseWriter, body string) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprintf(w, "<!DOCTYPE html><html><head><title>Login - Authelia</title></head><body>%s</body></html>", body)
	}

	mux := http.NewServeMux()

	for _, variant := range []struct {
		suffix           string
		reauthentication bool
	}{
		{"", false},
		{"-reauthenticate", true},
	} {
		mux.HandleFunc("/authorize"+variant.suffix, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/login"+variant.suffix, http.StatusFound)
		})

		mux.HandleFunc("/login"+variant.suffix, func(w http.ResponseWriter, _ *http.Request) {
			page(w, fmt.Sprintf(`<div id="first-factor-stage">
<input id="username-textfield"><input id="password-textfield" type="password">
<button id="sign-in-button" onclick="signIn()">Sign in</button></div>
<script>
document.cookie = 'authelia_session=session; path=/';

function signIn() {
  if (document.getElementById('username-textfield').value === %q &&
    document.getElementById('password-textfield').value === %q) location.href = %q;
}
</script>`, testUsername, testPassword, "/consent"+variant.suffix))
		})

		mux.HandleFunc("/consent"+variant.suffix, func(w http.ResponseWriter, _ *http.Request) {
			page(w, fmt.Sprintf(`<div id="openid-consent-decision-stage">
<button id="openid-consent-accept" onclick="accept()">Accept</button>
<button id="openid-consent-deny" onclick="deny()">Deny</button></div>
<script>
function deny() {
  location.href = %q;
}

function accept() {
  if (%t) {
    const stage = document.getElementById('openid-consent-decision-stage');
    stage.innerHTML = '<div id="openid-consent-prompt-login"><input id="password-textfield" type="password"></div>' +
      '<button id="openid-consent-authenticate" onclick="authenticate()">Authenticate</button>';

    return;
  }

  location.href = %q;
}

function authenticate() {
  if (document.querySelector('#openid-consent-prompt-login #password-textfield').value === %q) location.href = %q;
}
</script>`, rejected, variant.reauthentication, callback, testPassword, callback))
		})
	}

	for path, next := range map[string]string{
		"/logout":          "/login",
		"/logout-redirect": "/test/a/alias/post_logout_redirect?state=abc",
	} {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
			page(w, fmt.Sprintf(`<div id="sign-out"><button id="sign-out-confirm" onclick="confirmSignOut()">Sign out</button></div>
<script>
function confirmSignOut() {
  document.getElementById('sign-out').innerHTML = 'You are being signed out and redirected...';

  setTimeout(() => { location.href = %q; }, 300);
}
</script>`, next))
		})
	}

	mux.HandleFunc("/test/a/alias/post_logout_redirect", func(w http.ResponseWriter, _ *http.Request) {
		page(w, "post logout redirect")
	})

	mux.HandleFunc("/error", func(w http.ResponseWriter, _ *http.Request) {
		page(w, `<div data-testid="openid-completion-outcome" data-outcome="error">An error occurred processing the request</div>`)
	})

	mux.HandleFunc("/coverage", func(w http.ResponseWriter, _ *http.Request) {
		page(w, fmt.Sprintf(`<script>window.__coverage__ = {"/node/src/app/src/index.tsx": {"s": {"0": 1}}};
setTimeout(() => { location.href = %q; }, 100);</script>`, callback))
	})

	mux.HandleFunc("/test/a/alias/callback", func(w http.ResponseWriter, _ *http.Request) {
		page(w, "callback")
	})

	server := httptest.NewServer(mux)

	t.Cleanup(server.Close)

	return server
}

func newConformanceTestBrowser(t *testing.T) *ConformanceBrowser {
	t.Helper()

	if testing.Short() {
		t.Skip("skipping browser test in short mode")
	}

	preserveCoverageDir(t)

	path, err := GetBrowserPath()
	require.NoError(t, err)

	l := launcher.New().Bin(path).Headless(true)
	t.Cleanup(l.Cleanup)

	browser := rod.New().ControlURL(l.MustLaunch()).MustConnect()

	t.Cleanup(func() { _ = browser.Close() })

	driver, err := NewConformanceBrowser(&RodSession{WebDriver: browser})
	require.NoError(t, err)

	t.Cleanup(driver.Close)

	return driver
}

func preserveCoverageDir(t *testing.T) {
	t.Helper()

	existed := map[string]bool{}

	entries, err := os.ReadDir(coverageDir)
	dirExisted := err == nil

	for _, entry := range entries {
		existed[entry.Name()] = true
	}

	t.Cleanup(func() {
		entries, _ := os.ReadDir(coverageDir)

		for _, entry := range entries {
			if !existed[entry.Name()] {
				_ = os.Remove(filepath.Join(coverageDir, entry.Name()))
			}
		}

		if !dirExisted {
			_ = os.Remove(coverageDir)
		}
	})
}
