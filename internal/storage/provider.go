// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	"authelia.com/provider/oauth2/storage"

	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
)

// Provider is an interface providing storage capabilities for persisting any kind of data related to Authelia.
type Provider interface {
	model.StartupCheck

	storage.Transactional

	// Close the underlying storage provider.
	Close() (err error)

	/*
		Implementation for Basic User Metadata
	*/

	// CreateNewUserMetadata adds a new user's metadata record to the storage provider along with the user's creation date,
	// replacing any existing record for the user so the last sign in and last password change dates are cleared.
	CreateNewUserMetadata(ctx context.Context, username string) (err error)

	// LoadUserMetadataByUsername load the user metadata for a specific user.
	LoadUserMetadataByUsername(ctx context.Context, username string) (userMetadata model.UserInfo, err error)

	// UpdateUserSignInDateByUsername saves the provided time as the last time a user logged in successfully, creating
	// the user metadata record if it does not exist.
	UpdateUserSignInDateByUsername(ctx context.Context, username string, signedInAt time.Time) (err error)

	// LoadUserDetailsDigest loads the digest of the details of a specific user and the time the details last changed,
	// returning nil if neither has been saved.
	LoadUserDetailsDigest(ctx context.Context, username string) (digest *model.UserDetailsDigest, err error)

	// SaveUserDetailsDigest saves the digest of the details of a specific user and the time the details last changed,
	// creating the user metadata record if it does not exist.
	SaveUserDetailsDigest(ctx context.Context, username string, digest model.UserDetailsDigest) (err error)

	// DeleteUserByUsername deletes a specific user from the storage provider.
	DeleteUserByUsername(ctx context.Context, username string) (err error)

	// DeleteUserPreferencesByUsername deletes the preferences of a specific user from the storage provider.
	DeleteUserPreferencesByUsername(ctx context.Context, username string) (err error)

	// UpdatePasswordChangedDateByUsername saves the provided time as the last time a user changed their password,
	// creating the user metadata record if it does not exist.
	UpdatePasswordChangedDateByUsername(ctx context.Context, username string, changedAt time.Time) (err error)

	/*
		Implementation for Basic User Information.
	*/

	// SavePreferred2FAMethod save the preferred method for 2FA for a username to the storage provider.
	SavePreferred2FAMethod(ctx context.Context, username string, method string) (err error)

	// LoadPreferred2FAMethod load the preferred method for 2FA for a username from the storage provider.
	LoadPreferred2FAMethod(ctx context.Context, username string) (method string, err error)

	// LoadUserInfo loads the model.UserInfo from the storage provider for a specific user.
	LoadUserInfo(ctx context.Context, username string) (info model.UserInfo, err error)

	// LoadAllUserInfoAndMetadata loads the model.UserInfo from the storage provider for all users.
	LoadAllUserInfoAndMetadata(ctx context.Context) (info []model.UserInfo, err error)

	// LoadUserInfoAndMetadataByUsername loads the model.UserInfo from the storage provider for a specific user including
	// the metadata dates, returning [sql.ErrNoRows] when the user has no stored data.
	LoadUserInfoAndMetadataByUsername(ctx context.Context, username string) (info model.UserInfo, err error)

	/*
		Implementation for User Opaque Identifiers.
	*/

	// SaveUserOpaqueIdentifier saves a new opaque user identifier to the storage provider.
	SaveUserOpaqueIdentifier(ctx context.Context, subject model.UserOpaqueIdentifier) (err error)

	// LoadUserOpaqueIdentifier selects an opaque user identifier from the storage provider.
	LoadUserOpaqueIdentifier(ctx context.Context, identifier uuid.UUID) (subject *model.UserOpaqueIdentifier, err error)

	// LoadUserOpaqueIdentifiers selects an opaque user identifiers from the storage provider.
	LoadUserOpaqueIdentifiers(ctx context.Context) (identifiers []model.UserOpaqueIdentifier, err error)

	// LoadUserOpaqueIdentifierBySignature selects an opaque user identifier from the storage provider given a service
	// name, sector id, and username.
	LoadUserOpaqueIdentifierBySignature(ctx context.Context, service, sectorID, username string) (subject *model.UserOpaqueIdentifier, err error)

	/*
		Implementation for OpenID Connect 1.0 Relying Party Account Links.
	*/

	// SaveExternalIdentityLink saves an OpenID Connect 1.0 account link to the storage provider.
	SaveExternalIdentityLink(ctx context.Context, link model.ExternalIdentityLink) (err error)

	// LoadExternalIdentityLinkBySubject loads an external identity link by the provider type, issuer, and subject.
	LoadExternalIdentityLinkBySubject(ctx context.Context, providerType, issuer, subject string) (link *model.ExternalIdentityLink, err error)

	// LoadExternalIdentityLinksByUsername loads all external identity links for a user, including any link whose signature
	// is not valid, which is reported by the SignatureValid value of the link.
	LoadExternalIdentityLinksByUsername(ctx context.Context, username string) (links []model.ExternalIdentityLink, err error)

	// LoadExternalIdentityLinkByID loads an OpenID Connect 1.0 account link by its id.
	LoadExternalIdentityLinkByID(ctx context.Context, id int) (link *model.ExternalIdentityLink, err error)

	// UpdateExternalIdentityLinkSignIn updates the last used timestamp of an OpenID Connect 1.0 account link.
	UpdateExternalIdentityLinkSignIn(ctx context.Context, id int, lastUsedAt time.Time) (err error)

	// DeleteExternalIdentityLink deletes an OpenID Connect 1.0 account link owned by the given user.
	DeleteExternalIdentityLink(ctx context.Context, username string, id int) (err error)

	/*
		Implementation for User TOTP Configurations.
	*/

	// SaveTOTPConfiguration save a TOTP configuration of a given user in the storage provider.
	SaveTOTPConfiguration(ctx context.Context, config model.TOTPConfiguration) (err error)

	// UpdateTOTPConfigurationSignIn updates a registered TOTP configuration in the storage provider with the relevant
	// sign in information.
	UpdateTOTPConfigurationSignIn(ctx context.Context, id int, lastUsedAt sql.NullTime) (err error)

	// DeleteTOTPConfiguration delete a TOTP configuration from the storage provider given a username.
	DeleteTOTPConfiguration(ctx context.Context, username string) (err error)

	// LoadTOTPConfiguration load a TOTP configuration given a username from the storage provider.
	LoadTOTPConfiguration(ctx context.Context, username string) (config *model.TOTPConfiguration, err error)

	// LoadTOTPConfigurations load a set of TOTP configurations from the storage provider.
	LoadTOTPConfigurations(ctx context.Context, limit, page int) (configs []model.TOTPConfiguration, err error)

	/*
		Implementation for User TOTP History.
	*/

	// SaveTOTPHistory saves a TOTP history item in the storage provider.
	SaveTOTPHistory(ctx context.Context, username string, step uint64) (err error)

	// ExistsTOTPHistory checks if a TOTP history item exists in the storage provider.
	ExistsTOTPHistory(ctx context.Context, username string, step uint64) (exists bool, err error)

	/*
		Implementation for User WebAuthn Information.
	*/

	// SaveWebAuthnUser saves a registered WebAuthn user to the storage provider.
	SaveWebAuthnUser(ctx context.Context, user model.WebAuthnUser) (err error)

	// LoadWebAuthnUser loads a registered WebAuthn user from the storage provider.
	LoadWebAuthnUser(ctx context.Context, rpid, username string) (user *model.WebAuthnUser, err error)

	// LoadWebAuthnUserByUserID loads a registered WebAuthn user from the storage provider.
	LoadWebAuthnUserByUserID(ctx context.Context, rpid, userID string) (user *model.WebAuthnUser, err error)

	// DeleteWebAuthnUsersByUsername deletes the WebAuthn user handles of a specific user for every relying party from
	// the storage provider.
	DeleteWebAuthnUsersByUsername(ctx context.Context, username string) (err error)

	/*
		Implementation for User WebAuthn Device Registrations.
	*/

	// SaveWebAuthnCredential saves a registered WebAuthn credential to the storage provider.
	SaveWebAuthnCredential(ctx context.Context, credential model.WebAuthnCredential) (err error)

	// UpdateWebAuthnCredentialDescription updates a registered WebAuthn credential in the storage provider changing the
	// description.
	UpdateWebAuthnCredentialDescription(ctx context.Context, username string, credentialID int, description string) (err error)

	// UpdateWebAuthnCredentialSignIn updates a registered WebAuthn credential in the storage provider changing the
	// information that should be changed in the event of a successful sign in.
	UpdateWebAuthnCredentialSignIn(ctx context.Context, credential model.WebAuthnCredential) (err error)

	// DeleteWebAuthnCredential deletes a registered WebAuthn credential from the storage provider.
	DeleteWebAuthnCredential(ctx context.Context, kid string) (err error)

	// DeleteWebAuthnCredentialByUsername deletes registered WebAuthn credential from the storage provider by username
	// or username and description.
	DeleteWebAuthnCredentialByUsername(ctx context.Context, username, description string) (err error)

	// LoadWebAuthnCredentials loads WebAuthn credential registrations from the storage provider.
	LoadWebAuthnCredentials(ctx context.Context, limit, page int) (credentials []model.WebAuthnCredential, err error)

	// LoadWebAuthnCredentialsByUsername loads all WebAuthn credential registrations from the storage provider for a
	// given username.
	LoadWebAuthnCredentialsByUsername(ctx context.Context, rpid, username string) (credential []model.WebAuthnCredential, err error)

	// LoadWebAuthnPasskeyCredentialsByUsername loads passkey WebAuthn credential registrations from the storage provider
	// for a given username.
	LoadWebAuthnPasskeyCredentialsByUsername(ctx context.Context, rpid, username string) (credentials []model.WebAuthnCredential, err error)

	// LoadWebAuthnCredentialByID loads a WebAuthn credential registration from the storage provider for a given id.
	LoadWebAuthnCredentialByID(ctx context.Context, id int) (credential *model.WebAuthnCredential, err error)

	// SaveMobileCredentialRegistration saves an Authelia app registration to the storage provider.
	SaveMobileCredentialRegistration(ctx context.Context, r model.MobileCredentialRegistration) (err error)

	// LoadMobileCredentialRegistrationByCode loads an Authelia app registration by the hash of its code.
	LoadMobileCredentialRegistrationByCode(ctx context.Context, code []byte) (registration *model.MobileCredentialRegistration, err error)

	// LoadMobileCredentialRegistrationByConfirmationID loads an Authelia app registration by the hash of its confirmation id.
	LoadMobileCredentialRegistrationByConfirmationID(ctx context.Context, id []byte) (registration *model.MobileCredentialRegistration, err error)

	// LoadMobileCredentialRegistrationByPortalBinding loads the newest Authelia app registration for a portal binding.
	LoadMobileCredentialRegistrationByPortalBinding(ctx context.Context, binding []byte) (registration *model.MobileCredentialRegistration, err error)

	// UpdateMobileCredentialRegistration updates the mutable columns of an Authelia app registration by id only if it is still in the expected state.
	UpdateMobileCredentialRegistration(ctx context.Context, registration model.MobileCredentialRegistration, expectedState string) (updated bool, err error)

	// CancelMobileCredentialRegistrations cancels all non-terminal Authelia app registrations for a portal binding.
	CancelMobileCredentialRegistrations(ctx context.Context, binding []byte) (err error)

	// SaveMobileCredential saves an Authelia app device to the storage provider.
	SaveMobileCredential(ctx context.Context, d model.MobileCredential) (err error)

	// LoadMobileCredentialByDeviceID loads an Authelia app device by its public device id.
	LoadMobileCredentialByDeviceID(ctx context.Context, deviceID string) (device *model.MobileCredential, err error)

	// LoadMobileCredentialByID loads an Authelia app device by its row id.
	LoadMobileCredentialByID(ctx context.Context, id int) (device *model.MobileCredential, err error)

	// LoadMobileCredentialsByUsername loads all Authelia app devices for a user.
	LoadMobileCredentialsByUsername(ctx context.Context, username string) (devices []model.MobileCredential, err error)

	// UpdateMobileCredentialPullIDs rotates the pull id hashes of a device if the current hash still equals expectedCurrent.
	UpdateMobileCredentialPullIDs(ctx context.Context, id int, expectedCurrent, current, previous []byte) (updated bool, err error)

	// UpdateMobileCredentialName updates the display name of an Authelia app device owned by the user.
	UpdateMobileCredentialName(ctx context.Context, username string, id int, name string) (err error)

	// UpdateMobileCredentialNonceMode updates the sign-in nonce mode of an Authelia app device owned by the user.
	UpdateMobileCredentialNonceMode(ctx context.Context, username string, id int, mode string) (err error)

	// UpdateMobileCredentialLastUsed updates the last used time of an Authelia app device.
	UpdateMobileCredentialLastUsed(ctx context.Context, id int, at time.Time) (err error)

	// DeleteMobileCredential deletes an Authelia app device, its request nonces and clears pending challenge bindings to it.
	DeleteMobileCredential(ctx context.Context, deviceID string) (err error)

	// SaveMobileCredentialChallenge saves an Authelia app challenge to the storage provider.
	SaveMobileCredentialChallenge(ctx context.Context, c model.MobileCredentialChallenge) (err error)

	// LoadMobileCredentialChallengeByConfirmationID loads an Authelia app challenge by its confirmation id.
	LoadMobileCredentialChallengeByConfirmationID(ctx context.Context, id string) (challenge *model.MobileCredentialChallenge, err error)

	// LoadMobileCredentialChallengeByPortalBinding loads the newest Authelia app challenge for a portal binding.
	LoadMobileCredentialChallengeByPortalBinding(ctx context.Context, binding []byte) (challenge *model.MobileCredentialChallenge, err error)

	// LoadMobileCredentialChallengePending loads the oldest pending unexpired Authelia app challenge for a user.
	LoadMobileCredentialChallengePending(ctx context.Context, username string, now time.Time) (challenge *model.MobileCredentialChallenge, err error)

	// UpdateMobileCredentialChallenge updates the mutable columns of an Authelia app challenge by id only if it is still in the expected state.
	UpdateMobileCredentialChallenge(ctx context.Context, challenge model.MobileCredentialChallenge, expectedState string) (updated bool, err error)

	// UpdateMobileCredentialChallengeDecision settles a pending Authelia app challenge with the state, decision time and
	// deciding device of the given challenge only if its binding still equals the binding of the given challenge.
	UpdateMobileCredentialChallengeDecision(ctx context.Context, challenge model.MobileCredentialChallenge) (updated bool, err error)

	// ConsumeMobileCredentialChallenge marks an approved Authelia app challenge as consumed at the given time, returning
	// false if it was not approved, was already consumed, or its expiration is before expiresNotBefore.
	ConsumeMobileCredentialChallenge(ctx context.Context, id int, at, expiresNotBefore time.Time) (consumed bool, err error)

	// VoidMobileCredentialChallengesByPortalBinding voids all pending Authelia app challenges for a portal binding.
	VoidMobileCredentialChallengesByPortalBinding(ctx context.Context, binding []byte) (err error)

	// SaveMobileCredentialRequestNonce records a request nonce, returning false if it was already present.
	SaveMobileCredentialRequestNonce(ctx context.Context, deviceID, nonce string, expires time.Time) (inserted bool, err error)

	// PruneMobileCredential deletes expired request nonces and stale registrations and challenges.
	PruneMobileCredential(ctx context.Context, now time.Time) (err error)

	// SavePreferredDuoDevice saves a Duo device to the storage provider.
	SavePreferredDuoDevice(ctx context.Context, device model.DuoDevice) (err error)

	// DeletePreferredDuoDevice deletes a Duo device from the storage provider for a given username.
	DeletePreferredDuoDevice(ctx context.Context, username string) (err error)

	// LoadPreferredDuoDevice loads a Duo device from the storage provider for a given username.
	LoadPreferredDuoDevice(ctx context.Context, username string) (device *model.DuoDevice, err error)

	/*
		Implementation for Identity Verification (JWT).
	*/

	// SaveIdentityVerification save an identity verification record to the storage provider.
	SaveIdentityVerification(ctx context.Context, verification model.IdentityVerification) (err error)

	// ConsumeIdentityVerification marks an identity verification record in the storage provider as consumed.
	ConsumeIdentityVerification(ctx context.Context, jti string, ip model.NullIP) (err error)

	// RevokeIdentityVerification marks an identity verification record in the storage provider as revoked.
	RevokeIdentityVerification(ctx context.Context, jti string, ip model.NullIP) (err error)

	// DeleteIdentityVerificationsByUsername deletes every identity verification record of a specific user which has not
	// been consumed from the storage provider.
	DeleteIdentityVerificationsByUsername(ctx context.Context, username string) (err error)

	// FindIdentityVerification checks if an identity verification record is in the storage provider and active.
	FindIdentityVerification(ctx context.Context, jti string) (found bool, err error)

	// LoadIdentityVerification loads an Identity Verification but does not do any validation.
	// For easy validation you should use FindIdentityVerification which ensures the JWT is still valid.
	LoadIdentityVerification(ctx context.Context, jti string) (verification *model.IdentityVerification, err error)

	/*
		Implementation for Identity Verification (OTP).
	*/

	// SaveOneTimeCode saves a one-time code to the storage provider after generating the signature which is returned
	// along with any error.
	SaveOneTimeCode(ctx context.Context, code model.OneTimeCode) (signature string, err error)

	// ConsumeOneTimeCode consumes a one-time code using the signature.
	ConsumeOneTimeCode(ctx context.Context, code *model.OneTimeCode) (err error)

	// RevokeOneTimeCode revokes a one-time code in the storage provider using the public ID.
	RevokeOneTimeCode(ctx context.Context, id uuid.UUID, ip model.IP) (err error)

	// RevokeOneTimeCodeByID revokes a one-time code in the storage provider using the id regardless of whether it has
	// been consumed. Revoking a one-time code which has already been revoked or doesn't exist is not an error.
	RevokeOneTimeCodeByID(ctx context.Context, id int, ip model.IP) (err error)

	// LoadOneTimeCode loads a one-time code from the storage provider given a username, intent, and code.
	LoadOneTimeCode(ctx context.Context, username string, ip model.IP, intent, raw string) (code *model.OneTimeCode, err error)

	// LoadOneTimeCodeBySignature loads a one-time code from the storage provider given the signature.
	// This method should NOT be used to validate a One-Time Code, LoadOneTimeCode should be used instead.
	LoadOneTimeCodeBySignature(ctx context.Context, signature string) (code *model.OneTimeCode, err error)

	// LoadOneTimeCodeByID loads a one-time code from the storage provider given the id.
	// This does not decrypt the code. This method should NOT be used to validate a One-Time Code,
	// LoadOneTimeCode should be used instead.
	LoadOneTimeCodeByID(ctx context.Context, id int) (code *model.OneTimeCode, err error)

	// LoadOneTimeCodeByPublicID loads a one-time code from the storage provider given the public identifier.
	// This does not decrypt the code. This method SHOULD ONLY be used to find the One-Time Code for the
	// purpose of deletion.
	LoadOneTimeCodeByPublicID(ctx context.Context, id uuid.UUID) (code *model.OneTimeCode, err error)

	/*
		Implementation for User Recovery Codes.
	*/

	// LoadRecoveryCodeHMACKey loads the persisted recovery code HMAC key into the storage provider, generating and
	// persisting it when it does not exist. This is performed by StartupCheck and must be called by consumers which
	// do not perform the StartupCheck before saving or loading recovery codes.
	LoadRecoveryCodeHMACKey(ctx context.Context) (err error)

	// SaveRecoveryCode saves a recovery code to the storage provider after computing its HMAC signature from the
	// transient plaintext on the model. The plaintext is never persisted.
	SaveRecoveryCode(ctx context.Context, code *model.RecoveryCode) (err error)

	// ReplaceRecoveryCodesByUsername revokes all active recovery codes for a username and saves the provided batch in
	// a single transaction.
	ReplaceRecoveryCodesByUsername(ctx context.Context, username string, codes []*model.RecoveryCode, ip model.NullIP) (err error)

	// LoadRecoveryCode loads a recovery code from the storage provider given a username and a user-supplied raw code.
	// The raw code is normalized and HMAC'd before lookup, so any of the formatting variations the user might enter
	// match the same row.
	LoadRecoveryCode(ctx context.Context, username, raw string) (code *model.RecoveryCode, err error)

	// LoadRecoveryCodesByUsername loads all recovery codes for a given username, including consumed and revoked rows.
	LoadRecoveryCodesByUsername(ctx context.Context, username string) (codes []model.RecoveryCode, err error)

	// ConsumeRecoveryCode marks a recovery code as consumed by stamping the consumption time and remote IP.
	ConsumeRecoveryCode(ctx context.Context, id int, ip model.NullIP) (err error)

	// RevokeRecoveryCodesByUsername bulk-soft-deletes all unconsumed recovery codes for a username (used on regenerate).
	RevokeRecoveryCodesByUsername(ctx context.Context, username string, ip model.NullIP) (err error)

	// CountUnusedRecoveryCodesByUsername returns the count of recovery codes for a user that are neither consumed nor revoked.
	CountUnusedRecoveryCodesByUsername(ctx context.Context, username string) (count int, err error)

	// CountUsersWithRecoveryCodes returns the count of distinct users that have at least one unused recovery code.
	CountUsersWithRecoveryCodes(ctx context.Context) (count int, err error)

	// CountUsersWithLowRecoveryCodes returns the count of distinct users that have between 1 and 2 unused recovery codes.
	CountUsersWithLowRecoveryCodes(ctx context.Context) (count int, err error)

	// CountUsersWithDepletedRecoveryCodes returns the count of distinct users that have zero unused recovery codes
	// but have at least one consumed or revoked code (i.e. they had codes generated and used or replaced them all).
	CountUsersWithDepletedRecoveryCodes(ctx context.Context) (count int, err error)

	/*
		Implementation for OAuth2.0 Consent Pre-Configurations.
	*/

	// SaveOAuth2ConsentPreConfiguration inserts an OAuth2.0 consent pre-configuration in the storage provider.
	SaveOAuth2ConsentPreConfiguration(ctx context.Context, config model.OAuth2ConsentPreConfig) (insertedID int64, err error)

	// LoadOAuth2ConsentPreConfigurations returns an OAuth2.0 consents pre-configurations from the storage provider given the consent signature.
	LoadOAuth2ConsentPreConfigurations(ctx context.Context, clientID string, subject uuid.UUID, now time.Time) (rows *ConsentPreConfigRows, err error)

	/*
		Implementation for OAuth2.0 Consent Sessions.
	*/

	// CountStaleOAuth2ConsentSessions returns the number of expired OAuth2.0 consent sessions which no
	// access token issued after accessIssuedAfter or refresh token issued after refreshIssuedAfter still references.
	CountStaleOAuth2ConsentSessions(ctx context.Context, before, accessIssuedAfter, refreshIssuedAfter time.Time) (count int, err error)

	// DeleteStaleOAuth2ConsentSessions deletes expired OAuth2.0 consent sessions which no access token
	// issued after accessIssuedAfter or refresh token issued after refreshIssuedAfter still references, cascading to
	// the session tables which reference them.
	DeleteStaleOAuth2ConsentSessions(ctx context.Context, before, accessIssuedAfter, refreshIssuedAfter time.Time) (deleted int, err error)

	// DeleteExpiredOAuth2ConsentSessions removes every OAuth2.0 consent session which expired at or before now without
	// being responded to.
	DeleteExpiredOAuth2ConsentSessions(ctx context.Context, now time.Time) (err error)

	// DeleteExpiredOAuth2DeviceCodeSessions removes every OAuth2.0 device code session requested at or before the given time which was never
	// redeemed for a token.
	DeleteExpiredOAuth2DeviceCodeSessions(ctx context.Context, requestedBefore time.Time) (err error)

	// DeleteExpiredOAuth2PushedAuthorizationSessions removes every OAuth2.0 pushed authorization request session requested at or before the
	// given time which was never consumed.
	DeleteExpiredOAuth2PushedAuthorizationSessions(ctx context.Context, requestedBefore time.Time) (err error)

	// SaveOAuth2ConsentSession inserts an OAuth2.0 consent session to the storage provider.
	SaveOAuth2ConsentSession(ctx context.Context, consent *model.OAuth2ConsentSession) (err error)

	// SaveOAuth2ConsentSessionResponse updates an OAuth2.0 consent session in the storage provider with the response.
	SaveOAuth2ConsentSessionResponse(ctx context.Context, consent *model.OAuth2ConsentSession, rejection bool) (err error)

	// SaveOAuth2ConsentSessionGranted updates an OAuth2.0 consent session in the storage provider recording that it
	// has been granted by the authorization endpoint.
	SaveOAuth2ConsentSessionGranted(ctx context.Context, id int) (err error)

	// SaveOAuth2ConsentSessionBinding binds an OAuth2.0 consent session in the storage provider to a user agent by
	// saving its binding, but only when the consent session is unbound and is not yet responded to, so only one user
	// agent can ever claim it.
	SaveOAuth2ConsentSessionBinding(ctx context.Context, consent *model.OAuth2ConsentSession) (err error)

	// ClearOAuth2ConsentSessionSubject removes the subject from an OAuth2.0 consent session in the storage provider
	// given the challenge ID, provided the consent session belongs to the given subject and has not been responded to
	// or granted. It reports whether a consent session was updated.
	ClearOAuth2ConsentSessionSubject(ctx context.Context, challengeID, subject uuid.UUID) (cleared bool, err error)

	// LoadOAuth2ConsentSessionByChallengeID returns an OAuth2.0 consent session in the storage provider given the
	// challenge ID.
	LoadOAuth2ConsentSessionByChallengeID(ctx context.Context, challengeID uuid.UUID) (consent *model.OAuth2ConsentSession, err error)

	// LoadOAuth2ConsentSessionLatestGranted returns the most recently responded OAuth2.0 consent session in the storage
	// provider for the client and subject which was granted, i.e. which an authorization was issued for.
	LoadOAuth2ConsentSessionLatestGranted(ctx context.Context, clientID string, subject uuid.UUID) (consent *model.OAuth2ConsentSession, err error)

	/*
		Implementation for OAuth2.0 General Sessions.
	*/

	// SaveOAuth2Session saves an OAut2.0 session to the storage provider.
	SaveOAuth2Session(ctx context.Context, sessionType OAuth2SessionType, session model.OAuth2Session) (err error)

	// RevokeOAuth2Session marks an OAuth2.0 session as revoked in the storage provider.
	RevokeOAuth2Session(ctx context.Context, sessionType OAuth2SessionType, signature string) (err error)

	// LoadOAuth2RefreshTokenSessionState loads the state of the refresh token session with the given signature which
	// decides whether it may be rotated. The access token signature is empty when the refresh token was issued without
	// an access token, and for a session stored before the access token signature was recorded.
	LoadOAuth2RefreshTokenSessionState(ctx context.Context, signature string) (state *model.OAuth2RefreshTokenSessionState, err error)

	// UpdateOAuth2RefreshTokenSessionGraceDeadline records the time until which an active refresh token session remains
	// redeemable once rotated. It returns ErrNoRowsAffected when no active session without a recorded deadline exists.
	UpdateOAuth2RefreshTokenSessionGraceDeadline(ctx context.Context, signature string, deadline time.Time) (err error)

	// UpdateOAuth2RefreshTokenSessionRequest replaces the request stored for a refresh token session, leaving its state
	// and paired access token signature unchanged. It returns ErrNoRowsAffected when no session exists.
	UpdateOAuth2RefreshTokenSessionRequest(ctx context.Context, session model.OAuth2Session) (err error)

	// RevokeOAuth2SessionByRequestID marks an OAuth2.0 session as revoked in the storage provider.
	RevokeOAuth2SessionByRequestID(ctx context.Context, sessionType OAuth2SessionType, requestID string) (err error)

	// RevokeOAuth2SessionsByUsername deactivates and revokes every OAuth 2.0 session, revokes every OAuth 2.0 consent
	// pre-configuration, and expires every OAuth 2.0 consent session of every opaque identifier of a specific user in a
	// single transaction. The opaque identifiers themselves are retained.
	RevokeOAuth2SessionsByUsername(ctx context.Context, username string) (err error)

	// DeactivateOAuth2Session marks an OAuth2.0 session as inactive in the storage provider.
	DeactivateOAuth2Session(ctx context.Context, sessionType OAuth2SessionType, signature string) (err error)

	// DeactivateOAuth2SessionByRequestID marks an OAuth2.0 session as inactive in the storage provider.
	DeactivateOAuth2SessionByRequestID(ctx context.Context, sessionType OAuth2SessionType, requestID string) (err error)

	// LoadOAuth2Session loads an OAuth2.0 session from the storage provider. A revoked session is not loaded unless it
	// is a refresh token session, which is loaded with the revoked flag set so the reuse of the refresh token can be
	// detected.
	LoadOAuth2Session(ctx context.Context, sessionType OAuth2SessionType, signature string) (session *model.OAuth2Session, err error)

	/*
		Implementation for OAuth2.0 Device Code Sessions.
	*/

	// SaveOAuth2DeviceCodeSession saves an OAuth2.0 device code session to the storage provider.
	SaveOAuth2DeviceCodeSession(ctx context.Context, session *model.OAuth2DeviceCodeSession) (err error)

	// UpdateOAuth2DeviceCodeSession updates an OAuth2.0 device code session in the storage provider.
	UpdateOAuth2DeviceCodeSession(ctx context.Context, session *model.OAuth2DeviceCodeSession) (err error)

	// UpdateOAuth2DeviceCodeSessionData updates an OAuth2.0 device code session data in the storage provider.
	UpdateOAuth2DeviceCodeSessionData(ctx context.Context, session *model.OAuth2DeviceCodeSession) (err error)

	// UpdateOAuth2DeviceCodeSessionPolling updates only the polling state of an OAuth2.0 device code session in the
	// storage provider.
	UpdateOAuth2DeviceCodeSessionPolling(ctx context.Context, signature string, checked time.Time) (err error)

	// DecideOAuth2DeviceCodeSession updates an OAuth2.0 device code session data in the storage provider only while it
	// is undecided and claimed by the consent session with the challenge id of the given session. It returns
	// ErrNoRowsAffected when no such session exists for the signature.
	DecideOAuth2DeviceCodeSession(ctx context.Context, session *model.OAuth2DeviceCodeSession) (err error)

	// ClaimOAuth2DeviceCodeSession records the consent session and new status of an OAuth2.0 device code session in the
	// storage provider only while it is new, active, not revoked, and unclaimed. It returns ErrNoRowsAffected when no
	// such session exists for the signature.
	ClaimOAuth2DeviceCodeSession(ctx context.Context, session *model.OAuth2DeviceCodeSession) (err error)

	// DenyOAuth2DeviceCodeSession records the denial of an OAuth2.0 device code session in the storage provider only
	// while it is claimed by the consent session with the given challenge id, active, and not revoked. It returns
	// ErrNoRowsAffected when no such session exists for the signature.
	DenyOAuth2DeviceCodeSession(ctx context.Context, signature string, challengeID uuid.UUID) (err error)

	// DeactivateOAuth2DeviceCodeSession marks an OAuth2.0 device code session as inactive in the storage provider.
	DeactivateOAuth2DeviceCodeSession(ctx context.Context, signature string) (err error)

	// LoadOAuth2DeviceCodeSession loads an OAuth2.0 device code session from the storage provider given the signature
	// of the device code.
	LoadOAuth2DeviceCodeSession(ctx context.Context, signature string) (session *model.OAuth2DeviceCodeSession, err error)

	// LoadOAuth2DeviceCodeSessionByUserCode loads an OAuth2.0 device code session from the storage provider given the
	// signature of a user code.
	LoadOAuth2DeviceCodeSessionByUserCode(ctx context.Context, signature string) (session *model.OAuth2DeviceCodeSession, err error)

	// LoadOAuth2DeviceCodeSessionByChallengeID loads an OAuth2.0 device code session from the storage provider given the
	// challenge id of the consent session which claimed it.
	LoadOAuth2DeviceCodeSessionByChallengeID(ctx context.Context, challengeID uuid.UUID) (session *model.OAuth2DeviceCodeSession, err error)

	/*
		Implementation for OAuth2.0 PAR Contexts.
	*/

	// SaveOAuth2PushedAuthorizationSession save an OAuth2.0 PAR session to the storage provider.
	SaveOAuth2PushedAuthorizationSession(ctx context.Context, par model.OAuth2PushedAuthorizationSession) (err error)

	// LoadOAuth2PushedAuthorizationSession loads an OAuth2.0 PAR session from the storage provider.
	LoadOAuth2PushedAuthorizationSession(ctx context.Context, signature string) (par *model.OAuth2PushedAuthorizationSession, err error)

	// RevokeOAuth2PushedAuthorizationSession marks an OAuth2.0 PAR session as revoked in the storage provider.
	RevokeOAuth2PushedAuthorizationSession(ctx context.Context, signature string) (err error)

	// UpdateOAuth2PushedAuthorizationSession updates an existing OAuth2.0 PAR session in the storage provider.
	UpdateOAuth2PushedAuthorizationSession(ctx context.Context, par model.OAuth2PushedAuthorizationSession) (err error)

	/*
		Implementation for OAuth2.0 Blacklisted JTI's.
	*/

	// SaveOAuth2BlacklistedJTI atomically saves an OAuth2.0 blacklisted JTI to the storage provider. It returns
	// ErrNoRowsAffected when the JTI is already known for the client and has not expired.
	SaveOAuth2BlacklistedJTI(ctx context.Context, blacklistedJTI model.OAuth2BlacklistedJTI) (err error)

	// SaveOAuth2BlacklistedIssuerJTI atomically saves an OAuth2.0 blacklisted JTI of a trusted issuer to the storage
	// provider. It returns an error wrapping ErrNoRowsAffected when the JTI is already known for the issuer and has not
	// expired.
	SaveOAuth2BlacklistedIssuerJTI(ctx context.Context, blacklistedJTI model.OAuth2BlacklistedIssuerJTI) (err error)

	// LoadOAuth2BlacklistedIssuerJTI loads an OAuth2.0 blacklisted JTI of a trusted issuer from the storage provider.
	LoadOAuth2BlacklistedIssuerJTI(ctx context.Context, issuer, signature string) (blacklistedJTI *model.OAuth2BlacklistedIssuerJTI, err error)

	// LoadOAuth2BlacklistedJTI loads an OAuth2.0 blacklisted JTI for a client from the storage provider.
	LoadOAuth2BlacklistedJTI(ctx context.Context, clientID, signature string) (blacklistedJTI *model.OAuth2BlacklistedJTI, err error)

	// SaveOAuth2RequestReplay atomically records a value of an authorization request which may only be used once by a
	// client. It returns ErrNoRowsAffected when the value is already recorded for the client and has not expired.
	SaveOAuth2RequestReplay(ctx context.Context, replay model.OAuth2RequestReplay) (err error)

	// DeleteExpiredOAuth2BlacklistedJTIs removes every OAuth2.0 blacklisted JTI which expired at or before now.
	DeleteExpiredOAuth2BlacklistedJTIs(ctx context.Context, now time.Time) (err error)

	// DeleteExpiredOAuth2BlacklistedIssuerJTIs removes every OAuth2.0 blacklisted JTI of a trusted issuer which expired
	// at or before now.
	DeleteExpiredOAuth2BlacklistedIssuerJTIs(ctx context.Context, now time.Time) (err error)

	// DeleteExpiredOAuth2RequestReplays removes every OAuth2.0 request replay record which expired at or before now.
	DeleteExpiredOAuth2RequestReplays(ctx context.Context, now time.Time) (err error)

	/*
		Implementation for OAuth2.0 Session ID's.
	*/

	// GetOrCreateOAuth2SessionID returns the session id mapping for the issuer, sector, and public identifier,
	// creating it when absent.
	GetOrCreateOAuth2SessionID(ctx context.Context, issuer, sectorID, publicID string) (record *model.OAuth2SessionID, err error)

	// LoadOAuth2SessionIDBySessionID returns the session id mapping for the issuer and 'sid' claim value, returning
	// a nil record and no error when there is no such mapping.
	LoadOAuth2SessionIDBySessionID(ctx context.Context, issuer, sid string) (record *model.OAuth2SessionID, err error)

	// LoadOAuth2SessionIDsByUsername returns the session id mappings with at least one client which was issued a subject
	// identifier of the user, or at least one refresh token of the user which isn't revoked, ordered by ascending id.
	LoadOAuth2SessionIDsByUsername(ctx context.Context, username string) (records []model.OAuth2SessionID, err error)

	// LoadOAuth2Usernames returns the users with an OpenID Connect session or a refresh token which isn't revoked.
	LoadOAuth2Usernames(ctx context.Context) (usernames []string, err error)

	// LoadOAuth2SessionIDsOldest pages the session id mappings ordered by ascending id.
	LoadOAuth2SessionIDsOldest(ctx context.Context, after, limit int) (records []model.OAuth2SessionID, err error)

	// LoadOAuth2SessionIDLatest returns the highest id of the session id mappings, or 0 when there are none.
	LoadOAuth2SessionIDLatest(ctx context.Context) (id int, err error)

	// EndOAuth2Session ends every OpenID Connect session of the issuer and session public identifier, returning them
	// with the identifiers of the clients which participated. Each ended session is recorded with a task of the kind
	// model.OAuth2SessionLogoutTaskKindRevoke using the schedule, and its mappings are removed.
	EndOAuth2Session(ctx context.Context, issuer, publicID string, schedule model.OAuth2SessionLogoutTaskSchedule) (ended []model.OAuth2SessionEnded, err error)

	// IsOAuth2SessionEnded returns true if the OpenID Connect session with the session identifier has ended, reading
	// the record with a shared lock within a transaction.
	IsOAuth2SessionEnded(ctx context.Context, sid string) (ended bool, err error)

	// SaveOAuth2SessionLogoutTask saves a logout task unless a task of the same kind for the same session and client exists.
	SaveOAuth2SessionLogoutTask(ctx context.Context, task model.OAuth2SessionLogoutTask) (err error)

	// LoadOAuth2SessionLogoutTasksDue returns the logout tasks whose next attempt is due at the time, earliest first.
	LoadOAuth2SessionLogoutTasksDue(ctx context.Context, now time.Time, limit int) (tasks []model.OAuth2SessionLogoutTask, err error)

	// ClaimOAuth2SessionLogoutTask claims the attempt of a logout task loaded with the number of attempts, returning false when
	// another attempt claimed it first.
	ClaimOAuth2SessionLogoutTask(ctx context.Context, id, attempts int, next time.Time) (claimed bool, err error)

	// RescheduleOAuth2SessionLogoutTask schedules the next attempt of a logout task with the number of attempts, claimed or
	// not, returning false when the task was claimed by another attempt.
	RescheduleOAuth2SessionLogoutTask(ctx context.Context, id, attempts int, next time.Time) (rescheduled bool, err error)

	// DeleteOAuth2SessionLogoutTask deletes a logout task with the number of attempts, claimed or not, returning false when
	// the task was claimed by another attempt.
	DeleteOAuth2SessionLogoutTask(ctx context.Context, id, attempts int) (deleted bool, err error)

	// LoadOAuth2SessionLogoutTasksBySessionID returns the logout tasks of the kind for the session identifier.
	LoadOAuth2SessionLogoutTasksBySessionID(ctx context.Context, sid, kind string) (tasks []model.OAuth2SessionLogoutTask, err error)

	// SaveOAuth2SessionIDClient records that a client was issued the 'sid' claim value for the issuer and session
	// public identifier along with the subject identifier it was issued and the issuer URL its Logout Token is issued
	// with. It returns ErrOAuth2SessionEnded when the session has ended. Recording the same client for the same 'sid' more than once is not an error.
	SaveOAuth2SessionIDClient(ctx context.Context, issuer, issuerURL, publicID, sid, clientID, subject string) (err error)

	// SaveOAuth2SessionLogout saves an OpenID Connect RP-Initiated Logout 1.0 request awaiting the confirmation of the
	// End-User, removing every logout session which expired before it was created.
	SaveOAuth2SessionLogout(ctx context.Context, session model.OAuth2SessionLogout) (err error)

	// LoadOAuth2SessionLogout returns the logout session with the flow id, or a nil session without an error when there
	// is no such session.
	LoadOAuth2SessionLogout(ctx context.Context, flowID uuid.UUID) (session *model.OAuth2SessionLogout, err error)

	// DeleteOAuth2SessionLogout deletes the logout session with the flow id, returning false when there was no such
	// session, such as when another request consumed it.
	DeleteOAuth2SessionLogout(ctx context.Context, flowID uuid.UUID) (deleted bool, err error)

	// RevokeOAuth2RefreshTokenSessionsBySessionID revokes the online refresh token sessions issued with the 'sid' claim
	// value, leaving those which were granted offline access.
	RevokeOAuth2RefreshTokenSessionsBySessionID(ctx context.Context, sid string) (err error)

	/*
		Implementation for User Sessions.
	*/

	session.Backend

	/*
		Special.
	*/

	LoadHMACKey(ctx context.Context, name string, size int) (key []byte, err error)

	/*
		Implementation for authentication logs cleanup.
	*/

	// GetAuthenticationLogsStats retrieves overall statistics for the authentication logs table.
	GetAuthenticationLogsStats(ctx context.Context) (stats *AuthLogStats, err error)

	// GetAuthenticationLogsPrunePreview shows what records would be deleted without actually deleting them.
	GetAuthenticationLogsPrunePreview(ctx context.Context, cutoffDuration time.Duration) (stats *DeleteAuthLogStats, err error)

	// PruneAuthenticationLogs deletes authentication log records older than the specified duration in batches.
	PruneAuthenticationLogs(ctx context.Context, cutoffDuration time.Duration, batchSize int) (results *DeleteAuthLogResults, err error)

	/*
		Implementation for OAuth2.0 DPoP.
	*/

	// CheckAndSetOAuth2DPoPProofUsed atomically determines if an OAuth2.0 DPoP proof replay record with the signature of
	// the given proof is currently recorded as used and, when it isn't, records it as used until the proof expires.
	CheckAndSetOAuth2DPoPProofUsed(ctx context.Context, proof model.OAuth2DPoPProof, now time.Time) (used bool, err error)

	// DeleteExpiredOAuth2DPoPProofs removes every OAuth2.0 DPoP proof replay record which expired at or before now.
	DeleteExpiredOAuth2DPoPProofs(ctx context.Context, now time.Time) (err error)

	// SaveOAuth2DPoPNonce saves an OAuth2.0 DPoP nonce to the storage provider.
	SaveOAuth2DPoPNonce(ctx context.Context, nonce model.OAuth2DPoPNonce) (err error)

	// LoadOAuth2DPoPNonce loads an OAuth2.0 DPoP nonce from the storage provider.
	LoadOAuth2DPoPNonce(ctx context.Context, signature string) (nonce *model.OAuth2DPoPNonce, err error)

	// DeleteExpiredOAuth2DPoPNonces removes every OAuth2.0 DPoP nonce which expired at or before now.
	DeleteExpiredOAuth2DPoPNonces(ctx context.Context, now time.Time) (err error)

	/*
		Implementation for Schema controls.
	*/

	// SchemaTables returns a list of tables from the storage provider.
	SchemaTables(ctx context.Context) (tables []string, err error)

	// SchemaVersion returns the version of the schema from the storage provider.
	SchemaVersion(ctx context.Context) (version int, err error)

	// SchemaLatestVersion returns the latest version available for migration for the storage provider.
	SchemaLatestVersion() (version int, err error)

	// SchemaMigrationHistory returns the storage provider migration history rows.
	SchemaMigrationHistory(ctx context.Context) (migrations []model.Migration, err error)

	// SchemaMigrationsUp returns a list of storage provider up migrations available between the current version
	// and the provided version.
	SchemaMigrationsUp(ctx context.Context, version int) (migrations []model.SchemaMigration, err error)

	// SchemaMigrationsDown returns a list of storage provider down migrations available between the current version
	// and the provided version.
	SchemaMigrationsDown(ctx context.Context, version int) (migrations []model.SchemaMigration, err error)

	// SchemaMigrate migrates from the storage provider's current schema version to the provided schema version.
	SchemaMigrate(ctx context.Context, up bool, version int) (err error)

	// SchemaEncryptionRotateHMACKey rotates a HMAC key in the storage provider given a specific name. This is a
	// destructive action and it cannot be recovered from. Any values generated and saved in the database will become
	// immediately and irrevocably invalid.
	SchemaEncryptionRotateHMACKey(ctx context.Context, name string) (err error)

	// SchemaEncryptionChangeKey uses the currently configured key to decrypt values in the storage provider and the key
	// provided by this command to encrypt the values again and update them using a transaction.
	SchemaEncryptionChangeKey(ctx context.Context, key string) (err error)

	// SchemaEncryptionCheckKey checks the encryption key configured is valid for the storage provider.
	SchemaEncryptionCheckKey(ctx context.Context, verbose bool) (result EncryptionValidationResult, err error)

	RegulatorProvider
	CachedDataProvider
}

// CachedDataProvider is the storage provider interface for cached data.
type CachedDataProvider interface {
	// LoadCachedData loads cached data from the database.
	LoadCachedData(ctx context.Context, name string) (data *model.CachedData, err error)

	// SaveCachedData saves cached data to the database.
	SaveCachedData(ctx context.Context, data model.CachedData) (err error)

	// DeleteCachedData deletes cached data from the database.
	DeleteCachedData(ctx context.Context, name string) (err error)
}

// RegulatorProvider is an interface providing storage capabilities for persisting any kind of data related to the regulator.
type RegulatorProvider interface {
	// AppendAuthenticationLog saves an authentication attempt to the storage provider.
	AppendAuthenticationLog(ctx context.Context, attempt model.AuthenticationAttempt) (err error)

	// LoadRegulationRecordsByUser loads authentication logs for a given username for the purpose of regulation. As such
	// compared to standard authentication logs the amount of available data is very low.
	LoadRegulationRecordsByUser(ctx context.Context, username string, since time.Time, limit int) (records []model.RegulationRecord, err error)

	// SaveBannedUser saves a banned user to the database.
	SaveBannedUser(ctx context.Context, ban *model.BannedUser) (err error)

	// LoadBannedUser loads banned users from the database given a username.
	LoadBannedUser(ctx context.Context, username string) (bans []model.BannedUser, err error)

	// LoadBannedUserByID loads a banned user record given an id.
	LoadBannedUserByID(ctx context.Context, id int) (ban model.BannedUser, err error)

	// LoadBannedUsers loads pages of banned users from the database.
	LoadBannedUsers(ctx context.Context, limit, page int) (bans []model.BannedUser, err error)

	// RevokeBannedUser revokes a user ban in the database.
	RevokeBannedUser(ctx context.Context, id int, expired time.Time) (err error)

	// LoadRegulationRecordsByIP loads authentication logs for a given ip for the purpose of regulation. As such
	// compared to standard authentication logs the amount of available data is very low.
	LoadRegulationRecordsByIP(ctx context.Context, ip model.IP, since time.Time, limit int) (records []model.RegulationRecord, err error)

	// SaveBannedIP saves a banned ip to the database.
	SaveBannedIP(ctx context.Context, ban *model.BannedIP) (err error)

	// LoadBannedIP loads banned ip's from the database given an ip.
	LoadBannedIP(ctx context.Context, remoteIP model.IP) (bans []model.BannedIP, err error)

	// LoadBannedIPByID loads a banned ip record given an id.
	LoadBannedIPByID(ctx context.Context, id int) (ban model.BannedIP, err error)

	// LoadBannedIPs loads pages of banned ip's from the database.
	LoadBannedIPs(ctx context.Context, limit, page int) (bans []model.BannedIP, err error)

	// RevokeBannedIP revokes an ip ban in the database.
	RevokeBannedIP(ctx context.Context, id int, expired time.Time) (err error)
}
