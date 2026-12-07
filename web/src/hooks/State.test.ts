// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderHook, waitFor } from "@testing-library/react";

import { stateQuery, stateQueryKey, useAutheliaState } from "@hooks/State";
import { queryClient } from "@services/QueryClient";
import { AutheliaState, AuthenticationLevel, getState } from "@services/State";
import { createQueryWrapper } from "@utils/Testing";

vi.mock("@services/State", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@services/State")>()),
    getState: vi.fn(),
}));

const alice: AutheliaState = {
    authentication_level: AuthenticationLevel.OneFactor,
    factor_knowledge: true,
    username: "alice",
};

const userKey = ["user", "info", "GET"];

beforeEach(() => {
    queryClient.clear();
    vi.mocked(getState).mockReset();
});

async function refetchState(next: AutheliaState) {
    vi.mocked(getState).mockResolvedValueOnce(next);

    await queryClient.refetchQueries({ queryKey: stateQueryKey });
}

it("returns the state from the service", async () => {
    vi.mocked(getState).mockResolvedValue(alice);

    const { result } = renderHook(() => useAutheliaState(), { wrapper: createQueryWrapper(queryClient) });

    await waitFor(() => expect(result.current.data).toEqual(alice));
    expect(getState).toHaveBeenCalledTimes(1);
});

it("shares one request between concurrent consumers", async () => {
    vi.mocked(getState).mockResolvedValue(alice);

    const wrapper = createQueryWrapper(queryClient);
    const first = renderHook(() => useAutheliaState(), { wrapper });
    const second = renderHook(() => useAutheliaState(), { wrapper });

    await waitFor(() => expect(first.result.current.data).toEqual(alice));
    await waitFor(() => expect(second.result.current.data).toEqual(alice));
    expect(getState).toHaveBeenCalledTimes(1);
});

it("keeps other cached data when the session is unchanged", async () => {
    vi.mocked(getState).mockResolvedValue(alice);
    renderHook(() => useAutheliaState(), { wrapper: createQueryWrapper(queryClient) });
    await waitFor(() => expect(queryClient.getQueryData(stateQueryKey)).toEqual(alice));

    queryClient.setQueryData(userKey, { display_name: "Alice" });

    await refetchState({ ...alice });

    expect(queryClient.getQueryData(userKey)).toEqual({ display_name: "Alice" });
});

it.each([
    ["the user changes", { ...alice, username: "bob" }],
    ["the user is signed out", { ...alice, authentication_level: AuthenticationLevel.Unauthenticated }],
])("resets other cached data when %s", async (_, next) => {
    vi.mocked(getState).mockResolvedValue(alice);
    renderHook(() => useAutheliaState(), { wrapper: createQueryWrapper(queryClient) });
    await waitFor(() => expect(queryClient.getQueryData(stateQueryKey)).toEqual(alice));

    queryClient.setQueryData(userKey, { display_name: "Alice" });

    await refetchState(next);

    await waitFor(() => expect(queryClient.getQueryData(userKey)).toBeUndefined());
    expect(queryClient.getQueryData(stateQueryKey)).toEqual(next);
});

it.each([
    ["the user changes", { ...alice, username: "bob" }, 0],
    ["the user is signed out", { ...alice, authentication_level: AuthenticationLevel.Unauthenticated }, 0],
    ["the authentication level rises", { ...alice, authentication_level: AuthenticationLevel.TwoFactor }, 1],
])("keeps mutation results only while the same user is signed in when %s", async (_, next, kept) => {
    vi.mocked(getState).mockResolvedValue(alice);
    renderHook(() => useAutheliaState(), { wrapper: createQueryWrapper(queryClient) });
    await waitFor(() => expect(queryClient.getQueryData(stateQueryKey)).toEqual(alice));

    await queryClient
        .getMutationCache()
        .build(queryClient, { mutationFn: async () => ["code"] })
        .execute(undefined);

    await refetchState(next);

    expect(queryClient.getMutationCache().getAll()).toHaveLength(kept);
});

it("keeps other cached data on screen and refetches it when the authentication level rises", async () => {
    vi.mocked(getState).mockResolvedValue(alice);
    renderHook(() => useAutheliaState(), { wrapper: createQueryWrapper(queryClient) });
    await waitFor(() => expect(queryClient.getQueryData(stateQueryKey)).toEqual(alice));

    queryClient.setQueryData(userKey, { display_name: "Alice" });

    await refetchState({ ...alice, authentication_level: AuthenticationLevel.TwoFactor });

    expect(queryClient.getQueryData(userKey)).toEqual({ display_name: "Alice" });
    expect(queryClient.getQueryState(userKey)?.isInvalidated).toBe(true);
});

it("detects a change of user after the state has gone unobserved", async () => {
    vi.mocked(getState).mockResolvedValue(alice);
    const { unmount } = renderHook(() => useAutheliaState(), { wrapper: createQueryWrapper(queryClient) });
    await waitFor(() => expect(queryClient.getQueryData(stateQueryKey)).toEqual(alice));
    vi.useFakeTimers();
    unmount();
    vi.advanceTimersByTime(60 * 60 * 1000);
    vi.useRealTimers();

    queryClient.setQueryData(userKey, { display_name: "Alice" });
    vi.mocked(getState).mockResolvedValueOnce({ ...alice, username: "bob" });

    await queryClient.fetchQuery(stateQuery);

    await waitFor(() => expect(queryClient.getQueryData(userKey)).toBeUndefined());
});
