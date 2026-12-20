// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"database/sql"
	"time"
)

const (
	// MobileCredentialRegistrationStateIssued is the state of a registration code that has been issued.
	MobileCredentialRegistrationStateIssued = "issued"

	// MobileCredentialRegistrationStateBegun is the state of a registration which the device has begun.
	MobileCredentialRegistrationStateBegun = "begun"

	// MobileCredentialRegistrationStateCompleted is the state of a registration which completed successfully.
	MobileCredentialRegistrationStateCompleted = "completed"

	// MobileCredentialRegistrationStateVoided is the state of a registration which failed and was voided.
	MobileCredentialRegistrationStateVoided = "voided"

	// MobileCredentialRegistrationStateExpired is the state of a registration which expired.
	MobileCredentialRegistrationStateExpired = "expired"

	// MobileCredentialRegistrationStateCancelled is the state of a registration which was cancelled.
	MobileCredentialRegistrationStateCancelled = "cancelled"
)

const (
	// MobileCredentialChallengeStatePending is the state of a challenge awaiting a decision.
	MobileCredentialChallengeStatePending = "pending"

	// MobileCredentialChallengeStateApproved is the state of an approved challenge.
	MobileCredentialChallengeStateApproved = "approved"

	// MobileCredentialChallengeStateDenied is the state of a denied challenge.
	MobileCredentialChallengeStateDenied = "denied"

	// MobileCredentialChallengeStateVoided is the state of a voided challenge.
	MobileCredentialChallengeStateVoided = "voided"

	// MobileCredentialChallengeStateExpired is the state of an expired challenge.
	MobileCredentialChallengeStateExpired = "expired"
)

// MobileCredential represents a registered Authelia app device.
type MobileCredential struct {
	ID                        int            `db:"id"`
	CreatedAt                 time.Time      `db:"created_at"`
	LastUsedAt                sql.NullTime   `db:"last_used_at"`
	DeviceID                  string         `db:"device_id"`
	Username                  string         `db:"username"`
	BaseURL                   string         `db:"base_url"`
	Name                      string         `db:"name"`
	Model                     string         `db:"model"`
	Platform                  string         `db:"platform"`
	DeviceKey                 []byte         `db:"device_key"`
	DeviceReauthenticationKey []byte         `db:"device_reauthentication_key"`
	DevicePresenceKey         []byte         `db:"device_presence_key"`
	DeviceTransportKey        []byte         `db:"device_transport_key"`
	ServerPrivateKey          []byte         `db:"server_private_key"`
	ServerKeyID               string         `db:"server_key_id"`
	KeyAlgorithm              string         `db:"key_algorithm"`
	AttestationFormat         string         `db:"attestation_format"`
	AttestationIdentity       sql.NullString `db:"attestation_identity"`
	AttestationDetail         sql.NullString `db:"attestation_detail"`
	AttestationKeyID          []byte         `db:"attestation_key_id"`
	PullIDCurrent             []byte         `db:"pull_id_current"`
	PullIDPrevious            []byte         `db:"pull_id_previous"`
	NonceMode                 string         `db:"nonce_mode"`
}

// ApprovalKey returns the stored approval key of the given approval check level, or nil if the device has none.
func (d MobileCredential) ApprovalKey(level string) []byte {
	switch level {
	case "biometrics":
		return d.DeviceKey
	case "reauthentication":
		return d.DeviceReauthenticationKey
	case "none":
		return d.DevicePresenceKey
	default:
		return nil
	}
}

// ApprovalChecks returns the approval check levels the device holds a key for, weakest first.
func (d MobileCredential) ApprovalChecks() (levels []string) {
	for _, level := range []string{"none", "reauthentication", "biometrics"} {
		if len(d.ApprovalKey(level)) != 0 {
			levels = append(levels, level)
		}
	}

	return levels
}

// ToData converts the device into the data exposed to the portal.
func (d MobileCredential) ToData() MobileCredentialData {
	data := MobileCredentialData{
		ID:                d.ID,
		CreatedAt:         d.CreatedAt,
		Name:              d.Name,
		Model:             d.Model,
		Platform:          d.Platform,
		AttestationFormat: d.AttestationFormat,
		NonceMode:         d.NonceMode,
	}

	if d.LastUsedAt.Valid {
		t := d.LastUsedAt.Time

		data.LastUsedAt = &t
	}

	if d.AttestationIdentity.Valid {
		data.AttestationIdentity = d.AttestationIdentity.String
	}

	if d.AttestationDetail.Valid {
		data.AttestationDetail = d.AttestationDetail.String
	}

	return data
}

// MobileCredentialData is the portal representation of an MobileCredential.
type MobileCredentialData struct {
	ID                  int        `json:"id"`
	CreatedAt           time.Time  `json:"created_at"`
	LastUsedAt          *time.Time `json:"last_used_at,omitempty"`
	Name                string     `json:"name"`
	Model               string     `json:"model"`
	Platform            string     `json:"platform"`
	AttestationFormat   string     `json:"attestation_format"`
	AttestationIdentity string     `json:"attestation_identity,omitempty"`
	AttestationDetail   string     `json:"attestation_detail,omitempty"`
	NonceMode           string     `json:"nonce_mode"`
}

// MobileCredentialRegistration represents an Authelia app registration code and its session.
type MobileCredentialRegistration struct {
	ID               int            `db:"id"`
	CreatedAt        time.Time      `db:"created_at"`
	ExpiresAt        time.Time      `db:"expires_at"`
	Code             []byte         `db:"code"`
	Username         string         `db:"username"`
	PortalBinding    []byte         `db:"portal_binding"`
	BaseURL          string         `db:"base_url"`
	State            string         `db:"state"`
	BegunAt          sql.NullTime   `db:"begun_at"`
	SessionExpiresAt sql.NullTime   `db:"session_expires_at"`
	ConfirmationID   []byte         `db:"confirmation_id"`
	Challenge        sql.NullString `db:"challenge"`
	CodeChallenge    sql.NullString `db:"code_challenge"`
	DevicePlatform   sql.NullString `db:"device_platform"`
	DeviceModel      sql.NullString `db:"device_model"`
	DeviceName       sql.NullString `db:"device_name"`
	DeviceID         sql.NullString `db:"device_id"`
	KeyAlgorithm     sql.NullString `db:"key_algorithm"`
	ServerPrivateKey []byte         `db:"server_private_key"`
	ServerKeyID      sql.NullString `db:"server_key_id"`

	RegistrationPrivateKey []byte         `db:"registration_private_key"`
	RegistrationKeyID      sql.NullString `db:"registration_key_id"`
}

// MobileCredentialChallenge represents an Authelia app second factor challenge.
type MobileCredentialChallenge struct {
	ID                        int            `db:"id"`
	CreatedAt                 time.Time      `db:"created_at"`
	ExpiresAt                 time.Time      `db:"expires_at"`
	ConfirmationID            string         `db:"confirmation_id"`
	Username                  string         `db:"username"`
	PortalBinding             []byte         `db:"portal_binding"`
	Challenge                 string         `db:"challenge"`
	Number                    string         `db:"number"`
	NonceLength               int            `db:"nonce_length"`
	NonceMode                 string         `db:"nonce_mode"`
	Pictures                  sql.NullString `db:"pictures"`
	State                     string         `db:"state"`
	BoundDeviceID             sql.NullString `db:"bound_device_id"`
	BoundCodeChallenge        sql.NullString `db:"bound_code_challenge"`
	BoundJTI                  sql.NullString `db:"bound_jti"`
	BoundApprovalCheckMinimum sql.NullString `db:"bound_approval_check_minimum"`
	DecidedAt                 sql.NullTime   `db:"decided_at"`
	DecidedDeviceID           sql.NullString `db:"decided_device_id"`
	DecidedApprovalCheck      sql.NullString `db:"decided_approval_check"`
	PortalURL                 sql.NullString `db:"portal_url"`
	RequestedURL              sql.NullString `db:"requested_url"`
	RemoteIP                  sql.NullString `db:"remote_ip"`
	UserAgent                 sql.NullString `db:"user_agent"`
	ConsumedAt                sql.NullTime   `db:"consumed_at"`
}
