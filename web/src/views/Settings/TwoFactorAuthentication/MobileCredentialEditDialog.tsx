// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useState } from "react";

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
import { Input } from "@components/UI/Input";
import { Label } from "@components/UI/Label";
import { RadioGroup, RadioGroupItem } from "@components/UI/RadioGroup";
import { useNotifications } from "@contexts/NotificationsContext";
import {
    MobileCredential,
    MobileCredentialNonceMode,
    updateMobileCredential,
    updateMobileCredentialNonceMode,
} from "@services/MobileCredential";

const MaxNameLength = 64;

const NonceModeLabels: Record<MobileCredentialNonceMode, string> = {
    none: "Approve in the app without matching",
    number: "A number to enter in the app",
    pictures: "Pictures to pick in the app",
};

const NonceModeOrder: MobileCredentialNonceMode[] = ["number", "pictures", "none"];

function truncate(value: string) {
    return Array.from(value).slice(0, MaxNameLength).join("");
}

interface Props {
    open: boolean;
    device?: MobileCredential;
    nonceModes?: string[];
    handleClose: () => void;
}

const MobileCredentialEditDialog = function (props: Props) {
    const { t: translate } = useTranslation("settings");
    const { createErrorNotification, createSuccessNotification } = useNotifications();

    const [name, setName] = useState("");
    const [errorName, setErrorName] = useState(false);
    const [mode, setMode] = useState<MobileCredentialNonceMode>();

    const offeredModes = NonceModeOrder.filter((value) => props.nonceModes?.includes(value));
    const showModes = offeredModes.length > 1;
    const currentMode = props.device?.nonce_mode ?? "number";
    const selectedMode = mode ?? currentMode;
    const changedMode = showModes && selectedMode !== currentMode;

    const handleReset = () => {
        setErrorName(false);
        setName("");
        setMode(undefined);
    };

    const handleCancel = () => {
        props.handleClose();
        handleReset();
    };

    const handleRequest = async (request: (_id: number) => ReturnType<typeof updateMobileCredential>) => {
        if (!props.device) return;

        const item = translate("Authelia app device");

        try {
            const response = await request(props.device.id);

            if (response.data.status === "KO") {
                if (response.data.elevation) {
                    createErrorNotification(
                        translate("You must be elevated to {{action}} a {{item}}", {
                            action: translate("update"),
                            item,
                        }),
                    );
                } else if (response.data.authentication) {
                    createErrorNotification(
                        translate("You must have a higher authentication level to {{action}} a {{item}}", {
                            action: translate("update"),
                            item,
                        }),
                    );
                } else {
                    createErrorNotification(
                        translate("There was a problem {{action}} the {{item}}", {
                            action: translate("updating"),
                            item,
                        }),
                    );
                }

                return;
            }

            createSuccessNotification(
                translate("Successfully {{action}} the {{item}}", { action: translate("updated"), item }),
            );
        } catch (err) {
            console.error(err);
            createErrorNotification(
                translate("There was a problem {{action}} the {{item}}", { action: translate("updating"), item }),
            );
        }
    };

    const handleUpdate = async () => {
        const value = truncate(name.trim());

        if (value.length === 0 && !changedMode) {
            setErrorName(true);

            return;
        }

        if (value.length !== 0) {
            await handleRequest((id) => updateMobileCredential(id, value));
        }

        if (changedMode) {
            await handleRequest((id) => updateMobileCredentialNonceMode(id, selectedMode));
        }

        props.handleClose();
        handleReset();
    };

    return (
        <Dialog
            open={props.open}
            onOpenChange={(open) => {
                if (!open) handleCancel();
            }}
        >
            <DialogContent showCloseButton={false}>
                <DialogHeader>
                    <DialogTitle>{translate(showModes ? "Edit device" : "Rename device")}</DialogTitle>
                    <DialogDescription>
                        {translate(
                            showModes
                                ? "Enter a new name for this device or choose how you sign in with it"
                                : "Enter a new name for this device",
                        )}
                    </DialogDescription>
                </DialogHeader>
                <div className="grid gap-2">
                    <Label htmlFor="mobile-credential-name">{translate("Name")}</Label>
                    <Input
                        id="mobile-credential-name"
                        required
                        value={name}
                        error={errorName}
                        placeholder={props.device?.name}
                        onChange={(v) => {
                            setName(truncate(v.target.value));
                            setErrorName(false);
                        }}
                        autoCapitalize="none"
                        onKeyDown={(ev) => {
                            if (ev.key === "Enter") {
                                ev.preventDefault();
                                handleUpdate().catch(console.error);
                            }
                        }}
                    />
                </div>
                {showModes ? (
                    <div className="grid gap-2">
                        <Label id="mobile-credential-nonce-mode-label">{translate("Sign in with")}</Label>
                        <RadioGroup
                            id="mobile-credential-nonce-mode"
                            aria-labelledby="mobile-credential-nonce-mode-label"
                            value={selectedMode}
                            onValueChange={(value) => setMode(value as MobileCredentialNonceMode)}
                        >
                            {offeredModes.map((value) => (
                                <div key={value} className="flex items-center gap-2">
                                    <RadioGroupItem id={`mobile-credential-nonce-mode-${value}`} value={value} />
                                    <Label htmlFor={`mobile-credential-nonce-mode-${value}`}>
                                        {translate(NonceModeLabels[value])}
                                    </Label>
                                </div>
                            ))}
                        </RadioGroup>
                    </div>
                ) : null}
                <DialogFooter>
                    <Button id={"dialog-cancel"} variant={"ghost"} color={"primary"} onClick={handleCancel}>
                        {translate("Cancel")}
                    </Button>
                    <Button
                        id={"dialog-update"}
                        variant={"ghost"}
                        color={"primary"}
                        disabled={name.trim().length === 0 && !changedMode}
                        onClick={() => handleUpdate().catch(console.error)}
                    >
                        {translate("Update")}
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
};

export default MobileCredentialEditDialog;
