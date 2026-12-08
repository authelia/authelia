// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import CompletionView from "@views/ConsentPortal/CompletionView";

export const Route = createFileRoute("/consent/completion")({
    component: CompletionView,
});
