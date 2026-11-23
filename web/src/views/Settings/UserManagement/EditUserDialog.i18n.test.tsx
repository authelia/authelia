// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render } from "@testing-library/react";

import EditUserDialog from "@views/Settings/UserManagement/EditUserDialog";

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

vi.mock("@hooks/UserManagement", () => ({
    useUserManagementAttributeMetadataGET: () => [
        {
            required_attributes: ["username"],
            supported_attributes: {
                "extra.test_flag": { type: "text" },
                "extra.user_ref": { type: "text" },
                mail: { multiple: true, type: "email" },
                username: { type: "text" },
            },
        },
        vi.fn(),
        false,
        undefined,
    ],
}));

vi.mock("@hooks/GroupManagement", () => ({
    useAllGroupsGET: () => [[], vi.fn(), false, undefined],
}));

const untagged = (text: string): string => {
    const stripped = text.replaceAll(/⟦[^⟦⟧]*⟧/g, "").replaceAll(/«[^»]*»/g, "");

    return stripped === text ? text.trim() : untagged(stripped);
};

it("tags every user visible string and labels extra attributes readably", () => {
    render(
        <EditUserDialog
            onClose={vi.fn()}
            onSuccess={vi.fn()}
            open={true}
            user={{ extra: { custom_field: "a" }, groups: [], mail: [], username: "«john»" }}
        />,
    );

    fireEvent.click(document.getElementById("edit-user-toggle-additional")!);

    expect(untagged(document.body.textContent ?? "")).toBe("");
    expect(document.body.textContent).toContain('"defaultValue":"Test Flag"');
    expect(document.body.textContent).toContain('"defaultValue":"User Ref"');
});
