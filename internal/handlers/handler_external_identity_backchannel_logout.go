// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"time"

	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
)

func endExternalIdentitySession(ctx *middlewares.AutheliaCtx, record model.ExternalIdentitySession, trigger string) (err error) {
	username, err := ctx.Providers.Session.DestroyByPublicID(ctx, record.SessionIssuer, record.PublicID)
	if err != nil {
		return err
	}

	if username != "" {
		ctx.GetLogger().WithFields(map[string]any{logging.FieldUsername: username, "trigger": trigger, "provider": record.Provider}).Info("User has logged out")
	}

	if logout := newUserLogout(ctx); logout.OpenIDConnect {
		_, errs := logout.EndSession(ctx, record.SessionIssuer, record.PublicID)

		// The refresh tokens of a session which has ended are revoked again by the collector, so only a session which hasn't
		// ended is a failure.
		if oidc.HasEndSessionError(errs, oidc.EndSessionStepLoad, oidc.EndSessionStepEnd) {
			return errors.Join(errs...)
		}

		logoutLogOpenIDConnectErrors(ctx, username, errs)
	}

	return ctx.Providers.StorageProvider.DeleteExternalIdentitySession(ctx, record.ID)
}

func endUnlinkedExternalIdentitySessions(ctx *middlewares.AutheliaCtx, link *model.ExternalIdentityLink, publicID string) (err error) {
	// The values of the link can't be trusted, so what they identify may be the sessions of another user.
	if !link.SignatureValid {
		return errors.New("the signature of the link is not valid so the sessions it established can't be determined")
	}

	record := model.NewExternalIdentityLogout(link.Protocol, link.Issuer, link.Subject, "", ctx.GetClock().Now(), lifespanExternalIdentityLogout)

	var errs []error

	// The sessions which already exist are ended even when this fails.
	if err = ctx.Providers.StorageProvider.SaveExternalIdentityLogout(ctx, record); err != nil {
		errs = append(errs, err)
	}

	sessions, err := ctx.Providers.StorageProvider.LoadExternalIdentitySessionsByLogout(ctx, record)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}

	for _, s := range sessions {
		if s.PublicID == publicID {
			continue
		}

		if err = endExternalIdentitySession(ctx, s, logoutTriggerExternalIdentityUnlinked); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func recordExternalIdentitySession(ctx *middlewares.AutheliaCtx, strategy session.Strategy, provider identity.Provider, claims *identity.IdentityClaims, publicID string, started time.Time) (err error) {
	record := model.NewExternalIdentitySession(model.ExternalIdentitySession{
		SessionIssuer: strategy.GetIssuer(),
		PublicID:      publicID,
		Protocol:      provider.Protocol(),
		Provider:      provider.ID(),
		ClientID:      claims.ClientID,
		Issuer:        claims.Issuer,
		Subject:       claims.Subject,
		SessionID:     claims.SessionID,
		SessionState:  claims.SessionState,
		IDToken:       []byte(claims.IDToken),
		CreatedAt:     ctx.GetClock().Now(),
	})

	if err = ctx.Providers.StorageProvider.SaveExternalIdentitySession(ctx, record); err != nil {
		return err
	}

	logouts, err := ctx.Providers.StorageProvider.LoadExternalIdentityLogoutsBySession(ctx, record)
	if err != nil {
		return err
	}

	for _, logout := range logouts {
		if logout.IncludesSignIn(record, started, ctx.GetClock().Now()) {
			return errExternalIdentityLoggedOut
		}
	}

	return nil
}
