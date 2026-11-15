// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"errors"
	"time"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
)

// NewUserSession creates a user session for the given username. This is the only supported way to give a session a
// username, as changing it on a live session would strand the repository lookups which refer to the previous value.
// A session which should belong to a different user must be destroyed and a new one created in its place.
func NewUserSession(username string) UserSession {
	return UserSession{
		Username:       username,
		KeepMeLoggedIn: false,
		LastActivity:   0,
	}
}

// NewDefaultUserSession create a default anonymous user session.
func NewDefaultUserSession() UserSession {
	return NewUserSession("")
}

// IsAnonymous returns true if the username is empty or the AuthenticationLevel is authentication.NotAuthenticated.
func (s *UserSession) IsAnonymous() bool {
	return s.AuthenticationLevel(false) == authentication.NotAuthenticated
}

// RequiresPersistence returns true if the session holds state which must be persisted to the Repository. Every session
// which belongs to a user does, whereas an anonymous session only does when it carries state such as a pending WebAuthn
// ceremony or password reset. The identifiers, activity, expiry, and remember me values of an anonymous session are
// meaningless without a user and are disregarded.
func (s *UserSession) RequiresPersistence() bool {
	switch {
	case s.Username != "",
		s.FirstFactorAuthnTimestamp != 0,
		s.SecondFactorAuthnTimestamp != 0,
		s.AuthenticationMethodRefs.FactorKnowledge(),
		s.AuthenticationMethodRefs.FactorPossession(),
		s.AuthenticationMethodRefs.WebAuthnUserPresence,
		s.AuthenticationMethodRefs.WebAuthnUserVerified,
		s.AuthenticationMethodRefs.FederatedIdentity,
		len(s.AuthenticationMethodRefs.Extra) != 0,
		s.WebAuthn != nil,
		s.WebAuthnConditional != nil,
		s.TOTP != nil,
		s.PasswordResetUsername != nil,
		s.PasswordChangeRequiredUsername != nil,
		!s.PasswordResetExpires.IsZero(),
		s.Elevations.User != nil,
		s.ExternalIdentity != nil,
		s.ExternalIdentityPending != nil:
		return true
	default:
		return false
	}
}

// AuthenticationLevel returns the authentication.Level for this session.
func (s *UserSession) AuthenticationLevel(passkey2FA bool) authentication.Level {
	switch {
	case s.Username == "":
		return authentication.NotAuthenticated
	case s.AuthenticationMethodRefs.FactorPossession() && s.AuthenticationMethodRefs.FactorKnowledge():
		return authentication.TwoFactor
	case passkey2FA && s.AuthenticationMethodRefs.WebAuthn && s.AuthenticationMethodRefs.WebAuthnUserVerified:
		return authentication.TwoFactor
	case s.AuthenticationMethodRefs.FederatedIdentity && s.AuthenticationMethodRefs.FactorPossession():
		return authentication.TwoFactor
	case s.AuthenticationMethodRefs.FactorPossession() || s.AuthenticationMethodRefs.FactorKnowledge():
		return authentication.OneFactor
	case s.AuthenticationMethodRefs.FederatedIdentity:
		return authentication.OneFactor
	default:
		return authentication.NotAuthenticated
	}
}

// SetOneFactorPassword sets the 1FA AMR's and expected property values for one factor password authentication. The
// session must already have been constructed for the authenticating user via NewUserSession.
func (s *UserSession) SetOneFactorPassword(now time.Time, keepMeLoggedIn bool) {
	s.setOneFactor(now, keepMeLoggedIn)

	s.AuthenticationMethodRefs.KnowledgeBasedAuthentication = true
	s.AuthenticationMethodRefs.UsernameAndPassword = true
}

// SetPasswordChangeRequired records that the user proved their password but must change it before they can
// authenticate. No authentication level, timestamp or method reference is set: the session is a holding state which
// permits nothing except the password change itself. The username is recorded only in PasswordChangeRequiredUsername
// so the session stays anonymous to every other consumer.
func (s *UserSession) SetPasswordChangeRequired(now time.Time, username string) {
	s.LastActivity = now.Unix()
	s.PasswordChangeRequiredUsername = new(username)
}

// IsPasswordChangeRequired returns true while the session is held pending a password change.
func (s *UserSession) IsPasswordChangeRequired() bool {
	return s.PasswordChangeRequiredUsername != nil && *s.PasswordChangeRequiredUsername != ""
}

// SetOneFactorPasskey sets the 1FA AMR's and expected property values for one factor passkey authentication. The
// session must already have been constructed for the authenticating user via NewUserSession.
func (s *UserSession) SetOneFactorPasskey(now time.Time, keepMeLoggedIn, hardware, userPresence, userVerified bool) {
	s.setOneFactor(now, keepMeLoggedIn)

	s.setWebAuthn(hardware, userPresence, userVerified)
}

// SetOneFactorExternalIdentity sets the expected property values for one factor authentication performed by an external
// identity provider. Only the FederatedIdentity Authentication Method Reference is set: Authelia does not
// observe the authentication the user performed at the external provider and therefore cannot honestly assert any
// RFC8176 value on their behalf. Callers which are configured to trust the external providers asserted values are
// responsible for merging them into the AuthenticationMethodRefs after calling this. The session must already have been
// constructed for the authenticating user via NewUserSession.
func (s *UserSession) SetOneFactorExternalIdentity(now time.Time, keepMeLoggedIn bool) {
	s.setOneFactor(now, keepMeLoggedIn)

	s.AuthenticationMethodRefs.FederatedIdentity = true
}

func (s *UserSession) setOneFactor(now time.Time, keepMeLoggedIn bool) {
	s.KeepMeLoggedIn = keepMeLoggedIn

	s.SetOneFactorReauthenticate(now)
}

// SetOneFactorReauthenticate sets the relevant session values when a user reauthenticates with the first factor.
func (s *UserSession) SetOneFactorReauthenticate(now time.Time) {
	s.FirstFactorAuthnTimestamp = now.Unix()
	s.LastActivity = now.Unix()

	s.ClearPasswordReset()
}

// SetTwoFactorTOTP sets the relevant TOTP AMR's and sets the factor to 2FA.
func (s *UserSession) SetTwoFactorTOTP(now time.Time) {
	s.setTwoFactor(now)
	s.AuthenticationMethodRefs.TOTP = true
}

// SetTwoFactorDuo sets the relevant Duo AMR's and sets the factor to 2FA.
func (s *UserSession) SetTwoFactorDuo(now time.Time) {
	s.setTwoFactor(now)
	s.AuthenticationMethodRefs.Duo = true
}

// SetTwoFactorWebAuthn sets the relevant WebAuthn AMR's and sets the factor to 2FA.
func (s *UserSession) SetTwoFactorWebAuthn(now time.Time, hardware, userPresence, userVerified bool) {
	s.setTwoFactor(now)

	s.setWebAuthn(hardware, userPresence, userVerified)
}

// SetTwoFactorRecoveryCode sets the relevant recovery code AMR's and sets the factor to 2FA.
func (s *UserSession) SetTwoFactorRecoveryCode(now time.Time) {
	s.setTwoFactor(now)
	s.AuthenticationMethodRefs.RecoveryCode = true
}

// SetTwoFactorPassword sets the relevant session values when a user authenticates with a password as the second factor.
func (s *UserSession) SetTwoFactorPassword(now time.Time) {
	s.setTwoFactor(now)

	s.AuthenticationMethodRefs.KnowledgeBasedAuthentication = true
	s.AuthenticationMethodRefs.UsernameAndPassword = true
}

func (s *UserSession) setTwoFactor(now time.Time) {
	s.SecondFactorAuthnTimestamp = now.Unix()
	s.LastActivity = now.Unix()

	s.ClearPasswordReset()
}

// SetPasswordReset marks the session as permitted to reset the password of the given username until the expires time.
func (s *UserSession) SetPasswordReset(username string, expires time.Time) {
	s.PasswordResetUsername = &username
	s.PasswordResetExpires = expires
}

// GetPasswordReset returns the username the session is permitted to reset the password of, and true if the session is
// permitted to reset the password at the given time.
func (s *UserSession) GetPasswordReset(now time.Time) (username string, ok bool) {
	if s.PasswordResetUsername == nil || s.PasswordResetExpires.IsZero() || !now.Before(s.PasswordResetExpires) {
		return "", false
	}

	return *s.PasswordResetUsername, true
}

// ClearPasswordReset removes the password reset state from the session.
func (s *UserSession) ClearPasswordReset() {
	s.PasswordResetUsername = nil
	s.PasswordResetExpires = time.Time{}
}

func (s *UserSession) setWebAuthn(hardware, userPresence, userVerified bool) {
	s.AuthenticationMethodRefs.WebAuthn = true
	s.AuthenticationMethodRefs.WebAuthnUserPresence, s.AuthenticationMethodRefs.WebAuthnUserVerified = userPresence, userVerified

	if hardware {
		s.AuthenticationMethodRefs.WebAuthnHardware = true
	} else {
		s.AuthenticationMethodRefs.WebAuthnSoftware = true
	}

	s.WebAuthn = nil
}

// GetFirstFactorAuthn returns the time the first factor authentication occurred.
func (s *UserSession) GetFirstFactorAuthn() time.Time {
	return time.Unix(s.FirstFactorAuthnTimestamp, 0).UTC()
}

// GetSecondFactorAuthn returns the time the second factor authentication occurred.
func (s *UserSession) GetSecondFactorAuthn() time.Time {
	return time.Unix(s.SecondFactorAuthnTimestamp, 0).UTC()
}

// AuthenticatedTime returns the unix timestamp this session authenticated successfully at the given level.
func (s *UserSession) AuthenticatedTime(level authorization.Level) (authenticatedTime time.Time, err error) {
	switch level {
	case authorization.OneFactor:
		return s.GetFirstFactorAuthn(), nil
	case authorization.TwoFactor:
		return s.GetSecondFactorAuthn(), nil
	default:
		return time.Unix(0, 0).UTC(), errors.New("invalid authorization level")
	}
}

// LastAuthenticatedTime returns the most recent time either factor was authenticated.
func (s *UserSession) LastAuthenticatedTime() (authenticated time.Time) {
	if s.FirstFactorAuthnTimestamp > s.SecondFactorAuthnTimestamp {
		return s.GetFirstFactorAuthn()
	}

	return s.GetSecondFactorAuthn()
}
