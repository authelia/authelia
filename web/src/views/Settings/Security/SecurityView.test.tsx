// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";

import { useConfiguration } from "@hooks/Configuration";
import { useAutheliaState } from "@hooks/State";
import { useUserInfoGET } from "@hooks/UserInfo";
import { getUserSessionElevation } from "@services/UserSessionElevation";
import SecurityView from "@views/Settings/Security/SecurityView";

const mocks = vi.hoisted(() => ({
    configuration: { password_change_disabled: false } as any,
    configurationError: null as Error | null,
    createErrorNotification: vi.fn(),
    createSuccessNotification: vi.fn(),
    navigate: vi.fn(),
    params: {} as Record<string, string>,
    state: { username: "johndoe" } as any,
    userInfo: { display_name: "John Doe", emails: ["john@example.com"] } as any,
    userInfoError: null as Error | null,
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@hooks/QueryParam", () => ({
    usePortalSearch: () => mocks.params,
}));

vi.mock("@tanstack/react-router", () => ({
    useNavigate: () => mocks.navigate,
}));

vi.mock("@hooks/Configuration", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return {
        useConfiguration: vi.fn(() => mockQueryResult(mocks.configuration, { error: mocks.configurationError })),
    };
});

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mocks.createErrorNotification,
        createSuccessNotification: mocks.createSuccessNotification,
    }),
}));

vi.mock("@hooks/State", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return { useAutheliaState: vi.fn(() => mockQueryResult(mocks.state)) };
});

vi.mock("@hooks/UserInfo", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return { useUserInfoGET: vi.fn(() => mockQueryResult(mocks.userInfo, { error: mocks.userInfoError })) };
});

vi.mock("@services/UserSessionElevation", () => ({
    getUserSessionElevation: vi.fn(),
}));

vi.mock("@views/Settings/Common/IdentityVerificationDialog", () => ({
    default: (props: any) => (
        <div data-testid="identity-dialog" data-opening={String(props.opening)}>
            <button data-testid="iv-closed-ok" onClick={() => props.handleClosed(true)} />
            <button data-testid="iv-closed-cancel" onClick={() => props.handleClosed(false)} />
            <button data-testid="iv-opened" onClick={() => props.handleOpened()} />
        </div>
    ),
}));

vi.mock("@views/Settings/Common/SecondFactorDialog", () => ({
    default: (props: any) => (
        <div
            data-testid="second-factor-dialog"
            data-opening={String(props.opening)}
            data-elevation={JSON.stringify(props.elevation ?? null)}
            data-display-name={props.info?.display_name ?? ""}
        >
            <button data-testid="sf-closed-ok-changed" onClick={() => props.handleClosed(true, true)} />
            <button data-testid="sf-closed-ok-unchanged" onClick={() => props.handleClosed(true, false)} />
            <button data-testid="sf-closed-cancel" onClick={() => props.handleClosed(false, false)} />
            <button data-testid="sf-opened" onClick={() => props.handleOpened()} />
        </div>
    ),
}));

vi.mock("@views/Settings/Security/ChangePasswordDialog", () => ({
    default: (props: any) => (
        <div data-testid="change-password-dialog" data-open={String(props.open)} data-username={props.username}>
            <button data-testid="pw-close" onClick={() => props.setClosed()} />
        </div>
    ),
}));

vi.mock("@views/Settings/Security/SignOutSessionsDialog", () => ({
    default: (props: any) => (
        <div data-testid="sign-out-sessions-dialog" data-open={String(props.open)}>
            <button data-testid="so-close" onClick={() => props.setClosed()} />
        </div>
    ),
}));

const getElevationMock = vi.mocked(getUserSessionElevation);

const elevated = { elevated: true, skip_second_factor: false } as any;
const notElevated = { elevated: false, skip_second_factor: false } as any;
const skipSecondFactor = { elevated: false, skip_second_factor: true } as any;

function getChangePasswordButton() {
    return document.getElementById("change-password-button") as HTMLButtonElement;
}

beforeEach(() => {
    vi.clearAllMocks();
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.spyOn(console, "error").mockImplementation(() => {});
    mocks.configuration = { password_change_disabled: false };
    mocks.configurationError = null;
    mocks.userInfo = { display_name: "John Doe", emails: ["john@example.com"] };
    mocks.userInfoError = null;
    mocks.state = { username: "johndoe" };
    mocks.params = {};
    mocks.navigate.mockResolvedValue(undefined);
    getElevationMock.mockResolvedValue(elevated);
});

afterEach(() => {
    vi.restoreAllMocks();
});

describe("second factor", () => {
    it.each([
        ["changing the password", "change-password-button"],
        ["signing out the other sessions", "sign-out-sessions-button"],
    ])("is required for %s when the user has one, even when already elevated", async (_name, id) => {
        getElevationMock.mockResolvedValue({
            ...elevated,
            can_skip_second_factor: true,
            require_second_factor: false,
            require_second_factor_sessions: true,
        });

        render(<SecurityView />);

        await act(async () => {
            fireEvent.click(document.getElementById(id) as HTMLButtonElement);
        });

        expect(JSON.parse(screen.getByTestId("second-factor-dialog").dataset.elevation as string)).toMatchObject({
            can_skip_second_factor: false,
            require_second_factor: true,
        });
    });
});

describe("rendering", () => {
    it("renders user info and change password button", () => {
        render(<SecurityView />);
        expect(screen.getByText("Display Name: John Doe")).toBeInTheDocument();
        expect(screen.getByText("Change Password")).toBeInTheDocument();
    });

    it("renders dialogs", () => {
        render(<SecurityView />);
        expect(screen.getByTestId("identity-dialog")).toBeInTheDocument();
        expect(screen.getByTestId("second-factor-dialog")).toBeInTheDocument();
        expect(screen.getByTestId("change-password-dialog")).toBeInTheDocument();
    });

    it("queries the user info, state and configuration", () => {
        render(<SecurityView />);
        expect(useUserInfoGET).toHaveBeenCalledWith();
        expect(useAutheliaState).toHaveBeenCalledWith();
        expect(useConfiguration).toHaveBeenCalledWith();
    });

    it("shows the primary email address", () => {
        render(<SecurityView />);
        expect(screen.getByText("john@example.com")).toBeInTheDocument();
    });

    it("lists additional email addresses", () => {
        mocks.userInfo = {
            display_name: "John Doe",
            emails: ["john@example.com", "j.doe@example.com", "jd@example.com"],
            groups: [],
        };

        render(<SecurityView />);

        expect(screen.getByText("j.doe@example.com")).toBeInTheDocument();
        expect(screen.getByText("jd@example.com")).toBeInTheDocument();
    });

    it("does not list additional emails when only one exists", () => {
        render(<SecurityView />);
        expect(document.querySelector("ul")).toBeNull();
    });

    it("tolerates missing user info", () => {
        mocks.userInfo = undefined;

        render(<SecurityView />);

        expect(screen.getByText("Change Password")).toBeInTheDocument();
        expect(screen.getByTestId("change-password-dialog")).toHaveAttribute("data-username", "");
    });

    it("tolerates user info without email addresses", () => {
        mocks.userInfo = { display_name: "John Doe", emails: [] };

        render(<SecurityView />);

        expect(screen.getByText("Email:")).toBeInTheDocument();
    });

    it("passes the display name to the dialogs", () => {
        render(<SecurityView />);
        expect(screen.getByTestId("change-password-dialog")).toHaveAttribute("data-username", "John Doe");
        expect(screen.getByTestId("second-factor-dialog")).toHaveAttribute("data-display-name", "John Doe");
    });
});

describe("configuration gating", () => {
    it("enables the button when password change is allowed", () => {
        render(<SecurityView />);
        expect(getChangePasswordButton()).not.toBeDisabled();
    });

    it("disables the button when the administrator disabled password change", () => {
        mocks.configuration = { password_change_disabled: true };

        render(<SecurityView />);

        expect(getChangePasswordButton()).toBeDisabled();
    });

    it("disables the button while the configuration is unavailable", () => {
        mocks.configuration = undefined;

        render(<SecurityView />);

        expect(getChangePasswordButton()).toBeDisabled();
    });
});

describe("fetch errors", () => {
    it("notifies when the user info cannot be retrieved", () => {
        mocks.userInfoError = new Error("boom");

        render(<SecurityView />);

        expect(mocks.createErrorNotification).toHaveBeenCalledWith("There was an issue retrieving user preferences");
    });

    it("notifies when the configuration cannot be retrieved", () => {
        mocks.configurationError = new Error("boom");

        render(<SecurityView />);

        expect(mocks.createErrorNotification).toHaveBeenCalledWith("There was an issue retrieving configuration");
    });
});

describe("password change flow", () => {
    it("requests elevation when the button is pressed", async () => {
        render(<SecurityView />);

        fireEvent.click(getChangePasswordButton());

        await waitFor(() => expect(getElevationMock).toHaveBeenCalled());
        expect(screen.getByTestId("second-factor-dialog")).toHaveAttribute("data-opening", "true");
    });

    it("logs elevation lookup failures", async () => {
        getElevationMock.mockRejectedValue(new Error("boom"));

        render(<SecurityView />);

        fireEvent.click(getChangePasswordButton());

        await waitFor(() => expect(console.error).toHaveBeenCalled());
    });

    it("opens the change password dialog when already elevated", async () => {
        render(<SecurityView />);

        fireEvent.click(getChangePasswordButton());
        await waitFor(() =>
            expect(screen.getByTestId("second-factor-dialog")).toHaveAttribute(
                "data-elevation",
                JSON.stringify(elevated),
            ),
        );

        fireEvent.click(screen.getByTestId("sf-closed-ok-unchanged"));

        await waitFor(() => expect(screen.getByTestId("change-password-dialog")).toHaveAttribute("data-open", "true"));
    });

    it("treats skip_second_factor as elevated", async () => {
        getElevationMock.mockResolvedValue(skipSecondFactor);

        render(<SecurityView />);

        fireEvent.click(getChangePasswordButton());
        await waitFor(() =>
            expect(screen.getByTestId("second-factor-dialog")).toHaveAttribute(
                "data-elevation",
                JSON.stringify(skipSecondFactor),
            ),
        );

        fireEvent.click(screen.getByTestId("sf-closed-ok-unchanged"));

        await waitFor(() => expect(screen.getByTestId("change-password-dialog")).toHaveAttribute("data-open", "true"));
    });

    it("asks for identity verification when not elevated", async () => {
        getElevationMock.mockResolvedValue(notElevated);

        render(<SecurityView />);

        fireEvent.click(getChangePasswordButton());
        await waitFor(() => expect(getElevationMock).toHaveBeenCalled());

        fireEvent.click(screen.getByTestId("sf-closed-ok-unchanged"));

        await waitFor(() => expect(screen.getByTestId("identity-dialog")).toHaveAttribute("data-opening", "true"));
    });

    it("re-checks elevation when the dialog reports a change", async () => {
        getElevationMock.mockResolvedValueOnce(notElevated).mockResolvedValueOnce(elevated);

        render(<SecurityView />);

        fireEvent.click(getChangePasswordButton());
        await waitFor(() => expect(getElevationMock).toHaveBeenCalledTimes(1));

        fireEvent.click(screen.getByTestId("sf-closed-ok-changed"));

        await waitFor(() => expect(getElevationMock).toHaveBeenCalledTimes(2));
        await waitFor(() => expect(screen.getByTestId("change-password-dialog")).toHaveAttribute("data-open", "true"));
    });

    it("asks for identity verification when the refreshed elevation is insufficient", async () => {
        getElevationMock.mockResolvedValue(notElevated);

        render(<SecurityView />);

        fireEvent.click(getChangePasswordButton());
        await waitFor(() => expect(getElevationMock).toHaveBeenCalledTimes(1));

        fireEvent.click(screen.getByTestId("sf-closed-ok-changed"));

        await waitFor(() => expect(screen.getByTestId("identity-dialog")).toHaveAttribute("data-opening", "true"));
    });

    it("notifies when the elevation refresh fails after a change", async () => {
        getElevationMock.mockResolvedValueOnce(elevated).mockRejectedValueOnce(new Error("boom"));

        render(<SecurityView />);

        fireEvent.click(getChangePasswordButton());
        await waitFor(() => expect(getElevationMock).toHaveBeenCalledTimes(1));

        fireEvent.click(screen.getByTestId("sf-closed-ok-changed"));

        await waitFor(() =>
            expect(mocks.createErrorNotification).toHaveBeenCalledWith("Failed to get session elevation status"),
        );
    });

    it("resets the state when the second factor dialog is cancelled", async () => {
        render(<SecurityView />);

        fireEvent.click(getChangePasswordButton());
        await waitFor(() => expect(getElevationMock).toHaveBeenCalled());

        fireEvent.click(screen.getByTestId("sf-closed-cancel"));

        await waitFor(() =>
            expect(screen.getByTestId("second-factor-dialog")).toHaveAttribute("data-opening", "false"),
        );
        expect(console.warn).toHaveBeenCalled();
        expect(screen.getByTestId("change-password-dialog")).toHaveAttribute("data-open", "false");
    });

    it("clears the second factor opening flag once it opens", async () => {
        render(<SecurityView />);

        fireEvent.click(getChangePasswordButton());
        await waitFor(() => expect(screen.getByTestId("second-factor-dialog")).toHaveAttribute("data-opening", "true"));

        fireEvent.click(screen.getByTestId("sf-opened"));

        await waitFor(() =>
            expect(screen.getByTestId("second-factor-dialog")).toHaveAttribute("data-opening", "false"),
        );
    });

    it("opens the change password dialog once identity is verified", async () => {
        getElevationMock.mockResolvedValue(notElevated);

        render(<SecurityView />);

        fireEvent.click(getChangePasswordButton());
        await waitFor(() => expect(getElevationMock).toHaveBeenCalled());
        fireEvent.click(screen.getByTestId("sf-closed-ok-unchanged"));
        await waitFor(() => expect(screen.getByTestId("identity-dialog")).toHaveAttribute("data-opening", "true"));

        fireEvent.click(screen.getByTestId("iv-closed-ok"));

        await waitFor(() => expect(screen.getByTestId("change-password-dialog")).toHaveAttribute("data-open", "true"));
    });

    it("resets the state when identity verification is cancelled", async () => {
        getElevationMock.mockResolvedValue(notElevated);

        render(<SecurityView />);

        fireEvent.click(getChangePasswordButton());
        await waitFor(() => expect(getElevationMock).toHaveBeenCalled());
        fireEvent.click(screen.getByTestId("sf-closed-ok-unchanged"));
        await waitFor(() => expect(screen.getByTestId("identity-dialog")).toHaveAttribute("data-opening", "true"));

        fireEvent.click(screen.getByTestId("iv-closed-cancel"));

        await waitFor(() => expect(screen.getByTestId("identity-dialog")).toHaveAttribute("data-opening", "false"));
        expect(screen.getByTestId("change-password-dialog")).toHaveAttribute("data-open", "false");
    });

    it("clears the identity verification opening flag once it opens", async () => {
        getElevationMock.mockResolvedValue(notElevated);

        render(<SecurityView />);

        fireEvent.click(getChangePasswordButton());
        await waitFor(() => expect(getElevationMock).toHaveBeenCalled());
        fireEvent.click(screen.getByTestId("sf-closed-ok-unchanged"));
        await waitFor(() => expect(screen.getByTestId("identity-dialog")).toHaveAttribute("data-opening", "true"));

        fireEvent.click(screen.getByTestId("iv-opened"));

        await waitFor(() => expect(screen.getByTestId("identity-dialog")).toHaveAttribute("data-opening", "false"));
    });

    it("resets the state when the change password dialog closes", async () => {
        render(<SecurityView />);

        fireEvent.click(getChangePasswordButton());
        await waitFor(() =>
            expect(screen.getByTestId("second-factor-dialog")).toHaveAttribute(
                "data-elevation",
                JSON.stringify(elevated),
            ),
        );
        fireEvent.click(screen.getByTestId("sf-closed-ok-unchanged"));
        await waitFor(() => expect(screen.getByTestId("change-password-dialog")).toHaveAttribute("data-open", "true"));

        fireEvent.click(screen.getByTestId("pw-close"));

        await waitFor(() => expect(screen.getByTestId("change-password-dialog")).toHaveAttribute("data-open", "false"));
    });
});

it("renders the username and display name", () => {
    render(<SecurityView />);
    expect(screen.getByText("Username: johndoe")).toBeInTheDocument();
    expect(screen.getByText("Display Name: John Doe")).toBeInTheDocument();
    expect(screen.getByText("john@example.com")).toBeInTheDocument();
});

it("renders an empty username while the state is unknown", () => {
    mocks.state = undefined;
    render(<SecurityView />);
    expect(screen.getByText("Username:")).toBeInTheDocument();
});

describe("sign out sessions flow", () => {
    const open = () => {
        render(<SecurityView />);
        fireEvent.click(screen.getByRole("button", { name: "Sign Out Other Sessions" }));
    };

    it("is available when password change is disabled", () => {
        mocks.configuration = { password_change_disabled: true };

        render(<SecurityView />);

        expect(screen.getByRole("button", { name: "Sign Out Other Sessions" })).not.toBeDisabled();
    });

    it("opens only the sign out dialog when already elevated", async () => {
        open();

        await waitFor(() =>
            expect(screen.getByTestId("second-factor-dialog")).toHaveAttribute(
                "data-elevation",
                JSON.stringify(elevated),
            ),
        );
        expect(screen.getByTestId("sign-out-sessions-dialog")).toHaveAttribute("data-open", "false");

        fireEvent.click(screen.getByTestId("sf-closed-ok-unchanged"));

        expect(screen.getByTestId("sign-out-sessions-dialog")).toHaveAttribute("data-open", "true");
        expect(screen.getByTestId("change-password-dialog")).toHaveAttribute("data-open", "false");
    });

    it("opens the sign out dialog once identity is verified", async () => {
        getElevationMock.mockResolvedValue(notElevated);

        open();

        await waitFor(() =>
            expect(screen.getByTestId("second-factor-dialog")).toHaveAttribute(
                "data-elevation",
                JSON.stringify(notElevated),
            ),
        );
        fireEvent.click(screen.getByTestId("sf-closed-ok-unchanged"));

        expect(screen.getByTestId("identity-dialog")).toHaveAttribute("data-opening", "true");
        expect(screen.getByTestId("sign-out-sessions-dialog")).toHaveAttribute("data-open", "false");

        fireEvent.click(screen.getByTestId("iv-closed-ok"));

        expect(screen.getByTestId("sign-out-sessions-dialog")).toHaveAttribute("data-open", "true");
    });

    it("does not open the sign out dialog when the second factor dialog is cancelled", async () => {
        open();

        await waitFor(() => expect(getElevationMock).toHaveBeenCalled());
        fireEvent.click(screen.getByTestId("sf-closed-cancel"));

        expect(screen.getByTestId("sign-out-sessions-dialog")).toHaveAttribute("data-open", "false");
    });

    it("starts when requested by the address, but only opens once the user has elevated", async () => {
        mocks.params = { flow: "openid_connect", sign_out: "true" };

        render(<SecurityView />);

        await waitFor(() =>
            expect(screen.getByTestId("second-factor-dialog")).toHaveAttribute(
                "data-elevation",
                JSON.stringify(elevated),
            ),
        );
        expect(screen.getByTestId("second-factor-dialog")).toHaveAttribute("data-opening", "true");
        expect(screen.getByTestId("sign-out-sessions-dialog")).toHaveAttribute("data-open", "false");
        expect(mocks.navigate).toHaveBeenCalledWith({
            replace: true,
            search: { flow: "openid_connect" },
            to: "/settings/security",
        });

        fireEvent.click(screen.getByTestId("sf-closed-ok-unchanged"));

        expect(screen.getByTestId("sign-out-sessions-dialog")).toHaveAttribute("data-open", "true");
    });

    it("waits for the user info before it starts when requested by the address", () => {
        mocks.params = { sign_out: "true" };
        mocks.userInfo = undefined;

        render(<SecurityView />);

        expect(getElevationMock).not.toHaveBeenCalled();
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("does not start unless requested", () => {
        render(<SecurityView />);

        expect(getElevationMock).not.toHaveBeenCalled();
    });

    it("closes the sign out dialog", async () => {
        open();

        await waitFor(() =>
            expect(screen.getByTestId("second-factor-dialog")).toHaveAttribute(
                "data-elevation",
                JSON.stringify(elevated),
            ),
        );
        fireEvent.click(screen.getByTestId("sf-closed-ok-unchanged"));
        fireEvent.click(screen.getByTestId("so-close"));

        expect(screen.getByTestId("sign-out-sessions-dialog")).toHaveAttribute("data-open", "false");
    });
});

it.each([
    ["sign out", ["change-password-button", "sign-out-sessions-button"], "sign-out-sessions-dialog"],
    ["change password", ["sign-out-sessions-button", "change-password-button"], "change-password-dialog"],
])("opens only the %s dialog when it was the last action chosen while elevating", async (_, buttons, expected) => {
    render(<SecurityView />);

    for (const id of buttons) {
        fireEvent.click(document.getElementById(id)!);
    }

    await waitFor(() =>
        expect(screen.getByTestId("second-factor-dialog")).toHaveAttribute("data-elevation", JSON.stringify(elevated)),
    );

    fireEvent.click(screen.getByTestId("sf-closed-ok-unchanged"));

    for (const id of ["sign-out-sessions-dialog", "change-password-dialog"]) {
        expect(screen.getByTestId(id)).toHaveAttribute("data-open", String(id === expected));
    }
});
