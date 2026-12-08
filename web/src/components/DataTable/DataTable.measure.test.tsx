// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { render, screen } from "@testing-library/react";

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

const columns: ColumnDef<Row>[] = [{ field: "username", header: "Username", value: (row) => row.username }];

afterEach(() => {
    vi.restoreAllMocks();
});

it("measures the header text with the canvas context when one is available", () => {
    const measureText = vi.fn(() => ({ width: 321 }) as TextMetrics);
    const context = { font: "", measureText } as unknown as CanvasRenderingContext2D;

    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(context as never);

    render(
        <DataTable
            columns={columns}
            emptyText="No rows"
            getRowId={(row) => row.username}
            id="measure"
            rowClassPrefix="row-"
            rows={[{ username: "bob" }]}
        />,
    );

    expect(measureText).toHaveBeenCalledWith("Username");
    expect(context.font).toBe("500 14px Roboto, Helvetica, Arial, sans-serif");
    expect(screen.getByText("Username")).toBeInTheDocument();
    expect(document.querySelector("col")).toHaveStyle({ width: "391px" });
});
