// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/valyala/fasthttp"

	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/x/errorsx"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/regulation"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/utils"
)

// NewCookieSessionAuthnStrategy creates a new CookieSessionAuthnStrategy.
func NewCookieSessionAuthnStrategy(refresh schema.RefreshIntervalDuration) *CookieSessionAuthnStrategy {
	return &CookieSessionAuthnStrategy{
		refresh: refresh,
	}
}

// NewHeaderAuthorizationAuthnStrategy creates a new HeaderAuthnStrategy using the Authorization and WWW-Authenticate
// headers, and the 407 Proxy Auth Required response.
func NewHeaderAuthorizationAuthnStrategy(schemaBasicCacheLifeSpan time.Duration, schemes ...string) *HeaderAuthnStrategy {
	return &HeaderAuthnStrategy{
		authn:              AuthnTypeAuthorization,
		headerAuthorize:    headerAuthorization,
		headerAuthenticate: headerWWWAuthenticate,
		handleAuthenticate: true,
		statusAuthenticate: fasthttp.StatusUnauthorized,
		schemes:            model.NewAuthorizationSchemes(schemes...),
		delay:              middlewares.NewTimingAttackDelay(50, time.Second*2).SetSuccessDelay(false).SetRecord(true).SetMinimumDelayDuration(time.Second * 2),
		basic:              NewBasicAuthHandler(schemaBasicCacheLifeSpan),
	}
}

// NewHeaderProxyAuthorizationAuthnStrategy creates a new HeaderAuthnStrategy using the Proxy-Authorization and
// Proxy-Authenticate headers, and the 407 Proxy Auth Required response.
func NewHeaderProxyAuthorizationAuthnStrategy(schemaBasicCacheLifeSpan time.Duration, schemes ...string) *HeaderAuthnStrategy {
	return &HeaderAuthnStrategy{
		authn:              AuthnTypeProxyAuthorization,
		headerAuthorize:    headerProxyAuthorization,
		headerAuthenticate: headerProxyAuthenticate,
		handleAuthenticate: true,
		statusAuthenticate: fasthttp.StatusProxyAuthRequired,
		schemes:            model.NewAuthorizationSchemes(schemes...),
		delay:              middlewares.NewTimingAttackDelay(50, time.Second*2).SetSuccessDelay(false).SetRecord(true).SetMinimumDelayDuration(time.Second * 2),
		basic:              NewBasicAuthHandler(schemaBasicCacheLifeSpan),
	}
}

// NewHeaderProxyAuthorizationAuthRequestAuthnStrategy creates a new HeaderAuthnStrategy using the Proxy-Authorization
// and WWW-Authenticate headers, and the 401 Proxy Auth Required response. This is a special AuthnStrategy for the
// AuthRequest implementation.
func NewHeaderProxyAuthorizationAuthRequestAuthnStrategy(schemaBasicCacheLifeSpan time.Duration, schemes ...string) *HeaderAuthnStrategy {
	return &HeaderAuthnStrategy{
		authn:              AuthnTypeProxyAuthorization,
		headerAuthorize:    headerProxyAuthorization,
		headerAuthenticate: headerWWWAuthenticate,
		handleAuthenticate: true,
		statusAuthenticate: fasthttp.StatusUnauthorized,
		schemes:            model.NewAuthorizationSchemes(schemes...),
		delay:              middlewares.NewTimingAttackDelay(50, time.Second*2).SetSuccessDelay(false).SetRecord(true).SetMinimumDelayDuration(time.Second * 2),
		basic:              NewBasicAuthHandler(schemaBasicCacheLifeSpan),
	}
}

// NewHeaderLegacyAuthnStrategy creates a new HeaderLegacyAuthnStrategy.
func NewHeaderLegacyAuthnStrategy() *HeaderLegacyAuthnStrategy {
	return &HeaderLegacyAuthnStrategy{
		delay: middlewares.NewTimingAttackDelay(50, time.Second*2).SetSuccessDelay(false).SetRecord(true).SetMinimumDelayDuration(time.Second * 2),
	}
}

// CookieSessionAuthnStrategy is a session cookie AuthnStrategy.
type CookieSessionAuthnStrategy struct {
	refresh schema.RefreshIntervalDuration

	extended bool
}

// Get returns the Authn information for this AuthnStrategy.
func (s *CookieSessionAuthnStrategy) Get(ctx AuthzContext, manager session.AuthzManager, _ *authorization.Object) (authn *Authn, err error) {
	var userSession session.UserSession

	authn = &Authn{
		Type:     AuthnTypeCookie,
		Level:    authentication.NotAuthenticated,
		Username: anonymous,
		Details:  newAnonymousUserDetails(),
	}

	if userSession, err = manager.GetSession(); err != nil {
		return authn, fmt.Errorf("failed to retrieve user session: %w", err)
	}

	if userSession.CookieDomain != manager.GetSessionConfig().Domain {
		ctx.GetLogger().Warnf("Destroying session cookie as the cookie domain '%s' does not match the requests detected cookie domain '%s' which may be a sign a user tried to move this cookie from one domain to another", userSession.CookieDomain, manager.GetSessionConfig().Domain)

		if err = manager.DestroySession(); err != nil {
			ctx.GetLogger().WithError(err).Error("Error occurred trying to destroy the session cookie")
		}

		userSession = manager.NewDefaultUserSession()
	}

	var (
		details  authentication.UserDetailsExtended
		modified bool
	)

	invalid := handleAuthnCookieValidate(ctx, &userSession)

	if !invalid {
		details, err = handleGetSessionUserDetails(ctx, userSession.Username, s.extended)

		switch {
		case errors.Is(err, authentication.ErrUserNotFound):
			ctx.GetLogger().WithField("username", userSession.Username).Error("Error occurred while attempting to update user details for user: the user was not found indicating they were deleted, disabled, or otherwise no longer authorized to login")

			invalid = true
		case err != nil:
			return authn, fmt.Errorf("failed to retrieve user details: %w", err)
		case !userSession.IsAnonymous() && details.GetUsername() == "":
			ctx.GetLogger().WithField("username", userSession.Username).Error("Error occurred while attempting to get user details for user: no user details were returned")

			invalid = true
		default:
			modified = handleAuthnCookieRefreshTTL(ctx, &userSession, s.refresh)

			if invalid, err = handleAuthnCookiePasswordChangeRequired(ctx, &userSession, details, s.refresh, modified, s.extended); err != nil {
				return authn, fmt.Errorf("failed to determine if the user must change their password: %w", err)
			}
		}
	}

	if invalid {
		if err = manager.DestroySession(); err != nil {
			ctx.GetLogger().WithError(err).Errorf("Unable to destroy user session")
		}

		return authn, nil
	}

	if modified {
		if err = manager.SaveSessionActivity(&userSession); err != nil {
			ctx.GetLogger().WithError(err).Error("Unable to save updated user session")
		}
	}

	return &Authn{
		Username: friendlyUsername(userSession.Username),
		Details:  details,
		Level:    userSession.AuthenticationLevel(ctx.GetConfiguration().WebAuthn.EnablePasskey2FA),
		Type:     AuthnTypeCookie,
	}, nil
}

// CanHandleUnauthorized returns true if this AuthnStrategy should handle Unauthorized requests.
func (s *CookieSessionAuthnStrategy) CanHandleUnauthorized() (handle bool) {
	return false
}

// HeaderStrategy returns true if this AuthnStrategy is header based.
func (s *CookieSessionAuthnStrategy) HeaderStrategy() (header bool) {
	return false
}

// HandleUnauthorized is the Unauthorized handler for the cookie AuthnStrategy.
func (s *CookieSessionAuthnStrategy) HandleUnauthorized(_ AuthzContext, _ *Authn, _ *url.URL) {
}

// HeaderAuthnStrategy is a header AuthnStrategy.
type HeaderAuthnStrategy struct {
	authn              AuthnType
	headerAuthorize    []byte
	headerAuthenticate []byte
	handleAuthenticate bool
	statusAuthenticate int
	schemes            model.AuthorizationSchemes

	delay middlewares.Delayer
	basic BasicAuthHandler

	extended bool
}

// BasicAuthHandler is a function signature that handles basic authentication. This is used to implement caching. The
// username must be the canonical username as resolved by the authentication backend rather than the raw value parsed
// from the header, otherwise multiple representations of the same user occupy distinct cache entries.
type BasicAuthHandler func(ctx AuthzContext, username, password string) (valid, cached bool, err error)

// NewBasicAuthHandler creates a new BasicAuthHandler depending on the lifespan.
func NewBasicAuthHandler(lifespan time.Duration) BasicAuthHandler {
	if lifespan == 0 {
		return DefaultBasicAuthHandler
	}

	return NewCachedBasicAuthHandler(lifespan)
}

// DefaultBasicAuthHandler is a BasicAuthHandler that just checks the username and password directly.
func DefaultBasicAuthHandler(ctx AuthzContext, username, password string) (valid, cached bool, err error) {
	valid, err = ctx.GetUserProvider().CheckUserPassword(username, password)

	return valid, false, err
}

// NewCachedBasicAuthHandler creates a new BasicAuthHandler which uses the authentication.NewCredentialCacheHMAC using
// the sha256 checksum functions.
func NewCachedBasicAuthHandler(lifespan time.Duration) BasicAuthHandler {
	cache := authentication.NewCredentialCacheHMAC(sha256.New, lifespan)

	return func(ctx AuthzContext, username, password string) (valid, cached bool, err error) {
		return cache.Check(ctx, username, password)
	}
}

// Get returns the Authn information for this AuthnStrategy.
func (s *HeaderAuthnStrategy) Get(ctx AuthzContext, _ session.AuthzManager, object *authorization.Object) (authn *Authn, err error) {
	var value []byte

	authn = &Authn{
		Type:     s.authn,
		Level:    authentication.NotAuthenticated,
		Username: anonymous,
		Details:  newAnonymousUserDetails(),
	}

	if value = ctx.GetRequestHeaderValue(s.headerAuthorize); len(value) == 0 {
		return authn, nil
	}

	authz := model.NewAuthorization()

	if err = authz.ParseBytes(value); err != nil {
		return authn, fmt.Errorf("failed to parse content of %s header: %w", s.headerAuthorize, err)
	}

	authn.Header.Authorization = authz

	var (
		clientID string

		ccs   bool
		level authentication.Level
	)

	scheme := authn.Header.Authorization.Scheme()

	if !s.schemes.Has(scheme) {
		ctx.GetLogger().
			WithFields(map[string]any{"scheme": authn.Header.Authorization.SchemeRaw(), "header": string(s.headerAuthorize)}).
			Debug("Skipping header authorization as the scheme and header combination is unknown to this endpoint configuration")

		return authn, nil
	}

	var details *authentication.UserDetailsExtended

	switch scheme {
	case model.AuthorizationSchemeBasic:
		details, level, err = handleGetBasic(ctx, s.delay, authn, object, s.headerAuthorize, s.basic, s.extended)
	case model.AuthorizationSchemeBearer, model.AuthorizationSchemeDPoP:
		details, clientID, ccs, level, err = handleVerifyGETAuthorizationBearer(ctx, authn, object, s.extended)
	default:
		ctx.GetLogger().
			WithFields(map[string]any{"scheme": authn.Header.Authorization.SchemeRaw(), "header": string(s.headerAuthorize)}).
			Debug("Skipping header authorization as the scheme is unknown to this endpoint configuration")

		return authn, nil
	}

	if err != nil {
		if errors.Is(err, errTokenIntent) {
			return authn, nil
		}

		return authn, fmt.Errorf("failed to validate %s header with %s scheme: %w", s.headerAuthorize, scheme, err)
	}

	switch {
	case ccs:
		if len(clientID) == 0 {
			return authn, fmt.Errorf("failed to determine client id from the %s header", s.headerAuthorize)
		}

		authn.ClientID = clientID
	case details == nil:
		return authn, fmt.Errorf("failed to determine user identity from the %s header", s.headerAuthorize)
	case len(details.Username) == 0:
		return authn, fmt.Errorf("failed to determine username from the %s header", s.headerAuthorize)
	default:
		authn.Username = friendlyUsername(details.Username)
		authn.Details = *details
	}

	authn.Level = level

	return authn, nil
}

// CanHandleUnauthorized returns true if this AuthnStrategy should handle Unauthorized requests.
func (s *HeaderAuthnStrategy) CanHandleUnauthorized() (handle bool) {
	return s.handleAuthenticate
}

// HeaderStrategy returns true if this AuthnStrategy is header based.
func (s *HeaderAuthnStrategy) HeaderStrategy() (header bool) {
	return true
}

// HandleUnauthorized is the Unauthorized handler for the header AuthnStrategy.
func (s *HeaderAuthnStrategy) HandleUnauthorized(ctx AuthzContext, authn *Authn, _ *url.URL) {
	ctx.GetLogger().Debugf("Responding %d %s", s.statusAuthenticate, s.headerAuthenticate)

	ctx.ReplyStatusCode(s.statusAuthenticate)

	if s.headerAuthenticate == nil {
		return
	}

	if authn.Header.Error != nil && authn.Header.Authorization != nil {
		switch authn.Header.Authorization.Scheme() {
		case model.AuthorizationSchemeBearer, model.AuthorizationSchemeDPoP:
			if authn.Header.Nonce != "" {
				ctx.SetResponseHeaderValue(headerDPoPNonce, authn.Header.Nonce)
			}

			ctx.SetResponseHeaderValue(s.headerAuthenticate, handleUnauthorizedBearerChallenge(ctx, authn))

			return
		}
	}

	ctx.SetResponseHeaderValueBytes(s.headerAuthenticate, headerValueAuthenticateBasic)
}

func handleUnauthorizedBearerChallenge(ctx AuthzContext, authn *Authn) (value string) {
	if provider := ctx.GetProviders().OpenIDConnect; provider != nil {
		return oauthelia2.BearerAuthorizationChallenge(ctx, provider, authn.Header.Realm, authn.Header.Error, authn.Header.Authorization.SchemeRaw())
	}

	return fmt.Sprintf(`Bearer %s`, oidc.RFC6750Header(authn.Header.Realm, authn.Header.Scope, authn.Header.Error))
}

// HeaderLegacyAuthnStrategy is a legacy header AuthnStrategy which can be switched based on the query parameters.
type HeaderLegacyAuthnStrategy struct {
	delay middlewares.Delayer

	extended bool
}

// Get returns the Authn information for this AuthnStrategy.
func (s *HeaderLegacyAuthnStrategy) Get(ctx AuthzContext, _ session.AuthzManager, object *authorization.Object) (authn *Authn, err error) {
	var (
		value, header []byte
	)

	authn = &Authn{
		Level:    authentication.NotAuthenticated,
		Username: anonymous,
		Details:  newAnonymousUserDetails(),
	}

	if qryValueAuth := ctx.GetRequestQueryArgValue(qryArgAuth); bytes.Equal(qryValueAuth, qryValueBasic) {
		authn.Type = AuthnTypeAuthorization
		header = headerAuthorization
	} else {
		authn.Type = AuthnTypeProxyAuthorization
		header = headerProxyAuthorization
	}

	if value = ctx.GetRequestHeaderValue(header); len(value) == 0 {
		if authn.Type == AuthnTypeAuthorization {
			return authn, fmt.Errorf("header %s expected", headerAuthorization)
		}

		return authn, nil
	}

	authz := model.NewAuthorization()

	if err = authz.ParseBytes(value); err != nil {
		return authn, fmt.Errorf("failed to parse content of %s header: %w", header, err)
	}

	authn.Header.Authorization = authz

	scheme := authn.Header.Authorization.Scheme()

	switch scheme {
	case model.AuthorizationSchemeBasic:
		break
	default:
		ctx.GetLogger().
			WithFields(map[string]any{"scheme": authn.Header.Authorization.SchemeRaw(), "header": string(header)}).
			Debug("Skipping header authorization as the scheme is unknown to this endpoint configuration")

		return authn, fmt.Errorf("header is malformed: unsupported scheme '%s': supported schemes '%s'", scheme, strings.ToTitle(headerAuthorizationSchemeBasic))
	}

	var (
		details *authentication.UserDetailsExtended
		level   authentication.Level
	)

	if details, level, err = handleGetBasic(ctx, s.delay, authn, object, header, DefaultBasicAuthHandler, s.extended); err != nil {
		return authn, fmt.Errorf("failed to validate %s header with %s scheme: %w", header, scheme, err)
	}

	authn.Username = friendlyUsername(details.Username)
	authn.Details = *details
	authn.Level = level

	return authn, nil
}

// CanHandleUnauthorized returns true if this AuthnStrategy should handle Unauthorized requests.
func (s *HeaderLegacyAuthnStrategy) CanHandleUnauthorized() (handle bool) {
	return true
}

// HeaderStrategy returns true if this AuthnStrategy is header based.
func (s *HeaderLegacyAuthnStrategy) HeaderStrategy() (header bool) {
	return true
}

// HandleUnauthorized is the Unauthorized handler for the Legacy header AuthnStrategy.
func (s *HeaderLegacyAuthnStrategy) HandleUnauthorized(ctx AuthzContext, authn *Authn, _ *url.URL) {
	handleAuthzUnauthorizedAuthorizationBasic(ctx, authn)
}

func handleGetBasic(ctx AuthzContext, delayer middlewares.Delayer, authn *Authn, object *authorization.Object, header []byte, validate BasicAuthHandler, extended bool) (details *authentication.UserDetailsExtended, level authentication.Level, err error) {
	var (
		ban           regulation.BanType
		value         string
		expires       *time.Time
		valid, cached bool
	)

	started := ctx.GetClock().Now()

	defer delayer.CachedDelay(ctx, started, &cached, &valid)

	username, password := authn.Header.Authorization.Basic()

	if len(username) == 0 || len(password) == 0 {
		return nil, authentication.NotAuthenticated, fmt.Errorf("failed to validate parsed credentials of %s header: the username or password was empty", header)
	}

	if details, err = handleGetUserDetails(ctx, username, extended); err != nil {
		if errors.Is(err, authentication.ErrUserNotFound) {
			doMarkAuthenticationAttemptWithRequest(ctx, false, regulation.NewBan(regulation.BanTypeUnknown, "", nil), "", regulation.AuthType1FA, object.String(), object.Method, err)

			ctx.GetLogger().WithField("username", utils.StringASCIIEscape(username)).Error("Error occurred while attempting to get user details for user: the user was not found indicating they were deleted, disabled, or otherwise no longer authorized to login")
		}

		return nil, authentication.NotAuthenticated, fmt.Errorf("failed to retrieve user details for user %s: %w", utils.StringASCIIEscape(username), err)
	} else if details == nil {
		doMarkAuthenticationAttemptWithRequest(ctx, false, regulation.NewBan(regulation.BanTypeUnknown, "", nil), "", regulation.AuthType1FA, object.String(), object.Method, err)

		ctx.GetLogger().WithField("username", utils.StringASCIIEscape(username)).Error("Error occurred while attempting to get user details for user: the user was not found indicating they were deleted, disabled, or otherwise no longer authorized to login")

		return nil, authentication.NotAuthenticated, fmt.Errorf("failed to retrieve user details for user %s: no user details were returned", utils.StringASCIIEscape(username))
	}

	if ban, value, expires, err = ctx.GetProviders().Regulator.BanCheck(ctx, details.Username); err != nil {
		if errors.Is(err, regulation.ErrUserIsBanned) {
			doMarkAuthenticationAttemptWithRequest(ctx, false, regulation.NewBan(ban, value, expires), details.Username, regulation.AuthType1FA, object.String(), object.Method, nil)

			return nil, authentication.NotAuthenticated, fmt.Errorf("failed to validate the credentials of user '%s' parsed from the %s header: %w", details.Username, header, err)
		}

		ctx.GetLogger().WithError(err).Errorf(logFmtErrRegulationFail, regulation.AuthType1FA, details.Username)

		return nil, authentication.NotAuthenticated, fmt.Errorf("failed to check the regulation status of user '%s' during an attempt to authenticate using the %s header: %w", details.Username, header, err)
	}

	if err = validatePasswordLength(password); err != nil {
		doMarkAuthenticationAttemptWithRequest(ctx, false, regulation.NewBan(regulation.BanTypeNone, details.Username, nil), details.Username, regulation.AuthType1FA, object.String(), object.Method, newErrAuthenticationRejected(err))

		return nil, authentication.NotAuthenticated, fmt.Errorf("failed to validate parsed credentials of %s header valid for user '%s': the username and password do not match: %w", header, details.Username, err)
	}

	if valid, cached, err = validate(ctx, details.Username, password); err != nil {
		if isRegulatorSkippedErr(err) {
			ctx.GetLogger().WithError(err).Errorf("Unsuccessful %s authentication attempt by user '%s'", regulation.AuthType1FA, details.Username)
		} else {
			doMarkAuthenticationAttemptWithRequest(ctx, false, regulation.NewBan(regulation.BanTypeNone, details.Username, nil), details.Username, regulation.AuthType1FA, object.String(), object.Method, err)
		}

		return nil, authentication.NotAuthenticated, fmt.Errorf("failed to validate the credentials of user '%s' parsed from the %s header: %w", details.Username, header, err)
	}

	if !valid {
		doMarkAuthenticationAttemptWithRequest(ctx, false, regulation.NewBan(regulation.BanTypeNone, details.Username, nil), details.Username, regulation.AuthType1FA, object.String(), object.Method, nil)

		return nil, authentication.NotAuthenticated, fmt.Errorf("failed to validate parsed credentials of %s header valid for user '%s': the username and password do not match", header, details.Username)
	}

	var required bool

	if required, err = isPasswordChangeRequired(ctx, details.Username, true); err != nil {
		return nil, authentication.NotAuthenticated, fmt.Errorf("failed to determine if user '%s' parsed from the %s header must change their password: %w", details.Username, header, err)
	} else if required {
		return nil, authentication.NotAuthenticated, fmt.Errorf("failed to validate the credentials of user '%s' parsed from the %s header: the user must change their password before authenticating", details.Username, header)
	}

	if !cached {
		doMarkAuthenticationAttemptWithRequest(ctx, true, regulation.NewBan(regulation.BanTypeNone, details.Username, nil), details.Username, regulation.AuthType1FA, object.String(), object.Method, nil)
	}

	return details, authentication.OneFactor, nil
}

func handleAuthnCookieRefreshTTL(ctx AuthzContext, userSession *session.UserSession, refresh schema.RefreshIntervalDuration) (modified bool) {
	if refresh.Never() || refresh.Always() || userSession.IsAnonymous() {
		return false
	}

	now := ctx.GetClock().Now()

	if userSession.RefreshTTL.After(now) {
		return false
	}

	userSession.RefreshTTL = now.Add(refresh.Value())

	return true
}

func handleAuthnCookiePasswordChangeRequired(ctx AuthzContext, userSession *session.UserSession, details authentication.UserDetailsExtended, refresh schema.RefreshIntervalDuration, refreshed, extended bool) (required bool, err error) {
	if userSession.IsAnonymous() || (!refreshed && !refresh.Always()) {
		return false, nil
	}

	username := userSession.Username

	if extended {
		required, err = isPasswordChangeRequiredDetails(ctx, &details)
	} else {
		required, err = isPasswordChangeRequired(ctx, username, true)
	}

	if err != nil {
		return false, err
	}

	if required {
		ctx.GetLogger().WithField("username", username).Info("Destroying the session of the user as the backend requires them to change their password")
	}

	return required, nil
}

func handleAuthnCookieValidate(ctx AuthzContext, userSession *session.UserSession) (invalid bool) {
	// TODO: Remove this check as it's no longer possible i.e. ineffectual.
	if userSession.IsAnonymous() && userSession.AuthenticationLevel(ctx.GetConfiguration().WebAuthn.EnablePasskey2FA) != authentication.NotAuthenticated {
		ctx.GetLogger().WithFields(map[string]any{"username": anonymous, "level": userSession.AuthenticationLevel(ctx.GetConfiguration().WebAuthn.EnablePasskey2FA).String()}).Errorf("Session for user has an invalid authentication level: this may be a sign of a compromise")

		return true
	}

	if username := ctx.GetRequestHeaderValue(headerSessionUsername); username != nil && !strings.EqualFold(string(username), userSession.Username) {
		ctx.GetLogger().WithField("username", userSession.Username).Warnf("Session for user does not match the Session-Username header with value '%s' which could be a sign of a cookie hijack", utils.StringASCIIEscape(string(username)))

		return true
	}

	return false
}

func handleVerifyGETAuthorizationBearer(ctx AuthzContext, authn *Authn, object *authorization.Object, extended bool) (details *authentication.UserDetailsExtended, clientID string, ccs bool, level authentication.Level, err error) {
	var at bool

	if at, err = oidc.IsAccessToken(ctx, authn.Header.Authorization.Value()); !at {
		if err != nil {
			ctx.GetLogger().WithError(err).Debug("The bearer token does not appear to be a relevant access token")
		} else {
			ctx.GetLogger().Debug("The bearer token does not appear to be a relevant access token")
		}

		return nil, "", false, authentication.NotAuthenticated, errTokenIntent
	}

	var username, subject string

	proofs := ctx.GetRequestHeaderValues(headerDPoP)

	var certificates [][]byte

	if header := ctx.GetProviders().OpenIDConnect.GetMTLSClientCertificateHeader(ctx); header != "" {
		certificates = ctx.GetRequestHeaderValues([]byte(header))
	}

	if username, subject, clientID, ccs, level, err = handleVerifyGETAuthorizationBearerIntrospection(ctx, ctx.GetProviders().OpenIDConnect, authn, object, proofs, certificates); err != nil {
		return nil, "", false, authentication.NotAuthenticated, err
	}

	if !ccs {
		if err = handleVerifyGETAuthorizationBearerSubject(ctx, authn, username, subject); err != nil {
			return nil, "", false, authentication.NotAuthenticated, err
		}
	}

	return handleVerifyGETAuthorizationBearerResolveUser(ctx, username, clientID, ccs, level, extended)
}

func handleGetUserDetails(ctx AuthzContext, username string, extended bool) (details *authentication.UserDetailsExtended, err error) {
	if extended {
		return ctx.GetUserProvider().GetDetailsExtendedCached(username)
	}

	var basic *authentication.UserDetails

	if basic, err = ctx.GetUserProvider().GetDetailsCached(username); err != nil || basic == nil {
		return nil, err
	}

	return &authentication.UserDetailsExtended{UserDetails: basic}, nil
}

func handleGetSessionUserDetails(ctx AuthzContext, username string, extended bool) (details authentication.UserDetailsExtended, err error) {
	if extended {
		return authentication.MustGetUserDetailsExtendedCachedSafe(username, ctx.GetUserProvider())
	}

	var basic authentication.UserDetails

	basic, err = authentication.MustGetUserDetailsCachedSafe(username, ctx.GetUserProvider())

	return authentication.UserDetailsExtended{UserDetails: &basic}, err
}

// handleVerifyGETAuthorizationBearerSubject returns an error unless the subject the token was issued to is still the
// subject of the user. The username alone doesn't identify who the token was issued to, as the opaque identifier may have
// been removed or assigned to another user since.
func handleVerifyGETAuthorizationBearerSubject(ctx AuthzContext, authn *Authn, username, subject string) (err error) {
	var (
		id         uuid.UUID
		identifier *model.UserOpaqueIdentifier
	)

	if id, err = uuid.Parse(subject); err != nil {
		err = fmt.Errorf("the subject of the token is not a valid opaque identifier: %w", err)
	} else if identifier, err = ctx.GetProviderStorage().LoadUserOpaqueIdentifier(ctx, id); err != nil {
		return fmt.Errorf("failed to load the subject of the token for user '%s': %w", username, err)
	} else if identifier == nil {
		err = fmt.Errorf("the subject '%s' of the token for user '%s' does not exist", id, username)
	} else if !strings.EqualFold(identifier.Username, username) {
		err = fmt.Errorf("the subject '%s' of the token for user '%s' belongs to user '%s'", id, username, identifier.Username)
	}

	if err != nil {
		authn.Header.Error = &oauthelia2.RFC6749Error{
			ErrorField:       "invalid_token",
			DescriptionField: errDescriptionBearerTokenInvalid,
		}
	}

	return err
}

func handleVerifyGETAuthorizationBearerResolveUser(ctx AuthzContext, username, clientID string, ccs bool, level authentication.Level, extended bool) (details *authentication.UserDetailsExtended, clientIDOut string, ccsOut bool, levelOut authentication.Level, err error) {
	if ccs {
		return nil, clientID, ccs, level, nil
	}

	if details, err = handleGetUserDetails(ctx, username, extended); err != nil {
		if errors.Is(err, authentication.ErrUserNotFound) {
			ctx.GetLogger().WithField("username", username).Error("Error occurred while attempting to get user details for user: the user was not found indicating they were deleted, disabled, or otherwise no longer authorized to login")
		}

		return nil, "", false, authentication.NotAuthenticated, fmt.Errorf("failed to retrieve user details for user %s: %w", username, err)
	}

	return details, clientID, ccs, level, nil
}

func handleVerifyGETAuthorizationBearerDPoP(ctx context.Context, provider AuthzBearerIntrospectionProvider, authn *Authn, object *authorization.Object, osession *oidc.Session, proofs [][]byte) (err error) {
	var (
		jkt   = osession.GetDPoPJWKThumbprint()
		dpop  = authn.Header.Authorization.Scheme() == model.AuthorizationSchemeDPoP
		nonce string
	)

	switch {
	case jkt == "" && !dpop:
		if !provider.GetDPoPEnforce(ctx) {
			return nil
		}

		err = errorsx.WithStack(oauthelia2.ErrInvalidToken.
			WithHint("The credential used to authenticate the request is not bound to a DPoP key.").
			WithDebug("DPoP is enforced, so every credential presented to authenticate a request must be bound to a DPoP key, but this credential records no binding."))
	case !dpop:
		err = errorsx.WithStack(oauthelia2.ErrInvalidToken.
			WithHint("The DPoP-bound access token was not presented using the DPoP authentication scheme.").
			WithDebugf("The access token is bound to a DPoP proof-of-possession key but was presented using the '%s' scheme.", authn.Header.Authorization.SchemeRaw()))
	case len(proofs) > 1:
		err = errorsx.WithStack(oauthelia2.ErrInvalidDPoPProof.WithHint("The request contains more than one DPoP proof but only one is allowed."))
	default:
		var proof string

		if len(proofs) == 1 {
			proof = string(proofs[0])
		}

		token := authn.Header.Authorization.Value()

		err = oidc.ValidateDPoPResourceAccess(ctx, provider.GetDPoPStrategy(ctx), oidc.NewDPoPResourceRequest(object.Method, object.URL, token, proof), token, jkt, provider.GetDPoPNonceRequired(ctx))
	}

	if err == nil {
		return nil
	}

	var nerr error

	if nonce, nerr = oidc.NewDPoPNonceChallenge(ctx, provider.GetDPoPStrategy(ctx), err); nerr != nil {
		authn.Header.Error = oauthelia2.ErrorToRFC6749Error(nerr)

		return fmt.Errorf("error validating the dpop proof: %w: error occurred generating the dpop nonce: %w", oauthelia2.ErrorToDebugRFC6749Error(err), oauthelia2.ErrorToDebugRFC6749Error(nerr))
	}

	authn.Header.Error = oauthelia2.ErrorToRFC6749Error(err)
	authn.Header.Nonce = nonce

	return fmt.Errorf("error validating the dpop proof: %w", oauthelia2.ErrorToDebugRFC6749Error(err))
}

func handleVerifyGETAuthorizationBearerMTLS(ctx context.Context, provider AuthzBearerIntrospectionProvider, osession *oidc.Session, values [][]byte) (err error) {
	x5t := osession.GetClientCertificateSHA256Thumbprint()

	if x5t == "" {
		if !provider.GetMTLSEnforce(ctx) {
			return nil
		}

		err = errorsx.WithStack(oauthelia2.ErrInvalidToken.
			WithHint("The credential used to authenticate the request is not bound to a client certificate.").
			WithDebug("Mutual-TLS is enforced, so every credential presented to authenticate a request must be bound to a client certificate, but this credential records no binding."))

		return fmt.Errorf("error validating the client certificate binding: %w", oauthelia2.ErrorToDebugRFC6749Error(err))
	}

	header := provider.GetMTLSClientCertificateHeader(ctx)

	if header == "" {
		err = errorsx.WithStack(oauthelia2.ErrInvalidToken.
			WithHint("The access token is bound to a client certificate which cannot be verified at this endpoint.").
			WithDebug("The access token is bound to a client certificate but no trusted proxy client certificate header is configured, and the connection to this endpoint is not the client's."))
	} else if _, err = oauthelia2.ValidateClientCertificateBinding(oidc.NewMTLSResourceRequest(header, values), header, x5t); err == nil {
		return nil
	}

	return fmt.Errorf("error validating the client certificate binding: %w", oauthelia2.ErrorToDebugRFC6749Error(err))
}

func handleVerifyGETAuthorizationBearerIntrospection(ctx context.Context, provider AuthzBearerIntrospectionProvider, authn *Authn, object *authorization.Object, proofs, certificates [][]byte) (username, subject, clientID string, ccs bool, level authentication.Level, err error) {
	var (
		use       oauthelia2.TokenUse
		requester oauthelia2.AccessRequester
	)

	authn.Header.Error = &oauthelia2.RFC6749Error{
		ErrorField:       "invalid_token",
		DescriptionField: errDescriptionBearerTokenInvalid,
	}
	if use, requester, err = provider.IntrospectToken(context.WithValue(ctx, oauthelia2.SkipStatelessIntrospectionContextKey, true), authn.Header.Authorization.Value(), oauthelia2.AccessToken, oidc.NewSession(), oidc.ScopeAutheliaBearerAuthz); err != nil {
		return "", "", "", false, authentication.NotAuthenticated, fmt.Errorf("error performing token introspection: %w", oauthelia2.ErrorToDebugRFC6749Error(err))
	}

	if use != oauthelia2.AccessToken {
		authn.Header.Error = oauthelia2.ErrInvalidRequest

		return "", "", "", false, authentication.NotAuthenticated, fmt.Errorf("token is not an access token")
	}

	audience := []string{authzBearerTarget(object)}

	fsession := requester.GetSession()

	var (
		client   oidc.Client
		osession *oidc.Session
		ok       bool
	)

	if osession, ok = fsession.(*oidc.Session); !ok {
		return "", "", "", false, authentication.NotAuthenticated, fmt.Errorf("introspection returned an invalid session type")
	}

	if err = handleVerifyGETAuthorizationBearerDPoP(ctx, provider, authn, object, osession, proofs); err != nil {
		return "", "", "", false, authentication.NotAuthenticated, err
	}

	if err = handleVerifyGETAuthorizationBearerMTLS(ctx, provider, osession, certificates); err != nil {
		return "", "", "", false, authentication.NotAuthenticated, err
	}

	if client, err = provider.GetRegisteredClient(ctx, osession.ClientID); err != nil || client == nil {
		return "", "", "", false, authentication.NotAuthenticated, fmt.Errorf("client id '%s' is not registered", osession.ClientID)
	}

	if !client.GetScopes().Has(oidc.ScopeAutheliaBearerAuthz) {
		return "", "", "", false, authentication.NotAuthenticated, fmt.Errorf("client id '%s' is registered but does not permit the '%s' scope", osession.ClientID, oidc.ScopeAutheliaBearerAuthz)
	}

	strategyAudience, strategyResource := oauthelia2.GetAudienceStrategy(ctx, provider, client), oauthelia2.GetResourceStrategy(ctx, provider, client)

	if !oidc.AudienceMatchesRequester(strategyAudience, strategyResource, requester, audience) {
		return "", "", "", false, authentication.NotAuthenticated, fmt.Errorf("the granted audience and resource does not match the request to '%s'", audience[0])
	}

	if !oidc.AudienceMatchesGrantedAudienceOrResource(strategyAudience, client.GetAudience(), strategyResource, client.GetResource(), audience) {
		return "", "", "", false, authentication.NotAuthenticated, fmt.Errorf("client id '%s' is registered but does not permit an audience for the url '%s'", osession.ClientID, audience[0])
	}

	if osession.DefaultSession == nil || osession.Claims == nil {
		return "", "", "", false, authentication.NotAuthenticated, fmt.Errorf("introspection returned a session missing required values")
	}

	authn.Header.Error = nil

	if osession.ClientCredentials {
		return "", "", osession.ClientID, true, authentication.OneFactor, nil
	}

	if authorization.NewAuthenticationMethodsReferencesFromClaim(osession.DefaultSession.Claims.AuthenticationMethodsReferences).MultiFactorAuthentication() {
		level = authentication.TwoFactor
	} else {
		level = authentication.OneFactor
	}

	return osession.Username, osession.GetStorageSubject(), "", false, level, nil
}

func authzBearerTarget(object *authorization.Object) (target string) {
	target, _, _ = strings.Cut(object.CanonicalURI, "?")

	return target
}
