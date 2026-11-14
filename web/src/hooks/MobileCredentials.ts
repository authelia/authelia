// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useQuery } from "@tanstack/react-query";

import { getMobileCredentials } from "@services/MobileCredential";

export function useMobileCredentials(enabled: boolean = true) {
    return useQuery({ enabled, queryFn: getMobileCredentials, queryKey: ["user", "mobile", "credentials"] });
}
