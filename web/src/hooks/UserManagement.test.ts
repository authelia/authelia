// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderHook } from "@testing-library/react";

import { useRemoteCall } from "@hooks/RemoteCall";
import { useAllUserInfoGET, useUserManagementAttributeMetadataGET } from "@hooks/UserManagement";
import { getAllUserInfo, getUserAttributeMetadata } from "@services/UserManagement";

vi.mock("@hooks/RemoteCall", () => ({
    useRemoteCall: vi.fn(),
}));

vi.mock("@services/UserManagement", () => ({
    getAllUserInfo: vi.fn(),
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
