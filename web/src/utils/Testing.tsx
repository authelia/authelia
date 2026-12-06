// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ReactNode } from "react";

import { QueryClient, QueryClientProvider, UseMutationResult, UseQueryResult } from "@tanstack/react-query";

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
