// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderHook, waitFor } from "@testing-library/react";

import { useAllGroupsGET } from "@hooks/GroupManagement";
import { getAllGroups } from "@services/GroupManagement";
import { createQueryWrapper } from "@utils/Testing";

vi.mock("@services/GroupManagement", () => ({
    getAllGroups: vi.fn().mockResolvedValue(["admins"]),
}));

beforeEach(() => {
    vi.clearAllMocks();
});

it("fetches all groups", async () => {
    const { result } = renderHook(() => useAllGroupsGET(), { wrapper: createQueryWrapper() });

    await waitFor(() => expect(result.current.data).toEqual(["admins"]));
    expect(getAllGroups).toHaveBeenCalledTimes(1);
});

it("does not fetch while disabled", async () => {
    renderHook(() => useAllGroupsGET(false), { wrapper: createQueryWrapper() });

    await Promise.resolve();

    expect(getAllGroups).not.toHaveBeenCalled();
});
