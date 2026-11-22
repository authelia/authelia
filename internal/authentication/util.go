// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"fmt"
	"slices"

	"github.com/authelia/authelia/v4/internal/model"
)

// MustGetUserDetailsExtendedSafe returns the extended details for the given username, always returning a usable value
// even on error. An anonymous session has no username, so the backend is not consulted and empty details are returned.
func MustGetUserDetailsExtendedSafe(username string, provider UserProvider) (details UserDetailsExtended, err error) {
	return mustGetSafe(username, provider.GetDetailsExtended, UserDetailsExtended{UserDetails: &UserDetails{}})
}

// MustGetUserDetailsExtendedCachedSafe is the cached equivalent of MustGetUserDetailsExtendedSafe. An anonymous
// session has no username, so the backend is not consulted and empty details are returned.
func MustGetUserDetailsExtendedCachedSafe(username string, provider UserProvider) (details UserDetailsExtended, err error) {
	return mustGetSafe(username, provider.GetDetailsExtendedCached, UserDetailsExtended{UserDetails: &UserDetails{}})
}

// MustGetUserDetailsSafe returns the details for the given username, always returning a usable value even on error. An
// anonymous session has no username, so the backend is not consulted and empty details are returned.
func MustGetUserDetailsSafe(username string, provider UserProvider) (details UserDetails, err error) {
	return mustGetSafe(username, provider.GetDetails, UserDetails{})
}

// MustGetUserDetailsCachedSafe is the cached equivalent of MustGetUserDetailsSafe. An anonymous session has no username,
// so the backend is not consulted and empty details are returned.
func MustGetUserDetailsCachedSafe(username string, provider UserProvider) (details UserDetails, err error) {
	return mustGetSafe(username, provider.GetDetailsCached, UserDetails{})
}

func mustGetSafe[T any](username string, get func(username string) (*T, error), fallback T) (value T, err error) {
	if username == "" {
		return fallback, nil
	}

	var result *T

	if result, err = get(username); result == nil {
		return fallback, err
	}

	return *result, err
}

// MergeUserDetailsWithInfoMany merges the storage-backed model.UserInfo into each corresponding authentication.UserDetailsExtended.
func MergeUserDetailsWithInfoMany(userDetails []UserDetailsExtended, userInfoList []model.UserInfo) []UserDetailsExtended {
	userInfoMap := make(map[string]model.UserInfo)
	for _, info := range userInfoList {
		userInfoMap[info.Username] = info
	}

	result := make([]UserDetailsExtended, 0, len(userDetails))
	for _, details := range userDetails {
		if details.UserDetails != nil {
			if info, exists := userInfoMap[details.Username]; exists {
				result = append(result, *MergeUserDetailsWithInfo(&details, info))
			} else {
				result = append(result, details)
			}
		}
	}

	return result
}

// MergeUserDetailsWithInfo merges the storage-backed model.UserInfo into an authentication.UserDetailsExtended.
func MergeUserDetailsWithInfo(userDetails *UserDetailsExtended, userInfo model.UserInfo) *UserDetailsExtended {
	merged := userDetails

	merged.LastLoggedIn = userInfo.LastLoggedIn
	merged.LastPasswordChange = userInfo.LastPasswordChange
	merged.UserCreatedAt = userInfo.UserCreatedAt
	merged.Method = userInfo.Method
	merged.HasTOTP = userInfo.HasTOTP
	merged.HasWebAuthn = userInfo.HasWebAuthn
	merged.HasDuo = userInfo.HasDuo

	return merged
}

// SupportsGroupManagement returns true if the provider supports standalone group management. File based providers do
// not support standalone groups; groups are managed as user attributes.
func SupportsGroupManagement(provider UserProvider) bool {
	_, isFileProvider := provider.(*FileUserProvider)

	return !isFileProvider
}

// ValidateGroupsExist returns an error wrapping ErrGroupNotFound if any of the groups do not exist in the provider.
// Providers which do not support standalone group management treat groups as arbitrary strings and always pass.
func ValidateGroupsExist(provider UserProvider, groups []string) (err error) {
	if !SupportsGroupManagement(provider) {
		return nil
	}

	var available []string

	if available, err = provider.ListGroups(); err != nil {
		return err
	}

	for _, group := range groups {
		if !slices.Contains(available, group) {
			return fmt.Errorf("%w: '%s'", ErrGroupNotFound, group)
		}
	}

	return nil
}
