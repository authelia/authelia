// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ChangeEvent, KeyboardEvent, useCallback, useEffect, useMemo, useRef, useState } from "react";

import { useTranslation } from "react-i18next";

import OneTimeCodeTextField from "@components/OneTimeCodeTextField";
import RateLimitCountdown from "@components/RateLimitCountdown";
import SuccessIcon from "@components/SuccessIcon";
import { Button } from "@components/UI/Button";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from "@components/UI/Dialog";
import { Spinner } from "@components/UI/Spinner";
import { useNotifications } from "@contexts/NotificationsContext";
import { useRateLimit } from "@hooks/RateLimit";
import { useRestoreFocus } from "@hooks/RestoreFocus";
import {
    generateAdminSessionElevation,
    getAdminElevationForbidden,
    verifyAdminSessionElevation,
} from "@services/AdminSessionElevation";
import { RateLimitedError } from "@services/RateLimit";
import { deleteUserSessionElevation } from "@services/UserSessionElevation";

export type AdminElevationDialogResult = "cancelled" | "ok" | "reauthentication" | "second_factor";

type Props = {
    opening: boolean;
    handleClosed: (_result: AdminElevationDialogResult) => void;
};

const AdminElevationDialog = function (props: Props) {
    const { handleClosed, opening } = props;
    const { t: translate } = useTranslation(["settings", "portal"]);
    const { createErrorNotification } = useNotifications();

    const [loading, setLoading] = useState(false);
    const [success, setSuccess] = useState(false);
    const [codeInput, setCodeInput] = useState("");
    const [codeDelete, setCodeDelete] = useState("");
    const [codeError, setCodeError] = useState(false);
    const { clear: clearRateLimit, limited: rateLimited, secondsRemaining, trigger: triggerRateLimit } = useRateLimit();
    const codeRef = useRef<HTMLInputElement>(null);
    const timeoutSuccessRef = useRef<null | ReturnType<typeof setTimeout>>(null);
    const attemptRef = useRef(0);
    const requestedRef = useRef(false);
    const triggerRef = useRef<HTMLElement | null>(null);
    const codeDeleteRef = useRef("");
    const successRef = useRef(false);

    useEffect(() => {
        return () => {
            if (timeoutSuccessRef.current !== null) {
                clearTimeout(timeoutSuccessRef.current);
                timeoutSuccessRef.current = null;
            }

            if (codeDeleteRef.current !== "" && !successRef.current) {
                deleteUserSessionElevation(codeDeleteRef.current).catch(console.error);
            }
        };
    }, []);

    const open = useMemo(() => opening && codeDelete !== "", [opening, codeDelete]);
    const { captureFocus, restoreFocus } = useRestoreFocus(loading || !open);

    const handleClose = useCallback(
        (result: AdminElevationDialogResult) => {
            setCodeInput("");
            setCodeDelete("");
            codeDeleteRef.current = "";
            successRef.current = false;
            setCodeError(false);
            setLoading(false);
            setSuccess(false);
            requestedRef.current = false;
            clearRateLimit();
            handleClosed(result);
        },
        [clearRateLimit, handleClosed],
    );

    const handleRevoke = useCallback(
        (result: AdminElevationDialogResult) => {
            attemptRef.current++;

            deleteUserSessionElevation(codeDelete).catch(console.error);

            handleClose(result);
        },
        [codeDelete, handleClose],
    );

    const handleCancelled = useCallback(() => {
        if (success || loading) return;

        handleRevoke("cancelled");
    }, [handleRevoke, loading, success]);

    const handleSuccess = useCallback(() => {
        successRef.current = true;
        setSuccess(true);

        timeoutSuccessRef.current = setTimeout(() => {
            timeoutSuccessRef.current = null;

            handleClose("ok");
        }, 750);
    }, [handleClose]);

    const handleFailure = useCallback(() => {
        setCodeInput("");
        setCodeError(true);
        setLoading(false);

        createErrorNotification(
            translate("The One-Time Code either doesn't match the one generated or an unknown error occurred"),
        );

        restoreFocus(codeRef);
    }, [createErrorNotification, restoreFocus, translate]);

    const handleRateLimited = useCallback(
        (retryAfter: number) => {
            setCodeInput("");
            setLoading(false);
            triggerRateLimit(retryAfter);

            createErrorNotification(translate("You have made too many requests", { ns: "portal" }));
        },
        [createErrorNotification, translate, triggerRateLimit],
    );

    const handleSubmit = useCallback(async () => {
        captureFocus();
        setLoading(true);
        const attempt = ++attemptRef.current;
        const result = await verifyAdminSessionElevation(codeInput).catch((err: unknown) => err);

        if (attempt !== attemptRef.current) return;

        if (result instanceof RateLimitedError) {
            handleRateLimited(result.retryAfter);
        } else if (result === "ok") {
            handleSuccess();
        } else if (result === "reauthentication" || result === "second_factor") {
            handleRevoke(result);
        } else {
            if (result instanceof Error) console.error(result);

            handleFailure();
        }
    }, [captureFocus, codeInput, handleFailure, handleRateLimited, handleRevoke, handleSuccess]);

    const handleSubmitKeyDown = useCallback(
        async (event: KeyboardEvent<HTMLDivElement>) => {
            if (event.key !== "Enter") return;

            if (codeInput.length === 0) {
                setCodeError(true);
            } else {
                await handleSubmit();
            }
        },
        [codeInput.length, handleSubmit],
    );

    useEffect(() => {
        if (!opening || requestedRef.current) return;

        requestedRef.current = true;
        triggerRef.current = document.activeElement as HTMLElement | null;

        generateAdminSessionElevation()
            .then((attempt) => {
                if (!attempt) throw new Error("Failed to load the data.");

                codeDeleteRef.current = attempt.delete_id;
                setCodeDelete(attempt.delete_id);
            })
            .catch((error: unknown) => {
                const forbidden = getAdminElevationForbidden(error);

                if (forbidden?.reauthentication) {
                    handleClose("reauthentication");
                } else if (forbidden?.second_factor) {
                    handleClose("second_factor");
                } else {
                    if (error instanceof RateLimitedError) {
                        createErrorNotification(
                            translate("You have made too many requests, try again in {{count}} seconds", {
                                count: error.retryAfter,
                                ns: "portal",
                            }),
                        );
                    } else {
                        console.error(error);
                        createErrorNotification(
                            translate("Failed to generate the One-Time Code. Please try again later."),
                        );
                    }

                    handleClose("cancelled");
                }
            });
    }, [opening, translate, handleClose, createErrorNotification]);

    const handleChange = (e: ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
        setCodeInput(e.target.value.replaceAll(/\s/g, ""));
        setCodeError(false);
    };

    return (
        <Dialog open={open} onOpenChange={handleCancelled}>
            <DialogContent id={"dialog-admin-elevation"} showCloseButton={false} finalFocus={triggerRef}>
                <DialogHeader>
                    <DialogTitle>{translate("Administrator Verification")}</DialogTitle>
                </DialogHeader>
                {success ? (
                    <div className="flex flex-col m-auto mb-4 p-20 w-fit">
                        <SuccessIcon />
                    </div>
                ) : (
                    <div className="space-y-4">
                        <DialogDescription>
                            {translate(
                                "A One-Time Code has been sent to your email to verify the administrator session",
                            )}
                        </DialogDescription>
                        <DialogDescription>
                            {translate("Closing this dialog or selecting cancel will invalidate the One-Time Code")}
                        </DialogDescription>
                        <div className="flex flex-col m-auto my-10 w-fit">
                            <OneTimeCodeTextField
                                id={"admin-elevation-one-time-code"}
                                label={translate("One-Time Code")}
                                value={codeInput}
                                onChange={handleChange}
                                error={codeError}
                                disabled={loading || rateLimited}
                                inputRef={codeRef}
                                onKeyDown={handleSubmitKeyDown}
                            />
                        </div>
                        <RateLimitCountdown secondsRemaining={secondsRemaining} />
                    </div>
                )}
                {success ? null : (
                    <DialogFooter>
                        <Button
                            id={"admin-elevation-cancel"}
                            variant={"ghost"}
                            color={"destructive"}
                            disabled={loading}
                            onClick={handleCancelled}
                        >
                            {translate("Cancel")}
                        </Button>
                        <Button
                            id={"admin-elevation-verify"}
                            variant={"ghost"}
                            color={"primary"}
                            disabled={loading || rateLimited || codeInput === ""}
                            onClick={handleSubmit}
                        >
                            {loading ? <Spinner size={20} /> : null}
                            {translate("Verify")}
                        </Button>
                    </DialogFooter>
                )}
            </DialogContent>
        </Dialog>
    );
};

export default AdminElevationDialog;
