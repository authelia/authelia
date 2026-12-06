// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import axios, { isAxiosError } from "axios";

import {
    AdminSessionElevationPath,
    ErrorResponse,
    OKResponse,
    ServiceResponse,
    validateStatusOneTimeCode,
} from "@services/Api";
import { DeleteWithOptionalResponse, Get, PostWithOptionalResponse } from "@services/Client";
import { ReauthenticationMethod } from "@services/UserSessionElevation";

export interface AdminSessionElevation {
    elevated: boolean;
    expires: number;
    second_factor: boolean;
    has_second_factor: boolean;
    require_reauthentication: boolean;
    reauthentication_methods: ReauthenticationMethod[];
}

export interface AdminSessionElevationGenerateData {
    delete_id: string;
}

export interface AdminElevationForbidden {
    admin_elevation: boolean;
    first_factor: boolean;
    second_factor: boolean;
    reauthentication: boolean;
}

export type AdminSessionElevationVerifyResult = "invalid" | "ok" | "reauthentication" | "second_factor";

type AdminElevationHandler = () => Promise<boolean>;

/**
 * AdminElevationFailedError is thrown by the elevation handler when the administrator session elevation could not be
 * obtained because of an error that has already been notified.
 */
export class AdminElevationFailedError extends Error {
    constructor() {
        super("The administrator session elevation could not be obtained");
        this.name = "AdminElevationFailedError";
    }
}

let elevationHandler: AdminElevationHandler | undefined;

export async function getAdminSessionElevation() {
    return Get<AdminSessionElevation>(AdminSessionElevationPath);
}

export async function generateAdminSessionElevation() {
    return PostWithOptionalResponse<AdminSessionElevationGenerateData>(AdminSessionElevationPath);
}

export async function verifyAdminSessionElevation(otc: string): Promise<AdminSessionElevationVerifyResult> {
    const res = await axios<ErrorResponse | OKResponse | ServiceResponse<AdminElevationForbidden>>({
        data: { otc },
        method: "PUT",
        url: AdminSessionElevationPath,
        validateStatus: validateStatusOneTimeCode,
    });

    if (res.status === 200 && res.data.status === "OK") return "ok";

    const forbidden = res.status === 403 && "data" in res.data ? res.data.data : undefined;

    if (forbidden?.reauthentication) return "reauthentication";
    if (forbidden?.second_factor) return "second_factor";

    return "invalid";
}

export async function deleteAdminSessionElevation() {
    await DeleteWithOptionalResponse(AdminSessionElevationPath);
}

export function getAdminElevationForbidden(err: unknown): AdminElevationForbidden | undefined {
    if (!isAxiosError<{ data?: AdminElevationForbidden }>(err) || err.response?.status !== 403) return undefined;

    return err.response.data?.data;
}

export function isAdminElevationRequired(err: unknown) {
    const forbidden = getAdminElevationForbidden(err);

    return Boolean(forbidden?.admin_elevation || forbidden?.reauthentication || forbidden?.second_factor);
}

export function setAdminElevationHandler(handler: AdminElevationHandler | undefined) {
    elevationHandler = handler;
}

export async function withAdminElevation<T>(request: () => Promise<T>): Promise<T> {
    try {
        return await request();
    } catch (err) {
        if (!elevationHandler || !isAdminElevationRequired(err)) throw err;

        if (!(await elevationHandler())) throw err;

        return request();
    }
}
