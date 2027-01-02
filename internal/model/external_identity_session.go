// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"time"
)

// NewExternalIdentitySession returns the ExternalIdentitySession for the session, with the signatures of its subject and
// session id.
func NewExternalIdentitySession(session ExternalIdentitySession) ExternalIdentitySession {
	session.SubjectSignature = externalIdentitySignature(externalIdentitySignatureSubject, session.Protocol, session.Issuer, session.Subject)
	session.SessionIDSignature = externalIdentitySignature(externalIdentitySignatureSessionID, session.Protocol, session.Issuer, session.SessionID)

	return session
}

// ExternalIdentitySession is a session which was established by a sign in with an external identity provider. The issuer
// and subject find the sessions to end when the link is removed. For an OpenID Connect 1.0 provider it also has what each of the OpenID Connect 1.0 logout specifications needs to end the session at either party:
// the issuer, subject, and session id for a Back-Channel or Front-Channel Logout, the ID Token and client id for a
// RP-Initiated Logout, and the session state and client id for Session Management.
type ExternalIdentitySession struct {
	ID            int    `db:"id"`
	SessionIssuer string `db:"session_issuer"`
	PublicID      string `db:"public_id"`
	Protocol      string `db:"protocol"`
	Provider      string `db:"provider"`
	ClientID      string `db:"client_id"`
	Issuer        string `db:"issuer"`
	Subject       string `db:"subject"`

	// SessionID is the 'sid' claim of the ID Token, which is empty when it has none.
	SessionID string `db:"sid"`

	// SessionState is the 'session_state' of the authorization response, which is empty when it has none.
	SessionState string `db:"session_state"`

	// IDToken is the ID Token as it was issued, which is empty when the provider doesn't issue one or doesn't sign the
	// user out when they sign out of Authelia. It's encrypted in the storage, and is only loaded with a single session.
	IDToken []byte `db:"id_token"`

	// SubjectSignature and SessionIDSignature are what a session is found by. The values they're for are only unique within
	// a protocol and issuer, and are too long for the storage providers to index.
	SubjectSignature   string `db:"subject_signature"`
	SessionIDSignature string `db:"session_id_signature"`

	CreatedAt time.Time `db:"created_at"`
}

// NewExternalIdentityLogout returns the ExternalIdentityLogout for a logout an external identity provider reported. Either
// the subject or the sid may be empty.
func NewExternalIdentityLogout(protocol, issuer, subject, sid string, now time.Time, lifespan time.Duration) ExternalIdentityLogout {
	return ExternalIdentityLogout{
		SubjectSignature:   externalIdentitySignature(externalIdentitySignatureSubject, protocol, issuer, subject),
		SessionIDSignature: externalIdentitySignature(externalIdentitySignatureSessionID, protocol, issuer, sid),
		ReceivedAt:         now,
		ExpiresAt:          now.Add(lifespan),
	}
}

// ExternalIdentityLogout is a logout an external identity provider reported. It's kept for as long as a sign in which was
// already in progress when it was reported may take to complete, as that session doesn't exist to be ended until then.
type ExternalIdentityLogout struct {
	ID                 int       `db:"id"`
	SubjectSignature   string    `db:"subject_signature"`
	SessionIDSignature string    `db:"session_id_signature"`
	ReceivedAt         time.Time `db:"received_at"`
	ExpiresAt          time.Time `db:"expires_at"`
}

// Includes returns true when the logout is about the session. A logout with a session id is about the session which has
// it, and about the sessions of its subject which were established without one. A logout with only a subject is about every
// session of the subject.
func (l ExternalIdentityLogout) Includes(session ExternalIdentitySession) bool {
	if l.SessionIDSignature != "" && l.SessionIDSignature == session.SessionIDSignature {
		return true
	}

	return l.includesSubject(session)
}

// IncludesSignIn returns true when the logout is about the session given the time the sign in which established it was
// started. A logout which is only about the session because of the subject isn't when it was reported before that, as the
// user has since signed in again.
func (l ExternalIdentityLogout) IncludesSignIn(session ExternalIdentitySession, started, now time.Time) bool {
	switch {
	case now.After(l.ExpiresAt.Add(externalIdentityLogoutLeeway)):
		return false
	case l.SessionIDSignature != "" && l.SessionIDSignature == session.SessionIDSignature:
		return true
	default:
		return l.includesSubject(session) && !l.ReceivedAt.Before(started.Add(-externalIdentityLogoutLeeway))
	}
}

func (l ExternalIdentityLogout) includesSubject(session ExternalIdentitySession) bool {
	return l.SubjectSignature != "" && l.SubjectSignature == session.SubjectSignature && (l.SessionIDSignature == "" || session.SessionIDSignature == "")
}

// NewExternalIdentityEndSession returns the ExternalIdentityEndSession for a request with the state.
func NewExternalIdentityEndSession(state, target string, now, expires time.Time) ExternalIdentityEndSession {
	return ExternalIdentityEndSession{
		StateSignature: NewExternalIdentityEndSessionSignature(state),
		TargetURL:      target,
		CreatedAt:      now,
		ExpiresAt:      expires,
	}
}

// NewExternalIdentityEndSessionSignature returns the signature an ExternalIdentityEndSession is found by.
func NewExternalIdentityEndSessionSignature(state string) string {
	sum := sha256.Sum256([]byte(state))

	return hex.EncodeToString(sum[:])
}

// ExternalIdentityEndSession is where a user goes once the external identity provider they are being signed out of returns
// them. The session they had no longer exists by then, so it can't be stored there.
type ExternalIdentityEndSession struct {
	ID             int       `db:"id"`
	StateSignature string    `db:"state_signature"`
	TargetURL      string    `db:"target_url"`
	CreatedAt      time.Time `db:"created_at"`
	ExpiresAt      time.Time `db:"expires_at"`
}

func externalIdentitySignature(kind, protocol, issuer, value string) string {
	if value == "" {
		return ""
	}

	h := sha256.New()

	var length [8]byte

	for _, part := range []string{kind, protocol, issuer, value} {
		binary.BigEndian.PutUint64(length[:], uint64(len(part)))

		h.Write(length[:])
		h.Write([]byte(part))
	}

	return hex.EncodeToString(h.Sum(nil))
}
