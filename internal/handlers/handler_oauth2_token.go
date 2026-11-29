// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"net/http"
	"net/url"

	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/handler/rfc8693"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/oidc"
)

// OAuth2TokenPOST handles POST requests to the OpenID Connect 1.0 Token endpoint.
//
// https://openid.net/specs/openid-connect-core-1_0.html#TokenEndpoint
func OAuth2TokenPOST(ctx *middlewares.AutheliaCtx, rw http.ResponseWriter, req *http.Request) {
	var (
		issuer    *url.URL
		requester oauthelia2.AccessRequester
		responder oauthelia2.AccessResponder
		err       error
	)

	if issuer, err = ctx.IssuerURL(); err != nil {
		rfc := oidc.ErrEffectiveIssuer.WithWrap(err)

		ctx.GetLogger().WithError(err).Errorf("Access Request could not be processed: %s", oauthelia2.ErrorToDebugRFC6749Error(rfc))

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, rfc)

		return
	}

	session := oidc.NewSessionWithIssuerAndRequestedAt(ctx, issuer, ctx.GetClock().Now())

	if requester, err = ctx.Providers.OpenIDConnect.NewAccessRequest(ctx, req, session); err != nil {
		ctx.GetLogger().Errorf("Access Request failed with error: %s", oauthelia2.ErrorToDebugRFC6749Error(err))

		switch grantType := req.PostForm.Get(oidc.FormParameterGrantType); {
		case grantType == oidc.GrantTypeTokenExchange:
			logOAuth2TokenExchange(ctx, requester, nil, err)
		case isOAuth2IDJAGRedeemGrantType(grantType):
			logOAuth2IDJAGRedeem(ctx, requester, nil, err)
		}

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

		return
	}

	if !session.ValidIssuer(issuer) {
		err = oauthelia2.ErrInvalidRequest.WithDebug("The original request and the access request occurred at endpoints where the effective issuer did not match.")

		ctx.GetLogger().WithError(err).Errorf("Access Request with id '%s' could not be processed: %s", requester.GetID(), oauthelia2.ErrorToDebugRFC6749Error(err))

		logOAuth2TokenGrant(ctx, requester, nil, err)

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

		return
	}

	ctx.GetLogger().Debugf("Access Request with id '%s' is being processed", requester.GetID())

	client, ok := requester.GetClient().(oidc.Client)
	if !ok {
		err = oauthelia2.ErrServerError.WithDebug("The requester contained an unknown client implementation")

		ctx.GetLogger().Errorf("Access Response for Request with id '%s' failed with error: %s", requester.GetID(), oauthelia2.ErrorToDebugRFC6749Error(err))

		logOAuth2TokenGrant(ctx, requester, nil, err)

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

		return
	}

	ctx.GetLogger().
		WithFields(map[string]any{
			"access_request_id":                       requester.GetID(),
			"client_id":                               client.GetID(),
			"subject":                                 session.Subject,
			"access_token_signed_response_kid":        client.GetAccessTokenSignedResponseKeyID(),
			"access_token_signed_response_alg":        client.GetAccessTokenSignedResponseAlg(),
			"access_token_encrypted_response_kid":     client.GetAccessTokenEncryptedResponseKeyID(),
			"access_token_encrypted_response_alg":     client.GetAccessTokenEncryptedResponseAlg(),
			"access_token_encrypted_response_enc":     client.GetAccessTokenEncryptedResponseEnc(),
			"enable_jwt_profile_oauth2_access_tokens": client.GetEnableJWTProfileOAuthAccessTokens(),
		}).
		Trace("Access Request is being handled by a provider")

	ctx.GetLogger().Debugf("Access Request with id '%s' on client with id '%s' is being processed", requester.GetID(), client.GetID())

	if handled := handleOAuth2TokenHydration(ctx, rw, requester, client, requester.GetSession().(*oidc.Session)); handled {
		return
	}

	ctx.GetLogger().Tracef("Access Request with id '%s' on client with id '%s' response is being generated for session with type '%T'", requester.GetID(), client.GetID(), requester.GetSession())

	if responder, err = ctx.Providers.OpenIDConnect.NewAccessResponse(ctx, requester); err != nil {
		ctx.GetLogger().Errorf("Access Response for Request with id '%s' failed to be created with error: %s", requester.GetID(), oauthelia2.ErrorToDebugRFC6749Error(err))

		logOAuth2TokenGrant(ctx, requester, nil, err)

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

		return
	}

	logOAuth2TokenGrant(ctx, requester, responder, nil)

	ctx.GetLogger().Debugf("Access Request with id '%s' on client with id '%s' has successfully been processed", requester.GetID(), client.GetID())

	ctx.GetLogger().Tracef("Access Request with id '%s' on client with id '%s' produced the following claims: %+v", requester.GetID(), client.GetID(), oidc.AccessResponderToClearMap(responder))

	ctx.Providers.OpenIDConnect.WriteAccessResponse(ctx, rw, requester, responder)
}

func handleOAuth2TokenHydration(ctx *middlewares.AutheliaCtx, rw http.ResponseWriter, requester oauthelia2.AccessRequester, client oidc.Client, session *oidc.Session) (handled bool) {
	var err error

	if requester.GetGrantTypes().ExactOne(oidc.GrantTypeClientCredentials) {
		if err = oidc.HydrateClientCredentialsFlowSessionWithAccessRequest(ctx, client, session); err != nil {
			ctx.GetLogger().
				WithFields(map[string]any{"oauth2_access_request_id": requester.GetID()}).
				WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
				Error("Access Request encountered an error while trying to hydrate the Client Credentials Flow claims")

			ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

			return true
		}

		if err = oidc.PopulateClientCredentialsFlowRequester(ctx, ctx.Providers.OpenIDConnect, client, requester); err != nil {
			ctx.GetLogger().
				WithFields(map[string]any{"oauth2_access_request_id": requester.GetID()}).
				WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
				Error("Access Request encountered an error while trying to populate the Client Credentials Flow requester")

			ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

			return true
		}

		return false
	}

	if err = handleOAuth2TokenGrantHydration(ctx, requester, client, session); err != nil {
		logOAuth2TokenGrant(ctx, requester, nil, err)

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

		return true
	}

	var detailer oidc.UserDetailer

	if detailer, handled = handleOAuth2TokenUser(ctx, rw, requester, client, session); handled {
		return true
	}

	if handled = handleOAuth2TokenRefreshIDTokenClaims(ctx, rw, requester, client, session, detailer); handled {
		return true
	}

	if client.GetEnableJWTProfileOAuthAccessTokens() && !isOAuth2TokenIDJAGIssueRequest(ctx, requester) {
		scopes := handleOAuth2TokenGrantedScopes(requester, session)

		ctx.GetLogger().WithFields(map[string]any{"subject": session.Subject, "scope": scopes}).Debug("Hydrate JWT Profile Access Token claims")

		if detailer == nil {
			ctx.GetLogger().
				WithFields(map[string]any{"oauth2_access_request_id": requester.GetID()}).
				Trace("Access Request JWT Profile Claims Processing Skipped as no subject was provided")

			return false
		}

		extra := map[string]any{}

		if err = client.GetClaimsStrategy().HydrateAccessTokenClaims(ctx, ctx.Providers.OpenIDConnect.GetScopeStrategy(ctx), client, scopes, nil, nil, detailer, requester.GetRequestedAt(), ctx.GetClock().Now(), nil, extra); err != nil {
			ctx.GetLogger().
				WithFields(map[string]any{"oauth2_access_request_id": requester.GetID()}).
				WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
				Error("Access Request encountered an error while trying to hydrate the JWT Profile Access Token claims")

			logOAuth2TokenGrant(ctx, requester, nil, err)

			ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

			return true
		}

		ctx.GetLogger().WithFields(map[string]any{"extra": extra}).Debug("Access Request JWT Profile Claims Result")

		if len(extra) != 0 {
			if session.AccessToken == nil {
				session.AccessToken = &oidc.AccessTokenSession{
					Headers: map[string]any{},
					Claims:  extra,
				}
			} else {
				session.AccessToken.Claims = extra
			}
		}
	}

	return false
}

func handleOAuth2TokenGrantedScopes(requester oauthelia2.AccessRequester, session *oidc.Session) oauthelia2.Arguments {
	if scopes := requester.GetGrantedScopes(); len(scopes) != 0 || requester.GetGrantTypes().ExactOne(oidc.GrantTypeRefreshToken) {
		return scopes
	}

	if session.GrantedScopes != nil {
		return session.GrantedScopes
	}

	return requester.GetRequestedScopes()
}

func handleOAuth2TokenRefreshIDTokenClaims(ctx *middlewares.AutheliaCtx, rw http.ResponseWriter, requester oauthelia2.AccessRequester, client oidc.Client, session *oidc.Session, detailer oidc.UserDetailer) (handled bool) {
	if detailer == nil || session.DefaultSession == nil || session.Claims == nil ||
		!requester.GetGrantTypes().ExactOne(oidc.GrantTypeRefreshToken) || !requester.GetGrantedScopes().Has(oidc.ScopeOpenID) {
		return false
	}

	extra := map[string]any{}

	if err := client.GetClaimsStrategy().HydrateIDTokenClaims(ctx, ctx.Providers.OpenIDConnect.GetScopeStrategy(ctx), client, requester.GetGrantedScopes(), session.GrantedClaims, session.ClaimRequests.GetIDTokenRequests(), detailer, session.GetRequestedAt(), ctx.GetClock().Now(), nil, extra, false); err != nil {
		ctx.GetLogger().
			WithFields(map[string]any{"oauth2_access_request_id": requester.GetID()}).
			WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
			Error("Access Request encountered an error while trying to hydrate the refreshed ID Token claims")

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

		return true
	}

	session.Claims.Extra = extra

	return false
}

func handleOAuth2TokenUser(ctx *middlewares.AutheliaCtx, rw http.ResponseWriter, requester oauthelia2.AccessRequester, client oidc.Client, session *oidc.Session) (detailer oidc.UserDetailer, handled bool) {
	if len(session.Subject) == 0 {
		return nil, false
	}

	var err error

	if detailer, err = oidc.UserDetailerFromSubjectString(ctx, session.Subject); err != nil {
		ctx.GetLogger().
			WithFields(map[string]any{"oauth2_access_request_id": requester.GetID()}).
			WithError(err).
			Error("Access Request encountered an error while trying to load the user the grant was issued to")

		if errors.Is(err, authentication.ErrUserNotFound) {
			err = oauthelia2.ErrInvalidGrant.WithDebug("The user the grant was issued to could not be found or is disabled.")
		} else {
			err = oauthelia2.ErrServerError.WithDebugf("Error occurred loading the user the grant was issued to: %v.", err)
		}

		logOAuth2TokenGrant(ctx, requester, nil, err)

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

		return nil, true
	}

	policy := client.GetAuthorizationPolicy()

	required, determined := policy.GetRequiredLevelWithoutNetwork(authorization.Subject{Username: detailer.GetUsername(), Groups: detailer.GetGroups()})

	switch {
	case !determined:
		ctx.GetLogger().
			WithFields(map[string]any{"oauth2_access_request_id": requester.GetID(), logging.FieldAuthorizationPolicy: policy.Name}).
			Debug("Access Request client authorization policy check skipped as the policy depends on the network of the user")

		return detailer, false
	case required == authorization.Denied:
		err = oauthelia2.ErrInvalidGrant.WithDebug("The client authorization policy does not permit the user the grant was issued to.")
	case session.AuthenticationLevel != authentication.NotAuthenticated && !authorization.IsAuthLevelSufficient(session.AuthenticationLevel, required):
		err = oauthelia2.ErrInvalidGrant.WithDebugf("The client authorization policy requires the '%s' authorization level but the grant was authorized at the '%s' authentication level.", required, session.AuthenticationLevel)
	default:
		return detailer, false
	}

	ctx.GetLogger().
		WithFields(map[string]any{"oauth2_access_request_id": requester.GetID(), logging.FieldUsername: detailer.GetUsername(), logging.FieldGroups: detailer.GetGroups(), logging.FieldAuthorizationPolicy: policy.Name}).
		WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
		Error("Access Request was refused as the client authorization policy does not permit the user the grant was issued to")

	logOAuth2TokenGrant(ctx, requester, nil, err)

	ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

	return nil, true
}

func isOAuth2TokenIDJAGIssueRequest(ctx *middlewares.AutheliaCtx, requester oauthelia2.AccessRequester) bool {
	return requester.GetGrantTypes().ExactOne(oidc.GrantTypeTokenExchange) && rfc8693.IsIDJAGRequest(ctx, requester, ctx.Providers.OpenIDConnect)
}

func handleOAuth2TokenGrantHydration(ctx *middlewares.AutheliaCtx, requester oauthelia2.AccessRequester, client oidc.Client, session *oidc.Session) (err error) {
	switch grants := requester.GetGrantTypes(); {
	case grants.ExactOne(oidc.GrantTypeTokenExchange):
		return handleOAuth2TokenExchangeHydration(ctx, requester, client, session)
	case grants.ExactOne(oidc.GrantTypeJWTBearer), grants.ExactOne(oidc.GrantTypeJWTDPoP):
		_, err = handleOAuth2IDJAGRedeemPolicy(ctx, requester, client, session)

		return err
	default:
		return nil
	}
}

func logOAuth2TokenGrant(ctx *middlewares.AutheliaCtx, requester oauthelia2.AccessRequester, responder oauthelia2.AccessResponder, err error) {
	if requester == nil {
		return
	}

	switch grants := requester.GetGrantTypes(); {
	case grants.ExactOne(oidc.GrantTypeTokenExchange):
		logOAuth2TokenExchange(ctx, requester, responder, err)
	case grants.ExactOne(oidc.GrantTypeJWTBearer), grants.ExactOne(oidc.GrantTypeJWTDPoP):
		logOAuth2IDJAGRedeem(ctx, requester, responder, err)
	}
}

func handleOAuth2TokenExchangeHydration(ctx *middlewares.AutheliaCtx, requester oauthelia2.AccessRequester, client oidc.Client, session *oidc.Session) (err error) {
	// The RFC 8693 token type handlers load the subject token into a fresh session, so the identity of the client
	// performing the exchange and of the subject have to be established before the token is issued.
	oidc.HydrateTokenExchangeSessionWithRequestingClient(client, session)

	var details *authentication.UserDetailsExtended

	if details, err = handleOAuth2TokenExchangePolicy(ctx, requester, client, session); err != nil {
		return err
	}

	if rfc8693.IsIDJAGRequest(ctx, requester, ctx.Providers.OpenIDConnect) {
		return handleOAuth2IDJAGIssuePolicy(ctx, requester, session, details)
	}

	return nil
}
