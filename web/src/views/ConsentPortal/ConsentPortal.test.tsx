// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import {
    Outlet,
    RouterProvider,
    createMemoryHistory,
    createRootRoute,
    createRoute,
    createRouter,
} from "@tanstack/react-router";
import { render, screen, waitFor } from "@testing-library/react";

import {
    ConsentCompletionSubRoute,
    ConsentDecisionSubRoute,
    ConsentOpenIDDeviceAuthorizationSubRoute,
    ConsentOpenIDSubRoute,
    ConsentRoute,
} from "@constants/Routes";
import { useAutheliaState } from "@hooks/State";
import { useUserInfoGET } from "@hooks/UserInfo";
import { PortalSearch, parseSearch, stringifySearch } from "@root/router/Search";
import CompletionView from "@views/ConsentPortal/CompletionView";
import ConsentPortal, {
    OpenIDConnectDecisionView,
    OpenIDConnectDeviceAuthorizationView,
} from "@views/ConsentPortal/ConsentPortal";

const mocks = vi.hoisted(() => ({
    createErrorNotification: vi.fn(),
    resetNotification: vi.fn(),
    state: undefined as any,
    stateError: null as Error | null,
    userInfo: undefined as any,
    userInfoError: null as Error | null,
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mocks.createErrorNotification,
        resetNotification: mocks.resetNotification,
    }),
}));

vi.mock("@hooks/State", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return {
        useAutheliaState: vi.fn(() => mockQueryResult(mocks.state, { error: mocks.stateError })),
    };
});

vi.mock("@hooks/UserInfo", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return {
        useUserInfoGET: vi.fn(() => mockQueryResult(mocks.userInfo, { error: mocks.userInfoError })),
    };
});

vi.mock("@views/LoadingPage/LoadingPage", () => ({
    default: () => <div data-testid="loading-page" />,
}));

vi.mock("@views/ConsentPortal/OpenIDConnect/DecisionFormView", () => ({
    default: (props: any) => (
        <div
            data-testid="openid-consent"
            data-display-name={props.userInfo?.display_name ?? ""}
            data-level={props.state?.authentication_level}
        />
    ),
}));

vi.mock("@views/ConsentPortal/OpenIDConnect/DeviceAuthorizationFormView", () => ({
    default: (props: any) => (
        <div data-testid="openid-device-authorization" data-level={props.state?.authentication_level} />
    ),
}));

vi.mock("@views/ConsentPortal/CompletionView", () => ({
    default: () => <div data-testid="completion-view" />,
}));

const userInfo = { display_name: "John Doe", emails: [] };

async function renderPortal(route = "/consent/openid/decision") {
    const rootRoute = createRootRoute({
        component: Outlet,
        validateSearch: (search: Record<string, unknown>) => search as PortalSearch,
    });
    const consentRoute = createRoute({ component: ConsentPortal, getParentRoute: () => rootRoute, path: ConsentRoute });
    const router = createRouter({
        history: createMemoryHistory({ initialEntries: [route] }),
        parseSearch,
        routeTree: rootRoute.addChildren([
            consentRoute.addChildren([
                createRoute({
                    component: OpenIDConnectDecisionView,
                    getParentRoute: () => consentRoute,
                    path: `${ConsentOpenIDSubRoute}${ConsentDecisionSubRoute}`,
                }),
                createRoute({
                    component: OpenIDConnectDeviceAuthorizationView,
                    getParentRoute: () => consentRoute,
                    path: `${ConsentOpenIDSubRoute}${ConsentOpenIDDeviceAuthorizationSubRoute}`,
                }),
                createRoute({
                    component: CompletionView,
                    getParentRoute: () => consentRoute,
                    path: ConsentCompletionSubRoute,
                }),
            ]),
        ]),
        stringifySearch,
    });

    await router.load();

    return render(<RouterProvider router={router} />);
}

beforeEach(() => {
    vi.clearAllMocks();
    mocks.state = undefined;
    mocks.stateError = null;
    mocks.userInfo = undefined;
    mocks.userInfoError = null;
});

describe("loading", () => {
    it("renders loading page when state is undefined", async () => {
        await renderPortal();
        expect(screen.getByTestId("loading-page")).toBeInTheDocument();
    });

    it("fetches the state on mount", async () => {
        await renderPortal();
        expect(useAutheliaState).toHaveBeenCalled();
    });

    it("keeps loading while the user info is still pending", async () => {
        mocks.state = { authentication_level: 1, factor_knowledge: true, username: "john" };

        await renderPortal();

        expect(screen.getByTestId("loading-page")).toBeInTheDocument();
        expect(screen.queryByTestId("openid-consent")).not.toBeInTheDocument();
    });

    it("does not fetch the user info while unauthenticated", async () => {
        mocks.state = { authentication_level: 0, factor_knowledge: false, username: "" };

        await renderPortal();

        expect(await screen.findByTestId("openid-consent")).toBeInTheDocument();
        expect(useUserInfoGET).toHaveBeenLastCalledWith(false);
    });

    it("fetches the user info once authenticated", async () => {
        mocks.state = { authentication_level: 1, factor_knowledge: true, username: "john" };

        await renderPortal();

        expect(useUserInfoGET).toHaveBeenLastCalledWith(true);
    });
});

describe("routing", () => {
    it("renders the OpenID Connect consent portal", async () => {
        mocks.state = { authentication_level: 1, factor_knowledge: true, username: "john" };
        mocks.userInfo = userInfo;

        await renderPortal("/consent/openid/decision");

        expect(await screen.findByTestId("openid-consent")).toHaveAttribute("data-display-name", "John Doe");
        expect(screen.getByTestId("openid-consent")).toHaveAttribute("data-level", "1");
    });

    it("renders the completion view", async () => {
        mocks.state = { authentication_level: 1, factor_knowledge: true, username: "john" };
        mocks.userInfo = userInfo;

        await renderPortal("/consent/completion");

        expect(await screen.findByTestId("completion-view")).toBeInTheDocument();
    });

    it("renders the OpenID Connect device authorization", async () => {
        mocks.state = { authentication_level: 1, factor_knowledge: true, username: "john" };
        mocks.userInfo = userInfo;

        await renderPortal("/consent/openid/device-authorization");

        expect(await screen.findByTestId("openid-device-authorization")).toHaveAttribute("data-level", "1");
    });

    it("renders the consent portal for an unauthenticated user without user info", async () => {
        mocks.state = { authentication_level: 0, factor_knowledge: false, username: "" };

        await renderPortal("/consent/openid/decision");

        expect(await screen.findByTestId("openid-consent")).toHaveAttribute("data-display-name", "");
    });
});

describe("fetch errors", () => {
    it("notifies when the state cannot be retrieved", async () => {
        mocks.stateError = new Error("boom");

        await renderPortal();

        await waitFor(() =>
            expect(mocks.createErrorNotification).toHaveBeenCalledWith(
                "There was an issue retrieving the current user state",
            ),
        );
    });

    it("notifies when the user info cannot be retrieved", async () => {
        mocks.state = { authentication_level: 1, factor_knowledge: true, username: "john" };
        mocks.userInfoError = new Error("boom");

        await renderPortal();

        await waitFor(() =>
            expect(mocks.createErrorNotification).toHaveBeenCalledWith(
                "There was an issue retrieving user preferences",
            ),
        );
    });
});

it("refuses to render a consent view outside the consent portal route", () => {
    const consoleError = vi.spyOn(console, "error").mockImplementation(() => {});

    expect(() => render(<OpenIDConnectDecisionView />)).toThrow(
        "Consent views must be rendered within the ConsentPortal route",
    );

    consoleError.mockRestore();
});
