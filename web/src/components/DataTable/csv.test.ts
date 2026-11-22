// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { downloadCsv, escapeCsvValue, toCsv } from "@components/DataTable/csv";

interface Row {
    name: string;
    note: string;
}

const columns = [
    { header: "Name", value: (row: Row) => row.name },
    { header: "Note", value: (row: Row) => row.note },
];

describe("escapeCsvValue", () => {
    it.each([
        { expected: "'=1+1", name: "prefixes a leading equals sign", value: "=1+1" },
        { expected: "'+61 2 9999 9999", name: "prefixes a leading plus sign", value: "+61 2 9999 9999" },
        { expected: "'-5", name: "prefixes a leading minus sign", value: "-5" },
        { expected: "'@SUM(A1)", name: "prefixes a leading at sign", value: "@SUM(A1)" },
        { expected: '"\'\tcmd"', name: "prefixes and quotes a leading tab", value: "\tcmd" },
        { expected: '"\'\rcmd"', name: "prefixes and quotes a leading carriage return", value: "\rcmd" },
        { expected: "'a=b+c-d@e", name: "prefixes a value with trigger characters in the middle", value: "a=b+c-d@e" },
        { expected: '"\'=1,2"', name: "prefixes then quotes a value with a comma", value: "=1,2" },
        { expected: '"\'=A1""x"', name: "prefixes then quotes and doubles quotes", value: '=A1"x' },
        { expected: "", name: "leaves an empty string alone", value: "" },
        { expected: "'plain", name: "prefixes a plain value", value: "plain" },
        { expected: '"\'say ""hi"""', name: "doubles embedded quotes", value: 'say "hi"' },
        { expected: '"\'a,b"', name: "quotes an embedded comma", value: "a,b" },
        { expected: '"\'line1\nline2"', name: "quotes an embedded line feed", value: "line1\nline2" },
        { expected: '"\'line1\r\nline2"', name: "quotes an embedded CRLF", value: "line1\r\nline2" },
        { expected: '"\'a\tb"', name: "quotes an embedded tab", value: "a\tb" },
    ])("$name", ({ expected, value }) => {
        expect(escapeCsvValue(value)).toBe(expected);
    });
});

describe("toCsv", () => {
    it.each([
        {
            expected: "'Name,'Note\r\n'Alice,'ok\r\n'Bob,'fine",
            name: "joins rows with CRLF",
            rows: [
                { name: "Alice", note: "ok" },
                { name: "Bob", note: "fine" },
            ],
        },
        {
            expected: '\'Name,\'Note\r\n"\'Doe, John","\'said ""hello""\nagain"',
            name: "escapes commas, quotes and line feeds in rows",
            rows: [{ name: "Doe, John", note: 'said "hello"\nagain' }],
        },
        {
            expected: "'Name,'Note\r\n,",
            name: "keeps empty cells empty",
            rows: [{ name: "", note: "" }],
        },
        {
            expected: "'Name,'Note\r\n'=cmd,'-5",
            name: "hardens every cell",
            rows: [{ name: "=cmd", note: "-5" }],
        },
        { expected: "'Name,'Note", name: "produces the header line only for no rows", rows: [] as Row[] },
    ])("$name", ({ expected, rows }) => {
        expect(toCsv(columns, rows)).toBe(expected);
    });

    it("prefixes the header", () => {
        expect(toCsv([{ header: "=Name", value: (row: Row) => row.name }], [])).toBe("'=Name");
        expect(toCsv([{ header: "Name", value: (row: Row) => row.name }], [])).toBe("'Name");
        expect(toCsv([{ header: "", value: (row: Row) => row.name }], [])).toBe("");
    });
});

describe("downloadCsv", () => {
    afterEach(() => {
        vi.unstubAllGlobals();
        vi.restoreAllMocks();
    });

    it("creates an object URL, clicks one anchor, removes it and revokes the URL", () => {
        const createObjectURL = vi.fn(() => "blob:mock-url");
        const revokeObjectURL = vi.fn();

        vi.stubGlobal("URL", { createObjectURL, revokeObjectURL });

        const clicked: HTMLAnchorElement[] = [];

        vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
            clicked.push(this);
            expect(document.body.contains(this)).toBe(true);
        });

        downloadCsv("export.csv", "a,b\r\n1,2");

        const blob = (createObjectURL.mock.calls[0] as unknown as [Blob])[0];

        expect(createObjectURL).toHaveBeenCalledTimes(1);
        expect(blob.type).toBe("text/csv;charset=utf-8;");
        expect(clicked).toHaveLength(1);
        expect(clicked[0].download).toBe("export.csv");
        expect(clicked[0].href).toBe("blob:mock-url");
        expect(document.body.contains(clicked[0])).toBe(false);
        expect(revokeObjectURL).toHaveBeenCalledExactlyOnceWith("blob:mock-url");
    });
});
