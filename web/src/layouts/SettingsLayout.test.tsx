// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen } from "@testing-library/react";

import { useUserInfoGET } from "@hooks/UserInfo";
import SettingsLayout from "@layouts/SettingsLayout";
import { mockQueryResult } from "@utils/Testing";

const mockNavigate = vi.fn();

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@components/AppBarItemAccountSettings", () => ({
    default: (props: any) =>
        props.userInfo ? (
            <button data-hide-settings={String(props.hideSettings)}>{props.userInfo.display_name}</button>
        ) : null,
}));

vi.mock("@constants/constants", () => ({
    EncodedName: [81, 88, 86, 48, 97, 71, 86, 115, 97, 87, 69, 61],
}));

vi.mock("@constants/Routes", () => ({
    IndexRoute: "/",
    SecuritySubRoute: "/security",
    SettingsExternalIdentitySubRoute: "/external-identity",
    SettingsGroupManagementSubRoute: "/groups",
    SettingsRoute: "/settings",
    SettingsTwoFactorAuthenticationSubRoute: "/two-factor-authentication",
    SettingsUserManagementSubRoute: "/users",
}));

vi.mock("@contexts/AdminElevationContext", () => ({
    default: (props: any) => <div data-testid="admin-elevation-provider">{props.children}</div>,
}));

vi.mock("@hooks/RouterNavigate", () => ({
    useRouterNavigate: () => mockNavigate,
}));

const mocks = vi.hoisted(() => ({
    userInfo: undefined as any,
    userInfoError: null as Error | null,
}));

vi.mock("@hooks/UserInfo", () => ({
    useUserInfoGET: vi.fn(() => mockQueryResult(mocks.userInfo, { error: mocks.userInfoError })),
}));

beforeEach(() => {
    mockNavigate.mockReset();
    mocks.userInfo = undefined;
    mocks.userInfoError = null;
    vi.mocked(useUserInfoGET).mockClear();
    document.body.dataset.externalidentitylogin = "false";
});

afterEach(() => {
    document.body.dataset.externalidentitylogin = "false";
});

it("renders with settings title and menu button", async () => {
    await act(async () => {
        render(<SettingsLayout />);
    });

    expect(screen.getByLabelText("open drawer")).toBeInTheDocument();
    expect(screen.getAllByText("Settings").length).toBeGreaterThanOrEqual(1);
});

it("renders the account menu without a link to the settings once the user is known", async () => {
    mocks.userInfo = { display_name: "John" };

    await act(async () => {
        render(<SettingsLayout />);
    });

    expect(screen.getByText("John")).toHaveAttribute("data-hide-settings", "true");
});

it("renders children", async () => {
    await act(async () => {
        render(
            <SettingsLayout>
                <div data-testid="child">Content</div>
            </SettingsLayout>,
        );
    });

    expect(screen.getByTestId("child")).toBeInTheDocument();
    expect(screen.getByTestId("admin-elevation-provider")).toContainElement(screen.getByTestId("child"));
});

it("renders navigation items", async () => {
    await act(async () => {
        render(<SettingsLayout />);
    });

    await act(async () => {
        fireEvent.click(screen.getByLabelText("open drawer"));
    });

    expect(screen.getByText("Overview")).toBeInTheDocument();
    expect(screen.getByText("Security")).toBeInTheDocument();
    expect(screen.getByText("Two-Factor Authentication")).toBeInTheDocument();
    expect(screen.getAllByText("Close").length).toBeGreaterThanOrEqual(1);
});

it("sets the document title", async () => {
    await act(async () => {
        render(<SettingsLayout />);
    });

    expect(document.title).toContain("Settings");
});

it("navigates when a nav item is clicked", async () => {
    await act(async () => {
        render(<SettingsLayout />);
    });

    await act(async () => {
        fireEvent.click(screen.getByLabelText("open drawer"));
    });

    await act(async () => {
        fireEvent.click(screen.getByText("Security"));
    });

    expect(mockNavigate).toHaveBeenCalledWith("/settings/security");
});

it("does not navigate when the selected nav item is clicked", async () => {
    Object.defineProperty(globalThis, "location", {
        configurable: true,
        value: { pathname: "/settings" },
        writable: true,
    });

    await act(async () => {
        render(<SettingsLayout />);
    });

    await act(async () => {
        fireEvent.click(screen.getByLabelText("open drawer"));
    });

    await act(async () => {
        fireEvent.click(screen.getByText("Overview"));
    });

    expect(mockNavigate).not.toHaveBeenCalled();

    Object.defineProperty(globalThis, "location", {
        configurable: true,
        value: { pathname: "/" },
        writable: true,
    });
});

const userInfo = (administration?: { user_management: boolean; group_management: boolean }) => ({
    administration,
    display_name: "John",
    emails: [],
    has_duo: false,
    has_totp: false,
    has_webauthn: false,
    method: 1,
});

const openDrawer = async () => {
    await act(async () => {
        render(<SettingsLayout />);
    });

    await act(async () => {
        fireEvent.click(screen.getByLabelText("open drawer"));
    });
};

it("fetches only the user info on mount", async () => {
    await act(async () => {
        render(<SettingsLayout />);
    });

    expect(useUserInfoGET).toHaveBeenCalledWith();
});

it("shows admin links from userInfo.administration", async () => {
    mocks.userInfo = userInfo({ group_management: true, user_management: true });

    await openDrawer();

    expect(screen.getByText("User Management")).toBeInTheDocument();
    expect(screen.getByText("Group Management")).toBeInTheDocument();
    expect(document.getElementById("settings-menu-users")).toBeInTheDocument();
    expect(document.getElementById("settings-menu-groups")).toBeInTheDocument();
});

it("hides the management items from a user without administration", async () => {
    mocks.userInfo = userInfo();

    await openDrawer();

    expect(screen.queryByText("User Management")).not.toBeInTheDocument();
    expect(screen.queryByText("Group Management")).not.toBeInTheDocument();
    expect(screen.getByText("Security")).toBeInTheDocument();
});

it("hides only the group management item when group management is disabled", async () => {
    mocks.userInfo = userInfo({ group_management: false, user_management: true });

    await openDrawer();

    expect(screen.getByText("User Management")).toBeInTheDocument();
    expect(screen.queryByText("Group Management")).not.toBeInTheDocument();
});

it("hides only the user management item when user management is disabled", async () => {
    mocks.userInfo = userInfo({ group_management: true, user_management: false });

    await openDrawer();

    expect(screen.queryByText("User Management")).not.toBeInTheDocument();
    expect(screen.getByText("Group Management")).toBeInTheDocument();
});

it("hides the management items while the user info is not loaded", async () => {
    mocks.userInfo = undefined;

    await openDrawer();

    expect(screen.queryByText("User Management")).not.toBeInTheDocument();
});

it("hides the management items when the user info fetch fails", async () => {
    mocks.userInfo = userInfo({ group_management: true, user_management: true });
    mocks.userInfoError = new Error("boom");

    await openDrawer();

    expect(screen.queryByText("User Management")).not.toBeInTheDocument();
});

it("navigates to the user management route when its item is clicked", async () => {
    mocks.userInfo = userInfo({ group_management: true, user_management: true });

    await openDrawer();

    await act(async () => {
        fireEvent.click(screen.getByText("User Management"));
    });

    expect(mockNavigate).toHaveBeenCalledWith("/settings/users");

    await act(async () => {
        fireEvent.click(screen.getByLabelText("open drawer"));
    });

    await act(async () => {
        fireEvent.click(screen.getByText("Group Management"));
    });

    expect(mockNavigate).toHaveBeenCalledWith("/settings/groups");
});

it("does not render the linked accounts nav item when no provider is configured", async () => {
    await act(async () => {
        render(<SettingsLayout />);
    });

    await act(async () => {
        fireEvent.click(screen.getByLabelText("open drawer"));
    });

    expect(screen.queryByText("Linked Accounts")).not.toBeInTheDocument();
});

it("renders the linked accounts nav item when a provider is configured", async () => {
    document.body.dataset.externalidentitylogin = "true";

    await act(async () => {
        render(<SettingsLayout />);
    });

    await act(async () => {
        fireEvent.click(screen.getByLabelText("open drawer"));
    });

    expect(screen.getByText("Linked Accounts")).toBeInTheDocument();
});
