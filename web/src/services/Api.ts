// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { AxiosResponse } from "axios";

import { ErrorCode } from "@services/ErrorCode";
import { getBasePath } from "@utils/BasePath";

const basePath = getBasePath();

export const OpenIDConnectConsentPath = basePath + "/api/oidc/consent";
export const OpenIDConnectConsentUserCodePath = basePath + "/api/oidc/consent/user-code";
export const OpenIDConnectDeviceAuthorizationPath = basePath + "/api/oidc/device-authorization";

export const FirstFactorPath = basePath + "/api/firstfactor";
export const FirstFactorPasskeyPath = basePath + "/api/firstfactor/passkey";
export const FirstFactorExternalIdentityPath = basePath + "/api/firstfactor/external-identity";
export const FirstFactorPasskeyConditionalPath = basePath + "/api/firstfactor/passkey/conditional";
export const FirstFactorReauthenticatePath = basePath + "/api/firstfactor/reauthenticate";

export const TOTPRegistrationPath = basePath + "/api/secondfactor/totp/register";
export const TOTPConfigurationPath = basePath + "/api/secondfactor/totp";

export const WebAuthnRegistrationPath = basePath + "/api/secondfactor/webauthn/credential/register";
export const WebAuthnAssertionPath = basePath + "/api/secondfactor/webauthn";
export const WebAuthnCredentialsPath = basePath + "/api/secondfactor/webauthn/credentials";
export const WebAuthnCredentialPath = basePath + "/api/secondfactor/webauthn/credential";

export const InitiateDuoDeviceSelectionPath = basePath + "/api/secondfactor/duo_devices";
export const CompleteDuoDeviceSelectionPath = basePath + "/api/secondfactor/duo_device";

export const RecoveryCodesStatusPath = basePath + "/api/secondfactor/recovery-codes";
export const RecoveryCodesGeneratePath = basePath + "/api/secondfactor/recovery-codes/generate";
export const CompleteRecoveryCodeSignInPath = basePath + "/api/secondfactor/recovery-code";
export const MobileCredentialSignInPath = basePath + "/api/secondfactor/app";
export const MobileCredentialSignInStatusPath = basePath + "/api/secondfactor/app/status";
export const MobileCredentialRegistrationPath = basePath + "/api/secondfactor/app/registration";
export const MobileCredentialsPath = basePath + "/api/secondfactor/app/devices";

export const CompletePushNotificationSignInPath = basePath + "/api/secondfactor/duo";
export const CompleteTOTPSignInPath = basePath + "/api/secondfactor/totp";
export const CompletePasswordSignInPath = basePath + "/api/secondfactor/password";

export const InitiateResetPasswordPath = basePath + "/api/reset-password/identity/start";
export const CompleteResetPasswordPath = basePath + "/api/reset-password/identity/finish";

export const ChangePasswordPath = basePath + "/api/change-password";

export const ResetPasswordPath = basePath + "/api/reset-password";
export const ChecksSafeRedirectionPath = basePath + "/api/checks/safe-redirection";

export const LogoutPath = basePath + "/api/logout";
export const StatePath = basePath + "/api/state";
export const UserInfoPath = basePath + "/api/user/info";
export const UserInfo2FAMethodPath = basePath + "/api/user/info/2fa_method";
export const UserSessionElevationPath = basePath + "/api/user/session/elevation";
export const UserSessionsLogoutPath = basePath + "/api/user/sessions/logout";
export const UserExternalIdentityLinksPath = basePath + "/api/user/identity/links";
export const UserExternalIdentityLinkPath = basePath + "/api/user/identity/link";
export const UserExternalIdentityLinkPendingPath = basePath + "/api/user/identity/link/pending";

export const ConfigurationPath = basePath + "/api/configuration";
export const PasswordPolicyConfigurationPath = basePath + "/api/configuration/password-policy";

export const LocaleInformationPath = basePath + "/locales";

export const AdminUserRestPath = basePath + "/api/admin/users";
export const AdminChangePasswordRestSubPath = "/password/change";
export const AdminSendResetPasswordEmailRestSubPath = "/password/reset";
export const AdminSignOutRestSubPath = "/sessions/logout";
export const AdminGroupRestPath = basePath + "/api/admin/groups";
export const AdminUserAttributeMetadataPath = basePath + "/api/admin/user-fields";
export const AdminSessionElevationPath = basePath + "/api/admin/session/elevation";

export interface AuthenticationErrorResponse extends ErrorResponse {
    authentication: boolean;
    elevation: boolean;
}

export interface ErrorResponse {
    status: "KO";
    code?: ErrorCode;
    message: string;
}

export interface Response<T> extends OKResponse {
    data: T;
}

export interface OptionalDataResponse<T> extends OKResponse {
    data?: T;
}

export interface OKResponse {
    status: "OK";
}

export interface WarningResponse extends OKResponse {
    code?: ErrorCode;
    message?: string;
}

export type AuthenticationResponse<T> = AuthenticationErrorResponse | Response<T>;
export type AuthenticationOKResponse = AuthenticationErrorResponse | OKResponse;
export type OptionalDataServiceResponse<T> = ErrorResponse | OptionalDataResponse<T>;
export type ServiceResponse<T> = ErrorResponse | Response<T>;

function toErrorResponse<T>(resp: AxiosResponse<ServiceResponse<T>>): ErrorResponse | undefined {
    if (resp.data && "status" in resp.data && resp.data["status"] === "KO") {
        return resp.data;
    }

    return undefined;
}

export function toData<T>(resp: AxiosResponse<ServiceResponse<T>>): T | undefined {
    if (resp.data && "status" in resp.data && resp.data["status"] === "OK") {
        return resp.data.data;
    }

    return undefined;
}

function hasError(err: ErrorResponse | undefined) {
    if (err?.status === "KO") {
        return { code: err.code, errored: true, message: err.message };
    }

    return { errored: false, message: null };
}

export function hasServiceError<T>(resp: AxiosResponse<ServiceResponse<T>>) {
    const errResp = toErrorResponse(resp);

    return hasError(errResp);
}

export function validateStatusAuthentication(status: number) {
    return (status >= 200 && status < 300) || status === 401 || status === 403;
}

export function validateStatusOneTimeCode(status: number) {
    return status === 401 || status === 403 || (status >= 200 && status < 400);
}

export function validateStatusWebAuthnCreation(status: number) {
    return status < 300 || status === 409;
}
