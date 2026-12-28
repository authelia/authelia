// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { KeyboardEvent, useCallback, useEffect, useRef, useState } from "react";

import { useTranslation } from "react-i18next";

import RateLimitCountdown from "@components/RateLimitCountdown";
import { Alert, AlertDescription, AlertTitle } from "@components/UI/Alert";
import { Button } from "@components/UI/Button";
import { Input } from "@components/UI/Input";
import { Label } from "@components/UI/Label";
import { PasswordVisibilityToggle } from "@components/UI/PasswordVisibilityToggle";
import { Spinner } from "@components/UI/Spinner";
import { RedirectionURL } from "@constants/SearchParams";
import { useNotifications } from "@contexts/NotificationsContext";
import { useFlow } from "@hooks/Flow";
import { usePasswordVisibility } from "@hooks/PasswordVisibility";
import { useQueryParam } from "@hooks/QueryParam";
import { useRateLimit } from "@hooks/RateLimit";
import { useRestoreFocus } from "@hooks/RestoreFocus";
import { IsCapsLockModified } from "@services/CapsLock";
import { postSecondFactor } from "@services/Password";
import { RateLimitedError } from "@services/RateLimit";
import { PasswordMaxLength, isPasswordTooLong } from "@utils/PasswordLength";

export interface Props {
    onAuthenticationSuccess: (_redirectURL: string | undefined) => void;
}

const PasswordForm = function (props: Props) {
    const { createErrorNotification } = useNotifications();
    const { t: translate } = useTranslation(["portal", "settings"]);

    const redirectionURL = useQueryParam(RedirectionURL);
    const { flow, id: flowID, subflow } = useFlow();
    const { showPassword, toggleProps } = usePasswordVisibility();

    const [loading, setLoading] = useState(false);
    const [password, setPassword] = useState("");
    const [passwordCapsLock, setPasswordCapsLock] = useState(false);
    const [passwordCapsLockPartial, setPasswordCapsLockPartial] = useState(false);
    const [passwordError, setPasswordError] = useState(false);
    const { limited: rateLimited, secondsRemaining, trigger: triggerRateLimit } = useRateLimit();

    const passwordRef = useRef<HTMLInputElement | null>(null);
    const { captureFocus, restoreFocus } = useRestoreFocus(loading);

    const focusPassword = useCallback(() => {
        if (passwordRef.current === null) return;

        passwordRef.current.focus();
    }, [passwordRef]);

    useEffect(() => {
        const timeout = setTimeout(() => focusPassword(), 10);
        return () => clearTimeout(timeout);
    }, [focusPassword]);

    const wasRateLimitedRef = useRef(rateLimited);

    useEffect(() => {
        if (wasRateLimitedRef.current && !rateLimited) focusPassword();

        wasRateLimitedRef.current = rateLimited;
    }, [focusPassword, rateLimited]);

    const handleRateLimited = useCallback(
        (retryAfter: number) => {
            triggerRateLimit(retryAfter);
            setPassword("");
            setLoading(false);

            createErrorNotification(translate("You have made too many requests"));
        },
        [createErrorNotification, translate, triggerRateLimit],
    );

    const handleSignIn = useCallback(async () => {
        if (rateLimited) return;

        if (password === "") {
            setPasswordError(true);

            return;
        }

        if (isPasswordTooLong(password)) {
            setPasswordError(true);
            createErrorNotification(
                translate("The password must not be longer than {{max}} bytes", { max: PasswordMaxLength }),
            );

            return;
        }

        captureFocus();
        setLoading(true);

        try {
            const res = await postSecondFactor(password, redirectionURL, flowID, flow, subflow);

            props.onAuthenticationSuccess(res?.redirect);
        } catch (err) {
            if (err instanceof RateLimitedError) {
                handleRateLimited(err.retryAfter);

                return;
            }

            console.error(err);
            createErrorNotification(translate("Incorrect password"));
            setPassword("");
            setLoading(false);
            restoreFocus(passwordRef);
        }
    }, [
        captureFocus,
        createErrorNotification,
        handleRateLimited,
        password,
        props,
        rateLimited,
        redirectionURL,
        restoreFocus,
        translate,
        flowID,
        flow,
        subflow,
    ]);

    const handlePasswordKeyDown = useCallback(
        (event: KeyboardEvent<HTMLInputElement>) => {
            if (event.key === "Enter") {
                if (!password.length) {
                    focusPassword();
                }
                handleSignIn().catch(console.error);
                event.preventDefault();
            }
        },
        [focusPassword, handleSignIn, password.length],
    );

    const handlePasswordKeyUp = useCallback(
        (event: KeyboardEvent<HTMLInputElement>) => {
            if (password.length <= 1) {
                setPasswordCapsLock(false);
                setPasswordCapsLockPartial(false);

                if (password.length === 0) {
                    return;
                }
            }

            const modified = IsCapsLockModified(event);

            if (modified === null) return;

            if (modified) {
                setPasswordCapsLock(true);
            } else {
                setPasswordCapsLockPartial(true);
            }
        },
        [password.length],
    );

    return (
        <form id={"form-password"} onSubmit={(e) => e.preventDefault()}>
            <div className="grid grid-cols-1 gap-4">
                <div className="w-full">
                    <Label htmlFor="password-textfield">{translate("Password")} *</Label>
                    <div className="relative">
                        <Input
                            ref={passwordRef}
                            id="password-textfield"
                            required
                            disabled={loading || rateLimited}
                            value={password}
                            className="pr-10"
                            error={passwordError}
                            onChange={(v) => setPassword(v.target.value)}
                            onFocus={() => setPasswordError(false)}
                            type={showPassword ? "text" : "password"}
                            autoComplete="current-password"
                            onKeyDown={handlePasswordKeyDown}
                            onKeyUp={handlePasswordKeyUp}
                        />
                        <PasswordVisibilityToggle
                            label={translate("Toggle password visibility")}
                            showPassword={showPassword}
                            {...toggleProps}
                        />
                    </div>
                </div>
                {passwordCapsLock ? (
                    <div className="w-full px-4">
                        <Alert variant="warning">
                            <AlertTitle>{translate("Warning")}</AlertTitle>
                            <AlertDescription>
                                {passwordCapsLockPartial
                                    ? translate("The password was partially entered with Caps Lock")
                                    : translate("The password was entered with Caps Lock")}
                            </AlertDescription>
                        </Alert>
                    </div>
                ) : null}
                <div className="w-full">
                    <Button
                        id="sign-in-button"
                        variant="default"
                        className="w-full"
                        disabled={loading || rateLimited}
                        onClick={handleSignIn}
                    >
                        {translate("Authenticate", { ns: "settings" })}
                        {loading ? <Spinner size={20} className="ml-2 h-5 w-5" /> : null}
                    </Button>
                </div>
                <RateLimitCountdown secondsRemaining={secondsRemaining} />
            </div>
        </form>
    );
};

export default PasswordForm;
