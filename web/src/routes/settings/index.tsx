// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import SettingsView from "@views/Settings/SettingsView";

export const Route = createFileRoute("/settings/")({
    component: SettingsView,
});
