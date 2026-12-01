// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useCallback, useEffect, useRef, useState } from "react";

import { useTranslation } from "react-i18next";

import { Card, CardContent } from "@components/UI/Card";
import { useLocalStorageMethodContext } from "@contexts/LocalStorageMethodContext";
import { useNotifications } from "@contexts/NotificationsContext";
import { useConfiguration } from "@hooks/Configuration";
import { useMobileCredentials } from "@hooks/MobileCredentials";
import { useUserInfoPOST } from "@hooks/UserInfo";
import { useUserInfoTOTPConfigurationOptional } from "@hooks/UserInfoTOTPConfiguration";
import { useUserWebAuthnCredentials } from "@hooks/WebAuthnCredentials";
import { SecondFactorMethod } from "@models/Methods";
import MobileCredentialPanel from "@views/Settings/TwoFactorAuthentication/MobileCredentialPanel";
import OneTimePasswordPanel from "@views/Settings/TwoFactorAuthentication/OneTimePasswordPanel";
import RecoveryCodesPanel from "@views/Settings/TwoFactorAuthentication/RecoveryCodesPanel";
import RedirectAfterEnrollmentDialog from "@views/Settings/TwoFactorAuthentication/RedirectAfterEnrollmentDialog";
import SignOutSuggestionDialog from "@views/Settings/TwoFactorAuthentication/SignOutSuggestionDialog";
import TwoFactorAuthenticationOptionsPanel from "@views/Settings/TwoFactorAuthentication/TwoFactorAuthenticationOptionsPanel";
import WebAuthnCredentialsDisabledPanel from "@views/Settings/TwoFactorAuthentication/WebAuthnCredentialsDisabledPanel";
import WebAuthnCredentialsPanel from "@views/Settings/TwoFactorAuthentication/WebAuthnCredentialsPanel";

const TwoFactorAuthenticationView = function () {
    const { t: translate } = useTranslation("settings");

    const { createErrorNotification } = useNotifications();

    const { data: configuration, error: fetchConfigurationError, refetch: refetchConfiguration } = useConfiguration();
    const {
        data: cachedUserInfo,
        error: fetchUserInfoError,
        isFetchedAfterMount: userInfoFetchedAfterMount,
        refetch: refetchUserInfo,
    } = useUserInfoPOST();
    // Cached user info can predate this visit. Enrollment waits for a successful response fetched after mounting, which
    // is also the baseline for whether the first device was just added; a failed one leaves only the stale data.
    const userInfoFresh = userInfoFetchedAfterMount && !fetchUserInfoError;
    const [userInfoReleased, setUserInfoReleased] = useState(false);
    if (userInfoFresh && !userInfoReleased) {
        setUserInfoReleased(true);
    }
    const userInfo = userInfoFresh || userInfoReleased ? cachedUserInfo : undefined;
    const { localStorageMethodAvailable, setLocalStorageMethod } = useLocalStorageMethodContext();

    const enabledWebAuthn = configuration?.available_methods.has(SecondFactorMethod.WebAuthn) ?? false;
    const enabledTOTP = configuration?.available_methods.has(SecondFactorMethod.TOTP) ?? false;
    const signInMobileApp = configuration?.available_methods.has(SecondFactorMethod.MobileApp) ?? false;
    const enabledMobileApp = configuration?.mobile_credential_enabled ?? signInMobileApp;

    const {
        data: userTOTPConfig,
        error: fetchUserTOTPConfigError,
        refetch: refetchUserTOTPConfig,
    } = useUserInfoTOTPConfigurationOptional(enabledTOTP);
    const {
        data: userWebAuthnCredentials,
        error: fetchUserWebAuthnCredentialsError,
        refetch: refetchUserWebAuthnCredentials,
    } = useUserWebAuthnCredentials(enabledWebAuthn);
    const {
        data: appDevices,
        error: fetchAppDevicesError,
        refetch: refetchAppDevices,
    } = useMobileCredentials(enabledMobileApp);

    const [redirectDialogOpen, setRedirectDialogOpen] = useState(false);
    const [signOutSuggestionOpen, setSignOutSuggestionOpen] = useState(false);
    const hadDevicesBeforeRef = useRef<boolean | null>(null);
    const pendingRegistrationSuccessRef = useRef(false);

    useEffect(() => {
        if (!userInfo || hadDevicesBeforeRef.current !== null) {
            return;
        }

        hadDevicesBeforeRef.current = userInfo.has_totp || userInfo.has_webauthn || userInfo.has_duo;

        if (pendingRegistrationSuccessRef.current) {
            pendingRegistrationSuccessRef.current = false;

            if (hadDevicesBeforeRef.current === false) {
                setRedirectDialogOpen(true);
                hadDevicesBeforeRef.current = true;
            }
        }
    }, [userInfo]);

    const handleMethodsChanged = useCallback(() => {
        setSignOutSuggestionOpen(true);
    }, []);

    const handleRegistrationSuccess = useCallback(() => {
        setSignOutSuggestionOpen(true);

        if (hadDevicesBeforeRef.current === null) {
            pendingRegistrationSuccessRef.current = true;

            return;
        }

        if (hadDevicesBeforeRef.current === false) {
            setRedirectDialogOpen(true);
            hadDevicesBeforeRef.current = true;
        }
    }, []);

    const handleRefreshWebAuthnState = () => {
        void refetchConfiguration();
        void refetchUserInfo();
        void refetchUserWebAuthnCredentials();
    };

    const handleRefreshTOTPState = () => {
        void refetchConfiguration();
        void refetchUserInfo();
        void refetchUserTOTPConfig();
    };

    const handleRefreshAppState = () => {
        void refetchConfiguration();
        void refetchUserInfo();
        void refetchAppDevices();
    };

    useEffect(() => {
        if (localStorageMethodAvailable && configuration?.available_methods.size === 1) {
            setLocalStorageMethod([...configuration.available_methods][0]);
        }
    }, [configuration, localStorageMethodAvailable, setLocalStorageMethod]);

    useEffect(() => {
        if (fetchConfigurationError) {
            createErrorNotification(
                translate("There was an issue retrieving the {{item}}", { item: translate("global configuration") }),
            );
        }
    }, [fetchConfigurationError, createErrorNotification, translate]);

    useEffect(() => {
        if (fetchUserInfoError) {
            createErrorNotification(
                translate("There was an issue retrieving the {{item}}", {
                    item: translate("user preferences"),
                }),
            );
        }
    }, [fetchUserInfoError, createErrorNotification, translate]);

    useEffect(() => {
        if (fetchUserTOTPConfigError) {
            createErrorNotification(
                translate("There was an issue retrieving the {{item}}", {
                    item: translate("One-Time Password configuration"),
                }),
            );
        }
    }, [fetchUserTOTPConfigError, createErrorNotification, translate]);

    useEffect(() => {
        if (fetchUserWebAuthnCredentialsError) {
            createErrorNotification(
                translate("There was an issue retrieving the {{item}}", {
                    item: translate("WebAuthn Credentials"),
                }),
            );
        }
    }, [fetchUserWebAuthnCredentialsError, createErrorNotification, translate]);

    useEffect(() => {
        if (fetchAppDevicesError) {
            createErrorNotification(
                translate("There was an issue retrieving the {{item}}", {
                    item: translate("Authelia app devices"),
                }),
            );
        }
    }, [fetchAppDevicesError, createErrorNotification, translate]);

    const handleRefreshUserInfo = () => {
        void refetchUserInfo();
    };

    const renderSecondFactorDisabled = () => {
        if (!configuration || !userInfo) {
            return false;
        }

        const hasAvailableMethods = enabledTOTP || enabledWebAuthn || enabledMobileApp;

        return !hasAvailableMethods;
    };

    return (
        <div className="grid grid-cols-1 gap-4">
            {renderSecondFactorDisabled() ? (
                <div className="w-full flex justify-center items-center">
                    <Card>
                        <CardContent>
                            <h6 className="text-lg font-semibold p-12 text-center">
                                {translate("There are no protected applications that require a second factor method")}
                            </h6>
                        </CardContent>
                    </Card>
                </div>
            ) : null}
            {!renderSecondFactorDisabled() && enabledTOTP ? (
                <div className="w-full">
                    <OneTimePasswordPanel
                        info={userInfo}
                        config={userTOTPConfig}
                        handleRefreshState={handleRefreshTOTPState}
                        onDeleted={handleMethodsChanged}
                        onRegistrationSuccess={handleRegistrationSuccess}
                    />
                </div>
            ) : null}
            {!renderSecondFactorDisabled() || enabledWebAuthn ? (
                <div className="w-full">
                    {enabledWebAuthn ? (
                        <WebAuthnCredentialsPanel
                            info={userInfo}
                            credentials={userWebAuthnCredentials}
                            handleRefreshState={handleRefreshWebAuthnState}
                            onDeleted={handleMethodsChanged}
                            onRegistrationSuccess={handleRegistrationSuccess}
                        />
                    ) : (
                        <WebAuthnCredentialsDisabledPanel />
                    )}
                </div>
            ) : null}
            {!renderSecondFactorDisabled() && configuration?.recovery_codes_disabled === false ? (
                <div className="w-full">
                    <RecoveryCodesPanel info={userInfo} onGenerated={handleMethodsChanged} />
                </div>
            ) : null}
            {!renderSecondFactorDisabled() && enabledMobileApp ? (
                <div className="w-full">
                    <MobileCredentialPanel
                        info={userInfo}
                        devices={appDevices}
                        registrationAvailable={configuration?.mobile_credential_registration ?? false}
                        nonceModes={signInMobileApp ? configuration?.mobile_credential_nonce_modes : undefined}
                        signInEnabled={signInMobileApp}
                        handleRefreshState={handleRefreshAppState}
                    />
                </div>
            ) : null}
            {configuration && userInfo ? (
                <div className="w-full">
                    <TwoFactorAuthenticationOptionsPanel
                        config={configuration}
                        info={userInfo}
                        refresh={handleRefreshUserInfo}
                    />
                </div>
            ) : null}
            <SignOutSuggestionDialog open={signOutSuggestionOpen} setClosed={() => setSignOutSuggestionOpen(false)} />
            <RedirectAfterEnrollmentDialog
                open={redirectDialogOpen && !signOutSuggestionOpen}
                setClosed={() => setRedirectDialogOpen(false)}
            />
        </div>
    );
};

export default TwoFactorAuthenticationView;
