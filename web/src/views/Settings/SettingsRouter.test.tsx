// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ReactNode } from "react";

import {
    Outlet,
    RouterProvider,
    createMemoryHistory,
    createRootRoute,
    createRoute,
    createRouter,
} from "@tanstack/react-router";
import { render, screen } from "@testing-library/react";

import { PortalSearch, parseSearch, stringifySearch } from "@root/router/Search";
import SettingsRouter, {
    ExternalIdentityView,
    GroupManagementRouteView,
    SecurityView,
    SettingsView,
    TwoFactorAuthenticationView,
    UserManagementRouteView,
} from "@views/Settings/SettingsRouter";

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

    return render(<RouterProvider router={router} />);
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
