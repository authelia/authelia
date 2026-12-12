// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"net/http"
	"net/url"
	"time"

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

	defer func() {
		logOAuth2TokenGrant(ctx, requester, responder, err)
	}()

	if issuer, err = ctx.IssuerURL(); err != nil {
		rfc := oidc.ErrEffectiveIssuer.WithWrap(err)

		ctx.GetLogger().WithError(err).Errorf("Access Request could not be processed: %s", oauthelia2.ErrorToDebugRFC6749Error(rfc))

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, rfc)

		return
	}

	session := oidc.NewSessionWithIssuerAndRequestedAt(ctx, issuer, ctx.GetClock().Now())

	if requester, err = ctx.Providers.OpenIDConnect.NewAccessRequest(ctx, req, session); err != nil {
		ctx.GetLogger().Errorf("Access Request failed with error: %s", oauthelia2.ErrorToDebugRFC6749Error(err))

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

		return
	}

	if !session.ValidIssuer(issuer) {
		err = oauthelia2.ErrInvalidRequest.WithDebug("The original request and the access request occurred at endpoints where the effective issuer did not match.")

		ctx.GetLogger().WithError(err).Errorf("Access Request with id '%s' could not be processed: %s", requester.GetID(), oauthelia2.ErrorToDebugRFC6749Error(err))

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

		return
	}

	ctx.GetLogger().Debugf("Access Request with id '%s' is being processed", requester.GetID())

	client, ok := requester.GetClient().(oidc.Client)
	if !ok {
		err = oauthelia2.ErrServerError.WithDebug("The requester contained an unknown client implementation")

		ctx.GetLogger().Errorf("Access Response for Request with id '%s' failed with error: %s", requester.GetID(), oauthelia2.ErrorToDebugRFC6749Error(err))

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

	if err = handleOAuth2TokenHydration(ctx, requester, client, requester.GetSession().(*oidc.Session)); err != nil {
		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

		return
	}

	ctx.GetLogger().Tracef("Access Request with id '%s' on client with id '%s' response is being generated for session with type '%T'", requester.GetID(), client.GetID(), requester.GetSession())

	if responder, err = ctx.Providers.OpenIDConnect.NewAccessResponse(ctx, requester); err != nil {
		ctx.GetLogger().Errorf("Access Response for Request with id '%s' failed to be created with error: %s", requester.GetID(), oauthelia2.ErrorToDebugRFC6749Error(err))

		ctx.Providers.OpenIDConnect.WriteAccessError(ctx, rw, requester, err)

		return
	}

	ctx.GetLogger().Debugf("Access Request with id '%s' on client with id '%s' has successfully been processed", requester.GetID(), client.GetID())

	ctx.GetLogger().Tracef("Access Request with id '%s' on client with id '%s' produced the following claims: %+v", requester.GetID(), client.GetID(), oidc.AccessResponderToClearMap(responder))

	ctx.Providers.OpenIDConnect.WriteAccessResponse(ctx, rw, requester, responder)
}

func handleOAuth2TokenHydration(ctx *middlewares.AutheliaCtx, requester oauthelia2.AccessRequester, client oidc.Client, session *oidc.Session) (err error) {
	if requester.GetGrantTypes().ExactOne(oidc.GrantTypeClientCredentials) {
		if err = oidc.HydrateClientCredentialsFlowSessionWithAccessRequest(ctx, client, session); err != nil {
			ctx.GetLogger().
				WithFields(map[string]any{"oauth2_access_request_id": requester.GetID()}).
				WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
				Error("Access Request encountered an error while trying to hydrate the Client Credentials Flow claims")

			return err
		}

		if err = oidc.PopulateClientCredentialsFlowRequester(ctx, ctx.Providers.OpenIDConnect, client, requester); err != nil {
			ctx.GetLogger().
				WithFields(map[string]any{"oauth2_access_request_id": requester.GetID()}).
				WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
				Error("Access Request encountered an error while trying to populate the Client Credentials Flow requester")

			return err
		}

		return nil
	}

	var detailer oidc.UserDetailer

	if detailer, err = handleOAuth2TokenGrantHydration(ctx, requester, client, session); err != nil {
		return err
	}

	if err = handleOAuth2TokenRefreshIDTokenClaims(ctx, requester, client, session, detailer); err != nil {
		return err
	}

	if client.GetEnableJWTProfileOAuthAccessTokens() && !isOAuth2TokenIDJAGIssueRequest(ctx, requester) {
		scopes := handleOAuth2TokenGrantedScopes(requester, session)

		ctx.GetLogger().WithFields(map[string]any{"subject": session.Subject, "scope": scopes}).Debug("Hydrate JWT Profile Access Token claims")

		if detailer == nil {
			ctx.GetLogger().
				WithFields(map[string]any{"oauth2_access_request_id": requester.GetID()}).
				Trace("Access Request JWT Profile Claims Processing Skipped as no subject was provided")

			return nil
		}

		extra := map[string]any{}

		var updated time.Time

		if updated, err = handleOAuth2TokenUserDetailsUpdatedAt(ctx, requester, detailer); err != nil {
			return err
		}

		if err = client.GetClaimsStrategy().HydrateAccessTokenClaims(ctx, ctx.Providers.OpenIDConnect.GetScopeStrategy(ctx), client, scopes, nil, nil, detailer, requester.GetRequestedAt(), updated, nil, extra); err != nil {
			ctx.GetLogger().
				WithFields(map[string]any{"oauth2_access_request_id": requester.GetID()}).
				WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
				Error("Access Request encountered an error while trying to hydrate the JWT Profile Access Token claims")

			return err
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

	return nil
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

func handleOAuth2TokenUserDetailsUpdatedAt(ctx *middlewares.AutheliaCtx, requester oauthelia2.AccessRequester, detailer oidc.UserDetailer) (updated time.Time, err error) {
	if updated, err = oidc.UserDetailsUpdatedAt(ctx, detailer); err != nil {
		ctx.GetLogger().
			WithFields(map[string]any{"oauth2_access_request_id": requester.GetID()}).
			WithError(err).
			Error("Access Request encountered an error while trying to determine when the user details were last updated")

		return time.Time{}, oauthelia2.ErrServerError.WithDebugf("Error occurred determining when the user details were last updated: %v.", err)
	}

	return updated, nil
}

func handleOAuth2TokenRefreshIDTokenClaims(ctx *middlewares.AutheliaCtx, requester oauthelia2.AccessRequester, client oidc.Client, session *oidc.Session, detailer oidc.UserDetailer) (err error) {
	if detailer == nil || session.DefaultSession == nil || session.Claims == nil ||
		!requester.GetGrantTypes().ExactOne(oidc.GrantTypeRefreshToken) || !requester.GetGrantedScopes().Has(oidc.ScopeOpenID) {
		return nil
	}

	extra := map[string]any{}

	var updated time.Time

	if updated, err = handleOAuth2TokenUserDetailsUpdatedAt(ctx, requester, detailer); err != nil {
		return err
	}

	if err = client.GetClaimsStrategy().HydrateIDTokenClaims(ctx, ctx.Providers.OpenIDConnect.GetScopeStrategy(ctx), client, requester.GetGrantedScopes(), session.GrantedClaims, session.ClaimRequests.GetIDTokenRequests(), detailer, session.GetRequestedAt(), updated, nil, extra, false); err != nil {
		ctx.GetLogger().
			WithFields(map[string]any{"oauth2_access_request_id": requester.GetID()}).
			WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
			Error("Access Request encountered an error while trying to hydrate the refreshed ID Token claims")

		return err
	}

	session.Claims.Extra = extra

	return nil
}

func handleOAuth2TokenUser(ctx *middlewares.AutheliaCtx, requester oauthelia2.AccessRequester, client oidc.Client, session *oidc.Session) (detailer oidc.UserDetailer, err error) {
	if len(session.Subject) == 0 {
		return nil, nil
	}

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

		return nil, err
	}

	policy, required := getOAuth2TokenEndpointRequiredLevelForGrant(client, detailer, session)

	switch {
	case required == authorization.Denied:
		err = oauthelia2.ErrInvalidGrant.WithDebug("The client authorization policy does not permit the user the grant was issued to.")
	case session.AuthenticationLevel != authentication.NotAuthenticated && !authorization.IsAuthLevelSufficient(session.AuthenticationLevel, required):
		err = oauthelia2.ErrInvalidGrant.WithDebugf("The client authorization policy requires the '%s' authorization level but the grant was authorized at the '%s' authentication level.", required, session.AuthenticationLevel)
	default:
		return detailer, nil
	}

	ctx.GetLogger().
		WithFields(map[string]any{"oauth2_access_request_id": requester.GetID(), logging.FieldUsername: detailer.GetUsername(), logging.FieldGroups: detailer.GetGroups(), logging.FieldAuthorizationPolicy: policy.Name}).
		WithError(oauthelia2.ErrorToDebugRFC6749Error(err)).
		Error("Access Request was refused as the client authorization policy does not permit the user the grant was issued to")

	return nil, err
}

func getOAuth2TokenEndpointRequiredLevel(client oidc.Client, detailer oidc.UserDetailer) (policy oidc.ClientAuthorizationPolicy, required authorization.Level) {
	policy = client.GetAuthorizationPolicy()

	return policy, policy.GetRequiredLevelStrictestNetwork(authorization.Subject{Username: detailer.GetUsername(), Groups: detailer.GetGroups()})
}

func getOAuth2TokenEndpointRequiredLevelForGrant(client oidc.Client, detailer oidc.UserDetailer, session *oidc.Session) (policy oidc.ClientAuthorizationPolicy, required authorization.Level) {
	policy = client.GetAuthorizationPolicy()

	subject := authorization.Subject{Username: detailer.GetUsername(), Groups: detailer.GetGroups()}

	if session.AuthorizationIP == nil {
		return policy, policy.GetRequiredLevelLenientNetwork(subject)
	}

	subject.IP = session.AuthorizationIP

	return policy, policy.GetRequiredLevel(subject)
}

func isOAuth2TokenIDJAGIssueRequest(ctx *middlewares.AutheliaCtx, requester oauthelia2.AccessRequester) bool {
	return requester.GetGrantTypes().ExactOne(oidc.GrantTypeTokenExchange) && rfc8693.IsIDJAGRequest(ctx, requester, ctx.Providers.OpenIDConnect)
}

func handleOAuth2TokenGrantHydration(ctx *middlewares.AutheliaCtx, requester oauthelia2.AccessRequester, client oidc.Client, session *oidc.Session) (detailer oidc.UserDetailer, err error) {
	var details *authentication.UserDetailsExtended

	// The token exchange and identity assertion policies resolve the user and apply the client authorization policy, so
	// the user is not resolved a second time.
	switch grants := requester.GetGrantTypes(); {
	case grants.ExactOne(oidc.GrantTypeTokenExchange):
		details, err = handleOAuth2TokenExchangeHydration(ctx, requester, client, session)
	case grants.ExactOne(oidc.GrantTypeJWTBearer), grants.ExactOne(oidc.GrantTypeJWTDPoP):
		details, err = handleOAuth2IDJAGRedeemPolicy(ctx, requester, client, session)
	default:
		return handleOAuth2TokenUser(ctx, requester, client, session)
	}

	if err != nil || details == nil {
		return nil, err
	}

	return details, nil
}

func logOAuth2TokenGrant(ctx *middlewares.AutheliaCtx, requester oauthelia2.AccessRequester, responder oauthelia2.AccessResponder, err error) {
	logOAuth2TokenExchange(ctx, requester, responder, err)
	logOAuth2IDJAGRedeem(ctx, requester, responder, err)
}

func handleOAuth2TokenExchangeHydration(ctx *middlewares.AutheliaCtx, requester oauthelia2.AccessRequester, client oidc.Client, session *oidc.Session) (details *authentication.UserDetailsExtended, err error) {
	// The RFC 8693 token type handlers load the subject token into a fresh session, so the identity of the client
	// performing the exchange and of the subject have to be established before the token is issued.
	oidc.HydrateTokenExchangeSessionWithRequestingClient(client, session)

	if details, err = handleOAuth2TokenExchangePolicy(ctx, requester, client, session); err != nil {
		return nil, err
	}

	if rfc8693.IsIDJAGRequest(ctx, requester, ctx.Providers.OpenIDConnect) {
		if err = handleOAuth2IDJAGIssuePolicy(ctx, requester, session, details); err != nil {
			return nil, err
		}
	}

	return details, nil
}
