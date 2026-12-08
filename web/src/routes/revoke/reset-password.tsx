// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import RevokeResetPasswordTokenView from "@views/Revoke/RevokeResetPasswordTokenView";

export const Route = createFileRoute("/revoke/reset-password")({
    component: RevokeResetPasswordTokenView,
});
