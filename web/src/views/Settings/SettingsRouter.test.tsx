// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router";

import { useAutheliaState } from "@hooks/State";
import { useUserInfoGET } from "@hooks/UserInfo";
import SettingsRouter from "@views/Settings/SettingsRouter";

const mockNavigate = vi.fn();

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@hooks/State", () => ({
    useAutheliaState: vi.fn(),
}));

vi.mock("@hooks/UserInfo", () => ({
    useUserInfoGET: vi.fn(),
}));

vi.mock("@hooks/RouterNavigate", () => ({
    useRouterNavigate: () => mockNavigate,
}));

vi.mock("@constants/Routes", () => ({
    IndexRoute: "/",
    SecuritySubRoute: "/security",
    SettingsExternalIdentitySubRoute: "/external-identity",
    SettingsRoute: "/settings",
    SettingsTwoFactorAuthenticationSubRoute: "/two-factor-authentication",
}));

vi.mock("@layouts/SettingsLayout", () => ({
    default: (props: any) => <div data-testid="settings-layout">{props.children}</div>,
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

vi.mock("@views/Settings/ExternalIdentity/ExternalIdentityView", () => ({
    default: () => <div data-testid="openid-connect-view" />,
}));

const userInfo = (requireSecondFactor: boolean) => ({
    display_name: "test",
    emails: [],
    has_duo: false,
    has_totp: true,
    has_webauthn: false,
    method: 1,
    settings_require_second_factor: requireSecondFactor,
});

const mockFetchUserInfo = vi.fn();

beforeEach(() => {
    mockNavigate.mockReset();
    mockFetchUserInfo.mockReset();
    vi.mocked(useUserInfoGET).mockReturnValue([userInfo(false), mockFetchUserInfo, false, undefined]);
    document.body.dataset.externalidentitylogin = "false";
});

afterEach(() => {
    document.body.dataset.externalidentitylogin = "false";
});

const renderSettings = async () => {
    await act(async () => {
        render(
            <MemoryRouter initialEntries={["/settings"]}>
                <Routes>
                    <Route path="/settings/*" element={<SettingsRouter />} />
                </Routes>
            </MemoryRouter>,
        );
    });
};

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

it("one factor state renders the settings when a second factor is not required", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    await renderSettings();
    expect(mockFetchUserInfo).toHaveBeenCalled();
    expect(mockNavigate).not.toHaveBeenCalled();
    expect(screen.getByTestId("settings-view")).toBeInTheDocument();
    expect(screen.getByTestId("settings-layout")).toBeInTheDocument();
});

it("one factor state calls navigate to index route when a second factor is required", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    vi.mocked(useUserInfoGET).mockReturnValue([userInfo(true), mockFetchUserInfo, false, undefined]);
    await renderSettings();
    expect(mockNavigate).toHaveBeenCalledWith("/");
    expect(screen.queryByTestId("settings-view")).not.toBeInTheDocument();
    expect(screen.queryByTestId("settings-layout")).not.toBeInTheDocument();
});

it("one factor state calls navigate to index route when the user info can't be fetched", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    vi.mocked(useUserInfoGET).mockReturnValue([undefined, mockFetchUserInfo, false, new Error("test")]);
    await renderSettings();
    expect(mockNavigate).toHaveBeenCalledWith("/");
    expect(screen.queryByTestId("settings-view")).not.toBeInTheDocument();
    expect(screen.queryByTestId("settings-layout")).not.toBeInTheDocument();
});

it("one factor state renders nothing until the user info is fetched", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 1, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    vi.mocked(useUserInfoGET).mockReturnValue([undefined, mockFetchUserInfo, true, undefined]);
    await renderSettings();
    expect(mockNavigate).not.toHaveBeenCalled();
    expect(screen.queryByTestId("settings-view")).not.toBeInTheDocument();
    expect(screen.queryByTestId("settings-layout")).not.toBeInTheDocument();
});

it("two factor state renders the settings without fetching the user info", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.mocked(useAutheliaState).mockReturnValue([
        { authentication_level: 2, factor_knowledge: true, username: "test" },
        vi.fn(),
        false,
        undefined,
    ]);
    vi.mocked(useUserInfoGET).mockReturnValue([undefined, mockFetchUserInfo, false, undefined]);
    await renderSettings();
    expect(mockFetchUserInfo).not.toHaveBeenCalled();
    expect(mockNavigate).not.toHaveBeenCalled();
    expect(screen.getByTestId("settings-view")).toBeInTheDocument();
    expect(screen.getByTestId("settings-layout")).toBeInTheDocument();
});
