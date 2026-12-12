// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc_test

import (
	"context"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"authelia.com/provider/jose"
	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/handler/rfc8693"
	"authelia.com/provider/oauth2/token/jwt"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
)

func TestNewClient(t *testing.T) {
	const kidSigEnc1 = "kid-sig-enc-1"

	config := schema.IdentityProvidersOpenIDConnectClient{}
	client := oidc.NewClient(config, &schema.IdentityProvidersOpenIDConnect{}, nil)
	assert.Equal(t, "", client.GetID())
	assert.Equal(t, "", client.GetName())
	assert.Len(t, client.GetResponseModes(), 0)
	assert.Len(t, client.GetResponseTypes(), 1)
	assert.Equal(t, "", client.GetSectorIdentifierURI())
	assert.False(t, client.GetClientSecret().Valid())

	bclient, ok := client.(*oidc.RegisteredClient)
	require.True(t, ok)
	assert.Equal(t, "", bclient.UserinfoSignedResponseAlg)
	assert.Equal(t, oidc.SigningAlgNone, client.GetUserinfoSignedResponseAlg())
	assert.Equal(t, "", client.GetUserinfoSignedResponseKeyID())
	assert.Equal(t, oidc.SigningAlgNone, client.GetIntrospectionSignedResponseAlg())
	assert.Equal(t, "", client.GetIntrospectionSignedResponseKeyID())

	_, ok = client.(*oidc.RegisteredClient)
	assert.True(t, ok)

	config = schema.IdentityProvidersOpenIDConnectClient{
		ID:                  myclient,
		Name:                myclientname,
		AuthorizationPolicy: twofactor,
		Secret:              tOpenIDConnectPlainTextClientSecret,
		RedirectURIs:        []string{examplecom},
		Scopes:              schema.DefaultOpenIDConnectClientConfiguration.Scopes,
		ResponseTypes:       schema.DefaultOpenIDConnectClientConfiguration.ResponseTypes,
		GrantTypes:          schema.DefaultOpenIDConnectClientConfiguration.GrantTypes,
		ResponseModes:       schema.DefaultOpenIDConnectClientConfiguration.ResponseModes,
		ApplicationType:     oidc.ApplicationTypeNative,
	}

	client = oidc.NewClient(config, &schema.IdentityProvidersOpenIDConnect{}, nil)

	assert.Equal(t, myclient, client.GetID())
	assert.True(t, oauthelia2.IsNativeClient(client))
	require.Len(t, client.GetResponseModes(), 1)
	assert.Equal(t, oauthelia2.ResponseModeFormPost, client.GetResponseModes()[0])
	assert.Equal(t, authorization.TwoFactor, client.GetAuthorizationPolicyRequiredLevel(authorization.Subject{}))
	assert.Equal(t, oauthelia2.Arguments(nil), client.GetAudience())

	config = schema.IdentityProvidersOpenIDConnectClient{
		TokenEndpointAuthMethod: oidc.ClientAuthMethodClientSecretPost,
	}

	client = oidc.NewClient(config, &schema.IdentityProvidersOpenIDConnect{}, map[string]oidc.ClientAuthorizationPolicy{})

	fclient, ok := client.(*oidc.RegisteredClient)

	require.True(t, ok)

	assert.Equal(t, "", fclient.UserinfoSignedResponseAlg)
	assert.Equal(t, oidc.SigningAlgNone, client.GetUserinfoSignedResponseAlg())
	assert.Equal(t, oidc.SigningAlgNone, fclient.GetUserinfoSignedResponseAlg())
	assert.Equal(t, oidc.SigningAlgNone, fclient.UserinfoSignedResponseAlg)

	assert.Equal(t, "", fclient.UserinfoSignedResponseKeyID)
	assert.Equal(t, "", client.GetUserinfoSignedResponseKeyID())
	assert.Equal(t, "", fclient.GetUserinfoSignedResponseKeyID())

	fclient.UserinfoSignedResponseKeyID = kidSigEnc1

	assert.Equal(t, kidSigEnc1, client.GetUserinfoSignedResponseKeyID())
	assert.Equal(t, kidSigEnc1, fclient.GetUserinfoSignedResponseKeyID())

	assert.Equal(t, "", fclient.UserinfoEncryptedResponseKeyID)
	assert.Equal(t, "", client.GetUserinfoEncryptedResponseKeyID())

	fclient.UserinfoEncryptedResponseKeyID = kidSigEnc1

	assert.Equal(t, kidSigEnc1, client.GetUserinfoEncryptedResponseKeyID())

	assert.Equal(t, "", fclient.UserinfoEncryptedResponseAlg)
	assert.Equal(t, "", client.GetUserinfoEncryptedResponseAlg())

	fclient.UserinfoEncryptedResponseAlg = oidc.EncryptionAlgA192GCMKW
	assert.Equal(t, oidc.EncryptionAlgA192GCMKW, client.GetUserinfoEncryptedResponseAlg())

	assert.Equal(t, "", fclient.UserinfoEncryptedResponseEnc)
	assert.Equal(t, "", client.GetUserinfoEncryptedResponseEnc())

	fclient.UserinfoEncryptedResponseEnc = oidc.EncryptionEncA128GCM
	assert.Equal(t, oidc.EncryptionEncA128GCM, client.GetUserinfoEncryptedResponseEnc())

	assert.Equal(t, "", fclient.IntrospectionSignedResponseAlg)
	assert.Equal(t, oidc.SigningAlgNone, client.GetIntrospectionSignedResponseAlg())
	assert.Equal(t, oidc.SigningAlgNone, fclient.GetIntrospectionSignedResponseAlg())
	assert.Equal(t, oidc.SigningAlgNone, fclient.IntrospectionSignedResponseAlg)

	assert.Equal(t, "", fclient.AuthorizationSignedResponseAlg)
	assert.Equal(t, oidc.SigningAlgRSAUsingSHA256, client.GetAuthorizationSignedResponseAlg())
	assert.Equal(t, oidc.SigningAlgRSAUsingSHA256, fclient.GetAuthorizationSignedResponseAlg())
	assert.Equal(t, oidc.SigningAlgRSAUsingSHA256, fclient.AuthorizationSignedResponseAlg)

	assert.Equal(t, "", fclient.AuthorizationSignedResponseKeyID)
	assert.Equal(t, "", client.GetAuthorizationSignedResponseKeyID())

	fclient.AuthorizationSignedResponseKeyID = kidSigEnc1

	assert.Equal(t, kidSigEnc1, client.GetAuthorizationSignedResponseKeyID())

	assert.Equal(t, "", fclient.AuthorizationEncryptedResponseKeyID)
	assert.Equal(t, "", client.GetAuthorizationEncryptedResponseKeyID())

	fclient.AuthorizationEncryptedResponseKeyID = kidSigEnc1

	assert.Equal(t, kidSigEnc1, client.GetAuthorizationEncryptedResponseKeyID())

	assert.Equal(t, "", fclient.AuthorizationEncryptedResponseAlg)
	assert.Equal(t, "", client.GetAuthorizationEncryptedResponseAlg())

	fclient.AuthorizationEncryptedResponseAlg = oidc.EncryptionAlgA192GCMKW

	assert.Equal(t, oidc.EncryptionAlgA192GCMKW, client.GetAuthorizationEncryptedResponseAlg())

	assert.Equal(t, "", fclient.AuthorizationEncryptedResponseEnc)
	assert.Equal(t, "", client.GetAuthorizationEncryptedResponseEnc())

	fclient.AuthorizationEncryptedResponseEnc = oidc.EncryptionEncA128GCM

	assert.Equal(t, oidc.EncryptionEncA128GCM, client.GetAuthorizationEncryptedResponseEnc())

	assert.Equal(t, "", fclient.IntrospectionSignedResponseKeyID)
	assert.Equal(t, "", client.GetIntrospectionSignedResponseKeyID())
	assert.Equal(t, "", fclient.GetIntrospectionSignedResponseKeyID())

	fclient.IntrospectionSignedResponseKeyID = kidSigEnc1

	assert.Equal(t, kidSigEnc1, client.GetIntrospectionSignedResponseKeyID())
	assert.Equal(t, kidSigEnc1, fclient.GetIntrospectionSignedResponseKeyID())

	fclient.IntrospectionSignedResponseAlg = oidc.SigningAlgRSAUsingSHA512

	assert.Equal(t, oidc.SigningAlgRSAUsingSHA512, client.GetIntrospectionSignedResponseAlg())
	assert.Equal(t, oidc.SigningAlgRSAUsingSHA512, fclient.GetIntrospectionSignedResponseAlg())

	assert.Equal(t, "", fclient.IntrospectionEncryptedResponseKeyID)
	assert.Equal(t, "", client.GetIntrospectionEncryptedResponseKeyID())

	fclient.IntrospectionEncryptedResponseKeyID = kidSigEnc1

	assert.Equal(t, kidSigEnc1, client.GetIntrospectionEncryptedResponseKeyID())

	assert.Equal(t, "", fclient.IntrospectionEncryptedResponseAlg)
	assert.Equal(t, "", client.GetIntrospectionEncryptedResponseAlg())

	fclient.IntrospectionEncryptedResponseAlg = oidc.EncryptionAlgA192GCMKW
	assert.Equal(t, oidc.EncryptionAlgA192GCMKW, client.GetIntrospectionEncryptedResponseAlg())

	assert.Equal(t, "", fclient.IntrospectionEncryptedResponseEnc)
	assert.Equal(t, "", client.GetIntrospectionEncryptedResponseEnc())

	fclient.IntrospectionEncryptedResponseEnc = oidc.EncryptionEncA128GCM
	assert.Equal(t, oidc.EncryptionEncA128GCM, client.GetIntrospectionEncryptedResponseEnc())

	assert.Equal(t, "", fclient.IDTokenSignedResponseAlg)
	assert.Equal(t, oidc.SigningAlgRSAUsingSHA256, client.GetIDTokenSignedResponseAlg())
	assert.Equal(t, oidc.SigningAlgRSAUsingSHA256, fclient.GetIDTokenSignedResponseAlg())
	assert.Equal(t, oidc.SigningAlgRSAUsingSHA256, fclient.IDTokenSignedResponseAlg)

	assert.Equal(t, "", fclient.IDTokenSignedResponseKeyID)
	assert.Equal(t, "", client.GetIDTokenSignedResponseKeyID())
	assert.Equal(t, "", fclient.GetIDTokenSignedResponseKeyID())

	fclient.IDTokenSignedResponseKeyID = kidSigEnc1

	assert.Equal(t, kidSigEnc1, client.GetIDTokenSignedResponseKeyID())
	assert.Equal(t, kidSigEnc1, fclient.GetIDTokenSignedResponseKeyID())

	assert.Equal(t, "", fclient.IDTokenEncryptedResponseKeyID)
	assert.Equal(t, "", client.GetIDTokenEncryptedResponseKeyID())

	fclient.IDTokenEncryptedResponseKeyID = kidSigEnc1

	assert.Equal(t, kidSigEnc1, client.GetIDTokenEncryptedResponseKeyID())

	assert.Equal(t, "", fclient.IDTokenEncryptedResponseAlg)
	assert.Equal(t, "", client.GetIDTokenEncryptedResponseAlg())

	fclient.IDTokenEncryptedResponseAlg = oidc.EncryptionAlgA192GCMKW

	assert.Equal(t, oidc.EncryptionAlgA192GCMKW, client.GetIDTokenEncryptedResponseAlg())

	assert.Equal(t, "", fclient.IDTokenEncryptedResponseEnc)
	assert.Equal(t, "", client.GetIDTokenEncryptedResponseEnc())

	fclient.IDTokenEncryptedResponseEnc = oidc.EncryptionEncA128GCM

	assert.Equal(t, oidc.EncryptionEncA128GCM, client.GetIDTokenEncryptedResponseEnc())

	assert.Equal(t, "", fclient.AccessTokenSignedResponseAlg)
	assert.False(t, client.GetEnableJWTProfileOAuthAccessTokens())
	assert.Equal(t, oidc.SigningAlgNone, client.GetAccessTokenSignedResponseAlg())
	assert.Equal(t, oidc.SigningAlgNone, fclient.GetAccessTokenSignedResponseAlg())
	assert.Equal(t, oidc.SigningAlgNone, fclient.AccessTokenSignedResponseAlg)
	assert.False(t, client.GetEnableJWTProfileOAuthAccessTokens())

	assert.Equal(t, "", fclient.AccessTokenSignedResponseKeyID)
	assert.Equal(t, "", client.GetAccessTokenSignedResponseKeyID())
	assert.Equal(t, "", fclient.GetAccessTokenSignedResponseKeyID())

	fclient.AccessTokenSignedResponseKeyID = kidSigEnc1

	assert.Equal(t, kidSigEnc1, client.GetAccessTokenSignedResponseKeyID())
	assert.Equal(t, kidSigEnc1, fclient.GetAccessTokenSignedResponseKeyID())
	assert.False(t, client.GetEnableJWTProfileOAuthAccessTokens())

	fclient.AccessTokenSignedResponseAlg = oidc.SigningAlgRSAUsingSHA256

	assert.True(t, client.GetEnableJWTProfileOAuthAccessTokens())

	assert.Equal(t, "", fclient.AccessTokenEncryptedResponseKeyID)
	assert.Equal(t, "", client.GetAccessTokenEncryptedResponseKeyID())

	fclient.AccessTokenEncryptedResponseKeyID = kidSigEnc1

	assert.Equal(t, kidSigEnc1, client.GetAccessTokenEncryptedResponseKeyID())

	assert.Equal(t, "", fclient.AccessTokenEncryptedResponseAlg)
	assert.Equal(t, "", client.GetAccessTokenEncryptedResponseAlg())

	fclient.AccessTokenEncryptedResponseAlg = oidc.EncryptionAlgA192GCMKW

	assert.Equal(t, oidc.EncryptionAlgA192GCMKW, client.GetAccessTokenEncryptedResponseAlg())

	assert.Equal(t, "", fclient.AccessTokenEncryptedResponseEnc)
	assert.Equal(t, "", client.GetAccessTokenEncryptedResponseEnc())

	fclient.AccessTokenEncryptedResponseEnc = oidc.EncryptionEncA128GCM

	assert.Equal(t, oidc.EncryptionEncA128GCM, client.GetAccessTokenEncryptedResponseEnc())

	assert.Equal(t, oidc.ClientAuthMethodClientSecretPost, fclient.TokenEndpointAuthMethod)
	assert.Equal(t, oidc.ClientAuthMethodClientSecretPost, fclient.GetTokenEndpointAuthMethod())

	assert.Equal(t, "", fclient.TokenEndpointAuthSigningAlg)
	assert.Equal(t, oidc.SigningAlgRSAUsingSHA256, fclient.GetTokenEndpointAuthSigningAlg())
	assert.Equal(t, oidc.SigningAlgRSAUsingSHA256, fclient.TokenEndpointAuthSigningAlg)

	assert.Equal(t, "", fclient.RevocationEndpointAuthMethod)
	assert.Equal(t, "", fclient.GetRevocationEndpointAuthMethod())

	fclient.RevocationEndpointAuthMethod = oidc.ClientAuthMethodClientSecretPost

	assert.Equal(t, oidc.ClientAuthMethodClientSecretPost, fclient.GetRevocationEndpointAuthMethod())

	assert.Equal(t, "", fclient.RevocationEndpointAuthSigningAlg)
	assert.Equal(t, "", fclient.GetRevocationEndpointAuthSigningAlg())
	assert.Equal(t, "", fclient.RevocationEndpointAuthSigningAlg)

	fclient.RevocationEndpointAuthSigningAlg = oidc.SigningAlgRSAUsingSHA256

	assert.Equal(t, oidc.SigningAlgRSAUsingSHA256, fclient.GetRevocationEndpointAuthSigningAlg())

	assert.Equal(t, "", fclient.IntrospectionEndpointAuthMethod)
	assert.Equal(t, "", fclient.GetIntrospectionEndpointAuthMethod())

	fclient.Public = true
	assert.Equal(t, oidc.ClientAuthMethodNone, fclient.GetIntrospectionEndpointAuthMethod())
	assert.Equal(t, oidc.ClientAuthMethodNone, fclient.IntrospectionEndpointAuthMethod)
	fclient.Public = false

	assert.Equal(t, "", fclient.IntrospectionEndpointAuthSigningAlg)
	assert.Equal(t, "", fclient.GetIntrospectionEndpointAuthSigningAlg())

	assert.Equal(t, "", fclient.RequestObjectSigningAlg)
	assert.Equal(t, "", fclient.GetRequestObjectSigningAlg())

	assert.False(t, fclient.GetJWTSecuredAuthorizationRequestJWTValidationHeaderAllowEmptyType())
	assert.Nil(t, fclient.GetJWTSecuredAuthorizationRequestJWTValidationHeaderAllowTypes())

	fclient.RequestObjectSigningAlg = oidc.SigningAlgNone

	assert.True(t, fclient.GetJWTSecuredAuthorizationRequestJWTValidationHeaderAllowEmptyType(), "an unsigned request object needs no 'typ' header")

	fclient.RequestObjectSigningAlg = oidc.SigningAlgRSAUsingSHA256

	assert.Equal(t, oidc.SigningAlgRSAUsingSHA256, fclient.GetRequestObjectSigningAlg())
	assert.False(t, fclient.GetJWTSecuredAuthorizationRequestJWTValidationHeaderAllowEmptyType(), "a signed request object keeps its 'typ' header check")

	assert.Nil(t, fclient.JSONWebKeysURI)
	assert.Equal(t, "", fclient.GetJSONWebKeysURI())

	fclient.JSONWebKeysURI = MustParseRequestURI("https://example.com")
	assert.Equal(t, "https://example.com", fclient.GetJSONWebKeysURI())

	var niljwks *jose.JSONWebKeySet

	assert.Equal(t, niljwks, fclient.JSONWebKeys)
	assert.Equal(t, niljwks, fclient.GetJSONWebKeys())

	assert.Equal(t, oidc.ClientConsentMode(0), fclient.ConsentPolicy.Mode)
	assert.Equal(t, time.Second*0, fclient.ConsentPolicy.Duration)
	assert.Equal(t, oidc.ClientConsentPolicy{Mode: oidc.ClientConsentModeExplicit}, fclient.GetConsentPolicy())

	fclient.TokenEndpointAuthMethod = ""
	fclient.Public = false
	assert.Equal(t, oidc.ClientAuthMethodClientSecretBasic, fclient.GetTokenEndpointAuthMethod())
	assert.Equal(t, oidc.ClientAuthMethodClientSecretBasic, fclient.TokenEndpointAuthMethod)

	fclient.TokenEndpointAuthMethod = ""
	fclient.Public = true
	assert.Equal(t, oidc.ClientAuthMethodNone, fclient.GetTokenEndpointAuthMethod())
	assert.Equal(t, oidc.ClientAuthMethodNone, fclient.TokenEndpointAuthMethod)

	assert.Equal(t, []string(nil), fclient.RequestURIs)
	assert.Equal(t, []string(nil), fclient.GetRequestURIs())
}

func TestBaseClient_Misc(t *testing.T) {
	testCases := []struct {
		name     string
		setup    func(client *oidc.RegisteredClient)
		expected func(t *testing.T, client *oidc.RegisteredClient)
	}{
		{
			"ShouldReturnGetRefreshFlowIgnoreOriginalGrantedScopes",
			func(client *oidc.RegisteredClient) {
				client.RefreshFlowIgnoreOriginalGrantedScopes = true
			},
			func(t *testing.T, client *oidc.RegisteredClient) {
				assert.True(t, client.GetRefreshFlowIgnoreOriginalGrantedScopes(context.TODO()))
			},
		},
		{
			"ShouldReturnGetRefreshFlowIgnoreOriginalGrantedScopesFalse",
			func(client *oidc.RegisteredClient) {
				client.RefreshFlowIgnoreOriginalGrantedScopes = false
			},
			func(t *testing.T, client *oidc.RegisteredClient) {
				assert.False(t, client.GetRefreshFlowIgnoreOriginalGrantedScopes(context.TODO()))
			},
		},
		{
			"ShouldReturnClientAuthorizationPolicy",
			func(client *oidc.RegisteredClient) {
				client.AuthorizationPolicy = oidc.ClientAuthorizationPolicy{
					DefaultPolicy: authorization.OneFactor,
				}
			},
			func(t *testing.T, client *oidc.RegisteredClient) {
				assert.Equal(t, authorization.OneFactor, client.GetAuthorizationPolicy().DefaultPolicy)
			},
		},
		{
			"ShouldReturnClientAuthorizationPolicyEmpty",
			func(client *oidc.RegisteredClient) {
				client.AuthorizationPolicy = oidc.ClientAuthorizationPolicy{}
			},
			func(t *testing.T, client *oidc.RegisteredClient) {
				assert.Equal(t, authorization.Bypass, client.GetAuthorizationPolicy().DefaultPolicy)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := &oidc.RegisteredClient{}

			tc.setup(client)

			tc.expected(t, client)
		})
	}
}

func TestIsAuthenticationLevelSufficient(t *testing.T) {
	c := &oidc.RegisteredClient{}

	c.AuthorizationPolicy = oidc.ClientAuthorizationPolicy{DefaultPolicy: authorization.Bypass}
	assert.False(t, c.IsAuthenticationLevelSufficient(authentication.NotAuthenticated, authorization.Subject{}))
	assert.True(t, c.IsAuthenticationLevelSufficient(authentication.OneFactor, authorization.Subject{}))
	assert.True(t, c.IsAuthenticationLevelSufficient(authentication.TwoFactor, authorization.Subject{}))

	c.AuthorizationPolicy = oidc.ClientAuthorizationPolicy{DefaultPolicy: authorization.OneFactor}
	assert.False(t, c.IsAuthenticationLevelSufficient(authentication.NotAuthenticated, authorization.Subject{}))
	assert.True(t, c.IsAuthenticationLevelSufficient(authentication.OneFactor, authorization.Subject{}))
	assert.True(t, c.IsAuthenticationLevelSufficient(authentication.TwoFactor, authorization.Subject{}))

	c.AuthorizationPolicy = oidc.ClientAuthorizationPolicy{DefaultPolicy: authorization.TwoFactor}
	assert.False(t, c.IsAuthenticationLevelSufficient(authentication.NotAuthenticated, authorization.Subject{}))
	assert.False(t, c.IsAuthenticationLevelSufficient(authentication.OneFactor, authorization.Subject{}))
	assert.True(t, c.IsAuthenticationLevelSufficient(authentication.TwoFactor, authorization.Subject{}))

	c.AuthorizationPolicy = oidc.ClientAuthorizationPolicy{DefaultPolicy: authorization.Denied}
	assert.False(t, c.IsAuthenticationLevelSufficient(authentication.NotAuthenticated, authorization.Subject{}))
	assert.False(t, c.IsAuthenticationLevelSufficient(authentication.OneFactor, authorization.Subject{}))
	assert.False(t, c.IsAuthenticationLevelSufficient(authentication.TwoFactor, authorization.Subject{}))
}

func TestClient_GetConsentResponseBody(t *testing.T) {
	consentPCD := time.Hour * 10

	testCases := []struct {
		name           string
		client         *oidc.RegisteredClient
		session        oidc.RequesterFormSession
		form           url.Values
		authTime       time.Time
		disablePreConf bool
		expected       oidc.ConsentGetResponseBody
	}{
		{
			"ShouldHandleNils",
			nil,
			nil,
			nil,
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
			},
		},
		{
			"ShouldHandleStandard",
			nil,
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
			},
			url.Values{
				oidc.FormParameterState:        []string{"123"},
				oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s %s", oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile)},
				oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
			},
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
			},
		},
		{
			"ShouldHandleRequestedResource",
			nil,
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
				RequestedResource: []string{"https://api.example.com", "https://api.example.com/v2"},
			},
			url.Values{
				oidc.FormParameterState:        []string{"123"},
				oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s", oidc.ScopeOpenID, oidc.ScopeProfile)},
				oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
			},
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
				Resource:          []string{"https://api.example.com", "https://api.example.com/v2"},
			},
		},
		{
			"ShouldHandleStandardPreConfiguration",
			&oidc.RegisteredClient{
				ID:            myclient,
				Name:          myclientname,
				ConsentPolicy: oidc.NewClientConsentPolicy(oidc.ClientConsentModePreConfigured.String(), &consentPCD),
			},
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
			},
			url.Values{
				oidc.FormParameterState:        []string{"123"},
				oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s", oidc.ScopeOpenID, oidc.ScopeProfile)},
				oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
			},
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
				PreConfiguration:  true,
			},
		},
		{
			"ShouldHandleNoPreConfigurationForPublicClientWithoutAssuredIdentity",
			&oidc.RegisteredClient{
				ID:            myclient,
				Name:          myclientname,
				Public:        true,
				ConsentPolicy: oidc.NewClientConsentPolicy(oidc.ClientConsentModePreConfigured.String(), &consentPCD),
			},
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
			},
			url.Values{
				oidc.FormParameterState:        []string{"123"},
				oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s", oidc.ScopeOpenID, oidc.ScopeProfile)},
				oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
				oidc.FormParameterRedirectURI:  []string{"http://127.0.0.1:43210/callback"},
			},
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
				PreConfiguration:  false,
			},
		},
		{
			"ShouldHandlePreConfigurationForPublicClientWithAssuredIdentity",
			&oidc.RegisteredClient{
				ID:            myclient,
				Name:          myclientname,
				Public:        true,
				ConsentPolicy: oidc.NewClientConsentPolicy(oidc.ClientConsentModePreConfigured.String(), &consentPCD),
			},
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
			},
			url.Values{
				oidc.FormParameterState:        []string{"123"},
				oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s", oidc.ScopeOpenID, oidc.ScopeProfile)},
				oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
				oidc.FormParameterRedirectURI:  []string{"https://app.example.com/callback"},
			},
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
				PreConfiguration:  true,
			},
		},
		{
			"ShouldHandleNoPreConfigurationForRefreshTokens",
			&oidc.RegisteredClient{
				ID:            myclient,
				Name:          myclientname,
				ConsentPolicy: oidc.NewClientConsentPolicy(oidc.ClientConsentModePreConfigured.String(), &consentPCD),
			},
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
			},
			url.Values{
				oidc.FormParameterState:        []string{"123"},
				oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s %s", oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile)},
				oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
			},
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
				PreConfiguration:  false,
			},
		},
		{
			"ShouldHandleExplicitConsentAuthCodeFlowRefreshToken",
			&oidc.RegisteredClient{
				ID:            myclient,
				Name:          myclientname,
				ConsentPolicy: oidc.NewClientConsentPolicy(oidc.ClientConsentModePreConfigured.String(), &consentPCD),
			},
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
			},
			url.Values{
				oidc.FormParameterState:        []string{"123"},
				oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s %s", oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile)},
				oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
			},
			time.Unix(19000000000, 0),
			true,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
				PreConfiguration:  false,
			},
		},
		{
			"ShouldHandlePreConfiguredConsentAuthCodeFlowRefreshToken",
			&oidc.RegisteredClient{
				ID:            myclient,
				Name:          myclientname,
				ConsentPolicy: oidc.NewClientConsentPolicy(oidc.ClientConsentModePreConfigured.String(), &consentPCD),
			},
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
			},
			url.Values{
				oidc.FormParameterState:        []string{"123"},
				oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s %s", oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile)},
				oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
			},
			time.Unix(19000000000, 0),
			true,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
				PreConfiguration:  false,
			},
		},
		{
			"ShouldHandleFormFromSession",
			nil,
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
				Form: url.Values{
					oidc.FormParameterState:        []string{"123"},
					oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s %s", oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile)},
					oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
				}.Encode(),
			},
			nil,
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
			},
		},
		{
			"ShouldHandleRequireLogin",
			nil,
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
				RequestedAt:       time.Unix(19000000020, 0),
			},
			url.Values{
				oidc.FormParameterState:        []string{"123"},
				oidc.FormParameterPrompt:       []string{oidc.PromptLogin},
				oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s %s", oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile)},
				oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
			},
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
				RequireLogin:      true,
			},
		},
		{
			"ShouldHandleRequireLoginSession",
			nil,
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
				RequestedAt:       time.Unix(19000000020, 0),
				Form: url.Values{
					oidc.FormParameterState:        []string{"123"},
					oidc.FormParameterPrompt:       []string{oidc.PromptLogin},
					oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s %s", oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile)},
					oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
				}.Encode(),
			},
			nil,
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
				RequireLogin:      true,
			},
		},
		{
			"ShouldHandleRequireLoginMaxAge",
			nil,
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
				RequestedAt:       time.Unix(19000000020, 0),
			},
			url.Values{
				oidc.FormParameterState:        []string{"123"},
				oidc.FormParameterMaximumAge:   []string{"1"},
				oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s %s", oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile)},
				oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
			},
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
				RequireLogin:      true,
			},
		},
		{
			"ShouldHandleRequireLoginMaxAgeSession",
			nil,
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
				RequestedAt:       time.Unix(19000000020, 0),
				Form: url.Values{
					oidc.FormParameterState:        []string{"123"},
					oidc.FormParameterMaximumAge:   []string{"1"},
					oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
				}.Encode(),
			},
			nil,
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
				RequireLogin:      true,
			},
		},
		{
			"ShouldHandleFormParseError",
			nil,
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
				RequestedAt:       time.Unix(19000000020, 0),
				Form:              ";=1",
			},
			nil,
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
			},
		},
		{
			"ShouldHandlePromptConsent",
			&oidc.RegisteredClient{
				ID:            myclient,
				Name:          myclientname,
				ConsentPolicy: oidc.NewClientConsentPolicy(oidc.ClientConsentModePreConfigured.String(), &consentPCD),
			},
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
				RequestedAt:       time.Unix(19000000020, 0),
				Form: url.Values{
					oidc.FormParameterState:        []string{"123"},
					oidc.FormParameterPrompt:       []string{oidc.PromptConsent},
					oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s", oidc.ScopeOpenID, oidc.ScopeProfile)},
					oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
				}.Encode(),
			},
			url.Values{
				oidc.FormParameterState:        []string{"123"},
				oidc.FormParameterPrompt:       []string{oidc.PromptConsent},
				oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s", oidc.ScopeOpenID, oidc.ScopeProfile)},
				oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
			},
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
				PreConfiguration:  false,
			},
		},
		{
			"ShouldHandlePromptConsentMulti",
			&oidc.RegisteredClient{
				ID:            myclient,
				Name:          myclientname,
				ConsentPolicy: oidc.NewClientConsentPolicy(oidc.ClientConsentModePreConfigured.String(), &consentPCD),
			},
			&model.OAuth2ConsentSession{
				RequestedScopes:   []string{oidc.ScopeOpenID, oidc.ScopeProfile},
				RequestedAudience: []string{"https://example.com"},
				RequestedAt:       time.Unix(19000000020, 0),
				Form: url.Values{
					oidc.FormParameterState:        []string{"123"},
					oidc.FormParameterPrompt:       []string{fmt.Sprintf("%s %s", oidc.PromptConsent, oidc.PromptSelectAccount)},
					oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s", oidc.ScopeOpenID, oidc.ScopeProfile)},
					oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
				}.Encode(),
			},
			url.Values{
				oidc.FormParameterState:        []string{"123"},
				oidc.FormParameterPrompt:       []string{fmt.Sprintf("%s %s", oidc.PromptConsent, oidc.PromptSelectAccount)},
				oidc.FormParameterScope:        []string{fmt.Sprintf("%s %s", oidc.ScopeOpenID, oidc.ScopeProfile)},
				oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
			},
			time.Unix(19000000000, 0),
			false,
			oidc.ConsentGetResponseBody{
				ClientID:          myclient,
				ClientDescription: myclientname,
				Scopes:            []string{oidc.ScopeOpenID, oidc.ScopeProfile},
				Audience:          []string{"https://example.com"},
				PreConfiguration:  false,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := tc.client

			if client == nil {
				client = &oidc.RegisteredClient{
					ID:   myclient,
					Name: myclientname,
				}
			}

			actual := client.GetConsentResponseBody(tc.session, tc.form, tc.authTime, time.Unix(19000000020, 0), tc.disablePreConf)

			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestClient_GetAudience(t *testing.T) {
	c := &oidc.RegisteredClient{}

	audience := c.GetAudience()
	assert.Len(t, audience, 0)

	c.Audience = []string{examplecom}

	audience = c.GetAudience()
	require.Len(t, audience, 1)
	assert.Equal(t, examplecom, audience[0])
}

func TestClient_GetScopes(t *testing.T) {
	c := &oidc.RegisteredClient{}

	scopes := c.GetScopes()
	assert.Len(t, scopes, 0)

	c.Scopes = []string{oidc.ScopeOpenID}

	scopes = c.GetScopes()
	require.Len(t, scopes, 1)
	assert.Equal(t, oidc.ScopeOpenID, scopes[0])
}

func TestClient_GetGrantTypes(t *testing.T) {
	c := &oidc.RegisteredClient{}

	grantTypes := c.GetGrantTypes()
	require.Len(t, grantTypes, 1)
	assert.Equal(t, oidc.GrantTypeAuthorizationCode, grantTypes[0])

	c.GrantTypes = []string{oidc.GrantTypeDeviceCode}

	grantTypes = c.GetGrantTypes()
	require.Len(t, grantTypes, 1)
	assert.Equal(t, oidc.GrantTypeDeviceCode, grantTypes[0])
}

func TestClient_Hashing(t *testing.T) {
	c := &oidc.RegisteredClient{}

	c.ClientSecret = &oidc.ClientSecretDigest{PasswordDigest: tOpenIDConnectPlainTextClientSecret}

	assert.True(t, c.ClientSecret.MatchBytes([]byte("client-secret")))
}

func TestClient_GetID(t *testing.T) {
	c := &oidc.RegisteredClient{}

	id := c.GetID()
	assert.Equal(t, "", id)

	c.ID = myclient

	id = c.GetID()
	assert.Equal(t, myclient, id)
}

func TestClient_GetRedirectURIs(t *testing.T) {
	c := &oidc.RegisteredClient{}

	redirectURIs := c.GetRedirectURIs()
	require.Len(t, redirectURIs, 0)

	c.RedirectURIs = []string{examplecom}

	redirectURIs = c.GetRedirectURIs()
	require.Len(t, redirectURIs, 1)
	assert.Equal(t, examplecom, redirectURIs[0])
}

func TestClient_GetResponseModes(t *testing.T) {
	c := &oidc.RegisteredClient{}

	responseModes := c.GetResponseModes()
	require.Len(t, responseModes, 0)

	c.ResponseModes = []oauthelia2.ResponseModeType{
		oauthelia2.ResponseModeDefault, oauthelia2.ResponseModeFormPost,
		oauthelia2.ResponseModeQuery, oauthelia2.ResponseModeFragment,
	}

	responseModes = c.GetResponseModes()
	require.Len(t, responseModes, 4)
	assert.Equal(t, oauthelia2.ResponseModeDefault, responseModes[0])
	assert.Equal(t, oauthelia2.ResponseModeFormPost, responseModes[1])
	assert.Equal(t, oauthelia2.ResponseModeQuery, responseModes[2])
	assert.Equal(t, oauthelia2.ResponseModeFragment, responseModes[3])
}

func TestClient_GetResponseTypes(t *testing.T) {
	c := &oidc.RegisteredClient{}

	responseTypes := c.GetResponseTypes()
	require.Len(t, responseTypes, 1)
	assert.Equal(t, oidc.ResponseTypeAuthorizationCodeFlow, responseTypes[0])

	c.ResponseTypes = []string{oidc.ResponseTypeAuthorizationCodeFlow, oidc.ResponseTypeImplicitFlowIDToken}

	responseTypes = c.GetResponseTypes()
	require.Len(t, responseTypes, 2)
	assert.Equal(t, oidc.ResponseTypeAuthorizationCodeFlow, responseTypes[0])
	assert.Equal(t, oidc.ResponseTypeImplicitFlowIDToken, responseTypes[1])
}

func TestNewClientPKCE(t *testing.T) {
	testCases := []struct {
		name                               string
		have                               schema.IdentityProvidersOpenIDConnectClient
		expectedEnforcePKCE                bool
		expectedEnforcePKCEChallengeMethod bool
		expected                           string
	}{
		{
			"ShouldNotEnforcePKCEAndNotErrorOnNonPKCERequest",
			schema.IdentityProvidersOpenIDConnectClient{},
			false,
			false,
			"",
		},
		{
			"ShouldEnforcePKCEAndErrorOnNonPKCERequest",
			schema.IdentityProvidersOpenIDConnectClient{RequirePKCE: true},
			true,
			false,
			"",
		},
		{
			"ShouldEnforcePKCEAndNotErrorOnPKCERequest",
			schema.IdentityProvidersOpenIDConnectClient{RequirePKCE: true},
			true,
			false,
			"",
		},
		{"ShouldEnforcePKCEFromChallengeMethodAndErrorOnNonPKCERequest",
			schema.IdentityProvidersOpenIDConnectClient{PKCEChallengeMethod: "S256"},
			true,
			true,
			"S256",
		},
		{"ShouldEnforcePKCEFromChallengeMethodAndErrorOnInvalidChallengeMethod",
			schema.IdentityProvidersOpenIDConnectClient{PKCEChallengeMethod: "S256"},
			true,
			true,
			"S256",
		},
		{"ShouldEnforcePKCEFromChallengeMethodAndNotErrorOnValidRequest",
			schema.IdentityProvidersOpenIDConnectClient{PKCEChallengeMethod: "S256"},
			true,
			true,
			"S256",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := oidc.NewClient(tc.have, &schema.IdentityProvidersOpenIDConnect{}, nil)

			assert.Equal(t, tc.expectedEnforcePKCE, client.GetEnforcePKCE())
			assert.Equal(t, tc.expectedEnforcePKCEChallengeMethod, client.GetEnforcePKCEChallengeMethod())
			assert.Equal(t, tc.expected, client.GetPKCEChallengeMethod())
		})
	}
}

func TestNewClientPAR(t *testing.T) {
	testCases := []struct {
		name     string
		have     schema.IdentityProvidersOpenIDConnectClient
		expected bool
	}{
		{
			"ShouldNotEnforcEPARAndNotErrorOnNonPARRequest",
			schema.IdentityProvidersOpenIDConnectClient{},
			false,
		},
		{
			"ShouldEnforcePARAndErrorOnNonPARRequest",
			schema.IdentityProvidersOpenIDConnectClient{RequirePushedAuthorizationRequests: true},
			true,
		},
		{
			"ShouldEnforcePARAndErrorOnNonPARRequest",
			schema.IdentityProvidersOpenIDConnectClient{RequirePushedAuthorizationRequests: true},
			true,
		},
		{
			"ShouldEnforcePARAndNotErrorOnPARRequest",
			schema.IdentityProvidersOpenIDConnectClient{RequirePushedAuthorizationRequests: true},
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := oidc.NewClient(tc.have, &schema.IdentityProvidersOpenIDConnect{}, nil)

			assert.Equal(t, tc.expected, client.GetRequirePushedAuthorizationRequests())
		})
	}
}

func TestNewClientRequireSignedRequestObject(t *testing.T) {
	testCases := []struct {
		name     string
		have     schema.IdentityProvidersOpenIDConnectClient
		expected bool
	}{
		{
			"ShouldNotRequireSignedRequestObject",
			schema.IdentityProvidersOpenIDConnectClient{},
			false,
		},
		{
			"ShouldRequireSignedRequestObject",
			schema.IdentityProvidersOpenIDConnectClient{RequireSignedRequestObject: true},
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := oidc.NewClient(tc.have, &schema.IdentityProvidersOpenIDConnect{}, nil)

			registered, ok := client.(*oidc.RegisteredClient)
			require.True(t, ok)

			assert.Equal(t, tc.expected, registered.GetRequireSignedRequestObject())
		})
	}
}

func TestClient_GetEffectiveLifespan(t *testing.T) {
	type subcase struct {
		name     string
		gt       oauthelia2.GrantType
		tt       oauthelia2.TokenType
		fallback time.Duration
		expected time.Duration
	}

	testCases := []struct {
		name     string
		have     schema.IdentityProvidersOpenIDConnectLifespan
		subcases []subcase
	}{
		{
			"ShouldHandleEdgeCases",
			schema.IdentityProvidersOpenIDConnectLifespan{
				IdentityProvidersOpenIDConnectLifespanToken: schema.IdentityProvidersOpenIDConnectLifespanToken{
					AccessToken:   time.Hour * 1,
					RefreshToken:  time.Hour * 2,
					IDToken:       time.Hour * 3,
					AuthorizeCode: time.Minute * 5,
				},
			},
			[]subcase{
				{
					"ShouldHandleInvalidTokenTypeFallbackToProvidedFallback",
					oauthelia2.GrantTypeAuthorizationCode,
					oauthelia2.TokenType(abc),
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleInvalidGrantTypeFallbackToTokenType",
					oauthelia2.GrantType(abc),
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute * 5,
				},
			},
		},
		{
			"ShouldHandleUnconfiguredClient",
			schema.IdentityProvidersOpenIDConnectLifespan{},
			[]subcase{
				{
					"ShouldHandleAuthorizationCodeFlowAuthorizationCode",
					oauthelia2.GrantTypeAuthorizationCode,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleAuthorizationCodeFlowAccessToken",
					oauthelia2.GrantTypeAuthorizationCode,
					oauthelia2.AccessToken,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleAuthorizationCodeFlowRefreshToken",
					oauthelia2.GrantTypeAuthorizationCode,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleAuthorizationCodeFlowIDToken",
					oauthelia2.GrantTypeAuthorizationCode,
					oauthelia2.IDToken,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleImplicitFlowAuthorizationCode",
					oauthelia2.GrantTypeImplicit,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleImplicitFlowAccessToken",
					oauthelia2.GrantTypeImplicit,
					oauthelia2.AccessToken,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleImplicitFlowRefreshToken",
					oauthelia2.GrantTypeImplicit,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleImplicitFlowIDToken",
					oauthelia2.GrantTypeImplicit,
					oauthelia2.IDToken,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleClientCredentialsFlowAuthorizationCode",
					oauthelia2.GrantTypeClientCredentials,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleClientCredentialsFlowAccessToken",
					oauthelia2.GrantTypeClientCredentials,
					oauthelia2.AccessToken,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleClientCredentialsFlowRefreshToken",
					oauthelia2.GrantTypeClientCredentials,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleClientCredentialsFlowIDToken",
					oauthelia2.GrantTypeClientCredentials,
					oauthelia2.IDToken,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleRefreshTokenFlowAuthorizationCode",
					oauthelia2.GrantTypeRefreshToken,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleRefreshTokenFlowAccessToken",
					oauthelia2.GrantTypeRefreshToken,
					oauthelia2.AccessToken,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleRefreshTokenFlowRefreshToken",
					oauthelia2.GrantTypeRefreshToken,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleRefreshTokenFlowIDToken",
					oauthelia2.GrantTypeRefreshToken,
					oauthelia2.IDToken,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleJWTBearerFlowAuthorizationCode",
					oauthelia2.GrantTypeJWTBearer,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleJWTBearerFlowAccessToken",
					oauthelia2.GrantTypeJWTBearer,
					oauthelia2.AccessToken,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleJWTBearerFlowRefreshToken",
					oauthelia2.GrantTypeJWTBearer,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Minute,
				},
				{
					"ShouldHandleJWTBearerFlowIDToken",
					oauthelia2.GrantTypeJWTBearer,
					oauthelia2.IDToken,
					time.Minute,
					time.Minute,
				},
			},
		},
		{
			"ShouldHandleConfiguredClientByTokenType",
			schema.IdentityProvidersOpenIDConnectLifespan{
				IdentityProvidersOpenIDConnectLifespanToken: schema.IdentityProvidersOpenIDConnectLifespanToken{
					AccessToken:   time.Hour * 1,
					RefreshToken:  time.Hour * 2,
					IDToken:       time.Hour * 3,
					AuthorizeCode: time.Minute * 5,
				},
			},
			[]subcase{
				{
					"ShouldHandleAuthorizationCodeFlowAuthorizationCode",
					oauthelia2.GrantTypeAuthorizationCode,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute * 5,
				},
				{
					"ShouldHandleAuthorizationCodeFlowAccessToken",
					oauthelia2.GrantTypeAuthorizationCode,
					oauthelia2.AccessToken,
					time.Minute,
					time.Hour * 1,
				},
				{
					"ShouldHandleAuthorizationCodeFlowRefreshToken",
					oauthelia2.GrantTypeAuthorizationCode,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Hour * 2,
				},
				{
					"ShouldHandleAuthorizationCodeFlowIDToken",
					oauthelia2.GrantTypeAuthorizationCode,
					oauthelia2.IDToken,
					time.Minute,
					time.Hour * 3,
				},
				{
					"ShouldHandleImplicitFlowAuthorizationCode",
					oauthelia2.GrantTypeImplicit,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute * 5,
				},
				{
					"ShouldHandleImplicitFlowAccessToken",
					oauthelia2.GrantTypeImplicit,
					oauthelia2.AccessToken,
					time.Minute,
					time.Hour * 1,
				},
				{
					"ShouldHandleImplicitFlowRefreshToken",
					oauthelia2.GrantTypeImplicit,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Hour * 2,
				},
				{
					"ShouldHandleImplicitFlowIDToken",
					oauthelia2.GrantTypeImplicit,
					oauthelia2.IDToken,
					time.Minute,
					time.Hour * 3,
				},
				{
					"ShouldHandleClientCredentialsFlowAuthorizationCode",
					oauthelia2.GrantTypeClientCredentials,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute * 5,
				},
				{
					"ShouldHandleClientCredentialsFlowAccessToken",
					oauthelia2.GrantTypeClientCredentials,
					oauthelia2.AccessToken,
					time.Minute,
					time.Hour * 1,
				},
				{
					"ShouldHandleClientCredentialsFlowRefreshToken",
					oauthelia2.GrantTypeClientCredentials,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Hour * 2,
				},
				{
					"ShouldHandleClientCredentialsFlowIDToken",
					oauthelia2.GrantTypeClientCredentials,
					oauthelia2.IDToken,
					time.Minute,
					time.Hour * 3,
				},
				{
					"ShouldHandleRefreshTokenFlowAuthorizationCode",
					oauthelia2.GrantTypeRefreshToken,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute * 5,
				},
				{
					"ShouldHandleRefreshTokenFlowAccessToken",
					oauthelia2.GrantTypeRefreshToken,
					oauthelia2.AccessToken,
					time.Minute,
					time.Hour * 1,
				},
				{
					"ShouldHandleRefreshTokenFlowRefreshToken",
					oauthelia2.GrantTypeRefreshToken,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Hour * 2,
				},
				{
					"ShouldHandleRefreshTokenFlowIDToken",
					oauthelia2.GrantTypeRefreshToken,
					oauthelia2.IDToken,
					time.Minute,
					time.Hour * 3,
				},
				{
					"ShouldHandleJWTBearerFlowAuthorizationCode",
					oauthelia2.GrantTypeJWTBearer,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute * 5,
				},
				{
					"ShouldHandleJWTBearerFlowAccessToken",
					oauthelia2.GrantTypeJWTBearer,
					oauthelia2.AccessToken,
					time.Minute,
					time.Hour * 1,
				},
				{
					"ShouldHandleJWTBearerFlowRefreshToken",
					oauthelia2.GrantTypeJWTBearer,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Hour * 2,
				},
				{
					"ShouldHandleJWTBearerFlowIDToken",
					oauthelia2.GrantTypeJWTBearer,
					oauthelia2.IDToken,
					time.Minute,
					time.Hour * 3,
				},
			},
		},
		{
			"ShouldHandleConfiguredClientByTokenTypeByGrantType",
			schema.IdentityProvidersOpenIDConnectLifespan{
				IdentityProvidersOpenIDConnectLifespanToken: schema.IdentityProvidersOpenIDConnectLifespanToken{
					AccessToken:   time.Hour * 1,
					RefreshToken:  time.Hour * 2,
					IDToken:       time.Hour * 3,
					AuthorizeCode: time.Minute * 5,
				},
				Grants: schema.IdentityProvidersOpenIDConnectLifespanGrants{
					AuthorizeCode: schema.IdentityProvidersOpenIDConnectLifespanToken{
						AccessToken:   time.Hour * 11,
						RefreshToken:  time.Hour * 12,
						IDToken:       time.Hour * 13,
						AuthorizeCode: time.Minute * 15,
					},
					Implicit: schema.IdentityProvidersOpenIDConnectLifespanToken{
						AccessToken:   time.Hour * 21,
						RefreshToken:  time.Hour * 22,
						IDToken:       time.Hour * 23,
						AuthorizeCode: time.Minute * 25,
					},
					ClientCredentials: schema.IdentityProvidersOpenIDConnectLifespanToken{
						AccessToken:   time.Hour * 31,
						RefreshToken:  time.Hour * 32,
						IDToken:       time.Hour * 33,
						AuthorizeCode: time.Minute * 35,
					},
					RefreshToken: schema.IdentityProvidersOpenIDConnectLifespanToken{
						AccessToken:   time.Hour * 41,
						RefreshToken:  time.Hour * 42,
						IDToken:       time.Hour * 43,
						AuthorizeCode: time.Minute * 45,
					},
					JWTBearer: schema.IdentityProvidersOpenIDConnectLifespanToken{
						AccessToken:   time.Hour * 51,
						RefreshToken:  time.Hour * 52,
						IDToken:       time.Hour * 53,
						AuthorizeCode: time.Minute * 55,
					},
				},
			},
			[]subcase{
				{
					"ShouldHandleAuthorizationCodeFlowAuthorizationCode",
					oauthelia2.GrantTypeAuthorizationCode,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute * 15,
				},
				{
					"ShouldHandleAuthorizationCodeFlowAccessToken",
					oauthelia2.GrantTypeAuthorizationCode,
					oauthelia2.AccessToken,
					time.Minute,
					time.Hour * 11,
				},
				{
					"ShouldHandleAuthorizationCodeFlowRefreshToken",
					oauthelia2.GrantTypeAuthorizationCode,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Hour * 12,
				},
				{
					"ShouldHandleAuthorizationCodeFlowIDToken",
					oauthelia2.GrantTypeAuthorizationCode,
					oauthelia2.IDToken,
					time.Minute,
					time.Hour * 13,
				},
				{
					"ShouldHandleImplicitFlowAuthorizationCode",
					oauthelia2.GrantTypeImplicit,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute * 25,
				},
				{
					"ShouldHandleImplicitFlowAccessToken",
					oauthelia2.GrantTypeImplicit,
					oauthelia2.AccessToken,
					time.Minute,
					time.Hour * 21,
				},
				{
					"ShouldHandleImplicitFlowRefreshToken",
					oauthelia2.GrantTypeImplicit,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Hour * 22,
				},
				{
					"ShouldHandleImplicitFlowIDToken",
					oauthelia2.GrantTypeImplicit,
					oauthelia2.IDToken,
					time.Minute,
					time.Hour * 23,
				},
				{
					"ShouldHandleClientCredentialsFlowAuthorizationCode",
					oauthelia2.GrantTypeClientCredentials,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute * 35,
				},
				{
					"ShouldHandleClientCredentialsFlowAccessToken",
					oauthelia2.GrantTypeClientCredentials,
					oauthelia2.AccessToken,
					time.Minute,
					time.Hour * 31,
				},
				{
					"ShouldHandleClientCredentialsFlowRefreshToken",
					oauthelia2.GrantTypeClientCredentials,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Hour * 32,
				},
				{
					"ShouldHandleClientCredentialsFlowIDToken",
					oauthelia2.GrantTypeClientCredentials,
					oauthelia2.IDToken,
					time.Minute,
					time.Hour * 33,
				},
				{
					"ShouldHandleRefreshTokenFlowAuthorizationCode",
					oauthelia2.GrantTypeRefreshToken,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute * 45,
				},
				{
					"ShouldHandleRefreshTokenFlowAccessToken",
					oauthelia2.GrantTypeRefreshToken,
					oauthelia2.AccessToken,
					time.Minute,
					time.Hour * 41,
				},
				{
					"ShouldHandleRefreshTokenFlowRefreshToken",
					oauthelia2.GrantTypeRefreshToken,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Hour * 42,
				},
				{
					"ShouldHandleRefreshTokenFlowIDToken",
					oauthelia2.GrantTypeRefreshToken,
					oauthelia2.IDToken,
					time.Minute,
					time.Hour * 43,
				},
				{
					"ShouldHandleJWTBearerFlowAuthorizationCode",
					oauthelia2.GrantTypeJWTBearer,
					oauthelia2.AuthorizeCode,
					time.Minute,
					time.Minute * 55,
				},
				{
					"ShouldHandleJWTBearerFlowAccessToken",
					oauthelia2.GrantTypeJWTBearer,
					oauthelia2.AccessToken,
					time.Minute,
					time.Hour * 51,
				},
				{
					"ShouldHandleJWTBearerFlowRefreshToken",
					oauthelia2.GrantTypeJWTBearer,
					oauthelia2.RefreshToken,
					time.Minute,
					time.Hour * 52,
				},
				{
					"ShouldHandleJWTBearerFlowIDToken",
					oauthelia2.GrantTypeJWTBearer,
					oauthelia2.IDToken,
					time.Minute,
					time.Hour * 53,
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{
				ID:       "test",
				Lifespan: "test",
			}, &schema.IdentityProvidersOpenIDConnect{
				Lifespans: schema.IdentityProvidersOpenIDConnectLifespans{
					Custom: map[string]schema.IdentityProvidersOpenIDConnectLifespan{
						"test": tc.have,
					},
				},
			}, nil)

			for _, stc := range tc.subcases {
				t.Run(stc.name, func(t *testing.T) {
					assert.Equal(t, stc.expected, client.GetEffectiveLifespan(stc.gt, stc.tt, stc.fallback))
				})
			}
		})
	}
}

func TestNewClientResponseModes(t *testing.T) {
	testCases := []struct {
		name     string
		have     schema.IdentityProvidersOpenIDConnectClient
		expected []oauthelia2.ResponseModeType
		r        *oauthelia2.AuthorizeRequest
		err      string
		desc     string
	}{
		{
			"ShouldEnforceResponseModePolicyAndAllowDefaultModeQuery",
			schema.IdentityProvidersOpenIDConnectClient{ResponseModes: []string{oidc.ResponseModeQuery}},
			[]oauthelia2.ResponseModeType{oauthelia2.ResponseModeQuery},
			&oauthelia2.AuthorizeRequest{DefaultResponseMode: oauthelia2.ResponseModeQuery, ResponseMode: oauthelia2.ResponseModeDefault, Request: oauthelia2.Request{Form: map[string][]string{oidc.FormParameterResponseMode: nil}}},
			"",
			"",
		},
		{
			"ShouldEnforceResponseModePolicyAndFailOnDefaultMode",
			schema.IdentityProvidersOpenIDConnectClient{ResponseModes: []string{oidc.ResponseModeFormPost}},
			[]oauthelia2.ResponseModeType{oauthelia2.ResponseModeFormPost},
			&oauthelia2.AuthorizeRequest{DefaultResponseMode: oauthelia2.ResponseModeQuery, ResponseMode: oauthelia2.ResponseModeDefault, Request: oauthelia2.Request{Form: map[string][]string{oidc.FormParameterResponseMode: nil}}},
			"invalid_request",
			"The request is missing a required parameter, includes an invalid parameter value, includes a parameter more than once, or is otherwise malformed. The request omitted the response_mode making the default response_mode 'query' based on the other authorization request parameters but registered OAuth 2.0 client doesn't support this response_mode",
		},
		{
			"ShouldNotEnforceConfiguredResponseMode",
			schema.IdentityProvidersOpenIDConnectClient{ResponseModes: []string{oidc.ResponseModeFormPost}},
			[]oauthelia2.ResponseModeType{oauthelia2.ResponseModeFormPost},
			&oauthelia2.AuthorizeRequest{DefaultResponseMode: oauthelia2.ResponseModeQuery, ResponseMode: oauthelia2.ResponseModeQuery, Request: oauthelia2.Request{Form: map[string][]string{oidc.FormParameterResponseMode: {oidc.ResponseModeQuery}}}},
			"",
			"",
		},
		{
			"ShouldNotEnforceUnconfiguredResponseMode",
			schema.IdentityProvidersOpenIDConnectClient{ResponseModes: []string{}},
			[]oauthelia2.ResponseModeType{},
			&oauthelia2.AuthorizeRequest{DefaultResponseMode: oauthelia2.ResponseModeQuery, ResponseMode: oauthelia2.ResponseModeDefault, Request: oauthelia2.Request{Form: map[string][]string{oidc.FormParameterResponseMode: {oidc.ResponseModeQuery}}}},
			"",
			"",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := oidc.NewClient(tc.have, &schema.IdentityProvidersOpenIDConnect{}, nil)

			assert.Equal(t, tc.expected, client.GetResponseModes())

			if tc.r != nil {
				err := client.ValidateResponseModePolicy(tc.r)

				if tc.err != "" {
					require.NotNil(t, err)
					assert.EqualError(t, err, tc.err)
					assert.Equal(t, tc.desc, oauthelia2.ErrorToRFC6749Error(err).WithExposeDebug(true).GetDescription())
				} else {
					assert.NoError(t, err)
				}
			}
		})
	}
}

func TestClient_IsPublic(t *testing.T) {
	c := &oidc.RegisteredClient{}

	assert.False(t, c.IsPublic())

	c.Public = true
	assert.True(t, c.IsPublic())
}

func TestNewClient_JSONWebKeySetURI(t *testing.T) {
	var (
		client     oidc.Client
		registered *oidc.RegisteredClient
		ok         bool
	)

	client = oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{
		TokenEndpointAuthMethod: oidc.ClientAuthMethodClientSecretPost,
		JSONWebKeysURI:          MustParseRequestURI("https://google.com"),
	}, &schema.IdentityProvidersOpenIDConnect{}, nil)

	require.NotNil(t, client)

	registered, ok = client.(*oidc.RegisteredClient)

	require.True(t, ok)

	assert.Equal(t, "https://google.com", registered.GetJSONWebKeysURI())

	client = oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{
		TokenEndpointAuthMethod: oidc.ClientAuthMethodClientSecretPost,
		JSONWebKeysURI:          nil,
	}, &schema.IdentityProvidersOpenIDConnect{}, nil)

	require.NotNil(t, client)

	registered, ok = client.(*oidc.RegisteredClient)

	require.True(t, ok)

	assert.Equal(t, "", registered.GetJSONWebKeysURI())
}

func TestNewClientMTLS(t *testing.T) {
	testCases := []struct {
		name   string
		config schema.IdentityProvidersOpenIDConnectClient
	}{
		{
			"ShouldReturnEmptyValuesByDefault",
			schema.IdentityProvidersOpenIDConnectClient{},
		},
		{
			"ShouldReturnConfiguredValues",
			schema.IdentityProvidersOpenIDConnectClient{
				TokenEndpointAuthMethod:               oidc.ClientAuthMethodTLSClientAuth,
				TLSClientAuthSubjectDN:                "CN=client,O=Example",
				TLSClientAuthSANDNS:                   "client.example.com",
				TLSClientAuthSANURI:                   "https://client.example.com",
				TLSClientAuthSANIP:                    "192.168.0.1",
				TLSClientAuthSANEmail:                 "client@example.com",
				TLSClientCertificateBoundAccessTokens: true,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := oidc.NewClient(tc.config, &schema.IdentityProvidersOpenIDConnect{}, nil)

			registered, ok := client.(*oidc.RegisteredClient)
			require.True(t, ok)

			assert.Equal(t, tc.config.TLSClientAuthSubjectDN, registered.GetTLSClientAuthSubjectDN())
			assert.Equal(t, tc.config.TLSClientAuthSANDNS, registered.GetTLSClientAuthSANDNS())
			assert.Equal(t, tc.config.TLSClientAuthSANURI, registered.GetTLSClientAuthSANURI())
			assert.Equal(t, tc.config.TLSClientAuthSANIP, registered.GetTLSClientAuthSANIP())
			assert.Equal(t, tc.config.TLSClientAuthSANEmail, registered.GetTLSClientAuthSANEmail())
			assert.Equal(t, tc.config.TLSClientCertificateBoundAccessTokens, registered.GetEnableTLSClientAuthBoundAccessTokens())
		})
	}
}

func TestNewClientMTLSSelfSignedJSONWebKeys(t *testing.T) {
	client := oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{
		TokenEndpointAuthMethod: oidc.ClientAuthMethodSelfSignedTLSClientAuth,
		JSONWebKeys: []schema.JWK{
			{
				KeyID:            "self-signed",
				Use:              oidc.KeyUseSignature,
				Algorithm:        oidc.SigningAlgECDSAUsingP256AndSHA256,
				Key:              x509PrivateKeyECDSAP256.Public(),
				CertificateChain: x509CertificateChainECDSAP256,
			},
		},
	}, &schema.IdentityProvidersOpenIDConnect{}, nil)

	jwks := client.GetJSONWebKeys()

	require.NotNil(t, jwks)
	require.Len(t, jwks.Keys, 1)
	require.NotEmpty(t, jwks.Keys[0].Certificates)
	assert.True(t, x509CertificateChainECDSAP256.Certificates()[0].Equal(jwks.Keys[0].Certificates[0]))
}

func TestGetClientSecretPlainText(t *testing.T) {
	plainDigest, digestErr := schema.DecodePasswordDigest("$plaintext$mysecret")
	require.NoError(t, digestErr)

	argon2Digest, digestErr := schema.DecodePasswordDigest("$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM")
	require.NoError(t, digestErr)

	testCases := []struct {
		name   string
		client *oidc.RegisteredClient
		secret []byte
		ok     bool
		err    string
	}{
		{
			name:   "ShouldReturnNotOkAndNilErrorWhenSecretNil",
			client: &oidc.RegisteredClient{ClientSecret: nil},
			secret: nil,
			ok:     false,
			err:    "",
		},
		{
			name:   "ShouldReturnNotOkWhenDigestInvalid",
			client: &oidc.RegisteredClient{ClientSecret: &oidc.ClientSecretDigest{PasswordDigest: &schema.PasswordDigest{}}},
			secret: nil,
			ok:     false,
			err:    "",
		},
		{
			name:   "ShouldReturnOkButNilSecretForNonPlainText",
			client: &oidc.RegisteredClient{ClientSecret: &oidc.ClientSecretDigest{PasswordDigest: argon2Digest}},
			secret: nil,
			ok:     true,
			err:    "",
		},
		{
			name:   "ShouldReturnSecretForPlainText",
			client: &oidc.RegisteredClient{ClientSecret: &oidc.ClientSecretDigest{PasswordDigest: plainDigest}},
			secret: []byte("mysecret"),
			ok:     true,
			err:    "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			secret, ok, err := tc.client.GetClientSecretPlainText()
			assert.Equal(t, tc.secret, secret)
			assert.Equal(t, tc.ok, ok)

			if tc.err != "" {
				assert.EqualError(t, err, tc.err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestGetRotatedClientSecrets(t *testing.T) {
	testCases := []struct {
		name    string
		secrets []*oidc.ClientSecretDigest
	}{
		{
			name:    "ShouldReturnCopyOfRotatedSecrets",
			secrets: []*oidc.ClientSecretDigest{{}, {}},
		},
		{
			name:    "ShouldReturnEmptyWhenNoneConfigured",
			secrets: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{RotatedClientSecrets: tc.secrets}
			actual := c.GetRotatedClientSecrets()

			if tc.secrets == nil {
				assert.Len(t, actual, 0)
				return
			}

			assert.Equal(t, len(tc.secrets), len(actual))

			for i := range tc.secrets {
				assert.Equal(t, tc.secrets[i], actual[i])
			}

			if len(tc.secrets) > 0 {
				tc.secrets[0] = &oidc.ClientSecretDigest{PasswordDigest: schema.NewPasswordDigest(nil)}
				assert.NotEqual(t, tc.secrets[0], actual[0])
			}
		})
	}
}

func TestGetSectorIdentifierURI(t *testing.T) {
	u := &url.URL{Scheme: "https", Host: "example.com", Path: "/sector.json"}
	testCases := []struct {
		name string
		u    *url.URL
		want string
	}{
		{
			name: "ShouldReturnEmptyWhenNil",
			u:    nil,
			want: "",
		},
		{
			name: "ShouldReturnStringWhenSet",
			u:    u,
			want: u.String(),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{SectorIdentifierURI: tc.u}
			assert.Equal(t, tc.want, c.GetSectorIdentifierURI())
		})
	}
}

func TestGetClaimsStrategy(t *testing.T) {
	testCases := []struct {
		name string
		cs   oidc.ClaimsStrategy
	}{
		{
			name: "ShouldReturnNilWhenUnset",
			cs:   nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{ClaimsStrategy: tc.cs}
			assert.Equal(t, tc.cs, c.GetClaimsStrategy())
		})
	}
}

func TestGetRevocationEndpointAuthMethod(t *testing.T) {
	testCases := []struct {
		name   string
		public bool
		method string
		want   string
	}{
		{
			name:   "ShouldReturnNoneWhenPublicAndEmpty",
			public: true,
			method: "",
			want:   oidc.ClientAuthMethodNone,
		},
		{
			name:   "ShouldReturnEmptyWhenPrivateAndEmpty",
			public: false,
			method: "",
			want:   "",
		},
		{
			name:   "ShouldReturnConfiguredWhenSet",
			public: true,
			method: "private_key_jwt",
			want:   "private_key_jwt",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{Public: tc.public, RevocationEndpointAuthMethod: tc.method}
			assert.Equal(t, tc.want, c.GetRevocationEndpointAuthMethod())
		})
	}
}

func TestGetPushedAuthorizeContextLifespan(t *testing.T) {
	testCases := []struct {
		name string
	}{
		{
			name: "ShouldReturnZero",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{}
			assert.Equal(t, time.Duration(0), c.GetPushedAuthorizeContextLifespan())
		})
	}
}

func TestRegisteredClient_GetRefreshTokenMaximumLifespan(t *testing.T) {
	testCases := []struct {
		name     string
		have     *oidc.RegisteredClient
		expected time.Duration
	}{
		{
			name:     "ShouldReturnZeroByDefault",
			have:     &oidc.RegisteredClient{},
			expected: time.Duration(0),
		},
		{
			name:     "ShouldReturnConfiguredValue",
			have:     &oidc.RegisteredClient{Lifespans: schema.IdentityProvidersOpenIDConnectLifespan{RefreshTokenMaximum: time.Hour}},
			expected: time.Hour,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.have.GetRefreshTokenMaximumLifespan())
		})
	}
}

func TestRegisteredClient_GetRefreshTokenGracePeriod(t *testing.T) {
	testCases := []struct {
		name     string
		have     *oidc.RegisteredClient
		fallback time.Duration
		expected time.Duration
	}{
		{
			name:     "ShouldReturnFallbackByDefault",
			have:     &oidc.RegisteredClient{},
			fallback: time.Second * 10,
			expected: time.Second * 10,
		},
		{
			name:     "ShouldReturnZeroFallback",
			have:     &oidc.RegisteredClient{},
			fallback: time.Duration(0),
			expected: time.Duration(0),
		},
		{
			name:     "ShouldReturnConfiguredValue",
			have:     &oidc.RegisteredClient{Lifespans: schema.IdentityProvidersOpenIDConnectLifespan{RefreshTokenGracePeriod: time.Second * 30}},
			fallback: time.Second * 10,
			expected: time.Second * 30,
		},
		{
			name:     "ShouldReturnZeroWhenDisabled",
			have:     &oidc.RegisteredClient{Lifespans: schema.IdentityProvidersOpenIDConnectLifespan{RefreshTokenGracePeriod: -time.Second}},
			fallback: time.Second * 10,
			expected: time.Duration(0),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.have.GetRefreshTokenGracePeriod(tc.fallback))
		})
	}
}

func TestRegisteredClient_GetApplicationType(t *testing.T) {
	testCases := []struct {
		name     string
		have     *oidc.RegisteredClient
		expected string
		native   bool
	}{
		{
			name:     "ShouldReturnEmptyByDefault",
			have:     &oidc.RegisteredClient{},
			expected: "",
			native:   false,
		},
		{
			name:     "ShouldReturnWeb",
			have:     &oidc.RegisteredClient{ApplicationType: oidc.ApplicationTypeWeb},
			expected: oidc.ApplicationTypeWeb,
			native:   false,
		},
		{
			name:     "ShouldReturnNative",
			have:     &oidc.RegisteredClient{ApplicationType: oidc.ApplicationTypeNative},
			expected: oidc.ApplicationTypeNative,
			native:   true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.have.GetApplicationType())
			assert.Equal(t, tc.native, oauthelia2.IsNativeClient(tc.have))
		})
	}
}

func TestRegisteredClientRefreshTokenRotation(t *testing.T) {
	testCases := []struct {
		name     string
		have     *oidc.RegisteredClient
		expected bool
		disabled bool
	}{
		{
			name:     "ShouldRotateByDefault",
			have:     &oidc.RegisteredClient{ID: "app"},
			expected: false,
			disabled: false,
		},
		{
			name:     "ShouldNotRotateConfidentialClient",
			have:     &oidc.RegisteredClient{ID: "app", DisableRefreshTokenRotation: true},
			expected: true,
			disabled: true,
		},
		{
			name:     "ShouldRotatePublicClient",
			have:     &oidc.RegisteredClient{ID: "app", Public: true, DisableRefreshTokenRotation: true},
			expected: true,
			disabled: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.have.GetDisableRefreshTokenRotation())

			config := &oidc.Config{}

			request := &oauthelia2.Request{Client: tc.have, Session: oidc.NewSession()}

			assert.Equal(t, tc.disabled, oauthelia2.IsRefreshTokenRotationDisabledForRequest(context.Background(), config, request))
		})
	}
}

func TestNewClientDisableRefreshTokenRotation(t *testing.T) {
	testCases := []struct {
		name     string
		have     bool
		expected bool
	}{
		{"ShouldMapEnabled", true, true},
		{"ShouldMapDisabled", false, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{ID: "app", DisableRefreshTokenRotation: tc.have}, &schema.IdentityProvidersOpenIDConnect{}, nil)

			rotation, ok := client.(oauthelia2.RefreshTokenRotationClient)

			require.True(t, ok)
			assert.Equal(t, tc.expected, rotation.GetDisableRefreshTokenRotation())
		})
	}
}

func TestNewClientDeviceCodeVerificationURIComplete(t *testing.T) {
	testCases := []struct {
		name     string
		have     bool
		expected bool
	}{
		{"ShouldMapEnabled", true, true},
		{"ShouldMapDisabled", false, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{ID: "app", DeviceCodeVerificationURIComplete: tc.have}, &schema.IdentityProvidersOpenIDConnect{}, nil)

			complete, ok := client.(oauthelia2.RFC8628VerificationURICompleteClient)

			require.True(t, ok)
			assert.Equal(t, tc.expected, complete.GetRFC8628VerificationURIComplete())
		})
	}
}

func TestGetRevokeRefreshTokensExplicit(t *testing.T) {
	testCases := []struct {
		name string
	}{
		{
			name: "ShouldReturnFalse",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{}
			assert.False(t, c.GetRevokeRefreshTokensExplicit(context.Background()))
		})
	}
}

func TestSetJSONWebKeys(t *testing.T) {
	jwks := &jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{KeyID: "kid1", Algorithm: "RS256"}}}
	testCases := []struct {
		name string
		jwks *jose.JSONWebKeySet
	}{
		{
			name: "ShouldSetAndGetJWKS",
			jwks: jwks,
		},
		{
			name: "ShouldSetNilJWKS",
			jwks: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{}
			c.SetJSONWebKeys(tc.jwks)
			assert.Equal(t, tc.jwks, c.GetJSONWebKeys())
		})
	}
}

func TestGetRequestObjectSigningKeyID(t *testing.T) {
	testCases := []struct {
		name string
	}{
		{
			name: "ShouldReturnEmpty",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, "", (&oidc.RegisteredClient{}).GetRequestObjectSigningKeyID())
		})
	}
}

func TestGetRequestObjectEncryptionKeyID(t *testing.T) {
	testCases := []struct {
		name string
	}{
		{
			name: "ShouldReturnEmpty",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, "", (&oidc.RegisteredClient{}).GetRequestObjectEncryptionKeyID())
		})
	}
}

func TestGetRequestObjectEncryptionAlg(t *testing.T) {
	testCases := []struct {
		name string
		alg  string
	}{
		{
			name: "ShouldReturnConfiguredAlg",
			alg:  "RSA-OAEP",
		},
		{
			name: "ShouldReturnEmptyWhenUnset",
			alg:  "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{RequestObjectEncryptionAlg: tc.alg}
			assert.Equal(t, tc.alg, c.GetRequestObjectEncryptionAlg())
		})
	}
}

func TestGetRequestObjectEncryptionEnc(t *testing.T) {
	testCases := []struct {
		name string
		enc  string
	}{
		{
			name: "ShouldReturnConfiguredEnc",
			enc:  "A128GCM",
		},
		{
			name: "ShouldReturnEmptyWhenUnset",
			enc:  "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{RequestObjectEncryptionEnc: tc.enc}
			assert.Equal(t, tc.enc, c.GetRequestObjectEncryptionEnc())
		})
	}
}

func TestGetAllowMultipleAuthenticationMethods(t *testing.T) {
	testCases := []struct {
		name  string
		allow bool
	}{
		{
			name:  "ShouldReturnTrueWhenAllowed",
			allow: true,
		},
		{
			name:  "ShouldReturnFalseWhenNotAllowed",
			allow: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{AllowMultipleAuthenticationMethods: tc.allow}
			assert.Equal(t, tc.allow, c.GetAllowMultipleAuthenticationMethods())
		})
	}
}

func TestNewClientRequestObjectValidation(t *testing.T) {
	testCases := []struct {
		name           string
		have           schema.IdentityProvidersOpenIDConnectClient
		allowEmptyType bool
		requireClaims  bool
	}{
		{
			"ShouldDefaultToDisabled",
			schema.IdentityProvidersOpenIDConnectClient{RequestObjectSigningAlg: oidc.SigningAlgRSAPSSUsingSHA256},
			false,
			false,
		},
		{
			"ShouldAllowEmptyTypeWhenUnsigned",
			schema.IdentityProvidersOpenIDConnectClient{RequestObjectSigningAlg: oidc.SigningAlgNone},
			true,
			false,
		},
		{
			"ShouldAllowEmptyTypeWhenSigned",
			schema.IdentityProvidersOpenIDConnectClient{RequestObjectSigningAlg: oidc.SigningAlgRSAPSSUsingSHA256, RequestObjectJWTValidationHeaderAllowEmptyType: true},
			true,
			false,
		},
		{
			"ShouldRequireAudienceAndLifetime",
			schema.IdentityProvidersOpenIDConnectClient{RequestObjectSigningAlg: oidc.SigningAlgRSAPSSUsingSHA256, RequireRequestObjectAudienceAndLifetime: true},
			false,
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := oidc.NewClient(tc.have, &schema.IdentityProvidersOpenIDConnect{}, nil)

			registered, ok := client.(*oidc.RegisteredClient)
			require.True(t, ok)

			assert.Equal(t, tc.allowEmptyType, registered.GetJWTSecuredAuthorizationRequestJWTValidationHeaderAllowEmptyType())
			assert.Equal(t, tc.requireClaims, registered.GetRequireRequestObjectAudienceAndLifetime())
			assert.Equal(t, time.Duration(0), registered.GetRequestObjectMaximumLifetime())
		})
	}
}

func TestGetClientAssertionJWTValidationHeaderAllowEmptyType(t *testing.T) {
	testCases := []struct {
		name  string
		allow bool
	}{
		{
			name:  "ShouldReturnTrueWhenAllowed",
			allow: true,
		},
		{
			name:  "ShouldReturnFalseWhenNotAllowed",
			allow: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{ClientAssertionJWTValidationHeaderAllowEmptyType: tc.allow}
			assert.Equal(t, tc.allow, c.GetClientAssertionJWTValidationHeaderAllowEmptyType())
		})
	}
}

func TestGetClientAssertionJWTValidationHeaderAllowTypes(t *testing.T) {
	testCases := []struct {
		name     string
		have     []string
		expected []string
	}{
		{
			name:     "ShouldReturnExplicitTypeWhenUnconfigured",
			have:     nil,
			expected: []string{jwt.JSONWebTokenTypeClientAuthentication},
		},
		{
			name:     "ShouldReturnExplicitTypeWhenEmpty",
			have:     []string{},
			expected: []string{jwt.JSONWebTokenTypeClientAuthentication},
		},
		{
			name:     "ShouldReturnConfiguredTypes",
			have:     []string{jwt.JSONWebTokenTypeClientAuthentication, jwt.JSONWebTokenTypeJWT},
			expected: []string{jwt.JSONWebTokenTypeClientAuthentication, jwt.JSONWebTokenTypeJWT},
		},
		{
			name:     "ShouldReturnConfiguredTypesWhenOnlyGeneric",
			have:     []string{jwt.JSONWebTokenTypeJWT},
			expected: []string{jwt.JSONWebTokenTypeJWT},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{ClientAssertionJWTValidationHeaderAllowTypes: tc.have}
			assert.Equal(t, tc.expected, c.GetClientAssertionJWTValidationHeaderAllowTypes())
		})
	}
}

func TestGetIntrospectionPermitted(t *testing.T) {
	testCases := []struct {
		name              string
		have              []string
		expectedPermitted bool
		expectedAudience  []string
	}{
		{
			name:              "ShouldNotPermitWhenUnconfigured",
			have:              nil,
			expectedPermitted: false,
			expectedAudience:  nil,
		},
		{
			name:              "ShouldNotPermitWhenEmpty",
			have:              []string{},
			expectedPermitted: false,
			expectedAudience:  []string{},
		},
		{
			name:              "ShouldPermitWhenConfigured",
			have:              []string{"https://api.example.com", "api"},
			expectedPermitted: true,
			expectedAudience:  []string{"https://api.example.com", "api"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{IntrospectionAudience: tc.have}
			assert.Equal(t, tc.expectedPermitted, c.GetIntrospectionPermitted())
			assert.Equal(t, tc.expectedAudience, c.GetIntrospectionAudience())
		})
	}
}

func TestGetClientCredentialsFlowRequestedScopeImplicit(t *testing.T) {
	testCases := []struct {
		name  string
		allow bool
	}{
		{
			name:  "ShouldReturnTrueWhenEnabled",
			allow: true,
		},
		{
			name:  "ShouldReturnFalseWhenDisabled",
			allow: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{ClientCredentialsFlowAllowImplicitScope: tc.allow}
			assert.Equal(t, tc.allow, c.GetClientCredentialsFlowRequestedScopeImplicit())
		})
	}
}

func TestGetRequestedAudienceImplicit(t *testing.T) {
	testCases := []struct {
		name string
		mode oidc.ClientRequestedAudienceMode
		want bool
	}{
		{
			name: "ShouldReturnTrueWhenImplicit",
			mode: oidc.ClientRequestedAudienceModeImplicit,
			want: true,
		},
		{
			name: "ShouldReturnFalseWhenDefault",
			mode: 0,
			want: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &oidc.RegisteredClient{RequestedAudienceMode: tc.mode}
			assert.Equal(t, tc.want, c.GetRequestedAudienceImplicit())
		})
	}
}

func TestNewClient_LogoURI(t *testing.T) {
	logoHTTPS := mustParseURLLocal(t, "https://example.com/logo.png")

	testCases := []struct {
		name string
		logo *url.URL
		want *url.URL
	}{
		{name: "ShouldDefaultToNilWhenUnset", logo: nil, want: nil},
		{name: "ShouldRoundTripHTTPSURL", logo: logoHTTPS, want: logoHTTPS},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := schema.IdentityProvidersOpenIDConnectClient{LogoURI: tc.logo}

			client := oidc.NewClient(config, &schema.IdentityProvidersOpenIDConnect{}, nil)

			registered, ok := client.(*oidc.RegisteredClient)
			require.True(t, ok)

			assert.Equal(t, tc.want, registered.GetLogoURI())
			assert.Equal(t, tc.want, registered.LogoURI)
		})
	}
}

func TestRegisteredClient_GetConsentResponseBody_LogoURI(t *testing.T) {
	logoHTTPS := mustParseURLLocal(t, "https://example.com/logo.png")

	testCases := []struct {
		name string
		logo *url.URL
		want string
	}{
		{name: "ShouldOmitWhenNil", logo: nil, want: ""},
		{name: "ShouldStringifyHTTPSURL", logo: logoHTTPS, want: logoHTTPS.String()},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := &oidc.RegisteredClient{ID: "client-1", Name: "Client 1", LogoURI: tc.logo}

			body := client.GetConsentResponseBody(nil, nil, time.Time{}, time.Time{}, false)

			assert.Equal(t, tc.want, body.ClientLogoURI)
		})
	}
}

func TestRegisteredClient_FrontChannelLogout(t *testing.T) {
	client := oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{}, &schema.IdentityProvidersOpenIDConnect{}, nil)

	assert.Equal(t, "", client.GetFrontChannelLogoutURI())
	assert.False(t, client.GetFrontChannelLogoutSessionRequired())

	client = oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{
		FrontChannelLogoutURI:             "https://app.example.com/frontchannel-logout",
		FrontChannelLogoutSessionRequired: true,
	}, &schema.IdentityProvidersOpenIDConnect{}, nil)

	assert.Equal(t, "https://app.example.com/frontchannel-logout", client.GetFrontChannelLogoutURI())
	assert.True(t, client.GetFrontChannelLogoutSessionRequired())

	registered, ok := client.(*oidc.RegisteredClient)
	require.True(t, ok)

	assert.Equal(t, "https://app.example.com/frontchannel-logout", registered.FrontChannelLogoutURI)
	assert.True(t, registered.FrontChannelLogoutSessionRequired)
}

func mustParseURLLocal(t *testing.T, raw string) *url.URL {
	t.Helper()

	u, err := url.Parse(raw)
	require.NoError(t, err)

	return u
}

func TestRegisteredClientGetTokenExchangePermitted(t *testing.T) {
	accessTokenType := &rfc8693.DefaultTokenType{Name: oidc.TokenTypeAccessToken}
	idTokenType := &rfc8693.DefaultTokenType{Name: oidc.TokenTypeIDToken}

	testCases := []struct {
		name      string
		policies  []oidc.TokenExchangePolicy
		client    oauthelia2.Client
		tokenType oauthelia2.RFC8693TokenType
		expected  bool
	}{
		{
			"ShouldDenyNilClient",
			[]oidc.TokenExchangePolicy{{ClientID: "app-b"}},
			nil,
			accessTokenType,
			false,
		},
		{
			"ShouldDenyUnlistedClient",
			[]oidc.TokenExchangePolicy{{ClientID: "app-b"}},
			&oidc.RegisteredClient{ID: "app-z"},
			accessTokenType,
			false,
		},
		{
			"ShouldAllowListedClientWithNoTypeRestriction",
			[]oidc.TokenExchangePolicy{{ClientID: "app-b"}},
			&oidc.RegisteredClient{ID: "app-b"},
			accessTokenType,
			true,
		},
		{
			"ShouldAllowListedClientWithMatchingType",
			[]oidc.TokenExchangePolicy{{ClientID: "app-c", RequestedTokenTypes: []string{oidc.TokenTypeAccessToken}}},
			&oidc.RegisteredClient{ID: "app-c"},
			accessTokenType,
			true,
		},
		{
			"ShouldDenyListedClientWithNonMatchingType",
			[]oidc.TokenExchangePolicy{{ClientID: "app-c", RequestedTokenTypes: []string{oidc.TokenTypeAccessToken}}},
			&oidc.RegisteredClient{ID: "app-c"},
			idTokenType,
			false,
		},
		{
			"ShouldDenyNilTokenTypeWhenTypesRestricted",
			[]oidc.TokenExchangePolicy{{ClientID: "app-c", RequestedTokenTypes: []string{oidc.TokenTypeAccessToken}}},
			&oidc.RegisteredClient{ID: "app-c"},
			nil,
			false,
		},
		{
			"ShouldAllowMultipleEntriesForSameClientUnionAccessToken",
			[]oidc.TokenExchangePolicy{
				{ClientID: "app-b", RequestedTokenTypes: []string{oidc.TokenTypeAccessToken}},
				{ClientID: "app-b", RequestedTokenTypes: []string{oidc.TokenTypeIDToken}},
			},
			&oidc.RegisteredClient{ID: "app-b"},
			accessTokenType,
			true,
		},
		{
			"ShouldAllowMultipleEntriesForSameClientUnionIDToken",
			[]oidc.TokenExchangePolicy{
				{ClientID: "app-b", RequestedTokenTypes: []string{oidc.TokenTypeAccessToken}},
				{ClientID: "app-b", RequestedTokenTypes: []string{oidc.TokenTypeIDToken}},
			},
			&oidc.RegisteredClient{ID: "app-b"},
			idTokenType,
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := &oidc.RegisteredClient{SubjectTokenClientsSupported: tc.policies}

			assert.Equal(t, tc.expected, client.GetTokenExchangePermitted(tc.client, tc.tokenType))
		})
	}
}

// TestNewClientTokenExchange covers the config to client mapping seam for the Token Exchange options, including
// newTokenExchangePolicies which is only reachable via oidc.NewClient.
func TestNewClientTokenExchange(t *testing.T) {
	t.Run("ShouldMapEveryOption", func(t *testing.T) {
		config := schema.IdentityProvidersOpenIDConnectClient{
			ID:                             "api",
			GrantTypes:                     []string{oidc.GrantTypeTokenExchange},
			SubjectTokenTypesSupported:     []string{oidc.TokenTypeAccessToken, oidc.TokenTypeRefreshToken},
			SubjectTokenIssuersSupported:   []string{"https://issuer.example.com"},
			ActorTokenTypesSupported:       []string{oidc.TokenTypeIDToken},
			ActorTokenIssuersSupported:     []string{"https://actor.example.com"},
			ActorTokenWithoutMayActAllowed: true,
			RequestTokenTypesSupported:     []string{oidc.TokenTypeAccessToken},
			SubjectTokenClientsSupported: []schema.IdentityProvidersOpenIDConnectClientTokenExchangePolicy{
				{ClientID: "app-b"},
				{ClientID: "app-c", RequestedTokenTypes: []string{oidc.TokenTypeAccessToken, oidc.TokenTypeIDToken}},
			},
		}

		client, ok := oidc.NewClient(config, &schema.IdentityProvidersOpenIDConnect{}, nil).(*oidc.RegisteredClient)

		require.True(t, ok)

		assert.Equal(t, []string{oidc.TokenTypeAccessToken, oidc.TokenTypeRefreshToken}, client.SubjectTokenTypesSupported)
		assert.Equal(t, []string{"https://issuer.example.com"}, client.SubjectTokenIssuersSupported)
		assert.Equal(t, []string{oidc.TokenTypeIDToken}, client.ActorTokenTypesSupported)
		assert.Equal(t, []string{"https://actor.example.com"}, client.ActorTokenIssuersSupported)
		assert.True(t, client.ActorTokenWithoutMayActAllowed)
		assert.Equal(t, []string{oidc.TokenTypeAccessToken}, client.RequestTokenTypesSupported)

		assert.Equal(t, []oidc.TokenExchangePolicy{
			{ClientID: "app-b"},
			{ClientID: "app-c", RequestedTokenTypes: []string{oidc.TokenTypeAccessToken, oidc.TokenTypeIDToken}},
		}, client.SubjectTokenClientsSupported)

		// The mapped values must be visible through the rfc8693.Client interface the provider consumes.
		assert.Equal(t, []string{oidc.TokenTypeAccessToken, oidc.TokenTypeRefreshToken}, client.GetSupportedSubjectTokenTypes())
		assert.Equal(t, []string{"https://issuer.example.com"}, client.GetSupportedSubjectTokenIssuers())
		assert.Equal(t, []string{oidc.TokenTypeIDToken}, client.GetSupportedActorTokenTypes())
		assert.Equal(t, []string{"https://actor.example.com"}, client.GetSupportedActorTokenIssuers())
		assert.Equal(t, []string{oidc.TokenTypeAccessToken}, client.GetSupportedRequestTokenTypes())
		assert.True(t, client.GetAllowActorTokenWithoutMayAct())

		assert.True(t, client.GetTokenExchangePermitted(&oidc.RegisteredClient{ID: "app-b"}, &rfc8693.DefaultTokenType{Name: oidc.TokenTypeRefreshToken}))
		assert.True(t, client.GetTokenExchangePermitted(&oidc.RegisteredClient{ID: "app-c"}, &rfc8693.DefaultTokenType{Name: oidc.TokenTypeIDToken}))
		assert.False(t, client.GetTokenExchangePermitted(&oidc.RegisteredClient{ID: "app-c"}, &rfc8693.DefaultTokenType{Name: oidc.TokenTypeRefreshToken}))
		assert.False(t, client.GetTokenExchangePermitted(&oidc.RegisteredClient{ID: "app-z"}, &rfc8693.DefaultTokenType{Name: oidc.TokenTypeAccessToken}))
	})

	t.Run("ShouldNotMapUnconfiguredOptions", func(t *testing.T) {
		client, ok := oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{ID: "api"}, &schema.IdentityProvidersOpenIDConnect{}, nil).(*oidc.RegisteredClient)

		require.True(t, ok)

		assert.Nil(t, client.SubjectTokenTypesSupported)
		assert.Nil(t, client.SubjectTokenIssuersSupported)
		assert.Nil(t, client.ActorTokenTypesSupported)
		assert.Nil(t, client.ActorTokenIssuersSupported)
		assert.False(t, client.ActorTokenWithoutMayActAllowed)
		assert.Nil(t, client.RequestTokenTypesSupported)
		assert.Nil(t, client.SubjectTokenClientsSupported)
	})
}

func TestRegisteredClientGetActorTokenExchangePermitted(t *testing.T) {
	accessTokenType := &rfc8693.DefaultTokenType{Name: oidc.TokenTypeAccessToken}
	idTokenType := &rfc8693.DefaultTokenType{Name: oidc.TokenTypeIDToken}

	testCases := []struct {
		name      string
		actor     []oidc.TokenExchangePolicy
		subject   []oidc.TokenExchangePolicy
		client    oauthelia2.Client
		tokenType oauthelia2.RFC8693TokenType
		expected  bool
	}{
		{"ShouldDenyNilClient", []oidc.TokenExchangePolicy{{ClientID: "app-b"}}, nil, nil, accessTokenType, false},
		{"ShouldDenyUnlistedClient", []oidc.TokenExchangePolicy{{ClientID: "app-b"}}, nil, &oidc.RegisteredClient{ID: "app-z"}, accessTokenType, false},
		{"ShouldAllowListedClientWithNoTypeRestriction", []oidc.TokenExchangePolicy{{ClientID: "app-b"}}, nil, &oidc.RegisteredClient{ID: "app-b"}, accessTokenType, true},
		{"ShouldAllowListedClientWithMatchingType", []oidc.TokenExchangePolicy{{ClientID: "app-c", RequestedTokenTypes: []string{oidc.TokenTypeAccessToken}}}, nil, &oidc.RegisteredClient{ID: "app-c"}, accessTokenType, true},
		{"ShouldDenyListedClientWithNonMatchingType", []oidc.TokenExchangePolicy{{ClientID: "app-c", RequestedTokenTypes: []string{oidc.TokenTypeAccessToken}}}, nil, &oidc.RegisteredClient{ID: "app-c"}, idTokenType, false},
		{"ShouldDenyRestrictedClientWithNilType", []oidc.TokenExchangePolicy{{ClientID: "app-c", RequestedTokenTypes: []string{oidc.TokenTypeAccessToken}}}, nil, &oidc.RegisteredClient{ID: "app-c"}, nil, false},
		{"ShouldComposeDuplicateEntries", []oidc.TokenExchangePolicy{{ClientID: "app-d", RequestedTokenTypes: []string{oidc.TokenTypeAccessToken}}, {ClientID: "app-d", RequestedTokenTypes: []string{oidc.TokenTypeIDToken}}}, nil, &oidc.RegisteredClient{ID: "app-d"}, idTokenType, true},
		{"ShouldDenyClientListedOnlyAsSubjectClient", nil, []oidc.TokenExchangePolicy{{ClientID: "app-b"}}, &oidc.RegisteredClient{ID: "app-b"}, accessTokenType, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := &oidc.RegisteredClient{ActorTokenClientsSupported: tc.actor, SubjectTokenClientsSupported: tc.subject}

			assert.Equal(t, tc.expected, client.GetActorTokenExchangePermitted(tc.client, tc.tokenType))
		})
	}
}

func TestRegisteredClientTokenExchangeOptions(t *testing.T) {
	t.Run("ShouldReportUnset", func(t *testing.T) {
		client, ok := oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{ID: "api"}, &schema.IdentityProvidersOpenIDConnect{}, nil).(*oidc.RegisteredClient)

		require.True(t, ok)

		assert.Nil(t, client.ActorTokenClientsSupported)
		assert.False(t, client.GetAllowTokenExchangeRefreshToken())
		assert.False(t, client.GetAllowOwnAccessTokenExchange())
		assert.True(t, client.GetRestrictOwnAccessTokenExchangeTargets())
		assert.False(t, client.GetImpersonationAllowed())
		assert.Nil(t, client.GetTokenExchangeMayAct())

		var zero oidc.RegisteredClient

		assert.True(t, zero.GetRestrictOwnAccessTokenExchangeTargets())
	})

	t.Run("ShouldReportSet", func(t *testing.T) {
		restricted := false

		client, ok := oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{
			ID: "api",
			ActorTokenClientsSupported: []schema.IdentityProvidersOpenIDConnectClientTokenExchangePolicy{
				{ClientID: "agent", RequestedTokenTypes: []string{oidc.TokenTypeAccessToken}},
			},
			TokenExchangeRefreshTokenAllowed:        true,
			OwnAccessTokenExchangeAllowed:           true,
			OwnAccessTokenExchangeTargetsRestricted: &restricted,
			OwnRefreshTokenExchangeAllowed:          true,
			OwnIDTokenExchangeAllowed:               true,
			ImpersonationAllowed:                    true,
			TokenExchangeMayAct:                     &schema.IdentityProvidersOpenIDConnectClientMayAct{ClientID: "agent"},
		}, &schema.IdentityProvidersOpenIDConnect{}, nil).(*oidc.RegisteredClient)

		require.True(t, ok)

		assert.Equal(t, []oidc.TokenExchangePolicy{{ClientID: "agent", RequestedTokenTypes: []string{oidc.TokenTypeAccessToken}}}, client.ActorTokenClientsSupported)
		assert.True(t, client.GetAllowTokenExchangeRefreshToken())
		assert.True(t, client.GetAllowOwnAccessTokenExchange())
		assert.False(t, client.GetRestrictOwnAccessTokenExchangeTargets())
		assert.True(t, client.GetAllowOwnRefreshTokenExchange())
		assert.True(t, client.GetAllowOwnIDTokenExchange())
		assert.True(t, client.GetImpersonationAllowed())
		assert.Equal(t, map[string]any{"client_id": "agent"}, client.GetTokenExchangeMayAct())
	})

	t.Run("ShouldRestrictWhenExplicitlyTrue", func(t *testing.T) {
		restricted := true

		client, ok := oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{ID: "api", OwnAccessTokenExchangeTargetsRestricted: &restricted}, &schema.IdentityProvidersOpenIDConnect{}, nil).(*oidc.RegisteredClient)

		require.True(t, ok)

		assert.True(t, client.GetRestrictOwnAccessTokenExchangeTargets())
	})

	t.Run("ShouldMapMayActMembers", func(t *testing.T) {
		client, ok := oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{
			ID:                  "api",
			TokenExchangeMayAct: &schema.IdentityProvidersOpenIDConnectClientMayAct{Subject: "john"},
		}, &schema.IdentityProvidersOpenIDConnect{}, nil).(*oidc.RegisteredClient)

		require.True(t, ok)

		assert.Equal(t, map[string]any{"sub": "john"}, client.GetTokenExchangeMayAct())

		client, ok = oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{
			ID:                  "api",
			TokenExchangeMayAct: &schema.IdentityProvidersOpenIDConnectClientMayAct{ClientID: "agent", Subject: "john"},
		}, &schema.IdentityProvidersOpenIDConnect{}, nil).(*oidc.RegisteredClient)

		require.True(t, ok)

		assert.Equal(t, map[string]any{"client_id": "agent", "sub": "john"}, client.GetTokenExchangeMayAct())
	})

	t.Run("ShouldImplementInterfaces", func(t *testing.T) {
		var client oidc.Client = &oidc.RegisteredClient{}

		assert.False(t, client.GetImpersonationAllowed())
		assert.Nil(t, client.GetTokenExchangeMayAct())
	})
}

func TestRegisteredClientGetEffectiveLifespanTokenExchange(t *testing.T) {
	grant := schema.IdentityProvidersOpenIDConnectLifespan{
		IdentityProvidersOpenIDConnectLifespanToken: schema.IdentityProvidersOpenIDConnectLifespanToken{AccessToken: time.Hour},
		Grants: schema.IdentityProvidersOpenIDConnectLifespanGrants{
			TokenExchange: schema.IdentityProvidersOpenIDConnectLifespanToken{AccessToken: time.Minute * 5},
		},
	}

	client := &oidc.RegisteredClient{Lifespans: grant}

	assert.Equal(t, time.Minute*5, client.GetEffectiveLifespan(oauthelia2.GrantTypeTokenExchange, oauthelia2.AccessToken, time.Second))

	client.Lifespans.Grants.TokenExchange.AccessToken = 0

	assert.Equal(t, time.Hour, client.GetEffectiveLifespan(oauthelia2.GrantTypeTokenExchange, oauthelia2.AccessToken, time.Second))

	client.Lifespans.AccessToken = 0

	assert.Equal(t, time.Second, client.GetEffectiveLifespan(oauthelia2.GrantTypeTokenExchange, oauthelia2.AccessToken, time.Second))
}

func TestNewClientTokenExchangeTxnTokenReplacement(t *testing.T) {
	client, ok := oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{ID: "api"}, &schema.IdentityProvidersOpenIDConnect{}, nil).(*oidc.RegisteredClient)

	require.True(t, ok)
	assert.False(t, client.GetAllowTxnTokenReplacement())

	client, ok = oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{ID: "api", TokenExchangeTxnTokenReplacement: true}, &schema.IdentityProvidersOpenIDConnect{}, nil).(*oidc.RegisteredClient)

	require.True(t, ok)
	assert.True(t, client.GetAllowTxnTokenReplacement())
}

func TestNewClient_SecurityProfile(t *testing.T) {
	testCases := []struct {
		Name          string
		Provider      string
		Client        string
		ExpectedFAPI1 oauthelia2.FAPI1SecurityProfile
		ExpectedFAPI2 bool
	}{
		{"ShouldDefaultToNone", "", "", oauthelia2.FAPI1SecurityProfileNone, false},
		{"ShouldInheritProviderFAPI2", "fapi2", "", oauthelia2.FAPI1SecurityProfileNone, true},
		{"ShouldInheritProviderFAPI1Advanced", "fapi1_advanced", "", oauthelia2.FAPI1SecurityProfileAdvanced, false},
		{"ShouldOverrideProvider", "fapi2", "fapi1_baseline", oauthelia2.FAPI1SecurityProfileBaseline, false},
		{"ShouldOptOutWithNone", "fapi2", "none", oauthelia2.FAPI1SecurityProfileNone, false},
		{"ShouldUseClientWithoutProvider", "", "fapi1_advanced", oauthelia2.FAPI1SecurityProfileAdvanced, false},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			client := oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{SecurityProfile: tc.Client}, &schema.IdentityProvidersOpenIDConnect{SecurityProfile: tc.Provider}, nil)

			registered, ok := client.(*oidc.RegisteredClient)
			require.True(t, ok)

			assert.Equal(t, tc.ExpectedFAPI1, registered.GetFAPI1SecurityProfile())
			assert.Equal(t, tc.ExpectedFAPI2, registered.GetFAPI2SecurityProfile())
		})
	}
}
