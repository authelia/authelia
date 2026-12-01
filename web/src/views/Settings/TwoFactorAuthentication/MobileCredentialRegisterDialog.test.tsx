// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render, screen } from "@testing-library/react";

import {
    cancelMobileCredentialRegistration,
    deleteMobileCredential,
    getMobileCredentialRegistration,
    startMobileCredentialRegistration,
} from "@services/MobileCredential";
import MobileCredentialRegisterDialog from "@views/Settings/TwoFactorAuthentication/MobileCredentialRegisterDialog";

const mocks = vi.hoisted(() => ({
    createErrorNotification: vi.fn(),
    createSuccessNotification: vi.fn(),
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mocks.createErrorNotification,
        createSuccessNotification: mocks.createSuccessNotification,
    }),
}));

vi.mock("@services/MobileCredential", () => ({
    cancelMobileCredentialRegistration: vi.fn(),
    deleteMobileCredential: vi.fn(),
    getMobileCredentialRegistration: vi.fn(),
    startMobileCredentialRegistration: vi.fn(),
}));

vi.mock("@components/CopyButton", () => ({
    default: (props: any) => (
        <button data-testid="copy-button" data-value={props.value ?? ""}>
            {props.children}
        </button>
    ),
}));

vi.mock("@components/SuccessIcon", () => ({
    default: () => <div data-testid="success-icon" />,
}));

vi.mock("qrcode.react", () => ({
    QRCodeSVG: (props: any) => <div data-testid="qr-code" data-value={props.value} />,
}));

const startMock = vi.mocked(startMobileCredentialRegistration);
const getMock = vi.mocked(getMobileCredentialRegistration);
const cancelMock = vi.mocked(cancelMobileCredentialRegistration);
const deleteMock = vi.mocked(deleteMobileCredential);

const device = { model: "iPhone15,2", name: "Jane's iPhone", platform: "iOS" };

const qr = "authelia-mobile://login.example.com/api/register/app/abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQ";

function expiry(seconds = 300) {
    return Math.floor(Date.now() / 1000) + seconds;
}

function renderDialog(open = true) {
    const setClosed = vi.fn();
    const handleRefresh = vi.fn();

    return {
        ...render(<MobileCredentialRegisterDialog open={open} setClosed={setClosed} handleRefresh={handleRefresh} />),
        handleRefresh,
        setClosed,
    };
}

async function renderRegistered(registered: { device?: typeof device; id?: number }) {
    getMock
        .mockResolvedValueOnce({ device, expires_at: expiry(), state: "registering" })
        .mockResolvedValueOnce({ state: "registered", ...registered });

    const rendered = renderDialog();

    await vi.waitFor(() => expect(screen.getByTestId("qr-code")).toBeInTheDocument());
    await vi.advanceTimersByTimeAsync(4000);

    return rendered;
}

beforeEach(() => {
    vi.clearAllMocks();
    vi.useFakeTimers();
    vi.spyOn(console, "error").mockImplementation(() => {});
    startMock.mockResolvedValue({ expires_at: expiry(), qr });
    getMock.mockResolvedValue({ expires_at: expiry(), state: "waiting" });
    cancelMock.mockResolvedValue(undefined);
    deleteMock.mockResolvedValue({ data: { status: "OK" } } as any);
});

afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
});

it("does nothing while closed", async () => {
    renderDialog(false);

    await vi.advanceTimersByTimeAsync(5000);

    expect(startMock).not.toHaveBeenCalled();
});

it("shows the qr code, its text and a countdown", async () => {
    renderDialog();

    await vi.waitFor(() => expect(screen.getByTestId("qr-code")).toHaveAttribute("data-value", qr));
    expect(screen.getByDisplayValue(qr)).toBeInTheDocument();
    expect(screen.getByTestId("copy-button")).toHaveAttribute("data-value", qr);
    expect(document.getElementById("mobile-credential-register-countdown")).toBeInTheDocument();
});

it("hides the qr code once a phone is registering and shows the device", async () => {
    getMock
        .mockResolvedValueOnce({ expires_at: expiry(), state: "waiting" })
        .mockResolvedValueOnce({ device, expires_at: expiry(), state: "registering" });

    renderDialog();

    await vi.waitFor(() => expect(screen.getByTestId("qr-code")).toBeInTheDocument());
    expect(getMock).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(2000);
    expect(getMock).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId("qr-code")).toBeInTheDocument();

    await vi.advanceTimersByTimeAsync(2000);
    expect(screen.queryByTestId("qr-code")).not.toBeInTheDocument();
    expect(screen.queryByDisplayValue(qr)).not.toBeInTheDocument();
    expect(screen.queryByTestId("copy-button")).not.toBeInTheDocument();
    expect(screen.getByText("A phone is registering")).toBeInTheDocument();
    expect(screen.getByText("Jane's iPhone, iPhone15,2")).toBeInTheDocument();
    expect(screen.getByText("Confirm on the phone to finish registering it.")).toBeInTheDocument();
    expect(document.getElementById("mobile-credential-register-countdown")).toBeInTheDocument();

    await vi.advanceTimersByTimeAsync(2000);
    expect(getMock).toHaveBeenCalledTimes(3);
});

it("shows the registered device with a way to remove it and refreshes the device list", async () => {
    const { handleRefresh, setClosed } = await renderRegistered({ device, id: 12 });

    expect(screen.getByTestId("success-icon")).toBeInTheDocument();
    expect(screen.getByText("This device was registered")).toBeInTheDocument();
    expect(screen.getByText("Jane's iPhone, iPhone15,2")).toBeInTheDocument();
    expect(screen.getByText("If you do not recognize this device, remove it now.")).toBeInTheDocument();
    expect(screen.getByText("Remove")).toBeInTheDocument();
    expect(screen.queryByTestId("qr-code")).not.toBeInTheDocument();
    expect(mocks.createSuccessNotification).toHaveBeenCalledTimes(1);
    expect(handleRefresh).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(10000);
    expect(setClosed).not.toHaveBeenCalled();
    expect(getMock).toHaveBeenCalledTimes(2);

    fireEvent.click(screen.getByText("Close"));

    expect(setClosed).toHaveBeenCalledTimes(1);
    expect(cancelMock).not.toHaveBeenCalled();
    expect(deleteMock).not.toHaveBeenCalled();
});

it("removes the registered device", async () => {
    const { setClosed } = await renderRegistered({ device, id: 12 });

    fireEvent.click(screen.getByText("Remove"));

    await vi.waitFor(() => expect(setClosed).toHaveBeenCalledTimes(1));
    expect(deleteMock).toHaveBeenCalledWith(12);
    expect(mocks.createSuccessNotification).toHaveBeenCalledTimes(2);
    expect(mocks.createErrorNotification).not.toHaveBeenCalled();
    expect(cancelMock).not.toHaveBeenCalled();
});

it.each([
    ["rejected", () => deleteMock.mockResolvedValueOnce({ data: { status: "KO" } } as any)],
    ["failed", () => deleteMock.mockRejectedValueOnce(new Error("network"))],
])("keeps the registered device shown when the removal is %s", async (_, setup) => {
    setup();

    const { setClosed } = await renderRegistered({ device, id: 12 });

    fireEvent.click(screen.getByText("Remove"));

    await vi.waitFor(() => expect(mocks.createErrorNotification).toHaveBeenCalledTimes(1));
    expect(setClosed).not.toHaveBeenCalled();
    expect(screen.getByText("Jane's iPhone, iPhone15,2")).toBeInTheDocument();
    expect(screen.getByText("Remove")).toBeEnabled();
});

it("offers no removal when the registered device cannot be identified", async () => {
    await renderRegistered({ device });

    expect(screen.getByText("Jane's iPhone, iPhone15,2")).toBeInTheDocument();
    expect(screen.queryByText("Remove")).not.toBeInTheDocument();
});

it.each(["failed", "expired"] as const)("shows the failure for %s and starts again", async (state) => {
    getMock.mockResolvedValueOnce({ state });

    renderDialog();

    await vi.waitFor(() => expect(screen.getByTestId("qr-code")).toBeInTheDocument());
    await vi.advanceTimersByTimeAsync(2000);

    expect(screen.getByText("Registration failed. Start again.")).toBeInTheDocument();
    expect(screen.queryByTestId("qr-code")).not.toBeInTheDocument();

    await vi.advanceTimersByTimeAsync(10000);
    expect(getMock).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByText("Start again"));

    await vi.waitFor(() => expect(startMock).toHaveBeenCalledTimes(2));
    await vi.waitFor(() => expect(screen.getByTestId("qr-code")).toBeInTheDocument());
});

it("shows the failure when the registration can no longer be found", async () => {
    getMock.mockRejectedValueOnce(new Error("not found"));

    renderDialog();

    await vi.waitFor(() => expect(screen.getByTestId("qr-code")).toBeInTheDocument());
    await vi.advanceTimersByTimeAsync(2000);

    expect(screen.getByText("Registration failed. Start again.")).toBeInTheDocument();
});

it("shows the failure when the registration cannot be started", async () => {
    startMock.mockRejectedValueOnce(new Error("forbidden"));

    renderDialog();

    await vi.waitFor(() => expect(screen.getByText("Registration failed. Start again.")).toBeInTheDocument());
    expect(mocks.createErrorNotification).toHaveBeenCalled();
    expect(getMock).not.toHaveBeenCalled();
});

it("cancels the registration and stops polling when closed", async () => {
    const { setClosed } = renderDialog();

    await vi.waitFor(() => expect(screen.getByTestId("qr-code")).toBeInTheDocument());

    fireEvent.click(screen.getByText("Cancel"));

    await vi.waitFor(() => expect(cancelMock).toHaveBeenCalledTimes(1));
    expect(setClosed).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(10000);
    expect(getMock).not.toHaveBeenCalled();
});
