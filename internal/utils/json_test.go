// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnmarshalJSON(t *testing.T) {
	type user struct {
		Name     string         `json:"name"`
		Disabled bool           `json:"disabled"`
		Groups   []string       `json:"groups"`
		Extra    map[string]any `json:"extra"`
	}

	testCases := []struct {
		name string
		have string
		err  string
	}{
		{"ShouldDecode", `{"name":"john","disabled":true,"groups":["admins"],"extra":{"level":1.5,"id":9007199254740993}}`, ""},
		{"ShouldIgnoreTheCaseOfNames", `{"Name":"john","DISABLED":true}`, ""},
		{"ShouldIgnoreUnknownNames", `{"name":"john","unknown":true}`, ""},
		{"ShouldRetainValuesForNull", `{"name":null,"disabled":null,"groups":null}`, ""},
		{"ShouldAllowTheSameNameInDifferentObjects", `{"name":"john","extra":{"name":"value"}}`, ""},
		{"ShouldRejectDuplicateNames", `{"name":"john","name":"fred"}`, `jsontext: duplicate object member name "name"`},
		{"ShouldRejectNestedDuplicateNames", `{"extra":{"a":{"b":1,"b":2}}}`, `jsontext: duplicate object member name "b" within "/extra/a"`},
		{"ShouldRejectDuplicateNamesInUnknownObjects", `{"unknown":{"a":1,"a":2}}`, `jsontext: duplicate object member name "a" within "/unknown"`},
		{"ShouldRejectNamesWhichOnlyDifferByCase", `{"Disabled":true,"disabled":false}`, `jsontext: duplicate object member name "disabled"`},
		{"ShouldRejectInvalidUTF8", "{\"name\":\"john\xff\"}", `jsontext: invalid UTF-8 within "/name" after offset 13`},
		{"ShouldRejectTrailingData", `{"name":"john"}{"name":"fred"}`, "jsontext: invalid character '{' after top-level value after offset 15"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := user{Name: "default", Groups: []string{"default"}}

			err := UnmarshalJSON([]byte(tc.have), &actual)

			if tc.err != "" {
				assert.EqualError(t, err, tc.err)

				return
			}

			require.NoError(t, err)

			// Anything which isn't rejected must have the same result as it did previously.
			expected := user{Name: "default", Groups: []string{"default"}}

			require.NoError(t, json.Unmarshal([]byte(tc.have), &expected))
			assert.Equal(t, expected, actual)
		})
	}
}

func TestWriteJSON(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		opts     []jsonv2.Options
		expected string
		err      string
	}{
		{
			"ShouldWriteNamesInOrderWithNewline",
			map[string]any{"c": 3, "a": "<&>", "b": []string(nil)},
			nil,
			"{\"a\":\"<&>\",\"b\":[],\"c\":3}\n",
			"",
		},
		{
			"ShouldApplyOptions",
			map[string]any{"b": 1, "a": 2},
			[]jsonv2.Options{jsontext.WithIndent("  ")},
			"{\n  \"a\": 2,\n  \"b\": 1\n}\n",
			"",
		},
		{
			"ShouldWriteNothingOnError",
			[]string{"valid", "\xff"},
			nil,
			"",
			"invalid UTF-8",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			buf := &bytes.Buffer{}

			err := WriteJSON(buf, tc.have, tc.opts...)

			if tc.err == "" {
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, tc.err)
			}

			assert.Equal(t, tc.expected, buf.String())
		})
	}
}

func TestWithJSONNumbers(t *testing.T) {
	var actual any

	require.NoError(t, UnmarshalJSON([]byte(`{"a":9007199254740993,"b":[1.50,-0,"2",null,true],"c":{"d":1e3}}`), &actual, WithJSONNumbers()))

	assert.Equal(t, map[string]any{
		"a": json.Number("9007199254740993"),
		"b": []any{json.Number("1.50"), json.Number("-0"), "2", nil, true},
		"c": map[string]any{"d": json.Number("1e3")},
	}, actual)

	assert.ErrorContains(t, UnmarshalJSON([]byte(`{"a":1,"b":{"c":2,"c":3}}`), &actual, WithJSONNumbers()), "duplicate object member name \"c\"")
	assert.Error(t, UnmarshalJSON([]byte(`{"a":01}`), &actual, WithJSONNumbers()))
	assert.Error(t, UnmarshalJSON([]byte(`{"a":1} 2`), &actual, WithJSONNumbers()))
}
