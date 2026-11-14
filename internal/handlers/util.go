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
	eventLogCategoryMobileCredential   = "Authelia app"        //nolint:gosec // This is a log category, not a credential.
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

func validatePasswordLength(passwords ...string) (err error) {
	for _, password := range passwords {
		if len(password) > passwordMaxLength {
			return fmt.Errorf("password exceeds the maximum length of %d bytes", passwordMaxLength)
		}
	}

	return nil
}

// GenerateUserChangeLogWithMask returns the names, in the API vocabulary, of the fields in the provider update mask
// which differ between the old and new user details. It never returns the values of the fields.
func GenerateUserChangeLogWithMask(oldUser, newUser *authentication.UserDetailsExtended, providerMask []string) (changed []string) {
	changed = []string{}

	if oldUser == nil || newUser == nil {
		return changed
	}

	for _, field := range providerMask {
		name := strings.TrimPrefix(field, authentication.PrefixAttributeAddress)

		if userFieldChanged(oldUser, newUser, name) {
			changed = append(changed, name)
		}
	}

	return changed
}

func userFieldChanged(oldUser, newUser *authentication.UserDetailsExtended, name string) bool {
	if key, ok := strings.CutPrefix(name, authentication.PrefixAttributeExtra); ok {
		oldValue, newValue := oldUser.GetExtra()[key], newUser.GetExtra()[key]

		if utils.IsEmptyValue(oldValue) && utils.IsEmptyValue(newValue) {
			return false
		}

		return !reflect.DeepEqual(oldValue, newValue)
	}

	switch name {
	case authentication.AttributeGroups:
		return !slices.Equal(oldUser.GetGroups(), newUser.GetGroups())
	case authentication.AttributeMail:
		return !slices.Equal(oldUser.GetEmails(), newUser.GetEmails())
	}

	attribute, ok := authentication.LookupUserAttribute(name)

	return ok && attribute.Value != nil && attribute.Value(oldUser) != attribute.Value(newUser)
}

func newAdminAuditFields(ctx *middlewares.AutheliaCtx, admin, key, value string) map[string]any {
	return map[string]any{"admin": admin, key: value, "remote_ip": ctx.RemoteIP().String()}
}

func recordUserSignIn(ctx *middlewares.AutheliaCtx, username string) {
	if !ctx.Configuration.Administration.Enabled {
		return
	}

	if err := ctx.Providers.StorageProvider.UpdateUserSignInDateByUsername(ctx, username, ctx.GetClock().Now()); err != nil {
		ctx.GetLogger().WithError(err).Errorf("failed to update user sign in date for user '%s'", username)
	}
}

func recordUserPasswordChanged(ctx *middlewares.AutheliaCtx, username string) {
	if !ctx.Configuration.Administration.Enabled {
		return
	}

	if err := ctx.Providers.StorageProvider.UpdatePasswordChangedDateByUsername(ctx, username, ctx.GetClock().Now()); err != nil {
		ctx.GetLogger().WithError(err).Errorf("failed to update user password changed date for user '%s'", username)
	}
}
