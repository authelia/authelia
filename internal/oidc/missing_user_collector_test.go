// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
)

//nolint:gocyclo // Each case is independent.
func TestMissingUserCollector(t *testing.T) {
	const issuer = "https://example.com"

	missing, refused := authentication.ErrUserNotFound, errors.New("connection refused")

	usernames := []string{"james", "john"}

	setup := func(t *testing.T) (storage *mocks.MockStorage, backend *testMissingUserBackend, collector *oidc.MissingUserCollector) {
		storage = mocks.NewMockStorage(gomock.NewController(t))
		backend = &testMissingUserBackend{errs: map[string]error{}}

		return storage, backend, oidc.NewMissingUserCollector(&schema.IdentityProvidersOpenIDConnect{}, storage, backend, backend, clock.NewFixed(time.Unix(1700000000, 0)))
	}

	list := func(storage *mocks.MockStorage, usernames ...string) {
		storage.EXPECT().LoadOAuth2Usernames(gomock.Any()).Return(usernames, nil)
	}

	none := func(storage *mocks.MockStorage, username string) {
		storage.EXPECT().LoadOAuth2SessionIDsByUsername(gomock.Any(), username).Return(nil, nil)
	}

	revoke := func(storage *mocks.MockStorage, username string) *gomock.Call {
		return storage.EXPECT().RevokeOAuth2SessionsByUsername(gomock.Any(), username)
	}

	t.Run("ShouldDoNothingWhenEveryUserIsFound", func(t *testing.T) {
		storage, backend, collector := setup(t)

		for range 4 {
			list(storage, usernames...)
			require.NoError(t, collector.GarbageCollection(t.Context()))
		}

		assert.Empty(t, backend.destroyed)
		assert.Equal(t, 5*time.Minute, collector.GarbageCollectionFrequency(t.Context()))
	})

	t.Run("ShouldEndTheSessionsWhenFirstMissing", func(t *testing.T) {
		storage, backend, collector := setup(t)
		backend.errs["john"] = missing

		record := model.OAuth2SessionID{ID: 1, Issuer: issuer, PublicID: "pid", SessionID: uuid.New()}
		other := model.OAuth2SessionID{ID: 2, Issuer: issuer, PublicID: "pid", SectorID: "b", SessionID: uuid.New()}

		list(storage, usernames...)
		storage.EXPECT().LoadOAuth2SessionIDsByUsername(gomock.Any(), "john").Return([]model.OAuth2SessionID{record, other}, nil)
		storage.EXPECT().EndOAuth2Session(gomock.Any(), issuer, "pid", gomock.Any()).
			DoAndReturn(func(_ context.Context, _, _ string, schedule model.OAuth2SessionLogoutTaskSchedule) ([]model.OAuth2SessionEnded, error) {
				assert.Equal(t, time.Unix(1700000000, 0), schedule.BackChannel.NextAttemptAt)

				return []model.OAuth2SessionEnded{{SessionID: record.SessionID.String()}}, nil
			})
		storage.EXPECT().RevokeOAuth2RefreshTokenSessionsBySessionID(gomock.Any(), record.SessionID.String()).Return(nil)

		require.NoError(t, collector.Collect(t.Context()))

		assert.Equal(t, []string{"john"}, backend.destroyed)
	})

	t.Run("ShouldRevokeOfflineAccessOnlyOnTheThirdCheckInARow", func(t *testing.T) {
		storage, backend, collector := setup(t)
		backend.errs["john"] = missing

		for i := range 3 {
			list(storage, usernames...)
			none(storage, "john")

			if i == 2 {
				revoke(storage, "john").Return(nil)
			}

			require.NoError(t, collector.Collect(t.Context()))
		}
	})

	t.Run("ShouldStartAgainWhenTheUserIsFound", func(t *testing.T) {
		storage, backend, collector := setup(t)

		for _, err := range []error{missing, missing, nil, missing, missing} {
			backend.errs["john"] = err

			list(storage, usernames...)

			if err != nil {
				none(storage, "john")
			}

			require.NoError(t, collector.Collect(t.Context()))
		}
	})

	t.Run("ShouldRevokeAccessTokensWhenTheUserHasNothingElseToEnd", func(t *testing.T) {
		storage, backend, collector := setup(t)
		backend.errs["john"] = missing

		for i, usernames := range [][]string{{"james", "john"}, {"james"}, {"james"}, {"james"}} {
			list(storage, usernames...)

			if i < 3 {
				none(storage, "john")
			}

			if i == 2 {
				revoke(storage, "john").Return(nil)
			}

			require.NoError(t, collector.Collect(t.Context()))
		}

		assert.Equal(t, []string{"john", "john", "john"}, backend.destroyed)
	})

	t.Run("ShouldStopCheckingAUserWithNothingElseToEndWhenFound", func(t *testing.T) {
		storage, backend, collector := setup(t)

		for i, err := range []error{missing, nil, missing} {
			backend.errs["john"] = err

			if i == 0 {
				list(storage, usernames...)
				none(storage, "john")
			} else {
				list(storage, "james")
			}

			require.NoError(t, collector.Collect(t.Context()))
		}

		assert.Equal(t, []string{"john"}, backend.destroyed)
	})

	t.Run("ShouldStopCheckingUsersWithNothingElseToEndWhenNoUserIsFound", func(t *testing.T) {
		storage, backend, collector := setup(t)

		all := []string{"a", "b", "c"}

		for _, username := range all {
			backend.errs[username] = missing
		}

		for i := range 5 {
			if i == 0 {
				list(storage, all...)
			} else {
				list(storage)
			}

			if i < 3 {
				for _, username := range all {
					none(storage, username)
				}
			}

			require.NoError(t, collector.Collect(t.Context()))
		}

		assert.Len(t, backend.destroyed, 9)
	})

	t.Run("ShouldNeitherCountNorResetWhenTheBackendFails", func(t *testing.T) {
		storage, backend, collector := setup(t)

		for i, err := range []error{missing, refused, missing, refused, missing} {
			backend.errs["john"] = err

			list(storage, usernames...)

			if errors.Is(err, missing) {
				none(storage, "john")
			}

			if i == 4 {
				revoke(storage, "john").Return(nil)
			}

			require.NoError(t, collector.Collect(t.Context()))
		}
	})

	t.Run("ShouldAbandonTheCheckWhenTheBackendIsUnavailable", func(t *testing.T) {
		storage, backend, collector := setup(t)

		for _, username := range []string{"a", "b", "c"} {
			backend.errs[username] = refused
		}

		backend.errs["d"] = missing

		list(storage, "a", "b", "c", "d")

		require.EqualError(t, collector.Collect(t.Context()), "error checking if users are missing from the authentication backend: connection refused")
		assert.Empty(t, backend.destroyed)
	})

	t.Run("ShouldRetainOfflineAccessWhenNoUserIsFound", func(t *testing.T) {
		storage, backend, collector := setup(t)

		all := []string{"a", "b", "c"}

		for _, username := range all {
			backend.errs[username] = missing
		}

		for range 5 {
			list(storage, all...)

			for _, username := range all {
				none(storage, username)
			}

			require.NoError(t, collector.Collect(t.Context()))
		}
	})

	t.Run("ShouldRetainOfflineAccessUntilAUserIsFound", func(t *testing.T) {
		storage, backend, collector := setup(t)

		all := []string{"a", "b", "c"}

		for _, username := range all {
			backend.errs[username] = missing
		}

		for i := range 6 {
			checked := all

			if i == 0 {
				list(storage, all...)
			} else {
				list(storage, "c")
			}

			if i > 2 {
				checked = []string{"c"}
			}

			for _, username := range checked {
				none(storage, username)
			}

			require.NoError(t, collector.Collect(t.Context()))
		}

		list(storage)
		require.NoError(t, collector.Collect(t.Context()))

		list(storage, "c")
		none(storage, "c")
		require.NoError(t, collector.Collect(t.Context()))

		for i := range 2 {
			list(storage, "c", "james")
			none(storage, "c")

			if i == 1 {
				revoke(storage, "c").Return(nil)
			}

			require.NoError(t, collector.Collect(t.Context()))
		}
	})

	t.Run("ShouldRetryARevocationWhichFails", func(t *testing.T) {
		storage, backend, collector := setup(t)
		backend.errs["john"] = missing

		for i := range 4 {
			list(storage, usernames...)
			none(storage, "john")

			switch i {
			case 2:
				revoke(storage, "john").Return(refused)
				require.EqualError(t, collector.Collect(t.Context()), "error revoking the tokens of missing user 'john': connection refused")

				continue
			case 3:
				revoke(storage, "john").Return(nil)
			}

			require.NoError(t, collector.Collect(t.Context()))
		}
	})

	t.Run("ShouldRetryWhatFailsWhenTheUserHasNothingElseToEnd", func(t *testing.T) {
		testCases := []struct {
			name     string
			sessions error
			tokens   error
			err      string
		}{
			{"ShouldRetryTheSessions", refused, nil, "error destroying the sessions of missing user 'john': connection refused"},
			{"ShouldRetryTheTokens", nil, refused, "error revoking the tokens of missing user 'john': connection refused"},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				storage, backend, collector := setup(t)
				backend.errs["john"] = missing

				for i := range 6 {
					backend.failing = nil

					if i == 0 {
						list(storage, usernames...)
					} else {
						list(storage, "james")
					}

					if i < 5 {
						none(storage, "john")
					}

					switch i {
					case 2, 3:
						backend.failing = tc.sessions

						revoke(storage, "john").Return(tc.tokens)
						require.EqualError(t, collector.Collect(t.Context()), tc.err)

						continue
					case 4:
						revoke(storage, "john").Return(nil)
					}

					require.NoError(t, collector.Collect(t.Context()))
				}

				assert.Len(t, backend.destroyed, 5)
			})
		}
	})

	t.Run("ShouldStopRetryingTheSessionsOnceTheyEndWhenNoUserIsFound", func(t *testing.T) {
		storage, backend, collector := setup(t)

		all := []string{"a", "b", "c"}

		for _, username := range all {
			backend.errs[username] = missing
		}

		for i := range 6 {
			if i == 0 {
				list(storage, all...)
			} else {
				list(storage)
			}

			backend.failing = nil

			if i == 2 || i == 3 {
				backend.failing = refused
			}

			if i < 5 {
				for _, username := range all {
					none(storage, username)
				}
			}

			assert.Equal(t, backend.failing != nil, collector.Collect(t.Context()) != nil)
		}

		assert.Len(t, backend.destroyed, 15)
	})

	t.Run("ShouldContinueWhenEndingASessionFails", func(t *testing.T) {
		storage, backend, collector := setup(t)
		backend.errs["james"], backend.errs["john"] = missing, missing
		backend.failing = refused

		list(storage, usernames...)
		storage.EXPECT().LoadOAuth2SessionIDsByUsername(gomock.Any(), "james").Return(nil, refused)
		storage.EXPECT().LoadOAuth2SessionIDsByUsername(gomock.Any(), "john").Return([]model.OAuth2SessionID{{Issuer: issuer, PublicID: "pid"}}, nil)
		storage.EXPECT().EndOAuth2Session(gomock.Any(), issuer, "pid", gomock.Any()).Return(nil, refused)

		require.Error(t, collector.Collect(t.Context()))
		assert.Equal(t, usernames, backend.destroyed)
	})

	t.Run("ShouldOnlyLogTheSessionsHaveEndedOnceTheyHave", func(t *testing.T) {
		storage, backend, collector := setup(t)
		backend.errs["john"] = missing

		hook := test.NewLocal(logging.Logger())

		defer logging.Logger().ReplaceHooks(logrus.LevelHooks{})

		record := model.OAuth2SessionID{Issuer: issuer, PublicID: "pid"}

		logged := func() (n int) {
			for _, entry := range hook.AllEntries() {
				if entry.Message == "The sessions of a user who is disabled in or missing from the authentication backend have been ended" {
					n++
				}
			}

			return n
		}

		for i, expected := range []int{0, 0, 1, 1} {
			backend.failing = nil

			list(storage, usernames...)

			switch i {
			case 0:
				backend.failing = refused

				none(storage, "john")
			case 1:
				storage.EXPECT().LoadOAuth2SessionIDsByUsername(gomock.Any(), "john").Return([]model.OAuth2SessionID{record}, nil)
				storage.EXPECT().EndOAuth2Session(gomock.Any(), issuer, "pid", gomock.Any()).Return(nil, refused)
			case 2:
				none(storage, "john")
				revoke(storage, "john").Return(refused)
			case 3:
				none(storage, "john")
				revoke(storage, "john").Return(nil)
			}

			err := collector.Collect(t.Context())

			assert.Equal(t, i != 3, err != nil)
			assert.Equal(t, expected, logged(), "check %d", i)
		}
	})

	t.Run("ShouldReturnStorageError", func(t *testing.T) {
		storage, _, collector := setup(t)
		storage.EXPECT().LoadOAuth2Usernames(gomock.Any()).Return(nil, refused)

		require.EqualError(t, collector.Collect(t.Context()), "connection refused")
	})

	t.Run("ShouldStopWhenCancelled", func(t *testing.T) {
		storage, backend, collector := setup(t)
		backend.errs["john"] = missing

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		list(storage, usernames...)

		require.ErrorIs(t, collector.Collect(ctx), context.Canceled)
		assert.Empty(t, backend.destroyed)
	})
}

type testMissingUserBackend struct {
	errs      map[string]error
	destroyed []string
	failing   error
}

func (b *testMissingUserBackend) GetDetails(username string) (details *authentication.UserDetails, err error) {
	if err = b.errs[username]; err != nil {
		return nil, err
	}

	return &authentication.UserDetails{Username: username}, nil
}

func (b *testMissingUserBackend) DestroyByUsername(_ context.Context, username string, _ ...string) (err error) {
	b.destroyed = append(b.destroyed, username)

	return b.failing
}
