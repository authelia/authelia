// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen } from "@testing-library/react";
import { AxiosError, AxiosResponse } from "axios";

import { deleteUser } from "@services/UserManagement";
import VerifyDeleteUserDialog from "@views/Settings/UserManagement/VerifyDeleteUserDialog";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string, opts?: any) => (opts?.item ? `${key}:${opts.item}` : key) }),
}));

const mockCreateError = vi.fn();
const mockCreateSuccess = vi.fn();
const mockCreateWarn = vi.fn();

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mockCreateError,
        createSuccessNotification: mockCreateSuccess,
        createWarnNotification: mockCreateWarn,
    }),
}));

vi.mock("@services/UserManagement", () => ({
    deleteUser: vi.fn(),
}));

const onCancel = vi.fn();
const onSuccess = vi.fn();

const input = () => document.getElementById("verify-delete-user-input") as HTMLInputElement;
const confirmButton = () => document.getElementById("verify-delete-user-confirm") as HTMLButtonElement;

beforeEach(() => {
    vi.spyOn(console, "log").mockImplementation(() => {});
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(deleteUser).mockReset();
    mockCreateError.mockReset();
    mockCreateSuccess.mockReset();
    mockCreateWarn.mockReset();
    onCancel.mockReset();
    onSuccess.mockReset();
});

afterEach(() => {
    vi.restoreAllMocks();
});

it("renders the title and the username in the message", () => {
    render(<VerifyDeleteUserDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    expect(screen.getAllByText("Delete User").length).toBeGreaterThanOrEqual(1);
    expect(
        screen.getByText("You are about to delete user {{item}}, enter their username to continue.:john"),
    ).toBeInTheDocument();
});

it("keeps the delete button disabled until the exact username is typed", () => {
    render(<VerifyDeleteUserDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    expect(confirmButton()).toBeDisabled();

    fireEvent.change(input(), { target: { value: "joh" } });
    expect(confirmButton()).toBeDisabled();

    fireEvent.change(input(), { target: { value: "John" } });
    expect(confirmButton()).toBeDisabled();

    fireEvent.change(input(), { target: { value: "john" } });
    expect(confirmButton()).toBeEnabled();

    fireEvent.change(input(), { target: { value: "johnn" } });
    expect(confirmButton()).toBeDisabled();
});

it("deletes the user, notifies and closes on success", async () => {
    vi.mocked(deleteUser).mockResolvedValue({});

    render(<VerifyDeleteUserDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(input(), { target: { value: "john" } });

    await act(async () => {
        fireEvent.click(confirmButton());
    });

    expect(deleteUser).toHaveBeenCalledWith("john");
    expect(mockCreateSuccess).toHaveBeenCalledWith("User deleted successfully.");
    expect(mockCreateError).not.toHaveBeenCalled();
    expect(onCancel).toHaveBeenCalledOnce();
    expect(onSuccess).toHaveBeenCalledOnce();
});

it("treats 207 as deleted with a warning", async () => {
    vi.mocked(deleteUser).mockResolvedValue({ warning: "user_delete_incomplete" });

    render(<VerifyDeleteUserDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(input(), { target: { value: "john" } });

    await act(async () => {
        fireEvent.click(confirmButton());
    });

    expect(mockCreateWarn).toHaveBeenCalledWith(
        "The user has been deleted but some of their data could not be removed",
    );
    expect(mockCreateSuccess).not.toHaveBeenCalled();
    expect(mockCreateError).not.toHaveBeenCalled();
    expect(onCancel).toHaveBeenCalledOnce();
    expect(onSuccess).toHaveBeenCalledOnce();
});

it("notifies an error and stays open when deletion fails", async () => {
    vi.mocked(deleteUser).mockRejectedValue(new Error("boom"));

    render(<VerifyDeleteUserDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(input(), { target: { value: "john" } });

    await act(async () => {
        fireEvent.click(confirmButton());
    });

    expect(mockCreateError).toHaveBeenCalledWith("Error deleting user.");
    expect(mockCreateSuccess).not.toHaveBeenCalled();
    expect(onCancel).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();
});

it("closes without deleting when cancel is clicked", () => {
    render(<VerifyDeleteUserDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(input(), { target: { value: "john" } });
    fireEvent.click(document.getElementById("verify-delete-user-cancel")!);

    expect(deleteUser).not.toHaveBeenCalled();
    expect(onCancel).toHaveBeenCalledOnce();
    expect(onSuccess).not.toHaveBeenCalled();
});

it("resets the typed name when the dialog is closed", () => {
    const { rerender } = render(
        <VerifyDeleteUserDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />,
    );

    fireEvent.change(input(), { target: { value: "john" } });
    fireEvent.click(document.getElementById("verify-delete-user-cancel")!);

    rerender(<VerifyDeleteUserDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    expect(input().value).toBe("");
    expect(confirmButton()).toBeDisabled();
});

it("resets the typed name when the parent closes the dialog", () => {
    const { rerender } = render(
        <VerifyDeleteUserDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />,
    );

    fireEvent.change(input(), { target: { value: "john" } });

    rerender(<VerifyDeleteUserDialog open={false} username="john" onCancel={onCancel} onSuccess={onSuccess} />);
    rerender(<VerifyDeleteUserDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    expect(input().value).toBe("");
    expect(confirmButton()).toBeDisabled();
});

it("resets the typed name when the target user changes", () => {
    const { rerender } = render(
        <VerifyDeleteUserDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />,
    );

    fireEvent.change(input(), { target: { value: "john" } });

    rerender(<VerifyDeleteUserDialog open={true} username="harry" onCancel={onCancel} onSuccess={onSuccess} />);

    expect(input().value).toBe("");
});

const failureCodeCases = [
    {
        code: "user_self_delete_forbidden",
        expected: "An administrator cannot delete their own account",
        name: "shows the translated message for user_self_delete_forbidden",
        status: 403,
    },
    {
        code: "user_not_found",
        expected: "User not found",
        name: "shows the translated message for user_not_found",
        status: 404,
    },
];

describe("user deletion failures", () => {
    for (const tc of failureCodeCases) {
        it(tc.name, async () => {
            vi.mocked(deleteUser).mockRejectedValue(
                new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
                    data: { code: tc.code, message: "raw", status: "KO" },
                    status: tc.status,
                } as AxiosResponse),
            );

            render(<VerifyDeleteUserDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

            fireEvent.change(input(), { target: { value: "john" } });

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
    vi.mocked(deleteUser).mockImplementation(() => new Promise<any>((resolve) => (finish = () => resolve({}))));

    render(<VerifyDeleteUserDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(input(), { target: { value: "john" } });

    await act(async () => {
        fireEvent.click(confirmButton());
    });

    expect(deleteUser).toHaveBeenCalledOnce();
    expect(confirmButton()).toBeDisabled();
    expect(document.getElementById("verify-delete-user-cancel")).toBeDisabled();

    await act(async () => {
        fireEvent.click(confirmButton());
    });

    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

    expect(deleteUser).toHaveBeenCalledOnce();
    expect(onCancel).not.toHaveBeenCalled();

    await act(async () => {
        finish();
    });

    expect(onSuccess).toHaveBeenCalledOnce();
    expect(onCancel).toHaveBeenCalledOnce();
});

it("closes when Escape is pressed", () => {
    render(<VerifyDeleteUserDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

    expect(onCancel).toHaveBeenCalledOnce();
});

it("does not delete anything when there is no username to confirm", () => {
    render(<VerifyDeleteUserDialog open={true} username="" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.click(confirmButton());

    expect(deleteUser).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();
});
