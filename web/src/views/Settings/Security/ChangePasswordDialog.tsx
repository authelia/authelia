// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { KeyboardEvent, useCallback, useEffect, useRef, useState } from "react";

import axios from "axios";
import { cn } from "cn";
import { useTranslation } from "react-i18next";

import PasswordMeter from "@components/PasswordMeter";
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
import { PasswordVisibilityToggle } from "@components/UI/PasswordVisibilityToggle";
import { Spinner } from "@components/UI/Spinner";
import { useNotifications } from "@contexts/NotificationsContext";
import useCheckCapsLock from "@hooks/CapsLock";
import { usePasswordVisibility } from "@hooks/PasswordVisibility";
import { useSignOut } from "@hooks/SignOut";
import { PasswordPolicyConfiguration, PasswordPolicyMode } from "@models/PasswordPolicy";
import { postPasswordChange, postPasswordChangeLogoutEverywhere } from "@services/ChangePassword";
import { translateErrorCode } from "@services/ErrorCode";
import { getPasswordPolicyConfiguration } from "@services/PasswordPolicyConfiguration";
import { PasswordMaxLength, isPasswordTooLong } from "@utils/PasswordLength";

interface Props {
    username: string;
    disabled?: boolean;
    open: boolean;
    setClosed: () => void;
}

const ChangePasswordDialog = (props: Props) => {
    const { t: translate } = useTranslation(["settings", "portal"]);

    const { createErrorNotification, createSuccessNotification, createWarnNotification } = useNotifications();
    const signOut = useSignOut();
    const { showPassword: showOldPassword, toggleProps: oldPasswordToggleProps } = usePasswordVisibility();
    const { showPassword: showNewPassword, toggleProps: newPasswordToggleProps } = usePasswordVisibility();

    const [loading, setLoading] = useState(true);
    const [submitting, setSubmitting] = useState(false);
    const [signingOut, setSigningOut] = useState(false);
    const [oldPassword, setOldPassword] = useState("");
    const [oldPasswordError, setOldPasswordError] = useState(false);
    const [newPassword, setNewPassword] = useState("");
    const [newPasswordError, setNewPasswordError] = useState(false);
    const [repeatNewPassword, setRepeatNewPassword] = useState("");
    const [repeatNewPasswordError, setRepeatNewPasswordError] = useState(false);
    const [isCapsLockOnOldPW, setIsCapsLockOnOldPW] = useState(false);
    const [isCapsLockOnNewPW, setIsCapsLockOnNewPW] = useState(false);
    const [isCapsLockOnRepeatNewPW, setIsCapsLockOnRepeatNewPW] = useState(false);

    const oldPasswordRef = useRef<HTMLInputElement | null>(null);
    const newPasswordRef = useRef<HTMLInputElement | null>(null);
    const repeatNewPasswordRef = useRef<HTMLInputElement | null>(null);

    const [pPolicy, setPPolicy] = useState<PasswordPolicyConfiguration>({
        max_length: 0,
        min_length: 8,
        min_score: 0,
        mode: PasswordPolicyMode.Disabled,
        require_lowercase: false,
        require_number: false,
        require_special: false,
        require_uppercase: false,
    });

    const resetPasswordErrors = useCallback(() => {
        setOldPasswordError(false);
        setNewPasswordError(false);
        setRepeatNewPasswordError(false);
    }, []);

    const resetCapsLockErrors = useCallback(() => {
        setIsCapsLockOnOldPW(false);
        setIsCapsLockOnNewPW(false);
        setIsCapsLockOnRepeatNewPW(false);
    }, []);

    const resetStates = useCallback(() => {
        setOldPassword("");
        setNewPassword("");
        setRepeatNewPassword("");

        resetPasswordErrors();
        resetCapsLockErrors();

        setLoading(false);
        setSubmitting(false);
        setSigningOut(false);
    }, [resetPasswordErrors, resetCapsLockErrors]);

    const handleClose = useCallback(() => {
        props.setClosed();
        resetStates();
    }, [props, resetStates]);

    useEffect(() => {
        (async () => {
            try {
                const policy = await getPasswordPolicyConfiguration();
                setPPolicy(policy);
                setLoading(false);
            } catch {
                createErrorNotification(
                    translate("There was an issue completing the process the verification token might have expired", {
                        ns: "portal",
                    }),
                );
            }
        })();
    }, [createErrorNotification, translate]);

    const handlePasswordChange = useCallback(
        async (logoutEverywhere: boolean) => {
            setLoading(true);
            if (oldPassword.trim() === "" || newPassword.trim() === "" || repeatNewPassword.trim() === "") {
                if (oldPassword.trim() === "") {
                    setOldPasswordError(true);
                }
                if (newPassword.trim() === "") {
                    setNewPasswordError(true);
                }
                if (repeatNewPassword.trim() === "") {
                    setRepeatNewPasswordError(true);
                }
                setLoading(false);
                return;
            }
            if (isPasswordTooLong(oldPassword)) {
                setOldPasswordError(true);
                createErrorNotification(
                    translate("The password must not be longer than {{max}} bytes", { max: PasswordMaxLength }),
                );
                setLoading(false);
                return;
            }
            if (isPasswordTooLong(newPassword)) {
                setNewPasswordError(true);
                createErrorNotification(
                    translate("The password must not be longer than {{max}} bytes", { max: PasswordMaxLength }),
                );
                setLoading(false);
                return;
            }
            if (newPassword !== repeatNewPassword) {
                setNewPasswordError(true);
                setRepeatNewPasswordError(true);
                createErrorNotification(translate("Passwords do not match"));
                setLoading(false);
                return;
            }

            setSubmitting(true);
            setSigningOut(logoutEverywhere);

            try {
                if (logoutEverywhere) {
                    const { warning } = await postPasswordChangeLogoutEverywhere(
                        props.username,
                        oldPassword,
                        newPassword,
                    );

                    if (warning) {
                        createWarnNotification(
                            translateErrorCode(translate, warning, translate("Password changed successfully")),
                        );
                        handleClose();
                    } else {
                        signOut(false);
                    }

                    return;
                }

                const { warning } = await postPasswordChange(props.username, oldPassword, newPassword);

                if (warning) {
                    createWarnNotification(
                        translateErrorCode(translate, warning, translate("Password changed successfully")),
                    );
                } else {
                    createSuccessNotification(
                        translate("Password changed successfully and your other sessions have been signed out"),
                    );
                }

                handleClose();
            } catch (err) {
                resetPasswordErrors();
                setLoading(false);
                setSubmitting(false);
                setSigningOut(false);
                if (axios.isAxiosError(err) && err.response) {
                    switch (err.response.status) {
                        case 400: // Bad Request - Weak Password
                            setNewPasswordError(true);
                            setRepeatNewPasswordError(true);
                            createErrorNotification(
                                translate("Your supplied password does not meet the password policy requirements"),
                            );
                            break;

                        case 401: // Unauthorized - Incorrect Password
                            setOldPasswordError(true);
                            createErrorNotification(translate("Incorrect password"));
                            break;

                        case 500: // Internal Server Error
                        default:
                            createErrorNotification(translate("There was an issue changing the password"));
                            break;
                    }
                } else {
                    // Handle non-axios errors
                    createErrorNotification(translate("There was an issue changing the password"));
                }
                return;
            }
        },
        [
            createErrorNotification,
            createSuccessNotification,
            createWarnNotification,
            resetPasswordErrors,
            handleClose,
            newPassword,
            oldPassword,
            repeatNewPassword,
            props.username,
            signOut,
            translate,
        ],
    );

    const handleOldPWKeyDown = useCallback(
        (event: KeyboardEvent<HTMLDivElement>) => {
            if (event.key !== "Enter") return;
            if (!oldPassword.length) {
                setOldPasswordError(true);
            } else if (newPasswordRef.current) {
                newPasswordRef.current.focus();
            }
        },
        [oldPassword.length],
    );

    const handleNewPWKeyDown = useCallback(
        (event: KeyboardEvent<HTMLDivElement>) => {
            if (event.key !== "Enter") return;
            if (!newPassword.length) {
                setNewPasswordError(true);
            } else if (repeatNewPasswordRef.current) {
                repeatNewPasswordRef.current.focus();
            }
        },
        [newPassword.length],
    );

    const handleRepeatNewPWKeyDown = useCallback(
        (event: KeyboardEvent<HTMLDivElement>) => {
            if (event.key !== "Enter") return;
            if (!repeatNewPassword.length) {
                setRepeatNewPasswordError(true);
            } else {
                handlePasswordChange(false).catch(console.error);
            }
        },
        [handlePasswordChange, repeatNewPassword.length],
    );

    const disabled = props.disabled || false;

    return (
        <Dialog
            open={props.open}
            onOpenChange={(open) => {
                if (!open && !submitting) handleClose();
            }}
        >
            <DialogContent className="sm:max-w-xs" showCloseButton={false}>
                <DialogHeader>
                    <DialogTitle>{translate("Change Password")}</DialogTitle>
                    <DialogDescription>
                        {translate(
                            "This also signs you out on every other device and browser. Signing out everywhere also signs you out here, and revokes the access of applications which can stay signed in while you are away.",
                        )}
                    </DialogDescription>
                </DialogHeader>
                <fieldset id={"change-password-form"} disabled={loading} className="space-y-1 text-center">
                    <div className="w-full pt-6">
                        <Label htmlFor="old-password" className="sr-only">
                            {translate("Old Password")}
                        </Label>
                        <div className="relative">
                            <Input
                                ref={oldPasswordRef}
                                id="old-password"
                                placeholder={translate("Old Password") + " *"}
                                required
                                value={oldPassword}
                                error={oldPasswordError}
                                disabled={disabled}
                                className="w-full pr-10"
                                onChange={(v) => setOldPassword(v.target.value)}
                                onFocus={() => setOldPasswordError(false)}
                                type={showOldPassword ? "text" : "password"}
                                autoCapitalize="off"
                                autoComplete="off"
                                onKeyDown={handleOldPWKeyDown}
                                onKeyUp={useCheckCapsLock(setIsCapsLockOnOldPW)}
                                onBlur={() => setIsCapsLockOnOldPW(false)}
                            />
                            <PasswordVisibilityToggle
                                label={translate("Toggle old password visibility")}
                                showPassword={showOldPassword}
                                {...oldPasswordToggleProps}
                            />
                        </div>
                        <p
                            className={cn(
                                "text-xs mt-1 h-4",
                                isCapsLockOnOldPW ? "text-destructive" : "text-transparent",
                            )}
                        >
                            {isCapsLockOnOldPW ? translate("Caps Lock is on") : "\u00A0"}
                        </p>
                    </div>
                    <div className="w-full mt-6">
                        <Label htmlFor="new-password" className="sr-only">
                            {translate("New Password")}
                        </Label>
                        <div className="relative">
                            <Input
                                ref={newPasswordRef}
                                id="new-password"
                                placeholder={translate("New Password") + " *"}
                                required
                                error={newPasswordError}
                                className="w-full pr-10"
                                disabled={disabled}
                                value={newPassword}
                                onChange={(v) => setNewPassword(v.target.value)}
                                onFocus={() => setNewPasswordError(false)}
                                type={showNewPassword ? "text" : "password"}
                                autoCapitalize="off"
                                autoComplete="off"
                                onKeyDown={handleNewPWKeyDown}
                                onKeyUp={useCheckCapsLock(setIsCapsLockOnNewPW)}
                                onBlur={() => setIsCapsLockOnNewPW(false)}
                            />
                            <PasswordVisibilityToggle
                                label={translate("Toggle new password visibility")}
                                showPassword={showNewPassword}
                                {...newPasswordToggleProps}
                            />
                        </div>
                        <p
                            className={cn(
                                "text-xs mt-1 h-4",
                                isCapsLockOnNewPW ? "text-destructive" : "text-transparent",
                            )}
                        >
                            {isCapsLockOnNewPW ? translate("Caps Lock is on") : "\u00A0"}
                        </p>
                        {pPolicy.mode === PasswordPolicyMode.Disabled ? null : (
                            <PasswordMeter value={newPassword} policy={pPolicy} />
                        )}
                    </div>
                    <div className="w-full">
                        <Label htmlFor="repeat-new-password" className="sr-only">
                            {translate("Repeat New Password")}
                        </Label>
                        <div className="relative">
                            <Input
                                ref={repeatNewPasswordRef}
                                id="repeat-new-password"
                                placeholder={translate("Repeat New Password") + " *"}
                                required
                                error={repeatNewPasswordError}
                                className="w-full pr-10"
                                disabled={disabled}
                                value={repeatNewPassword}
                                onChange={(v) => setRepeatNewPassword(v.target.value)}
                                onFocus={() => setRepeatNewPasswordError(false)}
                                type={showNewPassword ? "text" : "password"}
                                autoCapitalize="off"
                                autoComplete="off"
                                onKeyDown={handleRepeatNewPWKeyDown}
                                onKeyUp={useCheckCapsLock(setIsCapsLockOnRepeatNewPW)}
                                onBlur={() => setIsCapsLockOnRepeatNewPW(false)}
                            />
                            <PasswordVisibilityToggle
                                label={translate("Toggle repeat new password visibility")}
                                showPassword={showNewPassword}
                                {...newPasswordToggleProps}
                            />
                        </div>
                        <p
                            className={cn(
                                "text-xs mt-1 h-4",
                                isCapsLockOnRepeatNewPW ? "text-destructive" : "text-transparent",
                            )}
                        >
                            {isCapsLockOnRepeatNewPW ? translate("Caps Lock is on") : "\u00A0"}
                        </p>
                    </div>
                </fieldset>
                <DialogFooter className="sm:flex-wrap">
                    <Button
                        id={"password-change-dialog-cancel"}
                        variant={"ghost"}
                        color={"destructive"}
                        disabled={submitting}
                        onClick={handleClose}
                    >
                        {translate("Cancel")}
                    </Button>
                    <Button
                        id={"password-change-dialog-submit"}
                        variant={"ghost"}
                        color={"primary"}
                        onClick={() => handlePasswordChange(false)}
                        disabled={!(oldPassword.length && newPassword.length && repeatNewPassword.length) || loading}
                    >
                        {loading && !signingOut ? <Spinner size={20} /> : null}
                        {translate("Submit")}
                    </Button>
                    <Button
                        id={"password-change-dialog-submit-logout"}
                        variant={"ghost"}
                        color={"destructive"}
                        className="w-full"
                        onClick={() => handlePasswordChange(true)}
                        disabled={!(oldPassword.length && newPassword.length && repeatNewPassword.length) || loading}
                    >
                        {signingOut ? <Spinner size={20} /> : null}
                        {translate("Submit and Sign Out Everywhere")}
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
};

export default ChangePasswordDialog;
