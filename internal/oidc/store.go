// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/handler/oauth2"
	"authelia.com/provider/oauth2/handler/openid"
	"authelia.com/provider/oauth2/handler/pkce"
	"authelia.com/provider/oauth2/handler/rfc8628"
	"authelia.com/provider/oauth2/handler/rfc8693"
	"authelia.com/provider/oauth2/handler/rfc9449"
	ostorage "authelia.com/provider/oauth2/storage"

	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/storage"
)

// NewStore returns a Store when provided with a schema.OpenIDConnect, storage.Provider, and the provider Config which
// owns the runtime Identity Assertion JWT Authorization Grant configuration.
func NewStore(config *schema.Configuration, provider storage.Provider, oidc *Config) (store *Store) {
	store = &Store{
		ClientStore: NewMemoryClientStore(config),
		provider:    provider,
		config:      oidc,
	}

	return store
}

func (s *Store) idjag() *IDJAGConfig {
	if s.config == nil {
		return nil
	}

	return s.config.IDJAG
}

// NewMemoryClientStore returns a new *MemoryClientStore given the provided configuration.
func NewMemoryClientStore(config *schema.Configuration) (store *MemoryClientStore) {
	logger := logging.Logger()

	store = &MemoryClientStore{
		clients: map[string]Client{},
	}

	policies := map[string]ClientAuthorizationPolicy{
		"one_factor": {Name: "one_factor", DefaultPolicy: authorization.NewLevel("one_factor")},
		"two_factor": {Name: "two_factor", DefaultPolicy: authorization.NewLevel("two_factor")},
	}

	for name, p := range config.IdentityProviders.OIDC.AuthorizationPolicies {
		policies[name] = NewClientAuthorizationPolicy(name, p)
	}

	for _, client := range config.IdentityProviders.OIDC.Clients {
		logger.Debugf("Registering OpenID Connect 1.0 client with client id '%s' and policy '%s'", client.ID, client.AuthorizationPolicy)

		store.clients[client.ID] = NewClient(client, config.IdentityProviders.OIDC, policies)
	}

	return store
}

// GetRegisteredClient returns a Client matching the provided id.
func (s *MemoryClientStore) GetRegisteredClient(_ context.Context, id string) (client Client, err error) {
	client, ok := s.clients[id]
	if !ok {
		return nil, oauthelia2.ErrInvalidClient.WithDebugf("Client with id '%s' does not appear to be a registered client.", id)
	}

	return client, nil
}

// GenerateOpaqueUserID either retrieves or creates an opaque user id from a sectorID and username.
func (s *Store) GenerateOpaqueUserID(ctx context.Context, sectorID, username string) (opaqueID *model.UserOpaqueIdentifier, err error) {
	if opaqueID, err = s.provider.LoadUserOpaqueIdentifierBySignature(ctx, "openid", sectorID, username); err != nil {
		return nil, errStorage(err)
	} else if opaqueID == nil {
		if opaqueID, err = model.NewUserOpaqueIdentifier("openid", sectorID, username); err != nil {
			return nil, err
		}

		if err = s.provider.SaveUserOpaqueIdentifier(ctx, *opaqueID); err != nil {
			if !storage.IsUniqueConstraintViolation(err) {
				return nil, errStorage(err)
			}

			if opaqueID, err = s.provider.LoadUserOpaqueIdentifierBySignature(ctx, "openid", sectorID, username); err != nil {
				return nil, errStorage(err)
			} else if opaqueID == nil {
				return nil, errStorage(fmt.Errorf("error loading the user opaque id which was saved concurrently for user '%s': the user opaque id was not found", username))
			}
		}
	}

	return opaqueID, nil
}

// GetSubject returns a subject UUID for a username. If it exists, it returns the existing one, otherwise it creates and saves it.
func (s *Store) GetSubject(ctx context.Context, sectorID, username string) (subject uuid.UUID, err error) {
	var opaqueID *model.UserOpaqueIdentifier

	if opaqueID, err = s.GenerateOpaqueUserID(ctx, sectorID, username); err != nil {
		return uuid.UUID{}, err
	}

	return opaqueID.Identifier, nil
}

// IsValidClientID returns true if the provided id exists in the OpenIDConnectProvider.Clients map.
func (s *Store) IsValidClientID(ctx context.Context, id string) (valid bool) {
	_, err := s.GetRegisteredClient(ctx, id)

	return err == nil
}

// BeginTX starts a transaction.
// This implements a portion of fosite storage.Transactional interface.
func (s *Store) BeginTX(ctx context.Context) (c context.Context, err error) {
	if c, err = s.provider.BeginTX(ctx); err != nil {
		return nil, errStorage(err)
	}

	return c, nil
}

// Commit completes a transaction.
// This implements a portion of fosite storage.Transactional interface.
func (s *Store) Commit(ctx context.Context) (err error) {
	return errStorage(s.provider.Commit(ctx))
}

// Rollback rolls a transaction back.
// This implements a portion of fosite storage.Transactional interface.
func (s *Store) Rollback(ctx context.Context) (err error) {
	return errStorage(s.provider.Rollback(ctx))
}

// GetClient loads the client by its ID or returns an error if the client does not exist or another error occurred.
// This implements a portion of oauthelia2.ClientManager.
func (s *Store) GetClient(ctx context.Context, id string) (client oauthelia2.Client, err error) {
	return s.GetRegisteredClient(ctx, id)
}

// ClientAssertionJWTValid returns an error if the JTI is known for the client or the DB check failed and nil if the
// JTI is not known.
// This implements a portion of oauthelia2.ClientManager.
func (s *Store) ClientAssertionJWTValid(ctx context.Context, clientID, jti string) (err error) {
	var known bool

	if known, err = isBlacklistedJTIKnown(s.provider.LoadOAuth2BlacklistedJTI(ctx, clientID, model.NewOAuth2BlacklistedJTISignature(jti))); err != nil {
		return err
	}

	if known {
		return oauthelia2.ErrJTIKnown
	}

	return nil
}

// SetClientAssertionJWT atomically marks a JTI as known for the client until the given expiry time. It returns the
// oauthelia2.ErrJTIKnown error when the JTI is already known for the client and has not expired.
// This implements a portion of oauthelia2.ClientManager.
func (s *Store) SetClientAssertionJWT(ctx context.Context, clientID, jti string, exp time.Time) (err error) {
	return blacklistedJTISaveError(s.provider.SaveOAuth2BlacklistedJTI(ctx, model.NewOAuth2BlacklistedJTI(clientID, jti, exp)))
}

type blacklistedJTI interface {
	GetExpiresAt() time.Time
}

func isBlacklistedJTIKnown(jti blacklistedJTI, err error) (known bool, rerr error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, errStorage(err)
	default:
		return jti.GetExpiresAt().After(time.Now()), nil
	}
}

func blacklistedJTISaveError(err error) error {
	if errors.Is(err, storage.ErrNoRowsAffected) {
		return oauthelia2.ErrJTIKnown
	}

	return errStorage(err)
}

// CreateAuthorizeCodeSession stores the authorization request for a given authorization code.
// This implements a portion of oauth2.AuthorizeCodeStorage.
func (s *Store) CreateAuthorizeCodeSession(ctx context.Context, code string, request oauthelia2.Requester) (err error) {
	return s.saveSession(ctx, storage.OAuth2SessionTypeAuthorizeCode, code, request)
}

// InvalidateAuthorizeCodeSession is called when an authorize code is being used. The state of the authorization
// code should be set to invalid and consecutive requests to GetAuthorizeCodeSession should return the
// ErrInvalidatedAuthorizeCode error.
// This implements a portion of oauth2.AuthorizeCodeStorage.
func (s *Store) InvalidateAuthorizeCodeSession(ctx context.Context, code string) (err error) {
	if err = s.provider.DeactivateOAuth2Session(ctx, storage.OAuth2SessionTypeAuthorizeCode, code); err == nil {
		return nil
	}

	if errors.Is(err, storage.ErrNoRowsAffected) {
		return oauthelia2.ErrInvalidatedAuthorizeCode
	}

	return errStorage(err)
}

// GetAuthorizeCodeSession hydrates the session based on the given code and returns the authorization request.
// If the authorization code has been invalidated with `InvalidateAuthorizeCodeSession`, this
// method should return the ErrInvalidatedAuthorizeCode error.
// Make sure to also return the oauthelia2.Requester value when returning the oauthelia2.ErrInvalidatedAuthorizeCode error!
// This implements a portion of oauth2.AuthorizeCodeStorage.
func (s *Store) GetAuthorizeCodeSession(ctx context.Context, code string, session oauthelia2.Session) (request oauthelia2.Requester, err error) {
	return s.loadRequesterBySignature(ctx, storage.OAuth2SessionTypeAuthorizeCode, code, session)
}

// CreateAccessTokenSession stores the authorization request for a given access token.
// This implements a portion of oauth2.AccessTokenStorage.
func (s *Store) CreateAccessTokenSession(ctx context.Context, signature string, request oauthelia2.Requester) (err error) {
	return s.saveSession(ctx, storage.OAuth2SessionTypeAccessToken, signature, request)
}

// DeleteAccessTokenSession marks an access token session as deleted.
// This implements a portion of oauth2.AccessTokenStorage.
func (s *Store) DeleteAccessTokenSession(ctx context.Context, signature string) (err error) {
	return s.revokeSessionBySignature(ctx, storage.OAuth2SessionTypeAccessToken, signature)
}

// RevokeAccessToken revokes an access token as specified in: https://datatracker.ietf.org/doc/html/rfc7009#section-2.1
// If the token passed to the request is an access token, the server MAY revoke the respective refresh token as well.
// This implements a portion of oauth2.TokenRevocationStorage.
func (s *Store) RevokeAccessToken(ctx context.Context, requestID string) (err error) {
	return s.revokeSessionByRequestID(ctx, storage.OAuth2SessionTypeAccessToken, requestID)
}

// GetAccessTokenSession gets the authorization request for a given access token.
// This implements a portion of oauth2.AccessTokenStorage.
func (s *Store) GetAccessTokenSession(ctx context.Context, signature string, session oauthelia2.Session) (request oauthelia2.Requester, err error) {
	return s.loadRequesterBySignature(ctx, storage.OAuth2SessionTypeAccessToken, signature, session)
}

// CreateRefreshTokenSession stores the authorization request for a given refresh token. The accessSignature is the
// signature of the access token issued alongside this refresh token and is recorded against the session so
// RotateRefreshToken can revoke exactly that access token when this refresh token is exchanged. It is empty when the
// refresh token was issued without an access token.
// This implements a portion of oauth2.RefreshTokenStorage.
func (s *Store) CreateRefreshTokenSession(ctx context.Context, signature string, accessSignature string, request oauthelia2.Requester) (err error) {
	var session *model.OAuth2Session

	if session, err = model.NewOAuth2SessionFromRequest(signature, request); err != nil {
		return err
	}

	session.AccessSignature = accessSignature

	guardRefreshTokenMode(session)

	return errStorage(s.provider.SaveOAuth2Session(ctx, storage.OAuth2SessionTypeRefreshToken, *session))
}

func guardRefreshTokenMode(session *model.OAuth2Session) {
	if !oauthelia2.Arguments(session.GrantedScopes).HasOneOf(ScopeOffline, ScopeOfflineAccess) {
		session.RefreshTokenMode = string(oauthelia2.RefreshTokenModeOnline)
	}
}

// DeleteRefreshTokenSession marks the authorization request for a given refresh token as deleted.
// This implements a portion of oauth2.RefreshTokenStorage.
func (s *Store) DeleteRefreshTokenSession(ctx context.Context, signature string) (err error) {
	return s.revokeSessionBySignature(ctx, storage.OAuth2SessionTypeRefreshToken, signature)
}

// RevokeRefreshToken revokes a refresh token as specified in: https://datatracker.ietf.org/doc/html/rfc7009#section-2.1
// If the particular token is a refresh token and the authorization server supports the revocation of access tokens,
// then the authorization server SHOULD also invalidate all access tokens based on the same authorization grant (see Implementation Note).
// This implements a portion of oauth2.TokenRevocationStorage.
func (s *Store) RevokeRefreshToken(ctx context.Context, requestID string) (err error) {
	return errStorage(s.provider.DeactivateOAuth2SessionByRequestID(ctx, storage.OAuth2SessionTypeRefreshToken, requestID))
}

// UpdateRefreshTokenSession replaces the request stored for the given refresh token signature while the refresh token
// stays valid, keeping its state and the access token signature it is paired with.
// This implements a portion of oauth2.RefreshTokenStorage.
func (s *Store) UpdateRefreshTokenSession(ctx context.Context, signature string, request oauthelia2.Requester) (err error) {
	var session *model.OAuth2Session

	if session, err = model.NewOAuth2SessionFromRequest(signature, request); err != nil {
		return err
	}

	guardRefreshTokenMode(session)

	if err = s.provider.UpdateOAuth2RefreshTokenSessionRequest(ctx, *session); errors.Is(err, storage.ErrNoRowsAffected) {
		return oauthelia2.ErrNotFound
	}

	return errStorage(err)
}

// RotateRefreshToken deactivates the refresh token being exchanged and revokes the access token that was issued
// alongside it, so a rotated pair cannot outlive the rotation. It returns the oauthelia2.ErrNotFound error when the
// refresh token does not exist, and the oauthelia2.ErrInactiveToken error when it was already rotated or its grace
// period has ended, as this check is what makes a refresh token single use.
// This implements a portion of oauth2.RefreshTokenStorage.
func (s *Store) RotateRefreshToken(ctx context.Context, requestID string, signature string) (err error) {
	var state *model.OAuth2RefreshTokenSessionState

	if state, err = s.loadRefreshTokenSessionState(ctx, signature); err != nil {
		return err
	}

	if state.IsGraceExpired(storeNow(ctx)) {
		return oauthelia2.ErrInactiveToken
	}

	if err = s.provider.DeactivateOAuth2Session(ctx, storage.OAuth2SessionTypeRefreshToken, signature); err != nil {
		if errors.Is(err, storage.ErrNoRowsAffected) {
			return oauthelia2.ErrInactiveToken
		}

		return errStorage(err)
	}

	if err = s.revokeRefreshTokenAccessToken(ctx, requestID, state.AccessSignature); err != nil {
		return err
	}

	return s.RevokeRefreshToken(ctx, requestID)
}

// RotateRefreshTokenWithGracePeriod rotates the refresh token being exchanged as RotateRefreshToken does, except the
// refresh token stays redeemable until the given deadline. The first rotation records the deadline and revokes the
// access token issued alongside the refresh token; a later rotation before the recorded deadline succeeds without
// replacing it. Only that access token is revoked, as every refresh token issued by a redemption within the grace
// period shares the request ID. It returns the oauthelia2.ErrNotFound error when the refresh token does not exist, and
// the oauthelia2.ErrInactiveToken error when it was deactivated, revoked, or its grace period has ended.
// This implements oauth2.RefreshTokenGracePeriodStorage.
func (s *Store) RotateRefreshTokenWithGracePeriod(ctx context.Context, requestID string, signature string, deadline time.Time) (err error) {
	var state *model.OAuth2RefreshTokenSessionState

	if state, err = s.loadRefreshTokenSessionState(ctx, signature); err != nil {
		return err
	}

	if !state.GraceDeadline.Valid && state.Active && !state.Revoked {
		switch err = s.provider.UpdateOAuth2RefreshTokenSessionGraceDeadline(ctx, signature, deadline); {
		case err == nil:
			return s.revokeRefreshTokenAccessToken(ctx, requestID, state.AccessSignature)
		case errors.Is(err, storage.ErrNoRowsAffected):
			if state, err = s.loadRefreshTokenSessionState(ctx, signature); err != nil {
				return err
			}
		default:
			return errStorage(err)
		}
	}

	if !state.Active || state.Revoked || !state.GraceDeadline.Valid || state.IsGraceExpired(storeNow(ctx)) {
		return oauthelia2.ErrInactiveToken
	}

	logging.Logger().WithFields(map[string]any{"request_id": requestID, "grace_deadline": state.GraceDeadline.Time}).Debug("Refresh token redeemed again within its grace period")

	return nil
}

// CreateClient is not implemented as this Authorization Server registers clients from its configuration rather than
// through RFC 7591 Dynamic Client Registration.
// This implements a portion of oauthelia2.ClientRegistrationManager.
func (s *Store) CreateClient(ctx context.Context, client oauthelia2.Client) (err error) {
	return errClientRegistrationNotSupported
}

// UpdateClient is not implemented as this Authorization Server registers clients from its configuration rather than
// through RFC 7592 Dynamic Client Registration Management.
// This implements a portion of oauthelia2.ClientRegistrationManager.
func (s *Store) UpdateClient(ctx context.Context, id string, client oauthelia2.Client) (err error) {
	return errClientRegistrationNotSupported
}

// DeleteClient is not implemented as this Authorization Server registers clients from its configuration rather than
// through RFC 7592 Dynamic Client Registration Management.
// This implements a portion of oauthelia2.ClientRegistrationManager.
func (s *Store) DeleteClient(ctx context.Context, id string) (err error) {
	return errClientRegistrationNotSupported
}

// GetRefreshTokenSession gets the authorization request for a given refresh token. It returns the oauthelia2.ErrNotFound
// error when no session exists for the refresh token, and the request along with the oauthelia2.ErrInactiveToken error
// when the refresh token was rotated or revoked, so the reuse of the refresh token revokes the grant.
// This implements a portion of oauth2.RefreshTokenStorage.
func (s *Store) GetRefreshTokenSession(ctx context.Context, signature string, session oauthelia2.Session) (request oauthelia2.Requester, err error) {
	return s.loadRequesterBySignature(ctx, storage.OAuth2SessionTypeRefreshToken, signature, session)
}

// CreatePKCERequestSession stores the authorization request for a given PKCE request.
// This implements a portion of pkce.PKCERequestStorage.
func (s *Store) CreatePKCERequestSession(ctx context.Context, signature string, request oauthelia2.Requester) (err error) {
	return s.saveSession(ctx, storage.OAuth2SessionTypePKCEChallenge, signature, request)
}

// DeletePKCERequestSession marks the authorization request for a given PKCE request as deleted.
// This implements a portion of pkce.PKCERequestStorage.
func (s *Store) DeletePKCERequestSession(ctx context.Context, signature string) (err error) {
	return s.revokeSessionBySignature(ctx, storage.OAuth2SessionTypePKCEChallenge, signature)
}

// GetPKCERequestSession gets the authorization request for a given PKCE request. It returns the oauthelia2.ErrNotFound
// error when no session exists for the signature, including when the session was deleted or revoked.
// This implements a portion of pkce.PKCERequestStorage.
func (s *Store) GetPKCERequestSession(ctx context.Context, signature string, session oauthelia2.Session) (requester oauthelia2.Requester, err error) {
	return s.loadUnconsumedRequesterBySignature(ctx, storage.OAuth2SessionTypePKCEChallenge, signature, session)
}

// SetPKCEChallengeUsed atomically records that the client used the 'code_challenge' in an accepted authorization
// request until expiresAt. It returns the oauthelia2.ErrPKCEChallengeReused error when the client already used the
// challenge and that record has not expired.
// This implements a portion of pkce.Storage.
func (s *Store) SetPKCEChallengeUsed(ctx context.Context, clientID, challenge string, expiresAt time.Time) (err error) {
	return s.setRequestReplay(ctx, model.OAuth2RequestReplayTypePKCEChallenge, clientID, challenge, expiresAt, oauthelia2.ErrPKCEChallengeReused)
}

// SetOpenIDConnectNonceUsed atomically records that the client used the 'nonce' in an accepted authentication request
// until expiresAt. It returns the oauthelia2.ErrOpenIDConnectNonceReused error when the client already used the nonce
// and that record has not expired.
// This implements a portion of openid.OpenIDConnectRequestStorage.
func (s *Store) SetOpenIDConnectNonceUsed(ctx context.Context, clientID, nonce string, expiresAt time.Time) (err error) {
	return s.setRequestReplay(ctx, model.OAuth2RequestReplayTypeOpenIDConnectNonce, clientID, nonce, expiresAt, oauthelia2.ErrOpenIDConnectNonceReused)
}

// CreateOpenIDConnectSession creates an OpenID Connect 1.0 connect session for a given authorize code.
// This is relevant for explicit OpenID Connect 1.0 flow.
// This implements a portion of openid.OpenIDConnectRequestStorage.
func (s *Store) CreateOpenIDConnectSession(ctx context.Context, authorizeCode string, request oauthelia2.Requester) (err error) {
	return s.saveSession(ctx, storage.OAuth2SessionTypeOpenIDConnect, authorizeCode, request)
}

// DeleteOpenIDConnectSession just implements the method required by fosite even though it's unused.
// This implements a portion of openid.OpenIDConnectRequestStorage.
func (s *Store) DeleteOpenIDConnectSession(ctx context.Context, authorizeCode string) (err error) {
	return s.revokeSessionBySignature(ctx, storage.OAuth2SessionTypeOpenIDConnect, authorizeCode)
}

// GetOpenIDConnectSession returns error:
// - nil if a session was found,
// - ErrNoSessionFound if no session was found, including when the session was deleted or revoked,
// - or an arbitrary error if an error occurred.
// This implements a portion of openid.OpenIDConnectRequestStorage.
func (s *Store) GetOpenIDConnectSession(ctx context.Context, authorizeCode string, request oauthelia2.Requester) (r oauthelia2.Requester, err error) {
	return s.loadUnconsumedRequesterBySignature(ctx, storage.OAuth2SessionTypeOpenIDConnect, authorizeCode, request.GetSession())
}

// CreateDeviceCodeSession implements the oauth2.DeviceCodeStorage interface. It returns the
// oauthelia2.ErrDuplicateUserCode error when the user code is already in use.
func (s *Store) CreateDeviceCodeSession(ctx context.Context, signature string, request oauthelia2.DeviceAuthorizeRequester) (err error) {
	session, err := model.NewOAuth2DeviceCodeSessionFromRequest(request)
	if err != nil {
		return err
	}

	if err = s.provider.SaveOAuth2DeviceCodeSession(ctx, session); err != nil && storage.IsUniqueConstraintViolation(err) {
		return oauthelia2.ErrDuplicateUserCode
	}

	return errStorage(err)
}

// UpdateDeviceCodeSession implements the oauth2.DeviceCodeStorage interface.
func (s *Store) UpdateDeviceCodeSession(ctx context.Context, signature string, request oauthelia2.DeviceAuthorizeRequester) (err error) {
	session, err := model.NewOAuth2DeviceCodeSessionFromRequest(request)
	if err != nil {
		return err
	}

	return errStorage(s.provider.UpdateOAuth2DeviceCodeSessionData(ctx, session))
}

// UpdateDeviceCodeSessionPolling records a poll of the token endpoint by writing only the polling state of the device
// code session, so a poll never overwrites the claim or decision recorded since the session was loaded. This implements
// rfc8628.PollStorage.
func (s *Store) UpdateDeviceCodeSessionPolling(ctx context.Context, signature string, request oauthelia2.DeviceAuthorizeRequester) (err error) {
	return errStorage(s.provider.UpdateOAuth2DeviceCodeSessionPolling(ctx, signature, request.GetLastChecked()))
}

// DecideDeviceCodeSession stores the device code session only while the stored session is undecided, checking and
// writing it in one atomic operation. It returns the oauthelia2.ErrDeviceAuthorizeDecided error when the stored
// session was already decided, and the oauthelia2.ErrNotFound error when no session is stored for the device code.
// This implements rfc8628.DecisionStorage.
func (s *Store) DecideDeviceCodeSession(ctx context.Context, signature string, request oauthelia2.DeviceAuthorizeRequester) (err error) {
	session, err := model.NewOAuth2DeviceCodeSessionFromRequest(request)
	if err != nil {
		return err
	}

	if err = s.provider.DecideOAuth2DeviceCodeSession(ctx, session); !errors.Is(err, storage.ErrNoRowsAffected) {
		return errStorage(err)
	}

	if _, err = s.provider.LoadOAuth2DeviceCodeSession(ctx, signature); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return oauthelia2.ErrNotFound
		}

		return errStorage(err)
	}

	return oauthelia2.ErrDeviceAuthorizeDecided
}

// GetDeviceCodeSession implements the oauth2.DeviceCodeStorage interface. If the device code has been invalidated
// it returns the request along with the oauthelia2.ErrInvalidatedDeviceCode error.
func (s *Store) GetDeviceCodeSession(ctx context.Context, signature string, session oauthelia2.Session) (request oauthelia2.DeviceAuthorizeRequester, err error) {
	data, err := s.provider.LoadOAuth2DeviceCodeSession(ctx, signature)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, oauthelia2.ErrNotFound
		}

		return nil, errStorage(err)
	}

	return s.toDeviceCodeRequest(ctx, data, session)
}

// InvalidateDeviceCodeSession implements the oauth2.DeviceCodeStorage interface. It returns the
// oauthelia2.ErrInvalidatedDeviceCode error when the device code was already invalidated.
func (s *Store) InvalidateDeviceCodeSession(ctx context.Context, signature string) (err error) {
	if err = s.provider.DeactivateOAuth2Session(ctx, storage.OAuth2SessionTypeDeviceAuthorizeCode, signature); errors.Is(err, storage.ErrNoRowsAffected) {
		return oauthelia2.ErrInvalidatedDeviceCode
	}

	return errStorage(err)
}

// GetDeviceCodeSessionByUserCode implements the oauth2.DeviceCodeStorage interface. It returns the
// oauthelia2.ErrNotFound error when no session exists for the user code, and the request along with the
// oauthelia2.ErrInvalidatedDeviceCode error when its device code has been invalidated.
func (s *Store) GetDeviceCodeSessionByUserCode(ctx context.Context, signature string, session oauthelia2.Session) (request oauthelia2.DeviceAuthorizeRequester, err error) {
	data, err := s.provider.LoadOAuth2DeviceCodeSessionByUserCode(ctx, signature)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, oauthelia2.ErrNotFound
		}

		return nil, errStorage(err)
	}

	return s.toDeviceCodeRequest(ctx, data, session)
}

func (s *Store) toDeviceCodeRequest(ctx context.Context, data *model.OAuth2DeviceCodeSession, session oauthelia2.Session) (request oauthelia2.DeviceAuthorizeRequester, err error) {
	if session == nil {
		session = NewSession()
	}

	if request, err = data.ToRequest(ctx, session, s); err != nil {
		return nil, err
	}

	restoreClaimsRequest(request)

	if !data.Active {
		return request, oauthelia2.ErrInvalidatedDeviceCode
	}

	if err = s.checkSessionEnded(ctx, data.SessionID); err != nil {
		return nil, err
	}

	return request, nil
}

// CreatePARSession stores the pushed authorization request context. The requestURI is used to derive the key.
// This implements a portion of oauthelia2.PARStorage.
func (s *Store) CreatePARSession(ctx context.Context, requestURI string, request oauthelia2.AuthorizeRequester) (err error) {
	var par *model.OAuth2PushedAuthorizationSession

	if par, err = model.NewOAuth2PushedAuthorizationSession(requestURI, request); err != nil {
		return err
	}

	return errStorage(s.provider.SaveOAuth2PushedAuthorizationSession(ctx, *par))
}

// GetPARSession gets the push authorization request context. The caller is expected to merge the AuthorizeRequest.
// This implements a portion of oauthelia2.PARStorage.
func (s *Store) GetPARSession(ctx context.Context, requestURI string) (request oauthelia2.AuthorizeRequester, err error) {
	var par *model.OAuth2PushedAuthorizationSession

	if par, err = s.provider.LoadOAuth2PushedAuthorizationSession(ctx, requestURI); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, oauthelia2.ErrNotFound.WithHint("The requested PAR session was not found, was expired, or was otherwise invalid.")
		}

		if storage.IsSerializationFailure(err) {
			return nil, errStorage(err)
		}

		return nil, oauthelia2.ErrServerError.WithWrap(err).WithHintf("Error occurred retrieving the PAR session from storage: %v", err)
	}

	if par.Revoked {
		return nil, oauthelia2.ErrNotFound.WithHint("The requested PAR session was not found, was expired, or was otherwise invalid.")
	}

	return par.ToAuthorizeRequest(ctx, NewSession(), s)
}

// DeletePARSession deletes the context.
// This implements a portion of oauthelia2.PARStorage.
func (s *Store) DeletePARSession(ctx context.Context, requestURI string) (err error) {
	if err = s.provider.RevokeOAuth2PushedAuthorizationSession(ctx, requestURI); errors.Is(err, storage.ErrNoRowsAffected) {
		return oauthelia2.ErrNotFound.WithHint("The requested PAR session was not found, was expired, or was otherwise invalid.")
	}

	return errStorage(err)
}

// CheckAndSetDPoPProofUsed atomically determines if a DPoP proof has already been used and has not yet expired and,
// when it has not, records it as used until exp. The record is keyed on the 'jti' claim, the JWK Thumbprint of the
// proof key, the HTTP method, and the normalized target URI. RFC 9449 Section 4.2 only requires a 'jti' to be unique
// in the context it is presented in, so keying on the 'jti' alone would reject a conforming client which reuses it
// against another endpoint, and the JWK Thumbprint gives each key holder its own 'jti' namespace so that one client
// cannot cause the proofs of another to be rejected as replays. The 'nonce' claim is excluded as it's validated before
// this record is written. This implements a portion of rfc9449.DPoPReplayStorage.
func (s *Store) CheckAndSetDPoPProofUsed(ctx context.Context, jti, jkt, _, htm, htu string, exp time.Time) (used bool, err error) {
	return s.provider.CheckAndSetOAuth2DPoPProofUsed(ctx, model.NewOAuth2DPoPProof(jti, jkt, htm, htu, exp), time.Now())
}

// CreateDPoPNonce persists a freshly issued DPoP nonce until exp.
// This implements a portion of rfc9449.DPoPNonceStorage.
func (s *Store) CreateDPoPNonce(ctx context.Context, nonce string, exp time.Time) (err error) {
	return s.provider.SaveOAuth2DPoPNonce(ctx, model.NewOAuth2DPoPNonce(nonce, exp))
}

// IsDPoPNonceValid determines if a DPoP nonce exists and has not expired.
// This implements a portion of rfc9449.DPoPNonceStorage.
func (s *Store) IsDPoPNonceValid(ctx context.Context, nonce string) (valid bool, err error) {
	var value *model.OAuth2DPoPNonce

	if value, err = s.provider.LoadOAuth2DPoPNonce(ctx, model.NewOAuth2DPoPNonceSignature(nonce)); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}

		return false, err
	}

	return value.ExpiresAt.After(time.Now()), nil
}

// SetTokenExchangeCustomJWTs implements the rfc8693.Storage interface. It is only reached via the
// rfc8693.CustomJWTTypeHandler, which Authelia does not register as the 'urn:ietf:params:oauth:token-type:jwt' token
// type is not supported. It is implemented solely to satisfy the interface embedded by the registered type handlers.
func (s *Store) SetTokenExchangeCustomJWTs(ctx context.Context, tokens []oauthelia2.TokenExchangeCustomJWT) (err error) {
	return oauthelia2.ErrInvalidRequest.WithHintf("The token type '%s' is not supported by this authorization server.", TokenTypeJWT)
}

// GetTxnTokenSubjectScopes implements the rfc8693.TxnTokenStorage interface. It returns the scopes the subject most
// recently consented to for the client, which are the most a Transaction Token may carry when it's issued for a subject
// token that carries no scope, such as an ID Token. No scopes are returned when the subject has no such consent, which
// refuses the request.
func (s *Store) GetTxnTokenSubjectScopes(ctx context.Context, client oauthelia2.Client, _, _, subject string, _ map[string]any) (scopes []string, err error) {
	if client == nil {
		return nil, nil
	}

	var id uuid.UUID

	if id, err = uuid.Parse(subject); err != nil {
		return nil, nil
	}

	var consent *model.OAuth2ConsentSession

	if consent, err = s.provider.LoadOAuth2ConsentSessionLatestGranted(ctx, client.GetID(), id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, err
	}

	return consent.GrantedScopes, nil
}

// GetSubjectForTokenExchange implements the rfc8693.Storage interface. It is only reached via the
// rfc8693.CustomJWTTypeHandler, which Authelia does not register as the 'urn:ietf:params:oauth:token-type:jwt' token
// type is not supported. It is implemented solely to satisfy the interface embedded by the registered type handlers.
func (s *Store) GetSubjectForTokenExchange(ctx context.Context, requester oauthelia2.Requester, subjectToken map[string]any) (sub string, err error) {
	return "", oauthelia2.ErrInvalidRequest.WithHintf("The token type '%s' is not supported by this authorization server.", TokenTypeJWT)
}

func (s *Store) loadRefreshTokenSessionState(ctx context.Context, signature string) (state *model.OAuth2RefreshTokenSessionState, err error) {
	if state, err = s.provider.LoadOAuth2RefreshTokenSessionState(ctx, signature); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, oauthelia2.ErrNotFound
		}

		return nil, errStorage(err)
	}

	return state, nil
}

func (s *Store) revokeRefreshTokenAccessToken(ctx context.Context, requestID, accessSignature string) (err error) {
	if accessSignature == "" {
		return s.RevokeAccessToken(ctx, requestID)
	}

	if err = s.provider.RevokeOAuth2Session(ctx, storage.OAuth2SessionTypeAccessToken, accessSignature); err != nil && !errors.Is(err, storage.ErrNoRowsAffected) {
		return errStorage(err)
	}

	return nil
}

func (s *Store) loadRequesterBySignature(ctx context.Context, sessionType storage.OAuth2SessionType, signature string, session oauthelia2.Session) (r oauthelia2.Requester, err error) {
	var (
		sessionModel *model.OAuth2Session
	)

	sessionModel, err = s.provider.LoadOAuth2Session(ctx, sessionType, signature)
	if err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil, oauthelia2.ErrNotFound
		default:
			return nil, errStorage(err)
		}
	}

	if r, err = sessionModel.ToRequest(ctx, session, s); err != nil {
		return nil, err
	}

	restoreClaimsRequest(r)

	if sessionType == storage.OAuth2SessionTypeRefreshToken && sessionModel.RefreshTokenMode != string(oauthelia2.RefreshTokenModeOffline) {
		if err = s.checkSessionEnded(ctx, sessionModel.SessionID); err != nil {
			return nil, err
		}
	}

	if !sessionModel.Active || sessionModel.Revoked || sessionModel.IsGraceExpired(storeNow(ctx)) {
		switch sessionType {
		case storage.OAuth2SessionTypeAuthorizeCode:
			return r, oauthelia2.ErrInvalidatedAuthorizeCode
		default:
			return r, oauthelia2.ErrInactiveToken
		}
	}

	if sessionType == storage.OAuth2SessionTypeAuthorizeCode {
		if err = s.checkSessionEnded(ctx, sessionModel.SessionID); err != nil {
			return nil, err
		}
	}

	return r, nil
}

func (s *Store) loadUnconsumedRequesterBySignature(ctx context.Context, sessionType storage.OAuth2SessionType, signature string, session oauthelia2.Session) (r oauthelia2.Requester, err error) {
	if r, err = s.loadRequesterBySignature(ctx, sessionType, signature, session); oauthelia2.IsOutermostError(err, oauthelia2.ErrInactiveToken) {
		return nil, oauthelia2.ErrNotFound
	}

	return r, err
}

func (s *Store) checkSessionEnded(ctx context.Context, sid sql.NullString) (err error) {
	if !sid.Valid || sid.String == "" {
		return nil
	}

	var ended bool

	if ended, err = s.provider.IsOAuth2SessionEnded(ctx, sid.String); err != nil {
		return errStorage(err)
	}

	if ended {
		return oauthelia2.ErrNotFound.WithDebug("The OpenID Connect session of the request has ended.")
	}

	return nil
}

func (s *Store) saveSession(ctx context.Context, sessionType storage.OAuth2SessionType, signature string, r oauthelia2.Requester) (err error) {
	var session *model.OAuth2Session

	if session, err = model.NewOAuth2SessionFromRequest(signature, r); err != nil {
		return err
	}

	return errStorage(s.provider.SaveOAuth2Session(ctx, sessionType, *session))
}

func storeNow(ctx context.Context) time.Time {
	if c, ok := ctx.(clockContext); ok {
		return c.GetClock().Now()
	}

	return time.Now()
}

func restoreClaimsRequest(requester oauthelia2.Requester) {
	r, ok := requester.(oauthelia2.ClaimsRequester)
	if !ok || r.GetClaims() != nil {
		return
	}

	if session, ok := requester.GetSession().(*Session); ok && session.ClaimRequests != nil {
		r.SetClaims(session.ClaimRequests.ToClaimsRequest())
	}
}

func (s *Store) setRequestReplay(ctx context.Context, replayType model.OAuth2RequestReplayType, clientID, value string, expiresAt time.Time, errReplay error) (err error) {
	if err = s.provider.SaveOAuth2RequestReplay(ctx, model.NewOAuth2RequestReplay(replayType, clientID, value, expiresAt)); errors.Is(err, storage.ErrNoRowsAffected) {
		return errReplay
	}

	return errStorage(err)
}

func (s *Store) revokeSessionBySignature(ctx context.Context, sessionType storage.OAuth2SessionType, signature string) (err error) {
	if err = s.provider.RevokeOAuth2Session(ctx, sessionType, signature); errors.Is(err, storage.ErrNoRowsAffected) {
		return oauthelia2.ErrNotFound
	}

	return errStorage(err)
}

func (s *Store) revokeSessionByRequestID(ctx context.Context, sessionType storage.OAuth2SessionType, requestID string) (err error) {
	if err = s.provider.RevokeOAuth2SessionByRequestID(ctx, sessionType, requestID); err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return oauthelia2.ErrNotFound
		default:
			return errStorage(err)
		}
	}

	return nil
}

func errStorage(err error) (e error) {
	if err == nil {
		return nil
	}

	if storage.IsSerializationFailure(err) {
		return fmt.Errorf("%w: %w", oauthelia2.ErrSerializationFailure, err)
	}

	return err
}

var (
	_ oauthelia2.PARStorage                 = (*Store)(nil)
	_ oauthelia2.ClientManager              = (*Store)(nil)
	_ ostorage.Transactional                = (*Store)(nil)
	_ oauth2.AuthorizeCodeStorage           = (*Store)(nil)
	_ oauth2.TokenRevocationStorage         = (*Store)(nil)
	_ oauth2.RefreshTokenGracePeriodStorage = (*Store)(nil)
	_ openid.OpenIDConnectRequestStorage    = (*Store)(nil)
	_ rfc8628.Storage                       = (*Store)(nil)
	_ rfc8628.DecisionStorage               = (*Store)(nil)
	_ rfc8628.PollStorage                   = (*Store)(nil)
	_ pkce.Storage                          = (*Store)(nil)
	_ rfc9449.Storage                       = (*Store)(nil)
	_ rfc8693.TxnTokenStorage               = (*Store)(nil)
)
