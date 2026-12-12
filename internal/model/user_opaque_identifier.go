// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// NewUserOpaqueIdentifier either creates a new UserOpaqueIdentifier or returns an error.
func NewUserOpaqueIdentifier(service, sectorID, username string) (id *UserOpaqueIdentifier, err error) {
	var opaqueID uuid.UUID

	if opaqueID, err = uuid.NewRandom(); err != nil {
		return nil, fmt.Errorf("unable to generate uuid: %w", err)
	}

	return &UserOpaqueIdentifier{
		Service:    service,
		SectorID:   sectorID,
		Username:   username,
		Identifier: opaqueID,
	}, nil
}

// UserOpaqueIdentifier represents an opaque identifier for a user. Commonly used with OAuth 2.0 and OpenID Connect.
type UserOpaqueIdentifier struct {
	ID       int    `db:"id" yaml:"-" toml:"-" json:"-"`
	Service  string `db:"service" yaml:"service" toml:"service" json:"service" jsonschema:"title=Service" jsonschema_description:"The service name this UUID is used with."`
	SectorID string `db:"sector_id" yaml:"sector_id" toml:"sector_id" json:"sector_id" jsonschema:"title=Sector Identifier" jsonschema_description:"Sector Identifier this UUID is used with."`
	Username string `db:"username" yaml:"username" toml:"username" json:"username" jsonschema:"title=Username" jsonschema_description:"The username of the user this UUID is for."`

	Identifier uuid.UUID `db:"identifier" yaml:"identifier" toml:"identifier" json:"identifier" jsonschema:"title=Identifier" jsonschema_description:"The random UUID for this opaque identifier."`
}

// UserOpaqueIdentifiersExport represents a UserOpaqueIdentifier export file.
type UserOpaqueIdentifiersExport struct {
	Identifiers []UserOpaqueIdentifier `yaml:"identifiers" toml:"identifiers" json:"identifiers" jsonschema:"title=Identifiers" jsonschema_description:"The list of opaque identifiers."`
}

// OAuth2SessionID is the mapping of an Authelia session's public identifier to the 'sid' claim issued to a sector.
type OAuth2SessionID struct {
	ID        int       `db:"id"`
	Issuer    string    `db:"issuer"`
	SectorID  string    `db:"sector_id"`
	PublicID  string    `db:"public_id"`
	SessionID uuid.UUID `db:"sid"`
	CreatedAt time.Time `db:"created_at"`
}

// OAuth2SessionEnded is an ended OpenID Connect session and the identifiers of the clients which participated in it.
type OAuth2SessionEnded struct {
	SessionID string
	ClientIDs []string
}

// OAuth2SessionLogout is a validated OpenID Connect RP-Initiated Logout 1.0 request awaiting the confirmation of the
// End-User. It is identified by the flow id rather than kept in the session, as the request is made cross-site and the
// session cookie isn't available when the session cookie has the SameSite attribute set to Strict, or for a POST.
type OAuth2SessionLogout struct {
	ID          int       `db:"id"`
	FlowID      uuid.UUID `db:"flow_id"`
	ClientID    string    `db:"client_id"`
	Subject     string    `db:"subject"`
	SessionID   string    `db:"sid"`
	RedirectURI string    `db:"redirect_uri"`
	State       string    `db:"state"`
	CreatedAt   time.Time `db:"created_at"`
	ExpiresAt   time.Time `db:"expires_at"`
}

const (
	// OAuth2SessionLogoutTaskKindRevoke is the kind of OAuth2SessionLogoutTask which records that an OpenID Connect session has ended.
	// While it exists the online refresh tokens of the session can't be used and its authorization codes and device
	// codes can't be exchanged, and the online refresh tokens of the session are revoked when it's processed.
	OAuth2SessionLogoutTaskKindRevoke = "revoke"

	// OAuth2SessionLogoutTaskKindBackChannel is the kind of OAuth2SessionLogoutTask which delivers an OpenID Connect
	// Back-Channel Logout 1.0 Logout Token to a client which participated in an OpenID Connect session which has ended.
	OAuth2SessionLogoutTaskKindBackChannel = "backchannel"
)

// OAuth2SessionLogoutTask is the follow up work required after an OpenID Connect session has ended, which is retried until it
// succeeds or it expires.
type OAuth2SessionLogoutTask struct {
	ID            int       `db:"id"`
	Kind          string    `db:"kind"`
	SessionID     string    `db:"sid"`
	ClientID      string    `db:"client_id"`
	Subject       string    `db:"subject"`
	IssuerURL     string    `db:"issuer_url"`
	Attempts      int       `db:"attempts"`
	NextAttemptAt time.Time `db:"next_attempt_at"`
	CreatedAt     time.Time `db:"created_at"`
	ExpiresAt     time.Time `db:"expires_at"`
}

// OAuth2SessionLogoutTaskSchedule is the schedule of the logout tasks created when an OpenID Connect session ends.
type OAuth2SessionLogoutTaskSchedule struct {
	CreatedAt     time.Time
	NextAttemptAt time.Time
	ExpiresAt     time.Time

	// BackChannel is the schedule of the tasks delivering a Logout Token to each client participating in the session,
	// or nil when no Logout Tokens are delivered.
	BackChannel *OAuth2SessionLogoutTaskScheduleBackChannel
}

// OAuth2SessionLogoutTaskScheduleBackChannel is the schedule of the tasks of the kind
// OAuth2SessionLogoutTaskKindBackChannel created when an OpenID Connect session ends.
type OAuth2SessionLogoutTaskScheduleBackChannel struct {
	IssuerURL     string
	NextAttemptAt time.Time
	ExpiresAt     time.Time
}

// RevokeTask returns a new OAuth2SessionLogoutTask of the kind OAuth2SessionLogoutTaskKindRevoke for the session
// identifier using this schedule.
func (s OAuth2SessionLogoutTaskSchedule) RevokeTask(sid string) OAuth2SessionLogoutTask {
	return OAuth2SessionLogoutTask{
		Kind:          OAuth2SessionLogoutTaskKindRevoke,
		SessionID:     sid,
		NextAttemptAt: s.NextAttemptAt,
		CreatedAt:     s.CreatedAt,
		ExpiresAt:     s.ExpiresAt,
	}
}

// BackChannelTask returns a new OAuth2SessionLogoutTask of the kind OAuth2SessionLogoutTaskKindBackChannel for the
// session identifier, client, and subject identifier using the back-channel schedule of this schedule.
func (s OAuth2SessionLogoutTaskSchedule) BackChannelTask(sid, clientID, subject string) OAuth2SessionLogoutTask {
	return OAuth2SessionLogoutTask{
		Kind:          OAuth2SessionLogoutTaskKindBackChannel,
		SessionID:     sid,
		ClientID:      clientID,
		Subject:       subject,
		IssuerURL:     s.BackChannel.IssuerURL,
		NextAttemptAt: s.BackChannel.NextAttemptAt,
		CreatedAt:     s.CreatedAt,
		ExpiresAt:     s.BackChannel.ExpiresAt,
	}
}
