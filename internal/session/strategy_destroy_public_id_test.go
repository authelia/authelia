// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestDefaultProviderDestroyByPublicID(t *testing.T) {
	repository := newTestRepository()

	provider := &DefaultProvider{strategies: map[string]Strategy{}, repository: repository}

	for _, domain := range []string{"example.org", testDomain} {
		provider.strategies[domain] = newTestStrategyWithRepository(t, repository, func(config *schema.SessionCookie) {
			config.Domain = domain
			config.AutheliaURL = nil
		})
	}

	strategy := provider.strategies[testDomain]

	require.NotEqual(t, strategy.GetIssuer(), provider.strategies["example.org"].GetIssuer())

	ended, retained := strategy.New(testUsername), strategy.New(testUsername)

	require.NoError(t, strategy.Save(newTestContext(), &ended))
	require.NoError(t, strategy.Save(newTestContext(), &retained))

	ctx := t.Context()

	assert.NoError(t, destroyByPublicIDError(provider.DestroyByPublicID(ctx, "unknown", ended.PublicID)))
	assert.EqualError(t, destroyByPublicIDError(provider.DestroyByPublicID(ctx, strategy.GetIssuer(), "")), "error occurred deleting session from backend: the public identifier is empty")
	assert.NoError(t, destroyByPublicIDError(provider.DestroyByPublicID(ctx, provider.strategies["example.org"].GetIssuer(), ended.PublicID)))
	assert.Len(t, repository.data, 2)

	require.NoError(t, destroyByPublicIDError(provider.DestroyByPublicID(ctx, strategy.GetIssuer(), ended.PublicID)))
	require.NoError(t, destroyByPublicIDError(provider.DestroyByPublicID(ctx, strategy.GetIssuer(), ended.PublicID)))

	record, err := repository.GetByPublicID(ctx, strategy.GetIssuer(), ended.PublicID)
	require.NoError(t, err)
	assert.Nil(t, record)

	record, err = repository.GetByPublicID(ctx, strategy.GetIssuer(), retained.PublicID)
	require.NoError(t, err)
	assert.NotNil(t, record)
}

func TestDefaultProviderDestroyByPublicIDShouldEndTheSessionOfARemovedDomain(t *testing.T) {
	refused := errors.New("connection refused")

	testCases := []struct {
		name     string
		get      error
		delete   error
		empty    bool
		expected string
	}{
		{"ShouldDelete", nil, nil, false, ""},
		{"ShouldReturnLookupError", refused, nil, false, "error occurred retrieving the session from backend: connection refused"},
		{"ShouldReturnDeleteError", nil, refused, false, "error occurred deleting session from backend: connection refused"},
		{"ShouldRequireThePublicID", nil, nil, true, "error occurred deleting session from backend: the public identifier is empty"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			repository := &publicIDFailingRepository{testRepository: newTestRepository()}
			strategy := newTestStrategyWithRepository(t, repository, nil)

			userSession := strategy.New(testUsername)

			require.NoError(t, strategy.Save(newTestContext(), &userSession))

			repository.get, repository.delete = tc.get, tc.delete

			provider := &DefaultProvider{strategies: map[string]Strategy{}, repository: repository}

			pid := userSession.PublicID

			if tc.empty {
				pid = ""
			}

			username, err := provider.DestroyByPublicID(t.Context(), strategy.GetIssuer(), pid)

			assert.Empty(t, username)

			if tc.expected != "" {
				assert.EqualError(t, err, tc.expected)

				return
			}

			require.NoError(t, err)

			exists, err := strategy.Exists(newTestContext(), userSession.PublicID)
			require.NoError(t, err)
			assert.False(t, exists, "the session must not be usable when the domain is added back")
		})
	}
}

func TestDefaultStrategyDestroyByPublicIDShouldEndARegeneratedSession(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)
	ctx := newTestContext()

	userSession := strategy.New(testUsername)

	require.NoError(t, strategy.Save(ctx, &userSession))
	require.NoError(t, strategy.Regenerate(ctx))

	require.NoError(t, destroyByPublicIDError(strategy.DestroyByPublicID(t.Context(), userSession.PublicID)))
	assert.Empty(t, repository.data)
}

func TestDefaultStrategyDestroyByPublicIDShouldReturnErrors(t *testing.T) {
	refused := errors.New("connection refused")

	testCases := []struct {
		name     string
		get      error
		delete   error
		keep     bool
		expected string
	}{
		{"ShouldReturnLookupError", refused, nil, false, "error occurred retrieving the session from backend: connection refused"},
		{"ShouldReturnDeleteError", nil, refused, false, "error occurred deleting session from backend: connection refused"},
		{"ShouldNotRetryForever", nil, nil, true, "error occurred deleting session from backend: the session was still being moved"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			repository := &publicIDFailingRepository{testRepository: newTestRepository()}
			strategy := newTestStrategyWithRepository(t, repository, nil)

			userSession := strategy.New(testUsername)

			require.NoError(t, strategy.Save(newTestContext(), &userSession))

			repository.get, repository.delete, repository.keep = tc.get, tc.delete, tc.keep

			assert.EqualError(t, destroyByPublicIDError(strategy.DestroyByPublicID(t.Context(), userSession.PublicID)), tc.expected)
		})
	}
}

type publicIDFailingRepository struct {
	*testRepository

	get, delete error
	keep        bool
}

func (r *publicIDFailingRepository) GetByPublicID(ctx context.Context, issuer, pid string) (record Record, err error) {
	if r.get != nil {
		return nil, r.get
	}

	return r.testRepository.GetByPublicID(ctx, issuer, pid)
}

func (r *publicIDFailingRepository) Delete(ctx context.Context, issuer, id, pid, username string) (err error) {
	if r.delete != nil || r.keep {
		return r.delete
	}

	return r.testRepository.Delete(ctx, issuer, id, pid, username)
}

func destroyByPublicIDError(_ string, err error) error {
	return err
}
