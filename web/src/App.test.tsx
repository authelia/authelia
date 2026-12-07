// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createMemoryHistory } from "@tanstack/react-router";
import { act, render, screen } from "@testing-library/react";
import axios from "axios";

import App from "@root/App";
import "@i18n/index";
import { createAppRouter } from "@root/router";
import { queryClient } from "@services/QueryClient";

const mocks = vi.hoisted(() => ({ router: undefined as unknown }));

vi.mock("@root/router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@root/router")>()),
    get router() {
        return mocks.router;
    },
}));

vi.mock("@views/ConsentPortal/ConsentPortal", () => ({
    default: () => <div data-testid="consent-portal" />,
    OpenIDConnectDecisionView: () => null,
    OpenIDConnectDeviceAuthorizationView: () => null,
}));

vi.mock("@views/LoginPortal/SignOut/SignOut", () => ({
    default: () => <div data-testid="sign-out" />,
}));

vi.mock("@views/ResetPassword/ResetPasswordStep1", () => ({
    default: () => <div data-testid="reset-password-step1" />,
}));

vi.mock("@views/ResetPassword/ResetPasswordStep2", () => ({
    default: () => <div data-testid="reset-password-step2" />,
}));

vi.mock("@views/Settings/SettingsRouter", () => ({
    default: () => <div data-testid="settings-router" />,
    ExternalIdentityView: () => null,
    GroupManagementRouteView: () => null,
    SecurityView: () => null,
    SettingsView: () => null,
    TwoFactorAuthenticationView: () => null,
    UserManagementRouteView: () => null,
}));

vi.mock("@views/Revoke/RevokeOneTimeCodeView", () => ({
    default: () => <div data-testid="revoke-one-time-code" />,
}));

vi.mock("@views/Revoke/RevokeResetPasswordTokenView", () => ({
    default: () => <div data-testid="revoke-reset-password" />,
}));

vi.mock("@views/LoginPortal/LoginPortal", () => ({
    AuthenticatedRouteView: () => null,
    default: (props: any) => (
        <div
            data-testid="login-portal"
            data-duo-self-enrollment={String(props.duoSelfEnrollment)}
            data-passkey-login={String(props.passkeyLogin)}
            data-remember-me={String(props.rememberMe)}
            data-reset-password={String(props.resetPassword)}
            data-reset-password-custom-url={props.resetPasswordCustomURL}
            data-registration-url={props.registrationURL}
        />
    ),
    ExternalIdentityLinkView: () => null,
    FirstFactorView: () => null,
    SecondFactorView: () => null,
}));

async function renderAt(path: string) {
    const router = createAppRouter(createMemoryHistory({ initialEntries: [path] }));
    mocks.router = router;

    await router.load();

    await act(async () => {
        render(<App />);
    });
}

beforeEach(() => {
    vi.spyOn(axios, "get").mockResolvedValue({
        data: { data: { authentication_level: 1 }, status: "OK" },
        status: 200,
    });
});

afterEach(() => {
    vi.restoreAllMocks();
    queryClient.clear();
});

it("renders without crashing", async () => {
    await renderAt("/");
});

it("renders the login portal at the index route", async () => {
    await renderAt("/");
    expect(screen.getByTestId("login-portal")).toBeInTheDocument();
});

it("passes the document configuration to the login portal", async () => {
    await renderAt("/");

    const portal = screen.getByTestId("login-portal");
    expect(portal).toHaveAttribute("data-duo-self-enrollment", "true");
    expect(portal).toHaveAttribute("data-passkey-login", "true");
    expect(portal).toHaveAttribute("data-remember-me", "true");
    expect(portal).toHaveAttribute("data-reset-password", "true");
    expect(portal).toHaveAttribute("data-reset-password-custom-url", "");
});

it.each([
    ["/logout", "sign-out"],
    ["/revoke/one-time-code", "revoke-one-time-code"],
    ["/settings/two-factor-authentication", "settings-router"],
    ["/consent/openid/decision", "consent-portal"],
])("renders %s", async (path, testId) => {
    await renderAt(path);
    expect(screen.getByTestId(testId)).toBeInTheDocument();
});

it("falls through to the login portal for unknown paths", async () => {
    await renderAt("/some/unknown/path");
    expect(screen.getByTestId("login-portal")).toBeInTheDocument();
});

describe.each([
    { customURL: "", enabled: "true", name: "reset enabled", step1: "reset-password-step1" },
    { customURL: "", enabled: "false", name: "reset disabled", step1: "login-portal" },
    { customURL: "https://reset.example.com", enabled: "true", name: "custom url set", step1: "login-portal" },
])("reset routes with $name", (tc) => {
    beforeEach(() => {
        document.body.dataset.resetpassword = tc.enabled;
        document.body.dataset.resetpasswordcustomurl = tc.customURL;
    });

    afterEach(() => {
        document.body.dataset.resetpassword = "true";
        document.body.dataset.resetpasswordcustomurl = "";
    });

    it("renders or redirects the start page", async () => {
        await renderAt("/reset-password/step1");
        expect(screen.getByTestId(tc.step1)).toBeInTheDocument();
    });

    it("renders the finish page", async () => {
        await renderAt("/reset-password/step2");
        expect(screen.getByTestId("reset-password-step2")).toBeInTheDocument();
    });

    it("renders the revoke page", async () => {
        await renderAt("/revoke/reset-password");
        expect(screen.getByTestId("revoke-reset-password")).toBeInTheDocument();
    });
});
