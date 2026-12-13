// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVisitShouldFetchAgainAPageThatLostAResponse(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping browser test in short mode")
	}

	server, documents, _ := newVisitServer(t, visitDropped, true)
	session := newVisitSession(t)

	assert.Equal(t, "rendered", session.mustVisitAndReadRoot(t, server.URL))
	assert.Equal(t, int32(2), documents.Load(), "the page is fetched again exactly once, after the browser gave up retrying")
}

func TestVisitShouldNotFetchAgainAPageThatRendered(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping browser test in short mode")
	}

	server, documents, requests := newVisitServer(t, visitDropped, false)
	session := newVisitSession(t)

	assert.Equal(t, "rendered", session.mustVisitAndReadRoot(t, server.URL))
	assert.Equal(t, int32(1), documents.Load(), "the page is fetched once")
	assert.Equal(t, int32(1), requests.Load(), "the chunk is fetched once")
}

func TestVisitShouldNotFetchAgainAPageThatWasAnswered(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping browser test in short mode")
	}

	server, documents, requests := newVisitServer(t, visitRefused, true)
	session := newVisitSession(t)

	assert.Empty(t, session.mustVisitAndReadRoot(t, server.URL))
	assert.Equal(t, int32(1), documents.Load(), "the page is fetched once")
	assert.Equal(t, int32(1), requests.Load(), "the chunk is fetched once")
}

type visitFailure int

func newVisitServer(t *testing.T, failure visitFailure, failFirstLoad bool) (server *httptest.Server, documents, requests *atomic.Int32) {
	documents, requests = &atomic.Int32{}, &atomic.Int32{}

	mux := http.NewServeMux()

	mux.HandleFunc("/static/chunk.js", func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		switch {
		case !failFirstLoad || documents.Load() > 1:
			w.Header().Set("Content-Type", "text/javascript")

			_, err := w.Write([]byte(testVisitChunk))
			require.NoError(t, err)
		case failure == visitDropped:
			connection, _, err := w.(http.Hijacker).Hijack()
			require.NoError(t, err)
			require.NoError(t, connection.Close())
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/" {
			documents.Add(1)
		}

		w.Header().Set("Content-Type", "text/html")

		_, err := w.Write([]byte(testVisitIndex))
		require.NoError(t, err)
	})

	server = httptest.NewServer(mux)

	t.Cleanup(server.Close)

	return server, documents, requests
}

func newVisitSession(t *testing.T) *RodSession {
	path, err := GetBrowserPath()
	require.NoError(t, err)

	l := launcher.New().Bin(path).Headless(true)

	t.Cleanup(l.Cleanup)

	browser := rod.New().ControlURL(l.MustLaunch()).MustConnect()

	t.Cleanup(func() { _ = browser.Close() })

	return &RodSession{WebDriver: browser}
}

func (rs *RodSession) mustVisitAndReadRoot(t *testing.T, url string) string {
	page, err := rs.WebDriver.Page(proto.TargetCreateTarget{URL: "about:blank"})
	require.NoError(t, err)

	rs.doVisit(t, page, url)

	value, err := page.Eval(`() => document.getElementById('root').textContent`)
	require.NoError(t, err)

	return value.Value.Str()
}
