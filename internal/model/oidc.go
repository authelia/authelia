// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/utils"
)

// NewOAuth2ConsentSession creates a new OAuth2ConsentSession.
func NewOAuth2ConsentSession(expires time.Time, subject uuid.UUID, r oauthelia2.Requester) (consent *OAuth2ConsentSession, err error) {
	return NewOAuth2ConsentSessionWithForm(expires, subject, r, r.GetRequestForm())
}

// NewOAuth2ConsentSessionWithForm creates a new OAuth2ConsentSession with a custom form parameter.
func NewOAuth2ConsentSessionWithForm(expires time.Time, subject uuid.UUID, r oauthelia2.Requester, form url.Values) (consent *OAuth2ConsentSession, err error) {
	consent = &OAuth2ConsentSession{
		ClientID:          r.GetClient().GetID(),
		Subject:           NullUUID(subject),
		Form:              form.Encode(),
		RequestedAt:       r.GetRequestedAt(),
		ExpiresAt:         expires,
		RequestedScopes:   StringSlicePipeDelimited(r.GetRequestedScopes()),
		RequestedAudience: StringSlicePipeDelimited(r.GetRequestedAudience()),
		RequestedResource: StringSlicePipeDelimited(r.GetRequestedResource()),
		GrantedScopes:     StringSlicePipeDelimited(r.GetGrantedScopes()),
		GrantedAudience:   StringSlicePipeDelimited(r.GetGrantedAudience()),
		GrantedResource:   StringSlicePipeDelimited(r.GetGrantedResource()),
	}

	if consent.ChallengeID, err = uuid.NewRandom(); err != nil {
		return nil, err
	}

	return consent, nil
}

// NewOAuth2BlacklistedJTI creates a new OAuth2BlacklistedJTI for a JTI of a JWT issued by the given client.
func NewOAuth2BlacklistedJTI(clientID, jti string, exp time.Time) (jtiBlacklist OAuth2BlacklistedJTI) {
	return OAuth2BlacklistedJTI{
		ClientID:  clientID,
		Signature: NewOAuth2BlacklistedJTISignature(jti),
		ExpiresAt: exp,
	}
}

// NewOAuth2BlacklistedIssuerJTI creates a new OAuth2BlacklistedIssuerJTI for a JTI of a JWT issued by the given issuer.
func NewOAuth2BlacklistedIssuerJTI(issuer, jti string, exp time.Time) (jtiBlacklist OAuth2BlacklistedIssuerJTI) {
	return OAuth2BlacklistedIssuerJTI{
		Issuer:    issuer,
		Signature: NewOAuth2BlacklistedJTISignature(jti),
		ExpiresAt: exp,
	}
}

// NewOAuth2BlacklistedJTISignature returns the signature a JTI is stored with.
func NewOAuth2BlacklistedJTISignature(jti string) (signature string) {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(jti)))
}

// NewOAuth2RequestReplay creates a new OAuth2RequestReplay which records that a client used a value of the given type
// until the given expiry. The value is stored as a digest.
func NewOAuth2RequestReplay(replayType OAuth2RequestReplayType, clientID, value string, exp time.Time) (replay OAuth2RequestReplay) {
	return OAuth2RequestReplay{
		Type:      replayType,
		ClientID:  clientID,
		Signature: fmt.Sprintf("%x", sha256.Sum256([]byte(value))),
		ExpiresAt: exp,
	}
}

// NewOAuth2DPoPProofSignature creates the storage signature for an OAuth2.0 DPoP proof replay record. The record is keyed
// on the 'jti' claim within the context RFC 9449 Section 4.2 requires it to be unique in, being the JWK Thumbprint of the
// proof key, the HTTP method, and the normalized target URI. Each value is length prefixed before it's hashed so that no
// two distinct sets of values produce the same input, and the fixed length digest bounds the stored value regardless of
// the length of the target URI.
func NewOAuth2DPoPProofSignature(jti, jkt, htm, htu string) (signature string) {
	hash := sha256.New()

	var size [4]byte

	for _, value := range []string{jti, jkt, htm, htu} {
		binary.BigEndian.PutUint32(size[:], uint32(len(value))) //nolint:gosec // Values are bounded well below the maximum.

		hash.Write(size[:])
		hash.Write([]byte(value))
	}

	return hex.EncodeToString(hash.Sum(nil))
}

// NewOAuth2DPoPProof creates a new OAuth2DPoPProof.
func NewOAuth2DPoPProof(jti, jkt, htm, htu string, exp time.Time) (proof OAuth2DPoPProof) {
	return OAuth2DPoPProof{
		Signature: NewOAuth2DPoPProofSignature(jti, jkt, htm, htu),
		ExpiresAt: exp,
	}
}

// NewOAuth2DPoPNonceSignature creates the storage signature for an OAuth2.0 DPoP nonce.
func NewOAuth2DPoPNonceSignature(nonce string) (signature string) {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(nonce)))
}

// NewOAuth2DPoPNonce creates a new OAuth2DPoPNonce.
func NewOAuth2DPoPNonce(nonce string, exp time.Time) (n OAuth2DPoPNonce) {
	return OAuth2DPoPNonce{
		Signature: NewOAuth2DPoPNonceSignature(nonce),
		ExpiresAt: exp,
	}
}

// NewOAuth2SessionFromRequest creates a new OAuth2Session from a signature and oauthelia2.Requester.
func NewOAuth2SessionFromRequest(signature string, r oauthelia2.Requester) (session *OAuth2Session, err error) {
	if r == nil {
		return nil, fmt.Errorf("failed to create new *model.OAuth2Session: the oauthelia2.Requester was nil")
	}

	var (
		subject     sql.NullString
		s           OpenIDSession
		ok          bool
		sessionData []byte
	)

	s, ok = r.GetSession().(OpenIDSession)
	if !ok {
		return nil, fmt.Errorf("failed to create new *model.OAuth2Session: the session type OpenIDSession was expected but the type '%T' was used", r.GetSession())
	}

	subject = sql.NullString{String: s.GetStorageSubject()}

	subject.Valid = len(subject.String) > 0

	if sessionData, err = json.Marshal(s); err != nil {
		return nil, fmt.Errorf("failed to create new *model.OAuth2Session: an error was returned while attempting to marshal the session data to json: %w", err)
	}

	requested, granted := r.GetRequestedScopes(), r.GetGrantedScopes()

	if requested == nil {
		requested = oauthelia2.Arguments{}
	}

	if granted == nil {
		granted = oauthelia2.Arguments{}
	}

	var mode string

	if ms, ok := r.GetSession().(oauthelia2.RefreshTokenModeSession); ok {
		mode = string(ms.GetRefreshTokenMode())
	}

	return &OAuth2Session{
		ChallengeID:       s.GetChallengeID(),
		RequestID:         r.GetID(),
		ClientID:          r.GetClient().GetID(),
		SessionID:         NewNullString(s.GetSessionID()),
		Signature:         signature,
		RefreshTokenMode:  mode,
		RequestedAt:       r.GetRequestedAt(),
		Subject:           subject,
		RequestedScopes:   StringSlicePipeDelimited(requested),
		GrantedScopes:     StringSlicePipeDelimited(granted),
		RequestedAudience: StringSlicePipeDelimited(r.GetRequestedAudience()),
		RequestedResource: StringSlicePipeDelimited(r.GetRequestedResource()),
		GrantedAudience:   StringSlicePipeDelimited(r.GetGrantedAudience()),
		GrantedResource:   StringSlicePipeDelimited(r.GetGrantedResource()),
		Active:            true,
		Revoked:           false,
		Form:              r.GetRequestForm().Encode(),
		Session:           sessionData,
	}, nil
}

// NewOAuth2DeviceCodeSessionFromRequest creates a new OAuth2DeviceCodeSession from a signature and oauthelia2.Requester.
func NewOAuth2DeviceCodeSessionFromRequest(r oauthelia2.DeviceAuthorizeRequester) (session *OAuth2DeviceCodeSession, err error) {
	if r == nil {
		return nil, fmt.Errorf("failed to create new *model.OAuth2DeviceCodeSession: the oauthelia2.DeviceAuthorizeRequester was nil")
	}

	var (
		subject     sql.NullString
		s           OpenIDSession
		ok          bool
		sessionData []byte
	)

	s, ok = r.GetSession().(OpenIDSession)
	if !ok {
		return nil, fmt.Errorf("failed to create new *model.OAuth2DeviceCodeSession: the session type OpenIDSession was expected but the type '%T' was used", r.GetSession())
	}

	subject = sql.NullString{String: s.GetStorageSubject()}

	subject.Valid = len(subject.String) > 0

	if sessionData, err = json.Marshal(s); err != nil {
		return nil, fmt.Errorf("failed to create new *model.OAuth2DeviceCodeSession: an error was returned while attempting to marshal the session data to json: %w", err)
	}

	requested, granted := r.GetRequestedScopes(), r.GetGrantedScopes()

	if requested == nil {
		requested = oauthelia2.Arguments{}
	}

	if granted == nil {
		granted = oauthelia2.Arguments{}
	}

	return &OAuth2DeviceCodeSession{
		ChallengeID:       s.GetChallengeID(),
		RequestID:         r.GetID(),
		ClientID:          r.GetClient().GetID(),
		SessionID:         NewNullString(s.GetSessionID()),
		Signature:         r.GetDeviceCodeSignature(),
		UserCodeSignature: r.GetUserCodeSignature(),
		Status:            int(r.GetStatus()),
		Subject:           subject,
		RequestedAt:       r.GetRequestedAt(),
		CheckedAt:         r.GetLastChecked(),
		RequestedScopes:   StringSlicePipeDelimited(requested),
		GrantedScopes:     StringSlicePipeDelimited(granted),
		RequestedAudience: StringSlicePipeDelimited(r.GetRequestedAudience()),
		RequestedResource: StringSlicePipeDelimited(r.GetRequestedResource()),
		GrantedAudience:   StringSlicePipeDelimited(r.GetGrantedAudience()),
		GrantedResource:   StringSlicePipeDelimited(r.GetGrantedResource()),
		Active:            true,
		Revoked:           false,
		Form:              r.GetRequestForm().Encode(),
		Session:           sessionData,
	}, nil
}

// NewOAuth2PushedAuthorizationSession creates a new Pushed Authorization Request Context as a OAuth2PushedAuthorizationSession.
func NewOAuth2PushedAuthorizationSession(contextID string, r oauthelia2.AuthorizeRequester) (context *OAuth2PushedAuthorizationSession, err error) {
	var (
		s       OpenIDSession
		ok      bool
		req     *oauthelia2.AuthorizeRequest
		session []byte
	)

	if s, ok = r.GetSession().(OpenIDSession); !ok {
		return nil, fmt.Errorf("failed to create new PAR context: can't assert type '%T' to an *OAuth2Session", r.GetSession())
	}

	if session, err = json.Marshal(s); err != nil {
		return nil, err
	}

	var handled StringSlicePipeDelimited

	if req, ok = r.(*oauthelia2.AuthorizeRequest); ok {
		handled = StringSlicePipeDelimited(req.HandledResponseTypes)
	}

	return &OAuth2PushedAuthorizationSession{
		Signature:            contextID,
		RequestID:            r.GetID(),
		ClientID:             r.GetClient().GetID(),
		SessionID:            NewNullString(s.GetSessionID()),
		RequestedAt:          r.GetRequestedAt(),
		Scopes:               StringSlicePipeDelimited(r.GetRequestedScopes()),
		Audience:             StringSlicePipeDelimited(r.GetRequestedAudience()),
		Resource:             StringSlicePipeDelimited(r.GetRequestedResource()),
		HandledResponseTypes: handled,
		ResponseMode:         string(r.GetResponseMode()),
		DefaultResponseMode:  string(r.GetDefaultResponseMode()),
		Revoked:              false,
		Form:                 r.GetRequestForm().Encode(),
		Session:              session,
	}, nil
}

// OAuth2ConsentPreConfig stores information about an OAuth2.0 Pre-Configured Consent.
type OAuth2ConsentPreConfig struct {
	ID       int64     `db:"id"`
	ClientID string    `db:"client_id"`
	Subject  uuid.UUID `db:"subject"`

	CreatedAt time.Time    `db:"created_at"`
	ExpiresAt sql.NullTime `db:"expires_at"`

	Revoked bool `db:"revoked"`

	Scopes   StringSlicePipeDelimited `db:"scopes"`
	Audience StringSlicePipeDelimited `db:"audience"`
	Resource StringSlicePipeDelimited `db:"resource"`

	RequestedClaims sql.NullString           `db:"requested_claims"`
	SignatureClaims sql.NullString           `db:"signature_claims"`
	GrantedClaims   StringSlicePipeDelimited `db:"granted_claims"`

	DPoPJWKThumbprint sql.NullString `db:"dpop_jkt"`
}

// HasKeyBinding returns true if this consent pre-configuration covers binding the grant to the proof-of-possession key
// with the given JWK Thumbprint. An empty thumbprint means the request binds no key, which every pre-configuration
// covers. Otherwise the pre-configuration must have been granted for that same key, as OpenID Connect Key Binding 1.0
// Section 2.2 has the End-User consent to a key which was not previously bound to the client.
func (s *OAuth2ConsentPreConfig) HasKeyBinding(jkt string) (has bool) {
	return jkt == "" || (s.DPoPJWKThumbprint.Valid && s.DPoPJWKThumbprint.String == jkt)
}

// HasExactGrants returns true if the granted audience, resource and scopes of this consent
// pre-configuration matches exactly with another audience, resource and set of scopes.
func (s *OAuth2ConsentPreConfig) HasExactGrants(scopes, audience, resource []string) (has bool) {
	return s.HasExactGrantedScopes(scopes) && s.HasExactGrantedAudience(audience) && s.HasExactGrantedResource(resource)
}

// HasGrantsCovering returns true if the granted scopes, audience, and resource indicators of this consent
// pre-configuration each contain every value of the requested scopes, audience, and resource indicators respectively.
// The order of the values is not significant and an empty request is always covered.
func (s *OAuth2ConsentPreConfig) HasGrantsCovering(scopes, audience, resource []string) (has bool) {
	return utils.IsStringSliceContainsAll(scopes, s.Scopes) &&
		utils.IsStringSliceContainsAll(audience, s.Audience) &&
		utils.IsStringSliceContainsAll(resource, s.Resource)
}

// HasExactGrantedAudience returns true if the granted audience of this consent matches exactly with another audience.
func (s *OAuth2ConsentPreConfig) HasExactGrantedAudience(audience []string) (has bool) {
	return !utils.IsStringSlicesDifferent(s.Audience, audience)
}

// HasExactGrantedResource returns true if the granted resource indicators of this consent matches
// exactly with another set of resource indicators.
func (s *OAuth2ConsentPreConfig) HasExactGrantedResource(resource []string) (has bool) {
	return !utils.IsStringSlicesDifferent(s.Resource, resource)
}

// HasExactGrantedScopes returns true if the granted scopes of this consent matches exactly with another set of scopes.
func (s *OAuth2ConsentPreConfig) HasExactGrantedScopes(scopes []string) (has bool) {
	return !utils.IsStringSlicesDifferent(s.Scopes, scopes)
}

// HasClaimsSignature returns true if the requested claims signature of this consent matches exactly with another request.
func (s *OAuth2ConsentPreConfig) HasClaimsSignature(signature string) (has bool) {
	return (s.SignatureClaims.Valid || len(signature) == 0) && strings.EqualFold(signature, s.SignatureClaims.String)
}

// CanConsent returns true if this pre-configuration can still provide consent.
func (s *OAuth2ConsentPreConfig) CanConsent() bool {
	return s.CanConsentAt(time.Now())
}

// CanConsentAt returns true if this pre-configuration can still provide consent at a particular time.
func (s *OAuth2ConsentPreConfig) CanConsentAt(now time.Time) bool {
	return !s.Revoked && (!s.ExpiresAt.Valid || s.ExpiresAt.Time.After(now))
}

// OAuth2ConsentSession stores information about an OAuth2.0 Consent.
type OAuth2ConsentSession struct {
	ID          int           `db:"id"`
	ChallengeID uuid.UUID     `db:"challenge_id"`
	ClientID    string        `db:"client_id"`
	Subject     uuid.NullUUID `db:"subject"`
	Binding     string        `db:"binding"`

	Authorized bool `db:"authorized"`
	Granted    bool `db:"granted"`

	RequestedAt time.Time    `db:"requested_at"`
	ExpiresAt   time.Time    `db:"expires_at"`
	RespondedAt sql.NullTime `db:"responded_at"`

	Form string `db:"form_data"`

	RequestedScopes   StringSlicePipeDelimited `db:"requested_scopes"`
	GrantedScopes     StringSlicePipeDelimited `db:"granted_scopes"`
	RequestedAudience StringSlicePipeDelimited `db:"requested_audience"`
	GrantedAudience   StringSlicePipeDelimited `db:"granted_audience"`
	RequestedResource StringSlicePipeDelimited `db:"requested_resource"`
	GrantedResource   StringSlicePipeDelimited `db:"granted_resource"`
	GrantedClaims     StringSlicePipeDelimited `db:"granted_claims"`

	PreConfiguration sql.NullInt64 `db:"preconfiguration"`
}

// GetRequestedAt returns the requested at value.
func (s *OAuth2ConsentSession) GetRequestedAt() time.Time {
	return s.RequestedAt
}

// SetSubject sets the subject value.
func (s *OAuth2ConsentSession) SetSubject(subject uuid.UUID) {
	s.Subject = uuid.NullUUID{UUID: subject, Valid: subject != uuid.Nil}
}

// SetRespondedAt sets the responded at value.
func (s *OAuth2ConsentSession) SetRespondedAt(t time.Time, preconf int64) {
	s.RespondedAt = sql.NullTime{Time: t, Valid: true}

	if preconf > 0 {
		s.PreConfiguration = sql.NullInt64{Int64: preconf, Valid: true}
	}
}

// GrantScopes grants all of the requested scopes.
func (s *OAuth2ConsentSession) GrantScopes() {
	s.GrantedScopes = s.RequestedScopes
}

// GrantScope grants the specified scope.
func (s *OAuth2ConsentSession) GrantScope(scope string) {
	s.GrantedScopes = append(s.GrantedScopes, scope)
}

// GrantClaims grants the specified claims.
func (s *OAuth2ConsentSession) GrantClaims(claims []string) {
	if len(claims) == 0 {
		return
	}

	s.GrantedClaims = claims
}

// GrantAudience grants all of the requested audiences.
func (s *OAuth2ConsentSession) GrantAudience() {
	s.GrantedAudience = s.RequestedAudience
}

// GrantResource grants all of the requested resource indicators.
func (s *OAuth2ConsentSession) GrantResource() {
	s.GrantedResource = s.RequestedResource
}

// HasExactGrants returns true if the granted audience, resource and scopes of this consent matches
// exactly with another audience, resource and set of scopes.
func (s *OAuth2ConsentSession) HasExactGrants(scopes, audience, resource []string) (has bool) {
	return s.HasExactGrantedScopes(scopes) && s.HasExactGrantedAudience(audience) && s.HasExactGrantedResource(resource)
}

// HasExactGrantedAudience returns true if the granted audience of this consent matches exactly with another audience.
func (s *OAuth2ConsentSession) HasExactGrantedAudience(audience []string) (has bool) {
	return !utils.IsStringSlicesDifferent(s.GrantedAudience, audience)
}

// HasExactGrantedResource returns true if the granted resource indicators of this consent matches
// exactly with another set of resource indicators.
func (s *OAuth2ConsentSession) HasExactGrantedResource(resource []string) (has bool) {
	return !utils.IsStringSlicesDifferent(s.GrantedResource, resource)
}

// HasExactGrantedScopes returns true if the granted scopes of this consent matches exactly with another set of scopes.
func (s *OAuth2ConsentSession) HasExactGrantedScopes(scopes []string) (has bool) {
	return !utils.IsStringSlicesDifferent(s.GrantedScopes, scopes)
}

// Responded returns true if the user has responded to the consent session.
func (s *OAuth2ConsentSession) Responded() bool {
	return s.RespondedAt.Valid
}

// IsAuthorized returns true if the user has responded to the consent session and it was authorized.
func (s *OAuth2ConsentSession) IsAuthorized() bool {
	return s.Responded() && s.Authorized
}

// IsDenied returns true if the user has responded to the consent session and it was not authorized.
func (s *OAuth2ConsentSession) IsDenied() bool {
	return s.Responded() && !s.Authorized
}

// CanGrant returns true if the session can still grant a token. This is NOT indicative of if there is a user response
// to this consent request or if the user rejected the consent request.
func (s *OAuth2ConsentSession) CanGrant(now time.Time) bool {
	return !s.Granted && now.Before(s.ExpiresAt)
}

// GetForm returns the form.
func (s *OAuth2ConsentSession) GetForm() (form url.Values, err error) {
	return url.ParseQuery(s.Form)
}

// GetRequestedScopes returns the requested scopes.
func (s *OAuth2ConsentSession) GetRequestedScopes() []string {
	return s.RequestedScopes
}

// GetGrantedScopes returns the granted scopes.
func (s *OAuth2ConsentSession) GetGrantedScopes() []string {
	return s.GrantedScopes
}

// GetRequestedAudience returns the requested audience.
func (s *OAuth2ConsentSession) GetRequestedAudience() []string {
	return s.RequestedAudience
}

// GetGrantedAudience returns the granted audience.
func (s *OAuth2ConsentSession) GetGrantedAudience() []string {
	return s.GrantedAudience
}

// GetRequestedResource returns the requested resource.
func (s *OAuth2ConsentSession) GetRequestedResource() []string {
	return s.RequestedResource
}

// GetGrantedResource returns the granted resource.
func (s *OAuth2ConsentSession) GetGrantedResource() []string {
	return s.GrantedResource
}

// MatchesRequester returns an error if the requester is not a technical match for this OAuth2ConsentSession. The
// prefixPAR value must be the Pushed Authorization Request URI prefix as consent sessions generated for a Pushed
// Authorization Request only record the 'request_uri' and 'client_id' parameters, so only those parameters are
// compared for such sessions.
func (s *OAuth2ConsentSession) MatchesRequester(requester oauthelia2.Requester, prefixPAR string) (err error) {
	if s.ClientID != requester.GetClient().GetID() {
		return oauthelia2.ErrInvalidRequest.WithDebugf("The requested client id '%s' does not match the requested client id '%s' from the consent session.", requester.GetClient().GetID(), s.ClientID)
	}

	if !oauthelia2.Arguments(s.RequestedScopes).Matches(requester.GetRequestedScopes()...) {
		return oauthelia2.ErrInvalidRequest.WithDebugf("The requested scope '%s' does not match the requested scope '%s' from the consent session.", strings.Join(requester.GetRequestedScopes(), " "), strings.Join(s.RequestedScopes, " "))
	}

	if !oauthelia2.Arguments(s.RequestedAudience).Matches(requester.GetRequestedAudience()...) {
		return oauthelia2.ErrInvalidRequest.WithDebugf("The requested audience '%s' does not match the requested audience '%s' from the consent session.", strings.Join(requester.GetRequestedAudience(), " "), strings.Join(s.RequestedAudience, " "))
	}

	if !oauthelia2.Arguments(s.RequestedResource).Matches(requester.GetRequestedResource()...) {
		return oauthelia2.ErrInvalidRequest.WithDebugf("The requested resource '%s' does not match the requested resource '%s' from the consent session.", strings.Join(requester.GetRequestedResource(), " "), strings.Join(s.RequestedResource, " "))
	}

	var form url.Values

	if form, err = s.GetForm(); err != nil {
		return oauthelia2.ErrServerError.WithDebugf("Error occurred parsing the consent request form. %v", err)
	}

	if requestURI := form.Get(formParameterRequestURI); len(prefixPAR) != 0 && strings.HasPrefix(requestURI, prefixPAR) {
		if requestURI != requester.GetRequestForm().Get(formParameterRequestURI) {
			return oauthelia2.ErrInvalidRequest.WithDebugf("The requested request uri '%s' does not match the requested request uri '%s' from the consent session.", requester.GetRequestForm().Get(formParameterRequestURI), requestURI)
		}

		return nil
	}

	if form.Get(formParameterNonce) != requester.GetRequestForm().Get(formParameterNonce) {
		return oauthelia2.ErrInvalidRequest.WithDebugf("The requested nonce does not match the requested nonce from the consent session.")
	}

	if form.Get(formParameterState) != requester.GetRequestForm().Get(formParameterState) {
		return oauthelia2.ErrInvalidRequest.WithDebugf("The requested state does not match the requested state from the consent session.")
	}

	if form.Get(formParameterDPoPJKT) != requester.GetRequestForm().Get(formParameterDPoPJKT) {
		return oauthelia2.ErrInvalidRequest.WithDebugf("The requested dpop_jkt does not match the requested dpop_jkt from the consent session.")
	}

	return nil
}

// OAuth2BlacklistedJTI represents a blacklisted JTI used with OAuth2.0.
type OAuth2BlacklistedJTI struct {
	ID        int       `db:"id"`
	ClientID  string    `db:"client_id"`
	Signature string    `db:"signature"`
	ExpiresAt time.Time `db:"expires_at"`
}

// GetExpiresAt returns the time the blacklisted JTI expires.
func (j *OAuth2BlacklistedJTI) GetExpiresAt() time.Time {
	return j.ExpiresAt
}

// OAuth2BlacklistedIssuerJTI represents a blacklisted JTI of a trusted issuer used with OAuth2.0.
type OAuth2BlacklistedIssuerJTI struct {
	ID        int       `db:"id"`
	Issuer    string    `db:"issuer"`
	Signature string    `db:"signature"`
	ExpiresAt time.Time `db:"expires_at"`
}

// GetExpiresAt returns the time the blacklisted JTI expires.
func (j *OAuth2BlacklistedIssuerJTI) GetExpiresAt() time.Time {
	return j.ExpiresAt
}

const (
	// OAuth2DeviceCodeStatusNew is the stored status of a device code session no end user has acted on.
	OAuth2DeviceCodeStatusNew = int(oauthelia2.DeviceAuthorizeStatusNew)

	// OAuth2DeviceCodeStatusClaimed is the stored status of a device code session whose user code an end user has
	// entered but not yet approved or denied.
	OAuth2DeviceCodeStatusClaimed = int(oauthelia2.DeviceAuthorizeStatusClaimed)

	// OAuth2DeviceCodeStatusDenied is the stored status of a device code session an end user has denied.
	OAuth2DeviceCodeStatusDenied = int(oauthelia2.DeviceAuthorizeStatusDenied)
)

// OAuth2RequestReplayType is the type of value an OAuth2RequestReplay records.
type OAuth2RequestReplayType string

const (
	// OAuth2RequestReplayTypePKCEChallenge records a PKCE 'code_challenge'.
	OAuth2RequestReplayTypePKCEChallenge OAuth2RequestReplayType = "pkce_challenge"

	// OAuth2RequestReplayTypeOpenIDConnectNonce records an OpenID Connect 'nonce'.
	OAuth2RequestReplayTypeOpenIDConnectNonce OAuth2RequestReplayType = "openid_connect_nonce"
)

// OAuth2RequestReplay represents a value of an authorization request a client may only use once until it expires.
type OAuth2RequestReplay struct {
	ID        int                     `db:"id"`
	Type      OAuth2RequestReplayType `db:"type"`
	ClientID  string                  `db:"client_id"`
	Signature string                  `db:"signature"`
	ExpiresAt time.Time               `db:"expires_at"`
}

// OAuth2DPoPProof represents an OAuth2.0 DPoP proof replay record.
type OAuth2DPoPProof struct {
	ID        int       `db:"id"`
	Signature string    `db:"signature"`
	ExpiresAt time.Time `db:"expires_at"`
}

// OAuth2DPoPNonce represents a server provided OAuth2.0 DPoP nonce.
type OAuth2DPoPNonce struct {
	ID        int       `db:"id"`
	Signature string    `db:"signature"`
	ExpiresAt time.Time `db:"expires_at"`
}

// OAuth2Session represents a OAuth2.0 session.
type OAuth2Session struct {
	ID                int                      `db:"id"`
	ChallengeID       uuid.NullUUID            `db:"challenge_id"`
	RequestID         string                   `db:"request_id"`
	ClientID          string                   `db:"client_id"`
	SessionID         sql.NullString           `db:"session_id"`
	Signature         string                   `db:"signature"`
	AccessSignature   string                   `db:"access_signature"`
	RefreshTokenMode  string                   `db:"refresh_token_mode"`
	RequestedAt       time.Time                `db:"requested_at"`
	Subject           sql.NullString           `db:"subject"`
	RequestedScopes   StringSlicePipeDelimited `db:"requested_scopes"`
	GrantedScopes     StringSlicePipeDelimited `db:"granted_scopes"`
	RequestedAudience StringSlicePipeDelimited `db:"requested_audience"`
	GrantedAudience   StringSlicePipeDelimited `db:"granted_audience"`
	RequestedResource StringSlicePipeDelimited `db:"requested_resource"`
	GrantedResource   StringSlicePipeDelimited `db:"granted_resource"`
	Active            bool                     `db:"active"`
	Revoked           bool                     `db:"revoked"`
	GraceDeadline     sql.NullTime             `db:"grace_deadline"`
	Form              string                   `db:"form_data"`
	Session           []byte                   `db:"session_data"`
}

// OAuth2RefreshTokenSessionState is the state of a refresh token session which decides whether it may be rotated.
type OAuth2RefreshTokenSessionState struct {
	AccessSignature string       `db:"access_signature"`
	Active          bool         `db:"active"`
	Revoked         bool         `db:"revoked"`
	GraceDeadline   sql.NullTime `db:"grace_deadline"`
}

// IsGraceExpired returns true if a grace period deadline is recorded and has passed at the given time.
func (s *OAuth2RefreshTokenSessionState) IsGraceExpired(now time.Time) bool {
	return isGraceExpired(s.GraceDeadline, now)
}

// IsGraceExpired returns true if a grace period deadline is recorded and has passed at the given time.
func (s *OAuth2Session) IsGraceExpired(now time.Time) bool {
	return isGraceExpired(s.GraceDeadline, now)
}

func isGraceExpired(deadline sql.NullTime, now time.Time) bool {
	return deadline.Valid && !now.Before(deadline.Time)
}

// SetSubject implements an interface required for RFC7523.
func (s *OAuth2Session) SetSubject(subject string) {
	s.Subject = sql.NullString{String: subject, Valid: len(subject) > 0}
}

// ToRequest converts an OAuth2Session into a oauthelia2.Request given a oauthelia2.Session and oauthelia2.Storage.
func (s *OAuth2Session) ToRequest(ctx context.Context, session oauthelia2.Session, store oauthelia2.Storage) (request *oauthelia2.Request, err error) {
	if s == nil {
		return nil, fmt.Errorf("error occurred while mapping OAuth 2.0 Session back to a Request: the OAuth 2.0 Session is nil")
	}

	sessionData := s.Session

	if session != nil {
		if err = json.Unmarshal(sessionData, session); err != nil {
			return nil, fmt.Errorf("error occurred while mapping OAuth 2.0 Session back to a Request while trying to unmarshal the JSON session data: %w", err)
		}
	}

	client, err := store.GetClient(ctx, s.ClientID)
	if err != nil {
		return nil, newClientLookupError("error occurred while mapping OAuth 2.0 Session back to a Request while trying to lookup the registered client", err)
	}

	values, err := url.ParseQuery(s.Form)
	if err != nil {
		return nil, fmt.Errorf("error occurred while mapping OAuth 2.0 Session back to a Request while trying to parse the original form: %w", err)
	}

	return &oauthelia2.Request{
		ID:                s.RequestID,
		RequestedAt:       s.RequestedAt,
		Client:            client,
		RequestedScope:    oauthelia2.Arguments(s.RequestedScopes),
		GrantedScope:      oauthelia2.Arguments(s.GrantedScopes),
		RequestedAudience: oauthelia2.Arguments(s.RequestedAudience),
		GrantedAudience:   oauthelia2.Arguments(s.GrantedAudience),
		RequestedResource: oauthelia2.Arguments(s.RequestedResource),
		GrantedResource:   oauthelia2.Arguments(s.GrantedResource),
		Form:              values,
		Session:           session,
	}, nil
}

// OAuth2DeviceCodeSession stores the Device Code Grant information.
type OAuth2DeviceCodeSession struct {
	ID                int                      `db:"id"`
	ChallengeID       uuid.NullUUID            `db:"challenge_id"`
	RequestID         string                   `db:"request_id"`
	ClientID          string                   `db:"client_id"`
	SessionID         sql.NullString           `db:"session_id"`
	Signature         string                   `db:"signature"`
	UserCodeSignature string                   `db:"user_code_signature"`
	Status            int                      `db:"status"`
	Subject           sql.NullString           `db:"subject"`
	RequestedAt       time.Time                `db:"requested_at"`
	CheckedAt         time.Time                `db:"checked_at"`
	RequestedScopes   StringSlicePipeDelimited `db:"requested_scopes"`
	GrantedScopes     StringSlicePipeDelimited `db:"granted_scopes"`
	RequestedAudience StringSlicePipeDelimited `db:"requested_audience"`
	GrantedAudience   StringSlicePipeDelimited `db:"granted_audience"`
	RequestedResource StringSlicePipeDelimited `db:"requested_resource"`
	GrantedResource   StringSlicePipeDelimited `db:"granted_resource"`
	Active            bool                     `db:"active"`
	Revoked           bool                     `db:"revoked"`
	Form              string                   `db:"form_data"`
	Session           []byte                   `db:"session_data"`
}

// GetRequestedAt returns the requested at value.
func (s *OAuth2DeviceCodeSession) GetRequestedAt() time.Time {
	return s.RequestedAt
}

// GetForm returns the form.
func (s *OAuth2DeviceCodeSession) GetForm() (form url.Values, err error) {
	return url.ParseQuery(s.Form)
}

// GetRequestedScopes returns the requested scopes.
func (s *OAuth2DeviceCodeSession) GetRequestedScopes() []string {
	return s.RequestedScopes
}

// GetGrantedScopes returns the granted scopes.
func (s *OAuth2DeviceCodeSession) GetGrantedScopes() []string {
	return s.GrantedScopes
}

// GetRequestedAudience returns the requested audience.
func (s *OAuth2DeviceCodeSession) GetRequestedAudience() []string {
	return s.RequestedAudience
}

// GetGrantedAudience returns the granted audience.
func (s *OAuth2DeviceCodeSession) GetGrantedAudience() []string {
	return s.GrantedAudience
}

// GetRequestedResource returns the requested resource.
func (s *OAuth2DeviceCodeSession) GetRequestedResource() []string {
	return s.RequestedResource
}

// GetGrantedResource returns the granted resource.
func (s *OAuth2DeviceCodeSession) GetGrantedResource() []string {
	return s.GrantedResource
}

// ToRequest converts an OAuth2Session into a oauthelia2.Request given an oauthelia2.Session and oauthelia2.Storage.
func (s *OAuth2DeviceCodeSession) ToRequest(ctx context.Context, session oauthelia2.Session, store oauthelia2.Storage) (request *oauthelia2.DeviceAuthorizeRequest, err error) {
	sessionData := s.Session

	if session != nil {
		if err = json.Unmarshal(sessionData, session); err != nil {
			return nil, fmt.Errorf("error occurred while mapping OAuth 2.0 Session back to a DeviceAuthorizeRequest while trying to unmarshal the JSON session data: %w", err)
		}
	}

	client, err := store.GetClient(ctx, s.ClientID)
	if err != nil {
		return nil, newClientLookupError("error occurred while mapping OAuth 2.0 Session back to a DeviceAuthorizeRequest while trying to lookup the registered client", err)
	}

	values, err := url.ParseQuery(s.Form)
	if err != nil {
		return nil, fmt.Errorf("error occurred while mapping OAuth 2.0 Session back to a DeviceAuthorizeRequest while trying to parse the original form: %w", err)
	}

	request = &oauthelia2.DeviceAuthorizeRequest{
		Request: oauthelia2.Request{
			ID:                s.RequestID,
			RequestedAt:       s.RequestedAt,
			Client:            client,
			RequestedScope:    oauthelia2.Arguments(s.RequestedScopes),
			GrantedScope:      oauthelia2.Arguments(s.GrantedScopes),
			RequestedAudience: oauthelia2.Arguments(s.RequestedAudience),
			GrantedAudience:   oauthelia2.Arguments(s.GrantedAudience),
			RequestedResource: oauthelia2.Arguments(s.RequestedResource),
			GrantedResource:   oauthelia2.Arguments(s.GrantedResource),
			Form:              values,
			Session:           session,
		},
		DeviceCodeSignature: s.Signature,
		UserCodeSignature:   s.UserCodeSignature,
		Status:              oauthelia2.DeviceAuthorizeStatus(s.Status),
		LastChecked:         s.CheckedAt,
	}

	return request, nil
}

// OAuth2PushedAuthorizationSession holds relevant information about a Pushed Authorization Request in order to process the authorization.
type OAuth2PushedAuthorizationSession struct {
	ID                   int                      `db:"id"`
	Signature            string                   `db:"signature"`
	RequestID            string                   `db:"request_id"`
	ClientID             string                   `db:"client_id"`
	SessionID            sql.NullString           `db:"session_id"`
	RequestedAt          time.Time                `db:"requested_at"`
	Scopes               StringSlicePipeDelimited `db:"scopes"`
	Audience             StringSlicePipeDelimited `db:"audience"`
	Resource             StringSlicePipeDelimited `db:"resource"`
	HandledResponseTypes StringSlicePipeDelimited `db:"handled_response_types"`
	ResponseMode         string                   `db:"response_mode"`
	DefaultResponseMode  string                   `db:"response_mode_default"`
	Revoked              bool                     `db:"revoked"`
	Form                 string                   `db:"form_data"`
	Session              []byte                   `db:"session_data"`
}

// ToAuthorizeRequest returns the *oauthelia2.AuthorizeRequest this session was created from.
func (par *OAuth2PushedAuthorizationSession) ToAuthorizeRequest(ctx context.Context, session oauthelia2.Session, store oauthelia2.Storage) (request *oauthelia2.AuthorizeRequest, err error) {
	if session != nil {
		if err = json.Unmarshal(par.Session, session); err != nil {
			return nil, fmt.Errorf("error occurred while mapping PAR context back to an Authorize Request while trying to unmarshal the JSON session data: %w", err)
		}
	}

	var (
		client oauthelia2.Client
		form   url.Values
	)

	if client, err = store.GetClient(ctx, par.ClientID); err != nil {
		return nil, newClientLookupError("error occurred while mapping PAR context back to an Authorize Request while trying to lookup the registered client", err)
	}

	if form, err = url.ParseQuery(par.Form); err != nil {
		return nil, fmt.Errorf("error occurred while mapping PAR context back to an Authorize Request while trying to parse the original form: %w", err)
	}

	request = oauthelia2.NewAuthorizeRequest()

	request.Request = oauthelia2.Request{
		ID:                par.RequestID,
		RequestedAt:       par.RequestedAt,
		Client:            client,
		RequestedScope:    oauthelia2.Arguments(par.Scopes),
		RequestedAudience: oauthelia2.Arguments(par.Audience),
		RequestedResource: oauthelia2.Arguments(par.Resource),
		Form:              form,
		Session:           session,
	}

	request.State = form.Get("state")

	if form.Has("redirect_uri") {
		if request.RedirectURI, err = url.Parse(form.Get("redirect_uri")); err != nil {
			return nil, fmt.Errorf("error occurred while mapping PAR context back to an Authorize Request while trying to parse the original redirect uri: %w", err)
		}
	}

	if form.Has("response_type") {
		request.ResponseTypes = oauthelia2.RemoveEmpty(strings.Split(form.Get("response_type"), " "))
	}

	if par.ResponseMode != "" {
		request.ResponseMode = oauthelia2.ResponseModeType(par.ResponseMode)
	}

	if par.DefaultResponseMode != "" {
		request.DefaultResponseMode = oauthelia2.ResponseModeType(par.DefaultResponseMode)
	}

	if len(par.HandledResponseTypes) != 0 {
		request.HandledResponseTypes = oauthelia2.Arguments(par.HandledResponseTypes)
	}

	return request, nil
}

// OpenIDSession represents the types available for an oidc.Session that are required in the models package.
type OpenIDSession interface {
	oauthelia2.Session

	GetChallengeID() uuid.NullUUID
	GetStorageSubject() (subject string)

	// GetSessionID returns the 'sid' claim value identifying the End-User session at this provider, which is empty when the
	// session has none.
	GetSessionID() (sid string)
}

func newClientLookupError(message string, err error) error {
	if errors.Is(err, oauthelia2.ErrInvalidClient) {
		return oauthelia2.ErrNotFound.WithDebugf("%s: the client is not registered: %s", message, oauthelia2.ErrorToDebugRFC6749Error(err).Error())
	}

	return fmt.Errorf("%s: %w", message, err)
}
