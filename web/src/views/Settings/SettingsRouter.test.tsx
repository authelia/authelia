// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";

import { useAutheliaState } from "@hooks/State";
import SettingsRouter from "@views/Settings/SettingsRouter";

const mockNavigate = vi.fn();

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@hooks/State", () => ({
    useAutheliaState: vi.fn(),
}));

vi.mock("@hooks/RouterNavigate", () => ({
    useRouterNavigate: () => mockNavigate,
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

vi.mock("@layouts/SettingsLayout", () => ({
    default: (props: any) => <div>{props.children}</div>,
}));

vi.mock("@views/Settings/SettingsView", () => ({
    default: () => <div data-testid="settings-view" />,
}));

vi.mock("@views/Settings/Security/SecurityView", () => ({
    default: () => <div data-testid="security-view" />,
}));

vi.mock("@views/Settings/TwoFactorAuthentication/TwoFactorAuthenticationView", () => ({
    default: () => <div data-testid="2fa-view" />,
}));

vi.mock("@views/Settings/Common/AdminElevationGate", () => ({
    default: (props: any) => <div data-testid="admin-elevation-gate">{props.children}</div>,
}));

vi.mock("@views/Settings/UserManagement/UserManagementView", () => ({
    default: () => <div data-testid="user-management-view" />,
}));

vi.mock("@views/Settings/UserManagement/GroupManagementView", () => ({
    default: () => <div data-testid="group-management-view" />,
}));

const mocks = vi.hoisted(() => ({
    fetchUserInfo: vi.fn(),
    userInfo: {
        administration: { group_management: true, user_management: true },
        display_name: "John",
        emails: [],
        has_duo: false,
        has_totp: false,
        has_webauthn: false,
        method: 1,
    } as any,
    userInfoError: undefined as Error | undefined,
}));

vi.mock("@hooks/UserInfo", () => ({
    useUserInfoGET: () => [mocks.userInfo, mocks.fetchUserInfo, false, mocks.userInfoError],
}));

vi.mock("@views/Settings/ExternalIdentity/ExternalIdentityView", () => ({
    default: () => <div data-testid="openid-connect-view" />,
}));

beforeEach(() => {
    mockNavigate.mockReset();
    mocks.userInfo = {
        administration: { group_management: true, user_management: true },
        display_name: "John",
        emails: [],
        has_duo: false,
        has_totp: false,
        has_webauthn: false,
        method: 1,
    };
    mocks.userInfoError = undefined;
    mocks.fetchUserInfo.mockReset();
    document.body.dataset.externalidentitylogin = "false";
});

afterEach(() => {
    document.body.dataset.externalidentitylogin = "false";
});

afterEach(() => {
    vi.restoreAllMocks();
});

it("renders without crashing", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    await act(async () => {
        render(
            <MemoryRouter initialEntries={["/settings"]}>
                <SettingsRouter />
            </MemoryRouter>,
        );
    });
});

it("unauthenticated state calls navigate to index route", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 0, factor_knowledge: false, username: "" },
        vi.fn(),
        false,
        undefined,
    ]);
    await act(async () => {
        render(
            <MemoryRouter initialEntries={["/settings"]}>
                <SettingsRouter />
            </MemoryRouter>,
        );
    });
    expect(mockNavigate).toHaveBeenCalledWith("/");
});

it("fetchStateError calls navigate to index route", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([undefined, vi.fn(), false, new Error("test")]);
    await act(async () => {
        render(
            <MemoryRouter initialEntries={["/settings"]}>
                <SettingsRouter />
            </MemoryRouter>,
        );
    });
    expect(mockNavigate).toHaveBeenCalledWith("/");
});

it("authenticated state does not call navigate", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    await act(async () => {
        render(
            <MemoryRouter initialEntries={["/settings"]}>
                <SettingsRouter />
            </MemoryRouter>,
        );
    });
    expect(mockNavigate).not.toHaveBeenCalled();
});

it("renders the user management view on its route", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    await act(async () => {
        render(
            <MemoryRouter initialEntries={["/users"]}>
                <SettingsRouter />
            </MemoryRouter>,
        );
    });
    expect(screen.getByTestId("user-management-view")).toBeInTheDocument();
    expect(screen.getByTestId("admin-elevation-gate")).toContainElement(screen.getByTestId("user-management-view"));
});

it("renders the group management view on its route", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    await act(async () => {
        render(
            <MemoryRouter initialEntries={["/groups"]}>
                <SettingsRouter />
            </MemoryRouter>,
        );
    });
    expect(screen.getByTestId("group-management-view")).toBeInTheDocument();
    expect(screen.getByTestId("admin-elevation-gate")).toContainElement(screen.getByTestId("group-management-view"));
});

it("redirects a non-admin", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    mocks.userInfo = { ...mocks.userInfo, administration: undefined };

    await act(async () => {
        render(
            <MemoryRouter initialEntries={["/users"]}>
                <SettingsRouter />
            </MemoryRouter>,
        );
    });

    expect(screen.queryByTestId("user-management-view")).not.toBeInTheDocument();
    expect(mockNavigate).toHaveBeenCalledWith("/settings");
});

it("redirects the groups route when group management is disabled", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    mocks.userInfo = { ...mocks.userInfo, administration: { group_management: false, user_management: true } };

    await act(async () => {
        render(
            <MemoryRouter initialEntries={["/groups"]}>
                <SettingsRouter />
            </MemoryRouter>,
        );
    });

    expect(screen.queryByTestId("group-management-view")).not.toBeInTheDocument();
    expect(mockNavigate).toHaveBeenCalledWith("/settings");
});

it("redirects the users route when user management is disabled", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    mocks.userInfo = { ...mocks.userInfo, administration: { group_management: true, user_management: false } };

    await act(async () => {
        render(
            <MemoryRouter initialEntries={["/users"]}>
                <SettingsRouter />
            </MemoryRouter>,
        );
    });

    expect(screen.queryByTestId("user-management-view")).not.toBeInTheDocument();
    expect(mockNavigate).toHaveBeenCalledWith("/settings");
});

it("redirects when the user info fetch fails", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    mocks.userInfo = undefined;
    mocks.userInfoError = new Error("boom");

    await act(async () => {
        render(
            <MemoryRouter initialEntries={["/users"]}>
                <SettingsRouter />
            </MemoryRouter>,
        );
    });

    expect(screen.queryByTestId("user-management-view")).not.toBeInTheDocument();
    expect(mockNavigate).toHaveBeenCalledWith("/settings");
});

it("makes no admin request for a non-admin", async () => {
    mocks.userInfo = { ...mocks.userInfo, administration: undefined };
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);

    await act(async () => {
        render(
            <MemoryRouter initialEntries={["/users"]}>
                <SettingsRouter />
            </MemoryRouter>,
        );
    });

    expect(fetchMock).not.toHaveBeenCalled();
    expect(mocks.fetchUserInfo).toHaveBeenCalledOnce();

    vi.unstubAllGlobals();
});

it("does not register the linked accounts route when no provider is configured", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    await act(async () => {
        render(
            <MemoryRouter initialEntries={["/external-identity"]}>
                <SettingsRouter />
            </MemoryRouter>,
        );
    });

    expect(screen.queryByTestId("openid-connect-view")).not.toBeInTheDocument();
});

it("registers the linked accounts route when a provider is configured", async () => {
    document.body.dataset.externalidentitylogin = "true";

    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    await act(async () => {
        render(
            <MemoryRouter initialEntries={["/external-identity"]}>
                <SettingsRouter />
            </MemoryRouter>,
        );
    });

    expect(screen.getByTestId("openid-connect-view")).toBeInTheDocument();
});
