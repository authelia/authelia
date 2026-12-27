// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useCallback, useEffect, useRef, useState } from "react";

import axios from "axios";
import { useTranslation } from "react-i18next";

import { Button } from "@components/UI/Button";
import { IndexRoute } from "@constants/Routes";
import { FlowID, Logout, LogoutRPInitiated, RedirectionRestoreURL, RedirectionURL } from "@constants/SearchParams";
import { useNotifications } from "@contexts/NotificationsContext";
import { usePortalSearch, useQueryParam } from "@hooks/QueryParam";
import { useRedirector } from "@hooks/Redirector";
import { useRouterNavigate } from "@hooks/RouterNavigate";
import MinimalLayout from "@layouts/MinimalLayout";
import { PortalSearch } from "@root/router/Search";
import { queryClient } from "@services/QueryClient";
import { cancelSignOut, getSignOutPending, signOut } from "@services/SignOut";

type Status = "checking" | "confirming" | "signing-out";

const SignOut = function () {
    const { t: translate } = useTranslation();

    const { createErrorNotification } = useNotifications();
    const redirectionURL = useQueryParam(RedirectionURL);
    const redirector = useRedirector();
    const navigate = useRouterNavigate();
    const flowID = useQueryParam(FlowID);
    const logout = useQueryParam(Logout);
    const rpInitiated = Boolean(flowID) && logout === LogoutRPInitiated;
    const query = usePortalSearch();

    const [status, setStatus] = useState<Status>(rpInitiated ? "checking" : "signing-out");
    const [confirmed, setConfirmed] = useState(false);
    const [client, setClient] = useState<string>();
    const [redirectHost, setRedirectHost] = useState<string>();
    const [redirect, setRedirect] = useState(false);
    const [target, setTarget] = useState<string>();
    const signOutErrorRef = useRef(() => createErrorNotification(translate("There was an issue signing out")));

    useEffect(() => {
        signOutErrorRef.current = () => createErrorNotification(translate("There was an issue signing out"));
    }, [createErrorNotification, translate]);

    const handleRedirection = useCallback(() => {
        if (target) {
            console.log("Redirecting to target URL: " + target);
            redirector(target);
        } else {
            console.log("Redirecting to index route");

            if (query[RedirectionRestoreURL] !== undefined || rpInitiated) {
                const search: PortalSearch = {};

                for (const [key, value] of Object.entries(query)) {
                    if (rpInitiated && (key === Logout || key === FlowID)) continue;

                    search[key === RedirectionRestoreURL ? RedirectionURL : key] = value;
                }

                navigate(IndexRoute, false, false, false, search);
            } else {
                navigate(IndexRoute);
            }
        }
    }, [target, query, rpInitiated, redirector, navigate]);

    useEffect(() => {
        if (status !== "checking" || !rpInitiated || !flowID) return;

        const controller = new AbortController();

        (async () => {
            try {
                const res = await getSignOutPending(flowID, controller.signal);

                if (res.pending) {
                    setClient(res.clientName || res.clientID);
                    setRedirectHost(res.redirectHost);
                }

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
                        ? await signOut(redirectionURL, controller.signal, flowID, confirmed)
                        : await signOut(redirectionURL, controller.signal);
                queryClient.clear();

                if (res?.redirectURL) {
                    setTarget(res.redirectURL);
                } else if (res?.safeTargetURL && redirectionURL) {
                    setTarget(redirectionURL);
                }

                timeoutId = setTimeout(() => {
                    setRedirect(true);
                }, 2000);
            } catch (err) {
                if (axios.isCancel(err)) return;
                console.error(err);
                signOutErrorRef.current();
            }
        })();

        return () => {
            controller.abort();
            if (timeoutId !== undefined) {
                clearTimeout(timeoutId);
            }
        };
    }, [status, confirmed, rpInitiated, flowID, redirectionURL]);

    useEffect(() => {
        if (redirect) {
            handleRedirection();
        }
    }, [redirect, handleRedirection]);

    const handleConfirm = useCallback(() => {
        setConfirmed(true);
        setStatus("signing-out");
    }, []);

    const handleCancel = useCallback(async () => {
        try {
            if (flowID) {
                await cancelSignOut(flowID);
            }
        } catch (err) {
            console.error(err);
            createErrorNotification(translate("There was an issue cancelling the sign out"));
        }

        navigate(IndexRoute);
    }, [flowID, createErrorNotification, translate, navigate]);

    if (status === "checking") {
        return <MinimalLayout title={translate("Sign out")} />;
    }

    if (status === "confirming") {
        return (
            <MinimalLayout title={translate("Sign out")}>
                {client ? (
                    <p className="p-2">{translate("{{client}} has requested that you sign out", { client })}</p>
                ) : null}
                <p className="p-2">{translate("Are you sure you want to sign out?")}</p>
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

    return (
        <MinimalLayout title={translate("Sign out")}>
            <p className="p-2">{translate("You're being signed out and redirected")}...</p>
        </MinimalLayout>
    );
};

export default SignOut;
