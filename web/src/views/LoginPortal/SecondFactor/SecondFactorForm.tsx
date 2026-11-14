// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ReactNode, createContext, lazy, use, useState } from "react";

import { browserSupportsWebAuthn } from "@simplewebauthn/browser";
import { Outlet } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";

import LogoutButton from "@components/LogoutButton";
import SwitchUserButton from "@components/SwitchUserButton";
import { Button } from "@components/UI/Button";
import { SettingsRoute, SettingsTwoFactorAuthenticationSubRoute } from "@constants/Routes";
import { useLocalStorageMethodContext } from "@contexts/LocalStorageMethodContext";
import { useNotifications } from "@contexts/NotificationsContext";
import { useFlowPresent } from "@hooks/Flow";
import { useRouterNavigate } from "@hooks/RouterNavigate";
import LoginLayout from "@layouts/LoginLayout";
import { Configuration } from "@models/Configuration";
import { SecondFactorMethod } from "@models/Methods";
import { UserInfo } from "@models/UserInfo";
import { AuthenticationLevel } from "@services/State";
import { setPreferred2FAMethod } from "@services/UserInfo";
import MethodSelectionDialog from "@views/LoginPortal/SecondFactor/MethodSelectionDialog";

const OneTimePasswordMethod = lazy(() => import("@views/LoginPortal/SecondFactor/OneTimePasswordMethod"));
const PushNotificationMethod = lazy(() => import("@views/LoginPortal/SecondFactor/PushNotificationMethod"));
const WebAuthnMethod = lazy(() => import("@views/LoginPortal/SecondFactor/WebAuthnMethod"));
const PasswordMethod = lazy(() => import("@views/LoginPortal/SecondFactor/PasswordMethod"));
const MobileCredentialMethod = lazy(() => import("@views/LoginPortal/SecondFactor/MobileCredentialMethod"));
const RecoveryCodeMethod = lazy(() => import("@views/LoginPortal/SecondFactor/RecoveryCodeMethod"));

export interface Props {
    authenticationLevel: AuthenticationLevel;
    factorKnowledge: boolean;
    userInfo: UserInfo;
    configuration: Configuration;
    duoSelfEnrollment: boolean;

    onMethodChanged: () => void;
    onAuthenticationSuccess: (_redirectURL: string | undefined) => void;
}

const SecondFactorForm = function (props: Props) {
    const { t: translate } = useTranslation();

    const navigate = useRouterNavigate();
    const flowPresent = useFlowPresent();
    const { localStorageMethodAvailable, setLocalStorageMethod } = useLocalStorageMethodContext();
    const { createErrorNotification } = useNotifications();

    const [methodSelectionOpen, setMethodSelectionOpen] = useState(false);
    const [recoveryCodeMode, setRecoveryCodeMode] = useState(false);
    const stateWebAuthnSupported = browserSupportsWebAuthn();

    const handleMethodSelectionClick = () => {
        setMethodSelectionOpen(true);
    };

    const handleMethodSelected = async (method: SecondFactorMethod) => {
        if (localStorageMethodAvailable) {
            setLocalStorageMethod(method);
        } else {
            await handleMethodSelectedFallback(method);
        }

        setMethodSelectionOpen(false);
        props.onMethodChanged();
    };

    const handleMethodSelectedFallback = async (method: SecondFactorMethod) => {
        try {
            await setPreferred2FAMethod(method);
        } catch (err) {
            console.error(err);
            createErrorNotification(translate("There was an issue updating preferred second factor method"));
        }
    };

    const appUsable = props.userInfo.has_mobile_app || props.configuration.mobile_credential_registration;
    const availableMethods = appUsable
        ? props.configuration.available_methods
        : new Set([...props.configuration.available_methods].filter((m) => m !== SecondFactorMethod.MobileApp));
    const showMethods = props.factorKnowledge && availableMethods.size > 1;

    const methods: SecondFactorMethodViews = {
        mobileApp: (
            <MobileCredentialMethod
                id={"mobile-credential-method"}
                authenticationLevel={props.authenticationLevel}
                registered={props.userInfo.has_mobile_app}
                onRegisterClick={() => {
                    navigate(`${SettingsRoute}${SettingsTwoFactorAuthenticationSubRoute}`);
                }}
                onSignInError={(err) => createErrorNotification(err.message)}
                onSignInSuccess={props.onAuthenticationSuccess}
            />
        ),
        oneTimePassword: (
            <OneTimePasswordMethod
                id={"one-time-password-method"}
                authenticationLevel={props.authenticationLevel}
                // Whether the user has a TOTP secret registered already
                registered={props.userInfo.has_totp}
                onRegisterClick={() => {
                    navigate(`${SettingsRoute}${SettingsTwoFactorAuthenticationSubRoute}`);
                }}
                onSignInError={(err) => createErrorNotification(err.message)}
                onSignInSuccess={props.onAuthenticationSuccess}
            />
        ),
        password: (
            <PasswordMethod
                id="password-method"
                authenticationLevel={props.authenticationLevel}
                onAuthenticationSuccess={props.onAuthenticationSuccess}
            />
        ),
        pushNotification: (
            <PushNotificationMethod
                id={"push-notification-method"}
                authenticationLevel={props.authenticationLevel}
                duoSelfEnrollment={props.duoSelfEnrollment}
                registered={props.userInfo.has_duo}
                onSelectionClick={props.onMethodChanged}
                onSignInError={(err) => createErrorNotification(err.message)}
                onSignInSuccess={props.onAuthenticationSuccess}
            />
        ),
        webauthn: (
            <WebAuthnMethod
                id={"webauthn-method"}
                authenticationLevel={props.authenticationLevel}
                // Whether the user has a WebAuthn device registered already
                registered={props.userInfo.has_webauthn}
                onRegisterClick={() => {
                    navigate(`${SettingsRoute}${SettingsTwoFactorAuthenticationSubRoute}`);
                }}
                onSignInError={(err) => createErrorNotification(err.message)}
                onSignInSuccess={props.onAuthenticationSuccess}
            />
        ),
    };

    return (
        <LoginLayout
            id={"second-factor-stage"}
            title={`${translate("Hi")} ${props.userInfo.display_name}`}
            userInfo={props.userInfo}
        >
            {showMethods ? (
                <MethodSelectionDialog
                    open={methodSelectionOpen}
                    methods={availableMethods}
                    webauthn={stateWebAuthnSupported}
                    onClose={() => setMethodSelectionOpen(false)}
                    onClick={handleMethodSelected}
                />
            ) : null}
            <div className="flex flex-col items-center justify-center">
                <div className="w-full">
                    <LogoutButton />
                    {flowPresent ? " | " : null}
                    {flowPresent ? <SwitchUserButton /> : null}
                    {showMethods ? " | " : null}
                    {showMethods ? (
                        <Button
                            id={"methods-button"}
                            variant={"ghost"}
                            className="text-sm tracking-wide"
                            color={"secondary"}
                            onClick={handleMethodSelectionClick}
                        >
                            {translate("Methods")}
                        </Button>
                    ) : null}
                </div>
                <div className="my-4 min-w-[300px] rounded-[10px] border border-border p-8">
                    {recoveryCodeMode ? (
                        <RecoveryCodeMethod
                            id={"recovery-code-method"}
                            onSignInError={(err) => createErrorNotification(err.message)}
                            onSignInSuccess={props.onAuthenticationSuccess}
                            onCancel={() => setRecoveryCodeMode(false)}
                        />
                    ) : (
                        <SecondFactorMethodViewsContext value={methods}>
                            <Outlet />
                        </SecondFactorMethodViewsContext>
                    )}
                    {!recoveryCodeMode && props.factorKnowledge && props.userInfo.has_recovery_codes ? (
                        <div className="mt-4 text-center">
                            <Button
                                id={"recovery-code-link"}
                                variant={"ghost"}
                                className="text-sm tracking-wide"
                                color={"secondary"}
                                onClick={() => setRecoveryCodeMode(true)}
                            >
                                {translate("Use a recovery code instead")}
                            </Button>
                        </div>
                    ) : null}
                </div>
            </div>
        </LoginLayout>
    );
};

interface SecondFactorMethodViews {
    mobileApp: ReactNode;
    oneTimePassword: ReactNode;
    password: ReactNode;
    pushNotification: ReactNode;
    webauthn: ReactNode;
}

const SecondFactorMethodViewsContext = createContext<null | SecondFactorMethodViews>(null);

function useSecondFactorMethodView(method: keyof SecondFactorMethodViews) {
    const methods = use(SecondFactorMethodViewsContext);

    if (methods === null) {
        throw new Error("Second factor method views must be rendered within the SecondFactorForm route");
    }

    return methods[method];
}

export function PasswordMethodView() {
    return useSecondFactorMethodView("password");
}

export function OneTimePasswordMethodView() {
    return useSecondFactorMethodView("oneTimePassword");
}

export function WebAuthnMethodView() {
    return useSecondFactorMethodView("webauthn");
}

export function PushNotificationMethodView() {
    return useSecondFactorMethodView("pushNotification");
}

export function MobileCredentialMethodView() {
    return useSecondFactorMethodView("mobileApp");
}

export default SecondFactorForm;
