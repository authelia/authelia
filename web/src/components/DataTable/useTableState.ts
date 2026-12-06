// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useCallback, useEffect, useMemo, useState } from "react";

import { type ColumnFiltersState, type SortingState } from "@tanstack/react-table";

import { PAGE_SIZE_OPTIONS, PageSize } from "@constants/Pagination";
import { persistentStorage } from "@hooks/PersistentStorage";
import { useAutheliaState } from "@hooks/State";

interface PersistableColumn {
    field: string;
    hidden?: boolean;
}

interface PersistedTableState {
    columnFilters: ColumnFiltersState;
    columnOrder: string[];
    columnSizing: Record<string, number>;
    columnVisibility: Record<string, boolean>;
    globalFilter: string;
    pageSize: number;
    sorting: SortingState;
}

const storagePrefix = "datatable:";

function storageKey(id: string, username: string): string {
    return `${storagePrefix}${encodeURIComponent(username)}:${id}:v3`;
}

function clearTableState(): void {
    try {
        const keys: string[] = [];

        for (let index = 0; index < localStorage.length; index++) {
            const key = localStorage.key(index);

            if (key?.startsWith(storagePrefix)) {
                keys.push(key);
            }
        }

        for (const key of keys) {
            localStorage.removeItem(key);
        }
    } catch {
        // Storage is unavailable, so there is no table state to clear and sign out must still proceed.
    }
}

function defaultState(
    columns: PersistableColumn[],
    initialSort: SortingState,
    initialPageSize: number,
): PersistedTableState {
    const columnVisibility: Record<string, boolean> = {};

    for (const column of columns) {
        columnVisibility[column.field] = !column.hidden;
    }

    return {
        columnFilters: [],
        columnOrder: columns.map((column) => column.field),
        columnSizing: {},
        columnVisibility,
        globalFilter: "",
        pageSize: initialPageSize,
        sorting: initialSort,
    };
}

function isRecord(value: unknown): value is Record<string, unknown> {
    return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isSortingEntry(value: unknown): value is SortingState[number] {
    return isRecord(value) && typeof value.id === "string" && typeof value.desc === "boolean";
}

function knownEntries<T>(
    value: unknown,
    fields: Set<string>,
    guard: (entry: unknown) => entry is T,
): Record<string, T> | undefined {
    if (!isRecord(value)) {
        return undefined;
    }

    return Object.fromEntries(
        Object.entries(value).filter(([field, entry]) => fields.has(field) && guard(entry)),
    ) as Record<string, T>;
}

function isPageSize(value: unknown): value is PageSize {
    return PAGE_SIZE_OPTIONS.some((option) => option === value);
}

function isFiniteNumber(value: unknown): value is number {
    return typeof value === "number" && Number.isFinite(value);
}

function isBoolean(value: unknown): value is boolean {
    return typeof value === "boolean";
}

function mergeStored(
    stored: unknown,
    defaults: PersistedTableState,
    columns: PersistableColumn[],
): PersistedTableState {
    if (!isRecord(stored)) {
        return defaults;
    }

    const fields = new Set(columns.map((column) => column.field));
    const order = Array.isArray(stored.columnOrder)
        ? stored.columnOrder.filter((field): field is string => typeof field === "string" && fields.has(field))
        : [];
    const missingFromOrder = defaults.columnOrder.filter((field) => !order.includes(field));

    return {
        columnFilters: defaults.columnFilters,
        columnOrder: [...order, ...missingFromOrder],
        columnSizing: knownEntries(stored.columnSizing, fields, isFiniteNumber) ?? defaults.columnSizing,
        columnVisibility: {
            ...defaults.columnVisibility,
            ...knownEntries(stored.columnVisibility, fields, isBoolean),
        },
        globalFilter: defaults.globalFilter,
        pageSize: isPageSize(stored.pageSize) ? stored.pageSize : defaults.pageSize,
        sorting:
            Array.isArray(stored.sorting) && stored.sorting.every(isSortingEntry) ? stored.sorting : defaults.sorting,
    };
}

function loadState(
    key: string | undefined,
    columns: PersistableColumn[],
    initialSort: SortingState,
    initialPageSize: number,
): PersistedTableState {
    const defaults = defaultState(columns, initialSort, initialPageSize);

    if (!key) {
        return defaults;
    }

    return mergeStored(persistentStorage.getItem(key), defaults, columns);
}

function persistState(key: string | undefined, state: PersistedTableState): void {
    if (!key) {
        return;
    }

    try {
        persistentStorage.setItem(key, {
            columnOrder: state.columnOrder,
            columnSizing: state.columnSizing,
            columnVisibility: state.columnVisibility,
            pageSize: state.pageSize,
            sorting: state.sorting,
        });
    } catch (err) {
        console.error(err);
    }
}

function useTableState(id: string, columns: PersistableColumn[], initialSort: SortingState, initialPageSize: number) {
    const [autheliaState, fetchAutheliaState] = useAutheliaState();

    useEffect(() => {
        fetchAutheliaState();
    }, [fetchAutheliaState]);

    const username = autheliaState?.username;
    const key = username ? storageKey(id, username) : undefined;

    const [state, setState] = useState<PersistedTableState>(() =>
        loadState(key, columns, initialSort, initialPageSize),
    );
    const [loadedKey, setLoadedKey] = useState(key);

    if (key !== loadedKey) {
        setLoadedKey(key);
        setState((previous) => ({
            ...loadState(key, columns, initialSort, initialPageSize),
            ...(loadedKey === undefined
                ? { columnFilters: previous.columnFilters, globalFilter: previous.globalFilter }
                : {}),
        }));
    }

    const update = useCallback(
        (updater: (previous: PersistedTableState) => PersistedTableState) => {
            setState((previous) => {
                const next = updater(previous);

                persistState(key, next);

                return next;
            });
        },
        [key],
    );

    const reset = useCallback(() => {
        update((previous) => ({ ...previous, columnFilters: [], globalFilter: "" }));
    }, [update]);

    return useMemo(() => ({ reset, state, update }), [reset, state, update]);
}

export { clearTableState, storageKey, useTableState };
export type { PersistedTableState };
