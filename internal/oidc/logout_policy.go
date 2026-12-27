// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

// LogoutEvent is something which may end the sessions of a user.
type LogoutEvent int

const (
	// LogoutEventUser is when a user signs out their other sessions.
	LogoutEventUser LogoutEvent = iota

	// LogoutEventPasswordChange is when a user changes their password.
	LogoutEventPasswordChange

	// LogoutEventPasswordReset is when a user resets their password, which only proves access to their mailbox.
	LogoutEventPasswordReset

	// LogoutEventAdmin is when an administrator signs a user out.
	LogoutEventAdmin

	// LogoutEventAdminPasswordChange is when an administrator sets the password of a user.
	LogoutEventAdminPasswordChange

	// LogoutEventUserMissing is when a user is disabled in or missing from the authentication backend.
	LogoutEventUserMissing

	// LogoutEventUserDeleted is when a user is deleted by an administrator.
	LogoutEventUserDeleted
)

// LogoutFacts is what's known about a LogoutEvent. Each is only relevant to the events which mention it.
type LogoutFacts struct {
	// Everywhere is true when signing out everywhere was explicitly chosen.
	Everywhere bool

	// SecondFactor is true when the user has a second factor method, or it couldn't be determined if they do.
	SecondFactor bool

	// SecondFactorRequired is true when a user with a second factor method must use it to end their other sessions.
	SecondFactorRequired bool

	// MissingChecks is how many checks in a row the user has been missing for.
	MissingChecks int

	// MissingSuspect is true when the user being missing may be a problem with the authentication backend.
	MissingSuspect bool
}

// LogoutScope is what a LogoutEvent ends.
type LogoutScope struct {
	// Sessions is true when the sessions of the user end, along with their OpenID Connect sessions and the online
	// refresh tokens which were issued to them.
	Sessions bool

	// Tokens is true when every access token and refresh token of the user is revoked, including the refresh tokens
	// granted offline access which are otherwise retained. The consent the user chose to have remembered is also
	// revoked, so a client can't obtain them again without the user being asked.
	Tokens bool
}

// NewLogoutScope returns what the event ends. This is the only place which decides if the refresh tokens granted
// offline access are revoked when the sessions of a user end. They're designed to be used while the user is signed out,
// so they're only revoked when it was asked for, when the account may be compromised, or when the user no longer exists.
//
// The tokens of a user who was deleted are revoked by [storage.DeleteUserData] along with everything else stored for
// them. The end of a single session isn't included as it always retains them.
func NewLogoutScope(event LogoutEvent, facts LogoutFacts) (scope LogoutScope) {
	switch event {
	case LogoutEventUser, LogoutEventPasswordChange, LogoutEventAdmin, LogoutEventAdminPasswordChange:
		return LogoutScope{Sessions: true, Tokens: facts.Everywhere}
	case LogoutEventPasswordReset:
		return LogoutScope{Sessions: !facts.SecondFactor || !facts.SecondFactorRequired, Tokens: !facts.SecondFactor}
	case LogoutEventUserDeleted:
		return LogoutScope{Sessions: true}
	case LogoutEventUserMissing:
		return LogoutScope{Sessions: true, Tokens: facts.MissingChecks >= missingUserRevokeChecks && !facts.MissingSuspect}
	default:
		return LogoutScope{}
	}
}
