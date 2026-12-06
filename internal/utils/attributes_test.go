// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertAttributeValueBoolean(t *testing.T) {
	testCases := []struct {
		name        string
		value       any
		expected    bool
		expectedErr string
	}{
		{name: "ShouldPassThroughBool", value: true, expected: true},
		{name: "ShouldParseTrueVariant", value: "TRUE", expected: true},
		{name: "ShouldParseTVariant", value: "t", expected: true},
		{name: "ShouldParseOneVariant", value: "1", expected: true},
		{name: "ShouldParseYesVariant", value: "yes", expected: true},
		{name: "ShouldParseYVariant", value: "Y", expected: true},
		{name: "ShouldParseFalseVariant", value: "FALSE", expected: false},
		{name: "ShouldParseFVariant", value: "f", expected: false},
		{name: "ShouldParseZeroVariant", value: "0", expected: false},
		{name: "ShouldParseNoVariant", value: "no", expected: false},
		{name: "ShouldParseNVariant", value: "N", expected: false},
		{name: "ShouldErrorOnEmptyString", value: "", expectedErr: "invalid boolean value: "},
		{name: "ShouldErrorOnInvalidString", value: "maybe", expectedErr: "invalid boolean value: maybe"},
		{name: "ShouldErrorOnWrongType", value: 1, expectedErr: "invalid boolean value of type 'int': 1"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := ConvertAttributeValue(tc.value, AttributeValueTypeBoolean, false)

			if tc.expectedErr != "" {
				require.EqualError(t, err, tc.expectedErr)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestConvertAttributeValueInteger(t *testing.T) {
	testCases := []struct {
		name        string
		value       any
		expected    int64
		expectedErr string
	}{
		{name: "ShouldConvertInt", value: int(42), expected: 42},
		{name: "ShouldPassThroughInt64", value: int64(42), expected: 42},
		{name: "ShouldConvertFloat64FromJSON", value: float64(42), expected: 42},
		{name: "ShouldParseNumericString", value: "42", expected: 42},
		{name: "ShouldErrorOnInvalidString", value: "abc", expectedErr: `strconv.ParseInt: parsing "abc": invalid syntax`},
		{name: "ShouldErrorOnFractionalFloat64", value: float64(1.5), expectedErr: "invalid integer value: 1.5"},
		{name: "ShouldErrorOnNaN", value: math.NaN(), expectedErr: "invalid integer value: NaN"},
		{name: "ShouldErrorOnFloat64AboveRange", value: math.Inf(1), expectedErr: "invalid integer value: +Inf"},
		{name: "ShouldErrorOnFloat64BelowRange", value: math.Inf(-1), expectedErr: "invalid integer value: -Inf"},
		{name: "ShouldErrorOnWrongType", value: true, expectedErr: "invalid integer value of type 'bool': true"},
		{name: "ShouldRejectUnsafeFloat", value: float64(9007199254740993), expectedErr: "invalid integer value: 9.007199254740992e+15 can't be represented exactly: provide it as a string"},
		{name: "ShouldRejectUnsafeNegativeFloat", value: float64(-9007199254740992), expectedErr: "invalid integer value: -9.007199254740992e+15 can't be represented exactly: provide it as a string"},
		{name: "ShouldAcceptLargestSafeFloat", value: float64(9007199254740991), expected: 9007199254740991},
		{name: "ShouldAcceptLargeIntegerString", value: "9007199254740993", expected: 9007199254740993},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := ConvertAttributeValue(tc.value, AttributeValueTypeInteger, false)

			if tc.expectedErr != "" {
				require.EqualError(t, err, tc.expectedErr)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestConvertAttributeValueString(t *testing.T) {
	testCases := []struct {
		name      string
		valueType string
		value     any
		expected  string
	}{
		{name: "ShouldPassThroughStringWithExplicitType", valueType: AttributeValueTypeString, value: "hello", expected: "hello"},
		{name: "ShouldPassThroughStringWithEmptyType", valueType: "", value: "hello", expected: "hello"},
		{name: "ShouldStringifyNonStringValue", valueType: AttributeValueTypeString, value: 42, expected: "42"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := ConvertAttributeValue(tc.value, tc.valueType, false)

			require.NoError(t, err)
			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestConvertAttributeValueUnknownType(t *testing.T) {
	actual, err := ConvertAttributeValue(42, "unknown-type", false)

	assert.Nil(t, actual)
	assert.EqualError(t, err, "unknown value type 'unknown-type'")
}

func TestConvertAttributeValueMultiValued(t *testing.T) {
	testCases := []struct {
		name        string
		valueType   string
		value       any
		expected    []any
		expectedErr string
	}{
		{
			name:      "ShouldPassThroughInterfaceSlice",
			valueType: AttributeValueTypeString,
			value:     []any{"a", "b"},
			expected:  []any{"a", "b"},
		},
		{
			name:      "ShouldConvertStringSlice",
			valueType: AttributeValueTypeString,
			value:     []string{"a", "b"},
			expected:  []any{"a", "b"},
		},
		{
			name:      "ShouldWrapScalarValue",
			valueType: AttributeValueTypeString,
			value:     "solo",
			expected:  []any{"solo"},
		},
		{
			name:      "ShouldCoerceIntegerItems",
			valueType: AttributeValueTypeInteger,
			value:     []any{"1", float64(2), 3},
			expected:  []any{int64(1), int64(2), int64(3)},
		},
		{
			name:      "ShouldCoerceBooleanItems",
			valueType: AttributeValueTypeBoolean,
			value:     []string{"yes", "no"},
			expected:  []any{true, false},
		},
		{
			name:        "ShouldErrorOnInvalidIntegerItem",
			valueType:   AttributeValueTypeInteger,
			value:       []any{"1", float64(2.5)},
			expectedErr: "invalid item at index 1: invalid integer value: 2.5",
		},
		{
			name:        "ShouldErrorOnInvalidBooleanItem",
			valueType:   AttributeValueTypeBoolean,
			value:       []string{"yes", ""},
			expectedErr: "invalid item at index 1: invalid boolean value: ",
		},
		{
			name:        "ShouldErrorOnWrappedScalarOfWrongType",
			valueType:   AttributeValueTypeBoolean,
			value:       2,
			expectedErr: "invalid item at index 0: invalid boolean value of type 'int': 2",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := ConvertAttributeValue(tc.value, tc.valueType, true)

			if tc.expectedErr != "" {
				assert.Nil(t, actual)
				require.EqualError(t, err, tc.expectedErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.expected, actual)
		})
	}
}
