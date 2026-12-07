// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ReactNode } from "react";

import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render, screen, waitFor } from "@testing-library/react";

import * as Routes from "@constants/Routes";
import { createAppRouter } from "@root/router";
import { queryClient } from "@services/QueryClient";
import { AuthenticationLevel, getState } from "@services/State";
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
    default: () => <div>login portal</div>,
    ExternalIdentityLinkView: () => null,
    FirstFactorView: () => null,
    SecondFactorView: () => null,
}));

const { lazyView, renderFailure } = vi.hoisted(() => ({
    lazyView: () => ({
        default: () => {
            if (renderFailure.enabled) throw new Error("render failed");

            return <div>route view</div>;
        },
        OneTimePasswordMethodView: () => null,
        OpenIDConnectDecisionView: () => null,
        OpenIDConnectDeviceAuthorizationView: () => null,
        PasswordMethodView: () => null,
        PushNotificationMethodView: () => null,
        WebAuthnMethodView: () => null,
    }),
    renderFailure: { enabled: false },
}));

vi.mock("@views/ConsentPortal/CompletionView", lazyView);
vi.mock("@views/ConsentPortal/ConsentPortal", lazyView);
vi.mock("@views/Error/ErrorView", lazyView);
vi.mock("@views/LoginPortal/SecondFactor/SecondFactorForm", lazyView);
vi.mock("@views/LoginPortal/SignOut/SignOut", lazyView);
vi.mock("@views/ResetPassword/ResetPasswordStep1", lazyView);
vi.mock("@views/ResetPassword/ResetPasswordStep2", lazyView);
vi.mock("@views/Revoke/RevokeOneTimeCodeView", lazyView);
vi.mock("@views/Revoke/RevokeResetPasswordTokenView", lazyView);
vi.mock("@views/Settings/SettingsView", lazyView);
vi.mock("@views/Settings/Security/SecurityView", lazyView);
vi.mock("@views/Settings/TwoFactorAuthentication/TwoFactorAuthenticationView", lazyView);
vi.mock("@views/Settings/ExternalIdentity/ExternalIdentityView", lazyView);
vi.mock("@views/Settings/UserManagement/UserManagementView", lazyView);
vi.mock("@views/Settings/UserManagement/GroupManagementView", lazyView);
vi.mock("@views/Settings/Common/AdminElevationGate", () => ({
    default: (props: { children: ReactNode }) => props.children,
}));
vi.mock("@layouts/SettingsLayout", () => ({
    default: (props: { children: ReactNode }) => props.children,
}));

const state = (authentication_level: AuthenticationLevel) => ({
    authentication_level,
    factor_knowledge: true,
    username: "john",
});

async function load(path: string) {
    const router = createAppRouter(createMemoryHistory({ initialEntries: [path] }));

    await router.load();

    return router;
}

function leafRouteId(router: Awaited<ReturnType<typeof load>>) {
    return router.state.matches.at(-1)?.routeId;
}

beforeEach(() => {
    queryClient.clear();
    vi.mocked(getState).mockClear();
    vi.mocked(getUserInfo).mockClear();
    vi.mocked(getState).mockResolvedValue(state(AuthenticationLevel.TwoFactor));
    vi.mocked(getUserInfo).mockResolvedValue({
        administration: { group_management: true, user_management: true },
    } as any);
    vi.spyOn(console, "error").mockImplementation(() => {});
    document.body.dataset.basepath = "";
    document.body.dataset.externalidentitylogin = "true";
    document.body.dataset.resetpassword = "true";
    document.body.dataset.resetpasswordcustomurl = "";
});

afterEach(() => {
    renderFailure.enabled = false;
    vi.restoreAllMocks();
});

describe("route tree", () => {
    it.each([
        [Routes.IndexRoute, "/_login/"],
        [Routes.ExternalIdentityLinkRoute, "/_login/external-identity/link"],
        [`${Routes.SecondFactorRoute}${Routes.SecondFactorPasswordSubRoute}`, "/_login/2fa/password"],
        [`${Routes.SecondFactorRoute}${Routes.SecondFactorTOTPSubRoute}`, "/_login/2fa/one-time-password"],
        [`${Routes.SecondFactorRoute}${Routes.SecondFactorWebAuthnSubRoute}`, "/_login/2fa/webauthn"],
        [`${Routes.SecondFactorRoute}${Routes.SecondFactorPushSubRoute}`, "/_login/2fa/push-notification"],
        [Routes.AuthenticatedRoute, "/_login/authenticated"],
        [
            `${Routes.ConsentRoute}${Routes.ConsentOpenIDSubRoute}${Routes.ConsentDecisionSubRoute}`,
            "/consent/openid/decision",
        ],
        [
            `${Routes.ConsentRoute}${Routes.ConsentOpenIDSubRoute}${Routes.ConsentOpenIDDeviceAuthorizationSubRoute}`,
            "/consent/openid/device-authorization",
        ],
        [`${Routes.ConsentRoute}${Routes.ConsentCompletionSubRoute}`, "/consent/completion"],
        [Routes.ErrorRoute, "/error"],
        [Routes.LogoutRoute, "/logout"],
        [Routes.ResetPasswordStep1Route, "/reset-password/step1"],
        [Routes.ResetPasswordStep2Route, "/reset-password/step2"],
        [Routes.RevokeOneTimeCodeRoute, "/revoke/one-time-code"],
        [Routes.RevokeResetPasswordRoute, "/revoke/reset-password"],
        [Routes.SettingsRoute, "/settings/"],
        [`${Routes.SettingsRoute}${Routes.SecuritySubRoute}`, "/settings/security"],
        [
            `${Routes.SettingsRoute}${Routes.SettingsTwoFactorAuthenticationSubRoute}`,
            "/settings/two-factor-authentication",
        ],
        [`${Routes.SettingsRoute}${Routes.SettingsExternalIdentitySubRoute}`, "/settings/external-identity"],
        [`${Routes.SettingsRoute}${Routes.SettingsUserManagementSubRoute}`, "/settings/users"],
        [`${Routes.SettingsRoute}${Routes.SettingsGroupManagementSubRoute}`, "/settings/groups"],
    ])("resolves %s", async (path, routeId) => {
        const router = await load(path);

        expect(router.state.location.pathname).toBe(path);
        expect(leafRouteId(router)).toBe(routeId);
    });

    it.each(["/unknown", "/consent/unknown", "/settings/unknown/deeper"])(
        "sends unknown path %s to the login portal",
        async (path) => {
            const router = await load(path);

            expect(router.state.matches.map((match) => match.routeId)).toContain("/_login");
        },
    );

    it("strips the base path from the location", async () => {
        document.body.dataset.basepath = "/auth";

        const router = await load("/auth/settings/security?rd=x");

        expect(router.state.location.pathname).toBe("/settings/security");
        expect(leafRouteId(router)).toBe("/settings/security");
        expect(router.history.location.pathname).toBe("/auth/settings/security");
    });

    it("parses search params as strings", async () => {
        const router = await load("/?flow_id=123&remember=true&rd=https%3A%2F%2Fapp.example.com%2F");

        expect(router.state.location.search).toEqual({
            flow_id: "123",
            rd: "https://app.example.com/",
            remember: "true",
        });
    });
});

describe("settings guard", () => {
    it("allows a user signed in with one factor", async () => {
        vi.mocked(getState).mockResolvedValue(state(AuthenticationLevel.OneFactor));

        const router = await load("/settings/security");

        expect(router.state.location.pathname).toBe("/settings/security");
    });

    it("sends an unauthenticated user to the index and keeps the search", async () => {
        vi.mocked(getState).mockResolvedValue(state(AuthenticationLevel.Unauthenticated));

        const router = await load("/settings/security?rd=https%3A%2F%2Fapp.example.com%2F");

        expect(router.state.location.pathname).toBe("/");
        expect(router.state.location.search).toEqual({ rd: "https://app.example.com/" });
    });

    it("sends the user to the index when the state cannot be retrieved", async () => {
        vi.mocked(getState).mockRejectedValue(new Error("failed"));

        const router = await load("/settings");

        expect(router.state.location.pathname).toBe("/");
    });

    it("checks the state again on every visit", async () => {
        const router = await load("/settings");

        vi.mocked(getState).mockResolvedValue(state(AuthenticationLevel.Unauthenticated));
        await router.navigate({ to: "/" });
        await router.navigate({ to: "/settings/security" });

        expect(router.state.location.pathname).toBe("/");
        expect(getState).toHaveBeenCalledTimes(2);
    });
});

describe("administration guard", () => {
    it.each([
        ["/settings/users", "user_management"],
        ["/settings/groups", "group_management"],
    ])("allows %s with %s", async (path, permission) => {
        vi.mocked(getUserInfo).mockResolvedValue({ administration: { [permission]: true } } as any);

        const router = await load(path);

        expect(router.state.location.pathname).toBe(path);
    });

    it.each([
        ["/settings/users", { group_management: true }],
        ["/settings/groups", { user_management: true }],
        ["/settings/users", undefined],
    ])("sends %s without the permission to settings", async (path, administration) => {
        vi.mocked(getUserInfo).mockResolvedValue({ administration } as any);

        const router = await load(`${path}?rd=x`);

        expect(router.state.location.pathname).toBe("/settings");
        expect(router.state.location.search).toEqual({ rd: "x" });
        expect(router.state.matches.map((match) => match.fullPath)).not.toContain(path);
    });

    it("sends the user to settings when the user info cannot be retrieved", async () => {
        vi.mocked(getUserInfo).mockRejectedValue(new Error("failed"));

        const router = await load("/settings/groups");

        expect(router.state.location.pathname).toBe("/settings");
    });

    it("checks the signed in state before the permission", async () => {
        vi.mocked(getState).mockResolvedValue(state(AuthenticationLevel.Unauthenticated));

        const router = await load("/settings/users");

        expect(router.state.location.pathname).toBe("/");
        expect(getUserInfo).not.toHaveBeenCalled();
    });
});

describe("external identity guard", () => {
    it("allows the linked accounts page when external identity login is enabled", async () => {
        document.body.dataset.externalidentitylogin = "true";

        const router = await load("/settings/external-identity");

        expect(router.state.location.pathname).toBe("/settings/external-identity");
    });

    it("sends the user to settings when external identity login is disabled", async () => {
        document.body.dataset.externalidentitylogin = "false";

        const router = await load("/settings/external-identity");

        expect(router.state.location.pathname).toBe("/settings");
    });
});

describe("reset password guard", () => {
    it("allows the self service reset", async () => {
        const router = await load("/reset-password/step1");

        expect(router.state.location.pathname).toBe("/reset-password/step1");
    });

    it.each([
        ["disabled", { resetpassword: "false" }],
        ["handled by a custom URL", { resetpasswordcustomurl: "https://reset.example.com" }],
    ])("sends the user to the index when it is %s", async (_, dataset) => {
        Object.assign(document.body.dataset, dataset);

        const router = await load("/reset-password/step1?rd=x");

        expect(router.state.location.pathname).toBe("/");
        expect(router.state.location.search).toEqual({});
    });

    it("does not guard step two", async () => {
        document.body.dataset.resetpassword = "false";

        const router = await load("/reset-password/step2?token=abc");

        expect(router.state.location.pathname).toBe("/reset-password/step2");
    });
});

describe("rendering", () => {
    it("renders the login portal for an unknown path", async () => {
        const router = await load("/unknown/path");

        render(<RouterProvider router={router} />);

        expect(await screen.findByText("login portal")).toBeInTheDocument();
    });

    it("renders the route view", async () => {
        const router = await load("/error");

        render(<RouterProvider router={router} />);

        expect(await screen.findByText("route view")).toBeInTheDocument();
    });

    it.each(["/auth?rd=x", "/auth/?rd=x"])(
        "serves the index under the base path with a trailing slash from %s",
        async (path) => {
            document.body.dataset.basepath = "/auth";

            const router = await load(path);

            render(<RouterProvider router={router} />);

            expect(await screen.findByText("login portal")).toBeInTheDocument();
            expect(router.state.location.pathname).toBe("/");
            await waitFor(() => expect(router.history.location.href).toBe("/auth/?rd=x"));
        },
    );

    it("leaves the page empty when a route fails to render", async () => {
        renderFailure.enabled = true;

        const router = await load("/error");

        expect(() => render(<RouterProvider router={router} />)).toThrow("render failed");
        expect(document.body.lastElementChild).toBeEmptyDOMElement();
    });
});
