// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { renderToString } from "react-dom/server";

import { type ColumnDef, DataTable } from "@components/DataTable/DataTable";

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({ createErrorNotification: vi.fn() }),
}));

vi.mock("@hooks/State", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return { useAutheliaState: () => mockQueryResult({ username: "john" }) };
});

interface Row {
    username: string;
}

const columns: ColumnDef<Row>[] = [{ field: "username", header: "Username", size: 100, value: (row) => row.username }];

afterEach(() => {
    vi.unstubAllGlobals();
});

it("estimates the header width from the text length when there is no document", () => {
    vi.stubGlobal("document", undefined);

    const html = renderToString(
        <DataTable
            columns={columns}
            emptyText="No rows"
            getRowId={(row) => row.username}
            id="server"
            rowClassPrefix="row-"
            rows={[{ username: "bob" }]}
        />,
    );

    expect(html).toContain("Username");
    expect(html).toContain("width:126px");
});
