// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ChecksSafeRedirectionPath } from "@services/Api";
import { PostWithOptionalResponse } from "@services/Client";
import { AuthenticationLevel } from "@services/State";

export type RequiredLevel = "bypass" | "deny" | "one_factor" | "two_factor";

interface SafeRedirectionResponse {
    ok: boolean;
    required_level?: RequiredLevel;
}

export async function checkSafeRedirection(uri: string) {
    return PostWithOptionalResponse<SafeRedirectionResponse>(ChecksSafeRedirectionPath, { uri });
}

export function isRequiredLevelMet(required: RequiredLevel | undefined, level: AuthenticationLevel): boolean {
    switch (required) {
        case "bypass":
            return true;
        case "one_factor":
            return level >= AuthenticationLevel.OneFactor;
        case "two_factor":
            return level >= AuthenticationLevel.TwoFactor;
        default:
            return false;
    }
}
