// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderHook } from "@testing-library/react";

import { useRemoteCall } from "@hooks/RemoteCall";
import { useAllUserInfoGET, useUserGET, useUserManagementAttributeMetadataGET } from "@hooks/UserManagement";
import { getAllUserInfo, getUser, getUserAttributeMetadata } from "@services/UserManagement";

vi.mock("@hooks/RemoteCall", () => ({
    useRemoteCall: vi.fn(),
}));

vi.mock("@services/UserManagement", () => ({
    getAllUserInfo: vi.fn(),
    getUser: vi.fn(),
    getUserAttributeMetadata: vi.fn(),
}));

beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(useRemoteCall).mockReturnValue("result" as any);
});

it("calls useRemoteCall with getAllUserInfo", () => {
    const { result } = renderHook(() => useAllUserInfoGET());

    expect(useRemoteCall).toHaveBeenCalledWith(getAllUserInfo);
    expect(result.current).toBe("result");
});

it("calls useRemoteCall with getUserAttributeMetadata", () => {
    const { result } = renderHook(() => useUserManagementAttributeMetadataGET());

    expect(useRemoteCall).toHaveBeenCalledWith(getUserAttributeMetadata);
    expect(result.current).toBe("result");
});

it("calls useRemoteCall with a getUser closure for the username", () => {
    renderHook(() => useUserGET("john"));

    const fn = vi.mocked(useRemoteCall).mock.calls[0][0];
    fn();

    expect(getUser).toHaveBeenCalledWith("john");
});
