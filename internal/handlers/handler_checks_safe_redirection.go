// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"net/url"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/session"
)

// CheckSafeRedirectionPOST handler checking whether the redirection to a given URL provided in body is safe.
// When it is, the response also says whether the session's auth level is sufficient for it, if it can be determined.
func CheckSafeRedirectionPOST(ctx *middlewares.AutheliaCtx) {
	var (
		s   session.UserSession
		err error
	)
	if s, err = ctx.GetSession(); err != nil {
		ctx.ReplyUnauthorized()
		return
	}

	if s.IsAnonymous() {
		ctx.ReplyUnauthorized()
		return
	}

	var (
		bodyJSON  checkURIWithinDomainRequestBody
		targetURI *url.URL
	)

	if err = ctx.ParseBody(&bodyJSON); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred parsing the safe redirection request body")
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if targetURI, err = url.ParseRequestURI(bodyJSON.URI); err != nil {
		ctx.GetLogger().WithError(err).Errorf("Error occurred determining if the URI '%s' is safe to redirect to as it could not be parsed", bodyJSON.URI)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	body := checkURIWithinDomainResponseBody{OK: ctx.IsSafeRedirectionTargetURI(targetURI)}

	// The session only exists on its own cookie domain, so it can't access a target on another one.
	if body.OK && ctx.GetCookieDomainFromTargetURI(targetURI) == s.CookieDomain {
		body.AuthLevel = checkAuthLevel(ctx, s, bodyJSON.URI)
	}

	if err = ctx.SetJSONBody(body); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred setting the safe redirection response body")
		ctx.SetJSONError(messageOperationFailed)

		return
	}
}

// checkAuthLevel returns whether the session's auth level is sufficient for a GET request to the URI, since the portal
// follows a redirection by navigating to it, or an empty string when it can't be determined. The groups are read
// through the user details cache, as the authz endpoints do, to answer as they would.
func checkAuthLevel(ctx *middlewares.AutheliaCtx, userSession session.UserSession, targetURI string) string {
	var (
		object  *authorization.Object
		details *authentication.UserDetails
		err     error
	)

	if object, err = parseRedirectTarget(fasthttp.MethodGet, targetURI); err != nil {
		ctx.GetLogger().WithError(err).Errorf("Error occurred determining the auth level the URI '%s' requires as it could not be parsed", redactedURIString(targetURI))

		return ""
	}

	details, err = ctx.GetUserProvider().GetDetailsCached(userSession.Username)

	switch {
	case err != nil:
		ctx.GetLogger().WithError(err).Errorf("Error occurred determining the auth level the URI '%s' requires of user '%s': error occurred loading user details", redactedURIString(targetURI), userSession.Username)

		return ""
	case details == nil:
		ctx.GetLogger().Errorf("Error occurred determining the auth level the URI '%s' requires of user '%s': no user details were returned", redactedURIString(targetURI), userSession.Username)

		return ""
	}

	_, required := ctx.Providers.Authorizer.GetRequiredLevel(
		authorization.Subject{
			Username: userSession.Username,
			Groups:   details.Groups,
			IP:       ctx.RemoteIP(),
		},
		*object)

	level := userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA)

	// A denied target counts as sufficient: no higher level would grant access to it, and the target refuses it itself.
	sufficient := required == authorization.Denied || authorization.IsAuthLevelSufficient(level, required)

	ctx.GetLogger().Debugf("Auth level %s is sufficient for the URL %s which requires %s: %t", level, object, required, sufficient)

	if sufficient {
		return authLevelCheckSufficient
	}

	return authLevelCheckInsufficient
}
