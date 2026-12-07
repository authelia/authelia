// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import { OpenIDConnectDecisionView } from "@views/ConsentPortal/ConsentPortal";

export const Route = createFileRoute("/consent/openid/decision")({
    component: OpenIDConnectDecisionView,
});
