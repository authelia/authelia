// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { usePortalSearch, useQueryParam } from "@hooks/QueryParam";
import { renderHookWithRouter } from "@utils/Testing";

it("returns value when query param is present", async () => {
    const { result } = await renderHookWithRouter(() => useQueryParam("test"), { path: "/?test=hello" });

    expect(result.current).toBe("hello");
});

it("returns undefined when query param is absent", async () => {
    const { result } = await renderHookWithRouter(() => useQueryParam("test"), { path: "/" });

    expect(result.current).toBeUndefined();
});

it("returns undefined when query param is empty string", async () => {
    const { result } = await renderHookWithRouter(() => useQueryParam("test"), { path: "/?test=" });

    expect(result.current).toBeUndefined();
});

it("keeps numeric looking values as strings", async () => {
    const { result } = await renderHookWithRouter(() => useQueryParam("flow_id"), { path: "/?flow_id=123" });

    expect(result.current).toBe("123");
});

it("returns every search param as a string", async () => {
    const { result } = await renderHookWithRouter(() => usePortalSearch(), {
        path: "/?rd=https%3A%2F%2Fapp.example.com%2F&remember=true&empty=",
    });

    expect(result.current).toEqual({ empty: "", rd: "https://app.example.com/", remember: "true" });
});
