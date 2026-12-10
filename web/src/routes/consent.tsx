// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import ConsentPortal from "@views/ConsentPortal/ConsentPortal";

export const Route = createFileRoute("/consent")({
    component: ConsentPortal,
});
