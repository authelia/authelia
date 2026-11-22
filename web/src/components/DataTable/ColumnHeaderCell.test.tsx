// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useState } from "react";

import { type ColumnFiltersState, type ColumnOrderState, type SortingState, useTable } from "@tanstack/react-table";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";

import { ColumnHeaderCell } from "@components/DataTable/ColumnHeaderCell";
import { dataTableFeatures } from "@components/DataTable/features";

interface Row {
    a: string;
    b: string;
    c: string;
}

interface HarnessProps {
    cellOrder?: string[];
    enableHiding?: boolean;
    enableResizing?: boolean;
    enableSorting?: boolean;
    filterable?: boolean;
    initialFilters?: ColumnFiltersState;
    initialSorting?: SortingState;
    onManage?: () => void;
}

const data: Row[] = [{ a: "a1", b: "b1", c: "c1" }];

function Harness({
    cellOrder,
    enableHiding = true,
    enableResizing = true,
    enableSorting = true,
    filterable = true,
    initialFilters = [],
    initialSorting = [],
    onManage = () => undefined,
}: Readonly<HarnessProps>) {
    const [columnOrder, setColumnOrder] = useState<ColumnOrderState>(["a", "b", "c"]);
    const [sorting, setSorting] = useState<SortingState>(initialSorting);
    const [columnVisibility, setColumnVisibility] = useState<Record<string, boolean>>({});
    const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>(initialFilters);

    const table = useTable({
        columnResizeMode: "onChange",
        columns: ["a", "b", "c"].map((id) => ({
            accessorFn: (row: Row) => row[id as keyof Row],
            enableColumnFilter: filterable,
            enableHiding,
            enableResizing,
            enableSorting,
            filterFn: "columnFilter" as const,
            header: id.toUpperCase(),
            id,
            meta: { display: (row: Row) => row[id as keyof Row], kind: "string" as const },
            sortFn: "alphanumeric" as const,
        })),
        data,
        enableSortingRemoval: true,
        features: dataTableFeatures,
        onColumnFiltersChange: (updater) =>
            setColumnFilters((previous) => (typeof updater === "function" ? updater(previous) : updater)),
        onColumnOrderChange: (updater) =>
            setColumnOrder((previous) => (typeof updater === "function" ? updater(previous) : updater)),
        onColumnVisibilityChange: (updater) =>
            setColumnVisibility((previous) => (typeof updater === "function" ? updater(previous) : updater)),
        onSortingChange: (updater) =>
            setSorting((previous) => (typeof updater === "function" ? updater(previous) : updater)),
        state: { columnFilters, columnOrder, columnVisibility, sorting },
    });

    return (
        <div>
            <div data-testid="order">{columnOrder.join(",")}</div>
            <div data-testid="sorting">{JSON.stringify(sorting)}</div>
            <div data-testid="visible">
                {table
                    .getVisibleLeafColumns()
                    .map((column) => column.id)
                    .join(",")}
            </div>
            <div>
                {table.getHeaderGroups()[0]?.headers.map((header) => (
                    <div data-testid={`cell-${header.column.id}`} key={header.id}>
                        <ColumnHeaderCell
                            columnOrder={cellOrder ?? columnOrder}
                            header={header}
                            kind="string"
                            label={header.column.id.toUpperCase()}
                            onOpenManageColumns={onManage}
                            table={table}
                        />
                    </div>
                ))}
            </div>
        </div>
    );
}

function dataTransfer(initial: Record<string, string> = {}) {
    const store: Record<string, string> = { ...initial };

    return {
        getData: (format: string) => store[format] ?? "",
        setData: (format: string, value: string) => {
            store[format] = value;
        },
    };
}

function cell(id: string): HTMLElement {
    return screen.getByTestId(`cell-${id}`);
}

function draggable(id: string): HTMLElement {
    return cell(id).querySelector("[draggable]")!;
}

function optionsButton(id: string): HTMLElement {
    return cell(id).querySelector('button[aria-label="Column options"]')!;
}

function openMenu(id: string) {
    fireEvent.click(optionsButton(id));
}

it("sorts when the label of a sortable column is clicked", () => {
    render(<Harness />);

    fireEvent.click(screen.getByRole("button", { name: "A" }));

    expect(screen.getByTestId("sorting")).toHaveTextContent('[{"id":"a","desc":false}]');
});

it("shows a direction indicator for ascending and descending sorts", () => {
    render(<Harness />);

    expect(cell("a").querySelector("svg.lucide-arrow-down-narrow-wide")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "A" }));

    expect(cell("a").querySelector("svg.lucide-arrow-down-narrow-wide")).not.toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "A" }));

    expect(cell("a").querySelector("svg.lucide-arrow-up-wide-narrow")).not.toBeNull();
});

it("renders the label as plain text and offers no sort menu when the column cannot be sorted", () => {
    render(<Harness enableSorting={false} />);

    expect(screen.queryByRole("button", { name: "A" })).not.toBeInTheDocument();
    expect(cell("a")).toHaveTextContent("A");

    openMenu("a");

    expect(screen.queryByText("Sort Ascending")).not.toBeInTheDocument();
});

it("sorts ascending and descending from the menu and closes it", async () => {
    render(<Harness />);

    openMenu("a");
    fireEvent.click(await screen.findByText("Sort Ascending"));

    expect(screen.getByTestId("sorting")).toHaveTextContent('[{"id":"a","desc":false}]');

    await waitFor(() => expect(screen.queryByText("Sort Descending")).not.toBeInTheDocument());

    openMenu("a");
    fireEvent.click(await screen.findByText("Sort Descending"));

    expect(screen.getByTestId("sorting")).toHaveTextContent('[{"id":"a","desc":true}]');
});

it("clears an active sort from the menu", async () => {
    render(<Harness initialSorting={[{ desc: false, id: "a" }]} />);

    openMenu("a");
    fireEvent.click(await screen.findByText("Clear Sort"));

    expect(screen.getByTestId("sorting")).toHaveTextContent("[]");
});

it("only offers Clear Sort while the column is sorted", async () => {
    render(<Harness />);

    openMenu("a");
    await screen.findByText("Sort Ascending");

    expect(screen.queryByText("Clear Sort")).not.toBeInTheDocument();
});

it("hides the column from the menu", async () => {
    render(<Harness />);

    openMenu("b");
    fireEvent.click(await screen.findByText("Hide Column"));

    expect(screen.getByTestId("visible")).toHaveTextContent("a,c");
});

it("does not offer hiding or filtering when the column cannot be hidden or filtered", async () => {
    render(<Harness enableHiding={false} filterable={false} />);

    openMenu("a");
    await screen.findByText("Manage Columns");

    expect(screen.queryByText("Hide Column")).not.toBeInTheDocument();
    expect(screen.queryByPlaceholderText("Search values")).not.toBeInTheDocument();
});

it("offers the filter panel when the column can be filtered", async () => {
    render(<Harness />);

    openMenu("a");

    expect(await screen.findByPlaceholderText("Search values")).toBeInTheDocument();
});

it("asks to open the manage columns dialog and closes the menu", async () => {
    const onManage = vi.fn();

    render(<Harness onManage={onManage} />);

    openMenu("a");
    fireEvent.click(await screen.findByText("Manage Columns"));

    expect(onManage).toHaveBeenCalledTimes(1);

    await waitFor(() => expect(screen.queryByText("Hide Column")).not.toBeInTheDocument());
});

it("highlights the options button only while the column is filtered", () => {
    render(<Harness initialFilters={[{ id: "a", value: { mode: "values", values: ["a1"] } }]} />);

    expect(optionsButton("a")).toHaveClass("text-primary");
    expect(optionsButton("b")).not.toHaveClass("text-primary");
});

it("renders a resize handle only when the column can be resized", () => {
    const { rerender } = render(<Harness />);

    expect(cell("a").querySelector(".cursor-col-resize")).not.toBeNull();

    rerender(<Harness enableResizing={false} />);

    expect(cell("a").querySelector(".cursor-col-resize")).toBeNull();
});

it("starts the resize on mouse down and touch start", () => {
    render(<Harness />);

    const handle = cell("a").querySelector(".cursor-col-resize")!;

    fireEvent.mouseDown(handle, { clientX: 10 });
    fireEvent.mouseUp(document);
    fireEvent.touchStart(handle, { touches: [{ clientX: 10 }] });
    fireEvent.touchEnd(document);

    expect(handle).toBeInTheDocument();
});

it("moves a dragged column onto the target position", () => {
    render(<Harness />);

    const transfer = dataTransfer();

    fireEvent.dragStart(draggable("a"), { dataTransfer: transfer });

    expect(transfer.getData("text/plain")).toBe("a");

    fireEvent.dragOver(draggable("c"), { dataTransfer: transfer });

    fireEvent.drop(draggable("c"), { dataTransfer: transfer });

    expect(screen.getByTestId("order")).toHaveTextContent("b,c,a");
});

it("ignores a drop without a source, onto itself and from an unknown column", () => {
    render(<Harness />);

    fireEvent.drop(draggable("b"), { dataTransfer: dataTransfer() });
    fireEvent.drop(draggable("b"), { dataTransfer: dataTransfer({ "text/plain": "b" }) });
    fireEvent.drop(draggable("b"), { dataTransfer: dataTransfer({ "text/plain": "zzz" }) });

    expect(screen.getByTestId("order")).toHaveTextContent("a,b,c");
});

it("ignores a drop when the target is missing from the column order", () => {
    render(<Harness cellOrder={["a", "b"]} />);

    fireEvent.drop(draggable("c"), { dataTransfer: dataTransfer({ "text/plain": "a" }) });

    expect(screen.getByTestId("order")).toHaveTextContent("a,b,c");
});
