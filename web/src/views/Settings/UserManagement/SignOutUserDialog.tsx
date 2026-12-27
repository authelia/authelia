// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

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
import { useNotifications } from "@contexts/NotificationsContext";
import { useAdminAction } from "@hooks/AdminAction";
import { translateErrorCode } from "@services/ErrorCode";
import { postSignOutUser } from "@services/UserManagement";

interface Props {
    open: boolean;
    username: string;
    onClose: () => void;
}

const SignOutUserDialog = (props: Props) => {
    const { t: translate } = useTranslation("settings");
    const { createSuccessNotification, createWarnNotification } = useNotifications();
    const { pending, run } = useAdminAction();

    const handleSignOut = (everywhere: boolean) =>
        run(async () => {
            const { warning } = await postSignOutUser(props.username, everywhere);

            if (warning) {
                createWarnNotification(translateErrorCode(translate, warning, translate("Error signing out user")));
            } else {
                createSuccessNotification(translate("User signed out successfully"));
            }

            props.onClose();
        }, translate("Error signing out user"));

    return (
        <Dialog
            open={props.open}
            onOpenChange={(open) => {
                if (!open && !pending) props.onClose();
            }}
        >
            <DialogContent id="sign-out-user-dialog" className="sm:max-w-md" showCloseButton={false}>
                <DialogHeader>
                    <DialogTitle>{translate("Sign Out {{username}}", { username: props.username })}</DialogTitle>
                    <DialogDescription>
                        {translate(
                            "This signs the user out on every device and browser. Signing them out everywhere also revokes the access of applications which can stay signed in while they are away. They can sign in again unless you also change their password or disable their account.",
                        )}
                    </DialogDescription>
                </DialogHeader>
                <DialogFooter className="sm:flex-wrap">
                    <Button id="sign-out-user-cancel" variant="ghost" disabled={pending} onClick={props.onClose}>
                        {translate("Cancel")}
                    </Button>
                    <Button
                        id="sign-out-user-submit"
                        variant="outline"
                        disabled={pending}
                        onClick={() => handleSignOut(false)}
                    >
                        {translate("Sign Out")}
                    </Button>
                    <Button
                        id="sign-out-user-submit-everywhere"
                        color="destructive"
                        disabled={pending}
                        onClick={() => handleSignOut(true)}
                    >
                        {translate("Sign Out Everywhere")}
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
};

export default SignOutUserDialog;
