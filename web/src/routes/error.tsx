// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import ErrorView from "@views/Error/ErrorView";

export const Route = createFileRoute("/error")({
    component: ErrorView,
});
