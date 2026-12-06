// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderHook, waitFor } from "@testing-library/react";

import { useAllUserInfoGET, useUserManagementAttributeMetadataGET } from "@hooks/UserManagement";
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
