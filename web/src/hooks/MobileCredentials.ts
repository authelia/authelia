// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useRemoteCall } from "@hooks/RemoteCall";
import { getMobileCredentials } from "@services/MobileCredential";

export function useMobileCredentials() {
    return useRemoteCall(getMobileCredentials);
}
