// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package logging

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/sirupsen/logrus"
)

const (
	leveledLoggerKeyURL     = "url"
	leveledLoggerKeyRequest = "request"
	leveledLoggerKeyError   = "error"

	leveledLoggerRequestStatus = " (status: "
)

// LeveledLogger is a logger that implements a common leveled logger which accepts alternating key and value pairs,
// such as the one used by retryablehttp. The levels are lowered by one for Info and Debug as these loggers report each
// request at these levels, and Error is logged at the debug level as these loggers report each failed attempt of a
// request at it while the caller reports the request's outcome. The query and fragment of the URL in the value of the
// 'url', 'request', and 'error' keys are removed as they may contain secrets.
type LeveledLogger struct {
	logrus *logrus.Logger
}

// Error is the implementation of the interface.
func (l *LeveledLogger) Error(msg string, keysAndValues ...any) {
	l.log(logrus.DebugLevel, msg, keysAndValues)
}

// Warn is the implementation of the interface.
func (l *LeveledLogger) Warn(msg string, keysAndValues ...any) {
	l.log(logrus.WarnLevel, msg, keysAndValues)
}

// Info is the implementation of the interface.
func (l *LeveledLogger) Info(msg string, keysAndValues ...any) {
	l.log(logrus.DebugLevel, msg, keysAndValues)
}

// Debug is the implementation of the interface.
func (l *LeveledLogger) Debug(msg string, keysAndValues ...any) {
	l.log(logrus.TraceLevel, msg, keysAndValues)
}

func (l *LeveledLogger) log(level logrus.Level, msg string, keysAndValues []any) {
	if !l.logrus.IsLevelEnabled(level) {
		return
	}

	fields := make(logrus.Fields, (len(keysAndValues)+1)/2)

	for i := 0; i < len(keysAndValues); i += 2 {
		var value any

		if i+1 < len(keysAndValues) {
			value = keysAndValues[i+1]
		}

		key := fmt.Sprint(keysAndValues[i])

		switch key {
		case leveledLoggerKeyURL:
			value = leveledLoggerRedactURL(value)
		case leveledLoggerKeyRequest:
			value = leveledLoggerRedactRequest(value)
		case leveledLoggerKeyError:
			value = leveledLoggerRedactError(value)
		}

		fields[key] = value
	}

	l.logrus.WithFields(fields).Log(level, msg)
}

func leveledLoggerRedactURL(value any) any {
	switch v := value.(type) {
	case string:
		return leveledLoggerRedactURLString(v)
	case *url.URL:
		if v == nil {
			return v
		}

		redacted := *v

		redacted.RawQuery, redacted.ForceQuery, redacted.Fragment, redacted.RawFragment = "", false, "", ""

		return redacted.String()
	default:
		return value
	}
}

func leveledLoggerRedactURLString(value string) string {
	if i := strings.IndexAny(value, "?#"); i != -1 {
		return value[:i]
	}

	return value
}

func leveledLoggerRedactRequest(value any) any {
	request, ok := value.(string)
	if !ok {
		return value
	}

	var status string

	if i := strings.LastIndex(request, leveledLoggerRequestStatus); i != -1 {
		request, status = request[:i], request[i:]
	}

	return leveledLoggerRedactURLString(request) + status
}

func leveledLoggerRedactError(value any) any {
	err, ok := value.(error)
	if !ok {
		return value
	}

	var target *url.Error

	if !errors.As(err, &target) {
		return value
	}

	message := err.Error()

	for errors.As(err, &target) {
		message = strings.ReplaceAll(message, strconv.Quote(target.URL), strconv.Quote(leveledLoggerRedactURLString(target.URL)))

		err = target.Err
	}

	return message
}

// NewLeveledLogger returns a new LeveledLogger which logs to the standard logger.
func NewLeveledLogger() (logger *LeveledLogger) {
	return &LeveledLogger{
		logrus: logrus.StandardLogger(),
	}
}
