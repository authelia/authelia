// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ReactNode, createContext, useCallback, useEffect, useMemo, useRef, useState } from "react";

import { useTranslation } from "react-i18next";

import { Button } from "@components/UI/Button";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from "@components/UI/Dialog";
import { SettingsRoute, SettingsTwoFactorAuthenticationSubRoute } from "@constants/Routes";
import { useNotifications } from "@contexts/NotificationsContext";
import { useRouterNavigate } from "@hooks/RouterNavigate";
import { UserInfo } from "@models/UserInfo";
import {
    AdminElevationFailedError,
    AdminSessionElevation,
    deleteAdminSessionElevation,
    getAdminSessionElevation,
    setAdminElevationHandler,
} from "@services/AdminSessionElevation";
import { getUserInfo } from "@services/UserInfo";
import { UserSessionElevation } from "@services/UserSessionElevation";
import AdminElevationDialog, { AdminElevationDialogResult } from "@views/Settings/Common/AdminElevationDialog";
import ReauthenticationDialog from "@views/Settings/Common/ReauthenticationDialog";
import SecondFactorDialog from "@views/Settings/Common/SecondFactorDialog";

export interface AdminElevationContextValue {
    elevated: boolean;
    expiresAt: number;
    lapses: number;
    endSession: () => Promise<boolean>;
    ensureElevated: () => Promise<boolean>;
    refresh: () => Promise<void>;
}

export const AdminElevationContext = createContext<AdminElevationContextValue | null>(null);

const maxTimeoutDelay = 2_147_483_647;

const secondFactorElevation: UserSessionElevation = {
    can_skip_second_factor: false,
    elevated: false,
    expires: 0,
    factor_knowledge: true,
    require_second_factor: true,
    require_second_factor_sessions: false,
    skip_second_factor: false,
};

type Stage = "code" | "reauthentication" | "registration" | "second_factor";

type Outcome = "cancelled" | "elevated" | "failed";

interface Flow {
    elevated: Promise<boolean>;
    outcome: Promise<Outcome>;
}

interface Pending {
    stage: Stage;
    resolve: (_result: AdminElevationDialogResult) => void;
}

interface Props {
    children: ReactNode;
}

function isElevated(status: AdminSessionElevation) {
    return status.elevated && status.expires > 0;
}

function nextStage(status: AdminSessionElevation): Stage | undefined {
    if (status.second_factor && !status.has_second_factor) return "registration";
    if (status.require_reauthentication) return "reauthentication";
    if (status.second_factor) return "second_factor";
    if (isElevated(status)) return undefined;

    return "code";
}

function handleOpened() {
    return undefined;
}

export default function AdminElevationContextProvider(props: Props) {
    const { t: translate } = useTranslation("settings");
    const { createErrorNotification } = useNotifications();
    const navigate = useRouterNavigate();

    const [status, setStatus] = useState<AdminSessionElevation>();
    const [elevated, setElevated] = useState(false);
    const [expiresAt, setExpiresAt] = useState(0);
    const [lapses, setLapses] = useState(0);
    const [info, setInfo] = useState<UserInfo>();
    const [pending, setPending] = useState<Pending>();
    const pendingRef = useRef<Pending>(undefined);
    const flowRef = useRef<Flow>(undefined);
    const generationRef = useRef(0);
    const elevatedRef = useRef(false);
    const mountedRef = useRef(true);

    const applyElevated = useCallback((value: boolean) => {
        elevatedRef.current = value;
        setElevated(value);
    }, []);

    const load = useCallback(async () => {
        const generation = ++generationRef.current;
        const next = await getAdminSessionElevation();

        if (generation !== generationRef.current) return { accepted: false, status: next };

        setStatus(next);
        applyElevated(isElevated(next));
        setExpiresAt(isElevated(next) ? Date.now() + next.expires * 1000 : 0);

        return { accepted: true, status: next };
    }, [applyElevated]);

    const loadAccepted = useCallback(async () => {
        for (;;) {
            const { accepted, status } = await load();

            if (accepted || !mountedRef.current) return status;
        }
    }, [load]);

    const prompt = useCallback(
        (stage: Stage) =>
            new Promise<AdminElevationDialogResult>((resolve) => {
                if (!mountedRef.current) {
                    resolve("cancelled");

                    return;
                }

                const next = { resolve, stage };

                pendingRef.current = next;
                setPending(next);
            }),
        [],
    );

    const settle = (current: Pending, result: AdminElevationDialogResult) => {
        if (pendingRef.current === current) pendingRef.current = undefined;

        setPending((latest) => (latest === current ? undefined : latest));
        current.resolve(result);
    };

    const run = useCallback(async (): Promise<Outcome> => {
        try {
            const [user, initial] = await Promise.all([getUserInfo(), loadAccepted()]);

            if (!mountedRef.current) return "cancelled";

            setInfo(user);

            let current = initial;

            for (;;) {
                const stage = nextStage(current);

                if (stage === undefined && elevatedRef.current) return "elevated";

                if (stage !== undefined) {
                    const result = await prompt(stage);

                    if (result === "cancelled") {
                        if (!mountedRef.current) return "cancelled";

                        setStatus({ ...current, elevated: false });
                        applyElevated(false);
                        setExpiresAt(0);

                        return "cancelled";
                    }
                }

                current = await loadAccepted();

                if (!mountedRef.current) return "cancelled";
            }
        } catch (err) {
            console.error(err);
            createErrorNotification(translate("Failed to get the administrator session elevation status"));

            return "failed";
        }
    }, [applyElevated, createErrorNotification, loadAccepted, prompt, translate]);

    const elevate = useCallback(() => {
        if (!flowRef.current) {
            const outcome = run().finally(() => {
                flowRef.current = undefined;
            });

            flowRef.current = { elevated: outcome.then((result) => result === "elevated"), outcome };
        }

        return flowRef.current;
    }, [run]);

    const ensureElevated = useCallback(() => elevate().elevated, [elevate]);

    const handleElevation = useCallback(async () => {
        const outcome = await elevate().outcome;

        if (outcome === "failed") throw new AdminElevationFailedError();

        return outcome === "elevated";
    }, [elevate]);

    const endSession = useCallback(async () => {
        try {
            await deleteAdminSessionElevation();

            generationRef.current++;

            setStatus(undefined);
            applyElevated(false);
            setExpiresAt(0);

            return true;
        } catch (err) {
            console.error(err);
            createErrorNotification(translate("Failed to end the administrator session"));

            return false;
        }
    }, [applyElevated, createErrorNotification, translate]);

    const refresh = useCallback(async () => {
        await load().catch(console.error);
    }, [load]);

    useEffect(() => {
        mountedRef.current = true;

        return () => {
            mountedRef.current = false;
            pendingRef.current?.resolve("cancelled");
        };
    }, []);

    useEffect(() => {
        setAdminElevationHandler(handleElevation);

        return () => setAdminElevationHandler(undefined);
    }, [handleElevation]);

    useEffect(() => {
        if (!status || !isElevated(status)) return;

        let remaining = status.expires * 1000;
        let timeout: ReturnType<typeof setTimeout>;

        const arm = () => {
            const delay = Math.min(remaining, maxTimeoutDelay);

            remaining -= delay;

            timeout = setTimeout(() => {
                if (remaining > 0) {
                    arm();

                    return;
                }

                applyElevated(false);
                setExpiresAt(0);
                setLapses((count) => count + 1);
            }, delay);
        };

        arm();

        return () => clearTimeout(timeout);
    }, [applyElevated, status]);

    const value = useMemo<AdminElevationContextValue>(
        () => ({ elevated, endSession, ensureElevated, expiresAt, lapses, refresh }),
        [elevated, endSession, ensureElevated, expiresAt, lapses, refresh],
    );

    return (
        <AdminElevationContext value={value}>
            {props.children}
            {pending?.stage === "registration" ? (
                <Dialog open={true} onOpenChange={() => settle(pending, "cancelled")}>
                    <DialogContent id={"dialog-admin-elevation-registration"} showCloseButton={false}>
                        <DialogHeader>
                            <DialogTitle>{translate("Administrator Verification")}</DialogTitle>
                            <DialogDescription>
                                {translate(
                                    "A second factor must be registered before the administrator session can be verified",
                                )}
                            </DialogDescription>
                        </DialogHeader>
                        <DialogFooter>
                            <Button
                                id={"admin-elevation-registration-close"}
                                variant={"ghost"}
                                onClick={() => settle(pending, "cancelled")}
                            >
                                {translate("Close")}
                            </Button>
                            <Button
                                id={"admin-elevation-registration-link"}
                                onClick={() => {
                                    settle(pending, "cancelled");
                                    navigate(`${SettingsRoute}${SettingsTwoFactorAuthenticationSubRoute}`);
                                }}
                            >
                                {translate("Two-Factor Authentication")}
                            </Button>
                        </DialogFooter>
                    </DialogContent>
                </Dialog>
            ) : null}
            {pending?.stage === "reauthentication" ? (
                <ReauthenticationDialog
                    elevation={status}
                    info={info}
                    opening={true}
                    handleOpened={handleOpened}
                    handleClosed={(ok) => settle(pending, ok ? "ok" : "cancelled")}
                />
            ) : null}
            {pending?.stage === "second_factor" ? (
                <SecondFactorDialog
                    elevation={secondFactorElevation}
                    info={info}
                    opening={true}
                    handleOpened={handleOpened}
                    handleClosed={(ok) => settle(pending, ok ? "ok" : "cancelled")}
                />
            ) : null}
            {pending?.stage === "code" ? (
                <AdminElevationDialog opening={true} handleClosed={(result) => settle(pending, result)} />
            ) : null}
        </AdminElevationContext>
    );
}
