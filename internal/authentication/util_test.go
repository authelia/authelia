// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/authelia/authelia/v4/internal/model"
)

func TestMustGetUserDetailsSafe(t *testing.T) {
	testCases := []struct {
		name        string
		username    string
		details     *UserDetails
		err         error
		expected    UserDetails
		expectedErr string
		calls       int
	}{
		{"ShouldNotConsultTheProviderWhenAnonymous", "", &UserDetails{Username: "john"}, nil, UserDetails{}, "", 0},
		{"ShouldReturnEmptyDetailsOnError", "john", nil, errors.New("an error"), UserDetails{}, "an error", 1},
		{"ShouldReturnDetails", "john", &UserDetails{Username: "john"}, nil, UserDetails{Username: "john"}, "", 1},
		{"ShouldReturnDetailsAlongsideAnError", "john", &UserDetails{Username: "john"}, errors.New("an error"), UserDetails{Username: "john"}, "an error", 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := &mockCachedUserProvider{details: tc.details, detailsErr: tc.err}

			actual, err := MustGetUserDetailsSafe(tc.username, provider)

			if tc.expectedErr == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.expectedErr)
			}

			assert.Equal(t, tc.expected, actual)
			assert.Equal(t, tc.calls, provider.detailsCalls)
		})
	}
}

func TestMustGetUserDetailsExtendedSafe(t *testing.T) {
	functions := []struct {
		name string
		fn   func(username string, provider UserProvider) (UserDetailsExtended, error)
	}{
		{"Extended", MustGetUserDetailsExtendedSafe},
		{"ExtendedCached", MustGetUserDetailsExtendedCachedSafe},
	}

	testCases := []struct {
		name        string
		username    string
		details     *UserDetailsExtended
		err         error
		expected    UserDetailsExtended
		expectedErr string
		calls       int
	}{
		{"ShouldNotConsultTheProviderWhenAnonymous", "", &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}, nil, UserDetailsExtended{UserDetails: &UserDetails{}}, "", 0},
		{"ShouldReturnEmptyDetailsOnError", "john", nil, errors.New("an error"), UserDetailsExtended{UserDetails: &UserDetails{}}, "an error", 1},
		{"ShouldReturnDetails", "john", &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}, nil, UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}, "", 1},
		{"ShouldReturnDetailsAlongsideAnError", "john", &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}, errors.New("an error"), UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}, "an error", 1},
	}

	for _, f := range functions {
		t.Run(f.name, func(t *testing.T) {
			for _, tc := range testCases {
				t.Run(tc.name, func(t *testing.T) {
					provider := &mockCachedUserProvider{detailsExtended: tc.details, detailsExtendedErr: tc.err}

					actual, err := f.fn(tc.username, provider)

					if tc.expectedErr == "" {
						assert.NoError(t, err)
					} else {
						assert.EqualError(t, err, tc.expectedErr)
					}

					assert.Equal(t, tc.expected, actual)
					assert.Equal(t, tc.calls, provider.detailsExtendedCalls)
				})
			}
		})
	}
}

func TestMustGetUserDetailsCachedSafe(t *testing.T) {
	testCases := []struct {
		name        string
		username    string
		details     *UserDetails
		err         error
		expected    UserDetails
		expectedErr string
		calls       int
	}{
		{"ShouldNotConsultTheProviderWhenAnonymous", "", &UserDetails{Username: "john"}, nil, UserDetails{}, "", 0},
		{"ShouldReturnEmptyDetailsOnError", "john", nil, errors.New("an error"), UserDetails{}, "an error", 1},
		{"ShouldReturnDetails", "john", &UserDetails{Username: "john"}, nil, UserDetails{Username: "john"}, "", 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := &mockCachedUserProvider{details: tc.details, detailsErr: tc.err}

			actual, err := MustGetUserDetailsCachedSafe(tc.username, provider)

			if tc.expectedErr == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.expectedErr)
			}

			assert.Equal(t, tc.expected, actual)
			assert.Equal(t, tc.calls, provider.detailsCalls)
		})
	}
}

type groupsUserProvider struct {
	UserProvider

	groups []string
	err    error
}

func (p *groupsUserProvider) ListGroups() ([]string, error) {
	return p.groups, p.err
}

func TestSupportsGroupManagement(t *testing.T) {
	testCases := []struct {
		Name     string
		Provider UserProvider
		Expected bool
	}{
		{Name: "ShouldNotSupportGroupManagementForFileProvider", Provider: &FileUserProvider{}, Expected: false},
		{Name: "ShouldSupportGroupManagementForOtherProviders", Provider: &groupsUserProvider{}, Expected: true},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, SupportsGroupManagement(tc.Provider))
		})
	}
}

func TestValidateGroupsExist(t *testing.T) {
	testCases := []struct {
		Name        string
		Provider    UserProvider
		Groups      []string
		ExpectedErr string
	}{
		{Name: "ShouldSkipValidationForFileProvider", Provider: &FileUserProvider{}, Groups: []string{"anything"}},
		{Name: "ShouldPassWhenAllGroupsExist", Provider: &groupsUserProvider{groups: []string{"admins", "dev"}}, Groups: []string{"admins", "dev"}},
		{Name: "ShouldPassWhenNoGroupsRequested", Provider: &groupsUserProvider{groups: []string{"admins"}}},
		{Name: "ShouldErrorWhenGroupMissing", Provider: &groupsUserProvider{groups: []string{"admins"}}, Groups: []string{"admins", "ghost"}, ExpectedErr: "group not found: 'ghost'"},
		{Name: "ShouldReturnListError", Provider: &groupsUserProvider{err: errors.New("backend down")}, Groups: []string{"admins"}, ExpectedErr: "backend down"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			err := ValidateGroupsExist(tc.Provider, tc.Groups)

			if tc.ExpectedErr == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.ExpectedErr)
			}
		})
	}
}

func TestMergeUserDetailsWithInfo(t *testing.T) {
	now := time.Now()

	testCases := []struct {
		Name     string
		Details  *UserDetailsExtended
		Info     model.UserInfo
		Expected *UserDetailsExtended
	}{
		{
			Name:    "ShouldMergeStorageFields",
			Details: &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			Info:    model.UserInfo{Username: "john", LastLoggedIn: &now, LastPasswordChange: &now, UserCreatedAt: &now, Method: "totp", HasTOTP: true, HasWebAuthn: true, HasDuo: true},
			Expected: &UserDetailsExtended{
				UserDetails: &UserDetails{Username: "john"}, LastLoggedIn: &now, LastPasswordChange: &now, UserCreatedAt: &now, Method: "totp", HasTOTP: true, HasWebAuthn: true, HasDuo: true,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, MergeUserDetailsWithInfo(tc.Details, tc.Info))
		})
	}
}

func TestMergeUserDetailsWithInfoMany(t *testing.T) {
	now := time.Now()

	testCases := []struct {
		Name     string
		Details  []UserDetailsExtended
		Infos    []model.UserInfo
		Expected []UserDetailsExtended
	}{
		{
			Name:     "ShouldMergeMatchingAndKeepUnmatchedAndDropNilDetails",
			Details:  []UserDetailsExtended{{UserDetails: &UserDetails{Username: "john"}}, {UserDetails: &UserDetails{Username: "jane"}}, {}},
			Infos:    []model.UserInfo{{Username: "john", HasTOTP: true, LastLoggedIn: &now}},
			Expected: []UserDetailsExtended{{UserDetails: &UserDetails{Username: "john"}, HasTOTP: true, LastLoggedIn: &now}, {UserDetails: &UserDetails{Username: "jane"}}},
		},
		{
			Name:     "ShouldReturnEmptyForNoDetails",
			Expected: []UserDetailsExtended{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, MergeUserDetailsWithInfoMany(tc.Details, tc.Infos))
		})
	}
}
