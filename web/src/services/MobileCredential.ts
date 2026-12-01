// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import axios from "axios";

import {
    AuthenticationOKResponse,
    MobileCredentialRegistrationPath,
    MobileCredentialSignInPath,
    MobileCredentialSignInStatusPath,
    MobileCredentialsPath,
    validateStatusAuthentication,
} from "@services/Api";
import {
    DeleteWithOptionalResponse,
    Get,
    GetWithOptionalData,
    Post,
    PostWithOptionalResponse,
    Put,
} from "@services/Client";

const officialAppIdentity = "com.authelia.mobile";

export interface MobileCredentialSignInBody {
    targetURL?: string;
    flowID?: string;
    flow?: string;
    subflow?: string;
    userCode?: string;
}

export type MobileCredentialNonceMode = "none" | "number" | "pictures";

export interface MobileCredentialChallenge {
    nonce_mode?: MobileCredentialNonceMode;
    number: string;
    nonce_length: number;
    pictures?: number[];
    expires_at: number;
}

export type MobileCredentialChallengeState = "denied" | "expired" | "pending" | "rejected";

export interface MobileCredentialSignInStatus {
    state?: MobileCredentialChallengeState;
    redirect?: string;
}

export interface MobileCredentialRegistrationStart {
    qr: string;
    expires_at: number;
}

export interface MobileCredentialRegistrationDevice {
    platform: string;
    model: string;
    name: string;
}

export type MobileCredentialRegistrationStatus =
    | {
          state: "confirm_number";
          number: string;
          nonce_length: number;
          device: MobileCredentialRegistrationDevice;
          expires_at: number;
      }
    | { state: "expired" }
    | { state: "failed" }
    | { state: "registered"; id?: number }
    | { state: "waiting"; expires_at: number };

export interface MobileCredential {
    id: number;
    created_at: string;
    last_used_at?: string;
    name: string;
    model: string;
    platform: string;
    attestation_format: string;
    attestation_identity?: string;
    attestation_detail?: string;
    nonce_mode?: MobileCredentialNonceMode;
}

export type MobileCredentialAttestationStatus =
    { kind: "none" } | { kind: "official" } | { kind: "verified"; identity: string };

export async function initiateMobileCredentialSignIn(body: MobileCredentialSignInBody, signal?: AbortSignal) {
    return Post<MobileCredentialChallenge>(MobileCredentialSignInPath, body, signal);
}

export async function getMobileCredentialSignInStatus(body: MobileCredentialSignInBody, signal?: AbortSignal) {
    return PostWithOptionalResponse<MobileCredentialSignInStatus>(MobileCredentialSignInStatusPath, body, signal);
}

export async function startMobileCredentialRegistration(signal?: AbortSignal) {
    return Put<MobileCredentialRegistrationStart>(MobileCredentialRegistrationPath, undefined, signal);
}

export async function getMobileCredentialRegistration(signal?: AbortSignal) {
    return Get<MobileCredentialRegistrationStatus>(MobileCredentialRegistrationPath, signal);
}

export async function cancelMobileCredentialRegistration(signal?: AbortSignal) {
    return DeleteWithOptionalResponse(MobileCredentialRegistrationPath, undefined, signal);
}

export async function getMobileCredentials(): Promise<MobileCredential[]> {
    const res = await GetWithOptionalData<MobileCredential[] | null>(MobileCredentialsPath);

    return res ?? [];
}

export async function updateMobileCredential(id: number, name: string) {
    return axios<AuthenticationOKResponse>({
        data: { name },
        method: "PUT",
        url: `${MobileCredentialsPath}/${id}`,
        validateStatus: validateStatusAuthentication,
    });
}

export async function updateMobileCredentialNonceMode(id: number, mode: MobileCredentialNonceMode) {
    return axios<AuthenticationOKResponse>({
        data: { nonce_mode: mode },
        method: "PUT",
        url: `${MobileCredentialsPath}/${id}`,
        validateStatus: validateStatusAuthentication,
    });
}

export async function deleteMobileCredential(id: number) {
    return axios<AuthenticationOKResponse>({
        method: "DELETE",
        url: `${MobileCredentialsPath}/${id}`,
        validateStatus: validateStatusAuthentication,
    });
}

export function mobileCredentialAttestationStatus(
    device: Pick<MobileCredential, "attestation_format" | "attestation_identity">,
): MobileCredentialAttestationStatus {
    const identity = device.attestation_identity;

    if (device.attestation_format === "none" || !identity) {
        return { kind: "none" };
    }

    const separator = identity.indexOf(".");
    const bundle = separator > 0 ? identity.slice(separator + 1) : "";

    if (
        (device.attestation_format === "android-key" && identity === officialAppIdentity) ||
        (device.attestation_format === "apple-appattest" && bundle === officialAppIdentity)
    ) {
        return { kind: "official" };
    }

    return { identity, kind: "verified" };
}
