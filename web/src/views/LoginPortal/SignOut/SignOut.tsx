// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useCallback, useEffect, useRef, useState } from "react";

import { useNavigate } from "@tanstack/react-router";
import axios from "axios";
import { useTranslation } from "react-i18next";

import { Button } from "@components/UI/Button";
import { IndexRoute } from "@constants/Routes";
import { FlowID, Logout, LogoutRPInitiated, RedirectionRestoreURL, RedirectionURL } from "@constants/SearchParams";
import { useNotifications } from "@contexts/NotificationsContext";
import { usePortalSearch, useQueryParam } from "@hooks/QueryParam";
import { useRedirector } from "@hooks/Redirector";
import MinimalLayout from "@layouts/MinimalLayout";
import { PortalSearch } from "@root/router/Search";
import { queryClient } from "@services/QueryClient";
import { cancelSignOut, getSignOutPending, signOut } from "@services/SignOut";
import { getLogoutConfirm } from "@utils/Configuration";

const FrontChannelLogoutTimeout = 5000;

const StandardRedirectDelay = 2000;

// Long enough to read where the user may still be signed in.
const NoticeRedirectDelay = 4000;

type Frame = { id: number; uri: string };

type Status = "cancelled" | "checking" | "confirming" | "failed" | "signing-out";

// A Relying Party logout is looked up before it's confirmed. Any other logout is only confirmed when another site opened
// this page, as otherwise a link or redirect from any site could sign the user out.
function initialStatus(rpInitiated: boolean): Status {
    if (rpInitiated) return "checking";

    return getLogoutConfirm() ? "confirming" : "signing-out";
}

// Several clients may share a host, which is only worth mentioning once.
function uniqueHosts(frames: Frame[]) {
    return [...new Set(frames.map((frame) => new URL(frame.uri).host))];
}

const SignOut = function () {
    const { t: translate } = useTranslation();

    const { createErrorNotification } = useNotifications();
    const redirectionURL = useQueryParam(RedirectionURL);
    const redirector = useRedirector();
    const navigate = useNavigate();
    const flowID = useQueryParam(FlowID);
    const logout = useQueryParam(Logout);
    const rpInitiated = Boolean(flowID) && logout === LogoutRPInitiated;
    const query = usePortalSearch();

    const [status, setStatus] = useState<Status>(() => initialStatus(rpInitiated));
    const [confirmed, setConfirmed] = useState(false);
    const [client, setClient] = useState<string>();
    const [redirectHost, setRedirectHost] = useState<string>();
    const [returnURL, setReturnURL] = useState<string>();
    const [mismatch, setMismatch] = useState(false);
    const [expired, setExpired] = useState(false);
    const [otherDomains, setOtherDomains] = useState(false);
    const [redirect, setRedirect] = useState(false);
    const [timedOut, setTimedOut] = useState(false);
    const [target, setTarget] = useState<string>();
    const [frames, setFrames] = useState<Frame[]>([]);
    const [loaded, setLoaded] = useState<ReadonlySet<number>>(() => new Set());
    const redirectedRef = useRef(false);
    const signOutErrorRef = useRef(() => createErrorNotification(translate("There was an issue signing out")));

    useEffect(() => {
        signOutErrorRef.current = () => createErrorNotification(translate("There was an issue signing out"));
    }, [createErrorNotification, translate]);

    // The document is reloaded so the Content-Security-Policy of the sign out page, which allows framing the
    // front-channel logout URIs, doesn't apply to the pages which follow it.
    const leave = useCallback(() => {
        const search: PortalSearch = {};

        for (const [key, value] of Object.entries(query)) {
            if (rpInitiated && (key === Logout || key === FlowID)) continue;

            search[key === RedirectionRestoreURL ? RedirectionURL : key] = value;
        }

        void navigate({ reloadDocument: true, search, to: IndexRoute });
    }, [query, rpInitiated, navigate]);

    const handleRedirection = useCallback(() => {
        if (target) {
            console.log("Redirecting to target URL: " + target);
            redirector(target);
        } else {
            console.log("Redirecting to index route");

            leave();
        }
    }, [target, redirector, leave]);

    useEffect(() => {
        if (status !== "checking" || !rpInitiated || !flowID) return;

        const controller = new AbortController();

        (async () => {
            try {
                const res = await getSignOutPending(flowID, controller.signal);

                if (res.pending) {
                    setClient(res.clientName || res.clientID);
                    setRedirectHost(res.redirectHost);
                    setReturnURL(res.returnURL);
                }

                setMismatch(res.mismatch === true);
                setExpired(!res.pending && !res.mismatch);

                // A logout which is no longer pending is still confirmed, so a stale link can't log the user out.
                setStatus("confirming");
            } catch (err) {
                if (axios.isCancel(err)) return;
                console.error(err);

                // Without knowing, the user is asked rather than risk logging them out on behalf of a Relying Party.
                setStatus("confirming");
            }
        })();

        return () => {
            controller.abort();
        };
    }, [status, rpInitiated, flowID]);

    useEffect(() => {
        if (status !== "signing-out") return;

        const controller = new AbortController();
        let timeoutId: ReturnType<typeof setTimeout> | undefined;

        (async () => {
            try {
                // The flow of an unconfirmed sign out is the consent flow it was started from, if any.
                const res =
                    flowID && (confirmed || !rpInitiated)
                        ? await signOut(redirectionURL, controller.signal, flowID, confirmed && rpInitiated)
                        : await signOut(redirectionURL, controller.signal);
                queryClient.clear();

                if (res?.redirectURL) {
                    setTarget(res.redirectURL);
                } else if (res?.safeTargetURL && redirectionURL) {
                    setTarget(redirectionURL);
                }

                const uris = res?.frontChannelLogoutURIs ?? [];
                const delay = res?.otherDomains ? NoticeRedirectDelay : StandardRedirectDelay;

                setOtherDomains(res?.otherDomains === true);

                setFrames(uris.map((uri, id) => ({ id, uri })));

                timeoutId =
                    uris.length > 0
                        ? setTimeout(() => setTimedOut(true), FrontChannelLogoutTimeout)
                        : setTimeout(() => setRedirect(true), delay);
            } catch (err) {
                if (axios.isCancel(err)) return;
                console.error(err);
                signOutErrorRef.current();
                setStatus("failed");
            }
        })();

        return () => {
            controller.abort();
            if (timeoutId !== undefined) {
                clearTimeout(timeoutId);
            }
        };
    }, [status, confirmed, rpInitiated, flowID, redirectionURL]);

    // A frame also loads when the application couldn't sign the user out, such as when the browser blocks its cookies, so
    // only the applications which didn't respond at all are known about.
    const unanswered = frames.filter((frame) => !loaded.has(frame.id));
    const allLoaded = frames.length > 0 && unanswered.length === 0 && (timedOut || !otherDomains);
    const showUnanswered = timedOut && unanswered.length > 0;

    useEffect(() => {
        if (!showUnanswered) return;

        const timeoutId = setTimeout(() => setRedirect(true), NoticeRedirectDelay);

        return () => clearTimeout(timeoutId);
    }, [showUnanswered]);

    useEffect(() => {
        if ((redirect || allLoaded) && !redirectedRef.current) {
            redirectedRef.current = true;
            handleRedirection();
        }
    }, [redirect, allLoaded, handleRedirection]);

    const handleFrameLoad = useCallback((index: number) => {
        setLoaded((previous) => (previous.has(index) ? previous : new Set(previous).add(index)));
    }, []);

    const handleConfirm = useCallback(() => {
        setConfirmed(true);
        setStatus("signing-out");
    }, []);

    const handleRetry = useCallback(() => {
        setStatus("signing-out");
    }, []);

    const handleCancel = useCallback(async () => {
        try {
            if (flowID && rpInitiated) {
                await cancelSignOut(flowID);
            }
        } catch (err) {
            console.error(err);
            createErrorNotification(translate("There was an issue cancelling the sign out"));
        }

        if (returnURL) {
            setStatus("cancelled");
        } else {
            leave();
        }
    }, [flowID, rpInitiated, returnURL, createErrorNotification, translate, leave]);

    if (status === "checking") {
        return <MinimalLayout title={translate("Sign out")} />;
    }

    if (status === "confirming") {
        return (
            <MinimalLayout title={translate("Sign out")}>
                {client ? (
                    <p className="p-2">{translate("{{client}} has requested that you sign out", { client })}</p>
                ) : null}
                {mismatch ? (
                    <p className="p-2">
                        {translate(
                            "This request was made for another account or session. Only the account signed in here will be signed out, and you won't be returned to the application.",
                        )}
                    </p>
                ) : null}
                {expired ? (
                    <p className="p-2">
                        {translate(
                            "This request has expired or was already used, so you won't be returned to the application. You can sign out here, or start again from the application.",
                        )}
                    </p>
                ) : null}
                <p className="p-2">{translate("Are you sure you want to sign out?")}</p>
                <p className="p-2 text-sm text-muted-foreground">
                    {translate(
                        "Applications you signed in to with this account in this browser will also be asked to sign you out.",
                    )}
                </p>
                {redirectHost ? (
                    <p className="p-2">
                        {translate("You'll be redirected to {{host}} afterwards", { host: redirectHost })}
                    </p>
                ) : null}
                <div className="flex flex-row justify-center gap-4 p-2">
                    <Button id="sign-out-confirm" color="primary" onClick={handleConfirm}>
                        {translate("Sign out")}
                    </Button>
                    <Button id="sign-out-cancel" color="primary" variant="outline" onClick={handleCancel}>
                        {translate("Cancel")}
                    </Button>
                </div>
            </MinimalLayout>
        );
    }

    // The user isn't redirected to the application automatically, as it may have already signed them out of itself and
    // would only send them back here.
    if (status === "cancelled" && returnURL) {
        return (
            <MinimalLayout title={translate("Sign out")}>
                <p className="p-2">{translate("You're still signed in")}</p>
                <div className="flex flex-row flex-wrap justify-center gap-4 p-2">
                    <Button id="sign-out-return" color="primary" onClick={() => redirector(returnURL)}>
                        {translate("Return to {{client}}", { client })}
                    </Button>
                    <Button id="sign-out-stay" color="primary" variant="outline" onClick={leave}>
                        {translate("Stay here")}
                    </Button>
                </div>
            </MinimalLayout>
        );
    }

    if (status === "failed") {
        return (
            <MinimalLayout title={translate("Sign out")}>
                <p className="p-2" role="alert">
                    {translate("You haven't been signed out, and may still be signed in on this device")}
                </p>
                <div className="flex flex-row justify-center gap-4 p-2">
                    <Button id="sign-out-retry" color="primary" onClick={handleRetry}>
                        {translate("Try again")}
                    </Button>
                </div>
            </MinimalLayout>
        );
    }

    return (
        <MinimalLayout title={translate("Sign out")}>
            <p className="p-2">{translate("You're being signed out and redirected")}...</p>
            {otherDomains ? (
                <p className="p-2">
                    {translate(
                        "You may still be signed in to applications on other domains, where you have to sign out separately.",
                    )}
                </p>
            ) : null}
            {showUnanswered ? (
                <p className="p-2" role="alert">
                    {translate(
                        "You may still be signed in to {{hosts}}, which didn't respond when asked to sign you out.",
                        { hosts: uniqueHosts(unanswered).join(", ") },
                    )}
                </p>
            ) : null}
            {frames.map((frame) => (
                <iframe
                    key={frame.id}
                    src={frame.uri}
                    title={translate("Front-Channel Logout")}
                    // eslint-disable-next-line @eslint-react/dom-no-unsafe-iframe-sandbox
                    sandbox="allow-scripts allow-same-origin allow-forms"
                    hidden
                    onLoad={() => handleFrameLoad(frame.id)}
                />
            ))}
        </MinimalLayout>
    );
};

export default SignOut;
