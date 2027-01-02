// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import nodeConsole from "node:console";

import { queryClient } from "@services/QueryClient";
import { hasSignedOutNotice } from "@services/SignedOutNotice";
import { cancelSignOut, getSignOutPending, signOut } from "@services/SignOut";
import SignOut from "@views/LoginPortal/SignOut/SignOut";

const mocks = vi.hoisted(() => ({
    createErrorNotification: vi.fn(),
    flowID: undefined as string | undefined,
    logout: undefined as string | undefined,
    logoutConfirm: false,
    navigate: vi.fn(),
    redirectionURL: undefined as string | undefined,
    redirector: vi.fn(),
    restoreURL: undefined as string | undefined,
    search: {} as Record<string, string>,
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({
        t: (key: string, options?: Record<string, string>) =>
            options ? key.replace(/{{(\w+)}}/g, (_, name: string) => options[name] ?? "") : key,
    }),
}));

vi.mock("@constants/Routes", () => ({
    IndexRoute: "/",
}));

vi.mock("@constants/SearchParams", () => ({
    FlowID: "flow_id",
    Logout: "logout",
    LogoutRPInitiated: "rp_initiated",
    RedirectionRestoreURL: "rd_restore",
    RedirectionURL: "rd",
}));

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mocks.createErrorNotification,
    }),
}));

vi.mock("@hooks/QueryParam", () => ({
    usePortalSearch: () => mocks.search,
    useQueryParam: (key: string) => {
        switch (key) {
            case "flow_id":
                return mocks.flowID;
            case "logout":
                return mocks.logout;
            case "rd_restore":
                return mocks.restoreURL;
            default:
                return mocks.redirectionURL;
        }
    },
}));

vi.mock("@hooks/Redirector", () => ({
    useRedirector: () => mocks.redirector,
}));

vi.mock("@tanstack/react-router", () => ({
    useNavigate: () => mocks.navigate,
}));

vi.mock("@layouts/MinimalLayout", () => ({
    default: (props: any) => <div data-testid="layout">{props.children}</div>,
}));

vi.mock("@services/SignOut", () => ({
    cancelSignOut: vi.fn(),
    getSignOutPending: vi.fn(),
    signOut: vi.fn(),
}));

vi.mock("@utils/Configuration", () => ({
    getLogoutConfirm: () => mocks.logoutConfirm,
}));

const cancelSignOutMock = vi.mocked(cancelSignOut);
const getSignOutPendingMock = vi.mocked(getSignOutPending);
const signOutMock = vi.mocked(signOut);

function index(search: Record<string, string>) {
    return { reloadDocument: true, search, to: "/" };
}

const otherDomainsText =
    "You may still be signed in to applications on other domains, where you have to sign out separately.";

function unansweredText(hosts: string) {
    return `You may still be signed in to ${hosts}, which didn't respond when asked to sign you out.`;
}

async function advance(ms: number) {
    await act(async () => {
        await vi.advanceTimersByTimeAsync(ms);
    });
}

beforeEach(() => {
    vi.clearAllMocks();
    globalThis.sessionStorage.clear();
    vi.spyOn(console, "log").mockImplementation(() => {});
    vi.spyOn(console, "error").mockImplementation(() => {});
    mocks.redirectionURL = undefined;
    mocks.restoreURL = undefined;
    mocks.logoutConfirm = false;
    mocks.flowID = undefined;
    mocks.logout = undefined;
    mocks.search = {};
    signOutMock.mockResolvedValue({ safeTargetURL: false } as any);
    getSignOutPendingMock.mockResolvedValue({ pending: false });
    cancelSignOutMock.mockResolvedValue(undefined);
});

afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
});

describe("rendering", () => {
    it("renders sign out message", async () => {
        render(<SignOut />);

        await waitFor(() => expect(signOutMock).toHaveBeenCalled());
        expect(screen.getByText(/You're being signed out and redirected/)).toBeInTheDocument();
    });

    it("signs out with the URL the user was signing in for", async () => {
        mocks.restoreURL = "https://app.example.com";

        render(<SignOut />);

        await waitFor(() =>
            expect(signOutMock).toHaveBeenCalledWith(
                undefined,
                expect.anything(),
                undefined,
                undefined,
                "https://app.example.com",
            ),
        );
    });

    it("signs out with the redirection URL", async () => {
        mocks.redirectionURL = "https://app.example.com";

        render(<SignOut />);

        await waitFor(() => expect(signOutMock).toHaveBeenCalledWith("https://app.example.com", expect.anything()));
    });
});

describe("redirection", () => {
    it("navigates to the index route after the delay", async () => {
        vi.useFakeTimers();

        render(<SignOut />);

        await vi.waitFor(() => expect(signOutMock).toHaveBeenCalled());
        expect(mocks.navigate).not.toHaveBeenCalled();

        await advance(2000);

        expect(mocks.navigate).toHaveBeenCalledWith(index({}));
        expect(mocks.redirector).not.toHaveBeenCalled();
    });

    it("redirects to a safe target URL", async () => {
        vi.useFakeTimers();
        mocks.redirectionURL = "https://app.example.com";
        signOutMock.mockResolvedValue({ safeTargetURL: true } as any);

        render(<SignOut />);

        await vi.waitFor(() => expect(signOutMock).toHaveBeenCalled());

        await advance(2000);

        expect(mocks.redirector).toHaveBeenCalledWith("https://app.example.com");
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("navigates to the index route when the target is not safe", async () => {
        vi.useFakeTimers();
        mocks.redirectionURL = "https://evil.example.com";
        signOutMock.mockResolvedValue({ safeTargetURL: false } as any);

        render(<SignOut />);

        await vi.waitFor(() => expect(signOutMock).toHaveBeenCalled());

        await advance(2000);

        expect(mocks.navigate).toHaveBeenCalledWith(index({}));
        expect(mocks.redirector).not.toHaveBeenCalled();
    });

    it("navigates to the index route when the response is empty", async () => {
        vi.useFakeTimers();
        signOutMock.mockResolvedValue(undefined as any);

        render(<SignOut />);

        await vi.waitFor(() => expect(signOutMock).toHaveBeenCalled());

        await advance(2000);

        expect(mocks.navigate).toHaveBeenCalledWith(index({}));
    });

    it("restores the redirection URL from the restore parameter", async () => {
        vi.useFakeTimers();
        mocks.search = { rd_restore: "https://app.example.com", rm: "GET" };

        render(<SignOut />);

        await vi.waitFor(() => expect(signOutMock).toHaveBeenCalled());

        await advance(2000);

        expect(mocks.navigate).toHaveBeenCalledWith(index({ rd: "https://app.example.com", rm: "GET" }));
    });
});

describe("failures", () => {
    it("notifies when signing out fails", async () => {
        signOutMock.mockRejectedValue(new Error("boom"));

        render(<SignOut />);

        await waitFor(() =>
            expect(mocks.createErrorNotification).toHaveBeenCalledWith("There was an issue signing out"),
        );
        expect(console.error).toHaveBeenCalled();
    });

    it("says the user may still be signed in rather than that they're being signed out", async () => {
        vi.useFakeTimers();
        signOutMock.mockRejectedValue(new Error("boom"));

        render(<SignOut />);

        await vi.waitFor(() => expect(screen.getByRole("alert")).toHaveTextContent(/may still be signed in/));
        expect(screen.queryByText(/You're being signed out and redirected/)).not.toBeInTheDocument();

        await advance(10000);

        expect(mocks.navigate).not.toHaveBeenCalled();
        expect(mocks.redirector).not.toHaveBeenCalled();
    });

    it("signs out when it's tried again", async () => {
        vi.useFakeTimers();
        signOutMock.mockRejectedValueOnce(new Error("boom"));

        render(<SignOut />);

        const button = await vi.waitFor(() => screen.getByText("Try again"));

        await act(async () => {
            fireEvent.click(button);
        });

        expect(signOutMock).toHaveBeenCalledTimes(2);
        expect(screen.getByText(/You're being signed out and redirected/)).toBeInTheDocument();

        await advance(2000);

        expect(mocks.navigate).toHaveBeenCalledWith(index({}));
    });

    it("keeps the confirmation of a relying party logout when it's tried again", async () => {
        mocks.flowID = "flow-1";
        mocks.logout = "rp_initiated";
        getSignOutPendingMock.mockResolvedValue({ clientID: "app", pending: true });
        signOutMock.mockRejectedValueOnce(new Error("boom"));

        render(<SignOut />);

        fireEvent.click(await screen.findByText("Sign out"));
        fireEvent.click(await screen.findByText("Try again"));

        await waitFor(() => expect(signOutMock).toHaveBeenCalledTimes(2));
        expect(signOutMock).toHaveBeenLastCalledWith(undefined, expect.anything(), "flow-1", true);
    });

    it("stays silent when the request is cancelled", async () => {
        signOutMock.mockRejectedValue({ __CANCEL__: true });

        render(<SignOut />);

        await waitFor(() => expect(signOutMock).toHaveBeenCalled());
        expect(mocks.createErrorNotification).not.toHaveBeenCalled();
        expect(console.error).not.toHaveBeenCalled();
    });

    it("does not redirect after unmounting", async () => {
        vi.useFakeTimers();

        const { unmount } = render(<SignOut />);

        await vi.waitFor(() => expect(signOutMock).toHaveBeenCalled());

        unmount();

        await advance(2000);

        expect(mocks.navigate).not.toHaveBeenCalled();
    });
});

describe("cached session data", () => {
    beforeEach(() => {
        queryClient.setQueryData(["state"], { username: "john" });
    });

    afterEach(() => {
        queryClient.clear();
    });

    it("clears the cache once signed out", async () => {
        render(<SignOut />);

        await waitFor(() => expect(queryClient.getQueryData(["state"])).toBeUndefined());
    });

    it("keeps the cache when sign out fails", async () => {
        signOutMock.mockRejectedValue(new Error("failed"));

        render(<SignOut />);

        await waitFor(() => expect(mocks.createErrorNotification).toHaveBeenCalled());
        expect(queryClient.getQueryData(["state"])).toEqual({ username: "john" });
    });
});

describe("confirmation without a flow", () => {
    it("signs out immediately without checking for a pending logout", async () => {
        render(<SignOut />);

        await waitFor(() => expect(signOutMock).toHaveBeenCalledWith(undefined, expect.anything()));
        expect(getSignOutPendingMock).not.toHaveBeenCalled();
        expect(screen.queryByText(/Are you sure you want to sign out\?/)).not.toBeInTheDocument();
    });

    it("never asks for confirmation even when the server has a logout pending", async () => {
        getSignOutPendingMock.mockResolvedValue({ clientID: "app", pending: true });

        render(<SignOut />);

        await waitFor(() => expect(signOutMock).toHaveBeenCalled());
        expect(screen.queryByText("Cancel")).not.toBeInTheDocument();
    });
});

describe("confirmation when another site opened the page", () => {
    beforeEach(() => {
        mocks.logoutConfirm = true;
        mocks.redirectionURL = "https://app.example.com";
        mocks.search = { rd: "https://app.example.com" };
    });

    it("asks for confirmation before signing out", async () => {
        render(<SignOut />);

        expect(await screen.findByText(/Are you sure you want to sign out\?/)).toBeInTheDocument();
        expect(screen.queryByText(/This request has expired/)).not.toBeInTheDocument();
        expect(signOutMock).not.toHaveBeenCalled();
        expect(getSignOutPendingMock).toHaveBeenCalledWith(undefined, expect.anything());
    });

    it("names the provider the user is also signed out of", async () => {
        getSignOutPendingMock.mockResolvedValue({ pending: false, providerName: "Example" });

        render(<SignOut />);

        expect(await screen.findByText("You'll also be signed out of Example")).toBeInTheDocument();
    });

    it("doesn't look up a provider when switching user, which doesn't sign the user out of it", async () => {
        mocks.flowID = "consent-1";

        render(<SignOut />);

        expect(screen.getByText(/Are you sure you want to sign out\?/)).toBeInTheDocument();
        expect(getSignOutPendingMock).not.toHaveBeenCalled();
    });

    it("signs out with the redirection URL once it's confirmed", async () => {
        render(<SignOut />);

        fireEvent.click(await screen.findByText("Sign out"));

        await waitFor(() => expect(signOutMock).toHaveBeenCalledWith("https://app.example.com", expect.anything()));
    });

    it("stays signed in without cancelling a logout when it's rejected", async () => {
        mocks.flowID = "consent-1";

        render(<SignOut />);

        fireEvent.click(screen.getByText("Cancel"));

        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith(index({ rd: "https://app.example.com" })));
        expect(signOutMock).not.toHaveBeenCalled();
        expect(cancelSignOutMock).not.toHaveBeenCalled();
    });

    it("doesn't present a consent flow as a confirmed relying party logout", async () => {
        mocks.flowID = "consent-1";

        render(<SignOut />);

        fireEvent.click(screen.getByText("Sign out"));

        await waitFor(() =>
            expect(signOutMock).toHaveBeenCalledWith("https://app.example.com", expect.anything(), "consent-1", false),
        );
    });
});

describe("confirmation with a flow which isn't a relying party logout", () => {
    beforeEach(() => {
        mocks.flowID = "consent-1";
        mocks.search = { flow: "openid_connect", flow_id: "consent-1" };
    });

    it("signs out immediately with the flow without checking for a pending logout", async () => {
        render(<SignOut />);

        await waitFor(() => expect(signOutMock).toHaveBeenCalledWith(undefined, expect.anything(), "consent-1", false));
        expect(getSignOutPendingMock).not.toHaveBeenCalled();
        expect(screen.queryByText(/Are you sure you want to sign out\?/)).not.toBeInTheDocument();
    });

    it("signs out immediately when the marker has another value", async () => {
        mocks.logout = "other";
        mocks.search = { ...mocks.search, logout: "other" };

        render(<SignOut />);

        await waitFor(() => expect(signOutMock).toHaveBeenCalled());
        expect(getSignOutPendingMock).not.toHaveBeenCalled();
    });

    it("keeps the flow when navigating to the index route", async () => {
        vi.useFakeTimers();

        render(<SignOut />);

        await vi.waitFor(() => expect(signOutMock).toHaveBeenCalled());

        await advance(2000);

        expect(mocks.navigate).toHaveBeenCalledWith(index({ flow: "openid_connect", flow_id: "consent-1" }));
    });
});

describe("confirmation of a relying party logout", () => {
    beforeEach(() => {
        mocks.flowID = "flow-1";
        mocks.logout = "rp_initiated";
        mocks.search = { flow_id: "flow-1", logout: "rp_initiated" };
    });

    it("drops the flow and marker but keeps other parameters when navigating to the index route", async () => {
        vi.useFakeTimers();
        getSignOutPendingMock.mockResolvedValue({ clientID: "app", pending: true });
        mocks.search = { ...mocks.search, rm: "GET" };

        render(<SignOut />);

        const button = await vi.waitFor(() => screen.getByText("Sign out"));

        await act(async () => {
            fireEvent.click(button);
        });

        await vi.waitFor(() => expect(signOutMock).toHaveBeenCalled());

        await advance(2000);

        expect(mocks.navigate).toHaveBeenCalledWith(index({ rm: "GET" }));
    });

    it("asks for confirmation without naming a client when the flow's logout is no longer pending", async () => {
        render(<SignOut />);

        expect(await screen.findByText(/Are you sure you want to sign out\?/)).toBeInTheDocument();
        expect(getSignOutPendingMock).toHaveBeenCalledWith("flow-1", expect.anything());
        expect(screen.queryByText(/has requested that you sign out/)).not.toBeInTheDocument();
        expect(signOutMock).not.toHaveBeenCalled();
    });

    it("explains that the applications are also asked to sign the user out", async () => {
        render(<SignOut />);

        expect(await screen.findByText(/will also be asked to sign you out/)).toBeInTheDocument();
    });

    it("explains when the logout has expired", async () => {
        render(<SignOut />);

        expect(await screen.findByText(/has expired or was already used/)).toBeInTheDocument();
    });

    it.each([
        ["is pending", () => getSignOutPendingMock.mockResolvedValue({ clientID: "app", pending: true })],
        ["is for another account", () => getSignOutPendingMock.mockResolvedValue({ mismatch: true, pending: false })],
        ["can't be determined", () => getSignOutPendingMock.mockRejectedValue(new Error("boom"))],
    ])("doesn't say the logout has expired when it %s", async (_, setup) => {
        setup();

        render(<SignOut />);

        expect(await screen.findByText(/Are you sure you want to sign out\?/)).toBeInTheDocument();
        expect(screen.queryByText(/has expired or was already used/)).not.toBeInTheDocument();
    });

    it("explains when the logout was requested for another account or session", async () => {
        getSignOutPendingMock.mockResolvedValue({ mismatch: true, pending: false });

        render(<SignOut />);

        expect(await screen.findByText(/made for another account or session/)).toBeInTheDocument();
        expect(screen.getByText(/Are you sure you want to sign out\?/)).toBeInTheDocument();
        expect(signOutMock).not.toHaveBeenCalled();
    });

    it("doesn't mention another account when the logout is for this one", async () => {
        getSignOutPendingMock.mockResolvedValue({ clientID: "app", pending: true });

        render(<SignOut />);

        expect(await screen.findByText(/Are you sure you want to sign out\?/)).toBeInTheDocument();
        expect(screen.queryByText(/made for another account or session/)).not.toBeInTheDocument();
    });

    it("does not sign out before it knows whether the logout is pending", async () => {
        getSignOutPendingMock.mockReturnValue(new Promise(() => {}));

        render(<SignOut />);

        await waitFor(() => expect(getSignOutPendingMock).toHaveBeenCalled());
        expect(signOutMock).not.toHaveBeenCalled();
        expect(screen.queryByText("Sign out")).not.toBeInTheDocument();
    });

    it("asks for confirmation when the logout is pending", async () => {
        getSignOutPendingMock.mockResolvedValue({ clientID: "app", clientName: "My App", pending: true });

        render(<SignOut />);

        expect(await screen.findByText(/Are you sure you want to sign out\?/)).toBeInTheDocument();
        expect(screen.getByText(/My App has requested that you sign out/)).toBeInTheDocument();
        expect(signOutMock).not.toHaveBeenCalled();
    });

    it("shows where the End-User is redirected without naming the client", async () => {
        getSignOutPendingMock.mockResolvedValue({ pending: true, redirectHost: "app.example.com" });

        render(<SignOut />);

        expect(await screen.findByText(/You'll be redirected to app.example.com afterwards/)).toBeInTheDocument();
        expect(screen.queryByText(/has requested that you sign out/)).not.toBeInTheDocument();
    });

    it("doesn't mention a redirect when none follows", async () => {
        getSignOutPendingMock.mockResolvedValue({ clientID: "app", pending: true });

        render(<SignOut />);

        expect(await screen.findByText(/Are you sure you want to sign out\?/)).toBeInTheDocument();
        expect(screen.queryByText(/redirected to/)).not.toBeInTheDocument();
    });

    it("names the client by its identifier when it has no name", async () => {
        getSignOutPendingMock.mockResolvedValue({ clientID: "app", pending: true });

        render(<SignOut />);

        expect(await screen.findByText(/app has requested that you sign out/)).toBeInTheDocument();
    });

    it("asks for confirmation when it can't determine whether the logout is pending", async () => {
        getSignOutPendingMock.mockRejectedValue(new Error("boom"));

        render(<SignOut />);

        expect(await screen.findByText(/Are you sure you want to sign out\?/)).toBeInTheDocument();
        expect(signOutMock).not.toHaveBeenCalled();
    });

    it("signs out with the flow once the confirmation is accepted", async () => {
        getSignOutPendingMock.mockResolvedValue({ clientID: "app", pending: true });

        render(<SignOut />);

        const button = await screen.findByText("Sign out");

        await act(async () => {
            fireEvent.click(button);
        });

        await waitFor(() => expect(signOutMock).toHaveBeenCalledWith(undefined, expect.anything(), "flow-1", true));
        expect(screen.getByText(/You're being signed out and redirected/)).toBeInTheDocument();
    });

    it("redirects to the URL the server returns once signed out", async () => {
        vi.useFakeTimers();
        getSignOutPendingMock.mockResolvedValue({ clientID: "app", pending: true });
        signOutMock.mockResolvedValue({
            redirectURL: "https://app.example.com/logged-out?state=abc",
            safeTargetURL: false,
        });

        render(<SignOut />);

        const button = await vi.waitFor(() => screen.getByText("Sign out"));

        await act(async () => {
            fireEvent.click(button);
        });

        await vi.waitFor(() => expect(signOutMock).toHaveBeenCalled());

        await advance(2000);

        expect(mocks.redirector).toHaveBeenCalledWith("https://app.example.com/logged-out?state=abc");
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("does not resend the sign out when it rerenders while the request is in flight", async () => {
        vi.useFakeTimers();
        getSignOutPendingMock.mockResolvedValue({ clientID: "app", pending: true });

        let resolve: (value: any) => void = () => {};

        signOutMock.mockReturnValue(new Promise((r) => (resolve = r)));

        const { rerender } = render(<SignOut />);

        const button = await vi.waitFor(() => screen.getByText("Sign out"));

        await act(async () => {
            fireEvent.click(button);
        });

        await vi.waitFor(() => expect(signOutMock).toHaveBeenCalled());

        rerender(<SignOut />);

        await act(async () => {
            resolve({ redirectURL: "https://app.example.com/logged-out", safeTargetURL: false });
        });

        await advance(2000);

        expect(signOutMock).toHaveBeenCalledTimes(1);
        expect(mocks.redirector).toHaveBeenCalledWith("https://app.example.com/logged-out");
    });

    it("cancels the flow's logout and stays signed in when the confirmation is rejected", async () => {
        getSignOutPendingMock.mockResolvedValue({ clientID: "app", pending: true });

        render(<SignOut />);

        const button = await screen.findByText("Cancel");

        await act(async () => {
            fireEvent.click(button);
        });

        await waitFor(() => expect(cancelSignOutMock).toHaveBeenCalledWith("flow-1"));
        expect(signOutMock).not.toHaveBeenCalled();
        expect(mocks.navigate).toHaveBeenCalledWith(index({}));
        expect(mocks.redirector).not.toHaveBeenCalled();
    });

    describe("cancelled by the user of a known application", () => {
        beforeEach(() => {
            getSignOutPendingMock.mockResolvedValue({
                clientID: "app",
                clientName: "My App",
                pending: true,
                returnURL: "https://app.example.com/",
            });
        });

        it("offers to return to the application without redirecting", async () => {
            render(<SignOut />);

            fireEvent.click(await screen.findByText("Cancel"));

            expect(await screen.findByText(/You're still signed in/)).toBeInTheDocument();
            expect(cancelSignOutMock).toHaveBeenCalledWith("flow-1");
            expect(signOutMock).not.toHaveBeenCalled();
            expect(mocks.redirector).not.toHaveBeenCalled();
            expect(mocks.navigate).not.toHaveBeenCalled();

            fireEvent.click(screen.getByText("Return to My App"));

            expect(mocks.redirector).toHaveBeenCalledWith("https://app.example.com/");
        });

        it("navigates to the index route when the user stays", async () => {
            render(<SignOut />);

            fireEvent.click(await screen.findByText("Cancel"));
            fireEvent.click(await screen.findByText("Stay here"));

            expect(mocks.navigate).toHaveBeenCalledWith(index({}));
            expect(mocks.redirector).not.toHaveBeenCalled();
        });
    });

    it("notifies when cancelling fails but still leaves the page", async () => {
        getSignOutPendingMock.mockResolvedValue({ clientID: "app", pending: true });
        cancelSignOutMock.mockRejectedValue(new Error("boom"));

        render(<SignOut />);

        const button = await screen.findByText("Cancel");

        await act(async () => {
            fireEvent.click(button);
        });

        await waitFor(() =>
            expect(mocks.createErrorNotification).toHaveBeenCalledWith("There was an issue cancelling the sign out"),
        );
        expect(mocks.navigate).toHaveBeenCalledWith(index({}));
    });
});

describe("front-channel logout", () => {
    const uris = ["https://one.example.com/logout", "https://two.example.com/logout"];

    beforeEach(() => {
        const error = nodeConsole.error.bind(nodeConsole);

        vi.spyOn(nodeConsole, "error").mockImplementation((...args: unknown[]) => {
            const [first] = args;

            if (first instanceof Error && first.name === "NotSupportedError") return;

            error(...args);
        });

        signOutMock.mockResolvedValue({ frontChannelLogoutURIs: uris, safeTargetURL: false });
    });

    function frames() {
        return Array.from(document.querySelectorAll("iframe"));
    }

    it("renders a hidden iframe per front-channel logout uri", async () => {
        render(<SignOut />);

        await waitFor(() => expect(frames()).toHaveLength(2));

        expect(frames().map((frame) => frame.getAttribute("src"))).toEqual(uris);
        expect(frames().every((frame) => frame.hasAttribute("hidden"))).toBe(true);
    });

    it("sandboxes each frame so it can't navigate the sign out page or open popups", async () => {
        render(<SignOut />);

        await waitFor(() => expect(frames()).toHaveLength(2));

        for (const frame of frames()) {
            expect(frame.getAttribute("sandbox")?.split(" ").sort()).toEqual([
                "allow-forms",
                "allow-same-origin",
                "allow-scripts",
            ]);
        }
    });

    it("redirects once every frame has loaded", async () => {
        vi.useFakeTimers();

        render(<SignOut />);

        await vi.waitFor(() => expect(frames()).toHaveLength(2));

        await act(async () => {
            fireEvent.load(frames()[0]);
        });

        expect(mocks.navigate).not.toHaveBeenCalled();

        await advance(100);

        await act(async () => {
            fireEvent.load(frames()[1]);
        });

        expect(mocks.navigate).toHaveBeenCalledTimes(1);
        expect(mocks.navigate).toHaveBeenCalledWith(index({}));

        await advance(5000);

        expect(mocks.navigate).toHaveBeenCalledTimes(1);
    });

    it("does not redirect after the standard delay while frames are loading", async () => {
        vi.useFakeTimers();

        render(<SignOut />);

        await vi.waitFor(() => expect(frames()).toHaveLength(2));

        await advance(2000);

        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("says which application didn't respond and leaves time to read it", async () => {
        vi.useFakeTimers();

        render(<SignOut />);

        await advance(0);

        await act(async () => {
            fireEvent.load(frames()[0]);
        });

        await advance(4999);

        expect(screen.queryByRole("alert")).not.toBeInTheDocument();

        await advance(1);

        expect(screen.getByRole("alert")).toHaveTextContent(unansweredText("two.example.com"));
        expect(mocks.navigate).not.toHaveBeenCalled();

        await advance(3999);

        expect(mocks.navigate).not.toHaveBeenCalled();

        await advance(1);

        expect(mocks.navigate).toHaveBeenCalledTimes(1);
    });

    it("mentions each host once when several applications don't respond", async () => {
        vi.useFakeTimers();
        signOutMock.mockResolvedValue({
            frontChannelLogoutURIs: [...uris, "https://one.example.com/other"],
            safeTargetURL: false,
        });

        render(<SignOut />);

        await vi.waitFor(() => expect(frames()).toHaveLength(3));

        await advance(5000);

        expect(screen.getByRole("alert")).toHaveTextContent(unansweredText("one.example.com, two.example.com"));
    });

    it("redirects once an application responds late", async () => {
        vi.useFakeTimers();

        render(<SignOut />);

        await vi.waitFor(() => expect(frames()).toHaveLength(2));

        await advance(5000);

        await act(async () => {
            fireEvent.load(frames()[0]);
        });

        expect(screen.getByRole("alert")).toHaveTextContent(unansweredText("two.example.com"));
        expect(mocks.navigate).not.toHaveBeenCalled();

        await act(async () => {
            fireEvent.load(frames()[1]);
        });

        expect(mocks.navigate).toHaveBeenCalledTimes(1);

        await advance(5000);

        expect(mocks.navigate).toHaveBeenCalledTimes(1);
    });

    it("doesn't redirect after unmounting while an application hasn't responded", async () => {
        vi.useFakeTimers();

        const { unmount } = render(<SignOut />);

        await vi.waitFor(() => expect(frames()).toHaveLength(2));

        await advance(5000);

        unmount();

        await advance(5000);

        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("keeps the 2 second delay without front-channel logout uris", async () => {
        vi.useFakeTimers();
        signOutMock.mockResolvedValue({ safeTargetURL: false });

        render(<SignOut />);

        await vi.waitFor(() => expect(signOutMock).toHaveBeenCalled());

        await advance(1999);

        expect(mocks.navigate).not.toHaveBeenCalled();

        await advance(1);

        expect(mocks.navigate).toHaveBeenCalledWith(index({}));
    });

    it("leaves time to read about the other domains once the frames have loaded", async () => {
        vi.useFakeTimers();

        signOutMock.mockResolvedValue({ frontChannelLogoutURIs: uris, otherDomains: true, safeTargetURL: false });

        render(<SignOut />);
        await advance(0);

        for (const frame of frames()) {
            fireEvent.load(frame);
        }

        await advance(4000);

        expect(mocks.navigate).not.toHaveBeenCalled();

        await advance(1000);

        expect(mocks.navigate).toHaveBeenCalledWith(index({}));
    });

    it("renders a frame for each of duplicate uris", async () => {
        signOutMock.mockResolvedValue({
            frontChannelLogoutURIs: [uris[0], uris[0]],
            safeTargetURL: false,
        });

        render(<SignOut />);

        await waitFor(() => expect(frames()).toHaveLength(2));
    });
});

describe("other domains", () => {
    beforeEach(() => {
        vi.useFakeTimers();
    });

    afterEach(() => {
        vi.useRealTimers();
    });

    it("explains the user may be signed in to them and leaves time to read it", async () => {
        signOutMock.mockResolvedValue({ otherDomains: true, safeTargetURL: false });

        render(<SignOut />);
        await advance(2000);

        expect(screen.getByText(otherDomainsText)).toBeInTheDocument();
        expect(mocks.navigate).not.toHaveBeenCalled();

        await advance(2000);

        expect(mocks.navigate).toHaveBeenCalledWith(index({}));
    });

    it("isn't mentioned when there are none", async () => {
        render(<SignOut />);
        await advance(0);

        expect(screen.queryByText(otherDomainsText)).not.toBeInTheDocument();
    });
});

describe("signed out notice", () => {
    it("is left for the sign in page once the user is signed out", async () => {
        vi.useFakeTimers();

        render(<SignOut />);

        await vi.waitFor(() => expect(signOutMock).toHaveBeenCalled());
        expect(hasSignedOutNotice()).toBe(false);

        await advance(2000);

        expect(mocks.navigate).toHaveBeenCalled();
        expect(hasSignedOutNotice()).toBe(true);
    });

    it("isn't left when the user is redirected elsewhere", async () => {
        vi.useFakeTimers();
        signOutMock.mockResolvedValue({ redirectURL: "https://app.example.com" } as any);

        render(<SignOut />);

        await vi.waitFor(() => expect(signOutMock).toHaveBeenCalled());
        await advance(2000);

        expect(mocks.redirector).toHaveBeenCalledWith("https://app.example.com");
        expect(hasSignedOutNotice()).toBe(false);
    });

    it("isn't left when signing out fails", async () => {
        signOutMock.mockRejectedValue(new Error("boom"));

        render(<SignOut />);

        await waitFor(() => expect(mocks.createErrorNotification).toHaveBeenCalled());
        expect(hasSignedOutNotice()).toBe(false);
    });

    it("isn't left when the sign out is cancelled", async () => {
        mocks.logoutConfirm = true;

        render(<SignOut />);

        fireEvent.click(await screen.findByText("Cancel"));

        await waitFor(() => expect(mocks.navigate).toHaveBeenCalled());
        expect(hasSignedOutNotice()).toBe(false);
    });

    it("isn't left when the user stays after cancelling", async () => {
        mocks.flowID = "flow-1";
        mocks.logout = "rp_initiated";
        getSignOutPendingMock.mockResolvedValue({
            clientID: "app",
            pending: true,
            returnURL: "https://app.example.com",
        });

        render(<SignOut />);

        fireEvent.click(await screen.findByText("Cancel"));
        fireEvent.click(await screen.findByText("Stay here"));

        expect(mocks.navigate).toHaveBeenCalled();
        expect(hasSignedOutNotice()).toBe(false);
    });
});

describe("external provider", () => {
    const text = "You'll also be signed out of Example";
    const url = "https://op.example.com/logout?id_token_hint=a";

    beforeEach(() => {
        vi.useFakeTimers();
    });

    afterEach(() => {
        vi.useRealTimers();
    });

    it("is named while signing out and leaves time to read it", async () => {
        signOutMock.mockResolvedValue({ providerName: "Example", redirectURL: url, safeTargetURL: false });

        render(<SignOut />);
        await advance(2000);

        expect(screen.getByText(text)).toBeInTheDocument();
        expect(mocks.redirector).not.toHaveBeenCalled();

        await advance(2000);

        expect(mocks.redirector).toHaveBeenCalledWith(url);
    });

    it("is named before a relying party logout is confirmed, and doesn't delay the redirect after it", async () => {
        mocks.flowID = "flow-1";
        mocks.logout = "rp_initiated";
        getSignOutPendingMock.mockResolvedValue({
            pending: true,
            providerName: "Example",
            redirectHost: "app.example.com",
        });
        signOutMock.mockResolvedValue({ providerName: "Example", redirectURL: url, safeTargetURL: false });

        render(<SignOut />);
        await advance(0);

        const named = screen.getByText(text);
        const redirected = screen.getByText("You'll be redirected to app.example.com afterwards");

        expect(named.compareDocumentPosition(redirected)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);

        fireEvent.click(screen.getByText("Sign out"));
        await advance(0);

        expect(screen.getByText(text)).toBeInTheDocument();

        await advance(2000);

        expect(mocks.redirector).toHaveBeenCalledWith(url);
    });

    it("isn't mentioned when the user isn't signed out of one", async () => {
        render(<SignOut />);
        await advance(0);

        expect(screen.queryByText(/also be signed out of/)).not.toBeInTheDocument();
    });
});
