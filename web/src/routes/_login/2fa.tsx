// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import { SecondFactorView } from "@views/LoginPortal/LoginPortal";

export const Route = createFileRoute("/_login/2fa")({
    component: SecondFactorView,
});
