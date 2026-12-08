// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useCallback } from "react";

import { NavigateOptions, useNavigate } from "@tanstack/react-router";

import { Flow, FlowID, RedirectionURL, SubFlow, UserCode } from "@constants/SearchParams";
import { usePortalSearch } from "@hooks/QueryParam";
import { PortalSearch } from "@root/router/Search";

export type RouterPath = NonNullable<NavigateOptions["to"]>;

export function useRouterNavigate() {
    const navigate = useNavigate();
    const query = usePortalSearch();

    const go = useCallback(
        (pathname: RouterPath, search: PortalSearch) => {
            void navigate({ search, to: pathname });
        },
        [navigate],
    );

    return useCallback(
        (
            pathname: RouterPath,
            preserveSearchParams: boolean = true,
            preserveFlow: boolean = true,
            preserveRedirection: boolean = true,
            searchParamsOverride: PortalSearch | undefined = undefined,
        ) => {
            if (searchParamsOverride && hasValues(searchParamsOverride)) {
                go(pathname, searchParamsOverride);
            } else if (hasValues(query)) {
                if (preserveSearchParams) {
                    go(pathname, query);
                } else if (preserveFlow || preserveRedirection) {
                    const params: PortalSearch = {};

                    if (preserveRedirection) {
                        copyIfSet(query, params, RedirectionURL);
                    }

                    if (preserveFlow) {
                        copyIfSet(query, params, Flow);
                        copyIfSet(query, params, SubFlow);
                        copyIfSet(query, params, FlowID);
                        copyIfSet(query, params, UserCode);
                    }

                    go(pathname, params);
                } else {
                    go(pathname, {});
                }
            } else {
                go(pathname, {});
            }
        },
        [go, query],
    );
}

function hasValues(params: PortalSearch) {
    return Object.keys(params).length > 0;
}

function copyIfSet(from: PortalSearch, to: PortalSearch, key: string) {
    if (from[key]) to[key] = from[key];
}
