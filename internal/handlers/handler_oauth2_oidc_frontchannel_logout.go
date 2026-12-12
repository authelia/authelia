// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
)

func oidcFrontChannelLogoutURIs(ctx *middlewares.AutheliaCtx, ended []model.OAuth2SessionEnded) (uris []string) {
	if ctx.Providers.OpenIDConnect == nil {
		return nil
	}

	seen := map[string]struct{}{}

	for _, session := range ended {
		clients := oidcFrontChannelLogoutClients(ctx, session.ClientIDs)

		if len(clients) == 0 {
			continue
		}

		for _, result := range ctx.Providers.OpenIDConnect.BuildFrontChannelLogout(ctx, oauthelia2.NewFrontChannelLogoutRequest(session.SessionID, clients)) {
			if result.Skipped {
				ctx.GetLogger().Debugf("The Front-Channel Logout of the client with id '%s' was skipped during logout: %s", result.ClientID, result.Reason)

				continue
			}

			if _, ok := seen[result.URI]; ok {
				continue
			}

			seen[result.URI] = struct{}{}

			uris = append(uris, result.URI)
		}
	}

	return uris
}

func oidcFrontChannelLogoutClients(ctx *middlewares.AutheliaCtx, ids []string) (clients []oauthelia2.Client) {
	for _, id := range ids {
		client, err := ctx.Providers.OpenIDConnect.GetRegisteredClient(ctx, id)
		if err != nil {
			ctx.GetLogger().WithError(err).Debugf("The Front-Channel Logout of the client with id '%s' was skipped during logout: the client could not be found", id)

			continue
		}

		if client.GetFrontChannelLogoutURI() == "" {
			continue
		}

		clients = append(clients, client)
	}

	return clients
}
