// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/templates"
	"github.com/authelia/authelia/v4/internal/utils"
)

const (
	eventLogKeyAction      = "Action"
	eventLogKeyCategory    = "Category"
	eventLogKeyDescription = "Description"

	eventEmailAction2FABody  = "Second Factor Method"
	eventLogAction2FAAdded   = "Second Factor Method Added"
	eventLogAction2FARemoved = "Second Factor Method Removed"

	eventEmailAction2FAPrefix        = "a"
	eventEmailAction2FAAddedSuffix   = "was added to your account."
	eventEmailAction2FARemovedSuffix = "was removed from your account."

	eventEmailActionPasswordModifyPrefix = "your"
	eventEmailActionPasswordReset        = "Password Reset"
	eventEmailActionPasswordChange       = "Password Change"
	eventEmailActionPasswordModifySuffix = "was successful."

	eventEmailActionAdminPasswordModifyPrefix = "an admin completed a"
	eventEmailActionAdminPasswordModifySuffix = "for your account."

	eventLogActionPasswordResetFailure = "Password reset was unsuccessful"

	eventEmailReasonPasswordPolicy   = "was unsuccessful because the new password does not meet the password policy."
	eventEmailReasonPasswordBackend  = "was unsuccessful because the new password does not meet the requirements of the authentication backend."
	eventEmailReasonPasswordReuse    = "was unsuccessful because the new password must be different to the password currently set on your account and any previously used passwords."
	eventEmailReasonPasswordTooYoung = "was unsuccessful because your password was changed too recently to be changed again."

	eventLogCategoryOneTimePassword    = "One-Time Password"
	eventLogCategoryWebAuthnCredential = "WebAuthn Credential" //nolint:gosec
)

func passwordResetFailureReason(err error) string {
	if err == nil {
		return ""
	}

	switch msg := err.Error(); {
	case utils.IsStringInSliceContains(msg, ldapPasswordReuseErrors):
		return eventEmailReasonPasswordReuse
	case utils.IsStringInSliceContains(msg, ldapPasswordTooYoungErrors):
		return eventEmailReasonPasswordTooYoung
	case utils.IsStringInSliceContains(msg, ldapPasswordComplexityCodes),
		utils.IsStringInSliceContains(msg, ldapPasswordComplexityErrors):
		return eventEmailReasonPasswordBackend
	default:
		return ""
	}
}

type emailEventBody struct {
	Prefix string
	Body   string
	Suffix string
}

func ctxLogEventPasswordResetFailure(ctx *middlewares.AutheliaCtx, username, reason string) {
	if reason == "" {
		return
	}

	ctxLogEvent(ctx, username, eventLogActionPasswordResetFailure, emailEventBody{
		Prefix: eventEmailActionPasswordModifyPrefix,
		Body:   eventEmailActionPasswordReset,
		Suffix: reason,
	}, map[string]any{eventLogKeyAction: eventEmailActionPasswordReset})
}

func ctxLogEvent(ctx *middlewares.AutheliaCtx, username, description string, body emailEventBody, eventDetails map[string]any) {
	var (
		details *authentication.UserDetails
		err     error
	)

	ctx.Logger.Debugf("Getting user details for notification")

	if details, err = ctx.Providers.UserProvider.GetDetailsCached(username); err != nil {
		ctx.Logger.WithError(err).Errorf("Error occurred looking up user details for user '%s' while attempting to alert them of an important event", username)
		return
	}

	if len(details.Emails) == 0 {
		ctx.Logger.WithError(fmt.Errorf("no email address was found for user")).Errorf("Error occurred looking up user details for user '%s' while attempting to alert them of an important event", username)
		return
	}

	data := templates.EmailEventValues{
		Title:       description,
		DisplayName: details.DisplayName,
		RemoteIP:    ctx.RemoteIP().String(),
		Details:     eventDetails,
		BodyPrefix:  body.Prefix,
		BodyEvent:   body.Body,
		BodySuffix:  body.Suffix,
	}

	ctx.Logger.Debugf("Getting user addresses for notification")

	addresses := details.Addresses()

	ctx.Logger.Debugf("Sending an email to user %s (%s) to inform them of an important event.", username, addresses[0].String())

	if err = ctx.Providers.Notifier.Send(ctx, addresses[0], description, ctx.Providers.Templates.GetEventEmailTemplate(), data); err != nil {
		ctx.Logger.WithError(err).Errorf("Error occurred sending notification to user '%s' while attempting to alert them of an important event", username)
		return
	}
}

func ctxNotifyEvent(ctx *middlewares.AutheliaCtx, username, description string, body emailEventBody, eventDetails map[string]any) error {
	details, err := ctx.Providers.UserProvider.GetDetails(username)
	if err != nil {
		return fmt.Errorf("failed to look up user details: %w", err)
	}

	if len(details.Emails) == 0 {
		return errors.New("user has no email address")
	}

	data := templates.EmailEventValues{
		Title:       description,
		DisplayName: details.DisplayName,
		RemoteIP:    ctx.RemoteIP().String(),
		Details:     eventDetails,
		BodyPrefix:  body.Prefix,
		BodyEvent:   body.Body,
		BodySuffix:  body.Suffix,
	}

	addresses := details.Addresses()

	if err = ctx.Providers.Notifier.Send(ctx, addresses[0], description, ctx.Providers.Templates.GetEventEmailTemplate(), data); err != nil {
		return fmt.Errorf("failed to send notification: %w", err)
	}

	return nil
}

func redactEmail(email string) string {
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return ""
	}

	localRunes := []rune(parts[0])
	domain := parts[1]

	if len(localRunes) <= 2 {
		return strings.Repeat("*", len(localRunes)) + "@" + domain
	}

	first := string(localRunes[0])
	last := string(localRunes[len(localRunes)-1])
	middle := strings.Repeat("*", len(localRunes)-2)

	return first + middle + last + "@" + domain
}

func isRegulatorSkippedErr(err error) bool {
	var e *authentication.PoolErr

	if errors.As(err, &e) {
		return e.IsDeadlineError()
	}

	return false
}

// MergeUserDetailsWithInfoMany merges the storage-backed model.UserInfo into each corresponding authentication.UserDetailsExtended.
func MergeUserDetailsWithInfoMany(userDetails []authentication.UserDetailsExtended, userInfoList []model.UserInfo) []authentication.UserDetailsExtended {
	userInfoMap := make(map[string]model.UserInfo)
	for _, info := range userInfoList {
		userInfoMap[info.Username] = info
	}

	result := make([]authentication.UserDetailsExtended, 0, len(userDetails))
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
func MergeUserDetailsWithInfo(userDetails *authentication.UserDetailsExtended, userInfo model.UserInfo) *authentication.UserDetailsExtended {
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

// UserIsAdmin returns true if the user is a member of the configured administration group.
func UserIsAdmin(ctx *middlewares.AutheliaCtx, username string) bool {
	details, err := ctx.GetUserProvider().GetDetailsCached(username)
	if err != nil || details == nil {
		ctx.Logger.WithError(err).Errorf("Error occurred loading user details for user '%s' while checking admin group membership", username)

		return false
	}

	return slices.Contains(details.Groups, ctx.Configuration.Administration.AdminGroup)
}

// GenerateUserChangeLogWithMask creates a log of changes between old and new user details, but only for fields specified in the update mask.
//
//nolint:gocyclo
func GenerateUserChangeLogWithMask(oldUser, newUser *authentication.UserDetailsExtended, updateMask []string) map[string]interface{} {
	//TODO: refactor to handle arbitrary fields.
	changes := make(map[string]interface{})

	if oldUser == nil || newUser == nil {
		return changes
	}

	maskSet := make(map[string]bool)
	for _, field := range updateMask {
		maskSet[field] = true
	}

	inMask := func(field string) bool {
		if maskSet[field] {
			return true
		}

		if strings.Contains(field, ".") {
			parent := field[:strings.LastIndex(field, ".")]
			if maskSet[parent] {
				return true
			}
		}

		return false
	}

	if inMask("display_name") && oldUser.GetDisplayName() != newUser.GetDisplayName() {
		changes["display_name"] = map[string]interface{}{
			"from": oldUser.GetDisplayName(),
			"to":   newUser.GetDisplayName(),
		}
	}

	if inMask("given_name") && oldUser.GivenName != newUser.GivenName {
		changes["given_name"] = map[string]interface{}{
			"from": oldUser.GivenName,
			"to":   newUser.GivenName,
		}
	}

	if inMask("family_name") && oldUser.FamilyName != newUser.FamilyName {
		changes["family_name"] = map[string]interface{}{
			"from": oldUser.FamilyName,
			"to":   newUser.FamilyName,
		}
	}

	if inMask("middle_name") && oldUser.MiddleName != newUser.MiddleName {
		changes["middle_name"] = map[string]interface{}{
			"from": oldUser.MiddleName,
			"to":   newUser.MiddleName,
		}
	}

	if inMask("full_name") && oldUser.CommonName != newUser.CommonName {
		changes["full_name"] = map[string]interface{}{
			"from": oldUser.CommonName,
			"to":   newUser.CommonName,
		}
	}

	if inMask("nickname") && oldUser.Nickname != newUser.Nickname {
		changes["nickname"] = map[string]interface{}{
			"from": oldUser.Nickname,
			"to":   newUser.Nickname,
		}
	}

	if inMask("gender") && oldUser.Gender != newUser.Gender {
		changes["gender"] = map[string]interface{}{
			"from": oldUser.Gender,
			"to":   newUser.Gender,
		}
	}

	if inMask("birthdate") && oldUser.Birthdate != newUser.Birthdate {
		changes["birthdate"] = map[string]interface{}{
			"from": oldUser.Birthdate,
			"to":   newUser.Birthdate,
		}
	}

	if inMask("zoneinfo") && oldUser.ZoneInfo != newUser.ZoneInfo {
		changes["zoneinfo"] = map[string]interface{}{
			"from": oldUser.ZoneInfo,
			"to":   newUser.ZoneInfo,
		}
	}

	if inMask("phone_number") && oldUser.PhoneNumber != newUser.PhoneNumber {
		changes["phone_number"] = map[string]interface{}{
			"from": oldUser.PhoneNumber,
			"to":   newUser.PhoneNumber,
		}
	}

	if inMask("phone_extension") && oldUser.PhoneExtension != newUser.PhoneExtension {
		changes["phone_extension"] = map[string]interface{}{
			"from": oldUser.PhoneExtension,
			"to":   newUser.PhoneExtension,
		}
	}

	if inMask("locale") && oldUser.GetLocale() != newUser.GetLocale() {
		changes["locale"] = map[string]interface{}{
			"from": oldUser.GetLocale(),
			"to":   newUser.GetLocale(),
		}
	}

	if inMask("profile") && oldUser.GetProfile() != newUser.GetProfile() {
		changes["profile"] = map[string]interface{}{
			"from": oldUser.GetProfile(),
			"to":   newUser.GetProfile(),
		}
	}

	if inMask("picture") && oldUser.GetPicture() != newUser.GetPicture() {
		changes["picture"] = map[string]interface{}{
			"from": oldUser.GetPicture(),
			"to":   newUser.GetPicture(),
		}
	}

	if inMask("website") && oldUser.GetWebsite() != newUser.GetWebsite() {
		changes["website"] = map[string]interface{}{
			"from": oldUser.GetWebsite(),
			"to":   newUser.GetWebsite(),
		}
	}

	if inMask("emails") && !reflect.DeepEqual(oldUser.GetEmails(), newUser.GetEmails()) {
		changes["emails"] = map[string]interface{}{
			"from": oldUser.GetEmails(),
			"to":   newUser.GetEmails(),
		}
	}

	if inMask("groups") && !reflect.DeepEqual(oldUser.GetGroups(), newUser.GetGroups()) {
		changes["groups"] = map[string]interface{}{
			"from": oldUser.GetGroups(),
			"to":   newUser.GetGroups(),
		}
	}

	if inMask("address") || inMask("address.street_address") || inMask("address.locality") ||
		inMask("address.region") || inMask("address.postal_code") || inMask("address.country") {
		addressChanges := make(map[string]map[string]interface{})

		oldAddr := oldUser.Address
		newAddr := newUser.Address

		//nolint:gocritic
		if oldAddr == nil && newAddr != nil {
			changes["address"] = map[string]interface{}{
				"from": nil,
				"to":   newAddr,
			}
		} else if oldAddr != nil && newAddr == nil {
			changes["address"] = map[string]interface{}{
				"from": oldAddr,
				"to":   nil,
			}
		} else if oldAddr != nil && newAddr != nil {
			if (inMask("address") || inMask("address.street_address")) &&
				oldAddr.StreetAddress != newAddr.StreetAddress {
				addressChanges["street_address"] = map[string]interface{}{
					"from": oldAddr.StreetAddress,
					"to":   newAddr.StreetAddress,
				}
			}

			if (inMask("address") || inMask("address.locality")) &&
				oldAddr.Locality != newAddr.Locality {
				addressChanges["locality"] = map[string]interface{}{
					"from": oldAddr.Locality,
					"to":   newAddr.Locality,
				}
			}

			if (inMask("address") || inMask("address.region")) &&
				oldAddr.Region != newAddr.Region {
				addressChanges["region"] = map[string]interface{}{
					"from": oldAddr.Region,
					"to":   newAddr.Region,
				}
			}

			if (inMask("address") || inMask("address.postal_code")) &&
				oldAddr.PostalCode != newAddr.PostalCode {
				addressChanges["postal_code"] = map[string]interface{}{
					"from": oldAddr.PostalCode,
					"to":   newAddr.PostalCode,
				}
			}

			if (inMask("address") || inMask("address.country")) &&
				oldAddr.Country != newAddr.Country {
				addressChanges["country"] = map[string]interface{}{
					"from": oldAddr.Country,
					"to":   newAddr.Country,
				}
			}

			if len(addressChanges) > 0 {
				changes["address"] = addressChanges
			}
		}
	}

	if inMask("extra") {
		extraChanges := make(map[string]interface{})

		for key, newVal := range newUser.Extra {
			if oldVal, exists := oldUser.Extra[key]; !exists || !reflect.DeepEqual(oldVal, newVal) {
				extraChanges[key] = map[string]interface{}{
					"from": oldUser.Extra[key],
					"to":   newVal,
				}
			}
		}

		for key := range oldUser.Extra {
			if _, exists := newUser.Extra[key]; !exists {
				extraChanges[key] = map[string]interface{}{
					"from": oldUser.Extra[key],
					"to":   nil,
				}
			}
		}

		if len(extraChanges) > 0 {
			changes["extra"] = extraChanges
		}
	}

	return changes
}
