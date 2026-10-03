// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/mocks"
)

func TestRedactEmail(t *testing.T) {
	testCases := []struct {
		testName string
		input    string
		expected string
	}{
		{"ShouldRedactEmail", "james.dean@authelia.com", "j********n@authelia.com"},
		{"ShouldRedactShortEmail", "me@authelia.com", "**@authelia.com"},
		{"ShouldRedactInvalidEmail", "invalidEmail.com", ""},
		{"ShouldRedactUnicode", "søren@example.com", "s***n@example.com"},
		{"ShouldReturnUnicodeInRedactedEmail", "øpenme@example.com", "ø****e@example.com"},
	}
	for _, tc := range testCases {
		t.Run(tc.testName, func(t *testing.T) {
			require.Equal(t, tc.expected, redactEmail(tc.input))
		})
	}
}

func TestValidatePasswordLength(t *testing.T) {
	testCases := []struct {
		Name     string
		Have     []string
		Expected string
	}{
		{"ShouldPassNone", nil, ""},
		{"ShouldPassEmpty", []string{""}, ""},
		{"ShouldPassMaximum", []string{strings.Repeat("a", passwordMaxLength)}, ""},
		{"ShouldPassMaximumMultiByte", []string{strings.Repeat("é", passwordMaxLength/2)}, ""},
		{"ShouldPassMultipleMaximum", []string{"abc", strings.Repeat("a", passwordMaxLength)}, ""},
		{"ShouldFailExceedsMaximum", []string{strings.Repeat("a", passwordMaxLength+1)}, "password exceeds the maximum length of 256 bytes"},
		{"ShouldFailMultipleExceedsMaximum", []string{"abc", strings.Repeat("a", passwordMaxLength+1)}, "password exceeds the maximum length of 256 bytes"},
		{"ShouldFailExceedsMaximumMultiByte", []string{strings.Repeat("é", passwordMaxLength/2+1)}, "password exceeds the maximum length of 256 bytes"},
		{"ShouldFailExceedsMaximumMultiByteBoundary", []string{strings.Repeat("é", passwordMaxLength/2) + "a"}, "password exceeds the maximum length of 256 bytes"},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			err := validatePasswordLength(tc.Have...)

			if tc.Expected == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Expected)
			}
		})
	}
}

func TestPasswordResetFailureReason(t *testing.T) {
	testCases := []struct {
		name     string
		have     error
		expected string
	}{
		{
			"ShouldReturnNothingForNilError",
			nil,
			"",
		},
		{
			"ShouldReturnNothingForUnknownError",
			errors.New("failed to update"),
			"",
		},
		{
			"ShouldNotDiscloseBackendConnectionErrors",
			errors.New("LDAP Result Code 200 \"Network Error\": dial tcp 10.0.0.1:389: connect: connection refused"),
			"",
		},
		{
			"ShouldReturnReuseForUnchangedPassword",
			errors.New("LDAP Result Code 19 \"Constraint Violation\": Password is not being changed from existing value"),
			eventEmailReasonPasswordReuse,
		},
		{
			"ShouldReturnReuseForPasswordHistory",
			errors.New("LDAP Result Code 19 \"Constraint Violation\": Password is in history of old passwords"),
			eventEmailReasonPasswordReuse,
		},
		{
			"ShouldReturnReuseForFreeIPAPasswordHistory",
			errors.New("unable to update password. Cause: LDAP Result Code 19 \"Constraint Violation\": password in history"),
			eventEmailReasonPasswordReuse,
		},
		{
			"ShouldReturnTooYoungForOpenLDAPMinimumAge",
			errors.New("LDAP Result Code 19 \"Constraint Violation\": Password is too young to change"),
			eventEmailReasonPasswordTooYoung,
		},
		{
			"ShouldReturnTooYoungForFreeIPAMinimumAge",
			errors.New("LDAP Result Code 19 \"Constraint Violation\": within password minimum age"),
			eventEmailReasonPasswordTooYoung,
		},
		{
			"ShouldReturnBackendForQualityPolicy",
			errors.New("LDAP Result Code 19 \"Constraint Violation\": Password fails quality checking policy"),
			eventEmailReasonPasswordBackend,
		},
		{
			"ShouldReturnBackendForActiveDirectoryCode",
			errors.New("LDAP Result Code 53 \"Unwilling To Perform\": 0000052D: SvcErr: DSID-031A120C"),
			eventEmailReasonPasswordBackend,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, passwordResetFailureReason(tc.have))
		})
	}
}

func TestGenerateUserChangeLogWithMask(t *testing.T) {
	testCases := []struct {
		Name     string
		Mask     []string
		Old      *authentication.UserDetailsExtended
		New      *authentication.UserDetailsExtended
		Expected []string
	}{
		{
			Name:     "ShouldReturnEmptyWhenOldIsNil",
			Mask:     []string{"given_name"},
			Old:      nil,
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}},
			Expected: []string{},
		},
		{
			Name:     "ShouldReturnEmptyWhenNewIsNil",
			Mask:     []string{"given_name"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}},
			New:      nil,
			Expected: []string{},
		},
		{
			Name:     "ShouldLogCommonName",
			Mask:     []string{"common_name"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, CommonName: "John"},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, CommonName: "Johnny"},
			Expected: []string{"common_name"},
		},
		{
			Name:     "ShouldLogMailOnlyMask",
			Mask:     []string{"mail"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Emails: []string{"a@example.com"}}},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Emails: []string{"b@example.com"}}},
			Expected: []string{"mail"},
		},
		{
			Name:     "ShouldLogGroups",
			Mask:     []string{"groups"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Groups: []string{"a"}}},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Groups: []string{"a", "b"}}},
			Expected: []string{"groups"},
		},
		{
			Name:     "ShouldLogDisplayName",
			Mask:     []string{"display_name"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{DisplayName: "John"}},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{DisplayName: "Johnny"}},
			Expected: []string{"display_name"},
		},
		{
			Name:     "ShouldLogGivenName",
			Mask:     []string{"given_name"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, GivenName: "John"},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, GivenName: "Johnny"},
			Expected: []string{"given_name"},
		},
		{
			Name:     "ShouldLogPhoneNumber",
			Mask:     []string{"phone_number"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, PhoneNumber: "+1"},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, PhoneNumber: "+2"},
			Expected: []string{"phone_number"},
		},
		{
			Name:     "ShouldLogAddressFieldsWithAPINames",
			Mask:     []string{"address.street_address", "address.locality", "address.region", "address.postal_code", "address.country"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, Address: &authentication.UserDetailsAddress{StreetAddress: "1", Locality: "a", Region: "b", PostalCode: "c", Country: "d"}},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, Address: &authentication.UserDetailsAddress{StreetAddress: "2", Locality: "e", Region: "f", PostalCode: "g", Country: "h"}},
			Expected: []string{"street_address", "locality", "region", "postal_code", "country"},
		},
		{
			Name:     "ShouldLogAddressFieldSetFromNothing",
			Mask:     []string{"address.locality"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, Address: &authentication.UserDetailsAddress{Locality: "Paris"}},
			Expected: []string{"locality"},
		},
		{
			Name:     "ShouldLogExtraAttributeChange",
			Mask:     []string{"extra.employee_id"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, Extra: map[string]any{"employee_id": "1"}},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, Extra: map[string]any{"employee_id": "2"}},
			Expected: []string{"extra.employee_id"},
		},
		{
			Name:     "ShouldLogExtraAttributeAdded",
			Mask:     []string{"extra.employee_id"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, Extra: map[string]any{"employee_id": "2"}},
			Expected: []string{"extra.employee_id"},
		},
		{
			Name:     "ShouldNotLogExtraAttributeClearedWhenAlreadyEmpty",
			Mask:     []string{"extra.employee_id"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, Extra: map[string]any{"employee_id": ""}},
			Expected: []string{},
		},
		{
			Name:     "ShouldNotLogUnchangedFields",
			Mask:     []string{"given_name", "mail", "groups", "extra.employee_id"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Emails: []string{"a@example.com"}, Groups: []string{"g"}}, GivenName: "John", Extra: map[string]any{"employee_id": "1"}},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Emails: []string{"a@example.com"}, Groups: []string{"g"}}, GivenName: "John", Extra: map[string]any{"employee_id": "1"}},
			Expected: []string{},
		},
		{
			Name:     "ShouldNotLogFieldsOutsideTheMask",
			Mask:     []string{"given_name"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, GivenName: "John", FamilyName: "Doe"},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}, GivenName: "John", FamilyName: "Roe"},
			Expected: []string{},
		},
		{
			Name:     "ShouldNotIncludeValues",
			Mask:     []string{"given_name", "mail", "address.locality", "extra.secret"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Emails: []string{"old@example.com"}}, GivenName: "OldName", Address: &authentication.UserDetailsAddress{Locality: "OldCity"}, Extra: map[string]any{"secret": "OldSecret"}},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Emails: []string{"new@example.com"}}, GivenName: "NewName", Address: &authentication.UserDetailsAddress{Locality: "NewCity"}, Extra: map[string]any{"secret": "NewSecret"}},
			Expected: []string{"given_name", "mail", "locality", "extra.secret"},
		},
		{
			Name:     "ShouldIgnoreUnknownMaskFields",
			Mask:     []string{"unknown", "full_name", "emails"},
			Old:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Emails: []string{"a@example.com"}}},
			New:      &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Emails: []string{"b@example.com"}}},
			Expected: []string{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, GenerateUserChangeLogWithMask(tc.Old, tc.New, tc.Mask))
		})
	}
}

func condAuthentication(mock *mocks.MockAutheliaCtx, username, eventType, stage, method, reason string) func(event *events.Event) bool {
	return func(event *events.Event) bool {
		data, ok := event.Data.(*events.DataAuthentication)
		if !ok {
			return false
		}

		return event.Type == eventType && data.Username == username &&
			data.Actor.RemoteIP == mock.Ctx.RemoteIP().String() && data.Actor.Username == username && data.Actor.Role == events.ActorRoleUser &&
			data.Stage == stage && data.Method == method && data.Reason == reason && data.ExternalIdentityProvider == ""
	}
}

func condExternalIdentity(mock *mocks.MockAutheliaCtx, provider, eventType, reason string) func(event *events.Event) bool {
	return func(event *events.Event) bool {
		data, ok := event.Data.(*events.DataAuthentication)

		return ok && event.Type == eventType && data.Username == testUsername &&
			data.Actor.RemoteIP == mock.Ctx.RemoteIP().String() && data.Actor.Username == testUsername && data.Actor.Role == events.ActorRoleUser &&
			data.Stage == events.StageFirstFactor && data.Method == events.MethodExternalIdentity &&
			data.ExternalIdentityProvider == provider && data.Reason == reason
	}
}

func expectExternalIdentitySuccess(mock *mocks.MockAutheliaCtx, provider string) {
	mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(condExternalIdentity(mock, provider, events.TypeSecurityAuthenticationSucceeded, ""))).
		Times(1)
}

func expectExternalIdentityFailure(mock *mocks.MockAutheliaCtx, provider, reason string) {
	mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(condExternalIdentity(mock, provider, events.TypeSecurityAuthenticationFailed, reason))).
		Times(1)
}

func expectAuthnSuccess(mock *mocks.MockAutheliaCtx, username, stage, method string) *gomock.Call {
	return mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(condAuthentication(mock, username, events.TypeSecurityAuthenticationSucceeded, stage, method, ""))).
		Times(1)
}

func expectAuthnFailure(mock *mocks.MockAutheliaCtx, username, stage, method, reason string) {
	mock.EventsMock.EXPECT().
		Emit(mock.Ctx, gomock.Cond(condAuthentication(mock, username, events.TypeSecurityAuthenticationFailed, stage, method, reason))).
		Times(1)
}

func condNotification(notification *events.Notification, sent bool) bool {
	if notification == nil {
		return false
	}

	if notification.Suppressed {
		return false
	}

	if sent {
		return notification.Sent && notification.Error == ""
	}

	return !notification.Sent && notification.Error != ""
}

func condUserPasswordSuppressed(eventType string) func(event *events.Event) bool {
	return func(event *events.Event) bool {
		data, ok := event.Data.(*events.DataUserPassword)
		if !ok || data.Notification == nil {
			return false
		}

		n := data.Notification

		return event.Type == eventType && n.Suppressed && !n.Sent && n.Error == "" &&
			len(n.Recipients) == 1 && n.Recipients[0].Email == testEmail && n.Values != nil
	}
}

func condUserCredential(eventType, description string, sent bool) func(event *events.Event) bool {
	return func(event *events.Event) bool {
		data, ok := event.Data.(*events.DataUserCredential)
		if !ok {
			return false
		}

		return event.Type == eventType && data.Description == description && condNotification(data.Notification, sent)
	}
}

func condUserPassword(eventType string, sent bool) func(event *events.Event) bool {
	return func(event *events.Event) bool {
		data, ok := event.Data.(*events.DataUserPassword)
		if !ok {
			return false
		}

		return event.Type == eventType && condNotification(data.Notification, sent)
	}
}

func condSessionElevation(eventType string, sent bool) func(event *events.Event) bool {
	return func(event *events.Event) bool {
		data, ok := event.Data.(*events.DataSessionElevation)
		if !ok {
			return false
		}

		if !condNotification(data.Notification, sent) {
			return false
		}

		recipients := data.Notification.Recipients

		return event.Type == eventType && data.Username == testUsername &&
			data.Actor.Username == testUsername && data.Actor.Role == events.ActorRoleUser &&
			len(recipients) == 1 && recipients[0].Email == testEmail
	}
}

func condActorAdministrator(cond func(event *events.Event) bool) func(event *events.Event) bool {
	return func(event *events.Event) bool {
		if !cond(event) {
			return false
		}

		var actor events.Actor

		switch data := event.Data.(type) {
		case *events.DataUserPassword:
			actor = data.Actor
		case *events.DataIdentityVerification:
			actor = data.Actor
		case *events.DataSessionElevation:
			actor = data.Actor
		case *events.DataUserCredential:
			actor = data.Actor
		default:
			return false
		}

		return actor.Username == "admin" && actor.Role == events.ActorRoleAdministrator && actor.RemoteIP != ""
	}
}

func condAdminIdentityVerification(sent bool) func(event *events.Event) bool {
	return condActorAdministrator(func(event *events.Event) bool {
		data, ok := event.Data.(*events.DataIdentityVerification)

		return ok && event.Type == events.TypeAdminUserIdentityVerificationStarted && data.Action == ActionAdminResetPassword &&
			condNotification(data.Notification, sent)
	})
}
