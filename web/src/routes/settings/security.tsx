// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import SecurityView from "@views/Settings/Security/SecurityView";

export const Route = createFileRoute("/settings/security")({
    component: SecurityView,
});
