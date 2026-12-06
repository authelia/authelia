// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderTable(t *testing.T) {
	testCases := []struct {
		Name     string
		headers  []string
		rows     [][]string
		expected string
		failAt   int
	}{
		{
			Name:    "ShouldRenderHeadersOnlyWithNoRows",
			headers: []string{"Name", "Value"},
			rows:    nil,
			expected: "" +
				"+------+-------+\n" +
				"| Name | Value |\n" +
				"+------+-------+\n" +
				"+------+-------+\n",
		},
		{
			Name:    "ShouldRenderSingleColumn",
			headers: []string{"Username"},
			rows:    [][]string{{"johndoe"}, {"harry"}},
			expected: "" +
				"+----------+\n" +
				"| Username |\n" +
				"+----------+\n" +
				"| johndoe  |\n" +
				"| harry    |\n" +
				"+----------+\n",
		},
		{
			Name:    "ShouldExpandColumnWidthToWidestCell",
			headers: []string{"A", "B"},
			rows:    [][]string{{"short", "x"}, {"a-much-longer-value", "y"}},
			expected: "" +
				"+---------------------+---+\n" +
				"| A                   | B |\n" +
				"+---------------------+---+\n" +
				"| short               | x |\n" +
				"| a-much-longer-value | y |\n" +
				"+---------------------+---+\n",
		},
		{
			Name:    "ShouldRenderNoColumnsWithEmptyHeaders",
			headers: []string{},
			rows:    nil,
			expected: "" +
				"+\n" +
				"|\n" +
				"+\n" +
				"+\n",
		},
		{
			Name:    "ShouldAlignMultibyte",
			headers: []string{"Name", "City"},
			rows:    [][]string{{"Zoë", "München"}, {"日本", "x"}},
			expected: "" +
				"+------+---------+\n" +
				"| Name | City    |\n" +
				"+------+---------+\n" +
				"| Zoë  | München |\n" +
				"| 日本 | x       |\n" +
				"+------+---------+\n",
		},
		{
			Name:    "ShouldAlignCombiningAndFullwidth",
			headers: []string{"A"},
			rows:    [][]string{{"e\u0301"}, {"\uff21\uff22"}},
			expected: "" +
				"+------+\n" +
				"| A    |\n" +
				"+------+\n" +
				"| e\u0301    |\n" +
				"| \uff21\uff22 |\n" +
				"+------+\n",
		},
		{
			Name:    "ShouldHandleRowLongerThanHeader",
			headers: []string{"A"},
			rows:    [][]string{{"1", "two", "3"}},
			expected: "" +
				"+---+-----+---+\n" +
				"| A |     |   |\n" +
				"+---+-----+---+\n" +
				"| 1 | two | 3 |\n" +
				"+---+-----+---+\n",
		},
		{
			Name:    "ShouldHandleRowShorterThanHeader",
			headers: []string{"A", "B", "C"},
			rows:    [][]string{{"1"}, {}},
			expected: "" +
				"+---+---+---+\n" +
				"| A | B | C |\n" +
				"+---+---+---+\n" +
				"| 1 |   |   |\n" +
				"|   |   |   |\n" +
				"+---+---+---+\n",
		},
		{
			Name:    "ShouldEscapeControlCharacters",
			headers: []string{"H\x1b"},
			rows:    [][]string{{"a\x1b[31mred\nline\ttab\r"}},
			expected: "" +
				"+---------------------+\n" +
				"| H?                  |\n" +
				"+---------------------+\n" +
				"| a?[31mred?line?tab? |\n" +
				"+---------------------+\n",
		},
		{
			Name:     "ShouldReturnWriterErrorOnHeader",
			headers:  []string{"A"},
			rows:     [][]string{{"1"}},
			failAt:   1,
			expected: "write error",
		},
		{
			Name:     "ShouldReturnWriterErrorOnRow",
			headers:  []string{"A"},
			rows:     [][]string{{"1"}},
			failAt:   4,
			expected: "write error",
		},
		{
			Name:     "ShouldReturnWriterErrorOnFooter",
			headers:  []string{"A"},
			rows:     [][]string{{"1"}},
			failAt:   5,
			expected: "write error",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			if tc.failAt > 0 {
				assert.EqualError(t, RenderTable(&errWriter{failAt: tc.failAt}, tc.headers, tc.rows), tc.expected)

				return
			}

			var buf bytes.Buffer

			require.NoError(t, RenderTable(&buf, tc.headers, tc.rows))
			assert.Equal(t, tc.expected, buf.String())
		})
	}
}

type errWriter struct {
	failAt int
	calls  int
}

func (w *errWriter) Write(p []byte) (n int, err error) {
	w.calls++

	if w.calls >= w.failAt {
		return 0, errors.New("write error")
	}

	return len(p), nil
}
