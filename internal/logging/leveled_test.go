// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package logging

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLeveledLogger(t *testing.T) {
	testCases := []struct {
		name     string
		log      func(logger *LeveledLogger)
		expected logrus.Level
	}{
		{"ShouldLogErrorAsDebug", func(logger *LeveledLogger) { logger.Error("message", "url", "https://example.com") }, logrus.DebugLevel},
		{"ShouldLogWarnAsWarn", func(logger *LeveledLogger) { logger.Warn("message", "url", "https://example.com") }, logrus.WarnLevel},
		{"ShouldLogInfoAsDebug", func(logger *LeveledLogger) { logger.Info("message", "url", "https://example.com") }, logrus.DebugLevel},
		{"ShouldLogDebugAsTrace", func(logger *LeveledLogger) { logger.Debug("message", "url", "https://example.com") }, logrus.TraceLevel},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			base, hook := test.NewNullLogger()
			base.SetLevel(logrus.TraceLevel)

			tc.log(&LeveledLogger{logrus: base})

			entry := hook.LastEntry()

			require.NotNil(t, entry)
			assert.Equal(t, tc.expected, entry.Level)
			assert.Equal(t, "message", entry.Message)
			assert.Equal(t, logrus.Fields{"url": "https://example.com"}, entry.Data)
		})
	}
}

func TestLeveledLoggerFields(t *testing.T) {
	base, hook := test.NewNullLogger()

	logger := &LeveledLogger{logrus: base}

	logger.Warn("message", "attempt", 2, 3, "odd")

	entry := hook.LastEntry()

	require.NotNil(t, entry)
	assert.Equal(t, logrus.Fields{"attempt": 2, "3": "odd"}, entry.Data)

	logger.Warn("message", "dangling")

	entry = hook.LastEntry()

	require.NotNil(t, entry)
	assert.Equal(t, logrus.Fields{"dangling": nil}, entry.Data)
}

func TestLeveledLoggerShouldNotLogFailedAttemptsAtTheDefaultLevel(t *testing.T) {
	base, hook := test.NewNullLogger()

	logger := &LeveledLogger{logrus: base}

	logger.Error("request failed", "url", "https://example.com")

	assert.Nil(t, hook.LastEntry())
}

func TestLeveledLoggerShouldRemoveTheQueryAndFragmentOfTheURL(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		expected any
	}{
		{"ShouldRemoveTheQuery", "https://app.example.com/logout?key=secret", "https://app.example.com/logout"},
		{"ShouldRemoveTheFragment", "https://app.example.com/logout#secret", "https://app.example.com/logout"},
		{"ShouldRemoveBoth", "https://user:xxxxx@app.example.com/logout?key=secret#frag", "https://user:xxxxx@app.example.com/logout"},
		{"ShouldKeepAURLWithoutEither", "https://app.example.com/logout", "https://app.example.com/logout"},
		{"ShouldRemoveTheQueryOfAParsedURL", &url.URL{Scheme: "https", Host: "app.example.com", Path: "/logout", RawQuery: "key=secret", Fragment: "frag"}, "https://app.example.com/logout"},
		{"ShouldKeepANilURL", (*url.URL)(nil), (*url.URL)(nil)},
		{"ShouldKeepOtherTypes", 42, 42},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			base, hook := test.NewNullLogger()
			base.SetLevel(logrus.TraceLevel)

			(&LeveledLogger{logrus: base}).Error("request failed", "url", tc.have, "method", "POST")

			entry := hook.LastEntry()

			require.NotNil(t, entry)
			assert.Equal(t, logrus.Fields{"url": tc.expected, "method": "POST"}, entry.Data)
		})
	}
}

func TestLeveledLoggerShouldRemoveTheQueryAndFragmentOfTheURLInOtherFields(t *testing.T) {
	testCases := []struct {
		name     string
		key      string
		have     any
		expected any
	}{
		{"ShouldRemoveTheQueryOfARequest", "request", "POST https://app.example.com/logout?key=secret", "POST https://app.example.com/logout"},
		{"ShouldKeepTheStatusOfARequest", "request", "POST https://app.example.com/logout?key=secret#frag (status: 503)", "POST https://app.example.com/logout (status: 503)"},
		{"ShouldKeepARequestWithoutEither", "request", "POST https://app.example.com/logout (status: 503)", "POST https://app.example.com/logout (status: 503)"},
		{"ShouldKeepARequestOfAnotherType", "request", 42, 42},
		{"ShouldRemoveTheQueryOfAnError", "error", &url.Error{Op: "Post", URL: "https://app.example.com/logout?key=secret", Err: errors.New("refused")}, `Post "https://app.example.com/logout": refused`},
		{"ShouldRemoveTheQueryOfAnErrorWhichIsEscaped", "error", &url.Error{Op: "Post", URL: `https://app.example.com/logout?a="b&key=secret`, Err: errors.New("refused")}, `Post "https://app.example.com/logout": refused`},
		{"ShouldRemoveTheQueryOfAWrappedError", "error", fmt.Errorf("failed: %w", &url.Error{Op: "Post", URL: "https://app.example.com/logout?key=secret", Err: errors.New("refused")}), `failed: Post "https://app.example.com/logout": refused`},
		{"ShouldRemoveTheQueryOfANestedError", "error", &url.Error{Op: "Post", URL: "https://app.example.com/a?key=secret", Err: &url.Error{Op: "Get", URL: "https://app.example.com/b?key=secret", Err: errors.New("refused")}}, `Post "https://app.example.com/a": Get "https://app.example.com/b": refused`},
		{"ShouldKeepAnotherError", "error", io.EOF, io.EOF},
		{"ShouldKeepAnErrorOfAnotherType", "error", "refused?", "refused?"},
		{"ShouldKeepANilError", "error", nil, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			base, hook := test.NewNullLogger()
			base.SetLevel(logrus.TraceLevel)

			(&LeveledLogger{logrus: base}).Debug("message", tc.key, tc.have)

			entry := hook.LastEntry()

			require.NotNil(t, entry)
			assert.Equal(t, logrus.Fields{tc.key: tc.expected}, entry.Data)
		})
	}
}

func TestLeveledLoggerShouldNotLogTheQueryOfRetriedRequests(t *testing.T) {
	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			rw.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		panic(http.ErrAbortHandler)
	}))

	defer server.Close()

	base, hook := test.NewNullLogger()
	base.SetLevel(logrus.TraceLevel)

	client := retryablehttp.NewClient()
	client.Logger = &LeveledLogger{logrus: base}
	client.RetryMax = 2
	client.RetryWaitMin = time.Millisecond
	client.RetryWaitMax = time.Millisecond

	resp, err := client.Post(server.URL+"/logout?key=secret", "text/plain", strings.NewReader("body"))
	if resp != nil {
		defer resp.Body.Close()
	}

	require.Error(t, err)

	messages := map[string]int{}

	for _, entry := range hook.AllEntries() {
		messages[entry.Message]++

		line, err := entry.String()

		require.NoError(t, err)
		assert.Contains(t, line, server.URL+"/logout")
		assert.NotContains(t, line, "secret")
	}

	assert.Equal(t, map[string]int{"performing request": 1, "retrying request": 2, "request failed": 2}, messages)
}

func TestNewLeveledLogger(t *testing.T) {
	assert.Equal(t, logrus.StandardLogger(), NewLeveledLogger().logrus)
}
