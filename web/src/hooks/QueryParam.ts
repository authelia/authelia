// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useSearch } from "@tanstack/react-router";

import { PortalSearch } from "@root/router/Search";

export function usePortalSearch(): PortalSearch {
    return useSearch({ strict: false });
}

export function useQueryParam(queryParam: string) {
    const value = usePortalSearch()[queryParam];

    return value !== "" ? value : undefined;
}
