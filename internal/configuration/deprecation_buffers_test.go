// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package configuration

import (
	"testing"

	"github.com/knadh/koanf/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestShouldWarnBuffersWriteDeprecated(t *testing.T) {
	testCases := []struct {
		name string
		key  string
	}{
		{"ShouldWarnServerBuffersWrite", "server.buffers.write"},
		{"ShouldWarnMetricsBuffersWrite", "telemetry.metrics.buffers.write"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			val := schema.NewStructValidator()

			ko := koanf.New(".")

			require.NoError(t, ko.Set(tc.key, 4096))

			final, err := koanfRemapKeys(val, ko, deprecations, nil)
			require.NoError(t, err)

			assert.Len(t, val.Errors(), 0)
			require.Len(t, val.Warnings(), 1)

			assert.EqualError(t, val.Warnings()[0], "configuration key '"+tc.key+"' is deprecated in 4.40.0 and has no effect and will be removed in 5.0.0: you are not required to make any configuration changes right now but you should remove this key")
			assert.True(t, final.Exists(tc.key))
		})
	}
}
