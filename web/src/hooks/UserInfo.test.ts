// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderHook, waitFor } from "@testing-library/react";

import { useUserInfoGET, useUserInfoPOST } from "@hooks/UserInfo";
import { getUserInfo, postUserInfo } from "@services/UserInfo";
import { createQueryWrapper } from "@utils/Testing";

vi.mock("@services/UserInfo", () => ({
    getUserInfo: vi.fn().mockResolvedValue("getResult"),
    postUserInfo: vi.fn().mockResolvedValue("postResult"),
}));

beforeEach(() => {
    vi.clearAllMocks();
});

it("fetches user info with POST", async () => {
    const { result } = renderHook(() => useUserInfoPOST(), { wrapper: createQueryWrapper() });

    await waitFor(() => expect(result.current.data).toBe("postResult"));
    expect(postUserInfo).toHaveBeenCalledTimes(1);
    expect(getUserInfo).not.toHaveBeenCalled();
});

it("fetches user info with GET", async () => {
    const { result } = renderHook(() => useUserInfoGET(), { wrapper: createQueryWrapper() });

    await waitFor(() => expect(result.current.data).toBe("getResult"));
    expect(getUserInfo).toHaveBeenCalledTimes(1);
    expect(postUserInfo).not.toHaveBeenCalled();
});

it("does not fetch while disabled", async () => {
    const { result } = renderHook(() => [useUserInfoGET(false), useUserInfoPOST(false)], {
        wrapper: createQueryWrapper(),
    });

    await Promise.resolve();

    expect(result.current[0].data).toBeUndefined();
    expect(result.current[1].data).toBeUndefined();
    expect(getUserInfo).not.toHaveBeenCalled();
    expect(postUserInfo).not.toHaveBeenCalled();
});
