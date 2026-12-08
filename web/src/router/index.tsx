// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ErrorComponentProps, RouterHistory, createRouter } from "@tanstack/react-router";

import { parseSearch, stringifySearch } from "@root/router/Search";
import { routeTree } from "@root/routeTree.gen";
import { queryClient } from "@services/QueryClient";
import { getBasePath } from "@utils/BasePath";
import LoadingPage from "@views/LoadingPage/LoadingPage";

// The portal has no error boundary on purpose: a failed chunk leaves the page empty, which the integration suites
// detect and reload, so route errors are rethrown rather than rendered and the router's own global boundary, which
// would otherwise catch them and render its error panel, is disabled.
function RethrowError({ error }: ErrorComponentProps): never {
    throw error;
}

export function createAppRouter(history?: RouterHistory) {
    return createRouter({
        basepath: getBasePath() || "/",
        context: { queryClient },
        defaultErrorComponent: RethrowError,
        defaultPendingComponent: LoadingPage,
        disableGlobalCatchBoundary: true,
        history,
        parseSearch,
        routeTree,
        stringifySearch,
    });
}

export const router = createAppRouter();

declare module "@tanstack/react-router" {
    interface Register {
        router: typeof router;
    }
}
