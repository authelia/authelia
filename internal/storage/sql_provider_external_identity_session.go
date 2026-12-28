// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/utils"
)

// SaveExternalIdentitySession saves the record of a session which was established by a sign in with an external identity
// provider. The ID Token is encrypted.
func (p *SQLProvider) SaveExternalIdentitySession(ctx context.Context, session model.ExternalIdentitySession) (err error) {
	if session.IDToken, err = utils.Encrypt(session.IDToken, p.aad.GetIssuer(tableExternalIdentitySession, columnIDToken, session.PublicID, session.SessionIssuer), p.keys.encryption); err != nil {
		return fmt.Errorf("error encrypting external identity session id token for provider '%s': %w", session.Provider, err)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertExternalIdentitySession,
		session.SessionIssuer, session.PublicID, session.Protocol, session.Provider, session.ClientID, session.Issuer, session.Subject, session.SessionID,
		session.SessionState, session.IDToken, session.SubjectSignature, session.SessionIDSignature, session.CreatedAt.UTC()); err != nil {
		return fmt.Errorf("error inserting external identity session for provider '%s': %w", session.Provider, err)
	}

	return nil
}

// LoadExternalIdentitySession loads the record of a session including its ID Token. It returns nil when the session wasn't
// established by a sign in with an external identity provider.
func (p *SQLProvider) LoadExternalIdentitySession(ctx context.Context, sessionIssuer, publicID string) (session *model.ExternalIdentitySession, err error) {
	session = &model.ExternalIdentitySession{}

	if err = p.conn(ctx).GetContext(ctx, session, p.sqlSelectExternalIdentitySession, sessionIssuer, publicID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting external identity session: %w", err)
	}

	if session.IDToken, err = utils.Decrypt(session.IDToken, p.aad.GetIssuer(tableExternalIdentitySession, columnIDToken, session.PublicID, session.SessionIssuer), p.keys.encryption); err != nil {
		return nil, fmt.Errorf("error decrypting external identity session id token with id '%d': %w", session.ID, err)
	}

	return session, nil
}

// LoadExternalIdentitySessionsByLogout loads the records of the sessions a logout is about, without the ID
// Tokens.
func (p *SQLProvider) LoadExternalIdentitySessionsByLogout(ctx context.Context, logout model.ExternalIdentityLogout) (sessions []model.ExternalIdentitySession, err error) {
	if err = p.conn(ctx).SelectContext(ctx, &sessions, p.sqlSelectExternalIdentitySessionsBySignature, logout.SessionIDSignature, logout.SubjectSignature); err != nil {
		return nil, fmt.Errorf("error selecting external identity sessions by logout: %w", err)
	}

	return slices.DeleteFunc(sessions, func(session model.ExternalIdentitySession) bool { return !logout.Includes(session) }), nil
}

// LoadExternalIdentitySessions pages the records of the sessions by ascending id, without the ID Tokens.
func (p *SQLProvider) LoadExternalIdentitySessions(ctx context.Context, after, limit int) (sessions []model.ExternalIdentitySession, err error) {
	if err = p.conn(ctx).SelectContext(ctx, &sessions, p.sqlSelectExternalIdentitySessions, after, limit); err != nil {
		return nil, fmt.Errorf("error selecting external identity sessions: %w", err)
	}

	return sessions, nil
}

// DeleteExternalIdentitySession deletes the record of a session. It is not an error when there is no such record.
func (p *SQLProvider) DeleteExternalIdentitySession(ctx context.Context, id int) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteExternalIdentitySession, id); err != nil {
		return fmt.Errorf("error deleting external identity session with id '%d': %w", id, err)
	}

	return nil
}

// SaveExternalIdentityLogout saves a logout an external identity provider reported.
func (p *SQLProvider) SaveExternalIdentityLogout(ctx context.Context, logout model.ExternalIdentityLogout) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertExternalIdentityLogout,
		logout.SubjectSignature, logout.SessionIDSignature, logout.ReceivedAt.UTC(), logout.ExpiresAt.UTC()); err != nil {
		return fmt.Errorf("error inserting external identity logout: %w", err)
	}

	return nil
}

// LoadExternalIdentityLogoutsBySession loads the logouts which may be about a session, including any which has expired.
func (p *SQLProvider) LoadExternalIdentityLogoutsBySession(ctx context.Context, session model.ExternalIdentitySession) (logouts []model.ExternalIdentityLogout, err error) {
	if err = p.conn(ctx).SelectContext(ctx, &logouts, p.sqlSelectExternalIdentityLogoutsBySignature, session.SessionIDSignature, session.SubjectSignature); err != nil {
		return nil, fmt.Errorf("error selecting external identity logouts by session: %w", err)
	}

	return slices.DeleteFunc(logouts, func(logout model.ExternalIdentityLogout) bool { return !logout.Includes(session) }), nil
}

// DeleteExpiredExternalIdentityLogouts removes every logout which expired at or before now.
func (p *SQLProvider) DeleteExpiredExternalIdentityLogouts(ctx context.Context, now time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteExpiredExternalIdentityLogouts, now.UTC()); err != nil {
		return fmt.Errorf("error deleting expired external identity logouts: %w", err)
	}

	return nil
}

// SaveExternalIdentityEndSession saves where a user goes once the external identity provider they are being signed out of
// returns them.
func (p *SQLProvider) SaveExternalIdentityEndSession(ctx context.Context, session model.ExternalIdentityEndSession) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertExternalIdentityEndSession,
		session.StateSignature, session.TargetURL, session.CreatedAt.UTC(), session.ExpiresAt.UTC()); err != nil {
		return fmt.Errorf("error inserting external identity end session: %w", err)
	}

	return nil
}

// ConsumeExternalIdentityEndSession loads and deletes the record with the signature of the state, including one which
// expired. It returns nil when there is no such record, or another request consumed it.
func (p *SQLProvider) ConsumeExternalIdentityEndSession(ctx context.Context, signature string) (session *model.ExternalIdentityEndSession, err error) {
	session = &model.ExternalIdentityEndSession{}

	if err = p.conn(ctx).GetContext(ctx, session, p.sqlSelectExternalIdentityEndSession, signature); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting external identity end session: %w", err)
	}

	result, err := p.conn(ctx).ExecContext(ctx, p.sqlDeleteExternalIdentityEndSession, session.ID)
	if err != nil {
		return nil, fmt.Errorf("error deleting external identity end session with id '%d': %w", session.ID, err)
	}

	affected, err := result.RowsAffected()

	switch {
	case err != nil:
		return nil, fmt.Errorf("error deleting external identity end session with id '%d': %w", session.ID, err)
	case affected == 0:
		return nil, nil
	default:
		return session, nil
	}
}

// DeleteExpiredExternalIdentityEndSessions removes every such record which expired at or before now.
func (p *SQLProvider) DeleteExpiredExternalIdentityEndSessions(ctx context.Context, now time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteExpiredExternalIdentityEndSessions, now.UTC()); err != nil {
		return fmt.Errorf("error deleting expired external identity end sessions: %w", err)
	}

	return nil
}
