// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
)

func externalIdentityEndSessionLoad(ctx *middlewares.AutheliaCtx, userSession *session.UserSession, body *bodyLogout) (record *model.ExternalIdentitySession) {
	if !ctx.Providers.ExternalIdentity.EndSessionEnabled() || !oidcLogoutAuthenticated(userSession) {
		return nil
	}

	// A user who is switching to another during a consent flow stays in it, so they aren't sent to the provider.
	if body.FlowID != "" && !body.Confirmed {
		return nil
	}

	provider, err := ctx.GetSessionProvider()
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred obtaining the session provider during logout: the user is not signed out of the external provider")

		return nil
	}

	if record, err = ctx.Providers.StorageProvider.LoadExternalIdentitySession(ctx, provider.GetIssuer(), userSession.PublicID); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred loading the external identity session during logout: the user is not signed out of the external provider")

		return nil
	}

	return record
}

func externalIdentityEndSessionProviderName(ctx *middlewares.AutheliaCtx) (name string) {
	if !ctx.Providers.ExternalIdentity.EndSessionEnabled() {
		return ""
	}

	userSession, err := ctx.GetSession()
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred obtaining the user session to determine if the user is also signed out of an external provider")

		return ""
	}

	record := externalIdentityEndSessionLoad(ctx, &userSession, &bodyLogout{})
	if record == nil {
		return ""
	}

	return ctx.Providers.ExternalIdentity.EndSessionProviderName(record)
}

func externalIdentityEndSession(ctx *middlewares.AutheliaCtx, record *model.ExternalIdentitySession, username, target string) string {
	if record == nil {
		return ""
	}

	log := ctx.GetLogger().WithField(logging.FieldProvider, record.Provider)

	origin, err := ctx.GetOrigin()
	if err != nil {
		log.WithError(err).Error("Error occurred determining the post logout redirect uri: the user is not signed out of the external provider")

		return ""
	}

	redirectURI := fmt.Sprintf("%s://%s%s%s", origin.Scheme, origin.Host, strings.TrimSuffix(ctx.BasePath(), "/"), pathExternalIdentityPostLogout)

	request, err := ctx.Providers.ExternalIdentity.EndSession(ctx, record, redirectURI)
	if err != nil {
		log.WithError(err).Error("Error occurred creating the logout request: the user is not signed out of the external provider")

		return ""
	}

	if request == nil {
		return ""
	}

	pending := model.NewExternalIdentityEndSession(request.State, target, ctx.GetClock().Now(), request.ExpiresAt)

	// The user is still signed out of the provider when this fails, and goes to the portal afterwards.
	if err = ctx.Providers.StorageProvider.SaveExternalIdentityEndSession(ctx, pending); err != nil {
		log.WithError(err).Error("Error occurred saving the logout request: the user goes to the portal once they are signed out of the external provider")
	}

	log.WithFields(map[string]any{logging.FieldUsername: username, logging.FieldSignature: pending.StateSignature}).Info("User is being sent to the external provider to be signed out of it")

	return request.URL
}

func externalIdentityEndSessionTarget(ctx *middlewares.AutheliaCtx, body *bodyLogout, response *bodyLogoutResponse) string {
	switch {
	case response.RedirectURL != "":
		return response.RedirectURL
	case response.SafeTargetURL:
		return body.TargetURL
	}

	root := ctx.TemplateRootURL()

	if restore, err := url.ParseRequestURI(body.RestoreURL); err == nil && ctx.IsSafeRedirectionTargetURI(restore) {
		root.RawQuery = url.Values{queryArgRD: []string{restore.String()}}.Encode()
	}

	return root.String()
}

// ExternalIdentityPostLogoutGET is where an external identity provider returns the user once it has signed them out. The
// user has no session by then. A return which isn't recognized goes to the portal, as there is nothing the user could do
// about it.
func ExternalIdentityPostLogoutGET(ctx *middlewares.AutheliaCtx) {
	target := ctx.TemplateRootURL().String()

	if states := ctx.QueryArgs().PeekMulti("state"); len(states) == 1 && len(states[0]) != 0 {
		signature := model.NewExternalIdentityEndSessionSignature(string(states[0]))

		log := ctx.GetLogger().WithField(logging.FieldSignature, signature)

		record, err := ctx.Providers.StorageProvider.ConsumeExternalIdentityEndSession(ctx, signature)

		switch {
		case err != nil:
			log.WithError(err).Error("Error occurred loading the logout request the external provider returned the user from")
		case record == nil:
			log.Debug("The external provider returned the user from a logout with a state which is not known")
		case ctx.GetClock().Now().Before(record.ExpiresAt):
			target = record.TargetURL

			log.Info("The external provider returned the user from a logout")
		default:
			log.Info("The external provider returned the user from a logout which has expired: the user goes to the portal")
		}
	} else {
		ctx.GetLogger().Debug("The external provider returned the user from a logout without exactly one state")
	}

	// The target must not be normalized or resolved against the request as SpecialRedirect does, as a post logout redirect URI
	// has to be used exactly as it was registered and may have a private-use scheme.
	ctx.SetStatusCode(fasthttp.StatusFound)
	ctx.Response.Header.Set(fasthttp.HeaderLocation, target)
}
