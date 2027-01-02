// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"context"

	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/handler/openid"
	fjwt "authelia.com/provider/oauth2/token/jwt"
)

// IDTokenSubjectValidationStrategy wraps an openid.TokenValidationStrategy and additionally requires the 'azp' claim, so
// that only genuine ID Tokens are accepted as RFC 8693 subject tokens. Authelia issues it in every ID Token, and doesn't
// issue it alongside the 'exp' claim, which the wrapped strategy requires, in the other JWTs it signs with the same keys
// such as signed UserInfo responses. The 'auth_time' claim isn't required as it's absent when the time is unknown.
type IDTokenSubjectValidationStrategy struct {
	openid.TokenValidationStrategy
}

// ValidateIDToken implements openid.TokenValidationStrategy.
func (s *IDTokenSubjectValidationStrategy) ValidateIDToken(ctx context.Context, request oauthelia2.Requester, token string, opts ...oauthelia2.IDTokenValidationOpt) (claims fjwt.MapClaims, err error) {
	if claims, err = s.TokenValidationStrategy.ValidateIDToken(ctx, request, token, opts...); err != nil {
		return nil, err
	}

	if azp, _ := claims[ClaimAuthorizedParty].(string); azp == "" {
		return nil, oauthelia2.ErrInvalidRequest.WithHint("The token is not an ID Token issued by this authorization server.")
	}

	return claims, nil
}

var _ openid.TokenValidationStrategy = (*IDTokenSubjectValidationStrategy)(nil)
