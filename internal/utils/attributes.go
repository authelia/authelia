// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Attribute value type identifiers shared by attribute value coercion across backends and the CLI.
const (
	AttributeValueTypeString  = "string"
	AttributeValueTypeInteger = "integer"
	AttributeValueTypeBoolean = "boolean"
)

// ConvertAttributeValue converts value to the type described by valueType (one of the AttributeValueType*
// constants), or to a slice of that type if multiValued is true.
// TODO (Brynn Crowley): This is probably a good candidate for fuzz testing.
func ConvertAttributeValue(value any, valueType string, multiValued bool) (any, error) {
	if !multiValued {
		return convertAttributeValueSingle(value, valueType)
	}

	var items []any

	switch v := value.(type) {
	case []any:
		items = v
	case []string:
		items = make([]any, len(v))

		for i, s := range v {
			items[i] = s
		}
	default:
		items = []any{value}
	}

	result := make([]any, len(items))

	for i, item := range items {
		converted, err := convertAttributeValueSingle(item, valueType)
		if err != nil {
			return nil, fmt.Errorf("invalid item at index %d: %w", i, err)
		}

		result[i] = converted
	}

	return result, nil
}

func convertAttributeValueSingle(value any, valueType string) (any, error) {
	switch valueType {
	case AttributeValueTypeBoolean:
		return convertAttributeValueBoolean(value)
	case AttributeValueTypeInteger:
		return convertAttributeValueInteger(value)
	case AttributeValueTypeString, "":
		if strVal, ok := value.(string); ok {
			return strVal, nil
		}

		return fmt.Sprintf("%v", value), nil
	default:
		return nil, fmt.Errorf("unknown value type '%s'", valueType)
	}
}

func convertAttributeValueBoolean(value any) (any, error) {
	switch v := value.(type) {
	case bool:
		return v, nil
	case string:
		switch strings.ToUpper(v) {
		case "TRUE", "T", "1", "YES", "Y":
			return true, nil
		case "FALSE", "F", "0", "NO", "N":
			return false, nil
		default:
			return nil, fmt.Errorf("invalid boolean value: %s", v)
		}
	default:
		return nil, fmt.Errorf("invalid boolean value of type '%T': %v", value, value)
	}
}

// MaxExactFloatInteger is the magnitude from which a float64 can no longer represent every integer exactly. Integer
// values decoded from JSON numbers at or above it may have been rounded and must be provided as strings instead.
const MaxExactFloatInteger = 1 << 53

func convertAttributeValueInteger(value any) (any, error) {
	switch v := value.(type) {
	case int:
		return int64(v), nil
	case int64:
		return v, nil
	case float64:
		if v != math.Trunc(v) || v < math.MinInt64 || v >= math.MaxInt64 {
			return nil, fmt.Errorf("invalid integer value: %v", v)
		}

		if math.Abs(v) >= MaxExactFloatInteger {
			return nil, fmt.Errorf("invalid integer value: %v can't be represented exactly: provide it as a string", v)
		}

		return int64(v), nil
	case string:
		return strconv.ParseInt(v, 10, 64)
	default:
		return nil, fmt.Errorf("invalid integer value of type '%T': %v", value, value)
	}
}
