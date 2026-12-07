// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { Identifier, IdentityToken } from "@constants/SearchParams";
import { usePortalSearch } from "@hooks/QueryParam";

export function useID(): string | undefined {
    return usePortalSearch()[Identifier];
}

export function useToken(): string | undefined {
    return usePortalSearch()[IdentityToken];
}
