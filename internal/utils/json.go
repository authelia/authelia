// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
)

// UnmarshalJSON decodes the JSON of a file an administrator maintains. It's the same as [json.Unmarshal], including that
// the case of a name is ignored, except it returns an error when there are duplicate names or invalid UTF-8. This is
// consistent with the YAML and TOML formats, where a value is never silently replaced by a later one in the same file.
// The errors also include the location of the problem, which [json.Unmarshal] omits.
func UnmarshalJSON(data []byte, v any) (err error) {
	return jsonv2.Unmarshal(data, v,
		json.DefaultOptionsV1(),
		json.ReportErrorsWithLegacySemantics(false),
		jsontext.AllowDuplicateNames(false),
		jsontext.AllowInvalidUTF8(false),
	)
}
