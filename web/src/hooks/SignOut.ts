// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useCallback } from "react";

import { useNavigate } from "@tanstack/react-router";

import { clearTableState } from "@components/DataTable/useTableState";
import { LogoutRoute as SignOutRoute } from "@constants/Routes";
import { RedirectionRestoreURL, RedirectionURL } from "@constants/SearchParams";
import { usePortalSearch } from "@hooks/QueryParam";
import { PortalSearch } from "@root/router/Search";

export function useSignOut() {
    const navigate = useNavigate();
    const query = usePortalSearch();

    return useCallback(
        (preserve: boolean) => {
            clearTableState();

            const search: PortalSearch = {};

            if (preserve) {
                for (const [key, value] of Object.entries(query)) {
                    search[key === RedirectionURL ? RedirectionRestoreURL : key] = value;
                }
            }

            void navigate({ reloadDocument: true, search, to: SignOutRoute });
        },
        [navigate, query],
    );
}
