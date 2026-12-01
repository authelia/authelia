// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render, screen } from "@testing-library/react";

import { useConfiguration } from "@hooks/Configuration";
import { useMobileCredentials } from "@hooks/MobileCredentials";
import { useUserInfoPOST } from "@hooks/UserInfo";
import { useUserInfoTOTPConfigurationOptional } from "@hooks/UserInfoTOTPConfiguration";
import { useUserWebAuthnCredentials } from "@hooks/WebAuthnCredentials";
import { SecondFactorMethod } from "@models/Methods";
import TwoFactorAuthenticationView from "@views/Settings/TwoFactorAuthentication/TwoFactorAuthenticationView";

const mocks = vi.hoisted(() => ({
    appDevices: [] as any,
    appDevicesError: null as Error | null,
    configuration: undefined as any,
    configurationError: null as Error | null,
    createErrorNotification: vi.fn(),
    credentials: [] as any,
    credentialsError: null as Error | null,
    localStorageMethodAvailable: false,
    refetchAppDevices: vi.fn(),
    refetchConfiguration: vi.fn(),
    refetchCredentials: vi.fn(),
    refetchTOTPConfig: vi.fn(),
    refetchUserInfo: vi.fn(),
    setLocalStorageMethod: vi.fn(),
    totpConfig: { digits: 6, period: 30 } as any,
    totpConfigError: null as Error | null,
    userInfo: undefined as any,
    userInfoError: null as Error | null,
    userInfoFetchedAfterMount: true,
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@contexts/LocalStorageMethodContext", () => ({
    useLocalStorageMethodContext: () => ({
        localStorageMethod: SecondFactorMethod.TOTP,
        localStorageMethodAvailable: mocks.localStorageMethodAvailable,
        setLocalStorageMethod: mocks.setLocalStorageMethod,
    }),
}));

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mocks.createErrorNotification,
    }),
}));

vi.mock("@hooks/Configuration", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return {
        useConfiguration: vi.fn(() =>
            mockQueryResult(mocks.configuration, {
                error: mocks.configurationError,
                refetch: mocks.refetchConfiguration,
            }),
        ),
    };
});

vi.mock("@hooks/UserInfo", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return {
        useUserInfoPOST: vi.fn(() =>
            mockQueryResult(mocks.userInfo, {
                error: mocks.userInfoError,
                isFetchedAfterMount: mocks.userInfoFetchedAfterMount,
                refetch: mocks.refetchUserInfo,
            }),
        ),
    };
});

vi.mock("@hooks/UserInfoTOTPConfiguration", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return {
        useUserInfoTOTPConfigurationOptional: vi.fn(() =>
            mockQueryResult(mocks.totpConfig, { error: mocks.totpConfigError, refetch: mocks.refetchTOTPConfig }),
        ),
    };
});

vi.mock("@hooks/WebAuthnCredentials", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return {
        useUserWebAuthnCredentials: vi.fn(() =>
            mockQueryResult(mocks.credentials, { error: mocks.credentialsError, refetch: mocks.refetchCredentials }),
        ),
    };
});

vi.mock("@hooks/MobileCredentials", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return {
        useMobileCredentials: vi.fn(() =>
            mockQueryResult(mocks.appDevices, { error: mocks.appDevicesError, refetch: mocks.refetchAppDevices }),
        ),
    };
});

vi.mock("@views/Settings/TwoFactorAuthentication/MobileCredentialPanel", () => ({
    default: (props: any) => (
        <div
            data-testid="app-panel"
            data-registration={String(props.registrationAvailable)}
            data-sign-in={String(props.signInEnabled)}
            data-nonce-modes={String(props.nonceModes)}
        >
            <button data-testid="app-refresh" onClick={() => props.handleRefreshState()} />
        </div>
    ),
}));

vi.mock("@views/Settings/TwoFactorAuthentication/OneTimePasswordPanel", () => ({
    default: (props: any) => (
        <div data-testid="otp-panel" data-has-info={props.info !== undefined}>
            <button data-testid="otp-refresh" onClick={() => props.handleRefreshState()} />
            <button data-testid="otp-register-success" onClick={() => props.onRegistrationSuccess?.()} />
            <button data-testid="otp-deleted" onClick={() => props.onDeleted?.()} />
        </div>
    ),
}));

vi.mock("@views/Settings/TwoFactorAuthentication/TwoFactorAuthenticationOptionsPanel", () => ({
    default: (props: any) => (
        <div data-testid="options-panel">
            <button data-testid="options-refresh" onClick={() => props.refresh()} />
        </div>
    ),
}));

vi.mock("@views/Settings/TwoFactorAuthentication/WebAuthnCredentialsDisabledPanel", () => ({
    default: () => <div data-testid="webauthn-disabled-panel" />,
}));

vi.mock("@views/Settings/TwoFactorAuthentication/WebAuthnCredentialsPanel", () => ({
    default: (props: any) => (
        <div data-testid="webauthn-panel" data-has-info={props.info !== undefined}>
            <button data-testid="webauthn-refresh" onClick={() => props.handleRefreshState()} />
            <button data-testid="webauthn-register-success" onClick={() => props.onRegistrationSuccess?.()} />
            <button data-testid="webauthn-deleted" onClick={() => props.onDeleted?.()} />
        </div>
    ),
}));

vi.mock("@views/Settings/TwoFactorAuthentication/RecoveryCodesPanel", () => ({
    default: (props: any) => (
        <div data-testid="recovery-codes-panel">
            <button data-testid="recovery-codes-generated" onClick={() => props.onGenerated?.()} />
        </div>
    ),
}));

vi.mock("@views/Settings/TwoFactorAuthentication/SignOutSuggestionDialog", () => ({
    default: (props: { open: boolean; setClosed: () => void }) =>
        props.open ? (
            <div data-testid="sign-out-suggestion">
                <button data-testid="sign-out-suggestion-dismiss" onClick={() => props.setClosed()} />
            </div>
        ) : null,
}));

const mockRedirectDialogProps = vi.fn();

vi.mock("@views/Settings/TwoFactorAuthentication/RedirectAfterEnrollmentDialog", () => ({
    default: (props: { open: boolean; setClosed: () => void }) => {
        mockRedirectDialogProps(props);

        return props.open ? <div data-testid="redirect-dialog" /> : null;
    },
}));

const bothMethods = { available_methods: new Set([SecondFactorMethod.TOTP, SecondFactorMethod.WebAuthn]) };
const userInfo = {
    has_duo: false,
    has_totp: true,
    has_webauthn: true,
    method: SecondFactorMethod.TOTP,
};

beforeEach(() => {
    vi.clearAllMocks();
    mocks.configuration = bothMethods;
    mocks.appDevices = [];
    mocks.appDevicesError = null;
    mocks.configurationError = null;
    mocks.credentials = [];
    mocks.credentialsError = null;
    mocks.localStorageMethodAvailable = false;
    mocks.totpConfig = { digits: 6, period: 30 };
    mocks.totpConfigError = null;
    mocks.userInfo = userInfo;
    mocks.userInfoError = null;
    mocks.userInfoFetchedAfterMount = true;
});

describe("rendering", () => {
    it("renders OTP panel, WebAuthn panel, and options panel", () => {
        render(<TwoFactorAuthenticationView />);
        expect(screen.getByTestId("otp-panel")).toBeInTheDocument();
        expect(screen.getByTestId("webauthn-panel")).toBeInTheDocument();
        expect(screen.getByTestId("options-panel")).toBeInTheDocument();
    });

    it("queries the configuration and user info", () => {
        render(<TwoFactorAuthenticationView />);
        expect(useConfiguration).toHaveBeenCalledWith();
        expect(useUserInfoPOST).toHaveBeenCalledWith();
    });

    it("hides the OTP panel when TOTP is not an available method", () => {
        mocks.configuration = { available_methods: new Set([SecondFactorMethod.WebAuthn]) };

        render(<TwoFactorAuthenticationView />);

        expect(screen.queryByTestId("otp-panel")).not.toBeInTheDocument();
        expect(screen.getByTestId("webauthn-panel")).toBeInTheDocument();
    });

    it("shows the disabled WebAuthn panel when WebAuthn is not an available method", () => {
        mocks.configuration = { available_methods: new Set([SecondFactorMethod.TOTP]) };

        render(<TwoFactorAuthenticationView />);

        expect(screen.getByTestId("webauthn-disabled-panel")).toBeInTheDocument();
        expect(screen.queryByTestId("webauthn-panel")).not.toBeInTheDocument();
    });

    it("explains that no second factor is required when no methods are available", () => {
        mocks.configuration = { available_methods: new Set() };

        render(<TwoFactorAuthenticationView />);

        expect(
            screen.getByText("There are no protected applications that require a second factor method"),
        ).toBeInTheDocument();
        expect(screen.queryByTestId("otp-panel")).not.toBeInTheDocument();
        expect(screen.queryByTestId("webauthn-panel")).not.toBeInTheDocument();
        expect(screen.queryByTestId("webauthn-disabled-panel")).not.toBeInTheDocument();
    });

    it("hides the options panel while the configuration is unavailable", () => {
        mocks.configuration = undefined;

        render(<TwoFactorAuthenticationView />);

        expect(screen.queryByTestId("options-panel")).not.toBeInTheDocument();
    });

    it("hides the options panel while the user info is unavailable", () => {
        mocks.userInfo = undefined;

        render(<TwoFactorAuthenticationView />);

        expect(screen.queryByTestId("options-panel")).not.toBeInTheDocument();
    });
});

describe("Authelia app", () => {
    it("hides the Authelia app panel when the method is not available", () => {
        render(<TwoFactorAuthenticationView />);

        expect(screen.queryByTestId("app-panel")).not.toBeInTheDocument();
        expect(useMobileCredentials).toHaveBeenCalledWith(false);
        expect(useMobileCredentials).not.toHaveBeenCalledWith(true);
    });

    it("shows the Authelia app panel and enables the devices query when the method is available", () => {
        mocks.configuration = {
            available_methods: new Set([SecondFactorMethod.MobileApp]),
            mobile_credential_registration: false,
        };

        render(<TwoFactorAuthenticationView />);

        expect(screen.getByTestId("app-panel")).toHaveAttribute("data-registration", "false");
        expect(useMobileCredentials).toHaveBeenCalledWith(true);
        expect(
            screen.queryByText("There are no protected applications that require a second factor method"),
        ).not.toBeInTheDocument();
    });

    it("shows the Authelia app panel without sign in when the app is registration only", () => {
        mocks.configuration = {
            available_methods: new Set([SecondFactorMethod.TOTP]),
            mobile_credential_enabled: true,
            mobile_credential_nonce_modes: ["number", "pictures"],
            mobile_credential_registration: true,
        };

        render(<TwoFactorAuthenticationView />);

        const panel = screen.getByTestId("app-panel");

        expect(panel).toHaveAttribute("data-sign-in", "false");
        expect(panel).toHaveAttribute("data-nonce-modes", "undefined");
        expect(useMobileCredentials).toHaveBeenCalledWith(true);
    });

    it("hides the Authelia app panel when the method is disabled", () => {
        mocks.configuration = {
            available_methods: new Set([SecondFactorMethod.TOTP]),
            mobile_credential_enabled: false,
            mobile_credential_registration: false,
        };

        render(<TwoFactorAuthenticationView />);

        expect(screen.queryByTestId("app-panel")).not.toBeInTheDocument();
    });

    it("passes sign in and the nonce modes to the panel when sign in is on", () => {
        mocks.configuration = {
            available_methods: new Set([SecondFactorMethod.MobileApp]),
            mobile_credential_enabled: true,
            mobile_credential_nonce_modes: ["number", "pictures"],
            mobile_credential_registration: true,
        };

        render(<TwoFactorAuthenticationView />);

        const panel = screen.getByTestId("app-panel");

        expect(panel).toHaveAttribute("data-sign-in", "true");
        expect(panel).toHaveAttribute("data-nonce-modes", "number,pictures");
    });

    it("passes the registration availability to the panel", () => {
        mocks.configuration = {
            available_methods: new Set([SecondFactorMethod.MobileApp]),
            mobile_credential_registration: true,
        };

        render(<TwoFactorAuthenticationView />);

        expect(screen.getByTestId("app-panel")).toHaveAttribute("data-registration", "true");
    });

    it("refetches the devices when the panel refreshes", () => {
        mocks.configuration = {
            available_methods: new Set([SecondFactorMethod.MobileApp]),
            mobile_credential_registration: true,
        };

        render(<TwoFactorAuthenticationView />);

        fireEvent.click(screen.getByTestId("app-refresh"));

        expect(mocks.refetchAppDevices).toHaveBeenCalled();
        expect(mocks.refetchUserInfo).toHaveBeenCalled();
        expect(mocks.refetchConfiguration).toHaveBeenCalled();
    });

    it("notifies when the devices cannot be retrieved", () => {
        mocks.configuration = {
            available_methods: new Set([SecondFactorMethod.MobileApp]),
            mobile_credential_registration: true,
        };
        mocks.appDevicesError = new Error("failed");

        render(<TwoFactorAuthenticationView />);

        expect(mocks.createErrorNotification).toHaveBeenCalledWith("There was an issue retrieving the {{item}}");
    });
});

describe("credential fetching", () => {
    it("enables the TOTP configuration query when TOTP is enabled", () => {
        render(<TwoFactorAuthenticationView />);
        expect(useUserInfoTOTPConfigurationOptional).toHaveBeenCalledWith(true);
        expect(useUserInfoTOTPConfigurationOptional).not.toHaveBeenCalledWith(false);
    });

    it("disables the TOTP configuration query when TOTP is disabled", () => {
        mocks.configuration = { available_methods: new Set([SecondFactorMethod.WebAuthn]) };

        render(<TwoFactorAuthenticationView />);

        expect(useUserInfoTOTPConfigurationOptional).toHaveBeenCalledWith(false);
        expect(useUserInfoTOTPConfigurationOptional).not.toHaveBeenCalledWith(true);
    });

    it("disables the TOTP configuration query while the configuration is unavailable", () => {
        mocks.configuration = undefined;

        render(<TwoFactorAuthenticationView />);

        expect(useUserInfoTOTPConfigurationOptional).toHaveBeenCalledWith(false);
        expect(useUserInfoTOTPConfigurationOptional).not.toHaveBeenCalledWith(true);
    });

    it("enables the WebAuthn credentials query when WebAuthn is enabled", () => {
        render(<TwoFactorAuthenticationView />);
        expect(useUserWebAuthnCredentials).toHaveBeenCalledWith(true);
        expect(useUserWebAuthnCredentials).not.toHaveBeenCalledWith(false);
    });

    it("disables the WebAuthn credentials query when WebAuthn is disabled", () => {
        mocks.configuration = { available_methods: new Set([SecondFactorMethod.TOTP]) };

        render(<TwoFactorAuthenticationView />);

        expect(useUserWebAuthnCredentials).toHaveBeenCalledWith(false);
        expect(useUserWebAuthnCredentials).not.toHaveBeenCalledWith(true);
    });
});

describe("local storage method", () => {
    it("selects the sole available method when local storage is available", () => {
        mocks.localStorageMethodAvailable = true;
        mocks.configuration = { available_methods: new Set([SecondFactorMethod.TOTP]) };

        render(<TwoFactorAuthenticationView />);

        expect(mocks.setLocalStorageMethod).toHaveBeenCalledWith(SecondFactorMethod.TOTP);
    });

    it("does not select a method when several are available", () => {
        mocks.localStorageMethodAvailable = true;

        render(<TwoFactorAuthenticationView />);

        expect(mocks.setLocalStorageMethod).not.toHaveBeenCalled();
    });

    it("does not select a method when local storage is unavailable", () => {
        mocks.localStorageMethodAvailable = false;
        mocks.configuration = { available_methods: new Set([SecondFactorMethod.TOTP]) };

        render(<TwoFactorAuthenticationView />);

        expect(mocks.setLocalStorageMethod).not.toHaveBeenCalled();
    });
});

describe("fetch errors", () => {
    it("notifies when the configuration cannot be retrieved", () => {
        mocks.configurationError = new Error("boom");

        render(<TwoFactorAuthenticationView />);

        expect(mocks.createErrorNotification).toHaveBeenCalledWith("There was an issue retrieving the {{item}}");
    });

    it("notifies when the user info cannot be retrieved", () => {
        mocks.userInfoError = new Error("boom");

        render(<TwoFactorAuthenticationView />);

        expect(mocks.createErrorNotification).toHaveBeenCalledWith("There was an issue retrieving the {{item}}");
    });

    it("notifies when the TOTP configuration cannot be retrieved", () => {
        mocks.totpConfigError = new Error("boom");

        render(<TwoFactorAuthenticationView />);

        expect(mocks.createErrorNotification).toHaveBeenCalledWith("There was an issue retrieving the {{item}}");
    });

    it("notifies when the WebAuthn credentials cannot be retrieved", () => {
        mocks.credentialsError = new Error("boom");

        render(<TwoFactorAuthenticationView />);

        expect(mocks.createErrorNotification).toHaveBeenCalledWith("There was an issue retrieving the {{item}}");
    });
});

describe("refreshing", () => {
    it("refetches everything when the TOTP panel asks for a refresh", () => {
        render(<TwoFactorAuthenticationView />);

        expect(mocks.refetchTOTPConfig).not.toHaveBeenCalled();

        fireEvent.click(screen.getByTestId("otp-refresh"));

        expect(mocks.refetchTOTPConfig).toHaveBeenCalledTimes(1);
        expect(mocks.refetchConfiguration).toHaveBeenCalledTimes(1);
        expect(mocks.refetchUserInfo).toHaveBeenCalledTimes(1);
        expect(mocks.refetchCredentials).not.toHaveBeenCalled();
    });

    it("refetches everything when the WebAuthn panel asks for a refresh", () => {
        render(<TwoFactorAuthenticationView />);

        expect(mocks.refetchCredentials).not.toHaveBeenCalled();

        fireEvent.click(screen.getByTestId("webauthn-refresh"));

        expect(mocks.refetchCredentials).toHaveBeenCalledTimes(1);
        expect(mocks.refetchConfiguration).toHaveBeenCalledTimes(1);
        expect(mocks.refetchUserInfo).toHaveBeenCalledTimes(1);
        expect(mocks.refetchTOTPConfig).not.toHaveBeenCalled();
    });

    it("refetches the user info when the options panel asks for a refresh", () => {
        render(<TwoFactorAuthenticationView />);

        expect(mocks.refetchUserInfo).not.toHaveBeenCalled();

        fireEvent.click(screen.getByTestId("options-refresh"));

        expect(mocks.refetchUserInfo).toHaveBeenCalledTimes(1);
    });
});

describe("redirect after enrollment", () => {
    it("does not show the redirect dialog when the user already has MFA devices", () => {
        render(<TwoFactorAuthenticationView />);

        expect(screen.queryByTestId("redirect-dialog")).not.toBeInTheDocument();
        expect(mockRedirectDialogProps).toHaveBeenCalledWith(expect.objectContaining({ open: false }));
    });

    it("shows the redirect dialog after registering the first OTP device", () => {
        mocks.userInfo = { ...userInfo, has_totp: false, has_webauthn: false };

        render(<TwoFactorAuthenticationView />);

        fireEvent.click(screen.getByTestId("otp-register-success"));
        expect(screen.queryByTestId("redirect-dialog")).not.toBeInTheDocument();

        fireEvent.click(screen.getByTestId("sign-out-suggestion-dismiss"));

        expect(screen.getByTestId("redirect-dialog")).toBeInTheDocument();
    });

    it("shows the redirect dialog after registering the first WebAuthn device", () => {
        mocks.userInfo = { ...userInfo, has_totp: false, has_webauthn: false };

        render(<TwoFactorAuthenticationView />);

        fireEvent.click(screen.getByTestId("webauthn-register-success"));
        expect(screen.queryByTestId("redirect-dialog")).not.toBeInTheDocument();

        fireEvent.click(screen.getByTestId("sign-out-suggestion-dismiss"));

        expect(screen.getByTestId("redirect-dialog")).toBeInTheDocument();
    });

    it("does not show the redirect dialog when the user already has Duo configured", () => {
        mocks.userInfo = { ...userInfo, has_duo: true, has_totp: false, has_webauthn: false };

        render(<TwoFactorAuthenticationView />);

        fireEvent.click(screen.getByTestId("otp-register-success"));
        fireEvent.click(screen.getByTestId("sign-out-suggestion-dismiss"));

        expect(screen.queryByTestId("redirect-dialog")).not.toBeInTheDocument();
    });

    it("keeps enrollment blocked until the user info is fetched after mounting", () => {
        mocks.userInfoFetchedAfterMount = false;

        const { rerender } = render(<TwoFactorAuthenticationView />);

        expect(screen.getByTestId("otp-panel")).toHaveAttribute("data-has-info", "false");
        expect(screen.getByTestId("webauthn-panel")).toHaveAttribute("data-has-info", "false");

        mocks.userInfoFetchedAfterMount = true;
        rerender(<TwoFactorAuthenticationView />);

        expect(screen.getByTestId("otp-panel")).toHaveAttribute("data-has-info", "true");
        expect(screen.getByTestId("webauthn-panel")).toHaveAttribute("data-has-info", "true");
    });

    it("keeps cached user info held back when the refetch after mounting fails", () => {
        mocks.userInfoError = new Error("failed");

        const { rerender } = render(<TwoFactorAuthenticationView />);

        expect(screen.getByTestId("otp-panel")).toHaveAttribute("data-has-info", "false");
        expect(screen.getByTestId("webauthn-panel")).toHaveAttribute("data-has-info", "false");

        mocks.userInfoError = null;
        rerender(<TwoFactorAuthenticationView />);

        expect(screen.getByTestId("otp-panel")).toHaveAttribute("data-has-info", "true");

        mocks.userInfoError = new Error("failed again");
        rerender(<TwoFactorAuthenticationView />);

        expect(screen.getByTestId("otp-panel")).toHaveAttribute("data-has-info", "true");
    });

    it("takes the baseline from the user info fetched after mounting rather than the cached one", () => {
        mocks.userInfoFetchedAfterMount = false;

        const { rerender } = render(<TwoFactorAuthenticationView />);

        fireEvent.click(screen.getByTestId("otp-register-success"));

        mocks.userInfo = { ...userInfo, has_totp: false, has_webauthn: false };
        mocks.userInfoFetchedAfterMount = true;
        rerender(<TwoFactorAuthenticationView />);

        fireEvent.click(screen.getByTestId("sign-out-suggestion-dismiss"));

        expect(screen.getByTestId("redirect-dialog")).toBeInTheDocument();
    });

    it("does not re-trigger the redirect dialog for a later registration in the same session", () => {
        mocks.userInfo = { ...userInfo, has_totp: false, has_webauthn: false };

        render(<TwoFactorAuthenticationView />);

        fireEvent.click(screen.getByTestId("otp-register-success"));
        fireEvent.click(screen.getByTestId("sign-out-suggestion-dismiss"));
        expect(screen.getByTestId("redirect-dialog")).toBeInTheDocument();

        mockRedirectDialogProps.mockClear();

        fireEvent.click(screen.getByTestId("webauthn-register-success"));

        expect(mockRedirectDialogProps).toHaveBeenLastCalledWith(expect.objectContaining({ open: false }));

        fireEvent.click(screen.getByTestId("sign-out-suggestion-dismiss"));

        expect(screen.getByTestId("redirect-dialog")).toBeInTheDocument();
    });

    it("replays a registration success that happens before user info resolves", () => {
        mocks.userInfo = undefined;

        const { rerender } = render(<TwoFactorAuthenticationView />);

        fireEvent.click(screen.getByTestId("otp-register-success"));
        expect(screen.queryByTestId("redirect-dialog")).not.toBeInTheDocument();

        mocks.userInfo = { ...userInfo, has_totp: false, has_webauthn: false };
        rerender(<TwoFactorAuthenticationView />);

        fireEvent.click(screen.getByTestId("sign-out-suggestion-dismiss"));

        expect(screen.getByTestId("redirect-dialog")).toBeInTheDocument();
    });
});

describe("sign out suggestion", () => {
    it("isn't shown until something changes", () => {
        render(<TwoFactorAuthenticationView />);

        fireEvent.click(screen.getByTestId("otp-refresh"));
        fireEvent.click(screen.getByTestId("webauthn-refresh"));
        fireEvent.click(screen.getByTestId("options-refresh"));

        expect(screen.queryByTestId("sign-out-suggestion")).not.toBeInTheDocument();
    });

    it.each([
        "otp-register-success",
        "otp-deleted",
        "webauthn-register-success",
        "webauthn-deleted",
        "recovery-codes-generated",
    ])("is shown after %s", (id) => {
        mocks.configuration = { ...bothMethods, recovery_codes_disabled: false };

        render(<TwoFactorAuthenticationView />);
        fireEvent.click(screen.getByTestId(id));

        expect(screen.getByTestId("sign-out-suggestion")).toBeInTheDocument();
    });
});
