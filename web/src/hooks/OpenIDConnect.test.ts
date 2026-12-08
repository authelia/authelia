// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useUserCode } from "@hooks/OpenIDConnect";
import { renderHookWithRouter } from "@utils/Testing";

vi.mock("@constants/SearchParams", () => ({
    UserCode: "user_code",
}));

it("returns user code when present", async () => {
    const { result } = await renderHookWithRouter(() => useUserCode(), { path: "/?user_code=abc123" });
    expect(result.current).toBe("abc123");
});

it("returns undefined when user code is absent", async () => {
    const { result } = await renderHookWithRouter(() => useUserCode(), { path: "/" });
    expect(result.current).toBeUndefined();
});
