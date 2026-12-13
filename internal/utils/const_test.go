// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"regexp"

	"github.com/authelia/authelia/v4/internal/random"
)

const (
	testStringInput = "abcdefghijkl"
)

var r = random.New()

var reNumeric = regexp.MustCompile(`\d+`)
