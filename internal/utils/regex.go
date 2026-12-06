// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	// NameMinLength is the minimum length of a username or group name.
	NameMinLength = 1

	// NameMaxLength is the maximum length of a username, group name, or display name.
	NameMaxLength = 100

	// UsernamePattern is the pattern a username must match unless it is a valid email address.
	UsernamePattern = `^[a-zA-Z0-9._-]{1,100}$`

	// UsernameEmailPattern is the pattern a username must match if it is an email address.
	UsernameEmailPattern = `^[a-zA-Z0-9+_~!#$%&'*/=?^{|}-]+(?:\.[a-zA-Z0-9+_~!#$%&'*/=?^{|}-]+)*@(?:[a-zA-Z0-9-]+\.)+[a-zA-Z0-9-]+$`

	// GroupPattern is the pattern a group name must match. It permits the ordinary space only between other characters.
	GroupPattern = `^[a-zA-Z0-9._-]([a-zA-Z0-9._ -]{0,98}[a-zA-Z0-9._-])?$`

	displayNamePattern = `^[\pL\pM\pN\pP\pS ]+$`
)

var (
	usernameRegexp    = regexp.MustCompile(UsernamePattern)
	emailRegexp       = regexp.MustCompile(UsernameEmailPattern)
	groupRegexp       = regexp.MustCompile(GroupPattern)
	displayNameRegexp = regexp.MustCompile(displayNamePattern)
)

// ValidatePrintableUnicodeString returns true if input is a string of 1 to 100 characters which are letters, marks,
// numbers, punctuation, symbols, or the ordinary space, and which is not made up of only spaces. Line breaks, tabs and
// other control characters are not permitted.
func ValidatePrintableUnicodeString(input string) bool {
	if strings.TrimSpace(input) == "" {
		return false
	}

	if n := utf8.RuneCountInString(input); n < NameMinLength || n > NameMaxLength {
		return false
	}

	return displayNameRegexp.MatchString(input)
}

// ValidateEmailString returns true if input is a valid email address.
func ValidateEmailString(input string) bool {
	return emailRegexp.MatchString(input)
}

// ValidateGroups returns true if every group in input is valid, otherwise false and the first invalid group.
func ValidateGroups(input []string) (bool, string) {
	for _, group := range input {
		if !ValidateGroup(group) {
			return false, group
		}
	}

	return true, ""
}

// ValidateGroup returns true if input is a valid group name.
func ValidateGroup(input string) bool {
	return groupRegexp.MatchString(input)
}

// ValidateNewGroup returns true if input is a valid name for a group which is being created. It applies the group
// rule and refuses the names "." and "..".
func ValidateNewGroup(input string) bool {
	return !isDotName(input) && ValidateGroup(input)
}

// ValidateNewUsername returns true if input is a valid username for a user which is being created. It applies the
// username rule and refuses the names "." and "..".
func ValidateNewUsername(input string) bool {
	return !isDotName(input) && ValidateUsername(input)
}

// ValidateUsername returns true if input is a valid username or email address.
func ValidateUsername(input string) bool {
	if strings.Contains(input, `@`) {
		return len(input) <= NameMaxLength && ValidateEmailString(input)
	}

	return usernameRegexp.MatchString(input)
}

func isDotName(input string) bool {
	return input == "." || input == ".."
}
