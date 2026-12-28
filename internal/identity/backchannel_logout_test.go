// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/model"
)

func TestSessionCollector(t *testing.T) {
	refused := errors.New("connection refused")

	testCases := []struct {
		name     string
		found    map[string][]bool
		err      error
		expected []int
	}{
		{"ShouldRemoveTheRecordsOfAbsentSessions", map[string][]bool{"a": {true}, "b": {false, false}}, nil, []int{2}},
		{"ShouldRetainASessionWhichWasBeingRegenerated", map[string][]bool{"a": {false, true}, "b": {false, false}}, nil, []int{2}},
		{"ShouldRemoveNothingWhenALookupFails", map[string][]bool{"a": {false, false}, "b": {false, false}}, refused, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			store := &testSessionCollectorStorage{sessions: []model.ExternalIdentitySession{{ID: 1, PublicID: "a"}, {ID: 2, PublicID: "b"}}}
			collector := NewSessionCollector(store, &testSessionLookup{found: tc.found, err: tc.err}, clock.New(), time.Millisecond)

			err := collector.GarbageCollection(t.Context())

			if tc.err == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, tc.err)
			}

			assert.Equal(t, tc.expected, store.deleted)
			assert.Equal(t, 2, store.expired)
			assert.Equal(t, 15*time.Minute, collector.GarbageCollectionFrequency(t.Context()))
		})
	}
}

type testSessionLookup struct {
	found map[string][]bool
	err   error
}

func (l *testSessionLookup) GetByPublicID(_ context.Context, _, pid string) (found bool, err error) {
	if l.err != nil {
		return false, l.err
	}

	found = l.found[pid][0]
	l.found[pid] = l.found[pid][1:]

	return found, nil
}

type testSessionCollectorStorage struct {
	sessions []model.ExternalIdentitySession
	deleted  []int
	expired  int
}

func (s *testSessionCollectorStorage) LoadExternalIdentitySessions(_ context.Context, after, _ int) (sessions []model.ExternalIdentitySession, err error) {
	for _, session := range s.sessions {
		if session.ID > after {
			sessions = append(sessions, session)
		}
	}

	return sessions, nil
}

func (s *testSessionCollectorStorage) DeleteExternalIdentitySession(_ context.Context, id int) error {
	s.deleted = append(s.deleted, id)

	return nil
}

func (s *testSessionCollectorStorage) DeleteExpiredExternalIdentityEndSessions(context.Context, time.Time) error {
	return nil
}

func (s *testSessionCollectorStorage) DeleteExpiredExternalIdentityLogouts(context.Context, time.Time) error {
	s.expired++

	return nil
}

func (s *testSessionCollectorStorage) DeleteExpiredOAuth2BlacklistedIssuerJTIs(context.Context, time.Time) error {
	s.expired++

	return nil
}
