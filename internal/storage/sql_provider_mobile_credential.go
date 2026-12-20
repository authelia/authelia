// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/utils"
)

const mobileCredentialRetention = time.Hour * 24

func utcNullTime(t sql.NullTime) sql.NullTime {
	if t.Valid {
		t.Time = t.Time.UTC()
	}

	return t
}

// SaveMobileCredential saves a new Authelia app device to the storage provider.
func (p *SQLProvider) SaveMobileCredential(ctx context.Context, d model.MobileCredential) (err error) {
	if len(d.ServerPrivateKey) == 0 || d.ServerKeyID == "" {
		return fmt.Errorf("error inserting mobile credential for user '%s': the server private key is empty", d.Username)
	}

	if d.KeyAlgorithm == "" {
		return fmt.Errorf("error inserting mobile credential for user '%s': the key algorithm is empty", d.Username)
	}

	if d.ServerPrivateKey, err = utils.Encrypt(d.ServerPrivateKey, p.aad.Get(tableMobileCredentials, columnServerPrivateKey, d.DeviceID), p.keys.encryption); err != nil {
		return fmt.Errorf("error encrypting mobile credential server private key for user '%s': %w", d.Username, err)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertMobileCredential,
		d.CreatedAt.UTC(), utcNullTime(d.LastUsedAt), d.DeviceID, d.Username, d.BaseURL, d.Name, d.Model, d.Platform,
		d.DeviceKey, d.DeviceReauthenticationKey, d.DevicePresenceKey, d.DeviceTransportKey, d.ServerPrivateKey, d.ServerKeyID, d.KeyAlgorithm, d.AttestationFormat, d.AttestationIdentity, d.AttestationDetail,
		d.AttestationKeyID, d.PullIDCurrent, d.PullIDPrevious, d.NonceMode,
	); err != nil {
		return fmt.Errorf("error inserting mobile credential for user '%s': %w", d.Username, err)
	}

	return nil
}

// LoadMobileCredentialByDeviceID loads an Authelia app device by its public device id. This is the only load
// of a device which includes its decrypted server private key.
func (p *SQLProvider) LoadMobileCredentialByDeviceID(ctx context.Context, deviceID string) (device *model.MobileCredential, err error) {
	device = &model.MobileCredential{}

	if err = p.conn(ctx).QueryRowxContext(ctx, p.sqlSelectMobileCredentialByDeviceID, deviceID).StructScan(device); err != nil {
		return nil, fmt.Errorf("error selecting mobile credential: %w", err)
	}

	if device.ServerPrivateKey, err = utils.Decrypt(device.ServerPrivateKey, p.aad.Get(tableMobileCredentials, columnServerPrivateKey, device.DeviceID), p.keys.encryption); err != nil {
		return nil, fmt.Errorf("error decrypting mobile credential server private key: %w", err)
	}

	return device, nil
}

// LoadMobileCredentialByID loads an Authelia app device by its row id.
func (p *SQLProvider) LoadMobileCredentialByID(ctx context.Context, id int) (device *model.MobileCredential, err error) {
	device = &model.MobileCredential{}

	if err = p.conn(ctx).QueryRowxContext(ctx, p.sqlSelectMobileCredentialByID, id).StructScan(device); err != nil {
		return nil, fmt.Errorf("error selecting mobile credential with id '%d': %w", id, err)
	}

	return device, nil
}

// LoadMobileCredentialsByUsername loads all Authelia app devices for a user.
func (p *SQLProvider) LoadMobileCredentialsByUsername(ctx context.Context, username string) (devices []model.MobileCredential, err error) {
	if err = p.conn(ctx).SelectContext(ctx, &devices, p.sqlSelectMobileCredentialsByUsername, username); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting mobile credentials for user '%s': %w", username, err)
	}

	return devices, nil
}

// UpdateMobileCredentialPullIDs rotates the pull id hashes of a device if the current hash still equals expectedCurrent.
func (p *SQLProvider) UpdateMobileCredentialPullIDs(ctx context.Context, id int, expectedCurrent, current, previous []byte) (updated bool, err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateMobileCredentialPullIDs, current, previous, id, expectedCurrent); err != nil {
		return false, fmt.Errorf("error updating mobile credential pull ids for id '%d': %w", id, err)
	}

	var affected int64

	if affected, err = result.RowsAffected(); err != nil {
		return false, fmt.Errorf("error updating mobile credential pull ids for id '%d': %w", id, err)
	}

	return affected > 0, nil
}

// UpdateMobileCredentialName updates the display name of an Authelia app device owned by the user.
func (p *SQLProvider) UpdateMobileCredentialName(ctx context.Context, username string, id int, name string) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateMobileCredentialName, name, username, id); err != nil {
		return fmt.Errorf("error updating mobile credential name for id '%d': %w", id, err)
	}

	return nil
}

// UpdateMobileCredentialNonceMode updates the sign-in nonce mode of an Authelia app device owned by the user.
func (p *SQLProvider) UpdateMobileCredentialNonceMode(ctx context.Context, username string, id int, mode string) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateMobileCredentialNonceMode, mode, username, id); err != nil {
		return fmt.Errorf("error updating mobile credential nonce mode for id '%d': %w", id, err)
	}

	return nil
}

// UpdateMobileCredentialLastUsed updates the last used time of an Authelia app device.
func (p *SQLProvider) UpdateMobileCredentialLastUsed(ctx context.Context, id int, at time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateMobileCredentialLastUsed, at.UTC(), id); err != nil {
		return fmt.Errorf("error updating mobile credential last used for id '%d': %w", id, err)
	}

	return nil
}

// DeleteMobileCredential deletes an Authelia app device, its request nonces and clears pending challenge bindings to it.
func (p *SQLProvider) DeleteMobileCredential(ctx context.Context, deviceID string) (err error) {
	if _, ok := ctx.Value(ctxKeyTransaction).(SQLXTx); !ok {
		if ctx, err = p.BeginTX(ctx); err != nil {
			return fmt.Errorf("error beginning transaction to delete mobile credential: %w", err)
		}

		defer func() {
			if err != nil {
				_ = p.Rollback(ctx)

				return
			}

			if err = p.Commit(ctx); err != nil {
				err = fmt.Errorf("error committing transaction to delete mobile credential: %w", err)
			}
		}()
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteMobileCredentialRequestNoncesByDeviceID, deviceID); err != nil {
		return fmt.Errorf("error deleting mobile credential request nonces: %w", err)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlClearMobileCredentialChallengeBindings, deviceID); err != nil {
		return fmt.Errorf("error clearing mobile credential challenge bindings: %w", err)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteMobileCredential, deviceID); err != nil {
		return fmt.Errorf("error deleting mobile credential: %w", err)
	}

	return nil
}

// SaveMobileCredentialRegistration saves a new Authelia app registration to the storage provider.
func (p *SQLProvider) SaveMobileCredentialRegistration(ctx context.Context, r model.MobileCredentialRegistration) (err error) {
	if r, err = p.encryptMobileCredentialRegistrationKeys(r); err != nil {
		return fmt.Errorf("error encrypting mobile credential registration keys for user '%s': %w", r.Username, err)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertMobileCredentialRegistration,
		r.CreatedAt.UTC(), r.ExpiresAt.UTC(), r.Code, r.Username, r.PortalBinding, r.BaseURL, r.State,
		utcNullTime(r.BegunAt), utcNullTime(r.SessionExpiresAt), r.ConfirmationID, r.Challenge, r.CodeChallenge,
		r.DevicePlatform, r.DeviceModel, r.DeviceName, r.DeviceID, r.KeyAlgorithm, r.ServerPrivateKey, r.ServerKeyID, r.RegistrationPrivateKey, r.RegistrationKeyID,
	); err != nil {
		return fmt.Errorf("error inserting mobile credential registration for user '%s': %w", r.Username, err)
	}

	return nil
}

// LoadMobileCredentialRegistrationByCode loads an Authelia app registration by the hash of its code.
func (p *SQLProvider) LoadMobileCredentialRegistrationByCode(ctx context.Context, code []byte) (registration *model.MobileCredentialRegistration, err error) {
	return p.loadMobileCredentialRegistration(ctx, p.sqlSelectMobileCredentialRegistrationByCode, code)
}

// LoadMobileCredentialRegistrationByConfirmationID loads an Authelia app registration by the hash of its confirmation id.
func (p *SQLProvider) LoadMobileCredentialRegistrationByConfirmationID(ctx context.Context, id []byte) (registration *model.MobileCredentialRegistration, err error) {
	return p.loadMobileCredentialRegistration(ctx, p.sqlSelectMobileCredentialRegistrationByConfirmationID, id)
}

// LoadMobileCredentialRegistrationByPortalBinding loads the newest Authelia app registration for a portal binding.
func (p *SQLProvider) LoadMobileCredentialRegistrationByPortalBinding(ctx context.Context, binding []byte) (registration *model.MobileCredentialRegistration, err error) {
	return p.loadMobileCredentialRegistration(ctx, p.sqlSelectMobileCredentialRegistrationByPortalBinding, binding)
}

func (p *SQLProvider) loadMobileCredentialRegistration(ctx context.Context, query string, arg []byte) (registration *model.MobileCredentialRegistration, err error) {
	registration = &model.MobileCredentialRegistration{}

	if err = p.conn(ctx).QueryRowxContext(ctx, query, arg).StructScan(registration); err != nil {
		return nil, fmt.Errorf("error selecting mobile credential registration: %w", err)
	}

	if len(registration.ServerPrivateKey) != 0 {
		if registration.ServerPrivateKey, err = utils.Decrypt(registration.ServerPrivateKey, p.aadMobileCredentialRegistration(columnServerPrivateKey, registration.Code), p.keys.encryption); err != nil {
			return nil, fmt.Errorf("error decrypting mobile credential registration server private key: %w", err)
		}
	}

	if len(registration.RegistrationPrivateKey) != 0 {
		if registration.RegistrationPrivateKey, err = utils.Decrypt(registration.RegistrationPrivateKey, p.aadMobileCredentialRegistration(columnRegistrationPrivateKey, registration.Code), p.keys.encryption); err != nil {
			return nil, fmt.Errorf("error decrypting mobile credential registration private key: %w", err)
		}
	}

	return registration, nil
}

// encryptMobileCredentialRegistrationKeys returns the registration with the keys it holds in its state encrypted and
// every other key cleared. An issued registration holds only its registration key, a begun registration holds only
// the server key of the credential it will create, and a settled registration holds neither.
func (p *SQLProvider) encryptMobileCredentialRegistrationKeys(r model.MobileCredentialRegistration) (model.MobileCredentialRegistration, error) {
	var err error

	switch r.State {
	case model.MobileCredentialRegistrationStateIssued:
		if len(r.RegistrationPrivateKey) == 0 || !r.RegistrationKeyID.Valid || r.RegistrationKeyID.String == "" {
			return r, errors.New("the registration private key is empty")
		}

		if r.RegistrationPrivateKey, err = utils.Encrypt(r.RegistrationPrivateKey, p.aadMobileCredentialRegistration(columnRegistrationPrivateKey, r.Code), p.keys.encryption); err != nil {
			return r, err
		}

		r.KeyAlgorithm, r.ServerPrivateKey, r.ServerKeyID = sql.NullString{}, nil, sql.NullString{}
	case model.MobileCredentialRegistrationStateBegun:
		if len(r.ServerPrivateKey) == 0 || !r.ServerKeyID.Valid || r.ServerKeyID.String == "" || !r.KeyAlgorithm.Valid || r.KeyAlgorithm.String == "" {
			return r, errors.New("the server private key is empty")
		}

		if r.ServerPrivateKey, err = utils.Encrypt(r.ServerPrivateKey, p.aadMobileCredentialRegistration(columnServerPrivateKey, r.Code), p.keys.encryption); err != nil {
			return r, err
		}

		r.RegistrationPrivateKey, r.RegistrationKeyID = nil, sql.NullString{}
	default:
		r.ServerPrivateKey, r.ServerKeyID = nil, sql.NullString{}
		r.RegistrationPrivateKey, r.RegistrationKeyID = nil, sql.NullString{}
	}

	return r, nil
}

func (p *SQLProvider) aadMobileCredentialRegistration(column string, code []byte) []byte {
	return p.aad.Get(tableMobileCredentialRegistrations, column, hex.EncodeToString(code))
}

// UpdateMobileCredentialRegistration updates the mutable columns of an Authelia app registration by id only if it is still in the expected state.
func (p *SQLProvider) UpdateMobileCredentialRegistration(ctx context.Context, r model.MobileCredentialRegistration, expectedState string) (updated bool, err error) {
	var result sql.Result

	if r, err = p.encryptMobileCredentialRegistrationKeys(r); err != nil {
		return false, fmt.Errorf("error encrypting mobile credential registration keys with id '%d': %w", r.ID, err)
	}

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateMobileCredentialRegistration,
		r.ExpiresAt.UTC(), r.PortalBinding, r.State, utcNullTime(r.BegunAt), utcNullTime(r.SessionExpiresAt), r.ConfirmationID,
		r.Challenge, r.CodeChallenge, r.DevicePlatform, r.DeviceModel, r.DeviceName, r.DeviceID, r.KeyAlgorithm, r.ServerPrivateKey, r.ServerKeyID,
		r.RegistrationPrivateKey, r.RegistrationKeyID, r.ID, expectedState,
	); err != nil {
		return false, fmt.Errorf("error updating mobile credential registration with id '%d': %w", r.ID, err)
	}

	return rowsAffectedPositive(result, "mobile credential registration")
}

func rowsAffectedPositive(result sql.Result, what string) (ok bool, err error) {
	var affected int64

	if affected, err = result.RowsAffected(); err != nil {
		return false, fmt.Errorf("error updating %s: %w", what, err)
	}

	return affected > 0, nil
}

// CancelMobileCredentialRegistrations cancels all non-terminal Authelia app registrations for a portal binding.
func (p *SQLProvider) CancelMobileCredentialRegistrations(ctx context.Context, binding []byte) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlCancelMobileCredentialRegistrations, binding); err != nil {
		return fmt.Errorf("error cancelling mobile credential registrations: %w", err)
	}

	return nil
}

// SaveMobileCredentialChallenge saves a new Authelia app challenge to the storage provider.
func (p *SQLProvider) SaveMobileCredentialChallenge(ctx context.Context, c model.MobileCredentialChallenge) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertMobileCredentialChallenge,
		c.CreatedAt.UTC(), c.ExpiresAt.UTC(), c.ConfirmationID, c.Username, c.PortalBinding, c.Challenge, c.Number, c.NonceLength, c.NonceMode, c.Pictures, c.State,
		c.BoundDeviceID, c.BoundCodeChallenge, c.BoundJTI, c.BoundApprovalCheckMinimum, utcNullTime(c.DecidedAt), c.DecidedDeviceID, c.DecidedApprovalCheck, c.PortalURL, c.RequestedURL,
		c.RemoteIP, c.UserAgent, utcNullTime(c.ConsumedAt),
	); err != nil {
		return fmt.Errorf("error inserting mobile credential challenge for user '%s': %w", c.Username, err)
	}

	return nil
}

// LoadMobileCredentialChallengeByConfirmationID loads an Authelia app challenge by its confirmation id.
func (p *SQLProvider) LoadMobileCredentialChallengeByConfirmationID(ctx context.Context, id string) (challenge *model.MobileCredentialChallenge, err error) {
	challenge = &model.MobileCredentialChallenge{}

	if err = p.conn(ctx).QueryRowxContext(ctx, p.sqlSelectMobileCredentialChallengeByConfirmationID, id).StructScan(challenge); err != nil {
		return nil, fmt.Errorf("error selecting mobile credential challenge: %w", err)
	}

	return challenge, nil
}

// LoadMobileCredentialChallengeByPortalBinding loads the newest Authelia app challenge for a portal binding.
func (p *SQLProvider) LoadMobileCredentialChallengeByPortalBinding(ctx context.Context, binding []byte) (challenge *model.MobileCredentialChallenge, err error) {
	challenge = &model.MobileCredentialChallenge{}

	if err = p.conn(ctx).QueryRowxContext(ctx, p.sqlSelectMobileCredentialChallengeByPortalBinding, binding).StructScan(challenge); err != nil {
		return nil, fmt.Errorf("error selecting mobile credential challenge: %w", err)
	}

	return challenge, nil
}

// LoadMobileCredentialChallengePending loads the oldest pending unexpired Authelia app challenge for a user.
func (p *SQLProvider) LoadMobileCredentialChallengePending(ctx context.Context, username string, now time.Time) (challenge *model.MobileCredentialChallenge, err error) {
	challenge = &model.MobileCredentialChallenge{}

	if err = p.conn(ctx).QueryRowxContext(ctx, p.sqlSelectMobileCredentialChallengePending, username, now.UTC()).StructScan(challenge); err != nil {
		return nil, fmt.Errorf("error selecting pending mobile credential challenge for user '%s': %w", username, err)
	}

	return challenge, nil
}

// UpdateMobileCredentialChallenge updates the mutable columns of an Authelia app challenge by id only if it is still in the expected state.
func (p *SQLProvider) UpdateMobileCredentialChallenge(ctx context.Context, c model.MobileCredentialChallenge, expectedState string) (updated bool, err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateMobileCredentialChallenge,
		c.ExpiresAt.UTC(), c.PortalBinding, c.State, c.BoundDeviceID, c.BoundCodeChallenge, c.BoundJTI, c.BoundApprovalCheckMinimum, utcNullTime(c.DecidedAt),
		c.DecidedDeviceID, c.DecidedApprovalCheck, c.PortalURL, c.RequestedURL, c.RemoteIP, c.UserAgent, utcNullTime(c.ConsumedAt), c.ID, expectedState,
	); err != nil {
		return false, fmt.Errorf("error updating mobile credential challenge with id '%d': %w", c.ID, err)
	}

	return rowsAffectedPositive(result, "mobile credential challenge")
}

// UpdateMobileCredentialChallengeDecision settles a pending Authelia app challenge with the state, decision time,
// deciding device and approval check of the given challenge only if its binding still equals the binding of the given challenge.
func (p *SQLProvider) UpdateMobileCredentialChallengeDecision(ctx context.Context, c model.MobileCredentialChallenge) (updated bool, err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateMobileCredentialChallengeDecision,
		c.State, utcNullTime(c.DecidedAt), c.DecidedDeviceID, c.DecidedApprovalCheck, c.ID, c.BoundDeviceID.String, c.BoundCodeChallenge.String, c.BoundJTI.String,
	); err != nil {
		return false, fmt.Errorf("error updating mobile credential challenge decision with id '%d': %w", c.ID, err)
	}

	return rowsAffectedPositive(result, "mobile credential challenge")
}

// ConsumeMobileCredentialChallenge marks an approved Authelia app challenge as consumed at the given time, returning
// false if it was not approved, was already consumed, or its expiration is before expiresNotBefore.
func (p *SQLProvider) ConsumeMobileCredentialChallenge(ctx context.Context, id int, at, expiresNotBefore time.Time) (consumed bool, err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlConsumeMobileCredentialChallenge, at.UTC(), id, expiresNotBefore.UTC()); err != nil {
		return false, fmt.Errorf("error consuming mobile credential challenge with id '%d': %w", id, err)
	}

	return rowsAffectedPositive(result, "mobile credential challenge")
}

// VoidMobileCredentialChallengesByPortalBinding voids all pending Authelia app challenges for a portal binding.
func (p *SQLProvider) VoidMobileCredentialChallengesByPortalBinding(ctx context.Context, binding []byte) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlVoidMobileCredentialChallengesByPortalBinding, binding); err != nil {
		return fmt.Errorf("error voiding mobile credential challenges: %w", err)
	}

	return nil
}

// SaveMobileCredentialRequestNonce records a request nonce, returning false if it was already present.
func (p *SQLProvider) SaveMobileCredentialRequestNonce(ctx context.Context, deviceID, nonce string, expires time.Time) (inserted bool, err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertMobileCredentialRequestNonce, deviceID, nonce, expires.UTC()); err != nil {
		return false, fmt.Errorf("error inserting mobile credential request nonce: %w", err)
	}

	var affected int64

	if affected, err = result.RowsAffected(); err != nil {
		return false, fmt.Errorf("error inserting mobile credential request nonce: %w", err)
	}

	return affected > 0, nil
}

// PruneMobileCredential deletes expired request nonces and registrations and challenges which expired over a day ago.
func (p *SQLProvider) PruneMobileCredential(ctx context.Context, now time.Time) (err error) {
	now = now.UTC()
	cutoff := now.Add(-mobileCredentialRetention)

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteMobileCredentialRequestNoncesExpired, now); err != nil {
		return fmt.Errorf("error pruning mobile credential request nonces: %w", err)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlClearMobileCredentialRegistrationServerPrivateKeys, now, now); err != nil {
		return fmt.Errorf("error clearing expired mobile credential registration server private keys: %w", err)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlClearMobileCredentialRegistrationRegistrationPrivateKeys, now); err != nil {
		return fmt.Errorf("error clearing expired mobile credential registration private keys: %w", err)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteMobileCredentialRegistrationsStale, cutoff, cutoff); err != nil {
		return fmt.Errorf("error pruning mobile credential registrations: %w", err)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteMobileCredentialChallengesStale, cutoff); err != nil {
		return fmt.Errorf("error pruning mobile credential challenges: %w", err)
	}

	return nil
}
