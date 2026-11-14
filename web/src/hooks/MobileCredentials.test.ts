// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderHook } from "@testing-library/react";

import { useMobileCredentials } from "@hooks/MobileCredentials";
import { useRemoteCall } from "@hooks/RemoteCall";
import { getMobileCredentials } from "@services/MobileCredential";

vi.mock("@hooks/RemoteCall", () => ({
    useRemoteCall: vi.fn(),
}));

it("calls useRemoteCall with getMobileCredentials", () => {
    (useRemoteCall as any).mockReturnValue("devicesResult");
    const { result } = renderHook(() => useMobileCredentials());
    expect(useRemoteCall).toHaveBeenCalledWith(getMobileCredentials);
    expect(result.current).toBe("devicesResult");
});
