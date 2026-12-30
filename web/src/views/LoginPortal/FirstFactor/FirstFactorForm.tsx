// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { KeyboardEvent, useCallback, useEffect, useMemo, useRef, useState } from "react";

import { useNavigate } from "@tanstack/react-router";
import { BroadcastChannel } from "broadcast-channel";
import { LogIn } from "lucide-react";
import { useTranslation } from "react-i18next";

import { Alert, AlertTitle } from "@components/UI/Alert";
import { Button } from "@components/UI/Button";
import { Checkbox } from "@components/UI/Checkbox";
import { FloatingInput } from "@components/UI/FloatingInput";
import { Label } from "@components/UI/Label";
import { PasswordVisibilityToggle } from "@components/UI/PasswordVisibilityToggle";
import { Separator } from "@components/UI/Separator";
import { Spinner } from "@components/UI/Spinner";
import { ResetPasswordStep1Route } from "@constants/Routes";
import { FlowNameOpenIDConnect, RedirectionURL, RequestMethod } from "@constants/SearchParams";
import { useNotifications } from "@contexts/NotificationsContext";
import { useFlow } from "@hooks/Flow";
import { useUserCode } from "@hooks/OpenIDConnect";
import { usePasswordVisibility } from "@hooks/PasswordVisibility";
import { useQueryParam } from "@hooks/QueryParam";
import { useRestoreFocus } from "@hooks/RestoreFocus";
import LoginLayout from "@layouts/LoginLayout";
import { FederationStartPath } from "@services/Api";
import { IsCapsLockModified } from "@services/CapsLock";
import { postFirstFactor } from "@services/Password";
import { clearSignedOutNotice } from "@services/SignedOutNotice";
import { PasswordMaxLength, isPasswordTooLong } from "@utils/PasswordLength";
import ExternalIdentityForm from "@views/LoginPortal/FirstFactor/ExternalIdentityForm";
import ExternalIdentityLinkNotice from "@views/LoginPortal/FirstFactor/ExternalIdentityLinkNotice";
import PasskeyForm from "@views/LoginPortal/FirstFactor/PasskeyForm";

export interface Props {
    disabled: boolean;
    externalIdentityLogin: boolean;
    externalIdentityLink?: string;
    federationLogin: boolean;
    federationUpstreamHost: string;
    passkeyLogin: boolean;
    rememberMe: boolean;
    resetPassword: boolean;
    resetPasswordCustomURL: string;
    registrationURL: string;
    signedOut?: boolean;

    onAuthenticationStart: () => void;
    onAuthenticationStop: () => void;
    onAuthenticationSuccess: (_redirectURL: string | undefined) => void;
    onChannelStateChange: () => void;
}

const FirstFactorForm = function (props: Props) {
    const { t: translate } = useTranslation();

    const navigate = useNavigate();
    const redirectionURL = useQueryParam(RedirectionURL);
    const requestMethod = useQueryParam(RequestMethod);
    const { flow, id: flowID, subflow } = useFlow();
    const userCode = useUserCode();
    const { createErrorNotification } = useNotifications();
    const { showPassword, toggleProps } = usePasswordVisibility();

    const loginChannel = useMemo(() => new BroadcastChannel<boolean>("login"), []);

    const [rememberMe, setRememberMe] = useState(false);
    const [username, setUsername] = useState("");
    const [usernameError, setUsernameError] = useState(false);
    const [password, setPassword] = useState("");
    const [passwordCapsLock, setPasswordCapsLock] = useState(false);
    const [passwordCapsLockPartial, setPasswordCapsLockPartial] = useState(false);
    const [passwordError, setPasswordError] = useState(false);
    const [loading, setLoading] = useState(false);
    const [externalLoading, setExternalLoading] = useState(false);
    const [federationLoading, setFederationLoading] = useState(false);

    // The notice is kept until it's on screen, so it survives the page being loaded again before then, and isn't shown again
    // when the page is refreshed afterwards.
    useEffect(() => {
        if (props.signedOut) {
            clearSignedOutNotice();
        }
    }, [props.signedOut]);

    const usernameRef = useRef<HTMLInputElement | null>(null);
    const passwordRef = useRef<HTMLInputElement | null>(null);
    const { captureFocus, restoreFocus } = useRestoreFocus(props.disabled);

    const focusUsername = useCallback(() => {
        if (usernameRef.current === null) return;

        usernameRef.current.focus();
    }, [usernameRef]);

    const focusPassword = useCallback(() => {
        if (passwordRef.current === null) return;

        passwordRef.current.focus();
    }, [passwordRef]);

    useEffect(() => {
        const timeout = setTimeout(() => focusUsername(), 10);
        return () => clearTimeout(timeout);
    }, [focusUsername]);

    useEffect(() => {
        if (!federationLoading) {
            return;
        }

        const timeout = window.setTimeout(() => setFederationLoading(false), 30000);
        return () => window.clearTimeout(timeout);
    }, [federationLoading]);

    useEffect(() => {
        const handleMessage = (authenticated: boolean) => {
            if (authenticated) {
                props.onChannelStateChange();
            }
        };

        loginChannel.addEventListener("message", handleMessage);

        return () => {
            loginChannel.removeEventListener("message", handleMessage);
        };
    }, [loginChannel, redirectionURL, props]);

    const disabled = props.disabled;

    const handleRememberMeChange = () => {
        setRememberMe(!rememberMe);
    };

    const handleSignIn = useCallback(async () => {
        if (loading || externalLoading || federationLoading) {
            return;
        }

        if (username === "" || password === "") {
            if (username === "") {
                setUsernameError(true);
            }

            if (password === "") {
                setPasswordError(true);
            }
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

        props.onAuthenticationStart();

        try {
            const res = await postFirstFactor(
                username,
                password,
                rememberMe,
                redirectionURL,
                requestMethod,
                flowID,
                flow,
                subflow,
                userCode,
            );

            setLoading(false);

            await loginChannel.postMessage(true);
            props.onAuthenticationSuccess(res ? res.redirect : undefined);
        } catch (err) {
            console.error(err);
            createErrorNotification(translate("Incorrect username or password"));
            setLoading(false);
            props.onAuthenticationStop();
            setPassword("");
            restoreFocus(passwordRef);
        }
    }, [
        loading,
        externalLoading,
        federationLoading,
        username,
        password,
        props,
        rememberMe,
        redirectionURL,
        requestMethod,
        flowID,
        flow,
        subflow,
        userCode,
        loginChannel,
        createErrorNotification,
        translate,
        captureFocus,
        restoreFocus,
    ]);

    const handleResetPasswordClick = () => {
        if (props.resetPassword) {
            if (props.resetPasswordCustomURL) {
                window.open(props.resetPasswordCustomURL);
            } else {
                navigate({ to: ResetPasswordStep1Route });
            }
        }
    };

    const handleRegisterClick = () => {
        if (props.registrationURL) {
            window.open(props.registrationURL, "_blank", "noopener");
        }
    };

    const handleFederationSignIn = useCallback(() => {
        if (loading || externalLoading || federationLoading) {
            return;
        }

        setFederationLoading(true);

        const target = redirectionURL
            ? `${FederationStartPath}?rd=${encodeURIComponent(redirectionURL)}`
            : FederationStartPath;

        window.location.assign(target);
    }, [loading, externalLoading, federationLoading, redirectionURL]);

    const handleUsernameKeyDown = useCallback(
        (event: KeyboardEvent<HTMLInputElement>) => {
            if (event.key === "Enter") {
                if (!username.length) {
                    setUsernameError(true);
                } else if (username.length && password.length) {
                    handleSignIn().catch(console.error);
                } else {
                    setUsernameError(false);
                    focusPassword();
                }
                event.preventDefault();
            }
        },
        [focusPassword, handleSignIn, password.length, username.length],
    );

    const handlePasswordKeyDown = useCallback(
        (event: KeyboardEvent<HTMLInputElement>) => {
            if (event.key === "Enter") {
                if (!username.length) {
                    focusUsername();
                } else if (!password.length) {
                    focusPassword();
                }
                handleSignIn().catch(console.error);
                event.preventDefault();
            }
        },
        [focusPassword, focusUsername, handleSignIn, password.length, username.length],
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

    const handleRememberMeKeyDown = useCallback(
        (event: KeyboardEvent<HTMLElement>) => {
            if (event.key === "Enter") {
                if (!username.length) {
                    focusUsername();
                } else if (!password.length) {
                    focusPassword();
                }
                handleSignIn().catch(console.error);
            }
        },
        [focusPassword, focusUsername, handleSignIn, password.length, username.length],
    );

    return (
        <LoginLayout
            id="first-factor-stage"
            title={props.externalIdentityLink ? translate("Sign in to link your account") : translate("Sign in")}
        >
            <form id={"form-login"} onSubmit={(e) => e.preventDefault()}>
                <div className="grid grid-cols-1 gap-5">
                    {props.signedOut ? (
                        <div className="w-full">
                            <Alert id="signed-out-notice" role="status">
                                <AlertTitle>{translate("You have been signed out")}</AlertTitle>
                            </Alert>
                        </div>
                    ) : null}
                    {props.externalIdentityLink ? (
                        <div className="w-full">
                            <ExternalIdentityLinkNotice provider={props.externalIdentityLink} />
                        </div>
                    ) : null}
                    <div className="w-full">
                        <FloatingInput
                            ref={usernameRef}
                            id="username-textfield"
                            label={`${translate("Username")} *`}
                            required
                            value={username}
                            error={usernameError}
                            disabled={disabled}
                            onChange={(v) => setUsername(v.target.value)}
                            onFocus={() => setUsernameError(false)}
                            autoCapitalize="none"
                            autoComplete={props.passkeyLogin ? "username webauthn" : "username"}
                            onKeyDown={handleUsernameKeyDown}
                        />
                    </div>
                    <div className="relative w-full">
                        <FloatingInput
                            ref={passwordRef}
                            id="password-textfield"
                            label={`${translate("Password")} *`}
                            required
                            disabled={disabled}
                            value={password}
                            error={passwordError}
                            className="pr-10"
                            onChange={(v) => setPassword(v.target.value)}
                            onFocus={() => setPasswordError(false)}
                            type={showPassword ? "text" : "password"}
                            autoComplete={props.passkeyLogin ? "current-password webauthn" : "current-password"}
                            onKeyDown={handlePasswordKeyDown}
                            onKeyUp={handlePasswordKeyUp}
                        />
                        <PasswordVisibilityToggle
                            label={translate("Toggle password visibility")}
                            showPassword={showPassword}
                            {...toggleProps}
                        />
                    </div>
                    {passwordCapsLock ? (
                        <div className="w-full px-4">
                            <Alert variant="warning">
                                <AlertTitle>{translate("Warning")}</AlertTitle>
                                {passwordCapsLockPartial
                                    ? translate("The password was partially entered with Caps Lock")
                                    : translate("The password was entered with Caps Lock")}
                            </Alert>
                        </div>
                    ) : null}
                    {props.rememberMe ? (
                        <div className="-my-2 flex w-full flex-row">
                            <div className="flex flex-grow items-center gap-2">
                                <Checkbox
                                    id="remember-checkbox"
                                    disabled={disabled}
                                    checked={rememberMe}
                                    onCheckedChange={handleRememberMeChange}
                                    onKeyDown={handleRememberMeKeyDown}
                                />
                                <Label htmlFor="remember-checkbox" className="text-base">
                                    {translate("Remember me")}
                                </Label>
                            </div>
                        </div>
                    ) : null}
                    <div className="w-full">
                        <Button
                            id="sign-in-button"
                            type="submit"
                            variant="default"
                            className="w-full"
                            disabled={disabled || loading || externalLoading || federationLoading}
                            onClick={handleSignIn}
                        >
                            {translate("Sign in")}
                            {loading ? <Spinner size={20} className="ml-2 h-5 w-5" /> : null}
                        </Button>
                    </div>
                    {props.passkeyLogin ? (
                        <PasskeyForm
                            disabled={disabled || loading || externalLoading || federationLoading}
                            rememberMe={props.rememberMe}
                            onAuthenticationError={(err) => createErrorNotification(err.message)}
                            onAuthenticationStart={() => {
                                setUsername("");
                                setPassword("");
                                setLoading(true);
                                props.onAuthenticationStart();
                            }}
                            onAuthenticationStop={() => {
                                setLoading(false);
                                props.onAuthenticationStop();
                            }}
                            onAuthenticationSuccess={(url) => {
                                setLoading(false);
                                props.onAuthenticationSuccess(url);
                            }}
                        />
                    ) : null}
                    {props.federationLogin && !props.externalIdentityLink && flow !== FlowNameOpenIDConnect ? (
                        <div className="w-full space-y-5">
                            <div className="relative flex items-center py-2">
                                <Separator className="flex-1" />
                                <span className="px-3 text-sm uppercase text-muted-foreground">{translate("or")}</span>
                                <Separator className="flex-1" />
                            </div>
                            <Button
                                id="federation-sign-in-button"
                                type="button"
                                variant="outline"
                                className="w-full"
                                disabled={disabled || loading || externalLoading || federationLoading}
                                onClick={handleFederationSignIn}
                            >
                                <LogIn className="mr-2 h-5 w-5" />
                                {translate("Sign in with {{name}}", { name: props.federationUpstreamHost || "SSO" })}
                                {federationLoading ? <Spinner size={20} className="ml-2 h-5 w-5" /> : null}
                            </Button>
                        </div>
                    ) : null}
                    {props.externalIdentityLogin && !props.externalIdentityLink ? (
                        <ExternalIdentityForm
                            disabled={disabled || loading || federationLoading}
                            rememberMe={rememberMe}
                            onLoadingChange={setExternalLoading}
                        />
                    ) : null}
                    {props.resetPassword || props.registrationURL ? (
                        <div className="-my-2 flex w-full flex-row justify-end">
                            {props.registrationURL ? (
                                <button
                                    id="register-button"
                                    type="button"
                                    className="mr-auto cursor-pointer py-[13.5px] text-base text-primary underline-offset-4 hover:underline"
                                    onClick={handleRegisterClick}
                                >
                                    {translate("Register")}
                                </button>
                            ) : null}
                            {props.resetPassword ? (
                                <button
                                    id="reset-password-button"
                                    type="button"
                                    className="cursor-pointer py-[13.5px] text-base text-primary underline-offset-4 hover:underline"
                                    onClick={handleResetPasswordClick}
                                >
                                    {translate("Reset password?")}
                                </button>
                            ) : null}
                        </div>
                    ) : null}
                </div>
            </form>
        </LoginLayout>
    );
};

export default FirstFactorForm;
