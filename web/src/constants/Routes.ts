// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

export const IndexRoute: string = "/";
export const AuthenticatedRoute: string = "/authenticated";
export const ExternalIdentityLinkRoute: string = "/external-identity/link";

export const SecondFactorRoute: string = "/2fa";
export const SecondFactorPasswordSubRoute: string = "/password";
export const SecondFactorWebAuthnSubRoute: string = "/webauthn";
export const SecondFactorTOTPSubRoute: string = "/one-time-password";
export const SecondFactorPushSubRoute: string = "/push-notification";
export const SecondFactorAppSubRoute: string = "/app";

export const ResetPasswordStep1Route: string = "/reset-password/step1";
export const ResetPasswordStep2Route: string = "/reset-password/step2";
export const LogoutRoute: string = "/logout";
export const ErrorRoute: string = "/error";

export const SettingsRoute: string = "/settings";
export const SettingsTwoFactorAuthenticationSubRoute: string = "/two-factor-authentication";
export const SettingsExternalIdentitySubRoute: string = "/external-identity";
export const SettingsUserManagementSubRoute: string = "/users";
export const SettingsGroupManagementSubRoute: string = "/groups";
export const RevokeOneTimeCodeRoute: string = "/revoke/one-time-code";
export const RevokeResetPasswordRoute: string = "/revoke/reset-password";
export const SecuritySubRoute: string = "/security";

export const ConsentRoute: string = "/consent";
export const ConsentCompletionSubRoute: string = "/completion";
export const ConsentOpenIDSubRoute: string = "/openid";
export const ConsentDecisionSubRoute: string = "/decision";
export const ConsentOpenIDDeviceAuthorizationSubRoute: string = "/device-authorization";
