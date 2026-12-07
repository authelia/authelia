// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ReactNode } from "react";

import { QueryClientProvider } from "@tanstack/react-query";
import {
    Outlet,
    RouterProvider,
    createMemoryHistory,
    createRootRoute,
    createRoute,
    createRouter,
} from "@tanstack/react-router";
import { act, render, screen } from "@testing-library/react";

import { stateQueryKey } from "@hooks/State";
import { PortalSearch, parseSearch, stringifySearch } from "@root/router/Search";
import { getState } from "@services/State";
import { createTestQueryClient } from "@utils/Testing";
import SettingsRouter, {
    ExternalIdentityView,
    GroupManagementRouteView,
    SecurityView,
    SettingsView,
    TwoFactorAuthenticationView,
    UserManagementRouteView,
} from "@views/Settings/SettingsRouter";

vi.mock("@services/State", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@services/State")>()),
    getState: vi.fn(),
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

async function renderSettings(path: string) {
    const rootRoute = createRootRoute({
        component: Outlet,
        validateSearch: (search: Record<string, unknown>) => search as PortalSearch,
    });
    const settingsRoute = createRoute({
        component: SettingsRouter,
        getParentRoute: () => rootRoute,
        path: "/settings",
    });
    const child = (path: string, component: () => ReactNode) =>
        createRoute({ component, getParentRoute: () => settingsRoute, path });
    const router = createRouter({
        history: createMemoryHistory({ initialEntries: [path] }),
        parseSearch,
        routeTree: rootRoute.addChildren([
            createRoute({
                component: () => <div data-testid="index-view" />,
                getParentRoute: () => rootRoute,
                path: "/",
            }),
            settingsRoute.addChildren([
                child("/", SettingsView),
                child("/security", SecurityView),
                child("/two-factor-authentication", TwoFactorAuthenticationView),
                child("/external-identity", ExternalIdentityView),
                child("/users", UserManagementRouteView),
                child("/groups", GroupManagementRouteView),
            ]),
        ]),
        stringifySearch,
    });

    await router.load();

    const client = createTestQueryClient();

    client.setQueryData(stateQueryKey, { authentication_level: 1, factor_knowledge: true, username: "john" });

    render(
        <QueryClientProvider client={client}>
            <RouterProvider router={router} />
        </QueryClientProvider>,
    );

    return { client, router };
}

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
    const { client, router } = await renderSettings("/settings/security?rd=x");

    expect(await screen.findByTestId("security-view")).toBeInTheDocument();

    change();
    await act(async () => {
        await client.refetchQueries({ queryKey: stateQueryKey });
    });

    expect(await screen.findByTestId("index-view")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/");
    expect(router.state.location.search).toEqual({ rd: "x" });
});
