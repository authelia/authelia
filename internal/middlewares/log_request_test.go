// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestShouldCallNextFunction(t *testing.T) {
	var val = false

	f := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { val = true })

	ctx := newTestRequestCtx()
	ctx.serve(LogRequest(f))

	assert.Equal(t, true, val)
}
