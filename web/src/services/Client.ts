// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import axios, { AxiosResponse } from "axios";

import { CSRFHeaderName } from "@constants/constants";
import { ServiceResponse, WarningResponse, hasServiceError, toData } from "@services/Api";
import { ErrorCode } from "@services/ErrorCode";
import { ServiceError } from "@services/ServiceError";
import { getCSRFCookieName } from "@utils/Configuration";

axios.defaults.xsrfCookieName = getCSRFCookieName();
axios.defaults.xsrfHeaderName = CSRFHeaderName;

export interface WarningResult {
    warning?: ErrorCode;
}

export async function PutWithOptionalResponse<T = undefined>(
    path: string,
    body?: any,
    signal?: AbortSignal,
): Promise<T | undefined> {
    const res = await axios.put<ServiceResponse<T>>(path, body, { signal });

    if (res.status !== 200 || hasServiceError(res).errored) {
        const { code, message } = hasServiceError(res);

        throw new ServiceError(`Failed PUT to ${path}. Code: ${res.status}. Message: ${message}`, res.status, code);
    }

    return toData<T>(res);
}

export async function PostWithOptionalResponse<T = undefined>(
    path: string,
    body?: any,
    signal?: AbortSignal,
): Promise<T | undefined> {
    const res = await axios.post<ServiceResponse<T>>(path, body, { signal });

    if ((res.status !== 200 && res.status !== 201) || hasServiceError(res).errored) {
        const { code, message } = hasServiceError(res);

        throw new ServiceError(`Failed POST to ${path}. Code: ${res.status}. Message: ${message}`, res.status, code);
    }

    return toData<T>(res);
}

export async function PatchWithOptionalResponse<T = undefined>(
    path: string,
    body?: any,
    signal?: AbortSignal,
): Promise<T | undefined> {
    const res = await axios.patch<ServiceResponse<T>>(path, body, { signal });

    if (res.status !== 200 || hasServiceError(res).errored) {
        const { code, message } = hasServiceError(res);

        throw new ServiceError(`Failed PATCH to ${path}. Code: ${res.status}. Message: ${message}`, res.status, code);
    }

    return toData<T>(res);
}

export async function DeleteWithOptionalResponse<T = undefined>(
    path: string,
    body?: any,
    signal?: AbortSignal,
): Promise<T | undefined> {
    const res = await axios.delete<ServiceResponse<T>>(path, { data: body, signal });

    if (res.status !== 200 || hasServiceError(res).errored) {
        const { code, message } = hasServiceError(res);

        throw new ServiceError(`Failed DELETE to ${path}. Code: ${res.status}. Message: ${message}`, res.status, code);
    }

    return toData<T>(res);
}

export async function PostWithWarning(path: string, body?: unknown, signal?: AbortSignal): Promise<WarningResult> {
    const res = await axios.post<ServiceResponse<undefined> | WarningResponse>(path, body, { signal });

    return toWarningResult("POST", path, res, [200, 201, 207]);
}

export async function DeleteWithWarning(path: string, body?: unknown, signal?: AbortSignal): Promise<WarningResult> {
    const res = await axios.delete<ServiceResponse<undefined> | WarningResponse>(path, { data: body, signal });

    return toWarningResult("DELETE", path, res, [200, 207]);
}

function toWarningResult(
    method: string,
    path: string,
    res: AxiosResponse<ServiceResponse<undefined> | WarningResponse>,
    statuses: number[],
): WarningResult {
    const { code, errored, message } = hasServiceError(res as AxiosResponse<ServiceResponse<undefined>>);

    if (!statuses.includes(res.status) || errored) {
        throw new ServiceError(
            `Failed ${method} to ${path}. Code: ${res.status}. Message: ${message}`,
            res.status,
            code,
        );
    }

    return res.status === 207 && "code" in res.data ? { warning: res.data.code } : {};
}

export async function Post<T>(path: string, body?: any, signal?: AbortSignal) {
    const res = await PostWithOptionalResponse<T>(path, body, signal);

    if (!res) {
        throw new Error("unexpected type of response");
    }

    return res;
}

export async function Put<T>(path: string, body?: any, signal?: AbortSignal) {
    const res = await PutWithOptionalResponse<T>(path, body, signal);

    if (!res) {
        throw new Error("unexpected type of response");
    }

    return res;
}

export async function Get<T = undefined>(path: string, signal?: AbortSignal): Promise<T> {
    const res = await axios.get<ServiceResponse<T>>(path, { signal });

    const { code, errored } = hasServiceError(res);

    if (res.status !== 200 || errored) {
        throw new ServiceError(`Failed GET from ${path}. Code: ${res.status}.`, res.status, code);
    }

    const d = toData<T>(res);

    if (!d) {
        throw new Error("unexpected type of response");
    }

    return d;
}

export async function GetWithOptionalData<T = undefined>(path: string, signal?: AbortSignal): Promise<null | T> {
    const res = await axios.get<ServiceResponse<T>>(path, { signal });

    const { code, errored } = hasServiceError(res);

    if (res.status !== 200 || errored) {
        throw new ServiceError(`Failed GET from ${path}. Code: ${res.status}.`, res.status, code);
    }

    const d = toData<T>(res);

    if (d === null) {
        return null;
    }

    if (!d) {
        throw new Error("unexpected type of response");
    }

    return d;
}
