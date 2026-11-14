// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package mobile

import (
	"crypto/rand"
	"fmt"
	"math/big"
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
