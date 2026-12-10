// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import { requireAdministration } from "@root/router/Guards";
import AdminElevationGate from "@views/Settings/Common/AdminElevationGate";
import UserManagementView from "@views/Settings/UserManagement/UserManagementView";

export const Route = createFileRoute("/settings/users")({
    beforeLoad: requireAdministration("user_management"),
    component: UserManagementRoute,
});

function UserManagementRoute() {
    return (
        <AdminElevationGate>
            <UserManagementView />
        </AdminElevationGate>
    );
}
