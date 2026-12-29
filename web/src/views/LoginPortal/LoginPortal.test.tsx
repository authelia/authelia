// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import {
    RouterProvider,
    createMemoryHistory,
    createRootRoute,
    createRoute,
    createRouter,
} from "@tanstack/react-router";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";

import {
    AuthenticatedRoute,
    ExternalIdentityLinkRoute,
    IndexRoute,
    SecondFactorPasswordSubRoute,
    SecondFactorPushSubRoute,
    SecondFactorRoute,
    SecondFactorTOTPSubRoute,
    SecondFactorWebAuthnSubRoute,
} from "@constants/Routes";
import { useLocalStorageMethodContext } from "@contexts/LocalStorageMethodContext";
import { useNotifications } from "@contexts/NotificationsContext";
import { useConfiguration } from "@hooks/Configuration";
import { useRouterNavigate } from "@hooks/RouterNavigate";
import { useAutheliaState } from "@hooks/State";
import { useUserInfoPOST } from "@hooks/UserInfo";
import type { Configuration } from "@models/Configuration";
import { SecondFactorRequirement } from "@models/Methods";
import type { UserInfo } from "@models/UserInfo";
import { parseSearch, stringifySearch } from "@root/router/Search";
import { checkSafeRedirection } from "@services/SafeRedirection";
import type { AutheliaState } from "@services/State";
import { createQueryWrapper, mockQueryResult } from "@utils/Testing";
import LoginPortal, {
    AuthenticatedRouteView,
    ExternalIdentityLinkView,
    FirstFactorView,
    Props,
    SecondFactorView,
} from "@views/LoginPortal/LoginPortal";

const mocks = vi.hoisted(() => ({
    fetchState: vi.fn(),
    fetchUserInfo: vi.fn(),
    redirectionURL: undefined as string | undefined,
    redirector: vi.fn(),
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@constants/Routes", () => ({
    AuthenticatedRoute: "/authenticated",
    ExternalIdentityLinkRoute: "/external-identity/link",
    IndexRoute: "/",
    SecondFactorPasswordSubRoute: "/password",
    SecondFactorPushSubRoute: "/push",
    SecondFactorRoute: "/2fa",
    SecondFactorTOTPSubRoute: "/totp",
    SecondFactorWebAuthnSubRoute: "/webauthn",
}));

vi.mock("@contexts/LocalStorageMethodContext", () => ({
    useLocalStorageMethodContext: vi.fn(),
}));

vi.mock("@hooks/Configuration", () => ({
    useConfiguration: vi.fn(),
}));

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: vi.fn(),
}));

vi.mock("@hooks/QueryParam", () => ({
    useQueryParam: (param: string) => (param === "rd" ? mocks.redirectionURL : mockQueryParams[param]),
}));

vi.mock("@hooks/Redirector", () => ({
    useRedirector: () => mocks.redirector,
}));

vi.mock("@services/ExternalIdentity", () => ({
    postExternalIdentityStart: (...args: unknown[]) => mockPostOpenIDConnectStart(...args),
}));

vi.mock("@hooks/RouterNavigate", () => ({
    useRouterNavigate: vi.fn(),
}));

vi.mock("@hooks/State", () => ({
    useAutheliaState: vi.fn(),
}));

vi.mock("@hooks/UserInfo", () => ({
    useUserInfoPOST: vi.fn(),
}));

vi.mock("@services/SafeRedirection", () => ({
    checkSafeRedirection: vi.fn(),
}));

vi.mock("@views/LoadingPage/LoadingPage", () => ({
    default: () => <div data-testid="loading-page" />,
}));

vi.mock("@views/LoginPortal/AuthenticatedView/AuthenticatedView", () => ({
    default: (props: any) => <div data-testid="authenticated-view" data-continue-url={props.continueURL ?? ""} />,
}));

vi.mock("@views/LoginPortal/FirstFactor/FirstFactorForm", () => ({
    default: (props: any) => (
        <div
            data-testid="first-factor-form"
            data-disabled={String(props.disabled)}
            data-openid-connect-login={String(props.externalIdentityLogin)}
            data-external-identity-link={props.externalIdentityLink ?? ""}
        >
            <button data-testid="ff-start" onClick={() => props.onAuthenticationStart()} />
            <button data-testid="ff-stop" onClick={() => props.onAuthenticationStop()} />
            <button
                data-testid="ff-success-redirect"
                onClick={() => props.onAuthenticationSuccess("https://example.com")}
            />
            <button data-testid="ff-success-plain" onClick={() => props.onAuthenticationSuccess(undefined)} />
            <button data-testid="ff-channel" onClick={() => props.onChannelStateChange()} />
        </div>
    ),
}));

vi.mock("@views/LoginPortal/SecondFactor/SecondFactorForm", () => ({
    default: (props: any) => (
        <div
            data-testid="second-factor-form"
            data-level={props.authenticationLevel}
            data-continue-url={props.continueURL ?? ""}
            data-requirement={String(props.secondFactorRequirement)}
        >
            <button data-testid="sf-method-changed" onClick={() => props.onMethodChanged()} />
            <button
                data-testid="sf-success-redirect"
                onClick={() => props.onAuthenticationSuccess("https://example.com")}
            />
            <button data-testid="sf-success-plain" onClick={() => props.onAuthenticationSuccess(undefined)} />
        </div>
    ),
}));

const mockNavigate = vi.fn();
const mockCreateErrorNotification = vi.fn();
const mockCreateInfoNotification = vi.fn();
const mockPostOpenIDConnectStart = vi.fn();

let mockQueryParams: Record<string, string | undefined> = {};

const defaultProps = {
    duoSelfEnrollment: false,
    externalIdentityLogin: false,
    passkeyLogin: false,
    registrationURL: "",
    rememberMe: true,
    resetPassword: true,
    resetPasswordCustomURL: "",
};

function createPortalRouter(props: Props, route: string) {
    const rootRoute = createRootRoute();
    const loginRoute = createRoute({
        component: () => <LoginPortal {...props} />,
        getParentRoute: () => rootRoute,
        id: "login",
    });
    const secondFactorRoute = createRoute({
        component: SecondFactorView,
        getParentRoute: () => loginRoute,
        path: SecondFactorRoute,
    });

    return createRouter({
        history: createMemoryHistory({ initialEntries: [route] }),
        parseSearch,
        routeTree: rootRoute.addChildren([
            loginRoute.addChildren([
                createRoute({ component: FirstFactorView, getParentRoute: () => loginRoute, path: IndexRoute }),
                createRoute({
                    component: ExternalIdentityLinkView,
                    getParentRoute: () => loginRoute,
                    path: ExternalIdentityLinkRoute,
                }),
                secondFactorRoute.addChildren(
                    [
                        SecondFactorPasswordSubRoute,
                        SecondFactorTOTPSubRoute,
                        SecondFactorWebAuthnSubRoute,
                        SecondFactorPushSubRoute,
                    ].map((path) =>
                        createRoute({ component: () => null, getParentRoute: () => secondFactorRoute, path }),
                    ),
                ),
                createRoute({
                    component: AuthenticatedRouteView,
                    getParentRoute: () => loginRoute,
                    path: AuthenticatedRoute,
                }),
                createRoute({ component: () => null, getParentRoute: () => loginRoute, path: "$" }),
            ]),
        ]),
        stringifySearch,
    });
}

async function renderLoginPortal(route = "/", props: Props = defaultProps) {
    const router = createPortalRouter(props, route);

    await router.load();

    return { ...render(<RouterProvider router={router} />, { wrapper: createQueryWrapper() }), router };
}

const mockNotificationsReturn: ReturnType<typeof useNotifications> = {
    createErrorNotification: mockCreateErrorNotification,
    createInfoNotification: mockCreateInfoNotification,
    createSuccessNotification: vi.fn(),
    createWarnNotification: vi.fn(),
    isActive: false,
    notification: null,
    resetNotification: vi.fn(),
    showNotification: vi.fn(),
};

beforeEach(() => {
    vi.mocked(useRouterNavigate).mockReturnValue(mockNavigate);
    vi.mocked(useNotifications).mockReturnValue(mockNotificationsReturn);
    vi.mocked(useLocalStorageMethodContext).mockReturnValue({
        localStorageMethod: undefined,
        localStorageMethodAvailable: false,
        setLocalStorageMethod: vi.fn(),
    });
    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult<AutheliaState>(undefined, { refetch: mocks.fetchState }),
    );
    vi.mocked(useConfiguration).mockReturnValue(mockQueryResult<Configuration>(undefined));
    vi.mocked(useUserInfoPOST).mockReturnValue(mockQueryResult<UserInfo>(undefined, { refetch: mocks.fetchUserInfo }));
    mocks.redirectionURL = undefined;
    mocks.redirector.mockClear();
    mocks.fetchState.mockClear();
    mocks.fetchUserInfo.mockClear();
    vi.mocked(checkSafeRedirection).mockReset();
    mockNavigate.mockClear();
    mockCreateErrorNotification.mockClear();
    mockCreateInfoNotification.mockClear();
    mockPostOpenIDConnectStart.mockReset();
    mockQueryParams = {};
});

it("renders loading page when state is not loaded", async () => {
    await renderLoginPortal();
    expect(screen.getByTestId("loading-page")).toBeInTheDocument();
});

it("unauthenticated state navigates to IndexRoute", async () => {
    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 0, factor_knowledge: false, username: "" }),
    );

    await renderLoginPortal();

    await waitFor(() => {
        expect(mockNavigate).toHaveBeenCalled();
    });
    expect(mockNavigate).toHaveBeenCalledWith("/");
});

it("OneFactor with no 2FA methods navigates to /authenticated", async () => {
    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 1, factor_knowledge: true, username: "test" }),
    );
    vi.mocked(useConfiguration).mockReturnValue(
        mockQueryResult({
            available_methods: new Set(),
            password_change_disabled: false,
            password_reset_disabled: false,
            recovery_codes_disabled: false,
        }),
    );
    vi.mocked(useUserInfoPOST).mockReturnValue(
        mockQueryResult({
            display_name: "test",
            emails: [],
            has_duo: false,
            has_totp: false,
            has_webauthn: false,
            method: 1,
        }),
    );

    await renderLoginPortal();

    await waitFor(() => {
        expect(mockNavigate).toHaveBeenCalledTimes(1);
    });
    expect(mockNavigate).toHaveBeenNthCalledWith(1, "/authenticated", false);
});

it("OneFactor with TOTP preferred navigates to /2fa/totp", async () => {
    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 1, factor_knowledge: true, username: "test" }),
    );
    vi.mocked(useConfiguration).mockReturnValue(
        mockQueryResult({
            available_methods: new Set([1]),
            password_change_disabled: false,
            password_reset_disabled: false,
            recovery_codes_disabled: false,
        }),
    );
    vi.mocked(useUserInfoPOST).mockReturnValue(
        mockQueryResult({
            display_name: "test",
            emails: [],
            has_duo: false,
            has_totp: true,
            has_webauthn: false,
            method: 1,
        }),
    );

    await renderLoginPortal();

    await waitFor(() => {
        expect(mockNavigate).toHaveBeenCalledTimes(1);
    });
    expect(mockNavigate).toHaveBeenNthCalledWith(1, "/2fa/totp");
});

it("OneFactor with unavailable WebAuthn preferred navigates to the registered available method", async () => {
    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 1, factor_knowledge: true, username: "test" }),
    );
    vi.mocked(useConfiguration).mockReturnValue(
        mockQueryResult({
            available_methods: new Set([1, 3]),
            password_change_disabled: false,
            password_reset_disabled: false,
            recovery_codes_disabled: false,
        }),
    );
    vi.mocked(useUserInfoPOST).mockReturnValue(
        mockQueryResult({
            display_name: "test",
            emails: [],
            has_duo: true,
            has_totp: false,
            has_webauthn: true,
            method: 2,
        }),
    );

    await renderLoginPortal();

    await waitFor(() => {
        expect(mockNavigate).toHaveBeenCalledTimes(1);
    });
    expect(mockNavigate).toHaveBeenNthCalledWith(1, "/2fa/push");
});

it("OneFactor with unavailable WebAuthn preferred and no registered available method navigates to the first available method", async () => {
    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 1, factor_knowledge: true, username: "test" }),
    );
    vi.mocked(useConfiguration).mockReturnValue(
        mockQueryResult({
            available_methods: new Set([1, 3]),
            password_change_disabled: false,
            password_reset_disabled: false,
            recovery_codes_disabled: false,
        }),
    );
    vi.mocked(useUserInfoPOST).mockReturnValue(
        mockQueryResult({
            display_name: "test",
            emails: [],
            has_duo: false,
            has_totp: false,
            has_webauthn: true,
            method: 2,
        }),
    );

    await renderLoginPortal();

    await waitFor(() => {
        expect(mockNavigate).toHaveBeenCalledTimes(1);
    });
    expect(mockNavigate).toHaveBeenNthCalledWith(1, "/2fa/totp");
});

it("OneFactor with WebAuthn preferred navigates to /2fa/webauthn", async () => {
    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 1, factor_knowledge: true, username: "test" }),
    );
    vi.mocked(useConfiguration).mockReturnValue(
        mockQueryResult({
            available_methods: new Set([2]),
            password_change_disabled: false,
            password_reset_disabled: false,
            recovery_codes_disabled: false,
        }),
    );
    vi.mocked(useUserInfoPOST).mockReturnValue(
        mockQueryResult({
            display_name: "test",
            emails: [],
            has_duo: false,
            has_totp: false,
            has_webauthn: true,
            method: 2,
        }),
    );

    await renderLoginPortal();

    await waitFor(() => {
        expect(mockNavigate).toHaveBeenCalledTimes(1);
    });
    expect(mockNavigate).toHaveBeenNthCalledWith(1, "/2fa/webauthn");
});

it("OneFactor with MobilePush preferred navigates to /2fa/push", async () => {
    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 1, factor_knowledge: true, username: "test" }),
    );
    vi.mocked(useConfiguration).mockReturnValue(
        mockQueryResult({
            available_methods: new Set([3]),
            password_change_disabled: false,
            password_reset_disabled: false,
            recovery_codes_disabled: false,
        }),
    );
    vi.mocked(useUserInfoPOST).mockReturnValue(
        mockQueryResult({
            display_name: "test",
            emails: [],
            has_duo: true,
            has_totp: false,
            has_webauthn: false,
            method: 3,
        }),
    );

    await renderLoginPortal();

    await waitFor(() => {
        expect(mockNavigate).toHaveBeenCalledTimes(1);
    });
    expect(mockNavigate).toHaveBeenNthCalledWith(1, "/2fa/push");
});

it("OneFactor with factor_knowledge false navigates to /2fa/password", async () => {
    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 1, factor_knowledge: false, username: "test" }),
    );
    vi.mocked(useConfiguration).mockReturnValue(
        mockQueryResult({
            available_methods: new Set([1]),
            password_change_disabled: false,
            password_reset_disabled: false,
            recovery_codes_disabled: false,
        }),
    );
    vi.mocked(useUserInfoPOST).mockReturnValue(
        mockQueryResult({
            display_name: "test",
            emails: [],
            has_duo: false,
            has_totp: true,
            has_webauthn: false,
            method: 1,
        }),
    );

    await renderLoginPortal();

    await waitFor(() => {
        expect(mockNavigate).toHaveBeenCalledTimes(1);
    });
    expect(mockNavigate).toHaveBeenNthCalledWith(1, "/2fa/password");
});

it("localStorageMethod overrides userInfo.method", async () => {
    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 1, factor_knowledge: true, username: "test" }),
    );
    vi.mocked(useConfiguration).mockReturnValue(
        mockQueryResult({
            available_methods: new Set([1, 2]),
            password_change_disabled: false,
            password_reset_disabled: false,
            recovery_codes_disabled: false,
        }),
    );
    vi.mocked(useUserInfoPOST).mockReturnValue(
        mockQueryResult({
            display_name: "test",
            emails: [],
            has_duo: false,
            has_totp: true,
            has_webauthn: false,
            method: 1,
        }),
    );
    vi.mocked(useLocalStorageMethodContext).mockReturnValue({
        localStorageMethod: 2,
        localStorageMethodAvailable: true,
        setLocalStorageMethod: vi.fn(),
    });

    await renderLoginPortal();

    await waitFor(() => {
        expect(mockNavigate).toHaveBeenCalledTimes(1);
    });
    expect(mockNavigate).toHaveBeenNthCalledWith(1, "/2fa/webauthn");
});

it("resumes the external identity link on the link page", async () => {
    mockQueryParams = { link_provider: "google" };
    mockPostOpenIDConnectStart.mockResolvedValue({ authorization_url: "https://op.example.com/authorize?x=1" });

    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 2, factor_knowledge: true, username: "test" }),
    );
    vi.mocked(useConfiguration).mockReturnValue(
        mockQueryResult({
            available_methods: new Set([1]),
            password_change_disabled: false,
            password_reset_disabled: false,
            recovery_codes_disabled: false,
        }),
    );
    vi.mocked(useUserInfoPOST).mockReturnValue(
        mockQueryResult({
            display_name: "test",
            emails: [],
            has_duo: false,
            has_totp: true,
            has_webauthn: false,
            method: 1,
        }),
    );

    await renderLoginPortal("/external-identity/link");

    await waitFor(() => expect(mocks.redirector).toHaveBeenCalledWith("https://op.example.com/authorize?x=1"));

    expect(mockPostOpenIDConnectStart).toHaveBeenCalledWith("google", {
        keepMeLoggedIn: false,
        requestMethod: undefined,
        targetURL: undefined,
    });
    expect(mockNavigate).not.toHaveBeenCalled();
});

it("does not redirect or navigate while the external identity link start is pending", async () => {
    mockQueryParams = { link_provider: "google" };
    mocks.redirectionURL = "https://app.example.com";
    vi.mocked(checkSafeRedirection).mockResolvedValue({ ok: true } as any);

    let resolveStart: (value: { authorization_url: string }) => void = () => {};

    mockPostOpenIDConnectStart.mockReturnValue(
        new Promise((resolve) => {
            resolveStart = resolve;
        }),
    );

    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 2, factor_knowledge: true, username: "test" }),
    );
    vi.mocked(useConfiguration).mockReturnValue(
        mockQueryResult({
            available_methods: new Set([1]),
            password_change_disabled: false,
            password_reset_disabled: false,
            recovery_codes_disabled: false,
        }),
    );
    vi.mocked(useUserInfoPOST).mockReturnValue(
        mockQueryResult({
            display_name: "test",
            emails: [],
            has_duo: false,
            has_totp: true,
            has_webauthn: false,
            method: 1,
        }),
    );

    const { router } = await renderLoginPortal("/external-identity/link");

    await waitFor(() => expect(mockPostOpenIDConnectStart).toHaveBeenCalledTimes(1));

    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 2, factor_knowledge: true, username: "test" }),
    );

    const renders = vi.mocked(useAutheliaState).mock.calls.length;

    await act(async () => {
        await router.invalidate();
    });

    expect(vi.mocked(useAutheliaState).mock.calls.length).toBeGreaterThan(renders);

    expect(mockPostOpenIDConnectStart).toHaveBeenCalledTimes(1);
    expect(checkSafeRedirection).not.toHaveBeenCalled();
    expect(mocks.redirector).not.toHaveBeenCalled();
    expect(mockNavigate).not.toHaveBeenCalled();

    await act(async () => {
        resolveStart({ authorization_url: "https://op.example.com/authorize?x=1" });
    });

    expect(mocks.redirector).toHaveBeenCalledTimes(1);
    expect(mocks.redirector).toHaveBeenCalledWith("https://op.example.com/authorize?x=1");
});

it("does not resume the OpenID Connect linking flow when the parameter is absent", async () => {
    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 2, factor_knowledge: true, username: "test" }),
    );
    vi.mocked(useConfiguration).mockReturnValue(
        mockQueryResult({
            available_methods: new Set([1]),
            password_change_disabled: false,
            password_reset_disabled: false,
            recovery_codes_disabled: false,
        }),
    );
    vi.mocked(useUserInfoPOST).mockReturnValue(
        mockQueryResult({
            display_name: "test",
            emails: [],
            has_duo: false,
            has_totp: true,
            has_webauthn: false,
            method: 1,
        }),
    );

    await renderLoginPortal();

    await waitFor(() => expect(mockNavigate).toHaveBeenCalled());

    expect(mockPostOpenIDConnectStart).not.toHaveBeenCalled();
    expect(mocks.redirector).not.toHaveBeenCalled();
});

it("does not resume the external identity link while a second factor is owed", async () => {
    mockQueryParams = { link_provider: "google" };
    mockPostOpenIDConnectStart.mockResolvedValue({ authorization_url: "https://op.example.com/authorize?x=1" });

    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 1, factor_knowledge: true, username: "test" }),
    );
    vi.mocked(useConfiguration).mockReturnValue(
        mockQueryResult({
            available_methods: new Set([1]),
            password_change_disabled: false,
            password_reset_disabled: false,
            recovery_codes_disabled: false,
        }),
    );
    vi.mocked(useUserInfoPOST).mockReturnValue(
        mockQueryResult({
            display_name: "test",
            emails: [],
            has_duo: false,
            has_totp: true,
            has_webauthn: false,
            method: 1,
        }),
    );

    await renderLoginPortal("/external-identity/link");

    await waitFor(() => expect(mockNavigate).toHaveBeenNthCalledWith(1, "/2fa/totp"));

    expect(mockPostOpenIDConnectStart).not.toHaveBeenCalled();
    expect(mocks.redirector).not.toHaveBeenCalled();
});

it("ignores the external identity link parameter on the index page", async () => {
    mockQueryParams = { link_provider: "google" };

    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 2, factor_knowledge: true, username: "test" }),
    );
    vi.mocked(useConfiguration).mockReturnValue(
        mockQueryResult({
            available_methods: new Set([1]),
            password_change_disabled: false,
            password_reset_disabled: false,
            recovery_codes_disabled: false,
        }),
    );
    vi.mocked(useUserInfoPOST).mockReturnValue(
        mockQueryResult({
            display_name: "test",
            emails: [],
            has_duo: false,
            has_totp: true,
            has_webauthn: false,
            method: 1,
        }),
    );

    await renderLoginPortal();

    await waitFor(() => expect(mockNavigate).toHaveBeenCalled());

    expect(mockPostOpenIDConnectStart).not.toHaveBeenCalled();
    expect(mocks.redirector).not.toHaveBeenCalled();
});

it("fetchStateError triggers createErrorNotification", async () => {
    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult<AutheliaState>(undefined, { error: new Error("state error") }),
    );

    await renderLoginPortal();

    await waitFor(() => {
        expect(mockCreateErrorNotification).toHaveBeenCalledTimes(1);
    });
});

it("fetchConfigurationError triggers createErrorNotification", async () => {
    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 1, factor_knowledge: true, username: "test" }),
    );
    vi.mocked(useConfiguration).mockReturnValue(
        mockQueryResult<Configuration>(undefined, { error: new Error("config error") }),
    );

    await renderLoginPortal();

    await waitFor(() => {
        expect(mockCreateErrorNotification).toHaveBeenCalledTimes(1);
    });
});

it("fetchUserInfoError triggers createErrorNotification", async () => {
    vi.mocked(useAutheliaState).mockReturnValue(
        mockQueryResult({ authentication_level: 1, factor_knowledge: true, username: "test" }),
    );
    vi.mocked(useUserInfoPOST).mockReturnValue(
        mockQueryResult<UserInfo>(undefined, { error: new Error("userinfo error") }),
    );

    await renderLoginPortal();

    await waitFor(() => {
        expect(mockCreateErrorNotification).toHaveBeenCalledTimes(1);
    });
});

describe("safe redirection", () => {
    const unauthenticated = { authentication_level: 0, factor_knowledge: false, username: "test" };
    const twoFactor = { authentication_level: 2, factor_knowledge: true, username: "test" };
    const oneFactor = { authentication_level: 1, factor_knowledge: true, username: "test" };

    const userInfo = {
        display_name: "test",
        emails: [],
        groups: [],
        has_duo: false,
        has_totp: true,
        has_webauthn: false,
        method: 1,
        username: "test",
    };

    async function renderPortal(route = "/") {
        return renderLoginPortal(route);
    }

    it("redirects to a safe target once fully authenticated", async () => {
        mocks.redirectionURL = "https://app.example.com";
        vi.mocked(checkSafeRedirection).mockResolvedValue({ ok: true } as any);
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(twoFactor, { refetch: mocks.fetchState }));

        await renderPortal();

        await waitFor(() => expect(mocks.redirector).toHaveBeenCalledWith("https://app.example.com"));
        expect(mockNavigate).not.toHaveBeenCalled();
    });

    it("notifies when the target is rejected as unsafe", async () => {
        mocks.redirectionURL = "https://evil.example.com";
        vi.mocked(checkSafeRedirection).mockResolvedValue({ ok: false } as any);
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(twoFactor, { refetch: mocks.fetchState }));

        await renderPortal();

        await waitFor(() => expect(mockCreateErrorNotification).toHaveBeenCalled());
        expect(mocks.redirector).not.toHaveBeenCalled();
    });

    it("notifies when the safety check throws", async () => {
        mocks.redirectionURL = "https://app.example.com";
        vi.mocked(checkSafeRedirection).mockRejectedValue(new Error("boom"));
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(twoFactor, { refetch: mocks.fetchState }));

        await renderPortal();

        await waitFor(() => expect(mockCreateErrorNotification).toHaveBeenCalled());
        expect(mocks.redirector).not.toHaveBeenCalled();
    });

    it("redirects at one factor level when no second factor methods exist", async () => {
        mocks.redirectionURL = "https://app.example.com";
        vi.mocked(checkSafeRedirection).mockResolvedValue({ ok: true } as any);
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(oneFactor, { refetch: mocks.fetchState }));
        vi.mocked(useConfiguration).mockReturnValue(
            mockQueryResult({
                available_methods: new Set(),
                password_change_disabled: false,
                password_reset_disabled: false,
                recovery_codes_disabled: false,
            }),
        );
        vi.mocked(useUserInfoPOST).mockReturnValue(mockQueryResult(userInfo, { refetch: mocks.fetchUserInfo }));

        await renderPortal();

        await waitFor(() => expect(mocks.redirector).toHaveBeenCalledWith("https://app.example.com"));
    });

    it("does not redirect while still unauthenticated", async () => {
        mocks.redirectionURL = "https://app.example.com";
        vi.mocked(checkSafeRedirection).mockResolvedValue({ ok: true } as any);
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(unauthenticated, { refetch: mocks.fetchState }));

        await renderPortal();

        await waitFor(() => expect(mockNavigate).toHaveBeenCalledWith("/"));
        expect(mocks.redirector).not.toHaveBeenCalled();
    });

    it("does not check safety without a redirection URL", async () => {
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(twoFactor, { refetch: mocks.fetchState }));

        await renderPortal();

        await act(async () => {});
        expect(useAutheliaState).toHaveBeenCalled();
        expect(checkSafeRedirection).not.toHaveBeenCalled();
    });
});

describe("first factor callbacks", () => {
    const unauthenticated = { authentication_level: 0, factor_knowledge: false, username: "test" };

    async function renderUnauthenticated() {
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(unauthenticated, { refetch: mocks.fetchState }));

        return await renderLoginPortal("/");
    }

    it("renders the first factor form once the state resolves", async () => {
        await renderUnauthenticated();
        expect(await screen.findByTestId("first-factor-form")).toBeInTheDocument();
    });

    it("enables the form once the state resolves", async () => {
        await renderUnauthenticated();

        await waitFor(() => expect(screen.getByTestId("first-factor-form")).toHaveAttribute("data-disabled", "false"));
    });

    it("disables the form while authentication is in progress", async () => {
        await renderUnauthenticated();
        await screen.findByTestId("first-factor-form");

        fireEvent.click(screen.getByTestId("ff-start"));

        await waitFor(() => expect(screen.getByTestId("first-factor-form")).toHaveAttribute("data-disabled", "true"));

        fireEvent.click(screen.getByTestId("ff-stop"));

        await waitFor(() => expect(screen.getByTestId("first-factor-form")).toHaveAttribute("data-disabled", "false"));
    });

    it("redirects on a successful sign in that carries a redirect", async () => {
        await renderUnauthenticated();
        await screen.findByTestId("first-factor-form");

        fireEvent.click(screen.getByTestId("ff-success-redirect"));

        await waitFor(() => expect(mocks.redirector).toHaveBeenCalledWith("https://example.com"));
    });

    it("refetches the state on a successful sign in without a redirect", async () => {
        await renderUnauthenticated();
        await screen.findByTestId("first-factor-form");

        mocks.fetchState.mockClear();
        fireEvent.click(screen.getByTestId("ff-success-plain"));

        await waitFor(() => expect(mocks.fetchState).toHaveBeenCalled());
        expect(mocks.redirector).not.toHaveBeenCalled();
    });

    it("refetches the state when another tab signs in", async () => {
        await renderUnauthenticated();
        await screen.findByTestId("first-factor-form");

        mocks.fetchState.mockClear();
        fireEvent.click(screen.getByTestId("ff-channel"));

        await waitFor(() => expect(mocks.fetchState).toHaveBeenCalled());
    });
});

describe("second factor route", () => {
    const oneFactor = { authentication_level: 1, factor_knowledge: true, username: "test" };
    const userInfo = {
        display_name: "test",
        emails: [],
        groups: [],
        has_duo: false,
        has_totp: true,
        has_webauthn: false,
        method: 1,
        username: "test",
    };

    async function renderSecondFactor() {
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(oneFactor, { refetch: mocks.fetchState }));
        vi.mocked(useConfiguration).mockReturnValue(
            mockQueryResult({
                available_methods: new Set([1]),
                password_change_disabled: false,
                password_reset_disabled: false,
                recovery_codes_disabled: false,
            }),
        );
        vi.mocked(useUserInfoPOST).mockReturnValue(mockQueryResult(userInfo, { refetch: mocks.fetchUserInfo }));

        return await renderLoginPortal("/2fa/totp");
    }

    it("renders the second factor form", async () => {
        await renderSecondFactor();
        expect(await screen.findByTestId("second-factor-form")).toHaveAttribute("data-level", "1");
    });

    it("refetches the user info when the method changes", async () => {
        await renderSecondFactor();
        await screen.findByTestId("second-factor-form");

        mocks.fetchUserInfo.mockClear();
        fireEvent.click(screen.getByTestId("sf-method-changed"));

        await waitFor(() => expect(mocks.fetchUserInfo).toHaveBeenCalled());
    });

    it("redirects on a successful second factor with a redirect", async () => {
        await renderSecondFactor();
        await screen.findByTestId("second-factor-form");

        fireEvent.click(screen.getByTestId("sf-success-redirect"));

        await waitFor(() => expect(mocks.redirector).toHaveBeenCalledWith("https://example.com"));
    });

    it("refetches the state on a successful second factor without a redirect", async () => {
        await renderSecondFactor();
        await screen.findByTestId("second-factor-form");

        mocks.fetchState.mockClear();
        fireEvent.click(screen.getByTestId("sf-success-plain"));

        await waitFor(() => expect(mocks.fetchState).toHaveBeenCalled());
    });

    it("renders nothing without the user info", async () => {
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(oneFactor, { refetch: mocks.fetchState }));
        vi.mocked(useConfiguration).mockReturnValue(
            mockQueryResult({
                available_methods: new Set([1]),
                password_change_disabled: false,
                password_reset_disabled: false,
                recovery_codes_disabled: false,
            }),
        );

        await renderLoginPortal("/2fa/totp");

        // Flush the lazy route import so the absence assertion cannot pass vacuously.
        await act(async () => {});

        expect(screen.queryByTestId("second-factor-form")).not.toBeInTheDocument();
    });
});

describe("authenticated route", () => {
    const userInfo = {
        display_name: "test",
        emails: [],
        groups: [],
        has_duo: false,
        has_totp: true,
        has_webauthn: false,
        method: 1,
        username: "test",
    };

    it("renders the authenticated view", async () => {
        vi.mocked(useAutheliaState).mockReturnValue(
            mockQueryResult(
                { authentication_level: 1, factor_knowledge: true, username: "test" },
                { refetch: mocks.fetchState },
            ),
        );
        vi.mocked(useConfiguration).mockReturnValue(
            mockQueryResult({
                available_methods: new Set(),
                password_change_disabled: false,
                password_reset_disabled: false,
                recovery_codes_disabled: false,
            }),
        );
        vi.mocked(useUserInfoPOST).mockReturnValue(mockQueryResult(userInfo, { refetch: mocks.fetchUserInfo }));

        await renderLoginPortal("/authenticated");

        expect(await screen.findByTestId("authenticated-view")).toBeInTheDocument();
    });

    it("renders nothing without the user info", async () => {
        vi.mocked(useAutheliaState).mockReturnValue(
            mockQueryResult(
                { authentication_level: 1, factor_knowledge: true, username: "test" },
                { refetch: mocks.fetchState },
            ),
        );

        await renderLoginPortal("/authenticated");

        // Flush the lazy route import so the absence assertion cannot pass vacuously.
        await act(async () => {});

        expect(screen.queryByTestId("authenticated-view")).not.toBeInTheDocument();
    });
});

describe("external identity notifications and link page", () => {
    const unauthenticated = { authentication_level: 0, factor_knowledge: false, username: "" };
    const twoFactor = { authentication_level: 2, factor_knowledge: true, username: "test" };

    async function renderPortal(route = "/") {
        return renderLoginPortal(route, { ...defaultProps, externalIdentityLogin: true });
    }

    it("notifies a generic error when the external sign in was rejected", async () => {
        mockQueryParams = { external_identity_error: "true" };
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(unauthenticated, { refetch: mocks.fetchState }));

        await renderPortal();

        await waitFor(() =>
            expect(mockCreateErrorNotification).toHaveBeenCalledWith(
                "There was an issue signing in with the external provider",
            ),
        );
        expect(await screen.findByTestId("first-factor-form")).toHaveAttribute("data-openid-connect-login", "true");
        expect(mockCreateInfoNotification).not.toHaveBeenCalled();
    });

    it("does not notify an error without the parameter", async () => {
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(unauthenticated, { refetch: mocks.fetchState }));

        await renderPortal();

        expect(await screen.findByTestId("first-factor-form")).toHaveAttribute("data-openid-connect-login", "true");
        expect(mockCreateErrorNotification).not.toHaveBeenCalled();
        expect(mockCreateInfoNotification).not.toHaveBeenCalled();
    });

    it("shows the link page for the provider without a notification", async () => {
        mockQueryParams = { link_provider: "google" };
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(unauthenticated, { refetch: mocks.fetchState }));

        await renderPortal("/external-identity/link");

        const form = await screen.findByTestId("first-factor-form");

        expect(form).toHaveAttribute("data-external-identity-link", "google");
        expect(mockNavigate).not.toHaveBeenCalled();
        expect(mockPostOpenIDConnectStart).not.toHaveBeenCalled();
        expect(mockCreateInfoNotification).not.toHaveBeenCalled();
        expect(mockCreateErrorNotification).not.toHaveBeenCalled();
    });

    it("shows the plain login page when the link parameter is on the index page", async () => {
        mockQueryParams = { link_provider: "google" };
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(unauthenticated, { refetch: mocks.fetchState }));

        await renderPortal();

        const form = await screen.findByTestId("first-factor-form");

        expect(form).toHaveAttribute("data-external-identity-link", "");
        expect(form).toHaveAttribute("data-openid-connect-login", "true");
        expect(mockCreateInfoNotification).not.toHaveBeenCalled();
    });

    it("sends the user to the index page when the link page has no provider", async () => {
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(unauthenticated, { refetch: mocks.fetchState }));

        await renderPortal("/external-identity/link");

        await waitFor(() => expect(mockNavigate).toHaveBeenCalledWith("/"));
    });

    it("sends the user to the index page when the link page has an empty provider", async () => {
        mockQueryParams = { link_provider: "" };
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(unauthenticated, { refetch: mocks.fetchState }));

        await renderPortal("/external-identity/link");

        await waitFor(() => expect(mockNavigate).toHaveBeenCalledWith("/"));
    });

    it("continues the link when a signed in user reaches the link page", async () => {
        mockQueryParams = { link_provider: "google" };
        mockPostOpenIDConnectStart.mockResolvedValue({ authorization_url: "https://op.example.com/authorize" });
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(twoFactor, { refetch: mocks.fetchState }));

        await renderPortal("/external-identity/link");

        await waitFor(() => expect(mocks.redirector).toHaveBeenCalledWith("https://op.example.com/authorize"));
        expect(mockCreateInfoNotification).not.toHaveBeenCalled();
    });

    it("refreshes the state rather than redirecting after signing in on the link page", async () => {
        mockQueryParams = { link_provider: "google" };
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(unauthenticated, { refetch: mocks.fetchState }));

        await renderPortal("/external-identity/link");

        const button = await screen.findByTestId("ff-success-redirect");

        mocks.fetchState.mockClear();

        fireEvent.click(button);

        await waitFor(() => expect(mocks.fetchState).toHaveBeenCalledTimes(1));
        expect(mocks.redirector).not.toHaveBeenCalled();
    });
});

it("refuses to render a login view outside the login portal route", () => {
    const consoleError = vi.spyOn(console, "error").mockImplementation(() => {});

    expect(() => render(<FirstFactorView />)).toThrow(
        "Login portal views must be rendered within the LoginPortal route",
    );

    consoleError.mockRestore();
});

describe("continue button", () => {
    const home = "https://home.example.com";
    const app = "https://app.example.com";

    const oneFactor = { authentication_level: 1, factor_knowledge: true, username: "test" };
    const oneFactorPasskey = { authentication_level: 1, factor_knowledge: false, username: "test" };
    const twoFactor = { authentication_level: 2, factor_knowledge: true, username: "test" };

    const userInfo = {
        display_name: "test",
        emails: [],
        has_duo: false,
        has_totp: false,
        has_webauthn: false,
        method: 1,
    };

    const renderPortal = async (state: Record<string, unknown>, methods: number[] = [1], route = "/2fa/totp") => {
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(state as any, { refetch: mocks.fetchState }));
        vi.mocked(useConfiguration).mockReturnValue(
            mockQueryResult<Configuration>({
                available_methods: new Set(methods),
                password_change_disabled: false,
                password_reset_disabled: false,
                recovery_codes_disabled: false,
            }),
        );
        vi.mocked(useUserInfoPOST).mockReturnValue(mockQueryResult(userInfo, { refetch: mocks.fetchUserInfo }));

        return renderLoginPortal(route);
    };

    const expectSecondFactorForm = async (continueURL: string, requirement: SecondFactorRequirement) => {
        await waitFor(() => {
            const form = screen.getByTestId("second-factor-form");

            expect(form).toHaveAttribute("data-continue-url", continueURL);
            expect(form).toHaveAttribute("data-requirement", String(requirement));
        });
    };

    const settle = async () => {
        await act(async () => {});
    };

    it("offers the default URL after a one factor sign in when it only needs one factor", async () => {
        vi.mocked(checkSafeRedirection).mockResolvedValue({ auth_level: "sufficient", ok: true });

        await renderPortal({ ...oneFactor, default_redirection_url: home });

        await expectSecondFactorForm(home, SecondFactorRequirement.NotRequired);
        expect(checkSafeRedirection).toHaveBeenCalledWith(home);
    });

    it("offers the default URL on the password step after a passkey sign in", async () => {
        vi.mocked(checkSafeRedirection).mockResolvedValue({ auth_level: "sufficient", ok: true });

        await renderPortal({ ...oneFactorPasskey, default_redirection_url: home }, [1], "/2fa/password");

        await expectSecondFactorForm(home, SecondFactorRequirement.NotRequired);
    });

    it("offers the rd target over the default URL to an existing one factor session", async () => {
        mocks.redirectionURL = app;
        vi.mocked(checkSafeRedirection).mockResolvedValue({ auth_level: "sufficient", ok: true });

        await renderPortal({ ...oneFactor, default_redirection_url: home });

        await expectSecondFactorForm(app, SecondFactorRequirement.NotRequired);
        expect(checkSafeRedirection).toHaveBeenCalledWith(app);
        expect(checkSafeRedirection).not.toHaveBeenCalledWith(home);
    });

    it("offers the default URL to a two factor session", async () => {
        vi.mocked(checkSafeRedirection).mockResolvedValue({ auth_level: "sufficient", ok: true });

        await renderPortal({ ...twoFactor, default_redirection_url: home });

        await expectSecondFactorForm(home, SecondFactorRequirement.NotRequired);
    });

    it("offers the default URL on the signed in page when no second factor is configured", async () => {
        vi.mocked(checkSafeRedirection).mockResolvedValue({ auth_level: "sufficient", ok: true });

        await renderPortal({ ...oneFactor, default_redirection_url: home }, [], "/authenticated");

        await waitFor(() =>
            expect(screen.getByTestId("authenticated-view")).toHaveAttribute("data-continue-url", home),
        );
    });

    it("says the second factor is required for an rd target which needs it", async () => {
        mocks.redirectionURL = app;
        vi.mocked(checkSafeRedirection).mockResolvedValue({ auth_level: "insufficient", ok: true });

        await renderPortal(oneFactor);

        await expectSecondFactorForm("", SecondFactorRequirement.Required);
    });

    it("says the second factor is required for a default URL which needs it", async () => {
        vi.mocked(checkSafeRedirection).mockResolvedValue({ auth_level: "insufficient", ok: true });

        await renderPortal({ ...oneFactor, default_redirection_url: home });

        await expectSecondFactorForm("", SecondFactorRequirement.Required);
    });

    it("offers nothing and checks nothing without an rd target or a default URL", async () => {
        await renderPortal(oneFactor);

        await settle();

        await expectSecondFactorForm("", SecondFactorRequirement.Unknown);
        expect(checkSafeRedirection).not.toHaveBeenCalled();
    });

    it("offers nothing on the signed in page without an rd target or a default URL", async () => {
        await renderPortal(oneFactor, [], "/authenticated");

        await settle();

        expect(screen.getByTestId("authenticated-view")).toHaveAttribute("data-continue-url", "");
        expect(checkSafeRedirection).not.toHaveBeenCalled();
    });

    it.each([
        ["an unsafe target", { ok: false }],
        ["a target whose level is unknown", { ok: true }],
    ])("offers nothing for %s", async (_, response) => {
        mocks.redirectionURL = app;
        vi.mocked(checkSafeRedirection).mockResolvedValue(response as any);

        await renderPortal(oneFactor);

        await waitFor(() => expect(checkSafeRedirection).toHaveBeenCalledWith(app));
        await settle();

        await expectSecondFactorForm("", SecondFactorRequirement.Unknown);
        expect(mockCreateErrorNotification).not.toHaveBeenCalled();
    });

    it("offers nothing when the check fails", async () => {
        mocks.redirectionURL = app;
        vi.mocked(checkSafeRedirection).mockRejectedValue(new Error("boom"));

        await renderPortal(oneFactor);

        await waitFor(() => expect(checkSafeRedirection).toHaveBeenCalledWith(app));
        await settle();

        await expectSecondFactorForm("", SecondFactorRequirement.Unknown);
    });

    it("does not offer the previous target while the new one is being checked", async () => {
        mocks.redirectionURL = app;
        vi.mocked(checkSafeRedirection).mockResolvedValue({ auth_level: "sufficient", ok: true });

        const { router } = await renderPortal(oneFactor);

        await expectSecondFactorForm(app, SecondFactorRequirement.NotRequired);

        mocks.redirectionURL = home;
        vi.mocked(checkSafeRedirection).mockReturnValue(new Promise(() => {}));

        await act(async () => {
            await router.invalidate();
        });

        await waitFor(() => expect(checkSafeRedirection).toHaveBeenCalledWith(home));

        await expectSecondFactorForm("", SecondFactorRequirement.Unknown);
    });

    it("does not offer the previous result to another level while the new one is being checked", async () => {
        vi.mocked(checkSafeRedirection).mockResolvedValue({ auth_level: "sufficient", ok: true });

        const { router } = await renderPortal({ ...oneFactor, default_redirection_url: home });

        await expectSecondFactorForm(home, SecondFactorRequirement.NotRequired);

        vi.mocked(checkSafeRedirection).mockReturnValue(new Promise(() => {}));
        vi.mocked(useAutheliaState).mockReturnValue(
            mockQueryResult({ ...twoFactor, default_redirection_url: home } as any, { refetch: mocks.fetchState }),
        );

        await act(async () => {
            await router.invalidate();
        });

        await waitFor(() => expect(checkSafeRedirection).toHaveBeenCalledTimes(2));

        await expectSecondFactorForm("", SecondFactorRequirement.Unknown);
    });

    it("does not offer an earlier result for a target the portal now redirects to automatically", async () => {
        vi.mocked(checkSafeRedirection).mockResolvedValue({ auth_level: "sufficient", ok: true });

        const { router } = await renderPortal({ ...twoFactor, default_redirection_url: home });

        await expectSecondFactorForm(home, SecondFactorRequirement.NotRequired);

        mocks.redirectionURL = home;

        await act(async () => {
            await router.invalidate();
        });

        await waitFor(() => expect(mocks.redirector).toHaveBeenCalledWith(home));

        await expectSecondFactorForm("", SecondFactorRequirement.Unknown);
    });

    it("waits for the configuration so an automatic redirection isn't checked twice", async () => {
        mocks.redirectionURL = app;
        vi.mocked(checkSafeRedirection).mockResolvedValue({ auth_level: "sufficient", ok: true });
        vi.mocked(useAutheliaState).mockReturnValue(mockQueryResult(oneFactor, { refetch: mocks.fetchState }));
        vi.mocked(useConfiguration).mockReturnValue(mockQueryResult<Configuration>(undefined));
        vi.mocked(useUserInfoPOST).mockReturnValue(mockQueryResult(userInfo, { refetch: mocks.fetchUserInfo }));

        const { router } = await renderLoginPortal("/");

        await settle();

        expect(checkSafeRedirection).not.toHaveBeenCalled();

        vi.mocked(useConfiguration).mockReturnValue(
            mockQueryResult<Configuration>({
                available_methods: new Set(),
                password_change_disabled: false,
                password_reset_disabled: false,
                recovery_codes_disabled: false,
            }),
        );

        await act(async () => {
            await router.invalidate();
        });

        await waitFor(() => expect(mocks.redirector).toHaveBeenCalledWith(app));

        expect(checkSafeRedirection).toHaveBeenCalledTimes(1);
    });

    it("leaves an automatic redirection to the rd target alone", async () => {
        mocks.redirectionURL = app;
        vi.mocked(checkSafeRedirection).mockResolvedValue({ auth_level: "sufficient", ok: true });

        await renderPortal({ ...twoFactor, default_redirection_url: home }, [1], "/");

        await waitFor(() => expect(mocks.redirector).toHaveBeenCalledWith(app));
        await settle();

        expect(checkSafeRedirection).toHaveBeenCalledTimes(1);
    });

    it("leaves an identity link to continue on its own and keeps saying the second factor is required", async () => {
        mockQueryParams = { link_provider: "google" };
        vi.mocked(checkSafeRedirection).mockResolvedValue({ auth_level: "sufficient", ok: true });

        await renderPortal({ ...oneFactor, default_redirection_url: home });

        await settle();

        await expectSecondFactorForm("", SecondFactorRequirement.Required);
        expect(checkSafeRedirection).not.toHaveBeenCalled();
    });

    it("leaves a flow to continue on its own and keeps saying the second factor is required", async () => {
        mocks.redirectionURL = app;

        mockQueryParams = { flow: "openid_connect" };

        await renderPortal({ ...oneFactor, default_redirection_url: home });

        await settle();

        await expectSecondFactorForm("", SecondFactorRequirement.Required);
        expect(checkSafeRedirection).not.toHaveBeenCalled();
    });
});
