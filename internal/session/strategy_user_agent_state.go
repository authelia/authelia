// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"net/http"
	"time"
)

// StrategyOption customizes a Strategy returned by NewStrategy.
type StrategyOption func(p *DefaultStrategy)

// WithUserAgentState sets whether the Strategy issues the user agent state cookie, which is the OP User Agent state of
// OpenID Connect Session Management 1.0. It's not issued by default.
func WithUserAgentState(enabled bool) StrategyOption {
	return func(p *DefaultStrategy) {
		p.userAgentState = enabled
	}
}

// UserAgentStateCookieName returns the name of the user agent state cookie for the given configured cookie name. The
// cookie is read by the OpenID Connect Session Management 1.0 check session iframe so it can't be HTTP only, but it's
// host only and carries the prefix which requires it.
func UserAgentStateCookieName(name string) string {
	return CookieNamePrefixHost + name + CookieNameSuffixUserAgentState
}

// UserAgentState implements the Strategy interface.
func (p *DefaultStrategy) UserAgentState(ctx Context) (state string, ok bool) {
	if !p.userAgentState || ctx.IsAuthzEndpointRequest() {
		return "", false
	}

	current := ctx.GetCookie(UserAgentStateCookieName(p.config.Name))

	// The session cookie is strict and this cookie is not, so a cross-site request from a user agent with a session only
	// carries this one. It's the only evidence of the state in that case and must not be replaced.
	if len(current) != 0 && len(p.getCookieID(ctx, p.name)) == 0 {
		return current, true
	}

	id, session, err := p.get(ctx, false)
	if err != nil {
		return "", false
	}

	return p.refreshUserAgentState(ctx, id, current, session), true
}

func (p *DefaultStrategy) healUserAgentState(ctx Context, id string, session *UserSession) {
	if !p.userAgentState || len(id) == 0 {
		return
	}

	if current := ctx.GetCookie(UserAgentStateCookieName(p.config.Name)); len(current) != 0 {
		p.refreshUserAgentState(ctx, id, current, session)
	}
}

func (p *DefaultStrategy) refreshUserAgentState(ctx Context, id, current string, session *UserSession) (state string) {
	if state = p.getUserAgentState(session); state == current {
		return state
	}

	// The session may have been moved to a new identifier by another request after the user agent sent this one, in which
	// case the state it sent is still the state of that session.
	if len(current) != 0 && len(id) != 0 && session.IsAnonymous() && p.isMoved(ctx, id) {
		return current
	}

	p.issueUserAgentState(ctx, session)

	return state
}

func (p *DefaultStrategy) isMoved(ctx Context, sid string) (moved bool) {
	_, aid := p.getAuthzValue(sid)

	record, err := p.repository.Get(ctx, p.authzIssuer, aid)
	if err != nil {
		return true
	}

	return record != nil && string(record.GetSessionData()) == authzIndexMoved
}

func (p *DefaultStrategy) getUserAgentState(session *UserSession) (state string) {
	var pid, username string

	if session != nil && !session.IsAnonymous() {
		pid, username = session.PublicID, session.Username
	}

	return p.codec.SignCSRF([]byte(cookieValuePrefixUserAgentState + p.config.Domain + ":" + pid + ":" + username))
}

func (p *DefaultStrategy) issueUserAgentState(ctx Context, session *UserSession) {
	if !p.userAgentState || ctx.IsAuthzEndpointRequest() {
		return
	}

	var expires time.Time

	if session == nil || session.IsAnonymous() {
		expires = p.clock.Now().Add(sessionCookieLifetimeMinimum)
	} else {
		expires = p.getCookieExpires(p.getExpiration(*session))
	}

	//nolint:gosec // The cookie is deliberately readable by scripts in a third-party context, and carries a keyed hash rather than the session identifier.
	ctx.SetCookie(&http.Cookie{
		Name:     UserAgentStateCookieName(p.config.Name),
		Value:    p.getUserAgentState(session),
		Path:     "/",
		Expires:  expires,
		Secure:   true,
		HttpOnly: false,
		SameSite: http.SameSiteNoneMode,
	})
}
