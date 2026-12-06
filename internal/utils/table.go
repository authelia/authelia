// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"fmt"
	"io"
	"strings"
	"unicode"

	"golang.org/x/text/width"
)

// RenderTable renders headers and rows as a bordered, fixed-width text table. Cell widths are measured in terminal columns, rows
// longer than the headers extend the table with blank headers, rows shorter than the headers are padded with blank
// cells, and any non-printable rune in a header or cell is replaced with a question mark.
func RenderTable(w io.Writer, headers []string, rows [][]string) error {
	columns := len(headers)

	for _, r := range rows {
		columns = max(columns, len(r))
	}

	headers = normalizeTableCells(headers, columns)

	normalized := make([][]string, len(rows))

	for i, r := range rows {
		normalized[i] = normalizeTableCells(r, columns)
	}

	widths := make([]int, columns)

	for _, r := range append([][]string{headers}, normalized...) {
		for i, cell := range r {
			widths[i] = max(widths[i], displayWidth(cell))
		}
	}

	sep := func() string {
		var sb strings.Builder

		sb.WriteString("+")

		for _, w := range widths {
			sb.WriteString(strings.Repeat("-", w+2))
			sb.WriteString("+")
		}

		return sb.String()
	}

	row := func(cells []string) string {
		var sb strings.Builder

		sb.WriteString("|")

		for i, cell := range cells {
			sb.WriteString(" ")
			sb.WriteString(cell)
			sb.WriteString(strings.Repeat(" ", widths[i]-displayWidth(cell)+1))
			sb.WriteString("|")
		}

		return sb.String()
	}

	line := sep()

	for _, s := range []string{line, row(headers), line} {
		if _, err := fmt.Fprintln(w, s); err != nil {
			return err
		}
	}

	for _, r := range normalized {
		if _, err := fmt.Fprintln(w, row(r)); err != nil {
			return err
		}
	}

	_, err := fmt.Fprintln(w, line)

	return err
}

func normalizeTableCells(cells []string, columns int) []string {
	out := make([]string, columns)

	for i, cell := range cells {
		out[i] = strings.Map(func(r rune) rune {
			if unicode.IsPrint(r) {
				return r
			}

			return '?'
		}, cell)
	}

	return out
}

func displayWidth(value string) (columns int) {
	for _, r := range value {
		switch {
		case unicode.In(r, unicode.Mn, unicode.Me):
			continue
		case width.LookupRune(r).Kind() == width.EastAsianWide, width.LookupRune(r).Kind() == width.EastAsianFullwidth:
			columns += 2
		default:
			columns++
		}
	}

	return columns
}
