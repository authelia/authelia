// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { SecondFactorMethod } from "@models/Methods";
import { Administration, UserInfo } from "@models/UserInfo";
import { UserInfo2FAMethodPath, UserInfoPath } from "@services/Api";
import { Get, Post, PostWithOptionalResponse } from "@services/Client";
import { Translate } from "@services/ErrorCode";

export type Method2FA = "mobile_app" | "mobile_push" | "totp" | "webauthn";

export interface UserInfoPayload {
    display_name: string;
    emails: string[];
    disabled?: boolean;
    last_logged_in?: string;
    password_change_required?: boolean;
    last_password_change?: string;
    logout_required?: boolean;
    user_created_at?: string;
    method: Method2FA;
    has_webauthn: boolean;
    has_totp: boolean;
    has_duo: boolean;
    administration?: Administration;
    has_mobile_app: boolean;
}

export interface MethodPreferencePayload {
    method: Method2FA;
}

export function isMethod2FA(method: string) {
    return ["mobile_app", "mobile_push", "totp", "webauthn"].includes(method);
}

export function toSecondFactorMethod(method: Method2FA): SecondFactorMethod {
    switch (method) {
        case "totp":
            return SecondFactorMethod.TOTP;
        case "webauthn":
            return SecondFactorMethod.WebAuthn;
        case "mobile_push":
            return SecondFactorMethod.MobilePush;
        case "mobile_app":
            return SecondFactorMethod.MobileApp;
    }
}

export function toSecondFactorMethodOptional(method: Method2FA | string | undefined): SecondFactorMethod | undefined {
    if (!method) {
        return undefined;
    }

    switch (method) {
        case "totp":
            return SecondFactorMethod.TOTP;
        case "webauthn":
            return SecondFactorMethod.WebAuthn;
        case "mobile_push":
            return SecondFactorMethod.MobilePush;
        default:
            return undefined;
    }
}

export function toMethod2FA(method: SecondFactorMethod): Method2FA {
    switch (method) {
        case SecondFactorMethod.TOTP:
            return "totp";
        case SecondFactorMethod.WebAuthn:
            return "webauthn";
        case SecondFactorMethod.MobilePush:
            return "mobile_push";
        case SecondFactorMethod.MobileApp:
            return "mobile_app";
    }
}

export function to2FAString(method: SecondFactorMethod, translate: Translate): string {
    switch (method) {
        case SecondFactorMethod.TOTP:
            return translate("TOTP");
        case SecondFactorMethod.WebAuthn:
            return translate("WebAuthn");
        case SecondFactorMethod.MobilePush:
            return translate("Mobile Push");
        case SecondFactorMethod.MobileApp:
            return translate("Authelia app");
    }
}

export async function postUserInfo(): Promise<UserInfo> {
    const res = await Post<UserInfoPayload>(UserInfoPath);
    return { ...res, method: toSecondFactorMethod(res.method) };
}

export async function getUserInfo(): Promise<UserInfo> {
    const res = await Get<UserInfoPayload>(UserInfoPath);
    return { ...res, method: toSecondFactorMethod(res.method) };
}

export function setPreferred2FAMethod(method: SecondFactorMethod) {
    return PostWithOptionalResponse(UserInfo2FAMethodPath, { method: toMethod2FA(method) } as MethodPreferencePayload);
}
