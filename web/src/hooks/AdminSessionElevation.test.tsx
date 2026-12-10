// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ReactNode } from "react";

import { renderHook } from "@testing-library/react";

import { AdminElevationContext, AdminElevationContextValue } from "@contexts/AdminElevationContext";
import { useAdminElevation } from "@hooks/AdminSessionElevation";

it("returns the administrator elevation context", () => {
    const value: AdminElevationContextValue = {
        elevated: true,
        endSession: vi.fn(),
        ensureElevated: vi.fn(),
        expiresAt: 0,
        lapses: 0,
        refresh: vi.fn(),
    };
    const wrapper = ({ children }: { children: ReactNode }) => (
        <AdminElevationContext value={value}>{children}</AdminElevationContext>
    );

    const { result } = renderHook(() => useAdminElevation(), { wrapper });

    expect(result.current).toBe(value);
});

it("throws outside the provider", () => {
    vi.spyOn(console, "error").mockImplementation(() => {});

    expect(() => renderHook(() => useAdminElevation())).toThrow(
        "useAdminElevation must be used within an AdminElevationContextProvider",
    );

    vi.restoreAllMocks();
});
