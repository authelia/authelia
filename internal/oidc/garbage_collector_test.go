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

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/storage"
)

func TestOpenIDConnectProviderGarbageCollectionFrequency(t *testing.T) {
	testCases := []struct {
		name     string
		enabled  bool
		expected time.Duration
	}{
		{
			"ShouldReturnFrequencyWhenDisabled",
			false,
			time.Minute * 30,
		},
		{
			"ShouldReturnFrequencyWhenEnabled",
			true,
			time.Minute * 30,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := newTestGarbageCollectorProvider(t, tc.enabled, nil)

			assert.Equal(t, tc.expected, provider.GarbageCollectionFrequency(context.TODO()))
		})
	}
}

func TestOpenIDConnectProviderGarbageCollectionFrequencyShouldReturnZeroWhenNotConfigured(t *testing.T) {
	provider, _ := oidc.NewOpenIDConnectProvider(nil, nil, nil)

	assert.Equal(t, time.Duration(0), provider.GarbageCollectionFrequency(context.TODO()))
}

func TestOpenIDConnectProviderGarbageCollection(t *testing.T) {
	testCases := []struct {
		name  string
		setup func(store *mocks.MockStorage)
		err   string
	}{
		{
			"ShouldCollectAllTables",
			func(store *mocks.MockStorage) {
				store.EXPECT().DeleteExpiredOAuth2DPoPProofs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2DPoPNonces(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2BlacklistedJTIs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2BlacklistedIssuerJTIs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2RequestReplays(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2ConsentSessions(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2DeviceCodeSessions(gomock.Any(), gomock.Cond(func(before time.Time) bool { return time.Since(before.Add(time.Minute*20)).Abs() < time.Minute })).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2PushedAuthorizationSessions(gomock.Any(), gomock.Cond(func(before time.Time) bool { return time.Since(before.Add(time.Minute*15)).Abs() < time.Minute })).Return(nil)
			},
			"",
		},
		{
			"ShouldReturnProofError",
			func(store *mocks.MockStorage) {
				store.EXPECT().DeleteExpiredOAuth2DPoPProofs(gomock.Any(), gomock.Any()).Return(errors.New("proof error"))
			},
			"proof error",
		},
		{
			"ShouldReturnNonceError",
			func(store *mocks.MockStorage) {
				store.EXPECT().DeleteExpiredOAuth2DPoPProofs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2DPoPNonces(gomock.Any(), gomock.Any()).Return(errors.New("nonce error"))
			},
			"nonce error",
		},
		{
			"ShouldReturnBlacklistedJTIError",
			func(store *mocks.MockStorage) {
				store.EXPECT().DeleteExpiredOAuth2DPoPProofs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2DPoPNonces(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2BlacklistedJTIs(gomock.Any(), gomock.Any()).Return(errors.New("jti error"))
			},
			"jti error",
		},
		{
			"ShouldReturnBlacklistedIssuerJTIError",
			func(store *mocks.MockStorage) {
				store.EXPECT().DeleteExpiredOAuth2DPoPProofs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2DPoPNonces(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2BlacklistedJTIs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2BlacklistedIssuerJTIs(gomock.Any(), gomock.Any()).Return(errors.New("issuer jti error"))
			},
			"issuer jti error",
		},
		{
			"ShouldReturnRequestReplayError",
			func(store *mocks.MockStorage) {
				store.EXPECT().DeleteExpiredOAuth2DPoPProofs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2DPoPNonces(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2BlacklistedJTIs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2BlacklistedIssuerJTIs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2RequestReplays(gomock.Any(), gomock.Any()).Return(errors.New("replay error"))
			},
			"replay error",
		},
		{
			"ShouldReturnConsentSessionError",
			func(store *mocks.MockStorage) {
				store.EXPECT().DeleteExpiredOAuth2DPoPProofs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2DPoPNonces(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2BlacklistedJTIs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2BlacklistedIssuerJTIs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2RequestReplays(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2ConsentSessions(gomock.Any(), gomock.Any()).Return(errors.New("consent error"))
			},
			"consent error",
		},
		{
			"ShouldReturnDeviceCodeSessionError",
			func(store *mocks.MockStorage) {
				store.EXPECT().DeleteExpiredOAuth2DPoPProofs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2DPoPNonces(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2BlacklistedJTIs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2BlacklistedIssuerJTIs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2RequestReplays(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2ConsentSessions(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2DeviceCodeSessions(gomock.Any(), gomock.Any()).Return(errors.New("device error"))
			},
			"device error",
		},
		{
			"ShouldReturnPushedAuthorizationSessionError",
			func(store *mocks.MockStorage) {
				store.EXPECT().DeleteExpiredOAuth2DPoPProofs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2DPoPNonces(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2BlacklistedJTIs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2BlacklistedIssuerJTIs(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2RequestReplays(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2ConsentSessions(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2DeviceCodeSessions(gomock.Any(), gomock.Any()).Return(nil)
				store.EXPECT().DeleteExpiredOAuth2PushedAuthorizationSessions(gomock.Any(), gomock.Any()).Return(errors.New("par error"))
			},
			"par error",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			defer ctrl.Finish()

			store := mocks.NewMockStorage(ctrl)

			if tc.setup != nil {
				tc.setup(store)
			}

			provider := newTestGarbageCollectorProvider(t, true, store)

			err := provider.GarbageCollection(context.TODO())

			if tc.err == "" {
				assert.NoError(t, err)

				return
			}

			assert.EqualError(t, err, tc.err)
		})
	}
}

func TestOpenIDConnectProviderGarbageCollectionShouldNotCollectWhenNotConfigured(t *testing.T) {
	provider, _ := oidc.NewOpenIDConnectProvider(nil, nil, nil)

	assert.NoError(t, provider.GarbageCollection(context.TODO()))
}

func newTestGarbageCollectorProvider(t *testing.T, enabled bool, store storage.Provider) (provider *oidc.OpenIDConnectProvider) {
	t.Helper()

	var err error

	provider, err = oidc.NewOpenIDConnectProvider(&schema.Configuration{
		IdentityProviders: schema.IdentityProviders{
			OIDC: &schema.IdentityProvidersOpenIDConnect{
				HMACSecret:       badhmac,
				IssuerPrivateKey: x509PrivateKeyRSA2048,
				DPoP:             schema.IdentityProvidersOpenIDConnectDPoP{Enabled: enabled},
			},
		},
	}, store, nil)

	require.NoError(t, err)
	assert.NotNil(t, provider)

	return provider
}
