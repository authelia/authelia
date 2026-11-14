// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package mobile

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShouldGenerateNonces(t *testing.T) {
	for length := 2; length <= 8; length++ {
		t.Run(strconv.Itoa(length), func(t *testing.T) {
			expected := fmt.Sprintf(`^[0-9]{%d}$`, length)

			if length > 4 {
				expected = fmt.Sprintf(`^[0-9A-HJKMNP-TV-Z]{%d}$`, length)
			}

			for i := 0; i < 200; i++ {
				nonce, err := NewNonce(length)
				require.NoError(t, err)
				require.Regexp(t, expected, nonce)
				assert.True(t, IsValidNonce(nonce, length))
			}
		})
	}
}

func TestShouldGenerateEveryNonceCharacter(t *testing.T) {
	for _, length := range []int{4, 5} {
		t.Run(strconv.Itoa(length), func(t *testing.T) {
			seen := map[rune]bool{}

			for i := 0; i < 5000; i++ {
				nonce, err := NewNonce(length)
				require.NoError(t, err)

				for _, r := range nonce {
					seen[r] = true
				}
			}

			assert.Len(t, seen, len(nonceAlphabet(length)))
		})
	}

	for _, r := range "ILOU" {
		assert.NotContains(t, nonceAlphabetAlphanumeric, string(r))
	}
}

func TestShouldGenerateDisabledNonce(t *testing.T) {
	nonce, err := NewNonce(0)
	require.NoError(t, err)
	assert.Empty(t, nonce)
}

func TestShouldNotGenerateInvalidNonce(t *testing.T) {
	for _, length := range []int{-1, 1, 9} {
		t.Run(strconv.Itoa(length), func(t *testing.T) {
			nonce, err := NewNonce(length)
			assert.EqualError(t, err, "nonce length must be 0 or between 2 and 8 but was "+strconv.Itoa(length))
			assert.Empty(t, nonce)
		})
	}
}

func TestShouldValidateNonceLength(t *testing.T) {
	assert.True(t, IsValidNonceLength(0, true))
	assert.False(t, IsValidNonceLength(0, false))
	assert.False(t, IsValidNonceLength(1, true))
	assert.True(t, IsValidNonceLength(2, false))
	assert.True(t, IsValidNonceLength(8, false))
	assert.False(t, IsValidNonceLength(9, true))
	assert.False(t, IsValidNonceLength(-1, true))
}

func TestShouldDetermineAlphanumericByLength(t *testing.T) {
	for length, expected := range map[int]bool{0: false, 2: false, 3: false, 4: false, 5: true, 8: true} {
		assert.Equal(t, expected, IsAlphanumericNonceLength(length), length)
	}
}

func TestShouldNormalizeNonce(t *testing.T) {
	testCases := []struct {
		have, expected string
	}{
		{"ab3xz", "AB3XZ"},
		{" ab 3x z ", "AB3XZ"},
		{"a\tb\n3 xz", "AB3XZ"},
		{"0042", "0042"},
		{"", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.have, func(t *testing.T) {
			assert.Equal(t, tc.expected, NormalizeNonce(tc.have))
		})
	}
}

func TestShouldValidateNonce(t *testing.T) {
	testCases := []struct {
		name   string
		nonce  string
		length int
		valid  bool
	}{
		{"ShouldAcceptNumeric", "0042", 4, true},
		{"ShouldRejectLetterWhenNumeric", "00A2", 4, false},
		{"ShouldAcceptAlphanumeric", "AB3XZ", 5, true},
		{"ShouldAcceptDigitsWhenAlphanumeric", "12345", 5, true},
		{"ShouldRejectLowerCase", "ab3xz", 5, false},
		{"ShouldRejectAmbiguousI", "AB3XI", 5, false},
		{"ShouldRejectAmbiguousO", "AB3XO", 5, false},
		{"ShouldRejectWrongLength", "AB3X", 5, false},
		{"ShouldAcceptEmptyWhenDisabled", "", 0, true},
		{"ShouldRejectNonEmptyWhenDisabled", "42", 0, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.valid, IsValidNonce(tc.nonce, tc.length))
		})
	}

	assert.True(t, IsValidNonce(NormalizeNonce(" ab 3x z"), 5))
}

func TestShouldMatchSpecNormalizationVectors(t *testing.T) {
	testCases := []struct {
		typed, normalized string
	}{
		{"ab12c", "AB12C"},
		{" AB12C ", "AB12C"},
		{"a b\t1\n2 c", "AB12C"},
		{"a b c　d\u0085e", "ABCDE"},
		{"0 4 2", "042"},
		{"007", "007"},
	}

	for _, tc := range testCases {
		t.Run(tc.typed, func(t *testing.T) {
			assert.Equal(t, tc.normalized, NormalizeNonce(tc.typed))
		})
	}
}

func TestShouldMatchSpecValidityVectors(t *testing.T) {
	testCases := []struct {
		nonce  string
		length int
		valid  bool
	}{
		{"42", 2, true},
		{"0042", 4, true},
		{"004A", 4, false},
		{"AB12C", 5, true},
		{"00000", 5, true},
		{"ab12c", 5, false},
		{"AB1IC", 5, false},
		{"AB1OC", 5, false},
		{"AB12", 5, false},
		{"ZZZZZZZZ", 8, true},
		{"", 0, true},
		{"12", 0, false},
	}

	for _, tc := range testCases {
		t.Run(fmt.Sprintf("%s/%d", tc.nonce, tc.length), func(t *testing.T) {
			assert.Equal(t, tc.valid, IsValidNonce(tc.nonce, tc.length))
		})
	}
}
