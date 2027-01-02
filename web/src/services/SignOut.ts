// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { FlowID } from "@constants/SearchParams";
import { LogoutPath } from "@services/Api";
import { DeleteWithOptionalResponse, Get, PostWithOptionalResponse } from "@services/Client";

export type SignOutResponse =
    | {
          frontChannelLogoutURIs?: string[];
          otherDomains?: boolean;
          providerName?: string;
          redirectURL?: string;
          safeTargetURL: boolean;
      }
    | undefined;

export type SignOutBody = {
    confirmed?: boolean;
    flowID?: string;
    restoreURL?: string;
    targetURL?: string;
};

export type SignOutPending = {
    clientID?: string;
    clientName?: string;
    mismatch?: boolean;
    pending: boolean;
    providerName?: string;
    redirectHost?: string;
    returnURL?: string;
};

export async function signOut(
    targetURL: string | undefined,
    signal?: AbortSignal,
    flowID?: string,
    confirmed?: boolean,
    restoreURL?: string,
): Promise<SignOutResponse> {
    const body: SignOutBody = {};
    if (targetURL) {
        body.targetURL = targetURL;
    }

    if (flowID) {
        body.flowID = flowID;
    }

    if (confirmed) {
        body.confirmed = true;
    }

    if (restoreURL) {
        body.restoreURL = restoreURL;
    }

    return PostWithOptionalResponse<SignOutResponse>(LogoutPath, body, signal);
}

export async function getSignOutPending(flowID?: string, signal?: AbortSignal): Promise<SignOutPending> {
    return Get<SignOutPending>(flowID ? flowPath(flowID) : LogoutPath, signal);
}

export async function cancelSignOut(flowID: string, signal?: AbortSignal) {
    return DeleteWithOptionalResponse(flowPath(flowID), undefined, signal);
}

function flowPath(flowID: string) {
    return `${LogoutPath}?${new URLSearchParams({ [FlowID]: flowID }).toString()}`;
}
