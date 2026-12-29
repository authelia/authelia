// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render } from "@testing-library/react";

import { untagged } from "@utils/TaggedTranslation";
import EditUserDialog from "@views/Settings/UserManagement/EditUserDialog";

vi.mock("react-i18next", async () => {
    const { tagged } = await import("@utils/TaggedTranslation");

    return { useTranslation: () => ({ t: tagged }) };
});

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: vi.fn(),
        createInfoNotification: vi.fn(),
        createSuccessNotification: vi.fn(),
        createWarnNotification: vi.fn(),
    }),
}));

vi.mock("@hooks/UserManagement", async () => {
    const { mockQueryResult } = await import("@utils/Testing");
    const result = mockQueryResult({
        required_attributes: ["username"],
        supported_attributes: {
            "extra.test_flag": { type: "text" },
            "extra.user_ref": { type: "text" },
            mail: { multiple: true, type: "email" },
            username: { type: "text" },
        },
    });

    return { useUserManagementAttributeMetadataGET: () => result };
});

vi.mock("@hooks/GroupManagement", async () => {
    const { mockQueryResult } = await import("@utils/Testing");
    const result = mockQueryResult<string[]>([]);

    return { useAllGroupsGET: () => result };
});

it("tags every user visible string and labels extra attributes readably", () => {
    render(
        <EditUserDialog
            onClose={vi.fn()}
            onSuccess={vi.fn()}
            open={true}
            user={{
                display_name: "",
                extra: { custom_field: "a" },
                groups: [],
                has_duo: false,
                has_totp: false,
                has_webauthn: false,
                mail: [],
                username: "«john»",
            }}
        />,
    );

    fireEvent.click(document.getElementById("edit-user-toggle-additional")!);

    expect(untagged(document.body.textContent ?? "")).toBe("");
    expect(document.body.textContent).toContain('"defaultValue":"Test Flag"');
    expect(document.body.textContent).toContain('"defaultValue":"User Ref"');
});
