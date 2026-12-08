// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useQuery } from "@tanstack/react-query";

import {
    getUserInfoTOTPConfiguration,
    getUserInfoTOTPConfigurationOptional,
} from "@services/UserInfoTOTPConfiguration";

export function useUserInfoTOTPConfiguration(enabled: boolean = true) {
    return useQuery({ enabled, queryFn: getUserInfoTOTPConfiguration, queryKey: ["user", "totp", "required"] });
}

export function useUserInfoTOTPConfigurationOptional(enabled: boolean = true) {
    return useQuery({ enabled, queryFn: getUserInfoTOTPConfigurationOptional, queryKey: ["user", "totp", "optional"] });
}
