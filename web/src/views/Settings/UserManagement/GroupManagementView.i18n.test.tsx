// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { render } from "@testing-library/react";

import { untagged } from "@utils/TaggedTranslation";
import GroupManagementView from "@views/Settings/UserManagement/GroupManagementView";

vi.mock("react-i18next", async () => {
    const { tagged } = await import("@utils/TaggedTranslation");

    return { useTranslation: () => ({ t: tagged }) };
});

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({ createErrorNotification: vi.fn() }),
}));

vi.mock("@hooks/GroupManagement", () => ({
    useAllGroupsGET: () => [["«admins»"], vi.fn(), false, undefined],
}));

vi.mock("@views/Settings/UserManagement/NewGroupDialog", () => ({ default: () => null }));
vi.mock("@views/Settings/UserManagement/VerifyDeleteGroupDialog", () => ({ default: () => null }));

it("tags every user visible string", () => {
    const { container } = render(<GroupManagementView />);

    expect(untagged(container.textContent ?? "")).toBe("");
    expect(container.textContent).toContain('⟦Add a {{item}}|{"item":"⟦group⟧"}⟧');
});
