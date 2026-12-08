// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderHook, waitFor } from "@testing-library/react";

import { useUserInfoTOTPConfiguration, useUserInfoTOTPConfigurationOptional } from "@hooks/UserInfoTOTPConfiguration";
import {
    getUserInfoTOTPConfiguration,
    getUserInfoTOTPConfigurationOptional,
} from "@services/UserInfoTOTPConfiguration";
import { createQueryWrapper } from "@utils/Testing";

vi.mock("@services/UserInfoTOTPConfiguration", () => ({
    getUserInfoTOTPConfiguration: vi.fn().mockResolvedValue("totpResult"),
    getUserInfoTOTPConfigurationOptional: vi.fn().mockResolvedValue(null),
}));

beforeEach(() => {
    vi.clearAllMocks();
});

it("fetches the required and optional configurations independently", async () => {
    const { result } = renderHook(() => [useUserInfoTOTPConfiguration(), useUserInfoTOTPConfigurationOptional()], {
        wrapper: createQueryWrapper(),
    });

    await waitFor(() => expect(result.current[0].data).toBe("totpResult"));
    await waitFor(() => expect(result.current[1].isSuccess).toBe(true));
    expect(result.current[1].data).toBeNull();
    expect(getUserInfoTOTPConfiguration).toHaveBeenCalledTimes(1);
    expect(getUserInfoTOTPConfigurationOptional).toHaveBeenCalledTimes(1);
});

it("does not fetch while disabled", async () => {
    renderHook(() => [useUserInfoTOTPConfiguration(false), useUserInfoTOTPConfigurationOptional(false)], {
        wrapper: createQueryWrapper(),
    });

    await Promise.resolve();

    expect(getUserInfoTOTPConfiguration).not.toHaveBeenCalled();
    expect(getUserInfoTOTPConfigurationOptional).not.toHaveBeenCalled();
});
