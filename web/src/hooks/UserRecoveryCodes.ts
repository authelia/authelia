// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useMutation, useQuery } from "@tanstack/react-query";

import { generateRecoveryCodes, getRecoveryCodesStatus } from "@services/UserRecoveryCodes";

export function useRecoveryCodesStatus() {
    return useQuery({ queryFn: getRecoveryCodesStatus, queryKey: ["user", "recovery-codes"] });
}

export function useGenerateRecoveryCodes() {
    return useMutation({ mutationFn: generateRecoveryCodes });
}
