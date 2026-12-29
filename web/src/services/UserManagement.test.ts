// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { AxiosError, AxiosResponse } from "axios";

import { setAdminElevationHandler } from "@services/AdminSessionElevation";
import {
    DeleteWithWarning,
    Get,
    PatchWithOptionalResponse,
    PostWithOptionalResponse,
    PostWithWarning,
} from "@services/Client";
import {
    deleteUser,
    getAllUserInfo,
    getUserAttributeMetadata,
    patchChangeUser,
    postChangePasswordForUser,
    postChangePasswordForUserLogoutEverywhere,
    postNewUser,
    postSendResetPasswordEmailForUser,
    postSignOutUser,
} from "@services/UserManagement";

vi.mock("@services/Api", () => ({
    AdminChangePasswordRestSubPath: "/password/change",
    AdminSendResetPasswordEmailRestSubPath: "/password/reset",
    AdminSessionElevationPath: "/api/admin/session/elevation",
    AdminSignOutRestSubPath: "/sessions/logout",
    AdminUserAttributeMetadataPath: "/api/admin/user-fields",
    AdminUserRestPath: "/api/admin/users",
}));

vi.mock("@services/Client", () => ({
    DeleteWithWarning: vi.fn(),
    Get: vi.fn(),
    PatchWithOptionalResponse: vi.fn(),
    PostWithOptionalResponse: vi.fn(),
    PostWithWarning: vi.fn(),
}));

function forbidden(data: unknown) {
    return new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
        data,
        status: 403,
    } as AxiosResponse);
}

beforeEach(() => {
    vi.clearAllMocks();
    setAdminElevationHandler(undefined);
});

it("gets the user attribute metadata", async () => {
    const body = { required_attributes: ["username"], supported_attributes: { username: { type: "text" } } };
    vi.mocked(Get).mockResolvedValue(body);

    await expect(getUserAttributeMetadata()).resolves.toEqual(body);
    expect(Get).toHaveBeenCalledWith("/api/admin/user-fields");
});

it("gets all users", async () => {
    const users = [{ username: "john" }];
    vi.mocked(Get).mockResolvedValue(users);

    await expect(getAllUserInfo()).resolves.toEqual(users);
    expect(Get).toHaveBeenCalledWith("/api/admin/users");
});

it("patches a user with the update mask as a query parameter", async () => {
    await patchChangeUser("john", { display_name: "John", mail: ["john@example.com"] }, ["display_name", "mail"]);

    expect(PatchWithOptionalResponse).toHaveBeenCalledWith("/api/admin/users/john?update_mask=display_name%2Cmail", {
        display_name: "John",
        mail: ["john@example.com"],
    });
});

it("keeps a non-empty password in the patch body", async () => {
    await patchChangeUser("john", { password: "secret" }, ["password"]);

    expect(PatchWithOptionalResponse).toHaveBeenCalledWith("/api/admin/users/john?update_mask=password", {
        password: "secret",
    });
});

it("posts a new user", async () => {
    const user = { password: "secret", username: "jane" };
    vi.mocked(PostWithWarning).mockResolvedValue({});

    await expect(postNewUser(user)).resolves.toEqual({});

    expect(PostWithWarning).toHaveBeenCalledWith("/api/admin/users", user);
});

it("returns the warning of a partially created user", async () => {
    vi.mocked(PostWithWarning).mockResolvedValue({ warning: "user_create_incomplete" });

    await expect(postNewUser({ password: "secret", username: "jane" })).resolves.toEqual({
        warning: "user_create_incomplete",
    });
});

it("deletes a user", async () => {
    vi.mocked(DeleteWithWarning).mockResolvedValue({});

    await expect(deleteUser("jane")).resolves.toEqual({});

    expect(DeleteWithWarning).toHaveBeenCalledWith("/api/admin/users/jane");
});

it("returns the warning of a partially deleted user", async () => {
    vi.mocked(DeleteWithWarning).mockResolvedValue({ warning: "user_delete_incomplete" });

    await expect(deleteUser("jane")).resolves.toEqual({ warning: "user_delete_incomplete" });
});

it("changes a user password", async () => {
    vi.mocked(PostWithWarning).mockResolvedValue({});

    await expect(postChangePasswordForUser("jane", "secret")).resolves.toEqual({});

    expect(PostWithWarning).toHaveBeenCalledWith("/api/admin/users/jane/password/change", {
        password: "secret",
    });
});

it("returns the warning of a password change which could not sign the user out", async () => {
    vi.mocked(PostWithWarning).mockResolvedValue({ warning: "user_password_change_logout_incomplete" });

    await expect(postChangePasswordForUser("jane", "secret")).resolves.toEqual({
        warning: "user_password_change_logout_incomplete",
    });
});

it("changes a user password and signs them out everywhere", async () => {
    vi.mocked(PostWithWarning).mockResolvedValue({ warning: "user_password_change_logout_incomplete" });

    await expect(postChangePasswordForUserLogoutEverywhere("jane", "secret")).resolves.toEqual({
        warning: "user_password_change_logout_incomplete",
    });

    expect(PostWithWarning).toHaveBeenCalledWith("/api/admin/users/jane/password/change", {
        logout_everywhere: true,
        password: "secret",
    });
});

it.each([true, false])("signs a user out with everywhere %s", async (everywhere) => {
    vi.mocked(PostWithWarning).mockResolvedValue({ warning: "user_logout_incomplete" });

    await expect(postSignOutUser("a/b", everywhere)).resolves.toEqual({ warning: "user_logout_incomplete" });

    expect(PostWithWarning).toHaveBeenCalledWith("/api/admin/users/a%2Fb/sessions/logout", {
        logout_everywhere: everywhere,
    });
});

it("sends a password reset email", async () => {
    await postSendResetPasswordEmailForUser("jane");

    expect(PostWithOptionalResponse).toHaveBeenCalledWith("/api/admin/users/jane/password/reset");
});

const pathCases = [
    { encoded: "a%23b", name: "a#b" },
    { encoded: "a%3Fb", name: "a?b" },
    { encoded: "a%2Fb", name: "a/b" },
    { encoded: "a%25b", name: "a%b" },
    { encoded: "a%20b", name: "a b" },
    { encoded: "..", name: ".." },
];

describe.each(pathCases)("with the name $name", ({ encoded, name }) => {
    it("patches the user at the encoded path", async () => {
        await patchChangeUser(name, { display_name: "X" }, ["display_name", "mail"]);

        expect(PatchWithOptionalResponse).toHaveBeenCalledWith(
            `/api/admin/users/${encoded}?update_mask=display_name%2Cmail`,
            { display_name: "X" },
        );
    });

    it("deletes the user at the encoded path", async () => {
        await deleteUser(name);

        expect(DeleteWithWarning).toHaveBeenCalledWith(`/api/admin/users/${encoded}`);
    });

    it("changes the password at the encoded path", async () => {
        await postChangePasswordForUser(name, "secret");

        expect(PostWithWarning).toHaveBeenCalledWith(`/api/admin/users/${encoded}/password/change`, {
            password: "secret",
        });
    });

    it("sends the reset email at the encoded path", async () => {
        await postSendResetPasswordEmailForUser(name);

        expect(PostWithOptionalResponse).toHaveBeenCalledWith(`/api/admin/users/${encoded}/password/reset`);
    });
});

it("encodes characters in the update mask", async () => {
    await patchChangeUser("john", { display_name: "X" }, ["a&b", "c#d"]);

    expect(PatchWithOptionalResponse).toHaveBeenCalledWith("/api/admin/users/john?update_mask=a%26b%2Cc%23d", {
        display_name: "X",
    });
});

describe("admin elevation", () => {
    const user = { password: "secret", username: "jane" };

    const retryCases = [
        { body: { data: { admin_elevation: true }, status: "KO" }, name: "admin_elevation" },
        { body: { data: { reauthentication: true }, status: "KO" }, name: "reauthentication" },
    ];

    for (const tc of retryCases) {
        it(`sends a POST that receives ${tc.name} exactly twice with an identical body`, async () => {
            const handler = vi.fn().mockResolvedValue(true);
            setAdminElevationHandler(handler);
            vi.mocked(PostWithWarning)
                .mockRejectedValueOnce(forbidden(tc.body))
                .mockResolvedValueOnce({ warning: "user_create_incomplete" });

            await expect(postNewUser(user)).resolves.toEqual({ warning: "user_create_incomplete" });

            expect(handler).toHaveBeenCalledTimes(1);
            expect(PostWithWarning).toHaveBeenCalledTimes(2);
            expect(PostWithWarning).toHaveBeenNthCalledWith(1, "/api/admin/users", user);
            expect(PostWithWarning).toHaveBeenNthCalledWith(2, "/api/admin/users", user);
        });
    }

    it("retries at the encoded path", async () => {
        setAdminElevationHandler(vi.fn().mockResolvedValue(true));
        vi.mocked(PatchWithOptionalResponse)
            .mockRejectedValueOnce(forbidden({ data: { admin_elevation: true }, status: "KO" }))
            .mockResolvedValueOnce(undefined);

        await patchChangeUser("a/b", { display_name: "X" }, ["display_name"]);

        expect(PatchWithOptionalResponse).toHaveBeenCalledTimes(2);
        expect(PatchWithOptionalResponse).toHaveBeenNthCalledWith(
            2,
            "/api/admin/users/a%2Fb?update_mask=display_name",
            { display_name: "X" },
        );
    });

    it("rejects without a second request when the elevation is cancelled", async () => {
        setAdminElevationHandler(vi.fn().mockResolvedValue(false));
        const err = forbidden({ data: { admin_elevation: true }, status: "KO" });
        vi.mocked(PostWithWarning).mockRejectedValue(err);

        await expect(postNewUser(user)).rejects.toBe(err);
        expect(PostWithWarning).toHaveBeenCalledTimes(1);
    });

    it("does not retry a second 403", async () => {
        const handler = vi.fn().mockResolvedValue(true);
        setAdminElevationHandler(handler);
        const second = forbidden({ data: { admin_elevation: true }, status: "KO" });
        vi.mocked(DeleteWithWarning)
            .mockRejectedValueOnce(forbidden({ data: { admin_elevation: true }, status: "KO" }))
            .mockRejectedValueOnce(second);

        await expect(deleteUser("jane")).rejects.toBe(second);
        expect(handler).toHaveBeenCalledTimes(1);
        expect(DeleteWithWarning).toHaveBeenCalledTimes(2);
    });

    it("retries a DELETE after the elevation and returns its warning", async () => {
        const handler = vi.fn().mockResolvedValue(true);
        setAdminElevationHandler(handler);
        vi.mocked(DeleteWithWarning)
            .mockRejectedValueOnce(forbidden({ data: { admin_elevation: true }, status: "KO" }))
            .mockResolvedValueOnce({ warning: "user_delete_incomplete" });

        await expect(deleteUser("jane")).resolves.toEqual({ warning: "user_delete_incomplete" });
        expect(handler).toHaveBeenCalledTimes(1);
        expect(DeleteWithWarning).toHaveBeenCalledTimes(2);
    });

    const passCases = [
        {
            client: PostWithOptionalResponse,
            code: "user_self_reset_forbidden",
            name: "passes user_self_reset_forbidden to the caller with no prompt and no retry",
            request: () => postSendResetPasswordEmailForUser("jane"),
        },
        {
            client: PostWithWarning,
            code: "user_self_password_change_forbidden",
            name: "passes user_self_password_change_forbidden to the caller with no prompt and no retry",
            request: () => postChangePasswordForUser("jane", "secret"),
        },
    ];

    for (const tc of passCases) {
        it(tc.name, async () => {
            const handler = vi.fn();
            setAdminElevationHandler(handler);
            const err = forbidden({ code: tc.code, message: "Forbidden", status: "KO" });
            vi.mocked(tc.client).mockRejectedValue(err);

            await expect(tc.request()).rejects.toBe(err);
            expect(handler).not.toHaveBeenCalled();
            expect(tc.client).toHaveBeenCalledTimes(1);
        });
    }
});
