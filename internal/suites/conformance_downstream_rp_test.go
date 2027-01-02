// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestConformanceDownstreamShouldObserveSessionsAtTheSameTime(t *testing.T) {
	downstream := &conformanceDownstream{}

	results := map[string]chan error{"one": make(chan error, 1), "two": make(chan error, 1)}

	for sid, result := range results {
		go func() { result <- downstream.SignedOut(t.Context(), sid, true) }()
	}

	time.AfterFunc(time.Millisecond*50, func() {
		downstream.receive("two")
		downstream.receive("one")
	})

	for _, result := range results {
		assert.NoError(t, <-result)
	}

	assert.EqualError(t, downstream.SignedOut(t.Context(), "one", false), "expected Authelia to not log the user out of its client but it did")
	assert.NoError(t, downstream.SignedOut(t.Context(), "three", false))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	assert.ErrorIs(t, downstream.SignedOut(ctx, "four", true), context.Canceled)
}

func TestConformanceDownstreamAddress(t *testing.T) {
	t.Setenv("SUITE_SUBNET", "10.240.7")

	t.Setenv("AGENT_CONTAINER", "")
	assert.Equal(t, "10.240.7.1:18080", conformanceDownstreamAddress())

	t.Setenv("AGENT_CONTAINER", "agent")
	assert.Equal(t, fmt.Sprintf("10.240.7.%d:18080", agentAddressOctet), conformanceDownstreamAddress())
}
