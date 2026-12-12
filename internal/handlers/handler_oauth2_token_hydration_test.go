// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
)

func TestHandleOAuth2TokenHydration(t *testing.T) {
	subject := uuid.MustParse("e79b6494-8852-4439-860c-159f2cba83dc")

	testCases := []struct {
		name    string
		session *oidc.Session
		handled bool
		setup   func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy)
		expect  func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session)
	}{
		{
			name:    "ShouldHydrateClientCredentialsFlow",
			session: oidc.NewSession(),
			handled: false,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeClientCredentials}).AnyTimes()
				requester.EXPECT().GetRequestedScopes().Return(oauthelia2.Arguments{testOIDCScopeBearerAuthz}).AnyTimes()
				client.EXPECT().GetID().Return(testValue).AnyTimes()
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				assert.True(t, session.ClientCredentials)
				assert.Equal(t, testValue, session.ClientID)
				assert.Equal(t, testValue, session.Claims.Subject)
				assert.Empty(t, session.Subject)
			},
		},
		{
			name:    "ShouldHandleClientCredentialsHydrationError",
			session: oidc.NewSession(),
			handled: true,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				clearForwardedHeaders(mock)

				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeClientCredentials}).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Access Request encountered an error while trying to hydrate the Client Credentials Flow claims", regexpAnyError)
			},
		},
		{
			name:    "ShouldHandleClientCredentialsPopulateError",
			session: oidc.NewSession(),
			handled: true,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeClientCredentials}).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				requester.EXPECT().GetRequestedScopes().Return(oauthelia2.Arguments{testOIDCScopeBearerAuthz, oidc.ScopeProfile}).AnyTimes()

				client.EXPECT().GetID().Return(testValue).AnyTimes()
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Access Request encountered an error while trying to populate the Client Credentials Flow requester", regexpAnyError)
			},
		},
		{
			name:    "ShouldSkipWhenJWTProfileDisabled",
			session: oidc.NewSession(),
			handled: false,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeAuthorizationCode}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(false).AnyTimes()
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				assert.Nil(t, session.AccessToken)
			},
		},
		{
			name:    "ShouldSkipJWTProfileWithoutSubject",
			session: oidc.NewSession(),
			handled: false,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeAuthorizationCode}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				requester.EXPECT().GetRequestedScopes().Return(oauthelia2.Arguments{oidc.ScopeOpenID}).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(true).AnyTimes()
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				assert.Nil(t, session.AccessToken)
			},
		},
		{
			name:    "ShouldHandleDetailerError",
			session: newTestOIDCSessionWithSubject(subject.String()),
			handled: true,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeAuthorizationCode}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				requester.EXPECT().GetRequestedScopes().Return(oauthelia2.Arguments{oidc.ScopeOpenID}).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(true).AnyTimes()

				mock.StorageMock.EXPECT().
					LoadUserOpaqueIdentifier(gomock.Eq(mock.Ctx), gomock.Eq(subject)).
					Return(nil, fmt.Errorf("error in db"))
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Access Request encountered an error while trying to load the user the grant was issued to", regexpAnyError)
			},
		},
		{
			name:    "ShouldHandleClaimsHydrationError",
			session: newTestOIDCSessionWithSubject(subject.String()),
			handled: true,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeAuthorizationCode}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				requester.EXPECT().GetRequestedScopes().Return(oauthelia2.Arguments{oidc.ScopeOpenID}).AnyTimes()
				requester.EXPECT().GetRequestedAt().Return(time.Unix(1000000, 0)).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(true).AnyTimes()
				client.EXPECT().GetClaimsStrategy().Return(strategy).AnyTimes()

				expectSubjectLookup(t, mock, subject)
				expectTestOIDCUserDetailsDigest(mock)

				strategy.EXPECT().
					HydrateAccessTokenClaims(gomock.Any(), gomock.Any(), gomock.Eq(client), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
					Return(fmt.Errorf("bad claims"))
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Access Request encountered an error while trying to hydrate the JWT Profile Access Token claims", regexpAnyError)
			},
		},
		{
			name:    "ShouldHandleUserDetailsUpdatedAtError",
			session: newTestOIDCSessionWithSubject(subject.String()),
			handled: true,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeAuthorizationCode}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				requester.EXPECT().GetRequestedScopes().Return(oauthelia2.Arguments{oidc.ScopeOpenID}).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(true).AnyTimes()

				expectSubjectLookup(t, mock, subject)

				mock.StorageMock.EXPECT().
					LoadUserDetailsDigest(gomock.Eq(mock.Ctx), gomock.Eq(testUsername)).
					Return(nil, fmt.Errorf("error in db"))
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Access Request encountered an error while trying to determine when the user details were last updated", "error in db")
				assert.Nil(t, session.AccessToken)
			},
		},
		{
			name:    "ShouldHydrateJWTProfileClaimsIntoNewAccessToken",
			session: newTestOIDCSessionWithSubject(subject.String()),
			handled: false,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeAuthorizationCode}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				requester.EXPECT().GetRequestedScopes().Return(oauthelia2.Arguments{oidc.ScopeOpenID}).AnyTimes()
				requester.EXPECT().GetRequestedAt().Return(time.Unix(1000000, 0)).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(true).AnyTimes()
				client.EXPECT().GetClaimsStrategy().Return(strategy).AnyTimes()

				expectSubjectLookup(t, mock, subject)
				expectTestOIDCUserDetailsDigest(mock)

				strategy.EXPECT().
					HydrateAccessTokenClaims(gomock.Any(), gomock.Any(), gomock.Eq(client), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
					DoAndReturn(func(_, _, _, _, _, _, _, _, _, _ any, extra map[string]any) error {
						extra["custom"] = "value"

						return nil
					})
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				require.NotNil(t, session.AccessToken)

				assert.Equal(t, "value", session.AccessToken.Claims["custom"])
				assert.NotNil(t, session.AccessToken.Headers)
			},
		},
		{
			name:    "ShouldHydrateJWTProfileClaimsIntoExistingAccessToken",
			session: newTestOIDCSessionWithAccessToken(subject.String()),
			handled: false,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeAuthorizationCode}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				requester.EXPECT().GetRequestedScopes().Return(oauthelia2.Arguments{oidc.ScopeOpenID}).AnyTimes()
				requester.EXPECT().GetRequestedAt().Return(time.Unix(1000000, 0)).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(true).AnyTimes()
				client.EXPECT().GetClaimsStrategy().Return(strategy).AnyTimes()

				expectSubjectLookup(t, mock, subject)
				expectTestOIDCUserDetailsDigest(mock)

				strategy.EXPECT().
					HydrateAccessTokenClaims(gomock.Any(), gomock.Any(), gomock.Eq(client), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
					DoAndReturn(func(_, _, _, _, _, _, _, _, _, _ any, extra map[string]any) error {
						extra["fresh"] = true

						return nil
					})
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				require.NotNil(t, session.AccessToken)

				assert.Equal(t, true, session.AccessToken.Claims["fresh"])
				assert.NotContains(t, session.AccessToken.Claims, "stale")
				assert.Equal(t, testOIDCKeyID, session.AccessToken.Headers[oidc.JWTHeaderKeyIdentifier])
			},
		},
		{
			name:    "ShouldNotSetAccessTokenWhenNoClaimsProduced",
			session: newTestOIDCSessionWithSubject(subject.String()),
			handled: false,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeAuthorizationCode}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				requester.EXPECT().GetRequestedScopes().Return(oauthelia2.Arguments{oidc.ScopeOpenID}).AnyTimes()
				requester.EXPECT().GetRequestedAt().Return(time.Unix(1000000, 0)).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(true).AnyTimes()
				client.EXPECT().GetClaimsStrategy().Return(strategy).AnyTimes()

				expectSubjectLookup(t, mock, subject)
				expectTestOIDCUserDetailsDigest(mock)

				strategy.EXPECT().
					HydrateAccessTokenClaims(gomock.Any(), gomock.Any(), gomock.Eq(client), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
					Return(nil)
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				assert.Nil(t, session.AccessToken)
			},
		},
		{
			name:    "ShouldSkipLevelCheckForGrantWithoutRecordedLevel",
			session: newTestOIDCSessionWithSubject(subject.String()),
			handled: false,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeRefreshToken}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(false).AnyTimes()
				client.EXPECT().GetAuthorizationPolicy().Return(oidc.ClientAuthorizationPolicy{DefaultPolicy: authorization.TwoFactor}).AnyTimes()

				expectSubjectLookup(t, mock, subject)
			},
		},
		{
			name:    "ShouldDenyGrantWithoutRecordedLevelWhenPolicyDenies",
			session: newTestOIDCSessionWithSubject(subject.String()),
			handled: true,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeRefreshToken}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetAuthorizationPolicy().Return(oidc.ClientAuthorizationPolicy{DefaultPolicy: authorization.Denied}).AnyTimes()

				expectSubjectLookup(t, mock, subject)
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Access Request was refused as the client authorization policy does not permit the user the grant was issued to", regexpAnyError)
			},
		},
		{
			name:    "ShouldPermitGrantAtRequiredLevel",
			session: newTestOIDCSessionWithSubjectAndLevel(subject.String(), authentication.TwoFactor),
			handled: false,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeRefreshToken}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(false).AnyTimes()
				client.EXPECT().GetAuthorizationPolicy().Return(oidc.ClientAuthorizationPolicy{DefaultPolicy: authorization.TwoFactor}).AnyTimes()

				expectSubjectLookup(t, mock, subject)
			},
		},
		{
			name:    "ShouldDenyGrantBelowRequiredLevel",
			session: newTestOIDCSessionWithSubjectAndLevel(subject.String(), authentication.OneFactor),
			handled: true,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeRefreshToken}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetAuthorizationPolicy().Return(oidc.ClientAuthorizationPolicy{DefaultPolicy: authorization.TwoFactor}).AnyTimes()

				expectSubjectLookup(t, mock, subject)
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Access Request was refused as the client authorization policy does not permit the user the grant was issued to", regexpAnyError)
			},
		},
		{
			name:    "ShouldHydrateJWTProfileClaimsWithGrantedScopes",
			session: newTestOIDCSessionWithSubject(subject.String()),
			handled: false,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeRefreshToken}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{oidc.ScopeProfile}).AnyTimes()
				requester.EXPECT().GetRequestedScopes().Return(oauthelia2.Arguments{oidc.ScopeProfile, oidc.ScopeEmail}).AnyTimes()
				requester.EXPECT().GetRequestedAt().Return(time.Unix(1000000, 0)).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(true).AnyTimes()
				client.EXPECT().GetClaimsStrategy().Return(strategy).AnyTimes()

				expectSubjectLookup(t, mock, subject)
				expectTestOIDCUserDetailsDigest(mock)

				strategy.EXPECT().
					HydrateAccessTokenClaims(gomock.Any(), gomock.Any(), gomock.Eq(client), gomock.Eq(oauthelia2.Arguments{oidc.ScopeProfile}), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
					Return(nil)
			},
		},
		{
			name:    "ShouldHydrateJWTProfileClaimsWithEmptyGrantedScopesOnRefresh",
			session: newTestOIDCSessionWithGrantedScopes(subject.String(), oidc.ScopeProfile),
			handled: false,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeRefreshToken}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				requester.EXPECT().GetRequestedScopes().Return(oauthelia2.Arguments{oidc.ScopeEmail}).AnyTimes()
				requester.EXPECT().GetRequestedAt().Return(time.Unix(1000000, 0)).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(true).AnyTimes()
				client.EXPECT().GetClaimsStrategy().Return(strategy).AnyTimes()

				expectSubjectLookup(t, mock, subject)
				expectTestOIDCUserDetailsDigest(mock)

				strategy.EXPECT().
					HydrateAccessTokenClaims(gomock.Any(), gomock.Any(), gomock.Eq(client), gomock.Eq(oauthelia2.Arguments{}), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
					Return(nil)
			},
		},
		{
			name:    "ShouldHydrateJWTProfileClaimsWithSessionGrantedScopes",
			session: newTestOIDCSessionWithGrantedScopes(subject.String(), oidc.ScopeProfile),
			handled: false,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeAuthorizationCode}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				requester.EXPECT().GetRequestedScopes().Return(oauthelia2.Arguments{oidc.ScopeProfile, oidc.ScopeEmail}).AnyTimes()
				requester.EXPECT().GetRequestedAt().Return(time.Unix(1000000, 0)).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(true).AnyTimes()
				client.EXPECT().GetClaimsStrategy().Return(strategy).AnyTimes()

				expectSubjectLookup(t, mock, subject)
				expectTestOIDCUserDetailsDigest(mock)

				strategy.EXPECT().
					HydrateAccessTokenClaims(gomock.Any(), gomock.Any(), gomock.Eq(client), gomock.Eq(oauthelia2.Arguments{oidc.ScopeProfile}), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
					Return(nil)
			},
		},
		{
			name:    "ShouldHydrateJWTProfileClaimsWithNoSessionGrantedScopes",
			session: newTestOIDCSessionWithGrantedScopes(subject.String()),
			handled: false,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeAuthorizationCode}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{}).AnyTimes()
				requester.EXPECT().GetRequestedScopes().Return(oauthelia2.Arguments{oidc.ScopeProfile, oidc.ScopeEmail}).AnyTimes()
				requester.EXPECT().GetRequestedAt().Return(time.Unix(1000000, 0)).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(true).AnyTimes()
				client.EXPECT().GetClaimsStrategy().Return(strategy).AnyTimes()

				expectSubjectLookup(t, mock, subject)
				expectTestOIDCUserDetailsDigest(mock)

				strategy.EXPECT().
					HydrateAccessTokenClaims(gomock.Any(), gomock.Any(), gomock.Eq(client), gomock.Eq(oauthelia2.Arguments{}), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
					Return(nil)
			},
		},
		{
			name:    "ShouldRehydrateIDTokenClaimsOnRefresh",
			session: newTestOIDCSessionWithIDTokenExtra(subject.String(), map[string]any{oidc.ClaimGroups: []string{"stale"}, "custom": "stale"}),
			handled: false,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeRefreshToken}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{oidc.ScopeOpenID, oidc.ScopeGroups}).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(false).AnyTimes()
				client.EXPECT().GetClaimsStrategy().Return(strategy).AnyTimes()

				expectSubjectLookup(t, mock, subject)
				expectTestOIDCUserDetailsDigest(mock)

				strategy.EXPECT().
					HydrateIDTokenClaims(gomock.Any(), gomock.Any(), gomock.Eq(client), gomock.Eq(oauthelia2.Arguments{oidc.ScopeOpenID, oidc.ScopeGroups}), gomock.Eq(oauthelia2.Arguments{oidc.ClaimGroups}), gomock.Any(), gomock.Any(), gomock.Eq(time.Unix(1000000, 0).UTC()), gomock.Any(), gomock.Nil(), gomock.Any(), gomock.Eq(false)).
					DoAndReturn(func(_, _, _, _, _, _, _, _, _, _ any, extra map[string]any, _ bool) error {
						extra[oidc.ClaimGroups] = []string{"fresh"}

						return nil
					})
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				assert.Equal(t, map[string]any{oidc.ClaimGroups: []string{"fresh"}}, session.Claims.Extra)
			},
		},
		{
			name:    "ShouldNotRehydrateIDTokenClaimsOnRefreshWithoutOpenIDScope",
			session: newTestOIDCSessionWithIDTokenExtra(subject.String(), map[string]any{"custom": "kept"}),
			handled: false,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeRefreshToken}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{oidc.ScopeOfflineAccess}).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetEnableJWTProfileOAuthAccessTokens().Return(false).AnyTimes()

				expectSubjectLookup(t, mock, subject)
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				assert.Equal(t, map[string]any{"custom": "kept"}, session.Claims.Extra)
			},
		},
		{
			name:    "ShouldHandleRefreshIDTokenClaimsHydrationError",
			session: newTestOIDCSessionWithIDTokenExtra(subject.String(), nil),
			handled: true,
			setup: func(t *testing.T, mock *mocks.MockAutheliaCtx, requester *mocks.MockAccessRequester, client *mocks.MockOIDCClient, strategy *mocks.MockClaimsStrategy) {
				clearForwardedHeaders(mock)

				requester.EXPECT().GetGrantTypes().Return(oauthelia2.Arguments{oidc.GrantTypeRefreshToken}).AnyTimes()
				requester.EXPECT().GetGrantedScopes().Return(oauthelia2.Arguments{oidc.ScopeOpenID}).AnyTimes()
				requester.EXPECT().GetID().Return(testValue).AnyTimes()

				client.EXPECT().GetClaimsStrategy().Return(strategy).AnyTimes()

				expectSubjectLookup(t, mock, subject)
				expectTestOIDCUserDetailsDigest(mock)

				strategy.EXPECT().
					HydrateIDTokenClaims(gomock.Any(), gomock.Any(), gomock.Eq(client), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
					Return(fmt.Errorf("bad claims"))
			},
			expect: func(t *testing.T, mock *mocks.MockAutheliaCtx, session *oidc.Session) {
				AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Access Request encountered an error while trying to hydrate the refreshed ID Token claims", regexpAnyError)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			setupTestOIDCProvider(t, mock, nil)

			requester := mocks.NewMockAccessRequester(mock.Ctrl)
			client := mocks.NewMockOIDCClient(mock.Ctrl)
			strategy := mocks.NewMockClaimsStrategy(mock.Ctrl)

			if tc.setup != nil {
				tc.setup(t, mock, requester, client, strategy)
			}

			client.EXPECT().GetAuthorizationPolicy().Return(oidc.ClientAuthorizationPolicy{DefaultPolicy: authorization.OneFactor}).AnyTimes()

			err := handleOAuth2TokenHydration(mock.Ctx, requester, client, tc.session)

			assert.Equal(t, tc.handled, err != nil)

			if tc.expect != nil {
				tc.expect(t, mock, tc.session)
			}
		})
	}
}

func expectSubjectLookup(t *testing.T, mock *mocks.MockAutheliaCtx, subject uuid.UUID) {
	t.Helper()

	mock.StorageMock.EXPECT().
		LoadUserOpaqueIdentifier(gomock.Eq(mock.Ctx), gomock.Eq(subject)).
		Return(&model.UserOpaqueIdentifier{Service: "openid", Username: testUsername, Identifier: subject}, nil)

	mock.UserProviderMock.EXPECT().
		GetDetailsExtended(gomock.Eq(testUsername)).
		Return(&authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: testUsername, DisplayName: testDisplayName, Emails: []string{testEmail}}}, nil)
}

func expectTestOIDCUserDetailsDigest(mock *mocks.MockAutheliaCtx) {
	gomock.InOrder(
		mock.StorageMock.EXPECT().LoadUserDetailsDigest(gomock.Eq(mock.Ctx), gomock.Eq(testUsername)).Return(nil, nil),
		mock.StorageMock.EXPECT().SaveUserDetailsDigest(gomock.Eq(mock.Ctx), gomock.Eq(testUsername), gomock.Any()).Return(nil),
	)
}

func newTestOIDCSessionWithSubject(subject string) (session *oidc.Session) {
	session = oidc.NewSession()
	session.Subject = subject

	return session
}

func newTestOIDCSessionWithSubjectAndLevel(subject string, level authentication.Level) (session *oidc.Session) {
	session = newTestOIDCSessionWithSubject(subject)
	session.AuthenticationLevel = level

	return session
}

func newTestOIDCSessionWithAccessToken(subject string) (session *oidc.Session) {
	session = newTestOIDCSessionWithSubject(subject)
	session.AccessToken = &oidc.AccessTokenSession{
		Headers: map[string]any{oidc.JWTHeaderKeyIdentifier: testOIDCKeyID},
		Claims:  map[string]any{"stale": true},
	}

	return session
}

func newTestOIDCSessionWithGrantedScopes(subject string, scopes ...string) (session *oidc.Session) {
	session = newTestOIDCSessionWithSubject(subject)

	session.GrantedScopes = append([]string{}, scopes...)

	return session
}

func newTestOIDCSessionWithIDTokenExtra(subject string, extra map[string]any) (session *oidc.Session) {
	session = newTestOIDCSessionWithSubject(subject)
	session.GrantedClaims = []string{oidc.ClaimGroups}
	session.Claims.Extra = extra
	session.SetRequestedAt(time.Unix(1000000, 0).UTC())

	return session
}
