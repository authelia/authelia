// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"context"
	"slices"

	"authelia.com/provider/oauth2/token/jwt"
)

// NewJWTStrategy returns a new *JWTStrategy given the provided configuration and issuer.
func NewJWTStrategy(config jwt.StrategyConfig, issuer jwt.Issuer) (strategy *JWTStrategy) {
	return &JWTStrategy{
		DefaultStrategy: &jwt.DefaultStrategy{
			Config: config,
			Issuer: issuer,
		},
		algs: jwt.WithSigAlgorithm(slices.Concat(jwt.SignatureAlgorithms, jwt.ToSignatureAlgorithms(SigningAlgsMLDSA))...),
	}
}

// JWTStrategy is a jwt.Strategy which by default also accepts the SigningAlgsMLDSA algorithms when verifying a JWT.
// The default algorithms of the jwt.DefaultStrategy exclude them, which leaves it unable to verify the tokens it signs
// with an ML-DSA key. A caller which specifies the permitted algorithms is unaffected.
type JWTStrategy struct {
	*jwt.DefaultStrategy

	algs jwt.StrategyOpt
}

// Decode implements jwt.Strategy.
func (s *JWTStrategy) Decode(ctx context.Context, tokenString string, opts ...jwt.StrategyOpt) (token *jwt.Token, err error) {
	return s.DefaultStrategy.Decode(ctx, tokenString, slices.Concat([]jwt.StrategyOpt{s.algs}, opts)...)
}
