// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, renderHook, waitFor } from "@testing-library/react";

import { useGenerateRecoveryCodes, useRecoveryCodesStatus } from "@hooks/UserRecoveryCodes";
import { generateRecoveryCodes, getRecoveryCodesStatus } from "@services/UserRecoveryCodes";
import { createQueryWrapper } from "@utils/Testing";

vi.mock("@services/UserRecoveryCodes", () => ({
    generateRecoveryCodes: vi.fn(),
    getRecoveryCodesStatus: vi.fn().mockResolvedValue("statusResult"),
}));

beforeEach(() => {
    vi.clearAllMocks();
});

it("fetches the recovery codes status", async () => {
    const { result } = renderHook(() => useRecoveryCodesStatus(), { wrapper: createQueryWrapper() });

    await waitFor(() => expect(result.current.data).toBe("statusResult"));
    expect(getRecoveryCodesStatus).toHaveBeenCalledTimes(1);
});

it("only generates codes when triggered", async () => {
    vi.mocked(generateRecoveryCodes).mockResolvedValue({ codes: ["a"], notification_sent: true });

    const { result } = renderHook(() => useGenerateRecoveryCodes(), { wrapper: createQueryWrapper() });

    expect(generateRecoveryCodes).not.toHaveBeenCalled();

    act(() => result.current.mutate());

    await waitFor(() => expect(result.current.data).toEqual({ codes: ["a"], notification_sent: true }));
    expect(generateRecoveryCodes).toHaveBeenCalledTimes(1);
});

it("clears the previous codes when generating again", async () => {
    let resolveSecond: (value: { codes: string[]; notification_sent: boolean }) => void = () => {};
    vi.mocked(generateRecoveryCodes)
        .mockResolvedValueOnce({ codes: ["a"], notification_sent: true })
        .mockReturnValueOnce(new Promise((resolve) => (resolveSecond = resolve)));

    const { result } = renderHook(() => useGenerateRecoveryCodes(), { wrapper: createQueryWrapper() });

    act(() => result.current.mutate());
    await waitFor(() => expect(result.current.data?.codes).toEqual(["a"]));

    act(() => result.current.mutate());
    await waitFor(() => expect(result.current.isPending).toBe(true));
    expect(result.current.data).toBeUndefined();

    act(() => resolveSecond({ codes: ["b"], notification_sent: true }));
    await waitFor(() => expect(result.current.data?.codes).toEqual(["b"]));
});
