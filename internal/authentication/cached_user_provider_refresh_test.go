// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestCachedUserProviderGetDetails(t *testing.T) {
	testCases := []struct {
		Name      string
		competing func(t *testing.T, provider *CachedUserProvider)
	}{
		{
			"ShouldReplacePreviousEntryWhenRefreshKeepsGeneration",
			nil,
		},
		{
			"ShouldNotServePreviousEntryWhenRefreshLosesGeneration",
			func(t *testing.T, provider *CachedUserProvider) {
				_, err := provider.GetDetails("jane")

				require.NoError(t, err)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			backend := &refreshUserProvider{started: make(chan struct{}), release: make(chan struct{})}

			provider, ok := NewCachedUserProvider(backend, schema.NewRefreshIntervalDuration(5*time.Minute)).(*CachedUserProvider)

			require.True(t, ok)

			provider.details.values["john"] = CachedUserValue[UserDetails]{value: &UserDetails{Username: "john", Groups: []string{"admins"}}, expires: time.Now().Add(time.Hour)}

			done := make(chan *UserDetails, 1)

			go func() {
				details, _ := provider.GetDetails("john")

				done <- details
			}()

			<-backend.started

			if tc.competing != nil {
				tc.competing(t, provider)
			}

			close(backend.release)

			refreshed := <-done

			require.NotNil(t, refreshed)
			assert.Equal(t, []string{"fresh"}, refreshed.Groups)

			details, err := provider.GetDetailsCached("john")

			require.NoError(t, err)
			assert.Equal(t, []string{"fresh"}, details.Groups)
		})
	}
}

func TestCachedUserProviderGetDetailsExtended(t *testing.T) {
	testCases := []struct {
		Name      string
		competing func(t *testing.T, provider *CachedUserProvider)
	}{
		{
			"ShouldReplacePreviousEntryWhenRefreshKeepsGeneration",
			nil,
		},
		{
			"ShouldNotServePreviousEntryWhenRefreshLosesGeneration",
			func(t *testing.T, provider *CachedUserProvider) {
				_, err := provider.GetDetailsExtended("jane")

				require.NoError(t, err)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			backend := &refreshUserProvider{started: make(chan struct{}), release: make(chan struct{})}

			provider, ok := NewCachedUserProvider(backend, schema.NewRefreshIntervalDuration(5*time.Minute)).(*CachedUserProvider)

			require.True(t, ok)

			expires := time.Now().Add(time.Hour)

			provider.details.values["john"] = CachedUserValue[UserDetails]{value: &UserDetails{Username: "john", Groups: []string{"admins"}}, expires: expires}
			provider.extended.values["john"] = CachedUserValue[UserDetailsExtended]{value: &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}}, expires: expires}

			done := make(chan *UserDetailsExtended, 1)

			go func() {
				details, _ := provider.GetDetailsExtended("john")

				done <- details
			}()

			<-backend.started

			if tc.competing != nil {
				tc.competing(t, provider)
			}

			close(backend.release)

			refreshed := <-done

			require.NotNil(t, refreshed)
			assert.Equal(t, []string{"fresh"}, refreshed.Groups)

			details, err := provider.GetDetailsCached("john")

			require.NoError(t, err)
			assert.Equal(t, []string{"fresh"}, details.Groups)

			extended, err := provider.GetDetailsExtendedCached("john")

			require.NoError(t, err)
			assert.Equal(t, []string{"fresh"}, extended.Groups)
		})
	}
}

type refreshUserProvider struct {
	UserProvider

	blocked atomic.Bool
	started chan struct{}
	release chan struct{}
}

func (p *refreshUserProvider) fetch(username string) *UserDetails {
	if username == "john" && p.blocked.CompareAndSwap(false, true) {
		close(p.started)

		<-p.release
	}

	return &UserDetails{Username: username, Groups: []string{"fresh"}}
}

func (p *refreshUserProvider) GetDetails(username string) (*UserDetails, error) {
	return p.fetch(username), nil
}

func (p *refreshUserProvider) GetDetailsExtended(username string) (*UserDetailsExtended, error) {
	return &UserDetailsExtended{UserDetails: p.fetch(username)}, nil
}
