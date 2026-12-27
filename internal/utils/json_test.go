// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"encoding/json"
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
