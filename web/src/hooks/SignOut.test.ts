// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderHook } from "@testing-library/react";

import { usePortalSearch } from "@hooks/QueryParam";
import { useRouterNavigate } from "@hooks/RouterNavigate";
import { useSignOut } from "@hooks/SignOut";

vi.mock("@hooks/QueryParam", () => ({
    usePortalSearch: vi.fn(),
}));

vi.mock("@hooks/RouterNavigate", () => ({
    useRouterNavigate: vi.fn(),
}));

vi.mock("@constants/SearchParams", () => ({
    RedirectionRestoreURL: "xrd",
    RedirectionURL: "rd",
}));

it("signs out without preserve", () => {
    const mockNavigate = vi.fn();
    (useRouterNavigate as any).mockReturnValue(mockNavigate);
    (usePortalSearch as any).mockReturnValue({});

    const { result } = renderHook(() => useSignOut());
    const signOut = result.current;

    signOut(false);

    expect(mockNavigate).toHaveBeenCalledWith("/logout", false, false, false);
});

it("signs out with preserve and no redirection", () => {
    const mockNavigate = vi.fn();
    (useRouterNavigate as any).mockReturnValue(mockNavigate);
    (usePortalSearch as any).mockReturnValue({ other: "123" });

    const { result } = renderHook(() => useSignOut());
    const signOut = result.current;

    signOut(true);

    expect(mockNavigate).toHaveBeenCalledWith("/logout", true, true, true);
});

it("signs out with preserve and redirection", () => {
    const mockNavigate = vi.fn();
    (useRouterNavigate as any).mockReturnValue(mockNavigate);
    (usePortalSearch as any).mockReturnValue({ other: "123", rd: "https://example.com" });

    const { result } = renderHook(() => useSignOut());
    const signOut = result.current;

    signOut(true);

    expect(mockNavigate).toHaveBeenCalledWith("/logout", true, true, true, {
        other: "123",
        xrd: "https://example.com",
    });
});

it("returns stable callback", () => {
    const mockNavigate = vi.fn();
    (useRouterNavigate as any).mockReturnValue(mockNavigate);
    (usePortalSearch as any).mockReturnValue({});

    const { rerender, result } = renderHook(() => useSignOut());
    const callback1 = result.current;
    rerender();
    const callback2 = result.current;
    expect(callback1).toBe(callback2);
});

it("clears the stored table state on sign out", () => {
    (useRouterNavigate as any).mockReturnValue(vi.fn());
    (usePortalSearch as any).mockReturnValue({});
    window.localStorage.setItem("datatable:john:t:v3", "{}");

    const { result } = renderHook(() => useSignOut());

    result.current(false);

    expect(Object.keys(window.localStorage.getAll())).not.toContain("datatable:john:t:v3");
});
