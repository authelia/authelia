// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"net/http"
)

// Status handles basic status responses.
func Status(statusCode int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		SetStatusCodeResponse(w, statusCode)
	}
}
