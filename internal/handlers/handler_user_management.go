// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/go-ldap/ldap/v3"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/storage"
	"github.com/authelia/authelia/v4/internal/templates"
	"github.com/authelia/authelia/v4/internal/utils"
)

// UserManagementAttributesResponse represents the response structure for user management field metadata.
type UserManagementAttributesResponse struct {
	RequiredFields  []string                                                  `json:"required_attributes"`
	SupportedFields map[string]authentication.UserManagementAttributeMetadata `json:"supported_attributes"`
	UsernameRule    UserManagementNameRule                                    `json:"username_rule"`
	GroupRule       UserManagementNameRule                                    `json:"group_rule"`
}

// UserManagementNameRule describes the rule a username or group name must satisfy. Pattern is an expression valid in both
// Go and JavaScript, and EmailPattern is the expression an alternative email address must satisfy if it is present.
type UserManagementNameRule struct {
	Pattern      string `json:"pattern"`
	EmailPattern string `json:"email_pattern,omitempty"`
	MinLength    int    `json:"min_length"`
	MaxLength    int    `json:"max_length"`
}

// NewUserPOST creates a new user.
func NewUserPOST(ctx *middlewares.AutheliaCtx) {
	var (
		err            error
		newUserRequest *authentication.UserDetailsExtended
	)

	newUserRequest = &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}
	if err = ctx.ParseBody(newUserRequest); err != nil {
		ctx.Logger.WithError(err).Error("Unable to create user: unable to parse request body")

		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageInvalidRequest)

		return
	}

	if err = validatePasswordLength(newUserRequest.Password); err != nil {
		ctx.Logger.WithError(err).Debugf("Unable to create user '%s' as their password does not meet the password policy", newUserRequest.Username)
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messagePasswordWeak)

		return
	}

	var userData *authentication.UserDetailsExtended

	if userData, err = authentication.ValidateNewUser(ctx.Providers.UserProvider, ctx.Providers.PasswordPolicy, newUserRequest); err != nil {
		handleNewUserValidationError(ctx, newUserRequest, err)

		return
	}

	if err = ctx.Providers.UserProvider.AddUser(userData); err != nil {
		ctx.Logger.WithError(err).Errorf("Unable to create user '%s'", newUserRequest.Username)

		var passwordErr *authentication.SetPasswordError

		if errors.As(err, &passwordErr) && ldap.IsErrorAnyOf(passwordErr, ldap.LDAPResultConstraintViolation) {
			ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
			ctx.SetJSONError(messagePasswordWeak)

			return
		}

		if ldap.IsErrorAnyOf(err, ldap.LDAPResultEntryAlreadyExists) || errors.Is(err, authentication.ErrUserExists) {
			ctx.Response.SetStatusCode(fasthttp.StatusConflict)
			ctx.SetJSONError(messageUserAlreadyExists)

			return
		}

		if errors.Is(err, authentication.ErrUserInvalid) {
			ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
			ctx.SetJSONError(messageUserInvalid)

			return
		}

		ctx.Response.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	adminSession, _ := ctx.GetSession()

	ctx.Logger.WithFields(newAdminAuditFields(ctx, adminSession.Username, "username", newUserRequest.Username)).
		Info("User was created by admin")

	var created *authentication.UserDetailsExtended

	if created, err = ctx.Providers.UserProvider.GetUser(newUserRequest.Username); err != nil {
		ctx.Logger.WithError(err).Errorf("User '%s' was created but their canonical username could not be retrieved to create their metadata", newUserRequest.Username)
		ctx.Response.SetStatusCode(fasthttp.StatusMultiStatus)
		ctx.SetJSONWarning(messageIncompleteUserCreation)

		return
	}

	if err = ctx.Providers.StorageProvider.CreateNewUserMetadata(ctx, created.Username); err != nil {
		ctx.Logger.WithError(err).Errorf("User '%s' was created but their metadata could not be created", created.Username)
		ctx.Response.SetStatusCode(fasthttp.StatusMultiStatus)
		ctx.SetJSONWarning(messageIncompleteUserCreation)

		return
	}

	//TODO: Add user email to notify new user of their new account. Configurable.
	ctx.Response.SetStatusCode(fasthttp.StatusCreated)
	ctx.ReplyOK()
}

func handleNewUserValidationError(ctx *middlewares.AutheliaCtx, newUserRequest *authentication.UserDetailsExtended, err error) {
	var (
		nerr   *authentication.NewUserError
		reason error
	)

	if errors.As(err, &nerr) {
		reason = nerr.Reason
	}

	switch reason {
	case authentication.ErrUsernameIsRequired:
		ctx.Logger.Debug("Unable to create user: the request body did not include a username")
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageUsernameRequired)
	case authentication.ErrUsernameInvalid:
		ctx.Logger.Debugf("Unable to create user '%s': the username is invalid", newUserRequest.Username)
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageUsernameInvalid)
	case authentication.ErrPasswordIsRequired:
		ctx.Logger.Debugf("Unable to create user '%s': the request body did not include a password", newUserRequest.Username)
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messagePasswordWeak)
	case authentication.ErrDisplayNameInvalid:
		ctx.Logger.Debugf("Unable to create user '%s': the display name is invalid", newUserRequest.Username)
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageDisplayNameInvalid)
	case authentication.ErrGroupNameInvalid:
		ctx.Logger.Debugf("Unable to create user '%s': the group name '%s' is invalid", newUserRequest.Username, nerr.Group)
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageGroupNameInvalid)
	case authentication.ErrEmailInvalid:
		ctx.Logger.Debugf("Unable to add user '%s': %s", newUserRequest.GetUsername(), messageInvalidEmail)
		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageInvalidEmailAddress)
	case authentication.ErrEmailMultiple:
		ctx.Logger.Debugf("Unable to add user '%s': only one email address is allowed", newUserRequest.GetUsername())
		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageEmailMultiple)
	case authentication.ErrGroupNotFound:
		ctx.Logger.Debugf("Group validation failed: %s", nerr.Err)
		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageGroupNotFound)
	case authentication.ErrUserDataValidationFailed:
		ctx.Logger.WithError(nerr.Err).Errorf("Validation failed for new user '%s'", newUserRequest.Username)
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageOperationFailed)
	case authentication.ErrPasswordWeak:
		ctx.Logger.WithError(nerr.Err).Errorf("Unable to create user '%s' as their password does not meet the password policy", newUserRequest.Username)
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messagePasswordWeak)
	case authentication.ErrGroupLookupFailed:
		ctx.Logger.WithError(nerr.Err).Error("Error occurred retrieving groups")
		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageOperationFailed)
	default:
		ctx.Logger.WithError(err).Errorf("Unable to create user '%s'", newUserRequest.Username)
		ctx.Response.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageOperationFailed)
	}
}

// ChangeUserPATCH updates specific fields of a user based on the provided update_mask.
//
//nolint:gocyclo
func ChangeUserPATCH(ctx *middlewares.AutheliaCtx) {
	username, ok := getPathUsername(ctx)
	if !ok {
		return
	}

	var (
		err         error
		userDetails *authentication.UserDetailsExtended
		adminUser   session.UserSession
	)

	adminUser, _ = ctx.GetSession()

	updateMask := parseUpdateMask(string(ctx.QueryArgs().Peek("update_mask")))
	if len(updateMask) == 0 {
		ctx.Logger.Debug("update_mask is required")
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageUpdateMaskInvalid)

		return
	}

	var requestBody authentication.UserDetailsExtended
	if err = ctx.ParseBody(&requestBody); err != nil {
		ctx.Logger.WithError(err).Errorf("Unable to modify user '%s': unable to parse request body", username)
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageInvalidRequest)

		return
	}

	if username == "" {
		ctx.Logger.Debug("Username is required")
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageUsernameRequired)

		return
	}

	if slices.Contains(updateMask, "password") || requestBody.Password != "" {
		ctx.Logger.Debug("Password modification not allowed via this endpoint")
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messagePasswordModifyUnsupported)

		return
	}

	if userDetails, err = ctx.Providers.UserProvider.GetUser(username); err != nil {
		if errors.Is(err, authentication.ErrUserNotFound) {
			ctx.Logger.Debugf("User '%s' not found for modification", username)
			ctx.Response.SetStatusCode(fasthttp.StatusNotFound)
			ctx.SetJSONError(messageUserNotFound)

			return
		}

		ctx.Logger.WithError(err).Errorf("Unable to retrieve user '%s' for modification", username)
		ctx.Response.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageUnableToUpdateUser)

		return
	}

	username = userDetails.Username

	if slices.Contains(updateMask, "groups") && isActingAdministrator(adminUser, userDetails.Username) &&
		!slices.Contains(requestBody.GetGroups(), ctx.Configuration.Administration.AdminGroup) {
		ctx.Logger.WithFields(map[string]any{"username": userDetails.Username}).
			Debug("Unable to remove the administrator group from the account of the administrator making the request")

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageUserSelfDemoteForbidden)

		return
	}

	if err := validateUpdateMask(updateMask, ctx.Providers.UserProvider.GetSupportedAttributes()); err != nil {
		ctx.Logger.WithError(err).Error("Invalid update_mask")
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageUpdateMaskInvalid)

		return
	}

	partialUpdate, providerMask, ok := newPartialUpdate(ctx, username, &requestBody, updateMask)
	if !ok {
		return
	}

	if err = ctx.Providers.UserProvider.ValidatePartialUpdate(partialUpdate, providerMask); err != nil {
		ctx.Logger.WithError(err).Errorf("Validation failed for user '%s'", username)
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageInvalidRequest)

		return
	}

	if err = ctx.Providers.UserProvider.UpdateUserWithMask(username, partialUpdate, providerMask); err != nil {
		ctx.Logger.WithError(err).Errorf("Error occurred updating user '%s'", username)

		if errors.Is(err, authentication.ErrGroupNotFound) {
			ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
			ctx.SetJSONError(messageGroupNotFound)

			return
		}

		if errors.Is(err, authentication.ErrUserInvalid) {
			ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
			ctx.SetJSONError(messageUserInvalid)

			return
		}

		if errors.Is(err, authentication.ErrUserNotFound) {
			ctx.Response.SetStatusCode(fasthttp.StatusNotFound)
			ctx.SetJSONError(messageUserNotFound)

			return
		}

		if errors.Is(err, authentication.ErrUserExists) {
			ctx.Response.SetStatusCode(fasthttp.StatusConflict)
			ctx.SetJSONError(messageUserAlreadyExists)

			return
		}

		ctx.Response.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageUnableToUpdateUser)

		return
	}

	fields := newAdminAuditFields(ctx, adminUser.Username, "username", username)
	fields["fields"] = strings.Join(GenerateUserChangeLogWithMask(userDetails, partialUpdate, providerMask), ",")

	ctx.Logger.WithFields(fields).Info("User was modified by admin")

	ctx.Response.SetStatusCode(fasthttp.StatusOK)
	ctx.ReplyOK()
}

// DeleteUserDELETE deletes a user.
func DeleteUserDELETE(ctx *middlewares.AutheliaCtx) {
	username, ok := getPathUsername(ctx)
	if !ok {
		return
	}

	var (
		err         error
		userDetails *authentication.UserDetailsExtended
	)

	if userDetails, err = ctx.Providers.UserProvider.GetUser(username); err != nil {
		if errors.Is(err, authentication.ErrUserNotFound) {
			ctx.Logger.Debugf("User '%s' not found for deletion", username)

			ctx.SetStatusCode(fasthttp.StatusNotFound)
			ctx.SetJSONError(messageUserNotFound)

			return
		}

		ctx.Logger.WithError(err).Errorf("Unable to retrieve specified user '%s' for deletion", username)

		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageUnableToDeleteUser)

		return
	}

	username = userDetails.Username

	userSession, _ := ctx.GetSession()

	if isActingAdministrator(userSession, username) {
		ctx.Logger.WithFields(map[string]any{"username": username}).
			Debug("Unable to delete user as it is the account of the administrator making the request")

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageUserSelfDeleteForbidden)

		return
	}

	if err = ctx.Providers.UserProvider.DeleteUser(username); err != nil {
		if errors.Is(err, authentication.ErrUserNotFound) {
			ctx.Logger.Debugf("User '%s' not found for deletion", username)

			ctx.SetStatusCode(fasthttp.StatusNotFound)
			ctx.SetJSONError(messageUserNotFound)

			return
		}

		ctx.Logger.WithError(err).Errorf("Unable to delete specified user '%s'", username)

		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageUnableToDeleteUser)

		return
	}

	fields := newAdminAuditFields(ctx, userSession.Username, "username", username)

	ctx.Logger.WithFields(fields).Info("User was deleted by admin")

	result := newUserLogout(ctx).End(ctx, username, oidc.NewLogoutScope(oidc.LogoutEventUserDeleted, oidc.LogoutFacts{}))

	logoutLogOpenIDConnectErrors(ctx, username, result.OpenIDConnect)

	if !result.CompleteOpenIDConnect() {
		err = errUserOpenIDConnectSessionsNotEnded
	}

	if err = errors.Join(
		result.Sessions,
		err,
		storage.DeleteUserData(ctx, ctx.Providers.StorageProvider, username, model.NewNullIP(ctx.RemoteIP())),
	); err != nil {
		ctx.Logger.WithError(err).WithFields(fields).Error("User was deleted but some of their data could not be removed")

		ctx.SetStatusCode(fasthttp.StatusMultiStatus)
		ctx.SetJSONWarning(messageIncompleteUserDeletion)

		return
	}

	ctx.Response.SetStatusCode(fasthttp.StatusOK)
	ctx.ReplyOK()
}

// AdminChangePasswordPOST allows an administrator to change a user's password. It ignores
// authentication_backend.password_change.disable by design, ends every session of the user whose password changed, and
// refuses the account of the administrator making the request.
func AdminChangePasswordPOST(ctx *middlewares.AutheliaCtx) {
	username, ok := getPathUsername(ctx)
	if !ok {
		return
	}

	var (
		err         error
		userDetails *authentication.UserDetailsExtended
		userSession session.UserSession
	)

	if userDetails, err = ctx.Providers.UserProvider.GetUser(username); err != nil {
		if errors.Is(err, authentication.ErrUserNotFound) {
			ctx.Logger.Debugf("User '%s' not found for password change", username)

			ctx.SetStatusCode(fasthttp.StatusNotFound)
			ctx.SetJSONError(messageUserNotFound)

			return
		}

		ctx.Logger.WithError(err).Errorf("Unable to retrieve specified user '%s' for password change", username)

		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageUnableToChangePassword)

		return
	}

	username = userDetails.Username

	userSession, _ = ctx.GetSession()

	if isActingAdministrator(userSession, username) {
		ctx.Logger.WithFields(map[string]any{"username": username}).
			Debug("Unable to change password for user as it is the account of the administrator making the request")

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageUserSelfPasswordChangeForbidden)

		return
	}

	var changePasswordRequestBody struct {
		Password         string `json:"password"`
		LogoutEverywhere bool   `json:"logout_everywhere"`
	}

	if err = ctx.ParseBody(&changePasswordRequestBody); err != nil {
		ctx.Logger.WithError(err).
			WithFields(map[string]any{"username": username}).
			Error("Unable to change password for user: unable to parse request body")
		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageInvalidRequest)

		return
	}

	if changePasswordRequestBody.Password == "" {
		ctx.Logger.WithFields(map[string]any{"username": username}).
			Debug("Unable to change password for user as the request body did not include a password")
		ctx.SetJSONError(messagePasswordWeak)
		ctx.SetStatusCode(http.StatusBadRequest)

		return
	}

	if err = validatePasswordLength(changePasswordRequestBody.Password); err != nil {
		ctx.Logger.WithError(err).
			WithFields(map[string]any{"username": username}).
			Debug("Unable to change password for user as their new password was weak or empty")
		ctx.SetJSONError(messagePasswordWeak)
		ctx.SetStatusCode(http.StatusBadRequest)

		return
	}

	if err = ctx.Providers.PasswordPolicy.Check(changePasswordRequestBody.Password); err != nil {
		ctx.Logger.WithError(err).
			WithFields(map[string]any{"username": username}).
			Debug("Unable to change password for user as their new password was weak or empty")
		ctx.SetJSONError(messagePasswordWeak)
		ctx.SetStatusCode(http.StatusBadRequest)

		return
	}

	if err = ctx.Providers.UserProvider.UpdatePassword(username, changePasswordRequestBody.Password); err != nil {
		switch {
		case utils.IsStringInSliceContains(err.Error(), ldapPasswordComplexityCodes),
			utils.IsStringInSliceContains(err.Error(), ldapPasswordComplexityErrors):
			ctx.Logger.WithError(err).
				WithFields(map[string]any{"username": username}).
				Debug("Unable to change password for user as their new password was weak or empty")
			ctx.SetJSONError(messagePasswordWeak)
			ctx.SetStatusCode(http.StatusBadRequest)
		default:
			ctx.Logger.WithError(err).
				WithFields(map[string]any{"username": username}).
				Error("Unable to change password for user for an unknown reason")
			ctx.SetJSONError(messageOperationFailed)
			ctx.SetStatusCode(http.StatusInternalServerError)
		}

		return
	}

	ctx.Logger.WithFields(newAdminAuditFields(ctx, userSession.Username, "username", username)).
		Info("User's password was changed by admin")

	recordUserPasswordChanged(ctx, username)

	complete := adminLogoutUser(ctx, userSession.Username, username, "User's password was changed", oidc.NewLogoutScope(oidc.LogoutEventAdminPasswordChange, oidc.LogoutFacts{Everywhere: changePasswordRequestBody.LogoutEverywhere}))

	userInfo := userDetails.UserDetails

	//TODO: should this email be sent? should it have a different action name? remote ip?
	data := templates.EmailEventValues{
		Title:       "Password changed successfully",
		DisplayName: userInfo.DisplayName,
		RemoteIP:    "",
		Details: map[string]any{
			"Action": "Password Change",
		},
		BodyPrefix: eventEmailActionAdminPasswordModifyPrefix,
		BodyEvent:  eventEmailActionPasswordChange,
		BodySuffix: eventEmailActionAdminPasswordModifySuffix,
	}

	addresses := userInfo.Addresses()

	if len(addresses) == 0 {
		err = fmt.Errorf("user has no email address configured")
	} else {
		ctx.Logger.WithFields(map[string]any{
			"username": username,
			"email":    addresses[0].String(),
		}).
			Debug("Sending an email to inform user that their password has changed.")

		err = ctx.Providers.Notifier.Send(ctx, addresses[0], "Password changed successfully", ctx.Providers.Templates.GetEventEmailTemplate(), data)
	}

	ctx.EmitEvent(events.NewEvent(&events.DataUserPassword{
		Type:    events.TypeAdminUserPasswordChanged,
		Subject: subjectFromDetails(username, userInfo),
		Actor:   newEventActorAdministrator(ctx, userSession.Username),
		Notification: ctx.NewNotification(err, data.Title, recipientsFromDetails(username, userInfo), &events.NotificationValues{
			BodyPrefix: data.BodyPrefix,
			BodyEvent:  data.BodyEvent,
			BodySuffix: data.BodySuffix,
			Details:    data.Details,
		}),
	}))

	if len(addresses) != 0 && err != nil {
		ctx.Logger.WithError(err).
			WithFields(map[string]any{
				"username": username,
				"email":    addresses[0].String(),
			}).
			Debug("Unable to notify user of password change")
	}

	adminChangePasswordReply(ctx, complete)
}

func adminLogoutUser(ctx *middlewares.AutheliaCtx, admin, username, event string, scope oidc.LogoutScope) (complete bool) {
	result := newUserLogout(ctx).End(ctx, username, scope)

	if result.Sessions != nil {
		ctx.Logger.WithError(result.Sessions).
			WithFields(newAdminAuditFields(ctx, admin, "username", username)).
			Errorf("%s but some of their sessions could not be destroyed", event)
	}

	logoutLogOpenIDConnectErrors(ctx, username, result.OpenIDConnect)

	if !result.CompleteOpenIDConnect() {
		ctx.Logger.WithFields(newAdminAuditFields(ctx, admin, "username", username)).
			Errorf("%s but some of their OpenID Connect sessions could not be ended", event)
	}

	logoutLogTokensError(ctx, username, result.Tokens)

	return result.Complete()
}

func adminChangePasswordReply(ctx *middlewares.AutheliaCtx, complete bool) {
	if complete {
		ctx.ReplyOK()

		return
	}

	ctx.SetStatusCode(fasthttp.StatusMultiStatus)
	ctx.SetJSONWarning(messageIncompleteUserPasswordChangeLogout)
}

// AdminLogoutUserPOST allows an administrator to end every session of a user.
func AdminLogoutUserPOST(ctx *middlewares.AutheliaCtx) {
	username, ok := getPathUsername(ctx)
	if !ok {
		return
	}

	userDetails, err := ctx.Providers.UserProvider.GetUser(username)
	if err != nil {
		if errors.Is(err, authentication.ErrUserNotFound) {
			ctx.Logger.Debugf("User '%s' not found to sign them out", username)

			ctx.SetStatusCode(fasthttp.StatusNotFound)
			ctx.SetJSONError(messageUserNotFound)

			return
		}

		ctx.Logger.WithError(err).Errorf("Unable to retrieve specified user '%s' to sign them out", username)

		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	username = userDetails.Username

	userSession, _ := ctx.GetSession()

	if isActingAdministrator(userSession, username) {
		ctx.Logger.WithFields(newAdminAuditFields(ctx, userSession.Username, "username", username)).
			Debug("Unable to sign out user as it is the account of the administrator making the request")

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageUserSelfLogoutForbidden)

		return
	}

	var body bodyPOSTUserSessionsLogout

	if err = ctx.ParseBody(&body); err != nil {
		ctx.Logger.WithError(err).
			WithFields(newAdminAuditFields(ctx, userSession.Username, "username", username)).
			Error("Unable to sign out user: unable to parse request body")

		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageInvalidRequest)

		return
	}

	if !adminLogoutUser(ctx, userSession.Username, username, "User was signed out by admin", oidc.NewLogoutScope(oidc.LogoutEventAdmin, oidc.LogoutFacts{Everywhere: body.LogoutEverywhere})) {
		ctx.SetStatusCode(fasthttp.StatusMultiStatus)
		ctx.SetJSONWarning(messageIncompleteUserLogout)

		return
	}

	fields := newAdminAuditFields(ctx, userSession.Username, "username", username)
	fields["everywhere"] = body.LogoutEverywhere

	ctx.Logger.WithFields(fields).Info("User was signed out by admin")

	ctx.ReplyOK()
}

// AdminResetPasswordPOST allows an administrator to reset a user's password and notify them by email.
func AdminResetPasswordPOST(ctx *middlewares.AutheliaCtx) {
	username, ok := getPathUsername(ctx)
	if !ok {
		return
	}

	var (
		err         error
		userInfo    *authentication.UserDetailsExtended
		userSession session.UserSession
	)

	if userInfo, err = ctx.Providers.UserProvider.GetUser(username); err != nil {
		if errors.Is(err, authentication.ErrUserNotFound) {
			ctx.Logger.Debugf("User '%s' not found for password reset", username)

			ctx.SetStatusCode(fasthttp.StatusNotFound)
			ctx.SetJSONError(messageUserNotFound)

			return
		}

		ctx.Logger.WithError(err).Errorf("Unable to retrieve specified user '%s' for password reset", username)

		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageUnableToSendPasswordResetEmail)

		return
	}

	userSession, _ = ctx.GetSession()

	if isActingAdministrator(userSession, userInfo.Username) {
		ctx.Logger.WithFields(newAdminAuditFields(ctx, userSession.Username, "username", userInfo.Username)).
			Debug("Unable to reset password for user as it is the account of the administrator making the request")

		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageUserSelfResetForbidden)

		return
	}

	if len(userInfo.Emails) == 0 {
		ctx.Logger.WithFields(newAdminAuditFields(ctx, userSession.Username, "username", userInfo.Username)).
			Debug("Unable to reset password for user as they have no email address")

		ctx.SetStatusCode(fasthttp.StatusConflict)
		ctx.SetJSONError(messageUserNoEmail)

		return
	}

	var userIdentity = &session.Identity{
		Username:    userInfo.Username,
		Email:       userInfo.Emails[0],
		Emails:      userInfo.Emails,
		DisplayName: userInfo.DisplayName,
	}

	var ivArgs = middlewares.IdentityVerificationStartArgs{
		MailTitle:               "Reset your password",
		MailButtonContent:       "Reset",
		MailButtonRevokeContent: "Revoke",
		TargetEndpoint:          "/reset-password/step2",
		RevokeEndpoint:          "/revoke/reset-password",
		ActionClaim:             ActionAdminResetPassword,
		Actor:                   new(newEventActorAdministrator(ctx, userSession.Username)),
		IdentityRetrieverFunc:   nil,
	}

	if err = middlewares.MintTokenAndSendPasswordResetEmail(ctx, ivArgs, userIdentity); err != nil {
		ctx.Logger.WithError(err).WithFields(newAdminAuditFields(ctx, userSession.Username, "username", userInfo.Username)).Errorf("unable to send reset password email")

		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageUnableToSendPasswordResetEmail)

		return
	}

	ctx.Logger.WithFields(newAdminAuditFields(ctx, userSession.Username, "username", userInfo.Username)).
		Info("User's password reset was initiated by admin")

	ctx.ReplyOK()
}

// UserManagementAttributesGET returns the field metadata for user management operations.
func UserManagementAttributesGET(ctx *middlewares.AutheliaCtx) {
	response := UserManagementAttributesResponse{
		RequiredFields:  ctx.Providers.UserProvider.GetRequiredAttributes(),
		SupportedFields: ctx.Providers.UserProvider.GetSupportedAttributes(),
		UsernameRule: UserManagementNameRule{
			Pattern:      utils.UsernamePattern,
			EmailPattern: utils.UsernameEmailPattern,
			MinLength:    utils.NameMinLength,
			MaxLength:    utils.NameMaxLength,
		},
		GroupRule: UserManagementNameRule{
			Pattern:   utils.GroupPattern,
			MinLength: utils.NameMinLength,
			MaxLength: utils.NameMaxLength,
		},
	}

	_ = ctx.SetJSONBody(response)

	ctx.SetStatusCode(fasthttp.StatusOK)
}

func parseUpdateMask(value string) (updateMask []string) {
	for field := range strings.SplitSeq(value, ",") {
		if field = strings.TrimSpace(field); field != "" && !slices.Contains(updateMask, field) {
			updateMask = append(updateMask, field)
		}
	}

	return updateMask
}

func validateUpdateMask(updateMask []string, supportedFields map[string]authentication.UserManagementAttributeMetadata) error {
	for _, field := range updateMask {
		if attribute, ok := authentication.LookupUserAttribute(field); ok && !attribute.Maskable {
			return fmt.Errorf("field '%s' is not a modifiable field", field)
		}

		if _, exists := supportedFields[field]; !exists {
			return fmt.Errorf("field '%s' is not a valid or modifiable field. Supported fields: %s",
				field, strings.Join(getMaskableFields(supportedFields), ", "))
		}
	}

	return nil
}

func getMaskableFields(supportedFields map[string]authentication.UserManagementAttributeMetadata) (fields []string) {
	for _, field := range slices.Sorted(maps.Keys(supportedFields)) {
		if attribute, ok := authentication.LookupUserAttribute(field); !ok || attribute.Maskable {
			fields = append(fields, field)
		}
	}

	return fields
}

func newPartialUpdate(ctx *middlewares.AutheliaCtx, username string, body *authentication.UserDetailsExtended, updateMask []string) (partial *authentication.UserDetailsExtended, providerMask []string, ok bool) {
	required := ctx.Providers.UserProvider.GetRequiredAttributes()

	partial = &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{Username: username}}
	providerMask = make([]string, 0, len(updateMask))

	for _, field := range updateMask {
		if isRequiredUpdateMaskFieldEmpty(body, field, required) {
			ctx.Logger.Debugf("Unable to modify user '%s': the required attribute '%s' can't be cleared", username, field)
			ctx.SetStatusCode(fasthttp.StatusBadRequest)
			ctx.SetJSONError(messageUserAttributeRequired)

			return nil, nil, false
		}

		if !validateUpdateMaskFieldValue(ctx, username, body, field) {
			return nil, nil, false
		}

		providerMask = append(providerMask, applyUpdateMaskField(partial, body, field))
	}

	return partial, providerMask, true
}

func isRequiredUpdateMaskFieldEmpty(body *authentication.UserDetailsExtended, field string, required []string) bool {
	if name, ok := strings.CutPrefix(field, authentication.PrefixAttributeExtra); ok {
		_, standard := authentication.LookupUserAttribute(name)

		return utils.IsEmptyValue(body.GetExtra()[name]) && (slices.Contains(required, field) || (!standard && slices.Contains(required, name)))
	}

	attribute, ok := authentication.LookupUserAttribute(field)

	return ok && attribute.Value != nil && attribute.Value(body) == "" &&
		(field == authentication.AttributeDisplayName || field == authentication.AttributeMail || slices.Contains(required, field))
}

func validateUpdateMaskFieldValue(ctx *middlewares.AutheliaCtx, username string, body *authentication.UserDetailsExtended, field string) bool {
	switch field {
	case authentication.AttributeDisplayName:
		if !utils.ValidatePrintableUnicodeString(body.GetDisplayName()) {
			ctx.Logger.Debugf("Unable to modify user '%s': the display name is invalid", username)
			ctx.SetStatusCode(fasthttp.StatusBadRequest)
			ctx.SetJSONError(messageDisplayNameInvalid)

			return false
		}
	case authentication.AttributeMail:
		emails := body.GetEmails()

		if len(emails) > 1 {
			ctx.Logger.Debugf("Unable to modify user '%s': only one email address is supported", username)
			ctx.SetStatusCode(fasthttp.StatusBadRequest)
			ctx.SetJSONError(messageEmailMultiple)

			return false
		}

		if !utils.ValidateEmailString(emails[0]) {
			ctx.Logger.Debugf("Unable to modify user '%s': %s", username, messageInvalidEmail)
			ctx.SetStatusCode(fasthttp.StatusBadRequest)
			ctx.SetJSONError(messageInvalidEmailAddress)

			return false
		}
	case authentication.AttributeGroups:
		return validateUpdateMaskGroups(ctx, username, body.GetGroups())
	}

	return true
}

func validateUpdateMaskGroups(ctx *middlewares.AutheliaCtx, username string, groups []string) bool {
	if !authentication.SupportsGroupManagement(ctx.Providers.UserProvider) {
		if valid, group := utils.ValidateGroups(groups); !valid {
			ctx.Logger.Debugf("Unable to modify user '%s': the group name '%s' is invalid", username, group)
			ctx.SetStatusCode(fasthttp.StatusBadRequest)
			ctx.SetJSONError(messageGroupNameInvalid)

			return false
		}
	}

	if err := authentication.ValidateGroupsExist(ctx.Providers.UserProvider, groups); err != nil {
		if errors.Is(err, authentication.ErrGroupNotFound) {
			ctx.Logger.Debugf("Group validation failed: %s", err)
			ctx.SetStatusCode(fasthttp.StatusBadRequest)
			ctx.SetJSONError(messageGroupNotFound)

			return false
		}

		ctx.Logger.WithError(err).Error("Error occurred retrieving groups")
		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageOperationFailed)

		return false
	}

	return true
}

//nolint:gocyclo
func applyUpdateMaskField(partial, body *authentication.UserDetailsExtended, field string) string {
	if name, ok := strings.CutPrefix(field, authentication.PrefixAttributeExtra); ok {
		value := body.GetExtra()[name]
		if value == nil {
			value = ""
		}

		if partial.Extra == nil {
			partial.Extra = map[string]any{}
		}

		partial.Extra[name] = value

		return field
	}

	if attribute, _ := authentication.LookupUserAttribute(field); attribute.Address {
		if partial.Address == nil {
			partial.Address = &authentication.UserDetailsAddress{}
		}

		switch field {
		case authentication.AttributeAddressStreetAddress:
			partial.Address.StreetAddress = body.GetStreetAddress()
		case authentication.AttributeAddressLocality:
			partial.Address.Locality = body.GetLocality()
		case authentication.AttributeAddressRegion:
			partial.Address.Region = body.GetRegion()
		case authentication.AttributeAddressPostalCode:
			partial.Address.PostalCode = body.GetPostalCode()
		case authentication.AttributeAddressCountry:
			partial.Address.Country = body.GetCountry()
		}

		return authentication.PrefixAttributeAddress + field
	}

	switch field {
	case authentication.AttributeDisplayName:
		partial.DisplayName = body.GetDisplayName()
	case authentication.AttributeMail:
		partial.Emails = body.GetEmails()
	case authentication.AttributeGroups:
		if partial.Groups = body.GetGroups(); partial.Groups == nil {
			partial.Groups = []string{}
		}
	case authentication.AttributeGivenName:
		partial.GivenName = body.GivenName
	case authentication.AttributeFamilyName:
		partial.FamilyName = body.FamilyName
	case authentication.AttributeMiddleName:
		partial.MiddleName = body.MiddleName
	case authentication.AttributeNickname:
		partial.Nickname = body.Nickname
	case authentication.AttributeProfile:
		partial.Profile = body.Profile
	case authentication.AttributePicture:
		partial.Picture = body.Picture
	case authentication.AttributeWebsite:
		partial.Website = body.Website
	case authentication.AttributeGender:
		partial.Gender = body.Gender
	case authentication.AttributeBirthdate:
		partial.Birthdate = body.Birthdate
	case authentication.AttributeZoneInfo:
		partial.ZoneInfo = body.ZoneInfo
	case authentication.AttributeLocale:
		partial.Locale = body.Locale
	case authentication.AttributePhoneNumber:
		partial.PhoneNumber = body.PhoneNumber
	case authentication.AttributePhoneExtension:
		partial.PhoneExtension = body.PhoneExtension
	}

	return field
}

func isActingAdministrator(userSession session.UserSession, username string) bool {
	return strings.EqualFold(userSession.Username, username)
}

func newEventActorAdministrator(ctx *middlewares.AutheliaCtx, username string) events.Actor {
	subject := events.Subject{Username: username}

	if details, err := ctx.Providers.UserProvider.GetDetailsCached(username); err == nil && details != nil {
		subject.DisplayName, subject.Emails = details.DisplayName, details.Emails
	} else {
		ctx.Logger.WithError(err).Debugf("Unable to look up the details of administrator '%s' for the webhook event actor", username)
	}

	return events.NewActorAdministrator(subject, ctx.RemoteIP().String())
}
