// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen } from "@testing-library/react";

import { postSignOutUser } from "@services/UserManagement";
import SignOutUserDialog from "@views/Settings/UserManagement/SignOutUserDialog";

const mocks = vi.hoisted(() => ({
    createErrorNotification: vi.fn(),
    createInfoNotification: vi.fn(),
    createSuccessNotification: vi.fn(),
    createWarnNotification: vi.fn(),
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({
        t: (key: string, options?: Record<string, string>) =>
            options ? key.replace(/{{(\w+)}}/g, (_, name: string) => options[name] ?? "") : key,
    }),
}));

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => mocks,
}));

vi.mock("@services/UserManagement", () => ({
    postSignOutUser: vi.fn(),
}));

const postSignOutUserMock = vi.mocked(postSignOutUser);

function renderDialog(open = true) {
    const onClose = vi.fn();

    render(<SignOutUserDialog open={open} username="jane" onClose={onClose} />);

    return onClose;
}

beforeEach(() => {
    vi.clearAllMocks();
    vi.spyOn(console, "error").mockImplementation(() => {});
    postSignOutUserMock.mockResolvedValue({});
});

it("renders nothing when closed", () => {
    renderDialog(false);

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

it("names the user and does nothing when cancelled", () => {
    const onClose = renderDialog();

    expect(screen.getByText("Sign Out jane")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

    expect(onClose).toHaveBeenCalledOnce();
    expect(postSignOutUserMock).not.toHaveBeenCalled();
});

it.each([
    ["Sign Out", false],
    ["Sign Out Everywhere", true],
])("signs the user out with %s", async (name, everywhere) => {
    const onClose = renderDialog();

    await act(async () => {
        fireEvent.click(screen.getByRole("button", { name }));
    });

    expect(postSignOutUserMock).toHaveBeenCalledExactlyOnceWith("jane", everywhere);
    expect(mocks.createSuccessNotification).toHaveBeenCalledWith("User signed out successfully");
    expect(onClose).toHaveBeenCalledOnce();
});

it("warns when some of the sessions remain", async () => {
    postSignOutUserMock.mockResolvedValue({ warning: "user_logout_incomplete" });

    const onClose = renderDialog();

    await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: "Sign Out" }));
    });

    expect(mocks.createWarnNotification).toHaveBeenCalledWith(
        expect.stringContaining("Some of the user's sessions could not be signed out"),
    );
    expect(mocks.createSuccessNotification).not.toHaveBeenCalled();
    expect(onClose).toHaveBeenCalledOnce();
});

it("stays open when it fails", async () => {
    postSignOutUserMock.mockRejectedValue(new Error("boom"));

    const onClose = renderDialog();

    await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: "Sign Out Everywhere" }));
    });

    expect(mocks.createErrorNotification).toHaveBeenCalledWith("Error signing out user");
    expect(onClose).not.toHaveBeenCalled();
});
