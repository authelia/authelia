// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useCallback } from "react";

import { clearTableState } from "@components/DataTable/useTableState";
import { LogoutRoute as SignOutRoute } from "@constants/Routes";
import { RedirectionRestoreURL, RedirectionURL } from "@constants/SearchParams";
import { usePortalSearch } from "@hooks/QueryParam";
import { useRouterNavigate } from "@hooks/RouterNavigate";
import { PortalSearch } from "@root/router/Search";

export function useSignOut() {
    const navigate = useRouterNavigate();
    const query = usePortalSearch();

    return useCallback(
        (preserve: boolean) => {
            clearTableState();

            if (preserve) {
                if (query[RedirectionURL] === undefined) {
                    navigate(SignOutRoute, preserve, preserve, preserve);
                } else {
                    const search: PortalSearch = {};

                    for (const [key, value] of Object.entries(query)) {
                        search[key === RedirectionURL ? RedirectionRestoreURL : key] = value;
                    }

                    navigate(SignOutRoute, preserve, preserve, preserve, search);
                }
            } else {
                navigate(SignOutRoute, preserve, preserve, preserve);
            }
        },
        [navigate, query],
    );
}
