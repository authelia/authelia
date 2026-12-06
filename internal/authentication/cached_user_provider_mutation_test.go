// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"errors"
	"maps"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestCachedUserProviderAddUser(t *testing.T) {
	testCases := []struct {
		Name     string
		userData *UserDetailsExtended
		err      error
		read     func(provider *CachedUserProvider) error
		expected []string
	}{
		{"ShouldInvalidateOnSuccess", &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}, nil, nil, []string{"jane"}},
		{"ShouldInvalidateOnError", &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}, errMutation, nil, []string{"jane"}},
		{"ShouldInvalidateCanonicalNameWhenAddressedByEmail", &UserDetailsExtended{UserDetails: &UserDetails{Username: "JOHN@example.com"}}, nil, nil, []string{"jane"}},
		{"ShouldInvalidateCanonicalNameWhenAddressedByNonCanonicalName", &UserDetailsExtended{UserDetails: &UserDetails{Username: "John"}}, nil, nil, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetails", &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}, nil, readCachedUserProviderGetDetails, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsCached", &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}, nil, readCachedUserProviderGetDetailsCached, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsExtended", &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}, nil, readCachedUserProviderGetDetailsExtended, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsExtendedCached", &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}, nil, readCachedUserProviderGetDetailsExtendedCached, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetUser", &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}, nil, readCachedUserProviderGetUser, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithListUsers", &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}, nil, readCachedUserProviderListUsers, []string{"jane"}},
		{"ShouldNotInvalidateAnyUserWhenUserDataIsNil", nil, nil, nil, []string{"jane", "john"}},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assertCachedUserProviderMutation(t, tc.err, tc.read, tc.expected, func(provider *CachedUserProvider) error {
				return provider.AddUser(tc.userData)
			})
		})
	}
}

func TestCachedUserProviderUpdateUserWithMask(t *testing.T) {
	testCases := []struct {
		Name     string
		username string
		err      error
		read     func(provider *CachedUserProvider) error
		expected []string
	}{
		{"ShouldInvalidateOnSuccess", "john", nil, nil, []string{"jane"}},
		{"ShouldInvalidateOnError", "john", errMutation, nil, []string{"jane"}},
		{"ShouldInvalidateCanonicalNameWhenAddressedByEmail", "JOHN@example.com", nil, nil, []string{"jane"}},
		{"ShouldInvalidateCanonicalNameWhenAddressedByNonCanonicalName", "John", nil, nil, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetails", "john", nil, readCachedUserProviderGetDetails, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsCached", "john", nil, readCachedUserProviderGetDetailsCached, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsExtended", "john", nil, readCachedUserProviderGetDetailsExtended, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsExtendedCached", "john", nil, readCachedUserProviderGetDetailsExtendedCached, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetUser", "john", nil, readCachedUserProviderGetUser, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithListUsers", "john", nil, readCachedUserProviderListUsers, []string{"jane"}},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assertCachedUserProviderMutation(t, tc.err, tc.read, tc.expected, func(provider *CachedUserProvider) error {
				return provider.UpdateUserWithMask(tc.username, &UserDetailsExtended{UserDetails: &UserDetails{Username: tc.username}}, []string{"display_name"})
			})
		})
	}
}

func TestCachedUserProviderDeleteUser(t *testing.T) {
	testCases := []struct {
		Name     string
		username string
		err      error
		read     func(provider *CachedUserProvider) error
		expected []string
	}{
		{"ShouldInvalidateOnSuccess", "john", nil, nil, []string{"jane"}},
		{"ShouldInvalidateOnError", "john", errMutation, nil, []string{"jane"}},
		{"ShouldInvalidateCanonicalNameWhenAddressedByEmail", "JOHN@example.com", nil, nil, []string{"jane"}},
		{"ShouldInvalidateCanonicalNameWhenAddressedByNonCanonicalName", "John", nil, nil, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetails", "john", nil, readCachedUserProviderGetDetails, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsCached", "john", nil, readCachedUserProviderGetDetailsCached, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsExtended", "john", nil, readCachedUserProviderGetDetailsExtended, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsExtendedCached", "john", nil, readCachedUserProviderGetDetailsExtendedCached, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetUser", "john", nil, readCachedUserProviderGetUser, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithListUsers", "john", nil, readCachedUserProviderListUsers, []string{"jane"}},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assertCachedUserProviderMutation(t, tc.err, tc.read, tc.expected, func(provider *CachedUserProvider) error {
				return provider.DeleteUser(tc.username)
			})
		})
	}
}

func TestCachedUserProviderUpdatePassword(t *testing.T) {
	testCases := []struct {
		Name     string
		username string
		err      error
		read     func(provider *CachedUserProvider) error
		expected []string
	}{
		{"ShouldInvalidateOnSuccess", "john", nil, nil, []string{"jane"}},
		{"ShouldInvalidateOnError", "john", errMutation, nil, []string{"jane"}},
		{"ShouldInvalidateCanonicalNameWhenAddressedByEmail", "JOHN@example.com", nil, nil, []string{"jane"}},
		{"ShouldInvalidateCanonicalNameWhenAddressedByNonCanonicalName", "John", nil, nil, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetails", "john", nil, readCachedUserProviderGetDetails, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsCached", "john", nil, readCachedUserProviderGetDetailsCached, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsExtended", "john", nil, readCachedUserProviderGetDetailsExtended, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsExtendedCached", "john", nil, readCachedUserProviderGetDetailsExtendedCached, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetUser", "john", nil, readCachedUserProviderGetUser, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithListUsers", "john", nil, readCachedUserProviderListUsers, []string{"jane"}},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assertCachedUserProviderMutation(t, tc.err, tc.read, tc.expected, func(provider *CachedUserProvider) error {
				return provider.UpdatePassword(tc.username, "new")
			})
		})
	}
}

func TestCachedUserProviderChangePassword(t *testing.T) {
	testCases := []struct {
		Name     string
		username string
		err      error
		read     func(provider *CachedUserProvider) error
		expected []string
	}{
		{"ShouldInvalidateOnSuccess", "john", nil, nil, []string{"jane"}},
		{"ShouldInvalidateOnError", "john", errMutation, nil, []string{"jane"}},
		{"ShouldInvalidateCanonicalNameWhenAddressedByEmail", "JOHN@example.com", nil, nil, []string{"jane"}},
		{"ShouldInvalidateCanonicalNameWhenAddressedByNonCanonicalName", "John", nil, nil, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetails", "john", nil, readCachedUserProviderGetDetails, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsCached", "john", nil, readCachedUserProviderGetDetailsCached, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsExtended", "john", nil, readCachedUserProviderGetDetailsExtended, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsExtendedCached", "john", nil, readCachedUserProviderGetDetailsExtendedCached, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetUser", "john", nil, readCachedUserProviderGetUser, []string{"jane"}},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithListUsers", "john", nil, readCachedUserProviderListUsers, []string{"jane"}},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assertCachedUserProviderMutation(t, tc.err, tc.read, tc.expected, func(provider *CachedUserProvider) error {
				return provider.ChangePassword(tc.username, "old", "new")
			})
		})
	}
}

func TestCachedUserProviderAddGroup(t *testing.T) {
	testCases := []struct {
		Name     string
		group    string
		err      error
		read     func(provider *CachedUserProvider) error
		expected []string
	}{
		{"ShouldInvalidateOnSuccess", "admins", nil, nil, nil},
		{"ShouldInvalidateOnError", "admins", errMutation, nil, nil},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetails", "admins", nil, readCachedUserProviderGetDetails, nil},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsCached", "admins", nil, readCachedUserProviderGetDetailsCached, nil},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsExtended", "admins", nil, readCachedUserProviderGetDetailsExtended, nil},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsExtendedCached", "admins", nil, readCachedUserProviderGetDetailsExtendedCached, nil},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetUser", "admins", nil, readCachedUserProviderGetUser, nil},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithListUsers", "admins", nil, readCachedUserProviderListUsers, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assertCachedUserProviderMutation(t, tc.err, tc.read, tc.expected, func(provider *CachedUserProvider) error {
				return provider.AddGroup(tc.group)
			})
		})
	}
}

func TestCachedUserProviderDeleteGroup(t *testing.T) {
	testCases := []struct {
		Name     string
		group    string
		err      error
		read     func(provider *CachedUserProvider) error
		expected []string
	}{
		{"ShouldInvalidateOnSuccess", "admins", nil, nil, nil},
		{"ShouldInvalidateOnError", "admins", errMutation, nil, nil},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetails", "admins", nil, readCachedUserProviderGetDetails, nil},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsCached", "admins", nil, readCachedUserProviderGetDetailsCached, nil},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsExtended", "admins", nil, readCachedUserProviderGetDetailsExtended, nil},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetDetailsExtendedCached", "admins", nil, readCachedUserProviderGetDetailsExtendedCached, nil},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithGetUser", "admins", nil, readCachedUserProviderGetUser, nil},
		{"ShouldNotRepopulateFromFetchStartedBeforeMutationWithListUsers", "admins", nil, readCachedUserProviderListUsers, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assertCachedUserProviderMutation(t, tc.err, tc.read, tc.expected, func(provider *CachedUserProvider) error {
				return provider.DeleteGroup(tc.group)
			})
		})
	}
}

var errMutation = errors.New("failed to mutate")

func assertCachedUserProviderMutation(t *testing.T, backendErr error, read func(provider *CachedUserProvider) error, expected []string, mutate func(provider *CachedUserProvider) error) {
	backend := &mutationUserProvider{err: backendErr, started: make(chan struct{}), release: make(chan struct{})}

	provider, ok := NewCachedUserProvider(backend, schema.NewRefreshIntervalDuration(5*time.Minute)).(*CachedUserProvider)

	require.True(t, ok)

	expires := time.Now().Add(time.Hour)

	provider.details.values["jane"] = CachedUserValue[UserDetails]{value: &UserDetails{Username: "jane", Emails: []string{"jane@example.com"}}, expires: expires}
	provider.extended.values["jane"] = CachedUserValue[UserDetailsExtended]{value: &UserDetailsExtended{}, expires: expires}

	done := make(chan struct{})

	var readErr error

	if read == nil {
		provider.details.values["john"] = CachedUserValue[UserDetails]{value: newMutationUserDetails(), expires: expires}
		provider.extended.values["john"] = CachedUserValue[UserDetailsExtended]{value: &UserDetailsExtended{UserDetails: newMutationUserDetails()}, expires: expires}

		close(done)
	} else {
		go func() {
			defer close(done)

			readErr = read(provider)
		}()

		<-backend.started
	}

	err := mutate(provider)

	close(backend.release)

	<-done

	assert.NoError(t, readErr)

	if backendErr == nil {
		assert.NoError(t, err)
	} else {
		assert.EqualError(t, err, backendErr.Error())
	}

	assert.Equal(t, int32(1), backend.mutations.Load())
	assert.Equal(t, expected, slices.Sorted(maps.Keys(provider.details.values)))
	assert.Equal(t, expected, slices.Sorted(maps.Keys(provider.extended.values)))
}

func readCachedUserProviderGetDetails(provider *CachedUserProvider) error {
	_, err := provider.GetDetails("john")

	return err
}

func readCachedUserProviderGetDetailsCached(provider *CachedUserProvider) error {
	_, err := provider.GetDetailsCached("john")

	return err
}

func readCachedUserProviderGetDetailsExtended(provider *CachedUserProvider) error {
	_, err := provider.GetDetailsExtended("john")

	return err
}

func readCachedUserProviderGetDetailsExtendedCached(provider *CachedUserProvider) error {
	_, err := provider.GetDetailsExtendedCached("john")

	return err
}

func readCachedUserProviderGetUser(provider *CachedUserProvider) error {
	_, err := provider.GetUser("john")

	return err
}

func readCachedUserProviderListUsers(provider *CachedUserProvider) error {
	_, err := provider.ListUsers()

	return err
}

func newMutationUserDetails() *UserDetails {
	return &UserDetails{Username: "john", Emails: []string{"john@example.com"}, Groups: []string{"stale"}}
}

type mutationUserProvider struct {
	UserProvider

	err       error
	mutations atomic.Int32
	blocked   atomic.Bool
	started   chan struct{}
	release   chan struct{}
}

func (p *mutationUserProvider) read() {
	if p.blocked.CompareAndSwap(false, true) {
		close(p.started)

		<-p.release
	}
}

func (p *mutationUserProvider) mutate() error {
	p.mutations.Add(1)

	return p.err
}

func (p *mutationUserProvider) GetDetails(_ string) (*UserDetails, error) {
	p.read()

	return newMutationUserDetails(), nil
}

func (p *mutationUserProvider) GetDetailsExtended(_ string) (*UserDetailsExtended, error) {
	p.read()

	return &UserDetailsExtended{UserDetails: newMutationUserDetails()}, nil
}

func (p *mutationUserProvider) GetUser(_ string) (*UserDetailsExtended, error) {
	p.read()

	return &UserDetailsExtended{UserDetails: newMutationUserDetails()}, nil
}

func (p *mutationUserProvider) ListUsers() ([]UserDetailsExtended, error) {
	p.read()

	return []UserDetailsExtended{{UserDetails: newMutationUserDetails()}}, nil
}

func (p *mutationUserProvider) AddUser(_ *UserDetailsExtended) error {
	return p.mutate()
}

func (p *mutationUserProvider) UpdateUserWithMask(_ string, _ *UserDetailsExtended, _ []string) error {
	return p.mutate()
}

func (p *mutationUserProvider) DeleteUser(_ string) error {
	return p.mutate()
}

func (p *mutationUserProvider) UpdatePassword(_ string, _ string) error {
	return p.mutate()
}

func (p *mutationUserProvider) ChangePassword(_ string, _ string, _ string) error {
	return p.mutate()
}

func (p *mutationUserProvider) AddGroup(_ string) error {
	return p.mutate()
}

func (p *mutationUserProvider) DeleteGroup(_ string) error {
	return p.mutate()
}
