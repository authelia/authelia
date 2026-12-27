// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"encoding/hex"
	"net/http"
	"strings"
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

	// The session cookie is strict and this cookie is not, so a request from another site, or from a frame within another
	// site, from a user agent with a session only carries this one. It's the only evidence of the state in that case and
	// must not be replaced, unless the user agent indicates it's a first-party request and so would have carried the
	// session cookie if it held one.
	if len(current) != 0 && !ctx.IsFirstPartyRequest() && len(p.getCookieID(ctx, p.name)) == 0 {
		return current, true
	}

	id, session, err := p.get(ctx, false)
	if err != nil {
		return "", false
	}

	return p.refreshUserAgentState(ctx, id, current, session)
}

func (p *DefaultStrategy) healUserAgentState(ctx Context, id string, session *UserSession) {
	if !p.userAgentState || (len(id) == 0 && !ctx.IsFirstPartyRequest()) {
		return
	}

	// A missing cookie is issued as well, as the check session iframe can only report an error without one, so the user
	// agent would otherwise never learn of a change after the cookie expired.
	p.refreshUserAgentState(ctx, id, ctx.GetCookie(UserAgentStateCookieName(p.config.Name)), session)
}

func (p *DefaultStrategy) refreshUserAgentState(ctx Context, id, current string, session *UserSession) (state string, ok bool) {
	if p.isUserAgentState(session, current) {
		return current, true
	}

	// The session may have been moved to a new identifier by another request after the user agent sent this one, in which
	// case the state it sent is still the state of that session.
	if len(current) != 0 && len(id) != 0 && session.IsAnonymous() && p.isMoved(ctx, id) {
		return current, true
	}

	return p.issueUserAgentState(ctx, session)
}

func (p *DefaultStrategy) isMoved(ctx Context, sid string) (moved bool) {
	_, aid := p.getAuthzValue(sid)

	record, err := p.repository.Get(ctx, p.authzIssuer, aid)
	if err != nil {
		logContext(ctx).WithError(err).Debug("Error occurred determining if the session was moved, the user agent state will be replaced")

		return false
	}

	return record != nil && string(record.GetSessionData()) == authzIndexMoved
}

// The signed in state is derived from the session, so it's the same for every user agent with that session. The signed
// out state carries a random nonce instead of being a constant, as otherwise a session state calculated from it while
// signed out could be replayed to the check session iframe of any user agent to learn if it's signed in.
func (p *DefaultStrategy) isUserAgentState(session *UserSession, state string) bool {
	if session == nil || session.IsAnonymous() {
		return p.isSignedOutUserAgentState(state)
	}

	return state == p.getSignedInUserAgentState(session)
}

func (p *DefaultStrategy) getSignedInUserAgentState(session *UserSession) (state string) {
	return p.codec.SignCSRF([]byte(cookieValuePrefixUserAgentState + p.config.Domain + ":" + session.PublicID + ":" + session.Username))
}

func (p *DefaultStrategy) newSignedOutUserAgentState() (state string, err error) {
	var nonce []byte

	if nonce, err = p.codec.GenerateUserAgentStateNonce(); err != nil {
		return "", err
	}

	value := hex.EncodeToString(nonce)

	return value + "." + p.codec.SignCSRF(p.getSignedOutUserAgentStateMessage(value)), nil
}

func (p *DefaultStrategy) isSignedOutUserAgentState(state string) bool {
	nonce, signature, found := strings.Cut(state, ".")

	return found && len(nonce) != 0 && p.codec.VerifyCSRF(p.getSignedOutUserAgentStateMessage(nonce), signature)
}

func (p *DefaultStrategy) getSignedOutUserAgentStateMessage(nonce string) []byte {
	return []byte(cookieValuePrefixUserAgentStateSignedOut + p.config.Domain + ":" + nonce)
}

func (p *DefaultStrategy) getUserAgentStateExpires(session *UserSession) (expires time.Time) {
	expiration := p.getExpiration(*session)
	expires = p.getCookieExpires(expiration)

	if expiration == 0 || session.Expires == 0 {
		return expires
	}

	issued := time.Unix(session.Expires, 0).Add(-expiration)

	if bounded := issued.Add(expires.Sub(p.clock.Now())); bounded.Before(expires) {
		return bounded
	}

	return expires
}

func (p *DefaultStrategy) issueUserAgentState(ctx Context, session *UserSession) (state string, ok bool) {
	if !p.userAgentState || ctx.IsAuthzEndpointRequest() {
		return "", false
	}

	var expires time.Time

	if session == nil || session.IsAnonymous() {
		// A signed out state the user agent already holds is kept, as the user agent is still signed out.
		if state = ctx.GetCookie(UserAgentStateCookieName(p.config.Name)); !p.isSignedOutUserAgentState(state) {
			var err error

			if state, err = p.newSignedOutUserAgentState(); err != nil {
				return "", false
			}
		}

		expires = p.clock.Now().Add(sessionCookieLifetimeMinimum)
	} else {
		state = p.getSignedInUserAgentState(session)
		expires = p.getUserAgentStateExpires(session)
	}

	//nolint:gosec // The cookie is deliberately readable by scripts in a third-party context, and carries a keyed hash rather than the session identifier.
	ctx.SetCookie(&http.Cookie{
		Name:     UserAgentStateCookieName(p.config.Name),
		Value:    state,
		Path:     "/",
		Expires:  expires,
		Secure:   true,
		HttpOnly: false,
		SameSite: http.SameSiteNoneMode,
	})

	return state, true
}
