// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render, screen, waitFor } from "@testing-library/react";

import { ExternalIdentityLink } from "@models/ExternalIdentity";
import { deleteExternalIdentityLink } from "@services/ExternalIdentity";
import ExternalIdentityLinkDeleteDialog from "@views/Settings/ExternalIdentity/ExternalIdentityLinkDeleteDialog";

const mocks = vi.hoisted(() => ({
    createErrorNotification: vi.fn(),
    createSuccessNotification: vi.fn(),
    createWarnNotification: vi.fn(),
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@contexts/NotificationsContext", () => ({ useNotifications: () => mocks }));

vi.mock("@services/ExternalIdentity", () => ({ deleteExternalIdentityLink: vi.fn() }));

const deleteMock = vi.mocked(deleteExternalIdentityLink);
const handleClose = vi.fn();

const link = { id: 2, provider: "discord", provider_name: "Discord" } as ExternalIdentityLink;

const remove = () => {
    render(<ExternalIdentityLinkDeleteDialog open link={link} handleClose={handleClose} />);
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
};

beforeEach(() => {
    vi.clearAllMocks();
    vi.spyOn(console, "error").mockImplementation(() => {});
    deleteMock.mockResolvedValue({});
});

afterEach(() => {
    vi.restoreAllMocks();
});

it("explains that the sessions started with the account are signed out", () => {
    render(<ExternalIdentityLinkDeleteDialog open link={link} handleClose={handleClose} />);

    expect(screen.getByText(/sign out any other session which was started by signing in with it/)).toBeInTheDocument();
});

it("removes the link", async () => {
    remove();

    await waitFor(() => expect(handleClose).toHaveBeenCalledOnce());
    expect(deleteMock).toHaveBeenCalledExactlyOnceWith(2);
    expect(mocks.createSuccessNotification).toHaveBeenCalledOnce();
    expect(mocks.createWarnNotification).not.toHaveBeenCalled();
});

it("warns when the link is removed but a session couldn't be signed out", async () => {
    deleteMock.mockResolvedValue({ warning: "user_sessions_logout_incomplete" });
    remove();

    await waitFor(() => expect(handleClose).toHaveBeenCalledOnce());
    expect(mocks.createSuccessNotification).toHaveBeenCalledOnce();
    expect(mocks.createWarnNotification).toHaveBeenCalledWith("Some of your other sessions could not be signed out");
});

it("notifies and stays open when the link can't be removed", async () => {
    deleteMock.mockRejectedValue(new Error("forbidden"));
    remove();

    await waitFor(() => expect(mocks.createErrorNotification).toHaveBeenCalledOnce());
    expect(handleClose).not.toHaveBeenCalled();
    expect(mocks.createSuccessNotification).not.toHaveBeenCalled();
});
