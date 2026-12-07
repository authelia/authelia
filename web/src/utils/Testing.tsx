// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ReactNode } from "react";

import { QueryClient, QueryClientProvider, UseMutationResult, UseQueryResult } from "@tanstack/react-query";
import {
    Outlet,
    RouterProvider,
    createMemoryHistory,
    createRootRoute,
    createRoute,
    createRouter,
} from "@tanstack/react-router";
import { render } from "@testing-library/react";

import { PortalSearch, parseSearch, stringifySearch } from "@root/router/Search";

export function createTestQueryClient() {
    return new QueryClient({
        defaultOptions: {
            mutations: { retry: false },
            queries: { gcTime: Infinity, refetchOnWindowFocus: false, retry: false },
        },
    });
}

export function createQueryWrapper(client: QueryClient = createTestQueryClient()) {
    return function QueryWrapper({ children }: { children: ReactNode }) {
        return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
    };
}

export function mockQueryResult<T>(
    data: T | undefined,
    overrides: Partial<UseQueryResult<T, Error>> = {},
): UseQueryResult<T, Error> {
    const error = overrides.error ?? null;

    return {
        data,
        error,
        isError: error !== null,
        isFetching: false,
        isLoading: data === undefined && error === null,
        isPending: data === undefined && error === null,
        isSuccess: data !== undefined,
        refetch: vi.fn().mockResolvedValue({ data }),
        status: error !== null ? "error" : data === undefined ? "pending" : "success",
        ...overrides,
    } as unknown as UseQueryResult<T, Error>;
}

export function mockMutationResult<T, V = void>(
    overrides: Partial<UseMutationResult<T, Error, V>> = {},
): UseMutationResult<T, Error, V> {
    return {
        data: undefined,
        error: null,
        isError: false,
        isPending: false,
        isSuccess: false,
        mutate: vi.fn(),
        mutateAsync: vi.fn(),
        reset: vi.fn(),
        status: "idle",
        ...overrides,
    } as unknown as UseMutationResult<T, Error, V>;
}

interface RouterRenderOptions {
    client?: QueryClient;
    path?: string;
}

function createCatchAllRouter(content: () => ReactNode, path: string) {
    const rootRoute = createRootRoute({
        component: Outlet,
        validateSearch: (search: Record<string, unknown>) => search as PortalSearch,
    });
    const catchAll = createRoute({ component: () => content(), getParentRoute: () => rootRoute, path: "$" });

    return createRouter({
        history: createMemoryHistory({ initialEntries: [path] }),
        parseSearch,
        routeTree: rootRoute.addChildren([catchAll]),
        stringifySearch,
    });
}

export async function renderWithRouter(ui: ReactNode, options: RouterRenderOptions = {}) {
    let current = ui;
    const router = createCatchAllRouter(() => current, options.path ?? "/");
    const client = options.client ?? createTestQueryClient();

    await router.load();

    const result = render(
        <QueryClientProvider client={client}>
            <RouterProvider router={router} />
        </QueryClientProvider>,
    );

    return {
        ...result,
        rerender: (next: ReactNode) => {
            current = next;
            result.rerender(
                <QueryClientProvider client={client}>
                    <RouterProvider router={router} />
                </QueryClientProvider>,
            );
        },
        router,
    };
}

export async function renderHookWithRouter<T>(hook: () => T, options: RouterRenderOptions = {}) {
    const result = { current: undefined as T };

    function HookProbe() {
        result.current = hook();

        return null;
    }

    const rendered = await renderWithRouter(<HookProbe />, options);

    return { ...rendered, rerender: () => rendered.rerender(<HookProbe />), result };
}
