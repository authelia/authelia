// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

//go:build !externalsuites

package suites

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-rod/rod"
	"github.com/stretchr/testify/require"
)

func TestPortalScreenshots(t *testing.T) {
	if os.Getenv(portalScreenshotEnv) == "" {
		t.Skipf("skipping portal screenshot generation, set %s to regenerate", portalScreenshotEnv)
	}

	session, err := NewRodSession(RodSessionWithoutDevtools())
	require.NoError(t, err)

	t.Cleanup(func() {
		require.NoError(t, session.Stop())
	})

	cwd, err := os.Getwd()
	require.NoError(t, err)

	dir := filepath.Join(strings.TrimSuffix(cwd, "/internal/suites"), portalScreenshotDir)

	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			session.doCapturePortalScreenshots(t, dir, theme)
		})
	}
}

func (rs *RodSession) doCapturePortalScreenshots(t *testing.T, dir, theme string) {
	page := rs.doCreateTab(t, LoginBaseURL)
	defer page.MustClose()

	page.MustSetViewport(portalScreenshotWidth, portalScreenshotHeight, portalScreenshotScale, false)

	_, err := page.Eval(fmt.Sprintf(`() => localStorage.setItem("theme.name", %q)`, theme))
	require.NoError(t, err)

	rs.doVisitLoginPage(t, page, BaseDomain, "")
	rs.WaitElementLocatedByID(t, page, "username-textfield")
	rs.WaitForVisualStable(t, page)

	_, err = page.Eval(`() => document.activeElement instanceof HTMLElement && document.activeElement.blur()`)
	require.NoError(t, err)

	rs.doWaitForAnimations(t, page)

	doWritePortalScreenshot(t, dir, fmt.Sprintf("%s.png", theme), rs.ViewportScreenshot(t, page))

	rs.doFillLoginPageAndClick(t, page, testUsername, testPassword, false)
	rs.ClickElementLocatedByID(t, page, "methods-button")
	rs.WaitElementLocatedByID(t, page, "methods-dialog")
	rs.WaitForVisualStable(t, page)
	rs.doWaitForAnimations(t, page)

	doWritePortalScreenshot(t, dir, fmt.Sprintf("2fa-methods-%s.png", theme), rs.ViewportScreenshot(t, page))
}

func (rs *RodSession) doWaitForAnimations(t *testing.T, page *rod.Page) {
	_, err := page.Eval(`async () => {
		await new Promise(resolve => requestAnimationFrame(resolve));
		await Promise.all(document.getAnimations().map(animation => animation.finished.catch(() => {})));
		await new Promise(resolve => requestAnimationFrame(resolve));
		return true;
	}`)
	require.NoError(t, err)
}

func doWritePortalScreenshot(t *testing.T, dir, name string, screenshot []byte) {
	path := filepath.Join(dir, name)

	require.NoError(t, os.WriteFile(path, screenshot, 0600))

	t.Logf("wrote %s (%d bytes)", path, len(screenshot))
}
