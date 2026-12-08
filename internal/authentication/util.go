// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"errors"
	"fmt"
	"net/url"
	"slices"

	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/utils"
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

// NewUserError is the error returned by ValidateNewUser. Reason is the sentinel describing which rule failed, Group is
// the offending group name when Reason is ErrGroupNameInvalid, and Err is the underlying error when there is one.
type NewUserError struct {
	Reason error
	Group  string
	Err    error
}

// Error implements the error interface.
func (e *NewUserError) Error() string {
	switch {
	case e.Err != nil && errors.Is(e.Err, e.Reason):
		return e.Err.Error()
	case e.Err != nil:
		return fmt.Sprintf("%s: %s", e.Reason, e.Err)
	case e.Group != "":
		return fmt.Sprintf("%s: '%s'", e.Reason, e.Group)
	default:
		return e.Reason.Error()
	}
}

// Unwrap returns the reason and the underlying error so both can be matched with [errors.Is].
func (e *NewUserError) Unwrap() []error {
	if e.Err == nil {
		return []error{e.Reason}
	}

	return []error{e.Reason, e.Err}
}

// SetPasswordError is the error returned when setting the password of a user which is being created fails. It lets a
// caller tell a failure of the password step apart from a failure of any other step. Its text is the text of Err.
type SetPasswordError struct {
	Err error
}

// Error implements the error interface.
func (e *SetPasswordError) Error() string {
	return e.Err.Error()
}

// Unwrap returns the underlying error.
func (e *SetPasswordError) Unwrap() error {
	return e.Err
}

// ValidateNewUser validates the details of a user that is about to be created and builds the details which should be
// passed to the AddUser method of the provider. The checks are applied in order: the username is present and satisfies
// the username rule, the password is present, the display name is printable, the group names satisfy the group rule
// when the provider does not support standalone group management, the first email address is valid, the groups exist,
// the provider accepts the built details, and the password satisfies the policy. The first failure is returned as a
// *NewUserError. Both provider and policy must be non-nil.
func ValidateNewUser(provider UserProvider, policy PasswordPolicyChecker, details *UserDetailsExtended) (userData *UserDetailsExtended, err error) {
	if err = validateNewUserDetails(provider, details); err != nil {
		return nil, err
	}

	userData = buildNewUser(details)

	if err = provider.ValidateUserData(userData); err != nil {
		return nil, &NewUserError{Reason: ErrUserDataValidationFailed, Err: err}
	}

	if err = policy.Check(details.Password); err != nil {
		return nil, &NewUserError{Reason: ErrPasswordWeak, Err: err}
	}

	return userData, nil
}

func validateNewUserDetails(provider UserProvider, details *UserDetailsExtended) (err error) {
	switch {
	case details == nil || details.UserDetails == nil || details.Username == "":
		return &NewUserError{Reason: ErrUsernameIsRequired}
	case !utils.ValidateNewUsername(details.Username):
		return &NewUserError{Reason: ErrUsernameInvalid}
	case details.Password == "":
		return &NewUserError{Reason: ErrPasswordIsRequired}
	case details.DisplayName != "" && !utils.ValidatePrintableUnicodeString(details.DisplayName):
		return &NewUserError{Reason: ErrDisplayNameInvalid}
	}

	if len(details.Groups) > 0 && !SupportsGroupManagement(provider) {
		if valid, group := utils.ValidateGroups(details.Groups); !valid {
			return &NewUserError{Reason: ErrGroupNameInvalid, Group: group}
		}
	}

	switch {
	case len(details.Emails) > 1:
		return &NewUserError{Reason: ErrEmailMultiple}
	case len(details.Emails) == 1 && !utils.ValidateEmailString(details.Emails[0]):
		return &NewUserError{Reason: ErrEmailInvalid}
	}

	return validateNewUserGroupsExist(provider, details.Groups)
}

func validateNewUserGroupsExist(provider UserProvider, groups []string) (err error) {
	if len(groups) == 0 {
		return nil
	}

	if err = ValidateGroupsExist(provider, groups); err != nil {
		if errors.Is(err, ErrGroupNotFound) {
			return &NewUserError{Reason: ErrGroupNotFound, Err: err}
		}

		return &NewUserError{Reason: ErrGroupLookupFailed, Err: err}
	}

	return nil
}

//nolint:gocyclo
func buildNewUser(details *UserDetailsExtended) (userData *UserDetailsExtended) {
	builder := NewUser(details.Username, details.Password)

	if details.DisplayName != "" {
		builder = builder.WithDisplayName(details.DisplayName)
	}

	if len(details.Emails) > 0 {
		builder = builder.WithEmail(details.Emails[0])
	}

	if len(details.Groups) > 0 {
		builder = builder.WithGroups(details.Groups)
	}

	if details.CommonName != "" {
		builder = builder.WithCommonName(details.CommonName)
	}

	if details.GivenName != "" {
		builder = builder.WithGivenName(details.GivenName)
	}

	if details.FamilyName != "" {
		builder = builder.WithFamilyName(details.FamilyName)
	}

	if details.MiddleName != "" {
		builder = builder.WithMiddleName(details.MiddleName)
	}

	if details.Nickname != "" {
		builder = builder.WithNickname(details.Nickname)
	}

	if details.Gender != "" {
		builder = builder.WithGender(details.Gender)
	}

	if details.Birthdate != "" {
		builder = builder.WithBirthdate(details.Birthdate)
	}

	if details.PhoneNumber != "" {
		builder = builder.WithPhoneNumber(details.PhoneNumber)
	}

	if details.PhoneExtension != "" {
		builder = builder.WithPhoneExtension(details.PhoneExtension)
	}

	if details.ZoneInfo != "" {
		builder = builder.WithZoneInfo(details.ZoneInfo)
	}

	builder = builder.
		WithProfile(details.Profile).
		WithPicture(details.Picture).
		WithWebsite(details.Website).
		WithLocale(details.Locale)

	if details.Address != nil {
		builder = builder.WithAddress(
			details.Address.StreetAddress,
			details.Address.Locality,
			details.Address.Region,
			details.Address.PostalCode,
			details.Address.Country,
		)
	}

	for key, value := range details.Extra {
		builder = builder.WithExtra(key, value)
	}

	return builder.Build()
}

// ParseUserAttributeURI parses the value of a user URL attribute such as profile, picture, or website with the same
// rules as the user management API, which only accepts absolute http and https URLs.
func ParseUserAttributeURI(username, attribute, value string) (uri *url.URL, err error) {
	if uri, err = parseAttributeURI(username, "", attribute, value); err != nil {
		return nil, err
	}

	if uri.Host == "" {
		return nil, fmt.Errorf("error occurred parsing user details for '%s': failed to parse the '%s' attribute with value '%s': the URL must have a host", username, attribute, value)
	}

	return uri, nil
}
