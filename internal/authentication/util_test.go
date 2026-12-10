// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"errors"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/go-ldap/ldap/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/language"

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

func TestSetPasswordError(t *testing.T) {
	cause := ldap.NewError(ldap.LDAPResultConstraintViolation, errors.New("too weak"))

	testCases := []struct {
		Name     string
		Have     *SetPasswordError
		Expected string
		Cause    error
	}{
		{
			Name:     "ShouldUseTextOfLDAPError",
			Have:     &SetPasswordError{Err: cause},
			Expected: "LDAP Result Code 19 \"Constraint Violation\": too weak",
			Cause:    cause,
		},
		{
			Name:     "ShouldUseTextOfWrappedError",
			Have:     &SetPasswordError{Err: fmt.Errorf("failed to set password for user 'john': %w", cause)},
			Expected: "failed to set password for user 'john': LDAP Result Code 19 \"Constraint Violation\": too weak",
			Cause:    cause,
		},
		{
			Name:     "ShouldUseTextOfPlainError",
			Have:     &SetPasswordError{Err: ErrPasswordWeak},
			Expected: "your supplied password does not meet the password policy requirements",
			Cause:    ErrPasswordWeak,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.EqualError(t, tc.Have, tc.Expected)
			assert.ErrorIs(t, tc.Have, tc.Cause)
			assert.Equal(t, tc.Have.Err, tc.Have.Unwrap())
		})
	}
}

func TestValidateNewUser(t *testing.T) {
	profile, err := url.Parse("https://example.com/john")
	require.NoError(t, err)

	locale := language.MustParse("en-AU")

	testCases := []struct {
		Name           string
		Provider       UserProvider
		Policy         PasswordPolicyChecker
		Details        *UserDetailsExtended
		Expected       *UserDetailsExtended
		ExpectedReason error
		ExpectedGroup  string
		ExpectedErr    string
	}{
		{
			Name:           "ShouldErrorWhenDetailsNil",
			Provider:       &newUserProvider{},
			Policy:         &newUserPolicy{},
			ExpectedReason: ErrUsernameIsRequired,
			ExpectedErr:    "username is required",
		},
		{
			Name:           "ShouldErrorWhenUserDetailsNil",
			Provider:       &newUserProvider{},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{Password: "apple123"},
			ExpectedReason: ErrUsernameIsRequired,
			ExpectedErr:    "username is required",
		},
		{
			Name:           "ShouldErrorWhenUsernameEmpty",
			Provider:       &newUserProvider{},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{}, Password: "apple123"},
			ExpectedReason: ErrUsernameIsRequired,
			ExpectedErr:    "username is required",
		},
		{
			Name:           "ShouldErrorWhenUsernameInvalid",
			Provider:       &newUserProvider{},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: "jo=hn"}, Password: "apple123"},
			ExpectedReason: ErrUsernameInvalid,
			ExpectedErr:    "username is invalid",
		},
		{
			Name:           "ShouldErrorWhenUsernameSingleDot",
			Provider:       &newUserProvider{},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: "."}, Password: "apple123"},
			ExpectedReason: ErrUsernameInvalid,
			ExpectedErr:    "username is invalid",
		},
		{
			Name:           "ShouldErrorWhenUsernameDoubleDot",
			Provider:       &newUserProvider{},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: ".."}, Password: "apple123"},
			ExpectedReason: ErrUsernameInvalid,
			ExpectedErr:    "username is invalid",
		},
		{
			Name:           "ShouldErrorWhenPasswordEmpty",
			Provider:       &newUserProvider{},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			ExpectedReason: ErrPasswordIsRequired,
			ExpectedErr:    "password is required",
		},
		{
			Name:           "ShouldErrorWhenDisplayNameInvalid",
			Provider:       &newUserProvider{},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", DisplayName: "John\tSmith"}, Password: "apple123"},
			ExpectedReason: ErrDisplayNameInvalid,
			ExpectedErr:    "display name is invalid",
		},
		{
			Name:           "ShouldErrorWhenGroupNameInvalidForFileProvider",
			Provider:       &FileUserProvider{},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins", " padded"}}, Password: "apple123"},
			ExpectedReason: ErrGroupNameInvalid,
			ExpectedGroup:  " padded",
			ExpectedErr:    "group name is invalid: ' padded'",
		},
		{
			Name:           "ShouldSkipGroupLookupForFileProvider",
			Provider:       &FileUserProvider{},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}, Password: "apple123"},
			ExpectedReason: ErrUserDataValidationFailed,
			ExpectedErr:    "user data validation failed: user management is not configured for this provider",
		},
		{
			Name:           "ShouldNotApplyGroupRuleForGroupManagementProvider",
			Provider:       &newUserProvider{groups: []string{"admins"}},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{" padded"}}, Password: "apple123"},
			ExpectedReason: ErrGroupNotFound,
			ExpectedErr:    "group not found: ' padded'",
		},
		{
			Name:           "ShouldErrorWhenEmailInvalid",
			Provider:       &newUserProvider{},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"not-an-email"}}, Password: "apple123"},
			ExpectedReason: ErrEmailInvalid,
			ExpectedErr:    "email address is invalid",
		},
		{
			Name:           "ShouldErrorWhenMultipleEmails",
			Provider:       &newUserProvider{},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com", "alt@example.com"}}, Password: "apple123"},
			ExpectedReason: ErrEmailMultiple,
			ExpectedErr:    "only one email address is allowed",
		},
		{
			Name:           "ShouldReportEmailBeforeMissingGroup",
			Provider:       &newUserProvider{groups: []string{"admins"}},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{"not-an-email"}, Groups: []string{"ghost"}}, Password: "apple123"},
			ExpectedReason: ErrEmailInvalid,
			ExpectedErr:    "email address is invalid",
		},
		{
			Name:           "ShouldReportDisplayNameBeforeGroupName",
			Provider:       &FileUserProvider{},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", DisplayName: "John\tSmith", Groups: []string{" padded"}}, Password: "apple123"},
			ExpectedReason: ErrDisplayNameInvalid,
			ExpectedErr:    "display name is invalid",
		},
		{
			Name:           "ShouldErrorWhenGroupsCannotBeListed",
			Provider:       &newUserProvider{listErr: errors.New("backend down")},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Groups: []string{"admins"}}, Password: "apple123"},
			ExpectedReason: ErrGroupLookupFailed,
			ExpectedErr:    "group lookup failed: backend down",
		},
		{
			Name:           "ShouldErrorWhenProviderRejectsUserData",
			Provider:       &newUserProvider{validateErr: errors.New("missing required attribute family_name")},
			Policy:         &newUserPolicy{},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Password: "apple123"},
			ExpectedReason: ErrUserDataValidationFailed,
			ExpectedErr:    "user data validation failed: missing required attribute family_name",
		},
		{
			Name:           "ShouldErrorWhenPasswordPolicyFails",
			Provider:       &newUserProvider{},
			Policy:         &newUserPolicy{err: errors.New("too short")},
			Details:        &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Password: "apple123"},
			ExpectedReason: ErrPasswordWeak,
			ExpectedErr:    "your supplied password does not meet the password policy requirements: too short",
		},
		{
			Name:     "ShouldBuildMinimalUser",
			Provider: &newUserProvider{},
			Policy:   &newUserPolicy{},
			Details:  &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, Password: "apple123", LastLoggedIn: &time.Time{}, HasTOTP: true},
			Expected: &UserDetailsExtended{UserDetails: &UserDetails{Username: "john", Emails: []string{}, Groups: []string{}}, Password: "apple123"},
		},
		{
			Name:     "ShouldBuildFullUser",
			Provider: &newUserProvider{groups: []string{"admins", "dev"}},
			Policy:   &newUserPolicy{},
			Details: &UserDetailsExtended{
				UserDetails:    &UserDetails{Username: "john", DisplayName: "John Smith", Emails: []string{"john@example.com"}, Groups: []string{"admins", "dev"}},
				Password:       "apple123",
				GivenName:      "John",
				FamilyName:     "Smith",
				MiddleName:     "Jacob",
				CommonName:     "John Smith",
				Nickname:       "Johnny",
				Profile:        profile,
				Picture:        profile,
				Website:        profile,
				Gender:         "male",
				Birthdate:      "1990-01-01",
				ZoneInfo:       "Australia/Melbourne",
				Locale:         &locale,
				PhoneNumber:    "+61 400 000 000",
				PhoneExtension: "123",
				Address:        &UserDetailsAddress{StreetAddress: "1 Street", Locality: "Melbourne", Region: "VIC", PostalCode: "3000", Country: "AU"},
				Extra:          map[string]any{"count": 1.5},
			},
			Expected: &UserDetailsExtended{
				UserDetails:    &UserDetails{Username: "john", DisplayName: "John Smith", Emails: []string{"john@example.com"}, Groups: []string{"admins", "dev"}},
				Password:       "apple123",
				GivenName:      "John",
				FamilyName:     "Smith",
				MiddleName:     "Jacob",
				CommonName:     "John Smith",
				Nickname:       "Johnny",
				Profile:        profile,
				Picture:        profile,
				Website:        profile,
				Gender:         "male",
				Birthdate:      "1990-01-01",
				ZoneInfo:       "Australia/Melbourne",
				Locale:         &locale,
				PhoneNumber:    "+61 400 000 000",
				PhoneExtension: "123",
				Address:        &UserDetailsAddress{StreetAddress: "1 Street", Locality: "Melbourne", Region: "VIC", PostalCode: "3000", Country: "AU"},
				Extra:          map[string]any{"count": 1.5},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			actual, err := ValidateNewUser(tc.Provider, tc.Policy, tc.Details)

			if tc.ExpectedErr == "" {
				assert.NoError(t, err)
				assert.Equal(t, tc.Expected, actual)

				return
			}

			assert.EqualError(t, err, tc.ExpectedErr)
			assert.Nil(t, actual)
			assert.ErrorIs(t, err, tc.ExpectedReason)

			var nerr *NewUserError

			require.ErrorAs(t, err, &nerr)
			assert.Equal(t, tc.ExpectedReason, nerr.Reason)
			assert.Equal(t, tc.ExpectedGroup, nerr.Group)

			if nerr.Err != nil {
				assert.ErrorIs(t, err, nerr.Err)
			}
		})
	}
}

func TestParseUserAttributeURI(t *testing.T) {
	testCases := []struct {
		Name     string
		Value    string
		Expected string
		Err      string
	}{
		{Name: "ShouldParseHTTPS", Value: "https://example.com/john", Expected: "https://example.com/john"},
		{Name: "ShouldParseHTTP", Value: "http://example.com", Expected: "http://example.com"},
		{Name: "ShouldRejectRelative", Value: "/john", Err: "error occurred parsing user details for 'john': failed to parse the 'profile' attribute with value '/john': invalid URL scheme '' for the attribute"},
		{Name: "ShouldRejectFTP", Value: "ftp://example.com/john", Err: "error occurred parsing user details for 'john': failed to parse the 'profile' attribute with value 'ftp://example.com/john': invalid URL scheme 'ftp' for the attribute"},
		{Name: "ShouldRejectOpaque", Value: "https:john", Err: "error occurred parsing user details for 'john': failed to parse the 'profile' attribute with value 'https:john': the URL must have a host"},
		{Name: "ShouldRejectHostless", Value: "https:/john", Err: "error occurred parsing user details for 'john': failed to parse the 'profile' attribute with value 'https:/john': the URL must have a host"},
		{Name: "ShouldRejectEmptyHost", Value: "https:///john", Err: "error occurred parsing user details for 'john': failed to parse the 'profile' attribute with value 'https:///john': the URL must have a host"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			uri, err := ParseUserAttributeURI("john", AttributeProfile, tc.Value)

			if tc.Err == "" {
				require.NoError(t, err)
				assert.Equal(t, tc.Expected, uri.String())
			} else {
				assert.EqualError(t, err, tc.Err)
				assert.Nil(t, uri)
			}
		})
	}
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

type newUserProvider struct {
	UserProvider

	groups      []string
	listErr     error
	validateErr error
}

func (p *newUserProvider) ListGroups() ([]string, error) {
	return p.groups, p.listErr
}

func (p *newUserProvider) ValidateUserData(_ *UserDetailsExtended) error {
	return p.validateErr
}

type newUserPolicy struct {
	err error
}

func (p *newUserPolicy) Check(_ string) error {
	return p.err
}

type groupsUserProvider struct {
	UserProvider

	groups []string
	err    error
}

func (p *groupsUserProvider) ListGroups() ([]string, error) {
	return p.groups, p.err
}
