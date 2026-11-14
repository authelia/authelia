// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

export const IndexRoute = "/";
export const AuthenticatedRoute = "/authenticated";
export const ExternalIdentityLinkRoute = "/external-identity/link";

export const SecondFactorRoute = "/2fa";
export const SecondFactorPasswordSubRoute = "/password";
export const SecondFactorWebAuthnSubRoute = "/webauthn";
export const SecondFactorTOTPSubRoute = "/one-time-password";
export const SecondFactorPushSubRoute = "/push-notification";
export const SecondFactorAppSubRoute = "/app";

export const ResetPasswordStep1Route: string = "/reset-password/step1";
export const ResetPasswordStep2Route: string = "/reset-password/step2";
export const LogoutRoute = "/logout";
export const ErrorRoute = "/error";

export const SettingsRoute = "/settings";
export const SettingsTwoFactorAuthenticationSubRoute = "/two-factor-authentication";
export const SettingsExternalIdentitySubRoute = "/external-identity";
export const SettingsUserManagementSubRoute = "/users";
export const SettingsGroupManagementSubRoute = "/groups";
export const RevokeOneTimeCodeRoute = "/revoke/one-time-code";
export const RevokeResetPasswordRoute = "/revoke/reset-password";
export const SecuritySubRoute = "/security";

export const ConsentRoute = "/consent";
export const ConsentCompletionSubRoute = "/completion";
export const ConsentOpenIDSubRoute = "/openid";
export const ConsentDecisionSubRoute = "/decision";
export const ConsentOpenIDDeviceAuthorizationSubRoute = "/device-authorization";
