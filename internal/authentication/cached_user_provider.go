// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/utils"
)

// NewCachedUserProvider returns a UserProvider which caches the details of the given provider for the given lifespan.
// The provider is returned unwrapped when the refresh interval requires the details are always retrieved fresh.
func NewCachedUserProvider(provider UserProvider, lifespan schema.RefreshIntervalDuration) UserProvider {
	if lifespan.Always() {
		return provider
	}

	return &CachedUserProvider{
		UserProvider: provider,
		lifespan:     lifespan,
		details:      CachedUserValues[UserDetails]{values: map[string]CachedUserValue[UserDetails]{}},
		extended:     CachedUserValues[UserDetailsExtended]{values: map[string]CachedUserValue[UserDetailsExtended]{}},
	}
}

// CachedUserProvider is a UserProvider which decorates another UserProvider with an expiring cache of the user details
// it retrieves, collapsing concurrent retrievals of the same user into a single backend call.
type CachedUserProvider struct {
	UserProvider

	lifespan schema.RefreshIntervalDuration

	details  CachedUserValues[UserDetails]
	extended CachedUserValues[UserDetailsExtended]

	generation atomic.Uint64
}

// GetDetails retrieves the user's information skipping the cache but ensuring the cache is updated.
func (p *CachedUserProvider) GetDetails(username string) (details *UserDetails, err error) {
	generation := p.generation.Load()

	if details, err = p.UserProvider.GetDetails(username); err != nil {
		if errors.Is(err, ErrUserNotFound) {
			p.invalidate(username)
		}

		return nil, err
	}

	key := canonicalUsername(username, details)

	valid := p.renew(generation, username, key)

	p.details.replace(key, details, time.Now().Add(p.lifespan.Value()), valid)
	p.extended.delete(key)

	return details, nil
}

// GetDetailsCached retrieves the user's information from the cache if available.
func (p *CachedUserProvider) GetDetailsCached(username string) (details *UserDetails, err error) {
	return getCached(p, &p.details, username, p.UserProvider.GetDetails, identityUserDetails, cloneUserDetails)
}

// GetDetailsExtended retrieves the user's extended information skipping the cache but ensuring the cache is updated.
func (p *CachedUserProvider) GetDetailsExtended(username string) (details *UserDetailsExtended, err error) {
	generation := p.generation.Load()

	if details, err = p.UserProvider.GetDetailsExtended(username); err != nil {
		if errors.Is(err, ErrUserNotFound) {
			p.invalidate(username)
		}

		return nil, err
	}

	expires := time.Now().Add(p.lifespan.Value())
	key := canonicalUsername(username, details.UserDetails)

	valid := p.renew(generation, username, key)

	p.extended.replace(key, details, expires, valid)

	if details.UserDetails != nil {
		p.details.replace(key, details.UserDetails, expires, valid)
	}

	return details, nil
}

// GetDetailsExtendedCached retrieves the user's extended information from the cache if available.
func (p *CachedUserProvider) GetDetailsExtendedCached(username string) (details *UserDetailsExtended, err error) {
	return getCached(p, &p.extended, username, p.UserProvider.GetDetailsExtended, extendedUserDetails, cloneUserDetailsExtended)
}

// AddUser adds a user to the backend and invalidates any cached details for the user, even when the backend fails as
// the change may have been partially applied.
func (p *CachedUserProvider) AddUser(userData *UserDetailsExtended) (err error) {
	err = p.UserProvider.AddUser(userData)

	var username string

	if userData != nil {
		username = userData.UserDetails.GetUsername()
	}

	p.invalidateMatching(username)

	return err
}

// UpdateUserWithMask updates a user in the backend and invalidates any cached details for the user, even when the
// backend fails as the change may have been partially applied.
func (p *CachedUserProvider) UpdateUserWithMask(username string, userData *UserDetailsExtended, updateMask []string) (err error) {
	err = p.UserProvider.UpdateUserWithMask(username, userData, updateMask)

	p.invalidateMatching(username)

	return err
}

// DeleteUser deletes a user from the backend and invalidates any cached details for the user, even when the backend
// fails as the change may have been partially applied.
func (p *CachedUserProvider) DeleteUser(username string) (err error) {
	err = p.UserProvider.DeleteUser(username)

	p.invalidateMatching(username)

	return err
}

// UpdatePassword updates a user's password in the backend and invalidates any cached details for the user, even when
// the backend fails as the change may have been partially applied.
func (p *CachedUserProvider) UpdatePassword(username string, newPassword string) (err error) {
	err = p.UserProvider.UpdatePassword(username, newPassword)

	p.invalidateMatching(username)

	return err
}

// ChangePassword changes a user's password in the backend and invalidates any cached details for the user, even when
// the backend fails as the change may have been partially applied.
func (p *CachedUserProvider) ChangePassword(username string, oldPassword string, newPassword string) (err error) {
	err = p.UserProvider.ChangePassword(username, oldPassword, newPassword)

	p.invalidateMatching(username)

	return err
}

// AddGroup adds a group to the backend and clears the cached details of every user, even when the backend fails as
// the change may have been partially applied.
func (p *CachedUserProvider) AddGroup(newGroup string) (err error) {
	err = p.UserProvider.AddGroup(newGroup)

	p.clear()

	return err
}

// DeleteGroup deletes a group from the backend and clears the cached details of every user, even when the backend
// fails as the change may have been partially applied.
func (p *CachedUserProvider) DeleteGroup(group string) (err error) {
	err = p.UserProvider.DeleteGroup(group)

	p.clear()

	return err
}

func getCached[T any](p *CachedUserProvider, cache *CachedUserValues[T], username string, fetch func(string) (*T, error), details func(*T) *UserDetails, clone func(*T) *T) (value *T, err error) {
	generation := p.generation.Load()

	result, err, _ := cache.Do(flightKey(generation, username), func() (any, error) {
		now := time.Now()

		if cached, ok := cache.get(username, now, p.lifespan.Never()); ok {
			return cached, nil
		}

		fetched, err := fetch(username)
		if err != nil {
			return nil, err
		}

		cache.set(canonicalUsername(username, details(fetched)), fetched, now.Add(p.lifespan.Value()), func() bool {
			return p.generation.Load() == generation
		})

		return fetched, nil
	})
	if err != nil {
		return nil, err
	}

	if value, _ = result.(*T); value == nil {
		return nil, fmt.Errorf("error occurred retrieving user details from cache for user '%s'", utils.StringASCIIEscape(username))
	}

	return clone(value), nil
}

func (c *CachedUserValues[T]) get(key string, now time.Time, never bool) (value *T, ok bool) {
	c.Lock()

	defer c.Unlock()

	item, ok := c.values[key]
	if ok && (never || item.expires.After(now)) {
		return item.value, true
	}

	delete(c.values, key)

	return nil, false
}

func (c *CachedUserValues[T]) set(key string, value *T, expires time.Time, valid func() bool) {
	c.Lock()

	defer c.Unlock()

	if valid() {
		c.values[key] = CachedUserValue[T]{value: value, expires: expires}
	}
}

func (c *CachedUserValues[T]) replace(key string, value *T, expires time.Time, valid func() bool) {
	c.Lock()

	defer c.Unlock()

	if valid() {
		c.values[key] = CachedUserValue[T]{value: value, expires: expires}
	} else {
		delete(c.values, key)
	}
}

func (c *CachedUserValues[T]) delete(key string) {
	c.Lock()

	defer c.Unlock()

	delete(c.values, key)
}

func (c *CachedUserValues[T]) clear() {
	c.Lock()

	defer c.Unlock()

	clear(c.values)
}

func (c *CachedUserValues[T]) matching(identifier string, details func(*T) *UserDetails) (keys []string) {
	c.Lock()

	defer c.Unlock()

	matches := func(value string) bool {
		return strings.EqualFold(value, identifier)
	}

	for key, item := range c.values {
		if matches(key) || slices.ContainsFunc(details(item.value).GetEmails(), matches) {
			keys = append(keys, key)
		}
	}

	return keys
}

func (p *CachedUserProvider) retire() {
	p.generation.Add(1)
}

func (p *CachedUserProvider) renew(generation uint64, usernames ...string) (valid func() bool) {
	renewed := p.generation.CompareAndSwap(generation, generation+1)

	current := p.generation.Load()

	for _, username := range usernames {
		p.details.Forget(flightKey(current, username))
		p.extended.Forget(flightKey(current, username))
	}

	return func() bool {
		return renewed && p.generation.Load() == generation+1
	}
}

func (p *CachedUserProvider) invalidate(usernames ...string) {
	p.retire()

	for _, username := range usernames {
		p.details.delete(username)
		p.extended.delete(username)
	}
}

func (p *CachedUserProvider) invalidateMatching(identifier string) {
	p.retire()

	usernames := append([]string{identifier}, p.details.matching(identifier, identityUserDetails)...)

	p.invalidate(append(usernames, p.extended.matching(identifier, extendedUserDetails)...)...)
}

func (p *CachedUserProvider) clear() {
	p.generation.Add(1)

	p.details.clear()
	p.extended.clear()
}

func flightKey(generation uint64, username string) string {
	return strconv.FormatUint(generation, 10) + ":" + username
}

func canonicalUsername(input string, details *UserDetails) string {
	if details == nil || details.Username == "" {
		return input
	}

	return details.Username
}

func identityUserDetails(details *UserDetails) *UserDetails {
	return details
}

func extendedUserDetails(details *UserDetailsExtended) *UserDetails {
	return details.UserDetails
}

func cloneUserDetails(details *UserDetails) *UserDetails {
	if details == nil {
		return nil
	}

	clone := *details

	clone.Emails = slices.Clone(details.Emails)
	clone.Groups = slices.Clone(details.Groups)

	return &clone
}

func cloneUserDetailsExtended(details *UserDetailsExtended) *UserDetailsExtended {
	clone := *details

	clone.Extra = maps.Clone(details.Extra)
	clone.UserDetails = cloneUserDetails(details.UserDetails)

	return &clone
}
