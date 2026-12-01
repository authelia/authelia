// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { Configuration } from "@models/Configuration";
import { ConfigurationPath } from "@services/Api";
import { Get } from "@services/Client";
import { Method2FA, toSecondFactorMethod } from "@services/UserInfo";

interface ConfigurationPayload {
    mobile_credential_registration?: boolean;
    mobile_credential_nonce_modes?: string[];
    available_methods: Method2FA[];
    password_change_disabled: boolean;
    password_reset_disabled: boolean;
    recovery_codes_disabled: boolean;
}

export async function getConfiguration(): Promise<Configuration> {
    const config = await Get<ConfigurationPayload>(ConfigurationPath);
    return {
        ...config,
        available_methods: new Set(config.available_methods.map(toSecondFactorMethod)),
        mobile_credential_nonce_modes: config.mobile_credential_nonce_modes ?? ["number"],
        mobile_credential_registration: config.mobile_credential_registration ?? false,
        password_change_disabled: config.password_change_disabled,
        password_reset_disabled: config.password_reset_disabled,
    };
}
