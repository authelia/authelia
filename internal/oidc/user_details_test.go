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

	"github.com/authelia/authelia/v4/internal/clock"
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
