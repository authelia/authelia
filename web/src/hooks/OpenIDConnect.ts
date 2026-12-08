// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { UserCode } from "@constants/SearchParams";
import { usePortalSearch } from "@hooks/QueryParam";

export function useUserCode() {
    return usePortalSearch()[UserCode];
}
