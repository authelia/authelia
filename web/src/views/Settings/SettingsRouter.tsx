// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ReactNode, useEffect } from "react";

import { Route, Routes } from "react-router";

import {
    IndexRoute,
    SecuritySubRoute,
    SettingsExternalIdentitySubRoute,
    SettingsGroupManagementSubRoute,
    SettingsRoute,
    SettingsTwoFactorAuthenticationSubRoute,
    SettingsUserManagementSubRoute,
} from "@constants/Routes";
import { useRouterNavigate } from "@hooks/RouterNavigate";
import { useAutheliaState } from "@hooks/State";
import { useUserInfoGET } from "@hooks/UserInfo";
import SettingsLayout from "@layouts/SettingsLayout";
import { Administration } from "@models/UserInfo";
import { AuthenticationLevel } from "@services/State";
import { getExternalIdentityLogin } from "@utils/Configuration";
import AdminElevationGate from "@views/Settings/Common/AdminElevationGate";
import ExternalIdentityView from "@views/Settings/ExternalIdentity/ExternalIdentityView";
import SecurityView from "@views/Settings/Security/SecurityView";
import SettingsView from "@views/Settings/SettingsView";
import TwoFactorAuthenticationView from "@views/Settings/TwoFactorAuthentication/TwoFactorAuthenticationView";
import GroupManagementView from "@views/Settings/UserManagement/GroupManagementView";
import UserManagementView from "@views/Settings/UserManagement/UserManagementView";

const SettingsRouter = function () {
    const navigate = useRouterNavigate();
    const [state, fetchState, , fetchStateError] = useAutheliaState();

    const externalIdentityLogin = getExternalIdentityLogin();

    useEffect(() => {
        fetchState();
    }, [fetchState]);

    useEffect(() => {
        if (fetchStateError || (state && state.authentication_level < AuthenticationLevel.OneFactor)) {
            navigate(IndexRoute);
        }
    }, [state, fetchStateError, navigate]);

    return (
        <SettingsLayout>
            <Routes>
                <Route path={IndexRoute} element={<SettingsView />} />
                <Route path={SecuritySubRoute} element={<SecurityView />} />
                <Route path={SettingsTwoFactorAuthenticationSubRoute} element={<TwoFactorAuthenticationView />} />
                {externalIdentityLogin ? (
                    <Route path={SettingsExternalIdentitySubRoute} element={<ExternalIdentityView />} />
                ) : null}
                <Route
                    path={SettingsUserManagementSubRoute}
                    element={
                        <AdminRoute requires="user_management">
                            <UserManagementView />
                        </AdminRoute>
                    }
                />
                <Route
                    path={SettingsGroupManagementSubRoute}
                    element={
                        <AdminRoute requires="group_management">
                            <GroupManagementView />
                        </AdminRoute>
                    }
                />
            </Routes>
        </SettingsLayout>
    );
};

interface AdminRouteProps {
    children: ReactNode;
    requires: keyof Administration;
}

const AdminRoute = function (props: AdminRouteProps) {
    const navigate = useRouterNavigate();

    const [userInfo, fetchUserInfo, , fetchUserInfoError] = useUserInfoGET();

    useEffect(() => {
        fetchUserInfo();
    }, [fetchUserInfo]);

    const loaded = userInfo !== undefined || fetchUserInfoError !== undefined;

    const isAdmin = !fetchUserInfoError && userInfo?.administration?.[props.requires] === true;

    useEffect(() => {
        if (loaded && !isAdmin) {
            navigate(SettingsRoute);
        }
    }, [loaded, isAdmin, navigate]);

    if (!loaded || !isAdmin) {
        return null;
    }

    return <AdminElevationGate>{props.children}</AdminElevationGate>;
};

export default SettingsRouter;
