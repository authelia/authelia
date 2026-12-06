// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { Fragment, lazy, useEffect } from "react";

import { useTranslation } from "react-i18next";
import { Route, Routes } from "react-router";

import { ConsentCompletionSubRoute, ConsentOpenIDSubRoute } from "@constants/Routes";
import { useNotifications } from "@contexts/NotificationsContext";
import { useAutheliaState } from "@hooks/State";
import { useUserInfoGET } from "@hooks/UserInfo";
import { UserInfo } from "@models/UserInfo";
import { AutheliaState, AuthenticationLevel } from "@services/State";
import LoadingPage from "@views/LoadingPage/LoadingPage";

const OpenIDConnect = lazy(() => import("@views/ConsentPortal/OpenIDConnect/ConsentPortal"));
const CompletionView = lazy(() => import("@views/ConsentPortal/CompletionView"));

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
            {loading || !state ? <LoadingPage /> : <ConsentPortalRouter userInfo={userInfo} state={state} />}
        </Fragment>
    );
}

interface RouterProps {
    userInfo?: UserInfo;
    state: AutheliaState;
}

function ConsentPortalRouter(props: RouterProps) {
    return (
        <Routes>
            <Route
                path={`${ConsentOpenIDSubRoute}/*`}
                element={<OpenIDConnect userInfo={props.userInfo} state={props.state} />}
            />
            <Route path={ConsentCompletionSubRoute} element={<CompletionView />} />
        </Routes>
    );
}

export default ConsentPortal;
