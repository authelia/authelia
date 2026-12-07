// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { Flow, FlowID, RedirectionURL, SubFlow } from "@constants/SearchParams";
import { usePortalSearch } from "@hooks/QueryParam";

export function useFlow(): { id?: string; flow?: string; subflow?: string } {
    const search = usePortalSearch();

    return {
        flow: search[Flow],
        id: search[FlowID],
        subflow: search[SubFlow],
    };
}

export function useFlowPresent(): boolean {
    const search = usePortalSearch();

    return search[Flow] !== undefined || search[RedirectionURL] !== undefined;
}
