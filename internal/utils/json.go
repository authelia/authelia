// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
)

// UnmarshalJSON decodes the JSON of a file an administrator maintains. It's the same as [json.Unmarshal], including that
// the case of a name is ignored, except it returns an error when there are duplicate names or invalid UTF-8. This is
// consistent with the YAML and TOML formats, where a value is never silently replaced by a later one in the same file.
// The errors also include the location of the problem, which [json.Unmarshal] omits.
func UnmarshalJSON(data []byte, v any, opts ...jsonv2.Options) (err error) {
	return jsonv2.Unmarshal(data, v,
		json.DefaultOptionsV1(),
		json.ReportErrorsWithLegacySemantics(false),
		jsontext.AllowDuplicateNames(false),
		jsontext.AllowInvalidUTF8(false),
		jsonv2.JoinOptions(opts...),
	)
}

// WithJSONNumbers returns an option which decodes the numbers of a value with no specific type as a [json.Number] rather
// than a float64. This retains the precision of the number.
func WithJSONNumbers() jsonv2.Options {
	return jsonv2.WithUnmarshalers(jsonv2.UnmarshalFromFunc(func(dec *jsontext.Decoder, v *any) (err error) {
		if dec.PeekKind() != jsontext.KindNumber {
			return errors.ErrUnsupported
		}

		var value jsontext.Value

		if value, err = dec.ReadValue(); err != nil {
			return err
		}

		*v = json.Number(value)

		return nil
	}))
}

// WriteJSON writes the JSON encoding of a value followed by a newline. The names of a map are written in order so the
// same value always has the same encoding. Nothing is written if the value can't be encoded.
func WriteJSON(w io.Writer, v any, opts ...jsonv2.Options) (err error) {
	var data []byte

	if data, err = jsonv2.Marshal(v, jsonv2.Deterministic(true), jsonv2.JoinOptions(opts...)); err != nil {
		return err
	}

	_, err = w.Write(append(data, '\n'))

	return err
}
