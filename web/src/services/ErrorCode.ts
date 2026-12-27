// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { isAxiosError } from "axios";

import { ServiceError } from "@services/ServiceError";

export type ErrorCode =
    | "authentication_failed"
    | "external_identity_link_conflict"
    | "external_identity_link_failed"
    | "external_identity_link_none_pending"
    | "external_identity_login_failed"
    | "external_identity_unlink_failed"
    | "group_already_exists"
    | "group_create_failed"
    | "group_in_use"
    | "group_name_invalid"
    | "group_name_required"
    | "group_not_found"
    | "group_protected"
    | "identity_token_expired"
    | "identity_token_invalid_signature"
    | "identity_token_not_yet_valid"
    | "identity_token_used"
    | "invalid_request"
    | "mfa_validation_failed"
    | "operation_failed"
    | "password_backend_complexity"
    | "password_change_failed"
    | "password_change_logout_incomplete"
    | "password_incorrect"
    | "password_policy"
    | "password_reset_failed"
    | "password_reset_logout_incomplete"
    | "password_reset_offline_access_retained"
    | "rate_limited"
    | "totp_configuration_not_found"
    | "totp_delete_failed"
    | "totp_options_failed"
    | "totp_register_failed"
    | "totp_register_session_delete_failed"
    | "user_already_exists"
    | "user_attribute_required"
    | "user_create_incomplete"
    | "user_delete_failed"
    | "user_delete_incomplete"
    | "user_display_name_invalid"
    | "user_email_invalid"
    | "user_email_multiple"
    | "user_family_name_required"
    | "user_invalid"
    | "user_logout_incomplete"
    | "user_modify_failed"
    | "user_no_email"
    | "user_not_found"
    | "user_password_change_logout_incomplete"
    | "user_password_modify_unsupported"
    | "user_password_reset_email_failed"
    | "user_self_delete_forbidden"
    | "user_self_demote_forbidden"
    | "user_self_logout_forbidden"
    | "user_self_password_change_forbidden"
    | "user_self_reset_forbidden"
    | "user_sessions_logout_incomplete"
    | "user_update_mask_invalid"
    | "user_username_invalid"
    | "user_username_required"
    | "webauthn_duplicate_name"
    | "webauthn_register_failed";

export const ErrorCodeTranslationKeys: Record<ErrorCode, string> = {
    authentication_failed: "Authentication failed, check your credentials",
    external_identity_link_conflict: "That external account is already linked",
    external_identity_link_failed: "Unable to link the external account",
    external_identity_link_none_pending: "There is no external account awaiting a decision",
    external_identity_login_failed: "Could not start the external login",
    external_identity_unlink_failed: "Unable to remove the external account link",
    group_already_exists: "Group already exists",
    group_create_failed: "Unable to create the group",
    group_in_use:
        "The group is referenced by an access control rule or an OpenID Connect authorization policy and cannot be deleted",
    group_name_invalid:
        "The group name must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters",
    group_name_required: "Group name is required",
    group_not_found: "Group not found",
    group_protected: "The administrator group cannot be deleted",
    identity_token_expired: "The identity verification token has expired",
    identity_token_invalid_signature: "The identity verification token has an invalid signature",
    identity_token_not_yet_valid: "The identity verification token is only valid in the future",
    identity_token_used: "The identity verification token has already been used",
    invalid_request: "The request is invalid",
    mfa_validation_failed: "Authentication failed, please retry later",
    operation_failed: "Operation failed",
    password_backend_complexity: "Your supplied password does not meet the password policy requirements",
    password_change_failed: "Unable to change your password",
    password_change_logout_incomplete:
        "The password has been changed but some of your other sessions could not be signed out, and you are still signed in on this device",
    password_incorrect: "Incorrect password",
    password_policy: "Your supplied password does not meet the password policy requirements",
    password_reset_failed: "Unable to reset your password",
    password_reset_logout_incomplete: "The password has been reset but you may still be signed in on other devices",
    password_reset_offline_access_retained:
        "The password has been reset but applications which can stay signed in while you are away still have access",
    rate_limited: "You have made too many requests",
    totp_configuration_not_found: "Could not find the One-Time Password configuration",
    totp_delete_failed: "Unable to delete the One-Time Password",
    totp_options_failed: "Unable to retrieve the One-Time Password registration options",
    totp_register_failed: "Unable to set up the One-Time Password",
    totp_register_session_delete_failed: "Unable to delete the One-Time Password registration session",
    user_already_exists: "User already exists",
    user_attribute_required: "A required attribute cannot be cleared",
    user_create_incomplete: "The user has been created but metadata creation failed",
    user_delete_failed: "Unable to delete the user",
    user_delete_incomplete: "The user has been deleted but some of their data could not be removed",
    user_display_name_invalid:
        "The display name must be 1 to 100 printable characters with no line breaks or control characters",
    user_email_invalid: "Invalid email address",
    user_email_multiple: "Only one email address is supported",
    user_family_name_required: "Last name is required",
    user_invalid: "The user details are invalid",
    user_logout_incomplete: "Some of the user's sessions could not be signed out",
    user_modify_failed: "Unable to modify the user",
    user_no_email: "The user has no email address, change their password directly instead",
    user_not_found: "User not found",
    user_password_change_logout_incomplete:
        "The password has been changed but some of the user's sessions could not be signed out",
    user_password_modify_unsupported: "Password modification is not supported by this endpoint",
    user_password_reset_email_failed: "Unable to send the password reset email",
    user_self_delete_forbidden: "An administrator cannot delete their own account",
    user_self_demote_forbidden: "An administrator cannot remove themselves from the administrator group",
    user_self_logout_forbidden: "An administrator cannot sign themselves out here, use the security settings",
    user_self_password_change_forbidden:
        "An administrator cannot change their own password here, use the password change in the user settings",
    user_self_reset_forbidden:
        "An administrator cannot send themselves a password reset, use the password change in the user settings",
    user_sessions_logout_incomplete: "Some of your other sessions could not be signed out",
    user_update_mask_invalid: "The update mask is missing or contains an unsupported field",
    user_username_invalid:
        "The username must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, or a valid email address",
    user_username_required: "Username is required",
    webauthn_duplicate_name: "Another one of your security keys is already registered with that display name",
    webauthn_register_failed: "Unable to register your security key",
};

export function isErrorCode(code: unknown): code is ErrorCode {
    return typeof code === "string" && Object.keys(ErrorCodeTranslationKeys).includes(code);
}

export interface Translate {
    (key: string): string;
    (key: string, options: Record<string, unknown>): string;
}

export function translateErrorCode(translate: Translate, code: string | undefined, fallback: string): string {
    if (!isErrorCode(code)) {
        return fallback;
    }

    return translate(ErrorCodeTranslationKeys[code], { ns: "portal" });
}

export function getErrorCode(err: unknown): string | undefined {
    if (err instanceof ServiceError) {
        return err.code;
    }

    if (isAxiosError<{ code?: string }>(err)) {
        return err.response?.data?.code;
    }

    return undefined;
}
