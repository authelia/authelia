// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

//go:build !externalsuites

package suites

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-rod/rod/lib/proto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDiscardWatchdogArtifacts(t *testing.T) {
	for _, tc := range []struct{ name, ci string }{
		{"Local", ""},
		{"CI", "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SUITE", "WatchdogUnit")
			t.Setenv("CI", tc.ci)

			base := "TIMEOUT-WATCHDOGUNIT"

			written := make([]string, 0, 3)

			for _, suffix := range []string{"-page-0.png", "-page-0.console.json", ".containers.log"} {
				path, _ := screenshotPaths(base + suffix)

				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
				require.NoError(t, os.WriteFile(path, []byte("x"), 0600))

				written = append(written, path)
			}

			t.Cleanup(func() {
				for _, path := range written {
					_ = os.Remove(path)
				}
			})

			watchdogMutex.Lock()
			watchdogCollected = base
			watchdogMutex.Unlock()

			discardWatchdogArtifacts()

			for _, path := range written {
				assert.NoFileExists(t, path, "a run that finished discards what the watchdog collected")
			}
		})
	}

	t.Run("ShouldDoNothingWhenNothingWasCollected", func(t *testing.T) {
		require.NotPanics(t, discardWatchdogArtifacts)
	})

	t.Run("ShouldWaitForACollectionThatHasNotReachedTheLock", func(t *testing.T) {
		t.Setenv("SUITE", "WatchdogUnit")

		base := "TIMEOUT-WATCHDOGUNIT"
		path, _ := screenshotPaths(base + "-page-0.png")

		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))

		t.Cleanup(func() { _ = os.Remove(path) })

		started := make(chan struct{})

		done := make(chan struct{})

		watchdogDone = done
		watchdogTimer = time.AfterFunc(time.Millisecond, func() {
			defer close(done)

			close(started)

			time.Sleep(time.Millisecond * 200)

			watchdogMutex.Lock()
			defer watchdogMutex.Unlock()

			require.NoError(t, os.WriteFile(path, []byte("x"), 0600))

			watchdogCollected = base
		})

		<-started

		discardWatchdogArtifacts()

		<-done

		assert.NoFileExists(t, path, "the discard waits for the collection rather than passing it")

		watchdogTimer, watchdogDone = nil, nil
	})
}

func TestCollectWatchdogArtifactsCapturesAnUnsharedBrowser(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping browser test in short mode")
	}

	t.Setenv("SUITE", "WatchdogUnit")
	t.Setenv("CI", "")

	session, err := NewRodSession(RodSessionWithoutDevtools())
	require.NoError(t, err)

	t.Cleanup(func() { _ = session.Stop() })

	page, err := session.WebDriver.Page(proto.TargetCreateTarget{
		URL: "data:text/html," + url.PathEscape(`<html><body><div id="captured">captured</div></body></html>`),
	})
	require.NoError(t, err)

	session.WaitElementLocatedByID(t, page, "captured")

	base := "TIMEOUT-WATCHDOGUNIT"

	t.Cleanup(func() {
		pattern, _ := screenshotPaths(base + "*")

		matches, _ := filepath.Glob(pattern)

		for _, match := range matches {
			_ = os.Remove(match)
		}

		watchdogMutex.Lock()
		watchdogCollected = ""
		watchdogMutex.Unlock()
	})

	collectWatchdogArtifacts()

	shot, _ := screenshotPaths(base + "-page-0.png")

	assert.FileExists(t, shot, "a browser that was not shared is captured when the run runs out of time")
}
