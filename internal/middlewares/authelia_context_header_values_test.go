// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAutheliaCtxGetRequestHeaderValues(t *testing.T) {
	r := newTestRequest()

	ctx := &AutheliaCtx{Request: r}

	assert.Nil(t, ctx.GetRequestHeaderValues("X-Absent"))

	r.Header.Set("X-Empty", "")
	r.Header.Add("X-Multi", "a")
	r.Header.Add("X-Multi", "b")

	assert.Equal(t, []string{""}, ctx.GetRequestHeaderValues("X-Empty"))
	assert.Equal(t, []string{"a", "b"}, ctx.GetRequestHeaderValues("x-multi"))
}
