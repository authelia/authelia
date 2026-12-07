// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useEffect } from "react";

import { Outlet } from "@tanstack/react-router";

import { IndexRoute } from "@constants/Routes";
import { useRouterNavigate } from "@hooks/RouterNavigate";
import { useAutheliaState } from "@hooks/State";
import SettingsLayout from "@layouts/SettingsLayout";
import { AuthenticationLevel } from "@services/State";
import AdminElevationGate from "@views/Settings/Common/AdminElevationGate";
import ExternalIdentityView from "@views/Settings/ExternalIdentity/ExternalIdentityView";
import SecurityView from "@views/Settings/Security/SecurityView";
import SettingsView from "@views/Settings/SettingsView";
import TwoFactorAuthenticationView from "@views/Settings/TwoFactorAuthentication/TwoFactorAuthenticationView";
import GroupManagementView from "@views/Settings/UserManagement/GroupManagementView";
import UserManagementView from "@views/Settings/UserManagement/UserManagementView";

// The route guard only runs on navigation; this sends the user back to sign in when the session ends while a
// settings page is open.
const SettingsRouter = function () {
    const navigate = useRouterNavigate();
    const { data: state, error } = useAutheliaState();

    useEffect(() => {
        if (error || (state && state.authentication_level < AuthenticationLevel.OneFactor)) {
            navigate(IndexRoute);
        }
    }, [state, error, navigate]);

    return (
        <SettingsLayout>
            {/* Remounting the page on a user change drops what it holds for the previous user, such as generated
                recovery codes, including those from a request still in flight. */}
            <Outlet key={state?.username} />
        </SettingsLayout>
    );
};

export function UserManagementRouteView() {
    return (
        <AdminElevationGate>
            <UserManagementView />
        </AdminElevationGate>
    );
}

export function GroupManagementRouteView() {
    return (
        <AdminElevationGate>
            <GroupManagementView />
        </AdminElevationGate>
    );
}

export { ExternalIdentityView, SecurityView, SettingsView, TwoFactorAuthenticationView };

export default SettingsRouter;
