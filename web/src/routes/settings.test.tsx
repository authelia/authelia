// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { act, render, screen, waitFor } from "@testing-library/react";

import { stateQueryKey } from "@hooks/State";
import { createAppRouter } from "@root/router";
import { queryClient } from "@services/QueryClient";
import { getState } from "@services/State";
import { getUserInfo } from "@services/UserInfo";

vi.mock("@services/State", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@services/State")>()),
    getState: vi.fn(),
}));

vi.mock("@services/UserInfo", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@services/UserInfo")>()),
    getUserInfo: vi.fn(),
}));

vi.mock("@views/LoginPortal/LoginPortal", () => ({
    AuthenticatedRouteView: () => null,
    default: () => <div data-testid="index-view" />,
    ExternalIdentityLinkView: () => null,
    FirstFactorView: () => null,
    SecondFactorView: () => null,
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

vi.mock("@views/Settings/TwoFactorAuthentication/TwoFactorAuthenticationView", async () => {
    const { useState } = await import("react");
    let mounts = 0;

    const TwoFactorAuthenticationView = () => {
        const [mount] = useState(() => ++mounts);

        return <div data-testid="2fa-view" data-mount={mount} />;
    };

    return { default: TwoFactorAuthenticationView };
});

vi.mock("@views/Settings/Common/AdminElevationGate", () => ({
    default: (props: any) => <div data-testid="admin-elevation-gate">{props.children}</div>,
}));

vi.mock("@views/Settings/UserManagement/UserManagementView", () => ({
    default: () => <div data-testid="user-management-view" />,
}));

vi.mock("@views/Settings/UserManagement/GroupManagementView", () => ({
    default: () => <div data-testid="group-management-view" />,
}));

vi.mock("@views/Settings/ExternalIdentity/ExternalIdentityView", () => ({
    default: () => <div data-testid="openid-connect-view" />,
}));

const signedIn = { authentication_level: 1, factor_knowledge: true, username: "john" };

async function renderSettings(path: string) {
    const router = createAppRouter(createMemoryHistory({ initialEntries: [path] }));

    await router.load();

    render(
        <QueryClientProvider client={queryClient}>
            <RouterProvider router={router} />
        </QueryClientProvider>,
    );

    return { router };
}

beforeEach(() => {
    queryClient.clear();
    vi.mocked(getState).mockReset().mockResolvedValue(signedIn);
    vi.mocked(getUserInfo)
        .mockReset()
        .mockResolvedValue({
            administration: { group_management: true, user_management: true },
        } as any);
    document.body.dataset.basepath = "";
    document.body.dataset.externalidentitylogin = "true";
});

it.each([
    ["/settings", "settings-view"],
    ["/settings/security", "security-view"],
    ["/settings/two-factor-authentication", "2fa-view"],
    ["/settings/external-identity", "openid-connect-view"],
])("renders the %s outlet inside the settings layout", async (path, testId) => {
    await renderSettings(path);

    expect(await screen.findByTestId(testId)).toBeInTheDocument();
    expect(screen.getByTestId("settings-layout")).toContainElement(screen.getByTestId(testId));
});

it("renders the user management view on its route", async () => {
    await renderSettings("/settings/users");

    expect(await screen.findByTestId("user-management-view")).toBeInTheDocument();
    expect(screen.getByTestId("admin-elevation-gate")).toContainElement(screen.getByTestId("user-management-view"));
    expect(screen.getByTestId("settings-layout")).toContainElement(screen.getByTestId("admin-elevation-gate"));
});

it("renders the group management view on its route", async () => {
    await renderSettings("/settings/groups");

    expect(await screen.findByTestId("group-management-view")).toBeInTheDocument();
    expect(screen.getByTestId("admin-elevation-gate")).toContainElement(screen.getByTestId("group-management-view"));
    expect(screen.getByTestId("settings-layout")).toContainElement(screen.getByTestId("admin-elevation-gate"));
});

it.each([
    ["the session ends", () => vi.mocked(getState).mockResolvedValue({ authentication_level: 0 } as any)],
    ["the state cannot be retrieved", () => vi.mocked(getState).mockRejectedValue(new Error("failed"))],
])("sends the user to the index when %s on a settings page", async (_, change) => {
    const { router } = await renderSettings("/settings/security?rd=x");

    expect(await screen.findByTestId("security-view")).toBeInTheDocument();
    await waitFor(() => expect(getState).toHaveBeenCalled());
    await act(async () => {
        await queryClient.refetchQueries({ queryKey: stateQueryKey });
    });
    expect(router.state.location.pathname).toBe("/settings/security");

    change();
    await act(async () => {
        await queryClient.refetchQueries({ queryKey: stateQueryKey });
    });

    expect(await screen.findByTestId("index-view")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/");
    expect(router.state.location.search).toEqual({ rd: "x" });
});

it.each([
    ["is not required", false, "settings-view"],
    ["is required", true, "index-view"],
])("at one factor renders the settings only when a second factor %s", async (_, required, testId) => {
    vi.mocked(getUserInfo).mockResolvedValue({ settings_require_second_factor: required } as any);

    const { router } = await renderSettings("/settings");

    expect(await screen.findByTestId(testId)).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(required ? "/" : "/settings");
});

it("at one factor sends the user to the index when the user info cannot be retrieved", async () => {
    vi.mocked(getUserInfo).mockRejectedValue(new Error("failed"));
    vi.spyOn(console, "error").mockImplementation(() => {});

    const { router } = await renderSettings("/settings");

    expect(await screen.findByTestId("index-view")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/");
});

it("at two factor renders the settings without retrieving the user info", async () => {
    vi.mocked(getState).mockResolvedValue({ ...signedIn, authentication_level: 2 });
    vi.mocked(getUserInfo).mockResolvedValue({ settings_require_second_factor: true } as any);

    await renderSettings("/settings");

    expect(await screen.findByTestId("settings-view")).toBeInTheDocument();
    expect(getUserInfo).not.toHaveBeenCalled();
});

it("remounts the settings page when another user signs in, but not when the same user is refreshed", async () => {
    await renderSettings("/settings/two-factor-authentication");
    const mount = () => screen.getByTestId("2fa-view").getAttribute("data-mount");

    await screen.findByTestId("2fa-view");
    await waitFor(() => expect(getState).toHaveBeenCalled());
    const first = mount();

    await act(async () => {
        await queryClient.refetchQueries({ queryKey: stateQueryKey });
    });
    expect(mount()).toBe(first);

    vi.mocked(getState).mockResolvedValue({ ...signedIn, username: "jane" });
    await act(async () => {
        await queryClient.refetchQueries({ queryKey: stateQueryKey });
    });

    await waitFor(() => expect(mount()).not.toBe(first));
});
