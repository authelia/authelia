// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package federation

import "time"

const (
	// StateCookieName is the name of the short-lived state cookie used by the federation flow.
	StateCookieName = "authelia_federation_state"

	// StateTTL is the lifetime of the federation state cookie and its signed payload.
	StateTTL = 10 * time.Minute
)
