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

func TestShouldOfferNonceModes(t *testing.T) {
	testCases := []struct {
		name     string
		disable  bool
		enable   bool
		length   int
		expected []string
	}{
		{"ShouldOfferNumberAndPictures", false, false, 2, []string{NonceModeNumber, NonceModePictures}},
		{"ShouldOfferNumberAndPicturesAlphanumeric", false, false, 8, []string{NonceModeNumber, NonceModePictures}},
		{"ShouldOfferEveryMode", false, true, 2, []string{NonceModeNumber, NonceModePictures, NonceModeNone}},
		{"ShouldOfferNumberAndNone", true, true, 2, []string{NonceModeNumber, NonceModeNone}},
		{"ShouldOnlyOfferNumberWhenPicturesDisabled", true, false, 2, []string{NonceModeNumber}},
		{"ShouldOnlyOfferNumberWithoutSignInNonce", false, false, 0, []string{NonceModeNumber}},
		{"ShouldOnlyOfferNumberWithoutSignInNonceWhenApproveOnlyEnabled", false, true, 0, []string{NonceModeNumber}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, NonceModes(tc.disable, tc.enable, tc.length))
		})
	}
}

func TestShouldValidateNoncePreference(t *testing.T) {
	testCases := []struct {
		name       string
		preference []string
		expected   bool
	}{
		{"ShouldAcceptOne", []string{"number"}, true},
		{"ShouldAcceptEveryMode", []string{"pictures", "number", "none"}, true},
		{"ShouldAcceptUnknownModes", []string{"emoji", "number"}, true},
		{"ShouldAcceptEight", []string{"a", "b", "c", "d", "e", "f", "g", "h"}, true},
		{"ShouldRejectNil", nil, false},
		{"ShouldRejectEmpty", []string{}, false},
		{"ShouldRejectNine", []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}, false},
		{"ShouldRejectRepeatedMode", []string{"number", "pictures", "number"}, false},
		{"ShouldRejectRepeatedUnknownMode", []string{"emoji", "emoji"}, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, IsValidNoncePreference(tc.preference))
		})
	}
}

func TestShouldChoosePreferredNonceMode(t *testing.T) {
	every := []string{NonceModeNumber, NonceModePictures, NonceModeNone}
	number := []string{NonceModeNumber}
	pictures := []string{NonceModeNumber, NonceModePictures}

	testCases := []struct {
		name       string
		preference []string
		modes      []string
		expected   string
	}{
		{"ShouldChooseFirst", []string{"pictures", "number", "none"}, every, NonceModePictures},
		{"ShouldChooseNone", []string{"none", "pictures"}, every, NonceModeNone},
		{"ShouldFallBackPastTurnedOffMode", []string{"pictures", "none", "number"}, []string{NonceModeNumber, NonceModeNone}, NonceModeNone},
		{"ShouldFallBackPastApproveOnlyNotOffered", []string{"none", "pictures"}, pictures, NonceModePictures},
		{"ShouldPassOverUnknownModes", []string{"emoji", "pictures"}, every, NonceModePictures},
		{"ShouldPassOverWrongCase", []string{"Pictures", "number"}, every, NonceModeNumber},
		{"ShouldUseNumberWhenNoneOffered", []string{"pictures", "none"}, number, NonceModeNumber},
		{"ShouldUseNumberForOnlyUnknownModes", []string{"emoji"}, every, NonceModeNumber},
		{"ShouldUseNumberForEmpty", nil, every, NonceModeNumber},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, PreferredNonceMode(tc.preference, tc.modes))
		})
	}
}

func TestShouldShareNonceMode(t *testing.T) {
	testCases := []struct {
		name     string
		modes    []string
		expected string
	}{
		{"ShouldUseNumberWithoutCredentials", nil, NonceModeNumber},
		{"ShouldUsePicturesForOne", []string{NonceModePictures}, NonceModePictures},
		{"ShouldUseNoneForOne", []string{NonceModeNone}, NonceModeNone},
		{"ShouldUseSharedPictures", []string{NonceModePictures, NonceModePictures}, NonceModePictures},
		{"ShouldUseSharedNone", []string{NonceModeNone, NonceModeNone, NonceModeNone}, NonceModeNone},
		{"ShouldUseNumberForMixedPicturesAndNone", []string{NonceModePictures, NonceModeNone}, NonceModeNumber},
		{"ShouldUseNumberForMixedNumber", []string{NonceModeNone, NonceModeNumber}, NonceModeNumber},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, SharedNonceMode(tc.modes))
		})
	}
}

func TestShouldDetermineNonceMode(t *testing.T) {
	assert.True(t, IsNonceMode(NonceModeNumber))
	assert.True(t, IsNonceMode(NonceModePictures))
	assert.True(t, IsNonceMode(NonceModeNone))
	assert.False(t, IsNonceMode(""))
	assert.False(t, IsNonceMode("Pictures"))
	assert.False(t, IsNonceMode("emoji"))

	both := []string{NonceModeNumber, NonceModePictures}
	number := []string{NonceModeNumber}

	assert.Equal(t, NonceModePictures, EffectiveNonceMode(NonceModePictures, both))
	assert.Equal(t, NonceModeNumber, EffectiveNonceMode(NonceModeNumber, both))
	assert.Equal(t, NonceModeNumber, EffectiveNonceMode(NonceModePictures, number))
	assert.Equal(t, NonceModeNumber, EffectiveNonceMode("", both))
	assert.Equal(t, NonceModeNumber, EffectiveNonceMode("emoji", both))
}

func TestShouldGeneratePictures(t *testing.T) {
	for i := 0; i < 500; i++ {
		offered, answer, err := NewPictures()
		require.NoError(t, err)
		require.Len(t, offered, PictureChoices)
		require.Len(t, answer, PicturePicks)

		seen := map[int]bool{}

		for _, picture := range offered {
			require.GreaterOrEqual(t, picture, 0)
			require.Less(t, picture, PictureSetSize)
			require.False(t, seen[picture])

			seen[picture] = true
		}

		picked := map[int]bool{}

		for _, picture := range answer {
			require.True(t, seen[picture])
			require.False(t, picked[picture])

			picked[picture] = true
		}

		nonce := PictureNonce(answer)

		require.Regexp(t, `^[0-9]{6}$`, nonce)
		assert.True(t, IsValidPictureNonce(nonce, offered))

		parsed, err := ParsePictures(FormatPictures(offered))
		require.NoError(t, err)
		assert.Equal(t, offered, parsed)
	}
}

func TestShouldGeneratePicturesUniformly(t *testing.T) {
	const rounds = 5000

	offeredCounts := make([]int, PictureSetSize)
	firstCounts := make([]int, PictureSetSize)
	positionCounts := make([]int, PictureChoices)

	for i := 0; i < rounds; i++ {
		offered, answer, err := NewPictures()
		require.NoError(t, err)

		firstCounts[offered[0]]++

		for _, picture := range offered {
			offeredCounts[picture]++
		}

		for _, picture := range answer {
			for position, o := range offered {
				if o == picture {
					positionCounts[position]++
				}
			}
		}
	}

	for picture, count := range offeredCounts {
		assert.Greater(t, count, 0, "picture %d was never offered", picture)
	}

	for picture, count := range firstCounts {
		assert.Less(t, count, rounds/10, "picture %d was offered first too often", picture)
	}

	expected := rounds * PicturePicks / PictureChoices

	for position, count := range positionCounts {
		assert.InDelta(t, expected, count, float64(expected)/3, "the picture at position %d was the answer %d times", position, count)
	}
}

func TestShouldMatchSpecPictureNonceVectors(t *testing.T) {
	testCases := []struct {
		picks    []int
		expected string
	}{
		{[]int{42, 7, 13}, "071342"},
		{[]int{13, 42, 7}, "071342"},
		{[]int{0, 1, 99}, "000199"},
	}

	for _, tc := range testCases {
		t.Run(tc.expected, func(t *testing.T) {
			picks := append([]int(nil), tc.picks...)

			assert.Equal(t, tc.expected, PictureNonce(picks))
			assert.Equal(t, tc.picks, picks)
		})
	}
}

func TestShouldMatchSpecPictureNonceValidityVectors(t *testing.T) {
	offered := []int{0, 7, 13, 21, 34, 42, 55, 63, 77, 88, 91, 99}

	testCases := []struct {
		nonce    string
		expected bool
	}{
		{"071342", true},
		{"000799", true},
		{"130742", false},
		{"070713", false},
		{"071350", false},
		{"0713", false},
		{"07134299", false},
		{"", false},
		{"07134A", false},
		{"0713-2", false},
	}

	for _, tc := range testCases {
		t.Run(tc.nonce, func(t *testing.T) {
			assert.Equal(t, tc.expected, IsValidPictureNonce(tc.nonce, offered))
		})
	}
}

func TestShouldParsePictures(t *testing.T) {
	pictures, err := ParsePictures("63,7,91,0,42,13,77,21,99,34,55,88")
	require.NoError(t, err)
	assert.Equal(t, []int{63, 7, 91, 0, 42, 13, 77, 21, 99, 34, 55, 88}, pictures)
	assert.Equal(t, "63,7,91,0,42,13,77,21,99,34,55,88", FormatPictures(pictures))

	testCases := []struct {
		name  string
		value string
		err   string
	}{
		{"ShouldErrorEmpty", "", "pictures must have 12 values but had 1"},
		{"ShouldErrorTooFew", "1,2,3", "pictures must have 12 values but had 3"},
		{"ShouldErrorTooMany", "0,1,2,3,4,5,6,7,8,9,10,11,12", "pictures must have 12 values but had 13"},
		{"ShouldErrorNotNumber", "0,1,2,3,4,5,6,7,8,9,10,x", "pictures has an invalid value 'x': strconv.Atoi: parsing \"x\": invalid syntax"},
		{"ShouldErrorOutOfRange", "0,1,2,3,4,5,6,7,8,9,10,100", "pictures has the value '100' which is not between 0 and 99"},
		{"ShouldErrorNegative", "0,1,2,3,4,5,6,7,8,9,10,-1", "pictures has the value '-1' which is not between 0 and 99"},
		{"ShouldErrorDuplicate", "0,1,2,3,4,5,6,7,8,9,10,10", "pictures has the value '10' more than once"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParsePictures(tc.value)
			assert.EqualError(t, err, tc.err)
		})
	}
}
