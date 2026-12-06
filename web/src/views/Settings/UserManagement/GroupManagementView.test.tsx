// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen } from "@testing-library/react";

import { useAllGroupsGET } from "@hooks/GroupManagement";
import { mockQueryResult } from "@utils/Testing";
import GroupManagementView from "@views/Settings/UserManagement/GroupManagementView";

vi.mock("@hooks/State", async () => {
    const { mockQueryResult } = await import("@utils/Testing");
    const result = mockQueryResult({ username: "john" });

    return { useAutheliaState: () => result };
});

vi.mock("react-i18next", () => ({
    useTranslation: () => ({
        t: (key: string, opts?: any) => (opts ? `${key}:${Object.values(opts).join(",")}` : key),
    }),
}));

const mockCreateError = vi.fn();

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mockCreateError,
        createSuccessNotification: vi.fn(),
    }),
}));

vi.mock("@hooks/GroupManagement", () => ({
    useAllGroupsGET: vi.fn(),
}));

const refetch = vi.fn();

const mockGroups = (groups: string[] | undefined, error: Error | null = null) => {
    vi.mocked(useAllGroupsGET).mockReturnValue(mockQueryResult(groups, { error, refetch }));
};

vi.mock("@views/Settings/UserManagement/NewGroupDialog", () => ({
    default: (props: any) => (
        <div data-testid="new-group-dialog" data-open={String(props.open)}>
            <button data-testid="new-group-close" onClick={() => props.onClose()} />
            <button
                data-testid="new-group-success"
                onClick={() => {
                    props.onSuccess();
                    props.onClose();
                }}
            />
        </div>
    ),
}));

vi.mock("@views/Settings/UserManagement/VerifyDeleteGroupDialog", () => ({
    default: (props: any) => (
        <div data-testid="verify-delete-group-dialog" data-open={String(props.open)} data-group={props.groupName}>
            <button data-testid="verify-delete-group-close" onClick={() => props.onCancel()} />
            <button
                data-testid="verify-delete-group-success"
                onClick={() => {
                    props.onSuccess();
                    props.onCancel();
                }}
            />
        </div>
    ),
}));

const byId = (id: string) => document.getElementById(id) as HTMLElement;
const dialog = (testId: string) => screen.getByTestId(testId);

const renderView = async () => {
    await act(async () => {
        render(<GroupManagementView />);
    });
};

beforeEach(() => {
    mockCreateError.mockReset();
    refetch.mockReset();
    mockGroups(["dev", "admins"]);
});

it("requests the groups and renders the heading", async () => {
    await renderView();

    expect(useAllGroupsGET).toHaveBeenLastCalledWith();
    expect(refetch).not.toHaveBeenCalled();
    expect(screen.getByText("Group Management")).toBeInTheDocument();
    expect(byId("group-management-add")).toHaveTextContent("Add a {{item}}:group");
});

it("notifies when the groups cannot be fetched", async () => {
    mockGroups(undefined, new Error("boom"));

    await renderView();

    expect(mockCreateError).toHaveBeenCalledWith("There was an issue retrieving group info");
});

it("renders one row per group sorted by name", async () => {
    await renderView();

    const admins = screen.getByText("admins");
    const dev = screen.getByText("dev");

    expect(admins).toBeInTheDocument();
    expect(dev).toBeInTheDocument();
    expect(admins.compareDocumentPosition(dev) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});

it("renders no rows while the groups are not loaded", async () => {
    mockGroups(undefined);

    await renderView();

    expect(screen.queryByText("dev")).not.toBeInTheDocument();
    expect(mockCreateError).not.toHaveBeenCalled();
});

it("opens and closes the new group dialog", async () => {
    await renderView();

    expect(dialog("new-group-dialog")).toHaveAttribute("data-open", "false");

    fireEvent.click(byId("group-management-add"));
    expect(dialog("new-group-dialog")).toHaveAttribute("data-open", "true");

    fireEvent.click(screen.getByTestId("new-group-close"));
    expect(dialog("new-group-dialog")).toHaveAttribute("data-open", "false");
});

it("opens and closes the delete confirmation for the row's group", async () => {
    await renderView();

    fireEvent.click(byId("group-row-dev-delete"));

    expect(dialog("verify-delete-group-dialog")).toHaveAttribute("data-open", "true");
    expect(dialog("verify-delete-group-dialog")).toHaveAttribute("data-group", "dev");

    fireEvent.click(screen.getByTestId("verify-delete-group-close"));

    expect(dialog("verify-delete-group-dialog")).toHaveAttribute("data-open", "false");
});

const dialogCases = [
    { dialog: "new-group", name: "new group", open: () => fireEvent.click(byId("group-management-add")) },
    { dialog: "verify-delete-group", name: "delete group", open: () => fireEvent.click(byId("group-row-dev-delete")) },
];

describe("does not refetch when a dialog is cancelled", () => {
    for (const tc of dialogCases) {
        it(tc.name, async () => {
            await renderView();

            tc.open();
            fireEvent.click(screen.getByTestId(`${tc.dialog}-close`));

            expect(dialog(`${tc.dialog}-dialog`)).toHaveAttribute("data-open", "false");
            expect(refetch).not.toHaveBeenCalled();
        });
    }
});

describe("refetches after success", () => {
    for (const tc of dialogCases) {
        it(tc.name, async () => {
            await renderView();

            tc.open();
            fireEvent.click(screen.getByTestId(`${tc.dialog}-success`));

            expect(dialog(`${tc.dialog}-dialog`)).toHaveAttribute("data-open", "false");
            expect(refetch).toHaveBeenCalledOnce();
        });
    }
});
