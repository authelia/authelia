// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen } from "@testing-library/react";
import { AxiosError, AxiosResponse } from "axios";

import { deleteGroup } from "@services/GroupManagement";
import VerifyDeleteGroupDialog from "@views/Settings/UserManagement/VerifyDeleteGroupDialog";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string, opts?: any) => (opts?.item ? `${key}:${opts.item}` : key) }),
}));

const mockCreateError = vi.fn();
const mockCreateSuccess = vi.fn();

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mockCreateError,
        createSuccessNotification: mockCreateSuccess,
    }),
}));

vi.mock("@services/GroupManagement", () => ({
    deleteGroup: vi.fn(),
}));

const onCancel = vi.fn();
const onSuccess = vi.fn();

const input = () => document.getElementById("verify-delete-group-input") as HTMLInputElement;
const confirmButton = () => document.getElementById("verify-delete-group-confirm") as HTMLButtonElement;

beforeEach(() => {
    vi.spyOn(console, "log").mockImplementation(() => {});
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(deleteGroup).mockReset();
    mockCreateError.mockReset();
    mockCreateSuccess.mockReset();
    onCancel.mockReset();
    onSuccess.mockReset();
});

afterEach(() => {
    vi.restoreAllMocks();
});

it("renders the title and the group name in the message", () => {
    render(<VerifyDeleteGroupDialog open={true} groupName="dev" onCancel={onCancel} onSuccess={onSuccess} />);

    expect(screen.getAllByText("Delete Group").length).toBeGreaterThanOrEqual(1);
    expect(
        screen.getByText("You are about to delete group {{item}}, enter the group name to continue.:dev"),
    ).toBeInTheDocument();
});

it("keeps the delete button disabled until the exact group name is typed", () => {
    render(<VerifyDeleteGroupDialog open={true} groupName="dev" onCancel={onCancel} onSuccess={onSuccess} />);

    expect(confirmButton()).toBeDisabled();

    fireEvent.change(input(), { target: { value: "de" } });
    expect(confirmButton()).toBeDisabled();

    fireEvent.change(input(), { target: { value: "dev" } });
    expect(confirmButton()).toBeEnabled();
});

it("deletes the group, notifies and closes on success", async () => {
    vi.mocked(deleteGroup).mockResolvedValue(undefined);

    render(<VerifyDeleteGroupDialog open={true} groupName="dev" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(input(), { target: { value: "dev" } });

    await act(async () => {
        fireEvent.click(confirmButton());
    });

    expect(deleteGroup).toHaveBeenCalledWith("dev");
    expect(mockCreateSuccess).toHaveBeenCalledWith("Group deleted successfully.");
    expect(onCancel).toHaveBeenCalledOnce();
    expect(onSuccess).toHaveBeenCalledOnce();
});

it("notifies an error and stays open when deletion fails", async () => {
    vi.mocked(deleteGroup).mockRejectedValue(new Error("boom"));

    render(<VerifyDeleteGroupDialog open={true} groupName="dev" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(input(), { target: { value: "dev" } });

    await act(async () => {
        fireEvent.click(confirmButton());
    });

    expect(mockCreateError).toHaveBeenCalledWith("Error deleting group.");
    expect(onCancel).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();
});

it("closes without deleting when cancel is clicked", () => {
    render(<VerifyDeleteGroupDialog open={true} groupName="dev" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.click(document.getElementById("verify-delete-group-cancel")!);

    expect(deleteGroup).not.toHaveBeenCalled();
    expect(onCancel).toHaveBeenCalledOnce();
    expect(onSuccess).not.toHaveBeenCalled();
});

const failureCodeCases = [
    {
        code: "group_protected",
        expected: "The administrator group cannot be deleted",
        name: "shows the translated message for group_protected",
        status: 403,
    },
    {
        code: "group_in_use",
        expected:
            "The group is referenced by an access control rule or an OpenID Connect authorization policy and cannot be deleted",
        name: "shows the translated message for group_in_use",
        status: 409,
    },
    {
        code: "group_not_found",
        expected: "Group not found",
        name: "shows the translated message for group_not_found",
        status: 404,
    },
];

describe("group deletion failures", () => {
    for (const tc of failureCodeCases) {
        it(tc.name, async () => {
            vi.mocked(deleteGroup).mockRejectedValue(
                new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
                    data: { code: tc.code, message: "raw", status: "KO" },
                    status: tc.status,
                } as AxiosResponse),
            );

            render(<VerifyDeleteGroupDialog open={true} groupName="dev" onCancel={onCancel} onSuccess={onSuccess} />);

            fireEvent.change(input(), { target: { value: "dev" } });

            await act(async () => {
                fireEvent.click(confirmButton());
            });

            expect(mockCreateError).toHaveBeenCalledWith(tc.expected);
            expect(onCancel).not.toHaveBeenCalled();
            expect(onSuccess).not.toHaveBeenCalled();
        });
    }
});

it("ignores a second submit while pending", async () => {
    let finish: () => void = () => undefined;
    vi.mocked(deleteGroup).mockImplementation(() => new Promise<any>((resolve) => (finish = () => resolve(undefined))));

    render(<VerifyDeleteGroupDialog open={true} groupName="dev" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(input(), { target: { value: "dev" } });

    await act(async () => {
        fireEvent.click(confirmButton());
    });

    expect(deleteGroup).toHaveBeenCalledOnce();
    expect(confirmButton()).toBeDisabled();
    expect(document.getElementById("verify-delete-group-cancel")).toBeDisabled();

    await act(async () => {
        fireEvent.click(confirmButton());
    });

    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

    expect(deleteGroup).toHaveBeenCalledOnce();
    expect(onCancel).not.toHaveBeenCalled();

    await act(async () => {
        finish();
    });

    expect(onSuccess).toHaveBeenCalledOnce();
    expect(onCancel).toHaveBeenCalledOnce();
});

it("closes when Escape is pressed", () => {
    render(<VerifyDeleteGroupDialog open={true} groupName="dev" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

    expect(onCancel).toHaveBeenCalledOnce();
});

it("does not delete anything when there is no group name to confirm", () => {
    render(<VerifyDeleteGroupDialog open={true} groupName="" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.click(confirmButton());

    expect(deleteGroup).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();
});
