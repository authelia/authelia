// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { Fragment, createContext, lazy, use, useEffect } from "react";

import { Outlet } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";

import { useNotifications } from "@contexts/NotificationsContext";
import { useAutheliaState } from "@hooks/State";
import { useUserInfoGET } from "@hooks/UserInfo";
import { UserInfo } from "@models/UserInfo";
import { AutheliaState, AuthenticationLevel } from "@services/State";
import LoadingPage from "@views/LoadingPage/LoadingPage";

const OpenIDConnectConsentDecisionFormView = lazy(() => import("@views/ConsentPortal/OpenIDConnect/DecisionFormView"));
const OpenIDConnectConsentDeviceAuthorizationFormView = lazy(
    () => import("@views/ConsentPortal/OpenIDConnect/DeviceAuthorizationFormView"),
);

function ConsentPortal() {
    const { t: translate } = useTranslation();

    const { data: state, error: fetchStateError } = useAutheliaState();
    const authenticated = state !== undefined && state.authentication_level >= AuthenticationLevel.OneFactor;
    const { data: userInfo, error: fetchUserInfoError } = useUserInfoGET(authenticated);
    const loading = !state || (authenticated && !userInfo);
    const { createErrorNotification, resetNotification } = useNotifications();

    useEffect(() => {
        if (fetchUserInfoError) {
            createErrorNotification(translate("There was an issue retrieving user preferences"));
        }
    }, [fetchUserInfoError, resetNotification, createErrorNotification, translate]);

    useEffect(() => {
        if (fetchStateError) {
            createErrorNotification(translate("There was an issue retrieving the current user state"));
        }
    }, [fetchStateError, createErrorNotification, translate]);

    return (
        <Fragment>
            {loading || !state ? (
                <LoadingPage />
            ) : (
                <ConsentPortalContext value={{ state, userInfo }}>
                    <Outlet />
                </ConsentPortalContext>
            )}
        </Fragment>
    );
}

interface ConsentPortalValue {
    userInfo?: UserInfo;
    state: AutheliaState;
}

const ConsentPortalContext = createContext<ConsentPortalValue | null>(null);

function useConsentPortal() {
    const value = use(ConsentPortalContext);

    if (value === null) {
        throw new Error("Consent views must be rendered within the ConsentPortal route");
    }

    return value;
}

export function OpenIDConnectDecisionView() {
    const { state, userInfo } = useConsentPortal();

    return <OpenIDConnectConsentDecisionFormView userInfo={userInfo} state={state} />;
}

export function OpenIDConnectDeviceAuthorizationView() {
    const { state } = useConsentPortal();

    return <OpenIDConnectConsentDeviceAuthorizationFormView state={state} />;
}

export default ConsentPortal;
