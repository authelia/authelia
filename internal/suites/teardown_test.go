// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

//go:build !externalsuites

package suites

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTeardownShouldNotPanicWhenTheSetupLeftNoPage(t *testing.T) {
	t.Run("ShouldNotCollectCoverage", func(t *testing.T) {
		session := &RodSession{}

		require.NotPanics(t, func() { session.collectCoverage(nil) })
	})

	t.Run("ShouldNotCollectPage", func(t *testing.T) {
		session := &RodSession{}

		var err error

		require.NotPanics(t, func() { err = session.collectPage(nil, "TestTeardown") })
		assert.ErrorIs(t, err, errPageNotCreated)
	})

	t.Run("ShouldNotClosePage", func(t *testing.T) {
		suite := &RodSuite{}

		require.Nil(t, suite.Page)
		require.NotPanics(t, suite.MustClose)
	})
}
