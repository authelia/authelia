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
import { Spinner } from "@components/UI/Spinner";
import { useNotifications } from "@contexts/NotificationsContext";
import { useSignOut } from "@hooks/SignOut";
import { translateErrorCode } from "@services/ErrorCode";
import { postUserSessionsLogout } from "@services/UserSessions";

interface Props {
    open: boolean;
    setClosed: () => void;
}

const SignOutSessionsDialog = function (props: Props) {
    const { t: translate } = useTranslation(["settings", "portal"]);
    const { createErrorNotification, createSuccessNotification, createWarnNotification } = useNotifications();
    const signOut = useSignOut();
    const [submitting, setSubmitting] = useState<"everywhere" | "others" | null>(null);

    const handleClose = () => {
        setSubmitting(null);
        props.setClosed();
    };

    const handleSignOut = async (everywhere: boolean) => {
        setSubmitting(everywhere ? "everywhere" : "others");

        try {
            const { warning } = await postUserSessionsLogout(everywhere);

            if (warning) {
                createWarnNotification(
                    translateErrorCode(
                        translate,
                        warning,
                        translate("There was an issue signing out your other sessions"),
                    ),
                );
            } else if (everywhere) {
                signOut(false);

                return;
            } else {
                createSuccessNotification(translate("Your other sessions have been signed out"));
            }

            handleClose();
        } catch (err) {
            console.error(err);
            createErrorNotification(translate("There was an issue signing out your other sessions"));
            setSubmitting(null);
        }
    };

    return (
        <Dialog
            open={props.open}
            onOpenChange={(open) => {
                if (!open && !submitting) handleClose();
            }}
        >
            <DialogContent showCloseButton={false}>
                <DialogHeader>
                    <DialogTitle>{translate("Sign Out Other Sessions")}</DialogTitle>
                    <DialogDescription className="my-4">
                        {translate(
                            "This signs you out on every other device and browser. Signing out everywhere also signs you out here, and revokes the access of applications which can stay signed in while you are away.",
                        )}
                    </DialogDescription>
                </DialogHeader>
                <DialogFooter className="sm:flex-wrap">
                    <Button
                        id={"sign-out-sessions-dialog-cancel"}
                        variant={"ghost"}
                        color={"primary"}
                        disabled={submitting !== null}
                        onClick={handleClose}
                    >
                        {translate("Cancel")}
                    </Button>
                    <Button
                        id={"sign-out-sessions-dialog-submit"}
                        variant={"ghost"}
                        color={"primary"}
                        disabled={submitting !== null}
                        onClick={() => handleSignOut(false)}
                    >
                        {submitting === "others" ? <Spinner size={20} /> : null}
                        {translate("Sign Out Other Sessions")}
                    </Button>
                    <Button
                        id={"sign-out-sessions-dialog-submit-everywhere"}
                        variant={"ghost"}
                        color={"destructive"}
                        disabled={submitting !== null}
                        onClick={() => handleSignOut(true)}
                    >
                        {submitting === "everywhere" ? <Spinner size={20} /> : null}
                        {translate("Sign Out Everywhere")}
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
};

export default SignOutSessionsDialog;
