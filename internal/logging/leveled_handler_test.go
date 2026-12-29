// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package logging

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-resilient/resilient"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLeveledHandlerLevels(t *testing.T) {
	testCases := []struct {
		name     string
		have     slog.Level
		expected logrus.Level
	}{
		{"ShouldLogErrorAsDebug", slog.LevelError, logrus.DebugLevel},
		{"ShouldLogWarnAsDebug", slog.LevelWarn, logrus.DebugLevel},
		{"ShouldLogInfoAsDebug", slog.LevelInfo, logrus.DebugLevel},
		{"ShouldLogDebugAsTrace", slog.LevelDebug, logrus.TraceLevel},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			base, hook := test.NewNullLogger()
			base.SetLevel(logrus.TraceLevel)

			logger := slog.New(&LeveledHandler{logger: &LeveledLogger{logrus: base}})

			logger.With("client", "abc").WithGroup("group").Log(t.Context(), tc.have, "message", "url", "https://example.com/path?key=secret")

			require.Len(t, hook.AllEntries(), 1)

			entry := hook.LastEntry()

			assert.Equal(t, tc.expected, entry.Level)
			assert.Equal(t, "message", entry.Message)
			assert.Equal(t, logrus.Fields{"client": "abc", "url": "https://example.com/path"}, entry.Data)
		})
	}
}

func TestLeveledHandlerShouldNotLogSecretsOfAnHTTPClient(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		panic(http.ErrAbortHandler)
	}))

	defer server.Close()

	base, hook := test.NewNullLogger()
	base.SetLevel(logrus.TraceLevel)

	client := resilient.New(
		resilient.WithLogger(slog.New(&LeveledHandler{logger: &LeveledLogger{logrus: base}})),
		resilient.WithRetryMax(2),
		resilient.WithRetryWait(time.Millisecond, time.Millisecond),
	)

	resp, err := client.Get(server.URL + "/logout?key=secret")
	if resp != nil {
		defer resp.Body.Close()
	}

	require.Error(t, err)
	require.NotEmpty(t, hook.AllEntries())

	for _, entry := range hook.AllEntries() {
		line, err := entry.String()

		require.NoError(t, err)
		assert.GreaterOrEqual(t, entry.Level, logrus.DebugLevel)
		assert.True(t, strings.Contains(line, server.URL+"/logout"))
		assert.NotContains(t, line, "secret")
	}
}
