// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Pencil, Trash2 } from "lucide-react";

import { downloadCsv } from "@components/DataTable/csv";
import { type ColumnDef, DataTable, type RowAction } from "@components/DataTable/DataTable";

const mockCreateError = vi.fn();

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({ createErrorNotification: mockCreateError }),
}));

vi.mock("@components/DataTable/csv", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@components/DataTable/csv")>();

    return { ...actual, downloadCsv: vi.fn() };
});

vi.mock("@hooks/State", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return { useAutheliaState: () => mockQueryResult({ username: "john" }) };
});

interface Row {
    username: string;
    displayName: string;
}

const rows: Row[] = [
    { displayName: "Bob B", username: "bob" },
    { displayName: "Alice A", username: "alice" },
];

const columns: ColumnDef<Row>[] = [
    { field: "username", header: "Username", value: (row) => row.username },
    { field: "displayName", header: "Display Name", value: (row) => row.displayName },
    { field: "secret", header: "Secret", hidden: true, value: () => "hidden-value" },
];

const rowActions: RowAction<Row>[] = [
    { icon: <Pencil data-testid="edit-icon" />, id: () => "edit", label: "Edit", onClick: vi.fn() },
    { icon: <Trash2 data-testid="delete-icon" />, id: () => "delete", label: "Delete", onClick: vi.fn() },
];

function baseProps() {
    return {
        columns,
        emptyText: "No rows",
        getRowId: (row: Row) => row.username,
        id: "user-management-table",
        rowClassPrefix: "user-row-",
        rows,
    };
}

function manyRowsOf(count: number): Row[] {
    return Array.from({ length: count }, (_, index) => ({
        displayName: `Display ${index}`,
        username: `user${index}`,
    }));
}

function rangeText(): string {
    return document.querySelector('[data-slot="pagination-range"]')!.textContent ?? "";
}

function goToPage(page: number) {
    for (let current = 1; current < page; current++) {
        fireEvent.click(screen.getByRole("button", { name: "Next page" }));
    }
}

function getColumnOptionsButton(headerText: string): HTMLElement {
    const headerCell = screen.getByText(headerText).closest("th")!;

    return within(headerCell).getByLabelText("Column options");
}

function tableBodyRowTexts(): string[] {
    const table = document.getElementById("user-management-table")!;

    return within(table)
        .getAllByRole("row")
        .filter((row) => row.querySelector("td"))
        .map((row) => row.textContent ?? "");
}

afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    vi.useRealTimers();
    mockCreateError.mockReset();
    vi.mocked(downloadCsv).mockReset();
});

beforeEach(() => {
    window.localStorage.clear();
    vi.clearAllMocks();
});

it("renders one header cell per visible column and hides an initially-hidden column", () => {
    render(<DataTable {...baseProps()} />);

    expect(screen.getByText("Username")).toBeInTheDocument();
    expect(screen.getByText("Display Name")).toBeInTheDocument();
    expect(screen.queryByText("Secret")).not.toBeInTheDocument();
});

it("shows a hidden column once made visible via the Manage Columns dialog", async () => {
    render(<DataTable {...baseProps()} />);

    fireEvent.click(getColumnOptionsButton("Username"));
    fireEvent.click(await screen.findByText("Manage Columns"));
    fireEvent.click(await screen.findByRole("checkbox", { name: "Secret" }));

    expect(screen.getAllByText("hidden-value")).toHaveLength(rows.length);
});

it("persists column visibility changes to localStorage under the user scoped key", async () => {
    render(<DataTable {...baseProps()} />);

    fireEvent.click(getColumnOptionsButton("Username"));
    fireEvent.click(await screen.findByText("Hide Column"));

    const stored = JSON.parse(window.localStorage.getItem("datatable:john:user-management-table:v3")!);

    expect(stored.columnVisibility.username).toBe(false);
});

it("clicking a sortable header cycles sort asc -> desc -> none", () => {
    render(<DataTable {...baseProps()} />);

    expect(tableBodyRowTexts()[0]).toContain("bob");

    fireEvent.click(screen.getByText("Username"));
    expect(tableBodyRowTexts()[0]).toContain("alice");

    fireEvent.click(screen.getByText("Username"));
    expect(tableBodyRowTexts()[0]).toContain("bob");

    fireEvent.click(screen.getByText("Username"));
    expect(tableBodyRowTexts()[0]).toContain("bob");
});

it("clicking a different column's header sorts that column ascending", () => {
    render(<DataTable {...baseProps()} />);

    fireEvent.click(screen.getByText("Display Name"));

    expect(tableBodyRowTexts()[0]).toContain("Alice A");
});

it("debounces the search input, narrowing rows only after 250ms", () => {
    vi.useFakeTimers();
    render(<DataTable {...baseProps()} />);

    const input = document.getElementById("user-management-table-search")!;

    fireEvent.change(input, { target: { value: "alice" } });
    act(() => vi.advanceTimersByTime(249));
    expect(tableBodyRowTexts()).toHaveLength(2);

    act(() => vi.advanceTimersByTime(1));
    expect(tableBodyRowTexts()).toHaveLength(1);
    expect(tableBodyRowTexts()[0]).toContain("alice");

    vi.useRealTimers();
});

it("only the latest search value takes effect after rapid typing", () => {
    vi.useFakeTimers();
    render(<DataTable {...baseProps()} />);

    const input = document.getElementById("user-management-table-search")!;

    fireEvent.change(input, { target: { value: "b" } });
    act(() => vi.advanceTimersByTime(100));
    fireEvent.change(input, { target: { value: "bob" } });
    act(() => vi.advanceTimersByTime(250));

    expect(tableBodyRowTexts()).toHaveLength(1);
    expect(tableBodyRowTexts()[0]).toContain("bob");

    vi.useRealTimers();
});

it("renders row action buttons with ids derived from the row-class-prefix, row id and action id", () => {
    render(<DataTable {...baseProps()} rowActions={rowActions} />);

    expect(document.getElementById("user-row-alice-edit")).toBeInTheDocument();
    expect(document.getElementById("user-row-alice-delete")).toBeInTheDocument();
    expect(document.getElementById("user-row-bob-edit")).toBeInTheDocument();
    expect(document.getElementById("user-row-bob-delete")).toBeInTheDocument();
});

it("clicking a row action invokes its onClick with the row", () => {
    render(<DataTable {...baseProps()} rowActions={rowActions} />);

    fireEvent.click(document.getElementById("user-row-alice-edit")!);

    expect(rowActions[0].onClick).toHaveBeenCalledWith(rows[1]);
});

it("double-clicking a row calls onRowDoubleClick with that row's data", () => {
    const onRowDoubleClick = vi.fn();

    render(<DataTable {...baseProps()} onRowDoubleClick={onRowDoubleClick} />);

    fireEvent.doubleClick(screen.getByText("alice"));

    expect(onRowDoubleClick).toHaveBeenCalledWith(rows[1]);
});

it("shows the empty text when there are no rows and no filters are active", () => {
    render(<DataTable {...baseProps()} rows={[]} />);

    expect(screen.getByText("No rows")).toBeInTheDocument();
});

it("shows a loading spinner overlay when loading", () => {
    const { container } = render(<DataTable {...baseProps()} loading />);

    expect(container.querySelector('[data-slot="spinner"]')).toBeInTheDocument();
});

it("shows a filtered-empty hint with a Clear Filters action when a filter matches nothing", () => {
    vi.useFakeTimers();
    render(<DataTable {...baseProps()} />);

    const input = document.getElementById("user-management-table-search")!;

    fireEvent.change(input, { target: { value: "nobody-matches-this" } });
    act(() => vi.advanceTimersByTime(250));

    expect(screen.getByText("There are no results for the current filter(s).")).toBeInTheDocument();

    fireEvent.click(screen.getByText("Clear Filters"));

    expect(tableBodyRowTexts()).toHaveLength(2);
    expect(input).toHaveValue("");

    vi.useRealTimers();
});

it("narrows rows using a per-column values filter", async () => {
    render(<DataTable {...baseProps()} />);

    fireEvent.click(getColumnOptionsButton("Username"));

    const popover = (await screen.findByPlaceholderText("Search values")).closest(
        '[data-slot="popover-content"]',
    ) as HTMLElement;
    const checkbox = within(popover).getByRole("checkbox", { name: "bob" });

    fireEvent.click(checkbox);

    expect(tableBodyRowTexts()).toHaveLength(1);
    expect(tableBodyRowTexts()[0]).toContain("bob");
});

it("narrows the values checklist itself using the mini search field, without filtering rows", async () => {
    render(<DataTable {...baseProps()} />);

    fireEvent.click(getColumnOptionsButton("Username"));

    const search = await screen.findByPlaceholderText("Search values");
    const popover = search.closest('[data-slot="popover-content"]') as HTMLElement;

    expect(within(popover).getByText("alice")).toBeInTheDocument();
    expect(within(popover).getByText("bob")).toBeInTheDocument();

    fireEvent.change(search, { target: { value: "ali" } });

    expect(within(popover).getByText("alice")).toBeInTheDocument();
    expect(within(popover).queryByText("bob")).not.toBeInTheDocument();
    expect(tableBodyRowTexts()).toHaveLength(2);
});

it("moves a column via the Manage Columns dialog", async () => {
    render(<DataTable {...baseProps()} />);

    fireEvent.click(getColumnOptionsButton("Username"));
    fireEvent.click(await screen.findByText("Manage Columns"));
    fireEvent.click((await screen.findAllByRole("button", { name: "Move Down" }))[0]);

    const headers = within(document.getElementById("user-management-table")!)
        .getAllByRole("columnheader", { hidden: true })
        .map((header) => header.textContent);

    expect(headers[0]).toContain("Display Name");
    expect(headers[1]).toContain("Username");
});

it("only renders a bounded window of rows out of 500", () => {
    const manyRows: Row[] = Array.from({ length: 500 }, (_, index) => ({
        displayName: `Display ${index}`,
        username: `user${index}`,
    }));

    render(<DataTable {...baseProps()} initialPageSize={500} rows={manyRows} />);

    const table = document.getElementById("user-management-table")!;
    const renderedDataRows = within(table)
        .getAllByRole("row")
        .filter((row) => row.querySelector("td")?.textContent?.startsWith("user"));

    expect(renderedDataRows.length).toBeLessThan(100);
    expect(renderedDataRows.length).toBeGreaterThan(0);
});

it("keeps the page index when rows are replaced", async () => {
    const { rerender } = render(<DataTable {...baseProps()} initialPageSize={10} rows={manyRowsOf(30)} />);

    goToPage(3);
    expect(rangeText()).toBe("21-30 of 30");

    await act(async () => {
        rerender(<DataTable {...baseProps()} initialPageSize={10} rows={manyRowsOf(30)} />);
    });

    expect(rangeText()).toBe("21-30 of 30");
    expect(tableBodyRowTexts()[0]).toContain("user20");
});

it("clamps the page index when rows shrink", async () => {
    const { rerender } = render(<DataTable {...baseProps()} initialPageSize={10} rows={manyRowsOf(30)} />);

    goToPage(3);
    expect(rangeText()).toBe("21-30 of 30");

    await act(async () => {
        rerender(<DataTable {...baseProps()} initialPageSize={10} rows={manyRowsOf(12)} />);
    });

    expect(rangeText()).toBe("11-12 of 12");
    expect(tableBodyRowTexts()).toHaveLength(2);
    expect(tableBodyRowTexts()[0]).toContain("user10");
    expect(screen.getByRole("button", { name: "Next page" })).toBeDisabled();
});

it("clamps the page index to the first page when every row is removed", async () => {
    const { rerender } = render(<DataTable {...baseProps()} initialPageSize={10} rows={manyRowsOf(30)} />);

    goToPage(2);
    await act(async () => {
        rerender(<DataTable {...baseProps()} initialPageSize={10} rows={[]} />);
    });

    expect(rangeText()).toBe("0-0 of 0");
    expect(screen.getByText("No rows")).toBeInTheDocument();

    await act(async () => {
        rerender(<DataTable {...baseProps()} initialPageSize={10} rows={manyRowsOf(30)} />);
    });

    expect(rangeText()).toBe("1-10 of 30");
});

it("returns to the first page when the sort changes", () => {
    render(<DataTable {...baseProps()} initialPageSize={10} rows={manyRowsOf(30)} />);

    goToPage(2);
    expect(rangeText()).toBe("11-20 of 30");

    fireEvent.click(screen.getByText("Display Name"));

    expect(rangeText()).toBe("1-10 of 30");
});

it("returns to the first page when the search changes", () => {
    vi.useFakeTimers();
    render(<DataTable {...baseProps()} initialPageSize={10} rows={manyRowsOf(30)} />);

    goToPage(2);
    expect(rangeText()).toBe("11-20 of 30");

    fireEvent.change(document.getElementById("user-management-table-search")!, { target: { value: "user" } });
    act(() => vi.advanceTimersByTime(250));

    expect(rangeText()).toBe("1-10 of 30");

    vi.useRealTimers();
});

it("uses the latest row actions after they change", async () => {
    const { rerender } = render(<DataTable {...baseProps()} rowActions={rowActions} />);

    const onClick = vi.fn();
    const replaced: RowAction<Row>[] = [{ icon: <Pencil />, id: () => "edit", label: "Edit", onClick }];

    await act(async () => {
        rerender(<DataTable {...baseProps()} rowActions={replaced} />);
    });

    fireEvent.click(document.getElementById("user-row-alice-edit")!);

    expect(onClick).toHaveBeenCalledWith(rows[1]);
    expect(rowActions[0].onClick).not.toHaveBeenCalled();
    expect(document.getElementById("user-row-alice-delete")).not.toBeInTheDocument();
});

it("clear filters cancels a pending search", () => {
    vi.useFakeTimers();
    render(<DataTable {...baseProps()} />);

    const input = document.getElementById("user-management-table-search")!;

    fireEvent.change(input, { target: { value: "nobody-matches-this" } });
    act(() => vi.advanceTimersByTime(250));
    fireEvent.change(input, { target: { value: "another" } });
    fireEvent.click(screen.getByText("Clear Filters"));
    act(() => vi.advanceTimersByTime(500));

    expect(input).toHaveValue("");
    expect(tableBodyRowTexts()).toHaveLength(2);
});

it("shows no export button without csvFileName", () => {
    render(<DataTable {...baseProps()} />);

    expect(document.getElementById("user-management-table-export")).toBeNull();
});

it("exports the filtered rows and the visible columns in order", () => {
    const withText: ColumnDef<Row>[] = [
        {
            field: "displayName",
            header: "Display Name",
            text: (row) => `text:${row.displayName}`,
            value: (row) => row.displayName,
        },
        { field: "username", header: "Username", value: (row) => row.username },
        columns[2],
    ];

    vi.useFakeTimers();
    render(
        <DataTable
            {...baseProps()}
            columns={withText}
            csvFileName="users.csv"
            initialSort={{ direction: "asc", field: "username" }}
            rowActions={rowActions}
            rows={[...rows, { displayName: "Carol C", username: "carol" }]}
        />,
    );

    fireEvent.change(document.getElementById("user-management-table-search")!, { target: { value: " A" } });
    act(() => vi.advanceTimersByTime(250));
    fireEvent.click(document.getElementById("user-management-table-export")!);

    expect(downloadCsv).toHaveBeenCalledExactlyOnceWith(
        "users.csv",
        "'Display Name,'Username\r\n'text:Alice A,'alice\r\n'text:Bob B,'bob\r\n'text:Carol C,'carol",
    );
});

it("exports only the rows matching the filters", () => {
    vi.useFakeTimers();
    render(<DataTable {...baseProps()} csvFileName="users.csv" />);

    fireEvent.change(document.getElementById("user-management-table-search")!, { target: { value: "bob" } });
    act(() => vi.advanceTimersByTime(250));
    fireEvent.click(document.getElementById("user-management-table-export")!);

    expect(downloadCsv).toHaveBeenCalledExactlyOnceWith("users.csv", "'Username,'Display Name\r\n'bob,'Bob B");
});

it("exports the rows matching a column filter", async () => {
    render(<DataTable {...baseProps()} csvFileName="users.csv" />);

    fireEvent.click(getColumnOptionsButton("Username"));

    const popover = (await screen.findByPlaceholderText("Search values")).closest(
        '[data-slot="popover-content"]',
    ) as HTMLElement;

    fireEvent.click(within(popover).getByRole("checkbox", { name: "bob" }));
    fireEvent.click(document.getElementById("user-management-table-export")!);

    expect(downloadCsv).toHaveBeenCalledExactlyOnceWith("users.csv", "'Username,'Display Name\r\n'bob,'Bob B");
});

it("exports the rows in the current sort order rather than the input order", () => {
    render(
        <DataTable
            {...baseProps()}
            csvFileName="users.csv"
            initialSort={{ direction: "desc", field: "username" }}
            rows={[...rows].reverse()}
        />,
    );

    fireEvent.click(document.getElementById("user-management-table-export")!);

    expect(downloadCsv).toHaveBeenCalledExactlyOnceWith(
        "users.csv",
        "'Username,'Display Name\r\n'bob,'Bob B\r\n'alice,'Alice A",
    );
});

it("includes a hidden column once it is made visible", async () => {
    render(<DataTable {...baseProps()} csvFileName="users.csv" />);

    fireEvent.click(document.getElementById("user-management-table-export")!);

    expect(vi.mocked(downloadCsv).mock.calls[0][1]).toBe("'Username,'Display Name\r\n'bob,'Bob B\r\n'alice,'Alice A");

    fireEvent.click(getColumnOptionsButton("Username"));
    fireEvent.click(await screen.findByText("Manage Columns"));
    fireEvent.click(await screen.findByRole("checkbox", { name: "Secret" }));
    fireEvent.click(document.getElementById("user-management-table-export")!);

    expect(vi.mocked(downloadCsv).mock.calls[1][1]).toBe(
        "'Username,'Display Name,'Secret\r\n'bob,'Bob B,'hidden-value\r\n'alice,'Alice A,'hidden-value",
    );
});

it("uses onExportAll when provided", async () => {
    const onExportAll = vi.fn().mockResolvedValue([{ displayName: "Zed Z", username: "zed" }]);

    render(<DataTable {...baseProps()} csvFileName="users.csv" onExportAll={onExportAll} />);

    await act(async () => {
        fireEvent.click(document.getElementById("user-management-table-export")!);
    });

    expect(onExportAll).toHaveBeenCalledOnce();
    expect(downloadCsv).toHaveBeenCalledExactlyOnceWith("users.csv", "'Username,'Display Name\r\n'zed,'Zed Z");
});

it("disables the button while exporting", async () => {
    let resolve: (value: Row[]) => void = () => {};
    const onExportAll = vi.fn().mockReturnValue(
        new Promise<Row[]>((r) => {
            resolve = r;
        }),
    );

    render(<DataTable {...baseProps()} csvFileName="users.csv" onExportAll={onExportAll} />);

    const button = document.getElementById("user-management-table-export")!;

    await act(async () => {
        fireEvent.click(button);
    });

    expect(button).toBeDisabled();

    await act(async () => {
        resolve([]);
    });

    expect(button).toBeEnabled();
});

it("shows an error and re-enables the button when the export fails", async () => {
    const onExportAll = vi.fn().mockRejectedValue(new Error("boom"));

    render(<DataTable {...baseProps()} csvFileName="users.csv" onExportAll={onExportAll} />);

    await act(async () => {
        fireEvent.click(document.getElementById("user-management-table-export")!);
    });

    expect(mockCreateError).toHaveBeenCalledExactlyOnceWith("Failed to export the data");
    expect(downloadCsv).not.toHaveBeenCalled();
    expect(document.getElementById("user-management-table-export")).toBeEnabled();
});

function renderedDataRowCount(): number {
    return tableBodyRowTexts().filter((text) => text.startsWith("user")).length;
}

function renderBigTable() {
    return render(<DataTable {...baseProps()} initialPageSize={500} rows={manyRowsOf(500)} />);
}

function stubObserver() {
    type Callback = (entries: { contentRect: { height: number } }[]) => void;

    const observers: { callback: Callback; target?: Element }[] = [];

    class FakeResizeObserver {
        private readonly entry: { callback: Callback; target?: Element };

        constructor(callback: Callback) {
            this.entry = { callback };
            observers.push(this.entry);
        }

        disconnect = vi.fn();
        observe = (target: Element) => {
            this.entry.target = target;
        };
    }

    vi.stubGlobal("ResizeObserver", FakeResizeObserver);

    return () =>
        observers.find((observer) => observer.target === document.querySelector('[data-slot="table-container"]'))!
            .callback;
}

it("sizes the rendered window from the container height", () => {
    renderBigTable();

    const defaultCount = renderedDataRowCount();

    cleanup();

    vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(80);

    renderBigTable();

    expect(renderedDataRowCount()).toBeLessThan(defaultCount);
});

it("follows the observed container height and ignores empty observations", () => {
    const containerObserver = stubObserver();

    renderBigTable();

    const defaultCount = renderedDataRowCount();

    act(() => containerObserver()([{ contentRect: { height: 80 } }]));

    const resizedCount = renderedDataRowCount();

    expect(resizedCount).toBeLessThan(defaultCount);

    act(() => containerObserver()([{ contentRect: { height: 0 } }]));
    act(() => containerObserver()([]));

    expect(renderedDataRowCount()).toBe(resizedCount);
});

it("renders without ResizeObserver", () => {
    vi.stubGlobal("ResizeObserver", undefined);

    renderBigTable();

    expect(renderedDataRowCount()).toBeGreaterThan(0);
});

it("windows the rows to the scroll position", () => {
    renderBigTable();

    expect(tableBodyRowTexts()[0]).toContain("user0");

    const container = document.querySelector('[data-slot="table-container"]')!;

    fireEvent.scroll(container, { target: { scrollTop: 4000 } });

    expect(tableBodyRowTexts().find((text) => text.startsWith("user"))).toContain("user95");
    expect(document.querySelector('tr[aria-hidden="true"]')).not.toBeNull();
});

it("returns to the top of the rows when the page changes", () => {
    render(<DataTable {...baseProps()} initialPageSize={500} rows={manyRowsOf(1000)} />);

    const container = document.querySelector<HTMLElement>('[data-slot="table-container"]')!;

    fireEvent.scroll(container, { target: { scrollTop: 4000 } });

    expect(tableBodyRowTexts().find((text) => text.startsWith("user"))).toContain("user95");

    goToPage(2);

    expect(container.scrollTop).toBe(0);
    expect(tableBodyRowTexts().find((text) => text.startsWith("user"))).toContain("user500");
});

it("changes the page size from the pagination menu", async () => {
    render(<DataTable {...baseProps()} initialPageSize={25} rows={manyRowsOf(60)} />);

    expect(rangeText()).toBe("1-25 of 60");

    fireEvent.click(screen.getByRole("button", { name: /\d+ \/ page/ }));
    fireEvent.click(await screen.findByText("50 / page"));

    expect(rangeText()).toBe("1-50 of 60");
});

it("filters and sorts number and date columns by their raw values", async () => {
    const kinds: ColumnDef<Row>[] = [
        { field: "username", header: "Username", value: (row) => row.username },
        {
            field: "age",
            header: "Age",
            kind: "number",
            raw: (row) => (row.username === "bob" ? 30 : null),
            value: (row) => (row.username === "bob" ? "30" : "-"),
        },
        { field: "joined", header: "Joined", kind: "date", value: () => "-" },
    ];

    render(<DataTable {...baseProps()} columns={kinds} />);

    fireEvent.click(screen.getByText("Age"));

    expect(tableBodyRowTexts()[0]).toContain("bob");
    expect(tableBodyRowTexts()).toHaveLength(2);
});

it("labels the search input", async () => {
    render(<DataTable {...baseProps()} />);

    expect(screen.getByRole("textbox", { name: "Search" })).toHaveAttribute("id", "user-management-table-search");
});

it("marks sorted headers with aria-sort and leaves the others unset", () => {
    render(<DataTable {...baseProps()} initialSort={{ direction: "asc", field: "username" }} />);

    expect(screen.getByRole("columnheader", { name: /^Username/ })).toHaveAttribute("aria-sort", "ascending");
    expect(screen.getByRole("columnheader", { name: /^Display Name/ })).not.toHaveAttribute("aria-sort");

    fireEvent.click(screen.getByRole("button", { name: /^Username/ }));

    expect(screen.getByRole("columnheader", { name: /^Username/ })).toHaveAttribute("aria-sort", "descending");
});

it("announces loading with a busy status", () => {
    const { rerender } = render(<DataTable {...baseProps()} />);

    expect(screen.queryByRole("status")).not.toBeInTheDocument();

    rerender(<DataTable {...baseProps()} loading />);

    expect(screen.getByRole("status", { name: "Loading" })).toHaveAttribute("aria-busy", "true");
});

it("opens the Manage Columns dialog from the toolbar after every data column is hidden", async () => {
    window.localStorage.setItem(
        "datatable:john:user-management-table:v3",
        JSON.stringify({ columnVisibility: { displayName: false, secret: false, username: false } }),
    );

    render(<DataTable {...baseProps()} />);

    expect(screen.queryByText("Username")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Manage Columns" }));
    fireEvent.click(await screen.findByRole("checkbox", { name: "Username" }));

    expect(screen.getAllByText("Username").length).toBeGreaterThan(0);
});
