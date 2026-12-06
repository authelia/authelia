// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, renderHook } from "@testing-library/react";

import { clearTableState, storageKey, useTableState } from "@components/DataTable/useTableState";
import { useAutheliaState } from "@hooks/State";

vi.mock("@hooks/State", () => ({
    useAutheliaState: vi.fn(),
}));

const columns = [{ field: "a" }, { field: "b", hidden: true }, { field: "c" }];
const initialSort = [{ desc: false, id: "a" }];

function setUser(username: string | undefined) {
    const fetchState = vi.fn();

    vi.mocked(useAutheliaState).mockReturnValue([
        username === undefined ? undefined : { username },
        fetchState,
        false,
        undefined,
    ] as any);

    return fetchState;
}

function storedKeys(): string[] {
    return Object.keys(window.localStorage.getAll()).filter((key) => key.startsWith("datatable:"));
}

function render() {
    return renderHook(() => useTableState("t", columns, initialSort, 25));
}

function defaults() {
    return {
        columnFilters: [],
        columnOrder: ["a", "b", "c"],
        columnSizing: {},
        columnVisibility: { a: true, b: false, c: true },
        globalFilter: "",
        pageSize: 25,
        sorting: initialSort,
    };
}

beforeEach(() => {
    window.localStorage.clear();
    setUser("john");
});

afterEach(() => {
    vi.clearAllMocks();
    vi.unstubAllGlobals();
});

it("returns the defaults and fetches the state when nothing is stored", () => {
    const fetchState = setUser("john");

    const { result } = render();

    expect(result.current.state).toEqual(defaults());
    expect(fetchState).toHaveBeenCalled();
});

it.each([
    ["corrupt JSON", "{not json"],
    ["a string", JSON.stringify("text")],
    ["an array", JSON.stringify([1, 2])],
    ["null", "null"],
])("falls back to the defaults when the stored value is %s", (_name, raw) => {
    window.localStorage.setItem(storageKey("t", "john"), raw);

    const { result } = render();

    expect(result.current.state).toEqual(defaults());
});

it("falls back per field when stored fields have the wrong types", () => {
    window.localStorage.setItem(
        storageKey("t", "john"),
        JSON.stringify({
            columnFilters: "x",
            columnOrder: "a",
            columnSizing: [1],
            columnVisibility: "no",
            globalFilter: 5,
            pageSize: "big",
            sorting: [{ id: 1 }],
        }),
    );

    const { result } = render();

    expect(result.current.state).toEqual(defaults());
});

it.each([[2.5], [-10], [30], ["50"]])("rejects the stored page size %s that is not an allowed option", (size) => {
    window.localStorage.setItem(storageKey("t", "john"), JSON.stringify({ pageSize: size }));

    expect(render().result.current.state.pageSize).toBe(25);
});

it("prunes unknown columns, invalid values and restores missing columns", () => {
    window.localStorage.setItem(
        storageKey("t", "john"),
        JSON.stringify({
            columnOrder: ["c", "zzz", 4, "a"],
            columnSizing: { a: 120, c: "wide", zzz: 5 },
            columnVisibility: { a: false, b: "yes", zzz: true },
            pageSize: 50,
            sorting: [{ desc: true, id: "c" }],
        }),
    );

    const { result } = render();

    expect(result.current.state).toEqual({
        ...defaults(),
        columnOrder: ["c", "a", "b"],
        columnSizing: { a: 120 },
        columnVisibility: { a: false, b: false, c: true },
        pageSize: 50,
        sorting: [{ desc: true, id: "c" }],
    });
});

it("ignores stored filters and does not persist them", () => {
    window.localStorage.setItem(
        storageKey("t", "john"),
        JSON.stringify({ columnFilters: [{ id: "a", value: "x" }], globalFilter: "alice@example.com" }),
    );

    const { result } = render();

    expect(result.current.state.columnFilters).toEqual([]);
    expect(result.current.state.globalFilter).toBe("");

    act(() => {
        result.current.update((previous) => ({
            ...previous,
            columnFilters: [{ id: "a", value: "x" }],
            globalFilter: "bob@example.com",
            pageSize: 10,
        }));
    });

    const stored = JSON.parse(window.localStorage.getItem(storageKey("t", "john"))!);

    expect(stored.pageSize).toBe(10);
    expect(stored).not.toHaveProperty("columnFilters");
    expect(stored).not.toHaveProperty("globalFilter");
    expect(result.current.state.globalFilter).toBe("bob@example.com");

    act(() => {
        result.current.reset();
    });

    expect(result.current.state.globalFilter).toBe("");
    expect(result.current.state.columnFilters).toEqual([]);
});

it("scopes the key by user", () => {
    const { result } = render();

    act(() => {
        result.current.update((previous) => ({ ...previous, pageSize: 10 }));
    });

    expect(storedKeys()).toEqual([storageKey("t", "john")]);
    expect(storageKey("t", "john")).not.toBe(storageKey("t", "jane"));
    expect(storageKey("t", "a:b")).toBe("datatable:a%3Ab:t:v3");

    setUser("jane");

    expect(render().result.current.state.pageSize).toBe(25);
});

it("does not persist or read storage while the user is unknown", () => {
    window.localStorage.setItem(storageKey("t", "john"), JSON.stringify({ pageSize: 10 }));
    setUser(undefined);

    const { result } = render();

    expect(result.current.state.pageSize).toBe(25);

    act(() => {
        result.current.update((previous) => ({ ...previous, pageSize: 50 }));
    });

    expect(result.current.state.pageSize).toBe(50);
    expect(storedKeys()).toEqual([storageKey("t", "john")]);
});

it("does not persist for an empty username", () => {
    setUser("");

    const { result } = render();

    act(() => {
        result.current.update((previous) => ({ ...previous, pageSize: 50 }));
    });

    expect(storedKeys()).toEqual([]);
});

it("loads the stored state once the user becomes known and keeps in-memory filters", () => {
    window.localStorage.setItem(storageKey("t", "john"), JSON.stringify({ pageSize: 10 }));
    setUser(undefined);

    const { rerender, result } = render();

    act(() => {
        result.current.update((previous) => ({ ...previous, globalFilter: "abc" }));
    });

    setUser("john");
    rerender();

    expect(result.current.state.pageSize).toBe(10);
    expect(result.current.state.globalFilter).toBe("abc");
});

it("resets the in-memory filters and loads the new state when the user changes", () => {
    window.localStorage.setItem(storageKey("t", "jane"), JSON.stringify({ pageSize: 50 }));

    const { rerender, result } = render();

    act(() => {
        result.current.update((previous) => ({
            ...previous,
            columnFilters: [{ id: "a", value: "x" }],
            globalFilter: "alice@example.com",
        }));
    });

    setUser("jane");
    rerender();

    expect(result.current.state.pageSize).toBe(50);
    expect(result.current.state.globalFilter).toBe("");
    expect(result.current.state.columnFilters).toEqual([]);
});

it("clears every datatable key and nothing else", () => {
    window.localStorage.setItem("datatable:old:v2", "{}");
    window.localStorage.setItem(storageKey("t", "john"), "{}");
    window.localStorage.setItem("other", "keep");

    clearTableState();

    expect(storedKeys()).toEqual([]);
    expect(window.localStorage.getItem("other")).toBe("keep");
});

it.each([
    ["missing", null],
    [
        "throwing",
        {
            get length(): number {
                throw new DOMException("denied", "SecurityError");
            },
        },
    ],
])("does not throw when local storage is %s", (_, storage) => {
    vi.stubGlobal("localStorage", storage);

    expect(() => clearTableState()).not.toThrow();
});

it("keeps the updated state when the browser rejects the write", () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const setItem = vi.spyOn(window.localStorage, "setItem").mockImplementation(() => {
        throw new DOMException("The quota has been exceeded.", "QuotaExceededError");
    });

    const { result } = render();

    act(() => {
        result.current.update((previous) => ({ ...previous, pageSize: 50 }));
    });

    expect(setItem).toHaveBeenCalled();
    expect(result.current.state.pageSize).toBe(50);

    setItem.mockRestore();
});
