// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { Outlet } from "@tanstack/react-router";

import SettingsLayout from "@layouts/SettingsLayout";
import AdminElevationGate from "@views/Settings/Common/AdminElevationGate";
import ExternalIdentityView from "@views/Settings/ExternalIdentity/ExternalIdentityView";
import SecurityView from "@views/Settings/Security/SecurityView";
import SettingsView from "@views/Settings/SettingsView";
import TwoFactorAuthenticationView from "@views/Settings/TwoFactorAuthentication/TwoFactorAuthenticationView";
import GroupManagementView from "@views/Settings/UserManagement/GroupManagementView";
import UserManagementView from "@views/Settings/UserManagement/UserManagementView";

const SettingsRouter = function () {
    return (
        <SettingsLayout>
            <Outlet />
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
