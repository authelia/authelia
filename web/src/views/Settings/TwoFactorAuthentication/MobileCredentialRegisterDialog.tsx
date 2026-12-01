// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useCallback, useEffect, useEffectEvent, useRef, useState } from "react";

import axios from "axios";
import { QRCodeSVG } from "qrcode.react";
import { useTranslation } from "react-i18next";

import CopyButton from "@components/CopyButton";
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
import { Label } from "@components/UI/Label";
import { Spinner } from "@components/UI/Spinner";
import { useNotifications } from "@contexts/NotificationsContext";
import { useAbortSignal } from "@hooks/Abort";
import { useSecondsUntil } from "@hooks/Countdown";
import {
    MobileCredentialRegistrationDevice,
    MobileCredentialRegistrationStart,
    MobileCredentialRegistrationStatus,
    cancelMobileCredentialRegistration,
    deleteMobileCredential,
    getMobileCredentialRegistration,
    startMobileCredentialRegistration,
} from "@services/MobileCredential";

const PollIntervalMs = 2000;

type Status = "failed" | "registered" | "registering" | "starting" | "waiting";

interface Registering {
    device: MobileCredentialRegistrationDevice;
    expires_at: number;
}

interface Registered {
    device?: MobileCredentialRegistrationDevice;
    id?: number;
}

interface Props {
    open: boolean;
    setClosed: () => void;
    handleRefresh?: () => void;
}

const MobileCredentialRegisterDialog = function (props: Props) {
    const { t: translate } = useTranslation("settings");
    const { createErrorNotification, createSuccessNotification } = useNotifications();

    const getSignal = useAbortSignal();
    const [status, setStatus] = useState<Status>("starting");
    const [registration, setRegistration] = useState<MobileCredentialRegistrationStart>();
    const [registering, setRegistering] = useState<Registering>();
    const [registered, setRegistered] = useState<Registered>();
    const [removing, setRemoving] = useState(false);
    const [poll, setPoll] = useState(0);

    const pendingRef = useRef(false);

    const expiresAt =
        status === "waiting"
            ? registration?.expires_at
            : status === "registering"
              ? registering?.expires_at
              : undefined;
    const seconds = useSecondsUntil(expiresAt);

    const resetState = useCallback(() => {
        pendingRef.current = false;
        setRegistration(undefined);
        setRegistering(undefined);
        setRegistered(undefined);
        setRemoving(false);
        setStatus("starting");
    }, []);

    const handleRegistered = useEffectEvent((res: Registered) => {
        pendingRef.current = false;
        setRegistered({ device: res.device, id: res.id });
        setStatus("registered");

        createSuccessNotification(
            translate("Successfully {{action}} the {{item}}", {
                action: translate("added"),
                item: translate("Authelia app device"),
            }),
        );

        props.handleRefresh?.();
    });

    const handleStatus = useEffectEvent((res: MobileCredentialRegistrationStatus) => {
        switch (res.state) {
            case "waiting":
                setPoll((value) => value + 1);
                break;
            case "registering":
                setRegistering({ device: res.device, expires_at: res.expires_at });
                setStatus("registering");
                setPoll((value) => value + 1);
                break;
            case "registered":
                handleRegistered(res);
                break;
            default:
                pendingRef.current = false;
                setStatus("failed");
        }
    });

    useEffect(() => {
        if (!props.open || status !== "starting") return;

        let active = true;

        startMobileCredentialRegistration(getSignal())
            .then((res) => {
                if (!active) return;

                pendingRef.current = true;
                setRegistration(res);
                setStatus("waiting");
            })
            .catch((err) => {
                if (!active || axios.isCancel(err)) return;

                console.error(err);
                createErrorNotification(
                    translate("There was a problem {{action}} the {{item}}", {
                        action: translate("adding"),
                        item: translate("Authelia app device"),
                    }),
                );
                setStatus("failed");
            });

        return () => {
            active = false;
        };
    }, [props.open, status, getSignal, createErrorNotification, translate]);

    useEffect(() => {
        if (!props.open || (status !== "waiting" && status !== "registering")) return;

        let active = true;

        const timeout = setTimeout(() => {
            getMobileCredentialRegistration(getSignal())
                .then((res) => {
                    if (active) handleStatus(res);
                })
                .catch((err) => {
                    if (!active || axios.isCancel(err)) return;

                    console.error(err);
                    pendingRef.current = false;
                    setStatus("failed");
                });
        }, PollIntervalMs);

        return () => {
            active = false;
            clearTimeout(timeout);
        };
    }, [props.open, status, poll, getSignal]);

    const handleClose = () => {
        if (pendingRef.current) {
            cancelMobileCredentialRegistration().catch(console.error);
        }

        props.setClosed();
        resetState();
    };

    const handleStartAgain = () => {
        resetState();
    };

    const handleRemove = async () => {
        if (registered?.id === undefined) return;

        const item = translate("Authelia app device");

        setRemoving(true);

        try {
            const response = await deleteMobileCredential(registered.id);

            if (response.data.status === "KO") {
                createErrorNotification(
                    translate("There was a problem {{action}} the {{item}}", { action: translate("deleting"), item }),
                );
                setRemoving(false);

                return;
            }
        } catch (err) {
            console.error(err);
            createErrorNotification(
                translate("There was a problem {{action}} the {{item}}", { action: translate("deleting"), item }),
            );
            setRemoving(false);

            return;
        }

        createSuccessNotification(
            translate("Successfully {{action}} the {{item}}", { action: translate("deleted"), item }),
        );

        handleClose();
    };

    const renderContent = () => {
        switch (status) {
            case "starting":
                return <Spinner size={32} />;
            case "waiting":
                return (
                    <div className="flex flex-col items-center gap-2">
                        <p>{translate("Scan this QR code with the Authelia app")}</p>
                        {registration ? (
                            <QRCodeSVG value={registration.qr} size={200} className="inline-block my-4 p-2 bg-white" />
                        ) : null}
                        <Label htmlFor="mobile-credential-qr" className="self-start">
                            {translate("QR code text")}
                        </Label>
                        <textarea
                            id="mobile-credential-qr"
                            className="w-full resize-none overflow-hidden rounded-md border border-input bg-transparent px-3 py-2 text-sm font-mono shadow-xs outline-none"
                            value={registration?.qr ?? ""}
                            readOnly
                            rows={registration ? Math.ceil(registration.qr.length / 40) : 1}
                        />
                        <CopyButton
                            variant={"default"}
                            tooltip={translate("Click to Copy")}
                            value={registration?.qr ?? null}
                            childrenCopied={translate("Copied")}
                            fullWidth={true}
                        >
                            {translate("Copy")}
                        </CopyButton>
                        <p id="mobile-credential-register-countdown" className="text-sm text-muted-foreground">
                            {translate("Expires in {{count}} seconds", { count: seconds })}
                        </p>
                    </div>
                );
            case "registering":
                return (
                    <div
                        id="mobile-credential-registering"
                        className="flex flex-col items-center gap-2"
                        aria-live="polite"
                    >
                        <Spinner size={32} />
                        <p className="font-semibold">{translate("A phone is registering")}</p>
                        {registering ? (
                            <p id="mobile-credential-register-device">
                                {`${registering.device.name}, ${registering.device.model}`}
                            </p>
                        ) : null}
                        <p>{translate("Confirm on the phone to finish registering it.")}</p>
                        <p id="mobile-credential-register-countdown" className="text-sm text-muted-foreground">
                            {translate("Expires in {{count}} seconds", { count: seconds })}
                        </p>
                    </div>
                );
            case "registered":
                return (
                    <div
                        id="mobile-credential-registered"
                        className="flex flex-col items-center gap-2"
                        aria-live="polite"
                    >
                        <SuccessIcon />
                        <p className="font-semibold">{translate("This device was registered")}</p>
                        {registered?.device ? (
                            <p id="mobile-credential-registered-device">
                                {`${registered.device.name}, ${registered.device.model}`}
                            </p>
                        ) : null}
                        <p className="text-sm text-muted-foreground">
                            {translate("If you do not recognize this device, remove it now.")}
                        </p>
                        {registered?.id === undefined ? null : (
                            <Button
                                id="mobile-credential-registered-remove"
                                variant={"outline"}
                                color={"destructive"}
                                disabled={removing}
                                onClick={() => handleRemove().catch(console.error)}
                            >
                                {translate("Remove")}
                            </Button>
                        )}
                    </div>
                );
            case "failed":
                return (
                    <div className="flex flex-col items-center gap-2">
                        <p id="mobile-credential-register-failed">{translate("Registration failed. Start again.")}</p>
                        <Button
                            id="mobile-credential-register-start-again"
                            variant={"outline"}
                            onClick={handleStartAgain}
                        >
                            {translate("Start again")}
                        </Button>
                    </div>
                );
        }
    };

    return (
        <Dialog
            open={props.open}
            onOpenChange={(open) => {
                if (!open && props.open) handleClose();
            }}
        >
            <DialogContent id={"dialog-register-mobile-credential"} showCloseButton={false}>
                <DialogHeader>
                    <DialogTitle>{translate("Register an Authelia app device")}</DialogTitle>
                    <DialogDescription>
                        {translate("Use the Authelia app on your phone to scan the QR code")}
                    </DialogDescription>
                </DialogHeader>
                <div className="flex min-h-[200px] flex-col items-center justify-center">{renderContent()}</div>
                <DialogFooter>
                    <Button id={"dialog-cancel"} variant={"outline"} color={"destructive"} onClick={handleClose}>
                        {status === "registered" ? translate("Close") : translate("Cancel")}
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
};

export default MobileCredentialRegisterDialog;
