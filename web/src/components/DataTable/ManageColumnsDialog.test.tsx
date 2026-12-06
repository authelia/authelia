// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useState } from "react";

import { type ColumnOrderState, useTable } from "@tanstack/react-table";
import { fireEvent, render, screen } from "@testing-library/react";

import { dataTableFeatures } from "@components/DataTable/features";
import { ManageColumnsDialog } from "@components/DataTable/ManageColumnsDialog";

interface Row {
    a: string;
    b: string;
    c: string;
}

const data: Row[] = [{ a: "a1", b: "b1", c: "c1" }];

function Harness({ initialOrder = ["a", "b", "c"] }: Readonly<{ initialOrder?: string[] }>) {
    const [columnOrder, setColumnOrder] = useState<ColumnOrderState>(initialOrder);
    const [columnVisibility, setColumnVisibility] = useState<Record<string, boolean>>({});

    const table = useTable({
        columns: ["a", "b", "c"].map((id) => ({
            accessorFn: (row: Row) => row[id as keyof Row],
            enableHiding: id !== "c",
            id,
            meta: { display: (row: Row) => row[id as keyof Row], kind: "string" as const },
        })),
        data,
        features: dataTableFeatures,
        onColumnOrderChange: (updater) =>
            setColumnOrder((previous) => (typeof updater === "function" ? updater(previous) : updater)),
        onColumnVisibilityChange: (updater) =>
            setColumnVisibility((previous) => (typeof updater === "function" ? updater(previous) : updater)),
        state: { columnOrder, columnVisibility },
    });

    return (
        <div>
            <div data-testid="order">{columnOrder.join(",")}</div>
            <div data-testid="visible">
                {table
                    .getVisibleLeafColumns()
                    .map((column) => column.id)
                    .join(",")}
            </div>
            <ManageColumnsDialog
                columnOrder={columnOrder}
                id="manage"
                labels={{ a: "Alpha", b: "Beta" }}
                onOpenChange={() => undefined}
                open
                table={table}
            />
        </div>
    );
}

function dialogOrder(): string[] {
    return screen
        .getAllByRole("checkbox")
        .map((box) => box.getAttribute("id")!.replace("manage-", "").replace("-visible", ""));
}

it("lists the columns with their labels and falls back to the field name", () => {
    render(<Harness />);

    expect(screen.getByText("Alpha")).toBeInTheDocument();
    expect(screen.getByText("Beta")).toBeInTheDocument();
    expect(screen.getByText("c")).toBeInTheDocument();
});

it("toggles column visibility and disables the checkbox of a column that cannot be hidden", () => {
    render(<Harness />);

    fireEvent.click(screen.getByRole("checkbox", { name: "Alpha" }));

    expect(screen.getByTestId("visible")).toHaveTextContent("b,c");
    expect(screen.getByRole("checkbox", { name: "c" })).toBeDisabled();

    fireEvent.click(screen.getByRole("checkbox", { name: "Alpha" }));

    expect(screen.getByTestId("visible")).toHaveTextContent("a,b,c");
});

it("moves a column up and down and disables the outermost moves", () => {
    render(<Harness />);

    const up = screen.getAllByRole("button", { name: "Move Up" });
    const down = screen.getAllByRole("button", { name: "Move Down" });

    expect(up[0]).toBeDisabled();
    expect(down[2]).toBeDisabled();

    fireEvent.click(down[0]);

    expect(screen.getByTestId("order")).toHaveTextContent("b,a,c");

    fireEvent.click(screen.getAllByRole("button", { name: "Move Up" })[2]);

    expect(screen.getByTestId("order")).toHaveTextContent("b,c,a");
    expect(dialogOrder()).toEqual(["b", "c", "a"]);
});

it("skips an entry of the order that is not a column", () => {
    render(<Harness initialOrder={["a", "zzz", "b", "c"]} />);

    expect(screen.getAllByRole("checkbox")).toHaveLength(3);
});

it("moves a column past an entry of the order that is not a column", () => {
    render(<Harness initialOrder={["a", "zzz", "b", "c"]} />);

    fireEvent.click(screen.getAllByRole("button", { name: "Move Down" })[0]);

    expect(screen.getByTestId("order")).toHaveTextContent("b,a,c");
    expect(dialogOrder()).toEqual(["b", "a", "c"]);
    expect(screen.getAllByRole("button", { name: "Move Down" })[2]).toBeDisabled();
});

it("does not move a column past either end", () => {
    render(<Harness initialOrder={["a"]} />);

    expect(screen.getByRole("button", { name: "Move Up" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Move Down" })).toBeDisabled();
});
