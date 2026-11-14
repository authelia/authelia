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
import { fireEvent, render, screen, waitFor } from "@testing-library/react";

import {
    SecondFactorAppSubRoute,
    SecondFactorPasswordSubRoute,
    SecondFactorPushSubRoute,
    SecondFactorRoute,
    SecondFactorTOTPSubRoute,
    SecondFactorWebAuthnSubRoute,
} from "@constants/Routes";
import { SecondFactorMethod } from "@models/Methods";
import { parseSearch, stringifySearch } from "@root/router/Search";
import { AuthenticationLevel } from "@services/State";
import { setPreferred2FAMethod } from "@services/UserInfo";
import SecondFactorForm, {
    MobileCredentialMethodView,
    OneTimePasswordMethodView,
    PasswordMethodView,
    PushNotificationMethodView,
    WebAuthnMethodView,
} from "@views/LoginPortal/SecondFactor/SecondFactorForm";

const mocks = vi.hoisted(() => ({
    createErrorNotification: vi.fn(),
    flowPresent: false,
    localStorageMethodAvailable: false,
    navigate: vi.fn(),
    setLocalStorageMethod: vi.fn(),
    supportsWebAuthn: true,
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@simplewebauthn/browser", () => ({
    browserSupportsWebAuthn: () => mocks.supportsWebAuthn,
}));

vi.mock("@contexts/LocalStorageMethodContext", () => ({
    useLocalStorageMethodContext: () => ({
        localStorageMethodAvailable: mocks.localStorageMethodAvailable,
        setLocalStorageMethod: mocks.setLocalStorageMethod,
    }),
}));

vi.mock("@hooks/Flow", () => ({
    useFlowPresent: () => mocks.flowPresent,
}));

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mocks.createErrorNotification,
    }),
}));

vi.mock("@hooks/RouterNavigate", () => ({
    useRouterNavigate: () => mocks.navigate,
}));

vi.mock("@constants/Routes", () => ({
    SecondFactorAppSubRoute: "/app",
    SecondFactorPasswordSubRoute: "/password",
    SecondFactorPushSubRoute: "/push",
    SecondFactorRoute: "/2fa",
    SecondFactorTOTPSubRoute: "/totp",
    SecondFactorWebAuthnSubRoute: "/webauthn",
    SettingsRoute: "/settings",
    SettingsTwoFactorAuthenticationSubRoute: "/2fa",
}));

vi.mock("@services/UserInfo", () => ({
    setPreferred2FAMethod: vi.fn(),
}));

vi.mock("@layouts/LoginLayout", () => ({
    default: (props: any) => (
        <div data-testid="login-layout" data-title={props.title}>
            {props.children}
        </div>
    ),
}));

vi.mock("@components/LogoutButton", () => ({
    default: () => <button data-testid="logout-button">Logout</button>,
}));

vi.mock("@components/SwitchUserButton", () => ({
    default: () => <button data-testid="switch-user-button">Switch User</button>,
}));

vi.mock("@views/LoginPortal/SecondFactor/MethodSelectionDialog", () => ({
    default: (props: any) => (
        <div
            data-testid="method-selection-dialog"
            data-open={String(props.open)}
            data-webauthn={String(props.webauthn)}
            data-methods={[...props.methods].join(",")}
        >
            <button data-testid="select-totp" onClick={() => props.onClick(1)} />
            <button data-testid="dialog-close" onClick={() => props.onClose()} />
        </div>
    ),
}));

vi.mock("@views/LoginPortal/SecondFactor/OneTimePasswordMethod", () => ({
    default: (props: any) => (
        <div data-testid="otp-method" data-registered={String(props.registered)}>
            <button data-testid="otp-register" onClick={() => props.onRegisterClick()} />
            <button data-testid="otp-error" onClick={() => props.onSignInError(new Error("otp failed"))} />
            <button data-testid="otp-success" onClick={() => props.onSignInSuccess("https://example.com")} />
        </div>
    ),
}));

vi.mock("@views/LoginPortal/SecondFactor/WebAuthnMethod", () => ({
    default: (props: any) => (
        <div data-testid="webauthn-method" data-registered={String(props.registered)}>
            <button data-testid="webauthn-register" onClick={() => props.onRegisterClick()} />
            <button data-testid="webauthn-error" onClick={() => props.onSignInError(new Error("key failed"))} />
            <button data-testid="webauthn-success" onClick={() => props.onSignInSuccess("https://example.com")} />
        </div>
    ),
}));

vi.mock("@views/LoginPortal/SecondFactor/PushNotificationMethod", () => ({
    default: (props: any) => (
        <div data-testid="push-method" data-self-enrollment={String(props.duoSelfEnrollment)}>
            <button data-testid="push-selection" onClick={() => props.onSelectionClick()} />
            <button data-testid="push-error" onClick={() => props.onSignInError(new Error("push failed"))} />
            <button data-testid="push-success" onClick={() => props.onSignInSuccess("https://example.com")} />
        </div>
    ),
}));

vi.mock("@views/LoginPortal/SecondFactor/MobileCredentialMethod", () => ({
    default: (props: any) => (
        <div data-testid="app-method" data-registered={String(props.registered)}>
            <button data-testid="app-register" onClick={() => props.onRegisterClick()} />
            <button data-testid="app-error" onClick={() => props.onSignInError(new Error("app failed"))} />
            <button data-testid="app-success" onClick={() => props.onSignInSuccess("https://example.com")} />
        </div>
    ),
}));

vi.mock("@views/LoginPortal/SecondFactor/PasswordMethod", () => ({
    default: (props: any) => (
        <div data-testid="password-method">
            <button data-testid="password-success" onClick={() => props.onAuthenticationSuccess(undefined)} />
        </div>
    ),
}));

vi.mock("@views/LoginPortal/SecondFactor/RecoveryCodeMethod", () => ({
    default: (props: any) => (
        <div data-testid="recovery-code-method" id={props.id}>
            <button data-testid="recovery-error" onClick={() => props.onSignInError(new Error("recovery failed"))} />
            <button data-testid="recovery-success" onClick={() => props.onSignInSuccess("https://example.com")} />
            <button data-testid="recovery-cancel" onClick={() => props.onCancel()} />
        </div>
    ),
}));

const setPreferredMock = vi.mocked(setPreferred2FAMethod);

const defaultProps = {
    authenticationLevel: AuthenticationLevel.OneFactor,
    configuration: { available_methods: new Set([SecondFactorMethod.TOTP, SecondFactorMethod.WebAuthn]) },
    duoSelfEnrollment: false,
    factorKnowledge: true,
    onAuthenticationSuccess: vi.fn(),
    onMethodChanged: vi.fn(),
    userInfo: {
        display_name: "John",
        groups: [],
        has_duo: false,
        has_mobile_app: true,
        has_totp: true,
        has_webauthn: true,
        username: "John",
    },
} as any;

function createFormRouter(props: any, route: string) {
    const rootRoute = createRootRoute();
    const formRoute = createRoute({
        component: () => <SecondFactorForm {...props} />,
        getParentRoute: () => rootRoute,
        path: SecondFactorRoute,
    });
    const methodRoutes = [
        createRoute({
            component: PasswordMethodView,
            getParentRoute: () => formRoute,
            path: SecondFactorPasswordSubRoute,
        }),
        createRoute({
            component: OneTimePasswordMethodView,
            getParentRoute: () => formRoute,
            path: SecondFactorTOTPSubRoute,
        }),
        createRoute({
            component: WebAuthnMethodView,
            getParentRoute: () => formRoute,
            path: SecondFactorWebAuthnSubRoute,
        }),
        createRoute({
            component: PushNotificationMethodView,
            getParentRoute: () => formRoute,
            path: SecondFactorPushSubRoute,
        }),
        createRoute({
            component: MobileCredentialMethodView,
            getParentRoute: () => formRoute,
            path: SecondFactorAppSubRoute,
        }),
    ];

    return createRouter({
        history: createMemoryHistory({ initialEntries: [`${SecondFactorRoute}${route}`] }),
        parseSearch,
        routeTree: rootRoute.addChildren([formRoute.addChildren(methodRoutes)]),
        stringifySearch,
    });
}

async function renderForm(props: Record<string, any> = {}, route = "/totp") {
    const merged = {
        ...defaultProps,
        onAuthenticationSuccess: vi.fn(),
        onMethodChanged: vi.fn(),
        ...props,
    };
    const router = createFormRouter(merged, route);

    await router.load();

    return {
        ...render(<RouterProvider router={router} />),
        props: merged,
    };
}

beforeEach(() => {
    vi.clearAllMocks();
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.spyOn(console, "error").mockImplementation(() => {});
    mocks.flowPresent = false;
    mocks.localStorageMethodAvailable = false;
    mocks.supportsWebAuthn = true;
    setPreferredMock.mockResolvedValue(undefined as any);
});

afterEach(() => {
    vi.restoreAllMocks();
});

describe("rendering", () => {
    it("renders login layout with user greeting", async () => {
        await renderForm();
        expect(await screen.findByTestId("login-layout")).toHaveAttribute("data-title", "Hi John");
        expect(screen.getByTestId("logout-button")).toBeInTheDocument();
    });

    it("renders methods button when multiple methods available", async () => {
        await renderForm();
        expect(screen.getByText("Methods")).toBeInTheDocument();
        expect(screen.getByTestId("method-selection-dialog")).toBeInTheDocument();
    });

    it("does not render methods button when only one method available", async () => {
        await renderForm({ configuration: { available_methods: new Set([SecondFactorMethod.TOTP]) } });
        expect(screen.queryByText("Methods")).not.toBeInTheDocument();
        expect(screen.queryByTestId("method-selection-dialog")).not.toBeInTheDocument();
    });

    it("hides the Authelia app when the user has no device and registration is unavailable", async () => {
        await renderForm({
            configuration: {
                available_methods: new Set([SecondFactorMethod.TOTP, SecondFactorMethod.MobileApp]),
                mobile_credential_registration: false,
            },
            userInfo: { ...defaultProps.userInfo, has_mobile_app: false },
        });
        expect(screen.queryByText("Methods")).not.toBeInTheDocument();
        expect(screen.queryByTestId("method-selection-dialog")).not.toBeInTheDocument();
    });

    it("excludes the Authelia app from the dialog when the user has no device and registration is unavailable", async () => {
        await renderForm({
            configuration: {
                available_methods: new Set([
                    SecondFactorMethod.TOTP,
                    SecondFactorMethod.WebAuthn,
                    SecondFactorMethod.MobileApp,
                ]),
                mobile_credential_registration: false,
            },
            userInfo: { ...defaultProps.userInfo, has_mobile_app: false },
        });
        expect(screen.getByText("Methods")).toBeInTheDocument();
        expect(screen.getByTestId("method-selection-dialog")).toHaveAttribute(
            "data-methods",
            `${SecondFactorMethod.TOTP},${SecondFactorMethod.WebAuthn}`,
        );
    });

    it("shows the Authelia app when the user has a device", async () => {
        await renderForm({
            configuration: {
                available_methods: new Set([SecondFactorMethod.TOTP, SecondFactorMethod.MobileApp]),
                mobile_credential_registration: false,
            },
            userInfo: { ...defaultProps.userInfo, has_mobile_app: true },
        });
        expect(screen.getByText("Methods")).toBeInTheDocument();
        expect(screen.getByTestId("method-selection-dialog")).toHaveAttribute(
            "data-methods",
            `${SecondFactorMethod.TOTP},${SecondFactorMethod.MobileApp}`,
        );
    });

    it("shows the Authelia app when registration is available", async () => {
        await renderForm({
            configuration: {
                available_methods: new Set([SecondFactorMethod.TOTP, SecondFactorMethod.MobileApp]),
                mobile_credential_registration: true,
            },
            userInfo: { ...defaultProps.userInfo, has_mobile_app: false },
        });
        expect(screen.getByText("Methods")).toBeInTheDocument();
        expect(screen.getByTestId("method-selection-dialog")).toHaveAttribute(
            "data-methods",
            `${SecondFactorMethod.TOTP},${SecondFactorMethod.MobileApp}`,
        );
    });

    it("does not render methods button without the knowledge factor", async () => {
        await renderForm({ factorKnowledge: false });
        expect(screen.queryByText("Methods")).not.toBeInTheDocument();
    });

    it("renders the recovery code link when the user has recovery codes", async () => {
        await renderForm({ userInfo: { ...defaultProps.userInfo, has_recovery_codes: true } }, "/password");
        expect(await screen.findByTestId("password-method")).toBeInTheDocument();
        expect(screen.getByText("Use a recovery code instead")).toBeInTheDocument();
    });

    it("does not render the recovery code link without the knowledge factor", async () => {
        await renderForm(
            { factorKnowledge: false, userInfo: { ...defaultProps.userInfo, has_recovery_codes: true } },
            "/password",
        );
        expect(await screen.findByTestId("password-method")).toBeInTheDocument();
        expect(screen.queryByText("Use a recovery code instead")).not.toBeInTheDocument();
    });

    it("renders the switch user button when a flow is present", async () => {
        mocks.flowPresent = true;

        await renderForm();

        expect(screen.getByTestId("switch-user-button")).toBeInTheDocument();
    });

    it("hides the switch user button without a flow", async () => {
        await renderForm();
        expect(screen.queryByTestId("switch-user-button")).not.toBeInTheDocument();
    });

    it("tells the dialog whether the browser supports WebAuthn", async () => {
        mocks.supportsWebAuthn = false;

        await renderForm();

        expect(screen.getByTestId("method-selection-dialog")).toHaveAttribute("data-webauthn", "false");
    });
});

describe("method routes", () => {
    it("renders the one-time password method", async () => {
        await renderForm({}, "/totp");
        expect(await screen.findByTestId("otp-method")).toHaveAttribute("data-registered", "true");
    });

    it("renders the WebAuthn method", async () => {
        await renderForm({}, "/webauthn");
        expect(await screen.findByTestId("webauthn-method")).toHaveAttribute("data-registered", "true");
    });

    it("renders the push notification method", async () => {
        await renderForm({ duoSelfEnrollment: true }, "/push");
        expect(await screen.findByTestId("push-method")).toHaveAttribute("data-self-enrollment", "true");
    });

    it("renders the Authelia app method", async () => {
        await renderForm({}, "/app");
        expect(await screen.findByTestId("app-method")).toHaveAttribute("data-registered", "true");
    });

    it("renders the password method", async () => {
        await renderForm({}, "/password");
        expect(await screen.findByTestId("password-method")).toBeInTheDocument();
    });
});

describe("method callbacks", () => {
    it("navigates to the settings page to register a one-time password", async () => {
        await renderForm({}, "/totp");
        await screen.findByTestId("otp-method");

        fireEvent.click(screen.getByTestId("otp-register"));

        expect(mocks.navigate).toHaveBeenCalledWith("/settings/2fa");
    });

    it("navigates to the settings page to register a WebAuthn credential", async () => {
        await renderForm({}, "/webauthn");
        await screen.findByTestId("webauthn-method");

        fireEvent.click(screen.getByTestId("webauthn-register"));

        expect(mocks.navigate).toHaveBeenCalledWith("/settings/2fa");
    });

    it("navigates to the settings page to register an Authelia app device", async () => {
        await renderForm({}, "/app");
        await screen.findByTestId("app-method");

        fireEvent.click(screen.getByTestId("app-register"));

        expect(mocks.navigate).toHaveBeenCalledWith("/settings/2fa");
    });

    it("surfaces Authelia app errors as notifications", async () => {
        await renderForm({}, "/app");
        await screen.findByTestId("app-method");

        fireEvent.click(screen.getByTestId("app-error"));

        expect(mocks.createErrorNotification).toHaveBeenCalledWith("app failed");
    });

    it("forwards a successful Authelia app sign in", async () => {
        const { props } = await renderForm({}, "/app");
        await screen.findByTestId("app-method");

        fireEvent.click(screen.getByTestId("app-success"));

        expect(props.onAuthenticationSuccess).toHaveBeenCalledWith("https://example.com");
    });

    it("surfaces one-time password errors as notifications", async () => {
        await renderForm({}, "/totp");
        await screen.findByTestId("otp-method");

        fireEvent.click(screen.getByTestId("otp-error"));

        expect(mocks.createErrorNotification).toHaveBeenCalledWith("otp failed");
    });

    it("surfaces WebAuthn errors as notifications", async () => {
        await renderForm({}, "/webauthn");
        await screen.findByTestId("webauthn-method");

        fireEvent.click(screen.getByTestId("webauthn-error"));

        expect(mocks.createErrorNotification).toHaveBeenCalledWith("key failed");
    });

    it("surfaces push errors as notifications", async () => {
        await renderForm({}, "/push");
        await screen.findByTestId("push-method");

        fireEvent.click(screen.getByTestId("push-error"));

        expect(mocks.createErrorNotification).toHaveBeenCalledWith("push failed");
    });

    it("forwards a successful one-time password sign in", async () => {
        const { props } = await renderForm({}, "/totp");
        await screen.findByTestId("otp-method");

        fireEvent.click(screen.getByTestId("otp-success"));

        expect(props.onAuthenticationSuccess).toHaveBeenCalledWith("https://example.com");
    });

    it("forwards a successful password sign in", async () => {
        const { props } = await renderForm({}, "/password");
        await screen.findByTestId("password-method");

        fireEvent.click(screen.getByTestId("password-success"));

        expect(props.onAuthenticationSuccess).toHaveBeenCalledWith(undefined);
    });

    it("reports a Duo device selection as a method change", async () => {
        const { props } = await renderForm({}, "/push");
        await screen.findByTestId("push-method");

        fireEvent.click(screen.getByTestId("push-selection"));

        expect(props.onMethodChanged).toHaveBeenCalled();
    });
});

describe("method selection", () => {
    it("opens the dialog from the methods button", async () => {
        await renderForm();

        fireEvent.click(screen.getByText("Methods"));

        await waitFor(() => expect(screen.getByTestId("method-selection-dialog")).toHaveAttribute("data-open", "true"));
    });

    it("closes the dialog", async () => {
        await renderForm();

        fireEvent.click(screen.getByText("Methods"));
        await waitFor(() => expect(screen.getByTestId("method-selection-dialog")).toHaveAttribute("data-open", "true"));

        fireEvent.click(screen.getByTestId("dialog-close"));

        await waitFor(() =>
            expect(screen.getByTestId("method-selection-dialog")).toHaveAttribute("data-open", "false"),
        );
    });

    it("persists the method on the server when local storage is unavailable", async () => {
        const { props } = await renderForm();

        fireEvent.click(screen.getByTestId("select-totp"));

        await waitFor(() => expect(setPreferredMock).toHaveBeenCalledWith(SecondFactorMethod.TOTP));
        expect(mocks.setLocalStorageMethod).not.toHaveBeenCalled();
        await waitFor(() => expect(props.onMethodChanged).toHaveBeenCalled());
    });

    it("stores the method locally when local storage is available", async () => {
        mocks.localStorageMethodAvailable = true;

        const { props } = await renderForm();

        fireEvent.click(screen.getByTestId("select-totp"));

        await waitFor(() => expect(mocks.setLocalStorageMethod).toHaveBeenCalledWith(SecondFactorMethod.TOTP));
        expect(setPreferredMock).not.toHaveBeenCalled();
        await waitFor(() => expect(props.onMethodChanged).toHaveBeenCalled());
    });

    it("notifies when the preferred method cannot be persisted", async () => {
        setPreferredMock.mockRejectedValue(new Error("boom"));

        const { props } = await renderForm();

        fireEvent.click(screen.getByTestId("select-totp"));

        await waitFor(() =>
            expect(mocks.createErrorNotification).toHaveBeenCalledWith(
                "There was an issue updating preferred second factor method",
            ),
        );
        await waitFor(() => expect(props.onMethodChanged).toHaveBeenCalled());
    });

    it("closes the dialog after a method is selected", async () => {
        await renderForm();

        fireEvent.click(screen.getByText("Methods"));
        await waitFor(() => expect(screen.getByTestId("method-selection-dialog")).toHaveAttribute("data-open", "true"));

        fireEvent.click(screen.getByTestId("select-totp"));

        await waitFor(() =>
            expect(screen.getByTestId("method-selection-dialog")).toHaveAttribute("data-open", "false"),
        );
    });
});

describe("recovery code mode", () => {
    const recoveryUserInfo = { ...defaultProps.userInfo, has_recovery_codes: true };

    it("switches to the recovery code method from the link", async () => {
        await renderForm({ userInfo: recoveryUserInfo }, "/totp");
        await screen.findByTestId("otp-method");

        fireEvent.click(screen.getByText("Use a recovery code instead"));

        expect(await screen.findByTestId("recovery-code-method")).toHaveAttribute("id", "recovery-code-method");
        expect(screen.queryByTestId("otp-method")).not.toBeInTheDocument();
        expect(screen.queryByText("Use a recovery code instead")).not.toBeInTheDocument();
    });

    it("surfaces recovery code errors as notifications", async () => {
        await renderForm({ userInfo: recoveryUserInfo }, "/totp");

        fireEvent.click(await screen.findByText("Use a recovery code instead"));
        fireEvent.click(await screen.findByTestId("recovery-error"));

        expect(mocks.createErrorNotification).toHaveBeenCalledWith("recovery failed");
    });

    it("forwards a successful recovery code sign in", async () => {
        const { props } = await renderForm({ userInfo: recoveryUserInfo }, "/totp");

        fireEvent.click(await screen.findByText("Use a recovery code instead"));
        fireEvent.click(await screen.findByTestId("recovery-success"));

        expect(props.onAuthenticationSuccess).toHaveBeenCalledWith("https://example.com");
    });

    it("returns to the second factor method when cancelled", async () => {
        await renderForm({ userInfo: recoveryUserInfo }, "/totp");

        fireEvent.click(await screen.findByText("Use a recovery code instead"));
        fireEvent.click(await screen.findByTestId("recovery-cancel"));

        expect(await screen.findByTestId("otp-method")).toBeInTheDocument();
        expect(screen.queryByTestId("recovery-code-method")).not.toBeInTheDocument();
        expect(screen.getByText("Use a recovery code instead")).toBeInTheDocument();
    });
});

it("refuses to render a method view outside the second factor route", () => {
    vi.spyOn(console, "error").mockImplementation(() => {});

    expect(() => render(<PasswordMethodView />)).toThrow(
        "Second factor method views must be rendered within the SecondFactorForm route",
    );
});
