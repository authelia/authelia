// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderHook, waitFor } from "@testing-library/react";

import { useConfiguration } from "@hooks/Configuration";
import { getConfiguration } from "@services/Configuration";
import { createQueryWrapper } from "@utils/Testing";

vi.mock("@services/Configuration", () => ({
    getConfiguration: vi.fn().mockResolvedValue("configResult"),
}));

beforeEach(() => {
    vi.clearAllMocks();
});

it("fetches the configuration", async () => {
    const { result } = renderHook(() => useConfiguration(), { wrapper: createQueryWrapper() });

    await waitFor(() => expect(result.current.data).toBe("configResult"));
    expect(getConfiguration).toHaveBeenCalledTimes(1);
});

it("does not fetch while disabled", async () => {
    const { result } = renderHook(() => useConfiguration(false), { wrapper: createQueryWrapper() });

    await Promise.resolve();

    expect(result.current.data).toBeUndefined();
    expect(getConfiguration).not.toHaveBeenCalled();
});

it("exposes service errors", async () => {
    vi.mocked(getConfiguration).mockRejectedValueOnce(new Error("failed"));

    const { result } = renderHook(() => useConfiguration(), { wrapper: createQueryWrapper() });

    await waitFor(() => expect(result.current.error).toEqual(new Error("failed")));
    expect(getConfiguration).toHaveBeenCalledTimes(1);
});
