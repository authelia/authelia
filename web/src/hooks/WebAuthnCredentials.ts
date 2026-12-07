// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useQuery } from "@tanstack/react-query";

import { getUserWebAuthnCredentials } from "@services/UserWebAuthnCredentials";

export function useUserWebAuthnCredentials(enabled: boolean = true) {
    return useQuery({ enabled, queryFn: getUserWebAuthnCredentials, queryKey: ["user", "webauthn", "credentials"] });
}
