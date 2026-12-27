// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

//go:build go1.27

package oidc_test

import (
	"context"
	"crypto/mldsa"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"authelia.com/provider/jose"
	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/handler/openid"
	"authelia.com/provider/oauth2/token/jwt"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc"
)

func TestJWTStrategyMLDSAAccessToken(t *testing.T) {
	testCases := []struct {
		name   string
		params mldsa.Parameters
		alg    string
	}{
		{"ShouldHandleMLDSA44", mldsa.MLDSA44(), oidc.SigningAlgMLDSA44},
		{"ShouldHandleMLDSA65", mldsa.MLDSA65(), oidc.SigningAlgMLDSA65},
		{"ShouldHandleMLDSA87", mldsa.MLDSA87(), oidc.SigningAlgMLDSA87},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			key, err := mldsa.GenerateKey(tc.params)

			require.NoError(t, err)

			options := &schema.IdentityProvidersOpenIDConnect{ //nolint:gosec // This is a test credential.
				HMACSecret: "authelia-test-key-not-a-secret-authelia-test-key-not-a-secret",
				Discovery:  schema.IdentityProvidersOpenIDConnectDiscovery{JWTResponseAccessTokens: true},
			}

			config := oidc.NewConfig(options, oidc.NewIssuer([]schema.JWK{{KeyID: "example", Use: oidc.KeyUseSignature, Algorithm: tc.alg, Key: key}}), nil)
			config.Issuer = "https://auth.example.com"

			client := oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{
				ID:                             "example",
				Public:                         true,
				AccessTokenSignedResponseAlg:   tc.alg,
				AccessTokenSignedResponseKeyID: "example",
			}, options, nil)

			session := oidc.NewSession()
			session.Subject = "john"
			session.SetExpiresAt(oauthelia2.AccessToken, time.Now().Add(time.Hour))

			request := oauthelia2.NewAccessRequest(session)
			request.Client = client
			request.GrantAudience("https://app.example.com")

			ctx := context.Background()

			token, signature, err := config.Strategy.Core.GenerateAccessToken(ctx, request)

			require.NoError(t, err)
			require.Len(t, strings.Split(token, "."), 3)

			assert.Equal(t, signature, config.Strategy.Core.AccessTokenSignature(ctx, token))
			assert.NoError(t, config.Strategy.Core.ValidateAccessToken(ctx, request, token))

			tampered := strings.TrimSuffix(token, signature) + strings.Repeat("A", len(signature))

			assert.Error(t, config.Strategy.Core.ValidateAccessToken(ctx, request, tampered))

			_, err = config.Strategy.JWT.Decode(ctx, token, jwt.WithSigAlgorithm(jose.RS256))

			assert.ErrorContains(t, err, "unexpected signature algorithm")
		})
	}
}

func TestJWTStrategyMLDSAIDTokenHint(t *testing.T) {
	testCases := []struct {
		name   string
		params mldsa.Parameters
		alg    string
	}{
		{"ShouldHandleMLDSA44", mldsa.MLDSA44(), oidc.SigningAlgMLDSA44},
		{"ShouldHandleMLDSA65", mldsa.MLDSA65(), oidc.SigningAlgMLDSA65},
		{"ShouldHandleMLDSA87", mldsa.MLDSA87(), oidc.SigningAlgMLDSA87},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			key, err := mldsa.GenerateKey(tc.params)

			require.NoError(t, err)

			options := &schema.IdentityProvidersOpenIDConnect{ //nolint:gosec // This is a test credential.
				HMACSecret: "authelia-test-key-not-a-secret-authelia-test-key-not-a-secret",
			}

			config := oidc.NewConfig(options, oidc.NewIssuer([]schema.JWK{{KeyID: "example", Use: oidc.KeyUseSignature, Algorithm: tc.alg, Key: key}}), nil)
			config.Issuer = "https://auth.example.com"

			client := oidc.NewClient(schema.IdentityProvidersOpenIDConnectClient{
				ID:                         "example",
				Public:                     true,
				IDTokenSignedResponseAlg:   tc.alg,
				IDTokenSignedResponseKeyID: "example",
			}, options, nil)

			request := oauthelia2.NewAccessRequest(oidc.NewSession())
			request.Client = client

			ctx := context.Background()

			token, signature, err := config.Strategy.JWT.Encode(ctx, jwt.MapClaims{
				oidc.ClaimIssuer:         "https://auth.example.com",
				oidc.ClaimSubject:        "john",
				oidc.ClaimAudience:       []string{"example"},
				oidc.ClaimIssuedAt:       time.Now().Unix(),
				oidc.ClaimExpirationTime: time.Now().Add(time.Hour).Unix(),
			}, jwt.WithIDTokenClient(client))

			require.NoError(t, err)

			strategy := &openid.DefaultIDTokenValidationStrategy{Strategy: config.Strategy.JWT}

			claims, err := strategy.ValidateIDToken(ctx, request, token, oauthelia2.WithIDTokenHint())

			require.NoError(t, err)
			assert.Equal(t, "john", claims[oidc.ClaimSubject])

			tampered := strings.TrimSuffix(token, signature) + strings.Repeat("A", len(signature))

			_, err = strategy.ValidateIDToken(ctx, request, tampered, oauthelia2.WithIDTokenHint())

			assert.Error(t, err)
		})
	}
}
