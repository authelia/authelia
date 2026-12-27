// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render, screen, waitFor } from "@testing-library/react";

import { postUserSessionsLogout } from "@services/UserSessions";
import SignOutSessionsDialog from "@views/Settings/Security/SignOutSessionsDialog";

const mocks = vi.hoisted(() => ({
    createErrorNotification: vi.fn(),
    createSuccessNotification: vi.fn(),
    createWarnNotification: vi.fn(),
    signOut: vi.fn(),
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mocks.createErrorNotification,
        createSuccessNotification: mocks.createSuccessNotification,
        createWarnNotification: mocks.createWarnNotification,
    }),
}));

vi.mock("@hooks/SignOut", () => ({ useSignOut: () => mocks.signOut }));

vi.mock("@services/UserSessions", () => ({ postUserSessionsLogout: vi.fn() }));

const logoutMock = vi.mocked(postUserSessionsLogout);
const setClosed = vi.fn();

const click = (name: string) => fireEvent.click(screen.getByRole("button", { name }));

beforeEach(() => {
    vi.clearAllMocks();
    vi.spyOn(console, "error").mockImplementation(() => {});
    logoutMock.mockResolvedValue({});
});

afterEach(() => {
    vi.restoreAllMocks();
});

it("renders nothing while closed", () => {
    render(<SignOutSessionsDialog open={false} setClosed={setClosed} />);

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

it("signs out the other sessions and keeps the current session", async () => {
    render(<SignOutSessionsDialog open setClosed={setClosed} />);
    click("Sign Out Other Sessions");

    await waitFor(() => expect(setClosed).toHaveBeenCalledOnce());
    expect(logoutMock).toHaveBeenCalledExactlyOnceWith(false);
    expect(mocks.createSuccessNotification).toHaveBeenCalledWith("Your other sessions have been signed out");
    expect(mocks.signOut).not.toHaveBeenCalled();
});

it("signs out the current session after signing out everywhere", async () => {
    render(<SignOutSessionsDialog open setClosed={setClosed} />);
    click("Sign Out Everywhere");

    await waitFor(() => expect(mocks.signOut).toHaveBeenCalledExactlyOnceWith(false));
    expect(logoutMock).toHaveBeenCalledExactlyOnceWith(true);
    expect(setClosed).not.toHaveBeenCalled();
});

it.each(["Sign Out Other Sessions", "Sign Out Everywhere"])(
    "warns and keeps the current session when %s is incomplete",
    async (name) => {
        logoutMock.mockResolvedValue({ warning: "user_sessions_logout_incomplete" });

        render(<SignOutSessionsDialog open setClosed={setClosed} />);
        click(name);

        await waitFor(() => expect(setClosed).toHaveBeenCalledOnce());
        expect(mocks.createWarnNotification).toHaveBeenCalledWith(
            "Some of your other sessions could not be signed out",
        );
        expect(mocks.createSuccessNotification).not.toHaveBeenCalled();
        expect(mocks.signOut).not.toHaveBeenCalled();
    },
);

it("notifies and allows a retry when the request fails", async () => {
    logoutMock.mockRejectedValue(new Error("forbidden"));

    render(<SignOutSessionsDialog open setClosed={setClosed} />);
    click("Sign Out Other Sessions");

    await waitFor(() =>
        expect(mocks.createErrorNotification).toHaveBeenCalledWith(
            "There was an issue signing out your other sessions",
        ),
    );
    expect(setClosed).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Sign Out Other Sessions" })).not.toBeDisabled();
});

it("disables every action while the request is in progress", () => {
    logoutMock.mockReturnValue(new Promise(() => {}));

    render(<SignOutSessionsDialog open setClosed={setClosed} />);
    click("Sign Out Everywhere");

    for (const name of ["Cancel", "Sign Out Other Sessions", "Sign Out Everywhere"]) {
        expect(screen.getByRole("button", { name })).toBeDisabled();
    }
});

it("closes without signing out when cancelled", () => {
    render(<SignOutSessionsDialog open setClosed={setClosed} />);
    click("Cancel");

    expect(setClosed).toHaveBeenCalledOnce();
    expect(logoutMock).not.toHaveBeenCalled();
});
