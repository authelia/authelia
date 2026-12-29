// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { type ChangeEvent, type SubmitEvent, useCallback, useState } from "react";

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
import { FieldError } from "@components/UI/Field";
import { Input } from "@components/UI/Input";
import { Label } from "@components/UI/Label";
import { useNotifications } from "@contexts/NotificationsContext";
import { useAdminAction } from "@hooks/AdminAction";
import { translateErrorCode } from "@services/ErrorCode";
import { postChangePasswordForUser, postChangePasswordForUserLogoutEverywhere } from "@services/UserManagement";
import { PasswordMaxLength, isPasswordTooLong } from "@utils/PasswordLength";

interface Props {
    open: boolean;
    username: string;
    onCancel: () => void;
    onSuccess: () => void;
}

const SetPasswordDialog = (props: Props) => {
    const { onSuccess } = props;
    const { t: translate } = useTranslation("settings");
    const { createSuccessNotification, createWarnNotification } = useNotifications();
    const { pending: submitting, run } = useAdminAction();

    const [password, setPassword] = useState<string>("");
    const [confirmPassword, setConfirmPassword] = useState<string>("");

    const passwordTooLong = isPasswordTooLong(password);
    const confirmPasswordTooLong = isPasswordTooLong(confirmPassword);
    const passwordsMatch = password !== "" && password === confirmPassword;
    const showMismatch = confirmPassword !== "" && !passwordsMatch;

    const handlePasswordChange = useCallback((event: ChangeEvent<HTMLInputElement>) => {
        setPassword(event.target.value);
    }, []);

    const handleConfirmPasswordChange = useCallback((event: ChangeEvent<HTMLInputElement>) => {
        setConfirmPassword(event.target.value);
    }, []);

    const handleClose = useCallback(() => {
        setPassword("");
        setConfirmPassword("");
        props.onCancel();
    }, [props]);

    const setUserPassword = useCallback(
        async (logoutEverywhere: boolean) => {
            if (!props.username || !passwordsMatch || passwordTooLong || confirmPasswordTooLong) {
                return;
            }

            await run(async () => {
                const { warning } = logoutEverywhere
                    ? await postChangePasswordForUserLogoutEverywhere(props.username, password)
                    : await postChangePasswordForUser(props.username, password);

                if (warning) {
                    createWarnNotification(
                        translateErrorCode(translate, warning, translate("Password updated successfully.")),
                    );
                } else {
                    createSuccessNotification(translate("Password updated successfully."));
                }

                onSuccess();
                handleClose();
            }, translate("Error updating password."));
        },
        [
            confirmPasswordTooLong,
            createSuccessNotification,
            createWarnNotification,
            handleClose,
            onSuccess,
            password,
            passwordsMatch,
            passwordTooLong,
            props.username,
            run,
            translate,
        ],
    );

    const handleSetPassword = useCallback(
        async (event: SubmitEvent<HTMLFormElement>) => {
            event.preventDefault();

            await setUserPassword(false);
        },
        [setUserPassword],
    );

    return (
        <Dialog
            open={props.open}
            onOpenChange={() => {
                if (!submitting) handleClose();
            }}
        >
            <DialogContent id="set-password-dialog" className="sm:max-w-md" showCloseButton={false}>
                <DialogHeader>
                    <DialogTitle>{translate("Set User Password")}</DialogTitle>
                    <DialogDescription>
                        {translate("Set a new password for user {{item}}.", { item: props.username })}
                    </DialogDescription>
                </DialogHeader>
                <form className="grid gap-4" onSubmit={handleSetPassword}>
                    <div className="space-y-2">
                        <Label htmlFor="set-password-password">{translate("New Password")}</Label>
                        <Input
                            id="set-password-password"
                            name="password"
                            type="password"
                            autoComplete="new-password"
                            required
                            value={password}
                            error={passwordTooLong}
                            disabled={submitting}
                            onChange={handlePasswordChange}
                        />
                        {passwordTooLong ? (
                            <FieldError>
                                {translate("The password must not be longer than {{max}} bytes", {
                                    max: PasswordMaxLength,
                                })}
                            </FieldError>
                        ) : null}
                    </div>
                    <div className="space-y-2">
                        <Label htmlFor="set-password-confirm">{translate("Confirm Password")}</Label>
                        <Input
                            id="set-password-confirm"
                            name="confirmPassword"
                            type="password"
                            autoComplete="new-password"
                            required
                            error={showMismatch || confirmPasswordTooLong}
                            value={confirmPassword}
                            disabled={submitting}
                            onChange={handleConfirmPasswordChange}
                        />
                        {confirmPasswordTooLong ? (
                            <FieldError>
                                {translate("The password must not be longer than {{max}} bytes", {
                                    max: PasswordMaxLength,
                                })}
                            </FieldError>
                        ) : showMismatch ? (
                            <FieldError>{translate("Passwords do not match")}</FieldError>
                        ) : null}
                    </div>
                    <DialogFooter className="sm:flex-wrap">
                        <Button
                            id="set-password-cancel"
                            type="button"
                            variant="ghost"
                            disabled={submitting}
                            onClick={handleClose}
                        >
                            {translate("Cancel")}
                        </Button>
                        <Button
                            id="set-password-submit"
                            type="submit"
                            color="primary"
                            disabled={!passwordsMatch || passwordTooLong || confirmPasswordTooLong || submitting}
                        >
                            {translate("Set Password")}
                        </Button>
                        <Button
                            id="set-password-submit-logout"
                            type="button"
                            color="destructive"
                            className="w-full"
                            disabled={!passwordsMatch || passwordTooLong || confirmPasswordTooLong || submitting}
                            onClick={() => setUserPassword(true)}
                        >
                            {translate("Set Password and Sign Out Everywhere")}
                        </Button>
                    </DialogFooter>
                </form>
            </DialogContent>
        </Dialog>
    );
};

export default SetPasswordDialog;
