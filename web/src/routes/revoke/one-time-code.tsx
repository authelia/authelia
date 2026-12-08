// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import RevokeOneTimeCodeView from "@views/Revoke/RevokeOneTimeCodeView";

export const Route = createFileRoute("/revoke/one-time-code")({
    component: RevokeOneTimeCodeView,
});
