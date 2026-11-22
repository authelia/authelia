// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { AxiosError, AxiosResponse } from "axios";

import { setAdminElevationHandler } from "@services/AdminSessionElevation";
import { DeleteWithOptionalResponse, Get, PostWithOptionalResponse } from "@services/Client";
import { deleteGroup, getAllGroups, postNewGroup } from "@services/GroupManagement";

vi.mock("@services/Api", () => ({
    AdminGroupRestPath: "/api/admin/groups",
    AdminSessionElevationPath: "/api/admin/session/elevation",
}));

vi.mock("@services/Client", () => ({
    DeleteWithOptionalResponse: vi.fn(),
    Get: vi.fn(),
    PostWithOptionalResponse: vi.fn(),
}));

beforeEach(() => {
    vi.clearAllMocks();
});

it("gets all groups", async () => {
    vi.mocked(Get).mockResolvedValue(["admins", "dev"]);

    await expect(getAllGroups()).resolves.toEqual(["admins", "dev"]);
    expect(Get).toHaveBeenCalledWith("/api/admin/groups");
});

it("posts a new group", async () => {
    await postNewGroup({ name: "dev" });

    expect(PostWithOptionalResponse).toHaveBeenCalledWith("/api/admin/groups", { name: "dev" });
});

it("deletes a group", async () => {
    await deleteGroup("dev");

    expect(DeleteWithOptionalResponse).toHaveBeenCalledWith("/api/admin/groups/dev");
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
    it("deletes the group at the encoded path", async () => {
        await deleteGroup(name);

        expect(DeleteWithOptionalResponse).toHaveBeenCalledWith(`/api/admin/groups/${encoded}`);
    });
});

it("retries a group request once after the elevation is obtained", async () => {
    const handler = vi.fn().mockResolvedValue(true);
    setAdminElevationHandler(handler);
    vi.mocked(PostWithOptionalResponse)
        .mockRejectedValueOnce(
            new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
                data: { data: { admin_elevation: true }, status: "KO" },
                status: 403,
            } as AxiosResponse),
        )
        .mockResolvedValueOnce(undefined);

    await postNewGroup({ name: "dev" });

    expect(handler).toHaveBeenCalledTimes(1);
    expect(PostWithOptionalResponse).toHaveBeenCalledTimes(2);
    expect(PostWithOptionalResponse).toHaveBeenNthCalledWith(2, "/api/admin/groups", { name: "dev" });

    setAdminElevationHandler(undefined);
});
