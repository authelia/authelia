// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/regulation"
	"github.com/authelia/authelia/v4/internal/session"
)

func isExternalIdentityReauthentication(userSession *session.UserSession, flow *session.ExternalIdentityFlow) bool {
	return !userSession.IsAnonymous() && flow.Flow == flowNameOpenIDConnect && flow.SubFlow == "" && flow.FlowID != ""
}

func externalIdentityReauthenticationProvider(ctx *middlewares.AutheliaCtx, userSession *session.UserSession) (body *oidc.ConsentReauthenticationProvider) {
	if ctx.Providers.ExternalIdentity == nil || userSession.IsAnonymous() || !userSession.AuthenticationMethodRefs.FederatedIdentity {
		return nil
	}

	strategy, err := ctx.GetSessionProvider()
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred obtaining the session provider to determine if the user can authenticate again with an external provider")

		return nil
	}

	record, err := ctx.Providers.StorageProvider.LoadExternalIdentitySession(ctx, strategy.GetIssuer(), userSession.PublicID)
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred loading the external identity session to determine if the user can authenticate again with an external provider")

		return nil
	}

	if record == nil {
		return nil
	}

	provider, ok := ctx.Providers.ExternalIdentity.Get(record.Provider)
	if !ok || !isExternalIdentityReauthenticationSupported(provider, record) {
		return nil
	}

	return &oidc.ConsentReauthenticationProvider{ID: provider.ID(), Type: provider.Type(), Name: provider.Name(), LogoURI: provider.LogoURI()}
}

func isExternalIdentityReauthenticationSupported(provider identity.Provider, record *model.ExternalIdentitySession) bool {
	return provider.Type() == identity.ProviderTypeOpenIDConnect && provider.ID() == record.Provider && provider.Issuer() == record.Issuer
}

func handleExternalIdentityCallbackReauthenticate(ctx *middlewares.AutheliaCtx, provider identity.Provider, userSession *session.UserSession, flow *session.ExternalIdentityFlow, claims *identity.IdentityClaims, link *model.ExternalIdentityLink, failure string) {
	log := ctx.Logger.WithFields(map[string]any{"provider": provider.ID(), "username": userSession.Username})

	if link == nil || link.Username != userSession.Username {
		log.Errorf("%s: the user can't authenticate again with an external identity which isn't linked to them", logFmtErrExternalIdentityCallback)

		externalIdentityRedirect(ctx, failure)

		return
	}

	if !claims.AuthenticatedAt.After(userSession.LastVerifiedAuthenticatedTime()) {
		log.Errorf("%s: the external provider didn't show that the user authenticated again", logFmtErrExternalIdentityCallback)

		externalIdentityRedirect(ctx, failure)

		return
	}

	ban, value, expires, err := ctx.Providers.Regulator.BanCheck(ctx, userSession.Username)
	if err != nil {
		if errors.Is(err, regulation.ErrUserIsBanned) {
			doMarkAuthenticationAttemptWithRequest(ctx, false, regulation.NewBan(ban, value, expires), regulation.AuthType1FA, flow.TargetURL, flow.RequestMethod, nil)
		} else {
			log.WithError(err).Errorf(logFmtErrRegulationFail, regulation.AuthType1FA, userSession.Username)
		}

		externalIdentityRedirect(ctx, failure)

		return
	}

	details, err := externalIdentityReauthenticate(ctx, provider, userSession, flow, claims)
	if err != nil {
		doMarkAuthenticationAttemptWithRequest(ctx, false, regulation.NewBan(regulation.BanTypeNone, userSession.Username, nil), regulation.AuthType1FA, flow.TargetURL, flow.RequestMethod, err)

		externalIdentityRedirect(ctx, failure)

		return
	}

	recordUserSignIn(ctx, userSession.Username)

	if err = ctx.Providers.StorageProvider.UpdateExternalIdentityLinkSignIn(ctx, link.ID, ctx.GetClock().Now()); err != nil {
		log.WithError(err).Warnf("%s: the sign in could not be recorded against the link", logFmtErrExternalIdentityCallback)
	}

	doMarkAuthenticationAttemptWithRequest(ctx, true, regulation.NewBan(regulation.BanTypeNone, userSession.Username, nil), regulation.AuthType1FA, flow.TargetURL, flow.RequestMethod, nil)

	handleExternalIdentityFlowRedirect(ctx, userSession, details, flow.FlowID, flow.Flow, flow.SubFlow, flow.UserCode)
}

func externalIdentityReauthenticate(ctx *middlewares.AutheliaCtx, provider identity.Provider, userSession *session.UserSession, flow *session.ExternalIdentityFlow, claims *identity.IdentityClaims) (details *authentication.UserDetails, err error) {
	if details, err = ctx.Providers.UserProvider.GetDetails(userSession.Username); err != nil {
		return nil, fmt.Errorf("error retrieving the user details: %w", err)
	}

	strategy, err := ctx.GetSessionProvider()
	if err != nil {
		return nil, fmt.Errorf("error retrieving the session provider: %w", err)
	}

	record, err := ctx.Providers.StorageProvider.LoadExternalIdentitySession(ctx, strategy.GetIssuer(), userSession.PublicID)
	if err != nil {
		return nil, err
	}

	if record == nil || !isExternalIdentityReauthenticationSupported(provider, record) {
		return nil, errExternalIdentityReauthenticationProvider
	}

	// ASVS v5.0.0-7.2.4: the user is given a new session identifier when they authenticate again.
	if err = ctx.RegenerateSession(); err != nil {
		return nil, fmt.Errorf("error regenerating the session: %w", err)
	}

	userSession.SetOneFactorExternalIdentityReauthenticate(ctx.GetClock().Now(), claims.AuthenticatedAt)

	if err = ctx.SaveSession(userSession); err != nil {
		return nil, fmt.Errorf("error saving the session: %w", err)
	}

	// The session is now that of the new session at the provider, so it's what a logout at the provider is about.
	if err = ctx.Providers.StorageProvider.DeleteExternalIdentitySession(ctx, record.ID); err == nil {
		err = recordExternalIdentitySession(ctx, strategy, provider, claims, userSession.PublicID, flow.Expires.Add(-timeoutExternalIdentityFlow))
	}

	if err != nil {
		return nil, errors.Join(fmt.Errorf("the session can't be retained as a logout at the external provider or removing the link couldn't end it: %w", err), strategy.Destroy(ctx))
	}

	return details, nil
}

func externalIdentityCallbackErrorLocation(userSession *session.UserSession, flow *session.ExternalIdentityFlow, id string, matches bool) string {
	switch {
	case userSession.IsAnonymous():
		return pathExternalIdentityError
	case matches && isExternalIdentityReauthentication(userSession, flow):
		return strings.TrimPrefix(oidc.FrontendEndpointPathConsentDecision, "/") + "?" + url.Values{
			queryArgFlow:                  []string{flow.Flow},
			queryArgFlowID:                []string{flow.FlowID},
			queryArgExternalIdentityError: []string{"true"},
		}.Encode()
	default:
		return externalIdentityLinkingErrorLocation(id)
	}
}
