// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import { requireAdministration } from "@root/router/Guards";
import AdminElevationGate from "@views/Settings/Common/AdminElevationGate";
import GroupManagementView from "@views/Settings/UserManagement/GroupManagementView";

export const Route = createFileRoute("/settings/groups")({
    beforeLoad: requireAdministration("group_management"),
    component: GroupManagementRoute,
});

function GroupManagementRoute() {
    return (
        <AdminElevationGate>
            <GroupManagementView />
        </AdminElevationGate>
    );
}
