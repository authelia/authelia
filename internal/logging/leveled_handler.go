// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package logging

import (
	"context"
	"log/slog"
	"slices"

	"github.com/sirupsen/logrus"
)

// LeveledHandler is a [slog.Handler] which logs with a LeveledLogger, so that the levels are lowered and the values are
// redacted as it describes. A warning is logged at the debug level too, as the HTTP client which uses this reports each
// attempt it will retry as one. The names of groups are not logged.
type LeveledHandler struct {
	logger *LeveledLogger
	attrs  []any
}

// NewLeveledHandler returns a new LeveledHandler which logs to the standard logger.
func NewLeveledHandler() (handler *LeveledHandler) {
	return &LeveledHandler{logger: NewLeveledLogger()}
}

// Enabled implements [slog.Handler]. The LeveledLogger decides if the level is logged.
func (h *LeveledHandler) Enabled(_ context.Context, _ slog.Level) bool {
	return true
}

// Handle implements [slog.Handler].
func (h *LeveledHandler) Handle(_ context.Context, record slog.Record) error {
	keysAndValues := slices.Clone(h.attrs)

	record.Attrs(func(attr slog.Attr) bool {
		keysAndValues = append(keysAndValues, attr.Key, attr.Value.Resolve().Any())

		return true
	})

	if record.Level >= slog.LevelInfo {
		h.logger.log(logrus.DebugLevel, record.Message, keysAndValues)
	} else {
		h.logger.log(logrus.TraceLevel, record.Message, keysAndValues)
	}

	return nil
}

// WithAttrs implements [slog.Handler].
func (h *LeveledHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	combined := slices.Clone(h.attrs)

	for _, attr := range attrs {
		combined = append(combined, attr.Key, attr.Value.Resolve().Any())
	}

	return &LeveledHandler{logger: h.logger, attrs: combined}
}

// WithGroup implements [slog.Handler].
func (h *LeveledHandler) WithGroup(_ string) slog.Handler {
	return h
}
