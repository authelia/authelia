// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render } from "@testing-library/react";

import UserManagementView from "@views/Settings/UserManagement/UserManagementView";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({
        t: (key: string, opts?: Record<string, unknown>) => `⟦${key}${opts ? `|${JSON.stringify(opts)}` : ""}⟧`,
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

vi.mock("@hooks/State", () => ({
    useAutheliaState: () => [{ username: "«admin»" }, vi.fn(), false, undefined],
}));

vi.mock("@hooks/UserManagement", () => ({
    useAllUserInfoGET: () => [
        [
            {
                display_name: "«John»",
                has_duo: false,
                has_totp: true,
                has_webauthn: false,
                last_logged_in: "2024-01-02T03:04:05Z",
                last_password_change: "2024-01-02T03:04:05Z",
                mail: ["«john@example.com»"],
                method: "totp",
                user_created_at: "2023-12-01T00:00:00Z",
                username: "«john»",
            },
        ],
        vi.fn(),
        false,
        undefined,
    ],
}));

vi.mock("@views/Settings/Common/VerifyActionDialog", () => ({
    default: (props: any) => <div id="verify-action" data-message={props.message} />,
}));

vi.mock("@views/Settings/UserManagement/EditUserDialog", () => ({ default: () => null }));
vi.mock("@views/Settings/UserManagement/NewUserDialog", () => ({ default: () => null }));
vi.mock("@views/Settings/UserManagement/SetPasswordDialog", () => ({ default: () => null }));
vi.mock("@views/Settings/UserManagement/VerifyDeleteUserDialog", () => ({ default: () => null }));

const untagged = (text: string): string => {
    const stripped = text.replaceAll(/⟦[^⟦⟧]*⟧/g, "").replaceAll(/«[^»]*»/g, "");

    return stripped === text ? text.trim() : untagged(stripped);
};

it("tags every user visible string", () => {
    const { container } = render(<UserManagementView />);

    fireEvent.click(document.getElementById("user-row-«john»-more")!);

    expect(untagged(document.body.textContent ?? "")).toBe("");
    expect(document.body.textContent).toContain("⟦TOTP⟧");
    expect(document.body.textContent).toContain("{{when, datetime}}");

    expect(container.querySelector("#verify-action")?.getAttribute("data-message")).toBe(
        '⟦You are about to send a password reset email to {{user}} {{username}}, would you like to continue?|{"user":"⟦user⟧","username":""}⟧',
    );
});
