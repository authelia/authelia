// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
	"testing"
	"time"
)

func TestArbitraryDelay(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(time.Millisecond * 30)
	})

	ctx := newTestRequestCtx()

	ctx.serve(ArbitraryDelay(time.Millisecond * 20)(handler))
	ctx.serve(ArbitraryDelay(time.Millisecond * 40)(handler))
}
