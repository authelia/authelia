// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderHook } from "@testing-library/react";
import { useSearchParams } from "react-router";

import { useRouterNavigate } from "@hooks/RouterNavigate";
import { useSignOut } from "@hooks/SignOut";

vi.mock("react-router", () => ({
    useSearchParams: vi.fn(),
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
    const mockSearchParams = new URLSearchParams("");
    (useRouterNavigate as any).mockReturnValue(mockNavigate);
    (useSearchParams as any).mockReturnValue([mockSearchParams]);

    const { result } = renderHook(() => useSignOut());
    const signOut = result.current;

    signOut(false);

    expect(mockNavigate).toHaveBeenCalledWith("/logout", false, false, false);
});

it("signs out with preserve and no redirection", () => {
    const mockNavigate = vi.fn();
    const mockSearchParams = new URLSearchParams("other=123");
    (useRouterNavigate as any).mockReturnValue(mockNavigate);
    (useSearchParams as any).mockReturnValue([mockSearchParams]);

    const { result } = renderHook(() => useSignOut());
    const signOut = result.current;

    signOut(true);

    expect(mockNavigate).toHaveBeenCalledWith("/logout", true, true, true);
});

it("signs out with preserve and redirection", () => {
    const mockNavigate = vi.fn();
    const mockSearchParams = new URLSearchParams("rd=https://example.com&other=123");
    (useRouterNavigate as any).mockReturnValue(mockNavigate);
    (useSearchParams as any).mockReturnValue([mockSearchParams]);

    const { result } = renderHook(() => useSignOut());
    const signOut = result.current;

    signOut(true);

    const expectedSearch = new URLSearchParams("xrd=https://example.com&other=123");
    expect(mockNavigate).toHaveBeenCalledWith("/logout", true, true, true, expectedSearch);
});

it("returns stable callback", () => {
    const mockNavigate = vi.fn();
    const mockSearchParams = new URLSearchParams("");
    (useRouterNavigate as any).mockReturnValue(mockNavigate);
    (useSearchParams as any).mockReturnValue([mockSearchParams]);

    const { rerender, result } = renderHook(() => useSignOut());
    const callback1 = result.current;
    rerender();
    const callback2 = result.current;
    expect(callback1).toBe(callback2);
});

it("clears the stored table state on sign out", () => {
    (useRouterNavigate as any).mockReturnValue(vi.fn());
    (useSearchParams as any).mockReturnValue([new URLSearchParams("")]);
    window.localStorage.setItem("datatable:john:t:v3", "{}");

    const { result } = renderHook(() => useSignOut());

    result.current(false);

    expect(Object.keys(window.localStorage.getAll())).not.toContain("datatable:john:t:v3");
});
