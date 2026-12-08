// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { QueryFunctionContext, queryOptions, useQuery } from "@tanstack/react-query";

import { AutheliaState, AuthenticationLevel, getState } from "@services/State";

export const stateQueryKey = ["state"] as const;

// Everything else cached belongs to the session that fetched it, mutation results included: it is dropped when the
// user changes or signs out, while the same signed in user at a different authentication level keeps it on screen
// until it is fetched again.
async function fetchState({ client }: QueryFunctionContext): Promise<AutheliaState> {
    const next = await getState();
    const previous = client.getQueryData<AutheliaState>(stateQueryKey);
    const others = { predicate: (query: { queryKey: readonly unknown[] }) => query.queryKey[0] !== stateQueryKey[0] };

    if (
        previous &&
        (previous.username !== next.username || next.authentication_level === AuthenticationLevel.Unauthenticated)
    ) {
        client.getMutationCache().clear();
        void client.resetQueries(others);
    } else if (previous && previous.authentication_level !== next.authentication_level) {
        void client.invalidateQueries(others);
    }

    return next;
}

// The previous state is what a change of user is detected against, so it is never garbage collected.
export const stateQuery = queryOptions({ gcTime: Infinity, queryFn: fetchState, queryKey: stateQueryKey });

export function useAutheliaState() {
    return useQuery(stateQuery);
}
