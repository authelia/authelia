// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { SecondFactorMethod } from "@models/Methods";

export interface Administration {
    user_management: boolean;
    group_management: boolean;
}

export interface UserInfo {
    display_name: string;
    emails: string[];
    disabled?: boolean;
    last_logged_in?: string;
    last_password_change?: string;
    user_created_at?: string;
    method: SecondFactorMethod;
    has_webauthn: boolean;
    has_totp: boolean;
    has_duo: boolean;
    has_recovery_codes?: boolean;
    low_recovery_codes?: boolean;
    settings_require_second_factor?: boolean;
    administration?: Administration;
}
