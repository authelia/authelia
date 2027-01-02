// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/handler/openid"
	fjwt "authelia.com/provider/oauth2/token/jwt"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
)

const (
	testOIDCTokenExchangeID = "token-exchange"
	testOIDCActorID         = "actor"
)

//nolint:gosec // These are form parameter names, not credentials.
const (
	testOIDCFormParameterSubjectToken       = "subject_token"
	testOIDCFormParameterSubjectTokenType   = "subject_token_type"
	testOIDCFormParameterRequestedTokenType = "requested_token_type"
	testOIDCFormParameterIssuedTokenType    = "issued_token_type"
	testOIDCFormParameterActorToken         = "actor_token"
	testOIDCFormParameterActorTokenType     = "actor_token_type"
	testOIDCFormParameterRefreshToken       = "refresh_token"
)

// testOIDCTokenExchangeMutator adjusts the provider and client configurations of a Token Exchange test before the
// provider is created.
type testOIDCTokenExchangeMutator func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient)

// TestOAuth2TokenPOSTTokenExchange drives a real RFC 8693 Token Exchange through the provider: the subject token is
// obtained via the Authorization Code Flow as one client, then exchanged by a second client.
func TestOAuth2TokenPOSTTokenExchange(t *testing.T) {
	impersonationMutator := func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
		exchange.ImpersonationAllowed = true
	}

	t.Run("ShouldIssueFreshIDTokenFromOwnIDToken", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.GrantTypes = append(exchange.GrantTypes, oidc.GrantTypeAuthorizationCode)
			exchange.ResponseTypes = []string{oidc.ResponseTypeAuthorizationCodeFlow}
			exchange.RedirectURIs = []string{testOIDCRedirectURI}
			exchange.ConsentMode = "implicit"
			exchange.SubjectTokenTypesSupported = []string{oidc.TokenTypeIDToken}
			exchange.OwnIDTokenExchangeAllowed = true
		})

		subject, ok := mustGetTestOIDCClientTokenResponse(t, mock, testOIDCTokenExchangeID)["id_token"].(string)

		require.True(t, ok)

		original := mustDecodeTestJWTClaims(t, subject)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
			testOIDCFormParameterGrantType:          []string{oidc.GrantTypeTokenExchange},
			oidc.FormParameterClientID:              []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret:       []string{testOIDCClientSecretValue},
			testOIDCFormParameterSubjectToken:       []string{subject},
			testOIDCFormParameterSubjectTokenType:   []string{oidc.TokenTypeIDToken},
			testOIDCFormParameterRequestedTokenType: []string{oidc.TokenTypeIDToken},
		})

		OAuth2TokenPOST(mock.Ctx, rw, r)

		response := getTestOAuth2ErrorResponse(t, rw)

		require.Equal(t, http.StatusOK, rw.Code, response)

		assert.Equal(t, oidc.TokenTypeIDToken, response[testOIDCFormParameterIssuedTokenType])

		token, ok := response["access_token"].(string)

		require.True(t, ok)

		claims := mustDecodeTestJWTClaims(t, token)

		assert.Equal(t, testOIDCTokenExchangeID, claims[oidc.ClaimAuthorizedParty], "the 'azp' claim must identify the client which requested the exchange")
		assert.Contains(t, mustGetTestJWTAudience(t, claims), testOIDCTokenExchangeID, "the 'aud' claim must include the client which requested the exchange")
		assert.NotContains(t, mustGetTestJWTAudience(t, claims), testOIDCAuthorizationCodeID, "the 'aud' claim must not include the client the subject token was issued to")
		assert.NotEmpty(t, claims[oidc.ClaimSubject])
		assert.Equal(t, original[oidc.ClaimSubject], claims[oidc.ClaimSubject], "the 'sub' claim must be preserved")
		assert.NotEmpty(t, claims[oidc.ClaimJWTID])
		assert.NotEqual(t, original[oidc.ClaimJWTID], claims[oidc.ClaimJWTID], "the exchanged ID Token must be newly minted")
		assert.NotEqual(t, subject, token)
		assert.Contains(t, claims, oidc.ClaimAuthenticationTime, "an exchanged ID Token must remain exchangeable")
	})

	t.Run("ShouldAttributeExchangedJWTProfileAccessTokenToRequestingClient", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			config.Discovery.JWTResponseAccessTokens = true

			exchange.AccessTokenSignedResponseAlg = oidc.SigningAlgRSAUsingSHA256
			exchange.AccessTokenSignedResponseKeyID = testOIDCKeyID
			exchange.ImpersonationAllowed = true
		})

		subject := mustGetTestOIDCSubjectAccessToken(t, mock)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
			testOIDCFormParameterGrantType:          []string{oidc.GrantTypeTokenExchange},
			oidc.FormParameterClientID:              []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret:       []string{testOIDCClientSecretValue},
			testOIDCFormParameterSubjectToken:       []string{subject},
			testOIDCFormParameterSubjectTokenType:   []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterRequestedTokenType: []string{oidc.TokenTypeAccessToken},
		})

		OAuth2TokenPOST(mock.Ctx, rw, r)

		response := getTestOAuth2ErrorResponse(t, rw)

		require.Equal(t, http.StatusOK, rw.Code, response)

		token, ok := response["access_token"].(string)

		require.True(t, ok)

		claims := mustDecodeTestJWTClaims(t, token)

		assert.Equal(t, testOIDCTokenExchangeID, claims[oidc.ClaimClientIdentifier], "the 'client_id' claim must identify the client which requested the exchange")
	})

	t.Run("ShouldExchangeAccessTokenForUsableAccessToken", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator)

		subject := mustGetTestOIDCSubjectAccessToken(t, mock)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
			testOIDCFormParameterGrantType:          []string{oidc.GrantTypeTokenExchange},
			oidc.FormParameterClientID:              []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret:       []string{testOIDCClientSecretValue},
			testOIDCFormParameterSubjectToken:       []string{subject},
			testOIDCFormParameterSubjectTokenType:   []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterRequestedTokenType: []string{oidc.TokenTypeAccessToken},
		})

		OAuth2TokenPOST(mock.Ctx, rw, r)

		response := getTestOAuth2ErrorResponse(t, rw)

		require.Equal(t, http.StatusOK, rw.Code, response)

		assert.Equal(t, oidc.TokenTypeAccessToken, response[testOIDCFormParameterIssuedTokenType])
		assert.Equal(t, "bearer", response["token_type"])

		token, ok := response["access_token"].(string)

		require.True(t, ok)
		require.NotEmpty(t, token)

		assert.NotEqual(t, subject, token)

		rwi, ri := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCIntrospectionEndpoint, url.Values{
			testOIDCFormParameterToken:        []string{token},
			oidc.FormParameterClientID:        []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
		})

		OAuth2IntrospectionPOST(mock.Ctx, rwi, ri)

		require.Equal(t, http.StatusOK, rwi.Code)

		introspection := getTestOAuth2ErrorResponse(t, rwi)

		assert.Equal(t, true, introspection["active"], introspection)
	})

	t.Run("ShouldCarrySubjectUsernameOntoExchangedAccessToken", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator)

		subject := mustGetTestOIDCSubjectAccessToken(t, mock)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
			testOIDCFormParameterGrantType:          []string{oidc.GrantTypeTokenExchange},
			oidc.FormParameterClientID:              []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret:       []string{testOIDCClientSecretValue},
			testOIDCFormParameterSubjectToken:       []string{subject},
			testOIDCFormParameterSubjectTokenType:   []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterRequestedTokenType: []string{oidc.TokenTypeAccessToken},
		})

		OAuth2TokenPOST(mock.Ctx, rw, r)

		response := getTestOAuth2ErrorResponse(t, rw)

		require.Equal(t, http.StatusOK, rw.Code, response)

		token, ok := response["access_token"].(string)

		require.True(t, ok)

		rwi, ri := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCIntrospectionEndpoint, url.Values{
			testOIDCFormParameterToken:        []string{token},
			oidc.FormParameterClientID:        []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
		})

		OAuth2IntrospectionPOST(mock.Ctx, rwi, ri)

		require.Equal(t, http.StatusOK, rwi.Code)

		introspection := getTestOAuth2ErrorResponse(t, rwi)

		assert.Equal(t, true, introspection["active"], introspection)
		assert.Equal(t, "john", introspection["username"], introspection)
	})

	t.Run("ShouldDenyExchangeWhenSubjectClientDoesNotPermitTheRequestingClient", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			subject.SubjectTokenClientsSupported = nil
		})

		token := mustGetTestOIDCSubjectAccessToken(t, mock)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
			testOIDCFormParameterGrantType:          []string{oidc.GrantTypeTokenExchange},
			oidc.FormParameterClientID:              []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret:       []string{testOIDCClientSecretValue},
			testOIDCFormParameterSubjectToken:       []string{token},
			testOIDCFormParameterSubjectTokenType:   []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterRequestedTokenType: []string{oidc.TokenTypeAccessToken},
		})

		OAuth2TokenPOST(mock.Ctx, rw, r)

		assert.NotEqual(t, http.StatusOK, rw.Code)

		response := getTestOAuth2ErrorResponse(t, rw)

		assert.Equal(t, "invalid_request", response["error"])
		assert.Contains(t, response["error_description"], "The OAuth 2.0 client is not permitted to exchange a subject token issued to client")
	})

	t.Run("ShouldRejectCrossClientSubjectTokenWithoutRequestingClientAudience", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			subject.Audience = nil
		})

		token := mustGetTestOIDCSubjectAccessToken(t, mock)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
			testOIDCFormParameterGrantType:          []string{oidc.GrantTypeTokenExchange},
			oidc.FormParameterClientID:              []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret:       []string{testOIDCClientSecretValue},
			testOIDCFormParameterSubjectToken:       []string{token},
			testOIDCFormParameterSubjectTokenType:   []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterRequestedTokenType: []string{oidc.TokenTypeAccessToken},
		})

		OAuth2TokenPOST(mock.Ctx, rw, r)

		assert.Equal(t, http.StatusBadRequest, rw.Code)

		response := getTestOAuth2ErrorResponse(t, rw)

		assert.Equal(t, "invalid_request", response["error"])
		assert.Contains(t, response["error_description"], "The audience of a subject token does not include the OAuth 2.0 client.")
	})

	t.Run("ShouldIncludeActorClaimWhenDelegatingWithActorToken", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			config.Discovery.JWTResponseAccessTokens = true

			exchange.AccessTokenSignedResponseAlg = oidc.SigningAlgRSAUsingSHA256
			exchange.AccessTokenSignedResponseKeyID = testOIDCKeyID
			exchange.ActorTokenTypesSupported = []string{oidc.TokenTypeAccessToken}
			exchange.ActorTokenWithoutMayActAllowed = true
			subject.ActorTokenClientsSupported = []schema.IdentityProvidersOpenIDConnectClientTokenExchangePolicy{{ClientID: testOIDCTokenExchangeID}}
		})

		subject := mustGetTestOIDCSubjectAccessToken(t, mock)
		actor := mustGetTestOIDCClientAccessToken(t, mock, testOIDCActorID)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
			testOIDCFormParameterGrantType:          []string{oidc.GrantTypeTokenExchange},
			oidc.FormParameterClientID:              []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret:       []string{testOIDCClientSecretValue},
			testOIDCFormParameterSubjectToken:       []string{subject},
			testOIDCFormParameterSubjectTokenType:   []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterActorToken:         []string{actor},
			testOIDCFormParameterActorTokenType:     []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterRequestedTokenType: []string{oidc.TokenTypeAccessToken},
		})

		OAuth2TokenPOST(mock.Ctx, rw, r)

		response := getTestOAuth2ErrorResponse(t, rw)

		require.Equal(t, http.StatusOK, rw.Code, response)

		token, ok := response["access_token"].(string)

		require.True(t, ok)

		claims := mustDecodeTestJWTClaims(t, token)

		act, ok := claims[oidc.ClaimActor].(map[string]any)

		require.True(t, ok, "the 'act' claim must be present when an 'actor_token' is supplied: %v", claims)

		assert.Equal(t, testOIDCActorID, act[oidc.ClaimClientIdentifier], "the 'act' claim must identify the client the actor token was issued to")
		assert.Equal(t, mustGetTestOIDCSubject(t, mock, testOIDCActorID).String(), act[oidc.ClaimSubject], "the 'act' claim must carry the subject of the actor token")
		assert.NotEqual(t, claims[oidc.ClaimSubject], act[oidc.ClaimSubject])
	})

	t.Run("ShouldDenyDelegationWhenSubjectTokenLacksMayAct", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.ActorTokenTypesSupported = []string{oidc.TokenTypeAccessToken}
			exchange.ActorTokenWithoutMayActAllowed = false
			subject.ActorTokenClientsSupported = []schema.IdentityProvidersOpenIDConnectClientTokenExchangePolicy{{ClientID: testOIDCTokenExchangeID}}
		})

		subject := mustGetTestOIDCSubjectAccessToken(t, mock)
		actor := mustGetTestOIDCSubjectAccessToken(t, mock)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
			testOIDCFormParameterGrantType:          []string{oidc.GrantTypeTokenExchange},
			oidc.FormParameterClientID:              []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret:       []string{testOIDCClientSecretValue},
			testOIDCFormParameterSubjectToken:       []string{subject},
			testOIDCFormParameterSubjectTokenType:   []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterActorToken:         []string{actor},
			testOIDCFormParameterActorTokenType:     []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterRequestedTokenType: []string{oidc.TokenTypeAccessToken},
		})

		OAuth2TokenPOST(mock.Ctx, rw, r)

		assert.NotEqual(t, http.StatusOK, rw.Code)

		response := getTestOAuth2ErrorResponse(t, rw)

		assert.Equal(t, "invalid_request", response["error"], response)
		assert.Contains(t, response["error_description"], "may_act", response)
	})
	t.Run("ShouldRejectActorTokenWhenOwnerOnlyPermitsSubjectUse", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.ActorTokenTypesSupported = []string{oidc.TokenTypeAccessToken}
			exchange.ActorTokenWithoutMayActAllowed = true
		})

		subject := mustGetTestOIDCSubjectAccessToken(t, mock)
		actor := mustGetTestOIDCClientAccessToken(t, mock, testOIDCActorID)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
			testOIDCFormParameterGrantType:          []string{oidc.GrantTypeTokenExchange},
			oidc.FormParameterClientID:              []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret:       []string{testOIDCClientSecretValue},
			testOIDCFormParameterSubjectToken:       []string{subject},
			testOIDCFormParameterSubjectTokenType:   []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterActorToken:         []string{actor},
			testOIDCFormParameterActorTokenType:     []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterRequestedTokenType: []string{oidc.TokenTypeAccessToken},
		})

		OAuth2TokenPOST(mock.Ctx, rw, r)

		assert.NotEqual(t, http.StatusOK, rw.Code)

		response := getTestOAuth2ErrorResponse(t, rw)

		assert.Equal(t, "invalid_request", response["error"], response)
		assert.Contains(t, response["error_description"], "not permitted to exchange an actor token issued to client actor", response)
	})

	mayActMutator := func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
		config.Discovery.JWTResponseAccessTokens = true

		exchange.AccessTokenSignedResponseAlg = oidc.SigningAlgRSAUsingSHA256
		exchange.AccessTokenSignedResponseKeyID = testOIDCKeyID
		subject.TokenExchangeMayAct = &schema.IdentityProvidersOpenIDConnectClientMayAct{ClientID: testOIDCActorID}
		subject.ActorTokenClientsSupported = []schema.IdentityProvidersOpenIDConnectClientTokenExchangePolicy{{ClientID: testOIDCTokenExchangeID}}
		exchange.ActorTokenTypesSupported = []string{oidc.TokenTypeAccessToken}
		exchange.ActorTokenWithoutMayActAllowed = false
	}

	t.Run("ShouldNotRequireActorWhenMayActNotConfigured", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, mayActMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			subject.TokenExchangeMayAct = nil
			exchange.ImpersonationAllowed = true
		})

		subject := mustGetTestOIDCSubjectAccessToken(t, mock)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
			testOIDCFormParameterGrantType:          []string{oidc.GrantTypeTokenExchange},
			oidc.FormParameterClientID:              []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret:       []string{testOIDCClientSecretValue},
			testOIDCFormParameterSubjectToken:       []string{subject},
			testOIDCFormParameterSubjectTokenType:   []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterRequestedTokenType: []string{oidc.TokenTypeAccessToken},
		})

		OAuth2TokenPOST(mock.Ctx, rw, r)

		assert.Equal(t, http.StatusOK, rw.Code, getTestOAuth2ErrorResponse(t, rw))
	})

	t.Run("ShouldExchangeWithMatchingActorWhenMayActPresent", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, mayActMutator)

		subject := mustGetTestOIDCSubjectAccessToken(t, mock)
		actor := mustGetTestOIDCClientAccessToken(t, mock, testOIDCActorID)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
			testOIDCFormParameterGrantType:          []string{oidc.GrantTypeTokenExchange},
			oidc.FormParameterClientID:              []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret:       []string{testOIDCClientSecretValue},
			testOIDCFormParameterSubjectToken:       []string{subject},
			testOIDCFormParameterSubjectTokenType:   []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterActorToken:         []string{actor},
			testOIDCFormParameterActorTokenType:     []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterRequestedTokenType: []string{oidc.TokenTypeAccessToken},
		})

		OAuth2TokenPOST(mock.Ctx, rw, r)

		response := getTestOAuth2ErrorResponse(t, rw)

		require.Equal(t, http.StatusOK, rw.Code, response)

		token, ok := response["access_token"].(string)

		require.True(t, ok)

		claims := mustDecodeTestJWTClaims(t, token)

		act, ok := claims[oidc.ClaimActor].(map[string]any)

		require.True(t, ok, claims)

		assert.Equal(t, testOIDCActorID, act[oidc.ClaimClientIdentifier])
		assert.Equal(t, mustGetTestOIDCSubject(t, mock, testOIDCActorID).String(), act[oidc.ClaimSubject])
		assert.NotEqual(t, claims[oidc.ClaimSubject], act[oidc.ClaimSubject])
		assert.NotContains(t, claims, oidc.ClaimAuthorizedActor)
	})

	t.Run("ShouldRejectNonMatchingActorWhenMayActPresent", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, mayActMutator)

		subject := mustGetTestOIDCSubjectAccessToken(t, mock)
		actor := mustGetTestOIDCSubjectAccessToken(t, mock)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
			testOIDCFormParameterGrantType:          []string{oidc.GrantTypeTokenExchange},
			oidc.FormParameterClientID:              []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret:       []string{testOIDCClientSecretValue},
			testOIDCFormParameterSubjectToken:       []string{subject},
			testOIDCFormParameterSubjectTokenType:   []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterActorToken:         []string{actor},
			testOIDCFormParameterActorTokenType:     []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterRequestedTokenType: []string{oidc.TokenTypeAccessToken},
		})

		OAuth2TokenPOST(mock.Ctx, rw, r)

		assert.NotEqual(t, http.StatusOK, rw.Code)

		response := getTestOAuth2ErrorResponse(t, rw)

		assert.Equal(t, "invalid_request", response["error"], response)
	})

	t.Run("ShouldRejectExchangeWithoutActorWhenMayActPresent", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, mayActMutator)

		subject := mustGetTestOIDCSubjectAccessToken(t, mock)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
			testOIDCFormParameterGrantType:          []string{oidc.GrantTypeTokenExchange},
			oidc.FormParameterClientID:              []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret:       []string{testOIDCClientSecretValue},
			testOIDCFormParameterSubjectToken:       []string{subject},
			testOIDCFormParameterSubjectTokenType:   []string{oidc.TokenTypeAccessToken},
			testOIDCFormParameterRequestedTokenType: []string{oidc.TokenTypeAccessToken},
		})

		OAuth2TokenPOST(mock.Ctx, rw, r)

		assert.NotEqual(t, http.StatusOK, rw.Code)

		response := getTestOAuth2ErrorResponse(t, rw)

		assert.Equal(t, "invalid_request", response["error"], response)
		assert.Contains(t, response["error_description"], "may_act", response)
	})

	ownMutator := func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
		exchange.GrantTypes = append(exchange.GrantTypes, oidc.GrantTypeAuthorizationCode, oidc.GrantTypeRefreshToken)
		exchange.ResponseTypes = []string{oidc.ResponseTypeAuthorizationCodeFlow}
		exchange.RedirectURIs = []string{testOIDCRedirectURI}
		exchange.Scopes = append(exchange.Scopes, oidc.ScopeOfflineAccess)
		exchange.SubjectTokenTypesSupported = []string{oidc.TokenTypeAccessToken, oidc.TokenTypeRefreshToken}
		exchange.OwnRefreshTokenExchangeAllowed = true
	}

	idTokenMutator := func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
		exchange.GrantTypes = append(exchange.GrantTypes, oidc.GrantTypeAuthorizationCode)
		exchange.ResponseTypes = []string{oidc.ResponseTypeAuthorizationCodeFlow}
		exchange.RedirectURIs = []string{testOIDCRedirectURI}
		exchange.SubjectTokenTypesSupported = []string{oidc.TokenTypeIDToken}
		exchange.OwnIDTokenExchangeAllowed = true
	}

	preConfiguredMutator := func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
		duration := time.Hour

		exchange.ConsentMode = "pre-configured"
		exchange.ConsentPreConfiguredDuration = &duration
		exchange.ImpersonationAllowed = true
	}

	t.Run("ShouldRejectCrossClientImpersonationByDefault", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock)

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_request", response["error"], response)
		assert.Contains(t, response["error_description"], "The client is not permitted to perform impersonation; an 'actor_token' is required.", response)
	})

	t.Run("ShouldPermitCrossClientImpersonationWhenAllowed", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator)

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusOK, code, response)
	})

	t.Run("ShouldPermitOwnTokenExchangeWithoutImpersonation", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, ownMutator)

		token := mustGetTestOIDCOwnRefreshToken(t, mock)

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeRefreshToken))

		assert.Equal(t, http.StatusOK, code, response)
	})

	t.Run("ShouldTreatIDTokenSubjectAsOwnToken", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, idTokenMutator)

		token, ok := mustGetTestOIDCClientTokenResponse(t, mock, testOIDCTokenExchangeID)["id_token"].(string)

		require.True(t, ok)

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeIDToken))

		assert.Equal(t, http.StatusOK, code, response)
	})

	t.Run("ShouldRejectCrossClientClientCredentialsSubject", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			subject.GrantTypes = append(subject.GrantTypes, oidc.GrantTypeClientCredentials)
			subject.Scopes = append(subject.Scopes, testOIDCScopeBearerAuthz)
		})

		token := mustGetTestOIDCClientCredentialsTokenForClient(t, mock, testOIDCAuthorizationCodeID, testOIDCTokenExchangeID)

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_grant", response["error"], response)
		assert.Contains(t, response["error_description"], "A token issued via the client credentials grant may only be exchanged by the client it was issued to.", response)
	})

	t.Run("ShouldPermitOwnClientCredentialsSubject", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.GrantTypes = append(exchange.GrantTypes, oidc.GrantTypeClientCredentials)
			exchange.Scopes = append(exchange.Scopes, testOIDCScopeBearerAuthz)
			exchange.Audience = []string{"https://app.example.com"}
			exchange.OwnAccessTokenExchangeAllowed = true
		})

		token := mustGetTestOIDCClientCredentialsTokenForClient(t, mock, testOIDCTokenExchangeID, "https://app.example.com")

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken))

		require.Equal(t, http.StatusOK, code, response)

		exchanged, ok := response["access_token"].(string)

		require.True(t, ok)

		introspection := mustGetTestOIDCIntrospection(t, mock, exchanged)

		assert.Equal(t, true, introspection["active"], introspection)
		assert.Empty(t, introspection["username"], introspection)
		assert.Equal(t, testOIDCTokenExchangeID, introspection["sub"], introspection)
	})

	t.Run("ShouldRejectWhenPolicyDenied", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			config.AuthorizationPolicies = map[string]schema.IdentityProvidersOpenIDConnectPolicy{
				"deny-john": {
					DefaultPolicy: "one_factor",
					Rules: []schema.IdentityProvidersOpenIDConnectPolicyRule{
						{Policy: "deny", Subjects: schema.AccessControlRuleSubjects{{"user:" + testUsername}}},
					},
				},
			}

			exchange.AuthorizationPolicy = "deny-john"
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_grant", response["error"], response)
		assert.Contains(t, response["error_description"], "The client's authorization policy does not permit this user.", response)
	})

	t.Run("ShouldRejectWhenPolicyLevelInsufficient", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.AuthorizationPolicy = "two_factor"
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_grant", response["error"], response)
		assert.Contains(t, response["error_description"], "The authentication level of the 'subject_token' is insufficient for the client's authorization policy.", response)
	})

	networkPolicyMutator := func(defaultPolicy, networkPolicy string, cidrs ...string) testOIDCTokenExchangeMutator {
		return func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			networks := make([]*net.IPNet, len(cidrs))

			for i, cidr := range cidrs {
				_, network, err := net.ParseCIDR(cidr)

				require.NoError(t, err)

				networks[i] = network
			}

			config.AuthorizationPolicies = map[string]schema.IdentityProvidersOpenIDConnectPolicy{
				"network": {
					DefaultPolicy: defaultPolicy,
					Rules:         []schema.IdentityProvidersOpenIDConnectPolicyRule{{Policy: networkPolicy, Networks: networks}},
				},
			}

			exchange.AuthorizationPolicy = "network"
		}
	}

	t.Run("ShouldNotLowerTheLevelWhenTheClientIPMatchesANetworkRule", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator, networkPolicyMutator("two_factor", "one_factor", "0.0.0.0/0", "::/0"))

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_grant", response["error"], response)
		assert.Contains(t, response["error_description"], "The authentication level of the 'subject_token' is insufficient for the client's authorization policy.", response)
	})

	t.Run("ShouldNotEvadeANetworkDenyRuleWhenTheClientIPDoesNotMatch", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator, networkPolicyMutator("one_factor", "deny", "192.0.2.0/24"))

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_grant", response["error"], response)
		assert.Contains(t, response["error_description"], "The client's authorization policy does not permit this user.", response)
	})

	t.Run("ShouldPermitWhenPolicyLevelSufficient", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(2))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.AuthorizationPolicy = "two_factor"
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusOK, code, response)
	})

	passkeySession := func() session.UserSession {
		us := newTestOIDCUserSession(1)

		us.AuthenticationMethodRefs = authorization.AuthenticationMethodsReferences{WebAuthn: true, WebAuthnHardware: true, WebAuthnUserVerified: true}

		return us
	}

	t.Run("ShouldPermitUserVerifiedPasskeyWhenPasskey2FAEnabled", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, passkeySession())
		defer mock.Close()

		mock.Ctx.Configuration.WebAuthn.EnablePasskey2FA = true

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.AuthorizationPolicy = "two_factor"
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusOK, code, response)
	})

	t.Run("ShouldRejectUserVerifiedPasskeyWhenPasskey2FADisabled", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, passkeySession())
		defer mock.Close()

		mock.Ctx.Configuration.WebAuthn.EnablePasskey2FA = false

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.AuthorizationPolicy = "two_factor"
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_grant", response["error"], response)
		assert.Contains(t, response["error_description"], "The authentication level of the 'subject_token' is insufficient for the client's authorization policy.", response)
	})

	t.Run("ShouldPermitFederatedTwoFactorUserViaStoredAuthenticationLevel", func(t *testing.T) {
		us := newTestOIDCUserSession(1)

		us.AuthenticationMethodRefs = authorization.AuthenticationMethodsReferences{FederatedIdentity: true, TOTP: true}

		require.Equal(t, authentication.TwoFactor, us.AuthenticationLevel(false))

		mock := mocks.NewMockAutheliaCtxWithUserSession(t, us)
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.AuthorizationPolicy = "two_factor"
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusOK, code, response)
	})

	t.Run("ShouldResolveTheSubjectUserOnce", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		user := setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator)

		token := mustGetTestOIDCSubjectAccessToken(t, mock)

		user.lookups = 0

		mock.Ctx.ResetUserValues()

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken))

		require.Equal(t, http.StatusOK, code, response)
		assert.Equal(t, 1, user.lookups)
	})

	t.Run("ShouldRejectWhenSubjectUserNoLongerExists", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		user := setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator)

		token := mustGetTestOIDCSubjectAccessToken(t, mock)

		user.remove()

		mock.Ctx.ResetUserValues()

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_grant", response["error"], response)
		assert.Contains(t, response["error_description"], "The subject of the 'subject_token' could not be resolved.", response)
	})

	t.Run("ShouldRejectCrossClientExplicitConsent", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.ConsentMode = "explicit"
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_grant", response["error"], response)
		assert.Contains(t, response["error_description"], "The client requires explicit user consent which cannot be obtained during a token exchange.", response)
	})

	t.Run("ShouldPermitCrossClientImplicitConsent", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.ConsentMode = "implicit"
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusOK, code, response)
	})

	preConfiguredCases := []struct {
		name      string
		config    model.OAuth2ConsentPreConfig
		sector    bool
		omitScope bool
		expected  int
	}{
		{
			"ShouldPermitCrossClientPreConfiguredConsentCovering",
			model.OAuth2ConsentPreConfig{ID: 1, Scopes: model.StringSlicePipeDelimited{oidc.ScopeOpenID, oidc.ScopeProfile}, Audience: model.StringSlicePipeDelimited{testOIDCTokenExchangeID}},
			false,
			false,
			http.StatusOK,
		},
		{
			"ShouldPermitCrossClientPreConfiguredConsentCoveringWithDifferentSector",
			model.OAuth2ConsentPreConfig{ID: 1, Scopes: model.StringSlicePipeDelimited{oidc.ScopeOpenID, oidc.ScopeProfile}},
			true,
			false,
			http.StatusOK,
		},
		{
			"ShouldRejectCrossClientPreConfiguredConsentPartialScopes",
			model.OAuth2ConsentPreConfig{ID: 1, Scopes: model.StringSlicePipeDelimited{oidc.ScopeOpenID}, Audience: model.StringSlicePipeDelimited{testOIDCTokenExchangeID}},
			false,
			false,
			http.StatusBadRequest,
		},
		{
			"ShouldRejectCrossClientPreConfiguredConsentRevoked",
			model.OAuth2ConsentPreConfig{ID: 1, Revoked: true, Scopes: model.StringSlicePipeDelimited{oidc.ScopeOpenID, oidc.ScopeProfile}, Audience: model.StringSlicePipeDelimited{testOIDCTokenExchangeID}},
			false,
			false,
			http.StatusBadRequest,
		},
		{
			"ShouldGrantNoScopeWithoutScopeParameterBeyondPreConfiguredConsent",
			model.OAuth2ConsentPreConfig{ID: 1, Scopes: model.StringSlicePipeDelimited{oidc.ScopeOpenID}, Audience: model.StringSlicePipeDelimited{testOIDCTokenExchangeID}},
			false,
			true,
			http.StatusOK,
		},
	}

	for _, tc := range preConfiguredCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
			defer mock.Close()

			setupTestOIDCTokenExchangeFlow(t, mock, preConfiguredMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
				if tc.sector {
					exchange.SectorIdentifierURI = &url.URL{Scheme: "https", Host: "sector.example.com"}
				}
			})

			token, ok := mustGetTestOIDCClientTokenResponseWithScope(t, mock, testOIDCAuthorizationCodeID, "openid profile")["access_token"].(string)

			require.True(t, ok)

			subject := mustGetTestOIDCSubject(t, mock, testOIDCTokenExchangeID)

			if tc.sector {
				require.NotEqual(t, mustGetTestOIDCSubject(t, mock, testOIDCAuthorizationCodeID), subject)
			}

			config := tc.config
			config.ClientID = testOIDCTokenExchangeID
			config.Subject = subject
			config.CreatedAt = mock.Ctx.GetClock().Now()

			rows, closer := mocks.NewConsentPreConfigRows(t, config)
			defer closer()

			mock.StorageMock.EXPECT().
				LoadOAuth2ConsentPreConfigurations(gomock.Any(), gomock.Eq(testOIDCTokenExchangeID), gomock.Eq(subject), gomock.Any()).
				Return(rows, nil)

			values := newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken)

			if !tc.omitScope {
				values.Set(oidc.FormParameterScope, "openid profile")
			}

			code, response := doTestOIDCTokenExchange(t, mock, values)

			require.Equal(t, tc.expected, code, response)

			if tc.expected != http.StatusOK {
				assert.Equal(t, "invalid_grant", response["error"], response)
				assert.Contains(t, response["error_description"], "The user has not consented to this client for the requested scopes.", response)
			}

			if tc.omitScope {
				assert.NotContains(t, response, "scope", response)

				exchanged, ok := response["access_token"].(string)

				require.True(t, ok, response)

				introspection := mustGetTestOIDCIntrospection(t, mock, exchanged)

				assert.Equal(t, true, introspection["active"], introspection)
				assert.Empty(t, introspection["scope"], introspection)
			}
		})
	}

	t.Run("ShouldReturnServerErrorWhenPreConfiguredConsentRowsFail", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, preConfiguredMutator)

		token, ok := mustGetTestOIDCClientTokenResponseWithScope(t, mock, testOIDCAuthorizationCodeID, "openid profile")["access_token"].(string)

		require.True(t, ok)

		subject := mustGetTestOIDCSubject(t, mock, testOIDCTokenExchangeID)

		revoked := model.OAuth2ConsentPreConfig{ID: 1, ClientID: testOIDCTokenExchangeID, Subject: subject, CreatedAt: mock.Ctx.GetClock().Now(), Revoked: true, Scopes: model.StringSlicePipeDelimited{oidc.ScopeOpenID, oidc.ScopeProfile}}

		covering := revoked
		covering.ID = 2
		covering.Revoked = false

		rows, closer := mocks.NewConsentPreConfigRowsFailing(t, revoked, covering)
		defer closer()

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentPreConfigurations(gomock.Any(), gomock.Eq(testOIDCTokenExchangeID), gomock.Eq(subject), gomock.Any()).
			Return(rows, nil)

		values := newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken)
		values.Set(oidc.FormParameterScope, "openid profile")

		code, response := doTestOIDCTokenExchange(t, mock, values)

		assert.Equal(t, http.StatusInternalServerError, code, response)
		assert.Equal(t, "server_error", response["error"], response)
	})

	sectorMutator := func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
		exchange.SectorIdentifierURI = &url.URL{Scheme: "https", Host: "sector.example.com"}
	}

	sectorLookups := func(mock *mocks.MockAutheliaCtx, err error) (lookups *int) {
		lookups = new(int)

		identifier := uuid.Must(uuid.NewRandom())

		mock.StorageMock.EXPECT().
			LoadUserOpaqueIdentifierBySignature(gomock.Any(), gomock.Any(), gomock.Eq("https://sector.example.com"), gomock.Any()).
			AnyTimes().
			DoAndReturn(func(_ context.Context, service, sectorID, username string) (*model.UserOpaqueIdentifier, error) {
				*lookups++

				if err != nil {
					return nil, err
				}

				return &model.UserOpaqueIdentifier{Service: service, SectorID: sectorID, Username: username, Identifier: identifier}, nil
			})

		return lookups
	}

	t.Run("ShouldResolveTheClientSubjectOnceWithPreConfiguredConsent", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		lookups := sectorLookups(mock, nil)

		setupTestOIDCTokenExchangeFlow(t, mock, preConfiguredMutator, sectorMutator)

		token, ok := mustGetTestOIDCClientTokenResponseWithScope(t, mock, testOIDCAuthorizationCodeID, "openid profile")["access_token"].(string)

		require.True(t, ok)

		subject := mustGetTestOIDCSubject(t, mock, testOIDCTokenExchangeID)

		rows, closer := mocks.NewConsentPreConfigRows(t, model.OAuth2ConsentPreConfig{ID: 1, ClientID: testOIDCTokenExchangeID, Subject: subject, CreatedAt: mock.Ctx.GetClock().Now(), Scopes: model.StringSlicePipeDelimited{oidc.ScopeOpenID, oidc.ScopeProfile}})
		defer closer()

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentPreConfigurations(gomock.Any(), gomock.Eq(testOIDCTokenExchangeID), gomock.Eq(subject), gomock.Any()).
			Return(rows, nil)

		*lookups = 0

		values := newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken)
		values.Set(oidc.FormParameterScope, "openid profile")

		code, response := doTestOIDCTokenExchange(t, mock, values)

		require.Equal(t, http.StatusOK, code, response)
		assert.Equal(t, 1, *lookups)
	})

	t.Run("ShouldReturnServerErrorWhenPreConfiguredConsentClientSubjectFails", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		sectorLookups(mock, errors.New("bad sector"))

		setupTestOIDCTokenExchangeFlow(t, mock, preConfiguredMutator, sectorMutator)

		token, ok := mustGetTestOIDCClientTokenResponseWithScope(t, mock, testOIDCAuthorizationCodeID, "openid profile")["access_token"].(string)

		require.True(t, ok)

		values := newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken)
		values.Set(oidc.FormParameterScope, "openid profile")

		code, response := doTestOIDCTokenExchange(t, mock, values)

		assert.Equal(t, http.StatusInternalServerError, code, response)
		assert.Equal(t, "server_error", response["error"], response)
	})

	t.Run("ShouldRejectPreConfiguredConsentWhenSubjectUserNoLongerExists", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		user := setupTestOIDCTokenExchangeFlow(t, mock, preConfiguredMutator)

		token, ok := mustGetTestOIDCClientTokenResponseWithScope(t, mock, testOIDCAuthorizationCodeID, "openid profile")["access_token"].(string)

		require.True(t, ok)

		user.remove()

		mock.Ctx.ResetUserValues()

		values := newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken)
		values.Set(oidc.FormParameterScope, "openid profile")

		code, response := doTestOIDCTokenExchange(t, mock, values)

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_grant", response["error"], response)
	})

	t.Run("ShouldSkipConsentForOwnToken", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, ownMutator)

		token := mustGetTestOIDCOwnRefreshToken(t, mock)

		client, err := mock.Ctx.Providers.OpenIDConnect.GetRegisteredClient(mock.Ctx, testOIDCTokenExchangeID)

		require.NoError(t, err)

		registered, ok := client.(*oidc.RegisteredClient)

		require.True(t, ok)

		registered.ConsentPolicy = oidc.ClientConsentPolicy{Mode: oidc.ClientConsentModeExplicit}

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeRefreshToken))

		assert.Equal(t, http.StatusOK, code, response)
	})

	t.Run("ShouldSetSubjectUsernameOnExchangedToken", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, idTokenMutator)

		token, ok := mustGetTestOIDCClientTokenResponse(t, mock, testOIDCTokenExchangeID)["id_token"].(string)

		require.True(t, ok)

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeIDToken))

		require.Equal(t, http.StatusOK, code, response)

		exchanged, ok := response["access_token"].(string)

		require.True(t, ok)

		introspection := mustGetTestOIDCIntrospection(t, mock, exchanged)

		assert.Equal(t, true, introspection["active"], introspection)
		assert.Equal(t, testUsername, introspection["username"], introspection)
	})

	jwtMutator := func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
		config.Discovery.JWTResponseAccessTokens = true

		exchange.AccessTokenSignedResponseAlg = oidc.SigningAlgRSAUsingSHA256
		exchange.AccessTokenSignedResponseKeyID = testOIDCKeyID
	}

	subjectCases := []struct {
		name   string
		sector bool
	}{
		{"ShouldDeriveExchangedSubjectForRequestingClientSector", true},
		{"ShouldRetainExchangedSubjectForSameSector", false},
	}

	for _, tc := range subjectCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
			defer mock.Close()

			setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator, jwtMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
				if tc.sector {
					exchange.SectorIdentifierURI = &url.URL{Scheme: "https", Host: "sector.example.com"}
				}
			})

			original := mustGetTestOIDCSubject(t, mock, testOIDCAuthorizationCodeID).String()
			expected := mustGetTestOIDCSubject(t, mock, testOIDCTokenExchangeID).String()

			if tc.sector {
				require.NotEqual(t, original, expected)
			} else {
				require.Equal(t, original, expected)
			}

			code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

			require.Equal(t, http.StatusOK, code, response)

			exchanged, ok := response["access_token"].(string)

			require.True(t, ok)

			assert.Equal(t, expected, mustDecodeTestJWTClaims(t, exchanged)[oidc.ClaimSubject])

			introspection := mustGetTestOIDCIntrospection(t, mock, exchanged)

			assert.Equal(t, true, introspection["active"], introspection)
			assert.Equal(t, expected, introspection[oidc.ClaimSubject], introspection)
		})
	}

	t.Run("ShouldFailWhenRequestingClientSubjectCannotBeResolved", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		mock.StorageMock.EXPECT().
			LoadUserOpaqueIdentifierBySignature(gomock.Any(), gomock.Any(), gomock.Eq("https://sector.example.com"), gomock.Any()).
			AnyTimes().
			Return(nil, errors.New("bad connection"))

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.SectorIdentifierURI = &url.URL{Scheme: "https", Host: "sector.example.com"}
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusInternalServerError, code, response)
		assert.Equal(t, "server_error", response["error"], response)
	})

	t.Run("ShouldRetainExchangedSubjectForOwnToken", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, ownMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.SectorIdentifierURI = &url.URL{Scheme: "https", Host: "sector.example.com"}
		})

		expected := mustGetTestOIDCSubject(t, mock, testOIDCTokenExchangeID).String()

		require.NotEqual(t, mustGetTestOIDCSubject(t, mock, testOIDCAuthorizationCodeID).String(), expected)

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCOwnRefreshToken(t, mock), oidc.TokenTypeRefreshToken))

		require.Equal(t, http.StatusOK, code, response)

		exchanged, ok := response["access_token"].(string)

		require.True(t, ok)

		introspection := mustGetTestOIDCIntrospection(t, mock, exchanged)

		assert.Equal(t, true, introspection["active"], introspection)
		assert.Equal(t, expected, introspection[oidc.ClaimSubject], introspection)
	})

	refreshMutator := func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
		exchange.RequestTokenTypesSupported = []string{oidc.TokenTypeAccessToken, oidc.TokenTypeRefreshToken}
	}

	t.Run("ShouldIssueRefreshTokenWhenRequestedAndAllowed", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, ownMutator, refreshMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.TokenExchangeRefreshTokenAllowed = true
		})

		token := mustGetTestOIDCOwnRefreshToken(t, mock)

		values := newTestOIDCTokenExchangeValues(token, oidc.TokenTypeRefreshToken)
		values.Set(testOIDCFormParameterRequestedTokenType, oidc.TokenTypeRefreshToken)
		values.Set(oidc.FormParameterScope, strings.Join([]string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess}, " "))

		code, response := doTestOIDCTokenExchange(t, mock, values)

		require.Equal(t, http.StatusOK, code, response)
		assert.Equal(t, oidc.TokenTypeRefreshToken, response[testOIDCFormParameterIssuedTokenType], response)
		assert.Equal(t, "N_A", response["token_type"], response)

		issued, ok := response["access_token"].(string)

		require.True(t, ok, response)
		assert.True(t, strings.HasPrefix(issued, "authelia_rt_"), response)
		assert.NotEqual(t, token, issued)

		introspection := mustGetTestOIDCIntrospection(t, mock, mustRedeemTestOIDCRefreshToken(t, mock, issued))

		assert.Equal(t, true, introspection["active"], introspection)
		assert.Equal(t, mustGetTestOIDCSubject(t, mock, testOIDCTokenExchangeID).String(), introspection[oidc.ClaimSubject], introspection)
	})

	t.Run("ShouldApplyAuthorizationPolicyLevelWhenRefreshingExchangedRefreshToken", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		user := setupTestOIDCTokenExchangeFlow(t, mock, ownMutator, refreshMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			config.AuthorizationPolicies = map[string]schema.IdentityProvidersOpenIDConnectPolicy{
				"admins-two-factor": {
					DefaultPolicy: "one_factor",
					Rules: []schema.IdentityProvidersOpenIDConnectPolicyRule{
						{Policy: "two_factor", Subjects: schema.AccessControlRuleSubjects{{"group:admins"}}},
					},
				},
			}

			exchange.AuthorizationPolicy = "admins-two-factor"
			exchange.TokenExchangeRefreshTokenAllowed = true
		})

		values := newTestOIDCTokenExchangeValues(mustGetTestOIDCOwnRefreshToken(t, mock), oidc.TokenTypeRefreshToken)
		values.Set(testOIDCFormParameterRequestedTokenType, oidc.TokenTypeRefreshToken)
		values.Set(oidc.FormParameterScope, strings.Join([]string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess}, " "))

		code, response := doTestOIDCTokenExchange(t, mock, values)

		require.Equal(t, http.StatusOK, code, response)

		issued, ok := response["access_token"].(string)

		require.True(t, ok, response)

		user.details.Groups = []string{"admins"}

		code, response = doTestOIDCTokenExchange(t, mock, url.Values{
			testOIDCFormParameterGrantType:    []string{oidc.GrantTypeRefreshToken},
			testOIDCFormParameterRefreshToken: []string{issued},
			oidc.FormParameterClientID:        []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
		})

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_grant", response["error"], response)
	})

	t.Run("ShouldRejectRefreshTokenRequestWithoutOfflineScope", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, ownMutator, refreshMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.TokenExchangeRefreshTokenAllowed = true
		})

		token := mustGetTestOIDCOwnRefreshToken(t, mock)

		values := newTestOIDCTokenExchangeValues(token, oidc.TokenTypeRefreshToken)
		values.Set(testOIDCFormParameterRequestedTokenType, oidc.TokenTypeRefreshToken)
		values.Set(oidc.FormParameterScope, oidc.ScopeOpenID)

		code, response := doTestOIDCTokenExchange(t, mock, values)

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_scope", response["error"], response)
		assert.Contains(t, response["error_description"], "The token exchange request was not granted any of the scopes (offline, offline_access) required by the authorization server to issue a refresh token.", response)
	})

	t.Run("ShouldNotIssueRefreshTokenWithAccessTokenWithoutOfflineScope", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, ownMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.TokenExchangeRefreshTokenAllowed = true
		})

		token := mustGetTestOIDCOwnRefreshToken(t, mock)

		values := newTestOIDCTokenExchangeValues(token, oidc.TokenTypeRefreshToken)
		values.Set(oidc.FormParameterScope, oidc.ScopeOpenID)

		code, response := doTestOIDCTokenExchange(t, mock, values)

		require.Equal(t, http.StatusOK, code, response)
		assert.NotEmpty(t, response["access_token"], response)
		assert.NotContains(t, response, "refresh_token", response)
	})

	t.Run("ShouldRejectRefreshTokenRequestWhenNotAllowed", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, ownMutator, refreshMutator)

		token := mustGetTestOIDCOwnRefreshToken(t, mock)

		values := newTestOIDCTokenExchangeValues(token, oidc.TokenTypeRefreshToken)
		values.Set(testOIDCFormParameterRequestedTokenType, oidc.TokenTypeRefreshToken)
		values.Set(oidc.FormParameterScope, strings.Join([]string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess}, " "))

		code, response := doTestOIDCTokenExchange(t, mock, values)

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "unauthorized_client", response["error"], response)
		assert.Contains(t, response["error_description"], "The OAuth 2.0 Client is not permitted to be issued a refresh token via token exchange.", response)
		assert.NotContains(t, response, "refresh_token", response)
	})

	t.Run("ShouldIssueRefreshTokenWithAccessTokenWhenAllowed", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, ownMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.TokenExchangeRefreshTokenAllowed = true
		})

		token := mustGetTestOIDCOwnRefreshToken(t, mock)

		values := newTestOIDCTokenExchangeValues(token, oidc.TokenTypeRefreshToken)
		values.Set(oidc.FormParameterScope, strings.Join([]string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess}, " "))

		code, response := doTestOIDCTokenExchange(t, mock, values)

		require.Equal(t, http.StatusOK, code, response)
		assert.Equal(t, oidc.TokenTypeAccessToken, response[testOIDCFormParameterIssuedTokenType], response)
		assert.NotEmpty(t, response["access_token"], response)
		assert.NotEmpty(t, response["refresh_token"], response)
		assert.Equal(t, false, mustGetTestOIDCIntrospection(t, mock, token)["active"])

		issued, ok := response["refresh_token"].(string)

		require.True(t, ok, response)

		introspection := mustGetTestOIDCIntrospection(t, mock, mustRedeemTestOIDCRefreshToken(t, mock, issued))

		assert.Equal(t, true, introspection["active"], introspection)
		assert.Equal(t, mustGetTestOIDCSubject(t, mock, testOIDCTokenExchangeID).String(), introspection[oidc.ClaimSubject], introspection)
	})

	t.Run("ShouldKeepTheAuthorizationIPWhenRedeemingAnExchangedRefreshToken", func(t *testing.T) {
		_, test, err := net.ParseCIDR("192.0.2.0/24")

		require.NoError(t, err)

		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedFor, "192.168.2.10")

		setupTestOIDCTokenExchangeFlow(t, mock, ownMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			config.AuthorizationPolicies = map[string]schema.IdentityProvidersOpenIDConnectPolicy{"token_policy": {DefaultPolicy: "one_factor"}}
			exchange.AuthorizationPolicy = "token_policy"
			exchange.TokenExchangeRefreshTokenAllowed = true
		})

		values := newTestOIDCTokenExchangeValues(mustGetTestOIDCOwnRefreshToken(t, mock), oidc.TokenTypeRefreshToken)
		values.Set(oidc.FormParameterScope, strings.Join([]string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess}, " "))

		code, response := doTestOIDCTokenExchange(t, mock, values)

		require.Equal(t, http.StatusOK, code, response)

		issued, ok := response["refresh_token"].(string)

		require.True(t, ok, response)

		config := mock.Ctx.Configuration.IdentityProviders.OIDC
		config.AuthorizationPolicies = map[string]schema.IdentityProvidersOpenIDConnectPolicy{"token_policy": {
			DefaultPolicy: "deny",
			Rules:         []schema.IdentityProvidersOpenIDConnectPolicyRule{{Policy: "one_factor", Networks: []*net.IPNet{test}}},
		}}

		setupTestOIDCProvider(t, mock, config)

		mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedFor, "192.0.2.10")

		code, response = doTestOIDCTokenExchange(t, mock, url.Values{
			testOIDCFormParameterGrantType:    []string{oidc.GrantTypeRefreshToken},
			testOIDCFormParameterRefreshToken: []string{issued},
			oidc.FormParameterClientID:        []string{testOIDCTokenExchangeID},
			testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
		})

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_grant", response["error"], response)
		assert.NotContains(t, response, "access_token", response)
	})

	t.Run("ShouldRejectOwnAccessTokenExchangeByDefault", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, ownMutator)

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCClientAccessToken(t, mock, testOIDCTokenExchangeID), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_request", response["error"], response)
		assert.Contains(t, response["error_description"], "Clients are not allowed to perform a token exchange on their own access tokens.", response)
	})

	t.Run("ShouldRejectOwnRefreshTokenExchangeByDefault", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, ownMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.OwnRefreshTokenExchangeAllowed = false
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCOwnRefreshToken(t, mock), oidc.TokenTypeRefreshToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_request", response["error"], response)
		assert.Contains(t, response["error_description"], "Clients are not allowed to perform a token exchange on their own refresh tokens.", response)
	})

	t.Run("ShouldRejectOwnIDTokenExchangeByDefault", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, idTokenMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.OwnIDTokenExchangeAllowed = false
		})

		token, ok := mustGetTestOIDCClientTokenResponse(t, mock, testOIDCTokenExchangeID)["id_token"].(string)

		require.True(t, ok)

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeIDToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_request", response["error"], response)
		assert.Contains(t, response["error_description"], "Clients are not allowed to perform a token exchange on their own ID Tokens.", response)
	})

	t.Run("ShouldPermitOwnAccessTokenExchangeWhenAllowed", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, ownMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.OwnAccessTokenExchangeAllowed = true
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCClientAccessToken(t, mock, testOIDCTokenExchangeID), oidc.TokenTypeAccessToken))

		require.Equal(t, http.StatusOK, code, response)
		assert.NotEmpty(t, response["access_token"], response)
	})

	t.Run("ShouldPermitOwnClientCredentialsSubjectWithJWTProfileAccessTokens", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			config.Discovery.JWTResponseAccessTokens = true

			exchange.GrantTypes = append(exchange.GrantTypes, oidc.GrantTypeClientCredentials)
			exchange.Scopes = append(exchange.Scopes, testOIDCScopeBearerAuthz)
			exchange.Audience = []string{"https://app.example.com"}
			exchange.OwnAccessTokenExchangeAllowed = true
			exchange.AccessTokenSignedResponseAlg = oidc.SigningAlgRSAUsingSHA256
			exchange.AccessTokenSignedResponseKeyID = testOIDCKeyID
		})

		token := mustGetTestOIDCClientCredentialsTokenForClient(t, mock, testOIDCTokenExchangeID, "https://app.example.com")

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken))

		require.Equal(t, http.StatusOK, code, response)

		exchanged, ok := response["access_token"].(string)

		require.True(t, ok)

		claims := mustDecodeTestJWTClaims(t, exchanged)

		assert.Equal(t, testOIDCTokenExchangeID, claims[oidc.ClaimSubject], claims)
	})

	t.Run("ShouldRestrictOwnAccessTokenExchangeTargetsByDefault", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.GrantTypes = append(exchange.GrantTypes, oidc.GrantTypeClientCredentials)
			exchange.Scopes = append(exchange.Scopes, testOIDCScopeBearerAuthz)
			exchange.Audience = []string{"https://app.example.com", "https://other.example.com"}
			exchange.OwnAccessTokenExchangeAllowed = true
		})

		token := mustGetTestOIDCClientCredentialsTokenForClient(t, mock, testOIDCTokenExchangeID, "https://app.example.com")

		values := newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken)
		values.Set(testOIDCFormParameterAudience, "https://other.example.com")

		code, response := doTestOIDCTokenExchange(t, mock, values)

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_target", response["error"], response)
		assert.Contains(t, response["error_description"], "The requested resource is invalid, missing, unknown, or malformed.", response)
	})

	t.Run("ShouldApplyCustomTokenExchangeGrantLifespan", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, impersonationMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			config.Lifespans.Custom = map[string]schema.IdentityProvidersOpenIDConnectLifespan{
				"exchange": {
					Grants: schema.IdentityProvidersOpenIDConnectLifespanGrants{
						TokenExchange: schema.IdentityProvidersOpenIDConnectLifespanToken{AccessToken: 10 * time.Minute},
					},
				},
			}

			exchange.Lifespan = "exchange"
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		require.Equal(t, http.StatusOK, code, response)

		expiresIn, ok := response["expires_in"].(float64)

		require.True(t, ok, response)
		assert.LessOrEqual(t, expiresIn, float64(600), response)
		assert.Greater(t, expiresIn, float64(590), response)
	})
}

// setupTestOIDCTokenExchangeFlow registers the Authorization Code Flow client whose tokens are exchanged and the
// confidential client which performs the exchange, then wires up the storage mocks. Each mutator is applied to the
// provider and client configurations before the provider is created.
func setupTestOIDCTokenExchangeFlow(t *testing.T, mock *mocks.MockAutheliaCtx, mutators ...testOIDCTokenExchangeMutator) (user *testOIDCTokenExchangeUser) {
	t.Helper()

	subject := newTestOIDCAuthorizationCodeClient(t)
	subject.ConsentMode = "implicit"
	subject.Audience = []string{testOIDCTokenExchangeID}
	subject.RequestedAudienceMode = "implicit"
	subject.SubjectTokenClientsSupported = []schema.IdentityProvidersOpenIDConnectClientTokenExchangePolicy{
		{ClientID: testOIDCTokenExchangeID},
	}

	exchange := newTestOIDCTokenExchangeClient(t)
	exchange.ConsentMode = "implicit"

	config := newTestOIDCConfig(t)

	// The validator applies these defaults to every deployment, so apply them here too; the RFC 8693 token type
	// handlers take their lifespans from these values directly.
	config.Lifespans = schema.DefaultOpenIDConnectConfiguration.Lifespans

	for _, mutator := range mutators {
		mutator(config, &subject, &exchange)
	}

	// The actor client mirrors the subject client under a distinct identity and sector so delegation tests can tell the
	// actor token apart from the subject token.
	actor := subject
	actor.ID = testOIDCActorID
	actor.SectorIdentifierURI = &url.URL{Scheme: "https", Host: "actor.example.com"}

	config.Clients = append([]schema.IdentityProvidersOpenIDConnectClient{subject, actor, exchange}, config.Clients...)

	setupTestOIDCProvider(t, mock, config)
	setupTestOIDCSessionStore(t, mock)
	setupTestOIDCConsentStore(t, mock)
	setupTestOIDCSubjectStore(t, mock)
	setupTestOIDCSessionIDStore(t, mock)

	return setupTestOIDCTokenExchangeUser(t, mock)
}

type testOIDCTokenExchangeUser struct {
	details *authentication.UserDetails
	removed bool
	lookups int
}

func (u *testOIDCTokenExchangeUser) remove() {
	u.removed = true
}

func setupTestOIDCTokenExchangeUser(t *testing.T, mock *mocks.MockAutheliaCtx) (user *testOIDCTokenExchangeUser) {
	t.Helper()

	user = &testOIDCTokenExchangeUser{details: newTestOIDCUserDetails()}

	mock.UserProviderMock.EXPECT().
		GetDetails(testUsername).
		AnyTimes().
		DoAndReturn(func(_ string) (*authentication.UserDetails, error) {
			user.lookups++

			if user.removed {
				return nil, authentication.ErrUserNotFound
			}

			return user.details, nil
		})

	mock.UserProviderMock.EXPECT().
		GetDetailsExtended(testUsername).
		AnyTimes().
		DoAndReturn(func(_ string) (*authentication.UserDetailsExtended, error) {
			user.lookups++

			if user.removed {
				return nil, authentication.ErrUserNotFound
			}

			return &authentication.UserDetailsExtended{UserDetails: user.details}, nil
		})

	setupTestOIDCUserDetailsDigest(mock)

	return user
}

func newTestOIDCTokenExchangeValues(subject, subjectType string) url.Values {
	return url.Values{
		testOIDCFormParameterGrantType:          []string{oidc.GrantTypeTokenExchange},
		oidc.FormParameterClientID:              []string{testOIDCTokenExchangeID},
		testOIDCFormParameterClientSecret:       []string{testOIDCClientSecretValue},
		testOIDCFormParameterSubjectToken:       []string{subject},
		testOIDCFormParameterSubjectTokenType:   []string{subjectType},
		testOIDCFormParameterRequestedTokenType: []string{oidc.TokenTypeAccessToken},
	}
}

func doTestOIDCTokenExchange(t *testing.T, mock *mocks.MockAutheliaCtx, values url.Values) (code int, response map[string]any) {
	t.Helper()

	rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, values)

	OAuth2TokenPOST(mock.Ctx, rw, r)

	return rw.Code, getTestOAuth2ErrorResponse(t, rw)
}

func mustRedeemTestOIDCRefreshToken(t *testing.T, mock *mocks.MockAutheliaCtx, token string) (access string) {
	t.Helper()

	code, response := doTestOIDCTokenExchange(t, mock, url.Values{
		testOIDCFormParameterGrantType:    []string{oidc.GrantTypeRefreshToken},
		testOIDCFormParameterRefreshToken: []string{token},
		oidc.FormParameterClientID:        []string{testOIDCTokenExchangeID},
		testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
	})

	require.Equal(t, http.StatusOK, code, response)

	access, ok := response["access_token"].(string)

	require.True(t, ok, response)

	return access
}

func mustGetTestOIDCIntrospection(t *testing.T, mock *mocks.MockAutheliaCtx, token string) (introspection map[string]any) {
	t.Helper()

	rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCIntrospectionEndpoint, url.Values{
		testOIDCFormParameterToken:        []string{token},
		oidc.FormParameterClientID:        []string{testOIDCTokenExchangeID},
		testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
	})

	OAuth2IntrospectionPOST(mock.Ctx, rw, r)

	require.Equal(t, http.StatusOK, rw.Code)

	return getTestOAuth2ErrorResponse(t, rw)
}

func mustGetTestOIDCOwnRefreshToken(t *testing.T, mock *mocks.MockAutheliaCtx) (token string) {
	t.Helper()

	return mustGetTestOIDCRefreshTokenForClient(t, mock, testOIDCTokenExchangeID)
}

func mustGetTestOIDCRefreshTokenForClient(t *testing.T, mock *mocks.MockAutheliaCtx, clientID string) (token string) {
	t.Helper()

	values := newTestOIDCAuthorizationValues()
	values.Set(oidc.FormParameterClientID, clientID)
	values.Set(oidc.FormParameterScope, strings.Join([]string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess}, " "))

	consent := newTestOIDCConsentSession(t, mock, mustGetTestOIDCSubject(t, mock, clientID))
	consent.ClientID = clientID
	consent.Form = values.Encode()
	consent.Authorized = true
	consent.RequestedScopes = model.StringSlicePipeDelimited{oidc.ScopeOpenID, oidc.ScopeOfflineAccess}
	consent.GrantedScopes = model.StringSlicePipeDelimited{oidc.ScopeOpenID, oidc.ScopeOfflineAccess}
	consent.RespondedAt = sql.NullTime{Time: mock.Ctx.GetClock().Now(), Valid: true}

	require.NoError(t, mock.Ctx.Providers.StorageProvider.SaveOAuth2ConsentSession(mock.Ctx, consent))

	mock.Ctx.Request.SetRequestURI(testOIDCAuthorizationEndpoint + "?consent_id=" + consent.ChallengeID.String())

	code := mustGetTestOIDCAuthorizationCode(t, mock, values)

	rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
		testOIDCFormParameterGrantType:    []string{oidc.GrantTypeAuthorizationCode},
		oidc.FormParameterClientID:        []string{clientID},
		testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
		testOIDCFormParameterCode:         []string{code},
		oidc.FormParameterRedirectURI:     []string{testOIDCRedirectURI},
	})

	OAuth2TokenPOST(mock.Ctx, rw, r)

	response := getTestOAuth2ErrorResponse(t, rw)

	require.Equal(t, http.StatusOK, rw.Code, response)

	token, ok := response["refresh_token"].(string)

	require.True(t, ok, response)
	require.NotEmpty(t, token)

	return token
}

func mustGetTestOIDCClientCredentialsTokenForClient(t *testing.T, mock *mocks.MockAutheliaCtx, clientID, audience string) (token string) {
	t.Helper()

	rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
		testOIDCFormParameterGrantType:    []string{oidc.GrantTypeClientCredentials},
		oidc.FormParameterClientID:        []string{clientID},
		testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
		oidc.FormParameterScope:           []string{testOIDCScopeBearerAuthz},
		testOIDCFormParameterAudience:     []string{audience},
	})

	OAuth2TokenPOST(mock.Ctx, rw, r)

	response := getTestOAuth2ErrorResponse(t, rw)

	require.Equal(t, http.StatusOK, rw.Code, response)

	token, ok := response["access_token"].(string)

	require.True(t, ok)
	require.NotEmpty(t, token)

	return token
}

func newTestOIDCTokenExchangeClient(t *testing.T) schema.IdentityProvidersOpenIDConnectClient {
	t.Helper()

	// A Token Exchange client is confidential and authenticates at the token endpoint just as a Client Credentials
	// Flow client does, so the base configuration is shared.
	client := newTestOIDCClientCredentialsClient(t)

	client.ID = testOIDCTokenExchangeID
	client.GrantTypes = []string{oidc.GrantTypeTokenExchange}
	client.Scopes = []string{oidc.ScopeOpenID, oidc.ScopeProfile}
	client.Audience = nil

	return client
}

// mustGetTestOIDCSubjectAccessToken performs the Authorization Code Flow as the subject client and returns the issued
// access token, which is the 'subject_token' of the exchange.
func mustGetTestOIDCSubjectAccessToken(t *testing.T, mock *mocks.MockAutheliaCtx) (token string) {
	t.Helper()

	return mustGetTestOIDCClientAccessToken(t, mock, testOIDCAuthorizationCodeID)
}

// mustGetTestOIDCClientAccessToken performs the Authorization Code Flow as the given client and returns the issued
// access token.
func mustGetTestOIDCClientAccessToken(t *testing.T, mock *mocks.MockAutheliaCtx, clientID string) (token string) {
	t.Helper()

	token, ok := mustGetTestOIDCClientTokenResponse(t, mock, clientID)["access_token"].(string)

	require.True(t, ok)
	require.NotEmpty(t, token)

	return token
}

func mustGetTestOIDCClientTokenResponse(t *testing.T, mock *mocks.MockAutheliaCtx, clientID string) (response map[string]any) {
	t.Helper()

	return mustGetTestOIDCClientTokenResponseWithScope(t, mock, clientID, oidc.ScopeOpenID)
}

func mustGetTestOIDCClientTokenResponseWithScope(t *testing.T, mock *mocks.MockAutheliaCtx, clientID, scope string, mutators ...func(r *http.Request)) (response map[string]any) {
	t.Helper()

	values := newTestOIDCAuthorizationValues()
	values.Set(oidc.FormParameterClientID, clientID)
	values.Set(oidc.FormParameterScope, scope)

	code := mustGetTestOIDCAuthorizationCode(t, mock, values)

	rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
		testOIDCFormParameterGrantType:    []string{oidc.GrantTypeAuthorizationCode},
		oidc.FormParameterClientID:        []string{clientID},
		testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
		testOIDCFormParameterCode:         []string{code},
		oidc.FormParameterRedirectURI:     []string{testOIDCRedirectURI},
	})

	for _, mutator := range mutators {
		mutator(r)
	}

	OAuth2TokenPOST(mock.Ctx, rw, r)

	response = getTestOAuth2ErrorResponse(t, rw)

	require.Equal(t, http.StatusOK, rw.Code, response)

	return response
}

func mustDecodeTestJWTClaims(t *testing.T, token string) (claims map[string]any) {
	t.Helper()

	parts := strings.Split(token, ".")

	require.Len(t, parts, 3, "the token should be a JWT")

	data, err := base64.RawURLEncoding.DecodeString(parts[1])

	require.NoError(t, err)

	claims = map[string]any{}

	require.NoError(t, json.Unmarshal(data, &claims))

	return claims
}

func mustGetTestJWTAudience(t *testing.T, claims map[string]any) (audience []string) {
	t.Helper()

	switch value := claims[oidc.ClaimAudience].(type) {
	case string:
		return []string{value}
	case []any:
		for _, item := range value {
			str, ok := item.(string)

			require.True(t, ok)

			audience = append(audience, str)
		}

		return audience
	case nil:
		return nil
	default:
		t.Fatalf("unexpected 'aud' claim type %T", value)

		return nil
	}
}

func TestOAuth2TokenPOSTTokenExchangeTxnToken(t *testing.T) {
	const (
		trustDomain = "https://txn.example.com"
		replacerID  = "txn-replacer"
	)

	txnMutator := func(config *schema.IdentityProvidersOpenIDConnect, _, exchange *schema.IdentityProvidersOpenIDConnectClient) {
		config.TokenExchange = schema.DefaultOpenIDConnectConfiguration.TokenExchange
		config.TokenExchange.TokenTypes = []string{oidc.TokenTypeAccessToken, oidc.TokenTypeRefreshToken, oidc.TokenTypeIDToken, oidc.TokenTypeTxnToken}
		config.TokenExchange.TransactionTokens.TrustDomain = trustDomain
		config.TokenExchange.TransactionTokens.Replacement.Enabled = true

		exchange.ImpersonationAllowed = true
		exchange.Audience = []string{trustDomain}
		exchange.SectorIdentifierURI = &url.URL{Scheme: "https", Host: "sector.example.com"}
		exchange.RequestTokenTypesSupported = []string{oidc.TokenTypeTxnToken}

		replacer := newTestOIDCTokenExchangeClient(t)
		replacer.ID = replacerID
		replacer.ConsentMode = "implicit"
		replacer.Audience = []string{trustDomain}
		replacer.SectorIdentifierURI = &url.URL{Scheme: "https", Host: "replacer.example.com"}
		replacer.SubjectTokenTypesSupported = []string{oidc.TokenTypeTxnToken}
		replacer.RequestTokenTypesSupported = []string{oidc.TokenTypeTxnToken}
		replacer.TokenExchangeTxnTokenReplacement = true

		config.Clients = append(config.Clients, replacer)
	}

	newTxnValues := func(clientID, subject, subjectType string) url.Values {
		values := newTestOIDCTokenExchangeValues(subject, subjectType)

		values.Set(oidc.FormParameterClientID, clientID)
		values.Set(testOIDCFormParameterRequestedTokenType, oidc.TokenTypeTxnToken)
		values.Set(testOIDCFormParameterAudience, trustDomain)
		values.Set(oidc.FormParameterScope, oidc.ScopeOpenID)

		return values
	}

	mustIssueTxnToken := func(t *testing.T, mock *mocks.MockAutheliaCtx) (token string) {
		code, response := doTestOIDCTokenExchange(t, mock, newTxnValues(testOIDCTokenExchangeID, mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		require.Equal(t, http.StatusOK, code, response)

		token, ok := response["access_token"].(string)

		require.True(t, ok, response)

		return token
	}

	t.Run("ShouldIssueTxnTokenFromAccessToken", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, txnMutator)

		code, response := doTestOIDCTokenExchange(t, mock, newTxnValues(testOIDCTokenExchangeID, mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		require.Equal(t, http.StatusOK, code, response)
		assert.Equal(t, oidc.TokenTypeTxnToken, response[testOIDCFormParameterIssuedTokenType])

		token, ok := response["access_token"].(string)

		require.True(t, ok, response)

		claims := mustDecodeTestJWTClaims(t, token)

		assert.Equal(t, []string{trustDomain}, mustGetTestJWTAudience(t, claims))
		assert.Equal(t, mustGetTestOIDCSubject(t, mock, testOIDCTokenExchangeID).String(), claims[oidc.ClaimSubject])
		assert.NotEmpty(t, claims["txn"])
	})

	ownIDTokenMutator := func(config *schema.IdentityProvidersOpenIDConnect, _, exchange *schema.IdentityProvidersOpenIDConnectClient) {
		exchange.GrantTypes = append(exchange.GrantTypes, oidc.GrantTypeAuthorizationCode)
		exchange.ResponseTypes = []string{oidc.ResponseTypeAuthorizationCodeFlow}
		exchange.RedirectURIs = []string{testOIDCRedirectURI}
		exchange.ConsentMode = "implicit"
		exchange.SubjectTokenTypesSupported = []string{oidc.TokenTypeIDToken}
		exchange.OwnIDTokenExchangeAllowed = true
	}

	t.Run("ShouldIssueTxnTokenFromOwnIDTokenWithinConsentedScopes", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, txnMutator, ownIDTokenMutator)

		subject, ok := mustGetTestOIDCClientTokenResponse(t, mock, testOIDCTokenExchangeID)["id_token"].(string)

		require.True(t, ok)

		code, response := doTestOIDCTokenExchange(t, mock, newTxnValues(testOIDCTokenExchangeID, subject, oidc.TokenTypeIDToken))

		require.Equal(t, http.StatusOK, code, response)
		assert.Equal(t, oidc.TokenTypeTxnToken, response[testOIDCFormParameterIssuedTokenType])

		token, ok := response["access_token"].(string)

		require.True(t, ok, response)

		claims := mustDecodeTestJWTClaims(t, token)

		assert.Equal(t, []string{trustDomain}, mustGetTestJWTAudience(t, claims))
		assert.Equal(t, oidc.ScopeOpenID, claims["scope"])
		assert.Equal(t, mustDecodeTestJWTClaims(t, subject)[oidc.ClaimSubject], claims[oidc.ClaimSubject])
	})

	t.Run("ShouldRejectTxnTokenFromOwnIDTokenBeyondConsentedScopes", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, txnMutator, ownIDTokenMutator)

		subject, ok := mustGetTestOIDCClientTokenResponse(t, mock, testOIDCTokenExchangeID)["id_token"].(string)

		require.True(t, ok)

		values := newTxnValues(testOIDCTokenExchangeID, subject, oidc.TokenTypeIDToken)
		values.Set(oidc.FormParameterScope, oidc.ScopeOpenID+" "+oidc.ScopeProfile)

		code, response := doTestOIDCTokenExchange(t, mock, values)

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_scope", response["error"], response)
	})

	t.Run("ShouldRejectTxnTokenWithoutAudience", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, txnMutator)

		values := newTxnValues(testOIDCTokenExchangeID, mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken)
		values.Del(testOIDCFormParameterAudience)

		code, response := doTestOIDCTokenExchange(t, mock, values)

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_request", response["error"], response)
	})

	t.Run("ShouldReplaceTxnTokenWithoutImpersonation", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, txnMutator)

		txn := mustIssueTxnToken(t, mock)
		presented := mustDecodeTestJWTClaims(t, txn)

		mock.Hook.Reset()

		code, response := doTestOIDCTokenExchange(t, mock, newTxnValues(replacerID, txn, oidc.TokenTypeTxnToken))

		require.Equal(t, http.StatusOK, code, response)
		assert.Equal(t, oidc.TokenTypeTxnToken, response[testOIDCFormParameterIssuedTokenType])

		token, ok := response["access_token"].(string)

		require.True(t, ok, response)

		claims := mustDecodeTestJWTClaims(t, token)

		assert.Equal(t, presented[oidc.ClaimSubject], claims[oidc.ClaimSubject])
		assert.NotEqual(t, mustGetTestOIDCSubject(t, mock, replacerID).String(), claims[oidc.ClaimSubject])
		assert.Equal(t, replacerID, claims["req_wl"])
		assert.Equal(t, []any{testOIDCTokenExchangeID}, claims["req_wl_chain"])

		entries := getTestOIDCTokenExchangeAuditEntries(mock)

		require.Len(t, entries, 1)

		assert.Equal(t, presented[oidc.ClaimSubject], entries[0].Data["subject"])
		assert.Equal(t, testUsername, entries[0].Data["username"])
		assert.Equal(t, false, entries[0].Data["impersonation"])
	})

	t.Run("ShouldRejectTxnTokenWithoutImpersonationOrActorToken", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, txnMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.ImpersonationAllowed = false
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTxnValues(testOIDCTokenExchangeID, mustGetTestOIDCSubjectAccessToken(t, mock), oidc.TokenTypeAccessToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_request", response["error"], response)
		assert.Contains(t, response["error_description"], "The client is not permitted to perform impersonation; an 'actor_token' is required.", response)
	})

	t.Run("ShouldRejectReplacementWhenReplacingClientRequiresTwoFactor", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, txnMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			config.Clients[len(config.Clients)-1].AuthorizationPolicy = "two_factor"
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTxnValues(replacerID, mustIssueTxnToken(t, mock), oidc.TokenTypeTxnToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_grant", response["error"], response)
		assert.Contains(t, response["error_description"], "The authentication level of the 'subject_token' is insufficient for the client's authorization policy.", response)
	})

	t.Run("ShouldRejectReplacementWhenClientNotPermitted", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, txnMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			config.Clients[len(config.Clients)-1].TokenExchangeTxnTokenReplacement = false
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTxnValues(replacerID, mustIssueTxnToken(t, mock), oidc.TokenTypeTxnToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_request", response["error"], response)
		assert.Contains(t, response["error_description"], "The 'urn:ietf:params:oauth:token-type:txn_token' token type is not supported as a 'subject_token_type' when the 'requested_token_type' is 'urn:ietf:params:oauth:token-type:txn_token'.", response)
	})

	t.Run("ShouldRejectReplacementWhenSubjectUserNoLongerExists", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		user := setupTestOIDCTokenExchangeFlow(t, mock, txnMutator)

		token := mustIssueTxnToken(t, mock)

		user.remove()

		mock.Ctx.ResetUserValues()

		code, response := doTestOIDCTokenExchange(t, mock, newTxnValues(replacerID, token, oidc.TokenTypeTxnToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_grant", response["error"], response)
		assert.Contains(t, response["error_description"], "The subject of the 'subject_token' could not be resolved.", response)
	})

	t.Run("ShouldApplyReplacingClientAuthorizationPolicy", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, txnMutator, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			config.AuthorizationPolicies = map[string]schema.IdentityProvidersOpenIDConnectPolicy{
				"deny-john": {
					DefaultPolicy: "one_factor",
					Rules: []schema.IdentityProvidersOpenIDConnectPolicyRule{
						{Policy: "deny", Subjects: schema.AccessControlRuleSubjects{{"user:" + testUsername}}},
					},
				},
			}

			config.Clients[len(config.Clients)-1].AuthorizationPolicy = "deny-john"
		})

		code, response := doTestOIDCTokenExchange(t, mock, newTxnValues(replacerID, mustIssueTxnToken(t, mock), oidc.TokenTypeTxnToken))

		assert.Equal(t, http.StatusBadRequest, code, response)
		assert.Equal(t, "invalid_grant", response["error"], response)
		assert.Contains(t, response["error_description"], "The client's authorization policy does not permit this user.", response)
	})
}

func TestIsOAuth2TokenExchangeOwnToken(t *testing.T) {
	testCases := []struct {
		name        string
		owner       oauthelia2.Client
		stored      bool
		subjectType string
		expected    bool
	}{
		{"ShouldBeOwnForStoredSubjectOfRequestingClient", &oidc.RegisteredClient{ID: testOIDCTokenExchangeID}, true, oidc.TokenTypeAccessToken, true},
		{"ShouldBeCrossClientForStoredSubjectOfAnotherClient", &oidc.RegisteredClient{ID: testOIDCAuthorizationCodeID}, true, oidc.TokenTypeAccessToken, false},
		{"ShouldBeCrossClientForStoredSubjectOfAnotherClientClaimingIDToken", &oidc.RegisteredClient{ID: testOIDCAuthorizationCodeID}, true, oidc.TokenTypeIDToken, false},
		{"ShouldBeOwnForNonStoredIDTokenSubject", nil, false, oidc.TokenTypeIDToken, true},
		{"ShouldBeCrossClientForNonStoredJWTSubject", nil, false, "urn:ietf:params:oauth:token-type:jwt", false},
		{"ShouldBeCrossClientForNonStoredAccessTokenSubject", nil, false, oidc.TokenTypeAccessToken, false},
		{"ShouldBeCrossClientForNonStoredSubjectWithoutType", nil, false, "", false},
		{"ShouldBeCrossClientForStoredSubjectWithoutClient", nil, true, oidc.TokenTypeAccessToken, false},
		{"ShouldBeCrossClientForStoredSubjectWithoutClientClaimingIDToken", nil, true, oidc.TokenTypeIDToken, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			session := oidc.NewSession()

			if tc.stored {
				session.SetSubjectRequester(&oauthelia2.Request{Client: tc.owner, Session: oidc.NewSession()})
			}

			requester := &oauthelia2.AccessRequest{
				Request: oauthelia2.Request{
					Form:    url.Values{testOIDCFormParameterSubjectTokenType: []string{tc.subjectType}},
					Session: session,
				},
			}

			assert.Equal(t, tc.expected, isOAuth2TokenExchangeOwnToken(requester, &oidc.RegisteredClient{ID: testOIDCTokenExchangeID}, session))
		})
	}
}

func TestOAuth2TokenPOSTTokenExchangeShouldRejectUserInfoJWTAsIDToken(t *testing.T) {
	mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
	defer mock.Close()

	setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
		exchange.GrantTypes = append(exchange.GrantTypes, oidc.GrantTypeAuthorizationCode)
		exchange.ResponseTypes = []string{oidc.ResponseTypeAuthorizationCodeFlow}
		exchange.RedirectURIs = []string{testOIDCRedirectURI}
		exchange.ConsentMode = "implicit"
		exchange.SubjectTokenTypesSupported = []string{oidc.TokenTypeIDToken}
		exchange.UserinfoSignedResponseAlg = oidc.SigningAlgRSAUsingSHA256
		exchange.UserinfoSignedResponseKeyID = testOIDCKeyID
	})

	response := mustGetTestOIDCClientTokenResponse(t, mock, testOIDCTokenExchangeID)

	idToken, ok := response["id_token"].(string)

	require.True(t, ok)

	accessToken, ok := response["access_token"].(string)

	require.True(t, ok)

	rw, r := newTestOAuth2Request(t, fasthttp.MethodGet, testOIDCUserinfoEndpoint, nil)

	r.Header.Set(fasthttp.HeaderAuthorization, "Bearer "+accessToken)

	OpenIDConnectUserinfo(mock.Ctx, rw, r)

	require.Equal(t, http.StatusOK, rw.Code)

	claims := mustDecodeTestJWTClaims(t, rw.Body.String())
	claims[oidc.ClaimExpirationTime] = time.Now().Add(time.Hour).Unix()
	claims[oidc.ClaimIssuer] = mustDecodeTestJWTClaims(t, idToken)[oidc.ClaimIssuer]
	claims[oidc.ClaimAudience] = []string{testOIDCTokenExchangeID}

	client, err := mock.Ctx.Providers.OpenIDConnect.GetRegisteredClient(mock.Ctx, testOIDCTokenExchangeID)

	require.NoError(t, err)

	token, _, err := mock.Ctx.Providers.OpenIDConnect.GetJWTStrategy(mock.Ctx).Encode(mock.Ctx, fjwt.MapClaims(claims), fjwt.WithClient(fjwt.NewUserInfoClient(client)))

	require.NoError(t, err)

	strategy := &oidc.IDTokenSubjectValidationStrategy{TokenValidationStrategy: &openid.DefaultIDTokenValidationStrategy{Strategy: mock.Ctx.Providers.OpenIDConnect.GetJWTStrategy(mock.Ctx)}}

	requester := oauthelia2.NewAccessRequest(&oidc.Session{})
	requester.Client = client

	validated, err := strategy.ValidateIDToken(mock.Ctx, requester, idToken)

	require.NoError(t, err)
	assert.Contains(t, validated, oidc.ClaimAuthorizedParty)

	_, err = (&openid.DefaultIDTokenValidationStrategy{Strategy: mock.Ctx.Providers.OpenIDConnect.GetJWTStrategy(mock.Ctx)}).ValidateIDToken(mock.Ctx, requester, token)

	require.NoError(t, err, "the default strategy alone must accept the re-signed UserInfo JWT")

	validated, err = strategy.ValidateIDToken(mock.Ctx, requester, token)

	assert.Nil(t, validated)

	var rfc *oauthelia2.RFC6749Error

	require.ErrorAs(t, err, &rfc)

	assert.Equal(t, "invalid_request", rfc.ErrorField)
	assert.Equal(t, "The token is not an ID Token issued by this authorization server.", rfc.HintField)

	rw, r = newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
		testOIDCFormParameterGrantType:        []string{oidc.GrantTypeTokenExchange},
		oidc.FormParameterClientID:            []string{testOIDCTokenExchangeID},
		testOIDCFormParameterClientSecret:     []string{testOIDCClientSecretValue},
		testOIDCFormParameterSubjectToken:     []string{token},
		testOIDCFormParameterSubjectTokenType: []string{oidc.TokenTypeIDToken},
	})

	OAuth2TokenPOST(mock.Ctx, rw, r)

	body := getTestOAuth2ErrorResponse(t, rw)

	assert.Equal(t, http.StatusBadRequest, rw.Code, body)
	assert.Equal(t, "invalid_request", body["error"])
	assert.Contains(t, body["error_description"], "Unable to parse the id_token")
}

func TestOIDCIDTokenDistinguishingClaims(t *testing.T) {
	mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
	defer mock.Close()

	setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
		subject.UserinfoSignedResponseAlg = oidc.SigningAlgRSAUsingSHA256
		subject.UserinfoSignedResponseKeyID = testOIDCKeyID
		subject.Scopes = append(subject.Scopes, oidc.ScopeProfile, oidc.ScopeEmail, oidc.ScopeGroups, oidc.ScopeOfflineAccess)
	})

	response := mustGetTestOIDCClientTokenResponseWithScope(t, mock, testOIDCAuthorizationCodeID, "openid profile email groups")

	idToken, ok := response["id_token"].(string)

	require.True(t, ok)

	accessToken, ok := response["access_token"].(string)

	require.True(t, ok)

	rw, r := newTestOAuth2Request(t, fasthttp.MethodGet, testOIDCUserinfoEndpoint, nil)

	r.Header.Set(fasthttp.HeaderAuthorization, "Bearer "+accessToken)

	OpenIDConnectUserinfo(mock.Ctx, rw, r)

	require.Equal(t, http.StatusOK, rw.Code)

	idClaims := mustDecodeTestJWTClaims(t, idToken)
	userinfoClaims := mustDecodeTestJWTClaims(t, rw.Body.String())

	for _, claim := range []string{oidc.ClaimAuthorizedParty, oidc.ClaimExpirationTime} {
		assert.Contains(t, idClaims, claim)
		assert.NotContains(t, userinfoClaims, claim)
	}
}

func getTestOIDCTokenExchangeAuditEntries(mock *mocks.MockAutheliaCtx) (entries []*logrus.Entry) {
	for _, entry := range mock.Hook.AllEntries() {
		if strings.HasPrefix(entry.Message, "Token Exchange ") {
			entries = append(entries, entry)
		}
	}

	return entries
}

func TestOAuth2TokenPOSTTokenExchangeAudit(t *testing.T) {
	t.Run("ShouldLogCompletedExchange", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.ImpersonationAllowed = true
		})

		token := mustGetTestOIDCSubjectAccessToken(t, mock)

		mock.Hook.Reset()

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken))

		require.Equal(t, http.StatusOK, code, response)

		entries := getTestOIDCTokenExchangeAuditEntries(mock)

		require.Len(t, entries, 1)

		entry := entries[0]

		assert.Equal(t, logrus.InfoLevel, entry.Level)
		assert.Equal(t, "Token Exchange completed", entry.Message)
		assert.Equal(t, testOIDCTokenExchangeID, entry.Data["client_id"])
		assert.Equal(t, testUsername, entry.Data["username"])
		assert.NotEmpty(t, entry.Data["subject"])
		assert.NotEmpty(t, entry.Data["oauth2_access_request_id"])
		assert.Equal(t, oidc.TokenTypeAccessToken, entry.Data["subject_token_type"])
		assert.Equal(t, oidc.TokenTypeAccessToken, entry.Data["requested_token_type"])
		assert.Equal(t, oidc.TokenTypeAccessToken, entry.Data["issued_token_type"])
		assert.Equal(t, testOIDCAuthorizationCodeID, entry.Data["subject_token_client_id"])
		assert.Equal(t, true, entry.Data["impersonation"])

		for _, e := range mock.Hook.AllEntries() {
			assert.NotContains(t, e.Message, token)

			for _, v := range e.Data {
				assert.NotContains(t, fmt.Sprint(v), token)
			}
		}
	})

	t.Run("ShouldLogOwnExchangeWithoutImpersonation", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			exchange.GrantTypes = append(exchange.GrantTypes, oidc.GrantTypeAuthorizationCode, oidc.GrantTypeRefreshToken)
			exchange.ResponseTypes = []string{oidc.ResponseTypeAuthorizationCodeFlow}
			exchange.RedirectURIs = []string{testOIDCRedirectURI}
			exchange.Scopes = append(exchange.Scopes, oidc.ScopeOfflineAccess)
			exchange.SubjectTokenTypesSupported = []string{oidc.TokenTypeRefreshToken}
			exchange.OwnRefreshTokenExchangeAllowed = true
		})

		token := mustGetTestOIDCOwnRefreshToken(t, mock)

		mock.Hook.Reset()

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeRefreshToken))

		require.Equal(t, http.StatusOK, code, response)

		entries := getTestOIDCTokenExchangeAuditEntries(mock)

		require.Len(t, entries, 1)

		assert.Equal(t, "Token Exchange completed", entries[0].Message)
		assert.Equal(t, testOIDCTokenExchangeID, entries[0].Data["subject_token_client_id"])
		assert.Equal(t, false, entries[0].Data["impersonation"])
	})

	t.Run("ShouldLogImpersonationDenial", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock)

		token := mustGetTestOIDCSubjectAccessToken(t, mock)

		mock.Hook.Reset()

		code, _ := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken))

		require.Equal(t, http.StatusBadRequest, code)

		entries := getTestOIDCTokenExchangeAuditEntries(mock)

		require.Len(t, entries, 1)

		assert.Equal(t, logrus.WarnLevel, entries[0].Level)
		assert.Equal(t, "Token Exchange denied", entries[0].Message)
		assert.Equal(t, testOIDCTokenExchangeID, entries[0].Data["client_id"])
		assert.Contains(t, fmt.Sprint(entries[0].Data["error"]), "The client is not permitted to perform impersonation")

		for _, e := range mock.Hook.AllEntries() {
			if e.Level <= logrus.ErrorLevel {
				assert.NotContains(t, e.Message, "Token Exchange policy")
			}
		}

		for _, e := range mock.Hook.AllEntries() {
			assert.NotContains(t, e.Message, token)

			for _, v := range e.Data {
				assert.NotContains(t, fmt.Sprint(v), token)
			}
		}
	})

	t.Run("ShouldLogLibraryDenial", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			subject.SubjectTokenClientsSupported = nil
		})

		token := mustGetTestOIDCSubjectAccessToken(t, mock)

		mock.Hook.Reset()

		code, _ := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken))

		require.NotEqual(t, http.StatusOK, code)

		entries := getTestOIDCTokenExchangeAuditEntries(mock)

		require.Len(t, entries, 1)

		assert.Equal(t, logrus.WarnLevel, entries[0].Level)
		assert.Equal(t, "Token Exchange denied", entries[0].Message)
		assert.Equal(t, testOIDCTokenExchangeID, entries[0].Data["client_id"])
		assert.Equal(t, oidc.TokenTypeAccessToken, entries[0].Data["subject_token_type"])
		assert.NotEmpty(t, entries[0].Data["error"])

		for _, e := range mock.Hook.AllEntries() {
			assert.NotContains(t, fmt.Sprint(e.Data), token)
		}
	})

	t.Run("ShouldLogJWTProfileHydrationFailure", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock, func(config *schema.IdentityProvidersOpenIDConnect, subject, exchange *schema.IdentityProvidersOpenIDConnectClient) {
			config.Discovery.JWTResponseAccessTokens = true

			exchange.AccessTokenSignedResponseAlg = oidc.SigningAlgRSAUsingSHA256
			exchange.AccessTokenSignedResponseKeyID = testOIDCKeyID
			exchange.ImpersonationAllowed = true
		})

		token := mustGetTestOIDCSubjectAccessToken(t, mock)

		mock.Hook.Reset()

		mock.Ctx.Providers.UserAttributeResolver = nil

		code, response := doTestOIDCTokenExchange(t, mock, newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken))

		require.Equal(t, http.StatusInternalServerError, code, response)

		entries := getTestOIDCTokenExchangeAuditEntries(mock)

		require.Len(t, entries, 1)

		assert.Equal(t, logrus.WarnLevel, entries[0].Level)
		assert.Equal(t, "Token Exchange denied", entries[0].Message)
		assert.Equal(t, testOIDCTokenExchangeID, entries[0].Data["client_id"])
		assert.NotEmpty(t, entries[0].Data["error"])
	})

	t.Run("ShouldNotLogWhenClientAuthenticationFails", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCTokenExchangeFlow(t, mock)

		token := mustGetTestOIDCSubjectAccessToken(t, mock)

		mock.Hook.Reset()

		values := newTestOIDCTokenExchangeValues(token, oidc.TokenTypeAccessToken)
		values.Set(testOIDCFormParameterClientSecret, "not-the-secret")

		code, _ := doTestOIDCTokenExchange(t, mock, values)

		require.Equal(t, http.StatusBadRequest, code)
		assert.Empty(t, getTestOIDCTokenExchangeAuditEntries(mock))
	})
}

func TestHandleOAuth2TokenExchangeResolveSubject(t *testing.T) {
	subject := uuid.MustParse("5f1a2b3c-4d5e-4f60-8a71-b82c93d4e5f6")
	identifier := &model.UserOpaqueIdentifier{Identifier: subject, Username: testUsername}

	testCases := []struct {
		name     string
		subject  string
		setup    func(mock *mocks.MockAutheliaCtx)
		expected string
	}{
		{
			"ShouldResolveUser",
			subject.String(),
			func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserOpaqueIdentifier(gomock.Any(), subject).Return(identifier, nil)
				mock.UserProviderMock.EXPECT().GetDetailsExtended(testUsername).Return(&authentication.UserDetailsExtended{UserDetails: newTestOIDCUserDetails()}, nil)
			},
			"",
		},
		{
			"ShouldRejectUnparsableSubject",
			"not-a-uuid",
			nil,
			"invalid_grant",
		},
		{
			"ShouldRejectMissingOpaqueIdentifier",
			subject.String(),
			func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserOpaqueIdentifier(gomock.Any(), subject).Return(nil, nil)
			},
			"invalid_grant",
		},
		{
			"ShouldRejectMissingUser",
			subject.String(),
			func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserOpaqueIdentifier(gomock.Any(), subject).Return(identifier, nil)
				mock.UserProviderMock.EXPECT().GetDetailsExtended(testUsername).Return(nil, authentication.ErrUserNotFound)
			},
			"invalid_grant",
		},
		{
			"ShouldFailStorageError",
			subject.String(),
			func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserOpaqueIdentifier(gomock.Any(), subject).Return(nil, errors.New("connection refused"))
			},
			"server_error",
		},
		{
			"ShouldFailUserProviderError",
			subject.String(),
			func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserOpaqueIdentifier(gomock.Any(), subject).Return(identifier, nil)
				mock.UserProviderMock.EXPECT().GetDetailsExtended(testUsername).Return(nil, errors.New("ldap unavailable"))
			},
			"server_error",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			if tc.setup != nil {
				tc.setup(mock)
			}

			session := oidc.NewSession()
			session.Subject = tc.subject

			details, err := handleOAuth2TokenExchangeResolveSubject(mock.Ctx, &oauthelia2.AccessRequest{}, &oidc.RegisteredClient{ID: testOIDCTokenExchangeID}, session)

			if tc.expected == "" {
				require.NoError(t, err)
				assert.Equal(t, testUsername, details.Username)

				return
			}

			require.Error(t, err)
			assert.Nil(t, details)
			assert.Equal(t, tc.expected, oauthelia2.ErrorToRFC6749Error(err).ErrorField)
		})
	}
}

func TestHandleOAuth2TokenExchangeAuthenticationLevel(t *testing.T) {
	withAMR := func(amr ...string) *oidc.Session {
		session := oidc.NewSession()

		session.Claims.AuthenticationMethodsReferences = amr

		return session
	}

	withStoredLevel := func(level authentication.Level, amr ...string) *oidc.Session {
		session := withAMR(amr...)

		session.SetSubjectRequester(&oauthelia2.Request{Session: &oidc.Session{AuthenticationLevel: level}})

		return session
	}

	testCases := []struct {
		name     string
		session  *oidc.Session
		passkey  bool
		expected authentication.Level
	}{
		{"ShouldPreferStoredTwoFactorOverOneFactorAMR", withStoredLevel(authentication.TwoFactor, authorization.AMRPasswordBasedAuthentication), false, authentication.TwoFactor},
		{"ShouldPreferStoredOneFactorOverTwoFactorAMR", withStoredLevel(authentication.OneFactor, authorization.AMRPasswordBasedAuthentication, authorization.AMROneTimePassword), false, authentication.OneFactor},
		{"ShouldFallBackToAMRWhenStoredLevelUnrecorded", withStoredLevel(authentication.NotAuthenticated, authorization.AMRPasswordBasedAuthentication, authorization.AMROneTimePassword), false, authentication.TwoFactor},
		{"ShouldDeriveTwoFactorFromAMR", withAMR(authorization.AMRPasswordBasedAuthentication, authorization.AMROneTimePassword), false, authentication.TwoFactor},
		{"ShouldDeriveOneFactorFromAMR", withAMR(authorization.AMRPasswordBasedAuthentication), false, authentication.OneFactor},
		{"ShouldDeriveTwoFactorFromUserVerifiedPasskeyWhenEnabled", withAMR(authorization.AMRProofOfPossession, authorization.AMRHardwareSecuredKey, authorization.AMRPersonalIdentificationNumber), true, authentication.TwoFactor},
		{"ShouldDeriveOneFactorFromUserVerifiedPasskeyWhenDisabled", withAMR(authorization.AMRProofOfPossession, authorization.AMRHardwareSecuredKey, authorization.AMRPersonalIdentificationNumber), false, authentication.OneFactor},
		{"ShouldDefaultToOneFactorWithoutClaims", &oidc.Session{}, false, authentication.OneFactor},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Configuration.WebAuthn.EnablePasskey2FA = tc.passkey

			assert.Equal(t, tc.expected, handleOAuth2TokenExchangeAuthenticationLevel(mock.Ctx, tc.session))
		})
	}
}
