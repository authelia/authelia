// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ChangeEvent, KeyboardEvent, useCallback, useEffect, useRef, useState } from "react";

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
import { RateLimitedError } from "@services/RateLimit";
import {
    UserSessionElevation,
    deleteUserSessionElevation,
    generateUserSessionElevation,
    verifyUserSessionElevation,
} from "@services/UserSessionElevation";

type Props = {
    elevation?: UserSessionElevation;
    opening: boolean;
    handleClosed: (_ok: boolean) => void;
    handleOpened: () => void;
};

const IdentityVerificationDialog = function (props: Props) {
    const { elevation, handleClosed, handleOpened, opening } = props;
    const { t: translate } = useTranslation("settings");
    const { createErrorNotification } = useNotifications();

    const [closing, setClosing] = useState(false);
    const [loading, setLoading] = useState(false);
    const [success, setSuccess] = useState(false);

    const [codeInput, setCodeInput] = useState("");
    const [codeDelete, setCodeDelete] = useState<string>();
    const [codeError, setCodeError] = useState(false);
    const [ready, setReady] = useState(false);
    const { clear: clearRateLimit, limited: rateLimited, secondsRemaining, trigger: triggerRateLimit } = useRateLimit();
    const codeRef = useRef<HTMLInputElement>(null);
    const timeoutSuccessRef = useRef<null | ReturnType<typeof setTimeout>>(null);
    const attemptRef = useRef(0);

    useEffect(() => {
        return () => {
            if (timeoutSuccessRef.current !== null) {
                clearTimeout(timeoutSuccessRef.current);
                timeoutSuccessRef.current = null;
            }
        };
    }, []);

    // The parent stops asking for the dialog to open once it has, so whether it still is doesn't decide if it's shown.
    const open = ready && !closing && !!elevation;
    const { captureFocus, restoreFocus } = useRestoreFocus(loading || !open);

    const wasRateLimitedRef = useRef(rateLimited);

    useEffect(() => {
        if (wasRateLimitedRef.current && !rateLimited && open) codeRef.current?.focus();

        wasRateLimitedRef.current = rateLimited;
    }, [open, rateLimited]);

    const handleClose = useCallback(
        (ok: boolean) => {
            setCodeInput("");
            setCodeDelete(undefined);
            setCodeError(false);
            setLoading(false);
            setSuccess(false);
            setClosing(false);
            setReady(false);
            clearRateLimit();
            handleClosed(ok);
        },
        [clearRateLimit, handleClosed],
    );

    const handleDelete = useCallback(async () => {
        if (!codeDelete) {
            throw new Error("The delete code was empty.");
        }

        await deleteUserSessionElevation(codeDelete);
    }, [codeDelete]);

    const handleCancelled = useCallback(() => {
        attemptRef.current++;
        setClosing(true);

        handleDelete().catch(console.error);

        handleClose(false);
    }, [handleClose, handleDelete]);

    const handleSuccess = useCallback(() => {
        setSuccess(true);

        timeoutSuccessRef.current = setTimeout(() => {
            timeoutSuccessRef.current = null;

            handleClose(true);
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
        if (codeInput === "" || rateLimited) return;

        captureFocus();
        setLoading(true);
        const attempt = ++attemptRef.current;
        const result = await verifyUserSessionElevation(codeInput).catch((err: unknown) => err);

        if (attempt !== attemptRef.current) return;

        if (result instanceof RateLimitedError) {
            handleRateLimited(result.retryAfter);
        } else if (result === true) {
            handleSuccess();
        } else {
            if (result instanceof Error) console.error(result);

            handleFailure();
        }
    }, [captureFocus, codeInput, handleFailure, handleRateLimited, handleSuccess, rateLimited]);

    const handleSubmitKeyDown = useCallback(
        async (event: KeyboardEvent<HTMLDivElement>) => {
            if (event.key === "Enter") {
                if (codeInput.length === 0) {
                    setCodeError(true);
                } else {
                    await handleSubmit();
                }
            }
        },
        [codeInput.length, handleSubmit],
    );

    useEffect(() => {
        if (closing || !opening || !elevation) {
            return;
        }

        if (ready) return;

        generateUserSessionElevation()
            .then((attempt) => {
                if (!attempt) throw new Error("Failed to load the data.");

                setCodeDelete(attempt.delete_id);
                handleOpened();
                setReady(true);
            })
            .catch((error) => {
                if (error instanceof RateLimitedError) {
                    createErrorNotification(
                        translate("You have made too many requests, try again in {{count}} seconds", {
                            count: error.retryAfter,
                            ns: "portal",
                        }),
                    );
                } else {
                    console.error(error);
                    createErrorNotification(translate("Failed to generate the One-Time Code. Please try again later."));
                }

                handleClose(false);
            });
    }, [closing, opening, elevation, ready, translate, handleClose, handleOpened, createErrorNotification]);

    const handleChange = (e: ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
        setCodeInput(e.target.value.replaceAll(/\s/g, ""));
        setCodeError(false);
    };

    return (
        <Dialog
            open={open}
            onOpenChange={(isOpen) => {
                if (!isOpen) handleCancelled();
            }}
        >
            <DialogContent id={"dialog-verify-one-time-code"} showCloseButton={false}>
                <DialogHeader>
                    <DialogTitle>{translate("Identity Verification")}</DialogTitle>
                </DialogHeader>
                {success ? (
                    <div className="flex flex-col m-auto mb-4 p-20 w-fit">
                        <SuccessIcon />
                    </div>
                ) : (
                    <div className="space-y-4">
                        <DialogDescription>
                            {translate(
                                "In order to perform this action policy enforcement requires additional identity verification and a One-Time Code has been sent to your email",
                            )}
                        </DialogDescription>
                        <DialogDescription>
                            {translate("Closing this dialog or selecting cancel will invalidate the One-Time Code")}
                        </DialogDescription>
                        <div className="flex flex-col m-auto my-10 w-fit">
                            <OneTimeCodeTextField
                                id={"one-time-code"}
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
                            id={"dialog-cancel"}
                            variant={"ghost"}
                            color={"destructive"}
                            disabled={loading}
                            onClick={handleCancelled}
                        >
                            {translate("Cancel")}
                        </Button>
                        <Button
                            id={"dialog-verify"}
                            variant={"ghost"}
                            color={"primary"}
                            disabled={loading || rateLimited}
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

export default IdentityVerificationDialog;
