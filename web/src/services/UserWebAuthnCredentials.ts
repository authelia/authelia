// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { WebAuthnCredential } from "@models/WebAuthn";
import { WebAuthnCredentialsPath } from "@services/Api";
import { Get } from "@services/Client";

export async function getUserWebAuthnCredentials(): Promise<WebAuthnCredential[]> {
    return Get<WebAuthnCredential[]>(WebAuthnCredentialsPath);
}
