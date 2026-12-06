// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { type DragEvent, type KeyboardEvent, useState } from "react";

import { type Header, type RowData, type Table } from "@tanstack/react-table";
import { cn } from "cn";
import { ArrowDownNarrowWide, ArrowUpWideNarrow, MoreVertical } from "lucide-react";
import { useTranslation } from "react-i18next";

import { ColumnFilterPanel } from "@components/DataTable/ColumnFilterPanel";
import { type ColumnKind, type DataTableFeatures } from "@components/DataTable/features";
import { Button } from "@components/UI/Button";
import { Popover, PopoverContent, PopoverTrigger } from "@components/UI/Popover";
import { Separator } from "@components/UI/Separator";

interface ColumnHeaderCellProps<T extends RowData> {
    columnOrder: string[];
    header: Header<DataTableFeatures, T, unknown>;
    kind: ColumnKind;
    label: string;
    onOpenManageColumns: () => void;
    table: Table<DataTableFeatures, T>;
}

const RESIZE_STEP = 10;

function reorderColumns<T extends RowData>(
    table: Table<DataTableFeatures, T>,
    columnOrder: string[],
    sourceId: string,
    targetId: string,
): void {
    const order = [...columnOrder];
    const from = order.indexOf(sourceId);
    const to = order.indexOf(targetId);

    if (from === -1 || to === -1 || from === to) {
        return;
    }

    order.splice(from, 1);
    order.splice(to, 0, sourceId);
    table.setColumnOrder(order);
}

function ColumnHeaderCell<T extends RowData>({
    columnOrder,
    header,
    kind,
    label,
    onOpenManageColumns,
    table,
}: Readonly<ColumnHeaderCellProps<T>>) {
    const { t: translate } = useTranslation("settings");
    const [open, setOpen] = useState(false);

    const column = header.column;
    const sortState = column.getIsSorted();
    const canSort = column.getCanSort();
    const canFilter = column.getCanFilter();
    const canHide = column.getCanHide();
    const isFiltered = column.getIsFiltered();

    const handleDragStart = (event: DragEvent<HTMLDivElement>) => {
        event.dataTransfer.effectAllowed = "move";
        event.dataTransfer.setData("text/plain", column.id);
    };

    const handleDragOver = (event: DragEvent<HTMLDivElement>) => {
        event.preventDefault();
        event.dataTransfer.dropEffect = "move";
    };

    const handleDrop = (event: DragEvent<HTMLDivElement>) => {
        event.preventDefault();

        const sourceId = event.dataTransfer.getData("text/plain");

        if (sourceId) {
            reorderColumns(table, columnOrder, sourceId, column.id);
        }
    };

    const handleResizeKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
        const delta = event.key === "ArrowRight" ? RESIZE_STEP : event.key === "ArrowLeft" ? -RESIZE_STEP : 0;

        if (delta === 0) {
            return;
        }

        event.preventDefault();

        const size = Math.min(column.columnDef.maxSize!, Math.max(column.columnDef.minSize!, column.getSize() + delta));

        table.setColumnSizing((previous) => ({ ...previous, [column.id]: size }));
    };

    return (
        <>
            <div
                className="flex items-center gap-1 pr-2"
                draggable
                onDragOver={handleDragOver}
                onDragStart={handleDragStart}
                onDrop={handleDrop}
            >
                {canSort ? (
                    <button
                        className="flex items-center gap-1"
                        onClick={column.getToggleSortingHandler()}
                        type="button"
                    >
                        {label}
                        {sortState === "asc" ? (
                            <ArrowDownNarrowWide
                                aria-label={translate("Sorted ascending")}
                                className="size-3.5"
                                role="img"
                            />
                        ) : sortState === "desc" ? (
                            <ArrowUpWideNarrow
                                aria-label={translate("Sorted descending")}
                                className="size-3.5"
                                role="img"
                            />
                        ) : null}
                    </button>
                ) : (
                    label
                )}
                <Popover onOpenChange={setOpen} open={open}>
                    <PopoverTrigger
                        render={
                            <button
                                aria-label={translate("Column options")}
                                className={cn("ml-auto shrink-0 rounded p-0.5", isFiltered && "text-primary")}
                                type="button"
                            >
                                <MoreVertical className="size-3.5" />
                            </button>
                        }
                    />
                    <PopoverContent align="end" className="flex w-64 flex-col gap-2">
                        {canSort ? (
                            <>
                                <div className="flex flex-col gap-1">
                                    <Button
                                        className="w-full"
                                        onClick={() => {
                                            column.toggleSorting(false);
                                            setOpen(false);
                                        }}
                                        size="sm"
                                        variant="outline"
                                    >
                                        <span className="grid w-full grid-cols-[1fr_2fr] items-center">
                                            <ArrowDownNarrowWide className="justify-self-center" />
                                            <span className="justify-self-center">{translate("Sort Ascending")}</span>
                                        </span>
                                    </Button>
                                    <Button
                                        className="w-full"
                                        onClick={() => {
                                            column.toggleSorting(true);
                                            setOpen(false);
                                        }}
                                        size="sm"
                                        variant="outline"
                                    >
                                        <span className="grid w-full grid-cols-[1fr_2fr] items-center">
                                            <ArrowUpWideNarrow className="justify-self-center" />
                                            <span className="justify-self-center">{translate("Sort Descending")}</span>
                                        </span>
                                    </Button>
                                </div>
                                {sortState ? (
                                    <Button
                                        className="w-full"
                                        onClick={() => {
                                            column.clearSorting();
                                            setOpen(false);
                                        }}
                                        size="sm"
                                        variant="outline"
                                    >
                                        {translate("Clear Sort")}
                                    </Button>
                                ) : null}
                                <Separator />
                            </>
                        ) : null}
                        {canFilter ? (
                            <>
                                <ColumnFilterPanel column={column} kind={kind} />
                                <Separator />
                            </>
                        ) : null}
                        <Button
                            onClick={() => {
                                onOpenManageColumns();
                                setOpen(false);
                            }}
                            size="sm"
                            variant="outline"
                        >
                            {translate("Manage Columns")}
                        </Button>
                        {canHide ? (
                            <Button
                                onClick={() => {
                                    column.toggleVisibility(false);
                                    setOpen(false);
                                }}
                                size="sm"
                                variant="outline"
                            >
                                {translate("Hide Column")}
                            </Button>
                        ) : null}
                    </PopoverContent>
                </Popover>
            </div>
            {column.getCanResize() ? (
                <div
                    aria-label={translate("Resize column")}
                    aria-orientation="vertical"
                    aria-valuemax={column.columnDef.maxSize}
                    aria-valuemin={column.columnDef.minSize}
                    aria-valuenow={column.getSize()}
                    className="absolute top-0 right-0 h-full w-1 cursor-col-resize touch-none select-none hover:bg-primary/50 focus-visible:bg-primary data-[resizing]:bg-primary"
                    data-resizing={column.getIsResizing() || undefined}
                    onKeyDown={handleResizeKeyDown}
                    onMouseDown={header.getResizeHandler()}
                    onTouchStart={header.getResizeHandler()}
                    role="separator"
                    tabIndex={0}
                />
            ) : null}
        </>
    );
}

export { ColumnHeaderCell };
