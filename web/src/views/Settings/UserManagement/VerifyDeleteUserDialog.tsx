// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { type ChangeEvent, useCallback, useState } from "react";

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
import { useNotifications } from "@contexts/NotificationsContext";
import { useAdminAction } from "@hooks/AdminAction";
import { translateErrorCode } from "@services/ErrorCode";
import { deleteUser } from "@services/UserManagement";

interface Props {
    open: boolean;
    username: string;
    onCancel: () => void;
    onSuccess: () => void;
}

const VerifyDeleteUserDialog = (props: Props) => {
    const { onSuccess } = props;
    const { t: translate } = useTranslation("settings");
    const { createSuccessNotification, createWarnNotification } = useNotifications();
    const { pending, run } = useAdminAction();

    const [usernameInput, setUsernameInput] = useState<string>("");
    const [target, setTarget] = useState({ open: props.open, username: props.username });

    if (target.open !== props.open || target.username !== props.username) {
        setTarget({ open: props.open, username: props.username });
        setUsernameInput("");
    }

    const canDelete = usernameInput === props.username;

    const handleUsernameChange = useCallback((event: ChangeEvent<HTMLInputElement>) => {
        setUsernameInput(event.target.value);
    }, []);

    const handleClose = useCallback(() => {
        setUsernameInput("");
        props.onCancel();
    }, [props]);

    const handleDeleteUser = useCallback(async () => {
        if (!props.username || !canDelete) {
            return;
        }

        await run(async () => {
            const { warning } = await deleteUser(props.username);

            if (warning) {
                createWarnNotification(translateErrorCode(translate, warning, translate("User deleted successfully.")));
            } else {
                createSuccessNotification(translate("User deleted successfully."));
            }

            onSuccess();
            handleClose();
        }, translate("Error deleting user."));
    }, [
        canDelete,
        createSuccessNotification,
        createWarnNotification,
        handleClose,
        onSuccess,
        props.username,
        run,
        translate,
    ]);

    return (
        <Dialog
            open={props.open}
            onOpenChange={() => {
                if (!pending) handleClose();
            }}
        >
            <DialogContent id="verify-delete-user-dialog" className="sm:max-w-md" showCloseButton={false}>
                <DialogHeader>
                    <DialogTitle>{translate("Delete User")}</DialogTitle>
                    <DialogDescription>
                        {translate("You are about to delete user {{item}}, enter their username to continue.", {
                            item: props.username,
                        })}
                    </DialogDescription>
                </DialogHeader>
                <div className="space-y-2">
                    <Label htmlFor="verify-delete-user-input">{translate("Username")}</Label>
                    <Input
                        id="verify-delete-user-input"
                        name="username"
                        required
                        value={usernameInput}
                        onChange={handleUsernameChange}
                    />
                </div>
                <DialogFooter>
                    <Button id="verify-delete-user-cancel" variant="ghost" disabled={pending} onClick={handleClose}>
                        {translate("Cancel")}
                    </Button>
                    <Button
                        id="verify-delete-user-confirm"
                        color="destructive"
                        disabled={!canDelete || pending}
                        onClick={handleDeleteUser}
                    >
                        {translate("Delete User")}
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
};

export default VerifyDeleteUserDialog;
