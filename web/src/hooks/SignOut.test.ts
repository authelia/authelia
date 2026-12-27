// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act } from "@testing-library/react";

import { useSignOut } from "@hooks/SignOut";
import { renderHookWithRouter } from "@utils/Testing";

async function signOutFrom(path: string, preserve: boolean, basepath?: string) {
    const hrefs: string[] = [];
    const original = window.location;

    Object.defineProperty(window, "location", {
        configurable: true,
        value: {
            ...original,
            set href(value: string) {
                hrefs.push(value);
            },
        },
    });

    try {
        const { result } = await renderHookWithRouter(() => useSignOut(), { basepath, path });

        await act(async () => {
            result.current(preserve);
        });
    } finally {
        Object.defineProperty(window, "location", { configurable: true, value: original });
    }

    return hrefs;
}

it("signs out without preserve", async () => {
    expect(await signOutFrom("/?other=123&rd=https://example.com", false)).toEqual(["/logout"]);
});

it("signs out with preserve and no redirection", async () => {
    expect(await signOutFrom("/?other=123", true)).toEqual(["/logout?other=123"]);
});

it("signs out with preserve and redirection", async () => {
    expect(await signOutFrom("/?other=123&rd=https://example.com", true)).toEqual([
        "/logout?other=123&xrd=https%3A%2F%2Fexample.com",
    ]);
});

it("keeps the basepath when signing out", async () => {
    expect(await signOutFrom("/auth/?other=123", true, "/auth")).toEqual(["/auth/logout?other=123"]);
});

it("returns stable callback", async () => {
    const { rerender, result } = await renderHookWithRouter(() => useSignOut(), { path: "/?a=1" });

    const callback1 = result.current;
    rerender();
    const callback2 = result.current;

    expect(callback1).toBe(callback2);
});

it("clears the stored table state on sign out", async () => {
    window.localStorage.setItem("datatable:john:t:v3", "{}");

    await signOutFrom("/", false);

    expect(Object.keys(window.localStorage.getAll())).not.toContain("datatable:john:t:v3");
});
