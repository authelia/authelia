// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderHook, waitFor } from "@testing-library/react";

import { useUserWebAuthnCredentials } from "@hooks/WebAuthnCredentials";
import { getUserWebAuthnCredentials } from "@services/UserWebAuthnCredentials";
import { createQueryWrapper } from "@utils/Testing";

vi.mock("@services/UserWebAuthnCredentials", () => ({
    getUserWebAuthnCredentials: vi.fn().mockResolvedValue(["credential"]),
}));

beforeEach(() => {
    vi.clearAllMocks();
});

it("fetches the credentials", async () => {
    const { result } = renderHook(() => useUserWebAuthnCredentials(), { wrapper: createQueryWrapper() });

    await waitFor(() => expect(result.current.data).toEqual(["credential"]));
    expect(getUserWebAuthnCredentials).toHaveBeenCalledTimes(1);
});

it("does not fetch while disabled", async () => {
    renderHook(() => useUserWebAuthnCredentials(false), { wrapper: createQueryWrapper() });

    await Promise.resolve();

    expect(getUserWebAuthnCredentials).not.toHaveBeenCalled();
});
