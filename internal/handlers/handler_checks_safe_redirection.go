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
// When it is, the response also carries the auth level the target URL requires, if it can be determined.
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

	if body.OK {
		body.RequiredLevel = getRequiredLevel(ctx, s.Username, bodyJSON.URI)
	}

	if err = ctx.SetJSONBody(body); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred setting the safe redirection response body")
		ctx.SetJSONError(messageOperationFailed)

		return
	}
}

// getRequiredLevel returns the access control policy which applies to the user for a GET request to the URI, since the
// portal follows a redirection by navigating to it, or an empty string when it can't be determined. The groups are read
// through the user details cache, as the authz endpoints do, to answer as they would.
func getRequiredLevel(ctx *middlewares.AutheliaCtx, username, targetURI string) string {
	var (
		object  *authorization.Object
		details *authentication.UserDetails
		err     error
	)

	if object, err = parseRedirectTarget(fasthttp.MethodGet, targetURI); err != nil {
		ctx.GetLogger().WithError(err).Errorf("Error occurred determining the level the URI '%s' requires as it could not be parsed", redactedURIString(targetURI))

		return ""
	}

	if details, err = ctx.GetUserProvider().GetDetailsCached(username); err != nil {
		ctx.GetLogger().WithError(err).Errorf("Error occurred determining the level the URI '%s' requires for user '%s': error occurred loading user details", redactedURIString(targetURI), username)

		return ""
	}

	_, level := ctx.Providers.Authorizer.GetRequiredLevel(
		authorization.Subject{
			Username: username,
			Groups:   details.Groups,
			IP:       ctx.RemoteIP(),
		},
		*object)

	ctx.GetLogger().Debugf("Required level for the URL %s is %s", object, level)

	return level.String()
}
