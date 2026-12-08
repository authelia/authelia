// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderHook, waitFor } from "@testing-library/react";

import { useAllUserInfoGET, useRefreshAllUserInfo, useUserManagementAttributeMetadataGET } from "@hooks/UserManagement";
import { getAllUserInfo, getUserAttributeMetadata } from "@services/UserManagement";
import { createQueryWrapper } from "@utils/Testing";

vi.mock("@services/UserManagement", () => ({
    getAllUserInfo: vi.fn().mockResolvedValue("users"),
    getUserAttributeMetadata: vi.fn().mockResolvedValue("metadata"),
}));

beforeEach(() => {
    vi.clearAllMocks();
});

it("fetches all users", async () => {
    const { result } = renderHook(() => useAllUserInfoGET(), { wrapper: createQueryWrapper() });

    await waitFor(() => expect(result.current.data).toBe("users"));
    expect(getAllUserInfo).toHaveBeenCalledTimes(1);
});

it("refreshes the users with a new request while the first fetch is still running", async () => {
    let resolveFirst: (value: any) => void = () => {};
    vi.mocked(getAllUserInfo)
        .mockReturnValueOnce(new Promise((resolve) => (resolveFirst = resolve)))
        .mockResolvedValueOnce("users after the change" as any);

    const { result } = renderHook(() => ({ query: useAllUserInfoGET(), refresh: useRefreshAllUserInfo() }), {
        wrapper: createQueryWrapper(),
    });

    await waitFor(() => expect(getAllUserInfo).toHaveBeenCalledTimes(1));

    const refreshed = result.current.refresh();
    resolveFirst("users before the change");
    await refreshed;

    await waitFor(() => expect(result.current.query.data).toBe("users after the change"));
    expect(getAllUserInfo).toHaveBeenCalledTimes(2);
});

it("fetches the attribute metadata separately from the users", async () => {
    const { result } = renderHook(() => [useAllUserInfoGET(), useUserManagementAttributeMetadataGET()], {
        wrapper: createQueryWrapper(),
    });

    await waitFor(() => expect(result.current[1].data).toBe("metadata"));
    expect(result.current[0].data).toBe("users");
    expect(getUserAttributeMetadata).toHaveBeenCalledTimes(1);
});

it("does not fetch the attribute metadata while disabled", async () => {
    renderHook(() => useUserManagementAttributeMetadataGET(false), { wrapper: createQueryWrapper() });

    await Promise.resolve();

    expect(getUserAttributeMetadata).not.toHaveBeenCalled();
});
