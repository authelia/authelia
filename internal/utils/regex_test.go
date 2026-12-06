// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidatePrintableUnicodeString(t *testing.T) {
	testCases := []struct {
		Name     string
		Input    string
		Expected bool
	}{
		{Name: "ShouldAcceptAlphanumeric", Input: "abc123", Expected: true},
		{Name: "ShouldAcceptSpaces", Input: "hello world", Expected: true},
		{Name: "ShouldAcceptUnicode", Input: "café🌟", Expected: true},
		{Name: "ShouldAcceptPunctuation", Input: "Hello, World!", Expected: true},
		{Name: "ShouldAcceptSymbols", Input: "!@#$%^&*()", Expected: true},
		{Name: "ShouldAcceptSingleCharacter", Input: "a", Expected: true},
		{Name: "ShouldAcceptExactly100Characters", Input: strings.Repeat("a", 100), Expected: true},
		{Name: "ShouldAcceptExactly100MultiByteCharacters", Input: strings.Repeat("é", 100), Expected: true},
		{Name: "ShouldRejectEmpty", Input: "", Expected: false},
		{Name: "ShouldRejectOnlySpaces", Input: "   ", Expected: false},
		{Name: "ShouldRejectOnlyWhitespace", Input: " \t\n ", Expected: false},
		{Name: "ShouldReject101Characters", Input: strings.Repeat("a", 101), Expected: false},
		{Name: "ShouldReject101MultiByteCharacters", Input: strings.Repeat("é", 101), Expected: false},
		{Name: "ShouldRejectNull", Input: "hello\x00world", Expected: false},
		{Name: "ShouldRejectBackspace", Input: "hello\x08world", Expected: false},
		{Name: "ShouldRejectTab", Input: "hello\tworld", Expected: false},
		{Name: "ShouldRejectTrailingNewline", Input: "hello world\n", Expected: false},
		{Name: "ShouldRejectCarriageReturn", Input: "hello\rworld", Expected: false},
		{Name: "ShouldRejectLineSeparator", Input: "hello world", Expected: false},
		{Name: "ShouldRejectNoBreakSpace", Input: "hello world", Expected: false},
		{Name: "ShouldRejectOnlyControlCharacter", Input: "\x00", Expected: false},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, ValidatePrintableUnicodeString(tc.Input))
		})
	}
}

func TestValidateEmailString(t *testing.T) {
	testCases := []struct {
		Name     string
		Input    string
		Expected bool
	}{
		{Name: "ShouldAcceptSimple", Input: "test@example.com", Expected: true},
		{Name: "ShouldAcceptPlus", Input: "user+tag@example.com", Expected: true},
		{Name: "ShouldAcceptDot", Input: "first.last@example.com", Expected: true},
		{Name: "ShouldAcceptUnderscore", Input: "user_name@example.com", Expected: true},
		{Name: "ShouldAcceptDash", Input: "user-name@example.com", Expected: true},
		{Name: "ShouldAcceptTilde", Input: "user~name@example.com", Expected: true},
		{Name: "ShouldAcceptSpecialCharacters", Input: "user!#$%&'*/=?^{|}-@example.com", Expected: true},
		{Name: "ShouldAcceptNumbersInLocal", Input: "user123@example.com", Expected: true},
		{Name: "ShouldAcceptNumbersInDomain", Input: "user@example123.com", Expected: true},
		{Name: "ShouldAcceptSubDomain", Input: "user@mail.example.com", Expected: true},
		{Name: "ShouldAcceptDashInDomain", Input: "user@ex-ample.com", Expected: true},
		{Name: "ShouldRejectEmpty", Input: "", Expected: false},
		{Name: "ShouldRejectNoAtSign", Input: "userexample.com", Expected: false},
		{Name: "ShouldRejectMultipleAtSigns", Input: "user@@example.com", Expected: false},
		{Name: "ShouldRejectNoLocal", Input: "@example.com", Expected: false},
		{Name: "ShouldRejectNoDomain", Input: "user@", Expected: false},
		{Name: "ShouldRejectNoTLD", Input: "user@example", Expected: false},
		{Name: "ShouldRejectSpace", Input: "user @example.com", Expected: false},
		{Name: "ShouldRejectTrailingAtSign", Input: "user@example.com@", Expected: false},
		{Name: "ShouldRejectEmptyDomainLabel", Input: "user@.com", Expected: false},
		{Name: "ShouldRejectTrailingDot", Input: "user@example.com.", Expected: false},
		{Name: "ShouldRejectEmptyInnerDomainLabel", Input: "user@ex..ample.com", Expected: false},
		{Name: "ShouldRejectLeadingDotLocal", Input: ".user@example.com", Expected: false},
		{Name: "ShouldRejectTrailingDotLocal", Input: "user.@example.com", Expected: false},
		{Name: "ShouldRejectConsecutiveDotsLocal", Input: "a..b@example.com", Expected: false},
		{Name: "ShouldAcceptMultipleDotsLocal", Input: "a.b.c@d.e.f", Expected: true},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, ValidateEmailString(tc.Input))
		})
	}
}

func TestValidateGroup(t *testing.T) {
	testCases := []struct {
		Name     string
		Input    string
		Expected bool
	}{
		{Name: "ShouldAcceptSimple", Input: "mygroup", Expected: true},
		{Name: "ShouldAcceptNumbers", Input: "group123", Expected: true},
		{Name: "ShouldAcceptDash", Input: "my-group", Expected: true},
		{Name: "ShouldAcceptUnderscore", Input: "my_group", Expected: true},
		{Name: "ShouldAcceptDot", Input: "my.group", Expected: true},
		{Name: "ShouldAcceptSingleCharacter", Input: "a", Expected: true},
		{Name: "ShouldAcceptNumbersOnly", Input: "123", Expected: true},
		{Name: "ShouldAcceptInnerSpace", Input: "my group", Expected: true},
		{Name: "ShouldAcceptRunOfInnerSpaces", Input: "a  b", Expected: true},
		{Name: "ShouldAcceptTwoCharacters", Input: "ab", Expected: true},
		{Name: "ShouldAcceptExactly100Characters", Input: strings.Repeat("a", 100), Expected: true},
		{Name: "ShouldAcceptExactly100CharactersWithSpaces", Input: "a" + strings.Repeat(" ", 98) + "b", Expected: true},
		{Name: "ShouldRejectEmpty", Input: "", Expected: false},
		{Name: "ShouldReject101Characters", Input: strings.Repeat("a", 101), Expected: false},
		{Name: "ShouldReject101CharactersWithSpaces", Input: "a" + strings.Repeat(" ", 99) + "b", Expected: false},
		{Name: "ShouldRejectLeadingSpace", Input: " group", Expected: false},
		{Name: "ShouldRejectTrailingSpace", Input: "group ", Expected: false},
		{Name: "ShouldRejectOnlySpaces", Input: "   ", Expected: false},
		{Name: "ShouldRejectSingleSpace", Input: " ", Expected: false},
		{Name: "ShouldRejectInnerTab", Input: "my\tgroup", Expected: false},
		{Name: "ShouldRejectInnerNoBreakSpace", Input: "my group", Expected: false},
		{Name: "ShouldRejectInnerNewline", Input: "my\ngroup", Expected: false},
		{Name: "ShouldRejectTrailingNewline", Input: "group\n", Expected: false},
		{Name: "ShouldRejectPlus", Input: "my+group", Expected: false},
		{Name: "ShouldRejectComma", Input: "my,group", Expected: false},
		{Name: "ShouldRejectEquals", Input: "my=group", Expected: false},
		{Name: "ShouldRejectDoubleQuote", Input: `my"group`, Expected: false},
		{Name: "ShouldRejectBackslash", Input: `my\group`, Expected: false},
		{Name: "ShouldRejectLessThan", Input: "my<group", Expected: false},
		{Name: "ShouldRejectGreaterThan", Input: "my>group", Expected: false},
		{Name: "ShouldRejectSemicolon", Input: "my;group", Expected: false},
		{Name: "ShouldRejectLeadingHash", Input: "#group", Expected: false},
		{Name: "ShouldRejectAtSign", Input: "my@group", Expected: false},
		{Name: "ShouldRejectSlash", Input: "my/group", Expected: false},
		{Name: "ShouldRejectParentheses", Input: "my(group)", Expected: false},
		{Name: "ShouldRejectAmpersand", Input: "R&D", Expected: false},
		{Name: "ShouldRejectUnicode", Input: "café", Expected: false},
		{Name: "ShouldRejectEmoji", Input: "group🌟", Expected: false},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, ValidateGroup(tc.Input))
		})
	}
}

func TestValidateGroups(t *testing.T) {
	testCases := []struct {
		Name            string
		Input           []string
		Expected        bool
		ExpectedInvalid string
	}{
		{Name: "ShouldAcceptNil", Input: nil, Expected: true},
		{Name: "ShouldAcceptEmptySlice", Input: []string{}, Expected: true},
		{Name: "ShouldAcceptSingle", Input: []string{"group1"}, Expected: true},
		{Name: "ShouldAcceptMultiple", Input: []string{"group1", "group2", "test123"}, Expected: true},
		{Name: "ShouldAcceptSpecialCharacters", Input: []string{"group-1", "group_2", "group.3"}, Expected: true},
		{Name: "ShouldAcceptInnerSpace", Input: []string{"group one", "group-2"}, Expected: true},
		{Name: "ShouldRejectLeadingSpace", Input: []string{" group"}, ExpectedInvalid: " group"},
		{Name: "ShouldRejectFirstInvalid", Input: []string{"invalid@group", "validgroup"}, ExpectedInvalid: "invalid@group"},
		{Name: "ShouldRejectLastInvalid", Input: []string{"validgroup", "invalid@"}, ExpectedInvalid: "invalid@"},
		{Name: "ShouldRejectMiddleInvalid", Input: []string{"valid1", "invalid@group", "valid2"}, ExpectedInvalid: "invalid@group"},
		{Name: "ShouldReportFirstOfMultipleInvalid", Input: []string{"invalid@1", "invalid@2"}, ExpectedInvalid: "invalid@1"},
		{Name: "ShouldRejectEmptyString", Input: []string{"valid", "", "alsovalid"}, ExpectedInvalid: ""},
		{Name: "ShouldRejectTooLong", Input: []string{"valid", strings.Repeat("a", 101)}, ExpectedInvalid: strings.Repeat("a", 101)},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			valid, invalid := ValidateGroups(tc.Input)

			assert.Equal(t, tc.Expected, valid)
			assert.Equal(t, tc.ExpectedInvalid, invalid)
		})
	}
}

func TestValidateUsername(t *testing.T) {
	email100 := strings.Repeat("a", 100-len("@example.com")) + "@example.com"
	email101 := "a" + email100

	require.Len(t, email100, 100)
	require.Len(t, email101, 101)

	testCases := []struct {
		Name     string
		Input    string
		Expected bool
	}{
		{Name: "ShouldAcceptSimple", Input: "john", Expected: true},
		{Name: "ShouldAcceptNumbers", Input: "user123", Expected: true},
		{Name: "ShouldAcceptPunctuation", Input: "user-name_test.123", Expected: true},
		{Name: "ShouldAcceptSingleCharacter", Input: "a", Expected: true},
		{Name: "ShouldAcceptExactly100Characters", Input: strings.Repeat("a", 100), Expected: true},
		{Name: "ShouldAcceptEmail", Input: "user@example.com", Expected: true},
		{Name: "ShouldAcceptEmailWithPlus", Input: "user+tag@example.com", Expected: true},
		{Name: "ShouldAcceptComplexEmail", Input: "test.user+label@sub.example.com", Expected: true},
		{Name: "ShouldAcceptEmailOf100Characters", Input: email100, Expected: true},
		{Name: "ShouldRejectEmpty", Input: "", Expected: false},
		{Name: "ShouldReject101Characters", Input: strings.Repeat("a", 101), Expected: false},
		{Name: "ShouldRejectEmailOf101Characters", Input: email101, Expected: false},
		{Name: "ShouldRejectNewline", Input: "user\nname", Expected: false},
		{Name: "ShouldRejectTrailingNewline", Input: "username\n", Expected: false},
		{Name: "ShouldRejectTab", Input: "user\tname", Expected: false},
		{Name: "ShouldRejectSpace", Input: "john doe", Expected: false},
		{Name: "ShouldRejectLeadingSpace", Input: " john", Expected: false},
		{Name: "ShouldRejectComma", Input: "user,name", Expected: false},
		{Name: "ShouldRejectEquals", Input: "user=name", Expected: false},
		{Name: "ShouldRejectPlus", Input: "user+name", Expected: false},
		{Name: "ShouldRejectDoubleQuote", Input: `user"name`, Expected: false},
		{Name: "ShouldRejectBackslash", Input: `user\name`, Expected: false},
		{Name: "ShouldRejectLessThan", Input: "user<name", Expected: false},
		{Name: "ShouldRejectGreaterThan", Input: "user>name", Expected: false},
		{Name: "ShouldRejectSemicolon", Input: "user;name", Expected: false},
		{Name: "ShouldRejectLeadingHash", Input: "#user", Expected: false},
		{Name: "ShouldRejectNull", Input: "user\x00name", Expected: false},
		{Name: "ShouldRejectUnicode", Input: "café", Expected: false},
		{Name: "ShouldRejectEmoji", Input: "user🌟", Expected: false},
		{Name: "ShouldRejectEmailWithoutTLD", Input: "user@example", Expected: false},
		{Name: "ShouldRejectEmailWithMultipleAtSigns", Input: "user@@example.com", Expected: false},
		{Name: "ShouldRejectEmailWithoutLocal", Input: "@example.com", Expected: false},
		{Name: "ShouldRejectEmailWithSpaceInDomain", Input: "user@exam ple.com", Expected: false},
		{Name: "ShouldRejectEmailWithComma", Input: "us,er@example.com", Expected: false},
		{Name: "ShouldRejectAtSignAlone", Input: "@", Expected: false},
		{Name: "ShouldRejectTwoAtSigns", Input: "user@middle@example.com", Expected: false},
		{Name: "ShouldRejectEmailWithEmptyInnerDomainLabel", Input: "user@ex..ample.com", Expected: false},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, ValidateUsername(tc.Input))
		})
	}
}

func TestValidateNewGroup(t *testing.T) {
	testCases := []struct {
		Name     string
		Input    string
		Expected bool
	}{
		{Name: "ShouldAcceptSimple", Input: "mygroup", Expected: true},
		{Name: "ShouldAcceptLeadingDot", Input: ".group", Expected: true},
		{Name: "ShouldAcceptThreeDots", Input: "...", Expected: true},
		{Name: "ShouldAcceptDotWithSpace", Input: ". .", Expected: true},
		{Name: "ShouldRejectSingleDot", Input: ".", Expected: false},
		{Name: "ShouldRejectDoubleDot", Input: "..", Expected: false},
		{Name: "ShouldRejectEmpty", Input: "", Expected: false},
		{Name: "ShouldRejectLeadingSpace", Input: " group", Expected: false},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, ValidateNewGroup(tc.Input))
		})
	}
}

func TestValidateNewUsername(t *testing.T) {
	testCases := []struct {
		Name     string
		Input    string
		Expected bool
	}{
		{Name: "ShouldAcceptSimple", Input: "john", Expected: true},
		{Name: "ShouldAcceptLeadingDot", Input: ".john", Expected: true},
		{Name: "ShouldAcceptThreeDots", Input: "...", Expected: true},
		{Name: "ShouldAcceptEmail", Input: "john@example.com", Expected: true},
		{Name: "ShouldRejectSingleDot", Input: ".", Expected: false},
		{Name: "ShouldRejectDoubleDot", Input: "..", Expected: false},
		{Name: "ShouldRejectEmpty", Input: "", Expected: false},
		{Name: "ShouldRejectSpace", Input: "john doe", Expected: false},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, ValidateNewUsername(tc.Input))
		})
	}
}

func TestNamePatternsShouldMatchValidators(t *testing.T) {
	testCases := []struct {
		Name      string
		Pattern   string
		Validator func(string) bool
		Inputs    []string
	}{
		{Name: "ShouldMatchUsername", Pattern: UsernamePattern, Validator: ValidateUsername, Inputs: []string{"john", "a.b-c_d", "john doe", "user\n", "", strings.Repeat("a", 101)}},
		{Name: "ShouldMatchGroup", Pattern: GroupPattern, Validator: ValidateGroup, Inputs: []string{"group", "my group", "a  b", " a", "a ", "a\n", "", strings.Repeat("a", 101)}},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			pattern := regexp.MustCompile(tc.Pattern)

			for _, input := range tc.Inputs {
				assert.Equal(t, tc.Validator(input), pattern.MatchString(input), input)
			}
		})
	}
}
