// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useID, useToken } from "@hooks/Revoke";
import { renderHookWithRouter } from "@utils/Testing";

vi.mock("@constants/SearchParams", () => ({
    Identifier: "id",
    IdentityToken: "token",
}));

it("returns id when present", async () => {
    const { result } = await renderHookWithRouter(() => useID(), { path: "/?id=123" });
    expect(result.current).toBe("123");
});

it("returns undefined when id not present", async () => {
    const { result } = await renderHookWithRouter(() => useID(), { path: "/" });
    expect(result.current).toBeUndefined();
});

it("returns token when present", async () => {
    const { result } = await renderHookWithRouter(() => useToken(), { path: "/?token=abc" });
    expect(result.current).toBe("abc");
});

it("returns undefined when token not present", async () => {
    const { result } = await renderHookWithRouter(() => useToken(), { path: "/" });
    expect(result.current).toBeUndefined();
});
