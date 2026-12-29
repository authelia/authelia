// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"context"

	oauthelia2 "authelia.com/provider/oauth2"
)

// SessionStateStrategy is the oauthelia2.SessionStateStrategy which obtains the OP User Agent state from the context of
// the request.
type SessionStateStrategy struct{}

// GetUserAgentState implements the oauthelia2.SessionStateStrategy interface. It returns false when the context isn't a
// UserAgentStateContext.
func (s *SessionStateStrategy) GetUserAgentState(ctx context.Context, _ oauthelia2.AuthorizeRequester) (state string, ok bool) {
	if octx, valid := ctx.(UserAgentStateContext); valid {
		return octx.GetUserAgentState()
	}

	return "", false
}

var (
	_ oauthelia2.SessionStateStrategy         = (*SessionStateStrategy)(nil)
	_ oauthelia2.SessionStateStrategyProvider = (*Config)(nil)
)
