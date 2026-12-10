// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";

import { getAllUserInfo } from "@services/UserManagement";
import { createQueryWrapper } from "@utils/Testing";
import UserManagementView from "@views/Settings/UserManagement/UserManagementView";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({
        t: (key: string, opts?: Record<string, unknown>) =>
            key.replaceAll(/\{\{(\w+)[^}]*\}\}/g, (_, name: string) => String(opts?.[name])),
    }),
}));

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: vi.fn(),
        createInfoNotification: vi.fn(),
        createSuccessNotification: vi.fn(),
        createWarnNotification: vi.fn(),
    }),
}));

vi.mock("@hooks/State", async () => {
    const { mockQueryResult } = await import("@utils/Testing");
    const result = mockQueryResult({ username: "admin" });

    return { useAutheliaState: () => result };
});

vi.mock("@services/UserManagement", () => ({
    getAllUserInfo: vi.fn(),
}));

vi.mock("@views/Settings/UserManagement/NewUserDialog", () => ({
    default: (props: any) => (
        <button data-testid="new-user-success" onClick={() => props.onSuccess()}>
            created
        </button>
    ),
}));

vi.mock("@views/Settings/UserManagement/EditUserDialog", () => ({ default: () => null }));
vi.mock("@views/Settings/UserManagement/SetPasswordDialog", () => ({ default: () => null }));
vi.mock("@views/Settings/UserManagement/VerifyDeleteUserDialog", () => ({ default: () => null }));
vi.mock("@views/Settings/Common/VerifyActionDialog", () => ({ default: () => null }));

function makeUsers(count: number) {
    return Array.from({ length: count }, (_, index) => ({
        display_name: `User ${index}`,
        has_duo: false,
        has_totp: false,
        has_webauthn: false,
        mail: [],
        username: `user${String(index).padStart(3, "0")}`,
    }));
}

function rangeText(): string {
    return document.querySelector('[data-slot="pagination-range"]')!.textContent ?? "";
}

beforeEach(() => {
    window.localStorage.clear();
    vi.mocked(getAllUserInfo).mockReset();
});

it("keeps the page after the users are refetched", async () => {
    vi.mocked(getAllUserInfo).mockImplementation(async () => makeUsers(60) as never);

    await act(async () => {
        render(<UserManagementView />, { wrapper: createQueryWrapper() });
    });

    await waitFor(() => expect(rangeText()).toBe("1-25 of 60"));

    fireEvent.click(screen.getByRole("button", { name: "Next page" }));
    fireEvent.click(screen.getByRole("button", { name: "Next page" }));

    expect(rangeText()).toBe("51-60 of 60");

    await act(async () => {
        fireEvent.click(screen.getByTestId("new-user-success"));
    });

    await waitFor(() => expect(getAllUserInfo).toHaveBeenCalledTimes(2));

    expect(rangeText()).toBe("51-60 of 60");
    expect(screen.getByText("user059")).toBeInTheDocument();
});

it("moves to the last page when the refetch returns fewer users", async () => {
    vi.mocked(getAllUserInfo)
        .mockImplementationOnce(async () => makeUsers(60) as never)
        .mockImplementation(async () => makeUsers(30) as never);

    await act(async () => {
        render(<UserManagementView />, { wrapper: createQueryWrapper() });
    });

    await waitFor(() => expect(rangeText()).toBe("1-25 of 60"));

    fireEvent.click(screen.getByRole("button", { name: "Next page" }));
    fireEvent.click(screen.getByRole("button", { name: "Next page" }));

    await act(async () => {
        fireEvent.click(screen.getByTestId("new-user-success"));
    });

    await waitFor(() => expect(rangeText()).toBe("26-30 of 30"));
});
