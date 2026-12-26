// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package embed

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/cache"
	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestShouldPanicNilCtx(t *testing.T) {
	assert.Panics(t, func() {
		_ = ProvidersStartupCheck(nil, false)
	})

	ctx := &ctxEmbed{}

	assert.Panics(t, func() {
		_ = ProvidersStartupCheck(ctx, false)
	})
}

func TestProvidersStartupCheckShouldRetainFinalizedProviders(t *testing.T) {
	ctx, storage := newStartupCheckContext(t, nil)

	for i, name := range []string{session.HMACKeyNameSession, session.HMACKeyNameSessionAuthz, session.HMACKeyNameSessionCSRF} {
		storage.EXPECT().LoadHMACKey(gomock.Any(), name, sha256.BlockSize).Return(bytes.Repeat([]byte{byte(i + 1)}, sha256.BlockSize), nil)
	}

	require.Nil(t, ctx.GetProviders().Session)

	require.NoError(t, ProvidersStartupCheck(ctx, false))

	providers := ctx.GetProviders()

	assert.NotNil(t, providers.Session)
	assert.NotNil(t, providers.SessionRepository)
}

func TestProvidersStartupCheckShouldErrorWhenStartupChecksFail(t *testing.T) {
	ctx, _ := newStartupCheckContext(t, errors.New("storage startup check failed"))

	assert.EqualError(t, ProvidersStartupCheck(ctx, false), "errors occurred performing checks on the 'storage' providers")
	assert.Nil(t, ctx.GetProviders().Session)
}

func TestProvidersStartupCheckShouldErrorWhenFinalizeFails(t *testing.T) {
	ctx, storage := newStartupCheckContext(t, nil)

	storage.EXPECT().LoadHMACKey(gomock.Any(), session.HMACKeyNameSession, sha256.BlockSize).Return(nil, errors.New("hmac key failed"))

	assert.Error(t, ProvidersStartupCheck(ctx, false))
	assert.Nil(t, ctx.GetProviders().Session)
}

func TestProvidersStartupCheckShouldErrorWhenContextCannotRetainProviders(t *testing.T) {
	ctx, _ := newStartupCheckContext(t, nil)

	assert.EqualError(t, ProvidersStartupCheck(struct{ Context }{ctx}, false), "the context does not support retaining the finalized providers as it does not implement SetProviders")
}

func TestServiceRunAllShouldErrorWhenContextIsInvalid(t *testing.T) {
	assert.EqualError(t, ServiceRunAll(nil), "no context provided")
	assert.EqualError(t, ServiceRunAll(&ctxEmbed{}), "no configuration provided")
	assert.EqualError(t, ServiceRunAll(&ctxEmbed{Configuration: &Configuration{}}), "no logger provided")
}

func newStartupCheckContext(t *testing.T, storageStartupErr error) (ctx *ctxEmbed, storage *mocks.MockStorage) {
	t.Helper()

	ctrl := gomock.NewController(t)

	t.Cleanup(ctrl.Finish)

	storage = mocks.NewMockStorage(ctrl)
	storage.EXPECT().StartupCheck().Return(storageStartupErr)

	users := mocks.NewMockUserProvider(ctrl)
	users.EXPECT().StartupCheck().Return(nil)

	config := &Configuration{}

	config.Server.DisableHealthcheck = true
	config.Notifier.DisableStartupCheck = true
	config.NTP.DisableStartupCheck = true

	return &ctxEmbed{
		Configuration: config,
		Logger:        logrus.NewEntry(logrus.StandardLogger()),
		Providers: Providers{
			StorageProvider:       storage,
			Cache:                 cache.NewMemory(),
			UserProvider:          users,
			UserAttributeResolver: expression.NewUserAttributes(config.ToInternal()),
			Clock:                 clock.New(),
			Random:                random.New(),
		},
		Context: t.Context(),
	}, storage
}
