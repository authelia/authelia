// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"maps"
	"net"
	"net/url"
	"slices"
	"time"

	"github.com/google/uuid"

	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/handler/openid"
	"authelia.com/provider/oauth2/token/jwt"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/model"
)

// NewSession creates a new empty OpenIDSession struct with the requested at value being [time.Now]().
func NewSession() (session *Session) {
	return NewSessionWithRequestedAt(time.Now())
}

// NewSessionWithRequestedAt creates a new empty OpenIDSession struct with a specific requested at value.
func NewSessionWithRequestedAt(requestedAt time.Time) (session *Session) {
	session = &Session{}

	InitializeSessionDefaults(session)

	session.SetRequestedAt(requestedAt.UTC())

	return session
}

// NewSessionWithClientAndRequestedAt returns a new *Session for a request made by the given client before the End-User
// is known, such as a Pushed Authorization Request or a Device Authorization Request, so the session still records the
// client it belongs to.
func NewSessionWithClientAndRequestedAt(client oauthelia2.Client, requestedAt time.Time) (session *Session) {
	session = NewSessionWithRequestedAt(requestedAt)

	if client != nil {
		session.ClientID = client.GetID()
	}

	return session
}

// NewSessionWithIssuerAndRequestedAt returns a new *Session with the given issuer and requested at time.
func NewSessionWithIssuerAndRequestedAt(ctx Context, issuer *url.URL, requestedAt time.Time) (session *Session) {
	session = NewSessionWithRequestedAt(requestedAt)

	session.SetValuesGeneral(ctx, issuer, "", "", nil, time.Time{}, nil, nil)

	return session
}

// NewSessionWithRequester uses details from a Requester to generate an OpenIDSession.
//
// The sid is the identifier of the End-User session at this provider and may be empty. It's recorded for every grant so
// the grant can be ended when the End-User logs out, and the 'sid' claim is only included when the 'openid' scope is
// granted.
func NewSessionWithRequester(ctx Context, issuer *url.URL, kid, username, sid string, amr []string, extra map[string]any,
	authTime time.Time, consent *model.OAuth2ConsentSession, requester oauthelia2.Requester, claims *ClaimsRequests) (session *Session) {
	session = NewSessionWithRequestedAt(ctx.GetClock().Now())

	session.SetValuesFromRequester(requester)
	session.SetValuesFromConsentSession(consent)
	session.SetValuesGeneral(ctx, issuer, kid, username, amr, authTime, claims, extra)
	session.SetValuesSessionID(sid, requester.GetGrantedScopes().Has(ScopeOpenID))

	return session
}

// AccessTokenSession represents the headers and claims of an Access Token.
type AccessTokenSession struct {
	Headers map[string]any `json:"-"`
	Claims  map[string]any `json:"-"`
}

// Session holds OpenID Connect 1.0 Session information.
type Session struct {
	*openid.DefaultSession `json:"id_token"`

	AccessToken *AccessTokenSession `json:"-"`

	ChallengeID           uuid.NullUUID   `json:"challenge_id"`
	ClientID              string          `json:"client_id"`
	ClientCredentials     bool            `json:"client_credentials"`
	ExcludeNotBeforeClaim bool            `json:"exclude_nbf_claim"`
	AllowedTopLevelClaims []string        `json:"allowed_top_level_claims"`
	ClaimRequests         *ClaimsRequests `json:"claim_requests,omitempty"`
	GrantedClaims         []string        `json:"granted_claims,omitempty"`

	// GrantedScopes is the scopes the user consented to when the grant was authorized. It is nil for a grant without
	// a consent and for a grant stored before it was recorded.
	GrantedScopes []string `json:"granted_scopes"`

	ActorToken   map[string]any `json:"-"`
	SubjectToken map[string]any `json:"-"`
	IDJAGClaims  map[string]any `json:"-"`
	Extra        map[string]any `json:"extra"`

	// AuthenticationLevel is the authentication level of the user when the grant was authorized. It is
	// authentication.NotAuthenticated for a grant without a user and for a grant stored before it was recorded.
	AuthenticationLevel authentication.Level `json:"authentication_level,omitempty"`

	// AuthorizationIP is the IP address of the user when the grant was authorized by the user, which the client
	// authorization policy is evaluated against at the Token Endpoint. It is nil for a grant the user did not authorize
	// directly and for a grant stored before it was recorded.
	AuthorizationIP net.IP `json:"authorization_ip,omitempty"`

	subjectRequester oauthelia2.Requester

	// SessionID identifies the End-User session at this provider which the grant belongs to, so the grant can be ended
	// when the End-User logs out. Unlike the 'sid' claim it's recorded for every grant made by an End-User rather than
	// only those granted the 'openid' scope.
	SessionID string `json:"session_id,omitempty"`
}

// GetSessionID returns the identifier of the End-User session at this provider which the grant belongs to, which is
// empty when the session carries no session identifier. Sessions stored before the identifier was recorded separately
// from the 'sid' claim fall back to the claim.
func (s *Session) GetSessionID() (sid string) {
	if s == nil {
		return
	}

	if s.SessionID != "" {
		return s.SessionID
	}

	if s.DefaultSession == nil || s.Claims == nil {
		return
	}

	return s.Claims.SessionID
}

// SetSessionID sets the identifier of the End-User session at this provider which the grant belongs to. It doesn't set
// the 'sid' claim, see SetValuesSessionID.
func (s *Session) SetSessionID(sid string) {
	if s == nil {
		return
	}

	s.SessionID = sid
}

// GetSubject returns the subject, if set. This is optional and only used during token introspection and to determine
// the 'sub' claim of tokens. It falls back to the client identifier for the Client Credentials Flow which has no
// end-user. Use GetStorageSubject when persisting the subject of a session.
func (s *Session) GetSubject() string {
	if s == nil {
		return ""
	}

	if subject := s.DefaultSession.GetSubject(); subject != "" {
		return subject
	}

	if s.ClientCredentials && s.ClientID != "" {
		return s.ClientID
	}

	return ""
}

// GetStorageSubject returns the subject of the authenticated end-user, if any, for storage purposes.
//
// Unlike GetSubject this never falls back to the client identifier as the Client Credentials Flow does not have an
// end-user. The storage layer records this value in columns which have a foreign key relationship with the
// user_opaque_identifier table, so anything other than an opaque identifier of a known user must be NULL.
func (s *Session) GetStorageSubject() (subject string) {
	if s == nil {
		return ""
	}

	return s.DefaultSession.GetSubject()
}

// ValidIssuer returns true if the issuer is valid for this session, false otherwise.
//
// The issuer is valid if the session has no issuer or if the issuer matches the issuer in the session.
func (s *Session) ValidIssuer(issuer *url.URL) bool {
	if issuer == nil {
		return false
	}

	return s == nil || s.DefaultSession == nil || s.Claims == nil || s.Claims.Issuer == "" || s.Claims.Issuer == issuer.String()
}

// GetJWTHeader returns the *jwt.Headers for the OAuth 2.0 JWT Profile Access Token.
func (s *Session) GetJWTHeader() (headers *jwt.Headers) {
	headers = &jwt.Headers{
		Extra: map[string]any{
			JWTHeaderKeyType: JWTHeaderTypeValueAccessTokenJWT,
		},
	}

	if s.AccessToken != nil {
		for key, value := range s.AccessToken.Headers {
			headers.Extra[key] = value
		}
	}

	return headers
}

// GetJWTClaims returns the jwt.JWTClaimsContainer for the OAuth 2.0 JWT Profile Access Tokens.
func (s *Session) GetJWTClaims() jwt.JWTClaimsContainer {
	//nolint:prealloc
	var (
		allowed []string
		amr     bool
	)

	for _, claim := range s.AllowedTopLevelClaims {
		switch claim {
		case ClaimJWTID, ClaimIssuer, ClaimSubject, ClaimAudience, ClaimExpirationTime, ClaimNotBefore, ClaimIssuedAt, ClaimClientIdentifier, ClaimScopeNonStandard, ClaimExtra:
			continue
		case ClaimAuthenticationMethodsReference:
			amr = true

			continue
		}

		allowed = append(allowed, claim)
	}

	claims := &jwt.JWTClaims{
		Subject:   s.GetSubject(),
		ExpiresAt: s.GetExpiresAt(oauthelia2.AccessToken),
		IssuedAt:  time.Now().UTC(),
		Extra:     map[string]any{},
	}

	if s.AccessToken != nil {
		for key, value := range s.AccessToken.Claims {
			claims.Extra[key] = value
		}
	}

	if s.DefaultSession != nil && s.Claims != nil {
		for _, allowedClaim := range allowed {
			if value, ok := s.Claims.Extra[allowedClaim]; ok {
				claims.Extra[allowedClaim] = value
			}
		}

		claims.Issuer = s.Claims.Issuer

		if amr && len(s.Claims.AuthenticationMethodsReferences) != 0 {
			claims.Extra[ClaimAuthenticationMethodsReference] = s.Claims.AuthenticationMethodsReferences
		}
	}

	if len(s.ClientID) != 0 {
		claims.Extra[ClaimClientIdentifier] = s.ClientID
	}

	s.copyActorClaims(claims.Extra)

	return claims
}

func (s *Session) copyActorClaims(extra map[string]any) {
	for _, claim := range []string{ClaimActor, ClaimAuthorizedActor} {
		if value, ok := s.Extra[claim]; ok && value != nil {
			extra[claim] = value
		}
	}
}

// SetValuesFromRequester sets the session values from the given requester.
func (s *Session) SetValuesFromRequester(requester oauthelia2.Requester) {
	s.ClientID = requester.GetClient().GetID()
	s.Claims.AuthorizedParty = requester.GetClient().GetID()
	s.Claims.Nonce = requester.GetRequestForm().Get(FormParameterNonce)
}

// SetValuesFromConsentSession sets the session values from the given consent session.
func (s *Session) SetValuesFromConsentSession(consent *model.OAuth2ConsentSession) {
	s.SetRequestedAt(consent.RequestedAt)

	s.ChallengeID = model.NullUUID(consent.ChallengeID)
	s.GrantedClaims = consent.GrantedClaims
	s.GrantedScopes = append([]string{}, consent.GrantedScopes...)
	s.Subject = consent.Subject.UUID.String()
	s.Claims.Subject = consent.Subject.UUID.String()
}

// SetValuesGeneral sets the general session values.
func (s *Session) SetValuesGeneral(ctx Context, issuer *url.URL, kid string, username string, amr []string, authTime time.Time, claims *ClaimsRequests, extra map[string]any) {
	if issuer != nil {
		s.Claims.Issuer = issuer.String()
	}

	s.Claims.IssuedAt = jwt.NewNumericDate(ctx.GetClock().Now())

	if !authTime.IsZero() {
		s.Claims.AuthTime = jwt.NewNumericDate(authTime)
	}

	if len(kid) != 0 {
		s.Headers.Extra[JWTHeaderKeyIdentifier] = kid
	}

	if len(username) != 0 {
		s.Username = username
	}

	if len(amr) != 0 {
		s.Claims.AuthenticationMethodsReferences = amr
	}

	if claims != nil {
		s.ClaimRequests = claims
	}

	if len(extra) != 0 {
		s.Claims.Extra = extra
	}
}

// SetValuesSessionID records the identifier of the End-User session at this provider which the grant belongs to, and
// sets the 'sid' claim to it when claim is true, which should be when the 'openid' scope is granted.
//
// The claim appears in ID Tokens, and in the Logout Tokens delivered by OpenID Connect Back-Channel Logout 1.0
// where it lets a Relying Party log out the single session which ended rather than every session belonging to the
// subject. Clients which register 'backchannel_logout_session_required' are only notified when it's present.
//
// An empty value leaves both absent, which is the correct representation of this provider not tracking a session
// identifier.
func (s *Session) SetValuesSessionID(sid string, claim bool) {
	if len(sid) == 0 {
		return
	}

	s.SessionID = sid

	if claim {
		InitializeSessionDefaults(s)

		s.Claims.SessionID = sid
	}
}

// GetChallengeID returns the challenge id.
func (s *Session) GetChallengeID() (challenge uuid.NullUUID) {
	return s.ChallengeID
}

// GetIDTokenClaims returns the *jwt.IDTokenClaims for this session.
func (s *Session) GetIDTokenClaims() (claims *jwt.IDTokenClaims) {
	if s.DefaultSession == nil {
		return nil
	}

	return s.Claims
}

// GetExtraClaims returns the Extra/Unregistered claims for this session.
func (s *Session) GetExtraClaims() (claims map[string]any) {
	if s.AccessToken != nil {
		claims = maps.Clone(s.AccessToken.Claims)
	} else {
		claims = map[string]any{}
	}

	if _, ok := claims[ClaimIssuer]; !ok && s.DefaultSession != nil && s.Claims != nil && s.Claims.Issuer != "" {
		claims[ClaimIssuer] = s.Claims.Issuer
	}

	return claims
}

// Clone copies the OpenIDSession to a new oauthelia2.Session.
func (s *Session) Clone() oauthelia2.Session {
	if s == nil {
		return nil
	}

	clone := &Session{
		ChallengeID:           s.ChallengeID,
		ClientID:              s.ClientID,
		ClientCredentials:     s.ClientCredentials,
		ExcludeNotBeforeClaim: s.ExcludeNotBeforeClaim,
		AllowedTopLevelClaims: slices.Clone(s.AllowedTopLevelClaims),
		GrantedClaims:         slices.Clone(s.GrantedClaims),
		GrantedScopes:         slices.Clone(s.GrantedScopes),
		Extra:                 maps.Clone(s.Extra),
		AuthenticationLevel:   s.AuthenticationLevel,
		AuthorizationIP:       slices.Clone(s.AuthorizationIP),
		IDJAGClaims:           maps.Clone(s.IDJAGClaims),
		SessionID:             s.SessionID,
	}

	if s.DefaultSession != nil {
		clone.DefaultSession, _ = s.DefaultSession.Clone().(*openid.DefaultSession)
	}

	if s.AccessToken != nil {
		clone.AccessToken = &AccessTokenSession{
			Headers: maps.Clone(s.AccessToken.Headers),
			Claims:  maps.Clone(s.AccessToken.Claims),
		}
	}

	if s.ClaimRequests != nil {
		clone.ClaimRequests = &ClaimsRequests{
			IDToken:  cloneClaimRequests(s.ClaimRequests.IDToken),
			UserInfo: cloneClaimRequests(s.ClaimRequests.UserInfo),
		}
	}

	return clone
}

func cloneClaimRequests(requests map[string]*ClaimRequest) (clone map[string]*ClaimRequest) {
	if requests == nil {
		return nil
	}

	clone = make(map[string]*ClaimRequest, len(requests))

	for claim, request := range requests {
		if request == nil {
			clone[claim] = nil

			continue
		}

		clone[claim] = &ClaimRequest{
			Essential: request.Essential,
			Value:     request.Value,
			Values:    slices.Clone(request.Values),
		}
	}

	return clone
}

// SetActorToken sets the actor token claims associated with an RFC8693 token exchange.
func (s *Session) SetActorToken(token map[string]any) {
	s.ActorToken = token
}

// GetActorToken returns the actor token claims associated with an RFC8693 token exchange.
func (s *Session) GetActorToken() map[string]any {
	return s.ActorToken
}

// SetSubjectToken sets the subject token claims associated with an RFC8693 token exchange.
func (s *Session) SetSubjectToken(token map[string]any) {
	s.SubjectToken = token
}

// GetSubjectToken returns the subject token claims associated with an RFC8693 token exchange.
func (s *Session) GetSubjectToken() map[string]any {
	return s.SubjectToken
}

// SetIDJAGClaims sets the claims of a redeemed Identity Assertion JWT Authorization Grant. They are never persisted.
func (s *Session) SetIDJAGClaims(claims map[string]any) {
	s.IDJAGClaims = claims
}

// GetIDJAGClaims returns the claims of a redeemed Identity Assertion JWT Authorization Grant.
func (s *Session) GetIDJAGClaims() map[string]any {
	return s.IDJAGClaims
}

// SetSubjectRequester stores the request the subject token was issued for during an RFC8693 token exchange. It is
// never persisted.
func (s *Session) SetSubjectRequester(requester oauthelia2.Requester) {
	s.subjectRequester = requester
}

// GetSubjectRequester returns the request the subject token was issued for during an RFC8693 token exchange, or nil
// when the subject token is not a token this server issued and stored.
func (s *Session) GetSubjectRequester() oauthelia2.Requester {
	return s.subjectRequester
}

// SetClaimActor records the RFC8693 Section 4.1 'act' claim describing the actor in a delegation flow. A nil act
// removes the claim.
func (s *Session) SetClaimActor(act map[string]any) {
	if act == nil {
		delete(s.Extra, ClaimActor)

		if s.DefaultSession != nil && s.Claims != nil {
			delete(s.Claims.Extra, ClaimActor)
		}

		return
	}

	if s.Extra == nil {
		s.Extra = map[string]any{}
	}

	s.Extra[ClaimActor] = act

	if s.DefaultSession == nil {
		return
	}

	if s.Claims == nil {
		s.Claims = &jwt.IDTokenClaims{}
	}

	if s.Claims.Extra == nil {
		s.Claims.Extra = map[string]any{}
	}

	s.Claims.Extra[ClaimActor] = act
}

// SetClaimAuthorizedActor records the RFC8693 Section 4.4 'may_act' claim describing the party authorized to act on
// behalf of the subject. A nil mayAct is a no-op.
func (s *Session) SetClaimAuthorizedActor(mayAct map[string]any) {
	if mayAct == nil {
		return
	}

	if s.Extra == nil {
		s.Extra = map[string]any{}
	}

	s.Extra[ClaimAuthorizedActor] = mayAct

	if s.DefaultSession == nil {
		return
	}

	if s.Claims == nil {
		s.Claims = &jwt.IDTokenClaims{}
	}

	if s.Claims.Extra == nil {
		s.Claims.Extra = map[string]any{}
	}

	s.Claims.Extra[ClaimAuthorizedActor] = mayAct
}

// AccessTokenClaimsMap returns the access token claims as a map.
func (s *Session) AccessTokenClaimsMap() map[string]any {
	claims := s.GetJWTClaims().ToMapClaims()

	for key, value := range s.Extra {
		claims[key] = value
	}

	return claims
}

// ConsentGrantImplicit that handles the implicit consent flow assigning the subject and responded at values then
// allows ConsentGrant to finalize the grant mechanics.
func ConsentGrantImplicit(consent *model.OAuth2ConsentSession, claims []string, subject uuid.UUID, respondedAt time.Time) {
	consent.SetRespondedAt(respondedAt, 0)
	consent.SetSubject(subject)

	ConsentGrant(consent, false, claims)
}

// ConsentGrant is a helper function to perform specific consent granting functionality. In particular in honors the
// requirements around consent like not allowing access to a refresh token unless the user has explicitly consented.
func ConsentGrant(consent *model.OAuth2ConsentSession, explicit bool, claims []string) {
	consent.GrantAudience()
	consent.GrantResource()
	consent.GrantClaims(claims)

	if explicit {
		consent.GrantScopes()
	} else {
		for _, scope := range consent.RequestedScopes {
			switch scope {
			case ScopeOffline, ScopeOfflineAccess:
				continue
			default:
				consent.GrantScope(scope)
			}
		}
	}
}
