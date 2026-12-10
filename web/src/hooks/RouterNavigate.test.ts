// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act } from "@testing-library/react";

import { useRouterNavigate } from "@hooks/RouterNavigate";
import { renderHookWithRouter } from "@utils/Testing";

async function navigateFrom(path: string, navigate: (go: ReturnType<typeof useRouterNavigate>) => void) {
    const { result, router } = await renderHookWithRouter(() => useRouterNavigate(), { path });

    await act(async () => {
        navigate(result.current);
    });

    return router.state.location;
}

it("navigates with search params override", async () => {
    const location = await navigateFrom("/", (go) => go("/settings", true, true, true, { test: "123" }));

    expect(location.pathname).toBe("/settings");
    expect(location.searchStr).toBe("?test=123");
});

it("navigates with preserve search params", async () => {
    const location = await navigateFrom("/?existing=456", (go) => go("/settings", true, true, true));

    expect(location.pathname).toBe("/settings");
    expect(location.searchStr).toBe("?existing=456");
});

it("navigates with preserve flow", async () => {
    const location = await navigateFrom(
        "/?flow=login&subflow=auth&flow_id=123&user_code=456&rd=https://example.com",
        (go) => go("/settings", false, true, false),
    );

    expect(location.searchStr).toBe("?flow=login&subflow=auth&flow_id=123&user_code=456");
});

it("navigates with preserve redirection", async () => {
    const location = await navigateFrom("/?rd=https://example.com&flow=login", (go) =>
        go("/settings", false, false, true),
    );

    expect(location.searchStr).toBe("?rd=https%3A%2F%2Fexample.com");
});

it("navigates with no params", async () => {
    const location = await navigateFrom("/", (go) => go("/settings"));

    expect(location.pathname).toBe("/settings");
    expect(location.searchStr).toBe("");
});

it("navigates with params but no preservation", async () => {
    const location = await navigateFrom("/?existing=456", (go) => go("/settings", false, false, false));

    expect(location.pathname).toBe("/settings");
    expect(location.searchStr).toBe("");
});

it("keeps numeric looking values as strings when preserving", async () => {
    const location = await navigateFrom("/?flow_id=123&remember=true", (go) => go("/settings"));

    expect(location.searchStr).toBe("?flow_id=123&remember=true");
    expect(location.search).toEqual({ flow_id: "123", remember: "true" });
});

it("returns stable callback", async () => {
    const { rerender, result } = await renderHookWithRouter(() => useRouterNavigate(), { path: "/?a=1" });

    const callback1 = result.current;
    rerender();
    const callback2 = result.current;

    expect(callback1).toBe(callback2);
});
