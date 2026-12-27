// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

// ErrorMessage is a user facing API error with a stable machine readable code and a human readable message.
type ErrorMessage struct {
	Code    string
	Message string
}

// Error messages returned in KO responses.
var (
	ErrorMessageOperationFailed                 = ErrorMessage{Code: "operation_failed", Message: "Operation failed."}
	ErrorMessageAuthenticationFailed            = ErrorMessage{Code: "authentication_failed", Message: "Authentication failed. Check your credentials."}
	ErrorMessageMFAValidationFailed             = ErrorMessage{Code: "mfa_validation_failed", Message: "Authentication failed, please retry later."}
	ErrorMessageRateLimited                     = ErrorMessage{Code: "rate_limited", Message: "Too Many Requests"}
	ErrorMessagePasswordPolicy                  = ErrorMessage{Code: "password_policy", Message: "Your supplied password does not meet the password policy requirements."}
	ErrorMessagePasswordBackendComplexity       = ErrorMessage{Code: "password_backend_complexity", Message: "0000052D."}
	ErrorMessagePasswordIncorrect               = ErrorMessage{Code: "password_incorrect", Message: "Incorrect Password"}
	ErrorMessagePasswordResetFailed             = ErrorMessage{Code: "password_reset_failed", Message: "Unable to reset your password."}
	ErrorMessagePasswordResetLogoutIncomplete   = ErrorMessage{Code: "password_reset_logout_incomplete", Message: "The password has been reset but other sessions may still be signed in."}
	ErrorMessagePasswordResetOfflineRetained    = ErrorMessage{Code: "password_reset_offline_access_retained", Message: "The password has been reset and other sessions have been signed out but applications may still have offline access."}
	ErrorMessagePasswordChangeFailed            = ErrorMessage{Code: "password_change_failed", Message: "Unable to change your password."}
	ErrorMessagePasswordChangeLogoutIncomplete  = ErrorMessage{Code: "password_change_logout_incomplete", Message: "The password has been changed but some sessions could not be signed out."}
	ErrorMessageUserSessionsLogoutIncomplete    = ErrorMessage{Code: "user_sessions_logout_incomplete", Message: "Some sessions could not be signed out."}
	ErrorMessageTOTPOptionsFailed               = ErrorMessage{Code: "totp_options_failed", Message: "Unable to retrieve TOTP registration options."}
	ErrorMessageTOTPRegisterFailed              = ErrorMessage{Code: "totp_register_failed", Message: "Unable to set up one-time password."}
	ErrorMessageTOTPRegisterSessionDeleteFailed = ErrorMessage{Code: "totp_register_session_delete_failed", Message: "Unable to delete one-time password registration session."}
	ErrorMessageTOTPDeleteFailed                = ErrorMessage{Code: "totp_delete_failed", Message: "Unable to delete one-time password."}
	ErrorMessageTOTPConfigurationNotFound       = ErrorMessage{Code: "totp_configuration_not_found", Message: "Could not find TOTP Configuration for user."}
	ErrorMessageWebAuthnRegisterFailed          = ErrorMessage{Code: "webauthn_register_failed", Message: "Unable to register your security key."}
	ErrorMessageWebAuthnDuplicateName           = ErrorMessage{Code: "webauthn_duplicate_name", Message: "Another one of your security keys is already registered with that display name."}
	ErrorMessageIdentityTokenExpired            = ErrorMessage{Code: "identity_token_expired", Message: "The identity verification token has expired"}
	ErrorMessageIdentityTokenNotYetValid        = ErrorMessage{Code: "identity_token_not_yet_valid", Message: "The identity verification token is only valid in the future"}
	ErrorMessageIdentityTokenInvalidSignature   = ErrorMessage{Code: "identity_token_invalid_signature", Message: "The identity verification token has an invalid signature"}
	ErrorMessageIdentityTokenUsed               = ErrorMessage{Code: "identity_token_used", Message: "The identity verification token has already been used"}
	ErrorMessageInvalidRequest                  = ErrorMessage{Code: "invalid_request", Message: "The request is invalid."}
	ErrorMessageUserNotFound                    = ErrorMessage{Code: "user_not_found", Message: "User not found."}
	ErrorMessageUserAlreadyExists               = ErrorMessage{Code: "user_already_exists", Message: "User already exists."}
	ErrorMessageUserUsernameRequired            = ErrorMessage{Code: "user_username_required", Message: "Username is required."}
	ErrorMessageUserInvalid                     = ErrorMessage{Code: "user_invalid", Message: "The user details are invalid."}
	ErrorMessageUserUsernameInvalid             = ErrorMessage{Code: "user_username_invalid", Message: "The username must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, or a valid email address."}
	ErrorMessageUserDisplayNameInvalid          = ErrorMessage{Code: "user_display_name_invalid", Message: "The display name must be 1 to 100 printable characters with no line breaks or control characters."}
	ErrorMessageUserFamilyNameRequired          = ErrorMessage{Code: "user_family_name_required", Message: "Last name is required."}
	ErrorMessageUserEmailInvalid                = ErrorMessage{Code: "user_email_invalid", Message: "Invalid email address."}
	ErrorMessageUserEmailMultiple               = ErrorMessage{Code: "user_email_multiple", Message: "Only one email address is supported."}
	ErrorMessageUserAttributeRequired           = ErrorMessage{Code: "user_attribute_required", Message: "A required attribute can't be cleared."}
	ErrorMessageUserCreateIncomplete            = ErrorMessage{Code: "user_create_incomplete", Message: "The user has been created but metadata creation failed."}
	ErrorMessageUserModifyFailed                = ErrorMessage{Code: "user_modify_failed", Message: "Unable to modify specified user."}
	ErrorMessageUserDeleteFailed                = ErrorMessage{Code: "user_delete_failed", Message: "Unable to delete specified user."}
	ErrorMessageUserDeleteIncomplete            = ErrorMessage{Code: "user_delete_incomplete", Message: "The user has been deleted but some of their data could not be removed."}
	ErrorMessageUserUpdateMaskInvalid           = ErrorMessage{Code: "user_update_mask_invalid", Message: "The update mask is missing or contains an unsupported field."}
	ErrorMessageUserPasswordModifyUnsupported   = ErrorMessage{Code: "user_password_modify_unsupported", Message: "Password modification is not supported. Use the password change endpoint."}
	ErrorMessageUserPasswordLogoutIncomplete    = ErrorMessage{Code: "user_password_change_logout_incomplete", Message: "The password has been changed but some of the user's sessions could not be signed out."}
	ErrorMessageUserSelfPasswordChangeForbidden = ErrorMessage{Code: "user_self_password_change_forbidden", Message: "An administrator cannot change their own password here. Use the password change in the user settings."}
	ErrorMessageUserSelfDeleteForbidden         = ErrorMessage{Code: "user_self_delete_forbidden", Message: "An administrator cannot delete their own account."}
	ErrorMessageUserSelfDemoteForbidden         = ErrorMessage{Code: "user_self_demote_forbidden", Message: "An administrator cannot remove themselves from the administrator group."}
	ErrorMessageUserSelfResetForbidden          = ErrorMessage{Code: "user_self_reset_forbidden", Message: "An administrator cannot send themselves a password reset. Use the password change in the user settings."}
	ErrorMessageUserSelfLogoutForbidden         = ErrorMessage{Code: "user_self_logout_forbidden", Message: "An administrator cannot sign themselves out here. Use the security settings."}
	ErrorMessageUserLogoutIncomplete            = ErrorMessage{Code: "user_logout_incomplete", Message: "Some of the user's sessions could not be signed out."}
	ErrorMessageUserNoEmail                     = ErrorMessage{Code: "user_no_email", Message: "The user has no email address. Change their password directly instead."}
	ErrorMessageUserPasswordResetEmailFailed    = ErrorMessage{Code: "user_password_reset_email_failed", Message: "Unable to send password reset email."}
	ErrorMessageGroupNotFound                   = ErrorMessage{Code: "group_not_found", Message: "Group not found."}
	ErrorMessageGroupAlreadyExists              = ErrorMessage{Code: "group_already_exists", Message: "Group already exists."}
	ErrorMessageGroupNameRequired               = ErrorMessage{Code: "group_name_required", Message: "Group name is required."}
	ErrorMessageGroupNameInvalid                = ErrorMessage{Code: "group_name_invalid", Message: "The group name must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters."}
	ErrorMessageGroupProtected                  = ErrorMessage{Code: "group_protected", Message: "The administrator group cannot be deleted."}
	ErrorMessageGroupInUse                      = ErrorMessage{Code: "group_in_use", Message: "The group is referenced by an access control rule or an OpenID Connect 1.0 authorization policy and cannot be deleted."}
	ErrorMessageGroupCreateFailed               = ErrorMessage{Code: "group_create_failed", Message: "Unable to create the group."}
	ErrorMessageExternalIdentityLoginFailed     = ErrorMessage{Code: "external_identity_login_failed", Message: "Could not start the external login."}
	ErrorMessageExternalIdentityLinkFailed      = ErrorMessage{Code: "external_identity_link_failed", Message: "Unable to link the external account."}
	ErrorMessageExternalIdentityLinkNonePending = ErrorMessage{Code: "external_identity_link_none_pending", Message: "There is no external account awaiting a decision."}
	ErrorMessageExternalIdentityLinkConflict    = ErrorMessage{Code: "external_identity_link_conflict", Message: "That external account is already linked."}
	ErrorMessageExternalIdentityUnlinkFailed    = ErrorMessage{Code: "external_identity_unlink_failed", Message: "Unable to remove the external account link."}
)

// ErrorMessages is every ErrorMessage returned by the API.
var ErrorMessages = []ErrorMessage{
	ErrorMessageOperationFailed,
	ErrorMessageAuthenticationFailed,
	ErrorMessageMFAValidationFailed,
	ErrorMessageRateLimited,
	ErrorMessagePasswordPolicy,
	ErrorMessagePasswordBackendComplexity,
	ErrorMessagePasswordIncorrect,
	ErrorMessagePasswordResetFailed,
	ErrorMessagePasswordResetLogoutIncomplete,
	ErrorMessagePasswordResetOfflineRetained,
	ErrorMessagePasswordChangeFailed,
	ErrorMessagePasswordChangeLogoutIncomplete,
	ErrorMessageUserSessionsLogoutIncomplete,
	ErrorMessageTOTPOptionsFailed,
	ErrorMessageTOTPRegisterFailed,
	ErrorMessageTOTPRegisterSessionDeleteFailed,
	ErrorMessageTOTPDeleteFailed,
	ErrorMessageTOTPConfigurationNotFound,
	ErrorMessageWebAuthnRegisterFailed,
	ErrorMessageWebAuthnDuplicateName,
	ErrorMessageIdentityTokenExpired,
	ErrorMessageIdentityTokenNotYetValid,
	ErrorMessageIdentityTokenInvalidSignature,
	ErrorMessageIdentityTokenUsed,
	ErrorMessageInvalidRequest,
	ErrorMessageUserNotFound,
	ErrorMessageUserAlreadyExists,
	ErrorMessageUserUsernameRequired,
	ErrorMessageUserInvalid,
	ErrorMessageUserUsernameInvalid,
	ErrorMessageUserDisplayNameInvalid,
	ErrorMessageUserFamilyNameRequired,
	ErrorMessageUserEmailInvalid,
	ErrorMessageUserEmailMultiple,
	ErrorMessageUserAttributeRequired,
	ErrorMessageUserCreateIncomplete,
	ErrorMessageUserModifyFailed,
	ErrorMessageUserDeleteFailed,
	ErrorMessageUserDeleteIncomplete,
	ErrorMessageUserUpdateMaskInvalid,
	ErrorMessageUserPasswordModifyUnsupported,
	ErrorMessageUserPasswordLogoutIncomplete,
	ErrorMessageUserSelfPasswordChangeForbidden,
	ErrorMessageUserSelfDeleteForbidden,
	ErrorMessageUserSelfDemoteForbidden,
	ErrorMessageUserSelfResetForbidden,
	ErrorMessageUserSelfLogoutForbidden,
	ErrorMessageUserLogoutIncomplete,
	ErrorMessageUserNoEmail,
	ErrorMessageUserPasswordResetEmailFailed,
	ErrorMessageGroupNotFound,
	ErrorMessageGroupAlreadyExists,
	ErrorMessageGroupNameRequired,
	ErrorMessageGroupNameInvalid,
	ErrorMessageGroupProtected,
	ErrorMessageGroupInUse,
	ErrorMessageGroupCreateFailed,
	ErrorMessageExternalIdentityLoginFailed,
	ErrorMessageExternalIdentityLinkFailed,
	ErrorMessageExternalIdentityLinkNonePending,
	ErrorMessageExternalIdentityLinkConflict,
	ErrorMessageExternalIdentityUnlinkFailed,
}
