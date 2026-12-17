// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
)

func TestUserDetailsUpdatedAt(t *testing.T) {
	now := time.Unix(1797071624, 987654321).UTC()
	stored := time.Unix(1700000000, 0).UTC()

	detailer := &testDetailer{username: "john", groups: []string{"admin", "dev"}, name: "John Smith", emails: []string{"john@example.com"}}

	digest, err := oidc.UserDetailsDigest(detailer)
	require.NoError(t, err)

	testCases := []struct {
		name     string
		setup    func(s *mocks.MockStorage)
		expected time.Time
		err      string
	}{
		{
			"ShouldReturnStoredTimeWhenDigestMatches",
			func(s *mocks.MockStorage) {
				s.EXPECT().LoadUserDetailsDigest(gomock.Any(), "john").Return(&model.UserDetailsDigest{Digest: digest, UpdatedAt: stored}, nil)
			},
			stored,
			"",
		},
		{
			"ShouldSaveAndReturnNowWhenNoDigestStored",
			func(s *mocks.MockStorage) {
				gomock.InOrder(
					s.EXPECT().LoadUserDetailsDigest(gomock.Any(), "john").Return(nil, nil),
					s.EXPECT().SaveUserDetailsDigest(gomock.Any(), "john", model.UserDetailsDigest{Digest: digest, UpdatedAt: time.Unix(1797071624, 0).UTC()}).Return(nil),
				)
			},
			time.Unix(1797071624, 0).UTC(),
			"",
		},
		{
			"ShouldSaveAndReturnNowWhenDigestChanged",
			func(s *mocks.MockStorage) {
				gomock.InOrder(
					s.EXPECT().LoadUserDetailsDigest(gomock.Any(), "john").Return(&model.UserDetailsDigest{Digest: "abc", UpdatedAt: stored}, nil),
					s.EXPECT().SaveUserDetailsDigest(gomock.Any(), "john", model.UserDetailsDigest{Digest: digest, UpdatedAt: time.Unix(1797071624, 0).UTC()}).Return(nil),
				)
			},
			time.Unix(1797071624, 0).UTC(),
			"",
		},
		{
			"ShouldErrWhenLoadFails",
			func(s *mocks.MockStorage) {
				s.EXPECT().LoadUserDetailsDigest(gomock.Any(), "john").Return(nil, errors.New("bad conn"))
			},
			time.Time{},
			"bad conn",
		},
		{
			"ShouldErrWhenSaveFails",
			func(s *mocks.MockStorage) {
				gomock.InOrder(
					s.EXPECT().LoadUserDetailsDigest(gomock.Any(), "john").Return(nil, nil),
					s.EXPECT().SaveUserDetailsDigest(gomock.Any(), "john", gomock.Any()).Return(errors.New("bad conn")),
				)
			},
			time.Time{},
			"bad conn",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			s := mocks.NewMockStorage(ctrl)

			if tc.setup != nil {
				tc.setup(s)
			}

			ctx := &TestContext{Context: context.Background(), Clock: clock.NewFixed(now), Storage: s}

			actual, err := oidc.UserDetailsUpdatedAt(ctx, detailer)

			if tc.err == "" {
				assert.NoError(t, err)
				assert.Equal(t, tc.expected, actual)
			} else {
				assert.EqualError(t, err, tc.err)
				assert.True(t, actual.IsZero())
			}
		})
	}
}

func TestHydrateClaimsUserUpdatedAt(t *testing.T) {
	updated := time.Unix(1700000000, 0).UTC()

	testCases := []struct {
		name     string
		policy   string
		scopes   oauthelia2.Arguments
		err      error
		expected map[string]any
		calls    int
		failure  string
	}{
		{"ShouldNotDetermineWhenClaimNotAllowed", "", oauthelia2.Arguments{oidc.ScopeOpenID, oidc.ScopeProfile}, errors.New("bad conn"), map[string]any{oidc.ClaimAudience: []string{"a-client"}}, 0, ""},
		{"ShouldNotDetermineWhenScopeNotGranted", "updated", oauthelia2.Arguments{oidc.ScopeOpenID, oidc.ScopeEmail}, errors.New("bad conn"), map[string]any{oidc.ClaimAudience: []string{"a-client"}}, 0, ""},
		{"ShouldDetermineWhenClaimAllowed", "updated", oauthelia2.Arguments{oidc.ScopeOpenID, oidc.ScopeProfile}, nil, map[string]any{oidc.ClaimAudience: []string{"a-client"}, oidc.ClaimUpdatedAt: int64(1700000000)}, 1, ""},
		{"ShouldErrWhenClaimAllowed", "updated", oauthelia2.Arguments{oidc.ScopeOpenID, oidc.ScopeProfile}, errors.New("bad conn"), map[string]any{oidc.ClaimAudience: []string{"a-client"}}, 1, "bad conn"},
		{"ShouldDetermineOnceForExpressions", "expressions", oauthelia2.Arguments{"expressions"}, nil, map[string]any{oidc.ClaimAudience: []string{"a-client"}, "one": int64(1700000000), "two": int64(1700000000)}, 1, ""},
	}

	config := &schema.Configuration{
		AuthenticationBackend: schema.AuthenticationBackend{File: &schema.AuthenticationBackendFile{}},
		Definitions: schema.Definitions{
			UserAttributes: map[string]schema.UserAttribute{
				"one": {Expression: "updated_at"},
				"two": {Expression: "updated_at"},
			},
		},
		IdentityProviders: schema.IdentityProviders{
			OIDC: &schema.IdentityProvidersOpenIDConnect{
				ClaimsPolicies: map[string]schema.IdentityProvidersOpenIDConnectClaimsPolicy{
					"updated": {IDToken: []string{oidc.ClaimUpdatedAt}},
					"expressions": {
						IDToken:      []string{"one", "two"},
						CustomClaims: map[string]schema.IdentityProvidersOpenIDConnectCustomClaim{"one": {Attribute: "one"}, "two": {Attribute: "two"}},
					},
				},
				Scopes: map[string]schema.IdentityProvidersOpenIDConnectScope{"expressions": {Claims: []string{"one", "two"}}},
			},
		},
	}

	resolver := expression.NewUserAttributes(config)
	require.NoError(t, resolver.StartupCheck())

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := &oidc.RegisteredClient{ID: "a-client", Scopes: tc.scopes}
			strategy := oidc.NewCustomClaimsStrategyFromClient(schema.IdentityProvidersOpenIDConnectClient{ClaimsPolicy: tc.policy, Scopes: tc.scopes}, config.IdentityProviders.OIDC.Scopes, config.IdentityProviders.OIDC.ClaimsPolicies)
			detailer := &testDetailer{username: "john"}
			ctx := &TestContext{Context: context.Background(), Resolver: resolver}
			extra := map[string]any{}
			calls := 0

			err := strategy.HydrateIDTokenClaims(ctx, oauthelia2.ExactScopeStrategy, client, tc.scopes, nil, nil, detailer, updated, func() (time.Time, error) {
				calls++

				return updated, tc.err
			}, nil, extra, false)

			if tc.failure == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.failure)
			}

			assert.Equal(t, tc.expected, extra)
			assert.Equal(t, tc.calls, calls)
		})
	}
}

func TestUserDetailsDigest(t *testing.T) {
	base := &testDetailer{username: "john", groups: []string{"admin", "dev"}, name: "John Smith", emails: []string{"john@example.com"}, extra: map[string]any{"a": 1, "b": "x"}}

	expected, err := oidc.UserDetailsDigest(base)
	require.NoError(t, err)
	require.Len(t, expected, 64)

	testCases := []struct {
		name     string
		detailer *testDetailer
		same     bool
	}{
		{"ShouldMatchWhenIdentical", &testDetailer{username: "john", groups: []string{"admin", "dev"}, name: "John Smith", emails: []string{"john@example.com"}, extra: map[string]any{"b": "x", "a": 1}}, true},
		{"ShouldMatchWhenGroupsReordered", &testDetailer{username: "john", groups: []string{"dev", "admin"}, name: "John Smith", emails: []string{"john@example.com"}, extra: map[string]any{"a": 1, "b": "x"}}, true},
		{"ShouldDifferWhenNameChanged", &testDetailer{username: "john", groups: []string{"admin", "dev"}, name: "John Smyth", emails: []string{"john@example.com"}, extra: map[string]any{"a": 1, "b": "x"}}, false},
		{"ShouldDifferWhenEmailsReordered", &testDetailer{username: "john", groups: []string{"admin", "dev"}, name: "John Smith", emails: []string{"john@example.com", "j@example.com"}, extra: map[string]any{"a": 1, "b": "x"}}, false},
		{"ShouldDifferWhenExtraChanged", &testDetailer{username: "john", groups: []string{"admin", "dev"}, name: "John Smith", emails: []string{"john@example.com"}, extra: map[string]any{"a": 2, "b": "x"}}, false},
		{"ShouldDifferWhenGroupRemoved", &testDetailer{username: "john", groups: []string{"admin"}, name: "John Smith", emails: []string{"john@example.com"}, extra: map[string]any{"a": 1, "b": "x"}}, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := oidc.UserDetailsDigest(tc.detailer)

			require.NoError(t, err)

			if tc.same {
				assert.Equal(t, expected, actual)
			} else {
				assert.NotEqual(t, expected, actual)
			}
		})
	}
}

func TestUserDetailsDigestShouldErrWhenExtraCannotBeEncoded(t *testing.T) {
	digest, err := oidc.UserDetailsDigest(&testDetailer{username: "john", extra: map[string]any{"a": make(chan int)}})

	assert.EqualError(t, err, "error calculating the digest of the details of user 'john': json: unsupported type: chan int")
	assert.Empty(t, digest)
}
