// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { SecondFactorMethod } from "@models/Methods";

export interface Configuration {
    mobile_credential_enabled?: boolean;
    mobile_credential_registration: boolean;
    mobile_credential_nonce_modes?: string[];
    available_methods: Set<SecondFactorMethod>;
    password_change_disabled: boolean;
    password_reset_disabled: boolean;
    recovery_codes_disabled: boolean;
}

export interface SecuritySettingsConfiguration {
    disable: boolean;
}
