// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { type ReactNode, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";

import {
    type OnChangeFn,
    type RowData,
    type SortingState,
    type ColumnDef as TanStackColumnDef,
    type Updater,
    flexRender,
    useTable,
} from "@tanstack/react-table";
import { cn } from "cn";
import { Columns3, Download } from "lucide-react";
import { useTranslation } from "react-i18next";

import { ColumnHeaderCell } from "@components/DataTable/ColumnHeaderCell";
import { downloadCsv, toCsv } from "@components/DataTable/csv";
import { type ColumnKind, dataTableFeatures } from "@components/DataTable/features";
import { ManageColumnsDialog } from "@components/DataTable/ManageColumnsDialog";
import { TruncatedCellValue } from "@components/DataTable/TruncatedCellValue";
import { type PersistedTableState, useTableState } from "@components/DataTable/useTableState";
import { DEFAULT_ROW_HEIGHT, useVirtualRows } from "@components/DataTable/useVirtualRows";
import { Button } from "@components/UI/Button";
import { Empty, EmptyContent, EmptyTitle } from "@components/UI/Empty";
import { Input } from "@components/UI/Input";
import { Pagination } from "@components/UI/Pagination";
import { Spinner } from "@components/UI/Spinner";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@components/UI/Table";
import { useNotifications } from "@contexts/NotificationsContext";

const SEARCH_DEBOUNCE_MS = 250;
const DEFAULT_CONTAINER_HEIGHT = 400;
const DEFAULT_PAGE_SIZE = 25;
const DEFAULT_COLUMN_WIDTH = 200;
const ACTIONS_COLUMN_ID = "__actions__";
const HEADER_CHROME_WIDTH = 70;
const MIN_COLUMN_WIDTH = 60;
let headerMeasureContext: CanvasRenderingContext2D | null | undefined;

function measureHeaderTextWidth(text: string): number {
    if (headerMeasureContext === undefined) {
        headerMeasureContext =
            typeof document === "undefined" ? null : document.createElement("canvas").getContext("2d");
    }

    if (!headerMeasureContext) {
        return text.length * 7;
    }

    headerMeasureContext.font = "500 14px Roboto, Helvetica, Arial, sans-serif";

    return headerMeasureContext.measureText(text).width;
}

interface ColumnDef<T extends RowData> {
    field: string;
    filterable?: boolean;
    header: string;
    hidden?: boolean;
    kind?: ColumnKind;
    raw?: (row: T) => null | number;
    resizable?: boolean;
    size?: number;
    sortable?: boolean;
    text?: (row: T) => string;
    value: (row: T) => string;
}

interface RowAction<T extends RowData> {
    destructive?: boolean;
    id: (row: T) => string;
    label: string;
    icon: ReactNode;
    onClick: (row: T) => void;
}

interface DataTableProps<T extends RowData> {
    columns: ColumnDef<T>[];
    csvFileName?: string;
    emptyText: string;
    getRowId: (row: T) => string;
    id: string;
    initialPageSize?: number;
    initialSort?: { direction: "asc" | "desc"; field: string };
    loading?: boolean;
    onExportAll?: () => Promise<T[]>;
    onRowDoubleClick?: (row: T) => void;
    rowActions?: RowAction<T>[];
    rowClassPrefix: string;
    rows: T[];
    toolbarEnd?: ReactNode;
}

function isDefined<V>(value: undefined | V): value is V {
    return value !== undefined;
}

function ariaSort(sorted: "asc" | "desc" | false): "ascending" | "descending" | undefined {
    if (sorted === false) {
        return undefined;
    }

    return sorted === "asc" ? "ascending" : "descending";
}

function applyUpdater<S>(updater: Updater<S>, previous: S): S {
    return typeof updater === "function" ? (updater as (old: S) => S)(previous) : updater;
}

function DataTable<T extends RowData>({
    columns,
    csvFileName,
    emptyText,
    getRowId,
    id,
    initialPageSize = DEFAULT_PAGE_SIZE,
    initialSort,
    loading,
    onExportAll,
    onRowDoubleClick,
    rowActions,
    rowClassPrefix,
    rows,
    toolbarEnd,
}: Readonly<DataTableProps<T>>) {
    const { t: translate } = useTranslation("settings");
    const { createErrorNotification } = useNotifications();

    const initialSorting = useMemo<SortingState>(
        () => (initialSort ? [{ desc: initialSort.direction === "desc", id: initialSort.field }] : []),
        [initialSort],
    );

    const {
        reset: resetFilters,
        state: persisted,
        update,
    } = useTableState(id, columns, initialSorting, initialPageSize);
    const [pageIndex, setPageIndex] = useState(0);
    const [manageColumnsOpen, setManageColumnsOpen] = useState(false);
    const [searchValue, setSearchValue] = useState(persisted.globalFilter);
    const [scrollTop, setScrollTop] = useState(0);
    const [containerHeight, setContainerHeight] = useState(DEFAULT_CONTAINER_HEIGHT);
    const [rowHeight, setRowHeight] = useState(DEFAULT_ROW_HEIGHT);
    const [exporting, setExporting] = useState(false);

    const containerRef = useRef<HTMLDivElement>(null);
    const debounceRef = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

    const [syncedFilter, setSyncedFilter] = useState(persisted.globalFilter);

    if (syncedFilter !== persisted.globalFilter) {
        setSyncedFilter(persisted.globalFilter);
        setSearchValue(persisted.globalFilter);
    }

    const [resetKey, setResetKey] = useState({
        columnFilters: persisted.columnFilters,
        globalFilter: persisted.globalFilter,
        sorting: persisted.sorting,
    });

    if (
        resetKey.columnFilters !== persisted.columnFilters ||
        resetKey.globalFilter !== persisted.globalFilter ||
        resetKey.sorting !== persisted.sorting
    ) {
        setResetKey({
            columnFilters: persisted.columnFilters,
            globalFilter: persisted.globalFilter,
            sorting: persisted.sorting,
        });
        setPageIndex(0);
    }

    useEffect(
        () => () => {
            if (debounceRef.current) {
                clearTimeout(debounceRef.current);
            }
        },
        [],
    );

    useLayoutEffect(() => {
        const el = containerRef.current!;

        if (el.clientHeight > 0) {
            setContainerHeight(el.clientHeight);
        }

        if (typeof ResizeObserver === "undefined") {
            return;
        }

        const observer = new ResizeObserver((entries) => {
            const entry = entries[0];

            if (entry && entry.contentRect.height > 0) {
                setContainerHeight(entry.contentRect.height);
            }
        });

        observer.observe(el);

        return () => observer.disconnect();
    }, []);

    const measureRow = useCallback((el: HTMLTableRowElement | null) => {
        if (!el) return;

        const height = el.getBoundingClientRect().height;

        if (height > 0) {
            setRowHeight((previous) => (Math.abs(previous - height) < 0.5 ? previous : height));
        }
    }, []);

    const hasActions = Boolean(rowActions && rowActions.length > 0);
    const actionsLabel = translate("Actions");

    const columnsByField = useMemo(() => new Map(columns.map((column) => [column.field, column])), [columns]);

    const tanstackColumns = useMemo(() => {
        const dataColumns = columns.map((column): TanStackColumnDef<typeof dataTableFeatures, T> => {
            const kind = column.kind ?? "string";
            const minSize = Math.max(
                MIN_COLUMN_WIDTH,
                Math.ceil(measureHeaderTextWidth(column.header)) + HEADER_CHROME_WIDTH,
            );

            return {
                accessorFn: (row) => (kind === "string" ? column.value(row) : (column.raw?.(row) ?? null)),
                cell: ({ row }) => <TruncatedCellValue value={column.value(row.original)} />,
                enableColumnFilter: column.filterable ?? true,
                enableHiding: true,
                enableResizing: column.resizable ?? true,
                enableSorting: column.sortable ?? true,
                filterFn: "columnFilter",
                header: column.header,
                id: column.field,
                meta: { display: (row: T) => column.value(row), kind },
                minSize,
                size: Math.max(column.size ?? DEFAULT_COLUMN_WIDTH, minSize),
                sortFn: kind === "string" ? "alphanumeric" : "basic",
            };
        });

        if (!hasActions) {
            return dataColumns;
        }

        const actionsColumn: TanStackColumnDef<typeof dataTableFeatures, T> = {
            cell: ({ row }) => (
                <div className="flex justify-end gap-1">
                    {rowActions!.map((action) => (
                        <Button
                            aria-label={action.label}
                            color={action.destructive ? "destructive" : "default"}
                            id={`${rowClassPrefix}${row.id}-${action.id(row.original)}`}
                            key={action.id(row.original)}
                            onClick={() => action.onClick(row.original)}
                            size="icon-sm"
                            variant="ghost"
                        >
                            {action.icon}
                        </Button>
                    ))}
                </div>
            ),
            enableColumnFilter: false,
            enableGlobalFilter: false,
            enableHiding: false,
            enableResizing: false,
            enableSorting: false,
            header: actionsLabel,
            id: ACTIONS_COLUMN_ID,
            size: rowActions!.length * 32 + 16,
        };

        return [...dataColumns, actionsColumn];
    }, [actionsLabel, columns, hasActions, rowActions, rowClassPrefix]);

    const makeStateChange = <K extends keyof PersistedTableState>(key: K): OnChangeFn<PersistedTableState[K]> => {
        return (updater) => {
            update((previous) => ({ ...previous, [key]: applyUpdater(updater, previous[key]) }));
        };
    };

    const table = useTable({
        autoResetPageIndex: false,
        columnResizeMode: "onChange",
        columns: tanstackColumns,
        data: rows,
        enableSortingRemoval: true,
        features: dataTableFeatures,
        getRowId: (row) => getRowId(row),
        globalFilterFn: "globalSearch",
        onColumnFiltersChange: makeStateChange("columnFilters"),
        onColumnOrderChange: makeStateChange("columnOrder"),
        onColumnSizingChange: makeStateChange("columnSizing"),
        onColumnVisibilityChange: makeStateChange("columnVisibility"),
        onGlobalFilterChange: makeStateChange("globalFilter"),
        onPaginationChange: (updater) => {
            const next = applyUpdater(updater, { pageIndex, pageSize: persisted.pageSize });

            if (next.pageIndex !== pageIndex || next.pageSize !== persisted.pageSize) {
                if (containerRef.current) containerRef.current.scrollTop = 0;

                setScrollTop(0);
            }

            setPageIndex(next.pageIndex);

            if (next.pageSize !== persisted.pageSize) {
                update((previous) => ({ ...previous, pageSize: next.pageSize }));
            }
        },
        onSortingChange: makeStateChange("sorting"),
        state: {
            columnFilters: persisted.columnFilters,
            columnOrder: persisted.columnOrder,
            columnSizing: persisted.columnSizing,
            columnVisibility: persisted.columnVisibility,
            globalFilter: persisted.globalFilter,
            pagination: { pageIndex, pageSize: persisted.pageSize },
            sorting: persisted.sorting,
        },
    });

    const filteredRowCount = table.getFilteredRowModel().rows.length;
    const lastPageIndex = Math.max(0, Math.ceil(filteredRowCount / persisted.pageSize) - 1);

    if (pageIndex > lastPageIndex) {
        setPageIndex(lastPageIndex);
    }

    const pageRows = table.getRowModel().rows;

    const { bottomSpacerHeight, endIndex, startIndex, topSpacerHeight } = useVirtualRows({
        containerHeight,
        rowCount: pageRows.length,
        rowHeight,
        scrollTop,
    });

    const visibleRows = pageRows.slice(startIndex, endIndex);
    const columnCount = Math.max(table.getVisibleLeafColumns().length, 1);
    const hasActiveFilters = persisted.columnFilters.length > 0 || persisted.globalFilter.trim() !== "";
    const columnLabels = useMemo(
        () => Object.fromEntries(columns.map((column) => [column.field, column.header])),
        [columns],
    );

    const handleScroll = (event: React.UIEvent<HTMLDivElement>) => {
        setScrollTop(event.currentTarget.scrollTop);
    };

    const handleSearchChange = (value: string) => {
        setSearchValue(value);

        if (debounceRef.current) {
            clearTimeout(debounceRef.current);
        }

        debounceRef.current = setTimeout(() => table.setGlobalFilter(value), SEARCH_DEBOUNCE_MS);
    };

    const handleClearFilters = () => {
        clearTimeout(debounceRef.current);

        setSearchValue("");
        resetFilters();
    };

    const handleExport = async (fileName: string) => {
        setExporting(true);

        try {
            const exportRows = onExportAll
                ? await onExportAll()
                : table.getSortedRowModel().rows.map((row) => row.original);

            const exportColumns = table
                .getVisibleLeafColumns()
                .map((column) => columnsByField.get(column.id))
                .filter(isDefined)
                .map((column) => ({ header: column.header, value: column.text ?? column.value }));

            downloadCsv(fileName, toCsv(exportColumns, exportRows));
        } catch {
            createErrorNotification(translate("Failed to export the data"));
        } finally {
            setExporting(false);
        }
    };

    return (
        <div className="flex min-h-0 min-w-0 flex-1 flex-col gap-1" data-slot="data-table" id={id}>
            <div className="flex min-w-0 shrink-0 items-center justify-between gap-2">
                <Input
                    aria-label={translate("Search")}
                    className="h-10 min-w-0 flex-1 sm:w-[30%] sm:flex-none sm:min-w-[200px]"
                    id={`${id}-search`}
                    onChange={(event) => handleSearchChange(event.target.value)}
                    placeholder={translate("Search")}
                    value={searchValue}
                />
                <div className="flex shrink-0 items-center gap-2">
                    {csvFileName ? (
                        <Button
                            aria-label={translate("Export CSV")}
                            disabled={exporting}
                            id={`${id}-export`}
                            onClick={() => handleExport(csvFileName)}
                            size="icon"
                            variant="outline"
                        >
                            <Download />
                        </Button>
                    ) : null}
                    <Button
                        aria-label={translate("Manage Columns")}
                        id={`${id}-manage-columns`}
                        onClick={() => setManageColumnsOpen(true)}
                        size="icon"
                        variant="outline"
                    >
                        <Columns3 />
                    </Button>
                    {toolbarEnd}
                </div>
            </div>
            <div className="relative min-h-0 min-w-0 flex-1">
                <div
                    className="h-full overflow-auto rounded-md border"
                    data-slot="table-container"
                    onScroll={handleScroll}
                    ref={containerRef}
                >
                    <Table
                        className="table-fixed"
                        containerClassName="overflow-visible"
                        style={{ minWidth: table.getTotalSize() }}
                    >
                        <colgroup>
                            {table.getVisibleLeafColumns().map((column) => (
                                <col key={column.id} style={{ width: column.getSize() }} />
                            ))}
                        </colgroup>
                        <TableHeader>
                            <TableRow>
                                {table.getHeaderGroups()[0]?.headers.map((header, index, headers) => {
                                    const isActions = header.column.id === ACTIONS_COLUMN_ID;
                                    const column = columnsByField.get(header.column.id);
                                    const isLast = index === headers.length - 1;

                                    return (
                                        <TableHead
                                            aria-sort={ariaSort(header.column.getIsSorted())}
                                            className={cn("relative", isActions && "text-right", !isLast && "border-r")}
                                            key={header.id}
                                        >
                                            {column ? (
                                                <ColumnHeaderCell
                                                    columnOrder={persisted.columnOrder}
                                                    header={header}
                                                    kind={column.kind ?? "string"}
                                                    label={column.header}
                                                    onOpenManageColumns={() => setManageColumnsOpen(true)}
                                                    table={table}
                                                />
                                            ) : (
                                                translate("Actions")
                                            )}
                                        </TableHead>
                                    );
                                })}
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {pageRows.length === 0 ? (
                                <TableRow>
                                    <TableCell colSpan={columnCount}>
                                        {hasActiveFilters ? (
                                            <Empty className="border-none p-4">
                                                <EmptyTitle>
                                                    {translate("There are no results for the current filter(s).")}
                                                </EmptyTitle>
                                                <EmptyContent>
                                                    <Button onClick={handleClearFilters} size="sm" variant="outline">
                                                        {translate("Clear Filters")}
                                                    </Button>
                                                </EmptyContent>
                                            </Empty>
                                        ) : (
                                            <div className="text-center text-muted-foreground">{emptyText}</div>
                                        )}
                                    </TableCell>
                                </TableRow>
                            ) : (
                                <>
                                    {topSpacerHeight > 0 ? (
                                        <tr aria-hidden="true" style={{ height: topSpacerHeight }}>
                                            <td colSpan={columnCount} />
                                        </tr>
                                    ) : null}
                                    {visibleRows.map((row, index) => (
                                        <TableRow
                                            className={`${rowClassPrefix}${row.id}`}
                                            key={row.id}
                                            ref={index === 0 ? measureRow : undefined}
                                            onDoubleClick={() => onRowDoubleClick?.(row.original)}
                                        >
                                            {row.getVisibleCells().map((cell, index, cells) => (
                                                <TableCell
                                                    className={cn(
                                                        cell.column.id === ACTIONS_COLUMN_ID && "text-right",
                                                        index !== cells.length - 1 && "border-r",
                                                    )}
                                                    key={cell.id}
                                                >
                                                    {flexRender(cell.column.columnDef.cell, cell.getContext())}
                                                </TableCell>
                                            ))}
                                        </TableRow>
                                    ))}
                                    {bottomSpacerHeight > 0 ? (
                                        <tr aria-hidden="true" style={{ height: bottomSpacerHeight }}>
                                            <td colSpan={columnCount} />
                                        </tr>
                                    ) : null}
                                </>
                            )}
                        </TableBody>
                    </Table>
                </div>
                {loading ? (
                    <div
                        aria-busy="true"
                        aria-label={translate("Loading")}
                        className="absolute inset-0 flex items-center justify-center bg-background/60"
                        role="status"
                    >
                        <Spinner size={32} />
                    </div>
                ) : null}
            </div>
            <div className="w-full min-w-0 shrink-0">
                <Pagination
                    onPageChange={(page) => table.setPageIndex(page - 1)}
                    onPageSizeChange={(pageSize) => table.setPageSize(pageSize)}
                    page={pageIndex + 1}
                    pageSize={persisted.pageSize}
                    total={filteredRowCount}
                />
            </div>
            <ManageColumnsDialog
                columnOrder={persisted.columnOrder}
                id={`${id}-manage-columns`}
                labels={columnLabels}
                onOpenChange={setManageColumnsOpen}
                open={manageColumnsOpen}
                table={table}
            />
        </div>
    );
}

export { DataTable };
export type { ColumnDef, DataTableProps, RowAction };
