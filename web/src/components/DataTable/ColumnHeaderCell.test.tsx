// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useState } from "react";

import {
    type ColumnFiltersState,
    type ColumnOrderState,
    type ColumnSizingState,
    type SortingState,
    useTable,
} from "@tanstack/react-table";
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
    maxSize?: number;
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
    maxSize = Number.MAX_SAFE_INTEGER,
    onManage = () => undefined,
}: Readonly<HarnessProps>) {
    const [columnOrder, setColumnOrder] = useState<ColumnOrderState>(["a", "b", "c"]);
    const [sorting, setSorting] = useState<SortingState>(initialSorting);
    const [columnVisibility, setColumnVisibility] = useState<Record<string, boolean>>({});
    const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>(initialFilters);
    const [columnSizing, setColumnSizing] = useState<ColumnSizingState>({});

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
            maxSize,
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
        onColumnSizingChange: (updater) =>
            setColumnSizing((previous) => (typeof updater === "function" ? updater(previous) : updater)),
        onColumnVisibilityChange: (updater) =>
            setColumnVisibility((previous) => (typeof updater === "function" ? updater(previous) : updater)),
        onSortingChange: (updater) =>
            setSorting((previous) => (typeof updater === "function" ? updater(previous) : updater)),
        state: { columnFilters, columnOrder, columnSizing, columnVisibility, sorting },
    });

    return (
        <div>
            <div data-testid="order">{columnOrder.join(",")}</div>
            <div data-testid="sizing">{JSON.stringify(columnSizing)}</div>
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

it("exposes the sort direction as a text alternative", () => {
    render(<Harness />);

    expect(screen.queryByRole("img")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "A" }));

    expect(screen.getByRole("button", { name: "A Sorted ascending" })).toBeInTheDocument();
    expect(screen.getByRole("img", { name: "Sorted ascending" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "A Sorted ascending" }));

    expect(screen.getByRole("button", { name: "A Sorted descending" })).toBeInTheDocument();
    expect(screen.getByRole("img", { name: "Sorted descending" })).toBeInTheDocument();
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

it("exposes the resize handle as a focusable separator with the current width", () => {
    render(<Harness />);

    const [handle] = screen.getAllByRole("separator", { name: "Resize column" });

    expect(handle).toHaveAttribute("tabindex", "0");
    expect(handle).toHaveAttribute("aria-orientation", "vertical");
    expect(handle).toHaveAttribute("aria-valuenow", "150");
    expect(handle).toHaveAttribute("aria-valuemin", "20");
});

it("resizes the column with the arrow keys and respects the minimum width", () => {
    render(<Harness />);

    const [handle] = screen.getAllByRole("separator", { name: "Resize column" });

    fireEvent.keyDown(handle, { key: "ArrowRight" });

    expect(screen.getByTestId("sizing")).toHaveTextContent('{"a":160}');

    fireEvent.keyDown(handle, { key: "ArrowLeft" });
    fireEvent.keyDown(handle, { key: "ArrowLeft" });

    expect(screen.getByTestId("sizing")).toHaveTextContent('{"a":140}');

    for (let index = 0; index < 20; index++) {
        fireEvent.keyDown(handle, { key: "ArrowLeft" });
    }

    expect(screen.getByTestId("sizing")).toHaveTextContent('{"a":20}');
    expect(handle).toHaveAttribute("aria-valuenow", "20");
});

it("exposes the maximum width of the resize handle", () => {
    render(<Harness maxSize={200} />);

    const [handle] = screen.getAllByRole("separator", { name: "Resize column" });

    expect(handle).toHaveAttribute("aria-valuemax", "200");
});

it("resizes the column with the arrow keys and respects the maximum width", () => {
    render(<Harness maxSize={170} />);

    const [handle] = screen.getAllByRole("separator", { name: "Resize column" });

    for (let index = 0; index < 5; index++) {
        fireEvent.keyDown(handle, { key: "ArrowRight" });
    }

    expect(screen.getByTestId("sizing")).toHaveTextContent('{"a":170}');
    expect(handle).toHaveAttribute("aria-valuenow", "170");
});

it("ignores keys other than the horizontal arrows on the resize handle", () => {
    render(<Harness />);

    fireEvent.keyDown(screen.getAllByRole("separator", { name: "Resize column" })[0], { key: "Enter" });

    expect(screen.getByTestId("sizing")).toHaveTextContent("{}");
});

it("separates the menu sections with plain separators", async () => {
    render(<Harness />);

    openMenu("a");
    await screen.findByText("Manage Columns");

    expect(document.querySelectorAll('[data-slot="separator"]')).toHaveLength(2);
    expect(document.querySelector('[data-slot="dropdown-menu-separator"]')).toBeNull();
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
