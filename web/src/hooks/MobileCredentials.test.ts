// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderHook, waitFor } from "@testing-library/react";

import { useMobileCredentials } from "@hooks/MobileCredentials";
import { getMobileCredentials } from "@services/MobileCredential";
import { createQueryWrapper } from "@utils/Testing";

vi.mock("@services/MobileCredential", () => ({
    getMobileCredentials: vi.fn().mockResolvedValue(["device"]),
}));

beforeEach(() => {
    vi.clearAllMocks();
});

it("fetches the devices", async () => {
    const { result } = renderHook(() => useMobileCredentials(), { wrapper: createQueryWrapper() });

    await waitFor(() => expect(result.current.data).toEqual(["device"]));
    expect(getMobileCredentials).toHaveBeenCalledTimes(1);
});

it("does not fetch while disabled", async () => {
    renderHook(() => useMobileCredentials(false), { wrapper: createQueryWrapper() });

    await Promise.resolve();

    expect(getMobileCredentials).not.toHaveBeenCalled();
});
