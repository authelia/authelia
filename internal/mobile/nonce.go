// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package mobile

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const (
	// NonceLengthMinimum is the minimum length of a nonce which is not disabled.
	NonceLengthMinimum = 2

	// NonceLengthNumericMaximum is the maximum length of a numeric nonce. Longer nonces are alphanumeric.
	NonceLengthNumericMaximum = 4

	// NonceLengthMaximum is the maximum length of a nonce.
	NonceLengthMaximum = 8

	nonceAlphabetNumeric = "0123456789"

	// nonceAlphabetAlphanumeric is the Crockford base32 alphabet which omits I, L, O, and U, so no letter can be
	// mistaken for a digit or another letter.
	nonceAlphabetAlphanumeric = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
)

// IsValidNonceLength returns true if the length is permitted. A length of 0 is a disabled nonce, which is only
// permitted when disabled is true.
func IsValidNonceLength(length int, disabled bool) bool {
	if length == 0 {
		return disabled
	}

	return length >= NonceLengthMinimum && length <= NonceLengthMaximum
}

// IsAlphanumericNonceLength returns true if a nonce of the given length is alphanumeric rather than numeric.
func IsAlphanumericNonceLength(length int) bool {
	return length > NonceLengthNumericMaximum
}

// NewNonce generates a uniformly random nonce of the given length. A length of 0 returns an empty nonce, a length of 2
// to 4 returns decimal digits, and a length of 5 to 8 returns unambiguous upper case letters and digits.
func NewNonce(length int) (string, error) {
	if length == 0 {
		return "", nil
	}

	if !IsValidNonceLength(length, false) {
		return "", fmt.Errorf("nonce length must be 0 or between %d and %d but was %d", NonceLengthMinimum, NonceLengthMaximum, length)
	}

	alphabet := nonceAlphabet(length)
	size := big.NewInt(int64(len(alphabet)))

	var b strings.Builder

	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, size)
		if err != nil {
			return "", fmt.Errorf("error generating random nonce: %w", err)
		}

		b.WriteByte(alphabet[n.Int64()])
	}

	return b.String(), nil
}

// NormalizeNonce returns the nonce as it is signed: upper case with every whitespace character removed.
func NormalizeNonce(nonce string) string {
	return strings.ToUpper(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}

		return r
	}, nonce))
}

// IsValidNonce returns true if the normalized nonce has exactly the given length and only uses the characters of
// that length.
func IsValidNonce(nonce string, length int) bool {
	if len(nonce) != length {
		return false
	}

	alphabet := nonceAlphabet(length)

	for i := 0; i < len(nonce); i++ {
		if !strings.ContainsRune(alphabet, rune(nonce[i])) {
			return false
		}
	}

	return true
}

func nonceAlphabet(length int) string {
	if IsAlphanumericNonceLength(length) {
		return nonceAlphabetAlphanumeric
	}

	return nonceAlphabetNumeric
}

const (
	// NonceModeNumber is the sign in nonce mode where the user enters the number the portal shows.
	NonceModeNumber = "number"

	// NonceModePictures is the sign in nonce mode where the user picks the pictures the portal shows.
	NonceModePictures = "pictures"

	// NonceModeNone is the approve only sign in nonce mode where the user approves without matching anything.
	NonceModeNone = "none"

	// NoncePreferenceMaximum is the maximum number of modes in a nonce preference.
	NoncePreferenceMaximum = 8

	// PictureSetSize is the number of pictures in the picture set, which are named by the indexes 0 to 99.
	PictureSetSize = 100

	// PictureChoices is the number of pictures the app is offered for a pictures challenge.
	PictureChoices = 12

	// PicturePicks is the number of offered pictures which are the answer to a pictures challenge.
	PicturePicks = 3

	// PictureNonceLength is the length of a picture nonce.
	PictureNonceLength = PicturePicks * 2

	picturesSeparator = ","
)

// NonceModes returns the sign in nonce modes which are offered. The number mode is always offered, the pictures mode
// is offered unless it is disabled, and the approve only mode is offered only when it is enabled. Neither the pictures
// nor the approve only mode is offered when sign in does not use a nonce at all.
func NonceModes(disablePictures, enableApproveOnly bool, signInNonceLength int) []string {
	modes := []string{NonceModeNumber}

	if signInNonceLength == 0 {
		return modes
	}

	if !disablePictures {
		modes = append(modes, NonceModePictures)
	}

	if enableApproveOnly {
		modes = append(modes, NonceModeNone)
	}

	return modes
}

// IsNonceMode returns true if the mode is a known sign in nonce mode.
func IsNonceMode(mode string) bool {
	switch mode {
	case NonceModeNumber, NonceModePictures, NonceModeNone:
		return true
	default:
		return false
	}
}

// IsValidNoncePreference returns true if the preference has between 1 and NoncePreferenceMaximum modes and none of
// them is repeated. The modes need not be known.
func IsValidNoncePreference(preference []string) bool {
	if len(preference) == 0 || len(preference) > NoncePreferenceMaximum {
		return false
	}

	for i, mode := range preference {
		if slices.Contains(preference[:i], mode) {
			return false
		}
	}

	return true
}

// PreferredNonceMode returns the first mode of the preference which is known and offered, or the number mode if none
// of them is.
func PreferredNonceMode(preference, modes []string) string {
	for _, mode := range preference {
		if IsNonceMode(mode) && slices.Contains(modes, mode) {
			return mode
		}
	}

	return NonceModeNumber
}

// SharedNonceMode returns the mode of a challenge for a user whose credentials use the given modes, as their effective
// modes: the mode they all use, or the number mode if there are none or they differ.
func SharedNonceMode(modes []string) string {
	if len(modes) == 0 {
		return NonceModeNumber
	}

	for _, mode := range modes[1:] {
		if mode != modes[0] {
			return NonceModeNumber
		}
	}

	return modes[0]
}

// EffectiveNonceMode returns the mode a credential which asked for the given mode uses while the given modes are
// offered: the mode itself if it is offered, otherwise the number mode.
func EffectiveNonceMode(mode string, modes []string) string {
	if slices.Contains(modes, mode) {
		return mode
	}

	return NonceModeNumber
}

// NewPictures draws the pictures for a pictures challenge: PictureChoices distinct indexes in random order which are
// offered to the app, and the PicturePicks distinct indexes of those which are the answer.
func NewPictures() (offered, answer []int, err error) {
	if offered, err = randomSample(PictureSetSize, PictureChoices); err != nil {
		return nil, nil, err
	}

	var picks []int

	if picks, err = randomSample(PictureChoices, PicturePicks); err != nil {
		return nil, nil, err
	}

	answer = make([]int, len(picks))

	for i, pick := range picks {
		answer[i] = offered[pick]
	}

	return offered, answer, nil
}

// PictureNonce returns the picture nonce of the picked pictures: their indexes in ascending order, each as two decimal
// digits.
func PictureNonce(picks []int) string {
	sorted := slices.Clone(picks)

	slices.Sort(sorted)

	var b strings.Builder

	for _, pick := range sorted {
		_, _ = fmt.Fprintf(&b, "%02d", pick)
	}

	return b.String()
}

// ParsePictureNonce returns the picture indexes of a picture nonce, in the order they appear in it.
func ParsePictureNonce(nonce string) (picks []int, ok bool) {
	if len(nonce) != PictureNonceLength {
		return nil, false
	}

	picks = make([]int, 0, PicturePicks)

	for i := 0; i < len(nonce); i += 2 {
		if !isDigit(nonce[i]) || !isDigit(nonce[i+1]) {
			return nil, false
		}

		picks = append(picks, int(nonce[i]-'0')*10+int(nonce[i+1]-'0'))
	}

	return picks, true
}

// IsValidPictureNonce returns true if the picture nonce is six digits, its three two digit indexes are strictly
// ascending, and all of them are among the offered pictures.
func IsValidPictureNonce(nonce string, offered []int) bool {
	picks, ok := ParsePictureNonce(nonce)
	if !ok {
		return false
	}

	for i, pick := range picks {
		if i > 0 && pick <= picks[i-1] {
			return false
		}

		if !slices.Contains(offered, pick) {
			return false
		}
	}

	return true
}

// FormatPictures returns the stored form of the offered pictures: their indexes in order, separated by commas.
func FormatPictures(pictures []int) string {
	values := make([]string, len(pictures))

	for i, picture := range pictures {
		values[i] = strconv.Itoa(picture)
	}

	return strings.Join(values, picturesSeparator)
}

// ParsePictures returns the offered pictures from their stored form, which must be PictureChoices distinct indexes of
// the picture set.
func ParsePictures(value string) (pictures []int, err error) {
	values := strings.Split(value, picturesSeparator)

	if len(values) != PictureChoices {
		return nil, fmt.Errorf("pictures must have %d values but had %d", PictureChoices, len(values))
	}

	pictures = make([]int, len(values))

	for i, v := range values {
		var picture int

		if picture, err = strconv.Atoi(v); err != nil {
			return nil, fmt.Errorf("pictures has an invalid value '%s': %w", v, err)
		}

		if picture < 0 || picture >= PictureSetSize {
			return nil, fmt.Errorf("pictures has the value '%d' which is not between 0 and %d", picture, PictureSetSize-1)
		}

		if slices.Contains(pictures[:i], picture) {
			return nil, fmt.Errorf("pictures has the value '%d' more than once", picture)
		}

		pictures[i] = picture
	}

	return pictures, nil
}

func randomSample(n, k int) (sample []int, err error) {
	values := make([]int, n)

	for i := range values {
		values[i] = i
	}

	for i := 0; i < k; i++ {
		var j *big.Int

		if j, err = rand.Int(rand.Reader, big.NewInt(int64(n-i))); err != nil {
			return nil, fmt.Errorf("error generating random pictures: %w", err)
		}

		swap := i + int(j.Int64())

		values[i], values[swap] = values[swap], values[i]
	}

	return values[:k], nil
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}
