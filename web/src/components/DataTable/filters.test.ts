// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { type Row } from "@tanstack/react-table";

import { columnFilterFn, globalFilterFn, isFilterValueEmpty } from "@components/DataTable/filters";

function makeRow(value: unknown, display?: (row: unknown) => string, hasColumn = true): Row<any, any> {
    return {
        getValue: () => value,
        original: { value },
        table: {
            getColumn: () => (hasColumn ? { columnDef: { meta: display ? { display } : undefined } } : undefined),
        },
    } as unknown as Row<any, any>;
}

function run(row: Row<any, any>, filter: unknown): boolean {
    return columnFilterFn(row, "col", filter, () => undefined);
}

function runGlobal(row: Row<any, any>, filter: unknown): boolean {
    return globalFilterFn(row, "col", filter, () => undefined);
}

describe("isFilterValueEmpty", () => {
    const testCases = [
        { expected: true, name: "undefined", value: undefined },
        { expected: true, name: "empty date range", value: { from: null, mode: "dateRange", to: null } },
        { expected: false, name: "date range from", value: { from: 1, mode: "dateRange", to: null } },
        { expected: false, name: "date range to", value: { from: null, mode: "dateRange", to: 1 } },
        { expected: true, name: "empty values", value: { mode: "values", values: [] } },
        { expected: false, name: "values", value: { mode: "values", values: ["a"] } },
    ];

    for (const tc of testCases) {
        it(tc.name, () => {
            expect(isFilterValueEmpty(tc.value)).toBe(tc.expected);
        });
    }
});

describe("columnFilterFn", () => {
    const from = new Date(2026, 0, 10).getTime();
    const to = new Date(2026, 0, 12, 23, 59, 59, 999).getTime();

    const testCases = [
        { expected: false, filter: { from: null, mode: "dateRange", to: null }, name: "null value", value: null },
        { expected: true, filter: { from: null, mode: "dateRange", to: null }, name: "no bounds", value: from },
        { expected: true, filter: { from, mode: "dateRange", to }, name: "from boundary inclusive", value: from },
        { expected: false, filter: { from, mode: "dateRange", to }, name: "just before from", value: from - 1 },
        { expected: true, filter: { from, mode: "dateRange", to }, name: "to boundary inclusive", value: to },
        { expected: false, filter: { from, mode: "dateRange", to }, name: "just after to", value: to + 1 },
        { expected: true, filter: { from: null, mode: "dateRange", to }, name: "only to", value: from },
        { expected: true, filter: { from, mode: "dateRange", to: null }, name: "only from", value: to },
        { expected: true, filter: { mode: "values", values: ["a"] }, name: "values match", value: "a" },
        { expected: false, filter: { mode: "values", values: ["a"] }, name: "values no match", value: "b" },
        { expected: false, filter: { mode: "values", values: ["a"] }, name: "values nullish", value: null },
        {
            expected: true,
            filter: { mode: "values", values: [""] },
            name: "values nullish empty selected",
            value: undefined,
        },
    ];

    for (const tc of testCases) {
        it(tc.name, () => {
            expect(run(makeRow(tc.value), tc.filter)).toBe(tc.expected);
        });
    }

    it("treats the local end of day as inside the To date in a non UTC zone", () => {
        const eveningLocal = new Date(2026, 0, 12, 20, 0).getTime();

        expect(run(makeRow(eveningLocal), { from: null, mode: "dateRange", to })).toBe(true);
    });

    it("sets autoRemove to isFilterValueEmpty", () => {
        expect(columnFilterFn.autoRemove).toBe(isFilterValueEmpty);
    });
});

describe("globalFilterFn", () => {
    const testCases = [
        { expected: true, filter: undefined, name: "empty search", row: makeRow("x") },
        { expected: true, filter: "  ", name: "blank search", row: makeRow("x") },
        { expected: true, filter: " ALI ", name: "case insensitive trimmed", row: makeRow("alice") },
        { expected: false, filter: "bob", name: "no match", row: makeRow("alice") },
        { expected: true, filter: "disp", name: "uses display meta", row: makeRow("x", () => "Display") },
        {
            expected: true,
            filter: "val",
            name: "no column falls back to value",
            row: makeRow("value", undefined, false),
        },
        { expected: false, filter: "zzz", name: "nullish value", row: makeRow(null) },
    ];

    for (const tc of testCases) {
        it(tc.name, () => {
            expect(runGlobal(tc.row, tc.filter)).toBe(tc.expected);
        });
    }
});
